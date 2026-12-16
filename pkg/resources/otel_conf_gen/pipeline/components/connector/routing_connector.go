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
	"fmt"
	"regexp"
	"slices"
	"strings"

	"emperror.dev/errors"
	"github.com/open-telemetry/opentelemetry-collector-contrib/connector/routingconnector"
	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"go.opentelemetry.io/collector/pipeline"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

type RoutingAction string

// RoutingActionCopy leaves a matched record in place for the entries that follow. An entry without an action moves the record.
const RoutingActionCopy RoutingAction = "copy"

type RoutingConnectorTableItem struct {
	Condition string        `json:"condition,omitempty"`
	Action    RoutingAction `json:"action,omitempty"`
	Pipelines []string      `json:"pipelines,omitempty"`
}

type RoutingConnector struct {
	Name             string                      `json:"-"`
	DefaultPipelines []string                    `json:"default_pipelines,omitempty"`
	ErrorMode        components.ErrorMode        `json:"error_mode,omitempty"`
	Table            []RoutingConnectorTableItem `json:"table"`
}

func newRoutingConnector(name string, tenantRouteConfig v1alpha1.RouteConfig) RoutingConnector {
	// The collector's own default is now ignore; the Tenant API documents propagate.
	errorMode := components.ErrorModePropagate
	if tenantRouteConfig.ErrorMode != "" {
		errorMode = components.ErrorMode(tenantRouteConfig.ErrorMode)
	}

	return RoutingConnector{
		Name:             name,
		DefaultPipelines: tenantRouteConfig.DefaultPipelines,
		ErrorMode:        errorMode,
	}
}

func GenerateRoutingConnectorForTenantsSubscriptions(tenantName string, tenantRouteConfig v1alpha1.RouteConfig, subscriptionNames []v1alpha1.NamespacedName, subscriptions map[v1alpha1.NamespacedName]v1alpha1.Subscription) RoutingConnector {
	rc := newRoutingConnector(fmt.Sprintf("routing/tenant_%s_subscriptions", tenantName), tenantRouteConfig)
	components.SortNamespacedNames(subscriptionNames)
	// The table must have the same order on every reconcile: the order is part of the config, and an entry that moves a record hides it from the entries after it.
	entryByCondition := make(map[string]int)
	for _, subscriptionRef := range subscriptionNames {
		subscription, ok := subscriptions[subscriptionRef]
		if !ok {
			continue
		}

		entry, seen := entryByCondition[subscription.Spec.Condition]
		if !seen {
			entry = len(rc.Table)
			entryByCondition[subscription.Spec.Condition] = entry
			rc.Table = append(rc.Table, RoutingConnectorTableItem{Condition: components.EscapeExpansion(subscription.Spec.Condition)})
		}
		rc.Table[entry].Pipelines = append(rc.Table[entry].Pipelines, fmt.Sprintf("logs/tenant_%s_subscription_%s_%s", tenantName, subscription.Namespace, subscription.Name))
	}

	// Every entry but the last copies, so each matching entry gets the record. A copied record also goes to the default pipelines, so with default pipelines every entry moves.
	if len(rc.DefaultPipelines) == 0 {
		for entry := range len(rc.Table) - 1 {
			rc.Table[entry].Action = RoutingActionCopy
		}
	}

	return rc
}

// The connector prints the OTTL context names in map order, so the same condition would give another text on every call.
var contextNames = regexp.MustCompile(`\["\w+"(?: "\w+")*\]`)

// ValidateCondition returns the error that the collector's routing connector gives for a table entry with this condition.
func ValidateCondition(condition string) error {
	cfg := routingconnector.Config{
		Table: []routingconnector.RoutingTableItem{{
			Condition: condition,
			Pipelines: []pipeline.ID{pipeline.NewID(pipeline.SignalLogs)},
		}},
	}

	err := cfg.Validate()
	if err == nil {
		return nil
	}

	return errors.New(contextNames.ReplaceAllStringFunc(err.Error(), sortNames))
}

func sortNames(list string) string {
	names := strings.Fields(strings.Trim(list, "[]"))
	slices.Sort(names)

	return "[" + strings.Join(names, " ") + "]"
}

func GenerateRoutingConnectorForSubscriptionsOutputs(subscriptionRef v1alpha1.NamespacedName, outputNames []v1alpha1.NamespacedName) RoutingConnector {
	rc := newRoutingConnector(fmt.Sprintf("routing/subscription_%s_%s_outputs", subscriptionRef.Namespace, subscriptionRef.Name), v1alpha1.RouteConfig{})
	components.SortNamespacedNames(outputNames)
	pipelines := []string{}
	for _, outputRef := range outputNames {
		pipelines = append(pipelines, fmt.Sprintf("logs/output_%s_%s_%s_%s", subscriptionRef.Namespace, subscriptionRef.Name, outputRef.Namespace, outputRef.Name))
	}

	tableItem := RoutingConnectorTableItem{
		Condition: "true",
		Pipelines: pipelines,
	}
	rc.Table = append(rc.Table, tableItem)

	return rc
}

func GenerateRoutingConnectorForBridge(bridge v1alpha1.Bridge) RoutingConnector {
	rc := newRoutingConnector(fmt.Sprintf("routing/bridge_%s", bridge.Name), v1alpha1.RouteConfig{})
	tableItem := RoutingConnectorTableItem{
		Condition: bridge.Spec.Condition,
		Pipelines: []string{fmt.Sprintf("logs/tenant_%s", bridge.Spec.TargetTenant)},
	}
	rc.Table = append(rc.Table, tableItem)

	return rc
}

func hasPipelineReceiverOrExporter(pipeline *otelv1beta1.Pipeline, name string) bool {
	return slices.Contains(pipeline.Receivers, name) ||
		slices.Contains(pipeline.Exporters, name)
}

func addConnectorToPipeline(pipeline *otelv1beta1.Pipeline, connectorName string, needsReceiver, needsExporter bool) {
	if !hasPipelineReceiverOrExporter(pipeline, connectorName) {
		if needsReceiver {
			pipeline.Receivers = append(pipeline.Receivers, connectorName)
		}
		if needsExporter {
			pipeline.Exporters = append(pipeline.Exporters, connectorName)
		}
	}
}

func checkBridgeConnectorForTenant(tenantName string, bridge v1alpha1.Bridge) (needsReceiver bool, needsExporter bool, bridgeName string) {
	if bridge.Spec.SourceTenant == tenantName {
		needsExporter = true
	}
	if bridge.Spec.TargetTenant == tenantName {
		needsReceiver = true
	}
	bridgeName = bridge.Name

	return
}

func GenerateRoutingConnectorForBridgesTenantPipeline(tenantName string, pipeline *otelv1beta1.Pipeline, bridges []v1alpha1.Bridge) {
	for _, bridge := range bridges {
		needsReceiver, needsExporter, bridgeName := checkBridgeConnectorForTenant(tenantName, bridge)
		connectorName := fmt.Sprintf("routing/bridge_%s", bridgeName)
		addConnectorToPipeline(pipeline, connectorName, needsReceiver, needsExporter)
	}
}
