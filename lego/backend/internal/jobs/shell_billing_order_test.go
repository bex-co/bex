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

package jobs

import (
	"context"
	"errors"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestShellNoDeployMeetsNoBillingGate pins the ephemeral-shell half of the
// invariant jobs.Create carries: the no-successful-deploy refusal is a pure
// read of the fetched App (its ActiveRevision), so a shell start on a service
// that was never deployed refuses on that ground — before, and without
// consulting, the billing gate a deployed service meets. The deployed
// control cell proves the same verb still meets the gate exactly once.
func TestShellNoDeployMeetsNoBillingGate(t *testing.T) {
	t.Run("no successful deploy meets no billing gate", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) {
			a.Status.ActiveRevision = ""
		})
		bill := &recordingBillingGate{err: core.ErrBillingEnforced}
		pay := &recordingPaymentGate{err: core.NewPaymentRequiredError()}
		h.svc.Billing = bill
		h.svc.Payment = pay

		before := len(h.store.jobs)
		_, err := h.svc.prepareAndStartShell(context.Background(), h.app(t), jobsServiceID, "", false)
		if !errors.Is(err, errShellNoDeploy) {
			t.Fatalf("prepareAndStartShell = %v, want %v", err, errShellNoDeploy)
		}
		if len(bill.calls) != 0 || len(pay.calls) != 0 {
			t.Fatalf("no-deploy shell consulted billing/payment: bill=%v pay=%v", bill.calls, pay.calls)
		}
		if len(h.store.jobs) != before {
			t.Fatalf("no-deploy shell wrote a job row: %d -> %d", before, len(h.store.jobs))
		}
	})

	t.Run("deployed service meets the billing gate once", func(t *testing.T) {
		h := newJobsHarness(t, allowAllChecker{}, nil)
		bill := &recordingBillingGate{err: core.ErrBillingEnforced}
		h.svc.Billing = bill

		_, err := h.svc.prepareAndStartShell(context.Background(), h.app(t), jobsServiceID, "", false)
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("prepareAndStartShell = %v, want ErrBillingEnforced", err)
		}
		if len(bill.calls) != 1 || bill.calls[0] != jobsWorkspace {
			t.Fatalf("billing calls = %v, want [%s]", bill.calls, jobsWorkspace)
		}
	})
}
