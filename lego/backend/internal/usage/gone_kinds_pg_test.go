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

package usage

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestGoneSnapshotsAndSessionsReadAsDeletedPG is w34-routine/606: a usage line
// of a sandbox snapshot or an agent session that no longer exists says so on
// every surface, as a service's does, so get_usage sums up the free ones.
func TestGoneSnapshotsAndSessionsReadAsDeletedPG(t *testing.T) {
	st, _, ctx := newCronMinimumStore(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now().UTC()
	tenant, err := st.CreateTenant(ctx, "gone-kinds", store.PlanPro)
	must(err)
	kept, err := st.EnsureDefaultSandboxGroup(ctx, tenant.ID, 10)
	must(err)
	doomed, err := st.CreateSandboxGroup(ctx, tenant.ID, "doomed", kept.Region, "", 10, 10)
	must(err)

	snapshot := func(groupID string, ttlSeconds int64, at time.Time) string {
		t.Helper()
		snap, err := st.CreateSandboxSnapshot(ctx, store.NewSandboxSnapshot{
			WorkspaceID: tenant.ID, SandboxGroupID: groupID, SourceSandboxID: "sbx-1", SourceRef: "os-1",
			Kind: store.SandboxSnapshotFilesystem, Plan: "2c-4g", NetworkPolicy: []byte(`{}`), TTLSeconds: ttlSeconds,
		}, store.SandboxSnapshotLimits{}, at)
		must(err)
		if ok, err := st.MarkSandboxSnapshotAvailable(ctx, snap.ID, "sha256:0", 1, at); err != nil || !ok {
			t.Fatalf("settle %s: %v %v", snap.ID, ok, err)
		}
		return snap.ID
	}
	session := func() string {
		t.Helper()
		s, err := st.CreateAgentSession(ctx, store.AgentSession{WorkspaceID: tenant.ID, InitialPrompt: "x"})
		must(err)
		return s.ID
	}
	liveSnapshot, unexpired := snapshot(kept.ID, 0, now), snapshot(kept.ID, 3600, now)
	deletedSnapshot, expired := snapshot(kept.ID, 0, now), snapshot(kept.ID, 3600, now.Add(-2*time.Hour))
	groupless := snapshot(doomed.ID, 0, now)
	liveSession, archived, deletedFree, deletedPaid := session(), session(), session(), session()

	want, name := map[string]bool{}, map[string]string{} // by id: is it deleted, and what a failure calls it
	meter := func(id, label string, deleted bool, resourceKind, kind string, quantity int64) {
		t.Helper()
		want[id], name[id] = deleted, label
		must(st.UpsertUsageHourly(ctx, store.HourlyRow{
			WorkspaceID: tenant.ID, ServiceID: id, ResourceKind: resourceKind, Kind: kind, WindowStart: now.Truncate(time.Hour), Quantity: quantity,
		}))
	}
	for _, s := range []struct {
		id, label string
		deleted   bool
	}{
		{liveSnapshot, "live snapshot", false}, {unexpired, "unexpired snapshot", false},
		{deletedSnapshot, "deleted snapshot", true}, {expired, "expired snapshot", true}, {groupless, "snapshot of a deleted group", true},
	} {
		meter(s.id, s.label, s.deleted, store.ResourceKindSandbox, store.UsageKindSandboxSnapshotGBSeconds, 1)
	}
	meter(liveSession, "live session", false, store.ResourceKindAgentSession, store.UsageKindAgentModelInputTokens, 9)
	meter(archived, "archived session", false, store.ResourceKindAgentSession, store.UsageKindAgentModelInputTokens, 9)
	meter(deletedFree, "deleted free session", true, store.ResourceKindAgentSession, store.UsageKindAgentModelInputTokens, 9)
	meter(deletedPaid, "deleted paid session", true, store.ResourceKindAgentSession, store.UsageKindAgentModelCostMicroUSD, 2_000_000)

	svc := &Service{Base: &core.Base{Clock: clockAt(now), Workspace: staticTenant{tenant.ID}}, Store: st}
	before, _ := callGetUsage(t, svc, nil)
	if before.OmittedDeletedResources == nil || before.OmittedDeletedResources.Count != 1 {
		t.Fatalf("before any delete, omitted = %+v, want the expired snapshot alone", before.OmittedDeletedResources)
	}

	if _, did, err := st.DeleteSandboxSnapshot(ctx, tenant.ID, kept.ID, deletedSnapshot, now); err != nil || did != store.SandboxSnapshotDeleted {
		t.Fatalf("delete snapshot = %v, %v", did, err)
	}
	_, err = st.MarkSandboxGroupDeleting(ctx, tenant.ID, doomed.ID)
	must(err)
	must(st.DeleteSandboxGroup(ctx, tenant.ID, doomed.ID))
	_, err = st.SetAgentSessionArchived(ctx, archived, true)
	must(err)
	must(st.DeleteAgentSession(ctx, deletedFree))
	must(st.DeleteAgentSession(ctx, deletedPaid))

	check := func(surface string, got, want map[string]bool) {
		t.Helper()
		for id := range want {
			if deleted, listed := got[id]; !listed || deleted != want[id] {
				t.Errorf("%s: %s listed=%v deleted=%v, want deleted=%v", surface, name[id], listed, deleted, want[id])
			}
		}
		for id := range got {
			if _, ok := want[id]; !ok {
				t.Errorf("%s lists %s, want it left out", surface, name[id])
			}
		}
	}

	// Both reads answer for one workspace alone.
	other, err := st.CreateTenant(ctx, "gone-kinds-other", store.PlanPro)
	must(err)
	snapshots, err := st.LiveSandboxSnapshotIDs(ctx, other.ID, []string{liveSnapshot}, now)
	must(err)
	sessions, err := st.ExistingAgentSessionIDs(ctx, other.ID, []string{liveSession})
	must(err)
	if len(snapshots)+len(sessions) != 0 {
		t.Errorf("another workspace reads %v and %v", snapshots, sessions)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/usage", nil).WithContext(withIdentity(ctx)))
	var rest usageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("REST = %d %s (%v)", rec.Code, rec.Body, err)
	}
	deletedOf := func(resp usageResponse) map[string]bool {
		out := map[string]bool{}
		for _, s := range resp.Services {
			out[s.ServiceID] = s.Deleted
		}
		return out
	}
	check("REST", deletedOf(rest), want)

	schema, err := buildTestSchema(svc)
	must(err)
	res := graphql.Do(graphql.Params{Schema: schema, Context: withIdentity(ctx),
		RequestString: `{ usage { services { serviceId deleted } estimatedCost { resources { serviceId deleted } } } }`})
	if len(res.Errors) > 0 {
		t.Fatal(res.Errors)
	}
	usage := res.Data.(map[string]any)["usage"].(map[string]any)
	listed := func(rows any) map[string]bool {
		out := map[string]bool{}
		for _, raw := range rows.([]any) {
			row := raw.(map[string]any)
			out[row["serviceId"].(string)] = row["deleted"].(bool)
		}
		return out
	}
	check("GraphQL services", listed(usage["services"]), want)
	// The Billing page's rows.
	if costs := listed(usage["estimatedCost"].(map[string]any)["resources"]); !costs[deletedPaid] {
		t.Errorf("GraphQL estimate = %v, want the deleted paid session marked", costs)
	}

	full, _ := callGetUsage(t, svc, map[string]any{"includeZeroCostDeleted": true})
	check("get_usage includeZeroCostDeleted", deletedOf(full.usageResponse), want)
	short, _ := callGetUsage(t, svc, nil)
	kinds := maps.Clone(want)
	maps.DeleteFunc(kinds, func(id string, deleted bool) bool { return deleted && id != deletedPaid })
	check("get_usage", deletedOf(short.usageResponse), kinds)
	if o := short.OmittedDeletedResources; o == nil || o.Count != 4 {
		t.Errorf("omitted = %+v, want the 4 free deleted ones", o)
	}
	if !maps.Equal(rowTotals(short), rowTotals(before)) || short.EstimatedCost.TotalUSD != before.EstimatedCost.TotalUSD || short.EstimatedCost.TotalUSD != "2.00" {
		t.Errorf("deletes changed the totals: rows %v, $%s; before %v, $%s", rowTotals(short), short.EstimatedCost.TotalUSD, rowTotals(before), before.EstimatedCost.TotalUSD)
	}
}
