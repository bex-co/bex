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

package agentsessions

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestCreateCeilingRefusalsMeetNoAdmissionGate pins the Create ordering the
// sibling verb fixes carry (jobs.Create, apps checkPlan): parseSessionCeiling
// is a pure function of the requested maxSpendUSD and the already-resolved
// create environment (metered or not), so an invalid amount and a ceiling on
// the unmetered route refuse on their own merits (400) before — and without
// consulting — the admission gate (payment method, billing lifecycle, live
// cap) a valid create meets. A masked refusal would answer the cardless
// caller's 402 instead of the ceiling's named 400.
func TestCreateCeilingRefusalsMeetNoAdmissionGate(t *testing.T) {
	for _, tc := range []struct {
		name string
		usd  float64
		want string
	}{
		{"invalid amount", -1, SpendLimitInvalidCode},
		{"ceiling on the unmetered route", 5, SpendLimitUnavailableCode},
	} {
		t.Run(tc.name+" meets no admission gate", func(t *testing.T) {
			svc, st, _, _ := fixture()
			gate := &rejectingPaymentGate{}
			svc.Payment = gate
			input := createInput()
			input.MaxSpendUSD = ptr(tc.usd)

			_, err := svc.Create(caller("alice"), input)
			if codeOf(err) != tc.want {
				t.Fatalf("Create with maxSpendUSD %v = %v, want %s, never the payment refusal", tc.usd, err, tc.want)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("refused Create consulted the payment gate: %v", gate.calls)
			}
			if len(st.rows) != 0 {
				t.Fatalf("a refused create persisted %d rows", len(st.rows))
			}
		})
	}

	t.Run("valid create meets the admission gate once", func(t *testing.T) {
		svc, _, _, _ := fixture()
		gate := &rejectingPaymentGate{}
		svc.Payment = gate

		_, err := svc.Create(caller("alice"), createInput())
		if !errors.Is(err, core.ErrPaymentRequired) {
			t.Fatalf("valid Create against the rejecting gate = %v, want ErrPaymentRequired", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-a" {
			t.Fatalf("payment gate calls = %v, want [tea-a]", gate.calls)
		}
	})
}
