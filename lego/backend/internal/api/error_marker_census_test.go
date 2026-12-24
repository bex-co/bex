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
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// error_marker_census_test.go is w22/m1214: ADR006 § A refusal names the field
// and what it accepts, and does not repeat what the caller sent. The write,
// list and dead-id censuses already reach every operation with a valid
// fixture; these send a marker as one argument at a time and look for it in
// every part of a refusal the caller reads: REST's whole body, GraphQL's
// message and extensions, MCP's text.
//
// A surface that accepts the marker has no refusal to inspect, and a call
// refused before the argument is judged (a store this server does not wire)
// never reached it: both are listed below with why, as is a refusal that may
// still repeat the value. A listing that stops being true fails, so the lists
// only shrink.

// errorMarker stands for a secret pasted into the wrong field. Its upper case
// keeps it out of every name and slug rule.
const errorMarker = "sk-live-M1214MARKER"

// repeatsMarker reports whether a refusal carries the marker in any case: a
// validator that lower-cases its input before quoting it still repeats it.
func repeatsMarker(raw string) bool {
	return strings.Contains(strings.ToLower(raw), "m1214marker")
}

// markerUnjudged is a refusal that came before the argument was judged: a
// dependency this server does not wire, or another argument the call lacks.
var markerUnjudged = regexp.MustCompile(`not configured|unavailable|UNAVAILABLE|not available on this deployment|not answering|BEX_CP_DB_URI|required parameter not present|is required|missing`)

// staleMarkerListings fails for a listing the run no longer saw.
func staleMarkerListings(t *testing.T, name string, listed map[string]string, seen map[string]bool) {
	t.Helper()
	for _, key := range slices.Sorted(maps.Keys(listed)) {
		if !seen[key] {
			t.Errorf("%s[%q] (%s) no longer holds: remove it", name, key, listed[key])
		}
	}
}

// writeMarkerEchoes is every write refusal that may repeat the value, keyed
// "<row> | <surface>", with why. None does.
var writeMarkerEchoes = map[string]string{}

// markerKeys lists one reason under every key "<prefix> | <surface>".
func markerKeys(into map[string]string, why, prefix string, surfaces ...string) map[string]string {
	for _, surface := range surfaces {
		into[prefix+" | "+surface] = why
	}
	return into
}

// writeMarkerUnreached is every write row and surface that answers the marker
// with no refusal to inspect, keyed "<row> | <surface>", with why: a field any
// string is a valid value of.
var writeMarkerUnreached = func() map[string]string {
	out := map[string]string{}
	markerKeys(out, "a registry token is any non-empty string", "registryCredential authToken",
		"REST PATCH /v1/registrycredentials/{id}", "GraphQL updateRegistryCredential", "MCP update_registry_credential")
	markerKeys(out, "a credential's secret value is any string", "sandboxCredential value",
		"REST PATCH /v1/sandbox-groups/{sandboxGroupId}/credentials/{credentialId}", "GraphQL updateSandboxGroupCredential", "MCP update_sandbox_group_credential")
	markerKeys(out, "a pre-deploy command is any shell command", "preDeployCommand",
		"REST PATCH /v1/services/{id}", "GraphQL setPreDeployCommand", "MCP update_service")
	return out
}()

// TestWriteRefusalsNeverRepeatTheValue sends each write census row the marker
// in front of the value the row's field refuses, so a field any short string
// passes (a name) is refused too, and looks for it in the refusal.
func TestWriteRefusalsNeverRepeatTheValue(t *testing.T) {
	echoed, unreached := map[string]bool{}, map[string]bool{}
	for _, f := range allWriteFields(t) {
		t.Run(f.name, func(t *testing.T) {
			c := newContractHarness(t)
			c.anyStatus = true
			in := writeInput{name: "marker", set: true, value: errorMarker + f.unknown, refused: true}
			for _, s := range f.surfaces {
				key := f.name + " | " + s.name
				out, ok := s.send(c, in, f.valid)
				switch {
				case !ok:
				case !out.refused:
					unreached[key] = true
					if writeMarkerUnreached[key] == "" {
						t.Errorf("%s: accepted %v, so no refusal was inspected: list it in writeMarkerUnreached with why", key, in.value)
					}
				case repeatsMarker(out.raw):
					echoed[key] = true
					if writeMarkerEchoes[key] == "" {
						t.Errorf("%s: the refusal repeats the value: %s", key, out.raw)
					}
				}
			}
		})
	}
	staleMarkerListings(t, "writeMarkerEchoes", writeMarkerEchoes, echoed)
	staleMarkerListings(t, "writeMarkerUnreached", writeMarkerUnreached, unreached)
}

// listMarkerEchoes is every list refusal that may repeat a parameter's value,
// keyed "<operation> | <parameter> | <surface>", with why: each is one of
// Render's MCP handler sentences, which an agent written against Render reads
// word for word (ADR006 § A refusal names the field).
var listMarkerEchoes = map[string]string{
	"list-events | endTime | MCP list_events":                  renderTimeSentence,
	"list-events | startTime | MCP list_events":                renderTimeSentence,
	"list-logs | endTime | MCP list_logs":                      renderTimeSentence,
	"list-logs | startTime | MCP list_logs":                    renderTimeSentence,
	"list-logs-values | endTime | MCP list_log_label_values":   renderTimeSentence,
	"list-logs-values | startTime | MCP list_log_label_values": renderTimeSentence,
	"list-logs | direction | MCP list_logs":                    renderEnumSentence,
	"list-logs-values | direction | MCP list_log_label_values": renderEnumSentence,
	"list-services | type | MCP list_services":                 renderEnumSentence,
}

const (
	renderTimeSentence = "Render's handler refuses a timestamp with time.Parse's reason, which quotes it (core.ParseTimeArgAs; events/mcp.go parseListEventsTime)"
	renderEnumSentence = "Render's handler sentence for an off-enum value, which quotes it (renderEnumRefusals, api/mcp_argument_refusal.go)"
	notWired           = "the census server wires no store for it, so it answers 503 before reading the argument"
)

// directionNeverRefused: Render reads any direction but forward as the
// newest-first default, so no surface refuses one (w6/364).
const directionNeverRefused = "any direction but forward reads newest-first, as on Render (w6/364)"

// listMarkerUnreached is every list parameter no surface judged when sent the
// marker, keyed "<operation> | <parameter>", with why.
var listMarkerUnreached = map[string]string{
	"list-organization-audit-logs | cursor":    notWired,
	"list-organization-audit-logs | direction": directionNeverRefused,
	"list-owner-audit-logs | cursor":           notWired,
	"list-owner-audit-logs | direction":        directionNeverRefused,
	"list-resource-log-streams | cursor":       notWired,
	"list-resource-log-streams | logStreamId":  notWired,
	"list-resource-log-streams | ownerId":      notWired,
	"list-resource-log-streams | resourceId":   notWired,
}

// TestListRefusalsNeverRepeatTheValue sends every query parameter a Render list
// declares the marker, on REST and on each twin that declares it.
func TestListRefusalsNeverRepeatTheValue(t *testing.T) {
	env := newCensusEnv(t)
	echoed, unreached := map[string]bool{}, map[string]bool{}
	for _, op := range slices.Sorted(maps.Keys(listTwins)) {
		tw := env.twin(op)
		for _, param := range slices.Sorted(maps.Keys(restFilterParams(t, op))) {
			key := op + " | " + param
			answers := env.surfacesOf(tw, filterCase{name: param + " marker", params: [][2]string{{param, errorMarker}}})
			judged := false
			for _, surface := range slices.Sorted(maps.Keys(answers)) {
				a := answers[surface]
				judged = judged || !markerUnjudged.MatchString(a.message)
				if a.refused && repeatsMarker(a.raw) {
					echoed[key+" | "+surface] = true
					if listMarkerEchoes[key+" | "+surface] == "" {
						t.Errorf("%s | %s: the refusal repeats the value: %s", key, surface, a.raw)
					}
				}
			}
			if !judged {
				unreached[key] = true
				if listMarkerUnreached[key] == "" {
					t.Errorf("%s: no surface judged the marker (%v): wire the fixture, or list it in listMarkerUnreached with why", key, answers)
				}
			}
		}
	}
	staleMarkerListings(t, "listMarkerEchoes", listMarkerEchoes, echoed)
	staleMarkerListings(t, "listMarkerUnreached", listMarkerUnreached, unreached)
}

// inferredNotFoundEcho is Render's inferredWorkspace not-found sentence,
// which names the id the call gave (render-mcp-server #292,
// errInferredResourceNotFound).
const inferredNotFoundEcho = "Render's inferredWorkspace sentence names the id, word for word (errInferredResourceNotFound)"

// deadIDMarkerEchoes is every by-id read whose refusal may repeat the id,
// keyed "<surface> <verb> | <argument>", with why.
var deadIDMarkerEchoes = map[string]string{
	"MCP get_blueprint | blueprintId":             inferredNotFoundEcho,
	"MCP get_key_value | keyValueId":              inferredNotFoundEcho,
	"MCP get_key_value_logs | keyValueId":         inferredNotFoundEcho,
	"MCP get_postgres | postgresId":               inferredNotFoundEcho,
	"MCP get_postgres_ip_allow_list | postgresId": inferredNotFoundEcho,
	"MCP get_postgres_logs | postgresId":          inferredNotFoundEcho,
	"MCP get_postgres_recovery_info | postgresId": inferredNotFoundEcho,
	"MCP get_postgres_sizes | postgresId":         inferredNotFoundEcho,
}

// deadIDMarkerUnreached is every by-id read that answers the marker id with no
// refusal to inspect, or before it judges the id, keyed as above, with why.
var deadIDMarkerUnreached = map[string]string{
	"GraphQL agentAttachment | id":                                         notWired,
	"GraphQL agentSession | id":                                            notWired,
	"GraphQL agentSessionAttachments | id":                                 notWired,
	"GraphQL agentSessionModelCost | id":                                   notWired,
	"GraphQL agentSessionTranscript | id":                                  notWired,
	"GraphQL agentSessionTree | id":                                        notWired,
	"GraphQL organization | id":                                            notWired,
	"GraphQL savedSearch | id":                                             notWired,
	"MCP get_agent_attachment | id":                                        notWired,
	"MCP get_agent_repo_environment_build | id":                            notWired,
	"MCP get_agent_session | id":                                           notWired,
	"MCP get_agent_session_model_cost | id":                                notWired,
	"MCP get_agent_session_transcript | id":                                notWired,
	"MCP get_agent_session_tree | id":                                      notWired,
	"MCP get_organization | organizationId":                                notWired,
	"REST GET /logs/streams/owner/{ownerId} | ownerId":                     notWired,
	"REST GET /metrics-stream/{ownerId} | ownerId":                         notWired,
	"REST GET /notification-settings/owners/{ownerId} | ownerId":           notWired,
	"REST GET /organizations/{orgId}/audit-logs | orgId":                   notWired,
	"REST GET /owners/{ownerId}/audit-logs | ownerId":                      notWired,
	"REST GET /sandbox-groups/{sandboxGroupId}/snapshots | sandboxGroupId": "Render's route requires ownerId, which a path-only sweep does not send",
}

// TestDeadIDRefusalsNeverRepeatTheID asks every by-id read for the marker as
// its id: each GraphQL query the dead-id census sweeps, each MCP get_ tool by
// each id argument it can be called with alone, and each Render GET route with
// one path parameter.
func TestDeadIDRefusalsNeverRepeatTheID(t *testing.T) {
	env := newCensusEnv(t)
	echoed, unreached := map[string]bool{}, map[string]bool{}
	judge := func(key string, a answer) {
		if a.refused && repeatsMarker(a.raw) {
			echoed[key] = true
			if deadIDMarkerEchoes[key] == "" {
				t.Errorf("%s: the refusal repeats the id: %s", key, a.raw)
			}
		}
		if !a.refused || markerUnjudged.MatchString(a.message) {
			unreached[key] = true
			if deadIDMarkerUnreached[key] == "" {
				t.Errorf("%s: answered %s, so the id was not judged: list it in deadIDMarkerUnreached with why", key, a)
			}
		}
	}

	swept := 0
	for _, name := range slices.Sorted(maps.Keys(env.schema.QueryType().Fields())) {
		def := env.schema.QueryType().Fields()[name]
		if !idAddressable(def) {
			continue
		}
		swept++
		judge("GraphQL "+name+" | id", env.graphql(name, map[string]any{"id": errorMarker}))
	}

	for _, tool := range enumerateBexTools(t) {
		if !strings.HasPrefix(tool.Name, "get_") {
			continue
		}
		for _, arg := range tool.Args {
			if arg != "id" && (!strings.HasSuffix(arg, "Id") || arg == "workspaceId" || arg == "ownerId") ||
				!slices.Contains(tool.Types[arg], "string") || slices.ContainsFunc(tool.Required, func(r string) bool { return r != arg }) {
				continue
			}
			swept++
			judge("MCP "+tool.Name+" | "+arg, env.mcp(tool.Name, map[string]any{arg: errorMarker}))
		}
	}

	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	onePathParam := regexp.MustCompile(`^[^{}]*\{([^{}]+)\}[^{}]*$`)
	for _, path := range slices.Sorted(maps.Keys(contract.document.Paths.Map())) {
		item := contract.document.Paths.Map()[path]
		m := onePathParam.FindStringSubmatch(path)
		if item.Get == nil || m == nil {
			continue
		}
		swept++
		target := strings.TrimPrefix(strings.Replace(path, "{"+m[1]+"}", errorMarker, 1), "/")
		judge("REST GET "+path+" | "+m[1], env.rest(target, nil))
	}

	if swept < 50 {
		t.Fatalf("only %d by-id reads swept: did the schema, tools/list or the pinned spec stop loading?", swept)
	}
	staleMarkerListings(t, "deadIDMarkerEchoes", deadIDMarkerEchoes, echoed)
	staleMarkerListings(t, "deadIDMarkerUnreached", deadIDMarkerUnreached, unreached)
}

// TestRepeatsMarkerSeesEveryCase holds the census's own predicate: a refusal
// that quotes the value, lower-cases it, or carries it in params is caught,
// and one that names only the field is not.
func TestRepeatsMarkerSeesEveryCase(t *testing.T) {
	quoted, _ := json.Marshal(map[string]any{"message": "type must be one of a|b", "params": map[string]any{"type": errorMarker}})
	for _, leak := range []string{`bad request: "` + errorMarker + `" is not valid`, strings.ToLower(errorMarker) + " not found", string(quoted)} {
		if !repeatsMarker(leak) {
			t.Errorf("repeatsMarker(%q) = false", leak)
		}
	}
	if repeatsMarker(`{"message":"type must be one of a|b"}`) {
		t.Error("a refusal naming only the field was counted as a repeat")
	}
}
