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

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestADeletedServiceOrKeyValueTakesItsLogStreamOverride: deleting a service
// or a Key Value through the composed server removes its log stream override
// and its token, so neither GET /v1/logs/streams/resource nor
// logStreamSettings lists it, as on Render (w22/081). Before the delete both
// name each resource, the way the Observability page reads them.
func TestADeletedServiceOrKeyValueTakesItsLogStreamOverride(t *testing.T) {
	const ws = "tea-conform"
	svcID := ids.New(ids.Service)
	app := conformApp("web", svcID)
	app.Labels[core.LabelTenant] = ws
	kv := conformKeyValue(ids.New(ids.KeyValue))
	kv.Labels = map[string]string{core.LabelTenant: ws}
	kv.Spec.Name = "cache"
	db := conformDatabase(ids.New(ids.Postgres))
	db.Labels = map[string]string{core.LabelTenant: ws}
	db.Spec.Name = "main-db"
	secrets := newMemSecretStore()
	settings := newConformLogStreamStore()

	h, _ := serverWith(t,
		&core.Base{
			Client:    fakeClient(app, kv, db),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			// Stream writes take the export class: a key with a recorded creator.
			KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
			Clock:       func() time.Time { return conformEpoch },
			Plans:       core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanScale, nil }),
		},
		Deps{Secrets: secrets, LogStreamStore: settings, Region: "fsn1", DashboardURL: "https://dashboard.bex.co"},
	)
	listed := func() []string {
		t.Helper()
		var rows []struct{ ResourceID string }
		rec := conformDo(t, h, http.MethodGet, "/v1/logs/streams/resource?ownerId="+ws, "", http.StatusOK)
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.ResourceID)
		}
		return out
	}
	named := func() string {
		t.Helper()
		data, _ := json.Marshal(gql(t, h, `{logStreamSettings(ownerId:"`+ws+`"){overrides{resource{id name type subtype}}}}`))
		return string(data)
	}

	for _, id := range []string{svcID, kv.Name} {
		conformDo(t, h, http.MethodPut, "/v1/logs/streams/resource/"+id, `{"setting":"send","endpoint":"8.8.8.8:6514","token":"tok"}`, http.StatusOK)
	}
	conformDo(t, h, http.MethodPut, "/v1/logs/streams/resource/"+db.Name, `{"setting":"drop"}`, http.StatusOK)
	if got := listed(); len(got) != 3 {
		t.Fatalf("listed before the deletes = %v, want three overrides", got)
	}
	for _, want := range []string{
		`{"id":"` + svcID + `","name":"web","subtype":"web","type":"SERVER"}`,
		`{"id":"` + kv.Name + `","name":"cache","subtype":null,"type":"REDIS"}`,
		`{"id":"` + db.Name + `","name":"main-db","subtype":null,"type":"POSTGRES"}`,
	} {
		if got := named(); !strings.Contains(got, want) {
			t.Errorf("logStreamSettings = %s, want a row naming %s", got, want)
		}
	}

	conformDo(t, h, http.MethodDelete, "/v1/services/"+svcID, "", http.StatusNoContent)
	conformDo(t, h, http.MethodDelete, "/v1/key-value/"+kv.Name, "", http.StatusNoContent)

	if got := listed(); len(got) != 1 || got[0] != db.Name {
		t.Errorf("listed after the deletes = %v, want only the Postgres's override", got)
	}
	if got := named(); strings.Contains(got, svcID) || strings.Contains(got, kv.Name) {
		t.Errorf("logStreamSettings after the deletes = %s, still names a deleted resource", got)
	}
	for _, id := range []string{svcID, kv.Name} {
		if _, ok := settings.rows[ws+"/"+id]; ok {
			t.Errorf("the deleted %s's override row survived", id)
		}
		for path := range secrets.m {
			if strings.Contains(path, id) {
				t.Errorf("the deleted %s's token survived at %s", id, path)
			}
		}
	}
}
