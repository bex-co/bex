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

package projects

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
)

// rest.go is the projects REST fragment (bex extension matching Render's project
// API shape: GET/POST /v1/projects, GET/PATCH/DELETE /v1/projects/{id},
// PUT /v1/projects/{id}/service-links).

type renderOwner struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Type  string `json:"type"`
}

type renderProject struct {
	ID             string       `json:"id"`
	Name           string       `json:"name"`
	Owner          *renderOwner `json:"owner,omitempty"`
	EnvironmentIDs []string     `json:"environmentIds"`
	CreatedAt      time.Time    `json:"createdAt"`
	UpdatedAt      time.Time    `json:"updatedAt"`
}

type renderProjectWithCursor struct {
	Project renderProject `json:"project"`
	Cursor  string        `json:"cursor"`
}

func ownerToRender(owner resourcemeta.Owner) *renderOwner {
	// Same omission contract as apps/postgres/keyvalue: unavailable or
	// invisible owners are omitted entirely — never an id-as-name placeholder
	// (resourcemeta.OwnerResolver docs; w4/m109).
	if !owner.Available() {
		return nil
	}
	return &renderOwner{ID: owner.ID, Name: owner.Name, Email: owner.Email, Type: owner.Type}
}

func toRenderProject(p ProjectView, environmentIDs []string, owner resourcemeta.Owner) renderProject {
	if environmentIDs == nil {
		environmentIDs = []string{}
	}
	updated := p.UpdatedAt
	if updated.IsZero() {
		updated = p.CreatedAt
	}
	return renderProject{
		ID:             p.ID,
		Name:           p.Name,
		Owner:          ownerToRender(owner),
		EnvironmentIDs: environmentIDs,
		CreatedAt:      p.CreatedAt,
		UpdatedAt:      updated,
	}
}

func (s *Service) renderProject(ctx context.Context, p ProjectView) (renderProject, error) {
	owners := resourcemeta.ResolveOwners(ctx, s.Owners, []string{p.OwnerID})
	return toRenderProject(p, p.EnvironmentIDs, owners[p.OwnerID]), nil
}

// renderProjects enriches a page through one owner batch lookup (at most one
// ResolveResourceOwners call per request), matching apps/postgres/keyvalue, and
// one read of the page's environments (w5/146).
func (s *Service) renderProjects(ctx context.Context, ps []ProjectView) ([]renderProject, error) {
	ownerIDs := make([]string, 0, len(ps))
	for _, p := range ps {
		ownerIDs = append(ownerIDs, p.OwnerID)
	}
	owners := resourcemeta.ResolveOwners(ctx, s.Owners, ownerIDs)
	environmentIDs, err := s.environmentIDsByProject(ctx, ps)
	if err != nil {
		return nil, err
	}
	out := make([]renderProject, 0, len(ps))
	for _, p := range ps {
		out = append(out, toRenderProject(p, environmentIDs[p.ID], owners[p.OwnerID]))
	}
	return out, nil
}

// RegisterREST mounts the project CRUD endpoints. Every handler that returns a
// project funnels its result through renderProject so the wire shape is Render's
// `project` object (id, name, owner, environmentIds, createdAt, updatedAt) — one
// shape per resource, whichever verb produced it (w6/m126). The read paths
// always did this; the five write paths (POST, PATCH, and the three link PUTs)
// used to emit the internal ProjectView instead, which is the defect this
// milestone closes.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/projects", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		// ownerId is optional, as in Render's spec (w4/475): omitted, the list
		// spans every workspace the caller belongs to, as Render's does — the
		// pinned CLI resolves --project/--environment names through it (w8/m149).
		// Render's project shape carries no membership, so the page is filtered
		// and rendered from bare rows without reading any (w5/155). The owners
		// it cannot find, a blank one included, are 404 `not found: owners
		// <ids>` (read live 2026-12-25, w6/421).
		// The time filters are judged first, as Render's list judges them.
		created, err := core.QueryOrderedTimeWindow(q, "createdBefore", "createdAfter")
		if err != nil {
			return nil, err
		}
		updated, err := core.QueryOrderedTimeWindow(q, "updatedBefore", "updatedAfter")
		if err != nil {
			return nil, err
		}
		ps, err := core.ListForCaller(r.Context(), s.Base, core.OwnersNotFoundBlankToo, core.ListedValues(q, "ownerId"), func(ctx context.Context, owner string) ([]ProjectView, error) {
			_, ps, err := s.listBare(ctx, owner)
			return ps, err
		})
		if err != nil {
			return nil, err
		}
		// A blank name is one no project holds, so a name sent with blank
		// pieces alone lists none (read live 2026-12-25, w6/414).
		names, none := core.QueryList(q, "name"), core.QueryListNamesNothing(q, "name")
		ps = core.Filter(ps, func(p ProjectView) bool {
			return !none && (len(names) == 0 || slices.Contains(names, p.Name)) &&
				created.ContainsTime(p.CreatedAt) && updated.ContainsTime(p.UpdatedAt)
		})
		after, limit := core.ZeroEveryRow.PageParams(q)
		ps = core.StablePage(ps, after, limit, true, func(p ProjectView) string { return p.ID })
		rendered, err := s.renderProjects(r.Context(), ps)
		if err != nil {
			return nil, err
		}
		out := make([]renderProjectWithCursor, 0, len(ps))
		for i, p := range ps {
			out = append(out, renderProjectWithCursor{Project: rendered[i], Cursor: p.ID})
		}
		return out, nil
	}))

	mux.HandleFunc("POST /v1/projects", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		var req struct {
			Name         string             `json:"name"`
			OwnerID      string             `json:"ownerId"`
			Environments []EnvironmentInput `json:"environments"`
		}
		if err := core.DecodeJSON(r, &req); err != nil {
			if strings.HasPrefix(err.Error(), "request body contains unknown field ") {
				return nil, fmt.Errorf("%w: %s", core.ErrBadRequest, err)
			}
			return nil, fmt.Errorf("%w: invalid request body", core.ErrBadRequest)
		}
		// Authorize before judging name/ownerId presence: an unauthorized
		// caller reads the authz refusal, never the fields' 400.
		if err := s.authorizeCreateWithEnvironments(r.Context(), req.OwnerID, req.Environments); err != nil {
			return nil, err
		}
		if strings.TrimSpace(req.Name) == "" || req.OwnerID == "" {
			return nil, fmt.Errorf("%w: name and ownerId are required", core.ErrBadRequest)
		}
		p, err := s.CreateWithEnvironments(r.Context(), req.OwnerID, strings.TrimSpace(req.Name), req.Environments)
		if err != nil {
			return nil, err
		}
		return s.renderProject(r.Context(), p)
	}))

	mux.HandleFunc("GET /v1/projects/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		p, err := s.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return s.renderProject(r.Context(), p)
	}))

	mux.HandleFunc("PATCH /v1/projects/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[struct {
			// Render's projectPATCHInput requires nothing: an omitted name is
			// no change, as update_project reads it (w2/120).
			Name *string `json:"name"`
		}](r)
		if err != nil {
			return nil, err
		}
		// Authorize before judging the name: an unauthorized caller reads
		// the authz refusal, never the blank-name 400.
		if err := s.authorizeRenameProject(r.Context(), r.PathValue("id")); err != nil {
			return nil, err
		}
		if req.Name == nil {
			// The unchanged project, in Render's shape like every other
			// answer of this route (the bare view had no owner, w2/125).
			p, err := s.Get(r.Context(), r.PathValue("id"))
			if err != nil {
				return nil, err
			}
			return s.renderProject(r.Context(), p)
		}
		if strings.TrimSpace(*req.Name) == "" {
			return nil, fmt.Errorf("%w: name: must not be blank", core.ErrBadRequest)
		}
		p, err := s.Rename(r.Context(), r.PathValue("id"), strings.TrimSpace(*req.Name))
		if err != nil {
			return nil, err
		}
		return s.renderProject(r.Context(), p)
	}))

	// Render requires every environment of a project to be empty and answers
	// 409 otherwise (w8/188); the dashboard and GraphQL keep the confirmed
	// cascading delete through s.Delete (w6/m290).
	mux.HandleFunc("DELETE /v1/projects/{id}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteIfEmpty(r.Context(), r.PathValue("id"))
	}))

	// The three link routes replace a project's full membership list for one
	// resource kind; an absent array clears it. Legacy service names remain
	// accepted on service-links during the stable-id transition, and
	// databaseIds/keyValueIds are immutable CR names (w1/m31 extension). Each
	// projects its result through renderProject (via HandleLinksMapped, whose
	// ctx+error view the plain HandleLinks cannot express) so the reply is the
	// same Render shape a read returns (w6/m126).
	mux.HandleFunc("PUT /v1/projects/{id}/service-links", core.HandleLinksMapped[core.ServiceLinks](s.SetServices, s.renderProject))
	mux.HandleFunc("PUT /v1/projects/{id}/database-links", core.HandleLinksMapped[core.DatabaseLinks](s.SetDatabases, s.renderProject))
	mux.HandleFunc("PUT /v1/projects/{id}/keyvalue-links", core.HandleLinksMapped[core.KeyValueLinks](s.SetKeyValues, s.renderProject))
}
