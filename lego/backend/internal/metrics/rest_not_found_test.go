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

package metrics

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// TestRESTNotFoundTellsNothingAboutAnotherWorkspace: REST answers a resource
// that exists nowhere Render's `not found: <id>` (w6/330, w6/342), and a
// resource that a workspace the request names does not hold the same answer,
// byte for byte, on a service, a Postgres and a filter read, so the sentence
// tells a caller nothing about the other workspace. GraphQL and MCP keep the
// 404 as it was.
func TestRESTNotFoundTellsNothingAboutAnotherWorkspace(t *testing.T) {
	const (
		otherSrv   = "srv-c185th5c2rvvnhbfilt9"
		otherPG    = "dpg-c185th5c2rvvnhbfilt9"
		missingSrv = "srv-c185th5c2rvvnhbfilt8"
		missingPG  = "dpg-c185th5c2rvvnhbfilt8"
	)
	app := sampleApp("other-web")
	app.Labels = map[string]string{core.LabelTenant: "tea-other", core.LabelAppID: otherSrv}
	db := sampleDatabase(otherPG, false)
	db.Labels = map[string]string{core.LabelTenant: "tea-other"}
	svc := newService(nil, nil, app, db)
	svc.Workspace = multiWorkspaceResolver{defaultTenant: "tea-mine", members: map[string]bool{"tea-mine": true, "tea-other": true}}
	named := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "u", Method: core.MethodSession}), "tea-mine")
	serve := func(path string) *httptest.ResponseRecorder {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(named))
		return rec
	}
	for _, path := range []string{
		"/v1/metrics/cpu?resource=%s",
		"/v1/metrics/http-latency?quantile=0.5&resource=%s",
		"/v1/metrics/active-connections?resource=%s",
		"/v1/metrics/filters/application?resource=%s",
		"/v1/metrics/disk-usage?resource=%s",
	} {
		other, missing := otherSrv, missingSrv
		if strings.Contains(path, "disk-usage") {
			other, missing = otherPG, missingPG
		}
		held, absent := serve(fmt.Sprintf(path, other)), serve(fmt.Sprintf(path, missing))
		if absent.Code != http.StatusNotFound || !strings.Contains(absent.Body.String(), `"message":"not found: `+missing+`"`) {
			t.Errorf("GET %s = %d %s, want 404 not found: <id>", fmt.Sprintf(path, missing), absent.Code, absent.Body)
		}
		if held.Code != absent.Code || strings.ReplaceAll(held.Body.String(), other, missing) != absent.Body.String() {
			t.Errorf("GET %s = %d %s, want the answer an id that exists nowhere reads: %d %s", fmt.Sprintf(path, other), held.Code, held.Body, absent.Code, absent.Body)
		}
	}

	// GraphQL and MCP name the kind of resource instead.
	if _, _, err := svc.namedResources(named, savedsearch.ResolvedScope{IDs: []string{missingSrv}}); !errors.Is(err, core.ErrNotFound) || err.Error() != "service not found" {
		t.Errorf("namedResources(missing) = %v, want service not found", err)
	}
}
