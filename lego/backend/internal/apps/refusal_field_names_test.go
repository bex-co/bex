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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// surfaceCalls sends calls to one service on each surface and answers the
// refusal's words, "" when the call was accepted.
type surfaceCalls struct {
	t   *testing.T
	svc *Service
	ctx context.Context
}

func (c surfaceCalls) rest(method, path string, body map[string]any) string {
	c.t.Helper()
	mux := http.NewServeMux()
	c.svc.RegisterREST(mux)
	raw, _ := json.Marshal(body)
	rec := httptest.NewRecorder()
	validated(c.t, mux).ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(string(raw))).WithContext(c.ctx))
	if rec.Code < http.StatusMultipleChoices {
		return ""
	}
	var out struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusBadRequest || out.Message == "" {
		c.t.Fatalf("%s %s = %d %s, want 2xx or a 400 with a message", method, path, rec.Code, rec.Body)
	}
	return refusalSentenceOf(out.Message)
}

func (c surfaceCalls) gql(query string) string {
	c.t.Helper()
	res := graphql.Do(graphql.Params{Schema: gqlSchema(c.t, c.svc), Context: c.ctx, RequestString: query})
	if len(res.Errors) == 0 {
		return ""
	}
	return refusalSentenceOf(res.Errors[0].Message)
}

func (c surfaceCalls) tool(name string, args map[string]any) string {
	c.t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	c.svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(c.ctx, serverT, nil); err != nil {
		c.t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		c.t.Fatalf("%s: %v", name, err)
	}
	if !res.IsError {
		return ""
	}
	return refusalSentenceOf(mcpResultText(res))
}

// refusalSentenceOf is a refusal without the class or the code a surface puts first.
func refusalSentenceOf(text string) string {
	text = strings.TrimPrefix(text, "bad request: ")
	return strings.TrimPrefix(text, "BUILD_SOURCE_COMMAND_INCOMPATIBLE: ")
}

// A link takes startCommand alone, so its refusal beside a Docker or image
// source says how that surface sets the image's command afterwards, and doing
// so sets it (w34-routine/631, ADR006 § "A refusal names the field"). A create
// and a PATCH take dockerCommand, and are told to send that.
func TestLinkRefusalAdvisesWhatTheSurfaceTakes(t *testing.T) {
	type m = map[string]any
	env := func(key, value string) m { return m{"envSpecificDetails": m{key: value}} }
	surfaces := []struct {
		name, override string
		link           func(c surfaceCalls, service, source, start string) string
		follow         func(c surfaceCalls, service, command string) string
	}{
		{"MCP", "link without it, then set update_service's startCommand",
			func(c surfaceCalls, service, source, start string) string {
				args := m{"serviceId": service, "buildSourceId": source}
				if start != "" {
					args["startCommand"] = start
				}
				return c.tool("link_service_to_build_source", args)
			},
			func(c surfaceCalls, service, command string) string {
				return c.tool("update_service", m{"serviceId": service, "startCommand": command})
			}},
		{"GraphQL", "link without it, then use setStartCommand",
			func(c surfaceCalls, service, source, start string) string {
				args := `serviceId:"` + service + `", buildSourceId:"` + source + `"`
				if start != "" {
					args += `, startCommand:"` + start + `"`
				}
				return c.gql(`mutation { linkBuildSource(` + args + `) { id } }`)
			},
			func(c surfaceCalls, service, command string) string {
				return c.gql(`mutation { setStartCommand(id:"` + service + `", command:"` + command + `") { id } }`)
			}},
		{"REST", "link without it, then set dockerCommand in a PATCH of its own",
			func(c surfaceCalls, service, source, start string) string {
				body := m{"buildSourceId": source}
				if start != "" {
					body["serviceDetails"] = env("startCommand", start)
				}
				return c.rest(http.MethodPatch, "/v1/services/"+service, body)
			},
			func(c surfaceCalls, service, command string) string {
				return c.rest(http.MethodPatch, "/v1/services/"+service, m{"serviceDetails": env("dockerCommand", command)})
			}},
	}
	const command = "/whoami --port 81"
	for _, surface := range surfaces {
		t.Run(surface.name, func(t *testing.T) {
			svc, _, ctx := newBuildSourceService(t)
			c := surfaceCalls{t, svc, ctx}
			docker := monorepoSource
			docker.Name, docker.Git = "docker", &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker"}
			for _, source := range []CreateBuildSourceRequest{docker, {OwnerID: "tea-a", Name: "img", Image: &BuildSourceImage{ImageURL: "traefik/whoami:v1"}}} {
				view, err := svc.CreateBuildSource(ctx, source)
				if err != nil {
					t.Fatal(err)
				}
				for _, req := range []CreateRequest{
					{OwnerID: "tea-a", Name: "web-" + source.Name, Type: appv1alpha1.TypeWebService, Image: "nginx:1"},
					{OwnerID: "tea-a", Name: "cron-" + source.Name, Type: appv1alpha1.TypeCronJob, Image: "nginx:1", Schedule: "0 3 * * *", Plan: "starter"},
				} {
					if _, err := svc.Create(ctx, req); err != nil {
						t.Fatal(err)
					}
					want := "build source " + view.ID + " uses a Docker or image runtime, which takes no startCommand; " + surface.override + " to override the image's command"
					if got := surface.link(c, req.Name, view.ID, command); got != want {
						t.Fatalf("link %s with a start command = %q, want %q", req.Name, got, want)
					}
					if a := getTenantApp(t, svc.Client, "tea-a", req.Name); a.Spec.BuildSource != nil {
						t.Fatalf("a refused link of %s was stored: %+v", req.Name, a.Spec.BuildSource)
					}
					if got := surface.link(c, req.Name, view.ID, ""); got != "" {
						t.Fatalf("link %s without it = %q, want it accepted", req.Name, got)
					}
					if got := surface.follow(c, req.Name, command); got != "" {
						t.Fatalf("the advice for %s = %q, want it accepted", req.Name, got)
					}
					a := getTenantApp(t, svc.Client, "tea-a", req.Name)
					if got := linkStartCommand(a.Spec.Type, a.Spec.StartCommand, a.Spec.Command); got != command || a.Spec.BuildSource == nil {
						t.Fatalf("%s after the advice runs %q linked to %+v, want %q", req.Name, got, a.Spec.BuildSource, command)
					}
				}
			}
		})
	}

	svc, ctx := linkedCommandsService(t)
	c := surfaceCalls{t, svc, ctx}
	image := core.BuildSourceIDOf(getTenantApp(t, svc.Client, "tea-a", "iweb"))
	const dockerCommand = "which takes no startCommand; set dockerCommand to override the image's command"
	for name, got := range map[string]string{
		"create_web_service": c.tool("create_web_service", m{"name": "new", "buildSourceId": image, "startCommand": command}),
		"createService":      c.gql(`mutation { createService(ownerId:"tea-a", name:"new", type:"web_service", buildSourceId:"` + image + `", startCommand:"x") { id } }`),
		"PATCH":              c.rest(http.MethodPatch, "/v1/services/iweb", m{"serviceDetails": env("startCommand", command)}),
	} {
		if !strings.HasSuffix(got, dockerCommand) {
			t.Errorf("%s = %q, want it to end %q", name, got, dockerCommand)
		}
	}
	// updateCronJob takes the command as command, and update_service both.
	for name, got := range map[string]string{
		"updateCronJob":  c.gql(`mutation { updateCronJob(id:"job", schedule:"0 3 * * *", command:"") { id } }`),
		"update_service": c.tool("update_service", m{"serviceId": "job", "command": ""}),
	} {
		if !strings.HasSuffix(got, "so the service needs a command") {
			t.Errorf("%s = %q, want it to name command", name, got)
		}
	}
}

// Switching a build source between a native runtime and a container is refused
// while a service is linked, since no command fits both. The refusal names the
// setting sent and the way through, which works (w34-routine/631).
func TestBuildSourceSwitchRefusalNamesTheWayThrough(t *testing.T) {
	type m = map[string]any
	svc, ctx := linkedCommandsService(t)
	c := surfaceCalls{t, svc, ctx}
	app := func(name string) *appv1alpha1.App { return getTenantApp(t, svc.Client, "tea-a", name) }
	native, docker, image := core.BuildSourceIDOf(app("api")), core.BuildSourceIDOf(app("dweb")), core.BuildSourceIDOf(app("iweb"))

	toDocker := " cannot switch it to a Docker or image runtime, which takes no startCommand. Link the service to another build source, change this one, then link the service back without one"
	toNative := " cannot switch it to a native runtime, which needs each service's startCommand. Link the service to another build source, change this one, then link the service back with one"
	for _, tc := range []struct{ name, got, field, want string }{
		{"MCP git.runtime", c.tool("update_build_source", m{"buildSourceId": native, "git": m{"runtime": "docker"}}), "git.runtime", toDocker},
		{"MCP image", c.tool("update_build_source", m{"buildSourceId": native, "image": m{"imageUrl": "nginx:1"}}), "image", toDocker},
		{"GraphQL git.runtime", c.gql(`mutation { updateBuildSource(id:"` + native + `", git:{runtime:"docker"}) { id } }`), "git.runtime", toDocker},
		{"REST git.runtime", c.rest(http.MethodPatch, "/v1/build-sources/"+native, m{"git": m{"runtime": "docker"}}), "git.runtime", toDocker},
		{"MCP to native", c.tool("update_build_source", m{"buildSourceId": docker, "git": m{"runtime": "node", "buildCommand": "npm ci"}}), "git.runtime", toNative},
	} {
		if !strings.HasPrefix(tc.got, "service srv-") && !strings.HasPrefix(tc.got, "service crn-") ||
			!strings.HasSuffix(tc.got, " is linked to this build source, so "+tc.field+tc.want) {
			t.Errorf("%s = %q, want a linked service and %q", tc.name, tc.got, tc.field+tc.want)
		}
	}
	if view, err := svc.GetBuildSource(ctx, native); err != nil || view.Git == nil || view.Git.Runtime != "node" {
		t.Fatalf("after the refused switches the source is %+v, %v; want its node runtime", view, err)
	}

	// The advice, on the native source's two services, by name: the fixture gives
	// services of one type one id.
	step := func(what, got string) {
		t.Helper()
		if got != "" {
			t.Fatalf("%s = %q, want it accepted", what, got)
		}
	}
	for _, name := range []string{"api", "job"} {
		step("link "+name+" away", c.tool("link_service_to_build_source", m{"serviceId": name, "buildSourceId": image}))
	}
	step("the switch", c.tool("update_build_source", m{"buildSourceId": native, "git": m{"runtime": "docker"}}))
	for _, name := range []string{"api", "job"} {
		step("link "+name+" back", c.tool("link_service_to_build_source", m{"serviceId": name, "buildSourceId": native}))
	}
	// And to a native runtime again.
	for _, name := range []string{"api", "job"} {
		step("link "+name+" away again", c.tool("link_service_to_build_source", m{"serviceId": name, "buildSourceId": image}))
	}
	step("the switch back", c.tool("update_build_source", m{"buildSourceId": native, "git": m{"runtime": "node", "buildCommand": "npm ci"}}))
	for _, name := range []string{"api", "job"} {
		step("link "+name+" back with a command", c.tool("link_service_to_build_source", m{"serviceId": name, "buildSourceId": native, "startCommand": "node x.js"}))
	}
}

// Each surface's refusal of an autoscaling setting names the field that surface
// sends it in (w34-routine/631): Render's REST body has min, max and
// criteria.*.percentage, and the others SetAutoscalingRequest's names.
func TestAutoscalingRefusalNamesTheFieldSent(t *testing.T) {
	type m = map[string]any
	body := func(low, high int, cpuOn bool, cpu int, memoryOn bool, memory int) m {
		return m{"enabled": true, "min": low, "max": high, "criteria": m{
			"cpu": m{"enabled": cpuOn, "percentage": cpu}, "memory": m{"enabled": memoryOn, "percentage": memory}}}
	}
	svc, cl := newService(nil, paidWebApp("web"))
	c := surfaceCalls{t, svc, context.Background()}
	for want, sent := range map[string]m{
		"min must be 1–100":                       body(0, 3, true, 60, false, 0),
		"max must be 1–100":                       body(1, 1000, true, 60, false, 0),
		"min must be ≤ max":                       body(3, 2, true, 60, false, 0),
		"criteria.cpu.percentage must be 1–90":    body(1, 3, true, 95, false, 0),
		"criteria.memory.percentage must be 1–90": body(1, 3, false, 0, true, 95),
		"criteria.cpu.percentage must be 0–90":    body(1, 3, false, 91, true, 60),
		"criteria.memory.percentage must be 0–90": body(1, 3, true, 60, false, -1),
	} {
		if got := c.rest(http.MethodPut, "/v1/services/web/autoscaling", sent); got != want {
			t.Errorf("PUT %v = %q, want %q", sent, got, want)
		}
		// A create holds the same object at serviceDetails.autoscaling.
		at := "serviceDetails.autoscaling."
		create := strings.Replace(at+want, "≤ max", "≤ "+at+"max", 1)
		if got := c.rest(http.MethodPost, "/v1/services", m{"type": "web_service", "name": "new", "ownerId": "tea-a", "image": m{"ownerId": "tea-a", "imagePath": "nginx:1"},
			"serviceDetails": m{"runtime": "image", "plan": "starter", "autoscaling": sent}}); got != create {
			t.Errorf("POST /v1/services %v = %q, want %q", sent, got, create)
		}
	}
	for _, tc := range []struct {
		low, high   int
		field       string
		value       int
		target      string
		wantRefusal string
	}{
		{0, 3, "disabledCPUPercent", 10, "targetMemoryPercent", "minInstances must be 1–100"},
		{1, 1000, "disabledCPUPercent", 10, "targetMemoryPercent", "maxInstances must be 1–100"},
		{3, 2, "disabledCPUPercent", 10, "targetMemoryPercent", "minInstances must be ≤ maxInstances"},
		{1, 3, "disabledCPUPercent", -1, "targetMemoryPercent", "disabledCPUPercent must be 0–90"},
		{1, 3, "disabledMemoryPercent", 91, "targetCPUPercent", "disabledMemoryPercent must be 0–90"},
		{1, 3, "targetCPUPercent", 95, "targetMemoryPercent", "targetCPUPercent must be 1–90"},
	} {
		args := m{"minInstances": tc.low, "maxInstances": tc.high, tc.field: tc.value, tc.target: 60}
		if got := c.tool("update_service", m{"serviceId": "web", "autoscaling": args}); got != tc.wantRefusal {
			t.Errorf("update_service %v = %q, want %q", args, got, tc.wantRefusal)
		}
		raw, _ := json.Marshal(args)
		fields := strings.Trim(strings.ReplaceAll(string(raw), `"`, ""), "{}")
		if got := c.gql(`mutation { setAutoscaling(id:"web", ` + fields + `) { enabled } }`); got != tc.wantRefusal {
			t.Errorf("setAutoscaling %s = %q, want %q", fields, got, tc.wantRefusal)
		}
	}
	if got := getApp(t, cl, "web").Spec.Autoscaling; got != nil {
		t.Fatalf("a refused write stored %+v", got)
	}
}
