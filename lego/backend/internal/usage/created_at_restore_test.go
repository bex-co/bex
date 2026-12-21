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

package usage

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/id/idtest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/467: a datastore an etcd restore re-applied is metered from the
// creation its id records, live and once retired, not from the restore.
func TestRestoredDatastoreIsMeteredFromItsIDsCreation(t *testing.T) {
	minted := time.Date(2026, 11, 10, 10, 33, 12, 0, time.UTC)
	restored := metav1.NewTime(time.Date(2026, 12, 18, 9, 24, 10, 0, time.UTC))
	meta := func(k ids.Kind) metav1.ObjectMeta {
		return metav1.ObjectMeta{
			Name: idtest.At(k, minted), Namespace: "tea-ds", CreationTimestamp: restored,
			Labels: map[string]string{core.LabelTenant: "tea-ds"},
		}
	}
	db := &appv1alpha1.Database{ObjectMeta: meta(ids.Postgres), Spec: appv1alpha1.DatabaseSpec{Plan: "basic-256mb"}}
	kv := &appv1alpha1.KeyValue{ObjectMeta: meta(ids.KeyValue), Spec: appv1alpha1.KeyValueSpec{Plan: "starter"}}
	scheme := runtime.NewScheme()
	_ = appv1alpha1.AddToScheme(scheme)
	svc := &Service{Base: &core.Base{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(db, kv).Build()}}

	entries, err := svc.listDatastores(context.Background())
	if err != nil || len(entries) != 2 {
		t.Fatalf("listDatastores = %+v, %v; want both", entries, err)
	}
	for _, e := range entries {
		if !e.CreatedAt.Equal(minted) {
			t.Errorf("live %s CreatedAt = %s, want its id's %s", e.ID, e.CreatedAt, minted)
		}
	}
	for _, obj := range []client.Object{db, kv} {
		if r, ok := store.RetiredDatastoreFor(obj); !ok || !r.CreatedAt.Equal(minted) {
			t.Errorf("retired %s CreatedAt = %s (ok=%v), want its id's %s", obj.GetName(), r.CreatedAt, ok, minted)
		}
	}
}
