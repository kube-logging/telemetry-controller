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

package processor

import (
	"fmt"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

// OutputBatchProcessorID carries the namespace because Output names repeat across tenants.
func OutputBatchProcessorID(output v1alpha1.NamespacedName) string {
	return fmt.Sprintf("batch/%s_%s", output.Namespace, output.Name)
}

func GenerateBatchProcessorForOutput(batch v1alpha1.Batch) map[string]any {
	batchResult := make(map[string]any)
	if batch.Timeout != "" {
		batchResult["timeout"] = batch.Timeout
	}
	if batch.SendBatchSize != 0 {
		batchResult["send_batch_size"] = batch.SendBatchSize
	}
	if batch.SendBatchMaxSize != 0 {
		batchResult["send_batch_max_size"] = batch.SendBatchMaxSize
	}
	if batch.MetadataKeys != nil {
		batchResult["metadata_keys"] = batch.MetadataKeys
	}
	if batch.MetadataCardinalityLimit != 0 {
		batchResult["metadata_cardinality_limit"] = batch.MetadataCardinalityLimit
	}

	return batchResult
}
