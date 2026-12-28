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
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/493: a suspended sandbox of a workspace without a tenant key, which no
// sweep can list, still ends at its lifetime deadline. The meter's next poll
// ends its record there, bills its storage up to the deadline and not a second
// past it, and deletes its image.
func TestASandboxOfAWorkspaceWithoutAKeyEndsAtItsDeadline(t *testing.T) {
	ctx := context.Background()
	st := openGroupsPG(t)
	stamp := time.Now().UnixNano()
	tenant, err := st.CreateWorkspace(ctx, fmt.Sprintf("keyless-%d", stamp), store.PlanHobby, fmt.Sprintf("keyless-owner-%d", stamp))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	openSandbox := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, `[]`)
	}))
	t.Cleanup(openSandbox.Close)

	const id = "sbx-keyless"
	suspended := time.Date(2026, 11, 1, 6, 0, 0, 0, time.UTC)
	deadline := suspended.Add(suspendedRetention)
	if err := st.RecordSandbox(ctx, store.SandboxRecord{WorkspaceID: tenant.ID, SandboxID: id, Owner: "usr-1", View: []byte(`{}`), ExpiresAt: &deadline}); err != nil {
		t.Fatal(err)
	}
	if err := st.ObserveSandboxMeter(ctx, store.SandboxMeterObservation{
		WorkspaceID: tenant.ID, SandboxID: id, Phase: "suspended", Tier: "1c-2g", WeightMilli: 1000,
		StorageRef: "os-keyless", Polled: true, UsageBilled: true, ObservedAt: suspended,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSandboxStorageBytes(ctx, tenant.ID, id, suspended, store.BytesPerDecimalGB); err != nil {
		t.Fatal(err)
	}
	registry := newMemoryRegistry(t)
	repo := fmt.Sprintf("snapshots/%s-sandbox/os-keyless-sandbox", tenant.ID)
	registry.add(repo, "snap-gen1")

	var now time.Time
	meter := &Meter{Client: NewClient(openSandbox.URL), Store: st, Reaper: registry.reaper(), Now: func() time.Time { return now }}
	for _, step := range []struct {
		name  string
		now   time.Time
		ended bool
		// kept is how long the image was billed for by then, at 1 GB.
		kept time.Duration
		tags []string
	}{
		{"an hour before the deadline", deadline.Add(-time.Hour), false, suspendedRetention - time.Hour, []string{"snap-gen1"}},
		{"an hour after it", deadline.Add(time.Hour), true, suspendedRetention, nil},
		{"a day after it", deadline.Add(24 * time.Hour), true, suspendedRetention, nil},
	} {
		now = step.now
		meter.poll(ctx)
		r, err := st.GetSandboxRecord(ctx, tenant.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		if ended := r.TerminatedAt != nil; ended != step.ended || ended && !r.TerminatedAt.Equal(deadline) {
			t.Errorf("%s: the record ended at %v, want ended %v, at %s", step.name, r.TerminatedAt, step.ended, deadline)
		}
		var stored int64
		if err := st.Pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity), 0)::bigint FROM usage_hourly WHERE workspace_id = $1 AND service_id = $2 AND kind = $3`,
			tenant.ID, id, store.UsageKindSandboxSnapshotGBSeconds).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		if want := int64(step.kept / time.Second); stored != want {
			t.Errorf("%s: %d GB-seconds of storage metered, want %d", step.name, stored, want)
		}
		if got := registry.tags(repo); !slices.Equal(got, step.tags) {
			t.Errorf("%s: the registry holds %v, want %v", step.name, got, step.tags)
		}
	}
}
