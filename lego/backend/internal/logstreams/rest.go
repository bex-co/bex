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

package logstreams

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest.go serves Render's /logs/streams operations (the pinned OpenAPI's
// get/update/delete-owner-log-stream, list-resource-log-streams and
// get/update/delete-resource-log-stream). No response carries the token.

type ownerWire struct {
	OwnerID  string `json:"ownerId"`
	Endpoint string `json:"endpoint"`
	Preview  string `json:"preview"`
}

// resourceWire carries `endpoint` even when empty: Render answers a `drop`
// override as {"endpoint":"","resourceId":…,"setting":"drop"} (the Terraform
// provider's postgres_datasource_cassette.yaml).
type resourceWire struct {
	ResourceID string `json:"resourceId"`
	Endpoint   string `json:"endpoint"`
	Setting    string `json:"setting"`
}

type ownerBody struct {
	Endpoint *string `json:"endpoint"`
	Token    *string `json:"token"`
	Preview  *string `json:"preview"`
}

type resourceBody struct {
	Endpoint *string `json:"endpoint"`
	Token    *string `json:"token"`
	Setting  *string `json:"setting"`
}

func toOwnerWire(v OwnerView) ownerWire {
	return ownerWire{OwnerID: v.OwnerID, Endpoint: v.Endpoint, Preview: v.Preview}
}

func toResourceWire(v ResourceView) resourceWire {
	return resourceWire{ResourceID: v.ResourceID, Endpoint: v.Endpoint, Setting: v.Setting}
}

// RegisterREST mounts the log stream routes.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/logs/streams/owner/{ownerId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		v, err := s.GetOwner(r.Context(), r.PathValue("ownerId"))
		if err != nil {
			return nil, err
		}
		return toOwnerWire(v), nil
	}))

	mux.HandleFunc("PUT /v1/logs/streams/owner/{ownerId}", func(w http.ResponseWriter, r *http.Request) {
		var body ownerBody
		if err := core.DecodeJSON(r, &body); err != nil {
			core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
			return
		}
		// The endpoint authorizes before the preview presence is judged, so
		// an unauthorized caller reads the authz refusal, never the 400.
		ctx, ws, err := s.authorizeOwnerWrite(r.Context(), r.PathValue("ownerId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		if body.Preview == nil {
			core.WriteErr(w, fmt.Errorf("%w: preview is required", core.ErrBadRequest))
			return
		}
		v, err := s.putOwnerFetched(ctx, ws, OwnerInput{Endpoint: body.Endpoint, Token: body.Token, Preview: *body.Preview})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toOwnerWire(v))
	})

	mux.HandleFunc("DELETE /v1/logs/streams/owner/{ownerId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DeleteOwner(r.Context(), r.PathValue("ownerId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /v1/logs/streams/resource", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		owners := core.ListedValues(q, "ownerId")
		// The endpoint authorizes before the setting filter is judged, so an
		// unauthorized caller reads the authz refusal, never the filter's
		// 400.
		if err := s.authorizeResourcesList(r.Context(), owners); err != nil {
			return nil, err
		}
		settings := core.QueryList(q, "setting")
		for _, v := range settings {
			if err := checkSetting("setting", v); err != nil {
				return nil, err
			}
		}
		// A resource's stream is named by its resource id, so a logStreamId
		// filter and a resourceId filter select the same rows.
		resources := append(core.QueryList(q, "resourceId"), core.QueryList(q, "logStreamId")...)
		views, err := core.ListForCaller(r.Context(), s.Base, core.OwnersNotFound, owners, s.ListResources)
		if err != nil {
			return nil, err
		}
		views = core.Filter(views, func(v ResourceView) bool {
			return (len(settings) == 0 || slices.Contains(settings, v.Setting)) &&
				(len(resources) == 0 || slices.Contains(resources, v.ResourceID))
		})
		after, limit := core.ZeroEveryRow.PageParams(q)
		views = core.StablePage(views, after, limit, true, func(v ResourceView) string { return v.ResourceID })
		out := make([]resourceWire, 0, len(views))
		for _, v := range views {
			out = append(out, toResourceWire(v))
		}
		return out, nil
	}))

	mux.HandleFunc("GET /v1/logs/streams/resource/{resourceId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		v, err := s.GetResource(r.Context(), r.PathValue("resourceId"))
		if err != nil {
			return nil, err
		}
		return toResourceWire(v), nil
	}))

	mux.HandleFunc("PUT /v1/logs/streams/resource/{resourceId}", func(w http.ResponseWriter, r *http.Request) {
		var body resourceBody
		if err := core.DecodeJSON(r, &body); err != nil {
			core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
			return
		}
		// The endpoint authorizes before the setting presence is judged, so
		// an unauthorized caller reads the authz refusal, never the 400.
		ctx, ws, id, err := s.authorizePutResource(r.Context(), r.PathValue("resourceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		if body.Setting == nil {
			core.WriteErr(w, fmt.Errorf("%w: setting is required", core.ErrBadRequest))
			return
		}
		v, err := s.putResourceFetched(ctx, ws, id, ResourceInput{Setting: *body.Setting, Endpoint: body.Endpoint, Token: body.Token})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toResourceWire(v))
	})

	mux.HandleFunc("DELETE /v1/logs/streams/resource/{resourceId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DeleteResource(r.Context(), r.PathValue("resourceId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
