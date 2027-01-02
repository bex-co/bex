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
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type creationStoreFake struct {
	mu       sync.Mutex
	base     *fakeStore
	attempts map[string]store.WorkspaceCreationAttempt
}

func newCreationStoreFake(base *fakeStore) *creationStoreFake {
	return &creationStoreFake{base: base, attempts: map[string]store.WorkspaceCreationAttempt{}}
}

func (f *creationStoreFake) CreateWorkspaceCreationAttempt(_ context.Context, subject, name, plan, email string, required bool, expires time.Time) (store.WorkspaceCreationAttempt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := store.WorkspaceCreationAttempt{ID: "wca-attempt", WorkspaceID: "tea-reserved", OwnerSubject: subject, Name: name, Plan: plan, BillingEmail: email, PaymentRequired: required, State: store.WorkspaceCreationPrepared, ExpiresAt: expires}
	f.attempts[a.ID] = a
	return a, nil
}

func (f *creationStoreFake) GetWorkspaceCreationAttempt(_ context.Context, id, subject string) (store.WorkspaceCreationAttempt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.attempts[id]
	if !ok || a.OwnerSubject != subject {
		return store.WorkspaceCreationAttempt{}, store.ErrNotFound
	}
	return a, nil
}

func (f *creationStoreFake) SetWorkspaceCreationSetup(_ context.Context, id, subject, customerID, setupID string, livemode bool) (store.WorkspaceCreationAttempt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.attempts[id]
	if a.OwnerSubject != subject {
		return store.WorkspaceCreationAttempt{}, store.ErrNotFound
	}
	a.ProviderCustomerID, a.ProviderSetupIntentID, a.State = customerID, setupID, store.WorkspaceCreationSetupPending
	a.ProviderLivemode = &livemode
	f.attempts[id] = a
	return a, nil
}

func (f *creationStoreFake) MarkWorkspaceCreationSetupSucceeded(_ context.Context, id, subject, methodID string) (store.WorkspaceCreationAttempt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.attempts[id]
	if a.OwnerSubject != subject {
		return store.WorkspaceCreationAttempt{}, store.ErrNotFound
	}
	a.ProviderPaymentMethodID, a.State = methodID, store.WorkspaceCreationSetupSucceeded
	f.attempts[id] = a
	return a, nil
}

func (f *creationStoreFake) SetWorkspaceCreationSubscription(_ context.Context, id, subject, subscriptionID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.attempts[id]
	if a.OwnerSubject != subject {
		return store.ErrNotFound
	}
	a.ProviderSubscriptionID = subscriptionID
	f.attempts[id] = a
	return nil
}

func (f *creationStoreFake) FinalizeWorkspaceCreation(_ context.Context, id, subject string, _ time.Time) (store.Tenant, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.attempts[id]
	if a.OwnerSubject != subject {
		return store.Tenant{}, store.ErrNotFound
	}
	if a.State == store.WorkspaceCreationFinalized {
		return f.base.tenants[a.WorkspaceID], nil
	}
	if a.PaymentRequired && a.State != store.WorkspaceCreationSetupSucceeded {
		return store.Tenant{}, store.ErrConflict
	}
	tenant := store.Tenant{ID: a.WorkspaceID, Name: a.Name, Plan: a.Plan, CreatedAt: time.Now()}
	f.base.tenants[tenant.ID] = tenant
	f.base.members[tenant.ID] = []store.TenantMember{{TenantID: tenant.ID, Subject: subject, Role: "admin"}}
	a.State = store.WorkspaceCreationFinalized
	f.attempts[id] = a
	return tenant, nil
}

func (f *creationStoreFake) CancelWorkspaceCreationAttempt(_ context.Context, id, subject string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.attempts[id]
	if !ok || a.OwnerSubject != subject {
		return store.ErrNotFound
	}
	a.State = store.WorkspaceCreationCleanupPending
	f.attempts[id] = a
	return nil
}

type creationBillingFake struct {
	preparedWorkspace string
	verified          int
	contracted        int
	setupErr          error
	verifyErr         error
	contractErr       error
}

func (f *creationBillingFake) PrepareWorkspaceSetup(_ context.Context, _, workspaceID, _, _, _, _ string) (billing.WorkspaceSetup, error) {
	f.preparedWorkspace = workspaceID
	if f.setupErr != nil {
		return billing.WorkspaceSetup{}, f.setupErr
	}
	return billing.WorkspaceSetup{CustomerID: "cus-new", SetupIntentID: "seti-new", ClientSecret: "seti_secret", PublishableKey: "pk_test", Livemode: false}, nil
}

func (f *creationBillingFake) VerifyWorkspaceSetup(context.Context, string, string, string, string) (billing.VerifiedWorkspaceSetup, error) {
	f.verified++
	if f.verifyErr != nil {
		return billing.VerifiedWorkspaceSetup{}, f.verifyErr
	}
	return billing.VerifiedWorkspaceSetup{PaymentMethodID: "pm-new"}, nil
}

func (f *creationBillingFake) PrepareWorkspaceContract(context.Context, string, string, string, string) (string, error) {
	f.contracted++
	if f.contractErr != nil {
		return "", f.contractErr
	}
	return "sub-new", nil
}

// TestAWorkspaceCreationProviderFailureAnswersWithoutItsCause (w5/123): the
// payment setup, its resume, the verification and the contract each answer a
// provider failure as "billing integration unavailable", without the
// provider's text.
func TestAWorkspaceCreationProviderFailureAnswersWithoutItsCause(t *testing.T) {
	const cause = "stripe: account acct_1Restricted is restricted (req_9Xyz)"
	for name, fail := range map[string]func(*testing.T, *Service, *creationBillingFake) error{
		"setup": func(t *testing.T, svc *Service, provider *creationBillingFake) error {
			provider.setupErr = errors.New(cause)
			_, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "pro", "billing@example.com", "", true)
			return err
		},
		"resumed setup": func(t *testing.T, svc *Service, provider *creationBillingFake) error {
			attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "pro", "billing@example.com", "", true)
			if err != nil {
				t.Fatal(err)
			}
			provider.setupErr = errors.New(cause)
			_, err = svc.ResumeWorkspaceCreation(ctxAs("user-a"), attempt.ID)
			return err
		},
		"verification": func(t *testing.T, svc *Service, provider *creationBillingFake) error {
			attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "pro", "billing@example.com", "", true)
			if err != nil {
				t.Fatal(err)
			}
			provider.verifyErr = errors.New(cause)
			_, err = svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID)
			return err
		},
		"contract": func(t *testing.T, svc *Service, provider *creationBillingFake) error {
			attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "pro", "billing@example.com", "", true)
			if err != nil {
				t.Fatal(err)
			}
			provider.contractErr = errors.New(cause)
			_, err = svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			baseStore := newFakeStore()
			provider := &creationBillingFake{}
			svc := allowSvc(baseStore, &fakeGranter{}, &fakeRevoker{}, nil)
			svc.CreationStore = newCreationStoreFake(baseStore)
			svc.CreationBilling = provider
			svc.Payment = rejectingPaymentGate{}
			err := fail(t, svc, provider)
			if !errors.Is(err, core.ErrBillingUnavailable) || err.Error() != core.ErrBillingUnavailable.Error() {
				t.Fatalf("error = %v, want %q alone", err, core.ErrBillingUnavailable)
			}
		})
	}
}

func TestWorkspaceCreationAllModeOwnsBillingBeforeTenantExists(t *testing.T) {
	baseStore := newFakeStore()
	creationStore := newCreationStoreFake(baseStore)
	provider := &creationBillingFake{}
	svc := allowSvc(baseStore, &fakeGranter{}, &fakeRevoker{}, nil)
	svc.CreationStore = creationStore
	svc.CreationBilling = provider
	svc.Payment = rejectingPaymentGate{}
	svc.PaymentAllPlans = true

	attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "hobby", " BILLING@EXAMPLE.COM ", "", true)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if !attempt.PaymentRequired || attempt.BillingEmail != "billing@example.com" || provider.preparedWorkspace != "tea-reserved" {
		t.Fatalf("attempt = %+v provider workspace=%q", attempt, provider.preparedWorkspace)
	}
	if len(baseStore.tenants) != 0 {
		t.Fatalf("prepare exposed tenant: %v", baseStore.tenants)
	}
	if _, err := svc.ResumeWorkspaceCreation(ctxAs("user-b"), attempt.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("foreign resume = %v, want not found", err)
	}
}

// w3-routine/384: an attempt can bill somebody else, whose account may be
// deleted before it is finished. It then names no address, never the
// placeholder stored over theirs.
func TestACreationAttemptNamesNoDeletedAccount(t *testing.T) {
	creationStore := newCreationStoreFake(newFakeStore())
	svc := allowSvc(creationStore.base, &fakeGranter{}, &fakeRevoker{}, nil)
	svc.CreationStore = creationStore
	attempt, err := creationStore.CreateWorkspaceCreationAttempt(context.Background(), "user-a", "acme", "pro", "deleted-"+ids.New(ids.Owner)+"@invalid", false, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.ResumeWorkspaceCreation(ctxAs("user-a"), attempt.ID)
	if err != nil || got.ID != attempt.ID || got.BillingEmail != "" {
		t.Fatalf("resumed attempt = %+v, %v; want it with no billing email", got, err)
	}
}

func TestWorkspaceCreationFinalizationIsIdempotentAndNeverUsesCurrentWorkspace(t *testing.T) {
	baseStore := newFakeStore()
	// An existing workspace has no bearing on the new attempt.
	_, _ = baseStore.CreateWorkspace(context.Background(), "old", "hobby", "user-a")
	creationStore := newCreationStoreFake(baseStore)
	provider := &creationBillingFake{}
	granter, revoker := &fakeGranter{}, &fakeRevoker{}
	svc := allowSvc(baseStore, granter, revoker, nil)
	svc.CreationStore = creationStore
	svc.CreationBilling = provider
	svc.Payment = rejectingPaymentGate{}

	attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "new-paid", "pro", "billing@example.com", "", true)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	first, err := svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID)
	if err != nil {
		t.Fatalf("finalize: %v", err)
	}
	second, err := svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID)
	if err != nil {
		t.Fatalf("finalize replay: %v", err)
	}
	if first.ID != "tea-reserved" || second.ID != first.ID || provider.verified != 1 || provider.contracted != 1 {
		t.Fatalf("first=%+v second=%+v verify=%d contract=%d", first, second, provider.verified, provider.contracted)
	}
	if len(granter.granted) != 1 || granter.granted[0] != "tea-reserved/user:user-a" || len(revoker.revoked) != 0 {
		t.Fatalf("grants=%v revokes=%v", granter.granted, revoker.revoked)
	}
}

// A repeated finalize answers what GetWorkspace answers for the workspace the
// attempt created: the same object while the caller can read it, and the
// read's not found otherwise.
func TestARepeatedFinalizeAnswersAsTheWorkspaceReadDoes(t *testing.T) {
	ctx := ctxAs("user-a")
	for name, tc := range map[string]struct {
		change   func(st *fakeStore, fga *tupleChecker, id string) error
		readable bool
	}{
		"unchanged": {
			change:   func(*fakeStore, *tupleChecker, string) error { return nil },
			readable: true,
		},
		"no role in the workspace": {change: func(_ *fakeStore, fga *tupleChecker, id string) error {
			return fga.RevokeWorkspaceMember(ctx, id, "user:user-a", "admin")
		}},
		"workspace deleted": {change: func(st *fakeStore, _ *tupleChecker, id string) error {
			return st.DeleteTenant(ctx, id)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			st := newFakeStore()
			fga := &tupleChecker{tuples: map[string]bool{}}
			svc := allowSvc(st, fga, fga, nil)
			svc.Base.Authz = fga
			svc.CreationStore = newCreationStoreFake(st)
			// The caller acts from a workspace of their own throughout.
			home, err := st.CreateWorkspace(ctx, "home", "hobby", "user-a")
			if err != nil {
				t.Fatal(err)
			}
			fga.grant("user-a", "admin", home.ID)

			attempt, err := svc.PrepareWorkspaceCreation(ctx, "acme", "pro", "billing@example.com", "", false)
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			created, err := svc.FinalizeWorkspaceCreation(ctx, attempt.ID)
			if err != nil {
				t.Fatalf("finalize: %v", err)
			}
			if err := tc.change(st, fga, created.ID); err != nil {
				t.Fatal(err)
			}

			replay, replayErr := svc.FinalizeWorkspaceCreation(ctx, attempt.ID)
			if tc.readable {
				if replayErr != nil || !reflect.DeepEqual(replay, created) {
					t.Fatalf("repeated finalize = (%+v, %v), want the first answer %+v", replay, replayErr, created)
				}
				return
			}
			_, readErr := svc.GetWorkspace(ctx, created.ID)
			if !errors.Is(readErr, core.ErrNotFound) {
				t.Fatalf("workspace read = %v, want not found", readErr)
			}
			if !reflect.DeepEqual(replay, WorkspaceView{}) || !errors.Is(replayErr, core.ErrNotFound) || replayErr.Error() != readErr.Error() {
				t.Fatalf("repeated finalize = (%+v, %v), want the read's answer %q alone", replay, replayErr, readErr)
			}
		})
	}
}

func TestLegacyWorkspaceCreateNeverBorrowsAnotherWorkspacePayment(t *testing.T) {
	baseStore := newFakeStore()
	_, _ = baseStore.CreateWorkspace(context.Background(), "old", "hobby", "user-a")
	svc := allowSvc(baseStore, &fakeGranter{}, nil, nil)
	svc.Payment = rejectingPaymentGate{}
	if _, err := svc.Create(ctxAs("user-a"), "new-paid", "pro"); !errors.Is(err, core.ErrPaymentRequired) {
		t.Fatalf("legacy create = %v, want payment required", err)
	}
	if len(baseStore.tenants) != 1 {
		t.Fatalf("legacy create wrote a tenant: %v", baseStore.tenants)
	}
}

// unsavedCard is Stripe while the attempt's card form is open and no payment
// method has been saved in it.
type unsavedCard struct{}

func (unsavedCard) RoundTrip(req *http.Request) (*http.Response, error) {
	const metadata = `"livemode":false,"metadata":{"bex_workspace":"tea-reserved","bex_workspace_creation_attempt":"wca-attempt"}`
	body := `{"id":"seti_new","object":"setup_intent","status":"requires_payment_method","client_secret":"seti_secret","customer":{"id":"cus_new"},` + metadata + `}`
	if req.URL.Path == "/v1/customers" {
		body = `{"id":"cus_new","object":"customer","email":"billing@example.com",` + metadata + `}`
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

// A new workspace never uses another workspace's payment method, and Checkout
// needs a workspace that exists. So a create or a finalize refused for payment
// sends the caller to the New Workspace page, never to the Billing page or the
// Checkout tool. GraphQL is the one surface with either.
func TestAWorkspaceCreationRefusedForPaymentNamesTheNewWorkspacePage(t *testing.T) {
	const (
		create   = "You must enter payment information to perform this request. A new workspace needs its own payment method. Create the workspace on the New Workspace page of the bex dashboard, which asks for one."
		finalize = "You must enter payment information to perform this request. The new workspace's payment method is not saved yet. Save one under Payment Method on the New Workspace page of the bex dashboard, then create the workspace."
	)
	for name, tc := range map[string]struct {
		allPlans bool
		plan     string
		finalize bool
		want     string
	}{
		"create, paid plan":                               {plan: "pro", want: create},
		"create, Hobby where every plan needs one":        {allPlans: true, plan: "hobby", want: create},
		"finalize, paid plan":                             {plan: "pro", finalize: true, want: finalize},
		"finalize, Hobby where every plan needs one":      {allPlans: true, plan: "hobby", finalize: true, want: finalize},
		"finalize, Hobby with an optional one left unset": {plan: "hobby", finalize: true, want: finalize},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := ctxAs("user-a")
			st := newFakeStore()
			// The caller already has a workspace, whose card does not count.
			if _, err := st.CreateWorkspace(ctx, "old", "hobby", "user-a"); err != nil {
				t.Fatal(err)
			}
			svc := allowSvc(st, &fakeGranter{}, &fakeRevoker{}, nil)
			svc.CreationStore = newCreationStoreFake(st)
			svc.CreationBilling = billing.NewStripe(billing.StripeConfig{
				SecretKey: "rk_test_server", PublishableKey: "pk_test_browser", HTTPClient: &http.Client{Transport: unsavedCard{}},
			})
			svc.Payment = rejectingPaymentGate{}
			svc.PaymentAllPlans = tc.allPlans
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}

			mutation, vars := `mutation($v: String!) { createWorkspace(name: "acme", plan: $v) { id } }`, map[string]any{"v": tc.plan}
			if tc.finalize {
				attempt, err := svc.PrepareWorkspaceCreation(ctx, "acme", tc.plan, "billing@example.com", "", true)
				if err != nil {
					t.Fatalf("prepare: %v", err)
				}
				mutation, vars = `mutation($v: String!) { finalizeWorkspaceCreation(attemptId: $v) { id } }`, map[string]any{"v": attempt.ID}
			}
			res := graphql.Do(graphql.Params{Schema: schema, RequestString: mutation, VariableValues: vars, Context: ctx})

			if len(res.Errors) != 1 {
				t.Fatalf("errors = %v, want one refusal", res.Errors)
			}
			got := res.Errors[0]
			if got.Message != tc.want || strings.Contains(got.Message, "Billing page") || strings.Contains(got.Message, "create_billing_") {
				t.Errorf("message = %q, want %q", got.Message, tc.want)
			}
			// No checkoutTool, from which MCPError would offer the tool.
			if want := core.CodeExtensions(core.PaymentRequiredCode); !reflect.DeepEqual(got.Extensions, want) {
				t.Errorf("extensions = %v, want %v", got.Extensions, want)
			}
			if len(st.tenants) != 1 {
				t.Errorf("the refusal left tenants %v, want the old one alone", st.tenants)
			}
		})
	}
}

func TestWorkspaceCreationProviderFailureStaysResumable(t *testing.T) {
	baseStore := newFakeStore()
	creationStore := newCreationStoreFake(baseStore)
	provider := &creationBillingFake{verifyErr: errors.New("stripe unavailable")}
	svc := allowSvc(baseStore, &fakeGranter{}, &fakeRevoker{}, nil)
	svc.CreationStore = creationStore
	svc.CreationBilling = provider
	svc.Payment = rejectingPaymentGate{}

	attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "retry-paid", "pro", "billing@example.com", "", true)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	if _, err := svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID); !errors.Is(err, core.ErrBillingUnavailable) {
		t.Fatalf("finalize provider failure = %v, want billing unavailable", err)
	}
	if len(baseStore.tenants) != 0 || creationStore.attempts[attempt.ID].State != store.WorkspaceCreationSetupPending {
		t.Fatalf("provider failure exposed tenant or lost retry state: tenants=%v attempt=%+v", baseStore.tenants, creationStore.attempts[attempt.ID])
	}
}

// TestAHobbyBillingEmailMustBeTheAccountEmail (w5/145): the Hobby check reads
// the account's address through the batched email read, refuses another
// address and takes the account's own.
func TestAHobbyBillingEmailMustBeTheAccountEmail(t *testing.T) {
	baseStore := newFakeStore()
	svc := allowSvc(baseStore, &fakeGranter{}, &fakeRevoker{}, nil)
	svc.CreationStore = newCreationStoreFake(baseStore)
	svc.CreationBilling = &creationBillingFake{}
	svc.Payment = rejectingPaymentGate{}
	svc.PaymentAllPlans = true
	svc.Identities = fakeIdentities{"user-a": {Email: "Alice@Example.com"}}

	if _, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "hobby", "billing@example.com", "", true); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("a Hobby billing email that is not the account's = %v, want refused", err)
	}
	if _, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "hobby", "alice@example.com", "", true); err != nil {
		t.Fatalf("the account's own address = %v, want accepted", err)
	}
}

// unreadableIdentities is fakeIdentities whose email read fails.
type unreadableIdentities struct{ fakeIdentities }

func (unreadableIdentities) LookupEmails(context.Context, []string) (map[string]string, error) {
	return map[string]string{}, core.ErrIdentityLookupFailed
}

// TestAHobbyBillingEmailIsNotAcceptedUnchecked (w5/160): the Hobby match was
// skipped whenever the account email could not be read, so an identity
// provider outage let any billing email through. The create now refuses with
// the lookup failure, and reserves nothing.
func TestAHobbyBillingEmailIsNotAcceptedUnchecked(t *testing.T) {
	baseStore := newFakeStore()
	svc := allowSvc(baseStore, &fakeGranter{}, &fakeRevoker{}, nil)
	creations := newCreationStoreFake(baseStore)
	svc.CreationStore = creations
	svc.CreationBilling = &creationBillingFake{}
	svc.Payment = rejectingPaymentGate{}
	svc.PaymentAllPlans = true
	svc.Identities = unreadableIdentities{}

	if _, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "hobby", "billing@example.com", "", true); !errors.Is(err, core.ErrIdentityLookupFailed) {
		t.Fatalf("a Hobby create while the account email is unreadable = %v, want the lookup failure", err)
	}
	if len(creations.attempts) != 0 || len(baseStore.tenants) != 0 {
		t.Fatalf("the refused create reserved attempts %v and tenants %v, want none", creations.attempts, baseStore.tenants)
	}

	// Finalizing re-checks: an outage there refuses too, and leaves the
	// attempt to resume once the email reads again.
	svc.Identities = fakeIdentities{"user-a": {Email: "billing@example.com"}}
	attempt, err := svc.PrepareWorkspaceCreation(ctxAs("user-a"), "acme", "hobby", "billing@example.com", "", true)
	if err != nil {
		t.Fatalf("prepare with a readable account email: %v", err)
	}
	svc.Identities = unreadableIdentities{}
	if _, err := svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID); !errors.Is(err, core.ErrIdentityLookupFailed) {
		t.Fatalf("finalize while the account email is unreadable = %v, want the lookup failure", err)
	}
	if len(baseStore.tenants) != 0 {
		t.Fatalf("the refused finalize created tenants %v", baseStore.tenants)
	}
	svc.Identities = fakeIdentities{"user-a": {Email: "billing@example.com"}}
	if _, err := svc.FinalizeWorkspaceCreation(ctxAs("user-a"), attempt.ID); err != nil {
		t.Fatalf("finalize once the email reads again = %v, want the attempt resumed", err)
	}
}
