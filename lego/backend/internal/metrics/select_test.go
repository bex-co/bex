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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

func TestAggregateReplicasAtTimestampsMinMaxAvg(t *testing.T) {
	app := "srv-a"
	a := ids.ServiceInstanceID(app, "pod-a")
	b := ids.ServiceInstanceID(app, "pod-b")
	ts := "2026-09-08T12:00:00Z"
	series := []MetricSeries{
		{Labels: map[string]string{"resource": app, "instance": a}, Unit: "cores", Points: []MetricPoint{{Timestamp: ts, Value: 10}}},
		{Labels: map[string]string{"resource": app, "instance": b}, Unit: "cores", Points: []MetricPoint{{Timestamp: ts, Value: 30}}},
	}
	for method, want := range map[string]float64{
		replicaAggregateMin: 10,
		replicaAggregateMax: 30,
		replicaAggregateAvg: 20,
	} {
		out := aggregateReplicasAtTimestamps(app, method, series)
		if len(out) != 1 || len(out[0].Points) != 1 {
			t.Fatalf("%s: %+v", method, out)
		}
		if out[0].Points[0].Value != want {
			t.Fatalf("%s = %v, want %v", method, out[0].Points[0].Value, want)
		}
		if out[0].Labels["aggregate"] != method {
			t.Fatalf("%s label = %q", method, out[0].Labels["aggregate"])
		}
	}
}

func TestAggregateReplicasDoesNotFillGaps(t *testing.T) {
	app := "srv-a"
	a := ids.ServiceInstanceID(app, "pod-a")
	b := ids.ServiceInstanceID(app, "pod-b")
	series := []MetricSeries{
		{Labels: map[string]string{"instance": a}, Unit: "cores", Points: []MetricPoint{
			{Timestamp: "t1", Value: 10},
			{Timestamp: "t2", Value: 12},
		}},
		{Labels: map[string]string{"instance": b}, Unit: "cores", Points: []MetricPoint{
			{Timestamp: "t1", Value: 30},
			// t2 absent — must not become 0 or borrow from t1
		}},
	}
	out := aggregateReplicasAtTimestamps(app, replicaAggregateAvg, series)
	if len(out) != 1 || len(out[0].Points) != 2 {
		t.Fatalf("points = %+v", out)
	}
	byTS := map[string]float64{}
	for _, p := range out[0].Points {
		byTS[p.Timestamp] = p.Value
	}
	if byTS["t1"] != 20 {
		t.Fatalf("t1 avg = %v, want 20", byTS["t1"])
	}
	if byTS["t2"] != 12 {
		t.Fatalf("t2 avg = %v, want 12 (only pod-a present)", byTS["t2"])
	}
}

func TestFilterSeriesByInstancesSelectsOne(t *testing.T) {
	app := "srv-a"
	a := ids.ServiceInstanceID(app, "pod-a")
	b := ids.ServiceInstanceID(app, "pod-b")
	series := []MetricSeries{
		{Labels: map[string]string{"instance": a}, Points: []MetricPoint{{Value: 10}}},
		{Labels: map[string]string{"instance": b}, Points: []MetricPoint{{Value: 30}}},
	}
	got := filterSeriesByInstances(app, []string{b}, series, nil)
	if len(got) != 1 || got[0].Labels["instance"] != b || got[0].Points[0].Value != 30 {
		t.Fatalf("got %+v", got)
	}
}

func TestFilterSeriesUnknownDoesNotBroaden(t *testing.T) {
	app := "srv-a"
	a := ids.ServiceInstanceID(app, "pod-a")
	series := []MetricSeries{{Labels: map[string]string{"instance": a}, Points: []MetricPoint{{Value: 10}}}}
	got := filterSeriesByInstances(app, []string{"srv-a-zzzzzzzzzzzzzzzzzzzz"}, series, nil)
	if len(got) != 0 {
		t.Fatalf("unknown selector broadened to %+v", got)
	}
}

func TestValidateInstanceSelection(t *testing.T) {
	if err := validateInstanceSelection(nil); err != nil {
		t.Fatal(err)
	}
	if err := validateInstanceSelection([]string{""}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("blank = %v", err)
	}
	// How many a read takes is judged by their bytes where it reads them,
	// never by their count here (w6/406).
	many := slices.Repeat([]string{"x"}, maxInstanceBytes+1)
	if err := validateInstanceSelection(many); err != nil {
		t.Fatalf("many = %v", err)
	}
}

func TestCheckInstanceBytes(t *testing.T) {
	half := strings.Repeat("x", maxInstanceBytes/2)
	if err := checkInstanceBytes([]string{half, half}); err != nil {
		t.Fatalf("%d bytes = %v", maxInstanceBytes, err)
	}
	if err := checkInstanceBytes([]string{half, half, "x"}); !errors.Is(err, errInstancesTooLong) || !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("%d bytes = %v", maxInstanceBytes+1, err)
	}
}

// w6/459: a read counts each resource it names once, so nothing caps the
// values it sends but its request line, 64 KiB. Judging an instance id costs
// the same however many resources stand beside it.
func TestInstanceIDCostsTheSameBesideAnyNumberOfResources(t *testing.T) {
	const web = "srv-c185th5c2rvvnhbfiltg"
	resources := append(slices.Repeat([]string{web}, 1000), "my-app", "", "dpg-c185th5c2rvvnhbfiltg")
	for id, want := range map[string]string{
		web + "-abcde":                       web,
		"my-app-abcde":                       "my-app",
		"srv-other-abcde":                    "srv-other",
		"dpg-c185th5c2rvvnhbfiltg-abcde":     "dpg-c185th5c2rvvnhbfiltg",
		"dpg-c185th5c2rvvnhbfiltg-ro-k-abcd": "",
		"my-other-app-abcde":                 "",
		"-abcde":                             "",
		"abcde":                              "",
	} {
		if got, ok := instanceIDResource(id, resources); got != want || ok != (want != "") {
			t.Errorf("instanceIDResource(%q) = %q, %v, want %q", id, got, ok, want)
		}
	}
	allocs := func(resources []string) float64 {
		return testing.AllocsPerRun(100, func() { _ = checkInstanceIDs([]string{"a-b-c"}, resources) })
	}
	if one, many := allocs([]string{web}), allocs(resources); many > one {
		t.Errorf("an instance id beside %d resources takes %v allocations, want the %v beside one", len(resources), many, one)
	}
}

func TestParseReplicaAggregate(t *testing.T) {
	for _, method := range []string{"", replicaAggregateMin, replicaAggregateMax, replicaAggregateAvg} {
		if r, err := parseReplicaAggregate(method); err != nil || r != method {
			t.Fatalf("%q = %q %v", method, r, err)
		}
	}
	if _, err := parseReplicaAggregate("MEDIAN"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("unknown = %v", err)
	}
}

// A request or latency read has no instance to aggregate, so every
// aggregateAllMethod answers its series as they are, one value per step, on
// REST, GraphQL and MCP alike. MAX had answered only the latest point
// (w22/154).
func TestReplicaAggregateKeepsEveryStepOfARequestRead(t *testing.T) {
	end := fixedClock()
	at := func(minutes int) string { return end.Add(-time.Duration(minutes) * time.Minute).Format(time.RFC3339) }
	want := []float64{7, 3, 5}
	svc := func() *Service {
		s := newService(nil, nil, sampleApp("web"), podFor("web", webInst))
		s.RequestMetrics = func(context.Context, RequestMetricsRequest) ([]MetricSeries, error) {
			return []MetricSeries{{Labels: map[string]string{}, Unit: unitCount, Points: []MetricPoint{
				{Timestamp: at(30), Value: want[0]}, {Timestamp: at(20), Value: want[1]}, {Timestamp: at(10), Value: want[2]},
			}}}, nil
		}
		return s
	}
	schema, err := gqlSchema(svc())
	if err != nil {
		t.Fatal(err)
	}
	cs := mcpSession(t, svc())
	reads := []struct{ rest, gql, mcp string }{
		{"http-requests?resource=web", "HTTP_REQUESTS", MetricHTTPRequests},
		{"http-latency?resource=web&quantile=0.9", "HTTP_LATENCY", MetricHTTPLatency},
	}
	for _, method := range []string{replicaAggregateMax, replicaAggregateMin, replicaAggregateAvg} {
		for _, read := range reads {
			got := map[string][]float64{}
			rec := serveREST(svc(), "/v1/metrics/"+read.rest+"&aggregateAllMethod="+method)
			if rec.Code != 200 {
				t.Fatalf("REST %s %s = %d %s", read.rest, method, rec.Code, rec.Body)
			}
			got["REST"] = restValueList(t, rec.Body.Bytes())
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString: `{ metrics(query: {filters: [{field:"RESOURCE",values:["web"]}], name:"` + read.gql + `", aggregateAllMethod:"` + method + `"}) { series { values { value } } } }`})
			if len(res.Errors) > 0 {
				t.Fatalf("GraphQL %s %s: %v", read.gql, method, res.Errors)
			}
			got["GraphQL"] = gqlValueList(t, res.Data)
			mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
				"resourceId": "web", "metricTypes": []string{read.mcp}, "aggregateAllMethod": method,
			}})
			if err != nil {
				t.Fatalf("MCP %s %s: %v", read.mcp, method, err)
			}
			for _, ser := range decodeGetMetrics(t, mcpRes).series() {
				for _, v := range ser.Values {
					got["MCP"] = append(got["MCP"], v.Value)
				}
			}
			for surface, values := range got {
				if !slices.Equal(values, want) {
					t.Errorf("%s %s with aggregateAllMethod %s = %v, want every step %v", surface, read.gql, method, values, want)
				}
			}
		}
	}
}

func TestApplyInstanceSelectionEndToEnd(t *testing.T) {
	app := "srv-a"
	a := ids.ServiceInstanceID(app, "pod-a")
	b := ids.ServiceInstanceID(app, "pod-b")
	ts := "2026-09-08T12:00:00Z"
	series := []MetricSeries{
		{Labels: map[string]string{"resource": app, "instance": a}, Unit: "cores", Points: []MetricPoint{{Timestamp: ts, Value: 10}}},
		{Labels: map[string]string{"resource": app, "instance": b}, Unit: "cores", Points: []MetricPoint{{Timestamp: ts, Value: 30}}},
	}
	out, err := applyInstanceSelection(MetricQuery{
		App: app, Instances: []string{b}, ReplicaAggregate: replicaAggregateMax,
	}, series, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Points[0].Value != 30 {
		t.Fatalf("select b + MAX = %+v", out)
	}
	out, err = applyInstanceSelection(MetricQuery{
		App: app, Instances: []string{a, b}, ReplicaAggregate: replicaAggregateAvg,
	}, series, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Points[0].Value != 20 {
		t.Fatalf("select both + AVG = %+v", out)
	}
}

func TestInstanceFilterSupportedCoversLimits(t *testing.T) {
	for _, m := range []string{MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit} {
		if !instanceFilterSupported(m) {
			t.Fatalf("%q should support INSTANCE", m)
		}
	}
	for _, m := range []string{MetricInstanceCount, MetricHTTPRequests, MetricHTTPLatency, MetricBandwidth, MetricCPUTarget, MetricMemoryTarget} {
		if instanceFilterSupported(m) {
			t.Fatalf("%q should reject INSTANCE", m)
		}
	}
}

func TestApplyInstanceSelectionEmptySupportedSucceeds(t *testing.T) {
	app := "srv-a"
	sel := ids.ServiceInstanceID(app, "pod-a")
	for _, m := range []string{MetricCPU, MetricMemory, MetricCPULimit, MetricMemoryLimit} {
		out, err := applyInstanceSelection(MetricQuery{App: app, Metric: m, Instances: []string{sel}}, nil, nil)
		if err != nil {
			t.Fatalf("%s empty = %v", m, err)
		}
		if len(out) != 0 {
			t.Fatalf("%s empty = %+v, want empty success", m, out)
		}
	}
}

func TestApplyInstanceSelectionUnsupportedRejectsWhenEmpty(t *testing.T) {
	app := "srv-a"
	sel := ids.ServiceInstanceID(app, "pod-a")
	for _, m := range []string{MetricHTTPRequests, MetricHTTPLatency, MetricBandwidth, MetricInstanceCount, MetricCPUTarget} {
		if _, err := applyInstanceSelection(MetricQuery{App: app, Metric: m, Instances: []string{sel}}, nil, nil); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s empty = %v, want ErrBadRequest", m, err)
		}
	}
}

func TestMetricsEmptyInstanceFilteredQuerySucceeds(t *testing.T) {
	svc := rangeService(staticRangeSource(nil, nil), nil, sampleApp("web"), podWithLimits(webInst))
	sel := ids.ServiceInstanceID("web", webInst)
	series, err := svc.Metrics(context.Background(), MetricQuery{App: "web", Metric: MetricCPU, Instances: []string{sel}})
	if err != nil {
		t.Fatalf("empty filtered cpu = %v", err)
	}
	if len(series) != 0 {
		t.Fatalf("empty filtered cpu = %+v, want no series", series)
	}
}

func TestInstanceFilterEmptyCrossSurfaceParity(t *testing.T) {
	emptySvc := func() *Service {
		svc := rangeService(staticRangeSource(nil, nil), nil, sampleApp("web"), podWithLimits(webInst))
		svc.RequestMetrics = func(_ context.Context, _ RequestMetricsRequest) ([]MetricSeries, error) {
			return nil, nil
		}
		return svc
	}
	sel := ids.ServiceInstanceID("web", webInst)

	if rec := serveREST(emptySvc(), "/v1/metrics/cpu?resource=web&instance="+sel); rec.Code != 200 {
		t.Fatalf("REST empty filtered cpu = %d %s, want 200", rec.Code, rec.Body.String())
	}
	schema, err := gqlSchema(emptySvc())
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field:"RESOURCE",values:["web"]},{field:"INSTANCE",values:["` + sel + `"]}], name:"CPU"}) { series { unit } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL empty filtered cpu = %v", res.Errors)
	}
	cs := mcpSession(t, emptySvc())
	mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"web"}, "metricTypes": []string{MetricCPU}, "instance": []string{sel},
	}})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP empty filtered cpu: err=%v isError=%v", err, mcpRes != nil && mcpRes.IsError)
	}

	if rec := serveREST(emptySvc(), "/v1/metrics/http-requests?resource=web&instance="+sel); rec.Code != 400 {
		t.Fatalf("REST instance on http_requests = %d, want 400", rec.Code)
	}
	res = graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ metrics(query: {filters: [{field:"RESOURCE",values:["web"]},{field:"INSTANCE",values:["` + sel + `"]}], name:"HTTP_REQUESTS"}) { series { unit } } }`})
	if len(res.Errors) == 0 {
		t.Fatal("GraphQL instance on http_requests should error")
	}
	mcpRes, err = cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_metrics", Arguments: map[string]any{
		"resource": []string{"web"}, "metricTypes": []string{MetricHTTPRequests}, "instance": []string{sel},
	}})
	if err == nil && !mcpRes.IsError {
		t.Fatal("MCP instance on http_requests should error")
	}
}

func TestApplyInstanceSelectionForeignDoesNotBroaden(t *testing.T) {
	app := "srv-a"
	a := ids.ServiceInstanceID(app, "pod-a")
	series := []MetricSeries{{Labels: map[string]string{"instance": a}, Points: []MetricPoint{{Value: 10}}}}
	foreign := ids.ServiceInstanceID("srv-other", "pod-x")
	out, err := applyInstanceSelection(MetricQuery{App: app, Metric: MetricCPU, Instances: []string{foreign}}, series, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 0 {
		t.Fatalf("foreign selector broadened to %+v", out)
	}
}
