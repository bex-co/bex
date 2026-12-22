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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/320: render-sdk 1.16.0's PostgresPOSTInput takes Render's OpenAPI
// `default` text for a value, so a create_postgres that names neither the
// database nor its user sends databaseName and databaseUser as the string
// "randomly generated". Render's own validator refuses that string for both
// ("not a valid SQL identifier", "not a valid DB user name": its Blueprint
// validate, 2026-12-22) rather than generating names, so bex refuses the
// SDK's body by name too, writes nothing, and creates once both are named.
func TestRenderPythonSDKDefaultPostgresBodyIsRefusedByName(t *testing.T) {
	base := &core.Base{
		Client:    fakeClient(),
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})

	// PostgresPOSTInput(name, plan="free", owner_id, version="18").to_dict(),
	// with the two names the script may override.
	sdkBody := func(databaseName, databaseUser string) string {
		return fmt.Sprintf(`{"connectionPool":"none","databaseName":%q,"databaseUser":%q,"enableDiskAutoscaling":false,"enableHighAvailability":false,"name":"sdk-defaults","ownerId":"tea-cli","plan":"free","version":"18"}`,
			databaseName, databaseUser)
	}
	for _, c := range []struct{ databaseName, databaseUser, field string }{
		{"randomly generated", "randomly generated", "databaseName"},
		{"sdk_compat", "randomly generated", "databaseUser"},
	} {
		w := do(t, h, http.MethodPost, "/v1/postgres", testToken, sdkBody(c.databaseName, c.databaseUser))
		var got struct {
			ID      string         `json:"id"`
			Message string         `json:"message"`
			Params  map[string]any `json:"params"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != http.StatusBadRequest || got.ID != "bad_request" || got.Params["field"] != c.field ||
			!strings.HasPrefix(got.Message, c.field+" must start with a lowercase letter or underscore") {
			t.Errorf("SDK body with %q/%q = %d %s, want a 400 naming %s",
				c.databaseName, c.databaseUser, w.Code, w.Body.String(), c.field)
		}
	}
	var all appv1alpha1.DatabaseList
	if err := base.Client.List(context.Background(), &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Items) != 0 {
		t.Fatalf("a refused SDK body wrote %d databases", len(all.Items))
	}

	w := do(t, h, http.MethodPost, "/v1/postgres", testToken, sdkBody("sdk_compat", "sdk_compat"))
	var created map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &created)
	if w.Code != http.StatusCreated || created["databaseName"] != "sdk_compat" || created["databaseUser"] != "sdk_compat" {
		t.Fatalf("SDK body with both names = %d %s, want 201 with sdk_compat/sdk_compat", w.Code, w.Body.String())
	}
}
