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

package workspaces

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// organization_login_methods_api.go serves Render's org login operations
// (w1/m792, docs/ADR012-auth.md §9c) with the shapes Render's dashboard sends:
// updateOrgAllowedLoginMethods, updateIs2FARequiredForOrg and
// enforcedLoginCheck, beside the org read's allowedLoginMethods and
// is2FARequired (organizationType).

// Render's LoginType, the methods enforcedLoginCheck is asked about.
const (
	LoginTypeGoogle   = "GOOGLE"
	LoginTypePassword = "PASSWORD"
	LoginTypeSAML     = "SAML"
)

var loginTypeGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name:        "LoginType",
	Description: "A way to sign in, as Render's enforcedLoginCheck takes it. SAML is not offered on bex.",
	Values: graphql.EnumValueConfigMap{
		LoginTypeGoogle:   &graphql.EnumValueConfig{Value: LoginTypeGoogle},
		LoginTypePassword: &graphql.EnumValueConfig{Value: LoginTypePassword},
		LoginTypeSAML:     &graphql.EnumValueConfig{Value: LoginTypeSAML},
	},
})

// EnforcedLoginCheck is Render's enforcedLoginCheck: who requiring a set of
// login methods would affect, by the login gate's own assessment.
type EnforcedLoginCheck struct {
	// UsersToReauth are the people who would lose access until they sign in
	// with one of the methods.
	UsersToReauth []EnforcedLoginUser
	// UsersToDowngrade is always empty: Render moves people whose email is
	// not on a verified org domain to Guest, and bex has no verified org
	// domains.
	UsersToDowngrade []EnforcedLoginUser
	// DisabledAPITokens are the API keys that would stop working.
	DisabledAPITokens []EnforcedLoginAPIToken
	// DisabledSSHKeys are the SSH keys that would stop working, which bex's
	// gate holds too (a bex extension).
	DisabledSSHKeys []EnforcedLoginSSHKey
}

// EnforcedLoginUser is one person in an enforcedLoginCheck list: their
// public usr- id, email and org role (OWNER, MEMBER or GUEST).
type EnforcedLoginUser struct {
	ID    string
	Email string
	Role  string
}

// EnforcedLoginAPIToken is one API key enforcedLoginCheck lists: its id, its
// creator's email ("" when no person created it), when it was last used (""
// when never), and bex's name for it.
type EnforcedLoginAPIToken struct {
	ID         string
	OwnerEmail string
	LastUsed   string
	Name       string
}

// EnforcedLoginSSHKey is one SSH key enforcedLoginCheck lists.
type EnforcedLoginSSHKey struct {
	ID          string
	Name        string
	Fingerprint string
	OwnerEmail  string
}

// EnforcedLoginCheck answers who requiring the login methods loginTypes names
// in orgID would affect (Render's enforcedLoginCheck): the gate's assessment
// of the set alone, over everyone the org's settings hold
// (organizationImpact). Owner only, as the setter is. SAML is refused, as the
// setter refuses saml-sso. A lookup that cannot answer fails the read, never
// an empty list.
func (s *Service) EnforcedLoginCheck(ctx context.Context, orgID string, loginTypes []string) (EnforcedLoginCheck, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	if err := s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID)); err != nil {
		return EnforcedLoginCheck{}, err
	}
	names := make([]string, 0, len(loginTypes))
	for _, t := range loginTypes {
		switch t {
		case LoginTypeGoogle:
			names = append(names, core.LoginMethodNameGoogle)
		case LoginTypePassword:
			names = append(names, core.LoginMethodNamePassword)
		default:
			names = append(names, core.LoginMethodNameSAMLSSO)
		}
	}
	methods, err := core.ParseLoginMethods(names)
	if err != nil {
		return EnforcedLoginCheck{}, err
	}
	impact, roles, err := s.organizationImpact(ctx, orgID, func(o store.Organization) core.LoginRequirements {
		return core.LoginRequirements{}.WithOrganization(o.ID, o.Name, false, methods)
	})
	if err != nil {
		return EnforcedLoginCheck{}, err
	}
	roles, err = s.rolesByUserID(ctx, roles, impact)
	if err != nil {
		return EnforcedLoginCheck{}, err
	}
	out := EnforcedLoginCheck{
		UsersToReauth: []EnforcedLoginUser{}, UsersToDowngrade: []EnforcedLoginUser{},
		DisabledAPITokens: []EnforcedLoginAPIToken{}, DisabledSSHKeys: []EnforcedLoginSSHKey{},
	}
	for _, m := range impact.Members {
		if m.LosesAccess {
			role := roles[m.UserID]
			if role == "" {
				role = core.OrgRoleMember // every person in an org workspace is in its org
			}
			out.UsersToReauth = append(out.UsersToReauth, EnforcedLoginUser{ID: ids.UserPublicID(m.UserID), Email: m.Email, Role: strings.ToUpper(role)})
		}
		for _, k := range m.APIKeys {
			out.DisabledAPITokens = append(out.DisabledAPITokens, EnforcedLoginAPIToken{ID: k.ID, OwnerEmail: m.Email, LastUsed: k.LastUsedAt, Name: k.Name})
		}
		for _, k := range m.SSHKeys {
			out.DisabledSSHKeys = append(out.DisabledSSHKeys, EnforcedLoginSSHKey{ID: k.ID, Name: k.Name, Fingerprint: k.Fingerprint, OwnerEmail: m.Email})
		}
	}
	for _, k := range impact.UnattributedAPIKeys {
		out.DisabledAPITokens = append(out.DisabledAPITokens, EnforcedLoginAPIToken{ID: k.ID, LastUsed: k.LastUsedAt, Name: k.Name})
	}
	return out, nil
}

// rolesByUserID keys the org members' roles by user id, as the impact's
// members are, reading the ids only when someone would lose access.
func (s *Service) rolesByUserID(ctx context.Context, bySubject map[string]string, impact LoginRequirementImpact) (map[string]string, error) {
	if !slices.ContainsFunc(impact.Members, func(m LoginImpactMember) bool { return m.LosesAccess }) {
		return nil, nil
	}
	userIDs, err := s.Store.OwnerIDsForSubjects(ctx, slices.Collect(maps.Keys(bySubject)))
	if err != nil {
		return nil, impactUnavailable("reading the org members' user ids", err)
	}
	roles := make(map[string]string, len(userIDs))
	for subject, userID := range userIDs {
		roles[userID] = bySubject[subject]
	}
	return roles, nil
}

var enforcedLoginUserGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnforcedLoginCheckUser",
	Fields: graphql.Fields{
		"id":    gqlutil.ReqStrField(func(u EnforcedLoginUser) any { return u.ID }),
		"email": gqlutil.ReqStrField(func(u EnforcedLoginUser) any { return u.Email }),
		"role":  gqlutil.ReqStrField(func(u EnforcedLoginUser) any { return u.Role }),
		// Render's member row: the avatar before the email.
		"avatarDownload": gqlutil.AvatarDownloadField(func(u EnforcedLoginUser) core.AvatarOwner { return core.AccountAvatar(u.ID) }),
	},
})

var enforcedLoginAPITokenGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "EnforcedLoginCheckAPIToken",
	Fields: graphql.Fields{
		"id":         gqlutil.ReqStrField(func(k EnforcedLoginAPIToken) any { return k.ID }),
		"ownerEmail": gqlutil.ReqStrField(func(k EnforcedLoginAPIToken) any { return k.OwnerEmail }),
		"lastUsed":   gqlutil.OptionalStrField(func(k EnforcedLoginAPIToken) any { return k.LastUsed }),
		// bex's name for the key (a bex extension).
		"name": gqlutil.ReqStrField(func(k EnforcedLoginAPIToken) any { return k.Name }),
	},
})

var enforcedLoginSSHKeyGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "EnforcedLoginCheckSSHKey",
	Description: "An SSH key that would stop working: bex's login gate holds SSH keys as it holds API keys (a bex extension).",
	Fields: graphql.Fields{
		"id":          gqlutil.ReqStrField(func(k EnforcedLoginSSHKey) any { return k.ID }),
		"name":        gqlutil.ReqStrField(func(k EnforcedLoginSSHKey) any { return k.Name }),
		"fingerprint": gqlutil.ReqStrField(func(k EnforcedLoginSSHKey) any { return k.Fingerprint }),
		"ownerEmail":  gqlutil.ReqStrField(func(k EnforcedLoginSSHKey) any { return k.OwnerEmail }),
	},
})

var enforcedLoginCheckGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "EnforcedLoginCheck",
	Description: "Who requiring a set of login methods in an organization would affect (Render's enforcedLoginCheck), by the login gate's own assessment.",
	Fields: graphql.Fields{
		"usersToReauth": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(enforcedLoginUserGQLType))),
			func(c EnforcedLoginCheck) any { return c.UsersToReauth }),
		"usersToDowngrade": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(enforcedLoginUserGQLType))),
			func(c EnforcedLoginCheck) any { return c.UsersToDowngrade }),
		"disabledApiTokens": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(enforcedLoginAPITokenGQLType))),
			func(c EnforcedLoginCheck) any { return c.DisabledAPITokens }),
		"disabledSshKeys": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(enforcedLoginSSHKeyGQLType))),
			func(c EnforcedLoginCheck) any { return c.DisabledSSHKeys }),
	},
})

// organizationLoginMethodsQuery is Render's enforcedLoginCheck.
func (s *Service) organizationLoginMethodsQuery() graphql.Fields {
	return graphql.Fields{
		"enforcedLoginCheck": &graphql.Field{
			Type:        graphql.NewNonNull(enforcedLoginCheckGQLType),
			Description: "Who requiring the given login methods in an organization would affect: people who would need to sign in again, API keys and SSH keys that would stop working (Owner only). usersToDowngrade is always empty: bex has no verified organization domains.",
			Args: graphql.FieldConfigArgument{
				"organizationId": gqlutil.ReqArg(graphql.String),
				"loginTypes":     gqlutil.ReqArg(graphql.NewList(graphql.NewNonNull(loginTypeGQLEnum))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.EnforcedLoginCheck(p.Context, p.Args["organizationId"].(string), gqlutil.StringList(p.Args["loginTypes"]))
			},
		},
	}
}

// organizationLoginMethodsMutation is Render's updateOrgAllowedLoginMethods
// and updateIs2FARequiredForOrg.
func (s *Service) organizationLoginMethodsMutation() graphql.Fields {
	return graphql.Fields{
		"updateOrgAllowedLoginMethods": &graphql.Field{
			Type:        s.organizationType(),
			Description: "Set an organization's allowed login methods, pwd and google, or none for any method (Owner only; Render's ChangeOrgAllowedLoginMethodsEvent). A null list is none. Requiring methods the acting Owner is not signed in with is refused (WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN, WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN); saml-sso is not offered.",
			Args: graphql.FieldConfigArgument{
				"loginMethods": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				"orgId":        gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetOrganizationLoginMethods(p.Context, p.Args["orgId"].(string), gqlutil.StringList(p.Args["loginMethods"]))
			},
		},
		"updateIs2FARequiredForOrg": &graphql.Field{
			Type:        s.organizationType(),
			Description: "Require two-factor authentication in every workspace of an organization, and on the org itself, or stop requiring it (Owner only; Render's ChangeOrg2FAEnforcementEvent). Turning it on is refused while the acting Owner has no second factor (WORKSPACE_2FA_ADMIN_NOT_ENROLLED).",
			Args: graphql.FieldConfigArgument{
				"enable": gqlutil.ReqArg(graphql.Boolean),
				"orgId":  gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.SetOrganizationRequireTwoFactor(p.Context, p.Args["orgId"].(string), p.Args["enable"].(bool))
			},
		},
	}
}
