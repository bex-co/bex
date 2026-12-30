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

package agentsessions

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// numericInputs are the inputs of the tools schemas holds that take a
// number, by tool and the names that lead to them from the arguments ("*"
// for a list's item), each with whether it takes a fraction.
func numericInputs(schemas map[string]map[string]any) map[string]bool {
	inputs := map[string]bool{}
	var walk func(tool, path string, schema map[string]any)
	walk = func(tool, path string, schema map[string]any) {
		switch schema["type"] {
		case "integer":
			inputs[tool+" "+path] = false
		case "number":
			inputs[tool+" "+path] = true
		}
		properties, _ := schema["properties"].(map[string]any)
		for name, property := range properties {
			walk(tool, path+"/"+name, property.(map[string]any))
		}
		if items, ok := schema["items"].(map[string]any); ok {
			walk(tool, path+"/*", items)
		}
	}
	for tool, schema := range schemas {
		walk(tool, "", schema)
	}
	return inputs
}

// placeholderArgs are arguments schema takes, each required member with a
// value of its type, and value at path below them.
func placeholderArgs(schema map[string]any, path []string, value any) any {
	if len(path) == 0 && value != nil {
		return value
	}
	switch schema["type"] {
	case "object":
		properties, _ := schema["properties"].(map[string]any)
		object := map[string]any{}
		required, _ := schema["required"].([]any)
		for _, name := range required {
			object[name.(string)] = placeholderArgs(properties[name.(string)].(map[string]any), nil, nil)
		}
		if len(path) > 0 {
			object[path[0]] = placeholderArgs(properties[path[0]].(map[string]any), path[1:], value)
		}
		return object
	case "array":
		return []any{placeholderArgs(schema["items"].(map[string]any), path[min(1, len(path)):], value)}
	case "integer", "number":
		return 1
	case "boolean":
		return false
	}
	return "x"
}

// Each numeric input of the cloud-agents tools refuses the number
// /mcp/cloud-agents hands a tool in place of a NaN, an Infinity or a
// -Infinity (mcputil.NonFiniteStandIn, w37/092) with its own validation, as
// it refuses a value that is not finite, and the refused call stores, starts
// and bills nothing. A limit, a timeout, a count, an index or a version is an
// integer, whose schema refuses a fraction before the tool's handler runs. A
// spend ceiling, maxSpendUSD, is the only input that takes a fraction: its
// handler refuses one that is no more than $0 with the words it answers for
// NaN and either infinity (parseSessionCeiling), before it writes anything.
func TestCloudAgentsNumericInputsRefuseTheNonFiniteStandIn(t *testing.T) {
	var standIn float64
	if err := json.Unmarshal([]byte(mcputil.NonFiniteStandIn), &standIn); err != nil || standIn >= 0 || standIn == math.Trunc(standIn) {
		t.Fatalf("NonFiniteStandIn = %q, want a fraction below zero", mcputil.NonFiniteStandIn)
	}
	want := func(usd float64) error {
		_, err := parseSessionCeiling(&usd, true)
		return err
	}
	for _, usd := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if got, stood := want(usd), want(standIn); got == nil || got.Error() != stood.Error() {
			t.Errorf("parseSessionCeiling(%v) = %v, want the stand-in's refusal %v", usd, got, stood)
		}
	}

	svc, st, _, lifecycle := fixture()
	client := newMCPClient(t, caller("alice"), svc)
	listed, err := client.ListTools(caller("alice"), nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]map[string]any{} // the cloud-agents tools'
	for _, tool := range listed.Tools {
		var schema map[string]any
		raw, _ := json.Marshal(tool.InputSchema)
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(CloudAgentsTools, tool.Name) {
			schemas[tool.Name] = schema
		}
	}
	inputs := numericInputs(schemas)
	if len(inputs) < 19 {
		t.Fatalf("%d numeric inputs, want w37/092's 19: %v", len(inputs), inputs)
	}
	for input, fraction := range inputs {
		if fraction {
			continue
		}
		tool, path, _ := strings.Cut(input, " /")
		names := strings.Split(path, "/")
		args := placeholderArgs(schemas[tool], names, standIn).(map[string]any)
		args["ownerId"] = "tea-a"
		res := callTool(t, client, "alice", tool, args)
		refusal := "/properties/" + names[len(names)-1] + ": type: " + mcputil.NonFiniteStandIn + ` has type "number", want "integer"`
		if !res.IsError || !strings.Contains(toolText(res, 0), refusal) {
			t.Errorf("%s = the stand-in: isError=%v %q, want the schema's refusal %q", input, res.IsError, toolText(res, 0), refusal)
		}
	}
	if len(st.rows) != 0 || lifecycle.created != 0 {
		t.Fatalf("a refused integer stored %d sessions and started %d sandboxes", len(st.rows), lifecycle.created)
	}

	// The spend ceilings, each in a call that is valid otherwise.
	ceilings := map[string]func(t *testing.T) (refusal string, stored bool){
		"create_agent_session /maxSpendUSD": func(t *testing.T) (string, bool) {
			svc, st, _, lifecycle := fixture()
			res := callTool(t, newMCPClient(t, caller("alice"), svc), "alice", "create_agent_session", map[string]any{
				"ownerId": "tea-a", "agentConfig": map[string]any{"agent": "claude", "task": "fix the tests"}, "maxSpendUSD": standIn,
			})
			return toolText(res, 0), len(st.rows) != 0 || lifecycle.created != 0 || lifecycle.modelEndpoint != ""
		},
		"create_agent_automation /template/maxSpendUSD": func(t *testing.T) (string, bool) {
			a := newAutomationAdapters(t)
			body := withOwner(automationBody("nightly"))
			body["template"].(map[string]any)["maxSpendUSD"] = standIn
			_, refusal := a.mcp("create_agent_automation", body, "dev")
			return refusal, len(a.fake.rows) != 0
		},
		"update_agent_automation /template/maxSpendUSD": func(t *testing.T) (string, bool) {
			a := newAutomationAdapters(t)
			if _, refusal := a.mcp("create_agent_automation", withOwner(automationBody("nightly")), "dev"); refusal != "" {
				t.Fatal(refusal)
			}
			before := storedAutomations(a.fake)
			body := withOwner(automationBody("nightly"))
			body["automation"] = "nightly"
			delete(body, "name")
			body["template"].(map[string]any)["maxSpendUSD"] = standIn
			_, refusal := a.mcp("update_agent_automation", body, "dev")
			return refusal, !maps.Equal(before, storedAutomations(a.fake))
		},
	}
	for input, fraction := range inputs {
		if _, ok := ceilings[input]; fraction && !ok {
			t.Errorf("%s takes a fraction: add a call that shows its own validation refuses the stand-in", input)
		}
	}
	for input, call := range ceilings {
		if !inputs[input] {
			t.Errorf("%s is no numeric input the cloud-agents tools list", input)
			continue
		}
		refusal, stored := call(t)
		if !strings.HasPrefix(refusal, SpendLimitInvalidCode+": ") || !strings.Contains(refusal, want(standIn).Error()) || stored {
			t.Errorf("%s = the stand-in: %q, stored or started something: %t; want %s", input, refusal, stored, want(standIn))
		}
	}
}

// storedAutomations are the automations the fake stores, each as JSON.
func storedAutomations(f *fakeAutomations) map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for id, row := range f.rows {
		raw, _ := json.Marshal(row)
		out[id] = string(raw)
	}
	return out
}
