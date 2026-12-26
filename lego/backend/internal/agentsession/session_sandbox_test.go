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

package agentsession

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

func TestSessionSandboxAnswersWhetherItIsClosing(t *testing.T) {
	session := ids.New(ids.AgentSession)
	handler := &SessionSandboxHandler{Secret: []byte("exec-secret"), Nonce: &fakeNonceClaimer{},
		Closing: func(_ context.Context, sessionID, sandboxID string) (bool, error) {
			if sessionID != session {
				t.Errorf("asked about %s, want %s", sessionID, session)
			}
			return sandboxID == "os-closing", nil
		}}
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := &SessionSandboxClient{URL: srv.URL, Secret: []byte("exec-secret")}
	for sandbox, want := range map[string]bool{"os-closing": true, "os-up": false} {
		if closing, err := client.Closing(context.Background(), session, sandbox); err != nil || closing != want {
			t.Errorf("Closing(%s) = %t, %v; want %t", sandbox, closing, err, want)
		}
	}
}

// Whatever is not an answer is an error, never "not closing": the caller
// decides what to do without one.
func TestSessionSandboxWithoutAnAnswerIsAnError(t *testing.T) {
	session := ids.New(ids.AgentSession)
	closing := func(context.Context, string, string) (bool, error) { return true, nil }
	answer := func(body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	}
	verb := func(h SessionSandboxHandler) http.Handler {
		h.Secret, h.Nonce = []byte("exec-secret"), &fakeNonceClaimer{}
		return &h
	}
	for name, tc := range map[string]struct {
		handler          http.Handler
		session, sandbox string
	}{
		"an older bex-api":      {http.NotFoundHandler(), session, "os-1"},
		"not wired":             {verb(SessionSandboxHandler{}), session, "os-1"},
		"the store is down":     {verb(SessionSandboxHandler{Closing: func(context.Context, string, string) (bool, error) { return true, errors.New("postgres down") }}), session, "os-1"},
		"not a session id":      {verb(SessionSandboxHandler{Closing: closing}), "srv-1", "os-1"},
		"no sandbox":            {verb(SessionSandboxHandler{Closing: closing}), session, ""},
		"another session's":     {answer(`{"sessionId":"ags-other","sandboxId":"os-1","closing":true}`), session, "os-1"},
		"another sandbox's":     {answer(`{"sessionId":"` + session + `","sandboxId":"os-2","closing":true}`), session, "os-1"},
		"a body with no answer": {answer(`{}`), session, "os-1"},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			client := &SessionSandboxClient{URL: srv.URL, Secret: []byte("exec-secret")}
			if got, err := client.Closing(context.Background(), tc.session, tc.sandbox); err == nil {
				t.Fatalf("Closing = %t with no error, want one", got)
			}
		})
	}
}
