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

package logstreams

import (
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A malformed send endpoint is a 400 on its own merits, never masked by
// the plan refusal a valid redirect meets: on Hobby (no
// FeatureLogStreamRedirect) an endpoint whose form is wrong — no port, a
// non-https scheme, credentials in the URL, a port out of range — answers
// its form refusal, while a well-formed endpoint still meets
// PLAN_FEATURE_REQUIRED. The endpoint's resolution and public-host checks
// stay behind the gate with the full check, as metricsstream keeps its URL
// check's lookup half there: an unresolvable or private-resolving host on
// Hobby meets the plan refusal first, and answers its 400 only past the
// gate (the Scale cell).
func TestInvalidSendEndpointMeetsNoPlanGate(t *testing.T) {
	planCode := func(err error) bool {
		var coded *core.CodedError
		return errors.As(err, &coded) && coded.Code == core.PlanFeatureRequiredCode
	}
	for _, tc := range []struct {
		name     string
		endpoint string
	}{
		{"no port", "logs.example.com"},
		{"http scheme", "http://logs.example.com:6514"},
		{"url credentials", "https://user@logs.example.com"},
		{"port out of range", "logs.example.com:99999"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, _ := newTest("hobby")
			_, err := svc.PutResource(as("admin"), testSrv, ResourceInput{Setting: SettingSend, Endpoint: str(tc.endpoint)})
			if !errors.Is(err, core.ErrBadRequest) || planCode(err) {
				t.Fatalf("send to %q on hobby = %v, want its endpoint 400, never the plan refusal", tc.endpoint, err)
			}
		})
	}

	for _, tc := range []struct {
		name     string
		endpoint string
	}{
		{"does not resolve", "gone.example.com:6514"},
		{"resolves private", "private.example.com:6514"},
		{"literal private", "10.1.2.3:6514"},
	} {
		t.Run(tc.name+" on hobby meets the plan gate", func(t *testing.T) {
			svc, _, _ := newTest("hobby")
			_, err := svc.PutResource(as("admin"), testSrv, ResourceInput{Setting: SettingSend, Endpoint: str(tc.endpoint)})
			if !planCode(err) {
				t.Fatalf("send to %q on hobby = %v, want %s (the lookup half stays behind the gate)", tc.endpoint, err, core.PlanFeatureRequiredCode)
			}
		})
	}

	t.Run("a valid endpoint still meets the plan gate", func(t *testing.T) {
		svc, _, _ := newTest("hobby")
		_, err := svc.PutResource(as("admin"), testSrv, ResourceInput{Setting: SettingSend, Endpoint: str("other.example.com:6514")})
		if !planCode(err) {
			t.Fatalf("valid send on hobby = %v, want %s", err, core.PlanFeatureRequiredCode)
		}
	})

	t.Run("an unresolvable endpoint past the gate answers its 400", func(t *testing.T) {
		svc, _, _ := newTest("scale")
		_, err := svc.PutResource(as("admin"), testSrv, ResourceInput{Setting: SettingSend, Endpoint: str("gone.example.com:6514")})
		if !errors.Is(err, core.ErrBadRequest) || planCode(err) {
			t.Fatalf("send to an unresolvable host on scale = %v, want its endpoint 400", err)
		}
	})
}
