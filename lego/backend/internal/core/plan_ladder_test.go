package core

import (
	"testing"
	"time"
)

// TestPlanLadderAgreement holds the plan ladder to every gate, cap, and
// retention table built on it: the ladder order is the one source, features
// open monotonically, counts and windows never shrink uphill, and Allows and
// Includes agree on every known plan (they differ only for unknown plans, by
// documented intent). The table tests pin each plan's point values; this
// matrix pins their shape, so a mistyped feature minimum (a silent fail-open
// to every plan) or a reordered table fails here. Every loop enumerates a
// complete cross product, so each claimed cell ran.
func TestPlanLadderAgreement(t *testing.T) {
	ladderIdx := func(plan string) int {
		for i, p := range planLadder {
			if p == plan {
				return i
			}
		}
		return -1
	}

	// Every feature minimum names a ladder rung: a minimum outside the ladder
	// never matches have >= Index(minimum), opening the feature on all plans.
	for feature, gate := range planFeatures {
		if ladderIdx(gate.minimum) < 0 {
			t.Errorf("feature %q minimum %q is not a ladder rung", feature, gate.minimum)
		}
	}

	// Features open monotonically uphill, and Allows agrees with Includes on
	// every known plan and feature.
	for feature := range planFeatures {
		for i, lo := range planLadder {
			if PlanAllows(lo, feature) != PlanIncludes(lo, feature) {
				t.Errorf("Allows/Includes disagree on known plan %q feature %q", lo, feature)
			}
			for _, hi := range planLadder[i+1:] {
				if PlanAllows(lo, feature) && !PlanAllows(hi, feature) {
					t.Errorf("feature %q allowed on %q but not on higher %q", feature, lo, hi)
				}
			}
		}
	}

	// Downgrade agrees with the ladder on every known pair, and never
	// touches an unknown plan.
	probes := append(append([]string{}, planLadder...), "", "future-plan")
	for _, from := range probes {
		for _, to := range probes {
			want := ladderIdx(from) >= 0 && ladderIdx(to) >= 0 && ladderIdx(to) < ladderIdx(from)
			if got := PlanDowngrade(from, to); got != want {
				t.Errorf("PlanDowngrade(%q, %q) = %v, ladder wants %v", from, to, got, want)
			}
		}
	}

	// Counts never shrink uphill.
	counts := map[string]func(string) int{
		"kept builds": func(plan string) int {
			n, _ := KeptBuilds(plan)
			return n
		},
		"webhook destinations": WebhookDestinationLimit,
		"concurrent sandboxes": ConcurrentSandboxes,
	}
	for name, fn := range counts {
		for i := 1; i < len(planLadder); i++ {
			if fn(planLadder[i]) < fn(planLadder[i-1]) {
				t.Errorf("%s shrink %q -> %q: %d -> %d", name,
					planLadder[i-1], planLadder[i], fn(planLadder[i-1]), fn(planLadder[i]))
			}
		}
	}
	// Custom domains: numeric caps never shrink where defined, and only the
	// top plan is unlimited.
	prev := -1
	for _, plan := range planLadder {
		n, unlimited := IncludedCustomDomains(plan)
		if unlimited {
			if plan != planLadder[len(planLadder)-1] {
				t.Errorf("IncludedCustomDomains(%q) unlimited below the top plan", plan)
			}
			continue
		}
		if n < prev {
			t.Errorf("IncludedCustomDomains shrinks to %d on %q", n, plan)
		}
		prev = n
	}

	// Retention windows never shrink uphill.
	for name, fn := range map[string]func(string) time.Duration{
		"logs": LogRetention, "metrics": MetricsRetention, "pitr": PITRRetention,
	} {
		for i := 1; i < len(planLadder); i++ {
			if fn(planLadder[i]) < fn(planLadder[i-1]) {
				t.Errorf("%s window shrinks %q -> %q", name, planLadder[i-1], planLadder[i])
			}
		}
	}

	// The upgrade hint lists strictly longer windows in ladder order, and
	// firstUpgrade is its head.
	for _, plan := range planLadder {
		got := logRetention.upgrades(plan)
		for i := 1; i < len(got); i++ {
			if got[i].Window <= got[i-1].Window {
				t.Errorf("log upgrades(%q) windows not strictly increasing: %v", plan, got)
			}
		}
		next, window, ok := LogRetentionUpgrade(plan)
		if len(got) == 0 {
			if ok {
				t.Errorf("LogRetentionUpgrade(%q) ok with no upgrades", plan)
			}
			continue
		}
		if !ok || next != got[0].Plan || window != got[0].Window {
			t.Errorf("LogRetentionUpgrade(%q) = (%q, %v), upgrades head is (%q, %v)",
				plan, next, window, got[0].Plan, got[0].Window)
		}
	}

	// Floor transitions: a same-plan change keeps no floor, an upgrade keeps
	// the old plan's floor, a downgrade narrows at once.
	at := time.Now()
	for _, plan := range planLadder {
		if got := logRetention.visibleFromAfterPlanChange(plan, plan, time.Time{}, at); !got.IsZero() {
			t.Errorf("same-plan %q change keeps floor %v", plan, got)
		}
	}
	if got := logRetention.visibleFromAfterPlanChange("hobby", "pro", time.Time{}, at); !got.Equal(at.Add(-7 * 24 * time.Hour)) {
		t.Errorf("hobby -> pro upgrade floor = %v, want 7-day floor %v", got, at.Add(-7*24*time.Hour))
	}
	if got := logRetention.visibleFromAfterPlanChange("pro", "hobby", time.Time{}, at); !got.IsZero() {
		t.Errorf("pro -> hobby downgrade keeps floor %v, want zero", got)
	}
}
