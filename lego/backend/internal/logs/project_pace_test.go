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
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A scoped tail's followers take turns (w4/m886): on any tick at most
// tailPaceUnit of them poll, and each polls once in every ceil(n/20) ticks,
// so a 100-resource tail costs what a 20-resource one did and no follower
// waits longer than its turn.
func TestTailPaceSpreadsTheFollowersOverTheTicks(t *testing.T) {
	for _, n := range []int{1, 20, 21, 60, maxLogResources} {
		every := max(1, (n+tailPaceUnit-1)/tailPaceUnit)
		paces := make([]tailPace, n)
		for i := range paces {
			paces[i] = newTailPace(n, i)
		}
		for tick := 1; tick <= 3*every; tick++ {
			due := 0
			for _, p := range paces {
				if p.due(tick) {
					due++
				}
			}
			if due > tailPaceUnit {
				t.Fatalf("%d followers: %d poll on tick %d, want at most %d", n, due, tick, tailPaceUnit)
			}
		}
		for i, p := range paces {
			turns := 0
			for tick := 1; tick <= every; tick++ {
				if p.due(tick) {
					turns++
				}
			}
			if turns != 1 {
				t.Fatalf("%d followers: follower %d polls %d times in %d ticks, want once", n, i, turns, every)
			}
		}
	}
	if !(tailPace{}).due(7) {
		t.Fatal("an unpaced follower must poll on every tick")
	}
}

// podListCounter answers and counts the pod lists a tail's followers make,
// per App, from its own index, so the count is not bounded by the fake
// client's speed.
type podListCounter struct {
	client.Client
	pods map[string]corev1.Pod
	tallies
}

func (c *podListCounter) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	pods, ok := list.(*corev1.PodList)
	if !ok {
		return c.Client.List(ctx, list, opts...)
	}
	var o client.ListOptions
	o.ApplyOptions(opts)
	app, _ := o.LabelSelector.RequiresExactMatch(core.PodLabelApp)
	c.add(app)
	pods.Items = nil
	if pod, ok := c.pods[app]; ok {
		pods.Items = []corev1.Pod{pod}
	}
	return nil
}

// paceFixture is a project of n web services, each with one running pod,
// whose tail re-lists and polls every interval.
func paceFixture(n int, interval time.Duration) (*Service, *podListCounter, []string) {
	var objs []client.Object
	var resources []savedsearch.Resource
	var ids []string
	pods := map[string]corev1.Pod{}
	for i := range n {
		id := fmt.Sprintf("srv-pace%03d", i)
		app := sampleApp(id)
		app.Spec.Type = appv1alpha1.TypeWebService
		objs = append(objs, app)
		pods[id] = *podFor(id, id+"-1")
		resources = append(resources, savedsearch.Resource{ID: id, Name: id, Type: appv1alpha1.TypeWebService})
		ids = append(ids, id)
	}
	lists := &podListCounter{Client: fakeClientWith(objs...), pods: pods, tallies: tallies{by: map[string]int{}}}
	svc := newService(nil)
	svc.Client = lists
	svc.Projects = &fakeProject{workspace: "tea-home", resources: resources}
	svc.TailRelistInterval = interval
	svc.RequestPollInterval = interval
	svc.ProjectRescopeInterval = time.Hour
	return svc, lists, ids
}

// tallies counts calls per resource.
type tallies struct {
	mu sync.Mutex
	by map[string]int
}

func (c *tallies) add(id string) {
	c.mu.Lock()
	c.by[id]++
	c.mu.Unlock()
}

func (c *tallies) snapshot() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.by)
}

// measureTailTurns opens a project tail, waits until each of ids has polled
// once (every follower is open), then counts each one's polls over window.
func measureTailTurns(t *testing.T, svc *Service, query url.Values, polls *tallies, ids []string, window time.Duration) (steady map[string]int, body string) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe?"+query.Encode(), nil)
	req.Header.Set("Accept", "text/event-stream")
	ctx, cancel := context.WithTimeout(req.Context(), time.Minute)
	defer cancel()
	served := make(chan struct{})
	go func() {
		defer close(served)
		mux.ServeHTTP(rec, req.WithContext(ctx))
	}()
	opened := func() bool {
		seen := polls.snapshot()
		for _, id := range ids {
			if seen[id] == 0 {
				return false
			}
		}
		return true
	}
	for deadline := time.Now().Add(30 * time.Second); !opened(); time.Sleep(5 * time.Millisecond) {
		select {
		case <-served:
			t.Fatalf("tail ended before every follower opened => %d %s", rec.Code, rec.Body.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("followers never all opened: %v", polls.snapshot())
		}
	}
	before := polls.snapshot()
	time.Sleep(window)
	after := polls.snapshot()
	cancel()
	<-served
	steady = map[string]int{}
	for _, id := range ids {
		steady[id] = after[id] - before[id]
	}
	return steady, rec.Body.String()
}

// A project tail of 100 web services re-lists its pods and polls the store
// at the rate a 20-service tail did, every service taking its turn, and
// every service's request line still streams (w4/m886). On the bubble's clock:
// on the machine's, a stalled process had 80 of the window's polls and missed
// some services' turn (w6/442).
func TestProjectTailOfAHundredResourcesPollsAsTwentyDid(t *testing.T) {
	const interval = 10 * time.Millisecond
	const window = 300 * time.Millisecond
	const ceiling = tailPaceUnit * int(window/interval+1)
	check := func(t *testing.T, what string, steady map[string]int) {
		t.Helper()
		total := 0
		for id, n := range steady {
			// Every follower's turn comes round inside the window.
			if n == 0 {
				t.Errorf("%s: no %s in %v", id, what, window)
			}
			total += n
		}
		t.Logf("%d %s in %v of %d-resource tail at a %v tick", total, what, window, len(steady), interval)
		if total > ceiling {
			t.Fatalf("%d %s in %v, want at most %d (20 services' rate)", total, what, window, ceiling)
		}
	}

	t.Run("pod lists", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, lists, ids := paceFixture(maxLogResources, interval)
			steady, _ := measureTailTurns(t, svc, url.Values{"project": {"prj-observed"}, "type": {LogTypeApp}}, &lists.tallies, ids, window)
			check(t, "pod lists", steady)
		})
	})

	t.Run("request polls", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc, _, ids := paceFixture(maxLogResources, interval)
			svc.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return "pro", nil })
			at := time.Now().UTC().Format(time.RFC3339Nano)
			polls := &tallies{by: map[string]int{}}
			svc.History = func(_ context.Context, _ string, q LogQuery) ([]LogEntry, error) {
				polls.add(q.App)
				return []LogEntry{{Timestamp: at, Message: "request of " + q.App, Labels: map[string]string{LabelType: LogTypeRequest}}}, nil
			}
			steady, body := measureTailTurns(t, svc, url.Values{"project": {"prj-observed"}, "type": {LogTypeRequest}}, polls, ids, window)
			check(t, "store polls", steady)
			got := tailResources(t, body)
			for _, id := range ids {
				if len(got[id]) != 1 {
					t.Errorf("%s streamed %v, want its one request line", id, got[id])
				}
			}
		})
	})
}
