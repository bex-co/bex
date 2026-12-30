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

package audit

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeAllowChecker allows everything.
type fakeAllowChecker struct{}

func (fakeAllowChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// fakeStore is a spy AuditStore: it records the arguments ListAuditEvents/
// PurgeAuditEvents were called with and returns canned results/errors.
// Mutex-guarded because TestRunWithIntervalSweepsOnStartupAndOnTick reads its
// fields from the test goroutine while the sweep loop writes them from its own.
type fakeStore struct {
	mu           sync.Mutex
	gotWorkspace string
	gotFilter    store.AuditFilter
	listRows     []store.AuditRow
	listErr      error

	gotPurgeBefore time.Time
	purgeN         int64
	purgeErr       error
	purgeCalls     int

	unlistedBefore, clearedBefore time.Time
	oldest                        time.Time

	gotSessionPurgeBefore time.Time
	sessionPurgeN         int64
	sessionPurgeErr       error
	sessionPurgeCalls     int

	telemetryPurgeBefore time.Time
	productPurgeBefore   time.Time

	tombstonePruneBefore time.Time
}

func (f *fakeStore) ListAuditEvents(_ context.Context, workspaceID string, filter store.AuditFilter) ([]store.AuditRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotWorkspace, f.gotFilter = workspaceID, filter
	return f.listRows, f.listErr
}

func (f *fakeStore) PurgeAuditEvents(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotPurgeBefore = before
	f.purgeCalls++
	return f.purgeN, f.purgeErr
}

func (f *fakeStore) PurgeUnlistedAuditEvents(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unlistedBefore = before
	return 0, nil
}

func (f *fakeStore) ClearAuditSources(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clearedBefore = before
	return 0, nil
}

func (f *fakeStore) OldestAuditEvent(context.Context) (time.Time, error) {
	return f.oldest, nil
}

func (f *fakeStore) PurgeSSHSessions(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotSessionPurgeBefore = before
	f.sessionPurgeCalls++
	return f.sessionPurgeN, f.sessionPurgeErr
}

func (f *fakeStore) PurgeCLITelemetryEvents(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.telemetryPurgeBefore = before
	return 0, nil
}

func (f *fakeStore) calls() (int, time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.purgeCalls, f.gotPurgeBefore
}

// TestListPassesFilterThroughAndScopesToOwner proves List forwards the
// caller-supplied filter unchanged and scopes the store query to ownerID —
// not the caller's own workspace, which is what would leak another
// workspace's trail if List silently substituted it.
func TestListPassesFilterThroughAndScopesToOwner(t *testing.T) {
	fs := &fakeStore{listRows: []store.AuditRow{{ID: "aud-1", WorkspaceID: "tea-owner"}}}
	base := &core.Base{Authz: fakeAllowChecker{}}
	svc := &Service{Base: base, Store: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})

	since := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC)
	events, err := svc.List(ctx, "tea-owner", Filter{Since: since, Until: until, Cursor: "aud-cursor", Limit: 7})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if fs.gotWorkspace != "tea-owner" {
		t.Errorf("store queried workspace %q, want tea-owner", fs.gotWorkspace)
	}
	if fs.gotFilter.Since != since || fs.gotFilter.Until != until || fs.gotFilter.Cursor != "aud-cursor" || fs.gotFilter.Limit != 7 {
		t.Errorf("filter not forwarded unchanged: got %+v", fs.gotFilter)
	}
	if len(events) != 1 || events[0].ID != "aud-1" {
		t.Errorf("events = %+v, want the store's single row projected", events)
	}
}

// w8/m138: Render's audit logs are Pro and higher. A Hobby workspace's admin
// gets PLAN_FEATURE_REQUIRED and the store is never read; Pro reads as before.
func TestListFollowsThePlan(t *testing.T) {
	for plan, refused := range map[string]bool{"hobby": true, "pro": false, "enterprise": false} {
		fs := &fakeStore{listRows: []store.AuditRow{{ID: "aud-1", WorkspaceID: "tea-owner"}}}
		base := &core.Base{Authz: fakeAllowChecker{}, Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil })}
		svc := &Service{Base: base, Store: fs}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
		events, err := svc.List(ctx, "tea-owner", Filter{})
		if !refused {
			if err != nil || len(events) != 1 {
				t.Fatalf("%s: %v (%d events)", plan, err, len(events))
			}
			continue
		}
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode || coded.Params["feature"] != "auditLogs" ||
			err.Error() != "bad request: audit logs require the Pro plan or higher; this workspace is on Hobby" {
			t.Fatalf("hobby: got %v", err)
		}
		if fs.gotWorkspace != "" {
			t.Fatalf("hobby: the store was read")
		}
	}
}

// auditPlans is the tenants store's shape for the audit read
// (core.WorkspaceAuditPlanReader): the plan and the instant the workspace's
// audit history starts.
type auditPlans struct {
	plan        string
	visibleFrom time.Time
}

func (p auditPlans) WorkspacePlan(context.Context, string) (string, error) { return p.plan, nil }

func (p auditPlans) WorkspaceAuditPlan(context.Context, string) (string, time.Time, error) {
	return p.plan, p.visibleFrom, nil
}

// w9/098: a workspace upgraded to Pro lists nothing from before the upgrade.
// The start floors an earlier or absent startTime and leaves a later one as
// the caller sent it; a workspace with no start reads its whole history.
func TestListStartsAtTheUpgradeToPro(t *testing.T) {
	upgraded := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	later := upgraded.Add(48 * time.Hour)
	for _, tc := range []struct {
		visibleFrom, since, want time.Time
	}{
		{upgraded, time.Time{}, upgraded},
		{upgraded, upgraded.Add(-time.Hour), upgraded},
		{upgraded, later, later},
		{time.Time{}, time.Time{}, time.Time{}},
	} {
		fs := &fakeStore{}
		svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}, Plans: auditPlans{plan: "pro", visibleFrom: tc.visibleFrom}}, Store: fs}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
		if _, err := svc.List(ctx, "tea-owner", Filter{Since: tc.since}); err != nil {
			t.Fatal(err)
		}
		if !fs.gotFilter.Since.Equal(tc.want) {
			t.Errorf("start %s, startTime %s: the store read from %s, want %s", tc.visibleFrom, tc.since, fs.gotFilter.Since, tc.want)
		}
	}
}

// TestListDirectionMapsToStoreOrdering proves the Render direction enum
// (w4/013) reaches the store as its ordering flag: forward => oldest-first,
// any other value => newest-first, as Render's log reads take it (w6/364).
// Before w4/013, direction was accepted and silently ignored — the exact
// drift ADR018's audit row documented.
func TestListDirectionMapsToStoreOrdering(t *testing.T) {
	for _, tc := range []struct {
		direction   string
		oldestFirst bool
	}{
		{direction: "", oldestFirst: false},
		{direction: DirectionBackward, oldestFirst: false},
		{direction: DirectionForward, oldestFirst: true},
		{direction: "FORWARD", oldestFirst: false},
		{direction: "sideways", oldestFirst: false},
	} {
		fs := &fakeStore{}
		svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: fs}
		ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
		if _, err := svc.List(ctx, "tea-owner", Filter{Direction: tc.direction}); err != nil {
			t.Fatalf("List(direction=%q): %v", tc.direction, err)
		}
		if fs.gotFilter.OldestFirst != tc.oldestFirst {
			t.Errorf("direction %q: store OldestFirst = %v, want %v", tc.direction, fs.gotFilter.OldestFirst, tc.oldestFirst)
		}
	}
}

// TestListStoreLessIsUnavailable proves the store-off degrade is
// core.ErrAuditUnavailable, not a nil-pointer panic or a silent empty list —
// the DoD's "store-less mode ... 503 reads (omitted, not faked)".
func TestListStoreLessIsUnavailable(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: nil}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
	if _, err := svc.List(ctx, "tea-owner", Filter{}); !errors.Is(err, core.ErrAuditUnavailable) {
		t.Fatalf("List with no store: err = %v, want ErrAuditUnavailable", err)
	}
}

func TestRenderMaintenanceAuditTypesAndMetadata(t *testing.T) {
	disabled := false
	toggle := toRenderAuditLog(Event{Verb: "apps.SetMaintenanceMode", MaintenanceModeTo: &disabled})
	if toggle.Event != "MaintenanceModeEnabledEvent" || toggle.Metadata["to"] != "false" {
		t.Fatalf("toggle audit = %+v, want MaintenanceModeEnabledEvent metadata.to=false", toggle)
	}
	uri := toRenderAuditLog(Event{Verb: "apps.SetMaintenanceModeURI"})
	if uri.Event != "MaintenanceModeURIUpdatedEvent" || uri.Metadata == nil || len(uri.Metadata) != 0 {
		t.Fatalf("URI audit = %+v, want MaintenanceModeURIUpdatedEvent with empty metadata", uri)
	}
}

// TestRenderAuditLogShape pins the Render-captured wire shape (w4/m26,
// docs/render-artifacts/audit-logs-api.md): event (not action), the closed
// success|error status enum with the denial preserved in metadata, the
// {type, id} actor object, and the target keyed by kind in the string-map
// metadata.
func TestRenderAuditLogShape(t *testing.T) {
	denied := toRenderAuditLog(Event{
		ID: "aud-1", Caller: "client-1", CallerMethod: "oauth2",
		Verb: "apps.Suspend", Target: "service:my-api", Outcome: string(core.AuditDenied),
	})
	if denied.Event != "SuspendServiceEvent" {
		t.Errorf("event = %q, want SuspendServiceEvent", denied.Event)
	}
	if denied.Status != "error" || denied.Metadata["outcome"] != "denied" {
		t.Errorf("denied row = status %q metadata %v, want error + outcome:denied", denied.Status, denied.Metadata)
	}
	if denied.Actor != (renderAuditActor{Type: "rest_api", ID: "client-1"}) {
		t.Errorf("actor = %+v, want {rest_api client-1}", denied.Actor)
	}
	if denied.Metadata["service"] != "my-api" {
		t.Errorf("metadata = %v, want service:my-api keyed by kind", denied.Metadata)
	}

	allowed := toRenderAuditLog(Event{Verb: "custom.Verb", Caller: "usr-1", CallerMethod: "session", Outcome: "allowed"})
	if allowed.Event != "custom.Verb" {
		t.Errorf("unmapped verb = %q, want passthrough", allowed.Event)
	}
	if allowed.Status != "success" || allowed.Actor.Type != "user" {
		t.Errorf("allowed session row = status %q actor %+v, want success/user", allowed.Status, allowed.Actor)
	}
	if allowed.Metadata == nil || len(allowed.Metadata) != 0 {
		t.Errorf("metadata = %v, want present-and-empty map", allowed.Metadata)
	}
	if actorType("") != "system" || actorType("system") != "system" {
		t.Errorf("unattributed/system callers should map to system")
	}
}

// w9/102: a sandbox command or file transfer redeemed with a connect token is
// the minting credential's row on Render's log, as its mint row is: rest_api
// with an API key's id, user for a session. The command probe bex-api runs
// itself to read a sandbox's command registry is the platform's own work and
// stays system.
func TestSandboxConnectRowsNameTheTokensMinter(t *testing.T) {
	const probe = "system:sandbox-command-probe:tea-a"
	for name, tc := range map[string]struct {
		id   core.Identity
		want renderAuditActor
	}{
		"exec by an API key":          {core.Identity{Subject: "key-1", Method: core.MethodSandboxConnect, AuditMethod: core.MethodOAuth2}, renderAuditActor{Type: "rest_api", ID: "key-1"}},
		"transfer by an API key":      {core.Identity{Subject: "key-1", Method: core.MethodSandboxFileConnect, AuditMethod: core.MethodOAuth2}, renderAuditActor{Type: "rest_api", ID: "key-1"}},
		"exec by a dashboard session": {core.Identity{Subject: "kratos-a", Method: core.MethodSandboxConnect, AuditMethod: core.MethodSession}, renderAuditActor{Type: "user", ID: "kratos-a"}},
		"the command probe":           {core.Identity{Subject: probe, Method: "sandbox-command-probe"}, renderAuditActor{Type: "system", ID: probe}},
	} {
		row := toRenderAuditLog(Event{Verb: "sandbox.StreamExec", Caller: tc.id.Subject, CallerMethod: tc.id.CallerMethod(), Outcome: "allowed"})
		if row.Actor != tc.want {
			t.Errorf("%s: actor = %+v, want %+v", name, row.Actor, tc.want)
		}
	}
}

func TestRenderOAuthAuditProvenanceIsAdditive(t *testing.T) {
	oauth := toRenderAuditLog(Event{
		ID: "aud-oauth", Caller: "user-1", CallerMethod: "oauth2",
		Verb: "apps.Suspend", Target: "service:my-api", Outcome: string(core.AuditDenied),
		Relation: core.RelCanOperate, OAuthClientID: "dcr-agent",
		OAuthAudience: "https://api.bex.co/mcp", OAuthScopes: []string{core.ScopeRead},
	})
	if oauth.Metadata["relation"] != core.RelCanOperate {
		t.Errorf("relation = %q, want %s", oauth.Metadata["relation"], core.RelCanOperate)
	}
	if oauth.Metadata["oauthClientId"] != "dcr-agent" {
		t.Errorf("oauthClientId = %q", oauth.Metadata["oauthClientId"])
	}
	if oauth.Metadata["oauthAudience"] != "https://api.bex.co/mcp" {
		t.Errorf("oauthAudience = %q", oauth.Metadata["oauthAudience"])
	}
	if oauth.Metadata["oauthScopes"] != core.ScopeRead {
		t.Errorf("oauthScopes = %q, want %s", oauth.Metadata["oauthScopes"], core.ScopeRead)
	}
	if oauth.Metadata["service"] != "my-api" || oauth.Metadata["outcome"] != "denied" {
		t.Errorf("additive oauth fields must not drop existing metadata: %v", oauth.Metadata)
	}

	session := toRenderAuditLog(Event{
		Verb: "apps.Suspend", Caller: "usr-1", CallerMethod: "session", Outcome: "allowed",
	})
	if _, ok := session.Metadata["oauthClientId"]; ok {
		t.Errorf("session row leaked oauth metadata: %v", session.Metadata)
	}
}

// TestGraphQLTargetNameFallsBackToNull is w10/m5: the AuditLog type returns
// the stored display name (migration 0038) and resolves a pre-0038 row's
// stored "" to null, so the dashboard can fall back to the raw id instead of
// rendering an empty cell.
func TestGraphQLTargetNameFallsBackToNull(t *testing.T) {
	fs := &fakeStore{listRows: []store.AuditRow{
		{ID: "aud-named", WorkspaceID: "tea-owner", TargetName: "my-api"},
		{ID: "aud-pre-0038", WorkspaceID: "tea-owner", TargetName: ""},
	}}
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: fs}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `{ auditLogs(ownerId:"tea-owner") { id targetName } }`,
		Context:       ctx,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	rows := res.Data.(map[string]any)["auditLogs"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	named := rows[0].(map[string]any)
	if named["targetName"] != "my-api" {
		t.Errorf("named row targetName = %v, want my-api", named["targetName"])
	}
	pre := rows[1].(map[string]any)
	if pre["targetName"] != nil {
		t.Errorf("pre-0038 row targetName = %v, want null", pre["targetName"])
	}
}

func TestGraphQLExposesOAuthAuditProvenance(t *testing.T) {
	fs := &fakeStore{listRows: []store.AuditRow{
		{
			ID: "aud-oauth", WorkspaceID: "tea-owner", Caller: "user-1",
			Verb: "apps.Suspend", Relation: core.RelCanOperate,
			OAuthClientID: "dcr-agent", OAuthAudience: "https://api.bex.co/mcp",
			OAuthScopes: []string{core.ScopeRead, core.ScopeWrite},
		},
		{ID: "aud-session", WorkspaceID: "tea-owner", Caller: "user-1"},
	}}
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: fs}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `{ auditLogs(ownerId:"tea-owner") { id relation oauthClientId oauthAudience oauthScopes } }`,
		Context:       ctx,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	rows := res.Data.(map[string]any)["auditLogs"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	oauth := rows[0].(map[string]any)
	if oauth["relation"] != core.RelCanOperate || oauth["oauthClientId"] != "dcr-agent" {
		t.Errorf("oauth row = %v", oauth)
	}
	if oauth["oauthAudience"] != "https://api.bex.co/mcp" {
		t.Errorf("oauthAudience = %v", oauth["oauthAudience"])
	}
	scopes, _ := oauth["oauthScopes"].([]any)
	if len(scopes) != 2 || scopes[0] != core.ScopeRead || scopes[1] != core.ScopeWrite {
		t.Errorf("oauthScopes = %v", oauth["oauthScopes"])
	}
	session := rows[1].(map[string]any)
	if session["relation"] != nil || session["oauthClientId"] != nil || session["oauthAudience"] != nil || session["oauthScopes"] != nil {
		t.Errorf("session row leaked oauth fields: %v", session)
	}
}

// TestListPropagatesStoreError proves a store failure surfaces to the caller
// rather than being swallowed into an empty list (which would look
// indistinguishable from "no events").
func TestListPropagatesStoreError(t *testing.T) {
	wantErr := errors.New("connection reset")
	fs := &fakeStore{listErr: wantErr}
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
	if _, err := svc.List(ctx, "tea-owner", Filter{}); !errors.Is(err, wantErr) {
		t.Fatalf("List: err = %v, want %v", err, wantErr)
	}
}

// TestPurgeRetentions holds the sweep to its two retentions: an event's own, a
// year by default, and the one of everything else, 90 days by default, an
// event's client address and user agent and the events no log lists included. An
// operator who set only BEX_AUDIT_RETENTION_DAYS keeps it for the events too, as
// before the events had their own (w6/498). An unset or invalid one never
// purges with a zero or negative window.
func TestPurgeRetentions(t *testing.T) {
	now := time.Date(2026, 7, 11, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name                     string
		retention, events        int
		wantEvents, wantTheOther int
	}{
		{"neither set", 0, 0, 365, 90},
		{"invalid", -1, -1, 365, 90},
		{"the general one, shorter", 7, 0, 7, 7},
		{"the general one, longer than a year", 730, 0, 730, 730},
		{"the events' own", 0, 400, 400, 90},
		{"both", 30, 180, 180, 30},
		{"events shorter than the rest", 90, 30, 30, 90},
	} {
		fs := &fakeStore{}
		svc := &Service{Base: &core.Base{Clock: func() time.Time { return now }}, Store: fs, RetentionDays: tc.retention, EventRetentionDays: tc.events}
		svc.purge(context.Background())
		for _, got := range []struct {
			what   string
			before time.Time
			days   int
		}{
			{"events", fs.gotPurgeBefore, tc.wantEvents},
			{"events no log lists", fs.unlistedBefore, tc.wantTheOther},
			{"event sources", fs.clearedBefore, tc.wantTheOther},
			{"SSH sessions", fs.gotSessionPurgeBefore, tc.wantTheOther},
			{"CLI telemetry", fs.telemetryPurgeBefore, tc.wantTheOther},
			{"product analytics", fs.productPurgeBefore, tc.wantTheOther},
		} {
			if want := now.AddDate(0, 0, -got.days); !got.before.Equal(want) {
				t.Errorf("%s: %s swept before %s, want %s (%d days)", tc.name, got.what, got.before, want, got.days)
			}
		}
	}
}

// TestPurgeErrorDoesNotPanicOrRetryImmediately proves a store error during
// the sweep is handled gracefully (logged, loop continues) rather than
// crashing the background goroutine it runs in.
func TestPurgeErrorDoesNotPanicOrRetryImmediately(t *testing.T) {
	fs := &fakeStore{purgeErr: errors.New("db unreachable")}
	svc := &Service{Base: &core.Base{}, Store: fs}
	svc.purge(context.Background()) // must not panic
	if fs.purgeCalls != 1 {
		t.Errorf("purge called the store %d times, want exactly 1", fs.purgeCalls)
	}
	if fs.sessionPurgeCalls != 0 {
		t.Errorf("SSH-session purge called %d times after event purge failed, want 0", fs.sessionPurgeCalls)
	}
}

func TestSSHSessionPurgeErrorDoesNotPanicOrRetryImmediately(t *testing.T) {
	fs := &fakeStore{sessionPurgeErr: errors.New("db unreachable")}
	svc := &Service{Base: &core.Base{}, Store: fs}
	svc.purge(context.Background())
	if fs.purgeCalls != 1 || fs.sessionPurgeCalls != 1 {
		t.Errorf("event/session purge calls = %d/%d, want 1/1", fs.purgeCalls, fs.sessionPurgeCalls)
	}
}

// TestRunWithIntervalSweepsOnStartupAndOnTick proves the loop purges once
// immediately (so a restart doesn't defer the first sweep a full interval)
// and again on every tick, stopping cleanly when ctx is cancelled.
func TestRunWithIntervalSweepsOnStartupAndOnTick(t *testing.T) {
	fs := &fakeStore{}
	svc := &Service{Base: &core.Base{}, Store: fs}
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		svc.RunWithInterval(ctx, 10*time.Millisecond)
		close(done)
	}()

	deadline := time.After(2 * time.Second)
	for {
		if n, _ := fs.calls(); n >= 3 {
			break
		}
		select {
		case <-deadline:
			n, _ := fs.calls()
			t.Fatalf("only %d purge calls after 2s, want at least 3 (startup + ticks)", n)
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("RunWithInterval did not return after ctx cancellation")
	}
}
func (f *fakeStore) PurgeProductAnalytics(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.productPurgeBefore = before
	return 0, nil
}

func (f *fakeStore) PruneProjectionTombstones(_ context.Context, before time.Time) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tombstonePruneBefore = before
	return 0, nil
}

// The daily sweep also drops projection tombstones, on their own fixed window
// rather than the audit retention (w10/m778).
func TestPurgePrunesProjectionTombstonesOnTheirOwnWindow(t *testing.T) {
	st := &fakeStore{}
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	s := &Service{Base: &core.Base{Clock: func() time.Time { return now }}, Store: st, RetentionDays: 400}
	s.purge(context.Background())
	if want := now.Add(-store.ProjectionTombstoneRetention); !st.tombstonePruneBefore.Equal(want) {
		t.Fatalf("tombstone prune before=%s, want %s", st.tombstonePruneBefore, want)
	}
}

type fakeUserIDs map[string]string

func (f fakeUserIDs) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := f[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

type fakeEmails struct {
	emails map[string]string
	err    error
	asked  []string
}

func (f *fakeEmails) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	f.asked = append(f.asked, subjects...)
	out := map[string]string{}
	for _, s := range subjects {
		if email, ok := f.emails[s]; ok {
			out[s] = email
		}
	}
	return out, f.err
}

// w5/m277 + w9/m450: on Render's REST audit log a human actor's id is the
// usr- id the members list answers for that person and its email is the
// person's; API-key and system actors keep their subject and have no email,
// and a deleted user (no identity left) keeps the usr- id alone.
func TestRenderAuditLogUserActorsCarryTheirUsrIDAndEmail(t *testing.T) {
	events := []Event{
		{ID: "aud-1", Caller: "kratos-a", CallerMethod: "session"},
		{ID: "aud-2", Caller: "client-1", CallerMethod: "oauth2"},
		{ID: "aud-3", Caller: "", CallerMethod: ""},
		{ID: "aud-4", Caller: "deleted:own-00000000000000000009", CallerMethod: "session"},
		// The same person through their OAuth token (bex login) is a rest_api
		// actor named as the person (w9/130).
		{ID: "aud-5", Caller: "kratos-a", CallerMethod: "oauth2"},
	}
	emails := &fakeEmails{emails: map[string]string{"kratos-a": "a@example.com", "client-1": "never@example.com"}}
	svc := &Service{
		UserIDs: fakeUserIDs{"kratos-a": "own-00000000000000000007", "deleted:own-00000000000000000009": "own-00000000000000000009"},
		Emails:  emails,
	}
	if err := svc.resolveActors(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	list := toAuditLogList(events)
	if got := list[0].AuditLog.Actor; got != (renderAuditActor{Type: "user", ID: "usr-00000000000000000007", Email: "a@example.com"}) {
		t.Errorf("user actor = %+v, want usr- id and email", got)
	}
	if got := list[1].AuditLog.Actor; got != (renderAuditActor{Type: "rest_api", ID: "client-1"}) {
		t.Errorf("API actor = %+v, want its subject and no email", got)
	}
	if got := list[2].AuditLog.Actor; got != (renderAuditActor{Type: "system"}) {
		t.Errorf("system actor = %+v", got)
	}
	if got := list[3].AuditLog.Actor; got != (renderAuditActor{Type: "user", ID: "usr-00000000000000000009"}) {
		t.Errorf("deleted user actor = %+v, want the usr- id alone", got)
	}
	// w9/099: only the deleted person's row says so, beside Render's actor,
	// so the export writes Render's `Deleted User ID#<id>` for it alone.
	for i, item := range list {
		if want := i == 3; item.AuditLog.ActorDeleted != want {
			t.Errorf("row %d actorDeleted = %v, want %v", i, item.AuditLog.ActorDeleted, want)
		}
	}
	if got := list[4].AuditLog.Actor; got != (renderAuditActor{Type: "rest_api", ID: "usr-00000000000000000007", Email: "a@example.com"}) {
		t.Errorf("person's OAuth actor = %+v, want rest_api with the usr- id and email", got)
	}
	// One batched read of the page's people, each once; never an API client.
	if want := []string{"kratos-a", "deleted:own-00000000000000000009"}; !slices.Equal(emails.asked, want) {
		t.Errorf("emails asked for %q, want %q", emails.asked, want)
	}
	// Without resolvers the subject stays, as before.
	if got := toAuditLogList([]Event{{Caller: "kratos-a", CallerMethod: "session"}})[0].AuditLog.Actor; got != (renderAuditActor{Type: "user", ID: "kratos-a"}) {
		t.Errorf("no resolver: actor = %+v", got)
	}
}

// An identity outage costs the emails it could not read, never the log.
func TestResolveActorsKeepsTheLogWhenEmailsFail(t *testing.T) {
	events := []Event{
		{ID: "aud-1", Caller: "kratos-a", CallerMethod: "session"},
		{ID: "aud-2", Caller: "kratos-b", CallerMethod: "session"},
	}
	svc := &Service{
		UserIDs: fakeUserIDs{"kratos-a": "own-00000000000000000007", "kratos-b": "own-00000000000000000008"},
		Emails:  &fakeEmails{emails: map[string]string{"kratos-a": "a@example.com"}, err: errors.New("kratos down")},
	}
	if err := svc.resolveActors(context.Background(), events); err != nil {
		t.Fatalf("an email failure failed the log: %v", err)
	}
	if events[0].ActorEmail != "a@example.com" || events[1].ActorEmail != "" || events[1].ActorID != "usr-00000000000000000008" {
		t.Errorf("partial resolution = %+v", events)
	}
	// A person whose email could not be read is not a deleted one (w9/099).
	if toRenderAuditLog(events[1]).ActorDeleted {
		t.Error("an email lookup failure read as a deleted user")
	}
}

// w9/130: a person's own OAuth token (bex login) names them as their session
// does, so the export's actor column is the email the table shows; an API
// key's row keeps its client id and never gains a person's email, even a key
// the members list minted a user id for before keys stopped being members
// (w5/m103). Both stay Render's rest_api.
func TestRenderAuditLogOAuthTokenActors(t *testing.T) {
	const (
		person  = "11111111-1111-4111-8111-111111111111"
		key     = "22222222-2222-4222-8222-222222222222"
		legacy  = "33333333-3333-4333-8333-333333333333"
		deleted = "deleted:own-00000000000000000009"
	)
	events := []Event{
		{ID: "aud-1", Caller: person, CallerMethod: "oauth2", OAuthClientID: "cli-client"},
		{ID: "aud-2", Caller: key, CallerMethod: "oauth2"},
		{ID: "aud-3", Caller: legacy, CallerMethod: "oauth2"},
		{ID: "aud-4", Caller: deleted, CallerMethod: "oauth2"},
		// A LogoutEvent carries no OAuth provenance; the subject alone decides.
		{ID: "aud-5", Caller: person, CallerMethod: "oauth2", Verb: core.AuditVerbLogout},
	}
	emails := &fakeEmails{emails: map[string]string{person: "a@example.com", key: "never@example.com"}}
	svc := &Service{
		UserIDs: fakeUserIDs{person: "own-00000000000000000007", legacy: "own-00000000000000000008", deleted: "own-00000000000000000009"},
		Emails:  emails,
	}
	if err := svc.resolveActors(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	list := toAuditLogList(events)
	want := []renderAuditActor{
		{Type: "rest_api", ID: "usr-00000000000000000007", Email: "a@example.com"},
		{Type: "rest_api", ID: key},
		{Type: "rest_api", ID: legacy},
		{Type: "rest_api", ID: "usr-00000000000000000009"},
		{Type: "rest_api", ID: "usr-00000000000000000007", Email: "a@example.com"},
	}
	for i, item := range list {
		if item.AuditLog.Actor != want[i] {
			t.Errorf("row %s actor = %+v, want %+v", item.AuditLog.ID, item.AuditLog.Actor, want[i])
		}
		if wantDeleted := i == 3; item.AuditLog.ActorDeleted != wantDeleted {
			t.Errorf("row %s actorDeleted = %v, want %v", item.AuditLog.ID, item.AuditLog.ActorDeleted, wantDeleted)
		}
	}
	// GraphQL's actorId and actorEmail read the same resolved event.
	if events[0].actorID() != "usr-00000000000000000007" || events[0].ActorEmail != "a@example.com" || events[1].actorID() != key || events[1].ActorEmail != "" {
		t.Errorf("GraphQL actors = %+v / %+v", events[0], events[1])
	}
	// A key with no user id is never read as an identity.
	if slices.Contains(emails.asked, key) {
		t.Errorf("emails asked for the API key's client id: %q", emails.asked)
	}

	// An identity outage leaves a person's token row its subject: without the
	// identity, a user id is no proof the subject is a person.
	outage := []Event{{ID: "aud-6", Caller: person, CallerMethod: "oauth2"}}
	svc.Emails = &fakeEmails{err: errors.New("kratos down")}
	if err := svc.resolveActors(context.Background(), outage); err != nil {
		t.Fatalf("an email failure failed the log: %v", err)
	}
	if got := toRenderAuditLog(outage[0]); got.Actor != (renderAuditActor{Type: "rest_api", ID: person}) || got.ActorDeleted {
		t.Errorf("token row in an outage = %+v, want its subject alone", got)
	}
}

// w5/183: a rename, a custom-domain verb and an env-group link name what they
// changed in the audit log's metadata, in the keys the service's events use.
func TestAuditMetadataNamesWhatChanged(t *testing.T) {
	rename := toRenderAuditLog(Event{Verb: core.AuditVerbSetDisplayName, Target: "service:srv-1", DisplayNameFrom: "api", DisplayNameTo: "Checkout API"})
	if rename.Event != "UpdateServiceNameEvent" || rename.Metadata["from"] != "api" || rename.Metadata["to"] != "Checkout API" || rename.Metadata["service"] != "srv-1" {
		t.Errorf("rename metadata = %v (%s), want service, from and to", rename.Metadata, rename.Event)
	}
	if domain := toRenderAuditLog(Event{Verb: core.AuditVerbAddDomain, Target: "service:srv-1", Domain: "app.example.com"}); domain.Metadata["domain"] != "app.example.com" {
		t.Errorf("domain metadata = %v, want domain", domain.Metadata)
	}
	link := toRenderAuditLog(Event{Verb: core.AuditVerbLinkService, Target: "service:srv-1", EnvGroupID: "evg-1", EnvGroupName: "shared"})
	if link.Metadata["envGroupId"] != "evg-1" || link.Metadata["envGroupName"] != "shared" {
		t.Errorf("link metadata = %v, want envGroupId and envGroupName", link.Metadata)
	}
	if bare := toRenderAuditLog(Event{Verb: core.AuditVerbSetDisplayName, Target: "service:srv-1"}); len(bare.Metadata) != 1 {
		t.Errorf("a row recorded before the names = %v, want only the service", bare.Metadata)
	}
}

// w4/m454: a member's OAuth access grant and revocation are Render's
// GrantOAuthAccessEvent and RevokeOAuthAccessEvent, naming the client in bex's
// client_id and client_name keys and the grant in scopes. The operator's rows
// from before, verb oauth.RevokeGrant, read as the same revocation event.
func TestOAuthAccessEventsNameTheClient(t *testing.T) {
	client := core.OAuthClientTarget("dcr-claude")
	grant := toRenderAuditLog(Event{Verb: core.AuditVerbGrantOAuthAccess, Caller: "human-1", CallerMethod: "session",
		Target: client, TargetName: "Claude Code", OAuthGrantScopes: []string{"openid", "offline_access", "bex.read"},
		Outcome: string(core.AuditAllowed)})
	wantGrant := map[string]string{"client_id": "dcr-claude", "client_name": "Claude Code", "scopes": "openid offline_access bex.read"}
	if grant.Event != "GrantOAuthAccessEvent" || grant.Status != "success" || grant.Actor.Type != "user" ||
		!reflect.DeepEqual(grant.Metadata, wantGrant) {
		t.Errorf("grant = %+v, want GrantOAuthAccessEvent by the member with %v", grant, wantGrant)
	}
	revoke := toRenderAuditLog(Event{Verb: core.AuditVerbRevokeOAuthAccess, Caller: "human-1", CallerMethod: "session",
		Target: client, TargetName: "Claude Code", Outcome: string(core.AuditAllowed)})
	if wantRevoke := map[string]string{"client_id": "dcr-claude", "client_name": "Claude Code"}; revoke.Event != "RevokeOAuthAccessEvent" ||
		!reflect.DeepEqual(revoke.Metadata, wantRevoke) {
		t.Errorf("revoke = %+v, want RevokeOAuthAccessEvent with %v", revoke, wantRevoke)
	}
	// The operator's revocation names the client and the member whose grant
	// it cut off, under its verb and the one it wrote before.
	for _, verb := range []string{core.AuditVerbRevokeOAuthAccess, legacyVerbOperatorRevokeGrant} {
		operator := toRenderAuditLog(Event{Verb: verb, Caller: "operator", CallerMethod: "exec",
			Target: core.OAuthGrantTarget("cli"), TargetName: "human-1", Outcome: string(core.AuditAllowed)})
		if want := map[string]string{"client_id": "cli", "subject": "human-1"}; operator.Event != "RevokeOAuthAccessEvent" ||
			operator.Actor.Type != "system" || !reflect.DeepEqual(operator.Metadata, want) {
			t.Errorf("operator row (%s) = %+v, want RevokeOAuthAccessEvent by system with %v", verb, operator, want)
		}
	}
	// Ending every client's access is the same event, and names no client.
	for subject, want := range map[string]map[string]string{
		"":        {"oauth-clients": "all"},
		"human-1": {"oauth-clients": "all", "subject": "human-1"},
	} {
		all := toRenderAuditLog(Event{Verb: core.AuditVerbRevokeOAuthAccess, Target: core.OAuthAllClientsTarget, TargetName: subject})
		if all.Event != "RevokeOAuthAccessEvent" || !reflect.DeepEqual(all.Metadata, want) {
			t.Errorf("every client's revocation = %+v, want RevokeOAuthAccessEvent with %v", all, want)
		}
	}
}

// w22/m402: a workspace admin turning "require two-factor authentication" on or
// off is Render's ChangeTeam2FAEnforcementEvent, and the entry carries the value
// it was set to on REST (metadata.to) and GraphQL (metadata.to), like the
// maintenance toggle.
func TestRenderTwoFactorEnforcementAuditTypeAndMetadata(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		log := toRenderAuditLog(Event{Verb: core.AuditVerbSetRequireTwoFactor, TwoFactorRequiredTo: &enabled, Outcome: "allowed"})
		if log.Event != "ChangeTeam2FAEnforcementEvent" || log.Metadata["to"] != strconv.FormatBool(enabled) {
			t.Fatalf("enabled=%v audit = %+v, want ChangeTeam2FAEnforcementEvent metadata.to=%v", enabled, log, enabled)
		}
	}
	// The denied attempt of a non-admin names the same event, without a value.
	denied := toRenderAuditLog(Event{Verb: core.AuditVerbSetRequireTwoFactor, Outcome: string(core.AuditDenied)})
	if denied.Event != "ChangeTeam2FAEnforcementEvent" || denied.Status != "error" {
		t.Fatalf("denied attempt = %+v", denied)
	}
	if _, has := denied.Metadata["to"]; has {
		t.Errorf("a denied attempt changed nothing and must not claim a value: %v", denied.Metadata)
	}
}

func TestGraphQLExposesTheTwoFactorEnforcementValue(t *testing.T) {
	on := true
	fs := &fakeStore{listRows: []store.AuditRow{
		{ID: "aud-2fa", WorkspaceID: "tea-owner", Verb: core.AuditVerbSetRequireTwoFactor, TwoFactorRequiredTo: &on},
	}}
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: fs}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ auditLogs(ownerId:"tea-owner") { action metadata { to } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	row := res.Data.(map[string]any)["auditLogs"].([]any)[0].(map[string]any)
	if row["action"] != "ChangeTeam2FAEnforcementEvent" {
		t.Errorf("action = %v, want ChangeTeam2FAEnforcementEvent", row["action"])
	}
	if md, _ := row["metadata"].(map[string]any); md["to"] != true {
		t.Errorf("metadata = %v, want to=true", row["metadata"])
	}
}

// w4/m321 t011: REST metadata keeps bex's OpenFGA relation only on a denied
// row, where it explains the refusal; an allowed row names its target alone.
func TestRenderMetadataKeepsTheRelationOnlyOnADenial(t *testing.T) {
	allowed := toRenderAuditLog(Event{Verb: "apps.Create", Outcome: string(core.AuditAllowed),
		Relation: core.RelCanCreate, Target: core.ServiceTarget("srv-1"), TargetName: "web"})
	if _, ok := allowed.Metadata["relation"]; ok {
		t.Errorf("allowed row metadata = %v, want no relation", allowed.Metadata)
	}
	if allowed.Metadata["service"] != "srv-1" || allowed.Metadata["targetName"] != "web" {
		t.Errorf("allowed row metadata = %v, want service srv-1 named web", allowed.Metadata)
	}
	denied := toRenderAuditLog(Event{Verb: "apps.Create", Outcome: string(core.AuditDenied), Relation: core.RelCanCreate})
	if denied.Metadata["relation"] != core.RelCanCreate {
		t.Errorf("denied row metadata = %v, want relation %s", denied.Metadata, core.RelCanCreate)
	}
}

// w9/m449: REST answers Render's event for each member, cron job, domain,
// auto-deploy, build-source, env var and environment verb; the actions Render
// has no event for (resending or revoking an invite, verifying a domain) keep
// bex's names. An env var row names its keys in metadata.
func TestRESTAnswersRendersWorkspaceEventNames(t *testing.T) {
	for verb, want := range map[string]string{
		core.AuditVerbMemberInvited:             "InviteToTeamEvent",
		core.AuditVerbInviteAccepted:            "AcceptTeamInviteEvent",
		core.AuditVerbMemberRoleChanged:         "ChangeTeamMemberRoleEvent",
		core.AuditVerbMemberRemoved:             "RemoveUserFromTeamEvent",
		core.AuditVerbMemberLeft:                "RemoveUserFromTeamEvent",
		"members.ResendInvite":                  "members.ResendInvite",
		"members.RevokeInvite":                  "members.RevokeInvite",
		core.AuditVerbCreateCronJob:             "CreateCronJobEvent",
		core.AuditVerbDeleteCronJob:             "DeleteCronJobEvent",
		"apps.Create":                           "CreateServerEvent",
		core.AuditVerbAddDomain:                 "CreateCustomDomainEvent",
		core.AuditVerbDeleteDomain:              "DeleteCustomDomainEvent",
		core.AuditVerbVerifyDomain:              core.AuditVerbVerifyDomain,
		core.AuditVerbSetAutoDeploy:             "UpdateAutoDeployEvent",
		core.AuditVerbSetAutoDeployTrigger:      "UpdateAutoDeployTriggerEvent",
		core.AuditVerbSetBuildFilter:            "UpdateAutoDeployTriggerEvent",
		core.AuditVerbLinkBuildSource:           "UpdateServiceBuildSourceEvent",
		core.AuditVerbLinkBuildSourceEnvGroup:   "LinkBuildSourceEnvGroupEvent",
		core.AuditVerbUnlinkBuildSourceEnvGroup: "UnlinkBuildSourceEnvGroupEvent",
		core.AuditVerbCreateEnvVars:             "CreateEnvVarsEvent",
		core.AuditVerbUpdateEnvVars:             "UpdateEnvVarsEvent",
		core.AuditVerbDeleteEnvVars:             "DeleteEnvVarsEvent",
		core.AuditVerbSetEnvironmentProtection:  "ChangeEnvironmentProtectionEvent",
		core.AuditVerbSetEnvironmentIsolation:   "UpdateEnvironmentIsolatedEvent",
		core.AuditVerbSetEnvironmentIPAllowList: "UpdateIPAllowListEvent",
		// w8-routine/433: a datastore's allow-list change.
		core.AuditVerbPostgresIPAllowListChanged: "UpdateIPAllowListEvent",
		core.AuditVerbKeyValueIPAllowListChanged: "UpdateIPAllowListEvent",
	} {
		if got := toRenderAuditLog(Event{Verb: verb, Outcome: string(core.AuditAllowed)}).Event; got != want {
			t.Errorf("%s answers %q, want %q", verb, got, want)
		}
	}
	for _, target := range []string{core.DatabaseTarget("dpg-1"), core.KeyValueTarget("red-1")} {
		row := toRenderAuditLog(Event{Verb: core.AuditVerbKeyValueIPAllowListChanged, Outcome: string(core.AuditAllowed), Target: target, TargetName: "store"})
		kind, id, _ := core.SplitTarget(target)
		if row.Metadata[kind] != id || row.Metadata["targetName"] != "store" {
			t.Errorf("allow-list row metadata = %v, want %s %s named store", row.Metadata, kind, id)
		}
	}
	row := toRenderAuditLog(Event{Verb: core.AuditVerbUpdateEnvVars, Outcome: string(core.AuditAllowed),
		Target: core.ServiceTarget("srv-1"), EnvVarKeys: []string{"A", "B"}})
	if row.Metadata["envVarKeys"] != "A,B" || row.Metadata["service"] != "srv-1" ||
		row.Metadata["environment_variable"] != "Environment Variable (A), Environment Variable (B)" {
		t.Errorf("env var row metadata = %v, want A and B on service srv-1", row.Metadata)
	}
}

// TestEnvGroupContentRowsReadAsRendersEvents is w9-routine/100: an environment
// group's variable and secret-file writes answer Render's env var events in
// REST's default list, with the metadata keys and spelling captured from
// Render's own rows on 2026-12-24. GraphQL names the files too.
func TestEnvGroupContentRowsReadAsRendersEvents(t *testing.T) {
	fs, mux, schema := filterHarness(t)
	fs.listRows = []store.AuditRow{{
		ID: "aud-1", WorkspaceID: "tea-owner", Verb: core.AuditVerbCreateEnvVars, Outcome: string(core.AuditAllowed),
		Target: core.EnvGroupTarget("evg-1"), TargetName: "shared",
		EnvVarKeys: []string{"A"}, SecretFileNames: []string{"app.conf"},
	}}
	rec := getAuditREST(t, mux, "")
	var rows []auditLogWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("REST = %d %s (%v), want one row", rec.Code, rec.Body.String(), err)
	}
	for _, verb := range []string{core.AuditVerbCreateEnvVars, core.AuditVerbUpdateEnvVars, core.AuditVerbDeleteEnvVars} {
		if !slices.Contains(fs.filter().Verbs, verb) {
			t.Errorf("REST's default does not ask for %s", verb)
		}
	}
	got := rows[0].AuditLog
	if got.Event != "CreateEnvVarsEvent" || got.Status != "success" ||
		got.Metadata["environment_group"] != "evg-1 (shared)" ||
		got.Metadata["environment_variable"] != "Environment Variable (A), Secret File (app.conf)" {
		t.Errorf("REST row = %s %s %v", got.Event, got.Status, got.Metadata)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: auditCtx(),
		RequestString: `{ auditLogs(ownerId:"tea-owner") { action envVarKeys secretFileNames } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	want := map[string]any{"action": "CreateEnvVarsEvent", "envVarKeys": []any{"A"}, "secretFileNames": []any{"app.conf"}}
	if row := res.Data.(map[string]any)["auditLogs"].([]any)[0]; !reflect.DeepEqual(row, want) {
		t.Errorf("GraphQL row = %v, want %v", row, want)
	}
}

// TestSandboxCredentialRowsReadAsRendersEvents is w22/m903: a sandbox group
// credential's create, update, delete and restore read as the four events
// render-sdk v1.14.0's enum added, on REST's rows and GraphQL's action alike.
func TestSandboxCredentialRowsReadAsRendersEvents(t *testing.T) {
	want := map[string]string{
		"aud-1": "CreateSandboxCredentialEvent",
		"aud-2": "UpdateSandboxCredentialEvent",
		"aud-3": "DeleteSandboxCredentialEvent",
		"aud-4": "RestoreSandboxCredentialEvent",
	}
	fs, mux, schema := filterHarness(t)
	for id, verb := range map[string]string{
		"aud-1": "sandbox.CreateGroupCredential", "aud-2": "sandbox.UpdateGroupCredential",
		"aud-3": "sandbox.DeleteGroupCredential", "aud-4": "sandbox.RestoreGroupCredential",
	} {
		fs.listRows = append(fs.listRows, store.AuditRow{ID: id, WorkspaceID: "tea-owner", Verb: verb, Outcome: string(core.AuditAllowed)})
	}
	rec := getAuditREST(t, mux, "")
	var rows []auditLogWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body.String(), err)
	}
	if !slices.Contains(fs.filter().Verbs, "sandbox.CreateGroupCredential") {
		t.Errorf("REST's default asked for verbs %v, without the credential verbs", fs.filter().Verbs)
	}
	got := map[string]string{}
	for _, row := range rows {
		got[row.AuditLog.ID] = row.AuditLog.Event
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("REST events = %v, want %v", got, want)
	}
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ auditLogs(ownerId:"tea-owner") { id action } }`, Context: auditCtx()})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	got = map[string]string{}
	for _, row := range res.Data.(map[string]any)["auditLogs"].([]any) {
		got[row.(map[string]any)["id"].(string)] = row.(map[string]any)["action"].(string)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("GraphQL actions = %v, want %v", got, want)
	}
}

// A project's observability views (w3/m507) answer the two saved-search
// events Render's pinned enum carries (its docs page lists neither): a create
// and a duplicate are CreateSavedSearchEvent, a delete DeleteSavedSearchEvent,
// each naming the view by id and name. Render's enum has no update event; an
// edit records no row (projects/savedsearches_test.go).
func TestRESTAnswersRendersSavedSearchEvents(t *testing.T) {
	for verb, want := range map[string]string{
		"projects.CreateSavedSearch":    "CreateSavedSearchEvent",
		"projects.DuplicateSavedSearch": "CreateSavedSearchEvent",
		"projects.DeleteSavedSearch":    "DeleteSavedSearchEvent",
	} {
		row := toRenderAuditLog(Event{Verb: verb, Outcome: string(core.AuditAllowed),
			Target: core.SavedSearchTarget("svs-1"), TargetName: "Errors"})
		if row.Event != want || row.Status != "success" ||
			row.Metadata["savedSearch"] != "svs-1" || row.Metadata["targetName"] != "Errors" {
			t.Errorf("%s answers %q %q %v, want %s naming svs-1 and Errors", verb, row.Event, row.Status, row.Metadata, want)
		}
	}
	denied := toRenderAuditLog(Event{Verb: "projects.DeleteSavedSearch", Outcome: string(core.AuditDenied),
		Target: core.SavedSearchTarget("svs-1")})
	if denied.Event != "DeleteSavedSearchEvent" || denied.Status != "error" {
		t.Errorf("a refused delete answers %q %q, want DeleteSavedSearchEvent error", denied.Event, denied.Status)
	}
}

// w4/m321 t011: GraphQL's resource is the row's target when it names one, so
// the dashboard's Resource column names a created or deleted service rather
// than its workspace; a workspace-wide row keeps the workspace object.
func TestGraphQLResourceNamesTheTarget(t *testing.T) {
	fs := &fakeStore{listRows: []store.AuditRow{
		{ID: "aud-targeted", WorkspaceID: "tea-owner", Resource: "workspace:tea-owner", Target: "project:prj-1"},
		{ID: "aud-workspace", WorkspaceID: "tea-owner", Resource: "workspace:tea-owner"},
	}}
	svc := &Service{Base: &core.Base{Authz: fakeAllowChecker{}}, Store: fs}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ auditLogs(ownerId:"tea-owner") { id resource } }`, Context: ctx})
	if len(res.Errors) > 0 {
		t.Fatalf("gql: %v", res.Errors)
	}
	rows := res.Data.(map[string]any)["auditLogs"].([]any)
	if got := rows[0].(map[string]any)["resource"]; got != "project:prj-1" {
		t.Errorf("targeted row resource = %v, want project:prj-1", got)
	}
	if got := rows[1].(map[string]any)["resource"]; got != "workspace:tea-owner" {
		t.Errorf("workspace row resource = %v, want workspace:tea-owner", got)
	}
}

// w21/094: an object row names its bucket and its key as two metadata keys and a
// bucket row its bucket, the way Render's own example keys its target by kind; the
// objectstorage verbs pass through as bex's own event names. A denied row keeps
// its relation and outcome beside them, and an old row with no target stays bare.
func TestRenderMetadataNamesTheBucketAndKeyOfAnObjectRow(t *testing.T) {
	put := toRenderAuditLog(Event{Verb: "objectstorage.PutObject", Outcome: string(core.AuditAllowed), Relation: core.RelCanCreate,
		Target: core.ObjectTarget("assets", "img/logo.png")})
	if put.Event != "objectstorage.PutObject" || put.Status != "success" || put.Metadata["bucket"] != "assets" || put.Metadata["key"] != "img/logo.png" {
		t.Errorf("put = %+v, want bucket assets and key img/logo.png", put)
	}
	if _, ok := put.Metadata["object"]; ok || len(put.Metadata) != 2 {
		t.Errorf("put metadata = %v, want exactly bucket and key", put.Metadata)
	}
	// A key with a colon or a slash is cut at the first slash only.
	odd := toRenderAuditLog(Event{Verb: "objectstorage.GetObject", Target: core.ObjectTarget("assets", "a:b/c")})
	if odd.Metadata["bucket"] != "assets" || odd.Metadata["key"] != "a:b/c" {
		t.Errorf("metadata = %v", odd.Metadata)
	}
	bucket := toRenderAuditLog(Event{Verb: "objectstorage.CreateBucket", Outcome: string(core.AuditAllowed), Target: core.BucketTarget("assets")})
	if bucket.Metadata["bucket"] != "assets" || len(bucket.Metadata) != 1 {
		t.Errorf("bucket metadata = %v, want only the bucket", bucket.Metadata)
	}
	denied := toRenderAuditLog(Event{Verb: "objectstorage.GetObject", Outcome: string(core.AuditDenied), Relation: core.RelCanViewSensitive,
		Target: core.ObjectTarget("assets", "secret.txt")})
	if denied.Status != "error" || denied.Metadata["key"] != "secret.txt" || denied.Metadata["relation"] != core.RelCanViewSensitive || denied.Metadata["outcome"] != "denied" {
		t.Errorf("denied = %+v", denied)
	}
	if bare := toRenderAuditLog(Event{Verb: "objectstorage.PutObject", Outcome: string(core.AuditAllowed)}); len(bare.Metadata) != 0 {
		t.Errorf("a row recorded before the target = %v, want none", bare.Metadata)
	}
}

// w9/157: a role change's or removal's "member:<subject>" target reads as the
// member's usr- id on REST and GraphQL, never the identity subject; a subject
// with no user id drops the target instead of serving it.
func TestResolveActorsNamesAMemberTargetByUsrID(t *testing.T) {
	const subject = "0f8e1c52-6a43-4b0e-9d1a-2c7b5e8f9a10"
	const stranger = "7d3b9a40-1e52-4c68-8f07-b2a9c4d6e813"
	events := []Event{
		{ID: "aud-1", Caller: "kratos-a", CallerMethod: "session", Verb: "member-role-changed", Target: "member:" + subject},
		{ID: "aud-2", Caller: "kratos-a", CallerMethod: "session", Target: "member:" + stranger},
		{ID: "aud-3", Caller: "kratos-a", CallerMethod: "session", Target: "service:srv-1"},
	}
	svc := &Service{UserIDs: fakeUserIDs{subject: "own-00000000000000000007", "kratos-a": "own-00000000000000000008"}}
	if err := svc.resolveActors(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	list := toAuditLogList(events)
	if got := list[0].AuditLog.Metadata["member"]; got != "usr-00000000000000000007" {
		t.Errorf("member metadata = %q, want the usr- id", got)
	}
	if _, ok := list[1].AuditLog.Metadata["member"]; ok || events[1].Target != "" {
		t.Errorf("an unknown member's target = %q, metadata %v; want none", events[1].Target, list[1].AuditLog.Metadata)
	}
	if events[2].Target != "service:srv-1" {
		t.Errorf("another kind's target changed: %q", events[2].Target)
	}
	if events[0].Target != "member:usr-00000000000000000007" {
		t.Errorf("target = %q", events[0].Target)
	}
	for _, e := range events {
		if strings.Contains(e.Target, subject) || strings.Contains(e.Target, stranger) {
			t.Errorf("target %q carries an identity subject", e.Target)
		}
	}
}
