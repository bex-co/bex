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
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

type transcriptQueryCounts struct {
	begins, commits, locks, cursors, inserts int
}

type transcriptQueryTracer struct {
	mu     sync.Mutex
	counts transcriptQueryCounts
}

func (tr *transcriptQueryTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	sql := strings.TrimSpace(strings.ToLower(data.SQL))
	switch {
	case sql == "begin":
		tr.counts.begins++
	case sql == "commit":
		tr.counts.commits++
	case strings.Contains(sql, "pg_advisory_xact_lock"):
		tr.counts.locks++
	case strings.Contains(sql, "max(seq)"):
		tr.counts.cursors++
	case strings.HasPrefix(sql, "insert into agent_session_transcripts"):
		tr.counts.inserts++
	}
	return ctx
}

func (*transcriptQueryTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (tr *transcriptQueryTracer) reset() transcriptQueryCounts {
	tr.mu.Lock()
	defer tr.mu.Unlock()
	counts := tr.counts
	tr.counts = transcriptQueryCounts{}
	return counts
}

func transcriptBatchPGFixture(t *testing.T) (*PGStore, string, *transcriptQueryTracer) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	config, err := pgxpool.ParseConfig(uri)
	if err != nil {
		t.Fatal(err)
	}
	tracer := &transcriptQueryTracer{}
	config.ConnConfig.Tracer = tracer
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := NewPGStore(pool)
	tenant, err := s.CreateTenant(context.Background(), "transcript-batch-test", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.DeleteTenant(context.Background(), tenant.ID); err != nil {
			t.Error(err)
		}
	})
	session, err := s.CreateAgentSession(context.Background(), AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/example",
		AgentConfig: []byte(`{"agent":"codex","task":"transcript batching"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	tracer.reset()
	return s, session.ID, tracer
}

func transcriptBatchParts() []AgentSessionTranscriptPart {
	payloads := []string{
		`{"type":"text-delta","id":"text","delta":"hello"}`,
		`{"type":"reasoning-delta","id":"reason","delta":"inspect"}`,
		`{"type":"tool-input-available","toolCallId":"tool","toolName":"read","input":{}}`,
		`{"type":"data-acp","data":{"kind":"plan","steps":["test"]}}`,
		`{"type":"data-acp","data":{"kind":"diff","path":"main.go"}}`,
	}
	parts := make([]AgentSessionTranscriptPart, 96)
	for i := range parts {
		parts[i] = AgentSessionTranscriptPart{Turn: 1, PartIndex: int64(i), Part: []byte(payloads[i%len(payloads)])}
	}
	parts[0].Part = []byte(`{"type":"start"}`)
	parts[len(parts)-1].Part = []byte(`{"type":"finish"}`)
	return parts
}

func assertBatchTranscript(t *testing.T, s *PGStore, sessionID string, want []AgentSessionTranscriptPart) {
	t.Helper()
	got, err := s.AgentSessionTranscript(context.Background(), sessionID, -1, MaxAgentSessionTranscriptBytes, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("durable parts=%d, want %d", len(got), len(want))
	}
	var wantBytes int64
	for i, p := range got {
		if p.Seq != int64(i) || p.PartIndex != want[i].PartIndex || p.Turn != want[i].Turn || string(p.Part) != string(want[i].Part) {
			t.Fatalf("part %d: got %+v, want %+v with cursor %d", i, p, want[i], i)
		}
		wantBytes += int64(len(want[i].Part))
	}
	if total, err := s.AgentSessionTranscriptBytes(context.Background(), sessionID); err != nil || total != wantBytes {
		t.Fatalf("durable bytes=%d err=%v, want %d (duplicates must not consume quota)", total, err, wantBytes)
	}
}

// Trace actual database operations, rather than counting calls on a fake store.
// Batch size one reproduces the pre-batching gateway's per-part persistence.
func TestPGTranscriptBatchOperationCounts(t *testing.T) {
	for _, size := range []int{1, 32} {
		t.Run(fmt.Sprintf("batch_%d", size), func(t *testing.T) {
			s, sessionID, tracer := transcriptBatchPGFixture(t)
			parts := transcriptBatchParts()
			start := time.Now()
			for offset := 0; offset < len(parts); offset += size {
				if err := s.AppendAgentSessionTranscript(context.Background(), sessionID, parts[offset:min(offset+size, len(parts))]); err != nil {
					t.Fatal(err)
				}
			}
			elapsed := time.Since(start)
			counts := tracer.reset()
			batches := (len(parts) + size - 1) / size
			if counts != (transcriptQueryCounts{begins: batches, commits: batches, locks: batches, cursors: batches, inserts: len(parts)}) {
				t.Fatalf("query counts=%+v for %d parts batched by %d", counts, len(parts), size)
			}
			t.Logf("parts=%d batch=%d transactions=%d advisory_locks=%d cursor_queries=%d inserts=%d elapsed=%s", len(parts), size, counts.begins, counts.locks, counts.cursors, counts.inserts, elapsed)
			assertBatchTranscript(t, s, sessionID, parts)
			tracer.reset()
			if err := s.AppendAgentSessionTranscript(context.Background(), sessionID, nil); err != nil {
				t.Fatal(err)
			}
			if counts := tracer.reset(); counts != (transcriptQueryCounts{}) {
				t.Fatalf("empty append issued queries: %+v", counts)
			}
		})
	}
}

func TestPGTranscriptConcurrentBatchesRecoverDisconnectedPrefix(t *testing.T) {
	s, sessionID, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	parts := transcriptBatchParts()
	// A disconnect left only a prefix durable. Two gateways replay from zero
	// while the completion worker harvests the entire driver log in one call.
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, parts[:17]); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	errs := make(chan error, 3)
	for _, size := range []int{7, 32, len(parts)} {
		go func() {
			<-start
			for offset := 0; offset < len(parts); offset += size {
				if err := s.AppendAgentSessionTranscript(ctx, sessionID, parts[offset:min(offset+size, len(parts))]); err != nil {
					errs <- err
					return
				}
			}
			errs <- nil
		}()
	}
	close(start)
	for range 3 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	assertBatchTranscript(t, s, sessionID, parts)
	budget := int64(len(parts[0].Part) + len(parts[1].Part))
	prefix, err := s.AgentSessionTranscript(ctx, sessionID, -1, budget, 0)
	if err != nil || len(prefix) != 2 || prefix[1].PartIndex != 1 {
		t.Fatalf("quota-bounded replay=%+v err=%v", prefix, err)
	}
	// The next turn restarts its local index but keeps the durable cursor.
	next := AgentSessionTranscriptPart{Turn: 2, PartIndex: 0, Part: []byte(`{"type":"start"}`)}
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, []AgentSessionTranscriptPart{next}); err != nil {
		t.Fatal(err)
	}
	assertBatchTranscript(t, s, sessionID, append(parts, next))
}

func TestPGTranscriptFailedBatchRollsBackAndRetries(t *testing.T) {
	s, sessionID, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	parts := transcriptBatchParts()[:3]
	invalid := append([]AgentSessionTranscriptPart(nil), parts...)
	// A tool output needs its call's id: the second part fails after the first
	// is inserted.
	invalid[1].FullOutputs = []agenttranscript.FullOutput{{Field: agenttranscript.FieldOutput, Text: "x"}}
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, invalid); err == nil {
		t.Fatal("invalid batch unexpectedly succeeded")
	}
	assertBatchTranscript(t, s, sessionID, nil)
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, parts); err != nil {
		t.Fatal(err)
	}
	assertBatchTranscript(t, s, sessionID, parts)
}

// AgentSessionTurnTail (ADR094 D7 outcome summary) returns only the named
// turn's complete items, last part_index first: legacy chunks, partial items
// and other turns never leak into a summary.
func TestPGAgentSessionTurnTailReturnsCompleteItemsNewestFirst(t *testing.T) {
	s, sessionID, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, []AgentSessionTranscriptPart{
		{Turn: 1, PartIndex: 0, Part: []byte(`{"type":"text","text":"turn one"}`), Item: true},
		{Turn: 2, PartIndex: 0, Part: []byte(`{"type":"text","text":"first"}`), Item: true},
		{Turn: 2, PartIndex: 1, Part: []byte(`{"type":"text-delta","delta":"legacy chunk"}`)},
		{Turn: 2, PartIndex: 2, Part: []byte(`{"type":"text","text":"cut off"}`), Item: true, Partial: true},
		{Turn: 2, PartIndex: 3, Part: []byte(`{"type":"text","text":"last"}`), Item: true},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.AgentSessionTurnTail(ctx, sessionID, 2, 1<<20, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || string(got[0].Part) != `{"type":"text","text":"last"}` || string(got[1].Part) != `{"type":"text","text":"first"}` {
		t.Fatalf("tail = %+v, want [last, first] of turn 2 only", got)
	}
	limited, err := s.AgentSessionTurnTail(ctx, sessionID, 2, 1<<20, 1)
	if err != nil || len(limited) != 1 || limited[0].PartIndex != 3 {
		t.Fatalf("limit 1 = %+v err=%v", limited, err)
	}
}

// The idempotency key is unique per workspace within 24 h (ADR094 D4): a second
// create with the key loses to the first, the finder returns the holder with
// its request digest, and a key past its window is released for reuse.
func TestPGAgentSessionIdempotencyKeyWindow(t *testing.T) {
	s, firstID, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	first, err := s.GetAgentSession(ctx, firstID)
	if err != nil {
		t.Fatal(err)
	}
	mk := func(key, hash string) (AgentSession, error) {
		return s.CreateAgentSession(ctx, AgentSession{
			WorkspaceID: first.WorkspaceID, Repo: "bex-co/example",
			AgentConfig: []byte(`{"agent":"codex","task":"x"}`), IdempotencyKey: key, IdempotencyHash: hash,
		})
	}
	holder, err := mk("k1", "h1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mk("k1", "h1"); !errors.Is(err, ErrAgentSessionIdempotencyKey) {
		t.Fatalf("second create with the key = %v, want ErrAgentSessionIdempotencyKey", err)
	}
	found, hash, err := s.FindAgentSessionByIdempotencyKey(ctx, first.WorkspaceID, "k1")
	if err != nil || found.ID != holder.ID || hash != "h1" {
		t.Fatalf("find = %+v %q err=%v, want holder %s with h1", found, hash, err, holder.ID)
	}
	if _, _, err := s.FindAgentSessionByIdempotencyKey(ctx, first.WorkspaceID, "other"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown key = %v, want ErrNotFound", err)
	}
	// A session without a key never collides with another keyless one.
	if _, err := mk("", ""); err != nil {
		t.Fatalf("keyless create: %v", err)
	}
	// Age the holder past the window: it no longer answers, and the key frees up.
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET created_at = now() - interval '25 hours' WHERE id=$1`, holder.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.FindAgentSessionByIdempotencyKey(ctx, first.WorkspaceID, "k1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired key still found: %v", err)
	}
	renewed, err := mk("k1", "h2")
	if err != nil || renewed.ID == holder.ID {
		t.Fatalf("expired key not released: %+v err=%v", renewed, err)
	}
}

// A repository session created without a branch gets bex-agent/<id>; title and
// tags round-trip, and the tag filter keeps only sessions carrying the tag
// (ADR094 D3).
func TestPGAgentSessionDefaultBranchTitleAndTagFilter(t *testing.T) {
	s, firstID, _ := transcriptBatchPGFixture(t)
	ctx := context.Background()
	first, err := s.GetAgentSession(ctx, firstID)
	if err != nil {
		t.Fatal(err)
	}
	tagged, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: first.WorkspaceID, Repo: "bex-co/example", AgentConfig: []byte(`{"agent":"codex"}`),
		Title: "Fix flaky test", Tags: []string{"ci", "team:billing"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if tagged.Branch != DefaultAgentBranchPrefix+tagged.ID || tagged.Title != "Fix flaky test" || len(tagged.Tags) != 2 {
		t.Fatalf("created = %+v", tagged)
	}
	if first.Tags == nil || len(first.Tags) != 0 {
		t.Fatalf("untagged session tags = %#v, want empty non-nil", first.Tags)
	}
	got, err := s.ListAgentSessions(ctx, first.WorkspaceID, AgentSessionListQuery{Tag: "ci", Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != tagged.ID {
		t.Fatalf("tag=ci list = %+v err=%v, want only %s", got, err, tagged.ID)
	}
	if got, err = s.ListAgentSessions(ctx, first.WorkspaceID, AgentSessionListQuery{Tag: "absent", Limit: 10}); err != nil || len(got) != 0 {
		t.Fatalf("tag=absent list = %+v err=%v", got, err)
	}
}

// The notify trigger (ADR094 D6) announces a session's id on insert and on a
// phase change, and stays quiet for updates that leave the phase alone.
func TestPGAgentSessionStateNotifications(t *testing.T) {
	s, sessionID, _ := transcriptBatchPGFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	got := make(chan string, 16)
	go func() { _ = s.ListenAgentSessionStates(ctx, func(id string) { got <- id }) }()
	time.Sleep(500 * time.Millisecond) // let LISTEN take hold

	expect := func(what string, want bool) {
		t.Helper()
		select {
		case id := <-got:
			if !want || id != sessionID {
				t.Fatalf("%s: notified %q (want notification=%t for %s)", what, id, want, sessionID)
			}
		case <-time.After(time.Second):
			if want {
				t.Fatalf("%s: no notification", what)
			}
		}
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET phase='running' WHERE id=$1`, sessionID); err != nil {
		t.Fatal(err)
	}
	expect("phase change", true)
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET head_sha='abc' WHERE id=$1`, sessionID); err != nil {
		t.Fatal(err)
	}
	expect("non-phase update", false)
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET phase='completed' WHERE id=$1`, sessionID); err != nil {
		t.Fatal(err)
	}
	expect("second phase change", true)
}
