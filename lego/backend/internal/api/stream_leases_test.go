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

package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

func mcpListen(path string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Accept", "text/event-stream")
	r.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	r.Header.Set(mcpSessionHeader, newMCPSessionID())
	return r
}

// One subject holds at most 100 MCP listening streams, on /mcp and
// /mcp/cloud-agents together, a workspace 500 and the replicas 1,000. The GET
// past a cap is refused 429 with Retry-After, and a closed stream's lease goes
// to the next one.
func TestMCPListeningStreamCaps(t *testing.T) {
	workspaces, people := coretest.StreamCapsShape(DefaultMCPListenCaps)
	members := coretest.Members{}
	for w := range workspaces {
		for p := range people {
			members[fmt.Sprintf("mcp-%02d-%d", w, p)] = []string{fmt.Sprintf("tea-mcp%02d", w)}
		}
	}
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default", Workspace: members}, Deps{})
	mounts := []http.Handler{srv.mcpHTTPHandler(), srv.mcpToolsetHTTPHandler(ToolsetCloudAgents)}
	opened := 0
	coretest.CheckStreamCaps(t, DefaultMCPListenCaps, func(w, p int) (int, http.Header, func()) {
		opened++
		r := mcpListen(mcpEndpointPaths[opened%len(mounts)])
		r = r.WithContext(core.WithIdentity(r.Context(), core.Identity{Subject: fmt.Sprintf("mcp-%02d-%d", w, p), Method: core.MethodOAuth2}))
		return coretest.OpenStream(t, mounts[opened%len(mounts)], r)
	})
}

// quietBlueprintFixture is blueprintFixtureStore with a LISTEN that reports
// nothing, so a Blueprint update stream holds open with no hint to send.
type quietBlueprintFixture struct{ *blueprintFixtureStore }

func (quietBlueprintFixture) ListenBlueprintSyncs(ctx context.Context, _ func(store.BlueprintSyncChange)) {
	<-ctx.Done()
}

// Every route exempt from the request budget is bounded some other way: each
// held stream takes a lease of its kind before it streams, which this proves
// for each by opening one caller's configured cap of them through bex-api's own
// handler and one more, and the one route that takes none names what bounds it.
// A route made exempt without either fails here.
func TestEveryBudgetExemptRouteIsBounded(t *testing.T) {
	boundedWithoutLease := map[string]string{
		// sandbox.StreamExec: the ssh-gateway admits at most
		// BEX_SANDBOX_MAX_STREAMS of them a replica (ADR018), and before it
		// does the stream waits no longer than LongResumeWait for a resume.
		"POST /v1/sandboxes/{id}/exec": "the ssh-gateway's stream cap, after at most LongResumeWait",
	}
	leased := map[string]func(t *testing.T){
		"GET /v1/logs/subscribe": func(t *testing.T) {
			follow := func(ctx context.Context, _, _, _ string, _ time.Time) (io.ReadCloser, error) {
				pr, pw := io.Pipe()
				go func() {
					<-ctx.Done()
					_ = pw.Close()
				}()
				return pr, nil
			}
			srv := NewServer(&core.Base{Client: fakeClient(sampleApp("myapp"), podFor("myapp", "myapp-pod1")), Namespace: "default"}, Deps{PodLogsFollow: follow})
			srv.Logs.MaxSSEConnsPerSubject = 2
			proveLeased(t, srv, 2, func() *http.Request {
				r := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?ownerId=tea-a&resource=myapp", nil)
				r.Header.Set("Accept", "text/event-stream")
				return r
			})
		},
		"GET /v1/blueprints/{id}/syncs/subscribe": func(t *testing.T) {
			blueprints := quietBlueprintFixture{&blueprintFixtureStore{rows: map[string]store.Blueprint{
				"blp-exempt": {ID: "blp-exempt", TenantID: "tea-exempt", Name: "exempt"},
			}}}
			srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{BlueprintsStore: blueprints})
			srv.Apps.BlueprintStreamCaps = core.StreamCaps{Max: 10, PerSubject: 2, PerWorkspace: 5}
			proveLeased(t, srv, 2, func() *http.Request {
				return httptest.NewRequest(http.MethodGet, "/v1/blueprints/blp-exempt/syncs/subscribe?ownerId=tea-exempt", nil)
			})
		},
		"GET {mcpEndpointPaths}": func(t *testing.T) {
			for _, path := range mcpEndpointPaths {
				t.Run(path, func(t *testing.T) {
					srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
					srv.MCPListenCaps = core.StreamCaps{Max: 10, PerSubject: 2, PerWorkspace: 5}
					proveLeased(t, srv, 2, func() *http.Request { return mcpListen(path) })
				})
			}
		},
	}
	for _, e := range budgetExemptions {
		bound, unleased := boundedWithoutLease[e.route]
		prove, ok := leased[e.route]
		switch {
		case unleased && ok:
			t.Errorf("%s is listed both as leased and as %s", e.route, bound)
		case unleased:
			delete(boundedWithoutLease, e.route)
		case ok:
			delete(leased, e.route)
			t.Run(e.route, prove)
		default:
			t.Errorf("%s is exempt from the request budget, takes no stream lease this test proves and names no other bound", e.route)
		}
	}
	for route := range boundedWithoutLease {
		t.Errorf("%s is listed but no longer exempt", route)
	}
	for route := range leased {
		t.Errorf("%s is proven but no longer exempt", route)
	}
}

// proveLeased opens perSubject streams through srv's handler as one caller,
// each answered 200 and held, then one more, refused 429; once one of them
// closes, the next is admitted.
func proveLeased(t *testing.T, srv *Server, perSubject int, newRequest func() *http.Request) {
	t.Helper()
	srv.HydraAdminURL = fakeHydraURL(t)
	h, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	open := func() (int, http.Header, func()) {
		r := newRequest()
		r.Header.Set("Authorization", "Bearer "+testToken)
		return coretest.OpenStream(t, h, r)
	}
	var ends []func()
	for n := range perSubject {
		status, header, end := open()
		if status != http.StatusOK {
			t.Fatalf("stream %d of %d = %d %v, want 200", n+1, perSubject, status, header)
		}
		ends = append(ends, end)
	}
	if status, header, _ := open(); status != http.StatusTooManyRequests {
		t.Fatalf("stream %d = %d %v, want 429", perSubject+1, status, header)
	}
	ends[0]()
	if status, _, _ := open(); status != http.StatusOK {
		t.Fatalf("a stream once another closed = %d, want 200", status)
	}
}
