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
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// token_destination_test.go: a token is stored with the endpoint it was saved
// for (ADR129 D4).

func TestTokenForReadsOnlyItsOwnEndpointsEntry(t *testing.T) {
	const a, b = "a.example.com:6514", "b.example.com:6514"
	for _, tc := range []struct {
		name     string
		entry    map[string]string
		endpoint string
		token    string
		ok       bool
	}{
		{"its own", map[string]string{"token": "t", "endpoint": a}, a, "t", true},
		{"another's", map[string]string{"token": "t", "endpoint": b}, a, "", false},
		{"one saved with an empty endpoint", map[string]string{"token": "t", "endpoint": ""}, a, "", false},
		{"one that names no endpoint", map[string]string{"token": "t"}, a, "t", true},
		{"none", map[string]string{}, a, "", true},
	} {
		if token, ok := TokenFor(tc.entry, tc.endpoint); token != tc.token || ok != tc.ok {
			t.Errorf("%s: TokenFor = %q, %v; want %q, %v", tc.name, token, ok, tc.token, tc.ok)
		}
	}
}

// likeBao answers an absent path as the OpenBao store does, with an empty map.
// written runs after each Put.
type likeBao struct {
	*memKV
	down    error
	written func()
}

func (k *likeBao) Get(_ context.Context, p string) (map[string]string, error) {
	if k.down != nil {
		return nil, k.down
	}
	return maps.Clone(k.m[p]), nil
}

func (k *likeBao) Put(ctx context.Context, p string, d map[string]string) error {
	if err := k.memKV.Put(ctx, p, d); err != nil {
		return err
	}
	if k.written != nil {
		k.written()
	}
	return nil
}

// rowStore refuses a write on an ended context, as Postgres does, or with
// fail, and reports whether the last one had a time limit.
type rowStore struct {
	*memStore
	fail    error
	bounded bool
}

func (s *rowStore) PutLogStreamSetting(ctx context.Context, in store.LogStreamSetting) (store.LogStreamSetting, error) {
	if err := errors.Join(ctx.Err(), s.fail); err != nil {
		return store.LogStreamSetting{}, err
	}
	_, s.bounded = ctx.Deadline()
	return s.memStore.PutLogStreamSetting(ctx, in)
}

type auditSink struct{ verbs []string }

func (s *auditSink) Record(ctx context.Context, ev core.AuditEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.verbs = append(s.verbs, ev.Verb)
	return nil
}

// stream is one of the two kinds of stream a token is saved for.
type stream struct {
	resource, verb string
	// save sets the stream; a nil token is absent from the request.
	save func(ctx context.Context, svc *Service, endpoint string, token *string) (hasToken bool, err error)
}

var streams = map[string]stream{
	"the workspace default": {OwnerResource, AuditVerbPutOwner, func(ctx context.Context, svc *Service, endpoint string, token *string) (bool, error) {
		v, err := svc.PutOwner(ctx, testWS, OwnerInput{Endpoint: &endpoint, Token: token, Preview: SettingSend})
		return v.HasToken, err
	}},
	"a service override": {testSrv, AuditVerbPutResource, func(ctx context.Context, svc *Service, endpoint string, token *string) (bool, error) {
		v, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingSend, Endpoint: &endpoint, Token: token})
		return v.HasToken, err
	}},
}

func newDestinationTest() (*Service, *rowStore, *likeBao, *auditSink) {
	svc, st, kv := newTest("scale")
	rows, bao, audit := &rowStore{memStore: st}, &likeBao{memKV: kv}, &auditSink{}
	svc.Store, svc.Secret, svc.Audit = rows, bao, audit
	return svc, rows, bao, audit
}

func TestASaveStoresTheTokenWithItsEndpoint(t *testing.T) {
	for name, s := range streams {
		svc, _, bao, _ := newDestinationTest()
		if _, err := s.save(as("admin"), svc, " a.example.com:6514 ", str("t")); err != nil {
			t.Fatal(err)
		}
		// A forwarder from before entries named an endpoint reads "token" alone.
		if got, want := bao.m[SecretPath(testWS, s.resource)], (map[string]string{"token": "t", "endpoint": "a.example.com:6514"}); !maps.Equal(got, want) {
			t.Errorf("%s: the entry has the keys and endpoint %v, want %v", name, got, want)
		}
	}
}

// TestASaveOutlivesItsRequest: a caller who leaves once the token is written
// still gets the row and the audit row that go with it.
func TestASaveOutlivesItsRequest(t *testing.T) {
	for name, s := range streams {
		svc, rows, bao, audit := newDestinationTest()
		ctx, leave := context.WithCancel(as("admin"))
		bao.written = leave
		if _, err := s.save(ctx, svc, "a.example.com:6514", str("t")); err != nil {
			t.Errorf("%s: the save = %v", name, err)
		}
		if row := rows.rows[testWS+"/"+s.resource]; row.Endpoint != "a.example.com:6514" || !row.HasToken {
			t.Errorf("%s: the row = %+v, want the saved endpoint and its token", name, row)
		}
		if !rows.bounded {
			t.Errorf("%s: the row write has no time limit", name)
		}
		if len(audit.verbs) != 1 || audit.verbs[0] != s.verb {
			t.Errorf("%s: audited %q, want %s", name, audit.verbs, s.verb)
		}
	}
}

// TestASaveKeepsOnlyItsOwnEndpointsToken: a save that sends no token and
// changes no endpoint keeps the stored one, unless what is stored is for
// another endpoint; then the stream has none, and says so.
func TestASaveKeepsOnlyItsOwnEndpointsToken(t *testing.T) {
	const a, b = "a.example.com:6514", "b.example.com:6514"
	for name, s := range streams {
		path := SecretPath(testWS, s.resource)
		for _, tc := range []struct {
			name string
			// after runs between the first save and the one that keeps.
			after func(svc *Service, rows *rowStore, bao *likeBao)
			want  bool
		}{
			{"nothing changed", func(*Service, *rowStore, *likeBao) {}, true},
			{"an entry that names no endpoint", func(_ *Service, _ *rowStore, bao *likeBao) { bao.m[path] = map[string]string{SecretKey: "t"} }, true},
			{"OpenBao down", func(_ *Service, _ *rowStore, bao *likeBao) { bao.down = errors.New("openbao is down") }, true},
			{"a save of another endpoint whose row write failed", func(svc *Service, rows *rowStore, _ *likeBao) {
				rows.fail = errors.New("the row was not written")
				if _, err := s.save(as("admin"), svc, b, str("t2")); err == nil {
					t.Errorf("%s: the save succeeded", name)
				}
				rows.fail = nil
			}, false},
		} {
			svc, rows, bao, _ := newDestinationTest()
			if _, err := s.save(as("admin"), svc, a, str("t")); err != nil {
				t.Fatal(err)
			}
			tc.after(svc, rows, bao)
			got, err := s.save(as("admin"), svc, a, nil)
			if err != nil || got != tc.want {
				t.Errorf("%s: %s: the save says a token is stored: %v, %v; want %v", name, tc.name, got, err, tc.want)
			}
			if _, stored := bao.m[path]; stored != tc.want {
				t.Errorf("%s: %s: a token is stored: %v, want %v", name, tc.name, stored, tc.want)
			}
		}
	}
}
