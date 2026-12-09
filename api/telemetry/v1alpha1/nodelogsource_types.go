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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kube-logging/telemetry-controller/pkg/sdk/model/state"
)

// +kubebuilder:validation:XValidation:rule="has(self.journald) || has(self.files)",message="a source needs journald or files"

// NodeLogSourceSpec defines the desired state of NodeLogSource
type NodeLogSourceSpec struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253

	// The tenant whose subscriptions route the logs of this source.
	Tenant string `json:"tenant"`

	// Collects the systemd journal of the node.
	Journald *JournaldSource `json:"journald,omitempty"`

	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=16

	// Collects log files of the node.
	Files []NodeLogFile `json:"files,omitempty"`
}

// NodeLogFile selects the log files that make up one stream of the node.
type NodeLogFile struct {
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`

	// Names the stream in the collector configuration and on its records.
	Name string `json:"name"`

	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:items:MaxLength=512
	// +kubebuilder:validation:items:Pattern=`^/var/log/[^\[\]{}\\$]+$`
	// +kubebuilder:validation:XValidation:rule="self.all(p, !p.contains('/../') && !p.endsWith('/..') && !p.startsWith('/var/log/pods/') && !p.startsWith('/var/log/containers/'))",message="a path must stay under /var/log and outside the pod logs"

	// Paths of the files under /var/log, with *, ** and ? as wildcards.
	Include []string `json:"include"`

	// +kubebuilder:default=end

	// Where to start in a file when the collector has no saved position.
	StartAt StartAt `json:"startAt,omitempty"`
}

// JournaldSource selects the journal entries to collect.
type JournaldSource struct {
	// +kubebuilder:validation:MaxItems=64
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=256

	// Collects only the entries of these units. Empty means every unit.
	Units []string `json:"units,omitempty"`

	// +kubebuilder:validation:Enum=emerg;alert;crit;err;warning;notice;info;debug
	// +kubebuilder:default=info

	// The least severe priority to collect.
	Priority string `json:"priority,omitempty"`

	// +kubebuilder:default=end

	// Where to start in the journal when the collector has no saved position.
	StartAt StartAt `json:"startAt,omitempty"`
}

// +kubebuilder:validation:Enum=beginning;end

// StartAt is the end of a log that a source reads first.
type StartAt string

const (
	StartAtBeginning StartAt = "beginning"
	StartAtEnd       StartAt = "end"
)

// NodeLogSourceStatus defines the observed state of NodeLogSource
type NodeLogSourceStatus struct {
	State         state.State `json:"state,omitempty"`
	Problems      []string    `json:"problems,omitempty"`
	ProblemsCount int         `json:"problemsCount,omitempty"`
}

//+kubebuilder:object:root=true
//+kubebuilder:resource:scope=Cluster,categories=telemetry-all
//+kubebuilder:subresource:status
//+kubebuilder:printcolumn:name="Tenant",type=string,JSONPath=`.spec.tenant`
//+kubebuilder:printcolumn:name="State",type=string,JSONPath=`.status.state`

// NodeLogSource is the Schema for the NodeLogSources API
type NodeLogSource struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   NodeLogSourceSpec   `json:"spec"`
	Status NodeLogSourceStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// NodeLogSourceList contains a list of NodeLogSource
type NodeLogSourceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []NodeLogSource `json:"items"`
}
