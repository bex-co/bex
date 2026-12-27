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

package environments

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

func filterEnvironmentList(environments []EnvironmentView, u *url.URL) ([]EnvironmentView, error) {
	q := u.Query()
	created, err := core.QueryOrderedTimeWindow(q, "createdBefore", "createdAfter")
	if err != nil {
		return nil, err
	}
	updated, err := core.QueryOrderedTimeWindow(q, "updatedBefore", "updatedAfter")
	if err != nil {
		return nil, err
	}
	names := core.QueryList(q, "name")
	owners := core.QueryList(q, "ownerId")
	environmentIDs := core.QueryList(q, "environmentId")
	for i := range environmentIDs {
		environmentIDs[i] = ids.EnvironmentPublicID(environmentIDs[i])
	}
	return core.Filter(environments, func(e EnvironmentView) bool {
		return (len(names) == 0 || slices.Contains(names, e.Name)) &&
			(len(owners) == 0 || slices.Contains(owners, e.OwnerID)) &&
			(len(environmentIDs) == 0 || slices.Contains(environmentIDs, e.ID)) &&
			created.ContainsTime(e.CreatedAt) && updated.ContainsTime(e.UpdatedAt)
	}), nil
}

// rest.go is the environments REST fragment, mirroring internal/projects/
// rest.go's shape exactly: GET/POST /v1/environments, GET/PATCH/DELETE
// /v1/environments/{id}, PUT /v1/environments/{id}/service-links. Scoped by
// projectId (the project's own workspace scoping already gates authorization,
// so no separate ownerId param is needed here).

type renderEnvironment struct {
	ID                      string                  `json:"id"`
	ProjectID               string                  `json:"projectId"`
	Name                    string                  `json:"name"`
	ServiceIDs              []string                `json:"serviceIds"`
	DatabaseIDs             []string                `json:"databaseIds"`
	KeyValueIDs             []string                `json:"keyValueIds"`
	DatabasesIDs            []string                `json:"databasesIds"`
	RedisIDs                []string                `json:"redisIds"`
	EnvGroupIDs             []string                `json:"envGroupIds"`
	ProtectedStatus         string                  `json:"protectedStatus"`
	NetworkIsolationEnabled bool                    `json:"networkIsolationEnabled"`
	IPAllowList             []core.IPAllowListEntry `json:"ipAllowList"`
	// IPAllowListProxiedDomains is a bex extension (w1/m171, no Render
	// counterpart): member custom domains where the allowlist sees
	// Cloudflare's edge, not the client. Omitted when there are none.
	IPAllowListProxiedDomains []string `json:"ipAllowListProxiedDomains,omitempty"`
}

type environmentWithCursor struct {
	Environment renderEnvironment `json:"environment"`
	Cursor      string            `json:"cursor"`
}

func toRenderEnvironment(e EnvironmentView) renderEnvironment {
	allowList := e.IPAllowList
	if allowList == nil {
		allowList = []core.IPAllowListEntry{}
	}
	empty := func(in []string) []string {
		if in == nil {
			return []string{}
		}
		return in
	}
	return renderEnvironment{
		ID:                        e.ID,
		ProjectID:                 e.ProjectID,
		Name:                      e.Name,
		ServiceIDs:                empty(e.ServiceIDs),
		DatabaseIDs:               empty(e.DatabaseIDs),
		KeyValueIDs:               empty(e.KeyValueIDs),
		DatabasesIDs:              empty(e.DatabaseIDs),
		RedisIDs:                  empty(e.KeyValueIDs),
		EnvGroupIDs:               empty(e.EnvGroupIDs),
		ProtectedStatus:           e.ProtectedStatus,
		NetworkIsolationEnabled:   e.NetworkIsolationEnabled,
		IPAllowList:               allowList,
		IPAllowListProxiedDomains: e.IPAllowListProxiedDomains,
	}
}

// maxListProjectIDs bounds how many distinct projectId values one environment
// list request may fan out into — each value runs a full list + enrichment
// pass, and the multi-value form is a REST-only convenience (Render's own API
// and the GraphQL/MCP surfaces take exactly one), so a generous small cap is
// enough (codex-security round 12, finding 5).
const maxListProjectIDs = 20

// RegisterREST mounts the environment CRUD endpoints.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/environments", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		// After the time filters, the owners it cannot find are 404 `not
		// found: owners <ids>`, before the projects are read or asked for
		// (read live 2026-12-25, w6/421).
		if _, err := filterEnvironmentList(nil, r.URL); err != nil {
			return nil, err
		}
		if _, _, err := core.FindOwners(r.Context(), core.OwnersNotFound, core.ListedValues(q, "ownerId"), func(ctx context.Context, owner string) error {
			_, err := s.authorizeWorkspaceEnvironmentsList(ctx, owner)
			return err
		}); err != nil {
			return nil, err
		}
		// Then Render asks for a project, a blank piece dropped, and lists
		// the ones it finds, refusing a request that names none it can find
		// (read live 2026-12-25, w6/422). A project that exists nowhere and
		// one the caller cannot see read alike, so the answer is no
		// existence oracle.
		projectIDs := core.QueryList(q, "projectId")
		if len(projectIDs) == 0 {
			return nil, core.BadRequestSentence("at least one projectID is required")
		}
		// Deduplicate (repeat query keys multiply the identical list run) and
		// refuse past the fan-out cap before the first list runs.
		seen := make(map[string]bool, len(projectIDs))
		distinct := make([]string, 0, len(projectIDs))
		for _, id := range projectIDs {
			if !seen[id] {
				seen[id] = true
				distinct = append(distinct, id)
			}
		}
		if len(distinct) > maxListProjectIDs {
			return nil, fmt.Errorf("%w: at most %d distinct projectId values per list", core.ErrBadRequest, maxListProjectIDs)
		}
		var environments []EnvironmentView
		found := false
		for _, projectID := range distinct {
			es, err := s.List(r.Context(), projectID)
			if core.CannotFind(err) {
				continue
			}
			if err != nil {
				return nil, err
			}
			found = true
			environments = append(environments, es...)
		}
		if !found {
			return nil, core.BadRequestSentence("no projects found with the provided projectIDs")
		}
		environments, err := filterEnvironmentList(environments, r.URL)
		if err != nil {
			return nil, err
		}
		out := make([]environmentWithCursor, 0, len(environments))
		for _, e := range environments {
			out = append(out, environmentWithCursor{Environment: toRenderEnvironment(e), Cursor: e.ID})
		}
		// Render's list schema is [{environment, cursor}], not a flat array.
		// The official CLI unwraps the environment member and otherwise decodes
		// every flat object as an all-zero Environment.
		after, limit := core.ZeroEveryRow.PageParams(q)
		after = ids.EnvironmentPublicID(after)
		out = core.Page(out, after, limit, func(e environmentWithCursor) string { return e.Cursor })
		if out == nil {
			out = []environmentWithCursor{}
		}
		return out, nil
	}))

	// POST /v1/environments takes Render's full create body (w4/017): name +
	// projectId plus the optional ACL triple — protectedStatus,
	// networkIsolationEnabled, and ipAllowList as Render's
	// [{cidrBlock, description}] objects (both fields persist, w4/m24). The
	// ACL is validated BEFORE the create so a bad CIDR is a clean 400, never
	// an orphaned environment, then applied through the same SetACL verb the
	// bex-native /acl route uses.
	mux.HandleFunc("POST /v1/environments", core.HandleMapped(http.StatusCreated, func(r *http.Request) (EnvironmentView, error) {
		req, err := core.DecodeBody[CreateEnvironmentRequest](r)
		if err != nil {
			return EnvironmentView{}, err
		}
		return s.CreateWithACL(r.Context(), req)
	}, toRenderEnvironment))

	mux.HandleFunc("GET /v1/environments/{id}", core.HandleMapped(http.StatusOK, func(r *http.Request) (EnvironmentView, error) {
		return s.Get(r.Context(), r.PathValue("id"))
	}, toRenderEnvironment))

	// PATCH /v1/environments/{id} takes Render's full update body (w4/017):
	// every field optional, absent fields untouched — name renames; the ACL
	// fields merge into the current triple and flow through the core Update
	// verb (w4/m30), which owns the merge + pre-migration default exactly
	// once (environments/service.go) so REST/GraphQL/MCP cannot drift.
	// ipAllowList arrives as Render's [{cidrBlock, description}] objects (both
	// fields persist, w4/m24). Pointer fields distinguish "absent" from a zero
	// value — networkIsolationEnabled:false must be appliable.
	mux.HandleFunc("PATCH /v1/environments/{id}", core.HandleMapped(http.StatusOK, func(r *http.Request) (EnvironmentView, error) {
		req, err := core.DecodeBody[struct {
			Name                    *string                  `json:"name"`
			ProtectedStatus         *string                  `json:"protectedStatus"`
			NetworkIsolationEnabled *bool                    `json:"networkIsolationEnabled"`
			IPAllowList             *[]core.IPAllowListEntry `json:"ipAllowList"`
		}](r)
		if err != nil {
			return EnvironmentView{}, err
		}
		return s.Update(r.Context(), r.PathValue("id"), EnvironmentPatch{
			Name:                    req.Name,
			ProtectedStatus:         req.ProtectedStatus,
			NetworkIsolationEnabled: req.NetworkIsolationEnabled,
			IPAllowList:             req.IPAllowList,
		})
	}, toRenderEnvironment))

	// Render requires an empty environment to delete it and answers 409
	// otherwise (w8/188); the dashboard and GraphQL keep the confirmed
	// cascading delete through s.Delete (w6/m290).
	mux.HandleFunc("DELETE /v1/environments/{id}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteIfEmpty(r.Context(), r.PathValue("id"))
	}))

	// Render's membership routes: add resources by id (201 Created, round 9), remove them by id.
	mux.HandleFunc("POST /v1/environments/{id}/resources", core.HandleMapped(http.StatusCreated, func(r *http.Request) (EnvironmentView, error) {
		req, err := core.DecodeBody[struct {
			ResourceIDs []string `json:"resourceIds"`
		}](r)
		if err != nil {
			return EnvironmentView{}, err
		}
		return s.ChangeResources(r.Context(), r.PathValue("id"), req.ResourceIDs, true)
	}, toRenderEnvironment))
	// The id may also be one of the listed resources' own, as Render's
	// Terraform provider sends it to move a resource (w22/083).
	mux.HandleFunc("DELETE /v1/environments/{id}/resources", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		ctx := core.WithAuditVerb(r.Context(), "environments.ChangeResources")
		return s.removeResources(ctx, r.PathValue("id"), core.QueryList(r.URL.Query(), "resourceIds"))
	}))

	// The four link routes replace an environment's full membership list for
	// one resource kind; an absent array clears it. Legacy service names remain
	// accepted on service-links during the stable-id transition; databaseIds
	// and keyValueIds are CR names (w6/m20, mirroring projects' database-links).
	mux.HandleFunc("PUT /v1/environments/{id}/service-links", core.HandleLinks[core.ServiceLinks](s.SetServices, toRenderEnvironment))
	mux.HandleFunc("PUT /v1/environments/{id}/database-links", core.HandleLinks[core.DatabaseLinks](s.SetDatabases, toRenderEnvironment))
	mux.HandleFunc("PUT /v1/environments/{id}/keyvalue-links", core.HandleLinks[core.KeyValueLinks](s.SetKeyValues, toRenderEnvironment))
	mux.HandleFunc("PUT /v1/environments/{id}/env-group-links", core.HandleLinks[core.EnvGroupLinks](s.SetEnvGroups, toRenderEnvironment))

	// PATCH /v1/environments/{id}/acl replaces the full protected-environment
	// ACL triple (w6/m19: protectedStatus/networkIsolationEnabled/ipAllowList
	// — Render parity, see SetACL's doc comment for why it's full-replace).
	// Body: {"protectedStatus": "protected"|"unprotected",
	// "networkIsolationEnabled": bool, "ipAllowList": [...]}, where entries
	// are Render-shaped {cidrBlock, description} objects.
	mux.HandleFunc("PATCH /v1/environments/{id}/acl", core.HandleMapped(http.StatusOK, func(r *http.Request) (EnvironmentView, error) {
		req, err := core.DecodeBody[struct {
			ProtectedStatus         string                  `json:"protectedStatus"`
			NetworkIsolationEnabled bool                    `json:"networkIsolationEnabled"`
			IPAllowList             []core.IPAllowListEntry `json:"ipAllowList"`
		}](r)
		if err != nil {
			return EnvironmentView{}, err
		}
		return s.SetACL(r.Context(), r.PathValue("id"), req.ProtectedStatus, req.NetworkIsolationEnabled, req.IPAllowList)
	}, toRenderEnvironment))
}
