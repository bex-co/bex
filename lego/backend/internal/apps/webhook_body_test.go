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
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// paddedBody is base, a JSON object, with a filler field that makes it size
// bytes long.
func paddedBody(t *testing.T, base []byte, size int) []byte {
	t.Helper()
	n := size - len(base) - len(`"pad":"",`)
	if n < 0 || base[0] != '{' {
		t.Fatalf("cannot pad %d bytes to %d", len(base), size)
	}
	out := make([]byte, 0, size)
	out = append(out, `{"pad":"`...)
	out = append(out, bytes.Repeat([]byte("x"), n)...)
	out = append(out, `",`...)
	return append(out, base[1:]...)
}

// budgetFree reports whether no body holds any of h's budget.
func budgetFree(h *GitWebhook) bool {
	total := cmp.Or(h.bodyBudgetBytes, webhookBodyBudget)
	if !h.largeBodyBudget().TryAcquire(total) {
		return false
	}
	h.largeBodyBudget().Release(total)
	return true
}

// undeclared hides a reader's length, as a chunked body does.
type undeclared struct{ io.Reader }

func postBody(h *GitWebhook, secret string, body io.Reader, declared int64, sig []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/git", body)
	req.ContentLength = declared
	if sig != nil {
		req.Header.Set("X-Hub-Signature-256", sign(secret, sig))
	}
	req.Header.Set("X-GitHub-Event", "push")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// w2/m1207: a body is read whole up to 25 MiB and answered 413 past it,
// before its signature is checked, whether or not its length was declared.
func TestWebhookBodyOverTheCapIs413(t *testing.T) {
	const repo = "https://github.com/x/app"
	svc, cl := newService(nil, autoDeployApp("api", repo))
	h := &GitWebhook{Svc: svc, Secret: "manual-key"}
	over := paddedBody(t, pushBody(t, repo, "refs/heads/main"), MaxWebhookBody+1)

	for name, declared := range map[string]int64{"declared": int64(len(over)), "undeclared": -1} {
		rec := postBody(h, "manual-key", undeclared{bytes.NewReader(over)}, declared, over)
		if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "request body exceeds 26214400 bytes") {
			t.Errorf("%s body of 25 MiB + 1 => %d %s, want 413", name, rec.Code, rec.Body)
		}
		if !budgetFree(h) {
			t.Fatalf("%s 413 kept its budget", name)
		}
	}
	if getApp(t, cl, "api").Spec.RestartedAt != "" {
		t.Fatal("a body over the cap deployed")
	}

	at := paddedBody(t, pushBody(t, repo, "refs/heads/main"), MaxWebhookBody)
	if rec := postBody(h, "manual-key", undeclared{bytes.NewReader(at)}, -1, at); rec.Code != http.StatusOK {
		t.Fatalf("undeclared body of 25 MiB => %d %s, want 200", rec.Code, rec.Body)
	}
	if getApp(t, cl, "api").Spec.RestartedAt == "" {
		t.Fatal("a signed push of 25 MiB did not deploy")
	}
}

// The budget comes back after a success, a refused signature, a body with no
// room and a sender that went away mid-body. An undeclared body past 1 MiB
// takes room for the whole cap.
func TestWebhookBodyBudgetIsGivenBack(t *testing.T) {
	const repo = "https://github.com/x/app"
	svc, _ := newService(nil, autoDeployApp("api", repo))
	big := paddedBody(t, pushBody(t, repo, "refs/heads/main"), 2<<20)
	tooBig := paddedBody(t, big, 6<<20)
	const roomy, tight = MaxWebhookBody + 1, 5 << 20

	cases := []struct {
		name     string
		budget   int64
		body     io.Reader
		declared int64
		sig      []byte
		want     int
	}{
		{"signed", tight, bytes.NewReader(big), int64(len(big)), big, http.StatusOK},
		{"signed undeclared", roomy, undeclared{bytes.NewReader(big)}, -1, big, http.StatusOK},
		{"bad signature", tight, bytes.NewReader(big), int64(len(big)), []byte("other"), http.StatusUnauthorized},
		{"no room", tight, bytes.NewReader(tooBig), int64(len(tooBig)), nil, http.StatusServiceUnavailable},
		{"no room undeclared", tight, undeclared{bytes.NewReader(big)}, -1, big, http.StatusServiceUnavailable},
		{"dropped", tight, io.MultiReader(bytes.NewReader(big[:3<<19]), errReader{io.ErrUnexpectedEOF}), int64(len(big)), big, http.StatusBadRequest},
		{"dropped undeclared", roomy, io.MultiReader(bytes.NewReader(big[:3<<19]), errReader{io.ErrUnexpectedEOF}), -1, big, http.StatusBadRequest},
	}
	for _, tc := range cases {
		h := &GitWebhook{Svc: svc, Secret: "manual-key", bodyBudgetBytes: tc.budget}
		rec := postBody(h, "manual-key", tc.body, tc.declared, tc.sig)
		if rec.Code != tc.want {
			t.Errorf("%s => %d %s, want %d", tc.name, rec.Code, rec.Body, tc.want)
		}
		if !budgetFree(h) {
			t.Fatalf("%s kept its budget", tc.name)
		}
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

// heldBody is a body of size bytes that sends its first part and waits for
// release before the rest, so its request holds its budget meanwhile.
type heldBody struct {
	size, sent int
	held       bool
	reading    chan<- struct{}
	release    <-chan struct{}
}

func (b *heldBody) Read(p []byte) (int, error) {
	if b.sent == b.size {
		return 0, io.EOF
	}
	if b.sent >= 2<<20 && !b.held {
		b.held = true
		b.reading <- struct{}{}
		<-b.release
	}
	n := min(len(p), b.size-b.sent, 1<<20)
	for i := range p[:n] {
		p[i] = 'x'
	}
	b.sent += n
	return n, nil
}

// Definition of done 3: eight unsigned 25 MB bodies at once take what the
// budget holds, the rest are answered 503 at once, and small signed pushes
// sent meanwhile are still answered 202.
func TestWebhookLargeBodiesShareTheBudget(t *testing.T) {
	const repo = "https://github.com/x/app"
	h, _, inbox, _ := inboxHook(t, repo)
	const size, senders = 25_000_000, 8
	reading := make(chan struct{}, senders)
	release := make(chan struct{})
	codes := make(chan int, senders)
	var wg sync.WaitGroup
	for range senders {
		wg.Go(func() {
			body := &heldBody{size: size, reading: reading, release: release}
			codes <- postBody(h, "", body, size, nil).Code
		})
	}

	free := sync.OnceFunc(func() { close(release) })
	t.Cleanup(free)
	admitted := webhookBodyBudget / (size + 1)
	refused := 0
	timeout := time.After(time.Minute)
	for range admitted {
		select {
		case <-reading:
		case <-timeout:
			t.Fatal("the budget admitted fewer bodies than it holds")
		}
	}
	for range senders - admitted {
		select {
		case code := <-codes:
			if code != http.StatusServiceUnavailable {
				t.Fatalf("a body with no room => %d, want 503", code)
			}
			refused++
		case <-reading:
			t.Fatal("a body past the budget was read")
		case <-timeout:
			t.Fatal("bodies with no room were not refused")
		}
	}
	for i := range 3 {
		small := appPushBody(t, sha(byte('a'+i)))
		if rec := postPushDelivery(t, h, "app-key", "push", fmt.Sprintf("g-%d", i), small); rec.Code != http.StatusAccepted {
			t.Fatalf("a small signed push while the budget is full => %d %s, want 202", rec.Code, rec.Body)
		}
	}
	free()
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != http.StatusUnauthorized {
			t.Fatalf("an unsigned body that had room => %d, want 401", code)
		}
	}
	if admitted != 2 || refused != 6 {
		t.Fatalf("admitted %d and refused %d, want 2 and 6", admitted, refused)
	}
	if n := len(inbox.pending()); n != 3 {
		t.Fatalf("stored deliveries = %d, want the three small pushes", n)
	}
	if !budgetFree(h) {
		t.Fatal("the budget was not given back")
	}
}

// A sender that goes quiet mid-body holds its budget only until the server's
// read deadline (bex-api's api.HTTPReadTimeout): its request is answered with
// the connection still open, and the budget is whole again.
func TestWebhookSlowSenderReleasesTheBudgetAtTheReadDeadline(t *testing.T) {
	svc, _ := newService(nil)
	const declared = 3 << 20
	h := &GitWebhook{Svc: svc, Secret: "manual-key", bodyBudgetBytes: declared + 1}
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadTimeout = 500 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)

	started := time.Now() // before the server can start its read deadline
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "POST /v1/webhooks/git HTTP/1.1\r\nHost: bex\r\nContent-Length: %d\r\n\r\n", declared)
	if _, err := conn.Write(bytes.Repeat([]byte("x"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("no answer to a stalled body: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || time.Since(started) < srv.Config.ReadTimeout {
		t.Fatalf("stalled body => %d after %s, want 400 at the read deadline", resp.StatusCode, time.Since(started))
	}
	if !budgetFree(h) {
		t.Fatal("the stalled body kept its budget past the read deadline")
	}
}

// Definition of done 4: the inbox worker reads a large body only once the
// budget has room for it, so the bodies it holds at once never pass the
// budget, and each still deploys.
func TestInboxHoldsLargeBodiesToTheBudget(t *testing.T) {
	const size = 3 << 20
	svc, cl := newService(nil)
	repos := []string{"a", "b", "c", "d"}
	for _, r := range repos {
		if err := cl.Create(context.Background(), autoDeployApp("svc-"+r, "https://github.com/acme/"+r)); err != nil {
			t.Fatal(err)
		}
	}
	inbox := &fakeInbox{}
	h := &GitWebhook{Svc: svc, Secret: "manual-key", GitHubSecret: "app-key", Replays: &fakeReplayGuard{}, bodyBudgetBytes: 7 << 20}
	h.UseInbox(inbox)
	for i, r := range repos {
		body := paddedBody(t, appPushBodyFor(t, r, sha(byte('a'+i))), size)
		if rec := postPushDelivery(t, h, "app-key", "push", "g-"+r, body); rec.Code != http.StatusAccepted {
			t.Fatalf("push to %s => %d %s", r, rec.Code, rec.Body)
		}
	}

	batch, err := inbox.ClaimGitWebhookDeliveries(context.Background(), inboxBatch, inboxLease, smallWebhookBody)
	if err != nil || len(batch) != len(repos) {
		t.Fatalf("claim => %d deliveries, %v", len(batch), err)
	}
	var held, peak atomic.Int64
	var wg sync.WaitGroup
	for _, d := range batch {
		if d.Body != nil || d.BodyBytes != size {
			t.Fatalf("claim of a %d-byte body carried %d bytes of it", d.BodyBytes, len(d.Body))
		}
		wg.Go(func() {
			release, ok := h.loadQueuedBody(context.Background(), &deliveryRecorder{}, &d)
			if !ok || len(d.Body) != size {
				t.Errorf("load => ok=%v, %d bytes", ok, len(d.Body))
				return
			}
			now := held.Add(size)
			for p := peak.Load(); now > p && !peak.CompareAndSwap(p, now); p = peak.Load() {
			}
			time.Sleep(50 * time.Millisecond)
			held.Add(-size)
			release()
		})
	}
	wg.Wait()
	if p := peak.Load(); p != 2*size {
		t.Fatalf("peak large bodies held = %d bytes, want two of %d within the 7 MiB budget", p, size)
	}

	inbox.expireLeases()
	if err := h.drainInbox(context.Background()); err != nil {
		t.Fatal(err)
	}
	for i, r := range repos {
		if got := getApp(t, cl, "svc-"+r).Spec.BuildCommit; got != sha(byte('a'+i)) {
			t.Errorf("svc-%s deployed %q, want its push", r, got)
		}
	}
	if n := len(inbox.pending()); n != 0 {
		t.Fatalf("pending after the drain = %d", n)
	}
	if !budgetFree(h) {
		t.Fatal("the worker kept budget")
	}
}

// A body the worker cannot make room for in time is a retry, not a loss.
func TestInboxRetriesALargeBodyWithNoRoom(t *testing.T) {
	const repo = "https://github.com/acme/app"
	h, cl, inbox, _ := inboxHook(t, repo)
	h.bodyBudgetBytes = 4 << 20
	body := paddedBody(t, appPushBody(t, sha('a')), 3<<20)
	if rec := postPushDelivery(t, h, "app-key", "push", "g-1", body); rec.Code != http.StatusAccepted {
		t.Fatalf("push => %d %s", rec.Code, rec.Body)
	}
	if !h.largeBodyBudget().TryAcquire(2 << 20) {
		t.Fatal("budget not free")
	}
	batch, err := inbox.ClaimGitWebhookDeliveries(context.Background(), 1, inboxLease, smallWebhookBody)
	if err != nil || len(batch) != 1 {
		t.Fatalf("claim => %v, %v", batch, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	rec := &deliveryRecorder{}
	if _, ok := h.loadQueuedBody(ctx, rec, &batch[0]); ok || rec.status() != http.StatusServiceUnavailable {
		t.Fatalf("load with no room => ok=%v %s, want a 503", ok, rec.outcome())
	}
	if err := h.settleQueued(context.Background(), batch[0], rec, false); err != nil {
		t.Fatal(err)
	}
	h.largeBodyBudget().Release(2 << 20)
	if p := inbox.pending(); len(p) != 1 || p[0].next.IsZero() || !strings.Contains(p[0].lastError, "no room") {
		t.Fatalf("pending = %+v, want one retry naming the budget", p)
	}
	inbox.makeDue()
	if err := h.drainInbox(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := getApp(t, cl, "api").Spec.BuildCommit; got != sha('a') {
		t.Fatalf("deployed %q after the retry, want the push", got)
	}
}
