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
	"net/http"
	"time"
)

// InternalSessionSandboxPath is the gateway's "is the sandbox this finished
// session names closing" question (ADR054 D9). A session names its sandbox
// until the close that ended it is recorded, and only the runtime knows
// meanwhile: a sandbox whose disk is being saved keeps its Pod, frozen, which
// still reads Running. The gateway reaches no runtime, so it asks before it
// opens a login or a Terminal, and bex-api answers by the rule resume uses.
// The answer starts nothing: a login into a closing sandbox goes on to
// InternalSessionWakePath, as the key's owner. Like InternalKeyGrantPath it
// lives only on bex-api's cluster-internal :8091 listener, under the same
// sandbox-exec HMAC and single-use nonce.
const InternalSessionSandboxPath = "/v1/agent-session-sandbox"

// SessionSandboxRequest names the session and the sandbox the gateway read on
// it.
type SessionSandboxRequest struct {
	SessionID string `json:"sessionId"`
	SandboxID string `json:"sandboxId"`
	Nonce     string `json:"nonce"`
}

// SessionSandboxResponse is the answer: Closing is a sandbox nothing can open
// any more, or one the session no longer names.
type SessionSandboxResponse struct {
	SessionID string `json:"sessionId"`
	SandboxID string `json:"sandboxId"`
	Closing   bool   `json:"closing"`
}

// SessionSandboxHandler serves InternalSessionSandboxPath
// (agentsessions.Service.SessionSandboxHandler). A nil Closing answers 503.
type SessionSandboxHandler struct {
	Secret  []byte
	Closing func(ctx context.Context, sessionID, sandboxID string) (bool, error)
	Nonce   NonceClaimer
}

func (h *SessionSandboxHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var answer func(context.Context, SessionSandboxRequest) (SessionSandboxResponse, error)
	if h.Closing != nil {
		answer = h.answer
	}
	serveSignedMint(w, r, h.Secret, sessionSandboxKind, time.Now(), h.Nonce, func(req SessionSandboxRequest) string { return req.Nonce }, answer)
}

func (h *SessionSandboxHandler) answer(ctx context.Context, req SessionSandboxRequest) (SessionSandboxResponse, error) {
	if !isSessionID(req.SessionID) || req.SandboxID == "" {
		return SessionSandboxResponse{}, ErrInvalidRequest
	}
	closing, err := h.Closing(ctx, req.SessionID, req.SandboxID)
	if err != nil {
		return SessionSandboxResponse{}, err
	}
	return SessionSandboxResponse{SessionID: req.SessionID, SandboxID: req.SandboxID, Closing: closing}, nil
}

// SessionSandboxClient is the gateway's caller for the verb.
type SessionSandboxClient struct {
	URL    string
	Secret []byte
	HTTP   *http.Client
}

// Closing reports whether the sandbox sessionID was read naming is closing.
// Any error means there was no answer: a transport failure, a non-200 such as
// an older bex-api's 404, a malformed or mismatched body.
func (c *SessionSandboxClient) Closing(ctx context.Context, sessionID, sandboxID string) (bool, error) {
	req := SessionSandboxRequest{SessionID: sessionID, SandboxID: sandboxID, Nonce: newNonce()}
	out, err := postSignedVerb(ctx, c.URL, c.Secret, sessionSandboxKind, time.Now(), c.HTTP, req, func(out SessionSandboxResponse) bool {
		return out.SessionID == sessionID && out.SandboxID == sandboxID
	})
	return out.Closing, err
}
