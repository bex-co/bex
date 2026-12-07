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
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestBlueprintPlanNamesDomainChange pins that a sync changing a service's
// domains names the domains field, and only a field that changed: each
// field's probe starts from the same served-domain union the whole-spec probe
// does, never from the spec the whole-spec probe already rewrote.
func TestBlueprintPlanNamesDomainChange(t *testing.T) {
	const web = "services:\n  - name: web\n    type: web\n    runtime: image\n"
	for _, tc := range []struct {
		name, applied, planned string
		want                   []string
	}{
		{"domain added", web + "    image:\n      url: docker.io/library/nginx:1\n",
			web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [app.example.com]\n", []string{"domains"}},
		{"image changed beside an unchanged domain", web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [app.example.com]\n",
			web + "    image:\n      url: docker.io/library/nginx:2\n    domains: [app.example.com]\n", []string{"image"}},
		{"apex domain added auto-pairs www", web + "    image:\n      url: docker.io/library/nginx:1\n",
			web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [example.com]\n", []string{"domains"}},
		{"image changed beside unchanged paired apex", web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [example.com]\n",
			web + "    image:\n      url: docker.io/library/nginx:2\n    domains: [example.com]\n", []string{"image"}},
		{"apex to explicit dual clears redirect", web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [example.com]\n",
			web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [example.com, www.example.com]\n", []string{"domains"}},
		{"apex to www reverses redirect direction", web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [example.com]\n",
			web + "    image:\n      url: docker.io/library/nginx:1\n    domains: [www.example.com]\n", []string{"domains"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := connectionService(t)
			svc.Store = newMemoryDomainClaimStore()
			svc.DomainTraffic = allowDomainTraffic{}
			now := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
			svc.Clock = func() time.Time { return now }
			ctx := ownershipCtx()
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: tc.applied}); err != nil {
				t.Fatalf("apply: %v", err)
			}
			actions := planActionsForTest(ctx, t, svc, tc.planned)
			if len(actions) != 1 || actions[0].Operation != BlueprintPlanUpdate {
				t.Fatalf("plan = %+v, want one update", actions)
			}
			var got []string
			for _, field := range actions[0].ChangedFields {
				got = append(got, field.Path)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("changed fields = %v, want %v", got, tc.want)
			}
		})
	}
}

func assertClaimRedirects(t *testing.T, claims *memoryDomainClaimStore, appID string, want map[string]string) {
	t.Helper()
	rows, err := claims.ListDomainClaims(context.Background(), appID)
	if err != nil {
		t.Fatalf("ListDomainClaims: %v", err)
	}
	got := make(map[string]string, len(rows))
	for _, r := range rows {
		got[r.Host] = r.RedirectForName
	}
	if !maps.Equal(got, want) {
		t.Fatalf("domain claims = %v, want %v", got, want)
	}
}

func assertBlueprintNoop(t *testing.T, svc *Service, ctx context.Context, manifest string) {
	t.Helper()
	v, err := svc.ValidateBlueprint(ctx, "", manifest, "")
	if err != nil || !v.Valid || v.Plan == nil {
		t.Fatalf("ValidateBlueprint: valid=%v err=%v plan=%+v", v.Valid, err, v.Plan)
	}
	if len(v.Plan.Actions) != 1 || v.Plan.Actions[0].Operation != BlueprintPlanNoop || len(v.Plan.Actions[0].ChangedFields) != 0 {
		t.Fatalf("plan = %+v, want single noop", v.Plan.Actions)
	}
}

// TestBlueprintPairedDomainsDeployAndIdempotentPlanSync verifies w22/m830 DoD
// 1 & 2 across every claim verification state (pending, canonical-verified,
// sibling-verified, and both-verified), plus Blueprint export round-tripping.
func TestBlueprintPairedDomainsDeployAndIdempotentPlanSync(t *testing.T) {
	const manifest = imageService + "    domains: [example.com]\n"
	claims := newMemoryDomainClaimStore()
	svc, base, sink, ctx := managedStackService(t, claims)
	svc.BaseDomain = "onbex.co"

	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("initial DeployStack: %v", err)
	}
	app := getTenantApp(t, base, "tea-a", "web")
	appID := managedAppID(app)
	assertClaimRedirects(t, claims, appID, map[string]string{
		"example.com":     "",
		"www.example.com": "example.com",
	})

	checkNoopAndExport := func(phase string) {
		t.Helper()
		t.Run(phase, func(t *testing.T) {
			assertBlueprintNoop(t, svc, ctx, manifest)
			sink.events = nil
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("repeat DeployStack (%s): %v", phase, err)
			}
			if got := serviceRows(sink); len(got) != 0 {
				t.Fatalf("repeat DeployStack (%s) recorded events %v, want none", phase, got)
			}
			// Export must list only example.com (never duplicate the auto-paired
			// redirecting sibling) and re-validate as noop.
			out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{ServiceIDs: []string{appID}})
			if err != nil {
				t.Fatalf("GenerateBlueprint (%s): %v", phase, err)
			}
			if !strings.Contains(out.Manifest, "example.com") || strings.Contains(out.Manifest, "www.example.com") {
				t.Fatalf("exported manifest (%s) must list only canonical example.com:\n%s", phase, out.Manifest)
			}
			assertBlueprintNoop(t, svc, ctx, out.Manifest)
		})
	}

	// 1. Both claims pending.
	checkNoopAndExport("both-pending")

	// 2. Half-verified: redirecting sibling verified while canonical is still pending.
	if _, err := svc.VerifyDomain(ctx, appID, "www.example.com"); err != nil {
		t.Fatalf("VerifyDomain(www): %v", err)
	}
	if got := getTenantApp(t, base, "tea-a", "web").Spec.HostRedirects; !maps.Equal(got, map[string]string{"www.example.com": "example.com"}) {
		t.Fatalf("half-verified HostRedirects = %v, want map[www.example.com:example.com]", got)
	}
	checkNoopAndExport("sibling-verified-canonical-pending")
	if claims.claims["www.example.com"].ClaimState != "verified" || claims.claims["example.com"].ClaimState != "pending" {
		t.Fatalf("repeat sync altered verification states: %+v", claims.claims)
	}

	// 3. Both verified.
	if _, err := svc.VerifyDomain(ctx, appID, "example.com"); err != nil {
		t.Fatalf("VerifyDomain(apex): %v", err)
	}
	if got := getTenantApp(t, base, "tea-a", "web").Spec.HostRedirects; !maps.Equal(got, map[string]string{"www.example.com": "example.com"}) {
		t.Fatalf("both-verified HostRedirects = %v, want map[www.example.com:example.com]", got)
	}
	checkNoopAndExport("both-verified")
	if claims.claims["www.example.com"].ClaimState != "verified" || claims.claims["example.com"].ClaimState != "verified" {
		t.Fatalf("repeat sync altered verified states: %+v", claims.claims)
	}

	// 4. Separate service: canonical verified while sibling is still pending.
	claims2 := newMemoryDomainClaimStore()
	svc2, base2, _, ctx2 := managedStackService(t, claims2)
	if _, err := svc2.DeployStack(ctx2, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack 2: %v", err)
	}
	appID2 := managedAppID(getTenantApp(t, base2, "tea-a", "web"))
	if _, err := svc2.VerifyDomain(ctx2, appID2, "example.com"); err != nil {
		t.Fatalf("VerifyDomain(apex 2): %v", err)
	}
	assertBlueprintNoop(t, svc2, ctx2, manifest)
	if _, err := svc2.DeployStack(ctx2, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("repeat DeployStack 2: %v", err)
	}
	if claims2.claims["example.com"].ClaimState != "verified" || claims2.claims["www.example.com"].ClaimState != "pending" {
		t.Fatalf("canonical-verified half state drifted: %+v", claims2.claims)
	}
}

func TestBlueprintPairedDomainsWwwExplicitDualAndUnpaired(t *testing.T) {
	cases := []struct {
		name           string
		domainsYAML    string
		wantClaims     map[string]string
		wantExportHas  []string
		wantExportMiss []string
	}{
		{
			name:           "www auto-pairs apex redirecting to www",
			domainsYAML:    "[www.example.com]",
			wantClaims:     map[string]string{"www.example.com": "", "example.com": "www.example.com"},
			wantExportHas:  []string{"www.example.com"},
			wantExportMiss: []string{"\n      - example.com"},
		},
		{
			name:          "explicit dual apex then www serves both directly",
			domainsYAML:   "[example.com, www.example.com]",
			wantClaims:    map[string]string{"example.com": "", "www.example.com": ""},
			wantExportHas: []string{"example.com", "www.example.com"},
		},
		{
			name:          "explicit dual www then apex serves both directly",
			domainsYAML:   "[www.example.com, example.com]",
			wantClaims:    map[string]string{"www.example.com": "", "example.com": ""},
			wantExportHas: []string{"www.example.com", "example.com"},
		},
		{
			name:           "public suffix apex example.co.uk auto-pairs www.example.co.uk",
			domainsYAML:    "[example.co.uk]",
			wantClaims:     map[string]string{"example.co.uk": "", "www.example.co.uk": "example.co.uk"},
			wantExportHas:  []string{"example.co.uk"},
			wantExportMiss: []string{"www.example.co.uk"},
		},
		{
			name:           "non-www subdomain stays unpaired",
			domainsYAML:    "[app.example.com]",
			wantClaims:     map[string]string{"app.example.com": ""},
			wantExportHas:  []string{"app.example.com"},
			wantExportMiss: []string{"www.app.example.com"},
		},
		{
			name:           "wildcard stays unpaired",
			domainsYAML:    "['*.example.com']",
			wantClaims:     map[string]string{"*.example.com": ""},
			wantExportHas:  []string{"*.example.com"},
			wantExportMiss: []string{"www.example.com"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			claims := newMemoryDomainClaimStore()
			svc, base, _, ctx := managedStackService(t, claims)
			svc.ACMEDelegationZone = "acme.onbex.co"
			manifest := imageService + "    domains: " + tc.domainsYAML + "\n"

			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			appID := managedAppID(getTenantApp(t, base, "tea-a", "web"))
			assertClaimRedirects(t, claims, appID, tc.wantClaims)
			assertBlueprintNoop(t, svc, ctx, manifest)

			out, err := svc.GenerateBlueprint(ctx, GenerateBlueprintRequest{ServiceIDs: []string{appID}})
			if err != nil {
				t.Fatalf("GenerateBlueprint: %v", err)
			}
			for _, want := range tc.wantExportHas {
				if !strings.Contains(out.Manifest, want) {
					t.Errorf("export missing %q:\n%s", want, out.Manifest)
				}
			}
			for _, miss := range tc.wantExportMiss {
				if strings.Contains(out.Manifest, miss) {
					t.Errorf("export unexpectedly contains %q:\n%s", miss, out.Manifest)
				}
			}
			assertBlueprintNoop(t, svc, ctx, out.Manifest)
		})
	}
}

// TestBlueprintSyncPreservesAPIAddedPair verifies that syncing a Blueprint with
// `domains: [example.com]` over a service whose pair was added via AddDomain
// (where Primary=false on both rows) plans noop and preserves both claims and
// their verification states instead of deleting www.example.com.
func TestBlueprintSyncPreservesAPIAddedPair(t *testing.T) {
	for _, verified := range []bool{false, true} {
		name := "pending"
		if verified {
			name = "verified"
		}
		t.Run(name, func(t *testing.T) {
			claims := newMemoryDomainClaimStore()
			svc, base, sink, ctx := managedStackService(t, claims)
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: imageService}); err != nil {
				t.Fatalf("create without domains: %v", err)
			}
			appID := managedAppID(getTenantApp(t, base, "tea-a", "web"))
			if _, err := svc.AddDomain(ctx, appID, "example.com"); err != nil {
				t.Fatalf("AddDomain: %v", err)
			}
			if verified {
				if _, err := svc.VerifyDomain(ctx, appID, "example.com"); err != nil {
					t.Fatalf("VerifyDomain(apex): %v", err)
				}
				if _, err := svc.VerifyDomain(ctx, appID, "www.example.com"); err != nil {
					t.Fatalf("VerifyDomain(www): %v", err)
				}
			}
			apexID := claims.claims["example.com"].ID
			wwwID := claims.claims["www.example.com"].ID

			manifest := imageService + "    domains: [example.com]\n"
			assertBlueprintNoop(t, svc, ctx, manifest)

			sink.events = nil
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("Blueprint sync over API pair: %v", err)
			}
			if got := serviceRows(sink); len(got) != 0 {
				t.Fatalf("sync over identical API pair recorded events %v, want none", got)
			}
			assertClaimRedirects(t, claims, appID, map[string]string{
				"example.com":     "",
				"www.example.com": "example.com",
			})
			if claims.claims["example.com"].ID != apexID || claims.claims["www.example.com"].ID != wwwID {
				t.Fatalf("claim row IDs changed across sync")
			}
			wantState := "pending"
			if verified {
				wantState = "verified"
			}
			if claims.claims["example.com"].ClaimState != wantState || claims.claims["www.example.com"].ClaimState != wantState {
				t.Fatalf("claim states drifted: %+v", claims.claims)
			}
		})
	}
}

// TestBlueprintPairedDomainTransitions pins explicit-dual promotion, redirect
// direction reversal, and removal of a paired domain (in both pending and
// verified states).
func TestBlueprintPairedDomainTransitions(t *testing.T) {
	t.Run("apex to explicit dual clears redirect while preserving verified state", func(t *testing.T) {
		claims := newMemoryDomainClaimStore()
		svc, base, sink, ctx := managedStackService(t, claims)
		apexManifest := imageService + "    domains: [example.com]\n"
		dualManifest := imageService + "    domains: [example.com, www.example.com]\n"

		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: apexManifest}); err != nil {
			t.Fatalf("initial deploy: %v", err)
		}
		appID := managedAppID(getTenantApp(t, base, "tea-a", "web"))
		if _, err := svc.VerifyDomain(ctx, appID, "example.com"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.VerifyDomain(ctx, appID, "www.example.com"); err != nil {
			t.Fatal(err)
		}

		v, err := svc.ValidateBlueprint(ctx, "", dualManifest, "")
		if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 || v.Plan.Actions[0].Operation != BlueprintPlanUpdate {
			t.Fatalf("plan apex->dual = %+v err=%v, want update", v.Plan, err)
		}
		if got := fieldPaths(v.Plan.Actions[0].ChangedFields); !slices.Equal(got, []string{"domains"}) {
			t.Fatalf("changedFields = %v, want [domains]", got)
		}
		if ch := v.Plan.Actions[0].ChangedFields[0]; ch.From == ch.To {
			t.Fatalf("expected distinct From/To for redirect clear, both were %q", ch.From)
		}

		sink.events = nil
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: dualManifest}); err != nil {
			t.Fatalf("sync to dual: %v", err)
		}
		assertClaimRedirects(t, claims, appID, map[string]string{
			"example.com":     "",
			"www.example.com": "",
		})
		if claims.claims["example.com"].ClaimState != "verified" || claims.claims["www.example.com"].ClaimState != "verified" {
			t.Fatalf("verified state lost on redirect clear: %+v", claims.claims)
		}
		if got := getTenantApp(t, base, "tea-a", "web").Spec.HostRedirects; len(got) != 0 {
			t.Fatalf("HostRedirects after dual sync = %v, want empty", got)
		}
		if got := serviceRows(sink); len(got) != 0 {
			t.Fatalf("clearing redirect on existing hosts recorded spurious add/delete events: %v", got)
		}
		assertBlueprintNoop(t, svc, ctx, dualManifest)
	})

	t.Run("apex to www reverses redirect direction", func(t *testing.T) {
		claims := newMemoryDomainClaimStore()
		svc, base, _, ctx := managedStackService(t, claims)
		apexManifest := imageService + "    domains: [example.com]\n"
		wwwManifest := imageService + "    domains: [www.example.com]\n"

		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: apexManifest}); err != nil {
			t.Fatalf("initial deploy: %v", err)
		}
		appID := managedAppID(getTenantApp(t, base, "tea-a", "web"))
		if _, err := svc.VerifyDomain(ctx, appID, "example.com"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.VerifyDomain(ctx, appID, "www.example.com"); err != nil {
			t.Fatal(err)
		}

		v, err := svc.ValidateBlueprint(ctx, "", wwwManifest, "")
		if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 || v.Plan.Actions[0].Operation != BlueprintPlanUpdate {
			t.Fatalf("plan apex->www = %+v err=%v, want update", v.Plan, err)
		}
		if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: wwwManifest}); err != nil {
			t.Fatalf("sync to www: %v", err)
		}
		assertClaimRedirects(t, claims, appID, map[string]string{
			"www.example.com": "",
			"example.com":     "www.example.com",
		})
		if got := getTenantApp(t, base, "tea-a", "web").Spec.HostRedirects; !maps.Equal(got, map[string]string{"example.com": "www.example.com"}) {
			t.Fatalf("HostRedirects after reversal = %v, want map[example.com:www.example.com]", got)
		}
		assertBlueprintNoop(t, svc, ctx, wwwManifest)
	})

	for _, verified := range []bool{false, true} {
		state := "pending"
		if verified {
			state = "verified"
		}
		t.Run("removing paired domain clears both claims ("+state+")", func(t *testing.T) {
			claims := newMemoryDomainClaimStore()
			svc, base, sink, ctx := managedStackService(t, claims)
			withDomain := imageService + "    domains: [example.com]\n"
			withoutDomain := imageService + "    domains: []\n"

			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: withDomain}); err != nil {
				t.Fatalf("initial deploy: %v", err)
			}
			appID := managedAppID(getTenantApp(t, base, "tea-a", "web"))
			if verified {
				if _, err := svc.VerifyDomain(ctx, appID, "example.com"); err != nil {
					t.Fatal(err)
				}
				if _, err := svc.VerifyDomain(ctx, appID, "www.example.com"); err != nil {
					t.Fatal(err)
				}
			}

			v, err := svc.ValidateBlueprint(ctx, "", withoutDomain, "")
			if err != nil || !v.Valid || v.Plan == nil || len(v.Plan.Actions) != 1 || v.Plan.Actions[0].Operation != BlueprintPlanUpdate {
				t.Fatalf("plan removal = %+v err=%v, want update", v.Plan, err)
			}
			sink.events = nil
			if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: withoutDomain}); err != nil {
				t.Fatalf("sync removal: %v", err)
			}
			assertClaimRedirects(t, claims, appID, map[string]string{})
			if got := getTenantApp(t, base, "tea-a", "web").Spec.HostRedirects; len(got) != 0 {
				t.Fatalf("HostRedirects after removal = %v, want empty", got)
			}
			gotEvents := serviceRows(sink)
			slices.Sort(gotEvents)
			wantEvents := []string{"apps.DeleteDomain example.com by id-a", "apps.DeleteDomain www.example.com by id-a"}
			if !slices.Equal(gotEvents, wantEvents) {
				t.Fatalf("removal events = %v, want %v", gotEvents, wantEvents)
			}
			assertBlueprintNoop(t, svc, ctx, withoutDomain)
		})
	}
}

// TestBlueprintPairedDomainsCrossSurfaceParity verifies w22/m830 t005: a
// Blueprint-created pair and an API-added pair project identical custom-domain
// payloads across REST, GraphQL, and MCP.
func TestBlueprintPairedDomainsCrossSurfaceParity(t *testing.T) {
	claims := newMemoryDomainClaimStore()
	svc, base, _, ctx := managedStackService(t, claims)
	svc.BaseDomain = "onbex.co"
	svc.EdgeIPv4 = "203.0.113.10"

	const manifest = `services:
  - type: web
    name: bp-web
    runtime: image
    image:
      url: docker.io/library/nginx:1
    domains:
      - alpha.com
  - type: web
    name: api-web
    runtime: image
    image:
      url: docker.io/library/nginx:1
`
	if _, err := svc.DeployStack(ctx, DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	bpID := managedAppID(getTenantApp(t, base, "tea-a", "bp-web"))
	apiID := managedAppID(getTenantApp(t, base, "tea-a", "api-web"))
	if _, err := svc.AddDomain(ctx, apiID, "beta.com"); err != nil {
		t.Fatalf("AddDomain: %v", err)
	}

	type normDomain struct {
		Kind        string // "apex" or "www"
		DomainType  string
		Status      string
		HasRedirect bool
		DNSType     string
		DNSName     string
	}
	normalize := func(name, dtype, status, redirect, dnsType, dnsName string) normDomain {
		kind := "apex"
		if strings.HasPrefix(name, "www.") {
			kind = "www"
		}
		return normDomain{
			Kind: kind, DomainType: dtype, Status: status,
			HasRedirect: redirect != "", DNSType: dnsType, DNSName: dnsName,
		}
	}
	sortNorm := func(in []normDomain) []normDomain {
		slices.SortFunc(in, func(a, b normDomain) int { return strings.Compare(a.Kind, b.Kind) })
		return in
	}

	// 1. REST GET /v1/services/{id}/custom-domains
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restList := func(id string) []normDomain {
		req := httptest.NewRequest(http.MethodGet, "/v1/services/"+id+"/custom-domains", nil).WithContext(ctx)
		rec := httptest.NewRecorder()
		validated(t, mux).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST list %s: %d %s", id, rec.Code, rec.Body)
		}
		var rows []struct {
			CustomDomain struct {
				Name               string `json:"name"`
				DomainType         string `json:"domainType"`
				VerificationStatus string `json:"verificationStatus"`
				RedirectForName    string `json:"redirectForName"`
				DNSRecord          struct {
					Type string `json:"type"`
					Name string `json:"name"`
				} `json:"dnsRecord"`
			} `json:"customDomain"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil {
			t.Fatalf("decode REST: %v", err)
		}
		var out []normDomain
		for _, r := range rows {
			d := r.CustomDomain
			out = append(out, normalize(d.Name, d.DomainType, d.VerificationStatus, d.RedirectForName, d.DNSRecord.Type, d.DNSRecord.Name))
		}
		return sortNorm(out)
	}
	if bp, api := restList(bpID), restList(apiID); len(bp) != 2 || !slices.Equal(bp, api) {
		t.Fatalf("REST parity mismatch:\nbp = %+v\napi = %+v", bp, api)
	}

	// 2. GraphQL customDomains (dashboard query surface)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	gqlList := func(id string) []normDomain {
		res := graphql.Do(graphql.Params{
			Schema:  schema,
			Context: ctx,
			RequestString: `query($id: String!) {
				customDomains(id: $id) { name domainType verificationStatus redirectForName dnsRecord { type name } }
			}`,
			VariableValues: map[string]any{"id": id},
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s: %v", id, res.Errors)
		}
		raw, _ := json.Marshal(res.Data)
		var decoded struct {
			CustomDomains []struct {
				Name               string `json:"name"`
				DomainType         string `json:"domainType"`
				VerificationStatus string `json:"verificationStatus"`
				RedirectForName    string `json:"redirectForName"`
				DNSRecord          struct {
					Type string `json:"type"`
					Name string `json:"name"`
				} `json:"dnsRecord"`
			} `json:"customDomains"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("decode GraphQL: %v", err)
		}
		var out []normDomain
		for _, d := range decoded.CustomDomains {
			out = append(out, normalize(d.Name, d.DomainType, d.VerificationStatus, d.RedirectForName, d.DNSRecord.Type, d.DNSRecord.Name))
		}
		return sortNorm(out)
	}
	if bp, api := gqlList(bpID), gqlList(apiID); len(bp) != 2 || !slices.Equal(bp, api) {
		t.Fatalf("GraphQL parity mismatch:\nbp = %+v\napi = %+v", bp, api)
	}

	// 3. MCP list_custom_domains
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	svc.RegisterMCP(server)
	clientTransport, serverTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := mcpClient.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	defer func() { _ = session.Close() }()
	mcpList := func(id string) []normDomain {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_custom_domains",
			Arguments: map[string]any{"serviceId": id},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP list_custom_domains(%s): err=%v res=%+v", id, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var decoded struct {
			CustomDomains []struct {
				Name               string `json:"name"`
				DomainType         string `json:"domainType"`
				VerificationStatus string `json:"verificationStatus"`
				RedirectForName    string `json:"redirectForName"`
				DNSRecord          struct {
					Type string `json:"type"`
					Name string `json:"name"`
				} `json:"dnsRecord"`
			} `json:"customDomains"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("decode MCP: %v (raw=%s)", err, raw)
		}
		var out []normDomain
		for _, d := range decoded.CustomDomains {
			out = append(out, normalize(d.Name, d.DomainType, d.VerificationStatus, d.RedirectForName, d.DNSRecord.Type, d.DNSRecord.Name))
		}
		return sortNorm(out)
	}
	if bp, api := mcpList(bpID), mcpList(apiID); len(bp) != 2 || !slices.Equal(bp, api) {
		t.Fatalf("MCP parity mismatch:\nbp = %+v\napi = %+v", bp, api)
	}
}
