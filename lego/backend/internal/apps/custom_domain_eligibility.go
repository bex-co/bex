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

package apps

import (
	"context"
	"errors"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	"github.com/bex-co/bex/lego/backend/internal/pricing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// custom_domain_eligibility.go holds the reads behind Render's Custom Domains
// section (w4/m967): customDomainCountsByService, the workspace's services
// with custom domains and how many each counts, and owner(ownerId), whose
// customDomainCreateEligibility says whether the next add would pass the
// billing gates and whose usage.customDomains is the count against the plan's
// included domains. They count as the meter counts (customDomainAllowance)
// and decide with the gates the add runs (RequireBillingMutation, then
// requireNewDomainsPayment), so the answer and the add never disagree.

// The reasons customDomainCreateEligibility gives, with Render's names. Render
// also has LIMIT_REACHED, which bex never answers: no plan caps custom
// domains.
const (
	CustomDomainInsufficientPermission = "INSUFFICIENT_PERMISSION"
	CustomDomainBillingBlocked         = "BILLING_BLOCKED"
	CustomDomainPaymentMethodRequired  = "PAYMENT_METHOD_REQUIRED"
)

// customDomainInsufficientPermissionMessage is Render's copy for the refusal
// (its dashboard bundle).
const customDomainInsufficientPermissionMessage = "You don't have permission to add custom domains to this workspace."

// CustomDomainCreateEligibility is whether one more custom domain may be added
// now. Reason and Message are empty when Allowed; Message is the refusal the
// add itself would return.
type CustomDomainCreateEligibility struct {
	Allowed bool
	Reason  string
	Message string
}

// CustomDomainUsage is owner.usage.customDomains: the domains that count now
// against the plan's included count, and what each one beyond it costs a
// month ("0.175"), "" while the custom-domain meter is held and nothing is
// charged.
type CustomDomainUsage struct {
	Used, Limit    int
	IsUnlimited    bool
	MonthlyCostUSD string
}

// CustomDomainServiceCount is one row of customDomainCountsByService.
type CustomDomainServiceCount struct {
	Count   int
	Service CustomDomainCountedService
}

// CustomDomainCountedService names the service a count belongs to, as Render
// links it (id, name and its URL's type).
type CustomDomainCountedService struct {
	ID, Name, UserFacingTypeSlug string
}

// Owner is Render's owner(ownerId) as far as bex answers it: the workspace,
// authorized for services.view, whose custom-domain fields resolve on demand.
type Owner struct {
	ID  string
	svc *Service
}

// customDomainServiceCounter is the store seam behind
// customDomainCountsByService (*store.PGStore).
type customDomainServiceCounter interface {
	CustomDomainCountsByService(ctx context.Context, workspaceID string) ([]store.ServiceCustomDomains, error)
}

// Owner authorizes a read of the workspace ownerID names, as a service list
// is authorized.
func (s *Service) Owner(ctx context.Context, ownerID string) (Owner, error) {
	workspace, err := s.AuthorizeWorkspace(ctx, core.RelCanView, ownerID)
	if err != nil {
		return Owner{}, err
	}
	return Owner{ID: workspace, svc: s}, nil
}

// customDomainCreateEligibility asks the gates an add runs, in the add's
// order, without writing: the caller's permission to add (the add's
// can_create, narrowed by a key's services.manage), billing enforcement, then the payment method
// an add past the plan's included domains needs while the meter is live.
func (s *Service) customDomainCreateEligibility(ctx context.Context, workspace string) (CustomDomainCreateEligibility, error) {
	refusal := func(reason string, err error) CustomDomainCreateEligibility {
		return CustomDomainCreateEligibility{Reason: reason, Message: err.Error()}
	}
	// A probe, not a verb gate: a caller who may not add is told so as a
	// refusal and no denial is audited; an unanswerable check is an error.
	switch d := s.KeyGrantIntersector(ctx)(s.CanDecisionOn(ctx, core.RelCanCreate, core.WorkspaceObject(workspace)), core.KeyServicesManage); d.Outcome {
	case core.DecisionAllowed:
	case core.DecisionDenied:
		return refusal(CustomDomainInsufficientPermission, errors.New(customDomainInsufficientPermissionMessage)), nil
	default:
		return CustomDomainCreateEligibility{}, core.ErrAuthzUnavailable
	}
	if err := s.RequireBillingMutation(ctx, workspace); err != nil {
		if errors.Is(err, core.ErrBillingEnforced) {
			return refusal(CustomDomainBillingBlocked, err), nil
		}
		return CustomDomainCreateEligibility{}, err
	}
	if err := s.requireNewDomainsPayment(ctx, workspace, 1, 0); err != nil {
		if errors.Is(err, core.ErrPaymentRequired) {
			return refusal(CustomDomainPaymentMethodRequired, err), nil
		}
		return CustomDomainCreateEligibility{}, err
	}
	return CustomDomainCreateEligibility{Allowed: true}, nil
}

// customDomainUsage is workspace's custom domains against its plan; nil where
// no plan applies.
func (s *Service) customDomainUsage(ctx context.Context, workspace string) (*CustomDomainUsage, error) {
	allowance, ok, err := s.customDomainAllowance(ctx, workspace)
	if err != nil || !ok {
		return nil, err
	}
	out := &CustomDomainUsage{Used: allowance.Used, Limit: allowance.Included, IsUnlimited: allowance.Unlimited}
	if s.CustomDomainMeter && !allowance.Unlimited {
		out.MonthlyCostUSD = pricing.Default.CustomDomainMonthlyUSD()
	}
	return out, nil
}

// CustomDomainCountsByService lists the services of the workspace ownerID
// names that have custom domains counting now, with how many each counts, the
// most first, at most limit of them (all when limit is 0). The counts sum to
// usage.customDomains.used. A service whose App is not found (mid-create or
// mid-delete) cannot be named and is left out.
func (s *Service) CustomDomainCountsByService(ctx context.Context, ownerID string, limit int) ([]CustomDomainServiceCount, error) {
	workspace, err := s.authorizeDomainCountsList(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	return s.listDomainCountsFetched(ctx, workspace, limit)
}

// authorizeDomainCountsList is the per-service domain-counts head: it
// authorizes can_view on the workspace before the limit is judged, returning
// the resolved workspace the fetched tail reads. The adapter runs it before
// judging the limit so an unauthorized caller reads the authz refusal, never
// the limit's 400. The verb is explicit so the path audits as the
// CustomDomainCountsByService call recorded.
func (s *Service) authorizeDomainCountsList(ctx context.Context, ownerID string) (string, error) {
	return s.AuthorizeWorkspaceAs(ctx, "apps.CustomDomainCountsByService", core.RelCanView, ownerID)
}

// listDomainCountsFetched counts the custom domains of an already-authorized
// workspace: CustomDomainCountsByService for a caller the adapter already
// authorized (authorizeDomainCountsList).
func (s *Service) listDomainCountsFetched(ctx context.Context, workspace string, limit int) ([]CustomDomainServiceCount, error) {
	out := []CustomDomainServiceCount{}
	counter, ok := s.Store.(customDomainServiceCounter)
	if !ok {
		return out, nil
	}
	rows, err := counter.CustomDomainCountsByService(ctx, workspace)
	if err != nil || len(rows) == 0 {
		return out, err
	}
	var list appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &list, workspace); err != nil {
		return nil, err
	}
	services := core.ServiceApps(list.Items)
	byID := make(map[string]*appv1alpha1.App, len(services))
	for i := range services {
		if id := managedAppID(&services[i]); id != "" {
			byID[id] = &services[i]
		}
	}
	for _, row := range rows {
		app, ok := byID[row.AppID]
		if !ok {
			continue
		}
		out = append(out, CustomDomainServiceCount{Count: row.Count, Service: CustomDomainCountedService{
			ID: core.AppPublicID(app), Name: core.DisplayedAppName(app), UserFacingTypeSlug: renderenv.ServiceTypeOf(app.Spec.Type),
		}})
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

var customDomainCountedServiceGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CustomDomainCountedService",
	Fields: graphql.Fields{
		"id":                 gqlutil.ReqStrField(func(v CustomDomainCountedService) any { return v.ID }),
		"name":               gqlutil.ReqStrField(func(v CustomDomainCountedService) any { return v.Name }),
		"userFacingTypeSlug": gqlutil.ReqStrField(func(v CustomDomainCountedService) any { return v.UserFacingTypeSlug }),
	},
})

var customDomainServiceCountGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CustomDomainServiceCount",
	Fields: graphql.Fields{
		"count":   gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v CustomDomainServiceCount) any { return v.Count }),
		"service": gqlutil.Typed(graphql.NewNonNull(customDomainCountedServiceGQLType), func(v CustomDomainServiceCount) any { return v.Service }),
	},
})

var customDomainCreateEligibilityReasonGQLType = graphql.NewEnum(graphql.EnumConfig{
	Name: "CustomDomainCreateEligibilityReason",
	Values: graphql.EnumValueConfigMap{
		CustomDomainInsufficientPermission: &graphql.EnumValueConfig{Value: CustomDomainInsufficientPermission},
		CustomDomainBillingBlocked:         &graphql.EnumValueConfig{Value: CustomDomainBillingBlocked},
		CustomDomainPaymentMethodRequired:  &graphql.EnumValueConfig{Value: CustomDomainPaymentMethodRequired},
	},
})

var customDomainCreateEligibilityGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "CustomDomainCreateEligibility",
	Fields: graphql.Fields{
		"allowed": gqlutil.ReqBoolField(func(v CustomDomainCreateEligibility) any { return v.Allowed }),
		"reason": gqlutil.Typed(customDomainCreateEligibilityReasonGQLType, func(v CustomDomainCreateEligibility) any {
			if v.Reason == "" {
				return nil
			}
			return v.Reason
		}),
		"message": gqlutil.OptionalStrField(func(v CustomDomainCreateEligibility) any { return v.Message }),
	},
})

var ownerCustomDomainUsageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OwnerCustomDomainUsage",
	Fields: graphql.Fields{
		"used":        gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v CustomDomainUsage) any { return v.Used }),
		"limit":       gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v CustomDomainUsage) any { return v.Limit }),
		"isUnlimited": gqlutil.ReqBoolField(func(v CustomDomainUsage) any { return v.IsUnlimited }),
		// monthlyCostUsd is a bex addition: Render's dashboard prices the
		// domains beyond the limit from its own plan catalogue.
		"monthlyCostUsd": gqlutil.OptionalStrField(func(v CustomDomainUsage) any { return v.MonthlyCostUSD }),
	},
})

var ownerUsageGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OwnerUsage",
	Fields: graphql.Fields{
		"customDomains": &graphql.Field{
			Type: ownerCustomDomainUsageGQLType,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				o, ok := p.Source.(Owner)
				if !ok {
					return nil, nil
				}
				usage, err := o.svc.customDomainUsage(p.Context, o.ID)
				if err != nil || usage == nil {
					return nil, err
				}
				return *usage, nil
			},
		},
	},
})

var ownerGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Owner",
	Fields: graphql.Fields{
		"id": gqlutil.ReqStrField(func(o Owner) any { return o.ID }),
		"customDomainCreateEligibility": &graphql.Field{
			Type: graphql.NewNonNull(customDomainCreateEligibilityGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				o, ok := p.Source.(Owner)
				if !ok {
					return nil, nil
				}
				return o.svc.customDomainCreateEligibility(p.Context, o.ID)
			},
		},
		// usage resolves its fields from the same Owner.
		"usage": &graphql.Field{
			Type:    graphql.NewNonNull(ownerUsageGQLType),
			Resolve: func(p graphql.ResolveParams) (any, error) { return p.Source, nil },
		},
	},
})

// customDomainEligibilityQueries are Render's owner(ownerId) and
// customDomainCountsByService(ownerId, limit).
func (s *Service) customDomainEligibilityQueries() graphql.Fields {
	return graphql.Fields{
		"owner": gqlutil.KeyVerb(ownerGQLType, "ownerId", s.Owner),
		"customDomainCountsByService": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(customDomainServiceCountGQLType))),
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.ReqArg(graphql.String),
				"limit":   gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize before judging the limit, like the sibling
				// lists: an unauthorized caller reads the authz refusal,
				// never the limit's 400. The As seam in the head keeps
				// the verb the service call recorded.
				workspace, err := s.authorizeDomainCountsList(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				limit, _, err := gqlutil.PageLimitRange(p.Args, core.ZeroRefused)
				if err != nil {
					return nil, err
				}
				return s.listDomainCountsFetched(p.Context, workspace, limit)
			},
		},
	}
}
