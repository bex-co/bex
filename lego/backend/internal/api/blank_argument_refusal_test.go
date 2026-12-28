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
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blankCallArgs is what a call needs beside its blank argument where
// blankGuess's value for an argument's name does not reach the refusal,
// keyed by mutation or tool, or by one row of it.
var blankCallArgs = map[string]map[string]any{
	"cancel_cron_job_run":                           {"serviceId": blankCronJob},
	"create_build_source git.repoUrl":               {"git": map[string]any{"runtime": "docker"}},
	"create_cron_job":                               {"repo": "https://github.com/acme/app", "runtime": "docker"},
	"create_cron_job runtime":                       {"buildCommand": "make", "startCommand": "./job"},
	"create_cron_job startCommand":                  {"runtime": "node", "buildCommand": "make"},
	"create_postgres":                               {"version": "16"},
	"create_static_site":                            {"repo": "https://github.com/acme/app"},
	"create_web_service":                            {"repo": "https://github.com/acme/app", "runtime": "docker"},
	"create_web_service runtime":                    {"buildCommand": "make", "startCommand": "./app"},
	"create_web_service startCommand":               {"runtime": "node", "buildCommand": "make"},
	"createBuildSource git.repoUrl":                 {"git": map[string]any{"runtime": "docker"}},
	"createService":                                 {"repo": "https://github.com/acme/app"},
	"createService publishPath":                     {"type": "static_site"},
	"createService schedule":                        {"type": "cron_job"},
	"createRegistryCredential registry":             {"host": "ghcr.io"},
	"link_service_to_build_source":                  {"buildSourceId": blankNativeBuildSource},
	"linkBuildSource":                               {"buildSourceId": blankNativeBuildSource},
	"patch_service_environment expectedEnvRevision": {"envVars": []any{map[string]any{"key": "ALPHA", "value": "9"}}},
	"patchServiceEnvironment expectedEnvRevision":   {"envVars": []any{map[string]any{"key": "ALPHA", "value": "9"}}},
	"set_agent_secret repo":                         {"scope": "repo"},
	"setAgentSecret repo":                           {"scope": "repo"},
	"setRepo publishPath":                           {"id": blankStaticSite},
	"setRootDir publishPath":                        {"id": blankStaticSite, "rootDir": "site"},
	"update_environment":                            {"id": censusStagedEnvironment},
	"update_service publishPath":                    {"serviceId": blankStaticSite},
	"updateEnvironment":                             {"id": censusStagedEnvironment},
	"updateLogStream setting":                       {"resourceId": "srv-aaaaaaaaaaaaaaaaaaaa"},
}

// blankNativeBuildSource, blankStaticSite and blankCronJob are the rows
// blankCensusExtras adds to the census world.
const (
	blankNativeBuildSource = "bds-nnnnnnnnnnnnnnnnnnnn"
	blankStaticSite        = "srv-ssssssssssssssssssss"
	blankCronJob           = "crn-cccccccccccccccccccc"
)

// blankCensusExtras is what the census world lacks that a refusal needs: a
// build source that builds with a native runtime, which a link's
// startCommand is judged against, a static site and a cron job, all tea-a's.
func blankCensusExtras() []client.Object {
	native := tenantBuildSource("tea-a", blankNativeBuildSource, "native")
	native.Spec.Image, native.Spec.Runtime, native.Spec.Repo = "", "node", "https://github.com/acme/app"
	site := tenantWebApp("tea-a", blankStaticSite, "site")
	site.Spec.Type, site.Spec.Image, site.Spec.Repo, site.Spec.PublishPath = appv1alpha1.TypeStaticSite, "", "https://github.com/acme/site", "dist"
	job := tenantWebApp("tea-a", blankCronJob, "nightly")
	job.Spec.Type, job.Spec.Schedule = appv1alpha1.TypeCronJob, "0 * * * *"
	return []client.Object{native, site, job}
}

// blankArgsFor is blankCallArgs' arguments for op, and for its row of
// argument over them.
func blankArgsFor(op, argument string) map[string]any {
	args := maps.Clone(blankCallArgs[op])
	if args == nil {
		args = map[string]any{}
	}
	maps.Copy(args, blankCallArgs[op+" "+argument])
	return args
}

// blankRefusalNames is the words a refusal names its argument in where they
// are not the argument's own name, keyed as blankUnreachable is: Render's
// sentences, which a tool sharing Render's name answers (ADR006).
var blankRefusalNames = map[string]string{
	// Render's REST Key Value and Postgres creates, relayed (w6/400, w6/415).
	"MCP create_key_value maxmemoryPolicy": "invalid max memory policy",
	"MCP create_key_value persistenceMode": "invalid persistence mode",
	"MCP create_key_value region":          "must be one of [frankfurt, ohio, oregon, singapore, virginia]",
	"MCP create_postgres region":           "must be one of [frankfurt, ohio, oregon, singapore, virginia]",
	// Render's REST service create, relayed (w7/m1100).
	"MCP create_cron_job repo":    "passed in repository URL is invalid",
	"MCP create_static_site repo": "passed in repository URL is invalid",
	"MCP create_web_service repo": "passed in repository URL is invalid",
	// default is type's deprecated alias, so a blank one is a policy that
	// names no type.
	"GraphQL createSandbox networkPolicy.default": "networkPolicy needs a type",
	"MCP spawn_sandbox networkPolicy.default":     "networkPolicy needs a type",
}

// blankUnreachable is each refused row of graphQLBlankArguments and
// blankArguments the census world (newCensusEnv) cannot drive to its
// refusal, keyed "GraphQL <row>" or "MCP <row>", with why. A row that answers
// its 400 fails until it is taken out.
var blankUnreachable = map[string]string{
	"GraphQL attachAgentSession action":                                 "the census world configures no agent sessions",
	"GraphQL createAgentAutomation input.name":                          "the census world has no agent automation store",
	"GraphQL createAgentAutomation input.overlapPolicy":                 "the census world has no agent automation store",
	"GraphQL createAgentAutomation input.template.repo":                 "the census world has no agent automation store",
	"GraphQL createAgentAutomation input.triggers[].schedule.at":        "the census world has no agent automation store",
	"GraphQL createAgentAutomation input.triggers[].schedule.cron":      "the census world has no agent automation store",
	"GraphQL createAgentSession idempotencyKey":                         "the census world configures no agent sessions",
	"GraphQL createAgentSkill input.body":                               "the census world has no agent skill store",
	"GraphQL createAgentSkill input.content":                            "the census world has no agent skill store",
	"GraphQL createAgentSkill input.description":                        "the census world has no agent skill store",
	"GraphQL createAgentSkill input.name":                               "the census world has no agent skill store",
	"GraphQL createObjectAccessKey ownerId":                             "the census world has no secret store for access keys (no OpenBao)",
	"GraphQL createOrganizationWorkspace privacy":                       "the census world's workspace store keeps no organizations or spend limits",
	"GraphQL createOtelIntegration provider":                            "the census world configures no metrics streams",
	"GraphQL createOtelIntegration url":                                 "the census world configures no metrics streams",
	"GraphQL createSandboxGroupCredential input.injection.name":         "the census world has no control-plane or secret store for sandbox group credentials",
	"GraphQL createSandboxSnapshot kind":                                "the census world's one sandbox has ended, and only a running one is snapshotted",
	"GraphQL createSandboxSnapshot name":                                "the census world's one sandbox has ended, and only a running one is snapshotted",
	"GraphQL patchEnvGroupEnvironment expectedRevision":                 "the census world's env group store cannot lock a group's contents, under which the revision is read",
	"GraphQL revokeObjectAccessKey ownerId":                             "the census world has no secret store for access keys (no OpenBao)",
	"GraphQL setObjectBucketPublic ownerId":                             "the census world offers no object storage",
	"GraphQL setPipelineSpendLimit spendLimitUsd":                       "the census world's workspace store keeps no organizations or spend limits",
	"GraphQL steerAgentSession idempotencyKey":                          "the census world configures no agent sessions",
	"GraphQL updateAgentAutomation input.name":                          "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.overlapPolicy":                 "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.template.outputSchema":         "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.template.repo":                 "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.triggers[].schedule.at":        "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.triggers[].schedule.cron":      "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.triggers[].schedule.endsAt":    "the census world has no agent automation store",
	"GraphQL updateAgentAutomation input.triggers[].schedule.runAt":     "the census world has no agent automation store",
	"GraphQL updateAgentSkill input.body":                               "the census world has no agent skill store",
	"GraphQL updateAgentSkill input.content":                            "the census world has no agent skill store",
	"GraphQL updateAgentSkill input.description":                        "the census world has no agent skill store",
	"GraphQL updateAgentSkill input.name":                               "the census world has no agent skill store",
	"GraphQL updateDisk mountPath":                                      "the census world's disks are attached to no service",
	"GraphQL updateDisk name":                                           "the census world's disks are attached to no service",
	"GraphQL updateLogStream setting":                                   "the census world configures no log streams",
	"GraphQL updateOtelIntegration provider":                            "the census world configures no metrics streams",
	"GraphQL updateOtelIntegration url":                                 "the census world configures no metrics streams",
	"GraphQL updateOwnerNotificationSettings input.notificationsToSend": "the census world has no notification settings store",
	"GraphQL updateSandboxGroupCredential input.domain":                 "the census world has no control-plane or secret store for sandbox group credentials",
	"GraphQL updateSandboxGroupCredential input.injection.name":         "the census world has no control-plane or secret store for sandbox group credentials",
	"GraphQL updateSavedSearch name":                                    "the census world has no saved-search store",
	"MCP create_agent_automation name":                                  "the census world has no agent automation store",
	"MCP create_agent_automation overlapPolicy":                         "the census world has no agent automation store",
	"MCP create_agent_automation template.repo":                         "the census world has no agent automation store",
	"MCP create_agent_automation triggers[].schedule.at":                "the census world has no agent automation store",
	"MCP create_agent_automation triggers[].schedule.cron":              "the census world has no agent automation store",
	"MCP create_agent_session idempotencyKey":                           "the census world configures no agent sessions",
	"MCP create_agent_session repo":                                     "the census world configures no agent sessions",
	"MCP create_agent_skill body":                                       "the census world has no agent skill store",
	"MCP create_agent_skill content":                                    "the census world has no agent skill store",
	"MCP create_agent_skill description":                                "the census world has no agent skill store",
	"MCP create_agent_skill name":                                       "the census world has no agent skill store",
	"MCP create_sandbox_group_credential injection.name":                "the census world has no control-plane or secret store for sandbox group credentials",
	"MCP create_sandbox_snapshot kind":                                  "the census world's one sandbox has ended, and only a running one is snapshotted",
	"MCP create_sandbox_snapshot name":                                  "the census world's one sandbox has ended, and only a running one is snapshotted",
	"MCP patch_env_group_environment expectedRevision":                  "the census world's env group store cannot lock a group's contents, under which the revision is read",
	"MCP send_agent_session_message idempotencyKey":                     "the census world configures no agent sessions",
	"MCP spawn_agent_session idempotencyKey":                            "the census world configures no agent sessions",
	"MCP spawn_agent_session repo":                                      "the census world configures no agent sessions",
	"MCP steer_agent_session idempotencyKey":                            "the census world configures no agent sessions",
	"MCP update_agent_automation name":                                  "the census world has no agent automation store",
	"MCP update_agent_automation overlapPolicy":                         "the census world has no agent automation store",
	"MCP update_agent_automation template.repo":                         "the census world has no agent automation store",
	"MCP update_agent_automation triggers[].schedule.at":                "the census world has no agent automation store",
	"MCP update_agent_automation triggers[].schedule.cron":              "the census world has no agent automation store",
	"MCP update_agent_environment networkTier":                          "the census world configures no agent sessions",
	"MCP update_agent_skill body":                                       "the census world has no agent skill store",
	"MCP update_agent_skill content":                                    "the census world has no agent skill store",
	"MCP update_agent_skill description":                                "the census world has no agent skill store",
	"MCP update_agent_skill name":                                       "the census world has no agent skill store",
	"MCP update_disk mountPath":                                         "the census world's disks are attached to no service",
	"MCP update_disk name":                                              "the census world's disks are attached to no service",
	"MCP update_owner_notification_settings notificationsToSend":        "the census world has no notification settings store",
	"MCP update_sandbox_group_credential domain":                        "the census world has no control-plane or secret store for sandbox group credentials",
	"MCP update_sandbox_group_credential injection.name":                "the census world has no control-plane or secret store for sandbox group credentials",
}

// TestEveryRefusedBlankAnswersA400NamingIt is w7/m1092's check that a census
// row is true: each argument graphQLBlankArguments or blankArguments says is
// refused is sent blank on the census world, beside what the call needs, as
// its authorized caller, and must answer a 400 that names it.
func TestEveryRefusedBlankAnswersA400NamingIt(t *testing.T) {
	env := newCensusEnv(t, blankCensusExtras()...)
	mutations := env.schema.MutationType().Fields()
	listed, err := env.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]map[string]any{}
	for _, tool := range listed.Tools {
		raw, _ := json.Marshal(tool.InputSchema)
		var schema map[string]any
		_ = json.Unmarshal(raw, &schema)
		tools[tool.Name] = schema
	}
	refused := map[string]bool{}
	judge := func(key, argument string, a answer, badRequest bool) {
		refused[key] = true
		words, named := blankRefusalNames[key]
		reached := a.refused && badRequest && (namesArgument(a.message, argument) || named && strings.Contains(a.message, words))
		why, unreachable := blankUnreachable[key]
		switch {
		case reached && unreachable:
			t.Errorf("%s answers its 400 now: take it out of blankUnreachable (%s)", key, why)
		case !reached && !unreachable:
			t.Errorf("%s answers %s, not a 400 naming %s: give the call what it needs in blankCallArgs, or say in blankUnreachable why the census world cannot reach it", key, a, argument)
		}
	}
	gqlRows, _ := listedBlankRows(graphQLBlankArguments)
	for _, row := range slices.Sorted(maps.Keys(gqlRows)) {
		if gqlRows[row] != blankRefused {
			continue
		}
		mutation, argument, _ := strings.Cut(row, " ")
		a, badRequest := env.blankMutation(mutation, mutations[mutation], argument)
		judge("GraphQL "+row, argument, a, badRequest)
	}
	mcpRows, _ := listedBlankRows(blankArguments)
	for _, row := range slices.Sorted(maps.Keys(mcpRows)) {
		if mcpRows[row] != blankRefused {
			continue
		}
		tool, argument, _ := strings.Cut(row, " ")
		schema, ok := tools[tool]
		if !ok {
			judge("MCP "+row, argument, answer{refused: true, message: "not listed on /mcp"}, false)
			continue
		}
		path := blankPath(argument)
		args := env.blankValue(tool, "", schema, path).(map[string]any)
		mergeBlankArgs(args, blankArgsFor(tool, argument), path)
		a := env.mcp(tool, args)
		judge("MCP "+row, argument, a, a.refused && !mcpNotA400.MatchString(a.message))
	}
	for key := range blankUnreachable {
		if !refused[key] {
			t.Errorf("%s is in blankUnreachable and is no refused census row", key)
		}
	}
	for key := range blankRefusalNames {
		if !refused[key] {
			t.Errorf("%s is in blankRefusalNames and is no refused census row", key)
		}
	}
}

// mcpNotA400 is a tool's refusal of something other than the call's
// arguments: the store, the row, the caller or the server.
var mcpNotA400 = regexp.MustCompile(`(?i)^(not found|forbidden|unauthorized|conflict|internal error)|not configured|unavailable|not_found`)

// namesArgument reports whether message names argument: its path with the
// list and input markers off, or its last part.
func namesArgument(message, argument string) bool {
	parts := blankPath(strings.TrimPrefix(argument, "input."))
	leaf := regexp.MustCompile(`\b` + regexp.QuoteMeta(parts[len(parts)-1]) + `\b`)
	return leaf.MatchString(message)
}

// mergeBlankArgs adds given to args, keeping the blank argument at path: an
// object on the path takes given's fields beside it.
func mergeBlankArgs(args, given map[string]any, path []string) {
	for name, v := range given {
		if name != path[0] {
			args[name] = v
			continue
		}
		into, ok := args[name].(map[string]any)
		from, isObject := v.(map[string]any)
		if ok && isObject && len(path) > 1 {
			mergeBlankArgs(into, from, path[1:])
		}
	}
}

// blankPath is an argument's path, its list markers off.
func blankPath(argument string) []string {
	return strings.Split(strings.ReplaceAll(argument, "[]", ""), ".")
}

// blankMutation sends mutation with argument blank, and reports whether the
// refusal it answers is a 400.
func (e *censusEnv) blankMutation(mutation string, field *graphql.FieldDefinition, argument string) (answer, bool) {
	e.t.Helper()
	path := blankPath(argument)
	args := map[string]any{}
	var decl, pass []string
	given := blankArgsFor(mutation, argument)
	for _, arg := range field.Args {
		value, set := given[arg.Name()]
		_, required := arg.Type.(*graphql.NonNull)
		switch {
		case arg.Name() == path[0]:
			blank := map[string]any{arg.Name(): e.blankValue(mutation, arg.Name(), arg.Type, path[1:])}
			mergeBlankArgs(blank, given, path)
			value, set = blank[arg.Name()], true
		case !set && required:
			value, set = e.blankValue(mutation, arg.Name(), arg.Type, nil), true
		}
		if set {
			args[arg.Name()] = value
			decl = append(decl, "$"+arg.Name()+": "+arg.Type.String())
			pass = append(pass, arg.Name()+": $"+arg.Name())
		}
	}
	query := "mutation(" + strings.Join(decl, ", ") + ") { " + mutation + "(" + strings.Join(pass, ", ") + ")" + gqlSelection(field.Type) + " }"
	res := graphql.Do(graphql.Params{Schema: *e.schema, RequestString: query, VariableValues: args, Context: e.ctx})
	if len(res.Errors) == 0 {
		return answer{}, false
	}
	return answer{refused: true, status: "gql", message: res.Errors[0].Message},
		errors.Is(resolverError(res.Errors[0].OriginalError()), core.ErrBadRequest)
}

// blankValue is a value of t, a GraphQL input type or a JSON schema, for the
// argument name of op: blank where blank is an empty path, and otherwise
// with every required field, and the one blank names next.
func (e *censusEnv) blankValue(op, name string, t any, blank []string) any {
	if blank != nil && len(blank) == 0 {
		return ""
	}
	if nonNull, ok := t.(*graphql.NonNull); ok {
		t = nonNull.OfType
	}
	switch x := t.(type) {
	case *graphql.List:
		return []any{e.blankValue(op, name, x.OfType, blank)}
	case *graphql.InputObject:
		out := map[string]any{}
		for field, f := range x.Fields() {
			_, required := f.Type.(*graphql.NonNull)
			switch {
			case len(blank) > 0 && field == blank[0]:
				out[field] = e.blankValue(op, field, f.Type, blank[1:])
			case required:
				out[field] = e.blankValue(op, field, f.Type, nil)
			}
		}
		return out
	case *graphql.Enum:
		return gqlSampleLiteral(x)
	case *graphql.Scalar:
		switch x.Name() {
		case "Int":
			return 1
		case "Float":
			return 1.0
		case "Boolean":
			return false
		}
		return e.blankGuess(op, name)
	case map[string]any:
		if enum, ok := x["enum"].([]any); ok && len(enum) > 0 {
			return enum[0]
		}
		types := schemaTypes(x)
		switch {
		case slices.Contains(types, "object"):
			out := map[string]any{}
			required, _ := x["required"].([]any)
			properties, _ := x["properties"].(map[string]any)
			for field, p := range properties {
				switch {
				case len(blank) > 0 && field == blank[0]:
					out[field] = e.blankValue(op, field, p, blank[1:])
				case slices.Contains(required, any(field)):
					out[field] = e.blankValue(op, field, p, nil)
				}
			}
			return out
		case slices.Contains(types, "array"):
			return []any{e.blankValue(op, name, x["items"], blank)}
		case slices.Contains(types, "integer"), slices.Contains(types, "number"):
			return 1
		case slices.Contains(types, "boolean"):
			return false
		}
		return e.blankGuess(op, name)
	}
	return e.blankGuess(op, name)
}

// blankGuess is a text value for the argument name of op that the census
// world holds: the id of its row of the kind name or op names.
func (e *censusEnv) blankGuess(op, name string) string {
	switch strings.ToLower(name) {
	case "id", "resourceid":
		return e.censusID(op)
	case "serviceid":
		return "srv-aaaaaaaaaaaaaaaaaaaa"
	case "ownerid", "workspaceid":
		return "tea-a"
	case "repo", "repourl":
		return "https://github.com/acme/app"
	case "image", "imageurl":
		return "nginx:1"
	case "name":
		return "census"
	case "key":
		return "KEY"
	case "userid":
		return "user-2"
	case "email":
		return "member@example.com"
	case "runtime":
		return "docker"
	case "savemode":
		return "save_only"
	case "schedule":
		return "*/5 * * * *"
	case "version":
		return "16"
	}
	for _, kind := range e.censusKinds() {
		if strings.EqualFold(name, kind.arg) {
			return kind.id
		}
	}
	return "x"
}

// censusID is the census row op acts on, by the kind its name says.
func (e *censusEnv) censusID(op string) string {
	folded := strings.ToLower(strings.ReplaceAll(op, "_", ""))
	for _, kind := range e.censusKinds() {
		if strings.Contains(folded, kind.op) {
			return kind.id
		}
	}
	return "srv-aaaaaaaaaaaaaaaaaaaa"
}

// censusKinds is the census world's rows by the argument that names one and
// the word an operation on one carries, a longer word before one it holds.
func (e *censusEnv) censusKinds() []struct{ arg, op, id string } {
	return []struct{ arg, op, id string }{
		{"keyValueId", "keyvalue", e.fixture["kv-1"]},
		{"postgresId", "postgres", e.fixture["pg-1"]},
		{"databaseId", "database", e.fixture["pg-1"]},
		{"buildSourceId", "buildsource", e.fixture["bds-1"]},
		{"buildSourceId", "build", e.fixture["bds-1"]},
		{"blueprintId", "blueprint", e.fixture["blp-1"]},
		{"sandboxGroupId", "sandboxgroup", e.fixture["sbg-1"]},
		{"sandboxId", "sandbox", e.fixture["sbx-1"]},
		{"webhookId", "webhook", e.fixture["whk-1"]},
		{"envGroupId", "envgroup", e.fixture["evg-shared"]},
		{"environmentId", "environment", e.fixture["evm-1"]},
		{"projectId", "project", e.fixture["prj-1"]},
		{"diskId", "disk", e.fixture["dsk-data"]},
		{"registryCredentialId", "registrycredential", e.fixture["rgc-hub"]},
	}
}
