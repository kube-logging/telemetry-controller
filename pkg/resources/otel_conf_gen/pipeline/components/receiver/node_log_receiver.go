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

package receiver

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
	"github.com/kube-logging/telemetry-controller/pkg/resources/otel_conf_gen/pipeline/components/processor"
)

// The collector image has no journalctl; the pod mounts the node's /usr and runs the node's binary.
const journalctlPath = "/usr/bin/journalctl"

// GenerateNodeLogReceivers returns the receivers of a NodeLogSource, keyed by component ID.
func GenerateNodeLogReceivers(source v1alpha1.NodeLogSource, dryRunMode bool, tenant v1alpha1.Tenant) map[string]any {
	storage := ""
	if !dryRunMode && tenant.Spec.PersistenceConfig.EnableFileStorage {
		storage = fmt.Sprintf("file_storage/%s", tenant.Name)
	}

	receivers := map[string]any{}

	if source.Spec.Journald != nil {
		receivers["journald/"+source.Name] = withStorage(journaldReceiver(source.Name, *source.Spec.Journald), storage)
	}
	for _, file := range source.Spec.Files {
		include := slices.DeleteFunc(slices.Clone(file.Include), func(path string) bool { return !isNodeLogPath(path) })
		// A receiver without a path makes the collector reject its whole config.
		if len(include) == 0 {
			continue
		}
		receivers[fmt.Sprintf("file_log/%s_%s", source.Name, file.Name)] = withStorage(nodeFileReceiver(source.Name, file, include), storage)
	}

	return receivers
}

func withStorage(receiver map[string]any, storage string) map[string]any {
	if storage != "" {
		receiver["storage"] = storage
	}

	return receiver
}

// The same rule as the CRD: Helm does not update CRDs, so a stored object can predate it.
var nodeLogPath = regexp.MustCompile(`^/var/log/[^\[\]{}\\$]+$`)

func isNodeLogPath(path string) bool {
	return nodeLogPath.MatchString(path) && !strings.Contains(path, "/../") && !strings.HasSuffix(path, "/..")
}

func nodeFileReceiver(sourceName string, file v1alpha1.NodeLogFile, include []string) map[string]any {
	return map[string]any{
		"include": include,
		// Pod logs reach a tenant only through its namespace selectors, and the journal only through journalctl.
		"exclude":           []string{"/var/log/pods/**", "/var/log/containers/**", "/var/log/journal/**"},
		"start_at":          string(file.StartAt),
		"include_file_path": true,
		"include_file_name": false,
		"retry_on_failure":  retryWithoutTimeLimit(),
		"operators": append(sourceAttributes(sourceName, "file"),
			map[string]any{"type": "add", "field": `resource["node_log_source.file"]`, "value": file.Name}),
	}
}

func journaldReceiver(sourceName string, journald v1alpha1.JournaldSource) map[string]any {
	receiver := map[string]any{
		"journalctl_path": journalctlPath,
		// Without it journalctl cuts long fields and prints binary ones as a blob.
		"all":              true,
		"priority":         journald.Priority,
		"start_at":         string(journald.StartAt),
		"retry_on_failure": retryWithoutTimeLimit(),
		"operators":        append([]map[string]any{journalSeverityParser()}, sourceAttributes(sourceName, "journald")...),
	}
	if len(journald.Units) > 0 {
		receiver["units"] = slices.Clone(journald.Units)
	}

	return receiver
}

func retryWithoutTimeLimit() map[string]any {
	return map[string]any{
		"enabled":          true,
		"max_elapsed_time": "0s",
	}
}

// The journal keeps the syslog priority as text in a field; the mapping is the one the OpenTelemetry log data model gives for syslog.
func journalSeverityParser() map[string]any {
	return map[string]any{
		"type":       "severity_parser",
		"if":         "body.PRIORITY != nil",
		"parse_from": "body.PRIORITY",
		"mapping": map[string]any{
			"fatal":  "0",
			"error3": "1",
			"error2": "2",
			"error":  "3",
			"warn":   "4",
			"info2":  "5",
			"info":   "6",
			"debug":  "7",
		},
	}
}

func sourceAttributes(sourceName string, sourceType string) []map[string]any {
	return []map[string]any{
		// A node log has no pod for the k8sattributes processor to look the node up from.
		{"type": "add", "field": `resource["k8s.node.name"]`, "value": fmt.Sprintf("EXPR(env(%q))", processor.NodeNameEnvVar)},
		{"type": "add", "field": `resource["node_log_source.name"]`, "value": sourceName},
		{"type": "add", "field": `resource["node_log_source.type"]`, "value": sourceType},
	}
}
