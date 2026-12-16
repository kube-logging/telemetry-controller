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

import "k8s.io/apimachinery/pkg/api/equality"

// statusChanged takes two pointers so that a pointer is never compared with a value; omitempty drops an empty list, so it reads back as nil and must equal one.
func statusChanged[T any](before, after *T) bool {
	return !equality.Semantic.DeepEqual(before, after)
}
