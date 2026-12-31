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

package logs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// A status or method filter names the streams by label where the labels alone
// answer it, and reads the line's own code or method only where a label stands
// for several.
func TestRequestLabelFilters(t *testing.T) {
	const (
		statusStage = ` | json request_status="DownstreamStatus"`
		methodStage = ` | json request_method="RequestMethod"`
	)
	for _, tc := range []struct {
		name           string
		status, method []string
		negated        []string
		matchers       string
		stages         string
	}{
		{name: "a listed code", status: []string{"404"}, matchers: `, status="404"`},
		{name: "a class", status: []string{"4*"}, matchers: `, status=~"^(4.*)$"`},
		{name: "every code", status: []string{"*"}, matchers: `, status=~"^(.*)$"`},
		{name: "a code of a class label", status: []string{"418"}, matchers: `, status=~"^(418|4xx)$"`,
			stages: statusStage + ` | status!~"4xx" or request_status="418"`},
		{name: "codes of both kinds", status: []string{"404", "418", "777"}, matchers: `, status=~"^(404|418|777|4xx|7xx)$"`,
			stages: statusStage + ` | status!~"4xx|7xx" or request_status=~"^(404|418|777)$"`},
		{name: "a part of a class", status: []string{"41*"}, matchers: `, status=~"^(41.*|4xx)$"`,
			stages: statusStage + ` | status!~"4xx" or request_status=~"^(41.*)$"`},
		{name: "a regex that matches no code", status: []string{"/.*x.*/"}, matchers: `, status=~"(?i)^((?:.*x.*))$"`,
			stages: statusStage + ` | status!~"1xx|2xx|3xx|4xx|5xx|6xx|7xx|8xx|9xx" or request_status=~"(?i)^((?:.*x.*))$"`},
		{name: "not a listed code", status: []string{"404"}, negated: []string{LabelStatusCode}, matchers: `, status!="404"`},
		{name: "not a class", status: []string{"4*"}, negated: []string{LabelStatusCode}, matchers: `, status!~"^(4.*)$"`},
		{name: "not a code of a class label", status: []string{"418"}, negated: []string{LabelStatusCode}, matchers: `, status!="418"`,
			stages: statusStage + ` | status!~"4xx" or request_status!="418"`},
		{name: "a class as text", status: []string{"4xx"}, matchers: `, status="4xx"`,
			stages: statusStage + ` | status!~"4xx" or request_status=~"(?i)^(4xx)$"`},
		{name: "not a pattern only the class labels match", status: []string{"/.*x.*/"}, negated: []string{LabelStatusCode},
			stages: statusStage + ` | request_status!~"(?i)^((?:.*x.*))$"`},
		{name: "listed methods", method: []string{"GET", "POST"}, matchers: `, method=~"^(GET|POST)$"`},
		{name: "a listed method in another case", method: []string{"get"}, matchers: `, method="GET"`},
		{name: "a part of a listed method", method: []string{"g*"}, matchers: `, method=~"(?i)^(g.*|other)$"`,
			stages: methodStage + ` | method!~"other" or request_method=~"(?i)^(g.*)$"`},
		{name: "another method", method: []string{"PROPFIND"}, matchers: `, method=~"(?i)^(PROPFIND|other)$"`,
			stages: methodStage + ` | method!~"other" or request_method=~"(?i)^(PROPFIND)$"`},
		{name: "not a listed method", method: []string{"GET"}, negated: []string{LabelMethod}, matchers: `, method!="GET"`},
		{name: "not another method", method: []string{"PROPFIND"}, negated: []string{LabelMethod}, matchers: `, method!~"(?i)^(PROPFIND)$"`,
			stages: methodStage + ` | method!~"other" or request_method!~"(?i)^(PROPFIND)$"`},
		{name: "both", status: []string{"418"}, method: []string{"LOCK"}, matchers: `, method=~"(?i)^(LOCK|other)$", status=~"^(418|4xx)$"`,
			stages: methodStage + ` | method!~"other" or request_method=~"(?i)^(LOCK)$"` + statusStage + ` | status!~"4xx" or request_status="418"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := LogQuery{App: "web", Types: []string{LogTypeRequest}, StatusCode: tc.status, Method: tc.method, negated: tc.negated}
			want := `{namespace="default", app="web", type="request"` + tc.matchers + `}` + tc.stages
			if got := lokiQueryFor("default", q); got != want {
				t.Errorf("lokiQueryFor:\n got %s\nwant %s", got, want)
			}
			if got := lokiScansLines(q); got != (tc.stages != "") {
				t.Errorf("lokiScansLines = %t with the stages %q", got, tc.stages)
			}
		})
	}
}

// requestLabelFixture holds a request line for each code and method below, as
// the shipper labels it, and one of each code stored under the code itself, as
// it did before it took the labels from a fixed set.
type requestLabelFixture struct {
	name  string
	lines []requestLabelLine
}

type requestLabelLine struct{ status, method, id string }

func (f *requestLabelFixture) push(t *testing.T, base string, first time.Time) {
	t.Helper()
	var push []lokiPushLine
	add := func(status, method, statusLabel, methodLabel string) {
		id := fmt.Sprintf("/%d", len(f.lines))
		f.lines = append(f.lines, requestLabelLine{status, method, id})
		n, _ := strconv.Atoi(status)
		record, _ := json.Marshal(map[string]any{"RequestMethod": method, "DownstreamStatus": n, "RequestHost": f.name, "RequestPath": id, "Duration": 1_000_000})
		push = append(push, lokiPushLine{
			labels: map[string]string{"namespace": "default", "app": f.name, "type": LogTypeRequest, "method": methodLabel, "status": statusLabel, "level": statusLevel(status)},
			at:     first.Add(time.Duration(len(f.lines)) * time.Millisecond), line: string(record),
		})
	}
	for _, status := range []string{"200", "250", "299", "404", "418", "420", "499", "503", "599", "777", "999"} {
		for _, method := range []string{"GET", "PROPFIND", "LOCK"} {
			add(status, method, core.RequestStatusLabel(status), core.RequestMethodLabel(method))
		}
		add(status, "REPORT", status, "REPORT")
	}
	lokiPush(t, base, push...)
	// An app line that is no access record carries neither.
	lokiPush(t, base, lokiPushLine{
		labels: map[string]string{"namespace": "default", "app": f.name, "container": "app", "pod": f.name + "-1", "type": LogTypeApp, "level": "info"},
		at:     first, line: "a plain line",
	})
}

// On the pinned Loki (BEX_TEST_LOKI_URL), a filter keeps exactly the lines
// whose own status and method it names, whichever labels they were stored
// under, and every line reads with its own; statusCode's values are the codes
// the lines hold.
func TestRequestLabelsReadExactlyOnThePinnedLoki(t *testing.T) {
	base := strings.TrimRight(os.Getenv("BEX_TEST_LOKI_URL"), "/")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	f := &requestLabelFixture{name: fmt.Sprintf("request-labels-%d", time.Now().UnixNano())}
	first := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
	f.push(t, base, first)
	svc := newService(nil, sampleApp(f.name))
	svc.History, svc.LabelValues = NewLokiSource(base, nil), NewLokiLabelValuesSource(base, nil)
	read := func(q LogQuery) []LogEntry {
		t.Helper()
		q.App, q.Since, q.End, q.Limit = f.name, first.Add(-time.Minute), first.Add(time.Minute), 1000
		entries, err := svc.History(t.Context(), "default", q)
		if err != nil {
			t.Fatalf("%+v: %v", q, err)
		}
		return entries
	}
	for i := 0; len(read(LogQuery{})) != len(f.lines)+1; i++ {
		if i == 50 {
			t.Fatalf("the store holds %d lines, want %d", len(read(LogQuery{})), len(f.lines)+1)
		}
		time.Sleep(100 * time.Millisecond)
	}
	own := map[string]requestLabelLine{}
	for _, l := range f.lines {
		own[l.id] = l
	}
	for _, status := range [][]string{nil, {"200"}, {"418"}, {"4*"}, {"4xx"}, {"404", "418"}, {"41*"}, {"/^4.[09]$/"}, {"777"}, {"7*", "599"}, {"9*"}, {"/.*x.*/"}, {"123"}} {
		for _, method := range [][]string{nil, {"GET"}, {"get"}, {"PROPFIND"}, {"propfind"}, {"/GE/"}, {"GET", "LOCK"}, {"*o*"}, {"REPORT"}, {"other"}} {
			for _, negated := range [][]string{nil, {LabelStatusCode}, {LabelMethod}, {LabelStatusCode, LabelMethod}} {
				q := LogQuery{StatusCode: status, Method: method, negated: negated}
				keeps := func(label string, values []string, have string) bool {
					if len(values) == 0 {
						return true
					}
					return regexp.MustCompile(labelValuePattern(label, values)).MatchString(have) != slices.Contains(negated, label)
				}
				want := map[string]bool{}
				for _, l := range f.lines {
					if keeps(LabelStatusCode, status, l.status) && keeps(LabelMethod, method, l.method) {
						want[l.id] = true
					}
				}
				app := keeps(LabelStatusCode, status, "") && keeps(LabelMethod, method, "")
				got := read(q)
				for _, e := range got {
					if e.Labels[LabelType] == LogTypeApp {
						if !app {
							t.Errorf("status %v method %v negated %v kept the app line", status, method, negated)
						}
						app = false
						continue
					}
					id := e.Labels[LabelPath]
					if !want[id] {
						t.Errorf("status %v method %v negated %v kept %+v", status, method, negated, own[id])
					}
					delete(want, id)
					if l := own[id]; e.Labels[LabelStatusCode] != l.status || e.Labels[LabelMethod] != l.method {
						t.Errorf("line %+v reads status %s, method %s", l, e.Labels[LabelStatusCode], e.Labels[LabelMethod])
					}
				}
				if len(want) > 0 || app {
					t.Errorf("status %v method %v negated %v left out %d lines, app line left out %t", status, method, negated, len(want), app)
				}
			}
		}
	}

	filters := window(first.Add(-time.Minute), first.Add(time.Minute))
	filters["resource"] = f.name
	for _, tc := range []struct {
		filter string
		want   []string
	}{
		{"", []string{"200", "250", "299", "404", "418", "420", "499", "503", "599", "777", "999"}},
		{"4*", []string{"404", "418", "420", "499"}},
		{"418", []string{"418"}},
	} {
		if tc.filter != "" {
			filters["statusCode"] = tc.filter
		}
		for surface, got := range valuesOnEverySurface(t, svc, LabelStatusCode, filters) {
			if !slices.Equal(got, tc.want) {
				t.Errorf("statusCode's values under %q on %s = %v, want %v", tc.filter, surface, got, tc.want)
			}
		}
	}
	filters["statusCode"] = "418"
	for surface, got := range valuesOnEverySurface(t, svc, LabelHost, filters) {
		if !slices.Equal(got, []string{f.name}) {
			t.Errorf("the hosts of 418 on %s = %v, want %s", surface, got, f.name)
		}
	}

	rec := serveREST(svc, http.MethodGet, "/v1/logs?"+url.Values{"resource": {f.name}, "statusCode": {"418"}, "method": {"PROPFIND"},
		"startTime": {filters["startTime"]}, "endTime": {filters["endTime"]}}.Encode())
	for _, want := range []string{`{"name":"statusCode","value":"418"}`, `{"name":"method","value":"PROPFIND"}`} {
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /v1/logs = %d %s, want %s", rec.Code, rec.Body, want)
		}
	}
}

// A class whose newest lines all answered one code still lists its others.
func TestStatusValuesOfABusyClassOnThePinnedLoki(t *testing.T) {
	base := strings.TrimRight(os.Getenv("BEX_TEST_LOKI_URL"), "/")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	name := fmt.Sprintf("request-class-%d", time.Now().UnixNano())
	first := time.Now().Add(-2 * time.Minute).Truncate(time.Second)
	var push []lokiPushLine
	for i := range 2*lokiValuesSample + 50 {
		status := 418
		if i < 2 {
			status = 450 + i
		}
		push = append(push, lokiPushLine{
			labels: map[string]string{"namespace": "default", "app": name, "type": LogTypeRequest, "method": "GET", "status": "4xx", "level": "warning"},
			at:     first.Add(time.Duration(i) * time.Millisecond), line: fmt.Sprintf(`{"RequestMethod":"GET","DownstreamStatus":%d}`, status),
		})
	}
	lokiPush(t, base, push...)
	want := []string{"418", "450", "451"}
	values := NewLokiLabelValuesSource(base, nil)
	for i := 0; ; i++ {
		got, err := values(t.Context(), "default", LabelStatusCode, LogQuery{App: name, Types: []string{LogTypeRequest}, Since: first.Add(-time.Minute), End: first.Add(time.Minute)})
		if err == nil && slices.Equal(got, want) {
			return
		}
		if i == 50 {
			t.Fatalf("the values = %v (%v), want %v", got, err, want)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
