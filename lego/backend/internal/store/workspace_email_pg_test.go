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
	"errors"
	"fmt"
	"maps"
	"testing"
)

// w39/m6: a workspace's email reads back apart from its billing email, a move
// to Hobby keeps it, and deleting an account takes its address off the
// workspaces that outlive it while a shared mailbox stays.
func TestPGWorkspaceEmail(t *testing.T) {
	st := newReplayTestStore(t)
	ctx := context.Background()
	run := uniqueMachineRun()
	leaver, shared := "leaver-"+run+"@example.test", "team-"+run+"@example.test"
	want := map[string]string{}
	var ids []string
	for i, address := range []string{leaver, shared, ""} {
		ws, err := st.CreateWorkspace(ctx, fmt.Sprintf("ws-email-%d-%s", i, run), PlanPro, "ws-email-stayer-"+run)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(ctx, ws.ID) })
		ids = append(ids, ws.ID)
		if address == "" {
			continue
		}
		if err := st.SetWorkspaceEmail(ctx, ws.ID, address); err != nil {
			t.Fatal(err)
		}
		if _, err := st.UpdateTenantPlan(ctx, ws.ID, PlanHobby); err != nil {
			t.Fatal(err)
		}
		if _, billing, err := st.WorkspaceBillingEmail(ctx, ws.ID); err != nil || billing != "" {
			t.Fatalf("billing email = %q, %v; want it untouched", billing, err)
		}
		want[ws.ID] = address
	}
	expect := func(when string) {
		t.Helper()
		if got, err := st.WorkspaceEmails(ctx, ids); err != nil || !maps.Equal(got, want) {
			t.Fatalf("%s = %v, %v; want %v", when, got, err, want)
		}
	}
	expect("stored")
	if _, err := st.BeginAccountDeletion(ctx, "ws-email-leaver-"+run, leaver, nil); err != nil {
		t.Fatal(err)
	}
	delete(want, ids[0])
	expect("after the account's deletion")
	if err := st.SetWorkspaceEmail(ctx, "tea-00000000000000000000000000", shared); !errors.Is(err, ErrNotFound) {
		t.Fatalf("write to a missing workspace = %v, want ErrNotFound", err)
	}
}
