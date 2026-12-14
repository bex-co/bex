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

package settingsguard

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// ChangedPath is the route of the settings flow's other profile web hook
// (w7/105): Kratos calls it after it has saved a profile change, so bex can
// follow an account email change where it copies that email, the Stripe
// Customer of each workspace whose billing email is its owner's account email
// (workspaces.AccountEmailChanged). It is billing data, not part of the flow:
// the hook is configured response.ignore, which Kratos runs after the save,
// in the background, and whose answer it never reads, so it neither gates nor
// delays the change (docs/ADR012-auth.md §9b, .pm/DO_NOT_DO.md #AUTH-UPSTREAM).
const ChangedPath = "/internal/kratos/settings-changed"

// Changed answers Kratos's after-save profile web hook. It rides the guard's
// listener and bearer: the same Kratos is its only caller.
type Changed struct {
	Token string
	// AccountEmailChanged follows the identity's account email as Kratos now
	// holds it (workspaces.AccountEmailChanged); it reads the email itself, so
	// the hook body names only the identity.
	AccountEmailChanged func(ctx context.Context, subject string) error
}

// RegisterChanged mounts h on the internal mux only when it has a bearer and
// something to call; unmounted, Kratos's call gets a 404 it ignores.
func RegisterChanged(mux *http.ServeMux, h *Changed) {
	if h == nil || h.Token == "" || h.AccountEmailChanged == nil {
		return
	}
	mux.Handle("POST "+ChangedPath, h)
}

func (h *Changed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !fromKratos(r, h.Token) {
		core.WriteErrStatus(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		IdentityID string `json:"identity_id"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody || json.Unmarshal(body, &req) != nil || req.IdentityID == "" {
		core.WriteErrStatus(w, http.StatusBadRequest, "invalid settings hook request")
		return
	}
	if err := h.AccountEmailChanged(r.Context(), req.IdentityID); err != nil {
		log.Printf("settingsguard: after a profile change of %s: %v", req.IdentityID, err)
		core.WriteErrStatus(w, http.StatusServiceUnavailable, "settings hook unavailable")
		return
	}
	core.WriteJSON(w, http.StatusOK, struct{}{})
}
