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
	"maps"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// blueprintApplies are the ways one Blueprint file reaches its services: a
// sync, a Blueprint-less deploy, and the approval of a planned sync.
var blueprintApplies = map[string]func(t *testing.T, s *seedStack, bpID, manifest string){
	"REST sync":    syncsOn("REST"),
	"GraphQL sync": syncsOn("GraphQL"),
	"MCP sync":     syncsOn("MCP"),
	"REST deploy":  deploysOn("REST"),
	"MCP deploy":   deploysOn("MCP"),
	"approval":     approves,
}

func syncsOn(surface string) func(*testing.T, *seedStack, string, string) {
	return func(t *testing.T, s *seedStack, bpID, manifest string) {
		syncBlueprintOnSurface(t, s.svc, surface, bpID, manifest)
	}
}

func deploysOn(surface string) func(*testing.T, *seedStack, string, string) {
	return func(t *testing.T, s *seedStack, _, manifest string) {
		deployBlueprintOnSurface(t, s.svc, surface, manifest)
	}
}

// approves plans the file's sync and approves it; a plan with no changes has
// nothing to approve.
func approves(t *testing.T, s *seedStack, bpID, manifest string) {
	t.Helper()
	s.svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: manifest}}
	plan, err := s.svc.PlanBlueprint(ownershipCtx(), bpID, connOwner)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Sync == nil {
		return
	}
	if _, err := s.svc.ApproveBlueprint(ownershipCtx(), bpID, connOwner, plan.Sync.ID, nil); err != nil {
		t.Fatal(err)
	}
}

// w33/m804 (w31/410, w31/411): a sync that copied several of a sibling's values
// into a service opened a deploy for each, all but the last canceled by the
// next, and one that turned a literal into a copy first ran the service without
// the variable. A sync opens one deploy, and none of its writes of the service
// leaves out a variable the file gives it.
func TestABlueprintSyncDeploysAServiceOnceForAllItsCopies(t *testing.T) {
	source := namedWeb("source", "1", generatesToken, promptsSeeded, "{key: OTHER, generateValue: true}")
	file := func(entries ...string) string { return markedWeb("1", entries...) + source }
	// Each of web's variables by the source variable it copies.
	first := map[string]string{"A": "TOKEN", "B": "SEEDED"}
	all := map[string]string{"A": "TOKEN", "B": "SEEDED", "C": "OTHER"}
	moved := map[string]string{"A": "TOKEN", "B": "SEEDED", "C": "OTHER", "FOO": "SEEDED"}
	entries := func(copies map[string]string) []string {
		var out []string
		for _, key := range core.SortedKeys(copies) {
			out = append(out, copyOf(key, "source", copies[key]))
		}
		if copies["FOO"] == "" {
			out = append(out, "{key: FOO, value: literal}")
		}
		return out
	}

	for name, apply := range blueprintApplies {
		t.Run(name, func(t *testing.T) {
			s := newServiceSeedStack(t)
			s.svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: file(entries(first)...)}}
			bp := connectA(t, s.svc)
			for _, step := range []struct {
				name    string
				edits   []string // the source's variables edited before the sync
				copies  map[string]string
				deploys int
			}{
				{name: "the file that created the services", copies: first},
				{name: "two copied values changed, and a new copy", edits: []string{"TOKEN", "SEEDED"}, copies: all, deploys: 1},
				{name: "that file again", copies: all},
				{name: "a literal turned into a copy", copies: moved, deploys: 1},
				{name: "that file again", copies: moved},
			} {
				for _, key := range step.edits {
					edit := secrets.EnvVarWrite{Value: "edited " + key, ValueSet: true}
					if _, err := s.env.SetEnvVar(ownershipCtx(), stackServiceRef(s.app(t, "source")), key, edit); err != nil {
						t.Fatal(err)
					}
				}
				s.reset()
				writes := s.storeWrites("web")
				apply(t, s, bp.ID, file(entries(step.copies)...))

				if want := slices.Repeat([]string{store.TriggerBlueprintSync}, step.deploys); !slices.Equal(s.triggers(), want) || len(s.releases) != step.deploys {
					t.Errorf("%s: deploys = %v, releases = %+v, want %d of the sync", step.name, s.triggers(), s.releases, step.deploys)
				}
				if got := s.storeWrites("web") - writes; got != uint64(step.deploys) {
					t.Errorf("%s: %d store writes, want %d", step.name, got, step.deploys)
				}
				held := effectiveEnv(context.Background(), t, s.base, s.app(t, "source"))
				want := map[string]string{"MARK": "1", "FOO": "literal"}
				for key, from := range step.copies {
					want[key] = held[from]
				}
				if got := effectiveEnv(context.Background(), t, s.base, s.app(t, "web")); !maps.Equal(got, want) {
					t.Errorf("%s: web has %v, want %v", step.name, got, want)
				}
				for _, w := range s.written {
					if w.name == "web" && !maps.Equal(w.env, want) {
						t.Errorf("%s: a write left web with %v, want %v", step.name, w.env, want)
					}
				}
			}
		})
	}
}

// A literal the file replaces with a group that sets it, or with a copy of the
// value a sibling has from a group, stays on the service at every write of a
// sync that opens one deploy. The service's own literal wins over the group, as
// a variable the file leaves out keeps its value.
func TestABlueprintSyncMovesALiteralToAGroupInOneDeploy(t *testing.T) {
	const group = "envVarGroups:\n  - name: shared\n    envVars: [{key: FOO, value: grouped}]\n"
	web := func(entry string) string {
		return group + addedGroupImage + "    envVars:\n" + envEntries(entry) + namedWeb("source", "1", "{fromGroup: shared}")
	}
	for name, tc := range map[string]struct{ entry, want string }{
		"the group":                         {"{fromGroup: shared}", "literal"},
		"a copy of a sibling's group value": {copyOf("FOO", "source", "FOO"), "grouped"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, web("{key: FOO, value: literal}"))
			writes := observeAppWrites(s.svc, s.base)
			for _, want := range [][]string{{store.TriggerBlueprintSync}, nil} {
				s.st.deployCalls = nil
				s.sync(t, web(tc.entry))
				var triggers []string
				for _, d := range s.st.deployCalls {
					triggers = append(triggers, d.Trigger)
				}
				if !slices.Equal(triggers, want) {
					t.Errorf("deploys = %v, want %v", triggers, want)
				}
			}
			for _, a := range append(writes.stored, *s.web(t)) {
				if got := effectiveEnv(s.ctx, t, s.base, &a)["FOO"]; a.Name == s.web(t).Name && got != tc.want {
					t.Errorf("a write left web with FOO = %q, want %q", got, tc.want)
				}
			}
		})
	}
}
