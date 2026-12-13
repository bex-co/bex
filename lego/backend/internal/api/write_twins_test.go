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
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w2/m1040: the write-side twin of the list-filter census. A write field is
// sent omitted, "", null, an unknown enum value and beside an unknown sibling
// on every surface that has it, and the surfaces must agree on accept or
// refuse; a refusal leaves the stored service byte-identical, an omission
// leaves the field alone, and a valid value written on one surface reads back
// the same on the others.

// resourceKind names a fixture resource of the contract harness and how every
// surface reads it back.
type resourceKind int

const (
	kindService resourceKind = iota
	kindKeyValue
	kindPostgres
	kindEnvGroup
	kindProject
	kindEnvironment
	kindWebhook
	kindDisk
)

// restPath is the resource's GET route; mcpGet and mcpIDArg are the tool that
// reads it.
func (c *contractHarness) restPath(k resourceKind) string {
	switch k {
	case kindEnvGroup:
		return "/v1/env-groups/" + c.envGroup()
	case kindProject, kindEnvironment, kindWebhook, kindDisk:
		return storeSpecs[k].rest + c.fixtureIDs[k]
	case kindKeyValue:
		return kvSpec.rest + kvSpec.id
	case kindPostgres:
		return pgSpec.rest + pgSpec.id
	}
	return "/v1/services/web"
}

func (c *contractHarness) mcpGet(k resourceKind) (tool string, args map[string]any) {
	switch k {
	case kindEnvGroup:
		return "get_env_group", map[string]any{"id": c.envGroup()}
	case kindWebhook:
		return "", nil
	case kindProject, kindEnvironment, kindDisk:
		return storeSpecs[k].get, map[string]any{storeSpecs[k].idArg: c.fixtureIDs[k]}
	case kindKeyValue:
		return "get_key_value", map[string]any{"keyValueId": kvSpec.id}
	case kindPostgres:
		return "get_postgres", map[string]any{"postgresId": pgSpec.id}
	}
	return "get_service", map[string]any{"serviceId": "web"}
}

// writeInput is one input shape sent to a field.
type writeInput struct {
	name string
	// set says whether the field is sent at all; value is what it carries
	// (nil is JSON null).
	set   bool
	value any
	// sibling adds an argument no surface declares.
	sibling bool
	// refused is what Render's schema (or bex's documented rule) decides.
	refused bool
}

func writeInputs(unknown string) []writeInput {
	return []writeInput{
		{name: "omitted", refused: false},
		{name: "empty", set: true, value: "", refused: true},
		{name: "null", set: true, value: nil, refused: true},
		{name: "unknown value", set: true, value: unknown, refused: true},
		{name: "unknown sibling", set: true, value: "VALID", sibling: true, refused: true},
	}
}

// writeSurface sends one input to one surface of a field; applicable is false
// when the surface cannot take the input (a mutation whose only argument is
// the field has no omitted shape).
type writeSurface struct {
	name string
	// ops are the live operations the surface is, as the scope matrix names
	// them, so the guard knows which writes the census drives.
	ops  []string
	send func(c *contractHarness, in writeInput, valid string) (outcome contractOutcome, applicable bool)
}

// writeField is one twin: a stored setting and the surfaces that write it.
type writeField struct {
	name string
	// valid, other are two distinct valid values for the round trip; unknown
	// is a value outside the field's enum.
	valid, other, unknown string
	surfaces              []writeSurface
	// read extracts the stored value from the resource's GET body.
	read func(doc map[string]any) string
	// kind is the resource the field belongs to; the zero value is the
	// service fixture.
	kind resourceKind
	// accepts names the inputs Render takes for this field although the enum
	// default refuses them (an empty path clears a path).
	accepts []string
	// noReadBack, when set, says why a valid value cannot be written on the
	// harness fixture, so the round trip skips the field; the refusal and
	// omission cases still run.
	noReadBack string
	// required marks a field Render's schema requires: an omitted field is
	// then a refusal on every surface.
	required bool
}

func nested(doc map[string]any, path ...string) string {
	var cur any = doc
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = m[p]
	}
	s, _ := cur.(string)
	return s
}

// pick is the value a surface sends for an input: VALID stands for the
// field's valid value.
func pick(in writeInput, valid string) any {
	if s, ok := in.value.(string); ok && s == "VALID" {
		return valid
	}
	return in.value
}

func restService(body map[string]any) func(c *contractHarness) contractOutcome {
	return func(c *contractHarness) contractOutcome { return c.rest("PATCH", "/v1/services/web", body) }
}

// gqlMutation is a one-argument service mutation: field(id:"web", arg:$v).
func gqlMutation(field, arg, varType string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		if !in.set {
			return contractOutcome{}, false
		}
		extra := ""
		if in.sibling {
			extra = `, bogusField: "x"`
		}
		return c.gql(fmt.Sprintf(`mutation($v: %s) { %s(id:"web", %s:$v%s) { id } }`, varType, field, arg, extra),
			map[string]any{"v": pick(in, valid)}), true
	}
}

// fillerField is a setting an omitting update writes instead, so the request
// is not empty: any field but the one under test.
func fillerField(field string) (name string, value any) {
	if field == "healthCheckPath" {
		return "autoDeployTrigger", "off"
	}
	return "healthCheckPath", "/up"
}

func mcpUpdateService(arg string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		args := map[string]any{"serviceId": "web"}
		if in.set {
			args[arg] = pick(in, valid)
		} else {
			// An update that sets another field and omits this one.
			k, v := fillerField(arg)
			args[k] = v
		}
		if in.sibling {
			args["bogusField"] = "x"
		}
		return c.tool("update_service", args), true
	}
}

func restPatch(path ...string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		body := map[string]any{}
		leaf := map[string]any{}
		if in.set {
			leaf[path[len(path)-1]] = pick(in, valid)
		} else {
			k, v := fillerField(path[len(path)-1])
			if k == "autoDeployTrigger" {
				body[k] = v
			} else {
				leaf[k] = v
				body["serviceDetails"] = leaf
			}
			leaf = nil
		}
		if leaf != nil {
			cur := body
			for _, p := range path[:len(path)-1] {
				next := map[string]any{}
				cur[p] = next
				cur = next
			}
			maps.Copy(cur, leaf)
		}
		if in.sibling {
			body["bogusField"] = "x"
		}
		return restService(body)(c), true
	}
}

// restOverride patches a top-level field of the per-service notification
// override route, which takes no other setting; an omitted field is an empty
// body, and the route then reads the override back.
func restOverride(field string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		body := map[string]any{}
		if in.set {
			body[field] = pick(in, valid)
		}
		if in.sibling {
			body["bogusField"] = "x"
		}
		return c.rest("PATCH", "/v1/notification-settings/overrides/services/web", body), true
	}
}

// objectValued wraps a sender for a field whose wire value is an object or a
// list: VALID and the unknown value are encoded by conv, and the empty,
// null and sibling shapes pass through as they are.
func objectValued(unknown string, conv func(v string) any, send func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool)) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		if s, ok := in.value.(string); ok && s != "" {
			if s == "VALID" {
				s = valid
			}
			in.value = conv(s)
			return send(c, in, valid)
		}
		return send(c, in, valid)
	}
}

func nestedAny(doc map[string]any, path ...string) any {
	var cur any = doc
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}

// maintenanceValue encodes "enabled", "disabled" and an unknown word as
// Render's maintenanceMode object: an unknown word is a wrong-typed enabled.
func maintenanceValue(v string) any {
	switch v {
	case "enabled":
		return map[string]any{"enabled": true, "uri": "https://example.com/maintenance"}
	case "disabled":
		return map[string]any{"enabled": false, "uri": "https://example.com/maintenance"}
	}
	return map[string]any{"enabled": v, "uri": "https://example.com/maintenance"}
}

// boolValue encodes "enabled" and "disabled" as a JSON boolean and any other
// word as that word, a wrong-typed boolean.
func boolValue(v string) any {
	switch v {
	case "enabled":
		return true
	case "disabled":
		return false
	}
	return v
}

// allowListValue encodes a CIDR as a one-entry allowlist.
func allowListValue(v string) any {
	return []any{map[string]any{"cidrBlock": v, "description": "census"}}
}

// intValue encodes a decimal word as a JSON integer and any other word as
// that word, a wrong-typed integer.
func intValue(v string) any {
	if n, err := strconv.Atoi(v); err == nil {
		return n
	}
	return v
}

// boolRead reads a boolean setting back as "enabled" or "disabled".
func boolRead(d map[string]any, field string) string {
	if on, _ := d[field].(bool); on {
		return "enabled"
	}
	return "disabled"
}

// firstCIDR is the first entry's cidrBlock of an ipAllowList value.
func firstCIDR(list any) string {
	l, _ := list.([]any)
	if len(l) == 0 {
		return ""
	}
	e, _ := l[0].(map[string]any)
	s, _ := e["cidrBlock"].(string)
	return s
}

// envGroup is the id of the harness's one environment group, created on first
// use.
func (c *contractHarness) envGroup() string {
	c.t.Helper()
	if c.groupID == "" {
		rec := do(c.t, c.h, "POST", "/v1/env-groups", testToken, `{"name":"grp","ownerId":"tea-cli","envVars":[{"key":"A","value":"1"}]}`)
		var g struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &g); err != nil || rec.Code != http.StatusCreated {
			c.t.Fatalf("create env group = %d %s", rec.Code, rec.Body)
		}
		c.groupID = g.ID
	}
	return c.groupID
}

type groupSurface int

const (
	groupREST groupSurface = iota
	groupGQL
	groupMCP
)

// groupRename sends a rename of the harness's env group: its name is the one
// field every surface takes, so an omitted name is an empty request.
func groupRename(surface groupSurface) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		id := c.envGroup()
		switch surface {
		case groupGQL:
			if !in.set {
				return contractOutcome{}, false
			}
			extra := ""
			if in.sibling {
				extra = `, bogusField: "x"`
			}
			return c.gql(fmt.Sprintf(`mutation($v: String!) { renameEnvGroup(id:%q, name:$v%s) { id } }`, id, extra),
				map[string]any{"v": pick(in, valid)}), true
		default:
			body := map[string]any{}
			if in.set {
				body["name"] = pick(in, valid)
			}
			if in.sibling {
				body["bogusField"] = "x"
			}
			if surface == groupREST {
				return c.rest("PATCH", "/v1/env-groups/"+id, body), true
			}
			body["id"] = id
			return c.tool("rename_env_group", body), true
		}
	}
}

// mustDoc is the resource's REST body, for a resource MCP has no get tool for.
func (c *contractHarness) mustDoc(k resourceKind) map[string]any {
	_, doc := c.resource(k)
	return doc
}

// storeSpec is how the senders reach a resource the control-plane stores back:
// its REST route, the MCP tool that reads it and updates it, and the name each
// surface gives its id. A webhook endpoint has no MCP get tool.
type storeSpec struct {
	rest, get, update, idArg string
}

var storeSpecs = map[resourceKind]storeSpec{
	kindProject:     {rest: "/v1/projects/", get: "get_project", update: "update_project", idArg: "id"},
	kindEnvironment: {rest: "/v1/environments/", get: "get_environment", update: "update_environment", idArg: "id"},
	kindWebhook:     {rest: "/v1/webhooks/", update: "update_webhook_endpoint", idArg: "id"},
	kindDisk:        {rest: "/v1/disks/", get: "get_disk", update: "update_disk", idArg: "diskId"},
}

// storeREST patches one field of a stored resource; an omitted field is an
// empty body, every field of these updates being optional.
func storeREST(k resourceKind, field string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		body := map[string]any{}
		if in.set {
			body[field] = pick(in, valid)
		}
		if in.sibling {
			body["bogusField"] = "x"
		}
		return c.rest("PATCH", storeSpecs[k].rest+c.fixtureIDs[k], body), true
	}
}

// storeMCP is storeREST for the resource's update tool.
func storeMCP(k resourceKind, field string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		spec := storeSpecs[k]
		args := map[string]any{spec.idArg: c.fixtureIDs[k]}
		if in.set {
			args[field] = pick(in, valid)
		}
		if in.sibling {
			args["bogusField"] = "x"
		}
		return c.tool(spec.update, args), true
	}
}

// storeGQL is a mutation of a stored resource taking its id and the field;
// optional says the field may be left out (a partial update), so an omitted
// input sends the id alone.
func storeGQL(k resourceKind, mutation, arg, varType string, optional bool) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		extra := ""
		if in.sibling {
			extra = `, bogusField: "x"`
		}
		id := c.fixtureIDs[k]
		if !in.set {
			if !optional {
				return contractOutcome{}, false
			}
			return c.gql(fmt.Sprintf(`mutation { %s(id:%q%s) { id } }`, mutation, id, extra), nil), true
		}
		return c.gql(fmt.Sprintf(`mutation($v: %s) { %s(id:%q, %s:$v%s) { id } }`, varType, mutation, id, arg, extra),
			map[string]any{"v": pick(in, valid)}), true
	}
}

// resSpec is how the senders reach a Key Value store or a Postgres database
// of the harness: its route, its update tool and the setting an update that
// omits the field under test writes instead, so the request is not empty.
type resSpec struct {
	rest, tool, idArg, id string
	filler                func(field string) (string, any)
}

var (
	kvSpec = resSpec{rest: "/v1/key-value/", tool: "update_key_value", idArg: "keyValueId", id: contractKeyValueID,
		filler: func(field string) (string, any) {
			if field == "name" {
				return "maxmemoryPolicy", "allkeys_lru"
			}
			return "name", "cache"
		}}
	pgSpec = resSpec{rest: "/v1/postgres/", tool: "update_postgres", idArg: "postgresId", id: contractPostgresID,
		filler: func(field string) (string, any) {
			if field == "name" {
				return "connectionPool", "none"
			}
			return "name", "orders"
		}}
)

func (r resSpec) patch(field string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		body := map[string]any{}
		if in.set {
			body[field] = pick(in, valid)
		} else {
			k, v := r.filler(field)
			body[k] = v
		}
		if in.sibling {
			body["bogusField"] = "x"
		}
		return c.rest("PATCH", r.rest+r.id, body), true
	}
}

func (r resSpec) gql(field, arg, varType string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		if !in.set {
			return contractOutcome{}, false
		}
		extra := ""
		if in.sibling {
			extra = `, bogusField: "x"`
		}
		return c.gql(fmt.Sprintf(`mutation($v: %s) { %s(id:%q, %s:$v%s) { id } }`, varType, field, r.id, arg, extra),
			map[string]any{"v": pick(in, valid)}), true
	}
}

func (r resSpec) mcp(arg string) func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
	return func(c *contractHarness, in writeInput, valid string) (contractOutcome, bool) {
		args := map[string]any{r.idArg: r.id}
		if in.set {
			args[arg] = pick(in, valid)
		} else {
			k, v := r.filler(arg)
			args[k] = v
		}
		if in.sibling {
			args["bogusField"] = "x"
		}
		return c.tool(r.tool, args), true
	}
}

var writeFields = []writeField{
	{name: "keyValue plan", kind: kindKeyValue, valid: "standard", other: "pro", unknown: "bogus_plan",
		read: func(d map[string]any) string { return nested(d, "plan") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/key-value/{id}", ops: []string{"REST PATCH /v1/key-value/{id}"}, send: kvSpec.patch("plan")},
			{name: "GraphQL updateKeyValuePlan", ops: []string{"GQL Mutation.updateKeyValuePlan"}, send: kvSpec.gql("updateKeyValuePlan", "plan", "String!")},
			{name: "MCP update_key_value", ops: []string{"MCP update_key_value"}, send: kvSpec.mcp("plan")},
		}},
	{name: "keyValue maxmemoryPolicy", kind: kindKeyValue, valid: "allkeys_lru", other: "noeviction", unknown: "bogus_policy",
		read: func(d map[string]any) string { return nested(d, "options", "maxmemoryPolicy") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/key-value/{id}", ops: []string{"REST PATCH /v1/key-value/{id}"}, send: kvSpec.patch("maxmemoryPolicy")},
			{name: "GraphQL setKeyValueMaxmemoryPolicy", ops: []string{"GQL Mutation.setKeyValueMaxmemoryPolicy"}, send: kvSpec.gql("setKeyValueMaxmemoryPolicy", "maxmemoryPolicy", "String!")},
			{name: "MCP update_key_value", ops: []string{"MCP update_key_value"}, send: kvSpec.mcp("maxmemoryPolicy")},
		}},
	{name: "keyValue public", kind: kindKeyValue, valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string {
			if on, _ := d["public"].(bool); on {
				return "enabled"
			}
			return "disabled"
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/key-value/{id}", ops: []string{"REST PATCH /v1/key-value/{id}"}, send: objectValued("bogus_flag", boolValue, kvSpec.patch("public"))},
			{name: "GraphQL setKeyValuePublic", ops: []string{"GQL Mutation.setKeyValuePublic"}, send: objectValued("bogus_flag", boolValue, kvSpec.gql("setKeyValuePublic", "public", "Boolean!"))},
			{name: "MCP update_key_value", ops: []string{"MCP update_key_value"}, send: objectValued("bogus_flag", boolValue, kvSpec.mcp("public"))},
		}},
	{name: "keyValue ipAllowList", kind: kindKeyValue, valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string {
			l, _ := d["ipAllowList"].([]any)
			if len(l) == 0 {
				return ""
			}
			e, _ := l[0].(map[string]any)
			s, _ := e["cidrBlock"].(string)
			return s
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/key-value/{id}", ops: []string{"REST PATCH /v1/key-value/{id}"}, send: objectValued("not-a-cidr", allowListValue, kvSpec.patch("ipAllowList"))},
			{name: "GraphQL setKeyValueIpAllowList", ops: []string{"GQL Mutation.setKeyValueIpAllowList"}, send: objectValued("not-a-cidr", allowListValue, kvSpec.gql("setKeyValueIpAllowList", "entries", "[IPAllowListEntryInput!]"))},
			{name: "MCP update_key_value", ops: []string{"MCP update_key_value"}, send: objectValued("not-a-cidr", allowListValue, kvSpec.mcp("ipAllowList"))},
		}},
	{name: "postgres plan", kind: kindPostgres, valid: "basic_1gb", other: "pro_4gb", unknown: "bogus_plan",
		read: func(d map[string]any) string { return nested(d, "plan") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: pgSpec.patch("plan")},
			{name: "GraphQL updateDatabasePlan", ops: []string{"GQL Mutation.updateDatabasePlan"}, send: pgSpec.gql("updateDatabasePlan", "plan", "String!")},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: pgSpec.mcp("plan")},
		}},
	{name: "postgres connectionPool", kind: kindPostgres, valid: "pgbouncer", other: "none", unknown: "bogus_pool",
		read: func(d map[string]any) string { return nested(d, "connectionPool") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: pgSpec.patch("connectionPool")},
			{name: "GraphQL updateDatabaseConnectionPool", ops: []string{"GQL Mutation.updateDatabaseConnectionPool"}, send: pgSpec.gql("updateDatabaseConnectionPool", "connectionPool", "String!")},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: pgSpec.mcp("connectionPool")},
		}},
	{name: "postgres name", kind: kindPostgres, valid: "billing", other: "ledger", unknown: strings.Repeat("x", 300),
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: pgSpec.patch("name")},
			{name: "GraphQL renameDatabase", ops: []string{"GQL Mutation.renameDatabase"}, send: pgSpec.gql("renameDatabase", "name", "String!")},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: pgSpec.mcp("name")},
		}},
	{name: "postgres version", kind: kindPostgres, valid: "18", other: "18", unknown: "bogus_version",
		noReadBack: "an upgrade of a durable plan needs a completed physical backup, which the fake cluster has none of",
		read:       func(d map[string]any) string { return nested(d, "version") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: pgSpec.patch("version")},
			{name: "GraphQL updateDatabaseVersion", ops: []string{"GQL Mutation.updateDatabaseVersion"}, send: pgSpec.gql("updateDatabaseVersion", "version", "String!")},
			{name: "GraphQL upgradeDatabase", ops: []string{"GQL Mutation.upgradeDatabase"}, send: pgSpec.gql("upgradeDatabase", "newVersion", "String!")},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: pgSpec.mcp("version")},
		}},
	{name: "postgres diskSizeGB", kind: kindPostgres, valid: "10", other: "15", unknown: "7",
		read: func(d map[string]any) string {
			if n, ok := d["diskSizeGB"].(float64); ok {
				return fmt.Sprint(int(n))
			}
			return ""
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: objectValued("7", intValue, pgSpec.patch("diskSizeGB"))},
			{name: "GraphQL updateDatabaseDiskSize", ops: []string{"GQL Mutation.updateDatabaseDiskSize"}, send: objectValued("7", intValue, pgSpec.gql("updateDatabaseDiskSize", "diskSizeGB", "Int!"))},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: objectValued("7", intValue, pgSpec.mcp("diskSizeGB"))},
		}},
	{name: "postgres enableDiskAutoscaling", kind: kindPostgres, valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "diskAutoscalingEnabled") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: objectValued("bogus_flag", boolValue, pgSpec.patch("enableDiskAutoscaling"))},
			{name: "GraphQL updateDatabaseDiskAutoscaling", ops: []string{"GQL Mutation.updateDatabaseDiskAutoscaling"}, send: objectValued("bogus_flag", boolValue, pgSpec.gql("updateDatabaseDiskAutoscaling", "enabled", "Boolean!"))},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: objectValued("bogus_flag", boolValue, pgSpec.mcp("enableDiskAutoscaling"))},
		}},
	{name: "postgres public", kind: kindPostgres, valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "public") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: objectValued("bogus_flag", boolValue, pgSpec.patch("public"))},
			{name: "GraphQL setDatabasePublic", ops: []string{"GQL Mutation.setDatabasePublic"}, send: objectValued("bogus_flag", boolValue, pgSpec.gql("setDatabasePublic", "public", "Boolean!"))},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: objectValued("bogus_flag", boolValue, pgSpec.mcp("public"))},
		}},
	{name: "postgres passwordEncryption", kind: kindPostgres, valid: "scram-sha-256", other: "scram-sha-256", unknown: "bogus_encryption",
		read: func(d map[string]any) string { return nested(d, "passwordEncryption") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: pgSpec.patch("passwordEncryption")},
			{name: "GraphQL updateDatabasePasswordEncryption", ops: []string{"GQL Mutation.updateDatabasePasswordEncryption"}, send: pgSpec.gql("updateDatabasePasswordEncryption", "passwordEncryption", "String!")},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: pgSpec.mcp("passwordEncryption")},
		}},
	{name: "postgres ipAllowList", kind: kindPostgres, valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string { return firstCIDR(d["ipAllowList"]) },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/postgres/{id}", ops: []string{"REST PATCH /v1/postgres/{id}"}, send: objectValued("not-a-cidr", allowListValue, pgSpec.patch("ipAllowList"))},
			{name: "GraphQL setDatabaseIpAllowList", ops: []string{"GQL Mutation.setDatabaseIpAllowList"}, send: objectValued("not-a-cidr", allowListValue, pgSpec.gql("setDatabaseIpAllowList", "entries", "[IPAllowListEntryInput!]"))},
			{name: "MCP update_postgres", ops: []string{"MCP update_postgres"}, send: objectValued("not-a-cidr", allowListValue, pgSpec.mcp("ipAllowList"))},
		}},
	{name: "envGroup name", kind: kindEnvGroup, valid: "shared", other: "shared-two", unknown: strings.Repeat("x", 300), required: true,
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/env-groups/{id}", ops: []string{"REST PATCH /v1/env-groups/{id}"}, send: groupRename(groupREST)},
			{name: "GraphQL renameEnvGroup", ops: []string{"GQL Mutation.renameEnvGroup"}, send: groupRename(groupGQL)},
			{name: "MCP rename_env_group", ops: []string{"MCP rename_env_group"}, send: groupRename(groupMCP)},
		}},
	{name: "project name", kind: kindProject, valid: "beta", other: "gamma", unknown: strings.Repeat("x", 300),
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/projects/{id}", ops: []string{"REST PATCH /v1/projects/{id}"}, send: storeREST(kindProject, "name")},
			{name: "GraphQL renameProject", ops: []string{"GQL Mutation.renameProject"}, send: storeGQL(kindProject, "renameProject", "name", "String!", false)},
			{name: "MCP update_project", ops: []string{"MCP update_project"}, send: storeMCP(kindProject, "name")},
		}},
	{name: "environment name", kind: kindEnvironment, valid: "staging", other: "qa", unknown: strings.Repeat("x", 300),
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/environments/{id}", ops: []string{"REST PATCH /v1/environments/{id}"}, send: storeREST(kindEnvironment, "name")},
			{name: "GraphQL renameEnvironment", ops: []string{"GQL Mutation.renameEnvironment"}, send: storeGQL(kindEnvironment, "renameEnvironment", "name", "String!", false)},
			{name: "GraphQL updateEnvironment", ops: []string{"GQL Mutation.updateEnvironment"}, send: storeGQL(kindEnvironment, "updateEnvironment", "name", "String", true)},
			{name: "MCP update_environment", ops: []string{"MCP update_environment"}, send: storeMCP(kindEnvironment, "name")},
		}},
	{name: "webhook name", kind: kindWebhook, valid: "primary", other: "secondary", unknown: strings.Repeat("x", 300),
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/webhooks/{id}", ops: []string{"REST PATCH /v1/webhooks/{id}"}, send: storeREST(kindWebhook, "name")},
			{name: "GraphQL updateWebhookEndpoint", ops: []string{"GQL Mutation.updateWebhookEndpoint"}, send: storeGQL(kindWebhook, "updateWebhookEndpoint", "name", "String", true)},
			{name: "MCP update_webhook_endpoint", ops: []string{"MCP update_webhook_endpoint"}, send: storeMCP(kindWebhook, "name")},
		}},
	{name: "webhook url", kind: kindWebhook, valid: "https://example.com/a", other: "https://example.com/b", unknown: "not a url",
		noReadBack: "repointing a webhook takes the credential class the harness caller lacks (webhooks/service.go mayManageWorkspace)",
		read:       func(d map[string]any) string { return nested(d, "url") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/webhooks/{id}", ops: []string{"REST PATCH /v1/webhooks/{id}"}, send: storeREST(kindWebhook, "url")},
			{name: "GraphQL updateWebhookEndpoint", ops: []string{"GQL Mutation.updateWebhookEndpoint"}, send: storeGQL(kindWebhook, "updateWebhookEndpoint", "url", "String", true)},
			{name: "MCP update_webhook_endpoint", ops: []string{"MCP update_webhook_endpoint"}, send: storeMCP(kindWebhook, "url")},
		}},
	{name: "webhook enabled", kind: kindWebhook, valid: "disabled", other: "enabled", unknown: "bogus_flag",
		read: func(d map[string]any) string { return boolRead(d, "enabled") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/webhooks/{id}", ops: []string{"REST PATCH /v1/webhooks/{id}"}, send: objectValued("bogus_flag", boolValue, storeREST(kindWebhook, "enabled"))},
			{name: "GraphQL updateWebhookEndpoint", ops: []string{"GQL Mutation.updateWebhookEndpoint"}, send: objectValued("bogus_flag", boolValue, storeGQL(kindWebhook, "updateWebhookEndpoint", "enabled", "Boolean", true))},
			{name: "GraphQL setWebhookEndpointEnabled", ops: []string{"GQL Mutation.setWebhookEndpointEnabled"}, send: objectValued("bogus_flag", boolValue, storeGQL(kindWebhook, "setWebhookEndpointEnabled", "enabled", "Boolean!", false))},
			{name: "MCP update_webhook_endpoint", ops: []string{"MCP update_webhook_endpoint"}, send: objectValued("bogus_flag", boolValue, storeMCP(kindWebhook, "enabled"))},
		}},
	{name: "disk name", kind: kindDisk, valid: "files", other: "media", unknown: strings.Repeat("x", 300),
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/disks/{diskId}", ops: []string{"REST PATCH /v1/disks/{diskId}"}, send: storeREST(kindDisk, "name")},
			{name: "GraphQL updateDisk", ops: []string{"GQL Mutation.updateDisk"}, send: storeGQL(kindDisk, "updateDisk", "name", "String", true)},
			{name: "MCP update_disk", ops: []string{"MCP update_disk"}, send: storeMCP(kindDisk, "name")},
		}},
	{name: "disk mountPath", kind: kindDisk, valid: "/files", other: "/media", unknown: "relative/path",
		read: func(d map[string]any) string { return nested(d, "mountPath") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/disks/{diskId}", ops: []string{"REST PATCH /v1/disks/{diskId}"}, send: storeREST(kindDisk, "mountPath")},
			{name: "GraphQL updateDisk", ops: []string{"GQL Mutation.updateDisk"}, send: storeGQL(kindDisk, "updateDisk", "mountPath", "String", true)},
			{name: "MCP update_disk", ops: []string{"MCP update_disk"}, send: storeMCP(kindDisk, "mountPath")},
		}},
	{name: "disk sizeGB", kind: kindDisk, valid: "5", other: "10", unknown: "0",
		read: func(d map[string]any) string {
			if n, ok := d["sizeGB"].(float64); ok {
				return fmt.Sprint(int(n))
			}
			return ""
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/disks/{diskId}", ops: []string{"REST PATCH /v1/disks/{diskId}"}, send: objectValued("0", intValue, storeREST(kindDisk, "sizeGB"))},
			{name: "GraphQL updateDisk", ops: []string{"GQL Mutation.updateDisk"}, send: objectValued("0", intValue, storeGQL(kindDisk, "updateDisk", "sizeGB", "Int", true))},
			{name: "MCP update_disk", ops: []string{"MCP update_disk"}, send: objectValued("0", intValue, storeMCP(kindDisk, "sizeGB"))},
		}},
	{name: "keyValue persistenceMode", kind: kindKeyValue, valid: "snapshot", other: "journal_snapshot", unknown: "bogus_mode",
		read: func(d map[string]any) string { return nested(d, "options", "persistenceMode") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/key-value/{id}", ops: []string{"REST PATCH /v1/key-value/{id}"}, send: kvSpec.patch("persistenceMode")},
			{name: "GraphQL setKeyValuePersistenceMode", ops: []string{"GQL Mutation.setKeyValuePersistenceMode"}, send: kvSpec.gql("setKeyValuePersistenceMode", "persistenceMode", "String!")},
			{name: "MCP update_key_value", ops: []string{"MCP update_key_value"}, send: kvSpec.mcp("persistenceMode")},
		}},
	{name: "plan", valid: "standard", other: "pro", unknown: "bogus_plan",
		read: func(d map[string]any) string { return nested(d, "serviceDetails", "plan") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("serviceDetails", "plan")},
			{name: "GraphQL updateServicePlan", ops: []string{"GQL Mutation.updateServicePlan"}, send: gqlMutation("updateServicePlan", "plan", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("plan")},
		}},
	{name: "notifyOnFail", valid: "ignore", other: "notify", unknown: "bogus_policy",
		read: func(d map[string]any) string { return nested(d, "notifyOnFail") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("notifyOnFail")},
			{name: "GraphQL setNotifyOnFail", ops: []string{"GQL Mutation.setNotifyOnFail"}, send: gqlMutation("setNotifyOnFail", "value", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("notifyOnFail")},
		}},
	{name: "renderSubdomainPolicy", valid: "enabled", other: "enabled", unknown: "bogus_policy",
		read: func(d map[string]any) string { return nested(d, "serviceDetails", "renderSubdomainPolicy") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("renderSubdomainPolicy")},
			{name: "GraphQL setSubdomainPolicy", ops: []string{"GQL Mutation.setSubdomainPolicy"}, send: gqlMutation("setSubdomainPolicy", "policy", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("renderSubdomainPolicy")},
		}},
	{name: "autoDeployTrigger", valid: "off", other: "off", unknown: "bogus_trigger",
		read: func(d map[string]any) string { return nested(d, "autoDeployTrigger") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("autoDeployTrigger")},
			{name: "GraphQL setAutoDeployTrigger", ops: []string{"GQL Mutation.setAutoDeployTrigger"}, send: gqlMutation("setAutoDeployTrigger", "trigger", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("autoDeployTrigger")},
		}},
	{name: "healthCheckPath", valid: "/health", other: "/up", unknown: "no-leading-slash", accepts: []string{"empty"},
		read: func(d map[string]any) string { return nested(d, "serviceDetails", "healthCheckPath") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("serviceDetails", "healthCheckPath")},
			{name: "GraphQL setHealthCheckPath", ops: []string{"GQL Mutation.setHealthCheckPath"}, send: gqlMutation("setHealthCheckPath", "path", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("healthCheckPath")},
		}},
	{name: "displayName", valid: "Shop Web", other: "Shop Web Two", unknown: strings.Repeat("x", 300), accepts: []string{"empty"},
		read: func(d map[string]any) string { return nested(d, "name") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("name")},
			{name: "GraphQL setDisplayName", ops: []string{"GQL Mutation.setDisplayName"}, send: gqlMutation("setDisplayName", "displayName", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("displayName")},
		}},
	{name: "maintenanceMode", valid: "enabled", other: "disabled", unknown: "bogus_flag",
		read: func(d map[string]any) string {
			if on, _ := nestedAny(d, "serviceDetails", "maintenanceMode", "enabled").(bool); on {
				return "enabled"
			}
			return "disabled"
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: objectValued("bogus_flag", maintenanceValue, restPatch("serviceDetails", "maintenanceMode"))},
			{name: "GraphQL setMaintenanceMode", ops: []string{"GQL Mutation.setMaintenanceMode"}, send: objectValued("bogus_flag", maintenanceValue, gqlMutation("setMaintenanceMode", "maintenanceMode", "MaintenanceModeInput!"))},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: objectValued("bogus_flag", maintenanceValue, mcpUpdateService("maintenanceMode"))},
		}},
	{name: "ipAllowList", valid: "10.0.0.0/8", other: "192.168.0.0/16", unknown: "not-a-cidr",
		read: func(d map[string]any) string {
			l, _ := nestedAny(d, "serviceDetails", "ipAllowList").([]any)
			if len(l) == 0 {
				return ""
			}
			e, _ := l[0].(map[string]any)
			s, _ := e["cidrBlock"].(string)
			return s
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: objectValued("not-a-cidr", allowListValue, restPatch("serviceDetails", "ipAllowList"))},
			{name: "GraphQL setServiceIpAllowList", ops: []string{"GQL Mutation.setServiceIpAllowList"}, send: objectValued("not-a-cidr", allowListValue, gqlMutation("setServiceIpAllowList", "entries", "[IPAllowListEntryInput!]"))},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: objectValued("not-a-cidr", allowListValue, mcpUpdateService("ipAllowList"))},
		}},
	{name: "notificationsToSend", valid: "all", other: "none", unknown: "bogus_policy",
		read: func(d map[string]any) string { return nested(d, "notificationsToSend") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/notification-settings/overrides/services/{id}", ops: []string{"REST PATCH /v1/notification-settings/overrides/services/{id}"}, send: restOverride("notificationsToSend")},
			{name: "GraphQL setNotificationsToSend", ops: []string{"GQL Mutation.setNotificationsToSend"}, send: gqlMutation("setNotificationsToSend", "value", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("notificationsToSend")},
		}},
	{name: "previewNotificationsEnabled", valid: "false", other: "default", unknown: "bogus_policy",
		// The service object leaves the field out while it is "default".
		read: func(d map[string]any) string {
			if v := nested(d, "previewNotificationsEnabled"); v != "" {
				return v
			}
			return "default"
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/notification-settings/overrides/services/{id}", ops: []string{"REST PATCH /v1/notification-settings/overrides/services/{id}"}, send: restOverride("previewNotificationsEnabled")},
			{name: "GraphQL setPreviewNotificationsEnabled", ops: []string{"GQL Mutation.setPreviewNotificationsEnabled"}, send: gqlMutation("setPreviewNotificationsEnabled", "value", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("previewNotificationsEnabled")},
		}},
	{name: "cacheProfile", valid: "origin-controlled", other: "origin-controlled-all", unknown: "bogus_profile",
		read: func(d map[string]any) string { return nested(d, "serviceDetails", "cache", "profile") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("serviceDetails", "cache", "profile")},
			{name: "GraphQL setCacheProfile", ops: []string{"GQL Mutation.setCacheProfile"}, send: gqlMutation("setCacheProfile", "profile", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("cacheProfile")},
		}},
}

func (c *contractHarness) resource(k resourceKind) (string, map[string]any) {
	c.t.Helper()
	rec := do(c.t, c.h, "GET", c.restPath(k), testToken, "")
	if rec.Code != http.StatusOK {
		c.t.Fatalf("GET %s = %d %s", c.restPath(k), rec.Code, rec.Body)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		c.t.Fatal(err)
	}
	delete(doc, "updatedAt")
	b, _ := json.Marshal(doc)
	return string(b), doc
}

// writeCensusPending is every case the surfaces still answer differently,
// keyed "<field> | <surface> | <input>", with the inbox note that owns it. A
// key whose case now agrees fails the test, so the list only shrinks.
var writeCensusPending = map[string]string{
	"environment name | REST PATCH /v1/environments/{id} | omitted": writeEmptyEnvOwner,
	"environment name | GraphQL updateEnvironment | omitted":        writeEmptyEnvOwner,
	"webhook name | GraphQL updateWebhookEndpoint | null":           writeNullOwner,
	"webhook url | GraphQL updateWebhookEndpoint | null":            writeNullOwner,
	"webhook enabled | GraphQL updateWebhookEndpoint | null":        writeNullOwner,
	"disk name | GraphQL updateDisk | null":                         writeNullOwner,
	"disk mountPath | GraphQL updateDisk | null":                    writeNullOwner,
	"disk sizeGB | GraphQL updateDisk | null":                       writeNullOwner,
}

// writeEmptyEnvOwner is the note for REST and GraphQL refusing an environment
// update that names no field where update_environment takes it as no change.
const writeEmptyEnvOwner = "w2/122: an empty environment update is a 400 on REST and GraphQL and a no-op on MCP"

// writeNullOwner is the note for GraphQL reading an explicit null of an
// optional mutation argument as an omission: graphql-go drops the key, so a
// resolver cannot tell it from an omitted one, where REST and MCP refuse it.
const writeNullOwner = "w2/122: GraphQL reads a null for an optional mutation argument as an omission"

func TestWriteFieldsMeanTheSameOnEverySurface(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range writeFields {
		for _, in := range writeInputs(f.unknown) {
			t.Run(f.name+" | "+in.name, func(t *testing.T) {
				c := newContractHarness(t)
				for _, s := range f.surfaces {
					key := f.name + " | " + s.name + " | " + in.name
					wholeBefore, docBefore := c.resource(f.kind)
					out, ok := s.send(c, in, f.valid)
					if !ok {
						continue
					}
					wantRefused := in.refused && !slices.Contains(f.accepts, in.name) || f.required && !in.set
					wholeAfter, docAfter := c.resource(f.kind)
					var problem string
					switch {
					case out.refused != wantRefused:
						problem = fmt.Sprintf("refused=%v, want %v (%s)", out.refused, wantRefused, out.detail)
					case out.refused && wholeBefore != wholeAfter:
						problem = "a refusal changed the stored service"
					case !in.set && !f.required && f.read(docBefore) != f.read(docAfter):
						problem = fmt.Sprintf("omission changed %s from %q to %q", f.name, f.read(docBefore), f.read(docAfter))
					}
					if problem != "" {
						seen[key] = true
						if _, owned := writeCensusPending[key]; !owned {
							t.Errorf("%s: %s", key, problem)
						}
					}
				}
			})
		}
	}
	for key, owner := range writeCensusPending {
		if !seen[key] {
			t.Errorf("writeCensusPending[%q] (%s) now agrees: remove it", key, owner)
		}
	}
}

// readSurfaces read the stored field back: REST GET and MCP get_service.
func (c *contractHarness) readMCP(f writeField) string {
	c.t.Helper()
	tool, args := c.mcpGet(f.kind)
	if tool == "" {
		return f.read(c.mustDoc(f.kind))
	}
	res, err := c.mcp.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil || res.IsError {
		c.t.Fatalf("%s: %v %+v", tool, err, res)
	}
	var doc map[string]any
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &doc); err != nil || doc == nil {
		c.t.Fatalf("%s answered %s", tool, b)
	}
	return f.read(doc)
}

// TestWrittenValuesReadBackTheSameOnEverySurface is w2/m1040 t003.
func TestWrittenValuesReadBackTheSameOnEverySurface(t *testing.T) {
	for _, f := range writeFields {
		if f.noReadBack != "" {
			continue
		}
		for _, valid := range []string{f.valid, f.other} {
			for _, s := range f.surfaces {
				t.Run(f.name+" | "+valid+" | "+s.name, func(t *testing.T) {
					c := newContractHarness(t)
					out, _ := s.send(c, writeInput{set: true, value: "VALID"}, valid)
					if out.refused {
						t.Fatalf("refused a valid %s: %s", valid, out.detail)
					}
					_, doc := c.resource(f.kind)
					if got := f.read(doc); got != valid {
						t.Errorf("REST reads %q, want %q", got, valid)
					}
					if got := c.readMCP(f); got != valid {
						t.Errorf("MCP read reads %q, want %q", got, valid)
					}
				})
			}
		}
	}
}

// liveWriteOperations is every operation that can write, as the scope matrix
// names them: each REST route that is not a GET, HEAD or OPTIONS, each GraphQL
// mutation and each MCP tool that does not declare itself read-only.
func liveWriteOperations(t *testing.T) []string {
	t.Helper()
	srv := matrixServer(t)
	set := map[string]bool{}
	for _, pattern := range serveMuxPatterns(srv.restHandler(revokeRegistrar{})) {
		method, _, _ := strings.Cut(pattern, " ")
		if pattern != "" && !slices.Contains([]string{"GET", "HEAD", "OPTIONS"}, method) {
			set["REST "+pattern] = true
		}
	}
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	if m := schema.MutationType(); m != nil {
		for name := range m.Fields() {
			if !strings.HasPrefix(name, "__") {
				set["GQL Mutation."+name] = true
			}
		}
	}
	tools, err := mcpSession(t, srv).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if tool != nil && tool.Name != "" && (tool.Annotations == nil || !tool.Annotations.ReadOnlyHint) {
			set["MCP "+tool.Name] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// TestCloudAgentsToolsetWritesAreInTheGuard: /mcp/cloud-agents is a filtered
// view of the one tool registry, so its tools are the "MCP <name>" operations
// liveWriteOperations lists. Every name the toolset declares is served there,
// and every write tool it serves is a live write operation the guard knows, so
// an agent-session write added to the toolset cannot skip the census.
func TestCloudAgentsToolsetWritesAreInTheGuard(t *testing.T) {
	srv := matrixServer(t)
	toolsetServer := srv.MCPToolsetServer(ToolsetCloudAgents)
	if toolsetServer == nil {
		t.Fatal("no cloud-agents toolset server")
	}
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := toolsetServer.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	live := map[string]bool{}
	for _, op := range liveWriteOperations(t) {
		live[op] = true
	}
	served := map[string]bool{}
	writes := 0
	for _, tool := range tools.Tools {
		served[tool.Name] = true
		if _, ok := mcpToolsets[ToolsetCloudAgents][tool.Name]; !ok {
			t.Errorf("/mcp/cloud-agents serves %s, which the toolset does not declare", tool.Name)
		}
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			writes++
			if !live["MCP "+tool.Name] {
				t.Errorf("/mcp/cloud-agents write tool %s is not a live write operation", tool.Name)
			}
		}
	}
	for name := range mcpToolsets[ToolsetCloudAgents] {
		if !served[name] {
			t.Errorf("the cloud-agents toolset declares %s but /mcp/cloud-agents does not serve it", name)
		}
	}
	if writes == 0 {
		t.Error("the cloud-agents toolset serves no write tool: the guard checked nothing")
	}
}

// writeCoveredElsewhere is every write operation whose fields are driven by a
// census of its own, with the test that does it.
const writeCoveredElsewhere = `
GQL Mutation.setEnvGroupSecretFile
GQL Mutation.setEnvGroupVar
GQL Mutation.setEnvGroupVars
GQL Mutation.setEnvVar
GQL Mutation.setEnvVars
GQL Mutation.setSecretFile
GQL Mutation.patchServiceEnvironment
GQL Mutation.patchEnvGroupEnvironment
MCP patch_env_group_environment
MCP patch_service_environment
MCP set_env_group_secret_file
MCP set_env_group_var
MCP set_env_var
MCP set_secret_file
MCP update_env_group_vars
MCP update_env_vars
REST PATCH /v1/build-sources/{buildSourceId}/environment
REST PATCH /v1/env-groups/{id}/contents
REST PATCH /v1/env-groups/{id}/environment
REST PATCH /v1/services/{id}/environment
REST PUT /v1/build-sources/{buildSourceId}/env-vars
REST PUT /v1/build-sources/{buildSourceId}/env-vars/{envVarKey}
REST PUT /v1/build-sources/{buildSourceId}/secret-files
REST PUT /v1/build-sources/{buildSourceId}/secret-files/{envVarKey}
REST PUT /v1/env-groups/{id}/env-vars
REST PUT /v1/env-groups/{id}/env-vars/{key}
REST PUT /v1/env-groups/{id}/secret-files/{name}
REST PUT /v1/services/{id}/env-vars
REST PUT /v1/services/{id}/env-vars/{key}
REST PUT /v1/services/{id}/secret-files
REST PUT /v1/services/{id}/secret-files/{name}
`

// writeCoveredBy names that test: the env-var value and secret-file content
// shapes of w33/m803, w2/m1036 and w2/m1037 across every writer.
const writeCoveredBy = "TestEnvValueContractAcrossSurfaces"

func opLines(list string) []string {
	var out []string
	for _, line := range strings.Split(list, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// TestEveryWriteOperationHasATwinEntry is w2/m1040 t001: a write route,
// mutation or tool is driven by a row of writeFields, by the census
// writeCoveredElsewhere names, or is on the pending worklist; one in none of
// them fails, as does an entry that is no longer a live write, one listed
// twice, or a row whose operation does not exist.
func TestEveryWriteOperationHasATwinEntry(t *testing.T) {
	live := map[string]bool{}
	for _, op := range liveWriteOperations(t) {
		live[op] = true
	}
	home := map[string]string{}
	claim := func(op, where string) {
		if !live[op] {
			t.Errorf("%s (%s) is not a live write operation: remove it", op, where)
		}
		if prev, dup := home[op]; dup {
			t.Errorf("%s is listed in %s and %s", op, prev, where)
		}
		home[op] = where
	}
	for _, f := range writeFields {
		for _, s := range f.surfaces {
			for _, op := range s.ops {
				if home[op] != "census row" {
					claim(op, "census row")
				}
			}
		}
	}
	for _, op := range opLines(writeCoveredElsewhere) {
		claim(op, writeCoveredBy)
	}
	for _, op := range opLines(writeTwinPending) {
		claim(op, "writeTwinPending")
	}
	for op := range live {
		if home[op] == "" {
			t.Errorf("write operation %s has no census entry: add a field row to writeFields, or record it in writeTwinPending with the note that owns it", op)
		}
	}
}
