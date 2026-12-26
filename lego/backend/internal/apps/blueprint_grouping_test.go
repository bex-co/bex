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

// blueprint_grouping_test.go covers the w8/m20 grouping hardening: quota
// refusal, audit emission, idempotent re-sync (no ACL churn), and the
// disconnect reclaim flow. The transactional rollback itself is proven
// against real Postgres in internal/store.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type groupingAuditSink struct {
	mu     sync.Mutex
	events []core.AuditEvent
}

func (s *groupingAuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, ev)
	return nil
}

func (s *groupingAuditSink) groupingEvents() []core.AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []core.AuditEvent
	for _, ev := range s.events {
		if groupingVerb(ev.Verb) {
			out = append(out, ev)
		}
	}
	return out
}

// groupingVerbs are the verbs a Blueprint's grouping writes record: the
// project and environment verbs whose rows Render names (w37/012, w37/029).
var groupingVerbs = map[string]bool{
	"projects.CreateWithEnvironments":      true,
	"environments.Create":                  true,
	"environments.DeleteIfEmpty":           true,
	"projects.DeleteIfEmpty":               true,
	core.AuditVerbSetEnvironmentProtection: true,
	core.AuditVerbSetEnvironmentIsolation:  true,
}

func groupingVerb(verb string) bool { return groupingVerbs[verb] }

const groupedManifest = `version: "1"
projects:
  - name: platform
    environments:
      - name: production
        networking:
          isolation: enabled
        permissions:
          protection: enabled
        services:
          - type: web
            name: web
            runtime: image
            image:
              url: nginx:alpine
`

func TestBlueprintGroupingQuotaRefusesWithCodedError(t *testing.T) {
	st := &blueprintGroupingTestStore{recordingStore: &recordingStore{}}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, st)
	svc.BlueprintGroups = st
	svc.Environments = st
	svc.MaxGroupings = 1
	// The workspace already holds one project — creating the manifest's new
	// project would exceed the cap.
	st.projects = append(st.projects, store.Project{ID: "prj-existing", TenantID: "tea-a", Name: "held"})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	_, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: groupedManifest})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_GROUPING_LIMIT" {
		t.Fatalf("over-quota deploy error = %v, want BLUEPRINT_GROUPING_LIMIT", err)
	}
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("quota refusal must be conflict-class, got %v", err)
	}

	// 0 disables the cap.
	svc.MaxGroupings = 0
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: groupedManifest}); err != nil {
		t.Fatalf("uncapped deploy: %v", err)
	}
}

func TestBlueprintGroupingAuditAndIdempotentResync(t *testing.T) {
	st := &blueprintGroupingTestStore{recordingStore: &recordingStore{}}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, st)
	svc.BlueprintGroups = st
	svc.Environments = st
	sink := &groupingAuditSink{}
	svc.Audit = sink
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: groupedManifest}); err != nil {
		t.Fatal(err)
	}
	first := sink.groupingEvents()
	if len(first) != 2 {
		t.Fatalf("first sync grouping audit events = %+v, want the project's create + the environment's", first)
	}
	if first[0].Verb != "projects.CreateWithEnvironments" || first[1].Verb != "environments.Create" {
		t.Fatalf("audit verbs = %q, %q", first[0].Verb, first[1].Verb)
	}
	if first[0].Caller != "id-a" || first[0].Resource != core.WorkspaceObject("tea-a") {
		t.Fatalf("audit attribution = %+v", first[0])
	}
	aclAfterFirst := st.aclWrites

	// Unchanged re-sync: no new grouping rows, no ACL churn, no new audit rows.
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: groupedManifest}); err != nil {
		t.Fatal(err)
	}
	if len(st.projects) != 1 || len(st.environments) != 1 {
		t.Fatalf("re-sync duplicated groupings: %d projects, %d environments", len(st.projects), len(st.environments))
	}
	if st.aclWrites != aclAfterFirst {
		t.Fatalf("idempotent re-sync rewrote the environment ACL (%d → %d writes)", aclAfterFirst, st.aclWrites)
	}
	if again := sink.groupingEvents(); len(again) != len(first) {
		t.Fatalf("idempotent re-sync emitted spurious audit events: %+v", again[len(first):])
	}
}

type fakeGroupingReclaimer struct {
	pairs       []store.GroupingPair
	removedEnvs []store.Environment
	removedPrj  []store.Project
}

func (f *fakeGroupingReclaimer) ReclaimEmptyBlueprintGroupings(_ context.Context, _ string, pairs []store.GroupingPair, _, _ map[string]bool) ([]store.Environment, []store.Project, error) {
	f.pairs = pairs
	return f.removedEnvs, f.removedPrj, nil
}

func TestDisconnectBlueprintSweepsMintedGroupings(t *testing.T) {
	fs := newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app",
		Branch: "main", Path: CanonicalBlueprintFilename, Manifest: groupedManifest,
		Status: "active", Name: "app",
	})
	reclaimer := &fakeGroupingReclaimer{
		removedEnvs: []store.Environment{{ID: "env-d0000000000000000001", ProjectID: "prj-d0000000000000000001", TenantID: "tea-a", Name: "production"}},
		removedPrj:  []store.Project{{ID: "prj-d0000000000000000001", TenantID: "tea-a", Name: "platform"}},
	}
	sink := &groupingAuditSink{}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}, Audit: sink}, Blueprints: fs, GroupingReclaim: reclaimer}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})

	if err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a"); err != nil {
		t.Fatal(err)
	}
	if len(reclaimer.pairs) != 1 || reclaimer.pairs[0] != (store.GroupingPair{Project: "platform", Environment: "production"}) {
		t.Fatalf("reclaim pairs = %+v", reclaimer.pairs)
	}
	events := sink.groupingEvents()
	if len(events) != 2 || events[0].Verb != "environments.DeleteIfEmpty" || events[1].Verb != "projects.DeleteIfEmpty" {
		t.Fatalf("reclaim audit events = %+v", events)
	}
	// w8/m37 t001: the disconnected row reads as absent on ordinary lookups,
	// while the stored row itself stays disconnected (durable, not deleted).
	if _, err := fs.GetBlueprint(context.Background(), "blp-1", "tea-a"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("disconnected blueprint read = %v, want not-found absence", err)
	}
	if b := fs.blueprints["blp-1"]; b.Status != "disconnected" || b.AutoSync {
		t.Fatalf("stored blueprint must stay disconnected, got %+v", b)
	}
}

// storeGroupingReclaimer reclaims st's groupings as the PG store does: each
// named environment with no access settings that no service row is placed in,
// then each named project left with no environment.
type storeGroupingReclaimer struct{ st *blueprintGroupingTestStore }

func (r storeGroupingReclaimer) ReclaimEmptyBlueprintGroupings(_ context.Context, tenantID string, pairs []store.GroupingPair, _, _ map[string]bool) (environments []store.Environment, projects []store.Project, _ error) {
	st := r.st
	occupied := map[string]bool{}
	for _, row := range st.appCreates {
		occupied[row.EnvironmentID] = true
	}
	var candidates []store.Project
	for _, pair := range pairs {
		i := slices.IndexFunc(st.projects, func(p store.Project) bool { return p.TenantID == tenantID && p.Name == pair.Project })
		if i < 0 {
			continue
		}
		project := st.projects[i]
		if !slices.Contains(candidates, project) {
			candidates = append(candidates, project)
		}
		j := slices.IndexFunc(st.environments, func(e store.Environment) bool { return e.ProjectID == project.ID && e.Name == pair.Environment })
		if j < 0 || occupied[st.environments[j].ID] || st.environments[j].ACLBearing() {
			continue
		}
		environments = append(environments, st.environments[j])
		st.environments = slices.Delete(st.environments, j, j+1)
	}
	for _, project := range candidates {
		if slices.ContainsFunc(st.environments, func(e store.Environment) bool { return e.ProjectID == project.ID }) {
			continue
		}
		projects = append(projects, project)
		st.projects = slices.DeleteFunc(st.projects, func(p store.Project) bool { return p.ID == project.ID })
	}
	return environments, projects, nil
}

// w37/012: the projects and environments a Blueprint creates are recorded as
// the project and environment verbs record their own — Render's
// CreateProjectEvent and one CreateEnvironmentEvent per environment, after
// the project's row — and those its disconnect reclaims as one
// DeleteEnvironmentEvent each, then DeleteProjectEvent, each naming the prj-
// or evm- id and the name, as a project created or deleted over the API is
// logged (w37/m949). A refused apply records none.
func TestBlueprintGroupingsRecordTheProjectAndEnvironmentEvents(t *testing.T) {
	const manifest = `version: "1"
projects:
  - name: platform
    environments:
      - name: production
        services:
          - type: web
            name: web
            runtime: image
            image:
              url: nginx:alpine
  - name: tools
    environments:
      - name: staging
      - name: preview
`
	st := &blueprintGroupingTestStore{recordingStore: &recordingStore{}}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, st)
	svc.BlueprintGroups = st
	svc.Environments = st
	sink := &groupingAuditSink{}
	svc.Audit = sink
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "oauth2"})
	rows := func(from int) []string {
		t.Helper()
		var out []string
		for _, ev := range sink.groupingEvents()[from:] {
			if ev.Caller != "id-a" || ev.Resource != core.WorkspaceObject("tea-a") || ev.Outcome != core.AuditAllowed || ev.Relation != core.RelCanCreate {
				t.Errorf("%s row = %+v, want an allowed can_create row by id-a in tea-a", ev.Verb, ev)
			}
			out = append(out, ev.Verb+" "+ev.Target+" "+ev.TargetName)
		}
		return out
	}

	// Refused by the grouping cap before any write: no row.
	held := store.Project{ID: ids.New(ids.Project), TenantID: "tea-a", Name: "held"}
	st.projects = []store.Project{held}
	svc.MaxGroupings = 1
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err == nil {
		t.Fatal("an apply over the grouping cap succeeded")
	}
	if got := rows(0); len(got) != 0 {
		t.Fatalf("a refused apply recorded %v", got)
	}
	st.projects, svc.MaxGroupings = nil, 0

	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest}); err != nil {
		t.Fatal(err)
	}
	project := func(name string) store.Project {
		t.Helper()
		i := slices.IndexFunc(st.projects, func(p store.Project) bool { return p.Name == name })
		if i < 0 {
			t.Fatalf("no project %s in %+v", name, st.projects)
		}
		return st.projects[i]
	}
	platform, tools := project("platform"), project("tools")
	environment := func(p store.Project, name string) string {
		t.Helper()
		e := storedEnvironment(t, st, p.Name, name)
		public := ids.EnvironmentPublicID(e.ID)
		if !strings.HasPrefix(public, "evm-") {
			t.Fatalf("environment %s/%s has no public evm- id: %q", p.Name, name, public)
		}
		return "environment:" + public
	}
	production, staging, preview := environment(platform, "production"), environment(tools, "staging"), environment(tools, "preview")
	created := []string{
		"projects.CreateWithEnvironments project:" + platform.ID + " platform",
		"environments.Create " + production + " production",
		"projects.CreateWithEnvironments project:" + tools.ID + " tools",
		"environments.Create " + staging + " staging",
		"environments.Create " + preview + " preview",
	}
	if got := rows(0); !slices.Equal(got, created) {
		t.Fatalf("the apply recorded\n  %v\nwant\n  %v", got, created)
	}

	// The disconnect reclaims tools and its two empty environments; platform
	// keeps the service it holds, and with it its environment.
	svc.Blueprints = newFakeBlueprintStore(store.Blueprint{
		ID: "blp-1", TenantID: "tea-a", Repo: "https://github.com/a/app", Branch: "main",
		Path: CanonicalBlueprintFilename, Manifest: manifest, Status: "active", Name: "app",
	})
	svc.GroupingReclaim = storeGroupingReclaimer{st}
	if err := svc.DisconnectBlueprint(ctx, "blp-1", "tea-a"); err != nil {
		t.Fatal(err)
	}
	reclaimed := []string{
		"environments.DeleteIfEmpty " + staging + " staging",
		"environments.DeleteIfEmpty " + preview + " preview",
		"projects.DeleteIfEmpty project:" + tools.ID + " tools",
	}
	if got := rows(len(created)); !slices.Equal(got, reclaimed) {
		t.Fatalf("the disconnect recorded\n  %v\nwant\n  %v", got, reclaimed)
	}
	if len(st.projects) != 1 || st.projects[0].ID != platform.ID {
		t.Fatalf("projects after the disconnect = %+v, want platform alone", st.projects)
	}
}

// narrowedAfterList is a store whose environments another call gives new IP
// rules each time a sync has listed them.
type narrowedAfterList struct {
	*blueprintGroupingTestStore
	lists int
	rules []core.IPAllowListEntry
	lost  bool // a write put back rules the sync had listed
	wrote store.Environment
}

func (s *narrowedAfterList) UpdateEnvironmentACL(ctx context.Context, id string, patch store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	before, after, err = s.blueprintGroupingTestStore.UpdateEnvironmentACL(ctx, id, patch)
	s.wrote, s.lost = after, s.lost || !slices.Equal(after.IPAllowList, s.rules)
	return before, after, err
}

func (s *narrowedAfterList) ListEnvironments(ctx context.Context, projectID string) ([]store.Environment, error) {
	listed, err := s.blueprintGroupingTestStore.ListEnvironments(ctx, projectID)
	s.lists++
	s.rules = []core.IPAllowListEntry{{CIDRBlock: fmt.Sprintf("203.0.113.%d/32", s.lists)}}
	for i := range s.environments {
		s.environments[i].IPAllowList = s.rules
	}
	return listed, err
}

// w34-routine/632: a sync that changes an environment's protection or isolation
// keeps the IP rules another call saved since the sync read the environment.
func TestBlueprintKeepsIPRulesSavedDuringTheSync(t *testing.T) {
	base := groupedImageService("shop", "staging")
	for name, block := range map[string]string{"protection": protectionBlock("enabled"), "isolation": isolationBlock("enabled")} {
		t.Run(name, func(t *testing.T) {
			st := &narrowedAfterList{blueprintGroupingTestStore: &blueprintGroupingTestStore{recordingStore: &recordingStore{}}}
			svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, st)
			svc.BlueprintGroups = st
			svc.Environments = st
			ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: base}); err != nil {
				t.Fatalf("initial deploy: %v", err)
			}
			if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: declaringEnvironment(t, base, "shop", "staging", block)}); err != nil {
				t.Fatalf("sync: %v", err)
			}
			if e := st.wrote; e.Name != "staging" || (name == "protection") != (e.ProtectedStatus == core.ProtectedStatusProtected) || (name == "isolation") != e.NetworkIsolationEnabled || st.lost {
				t.Errorf("the sync left %+v (lost rules: %v), want staging with its %s and the rules saved since", e, st.lost, name)
			}
		})
	}
}

// w34-routine/633: a sync that saved an environment's isolation and could not
// enforce it fails, and the next sync enforces it, though it changes nothing. A
// sync that ends an isolation enforces it until the end. A Blueprint that
// declares no isolation enforces none.
func TestBlueprintSyncEnforcesTheIsolationItDeclares(t *testing.T) {
	base := groupedImageService("shop", "staging")
	st := &blueprintGroupingTestStore{recordingStore: &recordingStore{}}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, st)
	svc.BlueprintGroups = st
	svc.Environments = st
	var enforced []bool // the isolation saved each time
	down := errors.New("api server unavailable")
	var refused *bool // the saved isolation that is not enforced
	svc.EnforceIsolation = func(_ context.Context, workspaceID string) error {
		if workspaceID != "tea-a" {
			t.Errorf("enforced isolation in %q, want tea-a", workspaceID)
		}
		saved := storedEnvironment(t, st, "shop", "staging").NetworkIsolationEnabled
		enforced = append(enforced, saved)
		if refused != nil && *refused == saved {
			return down
		}
		return nil
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	sync := func(manifest string) error {
		_, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: manifest})
		return err
	}
	if err := sync(base); err != nil || len(enforced) != 0 {
		t.Fatalf("a sync that declares no isolation = %v and enforced %v, want none", err, enforced)
	}
	for on, want := range map[bool][]bool{true: {true, true}, false: {true, false, false}} {
		enforced, refused = nil, nil
		if err := sync(declaringEnvironment(t, base, "shop", "staging", isolationBlock(map[bool]string{true: "disabled", false: "enabled"}[on]))); err != nil {
			t.Fatal(err)
		}
		manifest := declaringEnvironment(t, base, "shop", "staging", isolationBlock(map[bool]string{true: "enabled", false: "disabled"}[on]))
		enforced, refused = nil, &on
		if err := sync(manifest); !errors.Is(err, down) {
			t.Errorf("isolation %v that is not enforced = %v, want the failure", on, err)
		}
		refused = nil
		if err := sync(manifest); err != nil {
			t.Errorf("the same sync again: %v", err)
		}
		if !slices.Equal(enforced, want) {
			t.Errorf("isolation %v: the two syncs enforced %v, want %v", on, enforced, want)
		}
	}
}

// w37/029: a Blueprint sync that changes an existing environment's protection
// or network isolation records Render's per-setting events (environments.SetProtection
// -> ChangeEnvironmentProtectionEvent, environments.SetNetworkIsolation ->
// UpdateEnvironmentIsolatedEvent) by evm- id and name under can_manage, in the
// order environments.Service.applyACL uses, with no bex-only
// apps.BlueprintGrouping.* row; a re-sync that changes nothing and a refused
// sync record none.
func TestBlueprintEnvironmentControlsRecordRenderEvents(t *testing.T) {
	base := groupedImageService("shop", "staging")
	st := &blueprintGroupingTestStore{recordingStore: &recordingStore{}}
	svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a"}, st)
	svc.BlueprintGroups = st
	svc.Environments = st
	sink := &groupingAuditSink{}
	svc.Audit = sink
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})

	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: base}); err != nil {
		t.Fatalf("initial deploy: %v", err)
	}
	prodEnv := storedEnvironment(t, st, "shop", "production")
	prodPublic := ids.EnvironmentPublicID(prodEnv.ID)
	if !strings.HasPrefix(prodPublic, "evm-") {
		t.Fatalf("shop/production has no public evm- id: %q", prodPublic)
	}
	prodTarget := "environment:" + prodPublic
	rows := func(from int) []string {
		t.Helper()
		var out []string
		for _, ev := range sink.groupingEvents()[from:] {
			if ev.Caller != "id-a" || ev.Resource != core.WorkspaceObject("tea-a") || ev.Outcome != core.AuditAllowed || ev.Relation != core.RelCanManage {
				t.Errorf("%s row = %+v, want an allowed can_manage row by id-a in tea-a", ev.Verb, ev)
			}
			out = append(out, ev.Verb+" "+ev.Target+" "+ev.TargetName)
		}
		return out
	}

	steps := []struct {
		name     string
		manifest string
		want     []string
	}{
		{
			name:     "protect existing environment",
			manifest: declaringEnvironment(t, base, "shop", "production", protectionBlock("enabled")),
			want:     []string{core.AuditVerbSetEnvironmentProtection + " " + prodTarget + " production"},
		},
		{
			name:     "idempotent re-sync with same protection",
			manifest: declaringEnvironment(t, base, "shop", "production", protectionBlock("enabled")),
		},
		{
			name:     "re-sync omitting controls preserves state with no event",
			manifest: base,
		},
		{
			name:     "unprotect existing environment",
			manifest: declaringEnvironment(t, base, "shop", "production", protectionBlock("disabled")),
			want:     []string{core.AuditVerbSetEnvironmentProtection + " " + prodTarget + " production"},
		},
		{
			name:     "re-sync already unprotected",
			manifest: declaringEnvironment(t, base, "shop", "production", protectionBlock("disabled")),
		},
		{
			name:     "enable network isolation",
			manifest: declaringEnvironment(t, base, "shop", "production", isolationBlock("enabled")),
			want:     []string{core.AuditVerbSetEnvironmentIsolation + " " + prodTarget + " production"},
		},
		{
			name:     "re-sync already isolated",
			manifest: declaringEnvironment(t, base, "shop", "production", isolationBlock("enabled")),
		},
		{
			name:     "disable network isolation",
			manifest: declaringEnvironment(t, base, "shop", "production", isolationBlock("disabled")),
			want:     []string{core.AuditVerbSetEnvironmentIsolation + " " + prodTarget + " production"},
		},
		{
			name:     "change protection and isolation together",
			manifest: declaringEnvironment(t, base, "shop", "production", protectionBlock("enabled")+isolationBlock("enabled")),
			want: []string{
				core.AuditVerbSetEnvironmentProtection + " " + prodTarget + " production",
				core.AuditVerbSetEnvironmentIsolation + " " + prodTarget + " production",
			},
		},
	}

	for _, step := range steps {
		before := len(sink.groupingEvents())
		if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: step.manifest}); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if got := rows(before); !slices.Equal(got, step.want) {
			t.Fatalf("%s recorded\n  %v\nwant\n  %v", step.name, got, step.want)
		}
	}

	// Refused by can_manage: records no allowed control row.
	beforeRefusal := len(sink.groupingEvents())
	svc.Authz = denyRelationChecker{deny: core.RelCanManage}
	refusedManifest := declaringEnvironment(t, base, "shop", "production", protectionBlock("disabled")+isolationBlock("disabled"))
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: refusedManifest}); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("denied control change = %v, want ErrForbidden", err)
	}
	if got := rows(beforeRefusal); len(got) != 0 {
		t.Fatalf("denied control change recorded %v, want none", got)
	}

	sink.mu.Lock()
	defer sink.mu.Unlock()
	for _, ev := range sink.events {
		if strings.HasPrefix(ev.Verb, "apps.BlueprintGrouping.") {
			t.Errorf("recorded bex-only grouping row %+v", ev)
		}
	}
}

// A Blueprint sets an environment's protection and isolation only for a
// credential the environment API lets set them, on a new environment as on an
// existing one, whether or not the store applies groupings in a transaction. A
// grouping that sets neither, or repeats what the environment has, asks nothing
// of it, and a push's own sync, which carries no credential, keeps what its
// relation check gives it.
func TestBlueprintEnvironmentSettingsAskTheCredentialClass(t *testing.T) {
	keyOf := func(id string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}
	appOf := func(client string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: core.MethodOAuth2, Human: true, ClientID: client,
			CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite})
	}
	type caller struct {
		name     string
		ctx      context.Context
		classed  bool // its class may set them
		existing bool // it may change an existing environment's
	}
	callers := []caller{
		{"a session", asMember("id-a"), true, true},
		{"the bex CLI", appOf(cliClient), true, true},
		{"an Admin's API key", keyOf("key-a"), true, true},
		{"a connected app", appOf("claude"), false, false},
		{"an API key with no creator", keyOf("key-old"), false, false},
		{"a push's own sync", core.WithBlueprintSync(core.WithActingTenant(context.Background(), "tea-a")), true, false},
	}
	production := parsedGrouping{projectName: "platform", environmentName: "production"}
	with := func(g parsedGrouping, set func(*parsedGrouping)) parsedGrouping {
		set(&g)
		return g
	}
	protection := func(status string) func(*parsedGrouping) {
		return func(g *parsedGrouping) { g.protectionSpecified, g.protectedStatus = true, status }
	}
	isolation := func(on bool) func(*parsedGrouping) {
		return func(g *parsedGrouping) { g.isolationSpecified, g.networkIsolationEnabled = true, on }
	}
	created := parsedGrouping{projectName: "platform", environmentName: "new"}
	for _, tc := range []struct {
		name     string
		grouping parsedGrouping
		asks     func(caller) bool // nil when it changes no setting
	}{
		{"ends protection", with(production, protection(core.ProtectedStatusUnprotected)), func(c caller) bool { return c.existing }},
		{"ends isolation", with(production, isolation(false)), func(c caller) bool { return c.existing }},
		{"creates a protected environment", with(created, protection(core.ProtectedStatusProtected)), func(c caller) bool { return c.classed }},
		{"creates an isolated environment", with(created, isolation(true)), func(c caller) bool { return c.classed }},
		{"repeats protection", with(production, protection(core.ProtectedStatusProtected)), nil},
		{"repeats isolation", with(production, isolation(true)), nil},
		{"sets neither", production, nil},
		{"creates a default environment", with(created, isolation(false)), nil},
	} {
		for _, c := range callers {
			for _, transactional := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/transaction=%v", tc.name, c.name, transactional), func(t *testing.T) {
					st, _ := seededProtectedEnvironmentStore()
					svc, _ := newTenantStoreService(fakeWorkspace{"id-a": "tea-a", "key-a": "tea-a", "key-old": "tea-a"}, st)
					svc.Authz = allowAllRelations{}
					svc.PlatformClients = coretest.PlatformClients{cliClient: true}
					svc.KeyCreators = coretest.KeyCreators{"key-a": "id-a", "key-old": ""}
					svc.BlueprintGroups = st
					if transactional {
						svc.BlueprintGroupsTx = passThroughGroupingTx{groups: st}
					}
					_, held, err := svc.applyBlueprintGroupings(c.ctx, []parsedGrouping{tc.grouping})
					if err == nil {
						err = svc.applyHeldControls(c.ctx, held)
					}
					wrote := 0
					if tc.asks != nil {
						wrote = 1
					}
					if tc.asks == nil || tc.asks(c) {
						if err != nil || st.aclWrites != wrote {
							t.Fatalf("apply = %v with %d setting writes, want applied with %d", err, st.aclWrites, wrote)
						}
						return
					}
					if !errors.Is(err, core.ErrForbidden) || st.aclWrites != 0 {
						t.Fatalf("apply = %v with %d setting writes, want refused with none", err, st.aclWrites)
					}
					if class := svc.AuthorizeExportClass(c.ctx); (class == nil) != c.classed || class != nil && !errors.Is(err, class) {
						t.Fatalf("apply = %v, want the credential class's refusal %v", err, class)
					}
				})
			}
		}
	}
}
