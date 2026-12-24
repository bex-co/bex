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
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// loginOrgFakeStore is privacyOrgFakeStore with the org's name and login
// settings to change.
type loginOrgFakeStore struct{ *privacyOrgFakeStore }

func (f loginOrgFakeStore) RenameOrganization(_ context.Context, orgID, name string) (store.Organization, error) {
	o := f.orgs[orgID]
	o.Name = name
	f.orgs[orgID] = o
	return o, nil
}

func (f loginOrgFakeStore) SetOrganizationRequireTwoFactor(_ context.Context, orgID string, enabled bool) (bool, error) {
	o := f.orgs[orgID]
	changed := o.RequireTwoFactor != enabled
	o.RequireTwoFactor = enabled
	f.orgs[orgID] = o
	return changed, nil
}

func (f loginOrgFakeStore) SetOrganizationLoginMethods(_ context.Context, orgID string, methods core.LoginMethods) (bool, error) {
	o := f.orgs[orgID]
	changed := o.LoginMethods != methods
	o.LoginMethods = methods
	f.orgs[orgID] = o
	return changed, nil
}

func (f loginOrgFakeStore) ListOrganizationWorkspaces(_ context.Context, orgID string) ([]store.Tenant, error) {
	return []store.Tenant{f.tenants[f.orgs[orgID].PrimaryWorkspaceID]}, nil
}

// oneOrganizationKey is an org's one audit-log key.
type oneOrganizationKey struct{ OrganizationKeys }

func (oneOrganizationKey) ListOrganizationAPITokens(context.Context, string) ([]core.OrganizationAPIToken, error) {
	return []core.OrganizationAPIToken{{ID: "key-1", Label: "siem"}}, nil
}

// w36/045: each org change ended by reading the org back, so a token without
// bex.read was told 403 for a change that was already live, and a login setting
// was neither recorded nor dropped from the gate's cache. Such a token is
// answered the org's id, name and login settings, and nothing else of the org,
// which stays refused.
func TestOrganizationWritesAnswerATokenWithoutRead(t *testing.T) {
	const orgID, workspaceID = "org-aaaaaaaaaaaaaaaaaaaa", "tea-aaaaaaaaaaaaaaaaaaaa"
	client := func(scopes string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "owner", Method: core.MethodOAuth2, Human: true, ClientID: "bex-cli", CanonicalScopes: scopes,
		})
	}
	writeOnly, reader := client(core.ScopeWrite), client(core.ScopeRead+" "+core.ScopeWrite)
	loginKeys := []string{core.OrganizationObject(orgID), workspaceID}
	// The fields such a token is answered, with the org as the fixture has it:
	// Google sign-ins only and no 2FA.
	answer := func(changed map[string]any) map[string]any {
		out := map[string]any{
			"id": orgID, "name": "Acme Org", "allowedLoginMethods": []any{"google"}, "requireGoogleLogin": true,
			"requireTwoFactor": false, "is2FARequired": false, "ssoEnabled": false, "ssoRequired": false,
		}
		maps.Copy(out, changed)
		return out
	}
	anyMethod := map[string]any{"allowedLoginMethods": []any{}, "requireGoogleLogin": false}
	twoFactor := map[string]any{"requireTwoFactor": true, "is2FARequired": true}

	for mutation, tc := range map[string]struct {
		args    string
		changed map[string]any
		verb    string
		dropped []string
	}{
		"renameOrganization":                {`organizationId: "` + orgID + `", name: "Renamed"`, map[string]any{"name": "Renamed"}, core.AuditVerbOrgRenamed, nil},
		"setOrganizationRequireTwoFactor":   {`organizationId: "` + orgID + `", enabled: true`, twoFactor, core.AuditVerbOrgSetRequireTwoFactor, loginKeys},
		"updateIs2FARequiredForOrg":         {`orgId: "` + orgID + `", enable: true`, twoFactor, core.AuditVerbOrgSetRequireTwoFactor, loginKeys},
		"setOrganizationRequireGoogleLogin": {`organizationId: "` + orgID + `", enabled: false`, anyMethod, core.AuditVerbOrgSetAllowedLoginMethods, loginKeys},
		"updateOrgAllowedLoginMethods":      {`orgId: "` + orgID + `", loginMethods: []`, anyMethod, core.AuditVerbOrgSetAllowedLoginMethods, loginKeys},
	} {
		t.Run(mutation, func(t *testing.T) {
			// do makes the change as ctx's caller, selecting every field, on an
			// org of its own, twice: the second finds nothing to change.
			do := func(ctx context.Context) (svc *Service, first, again map[string]any) {
				st := loginOrgFakeStore{newPrivacyOrgFakeStore()}
				st.seedOrg(orgID, workspaceID, "owner")
				o := st.orgs[orgID]
				o.LoginMethods = core.LoginMethodGoogle
				st.orgs[orgID] = o
				sink := &auditCapture{}
				var dropped []string
				svc = allowSvc(st, &fakeGranter{}, nil, nil)
				svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
				svc.Audit = sink
				svc.Identities = fakeIdentities{"owner": {MFAEnabled: true}}
				svc.OrganizationKeys = oneOrganizationKey{}
				svc.TwoFactorChanged = func(key string) { dropped = append(dropped, key) }

				first = organizationAnswer(t, svc, ctx, `mutation { answer: `+mutation+`(`+tc.args+`)`)
				again = organizationAnswer(t, svc, ctx, `mutation { answer: `+mutation+`(`+tc.args+`)`)
				if !slices.Equal(dropped, tc.dropped) {
					t.Errorf("login settings dropped from the cache = %v, want %v once", dropped, tc.dropped)
				}
				recorded := 0
				for _, ev := range sink.events {
					if ev.Verb == tc.verb {
						recorded++
					}
				}
				if recorded != 1 {
					t.Errorf("%s recorded %d times, want once: %+v", tc.verb, recorded, sink.events)
				}
				return svc, first, again
			}

			svc, first, again := do(writeOnly)
			if want := answer(tc.changed); !reflect.DeepEqual(first, want) || !reflect.DeepEqual(again, want) {
				t.Errorf("answer = %v\nto the same change again = %v\nwant = %v", first, again, want)
			}
			if _, err := svc.GetOrganization(writeOnly, orgID); !core.IsInsufficientScope(err) {
				t.Errorf("GetOrganization = %v, want the scope refusal", err)
			}

			// A token with bex.read is answered the whole org, as before.
			svc, first, again = do(reader)
			whole := organizationAnswer(t, svc, reader, `{ answer: organization(id: "`+orgID+`")`)
			if len(whole) != len(svc.organizationType().Fields()) {
				t.Errorf("organization = %v, want every field", whole)
			}
			if !reflect.DeepEqual(first, whole) || !reflect.DeepEqual(again, whole) {
				t.Errorf("answer with bex.read = %v\nto the same change again = %v\nwant the org = %v", first, again, whole)
			}
		})
	}
}

// organizationAnswer runs operation, which answers an Organization as answer,
// selecting its every field, and returns the ones that are not null.
func organizationAnswer(t *testing.T, svc *Service, ctx context.Context, operation string) map[string]any {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	var selection []string
	for name, field := range svc.organizationType().Fields() {
		if _, object := graphql.GetNamed(field.Type).(*graphql.Object); object {
			name += " { id }"
		}
		selection = append(selection, name)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: operation + ` { ` + strings.Join(selection, " ") + ` } }`})
	if len(res.Errors) != 0 {
		t.Fatalf("%s = %v, want no error", operation, res.Errors)
	}
	answer, _ := res.Data.(map[string]any)["answer"].(map[string]any)
	maps.DeleteFunc(answer, func(_ string, v any) bool { return v == nil })
	return answer
}
