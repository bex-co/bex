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

package metricsstream

import (
	"errors"
	"fmt"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// graphql.go serves the operations Render's dashboard reads and writes the
// stream with (otelIntegrationForOwner, createOtelIntegration,
// updateOtelIntegration, deleteOtelIntegration), with REST's rules. No type
// carries the token; hasToken says one is stored.

var otelIntegrationGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OtelIntegration",
	Fields: graphql.Fields{
		"ownerId":  gqlutil.StrField(func(v View) any { return v.OwnerID }),
		"provider": gqlutil.StrField(func(v View) any { return v.Provider }),
		"url":      gqlutil.StrField(func(v View) any { return v.URL }),
		"hasToken": gqlutil.ReqBoolField(func(v View) any { return v.HasToken }),
	},
})

// GraphQLQuery returns otelIntegrationForOwner; null when none is set.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"otelIntegrationForOwner": &graphql.Field{
			Type: otelIntegrationGQLType,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				v, err := s.Get(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if errors.Is(err, core.ErrNotFound) {
					return nil, nil
				}
				return v, err
			},
		},
	}
}

func (s *Service) putField(requireProvider bool) *graphql.Field {
	return &graphql.Field{
		Type: otelIntegrationGQLType,
		Args: graphql.FieldConfigArgument{
			"ownerId":  gqlutil.Arg(graphql.String),
			"provider": gqlutil.Arg(graphql.String),
			"url":      gqlutil.Arg(graphql.String),
			"token":    gqlutil.Arg(graphql.String),
		},
		Resolve: func(p graphql.ResolveParams) (any, error) {
			in := Input{Provider: gqlutil.StrPtr(p.Args, "provider"), URL: gqlutil.StrPtr(p.Args, "url"), Token: gqlutil.StrPtr(p.Args, "token")}
			ctx := p.Context
			if requireProvider {
				// The create authorizes before the required provider is
				// judged, like REST's PUT: an unauthorized caller reads
				// the authz refusal, never the field's 400.
				var err error
				if ctx, err = s.authorizePutCreate(ctx, gqlutil.Str(p.Args, "ownerId")); err != nil {
					return nil, err
				}
				if in.Provider == nil {
					return nil, fmt.Errorf("%w: provider is required", core.ErrBadRequest)
				}
			}
			return s.Put(ctx, gqlutil.Str(p.Args, "ownerId"), in)
		},
	}
}

// GraphQLMutation returns create, update and deleteOtelIntegration. Create and
// update are one operation, as REST's PUT is.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"createOtelIntegration": s.putField(true),
		"updateOtelIntegration": s.putField(false),
		"deleteOtelIntegration": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.Delete(p.Context, gqlutil.Str(p.Args, "ownerId"))
				return err == nil, err
			},
		},
	}
}
