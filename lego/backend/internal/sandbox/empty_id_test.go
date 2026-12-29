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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// countingRecords wraps fakeRecords to assert empty/dot sandbox IDs never
// issue unnecessary control-plane DB lookups via creatingSandbox, endedSandbox,
// or recordedSandboxOwner.
type countingRecords struct {
	fakeRecords
	mu    sync.Mutex
	calls int
}

func (c *countingRecords) EndedSandbox(ctx context.Context, ws, id string, now time.Time) (store.SandboxRecord, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return c.fakeRecords.EndedSandbox(ctx, ws, id, now)
}

func (c *countingRecords) GetSandboxRecord(ctx context.Context, ws, id string) (store.SandboxRecord, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return c.fakeRecords.GetSandboxRecord(ctx, ws, id)
}

func (c *countingRecords) RecordedSandboxWorkspaces(ctx context.Context, id string, workspaces []string) ([]string, error) {
	c.mu.Lock()
	c.calls++
	c.mu.Unlock()
	return c.fakeRecords.RecordedSandboxWorkspaces(ctx, id, workspaces)
}

func (c *countingRecords) resetCalls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.calls
	c.calls = 0
	return n
}

// TestEmptySandboxIDDoesNotHitOpenSandboxCollection pins w34-routine/028:
// passing id "" (or dot segments "." / "..") to sandbox lookup, execution,
// lifecycle, port, or snapshot verbs must never issue GET /sandboxes/
// (OpenSandbox's list endpoint) or any other OpenSandbox HTTP request, must
// skip unnecessary record DB lookups, and must return SANDBOX_NOT_FOUND for
// authorized callers and ErrForbidden for denied callers across Service, MCP,
// and GraphQL.
func TestEmptySandboxIDDoesNotHitOpenSandboxCollection(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	// Emulate OpenSandbox's collection response on /sandboxes/ (and /snapshots/):
	// returning 200 with {items, pagination} reproduces the real failure mode
	// where Client.Get unmarshals s.ID == "" -> "opensandbox get: bad response"
	// -> "internal error" / GraphQL INTERNAL.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && (r.URL.Path == "/sandboxes" || r.URL.Path == "/sandboxes/" || r.URL.Path == "/sandboxes/."):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"items":      []map[string]any{{"id": "os-existing", "status": map[string]any{"state": "Running"}}},
				"pagination": map[string]any{"totalItems": 1, "hasNextPage": false},
			})
		case r.Method == http.MethodGet && (r.URL.Path == "/snapshots" || r.URL.Path == "/snapshots/" || r.URL.Path == "/snapshots/."):
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []osSnapshot{}})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	assertZeroRequests := func(t *testing.T) {
		t.Helper()
		mu.Lock()
		got := append([]string(nil), requests...)
		requests = nil
		mu.Unlock()
		if len(got) > 0 {
			t.Fatalf("expected zero OpenSandbox HTTP requests, got %v", got)
		}
	}

	assertSandboxNotFound := func(t *testing.T, label string, err error) {
		t.Helper()
		if !errors.Is(err, core.ErrNotFound) {
			t.Errorf("%s = %v, want core.ErrNotFound", label, err)
			return
		}
		var ce *core.CodedError
		if !errors.As(err, &ce) || ce.Code != "SANDBOX_NOT_FOUND" {
			t.Errorf("%s error code = %v, want SANDBOX_NOT_FOUND", label, err)
		}
	}

	// A ports operation's 404 carries Render's one code for a sandbox that is
	// not there (round 14, w2/m1156).
	assertPortsNotFound := func(t *testing.T, label string, err error) {
		t.Helper()
		var ce *core.CodedError
		if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &ce) || ce.Code != CodeSandboxIngressNotFound {
			t.Errorf("%s = %v, want a not found coded %s", label, err, CodeSandboxIngressNotFound)
		}
	}

	invalidIDs := []string{"", ".", ".."}

	t.Run("client_direct", func(t *testing.T) {
		c := NewClient(srv.URL)
		ctx := context.Background()
		for _, id := range invalidIDs {
			if _, err := c.Get(ctx, "key-a", id); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.Get(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if err := c.Suspend(ctx, "key-a", id); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.Suspend(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if err := c.Resume(ctx, "key-a", id); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.Resume(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if err := c.PatchMetadata(ctx, "key-a", id, map[string]string{"k": "v"}); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.PatchMetadata(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if err := c.RenewExpiration(ctx, "key-a", id, time.Now().Add(time.Hour)); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.RenewExpiration(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if err := c.Terminate(ctx, "key-a", id); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.Terminate(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if _, err := c.CreateSnapshot(ctx, "key-a", id, "snap"); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.CreateSnapshot(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if _, err := c.Snapshot(ctx, "key-a", id); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.Snapshot(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
			if err := c.DeleteSnapshot(ctx, "key-a", id); !errors.Is(err, errOpenSandboxNotFound) {
				t.Errorf("Client.DeleteSnapshot(%q) = %v, want errOpenSandboxNotFound", id, err)
			}
		}
		assertZeroRequests(t)
	})

	newService := func(authz core.Checker) (*Service, *countingRecords) {
		recs := &countingRecords{}
		svc := &Service{
			Base: &core.Base{
				Namespace: "default",
				Workspace: fakeWorkspace{"id-a": "tea-a"},
				Authz:     authz,
				MemberWorkspaceIDs: func(context.Context, core.Identity) ([]string, error) {
					return []string{"tea-a", "tea-b"}, nil
				},
			},
			Client:       NewClient(srv.URL),
			Templates:    map[string]Template{"node": {Image: "node:20", Entrypoint: []string{"sh"}, CPU: "500m", Memory: "512Mi"}},
			Executions:   &fakeExecutions{},
			Records:      recs,
			Groups:       &fakeGroupStore{},
			Images:       &Images{},
			Snapshots:    &Snapshots{},
			ExposedPorts: newExposedSet(),
			PortsDomain:  portsTestDomain,
		}
		return svc, recs
	}

	t.Run("service_verbs_authorized", func(t *testing.T) {
		svc, recs := newService(adminChecker{})
		ctx := callerCtx()
		for _, id := range invalidIDs {
			_, err := svc.Get(ctx, id)
			assertSandboxNotFound(t, "Get("+id+")", err)

			_, err = svc.GetDetailed(ctx, id, true)
			assertSandboxNotFound(t, "GetDetailed("+id+")", err)

			_, err = svc.ListEvents(ctx, id, nil, "", 20)
			assertSandboxNotFound(t, "ListEvents("+id+")", err)

			_, err = svc.ListExecutions(ctx, id, "", 20)
			assertSandboxNotFound(t, "ListExecutions("+id+")", err)

			_, err = svc.GetExecution(ctx, id, "exe-1")
			assertSandboxNotFound(t, "GetExecution("+id+")", err)

			err = svc.StopExecution(ctx, id, "exe-1")
			assertSandboxNotFound(t, "StopExecution("+id+")", err)

			err = svc.Suspend(ctx, id)
			assertSandboxNotFound(t, "Suspend("+id+")", err)

			err = svc.Resume(ctx, id)
			assertSandboxNotFound(t, "Resume("+id+")", err)

			err = svc.Terminate(ctx, id)
			assertSandboxNotFound(t, "Terminate("+id+")", err)

			_, err = svc.CreateSnapshot(ctx, id, CreateSnapshotRequest{Kind: store.SandboxSnapshotFilesystem})
			assertSandboxNotFound(t, "CreateSnapshot("+id+")", err)

			_, err = svc.ListPorts(ctx, id)
			assertPortsNotFound(t, "ListPorts("+id+")", err)

			_, err = svc.GetPort(ctx, id, 8080)
			assertPortsNotFound(t, "GetPort("+id+")", err)

			_, err = svc.ExposePort(ctx, id, 8080)
			assertPortsNotFound(t, "ExposePort("+id+")", err)

			err = svc.HidePort(ctx, id, 8080)
			assertPortsNotFound(t, "HidePort("+id+")", err)
		}
		assertZeroRequests(t)
		if n := recs.resetCalls(); n != 0 {
			t.Fatalf("expected zero RecordStore lookups on invalid IDs, got %d", n)
		}
	})

	t.Run("service_verbs_unauthorized", func(t *testing.T) {
		svc, recs := newService(denyChecker{})
		ctx := callerCtx()
		for _, id := range invalidIDs {
			if _, err := svc.Get(ctx, id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied Get(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.GetDetailed(ctx, id, true); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied GetDetailed(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.ListEvents(ctx, id, nil, "", 20); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied ListEvents(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.ListExecutions(ctx, id, "", 20); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied ListExecutions(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.GetExecution(ctx, id, "exe-1"); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied GetExecution(%q) = %v, want core.ErrForbidden", id, err)
			}
			if err := svc.StopExecution(ctx, id, "exe-1"); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied StopExecution(%q) = %v, want core.ErrForbidden", id, err)
			}
			if err := svc.Suspend(ctx, id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied Suspend(%q) = %v, want core.ErrForbidden", id, err)
			}
			if err := svc.Resume(ctx, id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied Resume(%q) = %v, want core.ErrForbidden", id, err)
			}
			if err := svc.Terminate(ctx, id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied Terminate(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.CreateSnapshot(ctx, id, CreateSnapshotRequest{Kind: store.SandboxSnapshotFilesystem}); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied CreateSnapshot(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.ListPorts(ctx, id); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied ListPorts(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.GetPort(ctx, id, 8080); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied GetPort(%q) = %v, want core.ErrForbidden", id, err)
			}
			if _, err := svc.ExposePort(ctx, id, 8080); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied ExposePort(%q) = %v, want core.ErrForbidden", id, err)
			}
			if err := svc.HidePort(ctx, id, 8080); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("denied HidePort(%q) = %v, want core.ErrForbidden", id, err)
			}
		}
		assertZeroRequests(t)
		if n := recs.resetCalls(); n != 0 {
			t.Fatalf("expected zero RecordStore lookups for denied callers, got %d", n)
		}
	})

	t.Run("mcp_and_graphql_surfaces", func(t *testing.T) {
		runSurfaces := func(t *testing.T, authz core.Checker, wantMCPPrefix, wantGQLCode string) {
			t.Helper()
			svc, recs := newService(authz)
			ctx := callerCtx()

			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}

			callMCP := func(t *testing.T, tool string, args map[string]any) string {
				t.Helper()
				server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
				svc.RegisterMCP(server)
				serverT, clientT := mcp.NewInMemoryTransports()
				if _, err := server.Connect(ctx, serverT, nil); err != nil {
					t.Fatal(err)
				}
				session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = session.Close() }()

				res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
				if err != nil {
					t.Fatalf("MCP %s transport err: %v", tool, err)
				}
				if !res.IsError || len(res.Content) == 0 {
					t.Fatalf("MCP %s expected tool error, got %+v", tool, res)
				}
				tc, ok := res.Content[0].(*mcp.TextContent)
				if !ok {
					t.Fatalf("MCP %s expected TextContent, got %T", tool, res.Content[0])
				}
				return tc.Text
			}

			callGQL := func(t *testing.T, query string, vars map[string]any) gqlerrors.FormattedError {
				t.Helper()
				res := graphql.Do(graphql.Params{
					Schema:         schema,
					Context:        ctx,
					RequestString:  query,
					VariableValues: vars,
				})
				if len(res.Errors) == 0 {
					t.Fatalf("GraphQL expected error, got data=%v", res.Data)
				}
				return res.Errors[0]
			}

			for _, id := range invalidIDs {
				mcpCases := []struct {
					tool string
					args map[string]any
				}{
					{"list_sandbox_executions", map[string]any{"id": id, "ownerId": "tea-a"}},
					{"stop_sandbox", map[string]any{"id": id, "ownerId": "tea-a"}},
					{"suspend_sandbox", map[string]any{"id": id, "ownerId": "tea-a"}},
					{"stop_sandbox_execution", map[string]any{"sandboxId": id, "executionId": "exe-1", "ownerId": "tea-a"}},
					{"create_sandbox_snapshot", map[string]any{"sandboxId": id, "kind": store.SandboxSnapshotFilesystem, "ownerId": "tea-a"}},
					{"list_sandbox_ports", map[string]any{"id": id, "ownerId": "tea-a"}},
					{"expose_sandbox_port", map[string]any{"id": id, "port": 8080, "ownerId": "tea-a"}},
					{"hide_sandbox_port", map[string]any{"id": id, "port": 8080, "ownerId": "tea-a"}},
				}
				for _, tc := range mcpCases {
					msg := callMCP(t, tc.tool, tc.args)
					want := wantMCPPrefix
					if strings.HasSuffix(tc.tool, "_port") || strings.HasSuffix(tc.tool, "_ports") {
						want = strings.Replace(want, "SANDBOX_NOT_FOUND", CodeSandboxIngressNotFound, 1)
					}
					if !strings.HasPrefix(msg, want) {
						t.Errorf("MCP %s(%q) = %q, want prefix %q", tc.tool, id, msg, want)
					}
				}

				gqlCases := []struct {
					name  string
					query string
					vars  map[string]any
				}{
					{"sandbox", `query($id:String!,$o:String){ sandbox(id:$id, ownerId:$o){ id } }`, map[string]any{"id": id, "o": "tea-a"}},
					{"sandboxEvents", `query($id:String!,$o:String){ sandboxEvents(sandboxId:$id, ownerId:$o){ hasMore } }`, map[string]any{"id": id, "o": "tea-a"}},
					{"sandboxExecutions", `query($id:String!,$o:String){ sandboxExecutions(id:$id, ownerId:$o){ id } }`, map[string]any{"id": id, "o": "tea-a"}},
					{"sandboxExecution", `query($id:String!,$o:String){ sandboxExecution(id:$id, executionId:"exe-1", ownerId:$o){ id } }`, map[string]any{"id": id, "o": "tea-a"}},
					{"suspendSandbox", `mutation($id:String!,$o:String){ suspendSandbox(id:$id, ownerId:$o) }`, map[string]any{"id": id, "o": "tea-a"}},
					{"terminateSandbox", `mutation($id:String!,$o:String){ terminateSandbox(id:$id, ownerId:$o) }`, map[string]any{"id": id, "o": "tea-a"}},
					{"stopSandboxExecution", `mutation($id:String!,$o:String){ stopSandboxExecution(sandboxId:$id, executionId:"exe-1", ownerId:$o) }`, map[string]any{"id": id, "o": "tea-a"}},
					{"createSandboxSnapshot", `mutation($id:String!,$o:String){ createSandboxSnapshot(sandboxId:$id, kind:"filesystem", ownerId:$o){ id } }`, map[string]any{"id": id, "o": "tea-a"}},
					{"exposeSandboxPort", `mutation($id:String!,$o:String){ exposeSandboxPort(id:$id, port:8080, ownerId:$o){ port } }`, map[string]any{"id": id, "o": "tea-a"}},
					{"hideSandboxPort", `mutation($id:String!,$o:String){ hideSandboxPort(id:$id, port:8080, ownerId:$o) }`, map[string]any{"id": id, "o": "tea-a"}},
				}
				for _, tc := range gqlCases {
					gerr := callGQL(t, tc.query, tc.vars)
					// Check the underlying error code the API error formatter maps to extensions.code.
					orig := gerr.OriginalError()
					if wrapped, ok := orig.(*gqlerrors.Error); ok {
						orig = wrapped.OriginalError
					}
					var ce *core.CodedError
					switch wantGQLCode {
					case "SANDBOX_NOT_FOUND":
						want := "SANDBOX_NOT_FOUND"
						if tc.name == "exposeSandboxPort" || tc.name == "hideSandboxPort" {
							want = CodeSandboxIngressNotFound
						}
						if !errors.As(orig, &ce) || ce.Code != want {
							t.Errorf("GraphQL %s(%q) err = %q (orig=%v), want %s", tc.name, id, gerr.Message, orig, want)
						}
					case "FORBIDDEN":
						if !errors.Is(orig, core.ErrForbidden) {
							t.Errorf("GraphQL %s(%q) err = %q (orig=%v), want core.ErrForbidden", tc.name, id, gerr.Message, orig)
						}
					}
				}
			}
			assertZeroRequests(t)
			if n := recs.resetCalls(); n != 0 {
				t.Fatalf("expected zero RecordStore lookups across MCP/GraphQL, got %d", n)
			}
		}

		t.Run("authorized", func(t *testing.T) {
			runSurfaces(t, adminChecker{}, "SANDBOX_NOT_FOUND:", "SANDBOX_NOT_FOUND")
		})
		t.Run("unauthorized", func(t *testing.T) {
			runSurfaces(t, denyChecker{}, "FORBIDDEN:", "FORBIDDEN")
		})
	})
}
