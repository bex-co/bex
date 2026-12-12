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
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A build source is a create path too (w10/m1020 t002): a git source and an
// image source each record the data center fsn1, a git source that names no
// region records frankfurt, and GraphQL serves the data center on BuildSource.
func TestBuildSourceCreateRecordsTheDataCenter(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	git, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "Mono", Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker"},
	})
	if err != nil {
		t.Fatalf("create git source: %v", err)
	}
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatalf("create image source: %v", err)
	}
	if git.Git == nil || git.Git.Region != "frankfurt" {
		t.Errorf("git source with no region reads back %+v, want region frankfurt", git.Git)
	}

	var apps appv1alpha1.AppList
	if err := svc.Client.List(ctx, &apps); err != nil {
		t.Fatal(err)
	}
	if len(apps.Items) != 2 {
		t.Fatalf("stored %d carriers, want 2", len(apps.Items))
	}
	for i := range apps.Items {
		if dc := apps.Items[i].Annotations[resourcemeta.AnnotDataCenter]; dc != "fsn1" {
			t.Errorf("carrier %s records data center %q, want fsn1", apps.Items[i].Name, dc)
		}
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{git.ID, image.ID} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString: `{ buildSource(id:"` + id + `") { dataCenter { id name city country provider } } }`})
		if res.HasErrors() {
			t.Fatalf("buildSource %s: %v", id, res.Errors)
		}
		dc, _ := res.Data.(map[string]any)["buildSource"].(map[string]any)["dataCenter"].(map[string]any)
		if dc["id"] != "fsn1" || dc["name"] != "Falkenstein, Germany" || dc["provider"] != "Hetzner" {
			t.Errorf("buildSource %s dataCenter = %v, want fsn1, Falkenstein, Germany, Hetzner", id, dc)
		}
	}
}
