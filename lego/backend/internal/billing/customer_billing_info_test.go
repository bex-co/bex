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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/m628: invoices bill the workspace by name. Stripe prints a Customer's
// name as an invoice's Bill-to, so every Customer bex creates is named after
// its workspace, and a rename follows while the name is still bex's.

func labels(names map[string]string) func(context.Context, string) (string, error) {
	return func(_ context.Context, id string) (string, error) {
		name, ok := names[id]
		if !ok {
			return "", store.ErrNotFound
		}
		return name, nil
	}
}

func formOf(t *testing.T, body string) url.Values {
	t.Helper()
	form, err := url.ParseQuery(body)
	if err != nil {
		t.Fatalf("parse %q: %v", body, err)
	}
	return form
}

func TestEnsureCustomerNamesTheCustomerAfterItsWorkspace(t *testing.T) {
	for name, tc := range map[string]struct {
		labels   map[string]string
		wantName string
	}{
		"its display name":                  {map[string]string{"tea-abc": "Acme Prod"}, "Acme Prod"},
		"a workspace bex cannot find bills": {map[string]string{}, "tea-abc"},
	} {
		t.Run(name, func(t *testing.T) {
			c, stub := newStripeTest(t, func(method, path string) (int, string) {
				if path == "/v1/customers/search" {
					return 200, emptySearch
				}
				return 200, `{"id":"cus_123","object":"customer"}`
			})
			c.workspaceLabel = labels(tc.labels)
			if err := c.EnsureCustomer(context.Background(), "tea-abc"); err != nil {
				t.Fatal(err)
			}
			creates := stub.requests("/v1/customers")
			if len(creates) != 1 {
				t.Fatalf("creates = %d, want 1", len(creates))
			}
			if form := formOf(t, creates[0].body); form.Get("name") != tc.wantName || form.Get("metadata[bex_workspace]") != "tea-abc" {
				t.Fatalf("create body = %v, want name %q tagged tea-abc", form, tc.wantName)
			}
		})
	}
}

// A name that cannot be read is not guessed: EnsureCustomer fails before it
// creates anything, and its caller (the emitter) retries.
func TestEnsureCustomerCreatesNothingWhenTheNameCannotBeRead(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if path == "/v1/customers/search" {
			return 200, emptySearch
		}
		return 200, `{"id":"cus_123","object":"customer"}`
	})
	c.workspaceLabel = func(context.Context, string) (string, error) { return "", errors.New("db down") }
	if err := c.EnsureCustomer(context.Background(), "tea-abc"); err == nil {
		t.Fatal("EnsureCustomer succeeded without the workspace's name")
	}
	if n := len(stub.requests("/v1/customers")); n != 0 {
		t.Fatalf("creates = %d, want none", n)
	}
}

func TestFollowWorkspaceRenameRenamesOnlyANameThatIsStillBexs(t *testing.T) {
	for name, tc := range map[string]struct {
		customer   string // the Customer's JSON fields after id/object
		wantRename bool
	}{
		"named by its id (before w6/m628)": {`"name":"tea-abc"`, true},
		"named after its old name":         {`"name":"Old Name"`, true},
		"unnamed":                          {`"name":""`, true},
		"a company name from Billing info": {`"name":"Old Name","metadata":{"bex_company_name":"true"}`, false},
		"a name typed into the portal":     {`"name":"Jane Doe"`, false},
		"already the new name":             {`"name":"New Name"`, false},
	} {
		t.Run(name, func(t *testing.T) {
			c, stub := newStripeTest(t, func(method, path string) (int, string) {
				if path == "/v1/customers/cus_1" && method == http.MethodGet {
					return 200, `{"id":"cus_1","object":"customer",` + tc.customer + `}`
				}
				if path == "/v1/customers/cus_1" && method == http.MethodPost {
					return 200, `{"id":"cus_1","object":"customer","name":"New Name"}`
				}
				return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
			})
			c.storeCustomer("tea-abc", "cus_1")
			if err := c.FollowWorkspaceRename(context.Background(), "tea-abc", "Old Name", "New Name"); err != nil {
				t.Fatal(err)
			}
			posts := countPosts(stub.requests("/v1/customers/cus_1"))
			if (posts == 1) != tc.wantRename || posts > 1 {
				t.Fatalf("renames = %d, want rename %v", posts, tc.wantRename)
			}
			if tc.wantRename {
				reqs := stub.requests("/v1/customers/cus_1")
				if form := formOf(t, reqs[len(reqs)-1].body); form.Get("name") != "New Name" || len(form) != 1 {
					t.Fatalf("rename body = %v, want only the new name", form)
				}
			}
		})
	}
}

func TestFollowWorkspaceRenameWithoutACustomerChangesNothing(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if path == "/v1/customers/search" {
			return 200, emptySearch
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	if err := c.FollowWorkspaceRename(context.Background(), "tea-abc", "Old", "New"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(stub.hits, []string{"/v1/customers/search"}) {
		t.Fatalf("hits = %v, want only the search", stub.hits)
	}
}

// A Customer Checkout created bills the workspace's name too; a business
// name Checkout collected with a tax ID is the member's company name and
// stays, marked as one.
func TestCompletedCheckoutNamesTheCustomerItCreated(t *testing.T) {
	for name, tc := range map[string]struct {
		businessName string
		wantName     string
		wantMarked   bool
	}{
		"after the workspace":     {"", "Acme Prod", false},
		"keeping a business name": {"Acme GmbH", "", true},
	} {
		t.Run(name, func(t *testing.T) {
			adoption := &adoptionStub{businessName: tc.businessName}
			c, stub := newStripeTest(t, adoption.route)
			c.state = &billingStateStoreFake{}
			c.priceIDs = []string{"price_a"}
			c.workspaceLabel = labels(map[string]string{"tea-new": "Acme Prod"})
			if err := c.CompleteCheckoutSession(context.Background(), &stripe.CheckoutSession{ID: "cs_new"}); err != nil {
				t.Fatal(err)
			}
			var named, marked int
			for _, r := range stub.requests("/v1/customers/cus_new") {
				form := formOf(t, r.body)
				if form.Has("name") {
					named++
					if form.Get("name") != tc.wantName {
						t.Fatalf("named %q, want %q", form.Get("name"), tc.wantName)
					}
				}
				if form.Get("metadata[bex_company_name]") == "true" {
					marked++
				}
			}
			if (named == 1) != (tc.wantName != "") || named > 1 || (marked == 1) != tc.wantMarked {
				t.Fatalf("name writes = %d, company marks = %d; want name %q, marked %v", named, marked, tc.wantName, tc.wantMarked)
			}
		})
	}
}

// billingInfoStripe is a Stripe stand-in for one Customer and its tax IDs.
type billingInfoStripe struct {
	customer string // the Customer's JSON fields after id/object
	taxIDs   string // the tax_ids list's data entries
	order    []string
}

func (s *billingInfoStripe) route(method, path string) (int, string) {
	s.order = append(s.order, method+" "+path)
	switch {
	case method == http.MethodGet && path == "/v1/customers/search":
		return 200, `{"object":"search_result","data":[{"id":"cus_1","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`
	case method == http.MethodGet && path == "/v1/customers/cus_1":
		return 200, `{"id":"cus_1","object":"customer",` + s.customer + `,"tax_ids":{"object":"list","data":[` + s.taxIDs + `],"has_more":false}}`
	case method == http.MethodPost && path == "/v1/customers/cus_1/tax_ids":
		return 200, `{"id":"txi_new","object":"tax_id","type":"eu_vat","value":"DE123456789"}`
	case method == http.MethodPost && path == "/v1/customers/cus_1":
		return 200, `{"id":"cus_1","object":"customer"}`
	case method == http.MethodDelete && strings.HasPrefix(path, "/v1/customers/cus_1/tax_ids/"):
		return 200, `{"id":"` + strings.TrimPrefix(path, "/v1/customers/cus_1/tax_ids/") + `","object":"tax_id","deleted":true}`
	}
	return 500, `{"error":{"type":"api_error","message":"unexpected route ` + method + ` ` + path + `"}}`
}

func newBillingInfoTest(t *testing.T, s *billingInfoStripe) (*StripeClient, *stripeStub) {
	t.Helper()
	c, stub := newStripeTest(t, s.route)
	c.workspaceLabel = labels(map[string]string{"tea-abc": "Acme Prod"})
	return c, stub
}

func TestCustomerBillingInfoReadsWhatInvoicesPrint(t *testing.T) {
	for name, tc := range map[string]struct {
		customer, taxIDs string
		want             BillingInfo
	}{
		"bills the workspace": {
			customer: `"name":"Acme Prod"`,
			want:     BillingInfo{WorkspaceID: "tea-abc", CustomerReady: true, BillTo: "Acme Prod"},
		},
		"bills its id, before the backfill": {
			customer: `"name":"tea-abc"`,
			want:     BillingInfo{WorkspaceID: "tea-abc", CustomerReady: true, BillTo: "tea-abc"},
		},
		"a company, its address and the newest tax ID": {
			customer: `"name":"Acme GmbH","metadata":{"bex_company_name":"true"},"address":{"line1":"Hauptstr. 1","city":"Berlin","postal_code":"10115","country":"DE"}`,
			taxIDs:   `{"id":"txi_2","object":"tax_id","type":"eu_vat","value":"DE123456789"},{"id":"txi_1","object":"tax_id","type":"de_stn","value":"1234567890"}`,
			want: BillingInfo{
				WorkspaceID: "tea-abc", CustomerReady: true, BillTo: "Acme GmbH", CompanyName: "Acme GmbH",
				Address: &BillingAddress{Line1: "Hauptstr. 1", City: "Berlin", PostalCode: "10115", Country: "DE"},
				TaxID:   &BillingTaxID{Type: "eu_vat", Value: "DE123456789"},
			},
		},
		"a name typed into the portal is a company name": {
			customer: `"name":"Jane Doe"`,
			want:     BillingInfo{WorkspaceID: "tea-abc", CustomerReady: true, BillTo: "Jane Doe", CompanyName: "Jane Doe"},
		},
		"a retired Customer is none": {
			customer: `"name":"","metadata":{"bex_deleted_at":"2026-11-01T00:00:00Z"}`,
			want:     BillingInfo{WorkspaceID: "tea-abc"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, stub := newBillingInfoTest(t, &billingInfoStripe{customer: tc.customer, taxIDs: tc.taxIDs})
			got, err := c.CustomerBillingInfo(context.Background(), "tea-abc")
			if err != nil {
				t.Fatal(err)
			}
			if !billingInfoEqual(got, tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			if q := stub.queriesFor("/v1/customers/cus_1"); len(q) != 1 || !strings.Contains(q[0], "expand") {
				t.Fatalf("Customer reads = %v, want one with its tax IDs expanded", q)
			}
		})
	}
}

func TestCustomerBillingInfoWithoutACustomerCreatesNone(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		if path == "/v1/customers/search" {
			return 200, emptySearch
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	got, err := c.CustomerBillingInfo(context.Background(), "tea-abc")
	if err != nil || got.CustomerReady {
		t.Fatalf("got %+v, %v; want not ready", got, err)
	}
	if _, err := c.SetCustomerBillingInfo(context.Background(), "tea-abc", BillingInfoInput{CompanyName: "Acme"}); !isStateError(err) {
		t.Fatalf("write without a Customer = %v, want a state error", err)
	}
	if !slices.Equal(stub.hits, []string{"/v1/customers/search", "/v1/customers/search"}) {
		t.Fatalf("hits = %v, want only the searches", stub.hits)
	}
}

// A new tax ID is added before anything else changes, so one Stripe refuses
// changes nothing; the one it replaces is removed last.
func TestSetCustomerBillingInfoReplacesNameAddressAndTaxID(t *testing.T) {
	s := &billingInfoStripe{customer: `"name":"tea-abc"`, taxIDs: `{"id":"txi_old","object":"tax_id","type":"gb_vat","value":"GB123456789"}`}
	c, stub := newBillingInfoTest(t, s)
	got, err := c.SetCustomerBillingInfo(context.Background(), "tea-abc", BillingInfoInput{
		CompanyName: "Acme GmbH",
		Address:     &BillingAddress{Line1: "Hauptstr. 1", City: "Berlin", PostalCode: "10115", Country: "DE"},
		TaxID:       &BillingTaxID{Type: "eu_vat", Value: "de 123456789"},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{
		"GET /v1/customers/search", "GET /v1/customers/cus_1",
		"POST /v1/customers/cus_1/tax_ids", "POST /v1/customers/cus_1", "DELETE /v1/customers/cus_1/tax_ids/txi_old",
	}
	if !slices.Equal(s.order, wantOrder) {
		t.Fatalf("calls = %v, want %v", s.order, wantOrder)
	}
	if form := formOf(t, stub.requests("/v1/customers/cus_1/tax_ids")[0].body); form.Get("type") != "eu_vat" || form.Get("value") != "de 123456789" {
		t.Fatalf("tax ID create = %v", form)
	}
	update := formOf(t, countPostBodies(stub.requests("/v1/customers/cus_1"))[0])
	for key, want := range map[string]string{
		"name": "Acme GmbH", "metadata[bex_company_name]": "true",
		"address[line1]": "Hauptstr. 1", "address[city]": "Berlin", "address[postal_code]": "10115", "address[country]": "DE",
	} {
		if update.Get(key) != want {
			t.Fatalf("update %s = %q, want %q (%v)", key, update.Get(key), want, update)
		}
	}
	// The value reads back as Stripe stored it.
	if got.BillTo != "Acme GmbH" || got.TaxID == nil || got.TaxID.Value != "DE123456789" || got.Address.Country != "DE" {
		t.Fatalf("got %+v", got)
	}
}

// Clearing the company name bills the workspace's name again and drops the
// mark, a nil address is removed, and a nil tax ID removes the one there.
func TestSetCustomerBillingInfoClearsBackToTheWorkspace(t *testing.T) {
	s := &billingInfoStripe{
		customer: `"name":"Acme GmbH","metadata":{"bex_company_name":"true"},"address":{"country":"DE"}`,
		taxIDs:   `{"id":"txi_old","object":"tax_id","type":"eu_vat","value":"DE123456789"}`,
	}
	c, stub := newBillingInfoTest(t, s)
	got, err := c.SetCustomerBillingInfo(context.Background(), "tea-abc", BillingInfoInput{})
	if err != nil {
		t.Fatal(err)
	}
	update := formOf(t, countPostBodies(stub.requests("/v1/customers/cus_1"))[0])
	if update.Get("name") != "Acme Prod" || !update.Has("metadata[bex_company_name]") || update.Get("metadata[bex_company_name]") != "" || !update.Has("address") || update.Get("address") != "" {
		t.Fatalf("update = %v, want the workspace's name, the mark deleted and the address unset", update)
	}
	if !slices.Contains(s.order, "DELETE /v1/customers/cus_1/tax_ids/txi_old") || slices.Contains(s.order, "POST /v1/customers/cus_1/tax_ids") {
		t.Fatalf("calls = %v, want the old tax ID removed and none added", s.order)
	}
	if got.BillTo != "Acme Prod" || got.CompanyName != "" || got.Address != nil || got.TaxID != nil {
		t.Fatalf("got %+v", got)
	}
}

// Saving the tax ID already there keeps it: nothing is added or removed.
func TestSetCustomerBillingInfoKeepsTheSameTaxID(t *testing.T) {
	s := &billingInfoStripe{customer: `"name":"Acme Prod"`, taxIDs: `{"id":"txi_1","object":"tax_id","type":"eu_vat","value":"DE123456789"}`}
	c, _ := newBillingInfoTest(t, s)
	if _, err := c.SetCustomerBillingInfo(context.Background(), "tea-abc", BillingInfoInput{TaxID: &BillingTaxID{Type: "eu_vat", Value: "DE 123 456 789"}}); err != nil {
		t.Fatal(err)
	}
	for _, call := range s.order {
		if strings.Contains(call, "/tax_ids") {
			t.Fatalf("calls = %v, want the tax ID kept as it is", s.order)
		}
	}
}

// A tax ID Stripe refuses is a field error and changes nothing.
func TestSetCustomerBillingInfoReportsARefusedTaxIDAsAFieldError(t *testing.T) {
	c, stub := newStripeTest(t, func(method, path string) (int, string) {
		switch {
		case path == "/v1/customers/search":
			return 200, `{"object":"search_result","data":[{"id":"cus_1","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`
		case method == http.MethodGet && path == "/v1/customers/cus_1":
			return 200, `{"id":"cus_1","object":"customer","name":"Acme Prod"}`
		case path == "/v1/customers/cus_1/tax_ids":
			return 400, `{"error":{"type":"invalid_request_error","code":"tax_id_invalid","param":"value","message":"Invalid value for eu_vat."}}`
		}
		return 500, `{"error":{"type":"api_error","message":"unexpected route"}}`
	})
	_, err := c.SetCustomerBillingInfo(context.Background(), "tea-abc", BillingInfoInput{TaxID: &BillingTaxID{Type: "eu_vat", Value: "nope"}})
	var field *fieldError
	if !errors.As(err, &field) || field.field != "taxId.value" || !strings.Contains(field.message, "Invalid value for eu_vat") {
		t.Fatalf("err = %v, want a taxId.value field error carrying Stripe's reason", err)
	}
	if n := countPosts(stub.requests("/v1/customers/cus_1")); n != 0 {
		t.Fatalf("Customer updates = %d, want none after the refusal", n)
	}
}

// w33/m1050 (w34-routine/248): when TaxIDs.New creates a new Tax ID and the
// subsequent Customers.Update fails (400 or 500), SetCustomerBillingInfo rolls
// back the newly created Tax ID without touching pre-existing Tax IDs, so
// subsequent CustomerBillingInfo reads remain unchanged.
func TestSetCustomerBillingInfoRollsBackNewTaxIDWhenCustomerUpdateFails(t *testing.T) {
	type taxIDEntry struct {
		id, typ, value string
	}
	for name, tc := range map[string]struct {
		updateStatus int
		updateBody   string
		delStatus    int
		delBody      string
		cancelOnPost bool
		wantField    string // non-empty when a *fieldError is expected
		wantUnchange bool   // true when CustomerBillingInfo must still read txi_old
	}{
		"400 invalid_request_error on address[postal_code]": {
			updateStatus: 400,
			updateBody:   `{"error":{"type":"invalid_request_error","param":"address[postal_code]","message":"Invalid postal code."}}`,
			delStatus:    200,
			wantField:    "address.postalCode",
			wantUnchange: true,
		},
		"500 api_error on Customer update": {
			updateStatus: 500,
			updateBody:   `{"error":{"type":"api_error","message":"down"}}`,
			delStatus:    200,
			wantUnchange: true,
		},
		"canceled caller context still rolls back with WithoutCancel": {
			updateStatus: 500,
			updateBody:   `{"error":{"type":"api_error","message":"down"}}`,
			delStatus:    200,
			cancelOnPost: true,
			wantUnchange: true,
		},
		"rollback 404 resource_missing is ignored and original error stands": {
			updateStatus: 400,
			updateBody:   `{"error":{"type":"invalid_request_error","param":"address[postal_code]","message":"Invalid postal code."}}`,
			delStatus:    404,
			delBody:      `{"error":{"type":"invalid_request_error","code":"resource_missing","message":"No such tax_id"}}`,
			wantField:    "address.postalCode",
		},
		"rollback 500 failure is logged and original error stands": {
			updateStatus: 400,
			updateBody:   `{"error":{"type":"invalid_request_error","param":"address[postal_code]","message":"Invalid postal code."}}`,
			delStatus:    500,
			delBody:      `{"error":{"type":"api_error","message":"delete down"}}`,
			wantField:    "address.postalCode",
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			taxIDs := []taxIDEntry{{id: "txi_old", typ: "gb_vat", value: "GB123456789"}}
			var order []string
			c, _ := newStripeTest(t, func(method, path string) (int, string) {
				order = append(order, method+" "+path)
				switch {
				case method == http.MethodGet && path == "/v1/customers/search":
					return 200, `{"object":"search_result","data":[{"id":"cus_1","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`
				case method == http.MethodGet && path == "/v1/customers/cus_1":
					entries := make([]string, 0, len(taxIDs))
					for _, x := range taxIDs {
						entries = append(entries, fmt.Sprintf(`{"id":%q,"object":"tax_id","type":%q,"value":%q}`, x.id, x.typ, x.value))
					}
					return 200, `{"id":"cus_1","object":"customer","name":"Old Co","metadata":{"bex_company_name":"true"},"address":{"country":"GB"},"tax_ids":{"object":"list","data":[` + strings.Join(entries, ",") + `],"has_more":false}}`
				case method == http.MethodPost && path == "/v1/customers/cus_1/tax_ids":
					// Stripe prepends the newly created Tax ID at index 0.
					taxIDs = append([]taxIDEntry{{id: "txi_new", typ: "eu_vat", value: "DE123456789"}}, taxIDs...)
					return 200, `{"id":"txi_new","object":"tax_id","type":"eu_vat","value":"DE123456789"}`
				case method == http.MethodPost && path == "/v1/customers/cus_1":
					if tc.cancelOnPost {
						cancel()
					}
					return tc.updateStatus, tc.updateBody
				case method == http.MethodDelete && strings.HasPrefix(path, "/v1/customers/cus_1/tax_ids/"):
					id := strings.TrimPrefix(path, "/v1/customers/cus_1/tax_ids/")
					if tc.delStatus != 200 {
						return tc.delStatus, tc.delBody
					}
					taxIDs = slices.DeleteFunc(taxIDs, func(x taxIDEntry) bool { return x.id == id })
					return 200, fmt.Sprintf(`{"id":%q,"object":"tax_id","deleted":true}`, id)
				}
				return 500, `{"error":{"type":"api_error","message":"unexpected route ` + method + ` ` + path + `"}}`
			})
			c.workspaceLabel = labels(map[string]string{"tea-abc": "Acme Prod"})

			_, err := c.SetCustomerBillingInfo(ctx, "tea-abc", BillingInfoInput{
				CompanyName: "New Co",
				Address:     &BillingAddress{Line1: "1 Main", PostalCode: "BAD", Country: "DE"},
				TaxID:       &BillingTaxID{Type: "eu_vat", Value: "DE123456789"},
			})
			if err == nil {
				t.Fatal("SetCustomerBillingInfo succeeded unexpectedly")
			}
			var field *fieldError
			if tc.wantField != "" {
				if !errors.As(err, &field) || field.field != tc.wantField {
					t.Fatalf("err = %v, want *fieldError for %s", err, tc.wantField)
				}
			} else if errors.As(err, &field) {
				t.Fatalf("err = %v, want non-fieldError Stripe error", err)
			}

			wantOrder := []string{
				"GET /v1/customers/search",
				"GET /v1/customers/cus_1",
				"POST /v1/customers/cus_1/tax_ids",
				"POST /v1/customers/cus_1",
				"DELETE /v1/customers/cus_1/tax_ids/txi_new",
			}
			if !slices.Equal(order, wantOrder) {
				t.Fatalf("calls = %v, want %v", order, wantOrder)
			}

			if tc.wantUnchange {
				got, err := c.CustomerBillingInfo(context.Background(), "tea-abc")
				if err != nil {
					t.Fatalf("CustomerBillingInfo after rollback: %v", err)
				}
				want := BillingInfo{
					WorkspaceID:   "tea-abc",
					CustomerReady: true,
					BillTo:        "Old Co",
					CompanyName:   "Old Co",
					Address:       &BillingAddress{Country: "GB"},
					TaxID:         &BillingTaxID{Type: "gb_vat", Value: "GB123456789"},
				}
				if !billingInfoEqual(got, want) {
					t.Fatalf("CustomerBillingInfo after rollback = %+v, want %+v", got, want)
				}
			}
		})
	}
}

// Reusing an existing Tax ID must never delete it if Customers.Update fails.
func TestSetCustomerBillingInfoDoesNotDeleteReusedTaxIDWhenCustomerUpdateFails(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
	}{
		"400 invalid_request_error": {400, `{"error":{"type":"invalid_request_error","param":"address[postal_code]","message":"Invalid postal code."}}`},
		"500 api_error":             {500, `{"error":{"type":"api_error","message":"down"}}`},
	} {
		t.Run(name, func(t *testing.T) {
			var order []string
			c, _ := newStripeTest(t, func(method, path string) (int, string) {
				order = append(order, method+" "+path)
				switch {
				case method == http.MethodGet && path == "/v1/customers/search":
					return 200, `{"object":"search_result","data":[{"id":"cus_1","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`
				case method == http.MethodGet && path == "/v1/customers/cus_1":
					return 200, `{"id":"cus_1","object":"customer","name":"Old Co","metadata":{"bex_company_name":"true"},"tax_ids":{"object":"list","data":[{"id":"txi_old","object":"tax_id","type":"eu_vat","value":"DE123456789"}],"has_more":false}}`
				case method == http.MethodPost && path == "/v1/customers/cus_1":
					return tc.status, tc.body
				}
				return 500, `{"error":{"type":"api_error","message":"unexpected route ` + method + ` ` + path + `"}}`
			})
			c.workspaceLabel = labels(map[string]string{"tea-abc": "Acme Prod"})

			_, err := c.SetCustomerBillingInfo(context.Background(), "tea-abc", BillingInfoInput{
				CompanyName: "New Co",
				Address:     &BillingAddress{PostalCode: "BAD", Country: "DE"},
				TaxID:       &BillingTaxID{Type: "eu_vat", Value: "DE 123 456 789"},
			})
			if err == nil {
				t.Fatal("SetCustomerBillingInfo succeeded unexpectedly")
			}
			for _, call := range order {
				if strings.Contains(call, "/tax_ids") {
					t.Fatalf("calls = %v, want zero tax_ids mutations when reusing existing Tax ID", order)
				}
			}
		})
	}
}

func TestNormalizeBillingInfoNamesTheRefusedField(t *testing.T) {
	long := strings.Repeat("x", 257)
	for name, tc := range map[string]struct {
		in        BillingInfoInput
		want      BillingInfoInput
		wantField string
	}{
		"trims, uppercases the country, lowercases the type": {
			in:   BillingInfoInput{CompanyName: "  Acme ", Address: &BillingAddress{Line1: " 1 Main ", Country: "de"}, TaxID: &BillingTaxID{Type: " EU_VAT ", Value: " DE1 "}},
			want: BillingInfoInput{CompanyName: "Acme", Address: &BillingAddress{Line1: "1 Main", Country: "DE"}, TaxID: &BillingTaxID{Type: "eu_vat", Value: "DE1"}},
		},
		"blank address and tax ID are none": {
			in:   BillingInfoInput{Address: &BillingAddress{City: "  "}, TaxID: &BillingTaxID{Value: " "}},
			want: BillingInfoInput{},
		},
		"an address needs a country":   {in: BillingInfoInput{Address: &BillingAddress{Line1: "1 Main"}}, wantField: "address.country"},
		"a country is two letters":     {in: BillingInfoInput{Address: &BillingAddress{Country: "Germany"}}, wantField: "address.country"},
		"an unassigned country XX":     {in: BillingInfoInput{Address: &BillingAddress{Country: "XX"}}, wantField: "address.country"},
		"an unassigned country ZZ":     {in: BillingInfoInput{Address: &BillingAddress{Country: "ZZ"}}, wantField: "address.country"},
		"an unassigned country QQ":     {in: BillingInfoInput{Address: &BillingAddress{Country: "QQ"}}, wantField: "address.country"},
		"a numeric country 00":         {in: BillingInfoInput{Address: &BillingAddress{Country: "00"}}, wantField: "address.country"},
		"valid country US":             {in: BillingInfoInput{Address: &BillingAddress{Country: "US"}}, want: BillingInfoInput{Address: &BillingAddress{Country: "US"}}},
		"valid country GB":             {in: BillingInfoInput{Address: &BillingAddress{Country: "GB"}}, want: BillingInfoInput{Address: &BillingAddress{Country: "GB"}}},
		"valid country JP":             {in: BillingInfoInput{Address: &BillingAddress{Country: "JP"}}, want: BillingInfoInput{Address: &BillingAddress{Country: "JP"}}},
		"valid tax ID type us_ein":     {in: BillingInfoInput{TaxID: &BillingTaxID{Type: "us_ein", Value: "12-3456789"}}, want: BillingInfoInput{TaxID: &BillingTaxID{Type: "us_ein", Value: "12-3456789"}}},
		"a type Stripe does not know":  {in: BillingInfoInput{TaxID: &BillingTaxID{Type: "xx_vat", Value: "1"}}, wantField: "taxId.type"},
		"a tax ID type with newline":   {in: BillingInfoInput{TaxID: &BillingTaxID{Type: "bad\ntype", Value: "1"}}, wantField: "taxId.type"},
		"a tax ID type with BEL":       {in: BillingInfoInput{TaxID: &BillingTaxID{Type: "bad\x07type", Value: "1"}}, wantField: "taxId.type"},
		"a tax ID type with line sep":  {in: BillingInfoInput{TaxID: &BillingTaxID{Type: "bad\u2028type", Value: "1"}}, wantField: "taxId.type"},
		"a tax ID type over 64 chars":  {in: BillingInfoInput{TaxID: &BillingTaxID{Type: strings.Repeat("x", 65), Value: "1"}}, wantField: "taxId.type"},
		"a tax ID needs its value":     {in: BillingInfoInput{TaxID: &BillingTaxID{Type: "eu_vat"}}, wantField: "taxId.value"},
		"a company name over 256":      {in: BillingInfoInput{CompanyName: long}, wantField: "companyName"},
		"a line separator in the city": {in: BillingInfoInput{Address: &BillingAddress{City: "a\u2028b", Country: "DE"}}, wantField: "address.city"},
		"a newline in the company":     {in: BillingInfoInput{CompanyName: "a\nb"}, wantField: "companyName"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := normalizeBillingInfo(tc.in)
			if tc.wantField != "" {
				var field *fieldError
				if !errors.As(err, &field) || field.field != tc.wantField {
					t.Fatalf("err = %v, want a %s field error", err, tc.wantField)
				}
				if coded := field.coded(); coded.Code != BillingInfoInvalidCode || coded.Params["field"] != tc.wantField {
					t.Fatalf("coded = %+v", coded)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !billingInfoEqual(BillingInfo{CompanyName: got.CompanyName, Address: got.Address, TaxID: got.TaxID}, BillingInfo{CompanyName: tc.want.CompanyName, Address: tc.want.Address, TaxID: tc.want.TaxID}) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestISO3166Alpha2Table(t *testing.T) {
	if got := len(iso3166Alpha2); got != 249 {
		t.Fatalf("len(iso3166Alpha2) = %d, want 249 officially assigned ISO 3166-1 alpha-2 codes", got)
	}
	for code, ok := range iso3166Alpha2 {
		if !ok || len(code) != 2 || code[0] < 'A' || code[0] > 'Z' || code[1] < 'A' || code[1] > 'Z' {
			t.Fatalf("malformed entry %q: %v", code, ok)
		}
	}
	for _, valid := range []string{"US", "DE", "GB", "JP", "AD", "ZW"} {
		if !isCountryCode(valid) {
			t.Errorf("isCountryCode(%q) = false, want true", valid)
		}
	}
	for _, invalid := range []string{"", "U", "USA", "XX", "ZZ", "QQ", "AA", "XK", "00", "us", "de"} {
		if isCountryCode(invalid) {
			t.Errorf("isCountryCode(%q) = true, want false", invalid)
		}
	}
}

type billingInfoProviderSpy struct {
	reads  int
	writes []BillingInfoInput
}

func (s *billingInfoProviderSpy) CustomerBillingInfo(_ context.Context, workspaceID string) (BillingInfo, error) {
	s.reads++
	return BillingInfo{WorkspaceID: workspaceID, CustomerReady: true}, nil
}

func (s *billingInfoProviderSpy) SetCustomerBillingInfo(_ context.Context, workspaceID string, in BillingInfoInput) (BillingInfo, error) {
	s.writes = append(s.writes, in)
	return BillingInfo{
		WorkspaceID:   workspaceID,
		CustomerReady: true,
		BillTo:        in.CompanyName,
		CompanyName:   in.CompanyName,
		Address:       in.Address,
		TaxID:         in.TaxID,
	}, nil
}

type billingInfoSurfaceHarness struct {
	spy *billingInfoProviderSpy
	billingSurfaces
}

// billingSurfaces is a billing service as ctx's caller reaches it: over REST,
// GraphQL and MCP (in workspace tea-a).
type billingSurfaces struct {
	ctx    context.Context
	mcpCtx context.Context
	mux    *http.ServeMux
	schema graphql.Schema
	client *mcp.ClientSession
}

func newBillingInfoSurfaceHarness(t *testing.T) *billingInfoSurfaceHarness {
	t.Helper()
	spy := &billingInfoProviderSpy{}
	svc := billingTestService(&billingProviderFake{})
	svc.Info = spy
	return &billingInfoSurfaceHarness{spy: spy, billingSurfaces: surfacesOf(t, svc, billingIdentity(context.Background()))}
}

func surfacesOf(t *testing.T, svc *Service, ctx context.Context) billingSurfaces {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}

	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "billing-test", Version: "0"}, nil)
	svc.RegisterMCP(mcpServer)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	mcpCtx := core.WithWorkspace(ctx, "tea-a")
	if _, err := mcpServer.Connect(mcpCtx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "billing-client", Version: "0"}, nil).Connect(mcpCtx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return billingSurfaces{ctx: ctx, mcpCtx: mcpCtx, mux: mux, schema: schema, client: client}
}

// w34-routine/092: unassigned two-letter country codes like "XX" must be
// refused with BILLING_INFO_INVALID (field: address.country) before calling
// Stripe across REST, GraphQL, and MCP.
func TestSetBillingInfoCountryValidationAcrossSurfaces(t *testing.T) {
	h := newBillingInfoSurfaceHarness(t)

	for _, bad := range []string{"XX", "xx", "ZZ", "QQ", "00", "USA"} {
		// REST
		body := fmt.Sprintf(`{"address":{"country":%q}}`, bad)
		req := httptest.NewRequest(http.MethodPut, "/v1/workspaces/tea-a/billing/info", strings.NewReader(body)).WithContext(h.ctx)
		w := httptest.NewRecorder()
		h.mux.ServeHTTP(w, req)
		var refusal struct {
			Code   string         `json:"code"`
			Params map[string]any `json:"params"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &refusal); w.Code != http.StatusBadRequest || err != nil || refusal.Code != BillingInfoInvalidCode || refusal.Params["field"] != "address.country" {
			t.Errorf("REST country=%q: status=%d body=%s", bad, w.Code, w.Body.String())
		}

		// GraphQL
		gql := graphql.Do(graphql.Params{
			Schema:        h.schema,
			RequestString: fmt.Sprintf(`mutation { setWorkspaceBillingInfo(workspaceId: "tea-a", address: {country: %q}) { address { country } } }`, bad),
			Context:       h.ctx,
		})
		if len(gql.Errors) == 0 {
			t.Errorf("GraphQL country=%q: succeeded unexpectedly: %+v", bad, gql.Data)
		} else if ext := gql.Errors[0].Extensions; ext["code"] != BillingInfoInvalidCode || ext["field"] != "address.country" {
			t.Errorf("GraphQL country=%q: err=%v ext=%v, want %s field address.country", bad, gql.Errors[0], ext, BillingInfoInvalidCode)
		}

		// MCP
		res, err := h.client.CallTool(h.mcpCtx, &mcp.CallToolParams{
			Name:      "update_billing_info",
			Arguments: map[string]any{"address": map[string]any{"country": bad}},
		})
		if err != nil {
			t.Fatalf("MCP country=%q transport err: %v", bad, err)
		}
		if !res.IsError {
			t.Errorf("MCP country=%q: succeeded unexpectedly: %+v", bad, res.StructuredContent)
		} else if text, ok := res.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, BillingInfoInvalidCode) || !strings.Contains(text.Text, "address.country") {
			t.Errorf("MCP country=%q: content=%+v", bad, res.Content)
		}
	}
	if len(h.spy.writes) != 0 {
		t.Fatalf("invalid countries triggered %d Stripe writes, want 0", len(h.spy.writes))
	}

	// Valid ISO 3166-1 alpha-2 codes succeed on every surface and normalize to uppercase.
	for _, tc := range []struct {
		in, want string
	}{
		{"US", "US"},
		{"de", "DE"},
		{"GB", "GB"},
		{"JP", "JP"},
	} {
		res, err := h.client.CallTool(h.mcpCtx, &mcp.CallToolParams{
			Name:      "update_billing_info",
			Arguments: map[string]any{"address": map[string]any{"country": tc.in}},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP valid country=%q: res=%+v err=%v", tc.in, res, err)
		}
		last := h.spy.writes[len(h.spy.writes)-1]
		if last.Address == nil || last.Address.Country != tc.want {
			t.Fatalf("MCP valid country=%q stored %+v, want %q", tc.in, last.Address, tc.want)
		}
	}
}

// w33/m1050 (w34-routine/139): taxId.type goes through billingInfoField
// (rejecting control characters, line separators, and >64-char strings) and
// unknown types answer a fixed, value-free BILLING_INFO_INVALID reason without
// echoing caller input on REST, GraphQL, or MCP.
func TestSetBillingInfoTaxIDTypeValidationAcrossSurfaces(t *testing.T) {
	h := newBillingInfoSurfaceHarness(t)

	cases := []struct {
		name       string
		taxType    string
		wantReason string
		needle     string // untrusted caller fragment that must never appear in any error
	}{
		{
			name:       "control characters",
			taxType:    "canary_ctrl\n\x07type",
			wantReason: "must not contain control characters or line separators",
			needle:     "canary_ctrl",
		},
		{
			name:       "unicode line separator",
			taxType:    "canary_lsep\u2028type",
			wantReason: "must not contain control characters or line separators",
			needle:     "canary_lsep",
		},
		{
			name:       "over 64 characters",
			taxType:    strings.Repeat("z", 65),
			wantReason: "must be at most 64 characters",
			needle:     strings.Repeat("z", 10),
		},
		{
			name:       "unknown type",
			taxType:    "untrusted_probe_type",
			wantReason: "must be a supported Stripe tax ID type",
			needle:     "untrusted_probe_type",
		},
	}

	for _, tc := range cases {
		// REST
		body, _ := json.Marshal(map[string]any{"taxId": map[string]any{"type": tc.taxType, "value": "123"}})
		req := httptest.NewRequest(http.MethodPut, "/v1/workspaces/tea-a/billing/info", strings.NewReader(string(body))).WithContext(h.ctx)
		w := httptest.NewRecorder()
		h.mux.ServeHTTP(w, req)
		var refusal struct {
			Code   string         `json:"code"`
			Error  string         `json:"error"`
			Params map[string]any `json:"params"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &refusal); w.Code != http.StatusBadRequest || err != nil ||
			refusal.Code != BillingInfoInvalidCode || refusal.Params["field"] != "taxId.type" || refusal.Params["reason"] != tc.wantReason {
			t.Errorf("REST %s: status=%d body=%s", tc.name, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), tc.needle) {
			t.Errorf("REST %s echoed caller input %q in %s", tc.name, tc.needle, w.Body.String())
		}

		// GraphQL
		gql := graphql.Do(graphql.Params{
			Schema:        h.schema,
			RequestString: `mutation($t: BillingTaxIdInput) { setWorkspaceBillingInfo(workspaceId: "tea-a", taxId: $t) { workspaceId } }`,
			VariableValues: map[string]any{
				"t": map[string]any{"type": tc.taxType, "value": "123"},
			},
			Context: h.ctx,
		})
		if len(gql.Errors) == 0 {
			t.Errorf("GraphQL %s: succeeded unexpectedly: %+v", tc.name, gql.Data)
		} else {
			ext := gql.Errors[0].Extensions
			if ext["code"] != BillingInfoInvalidCode || ext["field"] != "taxId.type" || ext["reason"] != tc.wantReason {
				t.Errorf("GraphQL %s: err=%v ext=%v, want %s field=taxId.type reason=%q", tc.name, gql.Errors[0], ext, BillingInfoInvalidCode, tc.wantReason)
			}
			if strings.Contains(gql.Errors[0].Message, tc.needle) || strings.Contains(fmt.Sprint(ext["reason"]), tc.needle) {
				t.Errorf("GraphQL %s echoed caller input %q: msg=%q ext=%v", tc.name, tc.needle, gql.Errors[0].Message, ext)
			}
		}

		// MCP
		res, err := h.client.CallTool(h.mcpCtx, &mcp.CallToolParams{
			Name:      "update_billing_info",
			Arguments: map[string]any{"taxId": map[string]any{"type": tc.taxType, "value": "123"}},
		})
		if err != nil {
			t.Fatalf("MCP %s transport err: %v", tc.name, err)
		}
		if !res.IsError {
			t.Errorf("MCP %s: succeeded unexpectedly: %+v", tc.name, res.StructuredContent)
		} else if text, ok := res.Content[0].(*mcp.TextContent); !ok ||
			!strings.Contains(text.Text, BillingInfoInvalidCode) ||
			!strings.Contains(text.Text, "taxId.type") ||
			!strings.Contains(text.Text, tc.wantReason) {
			t.Errorf("MCP %s: content=%+v", tc.name, res.Content)
		} else if strings.Contains(text.Text, tc.needle) {
			t.Errorf("MCP %s echoed caller input %q in %q", tc.name, tc.needle, text.Text)
		}
	}
	if len(h.spy.writes) != 0 {
		t.Fatalf("invalid taxId.type triggered %d Stripe writes, want 0", len(h.spy.writes))
	}

	// Valid types continue succeeding across surfaces.
	for _, tc := range []struct {
		typ, wantType, value string
	}{
		{"eu_vat", "eu_vat", "DE123456789"},
		{" US_EIN ", "us_ein", "12-3456789"},
	} {
		res, err := h.client.CallTool(h.mcpCtx, &mcp.CallToolParams{
			Name:      "update_billing_info",
			Arguments: map[string]any{"taxId": map[string]any{"type": tc.typ, "value": tc.value}},
		})
		if err != nil || res.IsError {
			t.Fatalf("MCP valid taxId.type=%q: res=%+v err=%v", tc.typ, res, err)
		}
		last := h.spy.writes[len(h.spy.writes)-1]
		if last.TaxID == nil || last.TaxID.Type != tc.wantType || last.TaxID.Value != tc.value {
			t.Fatalf("MCP valid taxId.type=%q stored %+v, want %s/%s", tc.typ, last.TaxID, tc.wantType, tc.value)
		}
	}
}

func billingInfoEqual(a, b BillingInfo) bool {
	eq := func(x, y any, nilX, nilY bool) bool { return nilX == nilY && (nilX || x == y) }
	return a.WorkspaceID == b.WorkspaceID && a.CustomerReady == b.CustomerReady && a.BillTo == b.BillTo && a.CompanyName == b.CompanyName &&
		eq(deref(a.Address), deref(b.Address), a.Address == nil, b.Address == nil) &&
		eq(deref(a.TaxID), deref(b.TaxID), a.TaxID == nil, b.TaxID == nil)
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

// countPostBodies is the bodies of the form-bodied requests, in order.
func countPostBodies(reqs []struct {
	body   string
	header http.Header
}) []string {
	var out []string
	for _, r := range reqs {
		if r.body != "" {
			out = append(out, r.body)
		}
	}
	return out
}

// update_billing_info states each field's length bound in text, which is all
// an agent reads before it writes one (w34-routine/567).
func TestBillingInfoArgumentsStateTheirLengths(t *testing.T) {
	states := func(typ reflect.Type, name string, limit int) {
		t.Helper()
		field, _ := typ.FieldByName(name)
		described := field.Tag.Get("jsonschema")
		if want := fmt.Sprintf("at most %d characters", limit); !strings.Contains(described, want) {
			t.Errorf("%s.%s = %q, want it to state %q", typ.Name(), name, described, want)
		}
	}
	for _, name := range []string{"Line1", "Line2", "City", "State", "PostalCode"} {
		states(reflect.TypeFor[billingAddressArgs](), name, maxAddressFieldLength)
	}
	states(reflect.TypeFor[BillingTaxID](), "Value", maxTaxIDValueLength)
}
