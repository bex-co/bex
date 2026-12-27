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

package logstreams

import (
	"fmt"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// graphql.go serves the operations Render's dashboard reads and writes the
// settings with (logStreamSettings, updateLogStream, deleteLogStreamSetting,
// ownerLogStreamEligability), with the same rules as REST. No type carries the
// token; hasToken says one is stored.

type settingsView struct {
	OwnerID, Endpoint, Preview string
	HasToken                   bool
	Overrides                  []ResourceView
}

func newSettingsView(owner OwnerView, overrides []ResourceView) settingsView {
	return settingsView{OwnerID: owner.OwnerID, Endpoint: owner.Endpoint, Preview: owner.Preview, HasToken: owner.HasToken, Overrides: overrides}
}

var (
	// logStreamResourceGQLType is Render's `resource {id name type subtype}`
	// on a logStreamSettings row (w22/081): subtype is null but for a SERVER.
	logStreamResourceGQLType = graphql.NewObject(graphql.ObjectConfig{
		Name: "LogStreamResource",
		Fields: graphql.Fields{
			"id":      gqlutil.ReqStrField(func(v Resource) any { return v.ID }),
			"name":    gqlutil.ReqStrField(func(v Resource) any { return v.Name }),
			"type":    gqlutil.ReqStrField(func(v Resource) any { return v.Type }),
			"subtype": gqlutil.OptionalStrField(func(v Resource) any { return v.Subtype }),
		},
	})
	logStreamOverrideGQLType = graphql.NewObject(graphql.ObjectConfig{
		Name: "LogStreamOverride",
		Fields: graphql.Fields{
			"resourceId": gqlutil.StrField(func(v ResourceView) any { return v.ResourceID }),
			"setting":    gqlutil.StrField(func(v ResourceView) any { return v.Setting }),
			"endpoint":   gqlutil.StrField(func(v ResourceView) any { return v.Endpoint }),
			"hasToken":   gqlutil.ReqBoolField(func(v ResourceView) any { return v.HasToken }),
			"resource":   gqlutil.Typed(graphql.NewNonNull(logStreamResourceGQLType), func(v ResourceView) any { return v.Resource }),
		},
	})
	logStreamSettingsGQLType = graphql.NewObject(graphql.ObjectConfig{
		Name: "LogStreamSettings",
		Fields: graphql.Fields{
			"ownerId":   gqlutil.StrField(func(v settingsView) any { return v.OwnerID }),
			"endpoint":  gqlutil.StrField(func(v settingsView) any { return v.Endpoint }),
			"preview":   gqlutil.StrField(func(v settingsView) any { return v.Preview }),
			"hasToken":  gqlutil.ReqBoolField(func(v settingsView) any { return v.HasToken }),
			"overrides": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(logStreamOverrideGQLType))), func(v settingsView) any { return v.Overrides }),
		},
	})
	logStreamEligibilityGQLType = graphql.NewObject(graphql.ObjectConfig{
		Name: "LogStreamEligibility",
		Fields: graphql.Fields{
			"ownerId":     gqlutil.StrField(func(v Eligibility) any { return v.OwnerID }),
			"plan":        gqlutil.StrField(func(v Eligibility) any { return v.Plan }),
			"canDrop":     gqlutil.ReqBoolField(func(v Eligibility) any { return v.CanDrop }),
			"canRedirect": gqlutil.ReqBoolField(func(v Eligibility) any { return v.CanRedirect }),
		},
	})
)

// GraphQLQuery returns logStreamSettings and ownerLogStreamEligability.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"logStreamSettings": &graphql.Field{
			Type: logStreamSettingsGQLType,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				owner, err := s.GetOwner(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				overrides, err := s.ListResources(p.Context, owner.OwnerID)
				if err != nil {
					return nil, err
				}
				return newSettingsView(owner, overrides), nil
			},
		},
		"ownerLogStreamEligability": &graphql.Field{
			Type: logStreamEligibilityGQLType,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.Eligibility(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
	}
}

// blankResource is the refusal of a resourceId sent blank, once the caller
// may manage the workspace's default stream: read as left out, it changed or
// deleted that default (w7/m1092).
const blankResource = "resourceId must name the resource whose log stream setting to change; leave it out to change the workspace's default"

// GraphQLMutation returns updateLogStream and deleteLogStreamSetting. Naming a
// resourceId acts on that resource's override (setting, endpoint, token);
// without one it acts on the workspace default (preview, endpoint, token).
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"updateLogStream": &graphql.Field{
			Type: logStreamSettingsGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":    gqlutil.Arg(graphql.String),
				"resourceId": gqlutil.Arg(graphql.String),
				"endpoint":   gqlutil.Arg(graphql.String),
				"token":      gqlutil.Arg(graphql.String),
				"setting":    gqlutil.Arg(graphql.String),
				"preview":    gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				endpoint, token := gqlutil.StrPtr(p.Args, "endpoint"), gqlutil.StrPtr(p.Args, "token")
				owner := gqlutil.Str(p.Args, "ownerId")
				if resource := gqlutil.Str(p.Args, "resourceId"); resource != "" {
					setting := gqlutil.Str(p.Args, "setting")
					v, err := s.PutResource(p.Context, resource, ResourceInput{Setting: setting, Endpoint: endpoint, Token: token})
					if err != nil {
						return nil, err
					}
					owner = v.OwnerID
				} else {
					// The mutation authorizes before the preview presence is
					// judged, so an unauthorized caller reads the authz
					// refusal, never the 400.
					ctx, ws, err := s.authorizeOwnerWrite(p.Context, owner)
					if err != nil {
						return nil, err
					}
					if err := core.BlankArgument(gqlutil.StrPtr(p.Args, "resourceId"), blankResource); err != nil {
						return nil, err
					}
					preview := gqlutil.Str(p.Args, "preview")
					if preview == "" {
						return nil, fmt.Errorf("%w: preview is required", core.ErrBadRequest)
					}
					if _, err := s.putOwnerFetched(ctx, ws, OwnerInput{Endpoint: endpoint, Token: token, Preview: preview}); err != nil {
						return nil, err
					}
				}
				return s.settings(p, owner)
			},
		},
		"deleteLogStreamSetting": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"ownerId":    gqlutil.Arg(graphql.String),
				"resourceId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				var err error
				if resource := gqlutil.Str(p.Args, "resourceId"); resource != "" {
					err = s.DeleteResource(p.Context, resource)
				} else {
					err = s.deleteOwner(p.Context, gqlutil.Str(p.Args, "ownerId"), core.BlankArgument(gqlutil.StrPtr(p.Args, "resourceId"), blankResource))
				}
				return err == nil, err
			},
		},
	}
}

func (s *Service) settings(p graphql.ResolveParams, ownerID string) (settingsView, error) {
	owner, err := s.GetOwner(p.Context, ownerID)
	if err != nil {
		return settingsView{}, err
	}
	overrides, err := s.ListResources(p.Context, owner.OwnerID)
	return newSettingsView(owner, overrides), err
}
