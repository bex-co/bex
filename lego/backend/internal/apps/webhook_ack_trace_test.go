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
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// lateBody is a request body whose bytes arrive after a wait, as production's
// did on the one delivery acknowledged in 25 s.
type lateBody struct {
	wait time.Duration
	r    io.Reader
}

func (b *lateBody) Read(p []byte) (int, error) {
	if b.wait > 0 {
		time.Sleep(b.wait)
		b.wait = 0
	}
	return b.r.Read(p)
}

// slowInbox is an inbox whose insert takes a while.
type slowInbox struct {
	*fakeInbox
	wait time.Duration
}

func (s *slowInbox) EnqueueGitWebhookDelivery(ctx context.Context, d store.GitWebhookDelivery) error {
	time.Sleep(s.wait)
	return s.fakeInbox.EnqueueGitWebhookDelivery(ctx, d)
}

// w3/m248: GitHub gives a delivery 10 s, and production acknowledged one in
// 25 s without saying where the time went. A verified delivery whose answer
// takes over a second names the step that held it: admission (the rate
// limiter, ahead of the handler), the body arriving, the inbox insert, or the
// work of a delivery answered in the request. A fast answer and an unverified
// request log nothing.
func TestSlowAcknowledgementNamesItsStep(t *testing.T) {
	const repo = "https://github.com/x/app"
	for _, tc := range []struct {
		name                 string
		admission, body, put time.Duration
		event, signedWith    string
		wantCode             int
		want                 []string
	}{
		{name: "late body", body: 3 * time.Second, event: "push", signedWith: "manual-key", wantCode: http.StatusAccepted,
			want: []string{"total=3s ctxErr=<nil> steps=[admission=0s body=3s verify=0s store=0s]"}},
		{name: "slow insert", put: 4 * time.Second, event: "push", signedWith: "manual-key", wantCode: http.StatusAccepted,
			want: []string{"total=4s ctxErr=<nil> steps=[admission=0s body=0s verify=0s store=4s]"}},
		{name: "slow admission", admission: 2 * time.Second, event: "push", signedWith: "manual-key", wantCode: http.StatusAccepted,
			want: []string{"total=2s ctxErr=<nil> steps=[admission=2s body=0s verify=0s store=0s]"}},
		{name: "answered in the request", body: 2 * time.Second, event: "ping", signedWith: "manual-key", wantCode: http.StatusOK,
			want: []string{"total=2s ctxErr=<nil> steps=[admission=0s body=2s verify=0s inline=0s]"}},
		{name: "fast", event: "push", signedWith: "manual-key", wantCode: http.StatusAccepted},
		{name: "unverified", body: 3 * time.Second, event: "push", signedWith: "not-the-key", wantCode: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var logged bytes.Buffer
				log.SetOutput(&logged)
				t.Cleanup(func() { log.SetOutput(os.Stderr) })

				svc, _ := newService(nil, autoDeployApp("api", repo))
				h := &GitWebhook{Svc: svc, Secret: "manual-key", GitHubSecret: "app-key", Replays: &fakeReplayGuard{}}
				inbox := &fakeInbox{}
				h.UseInbox(&slowInbox{fakeInbox: inbox, wait: tc.put})
				// The route as bex-api mounts it: the stamp, then whatever admits
				// the request, then the handler.
				route := StampDeliveryArrival(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					time.Sleep(tc.admission)
					h.ServeHTTP(w, r)
				}))

				body := pushBody(t, repo, "refs/heads/main")
				req := httptest.NewRequest("POST", "/v1/webhooks/git", &lateBody{wait: tc.body, r: bytes.NewReader(body)})
				req.Header.Set("X-Hub-Signature-256", sign(tc.signedWith, body))
				req.Header.Set("X-GitHub-Event", tc.event)
				req.Header.Set("X-GitHub-Delivery", "d-1")
				rec := httptest.NewRecorder()
				route.ServeHTTP(rec, req)

				if rec.Code != tc.wantCode {
					t.Fatalf("answer = %d %s, want %d", rec.Code, rec.Body, tc.wantCode)
				}
				out := logged.String()
				if len(tc.want) == 0 {
					if strings.Contains(out, "slow acknowledgement") {
						t.Fatalf("logged a slow acknowledgement: %q", out)
					}
					return
				}
				if n := strings.Count(out, "slow acknowledgement"); n != 1 {
					t.Fatalf("slow acknowledgement lines = %d, want 1: %q", n, out)
				}
				for _, want := range append(tc.want, "webhook: slow acknowledgement of "+tc.event+" delivery d-1 ("+strconv.Itoa(len(body))+" bytes) total=") {
					if !strings.Contains(out, want) {
						t.Errorf("log %q lacks %q", out, want)
					}
				}
			})
		})
	}
}

// Without the stamp (a handler mounted bare, as tests and store-less setups
// do) the trace starts at the handler and has no admission step.
func TestSlowAcknowledgementWithoutAnArrivalStamp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logged bytes.Buffer
		log.SetOutput(&logged)
		t.Cleanup(func() { log.SetOutput(os.Stderr) })

		h, _, _, _ := inboxHook(t, "https://github.com/x/app")
		body := pushBody(t, "https://github.com/x/app", "refs/heads/main")
		req := httptest.NewRequest("POST", "/v1/webhooks/git", &lateBody{wait: 2 * time.Second, r: bytes.NewReader(body)})
		req.Header.Set("X-Hub-Signature-256", sign("manual-key", body))
		req.Header.Set("X-GitHub-Event", "push")
		h.ServeHTTP(httptest.NewRecorder(), req)

		if out := logged.String(); !strings.Contains(out, "steps=[body=2s verify=0s store=0s]") {
			t.Fatalf("log %q lacks the steps without admission", out)
		}
	})
}
