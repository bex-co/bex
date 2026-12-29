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

package controller

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestCNPGMajorUpgradeState(t *testing.T) {
	tests := []struct {
		phase       string
		wantRunning bool
		wantFailed  bool
	}{
		{phase: "Cluster in healthy state"},
		{phase: "Upgrading Postgres major version", wantRunning: true},
		{phase: "Failed to upgrade Postgres major version", wantFailed: true},
	}
	for _, tt := range tests {
		t.Run(tt.phase, func(t *testing.T) {
			state := cnpgClusterState{phase: tt.phase}
			if got := state.majorUpgradeRunning(); got != tt.wantRunning {
				t.Errorf("majorUpgradeRunning() = %v, want %v", got, tt.wantRunning)
			}
			if got := state.majorUpgradeFailed(); got != tt.wantFailed {
				t.Errorf("majorUpgradeFailed() = %v, want %v", got, tt.wantFailed)
			}
		})
	}
}

func TestCNPGConditionMessagePreservesUpgradeFailure(t *testing.T) {
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"status": map[string]any{
			"conditions": []any{map[string]any{
				"type": "Ready", "status": "False",
				"message": "pg_upgrade --check found an incompatible extension",
			}},
		},
	}}
	if got := cnpgConditionMessage(cluster, "fallback"); got != "pg_upgrade --check found an incompatible extension" {
		t.Errorf("condition message = %q", got)
	}
}

func newMajorUpgradeReconciler(t *testing.T, phase string, extra ...client.Object) (*DatabaseReconciler, client.Client, reconcile.Request) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, gvk := range []struct {
		group, version, kind string
	}{
		{cnpgClusterGVK.Group, cnpgClusterGVK.Version, cnpgClusterGVK.Kind},
		{cnpgBackupGVK.Group, cnpgBackupGVK.Version, cnpgBackupGVK.Kind},
		{cnpgScheduledBackupGVK.Group, cnpgScheduledBackupGVK.Version, cnpgScheduledBackupGVK.Kind},
		{cnpgPoolerGVK.Group, cnpgPoolerGVK.Version, cnpgPoolerGVK.Kind},
	} {
		scheme.AddKnownTypeWithName(schema.GroupVersionKind{Group: gvk.group, Version: gvk.version, Kind: gvk.kind}, &unstructured.Unstructured{})
	}

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "upgrade-db", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "17"},
		// An established database: it has served, so its managed extensions
		// no longer gate Ready (w4/m223).
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "16", BackupsEnabled: true,
			BackupServerName: "upgrade-db", Provisioned: true,
		},
	}
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata": map[string]any{
			"name": "upgrade-db", "namespace": "default",
		},
		"spec": map[string]any{"imageName": "ghcr.io/cloudnative-pg/postgresql:16"},
		"status": map[string]any{
			"phase": phase, "readyInstances": int64(0),
			"pgDataImageInfo": map[string]any{"majorVersion": int64(16)},
		},
	}}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(append([]client.Object{db, cluster}, extra...)...).
		WithStatusSubresource(&appv1alpha1.Database{}).Build()
	r := &DatabaseReconciler{Client: cl, Scheme: scheme, Backup: testStore}
	serveArchives(t, r)
	return r, cl, reconcile.Request{
		NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace},
	}
}

func TestReconcileMajorVersionUpgradeLifecycle(t *testing.T) {
	ctx := context.Background()
	r, cl, req := newMajorUpgradeReconciler(t, "Upgrading Postgres major version")

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	image, _, _ := unstructured.NestedString(cluster.Object, "spec", "imageName")
	if want, _ := cnpgOperandImage("17"); image != want || want == "" {
		t.Errorf("cluster image = %q, want PostgreSQL 17's pinned serving image %q", image, want)
	}
	plugins, _, _ := unstructured.NestedSlice(cluster.Object, "spec", "plugins")
	if len(plugins) != 1 {
		t.Fatalf("upgrade plugins = %v, want one Barman Cloud WAL archiver", plugins)
	}
	serverName, _, _ := unstructured.NestedString(plugins[0].(map[string]any), "parameters", "serverName")
	if serverName != "upgrade-db-pg17" {
		t.Errorf("upgrade backup serverName = %q, want target generation", serverName)
	}
	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.Phase != appv1alpha1.DBPhaseUpgrading || db.Status.CurrentVersion != "16" {
		t.Fatalf("mid-upgrade status = phase %q current %q", db.Status.Phase, db.Status.CurrentVersion)
	}

	if err := unstructured.SetNestedField(cluster.Object, "Cluster in healthy state", "status", "phase"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(cluster.Object, int64(1), "status", "readyInstances"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(cluster.Object, "registry:5000/db:17.3-postgres-build@sha256:abcd",
		"status", "pgDataImageInfo", "image"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(cluster.Object, int64(17), "status", "pgDataImageInfo", "majorVersion"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.Phase != appv1alpha1.DBPhaseReady || db.Status.CurrentVersion != "17" || db.Status.BackupServerName != "upgrade-db-pg17" {
		t.Fatalf("completed status = phase %q current %q backup server %q", db.Status.Phase, db.Status.CurrentVersion, db.Status.BackupServerName)
	}
	if db.Status.CurrentMinorVersion != "3" {
		t.Fatalf("observed 17.3, got minor %q", db.Status.CurrentMinorVersion)
	}
	// Ready marks the database as having served, so a later restart reads
	// config_restart rather than creating (w4/m137).
	if !db.Status.Provisioned {
		t.Fatal("a Ready database must record status.provisioned")
	}
	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: "upgrade-db-post-upgrade-pg17", Namespace: "default"}, backup); err != nil {
		t.Fatalf("post-upgrade base backup: %v", err)
	}
}

// majorUpgradeJob is CNPG's pg_upgrade Job for the helper's cluster, as CNPG
// 1.30 labels it, in the given terminal state (none = still running).
func majorUpgradeJob(failed bool) *batchv1.Job {
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: "upgrade-db-1-major-upgrade", Namespace: "default",
		Labels: map[string]string{"cnpg.io/cluster": "upgrade-db", "cnpg.io/jobRole": "major-upgrade"},
	}}
	if failed {
		job.Status.Conditions = []batchv1.JobCondition{{
			Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: "BackoffLimitExceeded",
			Message: "Job has reached the specified backoff limit",
		}}
	}
	return job
}

// TestFailedUpgradeJobBehindARunningPhaseRollsBack (w4/m215): CNPG 1.30 keeps
// "Upgrading Postgres major version" after pg_upgrade refuses; only its Job
// reports Failed. The failed branch must still revert, or the database reads
// Upgrading forever with no server running.
func TestFailedUpgradeJobBehindARunningPhaseRollsBack(t *testing.T) {
	ctx := context.Background()
	r, cl, req := newMajorUpgradeReconciler(t, "Upgrading Postgres major version", majorUpgradeJob(true))
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.Version != "16" || db.Status.Phase != appv1alpha1.DBPhaseFailed {
		t.Fatalf("spec.version %q phase %q, want 16 Failed", db.Spec.Version, db.Status.Phase)
	}
	ready := meta.FindStatusCondition(db.Status.Conditions, appv1alpha1.ConditionReady)
	if ready == nil || ready.Reason != appv1alpha1.ReasonMajorVersionUpgradeFailed {
		t.Fatalf("Ready = %+v, want MajorVersionUpgradeFailed", ready)
	}
}

// A Job still running behind the same phase is an upgrade in progress.
func TestRunningUpgradeJobStaysUpgrading(t *testing.T) {
	ctx := context.Background()
	r, cl, req := newMajorUpgradeReconciler(t, "Upgrading Postgres major version", majorUpgradeJob(false))
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.Version != "17" || db.Status.Phase != appv1alpha1.DBPhaseUpgrading {
		t.Fatalf("spec.version %q phase %q, want 17 Upgrading", db.Spec.Version, db.Status.Phase)
	}
}

func TestReconcileFailedMajorVersionUpgradeRollsBackIntent(t *testing.T) {
	ctx := context.Background()
	r, cl, req := newMajorUpgradeReconciler(t, "Failed to upgrade Postgres major version")
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.Version != "16" {
		t.Errorf("failed upgrade spec.version = %q, want source 16", db.Spec.Version)
	}
	if db.Status.Phase != appv1alpha1.DBPhaseFailed {
		t.Errorf("failed upgrade phase = %q", db.Status.Phase)
	}
}

// TestAFailedMajorUpgradeRecordsTheClustersVersion (w5/110): reverting a failed
// major upgrade's spec.version patched the Database itself, and the server's
// object replaced the status the pass had read from the cluster but not yet
// written. The Failed status then saved the version stored before the pass.
func TestAFailedMajorUpgradeRecordsTheClustersVersion(t *testing.T) {
	ctx := context.Background()
	r, cl, req := newMajorUpgradeReconciler(t, "Failed to upgrade Postgres major version")
	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	db.Status.CurrentVersion = "15" // stored before the cluster reached 16
	if err := cl.Status().Update(ctx, &db); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.Version != "16" || db.Status.Phase != appv1alpha1.DBPhaseFailed || db.Status.CurrentVersion != "16" {
		t.Fatalf("failed upgrade = spec %q, phase %q, current %q; want the revert to the cluster's 16, Failed, recording 16",
			db.Spec.Version, db.Status.Phase, db.Status.CurrentVersion)
	}
}

// setClusterStatus rewrites the fake CNPG Cluster's status for the next pass;
// major 0 removes pgDataImageInfo (nothing observed yet).
func setClusterStatus(t *testing.T, cl client.Client, req reconcile.Request, phase string, ready, major int64) {
	t.Helper()
	ctx := context.Background()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	status := map[string]any{"phase": phase, "readyInstances": ready}
	if major > 0 {
		status["pgDataImageInfo"] = map[string]any{"majorVersion": major}
	}
	if err := unstructured.SetNestedMap(cluster.Object, status, "status"); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}
}

func reconcileDB(t *testing.T, r *DatabaseReconciler, cl client.Client, req reconcile.Request) appv1alpha1.Database {
	t.Helper()
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	return db
}

// TestAcceptedMajorUpgradeStaysNonReadyUntilTheTargetIsHealthy is w4/m215's
// a713 sequence. Right after an accepted 16 → 17 write, CNPG has not yet
// patched its upgrade phase and the old major's instance is still healthy;
// that frame used to mark the new generation Ready (Available mid-upgrade).
// Every frame until the target major is healthy is now Upgrading with the
// source version recorded — including CNPG reporting the 17 PGDATA before its
// instance is ready, which used to skip the post-upgrade base backup and
// point archiving back at the source generation. Completion is Ready, records
// 17, takes that backup and archives into the pg17 generation.
func TestAcceptedMajorUpgradeStaysNonReadyUntilTheTargetIsHealthy(t *testing.T) {
	r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state")
	for _, frame := range []struct {
		name      string
		phase     string
		ready     int64
		major     int64
		wantPhase appv1alpha1.DatabasePhase
		wantSeen  string
	}{
		{"old major healthy, upgrade not yet announced", "Cluster in healthy state", 1, 16, appv1alpha1.DBPhaseUpgrading, "16"},
		{"CNPG upgrading", "Upgrading Postgres major version", 0, 16, appv1alpha1.DBPhaseUpgrading, "16"},
		{"target observed, instances not ready", "Cluster in healthy state", 0, 17, appv1alpha1.DBPhaseUpgrading, "16"},
		{"target healthy", "Cluster in healthy state", 1, 17, appv1alpha1.DBPhaseReady, "17"},
	} {
		setClusterStatus(t, cl, req, frame.phase, frame.ready, frame.major)
		db := reconcileDB(t, r, cl, req)
		ready := meta.IsStatusConditionTrue(db.Status.Conditions, appv1alpha1.ConditionReady)
		if db.Status.Phase != frame.wantPhase || db.Status.CurrentVersion != frame.wantSeen ||
			ready != (frame.wantPhase == appv1alpha1.DBPhaseReady) {
			t.Fatalf("%s: phase %q current %q Ready=%v, want phase %q current %q",
				frame.name, db.Status.Phase, db.Status.CurrentVersion, ready, frame.wantPhase, frame.wantSeen)
		}
	}
	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	if err := cl.Get(context.Background(), types.NamespacedName{Name: "upgrade-db-post-upgrade-pg17", Namespace: "default"}, backup); err != nil {
		t.Fatalf("post-upgrade base backup: %v", err)
	}
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	if db.Status.BackupServerName != "upgrade-db-pg17" {
		t.Fatalf("backup server = %q, want the pg17 generation", db.Status.BackupServerName)
	}
}

// The pending hold must not change what other states mean: an unchanged
// healthy database is Ready, a first provision with nothing observed yet is
// Ready once CNPG is, and a failed upgrade's revert returns to Ready on the
// source major rather than sticking at Upgrading.
func TestPendingMajorUpgradeLeavesOtherReadinessAlone(t *testing.T) {
	t.Run("unchanged major", func(t *testing.T) {
		r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state")
		var db appv1alpha1.Database
		if err := cl.Get(context.Background(), req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		db.Spec.Version = "16"
		if err := cl.Update(context.Background(), &db); err != nil {
			t.Fatal(err)
		}
		setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 16)
		if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseReady {
			t.Fatalf("unchanged major phase = %q, want Ready", got.Status.Phase)
		}
	})
	t.Run("nothing observed yet", func(t *testing.T) {
		// On an image with no allowlist, so CNPG preinstalls vector.
		withBexOperands(t, map[string]string{})
		r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state")
		var db appv1alpha1.Database
		if err := cl.Get(context.Background(), req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		db.Status = appv1alpha1.DatabaseStatus{}
		if err := cl.Status().Update(context.Background(), &db); err != nil {
			t.Fatal(err)
		}
		setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 0)
		// A first provision is Ready once CNPG has installed its extensions.
		if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseProvisioning {
			t.Fatalf("first provision before extensions phase = %q, want Provisioning", got.Status.Phase)
		}
		if err := markApplicationDatabaseApplied(context.Background(), cl, &db); err != nil {
			t.Fatal(err)
		}
		if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseReady {
			t.Fatalf("first provision phase = %q, want Ready", got.Status.Phase)
		}
	})
	t.Run("failed upgrade reverted", func(t *testing.T) {
		r, cl, req := newMajorUpgradeReconciler(t, "Failed to upgrade Postgres major version")
		if got := reconcileDB(t, r, cl, req); got.Spec.Version != "16" || got.Status.Phase != appv1alpha1.DBPhaseFailed {
			t.Fatalf("failed upgrade = spec %q phase %q", got.Spec.Version, got.Status.Phase)
		}
		setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 16)
		if got := reconcileDB(t, r, cl, req); got.Status.Phase != appv1alpha1.DBPhaseReady {
			t.Fatalf("after revert phase = %q, want Ready on the source major", got.Status.Phase)
		}
	})
}

func TestMajorUpgradePending(t *testing.T) {
	for _, tc := range []struct {
		desired, observed string
		want              bool
	}{
		{"17", "16", true},
		{"18", "16", true},
		{"16", "16", false},
		{"16", "17", false}, // never a downgrade
		{"", "16", false},   // operator default
		{"17", "", false},   // nothing observed yet
		{"17", "0", false},
		{"latest", "16", false},
	} {
		if got := appv1alpha1.MajorUpgradePending(tc.desired, tc.observed); got != tc.want {
			t.Errorf("MajorUpgradePending(%q, %q) = %v, want %v", tc.desired, tc.observed, got, tc.want)
		}
	}
}

// A never-served database that reaches its upgraded major while its managed
// extensions are still installing records the new version on that held pass,
// so the post-upgrade base backup must start then, not wait for Ready (w4/m223).
// Only an image with no allowlist still preinstalls them (w21/m586).
func TestPostUpgradeBackupStartsWhileFirstReadyIsHeld(t *testing.T) {
	withBexOperands(t, map[string]string{})
	r, cl, req := newMajorUpgradeReconciler(t, "Upgrading Postgres major version")
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	db.Status.Provisioned = false
	if err := cl.Status().Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	reconcileDB(t, r, cl, req)
	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 17)
	got := reconcileDB(t, r, cl, req)
	if got.Status.Phase != appv1alpha1.DBPhaseProvisioning || got.Status.CurrentVersion != "17" {
		t.Fatalf("held pass = phase %q current %q, want Provisioning on 17", got.Status.Phase, got.Status.CurrentVersion)
	}
	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	if err := cl.Get(context.Background(), types.NamespacedName{Namespace: "default", Name: "upgrade-db-post-upgrade-pg17"}, backup); err != nil {
		t.Fatalf("post-upgrade backup on the held pass: %v", err)
	}
}

// TestPendingMajorUpgradeCarriesTheSourcesOperandSettings (w3/m702): CNPG's
// major-upgrade Job starts the old server with the settings the Cluster
// carried when the target image landed. For every source 13-17 and every
// target above it, the Cluster projected while the upgrade is pending has the
// target's image and the source's own PostgreSQL settings, so it preloads only
// libraries the source's operand carries and sets no parameter the source's
// server does not know. Once CNPG reports the target's data directory, the
// projection is the target's own, before its instance is ready.
//
// PostgreSQL 19 is not a target: bex-api refuses an in-place upgrade to it, as
// Render does (w3/m748), and its operand carries no TimescaleDB, which every
// older major preloads, so the Job's new server could not start with the
// source's settings. That is checked on its own below.
func TestPendingMajorUpgradeCarriesTheSourcesOperandSettings(t *testing.T) {
	versions := permittedPostgresVersions(t)
	operands := map[string]string{}
	for _, v := range versions {
		operands[v] = "ghcr.io/bex-co/bex-operator:" + v + ".1-postgres-abc@sha256:0" + v
	}
	withBexOperands(t, operands)
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{})
	project := func(version, data, running string) (string, map[string]any) {
		spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, version: version, dataVersion: data,
			runningVersion: running, dbname: "app", owner: "app"})
		image, _ := spec["imageName"].(string)
		return image, spec["postgresql"].(map[string]any)
	}
	pairs := 0
	for _, source := range versions {
		for _, target := range versions {
			if from, to := mustAtoi(t, source), mustAtoi(t, target); to <= from {
				continue
			}
			if carriesTimescaledb(source) && !carriesTimescaledb(target) {
				continue
			}
			pairs++
			_, settled := project(source, source, source)
			_, fresh := project(target, target, target)
			image, pending := project(target, source, source)
			if image != operands[target] {
				t.Errorf("%s → %s pending: imageName %q, want the target's %q", source, target, image, operands[target])
			}
			// The source's own settings, and on a source that carries
			// pg_duckdb the one setting pg_upgrade's restore of its
			// extension needs (pgUpgradeMixedTransactions).
			wantPending := withUpgradeRestore(settled, carriesPgDuckdb(source))
			if !equality.Semantic.DeepEqual(pending, wantPending) {
				t.Errorf("%s → %s pending: postgresql = %v, want the source's own %v", source, target, pending, wantPending)
			}
			carried := append([]any{"pg_stat_statements"}, pgExtensionPreloadLibraries(source)...)
			for _, library := range pending["shared_preload_libraries"].([]any) {
				if !slices.Contains(carried, library) {
					t.Errorf("%s → %s pending: preloads %v, which the %s operand does not carry", source, target, library, source)
				}
			}
			parameters := pending["parameters"].(map[string]any)
			if _, set := parameters["output_plugin_libraries"]; set && source == "13" {
				t.Errorf("13 → %s pending: sets output_plugin_libraries, which a 13 server does not know", target)
			}
			for name := range parameters {
				if strings.HasPrefix(name, "duckdb.") && mustAtoi(t, source) < 16 {
					t.Errorf("%s → %s pending: sets %s without pg_duckdb", source, target, name)
				}
			}
			// 16 and 17 preload what 18 does: only the allowlist, a reload,
			// differs, so a pending upgrade from them restarts nothing.
			if mustAtoi(t, source) >= 16 {
				if !slices.Equal(pending["shared_preload_libraries"].([]any), fresh["shared_preload_libraries"].([]any)) {
					t.Errorf("%s → %s pending: preload %v, want the target's %v", source, target,
						pending["shared_preload_libraries"], fresh["shared_preload_libraries"])
				}
				for name, value := range fresh["parameters"].(map[string]any) {
					if name != "extwlist.extensions" && parameters[name] != value {
						t.Errorf("%s → %s pending: %s = %v, want the target's %v", source, target, name, parameters[name], value)
					}
				}
			}
			if _, set := fresh["parameters"].(map[string]any)[pgUpgradeMixedTransactions]; set {
				t.Errorf("%s → %s: the target's own settings keep %s", source, target, pgUpgradeMixedTransactions)
			}
			// pg_upgrade succeeded: the target's own settings, while the
			// instance is not ready yet and runningVersion still reads source.
			if _, upgraded := project(target, target, source); !equality.Semantic.DeepEqual(upgraded, fresh) {
				t.Errorf("%s → %s upgraded: postgresql = %v, want the target's %v", source, target, upgraded, fresh)
			}
			// A Cluster that has not reported its data directory falls back
			// to the version the Database recorded.
			if _, unreported := project(target, "", source); !equality.Semantic.DeepEqual(unreported, wantPending) {
				t.Errorf("%s → %s unreported data major: postgresql = %v, want the source's %v", source, target, unreported, wantPending)
			}
		}
	}
	// Every pair among 13 through 18.
	if pairs != 15 {
		t.Errorf("checked %d source and target pairs, want 15", pairs)
	}
	// A source major served by an upstream image carries none of the
	// operand's libraries, so a pending upgrade projects none of them.
	withBexOperands(t, map[string]string{"18": operands["18"]})
	if image, pending := project("18", "15", "15"); image != operands["18"] ||
		!slices.Equal(pending["shared_preload_libraries"].([]any), []any{"pg_stat_statements"}) {
		t.Errorf("upstream 15 → bex 18 pending: image %q preload %v, want the 18 operand and pg_stat_statements alone",
			image, pending["shared_preload_libraries"])
	}
}

// withUpgradeRestore is a projected spec.postgresql with
// pgUpgradeMixedTransactions set when on is true.
func withUpgradeRestore(postgresql map[string]any, on bool) map[string]any {
	if !on {
		return postgresql
	}
	parameters := maps.Clone(postgresql["parameters"].(map[string]any))
	parameters[pgUpgradeMixedTransactions] = "true"
	return map[string]any{"parameters": parameters, "shared_preload_libraries": postgresql["shared_preload_libraries"]}
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// clusterPostgresqlSpec is the fake CNPG Cluster's image and PostgreSQL
// settings as the last pass projected them.
func clusterPostgresqlSpec(t *testing.T, cl client.Client, req reconcile.Request) (image string, preload []string, parameters map[string]string) {
	t.Helper()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(context.Background(), req.NamespacedName, cluster); err != nil {
		t.Fatal(err)
	}
	image, _, _ = unstructured.NestedString(cluster.Object, "spec", "imageName")
	preload, _, _ = unstructured.NestedStringSlice(cluster.Object, "spec", "postgresql", "shared_preload_libraries")
	parameters, _, _ = unstructured.NestedStringMap(cluster.Object, "spec", "postgresql", "parameters")
	return image, preload, parameters
}

// TestReconcileKeepsTheSourcesPreloadUntilPgUpgradeSucceeds (w3/m702): a
// 15 → 18 upgrade through the reconcile. Accepted, the Cluster takes 18's
// image with 15's preload, so the old server pg_upgrade starts finds every
// library it loads. Once CNPG reports the 18 data directory, pg_duckdb
// joins the preload while the Database still reads Upgrading, before the
// target's instance writes its configuration. A run that fails leaves 15's
// settings exactly as they were before the upgrade.
func TestReconcileKeepsTheSourcesPreloadUntilPgUpgradeSucceeds(t *testing.T) {
	for _, fails := range []bool{false, true} {
		var extra []client.Object
		if fails {
			extra = append(extra, majorUpgradeJob(true))
		}
		r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state", extra...)
		ctx := context.Background()
		var db appv1alpha1.Database
		if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		db.Spec.Version = "15"
		if err := cl.Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
		db.Status.CurrentVersion = "15"
		if err := cl.Status().Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
		setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 15)
		reconcileDB(t, r, cl, req)
		_, before, beforeParameters := clusterPostgresqlSpec(t, cl, req)
		if slices.Contains(before, "pg_duckdb") || beforeParameters["output_plugin_libraries"] == "" {
			t.Fatalf("15 before the upgrade: preload %v output_plugin_libraries %q", before, beforeParameters["output_plugin_libraries"])
		}

		if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
			t.Fatal(err)
		}
		db.Spec.Version = "18"
		if err := cl.Update(ctx, &db); err != nil {
			t.Fatal(err)
		}
		reconcileDB(t, r, cl, req)
		image, preload, parameters := clusterPostgresqlSpec(t, cl, req)
		if want, _ := cnpgOperandImage("18"); image != want {
			t.Errorf("accepted: imageName %q, want 18's %q", image, want)
		}
		if !slices.Equal(preload, before) || !maps.Equal(parameters, beforeParameters) {
			t.Errorf("accepted: preload %v parameters %v, want 15's %v %v", preload, parameters, before, beforeParameters)
		}

		if fails {
			setClusterStatus(t, cl, req, "Upgrading Postgres major version", 0, 15)
			if db := reconcileDB(t, r, cl, req); db.Spec.Version != "15" || db.Status.Phase != appv1alpha1.DBPhaseFailed {
				t.Fatalf("failed run: spec.version %q phase %q, want 15 Failed", db.Spec.Version, db.Status.Phase)
			}
			reconcileDB(t, r, cl, req)
			image, preload, parameters := clusterPostgresqlSpec(t, cl, req)
			if want, _ := cnpgOperandImage("15"); image != want || !slices.Equal(preload, before) || !maps.Equal(parameters, beforeParameters) {
				t.Errorf("after the failed run: image %q preload %v parameters %v, want 15's %q %v %v",
					image, preload, parameters, want, before, beforeParameters)
			}
			continue
		}

		setClusterStatus(t, cl, req, "Upgrading Postgres major version", 0, 18)
		db = reconcileDB(t, r, cl, req)
		if db.Status.Phase != appv1alpha1.DBPhaseUpgrading || db.Status.CurrentVersion != "15" {
			t.Errorf("pg_upgrade done, instance not ready: phase %q current %q, want Upgrading 15", db.Status.Phase, db.Status.CurrentVersion)
		}
		_, preload, parameters = clusterPostgresqlSpec(t, cl, req)
		if !slices.Contains(preload, "pg_duckdb") || parameters["duckdb.threads"] != "1" || parameters[pgUpgradeMixedTransactions] != "" {
			t.Errorf("pg_upgrade done: preload %v parameters %v, want 18's own settings", preload, parameters)
		}
	}
}

func TestClusterDataMinorRequiresMatchingObservedVersion(t *testing.T) {
	for image, want := range map[string]string{
		"registry/db:17.0":                "0",
		"registry/db:17.12-system-trixie": "12",
		"registry/db:18.7":                "",
		"registry/db:17":                  "",
		"registry/db:17.beta":             "",
		"registry/db@sha256:123":          "",
		"":                                "",
	} {
		cluster := &unstructured.Unstructured{Object: map[string]any{
			"status": map[string]any{"pgDataImageInfo": map[string]any{"image": image}},
		}}
		if got := clusterDataMinor(cluster, "17"); got != want {
			t.Errorf("%q: got %q, want %q", image, got, want)
		}
	}
}

// TestPostUpgradeBackupFailureRetriesWithoutRevertingBarmanPrefixOrAdvancingVersion
// (w5/m1057 t001): if startPostUpgradeBackup fails (even with a non-transient
// error that persists DBPhaseFailed), Status.CurrentVersion stays at the source
// major so databaseBackupServerNames keeps the target Barman prefix on the
// Cluster and the next reconcile retries the post-upgrade base backup instead
// of skipping it forever.
func TestPostUpgradeBackupFailureRetriesWithoutRevertingBarmanPrefixOrAdvancingVersion(t *testing.T) {
	ctx := context.Background()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, gvk := range []schema.GroupVersionKind{cnpgClusterGVK, cnpgBackupGVK, cnpgScheduledBackupGVK, cnpgPoolerGVK} {
		scheme.AddKnownTypeWithName(gvk, &unstructured.Unstructured{})
	}
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "upgrade-db", Namespace: "default", Finalizers: []string{dbFinalizer}},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "basic-1gb", Version: "17"},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseUpgrading, CurrentVersion: "16", BackupsEnabled: true,
			BackupServerName: "upgrade-db", Provisioned: true,
		},
	}
	cluster := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Cluster",
		"metadata":   map[string]any{"name": "upgrade-db", "namespace": "default"},
		"spec":       map[string]any{"imageName": "ghcr.io/cloudnative-pg/postgresql:17", "instances": int64(1)},
		"status": map[string]any{
			"phase": "Cluster in healthy state", "readyInstances": int64(1),
			"pgDataImageInfo": map[string]any{"majorVersion": int64(17), "image": "registry:5000/db:17.4-bex@sha256:abc"},
		},
	}}
	cluster.SetGroupVersionKind(cnpgClusterGVK)

	failBackup := true
	backupAttempts := 0
	cl := fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(db, cluster).
		WithStatusSubresource(&appv1alpha1.Database{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				if obj.GetObjectKind().GroupVersionKind() == cnpgBackupGVK {
					backupAttempts++
					if failBackup {
						return errors.New("webhook temporarily rejected backup")
					}
				}
				return c.Create(ctx, obj, opts...)
			},
		}).Build()

	r := &DatabaseReconciler{Client: cl, Scheme: scheme, Backup: testStore}
	serveArchives(t, r)
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: db.Name, Namespace: db.Namespace}}

	// First pass: post-upgrade backup fails. CurrentVersion must remain "16",
	// BackupServerName must remain "upgrade-db", and Cluster must keep pg17.
	if _, err := r.Reconcile(ctx, req); err == nil {
		t.Fatal("first reconcile succeeded despite Backup create failure, want error")
	}
	var afterFail appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &afterFail); err != nil {
		t.Fatal(err)
	}
	if afterFail.Status.CurrentVersion != "16" {
		t.Fatalf("CurrentVersion after failed post-upgrade backup = %q, want 16", afterFail.Status.CurrentVersion)
	}
	if afterFail.Status.BackupServerName != "upgrade-db" {
		t.Fatalf("BackupServerName after failed post-upgrade backup = %q, want upgrade-db", afterFail.Status.BackupServerName)
	}
	if afterFail.Status.Phase != appv1alpha1.DBPhaseFailed {
		t.Fatalf("Phase after non-transient backup error = %q, want Failed", afterFail.Status.Phase)
	}
	var liveCluster unstructured.Unstructured
	liveCluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, req.NamespacedName, &liveCluster); err != nil {
		t.Fatal(err)
	}
	plugins, _, _ := unstructured.NestedSlice(liveCluster.Object, "spec", "plugins")
	if got, _, _ := unstructured.NestedString(plugins[0].(map[string]any), "parameters", "serverName"); got != "upgrade-db-pg17" {
		t.Fatalf("Cluster Barman serverName after failure = %q, want upgrade-db-pg17", got)
	}

	// Second pass: Backup creation succeeds -> Backup exists, CurrentVersion
	// and BackupServerName advance together, and Cluster keeps pg17 prefix.
	failBackup = false
	if _, err := r.Reconcile(ctx, req); err != nil {
		t.Fatalf("retry reconcile failed: %v", err)
	}
	if backupAttempts != 2 {
		t.Fatalf("backupAttempts = %d, want 2", backupAttempts)
	}
	var afterOK appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &afterOK); err != nil {
		t.Fatal(err)
	}
	if afterOK.Status.Phase != appv1alpha1.DBPhaseReady || afterOK.Status.CurrentVersion != "17" ||
		afterOK.Status.CurrentMinorVersion != "4" || afterOK.Status.BackupServerName != "upgrade-db-pg17" {
		t.Fatalf("after retry: phase=%q current=%q minor=%q backupServer=%q, want Ready/17/4/upgrade-db-pg17",
			afterOK.Status.Phase, afterOK.Status.CurrentVersion, afterOK.Status.CurrentMinorVersion, afterOK.Status.BackupServerName)
	}
	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: "upgrade-db-post-upgrade-pg17", Namespace: "default"}, backup); err != nil {
		t.Fatalf("post-upgrade base backup missing after retry: %v", err)
	}
	if err := cl.Get(ctx, req.NamespacedName, &liveCluster); err != nil {
		t.Fatal(err)
	}
	plugins, _, _ = unstructured.NestedSlice(liveCluster.Object, "spec", "plugins")
	if got, _, _ := unstructured.NestedString(plugins[0].(map[string]any), "parameters", "serverName"); got != "upgrade-db-pg17" {
		t.Fatalf("Cluster Barman serverName after retry = %q, want upgrade-db-pg17", got)
	}
}

// TestMajorUpgradeHoldsCurrentVersionWhilePrimaryIsRestarting (w5/m1057 t001):
// even once CNPG reports readyInstances >= desiredInstances on the target major,
// CurrentVersion must not advance while the primary is still restarting (so
// post-upgrade backup and Barman prefix promotion wait until primaryHealthy).
func TestMajorUpgradeHoldsCurrentVersionWhilePrimaryIsRestarting(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	restartedAt := now.Format(time.RFC3339Nano)
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-1gb"})
	planned := corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(plan.CPU), corev1.ResourceMemory: resource.MustParse(plan.Memory)}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "upgrade-db-1", Namespace: "default",
			Labels: map[string]string{cnpgClusterLabel: "upgrade-db", cnpgPodRoleLabel: cnpgPodRoleInstance},
			// Missing restartAnnotation -> restartPending is true.
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Name:      "postgres",
			Image:     "postgres",
			Resources: corev1.ResourceRequirements{Requests: planned, Limits: planned.DeepCopy()},
		}}},
		Status: corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}},
	}
	r, cl, req := newMajorUpgradeReconciler(t, "Cluster in healthy state", pod)
	r.Now = func() time.Time { return now }

	var db appv1alpha1.Database
	if err := cl.Get(ctx, req.NamespacedName, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.RestartedAt = restartedAt
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	setClusterStatus(t, cl, req, "Cluster in healthy state", 1, 17)

	// While restarting, CurrentVersion stays 16, Phase stays Upgrading, no backup yet.
	held := reconcileDB(t, r, cl, req)
	if held.Status.Phase != appv1alpha1.DBPhaseUpgrading || held.Status.CurrentVersion != "16" || held.Status.BackupServerName != "upgrade-db" {
		t.Fatalf("while restarting: phase=%q current=%q backupServer=%q, want Upgrading/16/upgrade-db",
			held.Status.Phase, held.Status.CurrentVersion, held.Status.BackupServerName)
	}
	backup := &unstructured.Unstructured{}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: "upgrade-db-post-upgrade-pg17", Namespace: "default"}, backup); err == nil {
		t.Fatal("post-upgrade backup created before primary finished restarting")
	}

	// Once the pod carries the restart annotation, primaryHealthy becomes true:
	// post-upgrade backup is created, CurrentVersion advances to 17, and Phase becomes Ready.
	var livePod corev1.Pod
	if err := cl.Get(ctx, client.ObjectKeyFromObject(pod), &livePod); err != nil {
		t.Fatal(err)
	}
	livePod.Annotations = map[string]string{restartAnnotation: restartedAt}
	if err := cl.Update(ctx, &livePod); err != nil {
		t.Fatal(err)
	}
	done := reconcileDB(t, r, cl, req)
	if done.Status.Phase != appv1alpha1.DBPhaseReady || done.Status.CurrentVersion != "17" || done.Status.BackupServerName != "upgrade-db-pg17" {
		t.Fatalf("after restart settled: phase=%q current=%q backupServer=%q, want Ready/17/upgrade-db-pg17",
			done.Status.Phase, done.Status.CurrentVersion, done.Status.BackupServerName)
	}
	if err := cl.Get(ctx, types.NamespacedName{Name: "upgrade-db-post-upgrade-pg17", Namespace: "default"}, backup); err != nil {
		t.Fatalf("post-upgrade backup missing after restart settled: %v", err)
	}
}
