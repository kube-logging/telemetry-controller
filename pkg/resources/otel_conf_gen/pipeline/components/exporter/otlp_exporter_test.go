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

package exporter

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/collector/config/configcompression"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

func TestGenerateOTLPGRPCExporters(t *testing.T) {
	tests := []struct {
		name              string
		resourceRelations components.ResourceRelations
		expectedResult    map[string]any
	}{
		{
			name: "Basic auth",
			resourceRelations: components.ResourceRelations{
				Tenants: []v1alpha1.Tenant{
					{
						Name: testTenantName,
						Spec: v1alpha1.TenantSpec{
							PersistenceConfig: v1alpha1.PersistenceConfig{
								EnableFileStorage: true,
							},
						},
					},
				},
				Subscriptions: map[v1alpha1.NamespacedName]v1alpha1.Subscription{
					{
						Name:      "default",
						Namespace: "default",
					}: {
						ObjectMeta: metav1.ObjectMeta{
							Name:      "sub1",
							Namespace: "default",
						},
						Spec: v1alpha1.SubscriptionSpec{
							Outputs: []v1alpha1.NamespacedName{
								{
									Name:      "output1",
									Namespace: "default",
								},
							},
						},
					},
				},
				OutputsWithSecretData: []components.OutputWithSecretData{
					{
						Output: v1alpha1.Output{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "output1",
								Namespace: "default",
							},
							Spec: v1alpha1.OutputSpec{
								OTLPGRPC: &v1alpha1.OTLPGRPC{
									Endpoint: new("http://example.com"),
								},
								Authentication: &v1alpha1.OutputAuth{
									BasicAuth: &v1alpha1.BasicAuthConfig{
										SecretRef: &corev1.SecretReference{
											Name:      "secret-name",
											Namespace: "secret-ns",
										},
										UsernameField: "username",
										PasswordField: "password",
									},
								},
							},
						},
						Secret: corev1.Secret{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "secret-name",
								Namespace: "secret-ns",
							},
							Data: map[string][]byte{
								"username": []byte("user"),
								"password": []byte("pass"),
							},
						},
					},
				},
				TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{
					testTenantName: {
						{
							Name:      "sub1",
							Namespace: "default",
						},
					},
				},
				SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{
					{
						Name:      "sub1",
						Namespace: "default",
					}: {
						{
							Name:      "output1",
							Namespace: "default",
						},
					},
				},
			},
			expectedResult: map[string]any{
				"otlp_grpc/default_output1": map[string]any{
					"endpoint": "http://example.com",
					"auth": map[string]any{
						"authenticator": "basicauth/default_output1",
					},
					"sending_queue": map[string]any{
						"enabled":    true,
						"queue_size": float64(1000),
						"storage":    fmt.Sprintf("file_storage/%s", testTenantName),
					},
					"retry_on_failure": map[string]any{
						"enabled":          true,
						"max_elapsed_time": "0s",
					},
				},
			},
		},
		{
			name: "Bearer auth",
			resourceRelations: components.ResourceRelations{
				Tenants: []v1alpha1.Tenant{
					{
						Name: testTenantName,
						Spec: v1alpha1.TenantSpec{
							PersistenceConfig: v1alpha1.PersistenceConfig{
								EnableFileStorage: true,
							},
						},
					},
				},
				Subscriptions: map[v1alpha1.NamespacedName]v1alpha1.Subscription{
					{
						Name:      "default",
						Namespace: "default",
					}: {
						ObjectMeta: metav1.ObjectMeta{
							Name:      "sub2",
							Namespace: "default",
						},
						Spec: v1alpha1.SubscriptionSpec{
							Outputs: []v1alpha1.NamespacedName{
								{
									Name:      "output2",
									Namespace: "default",
								},
							},
						},
					},
				},
				OutputsWithSecretData: []components.OutputWithSecretData{
					{
						Output: v1alpha1.Output{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "output2",
								Namespace: "default",
							},
							Spec: v1alpha1.OutputSpec{
								OTLPGRPC: &v1alpha1.OTLPGRPC{
									Endpoint: new("http://example.com"),
								},
								Authentication: &v1alpha1.OutputAuth{
									BearerAuth: &v1alpha1.BearerAuthConfig{
										SecretRef: &corev1.SecretReference{
											Name:      "secret-name",
											Namespace: "secret-ns",
										},
										TokenField: "token",
									},
								},
							},
						},
						Secret: corev1.Secret{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "secret-name",
								Namespace: "secret-ns",
							},
							Data: map[string][]byte{
								"token": []byte("token-value"),
							},
						},
					},
				},
				TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{
					testTenantName: {
						{
							Name:      "sub2",
							Namespace: "default",
						},
					},
				},
				SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{
					{
						Name:      "sub2",
						Namespace: "default",
					}: {
						{
							Name:      "output2",
							Namespace: "default",
						},
					},
				},
			},
			expectedResult: map[string]any{
				"otlp_grpc/default_output2": map[string]any{
					"endpoint": "http://example.com",
					"auth": map[string]any{
						"authenticator": "bearertokenauth/default_output2",
					},
					"sending_queue": map[string]any{
						"enabled":    true,
						"queue_size": float64(1000),
						"storage":    fmt.Sprintf("file_storage/%s", testTenantName),
					},
					"retry_on_failure": map[string]any{
						"enabled":          true,
						"max_elapsed_time": "0s",
					},
				},
			},
		},
		{
			name: "No auth",
			resourceRelations: components.ResourceRelations{
				Tenants: []v1alpha1.Tenant{
					{
						Name: testTenantName,
						Spec: v1alpha1.TenantSpec{
							PersistenceConfig: v1alpha1.PersistenceConfig{
								EnableFileStorage: true,
							},
						},
					},
				},
				Subscriptions: map[v1alpha1.NamespacedName]v1alpha1.Subscription{
					{
						Name:      "default",
						Namespace: "default",
					}: {
						ObjectMeta: metav1.ObjectMeta{
							Name:      "sub3",
							Namespace: "default",
						},
						Spec: v1alpha1.SubscriptionSpec{
							Outputs: []v1alpha1.NamespacedName{
								{
									Name:      "output3",
									Namespace: "default",
								},
							},
						},
					},
				},
				OutputsWithSecretData: []components.OutputWithSecretData{
					{
						Output: v1alpha1.Output{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "output3",
								Namespace: "default",
							},
							Spec: v1alpha1.OutputSpec{
								OTLPGRPC: &v1alpha1.OTLPGRPC{
									Endpoint: new("http://example.com"),
								},
							},
						},
					},
				},
				TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{
					testTenantName: {
						{
							Name:      "sub3",
							Namespace: "default",
						},
					},
				},
				SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{
					{
						Name:      "sub3",
						Namespace: "default",
					}: {
						{
							Name:      "output3",
							Namespace: "default",
						},
					},
				},
			},
			expectedResult: map[string]any{
				"otlp_grpc/default_output3": map[string]any{
					"endpoint": "http://example.com",
					"sending_queue": map[string]any{
						"enabled":    true,
						"queue_size": float64(1000),
						"storage":    fmt.Sprintf("file_storage/%s", testTenantName),
					},
					"retry_on_failure": map[string]any{
						"enabled":          true,
						"max_elapsed_time": "0s",
					},
				},
			},
		},
		{
			name: "Queue batch settings",
			resourceRelations: components.ResourceRelations{
				Tenants: []v1alpha1.Tenant{
					{
						Name: testTenantName,
						Spec: v1alpha1.TenantSpec{
							PersistenceConfig: v1alpha1.PersistenceConfig{
								EnableFileStorage: true,
							},
						},
					},
				},
				Subscriptions: map[v1alpha1.NamespacedName]v1alpha1.Subscription{
					{
						Name:      "default",
						Namespace: "default",
					}: {
						ObjectMeta: metav1.ObjectMeta{
							Name:      "sub-batch",
							Namespace: "default",
						},
						Spec: v1alpha1.SubscriptionSpec{
							Outputs: []v1alpha1.NamespacedName{
								{
									Name:      "output-batch",
									Namespace: "default",
								},
							},
						},
					},
				},
				OutputsWithSecretData: []components.OutputWithSecretData{
					{
						Output: v1alpha1.Output{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "output-batch",
								Namespace: "default",
							},
							Spec: v1alpha1.OutputSpec{
								OTLPGRPC: &v1alpha1.OTLPGRPC{
									Endpoint: new("http://example.com"),
									QueueConfig: &v1alpha1.QueueSettings{
										Batch: &v1alpha1.QueueBatch{
											FlushTimeout: "200ms",
											MinSize:      new(8192),
											MaxSize:      new(0),
											Sizer:        new("items"),
											MetadataKeys: []string{"k8s.namespace.name"},
										},
									},
								},
							},
						},
					},
				},
				TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{
					testTenantName: {
						{
							Name:      "sub-batch",
							Namespace: "default",
						},
					},
				},
				SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{
					{
						Name:      "sub-batch",
						Namespace: "default",
					}: {
						{
							Name:      "output-batch",
							Namespace: "default",
						},
					},
				},
			},
			expectedResult: map[string]any{
				"otlp_grpc/default_output-batch": map[string]any{
					"endpoint": "http://example.com",
					"sending_queue": map[string]any{
						"enabled":    true,
						"queue_size": float64(1000),
						"storage":    fmt.Sprintf("file_storage/%s", testTenantName),
						"batch": map[string]any{
							"flush_timeout": "200ms",
							"min_size":      float64(8192),
							"max_size":      float64(0),
							"sizer":         "items",
							"partition": map[string]any{
								"metadata_keys": []any{"k8s.namespace.name"},
							},
						},
					},
					"retry_on_failure": map[string]any{
						"enabled":          true,
						"max_elapsed_time": "0s",
					},
				},
			},
		},
		{
			name: "All fields set",
			resourceRelations: components.ResourceRelations{
				Tenants: []v1alpha1.Tenant{
					{
						Name: testTenantName,
						Spec: v1alpha1.TenantSpec{
							PersistenceConfig: v1alpha1.PersistenceConfig{
								EnableFileStorage: true,
							},
						},
					},
				},
				Subscriptions: map[v1alpha1.NamespacedName]v1alpha1.Subscription{
					{
						Name:      "default",
						Namespace: "default",
					}: {
						ObjectMeta: metav1.ObjectMeta{
							Name:      "sub4",
							Namespace: "default",
						},
						Spec: v1alpha1.SubscriptionSpec{
							Outputs: []v1alpha1.NamespacedName{
								{
									Name:      "output4",
									Namespace: "default",
								},
							},
						},
					},
				},
				OutputsWithSecretData: []components.OutputWithSecretData{
					{
						Output: v1alpha1.Output{
							ObjectMeta: metav1.ObjectMeta{
								Name:      "output4",
								Namespace: "default",
							},
							Spec: v1alpha1.OutputSpec{
								OTLPGRPC: &v1alpha1.OTLPGRPC{
									QueueConfig: &v1alpha1.QueueSettings{
										NumConsumers: new(10),
										QueueSize:    new(100),
									},
									RetryConfig: &v1alpha1.BackOffConfig{
										InitialInterval:     new("5s"),
										RandomizationFactor: new("0.1"),
										Multiplier:          new("2.0"),
										MaxInterval:         new("10s"),
										MaxElapsedTime:      new("1m0s"),
									},
									Timeout:     new("5s"),
									Endpoint:    new("http://example.com"),
									Compression: new(configcompression.Type("gzip")),
									TLSSetting: &v1alpha1.TLSClientSetting{
										Insecure:           true,
										InsecureSkipVerify: true,
										ServerName:         "server-name",
									},
									Keepalive: &v1alpha1.KeepaliveClientConfig{
										Time:                new("5s"),
										Timeout:             new("5s"),
										PermitWithoutStream: true,
									},
									ReadBufferSize:  new(1024),
									WriteBufferSize: new(1024),
									WaitForReady:    new(true),
									Headers: &map[string]string{
										"header1": "value1",
									},
									BalancerName: new("round_robin"),
									Authority:    new("authority"),
								},
							},
						},
					},
				},
				TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{
					testTenantName: {
						{
							Name:      "sub4",
							Namespace: "default",
						},
					},
				},
				SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{
					{
						Name:      "sub4",
						Namespace: "default",
					}: {
						{
							Name:      "output4",
							Namespace: "default",
						},
					},
				},
			},
			expectedResult: map[string]any{
				"otlp_grpc/default_output4": map[string]any{
					"endpoint": "http://example.com",
					"tls": map[string]any{
						"insecure":             true,
						"insecure_skip_verify": true,
						"server_name_override": "server-name",
					},
					"compression": "gzip",
					"keepalive": map[string]any{
						"time":                  "5s",
						"timeout":               "5s",
						"permit_without_stream": true,
					},
					"read_buffer_size":  float64(1024),
					"write_buffer_size": float64(1024),
					"wait_for_ready":    true,
					"headers": map[string]any{
						"header1": "value1",
					},
					"balancer_name": "round_robin",
					"authority":     "authority",
					"sending_queue": map[string]any{
						"enabled":       true,
						"num_consumers": float64(10),
						"queue_size":    float64(100),
						"storage":       fmt.Sprintf("file_storage/%s", testTenantName),
					},
					"retry_on_failure": map[string]any{
						"enabled":              true,
						"initial_interval":     "5s",
						"randomization_factor": "0.1",
						"multiplier":           "2.0",
						"max_interval":         "10s",
						"max_elapsed_time":     "1m0s",
					},
					"timeout": "5s",
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedResult, GenerateOTLPGRPCExporters(context.TODO(), tt.resourceRelations))
		})
	}
}

func TestOTLPExporters_authenticatorOnlyComesFromOutputAuthentication(t *testing.T) {
	const victimAuthenticator = "bearertokenauth/tenant-b_out"

	tests := []struct {
		name           string
		authentication *v1alpha1.OutputAuth
		expectedAuth   any
	}{
		{
			name:         "tenant cannot name another output's authenticator",
			expectedAuth: nil,
		},
		{
			name:           "own authentication replaces a tenant-written authenticator",
			authentication: &v1alpha1.OutputAuth{BearerAuth: &v1alpha1.BearerAuthConfig{}},
			expectedAuth:   map[string]any{"authenticator": "bearertokenauth/tenant-a_out"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenantWritten := &v1alpha1.Authentication{AuthenticatorID: new(victimAuthenticator)}
			relations := func(spec v1alpha1.OutputSpec) components.ResourceRelations {
				output := v1alpha1.Output{Name: "out", Namespace: "tenant-a", Spec: spec}
				subscription := v1alpha1.NamespacedName{Namespace: "tenant-a", Name: "sub"}
				return components.ResourceRelations{
					Tenants:               []v1alpha1.Tenant{{Name: "tenant-a"}},
					OutputsWithSecretData: []components.OutputWithSecretData{{Output: output}},
					TenantSubscriptionMap: map[string][]v1alpha1.NamespacedName{"tenant-a": {subscription}},
					SubscriptionOutputMap: map[v1alpha1.NamespacedName][]v1alpha1.NamespacedName{subscription: {output.NamespacedName()}},
				}
			}

			grpc := GenerateOTLPGRPCExporters(context.TODO(), relations(v1alpha1.OutputSpec{
				OTLPGRPC:       &v1alpha1.OTLPGRPC{Endpoint: new("sink:4317"), Auth: tenantWritten},
				Authentication: tt.authentication,
			}))
			http := GenerateOTLPHTTPExporters(context.TODO(), relations(v1alpha1.OutputSpec{
				OTLPHTTP:       &v1alpha1.OTLPHTTP{Endpoint: new("http://sink:4318"), Auth: tenantWritten},
				Authentication: tt.authentication,
			}))

			assert.Equal(t, tt.expectedAuth, grpc["otlp_grpc/tenant-a_out"].(map[string]any)["auth"])
			assert.Equal(t, tt.expectedAuth, http["otlp_http/tenant-a_out"].(map[string]any)["auth"])
			assert.Equal(t, victimAuthenticator, *tenantWritten.AuthenticatorID, "the output object must not be mutated")
		})
	}
}
