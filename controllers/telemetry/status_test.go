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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model"
)

func TestRouteReconciler_writesAStatusOnlyWhenItChanged(t *testing.T) {
	const namespace = "tenant-a-ns"
	selector := []metav1.LabelSelector{{MatchLabels: map[string]string{"tenant": "a"}}}
	outputRef := v1alpha1.NamespacedName{Namespace: namespace, Name: "output"}

	var statusWrites []string
	reconciler := &RouteReconciler{Client: newClientRecordingStatusWrites(t, &statusWrites,
		&corev1.Namespace{Name: namespace, Labels: selector[0].MatchLabels},
		&v1alpha1.Tenant{Name: "a", Spec: v1alpha1.TenantSpec{SubscriptionNamespaceSelectors: selector, LogSourceNamespaceSelectors: selector}},
		&v1alpha1.Tenant{Name: "b"},
		&v1alpha1.Output{Name: outputRef.Name, Namespace: namespace},
		&v1alpha1.Subscription{Name: "subscription", Namespace: namespace, Spec: v1alpha1.SubscriptionSpec{Condition: "true", Outputs: []v1alpha1.NamespacedName{outputRef}}},
		&v1alpha1.Bridge{Name: "a-to-b", Spec: v1alpha1.BridgeSpec{SourceTenant: "a", TargetTenant: "b", Condition: "true"}},
	)}
	reconcileTenantA := func() {
		_, err := reconciler.Reconcile(t.Context(), ctrl.Request{NamespacedName: client.ObjectKey{Name: "a"}})
		require.NoError(t, err)
	}

	reconcileTenantA()
	assert.Subset(t, statusWrites, []string{"*v1alpha1.Tenant a", "*v1alpha1.Subscription subscription", "*v1alpha1.Bridge a-to-b"}, "new objects get their state")

	reconcileTenantA()
	statusWrites = nil
	reconcileTenantA()
	assert.Empty(t, statusWrites, "nothing changed since the last reconcile")
}

func newClientRecordingStatusWrites(t *testing.T, statusWrites *[]string, objects ...client.Object) client.Client {
	t.Helper()

	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, v1alpha1.AddToScheme(scheme))

	return fake.NewClientBuilder().
		WithScheme(scheme).
		WithObjects(objects...).
		WithStatusSubresource(&v1alpha1.Tenant{}, &v1alpha1.Subscription{}, &v1alpha1.Output{}, &v1alpha1.Bridge{}).
		WithIndex(&v1alpha1.Subscription{}, model.StatusTenantReferenceField, func(obj client.Object) []string {
			return []string{obj.(*v1alpha1.Subscription).Status.Tenant}
		}).
		WithIndex(&v1alpha1.Output{}, model.StatusTenantReferenceField, func(obj client.Object) []string {
			return []string{obj.(*v1alpha1.Output).Status.Tenant}
		}).
		WithIndex(&v1alpha1.Bridge{}, model.BridgeSourceTenantReferenceField, func(obj client.Object) []string {
			return []string{obj.(*v1alpha1.Bridge).Spec.SourceTenant}
		}).
		WithIndex(&v1alpha1.Bridge{}, model.BridgeTargetTenantReferenceField, func(obj client.Object) []string {
			return []string{obj.(*v1alpha1.Bridge).Spec.TargetTenant}
		}).
		WithIndex(&v1alpha1.Tenant{}, model.TenantNameField, func(obj client.Object) []string {
			return []string{obj.GetName()}
		}).
		WithInterceptorFuncs(interceptor.Funcs{
			SubResourceUpdate: func(ctx context.Context, c client.Client, subResourceName string, obj client.Object, opts ...client.SubResourceUpdateOption) error {
				// The status of an Output is written without a compare.
				if _, isOutput := obj.(*v1alpha1.Output); !isOutput {
					*statusWrites = append(*statusWrites, fmt.Sprintf("%T %s", obj, obj.GetName()))
				}

				return c.SubResource(subResourceName).Update(ctx, obj, opts...)
			},
		}).
		Build()
}
