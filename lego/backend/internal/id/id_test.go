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

package id

import (
	"regexp"
	"strings"
	"testing"
)

// dns1123Label is Kubernetes' object-name / DNS-label grammar (RFC 1123): lower
// alphanumerics and hyphens, must start and end alphanumeric, ≤63 chars.
// Crucially it forbids "_" — the property that rules out Stripe-style ids.
var dns1123Label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// TestRegistryContract holds every registered Kind to the prefix contract: a
// short lowercase tag, unique across kinds. A new Kind that breaks this (mixed
// case, collision, wrong length) fails here the moment it's added.
func TestRegistryContract(t *testing.T) {
	prefixRE := regexp.MustCompile(`^[a-z][a-z0-9]{1,3}$`)
	seen := map[string]Kind{}
	for _, k := range Kinds() {
		if !prefixRE.MatchString(k.Prefix()) {
			t.Errorf("kind %q: prefix %q must be 2-4 lowercase letters or digits, starting with a letter", k.Desc(), k.Prefix())
		}
		if prev, dup := seen[k.Prefix()]; dup {
			t.Errorf("prefix %q is used by both %q and %q — prefixes must be unique", k.Prefix(), prev.Desc(), k.Desc())
		}
		seen[k.Prefix()] = k
		if k.Desc() == "" {
			t.Errorf("prefix %q: Desc must be set (used in docs/errors)", k.Prefix())
		}
	}
}

// TestNewIsWellFormedAndDNSSafe is the load-bearing guard: every kind's minted
// id must be well-formed, round-trip through KindOf, AND be a valid DNS-1123
// label. The last property is why ids use a hyphen — it machine-checks that a
// bex id can be dropped into a hostname or k8s object name unescaped.
func TestNewIsWellFormedAndDNSSafe(t *testing.T) {
	for _, k := range Kinds() {
		got := New(k)
		if !WellFormed(got) {
			t.Errorf("New(%s) = %q is not well-formed", k.Desc(), got)
		}
		if kind, ok := KindOf(got); !ok || kind.Prefix() != k.Prefix() {
			t.Errorf("KindOf(%q) = %+v, %v; want kind %s", got, kind, ok, k.Prefix())
		}
		if !dns1123Label.MatchString(got) {
			t.Errorf("New(%s) = %q is not a valid DNS-1123 label (unsafe in hostnames/k8s names)", k.Desc(), got)
		}
		if len(got) > 63 {
			t.Errorf("New(%s) = %q exceeds the 63-char DNS-label limit", k.Desc(), got)
		}
	}
}

// TestDeriveIsDeterministicAndWellFormed pins the contract the service-events
// feed rests on (w3/m7): a derived id is a pure function of its parts, is
// shaped exactly like a minted one (so it passes WellFormed/KindOf and Render's
// ^evt-[0-9a-z]{20}$ pattern), and cannot be confused across part boundaries.
func TestDeriveIsDeterministicAndWellFormed(t *testing.T) {
	for _, k := range Kinds() {
		got := Derive(k, "dep-c185th5c2rvvnhbfiltg", "started")
		if got != Derive(k, "dep-c185th5c2rvvnhbfiltg", "started") {
			t.Errorf("Derive(%s, …) is not deterministic — a client pages and dedupes on this id", k.Desc())
		}
		if !WellFormed(got) {
			t.Errorf("Derive(%s, …) = %q is not well-formed", k.Desc(), got)
		}
		if kind, ok := KindOf(got); !ok || kind.Prefix() != k.Prefix() {
			t.Errorf("KindOf(%q) = %+v, %v; want kind %s", got, kind, ok, k.Prefix())
		}
		if !dns1123Label.MatchString(got) {
			t.Errorf("Derive(%s, …) = %q is not a valid DNS-1123 label", k.Desc(), got)
		}
	}
	// Different parts, different ids — including across the part boundary, so a
	// deploy's start and end events can never collide with one another.
	a := Derive(Event, "dep-1", "started")
	b := Derive(Event, "dep-1", "ended")
	c := Derive(Event, "dep-1started")
	if a == b || a == c || b == c {
		t.Errorf("Derive collided: %q %q %q — parts must not be ambiguously joined", a, b, c)
	}
}

func TestDerivePanicsOnUnregisteredKind(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Derive(Kind{}, …) should panic on an unregistered kind")
		}
	}()
	_ = Derive(Kind{}, "x")
}

func TestDeriveServiceInstanceIsStableAndRenderShaped(t *testing.T) {
	serviceID := "srv-c185th5c2rvvnhbfiltg"
	podUID := "fd57f2ee-57a4-4dc5-98aa-fd972f098a34"
	got := DeriveServiceInstance(serviceID, podUID)
	if got != DeriveServiceInstance(serviceID, podUID) {
		t.Fatalf("DeriveServiceInstance is not deterministic: %q", got)
	}
	instanceRE := regexp.MustCompile(`^srv-[a-z0-9]{20}-[a-z0-9]{20}$`)
	if !instanceRE.MatchString(got) {
		t.Fatalf("DeriveServiceInstance = %q, want Render's compound service-instance shape", got)
	}
	if got == DeriveServiceInstance(serviceID, "another-pod-uid") {
		t.Fatalf("different Pod UIDs produced the same instance id %q", got)
	}
	if !dns1123Label.MatchString(got) {
		t.Fatalf("DeriveServiceInstance = %q is not DNS-1123 safe", got)
	}
	legacy := DeriveServiceInstance("hand-applied", podUID)
	if !strings.HasPrefix(legacy, "hand-applied-") {
		t.Fatalf("legacy service parent was not preserved: %q", legacy)
	}
}

// TestNewPanicsOnUnregisteredKind documents the compile-time closure's runtime
// backstop: the one Kind a caller can construct without the package's blessing
// is the zero Kind{} (unexported fields block any other), and New rejects it
// fail-fast rather than minting a malformed "-<xid>". (Custom-prefix Kinds can't
// even be written outside this package — that's a compile error, not a test.)
func TestNewPanicsOnUnregisteredKind(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("New(Kind{}) should panic on an unregistered kind")
		}
	}()
	_ = New(Kind{})
}

// TestUnderscoreFormIsRejected pins the ADR decision (docs/ADR020-identifiers.md): the
// Stripe-style "tea_…" form is NOT a valid bex id. If someone switches the
// separator to an underscore, New's output stops matching WellFormed and this
// test — plus TestNewIsWellFormedAndDNSSafe — fails loudly.
func TestUnderscoreFormIsRejected(t *testing.T) {
	underscore := Workspace.Prefix() + "_" + "c185th5c2rvvnhbfiltg"
	if WellFormed(underscore) {
		t.Errorf("%q must not be a well-formed id — ids use a hyphen, never an underscore", underscore)
	}
	if _, ok := KindOf(underscore); ok {
		t.Errorf("KindOf(%q) should not resolve an underscore-separated id", underscore)
	}
}

func TestWellFormedAndKindOfRejectJunk(t *testing.T) {
	bad := []string{
		"",
		"tea-",                      // no xid
		"tea-TOOSHORT",              // wrong xid shape
		"tea-c185th5c2rvvnhbfiltgX", // 21 chars / uppercase
		"TEA-c185th5c2rvvnhbfiltg",  // uppercase prefix
		"zzz-c185th5c2rvvnhbfiltg",  // well-formed shape but UNREGISTERED prefix
		"c185th5c2rvvnhbfiltg",      // no prefix
	}
	for _, s := range bad {
		if _, ok := KindOf(s); ok {
			t.Errorf("KindOf(%q) resolved a kind, want none", s)
		}
	}
	// The unregistered-but-shaped one is WellFormed (shape ok) yet not a KindOf —
	// documents the deliberate split between shape and registration.
	if !WellFormed("zzz-c185th5c2rvvnhbfiltg") {
		t.Error("a shaped id with an unregistered prefix should still be WellFormed")
	}
}

// TestIsDecodesTheXid pins the strict check Render's OIDC issuer applies to a
// workspace id (ADR116 D1, probed 2026-11-17): the shape alone is not enough,
// the 20 characters must decode as an xid, and the kind must be the one asked.
func TestIsDecodesTheXid(t *testing.T) {
	for _, s := range []string{New(Workspace), "tea-c0000000000000000000", "tea-d98210cbbpdc73dcrkvg"} {
		if !Is(Workspace, s) {
			t.Errorf("Is(Workspace, %q) = false, want true", s)
		}
	}
	for _, s := range []string{
		"tea-d0000000000000000001", // the shape, but the last character carries bits no xid has
		"tea-abc",
		"TEA-c0000000000000000000",
		New(Service), // a real id of another kind
		"",
	} {
		if Is(Workspace, s) {
			t.Errorf("Is(Workspace, %q) = true, want false", s)
		}
	}
	if !Is(Service, New(Service)) || Is(Service, "srv-d0000000000000000001") {
		t.Error("Is(Service, …) must accept a minted srv- id and refuse an undecodable one")
	}
	// Render's Terraform cron cassette id (w35/m936).
	if !Is(CronJob, New(CronJob)) || !Is(CronJob, "crn-d0ibji4funbc73fd4h30") || Is(CronJob, "crn-d0000000000000000001") || Is(CronJob, New(Service)) {
		t.Error("Is(CronJob, …) must accept minted and Render crn- ids and refuse undecodable or srv- ids")
	}
}

func TestIsServiceKind(t *testing.T) {
	if !IsServiceKind(Service) || !IsServiceKind(CronJob) {
		t.Fatal("IsServiceKind must accept both Service (srv-) and CronJob (crn-)")
	}
	for _, other := range []Kind{{}, Workspace, Postgres, KeyValue, CronRun, BuildSource, EnvGroup, Job} {
		if IsServiceKind(other) {
			t.Errorf("IsServiceKind(%q) = true, want false", other.Prefix())
		}
	}
	if !IsServiceID(New(Service)) || !IsServiceID(New(CronJob)) || !IsServiceID("crn-d0ibji4funbc73fd4h30") {
		t.Fatal("IsServiceID must accept well-formed srv- and crn- ids")
	}
	for _, bad := range []string{"", "crn-short", "srv-short", New(Postgres), New(CronRun), "nightly"} {
		if IsServiceID(bad) {
			t.Errorf("IsServiceID(%q) = true, want false", bad)
		}
	}
}

func TestIsBuildSourceID(t *testing.T) {
	bds := New(BuildSource)
	if !IsBuildSourceID(bds) {
		t.Errorf("IsBuildSourceID(%q) = false, want true", bds)
	}
	// Exactly as sent: a padded id is no id here, as it is none to KindOf.
	for _, bad := range []string{"", "bds-", "bds-api", " " + bds, bds + " ", bds + "0", New(Service), "web"} {
		if IsBuildSourceID(bad) {
			t.Errorf("IsBuildSourceID(%q) = true, want false", bad)
		}
	}
}

func TestRekindKeepsTheXidAndRoundTrips(t *testing.T) {
	dep := New(Deploy)
	bld, ok := Rekind(Build, dep)
	if !ok || !strings.HasPrefix(bld, "bld-") || bld[4:] != dep[4:] {
		t.Fatalf("Rekind(Build, %s) = %q, %v", dep, bld, ok)
	}
	if k, ok := KindOf(bld); !ok || k != Build {
		t.Errorf("KindOf(%s) = %v, %v; want Build", bld, k, ok)
	}
	if back, ok := Rekind(Deploy, bld); !ok || back != dep {
		t.Errorf("Rekind(Deploy, %s) = %q, %v; want %s", bld, back, ok, dep)
	}
	for _, bad := range []string{"", "dep-short", "zzz-c185th5c2rvvnhbfiltg", "web"} {
		if got, ok := Rekind(Build, bad); ok {
			t.Errorf("Rekind(Build, %q) = %q, want refused", bad, got)
		}
	}
}
