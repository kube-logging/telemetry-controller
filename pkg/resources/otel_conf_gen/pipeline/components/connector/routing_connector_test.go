// Copyright © 2024 Kube logging authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package connector

import (
	"testing"

	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/stretchr/testify/assert"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

func TestRoutingConnectorErrorMode(t *testing.T) {
	tests := map[string]struct {
		routeConfig v1alpha1.RouteConfig
		want        components.ErrorMode
	}{
		"an unset error mode stays propagate": {
			routeConfig: v1alpha1.RouteConfig{},
			want:        components.ErrorModePropagate,
		},
		"the tenant's error mode wins": {
			routeConfig: v1alpha1.RouteConfig{ErrorMode: "ignore"},
			want:        components.ErrorModeIgnore,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rc := GenerateRoutingConnectorForTenantsSubscriptions("tenant", tt.routeConfig, nil, nil)
			assert.Equal(t, tt.want, rc.ErrorMode)
		})
	}
}

type testSubscription struct{ namespace, name, condition string }

// tenantRoutingTable returns the routing table of tenant "t" for the given subscriptions.
func tenantRoutingTable(routeConfig v1alpha1.RouteConfig, testSubscriptions []testSubscription) []RoutingConnectorTableItem {
	var refs []v1alpha1.NamespacedName
	subscriptions := map[v1alpha1.NamespacedName]v1alpha1.Subscription{}
	for _, s := range testSubscriptions {
		ref := v1alpha1.NamespacedName{Namespace: s.namespace, Name: s.name}
		refs = append(refs, ref)
		subscriptions[ref] = v1alpha1.Subscription{
			Namespace: s.namespace,
			Name:      s.name,
			Spec:      v1alpha1.SubscriptionSpec{Condition: s.condition},
		}
	}

	return GenerateRoutingConnectorForTenantsSubscriptions("t", routeConfig, refs, subscriptions).Table
}

func TestTenantRoutingTableActions(t *testing.T) {
	threeConditions := []testSubscription{{"ns", "a", "1"}, {"ns", "b", "2"}, {"ns", "c", "3"}}

	tests := map[string]struct {
		routeConfig   v1alpha1.RouteConfig
		subscriptions []testSubscription
		want          []RoutingAction
	}{
		"every entry before the last copies, so each matching subscription gets the record": {
			subscriptions: threeConditions,
			want:          []RoutingAction{RoutingActionCopy, RoutingActionCopy, ""},
		},
		"one entry moves, as it did before": {
			subscriptions: []testSubscription{{"ns", "a", "true"}, {"ns", "b", "true"}},
			want:          []RoutingAction{""},
		},
		"with default pipelines every entry moves, so the default pipelines get only the unmatched records": {
			routeConfig:   v1alpha1.RouteConfig{DefaultPipelines: []string{"logs/tenant_t_subscription_ns_a"}},
			subscriptions: threeConditions,
			want:          []RoutingAction{"", "", ""},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got []RoutingAction
			for _, entry := range tenantRoutingTable(tt.routeConfig, tt.subscriptions) {
				got = append(got, entry.Action)
			}

			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTenantRoutingTableOrder(t *testing.T) {
	tests := map[string]struct {
		subscriptions []testSubscription
		want          []RoutingConnectorTableItem
	}{
		"entries follow the subscriptions sorted by namespace and name": {
			subscriptions: []testSubscription{
				{"ns-b", "a", "1"}, {"ns-a", "c", "2"}, {"ns-a", "b", "3"}, {"ns-a", "a", "4"}, {"ns-b", "b", "0"},
			},
			want: []RoutingConnectorTableItem{
				{Condition: "4", Pipelines: []string{"logs/tenant_t_subscription_ns-a_a"}},
				{Condition: "3", Pipelines: []string{"logs/tenant_t_subscription_ns-a_b"}},
				{Condition: "2", Pipelines: []string{"logs/tenant_t_subscription_ns-a_c"}},
				{Condition: "1", Pipelines: []string{"logs/tenant_t_subscription_ns-b_a"}},
				{Condition: "0", Pipelines: []string{"logs/tenant_t_subscription_ns-b_b"}},
			},
		},
		"a namespace comes before a longer namespace that starts with it": {
			subscriptions: []testSubscription{
				{"team-a", "a", "1"}, {"team", "z", "2"},
			},
			want: []RoutingConnectorTableItem{
				{Condition: "2", Pipelines: []string{"logs/tenant_t_subscription_team_z"}},
				{Condition: "1", Pipelines: []string{"logs/tenant_t_subscription_team-a_a"}},
			},
		},
		"subscriptions with one condition share the entry of the first of them": {
			subscriptions: []testSubscription{
				{"ns-a", "a", "shared"}, {"ns-a", "b", "other"}, {"ns-a", "c", "shared"},
			},
			want: []RoutingConnectorTableItem{
				{Condition: "shared", Pipelines: []string{"logs/tenant_t_subscription_ns-a_a", "logs/tenant_t_subscription_ns-a_c"}},
				{Condition: "other", Pipelines: []string{"logs/tenant_t_subscription_ns-a_b"}},
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			table := tenantRoutingTable(v1alpha1.RouteConfig{}, tt.subscriptions)
			for i := range table {
				table[i].Action = ""
			}

			assert.Equal(t, tt.want, table)
		})
	}
}

func TestValidateCondition(t *testing.T) {
	tests := map[string]struct {
		condition string
		wantErr   string
	}{
		"true is accepted": {
			condition: "true",
		},
		"a condition on resource attributes is accepted": {
			condition: `IsMatch(attributes["k8s.namespace.name"], "^prod-")`,
		},
		"a path that names its context is accepted, as the connector infers that context": {
			condition: `IsMatch(log.body, "x")`,
		},
		"a log path without its context name is refused": {
			condition: `IsMatch(body, "x")`,
			wantErr:   "context name",
		},
		"a syntax error is refused": {
			condition: `attributes["a"] ==`,
			wantErr:   "invalid syntax",
		},
		"an empty condition is refused, as the connector needs one": {
			condition: "",
			wantErr:   "no condition",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := ValidateCondition(tt.condition)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestValidateCondition_givesTheSameErrorOnEveryCall(t *testing.T) {
	texts := map[string]struct{}{}
	for range 50 {
		texts[ValidateCondition(`IsMatch(body, "x")`).Error()] = struct{}{}
	}

	assert.Len(t, texts, 1, "a status that holds the error would change on every reconcile")
}

func TestGenerateRoutingConnectorForSubscriptionsOutputs(t *testing.T) {
	tests := []struct {
		name            string
		subscriptionRef v1alpha1.NamespacedName
		outputNames     []v1alpha1.NamespacedName
		expectedRC      RoutingConnector
	}{
		{
			name: "Single output",
			subscriptionRef: v1alpha1.NamespacedName{
				Namespace: "ns1",
				Name:      "sub1",
			},
			outputNames: []v1alpha1.NamespacedName{
				{Namespace: "ns1", Name: "out1"},
			},
			expectedRC: RoutingConnector{
				Name:      "routing/subscription_ns1_sub1_outputs",
				ErrorMode: components.ErrorModePropagate,
				Table: []RoutingConnectorTableItem{
					{
						Condition: "true",
						Pipelines: []string{"logs/output_ns1_sub1_ns1_out1"},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedRC, GenerateRoutingConnectorForSubscriptionsOutputs(tt.subscriptionRef, tt.outputNames))
		})
	}
}

func TestGenerateRoutingConnectorForBridge(t *testing.T) {
	tests := []struct {
		name       string
		bridge     v1alpha1.Bridge
		expectedRC RoutingConnector
	}{
		{
			name: "Valid bridge",
			bridge: v1alpha1.Bridge{
				Spec: v1alpha1.BridgeSpec{
					Condition:    `attributes["X-Tenant"] == "telemetry-controller-system"`,
					TargetTenant: "tenant1",
				},
			},
			expectedRC: RoutingConnector{
				Name:      "routing/bridge_",
				ErrorMode: components.ErrorModePropagate,
				Table: []RoutingConnectorTableItem{
					{
						Condition: `attributes["X-Tenant"] == "telemetry-controller-system"`,
						Pipelines: []string{"logs/tenant_tenant1"},
					},
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedRC, GenerateRoutingConnectorForBridge(tt.bridge))
		})
	}
}

func TestGenerateRoutingConnectorForBridgesTenantPipeline(t *testing.T) {
	tests := []struct {
		name             string
		tenantName       string
		pipeline         *otelv1beta1.Pipeline
		bridges          []v1alpha1.Bridge
		expectedPipeline *otelv1beta1.Pipeline
	}{
		{
			name:       "Empty bridges list",
			tenantName: "tenant1",
			pipeline: &otelv1beta1.Pipeline{
				Receivers: []string{"already-existing-receiver"},
				Exporters: []string{"already-existing-exporter"},
			},
			bridges: []v1alpha1.Bridge{},
			expectedPipeline: &otelv1beta1.Pipeline{
				Receivers: []string{"already-existing-receiver"},
				Exporters: []string{"already-existing-exporter"},
			},
		},
		{
			name:       "Bridge requiring exporter only",
			tenantName: "tenant",
			pipeline: &otelv1beta1.Pipeline{
				Receivers: []string{"already-existing-receiver"},
				Exporters: []string{"already-existing-exporter"},
			},
			bridges: []v1alpha1.Bridge{
				{
					Name: "bridge1",
					Spec: v1alpha1.BridgeSpec{
						SourceTenant: "tenant",
					},
				},
			},
			expectedPipeline: &otelv1beta1.Pipeline{
				Receivers: []string{"already-existing-receiver"},
				Exporters: []string{"already-existing-exporter", "routing/bridge_bridge1"},
			},
		},
		{
			name:       "Bridge requiring receiver only",
			tenantName: "tenant",
			pipeline: &otelv1beta1.Pipeline{
				Receivers: []string{"already-existing-receiver"},
				Exporters: []string{"already-existing-exporter"},
			},
			bridges: []v1alpha1.Bridge{
				{
					Name: "bridge2",
					Spec: v1alpha1.BridgeSpec{
						TargetTenant: "tenant",
					},
				},
			},
			expectedPipeline: &otelv1beta1.Pipeline{
				Receivers: []string{"already-existing-receiver", "routing/bridge_bridge2"},
				Exporters: []string{"already-existing-exporter"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			GenerateRoutingConnectorForBridgesTenantPipeline(tt.tenantName, tt.pipeline, tt.bridges)
			assert.Equal(t, tt.expectedPipeline, tt.pipeline)
		})
	}
}
