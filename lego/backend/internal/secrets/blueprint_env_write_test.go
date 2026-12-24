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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/571: SeedEnvVars hands the variables it adds to the sync's change
// of the same service, and deploys them itself, as the sync, only when that
// change deploys nothing. With nothing to add it writes nothing and only runs
// the change; a change that is refused takes the seeds back.
func TestSeedEnvVarsReleasesWithTheSyncsChange(t *testing.T) {
	ctx := context.Background()
	refused := errors.New("the change was refused")
	for name, tc := range map[string]struct {
		held     map[string]string
		carries  bool
		err      error
		edited   bool // the change was handed variables to carry
		puts     int
		triggers []string
		stored   string
	}{
		"the change deploys them":           {carries: true, edited: true, puts: 1, stored: "seed"},
		"the change deploys nothing":        {edited: true, puts: 1, triggers: []string{store.TriggerBlueprintSync}, stored: "seed"},
		"every variable is there already":   {held: map[string]string{"K": "live"}, stored: "live"},
		"the change is refused":             {err: refused, edited: true, puts: 2},
		"refused, with nothing to seed too": {held: map[string]string{"K": "live"}, err: refused, stored: "live"},
	} {
		t.Run(name, func(t *testing.T) {
			kv := newFakeSecretStore()
			svc := newService(kv, managedApp("web"))
			if tc.held != nil {
				kv.m[envPath("web")] = tc.held
			}
			deploys := &recordingDeploys{}
			svc.Rollout = &rollout.Tracker{Store: deploys}
			var edited bool
			err := svc.SeedEnvVars(ctx, "web", map[string]string{"K": "seed"}, nil, func(edit func(*appv1alpha1.App) error) (bool, error) {
				edited = edit != nil
				if tc.err != nil || !tc.carries {
					return false, tc.err
				}
				app := getApp(t, svc.Client, "web")
				if err := edit(app); err != nil {
					return false, err
				}
				return true, svc.Client.Update(ctx, app)
			})
			if !errors.Is(err, tc.err) {
				t.Fatalf("SeedEnvVars = %v, want %v", err, tc.err)
			}
			if edited != tc.edited || kv.puts != tc.puts || kv.m[envPath("web")]["K"] != tc.stored {
				t.Errorf("edited %v, %d store writes, K = %q; want %v, %d and %q", edited, kv.puts, kv.m[envPath("web")]["K"], tc.edited, tc.puts, tc.stored)
			}
			if len(deploys.rows) != len(tc.triggers) || (len(tc.triggers) == 1 && deploys.rows[0].Trigger != tc.triggers[0]) {
				t.Errorf("deploys = %+v, want triggers %v", deploys.rows, tc.triggers)
			}
			if projected := getApp(t, svc.Client, "web").Spec.EnvFromSecret != ""; projected != (tc.edited && tc.err == nil) {
				t.Errorf("the App reads its env Secret = %v", projected)
			}
		})
	}
}

// A sync that seeds a service and copies into it makes one store write: a copy
// replaces what the store holds, a seed never does.
func TestWriteEnvCopiesSeedsInTheSameStoreWrite(t *testing.T) {
	ctx := context.Background()
	kv := newFakeSecretStore()
	svc := newService(kv, managedApp("web"))
	kv.m[envPath("web")] = map[string]string{"COPY": "old", "EDITED": "in the dashboard"}
	deploys := &recordingDeploys{}
	svc.Rollout = &rollout.Tracker{Store: deploys}
	seeds := core.EnvSeeds{Literals: map[string]string{"EDITED": "from the file"}, Generated: map[string]string{"TOKEN": "minted"}}
	for range 2 {
		if err := NewEnvCopier(svc).WriteEnvCopies(ctx, "web", map[string]string{"COPY": "new"}, seeds); err != nil {
			t.Fatal(err)
		}
	}
	if env := kv.m[envPath("web")]; env["COPY"] != "new" || env["EDITED"] != "in the dashboard" || env["TOKEN"] != "minted" {
		t.Errorf("env = %v", env)
	}
	if kv.puts != 1 || len(deploys.rows) != 1 || deploys.rows[0].Trigger != store.TriggerBlueprintSync {
		t.Errorf("%d store writes, deploys %+v; want one of each, the sync's", kv.puts, deploys.rows)
	}
}
