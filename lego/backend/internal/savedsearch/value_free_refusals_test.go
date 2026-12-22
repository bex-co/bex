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

package savedsearch

import (
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// A filter document's refusals name the field, the rule or the values it
// accepts, never a value the caller wrote (w34-routine/438, w22/m1214).
func TestDocumentRefusalsDoNotRepeatTheValue(t *testing.T) {
	m := valueFreeMarker
	for _, tc := range []struct {
		name, viewType, raw, want string
	}{
		{"view type", m, `{"filters": [], "version": 1}`, "type must be one of APPLICATION_LOGS|METRICS|REQUEST_LOGS"},
		{"timeRange.relative", TypeApplicationLogs, `{"filters": [], "timeRange": {"relative": "` + m + `"}, "version": 1}`, "timeRange.relative must be one of"},
		{"legacy TIME_RANGE row", TypeApplicationLogs, `{"filters": [{"field": "TIME_RANGE", "operator": "IS", "values": ["` + m + `"]}], "version": 1}`, "timeRange.relative must be one of"},
		{"legacy TIME_RANGE operator", TypeApplicationLogs, `{"filters": [{"field": "TIME_RANGE", "operator": "` + m + `", "values": ["4h"]}], "version": 1}`, `filter field "TIME_RANGE" has an unknown operator`},
		{"filter field", TypeApplicationLogs, `{"filters": [{"field": "` + m + `", "operator": "IS", "values": ["x"]}], "version": 1}`, "a filter field is not a field of a APPLICATION_LOGS view"},
		{"operator", TypeApplicationLogs, `{"filters": [{"field": "LEVEL", "operator": "` + m + `", "values": ["error"]}], "version": 1}`, `filter field "LEVEL" has an unknown operator`},
		{"environment value", TypeApplicationLogs, `{"filters": [{"field": "ENVIRONMENT", "operator": "IS", "values": ["` + m + `"]}], "version": 1}`, "values[0] must be an environment id"},
		{"resource value", TypeApplicationLogs, `{"filters": [{"field": "RESOURCE", "operator": "IS", "values": ["srv-c185th5c2rvvnhbfiltg", "` + m + `"]}], "version": 1}`, "values[1] must be a service, Postgres or Key Value id"},
		{"resource type value", TypeApplicationLogs, `{"filters": [{"field": "RESOURCE_TYPE", "operator": "IS", "values": ["` + m + `"]}], "version": 1}`, "values[0] must be one of server|cron_job|postgres|redis"},
		{"display choice", TypeMetrics, `{"filters": [], "display": {"requestGroupBy": "` + m + `"}, "version": 1}`, "display.requestGroupBy must be one of NONE|RESOURCE|STATUS_CODE"},
		{"not JSON", TypeApplicationLogs, `{"version": 1, "filters": [` + m + `]}`, "filterDocument is not a filter document"},
		{"unknown field that is no identifier", TypeApplicationLogs, `{"version": 1, "` + m + ` x": 1}`, "filterDocument is not a filter document: an unknown field"},
		{"mistyped value", TypeApplicationLogs, `{"version": "` + m + `"}`, `filterDocument is not a filter document: an invalid value for field "version"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.raw), tc.viewType)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Parse = %v, want a 400 containing %q", err, tc.want)
			}
			if strings.Contains(err.Error(), valueFreeMarker) {
				t.Errorf("Parse = %q repeats the value", err.Error())
			}
		})
	}
}

// A requested resource outside the scope is named by its index in the
// resource list, never by the id sent (w34-routine/438).
func TestScopeRefusalNamesTheIndexNotTheID(t *testing.T) {
	all := []Resource{{ID: "srv-web", Type: "web_service"}}
	_, err := FilterScope("tea-1", all, ScopeRequest{Project: "prj-1", Resources: []string{"srv-web", valueFreeMarker}}, ScopePolicy{})
	if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: resource[1] does not belong to the requested scope" {
		t.Fatalf("FilterScope = %v, want resource[1]'s 400", err)
	}
}
