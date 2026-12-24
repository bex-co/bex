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
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/833: two captures of Render's log API (ivanseibel/tretta's
// 04b-render-logs.json and Egoka/Altera's list_logs snapshot) show the lines
// a deploy's build writes, the build command's output and the build's `==>`
// lines alike, carrying `level: info`, and the platform's deploy narration
// (`==> Deploying...`, the live line, the URL block) carrying no level.
// w6/m1163 read more of Render's builds: a line whose level word stands alone
// carries that level (buildLevel, testdata/build-line-levels.json).

// buildLevelLines are build output as a build pod writes it: a build `==>`
// line, plain output, and lines whose words name a severity in no word of
// Render's level vocabulary standing alone (npm's `warn`, a JSON field), all
// of which read info.
var buildLevelLines = []string{
	renderlog.BuildShell.Line("Running build command 'npm ci'..."),
	"npm warn deprecated inflight@1.0.6",
	`{"level":"error","msg":"a JSON build line"}`,
}

// buildLevelCase is one row of testdata/build-line-levels.json, which
// scripts/test_log_shipper.py runs through the shipper's Alloy as well.
type buildLevelCase struct {
	Line, Level, Source string
}

func buildLevelCases(t *testing.T) []buildLevelCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "build-line-levels.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []buildLevelCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// Every case reads its level in Go, the tail's and the narration's copy.
func TestBuildLevelReadsTheWordThatStandsAlone(t *testing.T) {
	for _, c := range buildLevelCases(t) {
		if got := buildLevel(c.Line); got != c.Level {
			t.Errorf("buildLevel(%q) = %q, want %q (%s)", c.Line, got, c.Level, c.Source)
		}
	}
	for _, line := range buildLevelLines {
		if got := buildLevel(line); got != buildDefaultLevel {
			t.Errorf("buildLevel(%q) = %q, want %q", line, got, buildDefaultLevel)
		}
	}
}

// The shipper's build_logs stages are buildLevel: its stage.regex is
// buildLevelExpression, and its template, run as Alloy runs it over what the
// expression extracts, stores what buildLevel answers, so history and the
// tail agree on every case.
func TestBuildLevelMatchesShipper(t *testing.T) {
	block := shipperProcessBlock(t, "build_logs")
	regexBody, next := stageBody(t, block, "stage.regex", 0)
	var expression string
	for _, l := range regexBody {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "expression =") {
			expression = strings.Trim(strings.TrimSpace(strings.TrimPrefix(l, "expression =")), "`")
		}
	}
	if expression != buildLevelExpression {
		t.Fatalf("build_logs stage.regex expression = %q, want buildLevelExpression %q", expression, buildLevelExpression)
	}
	templateBody, next := stageBody(t, block, "stage.template", next)
	if source := riverFields(templateBody)["source"]; source != "level" {
		t.Fatalf(`build_logs stage.template source = %q, want "level"`, source)
	}
	var tmplText string
	for _, l := range templateBody {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "template =") {
			tmplText = l
		}
	}
	staticBody, next := stageBody(t, block, "stage.static_labels", next)
	static := riverFields(staticBody)
	if static["type"] != LogTypeBuild || static["level"] != buildDefaultLevel {
		t.Errorf("build_logs stage.static_labels = %v, want type %q and level %q", static, LogTypeBuild, buildDefaultLevel)
	}
	if labels, _ := stageBody(t, block, "stage.labels", next); len(labels) != 1 || strings.TrimSpace(labels[0]) != `values = { level = "level" }` {
		t.Errorf("build_logs stage.labels = %q, want the level the template writes", labels)
	}
	tmpl := parseShipperTemplate(t, tmplText)
	re := regexp.MustCompile(expression)
	shipped := func(line string) string {
		fields := map[string]string{}
		if m := re.FindStringSubmatch(line); m != nil {
			fields["level"] = m[re.SubexpIndex("level")]
		}
		return alloyLevel(tmpl, fields, line, static["level"])
	}
	lines := slices.Clone(buildLevelLines)
	for _, c := range buildLevelCases(t) {
		lines = append(lines, c.Line, strings.ToUpper(c.Line))
	}
	for _, line := range lines {
		if got, want := shipped(line), buildLevel(line); got != want {
			t.Errorf("line %q: the shipper stores %q, buildLevel %q", line, got, want)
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
			labels: map[string]string{"namespace": "default", "app": "web", "type": LogTypeBuild, "pod": buildPod(4, "aaaaa"), "container": "build", "level": buildDefaultLevel},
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
			if e.Labels[LabelLevel] != buildDefaultLevel {
				t.Errorf("build line %q level = %q, want %q", e.Message, e.Labels[LabelLevel], buildDefaultLevel)
			}
		case e.Labels["container"] == progressContainer:
			platform++
			if level, ok := e.Labels[LabelLevel]; ok {
				t.Errorf("platform line %q carries level %q, want none", e.Message, level)
			}
		}
	}
	if platform == 0 || !slices.ContainsFunc(all, func(e LogEntry) bool { return e.Message == rolloutBuilding }) {
		t.Fatalf("unfiltered type=build = %q, want the platform's lines beside the build's", messages(all))
	}
	// The rollout's lines are app lines (w6/m1166).
	if slices.ContainsFunc(all, func(e LogEntry) bool { return e.Message == rendersLive }) {
		t.Fatalf("unfiltered type=build = %q, want no rollout line", messages(all))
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
	for _, want := range append(slices.Clone(buildLevelLines), rolloutBuilding) {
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
		if !slices.Contains(l.Labels, renderLabel{Name: LabelLevel, Value: buildDefaultLevel}) {
			t.Errorf("REST line %q labels = %v, want level %q", l.Message, l.Labels, buildDefaultLevel)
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
		labels: map[string]string{"namespace": ws, "app": carrier.Name, "app_id": bdsID, "type": LogTypeBuild, "pod": appv1alpha1.BuildJobName(carrier.Name, appv1alpha1.BuildRevision(1)) + "-aaaaa", "level": buildDefaultLevel},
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
			want = buildDefaultLevel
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

// A build tail judges each line's level as the shipper stores it, so
// `level=warning` selects on the tail what it selects in history: the lines
// whose level word is warning, and none whose file name holds the word
// (w6/m1163).
// cases2lines is the lines of cases at level, in the table's order.
func cases2lines(cases []buildLevelCase, level string) []string {
	var out []string
	for _, c := range cases {
		if c.Level == level {
			out = append(out, c.Line)
		}
	}
	return out
}

func TestABuildTailSelectsTheLevelsHistorySelects(t *testing.T) {
	base := time.Date(2026, 12, 20, 4, 0, 0, 0, time.UTC)
	cases := buildLevelCases(t)
	running := buildPodFor("web", "bld-web-gen-9-live", "builds", "buildkit", time.Unix(9, 0))
	stamped := make([]string, len(cases))
	streams := make([]fakeStream, len(cases))
	for i, c := range cases {
		at := base.Add(time.Duration(i) * time.Second)
		stamped[i] = at.Format(time.RFC3339Nano) + " " + c.Line
		streams[i] = fakeStream{
			labels: map[string]string{"namespace": "default", "app": "web", "type": LogTypeBuild, "pod": running.Name, "container": "buildkit", "level": c.Level},
			stamps: []int64{at.UnixNano()},
			text:   func(int64) string { return c.Line },
		}
	}
	svc := newService(map[string][]string{running.Name: stamped}, sampleApp("web"), running)
	svc.BuildNamespace = "builds"
	svc.History = NewLokiSource(newFrontendLoki(t, streams...).srv.URL, http.DefaultClient)
	for _, level := range []string{"warning", "error", "critical", "debug", "info"} {
		want := cases2lines(cases, level)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var tail []string
		err := svc.FollowLogs(ctx, LogQuery{App: "web", Types: []string{LogTypeBuild}, Level: []string{level}}, func(e LogEntry) error {
			tail = append(tail, e.Message)
			return nil
		})
		cancel()
		if err != nil {
			t.Fatalf("FollowLogs(level=%s): %v", level, err)
		}
		history, err := svc.QueryLogs(context.Background(), LogQuery{App: "web", Types: []string{LogTypeBuild}, Level: []string{level},
			Since: base.Add(-time.Second), End: base.Add(time.Hour), Limit: 100, Direction: DirectionForward})
		if err != nil {
			t.Fatalf("QueryLogs(level=%s): %v", level, err)
		}
		read := messages(history) // sorted
		slices.Sort(want)
		if !slices.Equal(tail, cases2lines(cases, level)) || !slices.Equal(read, want) {
			t.Errorf("level=%s: tail %q, history %q, want %q", level, tail, read, want)
		}
	}
}

// w4/837: Render's build writes `==> Cloning from` and `==> Checking out
// commit` with `level: info`, and its native instance `==> Running
// '<command>'` (tretta's capture), where the platform's lines carry none. bex
// narrated those lines from the deploy row with no level, and a positive level
// dropped every narrated line, so `level:info` lost them where Render keeps them.

// narratedLevelCase is a service whose deploy row bex narrates: written are the
// lines Render's build or instance writes, in time order, and platform some of
// the platform's own.
type narratedLevelCase struct {
	name, resource    string
	svc               *Service
	written, platform []string
}

func narratedLevelCases(t *testing.T, base time.Time) []narratedLevelCase {
	t.Helper()
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	serve := func(app *appv1alpha1.App, row DeployProgress) *Service {
		svc := newService(nil, app)
		svc.BuildNamespace = "builds"
		svc.BuildPodWaitInterval, svc.BuildCloseWait = 10*time.Millisecond, 100*time.Millisecond
		svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
		svc.LabelValues = func(context.Context, string, string, LogQuery) ([]string, error) { return nil, nil }
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{row}, nil }
		return svc
	}
	site := sampleApp("site")
	site.Spec.Type, site.Spec.Image, site.Spec.Repo, site.Spec.Branch = appv1alpha1.TypeStaticSite, "", repo, "main"
	publish := DeployProgress{ID: "dep-site0000000000000000", Generation: 1, Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
		CreatedAt: base, StartedAt: base.Add(2 * time.Second), FinishedAt: base.Add(15 * time.Second),
		CloneLines: appv1alpha1.CloneLinesNarration, CloneAccessLost: true}
	clone := []string{
		renderlog.Plain.Line(renderlog.LostRepoAccess),
		renderlog.BuildShell.Line(renderlog.CloningFrom(repo)),
		renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main")),
		renderlog.BuildShell.Line(renderlog.EmptyBuildCommand),
	}
	missingDir := publish
	missingDir.ID, missingDir.Status = "dep-sitefailed0000000000", "build_failed"
	missingDir.FailureReason = appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "Publish directory dist does not exist!")

	web := sampleApp("web")
	web.Spec.Repo = rolloutRepo
	rollout := DeployProgress{ID: "dep-native00000000000000", Generation: 2, Status: "live", Built: true, Repo: rolloutRepo, Branch: "main", Commit: commit,
		CreatedAt: base, StartedAt: base.Add(2 * time.Second), CloneLines: appv1alpha1.CloneLinesBuild,
		PreDeploy: PreDeployRun{Status: preDeploySucceeded, Command: "npm run migrate", Native: true,
			StartedAt: base.Add(5 * time.Second), ContainerStartedAt: base.Add(6 * time.Second), FinishedAt: base.Add(8 * time.Second)},
		RolloutStartedAt: base.Add(9 * time.Second), StartCommand: "npm start", AppStartedAt: []time.Time{base.Add(10 * time.Second)},
		FinishedAt: base.Add(20 * time.Second), LiveURLs: []string{"https://web.onbex.co"}}

	return []narratedLevelCase{
		{"a direct publish's clone", "site", serve(site, publish), clone, []string{"==> Your site is live 🎉"}},
		{"a direct publish's missing publish directory", "site", serve(site, missingDir),
			append(slices.Clone(clone), "==> Publish directory dist does not exist!"), []string{"==> Build failed 😞", rendersTroubleshoot}},
		// The rollout's lines, `==> Running 'npm start'` among them, are app
		// lines (w6/m1166): a build read carries the pre-deploy step's.
		{"a native service's commands", "web", serve(web, rollout),
			[]string{runningLine("npm run migrate")},
			[]string{"==> Starting pre-deploy: npm run migrate", preDeployCompleteLine}},
	}
}

func TestANarratedBuildLineCarriesRendersBuildLevel(t *testing.T) {
	base := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	start, end := base.Add(-time.Second), base.Add(time.Minute)
	window := "&direction=forward&limit=100&startTime=" + start.Format(time.RFC3339) + "&endTime=" + end.Format(time.RFC3339)
	for _, c := range narratedLevelCases(t, base) {
		t.Run(c.name, func(t *testing.T) {
			read := func(t *testing.T, q LogQuery) []LogEntry {
				t.Helper()
				q.App, q.Types, q.Since, q.End, q.Limit, q.Direction = c.resource, []string{LogTypeBuild}, start, end, 100, DirectionForward
				entries, err := c.svc.QueryLogs(context.Background(), q)
				if err != nil {
					t.Fatalf("QueryLogs(%+v): %v", q, err)
				}
				return entries
			}
			all := read(t, LogQuery{})
			for _, want := range slices.Concat(c.written, c.platform) {
				i := slices.IndexFunc(all, func(e LogEntry) bool { return e.Message == want })
				if i < 0 {
					t.Fatalf("type=build = %q, missing %q", inOrder(all), want)
				}
				level := ""
				if slices.Contains(c.written, want) {
					level = buildDefaultLevel
				}
				if got := all[i].Labels[LabelLevel]; got != level {
					t.Errorf("%q level = %q, want %q", want, got, level)
				}
			}

			// level=info keeps the lines Render's build or instance writes and
			// drops the platform's; another level keeps none of them.
			if got := inOrder(read(t, LogQuery{Level: []string{"info"}})); !slices.Equal(got, c.written) {
				t.Errorf("type=build level=info = %q, want %q", got, c.written)
			}
			if got := read(t, LogQuery{Level: []string{"error"}}); len(got) != 0 {
				t.Errorf("type=build level=error = %q, want none", inOrder(got))
			}
			// A negated level keeps a line that does not carry it, the
			// platform's included.
			if got := inOrder(read(t, LogQuery{Level: []string{"error"}, negated: []string{LabelLevel}})); !slices.Equal(got, inOrder(all)) {
				t.Errorf("type=build level!=error = %q, want every line %q", got, inOrder(all))
			}
			notInfo := inOrder(read(t, LogQuery{Level: []string{"info"}, negated: []string{LabelLevel}}))
			for _, line := range c.written {
				if slices.Contains(notInfo, line) {
					t.Errorf("type=build level!=info = %q, keeps %q", notInfo, line)
				}
			}
			for _, line := range c.platform {
				if !slices.Contains(notInfo, line) {
					t.Errorf("type=build level!=info = %q, missing %q", notInfo, line)
				}
			}

			// REST, GraphQL and MCP read the same lines with the level.
			var rest []string
			for _, l := range decodeLogList(t, serveREST(c.svc, http.MethodGet, "/v1/logs?resource="+c.resource+"&type=build&level=info"+window)).Logs {
				rest = append(rest, l.Message)
				if !slices.Contains(l.Labels, renderLabel{Name: LabelLevel, Value: buildDefaultLevel}) {
					t.Errorf("REST line %q labels = %v, want level %q", l.Message, l.Labels, buildDefaultLevel)
				}
			}
			if !slices.Equal(rest, c.written) {
				t.Errorf("REST type=build&level=info = %q, want %q", rest, c.written)
			}
			schema, err := gqlSchema(c.svc)
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			data := runQuery(t, schema, `{ logs(resource:"`+c.resource+`", type:"build", level:"info", direction:"forward", startTime:"`+
				start.Format(time.RFC3339)+`", endTime:"`+end.Format(time.RFC3339)+`") { logs { message level } } }`)
			var gql []string
			for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
				line := row.(map[string]any)
				gql = append(gql, line["message"].(string))
				if line["level"] != buildDefaultLevel {
					t.Errorf("GraphQL line %q level = %v, want %q", line["message"], line["level"], buildDefaultLevel)
				}
			}
			if !slices.Equal(gql, c.written) {
				t.Errorf("GraphQL type=build level=info = %q, want %q", gql, c.written)
			}
			srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
			c.svc.RegisterMCP(srv)
			serverT, clientT := mcp.NewInMemoryTransports()
			if _, err := srv.Connect(t.Context(), serverT, nil); err != nil {
				t.Fatal(err)
			}
			cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), clientT, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cs.Close() })
			res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": []string{c.resource}, "type": []string{LogTypeBuild}, "level": []string{"info"}, "direction": "forward",
				"startTime": start.Format(time.RFC3339), "endTime": end.Format(time.RFC3339),
			}})
			if err != nil || res.IsError {
				t.Fatalf("list_logs: %v %+v", err, res)
			}
			var mcpEnv renderLogList
			rendertest.DecodeMCPText(t, res, &mcpEnv)
			var mcpMsgs []string
			for _, l := range mcpEnv.Logs {
				mcpMsgs = append(mcpMsgs, l.Message)
			}
			if !slices.Equal(mcpMsgs, c.written) {
				t.Errorf("MCP type=build level=info = %q, want %q", mcpMsgs, c.written)
			}

			// A level filter selects the builds and type the narrated lines
			// carry, and no instance, which a build line names none of
			// (w6/m1163); level itself answers Render's fixed list (w6/344).
			values := func(t *testing.T, label string, q LogQuery) []string {
				t.Helper()
				q.App, q.Types, q.Since, q.End = c.resource, []string{LogTypeBuild}, start, end
				got, err := c.svc.LogLabelValues(context.Background(), label, q)
				if err != nil {
					t.Fatalf("LogLabelValues(%s, %+v): %v", label, q, err)
				}
				return got
			}
			if got, want := values(t, LabelLevel, LogQuery{}), renderLevels; !slices.Equal(got, want) {
				t.Errorf("level values = %q, want Render's %q", got, want)
			}
			if got := values(t, LabelType, LogQuery{Level: []string{"info"}}); !slices.Equal(got, []string{LogTypeBuild}) {
				t.Errorf("type values at level=info = %q, want [build]", got)
			}
			if got := values(t, LabelBuild, LogQuery{Level: []string{"info"}}); len(got) != 1 || !strings.HasPrefix(got[0], "bld-") {
				t.Errorf("build values at level=info = %q, want the deploy's build", got)
			}
			if got := values(t, LabelInstance, LogQuery{Level: []string{"info"}}); len(got) != 0 {
				t.Errorf("instance values at level=info = %q, want none", got)
			}
			for _, label := range []string{LabelType, LabelBuild} {
				if got := values(t, label, LogQuery{Level: []string{"error"}}); len(got) != 0 {
					t.Errorf("%s values at level=error = %q, want none", label, got)
				}
			}
		})
	}
}

func TestANarratedBuildLineCarriesRendersBuildLevelOnTheTail(t *testing.T) {
	base := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	for _, c := range narratedLevelCases(t, base) {
		t.Run(c.name, func(t *testing.T) {
			follow := func(t *testing.T, q LogQuery) []LogEntry {
				t.Helper()
				q.App, q.Types = c.resource, []string{LogTypeBuild}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				var out []LogEntry
				// No build pod runs: the tail sends the row's lines, then ends.
				if err := c.svc.FollowLogs(ctx, q, func(e LogEntry) error { out = append(out, e); return nil }); !errors.Is(err, ErrBuildNotRunning) {
					t.Fatalf("FollowLogs(%+v) = %v, want ErrBuildNotRunning", q, err)
				}
				return out
			}
			all := follow(t, LogQuery{})
			for _, want := range slices.Concat(c.written, c.platform) {
				if !slices.Contains(inOrder(all), want) {
					t.Fatalf("build tail = %q, missing %q", inOrder(all), want)
				}
			}
			for _, e := range all {
				level := ""
				if slices.Contains(c.written, e.Message) {
					level = buildDefaultLevel
				}
				if got := e.Labels[LabelLevel]; got != level {
					t.Errorf("tail line %q level = %q, want %q", e.Message, got, level)
				}
			}
			if got := inOrder(follow(t, LogQuery{Level: []string{"info"}})); !slices.Equal(got, c.written) {
				t.Errorf("tail level=info = %q, want %q", got, c.written)
			}
			if got := follow(t, LogQuery{Level: []string{"error"}}); len(got) != 0 {
				t.Errorf("tail level=error = %q, want none", inOrder(got))
			}
			if got := inOrder(follow(t, LogQuery{Level: []string{"error"}, negated: []string{LabelLevel}})); !slices.Equal(got, inOrder(all)) {
				t.Errorf("tail level!=error = %q, want every line %q", got, inOrder(all))
			}
		})
	}
}
