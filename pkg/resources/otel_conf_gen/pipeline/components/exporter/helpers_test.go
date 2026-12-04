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

package exporter

import (
	"testing"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

// relationsWithOutput wires one Output, default/out, into testTenantName.
func relationsWithOutput(spec v1alpha1.OutputSpec) components.ResourceRelations {
	output := v1alpha1.NamespacedName{Name: "out", Namespace: "default"}
	subscription := v1alpha1.NamespacedName{Name: "sub", Namespace: "default"}

	return components.ResourceRelations{
		Tenants: []v1alpha1.Tenant{{Name: testTenantName}},
		OutputsWithSecretData: []components.OutputWithSecretData{{
			Output: v1alpha1.Output{
				ObjectMeta: metav1.ObjectMeta{Name: output.Name, Namespace: output.Namespace},
				Spec:       spec,
			},
		}},
		TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{testTenantName: {subscription}},
		SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{subscription: {output}},
	}
}

// generatedExporter returns the exporter config generated for the Output default/out.
func generatedExporter(t *testing.T, spec v1alpha1.OutputSpec) map[string]any {
	t.Helper()

	relations := relationsWithOutput(spec)
	var exporters map[string]any
	switch {
	case spec.OTLPGRPC != nil:
		exporters = GenerateOTLPGRPCExporters(t.Context(), relations)
	case spec.Elasticsearch != nil:
		exporters = GenerateElasticsearchExporters(t.Context(), relations)
	default:
		t.Fatal("generatedExporter has no generator for this output type")
	}
	require.Len(t, exporters, 1)

	for _, config := range exporters {
		generated, isMap := config.(map[string]any)
		require.True(t, isMap)
		return generated
	}

	return nil
}
