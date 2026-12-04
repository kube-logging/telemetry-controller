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

// The collector rejects a max_size below min_size, and an unset size takes the collector's default:
// min_size 8192 and no max_size, or min_size 1000000 and max_size 5000000 for Elasticsearch.
func TestUnsetBatchSizeFitsTheSizeFromTheOutput(t *testing.T) {
	otlp := func(batch v1alpha1.QueueBatch) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{OTLPGRPC: &v1alpha1.OTLPGRPC{QueueConfig: &v1alpha1.QueueSettings{Batch: &batch}}}
	}
	elasticsearch := func(elasticsearch v1alpha1.Elasticsearch) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{Elasticsearch: &elasticsearch}
	}

	tests := map[string]struct {
		output v1alpha1.OutputSpec
		want   map[string]any
	}{
		"a max_size below the collector's default min_size brings min_size down with it": {
			output: otlp(v1alpha1.QueueBatch{MaxSize: new(8191)}),
			want:   map[string]any{"min_size": 8191.0, "max_size": 8191.0},
		},
		"a max_size at the collector's default leaves min_size to the collector": {
			output: otlp(v1alpha1.QueueBatch{MaxSize: new(8192)}),
			want:   map[string]any{"max_size": 8192.0},
		},
		"a max_size of 0 is no limit": {
			output: otlp(v1alpha1.QueueBatch{MaxSize: new(0)}),
			want:   map[string]any{"max_size": 0.0},
		},
		"a min_size from the output is kept": {
			output: otlp(v1alpha1.QueueBatch{MinSize: new(10), MaxSize: new(100)}),
			want:   map[string]any{"min_size": 10.0, "max_size": 100.0},
		},
		"elasticsearch has the larger default": {
			output: elasticsearch(v1alpha1.Elasticsearch{QueueConfig: &v1alpha1.QueueSettings{Batch: &v1alpha1.QueueBatch{MaxSize: new(999_999)}}}),
			want:   map[string]any{"min_size": 999_999.0, "max_size": 999_999.0},
		},
		"elasticsearch at its default leaves min_size to the collector": {
			output: elasticsearch(v1alpha1.Elasticsearch{QueueConfig: &v1alpha1.QueueSettings{Batch: &v1alpha1.QueueBatch{MaxSize: new(1_000_000)}}}),
			want:   map[string]any{"max_size": 1_000_000.0},
		},
		"a max_size that comes from elasticsearch flush.bytes counts too": {
			output: elasticsearch(v1alpha1.Elasticsearch{Flush: &v1alpha1.ElasticsearchFlush{Bytes: new(500_000)}}),
			want:   map[string]any{"min_size": 500_000.0, "max_size": 500_000.0},
		},
		"a min_size above elasticsearch's default max_size brings max_size up with it": {
			output: elasticsearch(v1alpha1.Elasticsearch{QueueConfig: &v1alpha1.QueueSettings{Batch: &v1alpha1.QueueBatch{MinSize: new(5_000_001)}}}),
			want:   map[string]any{"min_size": 5_000_001.0, "max_size": 5_000_001.0},
		},
		"a min_size at elasticsearch's default max_size leaves max_size to the collector": {
			output: elasticsearch(v1alpha1.Elasticsearch{QueueConfig: &v1alpha1.QueueSettings{Batch: &v1alpha1.QueueBatch{MinSize: new(5_000_000)}}}),
			want:   map[string]any{"min_size": 5_000_000.0},
		},
		"other exporters have no default max_size": {
			output: otlp(v1alpha1.QueueBatch{MinSize: new(100_000_000)}),
			want:   map[string]any{"min_size": 100_000_000.0},
		},
		"elasticsearch flush.bytes below the min_size from the output is not applied, as batch settings win": {
			output: elasticsearch(v1alpha1.Elasticsearch{
				QueueConfig: &v1alpha1.QueueSettings{Batch: &v1alpha1.QueueBatch{MinSize: new(2_000_000)}},
				Flush:       &v1alpha1.ElasticsearchFlush{Bytes: new(1_000_000)},
			}),
			want: map[string]any{"min_size": 2_000_000.0},
		},
		"elasticsearch flush.bytes at the min_size from the output is applied": {
			output: elasticsearch(v1alpha1.Elasticsearch{
				QueueConfig: &v1alpha1.QueueSettings{Batch: &v1alpha1.QueueBatch{MinSize: new(2_000_000)}},
				Flush:       &v1alpha1.ElasticsearchFlush{Bytes: new(2_000_000)},
			}),
			want: map[string]any{"min_size": 2_000_000.0, "max_size": 2_000_000.0},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			queue, _ := generatedExporter(t, tt.output)["sending_queue"].(map[string]any)

			assert.Equal(t, tt.want, queue["batch"])
		})
	}
}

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
