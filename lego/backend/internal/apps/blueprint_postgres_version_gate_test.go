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
	"errors"
	"reflect"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A Blueprint never changes an existing database's major version. Render's
// Blueprint spec says of postgresMajorVersion: "You can't modify this value
// after creation", and its in-place upgrade is the dashboard's guided page.
// From #265 until w8/422 a raised value upgraded the database through the
// sync, judged only by the upgrade verb's I/O-free checks: a database with
// pg_similarity installed went down for an upgrade pg_upgrade then refused,
// and an unbacked durable one upgraded with no backup to return to.
func versionedLiveDB(version, current, phase string) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Name: "db", Plan: "basic-1gb", Version: version, StorageGB: 10},
		Status:     appv1alpha1.DatabaseStatus{CurrentVersion: current, Phase: appv1alpha1.DatabasePhase(phase)},
	}
}

func seededVersionedDB() *appv1alpha1.Database {
	return versionedLiveDB("16", "16", "")
}

// versionedBlueprintService is newService with databases seeded: the
// store-off shape other Blueprint datastore tests use (no Workspace resolver,
// fixtures in the shared namespace).
func versionedBlueprintService(dbs ...*appv1alpha1.Database) (*Service, client.Client) {
	objs := make([]client.Object, len(dbs))
	for i, d := range dbs {
		objs[i] = d
	}
	cl := fakeClient(objs...)
	return &Service{
		Base:          &core.Base{Client: cl, Namespace: "default"},
		DomainTraffic: allowDomainTraffic{},
	}, cl
}

func storedBlueprintDB(t *testing.T, cl client.Client) *appv1alpha1.Database {
	t.Helper()
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "db"}, &db); err != nil {
		t.Fatal(err)
	}
	return &db
}

// The truth table crosses the version the database has (stored; mid-upgrade;
// stored without one, observed or not) with the declaration: the major it has
// is a no-op that never rewrites the spec, and every other value, higher or
// lower, is refused in Render's sentence naming the major the file may
// declare, with the spec untouched.
func TestBlueprintPostgresMajorVersionIsImmutable(t *testing.T) {
	t.Parallel()
	fields := map[string]BlueprintField{"postgresMajorVersion": {}}
	for _, tc := range []struct {
		name     string
		live     *appv1alpha1.Database
		declared string
		has      string // the major the database has; "" when the declaration is accepted
	}{
		{name: "the stored major", live: versionedLiveDB("16", "16", ""), declared: "16"},
		{name: "an upgrade 16 to 17", live: versionedLiveDB("16", "16", ""), declared: "17", has: "16"},
		{name: "an upgrade 15 to 18", live: versionedLiveDB("15", "15", ""), declared: "18", has: "15"},
		{name: "a downgrade 16 to 15", live: versionedLiveDB("16", "16", ""), declared: "15", has: "16"},
		{name: "a move from 18 to 19", live: versionedLiveDB("18", "18", ""), declared: "19", has: "18"},
		{name: "mid-upgrade: the target", live: versionedLiveDB("18", "15", "Upgrading"), declared: "18"},
		{name: "mid-upgrade: the source", live: versionedLiveDB("18", "15", "Upgrading"), declared: "15", has: "18"},
		{name: "unversioned: the observed major", live: versionedLiveDB("", "16", ""), declared: "16"},
		{name: "unversioned: an upgrade", live: versionedLiveDB("", "16", ""), declared: "18", has: "16"},
		{name: "unversioned and unobserved: the default", live: versionedLiveDB("", "", ""), declared: appv1alpha1.DefaultPostgresVersion},
		{name: "unversioned and unobserved: another major", live: versionedLiveDB("", "", ""), declared: "16", has: appv1alpha1.DefaultPostgresVersion},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			want := appv1alpha1.DatabaseSpec{Version: tc.declared}
			probe := tc.live.DeepCopy()
			changed, err := ApplyBlueprintDatabaseSpec(probe, want, fields, blueprintTestNow)
			if tc.has != "" {
				var conflict *BlueprintFieldConflictError
				if !errors.As(err, &conflict) || conflict.Path != "postgresMajorVersion" {
					t.Fatalf("want a postgresMajorVersion conflict, got changed=%v err=%v", changed, err)
				}
				if conflict.Message != blueprintVersionImmutableMessage(tc.has) ||
					!strings.HasPrefix(conflict.Message, "You can't modify this value after creation.") ||
					!strings.Contains(conflict.Message, `declare "`+tc.has+`"`) {
					t.Fatalf("refusal = %q, want Render's sentence naming %s", conflict.Message, tc.has)
				}
				if !reflect.DeepEqual(probe.Spec, tc.live.Spec) || !reflect.DeepEqual(probe.Annotations, tc.live.Annotations) {
					t.Fatalf("the refusal mutated the database: %#v", probe)
				}
				return
			}
			if err != nil || changed || !reflect.DeepEqual(probe.Spec, tc.live.Spec) {
				t.Fatalf("declaring the major the database has: changed=%v err=%v spec=%#v", changed, err, probe.Spec)
			}
			blueprintDatabaseAgreement(t, tc.live, want, fields)
		})
	}
}

// The finding (w8/422): a basic database on 15 with pg_similarity installed,
// whose file is raised to 18. The API's upgrade verb refuses that upgrade
// before any downtime (TestUpgradeRefusedWhileABlockingExtensionIsInstalled);
// the Blueprint refuses any raise without reading the database at all, so
// what the database has installed, or whether it has a backup, cannot let one
// through. Validate, plan, manual sync, the one-step deploy and auto-sync all
// refuse at databases[0].postgresMajorVersion, and nothing is written: the
// database keeps its spec, its resourceVersion and no upgrade run.
func TestBlueprintRaisingPostgresMajorVersionIsRefusedBeforeAnyWrite(t *testing.T) {
	svc, fs := ownershipService(t)
	ctx := ownershipCtx()
	const created = "databases:\n  - name: db\n    plan: basic-256mb\n    postgresMajorVersion: \"15\"\n"
	svc.GitFetcher = fakeBlueprintFetcher{contents: created}
	bp, err := svc.CreateBlueprint(ctx, "tea-a", CreateBlueprintRequest{Repo: "https://github.com/acme/similarity", Branch: "main"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// The operator reports the database running 15.
	var list appv1alpha1.DatabaseList
	if err := svc.Client.List(context.Background(), &list); err != nil || len(list.Items) != 1 {
		t.Fatalf("databases = %+v, %v; want the one the Blueprint created", list.Items, err)
	}
	live := list.Items[0]
	live.Status.CurrentVersion, live.Status.Phase = "15", appv1alpha1.DBPhaseReady
	if err := svc.Client.Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
	key := client.ObjectKeyFromObject(&live)
	var before appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), key, &before); err != nil || before.Spec.Version != "15" {
		t.Fatalf("seeded database = %+v, %v; want spec.version 15", before.Spec, err)
	}

	raised := strings.Replace(created, `"15"`, `"18"`, 1)
	svc.GitFetcher = fakeBlueprintFetcher{contents: raised}
	sentence := blueprintVersionImmutableMessage("15")

	v, err := svc.ValidateBlueprint(ctx, "", raised, bp.ID)
	if err != nil || v.Valid || len(v.Errors) != 1 {
		t.Fatalf("validate = %+v, %v; want the one version refusal", v, err)
	}
	if e := v.Errors[0]; e.Path == nil || *e.Path != "databases[0].postgresMajorVersion" || !strings.Contains(e.Error, sentence) {
		t.Fatalf("validate refusal = %q at %v, want %q at databases[0].postgresMajorVersion", e.Error, ptrValue(e.Path), sentence)
	}

	planned, err := svc.PlanBlueprint(ctx, bp.ID, "tea-a")
	if err != nil || planned.PlanningOutcome != PlanningFailed || len(planned.Notices) != 1 ||
		!strings.Contains(planned.Notices[0].Message, sentence) {
		t.Fatalf("plan = %+v, %v; want failed with the version refusal", planned, err)
	}

	if _, err := svc.SyncBlueprint(ctx, bp.ID, "tea-a", "", "", nil); err == nil || !strings.Contains(err.Error(), sentence) {
		t.Fatalf("sync err = %v, want the version refusal", err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: raised}); err == nil || !strings.Contains(err.Error(), sentence) {
		t.Fatalf("deploy err = %v, want the version refusal", err)
	}
	// Auto-sync runs the same sync, unattended.
	if !autoSyncRefuses(t, svc, fs, bp.ID, sentence) {
		t.Fatalf("auto-sync history = %+v, want a failed run with the version refusal", fs.syncs)
	}

	var after appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), key, &after); err != nil {
		t.Fatal(err)
	}
	if after.ResourceVersion != before.ResourceVersion || after.Spec.Version != "15" ||
		after.Annotations["app.bex.co/upgrade-run"] != "" {
		t.Fatalf("a refused raise wrote the database: resourceVersion %s -> %s, spec.version %q, upgrade run %q",
			before.ResourceVersion, after.ResourceVersion, after.Spec.Version, after.Annotations["app.bex.co/upgrade-run"])
	}

	// The file that declares the major the database has syncs cleanly.
	svc.GitFetcher = fakeBlueprintFetcher{contents: created}
	if v, err := svc.ValidateBlueprint(ctx, "", created, bp.ID); err != nil || !v.Valid {
		t.Fatalf("validate of the database's own major = %+v, %v; want valid", v, err)
	}
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: created}); err != nil {
		t.Fatalf("deploy of the database's own major: %v", err)
	}
}

// autoSyncRefuses runs one auto-sync of the Blueprint and reports whether it
// failed with message.
func autoSyncRefuses(t *testing.T, svc *Service, fs *fakeBlueprintStore, blueprintID, message string) bool {
	t.Helper()
	ctx := context.Background()
	storageID := ids.BlueprintStorageID(blueprintID)
	fs.mu.Lock()
	row := fs.blueprints[storageID]
	row.AutoSync = true
	fs.blueprints[storageID] = row
	fs.mu.Unlock()
	if _, err := fs.EnqueueBlueprintAutoSyncIntent(ctx, store.BlueprintAutoSyncIntent{BlueprintID: row.ID, TenantID: row.TenantID, DeliveryDigest: "push-1", CommitSHA: testCommitSHA, Path: row.Path}); err != nil {
		t.Fatal(err)
	}
	intents, err := fs.ClaimBlueprintAutoSyncIntents(ctx, 1, 0)
	if err != nil || len(intents) != 1 {
		t.Fatalf("claim = %+v, %v", intents, err)
	}
	(&BlueprintAutoSyncWorker{Svc: svc}).process(ctx, intents[0])
	return autoSyncFailedWith(fs, row.ID, message)
}

// A stale file, one that still names the major a database had before an
// upgrade through the dashboard or the API, is refused on every validation
// surface, naming the major the file may declare.
func TestBlueprintPostgresStaleMajorInvalidOnEverySurface(t *testing.T) {
	manifest := "databases:\n  - name: db\n    plan: basic-1gb\n    postgresMajorVersion: \"15\"\n"
	svc, _ := versionedBlueprintService(seededVersionedDB())
	for _, surface := range blueprintValidationSurfaces(t, svc) {
		t.Run(surface.name, func(t *testing.T) {
			out := surface.validate(t, manifest)
			if out["valid"] != false {
				t.Fatalf("a stale file validated: %+v", out)
			}
		})
	}
	v, err := svc.ValidateBlueprint(ctxAs("dana"), "", manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Errors) != 1 {
		t.Fatalf("errors = %+v, want the one version refusal", v.Errors)
	}
	e := v.Errors[0]
	if e.Path == nil || *e.Path != "databases[0].postgresMajorVersion" || !strings.Contains(e.Error, blueprintVersionImmutableMessage("16")) {
		t.Fatalf("refusal = %q at %v, want Render's sentence at databases[0].postgresMajorVersion", e.Error, ptrValue(e.Path))
	}
}

// A refused sync writes nothing, whichever way the file moves the major.
func TestBlueprintPostgresMajorVersionSyncWritesNothing(t *testing.T) {
	for _, declared := range []string{"15", "17", "18"} {
		t.Run(declared, func(t *testing.T) {
			svc, cl := versionedBlueprintService(seededVersionedDB())
			before := storedBlueprintDB(t, cl)
			manifest := "databases:\n  - name: db\n    plan: basic-1gb\n    postgresMajorVersion: \"" + declared + "\"\n"
			if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err == nil ||
				!strings.Contains(err.Error(), blueprintVersionImmutableMessage("16")) {
				t.Fatalf("sync err = %v, want the version refusal", err)
			}
			after := storedBlueprintDB(t, cl)
			if after.ResourceVersion != before.ResourceVersion || after.Spec.Version != "16" || after.Annotations["app.bex.co/upgrade-run"] != "" {
				t.Fatalf("the refused sync wrote version %q, run %q (resourceVersion %s -> %s)",
					after.Spec.Version, after.Annotations["app.bex.co/upgrade-run"], before.ResourceVersion, after.ResourceVersion)
			}
		})
	}
}

// TestBlueprintUnversionedPostgresCreatePinsDefaultAndExportsCurrentVersion
// (w36/m840): Blueprint creation without postgresMajorVersion records
// DefaultPostgresVersion on Spec.Version (matching CreatePostgres), and
// GenerateBlueprint falls back to Status.CurrentVersion for legacy unversioned
// Database CRs.
func TestBlueprintUnversionedPostgresCreatePinsDefaultAndExportsCurrentVersion(t *testing.T) {
	t.Run("create without postgresMajorVersion pins DefaultPostgresVersion", func(t *testing.T) {
		svc, cl := versionedBlueprintService()
		manifest := "databases:\n  - name: unversioned-db\n    plan: free\n"
		if _, err := svc.DeployStack(context.Background(), DeployRequest{Manifest: manifest}); err != nil {
			t.Fatalf("DeployStack: %v", err)
		}
		var list appv1alpha1.DatabaseList
		if err := cl.List(context.Background(), &list); err != nil || len(list.Items) != 1 {
			t.Fatalf("databases = %d (%v), want 1", len(list.Items), err)
		}
		if got := list.Items[0].Spec.Version; got != appv1alpha1.DefaultPostgresVersion {
			t.Fatalf("Spec.Version = %q, want %q", got, appv1alpha1.DefaultPostgresVersion)
		}
	})

	t.Run("GenerateBlueprint exports Status.CurrentVersion for legacy unversioned CR", func(t *testing.T) {
		legacy := versionedLiveDB("", "16", string(appv1alpha1.DBPhaseReady))
		legacy.Name = "dpg-legacy-unver"
		legacy.Spec.Name = "legacy-db"
		svc, _ := versionedBlueprintService(legacy)
		out, err := svc.GenerateBlueprint(context.Background(), GenerateBlueprintRequest{
			PostgresIDs: []string{legacy.Name},
		})
		if err != nil {
			t.Fatalf("GenerateBlueprint: %v", err)
		}
		if !strings.Contains(out.Manifest, `postgresMajorVersion: "16"`) {
			t.Fatalf("generated manifest missing postgresMajorVersion \"16\":\n%s", out.Manifest)
		}
	})
}
