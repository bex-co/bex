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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestAReadReplicaIsAnOverrideTarget: Render's Terraform provider reads and
// writes /logs/streams/resource/{replicaId} for every read replica
// (postgres/logstream.go, GetReplicaLogStreamOverrides), and Render answers
// {"setting":"drop"} with 200 for a primary and its replica alike
// (postgres_datasource_cassette.yaml, provider v1.9.2). A replica is
// authorized as its Postgres and keyed by its own id.
func TestAReadReplicaIsAnOverrideTarget(t *testing.T) {
	svc, st, _ := newTest("pro")
	ctx := as("admin")

	if _, err := svc.GetResource(ctx, testReplica); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("a replica with no override = %v, want not found (the provider's \"no override\")", err)
	}
	for _, id := range []string{testDB, testReplica} {
		got, err := svc.PutResource(ctx, id, ResourceInput{Setting: SettingDrop, Endpoint: str(""), Token: str("")})
		if err != nil || got.ResourceID != id || got.Setting != SettingDrop || got.OwnerID != testWS {
			t.Fatalf("PUT drop for %s = %+v, %v", id, got, err)
		}
	}
	if _, ok := st.rows[testWS+"/"+testReplica]; !ok {
		t.Fatalf("the replica's override is not keyed by its own id: %v", st.rows)
	}
	if read, err := svc.GetResource(ctx, testReplica); err != nil || read.ResourceID != testReplica || read.Setting != SettingDrop {
		t.Fatalf("GET the replica = %+v, %v", read, err)
	}
	if list, _ := svc.ListResources(ctx, testWS); len(list) != 2 {
		t.Fatalf("list = %+v, want the Postgres's and the replica's overrides", list)
	}
	if err := svc.DeleteResource(ctx, testReplica); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.GetResource(ctx, testReplica); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("a deleted replica override = %v, want not found", err)
	}
	if _, err := svc.GetResource(ctx, testDB); err != nil {
		t.Errorf("deleting the replica's override removed its Postgres's: %v", err)
	}

	// Through the REST and GraphQL adapters, as the provider and the
	// dashboard call them.
	if rec := restDo(svc, ctx, http.MethodPut, "/v1/logs/streams/resource/"+testReplica, `{"setting":"drop"}`); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"resourceId":"`+testReplica+`"`) {
		t.Errorf("REST PUT = %d %s", rec.Code, rec.Body.String())
	}
	if rec := restDo(svc, ctx, http.MethodGet, "/v1/logs/streams/resource/"+testReplica, ""); rec.Code != http.StatusOK {
		t.Errorf("REST GET = %d %s", rec.Code, rec.Body.String())
	}
	res := gqlDo(t, svc, ctx, `{logStreamSettings(ownerId:"`+testWS+`"){overrides{resourceId setting}}}`)
	if len(res.Errors) != 0 || !strings.Contains(fmt.Sprint(res.Data), testReplica) {
		t.Errorf("GraphQL settings = %v %v, want the replica's override", res.Data, res.Errors)
	}
	if res := gqlDo(t, svc, ctx, `mutation{deleteLogStreamSetting(ownerId:"`+testWS+`",resourceId:"`+testReplica+`")}`); len(res.Errors) != 0 {
		t.Errorf("GraphQL delete: %v", res.Errors)
	}
	if rec := restDo(svc, ctx, http.MethodDelete, "/v1/logs/streams/resource/"+testReplica, ""); rec.Code != http.StatusNotFound {
		t.Errorf("REST DELETE of a removed override = %d, want 404", rec.Code)
	}
	if res := gqlDo(t, svc, ctx, `mutation{updateLogStream(ownerId:"`+testWS+`",resourceId:"`+testReplica+`",setting:"drop"){overrides{resourceId}}}`); len(res.Errors) != 0 {
		t.Errorf("GraphQL update: %v", res.Errors)
	}
	if rec := restDo(svc, ctx, http.MethodDelete, "/v1/logs/streams/resource/"+testReplica, ""); rec.Code != http.StatusNoContent {
		t.Errorf("REST DELETE = %d %s", rec.Code, rec.Body.String())
	}
}

// TestAReplicaOverrideIsRefusedAsItsPostgresIs: a replica the Postgres does
// not have, and another workspace's replica, answer as a missing resource;
// the plan gates apply as for any resource.
func TestAReplicaOverrideIsRefusedAsItsPostgresIs(t *testing.T) {
	svc, _, _ := newTest("pro")
	ctx := as("admin")
	for _, id := range []string{testDB + "-ro-gone", "dpg-cccccccccccccccccccc-ro-read-replica"} {
		if _, err := svc.PutResource(ctx, id, ResourceInput{Setting: SettingDrop}); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("PUT for %s = %v, want not found", id, err)
		}
		if _, err := svc.GetResource(ctx, id); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("GET for %s = %v, want not found", id, err)
		}
	}
	other := otherDB + "-ro-read-replica"
	_, primaryErr := svc.PutResource(ctx, otherDB, ResourceInput{Setting: SettingDrop})
	_, replicaErr := svc.PutResource(ctx, other, ResourceInput{Setting: SettingDrop})
	if primaryErr == nil || replicaErr == nil || errors.Is(primaryErr, core.ErrNotFound) != errors.Is(replicaErr, core.ErrNotFound) ||
		errors.Is(primaryErr, core.ErrForbidden) != errors.Is(replicaErr, core.ErrForbidden) {
		t.Errorf("another workspace's replica = %v, want the refusal its Postgres gets (%v)", replicaErr, primaryErr)
	}
	if _, err := svc.GetResource(ctx, other); err == nil {
		t.Error("another workspace's replica override was read")
	}

	if _, err := svc.PutResource(ctx, testReplica, ResourceInput{Setting: SettingSend, Endpoint: str("other.example.com:6514")}); !isPlanRefusal(err) {
		t.Errorf("send for a replica on Pro = %v, want %s", err, core.PlanFeatureRequiredCode)
	}
	hobby, _, _ := newTest("hobby")
	if _, err := hobby.PutResource(ctx, testReplica, ResourceInput{Setting: SettingDrop}); !isPlanRefusal(err) {
		t.Errorf("drop for a replica on Hobby = %v, want %s", err, core.PlanFeatureRequiredCode)
	}
	if _, err := svc.PutResource(as("member"), testReplica, ResourceInput{Setting: SettingDrop}); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a member's PUT for a replica = %v, want forbidden", err)
	}
}

// TestOverrideRemoverTakesTokensAndRowsOfGoneResources: a deleted Postgres's
// and its replicas' overrides go with them (Render's provider: the replica's
// row "is cleaned up server-side as part of the postgres deletion path"), so a
// replica added again under the same name, and so the same id, starts with
// none. Absent overrides are no error.
func TestOverrideRemoverTakesTokensAndRowsOfGoneResources(t *testing.T) {
	svc, st, kv := newTest("scale")
	ctx := as("admin")
	if _, err := svc.PutResource(ctx, testDB, ResourceInput{Setting: SettingDrop}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutResource(ctx, testReplica, ResourceInput{Setting: SettingSend, Endpoint: str("o.example.com:6514"), Token: str("t")}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PutResource(ctx, testSrv, ResourceInput{Setting: SettingDrop}); err != nil {
		t.Fatal(err)
	}
	if err := (&OverrideRemover{Service: svc}).RemoveOverrides(context.Background(), testWS, testDB, testReplica, testDB+"-ro-never-set"); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.rows[testWS+"/"+testDB]; ok {
		t.Error("the deleted Postgres's override survived")
	}
	if _, ok := st.rows[testWS+"/"+testReplica]; ok {
		t.Error("the deleted replica's override survived")
	}
	if _, ok := kv.m[SecretPath(testWS, testReplica)]; ok {
		t.Error("the deleted replica's token survived in OpenBao")
	}
	if _, ok := st.rows[testWS+"/"+testSrv]; !ok {
		t.Error("another resource's override was removed")
	}
	for _, r := range []*OverrideRemover{nil, {}, {Service: &Service{}}} {
		if err := r.RemoveOverrides(context.Background(), testWS, testDB); err != nil {
			t.Errorf("an unconfigured remover = %v, want a no-op", err)
		}
	}
}

func isPlanRefusal(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.PlanFeatureRequiredCode
}
