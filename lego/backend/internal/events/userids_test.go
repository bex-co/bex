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

package events

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

type fakeUserIDs map[string]string

func (f fakeUserIDs) LookupOwnerIDs(_ context.Context, subjects []string) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range subjects {
		if id, ok := f[s]; ok {
			out[s] = id
		}
	}
	return out, nil
}

// w5/m277: the feed names a person by the usr- id the members list answers;
// a client that is no person and no key with a creator names nobody
// (w37/m948), never its raw id.
func TestEventUsersCarryTheirUsrID(t *testing.T) {
	svc := &Service{UserIDs: fakeUserIDs{"kratos-a": "own-00000000000000000007"}}
	events := []Event{
		{Details: Details{TriggeredByUser: "kratos-a", Trigger: &Trigger{User: &core.UserRef{ID: "kratos-a", Email: "a@example.com"}}}},
		{Details: Details{SuspendedByUser: &core.UserRef{ID: "kratos-a"}, TriggeredByUser: "client-1"}},
		{Details: Details{ResumedByUser: &core.UserRef{ID: "client-1"}}},
	}
	svc.resolveUsers(context.Background(), events)
	const want = "usr-00000000000000000007"
	coretest.AssertNoIdentityLeak(t, "events feed", events, "kratos-a", "client-1")
	if events[0].Details.TriggeredByUser != want || events[0].Details.Trigger.User.ID != want || events[0].Details.Trigger.User.Email != "a@example.com" {
		t.Errorf("trigger = %+v / %+v", events[0].Details.TriggeredByUser, events[0].Details.Trigger.User)
	}
	if events[1].Details.SuspendedByUser.ID != want || events[1].Details.TriggeredByUser != "" {
		t.Errorf("suspend = %+v, triggered %q", events[1].Details.SuspendedByUser, events[1].Details.TriggeredByUser)
	}
	if events[2].Details.ResumedByUser != nil {
		t.Errorf("a client that names no person = %+v, want nobody", events[2].Details.ResumedByUser)
	}
	// Without a user-id lookup nothing can be told apart, so nothing changes.
	unread := []Event{{Details: Details{ResumedByUser: &core.UserRef{ID: "client-1"}, TriggeredByUser: "client-1"}}}
	(&Service{}).resolveUsers(context.Background(), unread)
	if unread[0].Details.ResumedByUser == nil || unread[0].Details.ResumedByUser.ID != "client-1" || unread[0].Details.TriggeredByUser != "client-1" {
		t.Errorf("a nil lookup changed the event: %+v", unread[0].Details)
	}
}
