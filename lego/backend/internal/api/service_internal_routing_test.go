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
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Render's generated clients (CLI v2.43.0, SDK typescript/v1.15.0) send
// serviceDetails.internalRouting ("ipOnly") on a web service's create, a
// setting Render grants to workspaces one by one and publishes nowhere
// (w22/056, ADR018 § Render operation omissions). Through the composed stack
// (the pinned Render validator, then the handler's strict decoder) a create
// carrying it gets a refusal that names it, never the strict decoder's generic
// `unknown field`; null asks for nothing, and a create without it is
// unchanged and reads back no internalRouting, which is Render's answer for
// standard routing. GraphQL's createService has no such argument, as Render's
// own surfaces other than REST have none.
func TestServiceCreateRefusesInternalRoutingByName(t *testing.T) {
	const own = "tea-00000000000000000000"
	h := renderBodyGateServer(t, own, "bsr-00000000000000000000")
	create := func(name, details string) string {
		return fmt.Sprintf(`{"type":"web_service","name":%q,"ownerId":%q,"image":{"imagePath":"docker.io/library/nginx:alpine","ownerId":""},"serviceDetails":{"runtime":"image"%s}}`, name, own, details)
	}

	for _, value := range []string{`"ipOnly"`, `""`, `"standard"`} {
		w := do(t, h, http.MethodPost, "/v1/services", testToken, create("web-ip", `,"internalRouting":`+value))
		body := w.Body.String()
		if w.Code != http.StatusBadRequest || strings.Contains(body, "unknown field") ||
			!strings.Contains(body, "internal routing (serviceDetails.internalRouting) is not available on bex") {
			t.Fatalf("POST /v1/services with internalRouting %s = %d %s, want 400 naming internal routing", value, w.Code, body)
		}
	}

	for name, details := range map[string]string{"web-null": `,"internalRouting":null`, "web-std": ""} {
		w := do(t, h, http.MethodPost, "/v1/services", testToken, create(name, details))
		if w.Code != http.StatusCreated {
			t.Fatalf("POST /v1/services %s = %d %s, want 201", details, w.Code, w.Body.String())
		}
		var created struct {
			Service struct {
				ServiceDetails map[string]any `json:"serviceDetails"`
			} `json:"service"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
			t.Fatal(err)
		}
		if _, ok := created.Service.ServiceDetails["internalRouting"]; ok || created.Service.ServiceDetails == nil {
			t.Fatalf("a create with %q reads serviceDetails %v, want them without internalRouting", details, created.Service.ServiceDetails)
		}
	}

	body, _ := json.Marshal(map[string]string{"query": `mutation { createService(name:"gql-ip", ownerId:"` + own + `", image:"docker.io/library/nginx:alpine", internalRouting:"ipOnly") { id } }`})
	if w := do(t, h, http.MethodPost, "/graphql", testToken, string(body)); !strings.Contains(w.Body.String(), `Unknown argument \"internalRouting\"`) {
		t.Fatalf("createService(internalRouting:\"ipOnly\") = %d %s, want GraphQL's unknown-argument refusal", w.Code, w.Body.String())
	}
}
