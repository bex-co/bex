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
	"reflect"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestTerraformProviderTelemetryReplay replays, through the composed server,
// the request bodies Render's Terraform provider sends for render_log_stream,
// log_stream_override and render_metrics_stream, and asserts the status codes
// and fields Render answered in the provider's own recordings
// (render-oss/terraform-provider-render v1.9.2, 49d7c48f0, the commit
// scripts/terraform-provider-verify.sh pins):
//
//   - logstreams/resource/testdata/log_streams_resource_cassette.yaml
//   - postgres/datasource/testdata/postgres_datasource_cassette.yaml (a
//     Postgres and its read replica, each {"setting":"drop"})
//   - metricstream/resource/testdata/metric_streams_resource_cassette.yaml
//
// Only the bodies and fields are copied, never Render's ids; the metrics URL
// is an address literal so the write-time check resolves nothing (w22/m1041).
func TestTerraformProviderTelemetryReplay(t *testing.T) {
	const ws = "tea-conform"
	svcID := ids.New(ids.Service)
	app := conformApp("web", svcID)
	app.Labels[core.LabelTenant] = ws
	db := conformDatabase(ids.New(ids.Postgres))
	db.Labels = map[string]string{core.LabelTenant: ws}
	db.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "read-replica"}}
	kv := conformKeyValue(ids.New(ids.KeyValue))
	kv.Labels = map[string]string{core.LabelTenant: ws}

	h, _ := serverWith(t,
		&core.Base{
			Client:    fakeClient(app, db, kv),
			Namespace: "default",
			Workspace: fakeWorkspace{"client-1": ws},
			// Stream writes take the export class: a key with a recorded creator.
			KeyCreators: coretest.KeyCreators{"client-1": "user-1"},
			Clock:       func() time.Time { return conformEpoch },
			Plans:       core.WorkspacePlanFunc(func(context.Context, string) (string, error) { return store.PlanScale, nil }),
		},
		Deps{
			Secrets: newMemSecretStore(), LogStreamStore: newConformLogStreamStore(),
			MetricsStreamStore: &conformMetricsStreamStore{rows: map[string]store.MetricsStreamSetting{}},
			Region:             "fsn1", DashboardURL: "https://dashboard.bex.co",
		},
	)
	expect := func(method, path, body string, status int, want map[string]any) {
		t.Helper()
		rec := conformDo(t, h, method, path, body, status)
		if want == nil {
			return
		}
		var got map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, rec.Body.String())
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s %s = %v, want Render's recorded %v", method, path, got, want)
		}
	}

	// render_log_stream { preview = "drop" }: no stream stored yet.
	owner := "/v1/logs/streams/owner/" + ws
	ownerWant := map[string]any{"endpoint": "", "ownerId": ws, "preview": "drop"}
	expect(http.MethodPut, owner, `{"endpoint":"","preview":"drop","token":""}`, http.StatusOK, ownerWant)
	expect(http.MethodGet, owner, "", http.StatusOK, ownerWant)
	expect(http.MethodDelete, owner, "", http.StatusNoContent, nil)

	// log_stream_override = { setting = "drop" } on a service, a Key Value, a
	// Postgres and its read replica. The provider reads a 404 as no override
	// (common.GetLogStreamOverrides).
	for _, id := range []string{svcID, kv.Name, db.Name, core.ReadReplicaID(db.Name, "read-replica")} {
		path := "/v1/logs/streams/resource/" + id
		want := map[string]any{"endpoint": "", "resourceId": id, "setting": "drop"}
		expect(http.MethodGet, path, "", http.StatusNotFound, nil)
		expect(http.MethodPut, path, `{"setting":"drop"}`, http.StatusOK, want)
		expect(http.MethodGet, path, "", http.StatusOK, want)
		expect(http.MethodDelete, path, "", http.StatusNoContent, nil)
		expect(http.MethodGet, path, "", http.StatusNotFound, nil)
	}

	// render_metrics_stream: the answer carries no token.
	metrics := "/v1/metrics-stream/" + ws
	metricsWant := map[string]any{"ownerId": ws, "provider": "CUSTOM", "url": "https://8.8.8.8"}
	expect(http.MethodPut, metrics, `{"provider":"CUSTOM","token":"my-token","url":"https://8.8.8.8"}`, http.StatusOK, metricsWant)
	expect(http.MethodGet, metrics, "", http.StatusOK, metricsWant)
	expect(http.MethodDelete, metrics, "", http.StatusNoContent, nil)
}
