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
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// w2/125: the fixtures of the workspace settings family of the write census. A
// workspace store that holds only what the billing email needs (the embedded
// interface is nil, so a verb it does not implement fails loudly instead of
// passing), and a billing account that keeps what it was given.

// census workspace plan: Pro, the lowest plan that sets its own billing email.
type writeCensusWorkspaceStore struct {
	workspaces.WorkspaceStore
	mu    sync.Mutex
	email string
}

func (s *writeCensusWorkspaceStore) GetTenant(_ context.Context, id string) (store.Tenant, error) {
	return store.Tenant{ID: id, Name: id, Plan: store.PlanPro}, nil
}

func (s *writeCensusWorkspaceStore) WorkspaceBillingEmail(context.Context, string) (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return store.PlanPro, s.email, nil
}

func (s *writeCensusWorkspaceStore) SetWorkspaceBillingEmail(_ context.Context, _, email string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.email = email
	return nil
}

// writeCensusBillingInfo is the Stripe Customer's billing info, kept in memory.
type writeCensusBillingInfo struct {
	mu   sync.Mutex
	info billing.BillingInfoInput
}

func (b *writeCensusBillingInfo) view(workspaceID string) billing.BillingInfo {
	billTo := b.info.CompanyName
	if billTo == "" {
		billTo = workspaceID
	}
	return billing.BillingInfo{WorkspaceID: workspaceID, CustomerReady: true, BillTo: billTo,
		CompanyName: b.info.CompanyName, Address: b.info.Address, TaxID: b.info.TaxID}
}

func (b *writeCensusBillingInfo) CustomerBillingInfo(_ context.Context, workspaceID string) (billing.BillingInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.view(workspaceID), nil
}

func (b *writeCensusBillingInfo) SetCustomerBillingInfo(_ context.Context, workspaceID string, in billing.BillingInfoInput) (billing.BillingInfo, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.info = in
	return b.view(workspaceID), nil
}

// ListTenantsForSubject answers the harness workspace, which a resource's
// owner then names.
func (s *writeCensusWorkspaceStore) ListTenantsForSubject(context.Context, string) ([]store.Tenant, error) {
	return []store.Tenant{{ID: "tea-cli", Name: "tea-cli", Plan: store.PlanPro}}, nil
}

// TenantContactSubjects names no contact, so no owner email is looked up.
func (s *writeCensusWorkspaceStore) TenantContactSubjects(context.Context, []string) (map[string]string, error) {
	return nil, nil
}

// writeCensusBillingProvider is the hosted billing provider the billing verbs
// need to be reachable at all; the census drives none of its hosted sessions,
// so the embedded interface stays nil and a call to one fails loudly.
type writeCensusBillingProvider struct{ billing.HostedProvider }
