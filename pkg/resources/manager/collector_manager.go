// Copyright © 2025 Kube logging authors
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
	"context"
	"crypto/sha256"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"emperror.dev/errors"
	"github.com/cisco-open/operator-tools/pkg/reconciler"
	"github.com/hashicorp/go-multierror"
	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	otelcolconfgen "github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/exporter"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension/storage"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/processor"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model/state"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/utils"
)

const (
	otelCollectorKind             = "OpenTelemetryCollector"
	defaultInitContainerImage     = "busybox"
	axoflowOtelCollectorImageRepo = "ghcr.io/axoflow/axoflow-otel-collector"
	axoflowOtelCollectorImageRef  = axoflowOtelCollectorImageRepo + "/axoflow-otel-collector:0.166.0-axoflow.0"
)

var (
	ErrTenantFailed = errors.New("tenant failed")
	ErrNoResources  = errors.New("there are no resources deployed that the collector(s) can use")
)

// CollectorManager manages collector resources
type CollectorManager struct {
	BaseManager
}

func (c *CollectorManager) BuildConfigInputForCollector(ctx context.Context, collector *v1alpha1.Collector) (otelcolconfgen.OtelColConfigInput, error) {
	tenantSubscriptionMap := make(map[string][]v1alpha1.NamespacedName)
	subscriptionOutputMap := make(map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName)
	var bridgesReferencedByTenant []v1alpha1.Bridge

	tenants, err := c.getTenantsMatchingSelectors(ctx, collector.Spec.TenantSelector)
	subscriptions := make(map[v1alpha1.NamespacedName]v1alpha1.Subscription)
	outputs := []components.OutputWithSecretData{}
	if err != nil {
		return otelcolconfgen.OtelColConfigInput{}, errors.Wrap(err, "failed listing tenants")
	}

	for _, tenant := range tenants {
		if tenant.Status.State == state.StateFailed {
			c.Info("tenant is in failed state, retrying later", "tenant", tenant.Name)
			return otelcolconfgen.OtelColConfigInput{}, ErrTenantFailed
		}

		subscriptionNames := tenant.Status.Subscriptions
		tenantSubscriptionMap[tenant.Name] = subscriptionNames
		for _, subsName := range subscriptionNames {
			queriedSubs := &v1alpha1.Subscription{}
			if err = c.Get(ctx, types.NamespacedName(subsName), queriedSubs); err != nil {
				return otelcolconfgen.OtelColConfigInput{}, errors.Wrapf(err, "failed getting subscriptions for tenant %s", tenant.Name)
			}
			subscriptions[subsName] = *queriedSubs
		}

		bridgeNames := tenant.Status.ConnectedBridges
		for _, bridgeName := range bridgeNames {
			queriedBridge := &v1alpha1.Bridge{}
			if err = c.Get(ctx, types.NamespacedName{Name: bridgeName}, queriedBridge); err != nil {
				return otelcolconfgen.OtelColConfigInput{}, errors.Wrapf(err, "failed getting bridges for tenant %s", tenant.Name)
			}
			bridgesReferencedByTenant = append(bridgesReferencedByTenant, *queriedBridge)
		}
	}

	for _, subscription := range subscriptions {
		outputNames := subscription.Status.Outputs
		subscriptionOutputMap[subscription.NamespacedName()] = outputNames
		for _, outputName := range outputNames {
			queriedOutput := &v1alpha1.Output{}
			if err = c.Get(ctx, types.NamespacedName(outputName), queriedOutput); err != nil {
				return otelcolconfgen.OtelColConfigInput{}, errors.Wrapf(err, "failed getting outputs for subscription %s", subscription.NamespacedName().String())
			}
			outputWithSecretData := components.OutputWithSecretData{
				Output: *queriedOutput,
			}

			if queriedOutput.Spec.Authentication != nil {
				outputSecret, err := components.QueryOutputSecretWithData(ctx, c.Client, queriedOutput)
				if err != nil {
					return otelcolconfgen.OtelColConfigInput{}, errors.Wrapf(err, "failed querying output secret for output %s", queriedOutput.NamespacedName().String())
				}
				outputWithSecretData.Secret = *outputSecret
			}
			outputs = append(outputs, outputWithSecretData)
		}
	}

	nodeLogSources, err := c.getNodeLogSourcesOfTenants(ctx, tenants)
	if err != nil {
		return otelcolconfgen.OtelColConfigInput{}, errors.Wrap(err, "failed listing node log sources")
	}

	var collectorImage string
	if collector.Spec.OtelCommonFields != nil {
		collectorImage = collector.Spec.OtelCommonFields.Image
	}

	return otelcolconfgen.OtelColConfigInput{
		Tenants:               tenants,
		Subscriptions:         subscriptions,
		Bridges:               bridgesReferencedByTenant,
		NodeLogSources:        nodeLogSources,
		OutputsWithSecretData: outputs,
		TenantSubscriptionMap: tenantSubscriptionMap,
		SubscriptionOutputMap: subscriptionOutputMap,
		Debug:                 utils.DerefOrZero(collector.Spec.Debug),
		DryRunMode:            utils.DerefOrZero(collector.Spec.DryRunMode),
		MemoryLimiter:         *collector.Spec.MemoryLimiter,
		EventsToLogs:          collector.Spec.EventsToLogs,
		IsAxoflowDistribution: isAxoflowDistribution(collectorImage),
	}, nil
}

func (c *CollectorManager) ValidateConfigInput(cfgInput otelcolconfgen.OtelColConfigInput) error {
	if cfgInput.IsEmpty() {
		return ErrNoResources
	}

	var result *multierror.Error
	if err := validateTenants(&cfgInput.Tenants); err != nil {
		result = multierror.Append(result, err)
	}
	if err := validateSubscriptionsAndBridges(&cfgInput.Tenants, &cfgInput.Subscriptions, &cfgInput.Bridges); err != nil {
		result = multierror.Append(result, err)
	}

	return result.ErrorOrNil()
}

func (c *CollectorManager) ReconcileRBAC(collector *v1alpha1.Collector, scheme *runtime.Scheme) (v1alpha1.NamespacedName, error) {
	errCR := c.reconcileClusterRole(collector, scheme)
	sa, errSA := c.reconcileServiceAccount(collector, scheme)
	errCRB := c.reconcileClusterRoleBinding(collector, scheme)
	if allErr := errors.Combine(errCR, errSA, errCRB); allErr != nil {
		return v1alpha1.NamespacedName{}, allErr
	}

	return sa, nil
}

func (c *CollectorManager) OtelCollector(collector *v1alpha1.Collector, otelConfig otelv1beta1.Config, additionalArgs map[string]string, tenants []v1alpha1.Tenant, outputs []components.OutputWithSecretData, nodeLogSources []v1alpha1.NodeLogSource, saName string) (*otelv1beta1.OpenTelemetryCollector, reconciler.DesiredState) {
	otelCollector := otelv1beta1.OpenTelemetryCollector{
		APIVersion: otelv1beta1.GroupVersion.String(),
		Kind:       otelCollectorKind,
		Name:       fmt.Sprintf("otelcollector-%s", collector.Name),
		Namespace:  collector.Spec.ControlNamespace,
		Spec: otelv1beta1.OpenTelemetryCollectorSpec{
			UpgradeStrategy:           "none",
			Config:                    otelConfig,
			Mode:                      otelv1beta1.ModeDaemonSet,
			OpenTelemetryCommonFields: *collector.Spec.OtelCommonFields,
		},
	}
	if !utils.DerefOrZero(collector.Spec.DryRunMode) {
		handleVolumes(&otelCollector.Spec.OpenTelemetryCommonFields, tenants, outputs, utils.DerefOrZero(collector.Spec.InitContainerImage))
	}
	if slices.ContainsFunc(nodeLogSources, collectsJournal) {
		mountHostPathsReadOnly(&otelCollector.Spec.OpenTelemetryCommonFields, journalctlHostPaths)
		otelCollector.Spec.SecurityContext = withoutPrivilegeEscalation(otelCollector.Spec.SecurityContext)
	}

	// k8s_attributes scopes its informer to this node, and the node log receivers set k8s.node.name from it.
	otelCollector.Spec.Env = append(otelCollector.Spec.Env, corev1.EnvVar{
		Name: processor.NodeNameEnvVar,
		ValueFrom: &corev1.EnvVarSource{
			FieldRef: &corev1.ObjectFieldSelector{
				FieldPath: "spec.nodeName",
			},
		},
	})
	setOtelCommonFieldsDefaults(&otelCollector.Spec.OpenTelemetryCommonFields, additionalArgs, saName)

	if memoryLimit := collector.Spec.GetMemoryLimit(); memoryLimit != nil {
		// Calculate 80% of the specified memory limit for GOMEMLIMIT
		goMemLimitPercent := 0.8
		goMemLimitValue := int64(math.Round(float64(memoryLimit.Value()) * goMemLimitPercent))
		goMemLimit := resource.NewQuantity(goMemLimitValue, resource.BinarySI)
		otelCollector.Spec.Env = append(otelCollector.Spec.Env, corev1.EnvVar{Name: "GOMEMLIMIT", Value: goMemLimit.String()})
	}

	for _, output := range outputs {
		if output.Output.Spec.Authentication == nil {
			continue
		}

		secretName := authSecretName(collector.Name)
		outputNamespacedName := output.Output.NamespacedName()
		if output.Output.Spec.Authentication.BasicAuth != nil {
			userVar, passVar := extension.BasicAuthEnvVarNames(outputNamespacedName)
			userKey, passKey := extension.BasicAuthSecretKeys(outputNamespacedName)
			otelCollector.Spec.Env = append(otelCollector.Spec.Env,
				corev1.EnvVar{
					Name: userVar,
					ValueFrom: &corev1.EnvVarSource{
						SecretKeyRef: &corev1.SecretKeySelector{
							Name: secretName,
							Key:  userKey,
						},
					},
				},
				corev1.EnvVar{
					Name: passVar,
					ValueFrom: &corev1.EnvVarSource{
						SecretKeyRef: &corev1.SecretKeySelector{
							Name: secretName,
							Key:  passKey,
						},
					},
				},
			)
		}
		if output.Output.Spec.Authentication.BearerAuth != nil {
			otelCollector.Spec.Env = append(otelCollector.Spec.Env, corev1.EnvVar{
				Name: extension.BearerAuthEnvVarName(outputNamespacedName),
				ValueFrom: &corev1.EnvVarSource{
					SecretKeyRef: &corev1.SecretKeySelector{
						Name: secretName,
						Key:  extension.BearerAuthSecretKey(outputNamespacedName),
					},
				},
			})
		}
	}

	beforeUpdateHook := reconciler.DesiredStateHook(func(current runtime.Object) error {
		if currentCollector, ok := current.(*otelv1beta1.OpenTelemetryCollector); ok {
			otelCollector.Finalizers = currentCollector.Finalizers
		} else {
			return errors.Errorf("unexpected type %T", current)
		}
		return nil
	})

	return &otelCollector, beforeUpdateHook
}

// AuthSecret builds the derived auth secret containing credentials for all outputs
// that use authentication. The secret lives in the controlNamespace so that the OTel
// collector pod (managed by opentelemetry-operator) can reference it via secretKeyRef.
func (c *CollectorManager) AuthSecret(collector *v1alpha1.Collector, outputs []components.OutputWithSecretData) *corev1.Secret {
	data := make(map[string][]byte)

	for _, output := range outputs {
		if output.Output.Spec.Authentication == nil {
			continue
		}
		if output.Output.Spec.Authentication.BasicAuth != nil {
			maps.Copy(data, extension.BasicAuthSecretData(output))
		}
		if output.Output.Spec.Authentication.BearerAuth != nil {
			maps.Copy(data, extension.BearerAuthSecretData(output))
		}
	}

	return &corev1.Secret{
		APIVersion: "v1",
		Kind:       "Secret",
		Name:       authSecretName(collector.Name),
		Namespace:  collector.Spec.ControlNamespace,
		Data:       data,
	}
}

func (c *CollectorManager) getTenantsMatchingSelectors(ctx context.Context, labelSelector metav1.LabelSelector) ([]v1alpha1.Tenant, error) {
	selector, err := metav1.LabelSelectorAsSelector(&labelSelector)
	if err != nil {
		return nil, err
	}

	var tenantsForSelector v1alpha1.TenantList
	listOpts := &client.ListOptions{
		LabelSelector: selector,
	}

	if err := c.List(ctx, &tenantsForSelector, listOpts); client.IgnoreNotFound(err) != nil {
		return nil, err
	}

	return tenantsForSelector.Items, nil
}

func (c *CollectorManager) getNodeLogSourcesOfTenants(ctx context.Context, tenants []v1alpha1.Tenant) ([]v1alpha1.NodeLogSource, error) {
	var nodeLogSources v1alpha1.NodeLogSourceList
	if err := c.List(ctx, &nodeLogSources); err != nil {
		return nil, err
	}

	tenantNames := make(map[string]struct{}, len(tenants))
	for _, tenant := range tenants {
		tenantNames[tenant.Name] = struct{}{}
	}

	var ofTenants []v1alpha1.NodeLogSource
	for _, source := range nodeLogSources.Items {
		if _, found := tenantNames[source.Spec.Tenant]; found {
			ofTenants = append(ofTenants, source)
		}
	}

	return ofTenants, nil
}

func (c *CollectorManager) reconcileServiceAccount(collector *v1alpha1.Collector, scheme *runtime.Scheme) (v1alpha1.NamespacedName, error) {
	serviceAccount := corev1.ServiceAccount{
		TypeMeta:  metav1.TypeMeta{},
		Name:      fmt.Sprintf("%s-sa", collector.Name),
		Namespace: collector.Spec.ControlNamespace,
	}
	if err := ctrl.SetControllerReference(collector, &serviceAccount, scheme); err != nil {
		return v1alpha1.NamespacedName{}, err
	}

	resourceReconciler := reconciler.NewReconcilerWith(c.Client, reconciler.WithLog(c.Logger))
	_, err := resourceReconciler.ReconcileResource(&serviceAccount, reconciler.StatePresent)
	if err != nil {
		return v1alpha1.NamespacedName{}, err
	}

	return v1alpha1.NamespacedName{Namespace: serviceAccount.Namespace, Name: serviceAccount.Name}, nil
}

func (c *CollectorManager) reconcileClusterRoleBinding(collector *v1alpha1.Collector, scheme *runtime.Scheme) error {
	clusterRoleBinding := rbacv1.ClusterRoleBinding{
		TypeMeta: metav1.TypeMeta{},
		Name:     fmt.Sprintf("%s-crb", collector.Name),
		Subjects: []rbacv1.Subject{{
			Kind:      "ServiceAccount",
			Name:      fmt.Sprintf("%s-sa", collector.Name),
			Namespace: collector.Spec.ControlNamespace,
		}},
		RoleRef: rbacv1.RoleRef{
			Kind: "ClusterRole",
			Name: fmt.Sprintf("%s-pod-association-reader", collector.Name),
		},
	}
	if err := ctrl.SetControllerReference(collector, &clusterRoleBinding, scheme); err != nil {
		return errors.Wrapf(err, "failed to set controller reference for cluster role binding for collector %s", collector.Name)
	}

	_, err := reconciler.NewReconcilerWith(c.Client, reconciler.WithLog(c.Logger)).ReconcileResource(&clusterRoleBinding, reconciler.StatePresent)
	return errors.Wrapf(err, "failed to reconcile cluster role binding for collector %s", collector.Name)
}

func (c *CollectorManager) reconcileClusterRole(collector *v1alpha1.Collector, scheme *runtime.Scheme) error {
	clusterRole := rbacv1.ClusterRole{
		TypeMeta: metav1.TypeMeta{},
		Name:     fmt.Sprintf("%s-pod-association-reader", collector.Name),
		Rules: []rbacv1.PolicyRule{
			{
				Verbs:     []string{"get", "watch", "list"},
				APIGroups: []string{""},
				Resources: []string{"pods", "namespaces", "nodes", "events"},
			},
			{
				Verbs:     []string{"get", "watch", "list"},
				APIGroups: []string{"apps"},
				Resources: []string{"replicasets"},
			},
		},
	}
	if err := ctrl.SetControllerReference(collector, &clusterRole, scheme); err != nil {
		return errors.Wrapf(err, "failed to set controller reference for cluster role for collector %s", collector.Name)
	}

	_, err := reconciler.NewReconcilerWith(c.Client, reconciler.WithLog(c.Logger)).ReconcileResource(&clusterRole, reconciler.StatePresent)
	return errors.Wrapf(err, "failed to reconcile cluster role for collector %s", collector.Name)
}

func validateTenants(tenants *[]v1alpha1.Tenant) error {
	var result *multierror.Error

	if len(*tenants) == 0 {
		return errors.New("no tenants provided, at least one tenant must be provided")
	}

	for _, tenant := range *tenants {
		if tenant.Status.LogSourceNamespaces != nil && tenant.Spec.SelectFromAllNamespaces {
			result = multierror.Append(result, errors.Errorf("tenant %s has both log source namespace selectors and select from all namespaces enabled", tenant.Name))
		}
	}

	return result.ErrorOrNil()
}

func validateSubscriptionsAndBridges(tenants *[]v1alpha1.Tenant, subscriptions *map[v1alpha1.NamespacedName]v1alpha1.Subscription, bridges *[]v1alpha1.Bridge) error {
	var result *multierror.Error

	hasSubs := len(*subscriptions) > 0
	hasBridges := len(*bridges) > 0
	if !hasSubs && !hasBridges {
		return errors.New("no subscriptions or bridges provided, at least one subscription or bridge must be provided")
	}

	if hasSubs {
		for _, subscription := range *subscriptions {
			if len(subscription.Spec.Outputs) == 0 {
				result = multierror.Append(result, errors.Errorf("subscription %s has no outputs", subscription.Name))
			}
		}
	}

	if hasBridges {
		tenantMap := make(map[string]struct{})
		for _, tenant := range *tenants {
			tenantMap[tenant.Name] = struct{}{}
		}

		for _, bridge := range *bridges {
			if _, sourceFound := tenantMap[bridge.Spec.SourceTenant]; !sourceFound {
				result = multierror.Append(result, errors.Errorf("bridge: %s has a source tenant: %s that does not exist", bridge.Name, bridge.Spec.SourceTenant))
			}
			if _, targetFound := tenantMap[bridge.Spec.TargetTenant]; !targetFound {
				result = multierror.Append(result, errors.Errorf("bridge: %s has a target tenant: %s that does not exist", bridge.Name, bridge.Spec.TargetTenant))
			}
		}
	}

	return result.ErrorOrNil()
}

func handleVolumes(otelCommonFields *otelv1beta1.OpenTelemetryCommonFields, tenants []v1alpha1.Tenant, outputs []components.OutputWithSecretData, initContainerImage string) {
	volumeMountsForInit, chmodCommands := appendAdditionalVolumesForTenantsFileStorage(otelCommonFields, tenants)
	volumeMountsForInit2, chmodCommands2 := appendFileExporterVolume(otelCommonFields, outputs)

	volumeMountsForInit = append(volumeMountsForInit, volumeMountsForInit2...)
	chmodCommands = append(chmodCommands, chmodCommands2...)

	if len(chmodCommands) > 0 {
		if initContainerImage == "" {
			initContainerImage = defaultInitContainerImage
		}
		initContainer := corev1.Container{
			Name:         "init-chmod",
			Image:        initContainerImage,
			Command:      []string{"sh", "-c"},
			Args:         []string{strings.Join(chmodCommands, " && ")},
			VolumeMounts: volumeMountsForInit,
		}
		otelCommonFields.InitContainers = append(otelCommonFields.InitContainers, initContainer)
	}
}

func appendAdditionalVolumesForTenantsFileStorage(otelCommonFields *otelv1beta1.OpenTelemetryCommonFields, tenants []v1alpha1.Tenant) ([]corev1.VolumeMount, []string) {
	var volumeMountsForInit []corev1.VolumeMount
	var chmodCommands []string

	for _, tenant := range tenants {
		if !tenant.Spec.PersistenceConfig.EnableFileStorage {
			continue
		}

		bufferVolumeName := fmt.Sprintf("buffervolume-%s", tenant.Name)
		mountPath := storage.DetermineFileStorageDirectory(tenant.Spec.PersistenceConfig.Directory, tenant.Name)

		if volumeExists(otelCommonFields.Volumes, bufferVolumeName) {
			continue
		}

		volumeMount := corev1.VolumeMount{
			Name:      bufferVolumeName,
			MountPath: mountPath,
		}
		volumeMountsForInit = append(volumeMountsForInit, volumeMount)
		chmodCommands = append(chmodCommands, fmt.Sprintf("chmod -R 777 %s", mountPath))

		otelCommonFields.VolumeMounts = append(otelCommonFields.VolumeMounts, volumeMount)
		otelCommonFields.Volumes = append(otelCommonFields.Volumes, corev1.Volume{
			Name: bufferVolumeName,
			HostPath: &corev1.HostPathVolumeSource{
				Path: mountPath,
				Type: new(corev1.HostPathDirectoryOrCreate),
			},
		})
	}

	return volumeMountsForInit, chmodCommands
}

func appendFileExporterVolume(otelCommonFields *otelv1beta1.OpenTelemetryCommonFields, outputs []components.OutputWithSecretData) ([]corev1.VolumeMount, []string) {
	var volumeMountsForInit []corev1.VolumeMount
	var chmodCommands []string

	for _, output := range outputs {
		if output.Output.Spec.File == nil {
			continue
		}

		// Built from the output's namespace and name only, never from the tenant-provided path.
		mountPath := exporter.FileExporterDirectory(output.Output.NamespacedName())
		volumeName := fileExporterVolumeName(output.Output.NamespacedName())
		if volumeExists(otelCommonFields.Volumes, volumeName) {
			continue
		}

		volumeMount := corev1.VolumeMount{
			Name:      volumeName,
			MountPath: mountPath,
		}
		volumeMountsForInit = append(volumeMountsForInit, volumeMount)
		chmodCommands = append(chmodCommands, fmt.Sprintf("chmod 777 %s", mountPath))
		otelCommonFields.VolumeMounts = append(otelCommonFields.VolumeMounts, volumeMount)
		otelCommonFields.Volumes = append(otelCommonFields.Volumes, corev1.Volume{
			Name: volumeName,
			HostPath: &corev1.HostPathVolumeSource{
				Path: mountPath,
				Type: new(corev1.HostPathDirectoryOrCreate),
			},
		})
	}

	return volumeMountsForInit, chmodCommands
}

// Hashed because namespace plus name can exceed the 63 character volume name limit.
func fileExporterVolumeName(output v1alpha1.NamespacedName) string {
	sum := sha256.Sum256([]byte(output.String()))
	return fmt.Sprintf("file-exporter-%x", sum[:8])
}

func volumeExists(volumes []corev1.Volume, name string) bool {
	for _, volume := range volumes {
		if volume.Name == name {
			return true
		}
	}

	return false
}

func setOtelCommonFieldsDefaults(otelCommonFields *otelv1beta1.OpenTelemetryCommonFields, additionalArgs map[string]string, saName string) {
	if otelCommonFields == nil {
		otelCommonFields = &otelv1beta1.OpenTelemetryCommonFields{}
	}

	if otelCommonFields.Image == "" {
		otelCommonFields.Image = axoflowOtelCollectorImageRef
	}

	otelCommonFields.ServiceAccount = saName

	args := maps.Clone(otelCommonFields.Args)
	if args == nil {
		args = make(map[string]string)
	}
	userFeatureGates := args[otelcolconfgen.FeatureGatesArg]
	maps.Copy(args, additionalArgs)
	if featureGates := mergeFeatureGates(userFeatureGates, additionalArgs[otelcolconfgen.FeatureGatesArg]); featureGates != "" {
		args[otelcolconfgen.FeatureGatesArg] = featureGates
	}
	otelCommonFields.Args = args

	mountHostPathsReadOnly(otelCommonFields, []hostPathMount{
		{name: "varlog", path: "/var/log"},
		{name: "varlibdockercontainers", path: "/var/lib/docker/containers"},
	})
}

type hostPathMount struct {
	name     string
	path     string
	pathType corev1.HostPathType
}

// The collector image has no journalctl: the node's own runs in the pod, with its loader and libraries at their paths on the node.
var journalctlHostPaths = []hostPathMount{
	{name: "journalctl-usr", path: "/usr"},
	{name: "journalctl-lib", path: "/lib"},
	{name: "journalctl-lib64", path: "/lib64"},
	// Without a type, a container runtime creates a missing path as a directory.
	{name: "journalctl-machine-id", path: "/etc/machine-id", pathType: corev1.HostPathFile},
	{name: "journalctl-run-log-journal", path: "/run/log/journal"},
}

func collectsJournal(source v1alpha1.NodeLogSource) bool {
	return source.Spec.Journald != nil
}

// The node's /usr brings its setuid binaries into the pod, and journalctl needs none of them.
func withoutPrivilegeEscalation(securityContext *corev1.SecurityContext) *corev1.SecurityContext {
	if securityContext == nil {
		return &corev1.SecurityContext{AllowPrivilegeEscalation: new(false)}
	}
	// The API server refuses to deny it for a privileged container and for CAP_SYS_ADMIN.
	if securityContext.AllowPrivilegeEscalation != nil || utils.DerefOrZero(securityContext.Privileged) || addsSysAdmin(securityContext.Capabilities) {
		return securityContext
	}

	hardened := securityContext.DeepCopy()
	hardened.AllowPrivilegeEscalation = new(false)

	return hardened
}

func addsSysAdmin(capabilities *corev1.Capabilities) bool {
	return capabilities != nil && slices.Contains(capabilities.Add, "CAP_SYS_ADMIN")
}

func mountHostPathsReadOnly(otelCommonFields *otelv1beta1.OpenTelemetryCommonFields, mounts []hostPathMount) {
	for _, mount := range mounts {
		if volumeExists(otelCommonFields.Volumes, mount.name) {
			continue
		}

		hostPath := &corev1.HostPathVolumeSource{Path: mount.path}
		if mount.pathType != corev1.HostPathUnset {
			hostPath.Type = new(mount.pathType)
		}
		otelCommonFields.Volumes = append(otelCommonFields.Volumes, corev1.Volume{
			Name:     mount.name,
			HostPath: hostPath,
		})
		otelCommonFields.VolumeMounts = append(otelCommonFields.VolumeMounts, corev1.VolumeMount{
			Name:      mount.name,
			ReadOnly:  true,
			MountPath: mount.path,
		})
	}
}

// mergeFeatureGates keeps every gate the user set and adds the generated gates the user did not set.
func mergeFeatureGates(user, generated string) string {
	gates := splitFeatureGates(user)
	setByUser := make(map[string]bool, len(gates))
	for _, gate := range gates {
		setByUser[featureGateID(gate)] = true
	}
	for _, gate := range splitFeatureGates(generated) {
		if !setByUser[featureGateID(gate)] {
			gates = append(gates, gate)
		}
	}

	return strings.Join(gates, ",")
}

func splitFeatureGates(gates string) []string {
	var result []string
	for gate := range strings.SplitSeq(gates, ",") {
		if gate = strings.TrimSpace(gate); gate != "" {
			result = append(result, gate)
		}
	}

	return result
}

func featureGateID(gate string) string {
	return strings.TrimLeft(gate, "+-")
}

func authSecretName(collectorName string) string {
	return fmt.Sprintf("otelcollector-%s-auth", collectorName)
}

func isAxoflowDistribution(image string) bool {
	return image == "" ||
		strings.HasPrefix(image, axoflowOtelCollectorImageRepo+"/") ||
		strings.HasPrefix(image, axoflowOtelCollectorImageRepo+":")
}
