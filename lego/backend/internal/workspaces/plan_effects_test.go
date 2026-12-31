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
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type fakeEffectsStore struct {
	*fakeStore
	OrganizationStore
	orgs         map[string]store.Organization
	webhooks     map[string][]store.WebhookEndpoint
	billingEmail map[string]string
}

var _ OrganizationStore = (*fakeEffectsStore)(nil)

func newFakeEffectsStore() *fakeEffectsStore {
	return &fakeEffectsStore{
		fakeStore:    newFakeStore(),
		orgs:         map[string]store.Organization{},
		webhooks:     map[string][]store.WebhookEndpoint{},
		billingEmail: map[string]string{},
	}
}

func (f *fakeEffectsStore) GetOrganization(_ context.Context, id string) (store.Organization, error) {
	o, ok := f.orgs[id]
	if !ok {
		return store.Organization{}, store.ErrNotFound
	}
	return o, nil
}
func (f *fakeEffectsStore) ListOrganizationWorkspaces(_ context.Context, orgID string) ([]store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Tenant
	for _, t := range f.tenants {
		if t.OrganizationID == orgID {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b store.Tenant) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		default:
			return 0
		}
	})
	return out, nil
}

// ListOrganizationMembers makes user-a, who these tests act as, each org's Owner.
func (f *fakeEffectsStore) ListOrganizationMembers(_ context.Context, orgID string) ([]store.OrganizationMember, error) {
	return []store.OrganizationMember{{OrganizationID: orgID, Subject: "user-a", Role: store.OrgRoleOwner}}, nil
}
func (f *fakeEffectsStore) ListWebhookEndpoints(_ context.Context, tenantIDs []string, _ time.Time, _ string, _ int) ([]store.WebhookEndpoint, error) {
	var out []store.WebhookEndpoint
	for _, tid := range tenantIDs {
		out = append(out, f.webhooks[tid]...)
	}
	return out, nil
}
func (f *fakeEffectsStore) WorkspaceBillingEmail(_ context.Context, workspaceID string) (string, string, error) {
	t, ok := f.tenants[workspaceID]
	if !ok {
		return "", "", store.ErrNotFound
	}
	return t.Plan, f.billingEmail[workspaceID], nil
}
func (f *fakeEffectsStore) SetWorkspaceBillingEmail(_ context.Context, workspaceID, email string) error {
	f.billingEmail[workspaceID] = email
	return nil
}

func effectsScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	sch := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(sch); err != nil {
		t.Fatal(err)
	}
	return sch
}

func TestPlanChangeEffects(t *testing.T) {
	for _, tc := range []struct {
		name  string
		from  string
		to    string
		setup func(st *fakeEffectsStore, id string) []runtime.Object
		want  []PlanChangeEffect
	}{
		{
			name: "upgrade lists nothing",
			from: store.PlanHobby, to: store.PlanPro,
			want: []PlanChangeEffect{},
		},
		{
			name: "same plan lists nothing",
			from: store.PlanPro, to: store.PlanPro,
			want: []PlanChangeEffect{},
		},
		{
			name: "Pro to Hobby without extra resources",
			from: store.PlanPro, to: store.PlanHobby,
			want: []PlanChangeEffect{
				{Kind: EffectPITRRetention, Items: []string{}, From: 7, To: 3},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 14, To: 7},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 15, To: 5},
				{Kind: EffectAutoscaling, Items: []string{}},
				{Kind: EffectWebhooks, Items: []string{}, From: 1, To: 0},
				{Kind: EffectRequestLogsAndMetrics, Items: []string{}},
				{Kind: EffectAuditLogs, Items: []string{}},
			},
		},
		{
			name: "Pro to Hobby with autoscaling, PITR databases, webhooks, Managed OIDC, billing email and extra custom domains",
			from: store.PlanPro, to: store.PlanHobby,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				st.webhooks[id] = []store.WebhookEndpoint{{ID: "whk-1", Name: "deploy-hook"}}
				st.billingEmail[id] = "billing@acme.test"
				return []runtime.Object{
					&appv1alpha1.App{
						ObjectMeta: metav1.ObjectMeta{
							Name: "srv-api", Namespace: id,
							Labels: map[string]string{core.LabelTenant: id},
						},
						Spec: appv1alpha1.AppSpec{
							DisplayName: "api",
							Type:        appv1alpha1.TypeWebService,
							Autoscaling: &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 1, MaxReplicas: 3},
							Hosts:       []string{"api.acme.test", "v1.acme.test", "v2.acme.test"},
						},
						Status: appv1alpha1.AppStatus{
							ManagedOIDC: &appv1alpha1.ManagedOIDCStatus{PlanAllowed: true, Providers: []string{"aws"}},
						},
					},
					&appv1alpha1.Database{
						ObjectMeta: metav1.ObjectMeta{
							Name: "dpg-prod", Namespace: id,
							Labels: map[string]string{core.LabelTenant: id},
						},
						Spec:   appv1alpha1.DatabaseSpec{Name: "prod-db", Plan: "starter"},
						Status: appv1alpha1.DatabaseStatus{BackupsEnabled: true},
					},
					&appv1alpha1.Database{
						ObjectMeta: metav1.ObjectMeta{
							Name: "dpg-free", Namespace: id,
							Labels: map[string]string{core.LabelTenant: id},
						},
						Spec: appv1alpha1.DatabaseSpec{Name: "free-db", Plan: "free"},
					},
				}
			},
			want: []PlanChangeEffect{
				{Kind: EffectPITRRetention, Items: []string{"prod-db"}, From: 7, To: 3},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 14, To: 7},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 15, To: 5},
				{Kind: EffectAutoscaling, Items: []string{"api"}},
				{Kind: EffectWebhooks, Items: []string{"deploy-hook"}, From: 1, To: 0},
				{Kind: EffectRequestLogsAndMetrics, Items: []string{}},
				{Kind: EffectAuditLogs, Items: []string{}},
				{Kind: EffectManagedOIDC, Items: []string{"api"}},
				{Kind: EffectBillingEmailReset, Items: []string{}},
				{Kind: EffectCustomDomainsMetered, Items: []string{}, From: 3, To: 2},
			},
		},
		{
			name: "Scale to Pro on an org primary with org login enforcement and multiple webhooks",
			from: store.PlanScale, to: store.PlanPro,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				t := st.tenants[id]
				t.OrganizationID = "org-1"
				st.tenants[id] = t
				st.orgs["org-1"] = store.Organization{
					ID:                 "org-1",
					Name:               "Acme Org",
					PrimaryWorkspaceID: id,
					Plan:               store.PlanScale,
					RequireTwoFactor:   true,
				}
				st.webhooks[id] = []store.WebhookEndpoint{
					{ID: "whk-2", Name: "slack-alerts"},
					{ID: "whk-1", Name: "audit-sink"},
				}
				return nil
			},
			want: []PlanChangeEffect{
				{Kind: EffectOrganizationRemoved, Items: []string{}},
				{Kind: EffectOrganizationLoginEnforcement, Items: []string{}},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 30, To: 14},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 30, To: 15},
				{Kind: EffectWebhooks, Items: []string{"audit-sink", "slack-alerts"}, From: 100, To: 1},
			},
		},
		{
			name: "Scale to Pro with one webhook keeps items empty because Pro allows one",
			from: store.PlanScale, to: store.PlanPro,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				t := st.tenants[id]
				t.OrganizationID = "org-1"
				st.tenants[id] = t
				st.orgs["org-1"] = store.Organization{
					ID:                 "org-1",
					Name:               "Acme Org",
					PrimaryWorkspaceID: id,
					Plan:               store.PlanScale,
				}
				st.webhooks[id] = []store.WebhookEndpoint{{ID: "whk-1", Name: "only-hook"}}
				return nil
			},
			want: []PlanChangeEffect{
				{Kind: EffectOrganizationRemoved, Items: []string{}},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 30, To: 14},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 30, To: 15},
				{Kind: EffectWebhooks, Items: []string{}, From: 100, To: 1},
			},
		},
		{
			name: "Pro to Hobby with workspace login enforcement lists it as disabled",
			from: store.PlanPro, to: store.PlanHobby,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				t := st.tenants[id]
				t.RequireTwoFactor = true
				t.RequireGoogleLogin = true
				st.tenants[id] = t
				return nil
			},
			want: []PlanChangeEffect{
				{Kind: EffectLoginEnforcement, Items: []string{"two-factor", "google"}},
				{Kind: EffectPITRRetention, Items: []string{}, From: 7, To: 3},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 14, To: 7},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 15, To: 5},
				{Kind: EffectAutoscaling, Items: []string{}},
				{Kind: EffectWebhooks, Items: []string{}, From: 1, To: 0},
				{Kind: EffectRequestLogsAndMetrics, Items: []string{}},
				{Kind: EffectAuditLogs, Items: []string{}},
			},
		},
		{
			name: "Pro to Hobby with only two-factor enforcement names only it",
			from: store.PlanPro, to: store.PlanHobby,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				t := st.tenants[id]
				t.RequireTwoFactor = true
				st.tenants[id] = t
				return nil
			},
			want: []PlanChangeEffect{
				{Kind: EffectLoginEnforcement, Items: []string{"two-factor"}},
				{Kind: EffectPITRRetention, Items: []string{}, From: 7, To: 3},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 14, To: 7},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 15, To: 5},
				{Kind: EffectAutoscaling, Items: []string{}},
				{Kind: EffectWebhooks, Items: []string{}, From: 1, To: 0},
				{Kind: EffectRequestLogsAndMetrics, Items: []string{}},
				{Kind: EffectAuditLogs, Items: []string{}},
			},
		},
		{
			name: "Scale to Pro with workspace login enforcement keeps it and lists nothing",
			from: store.PlanScale, to: store.PlanPro,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				t := st.tenants[id]
				t.OrganizationID = "org-1"
				t.RequireTwoFactor = true
				t.RequireGoogleLogin = true
				st.tenants[id] = t
				st.orgs["org-1"] = store.Organization{
					ID:                 "org-1",
					Name:               "Acme Org",
					PrimaryWorkspaceID: id,
					Plan:               store.PlanScale,
				}
				return nil
			},
			want: []PlanChangeEffect{
				{Kind: EffectOrganizationRemoved, Items: []string{}},
				{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 30, To: 14},
				{Kind: EffectKeptBuilds, Items: []string{}, From: 30, To: 15},
				{Kind: EffectWebhooks, Items: []string{}, From: 100, To: 1},
			},
		},
		{
			name: "Enterprise to Scale keeps org and retention but drops Enterprise-only agent idle timeout",
			from: store.PlanEnterprise, to: store.PlanScale,
			setup: func(st *fakeEffectsStore, id string) []runtime.Object {
				t := st.tenants[id]
				t.OrganizationID = "org-1"
				st.tenants[id] = t
				st.orgs["org-1"] = store.Organization{
					ID:                 "org-1",
					Name:               "Acme Org",
					PrimaryWorkspaceID: id,
					Plan:               store.PlanEnterprise,
				}
				return nil
			},
			want: []PlanChangeEffect{
				{Kind: EffectAgentIdleTimeout, Items: []string{}},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeEffectsStore()
			svc := allowSvc(st, &fakeGranter{}, nil, nil)
			createPlan := tc.from
			if createPlan == store.PlanEnterprise {
				createPlan = store.PlanScale
			}
			w, err := svc.Create(ctxAs("user-a"), "acme", createPlan)
			if err != nil {
				t.Fatal(err)
			}
			if tc.from == store.PlanEnterprise {
				ten := st.tenants[w.ID]
				ten.Plan = store.PlanEnterprise
				st.tenants[w.ID] = ten
			}
			var objs []runtime.Object
			if tc.setup != nil {
				objs = tc.setup(st, w.ID)
			}
			svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(objs...).Build()

			got, err := svc.PlanChangeEffects(ctxAs("user-a"), w.ID, tc.to)
			if err != nil {
				t.Fatalf("PlanChangeEffects: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("effects =\n%+v\nwant:\n%+v", got, tc.want)
			}
		})
	}
}

func TestPlanChangeEffectsRefusals(t *testing.T) {
	st := newFakeEffectsStore()
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	w, err := svc.Create(ctxAs("user-a"), "acme", store.PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.PlanChangeEffects(ctxAs("user-a"), w.ID, "platinum"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("unknown plan: want ErrBadRequest, got %v", err)
	}
	denied := &Service{Base: &core.Base{Authz: &fakeChecker{allow: false}}, Store: st}
	if _, err := denied.PlanChangeEffects(ctxAs("user-b"), w.ID, store.PlanHobby); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("non-admin: want ErrForbidden, got %v", err)
	}
	if _, err := (&Service{Base: svc.Base}).PlanChangeEffects(ctxAs("user-a"), w.ID, store.PlanHobby); !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("no store: want ErrWorkspacesUnavailable, got %v", err)
	}
	// Secondary workspace in an organization refuses with ORGANIZATION_PLAN_ON_PRIMARY.
	sec, err := svc.Create(ctxAs("user-a"), "beta", store.PlanScale)
	if err != nil {
		t.Fatal(err)
	}
	ten := st.tenants[sec.ID]
	ten.OrganizationID = "org-1"
	st.tenants[sec.ID] = ten
	st.orgs["org-1"] = store.Organization{ID: "org-1", PrimaryWorkspaceID: w.ID, Plan: store.PlanScale}
	var coded *core.CodedError
	if _, err := svc.PlanChangeEffects(ctxAs("user-a"), sec.ID, store.PlanPro); !errors.As(err, &coded) || coded.Code != core.CodeOrganizationPlanOnPrimary {
		t.Fatalf("secondary workspace: got %v, want %s", err, core.CodeOrganizationPlanOnPrimary)
	}
}

// domainFakeStore is a fakeEffectsStore that also answers the verified custom
// domain count: the seam the meter and the Billing page read. Spec hosts on
// the App CRs may carry more (claims no DNS check has verified yet) — the
// preview must not count those.
type domainFakeStore struct {
	*fakeEffectsStore
	domains map[string][]store.CustomDomainUsage
}

func (f *domainFakeStore) CountedCustomDomains(_ context.Context, _ time.Time, workspaceID string) ([]store.CustomDomainUsage, error) {
	var out []store.CustomDomainUsage
	for _, u := range f.domains[workspaceID] {
		if u.WorkspaceID == workspaceID {
			out = append(out, u)
		}
	}
	return out, nil
}

// effectsWithDomains runs PlanChangeEffects on a from-plan workspace whose one
// web service carries specHosts spec hosts while the store holds verified
// verified domains, downgrading to to.
func effectsWithDomains(t *testing.T, specHosts []string, verified int, from, to string) []PlanChangeEffect {
	t.Helper()
	st := newFakeEffectsStore()
	dst := &domainFakeStore{fakeEffectsStore: st, domains: map[string][]store.CustomDomainUsage{}}
	svc := allowSvc(dst, &fakeGranter{}, nil, nil)
	w, err := svc.Create(ctxAs("user-a"), "acme", from)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if verified > 0 {
		at := make([]time.Time, verified)
		for i := range at {
			at[i] = time.Date(2026, time.October, 1+i, 12, 0, 0, 0, time.UTC)
		}
		dst.domains[w.ID] = []store.CustomDomainUsage{{WorkspaceID: w.ID, Plan: from, VerifiedAt: at}}
	}
	var objs []runtime.Object
	if len(specHosts) > 0 {
		objs = append(objs, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "srv-web", Namespace: w.ID,
				Labels: map[string]string{core.LabelTenant: w.ID},
			},
			Spec: appv1alpha1.AppSpec{
				DisplayName: "web",
				Type:        appv1alpha1.TypeWebService,
				Hosts:       specHosts,
			},
		})
	}
	svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(objs...).Build()
	got, err := svc.PlanChangeEffects(ctxAs("user-a"), w.ID, to)
	if err != nil {
		t.Fatalf("PlanChangeEffects: %v", err)
	}
	return got
}

func customDomainsEffect(got []PlanChangeEffect) (PlanChangeEffect, bool) {
	for _, e := range got {
		if e.Kind == EffectCustomDomainsMetered {
			return e, true
		}
	}
	return PlanChangeEffect{}, false
}

func TestPlanChangeEffectsCustomDomainsCountVerified(t *testing.T) {
	proHobbyBase := []PlanChangeEffect{
		{Kind: EffectPITRRetention, Items: []string{}, From: 7, To: 3},
		{Kind: EffectLogsMetricsRetention, Items: []string{}, From: 14, To: 7},
		{Kind: EffectKeptBuilds, Items: []string{}, From: 15, To: 5},
		{Kind: EffectAutoscaling, Items: []string{}},
		{Kind: EffectWebhooks, Items: []string{}, From: 1, To: 0},
		{Kind: EffectRequestLogsAndMetrics, Items: []string{}},
		{Kind: EffectAuditLogs, Items: []string{}},
	}
	t.Run("unverified spec claims are not metered", func(t *testing.T) {
		got := effectsWithDomains(t,
			[]string{"api.acme.test", "v1.acme.test", "v2.acme.test"}, 1,
			store.PlanPro, store.PlanHobby)
		if _, found := customDomainsEffect(got); found {
			t.Fatalf("one verified domain of 2 included lists no effect, got:\n%+v", got)
		}
		if !reflect.DeepEqual(got, proHobbyBase) {
			t.Fatalf("effects =\n%+v\nwant:\n%+v", got, proHobbyBase)
		}
	})
	t.Run("verified domains meter from the verified count", func(t *testing.T) {
		got := effectsWithDomains(t,
			[]string{"api.acme.test", "v1.acme.test", "v2.acme.test"}, 3,
			store.PlanPro, store.PlanHobby)
		e, found := customDomainsEffect(got)
		if !found {
			t.Fatalf("three verified domains above 2 included list the effect, got:\n%+v", got)
		}
		if e.From != 3 || e.To != 2 {
			t.Fatalf("effect = %+v, want From 3 To 2", e)
		}
		want := append(append([]PlanChangeEffect{}, proHobbyBase...),
			PlanChangeEffect{Kind: EffectCustomDomainsMetered, Items: []string{}, From: 3, To: 2})
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("effects =\n%+v\nwant:\n%+v", got, want)
		}
	})
}

// TestPlanChangeEffectsCustomDomainsBoundaries sweeps the whole small space:
// the effect is listed exactly when the verified count exceeds the target
// plan's included count, with From at the verified count, whatever the App
// specs carry. Bounds are fixed before the loops; the counters prove every
// claimed branch (listed, omitted, and both sides of each boundary) ran.
func TestPlanChangeEffectsCustomDomainsBoundaries(t *testing.T) {
	specVariants := [][]string{
		{},
		{"a.acme.test", "b.acme.test", "c.acme.test", "d.acme.test", "e.acme.test"},
	}
	targets := []struct {
		to       string
		included int
		verified []int
	}{
		{to: store.PlanHobby, included: 2, verified: []int{0, 1, 2, 3}},
		{to: store.PlanPro, included: 15, verified: []int{14, 15, 16}},
	}
	var listed, omitted int
	var sawAtBoundary, sawPastBoundary bool
	for _, specs := range specVariants {
		for _, target := range targets {
			for _, verified := range target.verified {
				got := effectsWithDomains(t, specs, verified, store.PlanScale, target.to)
				e, found := customDomainsEffect(got)
				wantListed := verified > target.included
				if found != wantListed {
					t.Errorf("specs=%d verified=%d to=%s: listed=%v, want %v (got %+v)",
						len(specs), verified, target.to, found, wantListed, got)
				}
				if found {
					listed++
					if e.From != verified || e.To != target.included {
						t.Errorf("specs=%d verified=%d to=%s: From/To=%d/%d, want %d/%d",
							len(specs), verified, target.to, e.From, e.To, verified, target.included)
					}
					if verified == target.included+1 {
						sawPastBoundary = true
					}
				} else {
					omitted++
					if verified == target.included {
						sawAtBoundary = true
					}
				}
			}
		}
	}
	if listed == 0 || omitted == 0 {
		t.Fatalf("matrix never hit a branch: listed=%d omitted=%d", listed, omitted)
	}
	if !sawAtBoundary || !sawPastBoundary {
		t.Fatalf("matrix missed a boundary: at=%v past=%v", sawAtBoundary, sawPastBoundary)
	}
}

func makeHosts(prefix string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("%s-%d.acme.test", prefix, i)
	}
	return out
}

func TestPlanChangeEffectsStorelessFallbackExcludesHostRedirects(t *testing.T) {
	t.Run("two apex domains with auto-added www redirects stay within Hobby allowance", func(t *testing.T) {
		st := newFakeEffectsStore()
		svc := allowSvc(st, &fakeGranter{}, nil, nil)
		w, err := svc.Create(ctxAs("user-a"), "acme", store.PlanPro)
		if err != nil {
			t.Fatal(err)
		}
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(&appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "srv-web", Namespace: w.ID,
				Labels: map[string]string{core.LabelTenant: w.ID},
			},
			Spec: appv1alpha1.AppSpec{
				DisplayName: "web",
				Type:        appv1alpha1.TypeWebService,
				Hosts:       []string{"example1.com", "www.example1.com", "example2.com", "www.example2.com"},
				HostRedirects: map[string]string{
					"WWW.EXAMPLE1.COM.": "example1.com",
					"www.example2.com":  "example2.com",
				},
			},
		}).Build()

		got, err := svc.PlanChangeEffects(ctxAs("user-a"), w.ID, store.PlanHobby)
		if err != nil {
			t.Fatalf("PlanChangeEffects: %v", err)
		}
		if e, found := customDomainsEffect(got); found {
			t.Fatalf("2 apex + 2 redirect siblings should not exceed Hobby's 2 included, got %+v", e)
		}
	})

	t.Run("three apex domains with auto-added www redirects report From 3 not 6", func(t *testing.T) {
		st := newFakeEffectsStore()
		svc := allowSvc(st, &fakeGranter{}, nil, nil)
		w, err := svc.Create(ctxAs("user-a"), "acme", store.PlanPro)
		if err != nil {
			t.Fatal(err)
		}
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(&appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "srv-web", Namespace: w.ID,
				Labels: map[string]string{core.LabelTenant: w.ID},
			},
			Spec: appv1alpha1.AppSpec{
				DisplayName: "web",
				Type:        appv1alpha1.TypeWebService,
				Hosts: []string{
					"example1.com", "www.example1.com",
					"example2.com", "www.example2.com",
					"example3.com", "www.example3.com",
				},
				HostRedirects: map[string]string{
					"www.example1.com": "example1.com",
					"www.example2.com": "example2.com",
					"www.example3.com": "example3.com",
				},
			},
		}).Build()

		got, err := svc.PlanChangeEffects(ctxAs("user-a"), w.ID, store.PlanHobby)
		if err != nil {
			t.Fatalf("PlanChangeEffects: %v", err)
		}
		e, found := customDomainsEffect(got)
		if !found {
			t.Fatalf("expected custom_domains_metered, got %+v", got)
		}
		want := PlanChangeEffect{Kind: EffectCustomDomainsMetered, Items: []string{}, From: 3, To: 2}
		if !reflect.DeepEqual(e, want) {
			t.Fatalf("effect = %+v, want %+v", e, want)
		}
	})
}

func TestPlanChangeEffectsEnterpriseToScaleEvaluatesAllOrgWorkspaces(t *testing.T) {
	setupOrg := func(t *testing.T, withDomainStore bool) (*Service, *fakeEffectsStore, *domainFakeStore, WorkspaceView, WorkspaceView) {
		t.Helper()
		st := newFakeEffectsStore()
		var dst *domainFakeStore
		var storeArg WorkspaceStore = st
		if withDomainStore {
			dst = &domainFakeStore{fakeEffectsStore: st, domains: map[string][]store.CustomDomainUsage{}}
			storeArg = dst
		}
		svc := allowSvc(storeArg, &fakeGranter{}, nil, nil)
		primary, err := svc.Create(ctxAs("user-a"), "acme", store.PlanScale)
		if err != nil {
			t.Fatal(err)
		}
		secondary, err := svc.Create(ctxAs("user-a"), "beta", store.PlanScale)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{primary.ID, secondary.ID} {
			ten := st.tenants[id]
			ten.Plan = store.PlanEnterprise
			ten.OrganizationID = "org-1"
			st.tenants[id] = ten
		}
		st.orgs["org-1"] = store.Organization{
			ID:                 "org-1",
			Name:               "Acme Org",
			PrimaryWorkspaceID: primary.ID,
			Plan:               store.PlanEnterprise,
		}
		return svc, st, dst, primary, secondary
	}

	verifiedUsage := func(wsID string, n int) []store.CustomDomainUsage {
		at := make([]time.Time, n)
		for i := range at {
			at[i] = time.Date(2026, time.October, 1, i, 0, 0, 0, time.UTC)
		}
		return []store.CustomDomainUsage{{WorkspaceID: wsID, Plan: store.PlanEnterprise, VerifiedAt: at}}
	}

	t.Run("secondary exceeds 25 via CountedCustomDomains while primary has 0", func(t *testing.T) {
		svc, _, dst, primary, secondary := setupOrg(t, true)
		dst.domains[secondary.ID] = verifiedUsage(secondary.ID, 26)
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).Build()

		got, err := svc.PlanChangeEffects(ctxAs("user-a"), primary.ID, store.PlanScale)
		if err != nil {
			t.Fatalf("PlanChangeEffects: %v", err)
		}
		want := []PlanChangeEffect{
			{Kind: EffectCustomDomainsMetered, Items: []string{"beta"}, From: 26, To: 25},
			{Kind: EffectAgentIdleTimeout, Items: []string{}},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("effects =\n%+v\nwant:\n%+v", got, want)
		}
	})

	t.Run("both primary and secondary exceed 25 names both sorted", func(t *testing.T) {
		svc, _, dst, primary, secondary := setupOrg(t, true)
		dst.domains[primary.ID] = verifiedUsage(primary.ID, 30)
		dst.domains[secondary.ID] = verifiedUsage(secondary.ID, 26)
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).Build()

		got, err := svc.PlanChangeEffects(ctxAs("user-a"), primary.ID, store.PlanScale)
		if err != nil {
			t.Fatalf("PlanChangeEffects: %v", err)
		}
		e, found := customDomainsEffect(got)
		if !found {
			t.Fatalf("expected custom_domains_metered, got %+v", got)
		}
		want := PlanChangeEffect{Kind: EffectCustomDomainsMetered, Items: []string{"acme", "beta"}, From: 56, To: 25}
		if !reflect.DeepEqual(e, want) {
			t.Fatalf("effect = %+v, want %+v", e, want)
		}
	})

	t.Run("only primary exceeds 25 keeps single-workspace Items empty", func(t *testing.T) {
		svc, _, dst, primary, secondary := setupOrg(t, true)
		dst.domains[primary.ID] = verifiedUsage(primary.ID, 28)
		dst.domains[secondary.ID] = verifiedUsage(secondary.ID, 25)
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).Build()

		got, err := svc.PlanChangeEffects(ctxAs("user-a"), primary.ID, store.PlanScale)
		if err != nil {
			t.Fatalf("PlanChangeEffects: %v", err)
		}
		e, found := customDomainsEffect(got)
		if !found {
			t.Fatalf("expected custom_domains_metered, got %+v", got)
		}
		want := PlanChangeEffect{Kind: EffectCustomDomainsMetered, Items: []string{}, From: 28, To: 25}
		if !reflect.DeepEqual(e, want) {
			t.Fatalf("effect = %+v, want %+v", e, want)
		}
	})

	t.Run("storeless secondary counts non-redirect live domains and skips terminating apps", func(t *testing.T) {
		svc, _, _, primary, secondary := setupOrg(t, false)
		now := metav1.Now()
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(
			&appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name: "srv-sec-live", Namespace: secondary.ID,
					Labels: map[string]string{core.LabelTenant: secondary.ID},
				},
				Spec: appv1alpha1.AppSpec{
					DisplayName: "sec-live",
					Type:        appv1alpha1.TypeWebService,
					Hosts:       append(makeHosts("d", 25), "www.d-0.acme.test", "www.d-1.acme.test"),
					HostRedirects: map[string]string{
						"www.d-0.acme.test": "d-0.acme.test",
						"www.d-1.acme.test": "d-1.acme.test",
					},
				},
			},
			&appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{
					Name: "srv-sec-deleting", Namespace: secondary.ID,
					Labels:            map[string]string{core.LabelTenant: secondary.ID},
					DeletionTimestamp: &now,
					Finalizers:        []string{"bex.co/test"},
				},
				Spec: appv1alpha1.AppSpec{
					DisplayName: "sec-deleting",
					Type:        appv1alpha1.TypeWebService,
					Hosts:       makeHosts("gone", 10),
				},
			},
		).Build()

		got, err := svc.PlanChangeEffects(ctxAs("user-a"), primary.ID, store.PlanScale)
		if err != nil {
			t.Fatalf("PlanChangeEffects: %v", err)
		}
		if e, found := customDomainsEffect(got); found {
			t.Fatalf("25 non-redirect + 2 redirect + deleting app must not emit custom_domains_metered, got %+v", e)
		}

		// Adding one real non-redirect domain on the secondary tips it to 26.
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).WithRuntimeObjects(&appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{
				Name: "srv-sec-live", Namespace: secondary.ID,
				Labels: map[string]string{core.LabelTenant: secondary.ID},
			},
			Spec: appv1alpha1.AppSpec{
				DisplayName: "sec-live",
				Type:        appv1alpha1.TypeWebService,
				Hosts:       makeHosts("d", 26),
			},
		}).Build()

		got, err = svc.PlanChangeEffects(ctxAs("user-a"), primary.ID, store.PlanScale)
		if err != nil {
			t.Fatalf("PlanChangeEffects (26): %v", err)
		}
		e, found := customDomainsEffect(got)
		if !found {
			t.Fatalf("expected custom_domains_metered for 26 secondary domains, got %+v", got)
		}
		want := PlanChangeEffect{Kind: EffectCustomDomainsMetered, Items: []string{"beta"}, From: 26, To: 25}
		if !reflect.DeepEqual(e, want) {
			t.Fatalf("effect = %+v, want %+v", e, want)
		}
	})
}

// orgEffectsStore is an org's store with a verified custom domain count per
// workspace, which counts the reads of the org's workspaces.
type orgEffectsStore struct {
	*downgradeOrgFakeStore
	domains        map[string]int
	workspaceReads int
}

func (f *orgEffectsStore) CountedCustomDomains(_ context.Context, _ time.Time, workspaceID string) ([]store.CustomDomainUsage, error) {
	return []store.CustomDomainUsage{{WorkspaceID: workspaceID, VerifiedAt: make([]time.Time, f.domains[workspaceID])}}, nil
}

func (f *orgEffectsStore) ListOrganizationWorkspaces(ctx context.Context, orgID string) ([]store.Tenant, error) {
	f.workspaceReads++
	return f.downgradeOrgFakeStore.ListOrganizationWorkspaces(ctx, orgID)
}

// What a plan change does to an org is read by whoever may make the change: an
// Owner, by session, bex CLI and API key, or the primary's Admin in an org with
// no Owner. Any other Admin of the primary is refused as the change refuses
// them, before the org's workspaces are read.
func TestPlanChangeEffectsOnAnOrganizationAreItsOwners(t *testing.T) {
	credentials := map[string]func(subject string) context.Context{
		"session": ctxAs,
		"bex CLI": asPlatformClient,
		"API key": func(subject string) context.Context { return ctxAsMachine("key-" + subject) },
	}
	// user-a's org, whose primary user-b is an Admin of, with orgRole in the org.
	fixture := func(t *testing.T, from, ownerRole, orgRole string) (*orgEffectsStore, *Service, string) {
		t.Helper()
		st := &orgEffectsStore{downgradeOrgFakeStore: newDowngradeOrgFakeStore(), domains: map[string]int{}}
		svc := allowSvc(st, &fakeGranter{}, nil, nil)
		svc.Client = fake.NewClientBuilder().WithScheme(effectsScheme(t)).Build()
		svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
		o, primary, secondaries := seedOrgForDowngrade(t, st.downgradeOrgFakeStore, svc, from, "beta")
		st.domains[secondaries[0].ID] = 26
		st.members[primary.ID] = append(st.members[primary.ID], store.TenantMember{TenantID: primary.ID, Subject: "user-b", Role: "admin"})
		st.orgMembers[o.ID] = []store.OrganizationMember{
			{OrganizationID: o.ID, Subject: "user-a", Role: ownerRole},
			{OrganizationID: o.ID, Subject: "user-b", Role: orgRole},
		}
		for _, subject := range []string{"user-a", "user-b"} {
			bindAPIKey(svc.Base, st.fakeStore, primary.ID, "key-"+subject, subject)
		}
		return st, svc, primary.ID
	}
	for _, change := range []struct {
		from, to string
		want     PlanChangeEffect
	}{
		{store.PlanEnterprise, store.PlanScale, PlanChangeEffect{Kind: EffectCustomDomainsMetered, Items: []string{"beta"}, From: 26, To: 25}},
		{store.PlanEnterprise, store.PlanPro, PlanChangeEffect{Kind: EffectOrganizationRemoved, Items: []string{}}},
		{store.PlanScale, store.PlanPro, PlanChangeEffect{Kind: EffectOrganizationRemoved, Items: []string{}}},
	} {
		reads := func(t *testing.T, svc *Service, ctx context.Context, primary string) {
			t.Helper()
			got, err := svc.PlanChangeEffects(ctx, primary, change.to)
			if err != nil || !slices.ContainsFunc(got, func(e PlanChangeEffect) bool { return reflect.DeepEqual(e, change.want) }) {
				t.Fatalf("effects = %+v, %v, want them with %+v", got, err, change.want)
			}
		}
		for credential, as := range credentials {
			for _, role := range []string{store.OrgRoleGuest, store.OrgRoleMember} {
				t.Run(change.from+" to "+change.to+" by "+credential+" of a "+role, func(t *testing.T) {
					st, svc, primary := fixture(t, change.from, store.OrgRoleOwner, role)
					got, err := svc.PlanChangeEffects(as("user-b"), primary, change.to)
					if !isCoded(err, core.ErrForbidden, core.CodeOrganizationPlanOwnerRequired) || got != nil {
						t.Fatalf("effects = %+v, %v, want %s", got, err, core.CodeOrganizationPlanOwnerRequired)
					}
					if st.workspaceReads != 0 {
						t.Fatalf("a refused read listed the org's workspaces %d time(s)", st.workspaceReads)
					}
				})
			}
			t.Run(change.from+" to "+change.to+" by "+credential+" of an Owner", func(t *testing.T) {
				_, svc, primary := fixture(t, change.from, store.OrgRoleOwner, store.OrgRoleMember)
				reads(t, svc, as("user-a"), primary)
			})
			t.Run(change.from+" to "+change.to+" by "+credential+" with no Owner", func(t *testing.T) {
				_, svc, primary := fixture(t, change.from, store.OrgRoleMember, store.OrgRoleMember)
				reads(t, svc, as("user-b"), primary)
			})
		}
	}
}
