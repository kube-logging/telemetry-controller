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

package receiver

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

func journalSource(journald v1alpha1.JournaldSource) v1alpha1.NodeLogSource {
	return v1alpha1.NodeLogSource{
		Name: "node",
		Spec: v1alpha1.NodeLogSourceSpec{Tenant: "tenant-a", Journald: &journald},
	}
}

func TestGenerateNodeLogReceivers_journal(t *testing.T) {
	source := journalSource(v1alpha1.JournaldSource{Priority: "info", StartAt: v1alpha1.StartAtEnd})

	receivers := GenerateNodeLogReceivers(source, false, v1alpha1.Tenant{Name: "tenant-a"})

	assert.Equal(t, map[string]any{
		"journald/node": map[string]any{
			"journalctl_path": "/usr/bin/journalctl",
			"all":             true,
			"priority":        "info",
			"start_at":        "end",
			"retry_on_failure": map[string]any{
				"enabled":          true,
				"max_elapsed_time": "0s",
			},
			"operators": []map[string]any{
				{
					"type":       "severity_parser",
					"if":         "body.PRIORITY != nil",
					"parse_from": "body.PRIORITY",
					"mapping": map[string]any{
						"fatal":  "0",
						"error3": "1",
						"error2": "2",
						"error":  "3",
						"warn":   "4",
						"info2":  "5",
						"info":   "6",
						"debug":  "7",
					},
				},
				{"type": "add", "field": `resource["k8s.node.name"]`, "value": `EXPR(env("KUBE_NODE_NAME"))`},
				{"type": "add", "field": `resource["node_log_source.name"]`, "value": "node"},
				{"type": "add", "field": `resource["node_log_source.type"]`, "value": "journald"},
			},
		},
	}, receivers)
}

func TestGenerateNodeLogReceivers_journalSelection(t *testing.T) {
	source := journalSource(v1alpha1.JournaldSource{
		Units:    []string{"kubelet.service", "containerd.service"},
		Priority: "debug",
		StartAt:  v1alpha1.StartAtBeginning,
	})

	receivers := GenerateNodeLogReceivers(source, false, v1alpha1.Tenant{Name: "tenant-a"})

	journald := receivers["journald/node"].(map[string]any)
	assert.Equal(t, []string{"kubelet.service", "containerd.service"}, journald["units"])
	assert.Equal(t, "debug", journald["priority"])
	assert.Equal(t, "beginning", journald["start_at"])
}

func fileSource(files ...v1alpha1.NodeLogFile) v1alpha1.NodeLogSource {
	return v1alpha1.NodeLogSource{
		Name: "node",
		Spec: v1alpha1.NodeLogSourceSpec{Tenant: "tenant-a", Files: files},
	}
}

func TestGenerateNodeLogReceivers_file(t *testing.T) {
	source := fileSource(v1alpha1.NodeLogFile{
		Name:    "audit",
		Include: []string{"/var/log/audit/audit.log", "/var/log/audit/*.log"},
		StartAt: v1alpha1.StartAtEnd,
	})

	receivers := GenerateNodeLogReceivers(source, false, v1alpha1.Tenant{Name: "tenant-a"})

	assert.Equal(t, map[string]any{
		"file_log/node_audit": map[string]any{
			"include":           []string{"/var/log/audit/audit.log", "/var/log/audit/*.log"},
			"exclude":           []string{"/var/log/pods/**", "/var/log/containers/**", "/var/log/journal/**"},
			"start_at":          "end",
			"include_file_path": true,
			"include_file_name": false,
			"retry_on_failure": map[string]any{
				"enabled":          true,
				"max_elapsed_time": "0s",
			},
			"operators": []map[string]any{
				{"type": "add", "field": `resource["k8s.node.name"]`, "value": `EXPR(env("KUBE_NODE_NAME"))`},
				{"type": "add", "field": `resource["node_log_source.name"]`, "value": "node"},
				{"type": "add", "field": `resource["node_log_source.type"]`, "value": "file"},
				{"type": "add", "field": `resource["node_log_source.file"]`, "value": "audit"},
			},
		},
	}, receivers)
}

func TestGenerateNodeLogReceivers_fileReadFromItsStart(t *testing.T) {
	source := fileSource(v1alpha1.NodeLogFile{Name: "setup", Include: []string{"/var/log/setup.log"}, StartAt: v1alpha1.StartAtBeginning})

	receivers := GenerateNodeLogReceivers(source, false, v1alpha1.Tenant{Name: "tenant-a"})

	assert.Equal(t, "beginning", receivers["file_log/node_setup"].(map[string]any)["start_at"])
}

// Helm does not update CRDs, so a stored object can predate the admission rules.
func TestGenerateNodeLogReceivers_pathsThatAdmissionWouldReject(t *testing.T) {
	source := fileSource(
		v1alpha1.NodeLogFile{Name: "mixed", Include: []string{
			"/var/log/app.log",
			"/var/log/app[.log",
			"/etc/shadow",
			"/var/logx/app.log",
			"/var/log/../etc/shadow",
			"/var/log/..",
		}},
		v1alpha1.NodeLogFile{Name: "outside", Include: []string{"/etc/shadow"}},
	)
	stored := source.DeepCopy()

	receivers := GenerateNodeLogReceivers(source, false, v1alpha1.Tenant{Name: "tenant-a"})

	assert.Equal(t, []string{"/var/log/app.log"}, receivers["file_log/node_mixed"].(map[string]any)["include"])
	assert.NotContains(t, receivers, "file_log/node_outside", "a receiver without a path makes the collector reject its config")
	assert.Equal(t, *stored, source, "the source comes from the informer cache")
}

func TestNodeLogPathRuleIsTheOneOfTheCRD(t *testing.T) {
	manifest, err := os.ReadFile("../../../../../../config/crd/bases/telemetry.kube-logging.dev_nodelogsources.yaml")
	require.NoError(t, err)
	var crd apiextensionsv1.CustomResourceDefinition
	require.NoError(t, yaml.Unmarshal(manifest, &crd))

	spec := crd.Spec.Versions[0].Schema.OpenAPIV3Schema.Properties["spec"]
	include := spec.Properties["files"].Items.Schema.Properties["include"]

	assert.Equal(t, include.Items.Schema.Pattern, nodeLogPath.String())
}

func TestGenerateNodeLogReceivers_readPositions(t *testing.T) {
	persistent := v1alpha1.Tenant{
		Name: "tenant-a",
		Spec: v1alpha1.TenantSpec{PersistenceConfig: v1alpha1.PersistenceConfig{EnableFileStorage: true}},
	}
	source := v1alpha1.NodeLogSource{
		Name: "node",
		Spec: v1alpha1.NodeLogSourceSpec{
			Tenant:   "tenant-a",
			Journald: &v1alpha1.JournaldSource{},
			Files:    []v1alpha1.NodeLogFile{{Name: "audit", Include: []string{"/var/log/audit/audit.log"}}},
		},
	}

	tests := map[string]struct {
		tenant     v1alpha1.Tenant
		dryRunMode bool
		want       any
	}{
		"are kept in the file storage of a tenant that has one": {tenant: persistent, want: "file_storage/tenant-a"},
		"are not kept for a tenant without file storage":        {tenant: v1alpha1.Tenant{Name: "tenant-a"}, want: nil},
		"are not kept in dry run, which turns persistence off":  {tenant: persistent, dryRunMode: true, want: nil},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			receivers := GenerateNodeLogReceivers(source, tt.dryRunMode, tt.tenant)

			assert.Len(t, receivers, 2)
			for id, receiver := range receivers {
				assert.Equal(t, tt.want, receiver.(map[string]any)["storage"], id)
			}
		})
	}
}
