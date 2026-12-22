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

import "testing"

// cgroupLimitBytes mirrors the static-server pod's memory limit in
// config/staticserver/deployment.yaml (2 GiB). Keep in sync; the deployment
// comment references this arithmetic.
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
	aggregate := int64(DefaultCacheBytes) + defaultMaxLiveBodyBytes + defaultMaxInflightBytes
	maxAggregate := cgroupLimitBytes / 2
	if aggregate > maxAggregate {
		t.Fatalf("aggregate memory budget %d MiB (cache %d + live-body %d + fetch %d) exceeds %d MiB = 50%% of the %d MiB pod limit",
			aggregate>>20, DefaultCacheBytes>>20, defaultMaxLiveBodyBytes>>20, defaultMaxInflightBytes>>20,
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
	t.Logf("aggregate budget %d MiB of %d MiB allowed (pod limit %d MiB); %d encodes lease %d MiB of %d MiB",
		aggregate>>20, maxAggregate>>20, cgroupLimitBytes>>20, defaultMaxConcurrentEncodes, encodeWorkingSet>>20, defaultMaxLiveBodyBytes>>20)
}
