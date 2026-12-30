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
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeMeterStore is safe for concurrent use: parallel requests (the group
// admission tests) observe and label sandboxes at once. A test reads a field
// directly only once the work that writes it has returned.
type fakeMeterStore struct {
	mu sync.Mutex

	keys         []store.SandboxTenantKey
	observations []store.SandboxMeterObservation
	missingWS    string
	missingSeen  []string
	labels       map[string]string // "<workspace>/<sandbox>" -> display name

	unsized     []store.SandboxStorageObject
	reapable    []store.SandboxStorageObject
	reaped      []string
	sized       []string
	accrueCalls int
	pruneCalls  int
	stats       store.SandboxStorageStats

	cpuWindows  []store.SandboxCPUWindow
	cpuAccrued  map[string]float64 // sandbox id -> CPU-seconds added
	cpuDeferred []string
	cpuStats    store.SandboxCPUStats
}

func (f *fakeMeterStore) ClaimSandboxCPUWindows(context.Context, time.Time, time.Time, int) ([]store.SandboxCPUWindow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cpuWindows, nil
}

func (f *fakeMeterStore) AccrueSandboxCPUWindow(_ context.Context, w store.SandboxCPUWindow, seconds float64) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cpuAccrued == nil {
		f.cpuAccrued = map[string]float64{}
	}
	f.cpuAccrued[w.SandboxID] += seconds
	return true, nil
}

func (f *fakeMeterStore) DeferSandboxCPUWindow(_ context.Context, w store.SandboxCPUWindow, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cpuDeferred = append(f.cpuDeferred, w.SandboxID)
	return nil
}

func (f *fakeMeterStore) SandboxCPUStats(context.Context) (store.SandboxCPUStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cpuStats, nil
}

func (f *fakeMeterStore) PruneSandboxIntervals(context.Context, time.Time, int) (int64, error) {
	return 0, nil
}

func (f *fakeMeterStore) ClaimUnsizedSandboxStorage(context.Context, time.Time, int) ([]store.SandboxStorageObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.unsized, nil
}

func (f *fakeMeterStore) SetSandboxStorageBytes(_ context.Context, ws, id string, _ time.Time, bytes int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sized = append(f.sized, fmt.Sprintf("%s/%s=%d", ws, id, bytes))
	return nil
}

func (f *fakeMeterStore) PruneSandboxStorage(context.Context, time.Time, int) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pruneCalls++
	return 0, nil
}

func (f *fakeMeterStore) AccrueSandboxStorage(context.Context, time.Time, int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accrueCalls++
	return 0, nil
}

func (f *fakeMeterStore) SandboxStorageStats(context.Context, time.Time) (store.SandboxStorageStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stats, nil
}

func (f *fakeMeterStore) ListReapableSandboxStorage(context.Context, int) ([]store.SandboxStorageObject, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reapable, nil
}

func (f *fakeMeterStore) MarkSandboxStorageReaped(_ context.Context, ws, id string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reaped = append(f.reaped, ws+"/"+id)
	return nil
}

func (f *fakeMeterStore) RecordResourceDisplayNames(_ context.Context, ws string, records []store.ResourceDisplayName) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.labels == nil {
		f.labels = map[string]string{}
	}
	for _, r := range records {
		f.labels[ws+"/"+r.ID] = r.Name
	}
	return nil
}

func (f *fakeMeterStore) ListSandboxTenantKeys(context.Context) ([]store.SandboxTenantKey, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.keys, nil
}

func (f *fakeMeterStore) ObserveSandboxMeter(_ context.Context, obs store.SandboxMeterObservation) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.observations = append(f.observations, obs)
	return nil
}

func (f *fakeMeterStore) TerminateMissingSandboxMeters(_ context.Context, ws string, seen []string, _ time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.missingWS, f.missingSeen = ws, append([]string(nil), seen...)
	return nil
}

func (f *fakeMeterStore) EndKeylessSandboxes(context.Context, time.Time) (int, error) {
	return 0, nil
}

func TestComputeWeightMilliUsesAgentCoreCPUAndMemoryRatio(t *testing.T) {
	for _, tc := range []struct {
		cpu, memory string
		want        int64
	}{
		{cpu: "500m", memory: "512Mi", want: 553},
		{cpu: "1", memory: "1Gi", want: 1106},
	} {
		got, err := computeWeightMilli(tc.cpu, tc.memory)
		if err != nil || got != tc.want {
			t.Errorf("weight(%s,%s) = %d, %v; want %d", tc.cpu, tc.memory, got, err, tc.want)
		}
	}
	if _, err := computeWeightMilli("bad", "512Mi"); err == nil {
		t.Error("invalid CPU accepted")
	}
}

func TestMeterPollUsesTenantScopeAndAuthoritativePhase(t *testing.T) {
	var gotKey string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get(tenantKeyHeader)
		_, _ = fmt.Fprint(w, `[{"id":"os-1","metadata":{`+
			`"bex.co/workspace":"tea-a","bex.co/plan":"starter",`+
			`"bex.co/compute-weight-milli":"553","app.bex.co/regime":"sandbox"},`+
			`"status":{"state":"Running"}}]`)
	}))
	t.Cleanup(upstream.Close)
	at := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	fake := &fakeMeterStore{keys: []store.SandboxTenantKey{{WorkspaceID: "tea-a", APIKey: "secret-key"}}}
	m := &Meter{Client: NewClient(upstream.URL), Store: fake, Now: func() time.Time { return at }}
	m.poll(context.Background())
	if gotKey != "secret-key" {
		t.Fatalf("tenant key = %q", gotKey)
	}
	if len(fake.observations) != 1 {
		t.Fatalf("observations = %+v", fake.observations)
	}
	obs := fake.observations[0]
	if obs.Phase != "running" || obs.WeightMilli != 553 || obs.Tier != "starter" || !obs.ObservedAt.Equal(at) || !obs.Read || obs.StorageRef != "os-1" {
		t.Fatalf("observation = %+v", obs)
	}
	if fake.missingWS != "tea-a" || len(fake.missingSeen) != 1 || fake.missingSeen[0] != "os-1" {
		t.Fatalf("missing reconciliation = %q %v", fake.missingWS, fake.missingSeen)
	}
}

func TestMeterObservationExcludesSuspendedPhaseAndLegacyUnknownShape(t *testing.T) {
	base := osSandbox{ID: "os-1", Metadata: map[string]string{
		metadataWorkspace: "tea-a", metadataPlan: "starter", metadataRegime: metadataSandboxRegime,
		metadataComputeWeight: "553",
	}}
	base.Status.State = "Paused"
	obs, ok := meterObservation(base, time.Now())
	if !ok || obs.Phase != "suspended" {
		t.Fatalf("paused observation = %+v ok=%v", obs, ok)
	}
	delete(base.Metadata, metadataComputeWeight)
	if _, ok := meterObservation(base, time.Now()); ok {
		t.Error("legacy sandbox with unknown shape must not be retroactively charged")
	}
}

// w22/m313: the memory meter bills the memory a sandbox was created with: the
// stamped value, else its plan's size, and never a guess for a sandbox with
// neither (a template-sized one that predates the stamp).
func TestSandboxMemoryMiB(t *testing.T) {
	for _, tc := range []struct {
		name string
		meta map[string]string
		want int64
	}{
		{"stamped", map[string]string{metadataMemoryMiB: "2048", metadataPlan: "starter"}, 2048},
		{"stamp wins over the plan", map[string]string{metadataMemoryMiB: "4096", metadataPlan: "1c-2g"}, 4096},
		{"no stamp: the plan's size", map[string]string{metadataPlan: "1c-2g"}, 2048},
		{"deprecated plan alias", map[string]string{metadataPlan: "starter"}, 512},
		{"garbage stamp falls back to the plan", map[string]string{metadataMemoryMiB: "lots", metadataPlan: "2c-4g"}, 4096},
		{"neither: unknown, not guessed", map[string]string{}, 0},
		{"unknown plan and no stamp", map[string]string{metadataPlan: "custom"}, 0},
		{"non-positive stamp is ignored", map[string]string{metadataMemoryMiB: "0"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sandboxMemoryMiB(osSandbox{Metadata: tc.meta}); got != tc.want {
				t.Errorf("sandboxMemoryMiB = %d, want %d", got, tc.want)
			}
		})
	}
	for memory, want := range map[string]int64{"2Gi": 2048, "512Mi": 512, "1G": 954, "bad": 0, "0": 0, "": 0} {
		if got := memoryMiBOf(memory); got != want {
			t.Errorf("memoryMiBOf(%q) = %d, want %d", memory, got, want)
		}
	}
}

// A suspend's own sample records a pause when it is only accepted, before its
// image is committed, so it must never open the storage object (w22/m313).
func TestASuspendsOwnSampleIsNotARead(t *testing.T) {
	fake := &fakeMeterStore{}
	m := &Meter{Store: fake, Now: func() time.Time { return time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC) }}
	raw := osSandbox{ID: "os-1", Metadata: map[string]string{
		metadataWorkspace: "tea-a", metadataPlan: "starter", metadataRegime: metadataSandboxRegime,
		metadataComputeWeight: "553",
	}}
	raw.Status.State = string(StatusSuspended)
	m.Observe(context.Background(), raw)
	if len(fake.observations) != 1 || fake.observations[0].Read || fake.observations[0].Phase != "suspended" {
		t.Fatalf("observations = %+v, want one suspended sample that is not a read", fake.observations)
	}
}

func TestMeterObservationCarriesMemory(t *testing.T) {
	raw := osSandbox{ID: "os-1", Metadata: map[string]string{
		metadataWorkspace: "tea-a", metadataPlan: "1c-2g", metadataRegime: metadataSandboxRegime,
		metadataComputeWeight: "1211", metadataMemoryMiB: "2048",
	}}
	raw.Status.State = "Running"
	obs, ok := meterObservation(raw, time.Now())
	if !ok || obs.MemoryMiB != 2048 || obs.WeightMilli != 1211 {
		t.Fatalf("observation = %+v ok=%v", obs, ok)
	}
}

// w1/112: a sandbox outside any agent session had no charge label, so every
// such row read `starter sandbox (deleted)` and could not be told apart.
func TestSandboxChargeLabel(t *testing.T) {
	for _, tc := range []struct{ plan, image, want string }{
		{"starter", "docker.io/library/alpine:3@sha256:28bd5fe8b56d1bd048e5babf5b10710ebe0bae67db86916198a6eec434943f8b", "starter · alpine:3"},
		{"starter", "ghcr.io/bex-co/bex-agent-sandbox:v2", "starter · ghcr.io/bex-co/bex-agent-sandbox:v2"},
		// w22/m447: the default image reads by its tag, not by the package
		// that hosts it, and keeps a commit so rebuilds stay apart.
		{"1c-2g", "ghcr.io/bex-co/bex-operator:sandbox-base-ddcfca92d9b807614df7f5cf98bb00695b13f71d@sha256:014b703a2024f9bc99b8f0fc81cb68393e112444bc7c251dc7abc9433bb021cc", "1c-2g · sandbox-base-ddcfca92d9b8"},
		{"1c-2g", "ghcr.io/bex-co/bex-operator:16.15-postgres-abc", "1c-2g · ghcr.io/bex-co/bex-operator:16.15-postgres-abc"},
		{"pro", "docker.io/someone/tool:1", "pro · someone/tool:1"},
		{"", "alpine:3", "alpine:3"},
		{"starter", "", ""},
	} {
		if got := sandboxChargeLabel(tc.plan, tc.image); got != tc.want {
			t.Errorf("sandboxChargeLabel(%q, %q) = %q, want %q", tc.plan, tc.image, got, tc.want)
		}
	}
	if sandboxChargeLabel("starter", "alpine:3") == sandboxChargeLabel("starter", "alpine:3.20") {
		t.Error("two images share a label")
	}
}

func TestMeterLabelRetainsPlanAndImageAtCreate(t *testing.T) {
	fake := &fakeMeterStore{}
	m := &Meter{Store: fake, Now: time.Now}
	raw := osSandbox{ID: "os-1", Metadata: map[string]string{
		metadataWorkspace: "tea-a", metadataPlan: "starter", metadataRegime: metadataSandboxRegime,
		metadataComputeWeight: "553",
	}}
	raw.Status.State = "Running"
	raw.Image.URI = "docker.io/library/alpine:3@sha256:28bd5fe8"
	m.Label(context.Background(), raw)
	if got := fake.labels["tea-a/os-1"]; got != "starter · alpine:3" {
		t.Fatalf("retained label = %q (all: %v)", got, fake.labels)
	}

	// No image in hand: nothing is written rather than a label that misleads.
	fake.labels = nil
	raw.Image.URI = ""
	m.Label(context.Background(), raw)
	if len(fake.labels) != 0 {
		t.Fatalf("labelled a sandbox with no image: %v", fake.labels)
	}
}

// The create path itself retains the label, keyed by the public id the meter's
// usage rows carry, before any agent session could name it (w1/112).
func TestCreateRetainsTheChargeLabel(t *testing.T) {
	svc := stubServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-1","status":{"state":"Creating"}}`))
	})
	fake := &fakeMeterStore{}
	svc.Meter = &Meter{Store: fake, Now: time.Now}
	sb, err := svc.Create(callerCtx(), CreateRequest{Template: "node", Plan: PlanStandard})
	if err != nil {
		t.Fatal(err)
	}
	if got := fake.labels["tea-a/"+sb.ID]; got != "standard · node:20" {
		t.Fatalf("retained label for %s = %q (all: %v)", sb.ID, got, fake.labels)
	}
}
