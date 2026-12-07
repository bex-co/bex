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

package v1alpha1

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestCertRetryRequestsRoundTripCooldownAndPrune(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 10, 0, 0, 500_000_000, time.UTC)
	app := &App{ObjectMeta: metav1.ObjectMeta{Name: "web"}}

	if got := CertRetryRequestsOf(app); got != nil {
		t.Fatalf("empty app = %v, want nil", got)
	}

	// First stamp writes RFC3339 (1s resolution) and normalizes host case/dot.
	stamped, err := StampCertRetryRequest(app, "App.Example.COM.", t0, []string{"app.example.com", "old.example.com"})
	if err != nil || !stamped {
		t.Fatalf("first stamp = (%v, %v), want (true, nil)", stamped, err)
	}
	wantT0 := t0.Truncate(time.Second)
	got := CertRetryRequestsOf(app)
	if !got["app.example.com"].Equal(wantT0) {
		t.Fatalf("stamped time = %v, want %v", got["app.example.com"], wantT0)
	}

	// Within 60s cooldown: no-op, annotation unchanged.
	before := app.Annotations[AnnotationCertRetryRequests]
	stamped, err = StampCertRetryRequest(app, "app.example.com", t0.Add(59*time.Second), []string{"app.example.com"})
	if err != nil || stamped {
		t.Fatalf("cooldown stamp = (%v, %v), want (false, nil)", stamped, err)
	}
	if app.Annotations[AnnotationCertRetryRequests] != before {
		t.Fatalf("annotation mutated during cooldown: %q != %q", app.Annotations[AnnotationCertRetryRequests], before)
	}

	// Clock skew backwards must also stay inside cooldown and never move backwards.
	stamped, err = StampCertRetryRequest(app, "app.example.com", t0.Add(-10*time.Second), []string{"app.example.com"})
	if err != nil || stamped {
		t.Fatalf("backwards clock stamp = (%v, %v), want (false, nil)", stamped, err)
	}

	// A different host on the same App has its own independent cooldown.
	stamped, err = StampCertRetryRequest(app, "other.example.com", t0.Add(5*time.Second), []string{"app.example.com", "other.example.com"})
	if err != nil || !stamped {
		t.Fatalf("second host stamp = (%v, %v), want (true, nil)", stamped, err)
	}
	got = CertRetryRequestsOf(app)
	if len(got) != 2 || !got["other.example.com"].Equal(wantT0.Add(5*time.Second)) {
		t.Fatalf("both hosts should be present: %v", got)
	}

	// At exactly 60s, stamp advances and stale hosts absent from activeHosts are pruned.
	t1 := t0.Add(CertRetryCooldown)
	stamped, err = StampCertRetryRequest(app, "app.example.com", t1, []string{"app.example.com"})
	if err != nil || !stamped {
		t.Fatalf("post-cooldown stamp = (%v, %v), want (true, nil)", stamped, err)
	}
	got = CertRetryRequestsOf(app)
	if len(got) != 1 || !got["app.example.com"].Equal(t1.Truncate(time.Second)) {
		t.Fatalf("after prune = %v, want only app.example.com at %v", got, t1.Truncate(time.Second))
	}
}

func TestCertRetryRequestsIgnoresMalformedEntries(t *testing.T) {
	app := &App{ObjectMeta: metav1.ObjectMeta{
		Name:        "web",
		Annotations: map[string]string{AnnotationCertRetryRequests: "{not-json"},
	}}
	if got := CertRetryRequestsOf(app); got != nil {
		t.Fatalf("malformed json = %v, want nil", got)
	}

	app.Annotations[AnnotationCertRetryRequests] = `{"good.example.com":"2026-12-07T10:00:00Z","bad.example.com":"not-a-time","":"2026-12-07T10:00:00Z"}`
	got := CertRetryRequestsOf(app)
	if len(got) != 1 || !got["good.example.com"].Equal(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("partial valid json = %v, want only good.example.com", got)
	}
	if ts := CertRetryForHosts(got, []string{"other.example.com", "GOOD.EXAMPLE.COM."}); !ts.Equal(time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("CertRetryForHosts = %v, want 2026-12-07T10:00:00Z", ts)
	}
	if ts := CertRetryForHosts(got, []string{"other.example.com"}); !ts.IsZero() {
		t.Fatalf("CertRetryForHosts miss = %v, want zero", ts)
	}
}
