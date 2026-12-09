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
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A refused add names its refusal as Render's errorCode list does,
// domain_name_conflict, beside bex's code (w2/095). When the host's holder is
// a service in the caller's own workspace, GraphQL names it under
// extensions.domainConflict, which Render's Add Custom Domain dialog links:
// for a host it stores, the www<->apex sibling of one, or a claim still
// pending. A holder in another workspace is never named, and REST and MCP
// answer as before.
func TestRefusedDomainAddNamesTheHolderInTheCallersWorkspace(t *testing.T) {
	holder := managedApp("holder", "srv-holder")
	holder.Spec.DisplayName = "Holder Site"
	holder.Spec.Hosts = []string{"taken.example.com", "www.paired.com"}
	pending := managedApp("pending", "srv-pending")
	pending.Spec.Type = appv1alpha1.TypeStaticSite
	foreign := managedApp("foreign", "srv-foreign")
	foreign.Labels[core.LabelTenant] = "tea-other"
	foreign.Spec.Hosts = []string{"foreign.example.com"}
	claims := newMemoryDomainClaimStore()
	claims.claims["unverified.example.com"] = store.Domain{AppID: "srv-pending", Host: "unverified.example.com", ClaimState: "pending"}
	svc, _ := newService(claims, managedApp("web", "srv-web"), holder, pending, foreign)
	ctx := context.Background()
	schema := gqlSchema(t, svc)

	add := func(host string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString:  `mutation($name: String!) { addCustomDomain(id: "web", name: $name) { name } }`,
			VariableValues: map[string]any{"name": host}})
		if len(res.Errors) != 1 {
			t.Fatalf("addCustomDomain(%s) errors = %v, want one refusal", host, res.Errors)
		}
		ext := res.Errors[0].Extensions
		if ext["code"] != "CUSTOM_DOMAIN_IN_USE" || ext["errorCode"] != "domain_name_conflict" {
			t.Fatalf("addCustomDomain(%s) extensions = %v, want code CUSTOM_DOMAIN_IN_USE and errorCode domain_name_conflict", host, ext)
		}
		return ext
	}
	named := func(id, name, slug string) map[string]any {
		return map[string]any{"serviceId": id, "serviceName": name, "userFacingTypeSlug": slug}
	}
	for host, want := range map[string]map[string]any{
		"taken.example.com":      named("srv-holder", "Holder Site", "web"),
		"paired.com":             named("srv-holder", "Holder Site", "web"),
		"unverified.example.com": named("srv-pending", "pending", "static"),
	} {
		if got := add(host)["domainConflict"]; !reflect.DeepEqual(got, want) {
			t.Errorf("addCustomDomain(%s) domainConflict = %v, want %v", host, got, want)
		}
	}
	if got, has := add("foreign.example.com")["domainConflict"]; has {
		t.Errorf("another workspace's holder was named: %v", got)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/services/web/custom-domains", strings.NewReader(`{"name":"taken.example.com"}`)))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusConflict {
		t.Fatalf("REST add = %d %s (%v)", rec.Code, rec.Body, err)
	}
	if body["code"] != "CUSTOM_DOMAIN_IN_USE" || body["params"] != nil || strings.Contains(rec.Body.String(), "srv-holder") {
		t.Errorf("REST body = %s, want bex's code and no holder", rec.Body)
	}
	res, err := displayNameMCPSession(t, svc).CallTool(ctx, &mcp.CallToolParams{Name: "add_custom_domain", Arguments: map[string]any{"serviceId": "web", "name": "taken.example.com"}})
	if err != nil || !res.IsError || len(res.Content) != 1 {
		t.Fatalf("MCP add = %+v (%v)", res, err)
	}
	if text := res.Content[0].(*mcp.TextContent).Text; text != "CUSTOM_DOMAIN_IN_USE: this domain already exists on another site" {
		t.Errorf("MCP text = %q", text)
	}
}
