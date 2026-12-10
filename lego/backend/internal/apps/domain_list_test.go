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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// w33/022: the custom-domain list filters and pages the same on REST, GraphQL
// and MCP, as Render's list-custom-domains does.

// domainListBase is the creation time of the fixture's first claim.
var domainListBase = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// domainListName is the fixture's i-th domain in name order.
func domainListName(i int) string { return fmt.Sprintf("d%02d.example.com", i) }

// domainListAt is the creation time of the claim created hours after the base.
func domainListAt(hours int) string {
	return domainListBase.Add(time.Duration(hours) * time.Hour).Format(time.RFC3339)
}

// domainListSurfaces lists one managed service's custom domains through REST,
// GraphQL and MCP. Its n claims were created in reverse name order, one hour
// apart: domainListName(n-1) at the base, domainListName(0) n-1 hours later.
// Claim order (creation) and name order therefore disagree on every row.
type domainListSurfaces struct {
	t      *testing.T
	mux    *http.ServeMux
	schema graphql.Schema
	mcp    *mcp.ClientSession
}

func newDomainListSurfaces(t *testing.T, n int) domainListSurfaces {
	t.Helper()
	claims := newMemoryDomainClaimStore()
	svc, _ := newService(claims, managedApp("web", "srv-1"))
	svc.BaseDomain = "onbex.co"
	ctx := context.Background()
	for i := n - 1; i >= 0; i-- {
		claim, _, err := claims.AddDomainClaim(ctx, "srv-1", domainListName(i), "", "")
		if err != nil {
			t.Fatal(err)
		}
		claim.CreatedAt = domainListBase.Add(time.Duration(n-1-i) * time.Hour)
		claims.claims[claim.Host] = claim
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return domainListSurfaces{t: t, mux: mux, schema: gqlSchema(t, svc), mcp: displayNameMCPSession(t, svc)}
}

// restPage GETs one page with query and returns its names and the HTTP status.
func (s domainListSurfaces) restPage(query url.Values) ([]string, int) {
	s.t.Helper()
	rec := httptest.NewRecorder()
	validated(s.t, s.mux).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/custom-domains?"+query.Encode(), nil))
	if rec.Code != http.StatusOK {
		return nil, rec.Code
	}
	var page []customDomainWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		s.t.Fatalf("decode REST page: %v", err)
	}
	names := make([]string, 0, len(page))
	for _, item := range page {
		if item.Cursor != item.CustomDomain.Name {
			s.t.Errorf("REST cursor %q for %q, want the domain name", item.Cursor, item.CustomDomain.Name)
		}
		names = append(names, item.CustomDomain.Name)
	}
	return names, rec.Code
}

// gqlList runs customDomains(id: "web", <args>) and returns its names or errors.
func (s domainListSurfaces) gqlList(args string) ([]string, []error) {
	s.t.Helper()
	res := graphql.Do(graphql.Params{Schema: s.schema, Context: context.Background(),
		RequestString: `{ customDomains(id: "web"` + args + `) { name } }`})
	if len(res.Errors) > 0 {
		errs := make([]error, 0, len(res.Errors))
		for _, e := range res.Errors {
			errs = append(errs, e)
		}
		return nil, errs
	}
	var names []string
	for _, item := range res.Data.(map[string]any)["customDomains"].([]any) {
		names = append(names, item.(map[string]any)["name"].(string))
	}
	return names, nil
}

// mcpPage calls list_custom_domains on "web" with args and returns its names,
// its cursor, and whether the call was a tool error.
func (s domainListSurfaces) mcpPage(args map[string]any) (names []string, cursor string, isErr bool) {
	s.t.Helper()
	full := map[string]any{"serviceId": "web"}
	for k, v := range args {
		full[k] = v
	}
	res, err := s.mcp.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_custom_domains", Arguments: full})
	if err != nil {
		s.t.Fatalf("list_custom_domains %v: transport err=%v", args, err)
	}
	if res.IsError {
		return nil, "", true
	}
	var out domainListResult
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &out); err != nil {
		s.t.Fatalf("decode list_custom_domains: %v", err)
	}
	for _, d := range out.CustomDomains {
		names = append(names, d.Name)
	}
	return names, out.Cursor, false
}

// TestMCPListCustomDomainsPagesLikeREST: with 25 domains, a first
// list_custom_domains call with neither cursor nor limit returns the first 20
// by name, as REST does, and walking its cursor returns all 25 once each in
// the same order as REST's walk. Before w33/022 that call returned every domain
// in claim order with a cursor, and the cursor walk repeated rows.
func TestMCPListCustomDomainsPagesLikeREST(t *testing.T) {
	const n = 25
	s := newDomainListSurfaces(t, n)
	var byName []string
	for i := range n {
		byName = append(byName, domainListName(i))
	}

	first, cursor, isErr := s.mcpPage(nil)
	if isErr {
		t.Fatal("list_custom_domains first page: tool error")
	}
	if !slices.Equal(first, byName[:20]) {
		t.Errorf("first page = %v, want the first 20 by name %v", first, byName[:20])
	}
	if cursor != byName[19] {
		t.Errorf("first page cursor = %q, want %q", cursor, byName[19])
	}

	var mcpWalk []string
	cursor = ""
	for range n + 1 {
		args := map[string]any{}
		if cursor != "" {
			args["cursor"] = cursor
		}
		page, next, isErr := s.mcpPage(args)
		if isErr {
			t.Fatalf("list_custom_domains cursor=%q: tool error", cursor)
		}
		if len(page) == 0 {
			break
		}
		mcpWalk = append(mcpWalk, page...)
		cursor = next
	}

	var restWalk []string
	query := url.Values{}
	for range n + 1 {
		page, code := s.restPage(query)
		if code != http.StatusOK {
			t.Fatalf("REST cursor=%q => %d", query.Get("cursor"), code)
		}
		if len(page) == 0 {
			break
		}
		restWalk = append(restWalk, page...)
		query.Set("cursor", page[len(page)-1])
	}

	if !slices.Equal(mcpWalk, byName) {
		t.Errorf("MCP cursor walk = %v, want every domain once in name order %v", mcpWalk, byName)
	}
	if !slices.Equal(mcpWalk, restWalk) {
		t.Errorf("MCP cursor walk = %v, REST walk = %v", mcpWalk, restWalk)
	}
}

// TestCustomDomainListFiltersMatchAcrossSurfaces: Render's name and
// createdBefore/createdAfter filters keep the same rows on REST, GraphQL and
// MCP, alone and combined. The window is exclusive at both ends.
func TestCustomDomainListFiltersMatchAcrossSurfaces(t *testing.T) {
	const n = 25 // domainListName(i) was created at hour n-1-i.
	s := newDomainListSurfaces(t, n)
	cases := []struct {
		name          string
		names         []string
		before, after string
		want          []string
	}{
		{name: "name", names: []string{domainListName(17), domainListName(3)},
			want: []string{domainListName(3), domainListName(17)}},
		{name: "unknown name", names: []string{"nothing.example.com"}, want: nil},
		{name: "createdBefore", before: domainListAt(3),
			want: []string{domainListName(22), domainListName(23), domainListName(24)}},
		{name: "createdAfter", after: domainListAt(21),
			want: []string{domainListName(0), domainListName(1), domainListName(2)}},
		{name: "window", after: domainListAt(10), before: domainListAt(13),
			want: []string{domainListName(12), domainListName(13)}},
		{name: "name and window", names: []string{domainListName(12), domainListName(20)}, after: domainListAt(10),
			want: []string{domainListName(12)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			query := url.Values{}
			gqlArgs := ""
			mcpArgs := map[string]any{}
			if len(c.names) > 0 {
				query["name"] = c.names
				quoted, _ := json.Marshal(c.names)
				gqlArgs += ", name: " + string(quoted)
				mcpArgs["name"] = c.names
			}
			if c.before != "" {
				query.Set("createdBefore", c.before)
				gqlArgs += `, createdBefore: "` + c.before + `"`
				mcpArgs["createdBefore"] = c.before
			}
			if c.after != "" {
				query.Set("createdAfter", c.after)
				gqlArgs += `, createdAfter: "` + c.after + `"`
				mcpArgs["createdAfter"] = c.after
			}

			rest, code := s.restPage(query)
			if code != http.StatusOK {
				t.Fatalf("REST %s => %d", query.Encode(), code)
			}
			gql, errs := s.gqlList(gqlArgs)
			if errs != nil {
				t.Fatalf("GraphQL %s: %v", gqlArgs, errs)
			}
			// GraphQL without cursor or limit keeps the full list in claim
			// order (w2/m43); the rows, not their order, are what must match.
			slices.Sort(gql)
			mcpNames, _, isErr := s.mcpPage(mcpArgs)
			if isErr {
				t.Fatalf("MCP %v: tool error", mcpArgs)
			}
			for surface, got := range map[string][]string{"REST": rest, "GraphQL": gql, "MCP": mcpNames} {
				if !slices.Equal(got, c.want) {
					t.Errorf("%s = %v, want %v", surface, got, c.want)
				}
			}
		})
	}
}

// TestCustomDomainListMalformedTimeRefusedOnEverySurface: a createdBefore or
// createdAfter that is not RFC3339 is REST's named 400, a GraphQL error and an
// MCP tool error, never an unfiltered list.
func TestCustomDomainListMalformedTimeRefusedOnEverySurface(t *testing.T) {
	s := newDomainListSurfaces(t, 2)
	for _, key := range []string{"createdBefore", "createdAfter"} {
		if _, code := s.restPage(url.Values{key: {"yesterday"}}); code != http.StatusBadRequest {
			t.Errorf("REST %s=yesterday => %d, want 400", key, code)
		}
		if _, errs := s.gqlList(`, ` + key + `: "yesterday"`); errs == nil {
			t.Errorf("GraphQL %s: \"yesterday\": want an error", key)
		}
		if _, _, isErr := s.mcpPage(map[string]any{key: "yesterday"}); !isErr {
			t.Errorf("MCP %s=yesterday: want a tool error", key)
		}
	}
}
