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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/m888 t006: a workspace's shared filesystems' data goes with the
// workspace. The purge asks the store's agent to delete the workspace's tree
// once its sandboxes are ended, a failure fails the purge so the delete is
// retried, and a deployment without the agent has nothing to delete.
func TestPurgeWorkspaceDeletesTheSharedFilesystems(t *testing.T) {
	opensandbox, client := newFakeOpenSandbox(t)
	opensandbox.add("os-1", "Running", time.Now(), "900", nil)
	agent, agentClient := newSFSAgent(t, opensandbox)
	agent.hold("tea-a")
	p := &WorkspacePurger{Client: client, Keys: lookupKeys{keys: map[string]string{"tea-a": "key-a"}}, SharedFilesystems: agentClient}
	if err := p.PurgeWorkspace(context.Background(), "tea-a"); err != nil {
		t.Fatalf("purge: %v", err)
	}
	calls, before := agent.recorded()
	if !slices.Equal(calls, []string{"DELETE tea-a"}) {
		t.Fatalf("store agent calls = %v, want one DELETE of tea-a", calls)
	}
	if !slices.Contains(before[0], "terminate os-1") {
		t.Fatalf("OpenSandbox calls before the delete = %v, want the sandbox terminated first", before[0])
	}

	// A repeat, as a retried workspace delete sends, is a success.
	if err := p.PurgeWorkspace(context.Background(), "tea-a"); err != nil {
		t.Fatalf("repeat purge: %v", err)
	}

	// A store that fails the delete fails the purge, naming the workspace.
	for _, status := range []int{http.StatusInternalServerError, http.StatusServiceUnavailable, http.StatusBadRequest} {
		agent.fail(status, `{"error":"xfs_quota failed"}`)
		err := p.PurgeWorkspace(context.Background(), "tea-a")
		if err == nil || !strings.Contains(err.Error(), "tea-a") || !strings.Contains(err.Error(), "xfs_quota failed") {
			t.Fatalf("purge with the store answering %d = %v, want the failure, naming tea-a and the store's error", status, err)
		}
	}

	// Without the agent (BEX_SFS_AGENT_URL unset) the purge does the rest and
	// asks no store.
	agent.fail(0, "")
	sent, _ := agent.recorded()
	plain := &WorkspacePurger{Client: client, Keys: lookupKeys{keys: map[string]string{"tea-a": "key-a"}}}
	if err := plain.PurgeWorkspace(context.Background(), "tea-a"); err != nil {
		t.Fatalf("purge without the agent: %v", err)
	}
	if calls, _ := agent.recorded(); len(calls) != len(sent) {
		t.Fatalf("store agent calls = %v, want none from the purge without the agent", calls[len(sent):])
	}
}

// w6/m888 t006: the orphan sweep deletes the store's data of every workspace
// with no row, and nothing else: not a workspace that exists or is being
// created, not an id that is not a workspace's, and nothing at all when the
// store's list or the workspace lookup fails. It runs beside the registry step
// and without it.
func TestOrphanSweepDeletesTheSharedFilesystemsOfDeletedWorkspaces(t *testing.T) {
	gone, alsoGone, live, creating := ids.New(ids.Workspace), ids.New(ids.Workspace), ids.New(ids.Workspace), ids.New(ids.Workspace)
	workspaces := &fakeWorkspaces{exist: map[string]bool{live: true, creating: true}}
	f := newSweepFixture(t, workspaces)
	agent, client := newSFSAgent(t, nil)
	agent.hold(gone, alsoGone, live, creating, "not-a-workspace")
	f.sweeper.SharedFilesystems = client
	f.registry.add(ns(gone)+"os-1-sandbox", "snap-gen1")

	f.sweeper.Sweep(context.Background())
	calls, _ := agent.recorded()
	deletes := deleteCalls(calls)
	if want := []string{"DELETE " + alsoGone, "DELETE " + gone}; !slices.Equal(deletes, sortedCopy(want)) {
		t.Fatalf("deletes = %v, want only the gone workspaces %v", deletes, want)
	}
	if asked := workspaces.askedIDs(); slices.Contains(asked, "not-a-workspace") {
		t.Fatalf("the sweep asked about %v: an id that is not a workspace's is not its business", asked)
	}
	if left := f.registry.tags(ns(gone) + "os-1-sandbox"); len(left) != 0 {
		t.Fatalf("the registry step did not run beside it: %v left", left)
	}

	// A failed store list or workspace lookup deletes nothing, and counts.
	for _, tc := range []struct {
		name  string
		setup func()
	}{
		{"store list fails", func() { workspaces.err = nil; agent.fail(http.StatusServiceUnavailable, `{"error":"down"}`) }},
		{"workspace lookup fails", func() { agent.fail(0, ""); workspaces.err = errors.New("database down") }},
	} {
		name, setup := tc.name, tc.setup
		t.Run(name, func(t *testing.T) {
			agent.hold(gone)
			setup()
			f.clock.advance(orphanSweepInterval)
			failed := f.failures()
			sent, _ := agent.recorded()
			before := len(deleteCalls(sent))
			f.sweeper.Sweep(context.Background())
			calls, _ := agent.recorded()
			if after := len(deleteCalls(calls)); after != before {
				t.Fatalf("%s: the sweep deleted %d workspaces' data", name, after-before)
			}
			if f.failures() <= failed {
				t.Fatalf("%s: the failure was not counted", name)
			}
		})
	}
}

// The shared filesystem step is bounded per round, and runs with no registry.
func TestOrphanSweepOfSharedFilesystemsIsBoundedAndNeedsNoRegistry(t *testing.T) {
	agent, client := newSFSAgent(t, nil)
	var held []string
	for range 3 {
		held = append(held, ids.New(ids.Workspace))
	}
	agent.hold(held...)
	clock := &sweepClock{now: time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)}
	metrics := NewStorageMetrics(prometheus.NewRegistry())
	s := &OrphanSweeper{SharedFilesystems: client, Workspaces: &fakeWorkspaces{}, Metrics: metrics, Now: clock.Now, maxSharedFilesystemWorkspaces: 2}
	s.Sweep(context.Background())
	calls, _ := agent.recorded()
	if n := len(deleteCalls(calls)); n != 2 {
		t.Fatalf("the first round deleted %d workspaces' data (calls %v), want 2", n, calls)
	}
	clock.now = clock.now.Add(orphanSweepInterval)
	s.Sweep(context.Background())
	calls, _ = agent.recorded()
	if n := len(deleteCalls(calls)); n != 3 {
		t.Fatalf("after two rounds %d workspaces' data is deleted (calls %v), want all 3", n, calls)
	}
	if got := testutil.ToFloat64(metrics.orphanFailures); got != 0 {
		t.Fatalf("failures = %v, want none", got)
	}
}

func deleteCalls(calls []string) []string {
	var out []string
	for _, call := range calls {
		if strings.HasPrefix(call, "DELETE ") {
			out = append(out, call)
		}
	}
	slices.Sort(out)
	return out
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

// w6/m888 t006: shared filesystem bytes stay out of the per-workspace sandbox
// storage cap (BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE): the cap reads only
// the registry's retained images. A workspace one byte under the cap whose
// shared filesystem holds 150 GB still suspends, and at the cap the refusal
// counts the images alone. The store's usage is never read.
func TestSharedFilesystemBytesStayOutOfTheStorageCap(t *testing.T) {
	const limit = int64(10_000_000_000)
	f := newMountFixture(t)
	f.agent.usedBytes = 150_000_000_000
	usage := &fakeStorageUsage{bytes: limit - 1}
	f.svc.Storage, f.svc.MaxStorageBytes = usage, limit

	rec := f.create(t, `[{"name":"agent-data","mountPath":"/data"}]`)
	var box Sandbox
	if err := json.Unmarshal(rec.Body.Bytes(), &box); err != nil || rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if got := f.serve(http.MethodPost, "/v1/sandboxes/"+box.ID+"/suspend?ownerId=tea-a", ""); got.Code != http.StatusAccepted {
		t.Fatalf("suspend under the cap with a full shared filesystem = %d %s, want 202", got.Code, got.Body)
	}

	usage.bytes = limit
	rec = f.create(t, `[{"name":"agent-data","mountPath":"/data"}]`)
	_ = json.Unmarshal(rec.Body.Bytes(), &box)
	refused := f.serve(http.MethodPost, "/v1/sandboxes/"+box.ID+"/suspend?ownerId=tea-a", "")
	var body struct {
		Code   string         `json:"code"`
		Params map[string]any `json:"params"`
	}
	_ = json.Unmarshal(refused.Body.Bytes(), &body)
	if refused.Code != http.StatusTooManyRequests || body.Code != CodeSandboxStorageLimit || body.Params["usedBytes"] != float64(limit) {
		t.Fatalf("suspend at the cap = %d %s, want 429 %s counting the images alone (%d bytes)", refused.Code, refused.Body, CodeSandboxStorageLimit, limit)
	}
	if calls, _ := f.agent.recorded(); slices.ContainsFunc(calls, func(c string) bool { return !strings.HasPrefix(c, "tea-a/") }) {
		t.Fatalf("store agent calls = %v, want only the creates' PUTs: the cap reads no shared filesystem usage", calls)
	}
}

// w6/m888 t006: Render bills nothing for shared filesystems, so the meter
// reads nothing of them. Every sample of a sandbox that mounts a 150 GB
// shared filesystem carries the same billed dimensions as a twin that mounts
// none (plan, compute weight, memory, billing mode), its storage reference is
// its own suspend image, and the meter never asks the store for usage.
func TestSharedFilesystemsAreNotMetered(t *testing.T) {
	f := newMountFixture(t)
	f.agent.usedBytes = 150_000_000_000
	created := map[string]string{} // public id -> what it mounts
	for _, mounts := range []string{`[{"name":"agent-data","mountPath":"/data"}]`, ""} {
		rec := f.create(t, mounts)
		var box Sandbox
		if err := json.Unmarshal(rec.Body.Bytes(), &box); err != nil || rec.Code != http.StatusCreated {
			t.Fatalf("create = %d %s", rec.Code, rec.Body)
		}
		created[box.ID] = mounts
		f.suspendAndResume(t, box.ID)
	}

	type billed struct {
		tier                string
		weight, memory      int64
		usageBilled, stored bool
	}
	byMount := map[bool]map[string]billed{} // mounted -> phase -> dimensions
	f.meter.mu.Lock()
	observations := slices.Clone(f.meter.observations)
	f.meter.mu.Unlock()
	for _, obs := range observations {
		mounts, ours := created[obs.SandboxID]
		if !ours {
			continue
		}
		osID := f.os.idOf(obs.SandboxID)
		if obs.StorageRef != osID {
			t.Fatalf("sandbox %s samples storage ref %q, want its own suspend image %s", obs.SandboxID, obs.StorageRef, osID)
		}
		mounted := mounts != ""
		if byMount[mounted] == nil {
			byMount[mounted] = map[string]billed{}
		}
		byMount[mounted][obs.Phase] = billed{obs.Tier, obs.WeightMilli, obs.MemoryMiB, obs.UsageBilled, obs.StorageRef != ""}
	}
	if len(byMount[true]) == 0 || len(byMount[true]) != len(byMount[false]) {
		t.Fatalf("samples by phase: mounted %v, unmounted %v; want the same phases sampled for both", byMount[true], byMount[false])
	}
	for phase, got := range byMount[true] {
		if want := byMount[false][phase]; got != want {
			t.Fatalf("a %s sample of the mounted sandbox bills %+v, the twin %+v: the mount must not change what is billed", phase, got, want)
		}
	}
	if calls, _ := f.agent.recorded(); slices.ContainsFunc(calls, func(c string) bool { return !strings.HasPrefix(c, "tea-a/") }) {
		t.Fatalf("store agent calls = %v, want only the PUTs of the create and the resume", calls)
	}
}

// sweepRows is the orphan sweep's read of a workspace's shared filesystem
// rows: the ids each workspace has, or err.
type sweepRows struct {
	rows map[string][]string
	err  error
}

func (r *sweepRows) SharedFilesystems(_ context.Context, ws string) ([]store.SharedFilesystem, error) {
	if r.err != nil {
		return nil, r.err
	}
	out := []store.SharedFilesystem{}
	for _, id := range r.rows[ws] {
		out = append(out, store.SharedFilesystem{ID: id, WorkspaceID: ws})
	}
	return out, nil
}

// w8-routine/m986: in a workspace that exists, the sweep deletes the
// directory of each filesystem the store holds and no row names (a delete
// whose purge did not finish), and none that has a row. A failed read of the
// rows deletes nothing and counts. Without the rows, existing workspaces are
// left alone, as before.
func TestOrphanSweepDeletesTheDataOfDeletedSharedFilesystems(t *testing.T) {
	live, gone := ids.New(ids.Workspace), ids.New(ids.Workspace)
	kept, deleted := ids.New(ids.SharedFilesystem), ids.New(ids.SharedFilesystem)
	agent, client := newSFSAgent(t, nil)
	agent.holdFilesystems(live, kept, deleted, "not-an-sfs-id")
	agent.hold(gone)
	clock := &sweepClock{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)}
	metrics := NewStorageMetrics(prometheus.NewRegistry())
	rows := &sweepRows{rows: map[string][]string{live: {kept}}}
	s := &OrphanSweeper{SharedFilesystems: client, Workspaces: &fakeWorkspaces{exist: map[string]bool{live: true}}, Metrics: metrics, Now: clock.Now}

	s.Sweep(context.Background())
	if calls, _ := agent.recorded(); !slices.Equal(deleteCalls(calls), []string{"DELETE " + gone}) {
		t.Fatalf("without the rows the sweep deleted %v, want only the gone workspace", deleteCalls(calls))
	}

	s.Filesystems = rows
	rows.err = errors.New("database down")
	clock.now = clock.now.Add(orphanSweepInterval)
	failed := testutil.ToFloat64(metrics.orphanFailures)
	s.Sweep(context.Background())
	if calls, _ := agent.recorded(); len(deleteCalls(calls)) != 1 {
		t.Fatalf("a failed read of the rows deleted %v", deleteCalls(calls))
	}
	if testutil.ToFloat64(metrics.orphanFailures) <= failed {
		t.Fatal("the failed read of the rows was not counted")
	}

	rows.err = nil
	clock.now = clock.now.Add(orphanSweepInterval)
	s.Sweep(context.Background())
	calls, _ := agent.recorded()
	if got := deleteCalls(calls); !slices.Equal(got, sortedCopy([]string{"DELETE " + gone, "DELETE " + live + "/" + deleted})) {
		t.Fatalf("deletes = %v, want the gone workspace, then only %s's deleted filesystem", got, live)
	}
	if held := agent.heldFilesystems(live); !slices.Equal(held, []string{kept, "not-an-sfs-id"}) {
		t.Fatalf("the store holds %v of %s, want the kept filesystem and what is not an sfs- id", held, live)
	}
}
