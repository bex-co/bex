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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w8-routine/439: the Blueprint plan and sync ask BlueprintEnvHeld which of a
// service's declared literals its env store already holds with the same value.
// It also lists existing keys, without values. A caller who may not read the
// values is refused before the store is read, so the answer is no way to test
// guesses of a value.
func TestBlueprintEnvHeldNamesOnlyTheLiteralsTheStoreHoldsWithTheSameValue(t *testing.T) {
	store := newFakeSecretStore()
	store.m[envPath("web")] = map[string]string{"NODE_ENV": "production", "LOG_LEVEL": "debug", "OTHER": "x"}
	svc := newService(store, sampleApp("web"))
	held, names, err := BlueprintEnvHeld(svc)(context.Background(), "web", map[string]string{"NODE_ENV": "production", "LOG_LEVEL": "info", "NEW": ""})
	if err != nil || !maps.Equal(held, map[string]bool{"NODE_ENV": true}) {
		t.Fatalf("held = %v, %v; want only NODE_ENV, the one the store holds with the declared value", held, err)
	}

	if !maps.Equal(names, map[string]bool{"NODE_ENV": true, "LOG_LEVEL": true, "OTHER": true}) {
		t.Errorf("names = %v, want the keys from the same snapshot", names)
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "c1", Method: "oauth2"})
	chk := &fakeChecker{allow: false}
	viewer := &Service{Base: &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Authz: chk}, Store: untouchedStore{t}}
	if held, names, err := BlueprintEnvHeld(viewer)(ctx, "web", map[string]string{"NODE_ENV": "production"}); !errors.Is(err, core.ErrForbidden) || held != nil || names != nil {
		t.Errorf("a caller without can_view_sensitive got %v, %v; want ErrForbidden", held, err)
	}
	if chk.lastRelation != core.RelCanViewSensitive {
		t.Errorf("checked %s, want can_view_sensitive, the relation a value read needs", chk.lastRelation)
	}

	key := core.WithIdentity(context.Background(), core.Identity{Subject: "key-1", ClientID: "key-1", Method: core.MethodOAuth2})
	scoped := newService(untouchedStore{t}, sampleApp("web"))
	scoped.KeyGrants = coretest.KeyGrants{"key-1": core.KeyGrantFromEntries([]string{"services:read"})}
	if _, _, err := BlueprintEnvHeld(scoped)(key, "web", map[string]string{"NODE_ENV": "production"}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a key without services_env: read got %v, want ErrForbidden", err)
	}
}
