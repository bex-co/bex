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
	"fmt"
	"testing"
	"time"
)

// TestPGLogStreamSettingsRoundTrip covers the log stream settings rows
// (w6/m1002): the default and an override upsert in place, list apart, delete
// by key, and go with the workspace.
func TestPGLogStreamSettingsRoundTrip(t *testing.T) {
	ctx := context.Background()
	st, pool := webhookPGStore(t, ctx)
	defer pool.Close()

	stamp := fmt.Sprintf("%d", time.Now().UnixNano())
	tenant, err := st.CreateWorkspace(ctx, "logstream-"+stamp, PlanHobby, "alice-"+stamp)
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })

	if _, ok, err := st.GetLogStreamSetting(ctx, tenant.ID, ""); err != nil || ok {
		t.Fatalf("an unset default = (%v, %v)", ok, err)
	}
	def := LogStreamSetting{WorkspaceID: tenant.ID, Setting: "send", Endpoint: "logs.example.com:6514", HasToken: true}
	if _, err := st.PutLogStreamSetting(ctx, def); err != nil {
		t.Fatal(err)
	}
	def.Setting, def.HasToken = "drop", false
	if _, err := st.PutLogStreamSetting(ctx, def); err != nil {
		t.Fatal(err)
	}
	override := LogStreamSetting{WorkspaceID: tenant.ID, ResourceID: "srv-x", Setting: "drop"}
	if _, err := st.PutLogStreamSetting(ctx, override); err != nil {
		t.Fatal(err)
	}
	got, ok, err := st.GetLogStreamSetting(ctx, tenant.ID, "")
	if err != nil || !ok || got != def {
		t.Fatalf("default = %+v (%v, %v), want %+v", got, ok, err, def)
	}
	rows, err := st.ListLogStreamSettings(ctx, tenant.ID)
	if err != nil || len(rows) != 2 || rows[0].ResourceID != "" || rows[1].ResourceID != "srv-x" {
		t.Fatalf("list = %+v (%v)", rows, err)
	}
	if existed, err := st.DeleteLogStreamSetting(ctx, tenant.ID, "srv-x"); err != nil || !existed {
		t.Fatalf("delete = (%v, %v)", existed, err)
	}
	if existed, err := st.DeleteLogStreamSetting(ctx, tenant.ID, "srv-x"); err != nil || existed {
		t.Fatalf("a second delete = (%v, %v)", existed, err)
	}
	if _, err := st.PutLogStreamSetting(ctx, LogStreamSetting{WorkspaceID: tenant.ID, Setting: "later"}); err == nil {
		t.Fatal("an unknown setting was stored")
	}
	if err := st.DeleteTenant(ctx, tenant.ID); err != nil {
		t.Fatal(err)
	}
	if rows, err := st.ListLogStreamSettings(ctx, tenant.ID); err != nil || len(rows) != 0 {
		t.Fatalf("settings outlived the workspace: %+v (%v)", rows, err)
	}
}
