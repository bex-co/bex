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

package keyvalue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// A maxmemoryPolicy or persistenceMode no spelling names is refused by field
// and Render's values, never by the value sent: in the Service's error, REST's
// body and GraphQL's errors alike (ADR006, w22/m1214; w34-routine/432).
func TestKeyValueSettingRefusalsNeverEchoTheValue(t *testing.T) {
	ctx := context.Background()
	for _, field := range []string{"maxmemoryPolicy", "persistenceMode"} {
		t.Run(field, func(t *testing.T) {
			svc, _ := newService(memoryOnlyStore(nil))
			marker := valueFreeMarker
			var patch KeyValuePatch
			if field == "maxmemoryPolicy" {
				patch.MaxmemoryPolicy = &marker
			} else {
				patch.PersistenceMode = &marker
			}
			_, err := svc.UpdateKeyValue(ctx, "red-cache", patch)
			if !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), valueFreeMarker) ||
				!strings.Contains(err.Error(), field+" must be one of") {
				t.Errorf("UpdateKeyValue = %v, want a 400 naming %s and not the value", err, field)
			}

			for _, req := range []struct{ method, path string }{
				{http.MethodPost, "/v1/key-value"},
				{http.MethodPatch, "/v1/key-value/red-cache"},
			} {
				body, _ := json.Marshal(map[string]string{"name": "kv-new", "plan": "free", field: valueFreeMarker})
				if req.method == http.MethodPatch {
					body, _ = json.Marshal(map[string]string{field: valueFreeMarker})
				}
				rec := serveREST(svc, req.method, req.path, string(body))
				if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), valueFreeMarker) {
					t.Errorf("%s %s = %d %s, want a 400 that does not repeat the value", req.method, req.path, rec.Code, rec.Body)
				}
			}

			schema, err := kvGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			set := map[string]string{"persistenceMode": "setKeyValuePersistenceMode", "maxmemoryPolicy": "setKeyValueMaxmemoryPolicy"}[field]
			for _, mutation := range []string{
				fmt.Sprintf(`mutation { createKeyValue(name: "kv-new", plan: "free", %s: %q) { id } }`, field, valueFreeMarker),
				fmt.Sprintf(`mutation { %s(id: "red-cache", %s: %q) { id } }`, set, field, valueFreeMarker),
			} {
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: mutation})
				if len(res.Errors) == 0 || strings.Contains(fmt.Sprintf("%+v", res.Errors), valueFreeMarker) {
					t.Errorf("%s = %+v, want a refusal that does not repeat the value", mutation, res.Errors)
				}
			}
		})
	}
}

// update_key_value advertises the enums create_key_value does, so the MCP
// schema refuses a value outside them before the verb runs (w34-routine/432).
func TestUpdateKeyValueAdvertisesTheSettingEnums(t *testing.T) {
	svc, _ := newService()
	cs := kvMCPSession(t, svc)
	defer cs.Close()
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{"maxmemoryPolicy": mcpMaxmemoryPolicies, "persistenceMode": mcpPersistenceModes, "plan": mcpKeyValuePlans}
	for _, tool := range tools.Tools {
		if tool.Name != "update_key_value" {
			continue
		}
		raw, _ := json.Marshal(tool.InputSchema)
		var schema struct {
			Properties map[string]struct {
				Enum []string `json:"enum"`
			} `json:"properties"`
		}
		if err := json.Unmarshal(raw, &schema); err != nil {
			t.Fatal(err)
		}
		for prop, values := range want {
			if got := schema.Properties[prop].Enum; !slices.Equal(got, values) {
				t.Errorf("update_key_value %s enum = %v, want %v", prop, got, values)
			}
		}
		return
	}
	t.Fatal("update_key_value is not registered")
}
