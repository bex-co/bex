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

package apps

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// lastDeployedStore answers LastDeployedAt and records what each call asked.
type lastDeployedStore struct {
	*recordingStore
	times map[string]time.Time
	err   error
	asked [][]string
}

func (s *lastDeployedStore) LastDeployedAt(_ context.Context, appIDs []string) (map[string]time.Time, error) {
	s.asked = append(s.asked, slices.Sorted(slices.Values(appIDs)))
	out := map[string]time.Time{}
	for _, id := range appIDs {
		if at, ok := s.times[id]; ok {
			out[id] = at
		}
	}
	return out, s.err
}

// TestGraphQLLastDeployedAt (w34-routine/595): a list reads every service's
// last deploy time in one store call, a read that does not select the field
// makes none, a service that never deployed answers null, a caller who may not
// read deploy history gets no time, and a failed read costs only the field.
func TestGraphQLLastDeployedAt(t *testing.T) {
	deployed := time.Date(2026, 12, 20, 8, 30, 0, 250000000, time.UTC)
	service := func(name string) *appv1alpha1.App {
		a := sampleApp(name)
		a.Labels = map[string]string{store.LabelAppID: "srv-" + name, core.LabelTenant: "tea-1"}
		return a
	}
	viewer := map[string]bool{core.RelCanView: true, core.RelCanViewActivity: true}
	const list = `{services{id lastDeployedAt}}`
	for _, tc := range []struct {
		name    string
		query   string
		allowed map[string]bool
		err     error
		asked   [][]string
		want    map[string]any // by service id
	}{
		{name: "list", query: list, allowed: viewer,
			asked: [][]string{{"srv-api", "srv-fresh", "srv-web"}},
			want:  map[string]any{"srv-api": "2026-12-20T08:30:00.25Z", "srv-fresh": nil, "srv-web": "2026-12-20T09:30:00.25Z"}},
		{name: "one service", query: `{services:service(id:"api"){id lastDeployedAt}}`, allowed: viewer,
			asked: [][]string{{"srv-api"}},
			want:  map[string]any{"srv-api": "2026-12-20T08:30:00.25Z"}},
		{name: "not selected", query: `{services{id updatedAt}}`, allowed: viewer,
			want: map[string]any{"srv-api": nil, "srv-fresh": nil, "srv-web": nil}},
		{name: "no deploy history", query: list, allowed: map[string]bool{core.RelCanView: true},
			asked: [][]string{nil},
			want:  map[string]any{"srv-api": nil, "srv-fresh": nil, "srv-web": nil}},
		{name: "failed read", query: list, allowed: viewer, err: errors.New("store unavailable"),
			asked: [][]string{{"srv-api", "srv-fresh", "srv-web"}},
			want:  map[string]any{"srv-api": nil, "srv-fresh": nil, "srv-web": nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := &lastDeployedStore{recordingStore: &recordingStore{}, err: tc.err,
				times: map[string]time.Time{"srv-api": deployed, "srv-web": deployed.Add(time.Hour)}}
			svc, _ := newService(st, service("api"), service("web"), service("fresh"))
			svc.Authz = &countingRelationChecker{allowed: tc.allowed}
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: asUser(context.Background(), "id-caller"), RequestString: tc.query})
			if res.HasErrors() != (tc.err != nil) {
				t.Fatalf("errors = %v, want the store's: %v", res.Errors, tc.err)
			}
			data := res.Data.(map[string]any)["services"]
			rows, isList := data.([]any)
			if !isList {
				rows = []any{data}
			}
			got := map[string]any{}
			for _, row := range rows {
				service := row.(map[string]any)
				got[service["id"].(string)] = service["lastDeployedAt"]
			}
			if len(got) != len(tc.want) {
				t.Fatalf("services = %v, want %v", got, tc.want)
			}
			for id, want := range tc.want {
				if got[id] != want {
					t.Errorf("%s lastDeployedAt = %v, want %v", id, got[id], want)
				}
			}
			if !slices.EqualFunc(st.asked, tc.asked, slices.Equal) {
				t.Errorf("LastDeployedAt was asked %v, want %v", st.asked, tc.asked)
			}
		})
	}
}
