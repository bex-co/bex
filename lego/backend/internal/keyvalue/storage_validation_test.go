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

package keyvalue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/tiers"
)

func requireCodedStorageErr(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("err = nil, want %s", wantCode)
	}
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want ErrBadRequest (%s)", err, wantCode)
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != wantCode || coded.Params["field"] != "storageGB" {
		t.Fatalf("err = %v, want code %s naming field storageGB", err, wantCode)
	}
}

func TestCheckStorage(t *testing.T) {
	maxGB := tiers.Valkey.MaxStorageGB("starter")
	for _, tc := range []struct {
		name      string
		plan      string
		storageGB int32
		wantCode  string
	}{
		{"negative on free", "free", -1, storageInvalidCode},
		{"negative on omitted plan", "", -5, storageInvalidCode},
		{"negative on paid plan", "starter", -1, storageInvalidCode},
		{"zero on free", "free", 0, ""},
		{"zero on omitted plan", "", 0, ""},
		{"zero on paid plan", "starter", 0, ""},
		{"positive 1 on free", "free", 1, freeInMemoryCode},
		{"positive 5 on free", "free", 5, freeInMemoryCode},
		{"huge on free", "free", 999999, freeInMemoryCode},
		{"positive on omitted plan", "", 1, freeInMemoryCode},
		{"plan floor on starter", "starter", 1, ""},
		{"override within cap on starter", "starter", 5, ""},
		{"at cap on starter", "starter", maxGB, ""},
		{"at cap on Render alias 256mb", "256mb", maxGB, ""},
		{"above cap on starter", "starter", maxGB + 1, storageLimitExceededCode},
		{"huge on starter", "starter", 999999, storageLimitExceededCode},
		{"above cap on standard", "standard", maxGB + 1, storageLimitExceededCode},
		{"above cap on Render alias 1g", "1g", maxGB + 1, storageLimitExceededCode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckStorage(tc.plan, tc.storageGB)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("CheckStorage(%q, %d) = %v, want nil", tc.plan, tc.storageGB, err)
				}
				return
			}
			requireCodedStorageErr(t, err, tc.wantCode)
		})
	}
}

// Regression test for w34-routine/029: CreateKeyValue must reject negative
// storageGB on every plan, any positive storageGB on free (in-memory), and
// paid storageGB above tiers.Valkey.MaxStorageGB across Service, MCP, REST
// (/v1/key-value and /v1/redis), and GraphQL, for both live and dryRun calls.
func TestCreateKeyValueStorageValidationAcrossSurfaces(t *testing.T) {
	maxGB := tiers.Valkey.MaxStorageGB("starter")

	t.Run("service live and dryRun", func(t *testing.T) {
		svc, cl := newService()
		ctx := context.Background()

		// Invalid cases fail on both dryRun and live creates with zero CRs written.
		for _, tc := range []struct {
			name      string
			plan      string
			storageGB int32
			wantCode  string
		}{
			{"negative on free", "free", -1, storageInvalidCode},
			{"negative on omitted plan", "", -1, storageInvalidCode},
			{"negative on starter", "starter", -1, storageInvalidCode},
			{"1 GB on free", "free", 1, freeInMemoryCode},
			{"999999 GB on free", "free", 999999, freeInMemoryCode},
			{"999999 GB on omitted plan", "", 999999, freeInMemoryCode},
			{"over cap on starter", "starter", maxGB + 1, storageLimitExceededCode},
			{"999999 GB on starter", "starter", 999999, storageLimitExceededCode},
		} {
			for _, dryRun := range []bool{true, false} {
				_, err := svc.CreateKeyValue(ctx, CreateKeyValueRequest{
					Name:      "kv-bad",
					Plan:      tc.plan,
					StorageGB: tc.storageGB,
					DryRun:    dryRun,
				})
				requireCodedStorageErr(t, err, tc.wantCode)
			}
		}
		if got := countKeyValues(t, cl); got != 0 {
			t.Fatalf("invalid creates wrote %d KeyValues, want 0", got)
		}

		// Valid cases succeed: 0 on free, 0 and maxGB on starter.
		if _, err := svc.CreateKeyValue(ctx, CreateKeyValueRequest{Name: "kv-free-zero", Plan: "free", StorageGB: 0, DryRun: true}); err != nil {
			t.Fatalf("free storageGB=0 dryRun: %v", err)
		}
		if _, err := svc.CreateKeyValue(ctx, CreateKeyValueRequest{Name: "kv-free-live", Plan: "free", StorageGB: 0}); err != nil {
			t.Fatalf("free storageGB=0 live: %v", err)
		}
		created, err := svc.CreateKeyValue(ctx, CreateKeyValueRequest{Name: "kv-paid-cap", Plan: "starter", StorageGB: maxGB})
		if err != nil {
			t.Fatalf("starter storageGB=%d live: %v", maxGB, err)
		}
		if got := kvSpec(t, cl, created.ID).StorageGB; got != maxGB {
			t.Fatalf("stored spec.storageGB = %d, want %d", got, maxGB)
		}
	})

	t.Run("storage validation runs before payment gate", func(t *testing.T) {
		svc, _ := newService()
		svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
		gate := &rejectingPaymentGate{}
		svc.Payment = gate
		_, err := svc.CreateKeyValue(ctxAs("user-a"), CreateKeyValueRequest{Name: "kv-neg", Plan: "starter", StorageGB: -1, DryRun: true})
		requireCodedStorageErr(t, err, storageInvalidCode)
		_, err = svc.CreateKeyValue(ctxAs("user-a"), CreateKeyValueRequest{Name: "kv-over", Plan: "starter", StorageGB: maxGB + 1, DryRun: true})
		requireCodedStorageErr(t, err, storageLimitExceededCode)
		if len(gate.calls) != 0 {
			t.Fatalf("invalid storageGB consulted payment gate: %v", gate.calls)
		}
	})

	t.Run("REST /v1/key-value and /v1/redis", func(t *testing.T) {
		svc, cl := newService()
		for _, base := range []string{"/v1/key-value", "/v1/redis"} {
			for _, suffix := range []string{"", "?dryRun=true"} {
				path := base + suffix
				for _, tc := range []struct {
					body     string
					wantCode string
				}{
					{`{"ownerId":"tea-test","name":"kv-neg-free","plan":"free","storageGB":-1}`, storageInvalidCode},
					{`{"ownerId":"tea-test","name":"kv-neg-paid","plan":"starter","storageGB":-1}`, storageInvalidCode},
					{`{"ownerId":"tea-test","name":"kv-one-free","plan":"free","storageGB":1}`, freeInMemoryCode},
					{`{"ownerId":"tea-test","name":"kv-big-free","plan":"free","storageGB":999999}`, freeInMemoryCode},
					{fmt.Sprintf(`{"ownerId":"tea-test","name":"kv-over-paid","plan":"starter","storageGB":%d}`, maxGB+1), storageLimitExceededCode},
					{`{"ownerId":"tea-test","name":"kv-big-paid","plan":"starter","storageGB":999999}`, storageLimitExceededCode},
				} {
					w := serveREST(svc, http.MethodPost, path, tc.body)
					if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), tc.wantCode) {
						t.Fatalf("POST %s %s => %d %s, want 400 %s", path, tc.body, w.Code, w.Body.String(), tc.wantCode)
					}
				}
			}
		}
		if got := countKeyValues(t, cl); got != 0 {
			t.Fatalf("invalid REST creates wrote %d KeyValues, want 0", got)
		}
		if w := serveREST(svc, http.MethodPost, "/v1/key-value?dryRun=true", `{"ownerId":"tea-test","name":"kv-ok-free","plan":"free","storageGB":0}`); w.Code != http.StatusOK {
			t.Fatalf("POST /v1/key-value?dryRun=true storageGB=0 => %d %s", w.Code, w.Body.String())
		}
		if w := serveREST(svc, http.MethodPost, "/v1/key-value?dryRun=true", fmt.Sprintf(`{"ownerId":"tea-test","name":"kv-ok-paid","plan":"starter","storageGB":%d}`, maxGB)); w.Code != http.StatusOK {
			t.Fatalf("POST /v1/key-value?dryRun=true storageGB=%d => %d %s", maxGB, w.Code, w.Body.String())
		}
	})

	t.Run("GraphQL createKeyValue", func(t *testing.T) {
		svc, cl := newService()
		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		runGQL := func(q string) *graphql.Result {
			return graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: q})
		}
		for _, tc := range []struct {
			query   string
			wantSub string
		}{
			{`mutation { createKeyValue(name:"g-neg-free", plan:"free", storageGB:-1, dryRun:true) { id } }`, "storageGB must not be negative"},
			{`mutation { createKeyValue(name:"g-neg-paid", plan:"starter", storageGB:-1, dryRun:true) { id } }`, "storageGB must not be negative"},
			{`mutation { createKeyValue(name:"g-big-free", plan:"free", storageGB:999999, dryRun:true) { id } }`, "Free Key Value instances have no disk"},
			{`mutation { createKeyValue(name:"g-big-paid", plan:"starter", storageGB:999999, dryRun:true) { id } }`, fmt.Sprintf("limited to %d GB", maxGB)},
			{fmt.Sprintf(`mutation { createKeyValue(name:"g-over-paid", plan:"starter", storageGB:%d) { id } }`, maxGB+1), fmt.Sprintf("limited to %d GB", maxGB)},
		} {
			res := runGQL(tc.query)
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.wantSub) {
				t.Fatalf("%s => errors=%v, want substring %q", tc.query, res.Errors, tc.wantSub)
			}
		}
		if got := countKeyValues(t, cl); got != 0 {
			t.Fatalf("invalid GraphQL creates wrote %d KeyValues, want 0", got)
		}
		if res := runGQL(`mutation { createKeyValue(name:"g-ok-free", plan:"free", storageGB:0, dryRun:true) { id plan } }`); len(res.Errors) > 0 {
			t.Fatalf("valid GraphQL free dryRun: %v", res.Errors)
		}
		if res := runGQL(fmt.Sprintf(`mutation { createKeyValue(name:"g-ok-paid", plan:"starter", storageGB:%d, dryRun:true) { id plan } }`, maxGB)); len(res.Errors) > 0 {
			t.Fatalf("valid GraphQL paid dryRun: %v", res.Errors)
		}
	})

	t.Run("MCP create_key_value", func(t *testing.T) {
		svc, cl := newService()
		ctx := context.Background()
		cs := kvMCPSession(t, svc)
		defer func() { _ = cs.Close() }()

		for _, tc := range []struct {
			args    map[string]any
			wantSub string
		}{
			{map[string]any{"name": "m-neg-free", "plan": "free", "storageGB": -1, "dryRun": true}, storageInvalidCode},
			{map[string]any{"name": "m-neg-paid", "plan": "starter", "storageGB": -1, "dryRun": true}, storageInvalidCode},
			{map[string]any{"name": "m-big-free", "plan": "free", "storageGB": 999999, "dryRun": true}, freeInMemoryCode},
			{map[string]any{"name": "m-big-paid", "plan": "starter", "storageGB": 999999, "dryRun": true}, storageLimitExceededCode},
			{map[string]any{"name": "m-over-paid", "plan": "starter", "storageGB": maxGB + 1}, storageLimitExceededCode},
		} {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_key_value", Arguments: tc.args})
			if err != nil {
				t.Fatalf("CallTool(%v): transport err = %v", tc.args, err)
			}
			raw, _ := json.Marshal(res.Content)
			if !res.IsError || !strings.Contains(string(raw), tc.wantSub) {
				t.Fatalf("CallTool(%v) => isError=%v content=%s, want tool error containing %q", tc.args, res.IsError, raw, tc.wantSub)
			}
		}
		if got := countKeyValues(t, cl); got != 0 {
			t.Fatalf("invalid MCP creates wrote %d KeyValues, want 0", got)
		}
		for _, args := range []map[string]any{
			{"name": "m-ok-free", "plan": "free", "dryRun": true},
			{"name": "m-ok-free-zero", "plan": "free", "storageGB": 0, "dryRun": true},
			{"name": "m-ok-paid", "plan": "starter", "storageGB": maxGB, "dryRun": true},
		} {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "create_key_value", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("valid CallTool(%v) => err=%v isError=%v content=%v", args, err, res != nil && res.IsError, res)
			}
		}
	})
}
