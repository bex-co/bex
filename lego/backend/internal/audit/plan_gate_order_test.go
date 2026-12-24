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

package audit

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render's audit log list answers a Hobby workspace's plan refusal whatever
// its direction says, `sideways` and `FORWARD` included (read 2026-12-24 on
// the reference account, w6/364): the direction is no argument the list
// refuses, so it never answers before the gate. Authorization still does.
func TestAnyDirectionMeetsThePlanGate(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})

	fs := &fakeStore{}
	calls := 0
	base := &core.Base{Authz: fakeAllowChecker{}, Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
		calls++
		return "hobby", nil
	})}
	svc := &Service{Base: base, Store: fs}

	for i, direction := range []string{"sideways", "FORWARD", DirectionForward, ""} {
		_, err := svc.List(ctx, "tea-owner", Filter{Direction: direction})
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode {
			t.Fatalf("List(direction=%q) on Hobby = %v, want PLAN_FEATURE_REQUIRED", direction, err)
		}
		if calls != i+1 {
			t.Fatalf("List(direction=%q) consulted the plan source %d times in all, want %d", direction, calls, i+1)
		}
		if fs.gotWorkspace != "" {
			t.Fatalf("plan-refused list consulted the store")
		}
	}
}
