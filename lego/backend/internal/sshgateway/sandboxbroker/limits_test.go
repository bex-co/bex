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

package sandboxbroker

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// Each bound refuses under its own name, and a release makes room for exactly
// one more.
func TestConnCounterHoldsEachBound(t *testing.T) {
	limits := ConnLimits{Total: 5, PerWorkspace: 3, PerPod: 2}
	var c connCounter
	acquire := func(workspace, pod, want string) func() {
		t.Helper()
		release, full := c.acquire(limits, workspace, pod)
		if full != want || (release == nil) != (want != "") {
			t.Fatalf("%s/%s: refused by %q, want %q", workspace, pod, full, want)
		}
		return release
	}
	first := acquire("tea-1", "10.0.0.1", "")
	acquire("tea-1", "10.0.0.1", "")
	acquire("tea-1", "10.0.0.1", "identity")
	acquire("tea-1", "10.0.0.2", "")
	acquire("tea-1", "10.0.0.2", "workspace")
	acquire("tea-2", "10.0.1.1", "")
	last := acquire("tea-2", "10.0.1.2", "")
	acquire("tea-3", "10.0.2.1", "global")

	first()
	acquire("tea-1", "10.0.0.2", "")
	acquire("tea-1", "10.0.0.1", "workspace")
	last()
	acquire("tea-3", "10.0.2.1", "")
	acquire("tea-3", "10.0.2.1", "global")
}

// Connections of one workspace that arrive together, from as many sandboxes as
// it likes, never pass its bound, and once they end nothing stays counted.
func TestConnCounterHoldsAWorkspaceUnderConcurrentArrivals(t *testing.T) {
	limits := ConnLimits{Total: 1000, PerWorkspace: 100, PerPod: 7}
	var (
		c        connCounter
		wg       sync.WaitGroup
		admitted atomic.Int64
		releases = make(chan func(), 1000)
		start    = make(chan struct{})
	)
	for i := range 1000 {
		wg.Go(func() {
			<-start
			if release, _ := c.acquire(limits, "tea-1", fmt.Sprintf("10.0.0.%d", i%50)); release != nil {
				admitted.Add(1)
				releases <- release
			}
		})
	}
	close(start)
	wg.Wait()
	close(releases)
	if got := admitted.Load(); got != 100 {
		t.Fatalf("%d connections admitted, want the workspace's 100", got)
	}
	for release := range releases {
		release()
	}
	if c.total != 0 || len(c.byWorkspace) != 0 || len(c.byPod) != 0 {
		t.Fatalf("after every release: total %d, workspaces %v, Pods %v", c.total, c.byWorkspace, c.byPod)
	}
}

// On both entries a tunnel holds one place, which its end gives back.
func TestATunnelHoldsOnePlaceUntilItEnds(t *testing.T) {
	held := func(t *testing.T, c *connCounter, want int) {
		t.Helper()
		var got int
		for range 500 {
			c.mu.Lock()
			got = c.total
			c.mu.Unlock()
			if got == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%d places held, want %d", got, want)
	}
	t.Run("proxy", func(t *testing.T) {
		b, _ := testBroker(t, newUpstreamCA(t), nil, func(context.Context, string, string) (net.Conn, error) {
			upstream, _ := net.Pipe()
			return upstream, nil
		})
		status, tunnel := pipeConnect(t, b)
		if status != http.StatusOK {
			t.Fatalf("CONNECT = %d, want 200", status)
		}
		held(t, &b.proxyConns, 1)
		_ = tunnel.Close()
		held(t, &b.proxyConns, 0)
	})
	t.Run("transparent", func(t *testing.T) {
		var b *Broker
		h := newTransparentHarness(t, sandbox.NetworkPolicy{Default: sandbox.NetworkPolicyAllowAll}, nil, func(broker *Broker) { b = broker })
		status, body, tunnel, _ := h.connect(t, transparentDst, envoyHeaders(transparentDst))
		if status != http.StatusOK {
			t.Fatalf("CONNECT = %d %q, want 200", status, body)
		}
		held(t, &b.transparentConns, 1)
		_ = tunnel.Close()
		held(t, &b.transparentConns, 0)
	})
}

// On each entry a workspace at its bound leaves another's sandbox the whole of
// its own, and on the transparent one it still holds two sandboxes at Render's
// number for allow-all.
func TestDefaultLimitsLeaveASandboxItsWholeCap(t *testing.T) {
	for name, l := range map[string]ConnLimits{
		"proxy":       {DefaultMaxConns, DefaultMaxConnsPerWorkspace, DefaultMaxConnsPerPod},
		"transparent": {DefaultTransparentMaxConns, DefaultTransparentMaxConnsPerWorkspace, DefaultTransparentMaxConnsAllowAll},
	} {
		if room := l.Total - l.PerWorkspace; room < l.PerPod {
			t.Errorf("%s: a workspace at its bound leaves %d connections, want a sandbox's %d", name, room, l.PerPod)
		}
	}
	if DefaultTransparentMaxConnsPerWorkspace < 2*DefaultTransparentMaxConnsAllowAll {
		t.Errorf("a workspace holds %d transparent connections, below two allow-all sandboxes at %d", DefaultTransparentMaxConnsPerWorkspace, DefaultTransparentMaxConnsAllowAll)
	}
}
