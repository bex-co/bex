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
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// value_order_test.go pins w6/m1162: Render's /logs/values lists instance,
// type and build day by day, oldest first, over the whole UTC days the window
// touches, read live on 2026-12-24 (the milestone's README): web service E's
// type answered `request`, `app`, `build` (request lines from the first day,
// app lines from the fourth, build lines from the fifth), its two instances
// of one day came sorted, a cron job's runs of one day came in the order
// they started, D and E together merged their instances day by day, and a
// one-minute window listed its whole day. statusCode reads the window.

// orderDay is the i-th UTC day of the fixture, which lies in the past.
func orderDay(i int) time.Time { return time.Date(2026, 7, 5+i, 0, 0, 0, 0, time.UTC) }

// byDayStore is a store whose label reads answer by the UTC day they read, as
// Loki's 24-hour index answers them: values[key][label][day], key being the
// read's job, Postgres, Key Value, sandbox group ("sandbox") or App. It
// records each read, and fails a day label's read that is not of one day.
type byDayStore struct {
	t      *testing.T
	mu     sync.Mutex
	values map[string]map[string]map[time.Time][]string
	reads  []storeRead
}

// storeRead is one label read a byDayStore answered.
type storeRead struct {
	label string
	q     LogQuery
}

func (s *byDayStore) read(_ context.Context, _ string, label string, q LogQuery) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads = append(s.reads, storeRead{label, q})
	if isDayLabel(label) && (!q.dayRead || !utcDay(q.Since).Equal(utcDay(q.End))) {
		s.t.Errorf("%s read %s .. %s, want a read of one UTC day", label, q.Since, q.End)
	}
	key := q.App
	switch {
	case q.job:
		key = q.appID
	case q.Database != "":
		key = q.Database
	case q.KeyValue != "":
		key = q.KeyValue
	case len(q.sandboxes) > 0:
		key = "sandbox"
	}
	return slices.Clone(s.values[key][label][utcDay(q.Since)]), nil
}

// readsOf is the reads of label ("" for any) the store answered that match
// keeps.
func (s *byDayStore) readsOf(label string, match func(LogQuery) bool) []LogQuery {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []LogQuery
	for _, r := range s.reads {
		if (label == "" || r.label == label) && match(r.q) {
			out = append(out, r.q)
		}
	}
	return out
}

func anyRead(LogQuery) bool { return true }

// orderService serves web services, a cron job and the store, all in
// tea-home, each App named by its id.
func orderService(t *testing.T, store *byDayStore, apps ...*appv1alpha1.App) *Service {
	t.Helper()
	objs := make([]client.Object, 0, len(apps))
	for _, a := range apps {
		a.Labels = map[string]string{core.LabelTenant: "tea-home"}
		objs = append(objs, a)
	}
	svc := newService(nil, objs...)
	svc.LabelValues = store.read
	return svc
}

// valuesOn reads label's values for resources over [start, end] on REST's GET
// /v1/logs/values, MCP's list_log_label_values and, for one resource,
// GraphQL's logLabelValues, by surface.
func valuesOn(t *testing.T, svc *Service, label string, resources []string, start, end time.Time, extra url.Values) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	params := url.Values{"resource": resources, "label": {label}, "startTime": {start.Format(time.RFC3339)}, "endTime": {end.Format(time.RFC3339)}}
	for k, v := range extra {
		params[k] = v
	}
	rec := serveREST(svc, http.MethodGet, "/v1/logs/values?"+params.Encode())
	var rest []string
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &rest) != nil {
		t.Fatalf("REST %s %v => %d %s", label, resources, rec.Code, rec.Body)
	}
	out["REST"] = rest

	args := map[string]any{"resource": resources, "label": label, "startTime": start.Format(time.RFC3339), "endTime": end.Format(time.RFC3339)}
	for k, v := range extra {
		args[k] = v
	}
	res, err := connectTestMCP(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_log_label_values", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("MCP %s %v: err=%v res=%+v", label, resources, err, res)
	}
	var viaMCP []string
	rendertest.DecodeMCPText(t, res, &viaMCP)
	out["MCP"] = viaMCP

	if len(resources) == 1 {
		gqlArgs := fmt.Sprintf("resource:%q, label:%q, startTime:%q, endTime:%q", resources[0], label, start.Format(time.RFC3339), end.Format(time.RFC3339))
		for k, v := range extra {
			if k == "text" {
				gqlArgs += fmt.Sprintf(", %s:%q", k, v[0])
			} else {
				gqlArgs += fmt.Sprintf(", %s:[%q]", k, v[0])
			}
		}
		out["GraphQL"] = gqlValues(t, svc, gqlArgs)
	}
	return out
}

// gqlValues is GraphQL's logLabelValues answer to args.
func gqlValues(t *testing.T, svc *Service, args string) []string {
	t.Helper()
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, v := range runQuery(t, schema, "{ logLabelValues("+args+") }")["logLabelValues"].([]any) {
		out = append(out, v.(string))
	}
	return out
}

func checkSurfaces(t *testing.T, what string, got map[string][]string, want []string) {
	t.Helper()
	for surface, values := range got {
		if !slices.Equal(values, want) {
			t.Errorf("%s on %s = %v, want %v", what, surface, values, want)
		}
	}
}

// Web service E's type: request lines from the first day, app lines from the
// fourth, build lines from the fifth, so `request`, `app`, `build`, which is
// not sorted. A value listed again on a later day keeps its first day.
func TestTypeValuesComeDayByDayOldestFirst(t *testing.T) {
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		"web": {LabelType: {
			orderDay(0): {LogTypeRequest},
			orderDay(3): {LogTypeApp, LogTypeRequest},
			orderDay(4): {LogTypeApp, LogTypeBuild, LogTypeRequest},
		}},
	}}
	svc := orderService(t, store, sampleApp("web"))
	got := valuesOn(t, svc, LabelType, []string{"web"}, orderDay(0), orderDay(4).Add(12*time.Hour), nil)
	checkSurfaces(t, "type", got, []string{LogTypeRequest, LogTypeApp, LogTypeBuild})
}

// Instances of one day come sorted by id, after every instance of the days
// before: E's two instances of its second day came in the order of their ids.
func TestInstancesOfOneDayComeSortedByID(t *testing.T) {
	pods := []string{"web-aaaaa", "web-bbbbb", "web-ccccc", "web-ddddd"}
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		"web": {LabelInstance: {
			orderDay(1): {pods[3]},
			orderDay(2): {pods[0], pods[2], pods[1]},
			orderDay(3): {pods[1], pods[3]},
		}},
	}}
	svc := orderService(t, store, sampleApp("web"))
	named := ids.ServiceInstanceIDs("web", pods)
	sameDay := []string{named[pods[0]], named[pods[1]], named[pods[2]]}
	slices.Sort(sameDay)
	want := append([]string{named[pods[3]]}, sameDay...)
	got := valuesOn(t, svc, LabelInstance, []string{"web"}, orderDay(1), orderDay(3).Add(time.Hour), nil)
	checkSurfaces(t, "instance", got, want)
}

// A cron job's runs of one day come in the order they started, not by id:
// a scheduled run's pod names its minute (scheduledRun), and a manual run's
// start is its first line's, read from the store.
func TestCronRunsOfOneDayComeInTheOrderTheyStarted(t *testing.T) {
	cron := sampleApp("nightly")
	cron.Spec.Type = appv1alpha1.TypeCronJob
	minute := func(t time.Time) string { return strconv.FormatInt(t.Unix()/60, 10) }
	day := orderDay(1)
	first, manual, last := day.Add(time.Hour), day.Add(150*time.Minute), day.Add(5*time.Hour)
	runs := []string{
		"nightly-" + minute(first) + "-qqqqq",
		"nightly-r0a1b2c3d-aaaaa", // ManualCronRunJobName's shape
		"nightly-" + minute(last) + "-kkkkk",
	}
	earlier := "nightly-" + minute(orderDay(0).Add(23*time.Hour)) + "-zzzzz"
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		"nightly": {LabelInstance: {
			orderDay(0): {earlier},
			day:         {runs[2], runs[0], runs[1]},
		}},
	}}
	svc := orderService(t, store, cron)
	reads := firstLinesFrom(svc, map[string]time.Time{runs[1]: manual.Add(3 * time.Second)})

	named := ids.ServiceInstanceIDs("nightly", append([]string{earlier}, runs...))
	want := []string{named[earlier], named[runs[0]], named[runs[1]], named[runs[2]]}
	if sorted := slices.Sorted(slices.Values(want[1:])); slices.Equal(sorted, want[1:]) {
		t.Fatalf("the fixture's run ids %v already sort in start order; pick other suffixes", want[1:])
	}
	got := valuesOn(t, svc, LabelInstance, []string{"nightly"}, orderDay(0).Add(12*time.Hour), day.Add(12*time.Hour), nil)
	checkSurfaces(t, "cron instance", got, want)

	// Only the manual run's first line was read, in a read of the day that
	// listed it.
	for _, q := range reads.all() {
		if !slices.Equal(q.Instance, []string{runs[1]}) || !utcDay(q.Since).Equal(day) || !utcDay(q.End).Equal(day) {
			t.Errorf("first-lines read %+v, want the manual run's day", q)
		}
	}
	if len(reads.all()) == 0 {
		t.Error("the manual run's first line was never read")
	}
}

// firstLinesReads records the reads a fake LogFirstLinesSource answered.
type firstLinesReads struct {
	mu    sync.Mutex
	reads []LogQuery
}

func (r *firstLinesReads) all() []LogQuery {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.reads)
}

// firstLinesFrom wires svc's FirstLines to answer each pod a read names with
// its start in starts, when that falls in the read's window, and records the
// reads.
func firstLinesFrom(svc *Service, starts map[string]time.Time) *firstLinesReads {
	reads := &firstLinesReads{}
	svc.FirstLines = func(_ context.Context, _ string, q LogQuery) (map[string]time.Time, error) {
		reads.mu.Lock()
		reads.reads = append(reads.reads, q)
		reads.mu.Unlock()
		out := map[string]time.Time{}
		for _, pod := range q.Instance {
			if at, ok := starts[pod]; ok && !at.Before(q.Since) && !at.After(q.End) {
				out[pod] = at
			}
		}
		return out, nil
	}
	return reads
}

// runPod is the name Kubernetes gives a pod of the Job job: the Job's name
// and a dash, cut to 58 characters, then a 5-character suffix.
func runPod(job, suffix string) string {
	base := job + "-"
	return base[:min(len(base), 58)] + suffix
}

// podSuffix is the i-th of distinct 5-character pod suffixes, drawn from the
// alphabet Kubernetes draws them from.
func podSuffix(i int) string {
	const alphabet = "bcdfghjklmnpqrstvwxz2456789"
	n := (i*7919 + 13) % 14348907 // 27^5; 7919 is prime to 27
	out := make([]byte, 5)
	for j := range out {
		out[j] = alphabet[n%27]
		n /= 27
	}
	return string(out)
}

// A cron job whose name is 51 characters leaves its pods no minute
// (scheduledRun), so each run's start is its first line. Its runs of a day,
// and manual runs between them, still come in the order they started: read
// for up to maxRunStartPods runs at once, rather than one read each, at most
// 128 of them in all (w6/373). Render answered an every-2-minutes cron job's
// 720 runs of a day in start order (w6/m1162).
func TestManyRunsOfALongNamedCronJobComeInTheOrderTheyStarted(t *testing.T) {
	for _, scheduled := range []int{200, 2*maxRunStartPods + 1} {
		t.Run(strconv.Itoa(scheduled), func(t *testing.T) {
			name := "nightly-" + strings.Repeat("x", 43)
			if len(appv1alpha1.CronJobName(name)) != 51 {
				t.Fatalf("CronJob name %q is not 51 characters", appv1alpha1.CronJobName(name))
			}
			cron := sampleApp(name)
			cron.Spec.Type = appv1alpha1.TypeCronJob
			day := orderDay(1)
			var inOrder []string
			starts := map[string]time.Time{}
			run := func(job string, at time.Time) {
				pod := runPod(job, podSuffix(len(inOrder)))
				if _, ok := scheduledRun(appv1alpha1.CronJobName(name), pod); ok {
					t.Fatalf("pod %q names its minute", pod)
				}
				inOrder = append(inOrder, pod)
				starts[pod] = at
			}
			for i := range scheduled {
				at := day.Add(time.Duration(2*i)*time.Minute + time.Duration(3+i%5)*time.Second)
				run(fmt.Sprintf("%s-%d", appv1alpha1.CronJobName(name), at.Unix()/60), at)
				if i%70 == 35 { // a manual run between two scheduled ones
					run(appv1alpha1.ManualCronRunJobName(name, at.Format(time.RFC3339)), at.Add(time.Minute))
				}
			}
			listed := slices.Clone(inOrder)
			slices.Reverse(listed)
			store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
				name: {LabelInstance: {day: listed}},
			}}
			svc := orderService(t, store, cron)
			reads := firstLinesFrom(svc, starts)

			named := ids.ServiceInstanceIDs(name, inOrder)
			want := make([]string, len(inOrder))
			for i, pod := range inOrder {
				want[i] = named[pod]
			}
			if slices.IsSorted(want) {
				t.Fatal("the runs' ids already sort in start order")
			}
			got := valuesOn(t, svc, LabelInstance, []string{name}, day.Add(12*time.Hour), day.Add(13*time.Hour), nil)
			checkSurfaces(t, "cron instance", got, want)

			// Each surface read the day's runs in reads of up to
			// maxRunStartPods, each run once.
			surfaces := len(got)
			perSurface := (len(inOrder) + maxRunStartPods - 1) / maxRunStartPods
			read := map[string]int{}
			for _, q := range reads.all() {
				if len(q.Instance) > maxRunStartPods || !utcDay(q.Since).Equal(day) || !utcDay(q.End).Equal(day) {
					t.Errorf("a first-lines read of %d runs over %s .. %s, want up to %d runs of the day", len(q.Instance), q.Since, q.End, maxRunStartPods)
				}
				for _, pod := range q.Instance {
					read[pod]++
				}
			}
			if n := len(reads.all()); n != surfaces*perSurface {
				t.Errorf("%d first-lines reads, want %d on each of %d surfaces", n, perSurface, surfaces)
			}
			for _, pod := range inOrder {
				if read[pod] != surfaces {
					t.Errorf("run %s read %d times, want once on each of %d surfaces", pod, read[pod], surfaces)
				}
			}
		})
	}
}

// scheduledRun reads a run's minute from its pod's name where Kubernetes left
// it whole, and from nothing else.
func TestScheduledRunReadsTheMinuteThePodNameCarries(t *testing.T) {
	at := time.Date(2026, 12, 19, 18, 42, 0, 0, time.UTC)
	minutes := strconv.FormatInt(at.Unix()/60, 10)
	name48 := strings.Repeat("c", 48)
	name49 := strings.Repeat("c", 49)
	name50 := strings.Repeat("c", 50)
	for _, tc := range []struct {
		cronJob, pod string
		ok           bool
	}{
		{"nightly", "nightly-" + minutes + "-x7k2p", true},
		{name48, name48 + "-" + minutes + "-x7k2p", true},
		{name49, name49 + "-" + minutes + "x7k2p", true},          // the 58-character cut drops the dash
		{name50, name50 + "-" + minutes[:7] + "x7k2p", false},     // and then a digit
		{"nightly", "nightly-r0a1b2c3d-x7k2p", false},             // a manual run
		{"nightly", "nightly-" + minutes + "-x7k2p-extra", false}, // not a run's pod
		{"nightly", "other-" + minutes + "-x7k2p", false},         // another cron job's
		{"nightly", "nightly-" + minutes[:7] + "2-x7k2", false},   // a suffix short of five
		{"nightly-2", "nightly-" + minutes + "-x7k2p", false},     // a prefix of the name
		{"nightly", "nightly-12345678x7k2p", false},               // no dash for a short name
		{"nightly", "nightly-" + minutes, false},                  // the bare Job name
	} {
		got, ok := scheduledRun(tc.cronJob, tc.pod)
		if ok != tc.ok || (ok && !got.Equal(at)) {
			t.Errorf("scheduledRun(%q, %q) = %s, %t; want %s, %t", tc.cronJob, tc.pod, got, ok, at, tc.ok)
		}
	}
}

// Two services read together list each day's instances across both, sorted,
// before the next day's, whatever order they are named in, as Render's D and
// E did: D's of the first and second days, E's of the fourth, E's two of the
// fifth sorted, E's of the sixth, D's of the seventh and E's of the eighth.
// Their type lists the first day's union, sorted.
func TestResourcesMergeTheirValuesDayByDay(t *testing.T) {
	d, e := sampleApp("svc-d"), sampleApp("svc-e")
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		"svc-d": {
			LabelInstance: {orderDay(0): {"d-1"}, orderDay(1): {"d-1", "d-2"}, orderDay(6): {"d-3"}},
			LabelType:     {orderDay(0): {LogTypeRequest, LogTypeBuild, LogTypeApp}, orderDay(2): {LogTypeApp, LogTypeRequest}},
		},
		"svc-e": {
			LabelInstance: {orderDay(3): {"e-1"}, orderDay(4): {"e-3", "e-2"}, orderDay(5): {"e-4"}, orderDay(7): {"e-5"}},
			LabelType:     {orderDay(0): {LogTypeRequest}, orderDay(3): {LogTypeApp, LogTypeRequest}, orderDay(4): {LogTypeBuild}},
		},
	}}
	svc := orderService(t, store, d, e)
	svc.Projects = &fakeProject{workspace: "tea-home", resources: []savedsearch.Resource{
		{ID: "svc-e", Name: "svc-e", Type: appv1alpha1.TypeWebService},
		{ID: "svc-d", Name: "svc-d", Type: appv1alpha1.TypeWebService},
	}}
	inD := ids.ServiceInstanceIDs("svc-d", []string{"d-1", "d-2", "d-3"})
	inE := ids.ServiceInstanceIDs("svc-e", []string{"e-1", "e-2", "e-3", "e-4", "e-5"})
	fifth := []string{inE["e-2"], inE["e-3"]}
	slices.Sort(fifth)
	wantInstances := []string{inD["d-1"], inD["d-2"], inE["e-1"], fifth[0], fifth[1], inE["e-4"], inD["d-3"], inE["e-5"]}
	wantTypes := []string{LogTypeApp, LogTypeBuild, LogTypeRequest}

	start, end := orderDay(0), orderDay(7).Add(time.Hour)
	for _, resources := range [][]string{{"svc-d", "svc-e"}, {"svc-e", "svc-d"}} {
		checkSurfaces(t, fmt.Sprintf("instance of %v", resources), valuesOn(t, svc, LabelInstance, resources, start, end, nil), wantInstances)
		checkSurfaces(t, fmt.Sprintf("type of %v", resources), valuesOn(t, svc, LabelType, resources, start, end, nil), wantTypes)
	}
	window := fmt.Sprintf("startTime:%q, endTime:%q", start.Format(time.RFC3339), end.Format(time.RFC3339))
	for _, scope := range []string{`project:"prj-observed"`, `project:"prj-observed", filterDocument:{version:1, filters:[]}`} {
		if got := gqlValues(t, svc, scope+`, label:"instance", `+window); !slices.Equal(got, wantInstances) {
			t.Errorf("GraphQL %s instance = %v, want %v", scope, got, wantInstances)
		}
		if got := gqlValues(t, svc, scope+`, label:"type", `+window); !slices.Equal(got, wantTypes) {
			t.Errorf("GraphQL %s type = %v, want %v", scope, got, wantTypes)
		}
	}
}

// A window shorter than a day lists the values of its whole UTC day for
// instance, type and build, as cron job A's 10-minute window listed its day's
// every run; statusCode reads the window's own lines.
func TestASubDayWindowListsItsWholeDay(t *testing.T) {
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		"web": {
			LabelType:       {orderDay(2): {LogTypeApp, LogTypeRequest}},
			LabelInstance:   {orderDay(2): {"web-1"}},
			LabelStatusCode: {orderDay(2): {"200"}},
		},
	}}
	svc := orderService(t, store, sampleApp("web"))
	start, end := orderDay(2).Add(12*time.Hour), orderDay(2).Add(12*time.Hour+10*time.Minute)
	for _, label := range []string{LabelType, LabelInstance, LabelStatusCode} {
		got := valuesOn(t, svc, label, []string{"web"}, start, end, nil)
		for surface, values := range got {
			if len(values) == 0 {
				t.Errorf("%s on %s = [], want its day's", label, surface)
			}
		}
		reads := store.readsOf(label, anyRead)
		if len(reads) == 0 {
			t.Errorf("%s was never read", label)
		}
		for _, q := range reads {
			whole := q.dayRead && q.Since.Equal(orderDay(2)) && q.End.Equal(dayEnd(orderDay(2)))
			own := !q.dayRead && q.Since.Equal(start) && q.End.Equal(end)
			if label == LabelStatusCode && !own || label != LabelStatusCode && !whole {
				t.Errorf("a read of %s over %s .. %s (dayRead %t), want the whole day for a day label and the window for statusCode", label, q.Since, q.End, q.dayRead)
			}
		}
	}
}

// list_log_label_values' text holds for all six labels in a window shorter
// than a day (w34-routine/645): it promises a line in the window for each
// value of host and statusCode, and says list_logs can return none for one of
// instance and type, where an agent was told a line carries every value and
// named instances that had stopped before the window.
func TestMCPLabelValuesTextHoldsInASubDayWindow(t *testing.T) {
	const service = "srv-c185th5c2rvvnhbfiltg" // the instance filter takes a public id
	start := orderDay(2).Add(12 * time.Hour)
	end := start.Add(16 * time.Second)
	at := func(l storedLine, when time.Time) fakeStream {
		l.labels["app"] = service
		return fakeStream{labels: l.labels, stamps: []int64{when.UnixNano()}, text: func(int64) string { return l.message }}
	}
	stopped, running := appStored("info", "up"), appStored("info", "up")
	stopped.labels["pod"], running.labels["pod"] = "web-1", "web-2"
	build := storedLine{labels: map[string]string{"namespace": "default", "type": LogTypeBuild, "pod": buildPod(1, "aaaaa")}, message: "built"}
	before, during := start.Add(-time.Hour), start.Add(time.Second)
	cs := connectTestMCP(t, storeService(newFrontendLoki(t,
		at(build, before), at(stopped, before), at(requestStored("POST", "500", "old.example.org", "/", "curl/8.5"), before),
		at(running, during), at(requestStored("GET", "200", "web.onbex.co", "/", "curl/8.5"), during),
	), sampleApp(service)))
	read := func(tool, filter string, value any, out any) {
		t.Helper()
		args := windowMap(map[string]any{"resource": []string{service}, filter: value}, start.Format(time.RFC3339), end.Format(time.RFC3339))
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			t.Fatalf("%s %s=%v: %s", tool, filter, value, rendertest.MCPText(t, res))
		}
		rendertest.DecodeMCPText(t, res, out)
	}

	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(tools.Tools, func(tool *mcp.Tool) bool { return tool.Name == "list_log_label_values" })
	text := tools.Tools[i].Description
	const promise = "a value is listed when a line list_logs returns for the same filters carries it"
	if n := strings.Count(text, promise); n != 1 {
		t.Errorf("the text promises a line for each value %d times, want once, for host and statusCode: %q", n, text)
	}
	for _, c := range []struct {
		labels   []string
		says     string
		lineless bool // a value listed has no line in the window
	}{
		{[]string{LabelHost, LabelStatusCode}, "For host and statusCode so does the time range: " + promise, false},
		{[]string{LabelInstance, LabelType}, "instance and type list the values of every whole UTC day the time range touches, oldest day first, so in a shorter range list_logs can return no line for a value listed here", true},
		{[]string{LabelLevel, LabelMethod}, "level and method list every value they can take", true},
	} {
		if !strings.Contains(text, c.says) {
			t.Errorf("the text = %q, want it to say %q", text, c.says)
		}
		for _, label := range c.labels {
			var values, lineless []string
			read("list_log_label_values", "label", label, &values)
			for _, v := range values {
				var page renderLogList
				if read("list_logs", label, []string{v}, &page); len(page.Logs) == 0 {
					lineless = append(lineless, v)
				}
			}
			if len(values) == len(lineless) || (len(lineless) > 0) != c.lineless {
				t.Errorf("%s lists %v, of which %v have no line in the window; want one with a line, and one without: %t", label, values, lineless, c.lineless)
			}
		}
	}
}

// A day widened before the App's creation reads from its creation, and one
// before BEX_MAX_QUERY_HOURS's floor from that floor: the store is never
// asked for lines older than a read may return.
func TestAWidenedDayReadsFromItsFloor(t *testing.T) {
	f := newFakeLoki(`{"status":"success","data":["app"]}`)
	defer f.srv.Close()
	app := sampleApp("web")
	created := orderDay(2).Add(6 * time.Hour)
	app.CreationTimestamp = metav1.NewTime(created)
	svc := newService(nil, app)
	svc.LabelValues = NewLokiLabelValuesSource(f.srv.URL, f.srv.Client())
	start, end := orderDay(2).Add(12*time.Hour), orderDay(2).Add(12*time.Hour+10*time.Minute)
	if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource=web&label=type&startTime="+start.Format(time.RFC3339)+"&endTime="+end.Format(time.RFC3339)); rec.Code != http.StatusOK {
		t.Fatalf("values = %d %s", rec.Code, rec.Body)
	}
	if from, to := lokiWindow(t, f); !from.Equal(created) || !to.Equal(dayEnd(orderDay(2)).Add(time.Nanosecond)) {
		t.Errorf("store read %s .. %s, want from the App's creation %s to the day's end", from.UTC(), to.UTC(), created)
	}

	// A floor that lies inside the first day.
	f.resetReads()
	svc.MaxQueryHours = 24
	now := time.Now()
	if rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource=web&label=type&startTime="+now.Add(-20*time.Hour).UTC().Format(time.RFC3339)); rec.Code != http.StatusOK {
		t.Fatalf("values = %d %s", rec.Code, rec.Body)
	}
	if from, _ := lokiWindow(t, f); from.Before(now.Add(-24*time.Hour - time.Second)) {
		t.Errorf("store read from %s, want no earlier than BEX_MAX_QUERY_HOURS's 24 hours", from.UTC())
	}

	// The plan's floor is taken over the widened day: a start inside the
	// shortest retention whose day begins before it reaches past it.
	q := LogQuery{Since: now.Add(-core.ShortestLogRetention() + time.Minute), byDay: true}
	if utcDay(q.Since).Before(now.Add(-core.ShortestLogRetention())) && !q.mayReachPastFloor(now, true) {
		t.Error("a day read whose first day begins past the shortest retention does not take the plan's floor")
	}
}

// A read narrowed by a line filter orders the values of the lines it samples
// by their days: request lines on an earlier day than app lines answer
// `request` before `app`, from the one sample, never a read per day.
func TestALineFilteredReadOrdersItsSampleByDay(t *testing.T) {
	store := &byDayStore{t: t}
	svc := orderService(t, store, sampleApp("web"))
	svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		if q.Limit != lokiValuesSample || q.Direction != DirectionBackward {
			t.Errorf("sample read limit %d %s, want the newest %d", q.Limit, q.Direction, lokiValuesSample)
		}
		return []LogEntry{
			{Timestamp: orderDay(1).Add(time.Hour).Format(time.RFC3339Nano), Message: "boom request", Labels: map[string]string{LabelType: LogTypeRequest}},
			{Timestamp: orderDay(3).Add(time.Hour).Format(time.RFC3339Nano), Message: "boom app", Labels: map[string]string{LabelType: LogTypeApp, LabelInstance: "web-1"}},
			{Timestamp: orderDay(3).Add(2 * time.Hour).Format(time.RFC3339Nano), Message: "boom app", Labels: map[string]string{LabelType: LogTypeApp, LabelInstance: "web-1"}},
		}, nil
	}
	got := valuesOn(t, svc, LabelType, []string{"web"}, orderDay(0), orderDay(4), url.Values{"text": {"boom"}})
	checkSurfaces(t, "text-filtered type", got, []string{LogTypeRequest, LogTypeApp})
	if reads := store.readsOf(LabelType, anyRead); len(reads) > 0 {
		t.Errorf("the index was read %d times for a line-filtered discovery, want the sample alone", len(reads))
	}
}

// A one-off job's, a Postgres's and a sandbox group's values come day by day
// too, each read one UTC day at a time. A Key Value's lines carry neither an
// instance nor a type a read names, and a job's no instance, so neither lists
// one or reads a day for it (w6/365, w6/374).
func TestJobDatastoreAndSandboxValuesComeDayByDay(t *testing.T) {
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		jobLogID: {
			LabelInstance: {orderDay(1): {"web-job-zzzzz"}, orderDay(2): {"web-job-aaaaa", "web-job-zzzzz"}},
			LabelType:     {orderDay(1): {LogTypeApp}, orderDay(2): {LogTypeApp}},
		},
		keyValueID: {LabelInstance: {orderDay(1): {keyValueID + "-1"}, orderDay(2): {keyValueID + "-0"}}},
		postgresID: {LabelType: {orderDay(1): {legacyPostgresType}, orderDay(2): {LogTypeApp}}},
		"sandbox":  {LabelType: {orderDay(2): {LogTypeSandbox}}},
	}}
	svc, _ := newMixedResourceService()
	svc.LabelValues = store.read
	start, end := orderDay(1).Add(time.Hour), orderDay(2).Add(time.Hour)

	checkSurfaces(t, "Key Value instance", valuesOn(t, svc, LabelInstance, []string{keyValueID}, start, end, nil), []string{})
	if reads := store.readsOf("", func(q LogQuery) bool { return q.KeyValue == keyValueID }); len(reads) > 0 {
		t.Errorf("a Key Value's instance was read from the store %d times, want none", len(reads))
	}
	checkSurfaces(t, "Postgres type", valuesOn(t, svc, LabelType, []string{postgresID}, start, end, nil), []string{LogTypeApp})

	var reads []LogQuery
	jobs := jobLogsService(&reads)
	jobs.LabelValues = store.read
	checkSurfaces(t, "job instance", valuesOn(t, jobs, LabelInstance, []string{jobLogID}, start, end, nil), []string{})
	if reads := store.readsOf(LabelInstance, func(q LogQuery) bool { return q.job }); len(reads) > 0 {
		t.Errorf("a job's instance was read from the store %d times, want none", len(reads))
	}
	checkSurfaces(t, "job type", valuesOn(t, jobs, LabelType, []string{jobLogID}, start, end, nil), []string{LogTypeApp})

	selected := "sbx-d4b2c0j5lhkc73a10001"
	sandboxes := &Service{
		Base:        &core.Base{Client: fakeClientWith(), Namespace: "default"},
		LabelValues: store.read,
		Sandboxes:   &scriptedSandboxes{workspace: "tea-m1162", visible: []string{selected}},
	}
	checkSurfaces(t, "sandbox group type", valuesOn(t, sandboxes, LabelType, []string{sbxGroup}, start, end, url.Values{"sandbox": {selected}}), []string{LogTypeSandbox})
	for _, key := range []string{postgresID, jobLogID, "sandbox"} {
		days := map[time.Time]bool{}
		for _, q := range store.readsOf("", func(q LogQuery) bool {
			return q.dayRead && (q.KeyValue == key || q.Database == key || (q.job && q.appID == key) || (key == "sandbox" && len(q.sandboxes) > 0))
		}) {
			days[utcDay(q.Since)] = true
		}
		if !days[orderDay(1)] || !days[orderDay(2)] {
			t.Errorf("%s was read on days %v, want each day of its window", key, days)
		}
	}
}

// The instances found on several days are named together, so two pods whose
// 5-character ids collide stay apart though they first log on different
// days, as a page holding both names them.
func TestInstancesAreNamedOverTheWholeAnswer(t *testing.T) {
	a, b := collidingPods(t, "web")
	store := &byDayStore{t: t, values: map[string]map[string]map[time.Time][]string{
		"web": {LabelInstance: {orderDay(1): {b}, orderDay(2): {a}}},
	}}
	svc := orderService(t, store, sampleApp("web"))
	named := ids.ServiceInstanceIDs("web", []string{a, b})
	got := valuesOn(t, svc, LabelInstance, []string{"web"}, orderDay(1), orderDay(2).Add(time.Hour), nil)
	checkSurfaces(t, "colliding instances", got, []string{named[b], named[a]})
}

// collidingPods finds two pod names of resource whose 5-character instance
// ids are the same.
func collidingPods(t *testing.T, resource string) (string, string) {
	t.Helper()
	seen := map[string]string{}
	for i := range 1 << 22 {
		pod := fmt.Sprintf("%s-%d", resource, i)
		id := ids.ServiceInstanceID(resource, pod)
		if other, ok := seen[id]; ok {
			return other, pod
		}
		seen[id] = pod
	}
	t.Fatal("no two pods share a 5-character id")
	return "", ""
}

// The reads of a long window: one per UTC day, the oldest beyond
// maxValueDays read as one.
func TestDayQueriesReadEachDayOnce(t *testing.T) {
	now := time.Now()
	q := LogQuery{Since: orderDay(0).Add(13 * time.Hour), End: orderDay(2).Add(time.Hour)}
	reads := dayQueries(q, now)
	if len(reads) != 3 {
		t.Fatalf("%d reads, want 3", len(reads))
	}
	for i, dq := range reads {
		wantSince := orderDay(i)
		if i == 0 {
			wantSince = q.Since
		}
		if !dq.Since.Equal(wantSince) || !dq.End.Equal(dayEnd(orderDay(i))) || !dq.dayRead {
			t.Errorf("read %d = %s .. %s (dayRead %t), want %s .. %s", i, dq.Since, dq.End, dq.dayRead, wantSince, dayEnd(orderDay(i)))
		}
	}

	long := LogQuery{Since: orderDay(0), End: orderDay(39)}
	reads = dayQueries(long, now)
	if len(reads) != maxValueDays || !reads[0].Since.Equal(orderDay(0)) || !reads[0].End.Equal(dayEnd(orderDay(39-maxValueDays+1))) {
		t.Errorf("a 40-day window read %d times from %s .. %s, want %d reads, the first from the window's start", len(reads), reads[0].Since, reads[0].End, maxValueDays)
	}
	if got := dayQueries(LogQuery{Since: now.Add(time.Hour), End: now.Add(2 * time.Hour)}, now); len(got) != 0 {
		t.Errorf("a window that has not begun read %d days, want none", len(got))
	}
}

// A day's read lists the streams with a line on that day whatever the hour
// it runs at (w6/m1162), the clock injected: the ingesters' window reaches
// back over yesterday until 03:00 UTC, and the ingesters hold both
// yesterday's late streams no index lists yet and today's. Cutting
// yesterday's read to the index alone missed the late ones (CI run
// 51689683865, 00:05 UTC).
func TestADaysReadListsItsOwnStreamsAtEveryHour(t *testing.T) {
	yesterday, today := orderDay(1), orderDay(2)
	early := podStream("web-early", yesterday.Add(10*time.Hour).UnixNano())
	late := podStream("web-late", yesterday.Add(23*time.Hour+50*time.Minute).UnixNano())
	late.indexedAt = yesterday.Add(25*time.Hour + 50*time.Minute) // max_chunk_age after its line
	fresh := podStream("web-today", today.Add(time.Minute).UnixNano())
	fresh.indexedAt = today.Add(2*time.Hour + time.Minute)
	f := newFrontendLoki(t, early, late, fresh)
	read := func(since, now time.Time, day int) []string {
		t.Helper()
		f.mu.Lock()
		f.now = now
		f.mu.Unlock()
		reads := dayQueries(LogQuery{App: "web", Since: since, End: dayEnd(today)}, now)
		got, err := lokiLabelValues(context.Background(), f.srv.Client(), f.srv.URL, nil, "default", LabelInstance, reads[day], now)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, tc := range []struct {
		name  string
		since time.Time
		now   time.Time
		want  []string
	}{
		{"five minutes after midnight", yesterday, today.Add(5 * time.Minute), []string{"web-early", "web-late"}},
		{"an hour after midnight", yesterday, today.Add(time.Hour), []string{"web-early", "web-late"}},
		{"a minute before 03:00", yesterday, today.Add(3*time.Hour - time.Minute), []string{"web-early", "web-late"}},
		{"a minute after 03:00", yesterday, today.Add(3*time.Hour + time.Minute), []string{"web-early", "web-late"}},
		{"midday", yesterday, today.Add(12 * time.Hour), []string{"web-early", "web-late"}},
		{"an App made late yesterday", yesterday.Add(23 * time.Hour), today.Add(5 * time.Minute), []string{"web-late"}},
	} {
		if got := read(tc.since, tc.now, 0); !slices.Equal(got, tc.want) {
			t.Errorf("%s: yesterday lists %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := read(yesterday, today.Add(5*time.Minute), 1); !slices.Contains(got, "web-today") {
		t.Errorf("five minutes after midnight, today lists %v, want web-today among them", got)
	}
}

// On the pinned Loki (BEX_TEST_LOKI_URL), a cron job's runs come in the order
// they started through the store's own reads: two scheduled runs by the
// minute their pods name, and a manual run between them by its first line,
// read back from the store.
func TestCronRunOrderOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	now := time.Now()
	if into := now.Sub(utcDay(now)); into < 20*time.Second {
		time.Sleep(20*time.Second - into) // keep every line on today
		now = time.Now()
	}
	name := fmt.Sprintf("m1162-%d", now.UnixNano())
	cron := sampleApp(name)
	cron.Spec.Type = appv1alpha1.TypeCronJob
	minute := func(t time.Time) string { return strconv.FormatInt(t.Unix()/60, 10) }
	var runs, want []string
	for i := 0; ; i++ {
		runs = []string{
			fmt.Sprintf("%s-%s-a%04d", name, minute(utcDay(now)), i),
			fmt.Sprintf("%s-r0a1b2c3d-b%04d", name, i),
			fmt.Sprintf("%s-%s-c%04d", name, minute(now.Add(time.Minute)), i),
		}
		named := ids.ServiceInstanceIDs(name, runs)
		want = []string{named[runs[0]], named[runs[1]], named[runs[2]]}
		if !slices.IsSorted(want) {
			break
		}
	}
	line := func(pod string, at time.Time) lokiPushLine {
		return lokiPushLine{labels: map[string]string{"namespace": "default", "app": name, "container": "app", "pod": pod, "type": LogTypeApp, "level": "info"}, at: at, line: "run " + pod}
	}
	lokiPush(t, base, line(runs[0], now.Add(-10*time.Second)), line(runs[1], now.Add(-8*time.Second)), line(runs[2], now.Add(-6*time.Second)))

	checkPinnedRunOrder(t, base, cron, now, want)
}

// checkPinnedRunOrder asks REST's /v1/logs/values for cron's instances since
// an hour before now, or since today began, served from the pinned Loki at
// base, until it answers want. A read that reaches into yesterday before 03:00
// UTC looks for a line there of every run it is listed (lokiDayValues): 203
// reads for the test below, which pass the search's deadline on a busy machine.
func checkPinnedRunOrder(t *testing.T, base string, cron *appv1alpha1.App, now time.Time, want []string) {
	t.Helper()
	svc := newService(nil, cron)
	svc.History = NewLokiSource(base, nil)
	svc.LabelValues = NewLokiLabelValuesSource(base, nil)
	svc.FirstLines = NewLokiFirstLinesSource(base, nil)
	since := now.Add(-time.Hour)
	if today := utcDay(now); since.Before(today) {
		since = today
	}
	var got []string
	// The store indexes pushed lines within a moment; ask until they are in.
	for range 50 {
		rec := serveREST(svc, http.MethodGet, "/v1/logs/values?resource="+cron.Name+"&label=instance&startTime="+url.QueryEscape(since.UTC().Format(time.RFC3339)))
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("values = %d %s", rec.Code, rec.Body)
		}
		if slices.Equal(got, want) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("cron instances = %v, want the runs in start order %v", got, want)
}

// On the pinned Loki, the 200 runs of a cron job whose 51-character name
// leaves its pods no minute, and manual runs between them, come in the order
// they started: each run's first line, read for all of them in one metric
// query (NewLokiFirstLinesSource, w6/373).
func TestManyRunsOfALongNamedCronJobOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	now := time.Now()
	if into := now.Sub(utcDay(now)); into < 20*time.Second {
		time.Sleep(20*time.Second - into) // keep every line on today
		now = time.Now()
	}
	name := fmt.Sprintf("w6-373-%d", now.UnixNano())
	name += "-" + strings.Repeat("x", 51-len(name)-1)
	cron := sampleApp(name)
	cron.Spec.Type = appv1alpha1.TypeCronJob
	var runs []string
	var lines []lokiPushLine
	line := func(pod, level string, at time.Time) lokiPushLine {
		return lokiPushLine{labels: map[string]string{"namespace": "default", "app": name, "container": "app", "pod": pod, "type": LogTypeApp, "level": level}, at: at, line: "run " + pod}
	}
	run := func(job string) {
		at := now.Add(-10*time.Second + time.Duration(len(runs))*40*time.Millisecond)
		pod := runPod(job, podSuffix(len(runs)))
		runs = append(runs, pod)
		// Its later line in a stream of its own comes first.
		lines = append(lines, line(pod, "error", at.Add(20*time.Millisecond)), line(pod, "info", at))
	}
	for i := range 200 {
		run(fmt.Sprintf("%s-%d", name, now.Add(time.Duration(i-200)*time.Minute).Unix()/60))
		if i%70 == 35 {
			run(appv1alpha1.ManualCronRunJobName(name, strconv.Itoa(i)))
		}
	}
	named := ids.ServiceInstanceIDs(name, runs)
	want := make([]string, len(runs))
	for i, pod := range runs {
		want[i] = named[pod]
	}
	if slices.IsSorted(want) {
		t.Fatal("the runs' ids already sort in start order")
	}
	lokiPush(t, base, lines...)
	checkPinnedRunOrder(t, base, cron, now, want)
}

// On the pinned Loki, a first-lines read covers its window from its start to
// less than a millisecond past its end, each pod's earliest line there
// answered to the millisecond, whatever stream of the pod holds it.
func TestFirstLinesReadTheirWindowOnThePinnedLoki(t *testing.T) {
	base := os.Getenv("BEX_TEST_LOKI_URL")
	if base == "" {
		testenv.Skip(t, "BEX_TEST_LOKI_URL not set")
	}
	base = strings.TrimRight(base, "/")
	name := fmt.Sprintf("w6-373-window-%d", time.Now().UnixNano())
	start := time.Now().Add(-time.Minute).Truncate(time.Millisecond)
	end := start.Add(30 * time.Second)
	line := func(pod, level string, at time.Time) lokiPushLine {
		return lokiPushLine{labels: map[string]string{"namespace": "default", "app": name, "container": "app", "pod": pod, "type": LogTypeApp, "level": level}, at: at, line: "line of " + pod}
	}
	lokiPush(t, base,
		line("early", "info", start.Add(-time.Millisecond)), line("early", "error", start), line("early", "info", start.Add(time.Second)),
		line("middle", "info", start.Add(10*time.Second+123456789)), line("middle", "error", start.Add(11*time.Second)),
		line("last", "info", end),
		line("after", "info", end.Add(time.Millisecond)),
		line("unnamed", "info", start.Add(time.Second)),
	)
	read := NewLokiFirstLinesSource(base, nil)
	q := LogQuery{App: name, Since: start, End: end, Instance: []string{"early", "middle", "last", "after"}}
	want := map[string]time.Time{"early": start, "middle": start.Add(10*time.Second + 123*time.Millisecond), "last": end}
	var got map[string]time.Time
	for range 50 {
		var err error
		if got, err = read(context.Background(), "default", q); err != nil {
			t.Fatal(err)
		}
		if len(got) == len(want) && !slices.ContainsFunc(slices.Collect(maps.Keys(want)), func(pod string) bool { return !got[pod].Equal(want[pod]) }) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("first lines = %v, want %v", got, want)
}
