package agentsessions

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/github"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeDispatch struct {
	intent    store.AgentDispatch
	next      time.Time
	abandoned bool
	spec      []byte // the stored input of a waiting dispatch (w10/022)
}

type fakeStore struct {
	// stateListeners are the ListenAgentSessionStates callbacks (the PG
	// LISTEN stand-in); notifyState drives them.
	listenMu sync.Mutex
	// rowMu guards rows/getCalls for the wait tests, where a goroutine moves a
	// session's phase while a waiter reads it.
	rowMu          sync.Mutex
	stateListeners []func(string)
	dispatches     map[string]fakeDispatch
	rows           map[string]store.AgentSession
	getCalls       int
	now            time.Time
	transcript     map[string]map[int64]store.AgentSessionTranscriptPart
	turns          map[string]map[int]store.AgentSessionTurn
	// savingTurns are the sessions whose stopped turn's disk is being saved:
	// only the retention-aware read, which the API uses, says so (the real
	// store derives it from the retained image's row, which the SSH gateway's
	// database role cannot read).
	savingTurns map[string]bool
	// openSSH models the ssh_sessions table for the teardown-deferral tests
	// (ADR054 D6): resource id -> the started_at of a still-open editor session.
	openSSH map[string]time.Time
	// lastSSHEnd models the most recent editor SSH disconnect for the idle-grace
	// tests (w2/m67): resource id -> ended_at of the last closed
	// session. Absent ⇒ no prior SSH disconnect for that resource.
	lastSSHEnd   map[string]time.Time
	reapAfter    map[string]time.Time
	reapAttempts map[string]int
	// liveHarvestUntil models agent_sessions.live_harvest_until; harvestRefused
	// counts the claims refused (another replica's lease was current).
	liveHarvestUntil map[string]time.Time
	harvestRefused   int
	// modelFailures models agent_session_turns.model_failure_statuses.
	modelFailures map[string]map[int][]int
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		rows:         map[string]store.AgentSession{},
		dispatches:   map[string]fakeDispatch{},
		now:          time.Unix(1_800_000_000, 0).UTC(),
		transcript:   map[string]map[int64]store.AgentSessionTranscriptPart{},
		turns:        map[string]map[int]store.AgentSessionTurn{},
		openSSH:      map[string]time.Time{},
		lastSSHEnd:   map[string]time.Time{},
		reapAfter:    map[string]time.Time{},
		reapAttempts: map[string]int{},
	}
}

func TestAgentSelectorIsClosedAndResolvesOnlyAbsoluteImagePaths(t *testing.T) {
	advertised := make(map[string]struct{})
	for _, profile := range agentProfiles() {
		advertised[profile.ID] = struct{}{}
		if _, ok := agentsession.LookupAgentProfile(profile.ID); !ok {
			t.Errorf("advertised agent %q has no installed adapter contract", profile.ID)
		}
	}
	if len(advertised) != len(agentsession.AgentProfileIDs()) {
		t.Fatalf("advertised agents = %v, adapter contracts = %v", advertised, agentsession.AgentProfileIDs())
	}
	for id, want := range map[string]string{
		"claude": "/usr/local/bin/claude-agent-acp",
		"codex":  "/usr/local/bin/codex-acp",
		"gemini": "/usr/local/bin/gemini",
	} {
		req := CreateRequest{Repo: str("bex-co/example"), Branch: "bex-agent/test", AgentConfig: AgentConfig{Agent: id, Task: "test"}}
		if err := validateCreate(&req); err != nil {
			t.Fatalf("validate supported agent %q: %v", id, err)
		}
		if got := agentCommand(req.AgentConfig.Agent); got != want || !strings.HasPrefix(got, "/") {
			t.Errorf("agentCommand(%q) = %q, want absolute %q", id, got, want)
		}
	}
	for _, agent := range []string{"./adapter", "/workspace/adapter", "claude-agent-acp", "unknown"} {
		req := CreateRequest{Repo: str("bex-co/example"), Branch: "bex-agent/test", AgentConfig: AgentConfig{Agent: agent, Task: "test"}}
		if err := validateCreate(&req); err == nil {
			t.Errorf("validateCreate accepted unsupported agent %q", agent)
		}
	}
}

func TestAgentProfileRejectsProviderEndpointOverride(t *testing.T) {
	if endpoint, _, err := createEgress(AgentConfig{Agent: "claude"}, nil, nil, false); err != nil || endpoint != "https://api.anthropic.com/v1" {
		t.Fatalf("registered claude endpoint = %q, err=%v", endpoint, err)
	}
	if _, _, err := createEgress(AgentConfig{Agent: "claude", ModelEndpoint: "https://models.attacker.example/v1"}, nil, nil, false); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("custom provider endpoint error = %v, want bad request", err)
	}
}

func (f *fakeStore) AgentSessionSSHActivity(_ context.Context, resourceID string, freshSince time.Time) (bool, *time.Time, error) {
	started, ok := f.openSSH[resourceID]
	hasFreshOpen := ok && !started.Before(freshSince)
	var lastEnded *time.Time
	if ended, ok := f.lastSSHEnd[resourceID]; ok {
		e := ended
		lastEnded = &e
	}
	return hasFreshOpen, lastEnded, nil
}

func (f *fakeStore) CountActiveAgentSessions(_ context.Context, workspaceID string, c store.AgentSessionCount) (int, error) {
	n := 0
	for _, row := range f.rows {
		if (!c.AllWorkspaces && row.WorkspaceID != workspaceID) || !slices.Contains(store.ActiveAgentSessionPhases, row.Phase) ||
			(c.WithSandbox && row.SandboxID == "") || row.ID == c.ExcludeID {
			continue
		}
		if c.Agent != "" {
			var config AgentConfig
			if json.Unmarshal(row.AgentConfig, &config) != nil || config.Agent != c.Agent {
				continue
			}
		}
		n++
	}
	return n, nil
}

func (f *fakeStore) ListTerminalAgentSessionsWithSandbox(_ context.Context, now time.Time) ([]store.AgentSession, error) {
	terminal := map[string]bool{PhaseCompleted: true, PhaseFailed: true, PhaseCanceled: true}
	out := []store.AgentSession{}
	for _, row := range f.rows {
		if !terminal[row.Phase] || row.SandboxID == "" {
			continue
		}
		if after, ok := f.reapAfter[row.ID]; ok && after.After(now) {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

func (f *fakeStore) ScheduleAgentSessionSandboxReap(_ context.Context, id string, now time.Time) error {
	if f.reapAfter == nil {
		f.reapAfter = map[string]time.Time{}
	}
	f.reapAttempts[id]++
	mins := 1 << min(f.reapAttempts[id]-1, 6)
	if mins > 60 {
		mins = 60
	}
	f.reapAfter[id] = now.Add(time.Duration(mins) * time.Minute)
	return nil
}

func (f *fakeStore) ListSandboxTenantKeys(context.Context) ([]store.SandboxTenantKey, error) {
	seen := map[string]struct{}{}
	var out []store.SandboxTenantKey
	for _, row := range f.rows {
		if _, ok := seen[row.WorkspaceID]; ok {
			continue
		}
		seen[row.WorkspaceID] = struct{}{}
		out = append(out, store.SandboxTenantKey{WorkspaceID: row.WorkspaceID, APIKey: "test-key"})
	}
	return out, nil
}

func (f *fakeStore) ListPreviousSandboxTeardownsDue(_ context.Context, now time.Time) ([]store.AgentDispatch, error) {
	var out []store.AgentDispatch
	for _, intent := range f.dispatches {
		if intent.intent.PreviousSandboxID == "" {
			continue
		}
		if !intent.next.IsZero() && intent.next.After(now) {
			continue
		}
		out = append(out, intent.intent)
	}
	return out, nil
}

func (f *fakeStore) ClearPreviousSandboxTeardown(_ context.Context, sessionID string, turn int) error {
	key := dispatchKey(sessionID, turn)
	intent, ok := f.dispatches[key]
	if !ok {
		return nil
	}
	intent.intent.PreviousSandboxID = ""
	if intent.abandoned {
		delete(f.dispatches, key)
		return nil
	}
	f.dispatches[key] = intent
	return nil
}

func (f *fakeStore) HoldAgentSessionSandbox(context.Context, string, int, string, store.AgentSessionFailure, time.Time) (store.TerminalTurnFact, error) {
	return store.TerminalTurnFact{}, store.ErrNotFound
}

func (f *fakeStore) DeferPreviousSandboxTeardown(_ context.Context, sessionID string, turn int, next time.Time) error {
	key := dispatchKey(sessionID, turn)
	intent := f.dispatches[key]
	intent.intent.SessionID = sessionID
	intent.intent.Turn = turn
	// A live intent's check is only ever moved later (the PG GREATEST).
	if intent.abandoned || next.After(intent.next) {
		intent.next = next
	}
	f.dispatches[key] = intent
	return nil
}

func (f *fakeStore) ClearAgentSessionSandbox(_ context.Context, id, sandboxID string) error {
	if row, ok := f.rows[id]; ok && sandboxID != "" && (row.SandboxID == sandboxID || (row.SandboxID == "" && row.EditorSandboxID == sandboxID)) {
		row.SandboxID = ""
		if row.EditorSandboxID == sandboxID {
			row.EditorSandboxID = ""
		}
		f.rows[id] = row
		delete(f.reapAfter, id)
	}
	return nil
}

func (f *fakeStore) AppendAgentSessionTranscript(_ context.Context, id string, parts []store.AgentSessionTranscriptPart) error {
	if f.transcript[id] == nil {
		f.transcript[id] = map[int64]store.AgentSessionTranscriptPart{}
	}
	for _, p := range parts {
		index := p.PartIndex
		if index == 0 && p.Seq > 0 {
			index = p.Seq
		}
		duplicate := false
		for _, existing := range f.transcript[id] {
			if existing.Turn == p.Turn && existing.PartIndex == index {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		seq := f.nextTranscriptSeq(id)
		p.Seq, p.PartIndex = seq, index
		f.transcript[id][seq] = p
	}
	return nil
}

// AgentSessionTranscript is a test-only read-back (not on the Store interface):
// returns the session's parts in seq order, capped at maxBytes of payload like
// the real store's bounded read.
func (f *fakeStore) AgentSessionTranscript(_ context.Context, id string, afterSeq int64, maxBytes int64, limit int) ([]store.AgentSessionTranscriptPart, error) {
	out := make([]store.AgentSessionTranscriptPart, 0)
	for seq, p := range f.transcript[id] {
		if seq > afterSeq {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	var total int64
	for i, p := range out {
		if total+int64(len(p.Part)) > maxBytes {
			return out[:i], nil
		}
		total += int64(len(p.Part))
	}
	return out, nil
}

// AgentSessionTranscriptReplay mirrors the PG ordered read: (turn,
// part_index) order (seq breaks ties for hand-seeded rows), byte-budgeted.
func (f *fakeStore) AgentSessionTranscriptReplay(_ context.Context, id string, after store.TranscriptPosition, maxBytes int64, limit int) ([]store.AgentSessionTranscriptPart, error) {
	out := make([]store.AgentSessionTranscriptPart, 0)
	for _, p := range f.transcript[id] {
		if p.Turn > after.Turn || (p.Turn == after.Turn && p.PartIndex > after.PartIndex) {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Turn != b.Turn {
			return a.Turn < b.Turn
		}
		if a.PartIndex != b.PartIndex {
			return a.PartIndex < b.PartIndex
		}
		return a.Seq < b.Seq
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	var total int64
	for i, p := range out {
		if total+int64(len(p.Part)) > maxBytes {
			return out[:i], nil
		}
		total += int64(len(p.Part))
	}
	return out, nil
}

func (f *fakeStore) AgentSessionTranscriptBytes(_ context.Context, id string) (int64, error) {
	var total int64
	for _, p := range f.transcript[id] {
		total += int64(len(p.Part))
	}
	return total, nil
}

func (f *fakeStore) AgentSessionTranscriptMaxSeq(_ context.Context, id string) (int64, bool, error) {
	max, ok := int64(-1), false
	for seq := range f.transcript[id] {
		if !ok || seq > max {
			max, ok = seq, true
		}
	}
	return max, ok, nil
}

func (f *fakeStore) AgentSessionTranscriptTurnMaxIndex(_ context.Context, id string, turn int) (int64, bool, error) {
	max, ok := int64(-1), false
	for _, p := range f.transcript[id] {
		if p.Turn == turn && (!ok || p.PartIndex > max) {
			max, ok = p.PartIndex, true
		}
	}
	return max, ok, nil
}

// AgentSessionToolOutputs mirrors the PG side table: the full outputs the
// stored items of that turn carried, first write wins.
func (f *fakeStore) AgentSessionToolOutputs(_ context.Context, id string, turn int, toolCallID string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range f.transcript[id] {
		for _, full := range p.FullOutputs {
			if p.Turn == turn && full.ToolCallID == toolCallID {
				if _, ok := out[full.Field]; !ok {
					out[full.Field] = full.Text
				}
			}
		}
	}
	return out, nil
}

func (f *fakeStore) nextTranscriptSeq(id string) int64 {
	next := int64(0)
	for seq := range f.transcript[id] {
		next = max(next, seq+1)
	}
	return next
}

// MergeAgentSessionTranscriptItems mirrors the PG merge: insert missing item
// indexes, upgrade partial rows, charge the cumulative quota.
func (f *fakeStore) MergeAgentSessionTranscriptItems(ctx context.Context, id string, m store.TranscriptItemMerge) (store.TranscriptMergeResult, error) {
	var res store.TranscriptMergeResult
	total, err := f.AgentSessionTranscriptBytes(ctx, id)
	if err != nil {
		return res, err
	}
	if f.transcript[id] == nil {
		f.transcript[id] = map[int64]store.AgentSessionTranscriptPart{}
	}
	for _, it := range m.Items {
		var existing *store.AgentSessionTranscriptPart
		for seq, p := range f.transcript[id] {
			if p.Turn == m.Turn && p.PartIndex == it.PartIndex {
				p := p
				existing = &p
				existing.Seq = seq
				break
			}
		}
		size := int64(len(it.Part))
		if existing != nil {
			if !existing.Partial || it.Partial {
				continue
			}
			if total-int64(len(existing.Part))+size > m.Quota {
				res.QuotaReached = true
				return res, nil
			}
			// The complete copy replaces the partial under a fresh seq.
			delete(f.transcript[id], existing.Seq)
			total += size - int64(len(existing.Part))
			it.Seq, it.Turn, it.Item, it.Partial = f.nextTranscriptSeq(id), m.Turn, true, false
			f.transcript[id][it.Seq] = it
			res.Upgraded++
			continue
		}
		if total+size > m.Quota {
			res.QuotaReached = true
			return res, nil
		}
		it.Seq, it.Turn, it.Item = f.nextTranscriptSeq(id), m.Turn, true
		f.transcript[id][it.Seq] = it
		total += size
		res.Inserted++
	}
	return res, nil
}

func (f *fakeStore) AgentSessionTurns(_ context.Context, id string) ([]store.AgentSessionTurn, error) {
	out := make([]store.AgentSessionTurn, 0, len(f.turns[id]))
	for _, turn := range f.turns[id] {
		out = append(out, turn)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Turn < out[j].Turn })
	return out, nil
}

func (f *fakeStore) AgentSessionTurnStart(_ context.Context, id string, turn int) (time.Time, error) {
	row, ok := f.turns[id][turn]
	switch {
	case !ok:
		return time.Time{}, store.ErrNotFound
	case row.StartedAt == nil:
		return row.CreatedAt, nil
	}
	return *row.StartedAt, nil
}

func (f *fakeStore) AgentSessionTurnStarter(_ context.Context, id string, turn int) (string, error) {
	row, ok := f.rows[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return cmp.Or(f.turns[id][turn].StartedBy, row.CreatedBy), nil
}

func (f *fakeStore) AgentSessionOutcomeTurns(ctx context.Context, sessionID string, current int) (int, json.RawMessage, bool, error) {
	latest := -1
	var result json.RawMessage
	redacted := false
	for _, turn := range f.turns[sessionID] {
		if turn.CompletedAt != nil {
			latest = max(latest, turn.Turn)
		}
		if turn.Turn == current && turn.ResultFinal {
			result, redacted = turn.Result, turn.ResultRedacted
		}
	}
	return latest, result, redacted, nil
}

func (f *fakeStore) AgentSessionTurnsWithRetention(ctx context.Context, id string) ([]store.AgentSessionTurn, error) {
	out, err := f.AgentSessionTurns(ctx, id)
	if f.savingTurns[id] {
		for i := range out {
			if out[i].Interrupted && out[i].Retention == "" {
				out[i].Retention = store.TurnRetentionSaving
			}
		}
	}
	return out, err
}

func (f *fakeStore) CompleteAgentSessionTurn(_ context.Context, id string, turn int, complete, truncated bool, reason string) error {
	row, ok := f.turns[id][turn]
	if !ok {
		return store.ErrNotFound
	}
	row.TranscriptComplete, row.TranscriptTruncated, row.TruncationReason = complete, truncated, reason
	at := f.now
	row.CompletedAt = &at
	f.turns[id][turn] = row
	return nil
}

func (f *fakeStore) ClaimAgentSessionLiveHarvest(_ context.Context, id string, now time.Time, lease time.Duration) (bool, error) {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	if until, held := f.liveHarvestUntil[id]; held && until.After(now) {
		f.harvestRefused++
		return false, nil
	}
	if f.liveHarvestUntil == nil {
		f.liveHarvestUntil = map[string]time.Time{}
	}
	f.liveHarvestUntil[id] = now.Add(lease)
	return true, nil
}

func (f *fakeStore) MarkAgentSessionTurnHarvestFailed(_ context.Context, id string, turn int, reason string) error {
	row, ok := f.turns[id][turn]
	if !ok || row.TranscriptComplete || row.TranscriptTruncated {
		return nil
	}
	row.TranscriptTruncated, row.TruncationReason = true, reason
	if row.CompletedAt == nil {
		at := f.now
		row.CompletedAt = &at
	}
	f.turns[id][turn] = row
	return nil
}

func (f *fakeStore) RequestAgentSessionTurnInterrupt(_ context.Context, id string, turn int) error {
	row, ok := f.turns[id][turn]
	if !ok {
		return store.ErrNotFound
	}
	if row.InterruptRequestedAt == nil {
		at := f.now
		row.InterruptRequestedAt = &at
		f.turns[id][turn] = row
	}
	return nil
}

func (f *fakeStore) MarkAgentSessionTurnInterrupted(_ context.Context, id string, turn int) error {
	row, ok := f.turns[id][turn]
	if !ok {
		return store.ErrNotFound
	}
	row.Interrupted = true
	f.turns[id][turn] = row
	return nil
}

func (f *fakeStore) setTurnOutput(id string, turn int, output store.AgentTurnOutput) {
	row := f.turns[id][turn]
	row.OutputSchema, row.OutputRequired = output.Schema, output.Required
	f.turns[id][turn] = row
}

func (f *fakeStore) setTurnSkills(id string, turn int, skills []store.TurnSkill) {
	row := f.turns[id][turn]
	row.Skills = slices.Clone(skills)
	f.turns[id][turn] = row
}

// RecordAgentSessionResult mirrors the store: only a live session's current
// turn that carries a schema takes a result, and a non-final submission is
// accepted but never replaces a final one.
func (f *fakeStore) RecordAgentSessionResult(_ context.Context, id string, turn int, result json.RawMessage, final bool) (bool, error) {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	session, ok := f.rows[id]
	row, hasTurn := f.turns[id][turn]
	live := session.Phase == PhaseCreating || session.Phase == PhaseRunning || session.Phase == PhaseResuming || session.Phase == PhaseRedispatching
	if !ok || !hasTurn || !live || session.Turns != turn || len(row.OutputSchema) == 0 {
		return false, nil
	}
	if !row.ResultFinal || final {
		row.Result, row.ResultRedacted = result, true
	}
	row.ResultFinal = row.ResultFinal || final
	f.turns[id][turn] = row
	return true, nil
}

// RedactAgentSessionResult mirrors the store: it writes only while the row
// still holds stored, not marked redacted.
func (f *fakeStore) RedactAgentSessionResult(_ context.Context, id string, turn int, stored, redacted json.RawMessage) error {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	row, ok := f.turns[id][turn]
	if ok && !row.ResultRedacted && string(row.Result) == string(stored) {
		row.Result, row.ResultRedacted = redacted, true
		f.turns[id][turn] = row
	}
	return nil
}

func (f *fakeStore) StampAgentSessionFailureCode(_ context.Context, id, reason, code, cause string) error {
	if row, ok := f.rows[id]; ok && row.Phase == PhaseFailed && row.FailureReason == reason {
		row.FailureReasonCode, row.FailureCause = code, cause
		f.rows[id] = row
	}
	return nil
}

func (f *fakeStore) AgentSessionModelFailures(_ context.Context, id string, turn int) ([]int, error) {
	return f.modelFailures[id][turn], nil
}

func (f *fakeStore) recordTurn(id string, turn int, prompt, delivery string) {
	if f.turns[id] == nil {
		f.turns[id] = map[int]store.AgentSessionTurn{}
	}
	f.turns[id][turn] = store.AgentSessionTurn{SessionID: id, Turn: turn, Prompt: prompt, DeliveryMode: delivery, CreatedAt: f.now}
}

func (f *fakeStore) CreateAgentSession(ctx context.Context, in store.AgentSession) (store.AgentSession, error) {
	if in.AdmissionLimit > 0 {
		if n, _ := f.CountActiveAgentSessions(ctx, in.WorkspaceID, in.AdmissionCount); n >= in.AdmissionLimit {
			return store.AgentSession{}, store.ErrAgentSessionAdmissionLimit
		}
	}
	if in.IdempotencyKey != "" {
		if _, _, err := f.FindAgentSessionByIdempotencyKey(context.Background(), in.WorkspaceID, in.IdempotencyKey); err == nil {
			return store.AgentSession{}, store.ErrAgentSessionIdempotencyKey
		}
	}
	in.ID, in.Phase, in.CreatedAt, in.UpdatedAt = ids.New(ids.AgentSession), PhaseCreating, f.now, f.now
	if in.Repo != "" && in.Branch == "" {
		in.Branch = store.DefaultAgentBranchPrefix + in.ID
	}
	f.rows[in.ID] = in
	prompt := in.InitialPrompt
	if prompt == "" {
		var config AgentConfig
		_ = json.Unmarshal(in.AgentConfig, &config)
		prompt = config.Task
	}
	if prompt != "" {
		f.recordTurn(in.ID, 1, prompt, "")
		f.setTurnOutput(in.ID, 1, in.InitialOutput)
		f.setTurnSkills(in.ID, 1, in.InitialSkills)
		in.Turns = 1
		f.rows[in.ID] = in
	}
	f.addDispatch(in)
	return in, nil
}

func (f *fakeStore) BeginAgentSessionTurn(_ context.Context, id, prompt, delivery, phase, status string, _ store.AgentAttachmentBinding, output store.AgentTurnOutput, secretNames []string, skills []store.TurnSkill, model *string, startedBy string) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	if model != nil {
		var config map[string]any
		if err := json.Unmarshal(row.AgentConfig, &config); err != nil {
			return store.AgentSession{}, err
		}
		if config == nil {
			config = map[string]any{}
		}
		if *model == "" {
			delete(config, "model")
		} else {
			config["model"] = *model
		}
		raw, err := json.Marshal(config)
		if err != nil {
			return store.AgentSession{}, err
		}
		row.AgentConfig = raw
	}
	previousSandboxID := row.SandboxID
	f.recordTurn(id, row.Turns+1, prompt, delivery)
	turn := f.turns[id][row.Turns+1]
	turn.StartedBy = startedBy
	f.turns[id][row.Turns+1] = turn
	f.setTurnOutput(id, row.Turns+1, output)
	f.setTurnSkills(id, row.Turns+1, skills)
	row.Turns++
	row.SandboxID, row.Phase, row.Status = "", phase, status
	row.FailureReason, row.FailureReasonCode = "", ""
	if secretNames != nil {
		row.SecretNames = slices.Clone(secretNames)
	}
	f.rows[id] = row
	if phase == PhaseRedispatching {
		f.addDispatch(row)
		key := dispatchKey(row.ID, row.Turns)
		d := f.dispatches[key]
		d.intent.PreviousSandboxID = previousSandboxID
		f.dispatches[key] = d
	}
	return row, nil
}
func (f *fakeStore) GetAgentSession(_ context.Context, id string) (store.AgentSession, error) {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	f.getCalls++
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	return row, nil
}
func (f *fakeStore) ListAgentSessions(_ context.Context, workspace string, q store.AgentSessionListQuery) ([]store.AgentSession, error) {
	out := []store.AgentSession{}
	for _, row := range f.rows {
		if row.WorkspaceID != workspace {
			continue
		}
		switch q.Archived {
		case store.ArchivedOnly:
			if row.ArchivedAt == nil {
				continue
			}
		case store.ArchivedInclude:
		default:
			if row.ArchivedAt != nil {
				continue
			}
		}
		if len(q.Phases) > 0 && !slices.Contains(q.Phases, row.Phase) {
			continue
		}
		if q.Repo != "" && row.Repo != q.Repo {
			continue
		}
		if q.Tag != "" && !slices.Contains(row.Tags, q.Tag) {
			continue
		}
		if len(q.CreatedBy) > 0 && !slices.Contains(q.CreatedBy, row.CreatedBy) {
			continue
		}
		out = append(out, row)
	}
	if q.Limit > 0 && len(out) > q.Limit {
		out = out[:q.Limit]
	}
	return out, nil
}

func (f *fakeStore) SetAgentSessionArchived(_ context.Context, id string, archived bool) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	if archived {
		if row.ArchivedAt == nil {
			at := f.now
			row.ArchivedAt = &at
		}
	} else {
		row.ArchivedAt = nil
	}
	f.rows[id] = row
	return row, nil
}
func (f *fakeStore) ReplaceAgentSessionTags(_ context.Context, id string, tags []string) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	if row.ArchivedAt == nil {
		row.Tags = slices.Clone(tags)
		f.rows[id] = row
	}
	return row, nil
}
func (f *fakeStore) SetAgentSessionGitHubCLI(_ context.Context, id string, binding *bool) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	if row.ArchivedAt == nil {
		var config map[string]any
		if len(row.AgentConfig) > 0 {
			if err := json.Unmarshal(row.AgentConfig, &config); err != nil {
				return store.AgentSession{}, err
			}
		}
		if config == nil {
			config = map[string]any{}
		}
		if binding == nil {
			delete(config, "githubCli")
		} else {
			config["githubCli"] = *binding
		}
		raw, err := json.Marshal(config)
		if err != nil {
			return store.AgentSession{}, err
		}
		row.AgentConfig = raw
		f.rows[id] = row
	}
	return row, nil
}
func (f *fakeStore) SetAgentSessionLifecycle(_ context.Context, id, sandboxID, phase, status string, canceled bool) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	if sandboxID != "" {
		row.SandboxID = sandboxID
	}
	row.Phase, row.Status = phase, status
	row.UpdatedAt = row.UpdatedAt.Add(time.Second)
	if canceled && row.CanceledAt == nil {
		at := row.UpdatedAt
		row.CanceledAt = &at
	}
	f.rows[id] = row
	return row, nil
}

// The editor start's writes (ADR054 D8), with the PG store's guards.
func (f *fakeStore) editorWrite(id string, guard func(store.AgentSession) bool, write func(*store.AgentSession)) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok || !guard(row) {
		return store.AgentSession{}, store.ErrNotFound
	}
	write(&row)
	row.UpdatedAt = row.UpdatedAt.Add(time.Second)
	f.rows[id] = row
	return row, nil
}
func (f *fakeStore) BeginAgentSessionEditorStart(_ context.Context, id, closing, openedBy string) (store.AgentSession, error) {
	return f.editorWrite(id, func(r store.AgentSession) bool {
		return (r.Phase == PhaseCompleted || r.Phase == PhaseFailed) && r.SandboxID == closing && r.ArchivedAt == nil
	}, func(r *store.AgentSession) {
		r.Phase, r.Status, r.SandboxID, r.EditorSandboxID = PhaseResuming, "resuming", "", closing
		r.EditorOpenedBy = openedBy
		r.EditorStarts++
	})
}
func (f *fakeStore) BindAgentSessionEditorSandbox(_ context.Context, id string, start int, sandboxID string) (store.AgentSession, error) {
	return f.editorWrite(id, func(r store.AgentSession) bool {
		return r.Phase == PhaseResuming && r.EditorStarts == start && r.SandboxID == "" && r.ArchivedAt == nil
	}, func(r *store.AgentSession) { r.SandboxID, r.EditorSandboxID = sandboxID, sandboxID })
}
func (f *fakeStore) SettleAgentSessionEditorStart(_ context.Context, id string, start int) (store.AgentSession, error) {
	return f.editorWrite(id, func(r store.AgentSession) bool { return r.Phase == PhaseResuming && r.EditorStarts == start }, func(r *store.AgentSession) {
		r.Phase = PhaseCompleted
		if r.FailureReason != "" {
			r.Phase = PhaseFailed
		}
		r.Status = r.Phase
		if r.SandboxID == "" {
			r.SandboxID = r.EditorSandboxID
		}
	})
}
func (f *fakeStore) KeepAgentSessionSandboxForEditor(_ context.Context, id, sandboxID, openedBy string) (store.AgentSession, error) {
	return f.editorWrite(id, func(r store.AgentSession) bool {
		return r.SandboxID == sandboxID && sandboxID != "" && (r.Phase == PhaseCompleted || r.Phase == PhaseFailed) && r.ArchivedAt == nil
	}, func(r *store.AgentSession) { r.EditorSandboxID, r.EditorOpenedBy = r.SandboxID, openedBy })
}
func (f *fakeStore) SetAgentSessionCanceled(_ context.Context, id string) (store.AgentSession, store.TerminalTurnFact, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.TerminalTurnFact{}, store.ErrNotFound
	}
	if row.Phase == PhaseCanceled {
		return store.AgentSession{}, store.TerminalTurnFact{}, store.ErrNotFound
	}
	row.Phase, row.Status = PhaseCanceled, "canceled"
	row.UpdatedAt = row.UpdatedAt.Add(time.Second)
	at := row.UpdatedAt
	if row.CanceledAt == nil {
		row.CanceledAt = &at
	}
	f.rows[id] = row
	fact := store.TerminalTurnFact{Turn: row.Turns, AcceptedAt: row.CreatedAt, TerminalAt: row.UpdatedAt}
	if turns := f.turns[id]; turns != nil {
		if turn, ok := turns[row.Turns]; ok {
			fact.AcceptedAt = turn.CreatedAt
			fact.StartedAt = turn.StartedAt
			if turn.CompletedAt == nil {
				turn.CompletedAt = &at
				turns[row.Turns] = turn
			} else {
				fact.TerminalAt = *turn.CompletedAt
			}
		}
	}
	return row, fact, nil
}
func (f *fakeStore) ListAgentSessionsByPhases(_ context.Context, phases []string) ([]store.AgentSession, error) {
	want := map[string]bool{}
	for _, p := range phases {
		want[p] = true
	}
	out := []store.AgentSession{}
	for _, row := range f.rows {
		if want[row.Phase] {
			out = append(out, row)
		}
	}
	return out, nil
}
func (f *fakeStore) SetAgentSessionAppliedSecrets(_ context.Context, id string, applied []store.AppliedSecret) error {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	row, ok := f.rows[id]
	if !ok {
		return store.ErrNotFound
	}
	row.AppliedSecrets = applied
	f.rows[id] = row
	return nil
}

// startTurn stamps a turn's start, as binding its dispatch does.
func (f *fakeStore) startTurn(id string, turn int) {
	row, at := f.turns[id][turn], time.Now()
	row.StartedAt = &at
	f.turns[id][turn] = row
}

func (f *fakeStore) RecordAgentSessionDispatch(_ context.Context, id, sandboxID, phase, status, deliveryMode string, turn int) (store.AgentSession, error) {
	row, ok := f.rows[id]
	if !ok {
		return store.AgentSession{}, store.ErrNotFound
	}
	// Mirror the store's CAS guard: a session a concurrent Cancel already took
	// terminal matches no row, so a racing background dispatch tears its sandbox
	// back down instead of resurrecting the session (w2/m64).
	if row.Turns != turn || (row.Phase != PhaseCreating && row.Phase != PhaseRedispatching) {
		return store.AgentSession{}, store.ErrNotFound
	}
	intent, ok := f.dispatches[dispatchKey(id, turn)]
	if !ok || intent.abandoned {
		return store.AgentSession{}, store.ErrNotFound
	}
	if intent.intent.PreviousSandboxID != "" {
		intent.abandoned = true
		intent.next = f.now
		f.dispatches[dispatchKey(id, turn)] = intent
	} else {
		delete(f.dispatches, dispatchKey(id, turn))
	}
	if sandboxID != "" {
		row.SandboxID = sandboxID
	}
	row.Phase, row.Status, row.DeliveryMode = phase, status, deliveryMode
	row.FailureReason, row.FailureReasonCode, row.FailureCause = "", "", ""
	row.SandboxWaitSince = nil
	row.UpdatedAt = row.UpdatedAt.Add(time.Second)
	f.rows[id] = row
	if turns := f.turns[id]; turns != nil {
		if trow, ok := turns[turn]; ok && trow.StartedAt == nil {
			at := row.UpdatedAt
			trow.StartedAt = &at
			turns[turn] = trow
		}
	}
	return row, nil
}
func (f *fakeStore) EndMemberAgentTurns(context.Context, string, []string, store.AgentSessionFailure) ([]store.EndedAgentTurn, error) {
	return nil, nil
}
func (f *fakeStore) EndMemberAgentEditors(context.Context, string, []string) ([]string, error) {
	return nil, nil
}
func (f *fakeStore) FinalizeAgentSession(_ context.Context, id string, turn int, phase, headSHA, deliveryNote, failureReason string) (store.AgentSession, store.TerminalTurnFact, error) {
	row, ok := f.rows[id]
	if !ok || row.Turns != turn {
		return store.AgentSession{}, store.TerminalTurnFact{}, store.ErrNotFound
	}
	switch row.Phase {
	case PhaseCreating, PhaseRunning, PhaseRedispatching:
	default:
		return store.AgentSession{}, store.TerminalTurnFact{}, store.ErrNotFound
	}
	row.Phase, row.Status, row.FailureReason, row.FailureReasonCode = phase, phase, failureReason, ""
	if headSHA != "" {
		row.HeadSHA = headSHA
	}
	row.DeliveryNote = deliveryNote
	row.UpdatedAt = row.UpdatedAt.Add(time.Second)
	f.rows[id] = row
	fact := store.TerminalTurnFact{Turn: row.Turns, AcceptedAt: row.CreatedAt, TerminalAt: row.UpdatedAt}
	if turns := f.turns[id]; turns != nil {
		if turn, ok := turns[row.Turns]; ok {
			fact.AcceptedAt = turn.CreatedAt
			fact.StartedAt = turn.StartedAt
			at := row.UpdatedAt
			if turn.CompletedAt == nil {
				turn.CompletedAt = &at
				turns[row.Turns] = turn
			}
			fact.TerminalAt = *turn.CompletedAt
		}
	}
	return row, fact, nil
}
func (f *fakeStore) DeleteAgentSession(_ context.Context, id string) error {
	delete(f.rows, id)
	return nil
}

type fakeFGA struct {
	members map[string]string // subject -> workspace
	parents map[string]string // session id -> workspace
	fail    bool
}

type checkerFunc func(context.Context, string, string, string) (bool, error)

func (f checkerFunc) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	return f(ctx, subject, relation, object)
}

func (f *fakeFGA) Check(_ context.Context, subject, relation, object string) (bool, error) {
	if f.fail {
		return false, errors.New("fga unavailable")
	}
	subject = strings.TrimPrefix(subject, "user:")
	workspace := ""
	switch {
	case strings.HasPrefix(object, "workspace:"):
		workspace = strings.TrimPrefix(object, "workspace:")
	case strings.HasPrefix(object, "agent_session:"):
		workspace = f.parents[strings.TrimPrefix(object, "agent_session:")]
	}
	// Model a developer: holds both can_operate (resume/steer/read) and can_create
	// (session creation, codex #1). Cross-workspace denial still rides the member
	// match below, not the relation, so isolation tests are unaffected.
	granted := relation == core.RelCanOperate || relation == core.RelCanCreate
	return granted && workspace != "" && f.members[subject] == workspace, nil
}
func (f *fakeFGA) GrantAgentSessionWorkspace(_ context.Context, sessionID, workspaceID string) error {
	if f.fail {
		return errors.New("fga write unavailable")
	}
	f.parents[sessionID] = workspaceID
	return nil
}

type resolver struct{ members map[string]string }

func (r resolver) Tenant(_ context.Context, id core.Identity) (string, bool) {
	ws := r.members[id.Subject]
	return ws, ws != ""
}
func (r resolver) IsMember(_ context.Context, id core.Identity, workspace string) (bool, error) {
	return r.members[id.Subject] == workspace, nil
}

type fakeLifecycle struct {
	created, entered, canceled int
	modelEndpoint, modelAPIKey string
	egressAllowlist            []string
	fullInternet               bool
	repository, branch         string
	template                   string // the last create's agent template
	driverEnv                  map[string]string
	image                      sandbox.AgentImage
	sandboxSeq                 int
	status                     string
	statusErr                  error
	statusReadBudget           time.Duration // time left on the last status read's context
	transcriptLog              string
	transcriptErr              error
	readTranscript             int
	readTranscriptBeforeCancel bool
	// Injected background-provisioning failures (w2/m64). createErr aborts the
	// sandbox create (nothing is counted).
	createErr, cancelErr error
	// imageCreateErr fails only a create that boots from an image (a
	// retained disk or a build), and onCreate runs at the start of every
	// create, before it answers (ADR047 D12 tests).
	imageCreateErr error
	onCreate       func(sandbox.AgentSessionSandbox)
	// createQueue answers the next creates in order, before createErr: a
	// nil entry creates, an error fails that create (a full pool's also
	// calls the spec's PoolFull, as the pod read does). cleanups counts
	// CleanupAgentDispatches calls (ADR047 § w10/m497).
	createQueue    []error
	createAttempts int
	cleanups       int
	inventory      func(context.Context) (sandbox.InventoryCounts, error)
	cleanupErr     error
	// ended are the sandboxes that no longer run: the ones a cancel ended, and
	// the ones a test takes down. upErr fails the read of whether one runs.
	ended map[string]bool
	upErr error
	// interrupts records InterruptSessionTurn calls (session, sandbox, turn).
	interrupts   []string
	interruptErr error
	// agentTemplates, when set, replaces production's two agent templates.
	agentTemplates []sandbox.AgentTemplate
}

func (f *fakeLifecycle) InterruptSessionTurn(_ context.Context, _, sessionID, sandboxID string, turn int) error {
	f.interrupts = append(f.interrupts, fmt.Sprintf("%s/%s/%d", sessionID, sandboxID, turn))
	return f.interruptErr
}

func (f *fakeLifecycle) CreateAgentSessionSandbox(_ context.Context, spec sandbox.AgentSessionSandbox) (sandbox.Sandbox, error) {
	f.createAttempts++
	if f.onCreate != nil {
		f.onCreate(spec)
	}
	if len(f.createQueue) > 0 {
		next := f.createQueue[0]
		f.createQueue = f.createQueue[1:]
		if next != nil {
			if sandbox.IsPoolFull(next) && spec.PoolFull != nil {
				spec.PoolFull()
			}
			return sandbox.Sandbox{}, next
		}
	} else if f.createErr != nil {
		return sandbox.Sandbox{}, f.createErr
	}
	if f.imageCreateErr != nil && spec.Image.ID != "" {
		return sandbox.Sandbox{}, f.imageCreateErr
	}
	f.created++
	f.image = spec.Image
	f.sandboxSeq++
	f.repository, f.branch = spec.Repository, spec.Branch
	f.template = spec.Template
	f.modelEndpoint = spec.ModelEndpoint
	f.modelAPIKey = spec.ModelAPIKey
	f.egressAllowlist = append([]string(nil), spec.Egress.Hosts...)
	f.fullInternet = spec.Egress.FullInternet
	f.driverEnv = spec.DriverEnv
	return sandbox.Sandbox{ID: fmt.Sprintf("sandbox-%d", f.sandboxSeq), Status: sandbox.StatusRunning}, nil
}
func (f *fakeLifecycle) EnterAgentSessionPhase(_ context.Context, _, _, _, _ string, _ sessionegress.Egress) error {
	f.entered++
	return nil
}
func (f *fakeLifecycle) CancelAgentSessionSandbox(_ context.Context, _, _, sandboxID string) error {
	if f.cancelErr != nil {
		return f.cancelErr
	}
	f.canceled++
	f.end(sandboxID)
	return nil
}

// end takes a sandbox down.
func (f *fakeLifecycle) end(sandboxID string) {
	if f.ended == nil {
		f.ended = map[string]bool{}
	}
	f.ended[sandboxID] = true
}

func (f *fakeLifecycle) AgentSessionSandboxUp(_ context.Context, _, _, sandboxID string) (bool, error) {
	return !f.ended[sandboxID], f.upErr
}
func (f *fakeLifecycle) ReconcileWorkspaceInventory(context.Context, string, string, time.Time, sandbox.SessionClaimLookup) (sandbox.InventoryCounts, error) {
	if f.inventory != nil {
		return f.inventory(context.Background())
	}
	return sandbox.InventoryCounts{OldestAge: map[string]float64{}}, nil
}
func (f *fakeLifecycle) ReadSessionStatus(ctx context.Context, _, _, _ string) (string, error) {
	if deadline, ok := ctx.Deadline(); ok {
		f.statusReadBudget = time.Until(deadline)
	}
	return f.status, f.statusErr
}
func (f *fakeLifecycle) ReadSessionTranscript(_ context.Context, _, _, _ string, line func([]byte)) (int64, error) {
	f.readTranscript++
	f.readTranscriptBeforeCancel = f.canceled == 0
	if f.transcriptErr != nil {
		return 0, f.transcriptErr
	}
	for l := range strings.SplitSeq(f.transcriptLog, "\n") {
		line([]byte(l))
	}
	return int64(len(f.transcriptLog)), nil
}

// AgentTemplates answers production's two agent templates
// (sandboxTemplateRegistry, cmd/api).
func (f *fakeLifecycle) AgentTemplates() []sandbox.AgentTemplate {
	if f.agentTemplates != nil {
		return f.agentTemplates
	}
	return []sandbox.AgentTemplate{{Name: "agent", CPU: "2", Memory: "4Gi"}, {Name: "agent-4c-8g", CPU: "4", Memory: "8Gi"}}
}

func fixture() (*Service, *fakeStore, *fakeFGA, *fakeLifecycle) {
	st, fga, lifecycle := newFakeStore(), &fakeFGA{members: map[string]string{"alice": "tea-a", "bob": "tea-b"}, parents: map[string]string{}}, &fakeLifecycle{}
	svc := &Service{
		Base:  &core.Base{Authz: fga, Workspace: resolver{fga.members}, Clock: func() time.Time { return st.now }},
		Store: st, Tuples: fga, Sandbox: lifecycle, TicketSecret: []byte("session-secret"), GatewayURL: "wss://ssh.bex.co/agent-sessions",
		ModelProxyURL: "http://bex-ssh-gateway.bex-system.svc.cluster.local:8084",
		// Run the background provisioning half synchronously so create/steer/resume
		// side effects (sandbox lifecycle, final phase) are settled by the time the
		// verb returns — deterministic asserts without sleeps (w2/m64).
		dispatchRunner: func(fn func()) { fn() },
		// Both workspaces hold their own model key, so every agent profile can
		// start (requireModelCredential); tests of a keyless workspace swap
		// ModelKeys.
		ModelKeys: fixtureModelKeys("tea-a", "tea-b"),
	}
	return svc, st, fga, lifecycle
}

// fixtureModelKeys is a model-key store holding a BYO key for each workspace.
func fixtureModelKeys(workspaces ...string) *fakeModelKeys {
	keys := &fakeModelKeys{data: map[string]map[string]string{}}
	for _, ws := range workspaces {
		keys.data[modelKeySecretPath(ws)] = map[string]string{sandbox.ModelAPIKeyEnvVar: "sk-fixture-" + ws}
	}
	return keys
}

// spawnUnder starts a child as the agent of the parent's current turn does,
// past the check of its sandbox (SpawnSession).
func spawnUnder(ctx context.Context, svc *Service, parentID string, req SpawnRequest) (View, error) {
	parent, err := svc.Store.GetAgentSession(ctx, parentID)
	if err != nil {
		return View{}, err
	}
	return svc.spawnChild(ctx, parent, req)
}

func caller(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

// w9/125: a bex API key's attach ticket names the action every attach-ticket
// mint needs, so the gateway holds the attach to the key's grant; a person's
// names none.
func TestAttachTicketMarksOnlyAnAPIKeysTicket(t *testing.T) {
	svc, st, fga, _ := fixture()
	fga.members["key-1"] = "tea-a"
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		ctx      context.Context
		subject  string
		wantMark string
	}{
		"api key": {core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2}), "key-1", string(AttachKeyAction)},
		"person":  {caller("alice"), "alice", ""},
	} {
		t.Run(name, func(t *testing.T) {
			view, err := svc.AttachTicket(tc.ctx, created.ID, agentsessionticket.ActionRead)
			if err != nil {
				t.Fatal(err)
			}
			claims, err := agentsessionticket.Verify(svc.TicketSecret, view.Ticket, st.now)
			if err != nil || claims.Subject != tc.subject || claims.KeyAction != tc.wantMark {
				t.Fatalf("claims = %+v, %v; want KeyAction %q for %s", claims, err, tc.wantMark, tc.subject)
			}
		})
	}
}

// seedLiveSession injects a workspace session already in a live phase holding a
// sandbox id — the state the ADR059 D6 per-workspace cap counts. Used to bring a
// workspace to its cap without driving full dispatch.
func seedLiveSession(st *fakeStore, ws string) string {
	id := ids.New(ids.AgentSession)
	st.rows[id] = store.AgentSession{ID: id, WorkspaceID: ws, Phase: PhaseRunning, SandboxID: "sb-" + id, UpdatedAt: st.now}
	return id
}

// --- ADR059 D6: per-workspace live-sandbox cap ------------------------------

func TestCreateRefusedAtLiveSandboxCap(t *testing.T) {
	svc, st, _, lc := fixture()
	svc.MaxLiveSandboxes = 2
	seedLiveSession(st, "tea-a")
	seedLiveSession(st, "tea-a") // tea-a now at cap

	_, err := svc.Create(caller("alice"), createInput())
	if !isCode(err, "AGENT_SESSION_LIVE_LIMIT") {
		t.Fatalf("create at cap = %v, want AGENT_SESSION_LIVE_LIMIT", err)
	}
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("cap refusal should wrap ErrConflict for a 409, got %v", err)
	}
	if lc.created != 0 {
		t.Fatalf("sandbox provisioned despite cap refusal (created=%d)", lc.created)
	}
	if len(st.rows) != 2 {
		t.Fatalf("a session row was minted despite the pre-provision cap refusal: rows=%d", len(st.rows))
	}
}

// A session names its sandbox's size with agentConfig.template (w10/017): a
// registered agent template reaches the sandbox create, and any other name is
// refused at create, before a row or a sandbox exists, with the templates
// there are.
func TestCreateTakesARegisteredAgentTemplateAndRefusesAnyOther(t *testing.T) {
	svc, st, _, lc := fixture()
	in := createInput()
	in.AgentConfig.Template = " agent-4c-8g "
	view, err := svc.Create(caller("alice"), in)
	if err != nil {
		t.Fatal(err)
	}
	if lc.created != 1 || lc.template != "agent-4c-8g" || view.AgentConfig.Template != "agent-4c-8g" {
		t.Fatalf("sandbox template = %q (created %d), view %q; want agent-4c-8g", lc.template, lc.created, view.AgentConfig.Template)
	}
	for _, name := range []string{"agent-8c-16g", "base"} {
		in.AgentConfig.Template = name
		_, err = svc.Create(caller("alice"), in)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != "AGENT_SESSION_INPUT_INVALID" ||
			coded.Params["field"] != "agentConfig.template" || !reflect.DeepEqual(coded.Params["templates"], []string{"agent", "agent-4c-8g"}) {
			t.Fatalf("create on %q = %#v, want AGENT_SESSION_INPUT_INVALID on agentConfig.template", name, err)
		}
		// The template sent is not repeated (w22/m1214).
		if _, ok := coded.Params["template"]; ok {
			t.Fatalf("refusal params = %v, want no template", coded.Params)
		}
		if want := "agentConfig.template is not an agent template; use one of agent (2 CPU, 4 GB), agent-4c-8g (4 CPU, 8 GB)"; coded.Error() != want {
			t.Fatalf("refusal = %q, want %q", coded.Error(), want)
		}
	}
	if len(st.rows) != 1 || lc.created != 1 {
		t.Fatalf("a refused template still created a session (rows=%d sandboxes=%d)", len(st.rows), lc.created)
	}
}

func TestCreateUnderLiveSandboxCapAllowed(t *testing.T) {
	svc, st, _, _ := fixture()
	svc.MaxLiveSandboxes = 3
	seedLiveSession(st, "tea-a")
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatalf("create under cap = %v, want success", err)
	}
}

func TestLiveSandboxCapZeroDisabled(t *testing.T) {
	svc, st, _, _ := fixture()
	svc.MaxLiveSandboxes = 0
	for i := 0; i < 5; i++ {
		seedLiveSession(st, "tea-a")
	}
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatalf("create with cap disabled (0) = %v, want success", err)
	}
}

func TestLiveSandboxCapIsPerWorkspace(t *testing.T) {
	svc, st, _, _ := fixture()
	svc.MaxLiveSandboxes = 2
	seedLiveSession(st, "tea-a")
	seedLiveSession(st, "tea-a") // tea-a at cap, tea-b empty

	req := createInput()
	req.OwnerID = "tea-b"
	if _, err := svc.Create(caller("bob"), req); err != nil {
		t.Fatalf("create in an under-cap peer workspace = %v, want success (cap must not leak across workspaces)", err)
	}
}

// A terminal session in its idle grace holds a sandbox_id but is NOT in a live
// phase, so it does not count toward the cap — only actively live turns do.
func TestLiveSandboxCapIgnoresIdleGraceSandboxes(t *testing.T) {
	svc, st, _, _ := fixture()
	svc.MaxLiveSandboxes = 1
	// A completed session still holding its sandbox during the idle grace.
	id := seedLiveSession(st, "tea-a")
	row := st.rows[id]
	row.Phase = PhaseCompleted
	st.rows[id] = row

	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatalf("create with only an idle-grace (terminal) sandbox present = %v, want success", err)
	}
}

func TestSteerRefusedAtLiveSandboxCap(t *testing.T) {
	svc, st, _, id := steerableFixture(t)
	svc.MaxLiveSandboxes = 1
	seedLiveSession(st, "tea-a") // tea-a at cap; the steerable session itself is terminal
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: id, Prompt: "go"}); !isCode(err, "AGENT_SESSION_LIVE_LIMIT") {
		t.Fatalf("steer at cap = %v, want AGENT_SESSION_LIVE_LIMIT", err)
	}
}

func TestResumeRefusedAtLiveSandboxCap(t *testing.T) {
	svc, st, _, id := steerableFixture(t)
	svc.MaxLiveSandboxes = 1
	row := st.rows[id]
	row.SandboxID = "" // closed: resume would start one
	st.rows[id] = row
	seedLiveSession(st, "tea-a")
	if _, err := svc.Resume(caller("alice"), id); !isCode(err, "AGENT_SESSION_LIVE_LIMIT") {
		t.Fatalf("resume at cap = %v, want AGENT_SESSION_LIVE_LIMIT", err)
	}
}

// fakeModelKeys is a minimal core.SecretKV for pinning the BYO model-key fetch
// (ADR047 D7): Get on a workspace with no stored key returns an empty map (the
// interface's documented not-found contract), never an error.
type fakeModelKeys struct {
	data map[string]map[string]string // path -> KV
	err  error
}

func (f *fakeModelKeys) Get(_ context.Context, path string) (map[string]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.data[path], nil
}
func (f *fakeModelKeys) Put(_ context.Context, path string, data map[string]string) error {
	if f.err != nil {
		return f.err
	}
	if f.data == nil {
		f.data = map[string]map[string]string{}
	}
	f.data[path] = maps.Clone(data)
	return nil
}

func (f *fakeModelKeys) Delete(_ context.Context, path string) error {
	if f.err != nil {
		return f.err
	}
	delete(f.data, path)
	return nil
}

// List returns the immediate child names under path, like OpenBao's.
func (f *fakeModelKeys) List(_ context.Context, path string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	var out []string
	for key := range f.data {
		if rest, ok := strings.CutPrefix(key, path+"/"); ok {
			child, _, _ := strings.Cut(rest, "/")
			if !slices.Contains(out, child) {
				out = append(out, child)
			}
		}
	}
	slices.Sort(out)
	return out, nil
}

func createInput() CreateRequest {
	return CreateRequest{OwnerID: "tea-a", Repo: str("bex-co/example"), Branch: "bex-agent/session-test", AgentConfig: AgentConfig{Agent: "codex", Model: "gpt-5", ModelEndpoint: "https://api.openai.com/v1", Task: "fix the tests"}, EgressAllowlist: []string{"docs.example.com"}}
}

func TestLifecycleTicketClaimsAndFirstClassAuthorization(t *testing.T) {
	svc, st, fga, lifecycle := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	// Create returns FAST (w2/m64): the session is accepted in its creating phase
	// with no sandbox and no ticket yet. The parent tuple, however, must already
	// exist — the row is not a reachable resource without it.
	if created.Phase != PhaseCreating || created.SandboxID != "" || created.Ticket != "" || created.URL != "" {
		t.Fatalf("create should return a fast, ticketless creating view: %+v", created)
	}
	if fga.parents[created.ID] != "tea-a" {
		t.Fatalf("session parent tuple not established: parents=%v", fga.parents)
	}
	// The synchronous test runner has run the background provisioning by now: the
	// sandbox exists, its binding is recorded, and the phase converged.
	if lifecycle.created != 1 || lifecycle.entered != 1 || lifecycle.modelEndpoint != "https://api.openai.com/v1" || !reflect.DeepEqual(lifecycle.egressAllowlist, []string{"docs.example.com"}) {
		t.Fatalf("background dispatch = lifecycle=%+v", lifecycle)
	}
	if lifecycle.repository != "bex-co/example" || lifecycle.branch != "bex-agent/session-test" {
		t.Fatalf("sandbox binding = %q %q", lifecycle.repository, lifecycle.branch)
	}
	provisioned, err := svc.Get(caller("alice"), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if provisioned.SandboxID != "sandbox-1" || provisioned.Phase != PhaseRunning {
		t.Fatalf("provisioned session = %+v", provisioned)
	}
	turns, _ := st.AgentSessionTurns(context.Background(), created.ID)
	if len(turns) != 1 || turns[0].Prompt != "fix the tests" || turns[0].Turn != 1 {
		t.Fatalf("create did not atomically preserve initial prompt: %+v", turns)
	}

	// The ticket is minted lazily via AttachTicket once a sandbox exists.
	attached, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := agentsessionticket.Verify(svc.TicketSecret, attached.Ticket, st.now)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "alice" || claims.SessionID != created.ID || claims.SandboxID != "sandbox-1" || claims.Pod != "sandbox-1-0" || claims.Workspace != "tea-a" || claims.Namespace != "tea-a-sandbox" || claims.Nonce == "" {
		t.Fatalf("claims = %+v", claims)
	}

	// The DB row alone is deliberately insufficient: removing the first-class
	// parent tuple denies before the store is consulted.
	delete(fga.parents, created.ID)
	before := st.getCalls
	if _, err := svc.Get(caller("alice"), created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("tuple-less row = %v, want forbidden", err)
	}
	if st.getCalls != before {
		t.Fatal("tuple denial consulted the store and became an existence oracle")
	}
	fga.parents[created.ID] = "tea-a"

	// Resume of a session whose turn runs has nothing to start (ADR054 D8):
	// it returns the session as it is, with no ticket and no second sandbox.
	createdSandboxes := lifecycle.created
	resumed, err := svc.Resume(caller("alice"), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if resumed.Phase != PhaseRunning || resumed.SandboxID != "sandbox-1" || resumed.Ticket != "" || lifecycle.created != createdSandboxes {
		t.Fatalf("resume of a running session = %+v (sandboxes created %d, was %d), want it unchanged", resumed, lifecycle.created, createdSandboxes)
	}
	// A fresh attach ticket after resume differs from the earlier one (fresh nonce).
	reattached, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead)
	if err != nil {
		t.Fatal(err)
	}
	if reattached.Ticket == "" || reattached.Ticket == attached.Ticket {
		t.Fatalf("attach after resume did not mint a fresh ticket: %+v", reattached)
	}

	canceled, err := svc.Cancel(caller("alice"), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Phase != PhaseCanceled || canceled.CanceledAt == nil || lifecycle.canceled != 1 {
		t.Fatalf("cancel = %+v lifecycle=%+v", canceled, lifecycle)
	}
	again, err := svc.Cancel(caller("alice"), created.ID)
	if err != nil || again.Phase != PhaseCanceled || lifecycle.canceled != 1 {
		t.Fatalf("idempotent cancel = %+v err=%v lifecycle=%+v", again, err, lifecycle)
	}
}

// TestCreateInjectsGitProxyAndTurnGrantConfig pins both sandbox trust
// boundaries: Git uses a Pod-bound proxy (never a raw token helper), and the
// driver gets only the public half of the gateway's turn-grant key.
func TestCreateInjectsGitProxyAndTurnGrantConfig(t *testing.T) {
	svc, _, _, lifecycle := fixture()
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatal(err)
	}
	env := lifecycle.driverEnv
	if env["BEX_AGENT_SESSION_ID"] == "" || env["BEX_AGENT_SESSION_ID"][:4] != "ags-" {
		t.Fatalf("BEX_AGENT_SESSION_ID = %q, want the session id", env["BEX_AGENT_SESSION_ID"])
	}
	if env["BEX_SANDBOX_NAMESPACE"] != "tea-a-sandbox" {
		t.Fatalf("BEX_SANDBOX_NAMESPACE = %q, want tea-a-sandbox", env["BEX_SANDBOX_NAMESPACE"])
	}
	wantRepoURL, err := agentsession.ProxyRepositoryURL(defaultCredentialURL, env["BEX_SANDBOX_NAMESPACE"], env["BEX_AGENT_SESSION_ID"], env["BEX_AGENT_REPOSITORY"], env["BEX_AGENT_BRANCH"])
	if err != nil {
		t.Fatal(err)
	}
	if env["BEX_AGENT_REPO_URL"] != wantRepoURL {
		t.Fatalf("BEX_AGENT_REPO_URL = %q, want Pod-bound proxy %q", env["BEX_AGENT_REPO_URL"], wantRepoURL)
	}
	if strings.Contains(env["BEX_AGENT_REPO_URL"], "github.com") || env["BEX_AGENT_GRANT_PUBLIC_KEY"] == "" {
		t.Fatalf("driver trust config = %#v", env)
	}
	// The clone origin MUST be the fully-qualified gateway name: the sandbox's
	// phase-split egress (ADR047 D5) only allows resolving the `.svc.cluster.local`
	// FQDN, so a short `.svc` host fails DNS (EAI_AGAIN) and the clone never starts.
	if !strings.HasPrefix(env["BEX_AGENT_REPO_URL"], "http://bex-ssh-gateway.bex-system.svc.cluster.local:8082/") {
		t.Fatalf("BEX_AGENT_REPO_URL = %q, want the FQDN gateway origin (short .svc is DNS-blocked in-sandbox)", env["BEX_AGENT_REPO_URL"])
	}
	if env["BEX_AGENT_REPOSITORY"] != "bex-co/example" || env["BEX_AGENT_BRANCH"] != "bex-agent/session-test" {
		t.Fatalf("repo/branch env = %q/%q", env["BEX_AGENT_REPOSITORY"], env["BEX_AGENT_BRANCH"])
	}
	// The driver takes the adapter's arguments and environment from its own
	// image. An image from before w3-routine/291 refuses the session when these
	// differ from its release's, and a deploy or a rollback can pair the two.
	for _, name := range []string{"BEX_AGENT_ARGS", "BEX_AGENT_ENV_JSON"} {
		if value, ok := env[name]; ok {
			t.Errorf("%s = %q, want it left to the image", name, value)
		}
	}
}

// codex r7 #3 follow-up — pin AttachTicket's per-action relation split so
// neither branch can silently weaken: reading the transcript is a contributor
// verb (can_operate, the documented ADR054 boundary), while a live prompt
// turn re-drives the agent and stays developer-only (can_create). The
// role-ladder sweep (internal/api) pins only the zero-value read branch.
func TestAttachTicketRelationPerAction(t *testing.T) {
	for action, want := range map[string]string{
		agentsessionticket.ActionRead: core.RelCanOperate,
		"":                            core.RelCanOperate, // unset action defaults to read
		agentsessionticket.ActionTurn: core.RelCanCreate,
	} {
		var asked []string
		svc := &Service{Base: &core.Base{Authz: checkerFunc(func(_ context.Context, _, relation, _ string) (bool, error) {
			asked = append(asked, relation)
			return false, nil // denial keeps the test at the authorization seam
		})}}
		if _, err := svc.AttachTicket(caller("carol"), "ags-x", action); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("action %q err = %v, want ErrForbidden", action, err)
		}
		if len(asked) != 1 || asked[0] != want {
			t.Errorf("action %q asked relations %v, want [%s]", action, asked, want)
		}
	}
}

// TestAttachTicketTurnRequiresLivePhase pins round-5 finding 13: a live-turn
// ticket must be gated on an active phase, not just a retained sandbox. A
// terminal or canceling session keeps its sandbox through the ADR054 editor
// grace window, so a nonempty SandboxID alone would let a developer run
// un-metered, off-lifecycle model turns on a finished session. Read tickets
// (transcript replay) stay available — that is the feature.
func TestAttachTicketTurnRequiresLivePhase(t *testing.T) {
	svc, st, _, _ := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{PhaseCompleted, PhaseFailed, PhaseCanceled, PhaseCanceling} {
		row := st.rows[created.ID]
		row.Phase, row.SandboxID = phase, "sandbox-1"
		st.rows[created.ID] = row

		if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionTurn); !isCode(err, "AGENT_SESSION_NOT_LIVE") {
			t.Errorf("phase %q turn ticket = %v, want AGENT_SESSION_NOT_LIVE", phase, err)
		}
		if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead); err != nil {
			t.Errorf("phase %q read ticket must still succeed, got %v", phase, err)
		}
	}
}

func TestAttachTicketRefusesNonDurableLiveTurn(t *testing.T) {
	svc, st, _, _ := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	row := st.rows[created.ID]
	row.Phase = PhaseRunning
	st.rows[created.ID] = row
	if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionTurn); !isCode(err, "AGENT_SESSION_LIVE_TURN_UNAVAILABLE") {
		t.Fatalf("live turn ticket = %v, want AGENT_SESSION_LIVE_TURN_UNAVAILABLE", err)
	}
}

// TestAttachTicketMintsWithoutChangingLifecycle pins the w3/m43 reconnect verb
// (ADR047 D9 target API shape): AttachTicket re-mints a fresh, distinct ticket
// bound to the same session/sandbox without advancing the phase, fails closed
// before a sandbox exists, denies cross-workspace callers, and 503s when the
// gateway is unconfigured.
func TestAttachTicketMintsWithoutChangingLifecycle(t *testing.T) {
	svc, st, _, lifecycle := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	beforeCreated, beforeEntered := lifecycle.created, lifecycle.entered

	attached, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead)
	if err != nil {
		t.Fatal(err)
	}
	if attached.Phase != PhaseRunning || attached.Ticket == "" || attached.Ticket == created.Ticket {
		t.Fatalf("attach did not mint a fresh ticket without a lifecycle change: %+v", attached)
	}
	if lifecycle.created != beforeCreated || lifecycle.entered != beforeEntered {
		t.Fatalf("attach touched the sandbox lifecycle: %+v", lifecycle)
	}
	claims, err := agentsessionticket.Verify(svc.TicketSecret, attached.Ticket, st.now)
	if err != nil || claims.SessionID != created.ID || claims.SandboxID != "sandbox-1" || claims.Subject != "alice" {
		t.Fatalf("attach ticket claims = %+v err=%v", claims, err)
	}

	// A session with no sandbox yet is not attachable.
	pending, err := st.CreateAgentSession(caller("alice"), store.AgentSession{WorkspaceID: "tea-a", Repo: "bex-co/example", Branch: "bex-agent/x", AgentConfig: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	svc.Tuples.GrantAgentSessionWorkspace(caller("alice"), pending.ID, "tea-a")
	if _, err := svc.AttachTicket(caller("alice"), pending.ID, agentsessionticket.ActionRead); !isCode(err, "AGENT_SESSION_NOT_ATTACHABLE") {
		t.Fatalf("attach to sandbox-less session = %v, want AGENT_SESSION_NOT_ATTACHABLE", err)
	}

	// Cross-workspace caller is denied by the first-class tuple.
	if _, err := svc.AttachTicket(caller("bob"), created.ID, agentsessionticket.ActionRead); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("cross-workspace attach = %v, want forbidden", err)
	}

	// Gateway unconfigured => 503 on the mint verb, like create/resume/steer.
	svc.GatewayURL = ""
	if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead); !errors.Is(err, core.ErrAgentSessionsUnavailable) {
		t.Fatalf("attach with no gateway = %v, want unavailable", err)
	}
}

// w3/013: url is the phase-2 raw-ACP WebSocket gateway origin — not where a
// client GETs the phase-1 SSE conversation stream. StreamURL is that exact
// address, built from APIPublicURL; unset ⇒ omitted (graceful degradation,
// the same shape as the deploy-hook URLs APIPublicURL already drives).
func TestAttachTicketBuildsStreamURLFromAPIPublicURL(t *testing.T) {
	svc, _, _, _ := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}

	// Unset by default in the fixture: no StreamURL, url still populated.
	unconfigured, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead)
	if err != nil {
		t.Fatal(err)
	}
	if unconfigured.StreamURL != "" {
		t.Fatalf("StreamURL = %q, want empty with APIPublicURL unset", unconfigured.StreamURL)
	}
	if unconfigured.URL != svc.GatewayURL {
		t.Fatalf("URL = %q, want the phase-2 gateway origin %q", unconfigured.URL, svc.GatewayURL)
	}

	svc.APIPublicURL = "https://api.bex.co/"
	configured, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://api.bex.co/v1/agent-sessions/" + created.ID + "/stream"
	if configured.StreamURL != want {
		t.Fatalf("StreamURL = %q, want %q", configured.StreamURL, want)
	}
	// url is unaffected — still the phase-2 gateway origin, the two fields are
	// never conflated.
	if configured.URL != svc.GatewayURL {
		t.Fatalf("URL = %q, want the phase-2 gateway origin %q", configured.URL, svc.GatewayURL)
	}
}

func TestCreateKeepsWorkspaceModelKeyBehindProxy(t *testing.T) {
	svc, _, _, lifecycle := fixture()
	svc.ModelKeys = &fakeModelKeys{data: map[string]map[string]string{
		modelKeySecretPath("tea-a"): {sandbox.ModelAPIKeyEnvVar: "sk-tea-a-secret"},
		modelKeySecretPath("tea-b"): {sandbox.ModelAPIKeyEnvVar: "sk-tea-b-secret"},
	}}
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatal(err)
	}
	if lifecycle.modelAPIKey == "sk-tea-a-secret" || lifecycle.modelAPIKey == "sk-tea-b-secret" || !strings.HasPrefix(lifecycle.modelAPIKey, "bex-model-proxy-placeholder-") {
		t.Fatalf("modelAPIKey = %q, want only a session-bound proxy placeholder", lifecycle.modelAPIKey)
	}
}

// An agent the platform route does not serve needs the workspace's own model
// key. Without one, create is refused up front instead of starting a sandbox
// whose first model call fails minutes later on the proxy (076 live run: a
// codex session in a workspace with no OpenAI key). Steer re-checks, since a
// key can be cleared between turns.
func TestCreateRefusesAnAgentWithoutAModelCredential(t *testing.T) {
	svc, st, _, lifecycle := fixture()
	svc.ModelKeys = &fakeModelKeys{data: map[string]map[string]string{}}
	_, err := svc.Create(caller("alice"), createInput())
	var coded *core.CodedError
	if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != ModelKeyRequiredCode || coded.Params["agent"] != createInput().AgentConfig.Agent {
		t.Fatalf("create without a model key = %#v, want %s naming the agent", err, ModelKeyRequiredCode)
	}
	if len(st.rows) != 0 || lifecycle.created != 0 {
		t.Fatalf("a refused create still created a session (rows=%d sandboxes=%d)", len(st.rows), lifecycle.created)
	}

	svc.ModelKeys = fixtureModelKeys("tea-a")
	view, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	row := st.rows[view.ID]
	row.Phase = PhaseCompleted
	st.rows[view.ID] = row
	svc.ModelKeys = &fakeModelKeys{data: map[string]map[string]string{}}
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: view.ID, Prompt: "again"}); !isCode(err, ModelKeyRequiredCode) {
		t.Fatalf("steer after the key was cleared = %v, want %s", err, ModelKeyRequiredCode)
	}
}

func TestCreateDefersModelKeyStoreErrorsToProxy(t *testing.T) {
	svc, _, _, lifecycle := fixture()
	svc.ModelKeys = &fakeModelKeys{err: errors.New("openbao unreachable")}
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatalf("create with a broken model-key store = %v, want deferred lookup", err)
	}
	if lifecycle.created != 1 {
		t.Fatalf("sandbox created = %d, want 1", lifecycle.created)
	}
}

// TestCreateProxyModeKeepsRealKeyOutOfTheSandbox pins ADR062: with the model
// proxy configured, the sandbox pod env receives ONLY a placeholder (never the
// workspace's real BYO key) plus the per-session proxy base URL, so repo/tool
// code inside the sandbox cannot read a reusable credential.
func TestCreateProxyModeKeepsRealKeyOutOfTheSandbox(t *testing.T) {
	svc, _, _, lifecycle := fixture()
	svc.ModelProxyURL = "http://bex-ssh-gateway.bex-system.svc.cluster.local:8084"
	svc.ModelKeys = &fakeModelKeys{data: map[string]map[string]string{
		modelKeySecretPath("tea-a"): {sandbox.ModelAPIKeyEnvVar: "sk-REAL-tea-a"},
	}}
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatal(err)
	}
	if lifecycle.modelAPIKey == "sk-REAL-tea-a" {
		t.Fatal("the real BYO key was injected into the sandbox pod env under proxy mode")
	}
	if !strings.HasPrefix(lifecycle.modelAPIKey, "bex-model-proxy-placeholder-") {
		t.Fatalf("modelAPIKey = %q, want a proxy placeholder", lifecycle.modelAPIKey)
	}
	proxyURL := lifecycle.driverEnv["BEX_AGENT_MODEL_PROXY_URL"]
	if !strings.HasPrefix(proxyURL, "http://bex-ssh-gateway.bex-system.svc.cluster.local:8084/model/") {
		t.Fatalf("driver BEX_AGENT_MODEL_PROXY_URL = %q, want the per-session gateway base URL", proxyURL)
	}
}

func TestCreateWithoutProxyFailsClosed(t *testing.T) {
	svc, _, _, lifecycle := fixture()
	svc.ModelProxyURL = ""
	svc.ModelKeys = &fakeModelKeys{data: map[string]map[string]string{
		modelKeySecretPath("tea-a"): {sandbox.ModelAPIKeyEnvVar: "sk-REAL-tea-a"},
	}}
	if _, err := svc.Create(caller("alice"), createInput()); !errors.Is(err, core.ErrAgentSessionsUnavailable) {
		t.Fatalf("create without model proxy = %v, want unavailable", err)
	}
	if lifecycle.created != 0 {
		t.Fatal("sandbox was created without the credential proxy")
	}
}

func TestReadAvailabilityDoesNotDependOnModelProxy(t *testing.T) {
	svc, _, _, _ := fixture()
	svc.ModelProxyURL = ""
	views, _, err := svc.List(caller("alice"), ListRequest{OwnerID: "tea-a"})
	if err != nil {
		t.Fatalf("list without model proxy = %v, want stored-session reads available", err)
	}
	if len(views) != 0 {
		t.Fatalf("list without model proxy = %+v, want empty fixture", views)
	}
	caps, err := svc.Capabilities(caller("alice"), "tea-a")
	if err != nil {
		t.Fatalf("capabilities without model proxy = %v", err)
	}
	if caps.Enabled {
		t.Fatal("capabilities reported agent-session provisioning enabled without the model proxy")
	}
}

// TestCreateProxyModeDoesNotRequireOpenBao proves the proxy path never reads the
// BYO key at create time, so an OpenBao outage no longer strands a create — the
// gateway fetches the key lazily at request time instead.
func TestCreateProxyModeDoesNotRequireOpenBao(t *testing.T) {
	svc, _, _, lifecycle := fixture()
	svc.ModelProxyURL = "http://gw:8084"
	svc.ModelKeys = &fakeModelKeys{err: errors.New("openbao unreachable")}
	if _, err := svc.Create(caller("alice"), createInput()); err != nil {
		t.Fatalf("create under proxy mode with OpenBao down = %v, want success (key read is deferred to the gateway)", err)
	}
	if lifecycle.created != 1 {
		t.Fatalf("sandbox created = %d, want 1", lifecycle.created)
	}
}

func TestCrossWorkspaceSessionDeniedByTuple(t *testing.T) {
	svc, st, _, lifecycle := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	before := st.getCalls
	if _, err := svc.Get(caller("bob"), created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("foreign get = %v, want forbidden", err)
	}
	if _, err := svc.Cancel(caller("bob"), created.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("foreign cancel = %v, want forbidden", err)
	}
	if st.getCalls != before || lifecycle.canceled != 0 {
		t.Fatalf("foreign call crossed FGA boundary: gets=%d/%d lifecycle=%+v", st.getCalls, before, lifecycle)
	}
}

func TestTupleWriteFailureCompensatesBeforeSandbox(t *testing.T) {
	svc, st, fga, lifecycle := fixture()
	fga.fail = true
	// Let the workspace check succeed, then fail just the tuple write.
	svc.Base.Authz = checkerFunc(func(context.Context, string, string, string) (bool, error) { return true, nil })
	if _, err := svc.Create(caller("alice"), createInput()); !isCode(err, core.AgentSessionDependencyUnavailableCode) {
		t.Fatalf("create = %v, want %s", err, core.AgentSessionDependencyUnavailableCode)
	}
	if len(st.rows) != 0 || lifecycle.created != 0 {
		t.Fatalf("unreachable resource survived: rows=%d created=%d", len(st.rows), lifecycle.created)
	}
}

func TestAgentSessionAvailabilityCauseCodesStayDistinctAndSanitized(t *testing.T) {
	configured := core.ErrAgentSessionsUnavailable
	dependency := core.NewAgentSessionDependencyUnavailableError()
	want := []struct {
		err  error
		code string
	}{
		{configured, core.AgentSessionNotConfiguredCode},
		{dependency, core.AgentSessionDependencyUnavailableCode},
	}
	seen := map[string]bool{}
	for _, tc := range want {
		var coded *core.CodedError
		if !errors.As(tc.err, &coded) || coded.Code != tc.code {
			t.Fatalf("error %v code = %#v, want %s", tc.err, coded, tc.code)
		}
		if seen[coded.Code] {
			t.Fatalf("availability causes collapsed onto duplicate code %q", coded.Code)
		}
		seen[coded.Code] = true

		// REST, GraphQL, and MCP all preserve the same stable code/message. The
		// concrete transport seams are shared globally; this pins all three for
		// every taxonomy member.
		rec := httptest.NewRecorder()
		core.WriteErr(rec, tc.err)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), tc.code) {
			t.Errorf("REST %s = %d %s", tc.code, rec.Code, rec.Body.String())
		}
		if coded.Extensions()["code"] != tc.code {
			t.Errorf("GraphQL %s extensions = %#v", tc.code, coded.Extensions())
		}
		mcpErr := core.MCPError(tc.err)
		if !strings.HasPrefix(mcpErr.Error(), tc.code+": ") {
			t.Errorf("MCP %s = %v", tc.code, mcpErr)
		}
		for _, secret := range []string{"fga", "openbao", "s3.example", "postgres"} {
			if strings.Contains(strings.ToLower(rec.Body.String()), secret) || strings.Contains(strings.ToLower(mcpErr.Error()), secret) {
				t.Errorf("%s leaked internal detail %q", tc.code, secret)
			}
		}
	}
}

// TestCreateReturnsFastBeforeProvisioning pins the core w2/m64 contract: Create
// returns the accepted (durable + authorized) session in its creating phase with
// no sandbox and no ticket, WITHOUT having touched the sandbox lifecycle — the
// slow provisioning is deferred to the background.
func TestCreateReturnsFastBeforeProvisioning(t *testing.T) {
	svc, st, fga, lc := fixture()
	var pending []func()
	svc.dispatchRunner = func(fn func()) { pending = append(pending, fn) }

	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	if created.Phase != PhaseCreating || created.SandboxID != "" || created.Ticket != "" {
		t.Fatalf("create should return fast in creating with no sandbox/ticket: %+v", created)
	}
	// Durable + authorized already, but the sandbox has NOT been provisioned yet.
	if _, ok := st.rows[created.ID]; !ok || fga.parents[created.ID] != "tea-a" {
		t.Fatalf("session must be persisted + authorized before returning: rows=%v parents=%v", st.rows, fga.parents)
	}
	if lc.created != 0 || lc.entered != 0 {
		t.Fatalf("sandbox lifecycle ran on the request path: %+v", lc)
	}
	if len(pending) != 1 {
		t.Fatalf("provisioning was not deferred to the background: %d pending", len(pending))
	}

	// Running the deferred provisioning brings the sandbox up and converges.
	for _, fn := range pending {
		fn()
	}
	if lc.created != 1 || lc.entered != 1 || st.rows[created.ID].SandboxID != "sandbox-1" {
		t.Fatalf("background provisioning did not converge: lc=%+v row=%+v", lc, st.rows[created.ID])
	}
}

// TestCreateCancelRaceConverges is the resource-safety guarantee: a Cancel that
// lands while provisioning is still in flight must not leave an orphaned sandbox
// and must not be resurrected to running by the racing dispatch (w2/m64).
func TestCreateCancelRaceConverges(t *testing.T) {
	svc, st, _, lc := fixture()
	var pending []func()
	svc.dispatchRunner = func(fn func()) { pending = append(pending, fn) }

	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	// Cancel lands BEFORE the background dispatch records a sandbox: the row has no
	// sandbox yet, so there is nothing to tear down at cancel time.
	canceled, err := svc.Cancel(caller("alice"), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if canceled.Phase != PhaseCanceled || lc.canceled != 0 {
		t.Fatalf("cancel of a not-yet-provisioned session = %+v canceled=%d", canceled, lc.canceled)
	}
	// Now the deferred provisioning runs. It creates a sandbox, then the CAS-guarded
	// record finds the session canceled — so the sandbox is torn back down and the
	// session is NOT resurrected.
	for _, fn := range pending {
		fn()
	}
	if lc.created != 1 || lc.canceled != 1 {
		t.Fatalf("racing dispatch must create then tear down its sandbox: created=%d canceled=%d", lc.created, lc.canceled)
	}
	final := st.rows[created.ID]
	if final.Phase != PhaseCanceled {
		t.Fatalf("session resurrected by a racing dispatch: phase=%q", final.Phase)
	}
	if final.SandboxID != "" {
		t.Fatalf("canceled session adopted an orphaned sandbox id %q", final.SandboxID)
	}
}

// TestBackgroundDispatchFailureSurfacesFailedPhase proves a provisioning failure
// is not a hung create: the session lands in failed with a named reason (w2/m64),
// which is what the dashboard renders as the failure callout + retry.
func TestBackgroundDispatchFailureSurfacesFailedPhase(t *testing.T) {
	svc, st, _, lc := fixture() // synchronous runner
	lc.createErr = errors.New("pod schedule timeout")

	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err) // the create itself still succeeds fast
	}
	failed := st.rows[created.ID]
	// w5/m80 t005 (closes w5/048): the reason lands in failure_reason (the field the
	// dashboard callout reads) with a terminal 'failed' status, matching the
	// Completer's driver-failure path — not stuffed into status where it was invisible.
	if failed.Phase != PhaseFailed || failed.Status != "failed" || failed.FailureReason != "sandbox create failed" || failed.FailureReasonCode != "" {
		t.Fatalf("dispatch failure should surface a failed phase + failureReason: %+v", failed)
	}
	if lc.created != 0 {
		t.Fatalf("no sandbox should have been recorded on a create failure: %+v", lc)
	}
	turn := st.turns[created.ID][1]
	if turn.CompletedAt == nil || turn.TranscriptComplete || turn.TranscriptTruncated || turn.TruncationReason != "sandbox provisioning failed" {
		t.Fatalf("failed dispatch turn completeness = %+v", turn)
	}
}

// TestACapacityRefusalRecordsItsCode (w5/m132): a dispatch the sandbox
// refuses for capacity records the capacity sentence and, beside it, the code
// the dashboard's upgrade callout decides by.
func TestACapacityRefusalRecordsItsCode(t *testing.T) {
	svc, st, _, lc := fixture()
	lc.createErr = fmt.Errorf("create: %w", core.NewConflictError(sandbox.CodeSandboxCapacityLimit, "the workspace is at its sandbox limit", nil))

	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	failed := st.rows[created.ID]
	if failed.Phase != PhaseFailed || failed.FailureReason != sandbox.CapacityFailureReason || failed.FailureReasonCode != sandbox.CodeSandboxCapacityLimit {
		t.Fatalf("a capacity refusal stored %q / %q in phase %q", failed.FailureReason, failed.FailureReasonCode, failed.Phase)
	}
}

// TestBackgroundDispatchFailureDoesNotClobberCancel proves setLifecycleIfActive
// preserves a user's cancel: a provisioning failure that lands after the session
// was already canceled must not flip canceled → failed.
func TestBackgroundDispatchFailureDoesNotClobberCancel(t *testing.T) {
	svc, st, _, lc := fixture()
	lc.createErr = errors.New("pod schedule timeout")
	var pending []func()
	svc.dispatchRunner = func(fn func()) { pending = append(pending, fn) }

	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel(caller("alice"), created.ID); err != nil {
		t.Fatal(err)
	}
	for _, fn := range pending {
		fn() // the deferred provisioning fails now, after the cancel
	}
	if got := st.rows[created.ID].Phase; got != PhaseCanceled {
		t.Fatalf("a failing dispatch clobbered the user's cancel: phase=%q", got)
	}
}

// TestSteerRejectedWhileRedispatchInFlight proves the in-flight guard holds
// across the async boundary: once a steer has flipped the session to
// redispatching, a second steer is rejected until the background turn settles.
func TestSteerRejectedWhileRedispatchInFlight(t *testing.T) {
	svc, st, _, _ := fixture()
	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	row := st.rows[created.ID]
	row.Phase = PhaseCompleted
	st.rows[created.ID] = row

	// Defer provisioning so the session stays in redispatching between the two steers.
	var pending []func()
	svc.dispatchRunner = func(fn func()) { pending = append(pending, fn) }

	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: created.ID, Prompt: "one"}); err != nil {
		t.Fatal(err)
	}
	if st.rows[created.ID].Phase != PhaseRedispatching {
		t.Fatalf("first steer did not flip to redispatching: %q", st.rows[created.ID].Phase)
	}
	if _, err := svc.Steer(caller("alice"), SteerRequest{SessionID: created.ID, Prompt: "two"}); !isCode(err, "AGENT_SESSION_TURN_IN_FLIGHT") {
		t.Fatalf("second steer while redispatching = %v, want AGENT_SESSION_TURN_IN_FLIGHT", err)
	}
	_ = pending
}

// TestAttachTicketNotReadyDuringProvisioning is the lazy-ticket contract: while a
// session is still provisioning (creating, no sandbox), AttachTicket returns the
// named, retryable NOT_ATTACHABLE — then succeeds once the sandbox is up.
func TestAttachTicketNotReadyDuringProvisioning(t *testing.T) {
	svc, _, _, _ := fixture()
	var pending []func()
	svc.dispatchRunner = func(fn func()) { pending = append(pending, fn) }

	created, err := svc.Create(caller("alice"), createInput())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead); !isCode(err, "AGENT_SESSION_NOT_ATTACHABLE") {
		t.Fatalf("attach during provisioning = %v, want AGENT_SESSION_NOT_ATTACHABLE", err)
	}
	for _, fn := range pending {
		fn()
	}
	attached, err := svc.AttachTicket(caller("alice"), created.ID, agentsessionticket.ActionRead)
	if err != nil || attached.Ticket == "" {
		t.Fatalf("attach after provisioning = %+v err=%v, want a ticket", attached, err)
	}
}

// newMCPClient connects a client to svc's MCP server over an in-memory
// transport, closed at test cleanup. Its tool results read structuredContent
// as REST's JSON reads in these tests (structuredContentAsFloat64).
func newMCPClient(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "agent-session-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	c.AddSendingMiddleware(structuredContentAsFloat64)
	client, err := c.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// structuredContentAsFloat64 decodes a tool result's structuredContent with
// every number a float64, as encoding/json decodes the REST and GraphQL
// answers these tests compare it with. go-sdk v1.9.0's client decodes each
// as a json.Number instead (w37/047); the wire is the same.
func structuredContentAsFloat64(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		if call, ok := res.(*mcp.CallToolResult); ok && call.StructuredContent != nil {
			var floats any
			if raw, mErr := json.Marshal(call.StructuredContent); mErr == nil && json.Unmarshal(raw, &floats) == nil {
				call.StructuredContent = floats
			}
		}
		return res, err
	}
}

func TestRESTGraphQLMCPCreateParity(t *testing.T) {
	want := createInput()
	// The create names no template, so the session records the one it runs
	// on: the workspace default, here the platform's (w10/m519).
	wantConfig := want.AgentConfig
	wantConfig.Template = sandbox.DefaultAgentTemplate
	check := func(t *testing.T, got View) {
		t.Helper()
		// Create returns fast: the creating phase with no sandbox/ticket yet
		// (w2/m64) — identically across REST, GraphQL, and MCP.
		if got.OwnerID != want.OwnerID || got.Repo != deref(want.Repo) || got.Branch != want.Branch || got.AgentConfig != wantConfig || got.Phase != PhaseCreating || got.SandboxID != "" || got.Ticket != "" || got.URL != "" {
			t.Fatalf("surface view = %+v", got)
		}
	}

	// REST.
	restSvc, _, _, _ := fixture()
	mux := http.NewServeMux()
	restSvc.RegisterREST(mux)
	body, _ := json.Marshal(want)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/agent-sessions", strings.NewReader(string(body))).WithContext(caller("alice"))
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("REST = %d %s", rec.Code, rec.Body.String())
	}
	var rest View
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatal(err)
	}
	check(t, rest)

	// GraphQL.
	gqlSvc, _, _, _ := fixture()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlSvc.GraphQLQuery()}), Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlSvc.GraphQLMutation()})})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, Context: caller("alice"), RequestString: `mutation { createAgentSession(ownerId:"tea-a", repo:"bex-co/example", branch:"bex-agent/session-test", agentConfig:{agent:"codex",model:"gpt-5",modelEndpoint:"https://api.openai.com/v1",task:"fix the tests"}, egressAllowlist:["docs.example.com"]) { id ownerId repo branch agentConfig { agent model modelEndpoint task template } sandboxId phase status ticket url expiresAt } }`})
	if len(result.Errors) != 0 {
		t.Fatalf("GraphQL errors = %#v", result.Errors)
	}
	raw, _ := json.Marshal(result.Data.(map[string]any)["createAgentSession"])
	var gqlView View
	if err := json.Unmarshal(raw, &gqlView); err != nil {
		t.Fatal(err)
	}
	check(t, gqlView)

	// MCP.
	mcpSvc, _, _, _ := fixture()
	ctx := caller("alice")
	client := newMCPClient(t, ctx, mcpSvc)
	mcpResult, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "spawn_agent_session", Arguments: map[string]any{
		"ownerId": "tea-a", "repo": "bex-co/example", "branch": "bex-agent/session-test",
		"agentConfig":     map[string]any{"agent": "codex", "model": "gpt-5", "modelEndpoint": "https://api.openai.com/v1", "task": "fix the tests"},
		"egressAllowlist": []any{"docs.example.com"},
	}})
	if err != nil || mcpResult.IsError {
		t.Fatalf("MCP = %+v err=%v", mcpResult, err)
	}
	raw, _ = json.Marshal(mcpResult.StructuredContent)
	var mcpView View
	if err := json.Unmarshal(raw, &mcpView); err != nil {
		t.Fatal(err)
	}
	check(t, mcpView)
}

func TestViewFieldsAndCodedErrorsMatchEverySurface(t *testing.T) {
	// REST and MCP serialize View directly. Pin GraphQL to the same field set so
	// adding a field to one public representation cannot silently omit it from
	// the third surface.
	wantFields := map[string]bool{}
	viewType := reflect.TypeFor[View]()
	for i := 0; i < viewType.NumField(); i++ {
		name := strings.Split(viewType.Field(i).Tag.Get("json"), ",")[0]
		if name != "" && name != "-" {
			wantFields[name] = true
		}
	}
	for name := range wantFields {
		if agentSessionGQLType.Fields()[name] == nil {
			t.Errorf("View JSON field %q is missing from GraphQL AgentSession", name)
		}
	}
	if len(agentSessionGQLType.Fields()) != len(wantFields) {
		t.Errorf("GraphQL fields=%d View JSON fields=%d", len(agentSessionGQLType.Fields()), len(wantFields))
	}

	// The shared domain validation error keeps its code in REST's body,
	// GraphQL extensions, and MCP's tool error text.
	restSvc, _, _, _ := fixture()
	mux := http.NewServeMux()
	restSvc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/agent-sessions", strings.NewReader(`{"ownerId":"tea-a"}`)).WithContext(caller("alice"))
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "AGENT_SESSION_INPUT_INVALID") {
		t.Fatalf("REST coded error = %d %s", rec.Code, rec.Body.String())
	}

	gqlSvc, _, _, _ := fixture()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gqlSvc.GraphQLQuery()}), Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gqlSvc.GraphQLMutation()})})
	if err != nil {
		t.Fatal(err)
	}
	result := graphql.Do(graphql.Params{Schema: schema, Context: caller("alice"), RequestString: `mutation { createAgentSession(ownerId:"tea-a", repo:"", branch:"", agentConfig:{agent:"",task:""}) { id } }`})
	if len(result.Errors) != 1 || result.Errors[0].Extensions["code"] != "AGENT_SESSION_INPUT_INVALID" {
		t.Fatalf("GraphQL coded error = %#v", result.Errors)
	}

	mcpSvc, _, _, _ := fixture()
	ctx := caller("alice")
	client := newMCPClient(t, ctx, mcpSvc)
	mcpResult, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "spawn_agent_session", Arguments: map[string]any{"ownerId": "tea-a"}})
	if err != nil || !mcpResult.IsError || !strings.Contains(mcpResult.Content[0].(*mcp.TextContent).Text, "AGENT_SESSION_INPUT_INVALID") {
		t.Fatalf("MCP coded error = %+v err=%v", mcpResult, err)
	}
}

// fakeGitHub is the mobile-safe readiness source: it returns the neutral
// github.Connection the projection consumes, never installation tokens/ids.
type fakeGitHub struct {
	conn map[string]github.Connection
	err  error
}

func (f *fakeGitHub) GetConnection(_ context.Context, ownerID string) (github.Connection, error) {
	if f.err != nil {
		return github.Connection{}, f.err
	}
	return f.conn[ownerID], nil
}

// TestCapabilitiesProjection pins w11/m6 t001: the mobile composer projection
// reveals only selectable profiles + readiness, computes Ready from both
// provisioning gates, denies cross-workspace callers, and never carries a
// secret field (model endpoint, template, egress, installation id).
func TestCapabilitiesProjection(t *testing.T) {
	svc, _, _, _ := fixture()
	svc.GitHub = &fakeGitHub{conn: map[string]github.Connection{
		"tea-a": {Connected: true, AccountLogin: "octo-a", InstallURL: "https://github.com/apps/bex/installations/new"},
		"tea-b": {Connected: false, InstallURL: "https://github.com/apps/bex/installations/new"},
	}}
	svc.ModelKeys = &fakeModelKeys{data: map[string]map[string]string{
		modelKeySecretPath("tea-a"): {sandbox.ModelAPIKeyEnvVar: "sk-tea-a"},
	}}

	// Fully provisioned workspace: Ready, profiles present, GitHub connected.
	caps, err := svc.Capabilities(caller("alice"), "")
	if err != nil {
		t.Fatal(err)
	}
	if !caps.Enabled || !caps.Ready || !caps.ModelKeyReady || !caps.GitHub.Connected {
		t.Fatalf("fully provisioned tea-a should be Ready: %#v", caps)
	}
	if caps.GitHub.AccountLogin != "octo-a" || len(caps.Agents) == 0 {
		t.Fatalf("expected connected account + selectable agents: %#v", caps)
	}

	// Not-ready workspace: no model key + GitHub not connected => Ready false,
	// but Enabled true and the install URL is offered as remediation.
	capsB, err := svc.Capabilities(caller("bob"), "")
	if err != nil {
		t.Fatal(err)
	}
	if capsB.Ready || capsB.ModelKeyReady || capsB.GitHub.Connected {
		t.Fatalf("tea-b is unprovisioned; must not be Ready: %#v", capsB)
	}
	if !capsB.Enabled || capsB.GitHub.InstallURL == "" {
		t.Fatalf("unready workspace must still be Enabled with an install-URL remediation: %#v", capsB)
	}

	// Cross-workspace denial: bob cannot read tea-a's capabilities.
	if _, err := svc.Capabilities(caller("bob"), "tea-a"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("cross-workspace capabilities = %v, want ErrForbidden", err)
	}

	// No secret field ever crosses the projection. The agent templates a
	// session may name are listed by name and size (w10/m519), never with an
	// image.
	raw, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"modelEndpoint", "image", "egress", "installationId", "ticket", "task"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("capabilities JSON leaked a secret-shaped field %q: %s", secret, raw)
		}
	}
}

// TestCapabilitiesUnavailableWhenNotWired: with the feature not wired (no
// gateway), the projection reports Enabled:false rather than erroring, so the
// phone renders a desktop-configuration callout.
func TestCapabilitiesUnavailableWhenNotWired(t *testing.T) {
	svc, _, _, _ := fixture()
	svc.GatewayURL = "" // ticketEnabled() => false => feature not wired
	caps, err := svc.Capabilities(caller("alice"), "")
	if err != nil {
		t.Fatal(err)
	}
	if caps.Enabled || caps.Ready || len(caps.Agents) != 0 {
		t.Fatalf("unwired feature must report Enabled:false with no profiles: %#v", caps)
	}
}

// ADR090: the delivery note is part of the one cross-surface View.
func TestViewCarriesDeliveryNote(t *testing.T) {
	view, err := viewOf(store.AgentSession{
		AgentConfig:  []byte(`{"agent":"codex","task":"t"}`),
		DeliveryNote: "The agent left uncommitted changes in the sandbox",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(view)
	if view.DeliveryNote == "" || !strings.Contains(string(raw), `"deliveryNote":"The agent left uncommitted changes in the sandbox"`) {
		t.Fatalf("view wire shape = %s", raw)
	}
}

func dispatchKey(id string, turn int) string { return fmt.Sprintf("%s/%d", id, turn) }
func (f *fakeStore) addDispatch(row store.AgentSession) {
	f.dispatches[dispatchKey(row.ID, row.Turns)] = fakeDispatch{intent: store.AgentDispatch{SessionID: row.ID, Turn: row.Turns, WorkspaceID: row.WorkspaceID}, next: f.now.Add(dispatchTimeout)}
}
func (f *fakeStore) ListAgentDispatchesDue(_ context.Context, now time.Time) ([]store.AgentDispatch, error) {
	var out []store.AgentDispatch
	for _, d := range f.dispatches {
		if !d.next.After(now) {
			intent := d.intent
			intent.Waiting, intent.NextCheckAt = d.spec != nil && !d.abandoned, d.next
			out = append(out, intent)
		}
	}
	return out, nil
}
func (f *fakeStore) AbandonAgentDispatch(ctx context.Context, d store.AgentDispatch, now time.Time, failure store.AgentSessionFailure) (store.TerminalTurnFact, error) {
	key := dispatchKey(d.SessionID, d.Turn)
	intent, ok := f.dispatches[key]
	if !ok {
		return store.TerminalTurnFact{}, store.ErrNotFound
	}
	intent.abandoned, intent.spec = true, nil
	f.dispatches[key] = intent
	row := f.rows[d.SessionID]
	if row.Turns == d.Turn && row.SandboxID != "" {
		delete(f.dispatches, key)
		return store.TerminalTurnFact{}, store.ErrNotFound
	}
	fact := store.TerminalTurnFact{}
	if row.Turns == d.Turn && row.SandboxID == "" && (row.Phase == PhaseCreating || row.Phase == PhaseRedispatching) {
		row.Phase = PhaseFailed
		row.Status = PhaseFailed
		row.FailureReason, row.FailureReasonCode, row.FailureCause = failure.Reason, failure.Code, failure.Cause
		row.SandboxWaitSince = nil
		row.UpdatedAt = now
		f.rows[row.ID] = row
		fact = store.TerminalTurnFact{Turn: d.Turn, TerminalAt: now}
		if turn, ok := f.turns[d.SessionID][d.Turn]; ok {
			fact.AcceptedAt = turn.CreatedAt
			fact.StartedAt = turn.StartedAt
			if turn.CompletedAt == nil {
				_ = f.CompleteAgentSessionTurn(ctx, d.SessionID, d.Turn, false, false, failure.Reason)
				fact.TerminalAt = now
			} else {
				fact.TerminalAt = *turn.CompletedAt
			}
		}
		return fact, nil
	}
	if turn, ok := f.turns[d.SessionID][d.Turn]; ok && turn.CompletedAt == nil {
		_ = f.CompleteAgentSessionTurn(ctx, d.SessionID, d.Turn, false, false, failure.Reason)
	}
	return store.TerminalTurnFact{}, nil
}
func (f *fakeStore) MarkAgentDispatchWaiting(_ context.Context, d store.AgentDispatch, now, next time.Time, spec []byte) (time.Time, bool, error) {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	row, ok := f.rows[d.SessionID]
	if !ok || row.Turns != d.Turn || row.SandboxID != "" || row.ArchivedAt != nil ||
		(row.Phase != PhaseCreating && row.Phase != PhaseRedispatching) {
		return time.Time{}, false, nil
	}
	key := dispatchKey(d.SessionID, d.Turn)
	intent, ok := f.dispatches[key]
	if !ok || intent.abandoned {
		return time.Time{}, false, nil
	}
	intent.next, intent.spec = next, spec
	f.dispatches[key] = intent
	if row.SandboxWaitSince == nil {
		row.SandboxWaitSince = &now
		f.rows[row.ID] = row
	}
	return *row.SandboxWaitSince, true, nil
}
func (f *fakeStore) ResumeAgentDispatchWait(_ context.Context, d store.AgentDispatch, next time.Time) ([]byte, error) {
	f.rowMu.Lock()
	defer f.rowMu.Unlock()
	key := dispatchKey(d.SessionID, d.Turn)
	intent, ok := f.dispatches[key]
	if !ok || intent.abandoned || intent.spec == nil || !intent.next.Equal(d.NextCheckAt) {
		return nil, store.ErrNotFound
	}
	intent.next = next
	f.dispatches[key] = intent
	return intent.spec, nil
}
func (f *fakeStore) DeferAgentDispatchCleanup(_ context.Context, d store.AgentDispatch, next time.Time) error {
	key := dispatchKey(d.SessionID, d.Turn)
	intent := f.dispatches[key]
	intent.next = next
	f.dispatches[key] = intent
	return nil
}
func (f *fakeLifecycle) CleanupAgentDispatches(_ context.Context, dispatches []store.AgentDispatch) error {
	f.cleanups++
	if f.cleanupErr != nil {
		return f.cleanupErr
	}
	for _, d := range dispatches {
		if d.PreviousSandboxID != "" {
			f.end(d.PreviousSandboxID)
		}
	}
	if f.created > 0 {
		f.canceled++
	}
	return nil
}

// AgentSessionTurnTail mirrors the PG read: complete (non-partial) items of one
// turn, last part_index first, capped at limit.
func (f *fakeStore) AgentSessionTurnTail(_ context.Context, id string, turn int, _ int64, limit int) ([]store.AgentSessionTranscriptPart, error) {
	out := make([]store.AgentSessionTranscriptPart, 0)
	for _, p := range f.transcript[id] {
		if p.Turn == turn && p.Item && !p.Partial {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PartIndex > out[j].PartIndex })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// FindAgentSessionByIdempotencyKey mirrors the PG read: the workspace's session
// bound to the key within the 24 h window.
func (f *fakeStore) FindAgentSessionByIdempotencyKey(_ context.Context, workspaceID, key string) (store.AgentSession, string, error) {
	for _, row := range f.rows {
		if row.WorkspaceID == workspaceID && row.IdempotencyKey == key && f.now.Sub(row.CreatedAt) < store.AgentSessionIdempotencyWindow {
			return row, row.IdempotencyHash, nil
		}
	}
	return store.AgentSession{}, "", store.ErrNotFound
}

// ListenAgentSessionStates stands in for the PG LISTEN loop: it registers the
// callback and blocks until ctx ends; notifyState delivers a phase change.
func (f *fakeStore) ListenAgentSessionStates(ctx context.Context, fn func(id string)) error {
	f.listenMu.Lock()
	f.stateListeners = append(f.stateListeners, fn)
	f.listenMu.Unlock()
	<-ctx.Done()
	return ctx.Err()
}

func (f *fakeStore) notifyState(id string) {
	f.listenMu.Lock()
	defer f.listenMu.Unlock()
	for _, fn := range f.stateListeners {
		fn(id)
	}
}
