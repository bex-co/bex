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
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apikeys"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// environmentRoles is a Scale workspace with a member of each role, against
// real Postgres and real OpenFGA (model.fga), a Developer's API key, and an app
// that an Admin and a Developer each connected with OAuth.
type environmentRoles struct {
	st      *store.PGStore
	pool    *pgxpool.Pool
	kube    client.Client
	srv     *Server
	ws      string
	callers map[string]core.Identity
	// web is a service, and db a Postgres with backups, that a test places by
	// hand.
	web, db string
}

func newEnvironmentRoles(t *testing.T) *environmentRoles {
	t.Helper()
	fgaURL := os.Getenv("BEX_TEST_OPENFGA_URL")
	if fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_OPENFGA_URL not set")
	}
	ctx, pool, st := ownerGuardPG(t)
	f := &environmentRoles{st: st, pool: pool, callers: map[string]core.Identity{}}

	run := uniqueRunSuffix()
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)
	subject := func(role string) string { return role + "-" + run }
	ws, err := f.st.CreateWorkspace(ctx, "ip-rules-"+run, store.PlanScale, subject("admin"))
	if err != nil {
		t.Fatal(err)
	}
	f.ws = ws.ID
	for _, role := range []string{"admin", "developer", "contributor", "viewer", "billing"} {
		if role != "admin" {
			if err := f.st.AddMember(ctx, subject(role), ws.ID, role); err != nil {
				t.Fatal(err)
			}
		}
		if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+subject(role), role); err != nil {
			t.Fatal(err)
		}
		f.callers[role] = sessionOf(subject(role))
	}
	for _, role := range []string{"admin", "developer"} {
		app := connectedAgent()
		app.Subject = subject(role)
		f.callers[role+"'s connected app"] = app
	}

	db := conformDatabase(ids.New(ids.Postgres))
	db.Labels = core.TenantLabels(f.ws)
	db.Spec.Name, db.Spec.Plan, db.Status.BackupsEnabled = "orders", "basic-256mb", true
	f.db = db.Name
	f.kube = fakeClient(db, &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "barmancloud.cnpg.io/v1", "kind": "ObjectStore",
		"metadata": map[string]any{"name": "bex-tenant-postgres", "namespace": "default"},
		"status": map[string]any{"serverRecoveryWindow": map[string]any{db.Name: map[string]any{
			"firstRecoverabilityPoint": time.Now().Add(-48 * time.Hour).UTC().Format(time.RFC3339),
			"lastSuccessfulBackupTime": time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339),
		}}},
	}})

	resolver := tenancy.NewTenantService(f.st, roles)
	keys := &creatorKeys{run: run, keys: map[string]apikeys.APIKey{}}
	f.srv = withSchema(t, NewServer(&core.Base{
		Client: f.kube, Namespace: "default",
		Authz: checker, Workspace: resolver, PlatformClients: coretest.PlatformClients{},
		KeyCreators: keys, KeyGrants: resolver,
	}, Deps{
		Store: f.st, WorkspaceStore: f.st, MembersStore: f.st,
		MembersGranter: roles, MembersRevoker: roles, APIKeys: keys, KeyBinder: resolver,
		ProjectsStore: f.st, EnvironmentsStore: f.st, DeployStore: f.st, EventStore: f.st, AppPlacements: f.st,
	}))
	status, body := restAs(t, f.srv, f.callers["admin"], http.MethodPost, "/v1/services", fmt.Sprintf(
		`{"type":"web_service","name":"web-%s","ownerId":%q,"image":{"imagePath":"nginx"},"serviceDetails":{"plan":"starter"}}`, run, f.ws))
	if status != http.StatusCreated {
		t.Fatalf("create the service: %d %v", status, body)
	}
	f.web = body["service"].(map[string]any)["id"].(string)
	status, body = restAs(t, f.srv, f.callers["developer"], http.MethodPost, "/v1/api-keys", fmt.Sprintf(`{"name":"ci","ownerId":%q}`, f.ws))
	if status != http.StatusCreated {
		t.Fatalf("the Developer mints a key: %d %v", status, body)
	}
	f.callers["developer's API key"] = keyOf(body["id"].(string))
	return f
}

// environment creates an environment with settings in the project.
func (f *environmentRoles) environment(t *testing.T, projectID, name string, settings store.EnvironmentACLPatch) string {
	t.Helper()
	ctx := context.Background()
	e, err := f.st.CreateEnvironment(ctx, projectID, f.ws, name)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.st.UpdateEnvironmentACL(ctx, e.ID, settings); err != nil {
		t.Fatal(err)
	}
	return ids.EnvironmentPublicID(e.ID)
}

// The three surfaces' answers, reduced to: done (nil), refused for want of
// permission (core.ErrForbidden), or anything else.
func (f *environmentRoles) rest(t *testing.T, as core.Identity, method, path, body string) error {
	status, out := restAs(t, f.srv, as, method, path, body)
	switch {
	case status < 300:
		return nil
	case status == http.StatusForbidden:
		return core.ErrForbidden
	}
	return fmt.Errorf("%s %s = %d %v", method, path, status, out)
}

func (f *environmentRoles) gql(t *testing.T, as core.Identity, format string, args ...any) error {
	out := graphqlDo(t, f.srv, as, "mutation { "+fmt.Sprintf(format, args...)+" }")
	switch graphqlCode(out) {
	case "FORBIDDEN", core.ProtectedPlacementCode:
		return core.ErrForbidden
	}
	if out["errors"] != nil {
		return fmt.Errorf("%s = %v", format, out)
	}
	return nil
}

func (f *environmentRoles) mcp(t *testing.T, as core.Identity, tool string, args map[string]any) error {
	res := mcpCall(t, f.srv, as, tool, args)
	text := mcpText(res)
	switch {
	case !res.IsError:
		return nil
	case strings.HasPrefix(text, "FORBIDDEN:"), strings.HasPrefix(text, core.ProtectedPlacementCode+":"):
		return core.ErrForbidden
	}
	return fmt.Errorf("%s %v = %s", tool, args, text)
}

// environmentState is what the writes of the role matrix change.
type environmentState struct {
	Exists, Isolated bool
	Status           string
	Rules            []string
	Web              string // the environment the service is in
}

func (f *environmentRoles) state(t *testing.T, environmentID string) environmentState {
	t.Helper()
	ctx := context.Background()
	placed, err := f.st.GetAppPlacements(ctx, []string{f.web})
	if err != nil {
		t.Fatal(err)
	}
	s := environmentState{Web: ids.EnvironmentPublicID(placed[f.web].EnvironmentID)}
	e, err := f.st.GetEnvironment(ctx, ids.EnvironmentStorageID(environmentID))
	if errors.Is(err, store.ErrNotFound) {
		return s
	}
	if err != nil {
		t.Fatal(err)
	}
	s.Exists, s.Status, s.Isolated, s.Rules = true, e.ProtectedStatus, e.NetworkIsolationEnabled, []string{}
	for _, r := range e.IPAllowList {
		s.Rules = append(s.Rules, r.CIDRBlock)
	}
	return s
}

// environmentKinds is the environments the matrices run on. Only the protected
// ones are a workspace Admin's to change.
var environmentKinds = map[string]store.EnvironmentACLPatch{
	"open":                       {},
	"IP-restricted":              {IPAllowList: new([]core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}})},
	"isolated":                   {NetworkIsolationEnabled: new(true), IPAllowList: new([]core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}})},
	"protected":                  {ProtectedStatus: new(core.ProtectedStatusProtected), IPAllowList: new([]core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}})},
	"protected, and open to all": {ProtectedStatus: new(core.ProtectedStatusProtected)},
	"protected and isolated":     {ProtectedStatus: new(core.ProtectedStatusProtected), NetworkIsolationEnabled: new(true)},
}

// environmentWrite is one change of environment env, made on each surface.
type environmentWrite struct {
	// adminOnly is a change that is an Admin's on any environment.
	adminOnly bool
	// connectedApp is whether an app connected with OAuth may make it on an
	// environment that restricts nothing.
	connectedApp bool
	// from is where the service is before it: env, home, or nowhere.
	from func(env, home string) string
	on   map[string]func(t *testing.T, as core.Identity, env, home string) error
	// want makes s what the write leaves; nil when it moves the service in.
	want func(s *environmentState, home string)
}

// ipRules replaces env's inbound IP rules with cidrs on each surface.
func (f *environmentRoles) ipRules(t *testing.T, connectedApp bool, cidrs ...string) environmentWrite {
	entries := []map[string]string{}
	for _, cidr := range cidrs {
		entries = append(entries, map[string]string{"cidrBlock": cidr, "description": "set by a role"})
	}
	raw, list := mustJSON(t, entries), mustJSON(t, append([]string{}, cidrs...))
	return environmentWrite{
		connectedApp: connectedApp,
		on: map[string]func(*testing.T, core.Identity, string, string) error{
			"REST": func(t *testing.T, as core.Identity, env, _ string) error {
				return f.rest(t, as, http.MethodPatch, "/v1/environments/"+env, `{"ipAllowList":`+string(raw)+`}`)
			},
			"GraphQL": func(t *testing.T, as core.Identity, env, _ string) error {
				return f.gql(t, as, `updateEnvironment(id: %q, ipAllowList: %s) { id }`, env, list)
			},
			"MCP": func(t *testing.T, as core.Identity, env, _ string) error {
				return f.mcp(t, as, "update_environment", map[string]any{"id": env, "ipAllowList": entries})
			},
		},
		want: func(s *environmentState, _ string) { s.Rules = append([]string{}, cidrs...) },
	}
}

// toggle turns field, protection or network isolation, on or off on each
// surface, whichever want says it is not.
func (f *environmentRoles) toggle(t *testing.T, field string, want func(*environmentState, string)) environmentWrite {
	value := func(t *testing.T, env string) any {
		s := f.state(t, env)
		if want(&s, ""); field == "protectedStatus" {
			return s.Status
		}
		return s.Isolated
	}
	body := func(v any) string { return string(mustJSON(t, v)) }
	return environmentWrite{
		adminOnly: true,
		on: map[string]func(*testing.T, core.Identity, string, string) error{
			"REST": func(t *testing.T, as core.Identity, env, _ string) error {
				return f.rest(t, as, http.MethodPatch, "/v1/environments/"+env, body(map[string]any{field: value(t, env)}))
			},
			"GraphQL": func(t *testing.T, as core.Identity, env, _ string) error {
				return f.gql(t, as, `updateEnvironment(id: %q, %s: %s) { id }`, env, field, body(value(t, env)))
			},
			"MCP": func(t *testing.T, as core.Identity, env, _ string) error {
				return f.mcp(t, as, "update_environment", map[string]any{"id": env, field: value(t, env)})
			},
		},
		want: want,
	}
}

// Render's boundary for an environment is protection
// (render.com/docs/inbound-ip-rules: a Developer changes "Non-protected
// environments only"; w6/m1175). On REST, GraphQL and MCP alike, a Developer
// sets, narrows and lifts an unprotected environment's inbound IP rules, moves
// a service into and out of it and deletes it, also when it is isolated or
// restricted; protection and network isolation, and everything about a
// protected environment, are an Admin's; the other roles change nothing; and an
// app either of them connected with OAuth changes nothing about an environment
// that restricts access (ADR012 § 7). A refused write leaves everything as it
// was.
func TestWhoChangesAnEnvironmentOnEverySurfaceE2E(t *testing.T) {
	f := newEnvironmentRoles(t)
	ctx := context.Background()
	inEnv := func(env, _ string) string { return env }
	inHome := func(_, home string) string { return home }
	writes := map[string]environmentWrite{
		"narrowing the rules": f.ipRules(t, false, "198.51.100.0/24", "203.0.113.0/24"),
		"denying everyone":    f.ipRules(t, false),
		"lifting the rules":   f.ipRules(t, true, "0.0.0.0/0"),
		"protection": f.toggle(t, "protectedStatus", func(s *environmentState, _ string) {
			s.Status = map[string]string{core.ProtectedStatusProtected: core.ProtectedStatusUnprotected, core.ProtectedStatusUnprotected: core.ProtectedStatusProtected}[s.Status]
		}),
		"network isolation": f.toggle(t, "networkIsolationEnabled", func(s *environmentState, _ string) { s.Isolated = !s.Isolated }),
		"moving a service out": {
			connectedApp: true, from: inEnv,
			on: map[string]func(*testing.T, core.Identity, string, string) error{
				"REST": func(t *testing.T, as core.Identity, _, home string) error {
					return f.rest(t, as, http.MethodPost, "/v1/environments/"+home+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, f.web))
				},
				"GraphQL": func(t *testing.T, as core.Identity, _, home string) error {
					return f.gql(t, as, `moveEnvironmentResources(environmentId: %q, resourceIds: [%q]) { id }`, home, f.web)
				},
				"MCP": func(t *testing.T, as core.Identity, _, home string) error {
					return f.mcp(t, as, "update_environment", map[string]any{"id": home, "serviceIds": []string{f.web}})
				},
			},
			want: func(s *environmentState, home string) { s.Web = home },
		},
		"moving a service in": {
			connectedApp: true, from: inHome,
			on: map[string]func(*testing.T, core.Identity, string, string) error{
				"REST": func(t *testing.T, as core.Identity, env, _ string) error {
					return f.rest(t, as, http.MethodPost, "/v1/environments/"+env+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, f.web))
				},
				"GraphQL": func(t *testing.T, as core.Identity, env, _ string) error {
					return f.gql(t, as, `moveEnvironmentResources(environmentId: %q, resourceIds: [%q]) { id }`, env, f.web)
				},
				"MCP": func(t *testing.T, as core.Identity, env, _ string) error {
					return f.mcp(t, as, "update_environment", map[string]any{"id": env, "serviceIds": []string{f.web}})
				},
			},
		},
		"deleting it": {
			connectedApp: true,
			on: map[string]func(*testing.T, core.Identity, string, string) error{
				"REST": func(t *testing.T, as core.Identity, env, _ string) error {
					return f.rest(t, as, http.MethodDelete, "/v1/environments/"+env, "")
				},
				"GraphQL": func(t *testing.T, as core.Identity, env, _ string) error {
					return f.gql(t, as, `deleteEnvironment(id: %q)`, env)
				},
				"MCP": func(t *testing.T, as core.Identity, env, _ string) error {
					return f.mcp(t, as, "delete_environment", map[string]any{"id": env})
				},
			},
			want: func(s *environmentState, _ string) { *s = environmentState{Web: s.Web} },
		},
	}

	for kind, settings := range environmentKinds {
		project, err := f.st.CreateProject(ctx, f.ws, "stack "+kind)
		if err != nil {
			t.Fatal(err)
		}
		home := f.environment(t, project.ID, "home", store.EnvironmentACLPatch{})
		n := 0
		for change, write := range writes {
			for surface, send := range write.on {
				for caller, as := range f.callers {
					t.Run(fmt.Sprintf("%s/%s/%s/%s", kind, change, surface, caller), func(t *testing.T) {
						n++
						env := f.environment(t, project.ID, fmt.Sprintf("env %d", n), settings)
						in := ""
						if write.from != nil {
							in = write.from(env, home)
						}
						if _, err := f.pool.Exec(ctx, `UPDATE apps SET environment_id=NULLIF($2,''), project_id=CASE WHEN $2='' THEN NULL ELSE $3 END WHERE id=$1`,
							f.web, ids.EnvironmentStorageID(in), project.ID); err != nil {
							t.Fatal(err)
						}
						before := f.state(t, env)
						want := before
						allowed := false
						switch caller {
						case "admin":
							allowed = true
						case "developer", "developer's API key":
							allowed = !write.adminOnly && !strings.HasPrefix(kind, "protected")
						case "admin's connected app", "developer's connected app":
							allowed = write.connectedApp && kind == "open"
						}
						if allowed {
							if write.want != nil {
								write.want(&want, home)
							} else {
								want.Web = env
							}
						}
						err := send(t, as, env, home)
						if allowed && err != nil || !allowed && !errors.Is(err, core.ErrForbidden) {
							t.Errorf("the write = %v, want allowed %v", err, allowed)
						}
						if got := f.state(t, env); !reflect.DeepEqual(got, want) {
							t.Errorf("it left %+v, want %+v", got, want)
						}
					})
				}
			}
		}
	}
}

// A recovery into another environment takes the database's data there, so on
// every surface it asks what moving the database there asks (w6/512): a
// Developer, in person or through their key, recovers out of and into any
// unprotected environment, isolated or not, and an app connected with OAuth
// neither when it restricts access. One that names no environment stays in the
// source's, where that app may create too. A protected environment, isolated or
// not, is an Admin's either way, and a refused recovery leaves no database.
func TestWhoRecoversAPostgresIntoAnotherEnvironmentE2E(t *testing.T) {
	f := newEnvironmentRoles(t)
	ctx := context.Background()
	project, err := f.st.CreateProject(ctx, f.ws, "stack")
	if err != nil {
		t.Fatal(err)
	}
	home := f.environment(t, project.ID, "home", store.EnvironmentACLPatch{})
	arguments := func(more map[string]any, environmentID string) map[string]any {
		if environmentID != "" {
			more["environmentId"] = environmentID
		}
		return more
	}
	recoveries := map[string]func(t *testing.T, as core.Identity, to string) error{
		"REST": func(t *testing.T, as core.Identity, to string) error {
			return f.rest(t, as, http.MethodPost, "/v1/postgres/"+f.db+"/recovery", string(mustJSON(t, arguments(map[string]any{"restoreName": "restored"}, to))))
		},
		"REST, bex's own route": func(t *testing.T, as core.Identity, to string) error {
			return f.rest(t, as, http.MethodPost, "/v1/postgres/"+f.db+"/recover", string(mustJSON(t, arguments(map[string]any{"name": "restored"}, to))))
		},
		"GraphQL": func(t *testing.T, as core.Identity, to string) error {
			args := ""
			for k, v := range arguments(map[string]any{}, to) {
				args += ", " + k + ": " + printLiteral(v)
			}
			return f.gql(t, as, `recoverDatabase(id: %q, name: "restored"%s) { id }`, f.db, args)
		},
		"MCP": func(t *testing.T, as core.Identity, to string) error {
			return f.mcp(t, as, "recover_postgres", arguments(map[string]any{"postgresId": f.db, "name": "restored"}, to))
		},
	}
	// restored is the environment of each database but the source, which it
	// deletes.
	restored := func(t *testing.T) []string {
		t.Helper()
		var list appv1alpha1.DatabaseList
		if err := f.kube.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		in := []string{}
		for _, db := range list.Items {
			if db.Name == f.db {
				continue
			}
			in = append(in, ids.EnvironmentPublicID(db.Labels[core.LabelEnvironment]))
			if err := f.kube.Delete(ctx, &db); err != nil {
				t.Fatal(err)
			}
		}
		return in
	}
	for kind, settings := range environmentKinds {
		env := f.environment(t, project.ID, kind, settings)
		for way, path := range map[string]struct{ from, to, lands string }{
			"out of it":    {env, home, home},
			"into it":      {home, env, env},
			"and stays":    {env, "", env},
			"from nowhere": {"", env, env},
		} {
			for surface, send := range recoveries {
				for caller, as := range f.callers {
					t.Run(fmt.Sprintf("%s/%s/%s/%s", kind, way, surface, caller), func(t *testing.T) {
						var source appv1alpha1.Database
						if err := f.kube.Get(ctx, client.ObjectKey{Namespace: "default", Name: f.db}, &source); err != nil {
							t.Fatal(err)
						}
						core.SetLabel(&source, core.LabelEnvironment, ids.EnvironmentStorageID(path.from))
						if err := f.kube.Update(ctx, &source); err != nil {
							t.Fatal(err)
						}
						allowed := false
						switch caller {
						case "admin":
							allowed = true
						case "developer", "developer's API key":
							allowed = !strings.HasPrefix(kind, "protected")
						case "admin's connected app", "developer's connected app":
							allowed = kind == "open" || path.to == "" && !strings.HasPrefix(kind, "protected")
						}
						err := send(t, as, path.to)
						if allowed && err != nil || !allowed && !errors.Is(err, core.ErrForbidden) {
							t.Errorf("the recovery = %v, want allowed %v", err, allowed)
						}
						want := []string{}
						if allowed {
							want = []string{path.lands}
						}
						if got := restored(t); !slices.Equal(got, want) {
							t.Errorf("it left databases in %v, want %v", got, want)
						}
					})
				}
			}
		}
	}
}

// Creating an environment, alone or with its project, asks what changing the
// settings a new one starts with to its own would.
func TestWhoCreatesARestrictedEnvironmentOnEverySurfaceE2E(t *testing.T) {
	f := newEnvironmentRoles(t)
	ctx := context.Background()
	project, err := f.st.CreateProject(ctx, f.ws, "stack")
	if err != nil {
		t.Fatal(err)
	}
	rules := []any{map[string]any{"cidrBlock": "10.0.0.0/8", "description": "office"}}
	for name, settings := range map[string]map[string]any{
		"with IP rules":                 {"ipAllowList": rules},
		"that denies everyone":          {"ipAllowList": []any{}},
		"that is protected":             {"protectedStatus": "protected"},
		"that is isolated":              {"networkIsolationEnabled": true},
		"with IP rules and protected":   {"ipAllowList": rules, "protectedStatus": "protected"},
		"with IP rules and isolated":    {"ipAllowList": rules, "networkIsolationEnabled": true},
		"that restricts nothing at all": {},
	} {
		_, status := settings["protectedStatus"]
		_, isolated := settings["networkIsolationEnabled"]
		with := func(more map[string]any) map[string]any {
			maps.Copy(more, settings)
			return more
		}
		args := "" // the settings as GraphQL arguments
		for k, v := range settings {
			args += ", " + k + ": " + printLiteral(v)
		}
		body := func(v map[string]any) string { return string(mustJSON(t, v)) }
		creates := map[string]func(t *testing.T, as core.Identity, name string) error{
			"REST": func(t *testing.T, as core.Identity, name string) error {
				return f.rest(t, as, http.MethodPost, "/v1/environments", body(with(map[string]any{"name": name, "projectId": project.ID})))
			},
			"GraphQL": func(t *testing.T, as core.Identity, name string) error {
				return f.gql(t, as, `createEnvironment(projectId: %q, name: %q%s) { id }`, project.ID, name, args)
			},
			"MCP": func(t *testing.T, as core.Identity, name string) error {
				return f.mcp(t, as, "create_environment", with(map[string]any{"name": name, "projectId": project.ID}))
			},
			"REST, with its project": func(t *testing.T, as core.Identity, name string) error {
				return f.rest(t, as, http.MethodPost, "/v1/projects", body(map[string]any{"name": name, "ownerId": f.ws, "environments": []any{with(map[string]any{"name": name})}}))
			},
		}
		for surface, create := range creates {
			for caller, as := range f.callers {
				t.Run(fmt.Sprintf("%s/%s/%s", name, surface, caller), func(t *testing.T) {
					envName := ids.New(ids.Environment)
					allowed := false
					switch caller {
					case "admin":
						allowed = true
					case "developer", "developer's API key":
						allowed = !status && !isolated
					case "admin's connected app", "developer's connected app":
						allowed = len(settings) == 0
					}
					err := create(t, as, envName)
					if allowed && err != nil || !allowed && !errors.Is(err, core.ErrForbidden) {
						t.Errorf("the create = %v, want allowed %v", err, allowed)
					}
					var made int
					if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM environments WHERE tenant_id=$1 AND name=$2`, f.ws, envName).Scan(&made); err != nil {
						t.Fatal(err)
					}
					if (made == 1) != allowed {
						t.Errorf("%d environments made, want one only when allowed (%v)", made, allowed)
					}
				})
			}
		}
	}
}
