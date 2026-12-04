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

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/processor"
)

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
