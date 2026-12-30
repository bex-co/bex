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
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/routers"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registrycreds"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRenderOpenAPIPinGuards(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	if got := len(renderOpenAPISource); got != 525214 {
		t.Fatalf("snapshot size = %d, want 525214", got)
	}
	if got := contract.document.OpenAPI; got != "3.0.2" {
		t.Fatalf("OpenAPI = %q, want 3.0.2", got)
	}
	if got := contract.document.Paths.Len(); got != 178 {
		t.Fatalf("paths = %d, want 178", got)
	}
	if got := len(contract.document.Components.Schemas); got != 172 {
		t.Fatalf("schemas = %d, want 172", got)
	}
	operations, requestBodies := 0, 0
	for _, item := range contract.document.Paths.Map() {
		for _, operation := range item.Operations() {
			operations++
			if operation.RequestBody != nil {
				requestBodies++
			}
		}
	}
	// The pin declares 76 request bodies; the runtime contract adds one more,
	// renderRequestBodyExtensions' connect-sandbox-run body (round 7).
	if operations != 279 || requestBodies != 76+len(renderRequestBodyExtensions) {
		t.Fatalf("operations/request bodies = %d/%d, want 279/%d", operations, requestBodies, 76+len(renderRequestBodyExtensions))
	}
	if len(contract.document.Servers) != 0 {
		t.Fatalf("runtime contract retained upstream servers: %#v", contract.document.Servers)
	}

	tampered := append([]byte(nil), renderOpenAPISource...)
	tampered[len(tampered)-1] ^= 1
	if _, err := loadRenderOpenAPIContractData(tampered, renderOpenAPISHA256); err == nil || !strings.Contains(err.Error(), "integrity mismatch") {
		t.Fatalf("tampered snapshot error = %v", err)
	}
}

func TestRenderOpenAPIRefPolicyGuard(t *testing.T) {
	var raw any
	if err := json.Unmarshal(renderOpenAPISource, &raw); err != nil {
		t.Fatal(err)
	}
	var siblings []string
	var external []string
	var walk func(any)
	walk = func(value any) {
		switch value := value.(type) {
		case []any:
			for _, child := range value {
				walk(child)
			}
		case map[string]any:
			if ref, ok := value["$ref"].(string); ok {
				if !strings.HasPrefix(ref, "#/") {
					external = append(external, ref)
				}
				var names []string
				for name := range value {
					if name != "$ref" && !strings.HasPrefix(name, "x-") {
						names = append(names, name)
					}
				}
				if len(names) > 0 {
					sort.Strings(names)
					siblings = append(siblings, ref+"|"+strings.Join(names, ","))
				}
			}
			for _, child := range value {
				walk(child)
			}
		}
	}
	walk(raw)
	sort.Strings(siblings)
	// Every sibling below is a description (plan also a default kin-openapi
	// ignores) — documentation beside a $ref, never a constraint the
	// validator would silently drop.
	buildSourceID := "#/paths/~1build-sources~1{buildSourceId}/parameters/0/schema|description"
	want := []string{
		"#/components/schemas/DeployMode|description",
		"#/components/schemas/plan|default,description",
		"#/components/schemas/servicePOST/properties/autoDeployTrigger|description",
		"#/components/schemas/servicePOST/properties/autoDeployTrigger|description",
		"#/components/schemas/serviceRuntime|description",
		"#/components/schemas/serviceRuntime|description",
		"#/components/schemas/serviceRuntime|description",
		"#/components/schemas/serviceRuntime|description",
		buildSourceID, buildSourceID, buildSourceID, buildSourceID, buildSourceID, buildSourceID,
	}
	if fmt.Sprint(siblings) != fmt.Sprint(want) {
		t.Fatalf("non-extension $ref siblings = %v, want %v", siblings, want)
	}
	if len(external) != 0 {
		t.Fatalf("external references in pinned contract: %v", external)
	}
}

func TestRenderOpenAPICompatibilityIsOperationScoped(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	for operationID, fields := range renderRequiredCompatibility {
		_, operation := findRenderOperation(t, contract.document, operationID)
		media := operation.RequestBody.Value.Content.Get("application/json")
		for _, field := range fields {
			if slices.Contains(media.Schema.Value.Required, field) {
				t.Errorf("%s still requires compatibility field %q", operationID, field)
			}
		}
	}
	for operationID, names := range renderOptionalParameterCompatibility {
		item, operation := findRenderOperation(t, contract.document, operationID)
		for _, name := range names {
			found := false
			for _, parameters := range []openapi3.Parameters{item.Parameters, operation.Parameters} {
				for _, ref := range parameters {
					if ref.Value != nil && ref.Value.Name == name {
						found = true
						if ref.Value.Required {
							t.Errorf("%s parameter %s is still required", operationID, name)
						}
					}
				}
			}
			if !found {
				t.Errorf("%s compatibility parameter %s is absent", operationID, name)
			}
		}
	}
	for operationID, extensions := range renderQueryExtensions {
		item, operation := findRenderOperation(t, contract.document, operationID)
		route := &routers.Route{PathItem: item, Operation: operation}
		for extension := range extensions {
			req := httptest.NewRequest(http.MethodGet, "/?"+extension+"=true", nil)
			if len(contract.unknownRenderQuery(route, req)) > 0 {
				t.Errorf("%s rejects documented query extension %s", operationID, extension)
			}
		}
	}
	for operationID, extensions := range renderBodyPropertyExtensions {
		_, operation := findRenderOperation(t, contract.document, operationID)
		schema := operation.RequestBody.Value.Content.Get("application/json").Schema.Value
		for extension := range extensions {
			if schema.Properties[extension] == nil {
				t.Errorf("%s rejects documented body extension %s", operationID, extension)
			}
		}
	}
}

func TestRenderRouteIntersectionInventory(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	mux := NewServer(&core.Base{}, Deps{}).restHandler()
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	var operationIDs []string
	for path, item := range contract.document.Paths.Map() {
		for method, operation := range item.Operations() {
			target := "/v1" + parameter.ReplaceAllString(path, "fixture")
			req := httptest.NewRequest(strings.ToUpper(method), target, nil)
			if _, pattern := mux.Handler(req); pattern != "" {
				operationIDs = append(operationIDs, operation.OperationID)
			}
		}
	}
	sort.Strings(operationIDs)
	// w2/m100 t002 added list-notification-overrides: bex now serves Render's
	// workspace-wide override list, so it is a real intersection. Every other
	// entry is unchanged — t001's validator pass-through deliberately does not
	// alter this set, it only stops a bex-native literal being claimed by a
	// Render template. w5/113 added list-owner-audit-logs: the audit log now
	// mounts without the control-plane store, as production always served it.
	// w8/137 added Render's five single-rule static-site edge operations.
	// w8/188 added add-resources-to-environment and remove-resources-from-environment.
	// w2/m254 t003 added the five build source CRUD operations; t004 its
	// build-time env vars, secret files and env-group links; t006 its builds.
	// w3/m274 added Render's eight deprecated /redis Key Value aliases.
	// w7/m464 added list-organization-audit-logs: organizations' audit log.
	// w2/m914 added link-services-to-build-source: Render's bulk link.
	// w6/m1002 added Render's seven log stream operations (/logs/streams).
	// w6/m1003 added Render's three metrics stream operations (/metrics-stream/{ownerId}).
	const expected = "add-disk,add-headers,add-or-update-build-source-secret-file,add-or-update-secret-file,add-resources-to-environment,add-route,autoscale-service,cancel-cron-job-run,cancel-deploy,cancel-job,create-build-source,create-custom-domain,create-deploy,create-env-group,create-environment,create-key-value,create-postgres,create-postgres-export,create-postgres-user,create-project,create-redis,create-registry-credential,create-service,create-webhook,delete-autoscaling-config,delete-build-source,delete-build-source-env-var,delete-build-source-secret-file,delete-custom-domain,delete-disk,delete-env-group,delete-env-group-env-var,delete-env-group-secret-file,delete-env-var,delete-environment,delete-header,delete-key-value,delete-owner-log-stream,delete-postgres,delete-postgres-user,delete-project,delete-redis,delete-registry-credential,delete-resource-log-stream,delete-route,delete-secret-file,delete-service,delete-webhook,deleteOwnerMetricsStream,disconnect-blueprint,failover-postgres,get-active-connections,get-bandwidth,get-bandwidth-sources,get-build-source,get-cpu,get-cpu-limit,get-cpu-target,get-disk-capacity,get-disk-usage,get-env-vars-for-build-source,get-env-vars-for-service,get-http-latency,get-http-requests,get-instance-count,get-memory,get-memory-limit,get-memory-target,get-owner-log-stream,get-postgres-database-size,get-postgres-load,get-postgres-replication-slot-active,get-postgres-replication-slot-lag,get-postgres-replication-slot-retained-wal,get-postgres-transaction-id-exhaustion,get-postgres-transaction-id-exhaustion-limit,get-replication-lag,get-resource-log-stream,get-user,getOwnerMetricsStream,link-env-group-to-build-source,link-service-to-env-group,link-services-to-build-source,list-application-filter-values,list-blueprint-syncs,list-blueprints,list-build-sources,list-builds-in-build-source,list-custom-domains,list-deploys,list-disks,list-env-groups,list-environments,list-events,list-headers,list-http-filter-values,list-instances,list-job,list-key-value,list-logs,list-logs-values,list-notification-overrides,list-organization-audit-logs,list-owner-audit-logs,list-owners,list-path-filter-values,list-postgres,list-postgres-export,list-postgres-processes,list-postgres-sizes,list-postgres-table-scans,list-postgres-top-queries,list-postgres-users,list-projects,list-redis,list-registry-credentials,list-resource-log-streams,list-routes,list-secret-files-for-build-source,list-secret-files-for-service,list-services,list-snapshots,list-webhook-events,list-webhooks,listWorkflows,patch-owner-notification-settings,patch-route,patch-service-notification-overrides,post-job,purge-cache,put-routes,recover-postgres,refresh-custom-domain,remove-resources-from-environment,remove-workspace-member,restart-postgres,restart-service,restore-snapshot,resume-key-value,resume-postgres,resume-redis,resume-service,retrieve-blueprint,retrieve-build-source-build,retrieve-build-source-env-var,retrieve-build-source-secret-file,retrieve-custom-domain,retrieve-deploy,retrieve-disk,retrieve-env-group,retrieve-env-group-env-var,retrieve-env-group-secret-file,retrieve-env-var,retrieve-environment,retrieve-event,retrieve-job,retrieve-key-value,retrieve-key-value-connection-info,retrieve-owner,retrieve-owner-members,retrieve-owner-notification-settings,retrieve-postgres,retrieve-postgres-connection-info,retrieve-postgres-recovery-info,retrieve-project,retrieve-redis,retrieve-redis-connection-info,retrieve-registry-credential,retrieve-secret-file,retrieve-service,retrieve-service-notification-overrides,retrieve-service-outbound-ips,retrieve-webhook,rollback-deploy,run-cron-job,scale-service,subscribe-logs,suspend-key-value,suspend-postgres,suspend-redis,suspend-service,trigger-build-source-build,unlink-env-group-from-build-source,unlink-service-from-env-group,update-blueprint,update-build-source,update-build-source-env-var,update-disk,update-env-group,update-env-group-env-var,update-env-group-secret-file,update-env-var,update-env-vars-for-build-source,update-env-vars-for-service,update-environment,update-headers,update-key-value,update-owner-log-stream,update-postgres,update-project,update-redis,update-registry-credential,update-resource-log-stream,update-secret-files-for-build-source,update-secret-files-for-service,update-service,update-webhook,update-workspace-member,upsertOwnerMetricsStream,validate-blueprint"
	if got := strings.Join(operationIDs, ","); got != expected {
		t.Fatalf("Render route intersection changed (got %d operations).\n got: %s\nwant: %s", len(operationIDs), got, expected)
	}
}

func findRenderOperation(t *testing.T, doc *openapi3.T, operationID string) (*openapi3.PathItem, *openapi3.Operation) {
	t.Helper()
	for _, item := range doc.Paths.Map() {
		for _, operation := range item.Operations() {
			if operation.OperationID == operationID {
				return item, operation
			}
		}
	}
	t.Fatalf("operation %q is missing from pinned Render contract", operationID)
	return nil, nil
}

type openAPIHandlerBody struct {
	Name             string   `json:"name"`
	OwnerID          string   `json:"ownerId"`
	Repo             string   `json:"repo"`
	Type             string   `json:"type"`
	Builder          string   `json:"builder"`
	Port             int32    `json:"port"`
	Plan             string   `json:"plan"`
	Domains          []string `json:"domains"`
	PublishPath      string   `json:"publishPath"`
	PreDeployCommand string   `json:"preDeployCommand"`
	DryRun           bool     `json:"dryRun"`
	Routes           []struct {
		Type        string `json:"type"`
		Source      string `json:"source"`
		Destination string `json:"destination"`
	} `json:"routes"`
	Headers []struct {
		Path  string `json:"path"`
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	ServiceDetails *struct {
		Plan           string `json:"plan"`
		IdleTTLSeconds *int32 `json:"idleTTLSeconds"`
	} `json:"serviceDetails"`
}

func strictMutationHandler(mutations *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body openAPIHandlerBody
		if err := core.DecodeJSON(r, &body); err != nil {
			core.WriteErrStatus(w, http.StatusBadRequest, err.Error())
			return
		}
		(*mutations)++
		w.WriteHeader(http.StatusNoContent)
	}
}

func newOpenAPITestHandler(t *testing.T, mutations *int) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/services", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /v1/events/{eventId}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /v1/webhooks/{webhookId}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /v1/webhooks/{webhookId}/events", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /v1/services", strictMutationHandler(mutations))
	mux.HandleFunc("PATCH /v1/services/{serviceId}", strictMutationHandler(mutations))
	mux.HandleFunc("PATCH /v1/webhooks/{webhookId}", strictMutationHandler(mutations))
	mux.HandleFunc("DELETE /v1/services/{serviceId}", func(w http.ResponseWriter, _ *http.Request) {
		(*mutations)++
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /v1/webhooks/{webhookId}", func(w http.ResponseWriter, _ *http.Request) {
		(*mutations)++
		w.WriteHeader(http.StatusNoContent)
	})
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func requestOpenAPITest(t *testing.T, h http.Handler, method, target, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}

func TestRenderRequestValidatorRejectsBeforeSideEffects(t *testing.T) {
	tests := []struct {
		name        string
		method      string
		target      string
		contentType string
		body        string
		secret      string
	}{
		{name: "required", method: http.MethodPost, target: "/v1/services", body: `{}`},
		{name: "body type", method: http.MethodPost, target: "/v1/services", body: `{"ownerId":"tea-a","name":{"private":"secret-type-marker"}}`, secret: "secret-type-marker"},
		{name: "enum", method: http.MethodPost, target: "/v1/services", body: `{"name":"web","ownerId":"tea-a","type":"web_service","autoDeployTrigger":"secret-enum-marker"}`, secret: "secret-enum-marker"},
		// A value of an id's characters is repeated, as Render repeats it
		// (ADR006); this marker is not one.
		{name: "format", method: http.MethodGet, target: "/v1/services?createdAfter=secret_format_marker", secret: "secret_format_marker"},
		{name: "range", method: http.MethodGet, target: "/v1/services?limit=9999", secret: "9999"},
		{name: "path pattern", method: http.MethodDelete, target: "/v1/webhooks/secret-pattern-marker", secret: "secret-pattern-marker"},
		// A read looks any id up, as Render does (renderAnyIDReads); a write's
		// id keeps the document's pattern.
		{name: "write path pattern", method: http.MethodPatch, target: "/v1/webhooks/secret-write-marker", contentType: "application/json", body: `{"name":"hook"}`, secret: "secret-write-marker"},
		{name: "media type", method: http.MethodPost, target: "/v1/services", contentType: "text/plain", body: `{"name":"secret-media-marker"}`, secret: "secret-media-marker"},
		{name: "unknown query", method: http.MethodGet, target: "/v1/services?secret_query=secret-query-marker", secret: "secret-query-marker"},
		{name: "unknown body", method: http.MethodPost, target: "/v1/services", body: `{"name":"web","ownerId":"tea-a","mystery":"secret-body-marker"}`, secret: "secret-body-marker"},
		{name: "unknown nested body", method: http.MethodPost, target: "/v1/services", body: `{"name":"web","ownerId":"tea-a","serviceDetails":{"plan":"starter","mystery":"secret-nested-marker"}}`, secret: "secret-nested-marker"},
		{name: "trailing JSON", method: http.MethodPost, target: "/v1/services", body: `{"name":"web"} {"secret":"secret-trailing-marker"}`, secret: "secret-trailing-marker"},
		{name: "stray body", method: http.MethodGet, target: "/v1/services", body: `{"secret":"secret-stray-marker"}`, secret: "secret-stray-marker"},
		{name: "malformed no panic", method: http.MethodPost, target: "/v1/services", body: `{"name":"secret-malformed-marker"`, secret: "secret-malformed-marker"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mutations := 0
			h := newOpenAPITestHandler(t, &mutations)
			w := requestOpenAPITest(t, h, tt.method, tt.target, tt.contentType, tt.body)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", w.Code, w.Body.String())
			}
			if mutations != 0 {
				t.Fatalf("rejected request performed %d mutations", mutations)
			}
			if tt.secret != "" && strings.Contains(w.Body.String(), tt.secret) {
				t.Fatalf("response leaked submitted value %q: %s", tt.secret, w.Body.String())
			}
			if w.Body.Len() > 600 || strings.Contains(w.Body.String(), "Schema:") || strings.Contains(w.Body.String(), "Value:") {
				t.Fatalf("unbounded validator response: %s", w.Body.String())
			}
			var envelope struct {
				ID      string `json:"id"`
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.ID != "bad_request" || envelope.Error == "" || envelope.Message != envelope.Error {
				t.Fatalf("non-Render error envelope %#v, err %v", envelope, err)
			}
		})
	}
}

// An operation that declares no body still refuses one, but an empty chunked
// body (length unknown, zero bytes) is no body: it reaches the handler, which
// finds nothing to read.
func TestRenderBodylessOperationTakesAnEmptyChunkedBodyAsNone(t *testing.T) {
	reached := 0
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/services/{serviceId}/deploys/{deployId}/cancel", func(w http.ResponseWriter, r *http.Request) {
		if data, err := io.ReadAll(r.Body); len(data) != 0 || err != nil || r.ContentLength != 0 {
			t.Errorf("handler read body %q (length %d, err %v), want none", data, r.ContentLength, err)
		}
		reached++
		w.WriteHeader(http.StatusNoContent)
	})
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		body    string
		chunked bool
		want    int
	}{
		{name: "no body", want: http.StatusNoContent},
		{name: "empty chunked body", chunked: true, want: http.StatusNoContent},
		{name: "chunked body", body: `{}`, chunked: true, want: http.StatusBadRequest},
		{name: "Content-Length body", body: `{}`, want: http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			reached = 0
			var body io.Reader
			if tt.body != "" || tt.chunked {
				body = strings.NewReader(tt.body)
			}
			req := httptest.NewRequest(http.MethodPost, "/v1/services/srv-a/deploys/dep-a/cancel", body)
			if tt.chunked {
				req.ContentLength = -1
				req.TransferEncoding = []string{"chunked"}
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if tt.want == http.StatusNoContent {
				if w.Code != tt.want || reached != 1 {
					t.Fatalf("status = %d, handler reached %d times, want %d once: %s", w.Code, reached, tt.want, w.Body.String())
				}
				return
			}
			if w.Code != tt.want || reached != 0 || !strings.Contains(w.Body.String(), "request body is not allowed for this operation") {
				t.Fatalf("status = %d, handler reached %d times: %s, want the body-not-allowed 400", w.Code, reached, w.Body.String())
			}
			// The byte read to tell an empty body from one is not lost.
			if rest, _ := io.ReadAll(req.Body); string(rest) != tt.body {
				t.Fatalf("refused body left as %q, want %q", rest, tt.body)
			}
		})
	}
}

func TestRenderRequestValidatorAcceptsExtensionsAndPreservesInput(t *testing.T) {
	mutations := 0
	h := newOpenAPITestHandler(t, &mutations)
	body := `{"name":"web","ownerId":"tea-a","repo":"https://github.com/acme/web","builder":"buildkit","port":8080,"plan":"starter","domains":["api.example.com"],"publishPath":"dist","preDeployCommand":"go migrate","routes":[{"type":"rewrite","source":"/a","destination":"/b"}],"headers":[{"path":"/*","name":"X-Test","value":"yes"}],"dryRun":true}`
	w := requestOpenAPITest(t, h, http.MethodPost, "/v1/services?dryRun=true", "", body)
	if w.Code != http.StatusNoContent || mutations != 1 {
		t.Fatalf("extensions: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodPatch, "/v1/services/srv-test", "application/json", `{"serviceDetails":{"idleTTLSeconds":0}}`)
	if w.Code != http.StatusNoContent || mutations != 2 {
		t.Fatalf("idleTTLSeconds: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodDelete, "/v1/services/srv-test?confirm=true", "", "")
	if w.Code != http.StatusNoContent || mutations != 3 {
		t.Fatalf("confirm: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodGet, "/v1/webhooks/whk-00000000000000000000?ownerId=tea-bravo", "", "")
	if w.Code != http.StatusNoContent || mutations != 3 {
		t.Fatalf("webhook ownerId extension: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodPatch, "/v1/webhooks/whk-00000000000000000000?ownerId=tea-bravo", "application/json", `{"name":"hook"}`)
	if w.Code != http.StatusNoContent || mutations != 4 {
		t.Fatalf("update webhook ownerId extension: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodGet, "/v1/webhooks/whk-00000000000000000000/events?ownerId=tea-bravo&status=failed", "", "")
	if w.Code != http.StatusNoContent || mutations != 4 {
		t.Fatalf("webhook status extension: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodDelete, "/v1/webhooks/whk-00000000000000000000?ownerId=tea-bravo", "", "")
	if w.Code != http.StatusNoContent || mutations != 5 {
		t.Fatalf("delete webhook ownerId extension: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}

	w = requestOpenAPITest(t, h, http.MethodGet, "/v1/events/evt-00000000000000000000?ownerId=tea-bravo", "", "")
	if w.Code != http.StatusNoContent || mutations != 5 {
		t.Fatalf("event ownerId extension: status=%d mutations=%d body=%s", w.Code, mutations, w.Body.String())
	}
}

func TestRenderRequestValidatorBodyIsBytePreservedAndDefaultsAreNotInjected(t *testing.T) {
	var gotBody, gotQuery string
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/services", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		gotBody = string(data)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /v1/services", func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		w.WriteHeader(http.StatusNoContent)
	})
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	body := " {\n  \"name\" : \"web\", \"ownerId\" : \"tea-a\", \"repo\" : \"https://github.com/acme/web\"\n } "
	if w := requestOpenAPITest(t, h, http.MethodPost, "/v1/services", "", body); w.Code != http.StatusNoContent {
		t.Fatalf("body preservation status=%d: %s", w.Code, w.Body.String())
	}
	if gotBody != body {
		t.Fatalf("handler body changed:\n got %q\nwant %q", gotBody, body)
	}
	if w := requestOpenAPITest(t, h, http.MethodGet, "/v1/services", "", ""); w.Code != http.StatusNoContent {
		t.Fatalf("default status=%d: %s", w.Code, w.Body.String())
	}
	if gotQuery != "" {
		t.Fatalf("validator injected query defaults: %q", gotQuery)
	}
}

func TestRenderRequestValidatorPassThroughBoundaries(t *testing.T) {
	mux := http.NewServeMux()
	var nativeBody string
	mux.HandleFunc("POST /v1/apps", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("POST /v1/native", func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		nativeBody = string(data)
		w.WriteHeader(http.StatusAccepted)
	})
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"unknown":"kept"} {"trailing":"kept"}`
	w := requestOpenAPITest(t, h, http.MethodPost, "/v1/apps?unknown=kept", "text/plain", body)
	if w.Code != http.StatusNotFound {
		t.Fatalf("retired alias status=%d, want 404", w.Code)
	}
	w = requestOpenAPITest(t, h, http.MethodPost, "/v1/native?unknown=kept", "text/plain", body)
	if w.Code != http.StatusAccepted || nativeBody != body {
		t.Fatalf("native route changed: status=%d body=%q", w.Code, nativeBody)
	}
	w = requestOpenAPITest(t, h, http.MethodGet, "/v1/disks", "", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("unsupported Render route status=%d, want 404", w.Code)
	}
}

func TestRenderValidationRunsAfterAuthentication(t *testing.T) {
	h, _ := serverWith(t, &core.Base{Client: fakeClient(), Namespace: "default"}, Deps{APIKeys: newFakeKeyStore()})
	w := do(t, h, http.MethodPost, "/v1/services", "", `{}`)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated malformed request status=%d, want 401: %s", w.Code, w.Body.String())
	}
}

func TestRenderValidationRunsAfterAndConsumesRateLimit(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{APIKeys: newFakeKeyStore()})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.RateLimiter = NewRateLimiter(0.01, 1)
	h := buildHandler(t, srv)
	if w := do(t, h, http.MethodPost, "/v1/services", testToken, `{}`); w.Code != http.StatusBadRequest {
		t.Fatalf("first malformed request status=%d, want 400: %s", w.Code, w.Body.String())
	}
	if w := do(t, h, http.MethodGet, "/v1/services", testToken, ""); w.Code != http.StatusTooManyRequests {
		t.Fatalf("validation failure did not consume rate budget: status=%d body=%s", w.Code, w.Body.String())
	}
}

// TestRenderCLIImageOwnerContractThroughComposedServer exercises the exact
// generated Render CLI payload through auth, the pinned OpenAPI validator, and
// the real services adapter. The CLI's Image.OwnerId field has no omitempty,
// so both create and update serialize image.ownerId:"". Create also emits the
// selected region inside serviceDetails; bex validates and normalizes it to its
// configured single-region placement.
func TestRenderCLIImageOwnerContractThroughComposedServer(t *testing.T) {
	cl := fakeClient()
	base := &core.Base{
		Client:    cl,
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})

	createBody := `{"name":"cli-image","ownerId":"tea-cli","type":"web_service","image":{"imagePath":"nginx:alpine","ownerId":""},"serviceDetails":{"plan":"starter","region":"frankfurt","runtime":"image"}}`
	w := do(t, h, http.MethodPost, "/v1/services", testToken, createBody)
	if w.Code != http.StatusCreated {
		t.Fatalf("exact CLI image create = %d: %s", w.Code, w.Body.String())
	}
	var created struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.Service.ID == "" {
		t.Fatalf("decode create response: id=%q err=%v body=%s", created.Service.ID, err, w.Body.String())
	}

	patchBody := `{"image":{"imagePath":"nginx:stable","ownerId":""}}`
	w = do(t, h, http.MethodPatch, "/v1/services/"+created.Service.ID, testToken, patchBody)
	if w.Code != http.StatusOK {
		t.Fatalf("exact CLI image update = %d: %s", w.Code, w.Body.String())
	}
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
		t.Fatalf("created Apps = %d, err=%v", len(apps.Items), err)
	}
	if got := apps.Items[0].Spec.Image; got != "nginx:stable" {
		t.Fatalf("updated image = %q, want nginx:stable", got)
	}

	w = do(t, h, http.MethodPatch, "/v1/services/"+created.Service.ID, testToken,
		`{"image":{"imagePath":"nginx:rejected","ownerId":"tea-other"}}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "image.ownerId") {
		t.Fatalf("conflicting image owner = %d, want named 400: %s", w.Code, w.Body.String())
	}
	apps = appv1alpha1.AppList{}
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 || apps.Items[0].Spec.Image != "nginx:stable" {
		t.Fatalf("rejected conflict mutated App: apps=%#v err=%v", apps.Items, err)
	}

	w = do(t, h, http.MethodPatch, "/v1/services/"+created.Service.ID, testToken,
		`{"image":{"imagePath":"nginx:rejected","ownerId":"","mystery":true}}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown nested image field = %d, want 400: %s", w.Code, w.Body.String())
	}
	apps = appv1alpha1.AppList{}
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 || apps.Items[0].Spec.Image != "nginx:stable" {
		t.Fatalf("unknown field mutated App: apps=%#v err=%v", apps.Items, err)
	}
}

// TestMetricsPercentageQueryThroughComposedServer guards bex's
// replica-percentage query extensions (w5/m89 aggregateAllMethod + w5/m90
// percentage) against the strict Render-query gate. The metrics adapter tests
// drive a bare mux that never sees the gate, so without the extension entries
// the exact DoD call (?percentage=true&aggregateAllMethod=AVG) 400s on the
// real server while GraphQL and MCP serve it — found by the w5/m90 t008 live
// walkthrough. An unknown app must 404 (gate passed, store miss), while a
// genuinely unknown parameter must still 400.

// TestKeyValueSuspendedQueryThroughComposedServer admits bex's list-key-value
// ?suspended= extension past the Render-query gate (w5/060). Bare keyvalue
// handler tests never see the gate, so production 400'd while unit tests
// passed. Unknown values must reach the handler's named enum 400.
func TestKeyValueSuspendedQueryThroughComposedServer(t *testing.T) {
	cl := fakeClient()
	base := &core.Base{
		Client:    cl,
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})

	w := do(t, h, http.MethodGet, "/v1/key-value?ownerId=tea-cli&suspended=suspended", testToken, "")
	if w.Code == http.StatusBadRequest && strings.Contains(w.Body.String(), "unsupported query parameter") {
		t.Fatalf("suspended extension still blocked at the gate: %s", w.Body.String())
	}
	if w.Code != http.StatusOK {
		t.Fatalf("suspended=suspended = %d, want 200 after gate: %s", w.Code, w.Body.String())
	}

	w = do(t, h, http.MethodGet, "/v1/key-value?ownerId=tea-cli&suspended=bogus", testToken, "")
	if w.Code != http.StatusBadRequest {
		t.Fatalf("suspended=bogus = %d, want 400: %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if strings.Contains(body, "unsupported query parameter") {
		t.Fatalf("bogus value must reach handler enum check, not the gate: %s", body)
	}
	if !strings.Contains(body, "suspended") || !strings.Contains(body, "not_suspended") {
		t.Fatalf("bogus value must name accepted enum values: %s", body)
	}
}

func TestMetricsPercentageQueryThroughComposedServer(t *testing.T) {
	cl := fakeClient()
	base := &core.Base{
		Client:    cl,
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})

	// The gate passes both on every path. cpu and memory reach the unknown
	// app's 404; on the others the handler refuses percentage, which it
	// judges before the resource as Render's reads do (w6/329).
	for path, want := range map[string]int{
		"/v1/metrics/cpu":            http.StatusNotFound,
		"/v1/metrics/memory":         http.StatusNotFound,
		"/v1/metrics/cpu-target":     http.StatusBadRequest,
		"/v1/metrics/memory-target":  http.StatusBadRequest,
		"/v1/metrics/instance-count": http.StatusBadRequest,
		"/v1/metrics/http-requests":  http.StatusBadRequest,
		"/v1/metrics/http-latency":   http.StatusBadRequest,
		"/v1/metrics/bandwidth":      http.StatusBadRequest,
	} {
		query := path + "?resource=srv-x&percentage=true&aggregateAllMethod=AVG"
		if path == "/v1/metrics/http-latency" {
			query += "&quantile=0.95" // Render's REST requires it (w6/342)
		}
		w := do(t, h, http.MethodGet, query, testToken, "")
		if w.Code != want || (want == http.StatusBadRequest && !strings.Contains(w.Body.String(), "percentage applies only to cpu and memory metrics")) {
			t.Fatalf("%s percentage+aggregate = %d, want %d (gate passed): %s", path, w.Code, want, w.Body.String())
		}
	}
	w := do(t, h, http.MethodGet, "/v1/metrics/cpu?resource=srv-x&bogusParam=1", testToken, "")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid filter parameter: bogusParam is not a valid field") {
		t.Fatalf("unknown param = %d, want 400 invalid filter parameter: %s", w.Code, w.Body.String())
	}
}

// TestOutboundIPsThroughComposedServer is the w6/073 evidence that the
// 2026-09-11 pin refresh admits Render's retrieve-service-outbound-ips
// (GET /services/{serviceId}/outbound-ips) through the composed request
// validator. Under the 2026-07-20 pin the operation was absent, so the route
// was an ungated bex extension: a valid read passed, but so did any stray
// query. Now the read still reaches the existing handler (w2/023) and its body
// conforms to the pinned outboundIps response schema, while the strict-query
// gate rejects an undeclared parameter — the same shape every other enforced
// operation has.
func TestOutboundIPsThroughComposedServer(t *testing.T) {
	base := &core.Base{
		Client:    fakeClient(),
		Namespace: "default",
		Workspace: fakeWorkspace{"client-1": "tea-cli"},
	}
	h, _ := serverWith(t, base, Deps{APIKeys: newFakeKeyStore()})

	w := do(t, h, http.MethodPost, "/v1/services", testToken,
		`{"name":"egress","ownerId":"tea-cli","type":"web_service","image":{"imagePath":"nginx:alpine","ownerId":""}}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("create service = %d: %s", w.Code, w.Body.String())
	}
	var created struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.Service.ID == "" {
		t.Fatalf("decode create response: id=%q err=%v body=%s", created.Service.ID, err, w.Body.String())
	}

	w = do(t, h, http.MethodGet, "/v1/services/"+created.Service.ID+"/outbound-ips", testToken, "")
	if w.Code != http.StatusOK {
		t.Fatalf("outbound-ips through the gate = %d, want 200: %s", w.Code, w.Body.String())
	}
	if got := strings.TrimSpace(w.Body.String()); got != `{"type":"shared","ips":[]}` {
		t.Fatalf("outbound-ips body = %s, want the shared empty-pool answer", got)
	}
	if divergences := loadRenderSpec(t).validate("retrieve-service-outbound-ips", w.Body.Bytes()); len(divergences) != 0 {
		t.Fatalf("outbound-ips response diverges from the pinned outboundIps schema: %v", divergences)
	}

	// Render's read ignores a parameter it does not declare (w6/335).
	w = do(t, h, http.MethodGet, "/v1/services/"+created.Service.ID+"/outbound-ips?bogusParam=1", testToken, "")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"type":"shared","ips":[]}` {
		t.Fatalf("undeclared query on outbound-ips = %d, want the read: %s", w.Code, w.Body.String())
	}

	w = do(t, h, http.MethodGet, "/v1/services/srv-00000000000000000000/outbound-ips", testToken, "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown service outbound-ips = %d, want 404 (gate passed, store miss): %s", w.Code, w.Body.String())
	}
}

// TestRenderRequestValidatorAdmitsRefreshedPlanSpellings locks in the other
// documented delta of the 2026-09-11 pin: Render's spec-based plan spellings
// joined the plan/paidPlan/keyValuePlan/postgres enums (pure additions — no
// legacy name was dropped). The w8/011 input aliases (0.1c-256mb, 0.5c-1g,
// 256mb, 1g) were therefore rejected at this gate over REST under the old pin
// even though the datastore handlers accepted them. An unknown plan is still a
// 400 that never echoes the submitted value.
func TestRenderRequestValidatorAdmitsRefreshedPlanSpellings(t *testing.T) {
	reached := 0
	mux := http.NewServeMux()
	for _, pattern := range []string{"POST /v1/postgres", "POST /v1/key-value", "POST /v1/services"} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
			reached++
			w.WriteHeader(http.StatusNoContent)
		})
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	admitted := []struct{ target, body string }{
		{"/v1/postgres", `{"name":"db","ownerId":"tea-a","plan":"0.1c-256mb"}`},
		{"/v1/postgres", `{"name":"db","ownerId":"tea-a","plan":"0.5c-1g"}`},
		{"/v1/postgres", `{"name":"db","ownerId":"tea-a","plan":"basic-256mb"}`},
		{"/v1/key-value", `{"name":"kv","ownerId":"tea-a","plan":"256mb"}`},
		{"/v1/key-value", `{"name":"kv","ownerId":"tea-a","plan":"1g"}`},
		{"/v1/services", `{"name":"web","ownerId":"tea-a","type":"web_service","serviceDetails":{"plan":"0.5c-512mb"}}`},
	}
	for i, tt := range admitted {
		w := requestOpenAPITest(t, h, http.MethodPost, tt.target, "", tt.body)
		if w.Code != http.StatusNoContent || reached != i+1 {
			t.Fatalf("%s %s: status=%d reached=%d body=%s", tt.target, tt.body, w.Code, reached, w.Body.String())
		}
	}
	// A create's plan bex does not know is its handler's to judge, in Render's
	// turn (TestRenderPostgresCreateAnswersItsRefusalsInRendersWordsAndOrder,
	// w6/m1169).
	for _, tt := range []struct{ target, body string }{
		{"/v1/postgres", `{"name":"db","ownerId":"tea-a","plan":"secret-plan-marker"}`},
		{"/v1/key-value", `{"name":"kv","ownerId":"tea-a","plan":"secret-plan-marker"}`},
	} {
		w := requestOpenAPITest(t, h, http.MethodPost, tt.target, "", tt.body)
		if w.Code != http.StatusNoContent {
			t.Fatalf("%s unknown plan: status=%d body=%s, want it past the gate", tt.target, w.Code, w.Body.String())
		}
	}
}

// TestRenderRequestValidatorNamesParameterConstraints (w5/063): schema
// violations for query parameters must name the bound or enum from the pin,
// not the bare `invalid query parameter "x"` that hid ParseEnum's vocabulary.
func TestRenderRequestValidatorNamesParameterConstraints(t *testing.T) {
	mux := http.NewServeMux()
	for _, pattern := range []string{
		"GET /v1/logs",
		"GET /v1/services",
		"GET /v1/postgres",
		"GET /v1/sandboxes",
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path string
		want []string // every substring must appear; none of the "bare" message
	}{
		// Render's sentences for a limit (w6/361). A log read's zero is its
		// handler's to refuse, after the scope (w6/369), and most lists take
		// one (renderZeroLimits, w6/m1164).
		{
			path: "/v1/sandboxes?ownerId=tea-a&limit=0",
			want: []string{"invalid limit: must be at least 1"},
		},
		{
			path: "/v1/logs?ownerId=tea-a&resource=srv-x&limit=1001",
			want: []string{"invalid limit: too large"},
		},
		{
			path: "/v1/services?limit=500",
			want: []string{"invalid limit: too large"},
		},
		{
			// Render's own sentence, which lists what it was sent (w6/401).
			path: "/v1/postgres?suspended=bogus",
			want: []string{"invalid value for suspended: [bogus]"},
		},
	}
	for _, tc := range cases {
		w := requestOpenAPITest(t, h, http.MethodGet, tc.path, "", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d, want 400: %s", tc.path, w.Code, w.Body.String())
		}
		body := w.Body.String()
		if strings.Contains(body, `invalid query parameter`) {
			t.Fatalf("%s still uses the bare invalid-query message: %s", tc.path, body)
		}
		for _, s := range tc.want {
			if !strings.Contains(body, s) {
				t.Fatalf("%s body %q missing %q", tc.path, body, s)
			}
		}
	}

	// An undeclared param is not a constraint failure (w5/060): the read
	// answers Render's sentence for it (w6/335).
	w := requestOpenAPITest(t, h, http.MethodGet, "/v1/logs?ownerId=tea-a&resource=srv-x&notARealParam=1", "", "")
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `schema: invalid path \"notARealParam\"`) {
		t.Fatalf("undeclared param = %d %s, want Render's invalid path", w.Code, w.Body.String())
	}
}

// TestRenderRequestValidatorNamesUnsupportedQuery is w8/059: an undeclared
// query parameter is named in the refusal (sorted, quoted, capped), never the
// anonymous "request contains an unsupported query parameter". Since w6/335
// that is the refusal of the operations whose Render answer is unread, the
// writes; a read answers Render's.
func TestRenderRequestValidatorNamesUnsupportedQuery(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("DELETE /v1/postgres/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 200)
	cases := []struct {
		query string
		want  string
	}{
		{"confirm=x&limt=5", `unsupported query parameter "limt" for delete-postgres`},
		{"zeta=1&confirm=x&alpha=2", `unsupported query parameters "alpha", "zeta" for delete-postgres`},
		{"a=1&b=1&c=1&d=1&e=1&f=1&g=1", `unsupported query parameters "a", "b", "c", "d", "e" and 2 more for delete-postgres`},
		{"bad%0Aname=1", `unsupported query parameter "bad\nname" for delete-postgres`},
		{long + "=1", `unsupported query parameter "` + strings.Repeat("x", 64) + `…" for delete-postgres`},
	}
	for _, tc := range cases {
		w := requestOpenAPITest(t, h, http.MethodDelete, "/v1/postgres/dpg-c185th5c2rvvnhbfiltg?"+tc.query, "", "")
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d, want 400: %s", tc.query, w.Code, w.Body.String())
		}
		var envelope struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.Message != tc.want {
			t.Fatalf("%s message = %q (err %v), want %q", tc.query, envelope.Message, err, tc.want)
		}
	}
	if w := requestOpenAPITest(t, h, http.MethodDelete, "/v1/postgres/dpg-c185th5c2rvvnhbfiltg?confirm=x", "", ""); w.Code != http.StatusNoContent {
		t.Fatalf("declared params = %d, want pass-through: %s", w.Code, w.Body.String())
	}
}

// protectedConfirmRoutes is every Render-shaped route whose handler reads
// ?confirm= (a protected-environment guard or a data-loss phrase), with its
// Render operation. Kept by hand from the handlers, not derived from
// renderQueryExtensions, so a missing allowlist entry fails (w4/362).
var protectedConfirmRoutes = []struct{ operationID, pattern, path, body string }{
	{"update-service", "PATCH /v1/services/{id}", "/v1/services/srv-c185th5c2rvvnhbfiltg", `{"name":"web"}`},
	{"delete-service", "DELETE /v1/services/{id}", "/v1/services/srv-c185th5c2rvvnhbfiltg", ""},
	{"create-deploy", "POST /v1/services/{id}/deploys", "/v1/services/srv-c185th5c2rvvnhbfiltg/deploys", `{"imageUrl":"docker.io/traefik/whoami:v1.10.1"}`},
	{"rollback-deploy", "POST /v1/services/{id}/rollback", "/v1/services/srv-c185th5c2rvvnhbfiltg/rollback", `{"deployId":"dep-c185th5c2rvvnhbfiltg"}`},
	{"suspend-service", "POST /v1/services/{id}/suspend", "/v1/services/srv-c185th5c2rvvnhbfiltg/suspend", ""},
	{"resume-service", "POST /v1/services/{id}/resume", "/v1/services/srv-c185th5c2rvvnhbfiltg/resume", ""},
	{"restart-service", "POST /v1/services/{id}/restart", "/v1/services/srv-c185th5c2rvvnhbfiltg/restart", ""},
	{"update-key-value", "PATCH /v1/key-value/{id}", "/v1/key-value/red-c185th5c2rvvnhbfiltg", `{"name":"cache"}`},
	{"delete-key-value", "DELETE /v1/key-value/{id}", "/v1/key-value/red-c185th5c2rvvnhbfiltg", ""},
	{"suspend-key-value", "POST /v1/key-value/{id}/suspend", "/v1/key-value/red-c185th5c2rvvnhbfiltg/suspend", ""},
	{"resume-key-value", "POST /v1/key-value/{id}/resume", "/v1/key-value/red-c185th5c2rvvnhbfiltg/resume", ""},
	// Render's deprecated /redis spelling runs the same handlers (w3/m274).
	{"update-redis", "PATCH /v1/redis/{id}", "/v1/redis/red-c185th5c2rvvnhbfiltg", `{"name":"cache"}`},
	{"delete-redis", "DELETE /v1/redis/{id}", "/v1/redis/red-c185th5c2rvvnhbfiltg", ""},
	{"suspend-redis", "POST /v1/redis/{id}/suspend", "/v1/redis/red-c185th5c2rvvnhbfiltg/suspend", ""},
	{"resume-redis", "POST /v1/redis/{id}/resume", "/v1/redis/red-c185th5c2rvvnhbfiltg/resume", ""},
	{"update-postgres", "PATCH /v1/postgres/{id}", "/v1/postgres/dpg-c185th5c2rvvnhbfiltg", `{"name":"db"}`},
	{"delete-postgres", "DELETE /v1/postgres/{id}", "/v1/postgres/dpg-c185th5c2rvvnhbfiltg", ""},
	{"suspend-postgres", "POST /v1/postgres/{id}/suspend", "/v1/postgres/dpg-c185th5c2rvvnhbfiltg/suspend", ""},
	{"resume-postgres", "POST /v1/postgres/{id}/resume", "/v1/postgres/dpg-c185th5c2rvvnhbfiltg/resume", ""},
	{"restart-postgres", "POST /v1/postgres/{id}/restart", "/v1/postgres/dpg-c185th5c2rvvnhbfiltg/restart", ""},
	{"failover-postgres", "POST /v1/postgres/{id}/failover", "/v1/postgres/dpg-c185th5c2rvvnhbfiltg/failover", ""},
}

// TestRenderValidatorAdmitsProtectedConfirm: every guarded Render route's
// refusal says "retry with confirm=…", so the validator must let ?confirm=
// reach the handler. PATCH /services/{id} (w4/m176) and the Key Value and
// Postgres update and failover routes (w4/362) were each rejected as an
// unsupported query parameter before.
func TestRenderValidatorAdmitsProtectedConfirm(t *testing.T) {
	mux := http.NewServeMux()
	for _, route := range protectedConfirmRoutes {
		mux.HandleFunc(route.pattern, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, route := range protectedConfirmRoutes {
		listed[route.operationID] = true
		method, _, _ := strings.Cut(route.pattern, " ")
		w := requestOpenAPITest(t, h, method, route.path+"?confirm=sudo+repoint+service+web", "", route.body)
		if w.Code != http.StatusNoContent {
			t.Errorf("%s ?confirm= = %d %s, want it to reach the handler", route.pattern, w.Code, w.Body.String())
		}
	}
	// The allowlist and the table name the same operations: confirm allowed
	// where no handler reads it is an undocumented extension.
	for operationID, extensions := range renderQueryExtensions {
		if _, ok := extensions["confirm"]; ok && !listed[operationID] {
			t.Errorf("%s allows confirm but no route in protectedConfirmRoutes reads it", operationID)
		}
	}
}

// TestEveryConfirmReaderIsListed counts the call sites in REST handlers that
// read ?confirm=. A new one must add its route to protectedConfirmRoutes (and
// confirm to its Render operation in renderQueryExtensions), then this count.
// Its limit: a new route served by an existing call site (one more verb on
// restVerb, the Postgres verb or the Key Value lifecycle helper) adds none, so
// a route like that must be listed by whoever adds it. Two bex-only routes
// read confirm and are never validated: PUT /v1/key-value/{id}/ip-allow-list
// and POST /v1/postgres/{id}/query.
func TestEveryConfirmReaderIsListed(t *testing.T) {
	const callSites = 14
	reader := regexp.MustCompile(`(?:\.Get|FormValue)\("confirm"\)`)
	got := 0
	walkInternalSources(t, func(source string) {
		for _, line := range strings.Split(source, "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "//") {
				got += len(reader.FindAllString(line, -1))
			}
		}
	})
	if got != callSites {
		t.Fatalf("%d call sites read ?confirm=, want %d: list the new route in protectedConfirmRoutes, allow confirm on its Render operation in renderQueryExtensions, then update this count", got, callSites)
	}
}

func TestRegistryCredentialWorkspaceQueryPassesRenderValidator(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPatch, http.MethodDelete} {
		t.Run(method, func(t *testing.T) {
			var seen string
			mux := http.NewServeMux()
			mux.HandleFunc(method+" /v1/registrycredentials/{registryCredentialId}", func(w http.ResponseWriter, r *http.Request) {
				seen = r.URL.Query().Get("ownerId")
				w.WriteHeader(http.StatusNoContent)
			})
			handler, err := newRenderRequestValidator(mux)
			if err != nil {
				t.Fatal(err)
			}
			body, contentType := "", ""
			if method == http.MethodPatch {
				body, contentType = `{"name":"renamed","registry":"DOCKER","username":"user","authToken":"synthetic"}`, "application/json"
			}
			result := requestOpenAPITest(t, handler, method, "/v1/registrycredentials/rcr-00000000000000000000?ownerId=tea-bravo", contentType, body)
			if result.Code != http.StatusNoContent || seen != "tea-bravo" {
				t.Fatalf("workspace selector: status=%d seen=%q body=%s", result.Code, seen, result.Body.String())
			}
		})
	}
}

// POST and PATCH /v1/registrycredentials reach the real handler through the
// Render request validator in bex's own dialect (w8/135). The pinned schema
// demanded Render's `registry` enum and every field on a PATCH, while the
// strict handler refuses `registry` as unknown, so no REST body could create
// or rename a credential.
func TestRegistryCredentialRESTWritesPassTheRenderValidator(t *testing.T) {
	rc := &registrycreds.Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, Store: newFakeRCStore(), Secret: newFakeRCSecretKV()}
	mux := http.NewServeMux()
	rc.RegisterREST(mux)
	handler, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	created := requestOpenAPITest(t, handler, http.MethodPost, "/v1/registrycredentials", "application/json",
		`{"name":"ghcr","ownerId":"tea-a","host":"ghcr.io","username":"alice","authToken":"hunter2","expiresAt":"2099-01-01T00:00:00Z"}`)
	var credential struct{ ID, Name, Host string }
	if err := json.Unmarshal(created.Body.Bytes(), &credential); created.Code != http.StatusOK || err != nil || credential.Host != "ghcr.io" {
		t.Fatalf("create = %d %s, want 200", created.Code, created.Body.String())
	}
	if strings.Contains(created.Body.String(), "hunter2") {
		t.Fatalf("create echoed the secret: %s", created.Body.String())
	}
	renamed := requestOpenAPITest(t, handler, http.MethodPatch, "/v1/registrycredentials/"+credential.ID, "application/json", `{"name":"renamed"}`)
	if renamed.Code != http.StatusOK || !strings.Contains(renamed.Body.String(), `"name":"renamed"`) {
		t.Fatalf("rename = %d %s, want 200 with the new name", renamed.Code, renamed.Body.String())
	}
	// Render's exact create body works, and every read carries Render's
	// required registry (w4/420).
	render := requestOpenAPITest(t, handler, http.MethodPost, "/v1/registrycredentials", "application/json",
		`{"name":"x","registry":"DOCKER","username":"u","authToken":"t","ownerId":"tea-a"}`)
	var rendered map[string]any
	if err := json.Unmarshal(render.Body.Bytes(), &rendered); render.Code != http.StatusOK || err != nil ||
		rendered["registry"] != "DOCKER" || rendered["host"] != "docker.io" {
		t.Fatalf("Render body = %d %s, want 200 with registry DOCKER on docker.io", render.Code, render.Body.String())
	}
	for _, field := range []string{"id", "name", "username", "registry", "updatedAt"} {
		if _, ok := rendered[field]; !ok {
			t.Errorf("create response lacks Render's required %s: %s", field, render.Body.String())
		}
	}
}

// A registry-credential create that names no workspace, or a blank one, is
// refused before any write, as Render requires ownerId; it used to land in the
// caller's default workspace (w8/355).
func TestRegistryCredentialCreateWithoutOwnerWritesNothing(t *testing.T) {
	rcStore := newFakeRCStore()
	rc := &registrycreds.Service{Base: &core.Base{Client: fakeClient(), Namespace: "default"}, Store: rcStore, Secret: newFakeRCSecretKV()}
	mux := http.NewServeMux()
	rc.RegisterREST(mux)
	handler, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{``, `,"ownerId":""`} {
		w := requestOpenAPITest(t, handler, http.MethodPost, "/v1/registrycredentials", "application/json",
			`{"name":"x","registry":"DOCKER","username":"u","authToken":"t"`+owner+`}`)
		assertOwnerRequired(t, w)
	}
	if len(rcStore.rows) != 0 {
		t.Fatalf("a refused create stored %v", rcStore.rows)
	}
}

// Every create Render's pinned schema requires ownerId on is refused without
// one, or with a blank one, before its handler runs; webhooks refuse in their
// own handler (WEBHOOK_OWNER_REQUIRED). Render answers no create in a workspace
// the client did not name (w8/355). The service and Postgres creates answer in
// Render's words (createOwnerRequired), and the Key Value create's handler
// refuses it in Render's turn, after the name
// (TestRenderKeyValueCreateAnswersItsRefusalsInRendersWordsAndOrder, w6/m1169).
func TestRenderCreatesRequireANamedOwner(t *testing.T) {
	creates := map[string]string{
		"/v1/services":            `{"name":"web","type":"web_service"%s}`,
		"/v1/postgres":            `{"name":"db"%s}`,
		"/v1/env-groups":          `{"name":"shared"%s}`,
		"/v1/build-sources":       `{"name":"src"%s}`,
		"/v1/registrycredentials": `{"name":"x","registry":"DOCKER","username":"u","authToken":"t"%s}`,
		"/v1/projects":            `{"name":"proj","environments":[{"name":"Production"}]%s}`,
		"/v1/sandboxes":           `{"plan":"starter"%s}`,
		"/v1/sandbox-groups":      `{"name":"group"%s}`,
	}
	reached := 0
	mux := http.NewServeMux()
	for path := range creates {
		mux.HandleFunc("POST "+path, func(w http.ResponseWriter, _ *http.Request) {
			reached++
			w.WriteHeader(http.StatusNoContent)
		})
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	for path, body := range creates {
		for _, owner := range []string{``, `,"ownerId":""`} {
			w := requestOpenAPITest(t, h, http.MethodPost, path, "application/json", fmt.Sprintf(body, owner))
			if reached != 0 {
				t.Fatalf("POST %s %s reached its handler", path, fmt.Sprintf(body, owner))
			}
			switch path {
			case "/v1/services":
				assertRefused(t, w, http.StatusBadRequest, "ownerID is a required field")
			case "/v1/postgres":
				assertRefused(t, w, http.StatusNotFound, "not found")
			default:
				assertOwnerRequired(t, w)
			}
		}
		if w := requestOpenAPITest(t, h, http.MethodPost, path, "application/json", fmt.Sprintf(body, `,"ownerId":"tea-a"`)); w.Code != http.StatusNoContent {
			t.Fatalf("POST %s naming its owner = %d %s, want it to reach the handler", path, w.Code, w.Body.String())
		}
		reached = 0
	}

	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range contract.document.Paths.Map() {
		for _, operation := range item.Operations() {
			if operation.RequestBody == nil || operation.RequestBody.Value == nil {
				continue
			}
			media := operation.RequestBody.Value.Content.Get("application/json")
			if media == nil || media.Schema == nil || media.Schema.Value == nil {
				continue
			}
			body := media.Schema.Value
			if owner := body.Properties["ownerId"]; slices.Contains(body.Required, "ownerId") && (owner == nil || owner.Value == nil || owner.Value.MinLength == 0) {
				t.Errorf("%s requires ownerId but admits a blank one", operation.OperationID)
			}
		}
	}
}

// assertRefused checks a refusal in one of Render's sentences, which carries
// no code.
func assertRefused(t *testing.T, w *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	var refusal struct{ Code, Message string }
	if err := json.Unmarshal(w.Body.Bytes(), &refusal); w.Code != status || err != nil || refusal.Code != "" || refusal.Message != message {
		t.Fatalf("= %d %s, want %d %q", w.Code, w.Body.String(), status, message)
	}
}

func assertOwnerRequired(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	var refusal struct {
		Code, Message string
		Params        map[string]any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &refusal); w.Code != http.StatusBadRequest || err != nil ||
		refusal.Code != "OWNER_REQUIRED" || refusal.Message != "ownerId is required" || refusal.Params["field"] != "ownerId" {
		t.Fatalf("= %d %s, want 400 OWNER_REQUIRED naming ownerId", w.Code, w.Body.String())
	}
}

// w4/470: every retired alias answers the same JSON 404 as any other miss,
// not Go's plain-text "404 page not found", and says nothing about a
// replacement or the resource.
func TestRetiredPublicRESTAliasesAnswerJSONNotFound(t *testing.T) {
	h, err := newRenderRequestValidator(http.NewServeMux())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/v1/apps"},
		{http.MethodGet, "/v1/apps/srv-x"},
		{http.MethodGet, "/v1/databases"},
		{http.MethodGet, "/v1/registry-credentials"},
		{http.MethodGet, "/v1/webhooks/endpoints"},
		{http.MethodGet, "/v1/postgres/dpg-x/exports"},
		{http.MethodGet, "/v1/postgres/dpg-x/recovery-info"},
	} {
		w := requestOpenAPITest(t, h, tc.method, tc.path, "", "")
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s status=%d, want 404", tc.method, tc.path, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s %s content-type=%q, want application/json", tc.method, tc.path, ct)
		}
		if !strings.Contains(w.Body.String(), `"id":"not_found"`) {
			t.Errorf("%s %s body=%q, want the shared not_found error", tc.method, tc.path, w.Body.String())
		}
	}
}

// TestSandboxListQueryExtensionsPassTheGate admits Render's live
// list-sandboxes `name` (CLI v2.36 `sandboxes list --name`, w5/m287) and
// cursor/limit past the gate, which the pin predates; the production walk
// found `name` refused there while handler tests passed. A parameter it does
// not declare is ignored, as Render's list ignores one (w6/335).
func TestSandboxListQueryExtensionsPassTheGate(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/sandboxes", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]int{
		"?ownerId=tea-a&name=my%20agent": http.StatusOK,
		"?ownerId=tea-a&cursor=" + issuedCursor("list-sandboxes", "sbx-1") + "&limit=20": http.StatusOK,
		"?ownerId=tea-a&cursor=sbx-1&limit=20":                                           http.StatusBadRequest,
		"?ownerId=tea-a&nonsense=1":                                                      http.StatusOK,
		"?ownerId=tea-a&limit=0&nonsense=1":                                              http.StatusBadRequest,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/sandboxes"+query, nil))
		if rec.Code != want {
			t.Errorf("GET /v1/sandboxes%s = %d %s, want %d", query, rec.Code, rec.Body, want)
		}
	}
}

// w8/m442: Render's 2026-11-16 contract (round 8) adds the `build` filter to
// list-logs, subscribe-logs and list-logs-values, so the gate admits it on all
// three. Its values `label` enum did not gain `build`, but Render's live read
// takes label=build and lists a service's builds (read 2026-12-23, w6/348),
// so the gate admits it too, and refuses a label Render does not take.
func TestRenderRequestValidatorAdmitsTheLogsBuildFilter(t *testing.T) {
	mux := http.NewServeMux()
	for _, pattern := range []string{"GET /v1/logs", "GET /v1/logs/values", "GET /v1/logs/subscribe"} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"/v1/logs?ownerId=tea-x&resource=srv-x&build=dep-a&build=dep-b&limit=5",
		"/v1/logs/subscribe?ownerId=tea-x&resource=srv-x&build=dep-a",
		"/v1/logs/values?ownerId=tea-x&resource=srv-x&label=instance&build=dep-a",
	} {
		if w := requestOpenAPITest(t, h, http.MethodGet, path, "", ""); w.Code != http.StatusNoContent {
			t.Errorf("%s = %d %s, want admitted", path, w.Code, w.Body)
		}
	}
	if w := requestOpenAPITest(t, h, http.MethodGet, "/v1/logs/values?ownerId=tea-x&resource=srv-x&label=build", "", ""); w.Code != http.StatusNoContent {
		t.Errorf("label=build = %d %s, want admitted", w.Code, w.Body)
	}
	if w := requestOpenAPITest(t, h, http.MethodGet, "/v1/logs/values?ownerId=tea-x&resource=srv-x&label=deploy", "", ""); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "invalid label: deploy") {
		t.Errorf("label=deploy = %d %s, want Render's 400", w.Code, w.Body)
	}
}
