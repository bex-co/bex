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

package apps

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestSetIPAllowListAuthorizesBeforeJudgingCIDRs pins the guard order for
// the inbound ipAllowList write: the can_create authorization runs before
// any CIDR or argument-shape judgment, so an unauthorized caller reads the
// authz refusal — with its denied audit row — never the argument's 400. An
// authorized caller still reads each 400 byte-identical. The REST PATCH and
// MCP update_service surfaces already authorize first (the settings
// preflight's authorizeToChange precedes its row checks); the verb itself
// and the GraphQL setServiceIpAllowList resolver, which judged CIDR
// validity and argument shape before authorizing, are the slices held here.
func TestSetIPAllowListAuthorizesBeforeJudgingCIDRs(t *testing.T) {
	ctx := listAuthzIdentityCtx()
	bad := core.AllowListFromCIDRs([]string{"not-a-cidr"})

	deniedAudit := func(t *testing.T, sink *captureAuditSink, label string) {
		t.Helper()
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditDenied {
				return
			}
		}
		t.Errorf("%s: expected a denied audit row, got %+v", label, sink.events)
	}

	t.Run("verb: authz beats the CIDR refusal", func(t *testing.T) {
		newSvc := func(authz core.Checker) (*Service, *captureAuditSink) {
			svc, _ := newService(nil, sampleApp("web"))
			sink := &captureAuditSink{}
			svc.Audit = sink
			if authz != nil {
				svc.Authz = authz
			}
			return svc, sink
		}

		denySvc, sinkDeny := newSvc(denyAllAppsLists{})
		_, err := denySvc.SetIPAllowList(ctx, "web", bad)
		if err == nil || errors.Is(err, core.ErrBadRequest) || !errors.Is(err, core.ErrForbidden) {
			t.Errorf("unauthorized SetIPAllowList(bad CIDR) => %v, want FORBIDDEN (not the CIDR 400)", err)
		}
		deniedAudit(t, sinkDeny, "unauthorized SetIPAllowList")

		allowSvc, _ := newSvc(nil)
		if _, err := allowSvc.SetIPAllowList(ctx, "web", bad); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("authorized SetIPAllowList(bad CIDR) => %v, want ErrBadRequest", err)
		}
	})

	t.Run("GraphQL setServiceIpAllowList: authz beats shape and CIDR refusals", func(t *testing.T) {
		cells := []struct {
			name     string
			mutation string
			want     string // the authorized call's argument refusal
		}{
			{"neither argument", `mutation { setServiceIpAllowList(id: "web") { id } }`, "needs entries or cidrs"},
			{"conflicting forms", `mutation { setServiceIpAllowList(id: "web", cidrs: ["203.0.113.0/24"], entries: [{cidrBlock: "10.0.0.0/8"}]) { id } }`, "conflicting"},
			{"invalid CIDR", `mutation { setServiceIpAllowList(id: "web", cidrs: ["not-a-cidr"]) { id } }`, "is not a valid CIDR block"},
		}

		newSvc := func(authz core.Checker) (*Service, *captureAuditSink) {
			svc, _ := newService(nil, sampleApp("web"))
			sink := &captureAuditSink{}
			svc.Audit = sink
			if authz != nil {
				svc.Authz = authz
			}
			return svc, sink
		}

		denySvc, sinkDeny := newSvc(denyAllAppsLists{})
		schemaDeny := blueprintSchema(t, denySvc)
		for _, tc := range cells {
			sinkDeny.events = nil
			res := graphql.Do(graphql.Params{Schema: schemaDeny, Context: ctx, RequestString: tc.mutation})
			raw, _ := json.Marshal(res.Errors)
			if len(res.Errors) == 0 || !strings.Contains(string(raw), "FORBIDDEN") || strings.Contains(string(raw), tc.want) {
				t.Errorf("unauthorized setServiceIpAllowList (%s) => %s, want FORBIDDEN (not %q)", tc.name, raw, tc.want)
			}
			deniedAudit(t, sinkDeny, "unauthorized GraphQL setServiceIpAllowList ("+tc.name+")")
		}

		allowSvc, _ := newSvc(nil)
		schemaAllow := blueprintSchema(t, allowSvc)
		for _, tc := range cells {
			res := graphql.Do(graphql.Params{Schema: schemaAllow, Context: ctx, RequestString: tc.mutation})
			raw, _ := json.Marshal(res.Errors)
			if len(res.Errors) == 0 || !strings.Contains(string(raw), tc.want) {
				t.Errorf("authorized setServiceIpAllowList (%s) => %s, want %q", tc.name, raw, tc.want)
			}
		}
	})
}
