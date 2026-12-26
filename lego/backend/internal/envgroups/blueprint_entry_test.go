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

package envgroups

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// refusingGroupKV refuses the next writes of a group's variables.
type refusingGroupKV struct {
	*fakeStore
	refuse int
}

func (kv *refusingGroupKV) Put(ctx context.Context, path string, data map[string]string) error {
	if kv.refuse > 0 && strings.HasSuffix(path, "/env") {
		kv.refuse--
		return errors.New("the store is down")
	}
	return kv.fakeStore.Put(ctx, path, data)
}

// A sync that writes variables of a protected environment places what holds
// them first: the services that take the group with them, or the group itself
// when no service does. Refused variables take that back, and variables that may
// have stayed do not.
func TestASyncPlacesAGroupBeforeItsVariables(t *testing.T) {
	const linked, alone = "web", ""
	declared := map[string]string{"KEY": "after"}
	for name, tc := range map[string]struct {
		service   string // that links the group, in the protected environment once placed
		literals  map[string]string
		refuse    int    // writes of the variables, the restoring one included
		wantSteps string // what was placed, and what was taken back
		wantIn    string
		wantValue string
		wantErr   bool
	}{
		"a group no service links":           {service: alone, literals: declared, wantIn: prodEnv, wantValue: "after"},
		"a group a service takes with it":    {service: linked, literals: declared, wantSteps: "web enters", wantIn: "env-staging", wantValue: "after"},
		"nothing to write":                   {service: linked, literals: map[string]string{"KEY": "before"}, wantIn: "env-staging", wantValue: "before"},
		"nothing to write, and no service":   {service: alone, literals: map[string]string{"KEY": "before"}, wantIn: "env-staging", wantValue: "before"},
		"refused variables":                  {service: alone, literals: declared, refuse: 1, wantIn: "env-staging", wantValue: "before", wantErr: true},
		"refused variables of a service too": {service: linked, literals: declared, refuse: 1, wantSteps: "web enters, web leaves", wantIn: "env-staging", wantValue: "before", wantErr: true},
		"variables that may have stayed":     {service: alone, literals: declared, refuse: 2, wantIn: prodEnv, wantErr: true},
		"and of a service":                   {service: linked, literals: declared, refuse: 2, wantSteps: "web enters", wantIn: "env-staging", wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, kv := testCtx(), &refusingGroupKV{fakeStore: newFakeStore()}
			svc := newService(kv, sampleApp("web"))
			svc.EnvironmentWorkspace = environmentResolver(prodEnv, "env-staging")
			svc.Protection = protectionStatuses{prodEnv: core.ProtectedStatusProtected}
			webIn := "env-staging"
			svc.ServiceEnvironment = func(context.Context, string) (string, error) { return webIn, nil }
			req := CreateEnvGroupRequest{Name: "shared", EnvironmentID: "env-staging", EnvVars: []CreateEnvVarInput{{Key: "KEY", Value: "before", ValueSet: true}}}
			if tc.service != alone {
				req.ServiceIDs = []string{tc.service}
			}
			group, err := svc.CreateEnvGroup(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			// Nobody may take a group out of the protected environment by hand;
			// taking back the sync's own move is not that.
			svc.ExitGuards = func(context.Context, string) (core.EnvironmentExitGuard, error) {
				return func(left ...string) error {
					if slices.Contains(left, prodEnv) {
						return core.ErrForbidden
					}
					return nil
				}, nil
			}
			var steps []string
			entry := &core.EnvGroupEntry{EnvironmentID: prodEnv, Services: func(context.Context) (func(context.Context), error) {
				if tc.service == alone {
					return func(context.Context) {}, nil
				}
				steps, webIn = append(steps, "web enters"), prodEnv
				return func(context.Context) { steps, webIn = append(steps, "web leaves"), "env-staging" }, nil
			}}
			kv.refuse = tc.refuse
			if _, err := svc.ApplyEnvGroup(ctx, "shared", tc.literals, nil, entry); (err != nil) != tc.wantErr {
				t.Fatalf("ApplyEnvGroup = %v, want an error: %t", err, tc.wantErr)
			}
			if got := strings.Join(steps, ", "); got != tc.wantSteps {
				t.Errorf("placed %q, want %q", got, tc.wantSteps)
			}
			if row, _ := svc.fakeGroups().Row(group.ID); row.EnvironmentID != tc.wantIn {
				t.Errorf("the group is in %q, want %q", row.EnvironmentID, tc.wantIn)
			}
			if tc.wantValue == "" {
				return // an operator repairs it
			}
			if v, err := svc.GetEnvGroupVar(ctx, group.ID, "KEY"); err != nil || v.Value != tc.wantValue {
				t.Errorf("KEY = %q, %v, want %q", v.Value, err, tc.wantValue)
			}
		})
	}
}

// A group that a sync creates for a protected environment is created there, and
// not at all where the caller may not create.
func TestASyncCreatesAGroupInItsProtectedEnvironment(t *testing.T) {
	ctx, svc := testCtx(), newService(newFakeStore())
	svc.EnvironmentWorkspace = environmentResolver(prodEnv)
	svc.Protection = protectionStatuses{prodEnv: core.ProtectedStatusProtected}
	apply := func(name, environmentID string) error {
		_, err := svc.ApplyEnvGroup(ctx, name, map[string]string{"KEY": "value"}, nil, &core.EnvGroupEntry{EnvironmentID: environmentID})
		return err
	}
	if err := apply("elsewhere", "env-other-workspace"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("a group in another workspace's environment = %v, want not found", err)
	}
	if err := apply("shared", prodEnv); err != nil {
		t.Fatal(err)
	}
	groups, err := svc.ListEnvGroups(ctx, "")
	if err != nil || len(groups) != 1 {
		t.Fatalf("groups = %+v, %v, want one", groups, err)
	}
	if row, _ := svc.fakeGroups().Row(groups[0].ID); row.EnvironmentID != prodEnv || row.MetaVersion != 1 {
		t.Errorf("the group is in %q after %d writes, want created in %q", row.EnvironmentID, row.MetaVersion, prodEnv)
	}
}
