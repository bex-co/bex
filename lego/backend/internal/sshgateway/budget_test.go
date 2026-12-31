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

package sshgateway

import (
	"math/rand/v2"
	"testing"
	"time"
)

// A loop that keeps retrying after exhausting its budget must stay refused: the
// refusals keep the key alive, so the idle sweep never hands it a fresh budget.
// Only a full idle day with no requests at all resets it.
func TestExchangeBudgetExhaustedKeyStaysExhaustedWhileRetried(t *testing.T) {
	const limit = 2
	budget := NewExchangeBudget(0, limit)
	t0 := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)

	if budget.chargeBoth("ns", "s", "acme", t0) != "" || budget.chargeBoth("ns", "s", "acme", t0) != "" {
		t.Fatal("charges within the cap were refused")
	}
	for _, at := range []time.Duration{time.Hour, 23 * time.Hour, 25 * time.Hour, 47 * time.Hour} {
		if got := budget.chargeBoth("ns", "s", "acme", t0.Add(at)); got == "" {
			t.Fatalf("exhausted key admitted a request at +%s while retries kept arriving", at)
		}
	}
	if got := budget.chargeBoth("ns", "s", "acme", t0.Add(47*time.Hour+exchangeBudgetIdleTTL+time.Second)); got != "" {
		t.Fatalf("key idle for a full day was not reset (refused %q)", got)
	}
}

func TestExchangeBudgetSweepsIdleKeys(t *testing.T) {
	budget := NewExchangeBudget(0, 1)
	t0 := time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)

	budget.chargeBoth("ns", "s", "gone", t0)
	budget.chargeBoth("ns", "s", "live", t0.Add(exchangeBudgetIdleTTL+time.Second))

	if _, ok := budget.entries["workspace|gone"]; ok || len(budget.entries) != 1 {
		t.Fatalf("entries=%v, want only the live key", budget.entries)
	}
}

// Class guard for the refusal-spends-no-token kind (#645, #722, #725, #734):
// every multi-dimension charge in the gateway goes through Charge, the one
// primitive both proxies (agentcred's admit, modelproxy's handler) charge
// through — there is no split per-dimension charge left to spend a session
// token on a workspace refusal. The model: a charge is admitted exactly
// when both counters are under their caps, counts once in each dimension
// or in neither, and names "session" first when both are exhausted.
func TestExchangeBudgetChargeRefusalSpendsNothing(t *testing.T) {
	const perSession, perWorkspace = 4, 7
	budget := NewExchangeBudget(perSession, perWorkspace)
	sessions := []struct{ id, workspace string }{
		{"s0", "w0"}, {"s1", "w0"}, {"s2", "w1"},
	}
	admittedSession := map[string]int{}
	admittedWorkspace := map[string]int{}
	var coveredAdmitted, coveredSession, coveredWorkspace int
	rng := rand.New(rand.NewPCG(1, 2))
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	target := 600
	for attempt := 0; attempt < target; attempt++ {
		s := sessions[rng.IntN(len(sessions))]
		sessionKey := "session|ns|" + s.id
		workspaceKey := "workspace|" + s.workspace
		want := ""
		switch {
		case admittedSession[s.id] >= perSession:
			want = "session"
		case admittedWorkspace[s.workspace] >= perWorkspace:
			want = "workspace"
		}
		if got := budget.chargeBoth("ns", s.id, s.workspace, now); got != want {
			t.Fatalf("attempt %d (%s/%s): refused %q, want %q (session admitted %d/%d, workspace %d/%d)",
				attempt, s.id, s.workspace, got, want,
				admittedSession[s.id], perSession, admittedWorkspace[s.workspace], perWorkspace)
		}
		if want == "" {
			admittedSession[s.id]++
			admittedWorkspace[s.workspace]++
			coveredAdmitted++
		} else if want == "session" {
			coveredSession++
		} else {
			coveredWorkspace++
		}
		if got := budget.entries[sessionKey].charged; got != admittedSession[s.id] {
			t.Fatalf("attempt %d: session %s charged %d, want the %d admitted exchanges", attempt, s.id, got, admittedSession[s.id])
		}
		if got := budget.entries[workspaceKey].charged; got != admittedWorkspace[s.workspace] {
			t.Fatalf("attempt %d: workspace %s charged %d, want the %d admitted exchanges", attempt, s.workspace, got, admittedWorkspace[s.workspace])
		}
	}
	if coveredAdmitted == 0 || coveredSession == 0 || coveredWorkspace == 0 {
		t.Fatalf("coverage admitted=%d session-refused=%d workspace-refused=%d, want every branch hit",
			coveredAdmitted, coveredSession, coveredWorkspace)
	}

	// A disabled dimension never refuses and never counts.
	for _, caps := range [][2]int{{0, 3}, {3, 0}, {0, 0}} {
		b := NewExchangeBudget(caps[0], caps[1])
		admitted := 0
		for range 10 {
			want := ""
			switch {
			case caps[0] > 0 && admitted >= caps[0]:
				want = "session"
			case caps[1] > 0 && admitted >= caps[1]:
				want = "workspace"
			}
			if got := b.chargeBoth("ns", "s", "w", now); got != want {
				t.Fatalf("caps %v: refused %q, want %q after %d admitted", caps, got, want, admitted)
			}
			if want == "" {
				admitted++
			}
		}
	}
}
