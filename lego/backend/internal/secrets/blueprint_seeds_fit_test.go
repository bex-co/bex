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

package secrets

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w22/m1210: the Blueprint plan asks BlueprintSeedsFit whether a service's
// sync:false and generateValue variables fit its limits once merged with the
// variables it holds, so a seed SeedEnvVars would refuse after the stack's
// earlier writes is refused before the first. It seeds as SeedEnvVars does,
// answers with its refusal, which shows no value, writes nothing, and asks
// the access a value read needs.
func TestBlueprintSeedsFitAnswersAsSeedEnvVarsWould(t *testing.T) {
	store := newFakeSecretStore()
	full := map[string]string{}
	for i := range 500 {
		full["KEY_"+strconv.Itoa(i)] = "held-value-" + strconv.Itoa(i)
	}
	store.m[envPath("web")] = full
	svc := newService(store, sampleApp("web"))
	ctx := context.Background()
	fit := BlueprintSeedsFit(svc)
	// A key the service holds keeps its value, so its seed writes nothing.
	if err := fit(ctx, "web", map[string]string{"KEY_0": "declared-value"}, []string{"KEY_1"}); err != nil {
		t.Errorf("seeds of held keys = %v, want they fit", err)
	}
	err := fit(ctx, "web", map[string]string{"NEW": "declared-value"}, nil)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != EnvVarLimitCode {
		t.Fatalf("a seed past the limit = %v, want %s", err, EnvVarLimitCode)
	}
	if strings.Contains(err.Error(), "held-value") || strings.Contains(err.Error(), "declared-value") {
		t.Errorf("the refusal shows a value: %v", err)
	}
	if seeded := svc.SeedEnvVars(ctx, "web", map[string]string{"NEW": "declared-value"}, nil); seeded == nil || seeded.Error() != err.Error() {
		t.Errorf("SeedEnvVars = %v, want the plan's %v", seeded, err)
	}
	if err := fit(ctx, "web", nil, []string{"MINTED"}); err == nil {
		t.Error("a generated value past the limit fits, want the limit's refusal")
	}
	if !maps.Equal(store.m[envPath("web")], full) {
		t.Fatal("the question or the refused seed wrote the store")
	}

	ctxAs := core.WithIdentity(context.Background(), core.Identity{Subject: "c1", Method: "oauth2"})
	viewer := newService(untouchedStore{t}, sampleApp("web"))
	viewer.Authz = &fakeChecker{allow: false}
	if err := BlueprintSeedsFit(viewer)(ctxAs, "web", map[string]string{"NEW": "x"}, nil); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a caller without can_view_sensitive = %v, want ErrForbidden", err)
	}
}
