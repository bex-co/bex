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
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The GraphQL build source verbs reach the same service verbs as REST: a
// create, read, list, rename and delete round trip, with REST's refusals.
func TestBuildSourceGraphQLRoundTrip(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	do := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if res.HasErrors() {
			t.Fatalf("%s: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	created := do(`mutation { createBuildSource(ownerId:"tea-a", name:"Mono", git:{repoUrl:"https://github.com/acme/mono", branch:"main", runtime:"node", buildCommand:"npm ci"}) {
		id name ownerId git { repoUrl branch runtime registryCredentialId } image { imageUrl } serviceLinks { id } } }`)["createBuildSource"].(map[string]any)
	id, _ := created["id"].(string)
	git, _ := created["git"].(map[string]any)
	if !strings.HasPrefix(id, "bds-") || created["name"] != "Mono" || git["runtime"] != "node" || git["registryCredentialId"] != nil || created["image"] != nil {
		t.Fatalf("created = %+v", created)
	}
	if got := do(`{ buildSource(id:"` + id + `") { id name } }`)["buildSource"].(map[string]any); got["id"] != id {
		t.Fatalf("buildSource = %+v", got)
	}
	if list := do(`{ buildSources(ownerId:"tea-a") { id cursor } }`)["buildSources"].([]any); len(list) != 1 || list[0].(map[string]any)["cursor"] != id {
		t.Fatalf("buildSources = %+v", list)
	}
	if list := do(`{ buildSources(ownerId:"tea-a", name:["Other"]) { id } }`)["buildSources"].([]any); len(list) != 0 {
		t.Fatalf("buildSources filtered by another name = %+v", list)
	}
	if list := do(`{ buildSources(ownerId:"tea-a", cursor:"` + id + `") { id } }`)["buildSources"].([]any); len(list) != 0 {
		t.Fatalf("buildSources after the last cursor = %+v", list)
	}
	if res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ buildSources(ownerId:"tea-a", createdAfter:"yesterday") { id } }`}); !res.HasErrors() {
		t.Fatal("a malformed createdAfter was accepted; REST refuses it")
	}
	if got := do(`mutation { updateBuildSource(id:"` + id + `", name:"Monorepo") { name } }`)["updateBuildSource"].(map[string]any); got["name"] != "Monorepo" {
		t.Fatalf("updateBuildSource = %+v", got)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `mutation { createBuildSource(ownerId:"tea-a", name:"Both", git:{repoUrl:"https://github.com/acme/x"}, image:{imageUrl:"nginx:1"}) { id } }`})
	if !res.HasErrors() || !strings.Contains(res.Errors[0].Message, "exactly one of git or image") {
		t.Fatalf("git and image together = %+v, want REST's refusal", res.Errors)
	}
	if ok := do(`mutation { deleteBuildSource(id:"` + id + `") }`)["deleteBuildSource"]; ok != true {
		t.Fatalf("deleteBuildSource = %v", ok)
	}
}

// The MCP build source tools reach the same verbs.
func TestBuildSourceMCPTools(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	server := mcp.NewServer(&mcp.Implementation{Name: "bds-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "bds-test", Version: "0"}, nil).Connect(context.Background(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	call := func(tool string, args map[string]any) (map[string]any, bool) {
		t.Helper()
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		encoded, _ := json.Marshal(result.StructuredContent)
		_ = json.Unmarshal(encoded, &out)
		return out, result.IsError
	}

	created, failed := call("create_build_source", map[string]any{"name": "Mono",
		"git": map[string]any{"repoUrl": "https://github.com/acme/mono", "branch": "main", "runtime": "node", "buildCommand": "npm ci"}})
	id, _ := created["id"].(string)
	if failed || !strings.HasPrefix(id, "bds-") {
		t.Fatalf("create_build_source = %+v (error %v)", created, failed)
	}
	// The tool takes no ownerId: MCP names the workspace with workspaceId,
	// which the gateway moves into the context (w9/m180 production check).
	if _, failed := call("create_build_source", map[string]any{"ownerId": "tea-a", "name": "Owned",
		"git": map[string]any{"repoUrl": "https://github.com/acme/mono", "branch": "main", "runtime": "node", "buildCommand": "npm ci"}}); !failed {
		t.Error("create_build_source accepted ownerId, which the MCP gateway refuses")
	}
	if got, failed := call("get_build_source", map[string]any{"buildSourceId": id}); failed || got["name"] != "Mono" {
		t.Fatalf("get_build_source = %+v (error %v)", got, failed)
	}
	if got, failed := call("list_build_sources", map[string]any{"ownerId": "tea-a"}); failed || len(got["buildSources"].([]any)) != 1 {
		t.Fatalf("list_build_sources = %+v (error %v)", got, failed)
	}
	// It builds with no command, as a native service may (w6/m782).
	if got, failed := call("create_build_source", map[string]any{"name": "NoBuild",
		"git": map[string]any{"repoUrl": "https://github.com/acme/mono", "runtime": "node"}}); failed {
		t.Errorf("a native build source without a buildCommand was refused: %+v", got)
	}
	if _, failed := call("create_build_source", map[string]any{"name": "Bad",
		"git": map[string]any{"repoUrl": "https://github.com/acme/mono", "runtime": "cobol"}}); !failed {
		t.Error("create_build_source with a runtime outside Render's enum succeeded")
	}
	if _, failed := call("get_build_source", map[string]any{"buildSourceId": "bds-c185th5c2rvvnhbfiltg"}); !failed {
		t.Error("get_build_source of an unknown source succeeded")
	}
	if got, failed := call("delete_build_source", map[string]any{"buildSourceId": id}); failed || got["deleted"] != true {
		t.Fatalf("delete_build_source = %+v (error %v)", got, failed)
	}
}

// GraphQL linkBuildSource is REST's PATCH buildSourceId: a native source
// needs a start command, and the service then reports its buildSourceId.
func TestBuildSourceGraphQLLink(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	source, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	web, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1"})
	if err != nil {
		t.Fatal(err)
	}
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	link := func(args string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `mutation { linkBuildSource(serviceId:"` + web.ID + `", buildSourceId:"` + source.ID + `"` + args + `) { buildSourceId repo imagePath } }`})
	}
	if res := link(""); !res.HasErrors() || !strings.Contains(res.Errors[0].Message, "startCommand") {
		t.Fatalf("a native source without a start command = %+v, want REST's refusal", res.Errors)
	}
	if res := link(`, dryRun:true`); !res.HasErrors() || !strings.Contains(res.Errors[0].Message, "startCommand") {
		t.Fatalf("a dryRun link still refuses bad input: got %+v", res.Errors)
	}
	if res := link(`, startCommand:"node server.js", dryRun:true`); res.HasErrors() {
		t.Fatalf("dryRun link errors = %v", res.Errors)
	} else if got := res.Data.(map[string]any)["linkBuildSource"].(map[string]any); got["buildSourceId"] != source.ID || (got["imagePath"] != "" && got["imagePath"] != nil) {
		t.Fatalf("dryRun link = %+v, want previewed buildSourceId %s and cleared imagePath", got, source.ID)
	}
	if got := getTenantApp(t, svc.Client, "tea-a", "web"); got.Spec.BuildSource != nil {
		t.Fatalf("a dryRun link wrote the link: %+v", got.Spec.BuildSource)
	}
	res := link(`, startCommand:"node server.js"`)
	if res.HasErrors() {
		t.Fatal(res.Errors)
	}
	got := res.Data.(map[string]any)["linkBuildSource"].(map[string]any)
	if got["buildSourceId"] != source.ID || got["imagePath"] != "" && got["imagePath"] != nil {
		t.Fatalf("linked service = %+v, want buildSourceId %s and no image of its own", got, source.ID)
	}
}

// TestBuildSourceGraphQLCreateService covers w2/m612 t001: GraphQL
// createService(buildSourceId, ...) enforces Render's mutual exclusion,
// native/Docker/image command rules, and static-site refusal identically to
// REST POST /v1/services, and links a git source whatever region it and the
// service name (w10/m1020).
func TestBuildSourceGraphQLCreateService(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)

	nativeSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "NativeMono",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci", Region: "oregon"},
	})
	if err != nil {
		t.Fatal(err)
	}
	frankfurtSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "FrankfurtMono",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci", Region: "frankfurt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	dockerSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "DockerMono",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/docker", Branch: "main", Runtime: "docker", DockerfilePath: "deploy/Dockerfile", DockerContext: "deploy"},
	})
	if err != nil {
		t.Fatal(err)
	}
	imageSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgSrc",
		Image: &BuildSourceImage{ImageURL: "nginx:1.27"},
	})
	if err != nil {
		t.Fatal(err)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	exec := func(args string) *graphql.Result {
		t.Helper()
		return graphql.Do(graphql.Params{
			Schema:  schema,
			Context: ctx,
			RequestString: `mutation { createService(` + args + `) {
				id name type buildSourceId runtime buildCommand startCommand command dockerfilePath dockerContext repo imagePath region
			} }`,
		})
	}
	mustCreate := func(args string) map[string]any {
		t.Helper()
		res := exec(args)
		if res.HasErrors() {
			t.Fatalf("createService(%s): %v", args, res.Errors)
		}
		return res.Data.(map[string]any)["createService"].(map[string]any)
	}

	// 1. Native git Build Source across web_service, private_service, background_worker, cron_job.
	web := mustCreate(`ownerId:"tea-a", name:"gql-web", type:"web_service", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", startCommand:"node web.js"`)
	if web["buildSourceId"] != nativeSrc.ID || web["runtime"] != "node" || web["buildCommand"] != "npm ci" || web["startCommand"] != "node web.js" || web["repo"] != "" {
		t.Fatalf("web = %+v", web)
	}
	pserv := mustCreate(`ownerId:"tea-a", name:"gql-pserv", type:"private_service", plan:"starter", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", startCommand:"node internal.js"`)
	if pserv["buildSourceId"] != nativeSrc.ID || pserv["runtime"] != "node" || pserv["type"] != "private_service" {
		t.Fatalf("pserv = %+v", pserv)
	}
	worker := mustCreate(`ownerId:"tea-a", name:"gql-worker", type:"background_worker", plan:"starter", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", startCommand:"node worker.js"`)
	if worker["buildSourceId"] != nativeSrc.ID || worker["runtime"] != "node" || worker["type"] != "background_worker" {
		t.Fatalf("worker = %+v", worker)
	}
	cron := mustCreate(`ownerId:"tea-a", name:"gql-cron", type:"cron_job", plan:"starter", schedule:"*/5 * * * *", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", startCommand:"node job.js"`)
	if cron["buildSourceId"] != nativeSrc.ID || cron["runtime"] != "node" || cron["command"] != "node job.js" {
		t.Fatalf("cron = %+v", cron)
	}

	// 2. Docker git Build Source with and without dockerCommand.
	dweb := mustCreate(`ownerId:"tea-a", name:"gql-dweb", type:"web_service", buildSourceId:"` + dockerSrc.ID + `", dockerCommand:"./serve --port 8080"`)
	if dweb["buildSourceId"] != dockerSrc.ID || dweb["runtime"] != "docker" || dweb["dockerfilePath"] != "deploy/Dockerfile" || dweb["dockerContext"] != "deploy" || dweb["startCommand"] != "./serve --port 8080" {
		t.Fatalf("dweb = %+v", dweb)
	}
	dwebDefault := mustCreate(`ownerId:"tea-a", name:"gql-dweb-def", type:"web_service", buildSourceId:"` + dockerSrc.ID + `"`)
	if dwebDefault["buildSourceId"] != dockerSrc.ID || dwebDefault["runtime"] != "docker" || dwebDefault["startCommand"] != "" {
		t.Fatalf("dwebDefault = %+v", dwebDefault)
	}

	// 2b. A service links a git Build Source in another region, named or by
	// default, and reads back its own region (w10/m1020).
	fraWeb := mustCreate(`ownerId:"tea-a", name:"gql-fra-web", type:"web_service", region:"frankfurt", buildSourceId:"` + nativeSrc.ID + `", startCommand:"node x.js"`)
	if fraWeb["buildSourceId"] != nativeSrc.ID || fraWeb["region"] != "frankfurt" {
		t.Fatalf("frankfurt service on an oregon source = %+v", fraWeb)
	}
	oreWeb := mustCreate(`ownerId:"tea-a", name:"gql-ore-web", type:"web_service", region:"oregon", buildSourceId:"` + frankfurtSrc.ID + `", startCommand:"node x.js"`)
	if oreWeb["buildSourceId"] != frankfurtSrc.ID || oreWeb["region"] != "oregon" {
		t.Fatalf("oregon service on a frankfurt source = %+v", oreWeb)
	}
	ohioWeb := mustCreate(`ownerId:"tea-a", name:"gql-ohio-web", type:"web_service", region:"ohio", buildSourceId:"` + frankfurtSrc.ID + `", startCommand:"node x.js"`)
	if ohioWeb["buildSourceId"] != frankfurtSrc.ID || ohioWeb["region"] != "ohio" {
		t.Fatalf("ohio service on a frankfurt source = %+v", ohioWeb)
	}

	// 3. Image Build Source (region-independent) with optional dockerCommand and cron.
	iweb := mustCreate(`ownerId:"tea-a", name:"gql-iweb", type:"web_service", region:"singapore", buildSourceId:"` + imageSrc.ID + `", dockerCommand:"httpd -f -p 10000"`)
	if iweb["buildSourceId"] != imageSrc.ID || iweb["runtime"] != "image" || iweb["startCommand"] != "httpd -f -p 10000" {
		t.Fatalf("iweb = %+v", iweb)
	}
	icron := mustCreate(`ownerId:"tea-a", name:"gql-icron", type:"cron_job", plan:"starter", schedule:"0 * * * *", region:"singapore", buildSourceId:"` + imageSrc.ID + `", dockerCommand:"date"`)
	if icron["buildSourceId"] != imageSrc.ID || icron["runtime"] != "image" || icron["command"] != "date" {
		t.Fatalf("icron = %+v", icron)
	}

	// 4. Refusals: mutual exclusion, command rules, static_site.
	refusalCases := []struct {
		name     string
		args     string
		wantCode string
		wantSub  string
	}{
		{
			name:    "mutual exclusion repo",
			args:    `ownerId:"tea-a", name:"bad-repo", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", repo:"https://github.com/acme/x", startCommand:"node x.js"`,
			wantSub: "repo cannot be set with buildSourceId",
		},
		{
			name:    "mutual exclusion image",
			args:    `ownerId:"tea-a", name:"bad-img", buildSourceId:"` + imageSrc.ID + `", image:"nginx:1"`,
			wantSub: "image cannot be set with buildSourceId",
		},
		{
			name:    "mutual exclusion runtime",
			args:    `ownerId:"tea-a", name:"bad-rt", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", runtime:"node", startCommand:"node x.js"`,
			wantSub: "runtime cannot be set with buildSourceId",
		},
		{
			name:    "mutual exclusion branch",
			args:    `ownerId:"tea-a", name:"bad-br", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", branch:"main", startCommand:"node x.js"`,
			wantSub: "branch cannot be set with buildSourceId",
		},
		{
			name:     "native missing startCommand",
			args:     `ownerId:"tea-a", name:"bad-nostart", region:"oregon", buildSourceId:"` + nativeSrc.ID + `"`,
			wantCode: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
			wantSub:  "needs a startCommand",
		},
		{
			name:     "native forbids dockerCommand",
			args:     `ownerId:"tea-a", name:"bad-nativedocker", region:"oregon", buildSourceId:"` + nativeSrc.ID + `", dockerCommand:"node x.js"`,
			wantCode: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
			wantSub:  "takes startCommand, not dockerCommand",
		},
		{
			name:     "docker forbids startCommand",
			args:     `ownerId:"tea-a", name:"bad-dockerstart", buildSourceId:"` + dockerSrc.ID + `", startCommand:"./serve"`,
			wantCode: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
			wantSub:  "takes no startCommand",
		},
		{
			name:     "image forbids startCommand",
			args:     `ownerId:"tea-a", name:"bad-imgstart", buildSourceId:"` + imageSrc.ID + `", startCommand:"./serve"`,
			wantCode: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
			wantSub:  "takes no startCommand",
		},
		{
			name:    "both startCommand and dockerCommand refused",
			args:    `ownerId:"tea-a", name:"bad-bothcmd", buildSourceId:"` + dockerSrc.ID + `", startCommand:"a", dockerCommand:"b"`,
			wantSub: "cannot set both dockerCommand and startCommand",
		},
		{
			name:    "static_site refused",
			args:    `ownerId:"tea-a", name:"bad-static", type:"static_site", publishPath:"dist", buildSourceId:"` + dockerSrc.ID + `"`,
			wantSub: "a static_site cannot build from a build source",
		},
	}
	for _, tc := range refusalCases {
		t.Run(tc.name, func(t *testing.T) {
			res := exec(tc.args)
			if !res.HasErrors() {
				t.Fatalf("expected error, got data %+v", res.Data)
			}
			err := res.Errors[0]
			if tc.wantSub != "" && !strings.Contains(err.Message, tc.wantSub) {
				t.Errorf("error = %q, want substring %q", err.Message, tc.wantSub)
			}
			if tc.wantCode != "" {
				gotCode, _ := err.Extensions["code"].(string)
				if gotCode != tc.wantCode {
					var coded *core.CodedError
					if !errors.As(err.OriginalError(), &coded) || coded.Code != tc.wantCode {
						t.Errorf("error extensions.code = %q (orig %T: %v), want %s", gotCode, err.OriginalError(), err.OriginalError(), tc.wantCode)
					}
				}
			}
		})
	}
}

// TestBuildSourceMCPCreateTools covers w2/m612 t002: MCP create_web_service
// and create_cron_job accept buildSourceId (with runtime omitted), enforce
// Render's mutual exclusion and command rules identically to REST, and link a
// git source whatever region it and the service name (w10/m1020).
func TestBuildSourceMCPCreateTools(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)

	nativeSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "NativeMono",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci", Region: "oregon"},
	})
	if err != nil {
		t.Fatal(err)
	}
	dockerSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "DockerMono",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/docker", Branch: "main", Runtime: "docker", DockerfilePath: "Dockerfile"},
	})
	if err != nil {
		t.Fatal(err)
	}
	imageSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgSrc",
		Image: &BuildSourceImage{ImageURL: "nginx:1.27"},
	})
	if err != nil {
		t.Fatal(err)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "bds-create-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	a, b := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "bds-create-test", Version: "0"}, nil).Connect(context.Background(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })

	call := func(tool string, args map[string]any) (map[string]any, string, bool) {
		t.Helper()
		result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if result.StructuredContent != nil {
			encoded, _ := json.Marshal(result.StructuredContent)
			_ = json.Unmarshal(encoded, &out)
		}
		var text string
		for _, c := range result.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		return out, text, result.IsError
	}

	// 1. Valid creates: native web/worker, docker web, image web, native cron, image cron.
	for _, tc := range []struct {
		name        string
		tool        string
		args        map[string]any
		wantSource  string
		wantRuntime string
		wantRegion  string // "" when not checked
	}{
		{
			name:        "native web",
			tool:        "create_web_service",
			args:        map[string]any{"name": "mcp-web", "region": "oregon", "buildSourceId": nativeSrc.ID, "startCommand": "node api.js"},
			wantSource:  nativeSrc.ID,
			wantRuntime: "node",
		},
		{
			name:        "docker web with dockerCommand",
			tool:        "create_web_service",
			args:        map[string]any{"name": "mcp-dweb", "buildSourceId": dockerSrc.ID, "dockerCommand": "./serve"},
			wantSource:  dockerSrc.ID,
			wantRuntime: "docker",
		},
		{
			name:        "image worker no command",
			tool:        "create_web_service",
			args:        map[string]any{"name": "mcp-iworker", "type": "background_worker", "plan": "starter", "region": "singapore", "buildSourceId": imageSrc.ID},
			wantSource:  imageSrc.ID,
			wantRuntime: "image",
		},
		{
			name:        "native cron with startCommand",
			tool:        "create_cron_job",
			args:        map[string]any{"name": "mcp-ncron", "schedule": "*/5 * * * *", "plan": "starter", "region": "oregon", "buildSourceId": nativeSrc.ID, "startCommand": "node job.js"},
			wantSource:  nativeSrc.ID,
			wantRuntime: "node",
		},
		{
			name:        "image cron with dockerCommand",
			tool:        "create_cron_job",
			args:        map[string]any{"name": "mcp-icron", "schedule": "0 * * * *", "plan": "starter", "region": "singapore", "buildSourceId": imageSrc.ID, "dockerCommand": "date"},
			wantSource:  imageSrc.ID,
			wantRuntime: "image",
		},
		{
			name:        "frankfurt web on an oregon git source",
			tool:        "create_web_service",
			args:        map[string]any{"name": "mcp-fra-web", "region": "frankfurt", "buildSourceId": nativeSrc.ID, "startCommand": "node x.js"},
			wantSource:  nativeSrc.ID,
			wantRuntime: "node",
			wantRegion:  "frankfurt",
		},
		{
			name:        "frankfurt cron on an oregon git source",
			tool:        "create_cron_job",
			args:        map[string]any{"name": "mcp-fra-cron", "schedule": "*/5 * * * *", "plan": "starter", "region": "frankfurt", "buildSourceId": nativeSrc.ID, "startCommand": "node job.js"},
			wantSource:  nativeSrc.ID,
			wantRuntime: "node",
			wantRegion:  "frankfurt",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, text, isErr := call(tc.tool, tc.args)
			if isErr {
				t.Fatalf("%s failed: %s", tc.tool, text)
			}
			s, _ := out["service"].(map[string]any)
			details, _ := s["serviceDetails"].(map[string]any)
			if s["buildSourceId"] != tc.wantSource || details["runtime"] != tc.wantRuntime {
				t.Fatalf("service = %+v, want buildSourceId=%s runtime=%s", s, tc.wantSource, tc.wantRuntime)
			}
			if tc.wantRegion != "" && details["region"] != tc.wantRegion {
				t.Fatalf("service = %+v, want region %s", s, tc.wantRegion)
			}
		})
	}

	// 2. Refusals across both tools.
	for _, tc := range []struct {
		name    string
		tool    string
		args    map[string]any
		wantSub string
	}{
		{
			name:    "web mutual exclusion repo",
			tool:    "create_web_service",
			args:    map[string]any{"name": "bad-w1", "region": "oregon", "buildSourceId": nativeSrc.ID, "repo": "https://github.com/acme/x", "startCommand": "node x.js"},
			wantSub: "repo cannot be set with buildSourceId",
		},
		{
			name:    "web mutual exclusion runtime",
			tool:    "create_web_service",
			args:    map[string]any{"name": "bad-w2", "region": "oregon", "buildSourceId": nativeSrc.ID, "runtime": "node", "startCommand": "node x.js"},
			wantSub: "runtime cannot be set with buildSourceId",
		},
		{
			name:    "web native missing startCommand",
			tool:    "create_web_service",
			args:    map[string]any{"name": "bad-w4", "region": "oregon", "buildSourceId": nativeSrc.ID},
			wantSub: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
		},
		{
			name:    "web native forbids dockerCommand",
			tool:    "create_web_service",
			args:    map[string]any{"name": "bad-w5", "region": "oregon", "buildSourceId": nativeSrc.ID, "dockerCommand": "node x.js"},
			wantSub: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
		},
		{
			name:    "web image forbids startCommand",
			tool:    "create_web_service",
			args:    map[string]any{"name": "bad-w6", "buildSourceId": imageSrc.ID, "startCommand": "httpd"},
			wantSub: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
		},
		{
			name:    "cron docker forbids startCommand",
			tool:    "create_cron_job",
			args:    map[string]any{"name": "bad-c2", "schedule": "*/5 * * * *", "plan": "starter", "buildSourceId": dockerSrc.ID, "startCommand": "./job"},
			wantSub: "BUILD_SOURCE_COMMAND_INCOMPATIBLE",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, text, isErr := call(tc.tool, tc.args)
			if !isErr {
				t.Fatalf("%s succeeded, want error containing %q", tc.tool, tc.wantSub)
			}
			if !strings.Contains(text, tc.wantSub) {
				t.Errorf("%s error = %q, want substring %q", tc.tool, text, tc.wantSub)
			}
		})
	}
}

// w3/142: GraphQL BuildSource.latestBuild returns each build source's newest
// build in one batch store read, while REST and MCP JSON serialization omit it.
func TestBuildSourceGraphQLLatestBuild(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	gitSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "Mono",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node", BuildCommand: "npm ci"},
	})
	if err != nil {
		t.Fatal(err)
	}
	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "Base",
		Image: &BuildSourceImage{ImageURL: "docker.io/acme/base:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	emptySrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "Unbuilt",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/empty", Branch: "main", Runtime: "node", BuildCommand: "npm ci"},
	})
	if err != nil {
		t.Fatal(err)
	}

	gitDepID := ids.New(ids.Deploy)
	imgDepID := ids.New(ids.Deploy)
	gitBuildID, _ := ids.Rekind(ids.Build, gitDepID)
	imgBuildID, _ := ids.Rekind(ids.Build, imgDepID)
	t1 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 28, 10, 5, 0, 0, time.UTC)
	st.latestDeploys[gitSrc.ID] = store.Deploy{
		ID: gitDepID, AppID: gitSrc.ID, Status: store.DeployBuildInProgress,
		CreatedAt: t1, UpdatedAt: t2,
	}
	st.latestDeploys[imgSrc.ID] = store.Deploy{
		ID: imgDepID, AppID: imgSrc.ID, Status: store.DeployCreated,
		CreatedAt: t1, UpdatedAt: t1,
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	do := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if res.HasErrors() {
			t.Fatalf("%s: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	st.latestDeploysCalls = 0
	rows := do(`{ buildSources(ownerId:"tea-a") { id name latestBuild { id status createdAt updatedAt } } }`)["buildSources"].([]any)
	if st.latestDeploysCalls != 1 {
		t.Fatalf("LatestDeploysByApp calls = %d, want 1 batch read for all %d build sources", st.latestDeploysCalls, len(rows))
	}
	byID := map[string]map[string]any{}
	for _, raw := range rows {
		m := raw.(map[string]any)
		byID[m["id"].(string)] = m
	}

	gotGit, ok := byID[gitSrc.ID]["latestBuild"].(map[string]any)
	if !ok || gotGit["id"] != gitBuildID || gotGit["status"] != store.BuildRunInProgress ||
		gotGit["createdAt"] != t1.Format(time.RFC3339Nano) || gotGit["updatedAt"] != t2.Format(time.RFC3339Nano) {
		t.Fatalf("git latestBuild = %#v, want id=%s status=%s", byID[gitSrc.ID]["latestBuild"], gitBuildID, store.BuildRunInProgress)
	}
	gotImg, ok := byID[imgSrc.ID]["latestBuild"].(map[string]any)
	if !ok || gotImg["id"] != imgBuildID || gotImg["status"] != store.BuildRunSucceeded {
		t.Fatalf("image latestBuild = %#v, want id=%s status=%s", byID[imgSrc.ID]["latestBuild"], imgBuildID, store.BuildRunSucceeded)
	}
	if byID[emptySrc.ID]["latestBuild"] != nil {
		t.Fatalf("unbuilt latestBuild = %#v, want nil", byID[emptySrc.ID]["latestBuild"])
	}

	// Single read carries latestBuild too.
	single := do(`{ buildSource(id:"` + gitSrc.ID + `") { id latestBuild { id status } } }`)["buildSource"].(map[string]any)
	if lb, ok := single["latestBuild"].(map[string]any); !ok || lb["id"] != gitBuildID || lb["status"] != store.BuildRunInProgress {
		t.Fatalf("buildSource latestBuild = %#v, want id=%s", single["latestBuild"], gitBuildID)
	}

	// REST / MCP JSON serialization omits latestBuild (Render's public REST BuildSource has none).
	view, err := svc.GetBuildSource(ctx, gitSrc.ID)
	if err != nil {
		t.Fatal(err)
	}
	rawJSON, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rawJSON), "latestBuild") {
		t.Fatalf("BuildSourceView JSON leaked latestBuild: %s", rawJSON)
	}
}

// w34-routine/019: GraphQL service, server, services, linkBuildSource, and
// sibling service-returning mutations project build-source-linked services
// through linkedBuildView — matching REST, MCP, and createService — and
// services(ownerId) reads each linked build source at most once per page
// (paging first, so off-page carriers are not read).
func TestBuildSourceGraphQLServiceLinkedBuildView(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)

	nativeSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "NativeSrc",
		Git: &BuildSourceGit{
			RepoURL: "https://github.com/acme/mono", Branch: "main",
			Runtime: "node", BuildCommand: "npm ci && npm run build",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dockerSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "DockerSrc",
		Git: &BuildSourceGit{
			RepoURL: "https://github.com/acme/docker", Branch: "main",
			Runtime: "docker", DockerfilePath: "deploy/api.Dockerfile", DockerContext: "deploy",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	imageSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImageSrc",
		Image: &BuildSourceImage{ImageURL: "docker.io/traefik/whoami:v1.10"},
	})
	if err != nil {
		t.Fatal(err)
	}

	reads := map[string]int{}
	svc.Client = interceptor.NewClient(svc.Client.(client.WithWatch), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			var o client.ListOptions
			o.ApplyOptions(opts)
			if o.LabelSelector != nil {
				if id, ok := o.LabelSelector.RequiresExactMatch(core.LabelAppID); ok && strings.HasPrefix(id, "bds-") {
					reads[id]++
				}
			}
			return c.List(ctx, list, opts...)
		},
	})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	doGQL := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if res.HasErrors() {
			t.Fatalf("%s: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	// Create services linked to each build source kind (plus two on nativeSrc to
	// verify single-read carrier caching, and one unlinked control service).
	// Also create one initially unlinked service to link via GraphQL linkBuildSource.
	nativeWeb1, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-a-native-1", Type: appv1alpha1.TypeWebService,
		Plan: "starter", BuildSourceID: nativeSrc.ID, StartCommand: "node one.js",
	})
	if err != nil {
		t.Fatal(err)
	}
	nativeWeb2, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-b-native-2", Type: appv1alpha1.TypeWebService,
		BuildSourceID: nativeSrc.ID, StartCommand: "node two.js",
	})
	if err != nil {
		t.Fatal(err)
	}
	dockerWeb, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-c-docker", Type: appv1alpha1.TypeWebService,
		BuildSourceID: dockerSrc.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	imageWebToLink, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-d-image-linked", Type: appv1alpha1.TypeWebService,
		Image: "nginx:1.27",
	})
	if err != nil {
		t.Fatal(err)
	}
	plainImg, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-e-plain-img", Type: appv1alpha1.TypeWebService,
		Image: "nginx:1.27",
	})
	if err != nil {
		t.Fatal(err)
	}

	const fields = `id name immutableName buildSourceId runtime buildCommand dockerContext dockerfilePath`

	// 1. Mutation.linkBuildSource must return the build source's runtime and build settings.
	// Note: buildSourceStore inherits fakeStore's constant "srv-test" ID for every service,
	// so services are addressed by their unique immutableName (matching TestLinkedServiceReadsItsBuildSourceRuntime).
	linked := doGQL(`mutation { linkBuildSource(serviceId:"` + imageWebToLink.Name + `", buildSourceId:"` + imageSrc.ID + `") { ` + fields + ` } }`)["linkBuildSource"].(map[string]any)
	if linked["buildSourceId"] != imageSrc.ID || linked["runtime"] != "image" || linked["buildCommand"] != "" || linked["dockerContext"] != "" || linked["dockerfilePath"] != "" {
		t.Fatalf("linkBuildSource(image) = %+v, want buildSourceId=%s runtime=image", linked, imageSrc.ID)
	}

	// Also verify linkBuildSource on a Docker build source populates dockerfilePath & dockerContext,
	// and on a native build source populates runtime & buildCommand.
	tempToLink, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "svc-f-relink", Type: appv1alpha1.TypeWebService, Image: "nginx:1.27",
	})
	if err != nil {
		t.Fatal(err)
	}
	linkedDocker := doGQL(`mutation { linkBuildSource(serviceId:"` + tempToLink.Name + `", buildSourceId:"` + dockerSrc.ID + `") { ` + fields + ` } }`)["linkBuildSource"].(map[string]any)
	if linkedDocker["runtime"] != "docker" || linkedDocker["dockerfilePath"] != "deploy/api.Dockerfile" || linkedDocker["dockerContext"] != "deploy" {
		t.Fatalf("linkBuildSource(docker) = %+v, want runtime=docker dockerfilePath=deploy/api.Dockerfile dockerContext=deploy", linkedDocker)
	}
	linkedNative := doGQL(`mutation { linkBuildSource(serviceId:"` + tempToLink.Name + `", buildSourceId:"` + nativeSrc.ID + `", startCommand:"node relink.js") { ` + fields + ` } }`)["linkBuildSource"].(map[string]any)
	if linkedNative["runtime"] != "node" || linkedNative["buildCommand"] != "npm ci && npm run build" || linkedNative["dockerfilePath"] != "" || linkedNative["dockerContext"] != "" {
		t.Fatalf("linkBuildSource(native) = %+v, want runtime=node buildCommand='npm ci && npm run build'", linkedNative)
	}

	// 2. Sibling GraphQL service-returning mutations on linked services preserve linkedBuildView.
	for _, tc := range []struct {
		name, field, query string
	}{
		{"setDisplayName", "setDisplayName", `mutation { setDisplayName(id:"` + nativeWeb1.Name + `", displayName:"Renamed") { ` + fields + ` } }`},
		{"setStartCommand", "setStartCommand", `mutation { setStartCommand(id:"` + nativeWeb1.Name + `", command:"node one-v2.js") { ` + fields + ` } }`},
		{"scaleService", "scaleService", `mutation { scaleService(id:"` + nativeWeb1.Name + `", numInstances:2) { ` + fields + ` } }`},
		{"suspendService", "suspendService", `mutation { suspendService(id:"` + nativeWeb1.Name + `") { ` + fields + ` } }`},
		{"resumeService", "resumeService", `mutation { resumeService(id:"` + nativeWeb1.Name + `") { ` + fields + ` } }`},
	} {
		got := doGQL(tc.query)[tc.field].(map[string]any)
		if got["runtime"] != "node" || got["buildCommand"] != "npm ci && npm run build" || got["buildSourceId"] != nativeSrc.ID {
			t.Errorf("%s = %+v, want runtime=node buildCommand='npm ci && npm run build'", tc.name, got)
		}
	}

	// 3. Cross-surface parity: GraphQL service(id) & server(id) match REST GET /v1/services/{id}
	//    and MCP get_service for native, Docker, image linked services, plus unlinked control.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restGet := func(id string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+id, nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/services/%s = %d %s", id, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "bds-gql-parity", Version: "0"}, nil)
	svc.RegisterMCP(mcpSrv)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := mcpSrv.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	mcpClient, err := mcp.NewClient(&mcp.Implementation{Name: "bds-gql-parity", Version: "0"}, nil).Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mcpClient.Close() })
	mcpCall := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		res, err := mcpClient.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if res.IsError {
			t.Fatalf("mcp %s error: %+v", tool, res.Content)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	type wantView struct {
		name, buildSourceID, runtime, buildCommand, dockerContext, dockerfilePath string
	}
	wants := []wantView{
		{nativeWeb1.Name, nativeSrc.ID, "node", "npm ci && npm run build", "", ""},
		{nativeWeb2.Name, nativeSrc.ID, "node", "npm ci && npm run build", "", ""},
		{dockerWeb.Name, dockerSrc.ID, "docker", "", "deploy", "deploy/api.Dockerfile"},
		{imageWebToLink.Name, imageSrc.ID, "image", "", "", ""},
		{plainImg.Name, "", "image", "", "", ""},
		{tempToLink.Name, nativeSrc.ID, "node", "npm ci && npm run build", "", ""},
	}
	for _, w := range wants {
		for _, field := range []string{"service", "server"} {
			got := doGQL(`{ ` + field + `(id:"` + w.name + `") { ` + fields + ` } }`)[field].(map[string]any)
			if got["runtime"] != w.runtime || got["buildCommand"] != w.buildCommand || got["dockerContext"] != w.dockerContext || got["dockerfilePath"] != w.dockerfilePath {
				t.Errorf("GraphQL %s(%s) = %+v, want runtime=%q buildCommand=%q dockerContext=%q dockerfilePath=%q",
					field, w.name, got, w.runtime, w.buildCommand, w.dockerContext, w.dockerfilePath)
			}
		}
		restDetails := restGet(w.name)["serviceDetails"].(map[string]any)
		if restDetails["runtime"] != w.runtime {
			t.Errorf("REST GET %s runtime = %v, want %q", w.name, restDetails["runtime"], w.runtime)
		}
		mcpDetails := mcpCall("get_service", map[string]any{"serviceId": w.name})["serviceDetails"].(map[string]any)
		if mcpDetails["runtime"] != w.runtime {
			t.Errorf("MCP get_service %s runtime = %v, want %q", w.name, mcpDetails["runtime"], w.runtime)
		}
	}

	// 4. Query.services(ownerId): returns linked build settings for every service and
	//    caches each build source carrier to at most one read per page.
	clear(reads)
	listed := doGQL(`{ services(ownerId:"tea-a") { ` + fields + ` } }`)["services"].([]any)
	if len(listed) != len(wants) {
		t.Fatalf("services(ownerId) len = %d, want %d", len(listed), len(wants))
	}
	byName := map[string]map[string]any{}
	for _, raw := range listed {
		m := raw.(map[string]any)
		byName[m["immutableName"].(string)] = m
	}
	for _, w := range wants {
		got := byName[w.name]
		if got == nil {
			t.Fatalf("services(ownerId) missing %s", w.name)
		}
		if got["runtime"] != w.runtime || got["buildCommand"] != w.buildCommand || got["dockerContext"] != w.dockerContext || got["dockerfilePath"] != w.dockerfilePath {
			t.Errorf("services[%s] = %+v, want runtime=%q buildCommand=%q dockerContext=%q dockerfilePath=%q",
				w.name, got, w.runtime, w.buildCommand, w.dockerContext, w.dockerfilePath)
		}
	}
	// Three services link nativeSrc, one links dockerSrc, one links imageSrc:
	// each carrier must be read exactly once for the entire page.
	wantReads := map[string]int{nativeSrc.ID: 1, dockerSrc.ID: 1, imageSrc.ID: 1}
	if !reflect.DeepEqual(reads, wantReads) {
		t.Errorf("services(ownerId) carrier reads = %v, want %v (at most one read per build source per page)", reads, wantReads)
	}

	// 5. Paging happens BEFORE linkedBuildView: a page of limit:1 reads at most
	//    the single build source referenced by that 1-item page (never off-page carriers).
	clear(reads)
	firstPage := doGQL(`{ services(ownerId:"tea-a", limit:1) { ` + fields + ` } }`)["services"].([]any)
	if len(firstPage) != 1 {
		t.Fatalf("services(limit:1) len = %d, want 1", len(firstPage))
	}
	firstBSID, _ := firstPage[0].(map[string]any)["buildSourceId"].(string)
	wantPagedReads := map[string]int{}
	if firstBSID != "" {
		wantPagedReads[firstBSID] = 1
	}
	if !reflect.DeepEqual(reads, wantPagedReads) {
		t.Errorf("services(limit:1) carrier reads = %v, want %v (off-page carriers must not be read)", reads, wantPagedReads)
	}
}

type buildSourceRoleAuthz struct {
	allowed map[string]map[string]bool
}

func (c buildSourceRoleAuthz) Check(_ context.Context, user, relation, _ string) (bool, error) {
	return c.allowed[user][relation], nil
}

// TestBuildSourceLatestBuildRedactedWithoutViewActivity pins w36/m835 t004
// (w34-routine/297): Billing callers (and Billing-minted API keys) retain
// inventory access on ListBuildSources / GetBuildSource, while LatestBuild is
// redacted (nil / GraphQL null) without querying latestDeploysByApp; Viewer
// and higher roles continue seeing LatestBuild.
func TestBuildSourceLatestBuildRedactedWithoutViewActivity(t *testing.T) {
	svc, st, adminCtx := newBuildSourceService(t)
	gitSrc, err := svc.CreateBuildSource(adminCtx, CreateBuildSourceRequest{
		Name: "act-git",
		Git:  &BuildSourceGit{RepoURL: "https://github.com/acme/repo", Runtime: "docker"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t1 := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	depID := "dep-0123456789abcdefghij"
	st.latestDeploys[gitSrc.ID] = store.Deploy{
		ID: depID, AppID: gitSrc.ID, Status: store.DeployLive,
		Repo: "https://github.com/acme/repo", Runtime: "docker",
		CreatedAt: t1, UpdatedAt: t1,
	}

	svc.Base.Workspace = fakeWorkspace{
		"user-a":      "tea-a",
		"billing":     "tea-a",
		"key-billing": "tea-a",
		"viewer":      "tea-a",
	}
	svc.Authz = buildSourceRoleAuthz{
		allowed: map[string]map[string]bool{
			"user:billing":     {core.RelCanView: true},
			"user:key-billing": {core.RelCanView: true, core.RelCanViewActivity: true},
			"user:viewer":      {core.RelCanView: true, core.RelCanViewActivity: true},
		},
	}
	svc.KeyCreators = coretest.KeyCreators{"key-billing": "billing"}

	billingCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "billing", Method: core.MethodSession}), "tea-a")
	billingKeyCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "key-billing", ClientID: "key-billing", Method: core.MethodOAuth2}), "tea-a")
	viewerCtx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: core.MethodSession}), "tea-a")

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Billing and Billing-minted API key see inventory entry with latestBuild: null and zero deploy reads.
	for name, ctx := range map[string]context.Context{"billing": billingCtx, "billing-key": billingKeyCtx} {
		st.latestDeploysCalls = 0
		got, err := svc.GetBuildSource(ctx, gitSrc.ID)
		if err != nil {
			t.Fatalf("%s GetBuildSource: %v", name, err)
		}
		if got.ID != gitSrc.ID || got.LatestBuild != nil {
			t.Fatalf("%s GetBuildSource = %+v, want inventory entry with LatestBuild == nil", name, got)
		}
		list, err := svc.ListBuildSources(ctx, "tea-a", BuildSourceFilter{})
		if err != nil || len(list) != 1 || list[0].LatestBuild != nil {
			t.Fatalf("%s ListBuildSources = %+v (%v), want 1 entry with LatestBuild == nil", name, list, err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `{ buildSource(id:"` + gitSrc.ID + `") { id latestBuild { id status } } buildSources(ownerId:"tea-a") { id latestBuild { id status } } }`,
		})
		if gqlRes.HasErrors() {
			t.Fatalf("%s GraphQL: %v", name, gqlRes.Errors)
		}
		data := gqlRes.Data.(map[string]any)
		if data["buildSource"].(map[string]any)["latestBuild"] != nil {
			t.Fatalf("%s GraphQL buildSource.latestBuild = %#v, want nil", name, data["buildSource"])
		}
		if data["buildSources"].([]any)[0].(map[string]any)["latestBuild"] != nil {
			t.Fatalf("%s GraphQL buildSources[0].latestBuild = %#v, want nil", name, data["buildSources"])
		}
		if st.latestDeploysCalls != 0 {
			t.Fatalf("%s called LatestDeploysByApp %d times, want 0", name, st.latestDeploysCalls)
		}
	}

	// Viewer retains full latestBuild visibility.
	st.latestDeploysCalls = 0
	gotV, err := svc.GetBuildSource(viewerCtx, gitSrc.ID)
	if err != nil || gotV.LatestBuild == nil || gotV.LatestBuild.ID != "bld-0123456789abcdefghij" {
		t.Fatalf("Viewer GetBuildSource = %+v (%v), want LatestBuild populated", gotV, err)
	}
	listV, err := svc.ListBuildSources(viewerCtx, "tea-a", BuildSourceFilter{})
	if err != nil || len(listV) != 1 || listV[0].LatestBuild == nil {
		t.Fatalf("Viewer ListBuildSources = %+v (%v), want LatestBuild populated", listV, err)
	}
}
