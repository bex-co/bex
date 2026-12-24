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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w32/123: a build canceled two seconds in wrote `==> Downloading cache...`
// 0.7 s after its deploy's `==> Deploy canceled`, and every history read
// listed the verdict before it. The live tail sends the verdict once the
// build's stream has ended; a history read holds it after the build's last
// line too, on every page.

// The deploy of w32/123's repro (dep-dc7968fqpgac73dt8560): queued, building
// 1.4 s later, canceled 2.1 s into the build, and its build pod's cache phase
// printed 0.7 s after the cancel.
var (
	cancelCreated  = time.Date(2026, 12, 1, 9, 28, 1, 774218000, time.UTC)
	cancelStarted  = time.Date(2026, 12, 1, 9, 28, 3, 179292000, time.UTC)
	cancelFinished = time.Date(2026, 12, 1, 9, 28, 5, 310329000, time.UTC)
	cancelLateLine = time.Date(2026, 12, 1, 9, 28, 6, 9465000, time.UTC)
)

const (
	cancelRepo       = "https://github.com/render-examples/express-hello-world"
	cancelBuilding   = "==> Building from " + cancelRepo + "@039c347"
	downloadingCache = "==> Downloading cache..."
	deployCanceled   = "==> Deploy canceled"
	cancelWindowFrom = "2026-12-01T09:27:00Z"
	cancelWindowTo   = "2026-12-01T09:30:00Z"
	// The canceled deploy and the build it ran (store.DeployBuildID).
	cancelDeploy = "dep-cancel00000000000000"
	cancelBuild  = "bld-cancel00000000000000"
)

func canceledMidBuild() DeployProgress {
	return DeployProgress{ID: cancelDeploy, Generation: 7, Status: "canceled", Built: true, Commit: "039c347aaaa",
		CreatedAt: cancelCreated, StartedAt: cancelStarted, FinishedAt: cancelFinished}
}

// buildOutput is the store's stream of the build Job generation 7's pod,
// writing msg at each of stamps.
func buildOutput(msg string, stamps ...time.Time) fakeStream {
	ns := make([]int64, len(stamps))
	for i, at := range stamps {
		ns[i] = at.UnixNano()
	}
	return fakeStream{
		labels: map[string]string{"namespace": "default", "app": "web", "type": LogTypeBuild, "pod": buildPod(7, "prt0p")},
		stamps: ns,
		text:   func(int64) string { return msg },
	}
}

// canceledBuildService serves the App web, whose deploy row is row, over a
// store (Loki's query API) holding streams.
func canceledBuildService(t *testing.T, row DeployProgress, streams ...fakeStream) (*Service, *frontendLoki) {
	t.Helper()
	app := sampleApp("web")
	app.Spec.Repo = cancelRepo
	loki := newFrontendLoki(t, streams...)
	svc := newService(nil, app)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{row}, nil
	}
	return svc, loki
}

// buildReads counts the store reads that asked for one build Job's pods: the
// reads that look for a build's last line.
func buildReads(loki *frontendLoki) int {
	loki.mu.Lock()
	defer loki.mu.Unlock()
	n := 0
	for _, call := range loki.rangeCalls {
		if strings.Contains(call.Get("query"), `pod=~`) {
			n++
		}
	}
	return n
}

// onePage is the REST type=build read of the repro's window in one page.
func onePage(t *testing.T, svc *Service) []renderLog {
	t.Helper()
	return onePageOf(t, svc, "resource=web&type=build")
}

// onePageOf is the REST read query of the repro's window in one page.
func onePageOf(t *testing.T, svc *Service, query string) []renderLog {
	t.Helper()
	pages := walkLogPages(t, svc, query, cancelWindowFrom, cancelWindowTo, 100, DirectionForward)
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	return pages[0].Logs
}

func line(logs []renderLog, msg string) renderLog {
	for _, l := range logs {
		if l.Message == msg {
			return l
		}
	}
	return renderLog{}
}

func TestACanceledBuildsVerdictFollowsItsBuildsLastLineOnEveryPage(t *testing.T) {
	svc, loki := canceledBuildService(t, canceledMidBuild(), buildOutput(downloadingCache, cancelLateLine))
	oldestFirst := []string{"==> Build queued", cancelBuilding, downloadingCache, deployCanceled}

	for _, direction := range []string{DirectionForward, DirectionBackward} {
		want := slices.Clone(oldestFirst)
		if direction == DirectionBackward {
			slices.Reverse(want)
		}
		// Every page size puts the page break somewhere else, between the
		// late line and the verdict too.
		for limit := 1; limit <= len(want)+1; limit++ {
			var walked []string
			for _, page := range pageMessages(walkLogPages(t, svc, "resource=web&type=build", cancelWindowFrom, cancelWindowTo, limit, direction)) {
				walked = append(walked, page...)
			}
			if !slices.Equal(walked, want) {
				t.Errorf("%s pages of %d = %v, want %v", direction, limit, walked, want)
			}
		}
	}
	if buildReads(loki) == 0 {
		t.Error("no read looked for the canceled build's last line")
	}

	logs := onePage(t, svc)
	if got, want := line(logs, deployCanceled).Timestamp, "2026-12-01T09:28:06.010465Z"; got != want {
		t.Errorf("the verdict reads at %s, want %s, a millisecond after the build's last line", got, want)
	}

	// GraphQL's logs and MCP's list_logs read the same page.
	schema, err := gqlSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(runQuery(t, schema, `{ logs(resource:"web", type:"build", direction:"forward", startTime:"`+cancelWindowFrom+`", endTime:"`+cancelWindowTo+`", limit:100) { hasMore logs { message } } }`)["logs"])
	var viaGraphQL wirePage
	if err := json.Unmarshal(raw, &viaGraphQL); err != nil {
		t.Fatal(err)
	}
	result, err := mcpLogsClient(t, svc).CallTool(context.Background(), &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
		"resource": []string{"web"}, "type": []string{LogTypeBuild}, "direction": DirectionForward,
		"startTime": cancelWindowFrom, "endTime": cancelWindowTo, "limit": 100}})
	if err != nil || result.IsError {
		t.Fatalf("MCP list_logs = %+v, %v", result, err)
	}
	var viaMCP wirePage
	if err := json.Unmarshal([]byte(result.Content[0].(*mcp.TextContent).Text), &viaMCP); err != nil {
		t.Fatal(err)
	}
	for surface, page := range map[string]wirePage{"GraphQL": viaGraphQL, "MCP": viaMCP} {
		var got []string
		for _, row := range page.Logs {
			got = append(got, row.Message)
		}
		if !slices.Equal(got, oldestFirst) {
			t.Errorf("%s page = %v, want %v", surface, got, oldestFirst)
		}
	}
}

// The held verdict is the line the live tail sent at the close and a read
// made before the late line reached the store listed there: all three name it
// by one id, so a client that merges them shows it once.
func TestAHeldVerdictKeepsTheIDItHasAtTheClose(t *testing.T) {
	held, _ := canceledBuildService(t, canceledMidBuild(), buildOutput(downloadingCache, cancelLateLine))
	early, _ := canceledBuildService(t, canceledMidBuild())

	tail := progressEntry(cancelDeploy, cancelFinished, deployCanceled)
	setLogEntryResource(&tail, "web")
	atClose := line(onePage(t, early), deployCanceled)
	moved := line(onePage(t, held), deployCanceled)
	if atClose.Timestamp != "2026-12-01T09:28:05.310329Z" {
		t.Errorf("before the late line is stored the verdict reads at %s, want the close", atClose.Timestamp)
	}
	if moved.Timestamp == atClose.Timestamp {
		t.Fatalf("the verdict was not held after the late line: %s", moved.Timestamp)
	}
	if moved.ID != atClose.ID || moved.ID != logID(tail) {
		t.Errorf("held verdict id %q, at the close %q, the tail's %q: want one id", moved.ID, atClose.ID, logID(tail))
	}
}

// A build whose last line came before the cancel leaves the verdict where it
// was: its moment and its id.
func TestAVerdictAfterTheBuildsLastLineKeepsItsMoment(t *testing.T) {
	svc, _ := canceledBuildService(t, canceledMidBuild(), buildOutput(downloadingCache, cancelFinished.Add(-500*time.Millisecond)))
	logs := onePage(t, svc)
	var got []string
	for _, l := range logs {
		got = append(got, l.Message)
	}
	if want := []string{"==> Build queued", cancelBuilding, downloadingCache, deployCanceled}; !slices.Equal(got, want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
	verdict := progressEntry(cancelDeploy, cancelFinished, deployCanceled)
	setLogEntryResource(&verdict, "web")
	if l := line(logs, deployCanceled); l.Timestamp != verdict.Timestamp || l.ID != logID(verdict) {
		t.Errorf("verdict = %s %s, want %s %s", l.Timestamp, l.ID, verdict.Timestamp, logID(verdict))
	}
}

// Only a deploy canceled while its build ran can have its build write after
// it closed. A failed build's verdict is written after its Job ended, a
// rollout or pre-deploy step follows a build that ended, and a deploy canceled
// before its build started has no build: none of them is looked for, and each
// keeps its verdict at its close, even with a build line after it. A cancel
// during the rollout, and a deploy with no build, close with an app line
// (w6/m1166), which type=app reads.
func TestOnlyABuildStoppedByItsCancelIsLookedFor(t *testing.T) {
	late := buildOutput("late", cancelLateLine)
	const build, app = "resource=web&type=build", "resource=web&type=app"
	for name, tc := range map[string]struct {
		row     func(*DeployProgress)
		verdict string
		read    string
	}{
		"a failed build": {func(d *DeployProgress) { d.Status = "build_failed" }, "==> Build failed", build},
		"canceled during its rollout": {func(d *DeployProgress) {
			d.RolloutStartedAt = cancelFinished.Add(-time.Second)
		}, deployCanceled, app},
		"canceled during its pre-deploy step": {func(d *DeployProgress) {
			d.PreDeploy = PreDeployRun{Status: "canceled", StartedAt: cancelFinished.Add(-time.Second), Command: "./migrate"}
		}, deployCanceled, build},
		"canceled before its build started": {func(d *DeployProgress) { d.StartedAt = time.Time{} }, deployCanceled, build},
		"canceled with no build":            {func(d *DeployProgress) { d.Built = false }, deployCanceled, app},
	} {
		t.Run(name, func(t *testing.T) {
			row := canceledMidBuild()
			tc.row(&row)
			svc, loki := canceledBuildService(t, row, late)
			logs := onePageOf(t, svc, tc.read)
			if n := buildReads(loki); n != 0 {
				t.Errorf("%d reads looked for the build's last line, want none", n)
			}
			if got := line(logs, tc.verdict).Timestamp; got != "2026-12-01T09:28:05.310329Z" {
				t.Errorf("%q reads at %s, want its close (lines %v)", tc.verdict, got, logs)
			}
		})
	}
}

// A window that opens between the close and the held verdict lists the
// deploy's build, as its read returns the verdict. A build line names no
// instance (w6/m1163), so none is listed.
func TestBuildDiscoveryFindsAHeldVerdict(t *testing.T) {
	svc, _ := canceledBuildService(t, canceledMidBuild(), buildOutput(downloadingCache, cancelLateLine))
	svc.LabelValues = func(context.Context, string, string, LogQuery) ([]string, error) { return nil, nil }
	q := LogQuery{App: "web", Types: []string{LogTypeBuild}, Since: cancelLateLine, End: cancelLateLine.Add(time.Minute)}

	entries, err := svc.QueryLogs(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	var read []string
	for _, e := range entries {
		read = append(read, e.Message)
	}
	if !slices.Equal(read, []string{downloadingCache, deployCanceled}) {
		t.Fatalf("read = %v, want the late line and the verdict", read)
	}
	got, err := svc.LogLabelValues(context.Background(), LabelBuild, q)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got, cancelBuild) {
		t.Errorf("builds = %v, want %s among them", got, cancelBuild)
	}
	if got, err := svc.LogLabelValues(context.Background(), LabelInstance, q); err != nil || len(got) != 0 {
		t.Errorf("instances = %v (%v), want none", got, err)
	}
}

// A Build Source build canceled while it ran closes `==> Build canceled` after
// its build's last line too.
func TestACanceledBuildSourceBuildClosesAfterItsLastLine(t *testing.T) {
	ws := "tea-d0000000000000000001"
	bdsID := ids.New(ids.BuildSource)
	dep := ids.New(ids.Deploy)
	carrier := sampleBuildSourceCarrier(ws, bdsID, "mono-builds", cancelRepo)
	pod := appv1alpha1.BuildJobName(carrier.Name, appv1alpha1.BuildRevision(3)) + "-aaaaa"
	loki := newFrontendLoki(t, fakeStream{
		labels: map[string]string{"namespace": ws, "app": carrier.Name, "app_id": bdsID, "type": LogTypeBuild, "pod": pod},
		stamps: []int64{cancelLateLine.UnixNano()},
		text:   func(int64) string { return downloadingCache },
	})
	svc := newService(nil, carrier)
	svc.History = NewLokiSource(loki.srv.URL, loki.srv.Client())
	svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
		return []DeployProgress{{ID: dep, Generation: 3, Status: "canceled", Commit: "039c347aaaa",
			CreatedAt: cancelCreated, StartedAt: cancelStarted, FinishedAt: cancelFinished}}, nil
	}
	entries, err := svc.QueryLogs(context.Background(), LogQuery{App: bdsID, Types: []string{LogTypeBuild},
		Since: cancelCreated.Add(-time.Minute), End: cancelCreated.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Message)
	}
	if want := []string{"==> Build queued", cancelBuilding, downloadingCache, "==> Build canceled"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("lines = %v, want %v", got, want)
	}
}
