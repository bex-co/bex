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
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type memStore struct {
	rows map[string]store.MetricsStreamSetting
}

func (m *memStore) PutMetricsStreamSetting(_ context.Context, in store.MetricsStreamSetting) (store.MetricsStreamSetting, error) {
	m.rows[in.WorkspaceID] = in
	return in, nil
}

func (m *memStore) GetMetricsStreamSetting(_ context.Context, ws string) (store.MetricsStreamSetting, bool, error) {
	r, ok := m.rows[ws]
	return r, ok, nil
}

func (m *memStore) DeleteMetricsStreamSetting(_ context.Context, ws string) (bool, error) {
	_, ok := m.rows[ws]
	delete(m.rows, ws)
	return ok, nil
}

type memKV struct{ m map[string]map[string]string }

func (k *memKV) Get(_ context.Context, p string) (map[string]string, error) {
	if v, ok := k.m[p]; ok {
		return v, nil
	}
	return nil, core.ErrNotFound
}
func (k *memKV) Put(_ context.Context, p string, d map[string]string) error { k.m[p] = d; return nil }
func (k *memKV) Delete(_ context.Context, p string) error                   { delete(k.m, p); return nil }
func (k *memKV) List(context.Context, string) ([]string, error)             { return nil, nil }

// roles lets every member read and only "admin" manage.
type roles struct{}

func (roles) Check(_ context.Context, subject, relation, _ string) (bool, error) {
	return relation == core.RelCanView || subject == "user:admin", nil
}

type members struct{}

func (members) Tenant(context.Context, core.Identity) (string, bool) { return "tea-a", true }
func (members) IsMember(_ context.Context, _ core.Identity, ws string) (bool, error) {
	return ws == "tea-a", nil
}

const testWS = "tea-a"

func newTest(plan string) (*Service, *memStore, *memKV) {
	st := &memStore{rows: map[string]store.MetricsStreamSetting{}}
	kv := &memKV{m: map[string]map[string]string{}}
	return &Service{
		Base: &core.Base{
			Namespace: "default", Workspace: members{}, Authz: roles{},
			Plans: core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return plan, nil }),
		},
		Store: st, Secret: kv,
		Resolve: func(_ context.Context, host string) ([]net.IP, error) {
			if strings.Contains(host, "private") {
				return []net.IP{net.ParseIP("10.1.2.3")}, nil
			}
			return []net.IP{net.ParseIP("8.8.8.8")}, nil
		},
	}, st, kv
}

func as(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

func str(s string) *string { return &s }

func TestStreamRoundTripKeepsTheTokenWriteOnly(t *testing.T) {
	svc, st, kv := newTest("pro")
	ctx := as("admin")
	if _, err := svc.Get(ctx, testWS); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("an unset stream = %v, want not found", err)
	}
	got, err := svc.Put(ctx, testWS, Input{Provider: str(ProviderCustom), URL: str("https://otel.example.com"), Token: str("s3cret")})
	if err != nil || got != (View{OwnerID: testWS, Provider: ProviderCustom, URL: "https://otel.example.com", HasToken: true}) {
		t.Fatalf("Put = %+v, %v", got, err)
	}
	if kv.m[SecretPath(testWS)][SecretKey] != "s3cret" || !st.rows[testWS].HasToken {
		t.Fatalf("token not stored: %v %+v", kv.m, st.rows)
	}
	if read, _ := svc.Get(ctx, testWS); read != got {
		t.Fatalf("Get = %+v, want %+v", read, got)
	}
	// Naming nothing new keeps the token.
	if _, err := svc.Put(ctx, testWS, Input{Provider: str(ProviderCustom)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := kv.m[SecretPath(testWS)]; !ok {
		t.Fatal("a write that changed nothing dropped the token")
	}
	// A new url or provider without a token must not carry the old token to it.
	if _, err := svc.Put(ctx, testWS, Input{URL: str("https://other.example.com")}); err != nil {
		t.Fatal(err)
	}
	if _, ok := kv.m[SecretPath(testWS)]; ok || st.rows[testWS].HasToken {
		t.Fatal("the old token followed a new url")
	}
	if err := svc.Delete(ctx, testWS); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, testWS); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("a second DELETE = %v, want not found", err)
	}
}

// TestGraphQLSaysOnlyWhetherATokenIsStored pins hasToken on the write's answer
// and on the read, for a stream with a token, one whose URL changed without a
// new token, and one set without a token, and that no answer holds the token.
func TestGraphQLSaysOnlyWhetherATokenIsStored(t *testing.T) {
	svc, _, _ := newTest("pro")
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	run := func(q string) *graphql.Result {
		return graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: as("admin")})
	}
	ws := `ownerId:"` + testWS + `"`
	for _, tc := range []struct {
		name, write string
		want        bool
	}{
		{"set with a token", `updateOtelIntegration(` + ws + `,provider:"CUSTOM",url:"https://otel.example.com",token:"s3cret")`, true},
		{"the same url again", `updateOtelIntegration(` + ws + `,url:"https://otel.example.com")`, true},
		{"a new url without a token", `updateOtelIntegration(` + ws + `,url:"https://other.example.com")`, false},
		{"set without a token", `createOtelIntegration(` + ws + `,provider:"GRAFANA",url:"https://otel.example.com")`, false},
	} {
		wrote := run(`mutation{out:` + tc.write + `{url hasToken}}`)
		read := run(`{out:otelIntegrationForOwner(` + ws + `){url hasToken}}`)
		for op, res := range map[string]*graphql.Result{"write": wrote, "read": read} {
			if len(res.Errors) != 0 {
				t.Fatalf("%s: %s: %v", tc.name, op, res.Errors)
			}
			out := res.Data.(map[string]any)["out"].(map[string]any)
			if out["hasToken"] != tc.want {
				t.Errorf("%s: %s hasToken = %v, want %v", tc.name, op, out["hasToken"], tc.want)
			}
			if strings.Contains(fmt.Sprint(res.Data), "s3cret") {
				t.Errorf("%s: %s answers the token: %v", tc.name, op, res.Data)
			}
		}
	}
	if res := run(`{otelIntegrationForOwner(` + ws + `){token}}`); len(res.Errors) == 0 {
		t.Error("GraphQL exposes a token field")
	}
}

func TestStreamRefusals(t *testing.T) {
	svc, _, kv := newTest("pro")
	ctx := as("admin")
	for name, in := range map[string]Input{
		"http":       {Provider: str(ProviderCustom), URL: str("http://otel.example.com")},
		"private":    {Provider: str(ProviderCustom), URL: str("https://private.example.com")},
		"ip":         {Provider: str(ProviderCustom), URL: str("https://192.168.1.1")},
		"provider":   {Provider: str("SPLUNK"), URL: str("https://otel.example.com")},
		"no url":     {Provider: str(ProviderCustom)},
		"datadog":    {Provider: str(ProviderDatadog), URL: str("https://api.datadoghq.com")},
		"no overlap": {},
	} {
		if _, err := svc.Put(ctx, testWS, in); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: err = %v, want a bad request", name, err)
		}
	}
	if len(kv.m) != 0 {
		t.Errorf("a refused write stored a token: %v", kv.m)
	}
}

func TestStreamNeedsProAndAdmin(t *testing.T) {
	in := Input{Provider: str(ProviderCustom), URL: str("https://otel.example.com"), Token: str("t")}
	hobby, _, kv := newTest("hobby")
	if _, err := hobby.Put(as("admin"), testWS, in); err == nil || !strings.Contains(err.Error(), "Pro") {
		t.Fatalf("Hobby write = %v, want a Pro plan refusal", err)
	}
	if len(kv.m) != 0 {
		t.Fatal("a refused write stored a token")
	}
	pro, st, _ := newTest("pro")
	if _, err := pro.Put(as("member"), testWS, in); err == nil || len(st.rows) != 0 {
		t.Fatalf("a non-Admin's write = %v, rows %v; want a refusal", err, st.rows)
	}
	if err := pro.Delete(as("member"), testWS); err == nil {
		t.Fatal("a non-Admin deleted the stream")
	}
	if _, err := pro.Put(as("admin"), testWS, in); err != nil {
		t.Fatalf("a Pro Admin's write = %v", err)
	}
	if _, err := pro.Get(as("member"), testWS); err != nil {
		t.Fatalf("a member's read = %v", err)
	}
}
