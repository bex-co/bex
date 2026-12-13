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

package registrycreds

import (
	"slices"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
)

// credentialGQLType mirrors the REST credentialWire shape — see rest.go's
// doc comment for the host-vs-Render's-registry-enum divergence note.
var credentialGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "RegistryCredential",
	Fields: graphql.Fields{
		"id":   gqlutil.StrField(func(v CredentialView) any { return v.ID }),
		"name": gqlutil.StrField(func(v CredentialView) any { return v.Name }),
		// registry is Render's enum for the host, as every REST read carries
		// it (w4/m670); "" for a self-hosted registry, as REST omits it.
		"registry":  gqlutil.StrField(func(v CredentialView) any { return v.Registry }),
		"host":      gqlutil.StrField(func(v CredentialView) any { return v.Host }),
		"username":  gqlutil.StrField(func(v CredentialView) any { return v.Username }),
		"ownerId":   gqlutil.StrField(func(v CredentialView) any { return v.OwnerID }),
		"expiresAt": gqlutil.StrField(func(v CredentialView) any { return v.ExpiresAt }),
		// status is a bex extension (w2/m14/t007) — Render's registryCredential
		// object has no equivalent expiry-staleness field.
		"status": gqlutil.StrField(func(v CredentialView) any { return v.Status }),
		// createdByEmail is Render's (w1/m756): who added the credential,
		// null when no person is known (withCreatorEmails).
		"createdByEmail": gqlutil.OptionalStrField(func(v CredentialView) any { return v.CreatedByEmail }),
		"createdAt":      gqlutil.StrField(func(v CredentialView) any { return v.CreatedAt }),
		"updatedAt":      gqlutil.StrField(func(v CredentialView) any { return v.UpdatedAt }),
	},
})

// Render's isDeployableImage types (w1/m673), named as Render's schema names
// them (docs/render-artifacts/new-service-wizard.md § The image check).
var (
	undeployableImageFailureCodeGQLEnum = func() *graphql.Enum {
		values := graphql.EnumValueConfigMap{}
		for _, code := range registryread.FailureCodes {
			values[code] = &graphql.EnumValueConfig{Value: code}
		}
		return graphql.NewEnum(graphql.EnumConfig{Name: "UndeployableImageFailureCode", Values: values})
	}()
	isDeployableImageResultGQLType = graphql.NewObject(graphql.ObjectConfig{
		Name: "IsDeployableImageResult",
		Fields: graphql.Fields{
			"deployable": gqlutil.Typed(graphql.NewNonNull(graphql.Boolean), func(v registryread.Verdict) any { return v.Deployable }),
			// null when the image is deployable, and when the registry failed
			// in a way none of Render's codes names.
			"failureCode":   gqlutil.Typed(undeployableImageFailureCodeGQLEnum, func(v registryread.Verdict) any { return optional(v.Code) }),
			"failureReason": gqlutil.StrField(func(v registryread.Verdict) any { return optional(v.Reason) }),
		},
	})
	externalImageReferenceGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
		Name: "ExternalImageReferenceInput",
		Fields: graphql.InputObjectConfigFieldMap{
			"imageUrl":             &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
			"registryCredentialId": &graphql.InputObjectFieldConfig{Type: graphql.String},
		},
	})
)

// withCreatorEmails fills each credential's CreatedByEmail, Render's
// createdByEmail (w1/m756), from its stored creator in one lookup, when the
// GraphQL selection reads it. A credential with no recorded creator, one an
// API key created (its client is no person), one whose creator's account is
// gone, a failed lookup, and a scoped API key without View workspace members,
// the permission that reads people's emails (keyPermissionOps), read null;
// the read itself never fails on it. A former member's credential still names
// them, as Render's does.
func (s *Service) withCreatorEmails(p graphql.ResolveParams, views []CredentialView) []CredentialView {
	if !gqlutil.Selects(p, "createdByEmail") {
		return views
	}
	refs := make([]*core.UserRef, len(views))
	var asked []*core.UserRef
	for i, v := range views {
		if v.CreatedBy != "" {
			refs[i] = &core.UserRef{ID: v.CreatedBy}
			asked = append(asked, refs[i])
		}
	}
	if len(asked) == 0 {
		return views
	}
	if granted, err := s.KeyGrantAllows(p.Context, core.KeyWorkspaceMembers); err != nil || !granted {
		return views
	}
	core.ResolveUserRefs(p.Context, s.Emails, nil, asked)
	for i, ref := range refs {
		if ref != nil {
			views[i].CreatedByEmail = ref.Email
		}
	}
	return views
}

// gqlCredential answers one credential to a GraphQL selection, its creator's
// email filled when the selection reads it.
func (s *Service) gqlCredential(p graphql.ResolveParams, v CredentialView, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return s.withCreatorEmails(p, []CredentialView{v})[0], nil
}

func optional(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// idOwnerArgs is the argument set shared by every by-id verb below.
func idOwnerArgs() graphql.FieldConfigArgument {
	return graphql.FieldConfigArgument{
		"id":      gqlutil.ReqArg(graphql.String),
		"ownerId": gqlutil.Arg(graphql.String),
	}
}

var boundServiceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "RegistryCredentialService",
	Fields: graphql.Fields{
		"id":                 gqlutil.StrField(func(v boundService) any { return v.ID }),
		"name":               gqlutil.StrField(func(v boundService) any { return v.Name }),
		"userFacingTypeSlug": gqlutil.StrField(func(v boundService) any { return v.Slug }),
	},
})

var replacementResultGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "RegistryCredentialUpdateValidation",
	Fields: graphql.Fields{
		"valid": gqlutil.Typed(graphql.NewNonNull(graphql.Boolean), func(v replacementValidation) any { return v.Valid }),
		"invalidServices": gqlutil.Typed(graphql.NewList(boundServiceGQLType),
			func(v replacementValidation) any { return v.InvalidServices }),
	},
})

var replacementCredentialGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "RegistryCredentialInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"registryType": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"host":         &graphql.InputObjectFieldConfig{Type: graphql.String},
		"ownerId":      &graphql.InputObjectFieldConfig{Type: graphql.String},
		"username":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"authToken":    &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

// filterCredentialViews is REST's list-registrycredentials filters (type, name,
// username, created*, updated*) and page over GraphQL arguments.
func filterCredentialViews(args map[string]any, views []CredentialView) ([]CredentialView, error) {
	types := gqlutil.StringList(args["type"])
	for _, registry := range types {
		// The sentence REST's request gate answers for a type outside Render's enum.
		if _, err := core.ParseEnum("type", registry, renderRegistries...); err != nil {
			return nil, err
		}
	}
	usernames := gqlutil.StringList(args["username"])
	f, err := gqlutil.ListFilterOf(args)
	if err != nil {
		return nil, err
	}
	limit, limitSet, err := gqlutil.PageLimitRange(args)
	if err != nil {
		return nil, err
	}
	if !limitSet {
		limit = core.DefaultPageLimit
	}
	cursor, cursorSet := args["cursor"].(string)
	views = core.Filter(views, func(v CredentialView) bool {
		return (len(types) == 0 || slices.Contains(types, renderRegistry(v.Host))) &&
			(len(usernames) == 0 || slices.Contains(usernames, v.Username)) &&
			f.KeepRFC3339(v.Name, v.CreatedAt, v.UpdatedAt)
	})
	byID := func(v CredentialView) string { return v.ID }
	if !cursorSet && !limitSet {
		// REST answers id order, so an unpaged list does too (w2/121).
		return core.SortedByCursor(views, byID), nil
	}
	return core.StablePage(views, cursor, limit, true, byID), nil
}

// GraphQLQuery returns registryCredentials(ownerId), registryCredential(id,
// ownerId), credential replacement preflights and isDeployableImage.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"registryCredentials": &graphql.Field{
			Type: graphql.NewList(credentialGQLType),
			Args: gqlutil.ListFilterArgs(gqlutil.PageArgs(graphql.FieldConfigArgument{
				"ownerId":  gqlutil.Arg(graphql.String),
				"type":     gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"username": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
			})),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				views, err := s.List(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				views, err = filterCredentialViews(p.Args, views)
				if err != nil {
					return nil, err
				}
				return s.withCreatorEmails(p, views), nil
			},
		},
		"registryCredential": &graphql.Field{
			Type: credentialGQLType,
			Args: idOwnerArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				v, err := s.Get(gqlutil.OwnerScoped(p), p.Args["id"].(string))
				return s.gqlCredential(p, v, err)
			},
		},
		"servicesForRegistryCredential": &graphql.Field{
			Type: graphql.NewList(boundServiceGQLType),
			Args: graphql.FieldConfigArgument{"registryCredentialId": gqlutil.ReqArg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ServicesForRegistryCredential(p.Context, gqlutil.Str(p.Args, "registryCredentialId"))
			},
		},
		"validateRegistryCredentialUpdate": &graphql.Field{
			Type: replacementResultGQLType,
			Args: graphql.FieldConfigArgument{
				"id":                    gqlutil.ReqArg(graphql.String),
				"replaceWithExistingId": gqlutil.Arg(graphql.String),
				"replaceWithNew":        gqlutil.Arg(replacementCredentialGQLInput),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the replacement's registry/host.
				if err := s.authorizeValidateRegistryCredentialUpdate(p.Context, gqlutil.Str(p.Args, "id")); err != nil {
					return nil, err
				}
				var candidate *CreateRequest
				if input, ok := p.Args["replaceWithNew"].(map[string]any); ok {
					host, err := createHost(gqlutil.Str(input, "registryType"), gqlutil.Str(input, "host"))
					if err != nil {
						return nil, err
					}
					candidate = &CreateRequest{
						Name: gqlutil.Str(input, "name"), Host: host, OwnerID: gqlutil.Str(input, "ownerId"),
						Username: gqlutil.Str(input, "username"), Secret: gqlutil.Str(input, "authToken"),
					}
				}
				return s.ValidateRegistryCredentialUpdate(p.Context, gqlutil.Str(p.Args, "id"),
					gqlutil.Str(p.Args, "replaceWithExistingId"), candidate)
			},
		},
		"isDeployableImage": &graphql.Field{
			Type: graphql.NewNonNull(isDeployableImageResultGQLType),
			Args: graphql.FieldConfigArgument{
				"externalImageReference": gqlutil.ReqArg(externalImageReferenceGQLInput),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				in, _ := p.Args["externalImageReference"].(map[string]any)
				image, _ := in["imageUrl"].(string)
				credentialID, _ := in["registryCredentialId"].(string)
				return s.IsDeployableImage(p.Context, image, credentialID)
			},
		},
	}
}

// GraphQLMutation returns create/update/delete for registry credentials.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"createRegistryCredential": &graphql.Field{
			Type: credentialGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"name":    gqlutil.Arg(graphql.String),
				// registry is Render's enum and host bex's extension, resolved
				// as REST's create resolves them (w4/m670): either alone, or
				// both when they agree.
				"registry":  gqlutil.Arg(graphql.String),
				"host":      gqlutil.Arg(graphql.String),
				"username":  gqlutil.ReqArg(graphql.String),
				"authToken": gqlutil.ReqArg(graphql.String),
				"expiresAt": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging registry/host/expiry.
				if err := s.authorizeCreate(p.Context, gqlutil.Str(p.Args, "ownerId")); err != nil {
					return nil, err
				}
				host, err := createHost(gqlutil.Str(p.Args, "registry"), gqlutil.Str(p.Args, "host"))
				if err != nil {
					return nil, err
				}
				expiresAt, err := parseExpiresAt(gqlutil.Str(p.Args, "expiresAt"))
				if err != nil {
					return nil, err
				}
				v, err := s.Create(p.Context, CreateRequest{
					OwnerID: gqlutil.Str(p.Args, "ownerId"), Name: gqlutil.Str(p.Args, "name"),
					Host: host, Username: p.Args["username"].(string),
					Secret: p.Args["authToken"].(string), ExpiresAt: expiresAt,
				})
				return s.gqlCredential(p, v, err)
			},
		},
		"updateRegistryCredential": &graphql.Field{
			Type: credentialGQLType,
			Args: graphql.FieldConfigArgument{
				"id":        gqlutil.ReqArg(graphql.String),
				"ownerId":   gqlutil.Arg(graphql.String),
				"name":      gqlutil.Arg(graphql.String),
				"username":  gqlutil.Arg(graphql.String),
				"authToken": gqlutil.Arg(graphql.String),
				"expiresAt": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging expiresAt.
				if err := s.authorizeUpdate(gqlutil.OwnerScoped(p), p.Args["id"].(string)); err != nil {
					return nil, err
				}
				req := UpdateRequest{
					Name: gqlutil.StrPtr(p.Args, "name"), Username: gqlutil.StrPtr(p.Args, "username"),
					Secret: gqlutil.StrPtr(p.Args, "authToken"),
				}
				if raw, ok := p.Args["expiresAt"]; ok {
					expiresAt, err := parseExpiresAt(raw.(string))
					if err != nil {
						return nil, err
					}
					req.ExpiresAtSet = true
					req.ExpiresAt = expiresAt
				}
				v, err := s.Update(gqlutil.OwnerScoped(p), p.Args["id"].(string), req)
				return s.gqlCredential(p, v, err)
			},
		},
		"deleteRegistryCredential": &graphql.Field{
			Type: graphql.Boolean,
			Args: idOwnerArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.Delete(gqlutil.OwnerScoped(p), p.Args["id"].(string))
				return err == nil, err
			},
		},
		"updateRegistryCredentialOnServices": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"existingRegistryCredentialId": gqlutil.ReqArg(graphql.String),
				"newRegistryCredentialId":      gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				err := s.UpdateRegistryCredentialOnServices(p.Context, gqlutil.Str(p.Args, "existingRegistryCredentialId"),
					gqlutil.Str(p.Args, "newRegistryCredentialId"))
				return err == nil, err
			},
		},
	}
}
