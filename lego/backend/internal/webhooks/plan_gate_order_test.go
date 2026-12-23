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

package webhooks

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// The plan gate is judged after the request validation Create owes —
// authorization, then the name, URL, event types and destination host, then
// the gate — so an invalid create on Hobby answers its own 400 naming the
// field, never masked by the WEBHOOK_PLAN_LIMIT refusal a valid create meets.
// A valid Hobby create still meets the gate exactly once, before any endpoint
// is written.
func TestInvalidCreateMeetsNoPlanGate(t *testing.T) {
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", Method: "session"})
	valid := CreateRequest{OwnerID: "tea-a", Name: "hook", URL: "https://example.com/hook", EventTypes: []string{TypeDeployStarted}, Enabled: true}

	for _, tc := range []struct {
		name string
		req  CreateRequest
		code string
	}{
		{"empty name", CreateRequest{OwnerID: "tea-a", URL: valid.URL, EventTypes: valid.EventTypes, Enabled: true}, WebhookNameInvalidCode},
		{"http url", CreateRequest{OwnerID: "tea-a", Name: valid.Name, URL: "http://example.com/hook", EventTypes: valid.EventTypes, Enabled: true}, WebhookURLInvalidCode},
		{"private host", CreateRequest{OwnerID: "tea-a", Name: valid.Name, URL: "https://private.example.com/hook", EventTypes: valid.EventTypes, Enabled: true}, WebhookURLInvalidCode},
		{"unknown event type", CreateRequest{OwnerID: "tea-a", Name: valid.Name, URL: valid.URL, EventTypes: []string{"bogus.event"}, Enabled: true}, WebhookEventFilterInvalidCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := newTestService()
			s.Workspace = coretest.Workspaces{"tea-a"}
			calls := 0
			s.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
				calls++
				return "hobby", nil
			})
			_, err := s.Create(ctx, tc.req)
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != tc.code {
				t.Fatalf("invalid create = %v, want %s, never the plan refusal", err, tc.code)
			}
			if calls != 0 {
				t.Fatalf("invalid create consulted the plan source %d times, want 0", calls)
			}
		})
	}

	t.Run("valid hobby create still meets the gate once", func(t *testing.T) {
		s, _ := newTestService()
		s.Workspace = coretest.Workspaces{"tea-a"}
		calls := 0
		s.Plans = core.WorkspacePlanFunc(func(context.Context, string) (string, error) {
			calls++
			return "hobby", nil
		})
		_, err := s.Create(ctx, valid)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != PlanLimitCode {
			t.Fatalf("valid Hobby create = %v, want %s", err, PlanLimitCode)
		}
		if calls != 1 {
			t.Fatalf("valid create consulted the plan source %d times, want 1", calls)
		}
	})
}
