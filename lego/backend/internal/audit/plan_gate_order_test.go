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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The audit-log plan gate is judged after the pure filter validation the
// list owes — authorization, then the direction, then the gate — so an
// invalid read on Hobby answers its own 400 naming the direction, never
// masked by the PLAN_FEATURE_REQUIRED refusal a valid read meets. The
// adapters already judge the time bounds before the verb; the direction
// was the one pure argument still judged behind the gate, in list().
func TestInvalidListMeetsNoPlanGate(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "admin-1", Method: "session"})

	fs := &fakeStore{}
	calls := 0
	base := &core.Base{Authz: fakeAllowChecker{}, Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
		calls++
		return "hobby", nil
	})}
	svc := &Service{Base: base, Store: fs}

	_, err := svc.List(ctx, "tea-owner", Filter{Direction: "sideways"})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("List(direction=sideways) on Hobby = %v, want the direction 400, never the plan refusal", err)
	}
	if !strings.Contains(err.Error(), "direction must be one of forward|backward") {
		t.Errorf("error %q should be REST's direction sentence", err)
	}
	if calls != 0 {
		t.Fatalf("invalid list consulted the plan source %d times, want 0", calls)
	}
	if fs.gotWorkspace != "" {
		t.Fatalf("invalid list consulted the store")
	}

	// A valid read still meets the gate exactly once.
	_, err = svc.List(ctx, "tea-owner", Filter{Direction: DirectionForward})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode {
		t.Fatalf("valid Hobby list = %v, want PLAN_FEATURE_REQUIRED", err)
	}
	if calls != 1 {
		t.Fatalf("valid list consulted the plan source %d times, want 1", calls)
	}
	if fs.gotWorkspace != "" {
		t.Fatalf("plan-refused list consulted the store")
	}
}
