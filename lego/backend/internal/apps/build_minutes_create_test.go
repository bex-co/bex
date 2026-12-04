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
	"fmt"
	"math/rand"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The invariant: a service created into a workspace whose builds the sweeper
// stopped for the month carries the stop from birth. The operator refuses a
// build, pre-deploy run or initial hook only while the App carries the
// current-month mark, and the sweeper stamps existing Apps on its five-minute
// tick — so without the stamp a create between sweeps starts its first build
// before the next sweep marks it, and a started build runs to completion. The
// new App must inherit the mark from any non-deleting sibling that carries
// this month's, exactly the set ResourceLimits counts toward
// pipelineMinutesExceeded.
func stoppedSibling(name, tenant, mark string, deleting bool) *appv1alpha1.App {
	a := tenantApp(name, tenant)
	if mark != "" {
		a.Annotations = map[string]string{appv1alpha1.AnnotationBuildMinutesExhausted: mark}
	}
	if deleting {
		a.DeletionTimestamp = &metav1.Time{Time: time.Now()}
		a.Finalizers = []string{"test.bex.co/deleting"}
	}
	return a
}

// stoppedCarrier is stoppedSibling as a build-source carrier: the sweeper
// marks carriers too, and the interactive create inherits from them through
// the tenant listing.
func stoppedCarrier(name, tenant, mark string, deleting bool) *appv1alpha1.App {
	a := stoppedSibling(name, tenant, mark, deleting)
	a.Spec.Type = appv1alpha1.TypeBuildSource
	return a
}

func createIn(t *testing.T, svc *Service, name string) {
	t.Helper()
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	if _, err := svc.create(ctx, CreateRequest{Name: name, Image: "nginx:1"}); err != nil {
		t.Fatalf("create %s: %v", name, err)
	}
}

func TestCreateInheritsStoppedBuildMinutesMark(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := appv1alpha1.BuildMinutesMonth(now)
	for _, tc := range []struct {
		name     string
		siblings []*appv1alpha1.App
		wantMark string
	}{
		{
			name:     "stopped sibling marks the newborn",
			siblings: []*appv1alpha1.App{stoppedSibling("old", "tea-a", month, false)},
			wantMark: month,
		},
		{
			name:     "a carrier-held stop marks the newborn",
			siblings: []*appv1alpha1.App{stoppedCarrier("builder", "tea-a", month, false)},
			wantMark: month,
		},
		{
			name: "stale mark does not carry over",
			siblings: []*appv1alpha1.App{
				stoppedSibling("old", "tea-a", appv1alpha1.BuildMinutesMonth(now.AddDate(0, -1, 0)), false),
			},
		},
		{
			name: "a deleting sibling's mark says nothing",
			siblings: []*appv1alpha1.App{
				stoppedSibling("old", "tea-a", month, true),
			},
		},
		{
			name:     "no siblings means no mark",
			siblings: nil,
		},
		{
			name: "another workspace's stop does not leak over",
			siblings: []*appv1alpha1.App{
				tenantApp("other", "tea-a"),
				stoppedSibling("old", "tea-b", month, false),
			},
		},
		{
			name: "one stopped sibling marks among unmarked ones",
			siblings: []*appv1alpha1.App{
				tenantApp("one", "tea-a"),
				stoppedSibling("two", "tea-a", month, false),
				tenantApp("three", "tea-a"),
			},
			wantMark: month,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingStore{}
			svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec, tc.siblings...)
			svc.Clock = func() time.Time { return now }
			createIn(t, svc, "web")
			a := getTenantApp(t, cl, "tea-a", "web")
			if got := a.Annotations[appv1alpha1.AnnotationBuildMinutesExhausted]; got != tc.wantMark {
				t.Errorf("new App mark = %q, want %q", got, tc.wantMark)
			}
		})
	}
}

// TestStackCreateInheritsStoppedBuildMinutesMark runs the same rule through
// the Blueprint stack apply's real verb: a service the sync creates while a
// sibling carries this month's stop is written already marked, reusing the
// apply's shared listing (no new read), so the operator refuses its first
// build exactly as it refuses its siblings'.
func TestStackCreateInheritsStoppedBuildMinutesMark(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := appv1alpha1.BuildMinutesMonth(now)
	api := webApp("tea-a", "api", "nginx:1")
	api.Annotations = map[string]string{appv1alpha1.AnnotationBuildMinutesExhausted: month}
	svc, cl, ctx := tenantStackService(api)
	svc.Clock = func() time.Time { return now }
	manifest := webStack + `  - name: worker
    type: web
    runtime: image
    image: {url: nginx:2}
`
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	for name, want := range map[string]string{"web": month, "worker": month} {
		a := getTenantApp(t, cl, "tea-a", name)
		if got := a.Annotations[appv1alpha1.AnnotationBuildMinutesExhausted]; got != want {
			t.Errorf("stack-created %s mark = %q, want %q", name, got, want)
		}
	}
}

// A build-source carrier carries the stop like a service does: the sweeper
// marks every App (services and carriers alike), and a carrier can be the only
// marked sibling — a workspace with just a carrier that exhausted the month's
// pipeline minutes. A Blueprint sync that creates a service then must stamp
// the newborn too, or its first build runs in a stopped month while an
// interactive create in the same workspace is refused.
func TestStackCreateInheritsCarrierHeldStoppedBuildMinutesMark(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := appv1alpha1.BuildMinutesMonth(now)
	carrier := webApp("tea-a", "builder", "nginx:1")
	carrier.Spec.Type = appv1alpha1.TypeBuildSource
	carrier.Annotations = map[string]string{appv1alpha1.AnnotationBuildMinutesExhausted: month}
	svc, cl, ctx := tenantStackService(carrier)
	svc.Clock = func() time.Time { return now }
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: webStack}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	a := getTenantApp(t, cl, "tea-a", "web")
	if got := a.Annotations[appv1alpha1.AnnotationBuildMinutesExhausted]; got != month {
		t.Errorf("stack-created web mark = %q, want %q: the stop is carrier-held", got, month)
	}
}

// TestCreateStopMarkMatchesSiblings pins the inheritance rule as a property:
// over generated sibling sets the newborn is marked exactly when a
// non-deleting same-workspace sibling carries the current month's mark.
func TestCreateStopMarkMatchesSiblings(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	month := appv1alpha1.BuildMinutesMonth(now)
	stale := appv1alpha1.BuildMinutesMonth(now.AddDate(0, -1, 0))
	rng := rand.New(rand.NewSource(7))
	target := 40 + rng.Intn(160)
	var stamped, liveUnmarked, markedOnlyDeleting, nothingLive int
	for i := 0; i < target; i++ {
		n := 1 + rng.Intn(4)
		siblings := make([]*appv1alpha1.App, 0, n)
		var want string
		for j := 0; j < n; j++ {
			tenant := "tea-a"
			if rng.Intn(4) == 0 {
				tenant = "tea-b"
			}
			mark := ""
			switch rng.Intn(4) {
			case 0:
				mark = month
			case 1:
				mark = stale
			}
			deleting := rng.Intn(5) == 0
			sib := stoppedSibling(fmt.Sprintf("sib-%d", j), tenant, mark, deleting)
			if rng.Intn(3) == 0 {
				// Carriers carry the stop like services do: the sweeper
				// marks every App, and the tenant listing the interactive
				// create inherits through keeps them.
				sib.Spec.Type = appv1alpha1.TypeBuildSource
			}
			siblings = append(siblings, sib)
			if tenant == "tea-a" && !deleting && mark == month {
				want = month
			}
		}
		rec := &recordingStore{}
		svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, rec, siblings...)
		svc.Clock = func() time.Time { return now }
		createIn(t, svc, "web")
		a := getTenantApp(t, cl, "tea-a", "web")
		if got := a.Annotations[appv1alpha1.AnnotationBuildMinutesExhausted]; got != want {
			t.Fatalf("siblings %+v: new App mark = %q, want %q", siblings, got, want)
		}
		switch {
		case want != "":
			stamped++
		default:
			liveSame, markedLive := false, false
			for _, s := range siblings {
				if s.Labels[core.LabelTenant] != "tea-a" || !s.DeletionTimestamp.IsZero() {
					continue
				}
				liveSame = true
				if s.Annotations[appv1alpha1.AnnotationBuildMinutesExhausted] == month {
					markedLive = true
				}
			}
			switch {
			case markedLive:
				t.Fatalf("siblings %+v: a live marked sibling exists but want is empty", siblings)
			case liveSame:
				liveUnmarked++
			default:
				nothingLive++
			}
			markedDeleting := false
			for _, s := range siblings {
				if !s.DeletionTimestamp.IsZero() && s.Annotations[appv1alpha1.AnnotationBuildMinutesExhausted] == month {
					markedDeleting = true
				}
			}
			if markedDeleting && !liveSame {
				markedOnlyDeleting++
			}
		}
	}
	if stamped == 0 || liveUnmarked == 0 || nothingLive == 0 || markedOnlyDeleting == 0 {
		t.Errorf("counters stamped=%d liveUnmarked=%d nothingLive=%d markedOnlyDeleting=%d: a boundary never ran",
			stamped, liveUnmarked, nothingLive, markedOnlyDeleting)
	}
}
