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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

type detailReads struct {
	Store
	AttachmentStore
	QueueStore
	turns, tail, files, model, compute, feedback, counted, listed, parts, detail, breakdown int
	countErr                                                                                error
}

func (r *detailReads) AgentSessionOutcomeTurns(ctx context.Context, id string, current int) (int, json.RawMessage, bool, error) {
	r.turns++
	return r.Store.AgentSessionOutcomeTurns(ctx, id, current)
}
func (r *detailReads) GetAgentSession(ctx context.Context, id string) (store.AgentSession, error) {
	r.detail++
	return r.Store.GetAgentSession(ctx, id)
}
func (r *detailReads) AgentSessionTurnTail(ctx context.Context, id string, turn int, limit int64, n int) ([]store.AgentSessionTranscriptPart, error) {
	r.tail++
	return r.Store.AgentSessionTurnTail(ctx, id, turn, limit, n)
}
func (r *detailReads) AgentSessionTranscript(ctx context.Context, id string, after, limit int64, n int) ([]store.AgentSessionTranscriptPart, error) {
	r.parts++
	return r.Store.AgentSessionTranscript(ctx, id, after, limit, n)
}
func (r *detailReads) ListAgentSessionAttachments(context.Context, string, store.AgentAttachmentListQuery) ([]store.AgentAttachment, error) {
	r.files++
	return []store.AgentAttachment{{ID: "att-example", Name: "report.csv", Turn: 1, Direction: store.AgentAttachmentOutput}}, nil
}
func (r *detailReads) AgentSessionModelUsage(context.Context, string) (store.AgentSessionModelCost, error) {
	r.breakdown++
	return store.AgentSessionModelCost{}, nil
}
func (r *detailReads) AgentSessionModelTotals(context.Context, string) (int64, int64, error) {
	r.model++
	return 1, 500000, nil
}
func (r *detailReads) AgentSessionSandboxUsage(context.Context, string) (store.SandboxUsage, error) {
	r.compute++
	return store.SandboxUsage{}, nil
}
func (r *detailReads) ListDeliveredFeedback(context.Context, string) ([]store.AgentSessionFeedback, error) {
	r.feedback++
	return nil, nil
}
func (r *detailReads) CountQueuedAgentMessages(context.Context, string) (int, error) {
	r.counted++
	return 0, r.countErr
}
func (r *detailReads) ListQueuedAgentMessages(context.Context, string) ([]store.QueuedAgentMessage, error) {
	r.listed++
	return nil, nil
}

func TestGraphQLSessionDetailReads(t *testing.T) {
	svc, st, fga, _ := fixture()
	id := seedSession(st, fga, func(row *store.AgentSession) { row.Turns, row.Phase = 1, PhaseCompleted })
	seedCompletedTurn(st, id, 1, `{"type":"text","text":"Finished."}`)
	turn := st.turns[id][1]
	turn.ResultFinal, turn.Result = true, []byte(`{"ok":true}`)
	st.turns[id][1] = turn
	reads := &detailReads{Store: st}
	svc.Store, svc.AttachmentRows, svc.ModelCosts, svc.Compute, svc.Feedback, svc.Queue = reads, reads, reads, reads, reads, reads
	schema := environmentSchema(t, svc)
	var countErr error
	run := func(root, fields string) map[string]any {
		t.Helper()
		*reads = detailReads{Store: st, countErr: countErr}
		result := graphql.Do(graphql.Params{Schema: schema, Context: caller("alice"), RequestString: `{ ` + root + `(id:"` + id + `") { ` + fields + ` } }`})
		if len(result.Errors) > 0 {
			t.Fatal(result.Errors)
		}
		return result.Data.(map[string]any)[root].(map[string]any)
	}
	run("agentSession", "id pendingMessages queuedMessages { id } outcome { summary @skip(if:true) }")
	if *reads != (detailReads{Store: st, detail: 1, counted: 1}) {
		t.Fatalf("empty queue read unexpected projections: %+v", reads)
	}
	countErr = errors.New("count unavailable")
	run("agentSession", "pendingMessages queuedMessages { id }")
	if reads.listed != 1 || reads.counted != 1 {
		t.Fatalf("queue did not fall back to listing: %+v", reads)
	}
	countErr = nil
	run("agentSession", "id childCount pendingMessages queuedMessages { id } turnOrigins { turn } outcome { state cost { totalUSD } result }")
	if *reads != (detailReads{Store: st, detail: 1, counted: 1, turns: 1, model: 1, compute: 1, feedback: 1}) {
		t.Fatalf("dashboard reads: %+v", reads)
	}
	run("agentSession", "id outcome { cost { modelUSD } }")
	if *reads != (detailReads{Store: st, detail: 1, model: 1, compute: 1}) {
		t.Fatalf("cost reads: %+v", reads)
	}
	full := run("agentSession", "id outcome { summary again:summary files { name } result cost { modelUSD } } alias:outcome { files { name } cost { modelUSD } }")
	if *reads != (detailReads{Store: st, detail: 1, turns: 1, tail: 1, files: 1, model: 1, compute: 1}) {
		t.Fatalf("alias reads: %+v", reads)
	}
	out := full["outcome"].(map[string]any)
	if out["summary"] != "Finished." || out["again"] != out["summary"] || out["files"].([]any)[0].(map[string]any)["name"] != "report.csv" || out["result"] != `{"ok":true}` || out["cost"].(map[string]any)["modelUSD"] != "0.50" {
		t.Fatalf("full outcome: %+v", out)
	}
	run("agentSessionTranscript", "turns { turn result }")
	if reads.parts != 0 || reads.detail != 0 {
		t.Fatalf("metadata read fetched parts or session: %+v", reads)
	}
	run("agentSessionTranscript", "nextAfterSeq")
	if reads.parts != 1 {
		t.Fatal("cursor read skipped parts")
	}
	page := run("agentSessionTranscript", "parts { turn }")
	if reads.parts != 1 || len(page["parts"].([]any)) != 1 {
		t.Fatalf("parts: %v", page)
	}
}

func TestChildCountIsTheSameOnEverySurface(t *testing.T) {
	a := newLineageAdapters(t)
	parent := a.e.create(t, "")
	check := func(want int) {
		t.Helper()
		status, rest := a.rest("GET", "/v1/agent-sessions/"+parent.ID, nil, "alice")
		if status != 200 || rest["childCount"] != float64(want) {
			t.Fatalf("REST childCount want %d, got %v, status %d", want, rest["childCount"], status)
		}
		mcp, issue := a.mcp("get_agent_session", map[string]any{"id": parent.ID}, "alice")
		if issue != "" || mcp["childCount"] != float64(want) {
			t.Fatalf("MCP childCount want %d, got %v (%T), error %s", want, mcp["childCount"], mcp["childCount"], issue)
		}
		result, code := a.gql(`{agentSession(id:"`+parent.ID+`"){childCount}}`, "alice")
		if code != "" || result["agentSession"].(map[string]any)["childCount"] != want {
			t.Fatalf("childCount want %d, got %v, code %q", want, result, code)
		}
	}
	check(0)
	child := a.e.create(t, parent.ID)
	check(1)
	a.e.create(t, child.ID)
	check(1)
	a.e.setPhase(t, child.ID, PhaseCompleted)
	check(1)
	if err := a.e.svc.Delete(caller("alice"), child.ID); err != nil {
		t.Fatal(err)
	}
	check(0)
}

func TestGraphQLSessionTaskPreview(t *testing.T) {
	svc, st, fga, _ := fixture()
	schema := environmentSchema(t, svc)
	for _, tc := range []struct{ task, want string }{
		{"", ""},
		{" \r\n ", ""},
		{"  First line  ", "First line"},
		{"\n  First line \r\nNext line", "First line"},
		{strings.Repeat("x", 100000), strings.Repeat("x", 240)},
		{strings.Repeat("💻", 241), strings.Repeat("💻", 240)},
	} {
		id := seedSession(st, fga, func(row *store.AgentSession) {
			row.AgentConfig, _ = json.Marshal(AgentConfig{Agent: "codex", Task: tc.task})
		})
		result := graphql.Do(graphql.Params{Schema: schema, Context: caller("alice"),
			RequestString: `{ agentSession(id:"` + id + `") { agentConfig { taskPreview task } } }`})
		if len(result.Errors) > 0 {
			t.Fatal(result.Errors)
		}
		config := result.Data.(map[string]any)["agentSession"].(map[string]any)["agentConfig"].(map[string]any)
		if config["taskPreview"] != tc.want || config["task"] != tc.task {
			t.Fatalf("task length %d: preview = %.250q, full task preserved = %t", len(tc.task), config["taskPreview"], config["task"] == tc.task)
		}
	}
}
