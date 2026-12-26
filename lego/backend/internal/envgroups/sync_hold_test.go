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
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// heldService is a workspace of two protected environments and one that is
// not, and a group "shared" in none of them that links web, a service in webIn.
func heldService(t *testing.T, kv core.SecretKV, webIn string) (*Service, string) {
	t.Helper()
	web := sampleApp("web")
	web.Labels[core.LabelEnvironment] = webIn
	svc := newService(kv, web)
	svc.EnvironmentWorkspace = environmentResolver(prodEnv, "env-other", "env-staging")
	svc.Protection = protectionStatuses{prodEnv: core.ProtectedStatusProtected, "env-other": core.ProtectedStatusProtected}
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"web"},
		EnvVars: []CreateEnvVarInput{{Key: "KEY", Value: "before", ValueSet: true}}})
	if err != nil {
		t.Fatal(err)
	}
	return svc, group.ID
}

// holdFor is the hold of a sync of Blueprint blu-a.
func holdFor(environmentIDs ...string) core.EnvGroupHold {
	return core.EnvGroupHold{BlueprintID: "blu-a", EnvironmentIDs: environmentIDs}
}

func holdRow(t *testing.T, svc *Service, gid string, hold core.EnvGroupHold) {
	t.Helper()
	if _, err := svc.holdGroup(testCtx(), store.EnvGroup{ID: gid}, hold); err != nil {
		t.Fatal(err)
	}
}

// heldFor is the environments the group is held for, with the Blueprint of a
// hold that is not blu-a's.
func heldFor(t *testing.T, svc *Service, gid string) string {
	t.Helper()
	row, ok := svc.fakeGroups().Row(gid)
	if !ok {
		t.Fatal("the group is gone")
	}
	names := map[string]string{prodEnv: "production", "env-other": "other"}
	var held []string
	for _, h := range row.SyncHolds {
		name := names[h.EnvironmentID]
		if h.BlueprintID != "blu-a" {
			name += " by " + h.BlueprintID
		}
		held = append(held, name)
	}
	return strings.Join(held, ", ")
}

// A sync holds a group for the protected environments it places or links it in
// before it writes the group's variables, and when it writes none, if they are
// an Admin's now. Refused variables leave the group as it was, and variables
// that may have stayed leave it held.
func TestASyncHoldsAGroupItLinks(t *testing.T) {
	for name, tc := range map[string]struct {
		webIn, value string
		enters       bool   // the sync places the group itself in production
		earlier      string // the environment an earlier sync left the group held for
		refuse       int    // writes of the variables, the restoring one included
		want         string
	}{
		"new variables":                    {webIn: "env-staging", value: "after", want: "production"},
		"new variables of an Admin's":      {webIn: "env-other", value: "after", want: "production"},
		"nothing to write":                 {webIn: "env-staging", value: "before"},
		"nothing to write, but an Admin's": {webIn: "env-other", value: "before", want: "production"},
		"held already":                     {webIn: "env-staging", value: "before", earlier: "env-other", want: "other, production"},
		"refused variables":                {webIn: "env-staging", value: "after", refuse: 1},
		"refused, and held already":        {webIn: "env-staging", value: "after", earlier: "env-other", refuse: 1, want: "other"},
		"refused, and held for the same":   {webIn: "env-staging", value: "after", earlier: prodEnv, refuse: 1, want: "production"},
		"variables that may have stayed":   {webIn: "env-staging", value: "after", refuse: 2, want: "production"},
		"a group its service holds back":   {webIn: prodEnv, value: "after", enters: true, want: "production"},
	} {
		t.Run(name, func(t *testing.T) {
			kv := &refusingGroupKV{fakeStore: newFakeStore()}
			svc, gid := heldService(t, kv, tc.webIn)
			if tc.earlier != "" {
				holdRow(t, svc, gid, holdFor(tc.earlier))
			}
			entry := &core.EnvGroupEntry{Hold: holdFor(prodEnv)}
			if tc.enters {
				entry = &core.EnvGroupEntry{Hold: holdFor(), EnvironmentID: prodEnv}
			}
			kv.refuse = tc.refuse
			_, err := svc.ApplyEnvGroup(testCtx(), "shared", map[string]string{"KEY": tc.value}, nil, entry)
			if (err != nil) != (tc.refuse > 0) {
				t.Fatalf("ApplyEnvGroup = %v, want an error: %t", err, tc.refuse > 0)
			}
			if got := heldFor(t, svc, gid); got != tc.want {
				t.Errorf("the group is held for %q, want %q", got, tc.want)
			}
		})
	}
	t.Run("a group the sync only links", func(t *testing.T) {
		for webIn, want := range map[string]string{"env-staging": "", "env-other": "production"} {
			svc, gid := heldService(t, newFakeStore(), webIn)
			if err := svc.HoldEnvGroup(testCtx(), "shared", holdFor(prodEnv)); err != nil {
				t.Fatal(err)
			}
			if got := heldFor(t, svc, gid); got != want {
				t.Errorf("linked in %s, the group is held for %q, want %q", webIn, got, want)
			}
			if err := svc.HoldEnvGroup(testCtx(), "missing", holdFor(prodEnv)); err != nil {
				t.Errorf("a group that does not exist = %v", err)
			}
		}
	})
	t.Run("a group the sync creates", func(t *testing.T) {
		svc := newService(newFakeStore())
		if _, err := svc.ApplyEnvGroup(testCtx(), "shared", map[string]string{"KEY": "after"}, nil, &core.EnvGroupEntry{Hold: holdFor(prodEnv)}); err != nil {
			t.Fatal(err)
		}
		groups, err := svc.workspaceGroups(testCtx())
		if err != nil || len(groups) != 1 || groups[0].MetaVersion != 1 || heldFor(t, svc, groups[0].ID) != "production" {
			t.Errorf("groups = %+v, %v, want one created held", groups, err)
		}
	})
}

// A sync that ends releases what it held of a group where the group's place or
// a link has taken over, or nothing is protected. Any other hold stays after a
// sync that did not finish, and after a finished one unless an Admin ran it. A
// hold of another Blueprint's sync, which may still write, always stays.
func TestASyncReleasesAGroupItHeld(t *testing.T) {
	push := core.WithBlueprintSync(core.WithActingTenant(context.Background(), core.DefaultTenant))
	for name, tc := range map[string]struct {
		webIn    string
		ctx      context.Context
		authz    core.Checker
		placed   bool // the group itself is in production
		ended    bool // the environments' protection has ended meanwhile
		other    bool // the sync names another group, and no service
		service  bool // the sync names the group's service alone
		finished bool
		want     string
	}{
		"linked there":                             {webIn: prodEnv, authz: developer, finished: true},
		"linked there, by a push":                  {webIn: prodEnv, ctx: push, finished: true},
		"linked there, and the sync failed":        {webIn: prodEnv, authz: developer},
		"in it, and the sync failed":               {webIn: prodEnv, placed: true, authz: developer},
		"not linked there, and the sync failed":    {webIn: "env-staging", want: "production"},
		"linked in another, and the sync failed":   {webIn: "env-other", want: "production"},
		"not linked there, after an Admin's sync":  {webIn: "env-staging", finished: true},
		"not linked there, after a Developer's":    {webIn: "env-staging", authz: developer, finished: true, want: "production"},
		"not linked there, after a push":           {webIn: "env-staging", ctx: push, finished: true, want: "production"},
		"no longer protected":                      {webIn: "env-staging", authz: developer, ended: true},
		"a group the sync does not name":           {webIn: prodEnv, other: true, finished: true, want: "production"},
		"a group of a service in the sync":         {webIn: prodEnv, other: true, service: true, finished: true},
		"a group the sync does not name, unlinked": {webIn: "env-staging", other: true, finished: true, want: "production"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, gid := heldService(t, newFakeStore(), tc.webIn)
			if tc.placed {
				if err := svc.SetGroupEnvironment(testCtx(), "shared", prodEnv); err != nil {
					t.Fatal(err)
				}
			}
			holdRow(t, svc, gid, holdFor(prodEnv))
			holdRow(t, svc, gid, core.EnvGroupHold{BlueprintID: "blu-b", EnvironmentIDs: []string{prodEnv}})
			if tc.ended {
				svc.Protection = protectionStatuses{}
			}
			svc.Authz = tc.authz
			var services []string
			if tc.service {
				services = []string{"web"}
			}
			ctx, named := tc.ctx, "shared"
			if ctx == nil {
				ctx = testCtx()
			}
			if tc.other {
				named = "other"
			}
			if err := svc.ReleaseEnvGroups(ctx, "blu-a", []string{named}, services, tc.finished); err != nil {
				t.Fatal(err)
			}
			want := "production by blu-b"
			if tc.want != "" {
				want = tc.want + ", " + want
			}
			if got := heldFor(t, svc, gid); got != want {
				t.Errorf("the group is held for %q, want %q", got, want)
			}
		})
	}
}

// While a group is held, everything that takes viewing or changing its values
// is an Admin's, as in the environment it is held for, and nothing else is.
func TestAHeldGroupIsAnAdmins(t *testing.T) {
	verbs := map[string]func(*Service, string) error{
		"reveal a variable": func(s *Service, gid string) error {
			_, err := s.GetEnvGroupVar(testCtx(), gid, "KEY")
			return err
		},
		"set a variable": func(s *Service, gid string) error {
			_, err := s.SetEnvGroupVar(testCtx(), gid, "KEY", "changed")
			return err
		},
		"clone": func(s *Service, gid string) error {
			_, err := s.CloneEnvGroup(testCtx(), gid, CloneEnvGroupRequest{Name: "copy"})
			return err
		},
		"link a service": func(s *Service, gid string) error {
			_, err := s.LinkService(testCtx(), gid, "web", "")
			return err
		},
		"delete": func(s *Service, gid string) error { return s.DeleteEnvGroup(testCtx(), gid) },
	}
	open := map[string]func(*Service, string) error{
		"see it": func(s *Service, gid string) error { _, err := s.GetEnvGroup(testCtx(), gid); return err },
		"rename": func(s *Service, gid string) error { _, err := s.RenameEnvGroup(testCtx(), gid, "renamed"); return err },
	}
	// The group links nothing: only the hold says whose it is.
	held := func(t *testing.T) (*Service, string) {
		t.Helper()
		svc, gid := heldService(t, newFakeStore(), "env-staging")
		if _, err := svc.UnlinkService(testCtx(), gid, "web", ""); err != nil {
			t.Fatal(err)
		}
		holdRow(t, svc, gid, holdFor(prodEnv))
		return svc, gid
	}
	for name, verb := range verbs {
		t.Run(name, func(t *testing.T) {
			svc, gid := held(t)
			svc.Authz = developer
			if err := verb(svc, gid); !adminOnlyRefusal(err) {
				t.Errorf("by a Developer = %v, want the admin-only refusal", err)
			}
			svc.Authz = nil
			if err := verb(svc, gid); err != nil {
				t.Errorf("by an Admin = %v", err)
			}
		})
	}
	for name, verb := range open {
		t.Run(name, func(t *testing.T) {
			svc, gid := held(t)
			svc.Authz = developer
			if err := verb(svc, gid); err != nil {
				t.Errorf("by a Developer = %v", err)
			}
		})
	}
	t.Run("a REST read", func(t *testing.T) {
		svc, gid := held(t)
		for _, tc := range []struct {
			authz  core.Checker
			values bool
		}{{developer, false}, {nil, true}} {
			svc.Authz = tc.authz
			rec := serveREST(svc, http.MethodGet, "/v1/env-groups/"+gid, "")
			if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "before") != tc.values {
				t.Errorf("GET = %d %s, want values: %t", rec.Code, rec.Body, tc.values)
			}
		}
	})
	t.Run("envGroupActions", func(t *testing.T) {
		svc, gid := held(t)
		for _, tc := range []struct {
			authz  core.Checker
			reason string
		}{{developer, core.ReasonProtectedEnvironmentAdmin}, {nil, ""}} {
			svc.Authz = tc.authz
			actions, err := svc.ActionCapabilities(testCtx(), gid)
			if err != nil {
				t.Fatal(err)
			}
			for _, a := range actions {
				if a.Reason != tc.reason {
					t.Errorf("%s reads %q, want %q", a.Action, a.Reason, tc.reason)
				}
			}
		}
	})
}

// holdOnCheck is a Developer whose first check for the Admin role, which a call
// makes before it takes a group's lock, is followed by a sync's hold.
type holdOnCheck struct {
	refuseRelation
	hold func()
}

func (c *holdOnCheck) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	if hold := c.hold; relation == core.RelCanManage && hold != nil {
		c.hold = nil
		hold()
	}
	return c.refuseRelation.Check(ctx, subject, relation, object)
}

// A read or a change that was allowed on a group before a sync held it is judged
// again once it has the group's lock.
func TestACallIsJudgedAgainOnceItsGroupIsHeld(t *testing.T) {
	for name, call := range map[string]func(*Service, string) error{
		"read": func(s *Service, gid string) error {
			_, err := s.GetEnvGroupVar(testCtx(), gid, "KEY")
			return err
		},
		"change": func(s *Service, gid string) error {
			_, err := s.SetEnvGroupVar(testCtx(), gid, "KEY", "changed")
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, gid := heldService(t, newFakeStore(), "env-staging")
			check := &holdOnCheck{refuseRelation: developer, hold: func() { holdRow(t, svc, gid, holdFor(prodEnv)) }}
			svc.Authz = check
			if err := call(svc, gid); !adminOnlyRefusal(err) {
				t.Errorf("a Developer's %s = %v, want the admin-only refusal", name, err)
			}
			if check.hold != nil {
				t.Error("the group was not held")
			}
		})
	}
}
