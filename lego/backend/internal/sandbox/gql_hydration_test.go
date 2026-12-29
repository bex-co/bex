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
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// mutableMemGroupStore is an in-memory GroupStore supporting create, list, get,
// update, set-default, environment placement, and sandbox admission for
// GraphQL resolver unit tests without needing Postgres.
type mutableMemGroupStore struct {
	mu      sync.Mutex
	order   []string
	groups  map[string]store.SandboxGroup
	members map[string]store.SandboxGroupMember
}

func newMutableMemGroupStore(ws string, initial ...store.SandboxGroup) *mutableMemGroupStore {
	s := &mutableMemGroupStore{
		groups:  make(map[string]store.SandboxGroup, len(initial)),
		members: map[string]store.SandboxGroupMember{},
	}
	for _, g := range initial {
		if g.WorkspaceID == "" {
			g.WorkspaceID = ws
		}
		s.order = append(s.order, g.ID)
		s.groups[g.ID] = g
	}
	return s
}

func (s *mutableMemGroupStore) CreateSandboxGroup(_ context.Context, workspaceID, name, region, environmentID string, concurrencyLimit, _ int) (store.SandboxGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().UTC()
	g := store.SandboxGroup{
		ID:               ids.New(ids.SandboxGroup),
		WorkspaceID:      workspaceID,
		Name:             name,
		Region:           region,
		EnvironmentID:    environmentID,
		IsDefault:        len(s.groups) == 0,
		ConcurrencyLimit: concurrencyLimit,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	s.order = append([]string{g.ID}, s.order...)
	s.groups[g.ID] = g
	return g, nil
}

func (s *mutableMemGroupStore) EnsureDefaultSandboxGroup(_ context.Context, workspaceID string, _ int) (store.SandboxGroup, error) {
	return s.DefaultSandboxGroup(context.Background(), workspaceID)
}

func (s *mutableMemGroupStore) DefaultSandboxGroup(_ context.Context, workspaceID string) (store.SandboxGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.order {
		if g := s.groups[id]; g.WorkspaceID == workspaceID && g.IsDefault {
			return g, nil
		}
	}
	return store.SandboxGroup{}, store.ErrNotFound
}

func (s *mutableMemGroupStore) SandboxGroups(_ context.Context, workspaceID string) ([]store.SandboxGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]store.SandboxGroup, 0, len(s.order))
	for _, id := range s.order {
		if g, ok := s.groups[id]; ok && g.WorkspaceID == workspaceID {
			out = append(out, g)
		}
	}
	return out, nil
}

func (s *mutableMemGroupStore) SandboxGroup(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, store.ErrNotFound
	}
	return g, nil
}

func (s *mutableMemGroupStore) SandboxGroupWorkspace(_ context.Context, id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok {
		return "", store.ErrNotFound
	}
	return g.WorkspaceID, nil
}

func (s *mutableMemGroupStore) UpdateSandboxGroup(_ context.Context, workspaceID, id string, name *string, limit *int) (store.SandboxGroup, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, false, store.ErrNotFound
	}
	changed := false
	if name != nil && *name != g.Name {
		g.Name = *name
		changed = true
	}
	if limit != nil && *limit != g.ConcurrencyLimit {
		g.ConcurrencyLimit = *limit
		changed = true
	}
	s.groups[id] = g
	return g, changed, nil
}

func (s *mutableMemGroupStore) SetDefaultSandboxGroup(_ context.Context, workspaceID, id string) (store.SandboxGroup, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.groups[id]
	if !ok || g.WorkspaceID != workspaceID {
		return store.SandboxGroup{}, false, store.ErrNotFound
	}
	changed := !g.IsDefault
	for k, existing := range s.groups {
		if existing.WorkspaceID == workspaceID {
			existing.IsDefault = (k == id)
			s.groups[k] = existing
		}
	}
	g.IsDefault = true
	s.groups[id] = g
	return g, changed, nil
}

func (s *mutableMemGroupStore) setEnvironment(groupID, envID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if g, ok := s.groups[groupID]; ok {
		g.EnvironmentID = envID
		s.groups[groupID] = g
	}
}

func (s *mutableMemGroupStore) MarkSandboxGroupDeleting(_ context.Context, workspaceID, id string) (store.SandboxGroup, error) {
	return s.SandboxGroup(context.Background(), workspaceID, id)
}
func (s *mutableMemGroupStore) ClaimStaleSandboxGroupDeletes(context.Context, time.Duration) ([]store.SandboxGroup, error) {
	return nil, nil
}
func (s *mutableMemGroupStore) DeleteSandboxGroup(context.Context, string, string) error { return nil }
func (s *mutableMemGroupStore) SandboxGroupMembers(context.Context, string) (map[string]store.SandboxGroupMember, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.members), nil
}
func (s *mutableMemGroupStore) WithSandboxAdmission(_ context.Context, ws string, fn func(store.SandboxAdmission) error) error {
	return fn(&mutableMemAdmission{s: s, ws: ws})
}
func (s *mutableMemGroupStore) SetSandboxSlotLease(context.Context, string, string, *time.Time) error {
	return nil
}
func (s *mutableMemGroupStore) ReleaseSandboxSlot(context.Context, string, string) error { return nil }
func (s *mutableMemGroupStore) PruneSandboxGroupMembers(context.Context, string, []string) error {
	return nil
}

type mutableMemAdmission struct {
	s  *mutableMemGroupStore
	ws string
}

func (a *mutableMemAdmission) Members(context.Context) (map[string]store.SandboxGroupMember, error) {
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	return maps.Clone(a.s.members), nil
}

func (a *mutableMemAdmission) EndedCreates(context.Context) (map[string]bool, error) {
	return nil, nil
}

func (a *mutableMemAdmission) EnsureDefault(ctx context.Context, limit int) (store.SandboxGroup, error) {
	return a.s.EnsureDefaultSandboxGroup(ctx, a.ws, limit)
}

func (a *mutableMemAdmission) Group(ctx context.Context, id string) (store.SandboxGroup, error) {
	return a.s.SandboxGroup(ctx, a.ws, id)
}

func (a *mutableMemAdmission) Bind(_ context.Context, sandboxID, groupID string, _ time.Time) error {
	a.s.mu.Lock()
	defer a.s.mu.Unlock()
	a.s.members[sandboxID] = store.SandboxGroupMember{GroupID: groupID}
	return nil
}

type countingLifecycleStore struct {
	*startEventsLifecycleStore
	startEventCalls atomic.Int32
	lastRequested   []string
	mu              sync.Mutex
}

func (c *countingLifecycleStore) SandboxStartEvents(ctx context.Context, workspaceID string, sandboxIDs []string) ([]store.SandboxLifecycleEvent, error) {
	c.startEventCalls.Add(1)
	c.mu.Lock()
	c.lastRequested = slices.Clone(sandboxIDs)
	c.mu.Unlock()
	return c.startEventsLifecycleStore.SandboxStartEvents(ctx, workspaceID, sandboxIDs)
}

type countingImageStore struct {
	ImageStore
	buildsByGroup map[string][]store.SandboxBuild
	listCalls     atomic.Int32
}

func (c *countingImageStore) SandboxBuilds(_ context.Context, _, groupID, _ string, _ []string) ([]store.SandboxBuild, error) {
	c.listCalls.Add(1)
	return slices.Clone(c.buildsByGroup[groupID]), nil
}

func (c *countingImageStore) SandboxBuild(_ context.Context, _, groupID, id string) (store.SandboxBuild, error) {
	for _, b := range c.buildsByGroup[groupID] {
		if b.ID == id {
			return b, nil
		}
	}
	return store.SandboxBuild{}, store.ErrNotFound
}

type groupSnapshotStore struct {
	SnapshotStore
	byGroup map[string][]store.SandboxSnapshot
	calls   atomic.Int32
}

func (s *groupSnapshotStore) SandboxSnapshots(_ context.Context, _, groupID, _ string, _ []string, _ time.Time) ([]store.SandboxSnapshot, error) {
	s.calls.Add(1)
	return slices.Clone(s.byGroup[groupID]), nil
}

type countingCredStore struct {
	*memCredStore
	listCalls atomic.Int32
}

func (c *countingCredStore) ListSandboxGroupCredentials(ctx context.Context, workspaceID, groupID string) ([]store.SandboxCredential, error) {
	c.listCalls.Add(1)
	return c.memCredStore.ListSandboxGroupCredentials(ctx, workspaceID, groupID)
}

type creatingMemRecords struct {
	*fakeRecords
	mu       sync.Mutex
	creating map[string]store.SandboxRecord
}

func newCreatingMemRecords() *creatingMemRecords {
	return &creatingMemRecords{
		fakeRecords: &fakeRecords{},
		creating:    map[string]store.SandboxRecord{},
	}
}

func (r *creatingMemRecords) RecordSandbox(ctx context.Context, rec store.SandboxRecord) error {
	if rec.CreatingUntil != nil && rec.TerminatedAt == nil {
		r.mu.Lock()
		r.creating[rec.SandboxID] = rec
		r.mu.Unlock()
		return nil
	}
	return r.fakeRecords.RecordSandbox(ctx, rec)
}

func (r *creatingMemRecords) CreatingSandboxes(_ context.Context, ws string) ([]store.SandboxRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []store.SandboxRecord
	for _, rec := range r.creating {
		if rec.WorkspaceID == ws {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (r *creatingMemRecords) GetSandboxRecord(_ context.Context, ws, id string) (store.SandboxRecord, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rec, ok := r.creating[id]; ok && rec.WorkspaceID == ws {
		return rec, nil
	}
	return store.SandboxRecord{}, store.ErrNotFound
}

func (r *creatingMemRecords) EndSandboxCreate(_ context.Context, ws, id string, at time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.creating[id]
	if !ok || rec.WorkspaceID != ws || rec.TerminatedAt != nil {
		return false, nil
	}
	rec.TerminatedAt = &at
	r.creating[id] = rec
	return true, nil
}

func (r *creatingMemRecords) SettleSandboxCreate(_ context.Context, ws, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.creating[id]
	if !ok || rec.WorkspaceID != ws || rec.TerminatedAt != nil {
		return false, nil
	}
	delete(r.creating, id)
	return true, nil
}

// w33/032 (w34-routine/462): Query.sandboxGroups and all four SandboxGroup
// mutations hydrate runningSandboxCount, credentialCount, and deletionSummary
// identically to Query.sandboxGroup, while Query.sandboxGroups shares a single
// OpenSandbox List call across every group in the page (and does zero listing
// when counters are omitted).
func TestGraphQLSandboxGroupCountersOnListAndMutations(t *testing.T) {
	const (
		ws = "tea-a"
		g1 = "sbg-00000000000000000010"
		g2 = "sbg-00000000000000000020"
		g3 = "sbg-00000000000000000030"
	)

	f := newIdleFixture(t)
	f.svc.Workspace = fakeWorkspace{"id-a": ws}
	f.svc.Region = "oregon"
	f.svc.MaxGroups = 10
	f.svc.MaxGroupConcurrency = RenderMaxGroupConcurrency

	groupsSt := newMutableMemGroupStore(ws,
		store.SandboxGroup{ID: g1, WorkspaceID: ws, Name: "alpha", Region: "oregon", IsDefault: true, ConcurrencyLimit: 100},
		store.SandboxGroup{ID: g2, WorkspaceID: ws, Name: "beta", Region: "oregon", ConcurrencyLimit: 100},
		store.SandboxGroup{ID: g3, WorkspaceID: ws, Name: "gamma", Region: "oregon", ConcurrencyLimit: 100},
	)
	groupsSt.members = map[string]store.SandboxGroupMember{
		"sbx-a1": {GroupID: g1},
		"sbx-a2": {GroupID: g1},
		"sbx-a3": {GroupID: g1},
		"sbx-b1": {GroupID: g2},
	}
	f.svc.Groups = groupsSt
	f.svc.PlaceGroup = func(_ context.Context, environmentID, groupID string, add bool) error {
		if add {
			groupsSt.setEnvironment(groupID, ids.EnvironmentStorageID(environmentID))
		} else {
			groupsSt.setEnvironment(groupID, "")
		}
		return nil
	}

	// g1: 2 active (Running + Pending), 1 suspended. g2: 1 active. g3: 0.
	f.os.add("sbx-a1", "Running", f.now.Add(-3*time.Minute), "900", map[string]string{metadataWorkspace: ws, metadataSandboxGroup: g1})
	f.os.add("sbx-a2", "Pending", f.now.Add(-2*time.Minute), "900", map[string]string{metadataWorkspace: ws, metadataSandboxGroup: g1})
	f.os.add("sbx-a3", "Paused", f.now.Add(-1*time.Minute), "900", map[string]string{metadataWorkspace: ws, metadataSandboxGroup: g1})
	f.os.add("sbx-b1", "Running", f.now.Add(-1*time.Minute), "900", map[string]string{metadataWorkspace: ws, metadataSandboxGroup: g2})

	memCreds := newMemCredStore(ws, g1)
	memCreds.creds[g1] = map[string]*memCredRecord{
		"c1": {cred: store.SandboxCredential{ID: "c1", WorkspaceID: ws, SandboxGroupID: g1}},
		"c2": {cred: store.SandboxCredential{ID: "c2", WorkspaceID: ws, SandboxGroupID: g1}},
	}
	memCreds.creds[g2] = map[string]*memCredRecord{
		"c3": {cred: store.SandboxCredential{ID: "c3", WorkspaceID: ws, SandboxGroupID: g2}},
	}
	memCreds.creds[g3] = map[string]*memCredRecord{}
	credsSt := &countingCredStore{memCredStore: memCreds}
	f.svc.Credentials = credsSt
	f.svc.CredentialVault = &CredentialVault{KV: newMemCredentialKV()}

	snapsSt := &groupSnapshotStore{byGroup: map[string][]store.SandboxSnapshot{
		g1: {{ID: "snp-1"}, {ID: "snp-2"}, {ID: "snp-3"}},
		g2: {{ID: "snp-4"}},
	}}
	f.svc.Snapshots = &Snapshots{Store: snapsSt}

	imgsSt := &countingImageStore{buildsByGroup: map[string][]store.SandboxBuild{
		g1: {{ID: "sbb-1", Name: "py"}},
		g2: {{ID: "sbb-2", Name: "go"}, {ID: "sbb-3", Name: "rust"}},
	}}
	f.svc.Images = &Images{Store: imgsSt}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: f.svc.GraphQLMutation()}),
		Types:    f.svc.GraphQLTypes(),
	})
	if err != nil {
		t.Fatal(err)
	}

	runGQL := func(ctx context.Context, doc string, vars map[string]any) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: doc, VariableValues: vars, Context: ctx})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL errors: %v\nquery: %s", res.Errors, doc)
		}
		return res.Data.(map[string]any)
	}

	listCalls := func() int {
		f.os.mu.Lock()
		defer f.os.mu.Unlock()
		return f.os.listCalls
	}

	const counterSelection = `id name runningSandboxCount credentialCount deletionSummary { activeSandboxCount suspendedSandboxCount snapshotCount imageCount credentialCount }`

	wantG1 := map[string]any{"activeSandboxCount": 2, "suspendedSandboxCount": 1, "snapshotCount": 3, "imageCount": 1, "credentialCount": 2}
	wantG2 := map[string]any{"activeSandboxCount": 1, "suspendedSandboxCount": 0, "snapshotCount": 1, "imageCount": 2, "credentialCount": 1}
	wantG3 := map[string]any{"activeSandboxCount": 0, "suspendedSandboxCount": 0, "snapshotCount": 0, "imageCount": 0, "credentialCount": 0}
	wantByID := map[string]struct {
		running int
		creds   int
		summary map[string]any
	}{
		g1: {running: 2, creds: 2, summary: wantG1},
		g2: {running: 1, creds: 1, summary: wantG2},
		g3: {running: 0, creds: 0, summary: wantG3},
	}

	checkGroup := func(label string, row map[string]any, wantRunning, wantCreds int, wantSummary map[string]any) {
		t.Helper()
		if row["runningSandboxCount"] != wantRunning {
			t.Errorf("%s runningSandboxCount = %v, want %d", label, row["runningSandboxCount"], wantRunning)
		}
		if row["credentialCount"] != wantCreds {
			t.Errorf("%s credentialCount = %v, want %d", label, row["credentialCount"], wantCreds)
		}
		summary, _ := row["deletionSummary"].(map[string]any)
		if !maps.Equal(summary, wantSummary) {
			t.Errorf("%s deletionSummary = %v, want %v", label, summary, wantSummary)
		}
	}

	// 1. Omitting counters on Query.sandboxGroups performs zero OpenSandbox,
	// credential, snapshot, or image reads.
	beforeList := listCalls()
	beforeCreds := credsSt.listCalls.Load()
	beforeSnaps := snapsSt.calls.Load()
	beforeImgs := imgsSt.listCalls.Load()
	_ = runGQL(dashboardCtx("id-a", "ada@example.com"), `{ sandboxGroups { id name } }`, nil)
	if listCalls()-beforeList != 0 || credsSt.listCalls.Load()-beforeCreds != 0 || snapsSt.calls.Load()-beforeSnaps != 0 || imgsSt.listCalls.Load()-beforeImgs != 0 {
		t.Fatalf("omitting counters still hit stores: list=%d creds=%d snaps=%d imgs=%d",
			listCalls()-beforeList, credsSt.listCalls.Load()-beforeCreds, snapsSt.calls.Load()-beforeSnaps, imgsSt.listCalls.Load()-beforeImgs)
	}

	// 2. Query.sandboxGroups without core.WithRequestMemo still shares ONE
	// OpenSandbox List call across all 3 groups (for runningSandboxCount AND
	// deletionSummary together).
	beforeList = listCalls()
	data := runGQL(dashboardCtx("id-a", "ada@example.com"), `{ sandboxGroups { `+counterSelection+` } }`, nil)
	if got := listCalls() - beforeList; got != 1 {
		t.Fatalf("Query.sandboxGroups (unmemoized ctx, 3 groups) made %d Client.List calls, want 1", got)
	}
	rows := data["sandboxGroups"].([]any)
	if len(rows) != 3 {
		t.Fatalf("sandboxGroups len = %d, want 3", len(rows))
	}
	for _, raw := range rows {
		row := raw.(map[string]any)
		id := row["id"].(string)
		w := wantByID[id]
		checkGroup("sandboxGroups["+id+"]", row, w.running, w.creds, w.summary)
	}

	// 3. Query.sandboxGroups + Query.sandboxGroup in ONE memoized GraphQL
	// document share a SINGLE OpenSandbox List call across both resolvers.
	beforeList = listCalls()
	data = runGQL(core.WithRequestMemo(dashboardCtx("id-a", "ada@example.com")),
		`query($id: String!) { sandboxGroups { `+counterSelection+` } sandboxGroup(id: $id) { `+counterSelection+` } }`,
		map[string]any{"id": g1})
	if got := listCalls() - beforeList; got != 1 {
		t.Fatalf("sandboxGroups + sandboxGroup in one memoized doc made %d Client.List calls, want 1", got)
	}
	checkGroup("Query.sandboxGroup(g1)", data["sandboxGroup"].(map[string]any), 2, 2, wantG1)

	// 4. All four SandboxGroup mutations hydrate runningSandboxCount,
	// credentialCount, and deletionSummary identically to Query.sandboxGroup.
	ctx := dashboardCtx("id-a", "ada@example.com")

	created := runGQL(ctx, `mutation { createSandboxGroup(name: "delta") { `+counterSelection+` } }`, nil)["createSandboxGroup"].(map[string]any)
	checkGroup("Mutation.createSandboxGroup", created, 0, 0, wantG3)

	updated := runGQL(ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 50) { `+counterSelection+` } }`,
		map[string]any{"id": g1})["updateSandboxGroup"].(map[string]any)
	checkGroup("Mutation.updateSandboxGroup", updated, 2, 2, wantG1)

	defaulted := runGQL(ctx, `mutation($id: String!) { setDefaultSandboxGroup(id: $id) { `+counterSelection+` } }`,
		map[string]any{"id": g2})["setDefaultSandboxGroup"].(map[string]any)
	checkGroup("Mutation.setDefaultSandboxGroup", defaulted, 1, 1, wantG2)

	placed := runGQL(ctx, `mutation($id: String!) { setSandboxGroupEnvironment(id: $id, environmentId: "evm-00000000000000000001") { `+counterSelection+` } }`,
		map[string]any{"id": g1})["setSandboxGroupEnvironment"].(map[string]any)
	checkGroup("Mutation.setSandboxGroupEnvironment", placed, 2, 2, wantG1)

	// 5. When credentials are disabled (CredentialVault == nil), credentialCount
	// stays null across sandboxGroups and mutations, while runningSandboxCount
	// and deletionSummary still resolve.
	f.svc.CredentialVault = nil
	noCreds := runGQL(ctx, `{ sandboxGroups { id runningSandboxCount credentialCount deletionSummary { activeSandboxCount credentialCount } } }`, nil)["sandboxGroups"].([]any)
	for _, raw := range noCreds {
		row := raw.(map[string]any)
		if row["credentialCount"] != nil {
			t.Errorf("sandboxGroups[%s] credentialCount = %v with credentials off, want nil", row["id"], row["credentialCount"])
		}
		if row["runningSandboxCount"] == nil || row["deletionSummary"] == nil {
			t.Errorf("sandboxGroups[%s] dropped running/deletion with credentials off: %v", row["id"], row)
		}
	}
	mutNoCreds := runGQL(ctx, `mutation($id: String!) { updateSandboxGroup(id: $id, concurrencyLimit: 40) { id runningSandboxCount credentialCount deletionSummary { activeSandboxCount credentialCount } } }`,
		map[string]any{"id": g1})["updateSandboxGroup"].(map[string]any)
	if mutNoCreds["credentialCount"] != nil || mutNoCreds["runningSandboxCount"] != 2 {
		t.Errorf("updateSandboxGroup with credentials off = %v, want running=2 credentialCount=nil", mutNoCreds)
	}
}

// w33/032 (w34-routine/463): GraphQL Query.sandboxes and Mutation.createSandbox
// hydrate startedAt, trigger, source, and sourceBuild.name via Service.withDetails
// when selected (agreeing with Query.sandbox and Query.sandboxesForGroup), keep
// cost null, keep startedAt null while status == "creating", honor
// KeyWorkspaceMembers email gating, and perform zero detail queries when
// detail fields are omitted.
func TestGraphQLSandboxesAndCreateSandboxHydrateDetails(t *testing.T) {
	const (
		ws    = "tea-a"
		email = "ada@example.com"
	)
	groupID := ids.New(ids.SandboxGroup)
	buildID := ids.New(ids.SandboxBuild)

	newFixture := func(t *testing.T, asyncCreate bool) (*idleFixture, graphql.Schema, *countingLifecycleStore, *countingImageStore) {
		t.Helper()
		f := newIdleFixture(t)
		f.svc.Workspace = fakeWorkspace{"id-a": ws, "key-ro": ws, "key-rw": ws}
		f.svc.KeyCreators = coretest.KeyCreators{"key-ro": "id-a", "key-rw": "id-a"}
		f.svc.KeyGrants = staticKeyGrants{grants: map[string]core.KeyGrant{
			"key-ro": core.KeyGrantFromEntries([]string{"sandboxes:read"}),
			"key-rw": core.KeyGrantFromEntries([]string{"sandboxes:read_write", "workspaces:read"}),
		}}
		f.svc.Region = "oregon"
		f.svc.DefaultTemplate = "base"
		f.svc.Templates = map[string]Template{"base": {Image: "debian:12", Entrypoint: []string{"sh", "-c", "sleep 60"}, CPU: "500m", Memory: "512Mi"}}

		groupsSt := newMutableMemGroupStore(ws, store.SandboxGroup{
			ID: groupID, WorkspaceID: ws, Name: "default", Region: "oregon", IsDefault: true, ConcurrencyLimit: 100,
		})
		f.svc.Groups = groupsSt

		lifecycle := &countingLifecycleStore{startEventsLifecycleStore: &startEventsLifecycleStore{spyLifecycleStore: &spyLifecycleStore{}}}
		f.svc.Lifecycle = lifecycle

		digest := "sha256:" + strings.Repeat("a", 64)
		wd := "/app"
		imgStore := &countingImageStore{buildsByGroup: map[string][]store.SandboxBuild{
			groupID: {{
				ID:             buildID,
				WorkspaceID:    ws,
				SandboxGroupID: groupID,
				Name:           "python-ml",
				Status:         store.SandboxBuildSucceeded,
				ImageDigest:    &digest,
				UserIgnored:    true,
				WorkingDir:     &wd,
			}},
		}}
		f.svc.Images = &Images{Registry: RegistryConfig{BaseURL: "http://zot.bex-system.svc.cluster.local:5000"}, Store: imgStore}

		if asyncCreate {
			f.svc.Records = newCreatingMemRecords()
		}

		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: f.svc.GraphQLMutation()}),
			Types:    f.svc.GraphQLTypes(),
		})
		if err != nil {
			t.Fatal(err)
		}
		return f, schema, lifecycle, imgStore
	}

	runGQL := func(t *testing.T, schema graphql.Schema, ctx context.Context, doc string, vars map[string]any) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, RequestString: doc, VariableValues: vars, Context: ctx})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL errors: %v\nquery: %s", res.Errors, doc)
		}
		return res.Data.(map[string]any)
	}

	t.Run("Query.sandboxes matches Query.sandbox and skips withDetails when unselected", func(t *testing.T) {
		f, schema, lifecycle, imgStore := newFixture(t, false)
		groupsSt := f.svc.Groups.(*mutableMemGroupStore)
		createdAt := f.now.Add(-5 * time.Minute)
		readyAt := createdAt.Add(12 * time.Second)
		groupsSt.members["os-old"] = store.SandboxGroupMember{GroupID: groupID}
		groupsSt.members["os-new"] = store.SandboxGroupMember{GroupID: groupID}
		f.os.add("os-old", "Running", createdAt.Add(-time.Minute), "900", map[string]string{
			metadataWorkspace: ws, metadataSandboxGroup: groupID, metadataSourceImage: buildID,
		})
		f.os.add("os-new", "Running", createdAt, "900", map[string]string{
			metadataWorkspace: ws, metadataSandboxGroup: groupID, metadataSourceImage: buildID,
		})
		for _, id := range []string{"os-old", "os-new"} {
			_ = lifecycle.RecordSandboxLifecycleEvent(context.Background(), store.SandboxLifecycleEvent{
				ID: "evt-c-" + id, WorkspaceID: ws, SandboxID: id, LifecycleType: LifecycleCreated,
				Trigger: TriggerManual, Source: SourceDashboard, UserEmail: email, ActorSubject: "id-a", At: createdAt,
			})
			_ = lifecycle.RecordSandboxLifecycleEvent(context.Background(), store.SandboxLifecycleEvent{
				ID: "evt-r-" + id, WorkspaceID: ws, SandboxID: id, LifecycleType: LifecycleReady,
				Trigger: TriggerManual, Source: SourceDashboard, At: readyAt,
			})
		}

		ctx := dashboardCtx("id-a", email)

		// Omitting detail fields runs zero lifecycle/image detail queries.
		_ = runGQL(t, schema, ctx, `{ sandboxes { id status } }`, nil)
		if lifecycle.startEventCalls.Load() != 0 || imgStore.listCalls.Load() != 0 {
			t.Fatalf("unselected Query.sandboxes ran lifecycle=%d image=%d, want 0/0",
				lifecycle.startEventCalls.Load(), imgStore.listCalls.Load())
		}

		// Selecting detail fields hydrates all 4 fields matching Query.sandbox,
		// keeps cost null, and hydrates only the requested page (limit: 1).
		pagedData := runGQL(t, schema, ctx, `{
			sandboxes(limit: 1) {
				id status startedAt trigger source { ... on SandboxEmailSource { email } }
				sourceBuild { id name } cost { amountUsd }
			}
		}`, nil)
		lifecycle.mu.Lock()
		gotIDs := slices.Clone(lifecycle.lastRequested)
		lifecycle.mu.Unlock()
		if !slices.Equal(gotIDs, []string{"os-new"}) {
			t.Fatalf("Query.sandboxes(limit: 1) hydrated %v, want only paged [os-new]", gotIDs)
		}
		single := runGQL(t, schema, ctx, `{
			sandbox(id: "os-new") {
				id status startedAt trigger source { ... on SandboxEmailSource { email } }
				sourceBuild { id name }
			}
		}`, nil)["sandbox"].(map[string]any)
		rows := pagedData["sandboxes"].([]any)
		if len(rows) != 1 {
			t.Fatalf("sandboxes(limit: 1) len = %d, want 1", len(rows))
		}
		listed := rows[0].(map[string]any)
		if listed["id"] != "os-new" {
			t.Fatalf("first paged sandbox = %v, want os-new", listed["id"])
		}
		if listed["startedAt"] != readyAt.UTC().Format(time.RFC3339) || listed["startedAt"] != single["startedAt"] {
			t.Errorf("startedAt = %v, single = %v, want %s", listed["startedAt"], single["startedAt"], readyAt.UTC().Format(time.RFC3339))
		}
		if listed["trigger"] != SourceDashboard || listed["trigger"] != single["trigger"] {
			t.Errorf("trigger = %v, single = %v, want %s", listed["trigger"], single["trigger"], SourceDashboard)
		}
		if src, _ := listed["source"].(map[string]any); src == nil || src["email"] != email {
			t.Errorf("source = %v, want %q", listed["source"], email)
		}
		if sb, _ := listed["sourceBuild"].(map[string]any); sb == nil || sb["id"] != buildID || sb["name"] != "python-ml" {
			t.Errorf("sourceBuild = %v, want id=%s name=python-ml", listed["sourceBuild"], buildID)
		}
		if listed["cost"] != nil {
			t.Errorf("Query.sandboxes cost = %v, want null", listed["cost"])
		}

		// Scoped API key without workspaces:read redacts source email on Query.sandboxes
		// while preserving startedAt, trigger, and sourceBuild.name.
		roData := runGQL(t, schema, keyGraphQLCtx("key-ro"), `{
			sandboxes { id startedAt trigger source { ... on SandboxEmailSource { email } } sourceBuild { id name } }
		}`, nil)
		roRow := roData["sandboxes"].([]any)[0].(map[string]any)
		if roRow["source"] != nil {
			t.Errorf("key-ro leaked source on Query.sandboxes: %v", roRow["source"])
		}
		if roRow["trigger"] != SourceDashboard || roRow["startedAt"] == nil || roRow["sourceBuild"].(map[string]any)["name"] != "python-ml" {
			t.Errorf("key-ro lost non-email details on Query.sandboxes: %v", roRow)
		}
	})

	t.Run("Mutation.createSandbox async creating keeps startedAt null and hydrates trigger, source, sourceBuild", func(t *testing.T) {
		f, schema, lifecycle, imgStore := newFixture(t, true)
		// Hold finishCreate so the sandbox stays creating during the mutation,
		// then release on cleanup so no goroutine outlives the test.
		f.os.createListed = make(chan struct{})
		f.os.createReady = make(chan struct{})
		t.Cleanup(func() {
			close(f.os.createListed)
			close(f.os.createReady)
			f.settleCreates()
		})

		ctx := dashboardCtx("id-a", email)

		// Omitting detail fields skips withDetails completely.
		_ = runGQL(t, schema, ctx, `mutation($g: String!, $b: String!) {
			createSandbox(sandboxGroupId: $g, buildId: $b) { id status }
		}`, map[string]any{"g": groupID, "b": buildID})
		if lifecycle.startEventCalls.Load() != 0 || imgStore.listCalls.Load() != 0 {
			t.Fatalf("unselected createSandbox ran lifecycle=%d image=%d, want 0/0",
				lifecycle.startEventCalls.Load(), imgStore.listCalls.Load())
		}

		// Selecting detail fields hydrates trigger, source, and sourceBuild.name
		// while startedAt stays null because status == "creating".
		created := runGQL(t, schema, ctx, `mutation($g: String!, $b: String!) {
			createSandbox(sandboxGroupId: $g, buildId: $b) {
				id status startedAt trigger source { ... on SandboxEmailSource { email } }
				sourceBuild { id name } cost { amountUsd }
			}
		}`, map[string]any{"g": groupID, "b": buildID})["createSandbox"].(map[string]any)
		if created["status"] != string(StatusCreating) {
			t.Fatalf("async create status = %v, want creating", created["status"])
		}
		if created["startedAt"] != nil {
			t.Errorf("async creating sandbox startedAt = %v, want null", created["startedAt"])
		}
		if created["trigger"] != SourceDashboard {
			t.Errorf("async creating sandbox trigger = %v, want %s", created["trigger"], SourceDashboard)
		}
		if src, _ := created["source"].(map[string]any); src == nil || src["email"] != email {
			t.Errorf("async creating sandbox source = %v, want %q", created["source"], email)
		}
		if sb, _ := created["sourceBuild"].(map[string]any); sb == nil || sb["id"] != buildID || sb["name"] != "python-ml" {
			t.Errorf("async creating sandbox sourceBuild = %v, want id=%s name=python-ml", created["sourceBuild"], buildID)
		}
		if created["cost"] != nil {
			t.Errorf("createSandbox cost = %v, want null", created["cost"])
		}

		// Listing the same creating sandbox via Query.sandboxes also hydrates
		// trigger/source/sourceBuild while keeping startedAt null.
		listedCreating := runGQL(t, schema, ctx, `{
			sandboxes(status: ["creating"]) {
				id status startedAt trigger source { ... on SandboxEmailSource { email } }
				sourceBuild { id name }
			}
		}`, nil)["sandboxes"].([]any)
		foundCreated := false
		for _, raw := range listedCreating {
			row := raw.(map[string]any)
			if row["id"] != created["id"] {
				continue
			}
			foundCreated = true
			if row["startedAt"] != nil || row["trigger"] != SourceDashboard ||
				row["source"].(map[string]any)["email"] != email ||
				row["sourceBuild"].(map[string]any)["name"] != "python-ml" {
				t.Errorf("Query.sandboxes creating row = %v", row)
			}
		}
		if !foundCreated {
			t.Fatalf("Query.sandboxes(status: [creating]) omitted newly created %v: %v", created["id"], listedCreating)
		}
	})

	t.Run("Mutation.createSandbox sync running populates startedAt alongside trigger, source, sourceBuild", func(t *testing.T) {
		_, schema, _, _ := newFixture(t, false)
		created := runGQL(t, schema, dashboardCtx("id-a", email), `mutation($g: String!, $b: String!) {
			createSandbox(sandboxGroupId: $g, buildId: $b) {
				id status startedAt trigger source { ... on SandboxEmailSource { email } }
				sourceBuild { id name }
			}
		}`, map[string]any{"g": groupID, "b": buildID})["createSandbox"].(map[string]any)
		if created["status"] != string(StatusRunning) {
			t.Fatalf("sync create status = %v, want running", created["status"])
		}
		if created["startedAt"] == nil {
			t.Errorf("sync running sandbox startedAt = nil, want timestamp")
		}
		if created["trigger"] != SourceDashboard {
			t.Errorf("sync running sandbox trigger = %v, want %s", created["trigger"], SourceDashboard)
		}
		if src, _ := created["source"].(map[string]any); src == nil || src["email"] != email {
			t.Errorf("sync running sandbox source = %v, want %q", created["source"], email)
		}
		if sb, _ := created["sourceBuild"].(map[string]any); sb == nil || sb["id"] != buildID || sb["name"] != "python-ml" {
			t.Errorf("sync running sandbox sourceBuild = %v, want id=%s name=python-ml", created["sourceBuild"], buildID)
		}
	})
}
