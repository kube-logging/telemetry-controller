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
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/processor"
)

// The collector only treats "$" as literal when it is doubled, so an odd run is an expansion the tenant controls.
var dollarRun = regexp.MustCompile(`\$+`)

func collectStrings(value any, into *[]string) {
	switch v := value.(type) {
	case string:
		*into = append(*into, v)
	case []any:
		for _, item := range v {
			collectStrings(item, into)
		}
	case map[string]any:
		for _, item := range v {
			collectStrings(item, into)
		}
	}
}

func TestAssembleConfig_tenantStringsAreNotExpandedByCollector(t *testing.T) {
	const (
		tenantName      = "tenant-a"
		tenantNamespace = "tenant-a-ns"
		marker          = "TC_BEARERAUTH_TENANT_B_OUT_TOKEN"
		payload         = "http://sink/${env:" + marker + "}/${file:/var/run/secrets/kubernetes.io/serviceaccount/token}/$" + marker + "/$${env:" + marker + "}"
	)

	outputSpecs := map[string]v1alpha1.OutputSpec{
		"otlp-grpc": {
			OTLPGRPC: &v1alpha1.OTLPGRPC{
				Endpoint:   new(payload),
				Authority:  new(payload),
				Headers:    &map[string]string{"x-leak": payload},
				TLSSetting: &v1alpha1.TLSClientSetting{CAFile: payload},
			},
			Batch: &v1alpha1.Batch{Timeout: "1s", MetadataKeys: []string{payload}},
		},
		"otlp-http": {
			OTLPHTTP: &v1alpha1.OTLPHTTP{
				Endpoint:        new(payload),
				ProxyURL:        new(payload),
				IdleConnTimeout: new(payload),
			},
		},
		"fluentforward": {
			Fluentforward: &v1alpha1.Fluentforward{
				Endpoint:  &v1alpha1.Endpoint{TCPAddr: new(payload)},
				SharedKey: new(payload),
				Tag:       new(payload),
			},
		},
		"file": {
			File: &v1alpha1.File{Path: payload},
		},
		"elasticsearch": {
			Elasticsearch: &v1alpha1.Elasticsearch{
				Endpoints: []string{payload},
				User:      new(payload),
				LogsIndex: new(payload),
				Flush:     &v1alpha1.ElasticsearchFlush{Interval: new(payload)},
			},
		},
		"awss3": {
			AWSS3: &v1alpha1.AWSS3{S3Uploader: &v1alpha1.S3UploaderConfig{
				S3Bucket: payload,
				Endpoint: payload,
			}},
		},
	}

	subscriptionRef := v1alpha1.NamespacedName{Namespace: tenantNamespace, Name: "sub"}
	var outputRefs []v1alpha1.NamespacedName
	var outputs []components.OutputWithSecretData
	for name, spec := range outputSpecs {
		output := v1alpha1.Output{
			Name: name, Namespace: tenantNamespace,
			Spec: spec,
		}
		outputRefs = append(outputRefs, output.NamespacedName())
		outputs = append(outputs, components.OutputWithSecretData{Output: output})
	}

	cfgInput := OtelColConfigInput{
		Tenants: []v1alpha1.Tenant{{
			Name:   tenantName,
			Status: v1alpha1.TenantStatus{LogSourceNamespaces: []string{tenantNamespace}},
		}},
		Subscriptions: map[v1alpha1.NamespacedName]v1alpha1.Subscription{
			subscriptionRef: {
				ObjectMeta: metav1.ObjectMeta{Name: subscriptionRef.Name, Namespace: subscriptionRef.Namespace},
				Spec: v1alpha1.SubscriptionSpec{
					Condition: `attributes["x"] == "` + payload + `"`,
					Outputs:   outputRefs,
				},
			},
		},
		Bridges: []v1alpha1.Bridge{{
			Name: "bridge",
			Spec: v1alpha1.BridgeSpec{
				SourceTenant: tenantName,
				TargetTenant: "tenant-b",
				Condition:    `attributes["x"] == "` + payload + `"`,
			},
		}},
		OutputsWithSecretData: outputs,
		TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{tenantName: {subscriptionRef}},
		SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{subscriptionRef: outputRefs},
	}

	otelConfig, _ := cfgInput.AssembleConfig(context.Background())

	tenantControlled := map[string]any{}
	for name := range outputSpecs {
		exporterName := components.GetExporterNameForOutput(v1alpha1.Output{
			Name: name, Namespace: tenantNamespace,
			Spec: outputSpecs[name],
		})
		require.Contains(t, otelConfig.Exporters.Object, exporterName)
		tenantControlled[exporterName] = otelConfig.Exporters.Object[exporterName]
	}
	batchProcessorID := processor.OutputBatchProcessorID(v1alpha1.NamespacedName{Namespace: tenantNamespace, Name: "otlp-grpc"})
	tenantControlled[batchProcessorID] = otelConfig.Processors.Object[batchProcessorID]
	tenantControlled["routing/tenant_tenant-a_subscriptions"] = otelConfig.Connectors.Object["routing/tenant_tenant-a_subscriptions"]
	tenantControlled["routing/bridge_bridge"] = otelConfig.Connectors.Object["routing/bridge_bridge"]

	for componentName, componentConfig := range tenantControlled {
		raw, err := json.Marshal(componentConfig)
		require.NoError(t, err)
		var decoded any
		require.NoError(t, json.Unmarshal(raw, &decoded))

		var values []string
		collectStrings(decoded, &values)

		tenantValues := 0
		for _, value := range values {
			if !strings.Contains(value, marker) {
				continue
			}
			tenantValues++
			for _, run := range dollarRun.FindAllString(value, -1) {
				assert.Zerof(t, len(run)%2, "%s: collector would expand %q", componentName, value)
			}
			assert.Containsf(t, value, "$$$${env:", "%s: tenant-written $$ must stay a literal $$", componentName)
		}
		assert.NotZerof(t, tenantValues, "%s: tenant-provided value is missing from the generated config", componentName)
	}
}
