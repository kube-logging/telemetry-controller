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

package storage

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

func TestFileStorageExtensionRendersOnlyTheOptionsThatAreSet(t *testing.T) {
	tests := map[string]struct {
		config v1alpha1.PersistenceConfig
		want   map[string]any
	}{
		"nothing set renders as before": {
			config: v1alpha1.PersistenceConfig{EnableFileStorage: true, Directory: "/data"},
			want:   map[string]any{"create_directory": true, "directory": "/data"},
		},
		"fsync set renders fsync": {
			config: v1alpha1.PersistenceConfig{EnableFileStorage: true, Directory: "/data", Fsync: true},
			want:   map[string]any{"create_directory": true, "directory": "/data", "fsync": true},
		},
		"recreate set renders recreate": {
			config: v1alpha1.PersistenceConfig{EnableFileStorage: true, Directory: "/data", Recreate: true},
			want:   map[string]any{"create_directory": true, "directory": "/data", "recreate": true},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, GenerateFileStorageExtensionForTenant(tt.config, "tenant"))
		})
	}
}
