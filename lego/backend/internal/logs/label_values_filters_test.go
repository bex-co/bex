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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m883: label discovery answers from the logs matching every filter the
// call carries, as Render's `/logs/values` ("in the logs matching the
// provided filters") does — the line filters text, path and host included —
// and `host` comes from the matching request lines, not the App's URLs.

// storedLine is one line a fake store holds: its stream labels and message.
type storedLine struct {
	labels  map[string]string
	message string
}

// requestStored is a request line of web as the shipper stores it: the
// access record, under its method, status and status-class level.
func requestStored(method, status, host, path, agent string) storedLine {
	record, _ := json.Marshal(map[string]any{
		"RequestHost": host, "RequestPath": path, "request_User-Agent": agent,
		"request_True-Client-Ip": "203.0.113.7", "Duration": 2_000_000, "DownstreamContentSize": 10,
	})
	return storedLine{
		labels:  map[string]string{"namespace": "default", "app": "web", "type": LogTypeRequest, "method": method, "status": status, "level": statusLevel(status)},
		message: string(record),
	}
}

// appStored is an app line of web's pod web-1.
func appStored(level, message string) storedLine {
	return storedLine{
		labels:  map[string]string{"namespace": "default", "app": "web", "container": "app", "pod": "web-1", "type": LogTypeApp, "level": level},
		message: message,
	}
}

// storeOf is a frontendLoki holding lines, one second apart, ending a minute
// before now: each label set a stream. It applies a text search's prefilter
// as the pinned Loki does, so Go's matcher decides what /logs keeps.
func storeOf(t *testing.T, lines []storedLine) *frontendLoki {
	t.Helper()
	first := time.Now().Add(-time.Minute - time.Duration(len(lines))*time.Second)
	var streams []fakeStream
	var messages []map[int64]string
	for i, l := range lines {
		ns := first.Add(time.Duration(i) * time.Second).UnixNano()
		at := slices.IndexFunc(streams, func(s fakeStream) bool { return maps.Equal(s.labels, l.labels) })
		if at < 0 {
			at = len(streams)
			text := map[int64]string{}
			streams = append(streams, fakeStream{labels: l.labels, text: func(ns int64) string { return text[ns] }})
			messages = append(messages, text)
		}
		streams[at].stamps = append(streams[at].stamps, ns)
		messages[at][ns] = l.message
	}
	f := newFrontendLoki(t, streams...)
	f.filterLines = true
	return f
}

// storeService is a Service over f for the App app, both of whose store reads
// (lines and label values) are the production Loki sources.
func storeService(f *frontendLoki, app *appv1alpha1.App) *Service {
	return &Service{
		Base:        &core.Base{Client: fakeClientWith(app), Namespace: "default"},
		History:     NewLokiSource(f.srv.URL, f.srv.Client()),
		LabelValues: NewLokiLabelValuesSource(f.srv.URL, f.srv.Client()),
	}
}

// discoveryLines are web's lines for the DoD: only the 500 line's user agent
// says boom, and an app line says it too (it has no status, host or path).
// An app line logging an access-record-shaped JSON names a host of its own,
// which no request carried.
func discoveryLines() []storedLine {
	return []storedLine{
		requestStored("GET", "200", "web.onbex.co", "/ok", "curl/8.5"),
		requestStored("GET", "404", "web.onbex.co", "/missing", "curl/8.5"),
		requestStored("POST", "500", "shop.example.org", "/api/orders", "boom-client/1.0"),
		appStored("error", "boom: the order queue is full"),
		appStored("info", `{"RequestHost":"app-line.example.org","RequestPath":"/from-an-app-line"}`),
	}
}

// valuesOnEverySurface reads one label's values with the same filters on
// REST's GET /v1/logs/values, GraphQL's logLabelValues and MCP's
// list_log_label_values, by surface. filters holds each REST parameter's one
// value; text and type are single-valued on GraphQL, and the window's bounds
// on GraphQL and MCP. The read is of web over the last hour unless filters
// names a resource or a startTime.
func valuesOnEverySurface(t *testing.T, svc *Service, label string, filters map[string]string) map[string][]string {
	t.Helper()
	resource := cmp.Or(filters["resource"], "web")
	start := cmp.Or(filters["startTime"], time.Now().Add(-time.Hour).UTC().Format(time.RFC3339))
	single := func(k string) bool { return k == "startTime" || k == "endTime" }
	out := map[string][]string{}

	params := url.Values{"resource": {resource}, "label": {label}, "startTime": {start}, "limit": {"100"}}
	for k, v := range filters {
		params.Set(k, v)
	}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+params.Encode())
	var rest []string
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rest) != nil {
		t.Fatalf("REST %s %v = %d %s", label, filters, rec.Code, rec.Body)
	}
	out["REST"] = rest

	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	args := fmt.Sprintf("resource:%q, label:%q, startTime:%q", resource, label, start)
	for k, v := range filters {
		switch {
		case k == "resource" || k == "startTime":
		case k == "text" || k == "type" || single(k):
			args += fmt.Sprintf(", %s:%q", k, v)
		default:
			args += fmt.Sprintf(", %s:[%q]", k, v)
		}
	}
	var gql []string
	for _, v := range runQuery(t, schema, "{ logLabelValues("+args+") }")["logLabelValues"].([]any) {
		gql = append(gql, v.(string))
	}
	out["GraphQL"] = gql

	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	mcpArgs := map[string]any{"resource": []string{resource}, "label": label, "startTime": start}
	for k, v := range filters {
		if single(k) {
			mcpArgs[k] = v
		} else {
			mcpArgs[k] = []string{v}
		}
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_log_label_values", Arguments: mcpArgs})
	if err != nil || res.IsError {
		t.Fatalf("MCP %s %v: %v %+v", label, filters, err, res)
	}
	var viaMCP []string
	rendertest.DecodeMCPText(t, res, &viaMCP)
	out["MCP"] = viaMCP
	return out
}

// The DoD, on REST, GraphQL and MCP alike: a text term only the 500 line
// carries answers ["500"]; a host filter matching no request answers []; an
// app read has no host; the hosts are those the requests used, narrowed by
// the text like every other label but level and method, which answer
// Render's fixed lists whatever the filters (w6/344); a call with no line
// filter answers as before.
func TestLabelValuesNarrowByTheLineFilters(t *testing.T) {
	f := storeOf(t, discoveryLines())
	svc := storeService(f, sampleApp("web"))
	for _, tc := range []struct {
		label   string
		filters map[string]string
		want    []string
	}{
		{LabelStatusCode, map[string]string{"text": "BOOM"}, []string{"500"}},
		{LabelMethod, map[string]string{"text": "boom"}, renderMethods},
		{LabelLevel, map[string]string{"text": "boom"}, renderLevels},
		{LabelLevel, map[string]string{"text": "nothing-carries-this"}, renderLevels},
		{LabelType, map[string]string{"text": "boom"}, []string{LogTypeApp, LogTypeRequest}},
		{LabelStatusCode, map[string]string{"path": "/api/*"}, []string{"500"}},
		{LabelStatusCode, map[string]string{"host": "web.onbex.co"}, []string{"200", "404"}},
		{LabelStatusCode, map[string]string{"text": "boom", "host": "nope.invalid"}, []string{}},
		{LabelHost, map[string]string{"host": "nope.invalid"}, []string{}},
		{LabelHost, map[string]string{"type": LogTypeApp}, []string{}},
		{LabelHost, map[string]string{"type": LogTypeBuild}, []string{}},
		{LabelHost, nil, []string{"shop.example.org", "web.onbex.co"}},
		{LabelHost, map[string]string{"text": "curl"}, []string{"web.onbex.co"}},
		{LabelHost, map[string]string{"path": "/missing"}, []string{"web.onbex.co"}},
		{LabelStatusCode, nil, []string{"200", "404", "500"}},
		{LabelLevel, nil, renderLevels},
		{LabelMethod, nil, renderMethods},
	} {
		for surface, got := range valuesOnEverySurface(t, svc, tc.label, tc.filters) {
			if got == nil {
				got = []string{}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("%s %s %v = %v, want %v", surface, tc.label, tc.filters, got, tc.want)
			}
		}
	}
}

// A call with no line filter sends Loki the request it always has: the
// label-values API over the stream selector. A line filter reads the lines
// /logs reads, with the same pipeline, instead.
func TestLabelValuesReadLinesOnlyForALineFilter(t *testing.T) {
	f := newFakeLoki(`{"status":"success","data":["200","500"]}`)
	defer f.srv.Close()
	src := NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())
	since := time.Now().Add(-time.Hour)
	q := LogQuery{App: "web", Types: []string{LogTypeRequest}, Since: since}
	if _, err := src(context.Background(), "ws", LabelStatusCode, q); err != nil {
		t.Fatal(err)
	}
	if f.lastPath != "/loki/api/v1/label/status/values" || f.lastValues.Get("query") != `{namespace="ws", app="web", type="request"}` {
		t.Errorf("no line filter read %s %q, want the label-values API over the selector", f.lastPath, f.lastValues.Get("query"))
	}
	// Each listed code is then checked against the window's lines: one line
	// of the selector narrowed to it (lokiValuesInWindow).
	var checked []string
	for _, c := range f.checks {
		if c.Get("limit") != "1" || c.Get("start") != f.lastValues.Get("start") || c.Get("end") != f.lastValues.Get("end") {
			t.Errorf("check %v, want one line over the listed read's window", c)
		}
		checked = append(checked, c.Get("query"))
	}
	slices.Sort(checked)
	if want := []string{`{namespace="ws", app="web", type="request", status="200"}`, `{namespace="ws", app="web", type="request", status="500"}`}; !slices.Equal(checked, want) {
		t.Errorf("checks = %q, want %q", checked, want)
	}

	f.body = lokiResp()
	q.Search, q.Host = []string{"boom"}, []string{"web.onbex.co"}
	if _, err := src(context.Background(), "ws", LabelStatusCode, q); err != nil {
		t.Fatal(err)
	}
	want := lokiQueryFor("ws", LogQuery{App: "web", Types: []string{LogTypeRequest}, Search: []string{"boom"}, Host: []string{"web.onbex.co"}})
	if f.lastPath != "/loki/api/v1/query_range" || f.lastValues.Get("query") != want {
		t.Errorf("a line filter read %s %q, want /logs' query %q", f.lastPath, f.lastValues.Get("query"), want)
	}
	if f.lastValues.Get("direction") != DirectionBackward {
		t.Errorf("a line filter read direction %s, want the newest lines", f.lastValues.Get("direction"))
	}
}

// `host` follows every gate the other request labels do (w34-routine/476): a
// static site, a Hobby workspace's untyped read, a build read and a build
// filter have no request lines, so no host; Hobby refuses type=request with
// the plan error, as it refuses `method`.
func TestHostValuesFollowTheRequestGates(t *testing.T) {
	ctx := context.Background()
	static := sampleApp("web")
	static.Spec.Type = appv1alpha1.TypeStaticSite
	static.Status.URLs = []string{"https://web.onbex.co"}
	svc := storeService(storeOf(t, discoveryLines()), static)
	since := time.Now().Add(-time.Hour)
	for _, types := range [][]string{nil, {LogTypeRequest}} {
		got, err := svc.LogLabelValues(ctx, LabelHost, LogQuery{App: "web", Types: types, Since: since})
		if err != nil || len(got) != 0 {
			t.Errorf("static site type=%v host = %v, %v; want []", types, got, err)
		}
	}

	web := sampleApp("web")
	web.Labels = map[string]string{core.LabelTenant: "tea-a"}
	web.Status.URLs = []string{"https://web.onbex.co"}
	svc = storeService(storeOf(t, discoveryLines()), web)
	for _, q := range []LogQuery{
		{Types: []string{LogTypeBuild}},
		{Build: []string{"dep-d0000000000000000000"}},
	} {
		q.App, q.Since = "web", since
		if got, err := svc.LogLabelValues(ctx, LabelHost, q); err != nil || len(got) != 0 {
			t.Errorf("type=%v build=%v host = %v, %v; want []", q.Types, q.Build, got, err)
		}
	}

	svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "hobby", nil })
	if got, err := svc.LogLabelValues(ctx, LabelHost, LogQuery{App: "web", Since: since}); err != nil || len(got) != 0 {
		t.Errorf("hobby untyped host = %v, %v; want []", got, err)
	}
	for _, label := range []string{LabelHost, LabelMethod} {
		_, err := svc.LogLabelValues(ctx, label, LogQuery{App: "web", Types: []string{LogTypeRequest}, Since: since})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode {
			t.Errorf("hobby type=request %s: %v, want PLAN_FEATURE_REQUIRED", label, err)
		}
	}
}

// The vocabulary the property test draws lines and filters from: mixed case,
// non-ASCII (a dotted capital I and a Kelvin sign, which lowercase to ASCII,
// and Greek, whose iota folds through U+0345), a terminal escape that display
// mode drops, and the words of a rendered request line.
var (
	propWords  = []string{"boom", "BOOM", "Boom", "café", "CAFÉ", "Ελληνικά", "ελληνικά", "İstanbul", "Kelvin", "kelvin", "\x1b[31mred\x1b[0m alert", "clientIP", "user=42", "ok"}
	propHosts  = []string{"web.onbex.co", "shop.example.org", "API.example.org"}
	propPaths  = []string{"/", "/api/orders", "/api/Orders/7", "/health", "/café"}
	propStatus = []string{"200", "301", "404", "500", "503"}
	propTexts  = []string{"boom", "BoOm", "b*m", "/[Bb]oom|caf/", "café", "ÉLLHNIKÁ", "ελλην", "istanbul", "i̇stanbul", "kelvin", "red alert", "/^clientIP/", "user=4*", "clientip", "nothing-carries-this"}
	propPathFs = []string{"/api/*", "api/orders", "/health", "/(?i)orders/", "*/7", "/café"}
	propHostFs = []string{"web.onbex.co", "*.example.org", "/^shop/", "api.example.org", "nope.invalid"}
)

func pick[T any](r *rand.Rand, from []T) T { return from[r.IntN(len(from))] }

// discoveredLabels are the labels whose values the lines decide: every label
// a project view's discovery admits but level and method, which answer
// Render's fixed lists (w6/344).
var discoveredLabels = []string{LabelStatusCode, LabelType, LabelHost, LabelPath, LabelInstance}

// labelsAgreeWithLogs checks the property for one query: each discovered
// label's values equal the set of that label's values on the lines a
// QueryLogs of the same query returns, and level and method answer Render's
// lists whatever the query. It counts the labels /logs returned a value of.
func labelsAgreeWithLogs(t *testing.T, svc *Service, q LogQuery, tag string, offered map[string]int) {
	t.Helper()
	ctx := context.Background()
	read := q
	read.Limit = maxLogLimit
	entries, err := svc.QueryLogs(ctx, read)
	if err != nil {
		t.Fatalf("%s: QueryLogs(%+v): %v", tag, q, err)
	}
	discover := func(label string) ([]string, error) {
		values, err := svc.labelValues(ctx, label, q, projectDiscoverableLabels)
		return orderedValues(label, values), err
	}
	for label, want := range renderLists {
		if got, err := discover(label); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %s values = %v, %v; want Render's list %v", tag, label, got, err, want)
		}
	}
	for _, label := range discoveredLabels {
		want := []string{}
		for _, e := range entries {
			if v := e.Labels[label]; v != "" && !slices.Contains(want, v) {
				want = append(want, v)
			}
		}
		slices.Sort(want)
		got, err := discover(label)
		if err != nil {
			t.Fatalf("%s: %s values of %+v: %v", tag, label, q, err)
		}
		slices.Sort(got) // the set; its order is value_order's
		if !slices.Equal(got, want) {
			t.Errorf("%s: %s values = %v, but /logs returned lines carrying %v\nquery text=%q mode=%q path=%v host=%v status=%v types=%v",
				tag, label, got, want, q.Search, q.TextMode, q.Path, q.Host, q.StatusCode, q.Types)
		}
		if len(want) > 0 {
			offered[label]++
		}
	}
}

// A value is offered exactly when /logs, with the same filters and window,
// returns a line carrying it (t003), for every label but level and method,
// which answer Render's lists (w6/344). First every text term in both modes,
// every path and every host filter, over a corpus where each app line's pod
// and each request line's status is its own, so the instance and status
// values name exactly the lines each side matched; then generated lines and
// filter combinations.
func TestLabelValuesOfferExactlyWhatLogsReturns(t *testing.T) {
	var corpus []storedLine
	for i, w := range propWords {
		app := appStored("info", w)
		app.labels["pod"] = fmt.Sprintf("web-%d", i)
		corpus = append(corpus, app)
		corpus = append(corpus, requestStored("GET", fmt.Sprint(200+i), propHosts[i%len(propHosts)], propPaths[i%len(propPaths)], w))
	}
	svc := storeService(storeOf(t, corpus), sampleApp("web"))
	offered := map[string]int{}
	since := time.Now().Add(-time.Hour)
	for _, text := range propTexts {
		for _, mode := range []string{TextModeRaw, TextModeDisplay} {
			labelsAgreeWithLogs(t, svc, LogQuery{App: "web", Since: since, Search: []string{text}, TextMode: mode}, "text "+text+" "+mode, offered)
		}
	}
	for _, path := range propPathFs {
		labelsAgreeWithLogs(t, svc, LogQuery{App: "web", Since: since, Path: []string{path}}, "path "+path, offered)
	}
	for _, host := range propHostFs {
		labelsAgreeWithLogs(t, svc, LogQuery{App: "web", Since: since, Host: []string{host}}, "host "+host, offered)
	}

	for seed := range uint64(150) {
		r := rand.New(rand.NewPCG(seed, 883))
		var lines []storedLine
		for range 4 + r.IntN(20) {
			switch r.IntN(4) {
			case 0:
				lines = append(lines, appStored(pick(r, []string{"info", "error", "warning"}), pick(r, propWords)+" "+pick(r, propWords)))
			case 1:
				lines = append(lines, appStored("info", fmt.Sprintf(`{"RequestHost":%q,"msg":%q}`, pick(r, propHosts), pick(r, propWords))))
			default:
				lines = append(lines, requestStored(pick(r, []string{"GET", "POST"}), pick(r, propStatus), pick(r, propHosts), pick(r, propPaths), pick(r, propWords)))
			}
		}
		q := LogQuery{App: "web", Since: since}
		for range r.IntN(3) {
			q.Search = append(q.Search, pick(r, propTexts))
		}
		if r.IntN(2) == 0 {
			q.TextMode = TextModeDisplay
		}
		if r.IntN(3) == 0 {
			q.Path = []string{pick(r, propPathFs)}
		}
		if r.IntN(3) == 0 {
			q.Host = []string{pick(r, propHostFs)}
		}
		if r.IntN(4) == 0 {
			q.StatusCode = []string{pick(r, []string{"5*", "404", "/2../"})}
		}
		if r.IntN(4) == 0 {
			q.Types = []string{pick(r, []string{LogTypeApp, LogTypeRequest})}
		}
		labelsAgreeWithLogs(t, storeService(storeOf(t, lines), sampleApp("web")), q, fmt.Sprintf("seed %d", seed), offered)
	}
	// The property is only as strong as the cases that offer something.
	for _, label := range discoveredLabels {
		if offered[label] < 40 {
			t.Errorf("only %d cases offered a %s value; the cases are too narrow", offered[label], label)
		}
	}
}

// A build read's platform lines are matched by the text as /logs matches
// them: a deploy is offered as a build only when one of its own build lines
// carries the term. An image deploy builds nothing, and a rollout's lines are
// app lines (w6/m1166), so neither offers one.
func TestBuildProgressBuildsNarrowByText(t *testing.T) {
	fx := newProgressInstanceFixture(t)
	bld1, bld2 := fx.bld1, fx.bld2
	for text, want := range map[string][]string{
		"abc1234":                    {bld1},
		"build queued":               {bld1},
		"NGINX:1.27":                 {},
		"your service is live":       {},
		"no platform line says this": {},
	} {
		got, err := fx.svc.LogLabelValues(context.Background(), LabelBuild, LogQuery{
			App: progressRes, Types: []string{LogTypeBuild}, Search: []string{text}, Since: fx.start, End: fx.end,
		})
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		deploys := slices.DeleteFunc(got, func(v string) bool { return v != bld1 && v != bld2 })
		slices.Sort(want)
		if !slices.Equal(deploys, want) {
			t.Errorf("text %q offered deploys %v, want %v", text, deploys, want)
		}
	}
}
