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

package api

import (
	"context"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The refusals Render's list tools relay from their REST lists.
const (
	relayedNegative = "received response code 400: invalid limit: negative"
	relayedTooLarge = "received response code 400: invalid limit: too large"
	relayedCursor   = `received response code 400: invalid cursor: "zzz"`
)

// deployFilterStore keeps the filter its deploys were last asked for.
type deployFilterStore struct {
	deployHookStore
	asked *store.DeployFilter
}

func (s *deployFilterStore) ListDeploys(_ context.Context, _ string, f store.DeployFilter) ([]store.Deploy, error) {
	s.asked = &f
	return nil, nil
}

// GetDeploy finds none: the store holds no deploy.
func (s *deployFilterStore) GetDeploy(context.Context, string, string) (store.Deploy, error) {
	return store.Deploy{}, store.ErrNotFound
}

// TestRenderMCPListDeploysRelaysItsRESTListsRefusals is Render's live read of
// its MCP server's list_deploys (2026-12-28, w6/476) through the composed
// server. The handler reads `limit` as Go's int(v), so a fraction is dropped
// and a number past 64 bits is negative, forwards it and `cursor` to its REST
// list, and relays that list's 400, the cursor's first. A zero lists every
// deploy, bex's first 1000 (w6/m1164). `status` is an argument of bex's own,
// judged after both in bex's words.
func TestRenderMCPListDeploysRelaysItsRESTListsRefusals(t *testing.T) {
	ds := &deployFilterStore{}
	base := &core.Base{Client: fakeClient(eventsApp()), Namespace: "default", Authz: &fakeChecker{allow: true}}
	cs := mcpSessionAs(t, NewServer(base, Deps{DeployStore: ds}), "user-1")
	call := func(args map[string]any) (bool, string) {
		t.Helper()
		ds.asked = nil
		args["serviceId"] = "web"
		return callResult(t, cs, "list_deploys", args)
	}

	for _, tc := range []struct {
		name string
		args map[string]any
		want string
	}{
		{"limit -1", map[string]any{"limit": -1}, relayedNegative},
		{"limit 101", map[string]any{"limit": 101}, relayedTooLarge},
		{"limit -1.5", map[string]any{"limit": -1.5}, relayedNegative},
		{"limit 101.2", map[string]any{"limit": 101.2}, relayedTooLarge},
		{"limit 1e18", map[string]any{"limit": 1e18}, relayedTooLarge},
		{"limit 1e30, past 64 bits", map[string]any{"limit": 1e30}, relayedNegative},
		{"limit -1e30", map[string]any{"limit": -1e30}, relayedNegative},
		{"cursor", map[string]any{"cursor": "zzz"}, relayedCursor},
		{"another kind's id", map[string]any{"cursor": "srv-c0000000000000000000"}, `received response code 400: invalid cursor: "srv-c0000000000000000000"`},
		// Render repeats it as sent; no id is made of its characters (ADR006).
		{"markup", map[string]any{"cursor": "a<b"}, "received response code 400: invalid cursor"},
		{"cursor before the limit", map[string]any{"cursor": "zzz", "limit": 101}, relayedCursor},
		{"cursor before the status", map[string]any{"cursor": "zzz", "status": []string{"bogus"}}, relayedCursor},
		{"limit before the status", map[string]any{"limit": -1, "status": []string{"bogus"}}, relayedNegative},
	} {
		if isError, got := call(tc.args); !isError || got != tc.want {
			t.Errorf("%s: list_deploys %v = %q (isError %v), want %q", tc.name, tc.args, got, isError, tc.want)
		}
		if ds.asked != nil {
			t.Errorf("%s: the refused call read the store: %+v", tc.name, *ds.asked)
		}
	}

	// What the list takes, as the store is asked for it.
	for _, tc := range []struct {
		name  string
		args  map[string]any
		limit int
	}{
		{"limit 2.7", map[string]any{"limit": 2.7}, 2},
		{"limit 100.9", map[string]any{"limit": 100.9}, 100},
		{"limit 0, the first 1000", map[string]any{"limit": 0}, 1000},
		{"limit 0.5", map[string]any{"limit": 0.5}, 1000},
		{"limit -0.5", map[string]any{"limit": -0.5}, 1000},
		{"a blank cursor", map[string]any{"cursor": "", "limit": 5}, 5},
	} {
		if isError, got := call(tc.args); isError || ds.asked == nil || ds.asked.Limit != tc.limit {
			t.Errorf("%s: list_deploys %v = %q (isError %v), store asked for %+v, want limit %d", tc.name, tc.args, got, isError, ds.asked, tc.limit)
		}
	}
}

// TestRenderMCPProjectAndBlueprintListsRelayARefusedCursor is Render's live
// read of its MCP server's list_projects and list_blueprints (2026-12-28,
// w6/476) through the composed server: both relay their REST list's refusal of
// a cursor it did not issue. list_blueprints' handler refuses the limit
// itself, before the cursor; list_projects' limit is bex's own argument, and
// keeps bex's words.
func TestRenderMCPProjectAndBlueprintListsRelayARefusedCursor(t *testing.T) {
	env := newCensusEnv(t)
	const (
		handlerLimit = "limit must be an integer from 1 to 100"
		service      = "srv-aaaaaaaaaaaaaaaaaaaa"
	)
	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_projects", map[string]any{"cursor": "zzz"}, relayedCursor},
		{"list_projects", map[string]any{"cursor": service}, `received response code 400: invalid cursor: "` + service + `"`},
		{"list_projects", map[string]any{"cursor": "a<b"}, "received response code 400: invalid cursor"},
		{"list_projects", map[string]any{"cursor": "zzz", "limit": 101}, relayedCursor},
		{"list_projects", map[string]any{"limit": 101}, "bad request: invalid limit: too large"},
		{"list_blueprints", map[string]any{"cursor": "zzz"}, relayedCursor},
		{"list_blueprints", map[string]any{"cursor": service}, `received response code 400: invalid cursor: "` + service + `"`},
		{"list_blueprints", map[string]any{"cursor": "a<b"}, "received response code 400: invalid cursor"},
		{"list_blueprints", map[string]any{"limit": 101}, handlerLimit},
		{"list_blueprints", map[string]any{"cursor": "zzz", "limit": 101}, handlerLimit},
		{"list_blueprints", map[string]any{"cursor": "zzz", "limit": 0}, handlerLimit},
		{"list_blueprints", map[string]any{"cursor": "zzz", "limit": 2.7}, handlerLimit},
	} {
		if isError, got := callResult(t, env.cs, tc.tool, tc.args); !isError || got != tc.want {
			t.Errorf("%s %v = %q (isError %v), want %q", tc.tool, tc.args, got, isError, tc.want)
		}
	}
	for _, tool := range []string{"list_projects", "list_blueprints"} {
		if isError, got := callResult(t, env.cs, tool, map[string]any{"cursor": ""}); isError {
			t.Errorf("%s with a blank cursor = %q, want its first page", tool, got)
		}
	}
}
