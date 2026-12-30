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
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deployLines groups a read's platform lines by the deploy they narrate: a
// build line by its build, and a rollout line, an app line that names no
// build (w6/m1166), by the newest of rows created at or before it.
func deployLines(entries []logs.LogEntry, rows ...store.Deploy) map[string][]logs.LogEntry {
	out := map[string][]logs.LogEntry{}
	for _, e := range entries {
		id := e.Labels[logs.LabelBuild]
		if at, err := time.Parse(time.RFC3339Nano, e.Timestamp); id == "" && err == nil {
			var newest time.Time
			for _, d := range rows {
				if !d.CreatedAt.After(at) && !d.CreatedAt.Before(newest) {
					id, newest = d.ID, d.CreatedAt
				}
			}
		}
		out[id] = append(out[id], e)
	}
	return out
}

type builtConformDeployStore struct {
	conformDeployStore
	built map[string]bool
}

func (s *builtConformDeployStore) BuiltDeployIDs(_ context.Context, _ string, _ int) (map[string]bool, error) {
	return s.built, nil
}

// w32/m608: the composition root wires each deploy row's own Repo and Branch
// into logs.DeployProgress, so switching a service's --repo, --branch, or
// --image preserves historical build progress lines and log IDs, pre-migration
// rows fall back to App.Spec, and GET /v1/services/{id}/deploys leaks no repo
// or branch fields.
func TestDeploySourceProgressHistoryKeepsEachDeploysOwnSource(t *testing.T) {
	const (
		repoA = "https://github.com/bex-co/bex"
		repoB = "https://github.com/expressjs/serve-static"
		img   = "docker.io/library/nginx:1.27-alpine"
	)
	base := time.Date(2026, 11, 24, 1, 0, 0, 0, time.UTC)
	at := func(sec int) *time.Time { ts := base.Add(time.Duration(sec) * time.Second); return &ts }

	depRepoA := store.Deploy{
		ID: "dep-repo-a", AppID: "web", Status: store.DeployDeactivated,
		Repo: repoA, Branch: "main", Commit: "1111111aaaa",
		CreatedAt: base, StartedAt: at(2), FinishedAt: at(20),
		Rollout: store.DeployRollout{StartedAt: at(15)},
	}
	depRepoB := store.Deploy{
		ID: "dep-repo-b", AppID: "web", Status: store.DeployDeactivated,
		Repo: repoB, Branch: "release", Commit: "",
		CreatedAt: *at(30), StartedAt: at(32), FinishedAt: at(50),
		Rollout: store.DeployRollout{StartedAt: at(45)},
	}
	depImage := store.Deploy{
		ID: "dep-image", AppID: "web", Status: store.DeployLive,
		Image:     img,
		CreatedAt: *at(60), StartedAt: at(62), FinishedAt: at(80),
		Rollout: store.DeployRollout{StartedAt: at(63)},
	}
	depLegacy := store.Deploy{
		ID: "dep-legacy", AppID: "web", Status: store.DeployDeactivated,
		Commit:    "2222222bbbb",
		CreatedAt: *at(-60), StartedAt: at(-58), FinishedAt: at(-40),
	}

	ds := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{"web": {depImage, depRepoB, depRepoA, depLegacy}}},
		built:              map[string]bool{depRepoA.ID: true, depRepoB.ID: true, depLegacy.ID: true},
	}

	query := func(repo, branch, image string) map[string][]logs.LogEntry {
		t.Helper()
		app := sampleApp("web")
		app.Spec.Repo = repo
		app.Spec.Branch = branch
		app.Spec.Image = image
		server := NewServer(&core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{
			DeployStore: ds,
			LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
		})
		entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{
			App: "web", Types: []string{logs.LogTypeApp, logs.LogTypeBuild},
			Since: base.Add(-2 * time.Minute), End: base.Add(2 * time.Minute),
		})
		if err != nil {
			t.Fatal(err)
		}
		return deployLines(entries, depImage, depRepoB, depRepoA, depLegacy)
	}

	// Read while the App is on repoA@main vs after switching to a prebuilt image.
	onRepoA := query(repoA, "main", "")
	onImage := query("", "", img)

	for _, id := range []string{depRepoA.ID, depRepoB.ID, depImage.ID} {
		if len(onRepoA[id]) == 0 || !slices.EqualFunc(onRepoA[id], onImage[id], func(a, b logs.LogEntry) bool {
			return a.Message == b.Message && a.Timestamp == b.Timestamp && a.Labels[logs.LabelInstance] == b.Labels[logs.LabelInstance]
		}) {
			t.Fatalf("%s drifted across source switch:\nonRepoA=%+v\nonImage=%+v", id, onRepoA[id], onImage[id])
		}
	}

	messages := func(entries []logs.LogEntry) []string {
		out := make([]string, len(entries))
		for i, e := range entries {
			out[i] = e.Message
		}
		return out
	}
	deployingLine := renderlog.PlatformStep.Line("Deploying...")

	if msgs := messages(onImage[depRepoA.ID]); !slices.Contains(msgs, "==> Build queued") ||
		!slices.Contains(msgs, "==> Building from "+repoA+"@1111111") ||
		!slices.Contains(msgs, deployingLine) {
		t.Fatalf("dep-repo-a after image switch = %q", msgs)
	}
	if msgs := messages(onImage[depRepoB.ID]); !slices.Contains(msgs, "==> Building from "+repoB+"@release") ||
		!slices.Contains(msgs, deployingLine) {
		t.Fatalf("dep-repo-b after image switch = %q", msgs)
	}
	if msgs := messages(onRepoA[depImage.ID]); msgs[0] != renderlog.PlatformStep.Line("Starting service...") {
		t.Fatalf("dep-image while App on repoA = %q", msgs)
	}
	if msgs := messages(onRepoA[depLegacy.ID]); !slices.Contains(msgs, "==> Building from "+repoA+"@2222222") {
		t.Fatalf("pre-migration fallback = %q", msgs)
	}

	// Public REST deploy list must expose neither repo nor branch (and stays
	// Render OpenAPI-conformant via serverWith/buildHandler).
	app := sampleApp("web")
	if app.Labels == nil {
		app.Labels = map[string]string{}
	}
	app.Labels[store.LabelAppID] = "web"
	app.Spec.Repo = repoA
	app.Spec.Branch = "main"
	h, _ := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{DeployStore: ds})
	rec := do(t, h, http.MethodGet, "/v1/services/web/deploys", testToken, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/services/web/deploys = %d %s", rec.Code, rec.Body)
	}
	var items []struct {
		Deploy map[string]any `json:"deploy"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil || len(items) == 0 {
		t.Fatalf("decode deploys (%d): %v %s", len(items), err, rec.Body)
	}
	for _, item := range items {
		if _, ok := item.Deploy["repo"]; ok {
			t.Fatalf("public deploy DTO leaked repo: %+v", item.Deploy)
		}
		if _, ok := item.Deploy["branch"]; ok {
			t.Fatalf("public deploy DTO leaked branch: %+v", item.Deploy)
		}
	}
}

// w32/127: the composition root tells the narrator which stored image is bex's
// own build (store.PlatformImage). A Git-backed service's restart and rollback
// rerun it, and their logs name no `<workspace>/<workspace>-<service>:gen-N@sha256:…`
// path, as no read of those deploys does: Render's `==> Deploying...` opens
// their rollout. An image-backed service's rollback still names its image.
func TestDeployLogNamesNoBuildAGitBackedDeployReruns(t *testing.T) {
	const (
		repo     = "https://github.com/bex-co/bex"
		commit   = "19a58e9a3e4af8d10d95faf95de40c90afb339e1"
		artifact = "zot.bex-registry.svc:5000/tea-ws/tea-ws-web:gen-1@sha256:4575b4172a9f6736e0db5f68dcb4cb40c25b21a67001b89a0fa19c934b0d58cb"
		whoami   = "docker.io/traefik/whoami:v1.10.3"
	)
	base := time.Date(2026, 12, 1, 16, 40, 0, 0, time.UTC)
	at := func(sec int) *time.Time { ts := base.Add(time.Duration(sec) * time.Second); return &ts }
	row := func(id, image, commit, trigger string, from int) store.Deploy {
		return store.Deploy{
			ID: id, AppID: "web", Status: store.DeployLive, Image: image, Commit: commit, Trigger: trigger,
			CreatedAt: *at(from), StartedAt: at(from), FinishedAt: at(from + 16),
			Rollout: store.DeployRollout{StartedAt: at(from + 1), WebConcurrency: 1},
		}
	}
	built := row("dep-built", artifact, commit, store.TriggerAPI, 0)
	built.Repo, built.Branch = repo, "main"
	restart := row("dep-restart", artifact, commit, store.TriggerRestart, 60)
	rollback := row("dep-rollback", artifact, "", store.TriggerRollback, 120)
	imageRollback := row("dep-image-rollback", whoami, "", store.TriggerRollback, 60)
	imageRollback.AppID = "img"
	ds := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{
			"web": {rollback, restart, built},
			"img": {imageRollback},
		}},
		built: map[string]bool{built.ID: true},
	}
	read := func(app *appv1alpha1.App) map[string][]string {
		t.Helper()
		server := NewServer(&core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{
			DeployStore: ds,
			LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
		})
		entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{
			App: app.Name, Types: []string{logs.LogTypeApp, logs.LogTypeBuild},
			Since: base.Add(-time.Minute), End: base.Add(5 * time.Minute),
		})
		if err != nil {
			t.Fatal(err)
		}
		byDeploy := map[string][]string{}
		for id, lines := range deployLines(entries, ds.byApp[app.Name]...) {
			for _, e := range lines {
				byDeploy[id] = append(byDeploy[id], e.Message)
			}
		}
		return byDeploy
	}
	deploying := renderlog.PlatformStep.Line("Deploying...")

	gitApp := sampleApp("web")
	gitApp.Spec.Image, gitApp.Spec.Repo, gitApp.Spec.Branch = "", repo, "main"
	onGit := read(gitApp)
	for _, id := range []string{built.ID, restart.ID, rollback.ID} {
		msgs := onGit[id]
		if !slices.Contains(msgs, deploying) {
			t.Errorf("%s = %q, want Render's %q", id, msgs, deploying)
		}
		for _, m := range msgs {
			if strings.Contains(m, "tea-ws-web:gen-1") {
				t.Errorf("%s names bex's own build: %q", id, m)
			}
		}
	}
	for _, id := range []string{restart.ID, rollback.ID} {
		if msgs := onGit[id]; len(msgs) == 0 || msgs[0] != "==> Deploy queued" {
			t.Errorf("%s = %q, want a deploy that ran no build", id, msgs)
		}
	}

	imgApp := sampleApp("img")
	imgApp.Spec.Image = whoami
	if msgs := read(imgApp)[imageRollback.ID]; !slices.Contains(msgs, "==> Deploying image "+whoami) || slices.Contains(msgs, deploying) {
		t.Errorf("image-backed rollback = %q, want its image named", msgs)
	}
}

// w6/m771: the composition root hands the narration how each deploy row's
// release was cloned, so a row whose build clone writes Render's clone lines
// reads no `==> Building from`, a direct static publish reads Render's two
// lines from its row and then its empty build command line (w6/m782), and a
// row an older operator built keeps bex's line.
func TestDeployProgressReadsEachDeploysCloneRecord(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/hello-go"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	at := func(sec int) *time.Time { ts := base.Add(time.Duration(sec) * time.Second); return &ts }
	row := func(id string, sec int, writer string, accessLost bool) store.Deploy {
		return store.Deploy{ID: id, AppID: "web", Status: store.DeployDeactivated, Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: *at(sec), StartedAt: at(sec + 2), FinishedAt: at(sec + 20), CloneLines: writer, CloneAccessLost: accessLost}
	}
	older := row("dep-older000000000000000", 0, "", false)
	built := row("dep-built000000000000000", 30, appv1alpha1.CloneLinesBuild, false)
	published := row("dep-published00000000000", 60, appv1alpha1.CloneLinesNarration, false)
	lostAccess := row("dep-lost0000000000000000", 90, appv1alpha1.CloneLinesNarration, true)
	timed := row("dep-timed000000000000000", 120, appv1alpha1.CloneLinesNarration, false)
	timed.CloneStartedAt = at(125)
	timed.CloneCheckedOutAt = at(131)
	const meter = "Filtering content:  50% (1/2)\rFiltering content: 100% (2/2)\rFiltering content: 100% (2/2), 3.00 MiB | 1.50 MiB/s, done."
	timed.CloneCheckoutOutput = meter
	ds := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{"web": {timed, lostAccess, published, built, older}}},
		built:              map[string]bool{older.ID: true, built.ID: true, published.ID: true, lostAccess.ID: true, timed.ID: true},
	}
	app := sampleApp("web")
	app.Spec.Image, app.Spec.Repo = "", repo
	server := NewServer(&core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{
		DeployStore: ds,
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{
		App: "web", Types: []string{logs.LogTypeBuild}, Since: base.Add(-time.Minute), End: base.Add(3 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	started := map[string][]string{}
	timedStamps := map[string]string{}
	// A deploy's build lines carry its build's bld- id (w6/m1167).
	for _, e := range entries {
		for _, d := range []store.Deploy{older, built, published, lostAccess} {
			if e.Labels[logs.LabelBuild] == store.DeployBuildID(d.ID) && e.Timestamp == d.StartedAt.UTC().Format(time.RFC3339Nano) {
				started[d.ID] = append(started[d.ID], e.Message)
			}
		}
		if e.Labels[logs.LabelBuild] == store.DeployBuildID(timed.ID) {
			timedStamps[e.Message] = e.Timestamp
		}
	}
	want := map[string][]string{
		older.ID: {"==> Building from " + repo + "@90aff00"},
		published.ID: {renderlog.BuildShell.Line("Cloning from " + repo),
			renderlog.BuildShell.Line("Checking out commit " + commit + " in branch main"),
			renderlog.BuildShell.Line("Empty build command; skipping build")}, // w6/m782
		lostAccess.ID: {renderlog.Plain.Line(renderlog.LostRepoAccess),
			renderlog.BuildShell.Line("Cloning from " + repo),
			renderlog.BuildShell.Line("Checking out commit " + commit + " in branch main"),
			renderlog.BuildShell.Line("Empty build command; skipping build")}, // w6/223
	}
	for _, id := range []string{older.ID, built.ID, published.ID, lostAccess.ID} {
		if !slices.Equal(started[id], want[id]) {
			t.Errorf("%s's lines at its start = %q, want %q", id, started[id], want[id])
		}
	}
	// w6/225: recorded clone start and checkout moments reach the deploy log.
	if got, want := timedStamps[renderlog.BuildShell.Line("Cloning from "+repo)], timed.CloneStartedAt.UTC().Format(time.RFC3339Nano); got != want {
		t.Errorf("dep-timed Cloning from timestamp = %q, want %q", got, want)
	}
	if got, want := timedStamps[renderlog.BuildShell.Line("Checking out commit "+commit+" in branch main")], timed.CloneCheckedOutAt.UTC().Format(time.RFC3339Nano); got != want {
		t.Errorf("dep-timed Checking out commit timestamp = %q, want %q", got, want)
	}
	if got, want := timedStamps[renderlog.BuildShell.Line("Empty build command; skipping build")], timed.CloneCheckedOutAt.UTC().Format(time.RFC3339Nano); got != want {
		t.Errorf("dep-timed Empty build command timestamp = %q, want %q", got, want)
	}
	// w41/034: git's meter from the checkout reaches it too, at the checkout.
	if got, want := timedStamps[meter], timed.CloneCheckedOutAt.UTC().Format(time.RFC3339Nano); got != want {
		t.Errorf("dep-timed git meter timestamp = %q, want %q", got, want)
	}
}
