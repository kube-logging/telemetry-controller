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

package manager

import (
	"testing"

	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

var (
	journalOfTheNode = v1alpha1.NodeLogSource{
		Name: "journal",
		Spec: v1alpha1.NodeLogSourceSpec{Tenant: "tenant-a", Journald: &v1alpha1.JournaldSource{}},
	}
	auditLogOfTheNode = v1alpha1.NodeLogSource{
		Name: "audit",
		Spec: v1alpha1.NodeLogSourceSpec{
			Tenant: "tenant-a",
			Files:  []v1alpha1.NodeLogFile{{Name: "audit", Include: []string{"/var/log/audit/audit.log"}}},
		},
	}
)

func collectorPod(dryRunMode bool, commonFields otelv1beta1.OpenTelemetryCommonFields, sources ...v1alpha1.NodeLogSource) otelv1beta1.OpenTelemetryCommonFields {
	collector := &v1alpha1.Collector{
		Name: "cluster",
		Spec: v1alpha1.CollectorSpec{
			ControlNamespace: "collector",
			DryRunMode:       &dryRunMode,
			OtelCommonFields: &commonFields,
		},
	}

	otelCollector, _ := (&CollectorManager{}).OtelCollector(collector, otelv1beta1.Config{}, nil, nil, nil, sources, "collector-sa")

	return otelCollector.Spec.OpenTelemetryCommonFields
}

func readOnlyHostMounts(t *testing.T, pod otelv1beta1.OpenTelemetryCommonFields) []string {
	t.Helper()

	hostPaths := map[string]string{}
	for _, volume := range pod.Volumes {
		require.NotNil(t, volume.HostPath, volume.Name)
		hostPaths[volume.Name] = volume.HostPath.Path
	}

	paths := make([]string, 0, len(pod.VolumeMounts))
	for _, mount := range pod.VolumeMounts {
		require.True(t, mount.ReadOnly, mount.Name)
		require.Equal(t, hostPaths[mount.Name], mount.MountPath, mount.Name)
		paths = append(paths, mount.MountPath)
	}

	return paths
}

func TestCollectorPodOfNodeLogSources(t *testing.T) {
	podLogs := []string{"/var/log", "/var/lib/docker/containers"}
	withJournalctl := append([]string{"/usr", "/lib", "/lib64", "/etc/machine-id", "/run/log/journal"}, podLogs...)

	tests := map[string]struct {
		sources    []v1alpha1.NodeLogSource
		dryRunMode bool
		want       []string
	}{
		"mounts what the journalctl of the node runs with, for a journald source": {
			sources: []v1alpha1.NodeLogSource{auditLogOfTheNode, journalOfTheNode},
			want:    withJournalctl,
		},
		"mounts the same in dry run, where the receiver starts journalctl too": {
			sources:    []v1alpha1.NodeLogSource{journalOfTheNode},
			dryRunMode: true,
			want:       withJournalctl,
		},
		"mounts nothing more for files, which are in the log directory": {
			sources: []v1alpha1.NodeLogSource{auditLogOfTheNode},
			want:    podLogs,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			pod := collectorPod(tt.dryRunMode, otelv1beta1.OpenTelemetryCommonFields{}, tt.sources...)

			assert.ElementsMatch(t, tt.want, readOnlyHostMounts(t, pod))
		})
	}
}

func TestJournalMountsCannotCreateTheMachineIDOfTheNode(t *testing.T) {
	pod := collectorPod(false, otelv1beta1.OpenTelemetryCommonFields{}, journalOfTheNode)

	for _, volume := range pod.Volumes {
		if volume.HostPath.Path == "/etc/machine-id" {
			assert.Equal(t, new(corev1.HostPathFile), volume.HostPath.Type)
			return
		}
	}
	assert.Fail(t, "the machine ID is not mounted")
}

func TestCollectorVolumeNamedLikeAJournalMountWins(t *testing.T) {
	ownLoader := corev1.Volume{Name: "journalctl-lib64", EmptyDir: &corev1.EmptyDirVolumeSource{}}

	pod := collectorPod(false, otelv1beta1.OpenTelemetryCommonFields{Volumes: []corev1.Volume{ownLoader}}, journalOfTheNode)

	assert.Contains(t, pod.Volumes, ownLoader)
	for _, mount := range pod.VolumeMounts {
		assert.NotEqual(t, "/lib64", mount.MountPath)
	}
}

// The node's /usr brings its setuid binaries into the pod.
func TestPrivilegeEscalationOfTheCollectorContainer(t *testing.T) {
	denied := &corev1.SecurityContext{AllowPrivilegeEscalation: new(false)}
	allowed := &corev1.SecurityContext{AllowPrivilegeEscalation: new(true)}
	privileged := &corev1.SecurityContext{Privileged: new(true)}
	sysAdmin := &corev1.SecurityContext{Capabilities: &corev1.Capabilities{Add: []corev1.Capability{"CAP_SYS_ADMIN"}}}

	tests := map[string]struct {
		source    v1alpha1.NodeLogSource
		collector *corev1.SecurityContext
		want      *corev1.SecurityContext
	}{
		"is denied once the journal is mounted": {
			source: journalOfTheNode,
			want:   denied,
		},
		"is denied beside the other settings of the Collector": {
			source:    journalOfTheNode,
			collector: &corev1.SecurityContext{ReadOnlyRootFilesystem: new(true)},
			want:      &corev1.SecurityContext{ReadOnlyRootFilesystem: new(true), AllowPrivilegeEscalation: new(false)},
		},
		"stays allowed where the Collector allows it": {
			source:    journalOfTheNode,
			collector: allowed,
			want:      allowed,
		},
		"is left to a privileged container, for which the API server refuses to deny it": {
			source:    journalOfTheNode,
			collector: privileged,
			want:      privileged,
		},
		"is left to a container with CAP_SYS_ADMIN, for which the API server refuses to deny it": {
			source:    journalOfTheNode,
			collector: sysAdmin,
			want:      sysAdmin,
		},
		"is not touched without the journal": {
			source: auditLogOfTheNode,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			given := tt.collector.DeepCopy()

			pod := collectorPod(false, otelv1beta1.OpenTelemetryCommonFields{SecurityContext: given}, tt.source)

			assert.Equal(t, tt.want, pod.SecurityContext)
			assert.Equal(t, tt.collector, given, "the Collector itself must stay as it was")
		})
	}
}

func TestCollectorKnowsItsNodeInDryRunToo(t *testing.T) {
	nodeName := corev1.EnvVar{
		Name:      "KUBE_NODE_NAME",
		ValueFrom: &corev1.EnvVarSource{FieldRef: &corev1.ObjectFieldSelector{FieldPath: "spec.nodeName"}},
	}

	for _, dryRunMode := range []bool{false, true} {
		assert.Contains(t, collectorPod(dryRunMode, otelv1beta1.OpenTelemetryCommonFields{}).Env, nodeName, "dry run: %t", dryRunMode)
	}
}
