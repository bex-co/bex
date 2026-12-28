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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// redeployGroup is web, an image service, taking group shared, which the
// file declares.
var redeployGroup = addedGroupImage + addsShared + declareShared

// planned is the plan of manifest's entry of kind and name.
func (s addedGroupStack) planned(t *testing.T, manifest string, kind BlueprintResourceKind, name string) BlueprintPlanAction {
	t.Helper()
	v, err := s.svc.ValidateBlueprint(s.ctx, "tea-a", manifest, "")
	if err != nil || !v.Valid || v.Plan == nil || v.Plan.Mode != "current_state" {
		t.Fatalf("validate = %+v, %v; want a current-state plan", v, err)
	}
	for _, action := range v.Plan.Actions {
		if action.Kind == kind && action.Name == name {
			return action
		}
	}
	t.Fatalf("plan %+v has no %s %s", v.Plan.Actions, kind, name)
	return BlueprintPlanAction{}
}

// w7/115: a sync that changes a group's variables redeploys each linked
// service the group's roll reaches, and its plan says so on the service's
// entry, unless the service's own entry already deploys it or the roll
// leaves it for its next deploy. The plan listed such a service as
// unchanged, and approving it redeployed the service.
func TestABlueprintPlanNamesTheRedeployOfAChangedGroup(t *testing.T) {
	const redeploys = "redeploys to take the new variables of environment group shared"
	changed := func(manifest string) string { return strings.Replace(manifest, "value: info", "value: debug", 1) }
	gated := strings.Replace(addedGroupRepo, "autoDeploy: true", "autoDeploy: false", 1) + addsShared + declareShared
	for name, tc := range map[string]struct {
		before, after string
		suspended     bool
		// The plan's web entry, and the deploys the sync opens on web.
		op       BlueprintPlanOperation
		fields   []string
		message  string
		triggers []string
	}{
		"a group's variable alone": {
			before: redeployGroup, after: changed(redeployGroup),
			op: BlueprintPlanUpdate, message: redeploys, triggers: []string{store.TriggerBlueprintSync},
		},
		"and a change of the service's own": {
			before: redeployGroup, after: strings.Replace(changed(redeployGroup), "old.js", "new.js", 1),
			op: BlueprintPlanUpdate, fields: []string{"healthCheckPath"}, triggers: []string{store.TriggerBlueprintSync},
		},
		"Auto-Deploy off": {before: gated, after: changed(gated), op: BlueprintPlanNoop},
		"a suspended service": {
			before: redeployGroup, after: changed(redeployGroup), suspended: true, op: BlueprintPlanNoop,
		},
		"an unchanged group": {before: redeployGroup, after: redeployGroup, op: BlueprintPlanNoop},
	} {
		t.Run(name, func(t *testing.T) {
			s := newAddedGroupStack(t)
			s.sync(t, tc.before)
			if tc.suspended {
				web := s.web(t)
				web.Spec.Suspended = true
				if err := s.base.Update(s.ctx, web); err != nil {
					t.Fatal(err)
				}
			}
			web := s.planned(t, tc.after, BlueprintResourceService, "web")
			var fields []string
			for _, change := range web.ChangedFields {
				fields = append(fields, change.Path)
			}
			if web.Operation != tc.op || !slices.Equal(fields, tc.fields) || web.Message != tc.message {
				t.Errorf("web planned %s %v %q, want %s %v %q", web.Operation, fields, web.Message, tc.op, tc.fields, tc.message)
			}
			if triggers, _ := s.observed(t, tc.after); !slices.Equal(triggers, tc.triggers) {
				t.Errorf("the sync opened %v on web, want %v", triggers, tc.triggers)
			}
		})
	}
}

// A service linked to the group that the file does not declare is redeployed
// too, and the group's entry names it.
func TestABlueprintPlanNamesTheRedeployOfAServiceTheFileDoesNotDeclare(t *testing.T) {
	s := newAddedGroupStack(t)
	api := strings.ReplaceAll(addedGroupImage+addsShared, "name: web", "name: api")
	both := strings.Replace(redeployGroup, "services:\n", "services:\n"+strings.TrimPrefix(api, "services:\n"), 1)
	s.sync(t, both)
	after := strings.Replace(redeployGroup, "value: info", "value: debug", 1)
	if group := s.planned(t, after, BlueprintResourceEnvVarGroup, "shared"); group.Message != "redeploys linked service api" {
		t.Errorf("the group's message = %q, want it to name api", group.Message)
	}
	if web := s.planned(t, after, BlueprintResourceService, "web"); web.Operation != BlueprintPlanUpdate {
		t.Errorf("web planned %+v, want its redeploy", web)
	}
	apiID := managedAppID(getTenantApp(t, s.base, "tea-a", "api"))
	s.st.deployCalls = nil
	s.sync(t, after)
	if !slices.ContainsFunc(s.st.deployCalls, func(d store.Deploy) bool { return d.AppID == apiID && d.Trigger == store.TriggerBlueprintSync }) {
		t.Errorf("deploys = %+v, want the sync's of api", s.st.deployCalls)
	}
}

// A plan that cannot read the group's values cannot tell whether its
// variables change, so a linked service's redeploy is only possible, and
// the plan says that much whatever the values are.
func TestABlueprintPlanThatCannotReadAGroupSaysItsServicesMayRedeploy(t *testing.T) {
	s := newAddedGroupStack(t)
	s.sync(t, redeployGroup)
	s.svc.Authz = denyRelationChecker{deny: core.RelCanViewSensitive}
	for _, manifest := range []string{redeployGroup, strings.Replace(redeployGroup, "value: info", "value: debug", 1)} {
		web := s.planned(t, manifest, BlueprintResourceService, "web")
		if want := "may redeploy, if the variables of environment group shared change (this plan cannot read them)"; web.Operation != BlueprintPlanUpdate || web.Message != want {
			t.Errorf("web planned %s %q, want an update with %q", web.Operation, web.Message, want)
		}
	}
}
