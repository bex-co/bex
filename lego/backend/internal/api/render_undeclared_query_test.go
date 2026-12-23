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
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w6/335: how Render's live API answered `?foo=bar` on each GET, in a
// read-only sweep of the reference account on 2026-12-22 (ADR018 § API
// contract). The sentences are Render's; the operations are the ones read.
const (
	renderFilterFieldFoo = "invalid filter parameter: foo is not a valid field"
	renderSchemaPathFoo  = `could not parse filter parameters: schema: invalid path "foo"`
	renderIgnoredFoo     = "" // 200, the parameter ignored
)

var renderUndeclaredQueryRead = map[string]string{
	"list-services":                      renderFilterFieldFoo,
	"list-deploys":                       renderFilterFieldFoo,
	"get-env-vars-for-service":           renderFilterFieldFoo,
	"list-secret-files-for-service":      renderFilterFieldFoo,
	"list-events":                        renderFilterFieldFoo,
	"list-headers":                       renderFilterFieldFoo,
	"list-routes":                        renderFilterFieldFoo,
	"list-custom-domains":                renderFilterFieldFoo,
	"list-job":                           renderFilterFieldFoo,
	"list-env-groups":                    renderFilterFieldFoo,
	"list-blueprints":                    renderFilterFieldFoo,
	"list-projects":                      renderFilterFieldFoo,
	"list-registry-credentials":          renderFilterFieldFoo,
	"list-build-sources":                 renderFilterFieldFoo,
	"get-env-vars-for-build-source":      renderFilterFieldFoo,
	"list-secret-files-for-build-source": renderFilterFieldFoo,
	"list-owners":                        renderFilterFieldFoo,

	"list-postgres":                renderSchemaPathFoo,
	"list-key-value":               renderSchemaPathFoo,
	"list-redis":                   renderSchemaPathFoo,
	"list-disks":                   renderSchemaPathFoo,
	"list-environments":            renderSchemaPathFoo,
	"list-webhooks":                renderSchemaPathFoo,
	"list-webhook-events":          renderSchemaPathFoo,
	"listWorkflows":                renderSchemaPathFoo,
	"list-logs":                    renderSchemaPathFoo,
	"list-logs-values":             renderSchemaPathFoo,
	"subscribe-logs":               renderSchemaPathFoo,
	"list-resource-log-streams":    renderSchemaPathFoo,
	"list-notification-overrides":  renderSchemaPathFoo,
	"list-owner-audit-logs":        renderSchemaPathFoo,
	"list-organization-audit-logs": renderSchemaPathFoo,

	"get-user":                                renderIgnoredFoo,
	"retrieve-owner":                          renderIgnoredFoo,
	"retrieve-owner-members":                  renderIgnoredFoo,
	"retrieve-owner-notification-settings":    renderIgnoredFoo,
	"retrieve-service-notification-overrides": renderIgnoredFoo,
	"retrieve-service":                        renderIgnoredFoo,
	"retrieve-deploy":                         renderIgnoredFoo,
	"list-instances":                          renderIgnoredFoo,
	"retrieve-service-outbound-ips":           renderIgnoredFoo,
	"retrieve-event":                          renderIgnoredFoo,
	"retrieve-postgres":                       renderIgnoredFoo,
	"retrieve-postgres-connection-info":       renderIgnoredFoo,
	"retrieve-postgres-recovery-info":         renderIgnoredFoo,
	"list-postgres-export":                    renderIgnoredFoo,
	"list-postgres-users":                     renderIgnoredFoo,
	"list-postgres-processes":                 renderIgnoredFoo,
	"list-postgres-top-queries":               renderIgnoredFoo,
	"list-postgres-sizes":                     renderIgnoredFoo,
	"list-postgres-table-scans":               renderIgnoredFoo,
	"retrieve-project":                        renderIgnoredFoo,
	"retrieve-environment":                    renderIgnoredFoo,
	"retrieve-maintenance":                    renderIgnoredFoo,
	"list-sandboxes":                          renderIgnoredFoo,
	"list-sandbox-groups":                     renderIgnoredFoo,
	"retrieve-sandbox-group":                  renderIgnoredFoo,
	"list-sandbox-group-credentials":          renderIgnoredFoo,
	"list-sandbox-builds":                     renderIgnoredFoo,
	"list-sandbox-snapshots":                  renderIgnoredFoo,
}

var renderPathParameter = regexp.MustCompile(`\{[^}]+\}`)

// renderPathFixture fills a Render path's parameters with ids their pinned
// patterns accept.
func renderPathFixture(path string) string {
	ids := map[string]string{
		"{blueprintId}": "exs-", "{diskId}": "dsk-", "{jobId}": "job-", "{eventId}": "evt-",
		"{maintenanceRunID}": "mrn-", "{buildId}": "sbb-", "{webhookId}": "whk-", "{execId}": "exe-",
		"{sandboxGroupId}": "sbg-", "{snapshotId}": "snp-", "{ownerId}": "tea-", "{serviceId}": "srv-",
		"{postgresId}": "dpg-", "{projectId}": "prj-", "{environmentId}": "evm-", "{deployId}": "dep-",
	}
	return renderPathParameter.ReplaceAllStringFunc(path, func(parameter string) string {
		switch parameter {
		case "{sandboxId}":
			return "sbx-c185th5c2rvvnhbfiltgc185t"
		case "{port}", "{stepSeq}", "{attempt}":
			return "1"
		}
		return ids[parameter] + "c185th5c2rvvnhbfiltg"
	})
}

// echoQueryValidator is the request validator over a mux that serves every
// path of the pinned document and answers each request with the raw query its
// handler read.
func echoQueryValidator(t *testing.T) http.Handler {
	t.Helper()
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	for path, item := range contract.document.Paths.Map() {
		for method := range item.Operations() {
			mux.HandleFunc(method+" /v1"+path, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(r.URL.RawQuery))
			})
		}
	}
	h, err := newRenderRequestValidator(mux)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// requiredQueryFixture gives each read's required query parameters a value.
func requiredQueryFixture(t *testing.T, operationID string) string {
	t.Helper()
	contract, _ := renderContractOnce()
	item, operation := findRenderOperation(t, contract.document, operationID)
	values := map[string]string{
		"ownerId": "tea-c185th5c2rvvnhbfiltg", "projectId": "prj-c185th5c2rvvnhbfiltg", "label": "level",
	}
	var query []string
	for _, ref := range slices.Concat(item.Parameters, operation.Parameters) {
		if ref.Value.In == "query" && ref.Value.Required {
			query = append(query, ref.Value.Name+"="+values[ref.Value.Name])
		}
	}
	return strings.Join(query, "&")
}

func renderOperationPath(t *testing.T, operationID string) string {
	t.Helper()
	contract, _ := renderContractOnce()
	for path, item := range contract.document.Paths.Map() {
		if operation := item.Get; operation != nil && operation.OperationID == operationID {
			return path
		}
	}
	t.Fatalf("%s is not a GET of the pinned document", operationID)
	return ""
}

func messageOf(t *testing.T, body []byte) string {
	t.Helper()
	var envelope struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return envelope.Message
}

// TestUndeclaredQueryAnswersAsRenderDoes pins each read's answer to an
// undeclared parameter: Render's sentence on the lists that refuse one, and
// the read itself, without the parameter, on the others.
func TestUndeclaredQueryAnswersAsRenderDoes(t *testing.T) {
	h := echoQueryValidator(t)
	for operationID, want := range renderUndeclaredQueryRead {
		query := requiredQueryFixture(t, operationID)
		target := "/v1" + renderPathFixture(renderOperationPath(t, operationID)) + "?" + query
		if query != "" {
			target += "&"
		}
		w := requestOpenAPITest(t, h, http.MethodGet, target+"foo=bar", "", "")
		if want == renderIgnoredFoo {
			if w.Code != http.StatusOK || w.Body.String() != query {
				t.Errorf("%s ?foo=bar = %d %q, want the read with %q", operationID, w.Code, w.Body, query)
			}
			continue
		}
		if w.Code != http.StatusBadRequest || messageOf(t, w.Body.Bytes()) != want {
			t.Errorf("%s ?foo=bar = %d %s, want 400 %q", operationID, w.Code, w.Body, want)
		}
	}
}

// TestUndeclaredQuerySentencesNameOneEscaped: Render names one of several
// parameters at random and counts the rest in its schema sentence; bex names
// the first in sorted order, and escapes and truncates a caller's name in both.
func TestUndeclaredQuerySentencesNameOneEscaped(t *testing.T) {
	h := echoQueryValidator(t)
	long := strings.Repeat("x", 200)
	for _, tc := range []struct{ target, want string }{
		{"/v1/postgres?zeta=1&ownerId=tea-x&alpha=2", `could not parse filter parameters: schema: invalid path "alpha" (and 1 other error)`},
		{"/v1/postgres?zeta=1&alpha=2&mid=3", `could not parse filter parameters: schema: invalid path "alpha" (and 2 other errors)`},
		{"/v1/postgres?limit=abc&foo=1", renderSchemaPathFoo},
		{"/v1/postgres?bad%0Aname=1", `could not parse filter parameters: schema: invalid path "bad\nname"`},
		{"/v1/postgres?a%22b=1", `could not parse filter parameters: schema: invalid path "a\"b"`},
		{"/v1/postgres?" + long + "=1", `could not parse filter parameters: schema: invalid path "` + strings.Repeat("x", 64) + `…"`},
		{"/v1/services?zeta=1&alpha=2&mid=3", "invalid filter parameter: alpha is not a valid field"},
		{"/v1/services?limit=abc&foo=1", renderFilterFieldFoo},
		{"/v1/services?bad%0Aname=1", `invalid filter parameter: bad\nname is not a valid field`},
		{"/v1/services?" + long + "=1", "invalid filter parameter: " + strings.Repeat("x", 64) + "… is not a valid field"},
	} {
		w := requestOpenAPITest(t, h, http.MethodGet, tc.target, "", "")
		if w.Code != http.StatusBadRequest || messageOf(t, w.Body.Bytes()) != tc.want {
			t.Errorf("GET %s = %d %s, want 400 %q", tc.target, w.Code, w.Body, tc.want)
		}
	}
}

// TestIgnoredQueryReachesTheHandlerWithoutIt: a read that ignores undeclared
// parameters drops each spelling of them and keeps every other pair as sent.
func TestIgnoredQueryReachesTheHandlerWithoutIt(t *testing.T) {
	h := echoQueryValidator(t)
	w := requestOpenAPITest(t, h, http.MethodGet,
		"/v1/sandboxes?foo=1&ownerId=tea-c185th5c2rvvnhbfiltg&name=a%2Cb&fo%6F=2&limit=5&foo=3&bar", "", "")
	if want := "ownerId=tea-c185th5c2rvvnhbfiltg&name=a%2Cb&limit=5"; w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("list-sandboxes = %d %q, want the read with %q", w.Code, w.Body, want)
	}
	// A declared parameter's own check still runs once the others are gone.
	w = requestOpenAPITest(t, h, http.MethodGet, "/v1/sandboxes?foo=1&limit=abc", "", "")
	if w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "foo") {
		t.Fatalf("list-sandboxes limit=abc = %d %s, want the limit refusal", w.Code, w.Body)
	}
}

// TestEveryServedRenderOperationHasAnUndeclaredQueryAnswer: every GET bex
// serves answers as Render does, so a re-pin that adds a read declaring query
// parameters fails here until a read of Render gives it an answer. Render's
// writes were not read, so each keeps bex's own refusal
// (TestRenderRequestValidatorNamesUnsupportedQuery).
func TestEveryServedRenderOperationHasAnUndeclaredQueryAnswer(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	mux := NewServer(&core.Base{}, Deps{}).restHandler()
	for path, item := range contract.document.Paths.Map() {
		for method, operation := range item.Operations() {
			target := "/v1" + renderPathParameter.ReplaceAllString(path, "fixture")
			if _, pattern := mux.Handler(httptest.NewRequest(method, target, nil)); pattern == "" {
				continue
			}
			answer := contract.undeclaredQuery[operation]
			if method == http.MethodGet && answer == undeclaredQueryNamed {
				t.Errorf("GET %s (%s) has no Render answer to an undeclared parameter", path, operation.OperationID)
			}
			if method != http.MethodGet && answer != undeclaredQueryNamed {
				t.Errorf("%s %s (%s) answers %d, but no write of Render's was read", method, path, operation.OperationID, answer)
			}
		}
	}
	for operationID := range renderUndeclaredQueryAnswers {
		findRenderOperation(t, contract.document, operationID)
	}
}
