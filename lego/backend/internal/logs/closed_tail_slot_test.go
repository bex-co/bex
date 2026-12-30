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

package logs

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// edgeConn is a tail's connection as bex-api has it behind Cloudflare: when the
// client leaves, the request's context lives on, and only a write tells.
type edgeConn struct {
	mu     sync.Mutex
	header http.Header
	status int
	body   bytes.Buffer
	left   bool
}

func (c *edgeConn) Header() http.Header { return c.header }

func (c *edgeConn) WriteHeader(status int) { c.status = status }

func (c *edgeConn) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.left {
		return 0, errors.New("the edge reset the stream")
	}
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(p)
}

func (c *edgeConn) Flush() {}

// leave closes the client's side of the connection.
func (c *edgeConn) leave() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.left = true
}

func (c *edgeConn) keepalives() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return bytes.Count(c.body.Bytes(), []byte(": keepalive\n\n"))
}

// edgeTails opens one person's tails of query on svc, in a synctest bubble.
// Every one ends with the test.
func edgeTails(t *testing.T, svc *Service, query string) (open func() *edgeConn) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	ctx, cancel := context.WithCancel(core.WithIdentity(t.Context(), core.Identity{Subject: "alice", Method: core.MethodSession}))
	var tails sync.WaitGroup
	t.Cleanup(func() {
		cancel()
		tails.Wait()
	})
	return func() *edgeConn {
		conn := &edgeConn{header: http.Header{}}
		req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+query, nil).WithContext(ctx)
		req.Header.Set("Accept", "text/event-stream")
		tails.Go(func() { mux.ServeHTTP(conn, req) })
		synctest.Wait()
		return conn
	}
}

// w3-routine/339: over HTTP/3 and HTTP/1.1 Cloudflare does not tell bex-api that
// a client closed its tail, so a quiet one held its slot until a keepalive found
// out, up to 25 s: whoever opened Logs a sixth time in 20 s was refused with one
// tab open. Every kind of tail now frees its slot within 5 s, at the production
// cadence, and tails that are open still count.
func TestAClosedTailFreesItsSlotWithinFiveSeconds(t *testing.T) {
	const slots, bound = 5, 5 * time.Second
	for _, tc := range []struct {
		name, query string
		service     func() *Service
	}{
		{"a service with no pod", "resource=web&type=app", func() *Service {
			return tailService(newScriptedStream(nil).follow, sampleApp("web"))
		}},
		{"a quiet build", "resource=web&type=build", func() *Service { return quietBuildService(nil) }},
		{"app and build lines", "resource=web&type=app&type=build", func() *Service { return quietBuildService(nil) }},
		{"a project", "project=prj-observed&type=app", func() *Service {
			svc, _, _ := paceFixture(3, time.Second)
			return svc
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				svc := tc.service()
				svc.TailRelistInterval, svc.TailHeartbeatInterval, svc.BuildPodWaitInterval = 0, 0, 0
				svc.MaxSSEConnsPerSubject = slots
				open := edgeTails(t, svc, tc.query)

				var conns []*edgeConn
				for i := range slots {
					conn := open()
					if conn.status != http.StatusOK {
						t.Fatalf("tail %d => %d, want 200", i+1, conn.status)
					}
					conns = append(conns, conn)
				}
				time.Sleep(time.Minute)
				if got := open().status; got != http.StatusTooManyRequests {
					t.Fatalf("a sixth tail beside five open ones => %d, want 429", got)
				}

				for _, conn := range conns {
					conn.leave()
				}
				time.Sleep(bound)
				synctest.Wait()
				if got := open().status; got != http.StatusOK {
					t.Fatalf("a sixth tail %v after the five closed => %d, want 200", bound, got)
				}
			})
		})
	}
}

// A project's tail is one connection, so it writes one keepalive an interval and
// not one for each of its followers.
func TestAProjectTailWritesOneKeepaliveAnInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, _, _ := paceFixture(maxLogResources, time.Second)
		conn := edgeTails(t, svc, "project=prj-observed&type=app")()
		time.Sleep(time.Minute)
		synctest.Wait()
		if got, want := conn.keepalives(), int(time.Minute/DefaultTailHeartbeatInterval); got != want {
			t.Fatalf("%d keepalives in a minute, want %d", got, want)
		}
	})
}
