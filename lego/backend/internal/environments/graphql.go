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

package environments

import (
	"slices"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// graphql.go is the environments GraphQL fragment, mirroring
// internal/projects/graphql.go's shape (bex extension; Type name
// "Environment" is distinct from the pre-existing, unrelated "EnvGroup" type
// internal/envgroups registers, so the merged schema has no collision).

var environmentGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Environment",
	Fields: graphql.Fields{
		"id":                      gqlutil.StrField(func(e EnvironmentView) any { return e.ID }),
		"projectId":               gqlutil.StrField(func(e EnvironmentView) any { return e.ProjectID }),
		"name":                    gqlutil.StrField(func(e EnvironmentView) any { return e.Name }),
		"ownerId":                 gqlutil.StrField(func(e EnvironmentView) any { return e.OwnerID }),
		"createdAt":               gqlutil.TimeField(func(e EnvironmentView) any { return e.CreatedAt }),
		"serviceIds":              gqlutil.StrsField(func(e EnvironmentView) any { return e.ServiceIDs }),
		"databaseIds":             gqlutil.StrsField(func(e EnvironmentView) any { return e.DatabaseIDs }),
		"keyValueIds":             gqlutil.StrsField(func(e EnvironmentView) any { return e.KeyValueIDs }),
		"envGroupIds":             gqlutil.StrsField(func(e EnvironmentView) any { return e.EnvGroupIDs }),
		"protectedStatus":         gqlutil.StrField(func(e EnvironmentView) any { return e.ProtectedStatus }),
		"networkIsolationEnabled": gqlutil.BoolField(func(e EnvironmentView) any { return e.NetworkIsolationEnabled }),
		"ipAllowList":             gqlutil.StrsField(func(e EnvironmentView) any { return core.AllowListCIDRs(e.IPAllowList) }),
		"ipAllowListEntries":      gqlutil.Typed(graphql.NewList(gqlutil.IPAllowEntryType), func(e EnvironmentView) any { return e.IPAllowList }),
		// bex extension (w1/m171): member custom domains proxied by
		// Cloudflare, where this allowlist sees Cloudflare's edge address.
		"ipAllowListProxiedDomains": gqlutil.Typed(graphql.NewList(graphql.NewNonNull(graphql.String)),
			func(e EnvironmentView) any { return e.IPAllowListProxiedDomains }),
	},
})

// environmentFilterArgs declares the filters REST's list-environments takes
// beside the page: name, environmentId and the created* and updated* windows.
func environmentFilterArgs(args graphql.FieldConfigArgument) graphql.FieldConfigArgument {
	args["environmentId"] = gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String)))
	return gqlutil.ListFilterArgs(gqlutil.PageArgs(args))
}

// environmentFilterOf is filterEnvironmentList's predicate over GraphQL arguments.
func environmentFilterOf(args map[string]any) (func([]EnvironmentView) []EnvironmentView, error) {
	f, err := gqlutil.OrderedListFilterOf(args, core.SchemaDecodedTimes)
	if err != nil {
		return nil, err
	}
	var wanted []string
	for _, id := range core.ListValues(gqlutil.StringList(args["environmentId"])) {
		wanted = append(wanted, ids.EnvironmentPublicID(id))
	}
	return func(in []EnvironmentView) []EnvironmentView {
		return core.Filter(in, func(e EnvironmentView) bool {
			return f.Keep(e.Name, e.CreatedAt, e.UpdatedAt) && (len(wanted) == 0 || slices.Contains(wanted, e.ID))
		})
	}, nil
}

// GraphQLQuery contributes the environments reads to the root Query.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"environments": &graphql.Field{
			Type: graphql.NewList(environmentGQLType),
			Args: environmentFilterArgs(graphql.FieldConfigArgument{
				"projectId": gqlutil.ReqArg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize-first head, like the deploy, jobs, audit and
				// env-group lists: the project is authorized before the limit
				// is judged, so an unauthorized caller reads the authz
				// refusal, never the limit's 400.
				project, err := s.authorizeEnvironmentsList(p.Context, p.Args["projectId"].(string))
				if err != nil {
					return nil, err
				}
				if _, _, err := gqlutil.PageLimitRange(p.Args, core.ZeroEveryRow); err != nil {
					return nil, err
				}
				keep, err := environmentFilterOf(p.Args)
				if err != nil {
					return nil, err
				}
				out, err := s.listFetched(p.Context, project)
				if err != nil {
					return nil, err
				}
				out = keep(out)
				if cursor, ok := p.Args["cursor"].(string); ok {
					p.Args["cursor"] = ids.EnvironmentPublicID(cursor)
				}
				// PageInOrder, like REST: a requested page walks the store's
				// creation order instead of id order.
				return gqlutil.PageInOrder(p, core.ZeroEveryRow, out, func(e EnvironmentView) string { return e.ID }, ids.Environment)
			},
		},
		"workspaceEnvironments": &graphql.Field{
			Type: graphql.NewList(environmentGQLType),
			Args: environmentFilterArgs(graphql.FieldConfigArgument{
				"ownerId": gqlutil.ReqArg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize-first head, like the environments query above:
				// the workspace is authorized before the limit is judged, so
				// an unauthorized caller reads the authz refusal, never the
				// limit's 400.
				workspaceID, err := s.authorizeWorkspaceEnvironmentsList(p.Context, p.Args["ownerId"].(string))
				if err != nil {
					return nil, err
				}
				if _, _, err := gqlutil.PageLimitRange(p.Args, core.ZeroEveryRow); err != nil {
					return nil, err
				}
				keep, err := environmentFilterOf(p.Args)
				if err != nil {
					return nil, err
				}
				out, err := s.listWorkspaceFetched(p.Context, workspaceID)
				if err != nil {
					return nil, err
				}
				out = keep(out)
				if cursor, ok := p.Args["cursor"].(string); ok {
					p.Args["cursor"] = ids.EnvironmentPublicID(cursor)
				}
				// PageInOrder, like the environments query above.
				return gqlutil.PageInOrder(p, core.ZeroEveryRow, out, func(e EnvironmentView) string { return e.ID }, ids.Environment)
			},
		},
		"environment": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Get(p.Context, p.Args["id"].(string))
			},
		},
	}
}

// allowListPtr reads updateEnvironment's optional ipAllowList/ipAllowListEntries
// pair as a *[]core.IPAllowListEntry — nil when neither arg key is present
// (unchanged), non-nil (possibly empty, an explicit deny-all) otherwise.
// graphql-go omits an unset optional arg from p.Args entirely, so the map-key
// presence check (not the decoded value) is what distinguishes "absent" from
// "explicit empty list".
func allowListPtr(p graphql.ResolveParams) *[]core.IPAllowListEntry {
	_, entriesOK := p.Args["ipAllowListEntries"]
	_, cidrsOK := p.Args["ipAllowList"]
	if !entriesOK && !cidrsOK {
		return nil
	}
	entries := core.AllowListOrCIDRs(gqlutil.AllowList(p.Args["ipAllowListEntries"]), gqlutil.StringList(p.Args["ipAllowList"]))
	return &entries
}

// GraphQLMutation contributes the environment write verbs to the root Mutation.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"createEnvironment": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"name":                    gqlutil.ReqArg(graphql.String),
				"projectId":               gqlutil.ReqArg(graphql.String),
				"protectedStatus":         gqlutil.Arg(graphql.String),
				"networkIsolationEnabled": gqlutil.Arg(graphql.Boolean),
				"ipAllowList":             gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				isolated := gqlutil.Bool(p.Args, "networkIsolationEnabled")
				return s.CreateWithACL(p.Context, CreateEnvironmentRequest{
					Name: p.Args["name"].(string), ProjectID: p.Args["projectId"].(string),
					ProtectedStatus: gqlutil.Str(p.Args, "protectedStatus"), NetworkIsolationEnabled: isolated,
					IPAllowList: gqlutil.AllowList(p.Args["ipAllowList"]),
					invalid:     blankProtectedStatus(gqlutil.StrPtr(p.Args, "protectedStatus")),
				})
			},
		},
		"renameEnvironment": gqlutil.ArgMutation(environmentGQLType, "name", s.Rename),
		// updateEnvironment is the partial-update verb (w4/m30): every field
		// optional, absent fields untouched, riding the core Update verb — the
		// GraphQL/MCP counterpart to REST PATCH /v1/environments/{id}. The
		// existing renameEnvironment/setEnvironmentACL verbs (bex-native,
		// single-field/full-replace) keep working unchanged.
		"updateEnvironment": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id":                      gqlutil.ReqArg(graphql.String),
				"name":                    gqlutil.Arg(graphql.String),
				"protectedStatus":         gqlutil.Arg(graphql.String),
				"networkIsolationEnabled": gqlutil.Arg(graphql.Boolean),
				"ipAllowList":             gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"ipAllowListEntries":      gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				e, err := s.Update(p.Context, p.Args["id"].(string), EnvironmentPatch{
					Name:                    gqlutil.StrPtr(p.Args, "name"),
					ProtectedStatus:         gqlutil.StrPtr(p.Args, "protectedStatus"),
					NetworkIsolationEnabled: gqlutil.BoolPtr(p.Args, "networkIsolationEnabled"),
					IPAllowList:             allowListPtr(p),
				})
				return e, core.FieldAllowListArgs.Refusal(err, gqlutil.AllowList(p.Args["ipAllowListEntries"]))
			},
		},
		"deleteEnvironment": &graphql.Field{
			Type: graphql.String,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				id := p.Args["id"].(string)
				if err := s.Delete(p.Context, id); err != nil {
					return nil, err
				}
				return ids.EnvironmentPublicID(id), nil
			},
		},
		"moveEnvironmentResources": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"environmentId": gqlutil.ReqArg(graphql.String),
				"resourceIds":   gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				includeMembership := gqlutil.Selects(p, "serviceIds") || gqlutil.Selects(p, "databaseIds") ||
					gqlutil.Selects(p, "keyValueIds") || gqlutil.Selects(p, "envGroupIds") || gqlutil.Selects(p, "ipAllowListProxiedDomains")
				ctx := core.WithAuditVerb(p.Context, "environments.ChangeResources")
				return s.changeResources(ctx, p.Args["environmentId"].(string), gqlutil.StringList(p.Args["resourceIds"]), true, includeMembership)
			},
		},
		"setEnvironmentServices": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				"serviceIds": {
					Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Description: "The environment's whole service list. A listed one joins the environment and its project; one left out leaves the environment and the project, and is ungrouped.",
				},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetServices(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["serviceIds"]))
			},
		},
		"setEnvironmentDatabases": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				"databaseIds": {
					Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Description: "The environment's whole Postgres list. A listed one joins the environment and its project; one left out leaves the environment and the project, and is ungrouped.",
				},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetDatabases(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["databaseIds"]))
			},
		},
		"setEnvironmentKeyValues": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				"keyValueIds": {
					Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Description: "The environment's whole Key Value list. A listed one joins the environment and its project; one left out leaves the environment and the project, and is ungrouped.",
				},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetKeyValues(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["keyValueIds"]))
			},
		},
		"setEnvironmentEnvGroups": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id":          gqlutil.ReqArg(graphql.String),
				"envGroupIds": gqlutil.Arg(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String)))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetEnvGroups(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["envGroupIds"]))
			},
		},
		// setEnvironmentACL replaces the full protected-environment ACL triple
		// (w6/m19) — full-replace, matching setEnvironmentServices above.
		"setEnvironmentACL": &graphql.Field{
			Type: environmentGQLType,
			Args: graphql.FieldConfigArgument{
				"id":                      gqlutil.ReqArg(graphql.String),
				"protectedStatus":         gqlutil.ReqArg(graphql.String),
				"networkIsolationEnabled": gqlutil.ReqArg(graphql.Boolean),
				"ipAllowList":             gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				// ipAllowListEntries is the description-carrying form; precedence
				// over ipAllowList lives in core.AllowListOrCIDRs.
				"ipAllowListEntries": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.IPAllowEntryInputType))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				entries := gqlutil.AllowList(p.Args["ipAllowListEntries"])
				e, err := s.SetACL(p.Context, p.Args["id"].(string), p.Args["protectedStatus"].(string), p.Args["networkIsolationEnabled"].(bool),
					core.AllowListOrCIDRs(entries, gqlutil.StringList(p.Args["ipAllowList"])))
				return e, core.FieldAllowListArgs.Refusal(err, entries)
			},
		},
	}
}
