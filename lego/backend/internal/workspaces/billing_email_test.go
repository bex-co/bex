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
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// billingEmailFake is the workspace store with the billing email column: a
// plan change to Hobby clears it, as store.updateTenantPlanTx does.
type billingEmailFake struct {
	*fakeStore
	emails map[string]string
}

func (f *billingEmailFake) WorkspaceBillingEmail(ctx context.Context, id string) (string, string, error) {
	t, err := f.GetTenant(ctx, id)
	return t.Plan, f.emails[id], err
}

func (f *billingEmailFake) SetWorkspaceBillingEmail(_ context.Context, id, email string) error {
	f.emails[id] = email
	return nil
}

func (f *billingEmailFake) UpdateTenantPlan(ctx context.Context, id, plan string) (store.Tenant, error) {
	if plan == store.PlanHobby {
		delete(f.emails, id)
	}
	return f.fakeStore.UpdateTenantPlan(ctx, id, plan)
}

// ContactWorkspaces reads the fake's contact subjects the other way, as
// PGStore's does.
func (f *billingEmailFake) ContactWorkspaces(ctx context.Context, subject string) ([]string, error) {
	f.mu.Lock()
	ids := slices.Collect(maps.Keys(f.tenants))
	f.mu.Unlock()
	contacts, err := f.TenantContactSubjects(ctx, ids)
	var out []string
	for id, contact := range contacts {
		if contact == subject {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out, err
}

// stripeEmails records the Stripe Customer email writes, failing them while
// err is set.
type stripeEmails struct {
	calls int
	set   []string // "<workspace> <email>"
	err   error
}

func (s *stripeEmails) SetCustomerEmail(_ context.Context, workspaceID, email string) error {
	s.calls++
	if s.err != nil {
		return s.err
	}
	s.set = append(s.set, workspaceID+" "+email)
	return nil
}

// billingEmailFixture is a workspace of plan owned by owner@example.com.
func billingEmailFixture(t *testing.T, plan string) (*Service, *billingEmailFake, *stripeEmails, string) {
	t.Helper()
	st := &billingEmailFake{fakeStore: newFakeStore(), emails: map[string]string{}}
	svc := allowSvc(st, &fakeGranter{}, nil, nil)
	svc.Identities = fakeIdentities{"owner": {Email: "Owner@Example.com"}}
	stripe := &stripeEmails{}
	svc.CustomerEmail = stripe
	w, err := svc.Create(ctxAs("owner"), "acme", plan)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st, stripe, w.ID
}

// w6/m627: a Pro workspace's billing manager sets an address of its own; it
// reaches the Stripe Customer, then bex's record, and reads back.
func TestAProWorkspaceSetsItsOwnBillingEmail(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "pro")
	before, err := svc.BillingEmail(ctxAs("owner"), ws)
	if err != nil || before.Email != "Owner@Example.com" || !before.Configurable {
		t.Fatalf("before = %+v, %v; want the owner's account email, configurable", before, err)
	}

	got, err := svc.SetBillingEmail(ctxAs("owner"), ws, "  Finance@Example.com ")
	if err != nil {
		t.Fatal(err)
	}
	want := BillingEmailView{WorkspaceID: ws, Email: "finance@example.com", Configurable: true}
	if got != want {
		t.Fatalf("set = %+v, want %+v", got, want)
	}
	if !slices.Equal(stripe.set, []string{ws + " finance@example.com"}) || st.emails[ws] != "finance@example.com" {
		t.Fatalf("stripe %v, stored %q; want both finance@example.com", stripe.set, st.emails[ws])
	}
	if read, err := svc.BillingEmail(ctxAs("owner"), ws); err != nil || read != want {
		t.Fatalf("read back = %+v, %v; want %+v", read, err, want)
	}
}

// A Hobby workspace's billing email is its owner's account email: its write
// is refused whatever the address, and nothing changes in Stripe or bex.
func TestAHobbyWorkspaceCannotSetABillingEmail(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "hobby")
	// An address stored at creation does not override the owner's on Hobby.
	st.emails[ws] = "stale@example.com"
	for _, email := range []string{"finance@example.com", "owner@example.com", "not an address"} {
		_, err := svc.SetBillingEmail(ctxAs("owner"), ws, email)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.PlanFeatureRequiredCode ||
			coded.Params["feature"] != "billingEmail" || coded.Params["requiredPlan"] != "pro" || coded.Params["plan"] != "hobby" {
			t.Fatalf("set %q on Hobby = %v, want PLAN_FEATURE_REQUIRED billingEmail/pro", email, err)
		}
	}
	if len(stripe.set) != 0 || st.emails[ws] != "stale@example.com" {
		t.Fatalf("a refused write changed stripe %v, stored %q", stripe.set, st.emails[ws])
	}
	read, err := svc.BillingEmail(ctxAs("owner"), ws)
	if err != nil || read.Email != "Owner@Example.com" || read.Configurable {
		t.Fatalf("Hobby read = %+v, %v; want the owner's account email, not configurable", read, err)
	}
}

// Stripe first: a Stripe failure answers billing unavailable and leaves bex's
// record as it was, so the two never disagree.
func TestAStripeFailureLeavesTheBillingEmailUnchanged(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "pro")
	st.emails[ws] = "old@example.com"
	stripe.err = errors.New("stripe: 500")
	if _, err := svc.SetBillingEmail(ctxAs("owner"), ws, "new@example.com"); !errors.Is(err, core.ErrBillingUnavailable) {
		t.Fatalf("set with Stripe down = %v, want ErrBillingUnavailable", err)
	}
	if st.emails[ws] != "old@example.com" {
		t.Fatalf("stored = %q, want old@example.com kept", st.emails[ws])
	}
}

// An invalid address is refused before anything is written, without calling
// Stripe; empty input reports required while malformed/overlong addresses
// report invalid (w33/m1050, w34-routine/236).
func TestAnInvalidBillingEmailIsRefused(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "scale")
	// Force a sentinel error so any accidental Stripe call would surface as 503.
	stripe.err = errors.New("stripe must not be called")

	for _, blank := range []string{"", "   "} {
		_, err := svc.SetBillingEmail(ctxAs("owner"), ws, blank)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "billing email is required") {
			t.Fatalf("set %q = %v, want bad request: billing email is required", blank, err)
		}
	}

	over254 := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 60) + "." + strings.Repeat("c", 60) + "." + strings.Repeat("d", 65) + ".com"
	over64Local := strings.Repeat("a", 65) + "@example.com"
	over63Label := "a@" + strings.Repeat("b", 64) + ".com"
	invalid := []string{
		"finance",
		"a@b@c",
		"Finance <finance@example.com>",
		"a@localhost",
		"user@internal",
		"a@.example.com",
		"a@example.com.",
		"a@exam..ple.com",
		"a@-example.com",
		"a@example-.com",
		"a@example.-com",
		"a@example.com-",
		"a@b.c",
		"a@127.0.0.1",
		"a@1.2.3.45",
		"a@example.123",
		"a@[127.0.0.1]",
		"a@sub_domain.example.com",
		"a@bücher.de",
		"a@example.xn--",
		"a@example.xn--1",
		"a\nb@example.com",
		"a@example.com\n",
		"a\x07b@example.com",
		"a\u2028b@example.com",
		"a b@example.com",
		over254,
		over64Local,
		over63Label,
	}
	for _, email := range invalid {
		_, err := svc.SetBillingEmail(ctxAs("owner"), ws, email)
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "billing email is invalid") {
			t.Fatalf("set %q = %v, want bad request: billing email is invalid", email, err)
		}
	}
	if stripe.calls != 0 || len(stripe.set) != 0 || st.emails[ws] != "" {
		t.Fatalf("an invalid write called stripe %d times (%v), stored %q", stripe.calls, stripe.set, st.emails[ws])
	}

	// Valid edge-case addresses (punycode labels/TLD, plus tags, max 254 bytes)
	// still succeed.
	stripe.err = nil
	max254 := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".com"
	if len(max254) != 254 {
		t.Fatalf("len(max254) = %d, want 254", len(max254))
	}
	for _, valid := range []string{
		"finance+billing@sub-1.example.co.uk",
		"user@xn--bcher-kva.de",
		"user@example.xn--p1ai",
		"invoices@elsewhere.example",
		max254,
	} {
		got, err := svc.SetBillingEmail(ctxAs("owner"), ws, valid)
		if err != nil || got.Email != valid {
			t.Fatalf("set valid %q = %+v, %v; want accepted", valid, got, err)
		}
	}
}

// A Stripe invalid_request_error on email surfaces as 400 ErrBadRequest rather
// than 503 ErrBillingUnavailable, leaving the stored billing email unchanged.
func TestAStripeEmailBadRequestSurfacesAsBadRequest(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "pro")
	st.emails[ws] = "old@example.com"
	stripe.err = fmt.Errorf("%w: billing email is invalid", core.ErrBadRequest)
	_, err := svc.SetBillingEmail(ctxAs("owner"), ws, "new@example.com")
	if !errors.Is(err, core.ErrBadRequest) || errors.Is(err, core.ErrBillingUnavailable) || !strings.Contains(err.Error(), "billing email is invalid") {
		t.Fatalf("set with Stripe email 400 = %v, want bad request: billing email is invalid", err)
	}
	if st.emails[ws] != "old@example.com" {
		t.Fatalf("stored = %q, want old@example.com kept", st.emails[ws])
	}
}

// w33/m1050: dotless, overlong, and Stripe-refused billing emails answer 400
// ("billing email is invalid") across REST, GraphQL, and MCP with zero Stripe
// calls or Postgres writes for upfront refusals, while Stripe 5xx stays 503.
func TestSetBillingEmailValidationAcrossSurfaces(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "scale")
	ctx := ctxAs("owner")

	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}

	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "workspaces-test", Version: "0"}, nil)
	svc.RegisterMCP(mcpServer)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	mcpCtx := core.WithWorkspace(ctx, ws)
	if _, err := mcpServer.Connect(mcpCtx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "workspaces-client", Version: "0"}, nil).Connect(mcpCtx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	expectRefusal := func(label, email string, wantStatus int, wantMsg string) {
		t.Helper()
		// REST
		body, _ := json.Marshal(map[string]string{"email": email})
		req := httptest.NewRequest(http.MethodPut, "/v1/workspaces/"+ws+"/billing/email", strings.NewReader(string(body))).WithContext(ctx)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != wantStatus || !strings.Contains(w.Body.String(), wantMsg) {
			t.Errorf("REST %s: status=%d body=%s, want %d %q", label, w.Code, w.Body.String(), wantStatus, wantMsg)
		}

		// GraphQL
		gql := graphql.Do(graphql.Params{
			Schema:         schema,
			RequestString:  `mutation($w: String!, $e: String!) { setWorkspaceBillingEmail(workspaceId: $w, email: $e) { email } }`,
			VariableValues: map[string]any{"w": ws, "e": email},
			Context:        ctx,
		})
		if len(gql.Errors) == 0 || !strings.Contains(gql.Errors[0].Message, wantMsg) {
			t.Errorf("GraphQL %s: errs=%v data=%v, want %q", label, gql.Errors, gql.Data, wantMsg)
		}

		// MCP
		res, err := client.CallTool(mcpCtx, &mcp.CallToolParams{
			Name:      "update_billing_email",
			Arguments: map[string]any{"email": email},
		})
		if err != nil {
			t.Fatalf("MCP %s transport err: %v", label, err)
		}
		if !res.IsError {
			t.Errorf("MCP %s: succeeded unexpectedly: %+v", label, res.StructuredContent)
		} else if text, ok := res.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, wantMsg) {
			t.Errorf("MCP %s: content=%+v, want %q", label, res.Content, wantMsg)
		}
	}

	over254 := strings.Repeat("a", 243) + "@example.com"
	for _, bad := range []string{"a@localhost", "user@internal", over254} {
		expectRefusal("upfront "+bad, bad, http.StatusBadRequest, "billing email is invalid")
	}
	if stripe.calls != 0 || st.emails[ws] != "" {
		t.Fatalf("upfront refusals called stripe %d times, stored %q; want 0 and empty", stripe.calls, st.emails[ws])
	}

	stripe.err = fmt.Errorf("%w: billing email is invalid", core.ErrBadRequest)
	expectRefusal("Stripe email 400", "ok@example.com", http.StatusBadRequest, "billing email is invalid")

	stripe.err = errors.New("stripe: 500")
	expectRefusal("Stripe 500", "ok@example.com", http.StatusServiceUnavailable, "billing integration unavailable")
	if st.emails[ws] != "" {
		t.Fatalf("failed Stripe writes stored %q, want empty", st.emails[ws])
	}
}

// A move to Hobby clears the stored address and sets the Stripe Customer's
// email back to the owner's account email; an upgrade then starts from it.
func TestADowngradeToHobbyResetsTheBillingEmail(t *testing.T) {
	svc, st, stripe, ws := billingEmailFixture(t, "pro")
	if _, err := svc.SetBillingEmail(ctxAs("owner"), ws, "finance@example.com"); err != nil {
		t.Fatal(err)
	}
	stripe.set = nil
	if _, err := svc.ChangePlan(ctxAs("owner"), ws, "hobby"); err != nil {
		t.Fatal(err)
	}
	if _, ok := st.emails[ws]; ok || !slices.Equal(stripe.set, []string{ws + " owner@example.com"}) {
		t.Fatalf("after the downgrade stored %q, stripe %v; want cleared and the owner's email", st.emails[ws], stripe.set)
	}
	if _, err := svc.ChangePlan(ctxAs("owner"), ws, "pro"); err != nil {
		t.Fatal(err)
	}
	read, err := svc.BillingEmail(ctxAs("owner"), ws)
	if err != nil || read.Email != "Owner@Example.com" || !read.Configurable {
		t.Fatalf("after the upgrade = %+v, %v; want the owner's account email again", read, err)
	}
	if len(stripe.set) != 1 {
		t.Fatalf("the upgrade wrote the Stripe email again: %v", stripe.set)
	}
}

// The plan change has happened by the time Stripe is told, so a Stripe
// failure then is logged, not returned.
func TestADowngradeSucceedsWhenStripeCannotBeReset(t *testing.T) {
	svc, _, stripe, ws := billingEmailFixture(t, "pro")
	stripe.err = errors.New("stripe: 500")
	got, err := svc.ChangePlan(ctxAs("owner"), ws, "hobby")
	if err != nil || got.Plan != "hobby" {
		t.Fatalf("downgrade = %+v, %v; want hobby", got, err)
	}
}

// A store without the billing email column answers unavailable, not a guess.
func TestBillingEmailNeedsTheStore(t *testing.T) {
	svc := allowSvc(newFakeStore(), &fakeGranter{}, nil, nil)
	w, err := svc.Create(ctxAs("owner"), "acme", "pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.BillingEmail(ctxAs("owner"), w.ID); !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("read = %v, want ErrWorkspacesUnavailable", err)
	}
	if _, err := svc.SetBillingEmail(ctxAs("owner"), w.ID, "finance@example.com"); !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("write = %v, want ErrWorkspacesUnavailable", err)
	}
}

// w6/179: a Stripe Customer bex creates through Checkout or usage takes the
// address BillingEmail reads, resolved with no caller (the usage emitter has
// none) from the store and the identity provider alone, as cmd/api wires it.
func TestBillingEmailsInEffectAreTheAddressesBillingEmailReads(t *testing.T) {
	for name, tc := range map[string]struct {
		plan, stored string
		ownerKnown   bool
		want         string
	}{
		"Hobby: the owner's account email":                   {"hobby", "stale@example.com", true, "owner@example.com"},
		"Pro with no address of its own: the owner's":        {"pro", "", true, "owner@example.com"},
		"Pro: its own address":                               {"pro", "finance@example.com", true, "finance@example.com"},
		"Pro with a dotless stored address: treated as none": {"pro", "a@localhost", true, ""},
		"Hobby, owner unreadable: the address from creation": {"hobby", "created@example.com", false, "created@example.com"},
		"Pro, owner unreadable and none stored: none":        {"pro", "", false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, _, ws := billingEmailFixture(t, tc.plan)
			st.emails[ws] = tc.stored
			identities := svc.Identities
			if !tc.ownerKnown {
				identities = fakeIdentities{}
			}
			got, err := BillingEmailsInEffect(st, identities)(context.Background(), ws)
			if err != nil || got != tc.want {
				t.Fatalf("in effect = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
	t.Run("a workspace that is gone has none", func(t *testing.T) {
		svc, st, _, _ := billingEmailFixture(t, "pro")
		if got, err := BillingEmailsInEffect(st, svc.Identities)(context.Background(), "tea-gone"); err != nil || got != "" {
			t.Fatalf("in effect = %q, %v; want none", got, err)
		}
	})
}

// w3-routine/386: what an existing Stripe Customer is corrected to is the
// billing email too, but nothing while the owner's account email cannot be
// read, whatever address a Hobby workspace was created with.
func TestCustomerBillingEmailsNameOnlyWhatBexCanRead(t *testing.T) {
	for name, tc := range map[string]struct {
		plan, stored string
		ownerKnown   bool
		want         string
	}{
		"Hobby: the owner's account email":            {"hobby", "stale@example.com", true, "owner@example.com"},
		"Pro with no address of its own: the owner's": {"pro", "", true, "owner@example.com"},
		"Pro: its own address, owner unread":          {"pro", "finance@example.com", false, "finance@example.com"},
		"Pro with a dotless stored address: none":     {"pro", "a@localhost", true, ""},
		"Hobby, owner unreadable: none":               {"hobby", "created@example.com", false, ""},
		"Pro, owner unreadable and none stored: none": {"pro", "", false, ""},
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, _, ws := billingEmailFixture(t, tc.plan)
			st.emails[ws] = tc.stored
			identities := svc.Identities
			if !tc.ownerKnown {
				identities = fakeIdentities{}
			}
			read := CustomerBillingEmails(st, identities)
			if got, err := read(context.Background(), ws); err != nil || got != tc.want {
				t.Fatalf("the Customer's address = %q, %v; want %q", got, err, tc.want)
			}
			if got, err := read(context.Background(), "tea-gone"); err != nil || got != "" {
				t.Fatalf("a workspace that is gone = %q, %v; want none", got, err)
			}
		})
	}
}

// w7/105: once an owner's account email changes in Kratos, the Stripe
// Customer of each workspace whose billing email is that account email
// follows it: Hobby, and a higher plan with no address of its own. A workspace
// with its own address keeps it, and one where the identity is an admin but
// not the contact is not theirs to move.
func TestAnAccountEmailChangeMovesTheStripeCustomersThatCopyIt(t *testing.T) {
	svc, st, stripe, hobby := billingEmailFixture(t, "hobby")
	identities := svc.Identities.(fakeIdentities)
	identities["other"] = IdentityAttrs{Email: "other@example.com"}
	create := func(name, plan, by string) string {
		t.Helper()
		w, err := svc.Create(ctxAs(by), name, plan)
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	proNone := create("beta", "pro", "owner")
	proOwn := create("gamma", "pro", "owner")
	st.emails[proOwn] = "finance@example.com"
	theirs := create("delta", "hobby", "other")
	st.members[theirs] = append(st.members[theirs], store.TenantMember{TenantID: theirs, Subject: "owner", Role: "admin"})
	stripe.set = nil

	identities["owner"] = IdentityAttrs{Email: "New.Owner@Example.com"}
	changed := AccountEmailChanged(st, identities, stripe)
	if err := changed(context.Background(), "owner"); err != nil {
		t.Fatal(err)
	}
	slices.Sort(stripe.set)
	want := []string{hobby + " new.owner@example.com", proNone + " new.owner@example.com"}
	slices.Sort(want)
	if !slices.Equal(stripe.set, want) {
		t.Fatalf("Stripe Customer emails = %v, want %v (and %s, %s untouched)", stripe.set, want, proOwn, theirs)
	}

	// A Stripe failure is logged, not returned: Kratos has saved the change.
	stripe.err = errors.New("stripe: 500")
	if err := changed(context.Background(), "owner"); err != nil {
		t.Fatalf("with Stripe failing = %v, want nil", err)
	}
	// Without Stripe billing there is nothing to keep in step.
	if err := AccountEmailChanged(st, identities, nil)(context.Background(), "owner"); err != nil {
		t.Fatalf("without Stripe = %v, want nil", err)
	}
	// A store that cannot list the identity's workspaces says so.
	if err := AccountEmailChanged(newFakeStore(), identities, stripe)(context.Background(), "owner"); !errors.Is(err, core.ErrWorkspacesUnavailable) {
		t.Fatalf("without the store = %v, want ErrWorkspacesUnavailable", err)
	}
}
