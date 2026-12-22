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

// create_authz_order_test.go: GraphQL createOtelIntegration authorizes
// before judging the surface-required provider, the way REST's PUT does. That
// a caller with no access reads the refusal is api's
// TestEveryWriteRefusesACallerWithNoAccessFirst (w22/m1212); this pins that an
// authorized caller still reads the field's 400.

func callCreate(t *testing.T, svc *Service, ctx context.Context, args map[string]any) error {
	t.Helper()
	field, ok := svc.GraphQLMutation()["createOtelIntegration"]
	if !ok {
		t.Fatal("GraphQLMutation has no createOtelIntegration")
	}
	_, err := field.Resolve(graphql.ResolveParams{Args: args, Context: ctx})
	return err
}

func TestCreateStillJudgesProviderOnceAuthorized(t *testing.T) {
	svc, _, _ := newTest("pro")
	if err := callCreate(t, svc, as("admin"), map[string]any{"ownerId": testWS}); !errors.Is(err, core.ErrBadRequest) ||
		!strings.Contains(err.Error(), "provider is required") {
		t.Errorf("authorized provider-less create = %v, want 400 provider is required", err)
	}
}
