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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// CompileBlueprintIR compiles manifest as a new Blueprint's, with no gate.
func CompileBlueprintIR(manifest string) (*BlueprintSource, BlueprintIR, []BlueprintSourceProblem) {
	return compileBlueprintIRFor(manifest, "")
}

func compileStack(req DeployRequest) (parsedStack, BlueprintIR, error) {
	return (&Service{Base: &core.Base{}}).compileStack(context.Background(), req, "", nil)
}

// gateEntry is one compile at the gate.
type gateEntry struct {
	entered bool
	err     error
	leave   func()
}

func enterGate(ctx context.Context, gate *blueprintCompileGate, workspace string) *gateEntry {
	entry := &gateEntry{}
	go func() {
		leave, err := gate.enter(ctx, workspace)
		entry.leave, entry.err, entry.entered = leave, err, err == nil
	}()
	synctest.Wait() // until it is in, refused or waiting
	return entry
}

func TestAThirdBlueprintCompileWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newBlueprintCompileGate()
		a, b, c := enterGate(t.Context(), gate, "tea-a"), enterGate(t.Context(), gate, "tea-b"), enterGate(t.Context(), gate, "tea-c")
		if !a.entered || !b.entered || c.entered {
			t.Fatalf("entered: %t, %t, %t; want the first two only", a.entered, b.entered, c.entered)
		}
		b.leave()
		synctest.Wait()
		if !c.entered {
			t.Fatal("the third waits after one of the two ended")
		}
		a.leave()
		c.leave()
	})
}

func TestAWorkspaceCompilesOneBlueprintAtATime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newBlueprintCompileGate()
		first, second, other := enterGate(t.Context(), gate, "tea-a"), enterGate(t.Context(), gate, "tea-a"), enterGate(t.Context(), gate, "tea-b")
		if !first.entered || second.entered || !other.entered {
			t.Fatalf("entered: %t, %t, %t; want the workspace's second to wait and the other workspace's to run", first.entered, second.entered, other.entered)
		}
		first.leave()
		synctest.Wait()
		if !second.entered {
			t.Fatal("the workspace's second waits after its first ended")
		}
		second.leave()
		other.leave()
	})
}

// A wait that its caller gives up returns at once, for the process's turn and
// for the workspace's, and lets nobody in who would not have been.
func TestABlueprintCompileStopsWaitingWithItsCaller(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		gate := newBlueprintCompileGate()
		a, b := enterGate(t.Context(), gate, "tea-a"), enterGate(t.Context(), gate, "tea-b")
		ctx, cancel := context.WithCancel(t.Context())
		third, sameWorkspace := enterGate(ctx, gate, "tea-c"), enterGate(ctx, gate, "tea-a")
		cancel()
		synctest.Wait()
		if !errors.Is(third.err, context.Canceled) || !errors.Is(sameWorkspace.err, context.Canceled) {
			t.Fatalf("canceled waits = %v, %v", third.err, sameWorkspace.err)
		}
		c, again := enterGate(t.Context(), gate, "tea-c"), enterGate(t.Context(), gate, "tea-a")
		if c.entered || again.entered {
			t.Fatalf("entered: %t, %t; the two running still have both turns", c.entered, again.entered)
		}
		a.leave()
		b.leave()
		synctest.Wait()
		if !c.entered || !again.entered {
			t.Fatalf("entered: %t, %t; want both once the two ended", c.entered, again.entered)
		}
		c.leave()
		again.leave()
	})
}

// fillBlueprintGate takes every turn of the process's gate.
func fillBlueprintGate(t *testing.T) (leave func()) {
	t.Helper()
	var held []func()
	for i := range blueprintCompilesAtOnce {
		leave, err := blueprintCompiles.enter(t.Context(), fmt.Sprintf("tea-held-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, leave)
	}
	return func() {
		for _, leave := range held {
			leave()
		}
	}
}

// A Service's compiles go through the process's gate, except a small one's.
func TestServiceBlueprintCompilesWaitForTheGate(t *testing.T) {
	small := "services:\n- {type: web, name: web, runtime: docker}\n"
	padding := "#" + strings.Repeat(" ", blueprintSmallManifest) + "\n"
	anchored := "services:\n- {type: web, name: &n web, runtime: docker}\n"
	leaveGate := fillBlueprintGate(t)
	svc := &Service{Base: &core.Base{}}
	ctx, cancel := context.WithTimeout(core.WithWorkspace(t.Context(), "tea-a"), 50*time.Millisecond)
	defer cancel()
	if _, ir, problems, err := svc.compileBlueprint(ctx, small, ""); err != nil || len(problems) > 0 || len(ir.Resources) != 1 {
		t.Errorf("a small manifest: %d resources, %+v, %v; want no wait", len(ir.Resources), problems, err)
	}
	for name, manifest := range map[string]string{"large": small + padding, "anchored": anchored} {
		if _, _, _, err := svc.compileBlueprint(ctx, manifest, ""); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s manifest with the gate held = %v, want the caller's deadline", name, err)
		}
		if _, _, err := svc.compileStack(ctx, DeployRequest{Manifest: manifest}, "", nil); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s stack with the gate held = %v, want the caller's deadline", name, err)
		}
	}
	leaveGate()
	for name, manifest := range map[string]string{"large": small + padding, "anchored": anchored} {
		if _, ir, problems, err := svc.compileBlueprint(t.Context(), manifest, ""); err != nil || len(problems) > 0 || len(ir.Resources) != 1 {
			t.Errorf("%s manifest: %d resources, %+v, %v", name, len(ir.Resources), problems, err)
		}
	}
}

// A caller whose time ends while its Blueprint waits gets the answer of any
// request that ran out of time, not a verdict on the file.
func TestABlueprintThatWaitsOutItsCallerTimesOutOnEverySurface(t *testing.T) {
	svc, _ := connectionService(t)
	manifest := "services: []\n#" + strings.Repeat(" ", blueprintSmallManifest)
	bp := connectA(t, svc)
	defer fillBlueprintGate(t)()
	ctx, cancel := context.WithTimeout(ownershipCtx(), 50*time.Millisecond)
	defer cancel()

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, blueprintValidationRequest(t, "json", manifest).WithContext(ctx))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), core.RequestTimeoutCode) {
		t.Errorf("REST = %d %s, want 503 %s", rec.Code, rec.Body, core.RequestTimeoutCode)
	}
	result := graphql.Do(graphql.Params{
		Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString:  `query($manifest: String!) { validateBlueprint(bexYaml: $manifest) { valid } }`,
		VariableValues: map[string]any{"manifest": manifest},
	})
	if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Message, context.DeadlineExceeded.Error()) {
		t.Errorf("GraphQL = %+v, want the deadline, which the server codes", result.Errors)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(call context.Context, method string, req mcp.Request) (mcp.Result, error) {
			call, cancel := context.WithTimeout(core.WithIdentity(call, core.Identity{Subject: "id-a"}), 50*time.Millisecond)
			defer cancel()
			return next(call, method, req)
		}
	})
	svc.RegisterMCP(server)
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := server.Connect(t.Context(), serverSide, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(), clientSide, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	answer, err := client.CallTool(t.Context(), &mcp.CallToolParams{Name: "validate_bex_yml", Arguments: map[string]any{"bexYaml": manifest}})
	if err != nil || !answer.IsError {
		t.Fatalf("MCP = %+v, %v; want an error answer", answer, err)
	}
	if text, ok := answer.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, core.RequestTimedOutMessage) {
		t.Errorf("MCP = %+v, want %q", answer.Content[0], core.RequestTimedOutMessage)
	}
	// A detail read says so too, instead of a Blueprint with no resources.
	stored, err := svc.Blueprints.GetBlueprint(ownershipCtx(), bp.ID, connOwner)
	if err != nil {
		t.Fatal(err)
	}
	stored.Manifest += manifest[len("services: []\n"):]
	if _, err := svc.resolveBlueprintResources(ctx, stored); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a stored Blueprint's resources = %v, want the deadline", err)
	}
}
