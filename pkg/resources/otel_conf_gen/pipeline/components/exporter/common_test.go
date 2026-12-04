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

	"github.com/stretchr/testify/assert"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

func TestRetryFactors(t *testing.T) {
	withDefaults := func(retry map[string]any) map[string]any {
		retry["enabled"] = true
		retry["max_elapsed_time"] = "0s"
		return retry
	}

	tests := map[string]struct {
		retry v1alpha1.BackOffConfig
		want  any
	}{
		"a factor reaches the collector as a number": {
			retry: v1alpha1.BackOffConfig{Multiplier: new("1.5"), RandomizationFactor: new("0.5")},
			want:  withDefaults(map[string]any{"multiplier": 1.5, "randomization_factor": 0.5}),
		},
		"the ends of the collector's range are kept": {
			retry: v1alpha1.BackOffConfig{Multiplier: new("0"), RandomizationFactor: new("1")},
			want:  withDefaults(map[string]any{"multiplier": 0.0, "randomization_factor": 1.0}),
		},
		"leading zeros do not cost the output its exporter": {
			retry: v1alpha1.BackOffConfig{Multiplier: new("01")},
			want:  withDefaults(map[string]any{"multiplier": 1.0}),
		},
		"a factor that is not a number is left to the collector's default": {
			retry: v1alpha1.BackOffConfig{Multiplier: new("fast"), RandomizationFactor: new("")},
			want:  withDefaults(map[string]any{}),
		},
		"a factor outside the collector's range is left to the collector's default": {
			retry: v1alpha1.BackOffConfig{Multiplier: new("-1"), RandomizationFactor: new("1.5")},
			want:  withDefaults(map[string]any{}),
		},
		"a factor that is not a finite number is left to the collector's default": {
			retry: v1alpha1.BackOffConfig{Multiplier: new("1e400"), RandomizationFactor: new("NaN")},
			want:  withDefaults(map[string]any{}),
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			relations := relationsWithOutput(v1alpha1.OutputSpec{OTLPGRPC: &v1alpha1.OTLPGRPC{RetryConfig: &tt.retry}})

			exporters := GenerateOTLPGRPCExporters(t.Context(), relations)

			var got any
			if config, generated := exporters["otlp_grpc/default_out"].(map[string]any); generated {
				got = config["retry_on_failure"]
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
