/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");	you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package apps

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCreateRefusalsMeetNoBillingGate pins the create() half of the invariant
// the sibling verb fixes carry: checkSpecEnv is a pure function of the
// requested spec (a malformed env name or an unrepresentable value is a 400
// no later env write would accept), so it refuses on its own merits before —
// and without consulting — the billing gate a valid create meets, exactly as
// an invalid build-source create, custom domain and datastore PATCH do.
// The duplicate-name probe and the repository check stay behind the gate:
// they are store and network lookups, not pure reads of the request.
func TestCreateRefusalsMeetNoBillingGate(t *testing.T) {
	req := func(env []appv1alpha1.EnvVar) CreateRequest {
		return CreateRequest{
			OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService,
			Image: "nginx:1", Env: env,
		}
	}

	for _, tc := range []struct {
		name string
		env  []appv1alpha1.EnvVar
	}{
		{"malformed env name", []appv1alpha1.EnvVar{{Name: "BAD KEY", Value: "x"}}},
		{"NUL env value", []appv1alpha1.EnvVar{{Name: "QA", Value: "q\x00a"}}},
	} {
		t.Run(tc.name+" meets no billing gate", func(t *testing.T) {
			svc, _, ctx := newBuildSourceService(t)
			gate := &enforcingBillingGate{enforced: "tea-a"}
			svc.Billing = gate

			_, err := svc.Create(ctx, req(tc.env))
			if !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("Create with %s under enforcement = %v, want the 400 env refusal, never the billing refusal", tc.name, err)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("refused Create consulted the billing gate: %v", gate.calls)
			}
		})
	}

	t.Run("valid create meets the billing gate once", func(t *testing.T) {
		svc, _, ctx := newBuildSourceService(t)
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate

		_, err := svc.Create(ctx, req([]appv1alpha1.EnvVar{{Name: "GOOD_KEY", Value: "x"}}))
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("valid Create under enforcement = %v, want ErrBillingEnforced", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-a" {
			t.Fatalf("billing gate calls = %v, want [tea-a]", gate.calls)
		}
	})
}
