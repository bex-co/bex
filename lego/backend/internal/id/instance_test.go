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
	"fmt"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/types/renderenv"
)

func TestServiceInstanceIDIsNameDerivedAndStable(t *testing.T) {
	resource := "srv-c185th5c2rvvnhbfiltg"
	pod := "tea-ws-web-8645b77f5c-hg25t"
	got := ServiceInstanceID(resource, pod)
	if got != ServiceInstanceID(resource, pod) {
		t.Fatalf("ServiceInstanceID is not deterministic: %q", got)
	}
	if got == ServiceInstanceID(resource, "other-pod") {
		t.Fatalf("different pod names produced the same instance id %q", got)
	}
	if got == LegacyServiceInstanceID(resource, "fd57f2ee-57a4-4dc5-98aa-fd972f098a34") {
		t.Fatalf("name-derived and UID-derived ids must differ: %q", got)
	}
}

// TestServiceInstanceIDEndsInTheFiveCharacterSlug pins w4/m736: the public id
// is Render's `<service-id>-<5-character slug>`, and the slug is the first 5
// characters of the 20-character id bex issued before, so a slug a user
// copied from a log row or the metrics menu since w4/m733 is the id itself.
func TestServiceInstanceIDEndsInTheFiveCharacterSlug(t *testing.T) {
	resource := "srv-c185th5c2rvvnhbfiltg"
	pod := "tea-ws-web-8645b77f5c-hg25t"
	got := ServiceInstanceID(resource, pod)
	legacy := LegacyNameInstanceID(resource, pod)
	if len(got) != len(resource)+1+InstanceSlugLen || len(legacy) != len(resource)+1+xidLen {
		t.Fatalf("id %q (want a 5-character suffix), legacy %q (want 20)", got, legacy)
	}
	if !strings.HasPrefix(legacy, got) {
		t.Fatalf("id %q is not the first 5 characters of the legacy id %q", got, legacy)
	}
}

// collidingPods returns n pod names of one shape whose 5-character ids under
// resource are all the same, found by search as a ReplicaSet's names would be.
func collidingPods(t *testing.T, resource string, n int) []string {
	t.Helper()
	bySlug := map[string][]string{}
	for i := 0; i < 1<<22; i++ {
		name := fmt.Sprintf("web-rs-%07d", i)
		slug := ServiceInstanceID(resource, name)
		bySlug[slug] = append(bySlug[slug], name)
		if len(bySlug[slug]) == n {
			return bySlug[slug]
		}
	}
	t.Fatalf("no %d pod names share a slug", n)
	return nil
}

// TestServiceInstanceIDsLengthensOnlyTheIDsThatCollide pins the set rule:
// within one answer each pod gets the shortest prefix of its 20-character
// hash, 5 characters or more, that no other pod shares. Pods that collide at
// 5 are lengthened until they differ; every other pod keeps 5; the result
// depends only on the set.
func TestServiceInstanceIDsLengthensOnlyTheIDsThatCollide(t *testing.T) {
	resource := "srv-c185th5c2rvvnhbfiltg"
	pair := collidingPods(t, resource, 2)
	a, b, lone := pair[0], pair[1], "web-rs-lone"
	if ServiceInstanceID(resource, lone) == ServiceInstanceID(resource, a) {
		t.Fatal("precondition: the lone pod must not share the pair's slug")
	}
	got := ServiceInstanceIDs(resource, []string{lone, a, b, a, ""})
	if len(got) != 3 {
		t.Fatalf("ServiceInstanceIDs = %v, want one id per distinct named pod", got)
	}
	if got[lone] != ServiceInstanceID(resource, lone) {
		t.Errorf("lone pod: %q, want the 5-character %q", got[lone], ServiceInstanceID(resource, lone))
	}
	ha, hb := LegacyNameInstanceID(resource, a), LegacyNameInstanceID(resource, b)
	shared := commonPrefixLen(ha, hb)
	for name, legacy := range map[string]string{a: ha, b: hb} {
		id := got[name]
		if len(id) != shared+1 || !strings.HasPrefix(legacy, id) {
			t.Errorf("pod %s: %q, want the %d-character prefix of %q", name, id, shared+1, legacy)
		}
	}
	if got[a] == got[b] {
		t.Fatalf("colliding pods share %q", got[a])
	}
	// Order and duplicates do not change the answer, and a pod alone in its
	// set gets 5 characters even when it collides with a pod elsewhere.
	if again := ServiceInstanceIDs(resource, []string{b, a, lone}); again[a] != got[a] || again[b] != got[b] || again[lone] != got[lone] {
		t.Errorf("reordered set = %v, want %v", again, got)
	}
	if alone := ServiceInstanceIDs(resource, []string{a}); alone[a] != ServiceInstanceID(resource, a) {
		t.Errorf("pod alone = %q, want %q", alone[a], ServiceInstanceID(resource, a))
	}
	if empty := ServiceInstanceIDs(resource, nil); len(empty) != 0 {
		t.Errorf("empty set = %v", empty)
	}
}

func TestMatchServiceInstanceAcceptsEveryIssuedForm(t *testing.T) {
	resource := "srv-c185th5c2rvvnhbfiltg"
	pod := "web-rs-pod01"
	uid := "fd57f2ee-57a4-4dc5-98aa-fd972f098a34"
	legacy := LegacyNameInstanceID(resource, pod)
	suffix := legacy[len(resource)+1:]
	other := "srv-d5t5d4v8g3c73f5m9peg"

	cases := []struct {
		name      string
		candidate string
		want      bool
	}{
		{"the 5-character id", ServiceInstanceID(resource, pod), true},
		{"a lengthened id", resource + "-" + suffix[:7], true},
		{"a 19-character slug", resource + "-" + suffix[:xidLen-1], true},
		{"the 20-character legacy id", legacy, true},
		{"legacy uid", LegacyServiceInstanceID(resource, uid), true},
		{"raw name", pod, true},
		{"4 characters name nothing", resource + "-" + suffix[:InstanceSlugLen-1], false},
		{"21 characters name nothing", legacy + "0", false},
		{"another pod's id", ServiceInstanceID(resource, "other"), false},
		{"another instance's prefix", resource + "-" + flipFirst(suffix)[:InstanceSlugLen], false},
		{"another service's id", other + "-" + suffix[:InstanceSlugLen], false},
		{"uppercase is outside the alphabet", resource + "-" + strings.ToUpper(suffix[:InstanceSlugLen]), false},
		{"w-z is outside the alphabet", resource + "-wxyzw", false},
		{"the bare service id", resource, false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		if got := MatchServiceInstance(tc.candidate, resource, pod, uid); got != tc.want {
			t.Errorf("%s: MatchServiceInstance(%q) = %v, want %v", tc.name, tc.candidate, got, tc.want)
		}
	}
}

// flipFirst returns s with its first character replaced by another one of the
// base32-hex alphabet.
func flipFirst(s string) string {
	if s[0] == '0' {
		return "1" + s[1:]
	}
	return "0" + s[1:]
}

func TestResolveInstanceSelectorUniqueAndAmbiguous(t *testing.T) {
	resource := "srv-c185th5c2rvvnhbfiltg"
	a := InstanceCandidate{Name: "pod-a", UID: "uid-a"}
	b := InstanceCandidate{Name: "pod-b", UID: "uid-b"}
	dupUID := InstanceCandidate{Name: "pod-c", UID: "uid-a"}

	name, ok := ResolveInstanceSelector(ServiceInstanceID(resource, a.Name), resource, []InstanceCandidate{a, b})
	if !ok || name != a.Name {
		t.Fatalf("canonical resolve = %q, %v", name, ok)
	}
	name, ok = ResolveInstanceSelector(a.Name, resource, []InstanceCandidate{a, b})
	if !ok || name != a.Name {
		t.Fatalf("raw-name resolve = %q, %v", name, ok)
	}
	if _, ok := ResolveInstanceSelector(LegacyServiceInstanceID(resource, a.UID), resource, []InstanceCandidate{a, dupUID}); ok {
		t.Fatal("ambiguous legacy UID selector must not resolve")
	}
	if _, ok := ResolveInstanceSelector(ServiceInstanceID(resource, "missing"), resource, []InstanceCandidate{a, b}); ok {
		t.Fatal("foreign selector must not resolve")
	}
}

// TestResolveInstanceSelectorEveryFormOverCollidingPods pins definition-of-done
// points 2 and 3 at the resolver every surface shares: two pods whose
// 5-character ids collide each resolve by their lengthened id, their
// 20-character legacy id, their UID id and their raw name, while the shared
// 5-character form resolves to neither.
func TestResolveInstanceSelectorEveryFormOverCollidingPods(t *testing.T) {
	resource := "srv-c185th5c2rvvnhbfiltg"
	pair := collidingPods(t, resource, 2)
	cands := []InstanceCandidate{{Name: pair[0], UID: "uid-0"}, {Name: pair[1], UID: "uid-1"}, {Name: "web-rs-lone"}}
	names := []string{pair[0], pair[1], "web-rs-lone"}
	listed := ServiceInstanceIDs(resource, names)
	for _, c := range cands[:2] {
		for form, sel := range map[string]string{
			"listed id":   listed[c.Name],
			"legacy name": LegacyNameInstanceID(resource, c.Name),
			"legacy uid":  LegacyServiceInstanceID(resource, c.UID),
			"raw name":    c.Name,
		} {
			if got, ok := ResolveInstanceSelector(sel, resource, cands); !ok || got != c.Name {
				t.Errorf("%s %q = %q, %v; want %s", form, sel, got, ok, c.Name)
			}
		}
	}
	if got, ok := ResolveInstanceSelector(ServiceInstanceID(resource, pair[0]), resource, cands); ok {
		t.Errorf("the shared 5-character id resolved to %q", got)
	}
	if got, ok := ResolveInstanceSelector(listed["web-rs-lone"], resource, cands); !ok || got != "web-rs-lone" {
		t.Errorf("the lone pod's 5-character id = %q, %v", got, ok)
	}
}

func TestResolveInstanceSelectorsDropsUnresolved(t *testing.T) {
	resource := "dpg-c185th5c2rvvnhbfiltg"
	cands := []InstanceCandidate{{Name: "pg-1"}, {Name: "pg-2"}}
	got := ResolveInstanceSelectors(
		[]string{ServiceInstanceID(resource, "pg-1"), "pg-2", "foreign", ServiceInstanceID(resource, "pg-1")},
		resource,
		cands,
	)
	if len(got) != 2 || got[0] != "pg-1" || got[1] != "pg-2" {
		t.Fatalf("ResolveInstanceSelectors = %#v", got)
	}
	if got := ResolveInstanceSelectors([]string{"nobody"}, resource, cands); len(got) != 0 {
		t.Fatalf("all-unresolved = %#v, want empty", got)
	}
}

// TestServiceInstanceIDMatchesTheInPodDerivation pins the operator-stamped
// RENDER_INSTANCE_ID (lego/types/renderenv) to the id every API surface
// reports for the same pod (w4/386).
func TestServiceInstanceIDMatchesTheInPodDerivation(t *testing.T) {
	for _, pod := range []string{
		"tea-daif693dqjvc73e7as3g-qa-20261021-e2v5-env-5ff6c9466c-l4hnb",
		"web-7d4b9c-abcde",
		"predeploy-tea-x-qa-20261031-9d3-093ac3bvvcs9",
		"",
	} {
		if got, want := renderenv.PublicInstanceID("srv-dbcad3603oos73cqipm0", pod), ServiceInstanceID("srv-dbcad3603oos73cqipm0", pod); got != want {
			t.Errorf("pod %q: renderenv %q, id %q", pod, got, want)
		}
	}
}
