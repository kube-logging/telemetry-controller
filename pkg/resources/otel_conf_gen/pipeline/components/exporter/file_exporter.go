// Copyright © 2025 Kube logging authors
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
	"path"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components"
)

const (
	// FileExporterBaseDirectory is the host directory under which every file output gets its own subdirectory.
	FileExporterBaseDirectory = "/var/lib/otelcol/file_exporter"

	defaultFileExporterFileName = "output"
)

func GenerateFileExporter(ctx context.Context, resourceRelations components.ResourceRelations) map[string]any {
	logger := log.FromContext(ctx)

	result := make(map[string]any)
	for _, output := range resourceRelations.OutputsWithSecretData {
		if output.Output.Spec.File != nil {
			fileValuesMarshaled, err := json.Marshal(output.Output.Spec.File)
			if err != nil {
				logger.Error(err, "failed to marshal config for output", "output", output.Output.NamespacedName().String())
				continue
			}
			var fileValues map[string]any
			if err := json.Unmarshal(fileValuesMarshaled, &fileValues); err != nil {
				logger.Error(err, "failed to unmarshal config for output", "output", output.Output.NamespacedName().String())
				continue
			}

			fileValues["path"] = FileExporterPath(output.Output)

			result[fmt.Sprintf("file/%s_%s", output.Output.Namespace, output.Output.Name)] = fileValues
		}
	}

	return result
}

// FileExporterDirectory is the only host directory the output may write to.
func FileExporterDirectory(output v1alpha1.NamespacedName) string {
	return path.Join(FileExporterBaseDirectory, output.Namespace, output.Name)
}

// FileExporterPath maps the tenant-provided path to a single file name inside the output's own directory.
func FileExporterPath(output v1alpha1.Output) string {
	fileName := strings.ReplaceAll(strings.TrimPrefix(path.Clean("/"+output.Spec.File.Path), "/"), "/", "_")
	if fileName == "" {
		fileName = defaultFileExporterFileName
	}

	return path.Join(FileExporterDirectory(output.NamespacedName()), fileName)
}
