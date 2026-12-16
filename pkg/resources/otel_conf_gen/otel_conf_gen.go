// Copyright © 2023 Kube logging authors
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
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/connector"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/exporter"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension/storage"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/processor"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/receiver"
)

type OtelColConfigInput struct {
	components.ResourceRelations
	MemoryLimiter v1alpha1.MemoryLimiter
	EventsToLogs  *v1alpha1.EventsToLogs
	Debug         bool
	DryRunMode    bool

	// IsAxoflowDistribution gates components only available in that distribution.
	IsAxoflowDistribution bool
}

func (cfgInput *OtelColConfigInput) IsEmpty() bool {
	if cfgInput == nil {
		return true
	}

	v := reflect.ValueOf(*cfgInput)
	for _, field := range v.Fields() {
		if field.Kind() == reflect.Struct {
			if !reflect.DeepEqual(field.Interface(), reflect.Zero(field.Type()).Interface()) {
				return false
			}
		}
	}

	return true
}

func (cfgInput *OtelColConfigInput) generateExporters(ctx context.Context) map[string]any {
	// If in dry-run mode, only generate debug exporters
	if cfgInput.DryRunMode {
		return exporter.GenerateDebugExporters()
	}

	exporters := make(map[string]any)

	if cfgInput.Debug {
		maps.Copy(exporters, exporter.GenerateDebugExporters())
	}

	maps.Copy(exporters, exporter.GenerateMetricsExporters())

	outputExporters := []map[string]any{
		exporter.GenerateOTLPGRPCExporters(ctx, cfgInput.ResourceRelations),
		exporter.GenerateOTLPHTTPExporters(ctx, cfgInput.ResourceRelations),
		exporter.GenerateFluentforwardExporters(ctx, cfgInput.ResourceRelations, cfgInput.IsAxoflowDistribution),
		exporter.GenerateFileExporter(ctx, cfgInput.ResourceRelations),
		exporter.GenerateElasticsearchExporters(ctx, cfgInput.ResourceRelations),
		exporter.GenerateAWSS3Exporters(ctx, cfgInput.ResourceRelations),
	}
	for _, generated := range outputExporters {
		maps.Copy(exporters, escapeTenantConfigs(ctx, generated))
	}

	return exporters
}

// escapeTenantConfigs drops a config it cannot escape, so tenant-provided text never reaches the collector unescaped.
func escapeTenantConfigs(ctx context.Context, configs map[string]any) map[string]any {
	logger := log.FromContext(ctx)

	escaped := make(map[string]any, len(configs))
	for name, config := range configs {
		escapedConfig, err := components.EscapeExpansionInConfig(config)
		if err != nil {
			logger.Error(err, "failed to escape tenant-provided config, skipping", "component", name)
			continue
		}
		escaped[name] = escapedConfig
	}

	return escaped
}

func (cfgInput *OtelColConfigInput) generateProcessors(ctx context.Context) map[string]any {
	processors := make(map[string]any)
	processors["k8s_attributes"] = processor.GenerateDefaultKubernetesProcessor()
	processors["memory_limiter"] = processor.GenerateProcessorMemoryLimiter(cfgInput.MemoryLimiter)
	processors["filter/exclude"] = processor.GenerateFilterProcessor()
	maps.Copy(processors, processor.GenerateMetricsProcessors())

	for _, tenant := range cfgInput.Tenants {
		processors[fmt.Sprintf("attributes/tenant_%s", tenant.Name)] = processor.GenerateTenantAttributeProcessor(tenant.Name)

		// Add a transform processor if the tenant has one
		if tenant.Spec.Transform.Name != "" {
			processors[processor.TenantTransformProcessorID(tenant)] = processor.GenerateTransformProcessorForTenant(tenant)
		}
	}

	for _, subscription := range cfgInput.Subscriptions {
		processors[fmt.Sprintf("attributes/subscription_%s", subscription.Name)] = processor.GenerateSubscriptionAttributeProcessor(subscription.Name)
	}

	batchProcessors := make(map[string]any)
	for _, output := range cfgInput.OutputsWithSecretData {
		processors[processor.OutputExporterNameProcessorID(output.Output.NamespacedName())] = processor.GenerateOutputExporterNameProcessor(components.GetExporterNameForOutput(output.Output))

		// Add a batch processor if the output has one
		if output.Output.Spec.Batch != nil {
			batchProcessors[processor.OutputBatchProcessorID(output.Output.NamespacedName())] = processor.GenerateBatchProcessorForOutput(*output.Output.Spec.Batch)
		}
	}
	maps.Copy(processors, escapeTenantConfigs(ctx, batchProcessors))

	return processors
}

func (cfgInput *OtelColConfigInput) generateExtensions() (map[string]any, []string) {
	extensions := make(map[string]any)

	// opentelemetry-operator auto-injects livenessProbe/readinessProbe when it sees this.
	if !cfgInput.DryRunMode {
		extensions[extension.HealthCheckExtensionName] = extension.GenerateHealthCheckExtension()
	}

	for _, output := range cfgInput.OutputsWithSecretData {
		if output.Output.Spec.Authentication != nil {
			if output.Output.Spec.Authentication.BasicAuth != nil {
				extensions[extension.BasicAuthExtensionID(output.Output.NamespacedName())] = extension.GenerateBasicAuthExtensionsForOutput(output)
			}
			if output.Output.Spec.Authentication.BearerAuth != nil {
				extensions[extension.BearerAuthExtensionID(output.Output.NamespacedName())] = extension.GenerateBearerAuthExtensionsForOutput(output)
			}
		}
	}

	for _, tenant := range cfgInput.Tenants {
		if !cfgInput.DryRunMode && tenant.Spec.PersistenceConfig.EnableFileStorage {
			extensions[fmt.Sprintf("file_storage/%s", tenant.Name)] = storage.GenerateFileStorageExtensionForTenant(tenant.Spec.PersistenceConfig.Directory, tenant.Name)
		}
	}

	var extensionNames []string
	if len(extensions) > 0 {
		extensionNames = make([]string, 0, len(extensions))
		for k := range extensions {
			extensionNames = append(extensionNames, k)
		}
	} else {
		extensionNames = nil
	}
	slices.Sort(extensionNames)

	return extensions, extensionNames
}

func (cfgInput *OtelColConfigInput) generateReceivers(ctx context.Context) map[string]any {
	receivers := make(map[string]any)
	for tenantName := range cfgInput.TenantSubscriptionMap {
		maps.Copy(receivers, cfgInput.nodeLogReceivers(ctx, tenantName))

		if tenantIdx := slices.IndexFunc(cfgInput.Tenants, func(t v1alpha1.Tenant) bool {
			return tenantName == t.Name
		}); tenantIdx != -1 {
			tenant := cfgInput.Tenants[tenantIdx]
			namespaces := tenant.Status.LogSourceNamespaces
			if len(namespaces) > 0 || tenant.Spec.SelectFromAllNamespaces {
				receivers[fmt.Sprintf("file_log/%s", tenantName)] = receiver.GenerateDefaultKubernetesReceiver(namespaces, cfgInput.DryRunMode, tenant)
				if cfgInput.EventsToLogs != nil {
					receivers[fmt.Sprintf("k8s_events/%s", tenantName)] = receiver.GenerateKubernetesEventsReceiver(namespaces, cfgInput.DryRunMode, tenant, *cfgInput.EventsToLogs)
				}
			}
		}
	}

	return receivers
}

func (cfgInput *OtelColConfigInput) nodeLogReceivers(ctx context.Context, tenantName string) map[string]any {
	receivers := make(map[string]any)

	// The only error is a tenant that the input does not have.
	tenant, err := cfgInput.GetTenantByName(tenantName)
	if err != nil {
		return receivers
	}

	for _, source := range cfgInput.NodeLogSources {
		if source.Spec.Tenant == tenantName {
			maps.Copy(receivers, receiver.GenerateNodeLogReceivers(source, cfgInput.DryRunMode, *tenant))
		}
	}

	return escapeTenantConfigs(ctx, receivers)
}

func (cfgInput *OtelColConfigInput) generateConnectors() map[string]any {
	connectors := make(map[string]any)

	if !cfgInput.DryRunMode {
		maps.Copy(connectors, connector.GenerateCountConnectors())
		if cfgInput.IsAxoflowDistribution {
			maps.Copy(connectors, connector.GenerateBytesConnectors())
		}
	}

	for _, tenant := range cfgInput.Tenants {
		// Generate routing connector for the tenant's subscription if it has any
		if len(cfgInput.TenantSubscriptionMap[tenant.Name]) > 0 {
			rc := connector.GenerateRoutingConnectorForTenantsSubscriptions(tenant.Name, tenant.Spec.RouteConfig, cfgInput.TenantSubscriptionMap[tenant.Name], cfgInput.Subscriptions)
			connectors[rc.Name] = rc
		}
	}

	for _, subscription := range cfgInput.Subscriptions {
		// Generate routing connector for the subscription's outputs if it has any
		if len(cfgInput.SubscriptionOutputMap[subscription.NamespacedName()]) > 0 {
			rc := connector.GenerateRoutingConnectorForSubscriptionsOutputs(subscription.NamespacedName(), cfgInput.SubscriptionOutputMap[subscription.NamespacedName()])
			connectors[rc.Name] = rc
		}
	}

	for _, bridge := range cfgInput.Bridges {
		rc := connector.GenerateRoutingConnectorForBridge(bridge)
		connectors[rc.Name] = rc
	}

	return connectors
}

func (cfgInput *OtelColConfigInput) generateNamedPipelines(ctx context.Context) map[string]*otelv1beta1.Pipeline {
	const outputCountConnectorName = "count/output_metrics"
	const outputBytesConnectorName = "bytes/exporter"

	namedPipelines := make(map[string]*otelv1beta1.Pipeline)
	tenants := []string{}
	for tenant := range cfgInput.TenantSubscriptionMap {
		namedPipelines[fmt.Sprintf("logs/tenant_%s", tenant)] = pipeline.GenerateRootPipeline(cfgInput.Tenants, tenant, cfgInput.DryRunMode, cfgInput.EventsToLogs != nil)
		tenants = append(tenants, tenant)
	}

	if !cfgInput.DryRunMode {
		maps.Copy(namedPipelines, pipeline.GenerateMetricsPipelines(cfgInput.IsAxoflowDistribution))
	}

	for _, tenant := range tenants {
		// Generate a pipeline for the tenant
		tenantRootPipeline := fmt.Sprintf("logs/tenant_%s", tenant)
		namedPipelines[tenantRootPipeline] = pipeline.GenerateRootPipeline(cfgInput.Tenants, tenant, cfgInput.DryRunMode, cfgInput.EventsToLogs != nil)

		nodeLogReceivers := slices.Sorted(maps.Keys(cfgInput.nodeLogReceivers(ctx, tenant)))
		namedPipelines[tenantRootPipeline].Receivers = append(namedPipelines[tenantRootPipeline].Receivers, nodeLogReceivers...)

		connector.GenerateRoutingConnectorForBridgesTenantPipeline(tenant, namedPipelines[tenantRootPipeline], cfgInput.Bridges)
		processor.GenerateTransformProcessorForTenantPipeline(tenant, namedPipelines[tenantRootPipeline], cfgInput.Tenants)

		// Generate pipelines for the subscriptions for the tenant
		for _, subscription := range cfgInput.TenantSubscriptionMap[tenant] {
			tenantSubscriptionPipelineName := fmt.Sprintf("%s_subscription_%s_%s", tenantRootPipeline, subscription.Namespace, subscription.Name)
			namedPipelines[tenantSubscriptionPipelineName] = pipeline.GeneratePipeline([]string{fmt.Sprintf("routing/tenant_%s_subscriptions", tenant)}, []string{fmt.Sprintf("attributes/subscription_%s", subscription.Name)}, []string{fmt.Sprintf("routing/subscription_%s_%s_outputs", subscription.Namespace, subscription.Name)})

			for _, outputRef := range cfgInput.SubscriptionOutputMap[subscription] {
				outputPipelineName := fmt.Sprintf("logs/output_%s_%s_%s_%s", subscription.Namespace, subscription.Name, outputRef.Namespace, outputRef.Name)

				idx := slices.IndexFunc(cfgInput.OutputsWithSecretData, func(elem components.OutputWithSecretData) bool {
					return outputRef == elem.Output.NamespacedName()
				})
				if idx != -1 {
					output := cfgInput.OutputsWithSecretData[idx]

					receivers := []string{fmt.Sprintf("routing/subscription_%s_%s_outputs", subscription.Namespace, subscription.Name)}
					processors := []string{processor.OutputExporterNameProcessorID(outputRef)}

					// NOTE: The order of the processors is important.
					// The batch processor should be defined in the pipeline after the memory_limiter as well as any sampling processors.
					// This is because batching should happen after any data drops such as sampling.
					// ref: https://github.com/open-telemetry/opentelemetry-collector/tree/main/processor#recommended-processors
					if output.Output.Spec.Batch != nil {
						processors = append(processors, processor.OutputBatchProcessorID(outputRef))
					}

					var exporters []string
					if cfgInput.DryRunMode { // In dry-run mode, only generate debug exporters.
						exporters = []string{exporter.DebugExporterID}
					} else {
						if cfgInput.Debug {
							exporters = append(exporters, exporter.DebugExporterID)
						}
						// GetExporterNameForOutput returns a non-empty name for any supported exporter.
						if exporterName := components.GetExporterNameForOutput(output.Output); exporterName != "" {
							exporters = append(exporters, exporterName, outputCountConnectorName)
							if cfgInput.IsAxoflowDistribution {
								exporters = append(exporters, outputBytesConnectorName)
							}
						}
					}

					namedPipelines[outputPipelineName] = pipeline.GeneratePipeline(receivers, processors, exporters)
				}
			}
		}
	}

	return namedPipelines
}

func (cfgInput *OtelColConfigInput) generateTelemetry() map[string]any {
	telemetry := map[string]any{
		"metrics": map[string]any{
			"level": "detailed",
			"readers": []map[string]any{
				{
					"pull": map[string]any{
						"exporter": map[string]any{
							"prometheus": map[string]any{
								"host": "",
								"port": 8888,
							},
						},
					},
				},
			},
		},
	}

	if cfgInput.Debug {
		telemetry["logs"] = map[string]string{
			"level": "debug",
		}
	}

	return telemetry
}

func (cfgInput *OtelColConfigInput) AssembleConfig(ctx context.Context) (otelv1beta1.Config, map[string]string) {
	exporters := cfgInput.generateExporters(ctx)
	processors := cfgInput.generateProcessors(ctx)
	extensions, extensionNames := cfgInput.generateExtensions()
	receivers := cfgInput.generateReceivers(ctx)
	connectors := cfgInput.generateConnectors()
	pipelines := cfgInput.generateNamedPipelines(ctx)
	telemetry := cfgInput.generateTelemetry()

	if _, ok := processors["memory_limiter"]; ok {
		for name, pipeline := range pipelines {
			// From memorylimiterprocessor's README:
			// > For the memory_limiter processor, the best practice is to add it as the first processor in a pipeline.
			memProcessors := []string{"memory_limiter"}
			memProcessors = append(memProcessors, pipeline.Processors...)
			pipeline.Processors = memProcessors
			pipelines[name] = pipeline
		}
	}

	otelConfig := otelv1beta1.Config{
		Receivers:  otelv1beta1.AnyConfig{Object: receivers},
		Exporters:  otelv1beta1.AnyConfig{Object: exporters},
		Processors: &otelv1beta1.AnyConfig{Object: processors},
		Connectors: &otelv1beta1.AnyConfig{Object: connectors},
		Extensions: &otelv1beta1.AnyConfig{Object: extensions},
		Service: otelv1beta1.Service{
			Extensions: extensionNames,
			Telemetry:  &otelv1beta1.AnyConfig{Object: telemetry},
			Pipelines:  pipelines,
		},
	}

	return otelConfig, assembleAdditionalArgs(&otelConfig)
}

// FeatureGatesArg is the collector argument that carries the feature gates.
const FeatureGatesArg = "feature-gates"

func assembleAdditionalArgs(otelConfig *otelv1beta1.Config) map[string]string {
	const flattenLogsFeatureGate = "transform.flatten.logs"

	// Tenant metrics and user conditions rely on k8s.pod.labels.<key> and container.image.tag, which the collector no longer emits by default.
	featureGates := []string{
		"-processor.k8sattributes.DontEmitV0K8sConventions",
		"-processor.k8sattributes.EmitV1K8sConventions",
	}
	// Selecting by type: other processor names carry tenant-chosen Output and Subscription names.
	for _, processorConfig := range otelConfig.Processors.Object {
		if transform, ok := processorConfig.(processor.TransformProcessor); ok && transform.Flatten != nil {
			featureGates = append(featureGates, flattenLogsFeatureGate)
			break
		}
	}

	return map[string]string{FeatureGatesArg: strings.Join(featureGates, ",")}
}
