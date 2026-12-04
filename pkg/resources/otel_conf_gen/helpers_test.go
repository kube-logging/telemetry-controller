// Copyright © 2026 Kube logging authors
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

package otel_conf_gen

import (
	"strings"
	"testing"

	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/stretchr/testify/require"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

const (
	testSubscriptionName = "sub"
	testOutputName       = "out"
)

// inputWithOneOutputPerTenant gives every tenant a namespace of its own name, holding Subscription "sub" that sends to Output "out".
func inputWithOneOutputPerTenant(outputSpecByTenant map[string]v1alpha1.OutputSpec) OtelColConfigInput {
	cfgInput := OtelColConfigInput{
		Subscriptions:         map[v1alpha1.NamespacedName]v1alpha1.Subscription{},
		TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{},
		SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{},
	}
	for tenant, spec := range outputSpecByTenant {
		subscriptionRef := v1alpha1.NamespacedName{Namespace: tenant, Name: testSubscriptionName}
		outputRef := v1alpha1.NamespacedName{Namespace: tenant, Name: testOutputName}

		cfgInput.Tenants = append(cfgInput.Tenants, v1alpha1.Tenant{
			Name: tenant,
			Status: v1alpha1.TenantStatus{
				LogSourceNamespaces: []string{tenant},
				Subscriptions:       []v1alpha1.NamespacedName{subscriptionRef},
			},
		})
		cfgInput.Subscriptions[subscriptionRef] = v1alpha1.Subscription{
			Name:      subscriptionRef.Name,
			Namespace: subscriptionRef.Namespace,
			Spec:      v1alpha1.SubscriptionSpec{Condition: "true", Outputs: []v1alpha1.NamespacedName{outputRef}},
		}
		cfgInput.OutputsWithSecretData = append(cfgInput.OutputsWithSecretData, components.OutputWithSecretData{
			Output: v1alpha1.Output{Name: outputRef.Name, Namespace: outputRef.Namespace, Spec: spec},
		})
		cfgInput.TenantSubscriptionMap[tenant] = []v1alpha1.NamespacedName{subscriptionRef}
		cfgInput.SubscriptionOutputMap[subscriptionRef] = []v1alpha1.NamespacedName{outputRef}
	}

	return cfgInput
}

// outputPipelineProcessors returns the processor configs of the tenant's output pipeline, keyed by component type.
func outputPipelineProcessors(t *testing.T, otelConfig otelv1beta1.Config, tenant string) map[string]any {
	t.Helper()

	return pipelineProcessors(t, otelConfig, strings.Join([]string{"logs/output", tenant, testSubscriptionName, tenant, testOutputName}, "_"))
}

// tenantPipelineProcessors returns the processor configs of the tenant's root pipeline, keyed by component type.
func tenantPipelineProcessors(t *testing.T, otelConfig otelv1beta1.Config, tenant string) map[string]any {
	t.Helper()

	return pipelineProcessors(t, otelConfig, "logs/tenant_"+tenant)
}

func pipelineProcessors(t *testing.T, otelConfig otelv1beta1.Config, pipelineName string) map[string]any {
	t.Helper()

	require.Contains(t, otelConfig.Service.Pipelines, pipelineName)

	byType := map[string]any{}
	for _, id := range otelConfig.Service.Pipelines[pipelineName].Processors {
		require.Contains(t, otelConfig.Processors.Object, id)
		componentType, _, _ := strings.Cut(id, "/")
		byType[componentType] = otelConfig.Processors.Object[id]
	}

	return byType
}
