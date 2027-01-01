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

package notifications

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w4/m689: the notice names the workspace, the amount, the first charge date,
// the way out and the idle month, and an organization's covers the whole org.
func TestPlanFeeEmail(t *testing.T) {
	from := time.Date(2027, 2, 11, 0, 0, 0, 0, time.UTC)
	for plan, want := range map[string][]string{
		store.PlanPro:   {"Acme", "Pro plan", "$17.50 per month.", "February 11, 2027 (UTC)", "Hobby plan before that date", "no services and no activity is not charged"},
		store.PlanScale: {"Acme", "Scale plan", "$349.30 per month for the whole organization.", "February 11, 2027 (UTC)"},
	} {
		subject, msg := planFeeEmail(store.PlanFeeNotice{WorkspaceID: "tea-a", WorkspaceName: "Acme", Plan: plan}, from, "https://dashboard.example")
		body := strings.Join(msg.Paragraphs, " ")
		for _, text := range want {
			if !strings.Contains(body, text) {
				t.Errorf("%s: %q is missing %q", plan, body, text)
			}
		}
		if !strings.HasPrefix(subject, "[bex] ") || !strings.Contains(subject, "February 11, 2027") || msg.CTA == nil || msg.CTA.URL != "https://dashboard.example/billing" {
			t.Errorf("%s: subject %q, CTA %+v", plan, subject, msg.CTA)
		}
	}
}

// The mailer reports a workspace reached only when an address took the email.
func TestPlanFeeNoticeReportsWhetherAnyoneWasReached(t *testing.T) {
	owners := billingAddressOwners{billingOwners: newBillingOwners("alice"), plan: store.PlanPro, address: "finance@example.com"}
	identities := fakeIdentities{"alice": "alice@example.com"}
	for name, tc := range map[string]struct {
		mailer  *fakeMailer
		svc     func(*fakeMailer) *Service
		reached bool
		failed  bool
		to      []string
	}{
		"delivered": {&fakeMailer{}, func(m *fakeMailer) *Service { return newTestService(owners, nil, m, identities) }, true, false,
			[]string{"alice@example.com", "finance@example.com"}},
		"relay down": {&fakeMailer{err: errors.New("relay unavailable")}, func(m *fakeMailer) *Service { return newTestService(owners, nil, m, identities) }, false, true, nil},
		"no address": {&fakeMailer{}, func(m *fakeMailer) *Service {
			return newTestService(billingAddressOwners{billingOwners: newBillingOwners("alice"), plan: store.PlanPro}, nil, m, fakeIdentities{})
		}, false, false, nil},
		"no mail relay configured": {&fakeMailer{}, func(*fakeMailer) *Service {
			svc := newTestService(owners, nil, nil, identities)
			svc.Mailer = nil
			return svc
		}, false, false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			reached, err := PlanFeeMailer{Service: tc.svc(tc.mailer)}.NotifyPlanFee(context.Background(),
				store.PlanFeeNotice{WorkspaceID: "tea-a", WorkspaceName: "Acme", Plan: store.PlanPro}, time.Now())
			if reached != tc.reached || (err != nil) != tc.failed {
				t.Errorf("reached %t, err %v; want %t, failed %t", reached, err, tc.reached, tc.failed)
			}
			if got := sentTo(tc.mailer); !slices.Equal(got, tc.to) {
				t.Errorf("mailed %v, want %v", got, tc.to)
			}
		})
	}
}
