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
	"errors"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// costRoleChecker models one workspace's roles as model.fga does for the
// relations a sandbox's read and cost ask: admin holds every relation,
// developer everything but can_manage, billing can_view and the billing
// relations, contributor can_view and its operating relations, viewer only
// can_view.
type costRoleChecker struct {
	workspace string
	roles     map[string]string
}

func (c costRoleChecker) Check(_ context.Context, subject, relation, object string) (bool, error) {
	if object != core.WorkspaceObject(c.workspace) {
		return false, nil
	}
	switch c.roles[strings.TrimPrefix(subject, "user:")] {
	case "admin":
		return true, nil
	case "developer":
		return relation != core.RelCanManage, nil
	case "billing":
		return slices.Contains([]string{core.RelCanView, core.RelCanViewBilling, core.RelCanManageBilling}, relation), nil
	case "contributor":
		return slices.Contains([]string{core.RelCanView, core.RelCanViewActivity, core.RelCanViewLogs, core.RelCanOperate}, relation), nil
	case "viewer":
		return relation == core.RelCanView, nil
	}
	return false, nil
}

// countingBilledUsage counts the billed-usage reads it serves, failing them
// all when fail is set.
type countingBilledUsage struct {
	store BilledUsageStore
	reads atomic.Int32
	fail  bool
}

func (c *countingBilledUsage) SandboxBilledUsage(ctx context.Context, workspaceID, sandboxID string) (store.SandboxUsage, error) {
	c.reads.Add(1)
	if c.fail {
		return store.SandboxUsage{}, errors.New("usage read failed")
	}
	return c.store.SandboxBilledUsage(ctx, workspaceID, sandboxID)
}

// keyGraphQLCtx is a bex API key's GraphQL request.
func keyGraphQLCtx(clientID string) context.Context {
	return core.WithRequestOrigin(keyIdentityCtx(clientID), core.RequestOrigin{Transport: core.TransportGraphQL})
}

const sandboxCostQuery = `query($id: String!) { sandbox(id: $id) { id status startedAt cost { amountUsd currency } } }`

// w1/m759 DoD 1 and 3: the drawer's read answers what the bill charges a
// sandbox so far, priced from its billed rows, to a caller who can read
// billing (Admin, Developer, Billing; a key whose grant holds Workspaces
// Read), and null to anyone else (Contributor, Viewer, a key with Sandboxes
// view alone, an app an Admin connected over OAuth), with the rest of the read
// intact. A member reads their own
// sandboxes and an Admin everyone's (ownerCheck), so each member reads one
// they started while they could create sandboxes. Lists answer null and read
// no usage, and a failed usage read answers null while the sandbox still
// reads.
func TestSandboxCostIsABillingDetail(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.st.SandboxUsageBilledFrom = pricing.Default.SandboxUsageBilledFrom()
	switchAt := f.st.SandboxUsageBilledFrom
	readers := []string{"dev-1", "billing-1", "contrib-1", "viewer-1", "key-sbx", "key-sbx-ws"}
	roles := map[string]string{"id-a": "admin", "admin-1": "admin"}
	members := fakeWorkspace{"id-b": f.other, "id-a": f.ws, "admin-1": f.ws}
	for _, subject := range readers {
		roles[subject], members[subject] = "developer", f.ws
	}
	f.svc.Base.Workspace = members
	f.svc.Base.Authz = costRoleChecker{workspace: f.ws, roles: roles}
	usage := &countingBilledUsage{store: f.st}
	f.svc.BilledUsage = usage

	g := f.createGroup(t, "cost")
	ctxOf := func(subject string) context.Context {
		if strings.HasPrefix(subject, "key-") {
			return keyGraphQLCtx(subject)
		}
		return dashboardCtx(subject, "")
	}
	own := map[string]string{} // subject → the sandbox it started
	for _, subject := range readers {
		data, code := f.query(t, ctxOf(subject), `mutation($g: String) { createSandbox(sandboxGroupId: $g) { id } }`, map[string]any{"g": g.ID})
		if code != "" {
			t.Fatalf("%s creates a sandbox: %s", subject, code)
		}
		own[subject] = data["createSandbox"].(map[string]any)["id"].(string)
	}
	running := f.createNamed(t, g.ID, "running")
	ended := f.createNamed(t, g.ID, "ended")
	// Each running sandbox: one hour of the weighted meter before the switch
	// ($0.0895), and after it 3,600 CPU-seconds used ($0.084) and 2 GiB for an
	// hour ($0.0266), $0.2001. The ended one ran half of each, $0.10005.
	for _, id := range append(slices.Collect(maps.Values(own)), running, ended) {
		share := int64(2)
		if id == ended {
			share = 1
		}
		for _, r := range []struct {
			kind     string
			at       time.Time
			quantity int64
		}{
			{store.UsageKindSandboxComputeSeconds, switchAt.Add(-time.Hour), share * 1_800_000},
			{store.UsageKindSandboxCPUSeconds, switchAt, share * 1800},
			{store.UsageKindSandboxMemoryGBSeconds, switchAt, share * 3600},
		} {
			if _, err := f.st.Pool.Exec(context.Background(), `
				INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity)
				VALUES ($1, $2, $3, 'starter', 'sandbox', $4, $5)`, f.ws, id, r.kind, r.at, r.quantity); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.terminate(t, ended)
	// The members' roles now, and the keys' grants.
	roles["billing-1"], roles["contrib-1"], roles["viewer-1"] = "billing", "contributor", "viewer"
	f.svc.Base.KeyGrants = coretest.KeyGrants{
		"key-sbx":    core.KeyGrantFromEntries([]string{"sandboxes:read"}),
		"key-sbx-ws": core.KeyGrantFromEntries([]string{"sandboxes:read", "workspaces:read"}),
	}

	read := func(ctx context.Context, id string) map[string]any {
		t.Helper()
		data, code := f.query(t, ctx, sandboxCostQuery, map[string]any{"id": id})
		if code != "" {
			who, _ := core.IdentityFrom(ctx)
			t.Fatalf("sandbox(%s) refused %s with %s", id, who.Subject, code)
		}
		box, _ := data["sandbox"].(map[string]any)
		if box["id"] != id || box["status"] == nil || box["startedAt"] == nil {
			t.Fatalf("sandbox(%s) reads %v, want the sandbox", id, box)
		}
		return box
	}
	costOf := func(box map[string]any) any {
		if cost, ok := box["cost"].(map[string]any); ok {
			if cost["currency"] != "USD" {
				t.Errorf("cost %v, want USD", cost)
			}
			return cost["amountUsd"]
		}
		return box["cost"]
	}

	for _, tc := range []struct {
		who, subject string
		want         map[string]any // sandbox id → amountUsd, or nil
	}{
		{"an Admin", "admin-1", map[string]any{running: "0.2001", ended: "0.10005", own["dev-1"]: "0.2001"}},
		{"a Developer", "dev-1", map[string]any{own["dev-1"]: "0.2001"}},
		{"a Billing member", "billing-1", map[string]any{own["billing-1"]: "0.2001"}},
		{"a Contributor", "contrib-1", map[string]any{own["contrib-1"]: nil}},
		{"a Viewer", "viewer-1", map[string]any{own["viewer-1"]: nil}},
		{"a key with Sandboxes view alone", "key-sbx", map[string]any{own["key-sbx"]: nil}},
		{"a key with Workspaces Read too", "key-sbx-ws", map[string]any{own["key-sbx-ws"]: "0.2001"}},
	} {
		for id, want := range tc.want {
			if got := costOf(read(ctxOf(tc.subject), id)); got != want {
				t.Errorf("%s reads %s's cost %v, want %v", tc.who, id, got, want)
			}
		}
	}

	// An app an Admin connected over OAuth reads no cost, as it reads no
	// usage and as no sandbox read Render's OAuth reaches carries one; the
	// Admin's bex CLI, which the platform registry lists, reads it.
	f.svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	oauth := func(clientID string) context.Context {
		return core.WithRequestOrigin(core.WithIdentity(context.Background(), core.Identity{
			Subject: "admin-1", Method: core.MethodOAuth2, Human: true, ClientID: clientID,
			CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
		}), core.RequestOrigin{Transport: core.TransportGraphQL})
	}
	if got := costOf(read(oauth("claude"), running)); got != nil {
		t.Errorf("an app an Admin connected reads cost %v, want null", got)
	}
	if got := costOf(read(oauth("bex-cli"), running)); got != "0.2001" {
		t.Errorf("an Admin's bex CLI reads cost %v, want 0.2001", got)
	}

	// REST keeps Render's sandbox shape, which has no cost (t006). Field names
	// only: an id begins with its time, and for two minutes ids read dcost….
	costField := regexp.MustCompile(`(?i)"\w*cost\w*":`)
	if code, body := f.do(t, http.MethodGet, "/v1/sandboxes/"+running+"?ownerId="+f.ws, ""); code != http.StatusOK || costField.MatchString(body) {
		t.Errorf("REST get = %d %s, want Render's shape without a cost", code, body)
	}

	// A list answers no cost and reads no usage; neither does a by-id read
	// that does not ask for it.
	usage.reads.Store(0)
	data := f.mustQuery(t, `query($in: SandboxesForGroupFilterInput!) { sandboxesForGroup(input: $in) { sandboxes { id cost { amountUsd } } } }`,
		map[string]any{"in": map[string]any{"sandboxGroupId": g.ID}})
	rows := data["sandboxesForGroup"].(map[string]any)["sandboxes"].([]any)
	if len(rows) != len(readers)+2 {
		t.Fatalf("the group lists %v", rows)
	}
	for _, raw := range rows {
		if row := raw.(map[string]any); row["cost"] != nil {
			t.Errorf("a list row reads a cost: %v", row)
		}
	}
	data = f.mustQuery(t, `query($g: String) { sandboxes(sandboxGroupId: $g) { id cost { amountUsd } } }`, map[string]any{"g": g.ID})
	for _, raw := range data["sandboxes"].([]any) {
		if row := raw.(map[string]any); row["cost"] != nil {
			t.Errorf("the sandboxes list reads a cost: %v", row)
		}
	}
	f.mustQuery(t, `query($id: String!) { sandbox(id: $id) { id startedAt } }`, map[string]any{"id": running})
	if n := usage.reads.Load(); n != 0 {
		t.Errorf("reads that do not ask for a cost read usage %d times", n)
	}
	f.mustQuery(t, sandboxCostQuery, map[string]any{"id": running})
	if n := usage.reads.Load(); n != 1 {
		t.Errorf("the drawer's read read usage %d times, want once", n)
	}

	// A failed usage read answers null, and the sandbox still reads.
	usage.fail = true
	if got := costOf(read(dashboardCtx("admin-1", ""), running)); got != nil {
		t.Errorf("a failed usage read answers cost %v, want null", got)
	}
}

// staleBillingChecker models OpenFGA's PositiveTTL cache window after a member
// is demoted from Developer/Billing to Viewer/Contributor or removed: cached
// Check still returns true for RelCanViewBilling, while uncached CheckFresh
// returns the live post-demotion answer (or an outage error).
type staleBillingChecker struct {
	workspace   string
	freshAllow  bool
	freshErr    error
	freshChecks atomic.Int32
}

func (c *staleBillingChecker) Check(_ context.Context, _, relation, object string) (bool, error) {
	if object != core.WorkspaceObject(c.workspace) {
		return false, nil
	}
	return relation == core.RelCanView || relation == core.RelCanCreate || relation == core.RelCanViewBilling, nil
}

func (c *staleBillingChecker) CheckFresh(_ context.Context, _, relation, object string) (bool, error) {
	if object != core.WorkspaceObject(c.workspace) {
		return false, nil
	}
	if relation == core.RelCanViewBilling {
		c.freshChecks.Add(1)
		if c.freshErr != nil {
			return false, c.freshErr
		}
		return c.freshAllow, nil
	}
	return relation == core.RelCanView || relation == core.RelCanCreate, nil
}

// w33/m1061 (t003): sandbox.Service.costFor verifies RelCanViewBilling
// uncached so demoting or removing a workspace member immediately hides billed
// USD cost on GraphQL Query.sandbox without waiting for OpenFGA cache expiry
// and without emitting spurious denial audit rows.
func TestSandboxCostUsesUncachedBillingAuthorization(t *testing.T) {
	f := newGroupPagesFixture(t)
	f.st.SandboxUsageBilledFrom = pricing.Default.SandboxUsageBilledFrom()
	switchAt := f.st.SandboxUsageBilledFrom

	checker := &staleBillingChecker{workspace: f.ws, freshAllow: true}
	audit := &executionAuditRows{}
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "member-1": f.ws}
	f.svc.Base.Authz = checker
	f.svc.Base.Audit = audit
	usage := &countingBilledUsage{store: f.st}
	f.svc.BilledUsage = usage

	g := f.createGroup(t, "fresh-cost")
	data, code := f.query(t, dashboardCtx("member-1", ""), `mutation($g: String) { createSandbox(sandboxGroupId: $g) { id } }`, map[string]any{"g": g.ID})
	if code != "" {
		t.Fatalf("createSandbox: %s", code)
	}
	sbID := data["createSandbox"].(map[string]any)["id"].(string)
	if _, err := f.st.Pool.Exec(context.Background(), `
		INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, resource_kind, window_start, quantity)
		VALUES ($1, $2, $3, 'starter', 'sandbox', $4, 3600)`,
		f.ws, sbID, store.UsageKindSandboxCPUSeconds, switchAt); err != nil {
		t.Fatal(err)
	}

	// 1. Before demotion (freshAllow=true): returns exact billed USD cost via CheckFresh.
	usage.reads.Store(0)
	checker.freshChecks.Store(0)
	data, code = f.query(t, dashboardCtx("member-1", ""), sandboxCostQuery, map[string]any{"id": sbID})
	if code != "" {
		t.Fatalf("pre-demotion sandbox read: %s", code)
	}
	box := data["sandbox"].(map[string]any)
	cost, ok := box["cost"].(map[string]any)
	if !ok || cost["amountUsd"] != "0.084" || cost["currency"] != "USD" {
		t.Fatalf("pre-demotion cost = %v, want 0.084 USD", box["cost"])
	}
	if checker.freshChecks.Load() != 1 || usage.reads.Load() != 1 {
		t.Fatalf("pre-demotion freshChecks=%d usageReads=%d, want 1 and 1", checker.freshChecks.Load(), usage.reads.Load())
	}

	// 2. Member is demoted to Viewer/Contributor: cached Check still returns
	// true for RelCanViewBilling, but CheckFresh returns false -> immediate
	// cost: null, zero billed-usage reads, zero denial audit rows.
	checker.freshAllow = false
	usage.reads.Store(0)
	audit.mu.Lock()
	audit.events = nil
	audit.mu.Unlock()

	data, code = f.query(t, dashboardCtx("member-1", ""), sandboxCostQuery, map[string]any{"id": sbID})
	if code != "" {
		t.Fatalf("post-demotion sandbox read must succeed with cost: null, got %s", code)
	}
	box = data["sandbox"].(map[string]any)
	if box["cost"] != nil {
		t.Fatalf("post-demotion cost = %v, want null (stale positive cache must be bypassed)", box["cost"])
	}
	if usage.reads.Load() != 0 {
		t.Fatalf("post-demotion read queried BilledUsage %d times, want 0", usage.reads.Load())
	}
	audit.mu.Lock()
	if len(audit.events) != 0 {
		t.Fatalf("post-demotion cost hiding emitted %d audit events, want 0: %+v", len(audit.events), audit.events)
	}
	audit.mu.Unlock()

	// 3. OpenFGA outage on CheckFresh fails closed to cost: null with zero usage reads.
	checker.freshErr = errors.New("openfga down")
	data, code = f.query(t, dashboardCtx("member-1", ""), sandboxCostQuery, map[string]any{"id": sbID})
	if code != "" {
		t.Fatalf("authz-unavailable sandbox read must succeed with cost: null, got %s", code)
	}
	if box := data["sandbox"].(map[string]any); box["cost"] != nil {
		t.Fatalf("authz-unavailable cost = %v, want null", box["cost"])
	}
	if usage.reads.Load() != 0 {
		t.Fatalf("authz-unavailable read queried BilledUsage %d times, want 0", usage.reads.Load())
	}

	// 4. Delegated OAuth token missing RelCanViewBilling capability (bex.read)
	// fails closed to cost: null even when OpenFGA allows fresh.
	checker.freshErr = nil
	checker.freshAllow = true
	writeOnlyCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject: "member-1", Method: core.MethodOAuth2, ClientID: "dcr-client", Human: true,
		CanonicalScopes: core.ScopeWrite,
	})
	if got := f.svc.costFor(writeOnlyCtx, f.ws, sbID); got != nil {
		t.Fatalf("costFor with bex.write-only OAuth token = %q, want nil", *got)
	}
	if usage.reads.Load() != 0 {
		t.Fatalf("write-only OAuth costFor queried BilledUsage %d times, want 0", usage.reads.Load())
	}
}
