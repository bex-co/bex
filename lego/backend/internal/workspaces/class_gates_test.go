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
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// class_gates_test.go is w33/m975 for this package: deleting a workspace, an
// org's sign-in rules and name take the mint class; a workspace's sign-in
// rules, name, IP rules, billing email and pipeline spend limit take the export
// class, and its billing reads refuse a connected app (ADR012 §7).

// asConnectedAgent is a token Render's `claude` client holds once the person
// approves it: every capability a connected agent is granted, and not a
// platform client.
func asConnectedAgent(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: core.MethodOAuth2, Human: true, ClientID: "claude",
		CanonicalScopes: strings.Join([]string{core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents}, " "),
	})
}

// asPlatformClient is the bex CLI's token for the same person.
func asPlatformClient(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: subject, Method: core.MethodOAuth2, Human: true, ClientID: "bex-cli", PlatformClient: true,
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
}

// bindAPIKey makes clientID a bex API key creator minted, bound to workspace,
// as an attributed key is in production (Base.KeyCreators, I2).
func bindAPIKey(base *core.Base, st *fakeStore, workspace, clientID, creator string) {
	if base.KeyCreators == nil {
		base.KeyCreators = coretest.KeyCreators{}
	}
	base.KeyCreators.(coretest.KeyCreators)[clientID] = creator
	st.mu.Lock()
	defer st.mu.Unlock()
	st.members[workspace] = append(st.members[workspace], store.TenantMember{TenantID: workspace, Subject: clientID, Role: "admin"})
}

// Deleting a workspace takes the mint class before it reads the confirmation:
// a connected agent and an All-permissions key are refused with the class's
// 403 even when the confirmation is wrong, and nothing is torn down; the
// person, in the dashboard or the bex CLI, still deletes it.
func TestDelete_TakesTheMintClass(t *testing.T) {
	st := newFakeStore()
	rev := &fakeRevoker{}
	svc := allowSvc(st, &fakeGranter{}, rev, nil)
	svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	w, _ := svc.Create(ctxAs("user-a"), "acme", "hobby")
	bindAPIKey(svc.Base, st, w.ID, "key-all", "user-a")

	for name, ctx := range map[string]context.Context{
		"connected agent": asConnectedAgent("user-a"),
		"All key":         ctxAsAPIKey("key-all"),
	} {
		for _, confirm := range []string{"sudo delete workspace acme", "wrong"} {
			if err := svc.Delete(ctx, w.ID, confirm); !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) {
				t.Errorf("%s deleting with %q = %v, want the class's ErrForbidden", name, confirm, err)
			}
		}
	}
	if _, err := st.GetTenant(context.Background(), w.ID); err != nil || len(rev.revoked) != 0 {
		t.Fatalf("a refused delete tore down: %v, revoked %v", err, rev.revoked)
	}
	if err := svc.Delete(asPlatformClient("user-a"), w.ID, "sudo delete workspace acme"); err != nil {
		t.Fatalf("the bex CLI's delete = %v", err)
	}
	other, _ := svc.Create(ctxAs("user-a"), "beta", "hobby")
	if err := svc.Delete(ctxAs("user-a"), other.ID, "sudo delete workspace beta"); err != nil {
		t.Fatalf("a session's delete = %v", err)
	}
}

// A plan change takes the export class, up and down: a connected agent and a
// key with no recorded creator change no plan, so the sign-in rules and billing
// email a downgrade clears stay as they are; the person, the bex CLI and their
// attributed key still change it.
func TestChangePlan_TakesTheExportClass(t *testing.T) {
	f := newTwoFactorFixture(t)
	f.svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	f.bindKeys(coretest.KeyCreators{"key-admin": "admin-1", "orphan-key": ""})
	f.svc.Base.Authz = roleChecker{"admin-1": "admin", "key-admin": "admin", "orphan-key": "admin"}
	before := store.Tenant{ID: f.workspace, Name: "acme", Plan: store.PlanPro, RequireTwoFactor: true, RequireGoogleLogin: true}
	f.store.tenants[f.workspace] = before

	for who, ctx := range map[string]context.Context{
		"connected agent":  asConnectedAgent("admin-1"),
		"unattributed key": ctxAsAPIKey("orphan-key"),
	} {
		for _, plan := range []string{store.PlanHobby, store.PlanScale} {
			if _, err := f.svc.ChangePlan(ctx, f.workspace, plan); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("a %s to %s = %v, want ErrForbidden", who, plan, err)
			}
		}
	}
	if got, _ := f.store.GetTenant(context.Background(), f.workspace); got != before {
		t.Fatalf("a refused caller changed the workspace: %+v, want %+v", got, before)
	}
	f.audit.mu.Lock()
	for _, e := range f.audit.events {
		t.Errorf("a class refusal recorded %s; it is not a workspace decision", e.Verb)
	}
	f.audit.mu.Unlock()

	for _, who := range []struct {
		name string
		ctx  context.Context
	}{{"session", ctxAs("admin-1")}, {"bex CLI", asPlatformClient("admin-1")}, {"attributed key", ctxAsAPIKey("key-admin")}} {
		for _, plan := range []string{store.PlanScale, store.PlanPro} {
			if got, err := f.svc.ChangePlan(who.ctx, f.workspace, plan); err != nil || got.Plan != plan {
				t.Errorf("%s to %s = %q, %v", who.name, plan, got.Plan, err)
			}
		}
	}
}

// A workspace's name and sign-in rules take the export class: a connected
// agent changes none of them, an attributed key acting for an Admin and the
// Admin's own session change each, and a key with no recorded creator acts
// for nobody.
func TestWorkspacePolicyTakesTheExportClass(t *testing.T) {
	f := newTwoFactorFixture(t)
	f.store.tenants[f.workspace] = store.Tenant{ID: f.workspace, Name: "acme", Plan: store.PlanPro, RequireTwoFactor: true, RequireGoogleLogin: true}
	f.bindKeys(coretest.KeyCreators{"key-admin": "admin-1"})
	f.svc.Base.Authz = roleChecker{"admin-1": "admin", "key-admin": "admin", "orphan-key": "admin"}

	verbs := map[string]func(context.Context) error{
		"rename": func(ctx context.Context) error {
			_, err := f.svc.Rename(ctx, f.workspace, "renamed")
			return err
		},
		"2FA off": func(ctx context.Context) error {
			_, err := f.svc.SetRequireTwoFactor(ctx, f.workspace, false)
			return err
		},
		"Google login off": func(ctx context.Context) error {
			_, err := f.svc.SetRequireGoogleLogin(ctx, f.workspace, false)
			return err
		},
	}
	for name, verb := range verbs {
		for who, ctx := range map[string]context.Context{
			"connected agent":  asConnectedAgent("admin-1"),
			"unattributed key": ctxAsAPIKey("orphan-key"),
		} {
			if err := verb(ctx); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("%s as a %s = %v, want ErrForbidden", name, who, err)
			}
		}
	}
	if got, _ := f.store.GetTenant(context.Background(), f.workspace); got.Label() != "acme" || !got.RequireTwoFactor || !got.RequireGoogleLogin {
		t.Fatalf("a refused caller changed the workspace: %+v", got)
	}
	f.audit.mu.Lock()
	for _, e := range f.audit.events {
		if e.Outcome == core.AuditDenied {
			t.Errorf("a class refusal recorded %s; it is not a workspace decision", e.Verb)
		}
	}
	f.audit.mu.Unlock()

	for name, verb := range verbs {
		if err := verb(ctxAsAPIKey("key-admin")); err != nil {
			t.Errorf("%s as an attributed Admin key = %v", name, err)
		}
	}
	if got, _ := f.store.GetTenant(context.Background(), f.workspace); got.Label() != "renamed" || got.RequireTwoFactor || got.RequireGoogleLogin {
		t.Fatalf("the attributed key's changes did not land: %+v", got)
	}
	if _, err := f.svc.Rename(ctxAs("admin-1"), f.workspace, "by session"); err != nil {
		t.Fatalf("the Admin's session rename = %v", err)
	}
}

// The workspace's inbound IP rules take the export class too.
func TestSetIPAllowList_TakesTheExportClass(t *testing.T) {
	f := newIPFixture(t, "scale")
	if _, err := f.svc.SetIPAllowList(asConnectedAgent("admin"), f.ws, nil); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a connected agent opening the rules = %v, want ErrForbidden", err)
	}
	if f.st.writes != 0 {
		t.Fatalf("a refused change wrote %d times", f.st.writes)
	}
	bindAPIKey(f.svc.Base, f.st.fakeStore, f.ws, "key-admin", "admin")
	if _, err := f.svc.SetIPAllowList(ctxAsAPIKey("key-admin"), f.ws, office); err != nil {
		t.Fatalf("an attributed Admin key = %v", err)
	}
	if !slices.Equal(f.st.lists[f.ws], office) {
		t.Fatalf("stored %v, want %v", f.st.lists[f.ws], office)
	}
}

// An org workspace's privacy takes the export class: a connected agent and a
// key with no recorded creator change neither way, and write no tuple or
// event; an attributed key, the bex CLI and the person can.
func TestSetWorkspacePrivacy_TakesTheExportClass(t *testing.T) {
	svc, st, tuples, sink, _, ws := newPrivacyTestService(t)
	svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	bindAPIKey(svc.Base, st.fakeStore, ws, "key-owner", "user-owner")
	bindAPIKey(svc.Base, st.fakeStore, ws, "orphan-key", "")

	refused := map[string]context.Context{"connected agent": asConnectedAgent("user-owner"), "unattributed key": ctxAsAPIKey("orphan-key")}
	next := core.PrivacyInviteOnly
	for who, ctx := range map[string]context.Context{
		"attributed key": ctxAsAPIKey("key-owner"), "bex CLI": asPlatformClient("user-owner"), "session": ctxAs("user-owner"),
	} {
		calls, writes, events := st.setPrivacyCalls, len(tuples.writes)+len(tuples.deletes), len(sink.events)
		for name, ctx := range refused {
			if _, err := svc.SetWorkspacePrivacy(ctx, ws, next); !errors.Is(err, core.ErrForbidden) {
				t.Errorf("%s setting %s = %v, want ErrForbidden", name, next, err)
			}
		}
		if st.setPrivacyCalls != calls || len(tuples.writes)+len(tuples.deletes) != writes || len(sink.events) != events {
			t.Fatalf("a refused change to %s reached the store, a tuple or the audit log", next)
		}
		if v, err := svc.SetWorkspacePrivacy(ctx, ws, next); err != nil || v.Privacy != next {
			t.Errorf("%s setting %s = %q, %v", who, next, v.Privacy, err)
		}
		if next == core.PrivacyPublic {
			next = core.PrivacyInviteOnly
		} else {
			next = core.PrivacyPublic
		}
	}
}

// Where invoices go takes the export class: a connected agent cannot send
// them elsewhere; an attributed key and the person can.
func TestSetBillingEmail_TakesTheExportClass(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "pro")
	if _, err := svc.SetBillingEmail(asConnectedAgent("owner"), ws, "invoices@elsewhere.example"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("a connected agent = %v, want ErrForbidden", err)
	}
	if len(stripe.set) != 0 || st.emails[ws] != "" {
		t.Fatalf("a refused change reached Stripe %v or bex %q", stripe.set, st.emails[ws])
	}
	bindAPIKey(svc.Base, st.fakeStore, ws, "key-owner", "owner")
	if _, err := svc.SetBillingEmail(ctxAsAPIKey("key-owner"), ws, "finance@example.com"); err != nil {
		t.Fatalf("an attributed key = %v", err)
	}
	if _, err := svc.SetBillingEmail(ctxAs("owner"), ws, "ap@example.com"); err != nil || st.emails[ws] != "ap@example.com" {
		t.Fatalf("the owner's session = %v, stored %q", err, st.emails[ws])
	}
}

// An org's name and sign-in rules take the mint class: Render's API has no
// org verbs, so neither a connected agent nor any key changes them, and the
// refusal comes before the Owner check reads the org.
func TestOrganizationPolicyTakesTheMintClass(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}, KeyCreators: coretest.KeyCreators{"key-owner": "owner"}}}
	verbs := map[string]func(context.Context) error{
		"rename": func(ctx context.Context) error {
			_, err := svc.RenameOrganization(ctx, "org-a", "x")
			return err
		},
		"2FA off": func(ctx context.Context) error {
			_, err := svc.SetOrganizationRequireTwoFactor(ctx, "org-a", false)
			return err
		},
		"Google login off": func(ctx context.Context) error {
			_, err := svc.SetOrganizationRequireGoogleLogin(ctx, "org-a", false)
			return err
		},
		"any login method": func(ctx context.Context) error {
			_, err := svc.SetOrganizationLoginMethods(ctx, "org-a", nil)
			return err
		},
	}
	for name, verb := range verbs {
		for who, ctx := range map[string]context.Context{
			"connected agent": asConnectedAgent("owner"),
			"attributed key":  ctxAsAPIKey("key-owner"),
		} {
			if err := verb(ctx); !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrWorkspacesUnavailable) {
				t.Errorf("%s as a %s = %v, want the class's ErrForbidden", name, who, err)
			}
		}
		// The person passes the class and reaches the org store, which this
		// service has none of.
		if err := verb(ctxAs("owner")); !errors.Is(err, core.ErrWorkspacesUnavailable) {
			t.Errorf("%s as the Owner's session = %v, want past the class to the missing store", name, err)
		}
	}
}

// billingSettingsFake is the workspace store with the billing email and the
// pipeline spend limit, counting each read and write of either.
type billingSettingsFake struct {
	*billingEmailFake
	limits        map[string]*int64
	reads, writes int
}

func (f *billingSettingsFake) WorkspaceBillingEmail(ctx context.Context, id string) (string, string, error) {
	f.reads++
	return f.billingEmailFake.WorkspaceBillingEmail(ctx, id)
}

func (f *billingSettingsFake) PipelineSpendLimit(_ context.Context, id string) (*int64, error) {
	f.reads++
	return f.limits[id], nil
}

func (f *billingSettingsFake) SetPipelineSpendLimit(_ context.Context, id string, cents *int64) error {
	f.writes++
	f.limits[id] = cents
	return nil
}

// billingSettingsFixture is a Pro workspace owned by owner@example.com that
// the bex CLI may act in, with an audit log, an attributed Admin key and a key
// with no recorded creator.
func billingSettingsFixture(t *testing.T) (*Service, *billingSettingsFake, *auditCapture, string) {
	t.Helper()
	svc, emails, _, ws := billingEmailFixture(t, "pro")
	st := &billingSettingsFake{billingEmailFake: emails, limits: map[string]*int64{}}
	svc.Store = st
	svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	bindAPIKey(svc.Base, st.fakeStore, ws, "key-owner", "owner")
	bindAPIKey(svc.Base, st.fakeStore, ws, "orphan-key", "")
	audit := &auditCapture{}
	svc.Base.Audit = audit
	return svc, st, audit, ws
}

// recordsNoDecision fails t for every event audit holds: a refusal before the
// verb's relation check is not a workspace decision.
func recordsNoDecision(t *testing.T, audit *auditCapture) {
	t.Helper()
	audit.mu.Lock()
	defer audit.mu.Unlock()
	for _, e := range audit.events {
		t.Errorf("a refusal recorded %s; it is not a workspace decision", e.Verb)
	}
}

// The pipeline spend limit takes the export class, as Render sets it in its
// dashboard only: a connected agent and a key with no recorded creator set
// none, the store is not asked and no workspace decision is recorded; the
// person, the bex CLI and an attributed key set it.
func TestSetPipelineSpendLimit_TakesTheExportClass(t *testing.T) {
	svc, st, audit, ws := billingSettingsFixture(t)
	limit := "25"
	for who, ctx := range map[string]context.Context{
		"connected agent":  asConnectedAgent("owner"),
		"unattributed key": ctxAsAPIKey("orphan-key"),
	} {
		if _, err := svc.SetPipelineSpendLimit(ctx, ws, &limit); !errors.Is(err, core.ErrForbidden) {
			t.Errorf("a %s = %v, want ErrForbidden", who, err)
		}
	}
	if st.reads != 0 || st.writes != 0 || st.limits[ws] != nil {
		t.Fatalf("a refused change reached the store: %d reads, %d writes, limit %v", st.reads, st.writes, st.limits[ws])
	}
	recordsNoDecision(t, audit)

	for who, ctx := range map[string]context.Context{
		"session": ctxAs("owner"), "bex CLI": asPlatformClient("owner"), "attributed key": ctxAsAPIKey("key-owner"),
	} {
		if got, err := svc.SetPipelineSpendLimit(ctx, ws, &limit); err != nil || got.SpendLimitUSD == nil || *got.SpendLimitUSD != "25.00" {
			t.Errorf("%s = %+v, %v; want the limit set to 25.00", who, got, err)
		}
	}
}

// No billing read is a connected app's, as no billing call is one's on
// Render: it reads neither the billing email nor the pipeline settings, the
// store is not asked and no workspace decision is recorded. The person, the
// bex CLI holding bex.read alone and an attributed key read both.
func TestTheBillingReadsRefuseAConnectedApp(t *testing.T) {
	svc, st, audit, ws := billingSettingsFixture(t)
	reads := map[string]func(context.Context) error{
		"billing email": func(ctx context.Context) error {
			_, err := svc.BillingEmail(ctx, ws)
			return err
		},
		"pipeline settings": func(ctx context.Context) error {
			_, err := svc.PipelineSettings(ctx, ws)
			return err
		},
	}
	for name, read := range reads {
		err := read(asConnectedAgent("owner"))
		if !errors.Is(err, core.ErrForbidden) || !strings.Contains(err.Error(), "use the bex dashboard or CLI") {
			t.Errorf("a connected agent's %s = %v, want the class gates' ErrForbidden", name, err)
		}
	}
	if st.reads != 0 {
		t.Fatalf("a refused read reached the store %d times", st.reads)
	}
	recordsNoDecision(t, audit)

	cli := core.WithIdentity(context.Background(), core.Identity{
		Subject: "owner", Method: core.MethodOAuth2, Human: true, ClientID: "bex-cli", PlatformClient: true, CanonicalScopes: core.ScopeRead,
	})
	for name, read := range reads {
		for who, ctx := range map[string]context.Context{"session": ctxAs("owner"), "bex CLI with bex.read": cli, "attributed key": ctxAsAPIKey("key-owner")} {
			if err := read(ctx); err != nil {
				t.Errorf("%s's %s = %v", who, name, err)
			}
		}
	}
}
