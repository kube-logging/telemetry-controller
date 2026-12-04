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

package processor

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

// The collector reads an empty timeout as an invalid duration and rejects its whole config.
func TestBatchWithoutTimeoutLeavesTheKeyOut(t *testing.T) {
	generated := GenerateBatchProcessorForOutput(v1alpha1.Batch{SendBatchSize: 100})

	assert.Equal(t, map[string]any{"send_batch_size": uint32(100)}, generated)
}

// The collector rejects a send_batch_max_size below send_batch_size, and an unset send_batch_size takes the collector's default, 8192.
func TestBatchSizeFollowsASmallMaxSize(t *testing.T) {
	tests := map[string]struct {
		batch v1alpha1.Batch
		want  map[string]any
	}{
		"a max size below the collector's default size brings the size down with it": {
			batch: v1alpha1.Batch{SendBatchMaxSize: 8191},
			want:  map[string]any{"send_batch_size": uint32(8191), "send_batch_max_size": uint32(8191)},
		},
		"a max size at the collector's default leaves the size to the collector": {
			batch: v1alpha1.Batch{SendBatchMaxSize: 8192},
			want:  map[string]any{"send_batch_max_size": uint32(8192)},
		},
		"a size from the output is kept": {
			batch: v1alpha1.Batch{SendBatchSize: 10, SendBatchMaxSize: 100},
			want:  map[string]any{"send_batch_size": uint32(10), "send_batch_max_size": uint32(100)},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, GenerateBatchProcessorForOutput(tt.batch))
		})
	}
}
