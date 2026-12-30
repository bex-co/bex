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
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/metrics"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/429: a /metrics read of resources two workspaces hold, each of which the
// caller may read, answers 400 `querying metrics for multiple owners is not
// supported`, and filters/path `cannot query for services owned by more than
// one user or team`. Read live 2026-12-27 with the reference account's Render
// CLI login, which belongs to two workspaces, read-only, on every /metrics
// read of its document:
//
//   - after each resource and instance is found, whose 404 answers first, and
//     after the window's order, the step, the quantile and the
//     aggregationMethod;
//   - before bandwidth-sources' cap of 30, and after the cap of 50 beside a
//     project;
//   - for a resource named beside another workspace's instance, or two
//     instances alone, and before a Postgres's instance is refused;
//   - beside a project, a resource of another workspace is that resource's
//     404, as any the project does not hold, and an instance of one is
//     refused.
//
// A resource of a workspace the caller is not in is one that exists nowhere.
func TestRenderMetricsReadRefusesResourcesOfTwoWorkspaces(t *testing.T) {
	const (
		own       = "srv-aaaaaaaaaaaaaaaaaaaa" // tea-a's api
		sibling   = "srv-dddddddddddddddddddd" // tea-a's web
		other     = "srv-cccccccccccccccccccc" // tea-c's api
		foreign   = "srv-bbbbbbbbbbbbbbbbbbbb" // tea-b's api, whose workspace the caller is not in
		nowhere   = "srv-c185th5c2rvvnhbfiltj"
		prj       = "prj-c185th5c2rvvnhbfilt0" // tea-a's, holding own
		key       = "key-a"                    // an API key of tea-a the caller made
		twoOwners = "querying metrics for multiple owners is not supported"
		twoTeams  = "cannot query for services owned by more than one user or team"
	)
	now := currentHour()
	members := coretest.Members{"client-1": {"tea-a", "tea-c"}, key: {"tea-a"}}
	point := []metrics.MetricSeries{{Unit: "cpu", Points: []metrics.MetricPoint{{Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339), Value: 1}}}}
	_, ownPG := censusDatastore("tea-a", "main", now.Add(-24*time.Hour))
	otherKV, otherPG := censusDatastore("tea-c", "main", now.Add(-24*time.Hour))
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(tenantWebApp("tea-a", own, "api"), tenantWebApp("tea-a", sibling, "web"),
			tenantWebApp("tea-c", other, "api"), tenantWebApp("tea-b", foreign, "api"), ownPG, otherPG, otherKV),
		Namespace: "default",
		Workspace: members,
		MemberWorkspaceIDs: func(_ context.Context, id core.Identity) ([]string, error) {
			return members[id.Subject], nil
		},
		KeyCreators: coretest.KeyCreators{key: "client-1"},
		KeyGrants:   &grantStore{grants: map[string]core.KeyGrant{key: core.AllKeyGrant()}},
		Clock:       func() time.Time { return now },
		Plans:       proPlan(),
	}, Deps{
		ResourceMetricsRange: func(context.Context, metrics.ResourceMetricsRangeRequest) ([]metrics.MetricSeries, error) {
			return point, nil
		},
		RequestMetrics: func(context.Context, metrics.RequestMetricsRequest) ([]metrics.MetricSeries, error) {
			return point, nil
		},
	})
	srv.Metrics.Projects = &round9Projects{workspace: "tea-a", byProject: map[string][]savedsearch.Resource{
		prj: {{ID: own, Type: appv1alpha1.TypeWebService}},
	}}

	message := func(body []byte) string {
		var answer struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		_ = json.Unmarshal(body, &answer)
		if answer.Code != "" {
			return answer.Message + " code " + answer.Code
		}
		return answer.Message
	}
	refuses := func(query string, status int, msg string) {
		t.Helper()
		rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, "")
		if got := message(rec.Body.Bytes()); rec.Code != status || got != msg {
			t.Errorf("GET /v1/metrics/%s = %d %s, want %d %q", query, rec.Code, rec.Body, status, msg)
		}
	}
	reads := func(query string) {
		t.Helper()
		if rec := do(t, h, http.MethodGet, "/v1/metrics/"+query, testToken, ""); rec.Code != http.StatusOK {
			t.Errorf("GET /v1/metrics/%s = %d %s, want it read", query, rec.Code, rec.Body)
		}
	}

	// Every read, in either order, after a resource that exists nowhere.
	walked := 0
	for path, item := range renderMetricsReads(t) {
		walked++
		read, want, missing := strings.TrimPrefix(path, "/metrics/")+"?", twoOwners, "not found: "+nowhere
		switch read {
		case "http-latency?":
			read += "quantile=0.5&"
		case "filters/path?":
			want, missing = twoTeams, "not found"
		}
		a, c, ghost := own, other, nowhere
		if renderMetricsDatastorePaths[path] {
			a, c, ghost = ownPG.Name, otherPG.Name, "dpg-c185th5c2rvvnhbfilug"
			missing = "not found: " + ghost
		}
		named := func(ids ...string) string {
			return read + renderMetricsScope(item) + "=" + strings.Join(ids, "&"+renderMetricsScope(item)+"=")
		}
		refuses(named(a, c), http.StatusBadRequest, want)
		refuses(named(c, a), http.StatusBadRequest, want)
		refuses(named(a, c, ghost), http.StatusNotFound, missing)
		refuses(named(ghost, a, c), http.StatusNotFound, missing)
	}
	if walked != 25 {
		t.Errorf("walked %d /metrics reads, want the 25 bex serves", walked)
	}
	// Resources of one workspace, whichever it is, still read, and a bex path
	// Render has none of refuses two workspaces' alike.
	reads("cpu?resource=" + own + "&resource=" + sibling)
	reads("cpu?resource=" + other)
	refuses("db-connections?resource="+ownPG.Name+"&resource="+otherPG.Name, http.StatusBadRequest, twoOwners)
	refuses("cpu?resource="+own+"&resource="+otherKV.Name, http.StatusBadRequest, twoOwners)
	refuses("cpu?resource="+ownPG.Name+"&service="+other, http.StatusBadRequest, twoOwners)

	// The arguments answer first, as they do before a missing resource.
	both := "&resource=" + own + "&resource=" + other
	inverted := "startTime=" + now.Format("2006-01-02T15:04:05Z") + "&endTime=" + now.Add(-time.Hour).Format("2006-01-02T15:04:05Z")
	refuses("cpu?"+inverted+both, http.StatusBadRequest, "end time must be after start time")
	refuses("bandwidth-sources?"+inverted+both, http.StatusBadRequest, "end time must be after start time")
	refuses("filters/application?"+inverted+both, http.StatusBadRequest, "end time must be after start time")
	refuses("cpu?resolutionSeconds=5"+both, http.StatusBadRequest, "resolutionSeconds must be >= 30")
	refuses("cpu?aggregationMethod=NOPE"+both, http.StatusBadRequest, "CPU does not support aggregation method NOPE")
	refuses("cpu?region=oregon"+both, http.StatusBadRequest, "filtering metrics by region requires a project or environment filter")
	refuses("cpu?instance=nonsense"+both, http.StatusBadRequest, "invalid instance id: nonsense")
	refuses("http-latency?quantile=2"+both, http.StatusBadRequest, "quantile must be between 0 and 1")
	refuses("http-latency?"+both[1:], http.StatusBadRequest, "required parameter [quantile] not present")
	refuses("filters/path?foo=1"+both, http.StatusBadRequest, "invalid filter parameter: foo is not a valid field")
	refuses("filters/path?resource="+own+"&resource="+ownPG.Name+"&resource="+other, http.StatusNotFound, "not found")

	// The count comes after, repeats included.
	refuses("bandwidth-sources?resource="+strings.Join(slices.Repeat([]string{own}, 31), "&resource="), http.StatusBadRequest,
		"too many resources requested (max 30, got 31) code "+metrics.TooManyResourcesCode)
	refuses("bandwidth-sources?resource="+strings.Join(slices.Repeat([]string{own}, 31), "&resource=")+"&resource="+other, http.StatusBadRequest, twoOwners)

	// An instance names its resource, beside a resource or alone.
	ownInstance, otherInstance := "&instance="+own+"-z0001", "&instance="+other+"-z0001"
	for _, path := range []string{"cpu", "memory", "filters/application", "disk-usage", "active-connections"} {
		refuses(path+"?"+ownInstance[1:]+otherInstance, http.StatusBadRequest, twoOwners)
		refuses(path+"?resource="+own+otherInstance, http.StatusBadRequest, twoOwners)
		refuses(path+"?resource="+other+ownInstance, http.StatusBadRequest, twoOwners)
		refuses(path+"?resource="+own+ownInstance+otherInstance, http.StatusBadRequest, twoOwners)
		refuses(path+"?resource="+own+otherInstance+"&instance="+nowhere+"-z0001", http.StatusNotFound, "not found: "+nowhere)
		refuses(path+"?resource="+other+"&instance="+ownPG.Name+"-z0001", http.StatusBadRequest, twoOwners)
		refuses(path+"?resource="+ownPG.Name+"&instance="+ownPG.Name+"-z0001", http.StatusBadRequest, "invalid instance ID "+ownPG.Name+"-z0001")
		reads(path + "?resource=" + own + "&instance=" + sibling + "-z0001")
	}

	// Beside a project, and past its cap.
	inProject := "?project=" + prj
	for _, path := range []string{"cpu", "filters/application"} {
		refuses(path+inProject+"&resource="+other, http.StatusNotFound, "not found: "+other)
		refuses(path+inProject+both, http.StatusNotFound, "not found: "+other)
		refuses(path+inProject+otherInstance, http.StatusBadRequest, twoOwners)
		refuses(path+inProject+"&resource="+own+otherInstance, http.StatusBadRequest, twoOwners)
		reads(path + inProject + ownInstance)
	}
	refuses("cpu"+inProject+strings.Repeat("&resource="+own, 51)+otherInstance, http.StatusBadRequest,
		"too many resources in scope (max 50, got 51) code "+metrics.TooManyResourcesCode)

	// Beside a resource of a workspace the caller is not in, or of its
	// creator's other one for an API key of one, a read answers as that
	// resource alone does, and never that two workspaces hold them.
	for _, path := range []string{"cpu?", "bandwidth-sources?", "filters/application?", "filters/path?"} {
		refuses(path+"resource="+foreign, http.StatusForbidden, "forbidden")
		refuses(path+"resource="+own+"&resource="+foreign, http.StatusForbidden, "forbidden")
	}
	refuses("cpu?resource="+own+"&instance="+foreign+"-z0001", http.StatusNotFound, "not found: "+foreign)
	keyID := core.Identity{Subject: key, ClientID: key, Method: core.MethodOAuth2}
	for query, want := range map[string]string{
		"cpu?resource=" + own + "&resource=" + other: "forbidden",
		"cpu?resource=" + own + otherInstance:        "not found: " + other,
	} {
		if _, body := restAs(t, srv, keyID, http.MethodGet, "/v1/metrics/"+query, ""); body["message"] != want {
			t.Errorf("an API key's GET /v1/metrics/%s = %v, want %q", query, body, want)
		}
	}

	// GraphQL's reads refuse them in the same words, before their arguments.
	// An MCP call that names no workspace is asked for one, before the tool runs.
	gql := func(query string) string {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"query": query})
		return do(t, h, http.MethodPost, "/graphql", testToken, string(body)).Body.String()
	}
	values := `["` + own + `", "` + other + `"]`
	for query, want := range map[string]string{
		`{ metrics(query: {filters: [{field: "RESOURCE", values: ` + values + `}], name: "CPU"}) { series { unit } } }`:                         twoOwners,
		`{ metricsFilters(query: {filters: [{field: "RESOURCE", values: ` + values + `}], outputFilters: ["INSTANCE"]}) { values { field } } }`: twoOwners,
		`{ metricsPathFilterSuggestions(query: {serviceIDs: ` + values + `}) { paths } }`:                                                       twoTeams,
	} {
		if got := gql(query); !strings.Contains(got, want) {
			t.Errorf("GraphQL %s = %s, want %q", query, got, want)
		}
	}
	cs := mcpSessionIdentity(t, srv, core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true})
	args := map[string]any{"resource": []string{own, other}, "metricTypes": []string{"cpu_usage"}}
	if failed, got := callResult(t, cs, "get_metrics", args); !failed || got != renderNoWorkspaceFor("get_metrics") {
		t.Errorf("get_metrics %v = isError %v %q, want the no-workspace sentence", args, failed, got)
	}
}
