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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/364: Render's live log reads take any `direction`, `sideways` and
// `FORWARD` included, and read every value but `forward` as the default; of
// several, the last (read 2026-12-24 on the reference account). The request
// gate refused one off the pinned enum with `direction must be one of
// forward|backward`, before the instance Render judges.
func TestRenderLogReadsTakeAnyDirection(t *testing.T) {
	app := eventsApp()
	loki := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"streams","result":[]}}`))
	}))
	t.Cleanup(loki.Close)
	h, _ := serverWith(t, &core.Base{Client: fakeClient(app), Namespace: "default", Authz: &fakeChecker{allow: true}}, Deps{
		LogHistory: logs.NewLokiSource(loki.URL, loki.Client()),
	})
	resource := app.Labels[store.LabelAppID]
	for _, read := range []string{"/v1/logs?", "/v1/logs/values?label=level&"} {
		for _, direction := range []string{"direction=sideways", "direction=FORWARD", "direction=", "direction=forward%20", "direction=forward&direction=backward", "direction=sideways&direction=forward"} {
			path := read + "ownerId=tea-a&resource=" + resource + "&" + direction
			if rec := do(t, h, http.MethodGet, path, testToken, ""); rec.Code != http.StatusOK {
				t.Errorf("GET %s = %d %s, want 200", path, rec.Code, rec.Body)
			}
		}
		// The instance is judged in Render's words, whatever the direction.
	}
	// The instance is judged in Render's words, whatever the direction, on
	// the tail too.
	for _, read := range []string{"/v1/logs?", "/v1/logs/values?label=level&", "/v1/logs/subscribe?"} {
		path := read + "ownerId=tea-a&resource=" + resource + "&direction=sideways&instance=bogus"
		rec := do(t, h, http.MethodGet, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Message != "invalid instance ID bogus" {
			t.Errorf("GET %s = %d %s, want 400 invalid instance ID bogus", path, rec.Code, rec.Body)
		}
	}
}

// renderOpenQueryCompatibility only widens: each entry drops an enum the pin
// declares, and keeps the parameter's type and default.
func TestRenderOpenQueryCompatibilityOnlyDropsTheEnum(t *testing.T) {
	pristine, err := openapi3.NewLoader().LoadFromData(renderOpenAPISource)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	for operationID, names := range renderOpenQueryCompatibility {
		item, operation := findRenderOperation(t, pristine, operationID)
		openItem, openOperation := findRenderOperation(t, contract.document, operationID)
		for _, name := range names {
			original := queryParameterSchema(item, operation, name)
			if original == nil || len(original.Enum) == 0 {
				t.Errorf("%s: query parameter %q declares no enum upstream; the entry is dead weight", operationID, name)
				continue
			}
			open := queryParameterSchema(openItem, openOperation, name)
			if open == nil || len(open.Enum) != 0 {
				t.Errorf("%s: the loaded contract's %q still declares an enum", operationID, name)
				continue
			}
			if open.Type.Slice()[0] != original.Type.Slice()[0] || open.Default != original.Default {
				t.Errorf("%s: dropping %q's enum moved its type or default", operationID, name)
			}
		}
	}
	// The rewrite takes copies: no shared component loses its enum.
	for name, pinned := range pristine.Components.Parameters {
		loaded := contract.document.Components.Parameters[name]
		if pinned.Value.Schema != nil && len(loaded.Value.Schema.Value.Enum) != len(pinned.Value.Schema.Value.Enum) {
			t.Errorf("component parameter %s lost its enum", name)
		}
	}
}
