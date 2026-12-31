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
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// mcp_resource_workspace_test.go pins Render's resource check (w37/m945): an
// MCP call that names a workspace and a resource the caller can view in
// another answers Render's validate.WorkspaceMatches sentence before the tool
// runs (render-mcp-server pkg/workspace/tools.go validateResourceWorkspace at
// 11c519d), instead of the not-found it answered. get_metrics' resourceId
// nothing the caller can view holds answers Render's own not-found sentence
// there too (validateMetricsResourceWorkspace, w37/008, w37/025).

// renderResourceWorkspace is render-mcp-server's validate.WorkspaceMatches
// text (pkg/validate/workspace.go, unchanged since #91), copied from upstream
// rather than from bex's errResourceInAnotherWorkspace so that a change to
// bex's sentence fails here.
func renderResourceWorkspace(owner, named string) string {
	return "resource belongs to workspace " + owner + ", but this tool call targets workspace " + named +
		". Ask the user to confirm the intended workspace before retrying with the matching `workspaceId`"
}

const (
	firstServiceID     = "srv-d4f1rst0000000000000"
	secondServiceID    = "srv-d4s3cond000000000000"
	secondCronID       = "crn-d0ibji4funbc73fd4h30"
	secondPostgresID   = "dpg-d4s3cond000000000000"
	secondKeyValueID   = "red-d4s3cond000000000000"
	secondBlueprintKey = "blp-d4s3cond000000000000"
)

// appWithID is appWithOwnerLabel with the srv- id label a store-managed
// service carries.
func appWithID(name, ownerID, serviceID string) *appv1alpha1.App {
	a := appWithOwnerLabel(name, ownerID)
	a.Labels[core.LabelAppID] = serviceID
	return a
}

// denyViewIn refuses one subject can_view on one workspace, as a member whose
// role there carries no view relation, and allows everything else.
type denyViewIn struct{ subject, workspace string }

func (d denyViewIn) Check(_ context.Context, subject, relation, object string) (bool, error) {
	return subject != "user:"+d.subject || relation != core.RelCanView || object != core.WorkspaceObject(d.workspace), nil
}

// resourceWorkspaceServer has two workspaces. "person" belongs to both;
// "solo" and the API key "key-1" to the first only; "blind" to both, without
// the view relation in the second. The first runs one service; the second
// holds a service, a Postgres, a Key Value and a Blueprint.
func resourceWorkspaceServer(t *testing.T) (srv *Server, cl client.Client, first, second store.Tenant) {
	t.Helper()
	st := newFakeWSStore()
	first = mustCreate(t, st, "first", "hobby", "person")
	second = mustCreate(t, st, "second", "hobby", "person")
	st.addMember(first.ID, "solo", "admin")
	st.addMember(first.ID, "key-1", "developer")
	st.addMember(first.ID, "blind", "admin")
	st.addMember(second.ID, "blind", "viewer")
	secondCron := appWithID("second-cron", second.ID, secondCronID)
	secondCron.Spec.Type = appv1alpha1.TypeCronJob
	secondCron.Spec.Schedule = "0 * * * *"
	secondCron.Spec.Command = "echo ok"
	cl = fakeClient(
		appWithID("first-web", first.ID, firstServiceID),
		appWithID("second-web", second.ID, secondServiceID),
		secondCron,
		ownedDB(secondPostgresID, second.ID),
		ownedKV(secondKeyValueID, second.ID),
	)
	base := &core.Base{
		Client: cl, Namespace: "default",
		Workspace: &apiFakeResolver{store: st},
		Authz:     denyViewIn{subject: "blind", workspace: second.ID},
	}
	blueprints := &blueprintFixtureStore{rows: map[string]store.Blueprint{
		secondBlueprintKey: {ID: secondBlueprintKey, TenantID: second.ID, Name: "stack"},
	}}
	return NewServer(base, Deps{WorkspaceStore: st, BlueprintsStore: blueprints}), cl, first, second
}

func callResult(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (bool, string) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatalf("%s %v: %v", tool, args, err)
	}
	return res.IsError, mcpText(res)
}

// A member of both workspaces who names one and a resource of the other is
// told which workspace holds it, for each of Render's five arguments, and the
// tool does not run.
func TestMCPResourceInAnotherWorkspaceAnswersRendersSentence(t *testing.T) {
	srv, _, first, second := resourceWorkspaceServer(t)
	want := renderResourceWorkspace(second.ID, first.ID)
	for _, id := range []core.Identity{
		{Subject: "person", Method: "session", Human: true},
		{Subject: "person", ClientID: "claude", Method: "oauth2", Human: true, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite + " " + core.ScopeSensitive},
	} {
		cs := mcpSessionIdentity(t, srv, id)
		for _, c := range []struct {
			tool string
			args map[string]any
		}{
			{"get_service", map[string]any{"serviceId": secondServiceID}},
			{"get_service", map[string]any{"serviceId": secondCronID}},
			{"run_cron_job", map[string]any{"serviceId": secondCronID}},
			{"get_service", map[string]any{"serviceId": " " + secondServiceID + " "}}, // trimmed, as Render's
			{"list_deploys", map[string]any{"serviceId": secondServiceID}},
			{"update_environment_variables", map[string]any{"serviceId": secondServiceID, "envVars": []any{map[string]any{"key": "A", "value": "1"}}}},
			{"get_postgres", map[string]any{"postgresId": secondPostgresID}},
			{"query_render_postgres", map[string]any{"postgresId": secondPostgresID, "sql": "select 1"}},
			{"get_key_value", map[string]any{"keyValueId": secondKeyValueID}},
			{"get_blueprint", map[string]any{"blueprintId": ids.BlueprintPublicID(secondBlueprintKey)}},
			{"get_blueprint", map[string]any{"blueprintId": secondBlueprintKey}},
			{"get_metrics", map[string]any{"resourceId": secondServiceID, "metricTypes": []any{"cpu_usage"}}},
			{"get_metrics", map[string]any{"resourceId": secondCronID, "metricTypes": []any{"cpu_usage"}}},
			{"get_metrics", map[string]any{"resourceId": secondPostgresID, "metricTypes": []any{"cpu_usage"}}},
			{"get_metrics", map[string]any{"resourceId": secondKeyValueID, "metricTypes": []any{"cpu_usage"}}},
		} {
			c.args["workspaceId"] = first.ID
			if isErr, text := callResult(t, cs, c.tool, c.args); !isErr || text != want {
				t.Errorf("%s: %s %v = error=%t %q, want Render's sentence %q", id.Method, c.tool, c.args, isErr, text, want)
			}
		}
	}
}

// The other way round names the second workspace first, and a write is
// refused before it changes anything.
func TestMCPResourceInAnotherWorkspaceRefusesAWriteBeforeItRuns(t *testing.T) {
	srv, cl, first, second := resourceWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	isErr, text := callResult(t, cs, "suspend_service", map[string]any{"serviceId": firstServiceID, "workspaceId": second.ID})
	if want := renderResourceWorkspace(first.ID, second.ID); !isErr || text != want {
		t.Fatalf("suspend_service = error=%t %q, want %q", isErr, text, want)
	}
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: first.ID, Name: "first-web"}, &a); err != nil {
		t.Fatal(err)
	}
	if a.Spec.Suspended {
		t.Fatal("the refused suspend_service suspended first-web")
	}
}

// The resource's own workspace is served, by id and by name.
func TestMCPResourceInTheNamedWorkspaceIsServed(t *testing.T) {
	srv, _, first, second := resourceWorkspaceServer(t)
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "person", Method: "session", Human: true})
	for workspace, svc := range map[string]string{second.ID: secondServiceID, first.ID: firstServiceID} {
		got := callTool[struct{ ID string }](t, cs, "get_service", map[string]any{"serviceId": svc, "workspaceId": workspace})
		if got.ID != svc {
			t.Fatalf("get_service(%s) in %s = %+v", svc, workspace, got)
		}
	}
	got := callTool[struct{ ID string }](t, cs, "get_postgres", map[string]any{"postgresId": secondPostgresID, "workspaceId": second.ID})
	if got.ID != secondPostgresID {
		t.Fatalf("get_postgres in its own workspace = %+v", got)
	}
}

// What the sentence must not reach keeps today's answers: a caller who cannot
// view the resource is told it is not found in the named workspace (a member
// of the other workspace without the view relation too, round-7 F8), and a
// non-member of the named workspace is refused it. A value that is no id of
// the argument's kind skips the check, as Render's 404 does.
func TestMCPResourceWorkspaceCheckKeepsNotFoundAndForbidden(t *testing.T) {
	srv, _, first, second := resourceWorkspaceServer(t)
	for _, c := range []struct {
		name    string
		caller  core.Identity
		args    map[string]any
		wantErr string
	}{
		{"a non-member of the resource's workspace", core.Identity{Subject: "solo", Method: "session", Human: true},
			map[string]any{"serviceId": secondServiceID, "workspaceId": first.ID}, "not found"},
		{"an API key of one workspace", keyOf("key-1"),
			map[string]any{"serviceId": secondServiceID, "workspaceId": first.ID}, "not found"},
		{"a member without the view relation there", core.Identity{Subject: "blind", Method: "session", Human: true},
			map[string]any{"serviceId": secondServiceID, "workspaceId": first.ID}, "not found"},
		{"a non-member of the named workspace", core.Identity{Subject: "solo", Method: "session", Human: true},
			map[string]any{"serviceId": secondServiceID, "workspaceId": second.ID}, "cannot access workspace"},
		{"a service the caller names by name", core.Identity{Subject: "person", Method: "session", Human: true},
			map[string]any{"serviceId": "second-web", "workspaceId": first.ID}, "not found"},
		{"a Postgres id passed as serviceId", core.Identity{Subject: "person", Method: "session", Human: true},
			map[string]any{"serviceId": secondPostgresID, "workspaceId": first.ID}, "not found"},
		{"an id nothing holds", core.Identity{Subject: "person", Method: "session", Human: true},
			map[string]any{"serviceId": "srv-d4n0b0dy00000000000", "workspaceId": first.ID}, "not found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, c.caller)
			isErr, text := callResult(t, cs, "get_service", c.args)
			if !isErr || strings.Contains(text, "resource belongs to workspace") || !strings.Contains(text, c.wantErr) {
				t.Fatalf("get_service %v = error=%t %q, want today's %q", c.args, isErr, text, c.wantErr)
			}
		})
	}
}

// Render checks the resource before the named workspace's own lookup, so a
// caller who names a workspace it does not belong to and a resource it can
// view in its own is told where the resource is, which names nothing about
// the workspace it cannot reach. A one-workspace API key is answered the same.
func TestMCPResourceCheckRunsBeforeTheNamedWorkspaceLookup(t *testing.T) {
	srv, _, first, second := resourceWorkspaceServer(t)
	for _, caller := range []core.Identity{{Subject: "solo", Method: "session", Human: true}, keyOf("key-1")} {
		cs := mcpSessionIdentity(t, srv, caller)
		isErr, text := callResult(t, cs, "get_service", map[string]any{"serviceId": firstServiceID, "workspaceId": second.ID})
		if want := renderResourceWorkspace(first.ID, second.ID); !isErr || text != want {
			t.Fatalf("%s: get_service = error=%t %q, want %q", caller.Subject, isErr, text, want)
		}
	}
}

// Only the first of Render's arguments a call carries is checked, in Render's
// order, one that is no string by its type (w37/105), and a refused call never
// reaches the tool.
func TestMCPResourceCheckReadsTheFirstArgumentOnly(t *testing.T) {
	_, cl, first, second := resourceWorkspaceServer(t)
	base := &core.Base{Client: cl, Namespace: "default", Workspace: twoWorkspaceResolverFor(first.ID, second.ID)}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "person", Method: "session", Human: true})
	elsewhere := renderResourceWorkspace(second.ID, first.ID)
	for _, c := range []struct {
		args string
		want string // "" runs the tool
	}{
		{`{"serviceId":"first-web","postgresId":"` + secondPostgresID + `"}`, ""},
		{`{"postgresId":"` + secondPostgresID + `","serviceId":"` + firstServiceID + `"}`, ""},
		{`{"keyValueId":"` + secondKeyValueID + `","resourceId":"` + firstServiceID + `"}`, elsewhere},
		{`{"resourceId":"` + secondServiceID + `"}`, elsewhere},
		{`{"resource":["` + secondServiceID + `"]}`, ""},
		{`{"serviceId":42,"resourceId":"` + secondServiceID + `"}`, "parameter serviceId is not of expected type: string"},
		{`{"serviceId":"first-web","resourceId":42}`, ""},
	} {
		ran := false
		next := func(context.Context, string, mcp.Request) (mcp.Result, error) {
			ran = true
			return &mcp.CallToolResult{}, nil
		}
		args := json.RawMessage(strings.Replace(c.args, "{", `{"workspaceId":"`+first.ID+`",`, 1))
		req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "get_metrics", Arguments: args}}
		result, err := mcpBindCallWorkspace(ctx, mcpWorkspaceGate{base: base}, "tools/call", req, next, nil)
		if err != nil {
			t.Fatal(err)
		}
		res, _ := result.(*mcp.CallToolResult)
		if got := mcpText(res); got != c.want || res.IsError == ran || ran != (c.want == "") {
			t.Errorf("%s: error=%t ran=%t %q, want %q", c.args, res.IsError, ran, got, c.want)
		}
	}
}

// A deleting resource reads as gone, so it skips the check.
func TestMCPResourceCheckSkipsADeletingResource(t *testing.T) {
	_, cl, first, second := resourceWorkspaceServer(t)
	ctx := context.Background()
	var a appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: second.ID, Name: "second-web"}, &a); err != nil {
		t.Fatal(err)
	}
	a.Finalizers = []string{"bex.co/test"}
	if err := cl.Update(ctx, &a); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(ctx, &a); err != nil {
		t.Fatal(err)
	}
	base := &core.Base{Client: cl, Namespace: "default", Workspace: twoWorkspaceResolverFor(first.ID, second.ID)}
	if owner, err := base.ServiceWorkspace(ctx, secondServiceID); err != nil || owner != "" {
		t.Fatalf("ServiceWorkspace of a deleting service = %q, %v, want none", owner, err)
	}
	if owner, err := base.DatabaseWorkspace(ctx, secondPostgresID); err != nil || owner != second.ID {
		t.Fatalf("DatabaseWorkspace = %q, %v, want %s", owner, err, second.ID)
	}
}

// twoWorkspaceResolverFor makes "person" a member of both workspaces, the
// first its default.
func twoWorkspaceResolverFor(first, second string) core.WorkspaceResolver {
	return memberResolver{first: first, members: map[string]bool{first: true, second: true}}
}

type memberResolver struct {
	first   string
	members map[string]bool
}

func (r memberResolver) Tenant(context.Context, core.Identity) (string, bool) { return r.first, true }

func (r memberResolver) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	return id.Subject == "person" && r.members[tenantID], nil
}

// TestMCPResourceWorkspaceOnRealMemberships runs the check over REAL Postgres
// memberships and a real Blueprint row, read back through the production
// resolver (tenancy.Service) and store (ListTenantsForSubject,
// BlueprintWorkspace).
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	  go test ./internal/api -run TestMCPResourceWorkspaceOnRealMemberships -v
func TestMCPResourceWorkspaceOnRealMemberships(t *testing.T) {
	dbURI := os.Getenv("BEX_TEST_DB_URI")
	if dbURI == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)

	run := uniqueRunSuffix()
	person, outsider := "person-"+run, "outsider-"+run
	var tenants []store.Tenant
	for _, w := range []struct{ name, owner string }{{"first-", person}, {"second-", person}, {"own-", outsider}} {
		tenant, err := st.CreateWorkspace(ctx, w.name+run, store.PlanHobby, w.owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
		tenants = append(tenants, tenant)
	}
	first, second, own := tenants[0], tenants[1], tenants[2]
	bp, err := st.UpsertBlueprint(ctx, store.Blueprint{
		TenantID: second.ID, Name: "stack", Repo: "https://github.com/acme/m945-" + run,
		Branch: "main", Path: "render.yaml", Manifest: "services: []", Status: store.BlueprintStatusInSync,
	})
	if err != nil {
		t.Fatal(err)
	}
	cl := fakeClient(appWithID("first-web", first.ID, firstServiceID), appWithID("second-web", second.ID, secondServiceID))
	srv := NewServer(&core.Base{Client: cl, Namespace: "default", Workspace: tenancy.NewTenantService(st, nil)},
		Deps{Store: st, WorkspaceStore: st, BlueprintsStore: st})

	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: person, Method: "session", Human: true})
	want := renderResourceWorkspace(second.ID, first.ID)
	for _, args := range []map[string]any{
		{"serviceId": secondServiceID},
		{"blueprintId": ids.BlueprintPublicID(bp.ID)},
	} {
		args["workspaceId"] = first.ID
		tool := "get_service"
		if _, ok := args["blueprintId"]; ok {
			tool = "get_blueprint"
		}
		if isErr, text := callResult(t, cs, tool, args); !isErr || text != want {
			t.Fatalf("%s %v = error=%t %q, want %q", tool, args, isErr, text, want)
		}
	}
	if got := callTool[struct{ ID string }](t, cs, "get_service", map[string]any{"serviceId": secondServiceID, "workspaceId": second.ID}); got.ID != secondServiceID {
		t.Fatalf("get_service in its own workspace = %+v", got)
	}

	cs = mcpSessionIdentity(t, srv, core.Identity{Subject: outsider, Method: "session", Human: true})
	isErr, text := callResult(t, cs, "get_service", map[string]any{"serviceId": secondServiceID, "workspaceId": own.ID})
	if !isErr || !strings.Contains(text, "not found") {
		t.Fatalf("an outsider's get_service = error=%t %q, want not found", isErr, text)
	}
}

// renderResourceNotFound is render-mcp-server's validateMetricsResourceWorkspace
// answer (pkg/workspace/tools.go at 11c519d), copied from upstream rather than
// from bex's mcputil.ResourceNotFound.
func renderResourceNotFound(resourceID string) string {
	return "resource " + resourceID + " was not found"
}

// renderMetricTypes are the metric types Render's get_metrics accepts.
var renderMetricTypes = []string{
	"cpu_usage", "memory_usage", "http_request_count", "active_connections", "instance_count", "http_latency",
	"cpu_limit", "cpu_target", "memory_limit", "memory_target", "bandwidth_usage",
}

// renderMetricsNotFoundFor is Render's get_metrics answer when its REST read
// of metricType is a 404, copied from the hosted server, read live for each of
// its metric types with a srv-, crn-, dpg- or red- id that exists nowhere
// (2026-12-30, w6/526), rather than from bex's renderMetricReads.
func renderMetricsNotFoundFor(metricType string) string {
	read := map[string]string{
		"http_request_count": "HTTP metrics API",
		"active_connections": "connections metrics API",
		"instance_count":     "instance count metrics API",
		"http_latency":       "response time metrics API",
		"bandwidth_usage":    "bandwidth usage metrics API",
	}[metricType]
	if read == "" {
		read = "API"
	}
	return "failed to get metrics: failed to fetch " + metricType + " metrics: " + read + " returned status 404"
}

// get_metrics, the one tool Render registers with resourceId, answers Render's
// sentence when the call names a workspace and a resourceId nothing the
// caller can view holds (w37/008, w37/025): a typed id no resource has, a bex
// id of a kind no metric is read for, an id held where the caller cannot view
// (checked before the named workspace as Render checks it), and a non-prefixed
// name that the named workspace does not resolve.
func TestMCPMetricsResourceNothingViewableHoldsAnswersRendersSentence(t *testing.T) {
	srv, cl, first, second := resourceWorkspaceServer(t)
	deleting := appWithID("deleting-web", first.ID, ids.New(ids.Service))
	deleting.Finalizers = []string{"bex.co/test"}
	if err := cl.Create(context.Background(), deleting); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(context.Background(), deleting); err != nil {
		t.Fatal(err)
	}
	solo := core.Identity{Subject: "solo", Method: "session", Human: true}
	blind := core.Identity{Subject: "blind", Method: "session", Human: true}
	for _, c := range []struct {
		name       string
		caller     core.Identity
		workspace  string
		resourceID string
		metrics    []any
	}{
		{"a service id nothing holds", person, first.ID, ids.New(ids.Service), nil},
		{"a Postgres id nothing holds", person, first.ID, ids.New(ids.Postgres), nil},
		{"a Key Value id nothing holds", person, first.ID, ids.New(ids.KeyValue), nil},
		{"a typed value that is no id", person, first.ID, "srv-nope", nil},
		{"a bex id of another kind", person, first.ID, ids.New(ids.Environment), nil},
		{"a read replica of a Postgres nothing holds", person, first.ID, ids.New(ids.Postgres) + "-ro-replica", nil},
		// w5/m1055: a replica id is a resource only while its Postgres declares it.
		{"a read replica its Postgres does not declare", person, second.ID, secondPostgresID + "-ro-undeclared", nil},
		{"a padded id, named as given", person, first.ID, " " + ids.New(ids.Service) + " ", nil},
		{"held where the caller is no member", solo, first.ID, secondServiceID, nil},
		{"held where an API key does not reach", keyOf("key-1"), first.ID, secondPostgresID, nil},
		{"held where the caller lacks the view relation", blind, first.ID, secondKeyValueID, nil},
		{"held in the named workspace, which the caller is no member of", solo, second.ID, secondServiceID, nil},
		{"nothing holds it, and the caller is no member of the named workspace", solo, second.ID, ids.New(ids.Service), nil},
		// w37/025: a resourceId with no typed prefix that the named workspace does not resolve.
		{"a plain name nothing holds", person, first.ID, "nope", nil},
		{"a padded plain name, named as given", person, first.ID, " nope ", nil},
		{"a service name held only in another viewable workspace", person, first.ID, "second-web", nil},
		{"a deleting service name in the named workspace", person, first.ID, "deleting-web", nil},
		{"a plain name for a solo caller naming its workspace", solo, first.ID, "nope", nil},
		{"a plain name for an API key naming its workspace", keyOf("key-1"), first.ID, "nope", nil},
		{"a plain name for a non-member of the named workspace", solo, second.ID, "nope", nil},
		{"a service name in a workspace the caller is no member of", solo, second.ID, "second-web", nil},
		{"a plain name asking for active_connections", person, first.ID, "nope", []any{"active_connections"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, c.caller)
			metricTypes := c.metrics
			if metricTypes == nil {
				metricTypes = []any{"cpu_usage"}
			}
			args := map[string]any{"resourceId": c.resourceID, "metricTypes": metricTypes, "workspaceId": c.workspace}
			if isErr, text := callResult(t, cs, "get_metrics", args); !isErr || text != renderResourceNotFound(c.resourceID) {
				t.Fatalf("get_metrics %v = error=%t %q, want Render's %q", args, isErr, text, renderResourceNotFound(c.resourceID))
			}
		})
	}
}

// What Render's metrics check does not cover keeps its answer: a name the
// named workspace resolves (CR name, displayed name or service-name label, a
// bex extension), the legacy resource array beside a blank one, a project or
// environment scope, a read replica of a Postgres the named workspace holds,
// the same id on a tool that is not get_metrics, a workspace the session
// selected, and a call with no workspaceId. A read replica of a Postgres the
// caller can view in another workspace answers that workspace's sentence, as
// its Postgres does.
func TestMCPMetricsResourceCheckKeepsTheToolsAnswer(t *testing.T) {
	srv, cl, first, second := resourceWorkspaceServer(t)
	primary := ids.New(ids.Postgres)
	db := ownedDB(primary, second.ID)
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "replica"}}
	if err := cl.Create(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	renamedID := ids.New(ids.Service)
	renamed := appWithID("first-cr", first.ID, renamedID)
	renamed.Spec.DisplayName = "First Display Name"
	renamed.Labels[core.LabelServiceName] = "first-label-name"
	if err := cl.Create(context.Background(), renamed); err != nil {
		t.Fatal(err)
	}
	unknown := ids.New(ids.Service)
	gates := func(text string) bool {
		return strings.HasSuffix(text, " was not found") || strings.HasPrefix(text, "resource belongs to workspace")
	}
	cs := mcpSessionIdentity(t, srv, person)
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"get_metrics", map[string]any{"resourceId": "first-web", "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resourceId": "First Display Name", "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resourceId": "first-cr", "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resourceId": "first-label-name", "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resource": []any{"nope"}, "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resourceId": "  ", "resource": []any{"nope"}, "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"project": ids.New(ids.Project), "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resourceId": "nope", "project": ids.New(ids.Project), "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"environment": ids.New(ids.Environment), "workspaceId": first.ID}},
		{"get_metrics", map[string]any{"resourceId": primary + "-ro-replica", "workspaceId": second.ID}},
		{"get_metrics", map[string]any{"resourceId": firstServiceID, "workspaceId": first.ID}},
		{"get_datastore_metrics", map[string]any{"resourceId": ids.New(ids.Postgres), "workspaceId": first.ID}},
		{"get_datastore_metrics", map[string]any{"resourceId": unknown, "kind": "service", "workspaceId": first.ID}},
		{"get_datastore_metrics", map[string]any{"resourceId": "nope", "kind": "service", "workspaceId": first.ID}},
	} {
		c.args["metricTypes"] = []any{"cpu_usage"}
		if _, text := callResult(t, cs, c.tool, c.args); gates(text) {
			t.Errorf("%s %v = %q, want the tool's own answer", c.tool, c.args, text)
		}
	}
	// Each resolving name form actually serves metrics for its service in the named workspace.
	for _, tc := range []struct {
		name   string
		wantID string
	}{
		{"first-web", firstServiceID},
		{"First Display Name", renamedID},
		{"first-cr", renamedID},
		{"first-label-name", renamedID},
	} {
		args := map[string]any{"resourceId": tc.name, "metricTypes": []any{"instance_count"}, "workspaceId": first.ID}
		if isErr, text := callResult(t, cs, "get_metrics", args); isErr || !strings.Contains(text, `"resourceId":"`+tc.wantID+`"`) {
			t.Errorf("get_metrics %v = error=%t %q, want metrics for %s", args, isErr, text, tc.wantID)
		}
	}
	// Legacy resource array with an unresolved name keeps NOT_FOUND: service not found.
	if isErr, text := callResult(t, cs, "get_metrics", map[string]any{"resource": []any{"nope"}, "metricTypes": []any{"cpu_usage"}, "workspaceId": first.ID}); !isErr || text != "NOT_FOUND: service not found" {
		t.Errorf("get_metrics legacy resource array = error=%t %q, want NOT_FOUND: service not found", isErr, text)
	}

	args := map[string]any{"resourceId": primary + "-ro-replica", "metricTypes": []any{"cpu_usage"}, "workspaceId": first.ID}
	if isErr, text := callResult(t, cs, "get_metrics", args); !isErr || text != renderResourceWorkspace(second.ID, first.ID) {
		t.Errorf("get_metrics %v = error=%t %q, want Render's %q", args, isErr, text, renderResourceWorkspace(second.ID, first.ID))
	}

	// A session-selected workspace runs no resource check, so both typed ids and
	// plain names answer the read's 404 (w6/526).
	selecting := mcpSelectingSession(t, srv, person)
	selectWorkspace(t, selecting, first.ID)
	for _, id := range []string{unknown, "nope"} {
		args = map[string]any{"resourceId": id, "metricTypes": []any{"cpu_usage"}}
		if isErr, text := callResult(t, selecting, "get_metrics", args); !isErr || text != renderMetricsNotFoundFor("cpu_usage") {
			t.Errorf("get_metrics %v with %s selected = error=%t %q, want the read's 404", args, first.ID, isErr, text)
		}
	}

	// Calls with no workspaceId (sole-workspace callers and multi-workspace callers)
	// do not answer Render's named-workspace sentence either.
	for _, caller := range []core.Identity{{Subject: "solo", Method: "session", Human: true}, keyOf("key-1")} {
		soloCS := mcpSessionIdentity(t, srv, caller)
		args = map[string]any{"resourceId": "nope", "metricTypes": []any{"cpu_usage"}}
		if isErr, text := callResult(t, soloCS, "get_metrics", args); !isErr || text != renderMetricsNotFoundFor("cpu_usage") {
			t.Errorf("%s: get_metrics %v without workspaceId = error=%t %q, want the read's 404", caller.Subject, args, isErr, text)
		}
	}
	args = map[string]any{"resourceId": "nope", "metricTypes": []any{"cpu_usage"}}
	if isErr, text := callResult(t, cs, "get_metrics", args); !isErr || gates(text) || !strings.Contains(text, "no workspace selected") {
		t.Errorf("multi-workspace get_metrics %v without workspaceId = error=%t %q, want no workspace selected", args, isErr, text)
	}
}

// failingAuthz is an authorization store that cannot answer.
type failingAuthz struct{}

func (failingAuthz) Check(context.Context, string, string, string) (bool, error) {
	return false, errors.New("openfga unreachable")
}

// denyActivityIn refuses one subject can_view_activity on one workspace.
type denyActivityIn struct{ subject, workspace string }

func (d denyActivityIn) Check(_ context.Context, subject, relation, object string) (bool, error) {
	return subject != "user:"+d.subject || relation != core.RelCanViewActivity || object != core.WorkspaceObject(d.workspace), nil
}

// A store that cannot say whether the caller may view where the resource is
// leaves get_metrics' resourceId to the tool, which meets the same outage,
// rather than telling the caller the resource is gone — for typed ids and for
// non-prefixed names alike. A member denied can_view_activity likewise keeps
// FORBIDDEN rather than reading as not found.
func TestMCPMetricsResourceCheckNeverReadsAnOutageAsNotFound(t *testing.T) {
	_, cl, first, second := resourceWorkspaceServer(t)
	base := &core.Base{Client: cl, Namespace: "default", Workspace: twoWorkspaceResolverFor(first.ID, second.ID), Authz: failingAuthz{}}
	ctx := core.WithIdentity(context.Background(), person)
	ran := false
	next := func(context.Context, string, mcp.Request) (mcp.Result, error) {
		ran = true
		return &mcp.CallToolResult{}, nil
	}
	args := json.RawMessage(`{"workspaceId":"` + first.ID + `","resourceId":"` + secondServiceID + `","metricTypes":["cpu_usage"]}`)
	req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "get_metrics", Arguments: args}}
	result, err := mcpBindCallWorkspace(ctx, mcpWorkspaceGate{base: base}, "tools/call", req, next, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, _ := result.(*mcp.CallToolResult); !ran || res == nil || res.IsError {
		t.Fatalf("get_metrics during an authorization outage = ran=%t %q, want the tool to run", ran, mcpText(res))
	}

	outageSrv := NewServer(base, Deps{})
	outageCS := mcpSessionIdentity(t, outageSrv, person)
	if isErr, text := callResult(t, outageCS, "get_metrics", map[string]any{
		"resourceId": "nope", "metricTypes": []any{"cpu_usage"}, "workspaceId": first.ID,
	}); !isErr || strings.HasSuffix(text, " was not found") || !strings.Contains(text, "authorization service unavailable") {
		t.Fatalf("get_metrics plain name during authz outage = error=%t %q, want authorization service unavailable", isErr, text)
	}

	deniedBase := &core.Base{
		Client: cl, Namespace: "default",
		Workspace: twoWorkspaceResolverFor(first.ID, second.ID),
		Authz:     denyActivityIn{subject: person.Subject, workspace: first.ID},
	}
	deniedSrv := NewServer(deniedBase, Deps{})
	deniedCS := mcpSessionIdentity(t, deniedSrv, person)
	if isErr, text := callResult(t, deniedCS, "get_metrics", map[string]any{
		"resourceId": "nope", "metricTypes": []any{"cpu_usage"}, "workspaceId": first.ID,
	}); !isErr || strings.HasSuffix(text, " was not found") || !strings.Contains(text, "FORBIDDEN") {
		t.Fatalf("get_metrics plain name without can_view_activity = error=%t %q, want FORBIDDEN", isErr, text)
	}
}
