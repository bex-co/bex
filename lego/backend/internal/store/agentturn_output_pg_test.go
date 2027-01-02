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
	"testing"
)

// TestPGAgentTurnStructuredOutput (ADR094 D5, w21/m259): a turn stores the
// output contract it was accepted with, takes results only while it is the
// session's live current turn, and a final result is never downgraded.
func TestPGAgentTurnStructuredOutput(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "turn-output")
	ctx := context.Background()
	schema := json.RawMessage(`{"type":"object","required":["n"]}`)
	live := func(t *testing.T, output AgentTurnOutput) AgentSession {
		t.Helper()
		row, err := s.CreateAgentSession(ctx, AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "report", InitialOutput: output})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='running' WHERE id=$1`, row.ID); err != nil {
			t.Fatal(err)
		}
		return row
	}
	turn := func(t *testing.T, id string, n int) AgentSessionTurn {
		t.Helper()
		turns, err := s.AgentSessionTurns(ctx, id)
		if err != nil || len(turns) < n {
			t.Fatalf("turns = %+v err=%v", turns, err)
		}
		return turns[n-1]
	}

	t.Run("create and a follow-up store the contract, a free-form turn stores none", func(t *testing.T) {
		row := live(t, AgentTurnOutput{Schema: schema, Required: true})
		first := turn(t, row.ID, 1)
		var stored map[string]any
		if json.Unmarshal(first.OutputSchema, &stored) != nil || stored["type"] != "object" || !first.OutputRequired || first.Result != nil || first.ResultFinal {
			t.Fatalf("turn 1 = %+v", first)
		}
		if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='completed' WHERE id=$1`, row.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.BeginAgentSessionTurn(ctx, row.ID, "free", "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, nil, ""); err != nil {
			t.Fatal(err)
		}
		if free := turn(t, row.ID, 2); free.OutputSchema != nil || free.OutputRequired {
			t.Fatalf("turn 2 = %+v, want no contract", free)
		}
	})

	t.Run("last valid wins and a final result is never downgraded", func(t *testing.T) {
		row := live(t, AgentTurnOutput{Schema: schema, Required: true})
		record := func(result string, final bool) bool {
			t.Helper()
			ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(result), final)
			if err != nil {
				t.Fatal(err)
			}
			return ok
		}
		if !record(`{"n":1}`, false) || turn(t, row.ID, 1).ResultFinal {
			t.Fatal("a partial result was refused or marked final")
		}
		if latest, result, _, err := s.AgentSessionOutcomeTurns(ctx, row.ID, 1); err != nil || latest != -1 || result != nil {
			t.Fatalf("draft outcome = %d %s %v", latest, result, err)
		}
		if !record(`{"n":2}`, true) || !turn(t, row.ID, 1).ResultFinal {
			t.Fatal("the final result was refused")
		}
		if latest, result, redacted, err := s.AgentSessionOutcomeTurns(ctx, row.ID, 1); err != nil || latest != -1 || !json.Valid(result) || !redacted {
			t.Fatalf("live final outcome = %d %s redacted=%v %v", latest, result, redacted, err)
		}
		if !record(`{"n":3}`, false) {
			t.Fatal("a late partial must be accepted (and ignored), not refused")
		}
		got := turn(t, row.ID, 1)
		var value struct{ N int }
		_ = json.Unmarshal(got.Result, &value)
		if value.N != 2 || !got.ResultFinal {
			t.Fatalf("result = %s final=%v, want the final {n:2} kept", got.Result, got.ResultFinal)
		}
		if !record(`{"n":4}`, true) {
			t.Fatal("a later final was refused")
		}
		_ = json.Unmarshal(turn(t, row.ID, 1).Result, &value)
		if value.N != 4 {
			t.Fatalf("n = %d, want the last valid final {n:4}", value.N)
		}
		if err := s.CompleteAgentSessionTurn(ctx, row.ID, 1, true, false, ""); err != nil {
			t.Fatal(err)
		}
		if latest, result, _, err := s.AgentSessionOutcomeTurns(ctx, row.ID, 2); err != nil || latest != 1 || result != nil {
			t.Fatalf("next turn outcome = %d %s %v", latest, result, err)
		}

	})

	// A result stored before results were redacted is rewritten by the first
	// read that redacts it (ADR098 D6), and only while the row still holds it.
	t.Run("a result stored unredacted is rewritten once, and a submission is stored redacted", func(t *testing.T) {
		row := live(t, AgentTurnOutput{Schema: schema, Required: true})
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":1}`), true); err != nil || !ok {
			t.Fatalf("record: ok=%v err=%v", ok, err)
		}
		if !turn(t, row.ID, 1).ResultRedacted {
			t.Fatal("a submitted result is not marked redacted")
		}
		unredacted := func(t *testing.T, result string) json.RawMessage {
			t.Helper()
			if _, err := pool.Exec(ctx, `UPDATE agent_session_turns SET result=$2::jsonb, result_redacted=false WHERE session_id=$1`, row.ID, result); err != nil {
				t.Fatal(err)
			}
			_, stored, redacted, err := s.AgentSessionOutcomeTurns(ctx, row.ID, 1)
			if err != nil || redacted || turn(t, row.ID, 1).ResultRedacted {
				t.Fatalf("outcome = %s redacted=%v err=%v, want it read unredacted", stored, redacted, err)
			}
			return stored
		}
		holds := func(t *testing.T, want string, redacted bool) {
			t.Helper()
			got := turn(t, row.ID, 1)
			var value struct{ N any }
			_ = json.Unmarshal(got.Result, &value)
			if value.N != want || got.ResultRedacted != redacted {
				t.Fatalf("row = %s redacted=%v, want n=%q redacted=%v", got.Result, got.ResultRedacted, want, redacted)
			}
		}

		stored := unredacted(t, `{"n": "value"}`)
		if err := s.RedactAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":"other"}`), json.RawMessage(`{"n":"[redacted:A]"}`)); err != nil {
			t.Fatal(err)
		}
		holds(t, "value", false) // the row holds another result: unchanged
		if err := s.RedactAgentSessionResult(ctx, row.ID, 1, stored, json.RawMessage(`{"n":"[redacted:A]"}`)); err != nil {
			t.Fatal(err)
		}
		holds(t, "[redacted:A]", true)
		if _, _, redacted, _ := s.AgentSessionOutcomeTurns(ctx, row.ID, 1); !redacted {
			t.Fatal("the outcome read does not say the rewritten result is redacted")
		}
		if err := s.RedactAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":"[redacted:A]"}`), json.RawMessage(`{"n":"again"}`)); err != nil {
			t.Fatal(err)
		}
		holds(t, "[redacted:A]", true) // marked: a second rewrite changes nothing

		// Unchanged by redaction, it is only marked.
		stored = unredacted(t, `{"n": "plain"}`)
		if err := s.RedactAgentSessionResult(ctx, row.ID, 1, stored, stored); err != nil {
			t.Fatal(err)
		}
		holds(t, "plain", true)

		// A partial submission keeps the final result, unredacted as it is;
		// a final one replaces it redacted.
		unredacted(t, `{"n": "value"}`)
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":"partial"}`), false); err != nil || !ok {
			t.Fatalf("record partial: ok=%v err=%v", ok, err)
		}
		holds(t, "value", false)
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":"final"}`), true); err != nil || !ok {
			t.Fatalf("record final: ok=%v err=%v", ok, err)
		}
		holds(t, "final", true)
	})

	t.Run("refused for a free-form turn, a stale turn and a finished session", func(t *testing.T) {
		free := live(t, AgentTurnOutput{})
		if ok, err := s.RecordAgentSessionResult(ctx, free.ID, 1, json.RawMessage(`{"n":1}`), true); err != nil || ok {
			t.Fatalf("free-form turn took a result: ok=%v err=%v", ok, err)
		}
		row := live(t, AgentTurnOutput{Schema: schema, Required: true})
		if ok, _ := s.RecordAgentSessionResult(ctx, row.ID, 2, json.RawMessage(`{"n":1}`), true); ok {
			t.Fatal("a turn that does not exist took a result")
		}
		if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='completed' WHERE id=$1`, row.ID); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":1}`), true); err != nil || ok {
			t.Fatalf("a finished session took a result: ok=%v err=%v", ok, err)
		}
		if got := turn(t, row.ID, 1); got.Result != nil {
			t.Fatalf("stored %s", got.Result)
		}
	})

	t.Run("a finished turn keeps its result and its pull request while an editor's sandbox starts", func(t *testing.T) {
		row := live(t, AgentTurnOutput{Schema: schema, Required: true})
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":1}`), true); err != nil || !ok {
			t.Fatalf("the running turn's result: ok=%v err=%v", ok, err)
		}
		if err := s.RecordAgentSessionPullRequest(ctx, row.ID, "https://github.com/bex-co/app/pull/7", 7, "abc"); err != nil {
			t.Fatal(err)
		}
		if _, _, err := s.FinalizeAgentSession(ctx, row.ID, 1, "completed", "", "", ""); err != nil {
			t.Fatal(err)
		}
		started, err := s.BeginAgentSessionEditorStart(ctx, row.ID, "", "alice")
		if err != nil {
			t.Fatal(err)
		}
		if started, err = s.BindAgentSessionEditorSandbox(ctx, row.ID, started.EditorStarts, "sbx-editor-"+row.ID); err != nil || started.Phase != "resuming" {
			t.Fatalf("the editor's start = %+v err=%v", started, err)
		}
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":2}`), true); err != nil || ok {
			t.Fatalf("the finished turn took a result: ok=%v err=%v", ok, err)
		}
		if err := s.RecordAgentSessionPullRequest(ctx, row.ID, "https://github.com/bex-co/app/pull/8", 8, "def"); err != nil {
			t.Fatal(err)
		}
		if got := turn(t, row.ID, 1); string(got.Result) != `{"n": 1}` || !got.ResultFinal {
			t.Fatalf("result = %s final=%v, want the final {n:1} kept", got.Result, got.ResultFinal)
		}
		got, err := s.GetAgentSession(ctx, row.ID)
		if err != nil || got.PRNumber != 7 || got.PRURL != "https://github.com/bex-co/app/pull/7" || got.HeadSHA != "abc" {
			t.Fatalf("pull request = #%d %s at %s err=%v, want #7 at abc", got.PRNumber, got.PRURL, got.HeadSHA, err)
		}
	})

	t.Run("an earlier turn takes no result once the session moved to the next", func(t *testing.T) {
		row := live(t, AgentTurnOutput{Schema: schema, Required: true})
		if _, err := pool.Exec(ctx, `UPDATE agent_sessions SET phase='completed' WHERE id=$1`, row.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.BeginAgentSessionTurn(ctx, row.ID, "again", "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{Schema: schema, Required: true}, nil, nil, nil, ""); err != nil {
			t.Fatal(err)
		}
		if ok, _ := s.RecordAgentSessionResult(ctx, row.ID, 1, json.RawMessage(`{"n":1}`), true); ok {
			t.Fatal("turn 1 took a result while turn 2 is current")
		}
		if ok, err := s.RecordAgentSessionResult(ctx, row.ID, 2, json.RawMessage(`{"n":1}`), true); err != nil || !ok {
			t.Fatalf("the current turn refused: ok=%v err=%v", ok, err)
		}
	})
}
