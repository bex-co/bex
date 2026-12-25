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

package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w22/m311 t005: REST, GraphQL and MCP answer every group behavior the same
// way. Each scenario runs once per surface, each on its own fresh workspace,
// and the machine code of a refusal and the normalized fields of a success
// must be identical across the three.

// outcome is what a surface answered: the machine code of a refusal (empty on
// success), or the fields of the result with every generated id and timestamp
// normalized away.
type outcome struct {
	Code   string
	Fields map[string]any
	// Raw is the same result before normalization, for a check of a value that
	// is per-fixture (an environment's id) and so cannot be compared across
	// surfaces. Only the group verbs fill it.
	Raw map[string]any
}

const unsupportedSurface = "unsupported-by-this-surface"

type groupDriver interface {
	createGroup(groupName string) outcome
	// createGroupIn creates a group in an environment, named as the caller
	// spells it.
	createGroupIn(groupName, environmentID string) outcome
	// createGroupInNull creates a group with an explicit null environmentId, on
	// the surfaces whose input can say null.
	createGroupInNull(groupName string) outcome
	getGroup(id string) outcome
	// listGroups reads one page: after is the cursor ("" = the first page) and
	// limit the page size (0 = the surface's default).
	listGroups(after string, limit int) outcome
	updateGroup(id string, limit int) outcome
	// setGroupEnvironment puts a group in an environment, moves it, or with
	// "" takes it out of the one it is in, as Render's SDK setGroupEnvironment
	// does (w22/m603).
	setGroupEnvironment(id, environmentID string) outcome
	// setDefaultGroup makes a group the workspace's default, as Render's
	// `sandbox-groups default set` and SDK setDefaultGroup do.
	setDefaultGroup(id string) outcome
	createSandbox(groupID string) outcome
	listSandboxes(groupID string) outcome
	// execOn runs a command in a sandbox, which wakes it when it is suspended.
	execOn(id string) outcome
}

func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			switch k {
			case "id", "ownerId", "createdAt", "updatedAt", "cursor", "workspace", "owner", "image", "networkPolicy", "executionId", "connectHost":
				continue
			}
			out[k] = normalize(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = normalize(val)
		}
		return out
	case string:
		for _, prefix := range []string{"sbg-", "sbx-", "evm-"} {
			if strings.HasPrefix(x, prefix) {
				return "<" + prefix + "id>"
			}
		}
		return x
	case float64:
		return x
	}
	return v
}

func fieldsOf(v any) map[string]any {
	raw, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	norm, _ := normalize(m).(map[string]any)
	return norm
}

// resultOutcome is a successful surface answer: its normalized fields, and the
// result as the surface sent it.
func resultOutcome(v any) outcome {
	return outcome{Fields: fieldsOf(map[string]any{"result": v}), Raw: map[string]any{"result": v}}
}

// ---- REST ----

type restDriver struct {
	t *testing.T
	f *groupFixture
}

func (d restDriver) call(method, path, body string) outcome {
	d.t.Helper()
	code, resp := d.f.do(d.t, method, path, body)
	if code >= 400 {
		return outcome{Code: errCode(resp)}
	}
	var v any
	_ = json.Unmarshal([]byte(resp), &v)
	return resultOutcome(v)
}

func (d restDriver) createGroup(name string) outcome {
	return d.call(http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"name":%q}`, name))
}

func (d restDriver) createGroupIn(name, environmentID string) outcome {
	return d.call(http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"name":%q,"environmentId":%q}`, name, environmentID))
}

func (d restDriver) createGroupInNull(name string) outcome {
	return d.call(http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"name":%q,"environmentId":null}`, name))
}

func (d restDriver) getGroup(id string) outcome {
	return d.call(http.MethodGet, "/v1/sandbox-groups/"+id, "")
}

func (d restDriver) listGroups(after string, limit int) outcome {
	query := ""
	if after != "" {
		query += "&cursor=" + after
	}
	if limit > 0 {
		query += fmt.Sprintf("&limit=%d", limit)
	}
	out := d.call(http.MethodGet, "/v1/sandbox-groups?ownerId="+d.f.ws+query, "")
	if out.Code != "" {
		return out
	}
	// REST wraps each group as {sandboxGroup, cursor}; the other surfaces list groups.
	items, _ := out.Fields["result"].([]any)
	raw, _ := out.Raw["result"].([]any)
	var groups, rawGroups []any
	for i, item := range items {
		groups = append(groups, item.(map[string]any)["sandboxGroup"])
		rawGroups = append(rawGroups, raw[i].(map[string]any)["sandboxGroup"])
	}
	return outcome{Fields: map[string]any{"result": groups}, Raw: map[string]any{"result": rawGroups}}
}

func (d restDriver) updateGroup(id string, limit int) outcome {
	return d.call(http.MethodPatch, "/v1/sandbox-groups/"+id, fmt.Sprintf(`{"concurrencyLimit":%d}`, limit))
}

// setGroupEnvironment sends what Render's SDK and CLI send: an add to the
// environment, or a read of the group and a removal from the environment it
// reads; then a read of the group.
func (d restDriver) setGroupEnvironment(id, environmentID string) outcome {
	if environmentID == "" {
		read := d.getGroup(id)
		if read.Code != "" {
			return read
		}
		current, _ := read.Raw["result"].(map[string]any)["environmentId"].(string)
		if current == "" {
			return read
		}
		if code, body := d.f.do(d.t, http.MethodDelete, "/v1/environments/"+current+"/resources?resourceIds="+id, ""); code >= 400 {
			return outcome{Code: errCode(body)}
		}
		return d.getGroup(id)
	}
	if code, body := d.f.do(d.t, http.MethodPost, "/v1/environments/"+environmentID+"/resources", fmt.Sprintf(`{"resourceIds":[%q]}`, id)); code >= 400 {
		return outcome{Code: errCode(body)}
	}
	return d.getGroup(id)
}

func (d restDriver) setDefaultGroup(id string) outcome {
	return d.call(http.MethodPost, "/v1/sandbox-groups/"+id+"/set-default", "")
}

func (d restDriver) createSandbox(groupID string) outcome {
	body := `{}`
	if groupID != "" {
		body = fmt.Sprintf(`{"sandboxGroupId":%q}`, groupID)
	}
	return d.call(http.MethodPost, "/v1/sandboxes", body)
}

func (d restDriver) listSandboxes(groupID string) outcome {
	path := "/v1/sandboxes"
	if groupID != "" {
		path += "?sandboxGroupId=" + groupID
	}
	out := d.call(http.MethodGet, path, "")
	if out.Code != "" {
		return out
	}
	// REST wraps each item as {sandbox, cursor}; the other surfaces list sandboxes.
	items, _ := out.Fields["result"].([]any)
	var boxes []any
	for _, item := range items {
		boxes = append(boxes, item.(map[string]any)["sandbox"])
	}
	return outcome{Fields: map[string]any{"result": boxes}}
}

func (d restDriver) execOn(id string) outcome {
	return d.call(http.MethodPost, "/v1/sandboxes/"+id+"/exec", `{"command":"true"}`)
}

// ---- GraphQL ----

type gqlDriver struct {
	t      *testing.T
	schema graphql.Schema
}

func newGQLDriver(t *testing.T, svc *Service) gqlDriver {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	return gqlDriver{t: t, schema: schema}
}

func (d gqlDriver) run(root, query string, vars map[string]any) outcome {
	d.t.Helper()
	res := graphql.Do(graphql.Params{Schema: d.schema, RequestString: query, VariableValues: vars, Context: callerCtx()})
	if len(res.Errors) > 0 {
		code, _ := res.Errors[0].Extensions["code"].(string)
		if code == "" {
			d.t.Fatalf("GraphQL refusal without a code: %v", res.Errors[0])
		}
		return outcome{Code: code}
	}
	data, _ := res.Data.(map[string]any)
	return resultOutcome(data[root])
}

const gqlGroupFields = `id ownerId name region isDefault environmentId concurrencyLimit createdAt updatedAt`
const gqlSandboxFields = `id name plan status region timeoutSeconds idleTimeoutSeconds sandboxGroupId terminatedAt`

func (d gqlDriver) createGroup(name string) outcome {
	return d.run("createSandboxGroup", `mutation($n: String!) { createSandboxGroup(name: $n) { `+gqlGroupFields+` } }`, map[string]any{"n": name})
}

func (d gqlDriver) createGroupIn(name, environmentID string) outcome {
	return d.run("createSandboxGroup", `mutation($n: String!, $e: String) { createSandboxGroup(name: $n, environmentId: $e) { `+gqlGroupFields+` } }`,
		map[string]any{"n": name, "e": environmentID})
}

func (d gqlDriver) createGroupInNull(name string) outcome {
	// graphql-go reads no null literal in a query, so the null is a variable.
	return d.run("createSandboxGroup", `mutation($n: String!, $e: String) { createSandboxGroup(name: $n, environmentId: $e) { `+gqlGroupFields+` } }`,
		map[string]any{"n": name, "e": nil})
}

func (d gqlDriver) getGroup(id string) outcome {
	return d.run("sandboxGroup", `query($id: String!) { sandboxGroup(id: $id) { `+gqlGroupFields+` } }`, map[string]any{"id": id})
}

func (d gqlDriver) listGroups(after string, limit int) outcome {
	vars := map[string]any{}
	if after != "" {
		vars["c"] = after
	}
	if limit > 0 {
		vars["l"] = limit
	}
	return d.run("sandboxGroups", `query($c: String, $l: Int) { sandboxGroups(cursor: $c, limit: $l) { `+gqlGroupFields+` } }`, vars)
}

func (d gqlDriver) updateGroup(id string, limit int) outcome {
	return d.run("updateSandboxGroup", `mutation($id: String!, $l: Int!) { updateSandboxGroup(id: $id, concurrencyLimit: $l) { `+gqlGroupFields+` } }`,
		map[string]any{"id": id, "l": limit})
}

func (d gqlDriver) setGroupEnvironment(id, environmentID string) outcome {
	vars := map[string]any{"id": id, "e": nil}
	if environmentID != "" {
		vars["e"] = environmentID
	}
	return d.run("setSandboxGroupEnvironment", `mutation($id: String!, $e: String) { setSandboxGroupEnvironment(id: $id, environmentId: $e) { `+gqlGroupFields+` } }`, vars)
}

func (d gqlDriver) setDefaultGroup(id string) outcome {
	return d.run("setDefaultSandboxGroup", `mutation($id: String!) { setDefaultSandboxGroup(id: $id) { `+gqlGroupFields+` } }`, map[string]any{"id": id})
}

func (d gqlDriver) createSandbox(groupID string) outcome {
	args := ""
	vars := map[string]any{}
	if groupID != "" {
		args, vars = `(sandboxGroupId: $g)`, map[string]any{"g": groupID}
	}
	decl := ""
	if groupID != "" {
		decl = `($g: String)`
	}
	return d.run("createSandbox", `mutation`+decl+` { createSandbox`+args+` { `+gqlSandboxFields+` } }`, vars)
}

func (d gqlDriver) listSandboxes(groupID string) outcome {
	args, decl, vars := "", "", map[string]any{}
	if groupID != "" {
		args, decl, vars = `(sandboxGroupId: $g)`, `($g: String)`, map[string]any{"g": groupID}
	}
	return d.run("sandboxes", `query`+decl+` { sandboxes`+args+` { `+gqlSandboxFields+` } }`, vars)
}

func (gqlDriver) execOn(string) outcome { return outcome{Code: unsupportedSurface} }

// ---- MCP ----

type mcpDriver struct {
	t      *testing.T
	client *mcp.ClientSession
}

func (d mcpDriver) call(tool string, args map[string]any) outcome {
	d.t.Helper()
	res, err := d.client.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		d.t.Fatalf("%s: %v", tool, err)
	}
	if res.IsError {
		text := res.Content[0].(*mcp.TextContent).Text
		code, _, found := strings.Cut(text, ": ")
		if !found {
			d.t.Fatalf("MCP refusal without a code: %q", text)
		}
		return outcome{Code: code}
	}
	return resultOutcome(res.StructuredContent)
}

func (d mcpDriver) createGroup(name string) outcome {
	return d.call("create_sandbox_group", map[string]any{"name": name})
}

func (d mcpDriver) createGroupIn(name, environmentID string) outcome {
	return d.call("create_sandbox_group", map[string]any{"name": name, "environmentId": environmentID})
}

// An MCP input names a string or leaves it out; it has no null.
func (mcpDriver) createGroupInNull(string) outcome { return outcome{Code: unsupportedSurface} }

func (d mcpDriver) getGroup(id string) outcome {
	return d.call("get_sandbox_group", map[string]any{"id": id})
}

func (d mcpDriver) listGroups(after string, limit int) outcome {
	args := map[string]any{}
	if after != "" {
		args["cursor"] = after
	}
	if limit > 0 {
		args["limit"] = limit
	}
	out := d.call("list_sandbox_groups", args)
	if out.Code != "" {
		return out
	}
	// MCP wraps the list as {sandboxGroups: [...]}.
	inner, _ := out.Fields["result"].(map[string]any)
	rawInner, _ := out.Raw["result"].(map[string]any)
	return outcome{Fields: map[string]any{"result": inner["sandboxGroups"]}, Raw: map[string]any{"result": rawInner["sandboxGroups"]}}
}

func (d mcpDriver) updateGroup(id string, limit int) outcome {
	return d.call("update_sandbox_group", map[string]any{"id": id, "concurrencyLimit": limit})
}

func (d mcpDriver) setGroupEnvironment(id, environmentID string) outcome {
	args := map[string]any{"id": id}
	if environmentID != "" {
		args["environmentId"] = environmentID
	}
	return d.call("set_sandbox_group_environment", args)
}

func (d mcpDriver) setDefaultGroup(id string) outcome {
	return d.call("set_default_sandbox_group", map[string]any{"id": id})
}

func (d mcpDriver) createSandbox(groupID string) outcome {
	args := map[string]any{}
	if groupID != "" {
		args["sandboxGroupId"] = groupID
	}
	return d.call("spawn_sandbox", args)
}

func (d mcpDriver) listSandboxes(groupID string) outcome {
	args := map[string]any{}
	if groupID != "" {
		args["sandboxGroupId"] = groupID
	}
	out := d.call("list_sandboxes", args)
	if out.Code != "" {
		return out
	}
	// MCP wraps the list as {sandboxes: [...]}.
	inner, _ := out.Fields["result"].(map[string]any)
	return outcome{Fields: map[string]any{"result": inner["sandboxes"]}}
}

func (d mcpDriver) execOn(id string) outcome {
	return d.call("sandbox_exec", map[string]any{"id": id, "command": "true"})
}

// canonical makes a list outcome comparable: an empty or null list is one thing,
// and, unless the list is ordered, the order of items is not part of the contract.
func canonical(o outcome, ordered bool) outcome {
	if o.Fields == nil {
		return o
	}
	list, ok := o.Fields["result"].([]any)
	if o.Fields["result"] == nil {
		list, ok = []any{}, true
	}
	if ok {
		sorted := append([]any{}, list...) // never nil: an empty list is one thing
		if !ordered {
			// OpenSandbox's list is a map, so a sandbox list has no order.
			slices.SortFunc(sorted, func(a, b any) int {
				ja, _ := json.Marshal(a)
				jb, _ := json.Marshal(b)
				return strings.Compare(string(ja), string(jb))
			})
		}
		o.Fields = map[string]any{"result": sorted}
	}
	return o
}

// groupNames is the names in a group list outcome, in order.
func groupNames(o outcome) []string {
	names := []string{}
	list, _ := o.Fields["result"].([]any)
	for _, item := range list {
		names = append(names, item.(map[string]any)["name"].(string))
	}
	return names
}

// wantEnvironment checks the environmentId of the group a surface answered, as
// the surface sent it: nil for a group in none, else the exact public id.
func wantEnvironment(t *testing.T, got outcome, want *string) {
	t.Helper()
	if got.Code != "" {
		t.Fatalf("the surface refused with %s, want a group", got.Code)
	}
	result, _ := got.Raw["result"].(map[string]any)
	field, present := result["environmentId"]
	switch {
	case !present:
		t.Errorf("the group has no environmentId, want an explicit one: %v", result)
	case want == nil && field != nil:
		t.Errorf("environmentId = %v, want null", field)
	case want != nil && field != *want:
		t.Errorf("environmentId = %v, want %s", field, *want)
	}
}

// wantGroupIn checks that a refused move left the named group in environment
// (a public id).
func wantGroupIn(t *testing.T, f *groupFixture, name, environment string) {
	t.Helper()
	groups, err := f.st.SandboxGroups(context.Background(), f.ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name == name && ids.EnvironmentPublicID(g.EnvironmentID) != environment {
			t.Errorf("the refused move left %s in %q, want %s", name, ids.EnvironmentPublicID(g.EnvironmentID), environment)
		}
	}
}

// wantDefault checks whether the group a surface answered is the workspace's
// default, as the surface sent it.
func wantDefault(t *testing.T, got outcome, want bool) {
	t.Helper()
	if got.Code != "" {
		t.Fatalf("the surface refused with %s, want a group", got.Code)
	}
	if result, _ := got.Raw["result"].(map[string]any); result["isDefault"] != want {
		t.Errorf("isDefault = %v, want %v", result["isDefault"], want)
	}
}

// wantStoredGroup checks the named group's stored environment (a public id,
// "" for none) and whether it is the default, after a refusal.
func wantStoredGroup(t *testing.T, f *groupFixture, name, environment string, isDefault bool) {
	t.Helper()
	groups, err := f.st.SandboxGroups(context.Background(), f.ws)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name != name {
			continue
		}
		if got := ids.EnvironmentPublicID(g.EnvironmentID); got != environment || g.IsDefault != isDefault {
			t.Errorf("after the refusal %s is in %q, default %v; want %q, default %v", name, got, g.IsDefault, environment, isDefault)
		}
		return
	}
	t.Errorf("no group named %s", name)
}

// wantNoGroups checks that a refused placement left no group in the workspace.
func wantNoGroups(t *testing.T, f *groupFixture) {
	t.Helper()
	if groups, err := f.st.SandboxGroups(context.Background(), f.ws); err != nil || len(groups) != 0 {
		t.Errorf("the refused create left %d groups (%v)", len(groups), err)
	}
}

func TestGroupBehaviorsAgreeAcrossRESTGraphQLAndMCP(t *testing.T) {
	type env struct {
		f *groupFixture
		d groupDriver
	}
	scenarios := []struct {
		name string
		// want is the machine code every surface must answer ("" = a success
		// whose normalized fields must match across surfaces).
		want string
		run  func(e env) outcome
	}{
		{"create a group", "", func(e env) outcome { return e.d.createGroup("CI agents") }},
		{"a name another group has", CodeSandboxGroupNameTaken, func(e env) outcome {
			e.f.createGroup(t, "taken")
			return e.d.createGroup("taken")
		}},
		{"an invalid name", CodeSandboxGroupNameInvalid, func(e env) outcome { return e.d.createGroup(" padded") }},
		{"past the group cap", CodeSandboxGroupLimitReached, func(e env) outcome {
			for i := range e.f.svc.MaxGroups {
				e.f.createGroup(t, fmt.Sprintf("g%d", i))
			}
			return e.d.createGroup("one-too-many")
		}},
		{"a limit above the ceiling is capped", "", func(e env) outcome {
			return e.d.updateGroup(e.f.createGroup(t, "cap").ID, 5000)
		}},
		{"a limit below one", CodeSandboxGroupLimitInvalid, func(e env) outcome {
			return e.d.updateGroup(e.f.createGroup(t, "low").ID, 0)
		}},
		{"updating an unknown group", CodeSandboxGroupNotFound, func(e env) outcome {
			return e.d.updateGroup("sbg-aaaaaaaaaaaaaaaaaaag", 5)
		}},
		{"updating a malformed group id", CodeInvalidSandboxGroupID, func(e env) outcome {
			return e.d.updateGroup("nope", 5)
		}},
		{"creating in an unknown group", CodeSandboxGroupNotFound, func(e env) outcome {
			return e.d.createSandbox("sbg-aaaaaaaaaaaaaaaaaaag")
		}},
		{"creating in a malformed group id", CodeInvalidSandboxGroupID, func(e env) outcome {
			return e.d.createSandbox("nope")
		}},
		// w6/395: Render decodes a group id as an xid, so one of the right
		// shape whose last character an xid cannot end in is malformed too.
		{"creating in a group id that is no xid", CodeInvalidSandboxGroupID, func(e env) outcome {
			return e.d.createSandbox("sbg-aaaaaaaaaaaaaaaaaaaa")
		}},
		{"creating in the group", "", func(e env) outcome {
			return e.d.createSandbox(e.f.createGroup(t, "target").ID)
		}},
		{"listing a group's sandboxes", "", func(e env) outcome {
			a, b := e.f.createGroup(t, "a"), e.f.createGroup(t, "b")
			e.f.mustCreate(t, a.ID)
			e.f.mustCreate(t, b.ID)
			e.f.mustCreate(t, b.ID)
			return e.d.listSandboxes(b.ID)
		}},
		{"listing an unknown group", CodeSandboxGroupNotFound, func(e env) outcome {
			return e.d.listSandboxes("sbg-aaaaaaaaaaaaaaaaaaag")
		}},
		{"listing a group id that is no xid", CodeInvalidSandboxGroupID, func(e env) outcome {
			return e.d.listSandboxes("sbg-aaaaaaaaaaaaaaaaaaaa")
		}},
		{"a create at the group's limit", CodeSandboxGroupConcurrencyLimit, func(e env) outcome {
			g := e.f.createGroup(t, "full")
			e.f.setLimit(t, g, 1)
			e.f.mustCreate(t, g.ID)
			return e.d.createSandbox(g.ID)
		}},
		// w22/039: Render's plan number is per group, so a Hobby workspace's
		// full default group refuses and its second group still admits.
		{"a create at the plan's per-group number", CodeSandboxGroupConcurrencyLimit, func(e env) outcome {
			e.f.svc.Base.Plans = e.f.st // Hobby
			def := e.f.createGroup(t, "default")
			e.f.fillDefault(core.ConcurrentSandboxes(store.PlanHobby))
			return e.d.createSandbox(def.ID)
		}},
		{"a create in a second group past the first's per-group number", "", func(e env) outcome {
			e.f.svc.Base.Plans = e.f.st // Hobby
			e.f.createGroup(t, "default")
			second := e.f.createGroup(t, "second")
			e.f.fillDefault(core.ConcurrentSandboxes(store.PlanHobby))
			return e.d.createSandbox(second.ID)
		}},
		{"a create at the workspace cap", CodeSandboxWorkspaceConcurrencyLimit, func(e env) outcome {
			e.f.svc.MaxActive = 1
			g := e.f.createGroup(t, "wide")
			e.f.mustCreate(t, g.ID)
			return e.d.createSandbox(g.ID)
		}},
		{"waking a suspended sandbox at the group's limit", CodeSandboxGroupConcurrencyLimit, func(e env) outcome {
			g := e.f.createGroup(t, "wake")
			e.f.setLimit(t, g, 1)
			asleep := e.f.mustCreate(t, g.ID)
			e.f.suspend(t, asleep)
			e.f.mustCreate(t, g.ID)
			return e.d.execOn(asleep.ID)
		}},
		{"retrieving a group", "", func(e env) outcome {
			return e.d.getGroup(e.f.createGroup(t, "one").ID)
		}},
		{"retrieving an unknown group", CodeSandboxGroupNotFound, func(e env) outcome {
			return e.d.getGroup("sbg-aaaaaaaaaaaaaaaaaaag")
		}},
		{"retrieving a malformed group id", CodeInvalidSandboxGroupID, func(e env) outcome {
			return e.d.getGroup("nope")
		}},
		{"retrieving a group id that is no xid", CodeInvalidSandboxGroupID, func(e env) outcome {
			return e.d.getGroup("sbg-aaaaaaaaaaaaaaaaaaaa")
		}},
		{"listing a workspace's groups", "", func(e env) outcome {
			for _, name := range []string{"g0", "g1", "g2"} {
				e.f.createGroup(t, name)
			}
			return e.d.listGroups("", 0)
		}},
		{"listing a page of groups after a cursor", "", func(e env) outcome {
			e.f.svc.MaxGroups = 0 // the fixture's cap of 3 is below the 4 this needs
			for _, name := range []string{"g0", "g1", "g2", "g3"} {
				e.f.createGroup(t, name)
			}
			newestFirst, err := e.f.st.SandboxGroups(context.Background(), e.f.ws)
			if err != nil {
				t.Fatal(err)
			}
			return e.d.listGroups(newestFirst[1].ID, 1) // after g2, one group: g1
		}},
		{"listing a workspace with no groups", "", func(e env) outcome {
			return e.d.listGroups("", 0)
		}},
		{"create in an environment of the workspace", "", func(e env) outcome {
			return e.d.createGroupIn("placed", e.f.environment(t, "staging", false))
		}},
		{"create in an environment named by its legacy id", "", func(e env) outcome {
			return e.d.createGroupIn("legacy", ids.EnvironmentStorageID(e.f.environment(t, "staging", false)))
		}},
		{"create with an explicit null environment", "", func(e env) outcome {
			return e.d.createGroupInNull("plain")
		}},
		// w6/299: Render's create-sandbox-group makes the first group created
		// outside an environment the default, and one created in an
		// environment never; its set-default-sandbox-group and
		// add-resources-to-environment keep the default out of environments.
		{"the first group created outside an environment after one in an environment", "", func(e env) outcome {
			e.f.mustCreateGroupIn(t, "placed", e.f.environment(t, "staging", false))
			return e.d.createGroup("loose")
		}},
		{"making a group outside an environment the default", "", func(e env) outcome {
			e.f.createGroup(t, "home")
			return e.d.setDefaultGroup(e.f.createGroup(t, "other").ID)
		}},
		{"making a group in an environment the default", core.DefaultSandboxGroupNotAllowedInEnvironmentCode, func(e env) outcome {
			e.f.createGroup(t, "home")
			return e.d.setDefaultGroup(e.f.mustCreateGroupIn(t, "placed", e.f.environment(t, "staging", false)).ID)
		}},
		{"putting the default group in an environment", core.DefaultSandboxGroupNotAllowedInEnvironmentCode, func(e env) outcome {
			home := e.f.createGroup(t, "home")
			return e.d.setGroupEnvironment(home.ID, e.f.environment(t, "staging", false))
		}},
		{"create in another workspace's environment", core.NotFoundCode, func(e env) outcome {
			theirs := e.f.environmentOf(t, e.f.addWorkspace(t, "id-b"), "theirs", false)
			return e.d.createGroupIn("mine", theirs)
		}},
		{"create in an environment that does not exist", core.NotFoundCode, func(e env) outcome {
			return e.d.createGroupIn("mine", ids.EnvironmentPublicID("env-"+strings.Repeat("a", 20)))
		}},
		{"create in a malformed environment id", core.NotFoundCode, func(e env) outcome {
			return e.d.createGroupIn("mine", "nope")
		}},
		{"a Developer placing a group in a protected environment", core.ProtectedPlacementCode, func(e env) outcome {
			prod := e.f.environment(t, "production", true)
			e.f.svc.Base.Authz = managerChecker{admin: false}
			return e.d.createGroupIn("in-prod", prod)
		}},
		{"an Admin placing a group in a protected environment", "", func(e env) outcome {
			prod := e.f.environment(t, "production", true)
			e.f.svc.Base.Authz = managerChecker{admin: true}
			return e.d.createGroupIn("in-prod", prod)
		}},
		{"retrieving a group in an environment", "", func(e env) outcome {
			return e.d.getGroup(e.f.mustCreateGroupIn(t, "one", e.f.environment(t, "staging", false)).ID)
		}},
		{"updating a group in an environment", "", func(e env) outcome {
			return e.d.updateGroup(e.f.mustCreateGroupIn(t, "one", e.f.environment(t, "staging", false)).ID, 5)
		}},
		{"listing groups echoes each one's environment", "", func(e env) outcome {
			e.f.createGroup(t, "plain")
			e.f.mustCreateGroupIn(t, "placed", e.f.environment(t, "staging", false))
			return e.d.listGroups("", 0)
		}},
		{"putting a group in an environment", "", func(e env) outcome {
			e.f.createGroup(t, "workspace-default") // the first group outside an environment is the default, which cannot be placed
			g := e.f.createGroup(t, "mover")
			return e.d.setGroupEnvironment(g.ID, e.f.environment(t, "staging", false))
		}},
		{"moving a group to another environment", "", func(e env) outcome {
			g := e.f.mustCreateGroupIn(t, "mover", e.f.environment(t, "staging", false))
			return e.d.setGroupEnvironment(g.ID, e.f.environment(t, "production", false))
		}},
		{"moving a group to the environment it is in", "", func(e env) outcome {
			g := e.f.mustCreateGroupIn(t, "mover", e.f.environment(t, "staging", false))
			return e.d.setGroupEnvironment(g.ID, e.f.lastEnvironment)
		}},
		{"taking a group out of its environment", "", func(e env) outcome {
			g := e.f.mustCreateGroupIn(t, "mover", e.f.environment(t, "staging", false))
			return e.d.setGroupEnvironment(g.ID, "")
		}},
		{"taking out a group in no environment", "", func(e env) outcome {
			return e.d.setGroupEnvironment(e.f.createGroup(t, "loose").ID, "")
		}},
		{"moving an unknown group", CodeSandboxGroupNotFound, func(e env) outcome {
			return e.d.setGroupEnvironment("sbg-aaaaaaaaaaaaaaaaaaag", e.f.environment(t, "staging", false))
		}},
		{"moving another workspace's group", CodeSandboxGroupNotFound, func(e env) outcome {
			wsB := e.f.addWorkspace(t, "id-b")
			_, body := e.f.doAs(t, "id-b", http.MethodPost, "/v1/sandbox-groups", fmt.Sprintf(`{"ownerId":%q,"name":"theirs"}`, wsB))
			var theirs Group
			_ = json.Unmarshal([]byte(body), &theirs)
			return e.d.setGroupEnvironment(theirs.ID, e.f.environment(t, "staging", false))
		}},
		{"moving a group into an environment that does not exist", core.NotFoundCode, func(e env) outcome {
			return e.d.setGroupEnvironment(e.f.createGroup(t, "mover").ID, ids.EnvironmentPublicID("env-"+strings.Repeat("a", 20)))
		}},
		{"a Developer moving a group into a protected environment", core.ProtectedPlacementCode, func(e env) outcome {
			g := e.f.mustCreateGroupIn(t, "mover", e.f.environment(t, "staging", false))
			prod := e.f.environment(t, "production", true)
			e.f.svc.Base.Authz = managerChecker{admin: false}
			e.f.lastEnvironment = *g.EnvironmentID
			return e.d.setGroupEnvironment(g.ID, prod)
		}},
		{"a Developer taking a group out of a protected environment", core.ProtectedPlacementCode, func(e env) outcome {
			e.f.svc.Base.Authz = managerChecker{admin: true}
			g := e.f.mustCreateGroupIn(t, "mover", e.f.environment(t, "production", true))
			e.f.svc.Base.Authz = managerChecker{admin: false}
			return e.d.setGroupEnvironment(g.ID, "")
		}},
		{"an Admin moving a group out of a protected environment", "", func(e env) outcome {
			e.f.svc.Base.Authz = managerChecker{admin: true}
			g := e.f.mustCreateGroupIn(t, "mover", e.f.environment(t, "production", true))
			return e.d.setGroupEnvironment(g.ID, e.f.environment(t, "staging", false))
		}},
		{"retrieving a group after its environment was deleted", "", func(e env) outcome {
			env := e.f.environment(t, "doomed", false)
			// The default group would keep its environment (w22/030).
			e.f.createGroup(t, "default")
			g := e.f.mustCreateGroupIn(t, "survivor", env)
			e.f.addSibling(t, env)
			if err := e.f.st.DeleteEnvironment(context.Background(), ids.EnvironmentStorageID(env)); err != nil {
				t.Fatal(err)
			}
			return e.d.getGroup(g.ID)
		}},
	}
	// A group list is ordered, newest first, and these are the names each must
	// carry; every other scenario's list is unordered.
	groupLists := map[string][]string{
		"listing a workspace's groups":                 {"g2", "g1", "g0"},
		"listing a page of groups after a cursor":      {"g1"},
		"listing a workspace with no groups":           {},
		"listing groups echoes each one's environment": {"placed", "plain"},
	}
	// Only these surfaces have the operation at all: GraphQL has no exec verb, so
	// waking a sandbox by exec is REST and MCP.
	only := map[string][]string{
		"waking a suspended sandbox at the group's limit": {"MCP", "REST"},
		// An MCP input names a string or leaves it out; it has no null.
		"create with an explicit null environment": {"GraphQL", "REST"},
	}
	// verify checks what the cross-surface comparison cannot: the exact value of
	// something each fixture made for itself, such as an environment's id. It
	// runs once per surface that answered.
	placed := func(t *testing.T, e env, got outcome) { wantEnvironment(t, got, &e.f.lastEnvironment) }
	unplaced := func(t *testing.T, _ env, got outcome) { wantEnvironment(t, got, nil) }
	refusedNothingWritten := func(t *testing.T, e env, _ outcome) { wantNoGroups(t, e.f) }
	verify := map[string]func(t *testing.T, e env, got outcome){
		"create a group": unplaced,
		"create in an environment of the workspace": func(t *testing.T, e env, got outcome) {
			placed(t, e, got)
			wantDefault(t, got, false) // the workspace's first group, but in an environment
		},
		"create in an environment named by its legacy id": placed,
		"create with an explicit null environment":        unplaced,
		"the first group created outside an environment after one in an environment": func(t *testing.T, e env, got outcome) {
			unplaced(t, e, got)
			wantDefault(t, got, true)
		},
		"making a group outside an environment the default": func(t *testing.T, e env, got outcome) {
			wantDefault(t, got, true)
			wantStoredGroup(t, e.f, "home", "", false)
		},
		"making a group in an environment the default": func(t *testing.T, e env, _ outcome) {
			wantStoredGroup(t, e.f, "placed", e.f.lastEnvironment, false)
			wantStoredGroup(t, e.f, "home", "", true)
		},
		"putting the default group in an environment": func(t *testing.T, e env, _ outcome) {
			wantStoredGroup(t, e.f, "home", "", true)
		},
		"create in another workspace's environment":              refusedNothingWritten,
		"create in an environment that does not exist":           refusedNothingWritten,
		"create in a malformed environment id":                   refusedNothingWritten,
		"a Developer placing a group in a protected environment": refusedNothingWritten,
		"an Admin placing a group in a protected environment":    placed,
		"retrieving a group in an environment":                   placed,
		"updating a group in an environment":                     placed,
		"retrieving a group after its environment was deleted":   unplaced,
		"putting a group in an environment":                      placed,
		"moving a group to another environment":                  placed,
		"moving a group to the environment it is in":             placed,
		"an Admin moving a group out of a protected environment": placed,
		"taking a group out of its environment":                  unplaced,
		"taking out a group in no environment":                   unplaced,
		"a Developer moving a group into a protected environment": func(t *testing.T, e env, _ outcome) {
			wantGroupIn(t, e.f, "mover", e.f.lastEnvironment)
		},
		"a Developer taking a group out of a protected environment": func(t *testing.T, e env, _ outcome) {
			wantGroupIn(t, e.f, "mover", e.f.lastEnvironment)
		},
		"listing groups echoes each one's environment": func(t *testing.T, e env, got outcome) {
			byName := map[string]any{}
			for _, item := range got.Raw["result"].([]any) {
				group := item.(map[string]any)
				byName[group["name"].(string)] = group["environmentId"]
			}
			if !reflect.DeepEqual(byName, map[string]any{"placed": e.f.lastEnvironment, "plain": nil}) {
				t.Errorf("listed environments = %v, want placed in %s and plain in none", byName, e.f.lastEnvironment)
			}
		},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			got := map[string]outcome{}
			for _, driver := range []string{"REST", "GraphQL", "MCP"} {
				f := newGroupFixture(t)
				e := env{f: f}
				switch driver {
				case "REST":
					e.d = restDriver{t: t, f: f}
				case "GraphQL":
					e.d = newGQLDriver(t, f.svc)
				case "MCP":
					e.d = mcpDriver{t: t, client: mcpClient(t, f.svc)}
				}
				_, ordered := groupLists[sc.name]
				got[driver] = canonical(sc.run(e), ordered)
				if check := verify[sc.name]; check != nil && got[driver].Code != unsupportedSurface {
					t.Run("verify "+driver, func(t *testing.T) { check(t, e, got[driver]) })
				}
			}
			var surfaces []string
			for driver, out := range got {
				if out.Code == unsupportedSurface {
					continue
				}
				surfaces = append(surfaces, driver)
			}
			slices.Sort(surfaces)
			if len(surfaces) < 2 {
				t.Fatalf("%s: only %v answered", sc.name, surfaces)
			}
			ref := got[surfaces[0]]
			if ref.Code != sc.want {
				t.Fatalf("%s answered code %q, want %q", surfaces[0], ref.Code, sc.want)
			}
			if want, listed := groupLists[sc.name]; listed {
				if names := groupNames(ref); !slices.Equal(names, want) {
					t.Errorf("%s listed %v, want %v", surfaces[0], names, want)
				}
			}
			for _, driver := range surfaces[1:] {
				if got[driver].Code != ref.Code {
					t.Errorf("%s answered code %q, %s answered %q", driver, got[driver].Code, surfaces[0], ref.Code)
				}
				if ref.Code == "" && !reflect.DeepEqual(got[driver].Fields, ref.Fields) {
					t.Errorf("%s answered %v, %s answered %v", driver, got[driver].Fields, surfaces[0], ref.Fields)
				}
			}
			wantSurfaces := only[sc.name]
			if wantSurfaces == nil {
				wantSurfaces = []string{"GraphQL", "MCP", "REST"}
			}
			if !slices.Equal(surfaces, wantSurfaces) {
				t.Errorf("answered by %v, want %v", surfaces, wantSurfaces)
			}
		})
	}
}

// w31/023: MCP set_sandbox_group_environment must accept explicit
// {"environmentId": null} alongside omitted to ungroup a sandbox group,
// matching its JSON Schema description and GraphQL setSandboxGroupEnvironment.
// A blank one is refused (TestSetGroupEnvironmentRefusesABlankOne).
func TestMCPSetSandboxGroupEnvironmentAcceptsNull(t *testing.T) {
	f := newGroupFixture(t)
	client := mcpClient(t, f.svc)
	envID := f.environment(t, "staging", false)
	g := f.mustCreateGroupIn(t, "mover", envID)

	// Confirm the published JSON schema admits "null" for environmentId.
	listed, err := client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	foundSchema := false
	for _, tool := range listed.Tools {
		if tool.Name != "set_sandbox_group_environment" {
			continue
		}
		foundSchema = true
		raw, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatalf("marshal inputSchema: %v", err)
		}
		if !strings.Contains(string(raw), `"null"`) {
			t.Fatalf("set_sandbox_group_environment schema must allow null for environmentId: %s", raw)
		}
	}
	if !foundSchema {
		t.Fatal("set_sandbox_group_environment tool not found in ListTools")
	}

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"explicit null", map[string]any{"id": g.ID, "environmentId": nil}},
		{"omitted", map[string]any{"id": g.ID}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			place, err := client.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "set_sandbox_group_environment",
				Arguments: map[string]any{"id": g.ID, "environmentId": envID},
			})
			if err != nil || place.IsError {
				t.Fatalf("re-place group: err=%v res=%+v", err, place)
			}
			res, err := client.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "set_sandbox_group_environment",
				Arguments: tc.args,
			})
			if err != nil || res.IsError {
				t.Fatalf("set_sandbox_group_environment(%v): err=%v res=%+v", tc.args, err, res)
			}
			raw, err := json.Marshal(res.StructuredContent)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			var decoded map[string]any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				t.Fatalf("decode result: %v", err)
			}
			if decoded["environmentId"] != nil {
				t.Fatalf("environmentId = %#v, want nil (ungrouped)", decoded["environmentId"])
			}
			wantGroupIn(t, f, "mover", "")
		})
	}
}

// w34-routine/618: a caller whose variable is empty sends environmentId "".
// Read as null, it took the group out of the environment it was in.
func TestSetGroupEnvironmentRefusesABlankOne(t *testing.T) {
	f := newGroupFixture(t)
	envID := f.environment(t, "staging", false)
	g := f.mustCreateGroupIn(t, "mover", envID)
	const refusal = "environmentId must name an environment; leave it out to take the group out of its environment"
	for _, blank := range []string{"", "   "} {
		t.Run("GraphQL/"+blank, func(t *testing.T) {
			res := graphql.Do(graphql.Params{Schema: newGQLDriver(t, f.svc).schema, Context: callerCtx(), VariableValues: map[string]any{"id": g.ID, "v": blank},
				RequestString: `mutation($id: String!, $v: String) { setSandboxGroupEnvironment(id: $id, environmentId: $v) { id } }`})
			if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, refusal) {
				t.Errorf("environmentId %q = %v, want %q", blank, res.Errors, refusal)
			}
			wantGroupIn(t, f, "mover", envID)
		})
		t.Run("MCP/"+blank, func(t *testing.T) {
			res, err := mcpClient(t, f.svc).CallTool(callerCtx(), &mcp.CallToolParams{
				Name: "set_sandbox_group_environment", Arguments: map[string]any{"id": g.ID, "environmentId": blank}})
			if err != nil {
				t.Fatal(err)
			}
			if text := res.Content[0].(*mcp.TextContent).Text; !res.IsError || !strings.Contains(text, refusal) {
				t.Errorf("environmentId %q = %q, want %q", blank, text, refusal)
			}
			wantGroupIn(t, f, "mover", envID)
		})
	}
}
