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

package envgroups

import (
	"cmp"
	"context"
	"errors"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/id"
)

// graphql.go is the env-groups GraphQL fragment. Types carry distinct names
// (EnvGroupVar/EnvGroupSecretFile, not the apps feature's EnvVar/SecretFile) so
// the single merged schema has no duplicate-type collision. Group list/detail
// reads are keys/names-only, and empty, with no revision, for a caller who may
// not read the group's values (namesShown); the top-level per-value
// queries reveal sensitive values on demand. Mutations return a success
// boolean except create/rename/move/clone, which answer the group as a read.

var envGroupVarGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnvGroupVar",
	Fields: graphql.Fields{
		"key":   gqlutil.StrField(func(v EnvVarView) any { return v.Key }),
		"value": gqlutil.StrField(func(v EnvVarView) any { return v.Value }),
	},
})

var envGroupFileGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnvGroupSecretFile",
	Fields: graphql.Fields{
		"name":    gqlutil.StrField(func(f SecretFileView) any { return f.Name }),
		"content": gqlutil.StrField(func(f SecretFileView) any { return f.Content }),
	},
})

var envGroupGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnvGroup",
	Fields: graphql.Fields{
		"id":            gqlutil.StrField(func(g EnvGroupView) any { return g.ID }),
		"name":          gqlutil.StrField(func(g EnvGroupView) any { return g.Name }),
		"ownerId":       gqlutil.StrField(func(g EnvGroupView) any { return g.OwnerID }),
		"environmentId": gqlutil.OptionalStrField(func(g EnvGroupView) any { return g.EnvironmentID }),
		"serviceLinks":  gqlutil.StrsField(func(g EnvGroupView) any { return g.ServiceLinks }),
		"envVars":       gqlutil.Typed(graphql.NewList(envGroupVarGQLType), func(g EnvGroupView) any { return g.EnvVars }),
		"secretFiles":   gqlutil.Typed(graphql.NewList(envGroupFileGQLType), func(g EnvGroupView) any { return g.SecretFiles }),
		"createdAt":     gqlutil.StrField(func(g EnvGroupView) any { return g.CreatedAt }),
		"updatedAt":     gqlutil.StrField(func(g EnvGroupView) any { return g.UpdatedAt }),
		"revision":      gqlutil.StrField(func(g EnvGroupView) any { return g.Revision }),
		"availability":  gqlutil.StrField(func(g EnvGroupView) any { return g.Availability }),
	},
})

var envGroupVarInputGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "EnvGroupVarInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"key":           &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"value":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"generateValue": &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
	},
})

var envGroupFileInputGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "EnvGroupSecretFileInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":    &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"content": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

var envGroupVarPatchGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "EnvGroupVarPatchInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"key":           &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"fromKey":       &graphql.InputObjectFieldConfig{Type: graphql.String},
		"value":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"generateValue": &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
		"delete":        &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
	},
})

var envGroupFilePatchGQLType = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "EnvGroupSecretFilePatchInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"fromName": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"content":  &graphql.InputObjectFieldConfig{Type: graphql.String},
		"delete":   &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
	},
})

var envGroupPatchResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnvGroupEnvironmentPatchResult",
	Fields: graphql.Fields{
		"envVarKeys":         gqlutil.StrsField(func(r EnvironmentPatchResult) any { return r.EnvVarKeys }),
		"secretFileNames":    gqlutil.StrsField(func(r EnvironmentPatchResult) any { return r.SecretFileNames }),
		"revision":           gqlutil.StrField(func(r EnvironmentPatchResult) any { return r.Revision }),
		"affectedServiceIds": gqlutil.StrsField(func(r EnvironmentPatchResult) any { return r.AffectedServiceIDs }),
		"failedServiceIds":   gqlutil.StrsField(func(r EnvironmentPatchResult) any { return r.FailedServiceIDs }),
		"pendingServiceIds":  gqlutil.StrsField(func(r EnvironmentPatchResult) any { return r.PendingServiceIDs }),
		"rolledOut":          gqlutil.BoolField(func(r EnvironmentPatchResult) any { return r.RolledOut }),
		// Null when it has nothing to say, never "", as EnvGroupLinkResult's.
		"rolloutError": gqlutil.OptionalStrField(func(r EnvironmentPatchResult) any { return r.RolloutError }),
	},
})

// envGroupLinkResultGQLType is what a link or unlink started (LinkStarted),
// which the dashboard opens as Render's does (w4/773), and why the rebuild it
// asked for did not start (w4/777). Each field is null when it has nothing to
// say, never "".
var envGroupLinkResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnvGroupLinkResult",
	Fields: graphql.Fields{
		"deployId":     gqlutil.OptionalStrField(func(r linkResult) any { return r.DeployID }),
		"buildId":      gqlutil.OptionalStrField(func(r linkResult) any { return r.BuildID }),
		"rolloutError": gqlutil.OptionalStrField(func(r linkResult) any { return r.RolloutError }),
	},
})

// linkResult is EnvGroupLinkResult's value: LinkStarted's ids and
// RolloutError, the refusal of the rebuild a link or unlink asked for once
// the change itself stood.
type linkResult struct {
	DeployID, BuildID, RolloutError string
}

// linkAnswer is a link's or unlink's GraphQL answer. A change that stood but
// whose rebuild was refused answers the change with the refusal beside it, as
// a rebuild save answers its rolloutError, so the dashboard reads Render's
// "Linked … We weren't able to trigger a deploy. <reason>" and not a refused
// link (w4/777). Render's dashboard gives that warning only for a refusal it
// has a reason for, and "We weren't able to link …" for anything else, so a
// refusal with no public message stays the call's error. REST and MCP answer
// the refusal as the error either way.
func linkAnswer(started LinkStarted, err error) (any, error) {
	answer := linkResult{DeployID: started.DeployID, BuildID: started.BuildID}
	var refused *rebuildRefusedError
	if errors.As(err, &refused) && core.IsPublicError(refused.err) {
		answer.RolloutError = refused.Error()
		return answer, nil
	}
	if err != nil {
		return nil, err
	}
	return answer, nil
}

func varsFromArgs(raw []any) []EnvVarView {
	vars := make([]EnvVarView, 0, len(raw))
	for _, r := range raw {
		m, ok := r.(map[string]any)
		if !ok {
			continue
		}
		ev := EnvVarView{}
		if k, ok := m["key"].(string); ok {
			ev.Key = k
		}
		if v, ok := m["value"].(string); ok {
			ev.Value = v
			ev.ValueSet = true
		}
		if generate, ok := m["generateValue"].(bool); ok {
			ev.GenerateValue = generate
		}
		vars = append(vars, ev)
	}
	return vars
}

func createVarsFromArgs(raw any) []CreateEnvVarInput {
	items, _ := raw.([]any)
	vars := make([]CreateEnvVarInput, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		generate, _ := m["generateValue"].(bool)
		_, valueSet := m["value"]
		vars = append(vars, CreateEnvVarInput{
			Key: gqlutil.Str(m, "key"), Value: gqlutil.Str(m, "value"), ValueSet: valueSet, GenerateValue: generate,
		})
	}
	return vars
}

func createFilesFromArgs(raw any) []SecretFileView {
	items, _ := raw.([]any)
	files := make([]SecretFileView, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		// Presence is tracked, as filePatchesFromArgs does: an explicit "" is
		// a real empty file, while a missing content is refused by the create
		// validation. The GraphQL input type already requires content, so this
		// only states the contract the service enforces.
		content, contentSet := m["content"].(string)
		files = append(files, SecretFileView{Name: gqlutil.Str(m, "name"), Content: content, ContentSet: contentSet})
	}
	return files
}

func envVarPatchesFromArgs(raw any) []EnvVarPatch {
	items, _ := raw.([]any)
	out := make([]EnvVarPatch, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		generate, _ := m["generateValue"].(bool)
		remove, _ := m["delete"].(bool)
		_, valueSet := m["value"]
		out = append(out, EnvVarPatch{
			Key: gqlutil.Str(m, "key"), FromKey: gqlutil.Str(m, "fromKey"),
			Value: gqlutil.Str(m, "value"), ValueSet: valueSet, GenerateValue: generate, Delete: remove,
		})
	}
	return out
}

func filePatchesFromArgs(raw any) []SecretFilePatch {
	items, _ := raw.([]any)
	out := make([]SecretFilePatch, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		remove, _ := m["delete"].(bool)
		content, contentSet := m["content"].(string)
		out = append(out, SecretFilePatch{
			Name: gqlutil.Str(m, "name"), FromName: gqlutil.Str(m, "fromName"),
			Content: content, ContentSet: contentSet, Delete: remove,
		})
	}
	return out
}

// GraphQLQuery returns the env-group read fields. envGroups' ownerId (w6/m24)
// names the workspace to list; omitted means the caller's default workspace.
// Render's name/environment/timestamp list filters stay REST-only, matching the
// Environments dialect; GraphQL retains its native owner + paging contract.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"envGroups": &graphql.Field{
			Type: graphql.NewList(envGroupGQLType),
			Args: gqlutil.ListFilterArgs(gqlutil.PageArgs(graphql.FieldConfigArgument{
				"ownerId":       gqlutil.Arg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			})),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize-first head, like the deploy, jobs and audit lists:
				// the list's workspace is authorized before the limit is
				// judged, so an unauthorized caller reads the authz refusal,
				// never the limit's 400.
				filter := singleOwnerFilter(gqlutil.Str(p.Args, "ownerId"))
				bound, _, err := s.authorizeGroupsList(p.Context, filter)
				if err != nil {
					return nil, err
				}
				if _, _, err := gqlutil.PageLimitRange(p.Args, core.ZeroEveryRow); err != nil {
					return nil, err
				}
				rows, err := gqlutil.ListFilterOf(p.Args, core.FilterFieldTimes)
				if err != nil {
					return nil, err
				}
				filter.Names, filter.EnvironmentIDs = rows.Names, core.ListValues(gqlutil.StringList(p.Args["environmentId"]))
				// Match on the storage spelling, as REST's head does: the public
				// evm- alias every view answers with names the same environment
				// as its env- key.
				for i, environmentID := range filter.EnvironmentIDs {
					filter.EnvironmentIDs[i] = id.EnvironmentStorageID(environmentID)
				}
				filter.CreatedBefore, filter.CreatedAfter = rows.Created.Before, rows.Created.After
				filter.UpdatedBefore, filter.UpdatedAfter = rows.Updated.Before, rows.Updated.After
				groups, err := s.listEnvGroupsFilteredFetched(bound, filter)
				if err != nil {
					return nil, err
				}
				page, err := gqlutil.PageByID(p, core.ZeroEveryRow, groups, func(group EnvGroupView) string { return group.ID }, id.EnvGroup)
				if err != nil {
					return nil, err
				}
				shown := s.namesShown(p.Context)
				for i := range page {
					if !shown(page[i]) {
						page[i] = withheld(page[i])
					}
				}
				return page, nil
			},
		},
		"envGroup": gqlutil.IDVerb(envGroupGQLType, func(ctx context.Context, id string) (EnvGroupView, error) {
			return s.shown(ctx)(s.GetEnvGroup(ctx, id))
		}),
		// envGroupActions projects the group's restricted verbs' decisions
		// (ADR087; w4/m594): revealing its values, changing them and deleting
		// it, Admin-only in a protected environment. A bex extension.
		"envGroupActions":    gqlutil.OwnedIDVerb(gqlutil.ActionDecisionsOut, s.ActionCapabilities),
		"envGroupVar":        gqlutil.ArgMutation(envGroupVarGQLType, "key", s.GetEnvGroupVar),
		"envGroupSecretFile": gqlutil.ArgMutation(envGroupFileGQLType, "name", s.GetEnvGroupFile),
	}
}

// GraphQLMutation returns the env-group write mutations.
func (s *Service) GraphQLMutation() graphql.Fields {
	// A build source's bds- id links its build-time groups through these
	// serviceId verbs (ADR097); a carrier's links are staged unless the
	// caller asks to rebuild it.
	return gqlutil.ScopeArg(s.graphQLMutation(), "serviceId", s.ScopeBuildSourceID)
}

// deployModeGQLEnum is Render's DeployMode, which its dashboard sends on
// addEnvGroupToServiceV2 and removeEnvGroupFromServiceV2 (w4/m740).
var deployModeGQLEnum = func() *graphql.Enum {
	values := graphql.EnumValueConfigMap{}
	for _, mode := range DeployModes {
		values[mode] = &graphql.EnumValueConfig{Value: mode}
	}
	return graphql.NewEnum(graphql.EnumConfig{Name: "DeployMode", Values: values})
}()

func (s *Service) graphQLMutation() graphql.Fields {
	// linkArgs are a link's and an unlink's: the group, the service and the
	// optional deployMode (omitted, Render's default).
	linkArgs := graphql.FieldConfigArgument{
		"id":         gqlutil.ReqArg(graphql.String),
		"serviceId":  gqlutil.ReqArg(graphql.String),
		"deployMode": gqlutil.Arg(deployModeGQLEnum),
	}
	return graphql.Fields{
		"createEnvGroup": &graphql.Field{
			Type: envGroupGQLType,
			Args: graphql.FieldConfigArgument{
				"name":          gqlutil.ReqArg(graphql.String),
				"ownerId":       gqlutil.Arg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.String),
				"envVars":       gqlutil.Arg(graphql.NewList(graphql.NewNonNull(envGroupVarInputGQLType))),
				"secretFiles":   gqlutil.Arg(graphql.NewList(graphql.NewNonNull(envGroupFileInputGQLType))),
				"serviceIds":    gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.shown(p.Context)(s.CreateEnvGroup(p.Context, CreateEnvGroupRequest{
					Name:          p.Args["name"].(string),
					OwnerID:       gqlutil.Str(p.Args, "ownerId"),
					EnvironmentID: gqlutil.Str(p.Args, "environmentId"),
					EnvVars:       createVarsFromArgs(p.Args["envVars"]),
					SecretFiles:   createFilesFromArgs(p.Args["secretFiles"]),
					ServiceIDs:    gqlutil.StringList(p.Args["serviceIds"]),
					invalid:       core.BlankEnvironment(gqlutil.StrPtr(p.Args, "environmentId"), core.CreateInNoEnvironment),
				}))
			},
		},
		"renameEnvGroup": gqlutil.ArgMutation(envGroupGQLType, "name", func(ctx context.Context, id, name string) (EnvGroupView, error) {
			return s.shown(ctx)(s.RenameEnvGroup(ctx, id, name))
		}),
		// environmentId is required here, so "" is how a caller, the dashboard
		// included, takes a group out of its environment.
		"moveEnvGroup": gqlutil.ArgMutation(envGroupGQLType, "environmentId", func(ctx context.Context, id, environmentID string) (EnvGroupView, error) {
			return s.shown(ctx)(s.MoveEnvGroup(ctx, id, orNone(environmentID)))
		}),
		"cloneEnvGroup": &graphql.Field{
			Type: envGroupGQLType,
			Args: graphql.FieldConfigArgument{
				"id":            gqlutil.ReqArg(graphql.String),
				"name":          gqlutil.ReqArg(graphql.String),
				"ownerId":       gqlutil.Arg(graphql.String),
				"environmentId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.shown(p.Context)(s.CloneEnvGroup(p.Context, p.Args["id"].(string), CloneEnvGroupRequest{
					Name: p.Args["name"].(string), OwnerID: gqlutil.Str(p.Args, "ownerId"),
					EnvironmentID: gqlutil.Str(p.Args, "environmentId"),
					invalid:       cmp.Or(blankCloneOwner(gqlutil.StrPtr(p.Args, "ownerId")), blankCloneEnvironment(gqlutil.StrPtr(p.Args, "environmentId"))),
				}))
			},
		},
		"deleteEnvGroup": &graphql.Field{
			Type: graphql.Boolean,
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteEnvGroup(p.Context, p.Args["id"].(string))
				return err == nil, err
			},
		},
		"patchEnvGroupEnvironment": &graphql.Field{
			Type: envGroupPatchResultGQLType,
			Args: graphql.FieldConfigArgument{
				"id":               gqlutil.ReqArg(graphql.String),
				"envVars":          gqlutil.Arg(graphql.NewList(graphql.NewNonNull(envGroupVarPatchGQLType))),
				"secretFiles":      gqlutil.Arg(graphql.NewList(graphql.NewNonNull(envGroupFilePatchGQLType))),
				"saveMode":         gqlutil.ReqArg(graphql.String),
				"expectedRevision": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				patch := EnvironmentPatch{
					EnvVars:     envVarPatchesFromArgs(p.Args["envVars"]),
					SecretFiles: filePatchesFromArgs(p.Args["secretFiles"]),
					SaveMode:    SaveMode(p.Args["saveMode"].(string)),
				}
				if revision, ok := p.Args["expectedRevision"].(string); ok {
					patch.ExpectedRevision = &revision
				}
				return s.PatchEnvironment(p.Context, p.Args["id"].(string), patch)
			},
		},
		"setEnvGroupVars": &graphql.Field{ // replace-all group env vars
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"envVars": gqlutil.Arg(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(envGroupVarInputGQLType)))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				raw, _ := p.Args["envVars"].([]any)
				_, err := s.SetEnvGroupVars(p.Context, p.Args["id"].(string), varsFromArgs(raw))
				return err == nil, err
			},
		},
		"setEnvGroupVar": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":            gqlutil.ReqArg(graphql.String),
				"key":           gqlutil.ReqArg(graphql.String),
				"value":         gqlutil.Arg(graphql.String),
				"generateValue": gqlutil.Arg(graphql.Boolean),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				value := gqlutil.Str(p.Args, "value")
				_, valueSet := p.Args["value"]
				generate, _ := p.Args["generateValue"].(bool)
				_, err := s.SetEnvGroupVarInput(p.Context, p.Args["id"].(string), EnvVarView{
					Key: p.Args["key"].(string), Value: value, ValueSet: valueSet, GenerateValue: generate,
				})
				return err == nil, err
			},
		},
		"deleteEnvGroupVar": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":  gqlutil.ReqArg(graphql.String),
				"key": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteEnvGroupVar(p.Context, p.Args["id"].(string), p.Args["key"].(string))
				return err == nil, err
			},
		},
		"setEnvGroupSecretFile": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"name":    gqlutil.ReqArg(graphql.String),
				"content": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the content's presence: an
				// unauthorized caller reads the authz refusal, never the
				// content's 400.
				if err := s.authorizeSetEnvGroupFile(p.Context, p.Args["id"].(string)); err != nil {
					return false, err
				}
				content, err := core.SecretFileContent(p.Args["name"].(string), gqlutil.StrPtr(p.Args, "content"))
				if err != nil {
					return false, err
				}
				_, err = s.SetEnvGroupFile(p.Context, p.Args["id"].(string), p.Args["name"].(string), content)
				return err == nil, err
			},
		},
		"deleteEnvGroupSecretFile": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"id":   gqlutil.ReqArg(graphql.String),
				"name": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.DeleteEnvGroupFile(p.Context, p.Args["id"].(string), p.Args["name"].(string))
				return err == nil, err
			},
		},
		// A link and an unlink answer what they started, as Render's
		// addEnvGroupToServiceV2 and removeEnvGroupFromServiceV2 answer
		// {build, deploy}, for the dashboard to open (w4/773), and a refused
		// rebuild beside a change that stood (linkAnswer, w4/777).
		"linkEnvGroup": &graphql.Field{
			Type: envGroupLinkResultGQLType,
			Args: linkArgs,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return linkAnswer(s.LinkService(p.Context, p.Args["id"].(string), p.Args["serviceId"].(string), DeployMode(gqlutil.Str(p.Args, "deployMode"))))
			},
		},
		"unlinkEnvGroup": &graphql.Field{
			Type: envGroupLinkResultGQLType,
			Args: linkArgs,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return linkAnswer(s.UnlinkService(p.Context, p.Args["id"].(string), p.Args["serviceId"].(string), DeployMode(gqlutil.Str(p.Args, "deployMode"))))
			},
		},
	}
}
