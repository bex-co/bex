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

package store

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w21/m394 t013 (R25-10): an unverified claim is reclaimed 48 hours after it was
// made, but only the row's own created_at counted, so deleting the claim and
// adding it again started the 48 hours over, and the victim stayed blocked at
// "first claim + 50 h". The Blueprint and service-create paths did not reclaim
// an expired claim at all.

type claimExpiryFixture struct {
	s      *PGStore
	pool   *pgxpool.Pool
	tenant string
	apps   map[string]string // label -> app id
}

func newClaimExpiryFixture(t *testing.T, labels ...string) *claimExpiryFixture {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	if err := Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `TRUNCATE tenants CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE domain_claim_history`); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(pool)
	tenant, err := s.CreateTenantWithMember(ctx, "identity-claim-expiry", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	f := &claimExpiryFixture{s: s, pool: pool, tenant: tenant.ID, apps: map[string]string{}}
	for _, label := range labels {
		f.apps[label] = f.newApp(t, label)
	}
	return f
}

func (f *claimExpiryFixture) newApp(t *testing.T, name string) string {
	t.Helper()
	app, err := f.s.CreateApp(context.Background(), App{
		TenantID: f.tenant, Name: name, Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter",
	})
	if err != nil {
		t.Fatal(err)
	}
	return app.ID
}

// age moves a host's claim back in time by d, as if it had been made earlier.
func (f *claimExpiryFixture) age(t *testing.T, host string, d time.Duration) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(),
		`UPDATE domains SET created_at = created_at - $2::interval WHERE host = $1`, host, d.String()); err != nil {
		t.Fatal(err)
	}
}

func (f *claimExpiryFixture) createdAt(t *testing.T, host string) time.Time {
	t.Helper()
	var at time.Time
	if err := f.pool.QueryRow(context.Background(), `SELECT created_at FROM domains WHERE host = $1`, host).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestAddDomainClaimDeleteReaddKeepsExpiry(t *testing.T) {
	ctx := context.Background()
	for _, remove := range []string{"DeleteDomain", "RemoveDomain", "DeleteApp"} {
		t.Run(remove, func(t *testing.T) {
			f := newClaimExpiryFixture(t, "attacker", "victim")
			host := "squat-" + remove + ".example.com"
			if _, _, err := f.s.AddDomainClaim(ctx, f.apps["attacker"], host, "", ""); err != nil {
				t.Fatal(err)
			}
			f.age(t, host, 47*time.Hour)

			readder := f.apps["attacker"]
			switch remove {
			case "DeleteDomain":
				if err := f.s.DeleteDomain(ctx, f.apps["attacker"], host); err != nil {
					t.Fatal(err)
				}
			case "RemoveDomain":
				if err := f.s.RemoveDomain(ctx, f.apps["attacker"], host); err != nil {
					t.Fatal(err)
				}
			case "DeleteApp": // the cascade deletes the row too; a new service re-adds it
				if err := f.s.DeleteApp(ctx, f.apps["attacker"]); err != nil {
					t.Fatal(err)
				}
				readder = f.newApp(t, "attacker-again")
			}
			if _, created, err := f.s.AddDomainClaim(ctx, readder, host, "", ""); err != nil || !created {
				t.Fatalf("re-add = created %v, %v", created, err)
			}
			// 47 h after the first claim the re-added row is 1 h from expiry,
			// not 48 h: three more hours and the victim reclaims the host.
			f.age(t, host, 3*time.Hour)
			if _, _, err := f.s.AddDomainClaim(ctx, f.apps["victim"], host, "", ""); err != nil {
				t.Fatalf("victim's claim 50 h after the first = %v, want it to reclaim the squatted host", err)
			}
		})
	}
}

// A legitimate owner who deletes and re-adds their own claim is not locked out,
// and the re-added claim still protects the host from other apps inside the
// window.
func TestOwnerCanDeleteAndReaddAClaimInsideTheWindow(t *testing.T) {
	ctx := context.Background()
	f := newClaimExpiryFixture(t, "owner", "other")
	const host = "typo-fix.example.com"
	first, _, err := f.s.AddDomainClaim(ctx, f.apps["owner"], host, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.DeleteDomain(ctx, f.apps["owner"], host); err != nil {
		t.Fatal(err)
	}
	again, created, err := f.s.AddDomainClaim(ctx, f.apps["owner"], host, "", "")
	if err != nil || !created {
		t.Fatalf("owner's re-add = created %v, %v", created, err)
	}
	if !again.CreatedAt.Equal(first.CreatedAt) {
		t.Fatalf("re-added claim created_at = %v, want the first claim's %v", again.CreatedAt, first.CreatedAt)
	}
	if _, _, err := f.s.AddDomainClaim(ctx, f.apps["other"], host, "", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("another app's claim inside the window = %v, want ErrConflict", err)
	}
}

// The first claim time carries over a gap of under 24 hours, while it is still
// inside its own 48; past either bound the next claim starts afresh.
func TestClaimHistoryIsBounded(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name      string
		gap       string // how long ago the delete was recorded
		firstAge  time.Duration
		wantFresh bool
	}{
		{"recent delete inherits", "1 hour", 10 * time.Hour, false},
		{"delete over 24 hours ago starts afresh", "25 hours", 10 * time.Hour, true},
		{"first claim over 48 hours ago starts afresh", "1 hour", 49 * time.Hour, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClaimExpiryFixture(t, "owner")
			const host = "bounded.example.com"
			if _, _, err := f.s.AddDomainClaim(ctx, f.apps["owner"], host, "", ""); err != nil {
				t.Fatal(err)
			}
			if err := f.s.DeleteDomain(ctx, f.apps["owner"], host); err != nil {
				t.Fatal(err)
			}
			// Age the recorded claim: it began firstAge ago and was deleted gap ago.
			if _, err := f.pool.Exec(ctx,
				`UPDATE domain_claim_history SET since = now() - $2::interval, recorded_at = now() - $3::interval WHERE host = $1`,
				host, tc.firstAge.String(), tc.gap); err != nil {
				t.Fatal(err)
			}
			if _, _, err := f.s.AddDomainClaim(ctx, f.apps["owner"], host, "", ""); err != nil {
				t.Fatal(err)
			}
			age := time.Since(f.createdAt(t, host))
			if tc.wantFresh && age > time.Minute {
				t.Fatalf("claim is %v old, want a fresh one", age)
			}
			if !tc.wantFresh && age < tc.firstAge-time.Minute {
				t.Fatalf("claim is %v old, want the first claim's %v", age, tc.firstAge)
			}
			var n int
			if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM domain_claim_history WHERE host = $1`, host).Scan(&n); err != nil || n != 0 {
				t.Fatalf("history rows after the re-add = %d, %v, want 0 (consumed)", n, err)
			}
		})
	}
}

// A verified claim is never reclaimed and leaves no history.
func TestVerifiedClaimLeavesNoHistory(t *testing.T) {
	ctx := context.Background()
	f := newClaimExpiryFixture(t, "owner")
	if err := f.s.AddDomain(ctx, f.apps["owner"], "verified.example.com", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.s.RemoveDomain(ctx, f.apps["owner"], "verified.example.com"); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM domain_claim_history`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("history rows after deleting a verified claim = %d, %v, want 0", n, err)
	}
}

// The Blueprint update path reclaimed nothing: another app's pending claim
// older than 48 hours answered ErrConflict for ever.
func TestReplaceDomainClaimsReclaimsExpiredPendingSquat(t *testing.T) {
	ctx := context.Background()
	f := newClaimExpiryFixture(t, "squatter", "victim")
	const host = "blueprint-squat.example.com"
	if _, _, err := f.s.AddDomainClaim(ctx, f.apps["squatter"], host, "", ""); err != nil {
		t.Fatal(err)
	}
	decl := []DomainDeclaration{{Host: host, Primary: true}}

	f.age(t, host, 1*time.Hour)
	if _, err := f.s.ReplaceDomainClaims(ctx, f.apps["victim"], decl); !errors.Is(err, ErrConflict) {
		t.Fatalf("victim's replace against a fresh squat = %v, want ErrConflict", err)
	}
	f.age(t, host, 48*time.Hour)
	rows, err := f.s.ReplaceDomainClaims(ctx, f.apps["victim"], decl)
	if err != nil {
		t.Fatalf("victim's replace against a 49 h-old pending squat = %v, want it to reclaim", err)
	}
	if len(rows) != 1 || rows[0].AppID != f.apps["victim"] || rows[0].ClaimState != "pending" {
		t.Fatalf("rows = %+v, want the victim's pending claim", rows)
	}
}

// A verified claim is never reclaimed by a replace, however old.
func TestReplaceDomainClaimsKeepsAVerifiedClaim(t *testing.T) {
	ctx := context.Background()
	f := newClaimExpiryFixture(t, "owner", "other")
	const host = "verified-old.example.com"
	if err := f.s.AddDomain(ctx, f.apps["owner"], host, ""); err != nil {
		t.Fatal(err)
	}
	f.age(t, host, 100*time.Hour)
	if _, err := f.s.ReplaceDomainClaims(ctx, f.apps["other"], []DomainDeclaration{{Host: host, Primary: true}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("replace against a verified claim = %v, want ErrConflict", err)
	}
}

// The service-create plan refuses a host another service claims, but not one
// whose pending claim has expired: the create's own replace reclaims it.
func TestDomainHostsClaimedIgnoresExpiredPendingClaims(t *testing.T) {
	ctx := context.Background()
	f := newClaimExpiryFixture(t, "a")
	for _, host := range []string{"fresh.example.com", "stale.example.com"} {
		if _, _, err := f.s.AddDomainClaim(ctx, f.apps["a"], host, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.s.AddDomain(ctx, f.apps["a"], "verified-stale.example.com", ""); err != nil {
		t.Fatal(err)
	}
	f.age(t, "stale.example.com", 49*time.Hour)
	f.age(t, "verified-stale.example.com", 49*time.Hour)

	got, err := f.s.DomainHostsClaimed(ctx, []string{"fresh.example.com", "stale.example.com", "verified-stale.example.com", "free.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"fresh.example.com", "verified-stale.example.com"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("claimed = %v, want %v", got, want)
	}
}

func TestDomainPartnerClaimAndPromotion(t *testing.T) {
	f := newClaimExpiryFixture(t, "first", "second")
	ctx := t.Context()
	first, second := f.apps["first"], f.apps["second"]
	for _, tc := range []struct {
		name, host, partner string
		verify, expire      bool
	}{
		{"pending apex", "pending-apex.example", "www.pending-apex.example", false, false},
		{"pending www", "www.pending-www.example", "pending-www.example", false, false},
		{"verified apex", "verified-apex.example", "www.verified-apex.example", true, false},
		{"expired www", "www.expired-www.example", "expired-www.example", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			held, _, err := f.s.AddDomainClaim(ctx, first, tc.host, "", tc.partner)
			if err != nil {
				t.Fatal(err)
			}
			if tc.verify {
				if _, promoted, err := f.s.PromoteDomainClaim(ctx, first, held.ID, time.Now(), tc.partner); err != nil || !promoted {
					t.Fatalf("verify owner = %t, %v", promoted, err)
				}
			}
			if tc.expire {
				f.age(t, tc.host, 49*time.Hour)
			}
			_, created, err := f.s.AddDomainClaim(ctx, second, tc.partner, "", tc.host)
			if tc.expire {
				if err != nil || !created {
					t.Fatalf("expired partner still reserved: created=%t err=%v", created, err)
				}
				return
			}
			if created || !errors.Is(err, ErrConflict) {
				t.Fatalf("live reservation: created=%t err=%v", created, err)
			}
			if _, err := f.s.GetDomainClaim(ctx, second, tc.partner); !errors.Is(err, ErrNotFound) {
				t.Fatalf("rejected claim left a row: %v", err)
			}
			if _, created, err := f.s.AddDomainClaim(ctx, first, tc.partner, tc.host, tc.host); err != nil || !created {
				t.Fatalf("same-App partner: created=%t err=%v", created, err)
			}
		})
	}

	t.Run("opposite pending claims race", func(t *testing.T) {
		const apex, www = "racing-partners.example", "www.racing-partners.example"
		type result struct {
			created bool
			err     error
		}
		start, results := make(chan struct{}), make(chan result, 2)
		for _, args := range [][3]string{{first, apex, www}, {second, www, apex}} {
			go func() {
				<-start
				_, created, err := f.s.AddDomainClaim(ctx, args[0], args[1], "", args[2])
				results <- result{created, err}
			}()
		}
		close(start)
		var created, conflicts int
		for range 2 {
			got := <-results
			switch {
			case got.created && got.err == nil:
				created++
			case !got.created && errors.Is(got.err, ErrConflict):
				conflicts++
			default:
				t.Errorf("unexpected claim result: %+v", got)
			}
		}
		if created != 1 || conflicts != 1 {
			t.Fatalf("race returned %d new rows and %d conflicts", created, conflicts)
		}
	})

	t.Run("legacy split verifies at most one half", func(t *testing.T) {
		const apex, www = "legacy-split.example", "www.legacy-split.example"
		// Leave the partner blank to seed the old exact-host-only state.
		left, _, err := f.s.AddDomainClaim(ctx, first, apex, "", "")
		if err != nil {
			t.Fatal(err)
		}
		right, _, err := f.s.AddDomainClaim(ctx, second, www, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, promoted, err := f.s.PromoteDomainClaim(ctx, first, left.ID, time.Now(), www); err != nil || !promoted {
			t.Fatalf("first promote = %t, %v", promoted, err)
		}
		if _, promoted, err := f.s.PromoteDomainClaim(ctx, second, right.ID, time.Now(), apex); promoted || !errors.Is(err, ErrDomainPartnerVerified) {
			t.Fatalf("second promote = %t, %v", promoted, err)
		}
		if got, err := f.s.GetDomainClaim(ctx, second, www); err != nil || got.ClaimState != "pending" {
			t.Fatalf("second claim = %q, %v, want pending", got.ClaimState, err)
		}
	})
}

// DomainHostsClaimedExcept is the Blueprint validation read: it must refuse
// exactly the declaration sets the apply's ReplaceDomainClaims would —
// another app's verified or still-pending host counts, an expired pending row
// and the service's own rows never do. Both sides run here against the real
// verbs, over one mixed fixture.
func TestDomainHostsClaimedExceptMatchesReplace(t *testing.T) {
	ctx := context.Background()
	f := newClaimExpiryFixture(t, "self", "other")
	self, other := f.apps["self"], f.apps["other"]
	hosts := map[string]string{
		"self-verified":  "except-self-verified.example.com",
		"self-pending":   "except-self-pending.example.com",
		"other-verified": "except-other-verified.example.com",
		"other-pending":  "except-other-pending.example.com",
		"other-stale":    "except-other-stale.example.com",
	}
	if err := f.s.AddDomain(ctx, self, hosts["self-verified"], ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.AddDomainClaim(ctx, self, hosts["self-pending"], "", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.s.AddDomain(ctx, other, hosts["other-verified"], ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.AddDomainClaim(ctx, other, hosts["other-pending"], "", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.AddDomainClaim(ctx, other, hosts["other-stale"], "", ""); err != nil {
		t.Fatal(err)
	}
	f.age(t, hosts["other-stale"], 49*time.Hour)

	all := []string{
		hosts["self-verified"], hosts["self-pending"],
		hosts["other-verified"], hosts["other-pending"], hosts["other-stale"],
		"except-free.example.com",
	}
	if got, err := f.s.DomainHostsClaimedExcept(ctx, all, self); err != nil {
		t.Fatal(err)
	} else if want := []string{hosts["other-pending"], hosts["other-verified"]}; !slices.Equal(got, want) {
		t.Errorf("Except(self) = %v, want %v", got, want)
	}
	if got, err := f.s.DomainHostsClaimedExcept(ctx, all, ""); err != nil {
		t.Fatal(err)
	} else if want := []string{hosts["other-pending"], hosts["other-verified"], hosts["self-pending"], hosts["self-verified"]}; !slices.Equal(got, want) {
		t.Errorf("Except(none) = %v, want %v", got, want)
	}

	// Every host Except flags, Replace refuses — and the refusal rolls the
	// whole replacement back, so a later read agrees with the earlier one.
	for _, host := range []string{hosts["other-verified"], hosts["other-pending"]} {
		if _, err := f.s.ReplaceDomainClaims(ctx, self, []DomainDeclaration{{Host: host, Primary: true}}); !errors.Is(err, ErrConflict) {
			t.Errorf("Replace(self, [%s]) = %v, want ErrConflict", host, err)
		}
	}
	if got, err := f.s.DomainHostsClaimedExcept(ctx, all, self); err != nil {
		t.Fatal(err)
	} else if want := []string{hosts["other-pending"], hosts["other-verified"]}; !slices.Equal(got, want) {
		t.Errorf("Except(self) after refused replaces = %v, want %v", got, want)
	}

	// Every host Except passes, Replace writes: the service's own rows stay,
	// the expired squat is reclaimed, and the free host is claimed.
	rows, err := f.s.ReplaceDomainClaims(ctx, self, []DomainDeclaration{
		{Host: hosts["self-verified"], Primary: true},
		{Host: hosts["self-pending"]},
		{Host: hosts["other-stale"]},
		{Host: "except-free.example.com"},
	})
	if err != nil {
		t.Fatalf("Replace(self, own + stale + free) = %v, want success", err)
	}
	owners := map[string]string{}
	for _, row := range rows {
		owners[row.Host] = row.AppID
	}
	for host, want := range map[string]string{
		hosts["self-verified"]:    self,
		hosts["self-pending"]:     self,
		hosts["other-stale"]:      self,
		"except-free.example.com": self,
	} {
		if owners[host] != want {
			t.Errorf("owner of %s = %q, want self", host, owners[host])
		}
	}
}

func TestGeneratedDomainPartnerPreservesExistingClaim(t *testing.T) {
	f := newClaimExpiryFixture(t, "owner")
	ctx := t.Context()
	appID := f.apps["owner"]
	const apex, www = "direct-partner.example", "www.direct-partner.example"
	direct, _, err := f.s.AddDomainClaim(ctx, appID, www, "", apex)
	if err != nil {
		t.Fatal(err)
	}
	direct, _, err = f.s.PromoteDomainClaim(ctx, appID, direct.ID, time.Now(), apex)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.AddDomainClaim(ctx, appID, apex, "", www); err != nil {
		t.Fatal(err)
	}
	// Exercise the store path when the first read saw no partner but an
	// explicit claim was written before the auto-pair insert.
	after, created, err := f.s.AddDomainClaim(ctx, appID, www, apex, apex)
	if err != nil || created || after.ID != direct.ID || after.RedirectForName != "" || after.ClaimState != "verified" {
		t.Fatalf("generated add changed the direct claim: %+v, created=%t, %v", after, created, err)
	}
	if err := f.s.RemoveDomain(ctx, appID, apex); err != nil {
		t.Fatal(err)
	}
	if got, err := f.s.GetDomainClaim(ctx, appID, www); err != nil || got.ID != direct.ID {
		t.Fatalf("deleting a newly added apex deleted the direct www: %+v, %v", got, err)
	}
}

func TestPendingDomainClaimsKeepTheirDueTimeAcrossBillingEnforcement(t *testing.T) {
	f := newClaimExpiryFixture(t, "held")
	ctx := t.Context()
	held, _, err := f.s.AddDomainClaim(ctx, f.apps["held"], "held.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}
	readySince := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Microsecond)
	const conflictReason = "Conflicting AAAA DNS records detected."
	if _, err := f.pool.Exec(ctx, `UPDATE domains SET verification_attempts = 8,
		last_verification_at = $2, verification_reason = $3 WHERE id = $1`, held.ID, readySince, conflictReason); err != nil {
		t.Fatal(err)
	}

	otherTenant, err := f.s.CreateTenantWithMember(ctx, "identity-other", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	otherApp, err := f.s.CreateApp(ctx, App{TenantID: otherTenant.ID, Name: "other", Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := f.s.AddDomainClaim(ctx, otherApp.ID, "other.example.com", "", "")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.s.EnsureBillingLifecycle(ctx, f.tenant); err != nil {
		t.Fatal(err)
	}
	setBillingStatus := func(status string) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `UPDATE billing_lifecycles SET status = $2 WHERE workspace_id = $1`, f.tenant, status); err != nil {
			t.Fatal(err)
		}
	}
	checkOnlyClaim := func(wantID string) Domain {
		t.Helper()
		rows, err := f.s.ListPendingDomainClaims(ctx, 2)
		if err != nil || len(rows) != 1 || rows[0].ID != wantID {
			t.Fatalf("due claims = %+v, err=%v, want only %s", rows, err, wantID)
		}
		return rows[0]
	}
	for _, status := range []string{BillingEnforcing, BillingEnforced, BillingRecovering} {
		setBillingStatus(status)
		checkOnlyClaim(other.ID)
	}
	if err := f.s.RecordDomainVerificationAttempt(ctx, other.AppID, other.ID, time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	setBillingStatus(BillingHealthy)
	got := checkOnlyClaim(held.ID)
	if got.LastVerificationAt == nil || !got.LastVerificationAt.Equal(readySince) || got.VerificationAttempts != 8 || got.VerificationReason != conflictReason {
		t.Fatalf("restored due claim = %+v, want original backoff and reason", got)
	}
}
