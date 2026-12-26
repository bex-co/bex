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

package envgroups

import (
	"cmp"
	"context"
	"net/http"
	"net/url"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func envGroupListFilter(u *url.URL) (EnvGroupListFilter, error) {
	q := u.Query()
	filter := EnvGroupListFilter{
		Names: core.QueryList(q, "name"), OwnerIDs: core.QueryList(q, "ownerId"),
		EnvironmentIDs: core.QueryList(q, "environmentId"),
	}
	created, err := core.QueryTimeWindow(q, "createdBefore", "createdAfter")
	if err != nil {
		return EnvGroupListFilter{}, err
	}
	updated, err := core.QueryTimeWindow(q, "updatedBefore", "updatedAfter")
	if err != nil {
		return EnvGroupListFilter{}, err
	}
	filter.CreatedBefore, filter.CreatedAfter = created.Before, created.After
	filter.UpdatedBefore, filter.UpdatedAfter = updated.Before, updated.After
	return filter, nil
}

// envGroupWithCursor is Render's list envelope. Render's endpoint OpenAPI
// currently misdeclares the live response as []envGroupMeta, but its official
// pagination contract and live API return the cursor beside the resource.
type envGroupWithCursor struct {
	EnvGroup renderEnvGroup `json:"envGroup"`
	Cursor   string         `json:"cursor"`
}

// renderEnvGroupMeta is Render's envGroupMeta: the list item without
// envVars or secretFiles (w4/396).
type renderEnvGroupMeta struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	OwnerID       string        `json:"ownerId,omitempty"`
	EnvironmentID string        `json:"environmentId,omitempty"`
	CreatedAt     string        `json:"createdAt,omitempty"`
	UpdatedAt     string        `json:"updatedAt,omitempty"`
	ServiceLinks  []serviceLink `json:"serviceLinks"`
	// PendingServiceIDs is a create-with-services answer's, as on
	// EnvGroupView: a write answering this shape keeps it (w36/m921), and a
	// read never has it.
	PendingServiceIDs []string `json:"pendingServiceIds,omitempty"`
}

type metaGroupWithCursor struct {
	EnvGroup renderEnvGroupMeta `json:"envGroup"`
	Cursor   string             `json:"cursor"`
}

func envGroupMetaList(groups []renderEnvGroup) []metaGroupWithCursor {
	out := make([]metaGroupWithCursor, 0, len(groups))
	for _, group := range groups {
		out = append(out, metaGroupWithCursor{EnvGroup: envGroupMeta(group), Cursor: group.ID})
	}
	return out
}

// envGroupMeta is group without its envVars and secretFiles.
func envGroupMeta(group renderEnvGroup) renderEnvGroupMeta {
	links := group.ServiceLinks
	if links == nil {
		links = []serviceLink{}
	}
	return renderEnvGroupMeta{
		ID: group.ID, Name: group.Name, OwnerID: group.OwnerID,
		EnvironmentID: group.EnvironmentID, CreatedAt: group.CreatedAt,
		UpdatedAt: group.UpdatedAt, ServiceLinks: links, PendingServiceIDs: group.PendingServiceIDs,
	}
}

// rest.go is the env-groups REST fragment (Render's /v1/env-groups): group CRUD,
// its env vars + secret files, and service link/unlink. Behavior lives in the
// Service, so GraphQL and MCP stay identical; REST and MCP answer a group as
// Render's envGroup (render.go).

// RegisterREST mounts the env-groups endpoints. Store unconfigured => the Service
// returns core.ErrSecretsUnavailable => 503 on these routes only.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/env-groups", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		// Omitted ownerId spans the caller's workspaces, as Render's list does
		// (w8/m149); an environmentId filter then narrows within them. Both
		// resolutions are 400-free. An owner the caller cannot find lists no
		// row, so naming only such owners lists none once the filters parse
		// (read live 2026-12-25, w6/421).
		found, named, err := core.FindOwners(r.Context(), core.OwnersSkipped, core.ListedValues(q, "ownerId"), func(ctx context.Context, owner string) error {
			_, err := s.authorizeGroupsOwner(ctx, owner)
			return err
		})
		if err != nil {
			return nil, err
		}
		if named && len(found) == 0 {
			if _, err := envGroupListFilter(r.URL); err != nil {
				return nil, err
			}
			return envGroupMetaList(nil), nil
		}
		ownerIDs, err := s.ListOwnerIDs(r.Context(), found)
		if err != nil {
			return nil, err
		}
		// Authorize-first head, like the deploy, jobs and audit lists: every
		// listed workspace is authorized before any filter argument is judged,
		// so an unauthorized caller reads the authz refusal, never a 400
		// naming which argument was wrong.
		bound, scope, err := s.authorizeGroupsList(r.Context(), EnvGroupListFilter{
			OwnerIDs: ownerIDs, EnvironmentIDs: core.QueryList(q, "environmentId"),
		})
		if err != nil {
			return nil, err
		}
		filter, err := envGroupListFilter(r.URL)
		if err != nil {
			return nil, err
		}
		// Match on the head's storage spelling: the public evm- alias every
		// view answers with names the same environment as its env- key.
		filter.OwnerIDs, filter.EnvironmentIDs = scope.OwnerIDs, scope.EnvironmentIDs
		out, err := s.listEnvGroupsFilteredFetched(bound, filter)
		if err != nil {
			return nil, err
		}
		after, limit := core.ZeroEveryRow.PageParams(q)
		page, err := s.renderEnvGroups(r.Context(), pageEnvGroups(out, after, limit, true))
		if err != nil {
			return nil, err
		}
		// Render's list answers envGroupMeta (w4/396): names and links only,
		// no values or file contents, and no sensitive gate — the same
		// can_view read as other resource lists. Retrieve and the write
		// responses keep values behind can_view_sensitive.
		return envGroupMetaList(page), nil
	}))
	mux.HandleFunc("POST /v1/env-groups", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[CreateEnvGroupRequest](r)
		if err != nil {
			return nil, err
		}
		group, err := s.CreateEnvGroup(r.Context(), req)
		return s.committedRevealed(r.Context())(group, core.RESTEnvironmentNotFound(err, req.EnvironmentID)) // Render: create => 201
	}))
	mux.HandleFunc("GET /v1/env-groups/{id}", core.HandleByID(func(ctx context.Context, id string) (any, error) {
		group, err := s.rendered(ctx)(s.GetEnvGroup(ctx, id))
		if err != nil {
			return nil, err
		}
		return s.retrieved(ctx, group)
	}))
	mux.HandleFunc("PATCH /v1/env-groups/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[struct {
			Name string `json:"name"`
		}](r)
		if err != nil {
			return nil, err
		}
		return s.committedRevealed(r.Context())(s.RenameEnvGroup(r.Context(), r.PathValue("id"), req.Name))
	}))
	mux.HandleFunc("DELETE /v1/env-groups/{id}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteEnvGroup(r.Context(), r.PathValue("id"))
	}))
	mux.HandleFunc("POST /v1/env-groups/{id}/clone", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		body, err := core.DecodeBody[struct {
			CloneEnvGroupRequest
			// Pointers, to tell a blank one from none.
			OwnerID       *string `json:"ownerId"`
			EnvironmentID *string `json:"environmentId"`
		}](r)
		if err != nil {
			return nil, err
		}
		request := body.CloneEnvGroupRequest
		request.OwnerID, request.EnvironmentID = ptr.Deref(body.OwnerID, ""), ptr.Deref(body.EnvironmentID, "")
		request.invalid = cmp.Or(blankCloneOwner(body.OwnerID), blankCloneEnvironment(body.EnvironmentID))
		return s.committedRevealed(r.Context())(s.CloneEnvGroup(r.Context(), r.PathValue("id"), request))
	}))
	mux.HandleFunc("PATCH /v1/env-groups/{id}/contents", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		patch, err := core.DecodeBody[EnvironmentPatch](r)
		if err != nil {
			return nil, err
		}
		return s.PatchEnvironment(r.Context(), r.PathValue("id"), patch)
	}))
	mux.HandleFunc("PATCH /v1/env-groups/{id}/environment", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		request, err := core.DecodeBody[struct {
			EnvironmentID string `json:"environmentId"`
		}](r)
		if err != nil {
			return nil, err
		}
		return s.committedRevealed(r.Context())(s.MoveEnvGroup(r.Context(), r.PathValue("id"), orNone(request.EnvironmentID)))
	}))

	// Group env vars: replace-all plus Render's per-key reveal/upsert/delete.
	mux.HandleFunc("PUT /v1/env-groups/{id}/env-vars", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		in, err := core.DecodeBody[[]EnvVarView](r)
		if err != nil {
			return nil, err
		}
		return s.SetEnvGroupVars(r.Context(), r.PathValue("id"), in)
	}))
	mux.HandleFunc("GET /v1/env-groups/{id}/env-vars/{key}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetEnvGroupVar(r.Context(), r.PathValue("id"), r.PathValue("key"))
	}))
	mux.HandleFunc("PUT /v1/env-groups/{id}/env-vars/{key}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[struct {
			Value         *string `json:"value"`
			GenerateValue bool    `json:"generateValue"`
		}](r)
		if err != nil {
			return nil, err
		}
		value := ""
		if req.Value != nil {
			value = *req.Value
		}
		if _, err := s.SetEnvGroupVarInput(r.Context(), r.PathValue("id"), EnvVarView{
			Key: r.PathValue("key"), Value: value, ValueSet: req.Value != nil, GenerateValue: req.GenerateValue,
		}); err != nil {
			return nil, err
		}
		// Render answers a per-key write with the envGroup itself (w4/m242).
		return s.committedRevealed(r.Context())(s.GetEnvGroup(r.Context(), r.PathValue("id")))
	}))
	mux.HandleFunc("DELETE /v1/env-groups/{id}/env-vars/{key}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteEnvGroupVar(r.Context(), r.PathValue("id"), r.PathValue("key"))
	}))

	// Group secret files: upsert one, reveal one, delete one.
	mux.HandleFunc("PUT /v1/env-groups/{id}/secret-files/{name}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[struct {
			Content *string `json:"content"`
		}](r)
		if err != nil {
			return nil, err
		}
		// Authorize before judging the content's presence: an unauthorized
		// caller reads the authz refusal, never the content's 400.
		if err := s.authorizeSetEnvGroupFile(r.Context(), r.PathValue("id")); err != nil {
			return nil, err
		}
		content, err := core.SecretFileContent(r.PathValue("name"), req.Content)
		if err != nil {
			return nil, err
		}
		if _, err := s.SetEnvGroupFile(r.Context(), r.PathValue("id"), r.PathValue("name"), content); err != nil {
			return nil, err
		}
		// Render answers a per-file write with the envGroup itself (w4/m242).
		return s.committedRevealed(r.Context())(s.GetEnvGroup(r.Context(), r.PathValue("id")))
	}))
	mux.HandleFunc("GET /v1/env-groups/{id}/secret-files/{name}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.revealEnvGroupFile(r.Context(), r.PathValue("id"), r.PathValue("name"))
	}))
	mux.HandleFunc("DELETE /v1/env-groups/{id}/secret-files/{name}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteEnvGroupFile(r.Context(), r.PathValue("id"), r.PathValue("name"))
	}))

	// Link / unlink a service to the group.
	// Render answers a link with the updated envGroup (200), read back after
	// the write commits (w8/063); unlink answers the group too, 200 since
	// Render's 2026-12-14 document (round 14, w2/m1156; a bare 204 before),
	// read back the same way. Render's REST link
	// and unlink take no body and no deployMode, so both apply its dashboard's
	// default (ownerMode, w4/m740).
	mux.HandleFunc("POST /v1/env-groups/{id}/services/{serviceId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		if _, err := s.LinkService(r.Context(), r.PathValue("id"), r.PathValue("serviceId"), ""); err != nil {
			return nil, err
		}
		return s.committedRevealed(r.Context())(s.GetEnvGroup(r.Context(), r.PathValue("id")))
	}))
	mux.HandleFunc("DELETE /v1/env-groups/{id}/services/{serviceId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		if _, err := s.UnlinkService(r.Context(), r.PathValue("id"), r.PathValue("serviceId"), ""); err != nil {
			return nil, err
		}
		return s.committedRevealed(r.Context())(s.GetEnvGroup(r.Context(), r.PathValue("id")))
	}))
	// A build source's group links (Render's link-env-group-to-build-source,
	// w2/m254 t004): the service link on the carrier, staged for its next
	// build (ownerMode's default for a build source), resolved through
	// BuildSourceScope so the route never reaches a service.
	mux.HandleFunc("POST /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		ctx, err := s.BuildSourceScope(r.Context(), r.PathValue("buildSourceId"))
		if err != nil {
			return nil, err
		}
		if _, err := s.LinkService(ctx, r.PathValue("envGroupId"), r.PathValue("buildSourceId"), ""); err != nil {
			return nil, err
		}
		return s.committedRevealed(ctx)(s.GetEnvGroup(ctx, r.PathValue("envGroupId")))
	}))
	mux.HandleFunc("DELETE /v1/build-sources/{buildSourceId}/env-groups/{envGroupId}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		ctx, err := s.BuildSourceScope(r.Context(), r.PathValue("buildSourceId"))
		if err != nil {
			return err
		}
		_, err = s.UnlinkService(ctx, r.PathValue("envGroupId"), r.PathValue("buildSourceId"), "")
		return err
	}))
}
