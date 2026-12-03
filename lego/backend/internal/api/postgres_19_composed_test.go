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
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPostgres19ThroughTheComposedServer: a Render client that names
// PostgreSQL 19 gets past the request gate and reads "19" back on create,
// retrieve and list (w3/m748). Render's pinned public OpenAPI still lists
// postgresVersion as 11 through 18, behind its own changelog, docs and
// Blueprint schema, so the request gate must not hold the body to that enum,
// and the three responses are the allowlist's PostgreSQL 19 row.
func TestPostgres19ThroughTheComposedServer(t *testing.T) {
	base := &core.Base{
		Client:    fakeClient(),
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})

	w := do(t, h, http.MethodPost, "/v1/postgres", testToken, `{"name":"pg19","ownerId":"tea-cli","plan":"free","version":"19"}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create on 19 = %d: %s", w.Code, w.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	id, _ := created["id"].(string)
	if created["version"] != "19" || id == "" {
		t.Fatalf("create answered %s, want version 19 and an id", w.Body.String())
	}

	w = do(t, h, http.MethodGet, "/v1/postgres/"+id, testToken, "")
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != http.StatusOK || got["version"] != "19" {
		t.Fatalf("retrieve = %d %s, want version 19", w.Code, w.Body.String())
	}

	w = do(t, h, http.MethodGet, "/v1/postgres?ownerId=tea-cli", testToken, "")
	var list []map[string]map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &list)
	if w.Code != http.StatusOK || len(list) != 1 || list[0]["postgres"]["version"] != "19" {
		t.Fatalf("list = %d %s, want the one database on version 19", w.Code, w.Body.String())
	}

	// A version bex does not offer is refused by the service, by name, with
	// the list ending at 19; the gate's enum never answers for it.
	w = do(t, h, http.MethodPost, "/v1/postgres", testToken, `{"name":"pg20","ownerId":"tea-cli","plan":"free","version":"20"}`)
	var refused map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &refused)
	if w.Code != http.StatusBadRequest || refused["message"] != postgres.UnsupportedVersionMessage("20") {
		t.Fatalf("create on 20 = %d %s, want 400 %q", w.Code, w.Body.String(), postgres.UnsupportedVersionMessage("20"))
	}

	// An existing database is not upgraded to 19 in place: the gate lets the
	// PATCH through, and the Service answers its one sentence.
	w = do(t, h, http.MethodPost, "/v1/postgres", testToken, `{"name":"pg18","ownerId":"tea-cli","plan":"basic-256mb"}`)
	var on18 map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &on18)
	if w.Code != http.StatusCreated || on18["version"] != "18" {
		t.Fatalf("create with no version = %d %s, want version 18", w.Code, w.Body.String())
	}
	// The operator reports the running major; the fake cluster has none.
	var all appv1alpha1.DatabaseList
	if err := base.Client.List(context.Background(), &all); err != nil {
		t.Fatal(err)
	}
	var live appv1alpha1.Database
	for _, d := range all.Items {
		if d.Name == on18["id"] {
			live = d
		}
	}
	key := client.ObjectKeyFromObject(&live)
	live.Status.CurrentVersion, live.Status.Phase = "18", appv1alpha1.DBPhaseReady
	if err := base.Client.Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
	w = do(t, h, http.MethodPatch, "/v1/postgres/"+live.Name, testToken, `{"version":"19"}`)
	_ = json.Unmarshal(w.Body.Bytes(), &refused)
	if w.Code != http.StatusBadRequest || refused["message"] != postgres.UpgradeBeyondInPlaceMessage("18", "19") {
		t.Fatalf("upgrade to 19 = %d %s, want 400 %q", w.Code, w.Body.String(), postgres.UpgradeBeyondInPlaceMessage("18", "19"))
	}
	if err := base.Client.Get(context.Background(), key, &live); err != nil || live.Spec.Version != "18" {
		t.Fatalf("the refused upgrade left spec.version %q (err %v), want 18", live.Spec.Version, err)
	}
}
