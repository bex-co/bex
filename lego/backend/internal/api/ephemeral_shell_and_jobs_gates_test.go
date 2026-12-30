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
	"fmt"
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
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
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

// releasedWeb is a Starter web service of workspace ws whose release 3 serves,
// so a shell or a job can start on it.
func releasedWeb(ws, id string) *appv1alpha1.App {
	web := ownedApp("web", ws)
	web.Labels[core.LabelAppID] = id
	web.Labels[store.LabelManagedBy] = store.ManagedByValue
	web.Spec.Type = appv1alpha1.TypeWebService
	web.Spec.Tier = "starter"
	web.Status.ActiveRevision = "rev-3"
	web.Status.Image = "registry.test/web@sha256:3"
	return web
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
//   - holds a client bex provisioned to bex.sensitive beside its class's
//     bex.write (403 insufficient_token_scope naming the one it lacks);
//   - enforces {KeyServicesJobs, KeyServicesEnv} on scoped API keys;
//   - enforces Protected Environment Admin-only via appsSvc.ProtectionGuard()
//     wired into jobsSvc (Developer refused 403 with zero jobs/AppJobs; Admin
//     succeeds 201), stripping non-Render codes on REST per w8/411;
//   - accepts chunked/HTTP2 empty bodies (ContentLength == -1) with 201.
func TestEphemeralShellComposedServerGates(t *testing.T) {
	t.Run("a provisioned client needs both bex.write and bex.sensitive", func(t *testing.T) {
		for held, missing := range map[string]string{core.ScopeWrite: core.ScopeSensitive, core.ScopeSensitive: core.ScopeWrite} {
			h, _, _ := scopedAPI(t, "identity-1", "bex-cli", "openid "+held, []string{bexResource}, map[string]bool{"bex-cli": true})
			assertRESTInsufficientScope(t, do(t, h, http.MethodPost, "/v1/services/web/ephemeral-shell", testToken, ""), missing)
		}
	})

	t.Run("scoped API key requires both services.jobs and services.env.view", func(t *testing.T) {
		web := releasedWeb("tea-a", ids.New(ids.Service))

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
			KeyCreators: coretest.KeyCreators{
				"key-jobs-only": "user-1", "key-env-only": "user-1", "key-jobs-env": "user-1",
			},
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
			web := releasedWeb(ws, srvID)
			web.Labels[core.LabelEnvironment] = "env-prod00000000000000"

			cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(web).
				WithStatusSubresource(&appv1alpha1.AppJob{}).Build()
			runAppJobShells(t, cl)
			jobStore := &conformJobStore{jobs: map[string]store.Job{}}
			base := &core.Base{
				Client:    cl,
				Namespace: "default",
				Workspace: fixedWorkspaceResolver{tenant: ws},
				Authz:     authz,
				// testToken is a key with a recorded creator.
				KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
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

// TestServiceShellsTakeTheExportClassAcrossSurfaces drives every way to open a
// service's shell through the composed Server: a web service's and a cron job's
// ticket over REST and GraphQL, and an ephemeral shell over REST. No app a
// person connected over OAuth opens one, as on Render, and a refused call leaves
// no job row and no AppJob. The dashboard's session, the bex CLI, bex Desktop
// and an API key with a recorded creator open every one.
func TestServiceShellsTakeTheExportClassAcrossSurfaces(t *testing.T) {
	const ws = "tea-a"
	scoped := func(client string, platform bool, scopes ...string) core.Identity {
		return core.Identity{
			Subject: "user-1", Method: core.MethodOAuth2, Human: true, ClientID: client, PlatformClient: platform,
			CanonicalScopes: strings.Join(scopes, " "), AcceptedAudience: bexResource,
		}
	}
	const app = "FORBIDDEN: " + connectedAppRefusal
	for name, tc := range map[string]struct {
		id   core.Identity
		says string // the refusal; "" opens the shell
	}{
		"a connected app with every scope":  {connectedAgent(), app},
		"a connected app without bex.write": {scoped("claude", false, core.ScopeRead, core.ScopeSensitive), core.InsufficientScopeCode + ": "},
		"a connected app without bex.sensitive": {
			scoped("claude", false, core.ScopeRead, core.ScopeWrite), app},
		"a key with no recorded creator": {keyOf("key-old"), "FORBIDDEN: this API key has no recorded creator"},
		"the dashboard's session":        {sessionOf("user-1"), ""},
		"the bex CLI":                    {scoped("429024F5E608930E2A65EF92591A25CC", true, core.ScopeRead, core.ScopeWrite, core.ScopeSensitive), ""},
		"bex Desktop":                    {scoped("bex-desktop", true, core.ScopeRead, core.ScopeWrite, core.ScopeSensitive), ""},
		"the person's API key":           {keyOf("key-1"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			web, cron := releasedWeb(ws, ids.New(ids.Service)), releasedWeb(ws, ids.New(ids.Service))
			cron.Name, cron.Spec.Type, cron.Spec.Schedule = "nightly", appv1alpha1.TypeCronJob, "0 * * * *"
			cl := fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(web, cron).
				WithStatusSubresource(&appv1alpha1.AppJob{}).Build()
			runAppJobShells(t, cl)
			jobStore := &conformJobStore{jobs: map[string]store.Job{}}
			srv := withSchema(t, NewServer(&core.Base{
				Client: cl, Namespace: "default", Workspace: fixedWorkspaceResolver{tenant: ws}, Authz: allowAllChecker{},
				PlatformClients: coretest.PlatformClients{"429024F5E608930E2A65EF92591A25CC": true, "bex-desktop": true, "bex-mobile": true},
				KeyCreators:     coretest.KeyCreators{"key-1": "user-1", "key-old": ""},
			}, Deps{JobStore: jobStore, ShellTicketSecret: []byte("test-shell-ticket-secret-32bytes!"), ShellWSURL: "wss://ssh.bex.co/shell"}))
			srv.Jobs.ShellReadyTimeout = 5 * time.Second

			answers := map[string]string{}
			for call, path := range map[string]string{
				"REST web shell-ticket":  web.Labels[core.LabelAppID] + "/shell-ticket",
				"REST cron shell-ticket": cron.Labels[core.LabelAppID] + "/shell-ticket",
				"REST ephemeral-shell":   web.Labels[core.LabelAppID] + "/ephemeral-shell",
			} {
				status, body := restAs(t, srv, tc.id, http.MethodPost, "/v1/services/"+path, "")
				answers[call] = fmt.Sprintf("%v: %v", body["code"], body["message"])
				if (status == http.StatusCreated) != (tc.says == "") || (status == http.StatusForbidden) != (tc.says != "") {
					t.Errorf("%s = %d %v", call, status, body)
				}
			}
			for call, id := range map[string]string{"GraphQL web": web.Labels[core.LabelAppID], "GraphQL cron": cron.Labels[core.LabelAppID]} {
				out := graphqlDo(t, srv, tc.id, `mutation { createShellSession(id: "`+id+`") { ticket } }`)
				answers[call] = graphqlCode(out) + ": " + graphqlMessage(out)
				if (out["errors"] == nil) != (tc.says == "") {
					t.Errorf("%s = %v", call, out)
				}
			}
			for call, answer := range answers {
				if tc.says != "" && !strings.HasPrefix(answer, tc.says) {
					t.Errorf("%s = %q, want %q", call, answer, tc.says)
				}
			}

			// The ephemeral shell and each cron ticket start one instance.
			want := 3
			if tc.says != "" {
				want = 0
			}
			var appJobs appv1alpha1.AppJobList
			if err := cl.List(context.Background(), &appJobs); err != nil {
				t.Fatal(err)
			}
			if len(jobStore.jobs) != want || len(appJobs.Items) != want {
				t.Errorf("%d job rows and %d AppJobs, want %d of each", len(jobStore.jobs), len(appJobs.Items), want)
			}
		})
	}
}

// TestCreateJobScopesAcrossSurfaces holds a one-off job's create to the scopes
// and grants it needs, through the composed Server on REST, GraphQL and MCP: a
// person's OAuth token needs both bex.write and bex.sensitive, since the command
// runs with the service's variables and secret files, while a scoped API key
// needs Services Read & write alone, as in Render's API-keys table (ADR118).
func TestCreateJobScopesAcrossSurfaces(t *testing.T) {
	const ws = "tea-a"
	type fixture struct {
		srv    *Server
		grants *grantStore
		sink   *fakeAuditSink
		jobs   *conformJobStore
		cl     client.Client
		webID  string
	}
	setup := func(t *testing.T) fixture {
		t.Helper()
		f := fixture{
			grants: &grantStore{grants: map[string]core.KeyGrant{}},
			sink:   &fakeAuditSink{},
			jobs:   &conformJobStore{jobs: map[string]store.Job{}},
			webID:  ids.New(ids.Service),
		}
		web := releasedWeb(ws, f.webID)
		f.cl = fake.NewClientBuilder().WithScheme(testScheme()).WithObjects(web).
			WithStatusSubresource(&appv1alpha1.AppJob{}).Build()
		f.srv = NewServer(&core.Base{
			Client:    f.cl,
			Namespace: "default",
			Workspace: fixedWorkspaceResolver{tenant: ws},
			Authz:     allowAllChecker{},
			KeyGrants: f.grants,
			Audit:     f.sink,
		}, Deps{JobStore: f.jobs})
		schema, err := f.srv.newSchema()
		if err != nil {
			t.Fatal(err)
		}
		f.srv.schema = schema
		return f
	}
	// create asks for one job on each surface and returns the three answers.
	create := func(t *testing.T, f fixture, id core.Identity) (int, map[string]any, map[string]any, *mcp.CallToolResult) {
		t.Helper()
		status, rest := restAs(t, f.srv, id, http.MethodPost, "/v1/services/"+f.webID+"/jobs", `{"startCommand":"echo hi"}`)
		gql := graphqlDo(t, f.srv, id, `mutation { createJob(serviceId: "`+f.webID+`", startCommand: "echo hi") { id } }`)
		tool := mcpCall(t, f.srv, id, "create_job", map[string]any{"serviceId": f.webID, "startCommand": "echo hi"})
		return status, rest, gql, tool
	}
	wantJobs := func(t *testing.T, f fixture, want int) {
		t.Helper()
		var appJobs appv1alpha1.AppJobList
		if err := f.cl.List(context.Background(), &appJobs); err != nil {
			t.Fatal(err)
		}
		if len(f.jobs.jobs) != want || len(appJobs.Items) != want {
			t.Errorf("jobs = %d, AppJobs = %d, want %d of each", len(f.jobs.jobs), len(appJobs.Items), want)
		}
	}
	token := func(scopes ...string) core.Identity {
		return core.Identity{
			Subject: "identity-1", Method: "oauth2", ClientID: "dcr-client", Human: true,
			CanonicalScopes: strings.Join(scopes, " "), AcceptedAudience: bexResource,
		}
	}

	for _, tc := range []struct {
		held, missing string
		atDispatch    int // refused before the verb runs
	}{
		{core.ScopeWrite, core.ScopeSensitive, 3},
		{core.ScopeSensitive, core.ScopeWrite, 0},
	} {
		t.Run(tc.held+" alone needs "+tc.missing, func(t *testing.T) {
			f := setup(t)
			status, rest, gql, tool := create(t, f, token(tc.held))
			params, _ := rest["params"].(map[string]any)
			if status != http.StatusForbidden || rest["code"] != core.InsufficientScopeCode || params["required"] != tc.missing {
				t.Errorf("REST = %d %v, want 403 %s requiring %s", status, rest, core.InsufficientScopeCode, tc.missing)
			}
			errs, _ := gql["errors"].([]any)
			if len(errs) == 0 {
				t.Fatalf("GraphQL = %v, want a refusal", gql)
			}
			ext, _ := errs[0].(map[string]any)["extensions"].(map[string]any)
			if ext["code"] != core.InsufficientScopeCode || ext["required"] != tc.missing {
				t.Errorf("GraphQL extensions = %v, want %s requiring %s", ext, core.InsufficientScopeCode, tc.missing)
			}
			if text := mcpText(tool); !tool.IsError || !strings.Contains(text, core.InsufficientScopeCode) || !strings.Contains(text, tc.missing) {
				t.Errorf("MCP = isError=%v %q, want %s naming %s", tool.IsError, text, core.InsufficientScopeCode, tc.missing)
			}
			wantJobs(t, f, 0)
			if denied := auditOfVerb(f.sink.events, core.AuditVerbScopeClass); len(denied) != tc.atDispatch {
				t.Errorf("dispatch denials = %+v, want %d", denied, tc.atDispatch)
			}
		})
	}

	admitted := func(name string, id core.Identity, grant ...string) {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			if grant != nil {
				f.grants.set(id.Subject, grantOf(grant...))
			}
			status, rest, gql, tool := create(t, f, id)
			if status != http.StatusCreated {
				t.Errorf("REST = %d %v, want 201", status, rest)
			}
			if gql["errors"] != nil {
				t.Errorf("GraphQL = %v, want a job", gql)
			}
			if tool.IsError {
				t.Errorf("MCP = %q, want a job", mcpText(tool))
			}
			wantJobs(t, f, 3)
			if denied := auditOfVerb(f.sink.events, core.AuditVerbScopeClass); len(denied) != 0 {
				t.Errorf("dispatch denials = %+v, want none", denied)
			}
		})
	}
	admitted("both scopes", token(core.ScopeWrite, core.ScopeSensitive))
	admitted("a key with Services Read & write", keyOf("key-services"), "services:read_write")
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
			web := releasedWeb(ws, webID)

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
				// testToken is a key with a recorded creator.
				KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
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
