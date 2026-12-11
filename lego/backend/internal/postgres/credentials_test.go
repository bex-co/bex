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
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m265: MCP's credential tools drive the same rotation as REST — the new
// login becomes the default with owner privileges, the default cannot be
// deleted, and each write answers the resulting list.
func TestMCPCredentialRotation(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "dpg-rot")
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	got := call("create_postgres_credential", map[string]any{"postgresId": "dpg-rot", "username": "rotated"})
	creds, _ := got["credentials"].([]any)
	if len(creds) != 2 {
		t.Fatalf("credentials = %v", got)
	}
	if c := creds[1].(map[string]any); c["username"] != "rotated" || c["default"] != true {
		t.Fatalf("new credential = %v, want rotated as default", c)
	}
	if c := creds[0].(map[string]any); c["default"] != false {
		t.Fatalf("owner = %v, want no longer default", c)
	}
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-rot"}, &db); err != nil {
		t.Fatal(err)
	}
	if db.Spec.DefaultUser != "rotated" || len(db.Spec.Users) != 1 || !db.Spec.Users[0].OwnerPrivileges || db.Spec.Users[0].SecretName == "" {
		t.Fatalf("spec = %+v", db.Spec)
	}

	if _, err := svc.DeleteCredential(context.Background(), "dpg-rot", "rotated"); err == nil {
		t.Fatal("deleting the default credential must be refused")
	}
	// The native auxiliary path refuses it too, so it cannot strand consumers.
	if err := svc.DeleteUser(context.Background(), "dpg-rot", "rotated"); err == nil {
		t.Fatal("native delete of the default credential must be refused")
	}
	// A rotated name cannot collide with the owner role.
	if _, err := svc.CreateCredential(context.Background(), "dpg-rot", db.Spec.EffectiveDatabaseUser("dpg-rot")); err == nil {
		t.Fatal("a credential named like the owner must be refused")
	}
}

// w8-routine/441: Render's credential list gives each credential its
// createdAt and openConnections. The original owner was created with the
// database, an added credential when bex-api issued it, and one issued before
// that was recorded reads its password Secret's creation. openConnections
// counts the sessions one query reads, 0 for a login nobody uses.
func TestCredentialListCarriesCreatedAtAndOpenConnections(t *testing.T) {
	created := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	legacyIssued := time.Date(2026, 12, 3, 9, 30, 0, 0, time.UTC)
	rotated := time.Date(2026, 12, 10, 23, 41, 7, 500, time.UTC)
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-creds", Namespace: "default", CreationTimestamp: metav1.NewTime(created)},
		Spec: appv1alpha1.DatabaseSpec{Plan: "free", Users: []appv1alpha1.DatabaseUser{
			{Name: "legacy_login", SecretName: "dpg-creds-user-legacy"},
		}},
		Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, SecretName: "dpg-creds-app"},
	}
	legacySecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "dpg-creds-user-legacy", Namespace: "default", CreationTimestamp: metav1.NewTime(legacyIssued),
	}}
	appSecret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-creds-app", Namespace: "default"},
		Data:       map[string][]byte{"uri": []byte("postgresql://owner:pw@dpg-creds-rw.default:5432/app")},
	}
	svc, cl := newService(db, legacySecret, appSecret)
	svc.Clock = func() time.Time { return rotated }
	owner := db.Spec.EffectiveDatabaseUser(db.Name)
	var dialed []string
	svc.queryExecutor = func(_ context.Context, uri, sql string, _ queryLimits, readOnly bool) (QueryResult, error) {
		dialed = append(dialed, sql)
		if !readOnly || uri == "" {
			t.Errorf("the count must run read-only on the connection Secret's uri (readOnly=%v uri=%q)", readOnly, uri)
		}
		return QueryResult{Rows: [][]any{{owner, int32(2)}, {"legacy_login", int32(1)}, {"someone_else", int32(7)}}}, nil
	}
	ctx := context.Background()

	answer, err := svc.CreateCredential(ctx, db.Name, "qa_rot1")
	if err != nil {
		t.Fatal(err)
	}
	if len(dialed) != 0 {
		t.Fatalf("a credential write dialed the database: %q", dialed)
	}
	for _, c := range answer {
		if c.CreatedAt == "" || c.OpenConnections != nil {
			t.Errorf("write answer %+v: want createdAt and no openConnections", c)
		}
	}
	var persisted appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKeyFromObject(db), &persisted); err != nil {
		t.Fatal(err)
	}
	if u := persisted.Spec.Users[1]; u.Name != "qa_rot1" || u.CreatedAt == nil || !u.CreatedAt.Time.Equal(rotated.Truncate(time.Second)) {
		t.Fatalf("issued credential = %+v, want createdAt %s recorded", u, rotated)
	}

	list, err := svc.ListCredentials(ctx, db.Name)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(list)
	want := `[{"username":"` + owner + `","default":false,"createdAt":"2026-12-01T08:00:00Z","openConnections":2},` +
		`{"username":"legacy_login","default":false,"createdAt":"2026-12-03T09:30:00Z","openConnections":1},` +
		`{"username":"qa_rot1","default":true,"createdAt":"2026-12-10T23:41:07Z","openConnections":0}]`
	if string(body) != want {
		t.Fatalf("credentials =\n%s\nwant\n%s", body, want)
	}
	if len(dialed) != 1 || !strings.Contains(dialed[0], "pg_stat_activity") || !strings.Contains(dialed[0], "pg_backend_pid()") || !strings.HasPrefix(dialed[0], "SELECT "+insightsTag) {
		t.Fatalf("count SQL = %q, want one tagged pg_stat_activity read that skips its own session", dialed)
	}

	// GraphQL dials only for a query that selects openConnections, as the
	// dashboard's 25-second poll does not, and answers what REST does.
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	gql := func(fields string) []any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString: `{ databaseCredentials(id: "dpg-creds") { ` + fields + ` } }`})
		if len(res.Errors) != 0 {
			t.Fatal(res.Errors)
		}
		return res.Data.(map[string]any)["databaseCredentials"].([]any)
	}
	if got := gql("username default createdAt"); len(dialed) != 1 || got[2].(map[string]any)["createdAt"] != "2026-12-10T23:41:07Z" {
		t.Fatalf("GraphQL without openConnections = %v (dials %d), want no dial", got, len(dialed))
	}
	viaGQL, _ := json.Marshal(gql("username default createdAt openConnections"))
	if len(dialed) != 2 {
		t.Fatalf("GraphQL selecting openConnections dialed %d times in all, want 2", len(dialed))
	}
	var restShape, gqlShape []map[string]any
	_ = json.Unmarshal(body, &restShape)
	_ = json.Unmarshal(viaGQL, &gqlShape)
	if !reflect.DeepEqual(restShape, gqlShape) {
		t.Fatalf("GraphQL = %s, REST = %s", viaGQL, body)
	}

	// MCP's list answers REST's shape too.
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	viaMCP, _ := json.Marshal(call("list_postgres_credentials", map[string]any{"postgresId": "dpg-creds"})["credentials"])
	var mcpShape []map[string]any
	_ = json.Unmarshal(viaMCP, &mcpShape)
	if !reflect.DeepEqual(restShape, mcpShape) {
		t.Fatalf("MCP = %s, REST = %s", viaMCP, body)
	}
}

// w8-routine/441: a database that cannot answer leaves openConnections out
// rather than claim 0 for a login that may be in use, and the list still
// answers.
func TestCredentialListOmitsOpenConnectionsWhenTheDatabaseCannotAnswer(t *testing.T) {
	for name, tc := range map[string]struct {
		suspended bool
		queryErr  error
	}{
		"suspended":         {suspended: true},
		"query fails":       {queryErr: errors.New("dial tcp: connection refused")},
		"no answer in time": {queryErr: context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			svc, cl := newService()
			seedDatabase(t, cl, "dpg-down")
			if tc.suspended {
				var db appv1alpha1.Database
				if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-down"}, &db); err != nil {
					t.Fatal(err)
				}
				db.Spec.Suspended = true
				if err := cl.Update(context.Background(), &db); err != nil {
					t.Fatal(err)
				}
			}
			dials := 0
			svc.queryExecutor = func(context.Context, string, string, queryLimits, bool) (QueryResult, error) {
				dials++
				return QueryResult{}, tc.queryErr
			}
			list, err := svc.ListCredentials(context.Background(), "dpg-down")
			if err != nil || len(list) != 1 {
				t.Fatalf("list = %+v, %v; want the owner", list, err)
			}
			if body, _ := json.Marshal(list); strings.Contains(string(body), "openConnections") {
				t.Fatalf("credentials = %s, want openConnections left out", body)
			}
			if tc.suspended && dials != 0 {
				t.Fatalf("a suspended database was dialed %d times", dials)
			}
		})
	}
}

// TestCredentialConnectionsIntegration runs the count on a real PostgreSQL:
// two sessions of one login read 2, a login with no session reads 0, and
// neither the count's own session nor another tagged insight is counted.
func TestCredentialConnectionsIntegration(t *testing.T) {
	uri := testDBURI(t)
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer admin.Close(ctx)
	const app, idle = "w8_441_app", "w8_441_idle"
	for _, role := range []string{app, idle} {
		_, _ = admin.Exec(ctx, `DROP ROLE IF EXISTS `+role)
		if _, err := admin.Exec(ctx, `CREATE ROLE `+role+` LOGIN PASSWORD 'pw'`); err != nil {
			t.Fatalf("create role: %v", err)
		}
		defer func() { _, _ = admin.Exec(ctx, `DROP ROLE IF EXISTS `+role) }()
	}
	cfg, err := pgx.ParseConfig(uri)
	if err != nil {
		t.Fatal(err)
	}
	cfg.User, cfg.Password = app, "pw"
	for range 2 {
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			t.Fatalf("app connect: %v", err)
		}
		defer conn.Close(ctx)
	}

	// The count dials as the connection Secret's login, so make that login
	// the default: its own session must not count.
	countURI, err := url.Parse(uri)
	if err != nil {
		t.Fatal(err)
	}
	countURI.User = url.UserPassword(app, "pw")
	svc, cl := newService()
	seedDatabaseAt(t, svc, "dpg-live-creds", countURI.String())
	var db appv1alpha1.Database
	if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-live-creds"}, &db); err != nil {
		t.Fatal(err)
	}
	db.Spec.Users = []appv1alpha1.DatabaseUser{{Name: app, OwnerPrivileges: true}, {Name: idle, OwnerPrivileges: true}}
	db.Spec.DefaultUser = app
	if err := cl.Update(ctx, &db); err != nil {
		t.Fatal(err)
	}
	// Another bex insight running as the same login is bex's, not the app's.
	insight, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer insight.Close(ctx)
	if _, err := insight.Exec(ctx, tagInsight(`SELECT 1`)); err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListCredentials(ctx, "dpg-live-creds")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, c := range list {
		if c.OpenConnections == nil {
			t.Fatalf("credential %+v has no openConnections", c)
		}
		got[c.Username] = *c.OpenConnections
	}
	if got[app] != 2 || got[idle] != 0 {
		t.Fatalf("openConnections = %v, want %s:2 %s:0", got, app, idle)
	}
}
