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
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A Database name is unique only within its workspace, so the archive identity
// must carry the namespace outside the legacy shared apps namespace.
//
// Found on hetzner-prod (w7/040) by migrating three tenant databases into their
// workspace namespace under their existing names: all three CNPG clusters
// reported ContinuousArchivingFailing with "WAL archive check failed ...
// Expected empty archive", because the old same-named cluster still owned the
// prefix. Three production databases ran with zero archived WAL and no base
// backup while every readiness signal stayed green.
func TestDatabaseArchiveBaseIsNamespaceScopedOutsideTheAppsNamespace(t *testing.T) {
	if got := databaseArchiveBase(defaultAppsNamespace, "dpg-orders"); got != "dpg-orders" {
		t.Errorf("legacy apps namespace base = %q, want the bare name — moving it would strand existing history", got)
	}
	if got := databaseArchiveBase("", "dpg-orders"); got != "dpg-orders" {
		t.Errorf("namespaceless base = %q, want the bare name", got)
	}
	if got := databaseArchiveBase("tea-ws1", "dpg-orders"); got != "tea-ws1-dpg-orders" {
		t.Errorf("tenant base = %q, want it namespace-scoped", got)
	}
	if databaseArchiveBase("tea-ws1", "dpg-orders") == databaseArchiveBase("tea-ws2", "dpg-orders") {
		t.Error("two workspaces holding the same Database name resolved to one archive prefix")
	}
}

// The serverName a tenant cluster actually archives into follows the scoped
// base, and an already-pinned status value still wins (it is where the database
// demonstrably has history).
func TestDatabaseBackupServerNamesHonourScopeAndPin(t *testing.T) {
	tenant := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-ws1"}}
	current, target := databaseBackupServerNames(tenant)
	if current != "tea-ws1-dpg-orders" || target != "tea-ws1-dpg-orders" {
		t.Errorf("fresh tenant serverNames = (%q, %q), want both scoped", current, target)
	}

	legacy := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: defaultAppsNamespace}}
	if current, target = databaseBackupServerNames(legacy); current != "dpg-orders" || target != "dpg-orders" {
		t.Errorf("legacy serverNames = (%q, %q), want the bare name unchanged", current, target)
	}

	pinned := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-ws1"},
		Status:     appv1alpha1.DatabaseStatus{BackupServerName: "dpg-orders"},
	}
	if current, _ = databaseBackupServerNames(pinned); current != "dpg-orders" {
		t.Errorf("pinned serverName = %q, want the pin to win — it is where the history is", current)
	}

	// A major upgrade moves to a new generation of the SCOPED base, not of the
	// bare name, and never double-suffixes an already-versioned pin.
	upgrading := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-ws1"},
		Spec:       appv1alpha1.DatabaseSpec{Version: "18"},
		Status:     appv1alpha1.DatabaseStatus{BackupServerName: "tea-ws1-dpg-orders-pg17", CurrentVersion: "17"},
	}
	if _, target = databaseBackupServerNames(upgrading); target != "tea-ws1-dpg-orders-pg18" {
		t.Errorf("upgrade target = %q, want tea-ws1-dpg-orders-pg18", target)
	}
}

// An ordinary restore names only sourceDatabase; in a tenant namespace the
// source archives under the scoped prefix, so the default must resolve there.
// Reading the bare name would repeat w7/039's "no target backup found" for
// every tenant-namespace database.
func TestRecoveryDefaultsToTheScopedSourceArchive(t *testing.T) {
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "free"})
	spec := cnpgClusterSpec(clusterParams{
		plan: plan, storageGB: gb, dbname: "d", owner: "d_user", namespace: "tea-ws1",
		store:    &BackupStore{DestinationPath: "s3://b/postgres", EndpointURL: "https://s3.example", S3Secret: "creds"},
		recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"},
	})
	ext, ok := spec["externalClusters"].([]any)
	if !ok || len(ext) != 1 {
		t.Fatalf("externalClusters = %v", spec["externalClusters"])
	}
	params := ext[0].(map[string]any)["plugin"].(map[string]any)["parameters"].(map[string]any)
	if params["serverName"] != "tea-ws1-dpg-source" {
		t.Errorf("recovery serverName = %v, want tea-ws1-dpg-source", params["serverName"])
	}
}

// The purge walks prefixes, not objects. Keyed on the bare CR name it would
// delete a same-named database's archive in another workspace — a live database
// losing its backups because an unrelated one was deleted (w7/040).
func TestBackupPurgeTargetsOnlyThisDatabasesPrefixes(t *testing.T) {
	r := &DatabaseReconciler{Backup: BackupStore{
		DestinationPath: "s3://backups/postgres", EndpointURL: "https://s3.example", S3Secret: "backup-creds",
	}}
	tenant := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-ws1", UID: "uid-1"},
		Status:     appv1alpha1.DatabaseStatus{BackupServerName: "tea-ws1-dpg-orders"},
	}
	prefixes := databaseArchivePrefixes(tenant)
	if slices.Contains(prefixes, "dpg-orders") {
		t.Error("purge set contains the bare name — it would erase another workspace's live archive")
	}
	for _, want := range []string{"tea-ws1-dpg-orders", "tea-ws1-dpg-orders-pg17", "tea-ws1-dpg-orders-pg18"} {
		if !slices.Contains(prefixes, want) {
			t.Errorf("purge set missing %q: %v — a generation would be left behind", want, prefixes)
		}
	}
	if len(prefixes) != len(uniqueStrings(prefixes)) {
		t.Errorf("purge set has duplicates: %v", prefixes)
	}

	env := purgeJobEnv(r.dbBackupPurgeJob(tenant, nil))
	if !strings.Contains(env["PREFIXES"], "tea-ws1-dpg-orders") {
		t.Errorf("purge Job PREFIXES = %q, want the scoped prefixes", env["PREFIXES"])
	}
	if slices.Contains(strings.Fields(env["PREFIXES"]), "dpg-orders") {
		t.Errorf("purge Job would delete the bare prefix: %q", env["PREFIXES"])
	}

	// A legacy database in the apps namespace keeps purging exactly what it did.
	legacy := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{
		Name: "dpg-orders", Namespace: defaultAppsNamespace, UID: "uid-2",
	}}
	got := purgeJobPrefixes(r.dbBackupPurgeJob(legacy, &r.Backup))
	// One generation per major a database can ever have archived on, 19 among
	// them since w3/m748.
	// Its logical exports go too (w5/222).
	want := []string{"dpg-orders", "dpg-orders-pg13", "dpg-orders-pg14", "dpg-orders-pg15", "dpg-orders-pg16", "dpg-orders-pg17", "dpg-orders-pg18", "dpg-orders-pg19", "logical-exports/dpg-orders"}
	if !slices.Equal(got, want) {
		t.Errorf("legacy purge set = %v, want %v", got, want)
	}

	// Every logical export the database wrote lies below a prefix the purge
	// deletes, so the two cannot drift apart.
	for _, db := range []*appv1alpha1.Database{tenant, legacy} {
		key := logicalExportObjectKey(r.Backup.DestinationPath, db, "exp-c185th5c2rvvnhbfiltg", "2026-07-14T11_00Z.dir.tar.gz")
		prefixes := purgeJobPrefixes(r.dbBackupPurgeJob(db, &r.Backup))
		if !slices.ContainsFunc(prefixes, func(p string) bool {
			return strings.HasPrefix(key, r.Backup.DestinationPath+"/"+p+"/")
		}) {
			t.Errorf("export %s of %s/%s is below no purge prefix %v", key, db.Namespace, db.Name, prefixes)
		}
	}
}

// A Database rebuilt in place was restored from a copy of its own archive,
// kept as <server name>-src, and that copy goes with it when it is deleted.
// Every other recovery source is another database's archive, so it adds
// nothing to the purge and is no reason to run one.
func TestBackupPurgeCoversOnlyTheCopyADatabaseWasRebuiltFrom(t *testing.T) {
	const own = "tea-ws1-dpg-orders"
	database := func(namespace string, rec *appv1alpha1.DatabaseRecovery) *appv1alpha1.Database {
		return &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: namespace},
			Spec:       appv1alpha1.DatabaseSpec{Recovery: rec},
		}
	}
	for _, tc := range []struct {
		name           string
		namespace      string // "tea-ws1" when empty
		source, server string
		wantCopy       bool
	}{
		{name: "its own copy", source: "dpg-orders", server: own + "-src", wantCopy: true},
		{name: "its own per-major copy", source: "dpg-orders", server: own + "-pg17-src", wantCopy: true},
		{name: "its own copy in the apps namespace", namespace: defaultAppsNamespace, source: "dpg-orders", server: "dpg-orders-src", wantCopy: true},

		{name: "a point-in-time restore", source: "dpg-live", server: "tea-ws1-dpg-live"},
		{name: "a point-in-time restore of an upgraded database", source: "dpg-live", server: "tea-ws1-dpg-live-pg17"},
		{name: "a point-in-time restore with no server name", source: "dpg-live"},
		{name: "a source whose own name ends in -src", source: "dpg-live-src", server: "tea-ws1-dpg-live-src"},
		{name: "a source named like this database's copy", source: "dpg-orders-src", server: own + "-src"},
		{name: "another database's copy", source: "dpg-live", server: "tea-ws1-dpg-live-src"},
		{name: "another database's copy under its own name", source: "dpg-orders", server: "tea-ws1-dpg-live-src"},
		{name: "a longer name that shares its prefix", source: "dpg-orders", server: own + "2-src"},
		{name: "a shorter name that shares its prefix", source: "dpg-orders", server: "tea-ws1-dpg-order-src"},
		{name: "the same name in another workspace", source: "dpg-orders", server: "tea-ws2-dpg-orders-src"},
		{name: "the same name in the apps namespace", source: "dpg-orders", server: "dpg-orders-src"},
		{name: "a suffix after -src", source: "dpg-orders", server: own + "-src-pg17"},
		{name: "a major no archive carries", source: "dpg-orders", server: own + "-pg1-src"},
		{name: "a bare suffix", source: "dpg-orders", server: "-src"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			namespace := tc.namespace
			if namespace == "" {
				namespace = "tea-ws1"
			}
			restored := database(namespace, &appv1alpha1.DatabaseRecovery{SourceDatabase: tc.source, SourceBackupServerName: tc.server})
			want := databaseArchivePrefixes(database(namespace, nil))
			if tc.wantCopy {
				want = append(want, tc.server)
			}
			got := databaseArchivePrefixes(restored)
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("purge set = %v, want %v", got, want)
			}
			// Backups off, no archive of its own yet and no exports: only the
			// copy can be a reason to purge.
			if got := databaseHasArchive(restored); got != tc.wantCopy {
				t.Errorf("databaseHasArchive = %v, want %v", got, tc.wantCopy)
			}
		})
	}
}

// The purge Job's own script, run against a stub aws, deletes from a shared
// bucket the deleted database's objects and no other's. `aws s3 rm
// --recursive` deletes every key that starts with the URL it is given, so a
// prefix without its closing slash would reach a longer name too.
func TestBackupPurgeScriptLeavesEveryOtherDatabasesObjects(t *testing.T) {
	const store = "s3://backups/postgres"
	r := &DatabaseReconciler{Backup: BackupStore{DestinationPath: store, EndpointURL: "https://s3.example", S3Secret: "backup-creds"}}
	rebuilt := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders", Namespace: "tea-ws1", UID: "uid-1"},
		Spec: appv1alpha1.DatabaseSpec{Recovery: &appv1alpha1.DatabaseRecovery{
			SourceDatabase: "dpg-orders", SourceBackupServerName: "tea-ws1-dpg-orders-src",
		}},
		Status: appv1alpha1.DatabaseStatus{BackupsEnabled: true, BackupServerName: "tea-ws1-dpg-orders"},
	}
	// Restored from the live dpg-orders at a point in time.
	restored := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-copy", Namespace: "tea-ws1", UID: "uid-2"},
		Spec: appv1alpha1.DatabaseSpec{Recovery: &appv1alpha1.DatabaseRecovery{
			SourceDatabase: "dpg-orders", SourceBackupServerName: "tea-ws1-dpg-orders",
		}},
		Status: appv1alpha1.DatabaseStatus{BackupsEnabled: true, BackupServerName: "tea-ws1-dpg-copy"},
	}
	bucket := []string{
		"tea-ws1-dpg-orders/base/1/data.tar.gz",
		"tea-ws1-dpg-orders-pg18/wals/1.gz",
		"tea-ws1-dpg-orders-src/base/1/data.tar.gz",
		"logical-exports/tea-ws1-dpg-orders/exp-1/dump.tar.gz",

		"tea-ws1-dpg-copy/base/1/data.tar.gz",

		"tea-ws1-dpg-orders2/base/1/data.tar.gz",
		"tea-ws1-dpg-orders2-src/base/1/data.tar.gz",
		"tea-ws1-dpg-orders-src2/base/1/data.tar.gz",
		"tea-ws1-dpg-live/base/1/data.tar.gz",
		"tea-ws1-dpg-live-src/base/1/data.tar.gz",
		"tea-ws2-dpg-orders/base/1/data.tar.gz",
		"tea-ws2-dpg-orders-src/base/1/data.tar.gz",
		"dpg-orders-src/base/1/data.tar.gz",
		"logical-exports/tea-ws1-dpg-live/exp-1/dump.tar.gz",
	}
	for _, tc := range []struct {
		name string
		db   *appv1alpha1.Database
		want []string
	}{
		{name: "a rebuilt database takes its copy with it", db: rebuilt, want: bucket[:4]},
		{name: "a point-in-time restore leaves its live source", db: restored, want: bucket[4:5]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			urls := purgedURLs(t, r.dbBackupPurgeJob(tc.db, &r.Backup))
			var deleted []string
			for _, key := range bucket {
				if slices.ContainsFunc(urls, func(url string) bool { return strings.HasPrefix(store+"/"+key, url) }) {
					deleted = append(deleted, key)
				}
			}
			if !slices.Equal(deleted, tc.want) {
				t.Errorf("the purge deletes %v, want %v", deleted, tc.want)
			}
		})
	}
}

// purgedURLs runs the purge Job's container commands with a stub aws and
// returns the URL of every `aws s3 rm --recursive` it makes.
func purgedURLs(t *testing.T, job *batchv1.Job) []string {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	stub := "#!/bin/sh\n[ \"$1 $2 $4\" = 's3 rm --recursive' ] || exit 64\necho \"$3\" >>\"$CALLS\"\n"
	if err := os.WriteFile(filepath.Join(dir, "aws"), []byte(stub), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, container := range job.Spec.Template.Spec.Containers {
		cmd := exec.Command(container.Command[0], append(slices.Clone(container.Command[1:]), container.Args...)...)
		cmd.Env = []string{"PATH=" + dir, "CALLS=" + calls}
		for _, e := range container.Env {
			cmd.Env = append(cmd.Env, e.Name+"="+e.Value)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s script: %v\n%s", container.Name, err, out)
		}
	}
	out, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(out))
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// purgeJobPrefixes is every prefix the purge Job deletes below, in any of its
// containers.
func purgeJobPrefixes(job *batchv1.Job) []string {
	prefixes := make([]string, 0, len(job.Spec.Template.Spec.Containers))
	for _, container := range job.Spec.Template.Spec.Containers {
		prefixes = append(prefixes, strings.Fields(envValue(container.Env, "PREFIXES"))...)
	}
	return prefixes
}

// purgeJobEnv is the environment of the container that deletes the archives.
func purgeJobEnv(job *batchv1.Job) map[string]string {
	env := map[string]string{}
	for _, e := range job.Spec.Template.Spec.Containers[0].Env {
		env[e.Name] = e.Value
	}
	return env
}
