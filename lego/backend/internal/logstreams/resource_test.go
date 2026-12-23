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

package logstreams

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestEachOverrideNamesItsResource: Render's Overrides table shows each row's
// resource by name, read from logStreamSettings' `resource {id name type
// subtype}` (docs/render-artifacts/observability-page.md), so bex's list names
// a service, a cron job, a Postgres, its read replica (by the replica's own
// name, which a rename changes while its key and id stay, w6/340) and a Key
// Value. A row whose resource is gone, or is another workspace's, names
// nothing and is not listed, as no row of Render's is (w22/081).
func TestEachOverrideNamesItsResource(t *testing.T) {
	svc, st, _ := newTest("scale")
	ctx := as("admin")
	// The replica renamed to a free-form label: its key keeps its id.
	var db appv1alpha1.Database
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: testWS, Name: testDB}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.ReadReplicas[0] = appv1alpha1.DatabaseReadReplica{Name: "Analytics EU", Key: "read-replica"}
	if err := svc.Client.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	const (
		testCron = "crn-aaaaaaaaaaaaaaaaaaaa"
		testKV   = "red-aaaaaaaaaaaaaaaaaaaa"
	)
	cron := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "nightly", Namespace: testWS, Labels: map[string]string{core.LabelTenant: testWS, core.LabelAppID: testCron, core.LabelServiceName: "nightly"}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob},
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: testKV, Namespace: testWS, Labels: map[string]string{core.LabelTenant: testWS}},
		Spec:       appv1alpha1.KeyValueSpec{Name: "cache"},
	}
	for _, obj := range []client.Object{cron, kv} {
		if err := svc.Client.Create(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{testSrv, testCron, testDB, testReplica, testKV} {
		if _, err := svc.PutResource(ctx, id, ResourceInput{Setting: SettingDrop}); err != nil {
			t.Fatalf("PUT drop for %s: %v", id, err)
		}
	}
	// Rows no resource of the workspace answers to: a deleted service's and
	// Key Value's, written before deletes removed them, and one naming
	// another workspace's Postgres.
	for _, id := range []string{"srv-gonegonegonegonegone", "red-gonegonegonegonegone", otherDB} {
		st.rows[testWS+"/"+id] = store.LogStreamSetting{WorkspaceID: testWS, ResourceID: id, Setting: SettingDrop}
	}

	want := map[string]Resource{
		testSrv:     {ID: testSrv, Name: "web", Type: ResourceServer, Subtype: "web"},
		testCron:    {ID: testCron, Name: "nightly", Type: ResourceCronJob},
		testDB:      {ID: testDB, Name: "main-db", Type: ResourcePostgres},
		testReplica: {ID: testReplica, Name: "Analytics EU", Type: ResourcePostgres},
		testKV:      {ID: testKV, Name: "cache", Type: ResourceRedis},
	}
	list, err := svc.ListResources(ctx, testWS)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Resource{}
	for _, v := range list {
		if v.Resource.ID != v.ResourceID {
			t.Errorf("row %s names resource %+v", v.ResourceID, v.Resource)
		}
		got[v.ResourceID] = v.Resource
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("listed resources = %+v\nwant %+v", got, want)
	}

	// GraphQL, as the dashboard reads it: subtype is null but for a SERVER.
	res := gqlDo(t, svc, ctx, `{logStreamSettings(ownerId:"`+testWS+`"){overrides{resourceId resource{id name type subtype}}}}`)
	if len(res.Errors) != 0 {
		t.Fatal(res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	var body struct {
		LogStreamSettings struct {
			Overrides []struct {
				ResourceID string
				Resource   struct {
					ID, Name, Type string
					Subtype        *string
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if n := len(body.LogStreamSettings.Overrides); n != len(want) {
		t.Fatalf("GraphQL lists %d overrides, want %d: %s", n, len(want), raw)
	}
	for _, o := range body.LogStreamSettings.Overrides {
		w := want[o.ResourceID]
		sub := ""
		if o.Resource.Subtype != nil {
			sub = *o.Resource.Subtype
			if sub == "" {
				t.Errorf("%s: subtype is an empty string, want null", o.ResourceID)
			}
		}
		if (Resource{ID: o.Resource.ID, Name: o.Resource.Name, Type: o.Resource.Type, Subtype: sub}) != w {
			t.Errorf("GraphQL resource of %s = %+v, want %+v", o.ResourceID, o.Resource, w)
		}
	}
}
