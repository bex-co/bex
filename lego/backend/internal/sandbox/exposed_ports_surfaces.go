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
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	"github.com/bex-co/bex/lego/backend/internal/sandboxhost"
)

// The REST, GraphQL and MCP surfaces of a sandbox's ports (w22/m939). REST is
// Render's contract; GraphQL and MCP are bex's, as Render's MCP server has no
// sandbox tool. All three call the same Service verbs, so a refusal carries
// one code and one limit.

// registerPortREST mounts Render's four sandbox port routes, each with
// Render's optional ownerId query. A port that is not an integer is Render's
// 400 for a port outside the supported range, judged by the read once it has
// found the sandbox (w6/420).
func (s *Service) registerPortREST(mux *http.ServeMux) {
	s.handle(mux, "GET /v1/sandboxes/{id}/ports", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.ListPorts(ownerContext(r), r.PathValue("id"))
	}))
	s.handle(mux, "GET /v1/sandboxes/{id}/ports/{port}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		port, err := portParam(r)
		if err != nil {
			return nil, s.refusePortRead(ownerContext(r), "sandbox.GetPort", r.PathValue("id"), err)
		}
		return s.GetPort(ownerContext(r), r.PathValue("id"), port)
	}))
	s.handle(mux, "PUT /v1/sandboxes/{id}/ports/{port}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		port, err := portParam(r)
		if err != nil {
			return nil, s.refusePort(ownerContext(r), "sandbox.ExposePort", r.PathValue("id"), err)
		}
		return s.ExposePort(ownerContext(r), r.PathValue("id"), port)
	}))
	s.handle(mux, "DELETE /v1/sandboxes/{id}/ports/{port}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		port, err := portParam(r)
		if err != nil {
			return s.refusePort(ownerContext(r), "sandbox.HidePort", r.PathValue("id"), err)
		}
		return s.HidePort(ownerContext(r), r.PathValue("id"), port)
	}))
}

func ownerContext(r *http.Request) context.Context {
	return core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId"))
}

// portParam is the route's port. One that is not an integer is refused as
// one out of range is (refusePort).
func portParam(r *http.Request) (int, error) {
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil {
		return 0, portOutOfRange(r.PathValue("port"))
	}
	return port, nil
}

// sandboxExposedPortGQLType is Render's sandboxExposedPort.
var sandboxExposedPortGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxExposedPort",
	Fields: graphql.Fields{
		"protocol": gqlutil.ReqStrField(func(p ExposedPort) any { return p.Protocol }),
		"port":     gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(p ExposedPort) any { return p.Port }),
		"url":      gqlutil.ReqStrField(func(p ExposedPort) any { return p.URL }),
	},
})

// sandboxPortInput is Render's sandboxPort, a create's port to expose; an
// omitted protocol is tcp.
var sandboxPortInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "SandboxPortInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"protocol": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"port":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.Int)},
	},
})

// sandboxExposedPortsField is Sandbox.exposedPorts: the detail read's
// (sandbox, createSandbox), null on a list, as REST carries it.
var sandboxExposedPortsField = gqlutil.Typed(graphql.NewList(graphql.NewNonNull(sandboxExposedPortGQLType)), func(s Sandbox) any {
	if s.ExposedPorts == nil {
		return nil
	}
	return *s.ExposedPorts
})

// portsFromArgs is a GraphQL create's exposedPorts.
func portsFromArgs(raw any) []PortRequest {
	items, _ := raw.([]any)
	out := make([]PortRequest, 0, len(items))
	for _, item := range items {
		m, _ := item.(map[string]any)
		out = append(out, PortRequest{Protocol: gqlutil.Str(m, "protocol"), Port: gqlutil.Int(m, "port")})
	}
	return out
}

func (s *Service) portMutationFields() graphql.Fields {
	args := graphql.FieldConfigArgument{
		"id":      gqlutil.ReqArg(graphql.String),
		"port":    gqlutil.ReqArg(graphql.Int),
		"ownerId": gqlutil.Arg(graphql.String),
	}
	return graphql.Fields{
		"exposeSandboxPort": &graphql.Field{
			Type: graphql.NewNonNull(sandboxExposedPortGQLType),
			Args: args,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ExposePort(gqlutil.OwnerScoped(p), p.Args["id"].(string), p.Args["port"].(int))
			},
		},
		"hideSandboxPort": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: args,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.HidePort(gqlutil.OwnerScoped(p), p.Args["id"].(string), p.Args["port"].(int)); err != nil {
					return false, err
				}
				return true, nil
			},
		},
	}
}

type sandboxPortArgs struct {
	ID      string `json:"id" jsonschema:"the sandbox's id (sbx-…, from list_sandboxes)"`
	Port    int    `json:"port" jsonschema:"the port a process in the sandbox listens on, 1 to 65535"`
	OwnerID string `json:"ownerId,omitempty"`
}

type listSandboxPortsResult struct {
	Ports []ExposedPort `json:"ports"`
}

type hideSandboxPortResult struct {
	Hidden bool `json:"hidden"`
}

func (s *Service) registerPortMCP(server *mcp.Server) {
	addTool(s, server, &mcp.Tool{Name: "list_sandbox_ports", Title: "List sandbox ports", Description: "List the ports a sandbox exposes at public URLs, with each port's https URL; an empty list when it exposes none."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sandboxIDArgs) (*mcp.CallToolResult, listSandboxPortsResult, error) {
			out, err := s.ListPorts(core.WithWorkspace(ctx, in.OwnerID), in.ID)
			return nil, listSandboxPortsResult{Ports: out}, err
		})
	addTool(s, server, &mcp.Tool{Name: "expose_sandbox_port", Title: "Expose sandbox port", Description: fmt.Sprintf("Serve a sandbox's port at a public https URL, over HTTP and WebSocket, with no authentication, and return the URL. A sandbox exposes at most %d ports (port_limit_exceeded past that); exposing a port again returns the same URL. A request to a suspended sandbox's URL resumes the sandbox and is forwarded once something listens on the port, within %d s. bex keeps a suspended sandbox's files but not its processes, so start the server again (sandbox_exec) for that request to be served. Requests to a running sandbox's URL do not reset its idle timeout.", MaxExposedPorts, int(sandboxhost.WakeHold.Seconds()))},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sandboxPortArgs) (*mcp.CallToolResult, ExposedPort, error) {
			out, err := s.ExposePort(core.WithWorkspace(ctx, in.OwnerID), in.ID, in.Port)
			return nil, out, err
		})
	addTool(s, server, &mcp.Tool{Name: "hide_sandbox_port", Title: "Hide sandbox port", Description: "Stop serving a sandbox's port at its public URL and close the port's open connections; the process listening on it keeps running. Hiding a port that is not exposed succeeds.", Annotations: mcputil.DestructiveAnnotations(true)},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sandboxPortArgs) (*mcp.CallToolResult, hideSandboxPortResult, error) {
			err := s.HidePort(core.WithWorkspace(ctx, in.OwnerID), in.ID, in.Port)
			return nil, hideSandboxPortResult{Hidden: err == nil}, err
		})
}
