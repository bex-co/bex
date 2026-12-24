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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The latency plan gate is judged after the pure request validation every
// read surface owes — authorization, then the arguments, then the gate —
// so an invalid http_latency read on Hobby answers its own 400, never
// masked by the Pro refusal a valid read meets. The request-filters gate
// keeps its place behind latency's (w37/m897: Remote MCP answers a Hobby
// latency empty, host or not), so both gates move together.
func TestInvalidLatencyReadMeetsNoPlanGate(t *testing.T) {
	countingPlans := func(calls *int) core.WorkspacePlanFunc {
		return func(_ context.Context, _ string) (string, error) {
			*calls++
			return "hobby", nil
		}
	}
	planRefusal := func(err error) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.PlanFeatureRequiredCode &&
			coded.Params["feature"] == "latencyMetrics"
	}

	t.Run("service read", func(t *testing.T) {
		app := sampleApp("web")
		app.Labels = map[string]string{core.LabelTenant: "tea-a"}
		calls := 0
		svc := newService(nil, func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
			return nil, nil
		}, app, podFor("web", webInst))
		svc.Plans = countingPlans(&calls)
		_, err := svc.Metrics(context.Background(), MetricQuery{
			App: "web", Metric: MetricHTTPLatency, Percentage: true,
		})
		if !errors.Is(err, errPercentageNotApplicable) {
			t.Fatalf("invalid latency read = %v, want the percentage 400, never the plan refusal", err)
		}
		if calls != 0 {
			t.Fatalf("invalid read consulted the plan source %d times, want 0", calls)
		}
		// A valid read still meets the gate exactly once.
		_, err = svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricHTTPLatency})
		if !planRefusal(err) {
			t.Fatalf("valid Hobby latency read = %v, want the latencyMetrics refusal", err)
		}
		if calls != 1 {
			t.Fatalf("valid read consulted the plan source %d times, want 1", calls)
		}
	})

	t.Run("empty scope", func(t *testing.T) {
		reads := 0
		calls := 0
		svc := planScopeService("hobby", true, &reads)
		svc.Plans = countingPlans(&calls)
		err := svc.checkEmptyMetricRead(context.Background(), "tea-a", MetricQuery{
			Metric: MetricHTTPLatency, Percentage: true,
		})
		if !errors.Is(err, errPercentageNotApplicable) {
			t.Fatalf("invalid empty-scope read = %v, want the percentage 400, never the plan refusal", err)
		}
		if calls != 0 {
			t.Fatalf("invalid read consulted the plan source %d times, want 0", calls)
		}
		err = svc.checkEmptyMetricRead(context.Background(), "tea-a", MetricQuery{Metric: MetricHTTPLatency})
		if !planRefusal(err) {
			t.Fatalf("valid Hobby empty-scope read = %v, want the latencyMetrics refusal", err)
		}
		if calls != 1 {
			t.Fatalf("valid read consulted the plan source %d times, want 1", calls)
		}
	})

	t.Run("project view", func(t *testing.T) {
		svc, _ := projectFixture(t)
		calls := 0
		svc.Plans = countingPlans(&calls)
		var quantiles []float64
		for i := 0; i <= maxLatencyQuantiles; i++ {
			quantiles = append(quantiles, float64(i)/100)
		}
		_, err := svc.projectMetrics(context.Background(), ProjectMetricQuery{
			Project: "prj-x", Metric: MetricHTTPLatency, Quantiles: quantiles,
		}, nil)
		if !errors.Is(err, core.ErrBadRequest) || planRefusal(err) ||
			!strings.Contains(err.Error(), "latency percentiles") {
			t.Fatalf("invalid project latency read = %v, want the percentile-count 400, never the plan refusal", err)
		}
		if calls != 0 {
			t.Fatalf("invalid read consulted the plan source %d times, want 0", calls)
		}
	})
}
