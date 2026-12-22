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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/437: a buildFilter glob, a runtime and a paid-only type's plan
// were refused with the caller's value quoted back. Each refusal now names
// the field (the glob's index in its list) and what it accepts, and stays a
// 400.
func TestServiceFieldRefusalsNeverRepeatTheValue(t *testing.T) {
	ctx := context.Background()
	t.Run("buildFilter glob", func(t *testing.T) {
		for _, field := range []string{"paths", "ignoredPaths"} {
			_, err := cleanGlobs(field, []string{"src/**", " ", "[" + echoMarker})
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "buildFilter."+field+"[2] ") {
				t.Fatalf("cleanGlobs(%s) = %v, want a 400 naming buildFilter.%s[2]", field, err, field)
			}
			requireNoEchoMarker(t, "cleanGlobs", err)
		}
		svc, _ := newService(nil)
		_, err := svc.Create(ctx, CreateRequest{Name: "web", Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/web", Runtime: "docker",
			BuildFilter: &BuildFilterView{Paths: []string{"[" + echoMarker}}})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "buildFilter.paths[0] ") {
			t.Fatalf("Create = %v, want a 400 naming buildFilter.paths[0]", err)
		}
		requireNoEchoMarker(t, "Create", err)
	})
	t.Run("runtime", func(t *testing.T) {
		_, _, err := resolveBuildStrategy(appv1alpha1.TypeWebService, CreateRequest{Runtime: echoMarker})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "runtime must be one of docker|image|") {
			t.Fatalf("resolveBuildStrategy = %v, want a 400 listing the runtimes", err)
		}
		requireNoEchoMarker(t, "resolveBuildStrategy", err)
		svc, _ := newService(nil, sampleApp("app"))
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/app",
			strings.NewReader(`{"serviceDetails":{"runtime":"`+echoMarker+`"}}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("PATCH runtime = %d %s, want 400", rec.Code, rec.Body)
		}
		requireNoEchoMarker(t, "PATCH runtime", nil, rec.Body.String())
	})
	t.Run("paid-only plan", func(t *testing.T) {
		for _, svcType := range []string{appv1alpha1.TypeCronJob, appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypePrivateService} {
			_, err := normalizeTierForType(svcType, echoMarker, "")
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "plan is not a "+svcType+" plan; plan must be one of starter|") {
				t.Fatalf("normalizeTierForType(%s) = %v, want a 400 listing %s's plans", svcType, err, svcType)
			}
			requireNoEchoMarker(t, "normalizeTierForType", err)
		}
	})
}

// w34-routine/450: a custom domain name was refused as `invalid hostname
// "<name>"`, with the name again in REST params.hostname and GraphQL
// extensions.hostname. Every rule's refusal now states the rule alone, keeps
// its code on REST, GraphQL and MCP, and a list of hosts names the index of
// the entry it refuses.
func TestCustomDomainRefusalsNeverRepeatTheName(t *testing.T) {
	ctx := context.Background()
	lower := strings.ToLower(echoMarker)
	refused := map[string]string{
		echoMarker:                                    "CUSTOM_DOMAIN_INVALID", // one label
		"not a domain " + echoMarker + "!!":           "CUSTOM_DOMAIN_INVALID", // not DNS-1123
		"10.0.0.1/" + echoMarker:                      "CUSTOM_DOMAIN_INVALID",
		"*.*." + lower + ".com":                       "CUSTOM_DOMAIN_INVALID", // a second wildcard
		lower + strings.Repeat("a", 60) + ".com":      "CUSTOM_DOMAIN_INVALID", // a 64+ octet label
		lower + ".123":                                "CUSTOM_DOMAIN_INVALID", // a numeric TLD
		"*." + lower + ".com":                         "CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE",
		strings.ToUpper(echoMarker) + ".example.123.": "CUSTOM_DOMAIN_INVALID",
	}
	svc, _ := newBaseDomainService("onbex.co", "www.foo.com", sampleApp("web"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := gqlSchema(t, svc)
	session := displayNameMCPSession(t, svc)
	for name, code := range refused {
		_, err := svc.AddDomain(ctx, "web", name)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrBadRequest) || !errors.As(err, &coded) || coded.Code != code {
			t.Errorf("AddDomain(%q) = %v, want 400 %s", name, err, code)
		}
		requireNoEchoMarker(t, "AddDomain", err)

		body, _ := json.Marshal(map[string]string{"name": name})
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/custom-domains", strings.NewReader(string(body))))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), code) {
			t.Errorf("REST add %q = %d %s, want 400 %s", name, rec.Code, rec.Body, code)
		}
		requireNoEchoMarker(t, "REST add", nil, rec.Body.String())

		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString:  `mutation($name: String!) { addCustomDomain(id: "web", name: $name) { name } }`,
			VariableValues: map[string]any{"name": name}})
		if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != code {
			t.Errorf("GraphQL add %q = %+v, want %s", name, res.Errors, code)
		} else {
			requireNoEchoMarker(t, "GraphQL add", nil, res.Errors[0].Message, fmt.Sprint(res.Errors[0].Extensions))
		}

		mcpRes, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "add_custom_domain", Arguments: map[string]any{"serviceId": "web", "name": name}})
		if err != nil || !mcpRes.IsError || len(mcpRes.Content) != 1 {
			t.Errorf("MCP add %q = %+v, %v, want a tool error", name, mcpRes, err)
		} else {
			text, _ := mcpRes.Content[0].(*mcp.TextContent)
			requireNoEchoMarker(t, "MCP add", nil, text.Text)
		}
	}
	// The lookups of an existing claim run the permissive check.
	if _, err := svc.VerifyDomain(ctx, "web", echoMarker); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("VerifyDomain = %v, want a 400", err)
	} else {
		requireNoEchoMarker(t, "VerifyDomain", err)
	}
	if err := svc.DeleteDomain(ctx, "web", echoMarker); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("DeleteDomain = %v, want a 400", err)
	} else {
		requireNoEchoMarker(t, "DeleteDomain", err)
	}

	// A create's list of hosts answers its first refusal with the entry's
	// index, still in words the dashboard can show as they are.
	_, err := svc.Create(ctx, CreateRequest{Name: "site", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
		Hosts: []string{"ok.example.com", echoMarker}})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CUSTOM_DOMAIN_INVALID" || !errors.Is(err, core.ErrBadRequest) ||
		err.Error() != "domains[1]: invalid hostname: use a fully qualified domain name, as in www.example.com" {
		t.Fatalf("Create with an invalid second host = %v, want CUSTOM_DOMAIN_INVALID naming domains[1]", err)
	}
	requireNoEchoMarker(t, "Create", err)
}

// A Blueprint still locates a custom-domain refusal that names no host at
// the entry it refuses: the index an invalid hostname names, and the first
// wildcard on a platform with none (w8/055, w34-routine/450).
func TestBlueprintLocatesHostFreeDomainRefusals(t *testing.T) {
	svc, _ := newBaseDomainService("onbex.co", "dashboard.bex.co")
	manifest := func(second string) string {
		return "services:\n  - type: web\n    name: qa-bp15\n    runtime: image\n    image:\n      url: docker.io/traefik/whoami:v1.10\n    plan: free\n    domains:\n      - ok.example.com\n      - '" + second + "'\n"
	}
	for second, want := range map[string]string{
		echoMarker: "domains[1]: invalid hostname: use a fully qualified domain name",
		"*." + strings.ToLower(echoMarker) + ".com": wildcardsUnavailableRefusal,
	} {
		v, err := svc.ValidateBlueprint(context.Background(), "", manifest(second), "")
		if err != nil {
			t.Fatalf("%s: %v", second, err)
		}
		if v.Valid || len(v.Errors) != 1 {
			t.Fatalf("%s: %+v, want one refusal", second, v)
		}
		e := v.Errors[0]
		if !strings.Contains(e.Error, want) || e.Path == nil || *e.Path != "services[0].domains[1]" || e.Line == nil || *e.Line != 10 {
			t.Errorf("%s: %q at %v line %v, want %q at services[0].domains[1] line 10", second, e.Error, ptrValue(e.Path), ptrValue(e.Line), want)
		}
		requireNoEchoMarker(t, "ValidateBlueprint", nil, e.Error)
	}
}
