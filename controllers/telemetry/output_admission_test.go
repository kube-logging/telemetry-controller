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
	)
})
