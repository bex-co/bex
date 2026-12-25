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

package workspaces

import (
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// orgRows is the sink's rows in the org's own log.
func (s *orgAuditSink) orgRows(orgID string) []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range s.events {
		if ev.Resource == core.OrganizationObject(orgID) {
			out = append(out, ev)
		}
	}
	return out
}

// An upgrade to Scale records Render's CreateOrganizationEvent in the new
// org's log, by the caller and naming the org; a downgrade refused by its
// preconditions records nothing there; the downgrade that ends the org records
// DeleteOrganizationEvent in the same log (w2/138). Neither enters the
// workspace's own log.
func TestOrganizationStartAndEndAreRecordedInItsLog(t *testing.T) {
	st := &fakeOrgPlanStore{downgradeOrgFakeStore: newDowngradeOrgFakeStore()}
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	sink := &orgAuditSink{}
	svc.Audit = sink
	w, err := svc.Create(ctxAs("alice"), "acme", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangePlan(ctxAs("alice"), w.ID, store.PlanScale); err != nil {
		t.Fatalf("upgrade to Scale: %v", err)
	}
	const orgID = "org-test1"
	rows := sink.orgRows(orgID)
	if len(rows) != 1 || rows[0].Verb != core.AuditVerbOrgCreated || rows[0].Outcome != core.AuditAllowed ||
		rows[0].Caller != "alice" || rows[0].TargetName != "acme" {
		t.Fatalf("the upgrade's org rows = %+v, want one %s by alice naming acme", rows, core.AuditVerbOrgCreated)
	}

	st.members[w.ID] = append(st.members[w.ID], store.TenantMember{TenantID: w.ID, Subject: "vera", Role: "viewer"})
	if _, err := svc.ChangePlan(ctxAs("alice"), w.ID, store.PlanPro); err == nil {
		t.Fatal("a downgrade with a Viewer left was not refused")
	}
	if rows := sink.orgRows(orgID); len(rows) != 1 {
		t.Fatalf("a refused downgrade recorded %+v", rows[1:])
	}
	st.members[w.ID] = st.members[w.ID][:len(st.members[w.ID])-1]
	if _, err := svc.ChangePlan(ctxAs("alice"), w.ID, store.PlanPro); err != nil {
		t.Fatalf("downgrade to Pro: %v", err)
	}
	rows = sink.orgRows(orgID)
	if len(rows) != 2 || rows[1].Verb != core.AuditVerbOrgDeleted || rows[1].Caller != "alice" || rows[1].TargetName != "acme" {
		t.Fatalf("the downgrade's org rows = %+v, want %s by alice naming acme", rows, core.AuditVerbOrgDeleted)
	}
	for _, ev := range sink.events {
		if (ev.Verb == core.AuditVerbOrgCreated || ev.Verb == core.AuditVerbOrgDeleted) && ev.Resource != core.OrganizationObject(orgID) {
			t.Errorf("%s was recorded outside the org's log: %+v", ev.Verb, ev)
		}
	}
}
