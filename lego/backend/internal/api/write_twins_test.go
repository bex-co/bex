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
	"sync"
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
	kindRegistryCredential
	kindOwnerNotifications
	kindSandboxGroup
	kindSandboxCredential
	kindCustomDomain
	kindUserNotifications
	kindBuildSource
	kindWorkspaceBilling
	kindWorkspaceBillingInfo
)

// restPath is the resource's GET route.
func (c *contractHarness) restPath(k resourceKind) string {
	if res, ok := genResources[k]; ok {
		return res.get(c)
	}
	return "/v1/services/web"
}

// mcpGet is the tool that reads the resource; "" when MCP has none.
func (c *contractHarness) mcpGet(k resourceKind) (tool string, args map[string]any) {
	if res, ok := genResources[k]; ok {
		if res.mcpGet == nil {
			return "", nil
		}
		return res.mcpGet(c)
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

// billingAddressValue encodes a country as a billing address in it; an
// unknown word is a wrong country code.
func billingAddressValue(v string) any {
	return map[string]any{"line1": "1 Main St", "city": "Springfield", "postalCode": "12345", "country": v}
}

// billingTaxIDValue encodes a tax ID type as a tax ID of it.
func billingTaxIDValue(v string) any {
	return map[string]any{"type": v, "value": "DE123456789"}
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

// cidrListValue encodes a CIDR as a one-entry list of bare CIDRs.
func cidrListValue(v string) any { return []any{v} }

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

// mustDoc is the resource's REST body, for a resource MCP has no get tool for.
func (c *contractHarness) mustDoc(k resourceKind) map[string]any {
	_, doc := c.resource(k)
	return doc
}

// writeFields are the census rows still written by hand: the service settings.
// Every other row is generated from genRows.
var writeFields = []writeField{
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
	{name: "displayName", valid: "Shop Web", other: "Shop Web Two", unknown: strings.Repeat("x", 300), accepts: []string{"unknown value"},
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
	// w2/125: two more service settings an image-backed service takes.
	{name: "preDeployCommand", valid: "npm run migrate", other: "bin/migrate", unknown: "echo hi", accepts: []string{"empty", "unknown value"},
		read: func(d map[string]any) string { return nested(d, "serviceDetails", "preDeployCommand") },
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: restPatch("serviceDetails", "preDeployCommand")},
			{name: "GraphQL setPreDeployCommand", ops: []string{"GQL Mutation.setPreDeployCommand"}, send: gqlMutation("setPreDeployCommand", "command", "String!")},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: mcpUpdateService("preDeployCommand")},
		}},
	{name: "maxShutdownDelaySeconds", valid: "60", other: "120", unknown: "bogus_seconds",
		read: func(d map[string]any) string {
			if n, ok := nestedAny(d, "serviceDetails", "maxShutdownDelaySeconds").(float64); ok {
				return strconv.Itoa(int(n))
			}
			return ""
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: objectValued("bogus_seconds", intValue, restPatch("serviceDetails", "maxShutdownDelaySeconds"))},
			{name: "GraphQL setMaxShutdownDelay", ops: []string{"GQL Mutation.setMaxShutdownDelay"}, send: objectValued("bogus_seconds", intValue, gqlMutation("setMaxShutdownDelay", "seconds", "Int!"))},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: objectValued("bogus_seconds", intValue, mcpUpdateService("maxShutdownDelaySeconds"))},
		}},
	{name: "port", valid: "0", unknown: "bogus_port",
		noReadBack: "no port can be set (w1/m1203): 0 clears a stored one and reads back as the default; TestConfiguredPortContractAcrossSurfaces",
		read: func(d map[string]any) string {
			if n, ok := nestedAny(d, "serviceDetails", "port").(float64); ok {
				return strconv.Itoa(int(n))
			}
			return ""
		},
		surfaces: []writeSurface{
			{name: "REST PATCH /v1/services/{id}", ops: []string{"REST PATCH /v1/services/{id}"}, send: objectValued("bogus_port", intValue, restPatch("serviceDetails", "port"))},
			{name: "GraphQL setPort", ops: []string{"GQL Mutation.setPort"}, send: objectValued("bogus_port", intValue, gqlMutation("setPort", "port", "Int!"))},
			{name: "MCP update_service", ops: []string{"MCP update_service"}, send: objectValued("bogus_port", intValue, mcpUpdateService("port"))},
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
var writeCensusPending = map[string]string{}

func TestWriteFieldsMeanTheSameOnEverySurface(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]bool{}
	// After the parallel subtests, which start once this function returns.
	t.Cleanup(func() {
		for key, owner := range writeCensusPending {
			if !seen[key] {
				t.Errorf("writeCensusPending[%q] (%s) now agrees: remove it", key, owner)
			}
		}
	})
	for _, f := range allWriteFields(t) {
		for _, in := range writeInputs(f.unknown) {
			t.Run(f.name+" | "+in.name, func(t *testing.T) {
				t.Parallel()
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
						mu.Lock()
						seen[key] = true
						mu.Unlock()
						if _, owned := writeCensusPending[key]; !owned {
							t.Errorf("%s: %s", key, problem)
						}
					}
				}
			})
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
	for _, f := range allWriteFields(t) {
		if f.noReadBack != "" {
			continue
		}
		for _, valid := range []string{f.valid, f.other} {
			for _, s := range f.surfaces {
				t.Run(f.name+" | "+valid+" | "+s.name, func(t *testing.T) {
					t.Parallel()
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
	for _, pattern := range serveMuxPatterns(srv.restHandler(authRegistrar())) {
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
	for _, f := range allWriteFields(t) {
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
	for _, line := range opLines(writeTwinPending) {
		op, reason, _ := strings.Cut(line, " | ")
		if strings.TrimSpace(reason) == "" {
			t.Errorf("%s is on writeTwinPending without a reason: write \"%s | <why no row drives it yet>\"", op, op)
		}
		claim(op, "writeTwinPending")
	}
	for op := range live {
		if home[op] == "" {
			t.Errorf("write operation %s has no census entry: add a field row to writeFields, or record it in writeTwinPending with the note that owns it", op)
		}
	}
}
