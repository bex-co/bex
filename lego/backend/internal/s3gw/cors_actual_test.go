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

package s3gw

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A browser reads an object with a presigned URL, so the actual response of a bucket with CORS
// rules carries the matching rule's headers (ADR112 D3); the preflight is tested beside the
// bucket calls.
func TestAPresignedReadFromABrowserOriginCarriesTheMatchingRulesHeaders(t *testing.T) {
	p := newPGRig(t)
	k := p.newKey(objectstorage.KeyPermissionReadWrite, 0)
	p.bucket("pinned", objectstorage.Oregon)
	p.bucket("wild", objectstorage.Oregon)
	rules := func(origin string) string {
		return `<CORSConfiguration><CORSRule><AllowedOrigin>` + origin + `</AllowedOrigin><AllowedMethod>GET</AllowedMethod>` +
			`<ExposeHeader>ETag</ExposeHeader><ExposeHeader>x-amz-meta-mtime</ExposeHeader></CORSRule></CORSConfiguration>`
	}
	for bucket, origin := range map[string]string{"pinned": "https://app.example", "wild": "*"} {
		body := rules(origin)
		if rec, doc := p.do(p.signed(k, "PUT", "/"+bucket+"?cors", strings.NewReader(body), func(r *http.Request) { r.ContentLength = int64(len(body)) })); rec.Code != 200 {
			t.Fatalf("PutBucketCors %s = %d %q", bucket, rec.Code, doc.Code)
		}
		p.put(k, "/"+bucket+"/o", 10)
	}
	get := func(bucket, origin string) http.Header {
		r := p.presign(k, "GET", "/"+bucket+"/o", time.Minute)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec, doc := p.do(r)
		if rec.Code != 200 {
			t.Fatalf("a presigned GET of %s from %q = %d %q", bucket, origin, rec.Code, doc.Code)
		}
		return rec.Header()
	}
	h := get("pinned", "https://app.example")
	if h.Get("Access-Control-Allow-Origin") != "https://app.example" || h.Get("Access-Control-Expose-Headers") != "ETag, x-amz-meta-mtime" || h.Get("Vary") != "Origin" {
		t.Errorf("an allowed origin got %v", h)
	}
	if h.Get("Access-Control-Allow-Credentials") != "" {
		t.Error("credentials are never allowed")
	}
	h = get("pinned", "https://evil.example")
	if h.Get("Access-Control-Allow-Origin") != "" || h.Get("Vary") != "Origin" {
		t.Errorf("an origin no rule allows got %v, want no allow-origin and Vary: Origin (the answer depends on the origin)", h)
	}
	h = get("pinned", "")
	if h.Get("Access-Control-Allow-Origin") != "" || h.Get("Vary") != "" {
		t.Errorf("a request with no Origin got %v", h)
	}
	if h := get("wild", "https://anywhere.example"); h.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("a wildcard rule answered %q, want *", h.Get("Access-Control-Allow-Origin"))
	}
	// A bucket with no rules never adds a header, whatever the origin.
	p.bucket("plain", objectstorage.Oregon)
	p.put(k, "/plain/o", 10)
	if h := get("plain", "https://app.example"); h.Get("Access-Control-Allow-Origin") != "" || h.Get("Vary") != "" {
		t.Errorf("a bucket with no CORS rules answered %v", h)
	}
}

// A preflight only reads. A system bucket nothing has used yet has no row and no rules: the
// preflight is refused and leaves no row. Whatever bucket it names, existing or not, it is no
// failure of the address.
func TestAPreflightCreatesNoBucketAndAnUnusedSystemBucketIsNoFailure(t *testing.T) {
	p := newPGRig(t)
	k := p.newKey(objectstorage.KeyPermissionRead, 0)
	preflight := func(bucket string) int {
		target := p.presign(k, "GET", "/"+bucket+"/a.txt", time.Hour).URL.RequestURI()
		return p.preflight(target, "https://app.example", "GET", "").Code
	}
	client := p.gw.clientKey(httptest.NewRequest(http.MethodOptions, "/", nil))
	for range 2 * objectstorage.MaxFailedAuthsPerMinute {
		for _, region := range objectstorage.Regions {
			if code := preflight(objectstorage.SystemBucketName(region)); code != 403 {
				t.Fatalf("a preflight of the unused %s = %d, want 403", objectstorage.SystemBucketName(region), code)
			}
		}
	}
	buckets, err := p.Svc.ListBuckets(t.Context(), p.ws)
	if err != nil || len(buckets) != 0 {
		t.Errorf("the preflights left buckets %+v (%v), want none", buckets, err)
	}
	for range 2 * objectstorage.MaxFailedAuthsPerMinute {
		preflight("render-elsewhere")
	}
	if p.gw.failures.exhausted(client) {
		t.Error("preflights that named a live key used up the address's failures")
	}
}

// corsFor allows GET from origin on the bucket called name.
func (p *pgRig) corsFor(name, origin string) {
	p.t.Helper()
	b, err := p.Svc.GetBucket(p.t.Context(), p.ws, name)
	if err != nil {
		p.t.Fatal(err)
	}
	if err := p.Svc.SetCORS(p.t.Context(), p.ws, b, []objectstorage.CORSRule{{
		Allowed: objectstorage.CORSAllowed{Origins: []string{origin}, Methods: []string{"GET"}},
	}}); err != nil {
		p.t.Fatal(err)
	}
}

// Every refused preflight leaves its address as it was, whatever bucket it named: the next
// request from there is answered the same. Each case has a gateway of its own, because a key
// whose secret is cached is answered from memory.
func TestTheAnswerAfterRefusedPreflightsDoesNotDependOnTheirBucket(t *testing.T) {
	for name, setUp := range map[string]func(p *pgRig) (bucket string){
		"a missing bucket":        func(*pgRig) string { return "site" },
		"a bucket without rules":  func(p *pgRig) string { p.bucket("site", objectstorage.Oregon); return "site" },
		"an unused system bucket": func(*pgRig) string { return objectstorage.SystemBucketName(objectstorage.Oregon) },
		"rules refusing the origin": func(p *pgRig) string {
			p.bucket("site", objectstorage.Oregon)
			p.corsFor("site", "https://other.example")
			return "site"
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPGRig(t)
			k := p.newKey(objectstorage.KeyPermissionRead, 0)
			target := p.presign(k, "GET", "/"+setUp(p)+"/a.txt", time.Hour).URL.RequestURI()
			for range objectstorage.MaxFailedAuthsPerMinute {
				if rec := p.preflight(target, "https://app.example", "GET", ""); rec.Code != 403 {
					t.Fatalf("the preflight = %d, want 403", rec.Code)
				}
			}
			rec, doc := p.do(p.signed(testKey{k.id, k.secret + "x"}, "GET", "/", nil))
			if rec.Code != 403 || doc.Code != "SignatureDoesNotMatch" {
				t.Errorf("a wrongly signed request after the preflights = %d %q, want 403 SignatureDoesNotMatch", rec.Code, doc.Code)
			}
		})
	}
}

// countedBuckets counts how often a bucket is looked up by name.
type countedBuckets struct {
	*store.PGStore
	lookups atomic.Int64
}

func (c *countedBuckets) GetObjectBucket(ctx context.Context, workspaceID, name string) (store.ObjectBucket, error) {
	c.lookups.Add(1)
	return c.PGStore.GetObjectBucket(ctx, workspaceID, name)
}

// A preflight spends its address's budget before its bucket is looked up, so the budget bounds
// the lookups. A refusal over it is the 403 every other refused preflight gets, spends nothing
// of the key's or the workspace's requests, and is counted apart from them.
func TestPreflightsAreLimitedByAddressBeforeTheBucketIsLookedUp(t *testing.T) {
	const burst = objectstorage.S3PreflightBurstPerAddress
	p := newPGRig(t)
	m, _ := newTestMetrics(t, p.rig)
	k := p.newKey(objectstorage.KeyPermissionRead, 0)
	p.bucket("site", objectstorage.Oregon)
	p.corsFor("site", "https://app.example")
	counted := &countedBuckets{PGStore: p.Own}
	p.gw.cfg.Service = objectstorage.NewService(counted, p.Stores)
	frozen := time.Now()
	p.gw.limits.now = func() time.Time { return frozen }

	target := p.presign(k, "GET", "/site/a.txt", time.Hour).URL.RequestURI()
	refused := refusal(p.preflight(target, "https://evil.example", "GET", ""))
	allowed := 0
	for range 1000 {
		switch rec := p.preflight(target, "https://app.example", "GET", ""); {
		case rec.Code == http.StatusNoContent:
			allowed++
		case rec.Code != http.StatusForbidden || refusal(rec) != refused:
			t.Fatalf("a preflight over the limit = %d %s, want the 403 of a refused origin", rec.Code, rec.Body)
		}
	}
	if allowed != burst-1 {
		t.Errorf("%d of 1,000 preflights at one instant were allowed, want the %d left of the burst", allowed, burst-1)
	}
	if got := counted.lookups.Load(); got != burst {
		t.Errorf("the preflights looked the bucket up %d times, want %d", got, burst)
	}
	for result, want := range map[string]float64{preflightAllowed: burst - 1, preflightDenied: 1, preflightLimited: 1000 - (burst - 1)} {
		if got := testutil.ToFloat64(m.preflights.WithLabelValues(result)); got != want {
			t.Errorf("preflights counted %s = %v, want %v", result, got, want)
		}
	}
	if got := testutil.CollectAndCount(m.requests); got != 0 {
		t.Errorf("the preflights left %d series in the request counter, want none", got)
	}

	// The budget is the address's alone: the key still works from there, and a preflight from
	// another address is answered.
	if rec, doc := p.do(p.signed(k, "GET", "/", nil)); rec.Code != 200 {
		t.Errorf("a signed request from the limited address = %d %q, want it served", rec.Code, doc.Code)
	}
	r := p.from(httptest.NewRequest(http.MethodOptions, "https://objects.onbex.co"+target, nil), "203.0.113.9")
	r.Header.Set("Origin", "https://app.example")
	r.Header.Set("Access-Control-Request-Method", "GET")
	if rec, _ := p.do(r); rec.Code != http.StatusNoContent {
		t.Errorf("a preflight from another address = %d, want 204", rec.Code)
	}
	// It refills by its rate.
	frozen = frozen.Add(time.Second)
	if rec := p.preflight(target, "https://app.example", "GET", ""); rec.Code != http.StatusNoContent {
		t.Errorf("a preflight a second later = %d, want 204", rec.Code)
	}
}
