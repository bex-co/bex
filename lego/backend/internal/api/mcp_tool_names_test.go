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
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

var (
	// snakeWordRe matches a word spelled as a tool's name is.
	snakeWordRe = regexp.MustCompile(`\b[a-z][a-z0-9]*(?:_[a-z0-9]+)+\b`)
	// onMCPRe matches the words after a tool's name that place it on /mcp.
	onMCPRe = regexp.MustCompile(`^ on /mcp(?:[^/\w]|$)`)
)

// toolLikeValues are the values tools/list spells as it does a tool's name.
var toolLikeValues = map[string]bool{
	"build_and_deploy":    true, // deployMode
	"create_new":          true, // existingResources
	"deploy_ended":        true, // eventTypes
	"deploy_only":         true, // deployMode
	"deploy_started":      true, // eventTypes
	"invite_only":         true, // privacy
	"plan_fee_microusd":   true, // a usage line
	"sandbox_credentials": true, // an API key permission
	"sandbox_lost":        true, // retentionCause
}

// unservedTools returns the tools text sends its reader to that an endpoint
// serving served does not have: another endpoint's, unless the text places it
// on /mcp, and one that no endpoint has. registered is every tool on /mcp.
func unservedTools(text string, served, registered map[string]bool) []string {
	verbs := map[string]bool{}
	for name := range registered {
		verb, _, _ := strings.Cut(name, "_")
		verbs[verb] = true
	}
	var found []string
	for _, at := range snakeWordRe.FindAllStringIndex(text, -1) {
		word := text[at[0]:at[1]]
		verb, _, _ := strings.Cut(word, "_")
		switch {
		case served[word], toolLikeValues[word], !verbs[verb]:
		case registered[word] && onMCPRe.MatchString(text[at[1]:]):
		default:
			found = append(found, word)
		}
	}
	return found
}

// TestMCPTextsNameOnlyToolsTheirEndpointServes guards w34-routine/607: both
// endpoints serve one text per tool, and 16 of the tools on /mcp/cloud-agents
// sent an agent to a tool that answers "unknown tool" there. Say what happens
// without naming the tool, or name it as "<tool> on /mcp".
func TestMCPTextsNameOnlyToolsTheirEndpointServes(t *testing.T) {
	listed := listedTools(t)
	names := map[string]map[string]bool{}
	for endpoint, tools := range listed {
		names[endpoint] = map[string]bool{}
		for _, tool := range tools {
			names[endpoint][tool.Name] = true
		}
	}
	for endpoint, tools := range listed {
		walkToolTexts(t, tools, func(tool, where, text string) {
			for _, name := range unservedTools(text, names[endpoint], names["/mcp"]) {
				t.Errorf("%s %s: %s names %s, which the endpoint does not serve: %q", endpoint, tool, where, name, text)
			}
		})
	}
}

func TestUnservedTools(t *testing.T) {
	registered := map[string]bool{"get_thing": true, "list_things": true, "attach_thing": true}
	served := map[string]bool{"get_thing": true, "list_things": true}
	for text, want := range map[string][]string{
		"read it with get_thing (from list_things)":     nil,
		"call attach_thing for one":                     {"attach_thing"},
		"attach_thing on /mcp mints one":                nil,
		"it is kept (attach_thing on /mcp)":             nil,
		"attach_thing on /mcp/cloud-agents mints one":   {"attach_thing"},
		"attach_thing on /mcp, then attach_thing again": {"attach_thing"},
		"call get_things, or get_things on /mcp":        {"get_things", "get_things"},
		"the thing_id, cpu_usage or AGENT_get_thing":    nil,
	} {
		if got := unservedTools(text, served, registered); !slices.Equal(got, want) {
			t.Errorf("unservedTools(%q) = %v, want %v", text, got, want)
		}
	}
}

// mcpIDNouns maps an id's prefix to how tools' names spell what it names.
var mcpIDNouns = map[string]string{
	ids.AgentAttachment.Prefix():           "agent_attachment",
	ids.AgentRepoEnvironmentBuild.Prefix(): "agent_repo_environment_build",
	ids.AgentSession.Prefix():              "agent_session",
	ids.BlueprintPublicPrefix:              "blueprint",
	ids.EnvGroup.Prefix():                  "env_group",
	ids.Environment.Prefix():               "environment",
	ids.Event.Prefix():                     "service_event",
	ids.Project.Prefix():                   "project",
	ids.RegistryCredential.Prefix():        "registry_credential",
	ids.Sandbox.Prefix():                   "sandbox",
	ids.SandboxBuild.Prefix():              "sandbox_image",
	ids.SandboxGroup.Prefix():              "sandbox_group",
	ids.SandboxSnapshot.Prefix():           "sandbox_snapshot",
	ids.SSHKey.Prefix():                    "ssh_key",
	ids.Webhook.Prefix():                   "webhook",
}

// TestMCPIDArgumentsNameTheirToolsKind guards w34-routine/607: the agent
// attachment tools shared the session tools' argument struct, so their id asked
// for a session's. Every id states the prefix of the kind its tool's name
// holds, so no two tools on different kinds can share a text.
func TestMCPIDArgumentsNameTheirToolsKind(t *testing.T) {
	statedRe := regexp.MustCompile(`\b([a-z][a-z0-9]{2})-(?:…|\.\.\.)`)
	nounRe := regexp.MustCompile(strings.Join(slices.Collect(maps.Values(mcpIDNouns)), "|"))
	nounRe.Longest() // delete_sandbox_snapshot takes no sandbox's id
	checked := 0
	walkListedInputSchemas(t, func(endpoint, tool string, schema map[string]any) {
		properties, _ := schema["properties"].(map[string]any)
		id, ok := properties["id"].(map[string]any)
		if !ok || tool == "create_sandbox_group_credential" { // its id is the caller's to choose
			return
		}
		checked++
		text, _ := id["description"].(string)
		stated := statedRe.FindStringSubmatch(text)
		if stated == nil {
			t.Errorf("%s %s: id does not state its prefix: %q", endpoint, tool, text)
			return
		}
		if noun := nounRe.FindString(tool); noun == "" || mcpIDNouns[stated[1]] != noun {
			t.Errorf("%s %s: id asks for a %s- id (%q), and the tool's name holds %q: %q", endpoint, tool, stated[1], mcpIDNouns[stated[1]], noun, text)
		}
	})
	if checked == 0 {
		t.Fatal("no tool takes an id; the guard would be vacuous")
	}
}
