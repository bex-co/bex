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
)

// A deleted account's data-use acknowledgements name its deletion marker, and
// another admin's stay as they were (w9/m1018).
func TestAccountCleanupAnonymizesDataUseAcknowledgementsPG(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	run := uniqueMachineRun()
	subject, other := "ack-departing-"+run, "ack-remaining-"+run
	tenant, err := st.CreateWorkspace(ctx, "ack-account-"+run, PlanPro, other)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = st.Pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenant.ID)
		_, _ = st.Pool.Exec(ctx, `DELETE FROM account_deletions WHERE subject=$1`, subject)
	})
	if err := st.AddMember(ctx, subject, tenant.ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertAgentEnvironment(ctx, tenant.ID, AgentEnvironmentPatch{AcknowledgeDataUse: []string{"codex"}, AcknowledgedBy: subject}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertAgentEnvironment(ctx, tenant.ID, AgentEnvironmentPatch{AcknowledgeDataUse: []string{"claude-code"}, AcknowledgedBy: other}); err != nil {
		t.Fatal(err)
	}
	deletion, err := st.BeginAccountDeletion(ctx, subject, "ack-"+run+"@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.RemoveAccountMember(ctx, tenant.ID, subject); err != nil {
		t.Fatal(err)
	}
	for range 2 { // a retried cleanup changes nothing
		if err := st.CleanupAccountSubject(ctx, subject, deletion.DeletedMarker); err != nil {
			t.Fatalf("cleanup: %v", err)
		}
	}
	row, err := st.GetAgentEnvironment(ctx, tenant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := row.DataUseAcks["codex"].By; got != deletion.DeletedMarker {
		t.Errorf("departed admin's acknowledgement names %q, want the marker %q", got, deletion.DeletedMarker)
	}
	if row.DataUseAcks["codex"].At.IsZero() {
		t.Error("the acknowledgement lost its time")
	}
	if got := row.DataUseAcks["claude-code"].By; got != other {
		t.Errorf("another admin's acknowledgement names %q, want %q", got, other)
	}
	for agent, ack := range row.DataUseAcks {
		if ack.By == subject {
			t.Errorf("acknowledgement of %s still names the deleted subject", agent)
		}
	}
}
