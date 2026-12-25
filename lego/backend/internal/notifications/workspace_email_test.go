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
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ownEmail is a store's workspace email.
type ownEmail string

func (e ownEmail) WorkspaceEmails(_ context.Context, ids []string) (map[string]string, error) {
	return map[string]string{ids[0]: string(e)}, nil
}

func (ownEmail) IsMember(_ context.Context, subject, _ string) (bool, error) {
	return subject != "outsider@example.com", nil
}

// verifying is an identity provider where every address but stranger@ is an
// account's verified one, the address standing for its subject too.
type verifying struct{ EmailLookup }

func (verifying) AddressHolder(_ context.Context, address string) (string, error) {
	if address == "stranger@example.com" {
		return "", nil
	}
	return address, nil
}

// w39/m6: a billing or usage notice reaches the workspace's own email once,
// also when an admin or the billing email has the same address, never
// before an account verified it, never to an account outside the workspace, and
// not again on the retry.
func TestABillingNoticeReachesTheWorkspaceEmailOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		own  ownEmail
		want []string
	}{
		"its own address":     {"team@example.com", []string{"alice@example.com", "finance@example.com", "team@example.com"}},
		"an admin's":          {"alice@example.com", []string{"alice@example.com", "finance@example.com"}},
		"the billing email's": {"finance@example.com", []string{"alice@example.com", "finance@example.com"}},
		"no account's":        {"stranger@example.com", []string{"alice@example.com", "finance@example.com"}},
		"a non-member's":      {"outsider@example.com", []string{"alice@example.com", "finance@example.com"}},
	} {
		t.Run(name, func(t *testing.T) {
			owners := struct {
				billingAddressOwners
				ownEmail
			}{billingAddressOwners{billingOwners: newBillingOwners("alice"), plan: store.PlanPro, address: "finance@example.com"}, tc.own}
			mailer := &fakeMailer{}
			svc := newTestService(owners, nil, mailer, verifying{fakeIdentities{"alice": "Alice@example.com"}})
			tc.want[0] = "Alice@example.com"
			notice := store.BillingNotification{WorkspaceID: "tea-a", Status: store.BillingGrace, TransitionVersion: 2}
			for range 2 {
				if err := svc.notifyBilling(t.Context(), notice, true); err != nil {
					t.Fatal(err)
				}
				if got := sentTo(mailer); !slices.Equal(got, tc.want) {
					t.Fatalf("mailed %v, want %v", got, tc.want)
				}
				notice.MailedTo = slices.Clone(*owners.mailed)
			}
			mailer.sent = nil
			if err := (FreeHoursNotifier{Service: svc}).NotifyFreeHours(t.Context(), "tea-a", "warned", 600, 750); err != nil {
				t.Fatal(err)
			}
			if got := sentTo(mailer); !slices.Equal(got, tc.want) {
				t.Fatalf("usage notice mailed %v, want %v", got, tc.want)
			}
		})
	}
}

// A failed deploy reaches the workspace's own email beside the members who
// want it, also when no member does, and never past the service's None.
func TestAFailedDeployReachesTheWorkspaceEmailOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		own    ownEmail
		wants  bool // alice wants failure email
		policy string
		want   []string
	}{
		"beside a member":     {"team@example.com", true, "", []string{"alice@example.com", "team@example.com"}},
		"no member wants it":  {"team@example.com", false, "", []string{"team@example.com"}},
		"a member's address":  {"ALICE@example.com", true, "", []string{"alice@example.com"}},
		"no account's":        {"stranger@example.com", true, "", []string{"alice@example.com"}},
		"a non-member's":      {"outsider@example.com", true, "", []string{"alice@example.com"}},
		"the service is None": {"team@example.com", true, appv1alpha1.NotificationsToSendNone, nil},
	} {
		t.Run(name, func(t *testing.T) {
			st := newFakeStore()
			st.recipients = map[string][]store.NotifyRecipient{"tea-a": {{Subject: "alice", DeployFailed: tc.wants}}}
			mailer := &fakeMailer{}
			svc := newTestService(struct {
				*fakeStore
				ownEmail
			}{st, tc.own}, nil, mailer, verifying{fakeIdentities{"alice": "alice@example.com"}})
			svc.NotifyDeploy(t.Context(), store.DeployNotification{TenantID: "tea-a", AppName: "web", Status: store.DeployBuildFailed, NotificationsToSend: tc.policy})
			got := sentTo(mailer)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("mailed %v, want %v", got, tc.want)
			}
		})
	}
}

// A crash-loop alert is queued for the workspace's own email unless a member
// it is queued for has the same address. An unreadable member may, so nothing
// is queued until the lookup answers.
func TestAnAlertIsQueuedForTheWorkspaceEmailOnce(t *testing.T) {
	for name, tc := range map[string]struct {
		own        string
		identities EmailLookup
		want       []string
		fails      bool
	}{
		"its own address":  {"team@example.com", fakeIdentities{"alice": "alice@example.com"}, []string{"alice", store.WorkspaceEmailRecipient}, false},
		"a member's":       {"alice@example.com", fakeIdentities{"alice": "Alice@example.com"}, []string{"alice"}, false},
		"alice is unread":  {"team@example.com", staticEmails{err: errors.New("down")}, nil, true},
		"no lookup at all": {"team@example.com", nil, []string{"alice", store.WorkspaceEmailRecipient}, false},
	} {
		t.Run(name, func(t *testing.T) {
			rec := &enqueueRecorder{
				own: map[string]string{"tea-a": tc.own},
				recipients: []store.AlertEmailRecipient{
					{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
					{TenantID: "tea-a", Subject: store.WorkspaceEmailRecipient, DeployFailed: true},
				},
			}
			n := CrashLoopNotifier{Store: rec, Identities: tc.identities, Window: time.Hour}
			at := time.Now()
			if err := n.NotifyCrashLoopSuspended(t.Context(), "tea-a", "srv-1", "api", at, at); (err != nil) != tc.fails {
				t.Fatalf("err = %v, want failure %v", err, tc.fails)
			}
			var got []string
			for _, item := range rec.items {
				got = append(got, item.Subject)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("queued for %v, want %v", got, tc.want)
			}
		})
	}
}
