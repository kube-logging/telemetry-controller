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
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/processor"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/validator"
)

func TestGeneratedConfigPassesTheControllersValidation(t *testing.T) {
	cfgInput := inputWithOneOutputPerTenant(map[string]v1alpha1.OutputSpec{
		"tenant-a": {OTLPGRPC: &v1alpha1.OTLPGRPC{}, Batch: &v1alpha1.Batch{Timeout: "1s"}},
	})

	otelConfig, _ := cfgInput.AssembleConfig(t.Context())

	assert.NoError(t, validator.ValidateAssembledConfig(otelConfig))
}

func TestBasicAuthOutputReferencesItsOwnBasicAuthExtension(t *testing.T) {
	cfgInput := inputWithOneOutputPerTenant(map[string]v1alpha1.OutputSpec{"tenant-a": {
		OTLPGRPC: &v1alpha1.OTLPGRPC{},
		Authentication: &v1alpha1.OutputAuth{
			BasicAuth: &v1alpha1.BasicAuthConfig{SecretRef: &corev1.SecretReference{Name: "credentials"}},
		},
	}})

	otelConfig, _ := cfgInput.AssembleConfig(t.Context())

	exporterConfig, _ := otelConfig.Exporters.Object["otlp_grpc/tenant-a_out"].(map[string]any)
	auth, _ := exporterConfig["auth"].(map[string]any)
	authenticator := auth["authenticator"]
	assert.Equal(t, "basic_auth/tenant-a_out", authenticator)
	assert.Contains(t, otelConfig.Extensions.Object, authenticator)
	assert.Contains(t, otelConfig.Service.Extensions, authenticator)
}

func TestOutputsWithTheSameNameInTwoNamespacesStayApart(t *testing.T) {
	specs := map[string]v1alpha1.OutputSpec{
		"tenant-a": {OTLPGRPC: &v1alpha1.OTLPGRPC{}, Batch: &v1alpha1.Batch{Timeout: "1s"}},
		"tenant-b": {OTLPGRPC: &v1alpha1.OTLPGRPC{}, Batch: &v1alpha1.Batch{Timeout: "9s"}},
	}
	cfgInput := inputWithOneOutputPerTenant(specs)

	otelConfig, _ := cfgInput.AssembleConfig(t.Context())

	for tenant, spec := range specs {
		processors := outputPipelineProcessors(t, otelConfig, tenant)

		assert.Equalf(t, map[string]any{"timeout": spec.Batch.Timeout}, processors["batch"],
			"%s must batch with its own settings", tenant)
		assert.Equalf(t, processor.GenerateOutputExporterNameProcessor("otlp_grpc/"+tenant+"_out"), processors["attributes"],
			"%s must label records with its own exporter", tenant)
	}
}

func TestTenantsWithTheSameTransformNameRunTheirOwnStatements(t *testing.T) {
	cfgInput := inputWithOneOutputPerTenant(map[string]v1alpha1.OutputSpec{
		"tenant-a": {OTLPGRPC: &v1alpha1.OTLPGRPC{}},
		"tenant-b": {OTLPGRPC: &v1alpha1.OTLPGRPC{}},
	})
	for i, tenant := range cfgInput.Tenants {
		cfgInput.Tenants[i].Spec.Transform = v1alpha1.Transform{
			Name:          "parse",
			LogStatements: []v1alpha1.TransformStatement{{Statements: []string{`set(log.attributes["owner"], "` + tenant.Name + `")`}}},
		}
	}

	otelConfig, _ := cfgInput.AssembleConfig(t.Context())

	for _, tenant := range cfgInput.Tenants {
		assert.Equalf(t, processor.GenerateTransformProcessorForTenant(tenant), tenantPipelineProcessors(t, otelConfig, tenant.Name)["transform"],
			"%s must run its own statements", tenant.Name)
	}
}
