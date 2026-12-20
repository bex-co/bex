/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package projects

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// The plan gates of CreateWithEnvironments — the per-project environment
// capacity, network isolation and inbound IP rules — are judged after the
// pure validation the verb can decide from the request alone (authorization
// first, then every environment's name, protectedStatus and allow-list
// syntax, then the gates), as environments.Service.CreateWithACL already
// orders them. An invalid create on Hobby therefore answers its own 400
// naming the field, never masked by the PLAN_LIMIT or
// PLAN_FEATURE_REQUIRED refusal a valid create meets.
func TestCreateWithEnvironmentsInvalidMeetsNoPlanGate(t *testing.T) {
	invalid := []struct {
		name string
		envs []EnvironmentInput
		want string
	}{
		{
			"blank third environment name over the Hobby capacity",
			[]EnvironmentInput{{Name: "a"}, {Name: "b"}, {Name: " "}},
			"/environments/2/name",
		},
		{
			"unknown protectedStatus over the Hobby capacity",
			[]EnvironmentInput{{Name: "a"}, {Name: "b", ProtectedStatus: "bogus"}, {Name: "c"}},
			"/environments/1/protectedStatus",
		},
		{
			"invalid allow list behind an isolated first environment",
			[]EnvironmentInput{
				{Name: "a", NetworkIsolationEnabled: true},
				{Name: "b", IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "not-a-cidr"}}},
			},
			"/environments/1/ipAllowList",
		},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			svc := &Service{
				Base: &core.Base{
					Authz: allowChecker{},
					Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
						calls++
						return "hobby", nil
					}),
				},
				Store: &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}},
			}
			_, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "proj", tc.envs)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("CreateWithEnvironments = %v, want the 400 naming %s, never a plan refusal", err, tc.want)
			}
			if calls != 0 {
				t.Fatalf("invalid create consulted the plan source %d times, want 0", calls)
			}
		})
	}

	// A valid create over the Hobby capacity still meets the capacity gate,
	// and a valid isolated environment still meets the isolation gate.
	calls := 0
	svc := &Service{
		Base: &core.Base{
			Authz: allowChecker{},
			Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
				calls++
				return "hobby", nil
			}),
		},
		Store: &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}},
	}
	_, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "three",
		[]EnvironmentInput{{Name: "a"}, {Name: "b"}, {Name: "c"}})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.PlanLimitCode {
		t.Fatalf("valid three-environment Hobby create = %v, want PLAN_LIMIT", err)
	}
	if calls != 1 {
		t.Fatalf("capacity-refused create consulted the plan source %d times, want 1", calls)
	}

	calls = 0
	_, err = svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "isolated",
		[]EnvironmentInput{{Name: "a", NetworkIsolationEnabled: true}})
	if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode || coded.Params["feature"] != "networkIsolation" {
		t.Fatalf("valid isolated Hobby environment = %v, want PLAN_FEATURE_REQUIRED/networkIsolation", err)
	}
}
