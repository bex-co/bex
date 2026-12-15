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
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w9/m1170 t006–t007, ADR130 D2–D3: past the deleted workspaces, a round
// attributes every repository of a workspace that exists by its owner, exports
// the bytes, reports what nothing owns, and deletes only an unowned rootfs
// image past the grace, and only when switched to delete.

// fakeOwners answers which objects a row owns from a fixed "kind/id" set.
type fakeOwners struct {
	owned map[string]bool
	err   error
}

func (f *fakeOwners) SandboxRegistryOwners(_ context.Context, _ string, objects store.SandboxRegistryObjects) (store.SandboxRegistryObjects, error) {
	if f.err != nil {
		return store.SandboxRegistryObjects{}, f.err
	}
	var out store.SandboxRegistryObjects
	pick := func(kind string, from []string, into *[]string) {
		for _, id := range from {
			if f.owned[kind+"/"+id] {
				*into = append(*into, id)
			}
		}
	}
	pick(registryKindRootfs, objects.Rootfs, &out.Rootfs)
	pick(registryKindSnapshot, objects.Snapshots, &out.Snapshots)
	pick(registryKindImage, objects.Images, &out.Images)
	return out, nil
}

// fakeLive is OpenSandbox's list of each workspace's sandboxes.
type fakeLive struct {
	live map[string]map[string]bool
	err  error
}

func (f *fakeLive) LiveSandboxRefs(context.Context, []string) (map[string]map[string]bool, error) {
	return f.live, f.err
}

// attributionFixture is a registry holding one repository of each kind and
// owner state under a workspace that exists, and one under a deleted one.
type attributionFixture struct {
	*sweepFixture
	live, gone string
	owners     *fakeOwners
	lister     *fakeLive
}

func newAttributionFixture(t *testing.T) *attributionFixture {
	t.Helper()
	live, gone := ids.New(ids.Workspace), ids.New(ids.Workspace)
	f := &attributionFixture{sweepFixture: newSweepFixture(t, &fakeWorkspaces{exist: map[string]bool{live: true}}), live: live, gone: gone}
	now := f.clock.now
	old, young := now.Add(-48*time.Hour), now.Add(-time.Hour)
	r := f.registry
	r.addImage(ns(live)+"os-listed-sandbox", "snap-gen1", old, map[string]int64{"L1": 1000})
	r.addImage(ns(live)+"os-row-sandbox", "snap-gen1", old, map[string]int64{"L2": 2000})
	r.addImage(ns(live)+"os-row-sandbox", "snap-gen2", old, map[string]int64{"L2": 2000, "L3": 3000})
	r.addImage(ns(live)+"os-old-sandbox", "snap-gen1", old, map[string]int64{"L4": 4000})
	r.addImage(ns(live)+"os-old-sandbox", "snap-gen2", old.Add(time.Hour), map[string]int64{"L4": 4000, "L5": 500})
	r.addImage(ns(live)+"os-young-sandbox", "snap-gen1", young, map[string]int64{"L6": 600})
	r.addImage(ns(live)+"os-undated-sandbox", "snap-gen1", time.Time{}, map[string]int64{"L7": 70})
	r.addImage(ns(live)+"snapshots/snp-owned", snapshotImageTag, old, map[string]int64{"L8": 800})
	r.addImage(ns(live)+"snapshots/snp-gone", snapshotImageTag, old, map[string]int64{"L9": 90})
	r.addImage(ns(live)+"images/sbb-owned", imageTag, old, map[string]int64{"L10": 10})
	r.addImage(ns(live)+"images/sbb-gone", imageTag, old, map[string]int64{"L11": 11})
	r.add(ns(live) + "os-emptied-sandbox")                                                   // emptied: listed, no tag
	r.addImage(ns(live)+"cache/os-x-sandbox", "snap-gen1", old, map[string]int64{"L12": 12}) // not a shape bex writes
	r.addImage(ns(gone)+"os-1-sandbox", "snap-gen1", old, map[string]int64{"L13": 13})
	f.owners = &fakeOwners{owned: map[string]bool{"rootfs/os-row": true, "snapshot/snp-owned": true, "image/sbb-owned": true}}
	f.lister = &fakeLive{live: map[string]map[string]bool{live: {"os-listed": true}}}
	f.sweeper.Owners, f.sweeper.Live = f.owners, f.lister
	return f
}

func (f *attributionFixture) bytes(kind, state string) float64 {
	return testutil.ToFloat64(f.metrics.registryBytes.WithLabelValues(kind, state))
}

// liveDeletes is the deletes under the workspace that exists.
func (f *attributionFixture) liveDeletes() []string {
	var out []string
	for _, d := range f.registry.deletes() {
		if len(d) > len(ns(f.live)) && d[:len(ns(f.live))] == ns(f.live) {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// With the default setting a round attributes every byte, reports, and deletes
// nothing in a workspace that exists: each repository's bytes are its tags'
// blobs counted once, an owned one is owned whether a row or OpenSandbox's list
// claims it, an unowned one is within the grace until its newest image is a
// day old (or forever when its config states no time), and an emptied
// repository or a shape bex does not write counts for nothing.
func TestOrphanSweepAttributesAndByDefaultDeletesNothingInExistingWorkspaces(t *testing.T) {
	f := newAttributionFixture(t)
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	f.sweeper.Sweep(context.Background())

	for _, c := range []struct {
		kind, state string
		want        float64
	}{
		{registryKindRootfs, ownerStateOwned, 1100 + 5200}, // listed; row (L2 once across two tags)
		{registryKindRootfs, ownerStateUnownedGrace, 700 + 170},
		{registryKindRootfs, ownerStateUnowned, 4700}, // newest image 47 h old
		{registryKindSnapshot, ownerStateOwned, 900},
		{registryKindSnapshot, ownerStateUnownedGrace, 0},
		{registryKindSnapshot, ownerStateUnowned, 190},
		{registryKindImage, ownerStateOwned, 110},
		{registryKindImage, ownerStateUnownedGrace, 0},
		{registryKindImage, ownerStateUnowned, 111},
	} {
		if got := f.bytes(c.kind, c.state); got != c.want {
			t.Errorf("bex_sandbox_registry_bytes{kind=%q,owner_state=%q} = %v, want %v", c.kind, c.state, got, c.want)
		}
	}
	if got := f.liveDeletes(); len(got) != 0 {
		t.Errorf("report mode deleted %v in a workspace that exists", got)
	}
	// The report counts what it attributed and names each unowned repository,
	// for the person who checks it; the emptied one is not counted.
	out := logged.String()
	if !strings.Contains(out, "4 owned, 2 unowned within the grace, 3 unowned (5001 bytes)") {
		t.Errorf("summary missing or wrong in log:\n%s", out)
	}
	for _, repo := range []string{"os-old-sandbox", "snapshots/snp-gone", "images/sbb-gone"} {
		if !strings.Contains(out, ns(f.live)+repo+" has no owner") {
			t.Errorf("%s not reported in log:\n%s", repo, out)
		}
	}
	if strings.Contains(out, "os-young-sandbox has no owner") || strings.Contains(out, "os-emptied-sandbox") {
		t.Errorf("reported a repository within the grace or an emptied one:\n%s", out)
	}
	if got := f.registry.tags(ns(f.gone) + "os-1-sandbox"); len(got) != 0 {
		t.Errorf("the deleted workspace's repository kept %v: attribution must not stop that step", got)
	}
	if got := f.failures(); got != 0 {
		t.Errorf("failures = %v", got)
	}
}

// Switched to delete, a round deletes the tags of the unowned rootfs image past
// the grace and nothing else: not one within the grace or undated, not an owned
// one, and never a snapshot's or an image's repository, whose rows delete them.
func TestOrphanSweepDeleteModeDeletesOnlyUnownedRootfsPastTheGrace(t *testing.T) {
	f := newAttributionFixture(t)
	f.sweeper.Sandboxes = SandboxSweepDelete

	f.sweeper.Sweep(context.Background())

	want := []string{ns(f.live) + "os-old-sandbox:snap-gen1", ns(f.live) + "os-old-sandbox:snap-gen2"}
	if got := f.liveDeletes(); !slices.Equal(got, want) {
		t.Errorf("deleted %v, want only %v", got, want)
	}
	if got := f.reaped(); got != 2 {
		t.Errorf("repositories reaped = %v, want 2 (the deleted workspace's and the unowned rootfs image)", got)
	}
}

// A failed read of any owner, or of the registry, exports nothing and deletes
// nothing in a workspace that exists, even in delete mode, and counts a
// failure: with a lookup down, everything would look unowned.
func TestOrphanSweepAttributionFailedReadExportsAndDeletesNothing(t *testing.T) {
	for name, fail := range map[string]func(*attributionFixture){
		"opensandbox list": func(f *attributionFixture) { f.lister.err = errors.New("runtime is not answering") },
		"owner lookup":     func(f *attributionFixture) { f.owners.err = errors.New("database is down") },
		"registry read":    func(f *attributionFixture) { f.registry.failReadsOf(ns(f.live) + "os-young-sandbox") },
	} {
		t.Run(name, func(t *testing.T) {
			f := newAttributionFixture(t)
			f.sweeper.Sandboxes = SandboxSweepDelete
			fail(f)

			f.sweeper.Sweep(context.Background())

			if n := testutil.CollectAndCount(f.metrics.registryBytes); n != 0 {
				t.Errorf("exported %d series after a failed read", n)
			}
			if got := f.liveDeletes(); len(got) != 0 {
				t.Errorf("deleted %v after a failed read", got)
			}
			if got := f.failures(); got != 1 {
				t.Errorf("failures = %v, want 1", got)
			}
		})
	}
}

// A state that empties reads 0 at the next round, not its last value.
func TestOrphanSweepAttributionResetsAStateThatEmpties(t *testing.T) {
	f := newAttributionFixture(t)
	f.sweeper.Sweep(context.Background())
	if got := f.bytes(registryKindRootfs, ownerStateUnowned); got != 4700 {
		t.Fatalf("first round: unowned rootfs = %v, want 4700", got)
	}
	f.owners.owned["rootfs/os-old"] = true
	f.clock.advance(orphanSweepInterval)

	f.sweeper.Sweep(context.Background())

	if got := f.bytes(registryKindRootfs, ownerStateUnowned); got != 0 {
		t.Errorf("second round: unowned rootfs = %v, want 0 once its owner appears", got)
	}
	if got := f.bytes(registryKindRootfs, ownerStateOwned); got != 1100+5200+4700 {
		t.Errorf("second round: owned rootfs = %v, want %v", got, 1100+5200+4700)
	}
}

// TenantSandboxes lists each workspace through its own tenant key. A workspace
// with no key has no sandbox listed; any failed read fails the whole answer.
func TestTenantSandboxesListsEachWorkspaceThroughItsKey(t *testing.T) {
	var fail bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		switch r.Header.Get("OPEN-SANDBOX-API-KEY") {
		case "key-a":
			_, _ = w.Write([]byte(`[{"id":"os-1","status":{"state":"Running"}},{"id":"os-2","status":{"state":"Paused"}}]`))
		default:
			t.Errorf("listed with key %q", r.Header.Get("OPEN-SANDBOX-API-KEY"))
			_, _ = w.Write([]byte(`[]`))
		}
	}))
	defer srv.Close()
	keys := &fakeTenantKeys{keys: []store.SandboxTenantKey{{WorkspaceID: "ws-a", APIKey: "key-a"}, {WorkspaceID: "ws-other", APIKey: "key-other"}}}
	lister := TenantSandboxes{Client: NewClient(srv.URL), Keys: keys}

	live, err := lister.LiveSandboxRefs(context.Background(), []string{"ws-a", "ws-keyless"})
	if err != nil {
		t.Fatal(err)
	}
	if !live["ws-a"]["os-1"] || !live["ws-a"]["os-2"] || len(live["ws-a"]) != 2 {
		t.Errorf("ws-a = %v, want os-1 and os-2, the paused one included", live["ws-a"])
	}
	if got, ok := live["ws-keyless"]; !ok || len(got) != 0 {
		t.Errorf("ws-keyless = %v (present %v), want an empty set", got, ok)
	}

	fail = true
	if _, err := lister.LiveSandboxRefs(context.Background(), []string{"ws-a"}); err == nil {
		t.Error("a failed list must fail the answer")
	}
	fail = false
	keys.err = errors.New("database is down")
	if _, err := lister.LiveSandboxRefs(context.Background(), []string{"ws-a"}); err == nil {
		t.Error("a failed key read must fail the answer")
	}
}

type fakeTenantKeys struct {
	keys []store.SandboxTenantKey
	err  error
}

func (f *fakeTenantKeys) ListSandboxTenantKeys(context.Context) ([]store.SandboxTenantKey, error) {
	return f.keys, f.err
}
