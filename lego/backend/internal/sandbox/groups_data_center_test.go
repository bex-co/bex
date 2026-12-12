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

package sandbox

import (
	"testing"

	"github.com/graphql-go/graphql"
)

// A sandbox group reports, on GraphQL, the data center its sandboxes run in:
// the one its region maps to, fsn1 for every Render region and for a
// development cluster's own BEX_REGION alike (ADR128, w10/m1020).
func TestSandboxGroupServesItsDataCenter(t *testing.T) {
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{"group": &graphql.Field{
			Type: sandboxGroupGQLType,
			Args: graphql.FieldConfigArgument{"region": &graphql.ArgumentConfig{Type: graphql.String}},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return Group{ID: "sbg-1", Region: p.Args["region"].(string)}, nil
			},
		}},
	})})
	if err != nil {
		t.Fatal(err)
	}
	for _, region := range []string{"frankfurt", "oregon", "local-capd"} {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: `query($r: String) { group(region: $r) { region dataCenter { id name city country provider } } }`,
			VariableValues: map[string]any{"r": region}})
		if len(res.Errors) > 0 {
			t.Fatalf("region %q: %v", region, res.Errors)
		}
		group := res.Data.(map[string]any)["group"].(map[string]any)
		dc, _ := group["dataCenter"].(map[string]any)
		if dc["id"] != "fsn1" || dc["name"] != "Falkenstein, Germany" || dc["city"] != "Falkenstein" || dc["country"] != "Germany" || dc["provider"] != "Hetzner" {
			t.Errorf("region %q: dataCenter = %v, want fsn1, Falkenstein, Germany, Hetzner", region, group["dataCenter"])
		}
	}
}

// A sandbox reports the data center it runs in too, the one its region maps
// to: the group page's drawer names it in place of the region (ADR128,
// w10/m1021).
func TestSandboxServesItsDataCenter(t *testing.T) {
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{"sandbox": &graphql.Field{
			Type: sandboxGQLType,
			Args: graphql.FieldConfigArgument{"region": &graphql.ArgumentConfig{Type: graphql.String}},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return Sandbox{ID: "sbx-1", Region: p.Args["region"].(string)}, nil
			},
		}},
	})})
	if err != nil {
		t.Fatal(err)
	}
	for _, region := range []string{"oregon", "fsn1", ""} {
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: `query($r: String) { sandbox(region: $r) { dataCenter { id name } } }`,
			VariableValues: map[string]any{"r": region}})
		if len(res.Errors) > 0 {
			t.Fatalf("region %q: %v", region, res.Errors)
		}
		dc, _ := res.Data.(map[string]any)["sandbox"].(map[string]any)["dataCenter"].(map[string]any)
		if dc["id"] != "fsn1" || dc["name"] != "Falkenstein, Germany" {
			t.Errorf("region %q: dataCenter = %v, want fsn1, Falkenstein, Germany", region, dc)
		}
	}
}
