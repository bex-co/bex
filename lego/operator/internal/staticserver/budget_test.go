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

package staticserver

import (
	"os"
	"strconv"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"sigs.k8s.io/yaml"
)

// cgroupLimitBytes is the static-server pod's memory limit in
// config/staticserver/deployment.yaml (2 GiB), which
// TestTheDeploymentHoldsTheBudgets reads; the deployment comment references
// this arithmetic.
const cgroupLimitBytes int64 = 2 << 30 // 2 GiB

// TestAggregateBudgetInvariant pins the codex-security round-18 budget: the
// three independent in-memory ceilings — the object cache, the live-body
// lease budget, and the fetch gate's in-flight byte budget — must sum to at
// most half of the pod's 2 GiB cgroup limit, leaving the other half for the
// bodies of unknown length io.ReadAll grows, the Go runtime/GC, the S3 SDK,
// and the resolver. Bump any one knob past the invariant and this test fails
// instead of the single replica OOMing in production.
func TestAggregateBudgetInvariant(t *testing.T) {
	// Each fetch reserves its own body's length (fetchgate.go), so the slots
	// no longer multiply into the budget; it must still admit one body at the
	// bound, or such a file could never be fetched.
	if defaultMaxInflightBytes < maxOriginObjectBytes {
		t.Fatalf("fetch-gate byte budget %d MiB cannot hold one %d MiB object", defaultMaxInflightBytes>>20, maxOriginObjectBytes>>20)
	}
	// The cache holds its bodies in memory, or with a cache directory only
	// its index (w37/m1135): whichever the pod runs, it fits.
	cache := max(int64(DefaultCacheBytes), DefaultCacheIndexBytes)
	aggregate := cache + defaultMaxLiveBodyBytes + defaultMaxInflightBytes
	maxAggregate := cgroupLimitBytes / 2
	if aggregate > maxAggregate {
		t.Fatalf("aggregate memory budget %d MiB (cache %d + live-body %d + fetch %d) exceeds %d MiB = 50%% of the %d MiB pod limit",
			aggregate>>20, cache>>20, defaultMaxLiveBodyBytes>>20, defaultMaxInflightBytes>>20,
			maxAggregate>>20, cgroupLimitBytes>>20)
	}
	// R25-05: one client cannot hold a site's fetches, nor one site the
	// replica's.
	if defaultMaxClientFetches >= defaultMaxSiteFetches || defaultMaxSiteFetches >= defaultMaxConcurrentFetches {
		t.Fatalf("fetch caps client %d, site %d, replica %d: each must be below the next",
			defaultMaxClientFetches, defaultMaxSiteFetches, defaultMaxConcurrentFetches)
	}
	if defaultMaxSiteEncodes >= defaultMaxConcurrentEncodes {
		t.Fatalf("one site may take all %d encode slots", defaultMaxConcurrentEncodes)
	}
	// The store's client keeps a connection for every request a replica can
	// hold at once, so a burst opens no new TLS session once it is warm.
	if originMaxIdleConns < defaultMaxConcurrentFetches+defaultMaxStreams {
		t.Fatalf("store client keeps %d idle connections for %d fetches and %d streams",
			originMaxIdleConns, defaultMaxConcurrentFetches, defaultMaxStreams)
	}
	// Automatic Brotli (w8/m79) adds no ceiling of its own: encoded variants
	// are charged to the cache, and each encode's working set is leased from
	// the live-body budget. Concurrent encodes at the largest admitted input
	// must leave at least half of that budget for serving.
	encodeWorkingSet := int64(defaultMaxConcurrentEncodes) * encodeLease(maxBrotliBytes)
	if encodeWorkingSet > defaultMaxLiveBodyBytes/2 {
		t.Fatalf("brotli encode working set %d MiB exceeds half of the %d MiB live-body budget",
			encodeWorkingSet>>20, defaultMaxLiveBodyBytes>>20)
	}
	// Nor do an external rewrite's (w8-routine/595): both kinds at once still
	// leave a third of it for serving, and one site cannot hold every slot.
	rewriteWorkingSet := int64(maxConcurrentRewriteEncodes) * rewriteEncodeLease
	if encodeWorkingSet+rewriteWorkingSet > defaultMaxLiveBodyBytes*2/3 {
		t.Fatalf("brotli encode working sets %d and %d MiB leave less than a third of the %d MiB live-body budget",
			encodeWorkingSet>>20, rewriteWorkingSet>>20, defaultMaxLiveBodyBytes>>20)
	}
	if maxSiteRewriteEncodes >= maxConcurrentRewriteEncodes {
		t.Fatalf("one site may take all %d rewrite encode slots", maxConcurrentRewriteEncodes)
	}
	t.Logf("aggregate budget %d MiB of %d MiB allowed (pod limit %d MiB); %d encodes lease %d MiB of %d MiB",
		aggregate>>20, maxAggregate>>20, cgroupLimitBytes>>20, defaultMaxConcurrentEncodes, encodeWorkingSet>>20, defaultMaxLiveBodyBytes>>20)
}

// diskHeadroom is what the cache directory's size limit must leave above the
// disk budget: the shard directories and the files evicted while a response
// still reads them (whose blocks the filesystem frees on its close), a
// response at most writeTimeout long.
const diskHeadroom = 1 << 30

// TestTheDeploymentHoldsTheBudgets reads config/staticserver/deployment.yaml:
// the memory limit is the one the aggregate budget above is held to, and the
// cache directory is a mounted emptyDir whose size limit holds the disk
// budget with room to spare, inside the pod's ephemeral-storage limit, under
// a root filesystem that stays read-only.
func TestTheDeploymentHoldsTheBudgets(t *testing.T) {
	raw, err := os.ReadFile("../../config/staticserver/deployment.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var dep appsv1.Deployment
	if err := yaml.Unmarshal(raw, &dep); err != nil {
		t.Fatal(err)
	}
	pod := dep.Spec.Template.Spec
	c := pod.Containers[0]
	if got := c.Resources.Limits.Memory().Value(); got != cgroupLimitBytes {
		t.Fatalf("memory limit %d, want the %d the budget is held to", got, cgroupLimitBytes)
	}
	if c.SecurityContext == nil || c.SecurityContext.ReadOnlyRootFilesystem == nil || !*c.SecurityContext.ReadOnlyRootFilesystem {
		t.Fatal("the root filesystem is writable")
	}
	env := map[string]string{}
	for _, e := range c.Env {
		env[e.Name] = e.Value
	}
	var diskBytes int64 = DefaultCacheDiskBytes
	if v, ok := env["BEX_STATIC_CACHE_DISK_BYTES"]; ok {
		if diskBytes, err = strconv.ParseInt(v, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	var mounted string
	for _, m := range c.VolumeMounts {
		if m.MountPath == env["BEX_STATIC_CACHE_DIR"] {
			mounted = m.Name
		}
	}
	var sizeLimit *resource.Quantity
	for _, v := range pod.Volumes {
		if v.Name == mounted && v.EmptyDir != nil {
			sizeLimit = v.EmptyDir.SizeLimit
		}
	}
	if env["BEX_STATIC_CACHE_DIR"] == "" || sizeLimit == nil {
		t.Fatalf("BEX_STATIC_CACHE_DIR %q is not an emptyDir with a size limit", env["BEX_STATIC_CACHE_DIR"])
	}
	if sizeLimit.Value() < diskBytes+diskHeadroom {
		t.Fatalf("the cache emptyDir's %s limit leaves less than %d MiB above the %d MiB disk budget", sizeLimit, diskHeadroom>>20, diskBytes>>20)
	}
	if limit := c.Resources.Limits.StorageEphemeral(); limit.Cmp(*sizeLimit) <= 0 {
		t.Fatalf("ephemeral-storage limit %s does not exceed the cache emptyDir's %s, which counts against it with the logs", limit, sizeLimit)
	}
	if req := c.Resources.Requests.StorageEphemeral(); req.IsZero() || req.Cmp(*sizeLimit) >= 0 {
		t.Fatalf("ephemeral-storage request %s, want a small one, so disk pressure evicts this pod before the platform's databases", req)
	}
}
