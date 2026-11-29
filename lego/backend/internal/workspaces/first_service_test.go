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
package workspaces

import (
	"context"
	"errors"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// firstServiceFake is fakeStore with migration 0358's column.
type firstServiceFake struct {
	*fakeStore
	created map[string]bool
	readErr error
}

func (f *firstServiceFake) FirstServiceCreated(_ context.Context, id string) (bool, error) {
	return f.created[id], f.readErr
}

func (f *firstServiceFake) mark(_ context.Context, id string) error {
	f.created[id] = true
	return nil
}

func firstServiceSvc(t *testing.T) (*Service, client.Client, *firstServiceFake, string) {
	t.Helper()
	st := &firstServiceFake{fakeStore: newFakeStore(), created: map[string]bool{}}
	svc, cl := limitsSvc(t, st)
	svc.MarkFirstServiceCreated = st.mark
	w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
	if err != nil {
		t.Fatal(err)
	}
	return svc, cl, st, w.ID
}

// The record answers on its own once it is true: a workspace that deleted
// everything still answers true.
func TestFirstServiceCreationCompletedAnswersTheRecord(t *testing.T) {
	svc, _, st, id := firstServiceSvc(t)
	if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err != nil || got {
		t.Fatalf("a workspace that created nothing = %v, %v; want false", got, err)
	}
	if st.created[id] {
		t.Fatal("reading a workspace that holds nothing recorded a first service")
	}
	st.created[id] = true
	if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err != nil || !got {
		t.Fatalf("a recorded workspace that holds nothing = %v, %v; want true", got, err)
	}
}

// A create whose own record did not land (the store was down, or the replica
// was on the previous release) is recorded by the next read, so deleting the
// resource afterwards does not make the workspace new again.
func TestFirstServiceCreationCompletedRecordsAResourceItFinds(t *testing.T) {
	buildSource := func(id string) client.Object {
		a := appObj("shared", id)
		a.Spec.Type = appv1alpha1.TypeBuildSource
		return a
	}
	for name, tc := range map[string]struct {
		resource func(workspaceID string) client.Object
		want     bool
	}{
		"a service":                     {func(id string) client.Object { return appObj("web", id) }, true},
		"a Postgres":                    {func(id string) client.Object { return dbObj("pg", id) }, true},
		"a Key Value":                   {func(id string) client.Object { return kvObj("kv", id) }, true},
		"a build source":                {buildSource, false},
		"another workspace's service":   {func(string) client.Object { return appObj("web", "tea-other") }, false},
		"another workspace's Postgres":  {func(string) client.Object { return dbObj("pg", "tea-other") }, false},
		"another workspace's Key Value": {func(string) client.Object { return kvObj("kv", "tea-other") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, cl, st, id := firstServiceSvc(t)
			resource := tc.resource(id)
			seedActive(t, cl, resource)
			if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err != nil || got != tc.want {
				t.Fatalf("holding %s = %v, %v; want %v", name, got, err, tc.want)
			}
			if st.created[id] != tc.want {
				t.Fatalf("recorded = %v, want %v", st.created[id], tc.want)
			}
			if err := cl.Delete(context.Background(), resource); err != nil {
				t.Fatal(err)
			}
			if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err != nil || got != tc.want {
				t.Fatalf("after deleting %s = %v, %v; want %v", name, got, err, tc.want)
			}
		})
	}

	t.Run("a service still being deleted", func(t *testing.T) {
		svc, cl, st, id := firstServiceSvc(t)
		seedTerminating(t, cl, appObj("web", id))
		if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err != nil || !got || !st.created[id] {
			t.Fatalf("= %v, %v, recorded %v; want true and recorded", got, err, st.created[id])
		}
	})
}

// "Not completed" is what makes the dashboard create a project, so anything
// that cannot be read is an error, never false.
func TestFirstServiceCreationCompletedNeverGuessesFalse(t *testing.T) {
	fail := func(t *testing.T, svc *Service, id string) {
		t.Helper()
		if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err == nil {
			t.Fatalf("= %v, want an error", got)
		}
	}
	t.Run("the record", func(t *testing.T) {
		svc, _, st, id := firstServiceSvc(t)
		st.readErr = errors.New("the store is down")
		fail(t, svc, id)
	})
	t.Run("no store", func(t *testing.T) {
		st := newFakeStore()
		svc, _ := limitsSvc(t, st)
		w, err := svc.Create(ctxAs("user-a"), "acme", "hobby")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), w.ID); !errors.Is(err, core.ErrWorkspacesUnavailable) {
			t.Fatalf("a store without the record = %v, want ErrWorkspacesUnavailable", err)
		}
	})
	for _, list := range []client.ObjectList{&appv1alpha1.AppList{}, &appv1alpha1.DatabaseList{}, &appv1alpha1.KeyValueList{}} {
		kind := listKind(list)
		t.Run("the cluster's "+kind, func(t *testing.T) {
			svc, cl, st, id := firstServiceSvc(t)
			svc.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
				List: func(ctx context.Context, c client.WithWatch, l client.ObjectList, opts ...client.ListOption) error {
					if listKind(l) == kind {
						return errors.New("the API server is down")
					}
					return c.List(ctx, l, opts...)
				},
			})
			fail(t, svc, id)
			if st.created[id] {
				t.Fatal("a failed read recorded a first service")
			}

			// What another list finds settles it, whichever one failed.
			found := client.Object(dbObj("pg", id))
			if kind == "databases" {
				found = appObj("web", id)
			}
			seedActive(t, cl, found)
			if got, err := svc.FirstServiceCreationCompleted(ctxAs("user-a"), id); err != nil || !got || !st.created[id] {
				t.Fatalf("with the %s unreadable and another resource found = %v, %v, recorded %v; want true and recorded", kind, got, err, st.created[id])
			}
		})
	}
}

func listKind(l client.ObjectList) string {
	switch l.(type) {
	case *appv1alpha1.AppList:
		return "services"
	case *appv1alpha1.DatabaseList:
		return "databases"
	case *appv1alpha1.KeyValueList:
		return "key values"
	}
	return "other"
}
