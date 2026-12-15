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
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/agenttranscript/uimessagetest"
)

func legacySession(t *testing.T, s *PGStore, workspace string, chunks []json.RawMessage, settle bool, reason string) string {
	t.Helper()
	parts := make([]AgentSessionTranscriptPart, len(chunks))
	for i, c := range chunks {
		parts[i] = AgentSessionTranscriptPart{Turn: 1, PartIndex: int64(i), Part: c}
	}
	return seedSession(t, s, workspace, parts, settle, reason)
}

// seedSession creates a session whose turn 1 holds parts as stored rows.
func seedSession(t *testing.T, s *PGStore, workspace string, parts []AgentSessionTranscriptPart, settle bool, reason string) string {
	t.Helper()
	ctx := context.Background()
	session, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: workspace, Repo: "bex-co/bex",
		AgentConfig: []byte(`{"agent":"claude","task":"t"}`), InitialPrompt: "t",
	})
	if err != nil {
		t.Fatal(err)
	}
	for offset := 0; offset < len(parts); offset += 1000 {
		if err := s.AppendAgentSessionTranscript(ctx, session.ID, parts[offset:min(offset+1000, len(parts))]); err != nil {
			t.Fatal(err)
		}
	}
	if settle {
		if err := s.CompleteAgentSessionTurn(ctx, session.ID, 1, false, reason != "", reason); err != nil {
			t.Fatal(err)
		}
	}
	return session.ID
}

func storedTranscript(t *testing.T, s *PGStore, sessionID string) []AgentSessionTranscriptPart {
	t.Helper()
	rows, err := s.AgentSessionTranscript(context.Background(), sessionID, -1, MaxAgentSessionTranscriptBytes, 0)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func replayedParts(t *testing.T, rows []AgentSessionTranscriptPart) []uimessagetest.Part {
	t.Helper()
	var chunks []json.RawMessage
	for _, row := range rows {
		if row.Item {
			chunks = append(chunks, agenttranscript.Expand(row.Part)...)
		} else {
			chunks = append(chunks, row.Part)
		}
	}
	parts, err := uimessagetest.Merge(chunks)
	if err != nil {
		t.Fatal(err)
	}
	return parts
}

// storedFullOutputs reads every full output of one session turn, keyed by
// uimessagetest.FullKey.
func storedFullOutputs(t *testing.T, s *PGStore, sessionID string, turn int) map[string]string {
	t.Helper()
	rows, err := s.Pool.Query(context.Background(), `
		SELECT tool_call_id, field, output FROM agent_session_tool_outputs WHERE session_id = $1 AND turn = $2`, sessionID, turn)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, field, text string
		if err := rows.Scan(&id, &field, &text); err != nil {
			t.Fatal(err)
		}
		out[uimessagetest.FullKey(id, field)] = text
	}
	return out
}

// A turn keeps its first completion time when its transcript is marked again:
// the Completer harvests once when the turn ends and again when it reaps the
// idle sandbox, two hours later by default, and the second mark must not move
// the turn's end (w6/126).
func TestPGCompleteAgentSessionTurnKeepsTheFirstCompletion(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "turn-completion-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	id := legacySession(t, s, tenant.ID, []json.RawMessage{json.RawMessage(`{"type":"text","text":"done"}`)}, true, "")
	ended := time.Date(2026, 11, 14, 2, 12, 6, 0, time.UTC)
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_session_turns SET completed_at=$2 WHERE session_id=$1 AND turn=1`, id, ended); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteAgentSessionTurn(ctx, id, 1, false, true, "late harvest"); err != nil {
		t.Fatal(err)
	}
	var completed time.Time
	var reason string
	if err := s.Pool.QueryRow(ctx, `SELECT completed_at, truncation_reason FROM agent_session_turns WHERE session_id=$1 AND turn=1`, id).Scan(&completed, &reason); err != nil {
		t.Fatal(err)
	}
	if !completed.Equal(ended) || reason != "late harvest" {
		t.Fatalf("after a second mark: completed_at=%s reason=%q; want %s kept and the new reason", completed.UTC(), reason, ended)
	}
}

// Migration 0256 moves a reaped session's last turn back to its harvest, the
// turn's end, and leaves every turn whose end is not evident: one with rows
// stored at different times (a live tee) and one completed soon after its
// harvest (w6/126).
func TestPGTurnCompletionRepairMigration(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "turn-completion-repair-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	chunks := []json.RawMessage{json.RawMessage(`{"type":"text","text":"a"}`), json.RawMessage(`{"type":"text","text":"b"}`)}
	harvest := time.Date(2026, 11, 14, 2, 12, 6, 0, time.UTC)
	seed := func(completedAfter time.Duration, liveTee bool) string {
		t.Helper()
		id := legacySession(t, s, tenant.ID, chunks, true, "")
		if _, err := s.Pool.Exec(ctx, `UPDATE agent_session_transcripts SET created_at=$2 WHERE session_id=$1`, id, harvest); err != nil {
			t.Fatal(err)
		}
		if liveTee {
			if _, err := s.Pool.Exec(ctx, `UPDATE agent_session_transcripts SET created_at=$2 WHERE session_id=$1 AND seq=0`, id, harvest.Add(-time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.Pool.Exec(ctx, `UPDATE agent_session_turns SET completed_at=$2 WHERE session_id=$1 AND turn=1`, id, harvest.Add(completedAfter)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	reaped := seed(2*time.Hour, false)
	teed := seed(2*time.Hour, true)
	recent := seed(30*time.Minute, false)

	up, err := migrationsFS.ReadFile("migrations/0256_agent_session_turn_completion_repair.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, string(up)); err != nil {
		t.Fatalf("re-run 0256: %v", err)
	}
	completed := func(id string) time.Time {
		t.Helper()
		var at time.Time
		if err := tx.QueryRow(ctx, `SELECT completed_at FROM agent_session_turns WHERE session_id=$1 AND turn=1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at.UTC()
	}
	for _, c := range []struct {
		name, id string
		want     time.Time
	}{
		{"reaped", reaped, harvest},
		{"live tee", teed, harvest.Add(2 * time.Hour)},
		{"recent", recent, harvest.Add(30 * time.Minute)},
	} {
		if got := completed(c.id); !got.Equal(c.want) {
			t.Errorf("%s: completed_at = %s, want %s", c.name, got, c.want)
		}
	}
}

// w10/m18: both writers store a clipped output's full copy idempotently (the
// first write wins, as the gateway role cannot UPDATE), the read is per tool
// call and turn, and the per-session cap refuses a copy that would exceed it.
func TestPGToolFullOutputs(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "tool-full-output-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	tool := func(index int64, id, text string) AgentSessionTranscriptPart {
		return AgentSessionTranscriptPart{Turn: 1, PartIndex: index, Item: true,
			Part:        json.RawMessage(`{"type":"dynamic-tool","toolCallId":"` + id + `","state":"output-available","fullOutput":true}`),
			FullOutputs: []agenttranscript.FullOutput{{ToolCallID: id, Field: agenttranscript.FieldOutput, Text: text}}}
	}
	session := seedSession(t, s, tenant.ID, []AgentSessionTranscriptPart{tool(0, "a", "tee copy")}, false, "")

	// A repeat (a second gateway replica, a reattach) keeps the first copy.
	if err := s.AppendAgentSessionTranscript(ctx, session, []AgentSessionTranscriptPart{tool(0, "a", "other copy")}); err != nil {
		t.Fatal(err)
	}
	// The harvest merge stores the copies of the items it folds.
	if _, err := s.MergeAgentSessionTranscriptItems(ctx, session, TranscriptItemMerge{Turn: 1, Quota: MaxAgentSessionTranscriptBytes,
		Items: []AgentSessionTranscriptPart{tool(0, "a", "harvest copy"), tool(5, "b", "harvested b")}}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.AgentSessionToolOutputs(ctx, session, 1, "a"); err != nil || len(got) != 1 || got["output"] != "tee copy" {
		t.Fatalf("tool a = %v err=%v, want the first copy", got, err)
	}
	if got, _ := s.AgentSessionToolOutputs(ctx, session, 1, "b"); got["output"] != "harvested b" {
		t.Fatalf("tool b = %v", got)
	}
	if got, _ := s.AgentSessionToolOutputs(ctx, session, 2, "a"); len(got) != 0 {
		t.Fatalf("another turn's read = %v, want none", got)
	}
	// w4/518: an id text cannot hold is no such tool call, not a server fault.
	for _, bad := range []string{"\x00", "a\xffb"} {
		if got, err := s.AgentSessionToolOutputs(ctx, session, 1, bad); err != nil || len(got) != 0 {
			t.Fatalf("tool %q = %v err=%v, want none", bad, got, err)
		}
	}

	// The session cap counts every stored copy.
	var used int64
	if err := s.Pool.QueryRow(ctx, `SELECT sum(octet_length(output)) FROM agent_session_tool_outputs WHERE session_id = $1`, session).Scan(&used); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO agent_session_tool_outputs (session_id, turn, tool_call_id, field, output)
		VALUES ($1, 9, 'filler', 'output', repeat('x', $2))`, session, MaxAgentSessionToolOutputBytes-used-10); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendAgentSessionTranscript(ctx, session, []AgentSessionTranscriptPart{tool(7, "big", "eleven byte")}); err != nil {
		t.Fatal(err)
	}
	if err := s.AppendAgentSessionTranscript(ctx, session, []AgentSessionTranscriptPart{tool(8, "fits", "ten bytes!")}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.AgentSessionToolOutputs(ctx, session, 1, "big"); len(got) != 0 {
		t.Fatalf("a copy over the session cap was stored: %v", got)
	}
	if got, _ := s.AgentSessionToolOutputs(ctx, session, 1, "fits"); got["output"] != "ten bytes!" {
		t.Fatalf("a copy exactly at the cap = %v", got)
	}
	// The items themselves are stored either way (their inline head + tail).
	if rows := storedTranscript(t, s, session); len(rows) != 4 {
		t.Fatalf("transcript rows = %d, want 4", len(rows))
	}
}

// The w10/m16 backfill: a legacy raw-chunk turn (the recorded 5,602-chunk
// production turn) compacts to items that render the same content, keeps its
// replay order, clears a part-cap truncation flag only when the rows prove the
// turn complete, leaves a possibly-running turn alone, and re-running is a no-op.
func TestPGCompactAgentSessionTranscripts(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "transcript-compaction-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	fixture, err := uimessagetest.LoadFixture()
	if err != nil {
		t.Fatal(err)
	}
	recorded := legacySession(t, s, tenant.ID, fixture, true, LegacyPartLimitReason)
	small := []json.RawMessage{
		json.RawMessage(`{"type":"start"}`),
		json.RawMessage(`{"type":"text-start","id":"t"}`),
		json.RawMessage(`{"type":"text-delta","id":"t","delta":"all "}`),
		json.RawMessage(`{"type":"text-delta","id":"t","delta":"there"}`),
		json.RawMessage(`{"type":"text-end","id":"t"}`),
		json.RawMessage(`{"type":"finish"}`),
	}
	complete := legacySession(t, s, tenant.ID, small, true, LegacyPartLimitReason)
	running := legacySession(t, s, tenant.ID, small[:3], false, "")
	want := replayedParts(t, storedTranscript(t, s, recorded))

	plan, err := s.CompactAgentSessionTranscripts(ctx, TranscriptCompactionOptions{DryRun: true, BatchSessions: 2})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Turns < 2 || plan.SkippedOpenTurns < 1 || plan.FlagsCleared < 1 {
		t.Fatalf("dry run plan = %+v", plan)
	}
	if n := len(storedTranscript(t, s, recorded)); n != len(fixture) {
		t.Fatalf("dry run wrote: %d rows", n)
	}

	stats, err := s.CompactAgentSessionTranscripts(ctx, TranscriptCompactionOptions{BatchSessions: 2, Logf: t.Logf})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("compaction: %+v", stats)
	rows := storedTranscript(t, s, recorded)
	var bytes int
	for i, row := range rows {
		bytes += len(row.Part)
		if !row.Item || (i > 0 && row.PartIndex <= rows[i-1].PartIndex) {
			t.Fatalf("row %d = %+v: not an item in index order", i, row)
		}
	}
	t.Logf("recorded turn: %d rows → %d rows / %d bytes", len(fixture), len(rows), bytes)
	if len(rows) > 600 {
		t.Fatalf("compacted to %d rows, want ≤ 600", len(rows))
	}
	got := replayedParts(t, rows)
	if len(got) != len(want) {
		t.Fatalf("compacted replay rebuilt %d parts, want %d", len(got), len(want))
	}
	full := storedFullOutputs(t, s, recorded, 1)
	var fullBytes int
	for _, text := range full {
		fullBytes += len(text)
	}
	t.Logf("recorded turn: %d full outputs / %d bytes out of line", len(full), fullBytes)
	if len(full) == 0 {
		t.Fatal("compaction stored no full outputs for the clipped tool outputs")
	}
	for i := range want {
		if want[i]["state"] == "streaming" {
			got[i]["state"] = "streaming" // the recorded turn ends inside a reasoning block
		}
		if _, err := uimessagetest.RestoreFullOutput(got[i], full); err != nil {
			t.Fatalf("part %d: %v", i, err)
		}
		if fmt.Sprint(want[i]) != fmt.Sprint(got[i]) {
			t.Fatalf("part %d differs after compaction", i)
		}
	}
	turns, _ := s.AgentSessionTurns(ctx, recorded)
	if !turns[0].TranscriptTruncated || turns[0].TruncationReason != LegacyPartLimitReason {
		t.Fatalf("recorded turn has no finish, yet its flag changed: %+v", turns[0])
	}
	turns, _ = s.AgentSessionTurns(ctx, complete)
	if turns[0].TranscriptTruncated || !turns[0].TranscriptComplete || turns[0].TruncationReason != "" {
		t.Fatalf("complete turn still flagged: %+v", turns[0])
	}
	if rows := storedTranscript(t, s, complete); len(rows) != 3 || string(rows[1].Part) != `{"type":"text","id":"t","text":"all there","state":"done"}` {
		t.Fatalf("small turn = %+v", rows)
	}
	if rows := storedTranscript(t, s, running); len(rows) != 3 || rows[1].Item {
		t.Fatalf("an open turn was rewritten: %+v", rows)
	}

	again, err := s.CompactAgentSessionTranscripts(ctx, TranscriptCompactionOptions{})
	if err != nil || again.Turns != 0 || again.SkippedOpenTurns < 1 {
		t.Fatalf("re-run = %+v err=%v, want a no-op", again, err)
	}
	if after := storedTranscript(t, s, recorded); fmt.Sprint(after) != fmt.Sprint(rows) {
		t.Fatal("re-run changed the compacted rows")
	}
}

// The part-cap flag is cleared only when the stored rows themselves prove the
// turn complete. A gap in the chunk ordinals, or a turn that already holds an
// item row (a tee that spanned the deploy), still compacts but keeps its flag.
func TestPGCompactionKeepsTheFlagWithoutProofOfCompleteness(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "transcript-compaction-flag-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	row := func(index int64, part string, item bool) AgentSessionTranscriptPart {
		return AgentSessionTranscriptPart{Turn: 1, PartIndex: index, Part: json.RawMessage(part), Item: item}
	}
	gap := seedSession(t, s, tenant.ID, []AgentSessionTranscriptPart{
		row(0, `{"type":"start"}`, false),
		row(1, `{"type":"text-start","id":"t"}`, false),
		row(2, `{"type":"text-delta","id":"t","delta":"hi"}`, false),
		row(3, `{"type":"text-end","id":"t"}`, false),
		row(5, `{"type":"finish"}`, false),
	}, true, LegacyPartLimitReason)
	mixed := seedSession(t, s, tenant.ID, []AgentSessionTranscriptPart{
		row(0, `{"type":"start"}`, false),
		row(1, `{"type":"text","id":"t","text":"hi","state":"done"}`, true),
		row(2, `{"type":"finish"}`, false),
	}, true, LegacyPartLimitReason)

	stats, err := s.CompactAgentSessionTranscripts(ctx, TranscriptCompactionOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if stats.FlagsCleared != 0 {
		t.Fatalf("cleared %d flags without proof of completeness: %+v", stats.FlagsCleared, stats)
	}
	for name, id := range map[string]string{"gap": gap, "mixed": mixed} {
		rows := storedTranscript(t, s, id)
		if len(rows) != 3 || string(rows[1].Part) != `{"type":"text","id":"t","text":"hi","state":"done"}` {
			t.Fatalf("%s: compacted rows = %+v", name, rows)
		}
		for _, r := range rows {
			if !r.Item || r.Partial {
				t.Fatalf("%s: row %+v not a complete item", name, r)
			}
		}
		turns, _ := s.AgentSessionTurns(ctx, id)
		if !turns[0].TranscriptTruncated || turns[0].TruncationReason != LegacyPartLimitReason {
			t.Fatalf("%s: flag changed: %+v", name, turns[0])
		}
	}
}

// The per-session cap counts the copies one transaction already stored: a
// batch whose outputs together exceed the cap keeps the ones that fit, in
// order, and a repeated (conflicting) copy adds nothing to the count.
func TestPGToolFullOutputCapCountsTheSameTransaction(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "tool-full-output-batch-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	session := seedSession(t, s, tenant.ID, nil, false, "")
	half := strings.Repeat("h", MaxAgentSessionToolOutputBytes/2-8)
	tool := func(index int64, id string, outputs ...agenttranscript.FullOutput) AgentSessionTranscriptPart {
		return AgentSessionTranscriptPart{Turn: 1, PartIndex: index, Item: true,
			Part:        json.RawMessage(`{"type":"dynamic-tool","toolCallId":"` + id + `","state":"output-available","fullOutput":true}`),
			FullOutputs: outputs}
	}
	out := func(id, text string) agenttranscript.FullOutput {
		return agenttranscript.FullOutput{ToolCallID: id, Field: agenttranscript.FieldOutput, Text: text}
	}
	if err := s.AppendAgentSessionTranscript(ctx, session, []AgentSessionTranscriptPart{
		tool(0, "a", out("a", half)),
		tool(1, "a-again", out("a", half)), // same key as a: a conflict, not counted
		tool(2, "b", out("b", half)),
		tool(3, "c", out("c", half)), // a + b leave no room
	}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"a": true, "b": true, "c": false} {
		if got, _ := s.AgentSessionToolOutputs(ctx, session, 1, id); (len(got) == 1) != want {
			t.Errorf("tool %s stored = %v, want %v", id, len(got) == 1, want)
		}
	}
}

// A failed transcript read marks only a turn no harvest recorded a verdict on
// (w9/m387 t008): another replica's late read must not undo a capture.
func TestPGMarkAgentSessionTurnHarvestFailedKeepsAnEarlierVerdict(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "turn-unread-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	read := func(id string) (complete, truncated bool, reason string) {
		t.Helper()
		if err := s.Pool.QueryRow(ctx, `SELECT transcript_complete, transcript_truncated, truncation_reason FROM agent_session_turns WHERE session_id=$1 AND turn=1`, id).Scan(&complete, &truncated, &reason); err != nil {
			t.Fatal(err)
		}
		return complete, truncated, reason
	}

	captured := legacySession(t, s, tenant.ID, []json.RawMessage{json.RawMessage(`{"type":"text","text":"done"}`)}, true, "")
	if err := s.CompleteAgentSessionTurn(ctx, captured, 1, true, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAgentSessionTurnHarvestFailed(ctx, captured, 1, "transcript read failed"); err != nil {
		t.Fatal(err)
	}
	if complete, truncated, reason := read(captured); !complete || truncated || reason != "" {
		t.Fatalf("captured turn after a failed read: complete=%t truncated=%t reason=%q, want it kept complete", complete, truncated, reason)
	}

	limited := legacySession(t, s, tenant.ID, []json.RawMessage{json.RawMessage(`{"type":"text","text":"cut"}`)}, true, "")
	if err := s.CompleteAgentSessionTurn(ctx, limited, 1, false, true, "transcript item limit reached"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAgentSessionTurnHarvestFailed(ctx, limited, 1, "transcript read failed"); err != nil {
		t.Fatal(err)
	}
	if _, _, reason := read(limited); reason != "transcript item limit reached" {
		t.Fatalf("truncated turn's reason = %q, want the harvest's own kept", reason)
	}

	unread := legacySession(t, s, tenant.ID, []json.RawMessage{json.RawMessage(`{"type":"text","text":"x"}`)}, true, "")
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_session_turns SET transcript_complete=false, transcript_truncated=false, truncation_reason='' WHERE session_id=$1`, unread); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkAgentSessionTurnHarvestFailed(ctx, unread, 1, "transcript read failed"); err != nil {
		t.Fatal(err)
	}
	if complete, truncated, reason := read(unread); complete || !truncated || reason != "transcript read failed" {
		t.Fatalf("unread turn: complete=%t truncated=%t reason=%q, want truncated with the read failure", complete, truncated, reason)
	}
}

// One replica at a time takes a running turn's harvest (w4/677): a claim
// inside another's lease is refused, the next after it runs out is taken, and
// a session that is gone is never claimed.
func TestPGClaimAgentSessionLiveHarvestLeavesOneReplica(t *testing.T) {
	s, _, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	tenant, err := s.CreateTenant(ctx, "live-harvest-lease-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.DeleteTenant(context.Background(), tenant.ID) })
	session := legacySession(t, s, tenant.ID, []json.RawMessage{json.RawMessage(`{"type":"text","text":"x"}`)}, true, "")
	now := time.Now().UTC().Truncate(time.Second)
	for _, step := range []struct {
		at   time.Duration
		want bool
	}{{0, true}, {0, false}, {59 * time.Second, false}, {time.Minute, true}, {90 * time.Second, false}} {
		claimed, err := s.ClaimAgentSessionLiveHarvest(ctx, session, now.Add(step.at), time.Minute)
		if err != nil || claimed != step.want {
			t.Fatalf("claim at +%s = %t, %v; want %t", step.at, claimed, err, step.want)
		}
	}
	if claimed, err := s.ClaimAgentSessionLiveHarvest(ctx, "ags-gone", now, time.Minute); err != nil || claimed {
		t.Fatalf("claim on a missing session = %t, %v; want refused", claimed, err)
	}
}

func TestPGTranscriptResume(t *testing.T) {
	s, session, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	parent, err := s.GetAgentSession(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	part := func(index int64) AgentSessionTranscriptPart {
		return AgentSessionTranscriptPart{Turn: 1, PartIndex: index, Item: true, Part: []byte(`{"type":"text","text":"abc"}`)}
	}
	parts := []AgentSessionTranscriptPart{part(0), part(3), part(5)}
	parts[2].Partial = true
	id := seedSession(t, s, parent.WorkspaceID, parts, false, "")
	for _, after := range []int{0, 1} {
		prompts, err := s.AgentSessionReplayPrompts(ctx, id, after)
		if err != nil || len(prompts) != 1-after || (after == 0 && prompts[0].Prompt != "t") {
			t.Fatalf("after %d: prompts=%v err=%v", after, prompts, err)
		}
	}
	check := func(index int64, live, valid bool) TranscriptPrefix {
		t.Helper()
		prefix, err := s.AgentSessionTranscriptPrefix(ctx, id, TranscriptPosition{Turn: 1, PartIndex: index}, live)
		if err != nil || prefix.Valid != valid {
			t.Fatalf("after %d: prefix=%+v err=%v", index, prefix, err)
		}
		return prefix
	}
	check(-1, true, true)
	check(1, true, false)
	check(5, true, false)
	if p := check(3, true, true); p.Bytes != int64(2*len(parts[0].Part)) || p.Legacy || len(p.Indexes) != 2 || p.Indexes[0]+p.Indexes[1] != 3 {
		t.Fatalf("live prefix=%+v", p)
	}
	if p := check(3, false, true); len(p.Indexes) > 0 {
		t.Fatalf("settled prefix=%+v", p)
	}
	// A harvest filled an earlier gap after the client saw row 3.
	if err := s.AppendAgentSessionTranscript(ctx, id, []AgentSessionTranscriptPart{part(1)}); err != nil {
		t.Fatal(err)
	}
	check(3, true, false)
	legacy := part(6)
	legacy.Item = false
	id = seedSession(t, s, parent.WorkspaceID, []AgentSessionTranscriptPart{legacy}, false, "")
	if p := check(6, true, true); !p.Legacy {
		t.Fatalf("legacy prefix=%+v", p)
	}
}
