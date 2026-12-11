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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/833: two captures of Render's log API (ivanseibel/tretta's
// 04b-render-logs.json and Egoka/Altera's list_logs snapshot) show every line
// a deploy's build writes, the build command's output and the build's `==>`
// lines alike, carrying `level: info`, and the platform's deploy narration
// (`==> Deploying...`, the live line, the URL block) carrying no level. bex's
// build lines carried none, so a `level` read of `type=build` found nothing.

// buildLevelLines are build output as a build pod writes it: a build `==>`
// line, plain output, and lines whose own words name another severity, which
// Render's build level does not read.
var buildLevelLines = []string{
	renderlog.BuildShell.Line("Running build command 'npm ci'..."),
	"npm warn deprecated inflight@1.0.6",
	`{"level":"error","msg":"a JSON build line"}`,
}

// The shipper stores buildLineLevel on every build_logs line, as a static
// label after nothing that parses the line, so history and the tail agree.
func TestBuildLineLevelMatchesShipper(t *testing.T) {
	block := shipperProcessBlock(t, "build_logs")
	static, _ := stageBody(t, block, "stage.static_labels", 0)
	if got := riverFields(static); got["type"] != LogTypeBuild || got["level"] != buildLineLevel {
		t.Errorf("build_logs stage.static_labels = %v, want type %q and level %q (buildLineLevel)", got, LogTypeBuild, buildLineLevel)
	}
	for _, l := range block {
		switch stage := strings.TrimSpace(l); stage {
		case "stage.labels {", "stage.template {", "stage.json {", "stage.logfmt {":
			t.Errorf("build_logs has %s: a build line's level is %q whatever it says", stage, buildLineLevel)
		}
	}
}

// buildLevelHistory is a service whose store holds a build's lines as the
// shipper now ships them, and whose deploy row earns the platform's lines.
func buildLevelHistory(t *testing.T) (*Service, time.Time, time.Time) {
	t.Helper()
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	app := sampleApp("web")
	app.Spec.Repo = rolloutRepo
	streams := make([]fakeStream, 0, len(buildLevelLines)+1)
	for i, line := range buildLevelLines {
		streams = append(streams, fakeStream{
			labels: map[string]string{"namespace": "default", "app": "web", "type": LogTypeBuild, "pod": buildPod(4, "aaaaa"), "container": "build", "level": buildLineLevel},
			stamps: []int64{base.Add(time.Duration(20+i) * time.Second).UnixNano()},
			text:   func(int64) string { return line },
		})
	}
	streams = append(streams, fakeStream{
		labels: map[string]string{"namespace": "default", "app": "web", "container": "app", "type": LogTypeApp, "pod": "web-1", "level": "error"},
		stamps: []int64{base.Add(50 * time.Second).UnixNano()},
		text:   func(int64) string { return "app error boom" },
	})
	f := newFrontendLoki(t, streams...)
	svc := newService(nil, app, podFor("web", "web-1"))
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{{
			ID: "dep-level", Generation: 4, Status: "live", Built: true, Commit: "abc1234def5678",
			CreatedAt: base.Add(10 * time.Second), StartedAt: base.Add(15 * time.Second), FinishedAt: base.Add(40 * time.Second),
			LiveURLs: []string{"https://web.onbex.co"},
		}}, nil
	}
	return svc, base, base.Add(time.Minute)
}

func TestABuildLineCarriesRendersLevelFromHistory(t *testing.T) {
	svc, start, end := buildLevelHistory(t)
	read := func(t *testing.T, q LogQuery) []LogEntry {
		t.Helper()
		q.App, q.Since, q.End, q.Limit, q.Direction = "web", start, end, 100, DirectionForward
		entries, err := svc.QueryLogs(context.Background(), q)
		if err != nil {
			t.Fatalf("QueryLogs(%+v): %v", q, err)
		}
		return entries
	}
	build := []string{LogTypeBuild}

	// Unfiltered, a build line reads with Render's level and a platform line
	// with none.
	all := read(t, LogQuery{Types: build})
	var platform int
	for _, e := range all {
		switch {
		case slices.Contains(buildLevelLines, e.Message):
			if e.Labels[LabelLevel] != buildLineLevel {
				t.Errorf("build line %q level = %q, want %q", e.Message, e.Labels[LabelLevel], buildLineLevel)
			}
		case e.Labels["container"] == progressContainer:
			platform++
			if level, ok := e.Labels[LabelLevel]; ok {
				t.Errorf("platform line %q carries level %q, want none", e.Message, level)
			}
		}
	}
	if platform == 0 || !slices.ContainsFunc(all, func(e LogEntry) bool { return e.Message == rendersLive }) {
		t.Fatalf("unfiltered type=build = %q, want the platform's lines beside the build's", messages(all))
	}

	// level=info keeps the build's own lines and drops the platform's.
	if got := messages(read(t, LogQuery{Types: build, Level: []string{"info"}})); !slices.Equal(got, buildLevelLines) {
		t.Errorf("type=build level=info = %q, want the build's lines %q", got, buildLevelLines)
	}
	// Another level keeps none of them, whatever a line's own words say.
	if got := read(t, LogQuery{Types: build, Level: []string{"error"}}); len(got) != 0 {
		t.Errorf("type=build level=error = %q, want none", messages(got))
	}
	// A negated level keeps both: a platform line has no level to match.
	negated := messages(read(t, LogQuery{Types: build, Level: []string{"error"}, negated: []string{LabelLevel}}))
	for _, want := range append(slices.Clone(buildLevelLines), rendersLive) {
		if !slices.Contains(negated, want) {
			t.Errorf("type=build level!=error = %q, missing %q", negated, want)
		}
	}
	// Beside app lines, a level selects each type's own.
	if got := messages(read(t, LogQuery{Types: []string{LogTypeBuild, LogTypeApp}, Level: []string{"error"}})); !slices.Equal(got, []string{"app error boom"}) {
		t.Errorf("type=build+app level=error = %q, want only the app's error", got)
	}

	// REST answers the same, with the level as a label.
	env := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource=web&type=build&level=info&direction=forward&limit=100&startTime="+start.Format(time.RFC3339)+"&endTime="+end.Format(time.RFC3339)))
	var rest []string
	for _, l := range env.Logs {
		rest = append(rest, l.Message)
		if !slices.Contains(l.Labels, renderLabel{Name: LabelLevel, Value: buildLineLevel}) {
			t.Errorf("REST line %q labels = %v, want level %q", l.Message, l.Labels, buildLineLevel)
		}
	}
	if !slices.Equal(rest, buildLevelLines) {
		t.Errorf("REST type=build&level=info = %q, want %q", rest, buildLevelLines)
	}
}

// A Build Source's untyped read is a build read, so its level selects build
// lines too (it answered empty while build lines carried no level).
func TestABuildSourcesLevelReadSelectsItsBuildLines(t *testing.T) {
	ws := "tea-d0000000000000000001"
	bdsID := ids.New(ids.BuildSource)
	dep := ids.New(ids.Deploy)
	carrier := sampleBuildSourceCarrier(ws, bdsID, "mono-builds", rolloutRepo)
	base := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	f := newFrontendLoki(t, fakeStream{
		labels: map[string]string{"namespace": ws, "app": carrier.Name, "app_id": bdsID, "type": LogTypeBuild, "pod": appv1alpha1.BuildJobName(carrier.Name, appv1alpha1.BuildRevision(1)) + "-aaaaa", "level": buildLineLevel},
		stamps: []int64{base.Add(15 * time.Second).UnixNano()},
		text:   func(int64) string { return "carrier build output" },
	})
	svc := newService(nil, carrier)
	svc.History = NewLokiSource(f.srv.URL, f.srv.Client())
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{{ID: dep, Generation: 1, Status: "live", Built: true, Commit: "1111111bbbb", CreatedAt: base.Add(10 * time.Second), StartedAt: base.Add(12 * time.Second), FinishedAt: base.Add(20 * time.Second)}}, nil
	}
	window := "&startTime=" + base.Format(time.RFC3339) + "&endTime=" + base.Add(time.Minute).Format(time.RFC3339)
	var got []string
	for _, l := range decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource="+bdsID+"&level=info"+window)).Logs {
		got = append(got, l.Message)
	}
	if !slices.Equal(got, []string{"carrier build output"}) {
		t.Errorf("bds level=info = %q, want the build's line alone", got)
	}
	if env := decodeLogList(t, serveREST(svc, http.MethodGet, "/v1/logs?resource="+bdsID+"&level=error"+window)); len(env.Logs) != 0 {
		t.Errorf("bds level=error = %+v, want none", env.Logs)
	}
}

func TestABuildTailCarriesRendersBuildLevel(t *testing.T) {
	running := buildPodFor("web", "bld-web-gen-9-live", "builds", "buildkit", time.Unix(9, 0))
	app := sampleApp("web")
	app.Spec.Repo = "https://github.com/x/y.git"
	stamped := make([]string, len(buildLevelLines))
	for i, line := range buildLevelLines {
		stamped[i] = "2026-07-17T20:18:2" + string(rune('0'+i)) + "Z " + line
	}
	follow := func(t *testing.T, q LogQuery) []LogEntry {
		t.Helper()
		svc := newService(map[string][]string{running.Name: stamped}, app, running)
		svc.BuildNamespace = "builds"
		failed := inFlightDeploy()
		failed.Status = "build_failed"
		failed.Built = true
		failed.FinishedAt = time.Date(2026, 7, 17, 20, 18, 46, 0, time.UTC)
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
			return []DeployProgress{failed}, nil
		}
		q.App, q.Types = "web", []string{LogTypeBuild}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var out []LogEntry
		if err := svc.FollowLogs(ctx, q, func(e LogEntry) error { out = append(out, e); return nil }); err != nil {
			t.Fatalf("FollowLogs(%+v): %v", q, err)
		}
		return out
	}

	all := follow(t, LogQuery{})
	if !slices.Contains(messages(all), "==> Build failed") {
		t.Fatalf("unfiltered build tail = %q, want the platform's verdict", messages(all))
	}
	for _, e := range all {
		want := ""
		if slices.Contains(buildLevelLines, e.Message) {
			want = buildLineLevel
		}
		if got := e.Labels[LabelLevel]; got != want {
			t.Errorf("tail line %q level = %q, want %q", e.Message, got, want)
		}
	}
	if got := messages(follow(t, LogQuery{Level: []string{"info"}})); !slices.Equal(got, buildLevelLines) {
		t.Errorf("build tail level=info = %q, want the build's lines %q", got, buildLevelLines)
	}
	if got := follow(t, LogQuery{Level: []string{"error"}}); len(got) != 0 {
		t.Errorf("build tail level=error = %q, want none", messages(got))
	}
}
