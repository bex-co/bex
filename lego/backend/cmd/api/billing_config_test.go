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

package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/billing"
)

func TestStripeBillingGateDisabledIgnoresSecondaryConfig(t *testing.T) {
	env := map[string]string{"BEX_STRIPE_EPOCH": "not-a-time"}
	secret, epoch, enabled, err := stripeBillingGate(envGetter(env), time.Now())
	if err != nil || enabled || secret != "" || !epoch.IsZero() {
		t.Fatalf("disabled gate = secret %q epoch %v enabled %v err %v", secret, epoch, enabled, err)
	}
}

func TestStripeBillingGateRejectsMalformedEnabledEpoch(t *testing.T) {
	env := map[string]string{"BEX_STRIPE_SECRET_KEY": "rk_test", "BEX_STRIPE_EPOCH": "not-a-time"}
	_, _, _, err := stripeBillingGate(envGetter(env), time.Now())
	if err == nil || !strings.Contains(err.Error(), "bad BEX_STRIPE_EPOCH") {
		t.Fatalf("malformed enabled epoch error = %v", err)
	}
}

func TestStripeBillingGateDefaultsAndParsesEpoch(t *testing.T) {
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	secret, epoch, enabled, err := stripeBillingGate(envGetter(map[string]string{"BEX_STRIPE_SECRET_KEY": "rk_test"}), now)
	if err != nil || !enabled || secret != "rk_test" || !epoch.Equal(now.Add(-billing.BackfillHorizon)) {
		t.Fatalf("default gate = secret %q epoch %v enabled %v err %v", secret, epoch, enabled, err)
	}

	want := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	_, epoch, enabled, err = stripeBillingGate(envGetter(map[string]string{
		"BEX_STRIPE_SECRET_KEY": "rk_test",
		"BEX_STRIPE_EPOCH":      "2026-07-01T00:00:00Z",
	}), now)
	if err != nil || !enabled || !epoch.Equal(want) {
		t.Fatalf("explicit gate = epoch %v enabled %v err %v", epoch, enabled, err)
	}
}

// The epoch is normalized to UTC: an operator writing local time with an
// offset must not shift the emitter floor by hours.
func TestStripeBillingGateEpochNormalizesToUTC(t *testing.T) {
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	_, epoch, enabled, err := stripeBillingGate(envGetter(map[string]string{
		"BEX_STRIPE_SECRET_KEY": "rk_test",
		"BEX_STRIPE_EPOCH":      "2026-07-01T02:00:00+02:00",
	}), now)
	want := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	if err != nil || !enabled || !epoch.Equal(want) || epoch.Location() != time.UTC {
		t.Fatalf("offset epoch = %v (loc %v) enabled %v err %v, want %v UTC", epoch, epoch.Location(), enabled, err, want)
	}
}

func TestPaymentMethodGateDisabledIsByteCompatible(t *testing.T) {
	for _, value := range []string{"", "0"} {
		mode, err := paymentMethodGate(envGetter(map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": value}))
		if err != nil || mode != paymentMethodOff {
			t.Fatalf("value %q = mode %v err %v, want off", value, mode, err)
		}
	}
}

func TestPaymentMethodGateRequiresStripe(t *testing.T) {
	for _, tc := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{name: "invalid value", env: map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": "true"}, want: "must be 1"},
		{name: "only the publishable key", env: map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": "1", "BEX_STRIPE_PUBLISHABLE_KEY": "pk_test_x"}, want: "BEX_STRIPE_SECRET_KEY"},
		{name: "missing publishable key", env: map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": "1", "BEX_STRIPE_SECRET_KEY": "rk_test"}, want: "BEX_STRIPE_PUBLISHABLE_KEY"},
		{name: "only the webhook secret", env: map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": "all", "BEX_STRIPE_WEBHOOK_SECRET": "whsec_x"}, want: "BEX_STRIPE_SECRET_KEY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mode, err := paymentMethodGate(envGetter(tc.env))
			if mode != paymentMethodOff || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("mode=%v err=%v, want error containing %q", mode, err, tc.want)
			}
		})
	}

	for value, want := range map[string]paymentMethodMode{
		"1":   paymentMethodPaidIntent,
		"all": paymentMethodAllPlans,
	} {
		mode, err := paymentMethodGate(envGetter(map[string]string{
			"BEX_REQUIRE_PAYMENT_METHOD": value,
			"BEX_STRIPE_SECRET_KEY":      "rk_test",
			"BEX_STRIPE_PUBLISHABLE_KEY": "pk_test_x",
		}))
		if err != nil || mode != want {
			t.Fatalf("fully configured %q = mode %v err %v, want %v", value, mode, err, want)
		}
	}
}

// The policy is in the manifest and the keys are in a Secret, so a cluster whose
// bex-stripe Secret is not installed yet must start, and say the gate is off.
func TestPaymentMethodGateWithoutAnyStripeKey(t *testing.T) {
	for _, value := range []string{"1", "all"} {
		cfg, warnings, err := loadFor(t, map[string]string{"BEX_REQUIRE_PAYMENT_METHOD": value})
		if err != nil || cfg.RequirePaymentMethod != paymentMethodOff {
			t.Fatalf("%q without a Stripe key: err=%v, want startup with the gate off", value, err)
		}
		if !slices.ContainsFunc(warnings, func(w string) bool {
			return strings.Contains(w, "BEX_REQUIRE_PAYMENT_METHOD="+value+" is not enforced")
		}) {
			t.Errorf("%q without a Stripe key: no warning that it is not enforced, got %v", value, warnings)
		}
	}
}

// The w7/m52 test-only dunning fence is lifted (w4/m81 t002): live and test
// modes are equally bootable dunning configurations, gated only by the opt-in
// env. A reintroduced live fence would have to fail this contract.
func TestDunningGateAcceptsBothModes(t *testing.T) {
	enabledEnv := envGetter(map[string]string{"BEX_STRIPE_DUNNING_ENABLED": "1"})
	for _, live := range []bool{false, true} {
		if !dunningGate(enabledEnv, live) {
			t.Fatalf("dunning enabled with livemode=%t = false, want true", live)
		}
		if dunningGate(envGetter(nil), live) {
			t.Fatalf("dunning default with livemode=%t = true, want false", live)
		}
	}
}

func envGetter(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

// w4/m689: no start date charges no plan fee, and a typo refuses startup.
func TestStripePlanFeeStart(t *testing.T) {
	for value, want := range map[string]time.Time{
		"":                          {},
		"2027-02-01T00:00:00Z":      time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC),
		"2027-02-01T02:00:00+02:00": time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC),
	} {
		if got, err := stripeInstant(envGetter(map[string]string{"BEX_STRIPE_PLAN_FEE_START": value}), "BEX_STRIPE_PLAN_FEE_START"); err != nil || !got.Equal(want) {
			t.Errorf("%q = %v, %v; want %v", value, got, err, want)
		}
	}
	if _, err := stripeInstant(envGetter(map[string]string{"BEX_STRIPE_PLAN_FEE_START": "2027-02-01"}), "BEX_STRIPE_PLAN_FEE_START"); err == nil || !strings.Contains(err.Error(), "bad BEX_STRIPE_PLAN_FEE_START") {
		t.Errorf("a date without a time = %v, want a refusal naming the setting", err)
	}
}
