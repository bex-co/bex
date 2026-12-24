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

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// TestKeysetCursorScopingPG pins w34-routine/157 on real Postgres across all 7
// keyset-paginated list methods: a cursor belonging to another workspace,
// another sibling resource, or a hidden row (shell job, feed_only audit row,
// pending/deleted/unbound attachment, another member's automation under
// createdBy) must never resolve as an existence or timestamp ordering oracle
// and must always yield an empty page, while in-scope cursors keep paging.
func TestKeysetCursorScopingPG(t *testing.T) {
	st := openLifecyclePG(t)
	ctx := context.Background()
	wsA := lifecycleTenant(t, st, "cursor-scope-a")
	wsB := lifecycleTenant(t, st, "cursor-scope-b")
	t.Cleanup(func() {
		_, _ = st.Pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id IN ($1, $2)`, wsA.ID, wsB.ID)
		_, _ = st.Pool.Exec(context.Background(), `DELETE FROM agent_session_attachments WHERE workspace_id IN ($1, $2)`, wsA.ID, wsB.ID)
	})

	base := time.Now().UTC().Truncate(time.Microsecond)
	t0 := base.Add(-4 * time.Hour)
	t1 := base.Add(-3 * time.Hour)
	t2 := base.Add(-2 * time.Hour)
	t3 := base.Add(-1 * time.Hour)

	setCreatedAt := func(t *testing.T, table, id string, at time.Time) {
		t.Helper()
		if _, err := st.Pool.Exec(ctx, fmt.Sprintf(`UPDATE %s SET created_at = $2 WHERE id = $1`, table), id, at); err != nil {
			t.Fatalf("set %s.created_at: %v", table, err)
		}
	}

	t.Run("ListDeploys", func(t *testing.T) {
		mkApp := func(wsID, name string) App {
			a, err := st.CreateApp(ctx, App{
				TenantID: wsID, Name: name, Image: "nginx:1", Type: "web_service",
				Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
			})
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
		appA1 := mkApp(wsA.ID, "app-a1")
		appA2 := mkApp(wsA.ID, "app-a2")
		appB := mkApp(wsB.ID, "app-b")

		mkDeploy := func(appID string, gen int64, at time.Time) Deploy {
			d, err := st.CreateDeploy(ctx, appID, "api", "nginx:1", gen, CommitInfo{}, "owner")
			if err != nil {
				t.Fatal(err)
			}
			setCreatedAt(t, "deploys", d.ID, at)
			return d
		}
		dA1 := mkDeploy(appA1.ID, 1, t1)
		dA2 := mkDeploy(appA1.ID, 2, t2)
		dAOtherSvc := mkDeploy(appA2.ID, 1, t3)
		dB := mkDeploy(appB.ID, 1, t3)

		page, err := st.ListDeploys(ctx, appA1.ID, DeployFilter{Cursor: dA2.ID, Limit: 10})
		if err != nil || len(page) != 1 || page[0].ID != dA1.ID {
			t.Fatalf("in-scope cursor = %+v (err %v), want [%s]", page, err, dA1.ID)
		}
		for name, foreign := range map[string]string{
			"other service in same workspace": dAOtherSvc.ID,
			"other workspace":                 dB.ID,
		} {
			got, err := st.ListDeploys(ctx, appA1.ID, DeployFilter{Cursor: foreign, Limit: 10})
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %s returned %d rows (err %v), want empty page", name, foreign, len(got), err)
			}
		}
		// The position a REST cursor carries looks no row up: another
		// service's deploy's (created_at, id) pages from it, as on Render
		// (w6/m1165), and one between two deploys starts after it.
		for name, tc := range map[string]struct {
			at   time.Time
			id   string
			want []string
		}{
			"another service's deploy": {t3, dAOtherSvc.ID, []string{dA2.ID, dA1.ID}},
			"this service's newest":    {t2, dA2.ID, []string{dA1.ID}},
			"between the two":          {t1.Add(time.Minute), "dep-any", []string{dA1.ID}},
			"before the oldest":        {t0, "dep-any", nil},
		} {
			got, err := st.ListDeploys(ctx, appA1.ID, DeployFilter{After: core.KeysetCursor{At: tc.at, Key: tc.id}, Cursor: dB.ID, Limit: 10})
			var gotIDs []string
			for _, d := range got {
				gotIDs = append(gotIDs, d.ID)
			}
			if err != nil || !slices.Equal(gotIDs, tc.want) {
				t.Errorf("%s: position (%s, %s) = %v (err %v), want %v", name, tc.at, tc.id, gotIDs, err, tc.want)
			}
		}
	})

	t.Run("ListJobs", func(t *testing.T) {
		mkJob := func(wsID, svcName, kind string, at time.Time) Job {
			j, err := st.CreateJob(ctx, Job{
				ID: ids.New(ids.Job), ServiceName: svcName, TenantID: wsID,
				StartCommand: "echo hi", PlanID: "starter", Status: JobSucceeded, Kind: kind,
			})
			if err != nil {
				t.Fatal(err)
			}
			setCreatedAt(t, "jobs", j.ID, at)
			return j
		}
		jA1 := mkJob(wsA.ID, "svc-a", JobKindCommand, t1)
		jA2 := mkJob(wsA.ID, "svc-a", JobKindCommand, t2)
		jAShell := mkJob(wsA.ID, "svc-a", JobKindShell, t3)
		jAOtherSvc := mkJob(wsA.ID, "svc-other", JobKindCommand, t3)
		jB := mkJob(wsB.ID, "svc-a", JobKindCommand, t3)

		page, err := st.ListJobs(ctx, "svc-a", wsA.ID, JobListFilter{Cursor: jA2.ID, Limit: 10})
		if err != nil || len(page) != 1 || page[0].ID != jA1.ID {
			t.Fatalf("in-scope cursor = %+v (err %v), want [%s]", page, err, jA1.ID)
		}
		for name, foreign := range map[string]string{
			"same service shell job":          jAShell.ID,
			"other service in same workspace": jAOtherSvc.ID,
			"other workspace same svc name":   jB.ID,
		} {
			got, err := st.ListJobs(ctx, "svc-a", wsA.ID, JobListFilter{Cursor: foreign, Limit: 10})
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %s returned %d rows (err %v), want empty page", name, foreign, len(got), err)
			}
		}
	})

	t.Run("ListAuditEvents", func(t *testing.T) {
		rec := func(wsID, verb string, at time.Time, feedOnly bool) string {
			err := st.Record(ctx, core.AuditEvent{
				Caller: "owner", CallerMethod: "session", Verb: verb,
				Resource: core.WorkspaceObject(wsID), Outcome: core.AuditAllowed,
				At: at, FeedOnly: feedOnly,
			})
			if err != nil {
				t.Fatal(err)
			}
			var id string
			if err := st.Pool.QueryRow(ctx,
				`SELECT id FROM audit_events WHERE workspace_id = $1 AND verb = $2 AND at = $3`,
				wsID, verb, at,
			).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}
		aA1 := rec(wsA.ID, "apps.List", t1, false)
		aA2 := rec(wsA.ID, "apps.Get", t2, false)
		aAFeedNew := rec(wsA.ID, "secrets.PatchEnvironment", t3, true)
		aAFeedOld := rec(wsA.ID, "secrets.PatchEnvironment", t0, true)
		aBNew := rec(wsB.ID, "apps.List", t3, false)
		aBOld := rec(wsB.ID, "apps.Get", t0, false)

		descPage, err := st.ListAuditEvents(ctx, wsA.ID, AuditFilter{Cursor: aA2, Limit: 10})
		if err != nil || len(descPage) != 1 || descPage[0].ID != aA1 {
			t.Fatalf("in-scope DESC cursor = %+v (err %v), want [%s]", descPage, err, aA1)
		}
		ascPage, err := st.ListAuditEvents(ctx, wsA.ID, AuditFilter{Cursor: aA1, Limit: 10, OldestFirst: true})
		if err != nil || len(ascPage) != 1 || ascPage[0].ID != aA2 {
			t.Fatalf("in-scope ASC cursor = %+v (err %v), want [%s]", ascPage, err, aA2)
		}
		for name, tc := range map[string]struct {
			cursor      string
			oldestFirst bool
		}{
			"other workspace DESC": {aBNew, false},
			"other workspace ASC":  {aBOld, true},
			"feed_only DESC":       {aAFeedNew, false},
			"feed_only ASC":        {aAFeedOld, true},
		} {
			got, err := st.ListAuditEvents(ctx, wsA.ID, AuditFilter{Cursor: tc.cursor, Limit: 10, OldestFirst: tc.oldestFirst})
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %s returned %d rows (err %v), want empty page", name, tc.cursor, len(got), err)
			}
		}
	})

	t.Run("SandboxExecutions", func(t *testing.T) {
		stamp := time.Now().UnixNano()
		sbx1 := fmt.Sprintf("sbx-scope-1-%d", stamp)
		sbx2 := fmt.Sprintf("sbx-scope-2-%d", stamp)
		rec := func(wsID, sbxID, suffix string, at time.Time) string {
			id := fmt.Sprintf("exe-scope-%d-%s", stamp, suffix)
			if err := st.RecordSandboxExecution(ctx, SandboxExecution{
				ID: id, WorkspaceID: wsID, SandboxID: sbxID,
				Type: "runs", Operation: "stream", Command: "echo", Subject: "owner", StartedAt: at,
			}); err != nil {
				t.Fatal(err)
			}
			return id
		}
		eA1 := rec(wsA.ID, sbx1, "a1", t1)
		eA2 := rec(wsA.ID, sbx1, "a2", t2)
		eAOtherBox := rec(wsA.ID, sbx2, "a-other", t3)
		eB := rec(wsB.ID, sbx1, "b", t3)

		page, err := st.SandboxExecutions(ctx, wsA.ID, sbx1, eA2, 10)
		if err != nil || len(page) != 1 || page[0].ID != eA1 {
			t.Fatalf("in-scope cursor = %+v (err %v), want [%s]", page, err, eA1)
		}
		for name, foreign := range map[string]string{
			"other sandbox in same workspace": eAOtherBox,
			"other workspace same sandbox id": eB,
		} {
			got, err := st.SandboxExecutions(ctx, wsA.ID, sbx1, foreign, 10)
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %s returned %d rows (err %v), want empty page", name, foreign, len(got), err)
			}
		}
	})

	t.Run("ListAgentSessionAttachments", func(t *testing.T) {
		future := time.Now().Add(time.Hour)
		mkSession := func(wsID string) AgentSession {
			sess, err := st.CreateAgentSession(ctx, AgentSession{WorkspaceID: wsID, InitialPrompt: "task"})
			if err != nil {
				t.Fatal(err)
			}
			return sess
		}
		sessA1 := mkSession(wsA.ID)
		sessA2 := mkSession(wsA.ID)
		sessB := mkSession(wsB.ID)

		mkOutput := func(wsID, sessID string, ready bool, at time.Time) string {
			id := ids.New(ids.AgentAttachment)
			if err := st.BeginAgentAttachment(ctx, AgentAttachment{
				ID: id, WorkspaceID: wsID, SessionID: sessID, Turn: 1, Direction: AgentAttachmentOutput,
				Name: "out.txt", MediaType: "text/plain", SizeBytes: 1,
				ObjectKey: wsID + "/" + id, CreatedBy: "agent",
			}); err != nil {
				t.Fatal(err)
			}
			if ready {
				if _, err := st.ReadyAgentAttachment(ctx, id, "deadbeef", future); err != nil {
					t.Fatal(err)
				}
			}
			setCreatedAt(t, "agent_session_attachments", id, at)
			return id
		}
		attA1 := mkOutput(wsA.ID, sessA1.ID, true, t1)
		attA2 := mkOutput(wsA.ID, sessA1.ID, true, t2)
		attAPending := mkOutput(wsA.ID, sessA1.ID, false, t0)
		attADeleted := mkOutput(wsA.ID, sessA1.ID, true, t0)
		if err := st.RetireAgentAttachment(ctx, attADeleted, false); err != nil {
			t.Fatal(err)
		}
		attAUnbound := insertUpload(t, st, wsA.ID, "alice", 1, future).ID
		setCreatedAt(t, "agent_session_attachments", attAUnbound, t0)
		attAOtherSess := mkOutput(wsA.ID, sessA2.ID, true, t0)
		attB := mkOutput(wsB.ID, sessB.ID, true, t0)

		page, err := st.ListAgentSessionAttachments(ctx, sessA1.ID, AgentAttachmentListQuery{Cursor: attA1, Limit: 10})
		if err != nil || len(page) != 1 || page[0].ID != attA2 {
			t.Fatalf("in-scope cursor = %+v (err %v), want [%s]", page, err, attA2)
		}
		for name, foreign := range map[string]string{
			"same session pending":            attAPending,
			"same session deleted":            attADeleted,
			"same workspace unbound":          attAUnbound,
			"other session in same workspace": attAOtherSess,
			"other workspace":                 attB,
		} {
			got, err := st.ListAgentSessionAttachments(ctx, sessA1.ID, AgentAttachmentListQuery{Cursor: foreign, Limit: 10})
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %s returned %d rows (err %v), want empty page", name, foreign, len(got), err)
			}
		}
	})

	t.Run("ListAgentAutomations", func(t *testing.T) {
		mkAuto := func(wsID, name, creator string, at time.Time) AgentAutomation {
			a := newAutomation(wsID, name, nil)
			a.CreatedBy = creator
			created, err := st.CreateAgentAutomation(ctx, a)
			if err != nil {
				t.Fatal(err)
			}
			setCreatedAt(t, "agent_automations", created.ID, at)
			return created
		}
		autA1 := mkAuto(wsA.ID, "auto-a1", "alice", t1)
		autA2 := mkAuto(wsA.ID, "auto-a2", "alice", t2)
		autABob := mkAuto(wsA.ID, "auto-bob", "bob", t3)
		autB := mkAuto(wsB.ID, "auto-b", "alice", t3)

		page, err := st.ListAgentAutomations(ctx, wsA.ID, "", autABob.ID, 10)
		if err != nil || len(page) != 2 || page[0].ID != autA2.ID || page[1].ID != autA1.ID {
			t.Fatalf("in-scope workspace cursor = %+v (err %v), want [%s %s]", page, err, autA2.ID, autA1.ID)
		}
		minePage, err := st.ListAgentAutomations(ctx, wsA.ID, "alice", autA2.ID, 10)
		if err != nil || len(minePage) != 1 || minePage[0].ID != autA1.ID {
			t.Fatalf("in-scope mine cursor = %+v (err %v), want [%s]", minePage, err, autA1.ID)
		}
		for name, tc := range map[string]struct {
			createdBy string
			cursor    string
		}{
			"other workspace unfiltered": {"", autB.ID},
			"other workspace mine=true":  {"alice", autB.ID},
			"other member mine=true":     {"alice", autABob.ID},
		} {
			got, err := st.ListAgentAutomations(ctx, wsA.ID, tc.createdBy, tc.cursor, 10)
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %s returned %d rows (err %v), want empty page", name, tc.cursor, len(got), err)
			}
		}
	})

	t.Run("ListBlueprintSyncs", func(t *testing.T) {
		bpA1 := lifecycleBlueprint(t, st, wsA, "bp-a1")
		bpA2 := lifecycleBlueprint(t, st, wsA, "bp-a2")
		bpB := lifecycleBlueprint(t, st, wsB, "bp-b")

		commit := "0123456789abcdef0123456789abcdef01234567"
		mkSync := func(bpID string, at time.Time) string {
			s, err := st.InsertBlueprintSync(ctx, BlueprintSync{
				BlueprintID: bpID, CommitID: commit, State: BlueprintSyncStateSuccess,
				StartedAt: at, CompletedAt: &at,
			})
			if err != nil {
				t.Fatal(err)
			}
			return s.ID
		}
		mkWaiting := func(bpID string, at time.Time) string {
			p, err := st.InsertPlannedBlueprintSync(ctx, PlannedBlueprintSync{
				BlueprintSync: BlueprintSync{BlueprintID: bpID, CommitID: commit, State: BlueprintSyncStateCreated, StartedAt: at},
				Path:          "render.yaml", PlanActions: json.RawMessage(`[]`),
			})
			if err != nil {
				t.Fatal(err)
			}
			return p.ID
		}

		sA1 := mkSync(bpA1.ID, t1)
		sA2 := mkSync(bpA1.ID, t2)
		sA1Waiting := mkWaiting(bpA1.ID, t3)
		sA2Applied := mkSync(bpA2.ID, t3)
		sA2Waiting := mkWaiting(bpA2.ID, t3)
		sBApplied := mkSync(bpB.ID, t3)
		sBWaiting := mkWaiting(bpB.ID, t3)

		page, err := st.ListBlueprintSyncs(ctx, bpA1.ID, sA2, 10)
		if err != nil || len(page) != 1 || page[0].ID != sA1 {
			t.Fatalf("in-scope cursor = %+v (err %v), want [%s]", page, err, sA1)
		}
		// w32/077 + w3/m678: the same Blueprint's own waiting plan still pages
		// its history (GraphQL's first page leads with the waiting plan).
		fromWaiting, err := st.ListBlueprintSyncs(ctx, bpA1.ID, sA1Waiting, 10)
		if err != nil || len(fromWaiting) != 2 || fromWaiting[0].ID != sA2 || fromWaiting[1].ID != sA1 {
			t.Fatalf("same-blueprint waiting-plan cursor = %+v (err %v), want [%s %s]", fromWaiting, err, sA2, sA1)
		}
		for name, foreign := range map[string]string{
			"other blueprint applied sync":     sA2Applied,
			"other blueprint waiting plan":     sA2Waiting,
			"other workspace applied sync":     sBApplied,
			"other workspace waiting plan":     sBWaiting,
			"unbindable cursor (NUL byte)":     "\x00",
			"unbindable cursor (invalid UTF8)": "a\xffb",
		} {
			got, err := st.ListBlueprintSyncs(ctx, bpA1.ID, foreign, 10)
			if err != nil || len(got) != 0 {
				t.Errorf("%s cursor %q returned %d rows (err %v), want empty page", name, foreign, len(got), err)
			}
		}
	})
}
