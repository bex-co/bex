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

package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// w22/m1215: a logical-replication refusal names the request's field, and a
// schema by its index in the request's own order, never the value: a role, a
// schema or a subscription name may be a secret pasted into the wrong field
// (ADR006 § A refusal names the field). Codes are unchanged.
func TestLogicalReplicationRefusalsNameTheFieldNotTheValue(t *testing.T) {
	marker := valueFreeMarker
	enable := LogicalReplicationRequest{Database: "dpg-lr", Enable: true, PublisherRole: "cdc_reader", Schemas: []string{"public"}, AllTables: true}
	for _, tc := range []struct {
		name    string
		req     func(LogicalReplicationRequest) LogicalReplicationRequest
		code    string
		message string
		params  map[string]any
	}{
		{"publisherRole", func(r LogicalReplicationRequest) LogicalReplicationRequest { r.PublisherRole = marker; return r },
			LogicalReplicationRoleUnknownCode, "publisherRole is not one of this database's credentials", map[string]any{"field": "publisherRole"}},
		{"subscriberRole", func(r LogicalReplicationRequest) LogicalReplicationRequest {
			return LogicalReplicationRequest{Database: r.Database, Enable: true, SubscriberRole: marker}
		}, LogicalReplicationRoleUnknownCode, "subscriberRole is not one of this database's credentials", map[string]any{"field": "subscriberRole"}},
		// The entry is judged where the caller sent it, not where sorting
		// would put it (first).
		{"schemas", func(r LogicalReplicationRequest) LogicalReplicationRequest {
			r.Schemas = []string{"public", "sales", "a" + marker + strings.Repeat("x", 64)}
			return r
		}, logicalReplicationInvalidRequestCode, "schemas[2] is not a valid PostgreSQL schema name", map[string]any{"field": "schemas", "index": 2}},
		{"subscription.name", func(r LogicalReplicationRequest) LogicalReplicationRequest {
			return LogicalReplicationRequest{Database: r.Database, Enable: true, Subscription: &LogicalSubscriptionRequest{Name: marker}}
		}, logicalReplicationInvalidRequestCode, "subscription.name is not a lowercase PostgreSQL identifier", map[string]any{"field": "subscription.name"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newLogicalReplicationService(t, "pro", publisherDatabase("dpg-lr"))
			_, err := svc.SetLogicalReplication(context.Background(), tc.req(enable))
			params := paramsOf(err)
			if codeOf(err) != tc.code || !strings.HasPrefix(err.Error(), tc.message) {
				t.Fatalf("SetLogicalReplication = %v, want %s %q", err, tc.code, tc.message)
			}
			if text := strings.ToLower(err.Error() + fmt.Sprint(params)); strings.Contains(text, strings.ToLower(marker)) {
				t.Fatalf("the refusal repeats the value: %v %v", err, params)
			}
			for key, want := range tc.params {
				if params[key] != want {
					t.Errorf("params[%s] = %v, want %v", key, params[key], want)
				}
			}

			// The handler answers the same refusal, which repeats nothing.
			raw, _ := json.Marshal(tc.req(enable))
			body := string(raw)
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, LogicalReplicationPath, strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer cp-token")
			LogicalReplicationHandler(svc, "cp-token").ServeHTTP(rec, r)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.code) || strings.Contains(strings.ToLower(rec.Body.String()), strings.ToLower(marker)) {
				t.Fatalf("POST = %d %s, want 400 %s repeating no value", rec.Code, rec.Body, tc.code)
			}
		})
	}
}
