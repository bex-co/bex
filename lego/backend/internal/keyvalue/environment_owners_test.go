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

package keyvalue

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w4/500: the environmentId filter asks the environment for its workspace
// (public spelling) when ownerId is omitted. An environment that is not
// viewable is Render's 404 for one the list cannot find, the same as one that
// exists nowhere, the id repeated as sent (read live 2026-12-25, w6/421).
func TestRESTListKeyValueEnvironmentFilterResolvesTheEnvironmentsWorkspace(t *testing.T) {
	svc, _ := newService()
	var asked []string
	svc.EnvironmentWorkspace = func(_ context.Context, id string) (string, error) {
		asked = append(asked, id)
		return "", core.ErrForbidden
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/key-value?environmentId=env-d98210cbbpdc73dcrkvg", nil))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"message":"not found: environment: env-d98210cbbpdc73dcrkvg"`) {
		t.Fatalf("GET /v1/key-value?environmentId=env-… = %d %s, want 404 not found: environment", rec.Code, rec.Body.String())
	}
	if len(asked) == 0 || slices.ContainsFunc(asked, func(id string) bool { return id != "evm-d98210cbbpdc73dcrkvg" }) {
		t.Fatalf("resolver asked for %v, want the public environment id", asked)
	}
}
