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

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/managedoidc"
)

// The dashboard's OIDC recommendation reads which providers it may name
// (w1/m701 t003): none on an install without the issuer, the fixed list on
// one with it. The field takes no argument, so nothing a card holds reaches
// it.
func TestManagedOIDCRecommendedProvidersFollowsTheIssuer(t *testing.T) {
	for _, issuer := range []bool{false, true} {
		s := &Service{ManagedOIDC: issuer}
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: s.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		field := schema.QueryType().Fields()["managedOidcRecommendedProviders"]
		if field == nil || len(field.Args) != 0 {
			t.Fatalf("managedOidcRecommendedProviders = %+v, want a field with no argument", field)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: "{ managedOidcRecommendedProviders }"})
		if len(res.Errors) > 0 {
			t.Fatalf("issuer %v: %v", issuer, res.Errors)
		}
		raw, _ := json.Marshal(res.Data)
		var got struct {
			Providers []string `json:"managedOidcRecommendedProviders"`
		}
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		want := managedoidc.RecommendedProviders(issuer)
		if got.Providers == nil || !slices.Equal(got.Providers, want) {
			t.Errorf("issuer %v: managedOidcRecommendedProviders = %#v, want %#v", issuer, got.Providers, want)
		}
		if !issuer && len(got.Providers) != 0 {
			t.Errorf("an install without the issuer recommends %v", got.Providers)
		}
	}
}
