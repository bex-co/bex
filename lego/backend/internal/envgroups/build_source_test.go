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

package envgroups

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func buildSourceCarrier(id, repo, image string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      id,
			Namespace: "default",
			UID:       types.UID("uid-" + id),
			Labels: map[string]string{
				core.LabelTenant:      "default",
				core.LabelAppID:       id,
				core.LabelServiceName: id,
			},
		},
		Spec: appv1alpha1.AppSpec{
			Type:  appv1alpha1.TypeBuildSource,
			Repo:  repo,
			Image: image,
		},
	}
}

// TestImageBuildSourceRefusesEnvGroupLinkAcrossSurfaces pins w36/m835 t002
// (w34-routine/048, w34-routine/480): linking an env group to an image-backed
// build source is rejected with 400 across REST, GraphQL, and MCP before
// persisting any link or triggering a build (including with BUILD_AND_DEPLOY),
// while unauthorized callers still get 403 first, legacy unlinks stay safe
// without triggering builds, and git build sources continue linking.
func TestImageBuildSourceRefusesEnvGroupLinkAcrossSurfaces(t *testing.T) {
	imgID := ids.New(ids.BuildSource)
	gitID := ids.New(ids.BuildSource)

	t.Run("REST, GraphQL, and MCP reject image build source links before persisting", func(t *testing.T) {
		svc := newService(newFakeStore(),
			buildSourceCarrier(imgID, "", "docker.io/traefik/whoami:v1.10"),
			buildSourceCarrier(gitID, "https://github.com/acme/mono", ""),
		)
		built := 0
		svc.BuildBuildSource = func(context.Context, string) (string, error) {
			built++
			return "bld-1", nil
		}
		g, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
			Name:    "shared",
			EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
		})
		if err != nil {
			t.Fatal(err)
		}

		// Service-layer check for all deploy modes (including BUILD_AND_DEPLOY).
		for _, mode := range []DeployMode{"", DeployModeNoDeploy, DeployModeBuildAndDeploy} {
			_, err := svc.LinkService(core.WithBuildSources(testCtx()), g.ID, imgID, mode)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "image-backed") {
				t.Fatalf("LinkService(img, %q) = %v, want 400 image-backed", mode, err)
			}
		}

		// REST
		res := serveREST(svc, http.MethodPost, "/v1/build-sources/"+imgID+"/env-groups/"+g.ID, `{}`)
		if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "image-backed") {
			t.Fatalf("REST POST build-source env-group = %d %s, want 400 image-backed", res.Code, res.Body.String())
		}

		// GraphQL
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       testCtx(),
			RequestString: `mutation($id:String!,$s:String!){ linkEnvGroup(id:$id, serviceId:$s, deployMode:BUILD_AND_DEPLOY) { buildId deployId } }`,
			VariableValues: map[string]any{
				"id": g.ID,
				"s":  imgID,
			},
		})
		if !gqlRes.HasErrors() || !strings.Contains(gqlRes.Errors[0].Message, "image-backed") {
			t.Fatalf("GraphQL linkEnvGroup(img) = %+v, want 400 image-backed", gqlRes.Errors)
		}

		// MCP
		cs := mcpSession(t, svc)
		mcpRes, err := cs.CallTool(testCtx(), &mcp.CallToolParams{
			Name:      "link_env_group",
			Arguments: map[string]any{"id": g.ID, "serviceId": imgID, "deployMode": "BUILD_AND_DEPLOY"},
		})
		if err != nil {
			t.Fatalf("MCP link_env_group: %v", err)
		}
		text := mcpRes.Content[0].(*mcp.TextContent).Text
		if !mcpRes.IsError || !strings.Contains(text, "image-backed") {
			t.Fatalf("MCP link_env_group(img, BUILD_AND_DEPLOY) = isError=%v %q, want 400 image-backed", mcpRes.IsError, text)
		}

		// Verify zero persisted link and zero build triggered.
		after, err := svc.GetEnvGroup(testCtx(), g.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.ServiceLinks) != 0 || built != 0 {
			t.Fatalf("refused image link persisted state or built: links=%v built=%d", after.ServiceLinks, built)
		}

		// Positive control: git build source still links cleanly.
		if _, err := svc.LinkService(core.WithBuildSources(testCtx()), g.ID, gitID, DeployModeNoDeploy); err != nil {
			t.Fatalf("LinkService(git) = %v, want nil", err)
		}
	})

	t.Run("legacy unlink on image build source succeeds without triggering a build", func(t *testing.T) {
		carrier := buildSourceCarrier(imgID, "", "docker.io/traefik/whoami:v1.10")
		svc := newService(newFakeStore(), carrier)
		built := 0
		svc.BuildBuildSource = func(context.Context, string) (string, error) {
			built++
			return "bld-1", nil
		}
		g, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
			Name:    "legacy-group",
			EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		// Seed a legacy link directly in the group store (simulating git->image switch).
		stored, err := svc.Groups.GetEnvGroup(testCtx(), g.ID)
		if err != nil {
			t.Fatal(err)
		}
		stored.ServiceLinks = []string{imgID}
		if _, err := svc.Groups.UpdateEnvGroupMeta(testCtx(), stored); err != nil {
			t.Fatal(err)
		}

		if _, err := svc.UnlinkService(core.WithBuildSources(testCtx()), g.ID, imgID, DeployModeBuildAndDeploy); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("UnlinkService(img legacy, BUILD_AND_DEPLOY) = %v, want bad request", err)
		}
		if remaining, err := svc.Groups.GetEnvGroup(testCtx(), g.ID); err != nil || !slices.Contains(remaining.ServiceLinks, imgID) {
			t.Fatalf("refused unlink changed the legacy link: %+v, %v", remaining.ServiceLinks, err)
		}
		if _, err := svc.UnlinkService(core.WithBuildSources(testCtx()), g.ID, imgID, DeployModeNoDeploy); err != nil {
			t.Fatalf("UnlinkService(img legacy, NO_DEPLOY) = %v", err)
		}
		if built != 0 {
			t.Fatalf("UnlinkService on image build source triggered %d builds, want 0", built)
		}
		after, err := svc.GetEnvGroup(testCtx(), g.ID)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(after.ServiceLinks, imgID) {
			t.Fatalf("legacy link still present after unlink: %v", after.ServiceLinks)
		}
	})

	t.Run("unauthorized caller gets 403 before 400 image-backed refusal", func(t *testing.T) {
		svc := newService(newFakeStore(), buildSourceCarrier(imgID, "", "docker.io/traefik/whoami:v1.10"))
		g, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
			Name:    "authz-group",
			EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}},
		})
		if err != nil {
			t.Fatal(err)
		}
		svc.Authz = &fakeChecker{allow: false}
		if _, err := svc.LinkService(core.WithBuildSources(testCtx()), g.ID, imgID, DeployModeBuildAndDeploy); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("unauthorized LinkService(img) = %v, want ErrForbidden", err)
		}
	})
}
