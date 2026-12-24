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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m988: each file a static deploy's publish left out gets one
// line naming its one cause, a name the store cannot hold or, since
// w8-routine/489, an entry with nothing to store; a directory left out whole
// once, and a record past its room counts the rest.
func TestSkippingLinesNameEachFileAndItsCause(t *testing.T) {
	got := skippingLines(Unpublished{More: 2, Files: []UnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: appv1alpha1.UnpublishedNotUTF8},
		{Path: `docs/\xff/`, Reason: appv1alpha1.UnpublishedNotUTF8},
		{Path: `a\x0ab.txt`, Reason: appv1alpha1.UnpublishedLineFeed},
		{Path: "dddd…dddd/f.txt", Reason: appv1alpha1.UnpublishedTooLong},
		{Path: "pipe", Reason: appv1alpha1.UnpublishedNotRegular},
		{Path: "locked.txt", Reason: appv1alpha1.UnpublishedUnreadable},
		{Path: "shut/", Reason: appv1alpha1.UnpublishedUnreadable},
		{Path: "later.txt", Reason: "aReasonOfALaterOperator"},
	}})
	want := []string{
		`==> Skipping caf\xe9-l1.txt: its name is not UTF-8, so it cannot be published`,
		`==> Skipping docs/\xff/ and everything in it: its name is not UTF-8, so it cannot be published`,
		`==> Skipping a\x0ab.txt: its name holds a line feed, so it cannot be published`,
		"==> Skipping dddd…dddd/f.txt: its path is too long, so it cannot be published",
		"==> Skipping pipe: it is not a regular file, so it cannot be published",
		"==> Skipping locked.txt: it cannot be read, so it cannot be published",
		"==> Skipping shut/ and everything in it: it cannot be read, so it cannot be published",
		"==> Skipping later.txt: it cannot be published",
		"==> Skipping 2 more files that cannot be published",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %q\nwant    %q", got, want)
	}
	if got := skippingLines(Unpublished{More: 1}); !slices.Equal(got, []string{"==> Skipping 1 more file that cannot be published"}) {
		t.Errorf("one more = %q", got)
	}
	if got := skippingLines(Unpublished{}); got != nil {
		t.Errorf("no record = %q, want no line", got)
	}
}

// w8-routine/m988: a static deploy whose publish left files out writes one
// `==> Skipping …` line per file right before `==> Your site is live 🎉`, the
// same on REST (what `bex logs` reads), GraphQL (what the dashboard reads),
// MCP and a live tail, for a native build and a direct publish alike, with
// no level, as the deploy's other platform lines. A site whose publish left
// nothing out writes no such line.
func TestSkippedFilesReadTheSameOnRESTGraphQLMCPAndTheTail(t *testing.T) {
	const (
		repo   = "https://github.com/bex-co/site"
		commit = "90aff00645fe42f60ab68fb4ce96e527c081c95c"
	)
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	live := "==> Your site is live 🎉"
	left := Unpublished{Files: []UnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: appv1alpha1.UnpublishedNotUTF8},
		{Path: `a\x0ab.txt`, Reason: appv1alpha1.UnpublishedLineFeed},
	}}

	for name, tc := range map[string]struct {
		cloneLines  string
		unpublished Unpublished
	}{
		"a native build":           {"", left},
		"a direct publish":         {appv1alpha1.CloneLinesNarration, left},
		"a site with no such file": {appv1alpha1.CloneLinesNarration, Unpublished{}},
	} {
		t.Run(name, func(t *testing.T) {
			d := DeployProgress{
				ID: "dep-site", Status: "update_in_progress", Built: true, Repo: repo, Branch: "main", Commit: commit,
				CreatedAt: base, StartedAt: base.Add(2 * time.Second), CloneLines: tc.cloneLines, Unpublished: tc.unpublished,
			}
			app := sampleApp("site")
			app.Spec.Type, app.Spec.Image, app.Spec.Repo = appv1alpha1.TypeStaticSite, "", repo
			svc := newService(nil, app)
			svc.PodLogs, svc.PodLogsFollow = nil, nil
			svc.History = func(context.Context, string, LogQuery) ([]LogEntry, error) { return nil, nil }
			row := func() []DeployProgress { return []DeployProgress{d} }
			svc.DeployProgress = func(context.Context, string, time.Time) ([]DeployProgress, error) { return row(), nil }

			// Live tail (progressFollower): nothing of them while the publish
			// runs, then each once with the close.
			ctx := context.Background()
			follower := svc.newProgressFollower(LogQuery{App: "site", Types: []string{LogTypeBuild}}, "site", progressContext{serviceType: appv1alpha1.TypeStaticSite})
			var tailMsgs []string
			emit := func(e LogEntry) error { tailMsgs = append(tailMsgs, e.Message); return nil }
			if err := follower.emitReached(ctx, emit); err != nil {
				t.Fatal(err)
			}
			if slices.ContainsFunc(tailMsgs, func(m string) bool { return strings.HasPrefix(m, "==> Skipping") }) {
				t.Fatalf("tail named a skipped file before the publish ended: %q", tailMsgs)
			}
			d.Status, d.FinishedAt = "live", base.Add(15*time.Second)
			for range 2 {
				if err := follower.emitReached(ctx, emit); err != nil {
					t.Fatal(err)
				}
			}

			start, end := base.Add(-time.Second).Format(time.RFC3339), base.Add(time.Minute).Format(time.RFC3339)
			want := skippingLines(tc.unpublished)
			check := func(surface string, msgs []string) {
				t.Helper()
				at := slices.Index(msgs, live)
				if at < len(want) || !slices.Equal(msgs[at-len(want):at], want) {
					t.Fatalf("%s: want %q right before %q: %q", surface, want, live, msgs)
				}
				if n := len(slices.DeleteFunc(slices.Clone(msgs), func(m string) bool { return !strings.HasPrefix(m, "==> Skipping") })); n != len(want) {
					t.Fatalf("%s: %d skip lines, want %d: %q", surface, n, len(want), msgs)
				}
			}
			check("tail", tailMsgs)

			// REST (also what `bex logs` reads)
			rec := serveREST(svc, http.MethodGet, "/v1/logs?resource=site&type=build&direction=forward&startTime="+start+"&endTime="+end)
			var restEnv renderLogList
			if err := json.Unmarshal(rec.Body.Bytes(), &restEnv); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body, err)
			}
			restMsgs := renderLogMessages(restEnv)
			for _, l := range restEnv.Logs {
				for _, label := range l.Labels {
					if strings.HasPrefix(l.Message, "==> Skipping") && label.Name == LabelLevel {
						t.Errorf("REST: a skip line carries level %q; the deploy's narrated lines carry none", label.Value)
					}
				}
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
			if !slices.Equal(gqlMsgs, restMsgs) {
				t.Fatalf("GraphQL %q != REST %q", gqlMsgs, restMsgs)
			}

			// MCP
			res, err := connectTestMCP(t, svc).CallTool(ctx, &mcp.CallToolParams{Name: "list_logs", Arguments: map[string]any{
				"resource": []string{"site"}, "type": []string{LogTypeBuild}, "direction": "forward", "startTime": start, "endTime": end,
			}})
			if err != nil || res.IsError {
				t.Fatalf("list_logs: %v %+v", err, res)
			}
			var mcpEnv renderLogList
			rendertest.DecodeMCPText(t, res, &mcpEnv)
			mcpMsgs := renderLogMessages(mcpEnv)
			if !slices.Equal(mcpMsgs, restMsgs) {
				t.Fatalf("MCP %q != REST %q", mcpMsgs, restMsgs)
			}
		})
	}
}
