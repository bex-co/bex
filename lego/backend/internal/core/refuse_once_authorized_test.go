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

package core

import (
	"context"
	"errors"
	"testing"
)

// w7/114: an argument an adapter refuses before the verb runs is answered by
// the verb's gate, and only once the gate admits the caller. A caller it
// refuses reads the refusal of access, with its denied row, and learns
// nothing about its arguments; an admitted one reads the argument's 400, and
// no allowed row says something was done.
func TestRefuseOnceAuthorizedAnswersOnlyAnAdmittedCaller(t *testing.T) {
	blank := ""
	refusal := BlankArgument(&blank, "ownerId must name a workspace")
	for name, tc := range map[string]struct {
		authz   Checker
		want    error
		outcome AuditOutcome
	}{
		"admitted": {&fakeAllowChecker{}, ErrBadRequest, ""},
		"refused":  {&fakeDenyChecker{}, ErrForbidden, AuditDenied},
	} {
		t.Run(name, func(t *testing.T) {
			sink := &fakeAuditSink{}
			b := &Base{Authz: tc.authz, Audit: sink}
			ctx := RefuseOnceAuthorized(WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"}), refusal)
			err := suspendLikeVerb(ctx, b)
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.outcome == "" {
				if sink.len() != 0 {
					t.Errorf("recorded %+v for a call refused for its arguments", sink.events)
				}
				return
			}
			if sink.len() != 1 || sink.events[0].Outcome != tc.outcome {
				t.Errorf("recorded %+v, want one %s row", sink.events, tc.outcome)
			}
		})
	}
	t.Run("nil refusal", func(t *testing.T) {
		b := &Base{Authz: &fakeAllowChecker{}, Audit: &fakeAuditSink{}}
		ctx := RefuseOnceAuthorized(WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "oauth2"}), nil)
		if err := suspendLikeVerb(ctx, b); err != nil {
			t.Fatalf("a call with no refusal = %v", err)
		}
	})
}
