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
	"slices"
	"strings"
	"testing"
	"time"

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
// directory the checkout did not hold (w6/219) write none.
func TestProgressLinesFollowHowTheReleaseWasCloned(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/hello-go.git"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	cloning := renderlog.BuildShell.Line("Cloning from https://github.com/bex-co/hello-go")
	checkout := renderlog.BuildShell.Line("Checking out commit " + commit + " in branch main")
	empty := "\x1b[34m\x1b[1m==>\x1b(B\x1b[m \x1b[1mEmpty build command; skipping build\x1b(B\x1b[m"
	missingDir := appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "Publish directory dist does not exist!")
	missingRoot := appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, renderlog.MissingRootDirectory("web")+"\n"+renderlog.RootDirectoryCdFailure("web"))
	// The native static build's own check, whose line its build log carries.
	handedOverMissingDir := appv1alpha1.FormatBuildFailed("publish directory", "Publish directory dist does not exist!")
	row := func(writer, status, reason, sha string) DeployProgress {
		d := DeployProgress{ID: "dep-1", Status: status, Built: true, Repo: repo, Branch: "main", Commit: sha,
			CreatedAt: base, StartedAt: base.Add(2 * time.Second), CloneLines: writer, FailureReason: reason}
		if status != deployStatusBuildInProgress {
			d.FinishedAt = base.Add(30 * time.Second)
		}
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
		"a direct publish that could not fetch": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", `could not fetch "nope" from this service's repository`, commit), []string{cloning}},
		"a direct publish still cloning": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, deployStatusBuildInProgress, "", commit), []string{cloning}},
		"a direct publish canceled": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, deployStatusCanceled, "", commit), []string{cloning}},
		"a direct publish of an unresolved tip": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "live", "", ""), []string{cloning, empty}},
		// w6/m786: a direct publish whose root directory holds a dependency
		// manifest hands its release to the native build, and its row is
		// restamped build: the build's log writes the clone lines, the
		// install, the empty build command line and the publish directory's
		// failure, so this log writes none of them.
		"a release the direct publish handed to the build": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesBuild, "live", "", commit), nil},
		"a handed-over release missing its publish directory": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesBuild, "build_failed", handedOverMissingDir, commit), nil},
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
