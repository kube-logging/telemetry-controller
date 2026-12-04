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
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/collector/config/configcompression"
	"go.opentelemetry.io/collector/config/configopaque"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

func TestGenerateOTLPHTTPExporters(t *testing.T) {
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
								OTLPHTTP: &v1alpha1.OTLPHTTP{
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
				"otlp_http/default_output1": map[string]any{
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
								OTLPHTTP: &v1alpha1.OTLPHTTP{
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
				"otlp_http/default_output2": map[string]any{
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
								OTLPHTTP: &v1alpha1.OTLPHTTP{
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
				"otlp_http/default_output3": map[string]any{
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
								OTLPHTTP: &v1alpha1.OTLPHTTP{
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
									Endpoint: new("http://example.com"),
									ProxyURL: new("http://proxy.example.com"),
									TLSSetting: &v1alpha1.TLSClientSetting{
										Insecure:           true,
										InsecureSkipVerify: true,
										ServerName:         "server-name",
									},
									ReadBufferSize:  new(1024),
									WriteBufferSize: new(1024),
									Timeout:         new("5s"),
									Headers: &map[string]configopaque.String{
										"header1": configopaque.String("value1"),
									},
									Compression:          new(configcompression.Type("gzip")),
									MaxIdleConns:         new(10),
									MaxIdleConnsPerHost:  new(10),
									MaxConnsPerHost:      new(10),
									IdleConnTimeout:      new("5s"),
									DisableKeepAlives:    new(true),
									HTTP2ReadIdleTimeout: new("5s"),
									HTTP2PingTimeout:     new("5s"),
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
				"otlp_http/default_output4": map[string]any{
					"endpoint":  "http://example.com",
					"proxy_url": "http://proxy.example.com",
					"tls": map[string]any{
						"insecure":             true,
						"insecure_skip_verify": true,
						"server_name_override": "server-name",
					},
					"read_buffer_size":  float64(1024),
					"write_buffer_size": float64(1024),
					"timeout":           "5s",
					"headers": map[string]any{
						"header1": configopaque.String("value1").String(),
					},
					"compression":        "gzip",
					"max_conns_per_host": float64(10),
					"keepalive": map[string]any{
						"enabled":                 false,
						"idle_conn_timeout":       "5s",
						"max_idle_conns":          float64(10),
						"max_idle_conns_per_host": float64(10),
					},
					"http2_read_idle_timeout": "5s",
					"http2_ping_timeout":      "5s",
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
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expectedResult, GenerateOTLPHTTPExporters(context.TODO(), tt.resourceRelations))
		})
	}
}

func TestGenerateOTLPHTTPExporters_KeepaliveSettings(t *testing.T) {
	tests := map[string]struct {
		client        v1alpha1.HTTPClientConfig
		wantKeepalive any
	}{
		"idle connection settings move under keepalive": {
			client: v1alpha1.HTTPClientConfig{
				MaxIdleConns:        new(10),
				MaxIdleConnsPerHost: new(5),
				IdleConnTimeout:     new("5s"),
			},
			wantKeepalive: map[string]any{
				"max_idle_conns":          float64(10),
				"max_idle_conns_per_host": float64(5),
				"idle_conn_timeout":       "5s",
			},
		},
		"disable_keep_alives turns keepalive off": {
			client:        v1alpha1.HTTPClientConfig{DisableKeepAlives: new(true)},
			wantKeepalive: map[string]any{"enabled": false},
		},
		"keep-alives left on need no keepalive block": {
			client:        v1alpha1.HTTPClientConfig{DisableKeepAlives: new(false)},
			wantKeepalive: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			relations := relationsWithOutput(v1alpha1.OutputSpec{OTLPHTTP: &v1alpha1.OTLPHTTP{HTTPClientConfig: tt.client}})
			config, ok := GenerateOTLPHTTPExporters(context.TODO(), relations)["otlp_http/default_out"].(map[string]any)
			require.True(t, ok, "no exporter was generated for the output")

			assert.Equal(t, tt.wantKeepalive, config["keepalive"])
			for _, removedKey := range []string{"max_idle_conns", "max_idle_conns_per_host", "idle_conn_timeout", "disable_keep_alives"} {
				assert.NotContains(t, config, removedKey)
			}
		})
	}
}
