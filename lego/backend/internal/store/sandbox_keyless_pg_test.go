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

package store

import (
	"context"
	"testing"
	"time"
)

// w6/493: a sandbox past its lifetime deadline in a workspace without a tenant
// key ends at that deadline, whatever its meter last saw. One the deadline does
// not end, and every sandbox of a workspace that has its key, is left to the
// sweeps that list OpenSandbox.
func TestEndKeylessSandboxesPG(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	keyless, keyed := lifecycleTenant(t, st, "sandbox-keyless").ID, lifecycleTenant(t, st, "sandbox-keyed").ID
	if _, err := st.SandboxKeyForWorkspace(ctx, keyed); err != nil {
		t.Fatal(err)
	}
	// Whole seconds, as the storage meter keeps them.
	deadline := time.Now().UTC().Add(-6 * time.Hour).Truncate(time.Second)
	now, later := deadline.Add(time.Hour), deadline.Add(48*time.Hour)

	sandboxes := []struct {
		id, ws, phase string
		sampled       time.Time
		expires       *time.Time
		creating      bool
		ends          bool
	}{
		{id: "sbx-suspended", ws: keyless, phase: "suspended", sampled: deadline.Add(-10 * 24 * time.Hour), expires: &deadline, ends: true},
		{id: "sbx-running", ws: keyless, phase: "running", sampled: deadline.Add(-10 * time.Minute), expires: &deadline, ends: true},
		// OpenSandbox may still list a sandbox a moment past its deadline.
		{id: "sbx-sampled-late", ws: keyless, phase: "suspended", sampled: deadline.Add(5 * time.Second), expires: &deadline, ends: true},
		{id: "sbx-before-deadline", ws: keyless, phase: "suspended", sampled: deadline, expires: &later},
		{id: "sbx-no-deadline", ws: keyless, phase: "running", sampled: deadline},
		{id: "sbx-creating", ws: keyless, phase: "running", sampled: deadline, expires: &deadline, creating: true},
		{id: "sbx-keyed", ws: keyed, phase: "suspended", sampled: deadline.Add(-time.Hour), expires: &deadline},
	}
	for _, sb := range sandboxes {
		r := SandboxRecord{WorkspaceID: sb.ws, SandboxID: sb.id, Owner: "usr-1", View: []byte(`{}`), ExpiresAt: sb.expires}
		if sb.creating {
			r.CreatingUntil = &later
		}
		if err := st.RecordSandbox(ctx, r); err != nil {
			t.Fatal(err)
		}
		samples := []time.Time{sb.sampled}
		if sb.phase == "suspended" {
			samples = []time.Time{deadline.Add(-20 * 24 * time.Hour), sb.sampled}
		}
		for _, at := range samples {
			if err := st.ObserveSandboxMeter(ctx, SandboxMeterObservation{
				WorkspaceID: sb.ws, SandboxID: sb.id, Phase: sb.phase, Tier: "1c-2g", WeightMilli: 1000, MemoryMiB: 2048,
				StorageRef: "os-" + sb.id, Polled: true, UsageBilled: true, ObservedAt: at,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, pass := range []struct {
		at   time.Time
		want int
	}{{deadline.Add(-time.Second), 0}, {now, 3}, {now, 0}} {
		if n, err := st.EndKeylessSandboxes(ctx, pass.at); err != nil || n != pass.want {
			t.Fatalf("at %s: ended %d (err %v), want %d", pass.at, n, err, pass.want)
		}
	}

	for _, sb := range sandboxes {
		r, err := st.GetSandboxRecord(ctx, sb.ws, sb.id)
		if err != nil {
			t.Fatalf("%s: %v", sb.id, err)
		}
		var phase string
		if err := st.Pool.QueryRow(ctx, `SELECT phase FROM sandbox_meter_states WHERE workspace_id = $1 AND sandbox_id = $2`, sb.ws, sb.id).Scan(&phase); err != nil {
			t.Fatal(err)
		}
		if !sb.ends {
			if r.TerminatedAt != nil || phase != sb.phase {
				t.Errorf("%s ended at %v with its meter %s, want it left alone", sb.id, r.TerminatedAt, phase)
			}
			continue
		}
		if r.TerminatedAt == nil || !r.TerminatedAt.Equal(deadline) || phase != "terminated" {
			t.Errorf("%s ended at %v with its meter %s, want terminated at its deadline %s", sb.id, r.TerminatedAt, phase, deadline)
		}
		if sb.phase != "suspended" {
			continue
		}
		o, err := scanStorageObject(st.Pool.QueryRow(ctx, storageSelect(`workspace_id = $1 AND object_id = $2`), sb.ws, sb.id))
		if err != nil || o.EndedAt == nil || !o.EndedAt.Equal(deadline) || !o.ReapPending {
			t.Errorf("%s's image = %+v (err %v), want it ended at %s and queued for the reaper", sb.id, o, err, deadline)
		}
	}
	// Ten minutes of 2 GiB, from the last sample to the deadline.
	var memory int64
	if err := st.Pool.QueryRow(ctx, `SELECT COALESCE(sum(quantity), 0)::bigint FROM usage_hourly WHERE workspace_id = $1 AND service_id = 'sbx-running' AND kind = $2`,
		keyless, UsageKindSandboxMemoryGBSeconds).Scan(&memory); err != nil || memory != 2*600 {
		t.Errorf("the running sandbox's memory = %d GB-seconds (err %v), want %d, none after its deadline", memory, err, 2*600)
	}
}
