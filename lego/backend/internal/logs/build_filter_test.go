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
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m442: Render's 2026-11-16 contract filters logs by build and labels a
// build line with its build. A service build is named by its deploy's `bld-`
// id (store.DeployBuildID, w6/m1167), and its lines are its deploy's platform
// lines and its build Job's pod.

// buildPod is a pod of the build Job generation gen of the App web ran.
func buildPod(gen int64, suffix string) string {
	return appv1alpha1.BuildJobName("web", appv1alpha1.BuildRevision(gen)) + "-" + suffix
}

// kpackPod is a buildpack build's pod, named for its Image, not a build Job.
const kpackPod = "web-image-build-1-build-pod"

// buildStore is a store holding one line from each of scopeRows' build Jobs
// and a kpack pod, inside scopeRead's window. It selects pods as the store's
// selector would (keepPod), and records the query it was given.
func buildStore(got *LogQuery) LogHistorySource {
	lines := map[string]string{
		buildPod(5, "aaaaa"): "#5 building the second",
		buildPod(4, "bbbbb"): "#4 building the first",
		buildPod(3, "ccccc"): "#3 building the old one",
		kpackPod:             "buildpack detect",
	}
	return func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
		*got = q
		var out []LogEntry
		at := scopeBase
		for _, pod := range slices.Sorted(maps.Keys(lines)) {
			at = at.Add(time.Millisecond)
			if !q.keepPod(pod) {
				continue
			}
			out = append(out, LogEntry{Timestamp: at.Format(time.RFC3339Nano), Message: lines[pod],
				Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: pod, "service": "web"}})
		}
		return out, nil
	}
}

func buildFilterService(got *LogQuery) *Service {
	svc := scopeService(scopeRows(), nil)
	svc.History = buildStore(got)
	return svc
}

func filteredRead(t *testing.T, svc *Service, q LogQuery) []LogEntry {
	t.Helper()
	q.App = "web"
	q.Since, q.End = scopeBase.Add(-time.Minute), scopeBase.Add(time.Minute)
	entries, err := svc.QueryLogs(context.Background(), q)
	if err != nil {
		t.Fatalf("QueryLogs(%+v): %v", q, err)
	}
	return entries
}

// builds is each line's build, by message.
func builds(entries []LogEntry) map[string]string {
	out := map[string]string{}
	for _, e := range entries {
		out[e.Message] = e.Labels[LabelBuild]
	}
	return out
}

func TestABuildFilterKeepsOnlyThatBuildsLines(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)

	entries := filteredRead(t, svc, LogQuery{Build: []string{bldSecond}})
	if len(entries) == 0 {
		t.Fatal("the build's read is empty")
	}
	for message, build := range builds(entries) {
		if build != bldSecond {
			t.Errorf("line %q carries build %q, want only %s's lines", message, build, bldSecond)
		}
	}
	if !slices.ContainsFunc(entries, func(e LogEntry) bool { return e.Message == "#5 building the second" }) {
		t.Errorf("the build's own pod line is missing: %v", builds(entries))
	}
	// Absent a type, the filter reads build lines alone, and the store is
	// asked for the build's own Job.
	if !slices.Equal(got.Types, []string{LogTypeBuild}) {
		t.Errorf("store read types = %v, want [build]", got.Types)
	}
	if selector := lokiSelectorFor("default", got); !strings.Contains(selector, `pod=~"^(bld-web-gen-5)-[^-]+$"`) {
		t.Errorf("selector %s does not select the build's Job", selector)
	}
	// The deploy's own id names no build, as on Render, where build=<dep- id>
	// answers an empty page (read live 2026-12-24, w6/m1167).
	if entries := filteredRead(t, svc, LogQuery{Build: []string{depSecond}}); len(entries) != 0 {
		t.Errorf("build=%s read %v, want nothing: a deploy's id is not its build's", depSecond, builds(entries))
	}
}

func TestTwoBuildsReadTheirUnion(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)

	entries := filteredRead(t, svc, LogQuery{Types: []string{LogTypeBuild}, Build: []string{bldSecond, bldOld}})
	seen := map[string]bool{}
	for _, build := range builds(entries) {
		seen[build] = true
	}
	if !seen[bldSecond] || !seen[bldOld] || len(seen) != 2 {
		t.Fatalf("builds read = %v, want %s and %s only", builds(entries), bldSecond, bldOld)
	}
	if !slices.Equal(got.includeJobs, []string{appv1alpha1.BuildJobName("web", "gen-3"), appv1alpha1.BuildJobName("web", "gen-5")}) {
		t.Errorf("included Jobs = %v", got.includeJobs)
	}
}

// An unknown build is an empty page, as any other filter matching nothing is,
// and the store is never asked for every pod.
func TestAnUnknownBuildIsAnEmptyPage(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)

	if entries := filteredRead(t, svc, LogQuery{Build: []string{"dep-nope"}}); len(entries) != 0 {
		t.Fatalf("an unknown build read %v, want nothing", builds(entries))
	}
	if selector := lokiSelectorFor("default", got); !strings.Contains(selector, `pod="`+noSuchInstance+`"`) {
		t.Errorf("an unknown build's selector %s can select a real pod", selector)
	}
}

// Only build lines carry a build: a filter beside types that read none of
// them answers nothing, without reading the store.
func TestABuildFilterOverOtherTypesReadsNothing(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)

	for _, types := range [][]string{{LogTypeApp}, {LogTypeRequest}, {LogTypeApp, LogTypeRequest}, {LogTypePreDeploy}} {
		got = LogQuery{}
		if entries := filteredRead(t, svc, LogQuery{Types: types, Build: []string{bldSecond}}); len(entries) != 0 {
			t.Errorf("types %v with a build read %v, want nothing", types, builds(entries))
		}
		if got.App != "" {
			t.Errorf("types %v with a build read the store: %+v", types, got)
		}
	}
	// Beside build lines, the filter keeps the build's.
	entries := filteredRead(t, svc, LogQuery{Types: []string{LogTypeApp, LogTypeBuild}, Build: []string{bldSecond}})
	if len(entries) == 0 || !slices.Equal(got.Types, []string{LogTypeBuild}) {
		t.Fatalf("app+build with a build read %v (store types %v), want the build's lines alone", builds(entries), got.Types)
	}
}

// Every build line names its build: a build Job's pod line by the build of the
// deploy that ran the Job's generation, a platform line by its deploy's
// build. A pod no build Job owns (a kpack build) names none rather than a
// wrong one. Each line keeps the id it had when it named the deploy.
func TestEveryAttributableBuildLineCarriesItsBuild(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)

	entries := filteredRead(t, svc, LogQuery{Types: []string{LogTypeBuild}})
	labels := builds(entries)
	for message, want := range map[string]string{
		"#5 building the second":  bldSecond,
		"#4 building the first":   bldFirst,
		"#3 building the old one": bldOld,
		"buildpack detect":        "",
		"==> Build queued":        bldSecond,
	} {
		if build, ok := labels[message]; !ok || build != want {
			t.Errorf("line %q build = %q (present %v), want %q", message, build, ok, want)
		}
	}
	// A line's id names its deploy, as it did while the deploy was its build,
	// so a link made to it before w6/m1167 still marks it.
	for _, e := range entries {
		owner := map[string]string{bldSecond: depSecond, bldFirst: depFirst, bldOld: depOld}[e.Labels[LabelBuild]]
		if id := logID(e); owner != "" && !strings.HasPrefix(id, owner+"-") {
			t.Errorf("line %q id = %s, want it named by %s", e.Message, id, owner)
		}
	}
}

// Two rows of one generation: the Job's lines are the build of the row that
// built, never a row that ran no build.
func TestASharedGenerationIsTheBuildingRowsBuild(t *testing.T) {
	index := newBuildIndex("web", []DeployProgress{
		{ID: "dep-rollout0000000000000", Generation: 7},
		{ID: "dep-built000000000000000", Generation: 7, Built: true},
	}, false)
	if got := index.buildOf(buildPod(7, "zzzzz")); got != "bld-built000000000000000" {
		t.Fatalf("gen-7's pod = %q, want the building row's bld-built000000000000000", got)
	}
	for _, pod := range []string{buildPod(70, "zzzzz"), appv1alpha1.BuildJobName("web", "gen-7"), buildPod(7, "a-b")} {
		if got := index.buildOf(pod); got != "" {
			t.Errorf("buildOf(%q) = %q, want none", pod, got)
		}
	}
}

// w32/125: a service named past about 22 characters has build Jobs whose pod
// names the API server's 58-character generateName cut would reach. The
// operator's instance-id webhook names those pods whole, past 63 characters,
// and every matcher ties such a pod to its own Job: gen-1 never takes gen-12's.
func TestALongNamedServicesWholeBuildPodsMatchTheirOwnJob(t *testing.T) {
	const app = "tea-daif693dqjvc73e7as3g-qa-20261201-w32123-0ca1"
	job := func(gen int64) string { return appv1alpha1.BuildJobName(app, appv1alpha1.BuildRevision(gen)) }
	gen1, gen12 := job(1)+"-x2fz9", job(12)+"-b7kqm"
	if len(job(1)+"-") <= 58 {
		t.Fatalf("%s- would not be cut; the fixture must reach the cut", job(1))
	}
	index := newBuildIndex(app, []DeployProgress{
		{ID: "dep-gen12000000000000000", Generation: 12, Built: true},
		{ID: "dep-gen01000000000000000", Generation: 1, Built: true},
	}, false)
	for pod, want := range map[string]string{gen1: "bld-gen01000000000000000", gen12: "bld-gen12000000000000000"} {
		if got := index.buildOf(pod); got != want {
			t.Errorf("buildOf(%q) = %q, want %q", pod, got, want)
		}
	}
	pattern := regexp.MustCompile(jobPodPattern([]string{job(1)}))
	if !isJobPod(gen1, job(1)) || !pattern.MatchString(gen1) {
		t.Errorf("gen-1's pod %q is not gen-1's (isJobPod %v, pattern %v)", gen1, isJobPod(gen1, job(1)), pattern.MatchString(gen1))
	}
	if isJobPod(gen12, job(1)) || pattern.MatchString(gen12) {
		t.Errorf("gen-12's pod %q matched gen-1's Job", gen12)
	}
}

// A filter that cannot resolve answers the error: an empty page would read as
// "no such build", and the unscoped read would show other builds' lines. An
// unfiltered read still serves its lines, unlabeled.
func TestABuildFilterFailsClosedWhenTheDeploysCannotBeRead(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return nil, errors.New("store down")
	}
	_, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Build: []string{bldSecond}})
	if err == nil || !strings.Contains(err.Error(), "store down") {
		t.Fatalf("an unresolvable build filter = %v, want the store's error", err)
	}
	entries := filteredRead(t, svc, LogQuery{Types: []string{LogTypeBuild}})
	if len(entries) != 4 {
		t.Fatalf("an unfiltered build read without deploys = %v, want every pod's line", builds(entries))
	}
}

func TestRESTListLogsTakesTheBuildFilterAndLabelsTheBuild(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)

	rec := serveREST(svc, "GET", "/v1/logs?resource=web&build="+bldSecond+"&startTime=2026-11-10T22:40:48Z&endTime=2026-11-10T22:42:48Z&limit=100")
	env := decodeLogList(t, rec)
	if len(env.Logs) == 0 {
		t.Fatalf("GET /v1/logs?build= read nothing: %s", rec.Body)
	}
	for _, line := range env.Logs {
		names := make([]string, 0, len(line.Labels))
		value := ""
		for _, l := range line.Labels {
			names = append(names, l.Name)
			if l.Name == LabelBuild {
				value = l.Value
			}
		}
		// Render's label enum puts build just before type.
		if value != bldSecond || len(names) < 2 || names[len(names)-2] != LabelBuild || names[len(names)-1] != LabelType {
			t.Errorf("line %q labels = %+v, want build %s before type", line.Message, line.Labels, bldSecond)
		}
	}
	for _, unknown := range []string{"dep-nope", depSecond} {
		page := decodeLogList(t, serveREST(svc, "GET", "/v1/logs?resource=web&build="+unknown+"&startTime=2026-11-10T22:40:48Z&endTime=2026-11-10T22:42:48Z&limit=5"))
		if len(page.Logs) != 0 {
			t.Errorf("build=%s answered %+v, want an empty page", unknown, page.Logs)
		}
	}
	var both renderLogList
	if err := json.Unmarshal(serveREST(svc, "GET", "/v1/logs?resource=web&build="+bldSecond+"&build="+bldOld+"&startTime=2026-11-10T21:40:48Z&endTime=2026-11-10T22:42:48Z&limit=100").Body.Bytes(), &both); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, line := range both.Logs {
		for _, l := range line.Labels {
			if l.Name == LabelBuild {
				seen[l.Value] = true
			}
		}
	}
	if !seen[bldSecond] || !seen[bldOld] || len(seen) != 2 {
		t.Errorf("two build values read builds %v, want their union", seen)
	}
}

func TestTheLiveTailRefusesABuildFilterOverOtherTypes(t *testing.T) {
	for _, types := range [][]string{{LogTypeApp}, {LogTypeRequest}} {
		_, err := LogQuery{App: "web", Types: types, Build: []string{bldSecond}}.liveSubscribable()
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "build filters build logs") {
			t.Errorf("types %v with a build = %v, want a 400 naming the filter", types, err)
		}
	}
	routed, err := LogQuery{App: "web", Build: []string{bldSecond}}.liveSubscribable()
	if err != nil || !slices.Equal(routed.Types, []string{LogTypeBuild}) {
		t.Fatalf("a typeless build tail = %v %v, want build lines alone", routed.Types, err)
	}
}

// The live build tail follows only the named build's pod, and labels each of
// its lines with that build, even when a newer build is running.
func TestTheLiveBuildTailFollowsTheNamedBuild(t *testing.T) {
	older := buildPodFor("web", buildPod(4, "older"), "builds", "buildkit", time.Unix(1, 0))
	newer := buildPodFor("web", buildPod(5, "newer"), "builds", "buildkit", time.Unix(2, 0))
	svc := newService(map[string][]string{
		older.Name: {"2026-07-05T00:00:01Z the first build's line"},
		newer.Name: {"2026-07-05T00:00:02Z the second build's line"},
	}, sampleApp("web"), older, newer)
	svc.BuildNamespace = "builds"
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return scopeRows(), nil }

	follow := func(q LogQuery) []LogEntry {
		t.Helper()
		var entries []LogEntry
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		q.App = "web"
		_ = svc.FollowLogs(ctx, q, func(e LogEntry) error {
			if !strings.HasPrefix(e.Message, "==>") {
				entries = append(entries, e)
			}
			return nil
		})
		return entries
	}
	named := follow(LogQuery{Types: []string{LogTypeBuild}, Build: []string{bldFirst}})
	if len(named) != 1 || named[0].Message != "the first build's line" || named[0].Labels[LabelBuild] != bldFirst {
		t.Fatalf("a %s tail = %+v, want the first build's line labeled with it", bldFirst, named)
	}
	if id := logID(named[0]); !strings.HasPrefix(id, depFirst+"-") {
		t.Errorf("the tailed line's id = %s, want it named by its deploy %s, as a read names it", id, depFirst)
	}
	newest := follow(LogQuery{Types: []string{LogTypeBuild}})
	if len(newest) != 1 || newest[0].Labels[LabelBuild] != bldSecond {
		t.Fatalf("an unfiltered tail = %+v, want the newest build's line labeled %s", newest, bldSecond)
	}
	if byDeploy := follow(LogQuery{Types: []string{LogTypeBuild}, Build: []string{depFirst}}); len(byDeploy) != 0 {
		t.Fatalf("a %s tail = %+v, want nothing: a deploy's id is not its build's", depFirst, byDeploy)
	}
}

func TestLabelValuesTakeTheBuildFilter(t *testing.T) {
	var got LogQuery
	var mu sync.Mutex // a discovery reads its days at once (readByDay)
	svc := buildFilterService(&got)
	svc.LabelValues = func(_ context.Context, _, _ string, q LogQuery) ([]string, error) {
		mu.Lock()
		defer mu.Unlock()
		got = q
		return []string{"x"}, nil
	}
	values, err := svc.LogLabelValues(context.Background(), LabelType, LogQuery{App: "web", Build: []string{bldSecond}})
	if err != nil || len(values) == 0 {
		t.Fatalf("values = %v %v", values, err)
	}
	if selector := lokiSelectorFor("default", got); !strings.Contains(selector, `pod=~"^(bld-web-gen-5)-[^-]+$"`) || !strings.Contains(selector, `type="build"`) {
		t.Errorf("values selector %s is not the build's", selector)
	}
	if values, err := svc.LogLabelValues(context.Background(), LabelType, LogQuery{App: "web", Types: []string{LogTypeApp}, Build: []string{bldSecond}}); err != nil || len(values) != 0 {
		t.Errorf("app values under a build filter = %v %v, want none", values, err)
	}
	// A deploy's id is not its build's: the store is asked for no pod.
	got = LogQuery{}
	if _, err := svc.LogLabelValues(context.Background(), LabelType, LogQuery{App: "web", Build: []string{depSecond}}); err != nil {
		t.Fatal(err)
	}
	if selector := lokiSelectorFor("default", got); !strings.Contains(selector, `pod="`+noSuchInstance+`"`) {
		t.Errorf("values selector under build=%s is %s, want one that selects no pod", depSecond, selector)
	}
}

func TestGraphQLAndMCPPassTheBuildFilter(t *testing.T) {
	var got LogQuery
	svc := buildFilterService(&got)
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	read := func(build string) []any {
		t.Helper()
		res := runQuery(t, schema, `{ logs(resource: "web", build: ["`+build+`"], startTime: "2026-11-10T22:40:48Z", endTime: "2026-11-10T22:42:48Z") { logs { message build } } }`)
		return res["logs"].(map[string]any)["logs"].([]any)
	}
	logs := read(bldSecond)
	if len(logs) == 0 || !slices.Equal(got.Build, []string{bldSecond}) {
		t.Fatalf("GraphQL logs(build:) = %v (query %+v)", logs, got)
	}
	for _, l := range logs {
		if l.(map[string]any)["build"] != bldSecond {
			t.Errorf("GraphQL line %v, want build %s", l, bldSecond)
		}
	}
	if logs := read(depSecond); len(logs) != 0 {
		t.Errorf("GraphQL logs(build: %s) = %v, want none", depSecond, logs)
	}
	q, err := logFilters{Resource: []string{"web"}, Build: []string{bldSecond}}.query()
	if err != nil || !slices.Equal(q.Build, []string{bldSecond}) {
		t.Fatalf("MCP filters = %+v %v, want the build", q, err)
	}
}
