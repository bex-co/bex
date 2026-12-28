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

package apps

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Open an actual dashboard stream. Each event means "read again" and must
// carry neither the plan nor any resource identifier.
func openBlueprintWatch(t *testing.T, url string) <-chan string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("watch response %s, %s", res.Status, res.Header.Get("Content-Type"))
	}
	events := make(chan string, 8)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			if line := scanner.Text(); line != "" && !strings.HasPrefix(line, ":") {
				select {
				case events <- line:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	expectBlueprintRefresh(t, events)
	return events
}

func expectBlueprintRefresh(t *testing.T, events <-chan string) {
	t.Helper()
	select {
	case line := <-events:
		if line != "data: {}" {
			t.Fatalf("expected a refresh, got %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no refresh")
	}
}

func TestBlueprintSyncWatchPG(t *testing.T) {
	writer, st, pool, ctx, owner := newRecreatePGService(t)
	// The second API has a different pool and no in-memory link to the writer.
	cfg := pool.Config()
	connections := make(listenerConnections, 2)
	cfg.ConnConfig.Tracer = connections
	other, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(other.Close)
	var access watchAccess
	routed := make(chan store.BlueprintSyncChange, 64)
	reader := &Service{Base: &core.Base{Workspace: writer.Workspace, Authz: &access}, Blueprints: routedSyncStore{store.NewPGStore(other), routed}}
	mux := http.NewServeMux()
	reader.RegisterREST(mux)
	who, _ := core.IdentityFrom(ctx)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), who)))
	}))
	t.Cleanup(server.Close)
	created, err := writer.CreatePlannedBlueprint(ctx, RenderCreateBlueprintRequest{Name: "live", OwnerID: owner, Source: RenderBlueprintSource{Repo: "https://github.com/acme/sync-watch-" + owner}})
	if err != nil || created.Sync == nil {
		t.Fatalf("create: %v", err)
	}
	bp, first := created.Blueprint.ID, created.Sync.ID
	url := server.URL + "/v1/blueprints/" + bp + "/syncs/subscribe?ownerId=" + owner
	refuse := func(endpoint string) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusForbidden && res.StatusCode != http.StatusNotFound {
			t.Fatalf("expected refusal, got %s", res.Status)
		}
	}
	refuse(url + "-other")
	refuse(url + "&syncId=missing")
	history := openBlueprintWatch(t, url)
	detail := openBlueprintWatch(t, url+"&syncId="+first)
	// Drop only this test's dedicated connection. Both streams get a
	// catch-up hint after the shared listener re-establishes LISTEN.
	if len(connections) != 1 {
		t.Fatalf("want one listener, got %d", len(connections))
	}
	if err := (<-connections).Close(); err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, history)
	expectBlueprintRefresh(t, detail)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "UPDATE blueprint_syncs SET note='uncommitted' WHERE id=$1", ids.BlueprintSyncStorageID(first)); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-history:
		t.Fatal("rolled back history change")
	case <-detail:
		t.Fatal("rolled back detail change")
	case <-time.After(120 * time.Millisecond):
	}
	plan, err := writer.PlanBlueprint(ctx, bp, owner)
	if err != nil || plan.Sync == nil {
		t.Fatalf("plan: %v", err)
	}
	expectBlueprintRefresh(t, history)
	expectBlueprintRefresh(t, detail)
	if _, err := reader.GetBlueprintSync(ctx, bp, owner, first); err == nil {
		t.Fatal("replaced plan still visible")
	}
	refuse(url + "&syncId=" + first)
	id := plan.Sync.ID
	review := openBlueprintWatch(t, url+"&syncId="+id)
	if _, err := writer.ApproveBlueprint(ctx, bp, owner, id, nil); err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, history)
	expectBlueprintRefresh(t, review)
	settled, err := reader.GetBlueprintSync(ctx, bp, owner, id)
	if err != nil || settled.ID != id || settled.State != store.BlueprintSyncStateSuccess {
		t.Fatalf("settled state: %s, %v", settled.State, err)
	}
	// Step through a separate run one committed write at a time.
	bpID := ids.BlueprintStorageID(bp)
	_, run, err := st.AdmitBlueprintSyncRun(ctx, bpID, owner, store.BlueprintSync{State: store.BlueprintSyncStateRunning, StartedAt: time.Now().UTC(), CommitID: "new"})
	if err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, history)
	// Approval writes several rows, so that refresh can be a leftover of its
	// own. Open the run's stream only once the run's admission has been routed:
	// a later hint would leave the stream one refresh behind to the end, and
	// the leftover would read as an update sent after access was lost.
	awaitRouted(t, routed, run.ID)
	progress := openBlueprintWatch(t, url+"&syncId="+ids.BlueprintSyncPublicID(run.ID))
	if err := st.RecordBlueprintSyncPlan(ctx, run.ID, []byte(`[{"operation":"create","kind":"service","name":"first"},{"operation":"create","kind":"service","name":"second"}]`)); err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, progress)
	if err := st.RecordBlueprintSyncActionStates(ctx, run.ID, []byte(`[{"state":"success"},{"state":"running"}]`)); err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, progress)
	current, err := reader.GetBlueprintSync(ctx, bp, owner, run.ID)
	if err != nil || len(current.ActionStates) != 2 || current.ActionStates[0].State != "success" || current.ActionStates[1].State != "running" {
		t.Fatalf("progress: %v, %v", current.ActionStates, err)
	}
	if err := st.RecordBlueprintSyncActionStates(ctx, run.ID, []byte(`[{"state":"success"},{"state":"error","message":"quota"}]`)); err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, progress)
	msg := "quota"
	if _, err := st.CompleteBlueprintSync(ctx, bpID, owner, run.ID, run.ExecutionGeneration, store.BlueprintSyncStateError, time.Now().UTC(), &msg); err != nil {
		t.Fatal(err)
	}
	expectBlueprintRefresh(t, history)
	expectBlueprintRefresh(t, progress)
	current, err = reader.GetBlueprintSync(ctx, bp, owner, run.ID)
	if err != nil || current.State != "error" || len(current.ActionStates) != 2 || current.ActionStates[0].State != "success" || current.ActionStates[1].Message != msg {
		t.Fatalf("failure: %v, %v", current.ActionStates, err)
	}
	access.revoked.Store(true)
	refuse(url)
	if err := st.SetBlueprintSyncNote(ctx, run.ID, "changed"); err != nil {
		t.Fatal(err)
	}
	select {
	case _, ok := <-progress:
		if ok {
			t.Fatal("received an update after losing access")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watch didn't close on revocation")
	}
}

// routedSyncStore reports each change once the reader's streams have it.
type routedSyncStore struct {
	*store.PGStore
	routed chan<- store.BlueprintSyncChange
}

func (s routedSyncStore) ListenBlueprintSyncs(ctx context.Context, notify func(store.BlueprintSyncChange)) {
	s.PGStore.ListenBlueprintSyncs(ctx, func(c store.BlueprintSyncChange) {
		notify(c)
		select {
		case s.routed <- c:
		case <-ctx.Done():
		}
	})
}

func awaitRouted(t *testing.T, routed <-chan store.BlueprintSyncChange, syncID string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case c := <-routed:
			if c.SyncID == syncID {
				return
			}
		case <-timeout:
			t.Fatalf("no change routed for %s", syncID)
		}
	}
}

type watchAccess struct{ revoked atomic.Bool }

func (a *watchAccess) Check(context.Context, string, string, string) (bool, error) {
	return !a.revoked.Load(), nil
}

type listenerConnections chan net.Conn

func (c listenerConnections) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if data.SQL == "LISTEN blueprint_sync" {
		select {
		case c <- conn.PgConn().Conn():
		default:
		}
	}
	return ctx
}
func (listenerConnections) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type watchCalls chan context.Context

func (l watchCalls) ListenBlueprintSyncs(ctx context.Context, notify func(store.BlueprintSyncChange)) {
	l <- ctx
	<-ctx.Done()
}

func TestBlueprintSyncWatchRouting(t *testing.T) {
	var bus blueprintSyncBus
	calls := make(watchCalls, 1)
	history, stopHistory := bus.watch(calls, "one", "", false)
	ctx := <-calls
	other, stopOther := bus.watch(calls, "two", "", false)
	review, stopReview := bus.watch(calls, "one", "waiting", true)
	running, stopRunning := bus.watch(calls, "one", "active", false)
	if len(history)+len(review)+len(other)+len(running) != 0 {
		t.Fatal("sent the initial hint before LISTEN")
	}
	bus.notify(ctx, store.BlueprintSyncChange{})
	for _, ch := range []<-chan struct{}{history, review, other, running} {
		if len(ch) != 1 {
			t.Fatal("missing catch-up signal")
		}
		<-ch
	}
	for range 1000 {
		bus.notify(ctx, store.BlueprintSyncChange{BlueprintID: "one", SyncID: "active", DetailOnly: true})
	}
	if len(running) != 1 || len(history)+len(review)+len(other) != 0 {
		t.Fatal("progress must wake only its review, once")
	}
	<-running
	bus.notify(ctx, store.BlueprintSyncChange{BlueprintID: "one", SyncID: "replacement", NewPlan: true})
	if len(history) != 1 || len(review) != 1 || len(other)+len(running) != 0 {
		t.Fatal("only waiting plans can be superseded")
	}
	stopHistory()
	stopOther()
	stopReview()
	if ctx.Err() != nil {
		t.Fatal("stopped with a subscriber remaining")
	}
	stopRunning()
	if ctx.Err() == nil || len(bus.subs) > 0 {
		t.Fatal("listener leaked")
	}
}

// quietBlueprints is the fake Blueprint store with a LISTEN that reports
// nothing, so a stream holds open with no hint to send.
type quietBlueprints struct{ *fakeBlueprintStore }

func (quietBlueprints) ListenBlueprintSyncs(ctx context.Context, _ func(store.BlueprintSyncChange)) {
	<-ctx.Done()
}

// One person holds at most 20 Blueprint update streams, a workspace 100 and
// the replicas 1,000. The stream past a cap is refused 429 with Retry-After,
// and a closed stream's lease goes to the next one.
func TestBlueprintSyncWatchCaps(t *testing.T) {
	workspaces, people := coretest.StreamCapsShape(DefaultBlueprintStreamCaps)
	blueprints := make([]store.Blueprint, workspaces)
	members := coretest.Members{}
	for w := range blueprints {
		blueprints[w] = store.Blueprint{ID: fmt.Sprintf("blp-caps%02d", w), TenantID: fmt.Sprintf("tea-caps%02d", w), Name: "caps"}
		for p := range people {
			members[capsPerson(w, p)] = []string{blueprints[w].TenantID}
		}
	}
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default", Workspace: members, Authz: &watchAccess{}},
		Blueprints: quietBlueprints{newFakeBlueprintStore(blueprints...)},
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	coretest.CheckStreamCaps(t, DefaultBlueprintStreamCaps, func(w, p int) (int, http.Header, func()) {
		r := httptest.NewRequest(http.MethodGet, "/v1/blueprints/"+blueprints[w].ID+"/syncs/subscribe", nil)
		r = r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: capsPerson(w, p), Method: core.MethodSession, Human: true}))
		return coretest.OpenStream(t, mux, r)
	})
}

// releasedLeases grants every lease and reports each one released.
type releasedLeases struct {
	core.StreamLeaseStore
	granted, released chan string
}

func (l releasedLeases) AcquireStreamLease(_ context.Context, lease core.StreamLease, _ time.Time, _ time.Duration, _ core.StreamCaps) error {
	l.granted <- lease.ID
	return nil
}

func (l releasedLeases) ReleaseStreamLease(_ context.Context, id string) error {
	l.released <- id
	return nil
}

// A terminating bex-api ends its Blueprint update streams cleanly, so each page
// opens its stream again on another replica, and releases their leases.
func TestABlueprintUpdateStreamEndsWhenBexAPIGoesAway(t *testing.T) {
	goingAway := make(chan struct{})
	leases := releasedLeases{granted: make(chan string, 1), released: make(chan string, 1)}
	svc := &Service{
		Base:             &core.Base{Client: fakeClient(), Namespace: "default", Workspace: coretest.Members{"ana": {"tea-away"}}, Authz: &watchAccess{}},
		Blueprints:       quietBlueprints{newFakeBlueprintStore(store.Blueprint{ID: "blp-away", TenantID: "tea-away", Name: "away"})},
		StreamLeaseStore: leases,
		GoingAway:        goingAway,
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: "ana", Method: core.MethodSession, Human: true})))
	}))
	t.Cleanup(ts.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/v1/blueprints/blp-away/syncs/subscribe", nil)
	resp, err := ts.Client().Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream = %d, want 200", resp.StatusCode)
	}
	close(goingAway)
	if body, err := io.ReadAll(resp.Body); err != nil || string(body) != ": connected\n\n" {
		t.Fatalf("stream read %q, %v; want its first comment and a clean end", body, err)
	}
	if granted, released := <-leases.granted, <-leases.released; released != granted {
		t.Fatalf("released lease %s, want %s", released, granted)
	}
}

func capsPerson(workspace, n int) string { return fmt.Sprintf("caps-%02d-%d", workspace, n) }
