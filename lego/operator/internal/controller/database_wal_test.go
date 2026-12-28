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
	"strconv"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func serverParameters(spec map[string]any) map[string]any {
	return spec["postgresql"].(map[string]any)["parameters"].(map[string]any)
}

// walMB reads a WAL size the projection wrote ("0" or "<n>MB") in megabytes.
func walMB(t *testing.T, value any) int64 {
	t.Helper()
	s, _ := value.(string)
	n, err := strconv.ParseInt(strings.TrimSuffix(s, "MB"), 10, 64)
	if err != nil {
		t.Fatalf("WAL size %#v is not <n>MB", value)
	}
	return n
}

// TestWALFollowsTheStorageSize pins the values. Below the 10 GB
// read-replica floor a database keeps no WAL for streaming, and a 1 GB one
// runs what a 1 GB Render database runs (w6/200,
// docs/render-artifacts/postgres-wal-settings.md), so it is not half WAL
// (w6/m729 t005 measured 480 MB of pg_wal beside 400 MB of data); a 5 GB one
// runs a sixteenth of its size (w6/m735); from the floor it runs what every
// database ran before.
func TestWALFollowsTheStorageSize(t *testing.T) {
	for _, tc := range []struct {
		storageGB      int32
		keep, max, min string
	}{
		{1, "0", "128MB", "80MB"},
		{5, "0", "320MB", "80MB"},
		{10, "512MB", "1024MB", "80MB"},
		{15, "512MB", "1024MB", "80MB"},
		{16384, "512MB", "1024MB", "80MB"},
	} {
		got := serverParameters(cnpgClusterSpec(clusterParams{plan: tiers.Postgres.Resolve("basic-1gb"), storageGB: tc.storageGB}))
		if got[paramWALKeepSize] != tc.keep || got[paramMaxWALSize] != tc.max || got[paramMinWALSize] != tc.min {
			t.Errorf("%d GB: wal_keep_size %v, max_wal_size %v, min_wal_size %v; want %s, %s, %s", tc.storageGB,
				got[paramWALKeepSize], got[paramMaxWALSize], got[paramMinWALSize], tc.keep, tc.max, tc.min)
		}
	}
}

// Every size CloudNativePG's admission accepts (min_wal_size below
// max_wal_size, cluster_webhook.go validateWalSizeConfiguration at v1.30.1),
// PostgreSQL's two-segment floor holds, no size runs less max_wal_size than
// a 1 GB Render database, and none keeps more WAL than every database did
// before (512 MB kept, 1 GB max, 80 MB min).
func TestWALSizesAreAdmissibleAndNeverAboveTheOldDefaults(t *testing.T) {
	sizes := []int32{0, 1, 2, 3, 4, 5, 6, 9, 10, 11, 20, 100, 16384}
	for _, gb := range sizes {
		params := walSizeParameters(gb)
		keep, maxMB, minMB := walMB(t, params[paramWALKeepSize]), walMB(t, params[paramMaxWALSize]), walMB(t, params[paramMinWALSize])
		if minMB >= maxMB {
			t.Errorf("%d GB: min_wal_size %d MB is not below max_wal_size %d MB; CloudNativePG refuses the Cluster", gb, minMB, maxMB)
		}
		if minMB < 2*16 {
			t.Errorf("%d GB: min_wal_size %d MB is below PostgreSQL's two segments", gb, minMB)
		}
		if keep > walKeepSizeMB || maxMB > walMaxSizeMB || minMB > walMinSizeMB {
			t.Errorf("%d GB: %v keeps more WAL than before", gb, params)
		}
		if maxMB < renderMaxWALSizeMB {
			t.Errorf("%d GB: max_wal_size %d MB is below a 1 GB Render database's %d MB", gb, maxMB, renderMaxWALSizeMB)
		}
		if gb > 0 && gb < tiers.PostgresReadReplicaMinStorageGB && keep+maxMB > int64(gb)*1024/8 {
			t.Errorf("%d GB: %d MB of WAL is more than an eighth of the storage", gb, keep+maxMB)
		}
	}
}

// wal_keep_size 0 is safe only because nothing streams from a database below
// the floor without a slot. Should the read-replica or logical-replication
// minimum ever start below it, or a small database's standby lose its slot,
// a replica, subscriber or standby would lose the WAL it needs.
func TestNothingStreamsWithoutASlotBelowTheWALFloor(t *testing.T) {
	floor := tiers.PostgresReadReplicaMinStorageGB
	if tiers.PostgresLogicalReplicationMinStorageGB < floor {
		t.Errorf("logical replication starts at %d GB, below the %d GB WAL floor", tiers.PostgresLogicalReplicationMinStorageGB, floor)
	}
	// High availability needs a plan, not a size (w3-routine/298), so a 1 GB
	// database may have a standby. CloudNativePG gives it a slot unless the
	// Cluster turns replicationSlots.highAvailability off.
	for _, id := range tiers.Postgres.IDs() {
		plan := tiers.Postgres.Resolve(id)
		if !plan.SupportsHighAvailability() {
			continue
		}
		spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, dbname: "d", owner: "o", highAvailability: true})
		if keep := serverParameters(spec)[paramWALKeepSize]; keep != "0" {
			t.Fatalf("%s: wal_keep_size = %v at 1 GB, want 0", id, keep)
		}
		if enabled, set, err := unstructured.NestedBool(spec, "replicationSlots", "highAvailability", "enabled"); err != nil || set && !enabled {
			t.Errorf("%s: a 1 GB database's standby has no replication slot: %v", id, spec["replicationSlots"])
		}
	}
}

// A legacy declared WAL size, in any spelling, never reaches postgresql.conf
// beside the operator's, and declared tuning beside it survives.
func TestDeclaredWALSizesGiveWayToTheStorages(t *testing.T) {
	p := clusterParams{plan: tiers.Postgres.Resolve("free"), storageGB: 1, parameters: map[string]string{
		"max_wal_size": "4GB", " WAL_KEEP_SIZE ": "2GB", "Min_Wal_Size": "1GB", "work_mem": "8MB",
	}}
	params := serverParameters(cnpgClusterSpec(p))
	want := walSizeParameters(1)
	for name, value := range want {
		if params[name] != value {
			t.Errorf("%s = %v, want the operator's %v", name, params[name], value)
		}
	}
	for name := range params {
		if folded := strings.ToLower(strings.TrimSpace(name)); name != folded {
			t.Errorf("declared %q reached postgresql.conf beside the operator's %s", name, folded)
		}
	}
	if params["work_mem"] != "8MB" {
		t.Errorf("declared work_mem dropped with the WAL sizes: %v", params)
	}
}

// A storage increase moves the WAL on the reconcile that writes the new size,
// and a restore or a read replica runs the values for its own size: a restore
// keeps its source's, a replica copies its primary's storage and settings.
func TestWALMovesWithTheSizeOnEveryCluster(t *testing.T) {
	plan := tiers.Postgres.Resolve("basic-1gb")
	five := serverParameters(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 5}))
	ten := serverParameters(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 10}))
	if five[paramMaxWALSize] == ten[paramMaxWALSize] || ten[paramWALKeepSize] != megabytes(walKeepSizeMB) {
		t.Errorf("5 → 10 GB left the WAL at %v / %v, want the 10 GB values %v", five[paramMaxWALSize], ten[paramMaxWALSize], walSizeParameters(10))
	}

	// A database made before w6/m729 keeps its ~10 GB whole-volume
	// filesystem (clusterStorageClass) and runs the WAL of the size it is
	// sold at, not of the volume.
	legacy := serverParameters(cnpgClusterSpec(clusterParams{plan: tiers.Postgres.Resolve("free"), storageGB: 1, storageClass: "hcloud-volumes-luks"}))
	for name, value := range walSizeParameters(1) {
		if legacy[name] != value {
			t.Errorf("whole-volume 1 GB database: %s = %v, want %v", name, legacy[name], value)
		}
	}

	restored := serverParameters(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 5, dbname: "d", owner: "d_user",
		store: &testStore, recovery: &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"},
		parameters: map[string]string{"max_wal_size": "4GB"}}))
	for name, value := range walSizeParameters(5) {
		if restored[name] != value {
			t.Errorf("restore at 5 GB: %s = %v, want %v", name, restored[name], value)
		}
	}

	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	primary, _, _ := unstructured.NestedMap(replicaPrimary(t, db, 1, 18).Object, "spec")
	replica := serverParameters(readReplicaClusterSpec(db, "a", primary, nil))
	for name, value := range walSizeParameters(10) {
		if replica[name] != value {
			t.Errorf("read replica of a 10 GB primary: %s = %v, want %v", name, replica[name], value)
		}
	}
}

// A publisher keeps its slot bound beside the WAL sizes, and an HA publisher
// on 17+ keeps CloudNativePG's HA slots on: its standby is fed by its slot,
// not by wal_keep_size.
func TestWALSizesLeaveSlotsAlone(t *testing.T) {
	lr := &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader"}
	p := publisherParams(lr)
	p.highAvailability, p.version = true, "18"
	spec := cnpgClusterSpec(p)
	params := serverParameters(spec)
	if params[paramMaxSlotWALKeepSize] != slotWALKeepSize(p.storageGB) {
		t.Errorf("publisher's %s = %v, want %s", paramMaxSlotWALKeepSize, params[paramMaxSlotWALKeepSize], slotWALKeepSize(p.storageGB))
	}
	for name, value := range walSizeParameters(p.storageGB) {
		if params[name] != value {
			t.Errorf("publisher's %s = %v, want %v", name, params[name], value)
		}
	}
	if !syncsLogicalSlots(p) {
		t.Fatal("fixture does not synchronize logical slots")
	}
	if enabled, found, _ := unstructured.NestedBool(spec, "replicationSlots", "highAvailability", "enabled"); found && !enabled {
		t.Error("an HA Cluster turns CloudNativePG's HA slots off; its standby would depend on wal_keep_size")
	}
	plain := cnpgClusterSpec(clusterParams{plan: tiers.Postgres.Resolve("pro-4gb"), storageGB: 10, highAvailability: true})
	if _, found, _ := unstructured.NestedFieldNoCopy(plain, "replicationSlots"); found {
		t.Error("an HA Cluster sets replicationSlots; CloudNativePG's default keeps HA slots on")
	}
}

// walCompression is the wal_compression a projected Cluster sets, "" when it
// sets none and PostgreSQL's off holds.
func walCompression(spec map[string]any) any {
	value, set := serverParameters(spec)[paramWALCompression]
	if !set {
		return ""
	}
	return value
}

// TestWALCompressesWithLZ4From15 pins the value per major: lz4 on 15 and
// later, as Render sets it, and nothing on 13 and 14, whose servers know only
// on and off and stop at a start given lz4 (w6/293). A new database without a
// version is created on the default major, and an existing one whose major is
// unknown sets nothing.
func TestWALCompressesWithLZ4From15(t *testing.T) {
	plan := tiers.Postgres.Resolve("basic-1gb")
	for _, version := range permittedPostgresVersions(t) {
		want := any("")
		if mustAtoi(t, version) >= 15 {
			want = "lz4"
		}
		if got := walCompression(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, version: version})); got != want {
			t.Errorf("PostgreSQL %s: wal_compression %#v, want %#v", version, got, want)
		}
		running := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, runningVersion: version, dataVersion: version})
		if got := walCompression(running); got != want {
			t.Errorf("unversioned database running %s: wal_compression %#v, want %#v", version, got, want)
		}
	}
	if got := walCompression(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, creating: true})); got != "lz4" {
		t.Errorf("new database on the default %s: wal_compression %#v, want lz4", appv1alpha1.DefaultPostgresVersion, got)
	}
	if got := walCompression(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1})); got != "" {
		t.Errorf("existing database of unknown major: wal_compression %#v, want none", got)
	}
}

// An in-place upgrade from 13 or 14 keeps the WAL uncompressed until
// pg_upgrade has moved the data directory: CNPG's upgrade Job starts the old
// server with the Cluster's settings, and lz4 would stop it. From then on the
// target's lz4 holds, before its instance is ready, so the instance starts
// with it and takes no reload after. An upgrade from 15 or later compresses
// throughout.
func TestWALCompressionWaitsForAnUpgradeFrom14(t *testing.T) {
	plan := tiers.Postgres.Resolve("basic-1gb")
	project := func(version, data, running string) any {
		return walCompression(cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, version: version,
			dataVersion: data, runningVersion: running, dbname: "app", owner: "app"}))
	}
	for _, tc := range []struct {
		source, target    string
		pending, upgraded any
	}{
		{"13", "17", "", "lz4"},
		{"14", "15", "", "lz4"},
		{"14", "18", "", "lz4"},
		{"15", "18", "lz4", "lz4"},
		{"16", "17", "lz4", "lz4"},
	} {
		if got := project(tc.target, tc.source, tc.source); got != tc.pending {
			t.Errorf("%s → %s pending: wal_compression %#v, want %#v", tc.source, tc.target, got, tc.pending)
		}
		// A Cluster that has not reported its data directory falls back to
		// the major the Database recorded.
		if got := project(tc.target, "", tc.source); got != tc.pending {
			t.Errorf("%s → %s, data major unreported: wal_compression %#v, want %#v", tc.source, tc.target, got, tc.pending)
		}
		if got := project(tc.target, tc.target, tc.source); got != tc.upgraded {
			t.Errorf("%s → %s after pg_upgrade: wal_compression %#v, want %#v", tc.source, tc.target, got, tc.upgraded)
		}
		if got := project(tc.target, tc.target, tc.target); got != "lz4" {
			t.Errorf("%s → %s done: wal_compression %#v, want lz4", tc.source, tc.target, got)
		}
	}
}

// wal_compression is the platform's: a legacy declared value of any spelling
// gives way to lz4 on 15 and later, and to PostgreSQL's off on 13 and 14, as
// Render's 13 and 14 databases run it. A read replica copies its primary's.
func TestDeclaredWALCompressionGivesWayToThePlatforms(t *testing.T) {
	declared := map[string]string{"wal_compression": "pglz", " WAL_Compression ": "on", "work_mem": "8MB"}
	for version, want := range map[string]any{"14": "", "17": "lz4"} {
		spec := cnpgClusterSpec(clusterParams{plan: tiers.Postgres.Resolve("free"), storageGB: 1, version: version, parameters: declared})
		if got := walCompression(spec); got != want {
			t.Errorf("PostgreSQL %s: wal_compression %#v, want %#v", version, got, want)
		}
		params := serverParameters(spec)
		for name := range params {
			if folded := strings.ToLower(strings.TrimSpace(name)); folded == paramWALCompression && name != folded {
				t.Errorf("PostgreSQL %s: declared %q reached postgresql.conf beside the operator's", version, name)
			}
		}
		if params["work_mem"] != "8MB" {
			t.Errorf("PostgreSQL %s: declared work_mem dropped with wal_compression: %v", version, params)
		}
	}

	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: replicaDB, Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-1gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	primary, _, _ := unstructured.NestedMap(replicaPrimary(t, db, 1, 18).Object, "spec")
	if got := walCompression(readReplicaClusterSpec(db, "a", primary, nil)); got != "lz4" {
		t.Errorf("read replica of an 18 primary: wal_compression %#v, want lz4", got)
	}
}
