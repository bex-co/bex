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
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
	"k8s.io/apimachinery/pkg/api/resource"
)

const (
	// MeterInterval bounds the phase-transition attribution error. Lifecycle
	// API calls also record immediately; polling catches upstream timeout/idle
	// transitions and sandboxes changed outside bex-api.
	MeterInterval = 30 * time.Second

	// AgentCore's public CPU/memory reference prices from ADR047 D6. A sandbox
	// shape is folded into milli-vCPU equivalents using this price ratio, so a
	// single additive meter preserves both resource dimensions.
	agentCoreCPUPerHour    = 0.0895
	agentCoreMemoryPerHour = 0.00945
)

// MeterStore is the durable cursor slice used by the sandbox meter. PGStore
// implements it; tests use a small fake.
type MeterStore interface {
	ListSandboxTenantKeys(context.Context) ([]store.SandboxTenantKey, error)
	ObserveSandboxMeter(context.Context, store.SandboxMeterObservation) error
	TerminateMissingSandboxMeters(context.Context, string, []string, time.Time) error
	EndKeylessSandboxes(ctx context.Context, now time.Time) (int, error)
	RecordResourceDisplayNames(context.Context, string, []store.ResourceDisplayName) error
	ClaimUnsizedSandboxStorage(ctx context.Context, now time.Time, limit int) ([]store.SandboxStorageObject, error)
	SetSandboxStorageBytes(ctx context.Context, workspaceID, objectID string, startedAt time.Time, bytes int64) error
	AccrueSandboxStorage(ctx context.Context, now time.Time, limit int) (int, error)
	SandboxStorageStats(ctx context.Context, now time.Time) (store.SandboxStorageStats, error)
	ListReapableSandboxStorage(context.Context, int) ([]store.SandboxStorageObject, error)
	MarkSandboxStorageReaped(ctx context.Context, workspaceID, objectID string, startedAt time.Time) error
	PruneSandboxStorage(ctx context.Context, now time.Time, limit int) (int64, error)
	ClaimSandboxCPUWindows(ctx context.Context, now, readyBefore time.Time, limit int) ([]store.SandboxCPUWindow, error)
	AccrueSandboxCPUWindow(ctx context.Context, w store.SandboxCPUWindow, cpuSeconds float64) (bool, error)
	DeferSandboxCPUWindow(ctx context.Context, w store.SandboxCPUWindow, now time.Time) error
	SandboxCPUStats(context.Context) (store.SandboxCPUStats, error)
	PruneSandboxIntervals(ctx context.Context, now time.Time, limit int) (int64, error)
}

// Meter observes OpenSandbox's authoritative lifecycle state and advances the
// per-sandbox usage cursor. It is shared by request-path lifecycle observations
// and the background tenant-scoped poller.
type Meter struct {
	Client   *Client
	Store    MeterStore
	Interval time.Duration
	Now      func() time.Time
	// Sizer reads a retained image's stored size for the storage meter. Nil
	// turns sizing off: suspended sandboxes are recorded but never sized, so
	// nothing is billed for storage until it is configured (the feature is off,
	// not wrong); StorageMetrics' unsized gauge says so.
	Sizer SnapshotSizer
	// Reaper deletes the images of sandboxes that are gone (terminated, or
	// expired at pause + 30 days) from the registry, which keeps a repository's
	// five newest tags forever (ADR104 D11). Nil leaves them: the meter has
	// stopped charging for them either way, and the reap_pending gauge says how
	// many wait.
	Reaper ImageReaper
	// StorageMetrics, when set, reports the storage meter's health.
	StorageMetrics *StorageMetrics
	// CPU reads the CPU a sandbox's pod used, for the used-CPU meter
	// (cpu_meter.go). Nil turns the meter off: running intervals are recorded
	// and never read, so nothing is billed for CPU until it is configured.
	CPU CPUReader
	// CPUMetrics, when set, reports the used-CPU meter's health.
	CPUMetrics *CPUMetrics
}

const (
	// Each poll round bounds its registry reads, deletes, accrual transactions
	// and prunes; the rest wait for the next round.
	storageSizeBatch   = 20
	storageAccrueBatch = 500
	storageReapBatch   = 20
	storagePruneBatch  = 200

	// storageRegistryBudget bounds the time one round may spend on registry
	// calls, and storageRegistryFailures how many consecutive failures end it
	// early: a hung registry must not hold up the next poll of every workspace.
	storageRegistryBudget   = 20 * time.Second
	storageRegistryFailures = 3
)

func (m *Meter) now() time.Time {
	if m != nil && m.Now != nil {
		return m.Now().UTC()
	}
	return time.Now().UTC()
}

// computeWeightMilli returns the number of milli-vCPU-equivalent seconds
// accrued by one wall-clock running second. CPU is native millicores; memory
// GiB is converted at memory-price / CPU-price. The checked-in default
// 500m/512Mi shape therefore weighs 553 (500 + round(52.793)).
func computeWeightMilli(cpu, memory string) (int64, error) {
	cpuQ, err := resource.ParseQuantity(cpu)
	if err != nil || cpuQ.MilliValue() <= 0 {
		return 0, fmt.Errorf("invalid sandbox template CPU %q", cpu)
	}
	memQ, err := resource.ParseQuantity(memory)
	if err != nil || memQ.Value() <= 0 {
		return 0, fmt.Errorf("invalid sandbox template memory %q", memory)
	}
	memoryGiB := float64(memQ.Value()) / float64(int64(1)<<30)
	weight := float64(cpuQ.MilliValue()) + memoryGiB*(agentCoreMemoryPerHour/agentCoreCPUPerHour)*1000
	if weight > math.MaxInt32 {
		return 0, fmt.Errorf("sandbox template resource weight is too large")
	}
	return int64(math.Round(weight)), nil
}

// requestFor derives a conservative resource REQUEST (a quarter of the limit,
// with floors) so sandbox pods overcommit the node. Sandbox compute is bursty
// and mostly idle — a session spends most of its life waiting on the model — so
// scheduling on a full-size request (the agent template's 2 CPU / 4Gi) wastes
// the node: only ~2 pods fit even though actual use is a fraction of that
// ("Insufficient cpu/memory" scheduling failures at ~7% real load). Requesting a
// quarter lets several times as many pods schedule while each limit still caps a
// burst; CPU overcommit merely throttles, and memory stays conservative (a
// quarter, not a sliver) to bound OOM risk when several bursts coincide. An
// unparseable value falls through to the limit (previous behaviour).
func requestFor(cpu, memory string) (reqCPU, reqMem string) {
	reqCPU, reqMem = cpu, memory
	if q, err := resource.ParseQuantity(cpu); err == nil && q.MilliValue() > 0 {
		milli := q.MilliValue() / 4
		if milli < 50 {
			milli = 50
		}
		reqCPU = resource.NewMilliQuantity(milli, resource.DecimalSI).String()
	}
	if q, err := resource.ParseQuantity(memory); err == nil && q.Value() > 0 {
		bytes := q.Value() / 4
		if bytes < 128*1024*1024 {
			bytes = 128 * 1024 * 1024
		}
		reqMem = resource.NewQuantity(bytes, resource.BinarySI).String()
	}
	return reqCPU, reqMem
}

// ephemeralRequestFor requests a quarter of an ephemeral storage limit, as
// requestFor does for CPU and memory, never below the LimitRange's 1Gi default
// request and never above 2Gi; "" stays "" (the LimitRange default applies).
//
// The cap is for density. The scheduler adds every pod's request to a node's
// allocatable ephemeral storage, so a quarter of the base template's 40Gi
// limit is 10Gi and a ~300 GB sandbox node would hold about 28 sandboxes
// whatever their CPU and memory (a starter sandbox used to ask for 1Gi, 2 to
// 4 times that density). At 2Gi the disk allows about 140 and CPU and memory
// bind again. A small request with a large limit is intended: when a node comes
// under disk pressure the kubelet evicts the pods using more than their request
// first, so a sandbox that really writes tens of GiB goes first, and the limit
// still bounds each one.
func ephemeralRequestFor(limit string) string {
	q, err := resource.ParseQuantity(limit)
	if err != nil || q.Value() <= 0 {
		return ""
	}
	bytes := min(max(q.Value()/4, 1<<30), 2<<30)
	return resource.NewQuantity(bytes, resource.BinarySI).String()
}

// memoryMiBOf is an allocated memory quantity ("2Gi", "512Mi") in whole MiB,
// rounded up; 0 for an unparseable or non-positive one, which the memory meter
// skips instead of guessing.
func memoryMiBOf(memory string) int64 {
	q, err := resource.ParseQuantity(memory)
	if err != nil || q.Value() <= 0 {
		return 0
	}
	const mib = int64(1) << 20
	return (q.Value() + mib - 1) / mib
}

// sandboxMemoryMiB is the memory the sandbox was created with: the stamped
// value, else the size of its plan for a sandbox created before the stamp. A
// sandbox with neither (a template-sized sandbox that predates the stamp) is 0,
// not guessed.
func sandboxMemoryMiB(raw osSandbox) int64 {
	if n, err := strconv.ParseInt(raw.Metadata[metadataMemoryMiB], 10, 64); err == nil && n > 0 {
		return n
	}
	if size, ok := planResources[Plan(raw.Metadata[metadataPlan])]; ok {
		return memoryMiBOf(size.Memory)
	}
	return 0
}

func canonicalMeterPhase(state string) string {
	// Unknown states already map to errored.
	return string(mapOpenSandboxStatus(state))
}

func meterObservation(raw osSandbox, observedAt time.Time) (store.SandboxMeterObservation, bool) {
	if raw.ID == "" || raw.Metadata[metadataWorkspace] == "" || raw.Metadata[metadataRegime] != metadataSandboxRegime {
		return store.SandboxMeterObservation{}, false
	}
	weight, err := strconv.ParseInt(raw.Metadata[metadataComputeWeight], 10, 64)
	if err != nil || weight <= 0 {
		// Sandboxes created before this meter shipped have no trustworthy shape;
		// do not invent a charge. New creates always stamp the weight.
		return store.SandboxMeterObservation{}, false
	}
	return store.SandboxMeterObservation{
		WorkspaceID: raw.Metadata[metadataWorkspace],
		// The canonical (tenant-facing) id, so a usage row names the sandbox the
		// same way the API does. Agent-session sandboxes are unstamped, so their
		// rows keep the substrate id the `agent_sessions` display-name join uses.
		SandboxID:   canonicalID(raw),
		Phase:       canonicalMeterPhase(raw.Status.State),
		Tier:        raw.Metadata[metadataPlan],
		WeightMilli: weight,
		MemoryMiB:   sandboxMemoryMiB(raw),
		StorageRef:  storageRef(raw),
		PodName:     sandboxPodName(raw),
		// A Render sandbox is billed on use from sandboxUsage.billedFrom; an
		// agent session's from sandboxUsage.agentBilledFrom, keeping the
		// weighted meter until then with its used CPU and allocated memory
		// recorded unbilled beside it (w6/m566).
		UsageBilled: idleTracked(raw),
		ObservedAt:  observedAt.UTC(),
	}, true
}

// storageRef is where the registry holds a sandbox's suspend image, or "" for a
// sandbox the storage meter leaves out: an agent-session sandbox's cost is its
// session's (ADR047 D6), not a Render sandbox's storage line.
func storageRef(raw osSandbox) string {
	if !idleTracked(raw) {
		return ""
	}
	return raw.ID
}

// Observe records the phase a verb has just moved raw to, as of now. A phase
// OpenSandbox answered is ObserveRead's, and a create's is ObserveStart's.
// Metering failure is logged but never changes an already-successful
// OpenSandbox lifecycle operation into an API failure (which would invite a
// duplicate create or hide a successful stop).
func (m *Meter) Observe(ctx context.Context, raw osSandbox) {
	if m == nil || m.Store == nil {
		return
	}
	if obs, ok := meterObservation(raw, m.now()); ok {
		m.record(ctx, obs)
	}
}

// ObserveStart records raw, the row a create settles from, as of now. When the
// sandbox was sampled since it started, that stands instead: a suspend that
// finished since OpenSandbox answered the row would be undone, and the sandbox
// charged until the next poll (w6/535). Dated when it started, in the
// provider's whole seconds, the sample would charge time before that.
func (m *Meter) ObserveStart(ctx context.Context, raw osSandbox) {
	if m == nil || m.Store == nil {
		return
	}
	if obs, ok := meterObservation(raw, m.now()); ok {
		obs.Start = true
		m.record(ctx, obs)
	}
}

// ObserveRead records the phase OpenSandbox answered for raw when it was asked
// at asked (m.now() before the call). It reports whether a terminate ended the
// sandbox during its create, so that raw only waits to be removed
// (store.ErrSandboxCreateEnded).
func (m *Meter) ObserveRead(ctx context.Context, raw osSandbox, asked time.Time) (ended bool) {
	if m == nil || m.Store == nil {
		return false
	}
	obs, ok := m.readObservation(raw, asked)
	return ok && m.record(ctx, obs)
}

func (m *Meter) readObservation(raw osSandbox, asked time.Time) (store.SandboxMeterObservation, bool) {
	obs, ok := meterObservation(raw, readAt(raw, asked, m.now()))
	obs.Read = true
	if reached := raw.transitionAt(); reached != nil {
		obs.ReachedAt = *reached
	}
	return obs, ok
}

// readAt dates a phase OpenSandbox answered at now to a question asked at
// asked: as early as the answer can be from, so that a terminate, a suspend or
// a resume that finished between the two is the later sample and stands
// (w6/520). Dated now, the answer would reopen the meter of a sandbox that has
// ended and charge it until the next poll. A phase the sandbox reached in
// between is dated then, to the provider's second, so that a slow answer does
// not charge a sandbox for time before it ran.
func readAt(raw osSandbox, asked, now time.Time) time.Time {
	reached := raw.transitionAt()
	switch {
	case reached == nil || reached.Before(asked):
		return asked
	case reached.After(now):
		return now
	}
	return *reached
}

// record writes one sample, and reports what ObserveRead does.
func (m *Meter) record(ctx context.Context, obs store.SandboxMeterObservation) (ended bool) {
	err := m.Store.ObserveSandboxMeter(ctx, obs)
	if errors.Is(err, store.ErrSandboxCreateEnded) {
		return true
	}
	if err != nil {
		log.Printf("sandbox meter: observe workspace=%s sandbox=%s: %v", obs.WorkspaceID, obs.SandboxID, err)
	}
	return false
}

// Label retains a `plan · image` display name for a sandbox at create (w1/112).
// Charges outlive their sandboxes, and a sandbox outside any agent session had
// no other label, so fourteen charge rows all read `starter sandbox (deleted)`
// and a $78.61 one could not be told from $0.00 ones. The name goes into the
// same retained-name table usage already reads, so it survives reaping. Like
// Observe, a failure is logged and never fails the create.
func (m *Meter) Label(ctx context.Context, raw osSandbox) {
	if m == nil || m.Store == nil {
		return
	}
	obs, ok := meterObservation(raw, m.now())
	label := sandboxChargeLabel(obs.Tier, displayImageFor(raw))
	if !ok || label == "" {
		return
	}
	record := store.ResourceDisplayName{Kind: store.ResourceKindSandbox, ID: obs.SandboxID, Name: label}
	if err := m.Store.RecordResourceDisplayNames(ctx, obs.WorkspaceID, []store.ResourceDisplayName{record}); err != nil {
		log.Printf("sandbox meter: label workspace=%s sandbox=%s: %v", obs.WorkspaceID, obs.SandboxID, err)
	}
}

// defaultImageTag is how deploy/sandbox-base's image is tagged, by commit, in
// the public package bex's platform images share.
const defaultImageTag = "ghcr.io/bex-co/bex-operator:sandbox-base-"

// sandboxChargeLabel is `plan · image` with the image shortened to what a person
// reads: no digest, and no implicit Docker Hub prefix (`alpine:3`, not
// `docker.io/library/alpine:3@sha256:…`). The tag stays, so two sandboxes on
// different images never share a label. bex's own default image is its tag
// with the commit cut to 12 characters (`sandbox-base-ddcfca92d9b8`): the
// package that hosts it is named for the operator (w22/m447).
func sandboxChargeLabel(plan, image string) string {
	if at := strings.Index(image, "@"); at >= 0 {
		image = image[:at]
	}
	image = strings.TrimPrefix(strings.TrimPrefix(image, "docker.io/"), "library/")
	if commit, ok := strings.CutPrefix(image, defaultImageTag); ok && len(commit) == 40 {
		image = "sandbox-base-" + commit[:12]
	}
	switch {
	case image == "":
		return ""
	case plan == "":
		return image
	}
	return plan + " · " + image
}

// Run polls every workspace through its tenant key. A successful complete list
// both advances present sandboxes and terminates missing cursors; a failed list
// does neither, preventing an upstream outage from being mistaken for sleep.
func (m *Meter) Run(ctx context.Context) {
	if m == nil || m.Client == nil || m.Store == nil {
		return
	}
	interval := m.Interval
	if interval <= 0 {
		interval = MeterInterval
	}
	m.poll(ctx)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.poll(ctx)
		}
	}
}

func (m *Meter) poll(ctx context.Context) {
	keys, err := m.Store.ListSandboxTenantKeys(ctx)
	if err != nil {
		log.Printf("sandbox meter: list tenant keys: %v", err)
		return
	}
	for _, key := range keys {
		asked := m.now()
		raw, err := m.Client.List(ctx, key.APIKey)
		if err != nil {
			log.Printf("sandbox meter: list workspace=%s: %v", key.WorkspaceID, err)
			continue
		}
		seen := make([]string, 0, len(raw))
		for _, sb := range raw {
			obs, ok := m.readObservation(sb, asked)
			if !ok || obs.WorkspaceID != key.WorkspaceID {
				continue
			}
			seen = append(seen, obs.SandboxID)
			m.record(ctx, obs)
		}
		// A sandbox created since the list was asked for is missing from it, and
		// its own sample is later than asked.
		if err := m.Store.TerminateMissingSandboxMeters(ctx, key.WorkspaceID, seen, asked); err != nil {
			log.Printf("sandbox meter: close missing workspace=%s: %v", key.WorkspaceID, err)
		}
	}
	// Before the accrual, which would add the seconds after the deadline of a
	// sandbox no list above can end.
	ended, err := m.Store.EndKeylessSandboxes(ctx, m.now())
	if err != nil {
		log.Printf("sandbox meter: end sandboxes in workspaces without a tenant key: %v", err)
	}
	if ended > 0 {
		log.Printf("sandbox meter: ended %d sandboxes past their deadline in workspaces without a tenant key", ended)
	}
	m.settleStorage(ctx)
	m.settleCPU(ctx)
}

// settleStorage sizes the images the polls found retained, adds the seconds
// every sized object has been retained, and reports the meter's health. It runs
// after every poll round, so a registry outage delays a charge by the outage
// and loses nothing: the object keeps its start, and accrual covers it from
// there once it is sized.
func (m *Meter) settleStorage(ctx context.Context) {
	if m.Sizer != nil {
		m.sizeImages(ctx)
	}
	m.reapImages(ctx)
	if _, err := m.Store.AccrueSandboxStorage(ctx, m.now(), storageAccrueBatch); err != nil {
		log.Printf("sandbox meter: accrue storage: %v", err)
	}
	if _, err := m.Store.PruneSandboxStorage(ctx, m.now(), storagePruneBatch); err != nil {
		log.Printf("sandbox meter: prune storage: %v", err)
	}
	if stats, err := m.Store.SandboxStorageStats(ctx, m.now()); err != nil {
		log.Printf("sandbox meter: storage stats: %v", err)
	} else {
		m.StorageMetrics.set(stats)
	}
}

// sizeImages reads the size of the retained images the polls found. One failure
// is retried on a later round, and the rotation in the claim keeps it from
// holding the queue.
func (m *Meter) sizeImages(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, storageRegistryBudget)
	defer cancel()
	unsized, err := m.Store.ClaimUnsizedSandboxStorage(ctx, m.now(), storageSizeBatch)
	if err != nil {
		log.Printf("sandbox meter: claim unsized storage: %v", err)
		return
	}
	failed, consecutive := 0, 0
	var lastErr error
	for _, o := range unsized {
		if o.Ref == "" {
			continue
		}
		bytes, err := m.Sizer.SnapshotBytes(ctx, o.WorkspaceID, o.Ref, o.RanSince)
		if err == nil {
			err = m.Store.SetSandboxStorageBytes(ctx, o.WorkspaceID, o.ObjectID, o.StartedAt, bytes)
		}
		if err == nil {
			consecutive = 0
			continue
		}
		if errors.Is(err, errSnapshotNotReady) {
			consecutive = 0 // the registry answered: the save is still uploading
			continue
		}
		failed++
		consecutive++
		lastErr = err
		m.StorageMetrics.sizeFailed()
		if consecutive >= storageRegistryFailures {
			break
		}
	}
	if failed > 0 {
		log.Printf("sandbox meter: %d of %d retained images not sized, retried on a later poll (last: %v)", failed, len(unsized), lastErr)
	}
}

// reapImages deletes the registry images of sandboxes that are gone. One failure
// does not stop the others, and the object stays queued for the next poll.
func (m *Meter) reapImages(ctx context.Context) {
	if m.Reaper == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, storageRegistryBudget)
	defer cancel()
	gone, err := m.Store.ListReapableSandboxStorage(ctx, storageReapBatch)
	if err != nil {
		log.Printf("sandbox meter: list images to reap: %v", err)
		return
	}
	consecutive := 0
	for _, o := range gone {
		if err := m.Reaper.DeleteImages(ctx, o.WorkspaceID, o.Ref); err != nil {
			m.StorageMetrics.reapFailed()
			log.Printf("sandbox meter: reap image workspace=%s sandbox=%s: %v", o.WorkspaceID, o.ObjectID, err)
			if consecutive++; consecutive >= storageRegistryFailures {
				return
			}
			continue
		}
		consecutive = 0
		if err := m.Store.MarkSandboxStorageReaped(ctx, o.WorkspaceID, o.ObjectID, o.StartedAt); err != nil {
			log.Printf("sandbox meter: mark reaped workspace=%s sandbox=%s: %v", o.WorkspaceID, o.ObjectID, err)
		}
	}
}
