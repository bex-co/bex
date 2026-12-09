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
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// w4/814: a secret file's contents are a file's bytes as text, and a file may
// hold NUL, as Render's Upload files and CLI send one and its server saves it.
// REST always stored it; GraphQL, which the dashboard's Save uses, and MCP
// refused it at the w4/519 boundary. Every write that carries a file's contents
// now stores it byte for byte, on every surface and every owner.

const nulContent = "a\x00b\uFFFD\n"

// gqlString writes s as a GraphQL string literal; JSON's escapes are GraphQL's.
func gqlString(s string) string {
	raw, _ := json.Marshal(s)
	return string(raw)
}

func TestSecretFileContentTakesNULOnEverySurface(t *testing.T) {
	c := newContractHarness(t)
	const name = "blob.bin"
	type writer struct {
		name  string
		write func(c *contractHarness, base, id string) contractOutcome
	}
	files := func(extra map[string]any) []any {
		file := map[string]any{"name": name, "content": nulContent}
		maps.Copy(file, extra)
		return []any{file}
	}
	serviceWriters := []writer{
		{"REST PATCH environment", func(c *contractHarness, base, _ string) contractOutcome {
			return c.rest("PATCH", base+"/environment", map[string]any{"saveMode": "save_only", "secretFiles": files(nil)})
		}},
		{"REST PUT secret-files", func(c *contractHarness, base, _ string) contractOutcome {
			return c.rest("PUT", base+"/secret-files", files(nil))
		}},
		{"REST PUT secret-files/{name}", func(c *contractHarness, base, _ string) contractOutcome {
			return c.rest("PUT", base+"/secret-files/"+name, map[string]any{"content": nulContent})
		}},
		{"GraphQL patchServiceEnvironment", func(c *contractHarness, _, id string) contractOutcome {
			return c.gql(`mutation($f: [EnvironmentSecretFilePatchInput!]) { patchServiceEnvironment(serviceId:"`+id+`", saveMode:"save_only", secretFiles:$f) { rolledOut } }`,
				map[string]any{"f": files(nil)})
		}},
		{"GraphQL patchServiceEnvironment literal", func(c *contractHarness, _, id string) contractOutcome {
			return c.gql(`mutation { patchServiceEnvironment(serviceId:"`+id+`", saveMode:"save_only", secretFiles:[{name:"`+name+`", content:`+gqlString(nulContent)+`}]) { rolledOut } }`, nil)
		}},
		{"GraphQL setSecretFile", func(c *contractHarness, _, id string) contractOutcome {
			return c.gql(`mutation($content: String) { setSecretFile(serviceId:"`+id+`", name:"`+name+`", content:$content) }`,
				map[string]any{"content": nulContent})
		}},
		{"GraphQL setSecretFile literal", func(c *contractHarness, _, id string) contractOutcome {
			return c.gql(`mutation { setSecretFile(serviceId:"`+id+`", name:"`+name+`", content:`+gqlString(nulContent)+`) }`, nil)
		}},
		{"MCP patch_service_environment", func(c *contractHarness, _, id string) contractOutcome {
			return c.tool("patch_service_environment", map[string]any{"serviceId": id, "saveMode": "save_only", "secretFiles": files(nil)})
		}},
		{"MCP set_secret_file", func(c *contractHarness, _, id string) contractOutcome {
			return c.tool("set_secret_file", map[string]any{"serviceId": id, "name": name, "content": nulContent})
		}},
	}
	groupWriters := []writer{
		{"REST PATCH contents", func(c *contractHarness, base, _ string) contractOutcome {
			return c.rest("PATCH", base+"/contents", map[string]any{"saveMode": "save_only", "secretFiles": files(nil)})
		}},
		{"REST PUT secret-files/{name}", func(c *contractHarness, base, _ string) contractOutcome {
			return c.rest("PUT", base+"/secret-files/"+name, map[string]any{"content": nulContent})
		}},
		{"GraphQL patchEnvGroupEnvironment", func(c *contractHarness, _, id string) contractOutcome {
			return c.gql(`mutation($f: [EnvGroupSecretFilePatchInput!]) { patchEnvGroupEnvironment(id:"`+id+`", saveMode:"save_only", secretFiles:$f) { revision } }`,
				map[string]any{"f": files(nil)})
		}},
		{"GraphQL setEnvGroupSecretFile", func(c *contractHarness, _, id string) contractOutcome {
			return c.gql(`mutation($content: String) { setEnvGroupSecretFile(id:"`+id+`", name:"`+name+`", content:$content) }`,
				map[string]any{"content": nulContent})
		}},
		{"MCP patch_env_group_environment", func(c *contractHarness, _, id string) contractOutcome {
			return c.tool("patch_env_group_environment", map[string]any{"id": id, "saveMode": "save_only", "secretFiles": files(nil)})
		}},
		{"MCP set_env_group_secret_file", func(c *contractHarness, _, id string) contractOutcome {
			return c.tool("set_env_group_secret_file", map[string]any{"id": id, "name": name, "content": nulContent})
		}},
	}
	targets := contractTargets()
	for _, target := range targets {
		writers := serviceWriters
		if target.name == envGroupTarget.name {
			writers = groupWriters
		}
		for _, w := range writers {
			t.Run(target.name+"/"+w.name, func(t *testing.T) {
				c.t = t
				base := target.reset(c)
				c.mustWrite(w.name, w.write(c, base, base[strings.LastIndex(base, "/")+1:]))
				if got, ok := c.read(base + "/secret-files/" + name); !ok || got != nulContent {
					t.Fatalf("%s = %q (stored %v), want %q", name, got, ok, nulContent)
				}
			})
		}
	}

	// The creates seed files through the same contents. A group create is real
	// and read back; a service create is a dry run past the boundary.
	n := 0
	groupCreates := []struct {
		name   string
		create func(group string) contractOutcome
	}{
		{"REST POST /v1/env-groups", func(group string) contractOutcome {
			return c.rest("POST", "/v1/env-groups", map[string]any{"name": group, "ownerId": "tea-cli", "secretFiles": files(nil)})
		}},
		{"GraphQL createEnvGroup", func(group string) contractOutcome {
			return c.gql(fmt.Sprintf(`mutation($f: [EnvGroupSecretFileInput!]) { createEnvGroup(name:%q, ownerId:"tea-cli", secretFiles:$f) { id } }`, group),
				map[string]any{"f": files(nil)})
		}},
		{"MCP create_env_group", func(group string) contractOutcome {
			return c.tool("create_env_group", map[string]any{"name": group, "secretFiles": files(nil)})
		}},
	}
	for _, create := range groupCreates {
		t.Run("create/"+create.name, func(t *testing.T) {
			c.t = t
			n++
			group := fmt.Sprintf("nul-%d", n)
			c.mustWrite(create.name, create.create(group))
			if got, ok := c.read(c.groupPath(group)() + "/secret-files/" + name); !ok || got != nulContent {
				t.Fatalf("%s = %q (stored %v), want %q", name, got, ok, nulContent)
			}
		})
	}
	serviceCreates := []struct {
		name   string
		create func(service string) contractOutcome
	}{
		{"REST POST /v1/services", func(service string) contractOutcome {
			return c.rest("POST", "/v1/services?dryRun=true", map[string]any{
				"type": "web_service", "name": service, "ownerId": "tea-cli",
				"image":          map[string]any{"ownerId": "tea-cli", "imagePath": "nginx:alpine"},
				"serviceDetails": map[string]any{"runtime": "image", "plan": "free"},
				"secretFiles":    files(nil),
			})
		}},
		{"GraphQL createService", func(service string) contractOutcome {
			return c.gql(fmt.Sprintf(`mutation($f: [SecretFileInput]) { createService(ownerId:"tea-cli", name:%q, type:"web_service", image:"nginx:alpine", plan:"free", dryRun:true, secretFiles:$f) { id } }`, service),
				map[string]any{"f": files(nil)})
		}},
		{"MCP create_web_service", func(service string) contractOutcome {
			return c.tool("create_web_service", map[string]any{
				"name": service, "runtime": "image", "image": "nginx:alpine", "dryRun": true, "secretFiles": files(nil),
			})
		}},
	}
	for _, create := range serviceCreates {
		t.Run("create/"+create.name, func(t *testing.T) {
			c.t = t
			n++
			c.mustWrite(create.name, create.create(fmt.Sprintf("nul-%d", n)))
		})
	}
}

// graphqlTextGuard runs the boundary's text check on a document against the
// served schema.
func graphqlTextGuard(t *testing.T) func(query string, variables map[string]any) (string, bool) {
	t.Helper()
	schema, err := matrixServer(t).newSchema()
	if err != nil {
		t.Fatal(err)
	}
	return func(query string, variables map[string]any) (string, bool) {
		t.Helper()
		doc, err := parseGraphQL(query)
		if err != nil {
			t.Fatalf("parse %s: %v", query, err)
		}
		fragments, ops, err := graphqlDefinitions(doc)
		if err != nil {
			t.Fatal(err)
		}
		return invalidGraphQLText(&schema, fragments, ops, variables)
	}
}

// The exemption is the contents and nothing beside them: a NUL anywhere else
// in the same write, or a variable that also feeds another argument, is still
// refused with INVALID_TEXT naming it, and the contents must still be valid
// UTF-8.
func TestSecretFileContentExemptionStaysInContent(t *testing.T) {
	check := graphqlTextGuard(t)
	nul := gqlString(nulContent)
	for _, tc := range []struct {
		name      string
		query     string
		variables map[string]any
		refused   string // "" when the document passes
	}{
		{name: "contents in a fragment on the mutation root", query: `mutation { ...F } fragment F on Mutation { setSecretFile(serviceId:"web", name:"a", content:` + nul + `) }`},
		{name: "contents in an aliased setter", query: `mutation { x: setEnvGroupSecretFile(id:"evg", name:"a", content:` + nul + `) }`},
		{name: "a file name", query: `mutation { setSecretFile(serviceId:"web", name:"a\u0000", content:"ok") }`, refused: "name"},
		{name: "a file name beside contents", query: `mutation { patchServiceEnvironment(serviceId:"web", saveMode:"save_only", secretFiles:[{name:"a\u0000", content:` + nul + `}]) { rolledOut } }`, refused: "secretFiles"},
		{name: "a variable's value in the same patch", query: `mutation { patchServiceEnvironment(serviceId:"web", saveMode:"save_only", envVars:[{key:"K", value:"\u0000"}], secretFiles:[{name:"a", content:` + nul + `}]) { rolledOut } }`, refused: "envVars"},
		{name: "a NUL in an id on a query root", query: `{ service(id:` + nul + `) { id } }`, refused: "id"},
		{
			name:      "a typed file name",
			query:     `mutation($f: [EnvGroupSecretFilePatchInput!]) { patchEnvGroupEnvironment(id:"evg", saveMode:"save_only", secretFiles:$f) { revision } }`,
			variables: map[string]any{"f": []any{map[string]any{"name": "a\x00", "content": nulContent}}},
			refused:   "$f",
		},
		{
			name:      "a typed variable value beside typed files",
			query:     `mutation($e: [EnvironmentEnvVarPatchInput!], $f: [EnvironmentSecretFilePatchInput!]) { patchServiceEnvironment(serviceId:"web", saveMode:"save_only", envVars:$e, secretFiles:$f) { rolledOut } }`,
			variables: map[string]any{"e": []any{map[string]any{"key": "K", "value": "\x00"}}, "f": []any{map[string]any{"name": "a", "content": nulContent}}},
			refused:   "$e",
		},
		{
			name:      "a variable that also names the file",
			query:     `mutation($c: String!) { setSecretFile(serviceId:"web", name:$c, content:$c) }`,
			variables: map[string]any{"c": nulContent},
			refused:   "$c",
		},
		{
			name:      "a variable that also feeds another field",
			query:     `mutation($c: String!) { setSecretFile(serviceId:"web", name:"a", content:$c) x: setEnvGroupSecretFile(id:$c, name:"a", content:"") }`,
			variables: map[string]any{"c": nulContent},
			refused:   "$c",
		},
		{
			name:      "a variable declared differently by another operation",
			query:     `mutation A($f: [EnvGroupSecretFileInput!]) { createEnvGroup(name:"g", ownerId:"tea", secretFiles:$f) { id } } query B($f: [String]) { services(name:$f) { id } }`,
			variables: map[string]any{"f": []any{map[string]any{"name": "a", "content": nulContent}}},
			refused:   "$f",
		},
		{
			name:      "contents that are not UTF-8",
			query:     `mutation($c: String) { setSecretFile(serviceId:"web", name:"a", content:$c) }`,
			variables: map[string]any{"c": "a\xffb"},
			refused:   "$c",
		},
		{
			name:      "typed contents that are not UTF-8",
			query:     `mutation($f: [SecretFileInput]) { createService(ownerId:"tea", name:"s", type:"web_service", secretFiles:$f) { id } }`,
			variables: map[string]any{"f": []any{map[string]any{"name": "a", "content": "\xff"}}},
			refused:   "$f",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, bad := check(tc.query, tc.variables)
			if tc.refused == "" && bad {
				t.Fatalf("refused %q, want the contents taken", name)
			}
			if tc.refused != "" && (!bad || name != tc.refused) {
				t.Fatalf("refused %q (%v), want %q refused", name, bad, tc.refused)
			}
		})
	}

	for _, tc := range []struct {
		tool, args, refused string
	}{
		{"set_secret_file", `{"serviceId":"web","name":"a","content":"a\u0000b"}`, ""},
		{"set_secret_file", `{"serviceId":"web","name":"a\u0000","content":"ok"}`, "name"},
		{"patch_service_environment", `{"serviceId":"web","secretFiles":[{"name":"a","content":"\u0000"}]}`, ""},
		{"patch_service_environment", `{"serviceId":"web","secretFiles":[{"name":"a\u0000","content":"\u0000"}]}`, "secretFiles"},
		{"patch_service_environment", `{"serviceId":"web","envVars":[{"key":"K","value":"\u0000"}],"secretFiles":[{"name":"a","content":"ok"}]}`, "envVars"},
		{"create_agent_skill", `{"content":"\u0000"}`, "content"},
		{"get_service", `{"serviceId":"web","content":"\u0000"}`, "content"},
	} {
		name, bad := invalidMCPText(tc.tool, json.RawMessage(tc.args))
		if tc.refused == "" && bad {
			t.Errorf("%s %s: refused %q, want the contents taken", tc.tool, tc.args, name)
		}
		if tc.refused != "" && (!bad || name != tc.refused) {
			t.Errorf("%s %s: refused %q (%v), want %q refused", tc.tool, tc.args, name, bad, tc.refused)
		}
	}
}

// TestSecretFileContentPositions classifies every argument and input field
// named content, on GraphQL and MCP, by what the boundary does with a NUL
// there. A new one fails until it is listed here: in secretFileContentGraphQL
// or secretFileContentTools when it is a file's contents, false otherwise.
func TestSecretFileContentPositions(t *testing.T) {
	check := graphqlTextGuard(t)
	takesNUL := func(query string, variables map[string]any) bool {
		_, bad := check(query, variables)
		return !bad
	}
	schema, err := matrixServer(t).newSchema()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for typeName, typ := range schema.TypeMap() {
		switch typ := typ.(type) {
		case *graphql.InputObject:
			if _, ok := typ.Fields()["content"]; ok {
				got["GraphQL "+typeName+".content"] = takesNUL(`query($v: `+typeName+`) { __typename }`, map[string]any{"v": map[string]any{"content": "\x00"}})
			}
		case *graphql.Object:
			for fieldName, field := range typ.Fields() {
				for _, arg := range field.Args {
					if arg.Name() != "content" {
						continue
					}
					key := "GraphQL " + typeName + "." + fieldName + ".content"
					op := "query"
					switch typ {
					case schema.MutationType():
						op = "mutation"
					case schema.QueryType():
					default:
						got[key] = false // only a root field's contents are read
						continue
					}
					got[key] = takesNUL(op+` { `+fieldName+`(content: "\u0000") }`, nil)
				}
			}
		}
	}
	walkBexToolSchemas(t, func(tool, side string, tree any) {
		if side != "input" {
			return
		}
		for _, path := range schemaContentPaths(tree, nil) {
			_, bad := invalidMCPText(tool, json.RawMessage(nulArgsAt(path)))
			got["MCP "+tool+" "+strings.Join(path, ".")] = !bad
		}
	})
	want := map[string]bool{
		"GraphQL AgentSkillInput.content":                        false,
		"GraphQL EnvGroupSecretFileInput.content":                true,
		"GraphQL EnvGroupSecretFilePatchInput.content":           true,
		"GraphQL EnvironmentSecretFilePatchInput.content":        true,
		"GraphQL SecretFileInput.content":                        true,
		"GraphQL Mutation.setEnvGroupSecretFile.content":         true,
		"GraphQL Mutation.setSecretFile.content":                 true,
		"MCP create_agent_skill content":                         false,
		"MCP update_agent_skill content":                         false,
		"MCP set_secret_file content":                            true,
		"MCP set_env_group_secret_file content":                  true,
		"MCP create_build_source secretFiles.[].content":         true,
		"MCP create_cron_job secretFiles.[].content":             true,
		"MCP create_env_group secretFiles.[].content":            true,
		"MCP create_static_site secretFiles.[].content":          true,
		"MCP create_web_service secretFiles.[].content":          true,
		"MCP patch_env_group_environment secretFiles.[].content": true,
		"MCP patch_service_environment secretFiles.[].content":   true,
	}
	if !maps.Equal(got, want) {
		for key := range got {
			if w, ok := want[key]; !ok || w != got[key] {
				t.Errorf("%s takes a NUL: %v, want %v (listed %v)", key, got[key], w, ok)
			}
		}
		for key := range want {
			if _, ok := got[key]; !ok {
				t.Errorf("%s is listed but not in the schema", key)
			}
		}
	}
	for key := range secretFileContentGraphQL {
		if !want["GraphQL "+key] && !want["GraphQL Mutation."+key] {
			t.Errorf("secretFileContentGraphQL lists %s, which no schema position takes", key)
		}
	}
	for tool := range secretFileContentTools {
		if !want["MCP "+tool+" content"] {
			t.Errorf("secretFileContentTools lists %s, which has no content argument", tool)
		}
	}
}

// schemaContentPaths returns the path of every property named content in an
// input schema tree, "[]" standing for an array's items.
func schemaContentPaths(node any, path []string) [][]string {
	n, ok := node.(map[string]any)
	if !ok {
		return nil
	}
	var found [][]string
	if props, ok := n["properties"].(map[string]any); ok {
		for key, child := range props {
			at := append(append([]string{}, path...), key)
			if key == "content" {
				found = append(found, at)
			}
			found = append(found, schemaContentPaths(child, at)...)
		}
	}
	if items, ok := n["items"]; ok {
		found = append(found, schemaContentPaths(items, append(append([]string{}, path...), "[]"))...)
	}
	for _, union := range []string{"anyOf", "oneOf", "allOf"} {
		branches, _ := n[union].([]any)
		for _, branch := range branches {
			found = append(found, schemaContentPaths(branch, path)...)
		}
	}
	return found
}

// nulArgsAt is tool arguments holding a NUL at path and nothing else.
func nulArgsAt(path []string) string {
	var value any = "\x00"
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == "[]" {
			value = []any{value}
		} else {
			value = map[string]any{path[i]: value}
		}
	}
	raw, _ := json.Marshal(value)
	return string(raw)
}
