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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/billing"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/settingsguard"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// accountEmails is Kratos's identity store as the hook reads it: each
// subject's email, which a settings profile change rewrites.
type accountEmails struct {
	workspaces.IdentityReader // only the email reads are called
	mu                        sync.Mutex
	emails                    map[string]string
}

func (a *accountEmails) set(subject, email string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.emails[subject] = email
}

func (a *accountEmails) LookupEmails(_ context.Context, subjects []string) (map[string]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]string{}
	for _, s := range subjects {
		if email, ok := a.emails[s]; ok {
			out[s] = email
		}
	}
	return out, nil
}

// w7/105, composed as main composes it, against REAL Postgres and the real
// Stripe client over a stand-in: an owner changes their account email in
// Kratos, Kratos calls the after-save profile hook, and the Stripe Customer of
// each workspace whose billing email is that account email gets the new
// address (Hobby, and Pro with none of its own). A Pro workspace with its own
// billing email, and a workspace the owner is only a later admin of, are
// untouched. Without the bearer nothing moves.
//
//	BEX_TEST_DB_URI=postgres://…/postgres?sslmode=disable \
//	  go test ./cmd/api -run TestAnAccountEmailChangeReachesTheStripeCustomers -v
func TestAnAccountEmailChangeReachesTheStripeCustomers(t *testing.T) {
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

	full := ids.New(ids.Workspace)
	run := full[len(full)-8:]
	owner, other := "owner-"+run, "other-"+run
	workspace := func(name, plan, by, stored string) string {
		t.Helper()
		ws, err := st.CreateWorkspace(ctx, name+"-"+run, plan, by)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ws.ID) })
		if err := st.SetWorkspaceBillingEmail(ctx, ws.ID, stored); err != nil {
			t.Fatal(err)
		}
		return ws.ID
	}
	// A Hobby workspace keeps the account email it was created with.
	hobby := workspace("accountemailhobby", store.PlanHobby, owner, "old@example.com")
	proNone := workspace("accountemailpronone", store.PlanPro, owner, "")
	proOwn := workspace("accountemailproown", store.PlanPro, owner, "finance@example.com")
	theirs := workspace("accountemailtheirs", store.PlanHobby, other, "other@example.com")
	if err := st.AddMember(ctx, owner, theirs, "admin"); err != nil {
		t.Fatal(err)
	}

	// Every workspace has a Customer; the stand-in records each email write.
	var mu sync.Mutex
	written := map[string][]string{}
	searched := regexp.MustCompile(`metadata\['bex_workspace'\]:'([^']+)'`)
	stripeAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/customers/search":
			m := searched.FindStringSubmatch(r.Form.Get("query"))
			if m == nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			fmt.Fprintf(w, `{"object":"search_result","data":[{"id":"cus_%s","object":"customer"}],"has_more":false,"url":"/v1/customers/search"}`, m[1])
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/v1/customers/cus_"):
			ws := strings.TrimPrefix(r.URL.Path, "/v1/customers/cus_")
			written[ws] = append(written[ws], r.PostForm.Get("email"))
			fmt.Fprintf(w, `{"id":"cus_%s","object":"customer"}`, ws)
		default:
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":{"type":"api_error","message":"unexpected `+r.Method+" "+r.URL.Path+`"}}`)
		}
	}))
	defer stripeAPI.Close()
	stripeClient := billing.NewStripe(billing.StripeConfig{
		SecretKey: "sk_test_x", HTTPClient: stripeAPI.Client(), BaseURL: stripeAPI.URL, MaxNetworkRetries: stripe.Int64(0),
		DashboardURL: "https://dashboard.bex.co",
	})

	identities := &accountEmails{emails: map[string]string{owner: "old@example.com", other: "other@example.com"}}
	h := settingsChangedHandler(&Config{KratosSettingsGuardToken: "hook-token"}, st, identities, stripeClient)
	mux := http.NewServeMux()
	settingsguard.RegisterChanged(mux, h)
	hook := func(bearer string) int {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, settingsguard.ChangedPath, strings.NewReader(`{"identity_id":"`+owner+`"}`))
		req.Header.Set("Authorization", "Bearer "+bearer)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	identities.set(owner, "New.Owner@Example.com")
	if code := hook("not-the-token"); code != http.StatusUnauthorized {
		t.Fatalf("the hook without its bearer = %d, want 401", code)
	}
	if code := hook("hook-token"); code != http.StatusOK {
		t.Fatalf("the hook = %d, want 200", code)
	}
	mu.Lock()
	got := maps.Clone(written)
	mu.Unlock()
	want := map[string][]string{hobby: {"new.owner@example.com"}, proNone: {"new.owner@example.com"}}
	if !maps.EqualFunc(got, want, func(a, b []string) bool { return strings.Join(a, ",") == strings.Join(b, ",") }) {
		t.Fatalf("Stripe Customer emails = %v, want %v (%s has its own, %s is %s's)", got, want, proOwn, theirs, other)
	}

	// Without Stripe billing the hook is not mounted.
	if settingsChangedHandler(&Config{KratosSettingsGuardToken: "hook-token"}, st, identities, nil) != nil {
		t.Fatal("the hook is built without Stripe billing")
	}
}
