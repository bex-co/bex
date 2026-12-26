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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w37/m1141: GitHub does not redeliver a delivery bex failed, so the pass
// asks it to. fakeHookGitHub is the App's delivery list: it records every
// attempt GitHub made, and a redelivery it is asked for is a new attempt that
// really reaches the webhook handler, so these tests run GitHub's side and
// bex's together.
type fakeHookGitHub struct {
	mu          sync.Mutex
	t           *testing.T
	hook        *GitWebhook
	secret      string
	clock       time.Time
	nextID      int64
	attempts    []github.HookDelivery
	bodies      map[string]fakeHookBody
	heads       map[string]string // "owner/repo@branch" => commit
	redelivered []string          // guids, in request order
	listErr     error
	payloadErr  error
	// payloadUnreadable, when set, is the error every payload read meets,
	// counted in payloadReads.
	payloadUnreadable error
	payloadReads      int
	redeliverFn       func(id int64) error
	// deferred holds the redeliveries GitHub accepted and has not made yet,
	// when deferAttempts is set; flush makes them.
	deferAttempts bool
	deferred      []string
	// listing, when set, is told of the first listing, which then waits for
	// release.
	listing chan struct{}
	release chan struct{}
	sinces  []time.Time // each listing's since
}

type fakeHookBody struct {
	event string
	body  []byte
}

func newFakeHookGitHub(t *testing.T, hook *GitWebhook) *fakeHookGitHub {
	return &fakeHookGitHub{t: t, hook: hook, secret: hook.GitHubSecret, clock: time.Now().Add(-time.Hour).Truncate(time.Second),
		bodies: map[string]fakeHookBody{}, heads: map[string]string{}}
}

// now is GitHub's clock, a second on per attempt.
func (f *fakeHookGitHub) now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clock
}

func (f *fakeHookGitHub) record(guid string, code int, redelivery bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clock = f.clock.Add(time.Second)
	f.nextID++
	f.attempts = append(f.attempts, github.HookDelivery{ID: f.nextID, GUID: guid, DeliveredAt: f.clock,
		Redelivery: redelivery, StatusCode: code, Event: f.bodies[guid].event})
}

// post sends the delivery to bex and returns bex's answer.
func (f *fakeHookGitHub) post(guid string) int {
	f.mu.Lock()
	b := f.bodies[guid]
	f.mu.Unlock()
	return postPushDelivery(f.t, f.hook, f.secret, b.event, guid, b.body).Code
}

func (f *fakeHookGitHub) setBody(guid, event string, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bodies[guid] = fakeHookBody{event: event, body: body}
}

// deliver is GitHub's first attempt, which reaches bex.
func (f *fakeHookGitHub) deliver(guid, event string, body []byte) int {
	f.setBody(guid, event, body)
	code := f.post(guid)
	f.record(guid, code, false)
	return code
}

// fail is a first attempt that never reached bex: code 503 is an ingress
// answering for a bex-api that is down, 0 a timeout.
func (f *fakeHookGitHub) fail(guid, event string, body []byte, code int) {
	f.setBody(guid, event, body)
	f.record(guid, code, false)
}

// timeOut is a first attempt bex stored but answered after GitHub's 10 s:
// GitHub records no answer.
func (f *fakeHookGitHub) timeOut(guid, event string, body []byte) int {
	f.setBody(guid, event, body)
	code := f.post(guid)
	f.record(guid, 0, false)
	return code
}

// ListHookDeliveries answers the list as it stands when asked; a gated
// listing answers it after the release.
func (f *fakeHookGitHub) ListHookDeliveries(_ context.Context, since time.Time) ([]github.HookDelivery, error) {
	f.mu.Lock()
	f.sinces = append(f.sinces, since)
	err := f.listErr
	var out []github.HookDelivery
	for i := len(f.attempts) - 1; i >= 0; i-- {
		if !f.attempts[i].DeliveredAt.Before(since) {
			out = append(out, f.attempts[i])
		}
	}
	listing := f.listing
	f.listing = nil
	f.mu.Unlock()
	if listing != nil {
		listing <- struct{}{}
		<-f.release
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (f *fakeHookGitHub) guidOf(id int64) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.attempts {
		if a.ID == id {
			return a.GUID, true
		}
	}
	return "", false
}

func (f *fakeHookGitHub) HookDeliveryPush(_ context.Context, id int64) (github.HookPush, error) {
	guid, ok := f.guidOf(id)
	if !ok || f.payloadErr != nil {
		return github.HookPush{}, errors.Join(github.ErrHookDeliveryGone, f.payloadErr)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.payloadUnreadable != nil {
		f.payloadReads++
		return github.HookPush{}, f.payloadUnreadable
	}
	var ev struct {
		Ref          string `json:"ref"`
		After        string `json:"after"`
		Installation struct {
			ID int64 `json:"id"`
		} `json:"installation"`
		Repository struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"repository"`
	}
	if json.Unmarshal(f.bodies[guid].body, &ev) != nil {
		return github.HookPush{}, nil
	}
	return github.HookPush{Ref: ev.Ref, After: ev.After, InstallationID: ev.Installation.ID,
		Owner: ev.Repository.Owner.Login, Repo: ev.Repository.Name}, nil
}

// RedeliverHookDelivery makes the attempt at once; GitHub makes it within
// seconds of its 202.
func (f *fakeHookGitHub) RedeliverHookDelivery(_ context.Context, id int64) error {
	if f.redeliverFn != nil {
		if err := f.redeliverFn(id); err != nil {
			return err
		}
	}
	guid, ok := f.guidOf(id)
	if !ok {
		return github.ErrHookDeliveryGone
	}
	f.mu.Lock()
	f.redelivered = append(f.redelivered, guid)
	if f.deferAttempts {
		f.deferred = append(f.deferred, guid)
		f.mu.Unlock()
		return nil
	}
	f.mu.Unlock()
	f.record(guid, f.post(guid), true)
	return nil
}

// flush makes the redeliveries GitHub accepted.
func (f *fakeHookGitHub) flush() {
	f.mu.Lock()
	pending := f.deferred
	f.deferred = nil
	f.mu.Unlock()
	for _, guid := range pending {
		f.record(guid, f.post(guid), true)
	}
}

func (f *fakeHookGitHub) MintInstallationToken(context.Context, int64) (github.InstallationToken, error) {
	return github.InstallationToken{Token: "ghs_test"}, nil
}

func (f *fakeHookGitHub) GetRepoCommitSHA(_ context.Context, token, owner, repo, branch string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if token != "ghs_test" {
		return "", errors.New("branch read without the installation token")
	}
	sha, ok := f.heads[owner+"/"+repo+"@"+branch]
	if !ok {
		return "", &github.APIError{Status: http.StatusNotFound}
	}
	return sha, nil
}

func (f *fakeHookGitHub) redeliveries() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.redelivered...)
}

// memRedeliveryStore is the in-memory RedeliveryStore; RunExclusive is a
// try-lock, as the advisory lock is.
type memRedeliveryStore struct {
	lock     sync.Mutex
	mu       sync.Mutex
	listedTo time.Time
	rows     map[string]store.GitWebhookRedelivery
}

func (m *memRedeliveryStore) RunExclusive(ctx context.Context, _ string, fn func(context.Context) error) (bool, error) {
	if !m.lock.TryLock() {
		return false, nil
	}
	defer m.lock.Unlock()
	return true, fn(ctx)
}

func (m *memRedeliveryStore) LoadGitWebhookRedeliveries(context.Context) (time.Time, []store.GitWebhookRedelivery, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []store.GitWebhookRedelivery
	for _, r := range m.rows {
		out = append(out, r)
	}
	return m.listedTo, out, nil
}

func (m *memRedeliveryStore) SaveGitWebhookRedeliveries(_ context.Context, rows []store.GitWebhookRedelivery, listedTo time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.rows == nil {
		m.rows = map[string]store.GitWebhookRedelivery{}
	}
	for _, r := range rows {
		m.rows[r.GUID] = r
	}
	if !listedTo.IsZero() {
		m.listedTo = listedTo
	}
	return nil
}

func (m *memRedeliveryStore) PruneGitWebhookRedeliveries(_ context.Context, before time.Time) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var n int64
	for guid, r := range m.rows {
		if r.FailedAt.Before(before) {
			delete(m.rows, guid)
			n++
		}
	}
	return n, nil
}

func (m *memRedeliveryStore) row(guid string) store.GitWebhookRedelivery {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rows[guid]
}

const redeliveryRepo = "https://github.com/acme/app"

// appPushBody is a GitHub App push of after to main of acme/app.
func appPushBody(t *testing.T, after string) []byte {
	return appPushBodyFor(t, "app", after)
}

func appPushBodyFor(t *testing.T, repo, after string) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"ref": "refs/heads/main", "after": after,
		"installation": map[string]int64{"id": 77},
		"repository":   map[string]any{"clone_url": "https://github.com/acme/" + repo + ".git", "name": repo, "owner": map[string]string{"login": "acme"}},
		"head_commit":  map[string]string{"id": after, "message": "ship", "timestamp": "2026-12-23T10:00:00Z"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func sha(c byte) string { return strings.Repeat(string(c), 40) }

// noWait drops the second between two redelivery requests.
func noWait(context.Context, time.Duration) error { return nil }

// redeliveryFixture is an auto-deploy service on acme/app behind the inbox,
// the App's delivery list in front of it and the pass between them.
type redeliveryFixture struct {
	t       *testing.T
	h       *GitWebhook
	inbox   *fakeInbox
	replays *fakeReplayGuard
	gh      *fakeHookGitHub
	st      *memRedeliveryStore
	pass    *Redeliverer
	reg     *prometheus.Registry
}

// newRedeliveryFixture has the service "api", and one for each of extra.
func newRedeliveryFixture(t *testing.T, extra ...string) *redeliveryFixture {
	t.Helper()
	h, _, inbox, replays := inboxHook(t, redeliveryRepo)
	for _, name := range extra {
		if err := h.Svc.Client.Create(context.Background(), autoDeployApp(name, redeliveryRepo)); err != nil {
			t.Fatal(err)
		}
	}
	gh := newFakeHookGitHub(t, h)
	st := &memRedeliveryStore{}
	reg := prometheus.NewRegistry()
	return &redeliveryFixture{t: t, h: h, inbox: inbox, replays: replays, gh: gh, st: st, reg: reg,
		pass: &Redeliverer{GitHub: gh, Store: st, Metrics: NewRedeliveryMetrics(reg), Now: gh.now, wait: noWait}}
}

// run is one pass on the lock, as Run makes it.
func (x *redeliveryFixture) run() {
	x.t.Helper()
	if err := x.pass.exclusivePass(context.Background()); err != nil {
		x.t.Fatalf("pass: %v", err)
	}
}

// later moves the clock on by d.
func (x *redeliveryFixture) later(d time.Duration) {
	x.gh.mu.Lock()
	defer x.gh.mu.Unlock()
	x.gh.clock = x.gh.clock.Add(d)
}

// runNext is the same replica's next pass, an interval on.
func (x *redeliveryFixture) runNext() {
	x.t.Helper()
	x.later(redeliveryInterval)
	x.run()
}

func (x *redeliveryFixture) drain() {
	x.t.Helper()
	if err := x.h.drainInbox(context.Background()); err != nil {
		x.t.Fatal(err)
	}
}

func (x *redeliveryFixture) count(outcome string) float64 {
	return testutil.ToFloat64(x.pass.Metrics.redeliveries.WithLabelValues(outcome))
}

func (x *redeliveryFixture) failed(state string) float64 {
	return testutil.ToFloat64(x.pass.Metrics.failed.WithLabelValues(state))
}

// pingBody is a delivery bex answers in the request, 200.
var pingBody = []byte(`{"zen":"x"}`)

// On the inbox: a push bex refused 503 before storing it is listed as failed, redelivered, stored once and deployed
// once, and the next pass redelivers nothing.
func TestRedeliveryDeploysAPushRefusedBeforeItWasStored(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.inbox.enqueueErr = errors.New("connection refused")
	x.gh.heads["acme/app@main"] = sha('b')
	if code := x.gh.deliver("g-1", "push", appPushBody(t, sha('b'))); code != http.StatusServiceUnavailable {
		t.Fatalf("first attempt => %d, want 503 from a failed store", code)
	}
	x.inbox.enqueueErr = nil

	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 || got[0] != "g-1" {
		t.Fatalf("redelivered %v, want [g-1]", got)
	}
	if n := len(x.inbox.pending()); n != 1 {
		t.Fatalf("stored deliveries = %d, want the redelivery stored once", n)
	}
	x.drain()
	app := getApp(t, x.h.Svc.Client, "api")
	if app.Spec.RestartedAt == "" || app.Spec.BuildCommit != sha('b') {
		t.Fatalf("the redelivered push did not deploy %s: %+v", sha('b'), app.Spec)
	}

	x.run()
	x.drain()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v after the second pass, want g-1 once", got)
	}
	// The first pass read GitHub's three days; the second reads back only to
	// the newest attempt the first listed (the refused one), less the overlap.
	cursor := x.gh.attempts[0].DeliveredAt.Add(-redeliveryOverlap)
	if s := x.gh.sinces; len(s) != 2 || s[1].Sub(s[0]) < github.HookRedeliveryWindow-time.Hour || !s[1].Equal(cursor) {
		t.Fatalf("listed since %v, want three days back and then %s", s, cursor)
	}
	if got := getApp(t, x.h.Svc.Client, "api"); got.ResourceVersion != app.ResourceVersion {
		t.Fatal("the second pass deployed again")
	}
	if row := x.st.row("g-1"); row.State != store.GitWebhookRedeliveryAnswered || row.Requests != 1 {
		t.Fatalf("row = %+v, want answered after one request", row)
	}
	if x.count("requested") != 1 {
		t.Fatalf("requested = %v, want 1", x.count("requested"))
	}
}

// A delivery bex refused with a 4xx is bex's own answer: never redelivered,
// kept as rejected. A bex-api that was down (503 from the ingress) or did not
// answer (0) is.
func TestRedeliveryLeavesA4xxAndRedeliversServerFailures(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.heads["acme/app@main"] = sha('c')
	x.gh.fail("g-401", "push", appPushBody(t, sha('a')), http.StatusUnauthorized)
	x.gh.fail("g-down", "ping", pingBody, http.StatusServiceUnavailable)
	x.gh.fail("g-timeout", "push", appPushBody(t, sha('c')), 0)

	x.run()
	got := x.gh.redeliveries()
	if len(got) != 2 || got[0] != "g-timeout" || got[1] != "g-down" {
		t.Fatalf("redelivered %v, want [g-timeout g-down], newest first", got)
	}
	if row := x.st.row("g-401"); row.State != store.GitWebhookRedeliveryRejected || row.StatusCode != http.StatusUnauthorized || row.Requests != 0 {
		t.Fatalf("the 401 = %+v, want rejected with its status and no request", row)
	}
}

// A delivery whose redeliveries keep failing is asked for three times, then
// left and counted exhausted once.
func TestRedeliveryGivesUpAfterThreeRedeliveries(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.inbox.enqueueErr = errors.New("connection refused") // the inbox stays down
	x.gh.heads["acme/app@main"] = sha('b')
	x.gh.deliver("g-1", "push", appPushBody(t, sha('b')))

	for range 5 {
		x.runNext()
	}
	if got := x.gh.redeliveries(); len(got) != maxRedeliveryRequests {
		t.Fatalf("redelivered %d times, want %d", len(got), maxRedeliveryRequests)
	}
	row := x.st.row("g-1")
	if row.State != store.GitWebhookRedeliveryExhausted || row.Requests != maxRedeliveryRequests {
		t.Fatalf("row = %+v, want exhausted after three requests", row)
	}
	if x.count("exhausted") != 1 || x.count("requested") != 3 {
		t.Fatalf("exhausted = %v, requested = %v; want 1 and 3", x.count("exhausted"), x.count("requested"))
	}
	if got := x.failed("exhausted"); got != 1 {
		t.Fatalf("exhausted gauge = %v, want 1", got)
	}
	if got := x.failed("retrying"); got != 0 {
		t.Fatalf("retrying gauge = %v, want 0", got)
	}

	// Someone redelivers it from GitHub once bex can take it: it is answered,
	// and no longer counts as given up.
	x.inbox.enqueueErr = nil
	x.gh.record("g-1", x.gh.post("g-1"), true)
	x.run()
	if row := x.st.row("g-1"); row.State != store.GitWebhookRedeliveryAnswered {
		t.Fatalf("row = %+v, want answered", row)
	}
	if got := x.failed("exhausted"); got != 0 {
		t.Fatalf("exhausted gauge = %v after the answer, want 0", got)
	}
}

// GitHub makes a redelivery on its own time after its 202. Until it lists the
// attempt the request's outcome is unknown, so a pass asks for nothing more;
// once the attempt is listed failed, the next request goes.
func TestRedeliveryWaitsForTheLastRequestsOutcome(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.deferAttempts = true
	x.inbox.enqueueErr = errors.New("connection refused")
	x.gh.heads["acme/app@main"] = sha('b')
	x.gh.deliver("g-1", "push", appPushBody(t, sha('b')))
	x.run()
	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v before the first redelivery was made, want g-1 once", got)
	}
	x.gh.flush() // GitHub makes it, and bex still refuses it
	x.runNext()
	if got := x.gh.redeliveries(); len(got) != 2 {
		t.Fatalf("redelivered %v once the first failed, want g-1 twice", got)
	}
	if row := x.st.row("g-1"); row.Requests != 2 || row.State != store.GitWebhookRedeliveryFailed {
		t.Fatalf("row = %+v, want two requests, still failed", row)
	}
}

// One pass asks for at most 50, newest first; the next pass takes the rest.
func TestRedeliveryBoundsAPass(t *testing.T) {
	x := newRedeliveryFixture(t)
	for i := range 60 {
		x.gh.fail(fmt.Sprintf("g-%02d", i), "ping", pingBody, http.StatusBadGateway)
	}
	x.run()
	got := x.gh.redeliveries()
	if len(got) != maxRedeliveriesPerPass || got[0] != "g-59" || got[49] != "g-10" {
		t.Fatalf("first pass redelivered %d (%v...), want the newest 50", len(got), got[:min(3, len(got))])
	}
	// The 50 asked for are retrying too until a listing shows their answers.
	if r := x.failed("retrying"); r != 60 {
		t.Fatalf("retrying gauge = %v, want 60", r)
	}
	x.run()
	if got := x.gh.redeliveries(); len(got) != 60 {
		t.Fatalf("after two passes redelivered %d, want 60", len(got))
	}
}

// GitHub asks for a second between two writes: the pass waits that long
// between two redelivery requests, and a pass cut off while it waits keeps
// the requests it made.
func TestRedeliverySpacesItsRequests(t *testing.T) {
	x := newRedeliveryFixture(t)
	for i := range 3 {
		x.gh.fail(fmt.Sprintf("g-%d", i), "ping", pingBody, http.StatusBadGateway)
	}
	var waits []time.Duration
	x.pass.wait = func(_ context.Context, d time.Duration) error {
		waits = append(waits, d)
		if len(waits) == 2 {
			return context.DeadlineExceeded
		}
		return nil
	}
	if err := x.pass.exclusivePass(context.Background()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("pass => %v, want cut off while waiting", err)
	}
	if len(waits) != 2 || waits[0] != time.Second || len(x.gh.redeliveries()) != 2 {
		t.Fatalf("waited %v around %v; want a second before each request after the first", waits, x.gh.redeliveries())
	}
	if row := x.st.row("g-1"); row.Requests != 1 {
		t.Fatalf("g-1 = %+v, want its request kept", row)
	}
}

// After an outage two pushes to main failed; the branch is at the second.
// Redelivering the first would deploy it over the second, so only the second
// is redelivered and the first is superseded.
func TestRedeliverySkipsAPushItsBranchMovedPast(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.fail("g-a", "push", appPushBody(t, sha('a')), http.StatusServiceUnavailable)
	x.gh.fail("g-b", "push", appPushBody(t, sha('b')), http.StatusServiceUnavailable)
	x.gh.heads["acme/app@main"] = sha('b')

	x.run()
	x.drain()
	if got := x.gh.redeliveries(); len(got) != 1 || got[0] != "g-b" {
		t.Fatalf("redelivered %v, want [g-b]", got)
	}
	if got := getApp(t, x.h.Svc.Client, "api"); got.Spec.BuildCommit != sha('b') {
		t.Fatalf("deployed %q, want %s", got.Spec.BuildCommit, sha('b'))
	}
	row := x.st.row("g-a")
	if row.State != store.GitWebhookRedeliverySuperseded || row.Ref != "refs/heads/main" || row.After != sha('a') || row.Owner != "acme" || row.InstallationID != 77 {
		t.Fatalf("g-a = %+v, want superseded with its push read", row)
	}
	if x.count("superseded") != 1 {
		t.Fatalf("superseded = %v, want 1", x.count("superseded"))
	}

	// A push to a branch that is gone is superseded too; a branch delete
	// whose branch stays gone is not.
	x.gh.fail("g-c", "push", appPushBody(t, sha('c')), http.StatusServiceUnavailable)
	deleteBody := appPushBody(t, strings.Repeat("0", 40))
	x.gh.fail("g-del", "push", deleteBody, http.StatusServiceUnavailable)
	delete(x.gh.heads, "acme/app@main")
	x.run()
	if got := x.gh.redeliveries(); len(got) != 2 || got[1] != "g-del" {
		t.Fatalf("redelivered %v, want g-del after g-b", got)
	}
	if row := x.st.row("g-c"); row.State != store.GitWebhookRedeliverySuperseded {
		t.Fatalf("g-c = %+v, want superseded", row)
	}
}

// A delivery GitHub will not redeliver (too old, or gone) is refused once and
// not asked for again. A refused JWT stops the pass with its error, keeping
// what it recorded.
func TestRedeliveryRefusals(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.fail("g-old", "ping", pingBody, http.StatusServiceUnavailable)
	x.gh.redeliverFn = func(int64) error { return fmt.Errorf("%w: 422", github.ErrHookDeliveryTooOld) }
	x.run()
	x.run()
	if row := x.st.row("g-old"); row.State != store.GitWebhookRedeliveryRefused || row.Requests != 0 {
		t.Fatalf("row = %+v, want refused", row)
	}
	if x.count("refused") != 1 {
		t.Fatalf("refused = %v, want 1", x.count("refused"))
	}

	// A push GitHub no longer holds the payload of is refused too.
	x.gh.redeliverFn = nil
	x.gh.payloadErr = errors.New("404")
	x.gh.fail("g-gone", "push", appPushBody(t, sha('a')), http.StatusServiceUnavailable)
	x.run()
	if row := x.st.row("g-gone"); row.State != store.GitWebhookRedeliveryRefused || len(x.gh.redeliveries()) != 0 {
		t.Fatalf("g-gone = %+v after %v, want refused without a request", row, x.gh.redeliveries())
	}
	x.gh.payloadErr = nil

	x.gh.fail("g-jwt", "ping", []byte(`{"zen":"y"}`), http.StatusServiceUnavailable)
	x.gh.redeliverFn = func(int64) error { return fmt.Errorf("%w: 401", github.ErrAppJWTRefused) }
	if err := x.pass.exclusivePass(context.Background()); !errors.Is(err, github.ErrAppJWTRefused) {
		t.Fatalf("pass => %v, want the refused JWT", err)
	}
	if row := x.st.row("g-jwt"); row.State != store.GitWebhookRedeliveryFailed || row.Requests != 0 {
		t.Fatalf("row = %+v, want still failed", row)
	}
	x.gh.redeliverFn = nil
	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 || got[0] != "g-jwt" {
		t.Fatalf("redelivered %v once the JWT works, want [g-jwt]", got)
	}
}

// A listing that fails records nothing and leaves the last listing's time,
// which the stale-listing alert reads, where it was.
func TestRedeliveryListingFailureKeepsTheLastListing(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.fail("g-1", "ping", pingBody, http.StatusServiceUnavailable)
	passAt := x.gh.now()
	x.run()
	listed := testutil.ToFloat64(x.pass.Metrics.lastListed)
	if listed != float64(passAt.Unix()) {
		t.Fatalf("last listed = %v, want the pass's time %d", listed, passAt.Unix())
	}
	x.gh.listErr = fmt.Errorf("%w: 401", github.ErrAppJWTRefused)
	x.gh.record("g-later", 0, false)
	if err := x.pass.exclusivePass(context.Background()); err == nil {
		t.Fatal("a failed listing passed")
	}
	if got := testutil.ToFloat64(x.pass.Metrics.lastListed); got != listed {
		t.Fatalf("last listed moved to %v on a failed listing", got)
	}
	if row := x.st.row("g-later"); row.GUID != "" {
		t.Fatalf("a failed listing recorded %+v", row)
	}
}

// Two replicas pass at once: the second ticks while the first is listing.
// The lock skips the second, so the delivery is asked for once.
func TestRedeliveryTwoReplicasRequestOnce(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.fail("g-1", "ping", pingBody, http.StatusServiceUnavailable)
	listing, release := make(chan struct{}), make(chan struct{})
	x.gh.listing, x.gh.release = listing, release
	replica2 := &Redeliverer{GitHub: x.gh, Store: x.st, Now: x.gh.now, wait: noWait}
	first := make(chan error, 1)
	go func() { first <- x.pass.exclusivePass(context.Background()) }()
	<-listing
	if err := replica2.exclusivePass(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := replica2.exclusivePass(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v, want g-1 once", got)
	}
}

// The lock holds a pass, not a turn: each replica passes on its own tick, and
// in production the second's comes 10 s after the first's (w37/m1141/t005).
// A redelivery that failed again is asked for once an interval has passed, by
// whichever replica passes then, not 10 s later by the other: a delivery's
// three redeliveries span two intervals, not one.
func TestRedeliveryAnotherReplicasPassSecondsLaterWaits(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.inbox.enqueueErr = errors.New("connection refused") // the inbox stays down
	x.gh.heads["acme/app@main"] = sha('b')
	x.gh.deliver("g-1", "push", appPushBody(t, sha('b')))
	replica2 := &Redeliverer{GitHub: x.gh, Store: x.st, Now: x.gh.now, wait: noWait}
	pass2 := func() {
		t.Helper()
		x.later(10 * time.Second)
		if err := replica2.exclusivePass(context.Background()); err != nil {
			t.Fatal(err)
		}
	}

	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v, want g-1 once", got)
	}
	pass2()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("the other replica's pass 10 s on redelivered %v, want g-1 still once", got)
	}
	x.later(redeliveryInterval - 10*time.Second)
	x.run()
	pass2()
	if got := x.gh.redeliveries(); len(got) != 2 {
		t.Fatalf("an interval on redelivered %v, want g-1 twice", got)
	}
	x.later(redeliveryInterval - 10*time.Second)
	x.run()
	pass2()
	if got := x.gh.redeliveries(); len(got) != maxRedeliveryRequests {
		t.Fatalf("two intervals on redelivered %v, want g-1 %d times", got, maxRedeliveryRequests)
	}
	if row := x.st.row("g-1"); row.State != store.GitWebhookRedeliveryFailed {
		t.Fatalf("row = %+v, want still failed until a pass an interval after the third", row)
	}
	x.runNext()
	if row := x.st.row("g-1"); row.State != store.GitWebhookRedeliveryExhausted {
		t.Fatalf("row = %+v, want exhausted", row)
	}
}

// A push bex stored but answered after GitHub's 10 s, whose queued run then
// answered 503 because a redeploy write failed, is redelivered while the
// inbox still holds it: the redelivery is the same stored row, and each
// service deploys the push once.
func TestRedeliveryOfAStoredPushThatFailedAfterStoringDeploysOnce(t *testing.T) {
	x := newRedeliveryFixture(t, "api-two")
	x.gh.heads["acme/app@main"] = sha('b')
	cl := x.h.Svc.Base.Client
	x.h.Svc.Base.Client = &failAppPatchOnce{Client: cl, appName: "api-two", err: errors.New("the server was unable to return a response in the time allotted")}
	if code := x.gh.timeOut("g-1", "push", appPushBody(t, sha('b'))); code != http.StatusAccepted {
		t.Fatalf("first attempt => %d, want stored", code)
	}
	x.drain() // api deploys, api-two's write fails, the delivery waits to retry
	if w := x.inbox.pending(); len(w) != 1 || !strings.HasPrefix(w[0].lastError, "503") {
		t.Fatalf("after the failed run: %+v, want one delivery waiting after a 503", w)
	}
	api := getApp(t, cl, "api")

	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v, want g-1", got)
	}
	if n := len(x.inbox.pending()); n != 1 {
		t.Fatalf("stored deliveries = %d, want the redelivery folded into the waiting one", n)
	}
	x.inbox.makeDue()
	x.drain()
	if got := getApp(t, cl, "api-two"); got.Spec.BuildCommit != sha('b') {
		t.Fatalf("api-two = %+v, want the push deployed", got.Spec)
	}
	if got := getApp(t, cl, "api"); got.ResourceVersion != api.ResourceVersion {
		t.Fatal("api deployed the push twice")
	}
	if n := len(x.inbox.pending()); n != 0 {
		t.Fatalf("stored deliveries = %d, want 0", n)
	}
}

// The same push answered 503 by a checked intake (a service awaiting checks
// on an older commit) that could not read the branch from GitHub is accepted
// once.
func TestRedeliveryOfAStoredCheckedPushThatFailedAfterStoringAcceptsOnce(t *testing.T) {
	x := newRedeliveryFixture(t)
	if err := x.h.Svc.Client.Delete(context.Background(), autoDeployApp("api", redeliveryRepo)); err != nil {
		t.Fatal(err)
	}
	if err := x.h.Svc.Client.Create(context.Background(), checksApp("checked", redeliveryRepo, sha('a'))); err != nil {
		t.Fatal(err)
	}
	x.h.Svc.Commits = unavailableCheckedSource{}
	x.gh.heads["acme/app@main"] = sha('b')
	x.gh.timeOut("g-1", "push", appPushBody(t, sha('b')))
	x.drain() // the checked intake answers 503
	if w := x.inbox.pending(); len(w) != 1 || !strings.HasPrefix(w[0].lastError, "503") {
		t.Fatalf("after the failed intake: %+v, want one delivery waiting after a 503", w)
	}
	if x.replays.claimed() != 0 {
		t.Fatal("the failed intake kept its replay claim")
	}

	x.run()
	x.h.Svc.Commits = commitsAt(sha('b'))
	x.inbox.makeDue()
	x.drain()
	if n := len(x.inbox.pending()); n != 0 || x.replays.claimed() != 1 {
		t.Fatalf("waiting = %d, claims = %d; want the push accepted once", n, x.replays.claimed())
	}
	if got := getApp(t, x.h.Svc.Client, "checked"); got.Annotations[annotChecksPendingCommit] != sha('b') {
		t.Fatalf("awaited commit = %q, want %s", got.Annotations[annotChecksPendingCommit], sha('b'))
	}
}

// A push bex stored and deployed, whose answer GitHub timed out, is
// redelivered; the replay ledger already holds its bytes, so it deploys
// nothing more. And a push refused before it was stored, already redelivered
// and deployed, is not redelivered again.
func TestRedeliveryOfAPushThatAlreadyDeployedDeploysNothing(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.heads["acme/app@main"] = sha('b')
	x.gh.timeOut("g-1", "push", appPushBody(t, sha('b')))
	x.drain()
	app := getApp(t, x.h.Svc.Client, "api")
	if app.Spec.BuildCommit != sha('b') {
		t.Fatalf("the stored push did not deploy: %+v", app.Spec)
	}

	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v, want g-1", got)
	}
	x.drain()
	if got := getApp(t, x.h.Svc.Client, "api"); got.ResourceVersion != app.ResourceVersion {
		t.Fatal("the redelivery deployed the push again")
	}
	if n := x.replays.claimed(); n != 1 {
		t.Fatalf("replay claims = %d, want 1", n)
	}
	x.run()
	if got := x.gh.redeliveries(); len(got) != 1 {
		t.Fatalf("redelivered %v after the answered redelivery, want g-1 once", got)
	}
}

// The tracked rows outlive GitHub's window by a day, then go.
func TestRedeliveryPrunesPastTheWindow(t *testing.T) {
	x := newRedeliveryFixture(t)
	old := x.gh.now().Add(-redeliveryRetention - time.Minute)
	if err := x.st.SaveGitWebhookRedeliveries(context.Background(), []store.GitWebhookRedelivery{
		{GUID: "g-old", Event: "ping", AttemptID: 1, AttemptAt: old, FailedAt: old, State: store.GitWebhookRedeliveryExhausted},
	}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	x.run()
	if row := x.st.row("g-old"); row.GUID != "" {
		t.Fatalf("kept %+v past the retention", row)
	}
	if got := x.failed("exhausted"); got != 0 {
		t.Fatalf("exhausted gauge = %v, want 0", got)
	}
}

// w2/m1207: a push over 4 MiB that bex answered 503 is redelivered, stored
// whole and deployed, up to GitHub's 25 MB.
func TestRedeliveryRedeliversALargePush(t *testing.T) {
	for name, size := range map[string]int{"5 MiB": 5 << 20, "25 MB": 25_000_000} {
		t.Run(name, func(t *testing.T) {
			x := newRedeliveryFixture(t)
			x.gh.heads["acme/app@main"] = sha('b')
			x.gh.fail("g-big", "push", paddedBody(t, appPushBody(t, sha('b')), size), http.StatusServiceUnavailable)

			x.run()
			if got := x.gh.redeliveries(); len(got) != 1 || got[0] != "g-big" {
				t.Fatalf("redelivered %v, want [g-big]", got)
			}
			x.drain()
			if got := getApp(t, x.h.Svc.Client, "api").Spec.BuildCommit; got != sha('b') {
				t.Fatalf("deployed %q, want the large push's commit", got)
			}
			x.runNext()
			if row := x.st.row("g-big"); row.State != store.GitWebhookRedeliveryAnswered || row.Ref != "refs/heads/main" {
				t.Fatalf("row = %+v, want answered with the push read from its payload", row)
			}
		})
	}
}

// A push whose payload the pass cannot read is tried on three passes, then
// given up on and counted exhausted, never redelivered blind.
func TestRedeliveryGivesUpOnAPayloadItCannotRead(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.payloadUnreadable = errors.New("github: decode webhook delivery: unexpected EOF")
	x.gh.fail("g-big", "push", appPushBody(t, sha('a')), http.StatusServiceUnavailable)

	x.run()
	x.runNext()
	if row := x.st.row("g-big"); row.State != store.GitWebhookRedeliveryFailed || row.PayloadFailures != 2 {
		t.Fatalf("row after two passes = %+v, want still failed after two unreadable payloads", row)
	}
	x.runNext()
	x.runNext()
	if row := x.st.row("g-big"); row.State != store.GitWebhookRedeliveryExhausted || row.PayloadFailures != 3 {
		t.Fatalf("row = %+v, want exhausted after three", row)
	}
	if x.gh.payloadReads != 3 || len(x.gh.redeliveries()) != 0 || x.count("exhausted") != 1 {
		t.Fatalf("payload reads %d, redelivered %v, exhausted %v; want 3, none and 1",
			x.gh.payloadReads, x.gh.redeliveries(), x.count("exhausted"))
	}
	if x.failed(store.GitWebhookRedeliveryExhausted) != 1 {
		t.Fatalf("failed{exhausted} = %v, want 1", x.failed(store.GitWebhookRedeliveryExhausted))
	}
}

// An App delivery bex answered with a 4xx is counted once by its status,
// however many listings carry it, and also when the 4xx answered a
// redelivery of a failed one.
func TestRedeliveryCountsEachRejectedDeliveryOnce(t *testing.T) {
	x := newRedeliveryFixture(t)
	rejected := func(status int) float64 {
		return testutil.ToFloat64(x.pass.Metrics.rejected.WithLabelValues(strconv.Itoa(status)))
	}
	x.gh.heads["acme/app@main"] = sha('c')
	x.gh.fail("g-401", "push", appPushBody(t, sha('a')), http.StatusUnauthorized)
	x.gh.fail("g-413", "push", appPushBody(t, sha('b')), http.StatusRequestEntityTooLarge)
	x.gh.fail("g-later", "push", appPushBody(t, sha('c')), http.StatusServiceUnavailable)
	x.gh.secret = "rotated" // the redelivery reaches bex under a secret it does not hold

	x.run()
	if rejected(401) != 1 || rejected(413) != 1 {
		t.Fatalf("rejected = 401:%v 413:%v after the first pass, want 1 each", rejected(401), rejected(413))
	}
	x.runNext()
	x.runNext()
	if rejected(401) != 2 || rejected(413) != 1 {
		t.Fatalf("rejected = 401:%v 413:%v, want g-401 and g-later's 401 once each and g-413 once", rejected(401), rejected(413))
	}
	if row := x.st.row("g-later"); row.State != store.GitWebhookRedeliveryRejected || row.StatusCode != http.StatusUnauthorized || row.Requests != 1 {
		t.Fatalf("g-later = %+v, want rejected 401 after its one redelivery", row)
	}
	if got := x.gh.redeliveries(); len(got) != 1 || got[0] != "g-later" {
		t.Fatalf("redelivered %v, want only the server failure", got)
	}
	if x.failed("retrying") != 0 {
		t.Fatalf("failed{retrying} = %v, want 0: a rejected delivery is not failing", x.failed("retrying"))
	}
}

// A delivery bex refused that someone redelivers from GitHub after fixing the
// cause, and that then fails on the server, is tracked and redelivered again:
// bex has still not processed it.
func TestRedeliveryTracksARejectedDeliveryThatLaterFailed(t *testing.T) {
	x := newRedeliveryFixture(t)
	x.gh.heads["acme/app@main"] = sha('a')
	x.gh.secret = "rotated"
	if code := x.gh.deliver("g-1", "push", appPushBody(t, sha('a'))); code != http.StatusUnauthorized {
		t.Fatalf("first attempt => %d, want 401", code)
	}
	x.run()
	if row := x.st.row("g-1"); row.State != store.GitWebhookRedeliveryRejected {
		t.Fatalf("row = %+v, want rejected", row)
	}

	x.gh.secret = "app-key" // fixed, and redelivered from GitHub while the inbox is down
	x.inbox.enqueueErr = errors.New("connection refused")
	x.gh.record("g-1", x.gh.post("g-1"), true)
	x.inbox.enqueueErr = nil
	x.runNext()
	if got := x.gh.redeliveries(); len(got) != 1 || got[0] != "g-1" {
		t.Fatalf("redelivered %v, want [g-1]", got)
	}
	x.drain()
	if got := getApp(t, x.h.Svc.Client, "api").Spec.BuildCommit; got != sha('a') {
		t.Fatalf("deployed %q, want the push", got)
	}
	if n := testutil.ToFloat64(x.pass.Metrics.rejected.WithLabelValues("401")); n != 1 {
		t.Fatalf("rejected{401} = %v, want 1", n)
	}
}
