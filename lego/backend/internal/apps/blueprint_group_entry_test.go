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
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/envgroups"
)

// groupWriteKV is a memKV that calls before for each write of a group's
// variables, which it decides.
type groupWriteKV struct {
	*memKV
	before func(group string, data map[string]string) error
}

func (k *groupWriteKV) Put(ctx context.Context, path string, data map[string]string) error {
	if group, ok := strings.CutPrefix(path, "env-groups/"); ok && k.before != nil {
		if id, ok := strings.CutSuffix(group, "/env"); ok {
			if err := k.before(id, data); err != nil {
				return err
			}
		}
	}
	return k.memKV.Put(ctx, path, data)
}

// A service that enters a protected environment with two groups is there before
// either has its new variables, also when one was renamed outside the file. When
// the second group's are refused it stays, since the first group's are written,
// and the next sync finishes the move.
func TestASyncMovesAServiceBeforeEveryGroupItTakesAlong(t *testing.T) {
	file := func(value, where string) string {
		held := "envVarGroups:\n  - {name: first, envVars: [{key: KEY, value: " + value + "}]}\n  - {name: second, envVars: [{key: KEY, value: " + value + "}]}\n" +
			"services:\n  - {name: app, type: web, runtime: image, image: {url: nginx:1}, envVars: [{fromGroup: first}, {fromGroup: second}]}\n"
		const protected = "permissions: {protection: enabled}\n"
		if where == "staging" {
			return shopFile(held, protected)
		}
		return shopFile("", protected+held)
	}
	for name, refuse := range map[string]bool{"every write lands": false, "the second group's is refused": true} {
		t.Run(name, func(t *testing.T) {
			w := newPushWorkspace(t)
			groups, kv := w.svc.EnvGroups.(*envgroups.Service), &groupWriteKV{memKV: w.kv}
			groups.ServiceEnvironment, groups.Store = w.st.serviceEnvironment, kv
			w.mustSyncAsAdmin(t, file("before", "staging"))
			production := storageEnvID(t, w.st.blueprintGroupingTestStore, "shop", "production")
			ids, err := groups.GroupIDsByName(asMember("admin"))
			if err != nil {
				t.Fatal(err)
			}
			second := ids["second"]
			if _, err := groups.RenameEnvGroup(asMember("admin"), second, "renamed"); err != nil {
				t.Fatal(err)
			}
			row := func() string {
				environment, err := w.st.serviceEnvironment(context.Background(), managedAppID(getTenantApp(t, w.svc.Client, "tea-a", "app")))
				if err != nil {
					t.Fatal(err)
				}
				return environment
			}
			writes := 0
			kv.before = func(group string, data map[string]string) error {
				if data["KEY"] != "after" {
					return nil // the store takes a refused write back
				}
				if writes++; row() != production {
					t.Errorf("group %s has its new variables with app still in %q", group, row())
				}
				if refuse && group == second {
					return errors.New("the store is down")
				}
				return nil
			}
			if err := w.manualSync("admin", file("after", "production")); (err != nil) != refuse {
				t.Fatalf("sync = %v, want an error: %t", err, refuse)
			}
			if writes != 2 || row() != production {
				t.Errorf("%d writes of variables, and app is in %q, want 2 and %q", writes, row(), production)
			}
			kv.before = nil
			w.mustSyncAsAdmin(t, file("after", "production"))
			for _, group := range []string{"first", "second"} {
				value, _, err := groups.GroupEnvValue(asMember("admin"), group, "KEY")
				if g, found := w.groups.Row(ids[group]); err != nil || value != "after" || !found || g.EnvironmentID != production {
					t.Errorf("group %s holds %q in %q (%v), want after in %q", group, value, g.EnvironmentID, err, production)
				}
			}
		})
	}
}
