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
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// w3/m475: the pinned Render CLI's log viewer pages with limit=1000, so
// list-logs admits 1 to 1000. Every other operation, the two other log routes
// included, keeps the pinned 1 to 100, and each refuses a limit past it in
// Render's words (w6/361).
func TestRenderListLogsAdmitsTheCLIPageLimit(t *testing.T) {
	mux := http.NewServeMux()
	for _, pattern := range []string{"GET /v1/logs", "GET /v1/logs/values", "GET /v1/logs/subscribe", "GET /v1/services"} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path    string
		message string // "" means admitted
	}{
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=1", ""},
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=101", ""},
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=1000", ""},
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=1001", "invalid limit: too large"},
		// A zero is the handler's to refuse, after the scope (w6/369).
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=0", ""},
		{"/v1/logs/values?ownerId=tea-a&resource=srv-x&label=level&limit=0", ""},
		{"/v1/logs/subscribe?ownerId=tea-a&resource=srv-x&limit=0", ""},
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=-5", "invalid limit: negative"},
		{"/v1/logs?ownerId=tea-a&resource=srv-x&limit=abc", `invalid limit: \"abc\"`},
		{"/v1/logs/subscribe?ownerId=tea-a&resource=srv-x&limit=1000", "invalid limit: too large"},
		// Render's project/environment/region scope is admitted on all three
		// log endpoints (w4/m596), and w3/m505's filterDocument stays admitted on tail.
		{"/v1/logs/subscribe?ownerId=tea-a&resource=srv-x&replayRequests=false", ""},
		{"/v1/logs/subscribe?ownerId=tea-a&resource=srv-x&replayRequests=2026-12-25T10%3A00%3A00.000Z", ""},
		{"/v1/logs/subscribe?ownerId=tea-a&project=prj-x&type=app&filterDocument=%7B%22filters%22%3A%5B%5D%2C%22version%22%3A1%7D", ""},
		{"/v1/logs?ownerId=tea-a&project=prj-x&resource=srv-x", ""},
		{"/v1/logs?ownerId=tea-a&project=prj-x&environment=evm-x&region=oregon", ""},
		{"/v1/logs/values?ownerId=tea-a&project=prj-x&environment=evm-x&region=oregon&label=level", ""},
		{"/v1/logs/values?ownerId=tea-a&resource=srv-x&label=level&limit=1000", "invalid limit: too large"},
		{"/v1/services?limit=1000", "invalid limit: too large"},
	} {
		w := requestOpenAPITest(t, h, http.MethodGet, tc.path, "", "")
		if tc.message == "" {
			if w.Code != http.StatusNoContent {
				t.Errorf("%s = %d %s, want admitted", tc.path, w.Code, w.Body)
			}
			continue
		}
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"message":"`+tc.message+`"`) {
			t.Errorf("%s = %d %s, want 400 %q", tc.path, w.Code, w.Body, tc.message)
		}
	}
}

// w6/361: through the composed server, every REST list refuses a limit in
// the sentences Render's live lists answer (read 2026-12-23 on 30 lists with
// the reference account's Render CLI login). Render reads the first limit as
// a base-10 int64, so a sign and leading zeros pass, and a blank one is
// absent. Each sentence repeats the value only when it is made of an id's
// characters (core.IDCharacters, ADR006).
func TestRESTListsRefuseALimitInRendersWords(t *testing.T) {
	h := newCensusEnv(t).h // the composed server with every list wired, sandboxes included
	const (
		srv     = "srv-c185th5c2rvvnhbfiltg"
		group   = "sbg-d0000000000000000000"
		logs    = "/v1/logs?ownerId=tea-a&resource=" + srv + "&"
		values  = "/v1/logs/values?ownerId=tea-a&label=level&resource=" + srv + "&"
		tail    = "/v1/logs/subscribe?ownerId=tea-a&resource=" + srv + "&"
		history = "invalid limit: must be between 1 and 100"
	)
	for _, tc := range []struct {
		path, message, code string
	}{
		// The shared parser, on a top-level list, a service's lists, a
		// datastore list, and the three log reads.
		{"/v1/services?limit=abc", `invalid limit: "abc"`, ""},
		{"/v1/services?limit=-abc", `invalid limit: "-abc"`, ""},
		{"/v1/services?limit=1e2", `invalid limit: "1e2"`, ""},
		{"/v1/services?limit=99999999999999999999", `invalid limit: "99999999999999999999"`, ""},
		{"/v1/services?limit=1.5", "invalid limit", ""},
		{"/v1/services?limit=%205", "invalid limit", ""},
		{"/v1/services?limit=sk-live-M1214MARKER", "invalid limit", ""},
		{"/v1/services?limit=abc&limit=5", `invalid limit: "abc"`, ""},
		{"/v1/services?limit=-1", "invalid limit: negative", ""},
		{"/v1/services?limit=101", "invalid limit: too large", ""},
		{"/v1/services?limit=9223372036854775807", "invalid limit: too large", ""},
		{"/v1/services/" + srv + "/deploys?limit=-1", "invalid limit: negative", ""},
		{"/v1/services/" + srv + "/events?limit=abc", `invalid limit: "abc"`, ""},
		{"/v1/postgres?limit=101", "invalid limit: too large", ""},
		{"/v1/env-groups?limit=-1", "invalid limit: negative", ""},
		{logs + "limit=1001", "invalid limit: too large", ""},
		{logs + "limit=-1", "invalid limit: negative", ""},
		{logs + "limit=abc", `invalid limit: "abc"`, ""},
		{values + "limit=101", "invalid limit: too large", ""},
		{tail + "limit=101", "invalid limit: too large", ""},
		// A zero: the log reads' sentence, which they answer once the scope
		// holds (TestRenderLogReadsAnswerAScopeTheyCannotFindInRendersWords),
		// and the sandbox lists' below. Render's other lists take it
		// (TestRESTListsAnswerAZeroLimitAsRendersDo, w6/m1164).
		// The sandbox lists: a zero in their own words, and the group list
		// with the pinned vocabulary's code.
		{"/v1/sandboxes?ownerId=tea-a&limit=0", "invalid limit: must be at least 1", ""},
		{"/v1/sandboxes?ownerId=tea-a&limit=abc", `invalid limit: "abc"`, ""},
		{"/v1/sandboxes?ownerId=tea-a&limit=101", "invalid limit: too large", ""},
		{"/v1/sandbox-groups?ownerId=tea-a&limit=0", "invalid limit: must be at least 1", "invalid_limit"},
		{"/v1/sandbox-groups?ownerId=tea-a&limit=-1", "invalid limit: negative", "invalid_limit"},
		// The sandbox image and snapshot lists: one sentence for any value.
		{"/v1/sandbox-groups/" + group + "/builds?limit=0", `invalid limit "0": must be between 1 and 100`, "invalid_limit"},
		{"/v1/sandbox-groups/" + group + "/builds?limit=-0", `invalid limit "-0": must be between 1 and 100`, "invalid_limit"},
		{"/v1/sandbox-groups/" + group + "/builds?limit=1.5", history, "invalid_limit"},
		{"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&limit=abc", `invalid limit "abc": must be between 1 and 100`, "invalid_limit"},
		{"/v1/sandbox-groups/" + group + "/snapshots?ownerId=tea-a&limit=101", `invalid limit "101": must be between 1 and 100`, "invalid_limit"},
	} {
		rec := do(t, h, http.MethodGet, tc.path, testToken, "")
		var body struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != http.StatusBadRequest || body.Message != tc.message || body.Code != tc.code {
			t.Errorf("GET %s = %d %s, want 400 %q (code %q)", tc.path, rec.Code, rec.Body, tc.message, tc.code)
		}
	}
	// A log read's zero limit answers after a resource it cannot find, as
	// Render's does (read live 2026-12-24, w6/369).
	for _, path := range []string{logs + "limit=0", logs + "limit=-0", values + "limit=0", tail + "limit=0"} {
		if rec := do(t, h, http.MethodGet, path, testToken, ""); rec.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d %s, want the resource's 404", path, rec.Code, rec.Body)
		}
	}
	// A blank first limit is absent, and a sign, leading zeros and a second
	// value Render does not read pass the gate.
	for _, path := range []string{
		"/v1/services?limit=", "/v1/services?limit", "/v1/services?limit=&limit=abc", "/v1/services?limit=%2B5",
		"/v1/services?limit=05", "/v1/services?limit=5&limit=abc", "/v1/services/" + srv + "/deploys?limit=",
		logs + "limit=", values + "limit=", "/v1/sandbox-groups?ownerId=tea-a&limit=",
	} {
		rec := do(t, h, http.MethodGet, path, testToken, "")
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code >= http.StatusBadRequest && strings.Contains(body.Message, "limit") {
			t.Errorf("GET %s = %d %s, want the limit admitted", path, rec.Code, rec.Body)
		}
	}
}

// Like the path-pattern overrides (TestRenderPathParameterOverridesOnlyWiden),
// a raised maximum may only widen Render's contract, and only on the operation
// that names it: the shared limitParam component keeps Render's bound for
// everyone else.
func TestRenderQueryMaximumsOnlyWiden(t *testing.T) {
	pristine, err := openapi3.NewLoader().LoadFromData(renderOpenAPISource)
	if err != nil {
		t.Fatal(err)
	}
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	for operationID, maxima := range renderQueryMaximumCompatibility {
		item, operation := findRenderOperation(t, pristine, operationID)
		widenedItem, widenedOperation := findRenderOperation(t, contract.document, operationID)
		for name, maximum := range maxima {
			original := queryParameterSchema(item, operation, name)
			if original == nil || original.Max == nil {
				t.Errorf("%s: query parameter %q declares no maximum upstream; the override is dead weight", operationID, name)
				continue
			}
			if maximum <= *original.Max {
				t.Errorf("%s: %q maximum %g does not raise Render's %g; this layer may only widen", operationID, name, maximum, *original.Max)
			}
			widened := queryParameterSchema(widenedItem, widenedOperation, name)
			if widened == nil || widened.Max == nil || *widened.Max != maximum {
				t.Errorf("%s: the loaded contract's %q maximum is not %g", operationID, name, maximum)
				continue
			}
			if (widened.Min == nil) != (original.Min == nil) || (widened.Min != nil && *widened.Min != *original.Min) {
				t.Errorf("%s: raising %q's maximum moved its minimum", operationID, name)
			}
		}
	}

	// Every query parameter no entry names keeps its pinned maximum.
	for path, widenedItem := range contract.document.Paths.Map() {
		item := pristine.Paths.Value(path)
		for method, widenedOperation := range widenedItem.Operations() {
			operation := item.GetOperation(method)
			for _, ref := range slices.Concat(widenedItem.Parameters, widenedOperation.Parameters) {
				if ref.Value.In != openapi3.ParameterInQuery || ref.Value.Schema == nil {
					continue
				}
				name := ref.Value.Name
				if _, raised := renderQueryMaximumCompatibility[compatOperationID(operation.OperationID)][name]; raised {
					continue
				}
				original := queryParameterSchema(item, operation, name)
				widened := ref.Value.Schema.Value
				if original != nil && original.Max != nil && (widened.Max == nil || *widened.Max != *original.Max) {
					t.Errorf("%s %s: %q maximum moved from Render's %g with no entry naming it", method, path, name, *original.Max)
				}
			}
		}
	}
}

func queryParameterSchema(item *openapi3.PathItem, operation *openapi3.Operation, name string) *openapi3.Schema {
	for _, params := range []openapi3.Parameters{item.Parameters, operation.Parameters} {
		for _, ref := range params {
			if ref != nil && ref.Value != nil && ref.Value.In == openapi3.ParameterInQuery && ref.Value.Name == name &&
				ref.Value.Schema != nil {
				return ref.Value.Schema.Value
			}
		}
	}
	return nil
}
