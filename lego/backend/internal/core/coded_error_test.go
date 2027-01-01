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

package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestCodedErrorEnvelope verifies the general CodedError envelope independent
// of the plan-limit use-case: Error(), errors.Is through the sentinel, and the
// Extensions() shape the GraphQL formatter reads (gqlerrors.ExtendedError).
func TestCodedErrorEnvelope(t *testing.T) {
	ce := NewPlanLimitError("the hobby plan is limited to 1 workspace member(s)", "hobby", 1)

	if ce.Error() != "the hobby plan is limited to 1 workspace member(s)" {
		t.Errorf("Error() = %q", ce.Error())
	}
	if !errors.Is(ce, ErrBadRequest) {
		t.Error("errors.Is(ce, ErrBadRequest): want true")
	}

	ext := ce.Extensions()
	if ext["code"] != "PLAN_LIMIT" {
		t.Errorf("extensions[code] = %v, want PLAN_LIMIT", ext["code"])
	}
	if ext["plan"] != "hobby" {
		t.Errorf("extensions[plan] = %v, want hobby", ext["plan"])
	}
	if ext["limit"] != 1 {
		t.Errorf("extensions[limit] = %v, want 1", ext["limit"])
	}
}

// A coded GraphQL error names its code under errorCode too, where Render's
// dashboard reads it (w2/087), and keeps code and its params; REST's body and
// MCP's text carry the code as before, with no errorCode.
func TestCodedErrorCarriesRendersErrorCodeOnGraphQLOnly(t *testing.T) {
	err := NewBadRequestError("too_many_resources", "query covers 51 resources; at most 50 resources are allowed", map[string]any{"resources": 51, "maxResources": 50})

	ext := err.Extensions()
	if ext["code"] != "too_many_resources" || ext["errorCode"] != "too_many_resources" {
		t.Fatalf("GraphQL extensions = %#v, want code and errorCode too_many_resources", ext)
	}
	if ext["resources"] != 51 || ext["maxResources"] != 50 {
		t.Fatalf("GraphQL extensions = %#v, want the params kept", ext)
	}
	// The join-hinted refusal carries both keys whether or not it wraps a
	// coded error.
	for _, refused := range []error{ErrForbidden, NewForbiddenError("PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", "admin required", nil)} {
		hinted := WithJoinHint(refused, "tea-org-pub").(interface{ Extensions() map[string]any })
		if ext := hinted.Extensions(); ext["code"] == nil || ext["errorCode"] != ext["code"] {
			t.Fatalf("join-hinted %v extensions = %#v, want errorCode beside code", refused, ext)
		}
	}

	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	var body map[string]any
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if _, has := body["errorCode"]; has || body["code"] != "too_many_resources" {
		t.Fatalf("REST body = %#v, want code too_many_resources and no errorCode", body)
	}
	if got := MCPError(err).Error(); got != "too_many_resources: query covers 51 resources; at most 50 resources are allowed" {
		t.Fatalf("MCP text = %q", got)
	}
}

// A refusal Render's errorCode list names spells errorCode as Render does
// (w2/095): Render's dashboard accepts a code only from its list. code, REST's
// body and MCP's text keep bex's spelling, which installed mobile builds and
// MCP agents read.
func TestErrorCodeSpellsARefusalAsRendersListNamesIt(t *testing.T) {
	for _, c := range []struct {
		err             *CodedError
		code, errorCode string
	}{
		{NewPaymentRequiredError(), "PAYMENT_REQUIRED", "payment_info_required"},
		{ErrLogsUnavailable.(*CodedError), "LOGS_UNAVAILABLE", "logs_unavailable"},
		{NewConflictError("CUSTOM_DOMAIN_IN_USE", "this domain already exists on another site", nil), "CUSTOM_DOMAIN_IN_USE", "domain_name_conflict"},
		{NewTooManyRequestsError("RATE_LIMITED", "rate limit exceeded", nil), "RATE_LIMITED", "rate_limited"},
		{NewBadRequestError("too_many_resources", "too many resources", nil), "too_many_resources", "too_many_resources"},
	} {
		if ext := c.err.Extensions(); ext["code"] != c.code || ext["errorCode"] != c.errorCode {
			t.Errorf("%s: GraphQL extensions = %v, want code %s and errorCode %s", c.code, ext, c.code, c.errorCode)
		}
		rec := httptest.NewRecorder()
		WriteErr(rec, c.err)
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != c.code {
			t.Errorf("%s: REST body = %s, want bex's code", c.code, rec.Body)
		}
		if got := MCPError(c.err).Error(); !strings.HasPrefix(got, c.code+": ") {
			t.Errorf("%s: MCP text = %q, want bex's code", c.code, got)
		}
	}
}

// TestPlainErrDoesNotImplementExtendedError guards against accidentally
// broadening the interface — constErr should stay a plain error.
func TestPlainErrDoesNotImplementExtendedError(t *testing.T) {
	type extendedError interface {
		error
		Extensions() map[string]any
	}
	if _, ok := Err("plain").(extendedError); ok {
		t.Error("constErr unexpectedly implements ExtendedError")
	}
}

func TestPaymentRequiredCrossSurfaceEnvelope(t *testing.T) {
	err := NewPaymentRequiredError()
	if !errors.Is(err, ErrPaymentRequired) {
		t.Fatal("payment error does not wrap ErrPaymentRequired")
	}
	const says = "You must enter payment information to perform this request. Add a payment method on the Billing page of the bex dashboard, then retry."
	if err.Error() != says {
		t.Fatalf("message = %q, want %q", err.Error(), says)
	}
	ext := err.Extensions()
	if ext["code"] != "PAYMENT_REQUIRED" || ext["checkoutTool"] != "create_billing_checkout_session" {
		t.Fatalf("GraphQL/MCP extensions = %#v", ext)
	}

	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("REST status = %d, want 402", rec.Code)
	}
	var body map[string]any
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if body["id"] != "payment_required" || body["code"] != "PAYMENT_REQUIRED" || body["message"] != says || body["error"] != says {
		t.Fatalf("REST body = %#v", body)
	}
	params, ok := body["params"].(map[string]any)
	if !ok || params["checkoutTool"] != "create_billing_checkout_session" {
		t.Fatalf("REST params = %#v", body["params"])
	}

	// MCP alone names the tool, once: however often MCPError runs on the error,
	// and whatever wraps it in between.
	const onMCP = says + " You can also call create_billing_checkout_session for a link to add one."
	once := MCPError(err)
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"once":                 {once, "PAYMENT_REQUIRED: " + onMCP},
		"twice":                {MCPError(once), "PAYMENT_REQUIRED: " + onMCP},
		"wrapped, then again":  {MCPError(fmt.Errorf("service web: %w", once)), "PAYMENT_REQUIRED: service web: PAYMENT_REQUIRED: " + onMCP},
		"wrapped, then mapped": {MCPError(fmt.Errorf("service web: %w", err)), "PAYMENT_REQUIRED: service web: " + onMCP},
	} {
		if c.err.Error() != c.want || !errors.Is(c.err, ErrPaymentRequired) {
			t.Errorf("MCP text, %s = %q, want %q", name, c.err, c.want)
		}
	}
}

// A workspace that removed its card cannot add one before the wait ends, so its
// refusal offers no Checkout on any surface, MCP included.
func TestPaymentRequiredUntilNamesTheDateAndNoTool(t *testing.T) {
	err := NewPaymentRequiredUntilError(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	const says = "You must enter payment information to perform this request. This workspace's payment method was removed, and a new one can be added from January 1, 2027."
	if err.Error() != says {
		t.Errorf("message = %q, want %q", err, says)
	}
	if got := MCPError(err).Error(); got != "PAYMENT_REQUIRED: "+says {
		t.Errorf("MCP text = %q, want the code and %q alone", got, says)
	}
}

func TestBillingEnforcedCrossSurfaceEnvelope(t *testing.T) {
	err := NewBillingEnforcedError()
	if !errors.Is(err, ErrBillingEnforced) {
		t.Fatal("billing enforcement error does not wrap ErrBillingEnforced")
	}
	if err.Error() != BillingEnforcedMessage || err.Extensions()["code"] != BillingErrorEnforced {
		t.Fatalf("billing enforcement error = %q extensions=%#v", err.Error(), err.Extensions())
	}

	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	if rec.Code != http.StatusConflict {
		t.Fatalf("REST status = %d, want 409", rec.Code)
	}
	var body map[string]any
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if body["id"] != "conflict" || body["code"] != BillingErrorEnforced || body["message"] != BillingEnforcedMessage {
		t.Fatalf("REST body = %#v", body)
	}
}

// A bound on concurrent work answers 429 with its code on every surface, and
// the message reaches the client (it is a refusal, not an internal failure).
func TestTooManyRequestsCrossSurfaceEnvelope(t *testing.T) {
	err := NewTooManyRequestsError("SANDBOX_GROUP_CONCURRENCY_LIMIT", "the group is at its limit of 2 active sandboxes", map[string]any{"limit": 2})
	if !errors.Is(err, ErrTooManyRequests) || errors.Is(err, ErrBadRequest) || errors.Is(err, ErrConflict) {
		t.Fatalf("class = %v, want only ErrTooManyRequests", err)
	}
	if !IsPublicError(err) {
		t.Fatal("a 429 refusal must reach the client, not be redacted to \"internal error\"")
	}
	if got := ErrorStatus(err); got != http.StatusTooManyRequests {
		t.Fatalf("ErrorStatus = %d, want 429", got)
	}
	if ext := err.Extensions(); ext["code"] != "SANDBOX_GROUP_CONCURRENCY_LIMIT" || ext["limit"] != 2 {
		t.Fatalf("GraphQL extensions = %#v", ext)
	}
	if got := MCPError(err).Error(); got != "SANDBOX_GROUP_CONCURRENCY_LIMIT: the group is at its limit of 2 active sandboxes" {
		t.Fatalf("MCP text = %q", got)
	}

	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	var body map[string]any
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if rec.Code != http.StatusTooManyRequests || body["id"] != "too_many_requests" || body["code"] != "SANDBOX_GROUP_CONCURRENCY_LIMIT" {
		t.Fatalf("REST = %d %#v", rec.Code, body)
	}
}
