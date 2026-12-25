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
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
)

// w34-routine/638: a Blueprint sync that moves a Ready Postgres and Key Value,
// or changes their IP rules, restarts neither, so both read available before
// their operator has seen the write, as they do after the same change through
// the API. One that changes their plan too reads config_restart.
func TestABlueprintSyncThatRestartsNothingReadsAvailable(t *testing.T) {
	svc, base, _, ctx, _ := groupingStackService(t)
	svc.Client = interceptor.NewClient(base.(client.WithWatch), rendertest.DatastorePatches())
	declared := func(dbPlan, kvPlan, rules string) string {
		return "databases:\n  - {name: db, plan: " + dbPlan + ", ipAllowList: " + rules + "}\n" +
			"services:\n  - {type: keyvalue, name: cache, plan: " + kvPlan + ", ipAllowList: " + rules + "}\n"
	}
	const office, vpn = "[{source: 203.0.113.1/32}]", "[{source: 198.51.100.0/24}]"
	paid, ruled, larger := declared("basic-256mb", "starter", office), declared("basic-256mb", "starter", vpn), declared("basic-1gb", "standard", vpn)
	if _, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: groupedResources(paid, "", "")}); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		name, manifest, want string
	}{
		{"into an environment", groupedResources(paid, "shop", "staging"), core.DatastoreAvailable},
		{"new rules", groupedResources(ruled, "shop", "staging"), core.DatastoreAvailable},
		{"out of every environment", groupedResources(ruled, "", ""), core.DatastoreAvailable},
		{"into an environment on another plan", groupedResources(larger, "blog", "production"), core.DatastoreConfigRestart},
	} {
		db, kv := onlyDatabase(t, svc), onlyKeyValue(t, svc)
		for _, obj := range []client.Object{&db, &kv} {
			rendertest.DatastoreServes(obj)
			if err := base.Update(ctx, obj); err != nil {
				t.Fatal(err)
			}
		}
		result, err := svc.DeployStack(ctx, DeployRequest{OwnerID: "tea-a", Manifest: step.manifest})
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		for kind, got := range map[string]struct {
			status  string
			written int64
		}{
			"Postgres":  {result.Databases[0].Status, onlyDatabase(t, svc).Generation - db.Generation},
			"Key Value": {result.KeyValues[0].Status, onlyKeyValue(t, svc).Generation - kv.Generation},
		} {
			if got.status != step.want || got.written != 1 {
				t.Errorf("%s: the %s reads %s after %d writes of its spec, want %s after 1", step.name, kind, got.status, got.written, step.want)
			}
		}
	}
}
