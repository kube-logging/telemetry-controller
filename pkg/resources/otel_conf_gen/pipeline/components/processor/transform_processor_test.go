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
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

// The collector infers the context of a statement group only when the key is absent; an empty context is an error.
func TestTransformStatementWithoutContextLeavesTheKeyOut(t *testing.T) {
	tenant := v1alpha1.Tenant{Spec: v1alpha1.TenantSpec{Transform: v1alpha1.Transform{
		Name:          "parse",
		LogStatements: []v1alpha1.TransformStatement{{Statements: []string{`set(log.attributes["a"], "b")`}}},
	}}}

	raw, err := json.Marshal(GenerateTransformProcessorForTenant(tenant))
	require.NoError(t, err)

	var generated struct {
		LogStatements []map[string]any `json:"log_statements"`
	}
	require.NoError(t, json.Unmarshal(raw, &generated))
	require.Len(t, generated.LogStatements, 1)
	assert.NotContains(t, generated.LogStatements[0], "context")
}
