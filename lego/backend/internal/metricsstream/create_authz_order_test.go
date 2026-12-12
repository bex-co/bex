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

package metricsstream

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// create_authz_order_test.go pins the write-verb half of the
// authorize-before-validate contract for the metrics stream: GraphQL
// createOtelIntegration authorizes before judging the surface-required
// provider, the way REST's PUT already does (Put authorizes before
// validating). An unauthorized caller with a provider-less call reads the
// authz refusal, never the field's 400 — while an authorized caller still
// reads the field's 400, so the reorder changes nothing past authorization.

func callCreate(t *testing.T, svc *Service, ctx context.Context, args map[string]any) error {
	t.Helper()
	field, ok := svc.GraphQLMutation()["createOtelIntegration"]
	if !ok {
		t.Fatal("GraphQLMutation has no createOtelIntegration")
	}
	_, err := field.Resolve(graphql.ResolveParams{Args: args, Context: ctx})
	return err
}

func TestCreateAuthorizesBeforeJudgingProvider(t *testing.T) {
	svc, _, _ := newTest("pro")
	denied := as("member")

	// A caller the service would refuse must read that refusal instead of
	// the missing provider's 400.
	if err := callCreate(t, svc, denied, map[string]any{"ownerId": testWS}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("denied provider-less create = %v, want the authz refusal, not the field's 400", err)
	}

	// Control: the same caller with a valid body is still refused.
	if err := callCreate(t, svc, denied, map[string]any{
		"ownerId": testWS, "provider": ProviderCustom, "url": "https://otel.example.com",
	}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("denied valid create = %v, want a refusal", err)
	}

	// Control: an authorized caller still reads the field's 400 — the
	// reorder changes nothing past authorization.
	if err := callCreate(t, svc, as("admin"), map[string]any{"ownerId": testWS}); !errors.Is(err, core.ErrBadRequest) ||
		!strings.Contains(err.Error(), "provider is required") {
		t.Errorf("authorized provider-less create = %v, want 400 provider is required", err)
	}
}
