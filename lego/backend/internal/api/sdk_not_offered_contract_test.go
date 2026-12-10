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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

// w3/182: the calls of Render's SDK v1.13.0 for sandbox ports at a public URL
// (private alpha on Render) and a sandbox create that mounts a shared
// filesystem (alpha), as internal/sandbox/testdata/sdk-v1.15.0-contract.json
// records them (unchanged since v1.13.0), go through the composed server and
// each gets the refusal the contract names: a sentence saying the feature is
// not offered, which both SDKs raise as a ClientError carrying it. The shared-filesystem list and
// create are served since w6/m888 (TestSDKSharedFilesystemListAndCreateAreServed).
// w22/053 added the run operations `sync` and `session` of the generated
// clients' connect-sandbox-run, which bex does not serve either: the gate lets
// `session` through ahead of the pin (renderPathParameterEnumCompatibility),
// and neither refusal reads or resumes a sandbox.
//
// The contract's 404 routes are exactly the ones sandbox.NotOfferedRoutes
// mounts, so a route added to either side without the other fails here. A
// refused input of an operation bex serves (a create field, a run operation)
// answers 400 on its own route.
func TestSDKNotOfferedCallsAreRefusedByName(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sandbox", "testdata", "sdk-v1.15.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		NotOffered struct {
			Requests map[string]struct {
				Method  string          `json:"method"`
				Path    string          `json:"path"`
				Body    json.RawMessage `json:"body"`
				Refusal struct {
					Status  int    `json:"status"`
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"refusal"`
			} `json:"requests"`
		} `json:"notOffered"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	handler := notOfferedServer(t)
	bind := strings.NewReplacer("$SANDBOX", "sbx-"+strings.Repeat("s", 20), "$OWNER", "tea-bex", "$PORT", "8080").Replace
	pattern := strings.NewReplacer("$SANDBOX", "{id}", "$PORT", "{port}").Replace

	var routes []string
	for name, tc := range c.NotOffered.Requests {
		if path, _, _ := strings.Cut(tc.Path, "?"); tc.Refusal.Status == http.StatusNotFound {
			routes = append(routes, tc.Method+" /v1"+pattern(path))
		}
		t.Run(name, func(t *testing.T) {
			body := ""
			if len(tc.Body) > 0 {
				body = bind(string(tc.Body))
			}
			rec := do(t, handler, tc.Method, "/v1"+bind(tc.Path), testToken, body)
			// Python parses the body as JSON before it raises, and both SDKs
			// put its message in the error.
			var got struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("= %d %q, which is not the JSON error the SDKs parse: %v", rec.Code, rec.Body, err)
			}
			if rec.Code != tc.Refusal.Status || got.Message != tc.Refusal.Message || got.Code != tc.Refusal.Code {
				t.Errorf("= %d %s, want %d with code %q and message %q", rec.Code, rec.Body, tc.Refusal.Status, tc.Refusal.Code, tc.Refusal.Message)
			}
			if anonymous := do(t, handler, tc.Method, "/v1"+bind(tc.Path), "", body); anonymous.Code != http.StatusUnauthorized {
				t.Errorf("with no credential = %d %s, want 401", anonymous.Code, anonymous.Body)
			}
		})
	}
	slices.Sort(routes)
	if mounted := slices.Sorted(maps.Keys(sandbox.NotOfferedRoutes)); !slices.Equal(routes, mounted) {
		t.Errorf("the SDK contract refuses the routes %v, and bex-api mounts %v", routes, mounted)
	}
}

// w22/053: renderPathParameterEnumCompatibility only adds values the pin
// lacks, and the loaded gate keeps every pinned value beside them. A value the
// pin carries is dead weight, so the re-pin that carries it fails here until
// its entry goes. A run operation outside the widened enum still gets the
// gate's own refusal, not the Service's.
func TestRenderPathParameterEnumsOnlyWiden(t *testing.T) {
	pristine, err := openapi3.NewLoader().LoadFromData(renderOpenAPISource)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	pathEnum := func(item *openapi3.PathItem, operation *openapi3.Operation, name string) []any {
		for _, ref := range slices.Concat(item.Parameters, operation.Parameters) {
			if ref != nil && ref.Value != nil && ref.Value.In == openapi3.ParameterInPath && ref.Value.Name == name &&
				ref.Value.Schema != nil && ref.Value.Schema.Value != nil {
				return ref.Value.Schema.Value.Enum
			}
		}
		return nil
	}
	for operationID, enums := range renderPathParameterEnumCompatibility {
		item, operation := findRenderOperation(t, pristine, operationID)
		widenedItem, widenedOperation := findRenderOperation(t, contract.document, operationID)
		for name, values := range enums {
			pinned := pathEnum(item, operation, name)
			if len(pinned) == 0 {
				t.Errorf("%s: path parameter %q has no pinned enum; the entry is dead weight", operationID, name)
				continue
			}
			want := slices.Clone(pinned)
			for _, value := range values {
				if slices.Contains(pinned, any(value)) {
					t.Errorf("%s: the pinned %q enum carries %q now; remove it from renderPathParameterEnumCompatibility", operationID, name, value)
					continue
				}
				want = append(want, value)
			}
			if got := pathEnum(widenedItem, widenedOperation, name); !slices.Equal(got, want) {
				t.Errorf("%s: the gate's %q enum is %v, want %v", operationID, name, got, want)
			}
		}
	}

	rec := do(t, notOfferedServer(t), http.MethodPost, "/v1/sandboxes/sbx-"+strings.Repeat("s", 20)+"/runs/attach/token?ownerId=tea-bex", testToken, "")
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "operation must be one of sync|stream|session") {
		t.Errorf("an unknown run operation = %d %s, want the gate's 400 naming the enum", rec.Code, rec.Body)
	}
}

// w6/m888 t003: the SDK v1.13.0 sharedFilesystems.create() and list()
// requests the contract records go through the composed server: create answers
// 201 with Render's SharedFilesystem, the same create again 200 with the same
// id (both statuses the SDK accepts), and list a plain array holding it.
func TestSDKSharedFilesystemListAndCreateAreServed(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "sandbox", "testdata", "sdk-v1.15.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	type request struct {
		Method  string          `json:"method"`
		Path    string          `json:"path"`
		Body    json.RawMessage `json:"body"`
		Success []int           `json:"success"`
	}
	var c struct {
		Requests struct {
			Create request `json:"sharedFilesystems.create"`
			List   request `json:"sharedFilesystems.list"`
		} `json:"requests"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	create, list := c.Requests.Create, c.Requests.List
	if create.Method != http.MethodPost || list.Method != http.MethodGet {
		t.Fatalf("the contract has no served sharedFilesystems.create and list: %+v %+v", create, list)
	}
	bind := strings.NewReplacer("$OWNER", "tea-bex").Replace
	var body struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(create.Body, &body); err != nil {
		t.Fatal(err)
	}
	handler := notOfferedServer(t)
	send := func(r request) *httptest.ResponseRecorder {
		t.Helper()
		payload := ""
		if len(r.Body) > 0 {
			payload = bind(string(r.Body))
		}
		rec := do(t, handler, r.Method, "/v1"+bind(r.Path), testToken, payload)
		if !slices.Contains(r.Success, rec.Code) {
			t.Fatalf("%s %s = %d %s, which the SDK does not accept (%v)", r.Method, r.Path, rec.Code, rec.Body, r.Success)
		}
		return rec
	}

	first := send(create)
	again := send(create)
	if first.Code != http.StatusCreated || again.Code != http.StatusOK {
		t.Fatalf("create twice = %d then %d, want 201 then 200", first.Code, again.Code)
	}
	created := servedSharedFilesystem(t, first.Body.Bytes(), "tea-bex", body.Name)
	if same := servedSharedFilesystem(t, again.Body.Bytes(), "tea-bex", body.Name); same != created {
		t.Fatalf("the same create again = %+v, want %+v unchanged", same, created)
	}
	listed := send(list)
	var items []json.RawMessage
	if err := json.Unmarshal(listed.Body.Bytes(), &items); err != nil || len(items) != 1 {
		t.Fatalf("list = %s, want a plain array of one", listed.Body)
	}
	if got := servedSharedFilesystem(t, items[0], "tea-bex", body.Name); got != created {
		t.Fatalf("listed %+v, want %+v", got, created)
	}
}
