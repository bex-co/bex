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
	"fmt"
	"net/http"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/406: Render bounds the instances a /metrics read takes where its
// metrics backend refuses a query too long, 400 `invalid query syntax`, once
// every other refusal has held. Read live 2026-12-25 with the reference
// account's Render CLI login, read-only, on its running web service: of
// 31-byte ids of that service, cpu took 84, memory, memory-limit and
// disk-usage about 225, and cpu-limit, disk-capacity and filters/application
// about 460, alone and beside the resource, and active-connections, which
// reads no series of a service, 1,596, up to the 414 of its 64 KiB request
// line. A window that ends before it starts, an aggregationMethod cpu does
// not take, a region beside the resource, an id of no instance's shape, a
// resource that exists nowhere and a Postgres's instance each answered first.
// bex takes 16 KiB of ids on each of those reads, every list Render took, and
// refuses one byte more in Render's words; GraphQL and MCP get_metrics refuse
// it in their own.
func TestRenderMetricsInstanceBytesBound(t *testing.T) {
	const (
		ws          = "tea-cli"
		pg          = "dpg-c185th5c2rvvnhbfiltg"
		ts          = "2026-12-25T12:00:00Z"
		bound       = 16384
		tooLong     = "invalid query syntax"
		regionAlone = "filtering metrics by region requires a project or environment filter"
	)
	a := ids.New(ids.Service)
	web := conformApp("web-a", a)
	web.Namespace = ws
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Labels[core.LabelTenant] = ws
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: pg, Namespace: ws, Labels: map[string]string{core.LabelTenant: ws}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb"},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
	}
	pod := "web-a-6f7d9c-x2x7k"
	a1 := ids.ServiceInstanceIDs(a, []string{pod})[pod]
	h, _ := serverWith(t, &core.Base{
		Client: fakeClient(web, db), Namespace: "default",
		Workspace: fakeWorkspace{"client-1": ws}, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ResourceMetricsRange: func(_ context.Context, req metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return []metrics.MetricSeries{{Labels: map[string]string{"instance": pod}, Points: []metrics.MetricPoint{{Timestamp: ts, Value: 0.2}}}}, nil
		},
		InstanceFilterValues: func(_ context.Context, req metrics.InstanceFilterValuesRequest) ([]string, error) {
			if req.Kind != "" {
				return nil, nil
			}
			return []string{pod}, nil
		},
	})

	// instancesOfBytes is a1 and ids of no instance of a, total bytes in
	// all, the last one's slug lengthened to make it up.
	instancesOfBytes := func(total int) []string {
		list, n := []string{a1}, len(a1)
		for i := 0; ; i++ {
			id := fmt.Sprintf("%s-z%04d", a, i)
			if n+len(id) > total {
				break
			}
			list, n = append(list, id), n+len(id)
		}
		list[len(list)-1] += strings.Repeat("y", total-n)
		return list
	}
	query := func(list []string) string { return "instance=" + strings.Join(list, "&instance=") }
	atBound, overBound := instancesOfBytes(bound), instancesOfBytes(bound+1)
	if len(atBound) < 500 {
		t.Fatalf("%d ids at the bound, want at least the 460 Render took", len(atBound))
	}
	at, over := query(atBound), query(overBound)

	read := func(q string) (int, string, string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+q, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	expect := func(q string, status int, msg string) {
		t.Helper()
		if got, gotMsg, body := read(q); got != status || gotMsg != msg {
			if len(body) > 200 {
				body = body[:200] + "…"
			}
			t.Errorf("GET %s… = %d %s, want %d %q", q[:min(len(q), 120)], got, body, status, msg)
		}
	}
	// readsAs pins that q answers 200 with what want answers.
	readsAs := func(q, want string) {
		t.Helper()
		status, _, body := read(q)
		wantStatus, _, wantBody := read(want)
		if status != http.StatusOK || wantStatus != http.StatusOK || body != wantBody {
			t.Errorf("GET %s… = %d %.200s, want 200 as GET %s = %d %.200s", q[:min(len(q), 120)], status, body, want, wantStatus, wantBody)
		}
	}

	for _, path := range []string{
		"cpu", "memory", "cpu-limit", "memory-limit",
		"filters/application", "disk-usage", "disk-capacity", "active-connections",
	} {
		q := path + "?"
		// 16 KiB of ids answer as a1 alone, named alone or beside its
		// resource.
		readsAs(q+at, q+"resource="+a+"&instance="+a1)
		readsAs(q+"resource="+a+"&"+at, q+"resource="+a+"&instance="+a1)
		if path == "active-connections" {
			// It reads no series of a service, so it takes ids past the
			// bound, the 1,596 Render took and its request line's length
			// included.
			readsAs(q+over, q+"resource="+a)
			readsAs(q+query(instancesOfBytes(4*bound)), q+"resource="+a)
			continue
		}
		// One byte more is refused in Render's words, alone or beside the
		// resource, after every other refusal.
		expect(q+over, http.StatusBadRequest, tooLong)
		expect(q+"resource="+a+"&"+over, http.StatusBadRequest, tooLong)
		expect(q+over+"&endTime=2020-01-01T00:00:00Z", http.StatusBadRequest, "end time must be after start time")
		expect(q+"resource="+a+"&"+over+"&region=oregon", http.StatusBadRequest, regionAlone)
		expect(q+over+"&instance=abc", http.StatusBadRequest, "invalid instance id: abc")
		expect(q+over+"&instance=a-b-c", http.StatusNotFound, "not found: a-b")
		expect(q+"resource=srv-d000000000000000000a&"+over, http.StatusNotFound, "not found: srv-d000000000000000000a")
		expect(q+over+"&instance="+pg+"-abcde", http.StatusBadRequest, "invalid instance ID "+pg+"-abcde")
	}
	expect("cpu?"+over+"&aggregationMethod=XX", http.StatusBadRequest, "CPU does not support aggregation method XX")

	// GraphQL metrics and metricsFilters, whose ids go as a variable, and
	// MCP get_metrics take the same ids and refuse one byte more in their
	// own words.
	cases := []struct {
		list    []string
		refused bool
	}{{atBound, false}, {overBound, true}}
	for _, gql := range []string{
		`query($i: [String!]!) { metrics(query: {filters: [{field: "RESOURCE", values: ["%s"]}, {field: "INSTANCE", values: $i}], name: "CPU"}) { series { unit } } }`,
		`query($i: [String!]!) { metricsFilters(query: {filters: [{field: "RESOURCE", values: ["%s"]}, {field: "INSTANCE", values: $i}], outputFilters: ["INSTANCE"]}) { values { field values } } }`,
	} {
		for _, tc := range cases {
			body, _ := json.Marshal(map[string]any{"query": fmt.Sprintf(gql, a), "variables": map[string]any{"i": tc.list}})
			got := do(t, h, http.MethodPost, "/graphql", testToken, string(body)).Body.String()
			refused := strings.Contains(got, "bad request: at most 16384 bytes of INSTANCE values per request")
			if refused != tc.refused || (!tc.refused && strings.Contains(got, `"errors"`)) {
				t.Errorf("GraphQL %.60s with %d ids = %.300s, want refused %v", gql, len(tc.list), got, tc.refused)
			}
		}
	}
	for _, tc := range cases {
		list, _ := json.Marshal(tc.list)
		args := fmt.Sprintf(`{"resourceId":%q,"metricTypes":["cpu_usage"],"instance":%s}`, a, list)
		body := mcpTool(t, h, testToken, "get_metrics", args).Body.String()
		refused := strings.Contains(body, `"isError":true`) && strings.Contains(body, "bad request: at most 16384 bytes of instance values per request")
		if refused != tc.refused || (!tc.refused && strings.Contains(body, `"isError":true`)) {
			t.Errorf("MCP get_metrics with %d ids = %.300s, want refused %v", len(tc.list), body, tc.refused)
		}
	}
}
