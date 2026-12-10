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

package projects

import (
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// graphql.go is the projects GraphQL fragment (bex extension).

var projectGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Project",
	Fields: graphql.Fields{
		"id":             gqlutil.StrField(func(p ProjectView) any { return p.ID }),
		"name":           gqlutil.StrField(func(p ProjectView) any { return p.Name }),
		"ownerId":        gqlutil.StrField(func(p ProjectView) any { return p.OwnerID }),
		"createdAt":      gqlutil.TimeField(func(p ProjectView) any { return p.CreatedAt }),
		"updatedAt":      gqlutil.TimeField(func(p ProjectView) any { return p.UpdatedAt }),
		"environmentIds": gqlutil.StrsField(func(p ProjectView) any { return p.EnvironmentIDs }),
		"serviceIds":     gqlutil.StrsField(func(p ProjectView) any { return p.ServiceIDs }),
		"databaseIds":    gqlutil.StrsField(func(p ProjectView) any { return p.DatabaseIDs }),
		"keyValueIds":    gqlutil.StrsField(func(p ProjectView) any { return p.KeyValueIDs }),
	},
})

// savedSearchTypeGQLEnum is Render's SavedSearchType, less WORKFLOW_RUNS
// (Render Workflows is a bex non-goal), so such a value is refused by the
// schema itself (w3/m505).
var savedSearchTypeGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "SavedSearchType",
	Values: graphql.EnumValueConfigMap{
		savedsearch.TypeApplicationLogs: &graphql.EnumValueConfig{Value: savedsearch.TypeApplicationLogs},
		savedsearch.TypeMetrics:         &graphql.EnumValueConfig{Value: savedsearch.TypeMetrics},
		savedsearch.TypeRequestLogs:     &graphql.EnumValueConfig{Value: savedsearch.TypeRequestLogs},
	},
})

// savedSearchGQLType is a project's observability view with the fields
// Render's own query selects: id, name, type and the filter document.
var savedSearchGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SavedSearch",
	Fields: graphql.Fields{
		"id":      gqlutil.ReqStrField(func(v SavedSearchView) any { return v.ID }),
		"name":    gqlutil.ReqStrField(func(v SavedSearchView) any { return v.Name }),
		"type":    gqlutil.Typed(graphql.NewNonNull(savedSearchTypeGQLEnum), func(v SavedSearchView) any { return v.Type }),
		"filters": gqlutil.Typed(graphql.NewNonNull(gqlutil.JSONObject), func(v SavedSearchView) any { return v.Filters }),
	},
})

// GraphQLQuery contributes the projects reads to the root Query.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		// Render's two saved-search reads (w3/m505), under the project's view
		// permission.
		"savedSearches": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(savedSearchGQLType))),
			Args: graphql.FieldConfigArgument{
				"projectId": gqlutil.ReqArg(graphql.String),
				"type":      gqlutil.Arg(savedSearchTypeGQLEnum),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				searchType, _ := p.Args["type"].(string)
				return s.SavedSearches(p.Context, p.Args["projectId"].(string), searchType)
			},
		},
		"savedSearch": gqlutil.IDVerb(savedSearchGQLType, s.SavedSearch),
		// The Region picker of a project's observability views (w8/427), a
		// Bex extension: the regions the project's resources are in, the one
		// holding the most first, the region a view opens on. Render's
		// dashboard counts them from its project query's resources.
		"projectRegions": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
			Args: graphql.FieldConfigArgument{
				"projectId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ProjectRegions(p.Context, p.Args["projectId"].(string))
			},
		},
		"projects": &graphql.Field{
			Type: graphql.NewList(projectGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"ownerId": gqlutil.ReqArg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if _, _, err := gqlutil.PageLimitRange(p.Args); err != nil {
					return nil, err
				}
				return s.List(p.Context, p.Args["ownerId"].(string), func(ps []ProjectView) []ProjectView {
					return gqlutil.Page(p, ps, func(project ProjectView) string { return project.ID })
				})
			},
		},
		"project": &graphql.Field{
			Type: projectGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Get(p.Context, p.Args["id"].(string))
			},
		},
	}
}

// GraphQLMutation contributes the project write verbs to the root Mutation.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"createProject": &graphql.Field{
			Type: projectGQLType,
			Args: graphql.FieldConfigArgument{
				"name":    gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.ReqArg(graphql.String),
				// environments creates the project's first environments in the
				// same transaction, as Render's create-project does (w4/m264).
				// Keep the argument type compatible with existing variables.
				// The service rejects omitted and empty lists.
				"environments": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(projectEnvironmentInput))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var envs []EnvironmentInput
				if raw, ok := p.Args["environments"].([]any); ok {
					for _, e := range raw {
						m, _ := e.(map[string]any)
						name, _ := m["name"].(string)
						envs = append(envs, EnvironmentInput{Name: name})
					}
				}
				return s.CreateWithEnvironments(p.Context, p.Args["ownerId"].(string), p.Args["name"].(string), envs)
			},
		},
		"renameProject": gqlutil.ArgMutation(projectGQLType, "name", s.Rename),
		// A project's views are written by whoever may edit the project
		// (w3/m507): New View creates one, Edit view renames it and replaces
		// its filters, and Duplicate and the trash button copy and delete it,
		// a default view too.
		"createSavedSearch": &graphql.Field{
			Type: savedSearchGQLType,
			Args: graphql.FieldConfigArgument{
				"projectId": gqlutil.ReqArg(graphql.String),
				"type":      gqlutil.ReqArg(savedSearchTypeGQLEnum),
				"name":      gqlutil.ReqArg(graphql.String),
				"filters":   gqlutil.Arg(gqlutil.JSONObject),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.CreateSavedSearch(p.Context, p.Args["projectId"].(string), p.Args["type"].(string), p.Args["name"].(string), p.Args["filters"])
			},
		},
		"updateSavedSearch": &graphql.Field{
			Type: savedSearchGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"name":    gqlutil.Arg(graphql.String),
				"filters": gqlutil.Arg(gqlutil.JSONObject),
				// Accepted only to refuse a change by name: a view keeps its type.
				"type": gqlutil.Arg(savedSearchTypeGQLEnum),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.UpdateSavedSearch(p.Context, p.Args["id"].(string), SavedSearchEdit{
					Name:    gqlutil.StrPtr(p.Args, "name"),
					Filters: p.Args["filters"],
					Type:    gqlutil.Str(p.Args, "type"),
				})
			},
		},
		"duplicateSavedSearch": gqlutil.IDVerb(savedSearchGQLType, s.DuplicateSavedSearch),
		"deleteSavedSearch": &graphql.Field{
			Type: graphql.String,
			Args: gqlutil.IDArg(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				id := p.Args["id"].(string)
				if err := s.DeleteSavedSearch(p.Context, id); err != nil {
					return nil, err
				}
				return id, nil
			},
		},
		"deleteProject": &graphql.Field{
			Type: graphql.String,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				id := p.Args["id"].(string)
				if err := s.Delete(p.Context, id); err != nil {
					return nil, err
				}
				return id, nil
			},
		},
		"setProjectServices": &graphql.Field{
			Type: projectGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				"serviceIds": {
					Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Description: "The services the project keeps. One left out leaves the project and is ungrouped. A resource joins a project only through one of its environments, so one in none of them is refused (PROJECT_MEMBER_NEEDS_ENVIRONMENT) and nothing changes; add it to an environment instead.",
				},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetServices(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["serviceIds"]))
			},
		},
		"setProjectDatabases": &graphql.Field{
			Type: projectGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				"databaseIds": {
					Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Description: "The Postgres the project keeps. One left out leaves the project and is ungrouped. A resource joins a project only through one of its environments, so one in none of them is refused (PROJECT_MEMBER_NEEDS_ENVIRONMENT) and nothing changes; add it to an environment instead.",
				},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetDatabases(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["databaseIds"]))
			},
		},
		"setProjectKeyValues": &graphql.Field{
			Type: projectGQLType,
			Args: graphql.FieldConfigArgument{
				"id": gqlutil.ReqArg(graphql.String),
				"keyValueIds": {
					Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
					Description: "The Key Value instances the project keeps. One left out leaves the project and is ungrouped. A resource joins a project only through one of its environments, so one in none of them is refused (PROJECT_MEMBER_NEEDS_ENVIRONMENT) and nothing changes; add it to an environment instead.",
				},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetKeyValues(p.Context, p.Args["id"].(string), gqlutil.StringList(p.Args["keyValueIds"]))
			},
		},
	}
}

// projectEnvironmentInput is the environment createProject makes with its project.
var projectEnvironmentInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "ProjectEnvironmentInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})
