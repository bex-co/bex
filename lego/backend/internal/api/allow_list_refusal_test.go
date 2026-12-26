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
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// allowListArg is one argument an operation takes an IP allow list in.
type allowListArg struct {
	name string
	// objects says its entries are {cidrBlock, description}, not strings.
	objects bool
	// varType is the argument's type on GraphQL.
	varType string
}

// value is the list as the argument takes it.
func (a allowListArg) value(cidrs ...string) []any {
	out := make([]any, len(cidrs))
	for i, cidr := range cidrs {
		out[i] = cidr
		if a.objects {
			out[i] = map[string]any{"cidrBlock": cidr, "description": "office"}
		}
	}
	return out
}

// named is how a refusal names the entry at index.
func (a allowListArg) named(index int) string {
	name := fmt.Sprintf("%s[%d]", a.name, index)
	if a.objects && a.name != "ipAllowList" {
		name += ".cidrBlock"
	}
	return name
}

// allowListArgs are the allow-list arguments of every operation that takes the
// list in a spelling besides ipAllowList, by the operation's scope-matrix name,
// read from the live routes and schemas.
func allowListArgs(t *testing.T, c *contractHarness) map[string][]allowListArg {
	t.Helper()
	found := map[string][]allowListArg{}
	for _, op := range liveWriteOperations(t) {
		// A route's body has no schema of its own; both take {"cidrs": […]}.
		if strings.HasPrefix(op, "REST ") && strings.HasSuffix(op, "/ip-allow-list") {
			found[op] = []allowListArg{{name: "cidrs"}}
		}
	}
	for name, field := range loadWriteSchemas(t).gql.MutationType().Fields() {
		for _, arg := range field.Args {
			objects := graphql.GetNamed(arg.Type).String() == "IPAllowListEntryInput"
			if objects || arg.Name() == "cidrs" || strings.HasPrefix(arg.Name(), "ipAllowList") {
				op := "GQL Mutation." + name
				found[op] = append(found[op], allowListArg{name: arg.Name(), objects: objects, varType: arg.Type.String()})
			}
		}
	}
	listed, err := c.mcp.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		schema, _ := tool.InputSchema.(map[string]any)
		properties, _ := schema["properties"].(map[string]any)
		for name, raw := range properties {
			if !strings.HasPrefix(name, "ipAllowList") {
				continue
			}
			property, _ := raw.(map[string]any)
			items, _ := property["items"].(map[string]any)
			op := "MCP " + tool.Name
			found[op] = append(found[op], allowListArg{name: name, objects: items["type"] != "string"})
		}
	}
	maps.DeleteFunc(found, func(_ string, args []allowListArg) bool {
		return !slices.ContainsFunc(args, func(a allowListArg) bool { return a.name != "ipAllowList" })
	})
	return found
}

// Every operation that takes an IP allow list in a second spelling refuses a
// bad entry under the argument the call sent, never repeating the value, and
// only to a caller who may make the write (w34-routine/569, w34-routine/574).
func TestAllowListRefusalsNameTheArgumentTheCallSent(t *testing.T) {
	c := newContractHarness(t)
	c.anyStatus = true
	// An environment's access rules are an admin's, which a key is through the
	// person who made it.
	c.base.KeyCreators = attributedKeys{}
	environment := c.fixtureID(kindEnvironment)
	// What each operation needs beside the list: a GraphQL mutation's other
	// arguments as text, a tool's as its arguments, a route's path.
	gql := map[string]string{
		"createDatabase":         `name: "db", plan: "free"`,
		"createKeyValue":         `name: "kv", plan: "free"`,
		"createService":          `name: "site", type: "web_service", image: "nginx:1"`,
		"setDatabaseIpAllowList": fmt.Sprintf(`id: %q`, contractPostgresID),
		"setKeyValueIpAllowList": fmt.Sprintf(`id: %q`, contractKeyValueID),
		"setServiceIpAllowList":  `id: "web"`,
		"setEnvironmentACL":      fmt.Sprintf(`id: %q, protectedStatus: "unprotected", networkIsolationEnabled: false`, environment),
		"updateEnvironment":      fmt.Sprintf(`id: %q`, environment),
	}
	tools := map[string]map[string]any{
		"create_postgres":    {"name": "db", "plan": "free", "version": 16},
		"create_key_value":   {"name": "kv", "plan": "free"},
		"create_web_service": {"name": "site", "runtime": "image", "image": "nginx:1"},
		"create_static_site": {"name": "site", "repo": "https://github.com/acme/site", "buildCommand": ""},
		"update_service":     {"serviceId": "web"},
		"update_postgres":    {"postgresId": contractPostgresID},
		"update_key_value":   {"keyValueId": contractKeyValueID},
		"update_environment": {"id": environment},
	}
	routes := map[string]string{
		"PUT /v1/postgres/{id}/ip-allow-list":  "/v1/postgres/" + contractPostgresID + "/ip-allow-list",
		"PUT /v1/key-value/{id}/ip-allow-list": "/v1/key-value/" + contractKeyValueID + "/ip-allow-list",
	}
	send := func(op string, arg allowListArg, list []any) (outcome contractOutcome, known bool) {
		surface, name, _ := strings.Cut(op, " ")
		switch surface {
		case "REST":
			path, ok := routes[name]
			if !ok {
				return contractOutcome{}, false
			}
			return c.rest("PUT", path, map[string]any{arg.name: list}), true
		case "GQL":
			mutation := strings.TrimPrefix(name, "Mutation.")
			others, ok := gql[mutation]
			if !ok {
				return contractOutcome{}, false
			}
			return c.gql(fmt.Sprintf(`mutation($list: %s) { %s(%s, %s: $list) { id } }`, arg.varType, mutation, others, arg.name),
				map[string]any{"list": list}), true
		}
		others, ok := tools[name]
		if !ok {
			return contractOutcome{}, false
		}
		args := maps.Clone(others)
		args[arg.name] = list
		return c.tool(name, args), true
	}

	found := allowListArgs(t, c)
	if want := len(gql) + len(tools) + len(routes); len(found) != want {
		t.Errorf("%d operations take an allow list in a second spelling, want %d: %q", len(found), want, slices.Sorted(maps.Keys(found)))
	}
	const value = "caller-sent-value"
	for _, allowed := range []bool{true, false} {
		c.base.Authz = &fakeChecker{allow: allowed}
		for _, op := range slices.Sorted(maps.Keys(found)) {
			for _, arg := range found[op] {
				got, known := send(op, arg, arg.value("203.0.113.0/24", value))
				if !known {
					t.Errorf("%s takes %s: add what the call needs beside it", op, arg.name)
					continue
				}
				refusal := "bad request: " + arg.named(1) + " is not a valid CIDR block, such as 203.0.113.0/24"
				switch {
				case !got.refused || strings.Contains(got.raw, value):
					t.Errorf("%s %s = refused %t %s, want a refusal without the value", op, arg.name, got.refused, got.raw)
				case allowed && !strings.Contains(got.raw, refusal):
					t.Errorf("%s %s = %s, want %q", op, arg.name, got.raw, refusal)
				case !allowed && strings.Contains(got.raw, "CIDR"):
					t.Errorf("%s %s judged the list of a caller without access: %s", op, arg.name, got.raw)
				}
			}
		}
	}
}
