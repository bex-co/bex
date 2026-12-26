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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/384: Render's REST /metrics reads and its three log reads take a blank,
// padded or repeated `region` each in their own way (read live 2026-12-24
// with the reference account's Render CLI login, on the project holding its
// running web service, that project's environment and its Postgres):
//
//   - every /metrics path refuses a blank region with `the region filter
//     must name a region` and more than one, the same one twice and two
//     blank ones included, with `querying metrics for multiple regions is not
//     supported`. They answer after a parameter that does not parse and
//     before the 404 of a project, an environment or a resource beside them,
//     the window, an instance and a missing quantile. Every path but
//     filters/path answers a region alone, or beside resources alone, as a
//     region alone first; filters/path answers them before it judges the
//     scope at all;
//   - the log reads read the last region sent and no region when it is
//     blank: `region=mars&region=oregon` reads oregon, `region=oregon&
//     region=mars` is `unknown region "mars"`, and `region=oregon&region=`
//     reads the whole scope, beside resources alone too;
//   - both answer a padded region as a region they do not know, `unknown
//     region " oregon"`, and a lone space `unknown region " "`.
//
// bex repeats a region only when it is made of an id's characters (ADR006,
// w6/370), so a padded one is `unknown region`.
func TestRenderMetricsAndLogReadsReadABlankPaddedOrRepeatedRegionAsRendersDo(t *testing.T) {
	const (
		ws       = "tea-cli"
		noPrj    = "prj-c185th5c2rvvnhbfiltj"
		blank    = "the region filter must name a region"
		multiple = "querying metrics for multiple regions is not supported"
		alone    = "filtering metrics by region requires a project or environment filter"
		unknown  = "unknown region"
	)
	now := currentHour()
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	window := "&startTime=" + start + "&endTime=" + end
	inverted := "&startTime=" + end + "&endTime=" + start
	prjA, prjB := ids.New(ids.Project), ids.New(ids.Project)
	envA, envB := ids.New(ids.Environment), ids.New(ids.Environment)
	webA, webF, webB := ids.New(ids.Service), ids.New(ids.Service), ids.New(ids.Service)
	app := func(name, id, region string) *appv1alpha1.App {
		a := conformApp(name, id)
		a.Namespace = ws
		a.Labels[core.LabelTenant] = ws
		a.Spec.Type = appv1alpha1.TypeWebService
		a.Spec.Tier = "starter"
		a.Annotations = map[string]string{appv1alpha1.AnnotationRegion: region}
		return a
	}
	h, _ := serverWith(t, &core.Base{
		Client:    fakeClient(app("web-a", webA, "oregon"), app("web-f", webF, "frankfurt"), app("web-b", webB, "oregon")),
		Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
		Clock: func() time.Time { return now }, Plans: proPlan(),
	}, Deps{
		APIKeys: newFakeKeyStore(),
		ProjectsStore: w6369Projects{
			projects: []store.Project{{ID: prjA, TenantID: ws, Name: "shop"}, {ID: prjB, TenantID: ws, Name: "blog"}},
			envs: []store.Environment{
				{ID: ids.EnvironmentStorageID(envA), ProjectID: prjA, TenantID: ws},
				{ID: ids.EnvironmentStorageID(envB), ProjectID: prjB, TenantID: ws},
			},
			services: map[string][]store.ProjectService{
				prjA: {
					{ID: webA, Name: "web-a", Type: appv1alpha1.TypeWebService, EnvironmentID: envA},
					{ID: webF, Name: "web-f", Type: appv1alpha1.TypeWebService, EnvironmentID: envA},
				},
				prjB: {{ID: webB, Name: "web-b", Type: appv1alpha1.TypeWebService, EnvironmentID: envB}},
			},
		},
		LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
			return []logs.LogEntry{{
				Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
				Message:   "hello from " + q.App,
				Labels:    map[string]string{"service": q.App, "type": "app", "level": "info", "instance": q.App + "-1"},
			}}, nil
		},
		LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
			return []string{q.App + "-1"}, nil
		},
		PodLogsFollow: func(context.Context, string, string, string, time.Time) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("")), nil
		},
		Region:       "fsn1",
		DashboardURL: "https://dashboard.bex.co",
	})
	// serve answers a GET of path; a tail that streams ends after a second.
	serve := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+testToken)
		if strings.HasPrefix(path, "/v1/logs/subscribe") {
			req.Header.Set("Accept", "text/event-stream")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	read := func(path string) (int, string, string) {
		t.Helper()
		rec := serve(path)
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	refuses := func(path, query string, status int, want string) {
		t.Helper()
		if got, msg, body := read(path + query); got != status || msg != want {
			t.Errorf("GET %s%s = %d %s, want %d %q", path, query, got, body, status, want)
		}
	}

	// The region's own refusal, beside a project, an environment or both.
	shapes := map[string]string{
		"region=":                       blank,
		"region=&region=":               multiple,
		"region=oregon&region=mars":     multiple,
		"region=mars&region=oregon":     multiple,
		"region=oregon&region=oregon":   multiple,
		"region=oregon&region=":         multiple,
		"region=&region=oregon":         multiple,
		"region=mars&region=b&region=c": multiple,
		"region=%20oregon":              unknown,
		"region=oregon%20":              unknown,
		"region=%20":                    unknown,
	}
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	walked := 0
	for path := range contract.document.Paths.Map() {
		item := contract.document.Paths.Find(path)
		if !strings.HasPrefix(path, "/metrics/") {
			continue
		}
		if _, omitted := renderOperationOmissions[item.Get.OperationID]; omitted {
			continue
		}
		walked++
		metric := "/v1" + path + "?"
		filtersPath := path == "/metrics/filters/path"
		for shape, want := range shapes {
			for _, scope := range []string{"project=" + prjA, "environment=" + envA, "project=" + prjA + "&environment=" + envA} {
				refuses(metric, scope+"&"+shape, http.StatusBadRequest, want)
			}
		}
		// A blank or repeated region answers before what the read cannot
		// find, a padded one after it.
		for _, scope := range []string{"project=" + noPrj, "project=" + prjA + "&environment=" + envB} {
			refuses(metric, scope+"&region=", http.StatusBadRequest, blank)
			refuses(metric, scope+"&region=oregon&region=mars", http.StatusBadRequest, multiple)
		}
		refuses(metric, "project="+noPrj+"&region=%20oregon", http.StatusNotFound, "not found: project: "+noPrj)
		if path != "/metrics/filters/http" {
			// filters/http takes no resource (w6/327).
			refuses(metric, "project="+prjA+"&resource="+webB+"&region=", http.StatusBadRequest, blank)
			refuses(metric, "project="+prjA+"&resource="+webB+"&region=a&region=b", http.StatusBadRequest, multiple)
		}
		// A parameter that does not parse answers first.
		for _, shape := range []string{"region=", "region=a&region=b"} {
			if status, msg, body := read(metric + "project=" + prjA + "&" + shape + "&foo=bar"); status != http.StatusBadRequest || !strings.Contains(msg, "foo") {
				t.Errorf("GET %s with %s and an undeclared parameter = %d %s, want its 400", path, shape, status, body)
			}
		}
		// A region alone, or beside resources alone.
		switch {
		case filtersPath:
			refuses(metric, "region=", http.StatusBadRequest, blank)
			refuses(metric, "region=a&region=b", http.StatusBadRequest, multiple)
			refuses(metric, "resource="+webA+"&region=", http.StatusBadRequest, blank)
			refuses(metric, "resource="+webA+"&region=a&region=b", http.StatusBadRequest, multiple)
			refuses(metric, "region=%20", http.StatusBadRequest, "at least one serviceID, project, or environment is required")
			refuses(metric, "resource="+webA+"&region=%20", http.StatusBadRequest, alone)
		default:
			for _, shape := range []string{"region=", "region=a&region=b", "region=&region=", "region=%20"} {
				refuses(metric, shape, http.StatusBadRequest, alone)
				if path != "/metrics/filters/http" {
					refuses(metric, "resource="+webA+"&"+shape, http.StatusBadRequest, alone)
				}
			}
			// The window answers after it.
			refuses(metric, "project="+prjA+"&region="+inverted, http.StatusBadRequest, blank)
			refuses(metric, "project="+prjA+"&region=a&region=b"+inverted, http.StatusBadRequest, multiple)
		}
	}
	if walked < 20 {
		t.Fatalf("walked %d /metrics paths, want every one the pinned document lists", walked)
	}
	for _, query := range []string{
		"cpu?project=" + prjA + "&region=&startTime=garbage",
		"cpu?project=" + prjA + "&region=a&region=b&resolutionSeconds=10",
		"http-requests?project=" + prjA + "&region=&statusCode=bogus",
	} {
		if status, msg, body := read("/v1/metrics/" + query); status != http.StatusBadRequest || msg == blank || msg == multiple {
			t.Errorf("GET %s = %d %s, want the parameter's 400 first", query, status, body)
		}
	}
	// The instance and a missing quantile answer after it.
	refuses("/v1/metrics/", "cpu?project="+prjA+"&region=&instance=bogus", http.StatusBadRequest, blank)
	refuses("/v1/metrics/", "cpu?project="+prjA+"&region=a&region=b&instance=bogus", http.StatusBadRequest, multiple)
	refuses("/v1/metrics/", "http-latency?project="+prjA+"&region=", http.StatusBadRequest, blank)
	refuses("/v1/metrics/", "http-latency?project="+prjA+"&region=a&region=b", http.StatusBadRequest, multiple)
	// A region it reads still reaches the store, which this server has not.
	if status, _, body := read("/v1/metrics/cpu?project=" + prjA + "&region=oregon" + window); status != http.StatusServiceUnavailable {
		t.Errorf("GET /metrics/cpu with region=oregon = %d %s, want the read's 503", status, body)
	}

	// The log reads read the last region, none when it is blank. A read of
	// webA alone is a read of oregon, of webF alone one of frankfurt.
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&"} {
		path += "ownerId=" + ws + "&"
		for query, want := range map[string][]string{
			"project=" + prjA + "&region=":                                            {webA, webF},
			"project=" + prjA + "&region=&region=":                                    {webA, webF},
			"project=" + prjA + "&region=frankfurt&region=":                           {webA, webF},
			"project=" + prjA + "&region=mars&region=":                                {webA, webF},
			"project=" + prjA + "&region=frankfurt&region=oregon":                     {webA},
			"project=" + prjA + "&region=mars&region=oregon":                          {webA},
			"project=" + prjA + "&region=oregon&region=frankfurt":                     {webF},
			"project=" + prjA + "&region=&region=frankfurt":                           {webF},
			"project=" + prjA + "&environment=" + envA + "&region=":                   {webA, webF},
			"project=" + prjA + "&environment=" + envA + "&region=mars&region=oregon": {webA},
			"resource=" + webA + "&region=":                                           {webA},
			"resource=" + webA + "&region=&region=":                                   {webA},
			"resource=" + webA + "&region=oregon&region=":                             {webA},
		} {
			status, _, body := read(path + query + window)
			if status != http.StatusOK {
				t.Errorf("GET %s%s = %d %s, want 200", path, query, status, body)
				continue
			}
			for _, id := range []string{webA, webF} {
				if got, wanted := strings.Contains(body, id), strings.Contains(strings.Join(want, " "), id); got != wanted {
					t.Errorf("GET %s%s read %s: %s, want only %v", path, query, id, body, want)
				}
			}
		}
	}
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&", "/v1/logs/subscribe?"} {
		path += "ownerId=" + ws + "&"
		for query, want := range map[string]string{
			"project=" + prjA + "&region=oregon&region=mars":                          `unknown region "mars"`,
			"project=" + prjA + "&region=&region=mars":                                `unknown region "mars"`,
			"project=" + prjA + "&environment=" + envA + "&region=oregon&region=mars": `unknown region "mars"`,
			"project=" + prjA + "&region=%20oregon":                                   unknown,
			"project=" + prjA + "&region=oregon%20":                                   unknown,
			"project=" + prjA + "&region=%20":                                         unknown,
			"project=" + prjA + "&region=mars&region=%20":                             unknown,
			"project=" + prjA + "&region=oregon&region=singapore":                     "none of the project's resources are in region singapore",
			"resource=" + webA + "&region=&region=oregon":                             "region requires project",
			"resource=" + webA + "&region=%20":                                        "region requires project",
			"region=":                                                                 "must specify at least one resource in filters",
			"environment=" + envA + "&region=":                                        "environment requires project",
			"environment=" + envA + "&region=oregon&region=":                          "environment requires project",
		} {
			refuses(path, query, http.StatusBadRequest, want)
		}
		// What it cannot find answers first, whatever the region.
		refuses(path, "project="+noPrj+"&region=oregon&region=mars", http.StatusNotFound, "not found: project "+noPrj+" not found")
	}
	// A project view's tail, bex's own, reads the region alike.
	view := "/v1/logs/subscribe?ownerId=" + ws + "&project=" + prjA + "&filterDocument=" + `%7B%22version%22%3A1%2C%22filters%22%3A%5B%5D%7D`
	refuses(view, "&region=oregon&region=mars", http.StatusBadRequest, `unknown region "mars"`)
	refuses(view, "&region=%20oregon", http.StatusBadRequest, unknown)

	// The tail streams the reads it takes.
	for _, query := range []string{
		"project=" + prjA + "&region=",
		"project=" + prjA + "&region=&region=",
		"project=" + prjA + "&region=mars&region=oregon",
		"resource=" + webA + "&region=oregon&region=",
		"project=" + prjA + "&filterDocument=" + `%7B%22version%22%3A1%2C%22filters%22%3A%5B%5D%7D` + "&region=mars&region=oregon",
	} {
		t.Run("tail "+query, func(t *testing.T) {
			t.Parallel()
			if status, _, body := read("/v1/logs/subscribe?ownerId=" + ws + "&" + query); status != http.StatusOK || strings.Contains(body, "region") {
				t.Errorf("GET /logs/subscribe?%s = %d %s, want it to stream", query, status, body)
			}
		})
	}
}
