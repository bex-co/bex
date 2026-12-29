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
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// w2/123: the write census rows are generated from the schemas the surfaces
// already publish. A row is one line of the alias table (one stored field, and
// the REST body field, MCP argument and GraphQL argument that write it) plus the
// values to try; the wire type of the value, the GraphQL variable type and
// whether the argument may be left out are read from the pinned Render OpenAPI
// document, the MCP tools/list input schemas and the GraphQL schema, so a
// surface that declares the field with another type fails the census instead
// of being typed by hand. TestGeneratedRowsCoverEveryDeclaredField fails for a
// field a covered operation declares that no row drives.

// genResource is how the generated senders reach a stored resource.
type genResource struct {
	// scope names every identifier the resource's routes, tools and mutations
	// take: a REST path placeholder, an MCP argument or a GraphQL argument of
	// that name is filled from it, wherever the schema declares one.
	scope func(c *contractHarness) map[string]string
	// names are the keys scope fills, for the coverage guard to tell an
	// identifier from a field.
	names []string
	// filler is the setting an update that omits the field under test writes
	// instead, for a resource whose empty update is refused; nil sends no other
	// field.
	filler func(field string) (string, any)
	// get is the resource's REST GET route (a route that answers an object);
	// mcpGet the tool that reads it ("" when MCP has none).
	get    func(c *contractHarness) string
	mcpGet func(c *contractHarness) (tool string, args map[string]any)
}

func fixtureID(k resourceKind) func(c *contractHarness) string {
	return func(c *contractHarness) string { return c.fixtureID(k) }
}

// scopeOf is a scope whose names all take the one value id returns.
func scopeOf(id func(c *contractHarness) string, names ...string) func(c *contractHarness) map[string]string {
	return func(c *contractHarness) map[string]string {
		out := map[string]string{}
		for _, n := range names {
			out[n] = id(c)
		}
		return out
	}
}

var genResources = map[resourceKind]genResource{
	kindKeyValue: {
		scope: scopeOf(func(*contractHarness) string { return contractKeyValueID }, "id", "keyValueId"), names: []string{"id", "keyValueId"},
		get: func(*contractHarness) string { return "/v1/key-value/" + contractKeyValueID },
		mcpGet: func(*contractHarness) (string, map[string]any) {
			return "get_key_value", map[string]any{"keyValueId": contractKeyValueID}
		},
		filler: func(field string) (string, any) {
			if field == "name" {
				return "maxmemoryPolicy", "allkeys_lru"
			}
			return "name", "cache"
		}},
	kindPostgres: {
		scope: scopeOf(func(*contractHarness) string { return contractPostgresID }, "id", "postgresId"), names: []string{"id", "postgresId"},
		get: func(*contractHarness) string { return "/v1/postgres/" + contractPostgresID },
		mcpGet: func(*contractHarness) (string, map[string]any) {
			return "get_postgres", map[string]any{"postgresId": contractPostgresID}
		},
		filler: func(field string) (string, any) {
			if field == "name" {
				return "connectionPool", "none"
			}
			return "name", "orders"
		}},
	kindEnvGroup: {
		scope: scopeOf(func(c *contractHarness) string { return c.envGroup() }, "id"), names: []string{"id"},
		get: func(c *contractHarness) string { return "/v1/env-groups/" + c.envGroup() },
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_env_group", map[string]any{"id": c.envGroup()}
		}},
	kindProject: {
		scope: scopeOf(fixtureID(kindProject), "id"), names: []string{"id"},
		get: func(c *contractHarness) string { return "/v1/projects/" + c.fixtureID(kindProject) },
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_project", map[string]any{"id": c.fixtureID(kindProject)}
		}},
	kindEnvironment: {
		scope: scopeOf(fixtureID(kindEnvironment), "id"), names: []string{"id"},
		get: func(c *contractHarness) string { return "/v1/environments/" + c.fixtureID(kindEnvironment) },
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_environment", map[string]any{"id": c.fixtureID(kindEnvironment)}
		}},
	kindWebhook: {
		scope: scopeOf(fixtureID(kindWebhook), "id"), names: []string{"id"},
		get: func(c *contractHarness) string { return "/v1/webhooks/" + c.fixtureID(kindWebhook) }},
	kindDisk: {
		scope: scopeOf(fixtureID(kindDisk), "id", "diskId"), names: []string{"id", "diskId"},
		get: func(c *contractHarness) string { return "/v1/disks/" + c.fixtureID(kindDisk) },
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_disk", map[string]any{"diskId": c.fixtureID(kindDisk)}
		}},
	kindRegistryCredential: {
		scope: scopeOf(fixtureID(kindRegistryCredential), "id"), names: []string{"id"},
		get: func(c *contractHarness) string {
			return "/v1/registrycredentials/" + c.fixtureID(kindRegistryCredential)
		},
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_registry_credential", map[string]any{"id": c.fixtureID(kindRegistryCredential)}
		}},
	kindOwnerNotifications: {
		scope: scopeOf(func(*contractHarness) string { return "tea-cli" }, "ownerId"), names: []string{"ownerId"},
		get: func(*contractHarness) string { return "/v1/notification-settings/owners/tea-cli" },
		mcpGet: func(*contractHarness) (string, map[string]any) {
			return "get_owner_notification_settings", map[string]any{}
		}},
	// The caller's own deploy-notification preferences (w2/124): a bex
	// extension, so no resource id; the workspace is the caller's default.
	kindUserNotifications: {
		scope: func(c *contractHarness) map[string]string {
			c.fixtureID(kindUserNotifications)
			return map[string]string{}
		},
		get: func(c *contractHarness) string {
			c.fixtureID(kindUserNotifications)
			return "/v1/notification-settings"
		},
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			c.fixtureID(kindUserNotifications)
			return "get_notification_settings", map[string]any{}
		}},
	// The harness workspace's billing: the key is attributed to a person, as
	// the billing email takes the export class (w2/125).
	kindWorkspaceBilling: {
		scope: func(c *contractHarness) map[string]string {
			c.fixtureID(kindWorkspaceBilling)
			return map[string]string{"workspaceId": "tea-cli"}
		},
		names: []string{"workspaceId"},
		get: func(c *contractHarness) string {
			c.fixtureID(kindWorkspaceBilling)
			return "/v1/workspaces/tea-cli/billing/email"
		},
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			c.fixtureID(kindWorkspaceBilling)
			return "get_billing_email", map[string]any{}
		}},
	kindWorkspaceBillingInfo: {
		scope: func(c *contractHarness) map[string]string {
			c.fixtureID(kindWorkspaceBilling)
			return map[string]string{"workspaceId": "tea-cli"}
		},
		names: []string{"workspaceId"},
		get: func(c *contractHarness) string {
			c.fixtureID(kindWorkspaceBilling)
			return "/v1/workspaces/tea-cli/billing/info"
		},
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			c.fixtureID(kindWorkspaceBilling)
			return "get_billing_info", map[string]any{}
		}},
	kindBuildSource: {
		scope: func(c *contractHarness) map[string]string {
			return map[string]string{"id": c.bdsID, "buildSourceId": c.bdsID}
		},
		names: []string{"id", "buildSourceId"},
		get:   func(c *contractHarness) string { return "/v1/build-sources/" + c.bdsID },
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_build_source", map[string]any{"buildSourceId": c.bdsID}
		}},
	kindSandboxGroup: {
		scope: scopeOf(fixtureID(kindSandboxGroup), "id", "sandboxGroupId"), names: []string{"id", "sandboxGroupId"},
		get: func(c *contractHarness) string { return "/v1/sandbox-groups/" + c.fixtureID(kindSandboxGroup) },
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			return "get_sandbox_group", map[string]any{"id": c.fixtureID(kindSandboxGroup)}
		}},
	kindSandboxCredential: {
		names: []string{"sandboxGroupId", "credentialId", "id"},
		scope: func(c *contractHarness) map[string]string {
			c.fixtureID(kindSandboxCredential)
			return map[string]string{"sandboxGroupId": c.fixtureID(kindSandboxGroup), "credentialId": sandboxCredentialID, "id": sandboxCredentialID}
		},
		get: func(c *contractHarness) string {
			c.fixtureID(kindSandboxCredential)
			return "/v1/sandbox-groups/" + c.fixtureID(kindSandboxGroup) + "/credentials/" + sandboxCredentialID
		},
		mcpGet: func(c *contractHarness) (string, map[string]any) {
			c.fixtureID(kindSandboxCredential)
			return "get_sandbox_group_credential", map[string]any{"sandboxGroupId": c.fixtureID(kindSandboxGroup), "credentialId": sandboxCredentialID}
		}},
	// A custom domain is added to a service: the service is read back, the
	// domain list being an array.
	kindCustomDomain: {
		scope: scopeOf(func(*contractHarness) string { return "web" }, "id", "serviceId"), names: []string{"web", "id", "serviceId"},
		get: func(*contractHarness) string { return "/v1/services/web" },
		mcpGet: func(*contractHarness) (string, map[string]any) {
			return "get_service", map[string]any{"serviceId": "web"}
		}},
}

const sandboxCredentialID = "my-key"

// genSurface is one surface of an alias line: REST "<METHOD> <pattern>
// <field>", MCP "<tool> <field>", GraphQL "<mutation> <arg>[.<field>]" where
// the dotted form is a field of an input-object argument.
type genSurface struct {
	surface string // "REST", "MCP" or "GQL"
	op      string // "<METHOD> <pattern>", the tool or the mutation
	field   string // the body field, tool argument or mutation argument
	sub     string // the field of an input-object argument
	// setter marks a mutation whose argument is its whole purpose: it has no
	// omitted shape although the schema declares the argument nullable (it takes
	// an alternative, entries or cidrs).
	setter bool
}

// opName is the operation as the scope matrix names it.
func (g genSurface) opName() string {
	switch g.surface {
	case "REST":
		return "REST " + g.op
	case "GQL":
		return "GQL Mutation." + g.op
	}
	return "MCP " + g.op
}

func (g genSurface) label() string {
	switch g.surface {
	case "REST":
		return g.surface + " " + g.op
	case "GQL":
		return "GraphQL " + g.op
	}
	return "MCP " + g.op
}

// parseAlias reads an alias line: surfaces separated by " | ".
func parseAlias(line string) []genSurface {
	var out []genSurface
	for _, part := range strings.Split(line, " | ") {
		words := strings.Fields(part)
		surface, rest := words[0], words[1:]
		g := genSurface{surface: surface}
		switch surface {
		case "REST":
			g.op, g.field = rest[0]+" "+rest[1], rest[2]
			g.field, g.setter = strings.CutSuffix(g.field, "!")
		case "MCP", "GQL":
			g.op, g.field = rest[0], rest[1]
			if surface == "GQL" {
				g.field, g.setter = strings.CutSuffix(g.field, "!")
				g.field, g.sub, _ = strings.Cut(g.field, ".")
			}
		default:
			panic("write census alias: unknown surface in " + part)
		}
		out = append(out, g)
	}
	return out
}

// genRow is one alias line and the values the census tries on it.
type genRow struct {
	writeField
	alias string
	// encode turns a word into the wire value of an object-valued field; the
	// boolean and integer types are encoded from the schema.
	encode func(string) any
}

// writeSchemas are the published schemas the generator reads.
type writeSchemas struct {
	rest map[string]map[string]*fieldDecl // "<METHOD> <pattern>" -> field -> decl
	mcp  map[string]map[string]*fieldDecl // tool -> argument -> decl
	gql  *graphql.Schema
}

var placeholder = regexp.MustCompile(`\{[^}]*\}`)

// restKey names a route by its method and shape: Render's document and bex's
// mux name a path variable differently ({serviceId}, {id}).
func restKey(op string) string { return placeholder.ReplaceAllString(op, "{}") }

// fieldDecl is how one surface declares a field.
type fieldDecl struct {
	// wire is the JSON type: string, boolean, integer, array or object.
	wire     string
	required bool
	// varType is the GraphQL variable type text of the field.
	varType string
}

func loadWriteSchemas(t *testing.T) *writeSchemas {
	t.Helper()
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	ws := &writeSchemas{rest: map[string]map[string]*fieldDecl{}, mcp: map[string]map[string]*fieldDecl{}}
	for path, item := range contract.document.Paths.Map() {
		for method, op := range item.Operations() {
			if op.RequestBody == nil || op.RequestBody.Value == nil {
				continue
			}
			media := op.RequestBody.Value.Content.Get("application/json")
			if media == nil || media.Schema == nil || media.Schema.Value == nil {
				continue
			}
			decls := map[string]*fieldDecl{}
			for name, prop := range media.Schema.Value.Properties {
				d := &fieldDecl{wire: "object", required: slices.Contains(media.Schema.Value.Required, name)}
				if prop.Value != nil && prop.Value.Type != nil && len(prop.Value.Type.Slice()) > 0 {
					d.wire = prop.Value.Type.Slice()[0]
				}
				decls[name] = d
			}
			ws.rest[restKey(method+" /v1"+path)] = decls
		}
	}
	srv := matrixServer(t)
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	ws.gql = &schema
	tools, err := mcpSession(t, srv).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		in, _ := tool.InputSchema.(map[string]any)
		props, _ := in["properties"].(map[string]any)
		required, _ := in["required"].([]any)
		decls := map[string]*fieldDecl{}
		for name, raw := range props {
			p, _ := raw.(map[string]any)
			d := &fieldDecl{wire: "object"}
			switch ty := p["type"].(type) {
			case string:
				d.wire = ty
			case []any:
				for _, v := range ty {
					if s, _ := v.(string); s != "null" {
						d.wire = s
					}
				}
			}
			for _, r := range required {
				d.required = d.required || r == name
			}
			decls[name] = d
		}
		ws.mcp[tool.Name] = decls
	}
	return ws
}

// gqlWire is the JSON type a GraphQL type carries.
func gqlWire(t graphql.Type) string {
	switch n := graphql.GetNullable(t).(type) {
	case *graphql.List:
		return "array"
	case *graphql.Scalar:
		switch n.Name() {
		case "Boolean":
			return "boolean"
		case "Int":
			return "integer"
		}
		return "string"
	case *graphql.Enum:
		return "string"
	}
	return "object"
}

// gqlDecl is the declaration of a mutation argument, or of a field of an
// input-object argument.
func (ws *writeSchemas) gqlDecl(mutation, arg, sub string) (*fieldDecl, *graphql.FieldDefinition) {
	f := ws.gql.MutationType().Fields()[mutation]
	if f == nil {
		return nil, nil
	}
	for _, a := range f.Args {
		if a.Name() != arg {
			continue
		}
		ty := a.Type
		if sub != "" {
			input, ok := graphql.GetNamed(ty).(*graphql.InputObject)
			if !ok {
				return nil, f
			}
			sf, ok := input.Fields()[sub]
			if !ok {
				return nil, f
			}
			ty = sf.Type
		}
		_, nonNull := ty.(*graphql.NonNull)
		return &fieldDecl{wire: gqlWire(ty), required: nonNull, varType: ty.String()}, f
	}
	return nil, f
}

func (ws *writeSchemas) decl(g genSurface) *fieldDecl {
	switch g.surface {
	case "REST":
		return ws.rest[restKey(g.op)][g.field]
	case "MCP":
		return ws.mcp[g.op][g.field]
	}
	d, _ := ws.gqlDecl(g.op, g.field, g.sub)
	return d
}

// wire is the field's JSON type, which every surface that declares it must
// agree on; the first surface that declares it names it.
func (ws *writeSchemas) wire(surfaces []genSurface) (wire string, disagreements []string) {
	for _, g := range surfaces {
		d := ws.decl(g)
		if d == nil {
			continue
		}
		if wire == "" {
			wire = d.wire
		}
		if d.wire != wire {
			disagreements = append(disagreements, fmt.Sprintf("%s declares %s, not %s", g.label(), d.wire, wire))
		}
	}
	return wire, disagreements
}

// pathFor fills every placeholder of a route pattern from the resource scope.
func pathFor(pattern string, scope map[string]string) string {
	var out strings.Builder
	for {
		open := strings.Index(pattern, "{")
		if open < 0 {
			break
		}
		end := strings.Index(pattern, "}")
		out.WriteString(pattern[:open] + scope[pattern[open+1:end]])
		pattern = pattern[end+1:]
	}
	return out.String() + pattern
}

type genSend = func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool)

// restSender patches one body field of a resource's route.
func restSender(res genResource, g genSurface) genSend {
	method, pattern, _ := strings.Cut(g.op, " ")
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		if !in.set && g.setter {
			return contractOutcome{}, false
		}
		body := map[string]any{}
		if in.set {
			body[g.field] = pick(in, valid)
		} else if res.filler != nil {
			k, v := res.filler(g.field)
			body[k] = v
		}
		if in.sibling {
			body["bogusField"] = "x"
		}
		return c.rest(method, pathFor(pattern, res.scope(c)), body), true
	}
}

// mcpSender calls a tool with the scope names its input schema declares.
func mcpSender(ws *writeSchemas, res genResource, g genSurface) genSend {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		args := map[string]any{}
		for name, value := range res.scope(c) {
			if ws.mcp[g.op][name] != nil {
				args[name] = value
			}
		}
		if in.set {
			args[g.field] = pick(in, valid)
		} else if res.filler != nil {
			k, v := res.filler(g.field)
			args[k] = v
		}
		if in.sibling {
			args["bogusField"] = "x"
		}
		return c.tool(g.op, args), true
	}
}

// gqlSender calls a mutation. An argument the schema declares non-null has no
// omitted shape; a nullable one is left out (or, inside an input object, the
// object is sent empty).
func gqlSender(ws *writeSchemas, res genResource, g genSurface) genSend {
	d, f := ws.gqlDecl(g.op, g.field, g.sub)
	if d == nil {
		panic(fmt.Sprintf("write census: GraphQL %s has no argument %s", g.op, g.field))
	}
	selection := ""
	if _, isObject := graphql.GetNamed(f.Type).(*graphql.Object); isObject {
		selection = " { __typename }"
	}
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		if !in.set && (d.required || g.setter) {
			return contractOutcome{}, false
		}
		var args []string
		for _, a := range f.Args {
			if value, ok := res.scope(c)[a.Name()]; ok && a.Name() != g.field {
				args = append(args, fmt.Sprintf("%s:%q", a.Name(), value))
			}
		}
		slices.Sort(args)
		var vars map[string]any
		switch {
		case g.sub == "":
			if in.set {
				args = append(args, g.field+":$v")
				vars = map[string]any{"v": pick(in, valid)}
			}
			if in.sibling {
				args = append(args, `bogusField: "x"`)
			}
		default:
			var inner []string
			if in.set {
				inner = append(inner, g.sub+":$v")
				vars = map[string]any{"v": pick(in, valid)}
			}
			if in.sibling {
				inner = append(inner, `bogusField: "x"`)
			}
			args = append(args, fmt.Sprintf("%s:{%s}", g.field, strings.Join(inner, ", ")))
		}
		decl := ""
		if vars != nil {
			decl = fmt.Sprintf("($v: %s)", d.varType)
		}
		call := g.op
		if len(args) > 0 {
			call += "(" + strings.Join(args, ", ") + ")"
		}
		return c.gql(fmt.Sprintf(`mutation%s { %s%s }`, decl, call, selection), vars), true
	}
}

// generatedWriteFields builds the census rows of the alias table from the
// schemas; schema disagreements are reported on t.
func generatedWriteFields(t *testing.T, ws *writeSchemas) []writeField {
	t.Helper()
	var out []writeField
	for _, row := range genRows {
		surfaces := parseAlias(row.alias)
		res, ok := genResources[row.kind]
		if !ok {
			t.Fatalf("%s: no genResources entry for its kind", row.name)
		}
		wire, disagreements := ws.wire(surfaces)
		for _, d := range disagreements {
			if _, owned := writeSchemaPending[row.name+" | "+d]; !owned {
				t.Errorf("%s: %s", row.name, d)
			}
		}
		for _, g := range surfaces {
			if d := ws.decl(g); d != nil && g.surface != "GQL" && d.required && !row.required {
				t.Errorf("%s: %s requires the field, so the row must say required: an omitted field is refused on every surface", row.name, g.label())
			}
		}
		var conv func(string) any
		switch wire {
		case "boolean":
			conv = boolValue
		case "integer":
			conv = intValue
		case "array", "object":
			conv = row.encode
			if conv == nil {
				t.Fatalf("%s: a %s-valued field needs an encode function", row.name, wire)
			}
		}
		f := row.writeField
		for _, g := range surfaces {
			var send genSend
			switch g.surface {
			case "REST":
				send = restSender(res, g)
			case "MCP":
				send = mcpSender(ws, res, g)
			default:
				send = gqlSender(ws, res, g)
			}
			if conv != nil {
				send = objectValued(f.unknown, conv, send)
			}
			f.surfaces = append(f.surfaces, writeSurface{name: g.label(), ops: []string{g.opName()}, send: send})
		}
		out = append(out, f)
	}
	return out
}

// allWriteFields is every census row: the generated ones and the service rows
// that are still written by hand.
func allWriteFields(t *testing.T) []writeField {
	t.Helper()
	ws := loadWriteSchemas(t)
	return append(generatedWriteFields(t, ws), writeFields...)
}

// writeSchemaPending is every schema disagreement the generator found,
// keyed "<row> | <what>", with the inbox note that owns it. A key that no longer
// disagrees fails the test, so the list only shrinks.
var writeSchemaPending = map[string]string{}

// writeModifierArgs are the arguments that qualify a request and are no stored
// field: the workspace a call acts in and the GraphQL confirm and dry-run flags.
var writeModifierArgs = map[string]bool{"workspaceId": true, "ownerId": true, "confirm": true, "dryRun": true}

// writeFieldsNotDriven is every field a driven operation declares that no alias
// row writes yet, keyed "<operation> <field>", with the reason.
var writeFieldsNotDriven = map[string]string{
	"GQL Mutation.updateBuildSource git":                                                  "a nested source object (the repository or the image) that needs its own encode function and a fixture the fake cluster can build: the next slice",
	"GQL Mutation.updateBuildSource image":                                                "a nested source object (the repository or the image) that needs its own encode function and a fixture the fake cluster can build: the next slice",
	"MCP update_build_source git":                                                         "a nested source object (the repository or the image) that needs its own encode function and a fixture the fake cluster can build: the next slice",
	"MCP update_build_source image":                                                       "a nested source object (the repository or the image) that needs its own encode function and a fixture the fake cluster can build: the next slice",
	"REST PATCH /v1/build-sources/{buildSourceId} git":                                    "a nested source object (the repository or the image) that needs its own encode function and a fixture the fake cluster can build: the next slice",
	"REST PATCH /v1/build-sources/{buildSourceId} image":                                  "a nested source object (the repository or the image) that needs its own encode function and a fixture the fake cluster can build: the next slice",
	"GQL Mutation.updateEnvironment ipAllowList":                                          "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateEnvironment ipAllowListEntries":                                   "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateEnvironment networkIsolationEnabled":                              "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateEnvironment protectedStatus":                                      "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateSandboxGroupCredential input.injection":                           "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateSandboxGroupCredential input.methods":                             "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateSandboxGroupCredential input.paths":                               "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"GQL Mutation.updateSandboxGroup patch":                                               "an input-object alias of concurrencyLimit: needs the object form of the alias line",
	"GQL Mutation.updateWebhookEndpoint eventTypes":                                       "REST names it eventFilter and the others eventTypes, and the value is an array: needs an encode function",
	"MCP update_environment databaseIds":                                                  "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment envGroupIds":                                                  "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment ipAllowListCidrs":                                             "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment ipAllowList":                                                  "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment keyValueIds":                                                  "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment networkIsolationEnabled":                                      "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment protectedStatus":                                              "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_environment serviceIds":                                                   "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_postgres datadogAPIKey":                                                   "write-only: no read shows the key, and a change restarts the database (w6/m1097, datadog_test.go)",
	"MCP update_postgres datadogSite":                                                     "set with the write-only key, and a change restarts the database (w6/m1097, datadog_test.go)",
	"MCP update_postgres enableHighAvailability":                                          "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_postgres parameterOverrides":                                              "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_postgres readReplicas":                                                    "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_project databaseIds":                                                      "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_project keyValueIds":                                                      "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_project serviceIds":                                                       "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_sandbox_group_credential injection":                                       "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_sandbox_group_credential methods":                                         "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_sandbox_group_credential paths":                                           "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"MCP update_webhook_endpoint eventTypes":                                              "REST names it eventFilter and the others eventTypes, and the value is an array: needs an encode function",
	"REST PATCH /v1/environments/{id} ipAllowList":                                        "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/environments/{id} networkIsolationEnabled":                            "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/environments/{id} protectedStatus":                                    "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/postgres/{id} datadogAPIKey":                                          "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/postgres/{id} datadogSite":                                            "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/postgres/{id} enableHighAvailability":                                 "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/postgres/{id} readReplicas":                                           "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/registrycredentials/{id} registry":                                    "an echo, not a stored field: Render sends the registry with the update and bex checks it names the stored host (a credential's host never changes), so GraphQL and MCP, which Render has no counterpart for, take no such argument; held by TestRegistryCredentialPatchRegistryIsAnEchoOfTheStoredHost",
	"REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} injection": "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} methods":   "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} paths":     "an array- or object-valued setting that needs its own encode function or a linked-resource fixture: the next slice",
	"REST PATCH /v1/webhooks/{id} eventFilter":                                            "REST names it eventFilter and the others eventTypes, and the value is an array: needs an encode function",
}

var longName = strings.Repeat("x", 300)

// genRows is the alias table: one line per stored field, naming the REST body
// field, MCP argument and GraphQL argument that write it.
var genRows = []genRow{
	{writeField: writeField{name: "keyValue name", kind: kindKeyValue, valid: "sessions", other: "queue", unknown: longName, accepts: []string{"unknown value"},
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/key-value/{id} name | REST PATCH /v1/redis/{id} name | GQL renameKeyValue name | MCP update_key_value name"},
	{writeField: writeField{name: "keyValue plan", kind: kindKeyValue, valid: "standard", other: "pro", unknown: "bogus_plan",
		read: func(d map[string]any) string { return nested(d, "plan") }},
		alias: "REST PATCH /v1/key-value/{id} plan | REST PATCH /v1/redis/{id} plan | GQL updateKeyValuePlan plan | MCP update_key_value plan"},
	{writeField: writeField{name: "keyValue maxmemoryPolicy", kind: kindKeyValue, valid: "allkeys_lru", other: "noeviction", unknown: "bogus_policy",
		read: func(d map[string]any) string { return nested(d, "options", "maxmemoryPolicy") }},
		alias: "REST PATCH /v1/key-value/{id} maxmemoryPolicy | REST PATCH /v1/redis/{id} maxmemoryPolicy | GQL setKeyValueMaxmemoryPolicy maxmemoryPolicy | MCP update_key_value maxmemoryPolicy"},
	{writeField: writeField{name: "keyValue public", kind: kindKeyValue, valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "public") }},
		alias: "REST PATCH /v1/key-value/{id} public | REST PATCH /v1/redis/{id} public | GQL setKeyValuePublic public | MCP update_key_value public"},
	{writeField: writeField{name: "keyValue ipAllowList", kind: kindKeyValue, valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string { return firstCIDR(d["ipAllowList"]) }},
		alias:  "REST PATCH /v1/key-value/{id} ipAllowList | REST PATCH /v1/redis/{id} ipAllowList | GQL setKeyValueIpAllowList entries! | MCP update_key_value ipAllowList",
		encode: allowListValue},
	{writeField: writeField{name: "keyValue persistenceMode", kind: kindKeyValue, valid: "snapshot", other: "journal_snapshot", unknown: "bogus_mode",
		read: func(d map[string]any) string { return nested(d, "options", "persistenceMode") }},
		alias: "REST PATCH /v1/key-value/{id} persistenceMode | REST PATCH /v1/redis/{id} persistenceMode | GQL setKeyValuePersistenceMode persistenceMode | MCP update_key_value persistenceMode"},
	{writeField: writeField{name: "postgres plan", kind: kindPostgres, valid: "basic_1gb", other: "pro_4gb", unknown: "bogus_plan",
		read: func(d map[string]any) string { return nested(d, "plan") }},
		alias: "REST PATCH /v1/postgres/{id} plan | GQL updateDatabasePlan plan | MCP update_postgres plan"},
	{writeField: writeField{name: "postgres connectionPool", kind: kindPostgres, valid: "pgbouncer", other: "none", unknown: "bogus_pool",
		read: func(d map[string]any) string { return nested(d, "connectionPool") }},
		alias: "REST PATCH /v1/postgres/{id} connectionPool | GQL updateDatabaseConnectionPool connectionPool | MCP update_postgres connectionPool"},
	{writeField: writeField{name: "postgres name", kind: kindPostgres, valid: "billing", other: "ledger", unknown: longName, accepts: []string{"unknown value"},
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/postgres/{id} name | GQL renameDatabase name | MCP update_postgres name"},
	// A durable plan's upgrade needs a completed physical backup, which the
	// fake cluster has none of.
	{writeField: writeField{name: "postgres version", kind: kindPostgres, valid: "18", other: "18", unknown: "bogus_version",
		noReadBack: "an upgrade of a durable plan needs a completed physical backup, which the fake cluster has none of",
		read:       func(d map[string]any) string { return nested(d, "version") }},
		alias: "REST PATCH /v1/postgres/{id} version | GQL updateDatabaseVersion version | GQL upgradeDatabase newVersion | MCP update_postgres version"},
	{writeField: writeField{name: "postgres diskSizeGB", kind: kindPostgres, valid: "10", other: "15", unknown: "7",
		read: func(d map[string]any) string {
			if n, ok := d["diskSizeGB"].(float64); ok {
				return fmt.Sprint(int(n))
			}
			return ""
		}},
		alias: "REST PATCH /v1/postgres/{id} diskSizeGB | GQL updateDatabaseDiskSize diskSizeGB | MCP update_postgres diskSizeGB"},
	{writeField: writeField{name: "postgres enableDiskAutoscaling", kind: kindPostgres, valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "diskAutoscalingEnabled") }},
		alias: "REST PATCH /v1/postgres/{id} enableDiskAutoscaling | GQL updateDatabaseDiskAutoscaling enabled | MCP update_postgres enableDiskAutoscaling"},
	{writeField: writeField{name: "postgres public", kind: kindPostgres, valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "public") }},
		alias: "REST PATCH /v1/postgres/{id} public | GQL setDatabasePublic public | MCP update_postgres public"},
	{writeField: writeField{name: "postgres passwordEncryption", kind: kindPostgres, valid: "scram-sha-256", other: "scram-sha-256", unknown: "bogus_encryption",
		read: func(d map[string]any) string { return nested(d, "passwordEncryption") }},
		alias: "REST PATCH /v1/postgres/{id} passwordEncryption | GQL updateDatabasePasswordEncryption passwordEncryption | MCP update_postgres passwordEncryption"},
	{writeField: writeField{name: "postgres ipAllowList", kind: kindPostgres, valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string { return firstCIDR(d["ipAllowList"]) }},
		alias:  "REST PATCH /v1/postgres/{id} ipAllowList | GQL setDatabaseIpAllowList entries! | MCP update_postgres ipAllowList",
		encode: allowListValue},
	{writeField: writeField{name: "envGroup name", kind: kindEnvGroup, valid: "shared", other: "shared-two", unknown: longName, required: true,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/env-groups/{id} name | GQL renameEnvGroup name | MCP rename_env_group name"},
	{writeField: writeField{name: "project name", kind: kindProject, valid: "beta", other: "gamma", unknown: longName,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/projects/{id} name | GQL renameProject name | MCP update_project name"},
	// required: an environment update that names nothing is a 400 on every
	// surface (w2/122), though Render's environmentPATCHInput declares no
	// required field and Render's answer to {} is unverified: bex's own rule,
	// recorded in ADR018.
	{writeField: writeField{name: "environment name", kind: kindEnvironment, valid: "staging", other: "qa", unknown: longName, required: true,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/environments/{id} name | GQL renameEnvironment name | GQL updateEnvironment name | MCP update_environment name"},
	{writeField: writeField{name: "webhook name", kind: kindWebhook, valid: "primary", other: "secondary", unknown: longName,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/webhooks/{id} name | GQL updateWebhookEndpoint name | MCP update_webhook_endpoint name"},
	{writeField: writeField{name: "webhook url", kind: kindWebhook, valid: "https://example.com/a", other: "https://example.com/b", unknown: "not a url",
		noReadBack: "repointing a webhook takes the credential class the harness caller lacks (webhooks/service.go mayManageWorkspace)",
		read:       func(d map[string]any) string { return nested(d, "url") }},
		alias: "REST PATCH /v1/webhooks/{id} url | GQL updateWebhookEndpoint url | MCP update_webhook_endpoint url"},
	{writeField: writeField{name: "webhook enabled", kind: kindWebhook, valid: "disabled", other: "enabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "enabled") }},
		alias: "REST PATCH /v1/webhooks/{id} enabled | GQL updateWebhookEndpoint enabled | GQL setWebhookEndpointEnabled enabled | MCP update_webhook_endpoint enabled"},
	{writeField: writeField{name: "disk name", kind: kindDisk, valid: "files", other: "media", unknown: longName,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/disks/{diskId} name | GQL updateDisk name | MCP update_disk name"},
	{writeField: writeField{name: "disk mountPath", kind: kindDisk, valid: "/files", other: "/media", unknown: "relative/path",
		read: func(d map[string]any) string { return nested(d, "mountPath") }},
		alias: "REST PATCH /v1/disks/{diskId} mountPath | GQL updateDisk mountPath | MCP update_disk mountPath"},
	{writeField: writeField{name: "disk sizeGB", kind: kindDisk, valid: "5", other: "10", unknown: "0",
		read: func(d map[string]any) string {
			if n, ok := d["sizeGB"].(float64); ok {
				return fmt.Sprint(int(n))
			}
			return ""
		}},
		alias: "REST PATCH /v1/disks/{diskId} sizeGB | GQL updateDisk sizeGB | MCP update_disk sizeGB"},
	// registry credentials: the secret is never returned, so authToken has no
	// read-back.
	{writeField: writeField{name: "registryCredential name", kind: kindRegistryCredential, valid: "primary", other: "secondary", unknown: longName,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/registrycredentials/{id} name | GQL updateRegistryCredential name | MCP update_registry_credential name"},
	{writeField: writeField{name: "registryCredential username", kind: kindRegistryCredential, valid: "alice", other: "bob", unknown: longName,
		read: func(d map[string]any) string { return nested(d, "username") }},
		alias: "REST PATCH /v1/registrycredentials/{id} username | GQL updateRegistryCredential username | MCP update_registry_credential username"},
	{writeField: writeField{name: "registryCredential authToken", kind: kindRegistryCredential, valid: "token-one", other: "token-two", unknown: longName,
		// A secret has no invalid shape but its type: a long one is stored.
		accepts:    []string{"unknown value"},
		noReadBack: "the token is stored and never returned by any surface",
		read:       func(d map[string]any) string { return nested(d, "authToken") }},
		alias: "REST PATCH /v1/registrycredentials/{id} authToken | GQL updateRegistryCredential authToken | MCP update_registry_credential authToken"},
	{writeField: writeField{name: "registryCredential expiresAt", kind: kindRegistryCredential, valid: "2030-01-01T00:00:00Z", other: "2031-01-01T00:00:00Z", unknown: "not-a-time",
		// An empty expiry clears it, on every surface.
		accepts: []string{"empty"},
		read:    func(d map[string]any) string { return nested(d, "expiresAt") }},
		alias: "REST PATCH /v1/registrycredentials/{id} expiresAt | GQL updateRegistryCredential expiresAt | MCP update_registry_credential expiresAt"},
	// owner notification settings
	{writeField: writeField{name: "owner emailEnabled", kind: kindOwnerNotifications, valid: "disabled", other: "enabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "emailEnabled") }},
		alias: "REST PATCH /v1/notification-settings/owners/{ownerId} emailEnabled | GQL updateOwnerNotificationSettings input.emailEnabled | MCP update_owner_notification_settings emailEnabled"},
	{writeField: writeField{name: "owner notificationsToSend", kind: kindOwnerNotifications, valid: "all", other: "none", unknown: "bogus_policy",
		read: func(d map[string]any) string { return nested(d, "notificationsToSend") }},
		alias: "REST PATCH /v1/notification-settings/owners/{ownerId} notificationsToSend | GQL updateOwnerNotificationSettings input.notificationsToSend | MCP update_owner_notification_settings notificationsToSend"},
	// user notification settings (w2/124): bex's own, so Render does not decide
	// whether deployFailed is required. Every surface takes it as optional (a
	// partial update, as REST always did) and an update naming nothing changes
	// nothing. deployStarted and deploySucceeded take only false: the row's two
	// values are both false, so the round trip reads false back and the refusal
	// cases run.
	{writeField: writeField{name: "user deployFailed", kind: kindUserNotifications, valid: "disabled", other: "enabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "deployFailed") }},
		alias: "REST PATCH /v1/notification-settings deployFailed | GQL updateNotificationSettings deployFailed | MCP update_notification_settings deployFailed"},
	{writeField: writeField{name: "user deployStarted", kind: kindUserNotifications, valid: "disabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "deployStarted") }},
		alias: "REST PATCH /v1/notification-settings deployStarted | GQL updateNotificationSettings deployStarted | MCP update_notification_settings deployStarted"},
	{writeField: writeField{name: "user deploySucceeded", kind: kindUserNotifications, valid: "disabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "deploySucceeded") }},
		alias: "REST PATCH /v1/notification-settings deploySucceeded | GQL updateNotificationSettings deploySucceeded | MCP update_notification_settings deploySucceeded"},
	// previewNotificationsEnabled takes only false (true is refused by name: bex has
	// no preview environments), so both of the row's values are false.
	{writeField: writeField{name: "owner previewNotificationsEnabled", kind: kindOwnerNotifications, valid: "disabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "previewNotificationsEnabled") }},
		alias: "REST PATCH /v1/notification-settings/owners/{ownerId} previewNotificationsEnabled | GQL updateOwnerNotificationSettings input.previewNotificationsEnabled | MCP update_owner_notification_settings previewNotificationsEnabled"},
	// The bare-CIDR form of an allow list (w2/124): REST PUT, the GraphQL
	// setter's alternative to entries, and the MCP tool's cidrs argument.
	{writeField: writeField{name: "keyValue ipAllowList cidrs", kind: kindKeyValue, valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string { return firstCIDR(d["ipAllowList"]) }},
		alias:  "REST PUT /v1/key-value/{id}/ip-allow-list cidrs! | GQL setKeyValueIpAllowList cidrs! | MCP update_key_value ipAllowListCidrs",
		encode: cidrListValue},
	{writeField: writeField{name: "postgres ipAllowList cidrs", kind: kindPostgres, valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string { return firstCIDR(d["ipAllowList"]) }},
		alias:  "REST PUT /v1/postgres/{id}/ip-allow-list cidrs! | GQL setDatabaseIpAllowList cidrs! | MCP update_postgres ipAllowListCidrs",
		encode: cidrListValue},
	{writeField: writeField{name: "buildSource name", kind: kindBuildSource, valid: "mono", other: "mono-two", unknown: longName,
		read: func(d map[string]any) string { return nested(d, "name") }},
		alias: "REST PATCH /v1/build-sources/{buildSourceId} name | GQL updateBuildSource name | MCP update_build_source name"},
	// The workspace's billing email (w2/125), a bex extension: the harness
	// workspace is on Pro, the lowest plan that sets its own.
	{writeField: writeField{name: "workspace billing email", kind: kindWorkspaceBilling, valid: "alpha@example.com", other: "beta@example.com", unknown: "not-an-email", required: true,
		read: func(d map[string]any) string { return nested(d, "email") }},
		alias: "REST PUT /v1/workspaces/{workspaceId}/billing/email email | GQL setWorkspaceBillingEmail email | MCP update_billing_email email"},
	// The workspace's billing info (w2/125), a bex extension: a PUT that replaces
	// the company name, address and tax ID together, so an omitted one is cleared
	// and the harness workspace starts with none.
	{writeField: writeField{name: "workspace billing companyName", kind: kindWorkspaceBillingInfo, valid: "Acme Inc", other: "Acme Ltd", unknown: longName, accepts: []string{"empty"},
		read: func(d map[string]any) string { return nested(d, "companyName") }},
		alias: "REST PUT /v1/workspaces/{workspaceId}/billing/info companyName | GQL setWorkspaceBillingInfo companyName | MCP update_billing_info companyName"},
	{writeField: writeField{name: "workspace billing address", kind: kindWorkspaceBillingInfo, valid: "US", other: "GB", unknown: "usa", accepts: []string{"null"},
		read: func(d map[string]any) string { return nested(d, "address", "country") }},
		alias:  "REST PUT /v1/workspaces/{workspaceId}/billing/info address | GQL setWorkspaceBillingInfo address | MCP update_billing_info address",
		encode: billingAddressValue},
	{writeField: writeField{name: "workspace billing taxId", kind: kindWorkspaceBillingInfo, valid: "eu_vat", other: "gb_vat", unknown: "bogus_tax", accepts: []string{"null"},
		read: func(d map[string]any) string { return nested(d, "taxId", "type") }},
		alias:  "REST PUT /v1/workspaces/{workspaceId}/billing/info taxId | GQL setWorkspaceBillingInfo taxId | MCP update_billing_info taxId",
		encode: billingTaxIDValue},
	// sandbox groups: concurrencyLimit is required by Render's schema.
	{writeField: writeField{name: "sandboxGroup concurrencyLimit", kind: kindSandboxGroup, valid: "5", other: "7", unknown: "0", required: true,
		read: func(d map[string]any) string {
			if n, ok := d["concurrencyLimit"].(float64); ok {
				return fmt.Sprint(int(n))
			}
			return ""
		}},
		alias: "REST PATCH /v1/sandbox-groups/{sandboxGroupId} concurrencyLimit | GQL updateSandboxGroup concurrencyLimit | MCP update_sandbox_group concurrencyLimit"},
	// sandbox group credentials: the value is a stored secret.
	{writeField: writeField{name: "sandboxCredential domain", kind: kindSandboxCredential, valid: "api.example.org", other: "api.example.net", unknown: "127.0.0.1",
		noReadBack: "moving a credential to another domain without its value takes the export class the harness caller lacks (sandbox/credentials.go UpdateGroupCredential)",
		read:       func(d map[string]any) string { return nested(d, "domain") }},
		alias: "REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} domain | GQL updateSandboxGroupCredential input.domain | MCP update_sandbox_group_credential domain"},
	{writeField: writeField{name: "sandboxCredential enabled", kind: kindSandboxCredential, valid: "disabled", other: "enabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "enabled") }},
		alias: "REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} enabled | GQL updateSandboxGroupCredential input.enabled | MCP update_sandbox_group_credential enabled"},
	{writeField: writeField{name: "sandboxCredential value", kind: kindSandboxCredential, valid: "rotated-one", other: "rotated-two", unknown: longName,
		accepts:    []string{"unknown value", "empty"},
		noReadBack: "the value is stored and never returned by any surface",
		read:       func(d map[string]any) string { return nested(d, "value") }},
		alias: "REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId} value | GQL updateSandboxGroupCredential input.value | MCP update_sandbox_group_credential value"},
	// custom domains: adding one is the only write that names a domain, so the
	// refusal and omission cases run and the service is read back; the domain
	// list is an array the harness does not read.
	{writeField: writeField{name: "customDomain name", kind: kindCustomDomain, valid: "www.example.com", other: "app.example.com", unknown: "not a domain", required: true,
		noReadBack: "the domain list is an array the harness's object read cannot compare",
		read:       func(d map[string]any) string { return "" }},
		alias: "REST POST /v1/services/{id}/custom-domains name | GQL addCustomDomain name | MCP add_custom_domain name"},
}

// declaredFields is every field the schemas declare for a surface's operation:
// REST body properties, MCP arguments, GraphQL arguments (an input object's own
// fields in place of the argument).
func (ws *writeSchemas) declaredFields(g genSurface) []string {
	var out []string
	switch g.surface {
	case "REST":
		for name := range ws.rest[restKey(g.op)] {
			out = append(out, name)
		}
	case "MCP":
		for name := range ws.mcp[g.op] {
			out = append(out, name)
		}
	default:
		f := ws.gql.MutationType().Fields()[g.op]
		for _, a := range f.Args {
			if input, ok := graphql.GetNamed(a.Type).(*graphql.InputObject); ok && g.sub != "" && a.Name() == g.field {
				for name := range input.Fields() {
					out = append(out, a.Name()+"."+name)
				}
				continue
			}
			out = append(out, a.Name())
		}
	}
	slices.Sort(out)
	return out
}

// TestGeneratedRowsCoverEveryDeclaredField is what makes a new field covered the
// day it is declared: every field a surface declares for an operation the alias
// table drives is either a row's field, an identifier of the resource, or named
// in writeFieldsNotDriven with the reason; an entry that is now driven or no
// longer declared fails, so the list only shrinks.
func TestGeneratedRowsCoverEveryDeclaredField(t *testing.T) {
	ws := loadWriteSchemas(t)
	driven := map[string]bool{}
	surfaces := map[string]genSurface{}
	scopeNames := map[string]map[string]bool{}
	for _, row := range genRows {
		for _, g := range parseAlias(row.alias) {
			field := g.field
			if g.sub != "" {
				field += "." + g.sub
			}
			driven[g.opName()+" "+field] = true
			surfaces[g.opName()] = g
			if scopeNames[g.opName()] == nil {
				scopeNames[g.opName()] = map[string]bool{}
			}
			for _, name := range genResources[row.kind].names {
				scopeNames[g.opName()][name] = true
			}
		}
	}
	seen := map[string]bool{}
	for op, g := range surfaces {
		for _, field := range ws.declaredFields(g) {
			key := op + " " + field
			seen[key] = true
			if driven[key] || scopeNames[op][field] || writeModifierArgs[field] {
				if _, listed := writeFieldsNotDriven[key]; listed {
					t.Errorf("writeFieldsNotDriven[%q] is now driven or an identifier: remove it", key)
				}
				continue
			}
			if _, listed := writeFieldsNotDriven[key]; !listed {
				t.Errorf("%s declares %s, which no alias row drives: add a row to genRows, or name it in writeFieldsNotDriven with the reason", op, field)
			}
		}
	}
	for key := range writeFieldsNotDriven {
		if !seen[key] {
			t.Errorf("writeFieldsNotDriven[%q] names a field its operation no longer declares: remove it", key)
		}
	}
}

// TestRegistryCredentialPatchRegistryIsAnEchoOfTheStoredHost holds the one
// REST-only field of registry credential updates (w2/124): Render sends
// `registry` with the update, so bex takes it, but a credential's host never
// changes, so it must name the stored host's registry; GraphQL and MCP have no
// such argument (Render's MCP has none either).
func TestRegistryCredentialPatchRegistryIsAnEchoOfTheStoredHost(t *testing.T) {
	c := newContractHarness(t)
	path := "/v1/registrycredentials/" + c.fixtureID(kindRegistryCredential)
	for _, tc := range []struct {
		registry string
		refused  bool
	}{{"GITHUB", false}, {"DOCKER", true}, {"NOPE", true}} {
		got := c.rest("PATCH", path, map[string]any{"registry": tc.registry, "name": "echo"})
		if got.refused != tc.refused {
			t.Errorf("PATCH registry %q refused = %v, want %v", tc.registry, got.refused, tc.refused)
		}
	}
	if got := c.rest("PATCH", path, map[string]any{"registry": nil}); !got.refused {
		t.Error("PATCH registry null was accepted")
	}
}
