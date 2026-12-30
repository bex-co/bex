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
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/226: Git deploys created on or after buildQueuedCutoff omit bex's own
// `==> Build queued` line (for both service builds and Build Source builds) so
// their build logs open with Render's clone or cache line; deploys created
// before the cutoff keep theirs. Active queued-wait reasons still narrate
// while queued and vanish once the deploy starts; a rollback to an image keeps
// `==> Deploy queued`.
func TestBuildQueuedOmittedAfterCutoffAndKeptBefore(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/hello-go"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	before := buildQueuedCutoff.Add(-time.Second)
	atCutoff := buildQueuedCutoff
	after := buildQueuedCutoff.Add(time.Hour)

	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)
	notice := renderlog.Plain.Line(renderlog.LostRepoAccess)
	wsWait := buildWait{Reason: appv1alpha1.ReasonBuildQueued, Message: workspaceCapMessage}
	wsWaitLine := "==> Waiting for a build slot: this workspace has 2/2 builds running"

	msgs := func(entries []LogEntry) []string {
		out := make([]string, 0, len(entries))
		for _, e := range entries {
			out = append(out, e.Message)
		}
		return out
	}

	bdsDep := ids.New(ids.Deploy)
	for name, tc := range map[string]struct {
		d    DeployProgress
		pc   progressContext
		want []string
	}{
		"service build before cutoff keeps Build queued": {
			d: DeployProgress{
				ID: "dep-before", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: before, StartedAt: before.Add(2 * time.Second), FinishedAt: before.Add(20 * time.Second),
				CloneLines: appv1alpha1.CloneLinesBuild,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService},
			want: []string{"==> Build queued", rendersLive},
		},
		"service build at cutoff omits Build queued": {
			d: DeployProgress{
				ID: "dep-at", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: atCutoff, StartedAt: atCutoff.Add(2 * time.Second), FinishedAt: atCutoff.Add(20 * time.Second),
				CloneLines: appv1alpha1.CloneLinesBuild,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService},
			want: []string{rendersLive},
		},
		"service build after cutoff omits Build queued": {
			d: DeployProgress{
				ID: "dep-after", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: after, StartedAt: after.Add(2 * time.Second), FinishedAt: after.Add(20 * time.Second),
				CloneLines: appv1alpha1.CloneLinesBuild,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService},
			want: []string{rendersLive},
		},
		"direct static publish before cutoff opens with Build queued then Cloning from": {
			d: DeployProgress{
				ID: "dep-site-before", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: before, StartedAt: before.Add(2 * time.Second), FinishedAt: before.Add(15 * time.Second),
				CloneLines: appv1alpha1.CloneLinesNarration,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeStaticSite},
			want: []string{"==> Build queued", cloning, checkout, empty, "==> Your site is live 🎉"},
		},
		"direct static publish after cutoff opens with Cloning from": {
			d: DeployProgress{
				ID: "dep-site-after", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: after, StartedAt: after.Add(2 * time.Second), FinishedAt: after.Add(15 * time.Second),
				CloneLines: appv1alpha1.CloneLinesNarration,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeStaticSite},
			want: []string{cloning, checkout, empty, "==> Your site is live 🎉"},
		},
		"direct static publish after cutoff with lost access opens with notice then Cloning from": {
			d: DeployProgress{
				ID: "dep-site-lost", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: after, StartedAt: after.Add(2 * time.Second), FinishedAt: after.Add(15 * time.Second),
				CloneLines: appv1alpha1.CloneLinesNarration, CloneAccessLost: true,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeStaticSite},
			want: []string{notice, cloning, checkout, empty, "==> Your site is live 🎉"},
		},
		"queued service build after cutoff with no wait emits no lines": {
			d: DeployProgress{
				ID: "dep-queued-silent", Status: deployStatusQueued, Repo: repo, Branch: "main",
				CreatedAt: after,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService},
			want: []string{},
		},
		"queued service build after cutoff keeps build-slot wait line without Build queued": {
			d: DeployProgress{
				ID: "dep-queued-wait", Status: deployStatusQueued, Repo: repo, Branch: "main",
				CreatedAt: after,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService, wait: wsWait},
			want: []string{wsWaitLine},
		},
		"in-flight service build after cutoff drops wait line and emits no Build queued": {
			d: DeployProgress{
				ID: "dep-building", Status: deployStatusBuildInProgress, Built: true, Repo: repo, Branch: "main",
				CreatedAt: after, StartedAt: after.Add(5 * time.Second), CloneLines: appv1alpha1.CloneLinesBuild,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService, wait: wsWait},
			want: []string{},
		},
		"Build Source before cutoff keeps Build queued": {
			d: DeployProgress{
				ID: bdsDep, Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: before, StartedAt: before.Add(2 * time.Second), FinishedAt: before.Add(20 * time.Second),
				CloneLines: appv1alpha1.CloneLinesBuild,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeBuildSource},
			want: []string{"==> Build queued", "==> Build succeeded 🎉"},
		},
		"Build Source after cutoff omits Build queued": {
			d: DeployProgress{
				ID: bdsDep, Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: after, StartedAt: after.Add(2 * time.Second), FinishedAt: after.Add(20 * time.Second),
				CloneLines: appv1alpha1.CloneLinesBuild,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeBuildSource},
			want: []string{"==> Build succeeded 🎉"},
		},
		"Build Source canceled while queued after cutoff omits Build queued": {
			d: DeployProgress{
				ID: bdsDep, Status: deployStatusCanceled, Repo: repo, Branch: "main",
				CreatedAt: after, FinishedAt: after.Add(4 * time.Second),
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeBuildSource},
			want: []string{"==> Build canceled"},
		},
		"Build Source queued after cutoff keeps wait line without Build queued": {
			d: DeployProgress{
				ID: bdsDep, Status: deployStatusQueued, Repo: repo, Branch: "main",
				CreatedAt: after,
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeBuildSource, wait: wsWait},
			want: []string{wsWaitLine},
		},
		"rollback to a prebuilt image after cutoff keeps Deploy queued": {
			d: DeployProgress{
				ID: "dep-image", Status: "live", Rollback: true, Image: "docker.io/library/nginx:1.27",
				CreatedAt: after, StartedAt: after.Add(2 * time.Second), FinishedAt: after.Add(10 * time.Second),
			},
			pc:   progressContext{serviceType: appv1alpha1.TypeWebService},
			want: []string{"==> Deploy queued", "==> Deploying image docker.io/library/nginx:1.27", rendersLive},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := msgs(progressLines(tc.d, tc.pc))
			if !slices.Equal(got, tc.want) {
				t.Fatalf("progressLines = %q, want %q", got, tc.want)
			}
		})
	}
}

// w6/226: on REST (and `bex logs`), GraphQL (and the dashboard), MCP, SSE and
// WebSocket live tail, a post-cutoff Git deploy opens with Render's cache or
// clone line with no `==> Build queued` anywhere, while a pre-cutoff deploy
// still opens with `==> Build queued`.
func TestGitDeployLogOpensWithCloneOrCacheLineAcrossSurfaces(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/hello-go"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	downloadingCache := renderlog.BuildShell.Line("Downloading cache...")
	cloning := renderlog.BuildShell.Line(renderlog.CloningFrom(repo))
	checkout := renderlog.BuildShell.Line(renderlog.CheckingOutCommit(commit, "main"))
	empty := renderlog.BuildShell.Line(renderlog.EmptyBuildCommand)

	readAllHistorySurfaces := func(t *testing.T, svc *Service, resource string, start, end time.Time) map[string][]string {
		t.Helper()
		s, e := start.UTC().Format(time.RFC3339), end.UTC().Format(time.RFC3339)

		// REST (also what `bex logs` reads)
		rec := serveREST(svc, http.MethodGet, "/v1/logs?resource="+resource+"&type=build&direction=forward&startTime="+s+"&endTime="+e)
		var restEnv renderLogList
		if err := json.Unmarshal(rec.Body.Bytes(), &restEnv); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body, err)
		}
		var restMsgs []string
		for _, l := range restEnv.Logs {
			restMsgs = append(restMsgs, l.Message)
		}

		// GraphQL (also what the dashboard reads)
		schema, err := gqlSchema(svc)
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		data := runQuery(t, schema, `{ logs(resource:"`+resource+`", type:"build", direction:"forward", startTime:"`+s+`", endTime:"`+e+`") { logs { message } } }`)
		var gqlMsgs []string
		for _, row := range data["logs"].(map[string]any)["logs"].([]any) {
			gqlMsgs = append(gqlMsgs, row.(map[string]any)["message"].(string))
		}

		// MCP list_logs
		mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(mcpSrv)
		serverT, clientT := mcp.NewInMemoryTransports()
		ctx := context.Background()
		if _, err := mcpSrv.Connect(ctx, serverT, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
			"resource": []string{resource}, "type": []string{LogTypeBuild}, "direction": "forward", "startTime": s, "endTime": e,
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

		return map[string][]string{"REST": restMsgs, "GraphQL": gqlMsgs, "MCP": mcpMsgs}
	}

	t.Run("cached Git build after cutoff opens with Downloading cache then Cloning from on every surface", func(t *testing.T) {
		opened := time.Now().UTC()
		if opened.Before(buildQueuedCutoff) {
			opened = buildQueuedCutoff.Add(time.Hour)
		}
		soon := func(d time.Duration) time.Time { return opened.Add(d) }
		created := soon(30 * time.Minute)
		started := soon(31 * time.Minute)
		cacheAt := soon(31*time.Minute + 100*time.Millisecond)
		cloneAt := soon(31*time.Minute + 130*time.Millisecond)
		checkoutAt := soon(31*time.Minute + 2*time.Second)
		finished := soon(32 * time.Minute)

		row := DeployProgress{
			ID: "dep-cached", Generation: 2, Status: "live", Built: true,
			Repo: repo, Branch: "main", Commit: commit,
			CreatedAt: created, StartedAt: started, FinishedAt: finished,
			CloneLines: appv1alpha1.CloneLinesBuild,
		}
		app := sampleApp("web")
		app.Spec.Repo, app.Spec.Branch, app.Spec.Image = repo, "main", ""

		podLines := []string{
			cacheAt.Format(time.RFC3339Nano) + " " + downloadingCache,
			cloneAt.Format(time.RFC3339Nano) + " " + cloning,
			checkoutAt.Format(time.RFC3339Nano) + " " + checkout,
		}
		svc := newService(map[string][]string{"bld-web-gen-2-a": podLines}, app)
		svc.BuildNamespace = "builds"
		svc.BuildPodWaitInterval = 10 * time.Millisecond
		svc.BuildCloseWait = 20 * time.Millisecond
		svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) {
			return []LogEntry{
				{Timestamp: cacheAt.Format(time.RFC3339Nano), Message: downloadingCache, Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: "bld-web-gen-2-a"}},
				{Timestamp: cloneAt.Format(time.RFC3339Nano), Message: cloning, Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: "bld-web-gen-2-a"}},
				{Timestamp: checkoutAt.Format(time.RFC3339Nano), Message: checkout, Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: "bld-web-gen-2-a"}},
			}, nil
		}
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
			return []DeployProgress{row}, nil
		}

		// The live line is the rollout's, an app line (w6/m1166).
		want := []string{downloadingCache, cloning, checkout}
		for surface, got := range readAllHistorySurfaces(t, svc, "web", created.Add(-time.Second), finished.Add(time.Second)) {
			if slices.Contains(got, "==> Build queued") {
				t.Fatalf("%s unexpectedly emitted Build queued: %q", surface, got)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("%s = %q, want %q", surface, got, want)
			}
		}

		// SSE and WebSocket live tails (row is build_in_progress while pod streams,
		// so neither tail emits Build queued ahead of the pod's opening cache/clone lines).
		liveRow := row
		liveRow.Status = deployStatusBuildInProgress
		liveRow.FinishedAt = time.Time{}
		svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
			return []DeployProgress{liveRow}, nil
		}
		ctx := context.Background()
		if err := svc.Client.Create(ctx, buildPodFor("web", "bld-web-gen-2-a", "builds", "clone", opened)); err != nil {
			t.Fatal(err)
		}
		httpSrv := revalidationTestServer(svc)
		defer httpSrv.Close()

		sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, httpSrv.URL+"/v1/logs/subscribe?resource=web&type=build", nil)
		if err != nil {
			t.Fatal(err)
		}
		sseReq.Header.Set("Accept", "text/event-stream")
		sseResp, err := http.DefaultClient.Do(sseReq)
		if err != nil {
			t.Fatalf("SSE: %v", err)
		}
		defer sseResp.Body.Close()
		var sseMsgs []string
		scanner := bufio.NewScanner(sseResp.Body)
		for scanner.Scan() {
			line, ok := strings.CutPrefix(scanner.Text(), "data: ")
			if !ok {
				continue
			}
			var item renderLog
			if err := json.Unmarshal([]byte(line), &item); err == nil && item.ID != "" {
				sseMsgs = append(sseMsgs, item.Message)
			}
		}
		wantStream := []string{downloadingCache, cloning, checkout}
		if slices.Contains(sseMsgs, "==> Build queued") || !slices.Equal(sseMsgs, wantStream) {
			t.Fatalf("SSE = %q, want %q with no Build queued", sseMsgs, wantStream)
		}

		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(httpSrv.URL, "http")+"/v1/logs/subscribe?resource=web&type=build", nil)
		if err != nil {
			t.Fatalf("WS dial: %v", err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var wsMsgs []string
		for len(wsMsgs) < len(wantStream) {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("WS waiting after %q: %v", wsMsgs, err)
			}
			var item renderLog
			if err := json.Unmarshal(payload, &item); err != nil {
				t.Fatalf("WS frame %s: %v", payload, err)
			}
			wsMsgs = append(wsMsgs, item.Message)
		}
		if slices.Contains(wsMsgs, "==> Build queued") || !slices.Equal(wsMsgs, wantStream) {
			t.Fatalf("WebSocket = %q, want %q with no Build queued", wsMsgs, wantStream)
		}
	})

	t.Run("direct static publish after cutoff opens with Cloning from; before cutoff keeps Build queued", func(t *testing.T) {
		after := buildQueuedCutoff.Add(2 * time.Hour)
		before := buildQueuedCutoff.Add(-2 * time.Hour)

		for name, tc := range map[string]struct {
			created time.Time
			want    []string
		}{
			"after cutoff": {
				created: after,
				want:    []string{cloning, checkout, empty, "==> Your site is live 🎉"},
			},
			"before cutoff": {
				created: before,
				want:    []string{"==> Build queued", cloning, checkout, empty, "==> Your site is live 🎉"},
			},
		} {
			t.Run(name, func(t *testing.T) {
				row := DeployProgress{
					ID: "dep-site", Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
					CreatedAt: tc.created, StartedAt: tc.created.Add(2 * time.Second), FinishedAt: tc.created.Add(15 * time.Second),
					CloneLines: appv1alpha1.CloneLinesNarration,
				}
				app := sampleApp("site")
				app.Spec.Type, app.Spec.Repo, app.Spec.Image = appv1alpha1.TypeStaticSite, repo, ""
				svc := newService(nil, app)
				svc.PodLogs, svc.PodLogsFollow = nil, nil
				svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
				svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
					return []DeployProgress{row}, nil
				}

				for surface, got := range readAllHistorySurfaces(t, svc, "site", tc.created.Add(-time.Second), tc.created.Add(time.Minute)) {
					if !slices.Equal(got, tc.want) {
						t.Fatalf("%s = %q, want %q", surface, got, tc.want)
					}
				}
			})
		}
	})

	t.Run("Build Source after cutoff opens with Cloning from; before cutoff keeps Build queued", func(t *testing.T) {
		after := buildQueuedCutoff.Add(2 * time.Hour)
		before := buildQueuedCutoff.Add(-2 * time.Hour)

		for name, tc := range map[string]struct {
			created time.Time
			want    []string
		}{
			"after cutoff": {
				created: after,
				want:    []string{cloning, checkout, "==> Build succeeded 🎉"},
			},
			"before cutoff": {
				created: before,
				want:    []string{"==> Build queued", cloning, checkout, "==> Build succeeded 🎉"},
			},
		} {
			t.Run(name, func(t *testing.T) {
				bdsID := ids.New(ids.BuildSource)
				depID := ids.New(ids.Deploy)
				cloneAt := tc.created.Add(2 * time.Second)
				checkoutAt := tc.created.Add(4 * time.Second)
				row := DeployProgress{
					ID: depID, Generation: 1, Status: "live", Built: true, Repo: repo, Branch: "main", Commit: commit,
					CreatedAt: tc.created, StartedAt: tc.created.Add(time.Second), FinishedAt: tc.created.Add(15 * time.Second),
					CloneLines: appv1alpha1.CloneLinesBuild,
				}
				carrier := sampleBuildSourceCarrier("default", bdsID, "mono-builds", repo)
				podName := appv1alpha1.BuildJobName(carrier.Name, appv1alpha1.BuildRevision(1)) + "-aaaaa"
				svc := newService(nil, carrier)
				svc.PodLogs, svc.PodLogsFollow = nil, nil
				svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) {
					return []LogEntry{
						{Timestamp: cloneAt.Format(time.RFC3339Nano), Message: cloning, Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: podName}},
						{Timestamp: checkoutAt.Format(time.RFC3339Nano), Message: checkout, Labels: map[string]string{LabelType: LogTypeBuild, LabelInstance: podName}},
					}, nil
				}
				svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) {
					return []DeployProgress{row}, nil
				}

				for surface, got := range readAllHistorySurfaces(t, svc, bdsID, tc.created.Add(-time.Second), tc.created.Add(time.Minute)) {
					if !slices.Equal(got, tc.want) {
						t.Fatalf("%s = %q, want %q", surface, got, tc.want)
					}
				}
			})
		}
	})
}
