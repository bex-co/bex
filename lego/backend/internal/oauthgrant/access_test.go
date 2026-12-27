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

package oauthgrant

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// accessNow is the clock of every Access test: the consent fixtures below are
// handled a minute before it, except the stale one.
var accessNow = time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

// consentFixture is one consent session as Hydra lists it, with the id
// "consent-<client>".
func consentFixture(client, name string, skipConsent bool, handledAt time.Time, scopes ...string) map[string]any {
	return map[string]any{
		"consent_request_id": "consent-" + client,
		"grant_scope":        scopes,
		"handled_at":         handledAt.Format(time.RFC3339Nano),
		"consent_request": map[string]any{"client": map[string]any{
			"client_id": client, "client_name": name, "skip_consent": skipConsent,
		}},
	}
}

// accessHydra is Hydra's consent sessions of one subject. As Hydra does, it
// answers a delete with 204 whether or not it removed anything.
type accessHydra struct {
	mu       sync.Mutex
	sessions []map[string]any
	// listStatus and deleteStatus, when set, refuse that call.
	listStatus, deleteStatus int
	// stalled holds every listing until its caller gives up.
	stalled bool
	// deletes are the delete queries, without their subject.
	deletes []string
}

func (h *accessHydra) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/oauth2/auth/sessions/consent" || r.URL.Query().Get("subject") != "human-1" {
			http.Error(w, "unexpected "+r.Method+" "+r.URL.String(), http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodGet && h.stalled {
			<-r.Context().Done()
			return
		}
		h.mu.Lock()
		defer h.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && h.listStatus != 0:
			w.WriteHeader(h.listStatus)
		case r.Method == http.MethodGet:
			_ = jsonEncode(w, h.sessions)
		case r.Method == http.MethodDelete:
			query := r.URL.Query()
			query.Del("subject")
			h.deletes = append(h.deletes, query.Encode())
			if h.deleteStatus != 0 {
				w.WriteHeader(h.deleteStatus)
				return
			}
			h.sessions = slices.DeleteFunc(h.sessions, func(s map[string]any) bool {
				client := s["consent_request"].(map[string]any)["client"].(map[string]any)["client_id"]
				return query.Get("all") == "true" || query.Get("client") == client
			})
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func jsonEncode(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(w).Encode(v)
}

// memberships is a WorkspaceLister over a fixed subject -> workspaces map.
type memberships struct {
	of  map[string][]string
	err error
}

func (m memberships) SubjectWorkspaceIDs(_ context.Context, subject string) ([]string, error) {
	return m.of[subject], m.err
}

// trail records every audit row, as a batch sink does, or none while err is set.
type trail struct {
	rows []core.AuditEvent
	err  error
}

func (t *trail) Record(ctx context.Context, ev core.AuditEvent) error {
	return t.RecordAll(ctx, []core.AuditEvent{ev})
}

func (t *trail) RecordAll(_ context.Context, evs []core.AuditEvent) error {
	if t.err != nil {
		return t.err
	}
	t.rows = append(t.rows, evs...)
	return nil
}

// markerCalls records each call that advanced markers, its clients joined.
type markerCalls struct {
	calls []string
	err   error
}

func (m *markerCalls) RevokeOAuthClients(ctx context.Context, subject string, clientIDs ...string) error {
	m.calls = append(m.calls, subject+" "+strings.Join(clientIDs, ","))
	return errors.Join(m.err, ctx.Err())
}

func newAccess(srv *httptest.Server, audit core.AuditBatchSink) *Access {
	return &Access{
		HydraAdminURL: srv.URL,
		Markers:       &markerCalls{},
		Workspaces:    memberships{of: map[string][]string{"human-1": {"tea-a", "tea-b"}}},
		Audit:         audit,
		Now:           func() time.Time { return accessNow },
	}
}

func TestRecordGrantWritesOneRowPerWorkspaceFromTheReportedConsent(t *testing.T) {
	newer := consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(-time.Second), "openid")
	newer["consent_request_id"] = "consent-newer"
	hydra := &accessHydra{sessions: []map[string]any{
		newer,
		consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(-time.Minute), "openid", "offline_access", "bex.read"),
		consentFixture("dcr-other", "Other", false, accessNow.Add(-time.Minute), "bex.write"),
	}}
	rows := &trail{}
	recorded, err := newAccess(hydra.server(t), rows).RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude")
	if err != nil || !recorded {
		t.Fatalf("RecordGrant = %v, %v; want recorded", recorded, err)
	}
	if len(rows.rows) != 2 {
		t.Fatalf("rows = %+v, want one per workspace", rows.rows)
	}
	handled := accessNow.Add(-time.Minute)
	for i, workspace := range []string{"tea-a", "tea-b"} {
		ev := rows.rows[i]
		if ev.Verb != core.AuditVerbGrantOAuthAccess || ev.Caller != "human-1" || ev.CallerMethod != "session" ||
			ev.Resource != core.WorkspaceObject(workspace) || ev.Target != "oauth-client:dcr-claude" ||
			ev.TargetName != "Claude Code" || ev.Outcome != core.AuditAllowed || !ev.At.Equal(handled) {
			t.Errorf("row %d = %+v", i, ev)
		}
		// The reported consent's scopes, not another's or the union.
		if !reflect.DeepEqual(ev.OAuthGrantScopes, []string{"openid", "offline_access", "bex.read"}) {
			t.Errorf("row %d scopes = %v", i, ev.OAuthGrantScopes)
		}
		if !strings.HasPrefix(ev.ID, "aud-") {
			t.Errorf("row %d id = %q, want a derived aud- id", i, ev.ID)
		}
	}
	if rows.rows[0].ID == rows.rows[1].ID {
		t.Errorf("both workspaces got the id %q", rows.rows[0].ID)
	}

	// A repeated report of the same consent derives the same ids, which the
	// store's ON CONFLICT DO NOTHING turns into no new rows.
	again := &trail{}
	if _, err := newAccess(hydra.server(t), again).RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude"); err != nil {
		t.Fatal(err)
	}
	if again.rows[0].ID != rows.rows[0].ID || again.rows[1].ID != rows.rows[1].ID {
		t.Errorf("retry ids = %s, %s; want %s, %s", again.rows[0].ID, again.rows[1].ID, rows.rows[0].ID, rows.rows[1].ID)
	}
}

func TestRecordGrantRecordsNothingHydraDoesNotVouchFor(t *testing.T) {
	earlier := consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(-time.Minute), "openid")
	earlier["consent_request_id"] = "consent-earlier"
	cases := map[string][]map[string]any{
		// The browser has not taken the approval back to Hydra yet: the client's
		// earlier approval is not the one being reported.
		"another consent of the client": {earlier},
		// A forged report: the caller never consented to this client.
		"no consent for the client": {consentFixture("dcr-other", "Other", false, accessNow.Add(-time.Minute), "openid")},
		// An old consent re-reported, or a remembered one Hydra skipped.
		"consent older than the window": {consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(-GrantWindow-time.Second), "openid")},
		"consent dated in the future":   {consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(2*grantClockSkew), "openid")},
		// The platform's own sign-in clients: a bex CLI login is not an agent
		// being given access.
		"skip_consent platform client": {consentFixture("dcr-claude", "bex CLI", true, accessNow.Add(-time.Minute), "openid")},
	}
	for name, sessions := range cases {
		t.Run(name, func(t *testing.T) {
			rows := &trail{}
			recorded, err := newAccess((&accessHydra{sessions: sessions}).server(t), rows).
				RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude")
			if err != nil || recorded || len(rows.rows) != 0 {
				t.Fatalf("RecordGrant = %v, %v, rows %+v; want nothing recorded", recorded, err, rows.rows)
			}
		})
	}
}

func TestRecordGrantFailsClosedWhenHydraOrTheMembershipsCannotAnswer(t *testing.T) {
	rows := &trail{}
	_, err := newAccess((&accessHydra{listStatus: http.StatusBadGateway}).server(t), rows).
		RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude")
	if err == nil || len(rows.rows) != 0 {
		t.Fatalf("Hydra down: err %v, rows %+v; want an error and nothing recorded", err, rows.rows)
	}

	access := newAccess((&accessHydra{sessions: []map[string]any{
		consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(-time.Minute), "openid"),
	}}).server(t), rows)
	access.Workspaces = memberships{err: errors.New("store down")}
	if _, err := access.RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude"); err == nil || len(rows.rows) != 0 {
		t.Fatalf("store down: err %v, rows %+v", err, rows.rows)
	}
}

// The error is what makes the dashboard report the approval again.
func TestRecordGrantIsAnErrorUntilItsRowsLand(t *testing.T) {
	rows := &trail{err: errors.New("db down")}
	access := newAccess((&accessHydra{sessions: []map[string]any{
		consentFixture("dcr-claude", "Claude Code", false, accessNow.Add(-time.Minute), "openid"),
	}}).server(t), rows)
	if recorded, err := access.RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude"); recorded || !errors.Is(err, rows.err) {
		t.Fatalf("RecordGrant = %v, %v with no row written; want the sink's error", recorded, err)
	}
	rows.err = nil
	if recorded, err := access.RecordGrant(context.Background(), "human-1", "dcr-claude", "consent-dcr-claude"); !recorded || err != nil {
		t.Fatalf("the repeated report = %v, %v; want recorded", recorded, err)
	}
	if len(rows.rows) != 2 {
		t.Errorf("rows = %+v, want one per workspace over both tries", rows.rows)
	}
}

// revocationHydra holds a member's grants to two agents, one approved twice.
func revocationHydra() *accessHydra {
	return &accessHydra{sessions: []map[string]any{
		consentFixture("claude", "Claude Code", false, accessNow.Add(-time.Hour), "openid"),
		consentFixture("codex", "Codex", false, accessNow.Add(-time.Hour), "openid"),
		consentFixture("claude", "Claude Code", false, accessNow.Add(-time.Minute), "bex.read"),
	}}
}

// rowsOf is each audit row as "resource target name", after checking what every
// revocation row has in common.
func rowsOf(t *testing.T, rows []core.AuditEvent) []string {
	t.Helper()
	got := []string{}
	for _, ev := range rows {
		if ev.Verb != core.AuditVerbRevokeOAuthAccess || ev.Caller != "human-1" || ev.CallerMethod != "session" ||
			ev.Outcome != core.AuditAllowed || !ev.At.Equal(accessNow) || ev.OAuthGrantScopes != nil {
			t.Errorf("row = %+v", ev)
		}
		got = append(got, ev.Resource+" "+ev.Target+" "+ev.TargetName)
	}
	return got
}

func assertEqual(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestRevokeEndsTheGrantAtHydraThenRecordsItInEachWorkspace(t *testing.T) {
	hydra, rows := revocationHydra(), &trail{}
	access := newAccess(hydra.server(t), rows)
	ended, err := access.Revoke(context.Background(), "human-1", "claude")
	if err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "ended", ended, []string{"claude"})
	assertEqual(t, "Hydra deletes", hydra.deletes, []string{"client=claude"})
	assertEqual(t, "markers", access.Markers.(*markerCalls).calls, []string{"human-1 claude"})
	assertEqual(t, "rows", rowsOf(t, rows.rows), []string{
		"workspace:tea-a oauth-client:claude Claude Code",
		"workspace:tea-b oauth-client:claude Claude Code",
	})
	if len(hydra.sessions) != 1 {
		t.Errorf("Hydra still holds %v, want codex alone", hydra.sessions)
	}
}

// Hydra accepts the delete of a grant nobody gave, so only its listing says
// there was one. The marker still moves: a repeat after a marker that failed
// finds nothing listed either.
func TestRevokeRecordsOnlyAGrantHydraListed(t *testing.T) {
	for _, client := range []string{"never-approved", ".", "all=true&client=claude"} {
		t.Run(client, func(t *testing.T) {
			hydra, rows := revocationHydra(), &trail{}
			access := newAccess(hydra.server(t), rows)
			ended, err := access.Revoke(context.Background(), "human-1", client)
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, "ended", ended, []string{})
			assertEqual(t, "rows", rowsOf(t, rows.rows), []string{})
			assertEqual(t, "markers", access.Markers.(*markerCalls).calls, []string{"human-1 " + client})
			if len(hydra.sessions) != 3 {
				t.Errorf("Hydra holds %v, want every grant untouched", hydra.sessions)
			}
		})
	}
}

func TestRevokeAllEndsEveryGrantAndNamesTheListedOnes(t *testing.T) {
	for name, tc := range map[string]struct {
		hydra   *accessHydra
		ended   []string
		markers string
		targets []string
	}{
		"listed": {revocationHydra(), []string{"claude", "codex"}, "human-1 claude,codex,bex-mobile",
			[]string{"oauth-client:claude Claude Code", "oauth-client:codex Codex", "oauth-clients:all "}},
		// Hydra may hold grants it does not list, so none listed is no reason to stop.
		"none listed":       {&accessHydra{}, []string{}, "human-1 bex-mobile", []string{"oauth-clients:all "}},
		"a listing refused": {&accessHydra{listStatus: http.StatusBadGateway}, []string{}, "human-1 bex-mobile", []string{"oauth-clients:all "}},
	} {
		t.Run(name, func(t *testing.T) {
			rows := &trail{}
			access := newAccess(tc.hydra.server(t), rows)
			ended, err := access.RevokeAll(context.Background(), "human-1")
			if err != nil {
				t.Fatal(err)
			}
			assertEqual(t, "ended", ended, tc.ended)
			assertEqual(t, "Hydra deletes", tc.hydra.deletes, []string{"all=true"})
			// One call however many clients: they move together.
			assertEqual(t, "markers", access.Markers.(*markerCalls).calls, []string{tc.markers})
			var want []string
			for _, workspace := range []string{"workspace:tea-a ", "workspace:tea-b "} {
				for _, target := range tc.targets {
					want = append(want, workspace+target)
				}
			}
			assertEqual(t, "rows", rowsOf(t, rows.rows), want)
		})
	}
}

// A listing Hydra does not answer in time ends the access all the same, and
// leaves no row naming a client nobody confirmed.
func TestAStalledListingNamesNoClientAndStopsNoRevocation(t *testing.T) {
	hydra, rows := &accessHydra{stalled: true}, &trail{}
	access := newAccess(hydra.server(t), rows)
	started := time.Now()
	ended, err := access.Revoke(context.Background(), "human-1", "claude")
	if err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(started); waited > 2*listTimeout {
		t.Errorf("waited %s for the listing, want about %s", waited, listTimeout)
	}
	assertEqual(t, "ended", ended, []string{})
	assertEqual(t, "Hydra deletes", hydra.deletes, []string{"client=claude"})
	assertEqual(t, "rows", rowsOf(t, rows.rows), []string{})
}

func TestARevocationHydraRefusesMovesNoMarkerAndRecordsNothing(t *testing.T) {
	hydra, rows := revocationHydra(), &trail{}
	hydra.deleteStatus = http.StatusInternalServerError
	access := newAccess(hydra.server(t), rows)
	if _, err := access.Revoke(context.Background(), "human-1", "claude"); err == nil {
		t.Error("Revoke succeeded though Hydra refused the delete")
	}
	if _, err := access.RevokeAll(context.Background(), "human-1"); err == nil {
		t.Error("RevokeAll succeeded though Hydra refused the delete")
	}
	if calls := access.Markers.(*markerCalls).calls; len(calls) != 0 || len(rows.rows) != 0 {
		t.Errorf("markers %q, rows %+v; want neither", calls, rows.rows)
	}
}

// The grant is gone from Hydra once the marker fails, so the repeat the error
// asks for could not record it any more.
func TestAMarkerThatFailsIsAnErrorButTheRevocationIsRecordedOnce(t *testing.T) {
	rows, markers := &trail{}, &markerCalls{err: errors.New("db down")}
	access := newAccess(revocationHydra().server(t), rows)
	access.Markers = markers
	if _, err := access.Revoke(context.Background(), "human-1", "claude"); err == nil {
		t.Fatal("want the marker's failure")
	}
	markers.err = nil
	if _, err := access.Revoke(context.Background(), "human-1", "claude"); err != nil {
		t.Fatal(err)
	}
	assertEqual(t, "markers", markers.calls, []string{"human-1 claude", "human-1 claude"})
	if len(rows.rows) != 2 {
		t.Errorf("rows = %+v, want one per workspace over both tries", rows.rows)
	}
}

// Two revocations can both read the listing before either delete. Their rows
// then share an id, which the store records once; a later approval has another.
func TestRevocationsOfOneApprovalShareTheirRowIDs(t *testing.T) {
	ids := func(approved time.Time) [2]string {
		rows := &trail{}
		hydra := &accessHydra{sessions: []map[string]any{consentFixture("claude", "Claude Code", false, approved, "openid")}}
		if _, err := newAccess(hydra.server(t), rows).Revoke(context.Background(), "human-1", "claude"); err != nil {
			t.Fatal(err)
		}
		if len(rows.rows) != 2 || !strings.HasPrefix(rows.rows[0].ID, "aud-") {
			t.Fatalf("rows = %+v, want two with derived ids", rows.rows)
		}
		return [2]string{rows.rows[0].ID, rows.rows[1].ID}
	}
	first := ids(accessNow.Add(-time.Hour))
	if again := ids(accessNow.Add(-time.Hour)); again != first || first[0] == first[1] {
		t.Errorf("ids = %v then %v, want the same pair of two", first, again)
	}
	if later := ids(accessNow.Add(-time.Minute)); later[0] == first[0] {
		t.Errorf("a later approval's revocation reuses the id %s", later[0])
	}
}

// Access has ended once Hydra answers: a caller that stops waiting then, a
// membership the store cannot list, or rows that do not land, does not undo it.
func TestWhatFollowsHydrasRevocationDoesNotFailIt(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	hydra, rows := revocationHydra(), &trail{}
	access := newAccess(hydra.server(t), rows)
	access.Client = &http.Client{Transport: cancelAfterDelete{cancel}}
	if _, err := access.Revoke(ctx, "human-1", "claude"); err != nil || ctx.Err() == nil {
		t.Fatalf("Revoke = %v with the caller gone = %v, want success", err, ctx.Err())
	}
	if len(rows.rows) != 2 {
		t.Errorf("rows = %+v, want one per workspace", rows.rows)
	}

	access = newAccess(revocationHydra().server(t), rows)
	access.Workspaces = memberships{err: errors.New("store down")}
	if ended, err := access.Revoke(context.Background(), "human-1", "claude"); err != nil || len(ended) != 1 {
		t.Errorf("Revoke = %v, %v without the memberships; want claude ended", ended, err)
	}

	access = newAccess(revocationHydra().server(t), &trail{err: errors.New("db down")})
	if ended, err := access.Revoke(context.Background(), "human-1", "claude"); err != nil || len(ended) != 1 {
		t.Errorf("Revoke = %v, %v without its rows; want claude ended", ended, err)
	}
}

// cancelAfterDelete cancels the request's context once Hydra took the delete.
type cancelAfterDelete struct{ cancel context.CancelFunc }

func (c cancelAfterDelete) RoundTrip(r *http.Request) (*http.Response, error) {
	resp, err := http.DefaultTransport.RoundTrip(r)
	if r.Method == http.MethodDelete {
		c.cancel()
	}
	return resp, err
}
