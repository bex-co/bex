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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// A sandbox create records Render's CreateSandboxEvent (w2/138) once the
// sandbox exists, naming it by its sbx- id, in the workspace that owns it: one
// allowed sandbox.Create row. A create refused after its authorization
// records none.
func TestSandboxCreateRecordsOneRowNamingTheSandbox(t *testing.T) {
	svc, _ := recordingUpstream(t)
	rows := &executionAuditRows{}
	svc.Audit = rows
	box, err := svc.Create(callerCtx(), CreateRequest{Template: "node"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows.events) != 1 {
		t.Fatalf("a create recorded %+v, want one row", rows.events)
	}
	ev := rows.events[0]
	if ev.Verb != "sandbox.Create" || ev.Outcome != core.AuditAllowed || ev.Resource != core.WorkspaceObject("tea-a") ||
		ev.Target != core.SandboxTarget(box.ID) || ev.Caller != "id-a" {
		t.Fatalf("the create's row = %+v, want an allowed sandbox.Create in tea-a naming %s", ev, box.ID)
	}

	refused := refusingUpstream(t)
	refusedRows := &executionAuditRows{}
	refused.Audit = refusedRows
	if _, err := refused.Create(callerCtx(), CreateRequest{Template: "node", Plan: "2c-2g"}); err == nil {
		t.Fatal("a create on an unknown plan was not refused")
	}
	for _, ev := range refusedRows.events {
		if ev.Outcome == core.AuditAllowed {
			t.Errorf("a refused create recorded an allowed row: %+v", ev)
		}
	}
}
