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
	"github.com/bex-co/bex/lego/backend/internal/store"
	"testing"
)

func TestServiceNotificationPolicyDecisionTable(t *testing.T) {
	cases := []struct {
		policy string
		want   bool
	}{{"default", true}, {"failure", true}, {"all", true}, {"none", false}}
	for _, tc := range cases {
		t.Run(tc.policy, func(t *testing.T) {
			st := newFakeStore()
			st.recipients["tea-a"] = []store.NotifyRecipient{{Subject: "alice", DeployFailed: true}}
			mailer := &fakeMailer{}
			svc := newTestService(st, nil, mailer, fakeIdentities{"alice": "alice@example.com"})
			svc.notifyDeploy(context.Background(), "tea-a", "web", tc.policy, deployDetails{})
			if got := len(mailer.sent) == 1; got != tc.want {
				t.Fatalf("sent=%v, want %v", got, tc.want)
			}
		})
	}
}

// TestDeployStartNeverSendsEmailAtAnyLevel pins w6/277 (Render parity):
// Render's notifications table has no deploy-started event, so no email is
// sent for a deploy that has not ended, at any workspace level, service
// override or member preference, including a legacy deploy_started=true row.
func TestDeployStartNeverSendsEmailAtAnyLevel(t *testing.T) {
	open := []string{store.DeployCreated, store.DeployQueued, store.DeployBuildInProgress, store.DeployPreDeployInProgress, store.DeployUpdateInProgress}
	for _, status := range open {
		for _, wsLevel := range []string{"none", "failure", "all"} {
			for _, svcLevel := range []string{"", "default", "none", "failure", "all"} {
				t.Run(status+"/"+wsLevel+"/"+svcLevel, func(t *testing.T) {
					st := newFakeStore()
					st.owners = map[string]store.NotificationOwnerPolicy{"tea-a": {EmailEnabled: true, NotificationsToSend: wsLevel}}
					st.recipients["tea-a"] = []store.NotifyRecipient{
						{Subject: "alice", DeployStarted: true, DeployFailed: true},
						{Subject: "bob", DeployFailed: true},
					}
					mailer := &fakeMailer{}
					svc := newTestService(st, nil, mailer, fakeIdentities{"alice": "alice@example.com", "bob": "bob@example.com"})
					svc.NotifyDeploy(context.Background(), store.DeployNotification{
						TenantID: "tea-a", AppName: "web", Status: status, NotificationsToSend: svcLevel,
					})
					if len(mailer.sent) != 0 {
						t.Fatalf("a %s deploy sent %+v, want no email", status, mailer.sent)
					}
				})
			}
		}
	}
}

// TestLegacyStartedRowReadsFalseAndNeverEmails pins the stored-marker
// question: a deploy_started=true row left by the old toggle reads false on
// every surface's view and no longer widens or narrows any email.
func TestLegacyStartedRowReadsFalseAndNeverEmails(t *testing.T) {
	got := toView(store.NotificationSettings{DeployStarted: true, DeploySucceeded: true, DeployFailed: true})
	if want := (SettingsView{DeployFailed: true}); got != want {
		t.Fatalf("toView of a legacy row = %+v, want %+v", got, want)
	}
}

// TestLiveDeployNeverSendsEmailAtAnyLevel pins w6/238 (Render parity):
// "A deploy successfully goes live" is Slack-only on Render and never emailed,
// regardless of workspace level, per-service override, legacy notifyOnFail, or
// a legacy deploy_succeeded=true row in storage.
func TestLiveDeployNeverSendsEmailAtAnyLevel(t *testing.T) {
	wsLevels := []string{"none", "failure", "all"}
	svcLevels := []string{"", "default", "none", "failure", "all"}
	notifyOnFails := []string{"", "default", "ignore", "notify"}
	for _, wsLevel := range wsLevels {
		for _, svcLevel := range svcLevels {
			for _, nof := range notifyOnFails {
				t.Run(wsLevel+"/"+svcLevel+"/"+nof, func(t *testing.T) {
					st := newFakeStore()
					st.owners = map[string]store.NotificationOwnerPolicy{
						"tea-a": {EmailEnabled: true, NotificationsToSend: wsLevel},
					}
					st.recipients["tea-a"] = []store.NotifyRecipient{
						{Subject: "alice", DeployStarted: true, DeploySucceeded: true, DeployFailed: true},
						{Subject: "bob", DeployFailed: true},
					}
					mailer := &fakeMailer{}
					svc := newTestService(st, nil, mailer, fakeIdentities{
						"alice": "alice@example.com",
						"bob":   "bob@example.com",
					})
					svc.NotifyDeploy(context.Background(), store.DeployNotification{
						TenantID:            "tea-a",
						AppName:             "web",
						Status:              store.DeployLive,
						NotificationsToSend: svcLevel,
						NotifyOnFail:        nof,
					})
					if len(mailer.sent) != 0 {
						t.Fatalf("live deploy sent %+v, want no email", mailer.sent)
					}
				})
			}
		}
	}
}

func TestFailureOnlyDefaultIsExplicit(t *testing.T) {
	if defaultSettings != (SettingsView{DeployStarted: false, DeploySucceeded: false, DeployFailed: true}) {
		t.Fatalf("defaultSettings = %+v", defaultSettings)
	}
}
