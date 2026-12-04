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
	"encoding/json"
	"fmt"

	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension"
)

type OTLPHTTPWrapper struct {
	QueueConfig               *queueWrapper         `json:"sending_queue,omitempty"`
	RetryConfig               *backOffWrapper       `json:"retry_on_failure,omitempty"`
	Keepalive                 *httpKeepaliveWrapper `json:"keepalive,omitempty"`
	v1alpha1.HTTPClientConfig `json:",inline"`
}

type httpKeepaliveWrapper struct {
	Enabled             *bool   `json:"enabled,omitempty"`
	IdleConnTimeout     *string `json:"idle_conn_timeout,omitempty"`
	MaxIdleConns        *int    `json:"max_idle_conns,omitempty"`
	MaxIdleConnsPerHost *int    `json:"max_idle_conns_per_host,omitempty"`
}

// newHTTPKeepaliveWrapper builds the keepalive section that replaced the flat idle connection keys in the collector.
func newHTTPKeepaliveWrapper(client v1alpha1.HTTPClientConfig) *httpKeepaliveWrapper {
	keepalive := httpKeepaliveWrapper{
		IdleConnTimeout:     client.IdleConnTimeout,
		MaxIdleConns:        client.MaxIdleConns,
		MaxIdleConnsPerHost: client.MaxIdleConnsPerHost,
	}
	if client.DisableKeepAlives != nil && *client.DisableKeepAlives {
		keepalive.Enabled = new(false)
	}
	if keepalive == (httpKeepaliveWrapper{}) {
		return nil
	}

	return &keepalive
}

func (w *OTLPHTTPWrapper) mapToOTLPHTTPWrapper(apiConfig *v1alpha1.OTLPHTTP) {
	w.QueueConfig = &queueWrapper{}
	w.RetryConfig = &backOffWrapper{}
	w.QueueConfig.setDefaultQueueSettings(apiConfig.QueueConfig)
	w.RetryConfig.setDefaultBackOffConfig(apiConfig.RetryConfig)

	client := apiConfig.HTTPClientConfig
	w.Keepalive = newHTTPKeepaliveWrapper(client)
	client.IdleConnTimeout, client.MaxIdleConns, client.MaxIdleConnsPerHost, client.DisableKeepAlives = nil, nil, nil, nil
	w.HTTPClientConfig = client
}

func GenerateOTLPHTTPExporters(ctx context.Context, resourceRelations components.ResourceRelations) map[string]any {
	logger := log.FromContext(ctx)

	result := make(map[string]any)
	for _, output := range resourceRelations.OutputsWithSecretData {
		if output.Output.Spec.OTLPHTTP != nil {
			internalConfig := OTLPHTTPWrapper{}
			internalConfig.mapToOTLPHTTPWrapper(output.Output.Spec.OTLPHTTP)
			// An authenticator written by the tenant could name another output's credentials.
			internalConfig.Auth = nil
			tenant, err := resourceRelations.FindTenantForOutput(output.Output.NamespacedName())
			if err != nil {
				logger.Error(err, "failed to find tenant for output, skipping", "output", output.Output.NamespacedName().String())
				continue
			}
			if tenant.Spec.PersistenceConfig.EnableFileStorage {
				internalConfig.QueueConfig.Storage = new(fmt.Sprintf("file_storage/%s", tenant.Name))
			}

			if output.Output.Spec.Authentication != nil {
				if output.Output.Spec.Authentication.BasicAuth != nil {
					internalConfig.Auth = &v1alpha1.Authentication{
						AuthenticatorID: new(extension.BasicAuthExtensionID(output.Output.NamespacedName())),
					}
				} else if output.Output.Spec.Authentication.BearerAuth != nil {
					internalConfig.Auth = &v1alpha1.Authentication{
						AuthenticatorID: new(extension.BearerAuthExtensionID(output.Output.NamespacedName())),
					}
				}
			}
			otlpHTTPValuesMarshaled, err := json.Marshal(internalConfig)
			if err != nil {
				logger.Error(err, "failed to marshal config for output", "output", output.Output.NamespacedName().String())
				continue
			}
			var otlpHTTPValues map[string]any
			if err := json.Unmarshal(otlpHTTPValuesMarshaled, &otlpHTTPValues); err != nil {
				logger.Error(err, "failed to unmarshal config for output", "output", output.Output.NamespacedName().String())
				continue
			}

			result[components.GetExporterNameForOutput(output.Output)] = otlpHTTPValues
		}
	}

	return result
}
