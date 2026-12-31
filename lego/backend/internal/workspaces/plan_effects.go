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
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// plan_effects.go answers what moving a workspace to a lower plan actually
// changes for it (w3/165): what the confirmation page
// (/billing/update-plan-confirm) lists under "To initiate the changes to your
// plan, including:" before the typed sudo phrase, matching Render's warning
// builder (docs/render-artifacts/workspace-plan-change.md § Confirmation).
// Every effect is derived from the same core plan rules and workspace state
// bex-api enforces (UpdateTenantPlan, DissolveOrganization, core plan gates,
// retention windows, kept builds), so the dashboard never guesses.

const (
	EffectOrganizationRemoved          = "organization_removed"
	EffectOrganizationLoginEnforcement = "organization_login_enforcement"
	EffectLoginEnforcement             = "login_enforcement"
	EffectPITRRetention                = "pitr_retention"
	EffectLogsMetricsRetention         = "logs_metrics_retention"
	EffectKeptBuilds                   = "kept_builds"
	EffectAutoscaling                  = "autoscaling"
	EffectWebhooks                     = "webhooks"
	EffectRequestLogsAndMetrics        = "request_logs_and_metrics"
	EffectAuditLogs                    = "audit_logs"
	EffectManagedOIDC                  = "managed_oidc"
	EffectBillingEmailReset            = "billing_email_reset"
	EffectCustomDomainsMetered         = "custom_domains_metered"
	EffectAgentIdleTimeout             = "agent_idle_timeout"
)

// PlanChangeEffect is one effect moving a workspace to a lower plan applies.
type PlanChangeEffect struct {
	// Kind identifies the effect so the dashboard draws it in the caller's
	// language, in Render's words where Render has them.
	Kind string `json:"kind"`
	// Items names the workspace resources affected when the effect depends on
	// specific ones (services with autoscaling, databases with PITR, webhooks,
	// services mounting Managed OIDC); empty for workspace-wide effects.
	Items []string `json:"items"`
	// From and To carry the numeric before/after values when the effect narrows
	// a window, count, or cap (days for PITR and logs/metrics, kept builds,
	// webhook destination cap, or current vs included custom domains); 0 when
	// not applicable.
	From int `json:"from,omitempty"`
	To   int `json:"to,omitempty"`
}

// LoginEnforcementItemTwoFactor and LoginEnforcementItemGoogleLogin are the
// stable identifiers a login_enforcement effect carries in Items for each
// workspace login requirement the downgrade disables (w3/165 follow-up): the
// dashboard maps them to the caller's language. They name the requirement,
// not a resource, and sort two-factor first.
const (
	LoginEnforcementItemTwoFactor   = "two-factor"
	LoginEnforcementItemGoogleLogin = "google"
)

// planEffectWebhookStore reads a workspace's webhook endpoints (*store.PGStore).
type planEffectWebhookStore interface {
	ListWebhookEndpoints(ctx context.Context, tenantIDs []string, afterAt time.Time, afterKey string, limit int) ([]store.WebhookEndpoint, error)
}

// planEffectDomainStore counts a workspace's verified custom domains
// (*store.PGStore): the same seam the meter and the Billing page read.
type planEffectDomainStore interface {
	CountedCustomDomains(ctx context.Context, before time.Time, workspaceID string) ([]store.CustomDomainUsage, error)
}

// PlanChangeEffects lists each effect moving workspace id to plan applies to
// this workspace: empty for an upgrade or the same plan. On an org's primary
// they are the org's too, so whoever may not change its plan is refused as
// ChangePlan refuses them. Admin only and GraphQL-only, like ChangePlan and
// PlanChangeBlockers.
func (s *Service) PlanChangeEffects(ctx context.Context, id, plan string) ([]PlanChangeEffect, error) {
	id, err := s.AuthorizeWorkspace(ctx, core.RelCanManage, id)
	if err != nil {
		return nil, err
	}
	t, plan, err := s.planChangeTenant(ctx, id, plan)
	if err != nil {
		return nil, err
	}
	var orgs OrganizationStore
	var org *store.Organization
	if orgStore, ok := s.organizations(); ok && t.OrganizationID != "" {
		caller, err := s.planCallerSubject(ctx)
		if err != nil {
			return nil, err
		}
		o, err := ownedPlanOrganization(ctx, orgStore, t, caller)
		if err != nil {
			return nil, err
		}
		orgs, org = orgStore, &o
	}
	effects := []PlanChangeEffect{}
	if !core.PlanDowngrade(t.Plan, plan) {
		return effects, nil
	}

	usage, err := s.planEffectUsage(ctx, id, t.Plan, plan)
	if err != nil {
		return nil, err
	}

	if org != nil && !core.OrganizationPlan(plan) {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectOrganizationRemoved,
			Items: []string{},
		})
		if org.RequireTwoFactor || org.LoginMethods != 0 {
			effects = append(effects, PlanChangeEffect{
				Kind:  EffectOrganizationLoginEnforcement,
				Items: []string{},
			})
		}
	}

	// A downgrade below Pro disables the workspace's own login enforcement
	// (Render lists "2FA and Google login enforcement disabled"): the plan
	// write clears the flags, so the confirmation names each requirement it
	// drops. An org primary's own flags are judged the same way — the org
	// row's enforcement is the organization_login_enforcement effect above.
	var droppedLogin []string
	if !core.PlanAllows(plan, core.FeatureTwoFactorEnforcement) && t.RequireTwoFactor {
		droppedLogin = append(droppedLogin, LoginEnforcementItemTwoFactor)
	}
	if !core.PlanAllows(plan, core.FeatureGoogleLoginEnforcement) && t.RequireGoogleLogin {
		droppedLogin = append(droppedLogin, LoginEnforcementItemGoogleLogin)
	}
	if len(droppedLogin) > 0 {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectLoginEnforcement,
			Items: droppedLogin,
		})
	}

	const day = 24 * time.Hour
	if fromPITR, toPITR := core.PITRRetention(t.Plan), core.PITRRetention(plan); fromPITR > toPITR {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectPITRRetention,
			Items: nonNilStrings(usage.pitrDatabases),
			From:  int(fromPITR / day),
			To:    int(toPITR / day),
		})
	}

	if fromLogs, toLogs := core.LogRetention(t.Plan), core.LogRetention(plan); fromLogs > toLogs {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectLogsMetricsRetention,
			Items: []string{},
			From:  int(fromLogs / day),
			To:    int(toLogs / day),
		})
	}

	if fromBuilds, okFrom := core.KeptBuilds(t.Plan); okFrom {
		if toBuilds, okTo := core.KeptBuilds(plan); okTo && fromBuilds > toBuilds {
			effects = append(effects, PlanChangeEffect{
				Kind:  EffectKeptBuilds,
				Items: []string{},
				From:  fromBuilds,
				To:    toBuilds,
			})
		}
	}

	if core.PlanAllows(t.Plan, core.FeatureAutoscaling) && !core.PlanAllows(plan, core.FeatureAutoscaling) {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectAutoscaling,
			Items: nonNilStrings(usage.autoscaledServices),
		})
	}

	if fromCap, toCap := core.WebhookDestinationLimit(t.Plan), core.WebhookDestinationLimit(plan); fromCap > toCap {
		affected := []string{}
		if len(usage.webhooks) > toCap {
			affected = usage.webhooks
		}
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectWebhooks,
			Items: affected,
			From:  fromCap,
			To:    toCap,
		})
	}

	if core.PlanAllows(t.Plan, core.FeatureRequestLogs) && !core.PlanAllows(plan, core.FeatureRequestLogs) {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectRequestLogsAndMetrics,
			Items: []string{},
		})
	}

	if core.PlanAllows(t.Plan, core.FeatureAuditLogs) && !core.PlanAllows(plan, core.FeatureAuditLogs) {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectAuditLogs,
			Items: []string{},
		})
	}

	if core.PlanAllows(t.Plan, core.FeatureManagedOIDC) && !core.PlanAllows(plan, core.FeatureManagedOIDC) && len(usage.oidcServices) > 0 {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectManagedOIDC,
			Items: usage.oidcServices,
		})
	}

	if plan == store.PlanHobby && usage.hasCustomBillingEmail {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectBillingEmailReset,
			Items: []string{},
		})
	}

	if included, unlimited := core.IncludedCustomDomains(plan); !unlimited {
		if org != nil && core.OrganizationPlan(plan) {
			effect, ok, err := s.orgCustomDomainsMeteredEffect(ctx, orgs, org.ID, t, usage.customDomainCount, included)
			if err != nil {
				return nil, err
			}
			if ok {
				effects = append(effects, effect)
			}
		} else if usage.customDomainCount > included {
			effects = append(effects, PlanChangeEffect{
				Kind:  EffectCustomDomainsMetered,
				Items: []string{},
				From:  usage.customDomainCount,
				To:    included,
			})
		}
	}

	if core.PlanAllows(t.Plan, core.FeatureAgentIdleTimeout) && !core.PlanAllows(plan, core.FeatureAgentIdleTimeout) {
		effects = append(effects, PlanChangeEffect{
			Kind:  EffectAgentIdleTimeout,
			Items: []string{},
		})
	}

	return effects, nil
}

type planEffectUsageData struct {
	autoscaledServices    []string
	oidcServices          []string
	pitrDatabases         []string
	webhooks              []string
	customDomainCount     int
	hasCustomBillingEmail bool
}

func (s *Service) planEffectUsage(ctx context.Context, workspaceID, fromPlan, toPlan string) (planEffectUsageData, error) {
	var u planEffectUsageData
	if s.Client != nil {
		var apps appv1alpha1.AppList
		if err := s.ListByTenant(ctx, &apps, workspaceID); err != nil {
			return u, fmt.Errorf("listing services: %w", err)
		}
		for _, a := range core.ServiceApps(apps.Items) {
			if !a.DeletionTimestamp.IsZero() {
				continue
			}
			name := core.DisplayedAppName(&a)
			if a.Spec.Autoscaling != nil && a.Spec.Autoscaling.Enabled {
				u.autoscaledServices = append(u.autoscaledServices, name)
			}
			if a.Status.ManagedOIDC != nil && len(a.Status.ManagedOIDC.Mounted()) > 0 {
				u.oidcServices = append(u.oidcServices, name)
			}
			u.customDomainCount += specBillableCustomDomainCount(&a)
		}
		slices.Sort(u.autoscaledServices)
		slices.Sort(u.oidcServices)

		if core.PITRRetention(fromPlan) > core.PITRRetention(toPlan) {
			var dbs appv1alpha1.DatabaseList
			if err := s.ListByTenant(ctx, &dbs, workspaceID); err != nil {
				return u, fmt.Errorf("listing databases: %w", err)
			}
			for _, d := range dbs.Items {
				if !d.DeletionTimestamp.IsZero() {
					continue
				}
				if d.Status.BackupsEnabled || core.PaidPlan(d.Spec.Plan) {
					u.pitrDatabases = append(u.pitrDatabases, cmp.Or(d.Spec.Name, d.Name))
				}
			}
			slices.Sort(u.pitrDatabases)
		}
	}

	// The meter bills verified domains only (store.CountedCustomDomains:
	// an unverified claim never routes), and the Billing page reads the
	// same seam: where the store answers, the confirmation's From is that
	// count, so the three agree. A store predating the seam keeps the
	// spec count above. The read runs only when the target plan meters,
	// since its answer is unused otherwise.
	if st, ok := s.Store.(planEffectDomainStore); ok {
		if _, unlimited := core.IncludedCustomDomains(toPlan); !unlimited {
			counted, err := countedCustomDomainTotal(ctx, st, workspaceID)
			if err != nil {
				return u, err
			}
			u.customDomainCount = counted
		}
	}

	if core.WebhookDestinationLimit(fromPlan) > core.WebhookDestinationLimit(toPlan) {
		if st, ok := s.Store.(planEffectWebhookStore); ok {
			eps, err := st.ListWebhookEndpoints(ctx, []string{workspaceID}, time.Time{}, "", store.MaxWebhookEndpointsPerWorkspace)
			if err != nil {
				return u, mapStoreErr(err)
			}
			for _, ep := range eps {
				u.webhooks = append(u.webhooks, ep.Name)
			}
			slices.Sort(u.webhooks)
		}
	}

	if toPlan == store.PlanHobby {
		if st, ok := s.Store.(BillingEmailStore); ok {
			_, storedEmail, err := st.WorkspaceBillingEmail(ctx, workspaceID)
			if err != nil {
				return u, mapStoreErr(err)
			}
			u.hasCustomBillingEmail = storedEmail != ""
		}
	}

	return u, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// specBillableCustomDomainCount counts the custom domains on a's spec that
// bill toward the workspace's included allowance (storeless fallback, matching
// store.CountedCustomDomains's redirect_for_name IS NULL rule): auto-added
// www/apex redirect siblings in a.Spec.HostRedirects are excluded.
func specBillableCustomDomainCount(a *appv1alpha1.App) int {
	hosts := core.AppCustomDomains(a)
	if len(hosts) == 0 || len(a.Spec.HostRedirects) == 0 {
		return len(hosts)
	}
	redirects := make(map[string]struct{}, len(a.Spec.HostRedirects))
	for h := range a.Spec.HostRedirects {
		if norm := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), ".")); norm != "" {
			redirects[norm] = struct{}{}
		}
	}
	count := 0
	for _, h := range hosts {
		if _, isRedirect := redirects[h]; !isRedirect {
			count++
		}
	}
	return count
}

func countedCustomDomainTotal(ctx context.Context, st planEffectDomainStore, workspaceID string) (int, error) {
	counted, err := st.CountedCustomDomains(ctx, time.Now(), workspaceID)
	if err != nil {
		return 0, mapStoreErr(err)
	}
	total := 0
	for _, ws := range counted {
		total += len(ws.VerifiedAt)
	}
	return total, nil
}

func (s *Service) workspaceCustomDomainCount(ctx context.Context, workspaceID string) (int, error) {
	if st, ok := s.Store.(planEffectDomainStore); ok {
		return countedCustomDomainTotal(ctx, st, workspaceID)
	}
	if s.Client == nil {
		return 0, nil
	}
	var apps appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &apps, workspaceID); err != nil {
		return 0, fmt.Errorf("listing services: %w", err)
	}
	total := 0
	for _, a := range core.ServiceApps(apps.Items) {
		if !a.DeletionTimestamp.IsZero() {
			continue
		}
		total += specBillableCustomDomainCount(&a)
	}
	return total, nil
}

// orgCustomDomainsMeteredEffect evaluates every workspace in orgID against
// included when an Enterprise -> Scale downgrade keeps the organization and
// narrows every org workspace from unlimited custom domains to Scale's 25.
// Items stays empty when only the primary workspace exceeds included so
// single-workspace callers keep their copy, and carries sorted affected
// workspace labels whenever any secondary workspace is affected.
func (s *Service) orgCustomDomainsMeteredEffect(
	ctx context.Context, orgs OrganizationStore, orgID string,
	primary store.Tenant, primaryCount, included int,
) (PlanChangeEffect, bool, error) {
	orgWorkspaces, err := orgs.ListOrganizationWorkspaces(ctx, orgID)
	if err != nil {
		return PlanChangeEffect{}, false, mapStoreErr(err)
	}
	var affected []string
	totalDomains := 0
	sawPrimary := false
	onlyPrimary := true
	for _, w := range orgWorkspaces {
		var n int
		if w.ID == primary.ID {
			sawPrimary = true
			n = primaryCount
		} else {
			n, err = s.workspaceCustomDomainCount(ctx, w.ID)
			if err != nil {
				return PlanChangeEffect{}, false, err
			}
		}
		if n > included {
			affected = append(affected, w.Label())
			totalDomains += n
			if w.ID != primary.ID {
				onlyPrimary = false
			}
		}
	}
	if !sawPrimary && primaryCount > included {
		affected = append(affected, primary.Label())
		totalDomains += primaryCount
	}
	if len(affected) == 0 {
		return PlanChangeEffect{}, false, nil
	}
	items := []string{}
	if !onlyPrimary {
		slices.Sort(affected)
		items = affected
	}
	return PlanChangeEffect{
		Kind:  EffectCustomDomainsMetered,
		Items: items,
		From:  totalDomains,
		To:    included,
	}, true, nil
}

var planChangeEffectGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "WorkspacePlanChangeEffect",
	Description: "One effect moving a workspace to a lower plan applies: listed on the downgrade confirmation before the typed phrase.", // w3/165
	Fields: graphql.Fields{
		"kind": gqlutil.ReqStrField(func(e PlanChangeEffect) any { return e.Kind }),
		"items": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
			func(e PlanChangeEffect) any { return e.Items }),
		"from": gqlutil.Typed(graphql.Int, func(e PlanChangeEffect) any {
			if e.From == 0 {
				return nil
			}
			return e.From
		}),
		"to": gqlutil.Typed(graphql.Int, func(e PlanChangeEffect) any {
			if e.From == 0 && e.To == 0 {
				return nil
			}
			return e.To
		}),
	},
})

// planChangeEffectsField is the workspacePlanChangeEffects query: admin only
// and GraphQL-only, like changeWorkspacePlan and workspacePlanChangeBlockers.
func (s *Service) planChangeEffectsField() *graphql.Field {
	return &graphql.Field{
		Type:        graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(planChangeEffectGQLType))),
		Description: "What moving the workspace to plan changes for it (empty on an upgrade or the same plan; admin only, and an Owner of the workspace's organization when that has one).",
		Args: graphql.FieldConfigArgument{
			"id":   gqlutil.ReqArg(graphql.String),
			"plan": gqlutil.ReqArg(graphql.String),
		},
		Resolve: func(p graphql.ResolveParams) (any, error) {
			return s.PlanChangeEffects(p.Context, p.Args["id"].(string), p.Args["plan"].(string))
		},
	}
}
