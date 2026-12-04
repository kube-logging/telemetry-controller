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

package exporter

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/extension"
)

type ElasticsearchWrapper struct {
	*v1alpha1.Elasticsearch

	// Shadows Elasticsearch.QueueConfig to use wrapper type with defaults.
	QueueConfig *queueWrapper `json:"sending_queue,omitempty"`
	// Shadows Elasticsearch.Retry to apply the defaults.
	Retry *elasticsearchRetryWrapper `json:"retry,omitempty"`
	// Auth extension reference, set from OutputSpec.Authentication.
	Auth *v1alpha1.Authentication `json:"auth,omitempty"`
}

type elasticsearchRetryWrapper struct {
	v1alpha1.ElasticsearchRetry `json:",inline"`
	RetryOnDocumentStatus       []int `json:"retry_on_document_status,omitempty"`
}

func (w *ElasticsearchWrapper) mapToElasticsearchWrapper(apiConfig *v1alpha1.Elasticsearch) {
	// The collector no longer accepts mapping::mode, flush and num_workers.
	emitted := *apiConfig
	emitted.Mapping, emitted.Flush, emitted.NumWorkers = nil, nil, nil
	w.Elasticsearch = &emitted

	w.Retry = setDefaultElasticsearchRetry(apiConfig.Retry)
	w.QueueConfig = &queueWrapper{}
	w.QueueConfig.setDefaultQueueSettings(apiConfig.QueueConfig)
	w.QueueConfig.applyRemovedElasticsearchSettings(apiConfig.NumWorkers, apiConfig.Flush)
	w.QueueConfig.fitUnsetBatchSize(elasticsearchDefaultBatchSizes)
}

// applyRemovedElasticsearchSettings maps num_workers and flush onto the queue the way the collector did before it removed them.
func (q *queueWrapper) applyRemovedElasticsearchSettings(numWorkers *int, flush *v1alpha1.ElasticsearchFlush) {
	if q.NumConsumers == nil {
		q.NumConsumers = numWorkers
	}

	if flush == nil || (flush.Interval == nil && flush.Bytes == nil) {
		return
	}
	batch := queueBatchWrapper{}
	if q.Batch != nil {
		batch = *q.Batch
	}
	if batch.FlushTimeout == "" && flush.Interval != nil {
		batch.FlushTimeout = *flush.Interval
	}
	// The batch settings of the Output win, so a flush.bytes below its min_size is not applied.
	belowMinSize := batch.MinSize != nil && flush.Bytes != nil && *flush.Bytes < *batch.MinSize
	if batch.MaxSize == nil && !belowMinSize {
		batch.MaxSize = flush.Bytes
	}
	q.Batch = &batch
}

func setDefaultElasticsearchRetry(apiRetry *v1alpha1.ElasticsearchRetry) *elasticsearchRetryWrapper {
	retry := v1alpha1.ElasticsearchRetry{
		Enabled: new(true),
	}

	if apiRetry != nil {
		if apiRetry.Enabled != nil {
			retry.Enabled = apiRetry.Enabled
		}
		retry.MaxRetries = apiRetry.MaxRetries
		retry.InitialInterval = apiRetry.InitialInterval
		retry.MaxInterval = apiRetry.MaxInterval
		retry.RetryOnStatus = apiRetry.RetryOnStatus
	}

	// The collector now retries on more statuses by default and reads document retries from their own list.
	if len(retry.RetryOnStatus) == 0 {
		retry.RetryOnStatus = []int{http.StatusTooManyRequests}
	}

	return &elasticsearchRetryWrapper{
		ElasticsearchRetry:    retry,
		RetryOnDocumentStatus: retry.RetryOnStatus,
	}
}

func GenerateElasticsearchExporters(ctx context.Context, resourceRelations components.ResourceRelations) map[string]any {
	logger := log.FromContext(ctx)

	result := make(map[string]any)
	for _, output := range resourceRelations.OutputsWithSecretData {
		if output.Output.Spec.Elasticsearch != nil {
			internalConfig := ElasticsearchWrapper{}
			internalConfig.mapToElasticsearchWrapper(output.Output.Spec.Elasticsearch)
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
			valuesMarshaled, err := json.Marshal(internalConfig)
			if err != nil {
				logger.Error(err, "failed to marshal config for output", "output", output.Output.NamespacedName().String())
				continue
			}
			var values map[string]any
			if err := json.Unmarshal(valuesMarshaled, &values); err != nil {
				logger.Error(err, "failed to unmarshal config for output", "output", output.Output.NamespacedName().String())
				continue
			}

			result[components.GetExporterNameForOutput(output.Output)] = values
		}
	}

	return result
}
