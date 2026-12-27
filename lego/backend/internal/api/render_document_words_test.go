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
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// documentWords is a refusal the request gate words from the pinned
// document's schema (safeRenderValidationMessage, parameterConstraintMessage).
// No live answer of Render's read so far is worded so, so one of these says
// that nobody recorded what Render answers.
var documentWords = regexp.MustCompile(`^(invalid query parameter ".*"|request does not match the Render API schema|\w+ must be (one of|an integer|between)\b.*|\w+` +
	regexp.QuoteMeta(core.TimeRefusalSentence("")) + `)$`)

// renderDocumentWorded is each `<operation> | <parameter>` whose refusal stays
// in those words, and why.
var renderDocumentWorded = map[string]string{
	"list-services | includePreviews": "Render answers 500 to a value that is no boolean, which bex does not copy (ADR018 § API contract)",
}

// documentWordedQueries sends h, the request gate over an echo, five values of
// every query parameter of every Render GET bex serves: an unknown, a blank, a
// padded, a negative and a huge one, and, for a parameter the document lists
// values for, two of them joined by a comma. It returns each parameter refused
// in the document's words with one such refusal.
func documentWordedQueries(t *testing.T, contract *renderOpenAPIContract, h http.Handler) map[string]string {
	t.Helper()
	worded := map[string]string{}
	for path, item := range contract.document.Paths.Map() {
		if item.Get == nil {
			continue
		}
		operationID, target := item.Get.OperationID, "/v1"+renderPathFixture(path)
		if renderOperationOmissions[operationID] != "" {
			continue
		}
		send := func(query url.Values) (int, string) {
			w := requestOpenAPITest(t, h, http.MethodGet, target+"?"+query.Encode(), "", "")
			if w.Code < http.StatusBadRequest {
				return w.Code, ""
			}
			return w.Code, messageOf(t, w.Body.Bytes())
		}
		base, err := url.ParseQuery(requiredQueryFixture(t, operationID))
		if err != nil {
			t.Fatal(err)
		}
		if renderLogReads[operationID] {
			// bex judges these itself, so its contract does not require them.
			base.Set("ownerId", "tea-c185th5c2rvvnhbfiltg")
			if operationID == "list-logs-values" {
				base.Set("label", "level")
			}
		}
		if code, message := send(base); code >= http.StatusBadRequest {
			t.Errorf("GET %s?%s = %d %q, want a read the gate passes on", target, base.Encode(), code, message)
		}
		for name := range contract.allowedQuery[item.Get] {
			values := []string{"not_a_value", "", " padded", "-1", "99999999999999999999"}
			for _, parameters := range []openapi3.Parameters{item.Parameters, item.Get.Parameters} {
				if parameter := parameters.GetByInAndName(openapi3.ParameterInQuery, name); parameter != nil {
					listed := enumValues(parameter.Schema.Value)
					if items := parameter.Schema.Value.Items; items != nil {
						listed = append(listed, enumValues(items.Value)...)
					}
					if len(listed) > 0 {
						values = append(values, listed[0]+","+listed[len(listed)-1])
					}
				}
			}
			for _, value := range values {
				query := maps.Clone(base)
				query.Set(name, value)
				if _, message := send(query); documentWords.MatchString(message) {
					worded[operationID+" | "+name] = message
				}
			}
		}
	}
	return worded
}

// TestNoServedReadRefusesAQueryValueInTheDocumentsWords is
// w6/m1173/t006: a parameter that is new, or that a re-pin of Render's document
// changes, fails here until what Render answers for its values is read and
// given a rule in the gate. A value the gate passes on is the handler's, whose own tests pin it.
func TestNoServedReadRefusesAQueryValueInTheDocumentsWords(t *testing.T) {
	contract, err := renderContractOnce()
	if err != nil {
		t.Fatal(err)
	}
	worded := documentWordedQueries(t, contract, echoQueryValidator(t))
	for parameter, message := range worded {
		if renderDocumentWorded[parameter] == "" {
			t.Errorf("%s answers %q: read what Render answers and give it a rule, or record it in renderDocumentWorded with a reason", parameter, message)
		}
	}
	for parameter, reason := range renderDocumentWorded {
		if worded[parameter] == "" {
			t.Errorf("renderDocumentWorded[%q] (%s) is no longer refused in the document's words: remove it", parameter, reason)
		}
	}
}
