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

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// A create's plan, version or connectionPool no Postgres accepts is refused
// by its code and the values the field takes, never by the value sent: not in
// the message, nor in the params REST and GraphQL's extensions carry (ADR006,
// w22/m1214; w34-routine/424).
func TestPostgresRefusalsNeverEchoTheValue(t *testing.T) {
	marker := valueFreeMarker
	for _, tc := range []struct {
		name, code string
		err        error
	}{
		{"plan", "POSTGRES_PLAN_UNSUPPORTED", CheckDatabaseAdmission(nil, appv1alpha1.DatabaseSpec{Plan: marker})},
		{"version", "POSTGRES_VERSION_UNKNOWN", UnknownVersionError()},
		{"connectionPool", "POSTGRES_CONNECTION_POOL_UNKNOWN", func() error { _, err := resolvePooler(nil, &marker); return err }()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var coded *core.CodedError
			if !errors.Is(tc.err, core.ErrBadRequest) || !errors.As(tc.err, &coded) || coded.Code != tc.code {
				t.Fatalf("err = %v, want a 400 coded %s", tc.err, tc.code)
			}
			if got := tc.err.Error() + fmt.Sprint(coded.Extensions()); strings.Contains(got, valueFreeMarker) {
				t.Errorf("refusal %q repeats the value sent", got)
			}
		})
	}

	svc, _ := pgGQLNewService()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"plan", "version", "connectionPool"} {
		mutation := fmt.Sprintf(`mutation { createDatabase(name: "pg-marker", %s: %q, dryRun: true) { id } }`, arg, valueFreeMarker)
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: mutation})
		if len(res.Errors) == 0 {
			t.Errorf("createDatabase %s = no error, want a refusal", arg)
			continue
		}
		if got := fmt.Sprintf("%+v %v", res.Errors, res.Errors[0].Extensions); strings.Contains(got, valueFreeMarker) {
			t.Errorf("createDatabase %s = %s, repeats the value sent", arg, got)
		}
	}
}
