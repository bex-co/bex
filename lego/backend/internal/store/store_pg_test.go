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
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPGStore exercises migrations + the real Store against a live Postgres.
// Hermetic-by-default: skipped unless BEX_TEST_DB_URI points at a throwaway
// database (e.g. `docker run --rm -e POSTGRES_PASSWORD=pw -p 5433:5432 postgres:17`
// → postgres://postgres:pw@localhost:5433/postgres?sslmode=disable).
func TestPGStore(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()

	// Idempotent: running the embedded migrations twice must be a no-op.
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := Migrate(uri); err != nil {
		t.Fatalf("re-migrate: %v", err)
	}

	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Isolate from previous runs (order respects FKs via cascade). audit_events
	// (w4/m10 — a purged tenant's audit trail must outlive the row's own cascade
	// delete) and service_slugs (every slug ever minted, so an earlier test's
	// deleted "web" would still hold it) have no FK to tenants, so they need
	// their own truncate.
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE audit_events, service_slugs`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	// Plan is the workspace plan (hobby/pro/scale/enterprise) — the CHECK
	// constraint rejects anything else. The app's compute tier ("starter") is a
	// separate ladder on apps.tier, unconstrained here.
	ten, err := s.CreateTenant(ctx, "acme", PlanPro)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	app, err := s.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 2, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create app: %v", err)
	}

	// Ids are Render-style typed opaque strings: "<prefix>-<20-char xid>".
	if len(ten.ID) != 24 || ten.ID[:4] != "tea-" || len(app.ID) != 24 || app.ID[:4] != "srv-" {
		t.Errorf("ids not Render-style: tenant=%q app=%q", ten.ID, app.ID)
	}

	assertErrorTaxonomy(ctx, t, s, ten)
	assertSlugMinting(ctx, t, s, app)
	assertProjectionJoin(ctx, t, s, app)
	assertDeployLifecycle(ctx, t, s, app)
	assertConcurrentDeployTriggers(ctx, t, s, ten.ID)
	assertDomainUniqueness(ctx, t, s, ten.ID)
	assertDomainClaimLifecycle(ctx, t, s, ten.ID)
	assertWorkspaceDomainClaimCount(ctx, t, s, ten.ID)
	assertMembershipRoleOutbox(ctx, t, s, ten.ID)
	assertAuditEvents(ctx, t, s, ten)
	assertServiceEvents(ctx, t, s, ten, app)
	assertWorkspaceLifecycle(ctx, t, s, pool)
	assertRegistryCredentials(ctx, t, s, ten)
	assertAgentSessions(ctx, t, s, ten)
	assertProjectsAndEnvironments(ctx, t, s, pool, ten, app)
	assertProjectsEnvironmentsRead(ctx, t, s)
	assertWorkspaceEnvironmentReadsUseTheirIndex(ctx, t, pool)
	assertProjectServicesReadUsesItsIndex(ctx, t, pool)
	assertWebhooks(ctx, t, s, pool, ten, app)
	assertDeleteCascades(ctx, t, s, pool, app)
}

func assertMembershipRoleOutbox(ctx context.Context, t *testing.T, s *PGStore, tenantID string) {
	t.Helper()
	const subject = "role-outbox-member"
	if err := s.AddMember(ctx, subject, tenantID, "developer"); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.RemoveMember(ctx, tenantID, subject) }()
	if err := s.UpdateMemberRole(ctx, tenantID, subject, "viewer"); err != nil {
		t.Fatal(err)
	}
	claimed, err := s.ClaimRoleReconciliations(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, row := range claimed {
		if row.TenantID == tenantID && row.Subject == subject && row.Role == "viewer" {
			found = true
		}
	}
	if !found {
		t.Fatalf("updated membership did not atomically enqueue exact-role repair: %+v", claimed)
	}
	membership := func(wantRole string, wantQueued bool) {
		t.Helper()
		if role, queued, err := s.MembershipRole(ctx, tenantID, subject); err != nil || role != wantRole || queued != wantQueued {
			t.Fatalf("membership role = %q, queued %v (%v), want %q, queued %v", role, queued, err, wantRole, wantQueued)
		}
	}
	membership("viewer", true)
	// A stale worker acknowledging the prior desired role must not delete the
	// current row; only the role it actually applied may complete it.
	if err := s.CompleteRoleReconciliation(ctx, tenantID, subject, "developer"); err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM membership_role_reconciliations WHERE tenant_id=$1 AND subject=$2`, tenantID, subject).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("stale role acknowledgement deleted queue: count=%d err=%v", queued, err)
	}
	if err := s.CompleteRoleReconciliation(ctx, tenantID, subject, "viewer"); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM membership_role_reconciliations WHERE tenant_id=$1 AND subject=$2`, tenantID, subject).Scan(&queued); err != nil || queued != 0 {
		t.Fatalf("matching role acknowledgement count=%d err=%v", queued, err)
	}
	membership("viewer", false)
	// The queued role goes with the membership.
	if err := s.UpdateMemberRole(ctx, tenantID, subject, "contributor"); err != nil {
		t.Fatal(err)
	}
	membership("contributor", true)
	if err := s.RemoveMember(ctx, tenantID, subject); err != nil {
		t.Fatal(err)
	}
	membership("", false)
}

func assertAgentSessions(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant) {
	t.Helper()
	record, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/example", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"test"}`), InitialPrompt: "test",
	})
	if err != nil {
		t.Fatalf("create agent session: %v", err)
	}
	if kind, ok := ids.KindOf(record.ID); !ok || kind != ids.AgentSession || record.Phase != "creating" {
		t.Fatalf("agent session id/phase = %q/%q", record.ID, record.Phase)
	}
	turns, err := s.AgentSessionTurns(ctx, record.ID)
	if err != nil || len(turns) != 1 || turns[0].Turn != 1 || turns[0].Prompt != "test" {
		t.Fatalf("atomic initial turn = %+v err=%v", turns, err)
	}
	record, err = s.RecordAgentSessionDispatch(ctx, record.ID, "sandbox-2", "running", "running", "redispatch", record.Turns)
	if err != nil || record.SandboxID != "sandbox-2" || record.Phase != "running" {
		t.Fatalf("bind agent sandbox = %+v err=%v", record, err)
	}
	got, err := s.GetAgentSession(ctx, record.ID)
	if err != nil || got.WorkspaceID != tenant.ID || got.Repo != "bex-co/example" {
		t.Fatalf("get agent session = %+v err=%v", got, err)
	}
	listed, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Limit: 50})
	if err != nil || len(listed) != 1 || listed[0].ID != record.ID {
		t.Fatalf("list agent sessions = %+v err=%v", listed, err)
	}
	// w4/518: a filter text cannot hold is an empty page, like an unknown one.
	for _, bad := range []string{"\x00", "a\xffb"} {
		for name, q := range map[string]AgentSessionListQuery{
			"tag": {Tag: bad, Limit: 50}, "repo": {Repo: bad, Limit: 50}, "cursor": {Cursor: bad, Limit: 50},
		} {
			if got, err := s.ListAgentSessions(ctx, tenant.ID, q); err != nil || len(got) != 0 {
				t.Fatalf("list with %s %q = %+v err=%v, want an empty page", name, bad, got, err)
			}
		}
	}

	// Binding records delivery mode for the already accepted turn.
	if record.SandboxID != "sandbox-2" || record.Turns != 1 || record.DeliveryMode != "redispatch" {
		t.Fatalf("dispatch agent session = %+v err=%v", record, err)
	}
	running, err := s.ListAgentSessionsByPhases(ctx, []string{"running", "creating"})
	if err != nil || len(running) != 1 || running[0].ID != record.ID {
		t.Fatalf("list-by-phases = %+v err=%v", running, err)
	}
	// ADR090: the agent's PR verb records the PR mid-turn, without touching the
	// lifecycle; the Completer later finalizes with what is already stored.
	if err := s.RecordAgentSessionPullRequest(ctx, record.ID, "https://github.com/bex-co/example/pull/7", 7, "abc123"); err != nil {
		t.Fatalf("record pull request mid-turn: %v", err)
	}
	// A repeat sync of the same PR is a no-op write.
	if err := s.RecordAgentSessionPullRequest(ctx, record.ID, "https://github.com/bex-co/example/pull/7", 7, ""); err != nil {
		t.Fatalf("repeat record pull request: %v", err)
	}
	mid, err := s.GetAgentSession(ctx, record.ID)
	if err != nil || mid.Phase != record.Phase || mid.PRNumber != 7 || mid.HeadSHA != "abc123" || !mid.UpdatedAt.Equal(record.UpdatedAt) {
		t.Fatalf("record pull request mid-turn = %+v err=%v", mid, err)
	}
	record, _, err = s.FinalizeAgentSession(ctx, record.ID, record.Turns, "completed", "", "1 commit is not pushed", "")
	if err != nil || record.Phase != "completed" || record.HeadSHA != "abc123" || record.PRNumber != 7 || record.DeliveryNote != "1 commit is not pushed" {
		t.Fatalf("finalize agent session = %+v err=%v", record, err)
	}
	if _, _, err := s.FinalizeAgentSession(ctx, record.ID, record.Turns, "failed", "", "", "stale observer"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second terminal finalize = %v, want CAS ErrNotFound", err)
	}
	if err := s.RecordAgentSessionPullRequest(ctx, record.ID, "https://github.com/bex-co/example/pull/8", 8, ""); err != nil {
		t.Fatalf("record pull request after finalize: %v", err)
	}
	got, err = s.GetAgentSession(ctx, record.ID)
	if err != nil || got.PRURL != "https://github.com/bex-co/example/pull/7" || got.DeliveryNote == "" || got.Turns != 1 {
		t.Fatalf("finalized read-back = %+v err=%v", got, err)
	}
	if none, err := s.ListAgentSessionsByPhases(ctx, []string{"running"}); err != nil || len(none) != 0 {
		t.Fatalf("completed session still listed as running = %+v err=%v", none, err)
	}

	assertAgentSessionTranscripts(ctx, t, s, tenant, record.ID)

	record, err = s.SetAgentSessionLifecycle(ctx, record.ID, "", "canceled", "canceled", true)
	if err != nil || record.CanceledAt == nil {
		t.Fatalf("cancel agent session = %+v err=%v", record, err)
	}

	assertAgentSessionArchive(ctx, t, s, tenant, record.ID)
	assertAgentSessionPromptQuota(ctx, t, s, tenant)
	assertAgentSessionTurnAcceptanceCAS(ctx, t, s, tenant)
	assertAgentSessionRetryClearsFailure(ctx, t, s, tenant)
	assertAgentSessionTurnRecordsTheModel(ctx, t, s, tenant)
}

// A turn's begin records the model it runs as the session's
// agent_config.model in the same transaction (w10/m516): nil keeps it, ""
// removes it, and a refused begin changes nothing.
func assertAgentSessionTurnRecordsTheModel(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant) {
	t.Helper()
	record, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/model", Branch: "main",
		AgentConfig: []byte(`{"agent":"claude","model":"deepseek/deepseek-v4.1-flash-1017","task":"initial"}`), InitialPrompt: "initial",
	})
	if err != nil {
		t.Fatalf("create model session: %v", err)
	}
	model := func(want string) {
		t.Helper()
		got, err := s.GetAgentSession(ctx, record.ID)
		if err != nil {
			t.Fatal(err)
		}
		var config map[string]any
		if err := json.Unmarshal(got.AgentConfig, &config); err != nil {
			t.Fatal(err)
		}
		if m, _ := config["model"].(string); m != want || config["agent"] != "claude" || config["task"] != "initial" {
			t.Fatalf("agent_config = %s, want model %q with the rest kept", got.AgentConfig, want)
		}
	}
	turn := func(prompt string, m *string) error {
		t.Helper()
		if _, _, err := s.FinalizeAgentSession(ctx, record.ID, record.Turns, "completed", "", "", ""); err != nil {
			t.Fatal(err)
		}
		record, err = s.BeginAgentSessionTurn(ctx, record.ID, prompt, "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, m, "")
		return err
	}
	opus := "anthropic/claude-opus-5.5"
	if err := turn("switch", &opus); err != nil {
		t.Fatal(err)
	}
	model(opus)
	if err := turn("keep", nil); err != nil {
		t.Fatal(err)
	}
	model(opus)
	empty := ""
	if err := turn("provider default", &empty); err != nil {
		t.Fatal(err)
	}
	model("")
	// A begin refused while a turn runs records no model.
	if _, err := s.SetAgentSessionLifecycle(ctx, record.ID, "sandbox-1", "running", "running", false); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BeginAgentSessionTurn(ctx, record.ID, "too soon", "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, &opus, ""); !errors.Is(err, ErrAgentSessionTurnState) {
		t.Fatalf("begin during a turn = %v, want ErrAgentSessionTurnState", err)
	}
	model("")
}

func assertAgentSessionRetryClearsFailure(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant) {
	t.Helper()
	record, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/retry", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"initial"}`), InitialPrompt: "initial",
	})
	if err != nil {
		t.Fatalf("create retry session: %v", err)
	}
	if _, err := s.SetAgentSessionLifecycle(ctx, record.ID, "sandbox-1", "running", "running", false); err != nil {
		t.Fatalf("start retry session: %v", err)
	}
	if _, _, err := s.FinalizeAgentSession(ctx, record.ID, record.Turns, "failed", "", "", "old push failure"); err != nil {
		t.Fatalf("fail retry session: %v", err)
	}
	record, err = s.BeginAgentSessionTurn(ctx, record.ID, "retry", "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, nil, "")
	if err != nil || record.FailureReason != "" {
		t.Fatalf("accepted retry retained failure = %+v err=%v", record, err)
	}
	// RecordDispatch is also a lifecycle boundary used outside follow-up turns;
	// make it independently clear a stale terminal diagnostic.
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET failure_reason='stale dispatch failure' WHERE id=$1`, record.ID); err != nil {
		t.Fatalf("seed stale dispatch failure: %v", err)
	}
	record, err = s.RecordAgentSessionDispatch(ctx, record.ID, "retry-"+record.ID, "running", "running", "redispatch", record.Turns)
	if err != nil || record.FailureReason != "" {
		t.Fatalf("successful dispatch retained failure = %+v err=%v", record, err)
	}
}

func assertAgentSessionPromptQuota(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant) {
	t.Helper()
	record, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/quota", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"seed"}`), InitialPrompt: "seed",
	})
	if err != nil {
		t.Fatalf("create prompt quota session: %v", err)
	}
	if _, err := s.SetAgentSessionLifecycle(ctx, record.ID, "", "completed", "completed", false); err != nil {
		t.Fatalf("complete prompt quota session: %v", err)
	}
	// Fill the aggregate just below 8 MiB using schema-valid 100 KiB turns.
	if _, err := s.Pool.Exec(ctx, `
		INSERT INTO agent_session_turns (session_id, turn, prompt, delivery_mode)
		SELECT $1, n, repeat('x', 100000), 'redispatch'
		FROM generate_series(2, 84) AS n`, record.ID); err != nil {
		t.Fatalf("seed prompt quota: %v", err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE agent_sessions SET turns=84 WHERE id=$1`, record.ID); err != nil {
		t.Fatalf("advance prompt quota session: %v", err)
	}
	if _, err := s.BeginAgentSessionTurn(ctx, record.ID, strings.Repeat("y", 100000), "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, nil, ""); !errors.Is(err, ErrAgentSessionPromptQuota) {
		t.Fatalf("prompt quota error = %v, want ErrAgentSessionPromptQuota", err)
	}
	got, err := s.GetAgentSession(ctx, record.ID)
	if err != nil || got.Turns != 84 || got.Phase != "completed" {
		t.Fatalf("prompt quota rejection mutated session = %+v err=%v", got, err)
	}
}

func assertAgentSessionTurnAcceptanceCAS(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant) {
	t.Helper()
	record, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/concurrent-turn", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"initial"}`), InitialPrompt: "initial",
	})
	if err != nil {
		t.Fatalf("create concurrent-turn session: %v", err)
	}
	if _, err := s.SetAgentSessionLifecycle(ctx, record.ID, "", "completed", "completed", false); err != nil {
		t.Fatalf("complete concurrent-turn session: %v", err)
	}
	start := make(chan struct{})
	errs := make(chan error, 2)
	for _, prompt := range []string{"first contender", "second contender"} {
		prompt := prompt
		go func() {
			<-start
			_, err := s.BeginAgentSessionTurn(ctx, record.ID, prompt, "redispatch", "redispatching", "redispatching", AgentAttachmentBinding{}, AgentTurnOutput{}, nil, nil, nil, "")
			errs <- err
		}()
	}
	close(start)
	var successes, conflicts int
	for range 2 {
		err := <-errs
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrAgentSessionTurnState):
			conflicts++
		default:
			t.Fatalf("concurrent turn error = %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent turn results success=%d conflict=%d, want 1/1", successes, conflicts)
	}
	got, err := s.GetAgentSession(ctx, record.ID)
	if err != nil || got.Turns != 2 || got.Phase != "redispatching" {
		t.Fatalf("concurrent accepted turn row = %+v err=%v", got, err)
	}
	turns, err := s.AgentSessionTurns(ctx, record.ID)
	if err != nil || len(turns) != 2 {
		t.Fatalf("concurrent accepted turns = %+v err=%v, want initial + one winner", turns, err)
	}
}

// assertAgentSessionArchive proves the ADR065 store contract: the idempotent
// archive flag, the default-excludes-archived filtered list, keyset pagination,
// and retention expiry stamping archived_at.
func assertAgentSessionArchive(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant, canceledID string) {
	t.Helper()

	// Two more sessions so the list has three rows to filter and page over.
	second, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/other", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"second"}`),
	})
	if err != nil {
		t.Fatalf("create second session: %v", err)
	}
	third, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/example", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"third"}`),
	})
	if err != nil {
		t.Fatalf("create third session: %v", err)
	}

	// Archive is idempotent and keeps the FIRST archive time; unarchive clears it.
	archived, err := s.SetAgentSessionArchived(ctx, second.ID, true)
	if err != nil || archived.ArchivedAt == nil {
		t.Fatalf("archive = %+v err=%v", archived, err)
	}
	firstArchivedAt := *archived.ArchivedAt
	rearchived, err := s.SetAgentSessionArchived(ctx, second.ID, true)
	if err != nil || rearchived.ArchivedAt == nil || !rearchived.ArchivedAt.Equal(firstArchivedAt) {
		t.Fatalf("re-archive must keep the original archived_at: %+v err=%v", rearchived, err)
	}
	if rearchived.Phase != "creating" {
		t.Fatalf("archive must not touch phase, got %q", rearchived.Phase)
	}

	// Default list = the unarchived working set; ArchivedOnly and ArchivedInclude
	// widen it. Order is newest first.
	working, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Limit: 50})
	if err != nil || len(working) != 2 || working[0].ID != third.ID || working[1].ID != canceledID {
		t.Fatalf("working-set list = %+v err=%v", working, err)
	}
	only, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedOnly, Limit: 50})
	if err != nil || len(only) != 1 || only[0].ID != second.ID {
		t.Fatalf("archived-only list = %+v err=%v", only, err)
	}
	all, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, Limit: 50})
	if err != nil || len(all) != 3 {
		t.Fatalf("all list = %d rows err=%v", len(all), err)
	}

	// Filters: phase and repo narrow; a filter matching nothing is empty.
	if rows, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, Phases: []string{"canceled"}, Limit: 50}); err != nil || len(rows) != 1 || rows[0].ID != canceledID {
		t.Fatalf("phase filter = %+v err=%v", rows, err)
	}
	if rows, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, Repo: "bex-co/other", Limit: 50}); err != nil || len(rows) != 1 || rows[0].ID != second.ID {
		t.Fatalf("repo filter = %+v err=%v", rows, err)
	}
	if rows, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, CreatedBefore: all[2].CreatedAt, Limit: 50}); err != nil || len(rows) != 0 {
		t.Fatalf("createdBefore oldest = %+v err=%v", rows, err)
	}

	// Keyset pagination: page of 2, cursor = last item's id, then the tail; an
	// unknown/foreign cursor is an empty page, never an error.
	page1, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, Limit: 2})
	if err != nil || len(page1) != 2 || page1[0].ID != all[0].ID || page1[1].ID != all[1].ID {
		t.Fatalf("page 1 = %+v err=%v", page1, err)
	}
	page2, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, Limit: 2, Cursor: page1[1].ID})
	if err != nil || len(page2) != 1 || page2[0].ID != all[2].ID {
		t.Fatalf("page 2 = %+v err=%v", page2, err)
	}
	if rows, err := s.ListAgentSessions(ctx, tenant.ID, AgentSessionListQuery{Archived: ArchivedInclude, Limit: 2, Cursor: "ags-doesnotexist000000000"}); err != nil || len(rows) != 0 {
		t.Fatalf("unknown cursor = %+v err=%v", rows, err)
	}

	// Unarchive returns the row to the working set.
	unarchived, err := s.SetAgentSessionArchived(ctx, second.ID, false)
	if err != nil || unarchived.ArchivedAt != nil {
		t.Fatalf("unarchive = %+v err=%v", unarchived, err)
	}

	// Clean up the extra rows so the surrounding flow's counts stay stable.
	for _, id := range []string{second.ID, third.ID} {
		if err := s.DeleteAgentSession(ctx, id); err != nil {
			t.Fatalf("delete extra session %s: %v", id, err)
		}
	}
}

// assertAgentSessionTranscripts proves the w3/m43 transcript store: ordered
// append + replay, cross-replica/re-attach turn-local idempotency, the global
// cursor, and cascade with the session row.
func assertAgentSessionTranscripts(ctx context.Context, t *testing.T, s *PGStore, tenant Tenant, sessionID string) {
	t.Helper()

	// Empty transcript: no max seq, empty replay.
	if _, ok, err := s.AgentSessionTranscriptMaxSeq(ctx, sessionID); err != nil || ok {
		t.Fatalf("empty transcript max seq: ok=%v err=%v", ok, err)
	}
	if parts, err := s.AgentSessionTranscript(ctx, sessionID, -1, 1<<30, 0); err != nil || len(parts) != 0 {
		t.Fatalf("empty transcript replay = %+v err=%v", parts, err)
	}
	if total, err := s.AgentSessionTranscriptBytes(ctx, sessionID); err != nil || total != 0 {
		t.Fatalf("empty transcript bytes = %d err=%v", total, err)
	}

	first := []AgentSessionTranscriptPart{
		{PartIndex: 0, Turn: 1, Part: []byte(`{"type":"start"}`)},
		{PartIndex: 1, Turn: 1, Part: []byte(`{"type":"text-delta","delta":"hi"}`)},
		{PartIndex: 2, Turn: 1, Part: []byte(`{"type":"data-acp","data":{"kind":"plan"}}`)},
	}
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, first); err != nil {
		t.Fatalf("append transcript: %v", err)
	}
	// Re-teeing the SAME parts (another replica / a re-attach re-reading the
	// driver's replayed history) must be a no-op, never a duplicate.
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, first); err != nil {
		t.Fatalf("idempotent re-append: %v", err)
	}
	maxSeq, ok, err := s.AgentSessionTranscriptMaxSeq(ctx, sessionID)
	if err != nil || !ok || maxSeq != 2 {
		t.Fatalf("max seq after append = %d ok=%v err=%v", maxSeq, ok, err)
	}
	full, err := s.AgentSessionTranscript(ctx, sessionID, -1, 1<<30, 0)
	if err != nil || len(full) != 3 {
		t.Fatalf("full replay = %d parts err=%v (dedup failed if 6)", len(full), err)
	}
	// The cumulative-byte counter the write paths seed their quota from.
	var wantBytes int64
	for _, p := range first {
		wantBytes += int64(len(p.Part))
	}
	if total, err := s.AgentSessionTranscriptBytes(ctx, sessionID); err != nil || total != wantBytes {
		t.Fatalf("transcript bytes = %d err=%v, want %d", total, err, wantBytes)
	}
	// The bounded replay read (w1/m65 F10 fix): a budget covering only the first
	// two parts returns exactly that prefix, in order, never the whole
	// transcript — the cap is enforced by the store method, not the caller.
	prefixBudget := int64(len(first[0].Part) + len(first[1].Part))
	prefix, err := s.AgentSessionTranscript(ctx, sessionID, -1, prefixBudget, 0)
	if err != nil || len(prefix) != 2 || prefix[0].Seq != 0 || prefix[1].Seq != 1 {
		t.Fatalf("bounded replay = %+v err=%v, want the 2-part prefix", prefix, err)
	}
	// The SQL row limit (ADR065 D2's poll-shaped page) bounds independently of
	// the byte budget.
	if page, err := s.AgentSessionTranscript(ctx, sessionID, -1, 1<<30, 2); err != nil || len(page) != 2 || page[1].Seq != 1 {
		t.Fatalf("row-limited page = %+v err=%v, want 2 rows", page, err)
	}
	if full[0].Seq != 0 || full[2].Seq != 2 || string(full[1].Part) != `{"type":"text-delta","delta":"hi"}` {
		t.Fatalf("replay order/verbatim wrong: %+v", full)
	}

	if maxIndex, ok, err := s.AgentSessionTranscriptTurnMaxIndex(ctx, sessionID, 1); err != nil || !ok || maxIndex != 2 {
		t.Fatalf("turn 1 max local index = %d ok=%v err=%v, want 2", maxIndex, ok, err)
	}
	if _, ok, err := s.AgentSessionTranscriptTurnMaxIndex(ctx, sessionID, 2); err != nil || ok {
		t.Fatalf("turn 2 local index exists=%v err=%v before append", ok, err)
	}

	// The gateway resumes its live tee strictly after the stored max: append
	// seq 3+ and read only the tail via the cursor.
	if err := s.AppendAgentSessionTranscript(ctx, sessionID, []AgentSessionTranscriptPart{
		{PartIndex: 0, Turn: 2, Part: []byte(`{"type":"finish"}`)},
	}); err != nil {
		t.Fatalf("append tail: %v", err)
	}
	tail, err := s.AgentSessionTranscript(ctx, sessionID, maxSeq, 1<<30, 0)
	if err != nil || len(tail) != 1 || tail[0].Seq != 3 || tail[0].Turn != 2 {
		t.Fatalf("cursor tail = %+v err=%v", tail, err)
	}
	if maxIndex, ok, err := s.AgentSessionTranscriptTurnMaxIndex(ctx, sessionID, 2); err != nil || !ok || maxIndex != 0 {
		t.Fatalf("turn 2 max local index = %d ok=%v err=%v, want 0", maxIndex, ok, err)
	}

	// Cascade: a transcript on a throwaway session vanishes with the session row.
	// (Cascade is the ONLY transcript deletion — ADR065 D2 removed the unwired
	// age-based prune: a session's conversation lives as long as its row.)
	throwaway, err := s.CreateAgentSession(ctx, AgentSession{
		WorkspaceID: tenant.ID, Repo: "bex-co/example", Branch: "main",
		AgentConfig: []byte(`{"agent":"codex","task":"cascade"}`),
	})
	if err != nil {
		t.Fatalf("create cascade session: %v", err)
	}
	if err := s.AppendAgentSessionTranscript(ctx, throwaway.ID, []AgentSessionTranscriptPart{
		{Seq: 0, Turn: 1, Part: []byte(`{"type":"start"}`)},
	}); err != nil {
		t.Fatalf("append cascade transcript: %v", err)
	}
	if err := s.DeleteAgentSession(ctx, throwaway.ID); err != nil {
		t.Fatalf("delete cascade session: %v", err)
	}
	if parts, err := s.AgentSessionTranscript(ctx, throwaway.ID, -1, 1<<30, 0); err != nil || len(parts) != 0 {
		t.Fatalf("transcript survived session delete = %+v err=%v", parts, err)
	}

	// A part referencing a nonexistent session fails closed (FK → not found).
	if err := s.AppendAgentSessionTranscript(ctx, "ags-doesnotexist000000000", []AgentSessionTranscriptPart{
		{Seq: 0, Turn: 1, Part: []byte(`{"type":"start"}`)},
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("append to missing session err = %v, want ErrNotFound", err)
	}
}

// assertConcurrentDeployTriggers proves the App-row lock and partial unique
// indexes turn overlapping API triggers into deterministic
// active-plus-latest-pending history: both callers succeed, the original row
// remains active, exactly one trigger stays queued, and the queued row has the
// highest generation even if the older request reaches Postgres last.
func assertConcurrentDeployTriggers(ctx context.Context, t *testing.T, s *PGStore, tenantID string) {
	t.Helper()
	app, err := s.CreateApp(ctx, App{
		TenantID: tenantID, Name: "deploy-race", Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create deploy-race app: %v", err)
	}
	defer func() {
		if err := s.DeleteApp(ctx, app.ID); err != nil {
			t.Errorf("delete deploy-race app: %v", err)
		}
	}()

	start := make(chan struct{})
	created := make([]Deploy, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range created {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			created[i], errs[i] = s.CreateDeploy(ctx, app.ID, TriggerAPI, app.Image, int64(i+2), CommitInfo{}, "")
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent trigger %d: %v", i, err)
		}
	}

	history, err := s.ListDeploys(ctx, app.ID, DeployFilter{})
	if err != nil || len(history) != 3 {
		t.Fatalf("race history = %+v (err %v), want initial + two triggers", history, err)
	}
	statusCounts := map[string]int{}
	for _, d := range history {
		statusCounts[d.Status]++
	}
	if statusCounts[DeployCreated] != 1 || statusCounts[DeployQueued] != 1 || statusCounts[DeployCanceled] != 1 {
		t.Fatalf("race statuses = %v, want one active create, latest queued, and skipped queued row canceled", statusCounts)
	}
	var open Deploy
	for _, d := range history {
		if d.Generation == 3 && d.Status == DeployQueued {
			open = d
			break
		}
	}
	if open.ID == "" {
		t.Fatalf("race history = %+v, want highest App generation 3 queued", history)
	}
	// Whichever request lost — coalesced out of the pending slot, or arrived
	// late and canceled itself — its row names the deploy that replaced it.
	for _, d := range history {
		if d.Status == DeployCanceled && d.CancelReason != "Superseded by "+open.ID {
			t.Fatalf("skipped trigger cancel_reason = %q, want it to name %s", d.CancelReason, open.ID)
		}
	}

	// Cancel and convergence use the same row-locked transition writer. Let
	// them race and prove exactly one terminal fact wins without a rewrite.
	var results [2]bool
	errs = make([]error, 2)
	start = make(chan struct{})
	for i, status := range []string{DeployCanceled, DeployLive} {
		wg.Add(1)
		go func(i int, status string) {
			defer wg.Done()
			<-start
			results[i], errs[i] = s.CloseDeploy(ctx, open.ID, status, "")
		}(i, status)
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0] == results[1] {
		t.Fatalf("cancel/live race = results %v errors %v, want exactly one successful transition", results, errs)
	}
	settled, err := s.GetDeploy(ctx, app.ID, open.ID)
	if err != nil || (settled.Status != DeployCanceled && settled.Status != DeployLive) || settled.FinishedAt == nil {
		t.Fatalf("cancel/live race settled = %+v (err %v), want immutable canceled or live terminal row", settled, err)
	}
}

// assertRegistryCredentials exercises w2/m14's registry_credentials store
// methods against real Postgres: Create/List/Get/GetByHost/Update/Delete, the
// cross-workspace scoping guard (a caller can never fetch/delete another
// workspace's row even by guessing its id), and newest-first host-lookup
// ordering — things that depend on Postgres's WHERE/ORDER BY, not just Go logic.
func assertRegistryCredentials(ctx context.Context, t *testing.T, s *PGStore, ten Tenant) {
	t.Helper()
	other, err := s.CreateTenant(ctx, "other-workspace", PlanPro)
	if err != nil {
		t.Fatalf("create other tenant: %v", err)
	}

	c, err := s.CreateRegistryCredential(ctx, RegistryCredential{WorkspaceID: ten.ID, Name: "GHCR", Host: "ghcr.io", Username: "alice", CreatedBy: "alice@example.com"})
	if err != nil {
		t.Fatalf("create registry credential: %v", err)
	}
	if len(c.ID) < 4 || c.ID[:4] != "rgc-" {
		t.Errorf("id not Render-style: %q", c.ID)
	}
	if c.CreatedAt.IsZero() || c.UpdatedAt.IsZero() {
		t.Errorf("timestamps not set: %+v", c)
	}
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	c2, err := s.CreateRegistryCredential(ctx, RegistryCredential{WorkspaceID: ten.ID, Name: "Docker Hub prod", Host: "docker.io", Username: "bob", CreatedBy: "bob@example.com", ExpiresAt: &expires})
	if err != nil {
		t.Fatalf("create second registry credential: %v", err)
	}
	if c2.Name != "Docker Hub prod" {
		t.Errorf("explicit name not stored: %q", c2.Name)
	}

	bound, err := s.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "registry-bound", Image: "docker.io/acme/private:1",
		RegistryCredentialID: &c2.ID, Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create registry-bound app: %v", err)
	}
	defer func() {
		if err := s.DeleteApp(ctx, bound.ID); err != nil {
			t.Errorf("delete registry-bound app: %v", err)
		}
	}()
	gotBound, err := s.GetApp(ctx, bound.ID)
	if err != nil || gotBound.RegistryCredentialID == nil || *gotBound.RegistryCredentialID != c2.ID {
		t.Fatalf("get registry-bound app = %+v (err %v)", gotBound, err)
	}
	empty := ""
	if _, err := s.SetAppSource(ctx, bound.ID, "", "docker.io/acme/private:2", "main", &empty); err != nil {
		t.Fatalf("clear registry binding: %v", err)
	}
	gotBound, err = s.GetApp(ctx, bound.ID)
	if err != nil || gotBound.RegistryCredentialID == nil || *gotBound.RegistryCredentialID != "" {
		t.Fatalf("explicit empty registry binding did not persist: %+v (err %v)", gotBound, err)
	}

	// A credential may name its registry and no host (w27/m1136).
	hostless, err := s.CreateRegistryCredential(ctx, RegistryCredential{WorkspaceID: ten.ID, Name: "ECR", Registry: "AWS_ECR", Username: "123456789012"})
	if err != nil {
		t.Fatalf("create a credential without a host: %v", err)
	}
	if got, err := s.GetRegistryCredential(ctx, ten.ID, hostless.ID); err != nil || got.Registry != "AWS_ECR" || got.Host != "" {
		t.Fatalf("get a credential without a host = %+v (err %v)", got, err)
	}
	if err := s.DeleteRegistryCredential(ctx, ten.ID, hostless.ID); err != nil {
		t.Fatalf("delete a credential without a host: %v", err)
	}

	list, err := s.ListRegistryCredentials(ctx, ten.ID)
	if err != nil || len(list) != 2 || list[0].ID != c2.ID {
		t.Fatalf("list (want newest first) = %+v (err %v)", list, err)
	}

	got, err := s.GetRegistryCredential(ctx, ten.ID, c.ID)
	if err != nil || got.Host != "ghcr.io" || got.Username != "alice" {
		t.Fatalf("get = %+v (err %v)", got, err)
	}
	gotByID, err := s.GetRegistryCredentialByID(ctx, c.ID)
	if err != nil || gotByID.WorkspaceID != ten.ID {
		t.Fatalf("unscoped binding lookup = %+v (err %v)", gotByID, err)
	}
	if _, err := s.GetRegistryCredentialByID(ctx, "rgc-no-such"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unscoped unknown binding lookup: want ErrNotFound, got %v", err)
	}
	if _, err := s.GetRegistryCredential(ctx, other.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get scoped to the wrong workspace: want ErrNotFound, got %v", err)
	}

	updated, err := s.UpdateRegistryCredential(ctx, ten.ID, c.ID, RegistryCredentialPatch{Name: new("GHCR alice"), Username: new("alice2"), SetExpiresAt: true, ExpiresAt: &expires}, nil)
	if err != nil || updated.Name != "GHCR alice" || updated.Username != "alice2" || updated.ExpiresAt == nil || !updated.ExpiresAt.Equal(expires) {
		t.Fatalf("update = %+v (err %v)", updated, err)
	}

	// The caller's secret write runs before the commit, and its failure rolls
	// the row back, updated_at included: a failed rotation never saves a new
	// username beside the old token.
	writeErr := errors.New("openbao down")
	later := expires.Add(12 * time.Hour)
	if _, err := s.UpdateRegistryCredential(ctx, ten.ID, c.ID, RegistryCredentialPatch{Name: new("ci pull"), Username: new("ci-bot"), SetExpiresAt: true, ExpiresAt: &later}, func(ctx context.Context) error {
		seen, err := s.GetRegistryCredential(ctx, ten.ID, c.ID)
		if err != nil || seen.Username != "alice2" {
			t.Errorf("row seen during the secret write = %+v (err %v), want the committed alice2", seen, err)
		}
		return writeErr
	}); !errors.Is(err, writeErr) {
		t.Fatalf("update with a failing secret write = %v, want %v", err, writeErr)
	}
	if got, err := s.GetRegistryCredential(ctx, ten.ID, c.ID); err != nil || got.Name != updated.Name || got.Username != updated.Username ||
		got.ExpiresAt == nil || !got.ExpiresAt.Equal(*updated.ExpiresAt) || !got.UpdatedAt.Equal(updated.UpdatedAt) {
		t.Fatalf("after a failed secret write = %+v (err %v), want unchanged %+v", got, err, updated)
	}
	wrote := false
	if rotated, err := s.UpdateRegistryCredential(ctx, ten.ID, c.ID, RegistryCredentialPatch{Username: new("alice3")}, func(context.Context) error {
		wrote = true
		return nil
	}); err != nil || !wrote || rotated.Username != "alice3" {
		t.Fatalf("update with a secret write = %+v (wrote %v, err %v)", rotated, wrote, err)
	}

	if err := s.TouchRegistryCredential(ctx, ten.ID, c.ID); err != nil {
		t.Fatalf("touch: %v", err)
	}
	if err := s.TouchRegistryCredential(ctx, other.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("touch scoped to the wrong workspace: want ErrNotFound, got %v", err)
	}

	if err := s.DeleteRegistryCredential(ctx, other.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete scoped to the wrong workspace: want ErrNotFound, got %v", err)
	}
	if err := s.DeleteRegistryCredential(ctx, ten.ID, c.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := s.GetRegistryCredential(ctx, ten.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get after delete: want ErrNotFound, got %v", err)
	}
}

// assertWorkspaceEnvironmentReadsUseTheirIndex (w5/154): a workspace's
// environment reads filtered by tenant_id, which no index covered, so each
// scanned every workspace's environments. The planner, told to avoid a
// sequential scan, now reads them through environments_tenant_id_idx (0145).
func assertWorkspaceEnvironmentReadsUseTheirIndex(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	assertPlansUseIndex(ctx, t, pool, "environments_tenant_id_idx",
		`EXPLAIN SELECT `+environmentColumns+` FROM environments WHERE tenant_id = $1 ORDER BY created_at, id`,
		`EXPLAIN SELECT count(*) FROM environments WHERE tenant_id = $1`,
	)
}

// assertProjectServicesReadUsesItsIndex (w5/155): a page of projects reads its
// services by apps.project_id, which 0146 indexes.
func assertProjectServicesReadUsesItsIndex(ctx context.Context, t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	assertPlansUseIndex(ctx, t, pool, "apps_project_id_idx",
		`EXPLAIN SELECT project_id, id FROM apps WHERE project_id = ANY(ARRAY[$1]) ORDER BY name`,
	)
}

// assertPlansUseIndex asserts that, with sequential scans off, each query
// (bound to one text argument) plans through index. Everything runs in a
// rolled-back transaction.
func assertPlansUseIndex(ctx context.Context, t *testing.T, pool *pgxpool.Pool, index string, queries ...string) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	for _, query := range queries {
		rows, err := tx.Query(ctx, query, "plan")
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if plan := strings.Join(lines, "\n"); !strings.Contains(plan, index) {
			t.Fatalf("%s plans as\n%s\nwant %s", query, plan, index)
		}
	}
}

// assertProjectsEnvironmentsRead (w5/146): one query reads the environments
// of every project asked about, each project's in creation order, and no
// other project's.
func assertProjectsEnvironmentsRead(ctx context.Context, t *testing.T, s *PGStore) {
	t.Helper()
	ten, err := s.CreateTenant(ctx, "projects-environments", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	var projects []Project
	for _, name := range []string{"one", "two", "three"} {
		p, err := s.CreateProject(ctx, ten.ID, name)
		if err != nil {
			t.Fatal(err)
		}
		projects = append(projects, p)
	}
	envs := map[string][]string{}
	for _, placement := range []struct {
		project int
		name    string
	}{{0, "staging"}, {1, "preview"}, {0, "production"}, {2, "unasked"}} {
		e, err := s.CreateEnvironment(ctx, projects[placement.project].ID, ten.ID, placement.name)
		if err != nil {
			t.Fatal(err)
		}
		envs[e.ProjectID] = append(envs[e.ProjectID], e.ID)
	}
	got, err := s.ListEnvironmentsForProjects(ctx, []string{projects[0].ID, projects[1].ID})
	if err != nil {
		t.Fatal(err)
	}
	grouped := map[string][]string{}
	for _, e := range got {
		grouped[e.ProjectID] = append(grouped[e.ProjectID], e.ID)
	}
	if len(got) != 3 || !slices.Equal(grouped[projects[0].ID], envs[projects[0].ID]) || !slices.Equal(grouped[projects[1].ID], envs[projects[1].ID]) {
		t.Fatalf("ListEnvironmentsForProjects = %v, want projects one and two's environments in creation order and not three's", grouped)
	}
}

// assertProjectsAndEnvironments exercises the environments store layer
// (layered on top of w1/m31's projects table) against real Postgres: creating
// an environment under a project, service assignment (which also joins the
// service to the environment's project), reassignment, delete cascades, and
// the defensive project_id+environment_id filter ListEnvironmentServices
// applies against drift from the independent SetProjectServices verb.
func assertProjectsAndEnvironments(ctx context.Context, t *testing.T, s *PGStore, pool *pgxpool.Pool, ten Tenant, app App) {
	t.Helper()
	proj, err := s.CreateProject(ctx, ten.ID, "web-stack")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	env, err := s.CreateEnvironment(ctx, proj.ID, ten.ID, "staging")
	if err != nil {
		t.Fatalf("create environment: %v", err)
	}
	if len(env.ID) != 24 || env.ID[:4] != "env-" {
		t.Errorf("environment id not Render-style: %q", env.ID)
	}
	// w4/m28 no-lockout invariant: empty means deny-all now, so a fresh
	// environment must start explicitly seeded allow-all (0.0.0.0/0 + ::/0)
	// — never an empty list a member would enforce as deny-everything.
	if len(env.IPAllowList) != 2 || env.IPAllowList[0].CIDRBlock != "0.0.0.0/0" || env.IPAllowList[1].CIDRBlock != "::/0" {
		t.Errorf("new environment ip_allow_list = %+v, want the seeded allow-all pair", env.IPAllowList)
	}
	prod, err := s.CreateEnvironment(ctx, proj.ID, ten.ID, "production")
	if err != nil {
		t.Fatalf("create second environment: %v", err)
	}
	if _, err := s.CreateEnvironment(ctx, proj.ID, ten.ID, "staging"); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate environment name: want ErrConflict, got %v", err)
	}

	if list, err := s.ListEnvironments(ctx, proj.ID); err != nil || len(list) != 2 {
		t.Fatalf("ListEnvironments = %+v (err %v), want 2", list, err)
	}

	// Assigning by the public stable id also joins the service to its project.
	// The placement diff (w6/m134) reports the assign: no prior placement, new
	// environment + project.
	moves, err := s.SetEnvironmentServices(ctx, env.ID, proj.ID, ten.ID, []string{app.ID}, nil)
	if err != nil {
		t.Fatalf("set environment services: %v", err)
	}
	if len(moves) != 1 || moves[0].ServiceID != app.ID ||
		moves[0].ProjectFrom != nil || moves[0].EnvironmentFrom != nil ||
		moves[0].ProjectTo == nil || *moves[0].ProjectTo != proj.ID ||
		moves[0].EnvironmentTo == nil || *moves[0].EnvironmentTo != env.ID {
		t.Fatalf("assign placement diff = %+v, want one nil→(%s,%s) change for %s", moves, proj.ID, env.ID, app.ID)
	}
	// Replaying the same membership is a no-op and reports no placement change
	// — the diff is what keeps the service layer from recording a false move.
	if moves, err := s.SetEnvironmentServices(ctx, env.ID, proj.ID, ten.ID, []string{app.ID}, nil); err != nil || len(moves) != 0 {
		t.Fatalf("no-op environment replacement diff = %+v (err %v), want empty", moves, err)
	}
	var gotProjectID *string
	if err := pool.QueryRow(ctx, `SELECT project_id FROM apps WHERE id = $1`, app.ID).Scan(&gotProjectID); err != nil {
		t.Fatal(err)
	}
	if gotProjectID == nil || *gotProjectID != proj.ID {
		t.Errorf("assigning to an environment should also set apps.project_id = %q, got %v", proj.ID, gotProjectID)
	}
	if ids, err := s.ListEnvironmentServices(ctx, env.ID, proj.ID); err != nil || len(ids) != 1 || ids[0] != app.ID {
		t.Fatalf("ListEnvironmentServices(staging) = %+v (err %v), want public id [%s]", ids, err, app.ID)
	}
	if byProject, err := s.ListServicesForProjects(ctx, []string{proj.ID, "prj-unasked"}); err != nil || len(byProject) != 1 || !slices.Equal(byProject[proj.ID], []string{app.ID}) {
		t.Fatalf("ListServicesForProjects = %+v (err %v), want only %s's public id [%s]", byProject, err, proj.ID, app.ID)
	}

	// Legacy name input remains accepted during the stable-id transition. The
	// move between environments reports the before/after pair, project intact.
	moves, err = s.SetEnvironmentServices(ctx, prod.ID, proj.ID, ten.ID, []string{app.Name}, nil)
	if err != nil {
		t.Fatalf("reassign: %v", err)
	}
	if len(moves) != 1 || moves[0].ServiceID != app.ID ||
		moves[0].EnvironmentFrom == nil || *moves[0].EnvironmentFrom != env.ID ||
		moves[0].EnvironmentTo == nil || *moves[0].EnvironmentTo != prod.ID {
		t.Fatalf("reassign placement diff = %+v, want one %s→%s environment change for %s", moves, env.ID, prod.ID, app.ID)
	}
	if ids, err := s.ListEnvironmentServices(ctx, env.ID, proj.ID); err != nil || len(ids) != 0 {
		t.Fatalf("ListEnvironmentServices(staging) after reassign = %+v (err %v), want empty", ids, err)
	}
	if ids, err := s.ListEnvironmentServices(ctx, prod.ID, proj.ID); err != nil || len(ids) != 1 || ids[0] != app.ID {
		t.Fatalf("ListEnvironmentServices(production) = %+v (err %v), want public id [%s]", ids, err, app.ID)
	}

	if env.CreatedAt.IsZero() || !env.UpdatedAt.Equal(env.CreatedAt) {
		t.Fatalf("new environment timestamps: created = %v, updated = %v", env.CreatedAt, env.UpdatedAt)
	}
	if err := s.RenameEnvironment(ctx, env.ID, "staging-v2"); err != nil {
		t.Fatalf("rename environment: %v", err)
	}
	renamed, err := s.GetEnvironment(ctx, env.ID)
	if err != nil || renamed.Name != "staging-v2" || !renamed.UpdatedAt.After(env.UpdatedAt) || !renamed.CreatedAt.Equal(env.CreatedAt) {
		t.Fatalf("get after rename = %+v (err %v), before = %+v", renamed, err, env)
	}

	// The ACL triple round-trips with per-entry descriptions (w4/m24,
	// migration 0034: ip_allow_list is jsonb {cidrBlock, description} entries).
	acl := []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8", Description: "office"}, {CIDRBlock: "192.0.2.0/24"}}
	if err := s.SetEnvironmentACL(ctx, env.ID, "protected", true, acl); err != nil {
		t.Fatalf("SetEnvironmentACL: %v", err)
	}
	if got, err := s.GetEnvironment(ctx, env.ID); err != nil ||
		got.ProtectedStatus != "protected" || !got.NetworkIsolationEnabled || !got.UpdatedAt.After(renamed.UpdatedAt) ||
		len(got.IPAllowList) != 2 || got.IPAllowList[0] != acl[0] || got.IPAllowList[1] != acl[1] {
		t.Fatalf("ACL round-trip = %+v (err %v), want %+v", got.IPAllowList, err, acl)
	}
	if got, err := s.GetEnvironmentProtectedStatus(ctx, env.ID); err != nil || got != "protected" {
		t.Fatalf("GetEnvironmentProtectedStatus(protected) = %q, %v", got, err)
	}
	// The public evm- spelling every view answers with names the same row
	// (w4/m594): read as missing, it made a protected group's REST read
	// reveal its values' refusal instead of omitting them.
	if got, err := s.GetEnvironmentProtectedStatus(ctx, ids.EnvironmentPublicID(env.ID)); err != nil || got != "protected" {
		t.Fatalf("GetEnvironmentProtectedStatus(public id) = %q, %v, want protected", got, err)
	}
	if got, err := s.GetEnvironmentProtectedStatus(ctx, "env-deleted"); err != nil || got != "unprotected" {
		t.Fatalf("GetEnvironmentProtectedStatus(missing) = %q, %v, want unprotected, nil", got, err)
	}
	// Migration 0053 closes the storage seam too: a direct legacy string write
	// is rejected before the strict application decoder can encounter it.
	if _, err := pool.Exec(ctx, `UPDATE environments SET ip_allow_list = '["203.0.113.0/24"]'::jsonb WHERE id = $1`, env.ID); err == nil {
		t.Fatal("environment storage accepted a bare CIDR string")
	}
	if got, err := s.GetEnvironment(ctx, env.ID); err != nil || len(got.IPAllowList) != 2 || got.IPAllowList[0] != acl[0] || got.IPAllowList[1] != acl[1] {
		t.Fatalf("rejected legacy write changed canonical ACL = %+v (err %v)", got.IPAllowList, err)
	}

	// w4/m32/t001: SetProjectServices must NULL environment_id (not just
	// project_id) for a departing row, in the same transaction — leaving a
	// project must not strand a stale apps.environment_id (and the App CR's
	// frozen spec.environmentIPAllowList it implies) behind. app is currently
	// a member of prod (both project_id and environment_id set).
	moves, err = s.SetProjectServices(ctx, proj.ID, ten.ID, nil, nil)
	if err != nil {
		t.Fatalf("SetProjectServices(remove all): %v", err)
	}
	// The unassign reports the departing placement pair going to nil (w6/m134),
	// carrying the app NAME the w4/m32 environment-layer clear list is derived
	// from (the change's EnvironmentFrom≠nil→nil shape IS that cue).
	if len(moves) != 1 || moves[0].ServiceID != app.ID || moves[0].ServiceName != app.Name ||
		moves[0].ProjectFrom == nil || *moves[0].ProjectFrom != proj.ID ||
		moves[0].EnvironmentFrom == nil || *moves[0].EnvironmentFrom != prod.ID ||
		moves[0].ProjectTo != nil || moves[0].EnvironmentTo != nil {
		t.Fatalf("unassign placement diff = %+v, want one (%s,%s)→nil change for %s/%s", moves, proj.ID, prod.ID, app.ID, app.Name)
	}
	var gotEnvID *string
	if err := pool.QueryRow(ctx, `SELECT project_id, environment_id FROM apps WHERE id = $1`, app.ID).Scan(&gotProjectID, &gotEnvID); err != nil {
		t.Fatal(err)
	}
	if gotProjectID != nil || gotEnvID != nil {
		t.Errorf("after departing the project, project_id=%v environment_id=%v, want both NULL", gotProjectID, gotEnvID)
	}
	// Rejoin so the DeleteEnvironment/DeleteProject assertions below (which
	// assume app is a prod member) still hold.
	if _, err := s.SetEnvironmentServices(ctx, prod.ID, proj.ID, ten.ID, []string{app.ID}, nil); err != nil {
		t.Fatalf("rejoin prod: %v", err)
	}
	assertProjectMembershipRefusesOutsideItsEnvironments(ctx, t, s, pool, ten, app, proj.ID, prod.ID)

	// Deleting an environment takes its services out of the environment and
	// out of its project with it: a resource is in a project only through one
	// of its environments (w1/m764).
	if err := s.DeleteEnvironment(ctx, prod.ID); err != nil {
		t.Fatalf("delete environment: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT project_id FROM apps WHERE id = $1`, app.ID).Scan(&gotProjectID); err != nil {
		t.Fatal(err)
	}
	if gotProjectID != nil {
		t.Errorf("deleting the environment should take the service out of its project, got project %v", *gotProjectID)
	}
	if err := s.DeleteEnvironment(ctx, prod.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("re-delete environment: want ErrNotFound, got %v", err)
	}

	// Deleting the project cascades its remaining environment (staging) too.
	if err := s.DeleteProject(ctx, proj.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM environments WHERE project_id = $1`, proj.ID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Errorf("environments not cascaded on project delete: %d rows remain", remaining)
	}
}

// assertProjectMembershipRefusesOutsideItsEnvironments is w1/m764 t002 against
// the real store. w4/m187 moved an incoming App from (source, sourceEnv) to
// (target, NULL); a resource now joins a project only through one of its
// environments, so a project's list that names one in none of them is refused
// before any row changes, whether it comes from another project, from no
// project, or carries a foreign environment. A member in a target environment,
// or already the target's with no environment, is kept as it is, and a replay
// reports no change. app ends back in (sourceProject, sourceEnv) for the
// caller's later assertions.
func assertProjectMembershipRefusesOutsideItsEnvironments(ctx context.Context, t *testing.T, s *PGStore, pool *pgxpool.Pool, ten Tenant, app App, sourceProject, sourceEnv string) {
	t.Helper()
	target, err := s.CreateProject(ctx, ten.ID, "move-target")
	if err != nil {
		t.Fatalf("create target project: %v", err)
	}
	defer func() {
		if err := s.DeleteProject(ctx, target.ID); err != nil {
			t.Errorf("delete target project: %v", err)
		}
	}()
	targetEnv, err := s.CreateEnvironment(ctx, target.ID, ten.ID, "target-env")
	if err != nil {
		t.Fatalf("create target environment: %v", err)
	}
	placement := func() (projectID, environmentID *string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT project_id, environment_id FROM apps WHERE id = $1`, app.ID).Scan(&projectID, &environmentID); err != nil {
			t.Fatal(err)
		}
		return projectID, environmentID
	}

	refused := func(name string) {
		t.Helper()
		var outside *ProjectMemberNeedsEnvironmentError
		moves, err := s.SetProjectServices(ctx, target.ID, ten.ID, []string{name}, nil)
		if !errors.As(err, &outside) || !slices.Equal(outside.IDs, []string{app.ID}) || moves != nil {
			t.Fatalf("SetProjectServices(%s) = %+v, %v; want %s refused", name, moves, err, app.ID)
		}
	}
	refused(app.ID)
	if projectID, environmentID := placement(); projectID == nil || *projectID != sourceProject || environmentID == nil || *environmentID != sourceEnv {
		t.Fatalf("a refused move changed the placement: project=%v environment=%v", projectID, environmentID)
	}
	if ids, err := s.ListServicesForProjects(ctx, []string{target.ID}); err != nil || len(ids) != 0 {
		t.Fatalf("target members after a refused move = %v (err %v), want none", ids, err)
	}
	// One in no project is refused too.
	if _, err := pool.Exec(ctx, `UPDATE apps SET project_id = NULL, environment_id = NULL WHERE id = $1`, app.ID); err != nil {
		t.Fatal(err)
	}
	refused(app.Name)
	if projectID, environmentID := placement(); projectID != nil || environmentID != nil {
		t.Fatalf("a refused move placed an ungrouped service: project=%v environment=%v", projectID, environmentID)
	}
	// One already the target's with no environment is kept as it is.
	if _, err := pool.Exec(ctx, `UPDATE apps SET project_id = $1 WHERE id = $2`, target.ID, app.ID); err != nil {
		t.Fatal(err)
	}
	if moves, err := s.SetProjectServices(ctx, target.ID, ten.ID, []string{app.ID}, nil); err != nil || len(moves) != 0 {
		t.Fatalf("project-only member replay diff = %+v (err %v), want empty", moves, err)
	}

	// A retained member already in a target environment is compatible: the
	// same membership replacement keeps it there and reports no move.
	if _, err := s.SetEnvironmentServices(ctx, targetEnv.ID, target.ID, ten.ID, []string{app.ID}, nil); err != nil {
		t.Fatalf("assign target environment: %v", err)
	}
	if moves, err := s.SetProjectServices(ctx, target.ID, ten.ID, []string{app.Name}, nil); err != nil || len(moves) != 0 {
		t.Fatalf("retained member replacement diff = %+v (err %v), want empty", moves, err)
	}
	if projectID, environmentID := placement(); projectID == nil || *projectID != target.ID || environmentID == nil || *environmentID != targetEnv.ID {
		t.Fatalf("retained member placement project=%v environment=%v, want (%s,%s)", projectID, environmentID, target.ID, targetEnv.ID)
	}

	// Drift (the pre-w4/m187 writer's (target, sourceEnv) row) is in none of
	// the target's environments either: named, it is refused and left as is.
	if _, err := pool.Exec(ctx, `UPDATE apps SET project_id = $1, environment_id = $2 WHERE id = $3`, target.ID, sourceEnv, app.ID); err != nil {
		t.Fatal(err)
	}
	refused(app.ID)
	if projectID, environmentID := placement(); projectID == nil || *projectID != target.ID || environmentID == nil || *environmentID != sourceEnv {
		t.Fatalf("a refused write changed drift: project=%v environment=%v", projectID, environmentID)
	}

	if _, err := s.SetEnvironmentServices(ctx, sourceEnv, sourceProject, ten.ID, []string{app.ID}, nil); err != nil {
		t.Fatalf("restore source placement: %v", err)
	}
}

// assertDeployLifecycle exercises w2/m5's deploy history against real
// Postgres: CreateApp already opened deploy #1 (trigger "create") in the same
// transaction as the app row; ListOpenDeploys/CloseDeploy are the
// reconciler's write-back seam; CreateDeploy is the trigger verb's seam. Ordering
// (newest-first) and the ErrNotFound cross-app scope guard are asserted here
// because they depend on Postgres's ORDER BY / WHERE, not just Go logic.
func assertDeployLifecycle(ctx context.Context, t *testing.T, s *PGStore, app App) {
	t.Helper()
	deploys, err := s.ListDeploys(ctx, app.ID, DeployFilter{})
	if err != nil {
		t.Fatalf("list deploys: %v", err)
	}
	if len(deploys) != 1 || deploys[0].Trigger != "create" || deploys[0].Status != DeployCreated {
		t.Fatalf("deploy #1 (from CreateApp) = %+v", deploys)
	}
	if deploys[0].TriggeredBy != "" {
		t.Fatalf("create-app deploy triggeredBy = %q, want empty (no request identity)", deploys[0].TriggeredBy)
	}
	first := deploys[0]

	open, ok, err := openDeployFor(ctx, s, app.ID)
	if err != nil || !ok || open.ID != first.ID {
		t.Fatalf("open deploy = %+v ok=%v (err %v)", open, ok, err)
	}

	if won, err := s.CloseDeploy(ctx, first.ID, DeployLive, "img:resolved"); err != nil || !won {
		t.Fatalf("close deploy: won=%v err=%v", won, err)
	}
	// Idempotent: a deploy that's already terminal doesn't get re-closed with a
	// different status, and CAS reports it lost the race.
	if won, err := s.CloseDeploy(ctx, first.ID, DeployUpdateFailed, ""); err != nil || won {
		t.Fatalf("re-close deploy: won=%v err=%v, want won=false", won, err)
	}
	closed, err := s.GetDeploy(ctx, app.ID, first.ID)
	if err != nil || closed.Status != DeployLive || closed.FinishedAt == nil || closed.ResolvedImage != "img:resolved" {
		t.Fatalf("closed deploy = %+v (err %v), want status live with finished_at + resolved_image set", closed, err)
	}
	if _, ok, err := openDeployFor(ctx, s, app.ID); err != nil || ok {
		t.Fatalf("open deploy after close: ok=%v (err %v), want none open", ok, err)
	}

	second, err := s.CreateDeploy(ctx, app.ID, "api", app.Image, 2, CommitInfo{Hash: "abc1234def", Message: "fix: header"}, "user-deployer")
	if err != nil || second.Status != DeployCreated {
		t.Fatalf("trigger deploy: %+v (err %v)", second, err)
	}
	if second.TriggeredBy != "user-deployer" {
		t.Fatalf("create deploy triggeredBy = %q, want user-deployer", second.TriggeredBy)
	}
	// Commit metadata round-trips through the real columns (w9/001) — `commit`
	// is an unreserved SQL keyword, so this also proves the unquoted column
	// name survives real Postgres.
	if got, err := s.GetDeploy(ctx, app.ID, second.ID); err != nil || got.Commit != "abc1234def" || got.CommitMessage != "fix: header" || got.TriggeredBy != "user-deployer" {
		t.Fatalf("commit/triggeredBy round-trip = %+v (err %v), want hash+message+triggeredBy back", got, err)
	}
	if prior, err := s.LatestDeployCommit(ctx, app.ID); err != nil || prior.Hash != "abc1234def" || prior.Message != "fix: header" {
		t.Fatalf("LatestDeployCommit = %+v (err %v), want the newest non-empty commit", prior, err)
	}
	deploys, err = s.ListDeploys(ctx, app.ID, DeployFilter{})
	if err != nil || len(deploys) != 2 || deploys[0].ID != second.ID {
		t.Fatalf("list after trigger (want newest first) = %+v (err %v)", deploys, err)
	}

	// DeployFilter against real Postgres (w2/m31) — the additive WHERE/LIMIT
	// building and the keyset subquery are SQL, so they're asserted here, not
	// just against the Go fakes. The deeper multi-page walk lives in
	// deploys_test.go's memStore tests; the two rows on hand (second = open,
	// newer; first = live, older) cover each clause's direction.
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{Statuses: []string{DeployLive}}); err != nil || len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("status filter = %+v (err %v), want [%s]", got, err, first.ID)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{Limit: 1}); err != nil || len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("limit 1 = %+v (err %v), want the newest [%s]", got, err, second.ID)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{Cursor: second.ID}); err != nil || len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("cursor after newest = %+v (err %v), want [%s]", got, err, first.ID)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{Cursor: first.ID}); err != nil || len(got) != 0 {
		t.Fatalf("cursor after oldest = %+v (err %v), want the empty end-of-history page", got, err)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{Cursor: "dep-doesnotexist00000"}); err != nil || len(got) != 0 {
		t.Fatalf("unknown cursor = %+v (err %v), want an empty page, never the unfiltered list", got, err)
	}
	// createdBefore/createdAfter are exclusive: second's own instant bounds out
	// second itself in both directions.
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{CreatedBefore: second.CreatedAt}); err != nil || len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("createdBefore = %+v (err %v), want [%s]", got, err, first.ID)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{CreatedAfter: first.CreatedAt}); err != nil || len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("createdAfter = %+v (err %v), want [%s]", got, err, second.ID)
	}

	if _, err := s.GetDeploy(ctx, "srv-doesnotexist00000", second.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("get deploy scoped to the wrong app: want ErrNotFound, got %v", err)
	}

	// Reaching live atomically deactivates the prior live deploy and advances
	// both rows' transition timestamps. The prior finished_at remains the time
	// it originally reached live; deactivation is represented by updated_at.
	// The live close stores the digest it ran beside resolved_image (w8/m122).
	secondSHA := "sha256:" + strings.Repeat("b", 64)
	if won, err := s.TransitionDeploy(ctx, second.ID, DeployLive, RanImage{Ref: "img:second", SHA: secondSHA}, "", "", "", nil); err != nil || !won {
		t.Fatalf("close second live: won=%v err=%v", won, err)
	}
	prior, err := s.GetDeploy(ctx, app.ID, first.ID)
	if err != nil || prior.Status != DeployDeactivated || prior.FinishedAt == nil || !prior.FinishedAt.Equal(*closed.FinishedAt) || !prior.UpdatedAt.After(closed.UpdatedAt) {
		t.Fatalf("prior deploy after second live = %+v (err %v), want deactivated with original finished_at and newer updated_at", prior, err)
	}
	current, err := s.GetDeploy(ctx, app.ID, second.ID)
	// A deploy closed straight to live was never observed executing, so its
	// start stays unknown rather than equal to the live observation (w4/m156).
	if err != nil || current.Status != DeployLive || current.StartedAt != nil || current.FinishedAt == nil || !current.UpdatedAt.After(second.UpdatedAt) {
		t.Fatalf("current deploy = %+v (err %v), want live with an unknown start and transition timestamps", current, err)
	}
	if current.ResolvedImage != "img:second" || current.ImageSHA != secondSHA || prior.ImageSHA != "" {
		t.Fatalf("ran images = current %q@%q, prior sha %q; want the second row's own digest and none on the first", current.ResolvedImage, current.ImageSHA, prior.ImageSHA)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{UpdatedAfter: second.UpdatedAt}); err != nil || len(got) != 2 {
		t.Fatalf("updatedAfter = %+v (err %v), want both rows changed by the live/deactivate transaction", got, err)
	}
	if got, err := s.ListDeploys(ctx, app.ID, DeployFilter{FinishedAfter: second.CreatedAt}); err != nil || len(got) != 1 || got[0].ID != second.ID {
		t.Fatalf("finishedAfter = %+v (err %v), want only the second deploy", got, err)
	}

	// Image-pull failure is journaled in the SAME transaction as the terminal
	// deploy edge. Exercise it on an isolated App so the service-feed assertions
	// below retain their original two-deploy fixture.
	failureApp, err := s.CreateApp(ctx, App{
		TenantID: app.TenantID, Name: "image-pull-failure", Image: "registry.example/missing:v1",
		Branch: "main", Port: 8080, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create image-pull fixture: %v", err)
	}
	defer func() {
		if err := s.DeleteApp(ctx, failureApp.ID); err != nil {
			t.Errorf("delete image-pull fixture: %v", err)
		}
	}()
	failureDeploys, err := s.ListDeploys(ctx, failureApp.ID, DeployFilter{})
	if err != nil || len(failureDeploys) != 1 {
		t.Fatalf("image-pull deploy fixture = %+v (err %v)", failureDeploys, err)
	}
	failedDeploy := failureDeploys[0]
	if won, err := s.TransitionDeploy(ctx, failedDeploy.ID, DeployUpdateFailed, RanImage{}, "bounded operator diagnosis", EventReasonImagePullBackoff, "", nil); err != nil || !won {
		t.Fatalf("image-pull transition = (%v, %v)", won, err)
	}
	failureEvents, err := s.ListServiceEvents(ctx, failureApp.ID, failureApp.TenantID, ServiceEventFilter{
		FactTypes: []string{string(EventFactImagePullFailed)},
	})
	if err != nil || len(failureEvents) != 1 {
		t.Fatalf("image-pull facts = %+v (err %v), want exactly one", failureEvents, err)
	}
	failureFact := failureEvents[0]
	if failureFact.DeployID != failedDeploy.ID || failureFact.Image != failureApp.Image || failureFact.ReasonCode != EventReasonImagePullBackoff {
		t.Fatalf("image-pull fact = %+v, want deploy/image/bounded reason", failureFact)
	}
	// The fact keeps the deploy's failure reason as its cause (w4/m669), on
	// the list and by id.
	if failureFact.ImagePullMessage != "bounded operator diagnosis" {
		t.Fatalf("image-pull fact message = %q, want the deploy's failure reason", failureFact.ImagePullMessage)
	}
	if byID, err := s.GetServiceEvent(ctx, failureApp.TenantID, ids.Derive(ids.Event, failureFact.Key)); err != nil || byID.Event.ImagePullMessage != "bounded operator diagnosis" {
		t.Fatalf("image-pull fact by id = %+v (err %v), want its cause", byID.Event, err)
	}
	if won, err := s.TransitionDeploy(ctx, failedDeploy.ID, DeployUpdateFailed, RanImage{}, "retry", EventReasonImagePullBackoff, "", nil); err != nil || won {
		t.Fatalf("image-pull retry = (%v, %v), want terminal no-op", won, err)
	}
}

// assertAuditEvents exercises w4/m10's audit_events store methods against real
// Postgres: Record (the core.AuditSink write side, *PGStore satisfies it
// directly), newest-first ordering, the since/until/cursor filters, and
// PurgeAuditEvents' retention delete — all things that depend on Postgres's
// ORDER BY/keyset comparison, not just Go logic.
func assertAuditEvents(ctx context.Context, t *testing.T, s *PGStore, ten Tenant) {
	t.Helper()
	base := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	var recorded []AuditRow
	for i, outcome := range []core.AuditOutcome{core.AuditAllowed, core.AuditDenied, core.AuditAllowed} {
		ev := core.AuditEvent{
			Caller: "user-x", CallerMethod: "session",
			Verb:     "apps.Suspend",
			Resource: "workspace:" + ten.ID,
			Outcome:  outcome,
			At:       base.Add(time.Duration(i) * time.Minute),
		}
		if i == 2 {
			disabled := false
			ev.Verb = "apps.SetMaintenanceMode"
			ev.MaintenanceModeTo = &disabled
		}
		if err := s.Record(ctx, ev); err != nil {
			t.Fatalf("record audit event %d: %v", i, err)
		}
	}
	// A second workspace's event must never leak into ten's list.
	if err := s.Record(ctx, core.AuditEvent{Caller: "other", Verb: "apps.Suspend", Resource: "workspace:tea-other0000000", Outcome: core.AuditAllowed, At: base}); err != nil {
		t.Fatalf("record audit event for other workspace: %v", err)
	}

	all, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{})
	if err != nil {
		t.Fatalf("list audit events: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("list audit events = %d rows, want 3 (scoped to %s)", len(all), ten.ID)
	}
	// Newest first.
	if all[0].At.Before(all[1].At) || all[1].At.Before(all[2].At) {
		t.Fatalf("list audit events not newest-first: %+v", all)
	}
	if all[0].Outcome != string(core.AuditAllowed) || all[0].Verb != "apps.SetMaintenanceMode" || all[0].Caller != "user-x" ||
		all[0].MaintenanceModeTo == nil || *all[0].MaintenanceModeTo {
		t.Errorf("newest row = %+v", all[0])
	}
	if all[0].Relation != "" || all[0].OAuthClientID != "" || all[0].OAuthAudience != "" || len(all[0].OAuthScopes) != 0 {
		t.Errorf("session row leaked oauth provenance: %+v", all[0])
	}
	recorded = all

	// Cursor resumes strictly after the given row — page size 1 from the
	// newest should walk the same three rows in the same order.
	page, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{Limit: 1})
	if err != nil || len(page) != 1 || page[0].ID != recorded[0].ID {
		t.Fatalf("first page = %+v (err %v), want [%s]", page, err, recorded[0].ID)
	}
	page2, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{Limit: 1, Cursor: page[0].ID})
	if err != nil || len(page2) != 1 || page2[0].ID != recorded[1].ID {
		t.Fatalf("second page = %+v (err %v), want [%s]", page2, err, recorded[1].ID)
	}

	// since/until bound At inclusively — the middle event only.
	windowed, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{Since: base.Add(time.Minute), Until: base.Add(time.Minute)})
	if err != nil || len(windowed) != 1 || windowed[0].Outcome != string(core.AuditDenied) {
		t.Fatalf("windowed list = %+v (err %v), want the single denied event", windowed, err)
	}

	// OldestFirst (Render's direction=forward, w4/013) is the exact mirror:
	// ASC total order, cursor resumes strictly NEWER than the cursor row.
	forward, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{OldestFirst: true})
	if err != nil || len(forward) != 3 {
		t.Fatalf("oldest-first list = %+v (err %v), want 3 rows", forward, err)
	}
	for i := range forward {
		if forward[i].ID != recorded[len(recorded)-1-i].ID {
			t.Fatalf("oldest-first order = %+v, want the newest-first list reversed (%+v)", forward, recorded)
		}
	}
	fwdPage2, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{OldestFirst: true, Limit: 1, Cursor: forward[0].ID})
	if err != nil || len(fwdPage2) != 1 || fwdPage2[0].ID != forward[1].ID {
		t.Fatalf("oldest-first second page = %+v (err %v), want [%s]", fwdPage2, err, forward[1].ID)
	}

	// An unknown cursor yields an empty page, not an error or the unfiltered list.
	if junk, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{Cursor: "aud-doesnotexist00000"}); err != nil || len(junk) != 0 {
		t.Fatalf("unknown cursor = %+v (err %v), want an empty page", junk, err)
	}

	// Retention is a global sweep, not workspace-scoped: purging everything
	// before base+2m removes ten's two oldest events AND the other
	// workspace's single (older) event — 3 rows total — leaving only ten's
	// newest event standing.
	purged, err := s.PurgeAuditEvents(ctx, base.Add(2*time.Minute))
	if err != nil {
		t.Fatalf("purge audit events: %v", err)
	}
	if purged != 3 {
		t.Fatalf("purged = %d, want 3 (ten's 2 oldest + the other workspace's 1 event)", purged)
	}
	remaining, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{})
	if err != nil || len(remaining) != 1 || remaining[0].ID != recorded[0].ID {
		t.Fatalf("remaining after purge = %+v (err %v), want [%s] (the newest event, at+2m, not < the purge boundary)", remaining, err, recorded[0].ID)
	}

	oauthEv := core.AuditEvent{
		Caller: "user-x", CallerMethod: "oauth2",
		Verb: "apps.Suspend", Resource: "workspace:" + ten.ID,
		Outcome: core.AuditDenied, At: base.Add(4 * time.Minute),
		Relation: core.RelCanOperate, OAuthClientID: "dcr-client",
		OAuthAudience: "https://api.bex.co/mcp", OAuthScopes: []string{core.ScopeRead},
	}
	if err := s.Record(ctx, oauthEv); err != nil {
		t.Fatalf("record oauth audit event: %v", err)
	}
	oauthRows, err := s.ListAuditEvents(ctx, ten.ID, AuditFilter{Limit: 1})
	if err != nil || len(oauthRows) != 1 {
		t.Fatalf("list oauth audit: %+v err=%v", oauthRows, err)
	}
	got := oauthRows[0]
	if got.Relation != core.RelCanOperate || got.OAuthClientID != "dcr-client" || got.OAuthAudience != "https://api.bex.co/mcp" ||
		len(got.OAuthScopes) != 1 || got.OAuthScopes[0] != core.ScopeRead {
		t.Errorf("oauth provenance = %+v", got)
	}
	bad := oauthEv
	bad.OAuthScopes = []string{"not-a-scope"}
	if err := s.Record(ctx, bad); err == nil {
		t.Error("non-canonical oauth scope must fail the CHECK")
	}
}

// assertServiceEvents exercises w3/m7's composed feed against real Postgres —
// the parts that are Postgres's job, not Go's: the UNION ALL of two key spaces,
// the (at DESC, key DESC) total order across them, and the keyset cursor's
// stability when a row is inserted between two pages.
//
// It runs after assertDeployLifecycle, so `app` already has the two deploys that
// function left behind: #1 deactivated and #2 live. Both have a started and an
// ended event — four deploy events total.
func assertServiceEvents(ctx context.Context, t *testing.T, s *PGStore, ten Tenant, app App) {
	t.Helper()
	target := core.ServiceTarget(app.Name)
	verbs := []string{"apps.Suspend", "apps.Scale"}
	phases := []string{EventPhaseStarted, EventPhaseEnded}

	deploys, err := s.ListDeploys(ctx, app.ID, DeployFilter{})
	if err != nil || len(deploys) != 2 {
		t.Fatalf("precondition: deploys = %+v (err %v), want 2", deploys, err)
	}
	// Anchor the audit rows AFTER the deploy rows (whose timestamps are Postgres's
	// now()), so the expected newest-first order is known exactly. A deploy's
	// ended row carries when it finished, seconds after it was created on a busy
	// machine.
	base := deploys[0].CreatedAt
	for _, d := range deploys {
		if d.FinishedAt != nil && d.FinishedAt.After(base) {
			base = *d.FinishedAt
		}
	}
	base = base.Add(time.Second)

	record := func(at time.Time, verb, workspace, tgt string, outcome core.AuditOutcome) {
		t.Helper()
		if err := s.Record(ctx, core.AuditEvent{
			Caller: "user-x", CallerMethod: "session",
			Verb: verb, Resource: core.WorkspaceObject(workspace), Target: tgt, Outcome: outcome, At: at,
		}); err != nil {
			t.Fatalf("record %s: %v", verb, err)
		}
	}
	record(base, "apps.Suspend", ten.ID, target, core.AuditAllowed)
	record(base.Add(time.Second), "apps.Scale", ten.ID, target, core.AuditAllowed)
	// The three rows that must NOT reach the feed:
	//   denied      — an attempt is audit-log material, not something that happened.
	//   cross-tenant— a stranger's authorize passed against THEIR workspace before
	//                 GetApp rejected them; the row exists, but not in this feed.
	//   unmapped    — a verb the events vocabulary does not name (internal/events).
	record(base.Add(2*time.Second), "apps.Suspend", ten.ID, target, core.AuditDenied)
	record(base.Add(3*time.Second), "apps.Suspend", "tea-stranger00000000", target, core.AuditAllowed)
	record(base.Add(4*time.Second), "apps.Create", ten.ID, target, core.AuditAllowed)
	unrelatedTarget := core.ServiceTarget("shared-public-name")
	record(base.Add(5*time.Second), "apps.Suspend", core.DefaultTenant, unrelatedTarget, core.AuditAllowed)
	record(base.Add(6*time.Second), "apps.Suspend", ten.ID, unrelatedTarget, core.AuditAllowed)
	fact := ServiceEventFact{
		SourceKey: "git:delivery-1:" + app.ID + ":ignored", AppID: app.ID,
		Type: EventFactCommitIgnored, At: base.Add(500 * time.Millisecond),
		ReasonCode: EventReasonBuildFilter, CommitID: "abc123",
	}
	if inserted, err := s.InsertServiceEventFact(ctx, fact); err != nil || !inserted {
		t.Fatalf("insert event fact: %v", err)
	}
	if inserted, err := s.InsertServiceEventFact(ctx, fact); err != nil || inserted {
		t.Fatalf("retry event fact = (%v, %v), want idempotent no-op", inserted, err)
	}
	// A lifecycle-step fact carries its outcome in the checked status column
	// (w7/m66) — insert one and read it back to prove the column round-trips.
	// Filtered reads below all scope to commit_ignored/verbs/phases, so this
	// extra fact never perturbs their counts.
	buildFact := ServiceEventFact{
		SourceKey: "deploy:dep-1:build_ended", AppID: app.ID,
		Type: EventFactBuildEnded, At: base.Add(700 * time.Millisecond),
		DeployID: "dep-1", Status: EventStatusFailed,
	}
	if inserted, err := s.InsertServiceEventFact(ctx, buildFact); err != nil || !inserted {
		t.Fatalf("insert build_ended fact: %v", err)
	}
	// w4/m110 t004: the deploy-log narrator asks which deploys actually built,
	// so it cannot tell a build story for a reuse rollout. Only build_started
	// answers it — dep-1 above has a build_ended but never started here, and
	// commit_ignored/cron facts must not leak in.
	startedFact := ServiceEventFact{
		SourceKey: "deploy:dep-2:build_started", AppID: app.ID,
		Type: EventFactBuildStarted, At: base.Add(710 * time.Millisecond), DeployID: "dep-2",
	}
	if inserted, err := s.InsertServiceEventFact(ctx, startedFact); err != nil || !inserted {
		t.Fatalf("insert build_started fact: %v", err)
	}
	builtIDs, err := s.BuiltDeployIDs(ctx, app.ID, 100)
	if err != nil {
		t.Fatalf("BuiltDeployIDs: %v", err)
	}
	if !builtIDs["dep-2"] || builtIDs["dep-1"] || len(builtIDs) != 1 {
		t.Fatalf("BuiltDeployIDs = %v, want exactly {dep-2} (build_ended alone is not a build start)", builtIDs)
	}
	if other, err := s.BuiltDeployIDs(ctx, "app-nobody", 100); err != nil || len(other) != 0 {
		t.Fatalf("BuiltDeployIDs for another app = (%v, %v), want an empty set", other, err)
	}
	cronFacts := []ServiceEventFact{
		{SourceKey: "cron:" + app.ID + ":run-1:started", AppID: app.ID, Type: EventFactCronRunStarted, At: base.Add(800 * time.Millisecond)},
		{SourceKey: "cron:" + app.ID + ":run-1:ended", AppID: app.ID, Type: EventFactCronRunEnded, At: base.Add(900 * time.Millisecond), Status: EventStatusSucceeded},
	}
	if err := s.InsertServiceEventFacts(ctx, cronFacts); err != nil {
		t.Fatalf("batch insert cron facts: %v", err)
	}
	if err := s.InsertServiceEventFacts(ctx, cronFacts); err != nil {
		t.Fatalf("batch replay cron facts: %v", err)
	}
	var cronFactCount int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM service_event_facts WHERE source_key = ANY($1)`,
		[]string{cronFacts[0].SourceKey, cronFacts[1].SourceKey}).Scan(&cronFactCount); err != nil || cronFactCount != 2 {
		t.Fatalf("batched cron fact count = %d (err %v), want exactly 2 after replay", cronFactCount, err)
	}
	// w4/259: run-1's start predates the start-time run id (blank run_id) and is
	// insert-once, so the feed key is what carries the association; run-3's
	// start stores its id and round-trips it.
	run3Start := ServiceEventFact{
		SourceKey: "cron:" + app.ID + ":run-3:started", AppID: app.ID, Type: EventFactCronRunStarted,
		At: base.Add(960 * time.Millisecond), RunID: ids.Derive(ids.CronRun, "run-3"),
	}
	if inserted, err := s.InsertServiceEventFact(ctx, run3Start); err != nil || !inserted {
		t.Fatalf("insert cron start with run id: %v", err)
	}
	cronStarted, err := s.ListServiceEvents(ctx, app.ID, ten.ID,
		ServiceEventFilter{FactTypes: []string{string(EventFactCronRunStarted)}})
	if err != nil || len(cronStarted) != 2 {
		t.Fatalf("cron_job_run_started feed = %+v (err %v), want run-3 and run-1", cronStarted, err)
	}
	if got := cronStarted[0]; got.FactRunID != run3Start.RunID {
		t.Fatalf("run-3 start row = %+v, want stored run id %s", got, run3Start.RunID)
	}
	legacy := cronStarted[1]
	if name, ok := CronRunNameFromStartedKey(legacy.Key); legacy.FactRunID != "" || !ok || name != "run-1" {
		t.Fatalf("pre-fix start row = %+v (key name %q %v), want a blank run id and a key naming run-1", legacy, name, ok)
	}
	legacyLookup, err := s.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, legacy.Key))
	if err != nil || legacyLookup.Event.Key != legacy.Key {
		t.Fatalf("pre-fix start lookup = %+v (err %v), want the same row key", legacyLookup.Event, err)
	}
	// w4/m114: a failed run's ended fact carries why it failed, its exit status
	// and its public run id through both the feed and the by-id lookup.
	failedRun := ServiceEventFact{
		SourceKey: "cron:" + app.ID + ":run-2:ended", AppID: app.ID, Type: EventFactCronRunEnded,
		At: base.Add(950 * time.Millisecond), Status: EventStatusFailed,
		ReasonCode: EventReasonNonZeroExit, ExitCode: new(int32(3)), RunID: "crr-run2",
	}
	if inserted, err := s.InsertServiceEventFact(ctx, failedRun); err != nil || !inserted {
		t.Fatalf("insert failed cron run fact: %v", err)
	}
	cronEnded, err := s.ListServiceEvents(ctx, app.ID, ten.ID,
		ServiceEventFilter{FactTypes: []string{string(EventFactCronRunEnded)}})
	if err != nil || len(cronEnded) != 2 {
		t.Fatalf("cron_job_run_ended feed = %+v (err %v), want run-1 and run-2", cronEnded, err)
	}
	failedRow := cronEnded[0]
	if failedRow.FactStatus != EventStatusFailed || failedRow.ReasonCode != EventReasonNonZeroExit ||
		failedRow.FactExitCode == nil || *failedRow.FactExitCode != 3 || failedRow.FactRunID != "crr-run2" {
		t.Fatalf("failed cron run row = %+v, want failed non_zero_exit 3 crr-run2", failedRow)
	}
	if cronEnded[1].FactExitCode != nil || cronEnded[1].ReasonCode != "" {
		t.Fatalf("successful cron run row = %+v, want no exit code or reason", cronEnded[1])
	}
	failedLookup, err := s.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, failedRow.Key))
	if err != nil || failedLookup.Event.FactExitCode == nil || *failedLookup.Event.FactExitCode != 3 ||
		failedLookup.Event.FactRunID != "crr-run2" || failedLookup.Event.ReasonCode != EventReasonNonZeroExit {
		t.Fatalf("failed cron run lookup = %+v (err %v), want the same reason, exit code and run id", failedLookup.Event, err)
	}
	buildOnly, err := s.ListServiceEvents(ctx, app.ID, ten.ID,
		ServiceEventFilter{FactTypes: []string{string(EventFactBuildEnded)}})
	if err != nil || len(buildOnly) != 1 || buildOnly[0].FactStatus != EventStatusFailed {
		t.Fatalf("build_ended round-trip = %+v (err %v), want status=failed", buildOnly, err)
	}
	factTypes := []string{string(EventFactCommitIgnored)}

	all, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{Verbs: verbs, Phases: phases, FactTypes: factTypes})
	if err != nil {
		t.Fatalf("list service events: %v", err)
	}
	if len(all) != 7 {
		t.Fatalf("feed = %d events, want 7 (4 deploy + 2 audit + 1 fact; denied/cross-tenant/unmapped excluded)\n%+v", len(all), all)
	}
	// Every source row the bounded list can return resolves directly through the
	// owner/event primary key, while the same opaque id in another workspace is
	// indistinguishable from an absent event.
	for _, event := range all {
		eventID := ids.Derive(ids.Event, event.Key)
		lookup, lookupErr := s.GetServiceEvent(ctx, ten.ID, eventID)
		if lookupErr != nil {
			t.Fatalf("get indexed event %s: %v", event.Key, lookupErr)
		}
		if lookup.Event.Key != event.Key || lookup.Event.Source != event.Source || lookup.Event.Phase != event.Phase ||
			lookup.ServiceID != app.ID {
			t.Errorf("indexed lookup for %s = %+v, want source row %+v and service identity", event.Key, lookup, event)
		}
		if _, foreignErr := s.GetServiceEvent(ctx, "tea-foreign00000000", eventID); !errors.Is(foreignErr, ErrNotFound) {
			t.Errorf("foreign lookup for %s = %v, want ErrNotFound", event.Key, foreignErr)
		}
	}
	// Newest first, and the order is TOTAL: every adjacent pair is strictly
	// ordered by (at, key), never merely equal — which is what makes the cursor
	// below resumable.
	for i := 1; i < len(all); i++ {
		prev, cur := all[i-1], all[i]
		if prev.At.Before(cur.At) || (prev.At.Equal(cur.At) && prev.Key <= cur.Key) {
			t.Fatalf("feed not in strict (at DESC, key DESC) order at %d: %+v then %+v", i, prev, cur)
		}
	}
	if all[0].Verb != "apps.Scale" || all[1].FactType != string(EventFactCommitIgnored) || all[2].Verb != "apps.Suspend" {
		t.Errorf("three newest = %+v, %+v, %+v; want scale, commit fact, suspend", all[0], all[1], all[2])
	}
	if all[0].Source != EventSourceAudit || all[0].Caller != "user-x" {
		t.Errorf("audit event = %+v, want source=audit caller=user-x", all[0])
	}
	// Both terminal deploys project their start and end transitions, including
	// the prior deploy's later deactivation.
	seenPhases := map[string]int{}
	for _, e := range all {
		if e.Source == EventSourceDeploy {
			seenPhases[e.Phase]++
		}
	}
	if seenPhases[EventPhaseStarted] != 2 || seenPhases[EventPhaseEnded] != 2 {
		t.Errorf("deploy phases = %v, want 2 started + 2 ended (deactivated and live)", seenPhases)
	}
	unrelated, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
		Since: base.Add(5 * time.Second), Verbs: []string{"apps.Suspend"},
	})
	if err != nil || len(unrelated) != 0 {
		t.Fatalf("unrelated name events = %+v (err %v), want none", unrelated, err)
	}

	// Keyset paging: walk the feed 2 at a time and reassemble it exactly. Between
	// page 1 and page 2 a NEWER event lands — the page-2 cursor must not notice
	// (an OFFSET would have shifted and re-served a row here).
	page1, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{Verbs: verbs, Phases: phases, FactTypes: factTypes, Limit: 2})
	if err != nil || len(page1) != 2 {
		t.Fatalf("page 1 = %+v (err %v), want 2", page1, err)
	}
	record(base.Add(time.Minute), "apps.Suspend", ten.ID, target, core.AuditAllowed) // concurrent insert, newest
	after := page1[len(page1)-1]

	var walked []ServiceEventRow
	walked = append(walked, page1...)
	for {
		page, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
			Verbs: verbs, Phases: phases, FactTypes: factTypes, Limit: 2, AfterAt: after.At, AfterKey: after.Key,
		})
		if err != nil {
			t.Fatalf("page after %s: %v", after.Key, err)
		}
		if len(page) == 0 {
			break
		}
		walked = append(walked, page...)
		after = page[len(page)-1]
	}
	if len(walked) != len(all) {
		t.Fatalf("paged walk = %d events, want the original %d (a row inserted mid-walk must not duplicate or drop one)", len(walked), len(all))
	}
	seen := map[string]bool{}
	for i, e := range walked {
		if seen[e.Key] {
			t.Fatalf("paged walk repeated %s", e.Key)
		}
		seen[e.Key] = true
		if e.Key != all[i].Key {
			t.Fatalf("paged walk diverged at %d: %s, want %s", i, e.Key, all[i].Key)
		}
	}

	// The window bounds `at` inclusively — two audit events plus the interleaved fact.
	windowed, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
		Verbs: verbs, Phases: phases, FactTypes: factTypes, Since: base, Until: base.Add(time.Second),
	})
	if err != nil || len(windowed) != 3 {
		t.Fatalf("windowed feed = %+v (err %v), want 2 audit events + 1 fact", windowed, err)
	}

	// The type filter is a PUSH-DOWN: narrowing to one kind of event must bound the
	// SQL page, not the Go result. With limit=2 and only the deploy phases asked
	// for, both rows must come back deploy rows — a Go-side filter after the LIMIT
	// would have spent the page on the two newest (audit) rows and returned an empty
	// one, which a cursor client reads as the end of the feed.
	deploysOnly, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{
		Verbs: nil, Phases: []string{EventPhaseStarted}, Limit: 2,
	})
	if err != nil || len(deploysOnly) != 2 {
		t.Fatalf("type-filtered page = %+v (err %v), want 2 FULL rows", deploysOnly, err)
	}
	for _, e := range deploysOnly {
		if e.Source != EventSourceDeploy || e.Phase != EventPhaseStarted {
			t.Errorf("type-filtered page leaked %+v — the filter must run in SQL, before the LIMIT", e)
		}
	}
	// w4/072: the API-triggered deploy (assertDeployLifecycle) carries its
	// opener; the CreateApp first deploy stays unattributed.
	byID := map[string]Deploy{}
	for _, d := range deploys {
		byID[d.ID] = d
	}
	for _, e := range deploysOnly {
		want := byID[e.DeployID].TriggeredBy
		if e.Caller != want {
			t.Errorf("deploy %s caller = %q, want %q (persisted as triggered_by)", e.DeployID, e.Caller, want)
		}
	}
	// The converse: no phases ⇒ no deploy rows at all.
	auditOnly, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{Verbs: []string{"apps.Scale"}})
	if err != nil || len(auditOnly) != 1 || auditOnly[0].Verb != "apps.Scale" {
		t.Fatalf("verb-filtered feed = %+v (err %v), want just the scale", auditOnly, err)
	}
	factsOnly, err := s.ListServiceEvents(ctx, app.ID, ten.ID, ServiceEventFilter{FactTypes: factTypes, Limit: 1})
	if err != nil || len(factsOnly) != 1 || factsOnly[0].FactType != string(EventFactCommitIgnored) {
		t.Fatalf("fact-filtered feed = %+v (err %v), want just commit_ignored", factsOnly, err)
	}

	// A hand-applied app (no control-plane row) and a service nobody targeted:
	// an empty feed, never another service's rows.
	empty, err := s.ListServiceEvents(ctx, "srv-doesnotexist0000", ten.ID, ServiceEventFilter{Verbs: verbs, Phases: phases, FactTypes: factTypes})
	if err != nil || len(empty) != 0 {
		t.Fatalf("feed of an unknown service = %+v (err %v), want empty", empty, err)
	}
}

// assertWorkspaceLifecycle exercises the w6/m1 workspace store methods against
// real Postgres: atomic create (tenant + owner membership), get/rename, the
// per-subject and per-tenant counts, and delete cascading tenant_members.
func assertWorkspaceLifecycle(ctx context.Context, t *testing.T, s *PGStore, pool *pgxpool.Pool) {
	t.Helper()
	ws, err := s.CreateWorkspace(ctx, "workspace-a", PlanHobby, "user-x")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	// The owner membership landed in the same transaction.
	members, err := s.ListTenantMembers(ctx, ws.ID)
	if err != nil || len(members) != 1 || members[0].Subject != "user-x" || members[0].Role != "admin" {
		t.Fatalf("owner membership = %+v (err %v)", members, err)
	}
	if n, _ := s.CountTenantMembers(ctx, ws.ID); n != 1 {
		t.Errorf("member count = %d, want 1", n)
	}

	got, err := s.GetTenant(ctx, ws.ID)
	if err != nil || got.Name != "workspace-a" || got.Plan != PlanHobby {
		t.Fatalf("get tenant = %+v (err %v)", got, err)
	}
	renamed, err := s.SetTenantDisplayName(ctx, ws.ID, "Workspace A")
	if err != nil || renamed.DisplayName != "Workspace A" || renamed.Name != "workspace-a" {
		t.Fatalf("rename = %+v (err %v), want the display name set and the slug kept", renamed, err)
	}

	// Per-subject plan count backs the 5-Hobby cap; the subject sees only their
	// workspaces.
	if n, _ := s.CountWorkspacesForSubjectPlan(ctx, "user-x", PlanHobby); n != 1 {
		t.Errorf("hobby count for user-x = %d, want 1", n)
	}
	if n, _ := s.CountWorkspacesForSubjectPlan(ctx, "user-x", PlanPro); n != 0 {
		t.Errorf("pro count for user-x = %d, want 0", n)
	}
	if list, _ := s.ListTenantsForSubject(ctx, "user-x"); len(list) != 1 || list[0].ID != ws.ID {
		t.Errorf("ListTenantsForSubject = %+v", list)
	}
	if list, _ := s.ListTenantsForSubject(ctx, "nobody"); len(list) != 0 {
		t.Errorf("ListTenantsForSubject(nobody) = %+v, want empty", list)
	}

	// Delete cascades the membership row (FK ON DELETE CASCADE).
	if err := s.DeleteTenant(ctx, ws.ID); err != nil {
		t.Fatalf("delete tenant: %v", err)
	}
	var remaining int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_members WHERE tenant_id = $1`, ws.ID).Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Errorf("tenant_members not cascaded on delete: %d rows remain", remaining)
	}
	if err := s.DeleteTenant(ctx, ws.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("re-delete: want ErrNotFound, got %v", err)
	}
}

// TestTenantMintIdempotentAndRaceSafe exercises w1/m9's first-login mint
// against a real database: a second call for the same identity mints nothing,
// and N concurrent first logins for one identity — the actual race the unique
// partial index on owner_identity_id (not a check-then-insert) is meant to
// close — still yield exactly one tenant + one membership row.
func TestTenantMintIdempotentAndRaceSafe(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	first, err := s.CreateTenantWithMember(ctx, "identity-once", PlanHobby)
	if err != nil {
		t.Fatalf("first mint: %v", err)
	}
	second, err := s.CreateTenantWithMember(ctx, "identity-once", PlanHobby)
	if err != nil {
		t.Fatalf("second mint: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("repeat mint must return the same tenant: first=%s second=%s", first.ID, second.ID)
	}
	assertOneTenantOneMember(ctx, t, pool, "identity-once")

	// The actual race: N goroutines calling CreateTenantWithMember for the SAME
	// identity concurrently. The unique partial index on owner_identity_id (not
	// a Go-level check-then-insert) is what makes this converge to one row.
	const n = 20
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ten, err := s.CreateTenantWithMember(ctx, "identity-racer", PlanHobby)
			if err != nil {
				t.Errorf("concurrent mint %d: %v", i, err)
				return
			}
			ids[i] = ten.ID
		}(i)
	}
	wg.Wait()
	for i, id := range ids {
		if id != ids[0] {
			t.Fatalf("concurrent mints diverged: goroutine 0 got %s, goroutine %d got %s", ids[0], i, id)
		}
	}
	assertOneTenantOneMember(ctx, t, pool, "identity-racer")
}

func assertOneTenantOneMember(ctx context.Context, t *testing.T, pool *pgxpool.Pool, identityID string) {
	t.Helper()
	var tenantCount, memberCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenants WHERE owner_identity_id = $1`, identityID).Scan(&tenantCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_members WHERE subject = $1`, identityID).Scan(&memberCount); err != nil {
		t.Fatal(err)
	}
	if tenantCount != 1 || memberCount != 1 {
		t.Errorf("identity %s: tenants=%d members=%d, want 1,1", identityID, tenantCount, memberCount)
	}
}

// TestOwnerIDForSubject: a subject's own- id is minted once and stable, and a
// list reads ids it already has without rewriting their rows (w5/104).
func TestOwnerIDForSubject(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE owner_ids`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	// First sight mints an own- id; a second call returns the SAME id (stable).
	a1, err := s.OwnerIDForSubject(ctx, "identity-a")
	if err != nil {
		t.Fatalf("OwnerIDForSubject: %v", err)
	}
	if _, ok := ids.KindOf(a1); !ok || a1[:4] != "own-" {
		t.Fatalf("own id = %q, want a well-formed own- id", a1)
	}
	// The inverse resolves a minted id back to its subject (w5/m267); an id
	// never minted is ErrNotFound.
	if got, err := s.SubjectForOwnerID(ctx, a1); err != nil || got != "identity-a" {
		t.Fatalf("SubjectForOwnerID(%q) = %q, %v", a1, got, err)
	}
	if _, err := s.SubjectForOwnerID(ctx, "own-00000000000000000000"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unminted own id: %v, want ErrNotFound", err)
	}
	// LookupOwnerIDs reads without minting: a subject never seen stays absent
	// and gains no row (w5/m277).
	found, err := s.LookupOwnerIDs(ctx, []string{"identity-a", "api-key-client"})
	if err != nil || found["identity-a"] != a1 || len(found) != 1 {
		t.Fatalf("LookupOwnerIDs = %v, %v", found, err)
	}
	var minted int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM owner_ids WHERE subject = 'api-key-client'`).Scan(&minted); err != nil || minted != 0 {
		t.Fatalf("LookupOwnerIDs minted a row (%d, %v)", minted, err)
	}
	a2, err := s.OwnerIDForSubject(ctx, "identity-a")
	if err != nil || a2 != a1 {
		t.Fatalf("not stable: %q then %q (err %v)", a1, a2, err)
	}
	// A different subject gets a distinct id.
	b1, err := s.OwnerIDForSubject(ctx, "identity-b")
	if err != nil || b1 == a1 {
		t.Fatalf("distinct subjects share an id: a=%q b=%q (err %v)", a1, b1, err)
	}

	// A members list resolves its subjects in one read and rewrites no row it
	// already has (w5/104): the Team page polls it every 30s, and the upsert's
	// no-op DO UPDATE wrote a row version per member just to return the id.
	rowVersions := func() map[string]string {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT subject, xmin::text FROM owner_ids`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		out := map[string]string{}
		for rows.Next() {
			var subject, xmin string
			if err := rows.Scan(&subject, &xmin); err != nil {
				t.Fatal(err)
			}
			out[subject] = xmin
		}
		return out
	}
	before := rowVersions()
	listed, err := s.OwnerIDsForSubjects(ctx, []string{"identity-a", "identity-b", "identity-c"})
	if err != nil || listed["identity-a"] != a1 || listed["identity-b"] != b1 || listed["identity-c"] == "" {
		t.Fatalf("list = %v (err %v), want a's and b's ids and a new one for c", listed, err)
	}
	again, err := s.OwnerIDsForSubjects(ctx, []string{"identity-a", "identity-b", "identity-c"})
	if err != nil || again["identity-c"] != listed["identity-c"] {
		t.Fatalf("second list = %v (err %v), want the same ids", again, err)
	}
	after := rowVersions()
	for _, subject := range []string{"identity-a", "identity-b"} {
		if before[subject] == "" || after[subject] != before[subject] {
			t.Fatalf("listing rewrote %s's row: xmin %s then %s", subject, before[subject], after[subject])
		}
	}
}

// TestTenantForIdentityAndClient exercises the resolver's read path
// (tenant_members.subject, shared by human identities and API-key client ids)
// plus AddMember/BindClient/UnbindClient against a real database.
func TestTenantForIdentityAndClient(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	if _, err := s.TenantForIdentity(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown identity: want ErrNotFound, got %v", err)
	}

	ten, err := s.CreateTenant(ctx, "platform-tenant", PlanHobby)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}
	// AddMember is the platform tenant-create path's write (store/api.go) — the
	// membership row a resolver needs to map an admin identity to its workspace.
	if err := s.AddMember(ctx, "identity-admin", ten.ID, "admin"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if err := s.AddMember(ctx, "identity-admin", ten.ID, "admin"); err != nil {
		t.Fatalf("add member (idempotent repeat): %v", err)
	}
	got, err := s.TenantForIdentity(ctx, "identity-admin")
	if err != nil || got.ID != ten.ID {
		t.Fatalf("TenantForIdentity: %v %+v", err, got)
	}

	if _, err := s.TenantForIdentity(ctx, "client-unbound"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unbound client: want ErrNotFound, got %v", err)
	}
	if err := s.BindClient(ctx, "client-1", ten.ID); err != nil {
		t.Fatalf("bind client: %v", err)
	}
	got, err = s.TenantForIdentity(ctx, "client-1")
	if err != nil || got.ID != ten.ID {
		t.Fatalf("TenantForIdentity(bound client) after bind: %v %+v", err, got)
	}
	// Re-binding to a second tenant moves the binding (a key can be re-bound,
	// not just bound once) — BindClient deletes any prior row for this client
	// before inserting, since the PK is (tenant_id, subject) not subject alone.
	ten2, err := s.CreateTenant(ctx, "platform-tenant-2", PlanHobby)
	if err != nil {
		t.Fatalf("create second tenant: %v", err)
	}
	if err := s.BindClient(ctx, "client-1", ten2.ID); err != nil {
		t.Fatalf("re-bind client: %v", err)
	}
	got, err = s.TenantForIdentity(ctx, "client-1")
	if err != nil || got.ID != ten2.ID {
		t.Fatalf("TenantForIdentity(bound client) after re-bind: %v %+v", err, got)
	}

	if err := s.UnbindClient(ctx, "client-1"); err != nil {
		t.Fatalf("unbind client: %v", err)
	}
	if _, err := s.TenantForIdentity(ctx, "client-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unbound after UnbindClient: want ErrNotFound, got %v", err)
	}
	// Unbinding an already-unbound (or never-bound) client is a no-op, not an
	// error — the api-keys revoke path relies on this.
	if err := s.UnbindClient(ctx, "client-1"); err != nil {
		t.Errorf("re-unbind (idempotent): %v", err)
	}
	if err := s.UnbindClient(ctx, "client-never-bound"); err != nil {
		t.Errorf("unbind never-bound client (idempotent): %v", err)
	}
}

func assertErrorTaxonomy(ctx context.Context, t *testing.T, s *PGStore, ten Tenant) {
	t.Helper()
	if _, err := s.CreateTenant(ctx, "acme", PlanHobby); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate tenant: want ErrConflict, got %v", err)
	}
	if _, err := s.CreateTenant(ctx, "badplan", "platinum"); !errors.Is(err, ErrInvalid) {
		t.Errorf("invalid plan: want ErrInvalid (CHECK violation), got %v", err)
	}
	if _, err := s.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "x", Branch: "main", Port: 1, Replicas: 1, Tier: "free"}); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate app: want ErrConflict, got %v", err)
	}
	if _, err := s.CreateApp(ctx, App{TenantID: "tea-doesnotexist0000", Name: "x", Image: "x", Branch: "main", Port: 1, Replicas: 1, Tier: "free"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("app with unknown tenant: want ErrNotFound, got %v", err)
	}
	if _, err := s.GetApp(ctx, "garbage-id"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get with unknown id: want ErrNotFound, got %v", err)
	}
}

// dnsLabelRE is a loose DNS-1123 label check (lowercase alphanumerics and
// interior hyphens) — good enough to catch a slug that broke the hostname
// contract without re-implementing RFC 1123 in the test.
var dnsLabelRE = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)

// assertSlugMinting exercises w4/m19 t002: CreateApp mints apps.slug, the
// globally-unique public subdomain, alongside the workspace-scoped name. app
// (created at the top of TestPGStore, name "web") is the first-ever claimant
// of that name, so it holds the bare slug; this proves a second tenant
// claiming the SAME name gets a random "-xxxx" suffix instead of a conflict,
// and that a max-length name still yields a slug that fits a DNS label.
func assertSlugMinting(ctx context.Context, t *testing.T, s *PGStore, app App) {
	t.Helper()
	if app.Slug != app.Name {
		t.Errorf("first claimant of a free name: slug = %q, want bare name %q", app.Slug, app.Name)
	}

	other, err := s.CreateTenant(ctx, "slug-collider", PlanPro)
	if err != nil {
		t.Fatalf("create second tenant: %v", err)
	}
	collided, err := s.CreateApp(ctx, App{
		TenantID: other.ID, Name: app.Name, Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("cross-tenant same-name create: %v", err)
	}
	wantPrefix := app.Name + "-"
	if !strings.HasPrefix(collided.Slug, wantPrefix) || len(collided.Slug) != len(wantPrefix)+4 {
		t.Errorf("collided slug = %q, want %q + 4 random chars", collided.Slug, wantPrefix)
	}

	// Max-length name (30 chars, the ValidResourceName cap): the suffixed slug (35
	// chars) must still be a valid DNS label — comfortably under the 63-char
	// limit a hostname combined with BEX_BASE_DOMAIN must respect.
	longName := strings.Repeat("a", 30)
	longFirst, err := s.CreateApp(ctx, App{
		TenantID: app.TenantID, Name: longName, Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create app with max-length name: %v", err)
	}
	longCollided, err := s.CreateApp(ctx, App{
		TenantID: other.ID, Name: longName, Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create second app with max-length name: %v", err)
	}
	if len(longCollided.Slug) > 63 || !dnsLabelRE.MatchString(longCollided.Slug) {
		t.Errorf("suffixed max-length slug not a valid DNS label: %q", longCollided.Slug)
	}

	// Clean up the extra apps this helper minted — each opened a deploy row
	// (CreateApp's own invariant), and assertDeleteCascades later asserts the
	// deploys table is empty after it deletes the ONE app it knows about.
	for _, extra := range []App{collided, longFirst, longCollided} {
		if err := s.DeleteApp(ctx, extra.ID); err != nil {
			t.Fatalf("cleanup delete %s: %v", extra.ID, err)
		}
	}
}

func assertProjectionJoin(ctx context.Context, t *testing.T, s *PGStore, app App) {
	t.Helper()
	if _, err := s.CreateDomain(ctx, app.ID, "extra.example.com", false); err != nil {
		t.Fatalf("create domain: %v", err)
	}
	if _, err := s.CreateDomain(ctx, app.ID, "web.example.com", true); err != nil {
		t.Fatalf("create primary domain: %v", err)
	}
	desired, err := s.ListDesiredApps(ctx)
	if err != nil {
		t.Fatalf("list desired: %v", err)
	}
	if len(desired) != 1 {
		t.Fatalf("desired = %d rows, want 1", len(desired))
	}
	d := desired[0]
	if d.TenantName != "acme" || d.Image != "traefik/whoami" || d.Replicas != 2 {
		t.Errorf("desired row = %+v", d)
	}
	if d.PrimaryHost != "web.example.com" || len(d.Hosts) != 1 || d.Hosts[0] != "extra.example.com" {
		t.Errorf("primaryHost=%q hosts=%v", d.PrimaryHost, d.Hosts)
	}
}

// assertDomainUniqueness exercises w7/m6's cross-app collision guard against
// real Postgres. domains.host is globally UNIQUE, so AddDomain is idempotent only
// for the SAME app; a different app claiming a registered host must surface
// ErrConflict rather than being silently swallowed (the DomainOwner check that
// distinguishes the two conflict cases). Creates its own apps and deletes them so
// the domains table is clean again for assertDeleteCascades' count==0.
func assertDomainUniqueness(ctx context.Context, t *testing.T, s *PGStore, tenantID string) {
	t.Helper()
	a1, err := s.CreateApp(ctx, App{TenantID: tenantID, Name: "dom-a", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create dom-a: %v", err)
	}
	a2, err := s.CreateApp(ctx, App{TenantID: tenantID, Name: "dom-b", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatalf("create dom-b: %v", err)
	}
	defer func() { _ = s.DeleteApp(ctx, a1.ID); _ = s.DeleteApp(ctx, a2.ID) }()

	// Blueprint re-sync uses ReplaceDomains. Two replicas racing to claim one
	// host must have exactly one database winner, and the loser's DELETE+INSERT
	// transaction must roll back to its former domain set.
	if err := s.ReplaceDomains(ctx, a1.ID, "old-a.example.com", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceDomains(ctx, a2.ID, "old-b.example.com", nil); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, appID := range []string{a1.ID, a2.ID} {
		wg.Add(1)
		go func(i int, appID string) {
			defer wg.Done()
			<-start
			errs[i] = s.ReplaceDomains(ctx, appID, "race.example.com", nil)
		}(i, appID)
	}
	close(start)
	wg.Wait()
	winner, loser := -1, -1
	for i, err := range errs {
		switch {
		case err == nil:
			winner = i
		case errors.Is(err, ErrConflict):
			loser = i
		default:
			t.Fatalf("concurrent ReplaceDomains %d: %v", i, err)
		}
	}
	if winner < 0 || loser < 0 {
		t.Fatalf("concurrent ReplaceDomains errors=%v, want one winner and one conflict", errs)
	}
	loserID := []string{a1.ID, a2.ID}[loser]
	loserOld := []string{"old-a.example.com", "old-b.example.com"}[loser]
	var preserved int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM domains WHERE app_id = $1 AND host = $2`, loserID, loserOld).Scan(&preserved); err != nil || preserved != 1 {
		t.Fatalf("loser domain rollback count=%d err=%v", preserved, err)
	}
	if err := s.ReplaceDomains(ctx, a1.ID, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceDomains(ctx, a2.ID, "", nil); err != nil {
		t.Fatal(err)
	}

	if err := s.AddDomain(ctx, a1.ID, "shared.example.com", ""); err != nil {
		t.Fatalf("first AddDomain: %v", err)
	}
	// Same app, same host updates redirect metadata without adding a row.
	if err := s.AddDomain(ctx, a1.ID, "shared.example.com", "canonical.example.com"); err != nil {
		t.Errorf("same-app re-add must update redirect metadata, got %v", err)
	}
	var redirectForName string
	if err := s.Pool.QueryRow(ctx,
		`SELECT COALESCE(redirect_for_name, '') FROM domains WHERE app_id = $1 AND host = $2`,
		a1.ID, "shared.example.com").Scan(&redirectForName); err != nil {
		t.Fatalf("read updated redirect_for_name: %v", err)
	}
	if redirectForName != "canonical.example.com" {
		t.Fatalf("redirect_for_name = %q, want canonical.example.com", redirectForName)
	}
	// A different app claiming the same host → real cross-app collision, surfaced
	// (Render's "already exists on another site"), not swallowed.
	if err := s.AddDomain(ctx, a2.ID, "shared.example.com", ""); !errors.Is(err, ErrConflict) {
		t.Errorf("cross-app AddDomain => ErrConflict, got %v", err)
	}
	// The refused add's holder is the app that keeps the host (w2/095).
	if owner, ok, err := s.DomainOwner(ctx, "shared.example.com"); err != nil || !ok || owner != a1.ID {
		t.Errorf("DomainOwner(shared) = %q %v %v, want %s", owner, ok, err, a1.ID)
	}
	if owner, ok, err := s.DomainOwner(ctx, "unclaimed.example.com"); err != nil || ok {
		t.Errorf("DomainOwner(unclaimed) = %q %v %v, want none", owner, ok, err)
	}
}

func assertDomainClaimLifecycle(ctx context.Context, t *testing.T, s *PGStore, tenantID string) {
	t.Helper()
	a1, err := s.CreateApp(ctx, App{TenantID: tenantID, Name: "claim-a", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := s.CreateApp(ctx, App{TenantID: tenantID, Name: "claim-b", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = s.DeleteApp(ctx, a1.ID); _ = s.DeleteApp(ctx, a2.ID) }()

	start := make(chan struct{})
	errs := make([]error, 2)
	var claims [2]Domain
	var wg sync.WaitGroup
	for i, appID := range []string{a1.ID, a2.ID} {
		wg.Add(1)
		go func(i int, appID string) {
			defer wg.Done()
			<-start
			claims[i], _, errs[i] = s.AddDomainClaim(ctx, appID, "claim-race.example.com", "", "")
		}(i, appID)
	}
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range errs {
		if err == nil {
			winner = i
		} else if !errors.Is(err, ErrConflict) {
			t.Fatalf("concurrent AddDomainClaim[%d]: %v", i, err)
		}
	}
	if winner < 0 || (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("concurrent claim results = %v, want one owner and one conflict", errs)
	}
	claim := claims[winner]
	if claim.ClaimState != "pending" {
		t.Fatalf("new claim = %+v", claim)
	}
	if retry, created, err := s.AddDomainClaim(ctx, claim.AppID, claim.Host, "", ""); err != nil || created || retry.ID != claim.ID {
		t.Fatalf("same-App retry = %+v created=%v err=%v", retry, created, err)
	}
	desired, err := s.ListDesiredApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range desired {
		if app.ID == claim.AppID && (app.PrimaryHost == claim.Host || slices.Contains(app.Hosts, claim.Host)) {
			t.Fatal("pending claim entered desired serving projection")
		}
	}
	if _, _, err := s.PromoteDomainClaim(ctx, claim.AppID, "cdm-nonexistent", time.Now(), ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("unknown-id promotion = %v", err)
	}
	// w22/m831: failed verification attempts persist/replace/clear the bounded
	// conflict reason on pending claims, and promotion clears it.
	const conflictReason = "Conflicting AAAA DNS records detected."
	if err := s.RecordDomainVerificationAttempt(ctx, claim.AppID, claim.ID, time.Now(), conflictReason); err != nil {
		t.Fatalf("RecordDomainVerificationAttempt(conflict): %v", err)
	}
	gotClaim, err := s.GetDomainClaim(ctx, claim.AppID, claim.Host)
	if err != nil || gotClaim.VerificationReason != conflictReason || gotClaim.VerificationAttempts != 1 {
		t.Fatalf("after conflict attempt = %+v err=%v, want reason=%q attempts=1", gotClaim, err, conflictReason)
	}
	if err := s.RecordDomainVerificationAttempt(ctx, claim.AppID, claim.ID, time.Now(), ""); err != nil {
		t.Fatalf("RecordDomainVerificationAttempt(clear): %v", err)
	}
	gotClaim, err = s.GetDomainClaim(ctx, claim.AppID, claim.Host)
	if err != nil || gotClaim.VerificationReason != "" || gotClaim.VerificationAttempts != 2 {
		t.Fatalf("after unpointed attempt = %+v err=%v, want empty reason attempts=2", gotClaim, err)
	}
	if err := s.RecordDomainVerificationAttempt(ctx, claim.AppID, claim.ID, time.Now(), conflictReason); err != nil {
		t.Fatalf("RecordDomainVerificationAttempt(re-set): %v", err)
	}
	verified, didPromote, err := s.PromoteDomainClaim(ctx, claim.AppID, claim.ID, time.Now(), "")
	if err != nil || verified.ClaimState != "verified" || !didPromote || verified.VerificationReason != "" {
		t.Fatalf("correct promotion = %+v promoted=%v err=%v", verified, didPromote, err)
	}
	// Recording a late failed attempt on an already-verified row must never re-populate verification_reason.
	if err := s.RecordDomainVerificationAttempt(ctx, claim.AppID, claim.ID, time.Now(), conflictReason); err != nil {
		t.Fatalf("RecordDomainVerificationAttempt(verified): %v", err)
	}
	gotClaim, err = s.GetDomainClaim(ctx, claim.AppID, claim.Host)
	if err != nil || gotClaim.VerificationReason != "" || gotClaim.ClaimState != "verified" {
		t.Fatalf("verified claim after late attempt = %+v err=%v, want verified + empty reason", gotClaim, err)
	}
	if again, didPromote, err := s.PromoteDomainClaim(ctx, claim.AppID, claim.ID, time.Now(), ""); err != nil || didPromote || again.ClaimState != "verified" {
		t.Fatalf("second promotion must be a no-op: %+v promoted=%v err=%v", again, didPromote, err)
	}
	desired, err = s.ListDesiredApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, app := range desired {
		if app.ID == claim.AppID && slices.Contains(app.Hosts, claim.Host) {
			found = true
		}
	}
	if !found {
		t.Fatal("verified claim missing from desired serving projection")
	}

	if err := s.RemoveDomain(ctx, claim.AppID, claim.Host); err != nil {
		t.Fatal(err)
	}
	replacement, _, err := s.AddDomainClaim(ctx, claim.AppID, claim.Host, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if replacement.ID == claim.ID {
		t.Fatal("delete/recreate reused claim identity")
	}
	if _, _, err := s.PromoteDomainClaim(ctx, claim.AppID, claim.ID, time.Now(), ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale promotion = %v", err)
	}

	canonical, _, err := s.AddDomainClaim(ctx, a1.ID, "pair-delete.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	generated, _, err := s.AddDomainClaim(ctx, a1.ID, "www.pair-delete.example.com", canonical.Host, "")
	if err != nil {
		t.Fatal(err)
	}
	// Promote the redirecting sibling BEFORE canonical verifies (w22/m829):
	// ListDesiredApps must still project its redirect so it never serves directly.
	if _, _, err := s.PromoteDomainClaim(ctx, a1.ID, generated.ID, time.Now(), ""); err != nil {
		t.Fatalf("promote pair generated sibling first: %v", err)
	}
	desired, err = s.ListDesiredApps(ctx)
	if err != nil {
		t.Fatal(err)
	}
	halfProjected := false
	for _, app := range desired {
		if app.ID == a1.ID {
			if !slices.Contains(app.Hosts, generated.Host) || app.HostRedirects[generated.Host] != canonical.Host {
				t.Fatalf("half-verified ListDesiredApps = hosts:%v redirects:%v, want %q -> %q", app.Hosts, app.HostRedirects, generated.Host, canonical.Host)
			}
			halfProjected = true
		}
	}
	if !halfProjected {
		t.Fatal("app missing from ListDesiredApps during half-verified pair check")
	}
	if _, _, err := s.PromoteDomainClaim(ctx, a1.ID, canonical.ID, time.Now(), ""); err != nil {
		t.Fatalf("promote pair canonical: %v", err)
	}
	if err := s.RemoveDomain(ctx, a1.ID, canonical.Host); err != nil {
		t.Fatalf("remove pair canonical: %v", err)
	}
	for _, host := range []string{canonical.Host, generated.Host} {
		if _, err := s.GetDomainClaim(ctx, a1.ID, host); !errors.Is(err, ErrNotFound) {
			t.Fatalf("canonical delete left pair claim %q: %v", host, err)
		}
	}

	canonical, _, err = s.AddDomainClaim(ctx, a1.ID, canonical.Host, "", "")
	if err != nil {
		t.Fatal(err)
	}
	generated, _, err = s.AddDomainClaim(ctx, a1.ID, generated.Host, canonical.Host, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDomainClaim(ctx, a1.ID, generated.Host, "", ""); err != nil {
		t.Fatalf("make generated sibling explicit: %v", err)
	}
	if err := s.RemoveDomain(ctx, a1.ID, canonical.Host); err != nil {
		t.Fatalf("remove one explicit claim: %v", err)
	}
	preserved, err := s.GetDomainClaim(ctx, a1.ID, generated.Host)
	if err != nil || preserved.RedirectForName != "" {
		t.Fatalf("explicit sibling not preserved independently: %+v err=%v", preserved, err)
	}
}

// assertWorkspaceDomainClaimCount pins CountWorkspaceDomainClaims (round 18,
// the per-workspace custom-domain quota): claims are counted across every app
// of one workspace — pending and verified alike — and never across workspaces.
func assertWorkspaceDomainClaimCount(ctx context.Context, t *testing.T, s *PGStore, tenantID string) {
	t.Helper()
	other, err := s.CreateTenant(ctx, "domain-count-other", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	a1, err := s.CreateApp(ctx, App{TenantID: tenantID, Name: "count-a", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	a2, err := s.CreateApp(ctx, App{TenantID: tenantID, Name: "count-b", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	a3, err := s.CreateApp(ctx, App{TenantID: other.ID, Name: "count-c", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = s.DeleteApp(ctx, a1.ID)
		_ = s.DeleteApp(ctx, a2.ID)
		_ = s.DeleteApp(ctx, a3.ID)
	}()

	base, err := s.CountWorkspaceDomainClaims(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.AddDomainClaim(ctx, a1.ID, "count-a1.example.com", "", ""); err != nil {
		t.Fatal(err)
	}
	pending, _, err := s.AddDomainClaim(ctx, a2.ID, "count-a2.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.PromoteDomainClaim(ctx, a2.ID, pending.ID, time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	// The other workspace's claim must not leak into the count.
	if _, _, err := s.AddDomainClaim(ctx, a3.ID, "count-a3.example.com", "", ""); err != nil {
		t.Fatal(err)
	}

	got, err := s.CountWorkspaceDomainClaims(ctx, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	if got != base+2 {
		t.Fatalf("workspace claim count = %d, want %d (one pending + one verified, other workspace excluded)", got, base+2)
	}
	otherGot, err := s.CountWorkspaceDomainClaims(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if otherGot != 1 {
		t.Fatalf("other workspace claim count = %d, want 1", otherGot)
	}
}

// assertWebhooks exercises w3/m11's outbound-webhook store methods against
// real Postgres: endpoint CRUD (every read returns the stored secret,
// w3/m282), cross-workspace scoping, the watermark's
// seed-once/advance semantics, the composed workspace-wide event feed
// (webhookEventsQuery — the ascending twin of the service-events view, with
// its tenant/app join and truthfulness predicates), and the delivery queue's
// due/record lifecycle including the enabled-join park.
func assertWebhooks(ctx context.Context, t *testing.T, s *PGStore, pool *pgxpool.Pool, ten Tenant, app App) {
	t.Helper()
	// The watermark is a singleton with no tenant FK, so the test's TRUNCATE
	// tenants CASCADE leaves it behind — clear it for a deterministic re-run.
	if _, err := pool.Exec(ctx, `TRUNCATE webhook_watermark`); err != nil {
		t.Fatal(err)
	}

	// --- endpoint CRUD + scoping ---
	ep, err := s.CreateWebhookEndpoint(ctx, ten.ID, "primary", "https://hooks.example.com/a", "whsec_secret-a", []string{"deploy_started", "deploy_ended"}, true, "user-x", MaxWebhookEndpointsPerWorkspace)
	if err != nil {
		t.Fatalf("create webhook endpoint: %v", err)
	}
	if ep.ID[:4] != "whk-" || ep.Secret != "whsec_secret-a" || ep.Name != "primary" || !ep.Enabled {
		t.Errorf("created endpoint = %+v", ep)
	}
	if _, err := s.CreateWebhookEndpoint(ctx, ten.ID, " PRIMARY ", "https://hooks.example.com/duplicate", "s", []string{}, false, "", MaxWebhookEndpointsPerWorkspace); !errors.Is(err, ErrConflict) {
		t.Errorf("case-insensitive duplicate webhook name = %v, want ErrConflict", err)
	}
	ep2, err := s.CreateWebhookEndpoint(ctx, ten.ID, "secondary", "https://hooks.example.com/b", "whsec_secret-b", []string{}, false, "user-x", MaxWebhookEndpointsPerWorkspace)
	if err != nil {
		t.Fatalf("create second webhook endpoint: %v", err)
	}
	got, err := s.GetWebhookEndpoint(ctx, ten.ID, ep.ID)
	if err != nil {
		t.Fatalf("get webhook endpoint: %v", err)
	}
	if got.Secret != "whsec_secret-a" {
		t.Errorf("Get secret = %q, want the stored one (Render returns it on reads, w3/m282)", got.Secret)
	}
	if len(got.EventTypes) != 2 || got.EventTypes[0] != "deploy_started" {
		t.Errorf("event types did not round-trip: %+v", got.EventTypes)
	}
	list, err := s.ListWebhookEndpoints(ctx, []string{ten.ID}, time.Time{}, "", 20)
	if err != nil || len(list) != 2 || list[0].Secret != "whsec_secret-b" || list[1].Secret != "whsec_secret-a" {
		t.Errorf("list = %+v (err %v), want 2 endpoints with their secrets", list, err)
	}
	page1, err := s.ListWebhookEndpoints(ctx, []string{ten.ID}, time.Time{}, "", 1)
	if err != nil || len(page1) != 1 {
		t.Fatalf("endpoint page 1 = %+v (err %v)", page1, err)
	}
	page2, err := s.ListWebhookEndpoints(ctx, []string{ten.ID}, page1[0].CreatedAt, page1[0].ID, 1)
	if err != nil || len(page2) != 1 || page2[0].ID == page1[0].ID {
		t.Fatalf("endpoint page 2 = %+v (err %v), page 1 = %+v", page2, err, page1)
	}
	if _, err := s.GetWebhookEndpoint(ctx, "tea-stranger00000000", ep.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-workspace get = %v, want ErrNotFound", err)
	}
	if err := s.DeleteWebhookEndpoint(ctx, "tea-stranger00000000", ep.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-workspace delete = %v, want ErrNotFound", err)
	}
	if _, err := s.CreateWebhookEndpoint(ctx, "tea-doesnotexist0000", "x", "https://x", "s", []string{"deploy_started"}, true, "", MaxWebhookEndpointsPerWorkspace); !errors.Is(err, ErrNotFound) {
		t.Errorf("create under a missing tenant = %v, want ErrNotFound (FK)", err)
	}

	disabled, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, false, "manual")
	if err != nil || disabled.Enabled || disabled.DisabledReason != "manual" {
		t.Errorf("disable = %+v (err %v)", disabled, err)
	}
	enabled, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, true, "ignored")
	if err != nil || !enabled.Enabled || enabled.DisabledReason != "" {
		t.Errorf("re-enable = %+v (err %v), want enabled with reason cleared", enabled, err)
	}

	// --- watermark: seeded once, later Ensure calls don't move it ---
	seed := time.Date(2026, 7, 14, 10, 0, 0, 0, time.UTC)
	wmAt, wmKey, err := s.EnsureWebhookWatermark(ctx, seed)
	if err != nil || !wmAt.Equal(seed) || wmKey != "" {
		t.Fatalf("watermark seed = (%v, %q, %v), want (%v, \"\")", wmAt, wmKey, err, seed)
	}
	wmAt2, _, err := s.EnsureWebhookWatermark(ctx, seed.Add(time.Hour))
	if err != nil || !wmAt2.Equal(seed) {
		t.Errorf("second Ensure moved the watermark to %v; it must seed only once", wmAt2)
	}

	// --- the composed workspace-wide feed ---
	// The app has deploys + audit rows from earlier assertions; add one row of
	// each exclusion class to prove the truthfulness predicates carry over.
	// An audit row's target carries whatever name the caller passed
	// (core.AuthorizeApp), which has two legitimate spellings (w4/m19): the
	// full service id "<tenantName>-<appName>" (the common one) and the bare
	// app name (the LabelServiceName fallback) — the feed must match both.
	fullTarget := core.ServiceTarget(core.CRName(ten.Name, app.Name))
	currentTarget := core.ServiceTarget(core.CRName(ten.ID, app.Name))
	bareTarget := core.ServiceTarget(app.Name)
	// PostgreSQL stores timestamptz at microsecond precision. Keep occurrence
	// fixtures on that boundary so equality assertions test persisted values,
	// not Go-only nanoseconds discarded by the database.
	at := time.Now().UTC().Truncate(time.Microsecond)
	recordAudit := func(atRow time.Time, verb, workspace, target, targetName string, outcome core.AuditOutcome) {
		t.Helper()
		if err := s.Record(ctx, core.AuditEvent{
			Caller: "user-x", Verb: verb, Resource: core.WorkspaceObject(workspace),
			Target: target, TargetName: targetName, Outcome: outcome, At: atRow,
		}); err != nil {
			t.Fatalf("record %s: %v", verb, err)
		}
	}
	recordAudit(at, "apps.Restart", ten.ID, fullTarget, "", core.AuditAllowed)
	recordAudit(at.Add(time.Second), "apps.Restart", ten.ID, bareTarget, "", core.AuditAllowed)
	recordAudit(at.Add(2*time.Second), "apps.Restart", ten.ID, currentTarget, "", core.AuditAllowed)
	recordAudit(at.Add(3*time.Second), "apps.Restart", ten.ID, fullTarget, "", core.AuditDenied)                  // denied: excluded
	recordAudit(at.Add(4*time.Second), "apps.Restart", "tea-stranger00000000", fullTarget, "", core.AuditAllowed) // cross-tenant: excluded
	recordAudit(at.Add(5*time.Second), "apps.SetRoutes", ten.ID, fullTarget, "", core.AuditAllowed)               // verb not pushed down: excluded
	recordAudit(at.Add(6*time.Second), core.AuditVerbPostgresCreated, ten.ID, core.DatabaseTarget("dpg-orders"), "orders", core.AuditAllowed)
	lateOccurrence := at.Add(-time.Hour)
	if inserted, err := s.InsertServiceEventFact(ctx, ServiceEventFact{
		SourceKey: "observed:late-recovery", AppID: app.ID,
		Type: EventFactServerAvailable, At: lateOccurrence,
	}); err != nil || !inserted {
		t.Fatalf("insert late-observed fact = (%v, %v)", inserted, err)
	}

	rows, err := s.ListWebhookEvents(ctx, at.Add(-time.Second), "", time.Now().UTC().Add(time.Hour), []string{"apps.Restart", core.AuditVerbPostgresCreated}, []string{ten.ID}, 100)
	if err != nil {
		t.Fatalf("list webhook events: %v", err)
	}
	var restarts int
	var postgresCreates int
	var recoveries int
	for _, r := range rows {
		if r.Source == EventSourceFact {
			if r.FactType == string(EventFactServerAvailable) {
				if !r.At.Equal(lateOccurrence) || !r.CursorAt.After(r.At) {
					t.Errorf("late-observed fact = %+v", r)
				}
				// The app-joined arms carry the internal app id, so the push
				// dispatcher resolves nothing per row.
				if r.AppID != app.ID {
					t.Errorf("fact row carried app id %q, want %q", r.AppID, app.ID)
				}
				recoveries++
			}
			continue
		}
		if r.Source != EventSourceAudit {
			continue
		}
		switch r.Verb {
		case "apps.Restart":
			if r.TenantID != ten.ID || r.ServiceID != core.CRName(ten.ID, app.Name) || r.ServiceName != app.Name {
				t.Errorf("unexpected audit row in feed: %+v", r)
			}
			if r.AppID != app.ID {
				t.Errorf("audit row carried app id %q, want %q", r.AppID, app.ID)
			}
			restarts++
		case core.AuditVerbPostgresCreated:
			if r.TenantID != ten.ID || r.ServiceID != "dpg-orders" || r.ServiceName != "orders" {
				t.Errorf("unexpected datastore audit row in feed: %+v", r)
			}
			// The datastore arm has no apps join, so it carries no app id.
			if r.AppID != "" {
				t.Errorf("datastore audit row carried app id %q, want empty", r.AppID)
			}
			lookup, lookupErr := s.GetServiceEvent(ctx, ten.ID, ids.Derive(ids.Event, r.Key))
			if lookupErr != nil || lookup.Event.Key != r.Key || lookup.ServiceID != "dpg-orders" {
				t.Errorf("datastore event lookup = %+v (err %v), want hydrated postgres audit row", lookup, lookupErr)
			}
			postgresCreates++
		default:
			t.Errorf("unexpected audit verb in feed: %+v", r)
		}
	}
	if restarts != 3 {
		t.Errorf("feed carried %d apps.Restart events, want exactly 3 (all target spellings; denied/cross-tenant/unmapped excluded)\n%+v", restarts, rows)
	}
	if postgresCreates != 1 {
		t.Errorf("feed carried %d postgres.CreatePostgres events, want exactly 1\n%+v", postgresCreates, rows)
	}
	if recoveries != 1 {
		t.Errorf("feed carried %d late recovery facts, want 1\n%+v", recoveries, rows)
	}
	// Ascending keyset: rows must come back oldest-first and resume exactly.
	if len(rows) >= 2 {
		for i := 1; i < len(rows); i++ {
			if rows[i-1].CursorAt.After(rows[i].CursorAt) {
				t.Errorf("feed not ascending by dispatch cursor: %v then %v", rows[i-1].CursorAt, rows[i].CursorAt)
			}
		}
		resumed, err := s.ListWebhookEvents(ctx, rows[0].CursorAt, rows[0].Key, time.Now().UTC().Add(time.Hour), []string{"apps.Restart", core.AuditVerbPostgresCreated}, []string{ten.ID}, 100)
		if err != nil || len(resumed) != len(rows)-1 {
			t.Errorf("keyset resume = %d rows (err %v), want %d", len(resumed), err, len(rows)-1)
		}
	}

	// --- delivery queue lifecycle ---
	now := time.Now().UTC().Truncate(time.Microsecond) // timestamptz keeps microseconds
	d := WebhookDelivery{
		ID: ids.Derive(ids.WebhookDelivery, "store-pg-test-delivery"), EndpointID: ep.ID, EventID: "evt-testevent00000000",
		EventType: "deploy_started", ServiceID: app.Name, Payload: `{"type":"deploy_started"}`,
		NextAttemptAt: now,
	}
	if _, err := s.EnqueueWebhookDeliveries(ctx, []WebhookDelivery{d}, now, "advance-key", 0); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	wmAt3, wmKey3, err := s.EnsureWebhookWatermark(ctx, time.Now())
	if err != nil || !wmAt3.Equal(now) || wmKey3 != "advance-key" {
		t.Errorf("watermark after enqueue = (%v, %q, %v), want (%v, advance-key)", wmAt3, wmKey3, err, now)
	}
	due, err := s.ClaimDueWebhookAttempts(ctx, now.Add(time.Second), now.Add(time.Second+time.Minute), 10)
	if err != nil || len(due) != 1 {
		t.Fatalf("due = %+v (err %v), want the one enqueued delivery", due, err)
	}
	prepared, err := s.PrepareWebhookAttempt(ctx, due[0], now.Add(time.Second), now.Add(2*time.Minute))
	if err != nil || prepared == nil || prepared.Secret != "whsec_secret-a" || prepared.URL != "https://hooks.example.com/a" || prepared.CreatedBy != "user-x" {
		t.Fatalf("prepare attempt = %+v, %v, want the endpoint's secret/url/creator", prepared, err)
	}
	// A failed attempt becomes immutable evidence and atomically reserves its
	// future retry; the logical notification stays open.
	retryID := ids.New(ids.WebhookDelivery)
	if completed, err := s.CompleteWebhookAttempt(ctx, WebhookAttemptCompletion{
		AttemptID: d.ID, LeaseUntil: prepared.LeaseUntil, NextAttemptID: retryID, StatusCode: 502,
		TransportError: "bad gateway", ResponseBody: "upstream down",
		CompletedAt: now, NextAttemptAt: now.Add(time.Hour),
	}); err != nil || !completed {
		t.Fatalf("complete attempt = %v, %v", completed, err)
	}
	latestList, err := s.ListWebhookEndpoints(ctx, []string{ten.ID}, time.Time{}, "", 20)
	latest := webhookEndpointByID(latestList, ep.ID)
	if err != nil || latest == nil || latest.LatestAttemptStatus != WebhookAttemptFailed ||
		latest.LatestParentStatus != WebhookAttemptPending || latest.LatestAttemptAt == nil ||
		!latest.LatestAttemptAt.Equal(now) {
		t.Fatalf("retrying endpoint latest attempt = %+v (err %v)", latest, err)
	}
	if due, _ := s.ClaimDueWebhookAttempts(ctx, now.Add(time.Second), now.Add(time.Second+time.Minute), 10); len(due) != 0 {
		t.Errorf("rescheduled delivery must not be due, got %+v", due)
	}
	// Disabling the endpoint parks the queue even when the row is due.
	if _, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, false, "auto"); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if due, _ := s.ClaimDueWebhookAttempts(ctx, now.Add(2*time.Hour), now.Add(2*time.Hour+time.Minute), 10); len(due) != 0 {
		t.Errorf("a disabled endpoint's deliveries must not be due, got %+v", due)
	}
	if _, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, true, ""); err != nil {
		t.Fatalf("re-enable: %v", err)
	}
	// A delivered retry closes the row without mutating the prior failed evidence.
	if completed, err := s.CompleteWebhookAttempt(ctx, WebhookAttemptCompletion{
		AttemptID: retryID, StatusCode: 200, ResponseBody: "ok",
		CompletedAt: now.Add(2 * time.Hour), NextAttemptAt: now.Add(2 * time.Hour), Delivered: true,
	}); err != nil || !completed {
		t.Fatalf("complete delivered = %v, %v", completed, err)
	}
	latestList, err = s.ListWebhookEndpoints(ctx, []string{ten.ID}, time.Time{}, "", 20)
	latest = webhookEndpointByID(latestList, ep.ID)
	if err != nil || latest == nil || latest.LatestAttemptStatus != WebhookAttemptDelivered ||
		latest.LatestParentStatus != WebhookAttemptDelivered || latest.LatestAttemptAt == nil ||
		!latest.LatestAttemptAt.Equal(now.Add(2*time.Hour)) {
		t.Fatalf("delivered endpoint latest attempt = %+v (err %v)", latest, err)
	}
	history, err := s.ListWebhookAttempts(ctx, WebhookAttemptFilter{EndpointID: ep.ID, Limit: 10})
	if err != nil || len(history) != 2 {
		t.Fatalf("history = %+v (err %v)", history, err)
	}
	if history[0].ID != retryID || history[0].Status != WebhookAttemptDelivered || history[0].StatusCode != 200 ||
		history[1].ID != d.ID || history[1].Status != WebhookAttemptFailed || history[1].StatusCode != 502 {
		t.Errorf("immutable attempt history = %+v", history)
	}
	failedAt := now.Add(3 * time.Hour)
	failedDelivery := WebhookDelivery{
		ID: ids.Derive(ids.WebhookDelivery, "store-pg-failed-history"), EndpointID: ep.ID, EventID: "evt-failedhistory0000",
		EventType: "deploy_ended", ServiceID: app.Name, Payload: `{}`, NextAttemptAt: failedAt,
	}
	if _, err := s.EnqueueWebhookDeliveries(ctx, []WebhookDelivery{failedDelivery}, failedAt, "failed-key", 0); err != nil {
		t.Fatalf("enqueue failed history fixture: %v", err)
	}
	if completed, err := s.CompleteWebhookAttempt(ctx, WebhookAttemptCompletion{
		AttemptID: failedDelivery.ID, StatusCode: 503,
		TransportError: "unavailable", ResponseBody: "try later",
		CompletedAt: failedAt, NextAttemptAt: failedAt,
		Exhausted: true, DisableReason: "too many failures",
	}); err != nil || !completed {
		t.Fatalf("complete terminal failure = %v, %v", completed, err)
	}
	latestList, err = s.ListWebhookEndpoints(ctx, []string{ten.ID}, time.Time{}, "", 20)
	latest = webhookEndpointByID(latestList, ep.ID)
	if err != nil || latest == nil || latest.LatestAttemptStatus != WebhookAttemptFailed ||
		latest.LatestParentStatus != WebhookAttemptFailed || latest.LatestAttemptAt == nil ||
		!latest.LatestAttemptAt.Equal(failedAt) {
		t.Fatalf("failed endpoint latest attempt = %+v (err %v)", latest, err)
	}
	deliveredHistory, err := s.ListWebhookAttempts(ctx, WebhookAttemptFilter{EndpointID: ep.ID, Status: WebhookAttemptDelivered, Limit: 10})
	if err != nil || len(deliveredHistory) != 1 || deliveredHistory[0].ID != retryID {
		t.Fatalf("delivered history = %+v (err %v)", deliveredHistory, err)
	}
	failedHistory, err := s.ListWebhookAttempts(ctx, WebhookAttemptFilter{
		EndpointID: ep.ID, SentAfter: now.Add(2 * time.Hour), SentBefore: now.Add(4 * time.Hour), Status: WebhookAttemptFailed, Limit: 10,
	})
	if err != nil || len(failedHistory) != 1 || failedHistory[0].ID != failedDelivery.ID || failedHistory[0].ResponseBody != "try later" {
		t.Fatalf("time/status-filtered failed history = %+v (err %v)", failedHistory, err)
	}
	if _, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, true, ""); err != nil {
		t.Fatalf("re-enable after terminal failure fixture: %v", err)
	}
	if ep2.Enabled {
		t.Fatal("secondary pagination fixture must remain disabled so it cannot receive fan-out")
	}

	// --- w1/m58 multi-replica correctness ---
	cnow := time.Now().UTC().Truncate(time.Microsecond) // timestamptz microsecond boundary
	// Dispatch dedup: re-dispatching the same (endpoint, event) — what a second
	// replica or a crash-replay does — inserts no duplicate delivery, even with a
	// fresh delivery id, thanks to the (endpoint_id, event_id) unique index +
	// ON CONFLICT DO NOTHING.
	dupA := WebhookDelivery{ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID, EventID: "evt-dedup-0000000000", EventType: "deploy_started", ServiceID: app.Name, Payload: `{}`, NextAttemptAt: cnow}
	dupB := dupA
	dupB.ID = ids.New(ids.WebhookDelivery) // different delivery id, SAME (endpoint, event)
	if _, err := s.EnqueueWebhookDeliveries(ctx, []WebhookDelivery{dupA}, cnow, "k1", 0); err != nil {
		t.Fatalf("enqueue dupA: %v", err)
	}
	if _, err := s.EnqueueWebhookDeliveries(ctx, []WebhookDelivery{dupB}, cnow, "k2", 0); err != nil {
		t.Fatalf("enqueue dupB: %v", err)
	}
	var nDup int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM webhook_deliveries WHERE endpoint_id=$1 AND event_id=$2`, ep.ID, "evt-dedup-0000000000").Scan(&nDup); err != nil || nDup != 1 {
		t.Fatalf("dedup: (endpoint, event) has %d rows (err %v), want exactly 1 (ON CONFLICT DO NOTHING)", nDup, err)
	}

	// SKIP LOCKED disjoint claim: enqueue a batch of due deliveries, then claim
	// concurrently from several goroutines (two replicas' send passes). Every row
	// must be claimed by EXACTLY ONE claimer — never two — proving no double-send.
	const nRows = 24
	batch := make([]WebhookDelivery, 0, nRows)
	for i := 0; i < nRows; i++ {
		batch = append(batch, WebhookDelivery{
			ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID,
			EventID:   ids.New(ids.WebhookDelivery), // arbitrary unique per-row event token
			EventType: "deploy_started", ServiceID: app.Name, Payload: `{}`, NextAttemptAt: cnow,
		})
	}
	if _, err := s.EnqueueWebhookDeliveries(ctx, batch, cnow, "k3", 0); err != nil {
		t.Fatalf("enqueue claim batch: %v", err)
	}
	var mu sync.Mutex
	claimedBy := map[string]int{} // delivery id -> claimer index
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			got, err := s.ClaimDueWebhookAttempts(ctx, cnow.Add(time.Second), cnow.Add(time.Minute), nRows)
			if err != nil {
				t.Errorf("claim g%d: %v", g, err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			for _, d := range got {
				if prev, dup := claimedBy[d.ID]; dup {
					t.Errorf("delivery %s double-claimed by g%d and g%d (SKIP LOCKED broken)", d.ID, prev, g)
				}
				claimedBy[d.ID] = g
			}
		}(g)
	}
	wg.Wait()
	claimed := 0
	for _, d := range batch {
		if _, ok := claimedBy[d.ID]; ok {
			claimed++
		}
	}
	if claimed != nRows {
		t.Errorf("SKIP LOCKED claim covered %d/%d rows; every due row must be claimed exactly once", claimed, nRows)
	}

	// Lease re-visibility: a claimed-but-unacked row (a crashed send) is invisible
	// while leased and becomes due again after the lease, so it retries at-least-once
	// rather than being lost.
	lease := WebhookDelivery{ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID, EventID: "evt-lease-0000000000", EventType: "deploy_started", ServiceID: app.Name, Payload: `{}`, NextAttemptAt: cnow}
	if _, err := s.EnqueueWebhookDeliveries(ctx, []WebhookDelivery{lease}, cnow, "k4", 0); err != nil {
		t.Fatalf("enqueue lease: %v", err)
	}
	leaseUntil := cnow.Add(30 * time.Second)
	if got, err := s.ClaimDueWebhookAttempts(ctx, cnow.Add(time.Second), leaseUntil, 100); err != nil || !containsAttempt(got, lease.ID) {
		t.Fatalf("lease claim did not return the row (err %v)", err)
	}
	if got, _ := s.ClaimDueWebhookAttempts(ctx, leaseUntil.Add(-time.Second), leaseUntil.Add(time.Minute), 100); containsAttempt(got, lease.ID) {
		t.Error("leased row must not be re-claimable before the lease expires")
	}
	expired := WebhookAttemptClaim{ID: lease.ID, LeaseUntil: leaseUntil}
	if got, err := s.PrepareWebhookAttempt(ctx, expired, leaseUntil, leaseUntil.Add(time.Minute)); err != nil || got != nil {
		t.Fatalf("expired lease prepared a send = %+v, %v", got, err)
	}
	if got, err := s.ClaimDueWebhookAttempts(ctx, leaseUntil.Add(time.Second), leaseUntil.Add(time.Minute), 100); err != nil || !containsAttempt(got, lease.ID) {
		t.Fatalf("expired lease must be re-claimable (err %v)", err)
	}

	// notified_at CAS: exactly one failure notice per endpoint per window across
	// replicas/restarts, and re-enabling clears it so the next cycle emails once more.
	win := time.Hour
	t0 := time.Now().UTC()
	if ok, err := s.ClaimWebhookFailureNotice(ctx, ep.ID, t0, t0.Add(-win)); err != nil || !ok {
		t.Fatalf("first failure-notice claim must succeed (err %v)", err)
	}
	if ok, _ := s.ClaimWebhookFailureNotice(ctx, ep.ID, t0.Add(time.Minute), t0.Add(time.Minute-win)); ok {
		t.Error("second claim within the window must be suppressed (no re-email on restart/second replica)")
	}
	if ok, _ := s.ClaimWebhookFailureNotice(ctx, ep.ID, t0.Add(2*win), t0.Add(win)); !ok {
		t.Error("a claim past the suppression window must succeed again")
	}
	if _, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, false, "manual"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetWebhookEndpointEnabled(ctx, ten.ID, ep.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ClaimWebhookFailureNotice(ctx, ep.ID, t0.Add(3*win), t0.Add(2*win)); err != nil || !ok {
		t.Fatalf("re-enable must clear notified_at so a notice can send again (err %v)", err)
	}

	// Sweep age-out of an abandoned PENDING row (scan finding #3). A disabled
	// endpoint's open deliveries are never claimed (ClaimDue requires e.enabled)
	// nor terminalized, so without an age-out they park forever and grow the
	// shared table without bound. The sweep must reclaim a pending row older than
	// the retention floor, while a RECENT pending row survives (park-and-resume).
	parked := WebhookDelivery{
		ID: ids.New(ids.WebhookDelivery), EndpointID: ep.ID, EventID: "evt-parked-000000000",
		EventType: "deploy_started", ServiceID: app.Name, Payload: `{}`, NextAttemptAt: cnow,
	}
	if _, err := s.EnqueueWebhookDeliveries(ctx, []WebhookDelivery{parked}, cnow, "k-parked", 0); err != nil {
		t.Fatalf("enqueue parked: %v", err)
	}
	if n, err := s.SweepWebhookDeliveries(ctx, cnow.Add(-time.Hour), 1000, 100); err != nil || n != 0 {
		t.Fatalf("recent pending row swept (n=%d, err %v); park-and-resume must survive the retention floor", n, err)
	}
	if !deliveryExists(ctx, pool, parked.ID) {
		t.Fatal("recent pending delivery was reclaimed before the retention floor")
	}
	if n, err := s.SweepWebhookDeliveries(ctx, cnow.Add(time.Hour), 1000, 100); err != nil || n < 1 {
		t.Fatalf("aged pending row not swept (n=%d, err %v), want >=1", n, err)
	}
	if deliveryExists(ctx, pool, parked.ID) {
		t.Fatal("abandoned pending delivery survived the age-out sweep")
	}

	// Deleting the endpoint cascades its deliveries.
	if err := s.DeleteWebhookEndpoint(ctx, ten.ID, ep.ID); err != nil {
		t.Fatalf("delete endpoint: %v", err)
	}
	var nDeliveries int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM webhook_deliveries WHERE endpoint_id = $1`, ep.ID).Scan(&nDeliveries); err != nil || nDeliveries != 0 {
		t.Errorf("deliveries after endpoint delete = %d (err %v), want 0 (cascade)", nDeliveries, err)
	}
}

func containsAttempt(due []WebhookAttemptClaim, id string) bool {
	for _, d := range due {
		if d.ID == id {
			return true
		}
	}
	return false
}

func webhookEndpointByID(rows []WebhookEndpoint, id string) *WebhookEndpoint {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}

func deliveryExists(ctx context.Context, pool *pgxpool.Pool, id string) bool {
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM webhook_deliveries WHERE id=$1`, id).Scan(&n)
	return n > 0
}

func assertDeleteCascades(ctx context.Context, t *testing.T, s *PGStore, pool *pgxpool.Pool, app App) {
	t.Helper()
	if err := s.DeleteApp(ctx, app.ID); err != nil {
		t.Fatalf("delete app: %v", err)
	}
	if err := s.DeleteApp(ctx, app.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("re-delete: want ErrNotFound, got %v", err)
	}
	// Domains and deploys cascade with their app.
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM domains`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("domains after app delete = %d, want 0 (cascade)", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM deploys`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("deploys after app delete = %d, want 0 (cascade)", n)
	}
}

// TestMembersAndInvites exercises w4/m12's write side against a real database:
// role changes, removal, the last-admin counter, and the invite lifecycle
// (create → list pending → redeem, with the cascade and the accepted/expired
// exclusions).
func TestMembersAndInvites(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	ten, err := s.CreateWorkspace(ctx, "acme", PlanPro, "admin-1")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	// Role change + last-admin rule.
	if remains, err := s.OtherAdminRemains(ctx, ten.ID, "admin-1"); err != nil || remains {
		t.Fatalf("another admin remains = %v (%v), want false", remains, err)
	}
	if err := s.AddMember(ctx, "bob", ten.ID, "viewer"); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if err := s.UpdateMemberRole(ctx, ten.ID, "bob", "developer"); err != nil {
		t.Fatalf("update role: %v", err)
	}
	if m, err := s.GetTenantMember(ctx, ten.ID, "bob"); err != nil || m.Role != "developer" {
		t.Fatalf("member role = %q (%v), want developer", m.Role, err)
	}
	if err := s.UpdateMemberRole(ctx, ten.ID, "ghost", "developer"); !errors.Is(err, ErrNotFound) {
		t.Errorf("update absent member: want ErrNotFound, got %v", err)
	}
	if err := s.RemoveMember(ctx, ten.ID, "bob"); err != nil {
		t.Fatalf("remove member: %v", err)
	}
	if err := s.RemoveMember(ctx, ten.ID, "bob"); !errors.Is(err, ErrNotFound) {
		t.Errorf("re-remove: want ErrNotFound, got %v", err)
	}

	// Invite lifecycle. The role must be one the workspace's plan actually offers
	// (Pro: admin/developer) — AcceptInvite enforces the plan at accept time
	// (w6/m13).
	exp := time.Now().Add(24 * time.Hour)
	inv, err := s.CreateInvite(ctx, ten.ID, "carol@example.com", "developer", "tok", "admin-1", exp)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	if _, err := s.CreateInvite(ctx, ten.ID, "carol@example.com", "viewer", "tok2", "admin-1", exp); !errors.Is(err, ErrConflict) {
		t.Errorf("duplicate outstanding invite: want ErrConflict, got %v", err)
	}
	pending, err := s.ListInvites(ctx, ten.ID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending invites = %d (%v), want 1", len(pending), err)
	}

	// Carol reads her pending invite (whatever the case of her address) and
	// accepts it by id: a membership at its role, and the invite drops off the
	// pending lists (w10/m1104).
	mine, err := s.PendingInvitesForEmail(ctx, "Carol@Example.com")
	if err != nil || len(mine) != 1 || mine[0].ID != inv.ID || mine[0].Token != "" {
		t.Fatalf("carol's pending invites = %+v (%v), want hers without a token", mine, err)
	}
	if others, err := s.PendingInvitesForEmail(ctx, "dave@example.com"); err != nil || len(others) != 0 {
		t.Fatalf("dave's pending invites = %+v (%v), want none", others, err)
	}
	accepted, err := s.AcceptInvite(ctx, InviteRef{ID: inv.ID}, "identity-carol", "carol@example.com")
	if err != nil || accepted.ID != inv.ID {
		t.Fatalf("accept: %v %+v", err, accepted)
	}
	if m, err := s.GetTenantMember(ctx, ten.ID, "identity-carol"); err != nil || m.Role != "developer" {
		t.Fatalf("redeemed member role = %q (%v), want developer", m.Role, err)
	}
	if pending, _ := s.ListInvites(ctx, ten.ID); len(pending) != 0 {
		t.Errorf("pending after accept = %d, want 0", len(pending))
	}
	if again, err := s.PendingInvitesForEmail(ctx, "carol@example.com"); err != nil || len(again) != 0 {
		t.Errorf("pending after accept: %v %+v, want none", err, again)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{ID: inv.ID}, "identity-carol", "carol@example.com"); !errors.Is(err, ErrInviteAlreadyAccepted) {
		t.Errorf("second accept: %v, want ErrInviteAlreadyAccepted", err)
	}

	// Deleting the workspace cascades its invites.
	if err := s.DeleteTenant(ctx, ten.ID); err != nil {
		t.Fatalf("delete tenant: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM tenant_invites`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("invites after tenant delete = %d, want 0 (cascade)", n)
	}
}

// TestInviteResendAndTokenAcceptance exercises the w1/m33 additions against a
// real database: RefreshInvite (expiry pushed, token ROTATED since w1/041 —
// the old link dies, the fresh one redeems; revives a lapsed invite, 404 on
// accepted) and AcceptInvite by token (only the invited email joins, named
// already-accepted/expired refusals, plan-seat refusal on a full Hobby
// workspace) — plus the w1/041 at-rest contract: only sha256(token) is stored,
// and reads never surface it.
func TestInviteResendAndTokenAcceptance(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	ten, err := s.CreateWorkspace(ctx, "acme", PlanPro, "admin-1")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	// w1/041 at-rest contract: the row holds sha256("tok-late"), never the
	// plaintext (the plaintext column is gone), and reads don't surface it.
	lapsed := time.Now().Add(-time.Hour)
	inv, err := s.CreateInvite(ctx, ten.ID, "late@example.com", "developer", "tok-late", "admin-1", lapsed)
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	if inv.Token != "tok-late" {
		t.Errorf("create must hand back the plaintext for the mail, got %q", inv.Token)
	}
	var atRest string
	// The pinned known vector, independent of the subject: computing it with
	// hashInviteToken would pass an identity or weakened hash that keeps
	// lookups working.
	wantHash := tokLateSHA256
	if err := pool.QueryRow(ctx, `SELECT token_hash FROM tenant_invites WHERE id = $1`, inv.ID).Scan(&atRest); err != nil {
		t.Fatalf("read token_hash: %v", err)
	}
	if atRest != wantHash {
		t.Errorf("token_hash at rest = %q, want sha256 hex %q", atRest, wantHash)
	}
	if got, err := s.GetInvite(ctx, ten.ID, inv.ID); err != nil || got.Token != "" {
		t.Errorf("GetInvite token = %q (%v), want empty — reads never surface the capability", got.Token, err)
	}

	// Preview reads the hashed capability without consuming it or exposing it.
	if got, err := s.GetInviteByToken(ctx, "tok-late"); err != nil || got.ID != inv.ID || got.Token != "" || got.AcceptedAt != nil {
		t.Fatalf("preview must preserve pending invitation and omit bearer: %+v (%v)", got, err)
	}
	if _, err := s.GetInviteByToken(ctx, "unknown-token"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown preview token: %v", err)
	}

	// RefreshInvite: expiry moves and the token ROTATES (w1/041 — the hash at
	// rest can't reproduce the old plaintext for the resent mail); the id is
	// stable and a LAPSED (expired, unaccepted) invite is revived.
	if pending, _ := s.ListInvites(ctx, ten.ID); len(pending) != 0 {
		t.Fatalf("expired invite still pending: %d", len(pending))
	}
	fresh := time.Now().Add(48 * time.Hour)
	resent, err := s.RefreshInvite(ctx, ten.ID, inv.ID, "tok-rotated", fresh)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if _, err := s.GetInviteByToken(ctx, "tok-late"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rotated token still previews: %v", err)
	}
	if resent.ID != inv.ID || resent.Token != "tok-rotated" {
		t.Errorf("refresh churned identity or dropped the fresh token: %+v", resent)
	}
	if pending, _ := s.ListInvites(ctx, ten.ID); len(pending) != 1 {
		t.Errorf("revived invite not pending: %d", len(pending))
	}
	if _, err := s.RefreshInvite(ctx, "tea-other", inv.ID, "tok-x", fresh); !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-workspace refresh: want ErrNotFound, got %v", err)
	}
	// The superseded link is dead: only the freshly minted token redeems.
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-late"}, "identity-newcomer", "late@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("superseded token: want ErrNotFound, got %v", err)
	}

	// AcceptInvite by token: an account signed in with another email is
	// refused and nothing is written (w10/m1104); the invitee's own account
	// joins at the invited role, whatever the case of its address.
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-rotated"}, "identity-intruder", "intruder@example.com"); !errors.Is(err, ErrInviteEmailMismatch) {
		t.Fatalf("another email: want ErrInviteEmailMismatch, got %v", err)
	}
	if _, err := s.GetTenantMember(ctx, ten.ID, "identity-intruder"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a refused accept seated its caller: %v", err)
	}
	acc, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-rotated"}, "identity-newcomer", "Late@Example.COM")
	if err != nil {
		t.Fatalf("accept by token: %v", err)
	}
	if acc.ID != inv.ID || acc.TenantID != ten.ID {
		t.Errorf("accepted = %+v", acc)
	}
	if m, err := s.GetTenantMember(ctx, ten.ID, "identity-newcomer"); err != nil || m.Role != "developer" {
		t.Fatalf("member after token accept = %+v (%v)", m, err)
	}
	// Named refusals: second redemption, refresh of an accepted invite, unknown
	// and expired tokens.
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-rotated"}, "identity-other", "late@example.com"); !errors.Is(err, ErrConflict) {
		t.Errorf("second redemption: want ErrConflict, got %v", err)
	}
	if _, err := s.RefreshInvite(ctx, ten.ID, inv.ID, "tok-y", fresh); !errors.Is(err, ErrNotFound) {
		t.Errorf("refresh accepted invite: want ErrNotFound, got %v", err)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-ghost"}, "identity-x", "x@example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown token: want ErrNotFound, got %v", err)
	}
	if _, err := s.CreateInvite(ctx, ten.ID, "expired@example.com", "developer", "tok-exp", "admin-1", time.Now().Add(-time.Minute)); err != nil {
		t.Fatalf("create expired invite: %v", err)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-exp"}, "identity-x", "expired@example.com"); !errors.Is(err, ErrConflict) {
		t.Errorf("expired token: want ErrConflict, got %v", err)
	}

	// Plan-seat refusal: a full Hobby workspace refuses the redemption, named.
	hobby, err := s.CreateWorkspace(ctx, "solo", PlanHobby, "owner-1")
	if err != nil {
		t.Fatalf("create hobby workspace: %v", err)
	}
	if _, err := s.CreateInvite(ctx, hobby.ID, "second@example.com", "admin", "tok-full", "owner-1", time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("create hobby invite: %v", err)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-full"}, "identity-second", "second@example.com"); !errors.Is(err, ErrConflict) {
		t.Errorf("full hobby workspace: want ErrConflict, got %v", err)
	}
}

// TestClaimShellNonce verifies the cross-replica web-shell single-use claim
// (w1/042 L7) against a real database: first claim wins, a second claim of the
// same nonce loses (any replica — it's one table), and expired rows are pruned
// by the next claim rather than accreting.
func TestClaimShellNonce(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE shell_ticket_nonces`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	exp := time.Now().Add(90 * time.Second)
	if ok, err := s.ClaimShellNonce(ctx, "nonce-1", exp); err != nil || !ok {
		t.Fatalf("first claim = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := s.ClaimShellNonce(ctx, "nonce-1", exp); err != nil || ok {
		t.Fatalf("second claim = (%v, %v), want (false, nil)", ok, err)
	}

	// An expired nonce is pruned by the next claim, freeing its row (the ticket
	// itself is already unredeemable — shellticket.Verify enforces expiry).
	if _, err := pool.Exec(ctx,
		`INSERT INTO shell_ticket_nonces (nonce, expires_at) VALUES ('nonce-old', now() - interval '1 minute')`); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ClaimShellNonce(ctx, "nonce-2", exp); err != nil || !ok {
		t.Fatalf("claim after prune = (%v, %v), want (true, nil)", ok, err)
	}
	var stale int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM shell_ticket_nonces WHERE nonce = 'nonce-old'`).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if stale != 0 {
		t.Errorf("expired nonce not pruned")
	}
}

// TestCLIRefreshStore proves the hash-keyed response store round-trips exact
// bytes while live and becomes an immediate logical miss after expiry.
func TestCLIRefreshStore(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := NewPGStore(pool)
	hash := sha256.Sum256([]byte(t.Name() + time.Now().String()))
	defer func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM cli_refresh_idempotency WHERE token_hash = $1`, hash[:])
	}()

	want := cliRefreshResponse{
		Body:   []byte(`{"access_token":"access-a","refresh_token":"refresh-b"}`),
		Status: http.StatusOK,
	}
	mints := 0
	body, status, err := st.IdempotentCLIRefresh(ctx, hash, time.Minute, func(context.Context) ([]byte, int, error) {
		mints++
		return want.Body, want.Status, nil
	})
	if err != nil || status != want.Status || string(body) != string(want.Body) {
		t.Fatalf("mint = status %d body %q err %v, want status %d body %q", status, body, err, want.Status, want.Body)
	}
	// A duplicate on the SAME replica inside the TTL gets the exact bytes and
	// mints nothing further.
	body, status, err = st.IdempotentCLIRefresh(ctx, hash, time.Minute, func(context.Context) ([]byte, int, error) {
		mints++
		return want.Body, want.Status, nil
	})
	if err != nil || status != want.Status || string(body) != string(want.Body) {
		t.Fatalf("duplicate = status %d body %q err %v, want status %d body %q", status, body, err, want.Status, want.Body)
	}
	if mints != 1 {
		t.Fatalf("mints = %d, want 1 — the replica-local cache must deduplicate", mints)
	}

	// codex-security 2026-08 F2: the durable row must carry NO token material.
	// The minted response contains a live access+refresh pair; none of it may
	// be recoverable from the database.
	hit, remaining, err := getCLIRefresh(ctx, pool, hash)
	if err != nil || !hit || remaining <= 0 || remaining > time.Minute {
		t.Fatalf("get = (%v, %v, %v), want a hit with at most a minute left", hit, remaining, err)
	}
	var storedBody []byte
	if err := pool.QueryRow(ctx,
		`SELECT response_body FROM cli_refresh_idempotency WHERE token_hash = $1`, hash[:],
	).Scan(&storedBody); err != nil {
		t.Fatal(err)
	}
	if len(storedBody) != 0 {
		t.Fatalf("response_body holds %d bytes after a mint; the durable row must be a marker only — no token material at rest", len(storedBody))
	}

	// A NEW process (fresh PGStore → empty local cache) hitting the durable
	// marker re-mints rather than returning anything stored. The rotation
	// grace window makes the re-mint safe; this pins that no path tries to
	// re-serve persisted bytes.
	fresh := NewPGStore(pool)
	remint := cliRefreshResponse{Body: []byte(`{"access_token":"access-c","refresh_token":"refresh-d"}`), Status: http.StatusOK}
	body, status, err = fresh.IdempotentCLIRefresh(ctx, hash, time.Minute, func(context.Context) ([]byte, int, error) {
		return remint.Body, remint.Status, nil
	})
	if err != nil || status != remint.Status || string(body) != string(remint.Body) {
		t.Fatalf("cross-process duplicate = status %d body %q err %v, want the FRESH mint's bytes", status, body, err)
	}

	if _, err := pool.Exec(ctx,
		`UPDATE cli_refresh_idempotency SET expires_at = now() - interval '1 second' WHERE token_hash = $1`, hash[:],
	); err != nil {
		t.Fatalf("expire: %v", err)
	}
	if got, _, err := getCLIRefresh(ctx, pool, hash); err != nil || got {
		t.Fatalf("get expired = (%v, %v), want miss", got, err)
	}

	// A fresh mint performs the bounded physical sweep. The logical expiry
	// above is immediate; this assertion proves expired rows do not accumulate.
	sweepHash := sha256.Sum256([]byte(t.Name() + "-sweep-" + time.Now().String()))
	defer func() {
		_, _ = pool.Exec(context.Background(),
			`DELETE FROM cli_refresh_idempotency WHERE token_hash = $1`, sweepHash[:])
	}()
	if _, _, err := st.IdempotentCLIRefresh(ctx, sweepHash, time.Minute, func(context.Context) ([]byte, int, error) {
		return []byte(`{"access_token":"sweep","refresh_token":"sweep"}`), http.StatusOK, nil
	}); err != nil {
		t.Fatalf("mint triggering sweep: %v", err)
	}
	var stale int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM cli_refresh_idempotency WHERE token_hash = $1`, hash[:],
	).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if stale != 0 {
		t.Fatal("expired CLI refresh row survived the bounded sweep")
	}
}

// TestCLIRefreshBytesEndWithTheirMarker: this process serves a minted response
// again only while the durable marker of its first mint lives, and holds it no
// longer than that.
func TestCLIRefreshBytesEndWithTheirMarker(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	digest := func(t *testing.T, name string) [sha256.Size]byte {
		t.Helper()
		hash := sha256.Sum256([]byte(t.Name() + name + time.Now().String()))
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(),
				`DELETE FROM cli_refresh_idempotency WHERE token_hash = $1`, hash[:])
		})
		return hash
	}
	// refresh asks st for hash's response; next is what the token endpoint
	// answers when it is asked. It returns the body served.
	refresh := func(t *testing.T, st *PGStore, hash [sha256.Size]byte, next string) string {
		t.Helper()
		body, status, err := st.IdempotentCLIRefresh(ctx, hash, time.Minute, func(context.Context) ([]byte, int, error) {
			return []byte(next), http.StatusOK, nil
		})
		if err != nil || status != http.StatusOK {
			t.Fatalf("refresh = status %d, err %v", status, err)
		}
		return string(body)
	}
	markerEndsIn := func(t *testing.T, hash [sha256.Size]byte, d time.Duration) {
		t.Helper()
		if _, err := pool.Exec(ctx,
			`UPDATE cli_refresh_idempotency SET expires_at = clock_timestamp() + ($2::bigint * interval '1 microsecond') WHERE token_hash = $1`,
			hash[:], d.Microseconds(),
		); err != nil {
			t.Fatal(err)
		}
	}
	// ahead moves the clock of st's local cache, and not Postgres's.
	ahead := func(st *PGStore, d time.Duration) {
		st.cliRefreshLocal.Now = func() time.Time { return time.Now().Add(d) }
	}
	held := func(st *PGStore) int {
		n := 0
		st.cliRefreshLocal.DeleteIf(func(cliRefreshResponse) bool { n++; return false })
		return n
	}

	t.Run("an ended marker asks the token endpoint again", func(t *testing.T) {
		st, hash := NewPGStore(pool), digest(t, "")
		refresh(t, st, hash, "first")
		markerEndsIn(t, hash, -time.Second)
		if got := refresh(t, st, hash, "second"); got != "second" {
			t.Fatalf("served %q after its marker ended, want a new answer", got)
		}
		if got := refresh(t, st, hash, "third"); got != "second" {
			t.Fatalf("duplicate of the new mint served %q, want its bytes", got)
		}
	})

	t.Run("an ended marker drops the bytes though the mint is refused", func(t *testing.T) {
		st, hash := NewPGStore(pool), digest(t, "")
		refresh(t, st, hash, "first")
		markerEndsIn(t, hash, -time.Second)
		body, status, err := st.IdempotentCLIRefresh(ctx, hash, time.Minute, func(context.Context) ([]byte, int, error) {
			return []byte("refused"), http.StatusBadRequest, nil
		})
		if err != nil || status != http.StatusBadRequest || string(body) != "refused" {
			t.Fatalf("refresh = status %d body %q err %v, want the endpoint's refusal", status, body, err)
		}
		if n := held(st); n != 0 {
			t.Fatalf("%d responses still held, want 0", n)
		}
	})

	t.Run("the bytes last one TTL here", func(t *testing.T) {
		st, hash := NewPGStore(pool), digest(t, "")
		refresh(t, st, hash, "first")
		ahead(st, 50*time.Second)
		if got := refresh(t, st, hash, "second"); got != "first" {
			t.Fatalf("served %q inside the TTL, want the first bytes", got)
		}
		ahead(st, 61*time.Second)
		if got := refresh(t, st, hash, "second"); got != "second" {
			t.Fatalf("served %q past the TTL, want a new answer", got)
		}
	})

	t.Run("a mint under another replica's marker ends with that marker", func(t *testing.T) {
		first, other, hash := NewPGStore(pool), NewPGStore(pool), digest(t, "")
		refresh(t, first, hash, "first")
		markerEndsIn(t, hash, 30*time.Second)
		if got := refresh(t, other, hash, "second"); got != "second" {
			t.Fatalf("the other replica served %q, want its own mint", got)
		}
		ahead(other, 10*time.Second)
		if got := refresh(t, other, hash, "third"); got != "second" {
			t.Fatalf("served %q while the marker lives, want the bytes minted here", got)
		}
		ahead(other, 31*time.Second)
		if got := refresh(t, other, hash, "third"); got != "third" {
			t.Fatalf("served %q past the marker's end, want a new answer", got)
		}
	})

	t.Run("a mint drops every response past its expiry", func(t *testing.T) {
		st := NewPGStore(pool)
		for i := range 5 {
			refresh(t, st, digest(t, fmt.Sprint(i)), "old")
		}
		if n := held(st); n != 5 {
			t.Fatalf("%d live responses held, want 5", n)
		}
		ahead(st, 61*time.Second)
		refresh(t, st, digest(t, "new"), "new")
		if n := held(st); n != 1 {
			t.Fatalf("%d responses held, want only the new one", n)
		}
	})
}

// TestCheckOwnership verifies that CheckOwnership returns nil when all
// public-schema tables are owned by the connecting role (the normal post-
// migration state), and returns an error when a table has drifted to a
// different owner (the tenant_invites incident, w1/m26 t006).
func TestCheckOwnership(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Normal post-migration state: all tables owned by the current user.
	if err := CheckOwnership(ctx, pool); err != nil {
		t.Fatalf("clean ownership check failed: %v", err)
	}

	// Simulate drift: create a throwaway role, transfer a table's owner, verify
	// CheckOwnership catches it. Skipped if the test user lacks SUPERUSER/CREATEROLE.
	const driftRole = "bex_ownership_test_role"
	if _, err := pool.Exec(ctx, `CREATE ROLE `+driftRole); err != nil {
		t.Skipf("cannot create role (no privilege): %v", err)
	}
	defer func() {
		_, _ = pool.Exec(ctx, `ALTER TABLE tenants OWNER TO CURRENT_USER`)
		_, _ = pool.Exec(ctx, `DROP ROLE IF EXISTS `+driftRole)
	}()
	if _, err := pool.Exec(ctx, `ALTER TABLE tenants OWNER TO `+driftRole); err != nil {
		t.Skipf("cannot change table owner: %v", err)
	}
	if err := CheckOwnership(ctx, pool); err == nil {
		t.Error("CheckOwnership returned nil with misowned table, want error")
	}
}

// TestAcceptInviteRespectsPlanLimits pins the fix for the plan-limit bypass this
// milestone (w6/m13) proved on real prod: a workspace on Pro invites a second
// member (and a `developer`), then downgrades to Hobby. ChangePlan's guards
// count ACCEPTED members, so the downgrade succeeds with the invites still
// pending; when the invitee accepted, the accept path used to redeem them
// unconditionally — leaving a Hobby workspace (cap: 1 member) with 2 members.
// Accept now enforces the workspace's current plan (ErrInvitePlanLimit) and
// leaves a violating invite pending, so it can be accepted once the workspace
// upgrades again.
func TestAcceptInviteRespectsPlanLimits(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)
	exp := time.Now().Add(24 * time.Hour)

	// A Pro workspace invites a 2nd member (admin) and a developer — both legal on Pro.
	ten, err := s.CreateWorkspace(ctx, "acme", PlanPro, "admin-1")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if _, err := s.CreateInvite(ctx, ten.ID, "seat@example.com", "admin", "tok-seat", "admin-1", exp); err != nil {
		t.Fatalf("invite seat: %v", err)
	}
	if _, err := s.CreateInvite(ctx, ten.ID, "dev@example.com", "developer", "tok-dev", "admin-1", exp); err != nil {
		t.Fatalf("invite dev: %v", err)
	}

	// ...then downgrades to Hobby (cap: 1 member) while both are pending.
	if _, err := s.UpdateTenantPlan(ctx, ten.ID, PlanHobby); err != nil {
		t.Fatalf("downgrade: %v", err)
	}

	// The 2nd seat must NOT be redeemed: it would put the Hobby workspace at 2 members.
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-seat"}, "identity-seat", "seat@example.com"); !errors.Is(err, ErrInvitePlanLimit) {
		t.Errorf("hobby workspace redeemed a 2nd member: %v, want ErrInvitePlanLimit (member cap 1)", err)
	}
	if _, err := s.GetTenantMember(ctx, ten.ID, "identity-seat"); !errors.Is(err, ErrNotFound) {
		t.Errorf("seat became a member of a full Hobby workspace: %v", err)
	}

	// The developer invite must NOT be redeemed either: Hobby offers the role
	// (w10/073), but its one seat is taken.
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-dev"}, "identity-dev", "dev@example.com"); !errors.Is(err, ErrInvitePlanLimit) {
		t.Errorf("hobby workspace redeemed a developer: %v, want ErrInvitePlanLimit (member cap 1)", err)
	}

	// Both invites stay pending (not consumed) so they can self-heal on upgrade.
	if pending, err := s.ListInvites(ctx, ten.ID); err != nil || len(pending) != 2 {
		t.Fatalf("pending after refused accepts = %d (%v), want 2 (left redeemable)", len(pending), err)
	}

	// Upgrading back to Pro lets the very same invites be accepted.
	if _, err := s.UpdateTenantPlan(ctx, ten.ID, PlanPro); err != nil {
		t.Fatalf("upgrade: %v", err)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-seat"}, "identity-seat", "seat@example.com"); err != nil {
		t.Fatalf("accept after upgrade: %v", err)
	}
	if m, err := s.GetTenantMember(ctx, ten.ID, "identity-seat"); err != nil || m.Role != "admin" {
		t.Errorf("redeemed role = %q (%v), want admin", m.Role, err)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-dev"}, "identity-dev", "dev@example.com"); err != nil {
		t.Fatalf("accept developer after upgrade: %v", err)
	}

	// An invite that only UPGRADES an existing member's role takes no new seat, so
	// it redeems even on a plan whose member cap is already met.
	solo, err := s.CreateWorkspace(ctx, "solo", PlanHobby, "identity-solo")
	if err != nil {
		t.Fatalf("create hobby workspace: %v", err)
	}
	if _, err := s.CreateInvite(ctx, solo.ID, "solo@example.com", "admin", "tok-solo", "identity-solo", exp); err != nil {
		t.Fatalf("invite solo: %v", err)
	}
	if _, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-solo"}, "identity-solo", "solo@example.com"); err != nil {
		t.Errorf("self re-invite on a full Hobby workspace: %v, want accepted (role change, no new seat)", err)
	}
}

// TestDefaultWorkspaceIsTheOldestMembership is w6/m14's t001 against a real
// database: with two memberships, the bare join returned an arbitrary row (the
// w6/m11 field bug — a caller's "current workspace" could differ call to call).
// The default workspace is now the OLDEST membership, stably.
func TestDefaultWorkspaceIsTheOldestMembership(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	// Two workspaces for one subject. CreateWorkspace writes the tenant + the
	// owner's membership in one transaction, so "older workspace" == "older
	// membership" here — the ordinary case (a second workspace created later).
	older, err := s.CreateWorkspace(ctx, "older", PlanHobby, "dana")
	if err != nil {
		t.Fatalf("create older: %v", err)
	}
	newer, err := s.CreateWorkspace(ctx, "newer", PlanHobby, "dana")
	if err != nil {
		t.Fatalf("create newer: %v", err)
	}

	// Repeated calls must all give the SAME answer — the point of the ORDER BY.
	// (Without it this passed or failed on Postgres' whim, which is exactly how
	// it shipped and then misbehaved in production.)
	for i := range 10 {
		got, err := s.TenantForIdentity(ctx, "dana")
		if err != nil {
			t.Fatalf("TenantForIdentity (call %d): %v", i, err)
		}
		if got.ID != older.ID {
			t.Fatalf("call %d: default workspace = %s (%s), want the OLDEST membership %s (%s)",
				i, got.Name, got.ID, older.Name, older.ID)
		}
	}

	// IsMember answers for BOTH workspaces — the gate that lets a caller name
	// the newer one explicitly (ownerId) even though it is not their default.
	for _, w := range []Tenant{older, newer} {
		member, err := s.IsMember(ctx, "dana", w.ID)
		if err != nil {
			t.Fatalf("IsMember(%s): %v", w.Name, err)
		}
		if !member {
			t.Errorf("IsMember(dana, %s) = false, want true", w.Name)
		}
	}
	// A workspace she does not belong to, and one that does not exist at all:
	// both false, no error — "you may not act there", not a leak of existence.
	stranger, err := s.CreateWorkspace(ctx, "stranger", PlanHobby, "eve")
	if err != nil {
		t.Fatalf("create stranger: %v", err)
	}
	for _, id := range []string{stranger.ID, "tea-does-not-exist"} {
		member, err := s.IsMember(ctx, "dana", id)
		if err != nil {
			t.Errorf("IsMember(dana, %s): %v", id, err)
		}
		if member {
			t.Errorf("IsMember(dana, %s) = true, want false", id)
		}
	}
}

// TestNotificationSettings (w3/m9) exercises the deploy-notification store
// path: a member with no row gets the default (both true) via
// ListNotifyRecipients' COALESCE, an explicit Upsert overrides it for that
// member only, and a second Upsert updates in place rather than duplicating
// (the (tenant_id, subject) unique index).
func TestNotificationSettings(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	ten, err := s.CreateWorkspace(ctx, "acme", PlanPro, "admin-1")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	if err := s.AddMember(ctx, "bob", ten.ID, "developer"); err != nil {
		t.Fatalf("add member: %v", err)
	}

	// No explicit row for either member yet: GetNotificationSettings is
	// ErrNotFound (the service layer applies the default), but
	// ListNotifyRecipients already resolves the default for both.
	if _, err := s.GetNotificationSettings(ctx, ten.ID, "admin-1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("get with no row: want ErrNotFound, got %v", err)
	}
	recipients, err := s.ListNotifyRecipients(ctx, ten.ID)
	if err != nil || len(recipients) != 2 {
		t.Fatalf("recipients = %d (%v), want 2", len(recipients), err)
	}
	for _, r := range recipients {
		if r.DeployStarted || r.DeploySucceeded || !r.DeployFailed {
			t.Errorf("recipient %s defaults = (%v,%v,%v), want (false,false,true)", r.Subject, r.DeployStarted, r.DeploySucceeded, r.DeployFailed)
		}
	}

	// bob opts out of start and success emails only.
	got, err := s.UpsertNotificationSettings(ctx, ten.ID, "bob", false, false, true)
	if err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if got.DeployStarted || got.DeploySucceeded || !got.DeployFailed {
		t.Errorf("upserted = (%v,%v,%v), want (false,false,true)", got.DeployStarted, got.DeploySucceeded, got.DeployFailed)
	}
	if got, err := s.GetNotificationSettings(ctx, ten.ID, "bob"); err != nil || got.DeployStarted || got.DeploySucceeded || !got.DeployFailed {
		t.Errorf("get after upsert = %+v (%v), want (false,false,true)", got, err)
	}
	// admin-1 is untouched — still the default via the join.
	recipients, err = s.ListNotifyRecipients(ctx, ten.ID)
	if err != nil || len(recipients) != 2 {
		t.Fatalf("recipients after upsert = %d (%v), want 2", len(recipients), err)
	}
	for _, r := range recipients {
		switch r.Subject {
		case "bob":
			if r.DeployStarted || r.DeploySucceeded || !r.DeployFailed {
				t.Errorf("bob recipient = (%v,%v,%v), want (false,false,true)", r.DeployStarted, r.DeploySucceeded, r.DeployFailed)
			}
		case "admin-1":
			if r.DeployStarted || r.DeploySucceeded || !r.DeployFailed {
				t.Errorf("admin-1 recipient = (%v,%v,%v), want (false,false,true) (default, unmodified)", r.DeployStarted, r.DeploySucceeded, r.DeployFailed)
			}
		}
	}

	// Native push policy extends this same row. Updating it preserves bob's
	// existing email booleans, and a later email update preserves the JSONB
	// document in turn.
	pushPolicy := json.RawMessage(`{"enabled":false,"events":[],"minimumUrgency":"important","timeZone":"UTC","workingHours":[],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`)
	pushRow, err := s.UpsertNotificationPushPolicy(ctx, ten.ID, "bob", pushPolicy)
	if err != nil {
		t.Fatalf("upsert push policy: %v", err)
	}
	if pushRow.DeployStarted || pushRow.DeploySucceeded || !pushRow.DeployFailed {
		t.Fatalf("push upsert changed email settings: %+v", pushRow)
	}
	var wantPush, gotPush any
	if err := json.Unmarshal(pushPolicy, &wantPush); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(pushRow.PushPolicy, &gotPush); err != nil {
		t.Fatalf("stored push policy: %v", err)
	}
	if !reflect.DeepEqual(gotPush, wantPush) {
		t.Fatalf("stored push policy = %s, want %s", pushRow.PushPolicy, pushPolicy)
	}

	// A second upsert updates the same row (unique index), not a duplicate.
	if _, err := s.UpsertNotificationSettings(ctx, ten.ID, "bob", true, true, false); err != nil {
		t.Fatalf("re-upsert: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notification_settings WHERE tenant_id = $1 AND subject = 'bob'`, ten.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("rows for bob = %d, want 1 (upsert, not insert)", n)
	}
	if got, err := s.GetNotificationSettings(ctx, ten.ID, "bob"); err != nil || !got.DeployStarted || !got.DeploySucceeded || got.DeployFailed {
		t.Errorf("get after re-upsert = %+v (%v), want (true,true,false)", got, err)
	} else {
		var afterEmail any
		if err := json.Unmarshal(got.PushPolicy, &afterEmail); err != nil || !reflect.DeepEqual(afterEmail, wantPush) {
			t.Errorf("email update changed push policy = %s (%v)", got.PushPolicy, err)
		}
	}

	// Deleting the workspace cascades its notification_settings rows.
	if err := s.DeleteTenant(ctx, ten.ID); err != nil {
		t.Fatalf("delete tenant: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM notification_settings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("notification_settings after tenant delete = %d, want 0 (cascade)", n)
	}
}

// TestSandboxKeyMintIdempotentAndResolves exercises the per-workspace OpenSandbox
// tenant key (m32 t006): one key per workspace, race-safe minting, and the
// reverse key→workspace lookup the tenant-provider endpoint serves.
func TestSandboxKeyMintIdempotentAndResolves(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	// The workspace_id FK (migration 0056) requires real tenant rows, so the key
	// dies with its workspace instead of outliving it (w1/m61).
	tenA, err := s.CreateWorkspace(ctx, "sbxkey-a", PlanPro, "sbxkey-owner-a")
	if err != nil {
		t.Fatalf("create workspace a: %v", err)
	}
	tenB, err := s.CreateWorkspace(ctx, "sbxkey-b", PlanPro, "sbxkey-owner-b")
	if err != nil {
		t.Fatalf("create workspace b: %v", err)
	}

	// First mint returns a key; repeat mint returns the SAME key (idempotent).
	k1, err := s.SandboxKeyForWorkspace(ctx, tenA.ID)
	if err != nil {
		t.Fatalf("first mint: %v", err)
	}
	if k1 == "" {
		t.Fatal("empty key")
	}
	// Every sandbox verb asks for the key, so a repeat reads it without
	// rewriting the row (w5/087): the row version is unchanged.
	rowVersion := func() string {
		t.Helper()
		var xmin string
		if err := pool.QueryRow(ctx, `SELECT xmin::text FROM sandbox_tenant_keys WHERE workspace_id = $1`, tenA.ID).Scan(&xmin); err != nil {
			t.Fatal(err)
		}
		return xmin
	}
	minted := rowVersion()
	k2, err := s.SandboxKeyForWorkspace(ctx, tenA.ID)
	if err != nil {
		t.Fatalf("repeat call: %v", err)
	}
	if k1 != k2 {
		t.Errorf("repeat mint diverged: %q vs %q", k1, k2)
	}
	if again := rowVersion(); again != minted {
		t.Errorf("repeat call rewrote the key row: xmin %s → %s", minted, again)
	}

	// A different workspace gets a distinct key.
	kb, err := s.SandboxKeyForWorkspace(ctx, tenB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kb == k1 {
		t.Error("distinct workspaces must get distinct keys")
	}

	// Reverse lookup resolves the key back to its workspace; unknown → ErrNotFound.
	ws, err := s.WorkspaceForSandboxKey(ctx, k1)
	if err != nil || ws != tenA.ID {
		t.Errorf("resolve k1 = %q err %v, want %q", ws, err, tenA.ID)
	}
	if _, err := s.WorkspaceForSandboxKey(ctx, "osk-nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown key err = %v, want ErrNotFound", err)
	}

	// Lookup-only resolver (w1/m61): returns the minted key WITHOUT minting, and
	// reports found=false for a workspace that never created a sandbox — the seam
	// the workspace-delete purger uses to find the key to tear sandboxes down.
	gotKey, found, err := s.SandboxKeyLookup(ctx, tenA.ID)
	if err != nil || !found || gotKey != k1 {
		t.Errorf("SandboxKeyLookup(a) = %q found=%v err=%v, want %q true nil", gotKey, found, err, k1)
	}
	if gotKey, found, err := s.SandboxKeyLookup(ctx, "tea-never"); err != nil || found || gotKey != "" {
		t.Errorf("SandboxKeyLookup(unknown) = %q found=%v err=%v, want \"\" false nil", gotKey, found, err)
	}

	// Concurrent first-mints for a fresh workspace converge to one key: they can
	// all miss the read-first check, and UNIQUE(workspace_id) + ON CONFLICT
	// converges them.
	tenRace, err := s.CreateWorkspace(ctx, "sbxkey-race", PlanPro, "sbxkey-owner-race")
	if err != nil {
		t.Fatalf("create workspace race: %v", err)
	}
	const n = 20
	keys := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			k, err := s.SandboxKeyForWorkspace(ctx, tenRace.ID)
			if err != nil {
				t.Errorf("concurrent mint %d: %v", i, err)
				return
			}
			keys[i] = k
		}(i)
	}
	wg.Wait()
	for i, k := range keys {
		if k != keys[0] {
			t.Fatalf("concurrent mints diverged: 0=%q %d=%q", keys[0], i, k)
		}
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM sandbox_tenant_keys WHERE workspace_id = $1`, tenRace.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("race key rows = %d, want 1", count)
	}
}

// TestSandboxKeyCascadesOnTenantDelete proves migration 0056's ON DELETE CASCADE:
// deleting a workspace drops its sandbox tenant key so a stale key can no longer
// resolve to a dead tenant, closing the w1/m61 orphaned-credential gap.
func TestSandboxKeyCascadesOnTenantDelete(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)

	ten, err := s.CreateWorkspace(ctx, "sbxkey-cascade", PlanPro, "sbxkey-cascade-owner")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	key, err := s.SandboxKeyForWorkspace(ctx, ten.ID)
	if err != nil {
		t.Fatalf("mint key: %v", err)
	}
	// The key resolves both ways while the workspace lives.
	if _, found, err := s.SandboxKeyLookup(ctx, ten.ID); err != nil || !found {
		t.Fatalf("pre-delete lookup found=%v err=%v, want true", found, err)
	}
	if ws, err := s.WorkspaceForSandboxKey(ctx, key); err != nil || ws != ten.ID {
		t.Fatalf("pre-delete resolve = %q err=%v, want %q", ws, err, ten.ID)
	}

	if err := s.DeleteTenant(ctx, ten.ID); err != nil {
		t.Fatalf("delete tenant: %v", err)
	}

	// The FK cascade dropped the key row: neither direction resolves anymore.
	if gotKey, found, err := s.SandboxKeyLookup(ctx, ten.ID); err != nil || found || gotKey != "" {
		t.Errorf("post-delete lookup = %q found=%v err=%v, want \"\" false nil", gotKey, found, err)
	}
	if _, err := s.WorkspaceForSandboxKey(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Errorf("post-delete resolve err = %v, want ErrNotFound", err)
	}
}

// TestPGGroupingTxRollsBackPartialSets proves w8/m20 t001's whole point: a
// grouping apply that fails mid-loop persists NOTHING from that sync.
func TestPGGroupingTxRollsBackPartialSets(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &PGStore{Pool: pool}
	ten, err := s.CreateTenant(ctx, "grouping-tx", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	tenant := ten.ID

	injected := fmt.Errorf("injected mid-loop failure")
	err = s.RunGroupingTx(ctx, func(g GroupingStore) error {
		p1, err := g.CreateProject(ctx, tenant, "tx-alpha")
		if err != nil {
			return err
		}
		if _, err := g.CreateEnvironment(ctx, p1.ID, tenant, "staging"); err != nil {
			return err
		}
		if _, err := g.CreateProject(ctx, tenant, "tx-beta"); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("RunGroupingTx error = %v, want the injected failure", err)
	}
	projects, environments, err := s.CountWorkspaceGroupings(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	if projects != 0 || environments != 0 {
		t.Fatalf("rolled-back sync persisted rows: %d projects, %d environments", projects, environments)
	}

	// A successful run commits everything it wrote.
	if err := s.RunGroupingTx(ctx, func(g GroupingStore) error {
		p, err := g.CreateProject(ctx, tenant, "tx-alpha")
		if err != nil {
			return err
		}
		_, err = g.CreateEnvironment(ctx, p.ID, tenant, "staging")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if projects, environments, _ = s.CountWorkspaceGroupings(ctx, tenant); projects != 1 || environments != 1 {
		t.Fatalf("committed sync counts = %d projects, %d environments", projects, environments)
	}
}

// TestPGReclaimEmptyBlueprintGroupings proves the disconnect sweep deletes
// only empty, unreferenced groupings (w8/m20 t004): a populated environment
// (an apps member, an env group, w4/m232, or a sandbox group, w22/030) and a
// CR-referenced one survive;
// the reclaimed project goes only once it is empty of environments and
// members.
func TestPGReclaimEmptyBlueprintGroupings(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	s := &PGStore{Pool: pool}
	ten, err := s.CreateTenant(ctx, "grouping-reclaim", PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	tenant := ten.ID

	empty, err := s.CreateProject(ctx, tenant, "rc-empty")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEnvironment(ctx, empty.ID, tenant, "staging"); err != nil {
		t.Fatal(err)
	}
	populated, err := s.CreateProject(ctx, tenant, "rc-populated")
	if err != nil {
		t.Fatal(err)
	}
	popEnv, err := s.CreateEnvironment(ctx, populated.ID, tenant, "production")
	if err != nil {
		t.Fatal(err)
	}
	app, err := s.CreateApp(ctx, App{TenantID: tenant, Name: "rc-web", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetEnvironmentServices(ctx, popEnv.ID, populated.ID, tenant, []string{app.ID}, nil); err != nil {
		t.Fatal(err)
	}
	referenced, err := s.CreateProject(ctx, tenant, "rc-referenced")
	if err != nil {
		t.Fatal(err)
	}
	refEnv, err := s.CreateEnvironment(ctx, referenced.ID, tenant, "production")
	if err != nil {
		t.Fatal(err)
	}
	grouped, err := s.CreateProject(ctx, tenant, "rc-grouped")
	if err != nil {
		t.Fatal(err)
	}
	groupEnv, err := s.CreateEnvironment(ctx, grouped.ID, tenant, "production")
	if err != nil {
		t.Fatal(err)
	}
	group := newEnvGroupRow(tenant, "rc-shared")
	group.EnvironmentID = groupEnv.ID
	if _, err := s.InsertEnvGroup(ctx, group); err != nil {
		t.Fatal(err)
	}
	sandboxed, err := s.CreateProject(ctx, tenant, "rc-sandboxed")
	if err != nil {
		t.Fatal(err)
	}
	sandboxEnv, err := s.CreateEnvironment(ctx, sandboxed.ID, tenant, "production")
	if err != nil {
		t.Fatal(err)
	}
	sandboxGroup, err := s.CreateSandboxGroup(ctx, tenant, "rc-agents", SandboxGroupRegion, sandboxEnv.ID, 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	buildSourced, err := s.CreateProject(ctx, tenant, "rc-build-sourced")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateEnvironment(ctx, buildSourced.ID, tenant, "staging"); err != nil {
		t.Fatal(err)
	}
	bdsID := ids.New(ids.BuildSource)
	bds, err := s.CreateApp(ctx, App{
		ID:             bdsID,
		TenantID:       tenant,
		Name:           bdsID,
		DisplayName:    "rc-builder",
		Type:           TypeBuildSource,
		Image:          "docker.io/traefik/whoami:latest",
		ScopeProjectID: buildSourced.ID,
		Port:           80,
		Replicas:       1,
		Tier:           "free",
	})
	if err != nil {
		t.Fatal(err)
	}

	pairs := []GroupingPair{
		{Project: "rc-empty", Environment: "staging"},
		{Project: "rc-populated", Environment: "production"},
		{Project: "rc-referenced", Environment: "production"},
		{Project: "rc-grouped", Environment: "production"},
		{Project: "rc-sandboxed", Environment: "production"},
		{Project: "rc-build-sourced", Environment: "staging"},
		{Project: "rc-missing", Environment: "gone"},
	}
	removedEnvs, removedProjects, err := s.ReclaimEmptyBlueprintGroupings(ctx, tenant, pairs,
		map[string]bool{refEnv.ID: true}, map[string]bool{referenced.ID: true})
	if err != nil {
		t.Fatal(err)
	}
	// Each removed row names its id and name, for the disconnect's
	// DeleteEnvironmentEvent and DeleteProjectEvent rows (w37/012).
	var removedEnvNames []string
	for _, e := range removedEnvs {
		project := map[string]string{empty.ID: "rc-empty", buildSourced.ID: "rc-build-sourced"}[e.ProjectID]
		if !strings.HasPrefix(e.ID, "env-") || e.TenantID != tenant {
			t.Errorf("removed environment %+v names no stored env- id in %s", e, tenant)
		}
		removedEnvNames = append(removedEnvNames, project+"/"+e.Name)
	}
	if !slices.Equal(removedEnvNames, []string{"rc-empty/staging", "rc-build-sourced/staging"}) {
		t.Fatalf("removed environments = %+v", removedEnvs)
	}
	if len(removedProjects) != 1 || removedProjects[0] != (Project{ID: empty.ID, TenantID: tenant, Name: "rc-empty"}) {
		t.Fatalf("removed projects = %+v, want only rc-empty (%s)", removedProjects, empty.ID)
	}
	// Survivors intact: the populated environment and the CR-referenced one.
	if _, err := s.GetEnvironment(ctx, popEnv.ID); err != nil {
		t.Fatalf("populated environment must survive: %v", err)
	}
	if _, err := s.GetEnvironment(ctx, refEnv.ID); err != nil {
		t.Fatalf("referenced environment must survive: %v", err)
	}
	if _, err := s.GetProject(ctx, populated.ID); err != nil {
		t.Fatalf("populated project must survive: %v", err)
	}
	if _, err := s.GetProject(ctx, buildSourced.ID); err != nil {
		t.Fatalf("project scoping a build source must survive reclaim (w31/309): %v", err)
	}
	if got, err := s.GetApp(ctx, bds.ID); err != nil || got.ScopeProjectID != buildSourced.ID {
		t.Fatalf("scoped build source = (%+v, %v), want ScopeProjectID %q preserved", got, err, buildSourced.ID)
	}
	if ids, err := s.ListBuildSourcesForProject(ctx, buildSourced.ID); err != nil || !slices.Equal(ids, []string{bds.ID}) {
		t.Fatalf("ListBuildSourcesForProject = (%v, %v), want [%s]", ids, err, bds.ID)
	}
	if err := s.DeleteProject(ctx, buildSourced.ID); !errors.Is(err, ErrProjectHasBuildSources) {
		t.Fatalf("DeleteProject while scoped build source exists = %v, want ErrProjectHasBuildSources", err)
	}
	if err := s.DeleteApp(ctx, bds.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject(ctx, buildSourced.ID); err != nil {
		t.Fatalf("DeleteProject after scoped build source removed: %v", err)
	}
	if g, err := s.GetEnvGroup(ctx, group.ID); err != nil || g.EnvironmentID != groupEnv.ID {
		t.Fatalf("an env group's environment must survive with the group in it: %+v, %v", g, err)
	}
	if g, err := s.SandboxGroup(ctx, tenant, sandboxGroup.ID); err != nil || g.EnvironmentID != sandboxEnv.ID {
		t.Fatalf("a sandbox group's environment must survive with the group in it: %+v, %v", g, err)
	}
}

// TestRedeemingAnInviteNeverRerolesAnExistingMember is w1/m82's regression
// against a real database. Redemption used to upsert
// `ON CONFLICT ... DO UPDATE SET role = EXCLUDED.role`, so a pending invite for
// someone who already belonged to the workspace rewrote their role the next
// time the auth gate ran — inviting an established ADMIN at the default role
// silently demoted them, with the UI reporting only "Invitation sent".
// Redemption now creates memberships and never re-roles one; the invite is
// still marked accepted (so it stops lingering) and the returned invite carries
// the EFFECTIVE role, which is what the caller writes into OpenFGA — so the row
// and the tuple cannot disagree.
func TestRedeemingAnInviteNeverRerolesAnExistingMember(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)
	exp := time.Now().Add(24 * time.Hour)

	// Scale offers the full role ladder, so nothing here is refused by the plan.
	ten, err := s.CreateWorkspace(ctx, "acme", PlanScale, "identity-admin")
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	// The workspace creator is an admin; confirm the starting point.
	if m, err := s.GetTenantMember(ctx, ten.ID, "identity-admin"); err != nil || m.Role != "admin" {
		t.Fatalf("creator role = %q (%v), want admin", m.Role, err)
	}

	// An admin "invites" that established member again at a LOWER role — the
	// exact sequence that demoted a live admin.
	if _, err := s.CreateInvite(ctx, ten.ID, "boss@example.com", "developer", "tok-demote", "identity-admin", exp); err != nil {
		t.Fatalf("invite existing member: %v", err)
	}
	accepted, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-demote"}, "identity-admin", "boss@example.com")
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	// The invite is consumed (no dangling pending row) ...
	if pending, _ := s.PendingInvitesForEmail(ctx, "boss@example.com"); len(pending) != 0 {
		t.Fatalf("pending = %d, want 0 (the invite is still redeemed)", len(pending))
	}
	// ... but the membership keeps its role.
	m, err := s.GetTenantMember(ctx, ten.ID, "identity-admin")
	if err != nil {
		t.Fatalf("get member: %v", err)
	}
	if m.Role != "admin" {
		t.Errorf("role after redeeming a lower-role invite = %q, want admin (redemption must never re-role a member)", m.Role)
	}
	// The reported role is the EFFECTIVE one, so the OpenFGA tuple the caller
	// writes from it matches the row rather than granting the invited role.
	if accepted.Role != "admin" {
		t.Errorf("accepted invite role = %q, want the effective admin (row/tuple must agree)", accepted.Role)
	}

	// A genuinely new invitee still joins with exactly the invited role.
	if _, err := s.CreateInvite(ctx, ten.ID, "newcomer@example.com", "developer", "tok-new", "identity-admin", exp); err != nil {
		t.Fatalf("invite newcomer: %v", err)
	}
	newAccepted, err := s.AcceptInvite(ctx, InviteRef{Token: "tok-new"}, "identity-newcomer", "newcomer@example.com")
	if err != nil {
		t.Fatalf("redeem newcomer: %v", err)
	}
	if m, err := s.GetTenantMember(ctx, ten.ID, "identity-newcomer"); err != nil || m.Role != "developer" {
		t.Errorf("newcomer role = %q (%v), want developer", m.Role, err)
	}
	if newAccepted.Role != "developer" {
		t.Errorf("accepted newcomer role = %q, want developer", newAccepted.Role)
	}

	// Accepting by id runs the same redeemInvite, so it holds the same line:
	// an invite cannot re-role an established member either way.
	link, err := s.CreateInvite(ctx, ten.ID, "link@example.com", "viewer", "tok-link", "identity-admin", exp)
	if err != nil {
		t.Fatalf("invite for the id path: %v", err)
	}
	idAccepted, err := s.AcceptInvite(ctx, InviteRef{ID: link.ID}, "identity-admin", "link@example.com")
	if err != nil {
		t.Fatalf("accept by id: %v", err)
	}
	if idAccepted.Role != "admin" {
		t.Errorf("id-accepted role = %q, want the effective admin", idAccepted.Role)
	}
	if m, err := s.GetTenantMember(ctx, ten.ID, "identity-admin"); err != nil || m.Role != "admin" {
		t.Errorf("role after id accept = %q (%v), want admin", m.Role, err)
	}
}

// TestPGAppServiceTypeRoundTrip covers migration 0095 against a real Postgres:
// the type a service is created with survives the row, reaches the projector
// through ListDesiredApps, and a pre-migration row (type still empty) heals
// from its live CR exactly once. The in-memory fake cannot prove any of this —
// it never runs the SQL — and this is the column the whole w6/m46 exposure fix
// rests on.
func TestPGAppServiceTypeRoundTrip(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)
	ten, err := s.CreateTenant(ctx, "acme", PlanPro)
	if err != nil {
		t.Fatalf("create tenant: %v", err)
	}

	private, err := s.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "pserv", Type: appv1alpha1.TypePrivateService,
		Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create private service: %v", err)
	}
	// A row written before 0095 existed: the column's default.
	legacy, err := s.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "legacy", Image: "traefik/whoami",
		Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatalf("create legacy app: %v", err)
	}

	// The other half of the w6/m46 t004 pin: bex-api stamps this same number on
	// the CR's release-generation annotation, so the row and the operator agree
	// on which release the first deploy belongs to.
	firstDeploys, err := s.ListDeploys(ctx, private.ID, DeployFilter{})
	if err != nil {
		t.Fatalf("list deploys: %v", err)
	}
	if len(firstDeploys) != 1 || firstDeploys[0].Generation != 1 {
		t.Fatalf("create deploy = %+v, want exactly one at generation 1", firstDeploys)
	}

	got, err := s.GetApp(ctx, private.ID)
	if err != nil {
		t.Fatalf("get app: %v", err)
	}
	if got.Type != appv1alpha1.TypePrivateService {
		t.Errorf("GetApp type = %q, want private_service", got.Type)
	}

	desired, err := s.ListDesiredApps(ctx)
	if err != nil {
		t.Fatalf("list desired: %v", err)
	}
	byID := map[string]DesiredApp{}
	for _, d := range desired {
		byID[d.ID] = d
	}
	if byID[private.ID].Type != appv1alpha1.TypePrivateService {
		t.Errorf("projector sees type %q for the private service, want private_service",
			byID[private.ID].Type)
	}
	if byID[legacy.ID].Type != "" {
		t.Errorf("legacy row type = %q, want empty until backfilled", byID[legacy.ID].Type)
	}
	// The projected spec is the thing that matters: exposure is derived from
	// the type, and an empty type still reads as web_service.
	if projectSpec(byID[private.ID]).Expose {
		t.Error("projected private service carries spec.expose=true")
	}
	if !projectSpec(byID[legacy.ID]).Expose {
		t.Error("projected legacy (empty-type) row lost its exposure")
	}

	healed, err := s.BackfillAppType(ctx, legacy.ID, appv1alpha1.TypeBackgroundWorker)
	if err != nil || !healed {
		t.Fatalf("backfill legacy type = %v, %v; want healed", healed, err)
	}
	// Idempotent, and never a rename: a second call finds a non-empty type and
	// declines, so two projector passes (or two replicas) cannot fight.
	again, err := s.BackfillAppType(ctx, legacy.ID, appv1alpha1.TypeWebService)
	if err != nil {
		t.Fatalf("re-backfill: %v", err)
	}
	if again {
		t.Error("backfill overwrote an already-recorded type; spec.type is immutable")
	}
	after, err := s.GetApp(ctx, legacy.ID)
	if err != nil {
		t.Fatalf("get legacy: %v", err)
	}
	if after.Type != appv1alpha1.TypeBackgroundWorker {
		t.Errorf("legacy type = %q after backfill, want background_worker", after.Type)
	}
	// Healing the row is bex's own write: the service has not changed.
	desired, err = s.ListDesiredApps(ctx)
	if err != nil {
		t.Fatalf("list desired after backfill: %v", err)
	}
	for _, d := range desired {
		if before := byID[d.ID].ChangedAt; d.ID == legacy.ID && !d.ChangedAt.Equal(before) {
			t.Errorf("backfill moved the row's last change %v -> %v", before, d.ChangedAt)
		}
	}
}
