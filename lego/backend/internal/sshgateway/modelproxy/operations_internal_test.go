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

package modelproxy

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
)

// Muse Code (ADR108 D6) reaches Meta only through the Responses API; every
// other operation on that origin, and any query, stays refused.
func TestAllowedProviderOperationMetaIsResponsesOnly(t *testing.T) {
	const host = "api.meta.ai"
	if !allowedProviderOperation(host, http.MethodPost, "/v1/responses", "", "application/json") {
		t.Fatal("Muse's inference call was refused")
	}
	for _, tc := range []struct{ method, path, query, contentType string }{
		{http.MethodGet, "/v1/responses", "", "application/json"},
		{http.MethodPost, "/v1/responses", "", "text/plain"},
		{http.MethodPost, "/v1/responses", "stream=true", "application/json"},
		{http.MethodPost, "/v1/chat/completions", "", "application/json"},
		{http.MethodPost, "/v1/files", "", "application/json"},
		{http.MethodGet, "/v1/muse-code/models", "", "application/json"},
		{http.MethodPost, "/v1/responses/compact", "", "application/json"},
	} {
		if allowedProviderOperation(host, tc.method, tc.path, tc.query, tc.contentType) {
			t.Fatalf("%s %s?%s (%s) admitted for Meta", tc.method, tc.path, tc.query, tc.contentType)
		}
	}
}

// DeepSeek Harness (ADR114) speaks Chat Completions to OpenRouter; the
// operation is OpenRouter's alone and takes no query.
func TestAllowedProviderOperationOpenRouterChatCompletions(t *testing.T) {
	if !allowedProviderOperation("openrouter.ai", http.MethodPost, "/v1/chat/completions", "", "application/json") {
		t.Fatal("DeepSeek Harness's inference call was refused")
	}
	for _, tc := range []struct{ host, method, path, query string }{
		{"openrouter.ai", http.MethodPost, "/v1/chat/completions", "stream=true"},
		{"openrouter.ai", http.MethodGet, "/v1/chat/completions", ""},
		{"openrouter.ai", http.MethodPost, "/v1/completions", ""},
		{"openrouter.ai", http.MethodPost, "/v1/keys", ""},
		{"api.anthropic.com", http.MethodPost, "/v1/chat/completions", ""},
	} {
		if allowedProviderOperation(tc.host, tc.method, tc.path, tc.query, "application/json") {
			t.Fatalf("%s %s%s?%s admitted", tc.method, tc.host, tc.path, tc.query)
		}
	}
}

// The driver names the limit behind a refusal of the proxy's, and reports its
// other refusals as they are. One it did not recognize would reach the user as
// the provider's rate limit or outage.
func TestDriverRecognizesProxyRefusals(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		source, err := os.ReadFile("../../../../agent-image/driver/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(source)
	}
	errorsTS, limitsTest := read("src/errors.ts"), read("test/model-limits.test.ts")
	limits := map[string]*regexp.Regexp{}
	for _, m := range regexp.MustCompile(`(\w+): \{\s+said: /(.+)/,`).FindAllStringSubmatch(errorsTS, -1) {
		limits[m[1]] = regexp.MustCompile(m[2])
	}
	limitOf := func(text string) string {
		var named []string
		for limit, said := range limits {
			if said.MatchString(text) {
				named = append(named, limit)
			}
		}
		return strings.Join(named, " and ")
	}
	for _, tc := range []struct {
		status      int
		text, limit string
	}{
		{http.StatusRequestEntityTooLarge, requestBodyTooLarge, "model_request_size"},
		{statusTooManyConcurrent, tooManyConcurrent, "model_concurrency"},
		{statusBudgetExhausted, sessionBudgetExhausted, "session_model_requests"},
		{statusBudgetExhausted, workspaceBudgetExhausted, "workspace_model_requests"},
	} {
		if got := limitOf(tc.text); got != tc.limit {
			t.Errorf("the driver reads %q as %q, want %q", tc.text, got, tc.limit)
		}
		// What the pinned adapters are run against.
		answer := fmt.Sprintf(`%s: \{\s+status: %d,\s+text: "%s",?\s+\}`, tc.limit, tc.status, tc.text)
		if !regexp.MustCompile(answer).MatchString(limitsTest) {
			t.Errorf("model-limits.test.ts does not answer %s with %d %q", tc.limit, tc.status, tc.text)
		}
	}
	pattern := regexp.MustCompile(`const proxyRefusal =\s+/(.+)/;`).FindStringSubmatch(errorsTS)
	if pattern == nil {
		t.Fatal("errors.ts has no proxyRefusal pattern")
	}
	refusal := regexp.MustCompile(pattern[1])
	for _, text := range []string{
		proxyUnavailable, proxyBusy, agentsession.ModelSpendCapReachedCode, agentsession.BillingBalanceDueCode,
	} {
		if !refusal.MatchString(text) || limitOf(text) != "" {
			t.Errorf("the driver does not report %q as it is", text)
		}
	}
}
