package metricsstream

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestInvalidPutMeetsNoPlanGate pins Put's ladder past authorization: pure
// request validation the verb can decide from the fetched current setting
// and the input — the merged provider is one of the nine, a url is present
// and well-formed (https scheme and endpoint syntax), a Datadog token is
// supplied or kept — answers its own 400 on any plan, never masked by the
// Pro plan-feature refusal a valid write meets. The URL's
// resolution/public-host check stays behind the gate with the writes, as
// logstreams' endpoint check keeps its lookup half there. A counting plan
// source proves the gate is consulted zero times for an invalid write and
// once for a valid one; authorization still runs first, so a caller Put
// would refuse reads that refusal even with an invalid body.
func TestInvalidPutMeetsNoPlanGate(t *testing.T) {
	planCalls := 0
	newCounting := func(plan string) (*Service, *memStore, *memKV) {
		svc, st, kv := newTest(plan)
		svc.Plans = core.WorkspacePlanFunc(func(_ context.Context, _ string) (string, error) {
			planCalls++
			return plan, nil
		})
		return svc, st, kv
	}

	invalids := []struct {
		name    string
		in      Input
		wantSub string
	}{
		{"unknown provider", Input{Provider: str("SPLUNK"), URL: str("https://otel.example.com")}, "provider must be one of"},
		{"no url anywhere", Input{Provider: str(ProviderCustom)}, "url is required"},
		{"datadog without token", Input{Provider: str(ProviderDatadog), URL: str("https://api.datadoghq.com")}, "token"},
		{"http url", Input{Provider: str(ProviderCustom), URL: str("http://otel.example.com")}, "https://"},
		{"url without host", Input{Provider: str(ProviderCustom), URL: str("https://")}, "host:port"},
	}
	for _, tc := range invalids {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, kv := newCounting("hobby")
			planCalls = 0
			_, err := svc.Put(as("admin"), testWS, tc.in)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("Put %s = %v, want the 400 naming %q, never the plan refusal", tc.name, err, tc.wantSub)
			}
			if planCalls != 0 {
				t.Fatalf("invalid Put consulted the plan gate %d times, want 0", planCalls)
			}
			if len(kv.m) != 0 {
				t.Fatalf("an invalid Put stored a token: %v", kv.m)
			}
		})
	}

	t.Run("valid write meets the plan gate exactly once", func(t *testing.T) {
		svc, st, _ := newCounting("hobby")
		planCalls = 0
		_, err := svc.Put(as("admin"), testWS, Input{Provider: str(ProviderCustom), URL: str("https://otel.example.com"), Token: str("t")})
		if err == nil || !strings.Contains(err.Error(), "Pro") {
			t.Fatalf("Hobby valid Put = %v, want the Pro plan refusal", err)
		}
		if planCalls != 1 {
			t.Fatalf("valid Put consulted the plan gate %d times, want 1", planCalls)
		}
		if len(st.rows) != 0 {
			t.Fatalf("a plan-refused Put wrote a row: %v", st.rows)
		}
	})

	t.Run("a well-formed url whose host resolves private meets the plan gate first", func(t *testing.T) {
		svc, _, _ := newCounting("hobby")
		planCalls = 0
		_, err := svc.Put(as("admin"), testWS, Input{Provider: str(ProviderCustom), URL: str("https://private.example.com")})
		if err == nil || !strings.Contains(err.Error(), "Pro") {
			t.Fatalf("Hobby Put to a private-resolving host = %v, want the Pro plan refusal (the lookup half stays behind the gate)", err)
		}
		if planCalls != 1 {
			t.Fatalf("private-resolving Put consulted the plan gate %d times, want 1", planCalls)
		}
	})

	t.Run("authorization still runs before validation", func(t *testing.T) {
		svc, _, _ := newCounting("pro")
		planCalls = 0
		_, err := svc.Put(as("member"), testWS, Input{Provider: str("SPLUNK")})
		if !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("non-Admin invalid Put = %v, want the authz refusal, never the field's 400", err)
		}
		if planCalls != 0 {
			t.Fatalf("a refused caller consulted the plan gate %d times, want 0", planCalls)
		}
	})
}
