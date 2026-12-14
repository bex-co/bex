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

package logforward

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Deploys names the deploys a service's instances run (Datadog's `deploy:` and
// `build:` tags, ADR129 § HTTPS providers).
type Deploys interface {
	// DeployRefsByGeneration is the deploy of appID's release at generation.
	DeployRefsByGeneration(ctx context.Context, appID string, generation int64) (store.DeployRefs, error)
	// LiveDeployRefs is appID's live deploy, for a pod with no revision.
	LiveDeployRefs(ctx context.Context, appID string) (store.DeployRefs, error)
}

const (
	// deployFoundTTL keeps an answer for a revision: a release's deploy does
	// not change. deployMissTTL keeps an empty or failed one for a short while,
	// so a rollout whose row is not yet readable is asked again, and a cron
	// job's live deploy follows a redeploy within it.
	deployFoundTTL = 10 * time.Minute
	deployMissTTL  = 30 * time.Second
	// deployLookupTimeout bounds one database read on the forwarding path.
	deployLookupTimeout = 3 * time.Second
	// deployCacheMax bounds the cache; past it the cache starts over.
	deployCacheMax = 8192
)

type deployKey struct {
	app string
	gen int64 // 0: the app's live deploy
}

type deployEntry struct {
	refs    store.DeployRefs
	expires time.Time
}

// deployCache answers each line's deploy from a bounded cache of the control
// plane's deploy rows, one read per instance revision rather than per line.
type deployCache struct {
	mu sync.Mutex
	m  map[deployKey]deployEntry
}

// refs is the deploy and build of a line of res from a pod labelled with
// revision (`rev-<generation>`, the operator's pod label). An App's pod with
// no revision is a cron job's run, which follows the live deploy; a one-off
// job's pod and every datastore line carry none, and a revision that does not
// parse is not looked up.
func (c *deployCache) refs(src Deploys, now time.Time, res Resource, revision string) store.DeployRefs {
	if src == nil || (res.Type != "cron" && revision == "") || !isAppType(res.Type) {
		return store.DeployRefs{}
	}
	key := deployKey{app: res.ID}
	if revision != "" {
		n, err := strconv.ParseInt(strings.TrimPrefix(revision, "rev-"), 10, 64)
		if err != nil || n <= 0 || !strings.HasPrefix(revision, "rev-") {
			return store.DeployRefs{}
		}
		key.gen = n
	}
	c.mu.Lock()
	e, ok := c.m[key]
	c.mu.Unlock()
	if ok && now.Before(e.expires) {
		return e.refs
	}
	ctx, cancel := context.WithTimeout(context.Background(), deployLookupTimeout)
	defer cancel()
	var r store.DeployRefs
	var err error
	if key.gen == 0 {
		r, err = src.LiveDeployRefs(ctx, key.app)
	} else {
		r, err = src.DeployRefsByGeneration(ctx, key.app, key.gen)
	}
	ttl := deployFoundTTL
	if err != nil || r.Deploy == "" || key.gen == 0 {
		ttl = deployMissTTL
	}
	c.mu.Lock()
	if c.m == nil || len(c.m) >= deployCacheMax {
		c.m = map[deployKey]deployEntry{}
	}
	c.m[key] = deployEntry{refs: r, expires: now.Add(ttl)}
	c.mu.Unlock()
	return r
}

func isAppType(t string) bool {
	switch t {
	case "web", "pserv", "worker", "cron":
		return true
	}
	return false
}
