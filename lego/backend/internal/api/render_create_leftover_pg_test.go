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
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// createdService is the workspace's one service called name: its App, and its
// deploys.
func createdService(t *testing.T, srv *Server, ownerID, name string) (*appv1alpha1.App, []store.Deploy) {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := srv.Apps.Client.List(t.Context(), &apps); err != nil {
		t.Fatal(err)
	}
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Labels[core.LabelTenant] != ownerID || a.Labels[core.LabelServiceName] != name {
			continue
		}
		deploys, err := srv.Deploys.Store.ListDeploys(t.Context(), store.ManagedAppID(a.Labels), store.DeployFilter{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return a, deploys
	}
	t.Fatalf("no service called %q", name)
	return nil, nil
}

// TestPGAnUnnamedSecretFileLeavesAServiceWithNoDeploy is Render's live read of
// a create with a secret file that has no name (2026-12-29, w7/116; the user's
// decision to match it, w7/125) through the composed server: the refusal
// leaves the service, which holds its name, has no deploy, and is billed
// nothing until its first one. The MCP create tools relay the answer. A dry
// run, and GraphQL, write nothing.
func TestPGAnUnnamedSecretFileLeavesAServiceWithNoDeploy(t *testing.T) {
	srv, own, _ := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.Apps.GitHub = nil // no test repository is read over the network
	h := buildHandler(t, srv)
	const refused = "empty environment variable key"
	body := func(name, more string) string {
		return `{"type":"web_service","name":"` + name + `","ownerId":"` + own.ID + `","repo":"https://github.com/acme/app","envVars":[{"key":"A","value":"1"}],` +
			`"secretFiles":[{"name":"kept.txt","content":"x"},{"name":"","content":"x"}],` + more +
			`"serviceDetails":{"runtime":"docker","disk":{"name":"data","mountPath":"/var/data","sizeGB":10}}}`
	}
	checkRenderCreateRefusals(t, h, "/v1/services", []renderCreateRefusal{
		{body: body("left", `"dryRun":true,`), want: refused, source: bexRuleW7125},
		{body: body("left", ""), want: refused, source: readW7116},
		// Its name is in use from then on, for a create without the file too.
		{body: body("left", ""), want: "name: (left) already in use", source: inferredW7116},
	})

	cs := mcpSessionAs(t, srv, "client-1")
	for tool, args := range map[string]map[string]any{
		"create_web_service": {"name": "left-web", "runtime": "docker"},
		"create_cron_job":    {"name": "left-cron", "runtime": "docker", "schedule": "0 * * * *"},
		"create_static_site": {"name": "left-site", "buildCommand": ""},
	} {
		maps.Copy(args, map[string]any{"workspaceId": own.ID, "repo": "https://github.com/acme/app",
			"secretFiles": []any{map[string]any{"name": "", "content": "x"}}})
		if isError, got := callResult(t, cs, tool, args); !isError || got != "received response code 400: "+refused {
			t.Errorf("%s = %q (isError %v), want the relayed refusal", tool, got, isError)
		}
	}

	for _, name := range []string{"left", "left-web", "left-cron", "left-site"} {
		a, deploys := createdService(t, srv, own.ID, name)
		if _, waits := a.Annotations[appv1alpha1.AnnotationAwaitingFirstDeploy]; !waits || len(deploys) != 0 {
			t.Errorf("%s waits for its first deploy = %v with %d deploys, want it waiting with none", name, waits, len(deploys))
		}
		if len(a.Spec.FilesFromSecrets) != 0 {
			t.Errorf("%s mounts %v, want none of the refused call's files", name, a.Spec.FilesFromSecrets)
		}
	}

	// Nothing is billed for a disk or a cron job that never deployed.
	st := srv.Deploys.Store.(*store.PGStore)
	diskSeconds := func(serviceID string) int64 {
		t.Helper()
		now := time.Now()
		rows, err := st.DiskUsageForWindow(t.Context(), now.Add(-time.Hour), now.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.AppID == serviceID {
				return r.GBSeconds
			}
		}
		return 0
	}
	owesMinimum := func(serviceID string) bool {
		t.Helper()
		month := store.MonthStartUTC(time.Now())
		if err := st.RecordActiveCronJobs(t.Context(), month); err != nil {
			t.Fatal(err)
		}
		months, err := st.CronJobMonths(t.Context(), month)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range months {
			if m.ServiceID == serviceID {
				return true
			}
		}
		return false
	}
	left, _ := createdService(t, srv, own.ID, "left")
	cron, _ := createdService(t, srv, own.ID, "left-cron")
	leftID, cronID := store.ManagedAppID(left.Labels), store.ManagedAppID(cron.Labels)
	if n := diskSeconds(leftID); n != 0 || owesMinimum(cronID) {
		t.Errorf("before a deploy the disk counts %d GB-seconds, and the cron job owes its minimum: %v; want neither", n, owesMinimum(cronID))
	}

	// A deploy starts each as any other service's first.
	for name, id := range map[string]string{"left": leftID, "left-cron": cronID} {
		if w := do(t, h, http.MethodPost, "/v1/services/"+id+"/deploys", testToken, `{}`); w.Code != http.StatusCreated {
			t.Fatalf("deploy of %s = %d %s, want 201", name, w.Code, strings.TrimSpace(w.Body.String()))
		}
		a, deploys := createdService(t, srv, own.ID, name)
		if _, waits := a.Annotations[appv1alpha1.AnnotationAwaitingFirstDeploy]; waits || len(deploys) != 1 {
			t.Errorf("%s still waits = %v with %d deploys, want its first deploy", name, waits, len(deploys))
		}
	}
	if n := diskSeconds(leftID); n == 0 || !owesMinimum(cronID) {
		t.Errorf("once deployed the disk counts %d GB-seconds, and the cron job owes its minimum: %v; want both", n, owesMinimum(cronID))
	}

	// It can be deleted like any other, which frees the name.
	site, _ := createdService(t, srv, own.ID, "left-site")
	if w := do(t, h, http.MethodDelete, "/v1/services/"+store.ManagedAppID(site.Labels), testToken, ""); w.Code != http.StatusNoContent {
		t.Errorf("delete = %d %s, want 204", w.Code, strings.TrimSpace(w.Body.String()))
	}
}

// TestPGAServiceOnAnotherGitHostKeepsDeploying is w7/125's other half: the
// REST and MCP creates take only the Git hosts Render takes, while a service
// already built from another host still deploys and can be edited.
func TestPGAServiceOnAnotherGitHostKeepsDeploying(t *testing.T) {
	srv, own, _ := absentIDServer(t, "client-1")
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.Apps.GitHub = nil // no test repository is read over the network
	h := buildHandler(t, srv)
	const repo = "https://codeberg.org/acme/app"
	create := fmt.Sprintf(`{"type":"web_service","name":"new","ownerId":%q,"repo":%q,"serviceDetails":{"runtime":"docker"}}`, own.ID, repo)
	if w := do(t, h, http.MethodPost, "/v1/services", testToken, create); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "passed in repository URL is invalid or unfetchable") {
		t.Fatalf("POST /v1/services on %s = %d %s, want Render's refusal", repo, w.Code, strings.TrimSpace(w.Body.String()))
	}

	gql(t, h, fmt.Sprintf(`mutation { createService(ownerId: %q, name: "old", repo: %q, branch: "main", runtime: "docker") { id } }`, own.ID, repo))
	a, before := createdService(t, srv, own.ID, "old")
	id := store.ManagedAppID(a.Labels)
	for _, call := range []struct {
		method, path, body string
		want               int
	}{
		{http.MethodPatch, "/v1/services/" + id, `{"autoDeploy":"no"}`, http.StatusOK},
		{http.MethodPatch, "/v1/services/" + id, `{"repo":"` + repo + `","branch":"release"}`, http.StatusOK},
		{http.MethodPost, "/v1/services/" + id + "/deploys", `{}`, http.StatusAccepted}, // behind its first
	} {
		if w := do(t, h, call.method, call.path, testToken, call.body); w.Code != call.want {
			t.Errorf("%s %s %s = %d %s, want %d", call.method, call.path, call.body, w.Code, strings.TrimSpace(w.Body.String()), call.want)
		}
	}
	var read struct{ Repo, Branch string }
	_ = json.Unmarshal(do(t, h, http.MethodGet, "/v1/services/"+id, testToken, "").Body.Bytes(), &read)
	if _, after := createdService(t, srv, own.ID, "old"); len(after) <= len(before) || read.Repo != repo || read.Branch != "release" {
		t.Errorf("the service has %d deploys after %d and reads %+v, want one more from %s at release", len(after), len(before), read, repo)
	}
}
