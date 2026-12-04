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
// older operator built keeps the line it always had.
func TestProgressLinesFollowHowTheReleaseWasCloned(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/hello-go.git"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	cloning := renderlog.BuildShell.Line("Cloning from https://github.com/bex-co/hello-go")
	checkout := renderlog.BuildShell.Line("Checking out commit " + commit + " in branch main")
	missingDir := appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, "Publish directory dist does not exist!")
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
			row(appv1alpha1.CloneLinesNarration, "live", "", commit), []string{cloning, checkout}},
		"a direct publish missing its publish directory": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", missingDir, commit), []string{cloning, checkout}},
		"a direct publish that could not fetch": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "build_failed", `could not fetch "nope" from this service's repository`, commit), []string{cloning}},
		"a direct publish still cloning": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, deployStatusBuildInProgress, "", commit), []string{cloning}},
		"a direct publish of an unresolved tip": {appv1alpha1.TypeStaticSite,
			row(appv1alpha1.CloneLinesNarration, "live", "", ""), []string{cloning}},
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
			if tc.d.Status == "build_failed" && tc.d.FailureReason == missingDir {
				if at(lines, checkout) > at(lines, "==> Publish directory dist does not exist!") {
					t.Fatalf("the checkout must come before the publish step's failure: %q", lines)
				}
			}
		})
	}
}
