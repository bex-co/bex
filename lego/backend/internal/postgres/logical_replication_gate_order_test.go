/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License"); you may not use this file except in compliance with the License. You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// An enable request's own validity is judged before every plan gate — the
// workspace plan feature last of all — so an invalid request answers its own
// 400 naming the field on any plan, never masked by the plan refusal a valid
// request meets. The control-plane bearer already authenticated the caller
// (the handler), and requirePublishable already judged the database's state,
// before checkLogicalReplicationRequest runs.
func TestInvalidEnableMeetsNoPlanGate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		plan     string
		mutateDB func(*appv1alpha1.Database)
		req      LogicalReplicationRequest
		code     string
		calls    int
	}{
		{
			name: "an unknown publisher role on Hobby",
			plan: "hobby",
			req:  LogicalReplicationRequest{Enable: true, PublisherRole: "nobody", Schemas: []string{"public"}},
			code: LogicalReplicationRoleUnknownCode,
		},
		{
			name: "no schemas on Hobby",
			plan: "hobby",
			req:  LogicalReplicationRequest{Enable: true, PublisherRole: "cdc_reader"},
			code: logicalReplicationInvalidRequestCode,
		},
		{
			name: "an overlong schema name on Hobby",
			plan: "hobby",
			req:  LogicalReplicationRequest{Enable: true, PublisherRole: "cdc_reader", Schemas: []string{strings.Repeat("s", 64)}},
			code: logicalReplicationInvalidRequestCode,
		},
		{
			name: "an empty enable on Hobby",
			plan: "hobby",
			req:  LogicalReplicationRequest{Enable: true},
			code: logicalReplicationInvalidRequestCode,
		},
		{
			name: "a malformed subscription on Hobby",
			plan: "hobby",
			req: LogicalReplicationRequest{Enable: true, Subscription: &LogicalSubscriptionRequest{
				Name: "sub1", Publication: "pub1", PublisherURL: "not-a-url",
			}},
			code: logicalReplicationInvalidRequestCode,
		},
		{
			name:     "an unknown publisher role on a free database",
			plan:     "pro",
			mutateDB: func(d *appv1alpha1.Database) { d.Spec.Plan = "free" },
			req:      LogicalReplicationRequest{Enable: true, PublisherRole: "nobody", Schemas: []string{"public"}},
			code:     LogicalReplicationRoleUnknownCode,
		},
		{
			name:  "a valid request on Hobby still meets the gate",
			plan:  "hobby",
			req:   LogicalReplicationRequest{Enable: true, PublisherRole: "cdc_reader", Schemas: []string{"public"}, AllTables: true},
			code:  LogicalReplicationPlanRequiredCode,
			calls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := publisherDatabase("dpg-lr")
			if tc.mutateDB != nil {
				tc.mutateDB(d)
			}
			svc, sink := newLogicalReplicationService(t, tc.plan, d)
			calls := 0
			svc.Plans = core.WorkspacePlanFunc(func(_ context.Context, id string) (string, error) {
				calls++
				if id != lrWorkspace {
					return "", errors.New("unexpected workspace " + id)
				}
				return tc.plan, nil
			})
			req := tc.req
			req.Database = d.Name
			if _, err := svc.SetLogicalReplication(context.Background(), req); codeOf(err) != tc.code {
				t.Fatalf("SetLogicalReplication = %v, want %s", err, tc.code)
			}
			if calls != tc.calls {
				t.Fatalf("plan source consulted %d times, want %d", calls, tc.calls)
			}
			if len(sink.events) != 0 {
				t.Errorf("a refusal recorded %d audit rows", len(sink.events))
			}
		})
	}
}
