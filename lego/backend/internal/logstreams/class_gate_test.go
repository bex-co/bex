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
	"context"
	"errors"
	"maps"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

type everyRelation struct{}

func (everyRelation) Check(context.Context, string, string, string) (bool, error) { return true, nil }

// Every log stream write takes the export class (ADR012 §7): the person, the
// bex CLI and a key with a recorded creator change streams; a connected app
// and a key with no recorded creator change nothing, and no refusal is
// recorded as a workspace decision.
func TestLogStreamWritesTakeTheExportClass(t *testing.T) {
	oauth := func(client string) core.Identity {
		return core.Identity{Subject: "admin", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite}
	}
	key := func(id string) core.Identity {
		return core.Identity{Subject: id, Method: core.MethodOAuth2, ClientID: id}
	}
	verbs := []struct {
		name string
		call func(*Service, context.Context) error
	}{
		{"put owner", func(s *Service, ctx context.Context) error {
			_, err := s.PutOwner(ctx, testWS, OwnerInput{Endpoint: str("logs.example.com:6514"), Token: str("t"), Preview: SettingDrop})
			return err
		}},
		{"put resource", func(s *Service, ctx context.Context) error {
			_, err := s.PutResource(ctx, testSrv, ResourceInput{Setting: SettingSend, Endpoint: str("logs.example.com:6514")})
			return err
		}},
		{"delete resource", func(s *Service, ctx context.Context) error { return s.DeleteResource(ctx, testSrv) }},
		{"delete owner", func(s *Service, ctx context.Context) error { return s.DeleteOwner(ctx, testWS) }},
	}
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
			svc, st, _ := newTest("scale")
			sink := &auditCounter{}
			svc.Audit = sink
			svc.Authz = everyRelation{}
			svc.KeyCreators = coretest.KeyCreators{"key-a": "admin", "key-old": ""}
			svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
			ctx := core.WithIdentity(context.Background(), tc.id)
			if !tc.allowed {
				for _, v := range verbs[:2] {
					if err := v.call(svc, as("admin")); err != nil {
						t.Fatal(err)
					}
				}
			}
			before, audited := maps.Clone(st.rows), sink.count()
			for _, v := range verbs {
				err := v.call(svc, ctx)
				if tc.allowed && err != nil {
					t.Errorf("%s = %v", v.name, err)
				}
				if !tc.allowed && !errors.Is(err, core.ErrForbidden) {
					t.Errorf("%s = %v, want ErrForbidden", v.name, err)
				}
			}
			if !tc.allowed && (!maps.Equal(st.rows, before) || sink.count() != audited) {
				t.Errorf("a refused caller left settings %+v and %d audit rows, want %+v and %d", st.rows, sink.count(), before, audited)
			}
		})
	}
}
