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

package members

import (
	"context"
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest.go is the members REST fragment (bex extension — Render manages members
// only via its dashboard GraphQL; naming follows Render's kebab-case nouns,
// scoped under the workspace they belong to).

// RegisterREST mounts the member + invite endpoints under a workspace.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.Handle("POST /v1/invites/preview", invitePreviewHandler(s.PreviewInvite))

	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/members", func(w http.ResponseWriter, r *http.Request) {
		ms, err := s.List(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, ms)
	})
	// Invite one email (201 and the invite) or several: `emails` answers 200
	// with Render's inviteUsersToTeam result, the addresses invited and each
	// one refused with its code (w10/m1105). An `email` beside `emails` is
	// one more address.
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/members", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Email  string   `json:"email"`
			Emails []string `json:"emails"`
			Role   string   `json:"role"`
		}
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteBadRequestBody(w, err)
			return
		}
		if req.Emails != nil {
			if req.Email != "" {
				req.Emails = append([]string{req.Email}, req.Emails...)
			}
			res, err := s.InviteMany(r.Context(), r.PathValue("workspaceId"), req.Emails, req.Role)
			if err != nil {
				core.WriteErr(w, err)
				return
			}
			core.WriteJSON(w, http.StatusOK, res)
			return
		}
		inv, err := s.Invite(r.Context(), r.PathValue("workspaceId"), req.Email, req.Role)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, inv)
	})
	mux.HandleFunc("PATCH /v1/workspaces/{workspaceId}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Role string `json:"role"`
		}
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteBadRequestBody(w, err)
			return
		}
		m, err := s.ChangeRole(r.Context(), r.PathValue("workspaceId"), r.PathValue("userId"), req.Role)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, m)
	})
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Remove(r.Context(), r.PathValue("workspaceId"), r.PathValue("userId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// Leave the workspace yourself (w5/m102). A bex extension, like
	// POST /v1/invites/accept — Render manages members only through its
	// dashboard GraphQL, so there is no Render REST shape to mirror. The literal
	// "me" path segment is the point: this route cannot name another subject,
	// which is what separates it from the admin DELETE above.
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/members/me", func(w http.ResponseWriter, r *http.Request) {
		if err := s.LeaveWorkspace(r.Context(), r.PathValue("workspaceId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/invites", func(w http.ResponseWriter, r *http.Request) {
		invs, err := s.ListInvites(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, invs)
	})
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/invites/{inviteId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.RevokeInvite(r.Context(), r.PathValue("workspaceId"), r.PathValue("inviteId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// Seat usage — Render's owner.usage.users {used, limit} as a REST read
	// (w1/m33); limit 0 means unlimited (the paid plans). assignableRoles is
	// the plan's roles an invite or a role change may give (w10/m1107).
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/seat-usage", func(w http.ResponseWriter, r *http.Request) {
		u, err := s.SeatUsage(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, u)
	})
	// Resend a pending invite (w1/m33): fresh email, refreshed expiry, same id;
	// the token rotates (w1/041) so the new mail's link supersedes the original.
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/invites/{inviteId}/resend", func(w http.ResponseWriter, r *http.Request) {
		inv, err := s.ResendInvite(r.Context(), r.PathValue("workspaceId"), r.PathValue("inviteId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, inv)
	})
	// The caller's own effective permissions in a workspace (w9/m84, bex
	// extension) — ownerId query param optional (absent => the caller's default
	// workspace). The dashboard reads this to disable controls the server would
	// refuse; a non-member gets the same 403 as any workspace-scoped read.
	// fresh=true bypasses the positive-check cache (ADR087 recovery probe).
	mux.HandleFunc("GET /v1/viewer/capabilities", func(w http.ResponseWriter, r *http.Request) {
		caps, err := s.Capabilities(r.Context(), r.URL.Query().Get("ownerId"), r.URL.Query().Get("fresh") == "true")
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, caps)
	})
	// The caller's own pending workspace invites (w10/m1104): Render's
	// user.teamInvites, what its invite dialog reads after sign-in. Bex
	// extension, like the accept route below.
	mux.HandleFunc("GET /v1/viewer/invites", func(w http.ResponseWriter, r *http.Request) {
		invs, err := s.ListReceivedInvites(r.Context())
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		core.WriteJSON(w, http.StatusOK, invs)
	})
	// Accept an invite for the authenticated caller (w1/m33), named by the
	// emailed token or by its id from the caller's pending invites
	// (w10/m1104). Not workspace-scoped: the invite names the workspace; the
	// caller may not (yet) be a member of it. Only the invited email may
	// accept: another account is a 403 INVITE_EMAIL_MISMATCH by token and a
	// 404 INVITE_INVALID by id.
	mux.HandleFunc("POST /v1/invites/accept", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Token    string `json:"token"`
			InviteID string `json:"inviteId"`
		}
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteBadRequestBody(w, err)
			return
		}
		acc, err := s.AcceptInvite(r.Context(), InviteRef{Token: req.Token, ID: req.InviteID})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, acc)
	})
}

// SignedOutInvitePreviewHandler answers POST /v1/invites/preview for a
// request that presents no credential (w10/m1207): the api server mounts it
// outside the auth gate, behind the client-address limiter, and sends a
// request with a credential to RegisterREST's route instead.
func (s *Service) SignedOutInvitePreviewHandler() http.Handler {
	return invitePreviewHandler(s.PreviewInviteSignedOut)
}

// invitePreviewHandler reads the token from the body only, so it never sits
// in a URL or an access log, and answers uncached: the preview is a bearer's.
func invitePreviewHandler[T any](preview func(context.Context, string) (T, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Token string `json:"token"`
		}
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteBadRequestBody(w, err)
			return
		}
		view, err := preview(r.Context(), req.Token)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		core.WriteJSON(w, http.StatusOK, view)
	})
}
