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

package core_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The person-field guard (w9/m1019, ADR020 § Where a person is named). Eleven
// w34-routine reports found a view or wire field that named a person with a
// raw identity subject, an API key's client UUID or an own- id, one field at a
// time. This test makes the next one fail in go test: every field a backend
// type or a GraphQL object serves under a person-shaped name must be listed
// below with how it is resolved, so a new one cannot ship without someone
// deciding.
//
// A "person" entry is resolved at its read boundary through core.PersonUserIDs
// or core.ActorIDs (or, for a user object, core.ResolveUserRefs): a person
// reads as their usr- id, an API key as its creator, anything else as empty.
// Behavior for each is covered by that package's tests and by the sentinel
// sweep in internal/api (person_sentinel_test.go). Anything else needs its
// reason written down.

var personFieldNames = map[string]bool{
	"createdBy": true, "updatedBy": true, "owner": true, "userId": true,
	"author": true, "actor": true, "actorId": true, "acknowledgedBy": true,
	"triggeredBy": true, "canceledBy": true, "invitedBy": true, "enabledBy": true,
	"startedBy": true, "creator": true, "managedBy": true, "triggeredByUser": true,
	"suspendedByUser": true, "resumedByUser": true, "withdrawnBy": true,
}

type personField struct {
	how    string // person, input, notPerson or exception
	reason string
}

var (
	person = personField{how: "person"}
	input  = personField{how: "input", reason: "the member id a caller sends; store.PersonSubject resolves a usr- id, an own- id or a raw subject"}
)

func notPerson(reason string) personField { return personField{how: "notPerson", reason: reason} }

// wireFields lists the string-typed fields of the backend's own types
// ("<package>.<Type>.<Field>") that carry a person-shaped JSON name. The store
// package is not scanned: its rows hold the stored identity subject by design
// (ADR020: storage keeps it) and no handler serves one raw.
var wireFields = map[string]personField{
	"agentsessions.AgentAutomation.CreatedBy":   person,
	"agentsessions.AgentDataUse.AcknowledgedBy": person,
	"agentsessions.AgentSkill.UpdatedBy":        person,
	"agentsessions.AgentSkillVersion.CreatedBy": person,
	"agentsessions.PRAutoMerge.EnabledBy":       notPerson("a GitHub login"),
	"agentsessions.TurnOrigin.Author":           notPerson("a GitHub login"),
	"agentsessions.View.CreatedBy":              person,
	"workspaces.renderTeamMember.UserID":        person,
	"agentsessions.QueuedMessage.Author":        person,
	"apikeys.APIKey.CreatedBy":                  person,
	"api.accessKeyWire.CreatedBy":               person,
	"apps.CronRunView.TriggeredBy":              notPerson("the person's email, Render's cronJobRun shape (w4/631)"),
	"apps.CronRunView.CanceledBy":               notPerson("the person's email, Render's cronJobRun shape (w4/631)"),
	"apps.renderCronJobRun.TriggeredBy":         notPerson("the person's email, Render's cronJobRun shape (w4/631)"),
	"apps.renderCronJobRun.CanceledBy":          notPerson("the person's email, Render's cronJobRun shape (w4/631)"),
	"events.renderDetails.Actor":                notPerson("the suspender's kind (user or a system reason), not a person"),
	"events.renderDetails.TriggeredByUser":      person,
	"members.MemberView.UserID":                 person,
	"members.OrganizationMemberView.UserID":     person,
	"members.changeRoleArgs.UserID":             input,
	"members.removeMemberArgs.UserID":           input,
	"members.orgRoleArgs.UserID":                input,
	"members.orgMemberArgs.UserID":              input,
	"sandbox.Execution.UserID":                  person,
	"sandbox.GroupCredentialVersion.UpdatedBy":  person,
	"sandbox.Sandbox.Owner":                     person,
	"secrets.EnvVarView.ManagedBy":              notPerson("core.ManagedByBlueprint, a manager kind"),
	"workspaces.LoginImpactMember.UserID":       person,
	"workspaces.NonCompliantMember.UserID":      person,
}

// gqlFields lists the GraphQL fields and arguments, by "<file>:<name>", that
// carry a person-shaped name. A name that appears more than once in a file is
// one entry; every one of its occurrences must be the same kind.
var gqlFields = map[string]personField{
	"agentsessions/automations_graphql.go:createdBy": person,
	"agentsessions/graphql.go:acknowledgedBy":        person,
	"agentsessions/graphql.go:createdBy":             person,
	"agentsessions/graphql.go:enabledBy":             notPerson("a GitHub login"),
	"agentsessions/queue_graphql.go:author":          person,
	"agentsessions/graphql.go:author":                notPerson("a GitHub login in TurnOrigin"),
	"agentsessions/skills_graphql.go:updatedBy":      person,
	"agentsessions/skills_graphql.go:createdBy":      person,
	"api/render_openapi.go:userId":                   notPerson("the path-parameter pattern table of the OpenAPI gate, not a response field"),
	"apikeys/graphql.go:createdBy":                   person,
	"api/object_storage_admin.go:createdBy":          person,
	"apps/graphql.go:triggeredBy":                    notPerson("the person's email, Render's cronJobRun shape (w4/631)"),
	"apps/graphql.go:canceledBy":                     notPerson("the person's email, Render's cronJobRun shape (w4/631)"),
	"apps/graphql.go:managedBy":                      notPerson("core.ManagedByBlueprint, a manager kind"),
	"audit/graphql.go:actor":                         personField{how: "exception", reason: "a person reads as their usr- id; an API key's row keeps its client id, as Render's log names the key (ADR020, w37/m948)"},
	"audit/graphql.go:actorId":                       personField{how: "exception", reason: "a person reads as their usr- id; an API key's row keeps its client id, as Render's log names the key (ADR020, w37/m948)"},
	"deploys/graphql.go:canceledBy":                  personField{how: "person", reason: "a {id, email} user object resolved by core.ResolveUserRefs"},
	"events/graphql.go:canceledBy":                   personField{how: "person", reason: "a {id, email} user object resolved by core.ResolveUserRefs"},
	"events/graphql.go:actor":                        notPerson("the suspender's kind, not a person"),
	"events/graphql.go:suspendedByUser":              personField{how: "person", reason: "a {id, email} user object resolved by core.ResolveUserRefs"},
	"events/graphql.go:resumedByUser":                personField{how: "person", reason: "a {id, email} user object resolved by core.ResolveUserRefs"},
	"events/graphql.go:triggeredByUser":              personField{how: "person", reason: "a {id, email} user object resolved by core.ResolveUserRefs"},
	"members/graphql.go:userId":                      person,
	"members/organizations_api.go:userId":            person,
	"sandbox/credentials_surfaces.go:updatedBy":      person,
	"sandbox/graphql.go:owner":                       person,
	"sandbox/graphql.go:userId":                      person,
	"secrets/graphql.go:managedBy":                   notPerson("core.ManagedByBlueprint, a manager kind"),
	"webhooks/graphql.go:createdBy":                  person,
	"workspaces/graphql.go:userId":                   person,
	"apps/custom_domain_eligibility.go:owner":        notPerson("a workspace (ownerGQLType), not a person"),
	"rendertest/sources.go:owner":                    notPerson("a placeholder workspace the SDK corpus fills a fixture's missing owner with (w22/m987), test support"),
}

// personFieldsFound walks the backend's non-test sources, skipping store.
func personFieldsFound(t *testing.T) (wire, gql map[string]bool) {
	t.Helper()
	wire, gql = map[string]bool{}, map[string]bool{}
	fset := token.NewFileSet()
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "store" || d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, "../"))
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.TypeSpec:
				st, ok := n.Type.(*ast.StructType)
				if !ok {
					return true
				}
				for _, f := range st.Fields.List {
					name := jsonName(f)
					if !personFieldNames[name] || !stringTyped(f.Type) {
						continue
					}
					for _, id := range f.Names {
						wire[file.Name.Name+"."+n.Name.Name+"."+id.Name] = true
					}
				}
			case *ast.KeyValueExpr:
				if lit, ok := n.Key.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if name, _ := strconv.Unquote(lit.Value); personFieldNames[name] {
						gql[rel+":"+name] = true
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return wire, gql
}

func jsonName(f *ast.Field) string {
	if f.Tag == nil {
		return ""
	}
	tag, _ := strconv.Unquote(f.Tag.Value)
	name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
	return name
}

func stringTyped(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "string"
}

func checkPersonFields(t *testing.T, kind string, found map[string]bool, listed map[string]personField) {
	t.Helper()
	var missing, stale []string
	for key := range found {
		if _, ok := listed[key]; !ok {
			missing = append(missing, key)
		}
	}
	for key, f := range listed {
		if !found[key] {
			stale = append(stale, key)
		}
		if f.how != "person" && f.reason == "" {
			t.Errorf("%s %s is %q with no reason: write why it is not resolved to a usr- id", kind, key, f.how)
		}
	}
	sort.Strings(missing)
	sort.Strings(stale)
	for _, key := range missing {
		t.Errorf("%s %s has a person-shaped name and is not in the person-field list: resolve it at the read boundary through core.PersonUserIDs or core.ActorIDs (an API key reads as its creator, a person as their usr- id, anyone else as empty) and list it in internal/core/person_fields_guard_test.go; if it names no person, list it with the reason", kind, key)
	}
	for _, key := range stale {
		t.Errorf("%s %s is listed in the person-field list but no longer exists: remove it", kind, key)
	}
}

func TestEveryPersonFieldIsListed(t *testing.T) {
	wire, gql := personFieldsFound(t)
	checkPersonFields(t, "wire field", wire, wireFields)
	checkPersonFields(t, "GraphQL field", gql, gqlFields)
}

// TestPersonFieldGuardSeesAPlantedField proves the scan finds a new field: it
// parses a type that adds a CreatedBy string and checks the walk reports it.
func TestPersonFieldGuardSeesAPlantedField(t *testing.T) {
	src := "package planted\ntype View struct {\n\tCreatedBy string `json:\"createdBy\"`\n\tNote string `json:\"note\"`\n\tIDs []string `json:\"updatedBy\"`\n}\n"
	file, err := parser.ParseFile(token.NewFileSet(), "planted.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	ast.Inspect(file, func(n ast.Node) bool {
		if st, ok := n.(*ast.StructType); ok {
			for _, f := range st.Fields.List {
				if personFieldNames[jsonName(f)] && stringTyped(f.Type) {
					seen = append(seen, f.Names[0].Name)
				}
			}
		}
		return true
	})
	if !slices.Equal(seen, []string{"CreatedBy"}) {
		t.Fatalf("planted view reported %v, want [CreatedBy]", seen)
	}
}
