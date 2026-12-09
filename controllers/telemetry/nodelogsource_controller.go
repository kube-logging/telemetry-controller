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

package telemetry

import (
	"context"
	"fmt"
	"reflect"

	"emperror.dev/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model/state"
)

// NodeLogSourceReconciler reports on a NodeLogSource whether the tenant that it names exists.
type NodeLogSourceReconciler struct {
	client.Client
}

// +kubebuilder:rbac:groups=telemetry.kube-logging.dev,resources=nodelogsources;tenants,verbs=get;list;watch
// +kubebuilder:rbac:groups=telemetry.kube-logging.dev,resources=nodelogsources/status,verbs=get;update;patch

func (r *NodeLogSourceReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	source := &v1alpha1.NodeLogSource{}
	if err := r.Get(ctx, req.NamespacedName, source); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	status, err := r.statusOf(ctx, source)
	if err != nil {
		return ctrl.Result{}, err
	}
	if reflect.DeepEqual(source.Status, status) {
		return ctrl.Result{}, nil
	}

	log.FromContext(ctx).Info("node log source status changed", "state", status.State)
	observed := source.DeepCopy()
	observed.Status = status

	// A patch cannot conflict with a spec edit that the cache has not seen yet.
	return ctrl.Result{}, errors.Wrapf(r.Status().Patch(ctx, observed, client.MergeFrom(source)), "failed updating the status of node log source %s", source.Name)
}

func (r *NodeLogSourceReconciler) statusOf(ctx context.Context, source *v1alpha1.NodeLogSource) (v1alpha1.NodeLogSourceStatus, error) {
	err := r.Get(ctx, types.NamespacedName{Name: source.Spec.Tenant}, &v1alpha1.Tenant{})
	if apierrors.IsNotFound(err) {
		problems := []string{fmt.Sprintf("tenant %s does not exist", source.Spec.Tenant)}

		return v1alpha1.NodeLogSourceStatus{State: state.StateFailed, Problems: problems, ProblemsCount: len(problems)}, nil
	}
	if err != nil {
		return v1alpha1.NodeLogSourceStatus{}, errors.Wrapf(err, "failed getting tenant %s of node log source %s", source.Spec.Tenant, source.Name)
	}

	return v1alpha1.NodeLogSourceStatus{State: state.StateReady}, nil
}

// SetupWithManager sets up the controller with the Manager
func (r *NodeLogSourceReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.NodeLogSource{}).
		Watches(&v1alpha1.Tenant{}, handler.EnqueueRequestsFromMapFunc(r.sourcesOfTenant)).
		Complete(r)
}

func (r *NodeLogSourceReconciler) sourcesOfTenant(ctx context.Context, tenant client.Object) []reconcile.Request {
	sources := &v1alpha1.NodeLogSourceList{}
	if err := r.List(ctx, sources); err != nil {
		log.FromContext(ctx).Error(errors.WithStack(err), "failed listing node log sources for mapping requests, unable to send requests")
		return nil
	}

	var requests []reconcile.Request
	for _, source := range sources.Items {
		if source.Spec.Tenant == tenant.GetName() {
			requests = append(requests, reconcile.Request{Name: source.Name})
		}
	}

	return requests
}
