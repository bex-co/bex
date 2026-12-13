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
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestProjectMetricsAuthorizesBeforeArgValidation pins the project-scope
// metrics authz invariant for projectMetrics: the project resolves (and
// authorizes) before the metric, groupBy, window, region or filter document
// is judged, the way the REST project-scope reads do (authz_order_test.go).
// An unauthorized caller naming a bad argument reads the authz refusal,
// never the argument's 400; an authorized caller's 400s are unchanged.
func TestProjectMetricsAuthorizesBeforeArgValidation(t *testing.T) {
	badDoc := map[string]any{"version": 1, "filters": []any{
		map[string]any{"field": "LEVEL", "operator": "IS", "values": []any{"error"}},
	}}
	start := fixedClock()
	badArgs := []struct {
		name string
		q    ProjectMetricQuery
	}{
		{"unknown metric", ProjectMetricQuery{Project: "prj-x", Metric: "bogus"}},
		{"unknown groupBy", ProjectMetricQuery{Project: "prj-x", Metric: MetricCPU, GroupBy: "bogus"}},
		{"inverted window", ProjectMetricQuery{Project: "prj-x", Metric: MetricCPU, Start: start, End: start.Add(-time.Hour)}},
		{"unknown region", ProjectMetricQuery{Project: "prj-x", Metric: MetricCPU, Region: "bogus-region"}},
		{"bad filter document", ProjectMetricQuery{Project: "prj-x", Metric: MetricCPU, FilterDocument: badDoc}},
	}

	denied, _ := projectFixture(t)
	denied.Authz = ownWorkspaceOnly("workspace:tea-nobody")
	for _, tc := range badArgs {
		_, err := denied.projectMetrics(context.Background(), tc.q)
		if err == nil {
			t.Errorf("denied projectMetrics(%s): want an error, got none", tc.name)
			continue
		}
		if errors.Is(err, core.ErrBadRequest) {
			t.Errorf("denied projectMetrics(%s) = %v, want the authz refusal, not the argument's", tc.name, err)
		}
	}

	open, _ := projectFixture(t)
	for _, tc := range badArgs {
		if _, err := open.projectMetrics(context.Background(), tc.q); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("authorized projectMetrics(%s) err = %v, want the argument's 400", tc.name, err)
		}
	}
}
