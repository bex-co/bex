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
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m771: a deploy whose build clone writes Render's clone lines gets no
// `==> Building from` of bex's own, a direct static publish gets Render's two
// lines from its row (its clone's output reaches no build log), and a row an
// older operator built keeps the line it always had. w6/m782: once a direct
// publish's clone checked out, Render's `==> Empty build command; skipping
// build` follows, before the publish step's failure or the live line; a
// clone still running, a fetch failure, a cancel, a build and a root
// directory the checkout did not hold (w6/219) write none, and a checkout a
// Git LFS download failed (w41/032) writes neither line. w41/038: a clone
// that failed after its checkout, on a submodule it could not fetch, writes
// the checkout and no empty-build line, as a build's clone ends there, and
// git's meters from a checkout come above whatever failure followed it.
func TestProgressLinesFollowHowTheReleaseWasCloned(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/hello-go.git"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	notice := renderlog.Plain.Line(renderlog.LostRepoAccess)
	cloning := renderlog.BuildShell.Line("Cloning from https://github.com/bex-co/hello-go")
	checkout := renderlog.BuildShell.Line("Checking out commit " + commit + " in branch main")
	empty := "\x1b[34m\x1b[1m==>\x1b(B\x1b[m \x1b[1mEmpty build command; skipping build\x1b(B\x1b[m"
	missingDir := appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "Publish directory dist does not exist!")
	missingRoot := appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, renderlog.MissingRootDirectory("web")+"\n"+renderlog.RootDirectoryCdFailure("web"))
	lfsFailed := appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "fatal: model.bin: smudge filter lfs failed\n"+
		`could not download the repository's Git LFS files: a file this commit stores in Git LFS does not exist on GitHub: "model.bin"`)
	submoduleFailed := `could not fetch the submodule "theme" — check that its repository exists and that bex has access to it`
	const meter = "Filtering content:  50% (1/2)\rFiltering content: 100% (2/2)\rFiltering content: 100% (2/2), 3.00 MiB | 1.50 MiB/s, done."
	// The native static build's own check, whose line its build log carries.
	handedOverMissingDir := appv1alpha1.FormatBuildFailed("publish directory", "Publish directory dist does not exist!")
	row := func(writer, status, reason, sha string) DeployProgress {
		d := DeployProgress{ID: "dep-1", Status: status, Built: true, Repo: repo, Branch: "main", Commit: sha,
			CreatedAt: base, StartedAt: base.Add(2 * time.Second), CloneLines: writer, FailureReason: reason}
		if status != deployStatusBuildInProgress && status != "update_in_progress" {
			d.FinishedAt = base.Add(30 * time.Second)
		}
		return d
	}
	lost := func(d DeployProgress) DeployProgress {
		d.CloneAccessLost = true
		return d
	}
	cloneStarted := func(d DeployProgress) DeployProgress {
		d.CloneStartedAt = d.StartedAt
		return d
	}
	// checkedOut is d with its clone's moments recorded and git's output from
	// its checkout as the operator read it.
	checkedOut := func(d DeployProgress, said string) DeployProgress {
		d.CloneStartedAt, d.CloneCheckedOutAt, d.CloneCheckoutOutput = d.StartedAt, d.StartedAt, said
		return d
	}
	at := func(lines []LogEntry, msg string) int {
		return slices.IndexFunc(lines, func(e LogEntry) bool { return e.Message == msg })
	}
	for name, tc := range map[string]struct {
		serviceType string
		d           DeployProgress
		want        []string // the lines at the deploy's start, in order
	}{
		"a build whose clone writes them": {appv1alpha1.TypeWebService,
			row(appv1alpha1.CloneLinesBuild, "live", "", commit), nil},
		"a Build Source build whose clone writes them": {appv1alpha1.TypeBuildSource,
			row(appv1alpha1.CloneLinesBuild, "live", "", commit), nil},
		"a row an older operator built": {appv1alpha1.TypeWebService,
			row("", "live", "", commit), []string{"==> Building from " + repo + "@90aff00"}},
		"a direct publish that went live": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "live", "", commit), []string{cloning, checkout, empty}},
		"a direct publish missing its publish directory": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", missingDir, commit), []string{cloning, checkout, empty}},
		"a direct publish missing its root directory": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", missingRoot, commit), []string{cloning, checkout}},
		"a direct publish since replaced": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "deactivated", "", commit), []string{cloning, checkout, empty}},
		// w41/032: the checkout stopped on a Git LFS download, so it checked
		// nothing out, whatever the publish step said.
		"a direct publish whose Git LFS download failed": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", lfsFailed, commit), []string{cloning}},
		"a direct publish that could not fetch": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", `could not fetch "nope" from this service's repository`, commit), []string{cloning}},
		// w41/038: what followed the checkout failed, so git's meters from it
		// come first, and a failure of the clone's own reaches no build command.
		"a direct publish whose submodule could not be fetched": {appv1alpha1.TypeStaticSite,
			checkedOut(row(appv1alpha1.CloneLinesNarration, "build_failed", submoduleFailed, commit), ""), []string{cloning, checkout}},
		"a direct publish whose submodule could not be fetched after git's meters": {appv1alpha1.TypeStaticSite,
			checkedOut(row(appv1alpha1.CloneLinesNarration, "build_failed", submoduleFailed, commit), meter), []string{cloning, meter, checkout}},
		"a direct publish missing its publish directory after git's meters": {appv1alpha1.TypeStaticSite,
			checkedOut(row(appv1alpha1.CloneLinesNarration, "build_failed", missingDir, commit), meter), []string{cloning, meter, checkout, empty}},
		"a direct publish missing its root directory after git's meters": {appv1alpha1.TypeStaticSite,
			checkedOut(row(appv1alpha1.CloneLinesNarration, "build_failed", missingRoot, commit), meter), []string{cloning, meter, checkout}},
		// w3-routine/259: a clone narrates its start once the row records it.
		// Without that moment a build it hands over to (w6/m786) writes the
		// lines, so narration waits until the clone has settled (w6/229).
		"a direct publish whose clone started": {appv1alpha1.TypeStaticSite,
			cloneStarted(lost(row(appv1alpha1.CloneLinesNarration, deployStatusBuildInProgress, "", commit))), []string{notice, cloning}},
		"a direct publish still cloning": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, deployStatusBuildInProgress, "", commit), nil},
		"a direct publish uploading after checkout": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "update_in_progress", "", commit), []string{cloning, checkout, empty}},
		"a direct publish canceled": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, deployStatusCanceled, "", commit), []string{cloning}},
		"a direct publish of an unresolved tip": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "live", "", ""), []string{cloning, empty}},
		// w6/223: a direct publish whose installation lost access logs
		// Render's plain notice before Cloning from, then publishes a public
		// repository or fails a private fetch; a build whose own clone step
		// writes the notice does not duplicate it here.
		"a direct publish with lost access that went live": {appv1alpha1.TypeStaticSite,
			lost(row(appv1alpha1.CloneLinesNarration, "live", "", commit)), []string{notice, cloning, checkout, empty}},
		"a direct publish with lost access that could not fetch": {appv1alpha1.TypeStaticSite,
			lost(row(appv1alpha1.CloneLinesNarration, "build_failed", `could not fetch "main" from this service's repository`, commit)), []string{notice, cloning}},
		"a direct publish with lost access still cloning": {appv1alpha1.TypeStaticSite,
			lost(row(appv1alpha1.CloneLinesNarration, deployStatusBuildInProgress, "", commit)), nil},
		"a direct publish with lost access uploading after checkout": {appv1alpha1.TypeStaticSite,
			lost(row(appv1alpha1.CloneLinesNarration, "update_in_progress", "", commit)), []string{notice, cloning, checkout, empty}},
		// w6/m786: a direct publish whose root directory holds a dependency
		// manifest hands its release to the native build, and its row is
		// restamped build: the build's log writes the clone lines, the
		// install, the empty build command line and the publish directory's
		// failure, so this log writes none of them.
		"a release the direct publish handed to the build": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesBuild, "live", "", commit), nil},
		"a handed-over release with lost access writes no narrated notice": {appv1alpha1.TypeStaticSite,
			lost(row(appv1alpha1.CloneLinesBuild, "live", "", commit)), nil},
		"a handed-over release missing its publish directory": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesBuild, "build_failed", handedOverMissingDir, commit), nil},
		// w3-routine/259: this log opened with the direct publish's clone, and
		// the build's clone leaves those lines to it.
		"a handed-over release whose clone start is recorded": {appv1alpha1.TypeStaticSite,
			cloneStarted(row(appv1alpha1.CloneLinesBuild, "live", "", commit)), []string{cloning}},
		"a handed-over release with lost access whose clone start is recorded": {appv1alpha1.TypeStaticSite,
			cloneStarted(lost(row(appv1alpha1.CloneLinesBuild, deployStatusBuildInProgress, "", commit))), []string{notice, cloning}},
		"a handed-over release still building": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesBuild, deployStatusBuildInProgress, "", commit), nil},
	} {
		t.Run(name, func(t *testing.T) {
			lines := progressLines(tc.d, progressContext{serviceType: tc.serviceType})
			var started []string
			for _, e := range lines {
				if e.Timestamp == tc.d.StartedAt.UTC().Format(time.RFC3339Nano) {
					started = append(started, e.Message)
				}
			}
			if !slices.Equal(started, tc.want) {
				t.Fatalf("lines at the deploy's start = %q, want %q", started, tc.want)
			}
			for _, e := range lines {
				if strings.Contains(e.Message, "Building from") && tc.d.CloneLines != "" {
					t.Fatalf("a row with a clone record reads %q", e.Message)
				}
			}
			written := 0
			for _, e := range lines {
				if strings.Contains(e.Message, "Empty build command") {
					written++
				}
			}
			if want := len(slices.DeleteFunc(slices.Clone(tc.want), func(m string) bool { return m != empty })); written != want {
				t.Fatalf("the empty build command line is written %d times, want %d: %q", written, want, lines)
			}
			if tc.d.Status == "build_failed" && tc.d.FailureReason == missingDir {
				if at(lines, checkout) > at(lines, empty) || at(lines, empty) > at(lines, "==> Publish directory dist does not exist!") {
					t.Fatalf("the checkout, then the empty build command line, must come before the publish step's failure: %q", lines)
				}
			}
			if tc.d.FailureReason == missingRoot && at(lines, checkout) > at(lines, "==> "+renderlog.MissingRootDirectory("web")) {
				t.Fatalf("the root directory line must come after the checkout: %q", lines)
			}
			if tc.d.FailureReason == handedOverMissingDir && slices.ContainsFunc(lines, func(e LogEntry) bool { return strings.Contains(e.Message, "Publish directory") }) {
				t.Fatalf("the build's own publish directory line is written again: %q", lines)
			}
			if failed := slices.IndexFunc(lines, func(e LogEntry) bool { return strings.Contains(e.Message, "Build failed") }); tc.d.CloneCheckoutOutput != "" && (failed < 0 || at(lines, meter) > failed) {
				t.Fatalf("git's meters must come before the build's failure: %q", lines)
			}
			if tc.d.Status == "live" && slices.Contains(tc.want, empty) && at(lines, empty) > at(lines, "==> Your site is live 🎉") {
				t.Fatalf("the empty build command line must come before the live line: %q", lines)
			}
		})
	}
}

// w6/m782: a live tail of a direct publish emits the empty build command line
// once, after the checkout line, and nothing of it while the clone runs.
func TestProgressFollowerEmitsTheEmptyBuildLineOnceTheCloneCheckedOut(t *testing.T) {
	const commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	row := DeployProgress{ID: "dep-site", Status: deployStatusBuildInProgress, Built: true, Repo: "https://github.com/bex-co/site",
		Branch: "main", Commit: commit, CreatedAt: base, StartedAt: base.Add(2 * time.Second), CloneLines: appv1alpha1.CloneLinesNarration}
	svc := newService(nil, sampleApp("web"))
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{row}, nil }
	follower := svc.newProgressFollower(LogQuery{App: "web", Types: []string{LogTypeBuild}}, "web", progressContext{serviceType: appv1alpha1.TypeStaticSite})
	var got []string
	emit := func(e LogEntry) error { got = append(got, e.Message); return nil }
	tick := func() {
		t.Helper()
		if err := follower.emitReached(t.Context(), emit); err != nil {
			t.Fatal(err)
		}
	}
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)
	tick()
	tick()
	if slices.Contains(got, empty) {
		t.Fatalf("a clone still running emitted %q: %q", empty, got)
	}
	row.Status, row.FinishedAt = "live", base.Add(9*time.Second)
	tick()
	tick()
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	at := slices.Index(got, empty)
	if at < 0 || slices.Index(got[at+1:], empty) >= 0 || slices.Index(got, checkout) != at-1 {
		t.Fatalf("want the line once, right after %q: %q", checkout, got)
	}
}

// w6/223: a direct publish whose installation lost access logs Render's plain
// notice before Cloning from on REST, GraphQL and MCP (and the live tail),
// while a site whose grant holds logs no notice.
func TestDirectPublishLostAccessNoticeReadsTheSameOnRESTGraphQLAndMCP(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	notice := renderlog.Plain.Line(renderlog.LostRepoAccess)
	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))

	for name, accessLost := range map[string]bool{"lost access": true, "grant holds": false} {
		t.Run(name, func(t *testing.T) {
			d := DeployProgress{
				ID: "dep-site", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: base, StartedAt: base.Add(2 * time.Second), FinishedAt: base.Add(15 * time.Second),
				CloneLines: appv1alpha1.CloneLinesNarration, CloneAccessLost: accessLost,
			}
			app := sampleApp("site")
			app.Spec.Type, app.Spec.Image, app.Spec.Repo = appv1alpha1.TypeStaticSite, "", repo
			svc := newService(nil, app)
			svc.PodLogs, svc.PodLogsFollow = nil, nil
			svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{d}, nil }

			start, end := base.Add(-time.Second).Format(time.RFC3339), base.Add(time.Minute).Format(time.RFC3339)
			check := func(surface string, msgs []string) {
				t.Helper()
				ci := slices.Index(msgs, cloning)
				ni := slices.Index(msgs, notice)
				if ci < 0 {
					t.Fatalf("%s missing Cloning from: %q", surface, msgs)
				}
				if accessLost {
					if ni < 0 || ni != ci-1 {
						t.Fatalf("%s: want plain lost-access notice directly before Cloning from (notice=%d cloning=%d): %q", surface, ni, ci, msgs)
					}
				} else if ni >= 0 {
					t.Fatalf("%s: granted site must not log lost-access notice: %q", surface, msgs)
				}
			}

			// REST (also what `bex logs` reads)
			rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=site&type=build&direction=forward&startTime="+start+"&endTime="+end)
			var restEnv renderLogList
			if err := json.Unmarshal(rec.Body.Bytes(), &restEnv); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body, err)
			}
			var restMsgs []string
			for _, l := range restEnv.Logs {
				restMsgs = append(restMsgs, l.Message)
			}
			check("REST", restMsgs)

			// GraphQL (also what the dashboard reads)
			schema, err := gqlSchema(svc)
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			data := runQuery(t, schema, `{ logs(resource:"site", type:"build", direction:"forward", startTime:"`+start+`", endTime:"`+end+`") { logs { message } } }`)
			var gqlMsgs []string
			for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
				gqlMsgs = append(gqlMsgs, row.(map[string]any)["message"].(string))
			}
			check("GraphQL", gqlMsgs)
			if !slices.Equal(gqlMsgs, restMsgs) {
				t.Fatalf("GraphQL %q != REST %q", gqlMsgs, restMsgs)
			}

			// MCP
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
			t.Cleanup(func() { _ = cs.Close() })
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": []string{"site"}, "type": []string{LogTypeBuild}, "direction": "forward", "startTime": start, "endTime": end,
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
			check("MCP", mcpMsgs)
			if !slices.Equal(mcpMsgs, restMsgs) {
				t.Fatalf("MCP %q != REST %q", mcpMsgs, restMsgs)
			}

			// Live tail (progressFollower)
			follower := svc.newProgressFollower(LogQuery{App: "site", Types: []string{LogTypeBuild}}, "site", progressContext{serviceType: appv1alpha1.TypeStaticSite})
			var tailMsgs []string
			emit := func(e LogEntry) error { tailMsgs = append(tailMsgs, e.Message); return nil }
			if err := follower.emitReached(ctx, emit); err != nil {
				t.Fatal(err)
			}
			if err := follower.emitReached(ctx, emit); err != nil {
				t.Fatal(err)
			}
			check("tail", tailMsgs)
			if accessLost && slices.Index(tailMsgs[slices.Index(tailMsgs, notice)+1:], notice) >= 0 {
				t.Fatalf("tail emitted lost-access notice more than once: %q", tailMsgs)
			}
		})
	}
}

// w6/225: a direct static publish stamps `Cloning from` (and any lost-access
// notice) at CloneStartedAt and `Checking out commit` (and `Empty build
// command; skipping build`) at CloneCheckedOutAt on REST, GraphQL and MCP,
// clamps whole-second kubelet timestamps within [CreatedAt+1ms, FinishedAt],
// keeps d.StartedAt for a row an older operator wrote, and never re-emits
// `Cloning from` on a live tail when CloneStartedAt arrives after StartedAt.
// git's meters from the checkout (CloneCheckoutOutput, w41/034) come between
// `Cloning from` and `Checking out commit` at CloneCheckedOutAt, each one line
// of its updates as printed, as a build's clone step prints them (w41/025).
func TestDirectPublishStampsCloneLinesAtCloneStartAndCheckoutMoments(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	notice := renderlog.Plain.Line(renderlog.LostRepoAccess)
	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)
	fmtTime := func(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }
	stampOf := func(t *testing.T, entries []LogEntry, msg string) string {
		t.Helper()
		for _, e := range entries {
			if e.Message == msg {
				return e.Timestamp
			}
		}
		t.Fatalf("missing %q in %q", msg, entries)
		return ""
	}

	t.Run("recorded moments across REST, GraphQL and MCP", func(t *testing.T) {
		cloneStart := base.Add(4 * time.Second)
		cloneCheckout := base.Add(11 * time.Second)
		const (
			updating  = "Updating files:  50% (1/2)\rUpdating files: 100% (2/2)\rUpdating files: 100% (2/2), done."
			filtering = "Filtering content:  50% (1/2)\rFiltering content: 100% (2/2)\rFiltering content: 100% (2/2), 3.00 MiB | 1.50 MiB/s, done."
		)
		d := DeployProgress{
			ID: "dep-site", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: base, StartedAt: base.Add(2 * time.Second), FinishedAt: base.Add(18 * time.Second),
			CloneLines: appv1alpha1.CloneLinesNarration, CloneAccessLost: true,
			CloneStartedAt: cloneStart, CloneCheckedOutAt: cloneCheckout,
			CloneCheckoutOutput: updating + "\n" + filtering,
		}
		app := sampleApp("site")
		app.Spec.Type, app.Spec.Image, app.Spec.Repo = appv1alpha1.TypeStaticSite, "", repo
		svc := newService(nil, app)
		svc.PodLogs, svc.PodLogsFollow = nil, nil
		svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{d}, nil }

		start, end := base.Add(-time.Second).Format(time.RFC3339), base.Add(time.Minute).Format(time.RFC3339)
		check := func(surface string, entries []LogEntry) {
			t.Helper()
			if got := stampOf(t, entries, notice); got != fmtTime(cloneStart) {
				t.Errorf("%s lost-access timestamp = %s, want %s", surface, got, fmtTime(cloneStart))
			}
			if got := stampOf(t, entries, cloning); got != fmtTime(cloneStart) {
				t.Errorf("%s Cloning from timestamp = %s, want %s", surface, got, fmtTime(cloneStart))
			}
			if got := stampOf(t, entries, checkout); got != fmtTime(cloneCheckout) {
				t.Errorf("%s Checking out commit timestamp = %s, want %s", surface, got, fmtTime(cloneCheckout))
			}
			if got := stampOf(t, entries, empty); got != fmtTime(cloneCheckout) {
				t.Errorf("%s Empty build command timestamp = %s, want %s", surface, got, fmtTime(cloneCheckout))
			}
			for _, meter := range []string{updating, filtering} {
				if got := stampOf(t, entries, meter); got != fmtTime(cloneCheckout) {
					t.Errorf("%s %q timestamp = %s, want %s", surface, meter, got, fmtTime(cloneCheckout))
				}
			}
			at := func(msg string) int {
				return slices.IndexFunc(entries, func(e LogEntry) bool { return e.Message == msg })
			}
			if c, u, f, o := at(cloning), at(updating), at(filtering), at(checkout); c >= u || u >= f || f >= o {
				t.Errorf("%s has Cloning from at %d, Updating files at %d, Filtering content at %d, Checking out commit at %d; want them in that order", surface, c, u, f, o)
			}
		}

		// REST (also `bex logs`)
		rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=site&type=build&direction=forward&startTime="+start+"&endTime="+end)
		var restEnv renderLogList
		if err := json.Unmarshal(rec.Body.Bytes(), &restEnv); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body, err)
		}
		var restEntries []LogEntry
		for _, l := range restEnv.Logs {
			restEntries = append(restEntries, LogEntry{Timestamp: l.Timestamp, Message: l.Message})
		}
		check("REST", restEntries)

		// GraphQL (also the dashboard)
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		data := runQuery(t, schema, `{ logs(resource:"site", type:"build", direction:"forward", startTime:"`+start+`", endTime:"`+end+`") { logs { timestamp message } } }`)
		var gqlEntries []LogEntry
		for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
			m := row.(map[string]any)
			gqlEntries = append(gqlEntries, LogEntry{Timestamp: m["timestamp"].(string), Message: m["message"].(string)})
		}
		check("GraphQL", gqlEntries)
		if !slices.EqualFunc(gqlEntries, restEntries, func(a, b LogEntry) bool { return a.Timestamp == b.Timestamp && a.Message == b.Message }) {
			t.Fatalf("GraphQL %+v != REST %+v", gqlEntries, restEntries)
		}

		// MCP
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
		t.Cleanup(func() { _ = cs.Close() })
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
			"resource": []string{"site"}, "type": []string{LogTypeBuild}, "direction": "forward", "startTime": start, "endTime": end,
		}})
		if err != nil || res.IsError {
			t.Fatalf("list_logs: %v %+v", err, res)
		}
		var mcpEnv renderLogList
		rendertest.DecodeMCPText(t, res, &mcpEnv)
		var mcpEntries []LogEntry
		for _, l := range mcpEnv.Logs {
			mcpEntries = append(mcpEntries, LogEntry{Timestamp: l.Timestamp, Message: l.Message})
		}
		check("MCP", mcpEntries)
		if !slices.EqualFunc(mcpEntries, restEntries, func(a, b LogEntry) bool { return a.Timestamp == b.Timestamp && a.Message == b.Message }) {
			t.Fatalf("MCP %+v != REST %+v", mcpEntries, restEntries)
		}
	})

	t.Run("older operator row keeps d.StartedAt", func(t *testing.T) {
		d := DeployProgress{
			ID: "dep-old", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: base, StartedAt: base.Add(2 * time.Second), FinishedAt: base.Add(18 * time.Second),
			CloneLines: appv1alpha1.CloneLinesNarration,
		}
		lines := progressLines(d, progressContext{serviceType: appv1alpha1.TypeStaticSite})
		want := fmtTime(d.StartedAt)
		if got := stampOf(t, lines, cloning); got != want {
			t.Errorf("older Cloning from = %s, want %s", got, want)
		}
		if got := stampOf(t, lines, checkout); got != want {
			t.Errorf("older Checking out commit = %s, want %s", got, want)
		}
	})

	t.Run("clamping whole-second truncation and clock skew", func(t *testing.T) {
		created := base.Add(500 * time.Millisecond)
		finished := base.Add(10*time.Second + 200*time.Millisecond)
		d := DeployProgress{
			ID: "dep-clamp", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: created, StartedAt: base.Add(600 * time.Millisecond), FinishedAt: finished,
			CloneLines: appv1alpha1.CloneLinesNarration,
			// Truncated to whole second before CreatedAt; checkout skewed past FinishedAt.
			CloneStartedAt: base, CloneCheckedOutAt: base.Add(11 * time.Second),
		}
		lines := progressLines(d, progressContext{serviceType: appv1alpha1.TypeStaticSite})
		if got, want := stampOf(t, lines, cloning), fmtTime(created.Add(rolloutLineStep)); got != want {
			t.Errorf("clamped Cloning from = %s, want %s", got, want)
		}
		if got, want := stampOf(t, lines, checkout), fmtTime(finished); got != want {
			t.Errorf("clamped Checking out commit = %s, want %s", got, want)
		}
	})

	t.Run("live tail does not duplicate Cloning from when CloneStartedAt arrives later", func(t *testing.T) {
		cloneStart := base.Add(4 * time.Second)
		cloneCheckout := base.Add(9 * time.Second)
		row := DeployProgress{
			ID: "dep-tail", Status: deployStatusBuildInProgress, Built: true, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: base, StartedAt: base.Add(2 * time.Second),
			CloneLines: appv1alpha1.CloneLinesNarration, CloneAccessLost: true,
		}
		svc := newService(nil, sampleApp("site"))
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{row}, nil }
		follower := svc.newProgressFollower(LogQuery{App: "site", Types: []string{LogTypeBuild}}, "site", progressContext{serviceType: appv1alpha1.TypeStaticSite})
		var emitted []LogEntry
		emit := func(e LogEntry) error { emitted = append(emitted, e); return nil }
		tick := func() {
			t.Helper()
			if err := follower.emitReached(t.Context(), emit); err != nil {
				t.Fatal(err)
			}
		}

		// Tick 1: clone running with no recorded start -> holds clone narration (w6/229).
		tick()
		if slices.ContainsFunc(emitted, func(e LogEntry) bool { return e.Message == notice || e.Message == cloning }) {
			t.Fatalf("clone still running emitted clone lines: %+v", emitted)
		}
		// Tick 2: clone finishes before CloneStartedAt is stamped -> emits notice + Cloning from at d.StartedAt,
		// and Checking out commit + Empty build command at cloneCheckout.
		row.Status, row.CloneCheckedOutAt = "update_in_progress", cloneCheckout
		tick()
		// Tick 3: CloneStartedAt arrives while uploading -> idStamp keeps notice and Cloning from from re-emitting.
		row.CloneStartedAt = cloneStart
		tick()
		// Tick 4: live close -> emits live line, no duplicates.
		row.Status, row.FinishedAt = "live", base.Add(15*time.Second)
		tick()

		count := func(msg string) int {
			n := 0
			for _, e := range emitted {
				if e.Message == msg {
					n++
				}
			}
			return n
		}
		for _, msg := range []string{notice, cloning, checkout, empty} {
			if n := count(msg); n != 1 {
				t.Errorf("live tail emitted %q %d times, want 1: %+v", msg, n, emitted)
			}
		}
		if got := stampOf(t, emitted, checkout); got != fmtTime(cloneCheckout) {
			t.Errorf("live tail Checking out commit = %s, want %s", got, fmtTime(cloneCheckout))
		}
	})
}

// An update_failed direct publish whose clone never checked out lost its
// publish to infrastructure before the clone exited, so the log must not
// narrate `Checking out commit` or `Empty build command`: those lines assert
// a checkout that never ran. A failure after the checkout recorded its moment
// and keeps its lines, and older rows keep theirs.
func TestUpdateFailedWithoutACheckoutNarratesNoCheckout(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)
	msgs := func(d DeployProgress) []string {
		t.Helper()
		var out []string
		for _, e := range progressLines(d, progressContext{serviceType: appv1alpha1.TypeStaticSite}) {
			out = append(out, e.Message)
		}
		return out
	}
	newRow := func() DeployProgress {
		return DeployProgress{ID: "dep-site", Status: "update_failed", Built: true, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: base, StartedAt: base.Add(2 * time.Second), FinishedAt: base.Add(20 * time.Second),
			CloneLines: appv1alpha1.CloneLinesNarration}
	}
	t.Run("clone never started", func(t *testing.T) {
		got := msgs(newRow())
		if !slices.Contains(got, cloning) {
			t.Fatalf("want Cloning from in %q", got)
		}
		if slices.Contains(got, checkout) || slices.Contains(got, empty) {
			t.Fatalf("a publish that never checked out must not narrate it: %q", got)
		}
	})
	t.Run("clone started but infrastructure killed it before checkout", func(t *testing.T) {
		d := newRow()
		d.CloneStartedAt = base.Add(4 * time.Second)
		got := msgs(d)
		if !slices.Contains(got, cloning) {
			t.Fatalf("want Cloning from in %q", got)
		}
		if slices.Contains(got, checkout) || slices.Contains(got, empty) {
			t.Fatalf("a publish killed before checkout must not narrate it: %q", got)
		}
	})
	t.Run("failure after the checkout keeps its lines", func(t *testing.T) {
		d := newRow()
		d.CloneStartedAt = base.Add(4 * time.Second)
		d.CloneCheckedOutAt = base.Add(9 * time.Second)
		got := msgs(d)
		for _, want := range []string{cloning, checkout, empty} {
			if !slices.Contains(got, want) {
				t.Fatalf("want %q in %q", want, got)
			}
		}
	})
	t.Run("live tail emits no checkout for a publish that never checked out", func(t *testing.T) {
		row := newRow()
		row.Status, row.FinishedAt = deployStatusBuildInProgress, time.Time{}
		svc := newService(nil, sampleApp("site"))
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
			return []DeployProgress{row}, nil
		}
		follower := svc.newProgressFollower(LogQuery{App: "site", Types: []string{LogTypeBuild}}, "site", progressContext{serviceType: appv1alpha1.TypeStaticSite})
		var emitted []string
		emit := func(e LogEntry) error { emitted = append(emitted, e.Message); return nil }
		tick := func() {
			t.Helper()
			if err := follower.emitReached(t.Context(), emit); err != nil {
				t.Fatal(err)
			}
		}
		tick()
		tick()
		row.Status, row.FinishedAt = "update_failed", base.Add(20*time.Second)
		tick()
		tick()
		if slices.Contains(emitted, checkout) || slices.Contains(emitted, empty) {
			t.Fatalf("live tail must not narrate a checkout that never ran: %q", emitted)
		}
		if n := slices.Index(emitted, cloning); n < 0 || slices.Index(emitted[n+1:], cloning) >= 0 {
			t.Fatalf("live tail emits Cloning from once, want exactly one: %q", emitted)
		}
	})
}

// w3-routine/259: a follower reads a direct publish's `==> Cloning from` while
// its clone runs, once the row records its start, and `==> Checking out commit`
// and the empty build command line once it records the checkout, whatever the
// row's status. A release then handed to a native build repeats nothing.
func TestDirectPublishNarratesItsCloneAsItRuns(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)
	// tail is a follower and the row it reads; each step returns what one
	// more read sends.
	tail := func(t *testing.T) (*progressFollower, *DeployProgress, func(func(context.Context, func(LogEntry) error) error) []string) {
		row := &DeployProgress{ID: "dep-site", Status: deployStatusBuildInProgress, Built: true, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: base, StartedAt: base.Add(time.Second), CloneLines: appv1alpha1.CloneLinesNarration}
		svc := newService(nil, sampleApp("site"))
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return []DeployProgress{*row}, nil }
		follower := svc.newProgressFollower(LogQuery{App: "site", Types: []string{LogTypeBuild}}, "site", progressContext{serviceType: appv1alpha1.TypeStaticSite})
		return follower, row, func(read func(context.Context, func(LogEntry) error) error) []string {
			t.Helper()
			var got []string
			if err := read(t.Context(), func(e LogEntry) error { got = append(got, e.Message); return nil }); err != nil {
				t.Fatal(err)
			}
			return got
		}
	}
	want := func(t *testing.T, when string, got []string, lines ...string) {
		t.Helper()
		if !slices.Equal(got, lines) {
			t.Fatalf("%s the tail read %q, want %q", when, got, lines)
		}
	}

	t.Run("a publish that uploads its clone", func(t *testing.T) {
		follower, row, step := tail(t)
		want(t, "before the clone started", step(follower.emitReached))
		row.CloneStartedAt = base.Add(2 * time.Second)
		want(t, "as the clone runs", step(follower.emitReached), cloning)
		row.CloneCheckedOutAt = base.Add(20 * time.Second)
		want(t, "once the commit is checked out", step(follower.emitReached), checkout, empty)
		row.Status = "update_in_progress"
		want(t, "during the upload", step(follower.emitReached))
	})
	t.Run("a release handed to a native build", func(t *testing.T) {
		follower, row, step := tail(t)
		row.CloneStartedAt = base.Add(2 * time.Second)
		want(t, "as the clone runs", step(follower.emitReached), cloning)
		row.CloneLines = appv1alpha1.CloneLinesBuild
		want(t, "once the build took over", step(follower.emitReached))
	})
	t.Run("a tail that reached the build before the clone's start", func(t *testing.T) {
		follower, row, step := tail(t)
		want(t, "before the clone started", step(follower.emitReached))
		want(t, "as it attached to the build", step(func(_ context.Context, emit func(LogEntry) error) error {
			return follower.follow([]DeployProgress{*row}, "", emit)
		}))
		row.CloneLines, row.CloneStartedAt = appv1alpha1.CloneLinesBuild, base.Add(2*time.Second)
		want(t, "while the build streams", step(follower.emitStarted), cloning)
	})
}

// w6/229: a live tail (WebSocket followBuilds or SSE followBuildLogs) connected
// before the clone of a handed-over static site release reads `==> Cloning
// from` (and any lost-access notice) once: narrated as the direct publish
// clones, and left out by the native build's clone step (w3-routine/259). A
// direct publish that does not hand over streams its narrated clone and
// empty-build lines.
func TestLiveTailOfHandedOverAndDirectStaticPublishCloneLines(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	notice := renderlog.Plain.Line(renderlog.LostRepoAccess)
	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	installing := "==> Installing dependencies with npm..."
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)
	liveLine := "==> Your site is live 🎉"

	// Place timestamps slightly ahead of wall clock (and past buildQueuedCutoff)
	// so WebSocket followBuilds' q.Since = time.Now() keeps every line emitted
	// after subscribe.
	base := time.Now().UTC().Add(time.Minute)
	if base.Before(buildQueuedCutoff) {
		base = buildQueuedCutoff.Add(time.Hour)
	}

	readSSE := func(t *testing.T, url string) []string {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Accept", "text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("SSE: %v", err)
		}
		defer resp.Body.Close()
		var msgs []string
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line, ok := strings.CutPrefix(scanner.Text(), "data: ")
			if !ok {
				continue
			}
			var item renderLog
			if err := json.Unmarshal([]byte(line), &item); err == nil && item.ID != "" {
				msgs = append(msgs, item.Message)
			}
		}
		return msgs
	}

	readWS := func(t *testing.T, httpURL string, wantCount int) []string {
		t.Helper()
		wsURL := "ws" + strings.TrimPrefix(httpURL, "http")
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatalf("WS dial: %v", err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var msgs []string
		for len(msgs) < wantCount {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("WS read after %q: %v", msgs, err)
			}
			var item renderLog
			if err := json.Unmarshal(payload, &item); err != nil {
				t.Fatalf("WS frame %s: %v", payload, err)
			}
			msgs = append(msgs, item.Message)
		}
		return msgs
	}

	t.Run("handed-over release reads Cloning from and lost-access notice once on SSE and WebSocket", func(t *testing.T) {
		for _, transport := range []string{"SSE", "WebSocket"} {
			t.Run(transport, func(t *testing.T) {
				podName := appv1alpha1.BuildJobName("site", appv1alpha1.BuildRevision(1)) + "-aaaaa"
				buildLines := []string{
					base.Add(7*time.Second).Format(time.RFC3339Nano) + " " + checkout,
					base.Add(8*time.Second).Format(time.RFC3339Nano) + " " + installing,
					base.Add(9*time.Second).Format(time.RFC3339Nano) + " " + empty,
				}
				app := sampleApp("site")
				app.Spec.Type, app.Spec.Repo, app.Spec.Branch, app.Spec.Image = appv1alpha1.TypeStaticSite, repo, "main", ""
				svc := newService(map[string][]string{podName: buildLines}, app)
				svc.BuildNamespace = "builds"
				svc.BuildPodWaitInterval = 10 * time.Millisecond
				svc.BuildCloseWait = 500 * time.Millisecond

				var mu sync.Mutex
				polls := 0
				podCreated := false
				row := DeployProgress{
					ID: "dep-handover", Generation: 1, Status: deployStatusQueued, Built: true,
					Repo: repo, Branch: "main", Commit: commit, CreatedAt: base,
				}
				svc.DeployProgress = func(ctx context.Context, _ string, _ time.Time) ([]DeployProgress, error) {
					mu.Lock()
					defer mu.Unlock()
					polls++
					switch {
					case polls == 1:
						// Connected before the clone starts.
					case polls <= 3:
						// Direct publish clone is running; row is stamped narration.
						row.Status = deployStatusBuildInProgress
						row.StartedAt = base.Add(2 * time.Second)
						row.CloneLines = appv1alpha1.CloneLinesNarration
						row.CloneAccessLost = true
						row.CloneStartedAt = base.Add(3 * time.Second)
					case polls <= 5:
						// Hand-over: native build dispatched and pod starts; row
						// restamped build, with the clone's start kept.
						row.CloneLines = appv1alpha1.CloneLinesBuild
						if !podCreated {
							podCreated = true
							if err := svc.Client.Create(ctx, buildPodFor("site", podName, "builds", "clone", base.Add(5*time.Second))); err != nil {
								return nil, err
							}
						}
					default:
						// Build finished and published live.
						row.Status = "live"
						row.FinishedAt = base.Add(15 * time.Second)
					}
					return []DeployProgress{row}, nil
				}

				httpSrv := revalidationTestServer(svc)
				defer httpSrv.Close()
				url := httpSrv.URL + "/v1/logs/subscribe?resource=site&type=build"
				want := []string{notice, cloning, checkout, installing, empty, liveLine}

				var got []string
				if transport == "SSE" {
					got = readSSE(t, url)
				} else {
					got = readWS(t, url, len(want))
				}
				if !slices.Equal(got, want) {
					t.Fatalf("%s = %q, want %q", transport, got, want)
				}
			})
		}
	})

	t.Run("direct publish that does not hand over streams its narrated clone and empty-build lines on SSE and WebSocket", func(t *testing.T) {
		for _, transport := range []string{"SSE", "WebSocket"} {
			t.Run(transport, func(t *testing.T) {
				app := sampleApp("site")
				app.Spec.Type, app.Spec.Repo, app.Spec.Branch, app.Spec.Image = appv1alpha1.TypeStaticSite, repo, "main", ""
				svc := newService(nil, app)
				svc.BuildNamespace = "builds"
				svc.BuildPodWaitInterval = 10 * time.Millisecond
				svc.BuildCloseWait = 500 * time.Millisecond

				var mu sync.Mutex
				polls := 0
				row := DeployProgress{
					ID: "dep-direct", Generation: 1, Status: deployStatusQueued, Built: true,
					Repo: repo, Branch: "main", Commit: commit, CreatedAt: base,
				}
				svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
					mu.Lock()
					defer mu.Unlock()
					polls++
					switch {
					case polls == 1:
						// Connected before the clone starts.
					case polls <= 3:
						// Direct publish clone running.
						row.Status = deployStatusBuildInProgress
						row.StartedAt = base.Add(2 * time.Second)
						row.CloneLines = appv1alpha1.CloneLinesNarration
						row.CloneStartedAt = base.Add(3 * time.Second)
					case polls <= 5:
						// Clone exited 0 without handing over; upload running.
						row.Status = "update_in_progress"
						row.CloneCheckedOutAt = base.Add(6 * time.Second)
					default:
						// Upload finished; site is live.
						row.Status = "live"
						row.FinishedAt = base.Add(12 * time.Second)
					}
					return []DeployProgress{row}, nil
				}

				httpSrv := revalidationTestServer(svc)
				defer httpSrv.Close()
				url := httpSrv.URL + "/v1/logs/subscribe?resource=site&type=build"

				if transport == "SSE" {
					// SSE followBuildLogs stops once the row leaves build_in_progress,
					// having emitted the clone and empty-build lines on that transition.
					want := []string{cloning, checkout, empty}
					if got := readSSE(t, url); !slices.Equal(got, want) {
						t.Fatalf("SSE = %q, want %q", got, want)
					}
				} else {
					want := []string{cloning, checkout, empty, liveLine}
					if got := readWS(t, url, len(want)); !slices.Equal(got, want) {
						t.Fatalf("WebSocket = %q, want %q", got, want)
					}
				}
			})
		}
	})
}
