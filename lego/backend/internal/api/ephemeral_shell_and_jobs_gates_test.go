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

package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type apiRoleChecker struct {
	allow map[string]bool
}

func (c apiRoleChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return c.allow[relation], nil
}

func (c apiRoleChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	return c.allow[relation], nil
}

func runAppJobShells(t *testing.T, cl client.Client) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		for ctx.Err() == nil {
			var list appv1alpha1.AppJobList
			if cl.List(ctx, &list) == nil {
				for i := range list.Items {
					job := &list.Items[i]
					if job.Spec.Kind == appv1alpha1.AppJobKindShell && job.Status.Phase != appv1alpha1.AppJobRunning {
						job.Status.Phase = appv1alpha1.AppJobRunning
						job.Status.PodName = job.Name + "-pod"
						job.Status.StartedAt = new(metav1.NewTime(time.Now()))
						_ = cl.Status().Update(ctx, job)
					}
				}
			}
			time.Sleep(2 * time.Millisecond)
		}
	}()
}

// TestEphemeralShellComposedServerGates (w38/m1051): through the composed
// Server (Handler + NewServer wiring), POST /v1/services/{id}/ephemeral-shell:
//   - enforces OpClassSensitive (write-only OAuth token refused with 403
//     insufficient_token_scope requiring bex.sensitive);
//   - enforces {KeyServicesJobs, KeyServicesEnv} on scoped API keys;
//   - enforces Protected Environment Admin-only via appsSvc.ProtectionGuard()
//     wired into jobsSvc (Developer refused 403 with zero jobs/AppJobs; Admin
//     succeeds 201), stripping non-Render codes on REST per w8/411;
//   - accepts chunked/HTTP2 empty bodies (ContentLength == -1) with 201.
func TestEphemeralShellComposedServerGates(t *testing.T) {
	t.Run("OpClassSensitive refuses write-only OAuth token", func(t *testing.T) {
		h, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeWrite,
			[]string{bexResource}, map[string]bool{"dcr-client": false})
		assertRESTInsufficientScope(t, do(t, h, http.MethodPost, "/v1/services/web/ephemeral-shell", testToken, ""), core.ScopeSensitive)
	})

	t.Run("scoped API key requires both services.jobs and services.env.view", func(t *testing.T) {
		web := ownedApp("web", "tea-a")
		web.Labels[core.LabelAppID] = ids.New(ids.Service)
		web.Labels[store.LabelManagedBy] = store.ManagedByValue
		web.Spec.Type = appv1alpha1.TypeWebService
		web.Spec.Tier = "starter"
		web.Status.ActiveRevision = "rev-3"
		web.Status.Image = "registry.test/web@sha256:3"

		cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(web).
			WithStatusSubresource(&appv1alpha1.AppJob{}).Build()
		runAppJobShells(t, cl)
		jobStore := &conformJobStore{jobs: map[string]store.Job{}}
		grants := &grantStore{grants: map[string]core.KeyGrant{}}
		base := &core.Base{
			Client:    cl,
			Namespace: "default",
			Workspace: fixedWorkspaceResolver{tenant: "tea-a"},
			Authz:     allowAllChecker{},
			KeyGrants: grants,
		}
		srv := NewServer(base, Deps{JobStore: jobStore})
		srv.Jobs.ShellReadyTimeout = 5 * time.Second

		jobsOnly := keyOf("key-jobs-only")
		grants.set(jobsOnly.Subject, grantOf("services:read_write"))
		path := "/v1/services/" + web.Labels[core.LabelAppID] + "/ephemeral-shell"
		status, body := restAs(t, srv, jobsOnly, http.MethodPost, path, "")
		if !grantRefused(status, body) {
			t.Fatalf("services:read_write alone = %d %v, want 403 %s", status, body, core.KeyPermissionDeniedCode)
		}
		wantRequired := []string{string(core.KeyServicesEnv), string(core.KeyServicesJobs)}
		if got := restRequiredGrants(body); !slices.Equal(got, wantRequired) {
			t.Fatalf("required grants = %v, want %v", got, wantRequired)
		}

		envOnly := keyOf("key-env-only")
		grants.set(envOnly.Subject, grantOf("services_env:read"))
		status, body = restAs(t, srv, envOnly, http.MethodPost, path, "")
		if !grantRefused(status, body) {
			t.Fatalf("services_env:read alone = %d %v, want 403 %s", status, body, core.KeyPermissionDeniedCode)
		}
		if len(jobStore.jobs) != 0 {
			t.Fatalf("refused keys wrote %d jobs", len(jobStore.jobs))
		}

		fullKey := keyOf("key-jobs-env")
		grants.set(fullKey.Subject, grantOf("services:read_write", "services_env:read"))
		status, body = restAs(t, srv, fullKey, http.MethodPost, path, "")
		if status != http.StatusCreated {
			t.Fatalf("services:read_write + services_env:read = %d %v, want 201", status, body)
		}
	})

	t.Run("Protected Environment wired via appsSvc.ProtectionGuard refuses Developer and allows Admin", func(t *testing.T) {
		ws := "tea-a"
		srvID := ids.New(ids.Service)
		newEnv := func(authz core.Checker) (http.Handler, *conformJobStore, client.Client) {
			web := ownedApp("web", ws)
			web.Labels[core.LabelAppID] = srvID
			web.Labels[core.LabelEnvironment] = "env-prod00000000000000"
			web.Labels[store.LabelManagedBy] = store.ManagedByValue
			web.Spec.Type = appv1alpha1.TypeWebService
			web.Spec.Tier = "starter"
			web.Status.ActiveRevision = "rev-3"
			web.Status.Image = "registry.test/web@sha256:3"

			cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(web).
				WithStatusSubresource(&appv1alpha1.AppJob{}).Build()
			runAppJobShells(t, cl)
			jobStore := &conformJobStore{jobs: map[string]store.Job{}}
			base := &core.Base{
				Client:    cl,
				Namespace: "default",
				Workspace: fixedWorkspaceResolver{tenant: ws},
				Authz:     authz,
			}
			h, srv := serverWith(t, base, Deps{
				Store:    protectedLifecycleStore{status: core.ProtectedStatusProtected},
				JobStore: jobStore,
			})
			srv.Jobs.ShellReadyTimeout = 5 * time.Second
			return h, jobStore, cl
		}

		// Developer: can_view_sensitive but not can_manage.
		devH, devStore, devCL := newEnv(apiRoleChecker{allow: map[string]bool{core.RelCanViewSensitive: true}})
		res := do(t, devH, http.MethodPost, "/v1/services/"+srvID+"/ephemeral-shell", testToken, "")
		if res.Code != http.StatusForbidden {
			t.Fatalf("Developer status = %d body = %s, want 403", res.Code, res.Body.String())
		}
		var errBody map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &errBody); err != nil {
			t.Fatalf("decode error body: %v", err)
		}
		// Render operation strips non-Render code while keeping Render's message.
		if _, hasCode := errBody["code"]; hasCode {
			t.Fatalf("Render REST ephemeral-shell leaked non-Render code: %s", res.Body.String())
		}
		if msg, _ := errBody["message"].(string); !strings.Contains(msg, "only workspace Admins can open a shell in a protected environment") {
			t.Fatalf("message = %q, want Protected Environment Admin refusal", msg)
		}
		var devAppJobs appv1alpha1.AppJobList
		_ = devCL.List(context.Background(), &devAppJobs)
		if len(devStore.jobs) != 0 || len(devAppJobs.Items) != 0 {
			t.Fatalf("Developer refusal wrote jobs=%d appJobs=%d", len(devStore.jobs), len(devAppJobs.Items))
		}

		// Admin succeeds, including with chunked/HTTP2 empty body (ContentLength == -1).
		adminH, adminStore, _ := newEnv(apiRoleChecker{allow: map[string]bool{core.RelCanViewSensitive: true, core.RelCanManage: true}})
		req := httptest.NewRequest(http.MethodPost, "/v1/services/"+srvID+"/ephemeral-shell", nil)
		req.Body = io.NopCloser(strings.NewReader(""))
		req.ContentLength = -1
		req.Header.Set("Authorization", "Bearer "+testToken)
		rec := httptest.NewRecorder()
		adminH.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("Admin chunked empty body = %d %s, want 201", rec.Code, rec.Body.String())
		}
		if len(adminStore.jobs) != 1 {
			t.Fatalf("Admin create stored %d jobs, want 1", len(adminStore.jobs))
		}
	})
}

// TestJobsAndShellsBillingGatesAcrossSurfaces (w38/m1051): through the composed
// Server, billing enforcement (409 BILLING_ENFORCED) and missing payment method
// (402 PAYMENT_REQUIRED) refuse before writing any store.Job, AppJob, or shell
// ticket across:
//   - REST POST /v1/services/{id}/jobs (Render op: strips non-Render code)
//   - GraphQL createJob (keeps extensions.code)
//   - MCP create_job (prefixes code)
//   - REST POST /v1/services/{id}/ephemeral-shell (Render op: strips non-Render code)
//   - REST POST /v1/services/{id}/shell-ticket on a cron job (bex-native: keeps code)
//   - GraphQL createShellSession on a cron job (keeps extensions.code)
//
// While a web service's CreateShellSession (attaches to existing pod) still
// succeeds, and serverActions reports billing_blocked on cron ActionShell only.
func TestJobsAndShellsBillingGatesAcrossSurfaces(t *testing.T) {
	ws := "tea-a"
	for _, tc := range []struct {
		name       string
		wire       func(*core.Base)
		wantStatus int
		wantCode   string
	}{
		{
			name:       "billing enforced",
			wire:       func(b *core.Base) { b.Billing = scalingBillingEnforced{} },
			wantStatus: http.StatusConflict,
			wantCode:   core.BillingErrorEnforced,
		},
		{
			name:       "payment required",
			wire:       func(b *core.Base) { b.Payment = &refusingGate{} },
			wantStatus: http.StatusPaymentRequired,
			wantCode:   core.PaymentRequiredCode,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			webID := ids.New(ids.Service)
			web := ownedApp("web", ws)
			web.Labels[core.LabelAppID] = webID
			web.Labels[store.LabelManagedBy] = store.ManagedByValue
			web.Spec.Type = appv1alpha1.TypeWebService
			web.Spec.Tier = "starter"
			web.Status.ActiveRevision = "rev-3"
			web.Status.Image = "registry.test/web@sha256:3"

			cronID := ids.New(ids.Service)
			cron := ownedApp("nightly", ws)
			cron.Labels[core.LabelAppID] = cronID
			cron.Labels[store.LabelManagedBy] = store.ManagedByValue
			cron.Spec.Type = appv1alpha1.TypeCronJob
			cron.Spec.Schedule = "0 * * * *"
			cron.Spec.Tier = "starter"
			cron.Status.ActiveRevision = "rev-2"
			cron.Status.Image = "registry.test/nightly@sha256:2"

			cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(web, cron).
				WithStatusSubresource(&appv1alpha1.AppJob{}).Build()
			jobStore := &conformJobStore{jobs: map[string]store.Job{}}
			base := &core.Base{
				Client:    cl,
				Namespace: "default",
				Workspace: fixedWorkspaceResolver{tenant: ws},
				Authz:     allowAllChecker{},
			}
			tc.wire(base)
			h, srv := serverWith(t, base, Deps{
				JobStore:          jobStore,
				ShellTicketSecret: []byte("test-shell-ticket-secret-32bytes!"),
				ShellWSURL:        "wss://ssh.bex.co/shell",
			})

			// 1. REST POST /v1/services/{id}/jobs (Render operation: status + message, no non-Render code)
			res := do(t, h, http.MethodPost, "/v1/services/"+webID+"/jobs", testToken, `{"startCommand":"echo hi"}`)
			if res.Code != tc.wantStatus {
				t.Fatalf("REST create job = %d %s, want %d", res.Code, res.Body.String(), tc.wantStatus)
			}
			var restBody map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &restBody); err != nil {
				t.Fatalf("decode REST create job body: %v", err)
			}
			if _, hasCode := restBody["code"]; hasCode {
				t.Fatalf("Render REST create job leaked non-Render code: %s", res.Body.String())
			}

			// 2. GraphQL createJob
			gqlRes := do(t, h, http.MethodPost, "/graphql", testToken,
				`{"query":"mutation { createJob(serviceId: \"`+webID+`\", startCommand: \"echo hi\") { id } }"}`)
			var gqlOut map[string]any
			_ = json.Unmarshal(gqlRes.Body.Bytes(), &gqlOut)
			if got := graphqlCode(gqlOut); got != tc.wantCode {
				t.Fatalf("GraphQL createJob code = %q (%s), want %q", got, gqlRes.Body.String(), tc.wantCode)
			}

			// 3. MCP create_job
			cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "client-1", Method: "session", Human: true})
			mcpOut, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "create_job",
				Arguments: map[string]any{"serviceId": webID, "startCommand": "echo hi"},
			})
			if err != nil || !mcpOut.IsError || !strings.Contains(fmtMCP(mcpOut), tc.wantCode) {
				t.Fatalf("MCP create_job = %q (%v), want %s", fmtMCP(mcpOut), err, tc.wantCode)
			}

			// 4. REST POST /v1/services/{id}/ephemeral-shell (Render operation: strips non-Render code)
			ephRes := do(t, h, http.MethodPost, "/v1/services/"+webID+"/ephemeral-shell", testToken, "")
			if ephRes.Code != tc.wantStatus {
				t.Fatalf("REST ephemeral-shell = %d %s, want %d", ephRes.Code, ephRes.Body.String(), tc.wantStatus)
			}
			var ephBody map[string]any
			_ = json.Unmarshal(ephRes.Body.Bytes(), &ephBody)
			if _, hasCode := ephBody["code"]; hasCode {
				t.Fatalf("Render REST ephemeral-shell leaked non-Render code: %s", ephRes.Body.String())
			}

			// 5. REST POST /v1/services/{id}/shell-ticket on cron job (bex-native: keeps code)
			cronREST := do(t, h, http.MethodPost, "/v1/services/"+cronID+"/shell-ticket", testToken, "")
			var cronRESTBody map[string]any
			_ = json.Unmarshal(cronREST.Body.Bytes(), &cronRESTBody)
			if cronREST.Code != tc.wantStatus || cronRESTBody["code"] != tc.wantCode {
				t.Fatalf("REST cron shell-ticket = %d %s, want %d %s", cronREST.Code, cronREST.Body.String(), tc.wantStatus, tc.wantCode)
			}

			// 6. GraphQL createShellSession on cron job
			cronGQL := do(t, h, http.MethodPost, "/graphql", testToken,
				`{"query":"mutation { createShellSession(id: \"`+cronID+`\") { ticket } }"}`)
			var cronGQLOut map[string]any
			_ = json.Unmarshal(cronGQL.Body.Bytes(), &cronGQLOut)
			if got := graphqlCode(cronGQLOut); got != tc.wantCode {
				t.Fatalf("GraphQL cron createShellSession code = %q (%s), want %q", got, cronGQL.Body.String(), tc.wantCode)
			}

			// Zero jobs or AppJobs created by any refused call.
			var appJobs appv1alpha1.AppJobList
			_ = cl.List(context.Background(), &appJobs)
			if len(jobStore.jobs) != 0 || len(appJobs.Items) != 0 {
				t.Fatalf("refused calls wrote jobs=%d appJobs=%d", len(jobStore.jobs), len(appJobs.Items))
			}

			// Control: web service CreateShellSession attaches to an existing pod
			// and stays unaffected by billing/payment gates.
			webGQL := do(t, h, http.MethodPost, "/graphql", testToken,
				`{"query":"mutation { createShellSession(id: \"`+webID+`\") { ticket } }"}`)
			var webGQLOut map[string]any
			_ = json.Unmarshal(webGQL.Body.Bytes(), &webGQLOut)
			if webGQLOut["errors"] != nil {
				t.Fatalf("web createShellSession unexpectedly refused: %s", webGQL.Body.String())
			}

			// serverActions: under billing enforcement, cron ActionShell reports
			// billing_blocked while web ActionShell stays ready.
			if tc.wantCode == core.BillingErrorEnforced {
				for _, check := range []struct {
					label   string
					id      string
					wantPre string
				}{
					{"cron", cronID, core.PrecondBillingBlocked},
					{"web", webID, ""},
				} {
					actRes := do(t, h, http.MethodPost, "/graphql", testToken,
						`{"query":"{ serverActions(id: \"`+check.id+`\", ownerId: \"`+ws+`\") { action outcome precondition } }"}`)
					var actOut struct {
						Data struct {
							ServerActions []core.ActionDecision `json:"serverActions"`
						} `json:"data"`
						Errors []any `json:"errors"`
					}
					if err := json.Unmarshal(actRes.Body.Bytes(), &actOut); err != nil || len(actOut.Errors) != 0 {
						t.Fatalf("%s serverActions = %d %s (%v)", check.label, actRes.Code, actRes.Body.String(), err)
					}
					var found *core.ActionDecision
					for i := range actOut.Data.ServerActions {
						if actOut.Data.ServerActions[i].Action == core.ActionShell {
							found = &actOut.Data.ServerActions[i]
							break
						}
					}
					if found == nil || found.Outcome != core.DecisionAllowed || found.Precondition != check.wantPre {
						t.Fatalf("%s serverActions shell = %+v, want allowed/%q", check.label, found, check.wantPre)
					}
				}
			}
		})
	}
}
