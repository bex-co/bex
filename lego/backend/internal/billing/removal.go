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

package billing

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Removing a workspace's card (docs/ADR046-payment-onboarding-and-paid-gating.md
// § 7, w10/m1209). As on Render, a workspace that runs nothing paid can take
// its card off bex, one that does is told what still bills, unbilled usage is
// charged to the card first, and no card can be added again until the 1st of
// the next month.
//
// The order is what keeps a paid resource from ending up with no card behind
// it: refuse paid intent (the lease), look at what bills, settle, look again,
// detach. The settle's Stripe calls sit between the two looks, so a create
// that passed the payment gate just before the lease has landed by the second.
// Every failure gives the lease up and leaves the card, and paid intent, as
// they were.

// PaymentMethodRemovalStore is the local state of a removal; *store.PGStore
// satisfies it.
type PaymentMethodRemovalStore interface {
	PaymentEligibilityStore
	BeginPaymentMethodRemoval(ctx context.Context, workspaceID string, until time.Time) (bool, error)
	EndPaymentMethodRemoval(ctx context.Context, workspaceID string, until time.Time) error
	RecordPaymentMethodRemoval(ctx context.Context, workspaceID string, at, lockedUntil time.Time) error
	// ListWorkspaceApps and BilledSandboxes are what bills outside the
	// cluster's App, Database and KeyValue objects: a service row whose App is
	// not projected yet, sandboxes and agent sessions.
	ListWorkspaceApps(ctx context.Context, tenantID string) ([]store.App, error)
	BilledSandboxes(ctx context.Context, workspaceID string) ([]store.BilledSandbox, error)
	CountedCustomDomains(ctx context.Context, before time.Time, workspaceID string) ([]store.CustomDomainUsage, error)
}

// PaymentMethodRemover is the Stripe side; *StripeClient satisfies it.
type PaymentMethodRemover interface {
	// AttachedPaymentMethods lists the workspace's payment methods in the order
	// to detach them, the one Stripe charges last.
	AttachedPaymentMethods(ctx context.Context, workspaceID string) ([]string, error)
	DetachPaymentMethods(ctx context.Context, workspaceID string, methods []string) error
	AuditPaymentMethodRemoval(ctx context.Context, workspaceID string, methods []string) error
}

// PaymentMethodRemoval is what RemovePaymentMethod runs on. Settler is the
// settle before delete (settle.go).
type PaymentMethodRemoval struct {
	Store   PaymentMethodRemovalStore
	Stripe  PaymentMethodRemover
	Settler interface {
		SettleWorkspace(ctx context.Context, workspaceID string) error
	}
}

const (
	// removalLease is how long a removal that dies midway keeps refusing paid
	// intent. A request ends long before it: its settle waits at most
	// DefaultSettleWait.
	removalLease = 2 * time.Minute
	// removalDetachTimeout bounds the detach and its record, which run to the
	// end even when the caller goes away: a card detached and not recorded
	// would leave the workspace reading as one that has a card.
	removalDetachTimeout = 20 * time.Second
)

// CodePaymentMethodInUse refuses removing the card of a workspace in which
// something still bills.
const CodePaymentMethodInUse = "PAYMENT_METHOD_IN_USE"

// paymentMethodInUseMessage is the sentence of Render's Remove Card dialog
// (docs/render-artifacts/payment-method-removed.md).
const paymentMethodInUseMessage = "You must have a valid card while there is an active, paid service in your workspace. " +
	"To remove your card, you must downgrade, suspend, or delete your paid services."

const (
	// paymentMethodPlanMessage refuses a workspace whose plan is all it pays for.
	paymentMethodPlanMessage = "To remove your card, change this workspace to the Hobby plan."
	// paymentMethodStorageNote says why suspending was not enough.
	paymentMethodStorageNote = " A disk, a Postgres database and a Key Value instance need the card even while suspended: delete them instead."
)

// The kinds of BilledResource beside the sandbox ones (store.BilledSandboxKind).
const (
	billedService       = "service"
	billedDisk          = "disk"
	billedPostgres      = "postgres"
	billedKeyValue      = "key_value"
	billedCustomDomains = "custom_domains"
	billedWorkspacePlan = "workspace_plan"
)

// BilledResource is one thing that keeps a workspace's card on file.
type BilledResource struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// namedInRefusal is how many resources the refusal's sentence names; its
// params list them all.
const namedInRefusal = 10

func newPaymentMethodInUseError(resources []BilledResource) *core.CodedError {
	names := make([]string, 0, namedInRefusal)
	message, note := paymentMethodPlanMessage, ""
	for _, r := range resources {
		switch r.Kind {
		case billedWorkspacePlan:
			continue
		case billedDisk, billedPostgres, billedKeyValue:
			note = paymentMethodStorageNote
		}
		message = paymentMethodInUseMessage
	}
	for i, r := range resources {
		if i == namedInRefusal {
			names = append(names, fmt.Sprintf("and %d more", len(resources)-namedInRefusal))
			break
		}
		names = append(names, fmt.Sprintf("%s (%s)", r.Name, strings.ReplaceAll(r.Kind, "_", " ")))
	}
	return core.NewConflictError(CodePaymentMethodInUse,
		message+note+" Still billed: "+strings.Join(names, ", ")+".",
		map[string]any{"resources": resources})
}

// PaymentMethodRemovalResult is what RemovePaymentMethod answers: the readiness
// that follows or, to a token without bex.read, only that the card is removed
// and when one can be added again (w36/045).
type PaymentMethodRemovalResult struct {
	// Readiness is nil for a token without bex.read: JSON leaves its members
	// out and GraphQL answers them null.
	*Readiness
	// PaymentMethodRemoved and PaymentMethodLockedUntil are Readiness's own
	// where there is one, else as the removal recorded them. Removed is then
	// false only where the workspace never had a card to remove.
	PaymentMethodRemoved     bool   `json:"paymentMethodRemoved"`
	PaymentMethodLockedUntil string `json:"paymentMethodLockedUntil,omitempty"`
}

func readinessAfterRemoval(r Readiness) PaymentMethodRemovalResult {
	return PaymentMethodRemovalResult{Readiness: &r, PaymentMethodRemoved: r.PaymentMethodRemoved, PaymentMethodLockedUntil: r.PaymentMethodLockedUntil}
}

// RemovePaymentMethod takes every payment method of the workspace off bex, or
// refuses and leaves all as it was: PAYMENT_METHOD_IN_USE while something in it
// bills, BILLING_BALANCE_DUE when its unbilled usage could not be charged, and
// the retryable BILLING_SETTLING while Stripe still counts that usage. A
// workspace whose card is gone already is answered the same way, with nothing
// charged.
func (s *Service) RemovePaymentMethod(ctx context.Context, workspaceID string) (PaymentMethodRemovalResult, error) {
	ctx, tenantID, err := s.authorize(core.WithDeferredAllowedWriteAudit(ctx), workspaceID, core.RelCanManageBilling)
	if err != nil {
		return PaymentMethodRemovalResult{}, err
	}
	// Uncached, as for Checkout and the portal.
	if err := s.AuthorizeFresh(ctx, core.RelCanManageBilling); err != nil {
		return PaymentMethodRemovalResult{}, err
	}
	if s.Removal == nil {
		return PaymentMethodRemovalResult{}, core.ErrBillingUnavailable
	}
	if err := s.removePaymentMethod(ctx, tenantID); err != nil {
		var coded *core.CodedError
		if errors.As(err, &coded) {
			return PaymentMethodRemovalResult{}, err
		}
		return PaymentMethodRemovalResult{}, core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("remove payment method of %s: %w", tenantID, err))
	}
	return s.removalResult(ctx, tenantID)
}

// removalResult reads the answer of a removal back. Status would refuse a token
// without bex.read for a card that is already gone.
func (s *Service) removalResult(ctx context.Context, workspaceID string) (PaymentMethodRemovalResult, error) {
	if id, _ := core.IdentityFrom(ctx); id.RequireCapability(core.RelCanViewBilling) == nil {
		status, err := s.Status(ctx, workspaceID)
		if err != nil {
			return PaymentMethodRemovalResult{}, err
		}
		return readinessAfterRemoval(status), nil
	}
	eligibility, err := s.Removal.Store.PaymentEligibility(ctx, workspaceID)
	if err != nil {
		return PaymentMethodRemovalResult{}, core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("payment eligibility: %w", err))
	}
	return PaymentMethodRemovalResult{PaymentMethodRemoved: eligibility.Removed, PaymentMethodLockedUntil: lockedUntil(eligibility)}, nil
}

func (s *Service) removePaymentMethod(ctx context.Context, workspaceID string) error {
	r := s.Removal
	eligibility, err := r.Store.PaymentEligibility(ctx, workspaceID)
	if err != nil {
		return err
	}
	methods, err := r.Stripe.AttachedPaymentMethods(ctx, workspaceID)
	if err != nil {
		return err
	}
	if len(methods) == 0 && (eligibility.Removed || !eligibility.Bound) {
		return nil
	}
	// Postgres keeps microseconds, and the lease is given up by its value.
	lease := time.Now().Add(removalLease).Truncate(time.Microsecond)
	taken, err := r.Store.BeginPaymentMethodRemoval(ctx, workspaceID, lease)
	if err != nil {
		return err
	}
	if !taken {
		return core.NewPaymentMethodRemovalInProgressError()
	}
	removed := false
	defer func() {
		if removed {
			return
		}
		if err := r.Store.EndPaymentMethodRemoval(context.WithoutCancel(ctx), workspaceID, lease); err != nil {
			log.Printf("billing: end the payment-method removal of %s: %v (paid intent is refused until %s)", workspaceID, err, lease.Format(time.RFC3339))
		}
	}()

	if err := s.refuseWhileBilled(ctx, workspaceID, eligibility); err != nil {
		return err
	}
	if err := r.Settler.SettleWorkspace(ctx, workspaceID); err != nil {
		return err
	}
	if err := s.refuseWhileBilled(ctx, workspaceID, eligibility); err != nil {
		return err
	}
	// Listed again: one can have been added since, in a page opened earlier.
	if methods, err = r.Stripe.AttachedPaymentMethods(ctx, workspaceID); err != nil {
		return err
	}
	now := time.Now().UTC()
	if !now.Before(lease) {
		return core.NewBillingSettlingError(workspaceID)
	}

	detachCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removalDetachTimeout)
	defer cancel()
	if err := r.Stripe.DetachPaymentMethods(detachCtx, workspaceID, methods); err != nil {
		return err
	}
	if err := r.Store.RecordPaymentMethodRemoval(detachCtx, workspaceID, now, nextMonth(now)); err != nil {
		return fmt.Errorf("record the removal: %w", err)
	}
	removed = true
	if err := r.Stripe.AuditPaymentMethodRemoval(detachCtx, workspaceID, methods); err != nil {
		log.Printf("billing: audit the payment-method removal of %s: %v", workspaceID, err)
	}
	return nil
}

// nextMonth is the 1st of the UTC month after at, when Render lets a card be
// added again after one was removed.
func nextMonth(at time.Time) time.Time {
	at = at.UTC()
	return time.Date(at.Year(), at.Month()+1, 1, 0, 0, 0, 0, time.UTC)
}

// lockedUntil is when a payment method can be added again (RFC 3339), "" when
// one can be added now.
func lockedUntil(e store.PaymentEligibility) string {
	if e.LockedUntil == nil {
		return ""
	}
	return e.LockedUntil.UTC().Format(time.RFC3339)
}

// refuseWhileBilled is PAYMENT_METHOD_IN_USE while something in the workspace
// bills. An excluded or comped workspace is never charged, so nothing in it
// needs the card. A read that fails is an error, never "nothing bills".
func (s *Service) refuseWhileBilled(ctx context.Context, workspaceID string, eligibility store.PaymentEligibility) error {
	if eligibility.Exempt() {
		return nil
	}
	resources, err := s.billedResources(ctx, workspaceID)
	if err != nil {
		return fmt.Errorf("read what bills: %w", err)
	}
	if len(resources) > 0 {
		return newPaymentMethodInUseError(resources)
	}
	return nil
}

// billedResources is everything in the workspace that bills now, or will again
// with no one starting it. Render's Remove Card dialog names running paid
// services and Postgres databases, paid Key Value instances suspended or not,
// custom domains above the included number, and a plan above Hobby. The rest
// are bex's, because bex bills them too: the disk of a suspended service, a
// suspended Postgres (its storage), sandboxes, their stored images, and active
// agent sessions.
func (s *Service) billedResources(ctx context.Context, workspaceID string) ([]BilledResource, error) {
	if s.Client == nil {
		return nil, errors.New("no cluster client")
	}
	var out []BilledResource
	plan, ok, err := s.WorkspacePlanOf(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if ok && plan != store.PlanHobby {
		out = append(out, BilledResource{Kind: billedWorkspacePlan, ID: workspaceID, Name: plan})
	}

	inWorkspace := client.MatchingLabels{core.LabelTenant: workspaceID}
	var apps appv1alpha1.AppList
	if err := s.Client.List(ctx, &apps, inWorkspace); err != nil {
		return nil, fmt.Errorf("list services: %w", err)
	}
	listed := map[string]bool{}
	services := core.ServiceApps(apps.Items)
	for i := range services {
		a := &services[i]
		id, name := core.AppPublicID(a), core.DisplayedAppName(a)
		listed[id] = true
		if a.DeletionTimestamp != nil {
			continue
		}
		if serviceBills(a) {
			out = append(out, BilledResource{Kind: billedService, ID: id, Name: name})
		} else if a.Spec.Disk != nil {
			out = append(out, BilledResource{Kind: billedDisk, ID: id, Name: name})
		}
	}
	// A create writes the service's row before its App, so one the cluster does
	// not have yet is read here.
	rows, err := s.Removal.Store.ListWorkspaceApps(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list service rows: %w", err)
	}
	for _, row := range rows {
		if !listed[row.ID] && !row.Suspended && row.Type != store.TypeBuildSource && core.PaidServicePlan(row.Type, row.Tier) {
			out = append(out, BilledResource{Kind: billedService, ID: row.ID, Name: row.Name})
		}
	}

	var databases appv1alpha1.DatabaseList
	if err := s.Client.List(ctx, &databases, inWorkspace); err != nil {
		return nil, fmt.Errorf("list Postgres databases: %w", err)
	}
	for i := range databases.Items {
		if d := &databases.Items[i]; d.DeletionTimestamp == nil && core.PaidPlan(d.Spec.Plan) {
			out = append(out, BilledResource{Kind: billedPostgres, ID: d.Name, Name: cmp.Or(d.Spec.Name, d.Name)})
		}
	}
	var keyValues appv1alpha1.KeyValueList
	if err := s.Client.List(ctx, &keyValues, inWorkspace); err != nil {
		return nil, fmt.Errorf("list Key Value instances: %w", err)
	}
	for i := range keyValues.Items {
		if kv := &keyValues.Items[i]; kv.DeletionTimestamp == nil && core.PaidPlan(kv.Spec.Plan) {
			out = append(out, BilledResource{Kind: billedKeyValue, ID: kv.Name, Name: cmp.Or(kv.Spec.Name, kv.Name)})
		}
	}

	domains, err := s.Removal.Store.CountedCustomDomains(ctx, time.Now(), workspaceID)
	if err != nil {
		return nil, fmt.Errorf("count custom domains: %w", err)
	}
	for _, usage := range domains {
		if included, unlimited := core.IncludedCustomDomains(usage.Plan); !unlimited && len(usage.VerifiedAt) > included {
			out = append(out, BilledResource{Kind: billedCustomDomains, ID: workspaceID,
				Name: fmt.Sprintf("%d custom domains, %d included", len(usage.VerifiedAt), included)})
		}
	}

	sandboxes, err := s.Removal.Store.BilledSandboxes(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for _, b := range sandboxes {
		out = append(out, BilledResource{Kind: string(b.Kind), ID: b.ID, Name: b.ID})
	}
	return out, nil
}

// serviceBills reports a paid service that runs, or that comes back without
// anyone resuming it: one only overdue-invoice enforcement suspended resumes
// when the settle pays the invoice, and one whose Resume is still rolling
// resumes when its deploy goes live.
func serviceBills(a *appv1alpha1.App) bool {
	return core.PaidService(a) && (!a.SuspensionHeldWithout(BillingEnforcementAnnotation) || a.ResumeRolling())
}

// cardLocked refuses adding a payment method while the workspace's is being
// removed, and until one can be added again after it was. The billing portal
// is refused with Checkout, because it adds cards too.
func (s *Service) cardLocked(ctx context.Context, workspaceID string) error {
	if s.Eligibility == nil {
		return nil
	}
	eligibility, err := s.Eligibility.PaymentEligibility(ctx, workspaceID)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return core.HideCause(core.ErrBillingUnavailable, fmt.Errorf("payment eligibility: %w", err))
	}
	switch {
	case eligibility.Removing:
		return core.NewPaymentMethodRemovalInProgressError()
	case eligibility.LockedUntil != nil:
		return core.NewPaymentMethodLockedError(*eligibility.LockedUntil)
	}
	return nil
}
