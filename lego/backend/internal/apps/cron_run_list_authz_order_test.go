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

package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// TestCronRunListAuthorizesBeforeJudgingLimit pins the guard order for the
// cron-job run list: the can_view_activity authorization on the named
// service runs before any limit judgment, on REST, GraphQL and MCP alike.
// The verb already authorizes first; the adapters judged the limit before
// calling it, so a caller who may not read the service read the limit's
// 400 ("limit must be an integer between 1 and 100") instead of the authz
// refusal. An authorized caller still reads each surface's 400
// byte-identical (TestCronRunListLimitValidationAcrossSurfaces).
func TestCronRunListAuthorizesBeforeJudgingLimit(t *testing.T) {
	ctx := listAuthzIdentityCtx()

	newSvc := func(authz core.Checker) *Service {
		svc, _ := newService(nil, cronApp("nightly"))
		if authz != nil {
			svc.Authz = authz
		}
		return svc
	}
	denied := newSvc(denyAllAppsLists{})
	allowed := newSvc(nil)

	// The verb itself already authorizes first; pin it so the adapters'
	// head + tail split below cannot regress it.
	if _, err := denied.ListCronRuns(ctx, "nightly", "", 101); !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) {
		t.Errorf("denied ListCronRuns(limit 101) => %v, want FORBIDDEN (not the limit 400)", err)
	}
	if _, err := allowed.ListCronRuns(ctx, "nightly", "", 101); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("authorized ListCronRuns(limit 101) => %v, want ErrBadRequest", err)
	}

	t.Run("REST", func(t *testing.T) {
		serve := func(svc *Service, path string) *httptest.ResponseRecorder {
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
			return rec
		}
		for _, basePath := range []string{"/v1/cron-jobs/nightly/runs", "/v1/services/nightly/runs"} {
			for _, n := range []int{0, -1, 101} {
				bad, wantRangeMsg := strconv.Itoa(n), coretest.LimitRefusal(n)
				rec := serve(denied, basePath+"?limit="+bad)
				if rec.Code == http.StatusBadRequest || strings.Contains(rec.Body.String(), wantRangeMsg) {
					t.Errorf("denied GET %s?limit=%s = %d %s, want the authz refusal, not the limit's 400", basePath, bad, rec.Code, rec.Body)
				}
				if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
					t.Errorf("denied GET %s?limit=%s = %d %s, want 403 or 404", basePath, bad, rec.Code, rec.Body)
				}
				rec = serve(allowed, basePath+"?limit="+bad)
				if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), wantRangeMsg) {
					t.Errorf("authorized GET %s?limit=%s = %d %s, want 400 containing %q", basePath, bad, rec.Code, rec.Body, wantRangeMsg)
				}
			}
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		exec := func(svc *Service, bad int) string {
			res := graphql.Do(graphql.Params{
				Schema:        blueprintSchema(t, svc),
				Context:       ctx,
				RequestString: fmt.Sprintf(`{ cronJobRuns(serviceId: "nightly", limit: %d) { id } }`, bad),
			})
			if len(res.Errors) == 0 {
				return ""
			}
			raw, _ := json.Marshal(res.Errors)
			return string(raw)
		}
		for _, bad := range []int{0, -1, 101} {
			wantRangeMsg := coretest.LimitRefusal(bad)
			if msg := exec(denied, bad); msg == "" || !strings.Contains(msg, "FORBIDDEN") && !strings.Contains(strings.ToLower(msg), "forbidden") || strings.Contains(msg, wantRangeMsg) {
				t.Errorf("denied cronJobRuns(limit: %d) => %s, want the FORBIDDEN refusal, not the limit's 400", bad, msg)
			}
			if msg := exec(allowed, bad); !strings.Contains(msg, wantRangeMsg) {
				t.Errorf("authorized cronJobRuns(limit: %d) => %s, want %q", bad, msg, wantRangeMsg)
			}
		}
	})

	t.Run("MCP", func(t *testing.T) {
		call := func(svc *Service, limit int) string {
			cs := listAuthzMCPSession(t, ctx, svc)
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      "list_cron_job_runs",
				Arguments: map[string]any{"serviceId": "nightly", "limit": limit},
			})
			return mcpAppsCallText(res, err)
		}
		for _, bad := range []int{0, -1, 101} {
			wantRangeMsg := coretest.LimitRefusal(bad)
			msg := call(denied, bad)
			if strings.Contains(msg, wantRangeMsg) || (!strings.Contains(msg, "FORBIDDEN") && !strings.Contains(strings.ToLower(msg), "forbidden")) {
				t.Errorf("denied list_cron_job_runs(limit %d) => %s, want the FORBIDDEN refusal, not the limit's 400", bad, msg)
			}
			if msg := call(allowed, bad); !strings.Contains(msg, wantRangeMsg) {
				t.Errorf("authorized list_cron_job_runs(limit %d) => %s, want %q", bad, msg, wantRangeMsg)
			}
		}
	})
}
