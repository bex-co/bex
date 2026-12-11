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
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w33/027: a service linked to a build source takes its build from the
// source, so no update stores a build command on it, and its command follows
// the link rule (buildSourceStartRule) on every surface: a native source's
// service keeps a start command, and a Docker or image source's takes its
// command as dockerCommand on REST, where the key says which.

const (
	linkedBuildCommandRefused = "buildCommand cannot be set on a service linked to a build source; the build source provides it"
	linkedStartRequired       = "builds with a native runtime, so the service needs a startCommand"
	linkedTakesNoStart        = "uses a Docker or image runtime, which takes no startCommand"
	linkedTakesNoDocker       = "builds with a native runtime, so the service takes startCommand, not dockerCommand"
)

// linkedCommandsService is workspace tea-a with a native, a Docker and an
// image build source and services linked to each: web service api and cron
// job on the native source, dweb and cron djob on the Docker one, iweb on the
// image.
func linkedCommandsService(t *testing.T) (*Service, context.Context) {
	t.Helper()
	svc, _, ctx := newBuildSourceService(t)
	ctx = core.WithWorkspace(ctx, "tea-a")
	// Lowercase names, which the Blueprint export validates.
	mono := monorepoSource
	mono.Name = "mono"
	native, err := svc.CreateBuildSource(ctx, mono)
	if err != nil {
		t.Fatal(err)
	}
	docker, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "docker", Git: &BuildSourceGit{
		RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker",
	}})
	if err != nil {
		t.Fatal(err)
	}
	image, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "img", Image: &BuildSourceImage{ImageURL: "busybox:1.36.1"}})
	if err != nil {
		t.Fatal(err)
	}
	cron := func(name, source, command string, docker bool) CreateRequest {
		return CreateRequest{OwnerID: "tea-a", Name: name, Type: appv1alpha1.TypeCronJob, Schedule: "0 3 * * *", Plan: "starter",
			BuildSourceID: source, Command: command, startIsDockerCommand: docker}
	}
	for _, req := range []CreateRequest{
		{OwnerID: "tea-a", Name: "api", Type: appv1alpha1.TypeWebService, BuildSourceID: native.ID, StartCommand: "node api.js"},
		cron("job", native.ID, "node job.js", false),
		{OwnerID: "tea-a", Name: "dweb", Type: appv1alpha1.TypeWebService, BuildSourceID: docker.ID, StartCommand: "./server", startIsDockerCommand: true},
		cron("djob", docker.ID, "./report", true),
		{OwnerID: "tea-a", Name: "iweb", Type: appv1alpha1.TypeWebService, BuildSourceID: image.ID, StartCommand: "httpd -f -p 10000", startIsDockerCommand: true},
	} {
		if _, err := svc.Create(ctx, req); err != nil {
			t.Fatalf("create %s: %v", req.Name, err)
		}
	}
	return svc, ctx
}

// linkedCommandWrite writes one command field of a linked service through one
// surface and reports the refusal text, or "" when it was accepted.
type linkedCommandWrite func(t *testing.T, svc *Service, ctx context.Context, name, field, value string) string

// linkedRESTPatch sends field inside envSpecificDetails, as Render's CLI and
// API clients do. A cron's command is startCommand there (w9/m165).
func linkedRESTPatch(t *testing.T, svc *Service, ctx context.Context, name, field, value string) string {
	t.Helper()
	if field == "command" {
		field = "startCommand"
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	body, _ := json.Marshal(map[string]any{"serviceDetails": map[string]any{"envSpecificDetails": map[string]any{field: value}}})
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/"+name, strings.NewReader(string(body))).WithContext(ctx))
	switch rec.Code {
	case http.StatusOK:
		return ""
	case http.StatusBadRequest:
		return rec.Body.String()
	}
	t.Fatalf("REST PATCH %s %s => %d, want 200 or 400: %s", name, field, rec.Code, rec.Body)
	return ""
}

func linkedGraphQL(t *testing.T, svc *Service, ctx context.Context, name, field, value string) string {
	t.Helper()
	mutation := map[string]string{
		"buildCommand": `mutation($id: String!, $v: String!) { setBuildCommand(id: $id, command: $v) { id } }`,
		"startCommand": `mutation($id: String!, $v: String!) { setStartCommand(id: $id, command: $v) { id } }`,
		"command":      `mutation($id: String!, $v: String!) { updateCronJob(id: $id, schedule: "0 3 * * *", command: $v) { id } }`,
	}[field]
	res := graphql.Do(graphql.Params{Schema: gqlSchema(t, svc), Context: ctx, RequestString: mutation,
		VariableValues: map[string]any{"id": name, "v": value}})
	if len(res.Errors) == 0 {
		return ""
	}
	return res.Errors[0].Message
}

func linkedMCPUpdate(t *testing.T, svc *Service, ctx context.Context, name, field, value string) string {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "w33-027", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "w33-027", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_service",
		Arguments: map[string]any{"serviceId": name, field: value}})
	if err != nil {
		t.Fatalf("update_service: %v", err)
	}
	if !res.IsError {
		return ""
	}
	var text strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text.WriteString(tc.Text)
		}
	}
	return text.String()
}

var linkedCommandSurfaces = map[string]linkedCommandWrite{
	"REST PATCH":         linkedRESTPatch,
	"GraphQL":            linkedGraphQL,
	"MCP update_service": linkedMCPUpdate,
}

// expectLinkedWrite writes field on name and checks the answer: refused with
// want in its message and nothing stored, or accepted when want is "".
func expectLinkedWrite(t *testing.T, svc *Service, ctx context.Context, write linkedCommandWrite, name, field, value, want string) {
	t.Helper()
	before := getTenantApp(t, svc.Client, "tea-a", name)
	msg := write(t, svc, ctx, name, field, value)
	if want == "" {
		if msg != "" {
			t.Fatalf("%s %s=%q => %q, want it accepted", name, field, value, msg)
		}
		return
	}
	if !strings.Contains(msg, want) {
		t.Fatalf("%s %s=%q => %q, want the refusal %q", name, field, value, msg, want)
	}
	if after := getTenantApp(t, svc.Client, "tea-a", name); !reflect.DeepEqual(after.Spec, before.Spec) || after.ResourceVersion != before.ResourceVersion {
		t.Fatalf("%s: a refused %s was stored: %+v, was %+v", name, field, after.Spec, before.Spec)
	}
}

// expectLinkedExports checks every linked service still exports, as its
// Blueprint validates, and re-plans as a no-op.
func expectLinkedExports(t *testing.T, svc *Service, ctx context.Context) {
	t.Helper()
	out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{OwnerID: "tea-a", ServiceIDs: []string{"api", "job", "dweb", "djob", "iweb"}})
	if err != nil {
		t.Fatalf("GenerateBlueprint: %v", err)
	}
	if strings.Contains(out.Manifest, "echo dead") {
		t.Fatalf("export carries a refused build command:\n%s", out.Manifest)
	}
	v, err := svc.ValidateBlueprint(ctx, "tea-a", out.Manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("validate export = %+v, %v", v, err)
	}
	for _, a := range v.Plan.Actions {
		if a.Operation != BlueprintPlanNoop {
			t.Errorf("export re-plans %s %s as %s %v", a.Kind, a.Name, a.Operation, a.ChangedFields)
		}
	}
}

// Every update surface refuses a build command on a linked service, whatever
// its source, and a clear of the command a native source's service needs;
// the refused writes store nothing, and every linked service still exports.
func TestLinkedServiceCommandsFollowTheBuildSource(t *testing.T) {
	for surface, write := range linkedCommandSurfaces {
		t.Run(surface, func(t *testing.T) {
			svc, ctx := linkedCommandsService(t)
			for _, name := range []string{"api", "job", "dweb", "djob", "iweb"} {
				expectLinkedWrite(t, svc, ctx, write, name, "buildCommand", "echo dead", linkedBuildCommandRefused)
				// Restating the empty build command a linked service stores is no change.
				expectLinkedWrite(t, svc, ctx, write, name, "buildCommand", "", "")
			}
			expectLinkedWrite(t, svc, ctx, write, "api", "startCommand", "", linkedStartRequired)
			expectLinkedWrite(t, svc, ctx, write, "api", "startCommand", "  ", linkedStartRequired)
			if surface == "GraphQL" {
				// The dashboard's Command row saves a linked cron through setStartCommand.
				expectLinkedWrite(t, svc, ctx, write, "job", "startCommand", "", linkedStartRequired)
			}
			expectLinkedWrite(t, svc, ctx, write, "job", "command", "", linkedStartRequired)
			expectLinkedExports(t, svc, ctx)

			// A native source's service still takes a new start command, and
			// a Docker or image source's a new Docker Command or its clear:
			// without a key the command is the one the source's runtime reads.
			expectLinkedWrite(t, svc, ctx, write, "api", "startCommand", "node api2.js", "")
			expectLinkedWrite(t, svc, ctx, write, "job", "command", "node job2.js", "")
			if surface != "REST PATCH" {
				expectLinkedWrite(t, svc, ctx, write, "dweb", "startCommand", "./server2", "")
				expectLinkedWrite(t, svc, ctx, write, "iweb", "startCommand", "", "")
				expectLinkedWrite(t, svc, ctx, write, "djob", "command", "", "")
			}
			for name, want := range map[string]string{"api": "node api2.js", "job": "node job2.js"} {
				a := getTenantApp(t, svc.Client, "tea-a", name)
				if got := linkStartCommand(a.Spec.Type, a.Spec.StartCommand, a.Spec.Command); got != want {
					t.Errorf("%s runs %q, want %q", name, got, want)
				}
			}
			expectLinkedExports(t, svc, ctx)
		})
	}
}

// REST's envSpecificDetails says which command it carries, so a linked
// service takes the one its build source's runtime reads, as create and the
// buildSourceId link do: startCommand for a native source, dockerCommand for a
// Docker or image one, and a cron's command under either key (the pinned CLI
// sends it as startCommand on every runtime, w9/m165).
func TestLinkedServiceRESTCommandKeyFollowsTheBuildSource(t *testing.T) {
	svc, ctx := linkedCommandsService(t)
	for _, tc := range []struct{ name, key, value, want string }{
		{"api", "dockerCommand", "node api.js", linkedTakesNoDocker},
		{"api", "dockerCommand", "", linkedStartRequired},
		{"job", "dockerCommand", "node job.js", linkedTakesNoDocker},
		{"dweb", "startCommand", "./server2", linkedTakesNoStart},
		{"iweb", "startCommand", "httpd -p 8080", linkedTakesNoStart},
		{"dweb", "dockerCommand", "./server2", ""},
		{"iweb", "dockerCommand", "", ""},
		{"iweb", "startCommand", "", ""},
		{"djob", "startCommand", "./report2", ""},
		{"djob", "dockerCommand", "./report3", ""},
	} {
		t.Run(fmt.Sprintf("%s %s=%q", tc.name, tc.key, tc.value), func(t *testing.T) {
			expectLinkedWrite(t, svc, ctx, linkedRESTPatch, tc.name, tc.key, tc.value, tc.want)
		})
	}
	for name, want := range map[string]string{"dweb": "./server2", "iweb": "", "djob": "./report3"} {
		a := getTenantApp(t, svc.Client, "tea-a", name)
		if got := linkStartCommand(a.Spec.Type, a.Spec.StartCommand, a.Spec.Command); got != want {
			t.Errorf("%s runs %q, want %q", name, got, want)
		}
	}
	// A dry run answers as the save would.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	body := `{"serviceDetails":{"envSpecificDetails":{"startCommand":""}}}`
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/api?dryRun=true", strings.NewReader(body)).WithContext(ctx))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), linkedStartRequired) {
		t.Fatalf("dry-run clear = %d %s, want the refusal", rec.Code, rec.Body)
	}
	expectLinkedExports(t, svc, ctx)
}
