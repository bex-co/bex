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

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/358: what Render's live /metrics reads answered of `instance` and
// `aggregateBy` beyond w6/351 (read 2026-12-24 with the
// reference account's Render CLI login, on its running web service, its
// running Postgres and the project holding both): bandwidth,
// bandwidth-sources, replication-lag and the seven Postgres gauges refuse any
// instance as `invalid filter for query name`; disk-usage, disk-capacity and
// active-connections take it as cpu does; filters/http refuses it as
// undeclared; and two aggregateBy values, repeated or comma-separated, are one
// breakdown by status code and host.
func TestRenderMetricsInstanceAndTwoBreakdownsAnswerRendersLiveRead(t *testing.T) {
	const (
		ws      = "tea-cli"
		pg      = "dpg-c185th5c2rvvnhbfiltg"
		prj     = "prj-c185th5c2rvvnhbfiltg"
		env     = "evm-c185th5c2rvvnhbfiltg"
		noPrj   = "prj-c185th5c2rvvnhbfilth"
		missing = "srv-c185th5c2rvvnhbfiltj"
		past    = "&endTime=2020-01-01T00:00:00Z" // an hour back from now ends before it starts
		ts      = "2026-12-23T21:30:00Z"
	)
	webID := ids.New(ids.Service)
	web := conformApp("web", webID)
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Labels[core.LabelTenant] = ws
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pg, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	}
	var groups []string
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(web, db), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		DiskUsage: func(_ context.Context, req metrics.DiskUsageRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Resource + "-1"}, Unit: "bytes", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 1024}}}}, nil
		},
		DBConnections: func(_ context.Context, req metrics.DBConnectionsRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": req.Cluster + "-1"}, Unit: "count", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 7}}}}, nil
		},
		RequestLogMetrics: func(_ context.Context, req metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			groups = append(groups, req.GroupBy)
			labels := map[string]string{}
			if strings.Contains(req.GroupBy, "host") {
				labels["host"] = "web.onbex.co"
			}
			if strings.Contains(req.GroupBy, "status") {
				labels["code"] = "200"
			}
			return []metrics.MetricSeries{{Labels: labels, Unit: "seconds", Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.04}}}}, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{
		workspace: ws,
		byProject: map[string][]savedsearch.Resource{prj: {
			{ID: pg, Type: savedsearch.KindPostgres, EnvironmentID: env, Region: "oregon"},
			{ID: webID, Type: appv1alpha1.TypeWebService, EnvironmentID: env, Region: "oregon"},
		}},
		envProj: map[string]string{env: prj},
	}
	read := func(query string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	expect := func(query string, status int, msg string) {
		t.Helper()
		got, gotMsg, body := read(query)
		if got != status || (msg != "-" && gotMsg != msg) {
			t.Errorf("GET %s = %d %s, want %d %q", query, got, body, status, msg)
		}
	}
	const regionAlone = "filtering metrics by region requires a project or environment filter"

	// Any instance, well-formed or empty, of a service or a Postgres, is
	// `invalid filter for query name` on the reads whose series have none:
	// after a region alone and the project's 404, before a read that names
	// nothing, a resource's 404 and the window.
	const notAFilter = "invalid filter for query name"
	for _, path := range []string{
		"bandwidth", "bandwidth-sources", "replication-lag",
		"postgres-load", "postgres-database-size", "postgres-replication-slot-active",
		"postgres-replication-slot-lag", "postgres-replication-slot-retained-wal",
		"postgres-transaction-id-exhaustion", "postgres-transaction-id-exhaustion-limit",
	} {
		for _, args := range []string{
			"resource=" + pg + "&instance=bogus",
			"resource=" + webID + "&instance=bogus",
			"resource=" + webID + "&instance=" + webID + "-abcde",
			"resource=" + pg + "&instance=",
			"instance=bogus",
			"resource=" + missing + "&instance=bogus",
			"project=" + prj + "&instance=bogus",
			"resource=" + pg + "&instance=bogus" + past,
		} {
			expect(path+"?"+args, http.StatusBadRequest, notAFilter)
		}
		expect(path+"?region=oregon&instance=bogus", http.StatusBadRequest, regionAlone)
		expect(path+"?project="+noPrj+"&instance=bogus", http.StatusNotFound, "-")
	}

	// disk-usage, disk-capacity and active-connections take it as cpu does:
	// an id of no instance's shape is refused before a read that names
	// nothing, a resource's 404 and the window; an instance of another
	// resource keeps nothing; one whose resource exists nowhere is its 404
	// once the window holds, on a project read too.
	for _, path := range []string{"disk-usage", "disk-capacity", "active-connections", "cpu"} {
		for _, args := range []string{
			"resource=" + pg + "&instance=bogus",
			"resource=" + webID + "&instance=bogus",
			"instance=bogus",
			"resource=" + missing + "&instance=bogus",
			"project=" + prj + "&instance=bogus",
			"resource=" + pg + "&instance=bogus" + past,
			"resource=" + webID + "&instance=a-b-c&instance=bogus",
		} {
			expect(path+"?"+args, http.StatusBadRequest, "invalid instance id: bogus")
		}
		expect(path+"?resource="+pg+"&instance=", http.StatusBadRequest, "invalid instance id: ")
		if path != "cpu" { // a Postgres's cpu reads a source this server has not
			expect(path+"?resource="+pg+"&instance="+webID+"-abcde", http.StatusOK, "-")
		}
		expect(path+"?resource="+pg+"&instance=a-b-c", http.StatusNotFound, "not found: a-b")
		expect(path+"?project="+prj+"&instance=a-b-c", http.StatusNotFound, "not found: a-b")
		expect(path+"?resource="+pg+"&instance=a-b-c"+past, http.StatusBadRequest, "end time must be after start time")
		expect(path+"?resource="+missing+"&instance=a-b-c", http.StatusNotFound, "not found: "+missing)
		expect(path+"?region=oregon&instance=bogus", http.StatusBadRequest, regionAlone)
		expect(path+"?resource="+pg+"&region=oregon&instance=bogus", http.StatusBadRequest, regionAlone)
		expect(path+"?project="+noPrj+"&instance=bogus", http.StatusNotFound, "-")
		for _, args := range []string{"resolutionSeconds=10", "foo=1", "startTime=bogus"} {
			if status, msg, body := read(path + "?resource=" + pg + "&instance=bogus&" + args); status != http.StatusBadRequest || strings.HasPrefix(msg, "invalid instance id") {
				t.Errorf("GET %s?resource=%s&instance=bogus&%s = %d %s, want its own 400 first", path, pg, args, status, body)
			}
		}
	}
	// A Postgres's series have no instance of Render's: an instance of
	// another resource keeps none, and one of the Postgres's own is refused
	// (TestRenderMetricsRefuseAPostgresInstanceAsRendersLiveRead, w6/371).
	for _, path := range []string{"disk-usage", "disk-capacity", "active-connections"} {
		for instance, want := range map[string]int{"": 1, webID + "-abcde": 0} {
			query := path + "?resource=" + pg
			if instance != "" {
				query += "&instance=" + instance
			}
			status, _, body := read(query)
			var series []json.RawMessage
			_ = json.Unmarshal([]byte(body), &series)
			if status != http.StatusOK || len(series) != want {
				t.Errorf("GET %s = %d %s, want 200 with %d series", query, status, body, want)
			}
		}
	}

	// filters/http refuses instance as a parameter it does not take; Render
	// names one undeclared parameter at random, resource as often as
	// instance beside it.
	expect("filters/http?service="+webID+"&instance=bogus", http.StatusBadRequest, "invalid filter parameter: instance is not a valid field")
	if _, msg, body := read("filters/http?resource=" + webID + "&instance=bogus"); msg != "invalid filter parameter: instance is not a valid field" && msg != "invalid filter parameter: resource is not a valid field" {
		t.Errorf("GET filters/http with resource and instance = %s, want one of them refused as undeclared", body)
	}

	// Two aggregateBy values, repeated or comma-separated, are one breakdown
	// by status code and host, each series labelled with both.
	for _, path := range []string{"http-requests?", "http-latency?quantile=0.95&"} {
		for args, want := range map[string]string{
			"aggregateBy=host&aggregateBy=statusCode":      "status,host",
			"aggregateBy=statusCode&aggregateBy=host":      "status,host",
			"aggregateBy=host,statusCode":                  "status,host",
			"aggregateBy=host%2CstatusCode":                "status,host",
			"aggregateBy=host,statusCode&aggregateBy=host": "status,host",
			"aggregateBy=host&aggregateBy=host":            "host",
			"aggregateBy=statusCode,statusCode":            "status",
		} {
			groups = nil
			query := path + "resource=" + webID + "&" + args
			status, _, body := read(query)
			both := strings.Contains(want, ",")
			labelled := strings.Contains(body, `"field":"host"`) == strings.Contains(want, "host") &&
				strings.Contains(body, `"field":"statusCode"`) == strings.Contains(want, "status")
			if status != http.StatusOK || len(groups) != 1 || groups[0] != want || !labelled {
				t.Errorf("GET %s = %d %s, read %v; want 200 broken down by %s (both: %v)", query, status, body, groups, want, both)
			}
		}
		for args, want := range map[string]string{
			"aggregateBy=host,bogus":            "field aggregateBy has invalid value: bogus",
			"aggregateBy=host,":                 "field aggregateBy has invalid value: ",
			"aggregateBy=,host":                 "field aggregateBy has invalid value: ",
			"aggregateBy=host&aggregateBy=":     "field aggregateBy has invalid value: ",
			"aggregateBy=host&aggregateBy=bogu": "field aggregateBy has invalid value: bogu",
			"aggregateBy=host,HOST":             "field aggregateBy has invalid value",
		} {
			expect(path+"resource="+webID+"&"+args, http.StatusBadRequest, want)
		}
	}
	// Both judge aggregateBy after a window that does not parse and before
	// resolutionSeconds under 30, http-latency after its quantile too (read
	// live 2026-12-24, w6/358, w6/388).
	const badAggregate = "field aggregateBy has invalid value: bogus"
	expect("http-requests?resource="+webID+"&aggregateBy=bogus&resolutionSeconds=10", http.StatusBadRequest, badAggregate)
	expect("http-requests?resource="+webID+"&aggregateBy=host,bogus&resolutionSeconds=10", http.StatusBadRequest, badAggregate)
	expect("http-requests?resource="+webID+"&aggregateBy=bogus&instance=x", http.StatusBadRequest, badAggregate)
	expect("http-latency?resource="+webID+"&aggregateBy=bogus&quantile=0.95&resolutionSeconds=10", http.StatusBadRequest, badAggregate)
	for _, path := range []string{"http-requests?", "http-latency?quantile=0.95&"} {
		for _, args := range []string{"resolutionSeconds=abc", "resolutionSeconds=60.0", "resolutionSeconds=60&resolutionSeconds=60", "startTime=bogus", "endTime=bogus", "foo=1"} {
			if status, msg, body := read(path + "resource=" + webID + "&aggregateBy=bogus&" + args); status != http.StatusBadRequest || msg == badAggregate {
				t.Errorf("GET %s with aggregateBy=bogus&%s = %d %s, want its own 400 first", path, args, status, body)
			}
		}
	}
	for _, args := range []string{"quantile=bad", "quantile=2"} {
		if status, msg, body := read("http-latency?resource=" + webID + "&aggregateBy=bogus&" + args); status != http.StatusBadRequest || msg == badAggregate {
			t.Errorf("GET http-latency with aggregateBy=bogus&%s = %d %s, want its own 400 first", args, status, body)
		}
	}
}
