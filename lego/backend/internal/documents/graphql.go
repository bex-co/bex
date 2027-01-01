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

package documents

import (
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// documentType is Render's, without the fields that say a document is under a
// non-disclosure agreement or not available on the plan (ndaRequired,
// available, reason): bex has no such document.
var documentType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Document",
	Fields: graphql.Fields{
		"id":          gqlutil.ReqStrField(func(d Document) any { return d.ID }),
		"name":        gqlutil.ReqStrField(func(d Document) any { return d.Name }),
		"date":        gqlutil.ReqStrField(func(d Document) any { return d.Date }),
		"description": gqlutil.ReqStrField(func(d Document) any { return d.Description }),
	},
})

// GraphQLQuery is Render's documents.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"documents": &graphql.Field{
			Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(documentType))),
			Description: "The documents bex gives every workspace, for the dashboard's Compliance and Documents page.",
			Args:        graphql.FieldConfigArgument{"ownerId": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.List(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
	}
}

// GraphQLMutation is Render's documentDownloadURL.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"documentDownloadURL": &graphql.Field{
			Type:        graphql.NewNonNull(graphql.String),
			Description: "The address of a document's file, for a signed-in member of the workspace to open in a browser.",
			Args: graphql.FieldConfigArgument{
				"ownerId":    gqlutil.ReqArg(graphql.String),
				"documentId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.DownloadURL(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "documentId"))
			},
		},
	}
}
