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

package apps

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// An invalid build-source create is a 400 on its own merits, never masked by
// the dunning refusal: authorization (and its key grants) already ran, so the
// pure request validation — name, the git/image shape, env seeding, runtime,
// repo and docker-context rules, image URL and owner, and region — answers
// before the billing gate, as an invalid custom domain does (#488). A valid
// create still meets the gate, as pinned by
// TestCreateBuildSourceEnforcesBillingMutation (w36/m836). REST, GraphQL and
// MCP all call this verb, so the verb's order is every surface's order.
func TestInvalidBuildSourceCreateMeetsNoBillingGate(t *testing.T) {
	validGit := func() *BuildSourceGit {
		return &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "node"}
	}
	cases := []struct {
		name string
		req  CreateBuildSourceRequest
	}{
		{"missing name", CreateBuildSourceRequest{OwnerID: "tea-a", Git: validGit()}},
		{"both git and image", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Both", Git: validGit(), Image: &BuildSourceImage{ImageURL: "nginx:1"}}},
		{"neither git nor image", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "None"}},
		{"image with env vars", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1"}, EnvVars: []envVarInput{{Key: "A", Value: "1"}}}},
		{"git with an unknown runtime", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Runtime: "bogus"}}},
		{"git without a repo url", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: &BuildSourceGit{Runtime: "node"}}},
		{"git docker context on a non-docker runtime", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Runtime: "node", DockerContext: "./app"}}},
		{"git env var with both value and generateValue", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: validGit(), EnvVars: []envVarInput{{Key: "A", Value: "1", ValueSet: true, GenerateValue: true}}}},
		{"git with a malformed env name", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: validGit(), EnvVars: []envVarInput{{Key: "BAD KEY", Value: "x"}}}},
		{"git with a NUL env value", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: validGit(), EnvVars: []envVarInput{{Key: "QA", Value: "q\x00a"}}}},
		{"image without a url", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Image: &BuildSourceImage{}}},
		{"image owned by another workspace", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Image: &BuildSourceImage{OwnerID: "tea-other", ImageURL: "nginx:1"}}},
		{"unknown region", CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Bad", Git: func() *BuildSourceGit { g := validGit(); g.Region = "atlantis"; return g }()}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, ctx := newBuildSourceService(t)
			gate := &enforcingBillingGate{enforced: "tea-a"}
			svc.Billing = gate

			_, err := svc.CreateBuildSource(ctx, tc.req)
			if err == nil || !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingEnforced) {
				t.Fatalf("CreateBuildSource (%s) under enforcement = %v, want the 400 validation refusal, never the billing refusal", tc.name, err)
			}
			if len(gate.calls) != 0 {
				t.Fatalf("invalid create (%s) consulted the billing gate: %v", tc.name, gate.calls)
			}
		})
	}

	t.Run("a valid create still meets the gate", func(t *testing.T) {
		svc, _, ctx := newBuildSourceService(t)
		gate := &enforcingBillingGate{enforced: "tea-a"}
		svc.Billing = gate

		_, err := svc.CreateBuildSource(ctx, monorepoSource)
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("valid CreateBuildSource under enforcement = %v, want BILLING_ENFORCED", err)
		}
		if len(gate.calls) != 1 || gate.calls[0] != "tea-a" {
			t.Fatalf("valid create consulted the billing gate %v, want [tea-a]", gate.calls)
		}
	})
}
