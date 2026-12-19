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

package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// members_owner_e2e_test.go is the row↔tuple half of the membership-invariant
// matrix (w5/m101, amended by w5/m372 and w10/m1106), against REAL
// infrastructure — live Postgres AND live OpenFGA, enforced — driving the REAL
// REST router: the self refusals, an Admin's own step down, and the creator's
// demotion and removal must leave the row, its authorization tuple and the
// onboarding binding agreeing. A write that revoked
// the tuple but kept the row (or the reverse) is the half-state the ordering
// exists to prevent, and only a real checker can show it.
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	BEX_TEST_OPENFGA_URL=http://127.0.0.1:58085 \
//	  go test ./internal/api -run TestMembershipInvariantsE2E -v
//
// The OpenFGA at that URL must have a store named "bex" carrying
// deploy/gitops/authz/model.json (scripts/ops/authz-model.sh). Additive like its
// siblings: every subject and workspace name is unique to the run.
func TestMembershipInvariantsE2E(t *testing.T) {
	dbURI := os.Getenv("BEX_TEST_DB_URI")
	fgaURL := os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)

	run := uniqueRunSuffix()
	owner, admin2, teammate := "owner-"+run, "admin2-"+run, "dev-"+run

	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)

	// A personal workspace, so the owner binding is real (only onboarding's
	// CreateTenantWithMember sets owner_identity_id).
	tenant, err := st.CreateTenantWithMember(ctx, owner, store.PlanPro)
	if err != nil {
		t.Fatalf("mint personal workspace: %v", err)
	}
	if err := roles.GrantWorkspaceRole(ctx, tenant.ID, "user:"+owner, "admin"); err != nil {
		t.Fatalf("grant owner admin: %v", err)
	}
	for _, m := range []struct{ subject, role string }{{admin2, "admin"}, {teammate, "developer"}} {
		if err := st.AddMember(ctx, m.subject, tenant.ID, m.role); err != nil {
			t.Fatalf("add %s: %v", m.subject, err)
		}
		if err := roles.GrantWorkspaceRole(ctx, tenant.ID, "user:"+m.subject, m.role); err != nil {
			t.Fatalf("grant %s %s: %v", m.subject, m.role, err)
		}
	}

	base := &core.Base{
		Client: fakeClient(), Namespace: "default",
		Authz:     checker,
		Workspace: tenancy.NewTenantService(st, roles),
	}
	srv := NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st,
		MembersGranter: roles, MembersRevoker: roles,
	})
	mux := srv.restHandler()

	// hasTuple asks the REAL checker whether the subject still holds the role.
	hasTuple := func(t *testing.T, subject, relation string) bool {
		t.Helper()
		ok, err := checker.Check(ctx, "user:"+subject, relation, "workspace:"+tenant.ID)
		if err != nil {
			t.Fatalf("check %s %s: %v", subject, relation, err)
		}
		return ok
	}
	isMember := func(t *testing.T, subject string) bool {
		t.Helper()
		_, err := st.GetTenantMember(ctx, tenant.ID, subject)
		return err == nil
	}
	codeOf := func(t *testing.T, rec *httptest.ResponseRecorder) string {
		t.Helper()
		var body struct{ Code string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
		return body.Code
	}

	membersPath := "/v1/workspaces/" + tenant.ID + "/members/"

	binding := func(t *testing.T) string {
		t.Helper()
		b, err := st.TenantOwnerSubject(ctx, tenant.ID)
		if err != nil {
			t.Fatalf("owner binding: %v", err)
		}
		return b
	}

	// 1. admin2 tries to remove themselves — refused, unchanged.
	rec := e2eCall(mux, ctx, admin2, "DELETE", membersPath+admin2, "")
	if rec.Code != http.StatusConflict || codeOf(t, rec) != members.ErrorCannotRemoveSelf {
		t.Fatalf("self removal: %d %s", rec.Code, rec.Body)
	}
	if !isMember(t, admin2) || !hasTuple(t, admin2, "admin") {
		t.Errorf("caller half-removed: row=%v tuple=%v", isMember(t, admin2), hasTuple(t, admin2, "admin"))
	}

	// 2. admin2 names their own current role — the no-op it is for anyone
	//    (an Admin's own role change is allowed since w10/m1106; steps 7-9).
	rec = e2eCall(mux, ctx, admin2, "PATCH", membersPath+admin2, `{"role":"ADMIN"}`)
	if rec.Code != http.StatusOK || !hasTuple(t, admin2, "admin") {
		t.Fatalf("self no-op role change: %d %s", rec.Code, rec.Body)
	}

	// 2b. Same-role no-op PATCH on the still-bound workspace creator returns
	//     isOwner=true, matching GET /members (w33/030).
	rec = e2eCall(mux, ctx, admin2, "PATCH", membersPath+owner, `{"role":"ADMIN"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator noop role change: %d %s", rec.Code, rec.Body)
	}
	var noopView members.MemberView
	if err := json.Unmarshal(rec.Body.Bytes(), &noopView); err != nil || !noopView.IsOwner || noopView.Role != "ADMIN" {
		t.Fatalf("creator noop PATCH = %+v (%v), want isOwner=true ADMIN", noopView, err)
	}

	// 3. admin2 demotes the workspace's creator — allowed, as on Render
	//    (w5/m372): the creator is an ordinary Admin. The role moves in the row
	//    and OpenFGA, and the onboarding binding ends, so a session cannot
	//    restore the admin tuple.
	rec = e2eCall(mux, ctx, admin2, "PATCH", membersPath+owner, `{"role":"DEVELOPER"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator demotion: %d %s", rec.Code, rec.Body)
	}
	var demotedView members.MemberView
	if err := json.Unmarshal(rec.Body.Bytes(), &demotedView); err != nil || demotedView.IsOwner || demotedView.Role != "DEVELOPER" {
		t.Fatalf("creator demotion PATCH = %+v (%v), want isOwner=false DEVELOPER", demotedView, err)
	}
	if hasTuple(t, owner, "admin") || !hasTuple(t, owner, "developer") {
		t.Errorf("creator's tuples after demotion: admin=%v developer=%v", hasTuple(t, owner, "admin"), hasTuple(t, owner, "developer"))
	}
	if b := binding(t); b != "" {
		t.Errorf("owner binding = %q after demoting the creator, want none", b)
	}

	// 4. Removing an ordinary teammate drops BOTH the row and the tuple.
	rec = e2eCall(mux, ctx, admin2, "DELETE", membersPath+teammate, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove teammate: %d %s", rec.Code, rec.Body)
	}
	if isMember(t, teammate) || hasTuple(t, teammate, "developer") {
		t.Errorf("teammate half-removed: row=%v tuple=%v", isMember(t, teammate), hasTuple(t, teammate, "developer"))
	}

	// 5. admin2 promotes the creator back to Admin: the role returns, the
	//    binding does not (it ended with the demotion).
	rec = e2eCall(mux, ctx, admin2, "PATCH", membersPath+owner, `{"role":"ADMIN"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("creator re-promotion: %d %s", rec.Code, rec.Body)
	}
	var repromotedView members.MemberView
	if err := json.Unmarshal(rec.Body.Bytes(), &repromotedView); err != nil || repromotedView.IsOwner || repromotedView.Role != "ADMIN" {
		t.Fatalf("creator re-promotion PATCH = %+v (%v), want isOwner=false ADMIN", repromotedView, err)
	}
	if !hasTuple(t, owner, "admin") || hasTuple(t, owner, "developer") {
		t.Errorf("creator's tuples after re-promotion: admin=%v developer=%v", hasTuple(t, owner, "admin"), hasTuple(t, owner, "developer"))
	}
	if b := binding(t); b != "" {
		t.Errorf("owner binding = %q after re-promotion, want it still ended", b)
	}

	// 6. admin2 removes the creator while still bound — Render's DELETE answers
	//    204 (w5/m372): row, tuple and binding end together. The binding is
	//    restored first, as for a creator who was never demoted.
	if _, err := pool.Exec(ctx, `UPDATE tenants SET owner_identity_id = $2 WHERE id = $1`, tenant.ID, owner); err != nil {
		t.Fatalf("restore the creator's binding: %v", err)
	}
	rec = e2eCall(mux, ctx, admin2, "DELETE", membersPath+owner, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove creator: %d %s", rec.Code, rec.Body)
	}
	if isMember(t, owner) || hasTuple(t, owner, "admin") {
		t.Errorf("creator half-removed: row=%v admin tuple=%v", isMember(t, owner), hasTuple(t, owner, "admin"))
	}
	if b := binding(t); b != "" {
		t.Errorf("owner binding = %q after removing the creator, want none", b)
	}

	// 7. admin2 is now the only Admin: stepping down is refused on both REST
	//    routes with Render's last-admin sentence (w10/m1106), and neither the
	//    row nor the tuple moves.
	owned, err := st.OwnerIDsForSubjects(ctx, []string{admin2})
	if err != nil || owned[admin2] == "" {
		t.Fatalf("own- id of admin2: %v", err)
	}
	ownersPath := "/v1/owners/" + tenant.ID + "/members/" + owned[admin2]
	const lastAdmin = "Workspaces must have at least one admin. To update your role, first assign another member the admin role."
	for _, path := range []string{membersPath + admin2, ownersPath} {
		rec = e2eCall(mux, ctx, admin2, "PATCH", path, `{"role":"DEVELOPER"}`)
		var body struct{ Code, Message string }
		if rec.Code != http.StatusBadRequest || json.Unmarshal(rec.Body.Bytes(), &body) != nil ||
			body.Code != members.ErrorLastAdmin || body.Message != lastAdmin {
			t.Fatalf("the last Admin steps down on %s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if !isMember(t, admin2) || !hasTuple(t, admin2, "admin") || hasTuple(t, admin2, "developer") {
		t.Fatal("a refused step down moved the last Admin's row or tuple")
	}

	// 8. With a second Admin, admin2 steps down to Developer on Render's
	//    owners route: the row and the tuple move together.
	admin3 := "admin3-" + run
	if err := st.AddMember(ctx, admin3, tenant.ID, "admin"); err != nil {
		t.Fatalf("add admin3: %v", err)
	}
	if err := roles.GrantWorkspaceRole(ctx, tenant.ID, "user:"+admin3, "admin"); err != nil {
		t.Fatalf("grant admin3: %v", err)
	}
	// The invites list is an Admin's read behind a cached check; reading it
	// now caches admin2's can_manage positive.
	invitesPath := "/v1/workspaces/" + tenant.ID + "/invites"
	if rec = e2eCall(mux, ctx, admin2, "GET", invitesPath, ""); rec.Code != http.StatusOK {
		t.Fatalf("admin2 lists invites: %d %s", rec.Code, rec.Body)
	}
	rec = e2eCall(mux, ctx, admin2, "PATCH", ownersPath, `{"role":"DEVELOPER"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin2 steps down beside a second Admin: %d %s", rec.Code, rec.Body)
	}
	if m, err := st.GetTenantMember(ctx, tenant.ID, admin2); err != nil || m.Role != "developer" {
		t.Fatalf("admin2's row after stepping down: %+v %v", m, err)
	}
	if hasTuple(t, admin2, "admin") || !hasTuple(t, admin2, "developer") {
		t.Errorf("admin2's tuples after stepping down: admin=%v developer=%v", hasTuple(t, admin2, "admin"), hasTuple(t, admin2, "developer"))
	}

	// 9. The step down holds at once (w10/m1106 t002): the cached positive is
	//    gone, so the invites list, an invite and a step back up are refused
	//    on the very next request.
	if rec = e2eCall(mux, ctx, admin2, "GET", invitesPath, ""); rec.Code != http.StatusForbidden {
		t.Errorf("the former Admin lists invites: %d %s, want 403", rec.Code, rec.Body)
	}
	if rec = e2eCall(mux, ctx, admin2, "POST", strings.TrimSuffix(membersPath, "/"), `{"email":"after-step-down-`+run+`@example.com","role":"DEVELOPER"}`); rec.Code != http.StatusForbidden {
		t.Errorf("the former Admin invites: %d %s, want 403", rec.Code, rec.Body)
	}
	if rec = e2eCall(mux, ctx, admin2, "PATCH", membersPath+admin2, `{"role":"ADMIN"}`); rec.Code != http.StatusForbidden {
		t.Errorf("the former Admin promotes themselves back: %d %s, want 403", rec.Code, rec.Body)
	}
	if !hasTuple(t, admin2, "developer") || hasTuple(t, admin2, "admin") {
		t.Error("a refused promotion moved admin2's tuple")
	}

	// 10. The positive cache follows a self change too. Reads are served from
	//     it, so on Scale (where Viewer exists) admin2, made Admin again by
	//     admin3, caches can_view_sensitive and steps down to Viewer: the very
	//     next cached check says no, as for a change made by anyone else.
	if _, err := st.UpdateTenantPlan(ctx, tenant.ID, store.PlanScale); err != nil {
		t.Fatalf("put the workspace on Scale: %v", err)
	}
	if rec = e2eCall(mux, ctx, admin3, "PATCH", membersPath+admin2, `{"role":"ADMIN"}`); rec.Code != http.StatusOK {
		t.Fatalf("admin3 makes admin2 an Admin again: %d %s", rec.Code, rec.Body)
	}
	sensitive := func() bool {
		t.Helper()
		ok, err := checker.Check(ctx, "user:"+admin2, core.RelCanViewSensitive, core.WorkspaceObject(tenant.ID))
		if err != nil {
			t.Fatalf("check can_view_sensitive: %v", err)
		}
		return ok
	}
	if !sensitive() {
		t.Fatal("admin2 as Admin does not view sensitive values")
	}
	if rec = e2eCall(mux, ctx, admin2, "PATCH", membersPath+admin2, `{"role":"VIEWER"}`); rec.Code != http.StatusOK {
		t.Fatalf("admin2 steps down to Viewer: %d %s", rec.Code, rec.Body)
	}
	if sensitive() {
		t.Error("a cached can_view_sensitive outlived admin2's own step down to Viewer")
	}
}
