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
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/398: Render's /v1/logs, /logs/values and /logs/subscribe read a
// resource named by its id in its own workspace, whatever ownerId names (read
// live 2026-12-25 with the reference account's Render CLI login, which
// belongs to two workspaces):
//
//   - a web service, a cron job and a Postgres of the login's other workspace
//     read beside either workspace's ownerId, beside a workspace id that
//     exists nowhere and beside a value that is no id;
//   - resources of two workspaces answer 400 `resources queried must all
//     belong to a single owner`, in either order: after a resource it cannot
//     find and a region without a project, and before the window, a zero
//     limit and every filter.
//
// A resource of a workspace the caller does not belong to still reads as one
// that exists nowhere, and so does a resource of the creator's other
// workspace to an API key of one. A name, bex's extension, is still looked
// up in the workspace ownerId names.
func TestRenderLogReadsTakeAResourceInItsOwnWorkspace(t *testing.T) {
	const (
		own       = "srv-aaaaaaaaaaaaaaaaaaaa" // tea-a's api
		other     = "srv-cccccccccccccccccccc" // tea-c's api
		otherCron = "crn-cccccccccccccccccccc" // tea-c's nightly
		foreign   = "srv-bbbbbbbbbbbbbbbbbbbb" // tea-b's, a workspace the caller is not in
		nowhere   = "srv-c185th5c2rvvnhbfiltj"
		key       = "key-a" // an API key of tea-a, minted by the caller
		twoOwners = "resources queried must all belong to a single owner"
	)
	now := currentHour()
	cron := tenantWebApp("tea-c", otherCron, "nightly")
	cron.Spec.Type, cron.Spec.Schedule = appv1alpha1.TypeCronJob, "0 3 * * *"
	otherKV, otherPG := censusDatastore("tea-c", "cache", now.Add(-24*time.Hour))
	_, foreignPG := censusDatastore("tea-b", "other", now.Add(-24*time.Hour))
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(tenantWebApp("tea-a", own, "api"), tenantWebApp("tea-c", other, "api"), cron,
			tenantWebApp("tea-b", foreign, "api"), otherKV, otherPG, foreignPG),
		Namespace:   "default",
		Workspace:   coretest.Members{"client-1": {"tea-a", "tea-c"}, key: {"tea-a"}},
		KeyCreators: coretest.KeyCreators{key: "client-1"},
		KeyGrants:   &grantStore{grants: map[string]core.KeyGrant{key: core.AllKeyGrant()}},
		Clock:       func() time.Time { return now },
		Plans:       proPlan(),
	}, Deps{
		LogHistory: func(_ context.Context, _ string, q logs.LogQuery) ([]logs.LogEntry, error) {
			return []logs.LogEntry{{
				Timestamp: now.Add(-10 * time.Minute).Format(time.RFC3339),
				Message:   "hello from " + q.App,
				Labels:    map[string]string{"service": q.App, "type": "app", "level": "info"},
			}}, nil
		},
		LogLabelValues: func(_ context.Context, _, _ string, q logs.LogQuery) ([]string, error) {
			return []string{q.App + "-1"}, nil
		},
	})
	// A tail stays open until its client leaves, so every read leaves on a
	// short deadline; the others have answered long before it.
	read := func(path string) (int, string, string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		req := httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx)
		req.Header.Set("Authorization", "Bearer "+testToken)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var body struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec.Code, body.Message, strings.TrimSpace(rec.Body.String())
	}
	inverted := "&startTime=" + now.Format(time.RFC3339) + "&endTime=" + now.Add(-time.Hour).Format(time.RFC3339)
	type answer struct {
		status  int
		message string
	}
	reads := answer{status: http.StatusOK}
	refused := answer{http.StatusBadRequest, twoOwners}
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&", "/v1/logs/subscribe?"} {
		for query, want := range map[string]answer{
			// A resource of the caller's other workspace, beside either
			// workspace, one that exists nowhere and a value that is no id.
			"ownerId=tea-a&resource=" + other:                               reads,
			"ownerId=tea-a&resource=" + otherCron:                           reads,
			"ownerId=tea-a&resource=" + otherPG.Name:                        reads,
			"ownerId=tea-a&resource=" + otherKV.Name:                        reads,
			"ownerId=tea-c&resource=" + own:                                 reads,
			"ownerId=tea-c185th5c2rvvnhbfiltj&resource=" + other:            reads,
			"ownerId=tea-b&resource=" + other:                               reads,
			"ownerId=nope&resource=" + other:                                reads,
			"ownerId=tea-a&resource=" + other + "&resource=" + other:        reads,
			"ownerId=tea-a&resource=" + other + "&resource=" + otherPG.Name: reads,
			// A name is looked up in the workspace ownerId names.
			"ownerId=tea-a&resource=api":                   reads,
			"ownerId=tea-c&resource=api":                   reads,
			"ownerId=tea-a&resource=api&resource=" + own:   reads,
			"ownerId=tea-c&resource=api&resource=" + other: reads,
			"ownerId=tea-a&resource=api&resource=" + other: refused,
			// Two workspaces' resources, in either order, whatever ownerId.
			"ownerId=tea-a&resource=" + own + "&resource=" + other:        refused,
			"ownerId=tea-a&resource=" + other + "&resource=" + own:        refused,
			"ownerId=tea-c&resource=" + own + "&resource=" + otherCron:    refused,
			"ownerId=tea-a&resource=" + own + "&resource=" + otherPG.Name: refused,
			"ownerId=tea-b&resource=" + own + "&resource=" + other:        refused,
			// After a resource it cannot find, in the order named...
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&resource=" + nowhere: {http.StatusNotFound, "not found: service: " + nowhere},
			"ownerId=tea-a&resource=" + nowhere + "&resource=" + own + "&resource=" + other: {http.StatusNotFound, "not found: service: " + nowhere},
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&resource=my-service": {http.StatusBadRequest, "unknown resource type for logs: my-service"},
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&region=oregon":       {http.StatusBadRequest, "region requires project"},
			// ...and before the window, a zero limit and every filter.
			"ownerId=tea-a&resource=" + own + "&resource=" + other + inverted:              refused,
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&limit=0":            refused,
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&instance=bogus":     refused,
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&type=bogus":         refused,
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&level=bogus":        refused,
			"ownerId=tea-a&resource=" + own + "&resource=" + other + "&direction=sideways": refused,
			// A workspace the caller is not in holds nothing it can be told of.
			"ownerId=tea-a&resource=" + foreign:                        {http.StatusNotFound, "not found: service: " + foreign},
			"ownerId=tea-c&resource=" + foreign:                        {http.StatusNotFound, "not found: service: " + foreign},
			"ownerId=tea-b&resource=" + foreign:                        {http.StatusNotFound, "not found: service: " + foreign},
			"ownerId=tea-a&resource=" + own + "&resource=" + foreign:   {http.StatusNotFound, "not found: service: " + foreign},
			"ownerId=tea-a&resource=" + foreign + "&resource=" + other: {http.StatusNotFound, "not found: service: " + foreign},
			"ownerId=tea-a&resource=" + foreignPG.Name:                 {http.StatusNotFound, "not found"},
		} {
			status, msg, body := read(path + query)
			switch {
			case want.status == http.StatusOK:
				if status != http.StatusOK || strings.Contains(body, "not found") || strings.Contains(body, twoOwners) {
					t.Errorf("GET %s%s = %d %s, want it read", path, query, status, body)
				}
			case status != want.status || msg != want.message:
				t.Errorf("GET %s%s = %d %s, want %d %q", path, query, status, body, want.status, want.message)
			}
		}
	}
	// The page is the other workspace's resource's, and a name the named
	// workspace's service's.
	for query, want := range map[string]string{
		"ownerId=tea-a&resource=" + other: core.CRName("tea-c", "api"),
		"ownerId=tea-c&resource=" + own:   core.CRName("tea-a", "api"),
		"ownerId=tea-a&resource=api":      core.CRName("tea-a", "api"),
		"ownerId=tea-c&resource=api":      core.CRName("tea-c", "api"),
	} {
		if _, _, body := read("/v1/logs?" + query); !strings.Contains(body, "hello from "+want+`"`) {
			t.Errorf("GET /v1/logs?%s = %s, want the lines of %s", query, body, want)
		}
	}
	// An API key of tea-a reads tea-a's service, and the service of its
	// creator's other workspace as one that exists nowhere.
	keyID := core.Identity{Subject: key, ClientID: key, Method: core.MethodOAuth2}
	if status, body := restAs(t, srv, keyID, http.MethodGet, "/v1/logs?ownerId=tea-a&resource="+own, ""); status != http.StatusOK {
		t.Errorf("an API key's GET /v1/logs?resource=<its workspace's> = %d %v, want it read", status, body)
	}
	for _, path := range []string{"/v1/logs?", "/v1/logs/values?label=instance&"} {
		for _, owner := range []string{"tea-a", "tea-c"} {
			status, body := restAs(t, srv, keyID, http.MethodGet, path+"ownerId="+owner+"&resource="+other, "")
			if status != http.StatusNotFound || body["message"] != "not found: service: "+other {
				t.Errorf("an API key's GET %sownerId=%s&resource=<another workspace's> = %d %v, want 404 not found: service", path, owner, status, body)
			}
		}
	}
}
