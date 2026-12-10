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

package sandbox

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The operators' kill switch for public sandbox URLs (w22/m938, ADR104 D11,
// docs/runbooks/sandbox-port-abuse.md): a hold on one sandbox's URLs, or on
// every sandbox of a workspace, the way App.PlatformSuspended holds an App.
// The edge answers a held URL 503 with a plain sentence and ends its open
// requests within its 2 s recheck; the sandbox keeps running, and its own
// API, exec and files are untouched. Render has no tenant verb for this, so
// it lives only on bex-api's control-plane listener, behind BEX_CP_TOKEN.

// PortHoldPath is the verb on bex-api's cluster-internal :8091 listener.
const PortHoldPath = "/internal/sandbox-port-holds"

// PortHoldCaller is the caller the hold's audit rows name, as the other
// operator verbs' rows do.
const PortHoldCaller = "bex-operations"

// The verb's actions.
const (
	PortHoldActionHold    = "hold"
	PortHoldActionRelease = "release"
	PortHoldActionList    = "list"
)

// maxPortHoldReason bounds the reason an operator writes; it is a sentence
// for the next operator, not a report.
const maxPortHoldReason = 500

// portHoldWriteTimeout bounds one call: a few store reads and one write.
const portHoldWriteTimeout = 30 * time.Second

// PortHoldStore is the hold's storage.
type PortHoldStore interface {
	HoldSandboxPorts(ctx context.Context, workspaceID, sandboxID, reason string) (created bool, err error)
	ReleaseSandboxPortHold(ctx context.Context, workspaceID, sandboxID string) (released bool, err error)
	SandboxPortHolds(ctx context.Context, workspaceID string) ([]store.SandboxPortHold, error)
	SandboxWorkspaces(ctx context.Context, sandboxID string) ([]string, error)
}

// PortHoldRequest is one call. Sandbox alone names the sandbox's workspace
// through its record; Workspace alone holds every sandbox of it, those
// created later included; both must agree.
type PortHoldRequest struct {
	Action    string `json:"action"`
	Workspace string `json:"workspace,omitempty"`
	Sandbox   string `json:"sandbox,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// PortHoldResult is the workspace's holds after the call, and whether it
// changed one.
type PortHoldResult struct {
	Workspace string                  `json:"workspace"`
	Changed   bool                    `json:"changed"`
	Holds     []store.SandboxPortHold `json:"holds"`
}

// SetPortHold applies one request and records an audit row in the workspace
// for each hold placed or released.
func (s *Service) SetPortHold(ctx context.Context, holds PortHoldStore, req PortHoldRequest) (PortHoldResult, error) {
	if err := req.validate(); err != nil {
		return PortHoldResult{}, err
	}
	ws, err := portHoldWorkspace(ctx, holds, req)
	if err != nil {
		return PortHoldResult{}, err
	}
	res := PortHoldResult{Workspace: ws}
	target := ""
	if req.Sandbox != "" {
		target = core.SandboxTarget(req.Sandbox)
	}
	switch req.Action {
	case PortHoldActionHold:
		if res.Changed, err = holds.HoldSandboxPorts(ctx, ws, req.Sandbox, strings.TrimSpace(req.Reason)); err != nil {
			return PortHoldResult{}, err
		}
		if res.Changed {
			s.RecordWorkspaceSystemEffect(ctx, ws, core.AuditVerbHoldSandboxPorts, target, PortHoldCaller)
		}
	case PortHoldActionRelease:
		if res.Changed, err = holds.ReleaseSandboxPortHold(ctx, ws, req.Sandbox); err != nil {
			return PortHoldResult{}, err
		}
		if res.Changed {
			s.RecordWorkspaceSystemEffect(ctx, ws, core.AuditVerbReleaseSandboxPorts, target, PortHoldCaller)
		}
	}
	if res.Holds, err = holds.SandboxPortHolds(ctx, ws); err != nil {
		return PortHoldResult{}, err
	}
	return res, nil
}

func (req PortHoldRequest) validate() error {
	if !slices.Contains([]string{PortHoldActionHold, PortHoldActionRelease, PortHoldActionList}, req.Action) {
		return fmt.Errorf("%w: action is hold, release or list", core.ErrBadRequest)
	}
	if req.Workspace == "" && req.Sandbox == "" {
		return fmt.Errorf("%w: name a sandbox, a workspace or both", core.ErrBadRequest)
	}
	if req.Workspace != "" {
		if kind, ok := ids.KindOf(req.Workspace); !ok || kind != ids.Workspace {
			return fmt.Errorf("%w: %q is not a workspace id", core.ErrBadRequest, req.Workspace)
		}
	}
	if req.Sandbox != "" {
		if kind, ok := ids.KindOf(req.Sandbox); !ok || kind != ids.Sandbox {
			return fmt.Errorf("%w: %q is not a sandbox id", core.ErrBadRequest, req.Sandbox)
		}
	}
	reason := strings.TrimSpace(req.Reason)
	switch {
	case req.Action == PortHoldActionHold && reason == "":
		return fmt.Errorf("%w: a hold needs a reason", core.ErrBadRequest)
	case req.Action != PortHoldActionHold && reason != "":
		return fmt.Errorf("%w: only a hold takes a reason", core.ErrBadRequest)
	case utf8.RuneCountInString(reason) > maxPortHoldReason || !core.ValidText(reason):
		return fmt.Errorf("%w: the reason is at most %d characters of text", core.ErrBadRequest, maxPortHoldReason)
	}
	return nil
}

// portHoldWorkspace is the workspace the request acts in: the sandbox's own
// when it names one (refusing a workspace that disagrees), else the one named.
func portHoldWorkspace(ctx context.Context, holds PortHoldStore, req PortHoldRequest) (string, error) {
	if req.Sandbox == "" {
		return req.Workspace, nil
	}
	found, err := holds.SandboxWorkspaces(ctx, req.Sandbox)
	if err != nil {
		return "", err
	}
	switch {
	case len(found) == 0:
		return "", fmt.Errorf("%w: no sandbox %s", core.ErrNotFound, req.Sandbox)
	case req.Workspace != "" && !slices.Contains(found, req.Workspace):
		return "", fmt.Errorf("%w: sandbox %s is not in workspace %s", core.ErrBadRequest, req.Sandbox, req.Workspace)
	case req.Workspace != "":
		return req.Workspace, nil
	case len(found) > 1:
		return "", fmt.Errorf("%w: sandbox %s has records in %d workspaces; name the workspace", core.ErrConflict, req.Sandbox, len(found))
	}
	return found[0], nil
}

// PortHoldHandler serves POST PortHoldPath behind the control-plane bearer.
// holds nil answers 503: the verb needs the control-plane store.
func (s *Service) PortHoldHandler(holds PortHoldStore, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := []byte("Bearer " + token)
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			core.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		if holds == nil {
			core.WriteErr(w, fmt.Errorf("%w: sandbox port holds need the control-plane store", core.ErrUnavailable))
			return
		}
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(portHoldWriteTimeout))
		r.Body = http.MaxBytesReader(w, r.Body, 1<<14)
		req, err := core.DecodeBody[PortHoldRequest](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		res, err := s.SetPortHold(r.Context(), holds, req)
		if errors.Is(err, store.ErrNotFound) {
			err = fmt.Errorf("%w: no workspace %s", core.ErrNotFound, req.Workspace)
		}
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, res)
	})
}
