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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/388: every /metrics read that takes resolutionSeconds, the 22 the pinned
// document declares it on and bandwidth and bandwidth-sources beside them,
// answers it through the composed server as Render's live reads do (read
// 2026-12-24 on the reference account, read-only): one base-10 integer, a
// value under 30 refused as `resolutionSeconds must be >= 30`, one that does
// not parse (60.0, 1e1, a blank one) as a parameter that does not parse, and
// two as one value only. A parameter the read does not declare and a window
// that does not parse answer first; the scope, the region, the resources'
// 404, the instance, the aggregationMethod and the window's order after.
// filters/path still takes none.
func TestRenderMetricsResolutionSecondsAnswersRendersLiveRead(t *testing.T) {
	const (
		under30   = "resolutionSeconds must be >= 30"
		oneValue  = "field resolutionSeconds only accepts one value"
		unparsed  = "invalid filter parameter: could not parse input for field resolutionSeconds"
		parsedAbc = "invalid filter parameter: could not parse input abc for field resolutionSeconds"
	)
	m := newRenderMetricsArgumentServer(t)
	webA, prjA, noPrj := m.web, m.project, renderMetricsNoProject
	inverted, emptyWindow := m.inverted, m.emptyWindow
	refuses, answersFirst := m.refuses, m.answersFirst

	walked := 0
	for path, item := range renderMetricsReads(t) {
		declared := item.Get.Parameters.GetByInAndName("query", "resolutionSeconds") != nil || item.Parameters.GetByInAndName("query", "resolutionSeconds") != nil
		if path == "/metrics/filters/path" {
			refuses("/v1"+path+"?service="+webA+"&resolutionSeconds=60", http.StatusBadRequest, "invalid filter parameter: resolutionSeconds is not a valid field")
			continue
		}
		if !declared && path != "/metrics/bandwidth" && path != "/metrics/bandwidth-sources" {
			t.Errorf("%s: no record of whether Render's read takes resolutionSeconds", path)
			continue
		}
		walked++
		metric := "/v1" + path + "?"
		scope := renderMetricsScope(item)
		nowhere := "srv-c185th5c2rvvnhbfiltg"
		if renderMetricsDatastorePaths[path] {
			nowhere = "dpg-c185th5c2rvvnhbfilug"
		}
		// The read's other required arguments.
		extra := ""
		if path == "/metrics/http-latency" {
			extra = "&quantile=0.5"
		}
		named := scope + "=" + nowhere + extra

		// Render's sentences, repeating a value only when it is made of an
		// id's characters (ADR006).
		for value, want := range map[string]string{
			"10": under30, "29": under30, "0": under30, "-0": under30, "-1": under30,
			// 64-bit nanoseconds that wrap under 30 seconds.
			"9223372036854775807": under30, "18446744074": under30,
			"abc": parsedAbc, "1e1": "invalid filter parameter: could not parse input 1e1 for field resolutionSeconds",
			"":     "invalid filter parameter: could not parse input  for field resolutionSeconds",
			"29.9": unparsed, "60.0": unparsed, "90.5": unparsed, "NaN": unparsed, "%2B30": unparsed, "%2030": unparsed,
			"99999999999999999999": "invalid filter parameter: could not parse input 99999999999999999999 for field resolutionSeconds",
			"10,60":                oneValue, "60%2C60": oneValue,
		} {
			refuses(metric+named+"&resolutionSeconds="+value, http.StatusBadRequest, want)
		}
		refuses(metric+named+"&resolutionSeconds=60&resolutionSeconds=60", http.StatusBadRequest, oneValue)
		// A step it takes reaches the read: here the resource's 404. A `+`
		// escaped twice reads, as Render's reads unescape it (w6/419).
		for _, value := range []string{"30", "60", "030", "18446744104", "%252B30"} {
			refuses(metric+named+"&resolutionSeconds="+value, http.StatusNotFound, "not found: "+nowhere)
		}

		// Its place, for a step under 30, one that does not parse and one
		// sent twice alike.
		for rs, want := range map[string]string{
			"&resolutionSeconds=10":                         under30,
			"&resolutionSeconds=abc":                        parsedAbc,
			"&resolutionSeconds=10&resolutionSeconds=60":    oneValue,
			"&resolutionSeconds=60.0&resolutionSeconds=abc": oneValue,
		} {
			// After a parameter the read does not declare and a window that
			// does not parse.
			for _, other := range []string{"&foo=1", "&startTime=bogus", "&endTime=bogus", "&startTime="} {
				answersFirst(metric+named+rs+other, want)
			}
			// Before everything the read judges itself.
			others := []string{
				extra,                      // a read that names nothing
				"project=" + noPrj + extra, // a project that exists nowhere
				"region=oregon" + extra,    // a region alone
				scope + "=" + webA + "&region=oregon" + extra,
				"project=" + prjA + "&region=mars" + extra,
				"project=" + prjA + "&region=" + extra,
				"project=" + prjA + "&region=oregon&region=ohio" + extra,
				scope + "=" + extra,                                     // a blank resource
				"project=" + prjA + "&" + scope + "=" + nowhere + extra, // one the project does not hold
				named + inverted,
				named + emptyWindow,
				scope + "=" + webA + extra + inverted,
			}
			if !strings.HasPrefix(path, "/metrics/filters/") {
				others = append(others,
					named+"&aggregationMethod=bogus",
					scope+"="+webA+extra+"&aggregationMethod=bogus",
					named+"&instance=bogus",
					scope+"="+webA+extra+"&instance=bogus",
					"instance="+nowhere+"-abcde"+extra,
				)
			}
			for _, args := range others {
				refuses(metric+strings.TrimPrefix(args, "&")+rs, http.StatusBadRequest, want)
			}
		}
	}
	if walked != 24 {
		t.Errorf("walked %d /metrics reads, want the 22 the document declares resolutionSeconds on and bandwidth and bandwidth-sources", walked)
	}

	// http-requests' and http-latency's statusCode answers before every
	// other parameter; their aggregateBy after a step that does not parse
	// and before one under 30; and http-latency's quantile that does not
	// parse before either.
	const (
		badCode      = "invalid filter parameter: could not parse input abc for field statusCode"
		badAggregate = "field aggregateBy has invalid value: bogus"
	)
	for _, path := range []string{"/v1/metrics/http-requests?", "/v1/metrics/http-latency?quantile=0.5&"} {
		path += "resource=" + webA
		refuses(path+"&statusCode=abc&resolutionSeconds=abc", http.StatusBadRequest, badCode)
		refuses(path+"&statusCode=abc&resolutionSeconds=10", http.StatusBadRequest, badCode)
		refuses(path+"&aggregateBy=bogus&resolutionSeconds=10", http.StatusBadRequest, badAggregate)
		refuses(path+"&aggregateBy=host,bogus&resolutionSeconds=10", http.StatusBadRequest, badAggregate)
		refuses(path+"&aggregateBy=bogus&resolutionSeconds=abc", http.StatusBadRequest, parsedAbc)
		refuses(path+"&aggregateBy=bogus&resolutionSeconds=10&resolutionSeconds=60", http.StatusBadRequest, oneValue)
	}
	refuses("/v1/metrics/http-latency?resource="+webA+"&quantile=abc&resolutionSeconds=abc", http.StatusBadRequest, "invalid filter parameter: could not parse input abc for field quantile")
	// A missing quantile answers after it.
	refuses("/v1/metrics/http-latency?resource="+webA+"&resolutionSeconds=10", http.StatusBadRequest, under30)
}

// renderMetricsNoProject is a project id that names no project.
const renderMetricsNoProject = "prj-c185th5c2rvvnhbfiltj"

// renderMetricsArgumentServer is the composed server with one project holding
// one Starter web service in oregon, the shape of what the w6/388 and w6/407
// reads read on Render, and the checks those tests make of its answers.
type renderMetricsArgumentServer struct {
	t                     *testing.T
	h                     http.Handler
	project, web          string
	start, end            time.Time // the last hour, by the server's clock
	inverted, emptyWindow string
}

// newRenderMetricsArgumentServer builds it, its request reads answered by
// requests when given, the request log's as Prometheus's.
func newRenderMetricsArgumentServer(t *testing.T, requests ...metrics.RequestMetricsSource) renderMetricsArgumentServer {
	t.Helper()
	const ws = "tea-cli"
	now := currentHour()
	start := now.Add(-time.Hour).Format(time.RFC3339)
	end := now.Format(time.RFC3339)
	prjA := ids.New(ids.Project)
	webA := ids.New(ids.Service)
	app := conformApp("web-a", webA)
	app.Namespace = ws
	app.Labels[core.LabelTenant] = ws
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.Tier = "starter"
	app.Annotations = map[string]string{appv1alpha1.AnnotationRegion: "oregon"}
	deps := Deps{
		APIKeys: newFakeKeyStore(),
		ProjectsStore: w6369Projects{
			projects: []store.Project{{ID: prjA, TenantID: ws, Name: "shop"}},
			services: map[string][]store.ProjectService{prjA: {{ID: webA, Name: "web-a", Type: appv1alpha1.TypeWebService}}},
		},
	}
	if len(requests) > 0 {
		deps.RequestMetrics, deps.RequestLogMetrics = requests[0], requests[0]
	}
	h, _ := serverWith(t, &core.Base{
		Client:    fakeClient(app),
		Namespace: "default", Workspace: fakeWorkspace{"client-1": ws},
		Clock: func() time.Time { return now }, Plans: proPlan(),
	}, deps)
	return renderMetricsArgumentServer{
		t: t, h: h, project: prjA, web: webA,
		start: now.Add(-time.Hour), end: now,
		inverted:    "&startTime=" + end + "&endTime=" + start,
		emptyWindow: "&startTime=" + end + "&endTime=" + end,
	}
}

// read answers a GET's status, message and body.
func (m renderMetricsArgumentServer) read(target string) (int, string, string) {
	m.t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	m.h.ServeHTTP(rec, req)
	var body struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
}

func (m renderMetricsArgumentServer) refuses(target string, status int, want string) {
	m.t.Helper()
	if got, msg, body := m.read(target); got != status || msg != want {
		m.t.Errorf("GET %s = %d %s, want %d %q", target, got, body, status, want)
	}
}

// answersFirst fails unless the read answers another parameter's 400.
func (m renderMetricsArgumentServer) answersFirst(target, want string) {
	m.t.Helper()
	if got, msg, body := m.read(target); got != http.StatusBadRequest || msg == want {
		m.t.Errorf("GET %s = %d %s, want the other parameter's 400 before %q", target, got, body, want)
	}
}

// renderMetricsReads are the /metrics reads of the pinned document bex
// serves, by path.
func renderMetricsReads(t *testing.T) map[string]*openapi3.PathItem {
	t.Helper()
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]*openapi3.PathItem{}
	for path := range contract.document.Paths.Map() {
		item := contract.document.Paths.Find(path)
		if !strings.HasPrefix(path, "/metrics/") || item.Get == nil {
			continue
		}
		if _, omitted := renderOperationOmissions[item.Get.OperationID]; omitted {
			continue
		}
		reads[path] = item
	}
	return reads
}
