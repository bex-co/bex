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
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w3/m248: a verified delivery that does work is answered 202 once stored, and
// the inbox worker runs it. These tests hold the handler to answering before
// any lookup, and the worker to doing each delivery's work once.

// fakeInbox is the in-memory GitWebhookInbox, claiming like the real query:
// only the oldest waiting delivery of each repository, and a claimed one only
// after its lease.
type fakeInbox struct {
	mu         sync.Mutex
	rows       []*fakeInboxRow
	enqueueErr error
	seq        int
}

type fakeInboxRow struct {
	d         store.GitWebhookDelivery
	failed    bool
	claimedAt time.Time
	next      time.Time
	lastError string
}

func (f *fakeInbox) EnqueueGitWebhookDelivery(_ context.Context, d store.GitWebhookDelivery) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.enqueueErr != nil {
		return f.enqueueErr
	}
	for _, r := range f.rows {
		if !r.failed && r.d.KeyClass == d.KeyClass && r.d.Event == d.Event && string(r.d.Body) == string(d.Body) {
			return nil
		}
	}
	f.seq++
	d.ID = "gwd-" + strconv.Itoa(f.seq)
	d.CreatedAt = time.Now()
	f.rows = append(f.rows, &fakeInboxRow{d: d})
	return nil
}

func (f *fakeInbox) ClaimGitWebhookDeliveries(_ context.Context, limit int, lease time.Duration) ([]store.GitWebhookDelivery, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	var out []store.GitWebhookDelivery
	for i, r := range f.rows {
		if len(out) == limit {
			break
		}
		if r.failed || r.next.After(now) || (!r.claimedAt.IsZero() && r.claimedAt.After(now.Add(-lease))) {
			continue
		}
		older := false
		for _, o := range f.rows[:i] {
			if !o.failed && o.d.OrderingKey == r.d.OrderingKey {
				older = true
			}
		}
		if older {
			continue
		}
		r.claimedAt = now
		r.d.Attempts++
		r.d.ClaimGeneration++
		out = append(out, r.d)
	}
	return out, nil
}

func (f *fakeInbox) settle(id string, generation int64, apply func(i int, r *fakeInboxRow)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, r := range f.rows {
		if r.d.ID == id && r.d.ClaimGeneration == generation && !r.failed {
			apply(i, r)
			return nil
		}
	}
	return store.ErrGitWebhookDeliveryLost
}

func (f *fakeInbox) CompleteGitWebhookDelivery(_ context.Context, id string, generation int64) error {
	return f.settle(id, generation, func(i int, _ *fakeInboxRow) { f.rows = append(f.rows[:i], f.rows[i+1:]...) })
}

func (f *fakeInbox) RetryGitWebhookDelivery(_ context.Context, id string, generation int64, at time.Time, reason string) error {
	return f.settle(id, generation, func(_ int, r *fakeInboxRow) { r.claimedAt, r.next, r.lastError = time.Time{}, at, reason })
}

func (f *fakeInbox) FailGitWebhookDelivery(_ context.Context, id string, generation int64, reason string) error {
	return f.settle(id, generation, func(_ int, r *fakeInboxRow) { r.failed, r.claimedAt, r.lastError = true, time.Time{}, reason })
}

func (f *fakeInbox) PruneGitWebhookDeliveries(context.Context, time.Time) (int64, error) {
	return 0, nil
}

// pending returns the waiting deliveries.
func (f *fakeInbox) pending() []fakeInboxRow {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeInboxRow
	for _, r := range f.rows {
		if !r.failed {
			out = append(out, *r)
		}
	}
	return out
}

func (f *fakeInbox) failedRows() []fakeInboxRow {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeInboxRow
	for _, r := range f.rows {
		if r.failed {
			out = append(out, *r)
		}
	}
	return out
}

// expireLeases is a crashed worker's lease running out.
func (f *fakeInbox) expireLeases() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.rows {
		if !r.claimedAt.IsZero() {
			r.claimedAt = time.Now().Add(-2 * inboxLease)
		}
	}
}

// makeDue brings every scheduled retry forward to now.
func (f *fakeInbox) makeDue() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.rows {
		r.next = time.Time{}
	}
}

// listHookClient runs hook before every List, to make the cluster-wide App
// list slow, fail or panic the way a kube-apiserver brownout does.
type listHookClient struct {
	client.Client
	hook func(ctx context.Context) error
}

func (c *listHookClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if err := c.hook(ctx); err != nil {
		return err
	}
	return c.Client.List(ctx, list, opts...)
}

func inboxHook(t *testing.T, repo string) (*GitWebhook, client.Client, *fakeInbox, *fakeReplayGuard) {
	t.Helper()
	svc, cl := newService(nil, autoDeployApp("api", repo))
	replays := &fakeReplayGuard{}
	inbox := &fakeInbox{}
	h := &GitWebhook{Svc: svc, Secret: "manual-key", GitHubSecret: "app-key", Replays: replays}
	h.UseInbox(inbox)
	return h, cl, inbox, replays
}

func hookList(h *GitWebhook, cl client.Client, hook func(ctx context.Context) error) {
	h.Svc.Base.Client = &listHookClient{Client: cl, hook: hook}
}

// GitHub gives a delivery 10 s. Behind the inbox the handler answers before
// the cluster-wide App list that production saw hang for a minute, and the
// worker redeploys once the list answers.
func TestQueuedPushIsAcknowledgedBeforeTheAppList(t *testing.T) {
	const repo = "https://github.com/x/app"
	h, cl, inbox, _ := inboxHook(t, repo)
	listed, release := make(chan struct{}, 8), make(chan struct{})
	hookList(h, cl, func(context.Context) error {
		listed <- struct{}{}
		<-release
		return nil
	})
	body := pushBody(t, repo, "refs/heads/main")

	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- postPushDelivery(t, h, "manual-key", "push", "d-1", body) }()
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-answered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the handler did not answer while the App list hung")
	}
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"accepted":true`) {
		t.Fatalf("queued push => %d %s, want 202 accepted", rec.Code, rec.Body)
	}
	select {
	case <-listed:
		t.Fatal("the handler listed Apps before answering")
	default:
	}
	if n := len(inbox.pending()); n != 1 {
		t.Fatalf("waiting deliveries = %d, want 1", n)
	}

	drained := make(chan struct{})
	go func() { _ = h.drainInbox(context.Background()); close(drained) }()
	select {
	case <-listed:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker never listed Apps")
	}
	if getApp(t, cl, "api").Spec.RestartedAt != "" {
		t.Fatal("redeployed before the App list answered")
	}
	close(release)
	select {
	case <-drained:
	case <-time.After(5 * time.Second):
		t.Fatal("the worker did not finish")
	}
	if getApp(t, cl, "api").Spec.RestartedAt == "" {
		t.Fatal("the worker did not redeploy the tracking App")
	}
	if n := len(inbox.pending()); n != 0 {
		t.Fatalf("waiting deliveries after the run = %d, want 0", n)
	}
}

// A restart mid-processing never deploys a delivery twice and never loses
// one: the reclaimed delivery meets its own replay claim when the first worker
// had done the work, and runs it when it had not.
func TestQueuedPushRedeploysOnceAcrossARestart(t *testing.T) {
	const repo = "https://github.com/x/app"
	ctx := context.Background()

	t.Run("worker died after the work, before settling", func(t *testing.T) {
		h, cl, inbox, replays := inboxHook(t, repo)
		if rec := postPushDelivery(t, h, "manual-key", "push", "d-1", pushBody(t, repo, "refs/heads/main")); rec.Code != http.StatusAccepted {
			t.Fatalf("push => %d %s", rec.Code, rec.Body)
		}
		claimed, err := inbox.ClaimGitWebhookDeliveries(ctx, 1, inboxLease)
		if err != nil || len(claimed) != 1 {
			t.Fatalf("claim => %v, %v", claimed, err)
		}
		h.runQueued(ctx, &deliveryRecorder{}, claimed[0]) // then the pod is killed
		first := getApp(t, cl, "api")
		if first.Spec.RestartedAt == "" {
			t.Fatal("the first worker should have redeployed")
		}

		inbox.expireLeases()
		if err := h.drainInbox(ctx); err != nil {
			t.Fatal(err)
		}
		// Every App write moves resourceVersion; restartedAt has only second
		// granularity, so it cannot tell two deploys in one second apart.
		if got := getApp(t, cl, "api"); got.ResourceVersion != first.ResourceVersion {
			t.Fatalf("the reclaimed delivery wrote the App again (resourceVersion %s -> %s)", first.ResourceVersion, got.ResourceVersion)
		}
		if n := replays.claimed(); n != 1 {
			t.Fatalf("replay claims = %d, want 1", n)
		}
		if n := len(inbox.pending()); n != 0 {
			t.Fatalf("waiting deliveries = %d, want 0 once the second worker settled it", n)
		}
		if err := inbox.CompleteGitWebhookDelivery(ctx, claimed[0].ID, claimed[0].ClaimGeneration); !errors.Is(err, store.ErrGitWebhookDeliveryLost) {
			t.Fatalf("the first worker's late settle => %v, want ErrGitWebhookDeliveryLost", err)
		}
	})

	t.Run("worker died before the work", func(t *testing.T) {
		h, cl, inbox, _ := inboxHook(t, repo)
		postPushDelivery(t, h, "manual-key", "push", "d-1", pushBody(t, repo, "refs/heads/main"))
		if _, err := inbox.ClaimGitWebhookDeliveries(ctx, 1, inboxLease); err != nil {
			t.Fatal(err)
		}
		inbox.expireLeases()
		if err := h.drainInbox(ctx); err != nil {
			t.Fatal(err)
		}
		if getApp(t, cl, "api").Spec.RestartedAt == "" {
			t.Fatal("the reclaimed delivery was lost")
		}
		if n := len(inbox.pending()); n != 0 {
			t.Fatalf("waiting deliveries = %d, want 0", n)
		}
	})

	t.Run("a rollout lets the delivery in hand finish", func(t *testing.T) {
		h, cl, inbox, _ := inboxHook(t, repo)
		listed, release := make(chan struct{}, 8), make(chan struct{})
		// Like a real client, a list whose context is canceled fails.
		hookList(h, cl, func(ctx context.Context) error {
			listed <- struct{}{}
			<-release
			return ctx.Err()
		})
		postPushDelivery(t, h, "manual-key", "push", "d-1", pushBody(t, repo, "refs/heads/main"))
		workerCtx, shutdown := context.WithCancel(ctx)
		drained := make(chan struct{})
		go func() { _ = h.drainInbox(workerCtx); close(drained) }()
		<-listed
		shutdown() // SIGTERM while the App list is in flight
		close(release)
		select {
		case <-drained:
		case <-time.After(5 * time.Second):
			t.Fatal("the worker did not finish")
		}
		if getApp(t, cl, "api").Spec.RestartedAt == "" {
			t.Fatal("shutdown abandoned the delivery in hand")
		}
		if n := len(inbox.pending()); n != 0 {
			t.Fatalf("waiting deliveries = %d, want 0: the finished delivery must still be settled", n)
		}
	})
}

// A 5xx outcome is what the request path answered so the sender would
// redeliver; behind the inbox the worker retries it itself, so a push that met
// a kube-apiserver brownout deploys once the apiserver answers.
func TestQueuedPushRetriesAFailedAttempt(t *testing.T) {
	const repo = "https://github.com/x/app"
	ctx := context.Background()
	h, cl, inbox, replays := inboxHook(t, repo)
	brownout := true
	hookList(h, cl, func(context.Context) error {
		if brownout {
			return errors.New("the server was unable to return a response in the time allotted")
		}
		return nil
	})
	postPushDelivery(t, h, "manual-key", "push", "d-1", pushBody(t, repo, "refs/heads/main"))

	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	waiting := inbox.pending()
	if len(waiting) != 1 {
		t.Fatalf("waiting deliveries = %d, want the failed one kept", len(waiting))
	}
	if w := waiting[0]; w.d.Attempts != 1 || !strings.HasPrefix(w.lastError, "500") || time.Until(w.next) < 20*time.Second {
		t.Fatalf("after a failed attempt: attempts %d, lastError %q, next in %s; want 1, a 500, about 30 s",
			w.d.Attempts, w.lastError, time.Until(w.next).Round(time.Second))
	}
	if getApp(t, cl, "api").Spec.RestartedAt != "" || replays.claimed() != 0 {
		t.Fatal("a failed attempt redeployed or kept a replay claim")
	}

	brownout = false
	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	if len(inbox.pending()) != 1 || getApp(t, cl, "api").Spec.RestartedAt != "" {
		t.Fatal("the retry ran before its time")
	}
	inbox.makeDue()
	if err := h.drainInbox(ctx); err != nil {
		t.Fatal(err)
	}
	if getApp(t, cl, "api").Spec.RestartedAt == "" {
		t.Fatal("the retry did not redeploy")
	}
	if n := len(inbox.pending()); n != 0 {
		t.Fatalf("waiting deliveries = %d, want 0", n)
	}
}

// A delivery that keeps failing ends failed with its reason after
// inboxMaxAttempts, and a panic fails it at once instead of crashing bex-api.
func TestQueuedDeliveryEndsFailed(t *testing.T) {
	const repo = "https://github.com/x/app"
	ctx := context.Background()

	t.Run("after the last attempt", func(t *testing.T) {
		h, cl, inbox, _ := inboxHook(t, repo)
		hookList(h, cl, func(context.Context) error { return errors.New("apiserver down") })
		postPushDelivery(t, h, "manual-key", "push", "d-1", pushBody(t, repo, "refs/heads/main"))
		for range inboxMaxAttempts {
			inbox.makeDue()
			if err := h.drainInbox(ctx); err != nil {
				t.Fatal(err)
			}
		}
		failed := inbox.failedRows()
		if len(failed) != 1 || failed[0].d.Attempts != inboxMaxAttempts || !strings.HasPrefix(failed[0].lastError, "500") {
			t.Fatalf("failed deliveries = %+v, want one after %d attempts with its 500", failed, inboxMaxAttempts)
		}
		if n := len(inbox.pending()); n != 0 {
			t.Fatalf("waiting deliveries = %d, want 0", n)
		}
	})

	t.Run("on a panic", func(t *testing.T) {
		h, cl, inbox, _ := inboxHook(t, repo)
		hookList(h, cl, func(context.Context) error { panic("nil App") })
		postPushDelivery(t, h, "manual-key", "push", "d-1", pushBody(t, repo, "refs/heads/main"))
		if err := h.drainInbox(ctx); err != nil {
			t.Fatal(err)
		}
		failed := inbox.failedRows()
		if len(failed) != 1 || failed[0].d.Attempts != 1 || failed[0].lastError != "processing panicked" {
			t.Fatalf("failed deliveries = %+v, want one failed on its first attempt", failed)
		}
	})
}

// The handler queues only what may need a lookup. Refusals and deliveries no
// sink acts on are still answered in the request, with the same answers as
// without an inbox; a delivery that cannot be stored is 503.
func TestWebhookQueuesOnlyDeliveriesThatDoWork(t *testing.T) {
	const repo = "https://github.com/x/app"
	push := pushBody(t, repo, "refs/heads/main")
	cases := []struct {
		name, secret, event, body string
		code                      int
		queued                    bool
	}{
		{"push", "manual-key", "push", string(push), http.StatusAccepted, true},
		{"push without an event header", "manual-key", "", string(push), http.StatusAccepted, true},
		{"unsigned", "wrong-key", "push", string(push), http.StatusUnauthorized, false},
		{"malformed push", "manual-key", "push", `{"ref":"refs/heads/main"}`, http.StatusBadRequest, false},
		{"ping", "app-key", "ping", `{"zen":"hi"}`, http.StatusOK, false},
		{"branch delete", "app-key", "delete", `{"ref":"main","ref_type":"branch","installation":{"id":7}}`, http.StatusAccepted, true},
		{"tag delete", "app-key", "delete", `{"ref":"v1","ref_type":"tag"}`, http.StatusOK, false},
		{"completed check suite", "app-key", "check_suite", `{"action":"completed","check_suite":{"head_sha":"` + strings.Repeat("a", 40) + `"}}`, http.StatusAccepted, true},
		{"requested check suite", "app-key", "check_suite", `{"action":"requested"}`, http.StatusOK, false},
		{"check suite under the manual key", "manual-key", "check_suite", `{"action":"completed"}`, http.StatusOK, false},
		{"comment with no feedback sink", "app-key", "issue_comment", `{"action":"created","installation":{"id":7},"issue":{"state":"open","pull_request":{}},"comment":{"user":{"type":"User"}}}`, http.StatusOK, false},
		{"pull request with no state sink", "app-key", "pull_request", `{"action":"closed","installation":{"id":7}}`, http.StatusOK, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _, inbox, _ := inboxHook(t, repo)
			rec := postPushDelivery(t, h, tc.secret, tc.event, "d-1", []byte(tc.body))
			if rec.Code != tc.code {
				t.Fatalf("=> %d %s, want %d", rec.Code, rec.Body, tc.code)
			}
			if queued := len(inbox.pending()) == 1; queued != tc.queued {
				t.Fatalf("queued = %v, want %v", queued, tc.queued)
			}
		})
	}

	t.Run("a delivery that cannot be stored", func(t *testing.T) {
		h, cl, inbox, _ := inboxHook(t, repo)
		inbox.enqueueErr = errors.New("connection refused")
		rec := postPushDelivery(t, h, "manual-key", "push", "d-1", push)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("=> %d %s, want 503 so the sender redelivers", rec.Code, rec.Body)
		}
		if getApp(t, cl, "api").Spec.RestartedAt != "" {
			t.Fatal("an unstored delivery redeployed")
		}
	})
}

// A redelivery of a delivery still waiting is one delivery.
func TestWebhookQueuesARedeliveryOnce(t *testing.T) {
	const repo = "https://github.com/x/app"
	h, _, inbox, _ := inboxHook(t, repo)
	body := pushBody(t, repo, "refs/heads/main")
	postPushDelivery(t, h, "manual-key", "push", "d-1", body)
	if rec := postPushDelivery(t, h, "manual-key", "push", "d-2", body); rec.Code != http.StatusAccepted {
		t.Fatalf("redelivery => %d %s, want 202", rec.Code, rec.Body)
	}
	if n := len(inbox.pending()); n != 1 {
		t.Fatalf("waiting deliveries = %d, want 1", n)
	}
}

func TestInboxRetryDelay(t *testing.T) {
	want := []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 30 * time.Minute, 30 * time.Minute, 30 * time.Minute}
	var total time.Duration
	for i, w := range want {
		got := inboxRetryDelay(i + 1)
		if got != w {
			t.Errorf("delay after attempt %d = %s, want %s", i+1, got, w)
		}
		total += got
	}
	if len(want) != inboxMaxAttempts-1 {
		t.Fatalf("the table covers %d retries, inboxMaxAttempts allows %d", len(want), inboxMaxAttempts-1)
	}
	if total < 2*time.Hour {
		t.Errorf("retries span %s, want at least two hours", total)
	}
	if got := inboxRetryDelay(1000); got != 30*time.Minute {
		t.Errorf("delay after attempt 1000 = %s, want the 30 minute ceiling", got)
	}
}

func TestRepositoryOrderingKey(t *testing.T) {
	cases := map[string]string{
		`{"repository":{"id":42,"clone_url":"https://github.com/x/app.git"}}`: "repo:42",
		`{"repository":{"clone_url":"https://gitea.example/X/App.git"}}`:      "gitea.example/x/app",
		`{"zen":"no repository"}`: "",
		`not json`:                "",
	}
	for body, want := range cases {
		if got := repositoryOrderingKey([]byte(body)); got != want {
			t.Errorf("repositoryOrderingKey(%s) = %q, want %q", body, got, want)
		}
	}
}
