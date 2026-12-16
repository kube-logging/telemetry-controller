// Copyright © 2024 Kube logging authors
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
	"strings"
	"testing"

	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	otelcolconfgen "github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/exporter"
)

func TestSetOtelCommonFieldsDefaults(t *testing.T) {
	tests := []struct {
		name                string
		initialCommonFields *otelv1beta1.OpenTelemetryCommonFields
		additionalArgs      map[string]string
		saName              string
		expectedResult      *otelv1beta1.OpenTelemetryCommonFields
		expectedError       error
	}{
		{
			name:                "Basic Initialization",
			initialCommonFields: &otelv1beta1.OpenTelemetryCommonFields{},
			additionalArgs: map[string]string{
				"key1": "value1",
			},
			saName: "test-sa",
			expectedResult: &otelv1beta1.OpenTelemetryCommonFields{
				Image:          axoflowOtelCollectorImageRef,
				ServiceAccount: "test-sa",
				Args: map[string]string{
					"key1": "value1",
				},
				VolumeMounts: []corev1.VolumeMount{
					{
						Name:      "varlog",
						ReadOnly:  true,
						MountPath: "/var/log",
					},
					{
						Name:      "varlibdockercontainers",
						ReadOnly:  true,
						MountPath: "/var/lib/docker/containers",
					},
				},
				Volumes: []corev1.Volume{
					{
						Name: "varlog",
						HostPath: &corev1.HostPathVolumeSource{
							Path: "/var/log",
						},
					},
					{
						Name: "varlibdockercontainers",
						HostPath: &corev1.HostPathVolumeSource{
							Path: "/var/lib/docker/containers",
						},
					},
				},
			},
			expectedError: nil,
		},
		{
			name: "Override Existing Args",
			initialCommonFields: &otelv1beta1.OpenTelemetryCommonFields{
				Args: map[string]string{
					"existingKey": "existingValue",
				},
			},
			additionalArgs: map[string]string{
				"existingKey": "value1",
			},
			saName: "test-sa",
			expectedResult: &otelv1beta1.OpenTelemetryCommonFields{
				Image:          axoflowOtelCollectorImageRef,
				ServiceAccount: "test-sa",
				Args: map[string]string{
					"existingKey": "value1",
				},
				VolumeMounts: []corev1.VolumeMount{
					{
						Name:      "varlog",
						ReadOnly:  true,
						MountPath: "/var/log",
					},
					{
						Name:      "varlibdockercontainers",
						ReadOnly:  true,
						MountPath: "/var/lib/docker/containers",
					},
				},
				Volumes: []corev1.Volume{
					{
						Name: "varlog",
						HostPath: &corev1.HostPathVolumeSource{
							Path: "/var/log",
						},
					},
					{
						Name: "varlibdockercontainers",
						HostPath: &corev1.HostPathVolumeSource{
							Path: "/var/lib/docker/containers",
						},
					},
				},
			},
			expectedError: nil,
		},
		{
			name:                "Nil Initial Fields",
			initialCommonFields: nil,
			additionalArgs: map[string]string{
				"key1": "value1",
			},
			saName:         "test-sa",
			expectedResult: nil,
			expectedError:  nil,
		},
		{
			name: "custom image",
			initialCommonFields: &otelv1beta1.OpenTelemetryCommonFields{
				Image: "custom-image:latest",
			},
			additionalArgs: map[string]string{},
			saName:         "test-sa",
			expectedResult: &otelv1beta1.OpenTelemetryCommonFields{
				Image:          "custom-image:latest",
				ServiceAccount: "test-sa",
				Args:           map[string]string{},
				VolumeMounts: []corev1.VolumeMount{
					{
						Name:      "varlog",
						ReadOnly:  true,
						MountPath: "/var/log",
					},
					{
						Name:      "varlibdockercontainers",
						ReadOnly:  true,
						MountPath: "/var/lib/docker/containers",
					},
				},
				Volumes: []corev1.Volume{
					{
						Name: "varlog",
						HostPath: &corev1.HostPathVolumeSource{
							Path: "/var/log",
						},
					},
					{
						Name: "varlibdockercontainers",
						HostPath: &corev1.HostPathVolumeSource{
							Path: "/var/lib/docker/containers",
						},
					},
				},
			},
			expectedError: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var commonFieldsCopy *otelv1beta1.OpenTelemetryCommonFields
			if tt.initialCommonFields != nil {
				commonFieldsCopy = tt.initialCommonFields.DeepCopy()
			}
			setOtelCommonFieldsDefaults(commonFieldsCopy, tt.additionalArgs, tt.saName)

			assert.Equal(t, tt.expectedResult, commonFieldsCopy)
		})
	}
}

func TestSetOtelCommonFieldsDefaults_FeatureGates(t *testing.T) {
	const generated = "-processor.k8sattributes.DontEmitV0K8sConventions,transform.flatten.logs"

	tests := map[string]struct {
		userGates string
		want      string
	}{
		"without user gates the generated ones are used": {
			userGates: "",
			want:      generated,
		},
		"user gates are kept next to the generated ones": {
			userGates: "service.profilesSupport",
			want:      "service.profilesSupport," + generated,
		},
		"a gate the user set is not overridden": {
			userGates: "processor.k8sattributes.DontEmitV0K8sConventions",
			want:      "processor.k8sattributes.DontEmitV0K8sConventions,transform.flatten.logs",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			commonFields := &otelv1beta1.OpenTelemetryCommonFields{}
			if tt.userGates != "" {
				commonFields.Args = map[string]string{otelcolconfgen.FeatureGatesArg: tt.userGates}
			}

			setOtelCommonFieldsDefaults(commonFields, map[string]string{otelcolconfgen.FeatureGatesArg: generated}, "sa")

			assert.Equal(t, tt.want, commonFields.Args[otelcolconfgen.FeatureGatesArg])
		})
	}
}

func TestSetOtelCommonFieldsDefaults_LeavesTheCollectorArgsUntouched(t *testing.T) {
	collectorArgs := map[string]string{otelcolconfgen.FeatureGatesArg: "service.profilesSupport"}
	commonFields := &otelv1beta1.OpenTelemetryCommonFields{Args: collectorArgs}

	setOtelCommonFieldsDefaults(commonFields, map[string]string{otelcolconfgen.FeatureGatesArg: "transform.flatten.logs"}, "sa")

	assert.Equal(t, map[string]string{otelcolconfgen.FeatureGatesArg: "service.profilesSupport"}, collectorArgs)
}

func TestIsAxoflowDistribution(t *testing.T) {
	tests := []struct {
		name     string
		image    string
		expected bool
	}{
		{name: "Empty image uses axoflow default", image: "", expected: true},
		{name: "Default axoflow image", image: axoflowOtelCollectorImageRef, expected: true},
		{name: "Custom axoflow tag", image: axoflowOtelCollectorImageRepo + "/axoflow-otel-collector:dev", expected: true},
		{name: "Upstream collector image", image: "otel/opentelemetry-collector-contrib:0.152.0", expected: false},
		{name: "Unrelated custom image", image: "ghcr.io/example/custom-collector:1.0.0", expected: false},
		{name: "Lookalike repo is not axoflow distribution", image: axoflowOtelCollectorImageRepo + "-fork:latest", expected: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, isAxoflowDistribution(tt.image))
		})
	}
}

func TestIsConditionCheckAuthoritative(t *testing.T) {
	tests := map[string]struct {
		otelCommonFields *otelv1beta1.OpenTelemetryCommonFields
		want             bool
	}{
		"the default image without own feature gates is checked": {
			otelCommonFields: nil,
			want:             true,
		},
		"common fields without an image are checked": {
			otelCommonFields: &otelv1beta1.OpenTelemetryCommonFields{},
			want:             true,
		},
		"the default image set explicitly is checked": {
			otelCommonFields: &otelv1beta1.OpenTelemetryCommonFields{Image: axoflowOtelCollectorImageRef},
			want:             true,
		},
		"another tag of the default image is skipped": {
			otelCommonFields: &otelv1beta1.OpenTelemetryCommonFields{Image: axoflowOtelCollectorImageRepo + "/axoflow-otel-collector:dev"},
			want:             false,
		},
		"an own feature gate is skipped": {
			otelCommonFields: &otelv1beta1.OpenTelemetryCommonFields{Args: map[string]string{otelcolconfgen.FeatureGatesArg: "+example.gate"}},
			want:             false,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			collector := &v1alpha1.Collector{Spec: v1alpha1.CollectorSpec{OtelCommonFields: tt.otelCommonFields}}
			assert.Equal(t, tt.want, isConditionCheckAuthoritative(collector))
		})
	}
}

func TestValidateSubscriptionsAndBridges_bridgeCondition(t *testing.T) {
	tests := map[string]struct {
		condition       string
		checkConditions bool
		wantErr         string
	}{
		"a condition that the routing connector rejects fails the bridge": {
			condition:       `IsMatch(body, "x")`,
			checkConditions: true,
			wantErr:         "bridge a-to-b has an invalid condition",
		},
		"a condition that the routing connector accepts passes": {
			condition:       `IsMatch(log.body, "x")`,
			checkConditions: true,
		},
		"a condition is not judged where the check is not authoritative": {
			condition:       `IsMatch(body, "x")`,
			checkConditions: false,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			tenants := []v1alpha1.Tenant{{Name: "a"}, {Name: "b"}}
			subscriptions := map[v1alpha1.NamespacedName]v1alpha1.Subscription{}
			bridges := []v1alpha1.Bridge{{
				Name: "a-to-b",
				Spec: v1alpha1.BridgeSpec{SourceTenant: "a", TargetTenant: "b", Condition: tt.condition},
			}}

			err := validateSubscriptionsAndBridges(&tenants, &subscriptions, &bridges, tt.checkConditions)

			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestHandleVolumes_fileOutputStaysInItsOwnDirectory(t *testing.T) {
	const namespace = "tenant-a"

	fileOutput := func(name, path string) components.OutputWithSecretData {
		return components.OutputWithSecretData{Output: v1alpha1.Output{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       v1alpha1.OutputSpec{File: &v1alpha1.File{Path: path}},
		}}
	}
	outputs := []components.OutputWithSecretData{
		fileOutput("host-dir", "/var/tmp/tc-probe/out.json"),
		fileOutput("traversal", "../../../etc/cron.d/job"),
		fileOutput("shell", "/tmp/x; touch /pwned; /out.json"),
		fileOutput("same-dir", "/var/tmp/tc-probe/other.json"),
	}

	commonFields := &otelv1beta1.OpenTelemetryCommonFields{}
	handleVolumes(commonFields, nil, outputs, "")

	expectedDirs := make([]string, 0, len(outputs))
	for _, output := range outputs {
		expectedDirs = append(expectedDirs, exporter.FileExporterBaseDirectory+"/"+namespace+"/"+output.Output.Name)
	}

	hostPaths := make([]string, 0, len(commonFields.Volumes))
	for _, volume := range commonFields.Volumes {
		hostPaths = append(hostPaths, volume.HostPath.Path)
	}
	assert.ElementsMatch(t, expectedDirs, hostPaths, "each file output gets only its own host directory")

	mountPaths := make([]string, 0, len(commonFields.VolumeMounts))
	for _, mount := range commonFields.VolumeMounts {
		mountPaths = append(mountPaths, mount.MountPath)
	}
	assert.ElementsMatch(t, expectedDirs, mountPaths)

	if assert.Len(t, commonFields.InitContainers, 1) {
		script := strings.Join(commonFields.InitContainers[0].Args, " ")
		assert.NotContains(t, script, "-R", "permissions must not be changed recursively")
		for _, tenantText := range []string{"tc-probe", "cron.d", "pwned", ";"} {
			assert.NotContains(t, script, tenantText, "tenant-provided path must not reach the init container shell")
		}
		for _, dir := range expectedDirs {
			assert.Contains(t, script, "chmod 777 "+dir)
		}
	}
}

func TestHandleVolumes_initContainerImage(t *testing.T) {
	tests := []struct {
		name          string
		image         string
		expectedImage string
	}{
		{name: "Unset image defaults to busybox", image: "", expectedImage: "busybox"},
		{name: "Set image is used", image: "registry.local/busybox:1.36", expectedImage: "registry.local/busybox:1.36"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outputs := []components.OutputWithSecretData{{Output: v1alpha1.Output{
				ObjectMeta: metav1.ObjectMeta{Name: "file-out", Namespace: "tenant-a"},
				Spec:       v1alpha1.OutputSpec{File: &v1alpha1.File{Path: "/var/tmp/out.json"}},
			}}}

			commonFields := &otelv1beta1.OpenTelemetryCommonFields{}
			handleVolumes(commonFields, nil, outputs, tt.image)

			if assert.Len(t, commonFields.InitContainers, 1) {
				assert.Equal(t, tt.expectedImage, commonFields.InitContainers[0].Image)
			}
		})
	}
}
