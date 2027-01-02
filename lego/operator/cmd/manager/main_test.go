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

package main

import (
	"net"
	"os"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/operator/internal/controller"
	"github.com/bex-co/bex/lego/operator/internal/publish"
)

// w6/m469: the manager hashes the proxy binary its image carries; one it
// cannot read holds no proxy's image, rather than a hash of nothing.
func TestPositiveEnvInt(t *testing.T) {
	const key = "BEX_TEST_POSITIVE_ENV_INT"
	for _, tc := range []struct {
		name  string
		value string
		want  int
	}{
		{name: "unset", value: "", want: 1},
		{name: "positive", value: "2", want: 2},
		{name: "zero", value: "0", want: 1},
		{name: "negative", value: "-3", want: 1},
		{name: "malformed", value: "many", want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(key, tc.value)
			if got := positiveEnvInt(key, 1); got != tc.want {
				t.Fatalf("positiveEnvInt(%q, 1) = %d, want %d", key, got, tc.want)
			}
		})
	}
}

// w4/m671: BEX_IMAGE_CHECK_INTERVAL paces the image availability check; 0
// turns it off, and a value that is no duration keeps the default.
func TestImageCheckInterval(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"":    controller.DefaultImageCheckInterval,
		"2m":  2 * time.Minute,
		"0":   0,
		"-1h": controller.DefaultImageCheckInterval,
		"6":   controller.DefaultImageCheckInterval,
	} {
		t.Setenv("BEX_IMAGE_CHECK_INTERVAL", value)
		if got := imageCheckInterval(); got != want {
			t.Errorf("BEX_IMAGE_CHECK_INTERVAL=%q: %v, want %v", value, got, want)
		}
	}
}

// managerContainer reads the manager container from the shipped manifest, the
// one production runs.
func managerContainer(t *testing.T) corev1.Container {
	t.Helper()
	raw, err := os.ReadFile("../../config/manager/manager.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for doc := range strings.SplitSeq(string(raw), "\n---\n") {
		var dep appsv1.Deployment
		if yaml.Unmarshal([]byte(doc), &dep) != nil || dep.Kind != "Deployment" {
			continue
		}
		for _, c := range dep.Spec.Template.Spec.Containers {
			if c.Name == "manager" {
				return c
			}
		}
	}
	t.Fatal("config/manager/manager.yaml has no manager container")
	return corev1.Container{}
}

// The pprof endpoint is unauthenticated: it may only listen on the pod's own
// loopback, where `kubectl port-forward` reaches it and no other pod does.
func TestManagerServesPprofOnLoopbackOnly(t *testing.T) {
	var addr string
	for _, a := range managerContainer(t).Args {
		if v, ok := strings.CutPrefix(a, "--pprof-bind-address="); ok {
			addr = v
		}
	}
	if addr == "" {
		t.Fatal("the manager does not enable pprof")
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("pprof address %q: %v", addr, err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		t.Fatalf("pprof binds %q: it must listen on a loopback address, never the pod network", addr)
	}
}

// minManagerCPUMilli leaves room for the manager's reconcile bursts: at 500m it
// was CFS-throttled in 92-99% of its periods and its App queue waited minutes
// (w21/m421 t001).
const minManagerCPUMilli = 1000

func TestManagerCPULimitLeavesRoomForBursts(t *testing.T) {
	limits := managerContainer(t).Resources.Limits
	if got := limits.Cpu().MilliValue(); got < minManagerCPUMilli {
		t.Fatalf("the manager's CPU limit is %dm, below %dm: its bursts are throttled and the App queue waits (w21/m421)",
			got, minManagerCPUMilli)
	}
}

// w9/m492: an s3 build cache missing a coordinate refuses to start rather than
// running every build uncached, and any other mode needs no store at all.
func TestBuildCacheStoreRefusesAnIncompleteS3Store(t *testing.T) {
	full := map[string]string{
		"BEX_BUILD_CACHE_S3_ENDPOINT": "https://s3.example",
		"BEX_BUILD_CACHE_S3_BUCKET":   "bex-build-cache",
		"BEX_BUILD_CACHE_S3_REGION":   "eu-central-2",
		"BEX_BUILD_CACHE_S3_SECRET":   "bex-build-cache-s3",
	}
	set := func(t *testing.T, without string) {
		for k, v := range full {
			if k == without {
				v = ""
			}
			t.Setenv(k, v)
		}
	}
	set(t, "")
	store, err := buildCacheStore("s3", "", "bex-build")
	if err != nil || store.Bucket != "bex-build-cache" || store.Region != "eu-central-2" || !store.Configured() {
		t.Fatalf("complete s3 store = %+v, %v", store, err)
	}
	// Region is optional; the rest, and a separate build namespace, are not.
	required := []string{"BEX_BUILD_CACHE_S3_ENDPOINT", "BEX_BUILD_CACHE_S3_BUCKET", "BEX_BUILD_CACHE_S3_SECRET"}
	for _, missing := range required {
		set(t, missing)
		if _, err := buildCacheStore("s3", "", "bex-build"); err == nil || !strings.Contains(err.Error(), missing) {
			t.Errorf("s3 store without %s: err = %v", missing, err)
		}
	}
	set(t, "BEX_BUILD_CACHE_S3_REGION")
	if _, err := buildCacheStore("s3", "", "bex-build"); err != nil {
		t.Errorf("an s3 store without a region was refused: %v", err)
	}
	if _, err := buildCacheStore("s3", "", ""); err == nil || !strings.Contains(err.Error(), "BEX_BUILD_NAMESPACE") {
		t.Errorf("an s3 store with co-located builds: err = %v", err)
	}
	for _, mode := range []string{"", "registry", "off"} {
		if store, err := buildCacheStore(mode, "", ""); err != nil || store.Configured() {
			t.Errorf("mode %q = %+v, %v; want no store", mode, store, err)
		}
	}
}

// BEX_BUILD_CACHE_KEYS=workspace: every build holds its own workspace's key,
// so the store carries no bucket-wide Secret for any build or purge to hold,
// and needs none configured.
func TestBuildCacheStoreWithWorkspaceKeysHoldsNoBucketWideKey(t *testing.T) {
	t.Setenv("BEX_BUILD_CACHE_S3_ENDPOINT", "https://s3.example")
	t.Setenv("BEX_BUILD_CACHE_S3_BUCKET", "bex-build-cache")
	t.Setenv("BEX_BUILD_CACHE_S3_SECRET", "bex-build-cache-s3")
	store, err := buildCacheStore("s3", "workspace", "bex-build")
	if err != nil || !store.Configured() || store.Secret != "" {
		t.Fatalf("workspace-keyed store = %+v, %v; want a store with no bucket-wide Secret", store, err)
	}
	t.Setenv("BEX_BUILD_CACHE_S3_SECRET", "")
	if _, err := buildCacheStore("s3", "workspace", "bex-build"); err != nil {
		t.Errorf("a workspace-keyed store refused for lacking the bucket-wide Secret: %v", err)
	}
	_, err = buildCacheStore("s3", "workspace", "")
	if err == nil || !strings.Contains(err.Error(), "BEX_BUILD_NAMESPACE") {
		t.Errorf("workspace keys with co-located builds: err = %v", err)
	}
	for _, mode := range []string{"", "registry"} {
		if _, err := buildCacheStore(mode, "workspace", "bex-build"); err == nil {
			t.Errorf("BEX_BUILD_CACHE_KEYS=workspace accepted with BEX_BUILD_CACHE=%q", mode)
		}
	}
	if _, err := buildCacheStore("s3", "shared", "bex-build"); err == nil {
		t.Error(`BEX_BUILD_CACHE_KEYS other than unset or "workspace" was accepted`)
	}
}

// BEX_STATIC_PUBLISH_KEYS turns workspace publishing keys on only as
// "workspace", and only where there is a store to reach and a build namespace to
// keep the keys in.
func TestStaticPublishKeysNeedTheStoreAndABuildNamespace(t *testing.T) {
	store := publish.Store{Endpoint: "https://s3.example", Bucket: "bex-static", Secret: "bex-static-publish-s3"}
	for name, tc := range map[string]struct {
		mode      string
		store     publish.Store
		namespace string
		on        bool
		wantErr   string
	}{
		"unset":                 {"", store, "bex-build", false, ""},
		"unset, with no store":  {"", publish.Store{}, "", false, ""},
		"on":                    {workspaceKeys, store, "bex-build", true, ""},
		"on with no store":      {workspaceKeys, publish.Store{}, "bex-build", false, "BEX_STATIC_S3_ENDPOINT"},
		"on with builds beside": {workspaceKeys, store, "", false, "BEX_BUILD_NAMESPACE"},
		"another value":         {"shared", store, "bex-build", false, `must be unset or "workspace"`},
	} {
		on, err := staticPublishKeys(tc.mode, tc.store, tc.namespace)
		if on != tc.on || (err == nil) != (tc.wantErr == "") || err != nil && !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: on %t, %v; want %t and %q", name, on, err, tc.on, tc.wantErr)
		}
	}
}

// The workspace backup key minter runs where something can use its keys, and
// mints for disks only where BEX_DISK_SNAPSHOT_KEYS=workspace. A mode no minter
// can serve stops the operator instead of leaving backups waiting.
func TestTenantBackupMinterServesTheConfiguredModes(t *testing.T) {
	const endpoint = "https://s3.example"
	db := controller.BackupStore{DestinationPath: "s3://b/postgres", EndpointURL: endpoint, S3Secret: "db-s3"}
	kv := controller.BackupStore{DestinationPath: "s3://b/keyvalue", EndpointURL: endpoint, S3Secret: "kv-s3"}
	disks := controller.DiskSnapshotStore{Endpoint: endpoint, Bucket: "disks", S3Secret: "disk-s3", AgePublicKey: "age1"}
	unarmed := disks
	unarmed.AgePublicKey = "" // its Secret is gone
	var (
		noStore controller.BackupStore
		noDisks controller.DiskSnapshotStore
	)
	for _, tc := range []struct {
		name                    string
		db, kv                  controller.BackupStore
		disks                   controller.DiskSnapshotStore
		datastoreMode, diskMode string
		want                    string // the Secrets minted into, "" for no minter
		wantErr                 string
	}{
		{"nothing configured", noStore, noStore, noDisks, "", "", "", ""},
		{"datastores alone", db, kv, disks, "", "", "db-s3 kv-s3 ", ""},
		{"disks hold the shared key", db, kv, disks, workspaceKeys, "", "db-s3 kv-s3 ", ""},
		{"both", db, kv, disks, workspaceKeys, workspaceKeys, "db-s3 kv-s3 disk-s3", ""},
		{"disks alone", noStore, noStore, disks, "", workspaceKeys, "  disk-s3", ""},
		{"disks with no recipient", noStore, noStore, unarmed, "", workspaceKeys, "  disk-s3", ""},
		{"half a datastore contract", db, noStore, disks, "", "", "", ""},
		{"datastores with no contract", db, noStore, noDisks, workspaceKeys, "", "", "BEX_TENANT_BACKUP_KEYS"},
		{"disks with no contract", db, kv, noDisks, "", workspaceKeys, "", "BEX_DISK_SNAPSHOT_KEYS"},
		{"an unknown disk mode", noStore, noStore, disks, "", "shared", "", "BEX_DISK_SNAPSHOT_KEYS"},
		{"an unknown datastore mode", db, kv, noDisks, "on", "", "", "BEX_TENANT_BACKUP_KEYS"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			minter, err := tenantBackupMinter(tc.db, tc.kv, tc.disks, tc.datastoreMode, tc.diskMode)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one naming %s", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if minter != nil {
				got = minter.PostgresSecret + " " + minter.KeyValueSecret + " " + minter.DiskSecret
			}
			if got != tc.want {
				t.Errorf("mints into %q, want %q", got, tc.want)
			}
		})
	}
}

// w4/m357: a mistyped wildcard setting stops the manager. Read as unset, it
// would order a certificate for every public datastore at once.
func TestWildcardTLSSecret(t *testing.T) {
	const k = "BEX_DB_WILDCARD_TLS_SECRET"
	for value, want := range map[string]string{
		"":                        "/",
		"traefik/db-wildcard-tls": "traefik/db-wildcard-tls",
		"db-wildcard-tls":         "",
		"/db-wildcard-tls":        "",
		"traefik/":                "",
		"traefik/db/tls":          "",
	} {
		t.Setenv(k, value)
		got, err := wildcardTLSSecret(k)
		if want == "" {
			if err == nil || !strings.Contains(err.Error(), k) {
				t.Errorf("%q: err = %v, want one naming %s", value, err, k)
			}
			continue
		}
		if err != nil || got.String() != want {
			t.Errorf("%q = %q, %v; want %q", value, got, err, want)
		}
	}
}
