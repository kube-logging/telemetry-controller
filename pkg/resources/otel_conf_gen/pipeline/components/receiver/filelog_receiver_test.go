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
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kube-logging/telemetry-controller/api/telemetry/v1alpha1"
)

type podLogRecord struct {
	time time.Time
	body string
}

// Stands in for stanza, which is not a dependency: its router and its regex parser use Go's regexp too.
func parseAsTheCollector(t *testing.T, line string) (podLogRecord, bool) {
	t.Helper()

	operators := map[string]map[string]any{}
	for _, operator := range GenerateDefaultKubernetesReceiver(nil, false, v1alpha1.Tenant{})["operators"].([]map[string]any) {
		if id, ok := operator["id"].(string); ok {
			operators[id] = operator
		}
	}

	for _, route := range operators["get-format"]["routes"].([]map[string]string) {
		pattern, err := strconv.Unquote(strings.TrimPrefix(route["expr"], "body matches "))
		require.NoError(t, err, route["expr"])
		if !regexp.MustCompile(pattern).MatchString(line) {
			continue
		}

		parser := operators[route["output"]]
		fields := regexp.MustCompile(parser["regex"].(string))
		match := fields.FindStringSubmatch(line)
		require.NotNil(t, match, "the router sent the line to a parser that does not match it")

		timestamp := parser["timestamp"].(map[string]string)
		require.Equal(t, "gotime", timestamp["layout_type"], "the helper reads Go layouts only")
		written, err := time.Parse(timestamp["layout"], match[fields.SubexpIndex("time")])
		require.NoError(t, err)

		return podLogRecord{time: written.UTC(), body: match[fields.SubexpIndex("log")]}, true
	}

	return podLogRecord{}, false
}

func TestPodLogLinesAreParsedInAnyTimeZoneOfTheNode(t *testing.T) {
	want := podLogRecord{time: time.Date(2026, 12, 9, 16, 3, 55, 18123545, time.UTC), body: "ready"}

	tests := map[string]string{
		"a node in UTC":     "2026-12-09T16:03:55.018123545Z stdout F ready",
		"a node behind UTC": "2026-12-09T10:03:55.018123545-06:00 stdout F ready",
	}

	for name, line := range tests {
		t.Run(name, func(t *testing.T) {
			record, parsed := parseAsTheCollector(t, line)

			require.True(t, parsed, "no parser takes the line, so the collector drops it")
			assert.Equal(t, want, record)
		})
	}
}
