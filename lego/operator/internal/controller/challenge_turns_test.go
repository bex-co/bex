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
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const turnsWorkspace = "tea-0123456789abcdefghij"

var turnsStart = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// testChallenge is a Challenge for name.example over HTTP-01, created at
// created, with cert-manager's finalizer once it is being worked on.
func testChallenge(namespace, name string, created time.Time, processing bool) *unstructured.Unstructured {
	c := &unstructured.Unstructured{Object: map[string]any{
		"spec":   map[string]any{"dnsName": name + ".example", "type": "HTTP-01"},
		"status": map[string]any{"processing": processing},
	}}
	c.SetGroupVersionKind(acmeChallengeGVK)
	c.SetNamespace(namespace)
	c.SetName(name)
	c.SetUID(types.UID(namespace + "/" + name))
	c.SetCreationTimestamp(metav1.NewTime(created))
	if processing {
		c.SetFinalizers([]string{"acme.cert-manager.io/finalizer"})
	}
	return c
}

func withStatus(c *unstructured.Unstructured, field string, value any) *unstructured.Unstructured {
	c.Object["status"].(map[string]any)[field] = value
	return c
}

func turnsClient(funcs interceptor.Funcs, challenges ...*unstructured.Unstructured) client.Client {
	b := fake.NewClientBuilder().WithScheme(runtime.NewScheme()).WithInterceptorFuncs(funcs)
	for _, c := range challenges {
		b = b.WithObjects(c)
	}
	return b.Build()
}

// deletedChallenges names the challenges that were deleted: gone, or waiting
// for cert-manager's cleanup.
func deletedChallenges(t *testing.T, c client.Client, of []*unstructured.Unstructured) string {
	t.Helper()
	var deleted []string
	for _, challenge := range of {
		got := &unstructured.Unstructured{}
		got.SetGroupVersionKind(acmeChallengeGVK)
		err := c.Get(context.Background(), client.ObjectKeyFromObject(challenge), got)
		if client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		if err != nil || got.GetDeletionTimestamp() != nil {
			deleted = append(deleted, challenge.GetNamespace()+"/"+challenge.GetName())
		}
	}
	return strings.Join(deleted, " ")
}

func mustPass(t *testing.T, turns *ChallengeTurns, at time.Time) {
	t.Helper()
	if err := turns.pass(context.Background(), at); err != nil {
		t.Fatalf("pass at +%s: %v", at.Sub(turnsStart), err)
	}
}

func TestChallengeTurnsOver(t *testing.T) {
	long := turnsStart.Add(-24 * time.Hour)
	waits := testChallenge(turnsWorkspace, "waits", turnsStart, false)
	held := testChallenge(turnsWorkspace, "held", long, true)
	for _, tc := range []struct {
		name       string
		challenges []*unstructured.Unstructured
		after      time.Duration
		want       string
	}{
		{"one waits: one slot, from the older of two worked on as long",
			[]*unstructured.Unstructured{testChallenge(turnsWorkspace, "a-newer", long.Add(time.Hour), true), held, waits},
			challengeTurn, turnsWorkspace + "/held"},
		{"before the turn is over", []*unstructured.Unstructured{held, waits}, challengeTurn - time.Second, ""},
		{"none waits", []*unstructured.Unstructured{held}, challengeTurn, ""},
		{"more wait than are worked on",
			[]*unstructured.Unstructured{held, waits, testChallenge(turnsWorkspace, "waits2", turnsStart, false)},
			challengeTurn, turnsWorkspace + "/held"},
		{"platform namespaces keep their slots",
			[]*unstructured.Unstructured{testChallenge("traefik", "wildcard", long, true), testChallenge("default", "held", long, true), waits},
			challengeTurn, ""},
		{"a platform challenge waits too", []*unstructured.Unstructured{held, testChallenge("traefik", "wildcard", turnsStart, false)},
			challengeTurn, turnsWorkspace + "/held"},
		{"created seconds ago: cert-manager may have a free slot for it",
			[]*unstructured.Unstructured{held, testChallenge(turnsWorkspace, "new", turnsStart.Add(challengeTurn-5*time.Second), false)},
			challengeTurn, ""},
		{"a second challenge for a name being worked on waits for that name, not for a slot",
			[]*unstructured.Unstructured{held, func() *unstructured.Unstructured {
				twin := testChallenge(turnsWorkspace, "twin", turnsStart, false)
				twin.Object["spec"] = held.Object["spec"]
				return twin
			}()}, challengeTurn, ""},
		{"a finished challenge does not wait",
			[]*unstructured.Unstructured{held, withStatus(testChallenge(turnsWorkspace, "done", long, false), "state", "valid")},
			challengeTurn, ""},
		{"a finished challenge gives up its slot by itself",
			[]*unstructured.Unstructured{withStatus(testChallenge(turnsWorkspace, "done", long, true), "state", "valid"), waits},
			challengeTurn, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := turnsClient(interceptor.Funcs{}, tc.challenges...)
			turns := &ChallengeTurns{Client: c}
			mustPass(t, turns, turnsStart)
			if got := deletedChallenges(t, c, tc.challenges); got != "" {
				t.Fatalf("the first pass deleted %s", got)
			}
			mustPass(t, turns, turnsStart.Add(tc.after))
			if got := deletedChallenges(t, c, tc.challenges); got != tc.want {
				t.Fatalf("deleted %q, want %q", got, tc.want)
			}
		})
	}
}

// The oldest challenge may have waited longest: only its time in a slot counts.
func TestChallengeTurnsCountsTimeInTheSlot(t *testing.T) {
	first := testChallenge(turnsWorkspace, "z-first", turnsStart, true)
	older := testChallenge(turnsWorkspace, "a-older", turnsStart.Add(-24*time.Hour), false)
	waits := testChallenge(turnsWorkspace, "waits", turnsStart, false)
	c := turnsClient(interceptor.Funcs{}, first, older, waits)
	turns := &ChallengeTurns{Client: c}
	mustPass(t, turns, turnsStart)
	if err := c.Update(t.Context(), withStatus(older, "processing", true)); err != nil {
		t.Fatal(err)
	}
	mustPass(t, turns, turnsStart.Add(time.Minute))
	// Both turns are over by the next pass, and one slot is needed.
	mustPass(t, turns, turnsStart.Add(challengeTurn+time.Minute))
	if got := deletedChallenges(t, c, []*unstructured.Unstructured{first, older, waits}); got != turnsWorkspace+"/z-first" {
		t.Fatalf("deleted %q, want the one longest in its slot", got)
	}
}

// A new leader starts with no memory, so a restart costs no challenge its turn.
func TestChallengeTurnsStartOverWithANewLeader(t *testing.T) {
	challenges := []*unstructured.Unstructured{
		testChallenge(turnsWorkspace, "held", turnsStart.Add(-24*time.Hour), true),
		testChallenge(turnsWorkspace, "waits", turnsStart, false),
	}
	c := turnsClient(interceptor.Funcs{}, challenges...)
	mustPass(t, &ChallengeTurns{Client: c}, turnsStart)
	restarted := turnsStart.Add(challengeTurn)
	next := &ChallengeTurns{Client: c}
	for at := restarted; at.Before(restarted.Add(challengeTurn)); at = at.Add(challengeTurnsInterval) {
		mustPass(t, next, at)
	}
	if got := deletedChallenges(t, c, challenges); got != "" {
		t.Fatalf("a new leader deleted %s within its first %s", got, challengeTurn)
	}
	mustPass(t, next, restarted.Add(challengeTurn))
	if got := deletedChallenges(t, c, challenges); got != turnsWorkspace+"/held" {
		t.Fatalf("deleted %q after a full turn", got)
	}
}

// A deleted challenge holds its slot until cert-manager has cleaned up. The
// slot is not given twice meanwhile, and one whose cleanup is stuck does not
// count as given for good.
func TestChallengeTurnsWaitForCleanup(t *testing.T) {
	challenges := []*unstructured.Unstructured{
		testChallenge(turnsWorkspace, "a", turnsStart.Add(-2*time.Hour), true),
		testChallenge(turnsWorkspace, "b", turnsStart.Add(-time.Hour), true),
		testChallenge(turnsWorkspace, "waits", turnsStart, false),
	}
	c := turnsClient(interceptor.Funcs{}, challenges...)
	turns := &ChallengeTurns{Client: c}
	// The fake client stamps deletions with the wall clock.
	start := time.Now().Add(-challengeTurn)
	mustPass(t, turns, start)
	for _, at := range []time.Duration{0, time.Minute, challengeTurn - time.Minute} {
		mustPass(t, turns, start.Add(challengeTurn+at))
		if got := deletedChallenges(t, c, challenges); got != turnsWorkspace+"/a" {
			t.Fatalf("deleted %q %s after the first", got, at)
		}
	}
	mustPass(t, turns, start.Add(2*challengeTurn+time.Minute))
	if got := deletedChallenges(t, c, challenges); got != turnsWorkspace+"/a "+turnsWorkspace+"/b" {
		t.Fatalf("deleted %q with the first cleanup stuck for a turn", got)
	}
}

// What happens between the list and the delete.
func TestChallengeTurnsDelete(t *testing.T) {
	refusal := errors.New("the API server refuses")
	for _, tc := range []struct {
		name   string
		before func(ctx context.Context, c client.WithWatch, obj client.Object) error
		want   string
		fails  bool
	}{
		{"one delete is refused: the others go on, and it is tried again",
			func(_ context.Context, _ client.WithWatch, obj client.Object) error {
				if obj.GetName() == "a" {
					return refusal
				}
				return nil
			}, turnsWorkspace + "/b", true},
		{"the challenge has passed meanwhile: it stays",
			func(ctx context.Context, c client.WithWatch, obj client.Object) error {
				passed := withStatus(obj.DeepCopyObject().(*unstructured.Unstructured), "state", "valid")
				return c.Update(ctx, passed)
			}, "", false},
		{"cert-manager has deleted it meanwhile",
			func(ctx context.Context, c client.WithWatch, obj client.Object) error {
				gone := obj.DeepCopyObject().(*unstructured.Unstructured)
				gone.SetFinalizers(nil)
				if err := c.Update(ctx, gone); err != nil {
					return err
				}
				return c.Delete(ctx, gone)
			}, turnsWorkspace + "/a " + turnsWorkspace + "/b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			challenges := []*unstructured.Unstructured{
				testChallenge(turnsWorkspace, "a", turnsStart.Add(-2*time.Hour), true),
				testChallenge(turnsWorkspace, "b", turnsStart.Add(-time.Hour), true),
				testChallenge(turnsWorkspace, "waits", turnsStart, false),
				testChallenge(turnsWorkspace, "waits2", turnsStart, false),
			}
			tried := map[string]int{}
			c := turnsClient(interceptor.Funcs{
				Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
					tried[obj.GetName()]++
					if err := tc.before(ctx, c, obj); err != nil {
						return err
					}
					return c.Delete(ctx, obj, opts...)
				},
			}, challenges...)
			turns := &ChallengeTurns{Client: c}
			mustPass(t, turns, turnsStart)
			err := turns.pass(t.Context(), turnsStart.Add(challengeTurn))
			if errors.Is(err, refusal) != tc.fails || (err != nil) != tc.fails {
				t.Fatalf("pass: %v", err)
			}
			if got := deletedChallenges(t, c, challenges); got != tc.want {
				t.Fatalf("deleted %q, want %q", got, tc.want)
			}
			if tried["a"] != 1 || tried["b"] != 1 {
				t.Fatalf("tried %v, want each once", tried)
			}
			if tc.fails {
				_ = turns.pass(t.Context(), turnsStart.Add(challengeTurn+time.Minute))
				if tried["a"] != 2 {
					t.Fatalf("a refused delete was tried %d times in two passes", tried["a"])
				}
			}
		})
	}
}

func TestChallengeTurnsWithoutCertManager(t *testing.T) {
	missing := func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return fmt.Errorf("reading: %w", &meta.NoKindMatchError{GroupKind: acmeChallengeGVK.GroupKind()})
	}
	mustPass(t, &ChallengeTurns{Client: turnsClient(interceptor.Funcs{List: missing})}, turnsStart)

	refused := func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
		return errors.New("the API server is away")
	}
	if err := (&ChallengeTurns{Client: turnsClient(interceptor.Funcs{List: refused})}).pass(t.Context(), turnsStart); err == nil {
		t.Fatal("a failed list was taken for a cluster without cert-manager")
	}
}

// certManagerModel is cert-manager v1.20 as far as slots go: the oldest waiting
// challenge gets a free one of limit slots and keeps it until it passes, and a
// deleted challenge is made again for its Order.
type certManagerModel struct {
	limit      int
	challenges []unstructured.Unstructured
	made       int
	passes     map[string]bool
	served     map[string]time.Duration
}

func (m *certManagerModel) order(host string, now time.Time, passes bool) {
	c := testChallenge(turnsWorkspace, host, now, false)
	m.made++
	c.SetUID(types.UID(fmt.Sprint(m.made)))
	m.challenges, m.passes[host] = append(m.challenges, *c), passes
}

func (m *certManagerModel) step(now time.Time) {
	free := m.limit
	m.challenges = slices.DeleteFunc(m.challenges, func(c unstructured.Unstructured) bool {
		if processing, _, _ := unstructured.NestedBool(c.Object, "status", "processing"); !processing {
			return false
		}
		if m.passes[c.GetName()] {
			m.served[c.GetName()] = now.Sub(c.GetCreationTimestamp().Time)
			return true
		}
		free--
		return false
	})
	slices.SortStableFunc(m.challenges, func(a, b unstructured.Unstructured) int {
		return a.GetCreationTimestamp().Compare(b.GetCreationTimestamp().Time)
	})
	for i := range m.challenges {
		if processing, _, _ := unstructured.NestedBool(m.challenges[i].Object, "status", "processing"); !processing && free > 0 {
			withStatus(&m.challenges[i], "processing", true)
			free--
		}
	}
}

func (m *certManagerModel) remove(uid types.UID, now time.Time) {
	i := slices.IndexFunc(m.challenges, func(c unstructured.Unstructured) bool { return c.GetUID() == uid })
	host := m.challenges[i].GetName()
	m.challenges = slices.Delete(m.challenges, i, i+1)
	m.order(host, now, m.passes[host])
}

// Every challenge that passes is served in bounded time, whatever else is in
// progress.
func TestChallengeTurnsServeInBoundedTime(t *testing.T) {
	for _, tc := range []struct {
		others, limit int
		within        time.Duration
	}{
		{60, 60, 5 * time.Minute},
		{500, 60, 150 * time.Minute},
		{500, 200, 45 * time.Minute},
	} {
		t.Run(fmt.Sprintf("%d others at a limit of %d", tc.others, tc.limit), func(t *testing.T) {
			m := &certManagerModel{limit: tc.limit, passes: map[string]bool{}, served: map[string]time.Duration{}}
			for i := range tc.others {
				m.order(fmt.Sprintf("other%d", i), turnsStart, false)
			}
			turns := &ChallengeTurns{}
			ordered, last := 0, turnsStart.Add(12*time.Hour)
			for now := turnsStart; now.Before(last.Add(tc.within)); now = now.Add(time.Minute) {
				if minute := int(now.Sub(turnsStart).Minutes()); minute%30 == 29 && now.Before(last) {
					m.order(fmt.Sprintf("passes%d", ordered), now, true)
					ordered++
				}
				m.step(now)
				for _, c := range turns.over(m.challenges, now) {
					m.remove(c.GetUID(), now)
				}
			}
			if len(m.served) != ordered {
				t.Fatalf("%d of %d challenges that pass were served", len(m.served), ordered)
			}
			for host, waited := range m.served {
				if waited > tc.within {
					t.Errorf("%s waited %s, over %s", host, waited, tc.within)
				}
			}
		})
	}
}
