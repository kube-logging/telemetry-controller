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
	"math"
	"strconv"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

type queueBatchPartitionWrapper struct {
	MetadataKeys []string `json:"metadata_keys,omitempty"`
}

type queueBatchWrapper struct {
	FlushTimeout string                      `json:"flush_timeout,omitempty"`
	MinSize      *int                        `json:"min_size,omitempty"`
	MaxSize      *int                        `json:"max_size,omitempty"`
	Sizer        *string                     `json:"sizer,omitempty"`
	Partition    *queueBatchPartitionWrapper `json:"partition,omitempty"`
}

func newQueueBatchWrapper(batch *v1alpha1.QueueBatch) *queueBatchWrapper {
	w := &queueBatchWrapper{
		FlushTimeout: batch.FlushTimeout,
		MinSize:      batch.MinSize,
		MaxSize:      batch.MaxSize,
		Sizer:        batch.Sizer,
	}
	if len(batch.MetadataKeys) > 0 {
		w.Partition = &queueBatchPartitionWrapper{
			MetadataKeys: batch.MetadataKeys,
		}
	}
	return w
}

type queueWrapper struct {
	// Enabled indicates whether to not enqueue batches before sending to the consumerSender.
	Enabled *bool `json:"enabled,omitempty"`

	// NumConsumers is the number of consumers from the queue.
	NumConsumers *int `json:"num_consumers,omitempty"`

	// QueueSize is the maximum size the queue can accept.
	// Default value is 1000.
	QueueSize *int `json:"queue_size,omitempty"`

	// Sizer defines how queue size and batching are measured: "requests", "items", or "bytes".
	Sizer *string `json:"sizer,omitempty"`

	// WaitForResult determines if incoming requests are blocked until processed.
	WaitForResult *bool `json:"wait_for_result,omitempty"`

	// BlockOnOverflow blocks requests when the queue is full instead of rejecting them.
	BlockOnOverflow *bool `json:"block_on_overflow,omitempty"`

	// If Storage is not empty, enables the persistent storage and uses the component specified
	// as a storage extension for the persistent queue.
	Storage *string `json:"storage,omitempty"`

	// Batch configures batching within the sending queue.
	Batch *queueBatchWrapper `json:"batch,omitempty"`
}

func (q *queueWrapper) setDefaultQueueSettings(apiQueueSettings *v1alpha1.QueueSettings) {
	q.Enabled = new(true)
	q.QueueSize = new(1000)

	if apiQueueSettings != nil {
		if apiQueueSettings.NumConsumers != nil {
			q.NumConsumers = apiQueueSettings.NumConsumers
		}
		if apiQueueSettings.QueueSize != nil {
			q.QueueSize = apiQueueSettings.QueueSize
		}
		if apiQueueSettings.Sizer != nil {
			q.Sizer = apiQueueSettings.Sizer
		}
		if apiQueueSettings.WaitForResult != nil {
			q.WaitForResult = apiQueueSettings.WaitForResult
		}
		if apiQueueSettings.BlockOnOverflow != nil {
			q.BlockOnOverflow = apiQueueSettings.BlockOnOverflow
		}
		if apiQueueSettings.Batch != nil {
			q.Batch = newQueueBatchWrapper(apiQueueSettings.Batch)
		}
	}
	q.fitUnsetBatchSize(defaultBatchSizes)
}

// batchSizeDefaults are the collector's defaults for sending_queue.batch, measured with `validate` on the collector binary. A maxSize of 0 is no limit.
type batchSizeDefaults struct{ minSize, maxSize int }

var (
	defaultBatchSizes              = batchSizeDefaults{minSize: 8192}
	elasticsearchDefaultBatchSizes = batchSizeDefaults{minSize: 1_000_000, maxSize: 5_000_000}
)

// fitUnsetBatchSize gives a size that the Output left unset the value of the other size, when the collector's default for it conflicts: the collector rejects a max_size below min_size.
func (q *queueWrapper) fitUnsetBatchSize(collectorDefaults batchSizeDefaults) {
	if q.Batch == nil {
		return
	}

	minSize, maxSize := q.Batch.MinSize, q.Batch.MaxSize
	switch {
	case minSize == nil && maxSize != nil && *maxSize > 0 && *maxSize < collectorDefaults.minSize:
		q.Batch.MinSize = new(*maxSize)
	case maxSize == nil && minSize != nil && collectorDefaults.maxSize > 0 && *minSize > collectorDefaults.maxSize:
		q.Batch.MaxSize = new(*minSize)
	}
}

type backOffWrapper struct {
	// Enabled indicates whether to retry sending the batch to the consumerSender in case of a failure.
	Enabled *bool `json:"enabled,omitempty"`

	// InitialInterval the time to wait after the first failure before retrying.
	InitialInterval *string `json:"initial_interval,omitempty"`

	// RandomizationFactor is a random factor used to calculate next backoffs
	// Randomized interval = RetryInterval * (1 ± RandomizationFactor)
	RandomizationFactor *float64 `json:"randomization_factor,omitempty"`

	// Multiplier is the value multiplied by the backoff interval bounds
	Multiplier *float64 `json:"multiplier,omitempty"`

	// MaxInterval is the upper bound on backoff interval. Once this value is reached the delay between
	// consecutive retries will always be `MaxInterval`.
	MaxInterval *string `json:"max_interval,omitempty"`

	// MaxElapsedTime is the maximum amount of time (including retries) spent trying to send a request/batch.
	// Once this value is reached, the data is discarded. If set to 0, the retries are never stopped.
	// Default value is 0 to ensure that the data is never discarded.
	MaxElapsedTime *string `json:"max_elapsed_time,omitempty"`
}

// factorFromString leaves a value the collector cannot use to the collector's default: Helm does not update CRDs, so the Output CRD may not have rejected it.
func factorFromString(value *string, maximum float64) *float64 {
	if value == nil {
		return nil
	}

	factor, err := strconv.ParseFloat(*value, 64)
	inCollectorRange := factor >= 0 && factor <= maximum
	if err != nil || !inCollectorRange {
		return nil
	}

	return &factor
}

func (b *backOffWrapper) setDefaultBackOffConfig(apiBackOffConfig *v1alpha1.BackOffConfig) {
	b.Enabled = new(true)
	b.MaxElapsedTime = new("0s")

	if apiBackOffConfig != nil {
		if apiBackOffConfig.InitialInterval != nil {
			b.InitialInterval = apiBackOffConfig.InitialInterval
		}
		b.RandomizationFactor = factorFromString(apiBackOffConfig.RandomizationFactor, 1)
		b.Multiplier = factorFromString(apiBackOffConfig.Multiplier, math.MaxFloat64)
		if apiBackOffConfig.MaxInterval != nil {
			b.MaxInterval = apiBackOffConfig.MaxInterval
		}
		if apiBackOffConfig.MaxElapsedTime != nil {
			b.MaxElapsedTime = apiBackOffConfig.MaxElapsedTime
		}
	}
}
