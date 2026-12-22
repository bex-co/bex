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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

type everyRelation struct{}

func (everyRelation) Check(context.Context, string, string, string) (bool, error) { return true, nil }

// Setting and removing the metrics stream takes the export class (ADR012 §7),
// GraphQL's create before it reads the provider: the person, the bex CLI and a
// key with a recorded creator pass, a connected app and a key with no recorded
// creator do not.
func TestMetricsStreamWritesTakeTheExportClass(t *testing.T) {
	oauth := func(client string) core.Identity {
		return core.Identity{Subject: "admin", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite}
	}
	key := func(id string) core.Identity {
		return core.Identity{Subject: id, Method: core.MethodOAuth2, ClientID: id}
	}
	in := Input{Provider: str(ProviderCustom), URL: str("https://otel.example.com"), Token: str("t")}
	for _, tc := range []struct {
		name    string
		id      core.Identity
		allowed bool
	}{
		{"session", core.Identity{Subject: "admin", Method: core.MethodSession, Human: true}, true},
		{"bex CLI", oauth("bex-cli"), true},
		{"attributed key", key("key-a"), true},
		{"connected app", oauth("claude"), false},
		{"key with no creator", key("key-old"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, st, _ := newTest("pro")
			svc.Authz = everyRelation{}
			svc.KeyCreators = coretest.KeyCreators{"key-a": "admin", "key-old": ""}
			svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
			ctx := core.WithIdentity(context.Background(), tc.id)
			if tc.allowed {
				if _, err := svc.Put(ctx, testWS, in); err != nil {
					t.Fatalf("Put = %v", err)
				}
				if err := svc.Delete(ctx, testWS); err != nil {
					t.Fatalf("Delete = %v", err)
				}
				return
			}
			if _, err := svc.Put(ctx, testWS, in); !errors.Is(err, core.ErrForbidden) || len(st.rows) != 0 {
				t.Errorf("Put = %v, stored %+v, want ErrForbidden and nothing", err, st.rows)
			}
			if err := callCreate(t, svc, ctx, map[string]any{"ownerId": testWS}); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("a create with no provider = %v, want ErrForbidden before the provider's 400", err)
			}
			if _, err := svc.Put(as("admin"), testWS, in); err != nil {
				t.Fatal(err)
			}
			if err := svc.Delete(ctx, testWS); !errors.Is(err, core.ErrForbidden) || len(st.rows) != 1 {
				t.Errorf("Delete = %v, left %+v, want ErrForbidden and the stream", err, st.rows)
			}
		})
	}
}
