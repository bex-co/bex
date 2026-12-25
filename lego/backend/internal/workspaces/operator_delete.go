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
	"context"
	"crypto/subtle"
	"fmt"
	"log"
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// OperatorDeletePath is the operators' workspace delete on bex-api's
// cluster-internal :8091 listener, behind the control-plane bearer
// (BEX_CP_TOKEN), beside POST /v1/tenants, which creates the disposable
// workspaces it removes (w22/089). Never mounted on :8090.
//
// Since w33/m975 the public deleteWorkspace admits only a person's credential
// (AuthorizeMintClass), so the isolation matrix's client_credentials bootstrap
// is refused there and its fixtures outlived their runs. This verb runs the
// same teardown (the purgers, the row cascade, the App CR prune) for a caller
// the bearer already trusts with every tenant, and still asks for Delete's
// confirmation phrase, so a mistyped id deletes nothing.
const OperatorDeletePath = "/internal/workspace-delete"

// OperatorDeleteRequest is the verb's body.
type OperatorDeleteRequest struct {
	// Workspace is the tea- id.
	Workspace string `json:"workspace"`
	// Confirmation is DeleteConfirmation of the workspace's name.
	Confirmation string `json:"confirmation"`
}

// OperatorDeleteHandler serves POST OperatorDeletePath: 204 once the workspace
// is gone, 404 for one that does not exist (a retry after a delete that
// finished), 400 for a confirmation that does not match.
func OperatorDeleteHandler(s *Service, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := []byte("Bearer " + token)
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), want) != 1 {
			core.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		if s == nil || s.Store == nil {
			core.WriteErr(w, core.ErrWorkspacesUnavailable)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<12)
		req, err := core.DecodeBody[OperatorDeleteRequest](r)
		if err == nil && req.Workspace == "" {
			err = fmt.Errorf("%w: workspace is required", core.ErrBadRequest)
		}
		if err == nil {
			err = s.operatorDelete(r.Context(), req)
		}
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		log.Printf("workspaces: operators deleted workspace %s", req.Workspace)
		w.WriteHeader(http.StatusNoContent)
	})
}

func (s *Service) operatorDelete(ctx context.Context, req OperatorDeleteRequest) error {
	t, err := s.Store.GetTenant(ctx, req.Workspace)
	if err != nil {
		return mapStoreErr(err)
	}
	return s.deleteConfirmed(ctx, t, req.Confirmation)
}
