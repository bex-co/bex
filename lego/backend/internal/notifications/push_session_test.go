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

package notifications

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// fakeKratosSessions is Kratos's admin session read, answering as stock
// v26.2.0 does. A session it has no entry for is a 404.
type fakeKratosSessions struct {
	mu       sync.Mutex
	sessions map[string]kratosSession
	down     bool
	asked    []string
	// hold, when set, keeps every answer back until it is closed.
	hold chan struct{}
}

type kratosSession struct {
	active    bool
	expiresAt time.Time
}

func (k *fakeKratosSessions) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if k.hold != nil {
		<-k.hold
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	id := strings.TrimPrefix(r.URL.Path, "/admin/sessions/")
	k.asked = append(k.asked, id)
	if k.down {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	session, ok := k.sessions[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	fmt.Fprintf(w, `{"id":%q,"active":%t,"expires_at":%q}`, id, session.active, session.expiresAt.Format(time.RFC3339Nano))
}

func (k *fakeKratosSessions) set(id string, session kratosSession) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.sessions[id] = session
}

func (k *fakeKratosSessions) takeAsked() []string {
	k.mu.Lock()
	defer k.mu.Unlock()
	asked := k.asked
	k.asked = nil
	return asked
}

// pushSessionBench is a worker with a browser registered under "sess-1", a
// phone of the same person, and a clock.
type pushSessionBench struct {
	*testing.T
	now    time.Time
	kratos *fakeKratosSessions
	queue  *fakePushWorkerStore
	sender *fakePushSender
	worker *PushWorker
}

func newPushSessionBench(t *testing.T) *pushSessionBench {
	b := &pushSessionBench{
		T: t, now: time.Date(2026, time.December, 24, 12, 0, 0, 0, time.UTC),
		kratos: &fakeKratosSessions{sessions: map[string]kratosSession{}},
		queue:  newFakePushWorkerStore(), sender: &fakePushSender{},
	}
	server := httptest.NewServer(b.kratos)
	t.Cleanup(server.Close)
	b.queue.destinations = []store.ActivePushSubscription{
		{
			TenantID: "tea-one", Subject: "alice", Role: "developer", DeviceID: "browser",
			Provider: "webpush", Platform: "web", Token: "https://push.example/endpoint",
		},
		{
			TenantID: "tea-one", Subject: "alice", Role: "developer", DeviceID: "phone",
			Provider: "expo", Platform: "ios", Token: "token",
		},
	}
	b.queue.sessions["browser"] = store.WebPushSession{ID: "sess-1", ExpiresAt: time.Unix(0, 0)}
	b.worker = &PushWorker{
		Store: b.queue, Sender: b.sender, Clock: func() time.Time { return b.now },
		Sessions: workspaces.NewKratosIdentities(server.URL),
	}
	return b
}

// alert queues one event for devices.
func (b *pushSessionBench) alert(source string, devices ...string) {
	n := validWorkerNotification(b.now)
	n.SourceEventKey = source
	for _, device := range devices {
		b.queue.deliveries[pushDeliveryKey(n.TenantID, n.Subject, device, source)] =
			&fakePushQueueDelivery{notification: n, deviceID: device}
	}
}

// sent runs the worker once and returns the platforms it sent to.
func (b *pushSessionBench) sent() ([]string, error) {
	before := len(b.sender.snapshot())
	err := b.worker.RunOnce(context.Background())
	var platforms []string
	for _, message := range b.sender.snapshot()[before:] {
		platforms = append(platforms, message.Platform)
		if message.Data.SessionID != "" {
			b.Errorf("a message to %s carries session %q", message.Platform, message.Data.SessionID)
		}
	}
	slices.Sort(platforms)
	return platforms, err
}

func (b *pushSessionBench) browserRegistered() bool {
	return slices.ContainsFunc(b.queue.destinations, func(d store.ActivePushSubscription) bool {
		return d.DeviceID == "browser"
	})
}

// A browser's alerts end with its session when the session was revoked, and
// only then.
func TestPushWorkerBrowserAlertsFollowItsSession(t *testing.T) {
	const live, over = time.Hour, -time.Hour
	for _, tc := range []struct {
		name string
		// active and expiresIn are Kratos's session; it has none when expiresIn
		// is 0. known is the expiry it gave before, 0 when it was never asked.
		active           bool
		expiresIn, known time.Duration
		wantRegistered   bool
		// wantAsked is whether the next alert asks Kratos again.
		wantAsked bool
	}{
		{"active", true, live, 0, true, true},
		{"revoked", false, live, 0, false, false},
		{"revoked, its expiry already known", false, live, live, false, false},
		{"expired", false, over, 0, true, false},
		{"expired since it was last asked", false, over, over, true, false},
		{"deleted while it was live", false, 0, live, false, false},
		{"deleted after it expired", false, 0, over, true, false},
		{"deleted, its expiry never known", false, 0, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newPushSessionBench(t)
			if tc.known != 0 {
				b.queue.sessions["browser"] = store.WebPushSession{ID: "sess-1", ExpiresAt: b.now.Add(tc.known)}
			}
			if tc.expiresIn != 0 {
				b.kratos.set("sess-1", kratosSession{active: tc.active, expiresAt: b.now.Add(tc.expiresIn)})
			}
			want := []string{"ios"}
			if tc.wantRegistered {
				want = []string{"ios", "web"}
			}
			b.alert("dep-1:ended", "browser", "phone")
			if got, err := b.sent(); err != nil || !slices.Equal(got, want) {
				t.Fatalf("sent to %v, %v, want %v", got, err, want)
			}
			if got := b.browserRegistered(); got != tc.wantRegistered {
				t.Errorf("the browser is registered = %v, want %v", got, tc.wantRegistered)
			}

			b.kratos.takeAsked()
			b.now = b.now.Add(time.Second)
			b.alert("dep-2:ended", "browser")
			if _, err := b.sent(); err != nil {
				t.Fatal(err)
			}
			if asked := len(b.kratos.takeAsked()) > 0; asked != tc.wantAsked {
				t.Errorf("Kratos was asked again = %v, want %v", asked, tc.wantAsked)
			}
		})
	}
}

// While Kratos cannot say, a browser is sent nothing and stays registered, and
// its alert waits without using up an attempt. Phones do not wait.
func TestPushWorkerBrowserAlertWaitsForKratos(t *testing.T) {
	b := newPushSessionBench(t)
	b.kratos.set("sess-1", kratosSession{active: true, expiresAt: b.now.Add(time.Hour)})
	b.kratos.down = true
	b.alert("dep-1:ended", "browser", "phone")
	got, err := b.sent()
	if err == nil || strings.Contains(err.Error(), "sess-1") {
		t.Errorf("error = %v, want one that does not name the session", err)
	}
	if !slices.Equal(got, []string{"ios"}) || !b.browserRegistered() {
		t.Fatalf("sent to %v, registered = %v, want the phone only and the browser kept", got, b.browserRegistered())
	}

	b.kratos.down = false
	b.now = b.now.Add(time.Second)
	if got, err := b.sent(); err != nil || len(got) != 0 {
		t.Errorf("sent to %v, %v before the wait was over", got, err)
	}
	b.now = b.now.Add(pushSessionRetryDelay)
	if got, err := b.sent(); err != nil || !slices.Equal(got, []string{"web"}) {
		t.Fatalf("sent to %v, %v once Kratos answered, want the browser", got, err)
	}
	if attempts := b.queue.deliveries[pushDeliveryKey("tea-one", "alice", "browser", "dep-1:ended")].attemptCount; attempts != 1 {
		t.Errorf("attempts = %d, want the one that was sent", attempts)
	}
}

// A batch of deliveries asks Kratos once per session, and no more once it
// failed to answer.
func TestPushWorkerAsksKratosOncePerBatch(t *testing.T) {
	b := newPushSessionBench(t)
	b.worker.lastSessionPass = b.now // no pass beside the batch
	b.queue.destinations = append(b.queue.destinations, store.ActivePushSubscription{
		TenantID: "tea-one", Subject: "alice", Role: "developer", DeviceID: "browser-other",
		Provider: "webpush", Platform: "web", Token: "https://push.example/other",
	})
	b.queue.sessions["browser-other"] = store.WebPushSession{ID: "sess-2", ExpiresAt: time.Unix(0, 0)}
	for _, id := range []string{"sess-1", "sess-2"} {
		b.kratos.set(id, kratosSession{active: true, expiresAt: b.now.Add(time.Hour)})
	}
	for _, source := range []string{"dep-1:ended", "dep-2:ended", "dep-3:ended"} {
		b.alert(source, "browser", "browser-other")
	}

	b.kratos.down = true
	if got, err := b.sent(); err == nil || len(got) != 0 {
		t.Errorf("sent to %v, %v while Kratos fails", got, err)
	}
	if asked := b.kratos.takeAsked(); len(asked) != 1 {
		t.Errorf("Kratos was asked %d times while it fails, want 1", len(asked))
	}

	b.kratos.down = false
	b.now = b.now.Add(pushSessionRetryDelay)
	b.worker.lastSessionPass = b.now
	if got, err := b.sent(); err != nil || len(got) != 6 {
		t.Errorf("sent %d messages, %v, want 6", len(got), err)
	}
	asked := b.kratos.takeAsked()
	slices.Sort(asked)
	if !slices.Equal(asked, []string{"sess-1", "sess-2"}) {
		t.Errorf("Kratos was asked about %v, want each session once", asked)
	}
}

// A phone's alert goes out while Kratos is still answering for the browsers,
// whose deliveries are claimed first here and would fill the send slots.
func TestPushWorkerPhonesDoNotWaitForKratos(t *testing.T) {
	b := newPushSessionBench(t)
	b.kratos.hold = make(chan struct{})
	answer := sync.OnceFunc(func() { close(b.kratos.hold) })
	t.Cleanup(answer) // the server closes only once it has answered
	b.kratos.set("sess-1", kratosSession{active: true, expiresAt: b.now.Add(time.Hour)})
	devices := []string{"browser", "phone"}
	for i := range pushSendConcurrency {
		b.alert(fmt.Sprintf("dep-%d:ended", i), devices...)
	}
	done := make(chan error)
	go func() { done <- b.worker.RunOnce(context.Background()) }()
	deadline := time.After(pushSessionAskTimeout)
	for len(b.sender.snapshot()) < pushSendConcurrency {
		select {
		case <-deadline:
			t.Fatalf("%d phone alerts sent while Kratos was answering, want %d", len(b.sender.snapshot()), pushSendConcurrency)
		case <-time.After(5 * time.Millisecond):
		}
	}
	answer()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := len(b.sender.snapshot()); got != 2*pushSendConcurrency {
		t.Errorf("sent %d messages, want %d", got, 2*pushSendConcurrency)
	}
}

// Kratos is asked about browser sessions only: not about a phone, nor a browser
// that registered under none, nor where its admin API is not configured.
func TestPushWorkerAsksKratosOnlyAboutBrowserSessions(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*pushSessionBench)
		want  []string
	}{
		{"a phone", func(b *pushSessionBench) { b.queue.destinations = b.queue.destinations[1:] }, []string{"ios"}},
		{"a browser with no session", func(b *pushSessionBench) { delete(b.queue.sessions, "browser") }, []string{"ios", "web"}},
		{"no admin API", func(b *pushSessionBench) { b.worker.Sessions = nil }, []string{"ios", "web"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newPushSessionBench(t)
			tc.setup(b)
			b.alert("dep-1:ended", "browser", "phone")
			if got, err := b.sent(); err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("sent to %v, %v, want %v", got, err, tc.want)
			}
			if asked := b.kratos.takeAsked(); len(asked) != 0 {
				t.Errorf("Kratos was asked about %v", asked)
			}
		})
	}
}

// A session that was revoked while its browser had nothing to receive looks
// expired once its expiry passes, so the worker asks before then.
func TestPushWorkerSettlesIdleBrowserSessions(t *testing.T) {
	b := newPushSessionBench(t)
	expiresAt := b.now.Add(time.Hour)
	b.kratos.set("sess-1", kratosSession{active: true, expiresAt: expiresAt})
	if _, err := b.sent(); err != nil || !b.browserRegistered() {
		t.Fatalf("registered = %v, %v, want an active session kept", b.browserRegistered(), err)
	}

	b.kratos.set("sess-1", kratosSession{active: false, expiresAt: expiresAt})
	for b.now.Before(expiresAt) && b.browserRegistered() {
		b.now = b.now.Add(pushSessionPassInterval)
		if _, err := b.sent(); err != nil {
			t.Fatal(err)
		}
	}
	b.now = expiresAt.Add(time.Hour)
	b.alert("dep-1:ended", "browser")
	if got, err := b.sent(); err != nil || len(got) != 0 {
		t.Errorf("sent to %v, %v after the revoked session's expiry, want none", got, err)
	}
}

// The pass is bounded: a session once per ask interval, so many sessions once
// per pass, and one question while Kratos fails.
func TestPushWorkerBoundsTheSessionPass(t *testing.T) {
	b := newPushSessionBench(t)
	b.queue.destinations = nil
	for i := range pushSessionPassBatch + 10 {
		browser := fmt.Sprintf("browser-%d", i)
		b.queue.destinations = append(b.queue.destinations, store.ActivePushSubscription{
			TenantID: "tea-one", Subject: "alice", Role: "developer", DeviceID: browser,
			Provider: "webpush", Platform: "web", Token: "https://push.example/" + browser,
		})
		b.queue.sessions[browser] = store.WebPushSession{ID: "sess-" + browser, ExpiresAt: time.Unix(0, 0)}
		b.kratos.set("sess-"+browser, kratosSession{active: true, expiresAt: b.now.Add(24 * time.Hour)})
	}
	asked := func(after time.Duration) int {
		t.Helper()
		b.now = b.now.Add(after)
		if _, err := b.sent(); err != nil && !b.kratos.down {
			t.Fatal(err)
		}
		return len(b.kratos.takeAsked())
	}
	for _, step := range []struct {
		name  string
		after time.Duration
		want  int
	}{
		{"the first pass", 0, pushSessionPassBatch},
		{"a tick later", pushDefaultPollInterval, 0},
		{"the next pass", pushSessionPassInterval, 10},
		{"the pass after it", pushSessionPassInterval, 0},
		{"an ask interval later", pushSessionAskInterval, pushSessionPassBatch},
	} {
		if got := asked(step.after); got != step.want {
			t.Errorf("%s asked Kratos about %d sessions, want %d", step.name, got, step.want)
		}
	}
	b.kratos.down = true
	if got := asked(pushSessionAskInterval); got != 1 {
		t.Errorf("a pass while Kratos fails asked %d times, want 1", got)
	}
}
