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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// completerFixture builds a Completer over a fake store holding one running
// session with a live sandbox id, ready for a status-driven finalize.
func completerFixture(status string, statusErr error) (*Completer, *fakeStore, *fakeLifecycle, string) {
	st := newFakeStore()
	config, _ := json.Marshal(AgentConfig{Agent: "codex", Task: "fix the tests"})
	row, _ := st.CreateAgentSession(context.Background(), store.AgentSession{WorkspaceID: "tea-a", Repo: "bex-co/example", Branch: "bex-agent/s1", AgentConfig: config})
	row, _ = st.RecordAgentSessionDispatch(context.Background(), row.ID, "sandbox-1", PhaseRunning, "running", "", row.Turns)
	lc := &fakeLifecycle{status: status, statusErr: statusErr}
	c := &Completer{Store: st, Sandbox: lc}
	return c, st, lc, row.ID
}

// remoteHead is a well-formed pushed head for status fixtures.
const remoteHead = "0123456789abcdef0123456789abcdef01234567"

// gitStatus renders a succeeded driver status carrying git.
func gitStatus(git statusGit) string {
	raw, _ := json.Marshal(statusReport{State: "succeeded", Git: git})
	return string(raw)
}

// succeededStatus is a clean turn: pushed (with the PR already opened by the
// agent and recorded by bex-api) or nothing changed at all.
func succeededStatus(pushed bool) string {
	if !pushed {
		return gitStatus(statusGit{})
	}
	return gitStatus(statusGit{RemoteHead: remoteHead})
}

// recordAgentPR stands in for the gateway PR verb having recorded the agent's
// draft PR on the session mid-turn (ADR090).
func recordAgentPR(st *fakeStore, id string) {
	row := st.rows[id]
	row.PRURL, row.PRNumber, row.HeadSHA = "https://github.com/bex-co/example/pull/7", 7, remoteHead
	st.rows[id] = row
}

// ADR090: the session finalizes with the PR the agent opened itself; the
// Completer contributes only the remote head and no delivery note.
func TestCompleterFinalizesWithTheAgentOpenedPR(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	recordAgentPR(st, id)
	c.Reconcile(context.Background())

	row := st.rows[id]
	if row.Phase != PhaseCompleted || row.HeadSHA != remoteHead || row.PRURL != "https://github.com/bex-co/example/pull/7" || row.PRNumber != 7 || row.DeliveryNote != "" {
		t.Fatalf("completed row = %+v", row)
	}
	if lc.canceled != 1 {
		t.Fatalf("sandbox not torn down: canceled=%d", lc.canceled)
	}
}

// The Completer can never open or edit a PR (ADR090): no field of it is a
// GitHub client or connection store. It asks GitHub two questions, the session
// branch's head (w5/m382) and whether the workspace reaches a repository
// (w9-routine/175), each through an interface with that single method.
func TestCompleterHasNoGitHubDependency(t *testing.T) {
	typ := reflect.TypeOf(Completer{})
	for name, method := range map[string]string{"Heads": "Head", "Repos": "Reaches"} {
		field, ok := typ.FieldByName(name)
		if !ok || field.Type.Kind() != reflect.Interface || field.Type.NumMethod() != 1 || field.Type.Method(0).Name != method {
			t.Fatalf("Completer.%s = %s, want an interface whose only method is %s", name, field.Type, method)
		}
	}
	for i := range typ.NumField() {
		field := typ.Field(i)
		for _, banned := range []string{"github", "GitHub", "PullRequest", "Connection"} {
			if strings.Contains(field.Name, banned) || strings.Contains(field.Type.String(), banned) || strings.Contains(field.Type.PkgPath(), "/github") {
				t.Fatalf("Completer.%s (%s) reintroduces a GitHub path", field.Name, field.Type)
			}
		}
	}
}

// dirtyReason is a driver-worded undelivered reason for fixtures.
const dirtyReason = "The agent left uncommitted changes in the sandbox; they are not on bex-agent/s1."

// Undelivered work never fails the turn: the session completes, records the
// driver's own reasons as the delivery note, and keeps no stale PR it did not
// open.
func TestCompleterUndeliveredWorkCompletesWithANote(t *testing.T) {
	pushedReason := "The agent pushed bex-agent/s1 but did not open a pull request."
	for _, tc := range []struct {
		name string
		git  statusGit
		want string
	}{
		{name: "one reason", git: statusGit{Dirty: true, Undelivered: []string{dirtyReason}}, want: dirtyReason},
		{name: "reasons joined", git: statusGit{RemoteHead: remoteHead, Undelivered: []string{dirtyReason, pushedReason}}, want: dirtyReason + " " + pushedReason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, st, lc, id := completerFixture(gitStatus(tc.git), nil)
			c.Reconcile(context.Background())
			row := st.rows[id]
			if row.Phase != PhaseCompleted || row.FailureReason != "" || row.PRURL != "" || lc.canceled != 1 {
				t.Fatalf("undelivered turn = %+v canceled=%d", row, lc.canceled)
			}
			if row.DeliveryNote != tc.want {
				t.Fatalf("delivery note = %q, want %q", row.DeliveryNote, tc.want)
			}
			view, err := viewOf(row)
			if err != nil || view.DeliveryNote != row.DeliveryNote {
				t.Fatalf("view delivery note = %q err=%v, want %q", view.DeliveryNote, err, row.DeliveryNote)
			}
		})
	}
}

// The driver is the single source of the note: dirty/unpushed flags without
// reasons record no note of the backend's own.
func TestCompleterDerivesNoNoteOfItsOwn(t *testing.T) {
	c, st, _, id := completerFixture(gitStatus(statusGit{Dirty: true, UnpushedCommits: 2}), nil)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseCompleted || row.DeliveryNote != "" {
		t.Fatalf("row = %+v, want no backend-derived note", row)
	}
}

// The untrusted driver's reasons are bounded: control characters stripped,
// each reason capped, at most maxDeliveryReasons kept, blanks dropped.
func TestDeliveryNoteBoundsDriverReasons(t *testing.T) {
	long := strings.Repeat("x", maxDeliveryReasonRunes+50)
	reasons := []string{"a\x1b[31mb\nc", "  ", long}
	for i := range maxDeliveryReasons + 3 {
		reasons = append(reasons, "r"+strconv.Itoa(i))
	}
	note := deliveryNote(statusGit{Undelivered: reasons})
	if strings.ContainsFunc(note, unicode.IsControl) {
		t.Fatalf("note kept control characters: %q", note)
	}
	if !strings.HasPrefix(note, "a [31mb c ") {
		t.Fatalf("note = %q, want control characters replaced", note)
	}
	if !strings.Contains(note, strings.Repeat("x", maxDeliveryReasonRunes)+"…") || strings.Contains(note, strings.Repeat("x", maxDeliveryReasonRunes+1)) {
		t.Fatal("long reason not capped")
	}
	// The blank is dropped, so "a…", the long one and r0..r2 fill the cap.
	if strings.Contains(note, "r3") || !strings.HasSuffix(note, "r2") {
		t.Fatalf("note = %q, want at most %d reasons", note, maxDeliveryReasons)
	}
	if deliveryNote(statusGit{}) != "" {
		t.Fatal("delivered turn produced a note")
	}
}

// A steering turn that delivers clears the previous turn's note; the PR the
// agent recorded earlier survives a later turn that pushed nothing new.
func TestCompleterNoteTracksTheLatestTurn(t *testing.T) {
	c, st, lc, id := completerFixture(gitStatus(statusGit{Dirty: true, Undelivered: []string{dirtyReason}}), nil)
	c.Reconcile(context.Background())
	if st.rows[id].DeliveryNote == "" {
		t.Fatal("dirty turn recorded no note")
	}
	row := st.rows[id]
	row.Phase, row.Turns, row.SandboxID = PhaseRedispatching, 2, "sandbox-2"
	st.rows[id] = row
	st.recordTurn(id, 2, "deliver it", DeliveryRedispatch)
	recordAgentPR(st, id)
	lc.status = succeededStatus(true)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseCompleted || row.DeliveryNote != "" || row.PRNumber != 7 {
		t.Fatalf("delivered steering turn = %+v", row)
	}
}

// fakeHeads is GitHub's view of the session branch for the completer.
type fakeHeads struct {
	head  string
	err   error
	reads []string
}

func (f *fakeHeads) Head(_ context.Context, workspaceID, repository, branch string) (string, error) {
	f.reads = append(f.reads, workspaceID+" "+repository+" "+branch)
	return f.head, f.err
}

// w5/m382: the head recorded, and CI-failure steering keys on, is GitHub's
// head of the session branch, not the sandbox's own report; an unreadable
// GitHub records none rather than the sandbox's word.
func TestCompleterRecordsGitHubsHeadNotTheSandboxs(t *testing.T) {
	const githubHead = "89abcdef0123456789abcdef0123456789abcdef"
	for name, tc := range map[string]struct {
		heads *fakeHeads
		want  string
	}{
		"GitHub disagrees":    {&fakeHeads{head: githubHead}, githubHead},
		"GitHub agrees":       {&fakeHeads{head: remoteHead}, remoteHead},
		"GitHub unreadable":   {&fakeHeads{err: errors.New("github down")}, ""},
		"GitHub answers junk": {&fakeHeads{head: "not-a-sha"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			c, st, _, id := completerFixture(succeededStatus(true), nil)
			c.Heads = tc.heads
			c.Reconcile(context.Background())
			row := st.rows[id]
			if row.Phase != PhaseCompleted || row.HeadSHA != tc.want {
				t.Fatalf("row phase %s head %q, want completed with head %q", row.Phase, row.HeadSHA, tc.want)
			}
			if len(tc.heads.reads) != 1 || tc.heads.reads[0] != "tea-a bex-co/example bex-agent/s1" {
				t.Fatalf("GitHub reads = %v, want the session's own branch once", tc.heads.reads)
			}
		})
	}
}

// A malformed remote head from the untrusted status file is never recorded.
func TestCompleterIgnoresMalformedRemoteHead(t *testing.T) {
	c, st, _, id := completerFixture(gitStatus(statusGit{RemoteHead: "not-a-sha; rm -rf /"}), nil)
	recordAgentPR(st, id)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.HeadSHA != remoteHead || row.Phase != PhaseCompleted {
		t.Fatalf("row = %+v, want the recorded head kept", row)
	}
}

// The ADR051 fix: the Completer harvests the driver's log and persists the
// transcript BEFORE tearing the sandbox down (the log dies with the pod), scoped
// to the session's current turn.
func TestCompleterHarvestsTranscriptBeforeTeardown(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	lc.transcriptLog = `{"at":"t","type":"ui-message","part":{"type":"text","text":"hello"}}
{"at":"t","type":"ui-message","part":{"type":"data-acp","data":{"type":"plan"}}}`
	c.Reconcile(context.Background())

	if lc.readTranscript != 1 {
		t.Fatalf("transcript not harvested: readTranscript=%d", lc.readTranscript)
	}
	if !lc.readTranscriptBeforeCancel {
		t.Fatal("transcript harvested AFTER teardown; the log is gone by then")
	}
	if lc.canceled != 1 {
		t.Fatalf("sandbox not torn down: canceled=%d", lc.canceled)
	}
	// The parsed parts landed in the durable store at turn 1, seq 0..1.
	parts, err := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 2 {
		t.Fatalf("stored %d parts, want 2 (the two log lines)", len(parts))
	}
	if parts[0].Seq != 0 || parts[1].Seq != 1 || parts[0].Turn != 1 {
		t.Fatalf("parts = %+v, want seq 0,1 turn 1", parts)
	}
	if !strings.Contains(string(parts[0].Part), `"text":"hello"`) {
		t.Fatalf("first part = %s, want the driver's `.part` payload", parts[0].Part)
	}
}

// The harvest folds the driver log's chunks into completed items (ADR051 §
// Item model): one row per text block / tool call, transient chunks dropped,
// and the cap counts items, not chunks.
func TestCompleterHarvestStoresCompletedItems(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	var log strings.Builder
	chunks := []string{`{"type":"start"}`, `{"type":"reasoning-start","id":"r"}`}
	for range 6000 { // more chunks than the item cap: one reasoning item
		chunks = append(chunks, `{"type":"reasoning-delta","id":"r","delta":"x"}`)
	}
	chunks = append(chunks, `{"type":"reasoning-end","id":"r"}`,
		`{"type":"tool-input-available","toolCallId":"c","toolName":"Terminal","input":{"command":"ls"},"dynamic":true}`,
		`{"type":"data-acp-info","data":{"toolCallId":"c"},"transient":true}`,
		`{"type":"tool-output-available","toolCallId":"c","output":"ok","dynamic":true}`,
		`{"type":"finish"}`)
	for i, chunk := range chunks {
		fmt.Fprintf(&log, "{\"turn\":1,\"partIndex\":%d,\"part\":%s}\n", i, chunk)
	}
	lc.transcriptLog = log.String()
	c.Reconcile(context.Background())
	parts, _ := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	if len(parts) != 4 {
		t.Fatalf("stored %d rows, want 4 items: %+v", len(parts), parts)
	}
	if !strings.Contains(string(parts[1].Part), `"type":"reasoning"`) || !strings.Contains(string(parts[2].Part), `"output":"ok"`) || parts[2].PartIndex != 6003 {
		t.Fatalf("items = %s / %s", parts[1].Part, parts[2].Part)
	}
	if turn := st.turns[id][1]; !turn.TranscriptComplete || turn.TranscriptTruncated {
		t.Fatalf("6,000-chunk turn marked truncated: %+v", turn)
	}
}

func TestCompleterHarvestItemCap(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	var log strings.Builder
	for i := range maxTranscriptItems + 1 {
		fmt.Fprintf(&log, "{\"turn\":1,\"partIndex\":%d,\"part\":{\"type\":\"data-x\",\"data\":%d}}\n", i, i)
	}
	lc.transcriptLog = log.String()
	c.Reconcile(context.Background())
	if n := len(st.transcript[id]); n != maxTranscriptItems {
		t.Fatalf("stored %d items, want the %d cap", n, maxTranscriptItems)
	}
	if turn := st.turns[id][1]; !turn.TranscriptTruncated || turn.TruncationReason != reasonItemLimit {
		t.Fatalf("capped turn = %+v", turn)
	}
}

// A redispatched (steered) turn's harvest concatenates after the prior turn's
// parts rather than colliding.
func TestCompleterHarvestConcatenatesTurns(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	// Pretend turn 1 was already recorded (seq 0,1).
	_ = st.AppendAgentSessionTranscript(context.Background(), id, []store.AgentSessionTranscriptPart{
		{Seq: 0, Turn: 1, Part: []byte(`{"type":"text","text":"t1"}`)},
		{Seq: 1, Turn: 1, Part: []byte(`{"type":"text","text":"t1b"}`)},
	})
	row := st.rows[id] // this reconcile finalizes turn 2
	row.Turns = 2
	st.rows[id] = row
	st.recordTurn(id, 2, "turn two", DeliveryRedispatch)
	st.startTurn(id, 2)
	lc.transcriptLog = `{"part":{"type":"text","text":"t2"}}`
	c.Reconcile(context.Background())

	parts, _ := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	if len(parts) != 3 {
		t.Fatalf("stored %d parts, want 3 (turn 2 appended)", len(parts))
	}
	if parts[2].Seq != 2 || parts[2].Turn != 2 {
		t.Fatalf("turn-2 part = %+v, want seq 2 turn 2", parts[2])
	}
}

// A live viewer may tee only a prefix before disconnecting. Completion must
// merge the driver's full log by turn-local part index; the old any-row guard
// permanently lost the suffix.
func TestCompleterHarvestMergesAfterPartialLiveTee(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	_ = st.AppendAgentSessionTranscript(context.Background(), id, []store.AgentSessionTranscriptPart{
		{Turn: 1, PartIndex: 0, Part: []byte(`{"type":"start"}`)},
	})
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"start"}}
{"turn":1,"partIndex":1,"part":{"type":"text","text":"survives"}}
{"turn":1,"partIndex":2,"part":{"type":"finish"}}`

	c.Reconcile(context.Background())

	parts, _ := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	if len(parts) != 3 {
		t.Fatalf("partial tee merge stored %d parts, want complete 3: %+v", len(parts), parts)
	}
	for i, part := range parts {
		if part.PartIndex != int64(i) || part.Turn != 1 {
			t.Fatalf("part %d = %+v, want turn-local index %d", i, part, i)
		}
	}
	turn := st.turns[id][1]
	if !turn.TranscriptComplete || turn.TranscriptTruncated {
		t.Fatalf("merged turn completeness = %+v", turn)
	}
}

// The harvest enforces the SAME cumulative session cap as the gateway's live
// tee (w1/m65 F10): seeded near the cap, only the parts that still fit are
// stored — never a per-harvest fresh budget.
func TestCompleterHarvestRespectsCumulativeQuota(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.MaxTranscriptBytes = 100 // small quota so the test needs no 64 MiB payloads
	// Turn 1 already stored 80 bytes; this reconcile finalizes turn 2.
	_ = st.AppendAgentSessionTranscript(context.Background(), id, []store.AgentSessionTranscriptPart{
		{Seq: 0, Turn: 1, Part: []byte(strings.Repeat("x", 80))},
	})
	row := st.rows[id]
	row.Turns = 2
	st.rows[id] = row
	st.recordTurn(id, 2, "turn two", DeliveryRedispatch)
	st.startTurn(id, 2)
	// The harvested part (~56 bytes with its JSON envelope) exceeds the 20
	// bytes left under the cap, so nothing is appended.
	lc.transcriptLog = `{"part":{"type":"text","text":"` + strings.Repeat("y", 30) + `"}}`
	c.Reconcile(context.Background())

	parts, _ := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	var total int64
	for _, p := range parts {
		total += int64(len(p.Part))
	}
	if total > c.MaxTranscriptBytes {
		t.Fatalf("stored transcript = %d bytes, exceeds the %d-byte session cap (harvest quota not cumulative)", total, c.MaxTranscriptBytes)
	}
	if len(parts) != 1 {
		t.Fatalf("stored %d parts, want just the seed (oversized harvest dropped)", len(parts))
	}
	if st.rows[id].Phase != PhaseCompleted || lc.canceled != 1 {
		t.Fatalf("quota truncation blocked finalize/teardown: phase=%s canceled=%d", st.rows[id].Phase, lc.canceled)
	}
	turn := st.turns[id][2]
	if !turn.TranscriptTruncated || turn.TruncationReason == "" {
		t.Fatalf("quota truncation not persisted: %+v", turn)
	}
}

// The driver numbers every part it produced, written or refused, so a gap in
// the turn's indexes — or a log at the driver's byte cap, which drops the tail
// of a turn — marks the transcript truncated; the status file no longer says so.
func TestCompleterMarksTranscriptTruncatedWhenTheDriverDroppedParts(t *testing.T) {
	for name, log := range map[string]string{
		"index gap": `{"turn":1,"partIndex":0,"part":{"type":"start"}}
{"turn":1,"partIndex":2,"part":{"type":"finish"}}`,
		"log at the driver cap": `{"turn":1,"partIndex":0,"part":{"type":"text","text":"` + strings.Repeat("x", driverSessionLogMaxBytes-driverSessionLogFullSlack) + `"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, st, lc, id := completerFixture(succeededStatus(true), nil)
			lc.transcriptLog = log
			c.Reconcile(context.Background())
			turn := st.turns[id][1]
			if turn.TranscriptComplete || !turn.TranscriptTruncated || turn.TruncationReason != reasonDriverTruncated {
				t.Fatalf("turn completeness = %+v, want truncated (%s)", turn, reasonDriverTruncated)
			}
		})
	}
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"start"}}
{"turn":1,"partIndex":1,"part":{"type":"finish"}}`
	c.Reconcile(context.Background())
	if turn := st.turns[id][1]; !turn.TranscriptComplete || turn.TranscriptTruncated {
		t.Fatalf("contiguous turn completeness = %+v, want complete", turn)
	}
}

// Harvest is best-effort: a read failure must not strand the session or block
// teardown.
func TestCompleterHarvestFailureDoesNotBlockTeardown(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	lc.transcriptErr = errors.New("exec unreachable")
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseCompleted || lc.canceled != 1 {
		t.Fatalf("harvest failure blocked finalize/teardown: phase=%s canceled=%d", st.rows[id].Phase, lc.canceled)
	}
}

func TestCompleterNoChangeCompletesWithoutPR(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(false), nil)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseCompleted || row.PRURL != "" || row.DeliveryNote != "" || lc.canceled != 1 {
		t.Fatalf("no-op completion = %+v", row)
	}
}

func TestCompleterFailedTurnRecordsReason(t *testing.T) {
	raw, _ := json.Marshal(statusReport{State: "failed", Error: "agent crashed"})
	c, st, lc, id := completerFixture(string(raw), nil)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed || st.rows[id].FailureReason != "agent crashed" || lc.canceled != 1 {
		t.Fatalf("failed row = %+v", st.rows[id])
	}
}

// captureLog sends the standard logger to a buffer for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &logged
}

// unwritableStore cannot record how a turn ended.
type unwritableStore struct{ *fakeStore }

func (unwritableStore) FinalizeAgentSession(context.Context, string, int, string, string, string, string) (store.AgentSession, store.TerminalTurnFact, error) {
	return store.AgentSession{}, store.TerminalTurnFact{}, errors.New("store down")
}

// What a sandbox's status says in its own words is kept on the session, for
// its reader, and is in no log line.
func TestASandboxesOwnWordsAreNotLogged(t *testing.T) {
	const words = "the sandbox's own words"
	said := func(state string) string {
		raw, _ := json.Marshal(statusReport{State: state, Error: words, Code: words, Cause: words})
		return string(raw)
	}
	for name, tc := range map[string]struct {
		settle func(t *testing.T) (id string)
		want   string
	}{
		"a failed turn": {func(t *testing.T) string {
			c, st, _, id := completerFixture(said(driverStateFailed), nil)
			c.Reconcile(context.Background())
			if row := st.rows[id]; row.Phase != PhaseFailed || row.FailureReason != words {
				t.Errorf("row = %s %q, want it failed with the sandbox's reason", row.Phase, row.FailureReason)
			}
			return id
		}, "failed session="},
		"a failed turn that could not be recorded": {func(_ *testing.T) string {
			c, st, _, id := completerFixture(said(driverStateFailed), nil)
			c.Store = unwritableStore{st}
			c.Reconcile(context.Background())
			return id
		}, "finalize failed-state write errored (session="},
		"an editor's checkout": {func(t *testing.T) string {
			svc, st, lc, id := closedFixture(t)
			if _, err := svc.Resume(caller("alice"), id); err != nil {
				t.Fatal(err)
			}
			lc.status = said(words)
			(&Completer{Store: st, Sandbox: lc, IdleTTL: DefaultIdleTimeout, Now: func() time.Time { return st.now }}).Reconcile(context.Background())
			return id
		}, "the editor's checkout did not report ready (session="},
	} {
		t.Run(name, func(t *testing.T) {
			logged := captureLog(t)
			id := tc.settle(t)
			if line := logged.String(); !strings.Contains(line, tc.want+id) || strings.Contains(line, words) {
				t.Errorf("log %q, want %q and none of the sandbox's words", line, tc.want+id)
			}
		})
	}
}

func TestCompleterLostSandboxFailsSession(t *testing.T) {
	c, st, lc, id := completerFixture("", core.ErrNotFound)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed || !strings.Contains(st.rows[id].FailureReason, "terminated") {
		t.Fatalf("lost-sandbox row = %+v", st.rows[id])
	}
	if st.rows[id].SandboxID != "" || lc.canceled != 1 {
		t.Fatalf("lost sandbox was not reclaimed immediately: row=%+v canceled=%d", st.rows[id], lc.canceled)
	}
	turn := st.turns[id][st.rows[id].Turns]
	if turn.TranscriptComplete || !turn.TranscriptTruncated {
		t.Fatalf("lost-sandbox turn completeness = %+v, want incomplete/truncated", turn)
	}
}

// transientReadErr is a status read the gateway could not complete for now
// (a Pod on a NotReady node), the class the retry window counts.
var transientReadErr = core.NewUnavailableError(sandbox.CodeSandboxUnreachable,
	"the sandbox cannot be reached right now (its pod is not ready); retry shortly", nil)

// Nine minutes of transient status-read failures leave the session working;
// the tenth fails it, under the default 10-minute window.
func TestCompleterRetriesTransientStatusFailuresForTenMinutes(t *testing.T) {
	c, st, lc, id := completerFixture("", transientReadErr)
	start := time.Date(2026, 11, 12, 12, 21, 0, 0, time.UTC)
	now := start
	c.Now = func() time.Time { return now }
	for minute := 0; minute <= 9; minute++ {
		now = start.Add(time.Duration(minute) * time.Minute)
		c.Reconcile(context.Background())
		if st.rows[id].Phase != PhaseRunning || lc.canceled != 0 {
			t.Fatalf("after %d minutes of transient failures: row=%+v canceled=%d", minute, st.rows[id], lc.canceled)
		}
	}
	now = start.Add(10 * time.Minute)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed || st.rows[id].FailureReason != "sandbox status remained unavailable for the 10m retry window" || lc.canceled != 1 {
		t.Fatalf("ten minutes of transient failures: row=%+v canceled=%d", st.rows[id], lc.canceled)
	}
}

// A state the lifecycle server reports and bex does not know waits out the
// window too, and the reason says the state was what could not be read.
func TestCompleterUnknownStateFailsNamingTheUnreadableState(t *testing.T) {
	unknown := core.NewUnavailableError(sandbox.CodeSandboxStateUnknown, "the sandbox runtime reports a state bex does not know; retry shortly", nil)
	c, st, _, id := completerFixture("", unknown)
	start := time.Date(2026, 11, 12, 12, 21, 0, 0, time.UTC)
	now := start
	c.Now = func() time.Time { return now }
	c.Reconcile(context.Background())
	now = start.Add(10 * time.Minute)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed || st.rows[id].FailureReason != "sandbox state was unreadable for the 10m retry window" {
		t.Fatalf("unknown state for the window: row=%+v", st.rows[id])
	}
}

// A successful read resets the window, so two stalls nine minutes each never
// fail the session.
func TestCompleterStatusSuccessResetsTheRetryWindow(t *testing.T) {
	c, st, lc, id := completerFixture("", transientReadErr)
	start := time.Date(2026, 11, 12, 12, 21, 0, 0, time.UTC)
	now := start
	c.Now = func() time.Time { return now }
	at := func(d time.Duration, err error) {
		t.Helper()
		now, lc.statusErr = start.Add(d), err
		c.Reconcile(context.Background())
		if st.rows[id].Phase != PhaseRunning {
			t.Fatalf("at +%v: row=%+v", d, st.rows[id])
		}
	}
	at(0, transientReadErr)
	at(9*time.Minute, transientReadErr)
	at(9*time.Minute+30*time.Second, nil) // the node is back: the empty status file reads fine
	at(10*time.Minute, transientReadErr)
	at(19*time.Minute, transientReadErr)
	now = start.Add(20 * time.Minute)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed {
		t.Fatalf("the second stall lasted the whole window but the session survived: %+v", st.rows[id])
	}
}

// A really-gone sandbox fails at once, even mid-stall.
func TestCompleterNotFoundFailsAtOnceMidStall(t *testing.T) {
	c, st, lc, id := completerFixture("", transientReadErr)
	start := time.Date(2026, 11, 12, 12, 21, 0, 0, time.UTC)
	now := start
	c.Now = func() time.Time { return now }
	c.Reconcile(context.Background())
	now, lc.statusErr = start.Add(time.Minute), core.ErrNotFound
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed || st.rows[id].FailureReason != defaultLostSandboxReason || lc.canceled != 1 {
		t.Fatalf("a gone sandbox did not fail at once: row=%+v canceled=%d", st.rows[id], lc.canceled)
	}
}

// An error that says the platform cannot read sandboxes at all (exec
// unconfigured, the gateway refusing bex-api's tickets) is not about the
// sandbox, so it does not fail or delete the session inside the turn's bound.
func TestCompleterDoesNotCountPlatformReadErrors(t *testing.T) {
	for _, readErr := range []error{core.ErrSandboxesUnavailable, core.ErrForbidden} {
		c, st, lc, id := completerFixture("", readErr)
		start := time.Date(2026, 11, 12, 12, 21, 0, 0, time.UTC)
		now := start
		c.Now = func() time.Time { return now }
		for minute := 0; minute <= 30; minute += 5 {
			now = start.Add(time.Duration(minute) * time.Minute)
			c.Reconcile(context.Background())
		}
		if st.rows[id].Phase != PhaseRunning || lc.canceled != 0 || len(c.statusFailures) != 0 {
			t.Fatalf("%v for 30 minutes: row=%+v canceled=%d streaks=%v", readErr, st.rows[id], lc.canceled, c.statusFailures)
		}
	}
}

// Whatever the error, a turn past its ceiling plus the retry window whose
// status still cannot be read fails: the driver has ended the turn by now,
// and its verdict will never be readable.
func TestCompleterFailsAnUnreadableTurnPastItsCeiling(t *testing.T) {
	for _, readErr := range []error{core.ErrSandboxesUnavailable, core.ErrForbidden, transientReadErr} {
		c, st, lc, id := completerFixture("", readErr)
		c.TurnTimeout, c.StatusReadFailureTTL = time.Hour, 24*time.Hour // only the deadline can fire
		started := st.rows[id].UpdatedAt
		now := started.Add(time.Hour + 24*time.Hour - time.Second)
		c.Now = func() time.Time { return now }
		c.Reconcile(context.Background())
		if st.rows[id].Phase != PhaseRunning {
			t.Fatalf("%v before the deadline: row=%+v", readErr, st.rows[id])
		}
		now = started.Add(time.Hour + 24*time.Hour)
		c.Reconcile(context.Background())
		if st.rows[id].Phase != PhaseFailed || lc.canceled != 1 ||
			st.rows[id].FailureReason != "sandbox status could not be read for 24h after the turn's 1h limit" {
			t.Fatalf("%v past the deadline: row=%+v canceled=%d", readErr, st.rows[id], lc.canceled)
		}
	}
}

// Each status read is bounded at 10 s, and a read cut off by that bound
// counts as transient.
func TestCompleterBoundsEachStatusRead(t *testing.T) {
	c, st, lc, id := completerFixture("", context.DeadlineExceeded)
	c.Now = func() time.Time { return st.now } // the row's clock: on the real one the turn would pass its deadline
	c.Reconcile(context.Background())
	if lc.statusReadBudget <= 0 || lc.statusReadBudget > 10*time.Second {
		t.Fatalf("status read budget = %v, want at most 10s", lc.statusReadBudget)
	}
	if _, counted := c.statusFailures[id]; !counted {
		t.Fatal("a timed-out status read did not count toward the retry window")
	}
}

// Before a lost sandbox is deleted, the session's failure records how its
// container ended when the gateway saw it; a NotFound that recorded nothing
// keeps the default reason.
func TestCompleterLostSandboxRecordsHowItsContainerEnded(t *testing.T) {
	code := 137
	for _, tc := range []struct {
		name    string
		readErr error
		want    string
	}{
		{"OOM killed", &sandbox.TerminatedError{Termination: sandbox.Termination{Reason: "OOMKilled", ExitCode: &code}},
			"the sandbox ran out of memory (exit 137) on the agent template (2 CPU, 4 GB); start a new session on a larger one, agent-4c-8g (4 CPU, 8 GB): pick it as the Sandbox in the dashboard's new-session composer, or run bex agent run --template agent-4c-8g"},
		{"killed by a signal", &sandbox.TerminatedError{Termination: sandbox.Termination{Reason: "Error", ExitCode: &code}}, "the sandbox's agent was killed by signal 9 (exit 137)"},
		{"pod already gone", &sandbox.TerminatedError{}, defaultLostSandboxReason},
		{"lifecycle server only", core.ErrNotFound, defaultLostSandboxReason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, st, lc, id := completerFixture("", tc.readErr)
			c.Reconcile(context.Background())
			if st.rows[id].Phase != PhaseFailed || st.rows[id].FailureReason != tc.want || lc.canceled != 1 {
				t.Fatalf("failure reason = %q (phase %s, canceled %d), want %q", st.rows[id].FailureReason, st.rows[id].Phase, lc.canceled, tc.want)
			}
		})
	}
}

// A session whose sandbox ran out of memory is told which template it had
// and the next larger one a new session can name, or that it already had the
// largest (w10/017). A template the platform no longer registers gets the
// bare reason.
func TestCompleterOutOfMemoryNamesTheSessionsTemplate(t *testing.T) {
	code := 128
	oom := &sandbox.TerminatedError{Termination: sandbox.Termination{Reason: "OOMKilled", ExitCode: &code}}
	for template, want := range map[string]string{
		"agent":       "the sandbox ran out of memory (exit 128) on the agent template (2 CPU, 4 GB); start a new session on a larger one, agent-4c-8g (4 CPU, 8 GB): pick it as the Sandbox in the dashboard's new-session composer, or run bex agent run --template agent-4c-8g",
		"agent-4c-8g": "the sandbox ran out of memory (exit 128) on the agent-4c-8g template (4 CPU, 8 GB), the largest there is",
		"retired":     "the sandbox ran out of memory (exit 128)",
	} {
		t.Run(template, func(t *testing.T) {
			c, st, _, id := completerFixture("", oom)
			row := st.rows[id]
			row.AgentConfig, _ = json.Marshal(AgentConfig{Agent: "codex", Task: "fix the tests", Template: template})
			st.rows[id] = row
			c.Reconcile(context.Background())
			if st.rows[id].Phase != PhaseFailed || st.rows[id].FailureReason != want {
				t.Fatalf("failure reason = %q (phase %s), want %q", st.rows[id].FailureReason, st.rows[id].Phase, want)
			}
		})
	}
}

func TestCompleterBoundsContinuousAmbiguousStatusFailure(t *testing.T) {
	c, st, lc, id := completerFixture("", transientReadErr)
	now := time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return now }
	c.StatusReadFailureTTL = time.Minute
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseRunning {
		t.Fatalf("first transient read finalized session: %+v", st.rows[id])
	}
	now = now.Add(2 * time.Minute)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed || !strings.Contains(st.rows[id].FailureReason, "retry window") {
		t.Fatalf("bounded transient row = %+v", st.rows[id])
	}
	if lc.canceled != 1 || st.rows[id].SandboxID != "" {
		t.Fatalf("bounded transient sandbox not reclaimed: canceled=%d row=%+v", lc.canceled, st.rows[id])
	}
}

func TestCompleterPrunesStatusFailureForSessionThatLeftActiveSet(t *testing.T) {
	c, st, _, id := completerFixture("", transientReadErr)
	c.Now = func() time.Time { return st.now } // the row's clock: on the real one the turn would pass its deadline
	c.Reconcile(context.Background())
	if len(c.statusFailures) != 1 {
		t.Fatalf("status failure streaks=%d, want 1", len(c.statusFailures))
	}
	row := st.rows[id]
	row.Phase = PhaseCanceled
	row.SandboxID = ""
	st.rows[id] = row
	c.Reconcile(context.Background())
	if len(c.statusFailures) != 0 {
		t.Fatalf("status failure streak leaked after cancel: %v", c.statusFailures)
	}
}

func TestCompleterTerminalTransitionIsCASAcrossStaleObservers(t *testing.T) {
	raw, _ := json.Marshal(statusReport{State: "failed", Error: "agent crashed"})
	c, st, lc, id := completerFixture(string(raw), nil)
	stale := st.rows[id]
	c.finalize(context.Background(), stale)
	c.finalize(context.Background(), stale) // a second replica's stale read
	if lc.canceled != 1 {
		t.Fatalf("terminal side effects=%d, want exactly one", lc.canceled)
	}
	if st.rows[id].Phase != PhaseFailed {
		t.Fatalf("terminal row = %+v", st.rows[id])
	}
}

func TestCompleterStillRunningIsLeftAlone(t *testing.T) {
	c, st, _, id := completerFixtureRunning()
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseRunning {
		t.Fatalf("running session was finalized prematurely: %+v", st.rows[id])
	}
}

// completerFixtureRunning is completerFixture with a turn that has just started
// and still runs, on the row's own clock: on the real one the turn would pass
// its limit.
func completerFixtureRunning() (*Completer, *fakeStore, *fakeLifecycle, string) {
	c, st, lc, id := completerFixture(`{"state":"running"}`, nil)
	c.Now = func() time.Time { return st.now }
	return c, st, lc, id
}

// noEndStatuses are what the status file can hold while it names no end of the
// turn: the driver's running report, nothing yet, a torn write, and a state
// bex-api does not know.
var noEndStatuses = map[string]string{
	"running": `{"state":"running"}`, "empty": "", "torn": `{"state":"succ`, "no state": `{}`, "unknown state": `{"state":"paused"}`,
}

// A turn whose status names no end is left alone until its limit and the grace
// for its end to show have both passed. Then it fails as a turn at its limit,
// its sandbox is served no more credentials and is closed.
func TestCompleterEndsATurnWhoseStatusNamesNoEndPastItsLimit(t *testing.T) {
	for name, status := range noEndStatuses {
		t.Run(name, func(t *testing.T) {
			c, st, lc, id := completerFixture(status, nil)
			c.TurnTimeout = 4 * time.Hour
			started := *st.turns[id][1].StartedAt
			now := started.Add(4*time.Hour + 10*time.Minute - time.Second)
			c.Now = func() time.Time { return now }
			served := func() bool {
				return agentsession.CurrentSandboxCaller(st.rows[id], "tea-a", "sandbox-1-0", "uid")
			}
			c.Reconcile(context.Background())
			c.liveWG.Wait()
			if row := st.rows[id]; row.Phase != PhaseRunning || !served() || lc.canceled != 0 || len(lc.interrupts) != 0 {
				t.Fatalf("a second before: row=%+v canceled=%d interrupts=%v, want it left alone", row, lc.canceled, lc.interrupts)
			}
			now = now.Add(time.Second)
			c.Reconcile(context.Background())
			row := st.rows[id]
			if row.Phase != PhaseFailed || row.FailureReasonCode != FailureCodeTurnLimitReached || row.FailureCause != "turn_timeout" ||
				row.FailureReason != "The turn was stopped because its sandbox had not reported an end 10m after its 4h time limit; send a message to continue, or wait for the next run if an automation started it." {
				t.Fatalf("past the limit and the grace: row=%+v, want it failed at its limit", row)
			}
			if served() || lc.canceled != 1 || row.SandboxID != "" {
				t.Fatalf("the ended turn's sandbox: served=%t canceled=%d id=%q, want it refused and closed", served(), lc.canceled, row.SandboxID)
			}
		})
	}
}

// An end the driver did report is believed however late it is read, as after
// an outage of bex-api.
func TestCompleterBelievesAnEndReadPastTheLimit(t *testing.T) {
	c, st, _, id := completerFixture(succeededStatus(true), nil)
	c.Now = func() time.Time { return st.now.Add(48 * time.Hour) }
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseCompleted {
		t.Fatalf("row = %+v, want completed", row)
	}
}

// Only the current turn's own running time counts toward its limit: not the
// age of its session, the time it waited for a sandbox, or the turns before it.
func TestCompleterCountsTheLimitFromTheTurnsStart(t *testing.T) {
	c, st, lc, id := completerFixtureRunning()
	c.TurnTimeout = 4 * time.Hour
	row := st.rows[id]
	row.Turns, row.Phase, row.SandboxID = 2, PhaseRedispatching, ""
	st.rows[id] = row
	accepted := st.now.Add(30 * 24 * time.Hour)
	st.turns[id][2] = store.AgentSessionTurn{SessionID: id, Turn: 2, CreatedAt: accepted}
	now := accepted.Add(9 * time.Hour)
	c.Now = func() time.Time { return now }
	leftAlone := func(when, phase string) {
		t.Helper()
		c.Reconcile(context.Background())
		c.liveWG.Wait()
		if st.rows[id].Phase != phase || lc.canceled != 0 {
			t.Fatalf("%s: row=%+v canceled=%d, want it left alone", when, st.rows[id], lc.canceled)
		}
	}
	leftAlone("waiting for a sandbox for 9 hours", PhaseRedispatching)

	started := now
	row.Phase, row.SandboxID = PhaseRunning, "sandbox-2"
	st.rows[id] = row
	st.turns[id][2] = store.AgentSessionTurn{SessionID: id, Turn: 2, CreatedAt: accepted, StartedAt: &started}
	now = started.Add(4*time.Hour + 9*time.Minute)
	leftAlone("4h09m after its start", PhaseRunning)
	now = started.Add(4*time.Hour + 10*time.Minute)
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseFailed {
		t.Fatalf("4h10m after its start: row=%+v, want failed", st.rows[id])
	}
}

// The driver starts its limit only once the checkout is ready, so a retry
// window set shorter than a boot takes does not cut a turn within its limit.
func TestCompleterAShortRetryWindowDoesNotShortenTheGrace(t *testing.T) {
	c, st, lc, id := completerFixtureRunning()
	c.TurnTimeout, c.StatusReadFailureTTL = 4*time.Hour, time.Second
	c.Now = func() time.Time { return st.turns[id][1].StartedAt.Add(4*time.Hour + 9*time.Minute) }
	c.Reconcile(context.Background())
	c.liveWG.Wait()
	if st.rows[id].Phase != PhaseRunning || lc.canceled != 0 {
		t.Fatalf("row=%+v canceled=%d, want it left alone", st.rows[id], lc.canceled)
	}
}

// Every replica runs a Completer. One that still holds a turn another replica
// has ended since does not end the turn a message began meanwhile.
func TestCompleterAStaleReadDoesNotEndTheNextTurn(t *testing.T) {
	c, st, lc, id := completerFixtureRunning()
	stale := st.rows[id]
	c.Now = func() time.Time { return st.now.Add(24 * time.Hour) }
	next := stale
	next.Turns, next.Phase, next.SandboxID = 2, PhaseRedispatching, ""
	st.rows[id] = next
	st.turns[id][2] = store.AgentSessionTurn{SessionID: id, Turn: 2, CreatedAt: c.now()}
	c.finalize(context.Background(), stale)
	if st.rows[id].Phase != PhaseRedispatching || lc.canceled != 0 || len(lc.interrupts) != 0 {
		t.Fatalf("row=%+v canceled=%d interrupts=%v, want turn 2 left alone", st.rows[id], lc.canceled, lc.interrupts)
	}
}

// An open editor keeps the sandbox of a turn ended at its limit, as any failed
// turn's, so the agent in it is asked to stop. The sandbox closes with the
// editor.
func TestCompleterStopsTheAgentOfAnOverdueTurnAnEditorIsOpenOn(t *testing.T) {
	c, st, lc, id := completerFixtureRunning()
	now := st.now.Add(24 * time.Hour)
	c.Now = func() time.Time { return now }
	st.openSSH[id] = now.Add(-time.Minute)
	c.Reconcile(context.Background())
	if row := st.rows[id]; row.Phase != PhaseFailed || row.SandboxID != "sandbox-1" || lc.canceled != 0 {
		t.Fatalf("with an editor open: row=%+v canceled=%d, want failed with its sandbox kept", row, lc.canceled)
	}
	if want := []string{id + "/sandbox-1/1"}; !reflect.DeepEqual(lc.interrupts, want) {
		t.Fatalf("interrupts = %v, want %v", lc.interrupts, want)
	}
	delete(st.openSSH, id)
	c.Reconcile(context.Background())
	if st.rows[id].SandboxID != "" || lc.canceled != 1 || len(lc.interrupts) != 1 {
		t.Fatalf("editor closed: row=%+v canceled=%d interrupts=%v, want the sandbox closed", st.rows[id], lc.canceled, lc.interrupts)
	}
}

// --- Steering ---

func steerableFixture(t *testing.T) (*Service, *fakeStore, *fakeLifecycle, string) {
	t.Helper()
	svc, st, _, lc := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	// Drive it to a completed terminal state so it is steerable.
	row := st.rows[created.ID]
	row.Phase = PhaseCompleted
	st.rows[created.ID] = row
	return svc, st, lc, created.ID
}

func TestSteerRedispatchesFreshSandboxOnSameBranch(t *testing.T) {
	svc, st, lc, id := steerableFixture(t)
	beforeCreated, beforeCanceled := lc.created, lc.canceled
	view, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "also update the docs"})
	if err != nil {
		t.Fatal(err)
	}
	// Steer returns FAST (w2/m64): the redispatching phase with no ticket; the
	// fresh sandbox is provisioned in the background (the sync runner completes it).
	if view.Phase != PhaseRedispatching || view.SandboxID != "" || view.Ticket != "" || view.URL != "" {
		t.Fatalf("steer should return a fast, ticketless redispatching view: %+v", view)
	}
	if lc.created != beforeCreated+1 || lc.canceled != beforeCanceled+1 {
		t.Fatalf("re-dispatch not clean: created=%d canceled=%d", lc.created, lc.canceled)
	}
	if lc.driverEnv["BEX_AGENT_PROMPT"] != "also update the docs" || lc.branch != "bex-agent/session-test" {
		t.Fatalf("steer env/branch = %v %q", lc.driverEnv, lc.branch)
	}
	// The background re-dispatch converged the store row: a second turn recorded on
	// the redispatch delivery path, adopting the fresh sandbox.
	settled := st.rows[id]
	if settled.Turns != 2 || settled.DeliveryMode != DeliveryRedispatch || settled.Phase != PhaseRunning {
		t.Fatalf("converged row = %+v, want turns=2 redispatch running", settled)
	}
}

// The next turn clears the session's failure, so Steer hands it to the fresh
// agent, which would read the failed turn's cut-short reply as a finished one.
func TestSteerTellsTheAgentWhatTheLastTurnFailedWith(t *testing.T) {
	const reason = "The turn was stopped at its 4h time limit"
	for phase, want := range map[string]string{PhaseFailed: reason, PhaseCompleted: ""} {
		t.Run(phase, func(t *testing.T) {
			svc, st, lc, id := steerableFixture(t)
			row := st.rows[id]
			row.Phase, row.FailureReason = phase, reason
			st.rows[id] = row
			appendTextParts(t, st, id, 1, "half a")
			if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "continue"}); err != nil {
				t.Fatal(err)
			}
			var extract []continuityTurn
			if err := json.Unmarshal([]byte(lc.driverEnv[continuityContextEnv]), &extract); err != nil {
				t.Fatalf("continuity context = %q: %v", lc.driverEnv[continuityContextEnv], err)
			}
			if len(extract) != 1 || extract[0].Reply != "half a" || extract[0].Failure != want {
				t.Fatalf("extract = %+v, want turn 1 with failure %q", extract, want)
			}
		})
	}
}

func TestSteerRejectsCanceledAndInFlightSessions(t *testing.T) {
	svc, st, _, id := steerableFixture(t)

	row := st.rows[id]
	row.Phase = PhaseCanceled
	st.rows[id] = row
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "go"}); !isCode(err, "AGENT_SESSION_NOT_STEERABLE") {
		t.Fatalf("steer canceled = %v", err)
	}

	row = st.rows[id]
	row.Phase = PhaseRunning
	st.rows[id] = row
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "go"}); !isCode(err, "AGENT_SESSION_TURN_IN_FLIGHT") {
		t.Fatalf("steer in-flight = %v", err)
	}
}

func TestSteerRequiresPromptAndAuthorization(t *testing.T) {
	svc, _, _, id := steerableFixture(t)
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "   "}); !isCode(err, "AGENT_SESSION_INPUT_INVALID") {
		t.Fatalf("empty prompt = %v", err)
	}
	if _, err := svc.Steer(caller("bob"), SteerRequest{SessionID: id, Prompt: "go"}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("foreign steer = %v, want forbidden", err)
	}
}

func isCode(err error, code string) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == code
}

// --- Open in Zed: deferred teardown (ADR054 D6) -----------------------------

// While an editor SSH session is open, a finished turn finalizes and captures
// its transcript but leaves the sandbox alive; once the connection closes, the
// reaper reclaims it and clears the sandbox id.
func TestCompleterDefersTeardownWhileEditorSSHOpen(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	lc.transcriptLog = `{"at":"t","type":"ui-message","part":{"type":"text","text":"hi"}}`
	st.openSSH[id] = time.Now() // a live "Open in Zed" session

	c.Reconcile(context.Background())

	if st.rows[id].Phase != PhaseCompleted {
		t.Fatalf("session should still finalize while SSH is open, phase=%s", st.rows[id].Phase)
	}
	if lc.canceled != 0 {
		t.Fatalf("sandbox torn down despite open editor SSH (canceled=%d)", lc.canceled)
	}
	if st.rows[id].SandboxID == "" {
		t.Fatal("sandbox id cleared while teardown is deferred; the reaper would lose the sandbox")
	}
	if len(st.transcript[id]) == 0 {
		t.Fatal("transcript should be captured even while teardown is deferred")
	}

	// The editor disconnects; the next tick reaps the sandbox.
	delete(st.openSSH, id)
	c.Reconcile(context.Background())

	if lc.canceled != 1 {
		t.Fatalf("sandbox not reaped after SSH closed (canceled=%d)", lc.canceled)
	}
	if st.rows[id].SandboxID != "" {
		t.Fatalf("sandbox id not cleared after reap: %q", st.rows[id].SandboxID)
	}
}

// A leaked ssh_sessions row (older than the SSH session cap — a crashed gateway
// replica) must not pin a sandbox forever: teardown proceeds normally.
func TestCompleterStaleSSHRowDoesNotPinSandbox(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	st.openSSH[id] = time.Now().Add(-5 * time.Hour) // older than the 4h grace

	c.Reconcile(context.Background())

	if lc.canceled != 1 {
		t.Fatalf("stale SSH row pinned the sandbox (canceled=%d)", lc.canceled)
	}
	if st.rows[id].SandboxID != "" {
		t.Fatalf("sandbox id not cleared: %q", st.rows[id].SandboxID)
	}
}

// --- w2/m67: last-interaction idle grace ------------------------------------

// With a positive idle grace and no editor connected, a finished turn keeps its
// sandbox until the idle window elapses since the turn end, then the reaper
// reclaims it. This generalizes the D6 immediate reap.
func TestCompleterIdleGraceDefersUntilElapsed(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.IdleTTL = 30 * time.Minute
	base := st.now
	c.Now = func() time.Time { return base }

	c.Reconcile(context.Background()) // finalize; idle ≈ 0 < 30m ⇒ defer
	if st.rows[id].Phase != PhaseCompleted {
		t.Fatalf("turn should finalize while grace holds, phase=%s", st.rows[id].Phase)
	}
	if lc.canceled != 0 || st.rows[id].SandboxID == "" {
		t.Fatalf("sandbox reaped inside the idle grace (canceled=%d, sandbox=%q)", lc.canceled, st.rows[id].SandboxID)
	}

	c.Now = func() time.Time { return base.Add(20 * time.Minute) } // still inside
	c.Reconcile(context.Background())
	if lc.canceled != 0 {
		t.Fatalf("sandbox reaped before grace elapsed (canceled=%d)", lc.canceled)
	}

	c.Now = func() time.Time { return base.Add(40 * time.Minute) } // past the window
	c.Reconcile(context.Background())
	if lc.canceled != 1 {
		t.Fatalf("sandbox not reaped after grace elapsed (canceled=%d)", lc.canceled)
	}
	if st.rows[id].SandboxID != "" {
		t.Fatalf("sandbox id not cleared after reap: %q", st.rows[id].SandboxID)
	}
}

// A finished turn waiting out its idle grace is harvested once when it
// finishes, not on every reaper tick; a part the driver flushed late is still
// captured by one more read right before the sandbox is terminated.
func TestCompleterHarvestsOnceAtFinishAndOnceBeforeTeardown(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.IdleTTL = 2 * time.Hour
	base := st.now
	c.Now = func() time.Time { return base }
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"text","text":"first"}}`

	c.Reconcile(context.Background()) // finalize + harvest + defer
	for i := 1; i <= 5; i++ {
		c.Now = func() time.Time { return base.Add(time.Duration(i) * time.Minute) }
		c.Reconcile(context.Background())
	}
	if lc.readTranscript != 1 || lc.canceled != 0 {
		t.Fatalf("grace ticks re-read the sandbox log: readTranscript=%d canceled=%d", lc.readTranscript, lc.canceled)
	}

	lc.transcriptLog += "\n" + `{"turn":1,"partIndex":1,"part":{"type":"text","text":"late"}}`
	c.Now = func() time.Time { return base.Add(2*time.Hour + time.Minute) }
	c.Reconcile(context.Background())
	if lc.readTranscript != 2 || !lc.readTranscriptBeforeCancel || lc.canceled != 1 {
		t.Fatalf("teardown did not re-harvest first: readTranscript=%d beforeCancel=%v canceled=%d", lc.readTranscript, lc.readTranscriptBeforeCancel, lc.canceled)
	}
	if got := len(st.transcript[id]); got != 2 {
		t.Fatalf("stored %d parts, want the late flush too (2)", got)
	}
}

// A harvest that fails while the sandbox waits out its grace is retried on the
// next tick rather than left for the final pre-teardown read.
func TestCompleterRetriesFailedHarvestDuringGrace(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.IdleTTL = 2 * time.Hour
	base := st.now
	c.Now = func() time.Time { return base }
	lc.transcriptErr = errors.New("gateway hiccup")
	c.Reconcile(context.Background())
	reads := lc.readTranscript

	lc.transcriptErr = nil
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"text","text":"hello"}}`
	c.Now = func() time.Time { return base.Add(time.Minute) }
	c.Reconcile(context.Background())
	if lc.readTranscript != reads+1 || len(st.transcript[id]) != 1 {
		t.Fatalf("failed harvest not retried: reads %d→%d, parts=%d", reads, lc.readTranscript, len(st.transcript[id]))
	}
	c.Now = func() time.Time { return base.Add(2 * time.Minute) }
	c.Reconcile(context.Background())
	if lc.readTranscript != reads+1 {
		t.Fatalf("harvest repeated after it succeeded: reads=%d", lc.readTranscript)
	}
}

// The idle clock is measured from the LATEST interaction: a later editor SSH
// disconnect restarts it past the turn-end, so a reconnect-then-disconnect keeps
// the sandbox alive well after the turn itself finished.
func TestCompleterIdleGraceMeasuredFromLastSSHDisconnect(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.IdleTTL = 30 * time.Minute
	base := st.now
	c.Now = func() time.Time { return base }
	c.Reconcile(context.Background()) // finalize + defer

	// An editor connected then disconnected 35m after the turn end — a fresh
	// interaction that resets the idle clock.
	end := base.Add(35 * time.Minute)
	st.lastSSHEnd[id] = end

	// 40m after the turn end is only 5m after the disconnect: still deferred.
	c.Now = func() time.Time { return base.Add(40 * time.Minute) }
	c.Reconcile(context.Background())
	if lc.canceled != 0 {
		t.Fatalf("reaped 5m after SSH disconnect, grace is 30m (canceled=%d)", lc.canceled)
	}

	// 31m past the disconnect: reaped.
	c.Now = func() time.Time { return end.Add(31 * time.Minute) }
	c.Reconcile(context.Background())
	if lc.canceled != 1 {
		t.Fatalf("not reaped 31m after the last disconnect (canceled=%d)", lc.canceled)
	}
}

// --- w10/m15: idle close after 2h, conversation kept ------------------------

// The whole idle-close journey on the fresh-dispatch path (w10/m15): a finished
// session keeps its sandbox for the 2h idle TTL, is then terminated with its
// transcript harvested and its phase left completed, and a follow-up message
// redispatches a fresh sandbox on the same branch primed with the prior turns
// (ADR047 D3 rung 2) and naming the PR earlier turns opened (ADR090).
func TestIdleSessionClosesAfterTwoHoursAndFollowUpContinuesInFreshSandbox(t *testing.T) {
	svc, st, _, lc := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	id := created.ID
	firstSandbox := st.rows[id].SandboxID
	if firstSandbox == "" || st.rows[id].Phase != PhaseRunning {
		t.Fatalf("create did not dispatch: %+v", st.rows[id])
	}
	recordAgentPR(st, id)
	lc.status = succeededStatus(true)
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"text-start","id":"t"}}
{"turn":1,"partIndex":1,"part":{"type":"text-delta","id":"t","delta":"I fixed the flaky test."}}
{"turn":1,"partIndex":2,"part":{"type":"text-end","id":"t"}}`

	c := &Completer{Store: st, Sandbox: lc, IdleTTL: 2 * time.Hour}
	base := st.now
	c.Now = func() time.Time { return base }
	c.Reconcile(context.Background())
	if st.rows[id].Phase != PhaseCompleted || st.rows[id].SandboxID != firstSandbox {
		t.Fatalf("finished turn must keep its sandbox inside the idle TTL: %+v", st.rows[id])
	}

	c.Now = func() time.Time { return base.Add(2*time.Hour - time.Minute) }
	c.Reconcile(context.Background())
	if lc.canceled != 0 {
		t.Fatalf("sandbox closed before 2h idle (canceled=%d)", lc.canceled)
	}

	c.Now = func() time.Time { return base.Add(2*time.Hour + time.Minute) }
	c.Reconcile(context.Background())
	row := st.rows[id]
	if lc.canceled != 1 || row.SandboxID != "" {
		t.Fatalf("idle sandbox not terminated after 2h: canceled=%d sandbox=%q", lc.canceled, row.SandboxID)
	}
	if row.Phase != PhaseCompleted {
		t.Fatalf("closed session phase = %s, want completed (steerable)", row.Phase)
	}
	if len(st.transcript[id]) == 0 {
		t.Fatal("transcript not kept after the idle close")
	}

	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "now add a regression test"}); err != nil {
		t.Fatalf("follow-up on a closed session: %v", err)
	}
	row = st.rows[id]
	if row.Phase != PhaseRunning || row.SandboxID == "" || row.SandboxID == firstSandbox || row.Turns != 2 {
		t.Fatalf("follow-up did not run in a fresh sandbox: %+v", row)
	}
	if row.DeliveryMode != DeliveryRedispatch || lc.branch != created.Branch {
		t.Fatalf("follow-up delivery=%q branch=%q, want redispatch on %q", row.DeliveryMode, lc.branch, created.Branch)
	}
	var extract []continuityTurn
	if err := json.Unmarshal([]byte(lc.driverEnv[continuityContextEnv]), &extract); err != nil || len(extract) != 1 ||
		extract[0].Reply != "I fixed the flaky test." {
		t.Fatalf("continuity context = %q (%v), want the prior turn's reply", lc.driverEnv[continuityContextEnv], err)
	}
	if lc.driverEnv["BEX_AGENT_PR_URL"] != "https://github.com/bex-co/example/pull/7" || lc.driverEnv["BEX_AGENT_PR_NUMBER"] != "7" {
		t.Fatalf("follow-up PR env = %q/%q", lc.driverEnv["BEX_AGENT_PR_URL"], lc.driverEnv["BEX_AGENT_PR_NUMBER"])
	}
}

// An OPEN editor session pins idle at zero regardless of how far past the grace
// the clock has moved: a live edit is never killed by the idle reaper.
func TestCompleterOpenSSHPinsIdleRegardlessOfGrace(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.IdleTTL = 30 * time.Minute
	base := st.now
	st.openSSH[id] = base.Add(time.Minute) // a live editor within the SSH cap window
	c.Now = func() time.Time { return base.Add(2 * time.Hour) }

	c.Reconcile(context.Background())
	if lc.canceled != 0 {
		t.Fatalf("sandbox reaped despite an open editor SSH, 2h past the grace (canceled=%d)", lc.canceled)
	}
	if st.rows[id].SandboxID == "" {
		t.Fatal("sandbox id cleared while an editor is connected; the reaper would lose it")
	}
}

// w5/m99 t002: a terminal session aged far past the old 8h30m now-window is
// still eligible — eligibility is per-row, not a recency floor.
func TestCompleterReapsTerminalSessionAgedThirtyDays(t *testing.T) {
	c, st, lc, id := completerFixture(succeededStatus(true), nil)
	c.Reconcile(context.Background()) // finalize
	row := st.rows[id]
	row.UpdatedAt = st.now.Add(-30 * 24 * time.Hour)
	row.SandboxID = "sandbox-aged"
	row.Phase, row.Status = PhaseCompleted, PhaseCompleted
	st.rows[id] = row
	lc.canceled = 0

	c.Reconcile(context.Background())
	if lc.canceled != 1 {
		t.Fatalf("30-day-old terminal sandbox not reaped (canceled=%d)", lc.canceled)
	}
	if st.rows[id].SandboxID != "" {
		t.Fatalf("sandbox id still set: %q", st.rows[id].SandboxID)
	}
}

// w5/m99 t002: repeated terminate failures schedule backoff and keep retrying.
func TestCompleterRetriesFailedTerminateWithBackoff(t *testing.T) {
	c, st, lc, id := completerFixture("", nil)
	row := st.rows[id]
	row.Phase, row.Status, row.SandboxID = PhaseCompleted, PhaseCompleted, "sandbox-retry"
	row.UpdatedAt = st.now
	st.rows[id] = row
	lc.cancelErr = errors.New("upstream down")

	base := st.now
	c.Now = func() time.Time { return base }
	c.Reconcile(context.Background())
	if st.rows[id].SandboxID == "" {
		t.Fatal("sandbox id must stay until terminate succeeds")
	}
	if _, ok := st.reapAfter[id]; !ok {
		t.Fatal("expected sandbox_reap_after to be scheduled")
	}

	// Still inside backoff — no second attempt advances the counter past 1.
	c.Now = func() time.Time { return base.Add(30 * time.Second) }
	c.Reconcile(context.Background())
	if st.reapAttempts[id] != 1 {
		t.Fatalf("reap attempts advanced inside backoff: %d", st.reapAttempts[id])
	}

	// Past backoff, still failing — attempt 2.
	c.Now = func() time.Time { return st.reapAfter[id].Add(time.Second) }
	c.Reconcile(context.Background())
	if st.reapAttempts[id] != 2 {
		t.Fatalf("reap attempts = %d, want 2", st.reapAttempts[id])
	}

	// N+1 succeeds.
	lc.cancelErr = nil
	c.Now = func() time.Time { return st.reapAfter[id].Add(time.Second) }
	c.Reconcile(context.Background())
	if lc.canceled != 1 {
		t.Fatalf("successful retry canceled=%d", lc.canceled)
	}
	if st.rows[id].SandboxID != "" {
		t.Fatal("sandbox id not cleared after successful retry")
	}
}

// w5/m99 t003: Completer inventory tick walks tenant keys and classifies.
func TestCompleterInventoryReclaimsBlankedTerminalSandbox(t *testing.T) {
	c, st, lc, id := completerFixture("", nil)
	row := st.rows[id]
	row.Phase, row.Status, row.SandboxID = PhaseCanceled, PhaseCanceled, ""
	st.rows[id] = row

	var calls int
	lc.inventory = func(context.Context) (sandbox.InventoryCounts, error) {
		calls++
		return sandbox.InventoryCounts{
			TerminalOrphan: 1,
			Terminated:     1,
			OldestAge:      map[string]float64{sandbox.InventoryClassTerminalOrphan: 100},
		}, nil
	}
	c.Reconcile(context.Background())
	if calls != 1 {
		t.Fatalf("inventory reconcile calls = %d, want 1", calls)
	}
}

// w5/m99 t004: a failed previous-sandbox teardown leaves a durable intent that
// a later tick retries successfully.
func TestCompleterRetriesPreviousSandboxTeardown(t *testing.T) {
	c, st, lc, id := completerFixture("", nil)
	d := store.AgentDispatch{
		SessionID: id, Turn: 2, WorkspaceID: "tea-a",
		PreviousSandboxID: "sandbox-prev",
	}
	st.dispatches[dispatchKey(id, 2)] = fakeDispatch{intent: d, abandoned: true, next: st.now}
	lc.cleanupErr = errors.New("terminate failed")
	c.Now = func() time.Time { return st.now }

	c.reapPreviousSandboxes(context.Background())
	intent := st.dispatches[dispatchKey(id, 2)]
	if intent.intent.PreviousSandboxID != "sandbox-prev" {
		t.Fatal("failed teardown must keep previous_sandbox_id")
	}
	if !intent.next.After(st.now) {
		t.Fatal("failed teardown must defer next_check_at")
	}

	lc.cleanupErr = nil
	c.Now = func() time.Time { return intent.next.Add(time.Second) }
	c.reapPreviousSandboxes(context.Background())
	if _, ok := st.dispatches[dispatchKey(id, 2)]; ok {
		t.Fatal("successful teardown must clear the intent")
	}
}

// w6/m398: a headless turn has no live tee, so the Completer harvests a
// running turn's driver log itself, at most once per interval. It stores the
// items that are complete, leaves out the one still being written, and never
// marks the turn's transcript: the turn is still running. The turn's final
// harvest then adds the rest and marks it.
func TestCompleterHarvestsARunningTurnsCompletedItems(t *testing.T) {
	c, st, lc, id := completerFixtureRunning()
	c.LiveTranscriptInterval = time.Hour
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"start"}}
{"turn":1,"partIndex":1,"part":{"type":"text","text":"read the tests"}}
{"turn":1,"partIndex":2,"part":{"type":"tool-input-available","toolCallId":"c","toolName":"Terminal","input":{"command":"go test ./..."},"dynamic":true}}
{"turn":1,"partIndex":3,"part":{"type":"tool-output-available","toolCallId":"c","output":"ok","dynamic":true}}
{"turn":1,"partIndex":4,"part":{"type":"text-start","id":"w"}}
{"turn":1,"partIndex":5,"part":{"type":"text-delta","id":"w","delta":"still wri"}}`

	c.Reconcile(context.Background())
	c.liveWG.Wait()
	if lc.readTranscript != 1 {
		t.Fatalf("running turn read %d times, want 1", lc.readTranscript)
	}
	parts, _ := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	var stored []string
	for _, p := range parts {
		stored = append(stored, string(p.Part))
		if p.Partial {
			t.Fatalf("a running turn's harvest stored a partial item: %s", p.Part)
		}
	}
	if len(parts) == 0 || !strings.Contains(strings.Join(stored, "\n"), "go test ./...") || strings.Contains(strings.Join(stored, "\n"), "still wri") {
		t.Fatalf("stored = %v, want the completed text and tool call without the item still being written", stored)
	}
	if turn := st.turns[id][1]; turn.TranscriptComplete || turn.TranscriptTruncated || turn.CompletedAt != nil {
		t.Fatalf("a running turn was marked: %+v", turn)
	}

	// Within the interval, no second read.
	c.Reconcile(context.Background())
	c.liveWG.Wait()
	if lc.readTranscript != 1 {
		t.Fatalf("read %d times within the interval, want 1", lc.readTranscript)
	}

	// The turn ends: its final harvest stores the finished item and marks it.
	lc.status = succeededStatus(true)
	lc.transcriptLog += `
{"turn":1,"partIndex":6,"part":{"type":"text-end","id":"w"}}
{"turn":1,"partIndex":7,"part":{"type":"finish"}}`
	c.Reconcile(context.Background())
	c.liveWG.Wait()
	parts, _ = st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	stored = stored[:0]
	for _, p := range parts {
		stored = append(stored, string(p.Part))
	}
	if !strings.Contains(strings.Join(stored, "\n"), "still wri") {
		t.Fatalf("final harvest stored %v, want the finished item too", stored)
	}
	if turn := st.turns[id][1]; !turn.TranscriptComplete {
		t.Fatalf("finished turn not marked complete: %+v", turn)
	}
}

// Every bex-api replica schedules a running turn's harvest, but only the one
// holding the store's lease reads the log each interval (w4/677): two
// replicas harvested the same 16 MiB log about once a minute each before.
func TestCompleterReplicasShareARunningTurnsHarvest(t *testing.T) {
	a, st, lc, _ := completerFixture(`{"state":"running"}`, nil)
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"text","text":"working"}}`
	clock := time.Unix(1_800_000_000, 0)
	b := &Completer{Store: st, Sandbox: lc}
	for _, c := range []*Completer{a, b} {
		c.Now = func() time.Time { return clock }
		c.LiveTranscriptInterval = time.Minute
	}
	reconcile := func() {
		for _, c := range []*Completer{a, b} {
			c.Reconcile(context.Background())
			c.liveWG.Wait()
		}
	}
	reconcile()
	if lc.readTranscript != 1 || st.harvestRefused != 1 {
		t.Fatalf("two replicas read the running turn %d times (%d refused), want once", lc.readTranscript, st.harvestRefused)
	}
	clock = clock.Add(30 * time.Second) // B tried mid-interval: A's lease holds
	b.live = nil
	reconcile()
	if lc.readTranscript != 1 {
		t.Fatalf("read %d times within the lease, want 1", lc.readTranscript)
	}
	clock = clock.Add(30 * time.Second) // the lease has run out
	reconcile()
	if lc.readTranscript != 2 {
		t.Fatalf("read %d times after the lease ran out, want 2", lc.readTranscript)
	}
}

// Every bex-api replica runs a Completer. When one fails a turn, captures its
// transcript and terminates the sandbox, another replica's reap of the same
// still-listed session reads a sandbox that is gone. That read must not turn
// the captured transcript into a truncated one (found by w9/m387 t008: a
// setup-failed turn showed "transcript read failed" with every part stored).
func TestCompleterAnotherReplicasFailedReadKeepsACapturedTurn(t *testing.T) {
	failed, _ := json.Marshal(statusReport{State: driverStateFailed, Error: `setup step "deps" exited with code 7`, Code: FailureCodeSetupFailed})
	a, st, lc, id := completerFixture(string(failed), nil)
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"text","text":"setup output"}}`
	a.Reconcile(context.Background())
	if turn := st.turns[id][1]; st.rows[id].Phase != PhaseFailed || !turn.TranscriptComplete {
		t.Fatalf("replica A: phase=%s turn=%+v, want failed with a complete transcript", st.rows[id].Phase, turn)
	}

	stale := st.rows[id]
	stale.SandboxID = "sandbox-1" // listed by replica B before A cleared it
	lc.transcriptErr = core.ErrNotFound
	b := &Completer{Store: st, Sandbox: lc}
	b.teardown(context.Background(), stale)
	if turn := st.turns[id][1]; !turn.TranscriptComplete || turn.TranscriptTruncated || turn.TruncationReason != "" {
		t.Fatalf("after replica B's failed read: %+v, want the captured turn kept complete", turn)
	}
}

// A turn no harvest has read yet is still marked when its read fails.
func TestCompleterFailedFirstReadMarksTheTurn(t *testing.T) {
	failed, _ := json.Marshal(statusReport{State: driverStateFailed, Error: "agent turn failed"})
	c, st, lc, id := completerFixture(string(failed), nil)
	lc.transcriptErr = errors.New("exec unreachable")
	c.Reconcile(context.Background())
	if turn := st.turns[id][1]; turn.TranscriptComplete || !turn.TranscriptTruncated || turn.TruncationReason != reasonTranscriptReadFailed {
		t.Fatalf("turn = %+v, want truncated with %q", turn, reasonTranscriptReadFailed)
	}
}

// A sandbox that dies mid-turn keeps what the running turn's harvests stored:
// the turn fails with the transcript up to the last harvest, marked truncated
// with the reason (w6/m398).
func TestCompleterKeepsALostTurnsHarvestedTranscript(t *testing.T) {
	c, st, lc, id := completerFixtureRunning()
	lc.transcriptLog = `{"turn":1,"partIndex":0,"part":{"type":"text","text":"before the kill"}}`
	c.Reconcile(context.Background())
	c.liveWG.Wait()

	lc.statusErr = fmt.Errorf("sandbox gone: %w", core.ErrNotFound)
	lc.transcriptErr = core.ErrNotFound
	c.Reconcile(context.Background())
	c.liveWG.Wait()

	if row := st.rows[id]; row.Phase != PhaseFailed {
		t.Fatalf("phase = %q, want failed", row.Phase)
	}
	parts, _ := st.AgentSessionTranscript(context.Background(), id, -1, 1<<30, 0)
	if len(parts) != 1 || !strings.Contains(string(parts[0].Part), "before the kill") {
		t.Fatalf("lost turn's transcript = %+v, want the item harvested while it ran", parts)
	}
	if turn := st.turns[id][1]; !turn.TranscriptTruncated || turn.TruncationReason == "" {
		t.Fatalf("lost turn = %+v, want truncated with the reason", turn)
	}
}
