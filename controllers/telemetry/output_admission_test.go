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
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

// The shared collector rejects its whole config on these values, so the API server must not store them.
var _ = Describe("Output admission", func() {
	admit := func(spec v1alpha1.OutputSpec) error {
		output := &v1alpha1.Output{Name: "admission", Namespace: metav1.NamespaceDefault, Spec: spec}
		return k8sClient.Create(ctx, output, client.DryRunAll)
	}
	withRetry := func(retry v1alpha1.BackOffConfig) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{OTLPGRPC: &v1alpha1.OTLPGRPC{Endpoint: new("receiver:4317"), RetryConfig: &retry}}
	}
	withRotation := func(rotation v1alpha1.Rotation) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{File: &v1alpha1.File{Rotation: &rotation}}
	}
	withElasticsearch := func(elasticsearch v1alpha1.Elasticsearch) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{Elasticsearch: &elasticsearch}
	}
	withQueue := func(queue v1alpha1.QueueSettings) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{OTLPGRPC: &v1alpha1.OTLPGRPC{Endpoint: new("receiver:4317"), QueueConfig: &queue}}
	}
	withQueueBatch := func(batch v1alpha1.QueueBatch) v1alpha1.OutputSpec {
		return withQueue(v1alpha1.QueueSettings{Batch: &batch})
	}
	withBatchProcessor := func(batch v1alpha1.Batch) v1alpha1.OutputSpec {
		return v1alpha1.OutputSpec{OTLPGRPC: &v1alpha1.OTLPGRPC{Endpoint: new("receiver:4317")}, Batch: &batch}
	}

	DescribeTable("accepts",
		func(spec v1alpha1.OutputSpec) {
			Expect(admit(spec)).To(Succeed())
		},
		Entry("retry factors inside the collector's range",
			withRetry(v1alpha1.BackOffConfig{Multiplier: new("1.5"), RandomizationFactor: new("0.5")})),
		Entry("the boundary retry factors",
			withRetry(v1alpha1.BackOffConfig{Multiplier: new("0"), RandomizationFactor: new("1")})),
		Entry("a zero Elasticsearch discover interval, which turns discovery off",
			withElasticsearch(v1alpha1.Elasticsearch{Discover: &v1alpha1.ElasticsearchDiscover{Interval: new("0")}})),
		Entry("a duration with several units and a fraction",
			withRetry(v1alpha1.BackOffConfig{InitialInterval: new("1.5s"), MaxElapsedTime: new("1h30m")})),
		Entry("the smallest queue the collector accepts",
			withQueue(v1alpha1.QueueSettings{NumConsumers: new(1), QueueSize: new(1)})),
		Entry("a queue batch with the size limits at their ends",
			withQueueBatch(v1alpha1.QueueBatch{FlushTimeout: "1ms", MinSize: new(0), MaxSize: new(0)})),
		Entry("a queue batch max_size equal to min_size",
			withQueueBatch(v1alpha1.QueueBatch{MinSize: new(100), MaxSize: new(100)})),
		Entry("a queue batch min_size without a limit, which a max_size of 0 is",
			withQueueBatch(v1alpha1.QueueBatch{MinSize: new(100), MaxSize: new(0)})),
		Entry("a batch processor max size equal to its size",
			withBatchProcessor(v1alpha1.Batch{SendBatchSize: 100, SendBatchMaxSize: 100})),
		Entry("a batch processor size without a max size",
			withBatchProcessor(v1alpha1.Batch{SendBatchSize: 100})),
	)

	DescribeTable("rejects",
		func(spec v1alpha1.OutputSpec, rejectedField string) {
			err := admit(spec)
			Expect(apierrors.IsInvalid(err)).To(BeTrue(), "got: %v", err)
			Expect(err.Error()).To(ContainSubstring(rejectedField))
		},
		Entry("a retry multiplier that is not a number",
			withRetry(v1alpha1.BackOffConfig{Multiplier: new("fast")}), "retry_on_failure.multiplier"),
		Entry("a negative retry multiplier",
			withRetry(v1alpha1.BackOffConfig{Multiplier: new("-1")}), "retry_on_failure.multiplier"),
		Entry("a retry randomization factor above 1",
			withRetry(v1alpha1.BackOffConfig{RandomizationFactor: new("1.5")}), "retry_on_failure.randomization_factor"),
		Entry("a negative retry randomization factor",
			withRetry(v1alpha1.BackOffConfig{RandomizationFactor: new("-0.5")}), "retry_on_failure.randomization_factor"),
		Entry("a negative file rotation size",
			withRotation(v1alpha1.Rotation{MaxMegabytes: -1}), "rotation.max_megabytes"),
		Entry("a negative file rotation age",
			withRotation(v1alpha1.Rotation{MaxDays: -1}), "rotation.max_days"),
		Entry("a negative file rotation backup count",
			withRotation(v1alpha1.Rotation{MaxBackups: -1}), "rotation.max_backups"),
		Entry("a negative limit of open files",
			v1alpha1.OutputSpec{File: &v1alpha1.File{GroupBy: &v1alpha1.GroupBy{MaxOpenFiles: -1}}}, "group_by.max_open_files"),
		Entry("an Elasticsearch flush interval that is not a duration",
			withElasticsearch(v1alpha1.Elasticsearch{Flush: &v1alpha1.ElasticsearchFlush{Interval: new("soon")}}), "flush.interval"),
		Entry("an Elasticsearch retry start interval that is not a duration",
			withElasticsearch(v1alpha1.Elasticsearch{Retry: &v1alpha1.ElasticsearchRetry{InitialInterval: new("soon")}}), "retry.initial_interval"),
		Entry("an Elasticsearch retry interval limit that is not a duration",
			withElasticsearch(v1alpha1.Elasticsearch{Retry: &v1alpha1.ElasticsearchRetry{MaxInterval: new("soon")}}), "retry.max_interval"),
		Entry("an Elasticsearch discover interval that is not a duration",
			withElasticsearch(v1alpha1.Elasticsearch{Discover: &v1alpha1.ElasticsearchDiscover{Interval: new("soon")}}), "discover.interval"),
		Entry("a retry duration in days, a unit the collector does not have",
			withRetry(v1alpha1.BackOffConfig{MaxElapsedTime: new("1d")}), "retry_on_failure.max_elapsed_time"),
		Entry("an Elasticsearch flush interval in weeks, a unit the collector does not have",
			withElasticsearch(v1alpha1.Elasticsearch{Flush: &v1alpha1.ElasticsearchFlush{Interval: new("2w")}}), "flush.interval"),
		Entry("a batch timeout written in words",
			v1alpha1.OutputSpec{
				OTLPGRPC: &v1alpha1.OTLPGRPC{Endpoint: new("receiver:4317")},
				Batch:    &v1alpha1.Batch{Timeout: "5 minutes"},
			}, "batch.timeout"),
		Entry("a negative duration",
			withRetry(v1alpha1.BackOffConfig{InitialInterval: new("-5s")}), "retry_on_failure.initial_interval"),
		Entry("a queue without consumers",
			withQueue(v1alpha1.QueueSettings{NumConsumers: new(0)}), "sending_queue.num_consumers"),
		Entry("a queue without room",
			withQueue(v1alpha1.QueueSettings{QueueSize: new(0)}), "sending_queue.queue_size"),
		Entry("a queue batch flush timeout of zero",
			withQueueBatch(v1alpha1.QueueBatch{FlushTimeout: "0s"}), "sending_queue.batch.flush_timeout"),
		Entry("a queue batch flush timeout of zero in several units",
			withQueueBatch(v1alpha1.QueueBatch{FlushTimeout: "0h0m0.0s"}), "sending_queue.batch.flush_timeout"),
		Entry("a negative queue batch min_size",
			withQueueBatch(v1alpha1.QueueBatch{MinSize: new(-1)}), "sending_queue.batch.min_size"),
		Entry("a negative queue batch max_size",
			withQueueBatch(v1alpha1.QueueBatch{MaxSize: new(-1)}), "sending_queue.batch.max_size"),
		Entry("a queue batch max_size below min_size",
			withQueueBatch(v1alpha1.QueueBatch{MinSize: new(100), MaxSize: new(50)}), "sending_queue.batch"),
		Entry("a batch processor max size below its size",
			withBatchProcessor(v1alpha1.Batch{SendBatchSize: 100, SendBatchMaxSize: 50}), "spec.batch"),
		Entry("an Elasticsearch output without workers",
			withElasticsearch(v1alpha1.Elasticsearch{NumWorkers: new(0)}), "elasticsearch.num_workers"),
		Entry("an Elasticsearch flush interval of zero",
			withElasticsearch(v1alpha1.Elasticsearch{Flush: &v1alpha1.ElasticsearchFlush{Interval: new("0s")}}), "flush.interval"),
		Entry("a negative Elasticsearch flush size",
			withElasticsearch(v1alpha1.Elasticsearch{Flush: &v1alpha1.ElasticsearchFlush{Bytes: new(-1)}}), "flush.bytes"),
		Entry("a negative Elasticsearch retry count",
			withElasticsearch(v1alpha1.Elasticsearch{Retry: &v1alpha1.ElasticsearchRetry{MaxRetries: new(-1)}}), "retry.max_retries"),
	)
})
