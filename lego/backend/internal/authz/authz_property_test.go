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

package authz

// The model these tests pin, restated from authz.go:
//
//   - only positives are cached, and only for PositiveTTL;
//   - negatives and upstream errors are never cached, so a fresh grant or a
//     recovered upstream applies on the very next check;
//   - CheckFresh neither reads nor populates the cache;
//   - concurrent identical checks coalesce into one upstream call, distinct
//     checks do not;
//   - the store is resolved once;
//   - a revoke evicts exactly the revoked subject's cached decisions — and an
//     answer computed while the revoke was in flight must not be re-cached
//     afterwards (the round-6 #16 guarantee would otherwise expire one RTT
//     later than the eviction);
//   - a check that begins after any tuple write completed — grant included —
//     never joins a call issued before the write, so a grant's first check
//     cannot be handed the pre-grant call's stale negative; a grant evicts
//     nothing, because a cached positive stays valid under it.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// fgaStub is a scripted OpenFGA: the caller decides what /check answers, and
// the stub records every check and membership write.
type fgaStub struct {
	mu         sync.Mutex
	checks     []tupleKey
	writes     []writeRequest
	answer     func(tupleKey) bool
	failChecks bool
	failWrites bool
}

func (s *fgaStub) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fga-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/stores":
			_, _ = fmt.Fprint(w, `{"stores":[{"id":"store-1","name":"bex"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/stores/store-1/check":
			var in checkRequest
			_ = json.NewDecoder(r.Body).Decode(&in)
			s.mu.Lock()
			s.checks = append(s.checks, in.TupleKey)
			answer, fail := s.answer, s.failChecks
			s.mu.Unlock()
			if fail {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			allowed := answer != nil && answer(in.TupleKey)
			_, _ = fmt.Fprintf(w, `{"allowed":%v}`, allowed)
		case r.Method == http.MethodPost && r.URL.Path == "/stores/store-1/write":
			var in writeRequest
			_ = json.NewDecoder(r.Body).Decode(&in)
			s.mu.Lock()
			fail := s.failWrites
			s.writes = append(s.writes, in)
			s.mu.Unlock()
			if fail {
				http.Error(w, "boom", http.StatusInternalServerError)
				return
			}
			_, _ = fmt.Fprint(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (s *fgaStub) setAnswer(answer func(tupleKey) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.answer = answer
}

func (s *fgaStub) setFailChecks(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failChecks = fail
}

func (s *fgaStub) checkCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.checks)
}

func (s *fgaStub) writeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.writes)
}

func allowAll(tupleKey) bool { return true }
func denyAll(tupleKey) bool  { return false }

func newStubChecker(t *testing.T, stub *fgaStub) *openfgaChecker {
	t.Helper()
	return NewOpenFGAChecker(stub.server(t).URL, "fga-key").(*openfgaChecker)
}

func TestCheckDoesNotCacheUpstreamErrors(t *testing.T) {
	stub := &fgaStub{answer: allowAll, failChecks: true}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	if _, err := chk.Check(ctx, "user:a", core.RelCanView, core.WorkspaceObject("tea-a")); err == nil {
		t.Fatal("upstream error must surface, not be swallowed as a denial")
	}
	stub.setFailChecks(false)
	if ok, err := chk.Check(ctx, "user:a", core.RelCanView, core.WorkspaceObject("tea-a")); err != nil || !ok {
		t.Fatalf("check after recovery = %v/%v, want a fresh upstream answer", ok, err)
	}
	if got := stub.checkCount(); got != 2 {
		t.Fatalf("upstream checks = %d, want 2: an errored check must not be cached", got)
	}
}

func TestCheckFreshBypassesAndNeverPopulatesTheCache(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()
	key := core.WorkspaceObject("tea-a")

	if ok, err := chk.Check(ctx, "user:a", core.RelCanView, key); err != nil || !ok {
		t.Fatalf("warm check = %v/%v", ok, err)
	}
	// CheckFresh bypasses the cached positive and asks upstream again.
	if ok, err := chk.CheckFresh(ctx, "user:a", core.RelCanView, key); err != nil || !ok {
		t.Fatalf("fresh check = %v/%v", ok, err)
	}
	if got := stub.checkCount(); got != 2 {
		t.Fatalf("upstream checks = %d, want 2 (CheckFresh bypasses the cache)", got)
	}

	// A fresh check observes a just-revoked state the cache does not.
	stub.setAnswer(denyAll)
	if ok, err := chk.CheckFresh(ctx, "user:a", core.RelCanView, key); err != nil || ok {
		t.Fatalf("fresh check after revoke = %v/%v, want the upstream denial", ok, err)
	}
	// ...and CheckFresh did not overwrite or evict the cached positive, so the
	// cached Check path is unchanged (still one cached answer, still allowed).
	if ok, err := chk.Check(ctx, "user:a", core.RelCanView, key); err != nil || !ok {
		t.Fatalf("cached check = %v/%v, want the cached positive", ok, err)
	}
	if got := stub.checkCount(); got != 3 {
		t.Fatalf("upstream checks = %d, want 3 (Check is still cached)", got)
	}

	// CheckFresh must also not POPULATE: a fresh-only key checked twice costs
	// two upstream calls, and a following cached Check still goes upstream.
	other := core.WorkspaceObject("tea-b")
	for range 2 {
		if ok, err := chk.CheckFresh(ctx, "user:a", core.RelCanView, other); err != nil || ok {
			t.Fatalf("fresh check of uncached key = %v/%v", ok, err)
		}
	}
	if ok, err := chk.Check(ctx, "user:a", core.RelCanView, other); err != nil || ok {
		t.Fatalf("cached check of fresh-only key = %v/%v", ok, err)
	}
	if got := stub.checkCount(); got != 6 {
		t.Fatalf("upstream checks = %d, want 6: CheckFresh must never populate the cache", got)
	}
}

func TestConcurrentIdenticalChecksCoalesceIntoOneUpstreamCall(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	const n = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if ok, err := chk.Check(ctx, "user:a", core.RelCanView, core.WorkspaceObject("tea-a")); err != nil || !ok {
				errs <- fmt.Errorf("check = %v/%v", ok, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if got := stub.checkCount(); got != 1 {
		t.Fatalf("upstream checks = %d, want 1: identical in-flight checks must coalesce", got)
	}
}

// TestCheckPausedAfterItsMissUsesTheAnswerCachedMeanwhile forces the order the
// test above meets only now and then: a check misses the cache and is paused
// until an identical one has cached its answer and left the group. It must use
// that answer, unless a revoke has evicted it in between.
func TestCheckPausedAfterItsMissUsesTheAnswerCachedMeanwhile(t *testing.T) {
	const subject = "user:a"
	object := core.WorkspaceObject("tea-a")
	key := subject + "\x00" + core.RelCanView + "\x00" + object

	for _, tc := range []struct {
		name       string
		revoke     bool
		wantOK     bool
		wantChecks int
	}{
		{name: "answer still cached", wantOK: true, wantChecks: 1},
		{name: "answer revoked", revoke: true, wantOK: false, wantChecks: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &fgaStub{answer: allowAll}
			chk := newStubChecker(t, stub)
			ctx := context.Background()

			if ok, err := chk.Check(ctx, subject, core.RelCanView, object); err != nil || !ok {
				t.Fatalf("check during the pause = %v/%v", ok, err)
			}
			if _, ok := chk.cache.Get(key); !ok {
				t.Fatal("the check during the pause did not cache its positive under key")
			}
			if tc.revoke {
				if err := chk.RevokeWorkspaceMember(ctx, "tea-a", subject, "developer"); err != nil {
					t.Fatalf("revoke: %v", err)
				}
				stub.setAnswer(denyAll)
			}

			if ok, err := chk.checkMissed(ctx, key, subject, core.RelCanView, object); err != nil || ok != tc.wantOK {
				t.Fatalf("resumed check = %v/%v, want %v", ok, err, tc.wantOK)
			}
			if got := stub.checkCount(); got != tc.wantChecks {
				t.Fatalf("upstream checks = %d, want %d", got, tc.wantChecks)
			}
		})
	}
}

func TestConcurrentDistinctChecksDoNotCoalesce(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	const n = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			obj := core.WorkspaceObject(fmt.Sprintf("tea-%d", i))
			if ok, err := chk.Check(ctx, "user:a", core.RelCanView, obj); err != nil || !ok {
				t.Errorf("check %s = %v/%v", obj, ok, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if got := stub.checkCount(); got != n {
		t.Fatalf("upstream checks = %d, want %d: distinct keys must not coalesce", got, n)
	}
}

func TestRevokeEvictsExactlyTheSubjectPrefix(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	pairs := []struct{ subject, object string }{
		{"user:mal", core.WorkspaceObject("tea-a")},
		{"user:mal", "service:srv-1"},
		{"user:mallory", core.WorkspaceObject("tea-a")}, // shares "user:mal" as a prefix
	}
	for _, p := range pairs {
		if ok, err := chk.Check(ctx, p.subject, core.RelCanView, p.object); err != nil || !ok {
			t.Fatalf("warm %s/%s = %v/%v", p.subject, p.object, ok, err)
		}
	}
	if got := stub.checkCount(); got != len(pairs) {
		t.Fatalf("warm upstream checks = %d, want %d", got, len(pairs))
	}

	if err := chk.RevokeWorkspaceMember(ctx, "tea-a", "user:mal", "developer"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	for _, p := range pairs {
		if ok, err := chk.Check(ctx, p.subject, core.RelCanView, p.object); err != nil || !ok {
			t.Fatalf("post-revoke %s/%s = %v/%v", p.subject, p.object, ok, err)
		}
	}
	// Both user:mal decisions were evicted (2 upstream calls); user:mallory's
	// decision was not (0) — eviction is by the exact subject prefix, not by
	// string prefix.
	if got := stub.checkCount(); got != len(pairs)+2 {
		t.Fatalf("upstream checks = %d, want %d: revoke must evict exactly one subject", got, len(pairs)+2)
	}
}

func TestRevokeDeletesTheTupleGrantWrote(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	if err := chk.GrantWorkspaceRole(ctx, "tea-a", "user:b", "billing"); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := chk.RevokeWorkspaceMember(ctx, "tea-a", "user:b", "billing"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if got := stub.writeCount(); got != 2 {
		t.Fatalf("writes = %d, want 2", got)
	}
	grant, revoke := stub.writes[0], stub.writes[1]
	if grant.Writes == nil || grant.Deletes != nil || len(grant.Writes.TupleKeys) != 1 {
		t.Fatalf("grant body = %+v, want one writes tuple and no deletes", grant)
	}
	if revoke.Deletes == nil || revoke.Writes != nil || len(revoke.Deletes.TupleKeys) != 1 {
		t.Fatalf("revoke body = %+v, want one deletes tuple and no writes", revoke)
	}
	granted, revoked := grant.Writes.TupleKeys[0], revoke.Deletes.TupleKeys[0]
	if granted != revoked {
		t.Fatalf("revoke deletes %+v, want the tuple grant wrote %+v", revoked, granted)
	}
	if granted.Relation != "billing" || granted.Object != core.WorkspaceObject("tea-a") || granted.User != "user:b" {
		t.Fatalf("tuple = %+v, want user:b billing workspace:tea-a", granted)
	}
}

// The model these org-tuple tests pin, restated from authz.go's
// WriteOrganizationTuples (w7/m464, ADR115 D5): a delete evicts every cached
// positive it could have fed — the deleted tuple's subject (exact,
// "\x00"-separated, so user:owen never evicts user:owen2) OR any decision on
// the deleted tuple's object (exact, so workspace:tea-org never evicts
// workspace:tea-org2: an org-link delete feeds every member's derivation
// through that workspace, and a role-tuple delete feeds its subject's
// decisions everywhere). A writes-only call evicts nothing, and an answer
// computed while a delete was in flight is never cached after it (the same
// revocation epoch the revoke path bumps).

// TestOrganizationDeletesEvictEveryDecisionTheyCouldHaveFed warms positives
// across the subject and object axes of three org-tuple shapes (a role tuple,
// a workspace-org link, a public link), deletes them together, and requires
// exactly the fed decisions to go upstream again.
func TestOrganizationDeletesEvictEveryDecisionTheyCouldHaveFed(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	org := core.OrganizationObject("org-acme")
	ws := core.WorkspaceObject("tea-org")

	evicted := [][2]string{
		{"user:owen", org}, // revoked subject, on the role tuple's object
		{"user:owen", ws},  // revoked subject, on the links' object
		{"user:owen", core.WorkspaceObject("tea-other")}, // revoked subject elsewhere
		{"user:owen2", org}, // prefix-sharing subject: evicted by the OBJECT half, not the subject half
		{"user:mia", org},   // another subject on a deleted object
		{"user:mia", ws},    // another subject on a deleted link object
	}
	kept := [][2]string{
		{"user:mia", core.WorkspaceObject("tea-other")},    // unrelated on both axes
		{"user:owen2", core.WorkspaceObject("tea-other")},  // unrelated on both axes
		{"user:mia", core.WorkspaceObject("tea-org2")},     // object only shares a string prefix
		{"user:mia", core.OrganizationObject("org-acme2")}, // object only shares a string prefix
	}
	for _, p := range append(append([][2]string{}, evicted...), kept...) {
		if ok, err := chk.Check(ctx, p[0], core.RelCanView, p[1]); err != nil || !ok {
			t.Fatalf("warm %s/%s = %v/%v", p[0], p[1], ok, err)
		}
	}
	if got := stub.checkCount(); got != len(evicted)+len(kept) {
		t.Fatalf("warm upstream checks = %d, want %d", got, len(evicted)+len(kept))
	}

	deletes := []core.Tuple{
		{User: "user:owen", Relation: "owner", Object: org},
		{User: org, Relation: "org", Object: ws},
		{User: org, Relation: "public_org", Object: ws},
	}
	if err := chk.WriteOrganizationTuples(ctx, nil, deletes); err != nil {
		t.Fatalf("deletes: %v", err)
	}
	for _, p := range append(append([][2]string{}, evicted...), kept...) {
		if ok, err := chk.Check(ctx, p[0], core.RelCanView, p[1]); err != nil || !ok {
			t.Fatalf("post-delete %s/%s = %v/%v", p[0], p[1], ok, err)
		}
	}
	// Every fed decision went upstream again; every kept one stayed cached.
	if got := stub.checkCount(); got != len(evicted)+len(kept)+len(evicted) {
		t.Fatalf("upstream checks = %d, want %d: deletes must evict exactly the fed decisions",
			got, len(evicted)+len(kept)+len(evicted))
	}
}

// TestOrganizationWritesEvictNothing pins that grants never invalidate a
// cached positive: only positives are cached, and a grant cannot turn one
// stale.
func TestOrganizationWritesEvictNothing(t *testing.T) {
	stub := &fgaStub{answer: allowAll}
	chk := newStubChecker(t, stub)
	ctx := context.Background()

	org := core.OrganizationObject("org-acme")
	subject, object := "user:mia", core.WorkspaceObject("tea-org")
	if ok, err := chk.Check(ctx, subject, core.RelCanView, object); err != nil || !ok {
		t.Fatalf("warm check = %v/%v", ok, err)
	}
	writes := []core.Tuple{
		{User: subject, Relation: "member", Object: org},
		{User: org, Relation: "org", Object: object},
	}
	if err := chk.WriteOrganizationTuples(ctx, writes, nil); err != nil {
		t.Fatalf("writes: %v", err)
	}
	if ok, err := chk.Check(ctx, subject, core.RelCanView, object); err != nil || !ok {
		t.Fatalf("post-write check = %v/%v", ok, err)
	}
	if got := stub.checkCount(); got != 1 {
		t.Fatalf("upstream checks = %d, want 1: a writes-only call must not evict", got)
	}
}

func TestRevokeWriteFailureDoesNotEvict(t *testing.T) {
	// Eviction is only correct once the tuple is actually gone: if OpenFGA
	// rejects the delete, the warm positive must keep serving (fail back to the
	// known state, not to a fresh check that still sees the grant).
	stub := &fgaStub{answer: allowAll, failWrites: true}
	chk := newStubChecker(t, stub)
	ctx := context.Background()
	subject, object := "user:mal", core.WorkspaceObject("tea-a")
	if ok, err := chk.Check(ctx, subject, core.RelCanView, object); err != nil || !ok {
		t.Fatalf("warm check = %v/%v", ok, err)
	}
	if err := chk.RevokeWorkspaceMember(ctx, "tea-a", subject, "developer"); err == nil {
		t.Fatal("a failed delete must surface")
	}
	if ok, err := chk.Check(ctx, subject, core.RelCanView, object); err != nil || !ok {
		t.Fatalf("post-failed-revoke check = %v/%v", ok, err)
	}
	if got := stub.checkCount(); got != 1 {
		t.Fatalf("upstream checks = %d, want 1: a failed revoke must not evict", got)
	}
}
