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
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeDeploys answers by generation and counts the reads.
type fakeDeploys struct {
	mu    sync.Mutex
	byGen map[string]store.DeployRefs // "app/gen"
	live  map[string]store.DeployRefs
	err   error
	reads int
}

func (f *fakeDeploys) DeployRefsByGeneration(_ context.Context, app string, gen int64) (store.DeployRefs, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.byGen[app+"/"+string(rune('0'+gen))], f.err
}

func (f *fakeDeploys) LiveDeployRefs(_ context.Context, app string) (store.DeployRefs, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	return f.live[app], f.err
}

func TestTwoInstancesOfOneServiceOnDifferentDeploysGetTheirOwn(t *testing.T) {
	d := &fakeDeploys{byGen: map[string]store.DeployRefs{
		"srv-web/1": {Deploy: "dep-old"}, "srv-web/2": {Deploy: "dep-new", Build: "bld-new"},
	}}
	var c deployCache
	web := Resource{ID: "srv-web", Type: "web"}
	now := t0
	if got := c.refs(d, now, web, "rev-1"); got.Deploy != "dep-old" || got.Build != "" {
		t.Errorf("rev-1 = %+v, want dep-old and no build", got)
	}
	if got := c.refs(d, now, web, "rev-2"); got.Deploy != "dep-new" || got.Build != "bld-new" {
		t.Errorf("rev-2 = %+v, want dep-new and bld-new", got)
	}
	if got := c.refs(d, now, web, "rev-1"); got.Deploy != "dep-old" {
		t.Errorf("rev-1 again = %+v: a cached answer must stay its own", got)
	}
	if d.reads != 2 {
		t.Errorf("reads = %d, want 2: one per revision, not per line", d.reads)
	}
}

func TestADeployNameIsLeftOutWhereBexCannotKnowIt(t *testing.T) {
	d := &fakeDeploys{byGen: map[string]store.DeployRefs{"srv-web/1": {Deploy: "dep-1"}}}
	var c deployCache
	for name, tc := range map[string]struct {
		src Deploys
		res Resource
		rev string
	}{
		"no deploy source":         {nil, Resource{ID: "srv-web", Type: "web"}, "rev-1"},
		"no revision on a web":     {d, Resource{ID: "srv-web", Type: "web"}, ""},
		"unparsable revision":      {d, Resource{ID: "srv-web", Type: "web"}, "rev-x"},
		"not a revision":           {d, Resource{ID: "srv-web", Type: "web"}, "1"},
		"a datastore":              {d, Resource{ID: "dpg-1", Type: "postgres"}, "rev-1"},
		"no deploy at that rev":    {d, Resource{ID: "srv-web", Type: "web"}, "rev-9"},
		"another service's deploy": {d, Resource{ID: "srv-other", Type: "web"}, "rev-1"},
	} {
		if got := c.refs(tc.src, t0, tc.res, tc.rev); got != (store.DeployRefs{}) {
			t.Errorf("%s: refs = %+v, want none", name, got)
		}
	}
}

func TestACronRunFollowsTheLiveDeployAndARedeployIsSeenWithinTheMissTTL(t *testing.T) {
	d := &fakeDeploys{live: map[string]store.DeployRefs{"srv-cron": {Deploy: "dep-1"}}}
	var c deployCache
	cron := Resource{ID: "srv-cron", Type: "cron"}
	if got := c.refs(d, t0, cron, ""); got.Deploy != "dep-1" {
		t.Fatalf("cron = %+v, want dep-1", got)
	}
	d.live["srv-cron"] = store.DeployRefs{Deploy: "dep-2"}
	if got := c.refs(d, t0.Add(time.Second), cron, ""); got.Deploy != "dep-1" {
		t.Errorf("within the TTL = %+v, want the cached dep-1", got)
	}
	if got := c.refs(d, t0.Add(deployMissTTL+time.Second), cron, ""); got.Deploy != "dep-2" {
		t.Errorf("after the TTL = %+v, want dep-2", got)
	}
}

func TestAFailedOrEmptyLookupIsAskedAgainSoonAndNeverPoisonsALaterRollout(t *testing.T) {
	d := &fakeDeploys{byGen: map[string]store.DeployRefs{}, err: errors.New("db down")}
	var c deployCache
	web := Resource{ID: "srv-web", Type: "web"}
	if got := c.refs(d, t0, web, "rev-3"); got != (store.DeployRefs{}) {
		t.Fatalf("an error must read as no deploy, got %+v", got)
	}
	d.err, d.byGen["srv-web/3"] = nil, store.DeployRefs{Deploy: "dep-3"}
	if got := c.refs(d, t0.Add(deployMissTTL+time.Second), web, "rev-3"); got.Deploy != "dep-3" {
		t.Errorf("after the rollout's row appears = %+v, want dep-3", got)
	}
}

func TestDatadogLinesCarryTheirPodsDeployThroughTheForwarder(t *testing.T) {
	ca := newTestCert(t)
	in, client := newIntake(t, ca)
	settings := &fakeSettings{}
	settings.set(store.LogStreamSetting{WorkspaceID: "tea-a", Setting: "send", Endpoint: ddEndpoint, HasToken: true})
	dir := Directory{"tea-a": {"app/web": {ID: "srv-web", Slug: "web", Type: "web"}}}
	old, fresh := appLine(t0, "web", "info", "from-old"), appLine(t0.Add(time.Second), "web", "error", "from-new")
	old.Labels["revision"], fresh.Labels["revision"] = "rev-1", "rev-2"
	fresh.Labels["pod"] = "web-5c8d-q9z8w"
	src := fakeSource{"tea-a": {old, fresh, appLine(t0.Add(2*time.Second), "web", "info", "no-revision")}}
	f := newForwarder(ca, settings, fakeTokens{logstreams.SecretPath("tea-a", ""): "dd-key"}, dir, src, nil, prometheus.NewRegistry())
	f.HTTP = client
	f.Deploys = &fakeDeploys{byGen: map[string]store.DeployRefs{"srv-web/1": {Deploy: "dep-old"}, "srv-web/2": {Deploy: "dep-new", Build: "bld-new"}}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.Sync(ctx)
	t.Cleanup(f.Stop)
	f.tick(ctx, "tea-a", t0.Add(-time.Second))
	body := ""
	for _, r := range in.wait(t, 1) {
		body += r.body
	}
	for _, want := range []string{
		`"ddtags":"deploy:dep-old,level:info"`, `"ddtags":"deploy:dep-new,build:bld-new,level:error"`, `"ddtags":"level:info"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Datadog body lacks %s:\n%s", want, body)
		}
	}
	if strings.Contains(body, "deploy:,") || strings.Contains(body, "build:,") {
		t.Errorf("an empty tag was sent: %s", body)
	}
}
