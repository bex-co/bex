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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
)

// transport-failure fixtures: the reset reads a dropped keep-alive connection
// produces (w32/m446). They live here, with the gate tests that assert what
// the 503 names, rather than with the tenancy package's own fault tests.
var (
	errStoreReset = errors.New("read tcp 10.244.0.9:41552->10.96.0.20:5432: read: connection reset by peer")
	errFGAReset   = errors.New(`Post "http://openfga.auth.svc:8080/stores/s/check": read: connection reset by peer`)
)

// auth_onboarding_fault_test.go pins what the auth gate does with a failure it
// cannot serve through (w32/m446): the caller gets a 503 that names the cause
// class, the log gets the cause with the edge's request id, and neither gets
// the credential or the person's email.

const faultRequestID = "303516bf-4995-4cb9"

type failingOnboard struct{ err error }

func (o failingOnboard) EnsureTenant(context.Context, string, string) (string, error) {
	return "", o.err
}

// captureLog sends the standard logger to a buffer for the rest of the test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })
	return &buf
}

func decodeErrBody(t *testing.T, w *httptest.ResponseRecorder) (id, message string) {
	t.Helper()
	var body struct{ ID, Message string }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is not the error envelope: %v", w.Body.String(), err)
	}
	return body.ID, body.Message
}

func TestGateNamesAndLogsAnOnboardingFault(t *testing.T) {
	logged := captureLog(t)
	cause := tenancy.StepFailed(tenancy.StepOwnerRead, tenancy.DepStore, errStoreReset)
	s := &Server{HydraAdminURL: fakeHydraURL(t), KratosURL: fakeKratos(t).URL, Onboard: failingOnboard{cause}}
	w := serveGate(t, s, func(r *http.Request) {
		withSession(r)
		r.Header.Set("Rndr-Id", faultRequestID)
	})

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body %s", w.Code, w.Body.String())
	}
	id, message := decodeErrBody(t, w)
	if id != "unavailable" || message != "tenant onboarding unavailable: personal workspace lookup failed (workspace store)" {
		t.Errorf("body id %q message %q, want the step and its dependency", id, message)
	}
	if strings.Contains(w.Body.String(), "10.96.0.20") {
		t.Errorf("the 503 body carries the cause's own text: %s", w.Body.String())
	}
	line := logged.String()
	for _, want := range []string{"tenant onboarding unavailable", `rndr-id="` + faultRequestID + `"`, "GET /v1/services", "credential=session", "personal workspace lookup failed", "connection reset by peer"} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q lacks %q", line, want)
		}
	}
	for _, secret := range []string{"live-session", "ada@example.com", "Ada@Example.com"} {
		if strings.Contains(line, secret) {
			t.Errorf("log carries %q: %s", secret, line)
		}
	}
}

// A coded refusal keeps its own answer and is not logged as an outage.
func TestGateWritesACodedOnboardingRefusalAsIs(t *testing.T) {
	logged := captureLog(t)
	s := &Server{HydraAdminURL: fakeHydraURL(t), KratosURL: fakeKratos(t).URL, Onboard: failingOnboard{core.NewAccountDeletionPendingError()}}
	w := serveGate(t, s, withSession)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "ACCOUNT_DELETION_PENDING") {
		t.Fatalf("status %d body %s, want 409 ACCOUNT_DELETION_PENDING", w.Code, w.Body.String())
	}
	if strings.Contains(logged.String(), "unavailable") {
		t.Errorf("a coded refusal was logged as an outage: %s", logged.String())
	}
}

func TestGateLogsAnAuthUpstreamFault(t *testing.T) {
	logged := captureLog(t)
	// A Hydra that is gone: every introspection fails at the transport.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gone := "http://" + listener.Addr().String()
	_ = listener.Close()

	w := serveGate(t, &Server{HydraAdminURL: gone}, func(r *http.Request) {
		withBearer(r)
		r.Header.Set("Rndr-Id", faultRequestID)
	})
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body %s", w.Code, w.Body.String())
	}
	if _, message := decodeErrBody(t, w); message != "auth upstream unavailable" {
		t.Errorf("message = %q", message)
	}
	line := logged.String()
	for _, want := range []string{"auth upstream unavailable", `rndr-id="` + faultRequestID + `"`, "credential=bearer", "/admin/oauth2/introspect"} {
		if !strings.Contains(line, want) {
			t.Errorf("log %q lacks %q", line, want)
		}
	}
	if strings.Contains(line, testToken) {
		t.Errorf("log carries the bearer: %s", line)
	}
}

// An introspection that lands on a keep-alive connection Hydra's side already
// dropped is resent on a fresh one: the caller is served, not answered 503
// auth upstream unavailable (w32/m446; production's remaining 503s on
// 2026-11-17 were each one failed introspection).
func TestIntrospectionSurvivesAResetReusedConnection(t *testing.T) {
	var calls atomic.Int32
	hydra := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/admin/oauth2/introspect" {
			http.NotFound(w, r)
			return
		}
		if calls.Add(1) == 2 {
			// The second introspection rides the connection the first kept
			// alive; drop it with a RST, as a peer that timed it out.
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			_ = conn.(*net.TCPConn).SetLinger(0)
			_ = conn.Close()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"active":true,"sub":"client-1","client_id":"client-1"}`))
	}))
	t.Cleanup(hydra.Close)
	gate, err := (&Server{HydraAdminURL: hydra.URL}).newAuthGate()
	if err != nil {
		t.Fatal(err)
	}
	for i, token := range []string{"token-1", "token-2"} { // distinct, so neither is cached
		w := serveWith(gate, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
		if w.Code != http.StatusOK {
			t.Fatalf("request %d = %d %s, want 200", i+1, w.Code, w.Body.String())
		}
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("introspections = %d, want 3 (one reset, resent once)", got)
	}
}

// t005: an onboarding fault reaches every surface the same way. The gate sits
// in front of REST, GraphQL and MCP alike and answers before any of them, so
// each gets the same 503 and the same Render-shaped error body; a dashboard
// (Kratos session) and a CLI (human OAuth token) caller get the same answer.
func TestOnboardingFaultIsOneAnswerOnEverySurface(t *testing.T) {
	_ = captureLog(t)
	base := &core.Base{Client: fakeClient(), Namespace: "default"}
	srv := NewServer(base, Deps{Onboard: failingOnboard{tenancy.StepFailed(tenancy.StepGrant, tenancy.DepAuthz, errFGAReset)}})
	srv.HydraAdminURL, srv.KratosURL = fakeHumanHydra(t).URL, fakeKratos(t).URL
	srv.OAuthPlatformClients = []string{"platform-cli"}
	h := buildHandler(t, srv)

	const want = "tenant onboarding unavailable: workspace admin grant failed (authorization service)"
	for credential, header := range map[string][2]string{
		"session": {"Cookie", "ory_kratos_session=live"},
		"bearer":  {"Authorization", "Bearer " + testToken},
	} {
		calls := map[string]*httptest.ResponseRecorder{
			"REST":    request(h, http.MethodGet, "/v1/services", "", map[string]string{header[0]: header[1]}),
			"GraphQL": request(h, http.MethodPost, "/graphql", `{"query":"{ services { name } }"}`, map[string]string{header[0]: header[1], "Content-Type": "application/json"}),
			"MCP": request(h, http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"list_services","arguments":{}}}`,
				map[string]string{header[0]: header[1], "Content-Type": "application/json", "Accept": "application/json, text/event-stream"}),
		}
		var first string
		for surface, w := range calls {
			if w.Code != http.StatusServiceUnavailable {
				t.Errorf("%s %s = %d %s, want 503", credential, surface, w.Code, w.Body.String())
				continue
			}
			if id, message := decodeErrBody(t, w); id != "unavailable" || message != want {
				t.Errorf("%s %s body id %q message %q, want %q", credential, surface, id, message, want)
			}
			if first == "" {
				first = w.Body.String()
			} else if w.Body.String() != first {
				t.Errorf("%s %s body %s differs from %s", credential, surface, w.Body.String(), first)
			}
		}
	}
}

// onboardFunc is an onboarding a test scripts.
type onboardFunc func(ctx context.Context) error

func (f onboardFunc) EnsureTenant(ctx context.Context, _, _ string) (string, error) {
	return "tea-1", f(ctx)
}

// revocationsFunc is a revocation store whose read a test scripts.
type revocationsFunc func(ctx context.Context) error

func (revocationsFunc) BumpOAuthRevocation(context.Context, string, string) error { return nil }

func (f revocationsFunc) OAuthRevokedAt(ctx context.Context, _, _ string) (time.Time, bool, error) {
	return time.Time{}, false, f(ctx)
}

// w37/100: a caller that left while the gate still checked who it was, or
// onboarded it, was logged as a fault of Ory's or the store's and counted as a
// 503, which BexApiOriginHighErrorRate reads: 16 times in a day on production,
// all log streams a browser opened and closed. It is not logged and is counted
// under 499, on every surface. A dependency that fails after the caller left,
// and a cancellation under a caller that still waits, are still logged 503s.
func TestACallerThatLeavesTheGateIsNoFault(t *testing.T) {
	logged := captureLog(t)
	// The gate's dependencies call these, and each case sets what they do.
	var onSession func()
	var onRevocations, onOnboard func(ctx context.Context) error
	kratos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		onSession()
		_, _ = w.Write([]byte(`{"identity":{"id":"identity-1","traits":{"email":"ada@example.com"}}}`))
	}))
	t.Cleanup(kratos.Close)

	reg := prometheus.NewRegistry()
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{
		Onboard: onboardFunc(func(ctx context.Context) error {
			return tenancy.StepFailed(tenancy.StepTombstone, tenancy.DepStore, onOnboard(ctx))
		}),
	})
	srv.HydraAdminURL, srv.KratosURL = fakeHumanHydra(t).URL, kratos.URL
	srv.OAuthPlatformClients = []string{"platform-cli"}
	srv.OAuthRevocations = revocationsFunc(func(ctx context.Context) error { return onRevocations(ctx) })
	srv.OriginMetrics = NewOriginMetrics(reg)
	h := srv.OriginMetrics.Middleware(buildHandler(t, srv))

	var leave context.CancelFunc
	// A store read ends with its context, as pgx's does.
	read := func(ctx context.Context) error { return ctx.Err() }
	leaveThenRead := func(ctx context.Context) error {
		leave()
		return read(ctx)
	}
	session, bearer := [2]string{"Cookie", "ory_kratos_session=live"}, [2]string{"Authorization", "Bearer " + testToken}
	type surfaceCall struct{ surface, method, path, body string }
	graphQL := surfaceCall{surfaceGraphQL, http.MethodPost, "/graphql", `{"query":"{ services { name } }"}`}
	calls := []surfaceCall{
		{surfaceREST, http.MethodGet, "/v1/logs/subscribe", ""},
		graphQL,
		{surfaceMCP, http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":7,"method":"tools/list"}`},
	}
	count := func(surface string, status int) float64 {
		labels := map[string]string{"surface": surface, "status": strconv.Itoa(status)}
		if !hasSample(gatherSamples(t, reg), "bex_api_http_requests_total", labels) {
			return 0
		}
		return counterValue(t, reg, "bex_api_http_requests_total", labels)
	}
	reset := func() {
		leave = func() {}
		onSession, onRevocations, onOnboard = func() {}, read, read
		logged.Reset()
	}
	send := func(ctx context.Context, call surfaceCall, credential [2]string) int {
		r := httptest.NewRequestWithContext(ctx, call.method, call.path, strings.NewReader(call.body))
		r.Header.Set(credential[0], credential[1])
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	// The gate holds the bearer's introspection from here on, so a request that
	// carries it asks the revocation store first.
	reset()
	send(context.Background(), graphQL, bearer)

	for _, c := range []struct {
		name       string
		credential [2]string
		set        func()
		want       int
		line       string // the line a 503 leaves
	}{
		{"leaves during the session check", session, func() { onSession = func() { leave() } }, core.StatusClientClosedRequest, ""},
		{"leaves during the revocation check", bearer, func() { onRevocations = leaveThenRead }, core.StatusClientClosedRequest, ""},
		{"leaves during onboarding", session, func() { onOnboard = leaveThenRead }, core.StatusClientClosedRequest, ""},
		{"leaves, then the revocation store fails", bearer,
			func() { onRevocations = func(context.Context) error { leave(); return errStoreReset } },
			http.StatusServiceUnavailable, "auth: auth upstream unavailable"},
		{"leaves, then onboarding fails", session,
			func() { onOnboard = func(context.Context) error { leave(); return errStoreReset } },
			http.StatusServiceUnavailable, "auth: tenant onboarding unavailable"},
		{"waits while the revocation check is canceled", bearer,
			func() { onRevocations = func(context.Context) error { return context.Canceled } },
			http.StatusServiceUnavailable, "auth: auth upstream unavailable"},
		{"waits while onboarding is canceled", session,
			func() { onOnboard = func(context.Context) error { return context.Canceled } },
			http.StatusServiceUnavailable, "auth: tenant onboarding unavailable"},
	} {
		for _, call := range calls {
			t.Run(c.name+"/"+call.surface, func(t *testing.T) {
				reset()
				var ctx context.Context
				ctx, leave = context.WithCancel(context.Background())
				defer leave()
				c.set()
				hangUps, faults := count(call.surface, core.StatusClientClosedRequest), count(call.surface, http.StatusServiceUnavailable)
				if got := send(ctx, call, c.credential); got != c.want {
					t.Errorf("answered %d, want %d", got, c.want)
				}
				if c.line == "" && logged.Len() != 0 {
					t.Errorf("logged:\n%s", logged)
				}
				if !strings.Contains(logged.String(), c.line) {
					t.Errorf("logged %q, want %q", logged, c.line)
				}
				if c.want == core.StatusClientClosedRequest {
					hangUps++
				} else {
					faults++
				}
				if got := count(call.surface, core.StatusClientClosedRequest); got != hangUps {
					t.Errorf("%v 499s counted, want %v", got, hangUps)
				}
				if got := count(call.surface, http.StatusServiceUnavailable); got != faults {
					t.Errorf("%v 503s counted, want %v", got, faults)
				}
			})
		}
	}
}
