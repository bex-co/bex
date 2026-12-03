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
	"context"
	"errors"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w1/m756: Render's registry credentials list says who added each credential
// (createdByEmail).

// creatorEmails is the identity directory: a former member keeps their email;
// an API key's client and an account since deleted have none.
type creatorEmails struct {
	emails map[string]string
	fail   bool
	reads  int
}

func (c *creatorEmails) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	c.reads++
	if c.fail {
		return nil, errors.New("kratos down")
	}
	out := map[string]string{}
	for _, s := range subjects {
		if e, ok := c.emails[s]; ok {
			out[s] = e
		}
	}
	return out, nil
}

func asSubject(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session", Human: true})
}

// createdByFixture holds one credential each by a member, a former member, an
// API key and an unrecorded creator (a row from before the column was filled).
func createdByFixture(t *testing.T) (*Service, *creatorEmails, map[string]string) {
	t.Helper()
	s, st, _ := newTestService()
	dir := &creatorEmails{emails: map[string]string{"kratos-alice": "alice@example.com", "kratos-bob": "bob@example.com"}}
	s.Emails = dir
	ids := map[string]string{}
	for name, ctx := range map[string]context.Context{
		"alice":  asSubject("kratos-alice"),
		"bob":    asSubject("kratos-bob"),
		"key":    core.WithIdentity(context.Background(), core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2}),
		"nobody": context.Background(),
	} {
		v, err := s.Create(ctx, CreateRequest{Name: name, Host: "ghcr.io", Username: name, Secret: "s3cret-" + name})
		if err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
		ids[name] = v.ID
	}
	if len(st.rows) != 4 {
		t.Fatalf("fixture rows = %d", len(st.rows))
	}
	return s, dir, ids
}

func createdByEmails(t *testing.T, s *Service, ctx context.Context) map[string]any {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: testSchema(s), Context: ctx,
		RequestString: `{ registryCredentials { name createdByEmail } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("registryCredentials: %v", res.Errors)
	}
	out := map[string]any{}
	for _, row := range res.Data.(map[string]any)["registryCredentials"].([]any) {
		r := row.(map[string]any)
		out[r["name"].(string)] = r["createdByEmail"]
	}
	return out
}

func TestCreatedByEmailNamesWhoAddedEachCredential(t *testing.T) {
	s, dir, ids := createdByFixture(t)
	got := createdByEmails(t, s, context.Background())
	want := map[string]any{"alice": "alice@example.com", "bob": "bob@example.com", "key": nil, "nobody": nil}
	for name, email := range want {
		if got[name] != email {
			t.Errorf("%s: createdByEmail = %v, want %v", name, got[name], email)
		}
	}
	if dir.reads != 1 {
		t.Errorf("the list read emails %d times, want once", dir.reads)
	}

	// The single read, and the create and update answers, carry it too.
	schema := testSchema(s)
	for _, q := range []string{
		`{ c: registryCredential(id: "` + ids["alice"] + `") { createdByEmail } }`,
		`mutation { c: updateRegistryCredential(id: "` + ids["alice"] + `", name: "renamed") { createdByEmail } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: %v", q, res.Errors)
		}
		if got := res.Data.(map[string]any)["c"].(map[string]any)["createdByEmail"]; got != "alice@example.com" {
			t.Errorf("%s: createdByEmail = %v", q, got)
		}
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: asSubject("kratos-alice"),
		RequestString: `mutation { c: createRegistryCredential(host: "ghcr.io", username: "x", authToken: "t") { createdByEmail } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("create: %v", res.Errors)
	}
	if got := res.Data.(map[string]any)["c"].(map[string]any)["createdByEmail"]; got != "alice@example.com" {
		t.Errorf("create answer: createdByEmail = %v", got)
	}

	// A selection without it reads nobody.
	before := dir.reads
	if res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ registryCredentials { id } }`}); len(res.Errors) > 0 || dir.reads != before {
		t.Errorf("a list without createdByEmail read emails: %v, %d reads", res.Errors, dir.reads-before)
	}
}

// A lookup that fails leaves every creator null and the list readable.
func TestCreatedByEmailLookupFailureNeverFailsTheList(t *testing.T) {
	s, dir, _ := createdByFixture(t)
	dir.fail = true
	for name, email := range createdByEmails(t, s, context.Background()) {
		if email != nil {
			t.Errorf("%s: createdByEmail = %v, want null", name, email)
		}
	}
}

// keyGrant answers one fixed grant for every API key.
type keyGrant core.KeyGrant

func (g keyGrant) APIKeyGrant(context.Context, string) (core.KeyGrant, error) {
	return core.KeyGrant(g), nil
}

// A scoped key reads a creator only with View workspace members. The
// catalog grants it with View registry credentials (both are the Workspaces
// read level), so every key that can list credentials reads it; a grant
// without it, should the two ever part, reads null rather than an email.
func TestCreatedByEmailNeedsViewWorkspaceMembersOnAScopedKey(t *testing.T) {
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-client", ClientID: "key-client", Method: core.MethodOAuth2})
	for name, tc := range map[string]struct {
		grant keyGrant
		want  any
	}{
		"no workspace members": {keyGrant{Grants: []core.KeyGrantEntry{{Permission: "deploys", Level: core.KeyLevelRead}}}, nil},
		"workspaces read":      {keyGrant{Grants: []core.KeyGrantEntry{{Permission: "workspaces", Level: core.KeyLevelRead}}}, "alice@example.com"},
		"All":                  {keyGrant(core.AllKeyGrant()), "alice@example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := createdByFixture(t)
			s.KeyGrants = tc.grant
			if got := createdByEmails(t, s, key)["alice"]; got != tc.want {
				t.Errorf("createdByEmail = %v, want %v", got, tc.want)
			}
		})
	}
}

// A member of another workspace reads neither the credential nor its creator.
func TestCreatedByEmailIsNotReadByAnotherWorkspacesMember(t *testing.T) {
	s, dir, ids := createdByFixture(t)
	other := &Service{Base: &core.Base{Namespace: "default", Workspace: coretest.Workspaces{"tea-other"}}, Store: s.Store, Secret: s.Secret, Emails: dir}
	before := dir.reads
	res := graphql.Do(graphql.Params{Schema: testSchema(other), Context: asSubject("kratos-mallory"),
		RequestString: `{ registryCredential(id: "` + ids["alice"] + `") { createdByEmail } }`})
	if len(res.Errors) == 0 || res.Errors[0].Message != core.ErrForbidden.Error() {
		t.Fatalf("errors = %v, want forbidden", res.Errors)
	}
	if dir.reads != before {
		t.Errorf("a refused read looked the creator up")
	}
}
