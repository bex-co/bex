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

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// The four control-plane verbs main mounts beside the store API take
// cfg.CPToken itself: the tenant-lookup bearer the OpenSandbox lifecycle
// server holds opens none of them. (Their services are nil: a verb that let
// the bearer through would panic past its auth check and fail this too.)
func TestControlPlaneVerbsRefuseTheLookupBearer(t *testing.T) {
	const cp = "cp-secret"
	lookup := "Bearer " + store.SandboxTenantLookupToken(cp)
	var holds *sandbox.Service
	for _, verb := range []struct {
		path string
		h    http.Handler
	}{
		{deploys.PlatformRebuildPath, deploys.PlatformRebuildHandler(nil, cp)},
		{postgres.LogicalReplicationPath, postgres.LogicalReplicationHandler(nil, cp)},
		{sandbox.PortHoldPath, holds.PortHoldHandler(nil, cp)},
		{workspaces.OperatorDeletePath, workspaces.OperatorDeleteHandler(nil, cp)},
	} {
		req := httptest.NewRequest(http.MethodPost, verb.path, strings.NewReader(`{}`))
		req.Header.Set("Authorization", lookup)
		rr := httptest.NewRecorder()
		verb.h.ServeHTTP(rr, req)
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("POST %s with the lookup bearer: got %d want 401", verb.path, rr.Code)
		}
	}
}
