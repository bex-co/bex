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
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// shellCallers sets the two registries a shell mint tells its callers apart
// by: "cli" is a client bex provisioned, "key-1" a key user-1 made and
// "key-old" one with no recorded creator.
func shellCallers(b *core.Base) *core.Base {
	b.PlatformClients = coretest.PlatformClients{"cli": true}
	b.KeyCreators = coretest.KeyCreators{"key-1": "user-1", "key-old": ""}
	return b
}

func shellService() *Service {
	return &Service{
		Base:              shellCallers(&core.Base{Client: fakeClient(sshApp(), sshPod("web-rs-pod01", "example/web:v2", true)), Namespace: "default"}),
		SSHHost:           "ssh.bex.co",
		ShellTicketSecret: []byte("web-shell-secret"),
		ShellWSURL:        "wss://ssh.bex.co/shell",
	}
}

func operatorCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
}

func TestCreateShellSessionMintsVerifiableTicket(t *testing.T) {
	svc := shellService()
	view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil)
	if err != nil {
		t.Fatalf("CreateShellSession: %v", err)
	}
	if view.URL != "wss://ssh.bex.co/shell" || view.Ticket == "" {
		t.Fatalf("unexpected view: %+v", view)
	}
	claims, err := shellticket.Verify(svc.ShellTicketSecret, view.Ticket, time.Now())
	if err != nil {
		t.Fatalf("minted ticket did not verify: %v", err)
	}
	if claims.Subject != "user-1" || claims.ServiceID != sshServiceID || claims.InstanceID != "" {
		t.Fatalf("claims = %+v", claims)
	}
}

// w9/125: a bex API key's shell ticket names the actions its mint needed
// (one-off jobs and, since a shell reads them, environment variables:
// w33/m974), so the gateway holds the shell to the key's grant; a person's
// names none, and the gateway never asks about it.
func TestCreateShellSessionMarksOnlyAnAPIKeysTicket(t *testing.T) {
	for name, tc := range map[string]struct {
		id   core.Identity
		want []string
	}{
		"api key":       {core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2}, []string{"services.jobs", "services.env.view"}},
		"person":        {core.Identity{Subject: "user-1", Method: core.MethodSession}, nil},
		"the bex CLI's": {core.Identity{Subject: "user-1", ClientID: "cli", Method: core.MethodOAuth2, Human: true, CanonicalScopes: "bex.read bex.sensitive bex.write"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			svc := shellService()
			view, err := svc.CreateShellSession(core.WithIdentity(context.Background(), tc.id), sshServiceID, "", nil)
			if err != nil {
				t.Fatalf("CreateShellSession: %v", err)
			}
			claims, err := shellticket.Verify(svc.ShellTicketSecret, view.Ticket, time.Now())
			if err != nil || !slices.Equal(claims.KeyActions, tc.want) || claims.Subject != tc.id.Subject {
				t.Fatalf("claims = %+v, %v; want KeyActions %q for %s", claims, err, tc.want, tc.id.Subject)
			}
		})
	}
}

func TestCreateShellSessionPinsInstance(t *testing.T) {
	svc := shellService()
	instanceID := ids.DeriveServiceInstance(sshServiceID, "web-rs-pod01")
	view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, instanceID, nil)
	if err != nil {
		t.Fatalf("CreateShellSession: %v", err)
	}
	claims, err := shellticket.Verify(svc.ShellTicketSecret, view.Ticket, time.Now())
	if err != nil || claims.InstanceID != instanceID {
		t.Fatalf("pinned instance not carried: %+v, %v", claims, err)
	}
	if claims.Username() != instanceID {
		t.Errorf("Username() = %q, want the pinned instance", claims.Username())
	}
}

func TestCreateShellSessionUnconfiguredIs503(t *testing.T) {
	svc := shellService()
	svc.ShellTicketSecret = nil
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); !errors.Is(err, core.ErrShellUnavailable) {
		t.Errorf("no secret => %v, want ErrShellUnavailable", err)
	}
	svc = shellService()
	svc.ShellWSURL = ""
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); !errors.Is(err, core.ErrShellUnavailable) {
		t.Errorf("no url => %v, want ErrShellUnavailable", err)
	}
}

func TestCreateShellSessionForeignInstanceIsBadRequest(t *testing.T) {
	svc := shellService()
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "srv-someoneelse-pod9", nil); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("foreign instance => %v, want ErrBadRequest", err)
	}
}

// shellServiceBeside is shellService with a second service of the same
// workspace, "other", and its own Ready pod: what a browser could name
// instead of this service's instance. It answers that pod's instance id.
func shellServiceBeside() (svc *Service, otherInstance string) {
	const otherID = "srv-d5t5d4v8g3c73f5m9pf0"
	other := sshApp()
	other.Name = "other"
	other.Labels[core.LabelAppID] = otherID
	otherPod := sshPod("other-rs-pod09", "example/web:v2", true)
	otherPod.Labels[core.PodLabelApp] = "other"
	svc = shellService()
	svc.Client = fakeClient(sshApp(), sshPod("web-rs-pod01", "example/web:v2", true), other, otherPod)
	return svc, ids.ServiceInstanceID(otherID, otherPod.Name)
}

// w1/m691: the Shell page names the instance it opens, so the server decides
// whether it is the service's. A running instance of another service of the
// same workspace, which the caller may open a shell on under its own service,
// is refused through this one on every surface that mints a ticket.
func TestCreateShellSessionRefusesAnotherServicesInstance(t *testing.T) {
	svc, otherInstance := shellServiceBeside()
	if target, err := svc.ResolveSSHSession(operatorCtx(), otherInstance); err != nil || target.PodName != "other-rs-pod09" {
		t.Fatalf("precondition: the other service's instance should open under its own id: %+v, %v", target, err)
	}

	if view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, otherInstance, nil); !errors.Is(err, core.ErrBadRequest) || view.Ticket != "" {
		t.Errorf("service verb = %+v, %v; want ErrBadRequest and no ticket", view, err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/services/"+sshServiceID+"/shell-ticket?instance="+otherInstance, nil)
	validated(t, mux).ServeHTTP(rec, req.WithContext(operatorCtx()))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "instance does not belong to this service") {
		t.Errorf("REST = %d %s; want 400 and the refusal", rec.Code, rec.Body)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: operatorCtx(), RequestString: `mutation {
		createShellSession(id: "` + sshServiceID + `", instanceId: "` + otherInstance + `") { ticket }
	}`})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "instance does not belong to this service") {
		t.Errorf("GraphQL = %v, %v; want the refusal", res.Data, res.Errors)
	}
}

// The mint checks only the id's service, as it lists no pods. An id that puts
// another service's suffix under this one's passes it and opens nothing: the
// gateway's resolver matches this service's own pods alone.
func TestAnotherServicesSuffixResolvesToNoInstance(t *testing.T) {
	svc, otherInstance := shellServiceBeside()
	spliced := sshServiceID + otherInstance[strings.LastIndex(otherInstance, "-"):]
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, spliced, nil); err != nil {
		t.Fatalf("precondition: the mint lists no pods: %v", err)
	}
	target, err := svc.ResolveSSHSession(operatorCtx(), spliced)
	var refusal *ShellRefusal
	if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &refusal) || refusal.Reason != ShellRefusalInstanceGone || target.PodName != "" {
		t.Fatalf("spliced id = %+v, %v; want an instance_gone not-found and no target", target, err)
	}
}

// w1/m692: the dashboard's Shell mints a new ticket for every try, and each
// mint is authorized again, so a try after the caller's access was revoked
// is refused and gets no ticket.
func TestCreateShellSessionRefusesATryAfterRevocation(t *testing.T) {
	checker := &relationChecker{allow: map[string]bool{core.RelCanViewSensitive: true}}
	svc := shellService()
	svc.Authz = checker
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); err != nil {
		t.Fatalf("first try: %v", err)
	}
	checker.allow[core.RelCanViewSensitive] = false
	view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil)
	if !errors.Is(err, core.ErrForbidden) || view.Ticket != "" {
		t.Fatalf("a try after revocation = %+v, %v; want ErrForbidden and no ticket", view, err)
	}
	if len(checker.asked) < 2 {
		t.Fatalf("authorization asked %v, want a check for each try", checker.asked)
	}
}

// w33/m974: a shell reveals every environment variable and secret file, so
// its ticket is signed only after an uncached can_view_sensitive on the
// service: a member demoted on another replica, whose positive is still
// cached here, gets no ticket.
func TestCreateShellSessionFailsClosedOnFreshRevocation(t *testing.T) {
	svc := shellService()
	recorder := &sshAuthzRecorder{allow: true, freshDeny: true}
	svc.Authz = recorder
	view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil)
	if !errors.Is(err, core.ErrForbidden) || view.Ticket != "" {
		t.Fatalf("a mint on a stale positive = %+v, %v; want ErrForbidden and no ticket", view, err)
	}
	if len(recorder.freshCalls) != 1 || recorder.freshCalls[0].relation != core.RelCanViewSensitive {
		t.Fatalf("fresh checks = %+v, want one can_view_sensitive", recorder.freshCalls)
	}
	recorder.freshDeny = false
	if view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); err != nil || view.Ticket == "" {
		t.Fatalf("a mint the fresh check allows = %+v, %v; want a ticket", view, err)
	}
}

func TestCreateShellSessionRequiresIdentity(t *testing.T) {
	svc := shellService()
	if _, err := svc.CreateShellSession(context.Background(), sshServiceID, "", nil); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("no identity => %v, want ErrForbidden", err)
	}
}

func TestREST_ShellTicketStatuses(t *testing.T) {
	// Unconfigured transport => 503, and no ticket leaks.
	bare, _ := newService(nil, sshApp())
	bareMux := http.NewServeMux()
	bare.RegisterREST(bareMux)
	rec := httptest.NewRecorder()
	validated(t, bareMux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/services/"+sshServiceID+"/shell-ticket", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured => 503, got %d", rec.Code)
	}

	// Configured + an authenticated caller => 201 with a ticket for the gateway URL.
	svc, _ := newService(nil, sshApp())
	svc.ShellTicketSecret = []byte("web-shell-secret")
	svc.ShellWSURL = "wss://ssh.bex.co/shell"
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec = httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/services/"+sshServiceID+"/shell-ticket", nil)
	req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-1", Method: "session"}))
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("configured => 201, got %d: %s", rec.Code, rec.Body)
	}
	var out ShellSessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.Ticket == "" || out.URL != "wss://ssh.bex.co/shell" {
		t.Errorf("unexpected body: %+v", out)
	}
	if _, err := shellticket.Verify(svc.ShellTicketSecret, out.Ticket, time.Now()); err != nil {
		t.Errorf("REST-minted ticket did not verify: %v", err)
	}
}

// w7/114: REST's ?instance= sent blank is refused as GraphQL's instanceId is,
// instead of opening the shell in any running instance; left out, it still
// picks one.
func TestREST_ShellTicketRefusesABlankInstance(t *testing.T) {
	svc, _ := newService(nil, sshApp())
	svc.ShellTicketSecret = []byte("web-shell-secret")
	svc.ShellWSURL = "wss://ssh.bex.co/shell"
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	post := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/services/"+sshServiceID+"/shell-ticket"+query, nil)
		req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-1", Method: "session"}))
		validated(t, mux).ServeHTTP(rec, req)
		return rec
	}
	for _, query := range []string{"?instance=", "?instance=%20"} {
		rec := post(query)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "instance must name an instance of the service") ||
			strings.Contains(rec.Body.String(), `"ticket"`) {
			t.Errorf("%s => %d %s, want 400 naming instance and no ticket", query, rec.Code, rec.Body)
		}
	}
	if rec := post(""); rec.Code != http.StatusCreated {
		t.Errorf("instance left out => %d %s, want 201", rec.Code, rec.Body)
	}
}

func TestCreateShellSessionSuspendedIsConflict(t *testing.T) {
	app := sshApp()
	app.Spec.Suspended = true
	svc := &Service{
		Base:              &core.Base{Client: fakeClient(app), Namespace: "default"},
		SSHHost:           "ssh.bex.co",
		ShellTicketSecret: []byte("web-shell-secret"),
		ShellWSURL:        "wss://ssh.bex.co/shell",
	}
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); !errors.Is(err, core.ErrConflict) {
		t.Errorf("suspended => %v, want ErrConflict", err)
	}
}

// w4/m352: the ticket mint opens during a deploy over a live release (REST and
// GraphQL both reach CreateShellSession), and still refuses a first deploy that
// never went live with its own sentence.
func TestCreateShellSessionDuringDeploy(t *testing.T) {
	for _, phase := range []appv1alpha1.AppPhase{appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying} {
		app := sshApp()
		app.Status.Phase = phase
		svc := shellService()
		svc.Client = fakeClient(app, sshPod("web-rs-pod01", "example/web:v2", true))
		if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); err != nil {
			t.Errorf("%s over a live release: %v, want a ticket", phase, err)
		}
		app = sshApp()
		app.Status.Phase = phase
		app.Status.ActiveRevision, app.Status.Image = "", ""
		svc.Client = fakeClient(app)
		_, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil)
		if !errors.Is(err, core.ErrConflict) || err.Error() != noLiveDeployRefusal {
			t.Errorf("%s first deploy: %v, want the first-deploy 409", phase, err)
		}
	}
}

// shellToken is user-1's OAuth token held by client.
func shellToken(client string, scopes ...string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: "user-1", ClientID: client, Method: core.MethodOAuth2, Human: true, CanonicalScopes: strings.Join(scopes, " "),
	})
}

func shellKey(id string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
}

// A shell takes the export class (ADR012 §7): it is the dashboard's, SSH's or
// the CLI's, as on Render, and no app's a person connected over OAuth. Such an
// app is refused whatever its scopes, on a running service and on a cron job,
// whose temporary instance never starts, and its serverActions row says so. The
// person's session, their API key and the bex CLI open one as before.
func TestAServiceShellTakesTheExportClass(t *testing.T) {
	every := []string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents}
	for name, tc := range map[string]struct {
		ctx  context.Context
		says string // "" opens the shell
	}{
		"a connected app with every scope":             {shellToken("claude", every...), connectedAppRefusal},
		"a connected app without bex.write":            {shellToken("claude", core.ScopeRead, core.ScopeSensitive), connectedAppRefusal},
		"a key with no recorded creator":               {shellKey("key-old"), "no recorded creator"},
		"the person's session":                         {operatorCtx(), ""},
		"the person's API key":                         {shellKey("key-1"), ""},
		"the bex CLI with bex.write and bex.sensitive": {shellToken("cli", core.ScopeRead, core.ScopeWrite, core.ScopeSensitive), ""},
	} {
		t.Run(name, func(t *testing.T) {
			started, wantStarted := 0, 1
			if tc.says != "" {
				wantStarted = 0
			}
			workspace := sshApp().Labels[core.LabelTenant]
			for kind, svc := range map[string]*Service{"web": shellService(), "cron": cronShellService(cronShellApp(), &started)} {
				svc.Workspace = fakeWorkspace{"user-1": workspace, "key-1": workspace, "key-old": workspace}
				view, err := svc.CreateShellSession(tc.ctx, sshServiceID, "", nil)
				opened := err == nil && view.Ticket != ""
				if tc.says == "" && !opened {
					t.Errorf("%s: CreateShellSession = %v, want a ticket", kind, err)
				}
				if tc.says != "" && (opened || !errors.Is(err, core.ErrForbidden) || !strings.Contains(err.Error(), tc.says)) {
					t.Errorf("%s: CreateShellSession = ticket %v, %v; want forbidden saying %q", kind, view.Ticket != "", err, tc.says)
				}

				rows, err := svc.ActionCapabilities(tc.ctx, sshServiceID)
				if err != nil {
					t.Fatalf("%s: ActionCapabilities: %v", kind, err)
				}
				want := core.ActionDecision{Action: core.ActionShell, Outcome: core.DecisionAllowed}
				if tc.says != "" {
					want.Outcome, want.Reason = core.DecisionDenied, core.ReasonInsufficientPermission
				}
				if got := actionByID(t, rows, core.ActionShell); got != want {
					t.Errorf("%s: the shell row = %+v, want %+v", kind, got, want)
				}
			}
			if started != wantStarted {
				t.Errorf("started %d temporary instances, want %d", started, wantStarted)
			}
		})
	}
}
