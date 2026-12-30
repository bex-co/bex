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

package secrets

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the env-vars MCP fragment. These are bex extensions named after
// Render's env-vars REST noun, and every tool delegates to the same Service
// method REST/GraphQL call.
//
// The exceptions are update_environment_variables and
// list_environment_variables: Render's own tools, kept 1:1 with
// render-oss/render-mcp-server (pkg/service/tools.go).

type serviceEnvArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"resume after this cursor (the cursor of the previous list_env_vars result); omit for the first page"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"maximum variables to return (1-100); omit for the complete list"`
}

type serviceSecretFilesArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"resume after this cursor (the cursor of the previous list_secret_files result); omit for the first page"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"maximum secret files to return (1-100); omit for the complete list"`
}

type envVarKeyArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Key       string `json:"key" jsonschema:"the environment variable name"`
}

type setEnvVarsArgs struct {
	ServiceID string           `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	EnvVars   []envVarWriteArg `json:"envVars" jsonschema:"the complete desired set of value-or-generate variables (replace semantics)"`
}

type envVarWriteArg struct {
	Key           string  `json:"key" jsonschema:"the environment variable name"`
	Value         *string `json:"value,omitempty" jsonschema:"the value to set, empty included; omit when generateValue is true"`
	GenerateValue bool    `json:"generateValue,omitempty" jsonschema:"mint a base64-encoded 256-bit value server-side; cannot be combined with value"`
}

// updateEnvironmentVariablesArgs is Render's update_environment_variables input:
// no generateValue, and both key and value are required strings.
type updateEnvironmentVariablesArgs struct {
	ServiceID string                 `json:"serviceId" jsonschema:"The ID of the service to update"`
	Replace   bool                   `json:"replace,omitempty" jsonschema:"Whether to replace all existing environment variables with the provided list, or merge with the existing ones. Defaults to false."`
	EnvVars   []renderEnvVarInputArg `json:"envVars" jsonschema:"The list of environment variables to update or set for the service."`
	// Deploy is Render's optional deploy (render-mcp-server #293, pinned at
	// aad66ef by w5/m774): absent or true saves and deploys, false saves
	// without deploying.
	Deploy *bool `json:"deploy,omitempty" jsonschema:"Whether to trigger a deploy after saving the variables. Defaults to true. When false, the new values take effect on the service's next deploy."`
}

// listEnvironmentVariablesArgs is Render's list_environment_variables input
// (render-mcp-server #295, w5/205).
type listEnvironmentVariablesArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"The ID of the service. Use list_services to find it. Postgres and Key Value IDs are not accepted."`
}

// envVarKeysResult is Render's list_environment_variables answer: the service
// id as the call passed it and its variable names, sorted. It never carries a
// value.
type envVarKeysResult struct {
	Keys      []string `json:"keys"`
	ServiceID string   `json:"serviceId"`
}

type renderEnvVarInputArg struct {
	Key   string `json:"key" jsonschema:"The name of the environment variable"`
	Value string `json:"value" jsonschema:"The value of the environment variable"`
}

type setEnvVarArgs struct {
	ServiceID     string  `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Key           string  `json:"key" jsonschema:"the environment variable name"`
	Value         *string `json:"value,omitempty" jsonschema:"the value to set, empty included; omit when generateValue is true"`
	GenerateValue bool    `json:"generateValue,omitempty" jsonschema:"mint a base64-encoded 256-bit value server-side; cannot be combined with value"`
}

type envVarsResult struct {
	EnvVars []EnvVarView `json:"envVars"`
	Cursor  string       `json:"cursor,omitempty"`
}

type deleteEnvVarResult struct {
	Deleted bool `json:"deleted"`
}

type secretFileNameArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Name      string `json:"name" jsonschema:"the secret file name (mounted at /etc/secrets/<name>)"`
}

type setSecretFileArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	Name      string `json:"name" jsonschema:"the secret file name (mounted at /etc/secrets/<name>)"`
	Content   string `json:"content" jsonschema:"the file contents"`
}

type secretFilesResult struct {
	SecretFiles []SecretFileName `json:"secretFiles"`
	Cursor      string           `json:"cursor,omitempty"`
}

type deleteSecretFileResult struct {
	Deleted bool `json:"deleted"`
}

type patchEnvironmentArgs struct {
	ServiceID           string            `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	EnvVars             []EnvVarPatch     `json:"envVars,omitempty" jsonschema:"sparse environment-variable set, generate, or delete operations"`
	SecretFiles         []SecretFilePatch `json:"secretFiles,omitempty" jsonschema:"sparse secret-file set or delete operations"`
	SaveMode            SaveMode          `json:"saveMode" jsonschema:"save_only projects configuration without a rollout; deploy rolls exactly once; rebuild rebuilds from source once, recorded as a configuration change. A build source (bds- id) takes save_only, or rebuild, which saves and starts one build of it"`
	ExpectedEnvRevision *string           `json:"expectedEnvRevision,omitempty" jsonschema:"optional opaque revision from list_env_vars, get_env_var, or patch_service_environment; when set, exactly one ordinary env value update is allowed"`
}

// envVarKeysServiceID trims raw and refuses, before the lookup, a blank id and
// a Postgres or Key Value id (matching Render's dpg-/red- prefix check,
// including Render-format IDs with w-z or short suffixes, w9/m801 / w31/510)
// with Render's sentences alone, as its list_environment_variables does
// (pkg/service/repo.go ListEnvVarKeys).
func envVarKeysServiceID(raw string) (string, error) {
	id, err := mcputil.ServiceID(raw)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(id, "dpg-") || strings.HasPrefix(id, "red-") {
		return "", core.BadRequestSentence(id + " is a Postgres database or Key Value instance, not a service. " +
			"Pass the ID of a service from list_services")
	}
	// Render's tool lists a service's env var names only, matching REST
	// GET /v1/services/{id}/env-vars and update_environment_variables; a
	// build source's variables must not be resolved via s.envScope under
	// KeyServicesEnv (w9/m801, w31/499).
	if strings.HasPrefix(id, "bds-") {
		return "", fmt.Errorf("%w: list_environment_variables lists a service's variables; list a build source's variables with list_env_vars", core.ErrBadRequest)
	}
	return id, nil
}

// updateEnvVarsServiceID trims raw and refuses, before any lookup, a blank id
// or a build-source id (bds-…): Render's update_environment_variables updates
// a service, matching list_environment_variables and REST
// PUT /v1/services/{id}/env-vars (w36/m835 t001).
func updateEnvVarsServiceID(raw string) (string, error) {
	id, err := mcputil.ServiceID(raw)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(id, "bds-") {
		return "", fmt.Errorf("%w: update_environment_variables updates a service; save a build source's variables with patch_service_environment", core.ErrBadRequest)
	}
	return id, nil
}

// MissingUpdatedService is the 404 update_environment_variables relays for id,
// which names no service: that of the first read Render's handler makes
// (render-mcp-server pkg/service/tools.go updateEnvVars), the service's
// variables, to merge the new ones into them, or with replace the service.
func MissingUpdatedService(id string, replace bool) string {
	if replace {
		return mcputil.MissingService(id)
	}
	return mcputil.MissingVariablesService(id)
}

// environmentMCPError keeps the same stable domain code visible when the MCP
// SDK serializes an error to text. REST exposes code and GraphQL exposes
// extensions.code; without this wrapper MCP would retain only Error().
// RegisterMCP adds the env-var tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "patch_service_environment",
		Title:       "Patch service environment variables and files",
		Description: "Apply one sparse env-var and secret-file patch without returning secret material; save_only causes no rollout, deploy rolls the service once, and rebuild saves and rebuilds it once (on a build source, starts one build). The result names the deploy (deployId) or build (buildId) the save started.",
		InputSchema: mcputil.InputSchema[patchEnvironmentArgs](mcputil.NullableEnvVarValue("envVars"), mcputil.NullableSecretFileContent("secretFiles")),
	}, mcputil.Scoped(s.envScope, func(in patchEnvironmentArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in patchEnvironmentArgs) (*mcp.CallToolResult, EnvironmentPatchResult, error) {
		result, err := s.PatchEnvironment(ctx, in.ServiceID, EnvironmentPatch{EnvVars: in.EnvVars, SecretFiles: in.SecretFiles, SaveMode: in.SaveMode, ExpectedEnvRevision: in.ExpectedEnvRevision})
		return nil, result, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_env_vars",
		Title:       "List environment variables",
		Description: "List a service's environment variables (key/value), sorted by key.",
		InputSchema: mcputil.InputSchema[serviceEnvArgs](),
	}, mcputil.Scoped(s.envScope, func(in serviceEnvArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceEnvArgs) (*mcp.CallToolResult, envVarsResult, error) {
		// Authorize before judging the limit, like the sibling lists: an
		// unauthorized caller reads the authz refusal, never the limit's
		// 400. The As seam in the head keeps the verb the service call
		// recorded.
		sctx, a, storeName, err := s.authorizeEnvPage(ctx, AuditVerbListEnvVarsPage, in.ServiceID)
		if err != nil {
			return nil, envVarsResult{}, err
		}
		limit, limitSet, err := core.ZeroEveryRow.OptionalPageLimit(in.Limit)
		if err != nil {
			return nil, envVarsResult{}, err
		}
		vars, a, err := s.listEnvVarsPageFetched(sctx, a, storeName, in.Cursor, limit, true, true)
		if err != nil {
			return nil, envVarsResult{}, err
		}
		s.recordValuesViewed(sctx, a)
		result := envVarsResult{EnvVars: vars}
		if (limitSet || in.Cursor != "") && len(vars) > 0 {
			result.Cursor = vars[len(vars)-1].Key
		}
		return nil, result, nil
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_environment_variables",
		Title: "List environment variable names",
		Description: "List the names of the environment variables set on a service. " +
			"Returns key names only, never values, so it is safe for read-only audits and " +
			"for checking whether a required key is set before a deploy. Variables that come " +
			"from linked environment groups are not included. To check or copy a value, ask " +
			"the user to look in the bex Dashboard. Before changing a variable, use this to " +
			"confirm its exact name, then call update_environment_variables without replace " +
			"so the other variables are kept.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listEnvironmentVariablesArgs) (*mcp.CallToolResult, envVarKeysResult, error) {
		id, err := envVarKeysServiceID(in.ServiceID)
		if err != nil {
			if authErr := s.AuthorizeAs(ctx, "secrets.ListEnvVarNames", core.RelCanViewSensitive); authErr != nil {
				return nil, envVarKeysResult{}, authErr
			}
			return nil, envVarKeysResult{}, err
		}
		// Names only: no value is read, so no value view is recorded.
		keys, err := s.ListEnvVarNames(ctx, id)
		if err != nil {
			return nil, envVarKeysResult{}, mcputil.RelayedMissing(err, mcputil.MissingService(id))
		}
		return nil, envVarKeysResult{Keys: keys, ServiceID: id}, nil
	}, func(in listEnvironmentVariablesArgs) error {
		// With no workspace selected (w37/m971), Render's handler refuses the
		// id before it reads the workspace, with no check of the caller first.
		_, err := envVarKeysServiceID(in.ServiceID)
		return err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_env_var",
		Title:       "Get environment variable",
		Description: "Get one environment variable of a service by key (the bare key/value).",
	}, mcputil.Scoped(s.envScope, func(in envVarKeyArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in envVarKeyArgs) (*mcp.CallToolResult, EnvVarView, error) {
		v, err := s.GetEnvVar(ctx, in.ServiceID, in.Key)
		return nil, v, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "update_env_vars",
		Title:       "Replace environment variables",
		Description: "Replace a service's whole environment-variable set and return the new set: every variable missing from envVars is removed. To add or change some variables and keep the rest, use update_environment_variables or set_env_var. The service is deployed to pick up the change.",
		InputSchema: mcputil.InputSchema[setEnvVarsArgs](mcputil.NullableEnvVarValue("envVars")),
	}, mcputil.Scoped(s.envScope, func(in setEnvVarsArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in setEnvVarsArgs) (*mcp.CallToolResult, envVarsResult, error) {
		writes := make([]EnvVarView, 0, len(in.EnvVars))
		for _, v := range in.EnvVars {
			writes = append(writes, EnvVarView{Key: v.Key, Value: ptr.Deref(v.Value, ""), ValueSet: v.Value != nil, Generate: v.GenerateValue})
		}
		vars, err := s.SetEnvVars(ctx, in.ServiceID, writes)
		return nil, envVarsResult{EnvVars: vars}, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "update_environment_variables",
		Title: "Update environment variables",
		Description: "Update environment variables for a service, then deploy it. " +
			"By default, environment variables passed in will be merged with the service's " +
			"existing environment variables. This makes it safe to update environment variables " +
			"without pulling the existing ones into the MCP host's context. " +
			"To replace all existing environment variables, set the 'replace' parameter to 'true'. " +
			"By default this tool triggers a deploy of the service's latest commit on its configured branch, " +
			"even when autoDeploy is off, and returns that deploy so you can follow it with get_deploy. " +
			"Do not call trigger_deploy afterwards; that queues a second deploy. " +
			"Set 'deploy' to false to save the variables without deploying, for example to batch several " +
			"changes into one later deploy. Saved values apply only to deploys started after the save.",
		Annotations: &mcp.ToolAnnotations{
			DestructiveHint: new(true),
			OpenWorldHint:   new(true),
		},
		InputSchema: mcputil.InputSchema[updateEnvironmentVariablesArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateEnvironmentVariablesArgs) (*mcp.CallToolResult, any, error) {
		saveMode := SaveModeRebuild
		if in.Deploy != nil && !*in.Deploy {
			saveMode = SaveModeOnly
		}
		if saveMode != SaveModeOnly {
			if err := s.RequireKeyGrant(ctx, core.KeyDeploysRun); err != nil {
				return nil, nil, err
			}
		}
		id, err := updateEnvVarsServiceID(in.ServiceID)
		if err != nil {
			if authErr := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), "secrets.PatchEnvironment", core.RelCanCreate); authErr != nil {
				return nil, nil, authErr
			}
			return nil, nil, err
		}
		result, err := s.PatchEnvironment(ctx, id, EnvironmentPatch{
			EnvVars: lastWins(in.EnvVars), Replace: in.Replace, SaveMode: saveMode,
			clampNonBuildableRebuild: saveMode == SaveModeRebuild,
		})
		if err != nil {
			return nil, nil, mcputil.RelayedMissingKind(refusalAsSent(err, in.EnvVars), "service", MissingUpdatedService(id, in.Replace))
		}
		if saveMode == SaveModeOnly { // Render's sentence for deploy:false (#293)
			return mcputil.RenderPlainText("Environment variables updated. No deploy was triggered; " +
				"the new values take effect on the service's next deploy.")
		}
		text, isError := "Environment variables updated. A new deploy has been triggered to pick up the changes.\n\n"+
			"Response from deploying service: "+string(result.Deploy), false
		switch {
		case !result.RolledOut: // saved, but the deploy did not start (suspended, billing, …)
			text, isError = result.RolloutError, true
			if text == "" {
				text = "Environment variables updated, but the deploy to pick up the changes could not be started."
			}
		case result.Deploy == nil:
			text = "Environment variables updated. A deploy was requested to pick up the changes; " +
				"the request was accepted but the deploy has not been created yet. " +
				"Use list_deploys to check on the service's deploys."
		}
		return &mcp.CallToolResult{IsError: isError, Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
	}, func(in updateEnvironmentVariablesArgs) error {
		_, err := updateEnvVarsServiceID(in.ServiceID)
		return err
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "set_env_var",
		Title:       "Set environment variable",
		Description: "Add or update one environment variable of a service (merged into the existing set, not a replace); the service is deployed to pick up the change.",
		InputSchema: mcputil.InputSchema[setEnvVarArgs](mcputil.NullableProps("value")),
	}, mcputil.Scoped(s.envScope, func(in setEnvVarArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in setEnvVarArgs) (*mcp.CallToolResult, EnvVarView, error) {
		v, err := s.SetEnvVar(ctx, in.ServiceID, in.Key, EnvVarWrite{Value: ptr.Deref(in.Value, ""), ValueSet: in.Value != nil, GenerateValue: in.GenerateValue})
		return nil, v, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_env_var",
		Title:       "Delete environment variable",
		Description: "Remove one environment variable from a service by key; the service is deployed to pick up the change.",
	}, mcputil.Scoped(s.envScope, func(in envVarKeyArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in envVarKeyArgs) (*mcp.CallToolResult, deleteEnvVarResult, error) {
		err := s.DeleteEnvVar(ctx, in.ServiceID, in.Key)
		return nil, deleteEnvVarResult{Deleted: err == nil}, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_secret_files",
		Title:       "List secret files",
		Description: "List a service's secret files (names only), sorted by name. Files are mounted read-only at /etc/secrets/<name>.",
		InputSchema: mcputil.InputSchema[serviceSecretFilesArgs](),
	}, mcputil.Scoped(s.envScope, func(in serviceSecretFilesArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in serviceSecretFilesArgs) (*mcp.CallToolResult, secretFilesResult, error) {
		// Authorize before judging the limit, like the sibling lists: an
		// unauthorized caller reads the authz refusal, never the limit's
		// 400. The As seam in the head keeps the verb the service call
		// recorded.
		sctx, _, storeName, err := s.authorizeEnvPage(ctx, AuditVerbListSecretFilesPage, in.ServiceID)
		if err != nil {
			return nil, secretFilesResult{}, err
		}
		limit, limitSet, err := core.ZeroEveryRow.OptionalPageLimit(in.Limit)
		if err != nil {
			return nil, secretFilesResult{}, err
		}
		files, err := s.listSecretFilesPageFetched(sctx, storeName, in.Cursor, limit, true)
		if err != nil {
			return nil, secretFilesResult{}, err
		}
		result := secretFilesResult{SecretFiles: files}
		if (limitSet || in.Cursor != "") && len(files) > 0 {
			result.Cursor = files[len(files)-1].Name
		}
		return nil, result, nil
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_secret_file",
		Title:       "Get secret file",
		Description: "Get one secret file of a service by name, including its contents.",
	}, mcputil.Scoped(s.envScope, func(in secretFileNameArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in secretFileNameArgs) (*mcp.CallToolResult, SecretFileView, error) {
		f, err := s.GetSecretFile(ctx, in.ServiceID, in.Name)
		return nil, f, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "set_secret_file",
		Title:       "Set secret file",
		Description: "Add or update one secret file of a service (mounted at /etc/secrets/<name>); the service is deployed to pick up the change.",
	}, mcputil.Scoped(s.envScope, func(in setSecretFileArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in setSecretFileArgs) (*mcp.CallToolResult, SecretFileView, error) {
		f, err := s.SetSecretFile(ctx, in.ServiceID, in.Name, in.Content)
		return nil, f, err
	}))

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "delete_secret_file",
		Title:       "Delete secret file",
		Description: "Remove one secret file from a service by name; the service is deployed to pick up the change.",
	}, mcputil.Scoped(s.envScope, func(in secretFileNameArgs) string { return in.ServiceID }, func(ctx context.Context, _ *mcp.CallToolRequest, in secretFileNameArgs) (*mcp.CallToolResult, deleteSecretFileResult, error) {
		err := s.DeleteSecretFile(ctx, in.ServiceID, in.Name)
		return nil, deleteSecretFileResult{Deleted: err == nil}, err
	}))
}

// lastWins turns Render's envVars list into set operations, a later duplicate
// key overriding an earlier one as in Render's merge map (the patch itself
// refuses duplicates).
func lastWins(vars []renderEnvVarInputArg) []core.EnvVarPatch {
	at := make(map[string]int, len(vars))
	ops := make([]core.EnvVarPatch, 0, len(vars))
	for _, v := range vars {
		key := strings.TrimSpace(v.Key)
		if i, seen := at[key]; seen {
			ops[i].Value = v.Value
			continue
		}
		at[key] = len(ops)
		ops = append(ops, core.EnvVarPatch{Key: key, Value: v.Value, ValueSet: true})
	}
	return ops
}

// refusalAsSent is err for the list the call sent. The patch names a refused
// key by its index in what lastWins left, which an earlier duplicate moves; the
// first bad key is the same entry in both.
func refusalAsSent(err error, vars []renderEnvVarInputArg) error {
	if !errors.Is(err, core.ErrBadRequest) {
		return err
	}
	for i, v := range vars {
		if bad := core.CheckEnvKeyAt(i, strings.TrimSpace(v.Key)); bad != nil {
			return bad
		}
	}
	return err
}
