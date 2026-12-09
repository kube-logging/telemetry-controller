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

package telemetry

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	otelv1beta1 "github.com/open-telemetry/opentelemetry-operator/apis/v1beta1"
	v1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension"
	"github.com/kube-logging/telemetry-controller/pkg/sdk/model/state"
)

var _ = Describe("Telemetry controller integration test", func() {
	const (
		timeout  = time.Second * 5
		interval = time.Millisecond * 250
	)

	Context("Deploying a telemetry pipeline", Ordered, func() {
		It("Namespace should exist beforehand ", func() {
			namespaces := []v1.Namespace{
				{
					Name: "tenant-1-workload",
				},
				{
					Name: "tenant-1-ctrl",
				},
				{
					Name: "tenant-2-all",
				},
				{
					Name: "collector",
				},
			}

			for _, namespace := range namespaces {
				Expect(k8sClient.Create(ctx, &namespace)).Should(Succeed())
			}
		})

		It("Subscriptions should be created in the annotated namespaces", func() {
			ctx := context.Background()

			subscriptions := []v1alpha1.Subscription{
				{
					Name:      "subscription-example-1",
					Namespace: "tenant-1-ctrl",
					Spec: v1alpha1.SubscriptionSpec{
						Condition: "true",
						Outputs: []v1alpha1.NamespacedName{
							{
								Name:      "otlp-test-output-1",
								Namespace: "tenant-1-ctrl",
							},
						},
					},
				},
				{
					Name:      "subscription-example-2",
					Namespace: "tenant-2-all",
					Spec: v1alpha1.SubscriptionSpec{
						Condition: "true",
						Outputs: []v1alpha1.NamespacedName{
							{
								Name:      "otlp-test-output-2",
								Namespace: "tenant-2-all",
							},
						},
					},
				},
			}

			for _, subscription := range subscriptions {
				Expect(k8sClient.Create(ctx, &subscription)).Should(Succeed())
			}
		})

		It("Tenants should be created", func() {
			tenants := []v1alpha1.Tenant{
				{
					Name: "tenant-1",
					Spec: v1alpha1.TenantSpec{
						SubscriptionNamespaceSelectors: []metav1.LabelSelector{
							{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": "tenant-1-ctrl",
								},
							},
						},
						LogSourceNamespaceSelectors: []metav1.LabelSelector{
							{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": "tenant-1-workload",
								},
							},
						},
					},
					Status: v1alpha1.TenantStatus{
						Subscriptions:       []v1alpha1.NamespacedName{{Name: "asd", Namespace: "bsd"}},
						LogSourceNamespaces: []string{},
					},
				},
				{
					Name: "tenant-2",
					Spec: v1alpha1.TenantSpec{
						SubscriptionNamespaceSelectors: []metav1.LabelSelector{
							{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": "tenant-2-all",
								},
							},
						},
						LogSourceNamespaceSelectors: []metav1.LabelSelector{
							{
								MatchLabels: map[string]string{
									"kubernetes.io/metadata.name": "tenant-2-all",
								},
							},
						},
					},
					Status: v1alpha1.TenantStatus{
						Subscriptions:       []v1alpha1.NamespacedName{{Name: "asd", Namespace: "bsd"}},
						LogSourceNamespaces: []string{},
					},
				},
			}

			for _, tenant := range tenants {
				Expect(k8sClient.Create(ctx, &tenant)).Should(Succeed())
			}
		})

		It("Outputs should be created", func() {
			outputs := []v1alpha1.Output{
				{
					Name:      "otlp-test-output-1",
					Namespace: "tenant-1-ctrl",
					Spec: v1alpha1.OutputSpec{
						OTLPGRPC: &v1alpha1.OTLPGRPC{
							Endpoint: new("receiver-collector.example-tenant-ns.svc.cluster.local:4317"),
							TLSSetting: &v1alpha1.TLSClientSetting{
								Insecure: true,
							},
						},
					},
				},
				{
					Name:      "otlp-test-output-2",
					Namespace: "tenant-2-all",
					Spec: v1alpha1.OutputSpec{
						OTLPGRPC: &v1alpha1.OTLPGRPC{
							Endpoint: new("receiver-collector.example-tenant-ns.svc.cluster.local:4317"),
							TLSSetting: &v1alpha1.TLSClientSetting{
								Insecure: true,
							},
						},
					},
				},
			}

			for _, output := range outputs {
				Expect(k8sClient.Create(ctx, &output)).Should(Succeed())
			}
		})

		It("Collector should be created", func() {
			collector := v1alpha1.Collector{
				Name: "example-collector",
				Spec: v1alpha1.CollectorSpec{
					TenantSelector: metav1.LabelSelector{
						MatchLabels:      map[string]string{},
						MatchExpressions: []metav1.LabelSelectorRequirement{},
					},
					ControlNamespace: "collector",
				},
			}
			Expect(k8sClient.Create(ctx, &collector)).Should(Succeed())
		})
	})
	When("The controller reconciles based on deployed resources", Ordered, func() {
		It("RBAC resources should be reconciled by controller", func() {
			createdServiceAccount := &v1.ServiceAccount{}

			Eventually(func() bool {
				err := k8sClient.Get(ctx, types.NamespacedName{Namespace: "collector", Name: "example-collector-sa"}, createdServiceAccount)
				return err == nil
			}, timeout, interval).Should(BeTrue())

			Expect(createdServiceAccount.OwnerReferences[0].Name).To(Equal("example-collector"))

			createdClusterRole := &rbacv1.ClusterRole{}

			Eventually(func() bool {
				err := k8sClient.Get(ctx, types.NamespacedName{Name: "example-collector-pod-association-reader"}, createdClusterRole)
				return err == nil
			}, timeout, interval).Should(BeTrue())

			Expect(createdClusterRole.OwnerReferences[0].Name).To(Equal("example-collector"))

			createdClusterRoleBinding := &rbacv1.ClusterRoleBinding{}

			Eventually(func() bool {
				err := k8sClient.Get(ctx, types.NamespacedName{Name: "example-collector-crb"}, createdClusterRoleBinding)
				return err == nil
			}, timeout, interval).Should(BeTrue())

			Expect(createdClusterRoleBinding.OwnerReferences[0].Name).To(Equal("example-collector"))
		})

		It("OpentelemetryCollector resource should be reconciled by controller", func() {
			createdOtelCollector := &otelv1beta1.OpenTelemetryCollector{}

			Eventually(func() bool {
				err := k8sClient.Get(ctx, types.NamespacedName{Namespace: "collector", Name: "otelcollector-example-collector"}, createdOtelCollector)
				return err == nil
			}, timeout, interval).Should(BeTrue())
		})
	})
	When("NodeLogSources name the tenant of their logs", Ordered, func() {
		collectorKey := types.NamespacedName{Namespace: "collector", Name: "otelcollector-example-collector"}

		createSource := func(name string, spec v1alpha1.NodeLogSourceSpec) {
			Expect(k8sClient.Create(ctx, &v1alpha1.NodeLogSource{Name: name, Spec: spec})).Should(Succeed())
		}

		sourceStatus := func(g Gomega, name string) v1alpha1.NodeLogSourceStatus {
			source := &v1alpha1.NodeLogSource{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, source)).To(Succeed())
			return source.Status
		}

		AfterAll(func() {
			Expect(k8sClient.DeleteAllOf(ctx, &v1alpha1.NodeLogSource{})).Should(Succeed())
			Expect(client.IgnoreNotFound(k8sClient.Delete(ctx, &v1alpha1.Tenant{Name: "tenant-nobody-has"}))).Should(Succeed())
		})

		It("Mounts nothing for the journal of a tenant that the collector does not have", func() {
			createSource("journal-of-nobody", v1alpha1.NodeLogSourceSpec{Tenant: "tenant-nobody-has", Journald: &v1alpha1.JournaldSource{}})
			createSource("audit", v1alpha1.NodeLogSourceSpec{
				Tenant: "tenant-1",
				Files:  []v1alpha1.NodeLogFile{{Name: "log", Include: []string{"/var/log/audit/audit.log"}}},
			})

			Eventually(func(g Gomega) {
				otelCollector := &otelv1beta1.OpenTelemetryCollector{}
				g.Expect(k8sClient.Get(ctx, collectorKey, otelCollector)).To(Succeed())

				g.Expect(otelCollector.Spec.Config.Receivers.Object).To(HaveKey("file_log/audit_log"), "the collector has not seen the sources yet")
				g.Expect(otelCollector.Spec.Config.Receivers.Object).NotTo(HaveKey("journald/journal-of-nobody"))
				g.Expect(otelCollector.Spec.VolumeMounts).NotTo(ContainElement(HaveField("MountPath", "/usr")))
			}, timeout, interval).Should(Succeed())
		})

		It("Collects the journal into the pipeline of a tenant that the collector has", func() {
			createSource("journal", v1alpha1.NodeLogSourceSpec{Tenant: "tenant-1", Journald: &v1alpha1.JournaldSource{}})

			Eventually(func(g Gomega) {
				otelCollector := &otelv1beta1.OpenTelemetryCollector{}
				g.Expect(k8sClient.Get(ctx, collectorKey, otelCollector)).To(Succeed())

				g.Expect(otelCollector.Spec.Config.Receivers.Object).To(HaveKey("journald/journal"))
				g.Expect(otelCollector.Spec.Config.Service.Pipelines).To(HaveKey("logs/tenant_tenant-1"))
				g.Expect(otelCollector.Spec.Config.Service.Pipelines["logs/tenant_tenant-1"].Receivers).To(ContainElements("file_log/audit_log", "journald/journal"))
				g.Expect(otelCollector.Spec.VolumeMounts).To(ContainElement(HaveField("MountPath", "/usr")))
			}, timeout, interval).Should(Succeed())
		})

		It("Reports whether the tenant of a source exists", func() {
			Eventually(func(g Gomega) {
				g.Expect(sourceStatus(g, "audit")).To(Equal(v1alpha1.NodeLogSourceStatus{State: state.StateReady}))
				g.Expect(sourceStatus(g, "journal-of-nobody")).To(Equal(v1alpha1.NodeLogSourceStatus{
					State:         state.StateFailed,
					Problems:      []string{"tenant tenant-nobody-has does not exist"},
					ProblemsCount: 1,
				}))
			}, timeout, interval).Should(Succeed())
		})

		It("Turns a source ready once its tenant exists", func() {
			Expect(k8sClient.Create(ctx, &v1alpha1.Tenant{Name: "tenant-nobody-has"})).Should(Succeed())

			Eventually(func(g Gomega) {
				g.Expect(sourceStatus(g, "journal-of-nobody")).To(Equal(v1alpha1.NodeLogSourceStatus{State: state.StateReady}))
			}, timeout, interval).Should(Succeed())
		})
	})
	When("A tenant user tries to reach beyond its own namespace", Ordered, ContinueOnFailure, func() {
		const (
			tenantNamespace    = "tenant-1-ctrl"
			foreignSecretValue = "kube-system-secret-value"
			ownSecretValue     = "tenant-own-secret-value"
			expansion          = "http://sink.tenant-1-ctrl.svc:4318/${env:TC_BEARERAUTH_TENANT_2_ALL_OTLP_TEST_OUTPUT_2_TOKEN}/${file:/var/run/secrets/kubernetes.io/serviceaccount/token}"
			hostDirectory      = "/var/tmp/tc-probe"
			ownDirectory       = "/var/lib/otelcol/file_exporter/tenant-1-ctrl/host-directory"
		)
		collectorKey := types.NamespacedName{Namespace: "collector", Name: "otelcollector-example-collector"}
		authSecretKey := types.NamespacedName{Namespace: "collector", Name: "otelcollector-example-collector-auth"}

		subscribe := func(name string, outputs ...string) {
			refs := make([]v1alpha1.NamespacedName, 0, len(outputs))
			for _, output := range outputs {
				refs = append(refs, v1alpha1.NamespacedName{Namespace: tenantNamespace, Name: output})
			}
			Expect(k8sClient.Create(ctx, &v1alpha1.Subscription{
				Name: name, Namespace: tenantNamespace,
				Spec: v1alpha1.SubscriptionSpec{Condition: "true", Outputs: refs},
			})).Should(Succeed())
		}
		exporterConfig := func(g Gomega, name string) (any, *otelv1beta1.OpenTelemetryCollector) {
			otelCollector := &otelv1beta1.OpenTelemetryCollector{}
			g.Expect(k8sClient.Get(ctx, collectorKey, otelCollector)).To(Succeed())
			g.Expect(otelCollector.Spec.Config.Exporters.Object).To(HaveKey(name))
			return otelCollector.Spec.Config.Exporters.Object[name], otelCollector
		}

		BeforeAll(func() {
			Expect(k8sClient.Create(ctx, &v1.Secret{
				Name: "creds", Namespace: tenantNamespace,
				Data: map[string][]byte{"token": []byte(ownSecretValue)},
			})).Should(Succeed())

			outputs := []v1alpha1.Output{
				{
					Name: "expansion", Namespace: tenantNamespace,
					Spec: v1alpha1.OutputSpec{
						OTLPHTTP: &v1alpha1.OTLPHTTP{Endpoint: new(expansion)},
						Authentication: &v1alpha1.OutputAuth{BearerAuth: &v1alpha1.BearerAuthConfig{
							SecretRef: &v1.SecretReference{Name: "creds", Namespace: tenantNamespace},
						}},
					},
				},
				{
					Name: "host-directory", Namespace: tenantNamespace,
					Spec: v1alpha1.OutputSpec{File: &v1alpha1.File{Path: hostDirectory + "/out.json"}},
				},
			}
			for _, output := range outputs {
				Expect(k8sClient.Create(ctx, &output)).Should(Succeed())
			}
			subscribe("subscription-isolation", "expansion", "host-directory")
		})

		It("Keeps expansion syntax in an endpoint literal", func() {
			Eventually(func(g Gomega) {
				config, _ := exporterConfig(g, "otlp_http/tenant-1-ctrl_expansion")
				g.Expect(config).To(HaveKeyWithValue("endpoint", strings.ReplaceAll(expansion, "$", "$$")))
			}, timeout, interval).Should(Succeed())
		})

		It("Still delivers a secret from the output's own namespace", func() {
			Eventually(func(g Gomega) {
				authSecret := &v1.Secret{}
				g.Expect(k8sClient.Get(ctx, authSecretKey, authSecret)).To(Succeed())
				ownOutput := v1alpha1.NamespacedName{Namespace: tenantNamespace, Name: "expansion"}
				g.Expect(authSecret.Data).To(HaveKeyWithValue(extension.BearerAuthSecretKey(ownOutput), []byte(ownSecretValue)))
			}, timeout, interval).Should(Succeed())
		})

		It("Keeps a file output inside its own host directory", func() {
			Eventually(func(g Gomega) {
				config, otelCollector := exporterConfig(g, "file/tenant-1-ctrl_host-directory")
				g.Expect(config).To(HaveKeyWithValue("path", HavePrefix(ownDirectory+"/")))

				for _, volume := range otelCollector.Spec.Volumes {
					if volume.HostPath != nil {
						g.Expect(volume.HostPath.Path).NotTo(HavePrefix(hostDirectory))
					}
				}
				g.Expect(otelCollector.Spec.InitContainers).To(HaveLen(1))
				initScript := strings.Join(otelCollector.Spec.InitContainers[0].Args, " ")
				g.Expect(initScript).To(ContainSubstring("chmod 777 " + ownDirectory))
				g.Expect(initScript).NotTo(Or(ContainSubstring(hostDirectory), ContainSubstring("-R")))
			}, timeout, interval).Should(Succeed())
		})

		It("Never hands out a secret from another namespace", func() {
			Expect(k8sClient.Create(ctx, &v1.Secret{
				Name: "foreign", Namespace: "kube-system",
				Data: map[string][]byte{"token": []byte(foreignSecretValue)},
			})).Should(Succeed())
			Expect(k8sClient.Create(ctx, &v1alpha1.Output{
				Name: "foreign-secret", Namespace: tenantNamespace,
				Spec: v1alpha1.OutputSpec{
					OTLPHTTP: &v1alpha1.OTLPHTTP{Endpoint: new("http://sink.tenant-1-ctrl.svc:4318")},
					Authentication: &v1alpha1.OutputAuth{BearerAuth: &v1alpha1.BearerAuthConfig{
						SecretRef: &v1.SecretReference{Name: "foreign", Namespace: "kube-system"},
					}},
				},
			})).Should(Succeed())
			subscribe("subscription-foreign-secret", "foreign-secret")

			Eventually(func(g Gomega) {
				output := &v1alpha1.Output{}
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: tenantNamespace, Name: "foreign-secret"}, output)).To(Succeed())
				g.Expect(output.Status.State).To(Equal(state.StateFailed))
				g.Expect(output.Status.Problems).To(ContainElement(ContainSubstring("kube-system")))
			}, timeout, interval).Should(Succeed())

			Consistently(func(g Gomega) {
				authSecret := &v1.Secret{}
				g.Expect(k8sClient.Get(ctx, authSecretKey, authSecret)).To(Succeed())
				g.Expect(authSecret.Data).NotTo(ContainElement([]byte(foreignSecretValue)))

				otelCollector := &otelv1beta1.OpenTelemetryCollector{}
				g.Expect(k8sClient.Get(ctx, collectorKey, otelCollector)).To(Succeed())
				g.Expect(otelCollector.Spec.Config.Exporters.Object).NotTo(HaveKey("otlp_http/tenant-1-ctrl_foreign-secret"))
			}, 3*time.Second, interval).Should(Succeed())
		})
	})
})
