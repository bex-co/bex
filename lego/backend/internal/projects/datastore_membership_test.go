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
package projects

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func membershipFixture(t *testing.T) (*Service, client.Client) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	var objects []client.Object
	for _, member := range []struct{ name, tenant, project, environment string }{
		{"member", "tea-a", "prj-1", "env-member"},
		{"other", "tea-a", "prj-2", "env-other"},
		{"foreign", "tea-b", "prj-1", "env-member"},
	} {
		meta := metav1.ObjectMeta{Name: member.name, Namespace: "default", Labels: map[string]string{
			core.LabelTenant: member.tenant, core.LabelProject: member.project, core.LabelEnvironment: member.environment,
		}}
		objects = append(objects,
			&appv1alpha1.Database{ObjectMeta: meta, Spec: appv1alpha1.DatabaseSpec{
				IPAllowList:            []appv1alpha1.IPAllowEntry{{CIDR: "192.0.2.0/24", Description: "resource rule"}},
				EnvironmentIPAllowList: []string{"10.0.0.0/8"},
			}},
			&appv1alpha1.KeyValue{ObjectMeta: *meta.DeepCopy(), Spec: appv1alpha1.KeyValueSpec{
				IPAllowList:            []appv1alpha1.IPAllowEntry{{CIDR: "192.0.2.0/24", Description: "resource rule"}},
				EnvironmentIPAllowList: []string{"10.0.0.0/8"},
			}},
		)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
	base := &core.Base{Authz: allowChecker{}, Client: cl, Namespace: "default"}
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a"}, store.Project{ID: "prj-2", TenantID: "tea-a"})
	return &Service{Base: base, Store: st, Databases: &postgres.Service{Base: base}, KeyValues: &keyvalue.Service{Base: base}}, cl
}

func snapshotMembershipResources(t *testing.T, cl client.Client) []client.Object {
	t.Helper()
	var out []client.Object
	for _, name := range []string{"member", "other", "foreign"} {
		for _, obj := range []client.Object{&appv1alpha1.Database{}, &appv1alpha1.KeyValue{}} {
			if err := cl.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: name}, obj); err != nil {
				t.Fatal(err)
			}
			out = append(out, obj)
		}
	}
	return out
}

func TestDatastoreMembershipRejectsInvalidReplacementBeforeWrites(t *testing.T) {
	for _, kind := range []string{"postgres", "keyvalue"} {
		for _, invalid := range []string{"missing", "foreign", ""} {
			for _, mixed := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/id=%q/mixed=%t", kind, invalid, mixed), func(t *testing.T) {
					svc, cl := membershipFixture(t)
					before := snapshotMembershipResources(t, cl)
					set := svc.SetDatabases
					if kind == "keyvalue" {
						set = svc.SetKeyValues
					}
					wanted := []string{invalid}
					if mixed {
						wanted = append([]string{"other"}, wanted...)
					}
					_, err := set(ctxAs("user-a"), "prj-1", wanted)
					if !errors.Is(err, core.ErrForbidden) {
						t.Errorf("invalid replacement error=%v, want forbidden", err)
					} else {
						wantIdx := 0
						if mixed {
							wantIdx = 1
						}
						list := map[string]string{"postgres": "databaseIds", "keyvalue": "keyValueIds"}[kind]
						if want := fmt.Sprintf("forbidden: %s[%d] does not belong to workspace %q", list, wantIdx, "tea-a"); err.Error() != want {
							t.Errorf("error=%q, want non-disclosing refusal %q", err, want)
						}
						if invalid != "" && strings.Contains(err.Error(), invalid) {
							t.Errorf("error=%q echoed untrusted id %q", err, invalid)
						}
					}
					if got := snapshotMembershipResources(t, cl); !reflect.DeepEqual(got, before) {
						t.Error("invalid replacement changed existing datastore labels, rules, or metadata")
					}
				})
			}
		}
	}
}

func TestDatastoreMembershipAuthorizedEmptyReplacementClears(t *testing.T) {
	for _, kind := range []string{"postgres", "keyvalue"} {
		t.Run(kind, func(t *testing.T) {
			svc, cl := membershipFixture(t)
			before := snapshotMembershipResources(t, cl)
			set := svc.SetDatabases
			if kind == "keyvalue" {
				set = svc.SetKeyValues
			}
			if _, err := set(ctxAs("user-a"), "prj-1", nil); err != nil {
				t.Fatal(err)
			}
			got := snapshotMembershipResources(t, cl)
			for i, previous := range before {
				_, postgres := previous.(*appv1alpha1.Database)
				target := previous.GetName() == "member" && (postgres == (kind == "postgres"))
				if !target {
					if !reflect.DeepEqual(got[i], previous) {
						t.Errorf("empty replacement changed unrelated resource %T %s", previous, previous.GetName())
					}
					continue
				}
				want := previous.DeepCopyObject().(client.Object)
				delete(want.GetLabels(), core.LabelEnvironment)
				delete(want.GetLabels(), core.LabelProject)
				switch obj := want.(type) {
				case *appv1alpha1.Database:
					obj.Spec.EnvironmentIPAllowList = nil
				case *appv1alpha1.KeyValue:
					obj.Spec.EnvironmentIPAllowList = nil
				}
				// Placement writes advance these two fields; all resource state must match.
				want.SetResourceVersion(got[i].GetResourceVersion())
				annotations := want.GetAnnotations()
				if annotations == nil {
					annotations = map[string]string{}
				}
				annotations[resourcemeta.UpdatedAtAnnotation] = got[i].GetAnnotations()[resourcemeta.UpdatedAtAnnotation]
				if _, kv := want.(*appv1alpha1.KeyValue); kv {
					// Dropping the environment's rules restarts no Key Value (w4/451).
					annotations["app.bex.co/restart-free-generation"] = strconv.FormatInt(previous.GetGeneration()+1, 10)
				}
				want.SetAnnotations(annotations)
				if !reflect.DeepEqual(got[i], want) {
					t.Errorf("empty replacement failed to clear membership while preserving own rules: got=%+v want=%+v", got[i], want)
				}
			}
		})
	}
}

// w31/481: admitting a Postgres or Key Value CR already in one of the project's
// own environments (repairing missing/stale LabelProject) must NOT demand an
// environment exit guard and must preserve LabelEnvironment,
// LabelNetworkIsolation, and Spec.EnvironmentIPAllowList.
func TestDatastoreMembershipAdmittedNewcomerPreservesEnvironmentSecurityControls(t *testing.T) {
	for _, kind := range []string{"postgres", "keyvalue"} {
		t.Run(kind, func(t *testing.T) {
			scheme := runtime.NewScheme()
			if err := appv1alpha1.AddToScheme(scheme); err != nil {
				t.Fatal(err)
			}
			meta := metav1.ObjectMeta{Name: "drifted", Namespace: "default", Labels: map[string]string{
				core.LabelTenant:           "tea-a",
				core.LabelEnvironment:      "env-protected",
				core.LabelNetworkIsolation: "env-protected",
			}}
			db := &appv1alpha1.Database{ObjectMeta: meta, Spec: appv1alpha1.DatabaseSpec{
				IPAllowList:            []appv1alpha1.IPAllowEntry{{CIDR: "192.0.2.0/24", Description: "own"}},
				EnvironmentIPAllowList: []string{"10.0.0.0/8"},
			}}
			kv := &appv1alpha1.KeyValue{ObjectMeta: *meta.DeepCopy(), Spec: appv1alpha1.KeyValueSpec{
				IPAllowList:            []appv1alpha1.IPAllowEntry{{CIDR: "192.0.2.0/24", Description: "own"}},
				EnvironmentIPAllowList: []string{"10.0.0.0/8"},
			}}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, kv).Build()
			base := &core.Base{Authz: allowChecker{}, Client: cl, Namespace: "default"}
			st := withEnvironments(
				newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a"}),
				store.Environment{ID: "env-protected", ProjectID: "prj-1", TenantID: "tea-a", ProtectedStatus: core.ProtectedStatusProtected, NetworkIsolationEnabled: true},
			)
			exitCalledWith := []string{}
			exitGuard := core.ExitGuardLoader(func(_ context.Context, _ string) (core.EnvironmentExitGuard, error) {
				return func(envIDs ...string) error {
					exitCalledWith = append(exitCalledWith, envIDs...)
					if len(envIDs) > 0 {
						return core.PlacementRefusal(envIDs[0], core.ErrForbidden)
					}
					return nil
				}, nil
			})
			svc := &Service{
				Base:       base,
				Store:      st,
				Databases:  &postgres.Service{Base: base},
				KeyValues:  &keyvalue.Service{Base: base},
				ExitGuards: exitGuard,
			}

			var err error
			if kind == "postgres" {
				_, err = svc.SetDatabases(ctxAs("user-a"), "prj-1", []string{"drifted"})
			} else {
				_, err = svc.SetKeyValues(ctxAs("user-a"), "prj-1", []string{"drifted"})
			}
			if err != nil {
				t.Fatalf("admitting newcomer in own environment failed: %v (exit called with %v)", err, exitCalledWith)
			}
			if len(exitCalledWith) != 0 {
				t.Fatalf("admitting newcomer already in project's environment invoked exit guard with %v", exitCalledWith)
			}

			if kind == "postgres" {
				var got appv1alpha1.Database
				if err := cl.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "drifted"}, &got); err != nil {
					t.Fatal(err)
				}
				if got.Labels[core.LabelProject] != "prj-1" || got.Labels[core.LabelEnvironment] != "env-protected" || got.Labels[core.LabelNetworkIsolation] != "env-protected" {
					t.Fatalf("postgres labels = %v, want prj-1 + env-protected + isolation preserved", got.Labels)
				}
				if !reflect.DeepEqual(got.Spec.EnvironmentIPAllowList, []string{"10.0.0.0/8"}) {
					t.Fatalf("postgres EnvironmentIPAllowList = %v, want [10.0.0.0/8]", got.Spec.EnvironmentIPAllowList)
				}
				// Dropping the member MUST still demand exit guard.
				if _, err := svc.SetDatabases(ctxAs("user-a"), "prj-1", []string{}); !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("dropping member without exit Admin = %v, want ErrForbidden", err)
				}
			} else {
				var got appv1alpha1.KeyValue
				if err := cl.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: "drifted"}, &got); err != nil {
					t.Fatal(err)
				}
				if got.Labels[core.LabelProject] != "prj-1" || got.Labels[core.LabelEnvironment] != "env-protected" || got.Labels[core.LabelNetworkIsolation] != "env-protected" {
					t.Fatalf("keyvalue labels = %v, want prj-1 + env-protected + isolation preserved", got.Labels)
				}
				if !reflect.DeepEqual(got.Spec.EnvironmentIPAllowList, []string{"10.0.0.0/8"}) {
					t.Fatalf("keyvalue EnvironmentIPAllowList = %v, want [10.0.0.0/8]", got.Spec.EnvironmentIPAllowList)
				}
				// Dropping the member MUST still demand exit guard.
				if _, err := svc.SetKeyValues(ctxAs("user-a"), "prj-1", []string{}); !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("dropping member without exit Admin = %v, want ErrForbidden", err)
				}
			}
		})
	}
}
