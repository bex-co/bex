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

package sandbox

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// w3-routine/384: a sandbox names the person who started it by email. Once they
// delete their account it names nobody, from the moment the deletion is
// accepted, and no surface answers the placeholder stored over the email. A
// sandbox they started before they changed their account's email holds the older
// address, which goes with the account too.
func TestASandboxNamesNobodyOnceItsCreatorDeletedTheirAccount(t *testing.T) {
	f := newGroupPagesFixture(t)
	// The reader is an Admin: nobody else sees another member's sandbox.
	f.svc.UserIDs, f.svc.Authz = f.st, adminChecker{}
	admin := dashboardCtx("id-admin", "admin@example.test")
	ctx := context.Background()
	run := time.Now().UnixNano()
	leaver, email := fmt.Sprintf("sandbox-leaver-%d", run), fmt.Sprintf("leaver-%d@example.test", run)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "id-admin": f.ws, leaver: f.ws}
	group := f.createGroup(t, "leavers").ID
	start := func(name, as string) string {
		t.Helper()
		data, code := f.query(t, dashboardCtx(leaver, as), `mutation($g: String, $n: String) { createSandbox(sandboxGroupId: $g, name: $n) { id } }`,
			map[string]any{"g": group, "n": name})
		if code != "" {
			t.Fatalf("create %s: %s", name, code)
		}
		f.settleCreates()
		return data["createSandbox"].(map[string]any)["id"].(string)
	}
	former := "former-" + email
	current, earlier := start("current", email), start("earlier", former)

	type names struct{ details, listed, event any }
	emailOf := func(box map[string]any) any {
		source, _ := box["source"].(map[string]any)
		return source["email"]
	}
	// read is who each GraphQL read says started the sandbox, nil for nobody.
	read := func(id string) names {
		t.Helper()
		data, code := f.query(t, admin, `query($id: String!, $g: String!) {
			sandbox(id: $id) { id source { ... on SandboxEmailSource { email } } }
			sandboxesForGroup(input: { sandboxGroupId: $g }) { sandboxes { id source { ... on SandboxEmailSource { email } } } }
			sandboxEvents(sandboxId: $id) { events { ... on SandboxLifecycleEvent { lifecycleType source userEmail user { id email } } } }
		}`, map[string]any{"id": id, "g": group})
		if code != "" {
			t.Fatalf("read %s: %s", id, code)
		}
		got := names{details: emailOf(data["sandbox"].(map[string]any))}
		for _, raw := range data["sandboxesForGroup"].(map[string]any)["sandboxes"].([]any) {
			if box := raw.(map[string]any); box["id"] == id {
				got.listed = emailOf(box)
			}
		}
		created := 0
		for _, raw := range data["sandboxEvents"].(map[string]any)["events"].([]any) {
			if e := raw.(map[string]any); e["lifecycleType"] == LifecycleCreated {
				created++
				got.event = e["userEmail"]
				if e["source"] != SourceDashboard {
					t.Errorf("the created event = %v, want it through the dashboard", e)
				}
			}
		}
		if created != 1 {
			t.Fatalf("%d created events of %s, want one", created, id)
		}
		coretest.AssertNoIdentityLeak(t, "GraphQL", data, leaver)
		return got
	}
	check := func(when, id string, want any) {
		t.Helper()
		if got := read(id); got != (names{want, want, want}) {
			t.Errorf("%s: %s is started by %+v, want %v everywhere", when, id, got, want)
		}
		code, body := f.doAs(t, "id-admin", http.MethodGet, "/v1/sandboxes/"+id, "")
		if code != http.StatusOK {
			t.Fatalf("%s: REST = %d %s", when, code, body)
		}
		coretest.AssertNoIdentityLeak(t, when+": REST", json.RawMessage(body), leaver, email)
		listed := mcpDriver{t: t, client: mcpClientAs(t, f.svc, admin)}.call("list_sandboxes", map[string]any{"sandboxGroupId": group})
		if listed.Code != "" {
			t.Fatalf("%s: MCP = %+v", when, listed)
		}
		coretest.AssertNoIdentityLeak(t, when+": MCP", listed, leaver, email)
	}

	check("before", current, email)
	check("before", earlier, former)
	deletion, err := f.st.BeginAccountDeletion(ctx, leaver, email, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = f.st.Pool.Exec(ctx, `DELETE FROM account_deletions WHERE subject = $1`, leaver) })
	check("while the deletion is pending", current, nil)
	if err := f.st.CleanupAccountSubject(ctx, leaver, deletion.DeletedMarker); err != nil {
		t.Fatal(err)
	}
	check("after the deletion", current, nil)
	check("after the deletion", earlier, nil)
}
