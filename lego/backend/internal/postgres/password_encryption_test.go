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
	"maps"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's OpenAPI round 12 (w2/106) adds passwordEncryption: a read-only
// "configured default for future password changes" on postgres and
// postgresDetail, and a PATCH that switches it to SCRAM. bex answers
// PostgreSQL's own password_encryption, which is scram-sha-256 from
// PostgreSQL 14 and md5 before, unless the database declares one.

func TestPasswordEncryptionIsTheConfiguredDefault(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version string
		current string
		params  map[string]string
		want    string
	}{
		{name: "PostgreSQL 18 defaults to SCRAM", version: "18", want: PasswordEncryptionSCRAM},
		{name: "PostgreSQL 14 is the first SCRAM default", version: "14", want: PasswordEncryptionSCRAM},
		{name: "PostgreSQL 13 defaults to md5", version: "13", want: PasswordEncryptionMD5},
		{name: "an unversioned database runs the default major", want: PasswordEncryptionSCRAM},
		{name: "the running major decides while an upgrade is pending", version: "14", current: "13", want: PasswordEncryptionMD5},
		{name: "a legacy md5 declaration wins on any major", version: "16", params: map[string]string{"Password_Encryption": "md5"}, want: PasswordEncryptionMD5},
		{name: "a SCRAM declaration wins on PostgreSQL 13", version: "13", params: map[string]string{"password_encryption": "SCRAM-SHA-256"}, want: PasswordEncryptionSCRAM},
		{name: "PostgreSQL 13 reads on as md5", version: "13", params: map[string]string{"password_encryption": "on"}, want: PasswordEncryptionMD5},
		{name: "a blank declaration is no declaration", version: "13", params: map[string]string{"password_encryption": " "}, want: PasswordEncryptionMD5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &appv1alpha1.Database{
				Spec:   appv1alpha1.DatabaseSpec{Version: tc.version, Parameters: tc.params},
				Status: appv1alpha1.DatabaseStatus{CurrentVersion: tc.current},
			}
			if got := passwordEncryptionOf(d); got != tc.want {
				t.Fatalf("passwordEncryptionOf = %q, want %q", got, tc.want)
			}
		})
	}
}

// Every read surface answers the field: REST's postgres object (GET by id and
// the list's items), GraphQL's Database and MCP's get_postgres.
func TestPasswordEncryptionOnEveryRead(t *testing.T) {
	svc, cl := pgGQLNewService()
	seedDatabaseSpec(t, cl, "dpg-scram", appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "17"}, false)
	seedDatabaseSpec(t, cl, "dpg-md5", appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "13"}, false)
	want := map[string]string{"dpg-scram": PasswordEncryptionSCRAM, "dpg-md5": PasswordEncryptionMD5}

	list := serveREST(svc, http.MethodGet, "/v1/postgres", "")
	if list.Code != http.StatusOK {
		t.Fatalf("REST list = %d: %s", list.Code, list.Body)
	}
	var items []struct {
		Postgres map[string]any `json:"postgres"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != len(want) {
		t.Fatalf("REST list has %d items, want %d", len(items), len(want))
	}
	for _, item := range items {
		if id := item.Postgres["id"].(string); item.Postgres["passwordEncryption"] != want[id] {
			t.Fatalf("REST list %s passwordEncryption = %v, want %s", id, item.Postgres["passwordEncryption"], want[id])
		}
	}

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	for id, encryption := range want {
		rest := serveREST(svc, http.MethodGet, "/v1/postgres/"+id, "")
		if got := decodeField(t, rest.Body.Bytes(), "passwordEncryption"); rest.Code != http.StatusOK || got != encryption {
			t.Fatalf("REST GET %s = %d passwordEncryption %v, want %s", id, rest.Code, got, encryption)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
			RequestString: fmt.Sprintf(`{ database(id:%q) { passwordEncryption } }`, id)})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL database(%s): %v", id, res.Errors)
		}
		if got := res.Data.(map[string]any)["database"].(map[string]any)["passwordEncryption"]; got != encryption {
			t.Fatalf("GraphQL %s passwordEncryption = %v, want %s", id, got, encryption)
		}
		if got := call("get_postgres", map[string]any{"postgresId": id})["passwordEncryption"]; got != encryption {
			t.Fatalf("MCP get_postgres %s passwordEncryption = %v, want %s", id, got, encryption)
		}
	}
}

// The switch is Render's PATCH passwordEncryption, REST's update-postgres,
// GraphQL's updateDatabasePasswordEncryption and MCP's update_postgres
// argument alike: SCRAM on a database still on md5 declares it, SCRAM on one
// already there writes nothing, and any other value is refused by name.
func TestPasswordEncryptionSwitchMatchesOnEverySurface(t *testing.T) {
	const setEncryption = `mutation($id:String!, $v:String!) { updateDatabasePasswordEncryption(id:$id, passwordEncryption:$v) { id passwordEncryption } }`
	for _, tc := range []struct {
		name       string
		version    string
		params     map[string]string
		value      string
		wantCode   string
		wantParams map[string]string // the declared set after the call
		wantWrite  bool
	}{
		{name: "already SCRAM writes nothing", version: "18", value: "scram-sha-256"},
		{name: "md5 on PostgreSQL 13 switches", version: "13", value: "scram-sha-256",
			wantParams: map[string]string{"password_encryption": "scram-sha-256"}, wantWrite: true},
		{name: "a legacy md5 declaration is replaced and its siblings kept", version: "16", value: "SCRAM",
			params:     map[string]string{"Password_Encryption": "md5", "work_mem": "8MB"},
			wantParams: map[string]string{"password_encryption": "scram-sha-256", "work_mem": "8MB"}, wantWrite: true},
		{name: "md5 is refused", version: "13", value: "md5", wantCode: "POSTGRES_PASSWORD_ENCRYPTION_UNSUPPORTED"},
		{name: "an empty value is refused", version: "18", value: "", wantCode: "POSTGRES_PASSWORD_ENCRYPTION_UNSUPPORTED"},
		{name: "an unknown value is refused", version: "18", value: "scram-sha-512", wantCode: "POSTGRES_PASSWORD_ENCRYPTION_UNSUPPORTED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := pgGQLNewService()
			ids := []string{"rest-pw", "gql-pw", "mcp-pw"}
			before := map[string]string{}
			for _, id := range ids {
				seeded := seedDatabaseSpec(t, cl, id, appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: tc.version, Parameters: maps.Clone(tc.params)}, false)
				before[id] = getDatabase(t, cl, seeded.Name).ResourceVersion
			}
			body, err := json.Marshal(map[string]any{"passwordEncryption": tc.value})
			if err != nil {
				t.Fatal(err)
			}
			rest := serveREST(svc, http.MethodPatch, "/v1/postgres/rest-pw", string(body))
			restCode := ""
			if rest.Code != http.StatusOK {
				restCode, _ = decodeField(t, rest.Body.Bytes(), "code").(string)
			}
			gqlCode, _ := gqlSetterOutcome(t, svc, setEncryption, map[string]any{"id": "gql-pw", "v": tc.value})
			mcpCode := mcpPatchOutcome(t, svc, map[string]any{"postgresId": "mcp-pw", "passwordEncryption": tc.value})
			for surface, code := range map[string]string{"REST": restCode, "GraphQL": gqlCode, "MCP": mcpCode} {
				if code != tc.wantCode {
					t.Fatalf("%s refusal code = %q, want %q", surface, code, tc.wantCode)
				}
			}
			wantStatus := http.StatusOK
			if tc.wantCode != "" {
				wantStatus = http.StatusBadRequest
			}
			if rest.Code != wantStatus {
				t.Fatalf("REST PATCH = %d, want %d: %s", rest.Code, wantStatus, rest.Body)
			}
			wantParams := tc.params
			if tc.wantParams != nil {
				wantParams = tc.wantParams
			}
			for _, id := range ids {
				d := getDatabase(t, cl, id)
				if !maps.Equal(d.Spec.Parameters, wantParams) {
					t.Fatalf("%s declares %v, want %v", id, d.Spec.Parameters, wantParams)
				}
				if wrote := d.ResourceVersion != before[id]; wrote != tc.wantWrite {
					t.Fatalf("%s written = %v, want %v", id, wrote, tc.wantWrite)
				}
				if tc.wantCode == "" && passwordEncryptionOf(d) != PasswordEncryptionSCRAM {
					t.Fatalf("%s reads %s after the switch", id, passwordEncryptionOf(d))
				}
			}
			if tc.wantCode == "" {
				if got := decodeField(t, rest.Body.Bytes(), "passwordEncryption"); got != PasswordEncryptionSCRAM {
					t.Fatalf("REST PATCH answered passwordEncryption %v, want %s", got, PasswordEncryptionSCRAM)
				}
			}
		})
	}
}

// A dry run previews the switch and leaves the database on md5.
func TestPasswordEncryptionDryRunWritesNothing(t *testing.T) {
	svc, cl := pgGQLNewService()
	seedDatabaseSpec(t, cl, "dpg-preview", appv1alpha1.DatabaseSpec{Plan: "basic-256mb", Version: "13"}, false)
	rec := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-preview", `{"passwordEncryption":"scram-sha-256","dryRun":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run PATCH = %d: %s", rec.Code, rec.Body)
	}
	if got := decodeField(t, rec.Body.Bytes(), "passwordEncryption"); got != PasswordEncryptionSCRAM {
		t.Fatalf("dry-run answered passwordEncryption %v, want %s", got, PasswordEncryptionSCRAM)
	}
	if d := getDatabase(t, cl, "dpg-preview"); d.Spec.Parameters != nil || passwordEncryptionOf(d) != PasswordEncryptionMD5 {
		t.Fatalf("dry run wrote %v", d.Spec.Parameters)
	}
}

func decodeField(t *testing.T, body []byte, field string) any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode %s: %v", body, err)
	}
	return out[field]
}
