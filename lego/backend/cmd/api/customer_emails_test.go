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

package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/members"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// stripeCustomers stands in for Stripe's Customers: workspace <ws>'s is
// cus_<ws>. It records every email written.
type stripeCustomers struct {
	*httptest.Server
	mu      sync.Mutex
	down    bool                // every request fails
	emails  map[string]string   // by workspace: what a read answers; 404 for any other
	written map[string][]string // by workspace, in order
}

func newStripeCustomers(t *testing.T) *stripeCustomers {
	t.Helper()
	s := &stripeCustomers{emails: map[string]string{}, written: map[string][]string{}}
	searched := regexp.MustCompile(`metadata\['bex_workspace'\]:'([^']+)'`)
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		ws, customer := strings.CutPrefix(r.URL.Path, "/v1/customers/cus_")
		email, known := s.emails[ws]
		switch {
		case s.down:
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":{"type":"api_error","message":"down"}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/customers/search":
			m := searched.FindStringSubmatch(r.Form.Get("query"))
			if m == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"object":"search_result","data":[{"id":"cus_%s","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`, m[1])
		case r.Method == http.MethodGet && customer && known:
			fmt.Fprintf(w, `{"id":"cus_%s","object":"customer","email":%q}`, ws, email)
		case r.Method == http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":{"type":"invalid_request_error","code":"resource_missing","message":"No such customer"}}`)
		case r.Method == http.MethodPost && customer:
			s.emails[ws] = r.PostForm.Get("email")
			s.written[ws] = append(s.written[ws], s.emails[ws])
			fmt.Fprintf(w, `{"id":"cus_%s","object":"customer"}`, ws)
		default:
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":{"type":"api_error","message":"unexpected `+r.Method+" "+r.URL.Path+`"}}`)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

// client is the real Stripe client over the stand-in; a nil state finds each
// Customer by search.
func (s *stripeCustomers) client(state billing.BillingStateStore) *billing.StripeClient {
	return billing.NewStripe(billing.StripeConfig{
		SecretKey: "sk_test_x", HTTPClient: s.Client(), BaseURL: s.URL, MaxNetworkRetries: stripe.Int64(0),
		DashboardURL: "https://dashboard.bex.co", State: state,
	})
}

func (s *stripeCustomers) setDown(down bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.down = down
}

// takeWrites is every email written since the last call.
func (s *stripeCustomers) takeWrites() map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	written := s.written
	s.written = map[string][]string{}
	return written
}

// w3-routine/386, composed as main composes it, against REAL Postgres and the
// real Stripe client over a stand-in: once the person a workspace was billed at
// is gone from it, its Stripe Customer gets the billing email bex answers. That
// is the next Admin's account email when the owner left, was demoted or deleted
// their account, and the owner's when a Pro workspace was billed at a member who
// deleted theirs. Stripe is down when it happens: nobody's exit fails for it,
// and the next pass makes the write. A workspace with an address of its own is
// never written.
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	  go test ./cmd/api -run TestAStripeCustomerFollowsTheBillingEmailWhenAPersonIsGone -v
func TestAStripeCustomerFollowsTheBillingEmailWhenAPersonIsGone(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close) // registered first, so it runs after the deletes
	st := store.NewPGStore(pool)
	stripeAPI := newStripeCustomers(t)

	full := ids.New(ids.Workspace)
	run := full[len(full)-8:]
	identities := &accountEmails{emails: map[string]string{}}
	person := func(name string) (subject, email string) {
		subject, email = name+"-"+run, name+"-"+run+"@example.com"
		identities.set(subject, email)
		return subject, email
	}
	next, nextEmail := person("next")

	// workspace is billed at atStripe, has next as its second Admin and, when
	// bound, the onboarding binding that names its owner.
	workspace := func(name, plan, owner, stored, atStripe string, bound bool) string {
		t.Helper()
		var ws store.Tenant
		var err error
		if bound {
			ws, err = st.CreateTenantWithMember(ctx, owner, plan)
		} else {
			ws, err = st.CreateWorkspace(ctx, name+"-"+run, plan, owner)
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
		if err := st.AddMember(ctx, next, ws.ID, "admin"); err != nil {
			t.Fatal(err)
		}
		if err := st.SetWorkspaceBillingEmail(ctx, ws.ID, stored); err != nil {
			t.Fatal(err)
		}
		if err := st.UpsertBillingProviderMapping(ctx, store.BillingProviderMapping{WorkspaceID: ws.ID, CustomerID: "cus_" + ws.ID}); err != nil {
			t.Fatal(err)
		}
		stripeAPI.emails[ws.ID] = atStripe
		return ws.ID
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// deleteAccount is what an account deletion does to a workspace that stays.
	deleteAccount := func(subject, email, ws string) {
		t.Helper()
		_, err := st.BeginAccountDeletion(ctx, subject, email, nil)
		must(err)
		must(members.AccountOffboarder{Store: st}.Remove(ctx, ws, subject))
	}

	leaver, leaverEmail := person("leaver")
	left := workspace("left", store.PlanHobby, leaver, "", leaverEmail, false)
	demoted, demotedEmail := person("demoted")
	wasOwner := workspace("demoted", store.PlanHobby, demoted, "", demotedEmail, true)
	deleted, deletedEmail := person("deleted")
	ownerDeleted := workspace("ownerdeleted", store.PlanPro, deleted, "", deletedEmail, true)

	owner, ownerEmail := person("owner")
	member, memberEmail := person("member")
	memberDeleted := workspace("memberdeleted", store.PlanPro, owner, memberEmail, memberEmail, false)
	must(st.AddMember(ctx, member, memberDeleted, "developer"))

	// Wrong since before this pass existed.
	wrongBefore := workspace("wrongbefore", store.PlanHobby, owner, "", "gone@example.com", false)

	// Billed at an address of its own, as its owner leaves too.
	ownAddress := workspace("ownaddress", store.PlanPro, leaver, "finance@example.com", "finance@example.com", false)
	// Its owner's email cannot be read, so bex cannot tell who to bill.
	unread := workspace("unread", store.PlanHobby, "unread-"+run, "created@example.com", "old@example.com", false)

	pass := customerEmails(st, identities, stripeAPI.client(st))
	check := func(when string, want map[string][]string) {
		t.Helper()
		if got := stripeAPI.takeWrites(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: Stripe Customer emails written = %v, want %v (never %s or %s)", when, got, want, ownAddress, unread)
		}
	}

	must(pass.RunOnce(ctx))
	check("before anybody goes", map[string][]string{wrongBefore: {ownerEmail}})

	stripeAPI.setDown(true)
	must(st.RemoveMember(ctx, left, leaver))
	must(st.RemoveMember(ctx, ownAddress, leaver))
	must(st.UpdateMemberRole(ctx, wasOwner, demoted, "developer"))
	deleteAccount(deleted, deletedEmail, ownerDeleted)
	deleteAccount(member, memberEmail, memberDeleted)
	if err := pass.RunOnce(ctx); err == nil {
		t.Fatal("a pass with Stripe down reported no error")
	}
	check("with Stripe down", map[string][]string{})

	stripeAPI.setDown(false)
	must(pass.RunOnce(ctx))
	check("once Stripe answers", map[string][]string{
		left: {nextEmail}, wasOwner: {nextEmail}, ownerDeleted: {nextEmail}, memberDeleted: {ownerEmail},
	})

	must(pass.RunOnce(ctx))
	check("with nothing changed", map[string][]string{})
}
