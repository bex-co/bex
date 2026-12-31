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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/audit"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	belongsWorkspace  = "tea-d0000000000000000w00"
	belongsElsewhere  = "tea-d0000000000000000v00"
	belongsOrg        = "org-d00000000000000000a0"
	belongsService    = "srv-d0000000000000000s00"
	belongsDatabase   = "dpg-d0000000000000000d00"
	belongsProject    = "prj-d0000000000000000p00"
	belongsAttachment = "att-d00000000000000000a0"

	belongsAdmin   = "22222222-2222-4222-8222-222222222222"
	belongsViewer  = "33333333-3333-4333-8333-333333333333"
	belongsVisitor = "11111111-1111-4111-8111-111111111111"

	belongsAddress = "198.51.100.23"
	belongsBrowser = "Mozilla/5.0 (Macintosh) Chrome/131.0.0.0"
)

// belongsPeople are the sessions of the fake Kratos: cookie value to identity.
var belongsPeople = map[string]struct{ subject, email, userID string }{
	"admin":   {belongsAdmin, "admin@example.com", "00000000000000000008"},
	"viewer":  {belongsViewer, "viewer@example.com", "00000000000000000009"},
	"visitor": {belongsVisitor, "visitor@example.com", "00000000000000000007"},
}

// belongsLog is the audit store: what the API records is what its lists read.
type belongsLog struct{ fakeOrganizationAuditStore }

func (l belongsLog) Record(_ context.Context, ev core.AuditEvent) error {
	_, log, _ := strings.Cut(ev.Resource, ":")
	l.rows = append(l.rows, store.AuditRow{
		ID: fmt.Sprintf("aud-d00000000000000000%02d", len(l.rows)), WorkspaceID: log,
		Caller: ev.Caller, CallerMethod: ev.CallerMethod, Verb: ev.Verb, Resource: ev.Resource, Target: ev.Target,
		Outcome: string(ev.Outcome), At: ev.At, Relation: ev.Relation, SourceIP: ev.SourceIP, UserAgent: ev.UserAgent,
		OAuthClientID: ev.OAuthClientID, OAuthAudience: ev.OAuthAudience, OAuthScopes: ev.OAuthScopes,
	})
	return nil
}

// belongsChecker is OpenFGA with one Admin and one Viewer in the workspace, the
// Admin an Owner of the organization, and the visitor Admin of their own.
type belongsChecker struct{}

func (belongsChecker) Check(_ context.Context, subject, relation, object string) (bool, error) {
	switch strings.TrimPrefix(subject, "user:") {
	case belongsAdmin:
		return object == core.WorkspaceObject(belongsWorkspace) || object == core.OrganizationObject(belongsOrg), nil
	case belongsViewer:
		return object == core.WorkspaceObject(belongsWorkspace) && relation == core.RelCanView, nil
	case belongsVisitor:
		return object == core.WorkspaceObject(belongsElsewhere), nil
	}
	return false, nil
}

type belongsAttachments struct{ agentsessions.AttachmentStore }

func (belongsAttachments) GetAgentAttachment(_ context.Context, id string) (store.AgentAttachment, error) {
	if id != belongsAttachment {
		return store.AgentAttachment{}, store.ErrNotFound
	}
	return store.AgentAttachment{ID: id, WorkspaceID: belongsWorkspace, CreatedBy: belongsAdmin}, nil
}

// belongsServer is the composed API over one workspace with a service, a
// database, a project and a shared file. validated answers through the pinned
// Render schema; plain does not, for the rows outside its closed event enum.
func belongsServer(t *testing.T) (validated, plain http.Handler, log belongsLog) {
	t.Helper()
	kratos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who, _ := strings.CutPrefix(r.Header.Get("Cookie"), "ory_kratos_session=")
		person, ok := belongsPeople[who]
		if !ok {
			http.Error(w, `{}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"identity":{"id":%q,"traits":{"email":%q}}}`, person.subject, person.email)
	}))
	t.Cleanup(kratos.Close)

	app := sampleApp("web")
	app.Labels = map[string]string{core.LabelTenant: belongsWorkspace, core.LabelAppID: belongsService, core.LabelServiceName: "web"}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: belongsDatabase, Namespace: "default", Labels: map[string]string{core.LabelTenant: belongsWorkspace}}}
	projects := newConformProjectEnvStore()
	projects.projects[belongsProject] = store.Project{ID: belongsProject, TenantID: belongsWorkspace, Name: "p", CreatedAt: time.Now(), UpdatedAt: time.Now()}

	log = belongsLog{fakeOrganizationAuditStore{&fakeAuditStore{}}}
	base := &core.Base{
		Client: fakeClient(app, db), Namespace: "default", Authz: belongsChecker{}, Audit: log,
		Workspace: coretest.Members{belongsAdmin: {belongsWorkspace}, belongsViewer: {belongsWorkspace}, belongsVisitor: {belongsElsewhere}},
		Plans:     core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanPro, nil }),
	}
	userIDs, emails := auditUserIDs{}, auditEmails{}
	for _, person := range belongsPeople {
		userIDs[person.subject], emails[person.subject] = "own-"+person.userID, person.email
	}
	srv := NewServer(base, Deps{ProjectsStore: projects, Audit: &audit.Service{Base: base, Store: log, UserIDs: userIDs, Emails: emails}})
	srv.HydraAdminURL, srv.KratosURL = fakeHydraURL(t), kratos.URL
	srv.AgentSessions.AttachmentRows = belongsAttachments{}
	proxies, err := core.ParseTrustedProxies("10.244.0.0/16")
	if err != nil {
		t.Fatal(err)
	}
	plain, err = srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	return RequestOriginMiddleware(proxies, buildHandler(t, srv)), RequestOriginMiddleware(proxies, plain), log
}

// belongsCall is one request of a signed-in browser through the trusted edge.
func belongsCall(h http.Handler, who, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.RemoteAddr = "10.244.3.17:52114"
	r.Header.Set("Cookie", "ory_kratos_session="+who)
	r.Header.Set("True-Client-IP", belongsAddress)
	r.Header.Set("User-Agent", belongsBrowser)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// belongsQuery reads field of a log with everything GraphQL says about a row.
func belongsQuery(field string) string {
	body, _ := json.Marshal(map[string]string{"query": "{ " + field + ` { action status actor actorMethod actorId actorEmail sourceIp userAgent
		resource oauthClientId oauthAudience oauthScopes } }`})
	return string(body)
}

// A refused row in a workspace's or an organization's log says what was asked,
// that it was refused and when. It says who asked only when they belong there,
// whichever way the workspace was reached and on every surface that reads the
// log: REST (which the CSV export downloads) and GraphQL (the dashboard's
// table).
func TestARefusalInALogNamesOnlyItsOwnPeople(t *testing.T) {
	const workspaceLog, orgLog = "/v1/owners/" + belongsWorkspace + "/audit-logs", "/v1/organizations/" + belongsOrg + "/audit-logs"
	graphql := func(query string) string {
		body, _ := json.Marshal(map[string]string{"query": query})
		return string(body)
	}
	for _, tc := range []struct{ name, who, method, path, body, log, verb string }{
		{"a service by id", "visitor", "GET", "/v1/services/" + belongsService, "", belongsWorkspace, "apps.Get"},
		{"a Postgres by id", "visitor", "GET", "/v1/postgres/" + belongsDatabase, "", belongsWorkspace, "postgres.GetPostgres"},
		{"a project by id", "visitor", "GET", "/v1/projects/" + belongsProject, "", belongsWorkspace, "projects.Get"},
		{"a shared file", "visitor", "GET", "/v1/agent-attachments/" + belongsAttachment, "", belongsWorkspace, "agentsessions.GetAttachment"},
		{"a write by id", "visitor", "POST", "/v1/services/" + belongsService + "/suspend", "", belongsWorkspace, "apps.Suspend"},
		{"ownerId", "visitor", "GET", "/v1/services?ownerId=" + belongsWorkspace, "", belongsWorkspace, "apps.List"},
		{"the workspace itself", "visitor", "GET", "/v1/owners/" + belongsWorkspace, "", belongsWorkspace, "workspaces.GetWorkspace"},
		{"its audit log", "visitor", "GET", workspaceLog, "", belongsWorkspace, "audit.List"},
		{"a service name it also uses", "visitor", "GET", "/v1/services/web", "", belongsWorkspace, "apps.Get"},
		{"GraphQL", "visitor", "POST", "/graphql", graphql(`{ service(id: "` + belongsService + `") { id } }`), belongsWorkspace, "apps.Get"},
		{"leaving it", "visitor", "POST", "/graphql", graphql(`mutation { leaveWorkspace(workspaceId: "` + belongsWorkspace + `") }`), belongsWorkspace, "members.LeaveWorkspace"},
		{"an organization's log", "visitor", "GET", orgLog, "", belongsOrg, "audit.ListOrganization"},

		{"a member's read", "viewer", "GET", workspaceLog, "", belongsWorkspace, "audit.List"},
		{"a member's write", "viewer", "POST", "/v1/services/" + belongsService + "/suspend", "", belongsWorkspace, "apps.Suspend"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, h, log := belongsServer(t)
			answer := belongsCall(h, tc.who, tc.method, tc.path, tc.body)
			rows := slices.DeleteFunc(slices.Clone(log.rows), func(r store.AuditRow) bool { return r.WorkspaceID != tc.log })
			if len(rows) != 1 {
				t.Fatalf("%d %s left %d rows in the log, want the one refusal: %+v", answer.Code, answer.Body, len(rows), rows)
			}
			row := rows[0]
			if row.Outcome != string(core.AuditDenied) || row.Verb != tc.verb || row.At.IsZero() || row.CallerMethod != core.MethodSession {
				t.Errorf("row = %+v, want %s refused, with its time and the kind of caller", row, tc.verb)
			}

			restPath, field := workspaceLog, `auditLogs(ownerId: "`+belongsWorkspace+`")`
			if tc.log == belongsOrg {
				restPath, field = orgLog, `organizationAuditLogs(organizationId: "`+belongsOrg+`")`
			}
			rest := belongsCall(h, "admin", "GET", restPath+"?includeBexEvents=true", "")
			gql := belongsCall(h, "admin", "POST", "/graphql", belongsQuery(field))
			person := belongsPeople[tc.who]
			for surface, got := range map[string]*httptest.ResponseRecorder{"REST": rest, "GraphQL": gql} {
				body := got.Body.String()
				if got.Code != http.StatusOK || strings.Contains(body, `"errors"`) || !strings.Contains(body, "denied") {
					t.Fatalf("%s = %d %s, want the refused row", surface, got.Code, body)
				}
				facts := []string{person.email, "usr-" + person.userID, belongsAddress, belongsBrowser}
				if surface == "REST" {
					facts = append(facts, person.subject)
				}
				for _, fact := range facts {
					want := tc.who == "viewer" && fact != person.subject
					if strings.Contains(body, fact) != want {
						t.Errorf("%s contains %q = %v, want %v: %s", surface, fact, !want, want, body)
					}
				}
				if tc.who == "visitor" && strings.Contains(body, person.subject) {
					t.Errorf("%s carries the caller's subject: %s", surface, body)
				}
			}
		})
	}
}

// Render's schema requires only actor.type of a log's actor, so a refusal that
// names nobody is still a page Render's clients can read: the event is one of
// Render's own, and the default list is validated against the pinned document.
func TestARefusalThatNamesNobodyMatchesRendersSchema(t *testing.T) {
	h, _, _ := belongsServer(t)
	if w := belongsCall(h, "visitor", "POST", "/v1/services/"+belongsService+"/suspend", ""); w.Code != http.StatusForbidden {
		t.Fatalf("suspend = %d %s, want 403", w.Code, w.Body)
	}
	w := belongsCall(h, "admin", "GET", "/v1/owners/"+belongsWorkspace+"/audit-logs", "")
	var page []struct {
		AuditLog struct {
			Event, Status string
			Actor         map[string]string
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || w.Code != http.StatusOK {
		t.Fatalf("audit log = %d %s (%v)", w.Code, w.Body, err)
	}
	if len(page) != 1 || page[0].AuditLog.Event != "SuspendServiceEvent" || page[0].AuditLog.Status != "error" {
		t.Fatalf("page = %+v, want the refused suspend", page)
	}
	if actor := page[0].AuditLog.Actor; len(actor) != 1 || actor["type"] != "user" {
		t.Errorf("actor = %v, want its type alone", actor)
	}
}
