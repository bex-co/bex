/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package metrics

import (
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func strp(s string) *string { return &s }

// w2/m1010: a time bound sent "" or garbled is refused where it used to read
// as omitted, in Render's get_metrics handler wording on the MCP tool it names
// and REST's sentence on GraphQL and the bex-only tool.
func TestGetMetricsWindowRefusesAPresentBoundInRendersWords(t *testing.T) {
	for _, tc := range []struct {
		name string
		args getMetricsArgs
		want string
	}{
		{"empty start", getMetricsArgs{StartTime: strp("")}, `invalid startTime format, expected RFC3339: parsing time "" as "2006-01-02T15:04:05Z07:00": cannot parse "" as "2006"`},
		{"garbled end", getMetricsArgs{EndTime: strp("yesterday")}, `invalid endTime format, expected RFC3339: parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`},
	} {
		_, _, err := tc.args.window()
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != tc.want {
			t.Errorf("%s: err = %v, want a 400 saying %q", tc.name, err, tc.want)
		}
	}
	start, end, err := getMetricsArgs{}.window()
	if err != nil || !start.IsZero() || !end.IsZero() {
		t.Errorf("omitted bounds = %v %v %v, want open bounds", start, end, err)
	}
	if start, _, err := (getMetricsArgs{StartTime: strp("2026-07-05T00:00:00Z")}).window(); err != nil || start.IsZero() {
		t.Errorf("a valid start = %v %v", start, err)
	}
}

func TestGraphQLMetricsWindowRefusesAPresentBound(t *testing.T) {
	for _, input := range []map[string]any{{"start": ""}, {"end": ""}, {"start": "yesterday"}} {
		if _, _, _, err := windowFromInput(input); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "must be an RFC3339 timestamp") {
			t.Errorf("windowFromInput(%v) = %v, want the RFC3339 refusal", input, err)
		}
	}
	if _, _, _, err := windowFromInput(map[string]any{}); err != nil {
		t.Errorf("omitted bounds refused: %v", err)
	}
}
