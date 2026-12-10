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

package apps

// verified_domains_test.go is w4/817: Render's Logs page reads
// `server(id) { id verifiedDomains }` (ServerVerifiedDomains) and names those
// domains in the Request host filter's example, whatever traffic the service
// had. bex's hint read the hosts request lines used, so a quiet service showed
// none.

import (
	"context"
	"slices"
	"testing"

	"github.com/graphql-go/graphql"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestServerVerifiedDomainsAreTheHostsTheServiceIsServedAt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		app     func() *appv1alpha1.App
		domains []string
	}{
		{
			// No custom domain: its platform subdomain, which Render's
			// service header counts among the verified domains.
			name: "platform subdomain only",
			app: func() *appv1alpha1.App {
				a := typedApp("web", appv1alpha1.TypeWebService)
				a.Status.URL = "https://web.onbex.co"
				a.Status.URLs = []string{"https://web.onbex.co"}
				return a
			},
			domains: []string{"web.onbex.co"},
		},
		{
			// A verified custom domain beside it, in the order the service's
			// public URLs give them.
			name: "custom domains",
			app: func() *appv1alpha1.App {
				a := typedApp("web", appv1alpha1.TypeWebService)
				a.Status.URL = "https://web.onbex.co"
				a.Status.URLs = []string{"https://web.onbex.co", "https://example.com", "https://www.example.com"}
				return a
			},
			domains: []string{"web.onbex.co", "example.com", "www.example.com"},
		},
		{
			name: "static site",
			app: func() *appv1alpha1.App {
				a := typedApp("site", appv1alpha1.TypeStaticSite)
				a.Status.URL = "https://site.onbex.co"
				a.Status.URLs = []string{"https://site.onbex.co"}
				return a
			},
			domains: []string{"site.onbex.co"},
		},
		{
			// A private service's status URL is its internal address: no
			// domain.
			name: "private service",
			app: func() *appv1alpha1.App {
				return internalStatusApp("web", appv1alpha1.TypePrivateService)
			},
			domains: []string{},
		},
		{
			name: "background worker",
			app: func() *appv1alpha1.App {
				return typedApp("web", appv1alpha1.TypeBackgroundWorker)
			},
			domains: []string{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := tc.app()
			svc, _ := newService(nil, a)
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatalf("schema: %v", err)
			}
			// The dashboard's ServerVerifiedDomains, word for word.
			res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
				RequestString:  `query ServerVerifiedDomains($id: String!) { server(id: $id) { id verifiedDomains } }`,
				VariableValues: map[string]any{"id": a.Name}})
			if len(res.Errors) > 0 {
				t.Fatalf("gql: %v", res.Errors)
			}
			raw := res.Data.(map[string]any)["server"].(map[string]any)["verifiedDomains"].([]any)
			got := make([]string, 0, len(raw))
			for _, d := range raw {
				got = append(got, d.(string))
			}
			if !slices.Equal(got, tc.domains) {
				t.Errorf("verifiedDomains = %q, want %q", got, tc.domains)
			}
		})
	}
}

// A deleting service's routes are withdrawn, so it names no domain.
func TestDeletingServiceHasNoVerifiedDomains(t *testing.T) {
	a := deletingApp("torn")
	a.Status.URL = "https://torn.onbex.co"
	a.Status.URLs = []string{"https://torn.onbex.co"}
	if got := view(a).VerifiedDomains(); len(got) != 0 {
		t.Fatalf("VerifiedDomains() of a deleting service = %q, want none", got)
	}
}
