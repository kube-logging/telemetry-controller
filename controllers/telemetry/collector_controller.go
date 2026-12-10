// Copyright © 2023 Kube logging authors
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

package telemetry

import (
	"context"
	"reflect"
	"time"

	"emperror.dev/errors"
	"github.com/cisco-open/operator-tools/pkg/reconciler"
	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/manager"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/validator"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model/state"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/utils"
)

const (
	requeueDelayOnFailedTenant = 20 * time.Second
	requeueDelayOnConflict     = 1 * time.Second
)

// CollectorReconciler reconciles a Collector object
type CollectorReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=telemetry.kube-logging.dev,resources=collectors;tenants;subscriptions;outputs;bridges;,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=telemetry.kube-logging.dev,resources=collectors/status;tenants/status;subscriptions/status;outputs/status;bridges/status;,verbs=get;update;patch
// +kubebuilder:rbac:groups=telemetry.kube-logging.dev,resources=collectors/finalizers,verbs=update
// +kubebuilder:rbac:groups=telemetry.kube-logging.dev,resources=nodelogsources,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=nodes;namespaces;endpoints;nodes/proxy;events,verbs=get;list;watch
// +kubebuilder:rbac:groups="rbac.authorization.k8s.io",resources=clusterroles;clusterrolebindings;roles;rolebindings,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=services;persistentvolumeclaims;serviceaccounts;pods;secrets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=apps,resources=statefulsets;daemonsets;replicasets,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=opentelemetry.io,resources=opentelemetrycollectors,verbs=get;list;watch;create;update;patch;delete

func (r *CollectorReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	collectorManager := &manager.CollectorManager{
		BaseManager: manager.NewBaseManager(r.Client, log.FromContext(ctx, "collector", req.Name)),
	}

	collector := &v1alpha1.Collector{}
	collectorManager.Info("getting collector", "name", req.Name)

	if err := collectorManager.Get(ctx, req.NamespacedName, collector); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	collector.Spec.SetDefaults()

	originalCollectorStatus := collector.Status
	collectorManager.Info("reconciling collector", "name", collector.Name)

	if err := handleCollectorCreation(ctx, collectorManager, collector, r.Scheme); err != nil {
		return r.handleCollectorReconcileError(ctx, &collectorManager.BaseManager, collector, err)
	}

	collector.Status.State = state.StateReady
	collector.ClearProblems()
	if !reflect.DeepEqual(originalCollectorStatus, collector.Status) {
		collectorManager.Info("collector status changed")
		if updateErr := r.Status().Update(ctx, collector); updateErr != nil {
			return ctrl.Result{}, errors.Wrap(updateErr, "failed updating collector status")
		}
	}

	return ctrl.Result{}, nil
}

// SetupWithManager sets up the controller with the Manager
func (r *CollectorReconciler) SetupWithManager(mgr ctrl.Manager) error {
	enqueueAllCollectors := handler.EnqueueRequestsFromMapFunc(func(ctx context.Context, _ client.Object) []reconcile.Request {
		logger := log.FromContext(ctx)

		collectors := &v1alpha1.CollectorList{}
		if err := r.List(ctx, collectors); err != nil {
			logger.Error(errors.WithStack(err), "failed listing collectors for mapping requests, unable to send requests")
			return nil
		}

		requests := make([]reconcile.Request, 0, len(collectors.Items))
		for _, collector := range collectors.Items {
			requests = append(requests, reconcile.Request{
				Name: collector.Name,
			})
		}

		return requests
	})

	builder := ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.Collector{})
	watchedResources := []client.Object{
		&v1alpha1.Tenant{},
		&v1alpha1.Subscription{},
		&v1alpha1.Bridge{},
		&v1alpha1.Output{},
		&v1alpha1.NodeLogSource{},
		&corev1.Namespace{},
		&corev1.Secret{},
	}
	for _, resource := range watchedResources {
		builder = builder.Watches(resource, enqueueAllCollectors)
	}

	return builder.
		Owns(&otelv1beta1.OpenTelemetryCollector{}).
		Complete(r)
}

// handleTenantReconcileError handles errors that occur during reconciliation steps
func (r *CollectorReconciler) handleCollectorReconcileError(ctx context.Context, baseManager *manager.BaseManager, collector *v1alpha1.Collector, err error) (ctrl.Result, error) {
	switch {
	case apierrors.IsConflict(err): // Stale resourceVersion, most probably otel-operator raced us. Requeue after a short delay to let otel-operator finish its work``.
		baseManager.Info("optimistic concurrency conflict, requeueing", "name", collector.Name)
		return ctrl.Result{RequeueAfter: requeueDelayOnConflict}, nil

	case errors.Is(err, manager.ErrTenantFailed): // This error indicates that the tenant is in a failed state, and we should requeue after a delay.
		return ctrl.Result{RequeueAfter: requeueDelayOnFailedTenant}, nil

	case errors.Is(err, manager.ErrNoResources): // This error indicates that there are no resources to reconcile, which is not a failure state.
		baseManager.Info("no resources to reconcile for collector, skipping creation")
		return ctrl.Result{}, nil
	}

	collector.AddProblem(err.Error())
	collector.Status.State = state.StateFailed

	baseManager.Error(err, "failed reconciling collector")
	if updateErr := r.Status().Update(ctx, collector); updateErr != nil {
		return ctrl.Result{}, errors.Combine(err, errors.Wrap(updateErr, "failed updating collector status"))
	}

	return ctrl.Result{}, err
}

func handleCollectorCreation(ctx context.Context, collectorManager *manager.CollectorManager, collector *v1alpha1.Collector, scheme *runtime.Scheme) error {
	collectorConfigInput, err := collectorManager.BuildConfigInputForCollector(ctx, collector)
	if err != nil {
		return errors.Wrapf(err, "failed to build config input for collector %s", collector.Name)
	}

	if err := collectorManager.ValidateConfigInput(collectorConfigInput); err != nil {
		if errors.Is(err, manager.ErrNoResources) {
			return err
		}
		return errors.Wrapf(err, "failed to validate OpenTelemetry Collector configuration input for collector %s", collector.Name)
	}

	otelConfig, additionalArgs := collectorConfigInput.AssembleConfig(ctx)
	if err := validator.ValidateAssembledConfig(otelConfig); err != nil {
		return errors.Wrapf(err, "failed to validate assembled OpenTelemetry Collector configuration for collector %s", collector.Name)
	}

	saName, err := collectorManager.ReconcileRBAC(collector, scheme)
	if err != nil {
		return errors.Wrapf(err, "failed to reconcile RBAC for collector %s", collector.Name)
	}

	resourceReconciler := reconciler.NewReconcilerWith(collectorManager.Client, reconciler.WithLog(collectorManager.Logger))

	authSecret := collectorManager.AuthSecret(collector, collectorConfigInput.OutputsWithSecretData)
	if err := ctrl.SetControllerReference(collector, authSecret, scheme); err != nil {
		return errors.Wrapf(err, "failed to set controller reference for auth secret for collector %s", collector.Name)
	}
	if _, err := resourceReconciler.ReconcileResource(authSecret, reconciler.StatePresent); err != nil {
		return errors.Wrapf(err, "failed reconciling auth secret for collector %s", collector.Name)
	}

	otelCollector, collectorState := collectorManager.OtelCollector(collector, otelConfig, additionalArgs, collectorConfigInput.Tenants, collectorConfigInput.OutputsWithSecretData, collectorConfigInput.NodeLogSources, saName.Name)
	if err := ctrl.SetControllerReference(collector, otelCollector, scheme); err != nil {
		return errors.Wrapf(err, "failed to set controller reference for OpenTelemetryCollector for collector %s", collector.Name)
	}

	_, err = resourceReconciler.ReconcileResource(otelCollector, collectorState)
	if err != nil {
		return errors.Wrapf(err, "failed reconciling OpenTelemetryCollector for collector %s", collector.Name)
	}

	tenantNames := []string{}
	for _, tenant := range collectorConfigInput.Tenants {
		tenantNames = append(tenantNames, tenant.Name)
	}
	collector.Status.Tenants = utils.NormalizeStringSlice(tenantNames)

	return nil
}
