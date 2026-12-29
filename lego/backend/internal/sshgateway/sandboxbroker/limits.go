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
	"cmp"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

const (
	DefaultMaxConns             = 512
	DefaultMaxConnsPerWorkspace = 256
	DefaultMaxConnsPerPod       = 32
	// The transparent entry carries every TCP 443 connection of every group
	// sandbox, where the proxy carries only proxy clients' (ADR122 D6 item 8,
	// Caps). A sandbox Pod holds Render's "Max concurrent connections per
	// sandbox" (render.com/docs/outbound-connections): 4,096 under allow-all
	// and 1,024 "across all allowed hostnames" under allow-list. Envoy sends
	// all of one sandbox's connections to one replica, so these are the
	// sandbox's own bounds, and a workspace's holds two allow-all sandboxes at
	// theirs on a replica (w8-routine/m987), with 4,096 left for the others.
	DefaultTransparentMaxConns             = 12288
	DefaultTransparentMaxConnsPerWorkspace = 8192
	DefaultTransparentMaxConnsAllowAll     = 4096
	DefaultTransparentMaxConnsAllowList    = 1024
)

// ConnLimits bound one entry's concurrent connections in this replica: in all,
// for one workspace over all of its sandboxes, and for one sandbox Pod. Total
// is above PerWorkspace, so that a workspace at its own bound leaves room for
// the others. A zero field uses the entry's default.
type ConnLimits struct {
	Total, PerWorkspace, PerPod int
}

// or is l with d's bound for each one l leaves at zero.
func (l ConnLimits) or(d ConnLimits) ConnLimits {
	return ConnLimits{
		Total:        cmp.Or(l.Total, d.Total),
		PerWorkspace: cmp.Or(l.PerWorkspace, d.PerWorkspace),
		PerPod:       cmp.Or(l.PerPod, d.PerPod),
	}
}

// TransparentPodCaps bound a sandbox Pod's concurrent connections through the
// transparent entry by its networkPolicy, as Render bounds a sandbox's
// outbound connections ("Max concurrent connections per sandbox",
// render.com/docs/outbound-connections). A deny-all sandbox, which Render
// gives none, is refused by its policy whatever its cap.
type TransparentPodCaps struct {
	AllowAll, AllowList int
}

// forPolicy is the cap of a sandbox under policy.
func (c TransparentPodCaps) forPolicy(policy sandbox.NetworkPolicy) int {
	if policy.Default == sandbox.NetworkPolicyAllowAll {
		return cmp.Or(c.AllowAll, DefaultTransparentMaxConnsAllowAll)
	}
	return cmp.Or(c.AllowList, DefaultTransparentMaxConnsAllowList)
}

// connCounter counts one entry's open connections. Its zero value is ready.
type connCounter struct {
	mu          sync.Mutex
	total       int
	byWorkspace map[string]int
	byPod       map[string]int
}

// acquire counts one connection of workspace's sandbox Pod at podIP and
// returns its release, to be called once, or the scope that has no room for
// it: "identity" (the Pod), "workspace" or "global". The three counts are read
// and raised under one lock, so connections that arrive together pass none of
// the limits.
func (c *connCounter) acquire(limits ConnLimits, workspace, podIP string) (release func(), full string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.byPod[podIP] >= limits.PerPod:
		return nil, "identity"
	case c.byWorkspace[workspace] >= limits.PerWorkspace:
		return nil, "workspace"
	case c.total >= limits.Total:
		return nil, "global"
	}
	if c.byPod == nil {
		c.byWorkspace, c.byPod = map[string]int{}, map[string]int{}
	}
	c.total++
	c.byWorkspace[workspace]++
	c.byPod[podIP]++
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.total--
		decrement(c.byWorkspace, workspace)
		decrement(c.byPod, podIP)
	}, ""
}

// decrement lowers counts[key], and forgets a key that reaches zero.
func decrement(counts map[string]int, key string) {
	if counts[key]--; counts[key] == 0 {
		delete(counts, key)
	}
}
