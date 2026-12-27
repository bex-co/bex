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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// filterReads asks the composed server, on REST, for the lists of one test.
type filterReads struct{ env *censusEnv }

// names is the rows GET /v1/<path>?<query> lists, each by its first field of
// the given name.
func (r filterReads) names(path, query, field string, want ...string) {
	r.env.t.Helper()
	got := r.env.restRaw(path, query)
	var rows []map[string]any
	if got.status == http.StatusOK {
		if err := json.Unmarshal([]byte(got.body), &rows); err != nil {
			r.env.t.Fatal(err)
		}
	}
	listed := []string{}
	for _, row := range rows {
		for _, inner := range row {
			if object, ok := inner.(map[string]any); ok {
				row = object
			}
		}
		name, _ := row[field].(string)
		listed = append(listed, name)
	}
	slices.Sort(listed)
	slices.Sort(want)
	if got.status != http.StatusOK || !slices.Equal(listed, want) {
		r.env.t.Errorf("GET /v1/%s?%s = %d %s, want %v", path, query, got.status, got.body, want)
	}
}

func (r filterReads) refuses(path, query string, status int, message string) {
	r.env.t.Helper()
	if got := r.env.restRaw(path, query); got.status != status || got.message != message {
		r.env.t.Errorf("GET /v1/%s?%s = %d %s, want %d %q", path, query, got.status, got.body, status, message)
	}
}

// refusesFirst: the refusal query answers alone answers beside filter too.
func (r filterReads) refusesFirst(path, query, filter string) {
	r.env.t.Helper()
	want := r.env.restRaw(path, query)
	if want.status < 400 {
		r.env.t.Fatalf("GET /v1/%s?%s = %d %s, want a refusal", path, query, want.status, want.body)
	}
	for _, sent := range []string{query + "&" + filter, filter + "&" + query} {
		r.refuses(path, sent, want.status, want.message)
	}
}

// TestRenderListsReadBlankAndUnknownFiltersAsRendersDo is Render's live read
// (2026-12-27, w6/m1173) of the list filters bex refused in the pinned
// document's words, through the composed server: a value no row has, a blank or
// padded one included, lists none, one type outside the routes' two drops that
// filter, and a custom domain list's two enums and the build sources'
// includePreviews are refused in Render's words, before a limit and a cursor.
func TestRenderListsReadBlankAndUnknownFiltersAsRendersDo(t *testing.T) {
	site := tenantWebApp("tea-a", "srv-dddddddddddddddddddd", "site")
	site.Spec.Type, site.Spec.Repo, site.Spec.Image, site.Spec.PublishPath = appv1alpha1.TypeStaticSite, "https://github.com/bex-co/example", "", "dist"
	site.Spec.Hosts = []string{"example.com", "www.example.com"}
	site.Spec.Routes = []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/old", Destination: "/new"}, {Type: "rewrite", Source: "/app", Destination: "/index.html"}}
	site.Spec.Headers = []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}, {Path: "/app", Name: "Cache-Control", Value: "no-store"}}
	env := newCensusEnv(t, site)
	read := filterReads{env}
	const service = "services/srv-dddddddddddddddddddd/"

	t.Run("custom domains", func(t *testing.T) {
		env.t = t
		const path = service + "custom-domains"
		const both = "example.com www.example.com"
		for query, want := range map[string]string{
			"": both, "name=example.com": "example.com", "name=example.com,www.example.com": both, "name=nope,www.example.com": "www.example.com",
			"name=example.com&name=www.example.com": both, "name=,example.com": "example.com",
			"name=": "", "name=%20": "", "name=%20example.com": "", "name=EXAMPLE.COM": "", "name=nope": "",
			"domainType=apex": "example.com", "domainType=subdomain": "www.example.com",
			"verificationStatus=verified": both, "verificationStatus=unverified": "",
			"domainType=apex&name=www.example.com": "",
		} {
			read.names(path, query, "name", strings.Fields(want)...)
		}
		for filter, valid := range map[string]string{
			"domainType":         "Valid domain types are [apex, subdomain]",
			"verificationStatus": "Valid verification statuses are [verified, unverified]",
		} {
			value := map[string]string{"domainType": "apex", "verificationStatus": "verified"}[filter]
			for sent, named := range map[string]string{"nope": ": nope", "": ": ", "%20": "", "%20" + value: "", strings.ToUpper(value): "", "%3Cx%3E": ""} {
				read.refuses(path, filter+"="+sent, http.StatusBadRequest, "invalid "+filter+named+". "+valid)
			}
			for _, query := range []string{
				filter + "=" + value + ",nope", filter + "=" + value + ",", filter + "=" + value + "," + value,
				filter + "=" + value + "&" + filter + "=" + value, filter + "=nope&" + filter + "=",
			} {
				read.refuses(path, query, http.StatusBadRequest, filter+" filter only accepts one value")
			}
			for _, after := range []string{"limit=0", "limit=x", "cursor=x", "name=nope"} {
				read.refusesFirst(path, filter+"=nope", after)
			}
			read.refusesFirst(path, "createdBefore=yesterday", filter+"=nope")
			read.refusesFirst(path, "foo=1", filter+"=nope")
			read.refuses("services/srv-nowhere/custom-domains", filter+"=nope", http.StatusBadRequest, "invalid "+filter+": nope. "+valid)
		}
		read.refusesFirst(path, "domainType=nope", "verificationStatus=nope")
	})

	t.Run("routes and headers", func(t *testing.T) {
		env.t = t
		for query, want := range map[string]string{
			"": "/old /app", "type=redirect": "/old", "type=rewrite": "/app", "type=redirect,rewrite": "/old /app",
			"type=nope": "/old /app", "type=": "/old /app", "type=%20redirect": "/old /app", "type=redirect,nope": "/old /app",
			"type=redirect,": "/old /app", "type=redirect&type=": "/old /app", "type=REDIRECT": "/old /app",
			"source=/old": "/old", "source=/old,/app": "/old /app", "source=nope": "", "source=": "", "source=%20/old": "", "source=,/old": "/old",
			"destination=/new": "/old", "destination=nope": "", "destination=": "", "destination=%20/new": "",
			"type=nope&source=/app": "/app", "type=redirect&source=/app": "",
		} {
			read.names(service+"routes", query, "source", strings.Fields(want)...)
		}
		for query, want := range map[string]string{
			"": "X-Frame-Options Cache-Control", "name=X-Frame-Options": "X-Frame-Options", "name=nope": "", "name=": "", "name=%20X-Frame-Options": "",
			"path=/app": "Cache-Control", "path=nope": "", "path=": "", "path=%20/app": "",
			"value=DENY": "X-Frame-Options", "value=nope": "", "value=": "", "value=%20DENY": "", "value=,DENY": "X-Frame-Options",
		} {
			read.names(service+"headers", query, "name", strings.Fields(want)...)
		}
	})

	t.Run("owners", func(t *testing.T) {
		env.t = t
		for query, want := range map[string]string{
			"": "tea-a tea-c", "name=Alpha%20Team": "tea-a", "name=nope,Alpha%20Team": "tea-a", "name=,Alpha%20Team": "tea-a",
			"name=nope": "", "name=": "", "name=%20Alpha%20Team": "", "name=ALPHA%20TEAM": "",
			"email=nobody@example.com": "", "email=": "", "email=%20": "",
		} {
			read.names("owners", query, "id", strings.Fields(want)...)
		}
	})

	t.Run("registry credentials", func(t *testing.T) {
		env.t = t
		for query, want := range map[string]string{
			"type=GITHUB": "gh", "type=GITHUB,DOCKER": "gh hub", "type=NOPE": "", "type=": "gh hub", "type=%20GITHUB": "", "type=github": "",
			"type=NOPE,GITHUB": "gh", "type=GITHUB,": "gh", "type=NOPE&ownerId=tea-nowhere": "",
		} {
			read.names("registrycredentials", query, "name", strings.Fields(want)...)
		}
		for _, first := range []string{"foo=1", "createdBefore=yesterday", "limit=x", "cursor=x"} {
			read.refusesFirst("registrycredentials", first, "type=NOPE")
		}
	})

	t.Run("build sources", func(t *testing.T) {
		env.t = t
		const path, parse = "build-sources", "includePreviews must be a boolean"
		for _, taken := range []string{"true", "TRUE", "false", "0", "t"} {
			read.names(path, "includePreviews="+taken, "name", "alpha", "beta", "gamma")
		}
		for sent, refusal := range map[string]string{
			"maybe": parse + `: strconv.ParseBool: parsing "maybe": invalid syntax`, "": parse + `: strconv.ParseBool: parsing "": invalid syntax`,
			"%20true": parse, "%3Cx%3E": parse,
			"true,false": "includePreviews accepts a single boolean", "true,": "includePreviews accepts a single boolean",
			"true&includePreviews=true": "includePreviews accepts a single boolean",
		} {
			read.refuses(path, "includePreviews="+sent, http.StatusBadRequest, refusal)
		}
		for _, after := range []string{"limit=0", "limit=x", "cursor=x", "ownerId=tea-nowhere"} {
			read.refusesFirst(path, "includePreviews=maybe", after)
		}
		read.refusesFirst(path, "foo=1", "includePreviews=maybe")
		read.refusesFirst(path, "createdBefore=yesterday", "includePreviews=maybe")
	})

	t.Run("overrides, log streams and workflows", func(t *testing.T) {
		env.t = t
		every := env.restRaw("notification-settings/overrides", "").body
		if !strings.Contains(every, "srv-aaaaaaaaaaaaaaaaaaaa") {
			t.Fatalf("GET /v1/notification-settings/overrides = %s, want the services' own", every)
		}
		for query, want := range map[string]string{
			"serviceId=srv-aaaaaaaaaaaaaaaaaaaa": "srv-aaaaaaaaaaaaaaaaaaaa", "serviceId=nope,srv-aaaaaaaaaaaaaaaaaaaa": "srv-aaaaaaaaaaaaaaaaaaaa",
			"serviceId=nope": "", "serviceId=%20srv-aaaaaaaaaaaaaaaaaaaa": "",
		} {
			read.names("notification-settings/overrides", query, "serviceId", strings.Fields(want)...)
		}
		if got := env.restRaw("notification-settings/overrides", "serviceId="); got.body != every {
			t.Errorf("GET /v1/notification-settings/overrides?serviceId= = %s, want every override", got.body)
		}
		// This server wires no log stream store: the filters reach it.
		for _, query := range []string{"logStreamId=nope", "logStreamId=", "resourceId=nope", "resourceId=", "resourceId=%20web", "resourceId=web,"} {
			if got := env.restRaw("logs/streams/resource", query); got.status != http.StatusServiceUnavailable {
				t.Errorf("GET /v1/logs/streams/resource?%s = %d %s, want the filter taken", query, got.status, got.body)
			}
		}
		for _, filter := range []string{"name", "workflowID", "environmentId"} {
			for _, value := range []string{"nope", "", "%20", "a,b", "a,"} {
				read.names("workflows", filter+"="+value, "id")
			}
		}
	})
}

// TestDisksOfAServiceTheCallerCannotFindAreNone: a disk list narrowed to a
// service of another workspace, or to one that exists nowhere, is empty on REST
// and GraphQL, as Render's list answers a serviceId it cannot find (read live
// 2026-12-27, w6/m1173), and MCP list_disks refuses both alike. A refusal with
// a cause of its own stands.
func TestDisksOfAServiceTheCallerCannotFindAreNone(t *testing.T) {
	const foreign, absent, own = "srv-eeeeeeeeeeeeeeeeeeee", "srv-ffffffffffffffffffff", "srv-aaaaaaaaaaaaaaaaaaaa"
	other := tenantWebApp("tea-b", foreign, "other")
	other.Spec.Disk = &appv1alpha1.DiskSpec{Name: "secret", MountPath: "/secret", SizeGB: 1}
	env := newCensusEnv(t, other)
	every, refused := env.rowsOf(env.twin("list-disks"), validCase{}, "REST")
	if refused != "" || len(every) == 0 {
		t.Fatalf("GET /v1/disks = %v %s, want the fixture's disks", every, refused)
	}
	for _, id := range []string{foreign, absent, "other", "nope", " " + own} {
		for _, surface := range []string{"REST", "GraphQL disks"} {
			if rows, refused := env.rowsOf(env.twin("list-disks"), validCase{params: map[string][]string{"serviceId": {id}}}, surface); refused != "" || len(rows) != 0 {
				t.Errorf("%s lists serviceId %q as %v %s, want no disk", surface, id, rows, refused)
			}
		}
		// A tool given an id says what it did not find
		// (TestMCPAbsentIDNamesItsKind), whether another workspace holds it or
		// none does.
		if rows, refused := env.rowsOf(env.twin("list-disks"), validCase{params: map[string][]string{"serviceId": {id}}}, "MCP list_disks"); len(rows) != 0 ||
			(refused != "NOT_FOUND: service not found" && !strings.HasPrefix(refused, "resource "+id+" was not found, so its workspace cannot be inferred.")) {
			t.Errorf("MCP list_disks lists serviceId %q as %v %s, want its not-found", id, rows, refused)
		}
	}
	read := filterReads{env}
	for _, query := range []string{"serviceId=" + foreign + "," + absent, "serviceId=" + foreign + "&serviceId=nope", "serviceId=" + absent + "&diskId=nope"} {
		read.names("disks", query, "id")
	}
	for _, first := range []string{"createdBefore=yesterday", "limit=x", "cursor=x", "ownerId=tea-nowhere"} {
		read.refusesFirst("disks", first, "serviceId="+absent)
	}

	svc := &apps.Service{Base: &core.Base{Client: fakeClient(tenantWebApp("tea-a", own, "api")), Namespace: "default",
		Workspace: fakeWorkspace{"user-1": "tea-a"}, Authz: censusChecker{}}}
	ctx := core.WithIdentity(t.Context(), core.Identity{Subject: "user-1", Method: core.MethodOAuth2, Human: true, CanonicalScopes: core.ScopeCloudAgents})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/disks?serviceId="+own, nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("GET /v1/disks?serviceId=%s without the read scope = %d %s, want the scope's 403", own, rec.Code, rec.Body)
	}
}
