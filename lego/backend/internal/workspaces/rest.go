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

package workspaces

import (
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// RegisterREST mounts Render's read-only /v1/owners surface
// (docs/render-artifacts/owners-api.md, w6/m2): list, retrieve (with the
// own-→default-workspace quirk), and members, plus the member mutations and
// bex's billing email extension. Workspace creation, rename and delete stay
// dashboard GraphQL (w6/m1): Render's REST exposes none.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	// GET /v1/users — Render's "who am I" endpoint (components.schemas.user):
	// the CLI's `render whoami` and any client resolving its own identity.
	mux.HandleFunc("GET /v1/users", func(w http.ResponseWriter, r *http.Request) {
		u, err := s.CurrentUser(r.Context())
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderUser(u))
	})
	mux.HandleFunc("GET /v1/owners", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		owners, err := s.ListOwners(r.Context(), OwnerFilter{Names: core.ListedValues(q, "name"), Emails: core.ListedValues(q, "email")})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// Render's cursor pagination (docs/render-artifacts/owners-api.md): each
		// item's cursor is its workspace id; `cursor`/`limit` page the result.
		after, limit := core.ZeroEveryRow.PageParams(q)
		page := core.Page(owners, after, limit, func(o OwnerView) string { return o.ID })
		core.WriteJSON(w, http.StatusOK, toOwnerList(page)) // [{owner, cursor}, ...]
	})
	mux.HandleFunc("GET /v1/owners/{ownerId}", func(w http.ResponseWriter, r *http.Request) {
		ws, err := s.GetWorkspace(r.Context(), r.PathValue("ownerId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// Render's owner carries the workspace's inbound IP rules (w9/m388).
		filled, err := s.withIPAllowLists(r.Context(), []WorkspaceView{ws})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderOwner(OwnerView{WorkspaceView: filled[0], Email: s.workspaceEmails(r.Context(), []string{ws.ID})[ws.ID]}))
	})
	mux.HandleFunc("GET /v1/owners/{ownerId}/members", func(w http.ResponseWriter, r *http.Request) {
		members, err := s.ListMembers(r.Context(), r.PathValue("ownerId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderTeamMembers(members)) // bare array, no cursor
	})
	mux.HandleFunc("PATCH /v1/owners/{ownerId}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
		req, err := core.DecodeBody[struct {
			Role string `json:"role"`
		}](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		m, err := s.UpdateMember(r.Context(), r.PathValue("ownerId"), r.PathValue("userId"), req.Role)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderTeamMember(m))
	})
	mux.HandleFunc("DELETE /v1/owners/{ownerId}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.RemoveMember(r.Context(), r.PathValue("ownerId"), r.PathValue("userId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// The workspace's billing email (w6/m627), a bex extension beside the
	// billing readiness read: GET for Admin, Developer and Billing, PUT for
	// Admin and Billing on Pro and higher (PLAN_FEATURE_REQUIRED on Hobby).
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/billing/email", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.BillingEmail(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, v)
	})
	mux.HandleFunc("PUT /v1/workspaces/{workspaceId}/billing/email", func(w http.ResponseWriter, r *http.Request) {
		req, err := core.DecodeBody[struct {
			Email string `json:"email"`
		}](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		v, err := s.SetBillingEmail(r.Context(), r.PathValue("workspaceId"), req.Email)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, v)
	})
	// GET /v1/owners/{ownerId}/limits — bex extension (w7/m9): resource caps
	// (services/postgres/keyValues used vs. limit, 0 = unlimited). Authorizes
	// can_view on the workspace, same as GET /v1/owners/{ownerId}.
	mux.HandleFunc("GET /v1/owners/{ownerId}/limits", func(w http.ResponseWriter, r *http.Request) {
		limits, err := s.ResourceLimits(r.Context(), r.PathValue("ownerId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, limits)
	})
}
