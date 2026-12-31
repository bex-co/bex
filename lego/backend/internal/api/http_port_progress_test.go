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

func TestHTTPPortProgressHistoryKeepsEachDeploysListener(t *testing.T) {
	at := time.Date(2026, 10, 28, 16, 0, 0, 0, time.UTC)
	oldEnd, newEnd := at.Add(-10*time.Minute), at
	old := store.Deploy{ID: "dep-rabbitmq", Status: store.DeployDeactivated, DetectedHTTPPort: 15672, CreatedAt: oldEnd.Add(-time.Minute), FinishedAt: &oldEnd, UpdatedAt: newEnd}
	latest := store.Deploy{ID: "dep-nginx", Status: store.DeployLive, DetectedHTTPPort: 80, CreatedAt: at.Add(-time.Minute), FinishedAt: &newEnd}
	app := sampleApp("web")
	// The App has already moved to a third image's candidate. Historical lines
	// must still come from their own deploy records rather than this port.
	app.Status.ImageNetwork = &appv1alpha1.ImageNetworkStatus{Image: "third@sha256:c", Revision: "rev-3", PrimaryPort: 9999, HTTPSelection: "http"}
	server := NewServer(&core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{"web": {latest, old}}},
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	// The confirmation is a rollout line, an app line (w6/m1166).
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{App: "web", Types: []string{logs.LogTypeApp}, Since: oldEnd.Add(5 * time.Minute), End: at.Add(5 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	owner := map[string]string{}
	for id, lines := range deployLines(entries, latest, old) {
		for _, e := range lines {
			owner[e.Timestamp+e.Message] = id
		}
	}
	wantOld := renderlog.PlatformSuccess.Line("Detected service running on port 15672")
	wantNew := renderlog.PlatformSuccess.Line("Detected service running on port 80")
	wantDocs := renderlog.PlatformSuccess.Line("Docs on specifying a port: https://bex.co/docs/platform/web-services#port-rules")
	found := map[string]logs.LogEntry{}
	docsByDeploy := map[string]logs.LogEntry{}
	for _, entry := range entries {
		if entry.Message == wantOld || entry.Message == wantNew {
			found[entry.Message] = entry
		}
		if entry.Message == wantDocs {
			docsByDeploy[owner[entry.Timestamp+entry.Message]] = entry
		}
		if strings.Contains(entry.Message, "9999") {
			t.Fatal("history borrowed the current candidate's listener")
		}
	}
	oldLine, newLine := found[wantOld], found[wantNew]
	if oldLine.Timestamp != oldEnd.Add(5*time.Minute).Format(time.RFC3339Nano) || newLine.Timestamp != newEnd.Add(5*time.Minute).Format(time.RFC3339Nano) || oldLine.Labels[logs.LabelBuild] != "" || newLine.Labels[logs.LabelBuild] != "" {
		t.Fatalf("historical narration=%v entries=%+v", found, entries)
	}
	if docsByDeploy[old.ID].Timestamp != oldEnd.Add(5*time.Minute).Format(time.RFC3339Nano) || docsByDeploy[latest.ID].Timestamp != newEnd.Add(5*time.Minute).Format(time.RFC3339Nano) {
		t.Fatalf("port docs narration=%v entries=%+v", docsByDeploy, entries)
	}
}

// w32/m567: the composition root hands the narration each deploy row's own
// record of where it went live, so a deploy's log names the URL it went live
// at, and a row with no record (an older deploy) ends at its live line.
func TestPrimaryURLBlockReadsEachDeploysOwnRecord(t *testing.T) {
	at := time.Date(2026, 11, 22, 16, 0, 0, 0, time.UTC)
	oldEnd, newEnd := at.Add(-time.Minute), at
	old := store.Deploy{ID: "dep-old", Status: store.DeployDeactivated, CreatedAt: at.Add(-2 * time.Minute), FinishedAt: &oldEnd}
	latest := store.Deploy{ID: "dep-new", Status: store.DeployLive, CreatedAt: at.Add(-time.Minute), FinishedAt: &newEnd,
		LiveURLs: []string{"https://shop.example", "https://web.onbex.co"}}
	server := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{"web": {latest, old}}},
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	// The block is the rollout's, app lines (w6/m1166).
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{App: "web", Types: []string{logs.LogTypeApp}, Since: at.Add(-3 * time.Minute), End: at.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	urls := map[string][]string{}
	for id, lines := range deployLines(entries, latest, old) {
		for _, e := range lines {
			if strings.Contains(e.Message, "Available at your primary URL ") {
				urls[id] = append(urls[id], e.Message)
			}
		}
	}
	if want := []string{renderlog.PlatformSuccess.Line("Available at your primary URL https://shop.example + 1 more domain")}; len(urls) != 1 || !slices.Equal(urls["dep-new"], want) {
		t.Fatalf("primary URL lines by deploy = %q, want only dep-new's %q", urls, want)
	}
}

// w32/m572: the composition root hands the narration each deploy row's own
// record of its pre-deploy step, so a failed step's log names its command and
// closes with its exit status, and a row with no record (an older deploy)
// keeps bex's line.
func TestPreDeployLinesReadEachDeploysOwnRecord(t *testing.T) {
	at := time.Date(2026, 11, 22, 11, 29, 32, 470000000, time.UTC)
	launched, container, settled := at.Add(-17*time.Second), at.Add(-5*time.Second).Truncate(time.Second), at.Add(-time.Second)
	code := int32(127)
	oldEnd := at.Add(-time.Hour)
	old := store.Deploy{ID: "dep-old00000000000000000", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, CreatedAt: oldEnd.Add(-time.Minute),
		FinishedAt: &oldEnd, FailureReason: "The pre-deploy command exited with code 1; check the pre-deploy logs"}
	latest := store.Deploy{ID: "dep-latest00000000000000", Status: store.DeployPreDeployFailed, PreDeployStatus: store.PreDeployFailed, CreatedAt: at.Add(-time.Minute),
		FinishedAt: &at, FailureReason: "The pre-deploy command exited with code 127; check the pre-deploy logs",
		PreDeployRun: store.DeployPreDeployRun{StartedAt: &launched, ContainerStartedAt: &container, FinishedAt: &settled,
			Command: "alembic upgrade head", Native: true, ExitCode: &code}}
	server := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{"web": {latest, old}}},
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{App: "web", Types: []string{logs.LogTypeBuild}, Since: oldEnd.Add(-time.Hour), End: at.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string][]string{}
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Message), "pre-deploy") || strings.Contains(e.Message, "Running '") || strings.Contains(e.Message, "Exited with") {
			// A deploy's build lines carry its build's bld- id (w6/m1167).
			lines[e.Labels[logs.LabelBuild]] = append(lines[e.Labels[logs.LabelBuild]], e.Message)
		}
	}
	want := []string{"==> Starting pre-deploy: alembic upgrade head", renderlog.Instance.Line("Running 'alembic upgrade head'"), "==> Pre-deploy has failed",
		renderlog.PlatformFailure.Line("Exited with status 127")}
	if got := lines["bld-latest00000000000000"]; !slices.Equal(got, want) {
		t.Fatalf("%s's step lines = %q, want %q", latest.ID, got, want)
	}
	if want := []string{"==> Pre-deploy failed: The pre-deploy command exited with code 1; check the pre-deploy logs"}; !slices.Equal(lines["bld-old00000000000000000"], want) {
		t.Fatalf("%s's step lines = %q, want bex's %q", old.ID, lines["bld-old00000000000000000"], want)
	}
}

// w32/m575: the composition root hands the narration whether each deploy
// row's instance names its start command itself, so a release on an image
// built since native-init does gets no narrated `==> Running '<command>'`,
// and a row whose image predates it, or that an older control plane wrote,
// keeps the line at each recorded start.
func TestRolloutRunningLineReadsEachDeploysOwnRecord(t *testing.T) {
	at := time.Date(2026, 11, 22, 23, 0, 0, 0, time.UTC)
	rollout := func(started time.Time, announces bool) store.DeployRollout {
		return store.DeployRollout{StartedAt: &started, Command: "node main.js", InstanceAnnounces: announces,
			AppStarts: []time.Time{started.Add(5 * time.Second).Truncate(time.Second)}}
	}
	oldEnd, newEnd := at.Add(-time.Minute), at
	old := store.Deploy{ID: "dep-old", Status: store.DeployDeactivated, CreatedAt: at.Add(-3 * time.Minute), FinishedAt: &oldEnd,
		Rollout: rollout(at.Add(-2*time.Minute), false)}
	latest := store.Deploy{ID: "dep-new", Status: store.DeployLive, CreatedAt: at.Add(-90 * time.Second), FinishedAt: &newEnd,
		Rollout: rollout(at.Add(-40*time.Second), true)}
	server := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{"web": {latest, old}}},
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	// A rollout's lines are app lines (w6/m1166).
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{App: "web", Types: []string{logs.LogTypeApp}, Since: at.Add(-4 * time.Minute), End: at.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	running := map[string][]string{}
	for id, lines := range deployLines(entries, latest, old) {
		for _, e := range lines {
			if strings.Contains(e.Message, "Running '") {
				running[id] = append(running[id], e.Message)
			}
		}
	}
	if want := []string{renderlog.Instance.Line("Running 'node main.js'")}; len(running) != 1 || !slices.Equal(running["dep-old"], want) {
		t.Fatalf("narrated Running lines by deploy = %q, want only dep-old's %q", running, want)
	}
}

// w6/m772, w6/227: the composition root hands the narration each deploy row's
// recorded restarts, including their sub-second ObservedAt stamp when set and
// keeping the whole-second start for a row an older control plane wrote; a row
// with none writes no such line.
func TestRestartLineReadsEachDeploysOwnRestarts(t *testing.T) {
	at := time.Date(2026, 12, 4, 21, 9, 0, 0, time.UTC)
	started, restart := at.Add(-40*time.Second), at.Add(-20*time.Second)
	observed := restart.Add(605123 * time.Microsecond)
	end := at
	latest := store.Deploy{ID: "dep-new", Status: store.DeployLive, CreatedAt: at.Add(-90 * time.Second), FinishedAt: &end,
		Rollout: store.DeployRollout{StartedAt: &started, AppStarts: []time.Time{at.Add(-30 * time.Second), restart},
			AppRestarts: []store.AppRestart{{At: restart, ObservedAt: observed, Instance: "srv-d4restart0000000000-mk74w"}}}}
	legacyEnd := at.Add(-30 * time.Second)
	legacyStarted, legacyRestart := at.Add(-75*time.Second), at.Add(-55*time.Second)
	legacy := store.Deploy{ID: "dep-legacy", Status: store.DeployLive, CreatedAt: at.Add(-100 * time.Second), FinishedAt: &legacyEnd,
		Rollout: store.DeployRollout{StartedAt: &legacyStarted, AppStarts: []time.Time{at.Add(-65 * time.Second), legacyRestart},
			AppRestarts: []store.AppRestart{{At: legacyRestart, Instance: "srv-d4restart0000000000-7gvr2"}}}}
	oldEnd := at.Add(-time.Minute)
	oldStarted := at.Add(-2 * time.Minute)
	old := store.Deploy{ID: "dep-old", Status: store.DeployDeactivated, CreatedAt: at.Add(-3 * time.Minute), FinishedAt: &oldEnd,
		Rollout: store.DeployRollout{StartedAt: &oldStarted, AppStarts: []time.Time{oldStarted.Add(5 * time.Second), oldStarted.Add(9 * time.Second)}}}
	server := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{
		DeployStore: &conformDeployStore{byApp: map[string][]store.Deploy{"web": {latest, legacy, old}}},
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	// A restart line is a rollout's app line labeled with the instance it
	// restarted (w6/m1166); the two deploys overlap, so each is told by its
	// instance.
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{App: "web", Types: []string{logs.LogTypeApp}, Since: at.Add(-4 * time.Minute), End: at.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	deployOf := map[string]string{"srv-d4restart0000000000-mk74w": latest.ID, "srv-d4restart0000000000-7gvr2": legacy.ID}
	restarted := map[string][]string{}
	for _, e := range entries {
		if strings.Contains(e.Message, " restarted") {
			id := deployOf[e.Labels[logs.LabelInstance]]
			restarted[id] = append(restarted[id], e.Message+" @ "+e.Timestamp)
		}
	}
	wantNew := []string{renderlog.PlatformWarning.Line("Instance srv-d4restart0000000000-mk74w restarted") + " @ " + observed.Format(time.RFC3339Nano)}
	wantLegacy := []string{renderlog.PlatformWarning.Line("Instance srv-d4restart0000000000-7gvr2 restarted") + " @ " + legacyRestart.Format(time.RFC3339Nano)}
	if len(restarted) != 2 || !slices.Equal(restarted["dep-new"], wantNew) || !slices.Equal(restarted["dep-legacy"], wantLegacy) {
		t.Fatalf("restart lines by deploy = %q, want dep-new=%q dep-legacy=%q", restarted, wantNew, wantLegacy)
	}
}
