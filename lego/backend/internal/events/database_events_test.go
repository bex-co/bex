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

package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// database_events_test.go pins databaseEvents (w37/m969): a managed
// Postgres's events for its Metrics charts, Render's read.

// sampleDatabase is a managed Postgres owned by tenant ("" for an
// unlabelled, hand-applied one).
func sampleDatabase(tenant string) *appv1alpha1.Database {
	d := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: ids.New(ids.Postgres), Namespace: "default", Labels: map[string]string{}}}
	if tenant != "" {
		d.Labels[core.LabelTenant] = tenant
	}
	return d
}

// databaseRows are a restart (an audit effect) and a backup (an observed
// fact), newest first, as the store answers them.
func databaseRows(databaseID string) []store.ServiceEventLookup {
	enabled := true
	return []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "fact:backup-1", At: now.Add(-time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupCompleted}, ServiceID: databaseID},
		{Event: store.ServiceEventRow{Key: "aud-pool:", At: now.Add(-2 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresPoolerChanged, Caller: "user-x", ConnectionPoolEnabled: &enabled}, ServiceID: databaseID},
		{Event: store.ServiceEventRow{Key: "aud-restart:", At: now.Add(-3 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresRestarted, Caller: "user-x"}, ServiceID: databaseID},
	}
}

// Each event databaseEvents lists is the event serviceEvent(id) answers for
// its id, field for field, through the GraphQL a client reads, and the one
// REST GET /v1/events/{eventId} answers.
func TestDatabaseEventsAnswerEachEventAsServiceEventDoes(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{databaseRows: databaseRows(db.Name)}
	svc := newService(st, db)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	const fields = `id type serviceId timestamp cursor details { user { id } enabled leaderId status }`
	do := func(query string) map[string]any {
		t.Helper()
		result := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
		if len(result.Errors) > 0 {
			t.Fatalf("%s: %v", query, result.Errors)
		}
		raw, _ := json.Marshal(result.Data)
		var data map[string]any
		_ = json.Unmarshal(raw, &data)
		return data
	}

	page := do(fmt.Sprintf(`{ databaseEvents(databaseId: %q) { cursor hasMore events { %s } } }`, db.Name, fields))["databaseEvents"].(map[string]any)
	if page["hasMore"] != false || page["cursor"] != nil {
		t.Errorf("a page holding every event = hasMore %v cursor %v, want false and null", page["hasMore"], page["cursor"])
	}
	listed := page["events"].([]any)
	wantTypes := []string{TypePostgresBackupCompleted, TypePostgresConnectionPoolEnabledChanged, TypePostgresRestarted}
	if len(listed) != len(wantTypes) {
		t.Fatalf("listed %d events, want %d: %v", len(listed), len(wantTypes), listed)
	}
	for i, event := range listed {
		event := event.(map[string]any)
		if event["type"] != wantTypes[i] || event["serviceId"] != db.Name {
			t.Errorf("event %d = %v, want a %s of %s", i, event, wantTypes[i], db.Name)
		}
		st.lookup = st.databaseRows[i]
		single := do(fmt.Sprintf(`{ serviceEvent(id: %q) { %s } }`, event["id"], fields))["serviceEvent"]
		if !reflect.DeepEqual(event, single) {
			t.Errorf("listed event %d = %v, serviceEvent(id) = %v; want the same object", i, event, single)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+event["id"].(string), nil))
		var rest map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &rest)
		if rec.Code != http.StatusOK || rest["id"] != event["id"] || rest["type"] != event["type"] || rest["serviceId"] != db.Name {
			t.Errorf("REST GET of listed event %d = %d %v, want the same id, type and database", i, rec.Code, rest)
		}
	}
	if st.gotDatabaseOwner != "tea-a" || st.gotDatabaseID != db.Name {
		t.Errorf("store asked for %q in %q, want %q in the database's own workspace tea-a", st.gotDatabaseID, st.gotDatabaseOwner, db.Name)
	}
}

// A page holds limit events, and one more read says hasMore and names, as its
// cursor, when the first event it left out happened, which the next page
// passes as before (Render's paging).
func TestListDatabasePagesWithRendersCursor(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{databaseRows: databaseRows(db.Name)}
	svc := newService(st, db)

	page, err := svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if st.gotDatabase.Limit != 3 {
		t.Errorf("store limit = %d, want the page's 2 and one more to learn hasMore", st.gotDatabase.Limit)
	}
	wantCursor := st.databaseRows[2].Event.At.UTC().Format(time.RFC3339Nano)
	if len(page.Events) != 2 || !page.HasMore || page.Cursor != wantCursor {
		t.Errorf("page = %d events, hasMore %v, cursor %q; want 2, true, %q", len(page.Events), page.HasMore, page.Cursor, wantCursor)
	}

	st.databaseRows = st.databaseRows[:2]
	page, err = svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Events) != 2 || page.HasMore || page.Cursor != "" {
		t.Errorf("last page = %d events, hasMore %v, cursor %q; want 2, false and none", len(page.Events), page.HasMore, page.Cursor)
	}
}

// The window is serviceEvents': the last hour without after, an explicit
// after and before as given, and an older after clamped to
// BEX_MAX_QUERY_HOURS (w2/m1008).
func TestListDatabaseWindow(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{}
	svc := newService(st, db)
	if _, err := svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{}); err != nil {
		t.Fatal(err)
	}
	if want := now.Add(-DefaultWindow); !st.gotDatabase.Since.Equal(want) || !st.gotDatabase.Until.IsZero() || st.gotDatabase.Ascending {
		t.Errorf("default window = %+v, want since %s, open until, newest first", st.gotDatabase, want)
	}
	after, before := now.Add(-48*time.Hour), now.Add(-time.Hour)
	if _, err := svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{After: after, Before: before, Ascending: true}); err != nil {
		t.Fatal(err)
	}
	if !st.gotDatabase.Since.Equal(after) || !st.gotDatabase.Until.Equal(before) || !st.gotDatabase.Ascending {
		t.Errorf("explicit window = %+v, want %s to %s, oldest first", st.gotDatabase, after, before)
	}
	svc.MaxQueryHours = 24
	if _, err := svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{After: now.Add(-25 * time.Hour)}); err != nil {
		t.Fatalf("25h window with a 24h cap = %v, want it clamped", err)
	}
	if want := now.Add(-24 * time.Hour); !st.gotDatabase.Since.Equal(want) {
		t.Errorf("25h window with a 24h cap reads from %s, want %s", st.gotDatabase.Since, want)
	}
}

// include runs in SQL, before the LIMIT, as serviceEvents' type does: the
// verbs and the fact types that produce the types asked for, every one of
// either without it, and none of either for a type bex does not have.
func TestListDatabasePushesIncludeDown(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{}
	svc := newService(st, db)
	read := func(types ...string) store.DatabaseEventFilter {
		t.Helper()
		if _, err := svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{Types: types}); err != nil {
			t.Fatal(err)
		}
		return st.gotDatabase
	}

	all := read()
	if len(all.Verbs) != len(databaseAuditEventTypes) || all.FactTypes != nil {
		t.Errorf("no include = %d verbs, fact types %v; want every datastore verb and every fact", len(all.Verbs), all.FactTypes)
	}
	some := read(TypePostgresRestarted, TypePostgresBackupCompleted)
	if !slices.Equal(some.Verbs, []string{core.AuditVerbPostgresRestarted}) || !slices.Contains(some.FactTypes, TypePostgresBackupCompleted) {
		t.Errorf("include restart and backup = verbs %v, fact types %v; want the restart verb and the backup fact", some.Verbs, some.FactTypes)
	}
	none := read("no_such_type")
	if none.Verbs == nil || len(none.Verbs) != 0 || slices.Contains(none.FactTypes, TypePostgresBackupCompleted) {
		t.Errorf("an unknown type = verbs %v, fact types %v; want no verb and no known fact", none.Verbs, none.FactTypes)
	}
}

// A Key Value's, a service's or a malformed id is refused with a named error,
// and no event is read.
func TestListDatabaseRefusesWhatIsNotAPostgres(t *testing.T) {
	for _, id := range []string{ids.New(ids.KeyValue), ids.New(ids.Service), "orders"} {
		st := &fakeStore{}
		_, err := newService(st).ListDatabase(context.Background(), id, DatabaseFilter{})
		var apiErr *core.CodedError
		if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &apiErr) || apiErr.Code != DatabaseIDInvalidCode {
			t.Errorf("%s = %v, want the named %s bad request", id, err, DatabaseIDInvalidCode)
		}
		if st.databaseListCalls != 0 {
			t.Errorf("%s read the event store", id)
		}
	}
}

// A caller outside the database's workspace is refused as serviceEvents
// refuses one, without reading its events; a member of it reads them there.
func TestListDatabaseRefusesAnotherWorkspacesDatabase(t *testing.T) {
	db := sampleDatabase("tea-b")
	as := func(subject string) context.Context {
		return core.WithIdentity(t.Context(), core.Identity{Subject: subject, Method: "session"})
	}
	st := &fakeStore{databaseRows: databaseRows(db.Name)}
	svc := newService(st, db)
	svc.Workspace = coretest.Members{"alice": {"tea-a", "tea-b"}, "mallory": {"tea-m"}}

	if _, err := svc.ListDatabase(as("mallory"), db.Name, DatabaseFilter{}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("non-member = %v, want forbidden", err)
	}
	if st.databaseListCalls != 0 {
		t.Fatalf("the non-member's read reached the event store")
	}
	page, err := svc.ListDatabase(as("alice"), db.Name, DatabaseFilter{})
	if err != nil || len(page.Events) != 3 {
		t.Fatalf("member = %d events, %v; want the database's 3", len(page.Events), err)
	}
	if st.gotDatabaseOwner != "tea-b" {
		t.Errorf("read in %q, want the database's own workspace tea-b", st.gotDatabaseOwner)
	}
}

func TestListDatabaseEdges(t *testing.T) {
	db := sampleDatabase("tea-a")
	if _, err := newService(&fakeStore{}, db).ListDatabase(context.Background(), ids.New(ids.Postgres), DatabaseFilter{}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown database = %v, want not found", err)
	}
	if _, err := newService(nil, db).ListDatabase(context.Background(), db.Name, DatabaseFilter{}); !errors.Is(err, core.ErrEventsUnavailable) {
		t.Errorf("store-less = %v, want core.ErrEventsUnavailable", err)
	}
	deleting := sampleDatabase("tea-a")
	deleting.Finalizers = []string{"bex.co/test"}
	deleting.DeletionTimestamp = &metav1.Time{Time: now}
	if _, err := newService(&fakeStore{}, deleting).ListDatabase(context.Background(), deleting.Name, DatabaseFilter{}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("deleting database = %v, want not found", err)
	}
	st := &fakeStore{databaseRows: databaseRows("dpg-other")}
	unlabelled := sampleDatabase("")
	page, err := newService(st, unlabelled).ListDatabase(context.Background(), unlabelled.Name, DatabaseFilter{})
	if err != nil || len(page.Events) != 0 || st.databaseListCalls != 0 {
		t.Errorf("unlabelled database = %+v, %v (%d store reads); want no events, never another's", page, err, st.databaseListCalls)
	}
}

// The GraphQL arguments are Render's: descending: false reads oldest first,
// include names the types, and a malformed after is a named bad request.
func TestDatabaseEventsArguments(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{}
	svc := newService(st, db)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	do := func(args string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: fmt.Sprintf(`{ databaseEvents(databaseId: %q%s) { hasMore } }`, db.Name, args)})
	}
	if r := do(`, after: "2026-07-10T10:00:00Z", before: "2026-07-10T11:30:00.5Z", descending: false, include: ["postgres_restarted"], limit: 500`); len(r.Errors) > 0 {
		t.Fatal(r.Errors)
	}
	after, _ := time.Parse(time.RFC3339, "2026-07-10T10:00:00Z")
	before, _ := time.Parse(time.RFC3339, "2026-07-10T11:30:00.5Z")
	got := st.gotDatabase
	if !got.Since.Equal(after) || !got.Until.Equal(before) || !got.Ascending || got.Limit != core.MaxPageLimit+1 ||
		!slices.Equal(got.Verbs, []string{core.AuditVerbPostgresRestarted}) {
		t.Errorf("arguments read as %+v, want the window, oldest first, the restart verb and bex's page cap", got)
	}
	if r := do(``); len(r.Errors) > 0 || st.gotDatabase.Ascending {
		t.Errorf("no descending = %v, ascending %v; want newest first", r.Errors, st.gotDatabase.Ascending)
	}
	if r := do(`, after: "yesterday"`); len(r.Errors) == 0 {
		t.Error("a malformed after was accepted")
	}
	// An explicit empty bound is refused like a malformed one, as
	// serviceEvents refuses an empty startTime (w2/m1008, w2/m1010): it
	// must not read as the omitted bound's default window.
	for field, args := range map[string]string{"after": `, after: ""`, "before": `, before: ""`} {
		r := do(args)
		if len(r.Errors) == 0 {
			t.Errorf("databaseEvents(%s: \"\") was accepted, want the bound's 400", field)
			continue
		}
		if !strings.Contains(r.Errors[0].Message, field) {
			t.Errorf("databaseEvents(%s: \"\") error = %q, want it to name %s", field, r.Errors[0].Message, field)
		}
	}
}

// A Postgres's owner's suspend and resume (w37/m1013) are its events, Render's
// SuspenderAdded and SuspenderRemoved: each lists with actor user and the
// person who acted, as serviceEvent(id) and REST GET /v1/events/{eventId}
// answer it, and include narrows to them.
func TestDatabaseEventsListTheOwnersSuspendAndResume(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{databaseRows: []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "aud-resume:", At: now.Add(-time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresResumed, Caller: "user-y"}, ServiceID: db.Name},
		{Event: store.ServiceEventRow{Key: "aud-suspend:", At: now.Add(-2 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresSuspended, Caller: "user-x"}, ServiceID: db.Name},
	}}
	svc := newService(st, db)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	const fields = `id type serviceId timestamp details { actor suspendedByUser { id } resumedByUser { id } }`
	do := func(query string) map[string]any {
		t.Helper()
		result := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: query})
		if len(result.Errors) > 0 {
			t.Fatalf("%s: %v", query, result.Errors)
		}
		raw, _ := json.Marshal(result.Data)
		var data map[string]any
		_ = json.Unmarshal(raw, &data)
		return data
	}

	listed := do(fmt.Sprintf(`{ databaseEvents(databaseId: %q) { events { %s } } }`, db.Name, fields))["databaseEvents"].(map[string]any)["events"].([]any)
	want := []struct{ typ, userField, user string }{
		{TypeSuspenderRemoved, "resumedByUser", "user-y"},
		{TypeSuspenderAdded, "suspendedByUser", "user-x"},
	}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want the suspend and the resume: %v", len(listed), listed)
	}
	for i, w := range want {
		event := listed[i].(map[string]any)
		details := event["details"].(map[string]any)
		user, _ := details[w.userField].(map[string]any)
		if event["type"] != w.typ || details["actor"] != core.SuspenderUser || user == nil || user["id"] != w.user {
			t.Errorf("event %d = %v, want a %s with actor user and %s %s", i, event, w.typ, w.userField, w.user)
		}
		st.lookup = st.databaseRows[i]
		if single := do(fmt.Sprintf(`{ serviceEvent(id: %q) { %s } }`, event["id"], fields))["serviceEvent"]; !reflect.DeepEqual(event, single) {
			t.Errorf("listed event %d = %v, serviceEvent(id) = %v; want the same object", i, event, single)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+event["id"].(string), nil))
		var rest struct {
			Type    string         `json:"type"`
			Details map[string]any `json:"details"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &rest)
		restUser, _ := rest.Details[w.userField].(map[string]any)
		if rec.Code != http.StatusOK || rest.Type != w.typ || rest.Details["actor"] != core.SuspenderUser || restUser == nil || restUser["id"] != w.user {
			t.Errorf("REST GET of listed event %d = %d %s, want the %s with actor user and %s", i, rec.Code, rec.Body, w.typ, w.user)
		}
	}

	for _, c := range []struct {
		include string
		verb    string
	}{{TypeSuspenderAdded, core.AuditVerbPostgresSuspended}, {TypeSuspenderRemoved, core.AuditVerbPostgresResumed}} {
		if _, err := svc.ListDatabase(context.Background(), db.Name, DatabaseFilter{Types: []string{c.include}}); err != nil {
			t.Fatal(err)
		}
		if got := st.gotDatabase; !slices.Equal(got.Verbs, []string{c.verb}) || !slices.Equal(got.FactTypes, []string{c.include}) {
			t.Errorf("include %s = verbs %v, fact types %v; want only %s and the platform's %s facts", c.include, got.Verbs, got.FactTypes, c.verb, c.include)
		}
	}
}

// The platform's suspension of a Postgres and its lifting (w37/m1013 t003)
// list with the suspender as Render's actor and no user, the reason the fact
// keeps never echoed as its own field.
func TestDatabaseEventsListThePlatformsSuspensions(t *testing.T) {
	db := sampleDatabase("tea-a")
	st := &fakeStore{databaseRows: []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "fact:dpg:suspender_removed:billing", At: now.Add(-time.Minute), Source: store.EventSourceFact, FactType: TypeSuspenderRemoved, ReasonCode: core.SuspenderBilling}, ServiceID: db.Name},
		{Event: store.ServiceEventRow{Key: "fact:dpg:suspender_added:admin", At: now.Add(-2 * time.Minute), Source: store.EventSourceFact, FactType: TypeSuspenderAdded, ReasonCode: core.SuspenderAdmin}, ServiceID: db.Name},
	}}
	page, err := newService(st, db).ListDatabase(context.Background(), db.Name, DatabaseFilter{})
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ typ, actor string }{{TypeSuspenderRemoved, core.SuspenderBilling}, {TypeSuspenderAdded, core.SuspenderAdmin}}
	if len(page.Events) != len(want) {
		t.Fatalf("listed %d events, want %d", len(page.Events), len(want))
	}
	for i, w := range want {
		d := page.Events[i].Details
		if page.Events[i].Type != w.typ || d.Actor != w.actor || d.SuspendedByUser != nil || d.ResumedByUser != nil || d.ReasonCode != "" {
			t.Errorf("event %d = %s %+v, want a %s with actor %s, no user and no reasonCode", i, page.Events[i].Type, d, w.typ, w.actor)
		}
	}
}

type databaseEventSurfaces struct {
	t       *testing.T
	dbName  string
	st      *fakeStore
	svc     *Service
	schema  graphql.Schema
	mux     *http.ServeMux
	session *mcp.ClientSession
}

type wireEvent struct {
	Type      string         `json:"type"`
	Timestamp string         `json:"timestamp"`
	Details   map[string]any `json:"details"`
}

func newDatabaseEventSurfaces(t *testing.T, rows []store.ServiceEventLookup) *databaseEventSurfaces {
	t.Helper()
	db := sampleDatabase("tea-a")
	for i := range rows {
		rows[i].ServiceID = db.Name
	}
	st := &fakeStore{databaseRows: rows}
	svc := newService(st, db)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	server := mcp.NewServer(&mcp.Implementation{Name: "db-events", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "db-events", Version: "0"}, nil).Connect(t.Context(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return &databaseEventSurfaces{t: t, dbName: db.Name, st: st, svc: svc, schema: schema, mux: mux, session: session}
}

func (s *databaseEventSurfaces) gql(query string) map[string]any {
	s.t.Helper()
	res := graphql.Do(graphql.Params{Schema: s.schema, Context: s.t.Context(), RequestString: query})
	if len(res.Errors) > 0 {
		s.t.Fatalf("%s: %v", query, res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	return data
}

func (s *databaseEventSurfaces) listGQL(fields string) []map[string]any {
	s.t.Helper()
	raw := s.gql(fmt.Sprintf(`{ databaseEvents(databaseId: %q) { events { %s } } }`, s.dbName, fields))["databaseEvents"].(map[string]any)["events"].([]any)
	out := make([]map[string]any, len(raw))
	for i, item := range raw {
		out[i] = item.(map[string]any)
	}
	return out
}

func (s *databaseEventSurfaces) checkSingleEvent(i int, listed map[string]any, fields string) (rest, mcpEv wireEvent) {
	s.t.Helper()
	s.st.lookup = s.st.databaseRows[i]
	id := listed["id"].(string)
	single := s.gql(fmt.Sprintf(`{ serviceEvent(id: %q) { %s } }`, id, fields))["serviceEvent"]
	if !reflect.DeepEqual(listed, single) {
		s.t.Errorf("serviceEvent[%d] = %v, databaseEvents = %v", i, single, listed)
	}
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/events/"+id, nil))
	if rec.Code != http.StatusOK {
		s.t.Fatalf("REST[%d] status %d: %s", i, rec.Code, rec.Body)
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rest)
	called, err := s.session.CallTool(s.t.Context(), &mcp.CallToolParams{Name: "get_service_event", Arguments: map[string]any{"id": id}})
	if err != nil || called.IsError {
		s.t.Fatalf("MCP[%d]: %v %+v", i, err, called)
	}
	rawMCP, _ := json.Marshal(called.StructuredContent)
	var wrapped struct {
		Event wireEvent `json:"event"`
	}
	_ = json.Unmarshal(rawMCP, &wrapped)
	return rest, wrapped.Event
}

// TestDatabaseEventsDiskAutoscalingEnabled is w37/m1014 t002: an enable, a
// disable and a pre-migration row each read their recorded enabled value (or
// none) consistently across GraphQL databaseEvents, GraphQL serviceEvent(id),
// REST GET /v1/events/{eventId} and MCP get_service_event.
func TestDatabaseEventsDiskAutoscalingEnabled(t *testing.T) {
	on, off := true, false
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "aud-da-on:", At: now.Add(-time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresDiskAutoscalingChanged, AuditChanges: store.AuditChanges{DiskAutoscalingEnabled: &on}}},
		{Event: store.ServiceEventRow{Key: "aud-da-off:", At: now.Add(-2 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresDiskAutoscalingChanged, AuditChanges: store.AuditChanges{DiskAutoscalingEnabled: &off}}},
		{Event: store.ServiceEventRow{Key: "aud-da-legacy:", At: now.Add(-3 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresDiskAutoscalingChanged}},
	})
	const fields = `id type serviceId timestamp details { enabled }`
	listed := surf.listGQL(fields)
	want := []any{true, false, nil}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, wantEnabled := range want {
		ev := listed[i]
		if ev["type"] != TypePostgresDiskAutoscalingEnabledChanged || ev["details"].(map[string]any)["enabled"] != wantEnabled {
			t.Errorf("databaseEvents[%d] = %v, want enabled=%v", i, ev, wantEnabled)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			val, ok := got.Details["enabled"]
			if got.Type != TypePostgresDiskAutoscalingEnabledChanged || ok != (wantEnabled != nil) || (ok && val != wantEnabled) {
				t.Errorf("%s[%d] = %+v, want enabled=%v", name, i, got, wantEnabled)
			}
		}
	}
}

// TestDatabaseEventsHAStatusChangedMessage is w37/m1014 t003: an HA enable, a
// disable and a row with no recorded value each read their message (or none)
// consistently across GraphQL databaseEvents, GraphQL serviceEvent(id), REST
// GET /v1/events/{eventId} and MCP get_service_event.
func TestDatabaseEventsHAStatusChangedMessage(t *testing.T) {
	on, off := true, false
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "aud-ha-on:", At: now.Add(-time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged, HighAvailabilityEnabled: &on}},
		{Event: store.ServiceEventRow{Key: "aud-ha-off:", At: now.Add(-2 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged, HighAvailabilityEnabled: &off}},
		{Event: store.ServiceEventRow{Key: "aud-ha-nil:", At: now.Add(-3 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged}},
	})
	const fields = `id type serviceId timestamp details { message fromStatus toStatus }`
	listed := surf.listGQL(fields)
	want := []string{"High availability enabled", "High availability disabled", ""}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, wantMsg := range want {
		ev := listed[i]
		if ev["type"] != TypePostgresHAStatusChanged || ev["details"].(map[string]any)["message"] != wantMsg {
			t.Errorf("databaseEvents[%d] = %v, want message=%q", i, ev, wantMsg)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			val, ok := got.Details["message"]
			if got.Type != TypePostgresHAStatusChanged || ok != (wantMsg != "") || (ok && val != wantMsg) {
				t.Errorf("%s[%d] = %+v, want message=%q", name, i, got, wantMsg)
			}
		}
	}
}

// TestDatabaseEventsPostgresUnavailableOOM is w37/m1014 t004: an OOM Postgres
// outage reads reasonCode "oom_killed" and oom true across GraphQL
// databaseEvents, GraphQL serviceEvent(id), REST GET /v1/events/{eventId} and
// MCP get_service_event; another outage reads reasonCode "readiness_failed"
// and no oom.
func TestDatabaseEventsPostgresUnavailableOOM(t *testing.T) {
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "fact:dpg:unavail:oom", At: now.Add(-time.Minute), Source: store.EventSourceFact, FactType: TypePostgresUnavailable, ReasonCode: store.EventReasonOOMKilled}},
		{Event: store.ServiceEventRow{Key: "fact:dpg:unavail:ready", At: now.Add(-2 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresUnavailable, ReasonCode: store.EventReasonReadinessFailed}},
	})
	const fields = `id type serviceId timestamp details { reasonCode oom }`
	listed := surf.listGQL(fields)
	want := []struct {
		reason string
		oom    any
	}{
		{store.EventReasonOOMKilled, true},
		{store.EventReasonReadinessFailed, nil},
	}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, w := range want {
		ev := listed[i]
		details := ev["details"].(map[string]any)
		if ev["type"] != TypePostgresUnavailable || details["reasonCode"] != w.reason || details["oom"] != w.oom {
			t.Errorf("databaseEvents[%d] = %v, want reasonCode=%q oom=%v", i, ev, w.reason, w.oom)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			val, ok := got.Details["oom"]
			if got.Type != TypePostgresUnavailable || got.Details["reasonCode"] != w.reason || ok != (w.oom != nil) || (ok && val != w.oom) {
				t.Errorf("%s[%d] = %+v, want reasonCode=%q oom=%v", name, i, got, w.reason, w.oom)
			}
		}
	}
}

// TestDatabaseEventsWALArchiveCoverageEnd is w37/m1014 t005: a WAL archive
// failure with an observed coverage end carries it as coverageEnd (RFC3339)
// while keeping timestamp at detection, across GraphQL databaseEvents, GraphQL
// serviceEvent(id), REST GET /v1/events/{eventId} and MCP get_service_event;
// an unobserved failure carries no coverageEnd.
func TestDatabaseEventsWALArchiveCoverageEnd(t *testing.T) {
	detect1 := now.Add(-time.Minute).UTC().Truncate(time.Second)
	coverageEnd := detect1.Add(-25 * time.Minute)
	detect2 := now.Add(-2 * time.Minute).UTC().Truncate(time.Second)
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "fact:dpg:wal:cov", At: detect1, Source: store.EventSourceFact, FactType: TypePostgresWALArchiveFailed, WALCoverageEnd: &coverageEnd}},
		{Event: store.ServiceEventRow{Key: "fact:dpg:wal:none", At: detect2, Source: store.EventSourceFact, FactType: TypePostgresWALArchiveFailed}},
	})
	const fields = `id type serviceId timestamp details { coverageEnd }`
	listed := surf.listGQL(fields)
	want := []struct {
		timestamp   string
		coverageEnd any
	}{
		{detect1.Format(time.RFC3339), coverageEnd.Format(time.RFC3339)},
		{detect2.Format(time.RFC3339), nil},
	}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, w := range want {
		ev := listed[i]
		if ev["type"] != TypePostgresWALArchiveFailed || ev["timestamp"] != w.timestamp || ev["details"].(map[string]any)["coverageEnd"] != w.coverageEnd {
			t.Errorf("databaseEvents[%d] = %v, want timestamp=%q coverageEnd=%v", i, ev, w.timestamp, w.coverageEnd)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			val, ok := got.Details["coverageEnd"]
			if got.Type != TypePostgresWALArchiveFailed || got.Timestamp != w.timestamp || ok != (w.coverageEnd != nil) || (ok && val != w.coverageEnd) {
				t.Errorf("%s[%d] = %+v, want timestamp=%q coverageEnd=%v", name, i, got, w.timestamp, w.coverageEnd)
			}
		}
	}
}

// TestDatabaseEventsHAAndBackupTriggers is w37/m1114 t002: HA status changes
// and logical backup events resolve and expose their triggering person (direct
// member, API key via recorded ServiceEventActor, and live API-key creator
// lookup) consistently across GraphQL databaseEvents, GraphQL serviceEvent(id),
// REST GET /v1/events/{eventId} and MCP get_service_event; pre-migration
// exports with no caller and PITR checkpoints expose no user.
func TestDatabaseEventsHAAndBackupTriggers(t *testing.T) {
	on := true
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "aud-ha-member:", At: now.Add(-time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged, Caller: "kratos-alice", HighAvailabilityEnabled: &on}},
		{Event: store.ServiceEventRow{Key: "aud-ha-key-actor:", At: now.Add(-2 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged, Caller: "key-revoked", HighAvailabilityEnabled: &on, AuditChanges: store.AuditChanges{ServiceEventActor: new("kratos-bob")}}},
		{Event: store.ServiceEventRow{Key: "aud-ha-key-live:", At: now.Add(-3 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresHAChanged, Caller: "key-live", HighAvailabilityEnabled: &on}},
		{Event: store.ServiceEventRow{Key: "aud-bak-start:", At: now.Add(-4 * time.Minute), Source: store.EventSourceAudit, Verb: core.AuditVerbPostgresBackupStarted, Caller: "key-live"}},
		{Event: store.ServiceEventRow{Key: "fact:exp-done-member", At: now.Add(-5 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupCompleted, Caller: "kratos-alice"}},
		{Event: store.ServiceEventRow{Key: "fact:exp-fail-key", At: now.Add(-6 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupFailed, Caller: "key-live"}},
		{Event: store.ServiceEventRow{Key: "fact:exp-legacy", At: now.Add(-7 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupCompleted}},
		{Event: store.ServiceEventRow{Key: "fact:pitr-done", At: now.Add(-8 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresPITRCheckpointCompleted, Caller: "kratos-alice"}},
		{Event: store.ServiceEventRow{Key: "fact:pitr-fail", At: now.Add(-9 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresPITRCheckpointFailed, Caller: "kratos-alice"}},
	})
	surf.svc.UserIDs = fakeUserIDs{
		"kratos-alice": "own-00000000000000000001",
		"kratos-bob":   "own-00000000000000000002",
	}
	surf.svc.Identities = emailLookup{
		"kratos-alice": "alice@example.com",
		"kratos-bob":   "bob@example.com",
	}
	surf.svc.KeyCreators = coretest.KeyCreators{"key-live": "kratos-bob"}

	const (
		aliceID = "usr-00000000000000000001"
		bobID   = "usr-00000000000000000002"
	)
	const fields = `id type serviceId timestamp details { user { id email } system }`
	listed := surf.listGQL(fields)
	want := []struct {
		typ   string
		id    string
		email string
	}{
		{TypePostgresHAStatusChanged, aliceID, "alice@example.com"},
		{TypePostgresHAStatusChanged, bobID, "bob@example.com"},
		{TypePostgresHAStatusChanged, bobID, "bob@example.com"},
		{TypePostgresBackupStarted, bobID, "bob@example.com"},
		{TypePostgresBackupCompleted, aliceID, "alice@example.com"},
		{TypePostgresBackupFailed, bobID, "bob@example.com"},
		{TypePostgresBackupCompleted, "", ""},
		{TypePostgresPITRCheckpointCompleted, "", ""},
		{TypePostgresPITRCheckpointFailed, "", ""},
	}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, w := range want {
		ev := listed[i]
		details := ev["details"].(map[string]any)
		var wantUser any
		if w.id != "" {
			wantUser = map[string]any{"id": w.id, "email": w.email}
		}
		if ev["type"] != w.typ || !reflect.DeepEqual(details["user"], wantUser) || details["system"] != nil {
			t.Errorf("databaseEvents[%d] = %v, want type=%q user=%v system=nil", i, ev, w.typ, wantUser)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			val, ok := got.Details["user"]
			if got.Type != w.typ || ok != (wantUser != nil) || (ok && !reflect.DeepEqual(val, wantUser)) {
				t.Errorf("%s[%d] = %+v, want type=%q user=%v", name, i, got, w.typ, wantUser)
			}
			if _, hasSystem := got.Details["system"]; hasSystem {
				t.Errorf("%s[%d] unexpectedly set system: %+v", name, i, got)
			}
		}
	}
}

// TestDatabaseEventsBackupRuntimeAndReason is w37/m1114 t004: logical exports
// and PITR checkpoints expose runtimeInSeconds and closed backupFailureReason
// consistently across GraphQL databaseEvents, GraphQL serviceEvent(id), REST
// GET /v1/events/{eventId} and MCP get_service_event, omitting absent runtime
// and non-closed failure reasons.
func TestDatabaseEventsBackupRuntimeAndReason(t *testing.T) {
	s95, s7200, s42 := int32(95), int32(7200), int32(42)
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "fact:exp-ok", At: now.Add(-time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupCompleted, RuntimeSeconds: &s95}},
		{Event: store.ServiceEventRow{Key: "fact:exp-to", At: now.Add(-2 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupFailed, RuntimeSeconds: &s7200, ReasonCode: store.EventReasonTimedOut}},
		{Event: store.ServiceEventRow{Key: "fact:exp-re", At: now.Add(-3 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupFailed, ReasonCode: store.EventReasonRetriesExhausted}},
		{Event: store.ServiceEventRow{Key: "fact:exp-plain", At: now.Add(-4 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresBackupFailed}},
		{Event: store.ServiceEventRow{Key: "fact:pitr-ok", At: now.Add(-5 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresPITRCheckpointCompleted, RuntimeSeconds: &s42}},
		{Event: store.ServiceEventRow{Key: "fact:pitr-fail", At: now.Add(-6 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresPITRCheckpointFailed, RuntimeSeconds: &s42}},
	})
	const fields = `id type serviceId timestamp details { runtimeInSeconds backupFailureReason restartReason }`
	listed := surf.listGQL(fields)
	want := []struct {
		typ    string
		rt     any
		reason any
	}{
		{TypePostgresBackupCompleted, float64(95), nil},
		{TypePostgresBackupFailed, float64(7200), "TIMED_OUT"},
		{TypePostgresBackupFailed, nil, "RETRIES_EXHAUSTED"},
		{TypePostgresBackupFailed, nil, nil},
		{TypePostgresPITRCheckpointCompleted, float64(42), nil},
		{TypePostgresPITRCheckpointFailed, float64(42), nil},
	}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, w := range want {
		ev := listed[i]
		details := ev["details"].(map[string]any)
		if ev["type"] != w.typ || details["runtimeInSeconds"] != w.rt || details["backupFailureReason"] != w.reason || details["restartReason"] != "" {
			t.Errorf("databaseEvents[%d] = %v, want type=%q runtime=%v reason=%v", i, ev, w.typ, w.rt, w.reason)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			gotRT, hasRT := got.Details["runtimeInSeconds"]
			gotR, hasR := got.Details["backupFailureReason"]
			if got.Type != w.typ || hasRT != (w.rt != nil) || (hasRT && gotRT != w.rt) || hasR != (w.reason != nil) || (hasR && gotR != w.reason) {
				t.Errorf("%s[%d] = %+v, want type=%q runtime=%v reason=%v", name, i, got, w.typ, w.rt, w.reason)
			}
		}
	}
}

// TestDatabaseEventsRestoreSourceAndTargetTime is w37/m1114 t005:
// postgres_restore_succeeded exposes sourceDatabaseId and optional RFC3339
// targetTime across GraphQL databaseEvents, GraphQL serviceEvent(id), REST
// GET /v1/events/{eventId} and MCP get_service_event; restore to latest omits
// targetTime, and postgres_restore_failed / pre-migration restores omit both.
func TestDatabaseEventsRestoreSourceAndTargetTime(t *testing.T) {
	target := now.Add(-30 * time.Minute).UTC().Truncate(time.Second)
	surf := newDatabaseEventSurfaces(t, []store.ServiceEventLookup{
		{Event: store.ServiceEventRow{Key: "fact:res-pitr", At: now.Add(-time.Minute), Source: store.EventSourceFact, FactType: TypePostgresRestoreSucceeded, SourceDatabaseID: "dpg-src-pitr", RecoveryTargetTime: &target}},
		{Event: store.ServiceEventRow{Key: "fact:res-latest", At: now.Add(-2 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresRestoreSucceeded, SourceDatabaseID: "dpg-src-latest"}},
		{Event: store.ServiceEventRow{Key: "fact:res-legacy", At: now.Add(-3 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresRestoreSucceeded}},
		{Event: store.ServiceEventRow{Key: "fact:res-fail", At: now.Add(-4 * time.Minute), Source: store.EventSourceFact, FactType: TypePostgresRestoreFailed, SourceDatabaseID: "dpg-src-fail", RecoveryTargetTime: &target}},
	})
	const fields = `id type serviceId timestamp details { sourceDatabaseId targetTime }`
	listed := surf.listGQL(fields)
	want := []struct {
		typ    string
		source any
		target any
	}{
		{TypePostgresRestoreSucceeded, "dpg-src-pitr", target.Format(time.RFC3339)},
		{TypePostgresRestoreSucceeded, "dpg-src-latest", nil},
		{TypePostgresRestoreSucceeded, nil, nil},
		{TypePostgresRestoreFailed, nil, nil},
	}
	if len(listed) != len(want) {
		t.Fatalf("listed %d events, want %d", len(listed), len(want))
	}
	for i, w := range want {
		ev := listed[i]
		details := ev["details"].(map[string]any)
		if ev["type"] != w.typ || details["sourceDatabaseId"] != w.source || details["targetTime"] != w.target {
			t.Errorf("databaseEvents[%d] = %v, want type=%q source=%v target=%v", i, ev, w.typ, w.source, w.target)
		}
		rest, mcpEv := surf.checkSingleEvent(i, ev, fields)
		for name, got := range map[string]wireEvent{"REST": rest, "MCP": mcpEv} {
			gotSrc, hasSrc := got.Details["sourceDatabaseId"]
			gotTgt, hasTgt := got.Details["targetTime"]
			if got.Type != w.typ || hasSrc != (w.source != nil) || (hasSrc && gotSrc != w.source) || hasTgt != (w.target != nil) || (hasTgt && gotTgt != w.target) {
				t.Errorf("%s[%d] = %+v, want type=%q source=%v target=%v", name, i, got, w.typ, w.source, w.target)
			}
		}
	}
}
