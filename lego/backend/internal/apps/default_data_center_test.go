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
	"testing"

	"github.com/graphql-go/graphql"
)

// defaultDataCenter names where a create that names no region runs, the data
// center such a create records: the dashboard's create pages state it in
// place of Render's Region picker (ADR128 D4, w10/m1021).
func TestDefaultDataCenterIsWhereARegionlessCreateRuns(t *testing.T) {
	svc, _ := newService(nil)
	schema, err := appsGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ defaultDataCenter { id name city country provider } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("defaultDataCenter: %v", res.Errors)
	}
	dc := res.Data.(map[string]any)["defaultDataCenter"].(map[string]any)
	want := map[string]any{"id": "fsn1", "name": "Falkenstein, Germany", "city": "Falkenstein", "country": "Germany", "provider": "Hetzner"}
	for k, v := range want {
		if dc[k] != v {
			t.Errorf("defaultDataCenter.%s = %v, want %v", k, dc[k], v)
		}
	}

	created := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { createService(name:"web", image:"nginx:1") { region dataCenter { id } } }`})
	if len(created.Errors) > 0 {
		t.Fatalf("createService: %v", created.Errors)
	}
	service := created.Data.(map[string]any)["createService"].(map[string]any)
	if got := service["dataCenter"].(map[string]any)["id"]; got != dc["id"] {
		t.Errorf("a regionless create records data center %v, defaultDataCenter says %v", got, dc["id"])
	}
}
