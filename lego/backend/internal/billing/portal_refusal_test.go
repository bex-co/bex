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
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	stripe "github.com/stripe/stripe-go/v86"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// portalStripe is tea-a's Stripe Customer cus_1 and its Subscription sub_1, as
// a member's portal and bex both change them. Every change of the Customer's
// default, bex's own included, adds the customer.updated event Stripe sends.
type portalStripe struct {
	t        *testing.T
	cards    map[string]*portalCard
	def      string // the Customer's default payment method
	subDef   string // the Subscription's own default payment method
	metadata map[string]string
	events   []*stripe.Event

	calls  []string // "METHOD path" of every request
	failAt int      // the request that fails, by its index in calls; -1 for none
}

type portalCard struct {
	funding, fingerprint string
	detached             bool
}

const portalOpenedBy = "usr-member"

// newPortalStripe is a workspace whose card pm_old both the Customer and the
// Subscription charge, with a member in the portal. pm_prepaid is a prepaid
// card, pm_flagged one with an unpaid write-off, and pm_good and pm_better pass
// the check.
func newPortalStripe(t *testing.T) (*StripeClient, *portalStripe, *portalStores) {
	t.Helper()
	s := &portalStripe{t: t, def: "pm_old", subDef: "pm_old", failAt: -1,
		cards: map[string]*portalCard{
			"pm_old": {funding: "credit", fingerprint: "fp_old"}, "pm_good": {funding: "debit", fingerprint: "fp_good"},
			"pm_better": {funding: "credit", fingerprint: "fp_better"}, "pm_prepaid": {funding: "prepaid", fingerprint: "fp_prepaid"},
			"pm_flagged": {funding: "credit", fingerprint: "fp_debt"},
		},
		metadata: map[string]string{workspaceMetadataKey: "tea-a", portalActorMetadataKey: portalOpenedBy,
			portalActorMethodMetadataKey: "session", portalOpenedAtMetadataKey: fmt.Sprint(time.Now().Unix())},
	}
	c := NewStripe(StripeConfig{SecretKey: "sk_test_x", HTTPClient: &http.Client{Transport: s},
		BaseURL: "https://stub.stripe.test", MaxNetworkRetries: stripe.Int64(0)})
	if c == nil {
		t.Fatal("NewStripe returned nil")
	}
	c.storeCustomer("tea-a", "cus_1")
	stores := &portalStores{
		state: &billingStateStoreFake{mappings: []store.BillingProviderMapping{{WorkspaceID: "tea-a", CustomerID: "cus_1"}}},
		cards: &cardScreenFake{flagged: map[string]bool{"fp_debt": true}},
		audit: &paymentMethodAuditFake{},
	}
	c.state, c.cards, c.audit = stores.state, stores.cards, stores.audit
	return c, s, stores
}

// newRemovedPortalStripe is newPortalStripe once pm_old was removed through bex.
// None can be added until lockedUntil; nil is a wait that has ended.
func newRemovedPortalStripe(t *testing.T, lockedUntil *time.Time) (*StripeClient, *portalStripe, *portalStores) {
	t.Helper()
	c, s, stores := newPortalStripe(t)
	stores.state.eligibility = store.PaymentEligibility{Bound: true, Removed: true, LockedUntil: lockedUntil}
	s.cards["pm_old"].detached = true
	s.def, s.subDef = "", ""
	return c, s, stores
}

type portalStores struct {
	state *billingStateStoreFake
	cards *cardScreenFake
	audit *paymentMethodAuditFake
}

// setDefault changes the Customer's default and records the event.
func (s *portalStripe) setDefault(id string) {
	previous := s.def
	if previous == id {
		return
	}
	s.def = id
	metadata, err := json.Marshal(s.metadata)
	if err != nil {
		s.t.Fatal(err)
	}
	var event stripe.Event
	raw := fmt.Sprintf(`{"id":"evt_%d","object":"event","type":"customer.updated","created":%d,"data":{"object":{"id":"cus_1","object":"customer","metadata":%s,"invoice_settings":{"default_payment_method":%s}},"previous_attributes":{"invoice_settings":{"default_payment_method":%s}}}}`,
		len(s.events)+1, time.Now().Unix(), metadata, idOrNull(id), idOrNull(previous))
	if err := json.Unmarshal([]byte(raw), &event); err != nil {
		s.t.Fatal(err)
	}
	s.events = append(s.events, &event)
}

// detach detaches a card; one that is a default stops being it.
func (s *portalStripe) detach(id string) {
	s.cards[id].detached = true
	if s.def == id {
		s.setDefault("")
	}
}

func (s *portalStripe) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	form, _ := url.ParseQuery(string(body))
	s.calls = append(s.calls, req.Method+" "+req.URL.Path)
	status, out := 500, `{"error":{"type":"api_error","message":"down"}}`
	if len(s.calls)-1 != s.failAt {
		status, out = s.route(req.Method+" "+req.URL.Path, form)
	}
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(strings.NewReader(out)), Request: req}, nil
}

func (s *portalStripe) route(call string, form url.Values) (int, string) {
	if id, ok := strings.CutPrefix(call, "GET /v1/payment_methods/"); ok {
		return 200, s.cardJSON(id)
	}
	if id, ok := strings.CutPrefix(call, "POST /v1/payment_methods/"); ok {
		id = strings.TrimSuffix(id, "/detach")
		if s.cards[id].detached {
			return 400, `{"error":{"type":"invalid_request_error","message":"The payment method is not attached to a customer"}}`
		}
		s.detach(id)
		return 200, s.cardJSON(id)
	}
	switch call {
	case "GET /v1/customers/cus_1":
		metadata, _ := json.Marshal(s.metadata)
		return 200, fmt.Sprintf(`{"id":"cus_1","object":"customer","metadata":%s,"invoice_settings":{"default_payment_method":%s}}`, metadata, idOrNull(s.def))
	case "POST /v1/customers/cus_1":
		for key := range form {
			if name, ok := strings.CutPrefix(key, "metadata["); ok {
				s.metadata[strings.TrimSuffix(name, "]")] = form.Get(key)
			}
		}
		if id := form.Get("invoice_settings[default_payment_method]"); id != "" {
			if s.cards[id].detached {
				return 400, `{"error":{"type":"invalid_request_error","message":"not attached"}}`
			}
			s.setDefault(id)
		}
		return 200, `{"id":"cus_1","object":"customer"}`
	case "GET /v1/subscriptions":
		return 200, fmt.Sprintf(`{"object":"list","has_more":false,"url":"/v1/subscriptions","data":[{"id":"sub_1","object":"subscription","status":"active","customer":"cus_1","metadata":{"bex_workspace":"tea-a","bex_billing_contract":"true"},"default_payment_method":%s}]}`, idOrNull(s.subDef))
	case "POST /v1/subscriptions/sub_1":
		if form.Has("default_payment_method") {
			s.subDef = form.Get("default_payment_method")
		}
		return 200, `{"id":"sub_1","object":"subscription","status":"active"}`
	}
	return 500, `{"error":{"type":"api_error","message":"unexpected route ` + call + `"}}`
}

func (s *portalStripe) cardJSON(id string) string {
	card, owner := s.cards[id], `"cus_1"`
	if card.detached {
		owner = "null"
	}
	return fmt.Sprintf(`{"id":%q,"object":"payment_method","customer":%s,"type":"card","card":{"funding":%q,"fingerprint":%q}}`, id, owner, card.funding, card.fingerprint)
}

// deliver hands bex every event from the given one on, those its own writes
// add included.
func (s *portalStripe) deliver(c *StripeClient, from int) {
	s.t.Helper()
	for i := from; i < len(s.events); i++ {
		if err := c.RecordPortalPaymentMethodChange(context.Background(), s.events[i]); err != nil {
			s.t.Fatalf("event %d: %v", i+1, err)
		}
	}
}

func (s *portalStripe) requireDefaults(customer, subscription string) {
	s.t.Helper()
	if s.def != customer || s.subDef != subscription {
		s.t.Fatalf("defaults = Customer %q, Subscription %q, want %q and %q", s.def, s.subDef, customer, subscription)
	}
}

// writes counts the changes bex asked Stripe for.
func (s *portalStripe) writes() int {
	n := 0
	for _, call := range s.calls {
		if strings.HasPrefix(call, "POST ") {
			n++
		}
	}
	return n
}

// A card chosen in the portal passes the check Checkout makes, or the
// workspace keeps the card it had: the refused one is detached, the reason is
// recorded, and nothing says the payment method changed. Redelivered events
// change nothing.
func TestPortalKeepsTheOldCardWhenTheNewOneIsRefused(t *testing.T) {
	for _, tc := range []struct {
		card   string
		subDef string // the portal may drop the Subscription's own default
		reason store.PaymentMethodRejection
	}{
		{"pm_prepaid", "pm_old", store.PaymentMethodRejectedPrepaid},
		{"pm_flagged", "pm_old", store.PaymentMethodRejectedUnpaidBalance},
		{"pm_prepaid", "", store.PaymentMethodRejectedPrepaid},
	} {
		t.Run(tc.card+" over "+tc.subDef, func(t *testing.T) {
			c, s, stores := newPortalStripe(t)
			s.subDef = tc.subDef
			s.setDefault(tc.card)
			s.deliver(c, 0)
			s.requireDefaults("pm_old", tc.subDef)
			if !s.cards[tc.card].detached || s.cards["pm_old"].detached {
				t.Fatalf("detached: refused %v, old %v", s.cards[tc.card].detached, s.cards["pm_old"].detached)
			}
			if got := stores.cards.rejections["tea-a"]; got != tc.reason {
				t.Fatalf("rejection = %q, want %q", got, tc.reason)
			}
			if slices.Contains(stores.state.present, false) || len(stores.audit.events) != 0 {
				t.Fatalf("presence = %v, audits = %+v, want no absence and no change", stores.state.present, stores.audit.events)
			}
			// The notice may be gone by the time an event is redelivered.
			stores.cards.rejections = nil
			s.deliver(c, 0)
			s.requireDefaults("pm_old", tc.subDef)
			if len(stores.cards.rejections) != 0 || len(stores.audit.events) != 0 || slices.Contains(stores.state.present, false) {
				t.Fatalf("redelivery recorded rejections %v, audits %+v, presence %v", stores.cards.rejections, stores.audit.events, stores.state.present)
			}
		})
	}
}

// The workspace keeps its own card even once that card owes a write-off, and
// after two refused cards in a row.
func TestPortalRefusalKeepsTheCardInUse(t *testing.T) {
	c, s, stores := newPortalStripe(t)
	stores.cards.flagged["fp_old"] = true
	s.setDefault("pm_flagged")
	s.setDefault("pm_prepaid")
	s.deliver(c, 0)
	s.requireDefaults("pm_old", "pm_old")
	if got := stores.cards.rejections["tea-a"]; got != store.PaymentMethodRejectedPrepaid {
		t.Fatalf("rejection = %q, want the last card's", got)
	}
}

// With no card to go back to, the workspace has none: the payment gate hears
// it, and the Subscription names no detached card. The loss is audited once, to
// the member, when the change took a card away.
func TestPortalRefusalWithoutAnOldCardLeavesNone(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(*portalStripe)
		audits int
	}{
		{"none before", func(s *portalStripe) {
			s.def, s.subDef = "", ""
			s.setDefault("pm_prepaid")
		}, 0},
		{"old card removed since", func(s *portalStripe) {
			s.setDefault("pm_prepaid")
			s.detach("pm_old")
		}, 1},
		{"old card refused as well", func(s *portalStripe) {
			s.def, s.subDef = "pm_flagged", ""
			s.setDefault("pm_prepaid")
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, s, stores := newPortalStripe(t)
			tc.setup(s)
			for range 2 { // a redelivery changes nothing
				s.deliver(c, 0)
				s.requireDefaults("", "")
				if !s.cards["pm_prepaid"].detached || stores.cards.rejections["tea-a"] != store.PaymentMethodRejectedPrepaid {
					t.Fatalf("detached = %v, rejection = %q", s.cards["pm_prepaid"].detached, stores.cards.rejections["tea-a"])
				}
				if !slices.Equal(stores.state.present, []bool{false}) {
					t.Fatalf("recorded presence = %v, want [false]", stores.state.present)
				}
				if len(stores.audit.events) != tc.audits {
					t.Fatalf("audits = %+v, want %d", stores.audit.events, tc.audits)
				}
			}
			if tc.audits == 1 && stores.audit.events[0].Caller != portalOpenedBy {
				t.Fatalf("audit caller = %q, want the member", stores.audit.events[0].Caller)
			}
		})
	}
}

// An accepted card moves the Subscription and clears an earlier refusal. An
// event from before the refusal, delivered again, does not.
func TestPortalAcceptedCardClearsTheRefusal(t *testing.T) {
	c, s, stores := newPortalStripe(t)
	s.setDefault("pm_good")
	s.setDefault("pm_prepaid")
	s.deliver(c, 0)
	s.requireDefaults("pm_good", "pm_good")
	s.deliver(c, 0)
	if got := stores.cards.rejections["tea-a"]; got != store.PaymentMethodRejectedPrepaid {
		t.Fatalf("rejection after an older event = %q, want it kept", got)
	}
	chosen := len(s.events)
	s.setDefault("pm_better")
	s.deliver(c, chosen)
	s.requireDefaults("pm_better", "pm_better")
	if got := stores.cards.rejections["tea-a"]; got != "" {
		t.Fatalf("rejection after an accepted card = %q, want none", got)
	}
}

// Stripe does not order events: whichever arrives last, the Subscription ends
// on the card that is the default now, and a refused card the member has
// already replaced costs nothing.
func TestPortalEventsOutOfOrder(t *testing.T) {
	for _, first := range []string{"pm_good", "pm_prepaid"} {
		t.Run(first, func(t *testing.T) {
			c, s, stores := newPortalStripe(t)
			s.setDefault(first)
			s.setDefault("pm_better")
			for _, event := range []*stripe.Event{s.events[1], s.events[0]} {
				if err := c.RecordPortalPaymentMethodChange(context.Background(), event); err != nil {
					t.Fatal(err)
				}
			}
			s.requireDefaults("pm_better", "pm_better")
			if len(stores.cards.rejections) != 0 || slices.Contains(stores.state.present, false) {
				t.Fatalf("rejections = %v, presence = %v", stores.cards.rejections, stores.state.present)
			}
		})
	}
}

// A card chosen in a portal page opened before the workspace's card was removed
// waits as one from Checkout does (TestCheckoutCompletedAfterARemoval): until
// the wait ends each such card is detached, whichever event comes first and
// whatever its check would say. The Subscription and the audit log are left
// alone.
func TestPortalCardChosenDuringTheWaitIsDetached(t *testing.T) {
	until := time.Now().Add(time.Hour)
	for _, chosen := range [][]string{{"pm_good"}, {"pm_prepaid"}, {"pm_good", "pm_better"}} {
		t.Run(strings.Join(chosen, " then "), func(t *testing.T) {
			c, s, stores := newRemovedPortalStripe(t, &until)
			for _, id := range chosen {
				s.setDefault(id)
			}
			for range 2 { // a redelivery changes nothing
				s.deliver(c, 0)
				s.requireDefaults("", "")
				for _, id := range chosen {
					if !s.cards[id].detached {
						t.Fatalf("%s is still attached", id)
					}
				}
				if len(stores.audit.events) != 0 || len(stores.cards.rejections) != 0 || slices.Contains(stores.state.present, true) {
					t.Fatalf("audits = %+v, rejections = %v, presence = %v, want no change", stores.audit.events, stores.cards.rejections, stores.state.present)
				}
			}
			if slices.Contains(s.calls, "POST /v1/subscriptions/sub_1") {
				t.Fatal("the Subscription was written")
			}
		})
	}
}

// While the removal runs, the event of such a card fails and changes nothing.
// Stripe sends it again, by when the removal has ended and the card waits.
func TestPortalCardChosenDuringTheRemovalIsDeliveredAgain(t *testing.T) {
	c, s, stores := newPortalStripe(t)
	stores.state.eligibility = store.PaymentEligibility{Bound: true, Removing: true}
	s.setDefault("pm_good")
	if err := c.RecordPortalPaymentMethodChange(context.Background(), s.events[0]); !errors.Is(err, errRemovalInProgress) {
		t.Fatalf("err = %v, want %v", err, errRemovalInProgress)
	}
	s.requireDefaults("pm_good", "pm_old")
	if s.writes() != 0 || len(stores.audit.events) != 0 || len(stores.state.present) != 0 {
		t.Fatalf("writes = %d, audits = %+v, presence = %v, want none", s.writes(), stores.audit.events, stores.state.present)
	}

	// The removal had listed its cards before pm_good was chosen.
	if err := c.DetachPaymentMethods(context.Background(), "tea-a", []string{"pm_old"}); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(time.Hour)
	stores.state.eligibility = store.PaymentEligibility{Bound: true, Removed: true, LockedUntil: &until}
	s.deliver(c, 0)
	s.requireDefaults("", "")
	if !s.cards["pm_good"].detached || len(stores.audit.events) != 0 {
		t.Fatalf("detached = %t, audits = %+v, want the card gone and no change", s.cards["pm_good"].detached, stores.audit.events)
	}
}

// Once the wait has ended, a card chosen in the portal counts again.
func TestPortalCardChosenAfterTheWaitIsAccepted(t *testing.T) {
	c, s, stores := newRemovedPortalStripe(t, nil)
	s.setDefault("pm_good")
	s.deliver(c, 0)
	s.requireDefaults("pm_good", "")
	if s.cards["pm_good"].detached || len(stores.audit.events) != 1 || !slices.Equal(stores.state.present, []bool{true}) {
		t.Fatalf("detached = %t, audits = %+v, presence = %v", s.cards["pm_good"].detached, stores.audit.events, stores.state.present)
	}
}

// Whichever Stripe call fails, the delivery fails so that Stripe repeats it,
// the Subscription is never moved to the refused card, and the repeat ends
// where an undisturbed delivery does. A failed read has changed nothing.
func TestPortalRefusalSurvivesAStripeErrorAtEachCall(t *testing.T) {
	for _, removeOld := range []bool{false, true} {
		start := func() (*StripeClient, *portalStripe, *portalStores) {
			c, s, stores := newPortalStripe(t)
			s.setDefault("pm_prepaid")
			if removeOld {
				s.detach("pm_old")
			}
			return c, s, stores
		}
		c, undisturbed, _ := start()
		undisturbed.deliver(c, 0)
		for i, call := range undisturbed.calls {
			t.Run(fmt.Sprintf("old card removed %v/%d %s", removeOld, i, call), func(t *testing.T) {
				c, s, stores := start()
				s.failAt = i
				err := c.RecordPortalPaymentMethodChange(context.Background(), s.events[0])
				if err == nil {
					t.Fatal("the failed delivery was acknowledged")
				}
				if s.subDef == "pm_prepaid" {
					t.Fatal("the Subscription charges the refused card")
				}
				if strings.HasPrefix(call, "GET ") && (s.writes() != 0 || len(stores.state.present) != 0 || len(stores.cards.rejections) != 0 || len(stores.audit.events) != 0) {
					t.Fatalf("a failed read left %d writes, presence %v, rejections %v, audits %+v", s.writes(), stores.state.present, stores.cards.rejections, stores.audit.events)
				}
				s.failAt = -1
				s.deliver(c, 0)
				s.requireDefaults(undisturbed.def, undisturbed.subDef)
				if !s.cards["pm_prepaid"].detached || stores.cards.rejections["tea-a"] != store.PaymentMethodRejectedPrepaid {
					t.Fatalf("after the repeat: detached %v, rejection %q", s.cards["pm_prepaid"].detached, stores.cards.rejections["tea-a"])
				}
			})
		}
	}
}

// A refusal bex could not record, and a card it could not check, fail the
// delivery before Stripe is told anything.
func TestPortalScreeningFailsWhenTheStoreDoes(t *testing.T) {
	down := errors.New("store down")
	for name, breakStore := range map[string]func(*portalStores){
		"rejection": func(p *portalStores) { p.cards.recordErr = down },
		"check":     func(p *portalStores) { p.cards.checkErr = down },
		"presence":  func(p *portalStores) { p.state.presentErr = down },
	} {
		t.Run(name, func(t *testing.T) {
			c, s, stores := newPortalStripe(t)
			breakStore(stores)
			s.setDefault("pm_flagged")
			before := maps.Clone(s.metadata)
			if err := c.RecordPortalPaymentMethodChange(context.Background(), s.events[0]); !errors.Is(err, down) {
				t.Fatalf("err = %v, want the store's", err)
			}
			if s.writes() != 0 || !maps.Equal(before, s.metadata) {
				t.Fatalf("Stripe writes = %d, want none", s.writes())
			}
		})
	}
}
