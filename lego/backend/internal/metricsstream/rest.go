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

package metricsstream

import (
	"fmt"
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

type wire struct {
	OwnerID  string `json:"ownerId"`
	Provider string `json:"provider"`
	URL      string `json:"url"`
}

type body struct {
	Provider *string `json:"provider"`
	URL      *string `json:"url"`
	Token    *string `json:"token"`
}

func toWire(v View) wire { return wire{OwnerID: v.OwnerID, Provider: v.Provider, URL: v.URL} }

// RegisterREST mounts Render's /metrics-stream/{ownerId} operations. No
// response carries the token.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/metrics-stream/{ownerId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		v, err := s.Get(r.Context(), r.PathValue("ownerId"))
		if err != nil {
			return nil, err
		}
		return toWire(v), nil
	}))
	mux.HandleFunc("PUT /v1/metrics-stream/{ownerId}", func(w http.ResponseWriter, r *http.Request) {
		var b body
		if err := core.DecodeJSON(r, &b); err != nil {
			core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
			return
		}
		v, err := s.Put(r.Context(), r.PathValue("ownerId"), Input{Provider: b.Provider, URL: b.URL, Token: b.Token})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toWire(v))
	})
	mux.HandleFunc("DELETE /v1/metrics-stream/{ownerId}", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Delete(r.Context(), r.PathValue("ownerId")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
