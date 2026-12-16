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
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/validator"
)

// inputWithTenantsAAndB gives tenant-a and tenant-b a namespace, a Subscription and an Output each.
func inputWithTenantsAAndB() OtelColConfigInput {
	return inputWithOneOutputPerTenant(map[string]v1alpha1.OutputSpec{
		"tenant-a": {OTLPGRPC: &v1alpha1.OTLPGRPC{}},
		"tenant-b": {OTLPGRPC: &v1alpha1.OTLPGRPC{}},
	})
}

func journalAndAuditLogOf(tenant string) v1alpha1.NodeLogSource {
	return v1alpha1.NodeLogSource{
		Name: "node",
		Spec: v1alpha1.NodeLogSourceSpec{
			Tenant:   tenant,
			Journald: &v1alpha1.JournaldSource{},
			Files:    []v1alpha1.NodeLogFile{{Name: "audit", Include: []string{"/var/log/audit/audit.log"}}},
		},
	}
}

func TestNodeLogSource(t *testing.T) {
	tests := map[string]struct {
		source           v1alpha1.NodeLogSource
		tenantAHasNoPods bool
		wantTenantAReads []string
	}{
		"feeds the pipeline of its tenant, beside the tenant's pod logs": {
			source:           journalAndAuditLogOf("tenant-a"),
			wantTenantAReads: []string{"file_log/tenant-a", "file_log/node_audit", "journald/node"},
		},
		"is the only input of a tenant that selects no namespace": {
			source:           journalAndAuditLogOf("tenant-a"),
			tenantAHasNoPods: true,
			wantTenantAReads: []string{"file_log/node_audit", "journald/node"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			cfgInput := inputWithTenantsAAndB()
			cfgInput.NodeLogSources = []v1alpha1.NodeLogSource{tt.source}
			for i, tenant := range cfgInput.Tenants {
				if tt.tenantAHasNoPods && tenant.Name == "tenant-a" {
					cfgInput.Tenants[i].Status.LogSourceNamespaces = nil
				}
			}

			otelConfig, _ := cfgInput.AssembleConfig(t.Context())

			pipelines := otelConfig.Service.Pipelines
			assert.Equal(t, tt.wantTenantAReads, pipelines["logs/tenant_tenant-a"].Receivers)
			assert.Equal(t, []string{"file_log/tenant-b"}, pipelines["logs/tenant_tenant-b"].Receivers, "another tenant must not read the source")
			assert.ElementsMatch(t, append([]string{"file_log/tenant-b"}, tt.wantTenantAReads...), slices.Collect(maps.Keys(otelConfig.Receivers.Object)))
			assert.NoError(t, validator.ValidateAssembledConfig(otelConfig))
		})
	}
}

func TestNodeLogReceiversKeepTheirPositionsInTheStorageOfTheirTenant(t *testing.T) {
	cfgInput := inputWithTenantsAAndB()
	for i := range cfgInput.Tenants {
		cfgInput.Tenants[i].Spec.PersistenceConfig.EnableFileStorage = true
	}
	cfgInput.NodeLogSources = []v1alpha1.NodeLogSource{journalAndAuditLogOf("tenant-a")}

	otelConfig, _ := cfgInput.AssembleConfig(t.Context())

	for _, id := range []string{"journald/node", "file_log/node_audit"} {
		receiver, _ := otelConfig.Receivers.Object[id].(map[string]any)
		assert.Equal(t, "file_storage/tenant-a", receiver["storage"], id)
		assert.Contains(t, otelConfig.Service.Extensions, receiver["storage"], id)
	}
}
