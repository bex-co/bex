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

// blueprint_test.go covers the /blueprints surface (w2/m15):
// validate (stateless) · list · sync — each verb over all three adapters.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/github"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// --- fake store ---

type fakeBlueprintStore struct {
	mu         sync.Mutex
	blueprints map[string]store.Blueprint // key: id
	syncs      map[string]store.BlueprintSync
	// planned carries a planned sync's plan-only fields (w2/m256).
	planned map[string]store.PlannedBlueprintSync
	// claims maps a workspace's claimed resource to its owning blueprint id
	// (w8/m40).
	claims map[fakeClaimKey]string
	// claimIDs is the datastore id each claim records (w33/m959).
	claimIDs map[fakeClaimKey]string
	// envGroupClaims maps tenant|blueprint id to its env group claims,
	// declared name → group id (w8/382).
	envGroupClaims map[string]map[string]string
	// ownersReads and ownerLookups count the workspace-wide and the
	// per-resource claim reads (w5/114).
	ownersReads, ownerLookups int
	// updateBlueprintCalls counts UpdateBlueprint store writes (w34-routine/049).
	updateBlueprintCalls int
	// autoSyncIntents keys are delivery_digest|blueprint_id (w8/m38).
	autoSyncIntents map[string]store.BlueprintAutoSyncIntent
	// unfinishedAutoSyncs counts each intent's attempts that began and have
	// not ended.
	unfinishedAutoSyncs map[string]int
	// enqueueIntentErr, when set, fails EnqueueBlueprintAutoSyncIntent.
	enqueueIntentErr error
	// gotSyncLimit records the limit ListBlueprintSyncs was called with, so the
	// service's clamp is asserted where it is applied rather than re-derived.
	gotSyncLimit int
	// lastSyncUpdate records the most recent terminal sync write, so tests can
	// assert what error (if any) a sync run persisted.
	lastSyncUpdate store.BlueprintSync
	// syncsToReturn, when set, is what ListBlueprintSyncs returns — the wire
	// round-trip tests need a canned row rather than a live-recorded one.
	syncsToReturn []store.BlueprintSync
	// gotSyncCursor is the cursor ListBlueprintSyncs was last called with.
	gotSyncCursor string
	// insertedSyncs records every InsertBlueprintSync call in order, so tests
	// can assert a run was (or was not) recorded and with what provenance.
	insertedSyncs []store.BlueprintSync
	// insertSyncErr / updateSyncErr, when set, fail the matching sync write —
	// the store-outage cases (w8/m36 t004, w8/m37 t002 admission/completion).
	insertSyncErr error
	updateSyncErr error
	// plannedCreates counts CreatePlannedBlueprint calls, for ids and suffixes
	// that stay distinct after an undone create.
	plannedCreates int
	// createRetryErr makes the create-retry lookup fail, for the test that an
	// unreadable blueprint table refuses the create instead of reading as "a
	// new Blueprint" (w4/m125's fail-closed rule, kept by w8/m153).
	createRetryErr error
}

func newFakeBlueprintStore(bs ...store.Blueprint) *fakeBlueprintStore {
	f := &fakeBlueprintStore{
		blueprints: make(map[string]store.Blueprint),
		syncs:      make(map[string]store.BlueprintSync),
		claims:     make(map[fakeClaimKey]string),
	}
	for _, b := range bs {
		// A row that reads as in sync has had its file applied.
		if b.FirstAppliedAt == nil && (b.Status == store.BlueprintStatusInSync || b.Status == "active") {
			b.FirstAppliedAt = &time.Time{}
		}
		f.blueprints[b.ID] = b
	}
	return f
}

// recorded is the Blueprints a refused apply must leave as they were: their
// settings, statuses and stored files, without the generation, which counts
// refused syncs too.
func (f *fakeBlueprintStore) recorded() map[string]store.Blueprint {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := maps.Clone(f.blueprints)
	for id, b := range out {
		b.ExecutionGeneration = 0
		out[id] = b
	}
	return out
}

// pushTriggeredSync syncs one Blueprint the way a push does: no caller
// identity, the acting tenant taken from the Blueprint's own row (w1/m69), as
// BlueprintAutoSyncWorker.process builds it. A Blueprint is named by its id:
// several may track one repo and branch (w8/m153).
func pushTriggeredSync(ctx context.Context, s *Service, tenantID, blueprintID string) {
	b, err := s.Blueprints.GetBlueprint(ctx, blueprintID, tenantID)
	if err != nil || !b.AutoSync {
		return
	}
	ctx = core.WithBlueprintSync(core.WithActingTenant(ctx, b.TenantID))
	_, _ = s.runSync(ctx, b, "", "", nil, nil)
}

// fakeBusy is the fake's lost-execution signal, errors.Is-compatible with the
// store sentinel the service maps to BLUEPRINT_SYNC_BUSY.
func fakeBusy() error { return store.ErrBlueprintSyncBusy }

// The fake mirrors the store's registration contract (w8/m37 t005, w8/m153):
// the oldest live Blueprint of the source that manages unsuffixed resources
// refreshes its manifest only — settings and status survive — and a source
// whose unsuffixed Blueprint was deleted is not registered again.
func (f *fakeBlueprintStore) UpsertBlueprint(_ context.Context, b store.Blueprint) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var target *store.Blueprint
	deleted := false
	for _, existing := range f.blueprints {
		if existing.TenantID != b.TenantID || existing.Repo != b.Repo || existing.Branch != b.Branch || existing.ResourceSuffix != "" {
			continue
		}
		if existing.Status == "disconnected" {
			deleted = true
			continue
		}
		if target == nil || existing.CreatedAt.Before(target.CreatedAt) ||
			(existing.CreatedAt.Equal(target.CreatedAt) && existing.ID < target.ID) {
			e := existing
			target = &e
		}
	}
	now := time.Now().UTC()
	if target != nil {
		target.Manifest = b.Manifest
		if target.FirstAppliedAt == nil && target.Status != store.BlueprintStatusCreated {
			target.FirstAppliedAt = &now
		}
		f.blueprints[target.ID] = *target
		return *target, nil
	}
	if deleted {
		return store.Blueprint{}, fmt.Errorf("blueprint: %w", store.ErrNotFound)
	}
	if b.ID == "" {
		b.ID = fmt.Sprintf("blp-fake-%d", len(f.blueprints))
	}
	b.FirstAppliedAt = &now
	f.blueprints[b.ID] = b
	return b, nil
}

func (f *fakeBlueprintStore) GetBlueprint(_ context.Context, id, tenantID string) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.blueprints[id]
	if !ok || b.TenantID != tenantID || b.Status == "disconnected" {
		return store.Blueprint{}, fmt.Errorf("blueprint: %w", store.ErrNotFound)
	}
	return b, nil
}

func (f *fakeBlueprintStore) BlueprintWorkspace(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.blueprints[id]
	if !ok || b.Status == "disconnected" {
		return "", fmt.Errorf("blueprint: %w", store.ErrNotFound)
	}
	return b.TenantID, nil
}

func (f *fakeBlueprintStore) BlueprintCreateRetry(_ context.Context, tenantID, repo, branch, path, mode string) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createRetryErr != nil {
		return store.Blueprint{}, f.createRetryErr
	}
	if b, ok := f.createRetryLocked(tenantID, repo, branch, path, mode); ok {
		return b, nil
	}
	return store.Blueprint{}, fmt.Errorf("blueprint: %w", store.ErrNotFound)
}

// createRetryLocked mirrors the store's blueprintCreateRetryWhere: the newest
// live Blueprint of this file and mode that is applying or failed and that no
// run has brought in sync.
func (f *fakeBlueprintStore) createRetryLocked(tenantID, repo, branch, path, mode string) (store.Blueprint, bool) {
	if mode == "" {
		mode = store.BlueprintExistingAdopt
	}
	var best store.Blueprint
	found := false
	for _, b := range f.blueprints {
		existing := b.ExistingResources
		if existing == "" {
			existing = store.BlueprintExistingAdopt
		}
		if b.TenantID != tenantID || b.Repo != repo || b.Branch != branch || b.Path != path || existing != mode {
			continue
		}
		switch b.Status {
		case store.BlueprintStatusSyncing, store.BlueprintStatusError, store.BlueprintStatusPaused:
		default:
			continue
		}
		// A successful run, or any planned one (Render's create), rules it out.
		settled := false
		for id, run := range f.syncs {
			_, planned := f.planned[id]
			settled = settled || (run.BlueprintID == b.ID && (run.State == store.BlueprintSyncStateSuccess || planned))
		}
		if settled {
			continue
		}
		if !found || b.CreatedAt.After(best.CreatedAt) || (b.CreatedAt.Equal(best.CreatedAt) && b.ID > best.ID) {
			best, found = b, true
		}
	}
	return best, found
}

func (f *fakeBlueprintStore) ListBlueprints(_ context.Context, tenantID string) ([]store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Blueprint
	for _, b := range f.blueprints {
		if b.TenantID == tenantID && b.Status != "disconnected" {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeBlueprintStore) ListAutoSyncBlueprints(_ context.Context, branch, tenantScope string) ([]store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Blueprint
	for _, b := range f.blueprints {
		if !b.AutoSync || b.Status == "disconnected" || b.Branch != branch {
			continue
		}
		if tenantScope != "" && b.TenantID != tenantScope {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

func (f *fakeBlueprintStore) EnqueueBlueprintAutoSyncIntent(_ context.Context, intent store.BlueprintAutoSyncIntent) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.enqueueIntentErr != nil {
		return false, f.enqueueIntentErr
	}
	if f.autoSyncIntents == nil {
		f.autoSyncIntents = map[string]store.BlueprintAutoSyncIntent{}
	}
	key := intent.DeliveryDigest + "|" + intent.BlueprintID
	if _, ok := f.autoSyncIntents[key]; ok {
		return false, nil
	}
	if intent.ID == "" {
		intent.ID = fmt.Sprintf("asi-fake-%d", len(f.autoSyncIntents)+1)
	}
	if intent.State == "" {
		intent.State = store.BlueprintAutoSyncIntentPending
	}
	intent.CreatedAt = time.Now().UTC()
	f.autoSyncIntents[key] = intent
	return true, nil
}

func (f *fakeBlueprintStore) ClaimBlueprintAutoSyncIntents(_ context.Context, limit int, lease time.Duration) ([]store.BlueprintAutoSyncIntent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if limit <= 0 {
		limit = 50
	}
	if lease <= 0 {
		lease = 5 * time.Minute
	}
	now := time.Now().UTC()
	staleBefore := now.Add(-lease)
	blocked := map[string]bool{}
	dueByBlueprint := map[string]string{}
	oldestByBlueprint := map[string]time.Time{}
	for key, intent := range f.autoSyncIntents {
		if _, ok := f.blueprints[intent.BlueprintID]; !ok {
			continue
		}
		switch intent.State {
		case store.BlueprintAutoSyncIntentPending:
		case store.BlueprintAutoSyncIntentClaimed:
			if intent.ClaimedAt != nil && !intent.ClaimedAt.Before(staleBefore) {
				blocked[intent.BlueprintID] = true
				continue
			}
		default:
			continue
		}
		if oldest, ok := oldestByBlueprint[intent.BlueprintID]; !ok || intent.CreatedAt.Before(oldest) {
			oldestByBlueprint[intent.BlueprintID] = intent.CreatedAt
		}
		previousKey, exists := dueByBlueprint[intent.BlueprintID]
		previous := f.autoSyncIntents[previousKey]
		if !exists || (intent.State == store.BlueprintAutoSyncIntentClaimed && previous.State != intent.State) ||
			(intent.State == previous.State && (intent.CreatedAt.Before(previous.CreatedAt) || (intent.CreatedAt.Equal(previous.CreatedAt) && intent.ID < previous.ID))) {
			dueByBlueprint[intent.BlueprintID] = key
		}
	}
	var due []string
	for blueprintID, key := range dueByBlueprint {
		if !blocked[blueprintID] {
			due = append(due, key)
		}
	}
	sort.Slice(due, func(i, j int) bool {
		a, b := f.autoSyncIntents[due[i]], f.autoSyncIntents[due[j]]
		at, bt := oldestByBlueprint[a.BlueprintID], oldestByBlueprint[b.BlueprintID]
		if at.Equal(bt) {
			return a.BlueprintID < b.BlueprintID
		}
		return at.Before(bt)
	})
	var out []store.BlueprintAutoSyncIntent
	for _, key := range due {
		intent := f.autoSyncIntents[key]
		if blocked[intent.BlueprintID] {
			continue
		}
		intent.State = store.BlueprintAutoSyncIntentClaimed
		intent.ClaimedAt = &now
		intent.ClaimGeneration++
		f.autoSyncIntents[key] = intent
		f.retireAutoSyncRunLocked(intent.BlueprintID, now)
		blocked[intent.BlueprintID] = true
		out = append(out, intent)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeBlueprintStore) retireAutoSyncRunLocked(blueprintID string, now time.Time) {
	b := f.blueprints[blueprintID]
	run, ok := f.syncs[b.ActiveRunID]
	if !ok || run.AutoIntentID == "" || f.assertAutoSyncIntentLocked(run.AutoIntentID, run.AutoClaimGeneration) == nil {
		return
	}
	if run.State == store.BlueprintSyncStateRunning {
		msg := store.BlueprintAutoSyncReclaimedReason
		run.State = store.BlueprintSyncStateError
		run.CompletedAt, run.ErrorMessage = &now, &msg
		f.syncs[run.ID] = run
	}
	b.ExecutionGeneration++
	b.ActiveRunID = ""
	if b.Status == store.BlueprintStatusSyncing {
		b.Status = fakeProjectStatus(store.BlueprintSyncStateError, b.AutoSync)
	}
	f.blueprints[b.ID] = b
}

func (f *fakeBlueprintStore) AssertBlueprintAutoSyncIntent(_ context.Context, id string, claimGeneration int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.assertAutoSyncIntentLocked(id, claimGeneration)
}

func (f *fakeBlueprintStore) assertAutoSyncIntentLocked(id string, claimGeneration int64) error {
	intent, ok := f.autoSyncIntentLocked(id)
	if ok && intent.State == store.BlueprintAutoSyncIntentClaimed && intent.ClaimGeneration == claimGeneration {
		return nil
	}
	return fakeBusy()
}

func (f *fakeBlueprintStore) autoSyncIntentLocked(id string) (store.BlueprintAutoSyncIntent, bool) {
	for _, intent := range f.autoSyncIntents {
		if intent.ID == id {
			return intent, true
		}
	}
	return store.BlueprintAutoSyncIntent{}, false
}

func (f *fakeBlueprintStore) BeginBlueprintAutoSyncAttempt(_ context.Context, id string, claimGeneration int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.assertAutoSyncIntentLocked(id, claimGeneration); err != nil {
		return err
	}
	if f.unfinishedAutoSyncs == nil {
		f.unfinishedAutoSyncs = map[string]int{}
	}
	f.unfinishedAutoSyncs[id]++
	return nil
}

func (f *fakeBlueprintStore) EndBlueprintAutoSyncAttempt(_ context.Context, id string, claimGeneration int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.assertAutoSyncIntentLocked(id, claimGeneration); err != nil {
		return err
	}
	f.unfinishedAutoSyncs[id] = 0
	return nil
}

func (f *fakeBlueprintStore) CompleteBlueprintAutoSyncIntent(_ context.Context, id string, claimGeneration int64, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.assertAutoSyncIntentLocked(id, claimGeneration); err != nil {
		return err
	}
	for k, intent := range f.autoSyncIntents {
		if intent.ID == id {
			now := time.Now().UTC()
			intent.State = store.BlueprintAutoSyncIntentCompleted
			intent.CompletedAt = &now
			intent.ErrorMessage = nil
			if reason != "" {
				intent.ErrorMessage = &reason
			}
			f.autoSyncIntents[k] = intent
			return nil
		}
	}
	return store.ErrNotFound
}

func (f *fakeBlueprintStore) FailBlueprintAutoSyncIntent(_ context.Context, id string, claimGeneration int64, errMsg string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.assertAutoSyncIntentLocked(id, claimGeneration); err != nil {
		return err
	}
	for k, intent := range f.autoSyncIntents {
		if intent.ID == id {
			now := time.Now().UTC()
			intent.State = store.BlueprintAutoSyncIntentFailed
			intent.CompletedAt = &now
			intent.ErrorMessage = &errMsg
			f.autoSyncIntents[k] = intent
			return nil
		}
	}
	return store.ErrNotFound
}

func (f *fakeBlueprintStore) UpdateBlueprint(_ context.Context, id, tenantID string, name *string, autoSync *bool, bpPath, branch *string, status *string, lastSyncAt *time.Time) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateBlueprintCalls++
	b, ok := f.blueprints[id]
	if !ok || b.TenantID != tenantID || b.Status == "disconnected" {
		return store.Blueprint{}, fmt.Errorf("blueprint: %w", store.ErrNotFound)
	}
	if name != nil {
		b.Name = *name
	}
	if autoSync != nil {
		b.AutoSync = *autoSync
	}
	if bpPath != nil {
		b.Path = *bpPath
	}
	if branch != nil {
		b.Branch = *branch
	}
	if status != nil {
		b.Status = *status
	}
	if lastSyncAt != nil {
		b.LastSyncAt = lastSyncAt
	}
	f.blueprints[id] = b
	return b, nil
}

func (f *fakeBlueprintStore) DisconnectBlueprint(_ context.Context, id, tenantID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.blueprints[id]
	if !ok || b.TenantID != tenantID || b.Status == "disconnected" {
		return fmt.Errorf("blueprint: %w", store.ErrNotFound)
	}
	// A fresh active claim fences the disconnect (w8/m37 t003); a stale one is
	// settled inline, bounding the busy window after process loss.
	if b.ActiveRunID != "" {
		if run, ok := f.syncs[b.ActiveRunID]; ok && run.State == store.BlueprintSyncStateRunning &&
			time.Since(run.StartedAt) < store.BlueprintRunRecoveryBound {
			return fakeBusy()
		}
		if run, ok := f.syncs[b.ActiveRunID]; ok && run.State == store.BlueprintSyncStateRunning {
			msg := store.BlueprintRunInterruptedReason
			now := time.Now().UTC()
			run.State = store.BlueprintSyncStateError
			run.CompletedAt = &now
			run.ErrorMessage = &msg
			f.syncs[b.ActiveRunID] = run
		}
	}
	b.Status = "disconnected"
	b.AutoSync = false
	b.ExecutionGeneration++
	b.ActiveRunID = ""
	f.blueprints[id] = b
	return nil
}

func (f *fakeBlueprintStore) InsertBlueprintSync(_ context.Context, run store.BlueprintSync) (store.BlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.insertSyncErr != nil {
		return store.BlueprintSync{}, f.insertSyncErr
	}
	if run.ID == "" {
		run.ID = fmt.Sprintf("bsr-fake-%d", len(f.insertedSyncs))
	}
	f.insertedSyncs = append(f.insertedSyncs, run)
	f.syncs[run.ID] = run
	return run, nil
}

func (f *fakeBlueprintStore) UpdateBlueprintSync(_ context.Context, id, state string, completedAt *time.Time, errMsg *string) (store.BlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updateSyncErr != nil {
		return store.BlueprintSync{}, f.updateSyncErr
	}
	out := store.BlueprintSync{ID: id, State: state, CompletedAt: completedAt, ErrorMessage: errMsg}
	f.lastSyncUpdate = out
	return out, nil
}

func (f *fakeBlueprintStore) ListBlueprintSyncs(_ context.Context, blueprintID, cursor string, limit int) ([]store.BlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = blueprintID
	f.gotSyncLimit, f.gotSyncCursor = limit, cursor
	// As the PG store, a plan waiting for approval is not listed (w32/077).
	var out []store.BlueprintSync
	for _, run := range f.syncsToReturn {
		if run.State != store.BlueprintSyncStateCreated {
			out = append(out, run)
		}
	}
	return out, nil
}

// --- lifecycle fencing (w8/m37): in-memory mirror of the store's conditional
// semantics, so unit tests exercise the same claim/generation rules. ---

func (f *fakeBlueprintStore) AdmitBlueprintSyncRun(_ context.Context, blueprintID, tenantID string, run store.BlueprintSync) (store.Blueprint, store.BlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.admitBlueprintSyncRunLocked(blueprintID, tenantID, run)
}

func (f *fakeBlueprintStore) AdmitBlueprintAutoSyncRun(_ context.Context, intent store.BlueprintAutoSyncIntent, expectedSource store.Blueprint, run store.BlueprintSync) (store.Blueprint, store.BlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.assertAutoSyncIntentLocked(intent.ID, intent.ClaimGeneration); err != nil {
		return store.Blueprint{}, store.BlueprintSync{}, err
	}
	b, ok := f.blueprints[intent.BlueprintID]
	if !ok || b.ID != expectedSource.ID || b.TenantID != intent.TenantID || b.TenantID != expectedSource.TenantID ||
		!b.AutoSync || b.Status == "disconnected" || b.Repo != expectedSource.Repo || b.Branch != expectedSource.Branch || b.Path != expectedSource.Path || intent.Path != b.Path {
		return store.Blueprint{}, store.BlueprintSync{}, fakeBusy()
	}
	accepted, ok := f.autoSyncIntentLocked(intent.ID)
	if !ok || accepted.BlueprintID != b.ID || accepted.TenantID != b.TenantID || accepted.Path != b.Path {
		return store.Blueprint{}, store.BlueprintSync{}, fakeBusy()
	}
	f.retireAutoSyncRunLocked(b.ID, time.Now().UTC())
	run.AutoIntentID = intent.ID
	run.AutoClaimGeneration = intent.ClaimGeneration
	run.AutoSourceRepo, run.AutoSourceBranch, run.AutoSourcePath = b.Repo, b.Branch, b.Path
	return f.admitBlueprintSyncRunLocked(intent.BlueprintID, intent.TenantID, run)
}

func (f *fakeBlueprintStore) admitBlueprintSyncRunLocked(blueprintID, tenantID string, run store.BlueprintSync) (store.Blueprint, store.BlueprintSync, error) {
	if f.insertSyncErr != nil {
		return store.Blueprint{}, store.BlueprintSync{}, f.insertSyncErr
	}
	b, ok := f.blueprints[blueprintID]
	if !ok || b.TenantID != tenantID || b.Status == "disconnected" || b.ActiveRunID != "" {
		return store.Blueprint{}, store.BlueprintSync{}, fakeBusy()
	}
	if run.ID == "" {
		run.ID = fmt.Sprintf("bsr-fake-%d", len(f.insertedSyncs))
	}
	b.ExecutionGeneration++
	b.ActiveRunID = run.ID
	// An approved plan's row becomes the run and keeps its created_at, as in
	// the PG store, and approving it clears the no-changes stamp (w32/073).
	if planned, ok := f.syncs[run.ID]; ok {
		run.CreatedAt = planned.CreatedAt
		if _, isPlan := f.planned[run.ID]; isPlan && planned.State == store.BlueprintSyncStateCreated {
			b.NoChangesPlannedAt = nil
		}
	}
	f.blueprints[blueprintID] = b
	run.BlueprintID = b.ID
	run.ExecutionGeneration = b.ExecutionGeneration
	f.syncs[run.ID] = run
	f.insertedSyncs = append(f.insertedSyncs, run)
	return b, run, nil
}

func (f *fakeBlueprintStore) SetBlueprintSyncNote(_ context.Context, runID, note string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	run, ok := f.syncs[runID]
	if !ok {
		return store.ErrNotFound
	}
	run.Note = note
	f.syncs[runID] = run
	for i := range f.insertedSyncs {
		if f.insertedSyncs[i].ID == runID {
			f.insertedSyncs[i].Note = note
		}
	}
	return nil
}

// AdmitBlueprintCreate mirrors the store (w8/m153): a new row, or the retry of
// the row BlueprintCreateRetry named; anything else is busy.
func (f *fakeBlueprintStore) AdmitBlueprintCreate(_ context.Context, b store.Blueprint, run store.BlueprintSync, retryOf string) (store.Blueprint, store.BlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.insertSyncErr != nil {
		return store.Blueprint{}, store.BlueprintSync{}, f.insertSyncErr
	}
	if run.ID == "" {
		run.ID = fmt.Sprintf("bsr-fake-%d", len(f.insertedSyncs))
	}
	if b.ExistingResources == "" {
		b.ExistingResources = store.BlueprintExistingAdopt
	}
	target, _ := f.createRetryLocked(b.TenantID, b.Repo, b.Branch, b.Path, b.ExistingResources)
	if target.ID != retryOf {
		return store.Blueprint{}, store.BlueprintSync{}, fakeBusy()
	}
	if retryOf != "" {
		if target.ActiveRunID != "" {
			return store.Blueprint{}, store.BlueprintSync{}, fakeBusy()
		}
		// A retry writes what a sync writes; name and auto-sync are the row's.
		target.Manifest = b.Manifest
		target.Status = store.BlueprintStatusSyncing
		target.ExecutionGeneration++
		target.ActiveRunID = run.ID
		b = target
	} else {
		if b.ID == "" {
			b.ID = fmt.Sprintf("blp-fake-%d", len(f.blueprints))
		}
		if b.CreatedAt.IsZero() {
			b.CreatedAt = time.Now().UTC()
		}
		b.Status = store.BlueprintStatusSyncing
		b.ExecutionGeneration = 1
		b.ActiveRunID = run.ID
	}
	f.blueprints[b.ID] = b
	run.BlueprintID = b.ID
	run.ExecutionGeneration = b.ExecutionGeneration
	f.syncs[run.ID] = run
	f.insertedSyncs = append(f.insertedSyncs, run)
	return b, run, nil
}

func (f *fakeBlueprintStore) StageBlueprintManifest(_ context.Context, id, tenantID string, generation int64, runID, manifest string) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.blueprints[id]
	if !ok || b.TenantID != tenantID || b.ExecutionGeneration != generation || b.ActiveRunID != runID {
		return store.Blueprint{}, fakeBusy()
	}
	if err := f.assertAutoSyncRunLocked(b, f.syncs[runID]); err != nil {
		return store.Blueprint{}, err
	}
	b.Manifest = manifest
	b.Status = store.BlueprintStatusSyncing
	f.blueprints[id] = b
	return b, nil
}

func (f *fakeBlueprintStore) AssertBlueprintExecution(_ context.Context, id, tenantID string, generation int64, runID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.blueprints[id]
	if !ok || b.TenantID != tenantID || b.ExecutionGeneration != generation || b.ActiveRunID != runID || b.Status == "disconnected" {
		return fakeBusy()
	}
	return f.assertAutoSyncRunLocked(b, f.syncs[runID])
}

func (f *fakeBlueprintStore) assertAutoSyncRunLocked(b store.Blueprint, run store.BlueprintSync) error {
	if run.AutoIntentID == "" {
		return nil
	}
	if err := f.assertAutoSyncIntentLocked(run.AutoIntentID, run.AutoClaimGeneration); err != nil {
		return err
	}
	intent, ok := f.autoSyncIntentLocked(run.AutoIntentID)
	if !ok || intent.BlueprintID != b.ID || intent.TenantID != b.TenantID || !b.AutoSync || b.Status == "disconnected" ||
		b.Repo != run.AutoSourceRepo || b.Branch != run.AutoSourceBranch || b.Path != run.AutoSourcePath {
		return fakeBusy()
	}
	return nil
}

// fakeProjectStatus mirrors CompleteBlueprintSync's projection from the
// current row: success lands in_sync unless auto-sync is off (paused);
// failure lands error unless auto-sync is off (paused).
func fakeProjectStatus(syncState string, autoSync bool) string {
	if syncState == store.BlueprintSyncStateSuccess {
		if autoSync {
			return store.BlueprintStatusInSync
		}
		return store.BlueprintStatusPaused
	}
	if autoSync {
		return store.BlueprintStatusError
	}
	return store.BlueprintStatusPaused
}

func (f *fakeBlueprintStore) CompleteBlueprintSync(_ context.Context, id, tenantID, runID string, generation int64, state string, completedAt time.Time, errMsg *string) (store.Blueprint, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.updateSyncErr != nil {
		return store.Blueprint{}, f.updateSyncErr
	}
	run, ok := f.syncs[runID]
	if !ok || run.State != store.BlueprintSyncStateRunning || run.ExecutionGeneration != generation {
		return store.Blueprint{}, fakeBusy()
	}
	b, ok := f.blueprints[id]
	if !ok || b.TenantID != tenantID || b.ExecutionGeneration != generation || b.ActiveRunID != runID || b.Status == "disconnected" {
		return store.Blueprint{}, fakeBusy()
	}
	if state == store.BlueprintSyncStateSuccess {
		if err := f.assertAutoSyncRunLocked(b, run); err != nil {
			return store.Blueprint{}, err
		}
	}
	run.State = state
	run.CompletedAt = &completedAt
	run.ErrorMessage = errMsg
	f.syncs[runID] = run
	b.Status = fakeProjectStatus(state, b.AutoSync)
	b.LastSyncAt = &completedAt
	if state == store.BlueprintSyncStateSuccess && b.FirstAppliedAt == nil {
		b.FirstAppliedAt = &completedAt
	}
	b.ActiveRunID = ""
	f.blueprints[id] = b
	f.lastSyncUpdate = store.BlueprintSync{ID: runID, State: state, CompletedAt: &completedAt, ErrorMessage: errMsg}
	return b, nil
}

func (f *fakeBlueprintStore) FailAdmittedSync(_ context.Context, id, tenantID, runID string, generation int64, completedAt time.Time, errMsg *string, failureReason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	run, ok := f.syncs[runID]
	if !ok || run.State != store.BlueprintSyncStateRunning || run.ExecutionGeneration != generation {
		return fakeBusy()
	}
	run.State = store.BlueprintSyncStateError
	run.CompletedAt = &completedAt
	run.ErrorMessage = errMsg
	run.FailureReason = failureReason
	f.syncs[runID] = run
	if b, ok := f.blueprints[id]; ok && b.TenantID == tenantID &&
		b.ExecutionGeneration == generation && b.ActiveRunID == runID {
		b.ActiveRunID = ""
		f.blueprints[id] = b
	}
	f.lastSyncUpdate = store.BlueprintSync{ID: runID, State: store.BlueprintSyncStateError, CompletedAt: &completedAt, ErrorMessage: errMsg, FailureReason: failureReason}
	return nil
}

func (f *fakeBlueprintStore) ListAbandonedBlueprintSyncs(_ context.Context, before time.Time, limit int) ([]store.AbandonedBlueprintSync, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.AbandonedBlueprintSync
	for _, run := range f.syncs {
		if run.State == store.BlueprintSyncStateRunning && run.StartedAt.Before(before) {
			b, ok := f.blueprints[run.BlueprintID]
			out = append(out, store.AbandonedBlueprintSync{
				RunID: run.ID, BlueprintID: run.BlueprintID,
				Generation: run.ExecutionGeneration, StartedAt: run.StartedAt,
				Owned:         ok && b.ActiveRunID == run.ID,
				BlueprintGone: !ok,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.Before(out[j].StartedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeBlueprintStore) AbandonBlueprintSync(_ context.Context, runID string, now time.Time, reason string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	run, ok := f.syncs[runID]
	if !ok || run.State != store.BlueprintSyncStateRunning ||
		!run.StartedAt.Before(now.Add(-store.BlueprintRunRecoveryBound)) {
		return false, nil
	}
	run.State = store.BlueprintSyncStateError
	run.CompletedAt = &now
	run.ErrorMessage = &reason
	f.syncs[runID] = run
	f.lastSyncUpdate = store.BlueprintSync{ID: runID, State: store.BlueprintSyncStateError, CompletedAt: &now, ErrorMessage: &reason}
	if b, ok := f.blueprints[run.BlueprintID]; ok && b.Status != "disconnected" &&
		((b.ActiveRunID == runID && b.ExecutionGeneration == run.ExecutionGeneration) ||
			(b.ActiveRunID == "" && b.Status == store.BlueprintStatusSyncing)) {
		b.Status = store.BlueprintStatusError
		b.ActiveRunID = ""
		b.ExecutionGeneration++
		f.blueprints[run.BlueprintID] = b
	}
	return true, nil
}

type fakeClaimKey struct {
	tenantID string
	store.BlueprintResourceKey
}

func claimKey(tenantID string, kind store.BlueprintClaimKind, name string) fakeClaimKey {
	return fakeClaimKey{tenantID, store.BlueprintResourceKey{Kind: kind, Name: name}}
}

func (f *fakeBlueprintStore) ClaimBlueprintResource(_ context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID, expectedOwner string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claims == nil {
		f.claims = make(map[fakeClaimKey]string)
	}
	key := claimKey(tenantID, kind, name)
	cur, ok := f.claims[key]
	if !ok || cur == blueprintID || (expectedOwner != "" && cur == expectedOwner) {
		if ok && cur != blueprintID {
			delete(f.claimIDs, key)
		}
		f.claims[key] = blueprintID
		return nil
	}
	return store.ErrBlueprintResourceConflict
}

func (f *fakeBlueprintStore) RecordBlueprintResourceID(_ context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID, resourceID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := claimKey(tenantID, kind, name)
	if f.claims[key] != blueprintID {
		return nil
	}
	if f.claimIDs == nil {
		f.claimIDs = map[fakeClaimKey]string{}
	}
	f.claimIDs[key] = resourceID
	return nil
}

func (f *fakeBlueprintStore) OpenDatabaseGitHubDeployment(context.Context, store.GitHubDeployment, time.Time) error {
	return nil
}

func (f *fakeBlueprintStore) ReleaseBlueprintResourceClaims(_ context.Context, tenantID, blueprintID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, v := range f.claims {
		if v == blueprintID && k.tenantID == tenantID {
			delete(f.claims, k)
			delete(f.claimIDs, k)
		}
	}
	delete(f.envGroupClaims, tenantID+"|"+blueprintID)
	return nil
}

func (f *fakeBlueprintStore) BlueprintEnvGroupClaims(_ context.Context, tenantID, blueprintID string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.envGroupClaims[tenantID+"|"+blueprintID]), nil
}

func (f *fakeBlueprintStore) RecordBlueprintEnvGroupClaims(_ context.Context, tenantID, blueprintID string, groups map[string]string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.envGroupClaims == nil {
		f.envGroupClaims = map[string]map[string]string{}
	}
	f.envGroupClaims[tenantID+"|"+blueprintID] = maps.Clone(groups)
	return nil
}

func (f *fakeBlueprintStore) ReleaseBlueprintResourceClaim(_ context.Context, tenantID string, kind store.BlueprintClaimKind, name, blueprintID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.claims[claimKey(tenantID, kind, name)] == blueprintID {
		delete(f.claims, claimKey(tenantID, kind, name))
		delete(f.claimIDs, claimKey(tenantID, kind, name))
	}
	return nil
}

func (f *fakeBlueprintStore) ListBlueprintResourceClaims(_ context.Context, tenantID, blueprintID string) ([]store.BlueprintResourceClaim, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.BlueprintResourceClaim
	for k, v := range f.claims {
		if v == blueprintID && k.tenantID == tenantID {
			out = append(out, store.BlueprintResourceClaim{TenantID: tenantID, Kind: k.Kind, Name: k.Name, BlueprintID: blueprintID, ResourceID: f.claimIDs[k]})
		}
	}
	return out, nil
}

func (f *fakeBlueprintStore) GetBlueprintResourceOwner(_ context.Context, tenantID string, kind store.BlueprintClaimKind, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ownerLookups++
	return f.claims[claimKey(tenantID, kind, name)], nil
}

func (f *fakeBlueprintStore) BlueprintResourceOwners(_ context.Context, tenantID string) (map[store.BlueprintResourceKey]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ownersReads++
	owners := map[store.BlueprintResourceKey]string{}
	for k, v := range f.claims {
		if k.tenantID == tenantID {
			owners[k.BlueprintResourceKey] = v
		}
	}
	return owners, nil
}

// --- helpers ---

func newBlueprintService(fs *fakeBlueprintStore, ws core.WorkspaceResolver) *Service {
	cl := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: cl, Namespace: "default", Workspace: ws},
		Blueprints: fs,
	}
	return svc
}

func blueprintSchema(t *testing.T, svc *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	return schema
}

// --- ValidateBlueprint ---

func TestValidateBlueprintValidYAML(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	v, err := svc.ValidateBlueprint(context.Background(), "", stackManifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(valid): %v", err)
	}
	if !v.Valid || len(v.Errors) != 0 {
		t.Errorf("valid manifest: want Valid=true no errors, got %+v", v)
	}
	if v.Plan == nil || len(v.Plan.Services) != 3 || len(v.Plan.Databases) != 1 || v.Plan.TotalActions != 4 {
		t.Errorf("valid manifest: unexpected plan: %+v", v.Plan)
	}
	if v.Plan != nil && v.Plan.Mode != "current_state" {
		t.Errorf("validation plan mode = %q, want current_state", v.Plan.Mode)
	}
	if v.Plan == nil || len(v.Plan.Actions) != 4 {
		t.Errorf("validation action plan = %+v, want four create actions", v.Plan)
	} else {
		for _, action := range v.Plan.Actions {
			if action.Operation != BlueprintPlanCreate {
				t.Errorf("action = %+v, want create", action)
			}
		}
	}
}

func TestValidateBlueprintCurrentStateActionPlan(t *testing.T) {
	existing := sampleApp("web")
	existing.Spec.Image = "nginx:1"
	existing.Spec.Type = appv1alpha1.TypeWebService
	existing.Spec.Runtime = "image"
	svc := &Service{Base: &core.Base{Client: fakeClient(existing), Namespace: "default"}}
	manifest := `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
`
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !validation.Valid || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint(noop): validation=%+v err=%v", validation, err)
	}
	if validation.Plan.Mode != "current_state" || len(validation.Plan.Actions) != 1 || validation.Plan.Actions[0].Operation != BlueprintPlanNoop {
		t.Fatalf("noop action plan = %+v", validation.Plan)
	}

	manifest = strings.Replace(manifest, "nginx:1", "nginx:2", 1)
	validation, err = svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !validation.Valid || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint(update): validation=%+v err=%v", validation, err)
	}
	action := validation.Plan.Actions[0]
	if action.Operation != BlueprintPlanUpdate || action.ResourceID != "web" {
		t.Fatalf("update action = %+v", action)
	}
	for _, change := range action.ChangedFields {
		if change.Path == "nginx:2" {
			t.Fatal("current-state plan leaked a manifest value")
		}
	}
}

// round-21 finding 7: the pre-sync plan must resolve a store-managed service by
// its manifest-facing name, not its tenant-prefixed Kubernetes object name.
// Indexing by app.Name (CRName = "<tenant>-<name>") while looking up the bare
// manifest name missed every store-managed service, so the plan an approver
// reviews reported live services as fresh creates and skipped their field-change
// preflight. The existing current-state test seeds a bare-named service, so it
// cannot catch this; this one seeds a real tenant-prefixed object name.
func TestValidateBlueprintCurrentStatePlanResolvesStoreManagedService(t *testing.T) {
	existing := sampleApp(core.CRName("tea-a", "web")) // object name is tenant-prefixed
	existing.Namespace = "tea-a"
	existing.Labels = map[string]string{
		core.LabelTenant:      "tea-a",
		core.LabelServiceName: "web",
		store.LabelAppID:      "srv-web",
		store.LabelManagedBy:  store.ManagedByValue,
	}
	existing.Spec.Image = "nginx:1"
	existing.Spec.Type = appv1alpha1.TypeWebService
	existing.Spec.Runtime = "image"

	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, &recordingStore{}, existing)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})
	manifest := `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
`
	validation, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
	if err != nil || !validation.Valid || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint: validation=%+v err=%v", validation, err)
	}
	if len(validation.Plan.Actions) != 1 {
		t.Fatalf("action plan = %+v, want one action", validation.Plan.Actions)
	}
	action := validation.Plan.Actions[0]
	if action.Operation == BlueprintPlanCreate {
		t.Fatalf("store-managed live service reported as a create: %+v", action)
	}
	if action.ResourceID != "srv-web" {
		t.Fatalf("resolved resource id = %q, want srv-web (the store-managed app id)", action.ResourceID)
	}
}

// planActionsForTest returns the authorized current-state actions for a
// manifest planned in workspace tea-a, failing the test on any other outcome.
func planActionsForTest(ctx context.Context, t *testing.T, svc *Service, manifest string) []BlueprintPlanAction {
	t.Helper()
	validation, err := svc.ValidateBlueprint(ctx, "tea-a", manifest, "")
	if err != nil || !validation.Valid || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint: validation=%+v err=%v", validation, err)
	}
	if validation.Plan.Mode != "current_state" {
		t.Fatalf("plan mode = %q, want current_state", validation.Plan.Mode)
	}
	return validation.Plan.Actions
}

// applyServiceForTest applies one declared service the way a stack apply does,
// resolving it against a fresh read of the workspace.
func applyServiceForTest(ctx context.Context, t *testing.T, svc *Service, req CreateRequest, fields map[string]BlueprintField) (AppView, error) {
	t.Helper()
	snap := svc.newWorkspaceSnapshot(ctx)
	services, err := snap.services(ctx)
	if err != nil {
		t.Fatal(err)
	}
	carriers, err := snap.carriers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := svc.applyStackService(ctx, req, fields, services, carriers)
	return v, err
}

// parseStack is compileStack without the Blueprint IR, which these tests do
// not read.
func parseStack(req DeployRequest) (parsedStack, error) {
	st, _, err := compileStack(req)
	return st, err
}

func parseBlueprintStackForTest(t *testing.T, manifest string) parsedStack {
	t.Helper()
	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("CompileBlueprintIR() problems = %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatalf("parseCompiledStack: %v", err)
	}
	return st
}

// w6/m125: the live fixture that exposed round-21 finding 7, driven through
// the seams production uses. The service is created by the stack apply path
// (so the persisted spec is whatever createFromStack really stores, not a
// hand-built one), then re-planned: an unchanged manifest is a no-op, a
// changed one is an update naming the real field, a new sibling is a create in
// the same plan, and the update predicts the apply — the same App moves in
// place and no second one appears. Services report a true no-op rather than
// the conservative update env groups use: their spec is fully readable, so a
// zero diff is provable.
func TestValidateBlueprintCurrentStatePlanPredictsStoreManagedApply(t *testing.T) {
	const manifest = `services:
  - type: web
    name: qa-bp
    runtime: node
    plan: free
    buildCommand: npm install
    startCommand: npm start
    repo: https://github.com/render-examples/express-hello-world
    branch: main
`
	svc, cl := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, &recordingStore{})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	if before := planActionsForTest(ctx, t, svc, manifest); len(before) != 1 || before[0].Operation != BlueprintPlanCreate {
		t.Fatalf("plan before apply = %+v, want one create", before)
	}

	st := parseBlueprintStackForTest(t, manifest)
	if _, err := applyServiceForTest(ctx, t, svc, st.services[0].req, st.services[0].fields); err != nil {
		t.Fatalf("apply: %v", err)
	}
	created := getTenantApp(t, cl, "tea-a", "qa-bp")
	if created.Labels[core.LabelServiceName] != "qa-bp" || created.Name == "qa-bp" {
		t.Fatalf("fixture must be a tenant-prefixed store-managed App, got name=%q labels=%v", created.Name, created.Labels)
	}

	unchanged := planActionsForTest(ctx, t, svc, manifest)
	if len(unchanged) != 1 || unchanged[0].Operation != BlueprintPlanNoop || unchanged[0].ResourceID != "srv-test" {
		t.Fatalf("re-plan of the unchanged manifest = %+v, want one noop on srv-test", unchanged)
	}

	changed := strings.Replace(manifest, "npm install", "npm ci", 1)
	updated := planActionsForTest(ctx, t, svc, changed)
	if len(updated) != 1 || updated[0].Operation != BlueprintPlanUpdate || updated[0].ResourceID != "srv-test" {
		t.Fatalf("re-plan of the changed manifest = %+v, want one update on srv-test", updated)
	}
	if reflect.DeepEqual(unchanged, updated) {
		t.Fatal("changed and unchanged manifests planned identically")
	}
	paths := map[string]bool{}
	for _, change := range updated[0].ChangedFields {
		paths[change.Path] = true
		if strings.Contains(change.Path, "npm") {
			t.Fatalf("plan leaked a manifest value: %q", change.Path)
		}
	}
	if !paths["buildCommand"] {
		t.Fatalf("update changedFields = %+v, want buildCommand", updated[0].ChangedFields)
	}

	mixed := changed + `  - type: web
    name: qa-bp-new
    runtime: image
    image: {url: nginx:1}
`
	ops := map[string]BlueprintPlanOperation{}
	for _, action := range planActionsForTest(ctx, t, svc, mixed) {
		ops[action.Name] = action.Operation
	}
	if len(ops) != 2 || ops["qa-bp"] != BlueprintPlanUpdate || ops["qa-bp-new"] != BlueprintPlanCreate {
		t.Fatalf("mixed plan operations = %v, want qa-bp update + qa-bp-new create", ops)
	}

	st = parseBlueprintStackForTest(t, changed)
	if _, err := applyServiceForTest(ctx, t, svc, st.services[0].req, st.services[0].fields); err != nil {
		t.Fatalf("re-apply: %v", err)
	}
	after := getTenantApp(t, cl, "tea-a", "qa-bp")
	if after.Spec.BuildCommand != "npm ci" || after.Labels[store.LabelAppID] != created.Labels[store.LabelAppID] {
		t.Fatalf("re-apply: buildCommand=%q appID=%q, want npm ci on the original app %q", after.Spec.BuildCommand, after.Labels[store.LabelAppID], created.Labels[store.LabelAppID])
	}
	var apps appv1alpha1.AppList
	if err := cl.List(ctx, &apps, client.InNamespace("tea-a")); err != nil || len(apps.Items) != 1 {
		t.Fatalf("apps after re-apply = %d (err %v), want exactly one", len(apps.Items), err)
	}
	if settled := planActionsForTest(ctx, t, svc, changed); len(settled) != 1 || settled[0].Operation != BlueprintPlanNoop {
		t.Fatalf("plan after re-apply = %+v, want noop", settled)
	}
}

// w6/m125: the two neighbours of the store-managed case. A legacy hand-applied
// App carries no service-name label, so its object name IS the public name and
// must still resolve; an App labelled for another workspace must never match,
// even when it sits in the listed namespace.
func TestValidateBlueprintCurrentStatePlanLegacyAndForeignServices(t *testing.T) {
	legacy := sampleApp("web")
	legacy.Namespace = "tea-a"
	legacy.Labels = map[string]string{core.LabelTenant: "tea-a"}
	legacy.Spec.Image = "nginx:1"
	legacy.Spec.Type = appv1alpha1.TypeWebService
	legacy.Spec.Runtime = "image"

	foreign := sampleApp(core.CRName("tea-b", "api"))
	foreign.Namespace = "tea-a" // misfiled on purpose: only the tenant label may exclude it
	foreign.Labels = map[string]string{core.LabelTenant: "tea-b", core.LabelServiceName: "api"}
	foreign.Spec.Image = "nginx:1"
	foreign.Spec.Type = appv1alpha1.TypeWebService
	foreign.Spec.Runtime = "image"

	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, &recordingStore{}, legacy, foreign)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	byName := map[string]BlueprintPlanAction{}
	for _, action := range planActionsForTest(ctx, t, svc, `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
`) {
		byName[action.Name] = action
	}
	if got := byName["web"]; got.Operation != BlueprintPlanNoop || got.ResourceID != "web" {
		t.Fatalf("legacy bare-named App = %+v, want noop resolved by object name", got)
	}
	if got := byName["api"]; got.Operation != BlueprintPlanCreate || got.ResourceID != "" {
		t.Fatalf("App labelled for another workspace = %+v, want create", got)
	}
}

// TestAnActionPlanReadsAServicesCopyInItsWorkspaceNamespace (w5/132): the plan
// takes a workspace's Apps from the request's tenant-wide list, which also
// holds a stale twin a migration left in the shared namespace. The plan still
// resolves against the copy in the workspace's own namespace, rather than
// diffing against the stale one or refusing the name as used twice.
func TestAnActionPlanReadsAServicesCopyInItsWorkspaceNamespace(t *testing.T) {
	live := sampleApp("web")
	live.Namespace = "tea-a"
	live.Labels = map[string]string{core.LabelTenant: "tea-a"}
	live.Spec.Image, live.Spec.Type, live.Spec.Runtime = "nginx:2", appv1alpha1.TypeWebService, "image"
	stale := live.DeepCopy()
	stale.Namespace = "default"
	stale.Spec.Image = "nginx:1"

	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, &recordingStore{}, live, stale)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	actions := planActionsForTest(ctx, t, svc, `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:2}
`)
	if len(actions) != 1 || actions[0].Operation != BlueprintPlanNoop {
		t.Fatalf("actions = %+v, want web unchanged against its live copy", actions)
	}
}

// TestTheDefaultWorkspacesPlanSkipsAnotherWorkspacesApp (w5/132): the default
// workspace's Apps are listed by namespace, the shared one, which also holds
// other workspaces' un-migrated Apps. Only the tenant label keeps the plan from
// resolving another workspace's service as its own.
func TestTheDefaultWorkspacesPlanSkipsAnotherWorkspacesApp(t *testing.T) {
	foreign := sampleApp(core.CRName("tea-b", "api"))
	foreign.Namespace = "default"
	foreign.Labels = map[string]string{core.LabelTenant: "tea-b", core.LabelServiceName: "api"}
	foreign.Spec.Image, foreign.Spec.Type, foreign.Spec.Runtime = "nginx:1", appv1alpha1.TypeWebService, "image"

	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": core.DefaultTenant}, &recordingStore{}, foreign)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	validation, err := svc.ValidateBlueprint(ctx, core.DefaultTenant, `services:
  - name: api
    type: web
    runtime: image
    image: {url: nginx:1}
`, "")
	if err != nil || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint: validation=%+v err=%v", validation, err)
	}
	if actions := validation.Plan.Actions; len(actions) != 1 || actions[0].Operation != BlueprintPlanCreate {
		t.Fatalf("actions = %+v, want api created, not resolved against tea-b's", actions)
	}
}

// TestAPlanWithoutANamespaceResolvesAnExistingService (w5/132): with no
// workspace resolved and no namespace configured, the request lists Apps in
// every namespace, and the plan still resolves the service rather than
// dropping every App for not being in the empty one.
func TestAPlanWithoutANamespaceResolvesAnExistingService(t *testing.T) {
	current := sampleApp("web")
	current.Spec.Image, current.Spec.Type, current.Spec.Runtime = "nginx:1", appv1alpha1.TypeWebService, "image"
	svc, _ := newTenantStoreService(fakeWorkspace{}, &recordingStore{}, current)
	svc.Namespace = ""
	validation, err := svc.ValidateBlueprint(context.Background(), "", `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
`, "")
	if err != nil || validation.Plan == nil {
		t.Fatalf("ValidateBlueprint: validation=%+v err=%v", validation, err)
	}
	if actions := validation.Plan.Actions; len(actions) != 1 || actions[0].Operation != BlueprintPlanNoop {
		t.Fatalf("actions = %+v, want web unchanged", actions)
	}
}

// w6/m125: a legacy bare-named App beside its store-managed twin would leave
// list order deciding which spec the plan diffs against. The services loop
// refuses the way the datastore loops always have.
func TestValidateBlueprintCurrentStatePlanRejectsDuplicateServiceName(t *testing.T) {
	legacy := sampleApp("web")
	legacy.Namespace = "tea-a"
	legacy.Labels = map[string]string{core.LabelTenant: "tea-a"}

	managed := sampleApp(core.CRName("tea-a", "web"))
	managed.Namespace = "tea-a"
	managed.Labels = map[string]string{
		core.LabelTenant:      "tea-a",
		core.LabelServiceName: "web",
		store.LabelAppID:      "srv-web",
		store.LabelManagedBy:  store.ManagedByValue,
	}

	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, &recordingStore{}, legacy, managed)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	_, err := svc.ValidateBlueprint(ctx, "tea-a", `services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx:1}
`, "")
	if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), `service name "web"`) {
		t.Fatalf("duplicate service name: err = %v, want %v naming the service", err, core.ErrConflict)
	}
}

func TestValidateBlueprintBadYAML(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	const bad = `services:
  - name: ""
    type: web
    runtime: image
`
	v, err := svc.ValidateBlueprint(context.Background(), "", bad, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(bad): unexpected error %v", err)
	}
	if v.Valid || len(v.Errors) == 0 {
		t.Errorf("invalid manifest: want Valid=false with errors, got %+v", v)
	}
	if v.Errors[0].Error == "" || v.Errors[0].Path == nil || *v.Errors[0].Path != "services[0].name" {
		t.Errorf("invalid manifest: want a structured services[0].name error, got %+v", v.Errors)
	}
}

func TestValidateBlueprintRejectsUnknownSourceField(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	validation, err := svc.ValidateBlueprint(context.Background(), "", `
services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx}
    typoThatWouldPreviouslyBeIgnored: true
`, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if validation.Valid || len(validation.Errors) != 1 || !strings.Contains(validation.Errors[0].Error, "typoThatWouldPreviouslyBeIgnored") {
		t.Fatalf("unknown field validation = %+v", validation)
	}
	if validation.Errors[0].Path == nil || *validation.Errors[0].Path != "services[0].typoThatWouldPreviouslyBeIgnored" {
		t.Fatalf("unknown field path = %+v", validation.Errors[0])
	}
}

func TestValidateBlueprintRejectsUnknownNestedSourceField(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	validation, err := svc.ValidateBlueprint(context.Background(), "", `
services:
  - name: web
    type: web
    runtime: image
    image: {url: nginx}
    scaling: {minInstances: 1, typo: true}
`, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if validation.Valid || len(validation.Errors) != 1 || validation.Errors[0].Path == nil || *validation.Errors[0].Path != "services[0].scaling.typo" {
		t.Fatalf("nested unknown validation = %+v", validation)
	}
}

func TestValidateBlueprintRejectsFieldsTheTargetServiceKindCannotApply(t *testing.T) {
	svc, _ := newService(nil)
	validation, err := svc.ValidateBlueprint(context.Background(), "", `services:
  - type: worker
    name: queue
    runtime: image
    image: {url: nginx:1.27}
    ipAllowList: [{source: 192.0.2.0/24}]
`, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if validation.Valid || len(validation.Errors) != 1 || validation.Errors[0].Path == nil || *validation.Errors[0].Path != "services[0].ipAllowList" {
		t.Fatalf("worker ipAllowList validation = %+v", validation)
	}
}

func TestValidateBlueprintSyntaxErrorIncludesLine(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	const bad = "services:\n  - name: web\n    envVars: [\n"
	v, err := svc.ValidateBlueprint(context.Background(), "", bad, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(syntax error): unexpected error %v", err)
	}
	if v.Valid || len(v.Errors) != 1 || v.Errors[0].Line == nil || *v.Errors[0].Line < 1 {
		t.Errorf("syntax error: want structured error with a source line, got %+v", v)
	}
}

func TestDecodeBlueprintValidationRequestBoundsTheEnvelope(t *testing.T) {
	t.Parallel()
	requestFor := func(format string, size int) *http.Request {
		t.Helper()
		if format == "json" {
			const body = `{"bexYaml":"services: []"}`
			r := httptest.NewRequest(http.MethodPost, BlueprintValidationPath, strings.NewReader(body+strings.Repeat(" ", size-len(body))))
			return r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		}
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.SetBoundary("blueprint-envelope-boundary"); err != nil {
			t.Fatal(err)
		}
		if err := writer.WriteField("ownerId", connOwner); err != nil {
			t.Fatal(err)
		}
		part, err := writer.CreateFormFile("file", "render.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("services: []")); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		// MIME permits an epilogue after the final boundary. It still counts
		// against the request envelope even though it is not manifest content.
		body.WriteString(strings.Repeat(" ", size-body.Len()))
		req := httptest.NewRequest(http.MethodPost, BlueprintValidationPath, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		return req
	}

	for _, format := range []string{"json", "multipart"} {
		t.Run(format, func(t *testing.T) {
			_, contents, _, err := decodeBlueprintValidationRequest(httptest.NewRecorder(), requestFor(format, MaxBlueprintValidationBodyBytes))
			if err != nil || contents != "services: []" {
				t.Fatalf("at-limit envelope = contents %q err %v", contents, err)
			}
			_, _, _, err = decodeBlueprintValidationRequest(httptest.NewRecorder(), requestFor(format, MaxBlueprintValidationBodyBytes+1))
			if !errors.Is(err, ErrBlueprintTooLarge) {
				t.Fatalf("oversized envelope error = %v", err)
			}
		})
	}
}

func TestValidateBlueprintStateless(t *testing.T) {
	// validate must not touch the store — Blueprints=nil must not panic.
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, Blueprints: nil}
	if _, err := svc.ValidateBlueprint(context.Background(), "", stackManifest, ""); err != nil {
		t.Fatalf("ValidateBlueprint with nil store: %v", err)
	}
}

func TestSyncFalseVarsUsesNormalizedAllLocationIR(t *testing.T) {
	t.Parallel()
	manifest := `
services:
  - name: root
    type: web
    runtime: image
    image: {url: nginx}
    envVars: [{key: ROOT_SECRET, sync: false}]
ungrouped:
  services:
    - name: ungrouped
      type: web
      runtime: image
      image: {url: nginx}
      envVars: [{key: UNGROUPED_SECRET, sync: false}]
projects:
  - name: app
    environments:
      - name: prod
        services:
          - name: nested
            type: web
            runtime: image
            image: {url: nginx}
            envVars: [{key: NESTED_SECRET, sync: false}]
`
	_, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("CompileBlueprintIR() problems = %#v", problems)
	}
	if got, want := strings.Join(syncFalseVarsFromBlueprintIR(ir), ","), "NESTED_SECRET,ROOT_SECRET,UNGROUPED_SECRET"; got != want {
		t.Fatalf("sync:false vars = %q, want %q", got, want)
	}
}

func TestValidateBlueprintBuildsPlanFromCompiledNestedIR(t *testing.T) {
	t.Parallel()
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	manifest := `
services:
  - name: root
    type: web
    runtime: image
    image: {url: nginx}
    envVars: [{key: ROOT_SECRET, sync: false}]
ungrouped:
  services:
    - name: ungrouped
      type: web
      runtime: image
      image: {url: nginx}
      envVars: [{key: UNGROUPED_SECRET, sync: false}]
projects:
  - name: app
    environments:
      - name: prod
        services:
          - name: nested
            type: web
            runtime: image
            image: {url: nginx}
            envVars: [{key: NESTED_SECRET, sync: false}]
`
	validation, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint: %v", err)
	}
	if !validation.Valid || validation.Plan == nil {
		t.Fatalf("validation = %#v, want a valid structural plan", validation)
	}
	if got, want := strings.Join(validation.Plan.Services, ","), "root,ungrouped,nested"; got != want {
		t.Errorf("plan services = %q, want %q", got, want)
	}
	if got, want := strings.Join(validation.Plan.SyncFalseVars, ","), "NESTED_SECRET,ROOT_SECRET,UNGROUPED_SECRET"; got != want {
		t.Errorf("plan sync:false vars = %q, want %q", got, want)
	}
}

func TestResolveBlueprintResourcesUsesNormalizedAllLocationIR(t *testing.T) {
	t.Parallel()
	labels := map[string]string{core.LabelTenant: "tea-test"}
	objects := []client.Object{
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "root", Namespace: "tea-test", Labels: labels}},
		&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "nested", Namespace: "tea-test", Labels: labels}},
		&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-test", Labels: labels}, Spec: appv1alpha1.DatabaseSpec{Name: "orders"}},
		&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-cache", Namespace: "tea-test", Labels: labels}, Spec: appv1alpha1.KeyValueSpec{Name: "cache"}},
	}
	// The Blueprint applied the env group, so it is listed: one it never
	// applied is not its own (w36/m950).
	fs := newFakeBlueprintStore()
	if err := fs.RecordBlueprintEnvGroupClaims(context.Background(), "tea-test", "", map[string]string{"shared": "evg-shared"}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(objects...), Namespace: "default"},
		EnvGroups:  newFakeEnvGroups("shared"),
		Blueprints: fs,
	}
	manifest := `
envVarGroups:
  - name: shared
    envVars:
      - {key: LOG_LEVEL, value: info}
services:
  - name: root
    type: web
    runtime: docker
ungrouped:
  databases:
    - name: orders
projects:
  - name: app
    environments:
      - name: prod
        services:
          - name: nested
            type: web
            runtime: docker
          - name: cache
            type: keyvalue
            ipAllowList: []
`
	if _, problems := CompileBlueprintSource(manifest); len(problems) > 0 {
		t.Fatalf("strict compiler rejected inventory fixture: %#v", problems)
	}
	resources, err := svc.resolveBlueprintResources(context.Background(), store.Blueprint{TenantID: "tea-test", Manifest: manifest})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := len(resources), 5; got != want {
		t.Fatalf("resource inventory = %#v, want %d resources", resources, want)
	}
	got := map[string]string{}
	gotIDs := map[string]string{}
	for _, resource := range resources {
		got[resource.Name] = resource.Type
		gotIDs[resource.Name] = resource.ID
	}
	for name, wantType := range map[string]string{"root": "web_service", "nested": "web_service", "orders": "postgres", "cache": "key_value", "shared": "environment_group"} {
		if got[name] != wantType {
			t.Errorf("resource %q type = %q, want %q", name, got[name], wantType)
		}
	}
	if gotIDs["shared"] != "evg-shared" {
		t.Errorf("environment-group resource id = %q, want evg-shared", gotIDs["shared"])
	}
}

// TestABlueprintReadsResourcesOutsideItsWorkspaceNamespace (w5/125): a
// workspace's resources may still sit in the shared namespace (ADR043 D8), so
// the read lists them by tenant label, as the apply does. Mid-cutover, a
// Postgres or an App has a twin in each namespace and reads as the copy in
// the workspace's own namespace, whichever the list returns first.
func TestABlueprintReadsResourcesOutsideItsWorkspaceNamespace(t *testing.T) {
	t.Parallel()
	// The fake lists by namespace, so "default" puts the shared copies before
	// the workspace's and "workloads" after them.
	for _, shared := range []string{"default", "workloads"} {
		t.Run(shared, func(t *testing.T) {
			t.Parallel()
			labels := map[string]string{core.LabelTenant: "tea-test"}
			// The stale twins name another Blueprint, so reading one instead
			// of the live copy drops the resource.
			stale := map[string]string{core.LabelTenant: "tea-test", core.LabelBlueprint: "blp-old"}
			objects := []client.Object{
				&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: shared, Labels: labels}},
				&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: shared, Labels: stale}},
				&appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-test", Labels: labels}},
				&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: shared, Labels: stale}, Spec: appv1alpha1.DatabaseSpec{Name: "orders"}},
				&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-test", Labels: labels}, Spec: appv1alpha1.DatabaseSpec{Name: "orders"}},
				&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-events", Namespace: shared, Labels: labels}, Spec: appv1alpha1.DatabaseSpec{Name: "events"}},
				&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-cache", Namespace: shared, Labels: labels}, Spec: appv1alpha1.KeyValueSpec{Name: "cache"}},
				// Another workspace's Key Value of the same name stays out.
				&appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-other", Namespace: shared, Labels: map[string]string{core.LabelTenant: "tea-other"}}, Spec: appv1alpha1.KeyValueSpec{Name: "cache"}},
			}
			svc := &Service{Base: &core.Base{Client: fakeClient(objects...), Namespace: shared}}
			manifest := `services:
  - name: api
    type: web
    runtime: docker
  - name: web
    type: web
    runtime: docker
  - name: cache
    type: keyvalue
    ipAllowList: []
databases:
  - name: orders
  - name: events
`
			got := map[string]string{}
			resources, err := svc.resolveBlueprintResources(context.Background(), store.Blueprint{TenantID: "tea-test", Manifest: manifest})
			if err != nil {
				t.Fatal(err)
			}
			for _, resource := range resources {
				got[resource.Name] = resource.ID
			}
			want := map[string]string{"api": "api", "web": "web", "orders": "dpg-orders", "events": "dpg-events", "cache": "red-cache"}
			if !maps.Equal(got, want) {
				t.Fatalf("resources = %v, want %v", got, want)
			}
		})
	}
}

// --- PreviewBlueprint ---

// testCommitSHA is the canned immutable revision test fetchers pin to.
const testCommitSHA = "0123456789abcdef0123456789abcdef01234567"

// fakeBlueprintFetcher returns canned contents/sha or an error.
type fakeBlueprintFetcher struct {
	contents string
	sha      string
	err      error
	path     string
}

func (f fakeBlueprintFetcher) ResolveBlueprintCommit(context.Context, string, string, string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if f.sha != "" {
		return f.sha, nil
	}
	return testCommitSHA, nil
}

func (f fakeBlueprintFetcher) FetchBlueprintFileAtCommit(_ context.Context, _ string, _ string, _ string, filePath string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	expectedPath := f.path
	if expectedPath == "" {
		expectedPath = CanonicalBlueprintFilename
	}
	if filePath != expectedPath {
		return "", fmt.Errorf("bad request: %s not found on main", filePath)
	}
	return f.contents, nil
}

func TestPreviewBlueprintFound(t *testing.T) {
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
		GitFetcher: fakeBlueprintFetcher{contents: stackManifest, sha: "abc1234"},
	}
	p, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", "", "")
	if err != nil {
		t.Fatalf("PreviewBlueprint: %v", err)
	}
	if !p.Found || p.Manifest != stackManifest || p.CommitID != "abc1234" || p.Error != "" {
		t.Errorf("found preview: got %+v", p)
	}
	if p.Validation == nil || !p.Validation.Valid || p.Validation.Plan == nil || p.Validation.Plan.TotalActions != 4 {
		t.Errorf("found preview: want valid validation with plan, got %+v", p.Validation)
	}
}

type blueprintFilesFetcher map[string]string

func (f blueprintFilesFetcher) ResolveBlueprintCommit(context.Context, string, string, string) (string, error) {
	return testCommitSHA, nil
}

func (f blueprintFilesFetcher) FetchBlueprintFileAtCommit(_ context.Context, _ string, _ string, _ string, filePath string) (string, error) {
	contents, ok := f[filePath]
	if !ok {
		return "", fmt.Errorf("bad request: %s not found on main", filePath)
	}
	return contents, nil
}

func TestBlueprintFilenameDiscovery(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, test := range map[string]struct {
		files    blueprintFilesFetcher
		explicit string
		wantPath string
		wantErr  error
	}{
		"canonical":       {files: blueprintFilesFetcher{CanonicalBlueprintFilename: "canonical"}, wantPath: CanonicalBlueprintFilename},
		"legacy fallback": {files: blueprintFilesFetcher{LegacyBlueprintFilename: "legacy"}, wantPath: LegacyBlueprintFilename},
		"explicit legacy": {files: blueprintFilesFetcher{CanonicalBlueprintFilename: "canonical", LegacyBlueprintFilename: "legacy"}, explicit: LegacyBlueprintFilename, wantPath: LegacyBlueprintFilename},
		"ambiguous":       {files: blueprintFilesFetcher{CanonicalBlueprintFilename: "canonical", LegacyBlueprintFilename: "legacy"}, wantErr: ErrBlueprintFilenameAmbiguous},
	} {
		t.Run(name, func(t *testing.T) {
			contents, _, path, err := discoverBlueprintFile(ctx, test.files, "tea-test", "https://github.com/a/app", "main", test.explicit)
			if !errors.Is(err, test.wantErr) {
				t.Fatalf("discover error = %v, want %v", err, test.wantErr)
			}
			if err == nil && (path != test.wantPath || contents == "") {
				t.Fatalf("discover = contents %q path %q, want path %q", contents, path, test.wantPath)
			}
		})
	}
}

func TestBlueprintExplicitPathAllowsOnlyBlueprintFilenames(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	files := blueprintFilesFetcher{"deploy/render.yaml": stackManifest, "infra/bex/stack.yaml": stackManifest}
	// Any clean repo-relative YAML path is fetchable since w8/m19 t006
	// (Render's custom Blueprint paths, 2026-02-09).
	for _, ok := range []string{"deploy/render.yaml", "infra/bex/stack.yaml"} {
		if _, _, gotPath, err := discoverBlueprintFile(ctx, files, "tea-test", "https://github.com/a/app", "main", ok); err != nil || gotPath != ok {
			t.Fatalf("approved Blueprint path %q = %q, %v", ok, gotPath, err)
		}
	}
	// Non-YAML files and escapes stay rejected before any repository fetch.
	for _, unsafePath := range []string{".env", "Makefile", "../render.yaml", "./render.yaml", `deploy\render.yaml`} {
		if _, _, _, err := discoverBlueprintFile(ctx, files, "tea-test", "https://github.com/a/app", "main", unsafePath); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("path %q error = %v, want ErrBadRequest before repository fetch", unsafePath, err)
		}
	}
}

// relationChecker authorizes exactly the allowed relations and records every
// relation asked — the role-ladder fake for response-shaping tests.
type relationChecker struct {
	allow map[string]bool
	asked []string
}

func (c *relationChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	c.asked = append(c.asked, relation)
	return c.allow[relation], nil
}

func TestPreviewBlueprintRequiresSensitiveRead(t *testing.T) {
	checker := &relationChecker{allow: map[string]bool{core.RelCanViewSensitive: true}}
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default", Authz: checker},
		GitFetcher: fakeBlueprintFetcher{contents: stackManifest, sha: "abc1234"},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "developer", Method: "session"})
	if _, err := svc.PreviewBlueprint(ctx, "", "https://github.com/a/app", "main", "", ""); err != nil {
		t.Fatalf("sensitive preview: %v", err)
	}
	if len(checker.asked) != 2 || checker.asked[0] != core.RelCanViewSensitive || checker.asked[1] != core.RelCanViewSensitive {
		t.Fatalf("preview relations = %v, want Authorize + AuthorizeFresh on can_view_sensitive", checker.asked)
	}
}

func TestPreviewBlueprintWarnsOnImplicitLegacyFilenameFallback(t *testing.T) {
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
		GitFetcher: blueprintFilesFetcher{LegacyBlueprintFilename: stackManifest},
	}
	preview, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", "", "")
	if err != nil {
		t.Fatalf("PreviewBlueprint: %v", err)
	}
	if !preview.Found || preview.Warning == "" || !strings.Contains(preview.Warning, CanonicalBlueprintFilename) {
		t.Fatalf("legacy fallback preview = %+v, want a render.yaml migration warning", preview)
	}
}

func TestPreviewBlueprintInvalidManifest(t *testing.T) {
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
		GitFetcher: fakeBlueprintFetcher{path: LegacyBlueprintFilename, contents: "services:\n  - name: \"\"\n    type: web\n"},
	}
	p, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", "bex.yml", "")
	if err != nil {
		t.Fatalf("PreviewBlueprint(invalid): %v", err)
	}
	if !p.Found || p.Validation == nil || p.Validation.Valid || len(p.Validation.Errors) == 0 {
		t.Errorf("invalid manifest: want found with validation errors, got %+v", p)
	}
}

// w2/m97 t001: a fetch failure is a soft result carrying a coded reason and a
// sentence the author can act on. It used to pass the internal error straight
// through, so every failure read as `github: unexpected status 404` or quoted
// the pinned commit SHA at the user.
func TestPreviewBlueprintClassifiesEveryFetchFailure(t *testing.T) {
	sha := strings.Repeat("a", 40)
	for _, tc := range []struct {
		name       string
		path       string
		err        error
		wantReason BlueprintPreviewReason
		wantIn     string
		retryable  bool
	}{
		{
			name:       "a missing branch is its reason, the branch unrepeated",
			err:        fmt.Errorf("%w: %w", github.ErrBranchNotFound, &github.APIError{Status: 404, Body: `{"message":"Branch not found"}`}),
			wantReason: BlueprintFetchBranchNotFound,
			wantIn:     "The branch does not exist in this repository.",
		},
		{
			name:       "a missing or invisible repo is one reason",
			err:        fmt.Errorf("%w: %w", github.ErrRepoNotFoundOrNoAccess, &github.APIError{Status: 404, Body: `{"message":"Not Found"}`}),
			wantReason: BlueprintFetchRepoNotFound,
			wantIn:     "GitHub app",
		},
		{
			name:       "a missing file is its reason",
			err:        fmt.Errorf("github: file %q not found at ref %q: %w", "render.yaml", sha, &github.APIError{Status: 404}),
			wantReason: BlueprintFetchFileNotFound,
			wantIn:     "The Blueprint file was not found on the branch.",
		},
		{
			name:       "an explicit path is not repeated in the file-not-found message",
			path:       "deploy/render.yaml",
			err:        fmt.Errorf("github: file not found: %w", &github.APIError{Status: 404}),
			wantReason: BlueprintFetchFileNotFound,
			wantIn:     "The Blueprint file was not found on the branch.",
		},
		{
			name:       "401 is access denied",
			err:        fmt.Errorf("github: denied: %w", &github.APIError{Status: 401}),
			wantReason: BlueprintFetchAccessDenied,
			wantIn:     "not authorized",
		},
		{
			name:       "403 is access denied",
			err:        fmt.Errorf("github: denied: %w", &github.APIError{Status: 403}),
			wantReason: BlueprintFetchAccessDenied,
			wantIn:     "not authorized",
		},
		{
			name:       "429 is retryable",
			err:        fmt.Errorf("github: limited: %w", &github.APIError{Status: 429}),
			wantReason: BlueprintFetchRateLimited,
			wantIn:     "rate-limiting",
			retryable:  true,
		},
		{
			name:       "an ambiguous filename names both files",
			err:        ErrBlueprintFilenameAmbiguous,
			wantReason: BlueprintFetchAmbiguousFilename,
			wantIn:     LegacyBlueprintFilename,
		},
		{
			name:       "a 500 is unavailable and retryable",
			err:        fmt.Errorf("github: boom: %w", &github.APIError{Status: 500}),
			wantReason: BlueprintFetchUnavailable,
			wantIn:     "Could not reach GitHub",
			retryable:  true,
		},
		{
			name:       "a transport failure is unavailable and retryable",
			err:        errors.New("dial tcp: connection refused"),
			wantReason: BlueprintFetchUnavailable,
			wantIn:     "Could not reach GitHub",
			retryable:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &Service{
				Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
				GitFetcher: fakeBlueprintFetcher{err: tc.err},
			}
			p, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", tc.path, "")
			if err != nil {
				t.Fatalf("PreviewBlueprint: want a soft result, got %v", err)
			}
			if p.Found || p.Validation != nil {
				t.Fatalf("want an unfound preview, got %+v", p)
			}
			if p.Reason != tc.wantReason {
				t.Errorf("reason = %q, want %q", p.Reason, tc.wantReason)
			}
			if !strings.Contains(p.Error, tc.wantIn) {
				t.Errorf("message %q does not contain %q", p.Error, tc.wantIn)
			}
			if got := RetryableBlueprintFetch(p.Reason); got != tc.retryable {
				t.Errorf("retryable = %v, want %v", got, tc.retryable)
			}
			assertNoUpstreamLeak(t, p.Error, sha)
		})
	}
}

// An invalid path is the caller's mistake, not the repository's, and keeps its
// own specific sentence.
func TestPreviewBlueprintClassifiesAnInvalidPath(t *testing.T) {
	for _, badPath := range []string{"../escape.yaml", "/abs.yaml", "notes.txt", "./x.yaml"} {
		svc := &Service{
			Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
			GitFetcher: fakeBlueprintFetcher{},
		}
		p, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", badPath, "")
		if err != nil {
			t.Fatalf("PreviewBlueprint(%q): %v", badPath, err)
		}
		if p.Reason != BlueprintFetchInvalidPath {
			t.Errorf("%q reason = %q, want %q", badPath, p.Reason, BlueprintFetchInvalidPath)
		}
		if RetryableBlueprintFetch(p.Reason) {
			t.Errorf("%q must not be offered a retry", badPath)
		}
	}
}

// The leak guard w2/m97 exists to enforce: no upstream vocabulary, no SHA.
func assertNoUpstreamLeak(t *testing.T, message, sha string) {
	t.Helper()
	for _, banned := range []string{"github:", "unexpected status", sha} {
		if strings.Contains(message, banned) {
			t.Errorf("message %q leaks %q", message, banned)
		}
	}
	if regexp.MustCompile(`\b[0-9a-f]{40}\b`).MatchString(message) {
		t.Errorf("message %q contains a commit SHA", message)
	}
}

func TestPreviewBlueprintRequiresRepoAndBranch(t *testing.T) {
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
		GitFetcher: fakeBlueprintFetcher{},
	}
	if _, err := svc.PreviewBlueprint(context.Background(), "", "", "main", "", ""); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("missing repo: want ErrBadRequest, got %v", err)
	}
	if _, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "", "", ""); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("missing branch: want ErrBadRequest, got %v", err)
	}
}

func TestPreviewBlueprintNoFetcher(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	if _, err := svc.PreviewBlueprint(context.Background(), "", "https://github.com/a/app", "main", "", ""); !errors.Is(err, ErrBlueprintFetchUnavailable) {
		t.Errorf("nil fetcher: want ErrBlueprintFetchUnavailable, got %v", err)
	}
}

func TestPreviewBlueprintGraphQL(t *testing.T) {
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default"},
		GitFetcher: fakeBlueprintFetcher{contents: stackManifest, sha: "abc1234"},
	}
	schema := blueprintSchema(t, svc)
	res := graphql.Do(graphql.Params{
		Schema: schema,
		RequestString: `query {
			blueprintPreview(repo: "https://github.com/a/app", branch: "main") {
				found commitId error
				validation { valid plan { services databases totalActions } }
			}
		}`,
		Context: context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("graphql errors: %v", res.Errors)
	}
	data := res.Data.(map[string]any)["blueprintPreview"].(map[string]any)
	if data["found"] != true || data["commitId"] != "abc1234" {
		t.Errorf("graphql preview: got %+v", data)
	}
	validation, _ := data["validation"].(map[string]any)
	if validation == nil || validation["valid"] != true {
		t.Errorf("graphql preview validation: got %+v", validation)
	}
}

// --- ListBlueprints ---

func TestListBlueprintsNoStore(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	if _, err := svc.ListBlueprints(context.Background(), "tea-a"); !errors.Is(err, ErrBlueprintsUnavailable) {
		t.Errorf("ListBlueprints no store: want ErrBlueprintsUnavailable, got %v", err)
	}
}

func TestListBlueprintsScopedToTenant(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(
		store.Blueprint{ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app", Branch: "main", Status: "active", Name: "app"},
		store.Blueprint{ID: "blp-2", TenantID: "tea-b", Repo: "https://github.com/b/other", Branch: "main", Status: "active", Name: "other"},
	)
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	views, err := svc.ListBlueprints(ctx, "tea-a")
	if err != nil {
		t.Fatalf("ListBlueprints: %v", err)
	}
	if len(views) != 1 || views[0].ID != "blp-1" {
		t.Errorf("ListBlueprints: want [blp-1], got %+v", views)
	}
}

// codex r7 #11 — the stored manifest is the same private repository content
// PreviewBlueprint gates on can_view_sensitive, so blueprint get/list must
// not hand it to a plain viewer while keeping the metadata viewer-readable.
func TestBlueprintManifestGatedOnSensitiveRead(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	newService := func(allow map[string]bool) *Service {
		fs := newFakeBlueprintStore(store.Blueprint{
			ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
			Branch: "main", Manifest: stackManifest, Status: "active", Name: "app",
		})
		return &Service{
			Base:       &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws, Authz: &relationChecker{allow: allow}},
			Blueprints: fs,
		}
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	viewer := newService(map[string]bool{core.RelCanView: true})
	if v, err := viewer.GetBlueprintByID(ctx, "blp-1", "tea-a"); err != nil || v.Manifest != "" || v.Name != "app" {
		t.Errorf("viewer get = manifest %q name %q (%v), want blank manifest with metadata intact", v.Manifest, v.Name, err)
	}
	if vs, err := viewer.ListBlueprints(ctx, "tea-a"); err != nil || len(vs) != 1 || vs[0].Manifest != "" {
		t.Errorf("viewer list = %+v (%v), want one view with a blank manifest", vs, err)
	}

	developer := newService(map[string]bool{core.RelCanView: true, core.RelCanViewSensitive: true})
	if v, err := developer.GetBlueprintByID(ctx, "blp-1", "tea-a"); err != nil || v.Manifest != stackManifest {
		t.Errorf("developer get manifest = %q (%v), want the stored manifest", v.Manifest, err)
	}
	if vs, err := developer.ListBlueprints(ctx, "tea-a"); err != nil || len(vs) != 1 || vs[0].Manifest != stackManifest {
		t.Errorf("developer list = %+v (%v), want the stored manifest", vs, err)
	}
}

func TestListBlueprintsEmpty(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: newFakeBlueprintStore()}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	views, err := svc.ListBlueprints(ctx, "tea-a")
	if err != nil {
		t.Fatalf("ListBlueprints empty: %v", err)
	}
	if len(views) != 0 {
		t.Errorf("ListBlueprints empty: want [], got %+v", views)
	}
}

// --- SyncBlueprint ---

func TestSyncBlueprintNoStore(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	if _, err := svc.SyncBlueprint(context.Background(), "blp-1", "tea-a", "", "", nil); !errors.Is(err, ErrBlueprintsUnavailable) {
		t.Errorf("SyncBlueprint no store: want ErrBlueprintsUnavailable, got %v", err)
	}
}

func TestSyncBlueprintNotFound(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore()
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	// core.ErrNotFound, not store.ErrNotFound: since w6/m96 every blueprint verb
	// runs its store error through store.MapError, which is what turns a missing
	// row into a 404 on REST/GraphQL/MCP instead of a 500 "internal error".
	// MapError deliberately keeps the store error in the message (%v) rather
	// than the chain, so the core sentinel is the one callers match on.
	if _, err := svc.SyncBlueprint(ctx, "blp-missing", "tea-a", "", "", nil); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("SyncBlueprint missing id: want core.ErrNotFound, got %v", err)
	}
}

func TestSyncBlueprintReappliesManifest(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Path:     CanonicalBlueprintFilename,
		Manifest: stackManifest,
		Status:   "active",
		Name:     "app",
	})
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
		// w8/m36 t003: a Git-backed sync with no fetcher is a failure, so the
		// reapply path fetches the unchanged manifest through the seam.
		GitFetcher: fakeBlueprintFetcher{contents: stackManifest},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	res, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
	if err != nil {
		t.Fatalf("SyncBlueprint: %v", err)
	}
	if res.Blueprint.ID != "blp-1" {
		t.Errorf("SyncBlueprint: blueprint id = %q, want blp-1", res.Blueprint.ID)
	}
	// w8/m36 t002: the run is stamped with the resolved commit the bytes were
	// read at — never an empty or fabricated provenance.
	if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].CommitID != testCommitSHA {
		t.Errorf("SyncBlueprint run provenance = %+v, want one run at %q", fs.insertedSyncs, testCommitSHA)
	}
	if len(res.Stack.Services) == 0 {
		t.Errorf("SyncBlueprint: stack.services empty, expected stack to be deployed")
	}
}

func TestSyncBlueprintDoesNotApplyStoredManifestAfterInvalidGitUpdate(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Path:     CanonicalBlueprintFilename,
		Manifest: stackManifest,
		Status:   "active",
		Name:     "app",
	})
	client := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints: fs,
		GitFetcher: fakeBlueprintFetcher{contents: `
services:
  - name: app
    type: web
    runtime: image
    image: {url: nginx:latest}
    buildCommand: make
`},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("SyncBlueprint invalid fetched manifest: want ErrBadRequest, got %v", err)
	}
	if stored := fs.blueprints["blp-1"]; stored.Manifest != stackManifest || stored.Status != "active" {
		t.Errorf("invalid fetched manifest mutated stored blueprint: %+v", stored)
	}
	var apps appv1alpha1.AppList
	if err := client.List(ctx, &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("invalid fetched manifest applied stored blueprint: got %d Apps", len(apps.Items))
	}
}

// TestBlueprintCoreEntrypointsRefuseUnsupportedManifestBeforeWrites keeps the
// strict compiler as the one boundary for every core Blueprint route. REST,
// GraphQL, and MCP exercise ValidateBlueprint in TestValidateFiveFormsCrossSurface;
// this test covers the remaining preview/create/deploy/manual-sync/Git-sync
// routes and asserts that none can fall back to an older manifest or mutate.
func TestBlueprintCoreEntrypointsRefuseUnsupportedManifestBeforeWrites(t *testing.T) {
	const unsupported = `services:
  - name: app
    type: web
    runtime: image
    image: {url: nginx:latest}
    pullRequestPreviewsEnabled: true
`
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Name:     "app",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Path:     CanonicalBlueprintFilename,
		Manifest: stackManifest,
		Status:   "active",
	})
	client := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints: fs,
		GitFetcher: fakeBlueprintFetcher{contents: unsupported, sha: "invalid-sha"},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	validation, err := svc.ValidateBlueprint(ctx, "tea-a", unsupported, "")
	if err != nil || validation.Valid || len(validation.Errors) != 1 || validation.Errors[0].Code != "BLUEPRINT_CAPABILITY_UNSUPPORTED" {
		t.Fatalf("ValidateBlueprint unsupported = %+v, %v", validation, err)
	}
	preview, err := svc.PreviewBlueprint(ctx, "tea-a", "https://github.com/a/app", "main", "", "")
	if err != nil || !preview.Found || preview.Validation == nil || preview.Validation.Valid {
		t.Fatalf("PreviewBlueprint unsupported = %+v, %v", preview, err)
	}

	cases := []struct {
		name string
		run  func() error
	}{
		{
			name: "deploy",
			run: func() error {
				_, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Repo: "https://github.com/a/app", Branch: "main", Manifest: unsupported})
				return err
			},
		},
		{
			name: "create",
			run: func() error {
				_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"})
				return err
			},
		},
		{
			name: "manual sync",
			run: func() error {
				_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", unsupported, "", nil)
				return err
			},
		},
		{
			name: "Git sync",
			run: func() error {
				_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
				return err
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if err := test.run(); !errors.Is(err, core.ErrBadRequest) {
				t.Fatalf("%s accepted unsupported Blueprint: %v", test.name, err)
			}
		})
	}

	if stored := fs.blueprints["blp-1"]; stored.Manifest != stackManifest || stored.Status != "active" {
		t.Errorf("unsupported Blueprint mutated stored record: %+v", stored)
	}
	if len(fs.blueprints) != 1 {
		t.Errorf("unsupported Blueprint created a record: %d stored", len(fs.blueprints))
	}
	var apps appv1alpha1.AppList
	if err := client.List(ctx, &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("unsupported Blueprint created %d Apps", len(apps.Items))
	}
}

// --- w8/m36 t003/t004: Git-backed sync fails without falling back ---

// A Git-backed sync whose source cannot be fetched fails with zero workload
// mutations: the stored manifest is preserved, nothing is applied, and the
// attempt terminates in history with its sanitized reason (t003+t004).
func TestSyncBlueprintFetchFailureRecordsErrorRun(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	client := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints: fs,
		GitFetcher: fakeBlueprintFetcher{err: fmt.Errorf("github: file %q not found at ref %q: %w",
			"render.yaml", strings.Repeat("a", 40), &github.APIError{Status: 404})},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
	if err == nil {
		t.Fatal("SyncBlueprint unreachable source: want error, got success")
	}
	if stored := fs.blueprints["blp-1"]; stored.Manifest != stackManifest || stored.Status != "active" {
		t.Errorf("failed fetch mutated the stored blueprint: %+v", stored)
	}
	var apps appv1alpha1.AppList
	if err := client.List(ctx, &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("failed fetch applied %d Apps; want zero mutations", len(apps.Items))
	}
	if len(fs.insertedSyncs) != 1 {
		t.Fatalf("inserted runs = %d, want the one failed attempt", len(fs.insertedSyncs))
	}
	failed := fs.insertedSyncs[0]
	if failed.State != store.BlueprintSyncStateError {
		t.Fatalf("failed sync run state = %q, want error", failed.State)
	}
	// w2/m97 t003: the recorded message is "<reason>: <sentence>" — a stable
	// machine-keyable token plus prose — and carries neither the upstream
	// vocabulary nor the pinned commit SHA, both of which used to land here.
	msg := failed.ErrorMessage
	if msg == nil {
		t.Fatal("failed sync run recorded no error message")
	}
	code, sentence, ok := strings.Cut(*msg, ": ")
	if !ok || BlueprintPreviewReason(code) != BlueprintFetchFileNotFound {
		t.Fatalf("recorded message = %q, want a leading %q token", *msg, BlueprintFetchFileNotFound)
	}
	if sentence != "The Blueprint file was not found on the branch." {
		t.Errorf("sentence = %q, want the file_not_found sentence, which repeats neither the path nor the branch", sentence)
	}
	assertNoUpstreamLeak(t, *msg, strings.Repeat("a", 40))
}

// A Git-backed sync with no fetcher configured fails rather than silently
// applying the stored manifest (t003).
func TestSyncBlueprintWithoutFetcherFailsGitBackedSync(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	client := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints: fs,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil)
	if !errors.Is(err, ErrBlueprintFetchUnavailable) {
		t.Fatalf("Git-backed sync without fetcher: want ErrBlueprintFetchUnavailable, got %v", err)
	}
	var apps appv1alpha1.AppList
	if err := client.List(ctx, &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("unavailable fetcher applied %d Apps; want zero mutations", len(apps.Items))
	}
	if len(fs.insertedSyncs) != 1 || fs.insertedSyncs[0].State != store.BlueprintSyncStateError {
		t.Fatalf("inserted runs = %+v, want the one failed attempt", fs.insertedSyncs)
	}
}

// A failed run insertion blocks every workload side effect: no App,
// datastore, grouping, environment, or ownership mutation without a recorded
// attempt (t004).
func TestSyncBlueprintFailedRunInsertBlocksApply(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	fs.insertSyncErr = errors.New("blueprints store unavailable")
	client := fakeClient()
	svc := &Service{
		Base:       &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints: fs,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	if _, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", stackManifest, "", nil); err == nil {
		t.Fatal("SyncBlueprint with failing run insert: want error, got success")
	}
	if stored := fs.blueprints["blp-1"]; stored.Manifest != stackManifest {
		t.Errorf("blocked sync mutated the stored manifest: %+v", stored)
	}
	var apps appv1alpha1.AppList
	if err := client.List(ctx, &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("blocked sync applied %d Apps; want zero mutations", len(apps.Items))
	}
}

// A failed completion write is not reported as verified success — even though
// the apply itself went through (t004).
func TestSyncBlueprintFailedCompletionWriteIsError(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	fs.updateSyncErr = errors.New("blueprints store unavailable")
	client := fakeClient()
	svc := &Service{
		Base:          &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", stackManifest, "", nil)
	if err == nil || !strings.Contains(err.Error(), "record completion") {
		t.Fatalf("SyncBlueprint with failing completion write: want record-completion error, got %v", err)
	}
}

// Explicit supplied-manifest sync stays usable and never claims a Git commit
// it did not consume (t003).
func TestSyncBlueprintSuppliedManifestClaimsNoCommit(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs, DomainTraffic: allowDomainTraffic{}}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	if _, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", stackManifest, "", nil); err != nil {
		t.Fatalf("SyncBlueprint supplied manifest: %v", err)
	}
	if len(fs.insertedSyncs) != 1 {
		t.Fatalf("inserted runs = %d, want 1", len(fs.insertedSyncs))
	}
	if got := fs.insertedSyncs[0].CommitID; got != "" {
		t.Fatalf("supplied-manifest run commit = %q, want no claimed commit", got)
	}
}

// Implicit canonical/legacy discovery resolves once and probes both filenames
// at that one revision — never two independently moving branch tips (t002).
type pinCountingFetcher struct {
	fakeBlueprintFetcher
	resolves int
	refs     []string
}

func (f *pinCountingFetcher) ResolveBlueprintCommit(ctx context.Context, ws, repo, branch string) (string, error) {
	f.resolves++
	return f.fakeBlueprintFetcher.ResolveBlueprintCommit(ctx, ws, repo, branch)
}

func (f *pinCountingFetcher) FetchBlueprintFileAtCommit(ctx context.Context, ws, repo, commit, filePath string) (string, error) {
	f.refs = append(f.refs, commit)
	return f.fakeBlueprintFetcher.FetchBlueprintFileAtCommit(ctx, ws, repo, commit, filePath)
}

func TestBlueprintDiscoveryPinsOneRevision(t *testing.T) {
	ctx := context.Background()
	fetcher := &pinCountingFetcher{fakeBlueprintFetcher: fakeBlueprintFetcher{contents: "canonical"}}
	contents, sha, filePath, err := discoverBlueprintFile(ctx, fetcher, "ws", "https://github.com/a/app", "main", "")
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if contents != "canonical" || sha != testCommitSHA || filePath != CanonicalBlueprintFilename {
		t.Fatalf("discover = %q %q %q, want canonical at the pinned commit", contents, sha, filePath)
	}
	if fetcher.resolves != 1 {
		t.Fatalf("discover resolved %d times, want exactly 1 pinned resolution", fetcher.resolves)
	}
	for _, ref := range fetcher.refs {
		if ref != testCommitSHA {
			t.Fatalf("discover probed ref %q, want every probe at %q", ref, testCommitSHA)
		}
	}
	if len(fetcher.refs) != 2 {
		t.Fatalf("discover probed %d files, want both filenames checked for ambiguity", len(fetcher.refs))
	}

	files := blueprintFilesFetcher{CanonicalBlueprintFilename: "c", LegacyBlueprintFilename: "l"}
	if _, _, _, err := discoverBlueprintFile(ctx, files, "ws", "https://github.com/a/app", "main", ""); !errors.Is(err, ErrBlueprintFilenameAmbiguous) {
		t.Fatalf("both filenames present: want ErrBlueprintFilenameAmbiguous, got %v", err)
	}
}

// --- w8/m37 lifecycle consistency ---

// TestBlueprintDisconnectedReadsAsAbsent pins t001: after disconnect, list
// and ordinary by-ID reads agree on absence, and update/sync/disconnect on
// the old ID cause zero mutations without restoring the record.
func TestBlueprintDisconnectedReadsAsAbsent(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true,
	})
	client := fakeClient()
	svc := &Service{
		Base:          &core.Base{Client: client, Namespace: "default", Workspace: ws},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
		GitFetcher:    fakeBlueprintFetcher{contents: stackManifest},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	if err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a"); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if _, err := svc.GetBlueprintByID(ctx, "blp-1", "tea-a"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("get disconnected = %v, want not-found", err)
	}
	if vs, err := svc.ListBlueprints(ctx, "tea-a"); err != nil || len(vs) != 0 {
		t.Errorf("list after disconnect = %v %v, want empty", vs, err)
	}
	newName := "renamed"
	if _, err := svc.UpdateBlueprint(ctx, "blp-1", "tea-a", UpdateBlueprintRequest{Name: &newName}); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("update disconnected = %v, want not-found", err)
	}
	if _, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("sync disconnected = %v, want not-found", err)
	}
	if err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("second disconnect = %v, want not-found", err)
	}
	// Zero mutations, no resurrection, resources retained (none created here,
	// none deleted anywhere).
	if stored := fs.blueprints["blp-1"]; stored.Status != "disconnected" {
		t.Errorf("stored status = %q, want disconnected", stored.Status)
	}
	var apps appv1alpha1.AppList
	if err := client.List(ctx, &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("disconnected-ID operations applied %d Apps", len(apps.Items))
	}
	if len(fs.insertedSyncs) != 0 {
		t.Errorf("disconnected-ID sync recorded %d runs, want none", len(fs.insertedSyncs))
	}
}

// TestBlueprintRecreationFencesOldExecution pins w8/m37 t001/t003 under
// w8/m153's identity rule: a create after a disconnect is a new Blueprint with
// its own id and generation, the disconnected row is never re-established, and
// nothing admitted before the disconnect can complete or apply again.
func TestBlueprintRecreationFencesOldExecution(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore()
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
		GitFetcher:    fakeBlueprintFetcher{contents: stackManifest},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
	create := CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"}

	first, err := svc.CreateBlueprint(ctx, "tea-a", create)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := svc.DisconnectBlueprint(ctx, first.ID, "tea-a"); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	second, err := svc.CreateBlueprint(ctx, "tea-a", create)
	if err != nil {
		t.Fatalf("create after the disconnect: %v", err)
	}
	if second.ID == first.ID {
		t.Fatalf("create after the disconnect reused the disconnected row %q", first.ID)
	}
	if stored := fs.blueprints[first.ID]; stored.Status != "disconnected" {
		t.Fatalf("the disconnected row reads %q after the new create, want it left disconnected", stored.Status)
	}
	// The pre-disconnect run cannot complete anything anymore, under its own
	// generation or any other: its Blueprint is gone for good.
	completedAt := time.Now().UTC()
	firstRun := fs.insertedSyncs[0]
	for _, generation := range []int64{firstRun.ExecutionGeneration, fs.blueprints[first.ID].ExecutionGeneration} {
		if _, err := fs.CompleteBlueprintSync(ctx, first.ID, "tea-a", firstRun.ID, generation, store.BlueprintSyncStateSuccess, completedAt, nil); !errors.Is(err, store.ErrBlueprintSyncBusy) {
			t.Fatalf("completion on the disconnected Blueprint at generation %d = %v, want busy", generation, err)
		}
	}
	// Nor can it complete against the new Blueprint, which never admitted it.
	if _, err := fs.CompleteBlueprintSync(ctx, second.ID, "tea-a", firstRun.ID, firstRun.ExecutionGeneration, store.BlueprintSyncStateSuccess, completedAt, nil); !errors.Is(err, store.ErrBlueprintSyncBusy) {
		t.Fatalf("the old run completing against the new Blueprint = %v, want busy", err)
	}
	// A terminal run cannot be resurrected by completing it again.
	lastRun := fs.insertedSyncs[len(fs.insertedSyncs)-1]
	if lastRun.BlueprintID != second.ID {
		t.Fatalf("the new create's run belongs to %q, want the new Blueprint %q", lastRun.BlueprintID, second.ID)
	}
	if _, err := fs.CompleteBlueprintSync(ctx, second.ID, "tea-a", lastRun.ID, lastRun.ExecutionGeneration, store.BlueprintSyncStateSuccess, completedAt, nil); !errors.Is(err, store.ErrBlueprintSyncBusy) {
		t.Fatalf("second completion of a terminal run = %v, want busy", err)
	}
	if stored := fs.blueprints[second.ID]; stored.Status == "disconnected" {
		t.Fatalf("the new blueprint reads disconnected")
	}
}

// admissionBarrierStore keeps each admitted apply active until all competing
// admission decisions finish. Otherwise a delayed racer can start after the
// first apply completes and legitimately win a second, sequential admission.
type admissionBarrierStore struct {
	*fakeBlueprintStore
	attempts sync.WaitGroup
}

func (s *admissionBarrierStore) AdmitBlueprintSyncRun(ctx context.Context, blueprintID, tenantID string, run store.BlueprintSync) (store.Blueprint, store.BlueprintSync, error) {
	b, admitted, err := s.fakeBlueprintStore.AdmitBlueprintSyncRun(ctx, blueprintID, tenantID, run)
	s.attempts.Done()
	s.attempts.Wait()
	return b, admitted, err
}

// TestSyncAdmissionRaceAdmitsOne pins t002: N replicas racing one Blueprint
// admit exactly one apply; every loser gets the coded busy conflict and
// applies nothing.
func TestSyncAdmissionRaceAdmitsOne(t *testing.T) {
	const racers = 8
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true,
	})
	barrier := &admissionBarrierStore{fakeBlueprintStore: fs}
	barrier.attempts.Add(racers)
	newSvc := func() *Service {
		return &Service{
			Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
			Blueprints:    barrier,
			DomainTraffic: allowDomainTraffic{},
		}
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	var wg sync.WaitGroup
	wins := make(chan error, racers)
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := newSvc().SyncBlueprint(ctx, "blp-1", "tea-a", stackManifest, "", nil)
			wins <- err
		}()
	}
	wg.Wait()
	close(wins)
	var succeeded, busy int
	for err := range wins {
		if err == nil {
			succeeded++
			continue
		}
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == "BLUEPRINT_SYNC_BUSY" {
			busy++
			continue
		}
		t.Fatalf("racer error = %v, want success or BLUEPRINT_SYNC_BUSY", err)
	}
	if succeeded != 1 || busy != racers-1 {
		t.Fatalf("race: %d wins + %d busy, want exactly 1 win and %d busy", succeeded, busy, racers-1)
	}
}

// TestDisconnectBusyDuringActiveApply pins t003: disconnect while an admitted
// apply still owns the claim refuses with the coded busy conflict, and the
// row is untouched.
func TestDisconnectBusyDuringActiveApply(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true,
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	if _, _, err := fs.AdmitBlueprintSyncRun(ctx, "blp-1", "tea-a", store.BlueprintSync{State: store.BlueprintSyncStateRunning, StartedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("admit: %v", err)
	}
	err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_SYNC_BUSY" {
		t.Fatalf("disconnect during apply = %v, want BLUEPRINT_SYNC_BUSY", err)
	}
	if stored := fs.blueprints["blp-1"]; stored.Status == "disconnected" {
		t.Fatalf("busy disconnect still disconnected the row")
	}
}

// TestStaleCompletionFencedAfterDisconnect pins t002/t003: once a disconnect
// settles a stale claim, the old run's late completion cannot overwrite the
// disconnected row.
func TestStaleCompletionFencedAfterDisconnect(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true,
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, run, err := fs.AdmitBlueprintSyncRun(ctx, "blp-1", "tea-a", store.BlueprintSync{
		State: store.BlueprintSyncStateRunning, StartedAt: time.Now().UTC().Add(-2 * store.BlueprintRunRecoveryBound),
	})
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	// The claim is stale, so disconnect settles it inline and proceeds.
	if err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a"); err != nil {
		t.Fatalf("disconnect with stale claim: %v", err)
	}
	completedAt := time.Now().UTC()
	if _, err := fs.CompleteBlueprintSync(ctx, "blp-1", "tea-a", run.ID, run.ExecutionGeneration, store.BlueprintSyncStateSuccess, completedAt, nil); !errors.Is(err, store.ErrBlueprintSyncBusy) {
		t.Fatalf("late completion after disconnect = %v, want busy", err)
	}
	if stored := fs.blueprints["blp-1"]; stored.Status != "disconnected" {
		t.Fatalf("late completion resurrected status to %q", stored.Status)
	}
}

// TestOwnershipStampSkippedAfterDisconnect pins t003: a fenced run's late
// ownership stamp lands nowhere once authority moved on.
func TestOwnershipStampSkippedAfterDisconnect(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true, ExecutionGeneration: 7,
		ActiveRunID: "bsr-current",
	})
	cl := fakeClient()
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
	mkApp := func(name string) {
		a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-a"},
		}}
		if err := cl.Create(ctx, a); err != nil {
			t.Fatalf("create app %s: %v", name, err)
		}
	}
	mkApp("web")
	mkApp("api")

	st := parsedStack{services: []parsedService{{req: CreateRequest{Name: "web"}}}}
	if err := svc.stampBlueprintOwnership(ctx, "blp-1", 7, "bsr-current", st, appliedAs(store.BlueprintClaimService, "web", "web"), true, svc.newWorkspaceSnapshot(ctx)); err != nil {
		t.Fatalf("current-generation stamp: %v", err)
	}
	var web appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &web); err != nil {
		t.Fatalf("get web: %v", err)
	}
	if web.Labels[core.LabelBlueprint] != "blp-1" {
		t.Fatalf("current-generation stamp did not land (control case)")
	}

	stale := parsedStack{services: []parsedService{{req: CreateRequest{Name: "api"}}}}
	if err := svc.stampBlueprintOwnership(ctx, "blp-1", 6, "bsr-old", stale, appliedAs(store.BlueprintClaimService, "api", "api"), true, svc.newWorkspaceSnapshot(ctx)); err == nil {
		t.Fatalf("superseded-generation stamp returned nil, want BLUEPRINT_SYNC_BUSY")
	}
	var api appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "api"}, &api); err != nil {
		t.Fatalf("get api: %v", err)
	}
	if api.Labels[core.LabelBlueprint] != "" {
		t.Fatalf("superseded-generation stamp landed on api")
	}
	if err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a"); err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if err := svc.stampBlueprintOwnership(ctx, "blp-1", 7, "bsr-current", stale, appliedAs(store.BlueprintClaimService, "api", "api"), true, svc.newWorkspaceSnapshot(ctx)); err == nil {
		t.Fatalf("post-disconnect stamp returned nil, want BLUEPRINT_SYNC_BUSY")
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "api"}, &api); err != nil {
		t.Fatalf("get api: %v", err)
	}
	if api.Labels[core.LabelBlueprint] != "" {
		t.Fatalf("post-disconnect stamp landed on api")
	}
}

// stageGateStore pauses one sync inside staging so the test can change
// settings mid-run deterministically (no sleeps): the gate opens after the
// settings write.
type stageGateStore struct {
	*fakeBlueprintStore
	entered chan struct{}
	proceed chan struct{}
	once    sync.Once
}

func (s *stageGateStore) StageBlueprintManifest(ctx context.Context, id, tenantID string, generation int64, runID, manifest string) (store.Blueprint, error) {
	s.once.Do(func() { close(s.entered) })
	<-s.proceed
	return s.fakeBlueprintStore.StageBlueprintManifest(ctx, id, tenantID, generation, runID, manifest)
}

// TestSettingsChangeDuringRunPreserved pins t005: a name/autoSync change made
// mid-run survives completion, and success with auto-sync now off projects
// paused rather than re-enabling automation.
func TestSettingsChangeDuringRunPreserved(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true,
	})
	gated := &stageGateStore{fakeBlueprintStore: fs, entered: make(chan struct{}), proceed: make(chan struct{})}
	release := sync.OnceFunc(func() { close(gated.proceed) })
	t.Cleanup(release)
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints:    gated,
		DomainTraffic: allowDomainTraffic{},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	done := make(chan error, 1)
	go func() {
		_, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", stackManifest, "", nil)
		done <- err
	}()
	select {
	case <-gated.entered:
	case err := <-done:
		t.Fatalf("sync stopped before staging: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("sync did not reach staging")
	}
	newName := "renamed-mid-run"
	autoOff := false
	if _, err := svc.UpdateBlueprint(ctx, "blp-1", "tea-a", UpdateBlueprintRequest{Name: &newName, AutoSync: &autoOff}); err != nil {
		t.Fatalf("mid-run settings update: %v", err)
	}
	release()
	if err := <-done; err != nil {
		t.Fatalf("sync with mid-run settings change: %v", err)
	}
	stored := fs.blueprints["blp-1"]
	if stored.Name != newName || stored.AutoSync {
		t.Fatalf("stored settings = %q autoSync=%v, want the mid-run change preserved", stored.Name, stored.AutoSync)
	}
	if stored.Manifest != stackManifest {
		t.Fatalf("sync did not stage its manifest")
	}
	if stored.Status != store.BlueprintStatusPaused {
		t.Fatalf("stored status = %q, want paused (auto-sync off at completion)", stored.Status)
	}
}

// TestBusyCodeAcrossAdapters pins t002/t006: one coded BLUEPRINT_SYNC_BUSY
// conflict answers on REST (409 + code), GraphQL (extensions code), and MCP
// (actionable tool error).
func TestBusyCodeAcrossAdapters(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	newFixture := func() *fakeBlueprintStore {
		return newFakeBlueprintStore(store.Blueprint{
			ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
			Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
			Status: "active", Name: "app", AutoSync: true,
		})
	}
	newSvc := func(fs *fakeBlueprintStore) *Service {
		return &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
	holdClaim := func(t *testing.T, fs *fakeBlueprintStore) {
		t.Helper()
		if _, _, err := fs.AdmitBlueprintSyncRun(ctx, "blp-1", "tea-a", store.BlueprintSync{State: store.BlueprintSyncStateRunning, StartedAt: time.Now().UTC()}); err != nil {
			t.Fatalf("admit claim: %v", err)
		}
	}

	t.Run("REST", func(t *testing.T) {
		fs := newFixture()
		holdClaim(t, fs)
		mux := http.NewServeMux()
		newSvc(fs).RegisterREST(mux)
		body := `{"ownerId":"tea-a","bexYaml":"services: []"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/blueprints/blp-1/sync", strings.NewReader(body))
		req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-a", Method: "oauth2"}))
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("busy sync => 409, got %d: %s", rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), "BLUEPRINT_SYNC_BUSY") {
			t.Fatalf("busy body lacks the code: %s", rec.Body)
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		fs := newFixture()
		holdClaim(t, fs)
		schema := blueprintSchema(t, newSvc(fs))
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString: `mutation { syncBlueprint(id: "blp-1", ownerId: "tea-a", bexYaml: "services: []") { blueprint { id } } }`})
		if len(res.Errors) == 0 {
			t.Fatalf("busy sync: want GraphQL error, got %+v", res.Data)
		}
		if code := res.Errors[0].Extensions["code"]; code != "BLUEPRINT_SYNC_BUSY" {
			t.Fatalf("GraphQL extensions.code = %v, want BLUEPRINT_SYNC_BUSY (%v)", code, res.Errors)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		fs := newFixture()
		holdClaim(t, fs)
		svc := newSvc(fs)
		mcpCtx := core.WithWorkspace(ctx, "tea-a")
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		serverT, clientT := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(mcpCtx, serverT, nil); err != nil {
			t.Fatalf("server connect: %v", err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(mcpCtx, clientT, nil)
		if err != nil {
			t.Fatalf("client connect: %v", err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		res, err := cs.CallTool(mcpCtx, &mcp.CallToolParams{
			Name:      "sync_blueprint",
			Arguments: map[string]any{"id": "blp-1", "bexYaml": "services: []"},
		})
		if err != nil {
			t.Fatalf("transport error: %v", err)
		}
		if !res.IsError {
			t.Fatalf("busy sync: want tool error, got %+v", res)
		}
	})
}

// TestBlueprintRecovererSettlesAbandoned pins t004: process loss after
// admission (and during apply) settles to error with a retry instruction;
// live runs, newer generations, and disconnected rows are preserved.
func TestBlueprintRecovererSettlesAbandoned(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC()
	old := now.Add(-store.BlueprintRunRecoveryBound - time.Hour)
	recent := now.Add(-time.Minute)
	fs := newFakeBlueprintStore(
		store.Blueprint{ID: "blp-1", TenantID: "tea-a", Status: "active", Name: "old"},
		store.Blueprint{ID: "blp-2", TenantID: "tea-a", Status: "active", Name: "live"},
		store.Blueprint{ID: "blp-3", TenantID: "tea-a", Status: "disconnected", Name: "gone", ExecutionGeneration: 9},
	)
	_, oldRun, err := fs.AdmitBlueprintSyncRun(ctx, "blp-1", "tea-a", store.BlueprintSync{State: store.BlueprintSyncStateRunning, StartedAt: old})
	if err != nil {
		t.Fatalf("admit old: %v", err)
	}
	if _, _, err := fs.AdmitBlueprintSyncRun(ctx, "blp-2", "tea-a", store.BlueprintSync{State: store.BlueprintSyncStateRunning, StartedAt: recent}); err != nil {
		t.Fatalf("admit live: %v", err)
	}
	// A stale running run on a disconnected row (pre-fencing leftover): the
	// run settles, the row is never touched.
	staleOrphan, err := fs.InsertBlueprintSync(ctx, store.BlueprintSync{
		BlueprintID: "blp-3", State: store.BlueprintSyncStateRunning, StartedAt: old, ExecutionGeneration: 5,
	})
	if err != nil {
		t.Fatalf("insert orphan: %v", err)
	}
	r := &BlueprintRecoverer{Store: fs, Now: func() time.Time { return now }}
	r.recoverOnce(ctx)

	if run := fs.syncs[oldRun.ID]; run.State != store.BlueprintSyncStateError || run.ErrorMessage == nil ||
		!strings.Contains(*run.ErrorMessage, "new sync to retry") {
		t.Fatalf("abandoned run = %+v, want error with retry instruction", run)
	}
	if b := fs.blueprints["blp-1"]; b.Status != store.BlueprintStatusError || b.ActiveRunID != "" {
		t.Fatalf("abandoned blueprint = %+v, want error with released claim", b)
	}
	if b := fs.blueprints["blp-1"]; b.ExecutionGeneration != oldRun.ExecutionGeneration+1 {
		t.Fatalf("abandon did not bump generation: got %d want %d", b.ExecutionGeneration, oldRun.ExecutionGeneration+1)
	}
	liveCount := 0
	for _, run := range fs.syncs {
		if run.BlueprintID == "blp-2" {
			liveCount++
			if run.State != store.BlueprintSyncStateRunning {
				t.Fatalf("live run settled: %+v", run)
			}
		}
	}
	if liveCount != 1 {
		t.Fatalf("live runs = %d, want 1 untouched", liveCount)
	}
	if run := fs.syncs[staleOrphan.ID]; run.State != store.BlueprintSyncStateError {
		t.Fatalf("orphan run = %+v, want settled error", run)
	}
	if b := fs.blueprints["blp-3"]; b.Status != "disconnected" || b.ExecutionGeneration != 9 {
		t.Fatalf("disconnected row touched by recovery: %+v", b)
	}
	// Second sweep is a no-op (idempotent): nothing left to settle.
	r.recoverOnce(ctx)
	if run := fs.syncs[oldRun.ID]; run.State != store.BlueprintSyncStateError {
		t.Fatalf("second sweep changed settled run: %+v", run)
	}
}

// TestPausedApplyAssertsAfterAbandon pins w8/m39: a worker paused between
// mutation families cannot start the next write or restamp ownership after
// recovery retires its claim.
func TestPausedApplyAssertsAfterAbandon(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app", AutoSync: true,
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	old := time.Now().UTC().Add(-store.BlueprintRunRecoveryBound - time.Hour)
	b, run, err := fs.AdmitBlueprintSyncRun(ctx, "blp-1", "tea-a", store.BlueprintSync{
		State: store.BlueprintSyncStateRunning, StartedAt: old,
	})
	if err != nil {
		t.Fatalf("admit: %v", err)
	}
	req := DeployRequest{
		BlueprintID: b.ID, BlueprintGeneration: b.ExecutionGeneration, BlueprintRunID: run.ID,
	}
	if err := svc.requireBlueprintExecution(ctx, req); err != nil {
		t.Fatalf("assert while owning: %v", err)
	}

	settled, err := fs.AbandonBlueprintSync(ctx, run.ID, time.Now().UTC(), store.BlueprintRunInterruptedReason)
	if err != nil || !settled {
		t.Fatalf("abandon = (%v, %v)", settled, err)
	}
	if err := svc.requireBlueprintExecution(ctx, req); err == nil {
		t.Fatalf("assert after abandon = nil, want BLUEPRINT_SYNC_BUSY")
	} else {
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_SYNC_BUSY" {
			t.Fatalf("assert after abandon = %v, want BLUEPRINT_SYNC_BUSY", err)
		}
	}

	st := parsedStack{services: []parsedService{{req: CreateRequest{Name: "web"}}}}
	mkApp := func(name string) {
		a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: "default",
			Labels: map[string]string{core.LabelTenant: "tea-a"},
		}}
		if err := svc.Client.Create(ctx, a); err != nil {
			t.Fatalf("create app %s: %v", name, err)
		}
	}
	mkApp("web")
	if err := svc.stampBlueprintOwnership(ctx, b.ID, run.ExecutionGeneration, run.ID, st, appliedAs(store.BlueprintClaimService, "web", "web"), true, svc.newWorkspaceSnapshot(ctx)); err == nil {
		t.Fatalf("abandoned run stamp returned nil, want BLUEPRINT_SYNC_BUSY")
	}
	var web appv1alpha1.App
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &web); err != nil {
		t.Fatalf("get web: %v", err)
	}
	if web.Labels[core.LabelBlueprint] != "" {
		t.Fatalf("abandoned run restamped ownership")
	}

	// Successor admits under a fresh generation; the retired worker still cannot write.
	b2, run2, err := fs.AdmitBlueprintSyncRun(ctx, "blp-1", "tea-a", store.BlueprintSync{
		State: store.BlueprintSyncStateRunning, StartedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("successor admit: %v", err)
	}
	if err := svc.requireBlueprintExecution(ctx, req); err == nil {
		t.Fatalf("retired worker assert succeeded against successor claim")
	}
	succ := DeployRequest{BlueprintID: b2.ID, BlueprintGeneration: b2.ExecutionGeneration, BlueprintRunID: run2.ID}
	if err := svc.requireBlueprintExecution(ctx, succ); err != nil {
		t.Fatalf("successor assert: %v", err)
	}
}

func TestSyncBlueprintReplacesManifest(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Manifest: stackManifest,
		Status:   "active",
		Name:     "app",
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	const newManifest = `
services:
  - name: freshsvc
    type: web
    runtime: image
    image: {url: "nginx:latest"}
`
	res, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", newManifest, "", nil)
	if err != nil {
		t.Fatalf("SyncBlueprint replace: %v", err)
	}
	// Manifest should be updated in the store.
	stored := fs.blueprints["blp-1"]
	if stored.Manifest != newManifest {
		t.Errorf("SyncBlueprint: stored manifest not updated")
	}
	if len(res.Stack.Services) == 0 {
		t.Errorf("SyncBlueprint replace: stack.services empty")
	}
}

// w6/m50 t001/t007: runSync (shared by manual SyncBlueprint and the
// webhook-triggered auto-sync) used to compute the real apply error and then
// discard it before UpdateBlueprintSync. groupedManifest compiles and passes
// the dry-run action plan cleanly (proven by TestBlueprintGroupingQuotaRefusesWithCodedError)
// but fails inside deployParsedStack's real grouping-apply step because no
// BlueprintGroups store is wired here — an error that only surfaces after the
// running sync row has already been inserted, exactly like a real quota hit
// or datastore-rename failure would.
func TestSyncBlueprintPersistsFailureReason(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Manifest: stackManifest,
		Status:   "active",
		Name:     "app",
	})
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	if _, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", groupedManifest, "", nil); !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("SyncBlueprint grouped manifest without BlueprintGroups: want ErrWorkspacesUnavailable, got %v", err)
	}
	if fs.lastSyncUpdate.State != store.BlueprintSyncStateError {
		t.Fatalf("failed sync run state = %q, want %q", fs.lastSyncUpdate.State, store.BlueprintSyncStateError)
	}
	if fs.lastSyncUpdate.ErrorMessage == nil || *fs.lastSyncUpdate.ErrorMessage == "" {
		t.Fatalf("failed sync run ErrorMessage = %v, want a non-empty reason", fs.lastSyncUpdate.ErrorMessage)
	}

	// A successful sync leaves the run's error message nil.
	if _, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", stackManifest, "", nil); err != nil {
		t.Fatalf("SyncBlueprint valid manifest: %v", err)
	}
	if fs.lastSyncUpdate.State != store.BlueprintSyncStateSuccess || fs.lastSyncUpdate.ErrorMessage != nil {
		t.Fatalf("successful sync run = %+v, want success state with nil error", fs.lastSyncUpdate)
	}
}

// CreateBlueprint's own initial-sync path (a separate call site from runSync)
// gets the identical treatment: the Git-fetched manifest passes compile +
// action-plan preflight, then fails for real inside deployParsedStack once a
// sync run row already exists.
func TestCreateBlueprintPersistsFailureReason(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore()
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints: fs,
		GitFetcher: fakeBlueprintFetcher{contents: groupedManifest, sha: "deadbeef"},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	_, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/a/app", Branch: "main"})
	if !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("CreateBlueprint grouped manifest without BlueprintGroups: want ErrWorkspacesUnavailable, got %v", err)
	}
	if fs.lastSyncUpdate.State != store.BlueprintSyncStateError {
		t.Fatalf("initial sync run state = %q, want %q", fs.lastSyncUpdate.State, store.BlueprintSyncStateError)
	}
	if fs.lastSyncUpdate.ErrorMessage == nil || *fs.lastSyncUpdate.ErrorMessage == "" {
		t.Fatalf("initial sync run ErrorMessage = %v, want a non-empty reason", fs.lastSyncUpdate.ErrorMessage)
	}
}

// --- upsertBlueprint (auto-registration) ---

func TestUpsertBlueprintAutoRegistersOnDeploy(t *testing.T) {
	fs := newFakeBlueprintStore()
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, Blueprints: fs}
	ctx := core.WithWorkspace(context.Background(), "tea-a")

	svc.upsertBlueprint(ctx, DeployRequest{
		Repo:     "https://github.com/bex/myapp.git",
		Branch:   "main",
		Manifest: stackManifest,
	})
	if len(fs.blueprints) != 1 {
		t.Fatalf("upsertBlueprint: want 1 blueprint, got %d", len(fs.blueprints))
	}
	for _, b := range fs.blueprints {
		if b.Name != "myapp" {
			t.Errorf("upsertBlueprint: name = %q, want myapp", b.Name)
		}
		if b.TenantID != "tea-a" {
			t.Errorf("upsertBlueprint: tenantID = %q, want tea-a", b.TenantID)
		}
		// w4/368: the registering deploy applied the manifest, so its apply
		// is recorded — the success run and the last-sync stamp the header
		// reads, instead of "In Sync" over an empty history forever.
		if b.LastSyncAt == nil {
			t.Errorf("upsertBlueprint: LastSyncAt not stamped by the registering deploy")
		}
	}
	if len(fs.insertedSyncs) != 1 {
		t.Fatalf("upsertBlueprint: want 1 recorded sync, got %d", len(fs.insertedSyncs))
	}
	if run := fs.insertedSyncs[0]; run.State != store.BlueprintSyncStateSuccess || run.CompletedAt == nil {
		t.Errorf("recorded sync = %+v, want a completed success run", run)
	}
}

func TestUpsertBlueprintNoopWithoutRepo(t *testing.T) {
	fs := newFakeBlueprintStore()
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, Blueprints: fs}

	svc.upsertBlueprint(context.Background(), DeployRequest{Manifest: stackManifest})
	if len(fs.blueprints) != 0 {
		t.Errorf("upsertBlueprint without repo: should not store anything")
	}
}

// --- repoName ---

func TestRepoName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://github.com/bex/myapp", "myapp"},
		{"https://github.com/bex/myapp.git", "myapp"},
		{"git@github.com:bex/repo.git", "repo"},
		{"https://github.com/bex/stack/", "stack"},
	}
	for _, c := range cases {
		if got := repoName(c.in); got != c.want {
			t.Errorf("repoName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// --- REST adapter ---

func TestRESTValidateBlueprint(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := fmt.Sprintf(`{"bexYaml":%q}`, stackManifest)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/blueprints/validate", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("validate valid => 200, got %d: %s", rec.Code, rec.Body)
	}
	var out BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !out.Valid {
		t.Errorf("validate valid manifest: want valid=true, got %+v", out)
	}
	if out.Plan == nil || out.Plan.Mode != "current_state" || len(out.Plan.Actions) != 4 {
		t.Errorf("REST validation action plan = %+v, want four current-state actions", out.Plan)
	}
	if !strings.Contains(rec.Body.String(), `"operation"`) || strings.Contains(rec.Body.String(), `"Operation"`) {
		t.Errorf("REST action plan did not use lower-camel wire fields: %s", rec.Body.String())
	}
}

func TestRESTDeployBlueprintUsesStackCore(t *testing.T) {
	svc, _ := newService(nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	body := fmt.Sprintf(`{"bexYaml":%q}`, stackManifest)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/blueprints/deploy", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("deploy Blueprint => 200, got %d: %s", rec.Code, rec.Body)
	}
	var result renderStack
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatalf("unmarshal deploy result: %v", err)
	}
	if len(result.Services) != 3 || len(result.Databases) != 1 {
		t.Fatalf("deploy result = %+v, want the full stack", result)
	}
}

func multipartBlueprintRequest(t *testing.T, ownerID, filename, manifest string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("ownerId", ownerID); err != nil {
		t.Fatalf("ownerId field: %v", err)
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("file field: %v", err)
	}
	if _, err := part.Write([]byte(manifest)); err != nil {
		t.Fatalf("file content: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req := httptest.NewRequest("POST", "/v1/blueprints/validate", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestRESTValidateBlueprintRenderCLIMultipart(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, multipartBlueprintRequest(t, "tea-workspace", "render.yaml", stackManifest))
	if rec.Code != http.StatusOK {
		t.Fatalf("multipart validate => 200, got %d: %s", rec.Code, rec.Body)
	}
	var out BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !out.Valid || out.Plan == nil {
		t.Fatalf("multipart valid manifest: got %+v", out)
	}
	if got, want := out.Plan.Services, []string{"web", "api", "worker"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("plan services = %v, want %v", got, want)
	}
	if got, want := out.Plan.Databases, []string{"db"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("plan databases = %v, want %v", got, want)
	}
	if out.Plan.TotalActions != 4 {
		t.Errorf("plan totalActions = %d, want 4", out.Plan.TotalActions)
	}
}

func TestRESTValidateBlueprintRenderCLIMultipartInvalidReturnsValidationResult(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, multipartBlueprintRequest(t, "tea-workspace", "render.yaml", "services:\n  - name: \"\"\n"))
	if rec.Code != http.StatusOK {
		t.Fatalf("invalid Blueprint is a validation result, not a transport error: got %d: %s", rec.Code, rec.Body)
	}
	var out BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Valid || len(out.Errors) != 1 || out.Errors[0].Error == "" {
		t.Fatalf("invalid multipart manifest: got %+v", out)
	}
}

// A missing ownerId is a 400; a zero-byte file is a Blueprint to validate
// (w8/041 — see TestValidateBlueprintEmptyManifestAndNamedRefusals).
func TestRESTValidateBlueprintRenderCLIMultipartRequiresOwner(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, multipartBlueprintRequest(t, "", "render.yaml", stackManifest))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "ownerId is required") {
		t.Errorf("got %d (%s), want 400 naming ownerId", rec.Code, rec.Body)
	}
}

func TestRESTValidateBlueprintMultipartOwnerIDScopesAuthorization(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	for _, tc := range []struct {
		ownerID  string
		wantCode int
	}{{"tea-a", http.StatusOK}, {"tea-b", http.StatusForbidden}} {
		req := multipartBlueprintRequest(t, tc.ownerID, "render.yaml", stackManifest)
		req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-a", Method: "oauth2"}))
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, req)
		if rec.Code != tc.wantCode {
			t.Errorf("ownerId %q: got %d (%s), want %d", tc.ownerID, rec.Code, rec.Body, tc.wantCode)
		}
	}
}

func TestRESTValidateBlueprintBadYAML(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	body := `{"bexYaml":"services:\n  - name: \"\"\n    type: web\n"}`
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest("POST", "/v1/blueprints/validate", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("validate bad => 200, got %d: %s", rec.Code, rec.Body)
	}
	var out BlueprintValidation
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if out.Valid {
		t.Errorf("validate bad manifest: want valid=false, got %+v", out)
	}
}

// w5/202: REST lists the Blueprints whose first sync was approved, as
// Render's GET /blueprints does (render-mcp-server #245 passes that page
// through and documents the exclusion). A Blueprint awaiting its first
// approval stays off the REST list but on GraphQL's, which the dashboard's
// Blueprints page reads, as Render's dashboard shows it.
func TestRESTListBlueprints(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	durable, pending := ids.New(ids.Blueprint), ids.New(ids.Blueprint)
	public := ids.BlueprintPublicID(durable)
	synced := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: durable, TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app", LastSyncAt: &synced,
	}, store.Blueprint{
		ID: pending, TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: store.BlueprintStatusCreated, Name: "pending",
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	req := httptest.NewRequest("GET", "/v1/blueprints?ownerId=tea-a", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list blueprints => 200, got %d: %s", rec.Code, rec.Body)
	}
	// Render's blueprintWithCursor envelope (w4/157): the row is nested under
	// "blueprint" beside its cursor, and the manifest stays on the by-id read.
	var out []struct {
		Blueprint map[string]any `json:"blueprint"`
		Cursor    string         `json:"cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out) != 1 || out[0].Blueprint["id"] != public || out[0].Cursor != public {
		t.Fatalf("list blueprints: want [{blueprint: %s, cursor: %[1]s}], got %+v", public, out)
	}
	for _, key := range []string{"id", "name", "status", "autoSync", "repo", "branch", "path"} {
		if _, ok := out[0].Blueprint[key]; !ok {
			t.Errorf("blueprint lacks Render's required %q: %v", key, out[0].Blueprint)
		}
	}
	if _, ok := out[0].Blueprint["manifest"]; ok {
		t.Error("a list row must not carry the whole manifest")
	}

	res := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString: `{ blueprints(ownerId: "tea-a") { id status } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("blueprints query: %v", res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	if !strings.Contains(string(raw), ids.BlueprintPublicID(pending)) || !strings.Contains(string(raw), public) {
		t.Errorf("GraphQL blueprints = %s, want the approved %s and the pending %s", raw, public, ids.BlueprintPublicID(pending))
	}
}

// w4/157: limit + cursor walk every approved blueprint exactly once, like
// every other bex list; one awaiting its first approval is never a row and
// never a cursor (w5/202).
func TestRESTListBlueprintsPagesByCursor(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	minted := []string{ids.New(ids.Blueprint), ids.New(ids.Blueprint), ids.New(ids.Blueprint), ids.New(ids.Blueprint)}
	synced := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	fs := newFakeBlueprintStore(
		store.Blueprint{ID: minted[0], TenantID: "tea-a", Repo: "https://github.com/a/one", Branch: "main", Status: "active", Name: "one", LastSyncAt: &synced},
		store.Blueprint{ID: minted[1], TenantID: "tea-a", Repo: "https://github.com/a/pending", Branch: "main", Status: store.BlueprintStatusCreated, Name: "pending"},
		store.Blueprint{ID: minted[2], TenantID: "tea-a", Repo: "https://github.com/a/two", Branch: "main", Status: store.BlueprintStatusError, Name: "two", LastSyncAt: &synced},
		store.Blueprint{ID: minted[3], TenantID: "tea-a", Repo: "https://github.com/a/three", Branch: "main", Status: "active", Name: "three", LastSyncAt: &synced},
	)
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	var seen []string
	cursor := ""
	for page := 0; page < 5; page++ {
		target := "/v1/blueprints?ownerId=tea-a&limit=1"
		if cursor != "" {
			target += "&cursor=" + cursor
		}
		req := httptest.NewRequest("GET", target, nil)
		req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-a", Method: "oauth2"}))
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, req)
		var out []struct {
			Blueprint struct {
				ID string `json:"id"`
			} `json:"blueprint"`
			Cursor string `json:"cursor"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("page %d: %d %s", page, rec.Code, rec.Body)
		}
		if len(out) == 0 {
			break
		}
		if len(out) != 1 {
			t.Fatalf("page %d: %d rows at limit=1", page, len(out))
		}
		seen = append(seen, out[0].Blueprint.ID)
		cursor = out[0].Cursor
	}
	want := []string{ids.BlueprintPublicID(minted[0]), ids.BlueprintPublicID(minted[2]), ids.BlueprintPublicID(minted[3])}
	if !slices.Equal(seen, want) {
		t.Fatalf("paged walk = %v, want each blueprint exactly once: %v", seen, want)
	}
}

// w6/m50 t002/t007: the error_message a failed sync now persists must reach
// every read surface that already serves sync history — REST, GraphQL, MCP —
// with the same value for the same failed run.
func TestRESTListBlueprintSyncsIncludesErrorMessage(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	errMsg := "quota exceeded: workspace at service limit"
	bp := ids.New(ids.Blueprint)
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: bp, TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app",
	})
	fs.syncsToReturn = []store.BlueprintSync{
		{ID: ids.New(ids.BlueprintSync), BlueprintID: bp, State: store.BlueprintSyncStateError, ErrorMessage: &errMsg},
		{ID: ids.New(ids.BlueprintSync), BlueprintID: bp, State: store.BlueprintSyncStateSuccess},
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	req := httptest.NewRequest("GET", "/v1/blueprints/"+bp+"/syncs?ownerId=tea-a", nil)
	req = req.WithContext(core.WithIdentity(req.Context(), core.Identity{Subject: "user-a", Method: "oauth2"}))
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list blueprint syncs => 200, got %d: %s", rec.Code, rec.Body)
	}
	// Render's syncWithCursor envelope, with commit.id nested (w4/157).
	var wrapped []struct {
		Sync struct {
			BlueprintSyncView
			Commit *struct {
				ID *string `json:"id"`
			} `json:"commit"`
		} `json:"sync"`
		Cursor string `json:"cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapped); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(wrapped) != 2 {
		t.Fatalf("list blueprint syncs: want 2 rows, got %d", len(wrapped))
	}
	for _, w := range wrapped {
		if w.Cursor != w.Sync.ID || w.Sync.Commit == nil || w.Sync.Commit.ID == nil {
			t.Errorf("sync row %q lacks its cursor or Render's required commit.id: %+v", w.Sync.ID, w)
		}
	}
	out := make([]BlueprintSyncView, len(wrapped))
	for i, w := range wrapped {
		out[i] = w.Sync.BlueprintSyncView
	}
	if out[0].ErrorMessage == nil || *out[0].ErrorMessage != errMsg {
		t.Errorf("REST errored row ErrorMessage = %v, want %q", out[0].ErrorMessage, errMsg)
	}
	if out[1].ErrorMessage != nil {
		t.Errorf("REST successful row ErrorMessage = %v, want nil", *out[1].ErrorMessage)
	}
}

func TestGraphQLBlueprintSyncsIncludesErrorMessage(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	errMsg := "quota exceeded: workspace at service limit"
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app",
	})
	fs.syncsToReturn = []store.BlueprintSync{
		{ID: "bsr-1", BlueprintID: "blp-1", State: store.BlueprintSyncStateError, ErrorMessage: &errMsg},
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	schema := blueprintSchema(t, svc)
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ blueprintSyncs(id: "blp-1", ownerId: "tea-a") { id state errorMessage } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("blueprintSyncs query: %v", res.Errors)
	}
	list := res.Data.(map[string]any)["blueprintSyncs"].([]any)
	if len(list) != 1 {
		t.Fatalf("blueprintSyncs query: want 1, got %d", len(list))
	}
	row := list[0].(map[string]any)
	if row["errorMessage"] != errMsg {
		t.Errorf("blueprintSyncs[0].errorMessage = %v, want %q", row["errorMessage"], errMsg)
	}
}

func TestMCPListBlueprintSyncsIncludesErrorMessage(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	errMsg := "quota exceeded: workspace at service limit"
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app",
	})
	fs.syncsToReturn = []store.BlueprintSync{
		{ID: "bsr-1", BlueprintID: "blp-1", State: store.BlueprintSyncStateError, ErrorMessage: &errMsg},
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"}), "tea-a")
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_blueprint_syncs",
		Arguments: map[string]any{"id": "blp-1"},
	})
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if res.IsError {
		t.Fatalf("list_blueprint_syncs tool error: %#v", res)
	}
	var out listBlueprintSyncsResult
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("unmarshal tool result: %v", err)
	}
	if len(out.Syncs) != 1 {
		t.Fatalf("list_blueprint_syncs: want 1 sync, got %d", len(out.Syncs))
	}
	if out.Syncs[0].ErrorMessage == nil || *out.Syncs[0].ErrorMessage != errMsg {
		t.Errorf("MCP sync ErrorMessage = %v, want %q", out.Syncs[0].ErrorMessage, errMsg)
	}
	if wantCursor := ids.BlueprintSyncPublicID("bsr-1"); out.Cursor != wantCursor {
		t.Errorf("MCP sync Cursor = %q, want %q", out.Cursor, wantCursor)
	}
}

type pagingBlueprintStore struct {
	*fakeBlueprintStore
}

func (p *pagingBlueprintStore) ListBlueprintSyncs(ctx context.Context, blueprintID, cursor string, limit int) ([]store.BlueprintSync, error) {
	all, err := p.fakeBlueprintStore.ListBlueprintSyncs(ctx, blueprintID, cursor, limit)
	if err != nil {
		return nil, err
	}
	return core.Page(all, cursor, limit, func(r store.BlueprintSync) string { return r.ID }), nil
}

// TestMCPListBlueprintSyncsPaginationReturnsCursor verifies that
// list_blueprint_syncs returns a top-level cursor set to the last sync's
// public ID, pages cleanly with limit=1 across all runs without overlaps or
// gaps, and omits cursor on an empty page (w34-routine/089).
func TestMCPListBlueprintSyncsPaginationReturnsCursor(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app",
	})
	fs.blueprints["blp-empty"] = store.Blueprint{
		ID: "blp-empty", TenantID: "tea-a", Repo: "https://github.com/a/empty",
		Branch: "main", Status: "active", Name: "empty",
	}
	fs.syncsToReturn = []store.BlueprintSync{
		{ID: "bsr-3", BlueprintID: "blp-1", State: store.BlueprintSyncStateSuccess},
		{ID: "bsr-2", BlueprintID: "blp-1", State: store.BlueprintSyncStateSuccess},
		{ID: "bsr-1", BlueprintID: "blp-1", State: store.BlueprintSyncStateError},
	}
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints: &pagingBlueprintStore{fakeBlueprintStore: fs},
	}
	ctx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"}), "tea-a")
	cs := blueprintMCPSession(t, svc, ctx)

	callRaw := func(t *testing.T, args map[string]any) (listBlueprintSyncsResult, map[string]any) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprint_syncs", Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("list_blueprint_syncs(%v): %v isErr=%v", args, err, res != nil && res.IsError)
		}
		b, err := json.Marshal(res.StructuredContent)
		if err != nil {
			t.Fatalf("marshal structured content: %v", err)
		}
		var out listBlueprintSyncsResult
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("decode listBlueprintSyncsResult: %v", err)
		}
		var raw map[string]any
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Fatalf("decode raw map: %v", err)
		}
		return out, raw
	}

	wantIDs := []string{
		ids.BlueprintSyncPublicID("bsr-3"),
		ids.BlueprintSyncPublicID("bsr-2"),
		ids.BlueprintSyncPublicID("bsr-1"),
	}

	// Default-paged call (no limit/cursor) still returns trailing cursor.
	defPage, defRaw := callRaw(t, map[string]any{"id": "blp-1"})
	if len(defPage.Syncs) != 3 || defPage.Cursor != wantIDs[2] || defRaw["cursor"] != wantIDs[2] {
		t.Fatalf("default page = %+v (raw=%v), want 3 syncs and cursor %q", defPage, defRaw, wantIDs[2])
	}

	// Paged walk with limit=1 advances cleanly via returned cursor.
	var seen []string
	cursor := ""
	for range wantIDs {
		args := map[string]any{"id": "blp-1", "limit": 1}
		if cursor != "" {
			args["cursor"] = cursor
		}
		page, raw := callRaw(t, args)
		if len(page.Syncs) != 1 {
			t.Fatalf("page(cursor=%q) count = %d, want 1", cursor, len(page.Syncs))
		}
		if page.Cursor == "" || page.Cursor != page.Syncs[0].ID || raw["cursor"] != page.Cursor {
			t.Fatalf("page(cursor=%q) cursor = %q (raw=%v), want %q", cursor, page.Cursor, raw, page.Syncs[0].ID)
		}
		seen = append(seen, page.Syncs[0].ID)
		cursor = page.Cursor
	}
	if !slices.Equal(seen, wantIDs) {
		t.Fatalf("paged walk ids = %v, want %v", seen, wantIDs)
	}

	// Tail page after the last sync is empty and omits cursor.
	tail, tailRaw := callRaw(t, map[string]any{"id": "blp-1", "limit": 1, "cursor": cursor})
	if len(tail.Syncs) != 0 {
		t.Fatalf("tail page = %+v, want empty", tail)
	}
	if _, hasCursor := tailRaw["cursor"]; hasCursor {
		t.Fatalf("empty tail page unexpectedly included cursor: %v", tailRaw)
	}

	// Empty sync list omits cursor.
	fs.syncsToReturn = nil
	empty, emptyRaw := callRaw(t, map[string]any{"id": "blp-empty", "limit": 1})
	if len(empty.Syncs) != 0 {
		t.Fatalf("empty blueprint page = %+v, want empty", empty)
	}
	if _, hasCursor := emptyRaw["cursor"]; hasCursor {
		t.Fatalf("empty blueprint page unexpectedly included cursor: %v", emptyRaw)
	}
}

// --- GraphQL adapter ---

func TestGraphQLValidateBlueprint(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	schema := blueprintSchema(t, svc)

	q := fmt.Sprintf(`{ validateBlueprint(bexYaml: %q) { valid errors plan { mode services databases totalActions actions { operation kind name sourcePath } } } }`, stackManifest)
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
	if len(res.Errors) > 0 {
		t.Fatalf("validateBlueprint: %v", res.Errors)
	}
	v := res.Data.(map[string]any)["validateBlueprint"].(map[string]any)
	if v["valid"] != true {
		t.Errorf("validateBlueprint valid manifest: want valid=true, got %v", v)
	}
	plan := v["plan"].(map[string]any)
	if plan["totalActions"] != 4 {
		t.Errorf("validateBlueprint plan = %+v, want totalActions=4", plan)
	}
	if plan["mode"] != "current_state" {
		t.Errorf("validateBlueprint plan = %+v, want mode=current_state", plan)
	}
	if actions, ok := plan["actions"].([]any); !ok || len(actions) != 4 {
		t.Errorf("validateBlueprint plan actions = %#v, want four actions", plan["actions"])
	}
}

func TestGraphQLValidateBlueprintPreservesStringErrorsAndAddsDetails(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	schema := blueprintSchema(t, svc)

	q := `{ validateBlueprint(bexYaml: "services:\n  - name: \"\"\n    type: web\n    runtime: image\n") { valid errors errorDetails { error path } } }`
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
	if len(res.Errors) > 0 {
		t.Fatalf("validateBlueprint: %v", res.Errors)
	}
	v := res.Data.(map[string]any)["validateBlueprint"].(map[string]any)
	if v["valid"] != false || len(v["errors"].([]any)) != 1 {
		t.Fatalf("validateBlueprint invalid result = %+v", v)
	}
	details := v["errorDetails"].([]any)
	if len(details) != 1 || details[0].(map[string]any)["path"] != "services[0].name" {
		t.Errorf("validateBlueprint errorDetails = %+v", details)
	}
}

func TestGraphQLListBlueprints(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app",
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	schema := blueprintSchema(t, svc)

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ blueprints(ownerId: "tea-a") { id name repo branch status } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("blueprints query: %v", res.Errors)
	}
	list := res.Data.(map[string]any)["blueprints"].([]any)
	if len(list) != 1 {
		t.Errorf("blueprints query: want 1, got %d", len(list))
	}
	b := list[0].(map[string]any)
	if b["id"] != "blp-1" {
		t.Errorf("blueprints[0].id = %v, want blp-1", b["id"])
	}
}

func TestGraphQLSyncBlueprint(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Path:     CanonicalBlueprintFilename,
		Manifest: stackManifest,
		Status:   "active",
		Name:     "app",
	})
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints:    fs,
		DomainTraffic: allowDomainTraffic{},
		// w8/m36 t003: Git-backed sync fetches instead of reapplying stored.
		GitFetcher: fakeBlueprintFetcher{contents: stackManifest},
	}
	schema := blueprintSchema(t, svc)

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `mutation { syncBlueprint(id: "blp-1", ownerId: "tea-a") { blueprint { id } services { id } } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("syncBlueprint: %v", res.Errors)
	}
	data := res.Data.(map[string]any)["syncBlueprint"].(map[string]any)
	bp := data["blueprint"].(map[string]any)
	if bp["id"] != "blp-1" {
		t.Errorf("syncBlueprint.blueprint.id = %v, want blp-1", bp["id"])
	}
}

// TestBlueprintAutoSyncPreservesTenantContext verifies that the auto-sync path
// called from webhooks preserves tenant context instead of dropping it with
// context.Background() (w9/001, the store-row half) — and, since w1/m69, that
// the binding reaches the CRs themselves: the apply pipeline runs as the
// blueprint row's tenant, so creates are tenant-labeled and tenant-namespaced,
// never unlabeled in the shared namespace (the round-15 scan's tenant-
// attribution break, which the w9/001 test never asserted).
func TestBlueprintAutoSyncPreservesTenantContext(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a", "user-b": "tea-b"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		TenantID: "tea-a",
		Repo:     "https://github.com/a/app",
		Branch:   "main",
		Path:     CanonicalBlueprintFilename,
		Manifest: stackManifest,
		Status:   "active",
		Name:     "app",
		AutoSync: true,
	})
	cl := fakeClient()
	// w8/m36 t003: the webhook-triggered sync fetches the manifest through
	// the seam instead of reapplying the stored one.
	fetcher := fakeBlueprintFetcher{contents: stackManifest}
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: ws}, Blueprints: fs, DomainTraffic: allowDomainTraffic{}, GitFetcher: fetcher}

	tenantID := "tea-a"

	// Exactly what the webhook handler builds (webhook.go): workspace-NAMED but
	// identity-less — no core.Identity ever reaches the background sync.
	bgCtx := core.WithWorkspace(context.Background(), tenantID)

	// Store-row half (w9/001): the sync's store writes key to the named tenant.
	resolvedTenant := svc.resolveTenantID(bgCtx)
	if resolvedTenant != tenantID {
		t.Errorf("resolveTenantID(context with tenant) = %q, want %q", resolvedTenant, tenantID)
	}
	if bgTenant := svc.resolveTenantID(context.Background()); bgTenant != "" {
		t.Errorf("resolveTenantID(context.Background()) = %q, want empty string", bgTenant)
	}

	// CR half (w1/m69): the raw webhook ctx still resolves NO tenant — that is
	// precisely the gap — so the push-triggered sync binds the acting tenant
	// from the blueprint row before the apply runs (core.WithActingTenant; unit-
	// tested in core's workspace tests). The proof here is the created CRs:
	// they must be tenant-attributed, not the pre-fix unlabeled shared-ns
	// workload.

	pushTriggeredSync(bgCtx, svc, tenantID, "blp-1")

	for _, name := range []string{"web", "api", "worker"} {
		var a appv1alpha1.App
		key := client.ObjectKey{Namespace: tenantID, Name: core.CRName(tenantID, name)}
		if err := cl.Get(context.Background(), key, &a); err != nil {
			t.Fatalf("auto-sync create %v: %v (must land tenant-labeled in the tenant namespace)", key, err)
		}
		if got := a.Labels[core.LabelTenant]; got != tenantID {
			t.Errorf("App %v: LabelTenant = %q, want %q", key, got, tenantID)
		}
		if got := a.Labels[core.LabelServiceName]; got != name {
			t.Errorf("App %v: LabelServiceName = %q, want %q", key, got, name)
		}
	}
	// No bare-named service may be left in the shared namespace — that is the
	// unattributed, unquota'd, unbilled workload the round-15 scan found.
	for _, name := range []string{"web", "api", "worker"} {
		var a appv1alpha1.App
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &a); err == nil {
			t.Errorf("shared-namespace CR default/%s exists — auto-sync created an unattributed workload", name)
		}
	}
	// The manifest's database must be tenant-scoped too.
	var dbs appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &dbs, client.MatchingLabels{core.LabelTenant: tenantID}); err != nil {
		t.Fatalf("list databases: %v", err)
	}
	if len(dbs.Items) != 1 {
		t.Fatalf("tenant-labeled databases = %d, want 1", len(dbs.Items))
	}
	if ns := dbs.Items[0].Namespace; ns != tenantID {
		t.Errorf("database namespace = %q, want %q", ns, tenantID)
	}
}

// foreignMatchManifest is the auto-sync manifest for the scoped-matching
// regression: one service and one database, both named to collide with
// pre-existing foreign resources in the shared namespace.
const foreignMatchManifest = `
services:
  - name: web
    type: web
    runtime: image
    image: {url: synced:latest}
databases:
  - name: db
    plan: basic-256mb
`

// TestBlueprintAutoSyncScopedMatchingIgnoresForeignResources pins the second
// half of the round-15 finding: an identity-less sync that resolved NO tenant
// used to match same-display-name datastores and bare-named Apps regardless of
// owner, merge-patching another tenant's (or a legacy unlabeled) resource.
// With the acting-tenant binding the sync resolves tea-a, so existing-resource
// resolution is tenant-scoped: the foreign CRs stay untouched and the sync
// creates its own.
func TestBlueprintAutoSyncScopedMatchingIgnoresForeignResources(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	bp := store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: foreignMatchManifest,
		Status: "active", Name: "app", AutoSync: true,
	}
	fs := newFakeBlueprintStore(bp)
	foreignApp := sampleApp("web") // bare-named, unlabeled, shared namespace
	foreignDB := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "db-legacy", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-256mb", StorageGB: 5},
	}
	cl := fakeClient(foreignApp, foreignDB)
	// w8/m36 t003: the sync fetches the manifest through the seam.
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: ws}, Blueprints: fs, DomainTraffic: allowDomainTraffic{}, GitFetcher: fakeBlueprintFetcher{contents: foreignMatchManifest}}

	// The ctx exactly as triggerBlueprintSync builds it (webhook-shaped
	// workspace-named ctx + the acting-tenant binding from the blueprint row).
	syncCtx := core.WithActingTenant(core.WithWorkspace(context.Background(), "tea-a"), "tea-a")
	if _, err := svc.runSync(syncCtx, bp, "", "", nil, nil); err != nil {
		t.Fatalf("runSync: %v", err)
	}

	// The foreign bare-named App is nobody's — the sync must not adopt or patch it.
	var gotForeign appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &gotForeign); err != nil {
		t.Fatalf("get foreign app: %v", err)
	}
	if gotForeign.Spec.Image != foreignApp.Spec.Image {
		t.Errorf("foreign app image = %q, want untouched %q", gotForeign.Spec.Image, foreignApp.Spec.Image)
	}
	if _, labeled := gotForeign.Labels[core.LabelTenant]; labeled {
		t.Errorf("foreign app gained a tenant label — the sync adopted somebody else's resource")
	}

	// The foreign legacy Database keeps its spec and stays unlabeled.
	var gotLegacy appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "db-legacy"}, &gotLegacy); err != nil {
		t.Fatalf("get legacy database: %v", err)
	}
	if !reflect.DeepEqual(gotLegacy.Spec, foreignDB.Spec) {
		t.Errorf("legacy database spec changed: got %+v, want %+v", gotLegacy.Spec, foreignDB.Spec)
	}
	if _, labeled := gotLegacy.Labels[core.LabelTenant]; labeled {
		t.Errorf("legacy database gained a tenant label — the sync adopted somebody else's resource")
	}

	// The sync created its OWN tenant-attributed resources instead.
	var own appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: "tea-a-web"}, &own); err != nil {
		t.Fatalf("tenant's own app: %v", err)
	}
	if own.Spec.Image != "synced:latest" {
		t.Errorf("tenant's own app image = %q, want synced:latest", own.Spec.Image)
	}
	var dbs appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &dbs, client.MatchingLabels{core.LabelTenant: "tea-a"}); err != nil {
		t.Fatalf("list databases: %v", err)
	}
	if len(dbs.Items) != 1 || dbs.Items[0].Name == "db-legacy" {
		t.Fatalf("tenant-labeled databases = %+v, want exactly one NEW (not db-legacy)", dbs.Items)
	}
}

// TestRunSyncFailsClosedWithoutResolvableTenant pins w1/m69's fail-closed
// guard: with the store on, a sync that cannot name its acting workspace
// refuses instead of applying identity-less — that path created unlabeled CRs
// in the shared namespace (round-15 scan).
func TestRunSyncFailsClosedWithoutResolvableTenant(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	bp := store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Manifest: stackManifest, Status: "active", Name: "app",
	}
	fs := newFakeBlueprintStore(bp)
	cl := fakeClient()
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Workspace: ws}, Blueprints: fs, DomainTraffic: allowDomainTraffic{}}

	if _, err := svc.runSync(context.Background(), bp, "", "", nil, nil); !errors.Is(err, ErrBlueprintSyncWorkspaceUnresolved) {
		t.Fatalf("runSync(identity-less, workspace-less ctx) err = %v, want ErrBlueprintSyncWorkspaceUnresolved", err)
	}

	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil {
		t.Fatalf("list apps: %v", err)
	}
	if len(apps.Items) != 0 {
		t.Errorf("refused sync still wrote %d App CRs; want 0", len(apps.Items))
	}
}

// --- UpdateBlueprint path allowlist (codex-security round-6 #14) ---

// recordingBlueprintFetcher fails every fetch and records the paths asked for,
// proving a guard ran BEFORE the token-backed repository read. resolves counts
// commit resolutions, which are repository reads too.
type recordingBlueprintFetcher struct {
	paths    []string
	resolves int
}

func (f *recordingBlueprintFetcher) ResolveBlueprintCommit(context.Context, string, string, string) (string, error) {
	f.resolves++
	return "", fmt.Errorf("resolve should not have been reached")
}

func (f *recordingBlueprintFetcher) FetchBlueprintFileAtCommit(_ context.Context, _, _, _, filePath string) (string, error) {
	f.paths = append(f.paths, filePath)
	return "", fmt.Errorf("fetch should not have been reached")
}

// fileAt serves a Blueprint file at path and leaves every other read to the
// fetcher it wraps.
type fileAt struct {
	BlueprintFetcher
	path string
}

func (f fileAt) FetchBlueprintFileAtCommit(ctx context.Context, workspaceID, repo, commit, filePath string) (string, error) {
	if filePath == f.path {
		return "services: []\n", nil
	}
	return f.BlueprintFetcher.FetchBlueprintFileAtCommit(ctx, workspaceID, repo, commit, filePath)
}

// withFileAt runs fn while the repository also holds a file at path, then
// deletes it. An update refuses a path with no file (w8/418), so a test that
// plans at a missing path points the Blueprint at the file first.
func withFileAt(svc *Service, path string, fn func()) {
	gone := svc.GitFetcher
	svc.GitFetcher = fileAt{BlueprintFetcher: gone, path: path}
	defer func() { svc.GitFetcher = gone }()
	fn()
}

// TestUpdateBlueprintEnforcesApprovedPath pins round-6 #14: the discovery-time
// YAML-bounded path rule must hold on the mutable update path too — otherwise
// a member with Blueprint create rights could point the stored path at any
// private-repository file and read it through the workspace installation token
// at the next sync.
func TestUpdateBlueprintEnforcesApprovedPath(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	fetcher := &recordingBlueprintFetcher{}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs, GitFetcher: fetcher}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	for _, bad := range []string{".env", "Makefile", "../render.yaml", "./render.yaml", `deploy\render.yaml`} {
		p := bad
		if _, err := svc.UpdateBlueprint(ctx, "blp-1", "tea-a", UpdateBlueprintRequest{Path: &p}); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("UpdateBlueprint path %q: want ErrBadRequest, got %v", bad, err)
		}
	}
	if stored := fs.blueprints["blp-1"]; stored.Path != CanonicalBlueprintFilename {
		t.Fatalf("rejected update mutated the stored path: %q", stored.Path)
	}
	if fetcher.resolves != 0 || len(fetcher.paths) != 0 {
		t.Fatalf("a refused path reached the repository: %d resolves, reads %v", fetcher.resolves, fetcher.paths)
	}

	good := "deploy/render.yaml"
	svc.GitFetcher = fileAt{BlueprintFetcher: fakeBlueprintFetcher{}, path: good}
	if _, err := svc.UpdateBlueprint(ctx, "blp-1", "tea-a", UpdateBlueprintRequest{Path: &good}); err != nil {
		t.Fatalf("UpdateBlueprint approved nested path: %v", err)
	}
	if stored := fs.blueprints["blp-1"]; stored.Path != good {
		t.Errorf("approved path not stored: %q, want %q", stored.Path, good)
	}
}

// TestSyncBlueprintRefusesLegacyUnapprovedPath pins the sync-side guard: a row
// whose path predates the update-time allowlist (or was written by any path
// that forgot it) must be refused BEFORE the installation-token fetch.
func TestSyncBlueprintRefusesLegacyUnapprovedPath(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: ".env", Manifest: stackManifest,
		Status: "active", Name: "app",
	})
	fetcher := &recordingBlueprintFetcher{}
	svc := &Service{
		Base:       &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws},
		Blueprints: fs,
		GitFetcher: fetcher,
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	if _, err := svc.SyncBlueprint(ctx, "blp-1", "tea-a", "", "", nil); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("legacy unapproved path sync: want ErrBadRequest, got %v", err)
	}
	if len(fetcher.paths) != 0 {
		t.Errorf("sync fetched %v before validating the stored path", fetcher.paths)
	}
	if fetcher.resolves != 0 {
		t.Errorf("sync resolved the branch %d times before validating the stored path", fetcher.resolves)
	}
}

// TestValidateBlueprintStaticBuildCommand covers the w8/m19 t003 promotion:
// Render's near-universal static-site shape (runtime static + buildCommand +
// staticPublishPath) validates, and the projected App spec routes the build
// through the native static path so the declared command actually runs —
// builder native, runtime left empty (the build plane defaults the toolchain),
// no start command.
func TestValidateBlueprintStaticBuildCommand(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	manifest := `services:
  - name: site
    type: web
    runtime: static
    repo: https://github.com/bex/site
    buildCommand: npm run build
    staticPublishPath: dist
`
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !v.Valid {
		t.Fatalf("static buildCommand must validate: validation=%+v err=%v", v, err)
	}

	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, err := specFromCreate(st.services[0].req)
	if err != nil {
		t.Fatalf("specFromCreate: %v", err)
	}
	if spec.Type != appv1alpha1.TypeStaticSite || spec.BuildCommand != "npm run build" ||
		spec.Builder != "native" || spec.Runtime != "" || spec.PublishPath != "dist" || spec.StartCommand != "" {
		t.Errorf("static spec projection = type %q build %q builder %q runtime %q publish %q start %q",
			spec.Type, spec.BuildCommand, spec.Builder, spec.Runtime, spec.PublishPath, spec.StartCommand)
	}
}

// TestValidateBlueprintDockerContext covers the w8/m19 t004 promotion: the
// monorepo shape (dockerContext independent of rootDir) validates on server
// and cron services and threads to App.spec.dockerContext; traversal inputs
// are rejected at the exact field with the create boundary's error.
func TestValidateBlueprintDockerContext(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	manifest := `services:
  - name: api
    type: web
    runtime: docker
    repo: https://github.com/bex/mono
    rootDir: apps/api
    dockerfilePath: Dockerfile
    dockerContext: ctx
  - name: nightly
    type: cron
    runtime: docker
    repo: https://github.com/bex/mono
    dockerfilePath: Dockerfile
    dockerContext: apps/nightly
    schedule: "0 0 * * *"
`
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !v.Valid {
		t.Fatalf("dockerContext must validate: validation=%+v err=%v", v, err)
	}

	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// dockerContext is relative to rootDir (w8/m128); the stored spec keeps
	// the repository-root path the build reads.
	for i, want := range []string{"apps/api/ctx", "apps/nightly"} {
		spec, err := specFromCreate(st.services[i].req)
		if err != nil {
			t.Fatalf("specFromCreate[%d]: %v", i, err)
		}
		if spec.DockerContext != want {
			t.Errorf("service %d DockerContext = %q, want %q", i, spec.DockerContext, want)
		}
	}

	escape := strings.Replace(manifest, "dockerContext: ctx", "dockerContext: ../escape", 1)
	v, err = svc.ValidateBlueprint(context.Background(), "", escape, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(escape): %v", err)
	}
	if v.Valid || len(v.Errors) == 0 || !strings.Contains(v.Errors[0].Error, "dockerContext") {
		t.Errorf("traversal dockerContext must be rejected by name, got %+v", v)
	}
}

// Render's one-click templates write `dockerContext: ./` (RAG-chatbot-template,
// web-research-agent-template). Every spelling of a directory validates and
// stores as its Root Directory spelling would (w8/292), and a context that is
// still refused is located at its own key, not at the service entry.
func TestValidateBlueprintDockerContextSpellings(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	manifest := func(dockerContext string) string {
		return `services:
  - name: api
    type: web
    runtime: docker
    repo: https://github.com/bex/mono
    rootDir: apps/api
    dockerfilePath: ./Dockerfile
    dockerContext: ` + dockerContext + `
`
	}
	// The Root Directory itself is the default, stored empty.
	for dockerContext, stored := range map[string]string{
		"./": "", ".": "", "backend/": "apps/api/backend",
		"./backend/": "apps/api/backend", "a//b": "apps/api/a/b",
	} {
		v, err := svc.ValidateBlueprint(context.Background(), "", manifest(dockerContext), "")
		if err != nil || !v.Valid {
			t.Errorf("dockerContext %q must validate: %+v %v", dockerContext, v, err)
			continue
		}
		source, ir, problems := CompileBlueprintIR(manifest(dockerContext))
		if len(problems) > 0 {
			t.Fatalf("compile %q: %+v", dockerContext, problems)
		}
		st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
		if err != nil {
			t.Fatalf("parse %q: %v", dockerContext, err)
		}
		spec, err := specFromCreate(st.services[0].req)
		if err != nil {
			t.Fatalf("specFromCreate %q: %v", dockerContext, err)
		}
		if spec.DockerContext != stored {
			t.Errorf("dockerContext %q stored %q, want %q", dockerContext, spec.DockerContext, stored)
		}
	}
	for key, bad := range map[string]string{
		"dockerContext":  manifest("../escape/"),
		"dockerfilePath": strings.Replace(manifest("."), "dockerfilePath: ./Dockerfile", "dockerfilePath: ../Dockerfile", 1),
	} {
		v, err := svc.ValidateBlueprint(context.Background(), "", bad, "")
		if err != nil {
			t.Fatal(err)
		}
		line := map[string]int{"dockerfilePath": 7, "dockerContext": 8}[key]
		if v.Valid || len(v.Errors) == 0 || v.Errors[0].Line == nil || *v.Errors[0].Line != line ||
			v.Errors[0].Path == nil || !strings.HasSuffix(*v.Errors[0].Path, "."+key) {
			t.Errorf("a refused %s must be located at its own key (line %d), got %+v", key, line, v)
		}
	}
}

// TestValidateBlueprintRegistryCredential covers the w8/m19 t005 promotion:
// render.yaml's by-name workspace registry-credential references — the
// service-level registryCredential and image.creds forms — resolve to the
// stored credential's id and bind App.spec.registryCredentialId; an unknown
// or self-contradictory reference fails before any write.
func TestValidateBlueprintRegistryCredential(t *testing.T) {
	svc := &Service{
		Base:          &core.Base{Client: fakeClient(), Namespace: "default"},
		RegistryCreds: &fakePullSecrets{credentialIDsByName: map[string]string{"acme-registry": "rgc-abc123"}},
	}
	manifest := `services:
  - name: api
    type: web
    runtime: image
    image:
      url: ghcr.io/acme/api:1
      creds: {fromRegistryCreds: {name: acme-registry}}
  - name: worker
    type: worker
    runtime: image
    image: {url: ghcr.io/acme/worker:1}
    registryCredential: {fromRegistryCreds: {name: acme-registry}}
`
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	if err != nil || !v.Valid {
		t.Fatalf("registry credentials must validate: validation=%+v err=%v", v, err)
	}

	source, ir, problems := CompileBlueprintIR(manifest)
	if len(problems) > 0 {
		t.Fatalf("compile: %+v", problems)
	}
	st, err := parseCompiledStack(blueprintParseOverrides{}, source, ir)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if err := svc.resolveBlueprintRegistryCredentials(context.Background(), &st); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	for i := range st.services {
		got := st.services[i].req.RegistryCredentialID
		if got == nil || *got != "rgc-abc123" {
			t.Errorf("service %d RegistryCredentialID = %v, want rgc-abc123", i, got)
		}
	}

	unknown := strings.ReplaceAll(manifest, "acme-registry", "no-such-credential")
	v, err = svc.ValidateBlueprint(context.Background(), "", unknown, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(unknown): %v", err)
	}
	if v.Valid || len(v.Errors) == 0 || !strings.Contains(v.Errors[0].Error, "no-such-credential") {
		t.Errorf("unknown credential name must fail by name, got %+v", v)
	}

	conflicting := `services:
  - name: api
    type: web
    runtime: image
    image:
      url: ghcr.io/acme/api:1
      creds: {fromRegistryCreds: {name: acme-registry}}
    registryCredential: {fromRegistryCreds: {name: other-registry}}
`
	v, err = svc.ValidateBlueprint(context.Background(), "", conflicting, "")
	if err != nil {
		t.Fatalf("ValidateBlueprint(conflicting): %v", err)
	}
	if v.Valid || len(v.Errors) == 0 || !strings.Contains(v.Errors[0].Error, "different registry credentials") {
		t.Errorf("conflicting references must fail, got %+v", v)
	}
}

// TestApprovedBlueprintPathCustomFilenames pins the w8/m19 t006 relaxation
// (Render's 2026-02-09 custom Blueprint paths): any clean repo-relative
// .yaml/.yml path is accepted; containment rejections and the implicit
// discovery defaults are unchanged.
func TestApprovedBlueprintPathCustomFilenames(t *testing.T) {
	for _, ok := range []string{
		"render.yaml", "bex.yml", "infra/bex/stack.yaml", "deploy/bex-beancount.yaml", "one.yml",
	} {
		got, err := approvedBlueprintPath(ok)
		if err != nil || got != ok {
			t.Errorf("approvedBlueprintPath(%q) = %q, %v; want accepted", ok, got, err)
		}
	}
	for _, bad := range []string{
		"", ".", "../escape.yaml", "/abs/render.yaml", "infra/../../up.yaml",
		"stack.json", "render.yaml.txt", `win\path.yaml`, "dir/",
	} {
		if _, err := approvedBlueprintPath(bad); err == nil {
			t.Errorf("approvedBlueprintPath(%q) must be rejected", bad)
		}
	}
}

// TestBlueprintByIDNotFoundIsIdenticalAcrossSurfaces is w6/m96's parity check.
// REST, GraphQL and MCP all call the same by-id verbs, so a missing blueprint
// must read the same on all three. Before this milestone every one of them
// returned the raw store error, which no surface classifies — REST answered
// `500 internal error`, and the other two answered their equivalent generic
// failure — so the id that does not exist and the id the caller may not see
// were indistinguishable from a genuine server fault. The REST validator fix is
// what made this reachable at all; without the mapping, "no longer 400" would
// merely have become "500 instead".
func TestBlueprintByIDNotFoundIsIdenticalAcrossSurfaces(t *testing.T) {
	ws := fakeWorkspace{"user-a": "tea-a"}
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Status: "active", Name: "app",
	})
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: ws}, Blueprints: fs}
	ctx := core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"}), "tea-a")

	// The service layer all three share.
	for name, call := range map[string]func() error{
		"GetBlueprintByID": func() error {
			_, err := svc.GetBlueprintByID(ctx, "blp-absent", "tea-a")
			return err
		},
		"ListBlueprintSyncs": func() error {
			_, err := svc.ListBlueprintSyncs(ctx, "blp-absent", "tea-a", "", 0)
			return err
		},
		"UpdateBlueprint": func() error {
			// A real field: an empty patch is rejected as a bad request before
			// the lookup ever runs, which would prove nothing here.
			name := "renamed"
			_, err := svc.UpdateBlueprint(ctx, "blp-absent", "tea-a", UpdateBlueprintRequest{Name: &name})
			return err
		},
		"DisconnectBlueprint": func() error {
			return svc.DisconnectBlueprint(ctx, "blp-absent", "tea-a")
		},
		"SyncBlueprint": func() error {
			_, err := svc.SyncBlueprint(ctx, "blp-absent", "tea-a", "", "", nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := call()
			if !errors.Is(err, core.ErrNotFound) {
				t.Errorf("%s on a missing id = %v, want core.ErrNotFound — anything else surfaces as a 500", name, err)
			}
			// A classified error keeps its message on every surface; an
			// unclassified one is redacted to "internal error", which is exactly
			// what made this indistinguishable from a server fault.
			if !core.IsPublicError(err) {
				t.Errorf("%s error %v is redacted rather than reported as not-found", name, err)
			}
		})
	}

	// REST: 404 with a body, not 500.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restReq := httptest.NewRequest("GET", "/v1/blueprints/blp-absent?ownerId=tea-a", nil)
	restReq = restReq.WithContext(ctx)
	restRec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(restRec, restReq)
	if restRec.Code != http.StatusNotFound {
		t.Errorf("REST GET missing blueprint = %d %s, want 404", restRec.Code, restRec.Body)
	}

	// GraphQL: an error naming not-found, not a redacted internal failure.
	schema := blueprintSchema(t, svc)
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ blueprint(id: "blp-absent", ownerId: "tea-a") { id } }`})
	if len(res.Errors) != 1 {
		t.Fatalf("GraphQL blueprint(missing) errors = %v, want exactly one", res.Errors)
	}
	if strings.Contains(res.Errors[0].Message, "internal error") {
		t.Errorf("GraphQL error = %q, want the not-found message rather than a redacted internal error", res.Errors[0].Message)
	}

	// MCP: a tool error carrying the same classification.
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	toolRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "get_blueprint",
		Arguments: map[string]any{"blueprintId": "blp-absent"},
	})
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if !toolRes.IsError {
		t.Fatalf("get_blueprint on a missing id succeeded: %#v", toolRes)
	}

	// Control: the blueprint that DOES exist still reads identically on all
	// three, so the mapping above did not turn a working read into a failure.
	if _, err := svc.GetBlueprintByID(ctx, "blp-1", "tea-a"); err != nil {
		t.Errorf("GetBlueprintByID on the real row = %v, want success", err)
	}
}

// w4/m170: a Blueprint database cannot declare a name PostgreSQL owns.
func TestValidateBlueprintRefusesReservedPostgresIdentifiers(t *testing.T) {
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}}
	for _, tc := range []struct{ field, value string }{{"user", "postgres"}, {"user", "cnpg_reader"}, {"databaseName", "template1"}} {
		manifest := "databases:\n  - name: main\n    plan: free\n    " + tc.field + ": " + tc.value + "\n"
		v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
		if err == nil && v.Valid {
			t.Errorf("databases[].%s %q validated, want a reserved-name refusal", tc.field, tc.value)
			continue
		}
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		for _, e := range v.Errors {
			msg += e.Error
		}
		if !strings.Contains(msg, "reserved by PostgreSQL") {
			t.Errorf("databases[].%s %q refusal = %q, want it to say reserved by PostgreSQL", tc.field, tc.value, msg)
		}
	}
	// w6/m1097: nor the role Datadog monitoring's agent reads the database as.
	manifest := "databases:\n  - name: main\n    plan: free\n    user: datadog\n"
	v, err := svc.ValidateBlueprint(context.Background(), "", manifest, "")
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	for _, e := range v.Errors {
		msg += e.Error
	}
	if !strings.Contains(msg, "reserved for Datadog monitoring") {
		t.Errorf("databases[].user datadog refusal = %q, want it reserved for Datadog monitoring", msg)
	}
}
