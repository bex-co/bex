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
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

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
		own       = ownWorkspaceLogOwn
		other     = ownWorkspaceLogOther
		otherCron = ownWorkspaceLogOtherCron
		foreign   = ownWorkspaceLogForeign
		nowhere   = "srv-c185th5c2rvvnhbfiltj"
		key       = ownWorkspaceLogKey
		twoOwners = "resources queried must all belong to a single owner"
	)
	f := newOwnWorkspaceLogs(t)
	h, srv, now, otherKV, otherPG, foreignPG := f.h, f.srv, f.now, f.otherKV, f.otherPG, f.foreignPG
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

// TestMCPLogToolsTakeAResourceInItsOwnWorkspace is w6/413: Render's list_logs
// and list_log_label_values forward a call to /v1/logs or /v1/logs/values
// with the workspace it names or selects as ownerId (pkg/logs/tools.go at
// render-mcp-server@7466ded), and its Resolve leaves the resource array to
// that read (pkg/workspace/tools.go resourceOwner), which takes a resource of
// any workspace the caller belongs to (w6/398). Read live 2026-12-25 with the
// reference account's Render CLI login, which belongs to two workspaces: a
// web service, a cron job and a Postgres of one read on both tools with the
// other selected or named as workspaceId, and resources of both answer
// `received response code 400: resources queried must all belong to a single
// owner` in either order, after the handler's own unparsed startTime and a
// resource it cannot find, and before an inverted window. A resource of a
// workspace the caller is not in, and one of its creator's other workspace to
// an API key of one, still read as one that exists nowhere.
func TestMCPLogToolsTakeAResourceInItsOwnWorkspace(t *testing.T) {
	const (
		own       = ownWorkspaceLogOwn
		other     = ownWorkspaceLogOther
		otherCron = ownWorkspaceLogOtherCron
		foreign   = ownWorkspaceLogForeign
		nowhere   = "srv-c185th5c2rvvnhbfiltj"
		twoOwners = "received response code 400: resources queried must all belong to a single owner"
		reads     = ""
	)
	f := newOwnWorkspaceLogs(t)
	otherPG, otherKV, foreignPG := f.otherPG.Name, f.otherKV.Name, f.foreignPG.Name
	call := func(cs *mcp.ClientSession, tool string, args map[string]any) (bool, string) {
		t.Helper()
		args = maps.Clone(args)
		if tool == "list_log_label_values" {
			args["label"] = "instance"
		}
		return callResult(t, cs, tool, args)
	}
	check := func(cs *mcp.ClientSession, how string, args map[string]any, want string) {
		t.Helper()
		for _, tool := range []string{"list_logs", "list_log_label_values"} {
			failed, got := call(cs, tool, args)
			switch {
			case want == reads && (failed || strings.Contains(got, "not found")):
				t.Errorf("%s %v %s = %q, want it read", tool, args, how, got)
			case want != reads && (!failed || got != want):
				t.Errorf("%s %v %s = isError %v %q, want %q", tool, args, how, failed, got, want)
			}
		}
	}
	in := func(workspace string, resources ...string) map[string]any {
		args := map[string]any{"resource": resources}
		if workspace != "" {
			args["workspaceId"] = workspace
		}
		return args
	}
	with := func(args, more map[string]any) map[string]any {
		out := maps.Clone(args)
		maps.Copy(out, more)
		return out
	}
	inverted := map[string]any{"startTime": f.now.Format(time.RFC3339), "endTime": f.now.Add(-time.Hour).Format(time.RFC3339)}
	unparsed := `parsing time "yesterday" as "2006-01-02T15:04:05Z07:00": cannot parse "yesterday" as "2006"`
	missing := func(id string) string { return "received response code 404: not found: service: " + id }

	member := core.Identity{Subject: "client-1", Method: core.MethodSession, Human: true}
	cs := mcpSessionIdentity(t, f.srv, member)
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		// A resource of the caller's other workspace, beside either.
		{in("tea-a", other), reads},
		{in("tea-a", otherCron), reads},
		{in("tea-a", otherPG), reads},
		{in("tea-a", otherKV), reads},
		{in("tea-c", own), reads},
		{in("tea-a", other, otherPG), reads},
		// A name, bex's extension, is looked up in the workspace named.
		{in("tea-a", "api"), reads},
		{in("tea-c", "api", other), reads},
		{in("tea-a", "api", other), twoOwners},
		// Two workspaces' resources, in either order.
		{in("tea-a", own, other), twoOwners},
		{in("tea-a", other, own), twoOwners},
		{in("tea-c", own, otherCron), twoOwners},
		{in("tea-a", own, otherPG), twoOwners},
		// After the handler's own refusal and a resource it cannot find,
		// and before the window.
		{with(in("tea-a", own, other), map[string]any{"startTime": "yesterday"}), unparsed},
		{in("tea-a", own, other, nowhere), missing(nowhere)},
		{in("tea-a", nowhere, own, other), missing(nowhere)},
		{with(in("tea-a", own, other), inverted), twoOwners},
		// A workspace the caller is not in holds nothing it can be told of.
		{in("tea-a", foreign), missing(foreign)},
		{in("tea-c", foreign), missing(foreign)},
		{in("tea-a", own, foreign), missing(foreign)},
		{in("tea-a", foreign, other), missing(foreign)},
		{in("tea-a", foreignPG), "received response code 404: not found"},
	} {
		check(cs, "naming its workspace", tc.args, tc.want)
	}

	// The lines and instances are the other workspace's resource's, and a
	// name's the named workspace's.
	for _, tc := range []struct {
		args    map[string]any
		app, id string
	}{
		{in("tea-a", other), core.CRName("tea-c", "api"), other},
		{in("tea-c", own), core.CRName("tea-a", "api"), own},
		{in("tea-a", "api"), core.CRName("tea-a", "api"), own},
		{in("tea-c", "api"), core.CRName("tea-c", "api"), other},
	} {
		if _, got := call(cs, "list_logs", tc.args); !strings.Contains(got, "hello from "+tc.app+`"`) {
			t.Errorf("list_logs %v = %s, want the lines of %s", tc.args, got, tc.app)
		}
		if _, got := call(cs, "list_log_label_values", tc.args); !strings.HasPrefix(got, `["`+tc.id+"-") {
			t.Errorf("list_log_label_values %v = %s, want the instances of %s", tc.args, got, tc.id)
		}
	}

	// A workspace selected for the session reads alike.
	session := mcpSelectingSession(t, f.srv, member)
	selectWorkspace(t, session, "tea-a")
	check(session, "with tea-a selected", in("", other), reads)
	check(session, "with tea-a selected", in("", otherPG), reads)
	check(session, "with tea-a selected", in("", own, other), twoOwners)
	check(session, "with tea-a selected", in("", foreign), missing(foreign))
	if _, got := call(session, "list_logs", in("", other)); !strings.Contains(got, "hello from "+core.CRName("tea-c", "api")+`"`) {
		t.Errorf("list_logs of tea-c's service with tea-a selected = %s, want its lines", got)
	}

	// An API key of tea-a reads tea-a's service, and the service of its
	// creator's other workspace as one that exists nowhere.
	key := core.Identity{Subject: ownWorkspaceLogKey, ClientID: ownWorkspaceLogKey, Method: core.MethodOAuth2}
	keySession := mcpSessionIdentity(t, f.srv, key)
	check(keySession, "as an API key of tea-a", in("tea-a", own), reads)
	check(keySession, "as an API key of tea-a", in("tea-a", other), missing(other))
	check(keySession, "as an API key of tea-a", in("tea-a", otherPG), "received response code 404: not found")
	// Naming no workspace, a name sends the call to the key's one workspace,
	// where an id of another reads as one that exists nowhere too, as beside
	// any ownerId (w6/398): bex told it from an absent one with `forbidden`.
	check(keySession, "as an API key of tea-a naming none", in("", "api", other), missing(other))
	check(keySession, "as an API key of tea-a naming none", in("", "api", foreign), missing(foreign))
	check(keySession, "as an API key of tea-a naming none", in("", "api", own), reads)
}

// The resources of w6/398's and w6/413's reads: client-1 belongs to tea-a and
// tea-c, tea-b is a workspace they are not in, and key-a is an API key of
// tea-a that client-1 minted.
const (
	ownWorkspaceLogOwn       = "srv-aaaaaaaaaaaaaaaaaaaa" // tea-a's api
	ownWorkspaceLogOther     = "srv-cccccccccccccccccccc" // tea-c's api
	ownWorkspaceLogOtherCron = "crn-cccccccccccccccccccc" // tea-c's nightly
	ownWorkspaceLogForeign   = "srv-bbbbbbbbbbbbbbbbbbbb" // tea-b's api
	ownWorkspaceLogKey       = "key-a"
)

// ownWorkspaceLogs is the composed server w6/398's and w6/413's tests read,
// with tea-c's Key Value and Postgres and tea-b's Postgres. Each line names
// the resource it was read for ("hello from <CR name>"), and the label-value
// store answers that name with "-1".
type ownWorkspaceLogs struct {
	h                  http.Handler
	srv                *Server
	now                time.Time
	otherKV            *appv1alpha1.KeyValue
	otherPG, foreignPG *appv1alpha1.Database
}

func newOwnWorkspaceLogs(t *testing.T) ownWorkspaceLogs {
	t.Helper()
	now := currentHour()
	cron := tenantWebApp("tea-c", ownWorkspaceLogOtherCron, "nightly")
	cron.Spec.Type, cron.Spec.Schedule = appv1alpha1.TypeCronJob, "0 3 * * *"
	otherKV, otherPG := censusDatastore("tea-c", "cache", now.Add(-24*time.Hour))
	_, foreignPG := censusDatastore("tea-b", "other", now.Add(-24*time.Hour))
	key := ownWorkspaceLogKey
	h, srv := serverWith(t, &core.Base{
		Client: fakeClient(tenantWebApp("tea-a", ownWorkspaceLogOwn, "api"), tenantWebApp("tea-c", ownWorkspaceLogOther, "api"), cron,
			tenantWebApp("tea-b", ownWorkspaceLogForeign, "api"), otherKV, otherPG, foreignPG),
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
	return ownWorkspaceLogs{h: h, srv: srv, now: now, otherKV: otherKV, otherPG: otherPG, foreignPG: foreignPG}
}
