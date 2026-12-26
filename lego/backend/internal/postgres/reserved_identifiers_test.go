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
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m170: names PostgreSQL owns are refused before anything is written — a
// "postgres" owner or user wedged the reconcile, and "template1" handed the
// tenant a database it could not create a table in.
func TestReservedPostgresIdentifiersAreRefused(t *testing.T) {
	svc, cl := newService()
	for _, body := range []string{
		`{"name":"res-user","version":"16","databaseUser":"postgres"}`,
		`{"name":"res-repl","version":"16","databaseUser":"streaming_replica"}`,
		`{"name":"res-pg","version":"16","databaseUser":"pg_monitor"}`,
		`{"name":"res-cnpg","version":"16","databaseUser":"cnpg_reader"}`,
		`{"name":"res-tpl1","version":"16","databaseName":"template1"}`,
		`{"name":"res-tpl0","version":"16","databaseName":"template0"}`,
		`{"name":"res-pgdb","version":"16","databaseName":"postgres"}`,
	} {
		rec := serveREST(svc, http.MethodPost, "/v1/postgres", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_IDENTIFIER_RESERVED") {
			t.Errorf("POST %s = %d %s, want 400 POSTGRES_IDENTIFIER_RESERVED", body, rec.Code, rec.Body.String())
		}
	}
	// Controls still create.
	if _, err := svc.CreatePostgres(context.Background(), CreatePostgresRequest{Name: "res-ok", DatabaseName: "orders_data", DatabaseUser: "qa_owner"}); err != nil {
		t.Fatalf("control create = %v", err)
	}

	// Every add-user refusal is coded and names the field (w5/m118); an
	// invalid name used to answer an uncoded 400.
	seedDatabaseSpec(t, cl, "res-db", appv1alpha1.DatabaseSpec{Plan: "free"}, false)
	for role, code := range map[string]string{
		"postgres": "POSTGRES_IDENTIFIER_RESERVED", "streaming_replica": "POSTGRES_IDENTIFIER_RESERVED",
		"pg_signal_backend": "POSTGRES_IDENTIFIER_RESERVED", "cnpg_reader": "POSTGRES_IDENTIFIER_RESERVED",
		"Bad-Name": "POSTGRES_IDENTIFIER_INVALID", "": "POSTGRES_IDENTIFIER_INVALID",
		strings.Repeat("a", 64): "POSTGRES_IDENTIFIER_INVALID",
	} {
		_, err := svc.CreateUser(context.Background(), "res-db", role)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != code || coded.Params["field"] != "name" || !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("CreateUser(%.20q) = %v, want a 400 coded %s for field name", role, err, code)
		}
	}
	if _, err := svc.CreateUser(context.Background(), "res-db", "qa_extra"); err != nil {
		t.Fatalf("control add-user = %v", err)
	}
}

// An unavailable database says why with a fixed sentence — never the raw
// condition text, which can carry API-server detail — and nothing else does.
func TestUnavailableDatabaseCarriesAValueFreeReason(t *testing.T) {
	failed := func(reason, message string) *appv1alpha1.Database {
		d := &appv1alpha1.Database{Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseFailed}}
		meta.SetStatusCondition(&d.Status.Conditions, metav1.Condition{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: message})
		return d
	}
	cluster := pgView(failed(appv1alpha1.ReasonClusterFailed, `admission webhook denied: secret "dpg-x-app" spec.managed.roles[1]`))
	if cluster.Status != "unavailable" || !strings.Contains(cluster.StatusReason, "rejected its configuration") || strings.Contains(cluster.StatusReason, "dpg-x-app") {
		t.Fatalf("ClusterFailed view = %q / %q", cluster.Status, cluster.StatusReason)
	}
	// w5/079: the reason travels as a code a client can translate.
	if cluster.StatusReasonCode != appv1alpha1.ReasonClusterFailed {
		t.Fatalf("ClusterFailed code = %q", cluster.StatusReasonCode)
	}
	shrink := pgView(failed(appv1alpha1.ReasonStorageShrinkRejected, "Postgres storage is grow-only: requested 1 GB is below the allocated 5 GB"))
	if !strings.Contains(shrink.StatusReason, "grow-only") || shrink.StatusReasonCode != appv1alpha1.ReasonStorageShrinkRejected {
		t.Fatalf("operator-authored message or its code dropped: %q / %q", shrink.StatusReason, shrink.StatusReasonCode)
	}
	unknown := pgView(failed("SomethingNew", "raw"))
	if unknown.StatusReason != "The database failed to reconcile (SomethingNew)." || unknown.StatusReasonCode != "SomethingNew" {
		t.Fatalf("unknown reason = %q / %q", unknown.StatusReason, unknown.StatusReasonCode)
	}
	healthy := &appv1alpha1.Database{Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady}}
	if got := pgView(healthy); got.StatusReason != "" || got.StatusReasonCode != "" {
		t.Fatalf("a non-failed database carries a reason: %q / %q", got.StatusReason, got.StatusReasonCode)
	}
}

// credentialReservationRow is one row of the shared table of Postgres
// identifiers, whose credentialReservedBy names who reserves a name a new
// credential may not take: postgres, datadog or platform (w6/290).
type credentialReservationRow struct {
	Name                 string `json:"name"`
	Repeat               int    `json:"repeat"`
	Valid                bool   `json:"valid"`
	CredentialReservedBy string `json:"credentialReservedBy"`
}

// reservedByWording is the sentence each owner's refusal carries.
var reservedByWording = map[string]string{
	"postgres": "is reserved by PostgreSQL",
	"datadog":  "is reserved for Datadog monitoring",
	"platform": "is reserved by the platform",
}

// TestCredentialUsernamesFollowTheSharedTable pins validateCredentialUsername
// and ValidateRoleIdentifier to the table the dashboard reads too: a new
// credential refuses every name it reserves, coded and worded for its owner,
// while a new database's user refuses only PostgreSQL's and Datadog's, as
// Render's create form refuses only postgres (w6/290).
func TestCredentialUsernamesFollowTheSharedTable(t *testing.T) {
	raw, err := os.ReadFile("../../../types/v1alpha1/testdata/postgres-identifiers.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []credentialReservationRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if !row.Valid || row.Repeat > 0 {
			continue
		}
		wantCredential := reservedByWording[row.CredentialReservedBy]
		if row.CredentialReservedBy != "" && wantCredential == "" {
			t.Fatalf("%q: unknown credentialReservedBy %q", row.Name, row.CredentialReservedBy)
		}
		seen[row.CredentialReservedBy] = true
		assertReservedRefusal(t, "credential "+row.Name, validateCredentialUsername("username", row.Name), "username", wantCredential)
		wantOwner := wantCredential
		if row.CredentialReservedBy == "platform" {
			wantOwner = ""
		}
		assertReservedRefusal(t, "owner "+row.Name, ValidateRoleIdentifier("databaseUser", row.Name), "databaseUser", wantOwner)
	}
	for _, by := range []string{"", "postgres", "datadog", "platform"} {
		if !seen[by] {
			t.Errorf("the shared table has no valid row reserved by %q", by)
		}
	}
}

// assertReservedRefusal checks err is a 400 POSTGRES_IDENTIFIER_RESERVED for
// field carrying wording, or nil when wording is empty.
func assertReservedRefusal(t *testing.T, what string, err error, field, wording string) {
	t.Helper()
	if wording == "" {
		if err != nil {
			t.Errorf("%s = %v, want accepted", what, err)
		}
		return
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "POSTGRES_IDENTIFIER_RESERVED" || coded.Params["field"] != field ||
		!errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), field+" "+wording) {
		t.Errorf("%s = %v, want a 400 POSTGRES_IDENTIFIER_RESERVED saying %q", what, err, field+" "+wording)
	}
}

// TestNewCredentialRefusesRenderReservedUsernamesOnEverySurface: Render's
// add-user form refuses primaryuser and render (w6/290), so every surface that
// adds a login refuses them before writing anything: Render's
// create-postgres-user on REST, GraphQL and MCP, and bex's own add-user. A new
// database may still be owned by either name.
func TestNewCredentialRefusesRenderReservedUsernamesOnEverySurface(t *testing.T) {
	type addCall func(t *testing.T, svc *Service, username string) (status int, code, message string)
	gqlError := func(t *testing.T, svc *Service, mutation, arg, username string) (int, string, string) {
		res := datadogGQL(t, svc, `mutation($u:String!) { `+mutation+`(id:"dpg-res", `+arg+`:$u) { __typename } }`, map[string]any{"u": username})
		if len(res.Errors) != 1 {
			t.Fatalf("%s(%q) errors = %+v", mutation, username, res.Errors)
		}
		code, _ := res.Errors[0].Extensions["code"].(string)
		return http.StatusBadRequest, code, res.Errors[0].Message
	}
	mcpError := func(t *testing.T, svc *Service, tool, arg, username string) (int, string, string) {
		res := datadogMCP(t, svc, tool, map[string]any{"postgresId": "dpg-res", arg: username})
		code := admissionMCPErrorCode(t, res)
		return http.StatusBadRequest, code, res.Content[0].(*mcp.TextContent).Text
	}
	restError := func(t *testing.T, svc *Service, path, body string) (int, string, string) {
		rec := serveREST(svc, http.MethodPost, path, body)
		var out struct{ Code, Message string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out.Code, out.Message
	}
	surfaces := map[string]addCall{
		"REST create-postgres-user": func(t *testing.T, svc *Service, u string) (int, string, string) {
			return restError(t, svc, "/v1/postgres/dpg-res/credentials", `{"username":"`+u+`"}`)
		},
		"REST add-user": func(t *testing.T, svc *Service, u string) (int, string, string) {
			return restError(t, svc, "/v1/postgres/dpg-res/users", `{"name":"`+u+`"}`)
		},
		"GraphQL createDatabaseCredential": func(t *testing.T, svc *Service, u string) (int, string, string) {
			return gqlError(t, svc, "createDatabaseCredential", "username", u)
		},
		"GraphQL createDatabaseUser": func(t *testing.T, svc *Service, u string) (int, string, string) {
			return gqlError(t, svc, "createDatabaseUser", "name", u)
		},
		"MCP create_postgres_credential": func(t *testing.T, svc *Service, u string) (int, string, string) {
			return mcpError(t, svc, "create_postgres_credential", "username", u)
		},
		"MCP create_postgres_user": func(t *testing.T, svc *Service, u string) (int, string, string) {
			return mcpError(t, svc, "create_postgres_user", "name", u)
		},
	}
	for surface, add := range surfaces {
		for _, username := range []string{"primaryuser", "render"} {
			svc, cl := newService()
			seedDatabase(t, cl, "dpg-res")
			status, code, message := add(t, svc, username)
			if status != http.StatusBadRequest || !strings.Contains(message, "reserved by the platform") {
				t.Errorf("%s %q = %d %q %q, want 400 reserved by the platform", surface, username, status, code, message)
			}
			// REST carries only Render's error codes (ADR018 api-contract).
			if !strings.HasPrefix(surface, "REST") && code != "POSTGRES_IDENTIFIER_RESERVED" {
				t.Errorf("%s %q code = %q, want POSTGRES_IDENTIFIER_RESERVED", surface, username, code)
			}
			var db appv1alpha1.Database
			if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-res"}, &db); err != nil {
				t.Fatal(err)
			}
			if len(db.Spec.Users) != 0 || db.Spec.DefaultUser != "" {
				t.Errorf("%s %q wrote users %+v, default %q", surface, username, db.Spec.Users, db.Spec.DefaultUser)
			}
		}
	}

	for _, owner := range []string{"primaryuser", "render"} {
		svc, _ := newService()
		if _, err := svc.CreatePostgres(context.Background(), CreatePostgresRequest{Name: "owned-" + owner, DatabaseUser: owner}); err != nil {
			t.Errorf("create with databaseUser %q = %v, want created", owner, err)
		}
	}
}
