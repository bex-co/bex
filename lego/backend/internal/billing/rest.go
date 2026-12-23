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
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// RegisterREST mounts the customer-billing onboarding API: the readiness read
// for Admin, Developer and Billing (can_view_billing), the hosted sessions for
// the billing role or workspace admin (can_manage_billing).
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/billing", func(w http.ResponseWriter, r *http.Request) {
		status, err := s.Status(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, status)
	})
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/billing/checkout-session", func(w http.ResponseWriter, r *http.Request) {
		var req CheckoutRequest
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteBadRequestBody(w, err)
			return
		}
		session, err := s.Checkout(r.Context(), r.PathValue("workspaceId"), req)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, session)
	})
	// Remove the card (w10/m1209). Render's public API has no such route; its
	// dashboard's Remove Card does this.
	mux.HandleFunc("DELETE /v1/workspaces/{workspaceId}/billing/payment-method", func(w http.ResponseWriter, r *http.Request) {
		status, err := s.RemovePaymentMethod(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, status)
	})
	// Billing info (w6/m628): the company name, address and VAT or tax ID
	// every later invoice carries. PUT replaces all three.
	mux.HandleFunc("GET /v1/workspaces/{workspaceId}/billing/info", func(w http.ResponseWriter, r *http.Request) {
		info, err := s.BillingInfo(r.Context(), r.PathValue("workspaceId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, info)
	})
	mux.HandleFunc("PUT /v1/workspaces/{workspaceId}/billing/info", func(w http.ResponseWriter, r *http.Request) {
		// A null company name is refused, as GraphQL and MCP refuse it
		// (w2/125); a null address or tax ID removes it, as an omitted one does.
		req, err := core.DecodeBody[struct {
			CompanyName core.StringField `json:"companyName"`
			Address     *BillingAddress  `json:"address"`
			TaxID       *BillingTaxID    `json:"taxId"`
		}](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		in := BillingInfoInput{Address: req.Address, TaxID: req.TaxID}
		if name := req.CompanyName.Ptr(); name != nil {
			in.CompanyName = *name
		}
		info, err := s.SetBillingInfo(r.Context(), r.PathValue("workspaceId"), in)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, info)
	})
	mux.HandleFunc("POST /v1/workspaces/{workspaceId}/billing/portal-session", func(w http.ResponseWriter, r *http.Request) {
		var req PortalRequest
		if err := core.DecodeJSON(r, &req); err != nil {
			core.WriteBadRequestBody(w, err)
			return
		}
		session, err := s.Portal(r.Context(), r.PathValue("workspaceId"), req)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, session)
	})
}
