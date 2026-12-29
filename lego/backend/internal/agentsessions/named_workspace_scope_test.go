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

package agentsessions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// multiWorkspaceFGA models multi-workspace callers with per-workspace roles
// (admin, developer, viewer) and agent_session:<id> parent inheritance.
type multiWorkspaceFGA struct {
	mu      sync.Mutex
	roles   map[string]map[string]string // subject -> workspace -> role
	def     map[string]string            // subject -> default workspace
	parents map[string]string            // session id -> workspace
	checks  []string
}

func (f *multiWorkspaceFGA) Tenant(_ context.Context, id core.Identity) (string, bool) {
	ws := f.def[id.Subject]
	return ws, ws != ""
}

func (f *multiWorkspaceFGA) IsMember(_ context.Context, id core.Identity, workspace string) (bool, error) {
	return f.roles[id.Subject][workspace] != "", nil
}

func (f *multiWorkspaceFGA) Check(_ context.Context, subject, relation, object string) (bool, error) {
	f.mu.Lock()
	f.checks = append(f.checks, object)
	f.mu.Unlock()
	subject = strings.TrimPrefix(subject, "user:")
	ws := ""
	switch {
	case strings.HasPrefix(object, core.WorkspaceObjectPrefix):
		ws = strings.TrimPrefix(object, core.WorkspaceObjectPrefix)
	case strings.HasPrefix(object, core.AgentSessionObjectPrefix):
		ws = f.parents[strings.TrimPrefix(object, core.AgentSessionObjectPrefix)]
	}
	role := f.roles[subject][ws]
	switch relation {
	case core.RelCanView:
		return role != "", nil
	case core.RelCanOperate:
		return role == "contributor" || role == "developer" || role == "admin", nil
	case core.RelCanCreate, core.RelCanViewSensitive:
		return role == "developer" || role == "admin", nil
	case core.RelCanManage:
		return role == "admin", nil
	}
	return false, nil
}

func (f *multiWorkspaceFGA) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	return f.Check(ctx, subject, relation, object)
}

func (f *multiWorkspaceFGA) GrantAgentSessionWorkspace(_ context.Context, sessionID, workspaceID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.parents[sessionID] = workspaceID
	return nil
}

type recordingAuditSink struct {
	mu     sync.Mutex
	events []core.AuditEvent
}

func (s *recordingAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

func (s *recordingAuditSink) take() []core.AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.events
	s.events = nil
	return out
}

type fakeQueueStore struct {
	mu       sync.Mutex
	messages map[string][]store.QueuedAgentMessage // sessionID -> messages
}

func newFakeQueueStore() *fakeQueueStore {
	return &fakeQueueStore{messages: map[string][]store.QueuedAgentMessage{}}
}

func (q *fakeQueueStore) EnqueueAgentSessionMessage(_ context.Context, m store.QueuedAgentMessage, _ int) (store.QueuedAgentMessage, bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if m.ID == "" {
		m.ID = ids.New(ids.AgentQueuedMessage)
	}
	m.Index = len(q.messages[m.SessionID]) + 1
	q.messages[m.SessionID] = append(q.messages[m.SessionID], m)
	return m, true, nil
}

func (q *fakeQueueStore) ListQueuedAgentMessages(_ context.Context, sessionID string) ([]store.QueuedAgentMessage, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.messages[sessionID]), nil
}

func (q *fakeQueueStore) CountQueuedAgentMessages(_ context.Context, sessionID string) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.messages[sessionID]), nil
}

func (q *fakeQueueStore) CountQueuedAgentMessagesBySession(_ context.Context, sessionIDs []string) (map[string]int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make(map[string]int, len(sessionIDs))
	for _, id := range sessionIDs {
		out[id] = len(q.messages[id])
	}
	return out, nil
}

func (q *fakeQueueStore) EditQueuedAgentMessage(_ context.Context, sessionID, messageID, prompt, author string) (store.QueuedAgentMessage, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := q.messages[sessionID]
	for i := range list {
		if list[i].ID == messageID {
			list[i].Prompt = prompt
			list[i].Author = author
			q.messages[sessionID] = list
			return list[i], nil
		}
	}
	return store.QueuedAgentMessage{}, store.ErrNotFound
}

func (q *fakeQueueStore) DeleteQueuedAgentMessage(_ context.Context, sessionID, messageID string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := q.messages[sessionID]
	for i := range list {
		if list[i].ID == messageID {
			q.messages[sessionID] = append(list[:i], list[i+1:]...)
			return nil
		}
	}
	return store.ErrNotFound
}

func (q *fakeQueueStore) MoveQueuedAgentMessage(_ context.Context, sessionID, messageID string, index int) ([]store.QueuedAgentMessage, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	list := q.messages[sessionID]
	for i := range list {
		if list[i].ID == messageID {
			item := list[i]
			list = append(list[:i], list[i+1:]...)
			pos := max(0, min(index-1, len(list)))
			list = slices.Insert(list, pos, item)
			for j := range list {
				list[j].Index = j + 1
			}
			q.messages[sessionID] = list
			return slices.Clone(list), nil
		}
	}
	return nil, store.ErrNotFound
}

func (q *fakeQueueStore) BeginQueuedAgentSessionTurn(context.Context, string, string, string, string, string, string, string, store.AgentAttachmentBinding, store.AgentTurnOutput, []string, []store.TurnSkill, *string, string) (store.AgentSession, error) {
	return store.AgentSession{}, errors.New("not implemented")
}

func (q *fakeQueueStore) BeginKeyedAgentSessionTurn(context.Context, string, string, string, string, string, string, string, store.AgentAttachmentBinding, store.AgentTurnOutput, []string, []store.TurnSkill, *string, string) (store.AgentSession, error) {
	return store.AgentSession{}, errors.New("not implemented")
}

func (q *fakeQueueStore) FindKeyedAgentSessionSend(context.Context, string, string) (store.KeyedSend, error) {
	return store.KeyedSend{}, store.ErrNotFound
}

type fakeNamedTwoFactor struct {
	required map[string]bool
}

func (g fakeNamedTwoFactor) Check(_ context.Context, workspaceID string, _ core.Identity) error {
	if g.required[workspaceID] {
		return core.NewWorkspaceTwoFactorRequiredError(workspaceID)
	}
	return nil
}

type dualWorkspaceFixture struct {
	svc        *Service
	st         *fakeStore
	fga        *multiWorkspaceFGA
	lc         *fakeLifecycle
	audit      *recordingAuditSink
	queue      *fakeQueueStore
	attRows    *fakeAttachmentRows
	modelCosts *fakeModelCosts
	sessA      string
	sessB      string
	msgB       string
}

func newDualWorkspaceFixture(t *testing.T) *dualWorkspaceFixture {
	t.Helper()
	st := newFakeStore()
	lc := &fakeLifecycle{}
	audit := &recordingAuditSink{}
	fga := &multiWorkspaceFGA{
		roles: map[string]map[string]string{
			"dual":     {"tea-a": "admin", "tea-b": "admin"},
			"viewer-a": {"tea-a": "viewer", "tea-b": "admin"},
			"only-a":   {"tea-a": "admin"},
			"only-b":   {"tea-b": "admin"},
		},
		def: map[string]string{
			"dual":     "tea-a",
			"viewer-a": "tea-a",
			"only-a":   "tea-a",
			"only-b":   "tea-b",
		},
		parents: map[string]string{},
	}
	queue := newFakeQueueStore()
	attRows := &fakeAttachmentRows{rows: map[string]store.AgentAttachment{}, state: map[string]string{}}
	objs := &fakeObjects{data: map[string][]byte{}}

	svc := &Service{
		Base:              &core.Base{Authz: fga, Workspace: fga, Audit: audit, Clock: func() time.Time { return st.now }},
		Store:             st,
		Tuples:            fga,
		Sandbox:           lc,
		Queue:             queue,
		Attachments:       objs,
		AttachmentRows:    attRows,
		AttachmentCopier:  &fakeCopier{},
		TicketSecret:      []byte("session-secret-01234567890123456"),
		GatewayURL:        "wss://ssh.bex.co/agent-sessions",
		ModelProxyURL:     "http://bex-ssh-gateway.bex-system.svc.cluster.local:8084",
		ShellTicketSecret: []byte("shell-secret-0123456789012345678"),
		ShellWSURL:        "wss://ssh.bex.co/shell",
		dispatchRunner:    func(fn func()) { fn() },
		ModelKeys:         fixtureModelKeys("tea-a", "tea-b"),
		WaitPoll:          10 * time.Millisecond,
	}

	seed := func(ws string) string {
		id := seedLiveSession(st, ws)
		row := st.rows[id]
		row.AgentConfig = []byte(`{"agent":"claude","task":"fix bug"}`)
		row.SandboxID = "sbx-" + ws
		row.Phase = PhaseCompleted
		row.Status = PhaseCompleted
		row.Turns = 1
		row.Tags = []string{"keep"}
		st.rows[id] = row
		fga.parents[id] = ws
		seedCompletedTurn(st, id, 1, `{"type":"text","text":"done in `+ws+`"}`)
		st.transcript[id][2] = store.AgentSessionTranscriptPart{
			Seq: 2, PartIndex: 1, Turn: 1, Item: true,
			Part: []byte(`{"type":"dynamic-tool","toolCallId":"call-1"}`),
			FullOutputs: []agenttranscript.FullOutput{
				{ToolCallID: "call-1", Field: "output", Text: "full output for " + ws},
			},
		}
		attID := ids.New(ids.AgentAttachment)
		attRows.rows[attID] = store.AgentAttachment{
			ID: attID, WorkspaceID: ws, SessionID: id, Turn: 1,
			Direction: store.AgentAttachmentInput, Name: "note.txt",
			MediaType: "text/plain", SizeBytes: 4, ObjectKey: "k/" + attID,
			CreatedBy: "dual", CreatedAt: st.now,
		}
		attRows.state[attID] = "ready"
		return id
	}

	sessA := seed("tea-a")
	sessB := seed("tea-b")
	msgB := ids.New(ids.AgentQueuedMessage)
	queue.messages[sessB] = []store.QueuedAgentMessage{
		{ID: msgB, SessionID: sessB, Index: 1, Prompt: "keep queued", Author: "dual", CreatedAt: st.now, UpdatedAt: st.now},
		{ID: ids.New(ids.AgentQueuedMessage), SessionID: sessB, Index: 2, Prompt: "second", Author: "dual", CreatedAt: st.now, UpdatedAt: st.now},
	}
	modelCosts := &fakeModelCosts{read: store.AgentSessionModelCost{
		WorkspaceID: "tea-b",
		AgentConfig: []byte(`{"agent":"claude","modelEndpoint":"https://openrouter.ai/api"}`),
		Turns:       []store.AgentTurnModelUsage{{Turn: 1, Requests: 1, PriceMicroUSD: 1_000_000, Models: []string{"m/a"}, FirstAt: st.now, LastAt: st.now}},
	}}
	svc.ModelCosts = modelCosts

	return &dualWorkspaceFixture{
		svc: svc, st: st, fga: fga, lc: lc, audit: audit, queue: queue,
		attRows: attRows, modelCosts: modelCosts, sessA: sessA, sessB: sessB, msgB: msgB,
	}
}

func assertNotInNamedWorkspace(t *testing.T, label string, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: succeeded, want AGENT_SESSION_NOT_FOUND (core.ErrNotInNamedWorkspace)", label)
	}
	if !errors.Is(err, core.ErrNotInNamedWorkspace) || !errors.Is(err, core.ErrNotFound) || codeOf(err) != "AGENT_SESSION_NOT_FOUND" {
		t.Fatalf("%s: err = %v (code=%q), want AGENT_SESSION_NOT_FOUND wrapping core.ErrNotInNamedWorkspace", label, err, codeOf(err))
	}
}

// TestBySessionIDVerbsHonorNamedWorkspace verifies w34-routine/162: every
// by-session-ID verb refuses a tea-b session when ctx explicitly names tea-a,
// returning AGENT_SESSION_NOT_FOUND (core.ErrNotInNamedWorkspace) with zero
// mutations and a denial audited against workspace:tea-a, while matching
// workspace tea-b and unnamed contexts continue to work.
func TestBySessionIDVerbsHonorNamedWorkspace(t *testing.T) {
	f := newDualWorkspaceFixture(t)
	ctxA := core.WithWorkspace(caller("dual"), "tea-a")
	ctxB := core.WithWorkspace(caller("dual"), "tea-b")
	ctxUnnamed := caller("dual")
	waitSec := 1

	assertAuditDeniedOnA := func(t *testing.T, label string) {
		t.Helper()
		events := f.audit.take()
		for _, ev := range events {
			if ev.Outcome == core.AuditAllowed {
				t.Errorf("%s: emitted unexpected allowed audit row %+v", label, ev)
			}
		}
		if len(events) != 1 || events[0].Outcome != core.AuditDenied || events[0].Resource != core.WorkspaceObject("tea-a") {
			t.Errorf("%s: audit events = %+v, want 1 denied row against workspace:tea-a", label, events)
		}
	}

	// --- Read verbs ---
	for _, tc := range []struct {
		name string
		call func(context.Context) error
	}{
		{"Get", func(ctx context.Context) error { _, err := f.svc.Get(ctx, f.sessB); return err }},
		{"Wait single", func(ctx context.Context) error {
			_, err := f.svc.Wait(ctx, WaitRequest{IDs: []string{f.sessB}, TimeoutSeconds: &waitSec}, nil)
			return err
		}},
		{"Wait mixed", func(ctx context.Context) error {
			_, err := f.svc.Wait(ctx, WaitRequest{IDs: []string{f.sessA, f.sessB}, TimeoutSeconds: &waitSec}, nil)
			return err
		}},
		{"Tree", func(ctx context.Context) error { _, err := f.svc.Tree(ctx, f.sessB); return err }},
		{"ModelCost (with usage store)", func(ctx context.Context) error { _, err := f.svc.ModelCost(ctx, f.sessB); return err }},
		{"ModelCost (store fallback)", func(ctx context.Context) error {
			saved := f.svc.ModelCosts
			f.svc.ModelCosts = nil
			defer func() { f.svc.ModelCosts = saved }()
			_, err := f.svc.ModelCost(ctx, f.sessB)
			return err
		}},
		{"Transcript", func(ctx context.Context) error { _, err := f.svc.Transcript(ctx, f.sessB, -1, 10); return err }},
		{"ToolOutput", func(ctx context.Context) error { _, err := f.svc.ToolOutput(ctx, f.sessB, 1, "call-1"); return err }},
		{"ListAttachments", func(ctx context.Context) error {
			_, err := f.svc.ListAttachments(ctx, f.sessB, AttachmentListQuery{})
			return err
		}},
		{"QueuedMessages", func(ctx context.Context) error { _, err := f.svc.QueuedMessages(ctx, f.sessB); return err }},
		{"AttachTicket read", func(ctx context.Context) error {
			_, err := f.svc.AttachTicket(ctx, f.sessB, agentsessionticket.ActionRead)
			return err
		}},
		{"CreateShellSession", func(ctx context.Context) error { _, err := f.svc.CreateShellSession(ctx, f.sessB); return err }},
	} {
		t.Run("read/"+tc.name, func(t *testing.T) {
			f.audit.take()
			assertNotInNamedWorkspace(t, tc.name+" naming tea-a", tc.call(ctxA))
			assertAuditDeniedOnA(t, tc.name)

			if tc.name != "Wait mixed" {
				if err := tc.call(ctxB); err != nil {
					t.Errorf("%s naming tea-b: unexpected error %v", tc.name, err)
				}
				if err := tc.call(ctxUnnamed); err != nil {
					t.Errorf("%s unnamed: unexpected error %v", tc.name, err)
				}
			}
		})
	}

	// --- Mutating verbs (assert refusal AND zero state mutation) ---
	t.Run("write/Archive", func(t *testing.T) {
		f.audit.take()
		_, err := f.svc.Archive(ctxA, f.sessB)
		assertNotInNamedWorkspace(t, "Archive", err)
		assertAuditDeniedOnA(t, "Archive")
		if f.st.rows[f.sessB].ArchivedAt != nil {
			t.Fatal("Archive mutated tea-b session")
		}
	})

	t.Run("write/Unarchive", func(t *testing.T) {
		if _, err := f.svc.Archive(ctxB, f.sessB); err != nil {
			t.Fatalf("seed archive: %v", err)
		}
		f.audit.take()
		_, err := f.svc.Unarchive(ctxA, f.sessB)
		assertNotInNamedWorkspace(t, "Unarchive", err)
		assertAuditDeniedOnA(t, "Unarchive")
		if f.st.rows[f.sessB].ArchivedAt == nil {
			t.Fatal("Unarchive mutated tea-b session")
		}
		if _, err := f.svc.Unarchive(ctxB, f.sessB); err != nil {
			t.Fatalf("restore unarchive: %v", err)
		}
	})

	t.Run("write/ReplaceTags", func(t *testing.T) {
		f.audit.take()
		_, err := f.svc.ReplaceTags(ctxA, f.sessB, []string{"hijacked"})
		assertNotInNamedWorkspace(t, "ReplaceTags", err)
		assertAuditDeniedOnA(t, "ReplaceTags")
		if !slices.Equal(f.st.rows[f.sessB].Tags, []string{"keep"}) {
			t.Fatalf("ReplaceTags mutated tags to %v", f.st.rows[f.sessB].Tags)
		}
		if _, err := f.svc.ReplaceTags(ctxB, f.sessB, []string{"keep", "ok"}); err != nil {
			t.Fatalf("ReplaceTags naming tea-b: %v", err)
		}
	})

	t.Run("write/UpdateSession", func(t *testing.T) {
		off := false
		f.audit.take()
		_, err := f.svc.UpdateSession(ctxA, f.sessB, SessionUpdate{AgentConfig: &SessionConfigUpdate{GitHubCLI: &off, GitHubCLISet: true}})
		assertNotInNamedWorkspace(t, "UpdateSession", err)
		assertAuditDeniedOnA(t, "UpdateSession")
		if strings.Contains(string(f.st.rows[f.sessB].AgentConfig), "githubCli") {
			t.Fatalf("UpdateSession mutated AgentConfig: %s", f.st.rows[f.sessB].AgentConfig)
		}
	})

	t.Run("write/EditDeleteMoveQueuedMessage", func(t *testing.T) {
		f.audit.take()
		_, err := f.svc.EditQueuedMessage(ctxA, f.sessB, f.msgB, "hijacked prompt")
		assertNotInNamedWorkspace(t, "EditQueuedMessage", err)
		assertAuditDeniedOnA(t, "EditQueuedMessage")
		if f.queue.messages[f.sessB][0].Prompt != "keep queued" {
			t.Fatalf("EditQueuedMessage mutated prompt to %q", f.queue.messages[f.sessB][0].Prompt)
		}

		f.audit.take()
		_, err = f.svc.MoveQueuedMessage(ctxA, f.sessB, f.msgB, 2)
		assertNotInNamedWorkspace(t, "MoveQueuedMessage", err)
		assertAuditDeniedOnA(t, "MoveQueuedMessage")
		if f.queue.messages[f.sessB][0].ID != f.msgB {
			t.Fatal("MoveQueuedMessage reordered tea-b queue")
		}

		f.audit.take()
		err = f.svc.DeleteQueuedMessage(ctxA, f.sessB, f.msgB)
		assertNotInNamedWorkspace(t, "DeleteQueuedMessage", err)
		assertAuditDeniedOnA(t, "DeleteQueuedMessage")
		if len(f.queue.messages[f.sessB]) != 2 {
			t.Fatal("DeleteQueuedMessage deleted tea-b queued message")
		}
	})

	t.Run("write/Steer", func(t *testing.T) {
		beforeTurns := f.st.rows[f.sessB].Turns
		f.audit.take()
		_, err := f.svc.Steer(ctxA, SteerRequest{SessionID: f.sessB, Prompt: "cross-workspace steer"})
		assertNotInNamedWorkspace(t, "Steer", err)
		assertAuditDeniedOnA(t, "Steer")
		if f.st.rows[f.sessB].Turns != beforeTurns {
			t.Fatalf("Steer mutated turns from %d to %d", beforeTurns, f.st.rows[f.sessB].Turns)
		}
	})

	t.Run("write/Resume and Create(ResumeSessionID)", func(t *testing.T) {
		row := f.st.rows[f.sessB]
		row.SandboxID = ""
		f.st.rows[f.sessB] = row
		beforeCreated := f.lc.created
		f.audit.take()
		_, err := f.svc.Resume(ctxA, f.sessB)
		assertNotInNamedWorkspace(t, "Resume", err)
		assertAuditDeniedOnA(t, "Resume")
		if f.lc.created != beforeCreated {
			t.Fatal("Resume started a sandbox for tea-b session")
		}
		f.audit.take()
		_, err = f.svc.Create(ctxUnnamed, CreateRequest{OwnerID: "tea-a", ResumeSessionID: &f.sessB})
		assertNotInNamedWorkspace(t, "Create(ResumeSessionID)", err)
		assertAuditDeniedOnA(t, "Create(ResumeSessionID)")
	})

	t.Run("write/Interrupt and AttachTicket turn", func(t *testing.T) {
		row := f.st.rows[f.sessB]
		row.Phase, row.Status, row.SandboxID = PhaseRunning, PhaseRunning, "sbx-tea-b"
		f.st.rows[f.sessB] = row
		f.audit.take()
		_, err := f.svc.Interrupt(ctxA, f.sessB)
		assertNotInNamedWorkspace(t, "Interrupt", err)
		assertAuditDeniedOnA(t, "Interrupt")
		if len(f.lc.interrupts) != 0 {
			t.Fatalf("Interrupt called sandbox: %v", f.lc.interrupts)
		}
		f.audit.take()
		_, err = f.svc.AttachTicket(ctxA, f.sessB, agentsessionticket.ActionTurn)
		assertNotInNamedWorkspace(t, "AttachTicket turn", err)
		assertAuditDeniedOnA(t, "AttachTicket turn")
	})

	t.Run("write/Cancel", func(t *testing.T) {
		beforeCanceled := f.lc.canceled
		f.audit.take()
		_, err := f.svc.Cancel(ctxA, f.sessB)
		assertNotInNamedWorkspace(t, "Cancel", err)
		assertAuditDeniedOnA(t, "Cancel")
		if f.st.rows[f.sessB].Phase != PhaseRunning || f.lc.canceled != beforeCanceled {
			t.Fatalf("Cancel mutated tea-b session: phase=%s canceled=%d", f.st.rows[f.sessB].Phase, f.lc.canceled)
		}
	})

	t.Run("write/Delete", func(t *testing.T) {
		row := f.st.rows[f.sessB]
		row.Phase, row.Status, row.SandboxID = PhaseCompleted, PhaseCompleted, ""
		f.st.rows[f.sessB] = row
		f.audit.take()
		err := f.svc.Delete(ctxA, f.sessB)
		assertNotInNamedWorkspace(t, "Delete", err)
		assertAuditDeniedOnA(t, "Delete")
		if _, ok := f.st.rows[f.sessB]; !ok {
			t.Fatal("Delete removed tea-b session despite workspaceId=tea-a")
		}
		// Control: naming tea-b deletes it.
		if err := f.svc.Delete(ctxB, f.sessB); err != nil {
			t.Fatalf("Delete naming tea-b: %v", err)
		}
		if _, ok := f.st.rows[f.sessB]; ok {
			t.Fatal("Delete naming tea-b did not remove session")
		}
	})
}

func TestNamedWorkspaceSessionSecurityMatrix(t *testing.T) {
	f := newDualWorkspaceFixture(t)
	missingID := ids.New(ids.AgentSession)

	t.Run("non-member of named workspace gets 403 even for a session in their own workspace", func(t *testing.T) {
		ctx := core.WithWorkspace(caller("only-b"), "tea-a")
		if _, err := f.svc.Get(ctx, f.sessB); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Get = %v, want ErrForbidden", err)
		}
		if err := f.svc.Delete(ctx, f.sessB); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Delete = %v, want ErrForbidden", err)
		}
	})

	t.Run("viewer in named workspace gets 403 for foreign, missing, and own sessions (no existence oracle)", func(t *testing.T) {
		ctx := core.WithWorkspace(caller("viewer-a"), "tea-a")
		for _, id := range []string{f.sessB, missingID, f.sessA, "", "not-a-session"} {
			if _, err := f.svc.Get(ctx, id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("Get(%q) = %v, want ErrForbidden", id, err)
			}
			if _, err := f.svc.Transcript(ctx, id, -1, 0); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("Transcript(%q) = %v, want ErrForbidden", id, err)
			}
			if _, err := f.svc.ListAttachments(ctx, id, AttachmentListQuery{Limit: -1}); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("ListAttachments(%q) = %v, want ErrForbidden", id, err)
			}
		}
	})

	t.Run("authorized member of tea-a only gets identical AGENT_SESSION_NOT_FOUND for foreign and missing ids", func(t *testing.T) {
		ctx := core.WithWorkspace(caller("only-a"), "tea-a")
		for _, id := range []string{f.sessB, missingID} {
			if _, err := f.svc.Get(ctx, id); codeOf(err) != "AGENT_SESSION_NOT_FOUND" {
				t.Errorf("Get(%q) = %v, want AGENT_SESSION_NOT_FOUND", id, err)
			}
			if _, err := f.svc.Transcript(ctx, id, -1, 10); codeOf(err) != "AGENT_SESSION_NOT_FOUND" {
				t.Errorf("Transcript(%q) = %v, want AGENT_SESSION_NOT_FOUND", id, err)
			}
			if _, err := f.svc.ListAttachments(ctx, id, AttachmentListQuery{}); codeOf(err) != "AGENT_SESSION_NOT_FOUND" {
				t.Errorf("ListAttachments(%q) = %v, want AGENT_SESSION_NOT_FOUND", id, err)
			}
			if _, err := f.svc.ToolOutput(ctx, id, 1, "call-1"); codeOf(err) != "AGENT_SESSION_NOT_FOUND" {
				t.Errorf("ToolOutput(%q) = %v, want AGENT_SESSION_NOT_FOUND", id, err)
			}
		}
		// Invalid/empty IDs return 400 AGENT_SESSION_ID_INVALID for authorized callers without hitting OpenFGA with "agent_session:".
		if _, err := f.svc.Get(ctx, ""); codeOf(err) != "AGENT_SESSION_ID_INVALID" {
			t.Errorf("Get(\"\") = %v, want AGENT_SESSION_ID_INVALID", err)
		}
	})

	t.Run("2FA requirement in named workspace refuses before not-found", func(t *testing.T) {
		f.svc.Base.TwoFactor = fakeNamedTwoFactor{required: map[string]bool{"tea-a": true}}
		defer func() { f.svc.Base.TwoFactor = nil }()
		ctx := core.WithWorkspace(caller("dual"), "tea-a")
		if _, err := f.svc.Get(ctx, f.sessB); codeOf(err) != core.CodeWorkspaceTwoFactorRequired {
			t.Fatalf("Get with 2FA required in tea-a = %v, want %s", err, core.CodeWorkspaceTwoFactorRequired)
		}
	})
}

func TestNamedWorkspaceSessionAcrossRESTGraphQLAndMCP(t *testing.T) {
	f := newDualWorkspaceFixture(t)
	ctxA := core.WithWorkspace(caller("dual"), "tea-a")
	ctxB := core.WithWorkspace(caller("dual"), "tea-b")

	// --- REST ---
	mux := http.NewServeMux()
	f.svc.RegisterREST(mux)
	restCall := func(ctx context.Context, method, path, body string) (int, string) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB, ""},
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB + "/transcript", ""},
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB + "/tree", ""},
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB + "/model-cost", ""},
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB + "/tool-outputs/call-1?turn=1", ""},
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB + "/attachments", ""},
		{http.MethodGet, "/v1/agent-sessions/" + f.sessB + "/queued-messages", ""},
		{http.MethodPost, "/v1/agent-sessions/" + f.sessB + "/archive", ""},
		{http.MethodPut, "/v1/agent-sessions/" + f.sessB + "/tags", `{"tags":["x"]}`},
		{http.MethodPost, "/v1/agent-sessions/" + f.sessB + "/steer", `{"prompt":"hi"}`},
		{http.MethodPost, "/v1/agent-sessions/" + f.sessB + "/shell-ticket", ""},
		{http.MethodDelete, "/v1/agent-sessions/" + f.sessB, ""},
	} {
		code, body := restCall(ctxA, tc.method, tc.path, tc.body)
		if code != http.StatusNotFound || !strings.Contains(body, "AGENT_SESSION_NOT_FOUND") {
			t.Errorf("REST %s %s with tea-a = %d %s, want 404 AGENT_SESSION_NOT_FOUND", tc.method, tc.path, code, body)
		}
	}
	if code, body := restCall(ctxB, http.MethodGet, "/v1/agent-sessions/"+f.sessB, ""); code != http.StatusOK {
		t.Fatalf("REST GET with tea-b = %d %s, want 200", code, body)
	}

	// --- GraphQL ---
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: f.svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, q string }{
		{"agentSession", fmt.Sprintf(`{ agentSession(id:%q) { id } }`, f.sessB)},
		{"agentSessionTranscript", fmt.Sprintf(`{ agentSessionTranscript(id:%q) { nextAfterSeq } }`, f.sessB)},
		{"agentSessionTree", fmt.Sprintf(`{ agentSessionTree(id:%q) { rootSessionId } }`, f.sessB)},
		{"agentSessionModelCost", fmt.Sprintf(`{ agentSessionModelCost(id:%q) { costUsd } }`, f.sessB)},
		{"agentSessionToolOutput", fmt.Sprintf(`{ agentSessionToolOutput(id:%q, turn:1, toolCallId:"call-1") { sessionId } }`, f.sessB)},
		{"agentSessionAttachments", fmt.Sprintf(`{ agentSessionAttachments(id:%q) { id } }`, f.sessB)},
		{"archiveAgentSession", fmt.Sprintf(`mutation { archiveAgentSession(id:%q) { id } }`, f.sessB)},
		{"deleteAgentSession", fmt.Sprintf(`mutation { deleteAgentSession(id:%q) }`, f.sessB)},
	} {
		r := graphql.Do(graphql.Params{Schema: schema, Context: ctxA, RequestString: tc.q})
		if len(r.Errors) == 0 || r.Errors[0].Extensions["code"] != "AGENT_SESSION_NOT_FOUND" {
			t.Errorf("GraphQL %s with tea-a = %+v, want AGENT_SESSION_NOT_FOUND", tc.name, r.Errors)
		}
	}
	if r := graphql.Do(graphql.Params{Schema: schema, Context: ctxB, RequestString: fmt.Sprintf(`{ agentSession(id:%q) { id } }`, f.sessB)}); len(r.Errors) != 0 {
		t.Fatalf("GraphQL agentSession with tea-b = %+v", r.Errors)
	}

	// --- MCP (service-level with ctx bound to tea-a) ---
	clientA := newMCPClient(t, ctxA, f.svc)
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"get_agent_session", map[string]any{"id": f.sessB}},
		{"wait_agent_sessions", map[string]any{"ids": []string{f.sessB}, "timeoutSeconds": 1}},
		{"get_agent_session_transcript", map[string]any{"id": f.sessB}},
		{"get_agent_session_tree", map[string]any{"id": f.sessB}},
		{"get_agent_session_model_cost", map[string]any{"id": f.sessB}},
		{"get_agent_session_tool_output", map[string]any{"id": f.sessB, "turn": 1, "toolCallId": "call-1"}},
		{"list_agent_session_attachments", map[string]any{"id": f.sessB}},
		{"list_agent_session_queued_messages", map[string]any{"id": f.sessB}},
		{"edit_agent_session_queued_message", map[string]any{"id": f.sessB, "messageId": f.msgB, "prompt": "hijack"}},
		{"delete_agent_session_queued_message", map[string]any{"id": f.sessB, "messageId": f.msgB}},
		{"move_agent_session_queued_message", map[string]any{"id": f.sessB, "messageId": f.msgB, "position": 2}},
		{"send_agent_session_message", map[string]any{"id": f.sessB, "prompt": "hijack"}},
		{"steer_agent_session", map[string]any{"id": f.sessB, "prompt": "hijack"}},
		{"set_agent_session_tags", map[string]any{"id": f.sessB, "tags": []string{"x"}}},
		{"update_agent_session", map[string]any{"id": f.sessB, "resetGithubCli": true}},
		{"archive_agent_session", map[string]any{"id": f.sessB}},
		{"unarchive_agent_session", map[string]any{"id": f.sessB}},
		{"cancel_agent_session", map[string]any{"id": f.sessB}},
		{"resume_agent_session", map[string]any{"id": f.sessB}},
		{"attach_agent_session", map[string]any{"id": f.sessB}},
		{"interrupt_agent_session", map[string]any{"id": f.sessB}},
		{"delete_agent_session", map[string]any{"id": f.sessB}},
	} {
		res, err := clientA.CallTool(ctxA, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if err != nil {
			t.Fatalf("MCP %s: transport err %v", tc.tool, err)
		}
		got := toolText(res, 0)
		if !res.IsError || !strings.Contains(got, "AGENT_SESSION_NOT_FOUND") {
			t.Errorf("MCP %s with tea-a: isError=%v text=%q, want AGENT_SESSION_NOT_FOUND", tc.tool, res.IsError, got)
		}
	}
	if _, ok := f.st.rows[f.sessB]; !ok {
		t.Fatal("tea-b session was deleted across MCP sweep")
	}
	clientB := newMCPClient(t, ctxB, f.svc)
	res, err := clientB.CallTool(ctxB, &mcp.CallToolParams{Name: "get_agent_session", Arguments: map[string]any{"id": f.sessB}})
	if err != nil || res.IsError {
		t.Fatalf("MCP get_agent_session with tea-b = %+v err=%v", res, err)
	}
	var gotView View
	if err := json.Unmarshal([]byte(toolText(res, 0)), &gotView); err != nil || gotView.ID != f.sessB {
		t.Fatalf("MCP get_agent_session body = %s err=%v", toolText(res, 0), err)
	}
}
