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
	"maps"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

// The collector mounts the node's log directory, so the API server must not store a spec that reaches outside it.
var _ = Describe("NodeLogSource admission", func() {
	admit := func(spec v1alpha1.NodeLogSourceSpec) error {
		source := &v1alpha1.NodeLogSource{Name: "admission", Spec: spec}
		return k8sClient.Create(ctx, source, client.DryRunAll)
	}

	admitManifest := func(fields map[string]any) error {
		source := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": v1alpha1.GroupVersion.String(),
			"kind":       "NodeLogSource",
			"metadata":   map[string]any{"name": "admission"},
		}}
		maps.Copy(source.Object, fields)
		return k8sClient.Create(ctx, source, client.DryRunAll)
	}

	withJournald := func(journald v1alpha1.JournaldSource) v1alpha1.NodeLogSourceSpec {
		return v1alpha1.NodeLogSourceSpec{Tenant: "tenant", Journald: &journald}
	}

	withFiles := func(files ...v1alpha1.NodeLogFile) v1alpha1.NodeLogSourceSpec {
		return v1alpha1.NodeLogSourceSpec{Tenant: "tenant", Files: files}
	}
	withFile := func(include ...string) v1alpha1.NodeLogSourceSpec {
		// An empty list instead of null, which the API server would turn down as a missing field.
		return withFiles(v1alpha1.NodeLogFile{Name: "file", Include: append([]string{}, include...)})
	}

	DescribeTable("accepts",
		func(spec v1alpha1.NodeLogSourceSpec) {
			Expect(admit(spec)).To(Succeed())
		},
		Entry("the journal of some units from its start, debug entries included",
			withJournald(v1alpha1.JournaldSource{Units: []string{"kubelet.service"}, Priority: "debug", StartAt: v1alpha1.StartAtBeginning})),
		Entry("a file and a glob under the log directory",
			withFile("/var/log/audit/audit.log", "/var/log/app/*.log")),
		Entry("the wildcards that the collector always parses",
			withFile("/var/log/**/*.log", "/var/log/app?.log")),
		Entry("a file read from its start",
			withFiles(v1alpha1.NodeLogFile{Name: "setup", Include: []string{"/var/log/setup.log"}, StartAt: v1alpha1.StartAtBeginning})),
	)

	DescribeTable("rejects",
		func(spec v1alpha1.NodeLogSourceSpec, rejectedField string) {
			err := admit(spec)
			Expect(apierrors.IsInvalid(err)).To(BeTrue(), "got: %v", err)
			Expect(err.Error()).To(ContainSubstring(rejectedField))
		},
		Entry("a journal priority that journalctl does not have",
			withJournald(v1alpha1.JournaldSource{Priority: "verbose"}), "journald.priority"),
		Entry("a journal start position other than its two ends",
			withJournald(v1alpha1.JournaldSource{StartAt: "middle"}), "journald.startAt"),
		Entry("a file outside the log directory",
			withFile("/etc/shadow"), "files[0].include"),
		Entry("a directory whose name only starts like the log directory",
			withFile("/var/logx/app.log"), "files[0].include"),
		Entry("a path that climbs out of the log directory",
			withFile("/var/log/../../etc/shadow"), "files[0].include"),
		Entry("a path that ends above the log directory",
			withFile("/var/log/.."), "files[0].include"),
		Entry("a good path beside a bad one",
			withFile("/var/log/app.log", "/etc/shadow"), "files[0].include"),
		Entry("a file source without a path",
			withFile(), "files[0].include"),
		Entry("an open bracket, which the collector fails to parse",
			withFile("/var/log/app[.log"), "files[0].include"),
		Entry("an open brace, which the collector fails to parse",
			withFile("/var/log/{app.log"), "files[0].include"),
		Entry("a value that the collector would expand",
			withFile("/var/log/${file:/etc/hostname}"), "files[0].include"),
		Entry("the pod log directory, which belongs to the tenants' namespaces",
			withFile("/var/log/pods/*/*/*.log"), "files[0].include"),
		Entry("the container log links",
			withFile("/var/log/containers/*.log"), "files[0].include"),
		Entry("two file sources with one name",
			withFiles(
				v1alpha1.NodeLogFile{Name: "app", Include: []string{"/var/log/a.log"}},
				v1alpha1.NodeLogFile{Name: "app", Include: []string{"/var/log/b.log"}},
			), "files[1]"),
		Entry("a file source name that cannot be part of a collector component name",
			withFiles(v1alpha1.NodeLogFile{Name: "audit/log", Include: []string{"/var/log/audit/audit.log"}}), "files[0].name"),
		Entry("a source that collects nothing",
			withFiles(), "needs journald or files"),
		Entry("a source with an empty tenant",
			v1alpha1.NodeLogSourceSpec{Journald: &v1alpha1.JournaldSource{}}, "spec.tenant"),
		Entry("an empty unit name",
			withJournald(v1alpha1.JournaldSource{Units: []string{""}}), "journald.units[0]"),
	)

	// The typed client always sends a spec and never an empty list of files, so only a manifest can say these.
	DescribeTable("rejects a manifest",
		func(fields map[string]any, rejectedField string) {
			err := admitManifest(fields)
			Expect(apierrors.IsInvalid(err)).To(BeTrue(), "got: %v", err)
			Expect(err.Error()).To(ContainSubstring(rejectedField))
		},
		Entry("without a spec",
			map[string]any{}, "spec: Required value"),
		Entry("with an empty list of files and no journal",
			map[string]any{"spec": map[string]any{"tenant": "tenant", "files": []any{}}}, "spec.files"),
	)

	It("fills in the documented defaults", func() {
		source := &v1alpha1.NodeLogSource{
			Name: "defaults",
			Spec: v1alpha1.NodeLogSourceSpec{
				Tenant:   "tenant",
				Journald: &v1alpha1.JournaldSource{},
				Files:    []v1alpha1.NodeLogFile{{Name: "file", Include: []string{"/var/log/app.log"}}},
			},
		}

		Expect(k8sClient.Create(ctx, source, client.DryRunAll)).To(Succeed())

		Expect(source.Spec.Journald.Priority).To(Equal("info"))
		Expect(source.Spec.Journald.StartAt).To(Equal(v1alpha1.StartAtEnd))
		Expect(source.Spec.Files[0].StartAt).To(Equal(v1alpha1.StartAtEnd))
	})
})
