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
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Upstream model failures (w9/m1195). The gateway relays a provider's 5xx or
// 429 for the agent's own retry and reports it here, so that when the agent
// gives up, bex-api can check the sandbox's word for why the turn failed.
// A report never ends a session.

// InternalModelUpstreamFailurePath is the :8091 verb of the report, a sibling
// of InternalModelAuthFailurePath with the same gateway-only HMAC.
const InternalModelUpstreamFailurePath = InternalModelMintPath + "/upstream-failure"

// UpstreamModelFailure reports whether a provider's status is one the agent
// retries and a session can fail for: a 429 or any 5xx.
func UpstreamModelFailure(status int) bool {
	return status == http.StatusTooManyRequests || (status >= 500 && status <= 599)
}

// ModelUpstreamFailureReport is one failed provider exchange of a session.
type ModelUpstreamFailureReport struct {
	SessionID string `json:"sessionId"`
	Workspace string `json:"workspace"`
	PodName   string `json:"podName"`
	PodUID    string `json:"podUid"`
	Status    int    `json:"status"`
	Nonce     string `json:"nonce,omitempty"`
}

// ModelUpstreamFailureResponse acknowledges a report.
type ModelUpstreamFailureResponse struct {
	Acknowledged bool `json:"acknowledged"`
}

// ModelUpstreamFailureStore is the store surface the verb needs;
// *store.PGStore satisfies it.
type ModelUpstreamFailureStore interface {
	GetAgentSession(context.Context, string) (store.AgentSession, error)
	RecordAgentSessionModelFailure(ctx context.Context, sessionID string, turn, status int) error
}

// ModelUpstreamFailureRecorder records a provider failure on the session's
// current turn. Like ModelAuthFailer it admits only the session's current
// sandbox, so no other sandbox can vouch for a session's failure.
type ModelUpstreamFailureRecorder struct {
	Store ModelUpstreamFailureStore
}

func (r *ModelUpstreamFailureRecorder) Record(ctx context.Context, rep ModelUpstreamFailureReport) (ModelUpstreamFailureResponse, error) {
	if rep.SessionID == "" || rep.Workspace == "" || rep.PodName == "" || rep.PodUID == "" || !UpstreamModelFailure(rep.Status) {
		return ModelUpstreamFailureResponse{}, fmt.Errorf("%w: malformed upstream failure report", ErrInvalidRequest)
	}
	session, err := r.Store.GetAgentSession(ctx, rep.SessionID)
	if errors.Is(err, store.ErrNotFound) {
		return ModelUpstreamFailureResponse{}, ErrForbidden
	}
	if err != nil {
		return ModelUpstreamFailureResponse{}, err
	}
	if !CurrentSandboxCaller(session, rep.Workspace, rep.PodName, rep.PodUID) {
		return ModelUpstreamFailureResponse{}, ErrForbidden
	}
	if err := r.Store.RecordAgentSessionModelFailure(ctx, session.ID, session.Turns, rep.Status); err != nil {
		return ModelUpstreamFailureResponse{}, err
	}
	return ModelUpstreamFailureResponse{Acknowledged: true}, nil
}

// ModelUpstreamFailureHandler authenticates the gateway→bex-api report. Same
// signed envelope, nonce guard and :8091-only mount as ModelHandler.
type ModelUpstreamFailureHandler struct {
	Secret   []byte
	Recorder *ModelUpstreamFailureRecorder
	Nonce    NonceClaimer
}

func (h *ModelUpstreamFailureHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	serveSignedMint(w, r, h.Secret, modelUpstreamFailureKind, time.Now(), h.Nonce, func(rep ModelUpstreamFailureReport) string { return rep.Nonce }, h.Recorder.Record)
}

// ReportUpstreamFailure tells bex-api the provider answered one of the
// session's exchanges with status.
func (c *ModelClient) ReportUpstreamFailure(ctx context.Context, req ModelMintRequest, status int) error {
	url := strings.TrimRight(c.URL, "/") + "/upstream-failure"
	_, err := postSignedVerb(ctx, url, c.Secret, modelUpstreamFailureKind, c.now(), c.HTTP, ModelUpstreamFailureReport{
		SessionID: req.SessionID, Workspace: req.Workspace, PodName: req.PodName, PodUID: req.PodUID,
		Status: status, Nonce: newNonce(),
	}, func(out ModelUpstreamFailureResponse) bool { return out.Acknowledged })
	return err
}
