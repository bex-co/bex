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
	"fmt"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/jackc/pgx/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m1056 t001: PITR recovery of unrotated, single-rotated, and multi-rotated
// databases preserves the active default with a freshly minted password Secret
// owned by the recovered DB, keeps spec.databaseUser as the create-time owner
// for CNPG bootstrap.recovery, retires every non-default source user into
// spec.deletedUsers (zero ghost logins), and never exposes the retired owner's
// "-app" Secret before the operator projects the rotated default Secret.
func TestRecoverRotatedDatabasePreservesDefaultAndRetiresNonDefaultUsers(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)

	t.Run("unrotated source keeps owner default and zero extra Secrets", func(t *testing.T) {
		svc, cl := newServicePostgresResources()
		svc.Clock = func() time.Time { return now }
		seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{
			Plan: "basic-1gb", Version: "18", DatabaseName: "orders", DatabaseUser: "orders_owner", StorageGB: 10,
		}, true)
		seedBarmanRecoveryWindow(t, cl, "dpg-src", "2026-12-01T00:00:00Z", "2026-12-11T00:00:00Z")

		v, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z")})
		if err != nil {
			t.Fatalf("Recover: %v", err)
		}
		got := getDatabase(t, cl, v.ID)
		if got.Spec.DatabaseUser != "orders_owner" || got.Spec.DefaultUser != "" || len(got.Spec.Users) != 0 || len(got.Spec.DeletedUsers) != 0 {
			t.Fatalf("unrotated recovery spec = %+v", got.Spec)
		}
		var secs corev1.SecretList
		if err := cl.List(ctx, &secs, client.InNamespace("default")); err != nil {
			t.Fatal(err)
		}
		for _, s := range secs.Items {
			if s.Name != "dpg-src-app" {
				t.Fatalf("unrotated recovery minted unexpected Secret: %s", s.Name)
			}
		}
	})

	t.Run("unrotated source with auxiliary users retires all non-owner logins", func(t *testing.T) {
		svc, cl := newServicePostgresResources()
		svc.Clock = func() time.Time { return now }
		seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{
			Plan: "basic-1gb", Version: "18", DatabaseName: "orders", DatabaseUser: "orders_owner", StorageGB: 10,
			Users:        []appv1alpha1.DatabaseUser{{Name: "reporting", SecretName: "dpg-src-user-rep"}},
			DeletedUsers: []string{"old_aux"},
		}, true)
		seedBarmanRecoveryWindow(t, cl, "dpg-src", "2026-12-01T00:00:00Z", "2026-12-11T00:00:00Z")

		v, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z")})
		if err != nil {
			t.Fatalf("Recover: %v", err)
		}
		got := getDatabase(t, cl, v.ID)
		if got.Spec.DatabaseUser != "orders_owner" || got.Spec.DefaultUser != "" || len(got.Spec.Users) != 0 {
			t.Fatalf("spec = %+v", got.Spec)
		}
		if !slices.Equal(got.Spec.DeletedUsers, []string{"old_aux", "reporting"}) {
			t.Fatalf("DeletedUsers = %v, want [old_aux reporting]", got.Spec.DeletedUsers)
		}
	})

	t.Run("single-rotated source with unretired owner mints fresh Secret and retires owner", func(t *testing.T) {
		svc, cl := newServicePostgresResources()
		svc.Clock = func() time.Time { return now }
		srcSecret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-src-user-orig", Namespace: "default"},
			Type:       corev1.SecretTypeBasicAuth,
			Data:       map[string][]byte{"username": []byte("cred1"), "password": []byte("source-password-must-not-be-reused")},
		}
		if err := cl.Create(ctx, srcSecret); err != nil {
			t.Fatal(err)
		}
		seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{
			Plan: "basic-1gb", Version: "18", DatabaseName: "orders", DatabaseUser: "orders_owner", StorageGB: 10,
			DefaultUser: "cred1",
			Users:       []appv1alpha1.DatabaseUser{{Name: "cred1", SecretName: srcSecret.Name, OwnerPrivileges: true}},
		}, true)
		seedBarmanRecoveryWindow(t, cl, "dpg-src", "2026-12-01T00:00:00Z", "2026-12-11T00:00:00Z")

		v, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z")})
		if err != nil {
			t.Fatalf("Recover: %v", err)
		}
		if v.DatabaseUser != "orders_owner" || v.DefaultUser != "cred1" {
			t.Fatalf("view = databaseUser:%q defaultUser:%q, want orders_owner/cred1", v.DatabaseUser, v.DefaultUser)
		}
		got := getDatabase(t, cl, v.ID)
		if got.Spec.DatabaseUser != "orders_owner" || got.Spec.DefaultUser != "cred1" {
			t.Fatalf("recovered spec = %+v", got.Spec)
		}
		if len(got.Spec.Users) != 1 || got.Spec.Users[0].Name != "cred1" || !got.Spec.Users[0].OwnerPrivileges || got.Spec.Users[0].SecretName == "" {
			t.Fatalf("recovered users = %+v, want single OwnerPrivileges cred1 with SecretName", got.Spec.Users)
		}
		if got.Spec.Users[0].SecretName == srcSecret.Name || !strings.HasPrefix(got.Spec.Users[0].SecretName, v.ID+"-user-") {
			t.Fatalf("recovered SecretName = %q, want fresh %s-user-* Secret", got.Spec.Users[0].SecretName, v.ID)
		}
		if !slices.Equal(got.Spec.DeletedUsers, []string{"orders_owner"}) {
			t.Fatalf("DeletedUsers = %v, want [orders_owner]", got.Spec.DeletedUsers)
		}
		// Freshly minted Secret exists, has a different password, and carries an ownerRef to newDB.
		var minted corev1.Secret
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: got.Spec.Users[0].SecretName}, &minted); err != nil {
			t.Fatalf("get minted Secret: %v", err)
		}
		if string(minted.Data["username"]) != "cred1" || len(minted.Data["password"]) == 0 || string(minted.Data["password"]) == string(srcSecret.Data["password"]) {
			t.Fatalf("minted Secret data = user:%q len(pw):%d", minted.Data["username"], len(minted.Data["password"]))
		}
		if len(minted.OwnerReferences) != 1 || minted.OwnerReferences[0].Name != got.Name || minted.OwnerReferences[0].Kind != "Database" {
			t.Fatalf("minted Secret ownerReferences = %+v, want Database/%s", minted.OwnerReferences, got.Name)
		}
		// ListCredentials lists only the single active managed default credential.
		creds, err := svc.ListCredentials(withoutOpenConnections(ctx), v.ID)
		if err != nil {
			t.Fatalf("ListCredentials: %v", err)
		}
		if len(creds) != 1 || creds[0].Username != "cred1" || !creds[0].Default {
			t.Fatalf("ListCredentials(recovered) = %+v, want only cred1 (default)", creds)
		}
		// Before operator stamps status.secretName, ConnectionSecret must NOT fall
		// back to the retired "<id>-app" owner Secret.
		retiredApp := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ApplicationSecretName(v.ID), Namespace: "default"},
			Data:       map[string][]byte{"username": []byte("orders_owner"), "password": []byte("retiredpw")},
		}
		if err := cl.Create(ctx, retiredApp); err != nil {
			t.Fatal(err)
		}
		if _, err := ConnectionSecret(ctx, cl, got); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("ConnectionSecret before cutover = %v, want ErrNotFound", err)
		}
	})

	t.Run("multi-rotated source with retired owner, active non-defaults, and logical replication retires every non-default", func(t *testing.T) {
		svc, cl := newServicePostgresResources()
		svc.Clock = func() time.Time { return now }
		seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{
			Plan: "basic-1gb", Version: "18", DatabaseName: "orders", DatabaseUser: "orders_owner", StorageGB: 10,
			DefaultUser: "cred3",
			Users: []appv1alpha1.DatabaseUser{
				{Name: "cred2", SecretName: "dpg-src-user-2", OwnerPrivileges: true},
				{Name: "reporting", SecretName: "dpg-src-user-rep"},
				{Name: "cred3", SecretName: "dpg-src-user-3", OwnerPrivileges: true},
			},
			DeletedUsers: []string{"orders_owner", "cred1"},
			LogicalReplication: &appv1alpha1.DatabaseLogicalReplication{
				PublisherRole:  "cdc_reader",
				SubscriberRole: "cred2",
				Schemas:        []string{"public"},
			},
		}, true)
		seedBarmanRecoveryWindow(t, cl, "dpg-src", "2026-12-01T00:00:00Z", "2026-12-11T00:00:00Z")

		v, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z")})
		if err != nil {
			t.Fatalf("Recover: %v", err)
		}
		got := getDatabase(t, cl, v.ID)
		if got.Spec.DatabaseUser != "orders_owner" || got.Spec.DefaultUser != "cred3" || got.Spec.LogicalReplication != nil {
			t.Fatalf("recovered spec = %+v", got.Spec)
		}
		if len(got.Spec.Users) != 1 || got.Spec.Users[0].Name != "cred3" || !got.Spec.Users[0].OwnerPrivileges {
			t.Fatalf("recovered users = %+v, want only cred3", got.Spec.Users)
		}
		wantRetired := []string{"orders_owner", "cred1", "cred2", "reporting", "cdc_reader"}
		if !slices.Equal(got.Spec.DeletedUsers, wantRetired) {
			t.Fatalf("DeletedUsers = %v, want %v", got.Spec.DeletedUsers, wantRetired)
		}
	})
}

// w5/m1056 t001: if CreateResource fails during Recover of a rotated database,
// the newly minted password Secret is cleaned up so zero orphaned Secrets leak.
func TestRecoverRotatedDatabaseCleansUpSecretOnCreateFailure(t *testing.T) {
	ctx := context.Background()
	svc, baseCl := newServicePostgresResources()
	seedDatabaseSpec(t, baseCl, "dpg-src", appv1alpha1.DatabaseSpec{
		Plan: "basic-1gb", Version: "18", DatabaseName: "orders", DatabaseUser: "orders_owner", StorageGB: 10,
		DefaultUser: "cred1",
		Users:       []appv1alpha1.DatabaseUser{{Name: "cred1", SecretName: "dpg-src-user-1", OwnerPrivileges: true}},
	}, true)
	seedBarmanRecoveryWindow(t, baseCl, "dpg-src", "2026-12-01T00:00:00Z", "2026-12-11T00:00:00Z")

	svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
		Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*appv1alpha1.Database); ok {
				return errors.New("simulated Database create failure")
			}
			return cl.Create(ctx, obj, opts...)
		},
	})
	if _, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z")}); err == nil {
		t.Fatal("Recover succeeded despite Database create failure")
	}
	var secs corev1.SecretList
	if err := baseCl.List(ctx, &secs, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	for _, s := range secs.Items {
		if s.Name != "dpg-src-app" {
			t.Fatalf("leaked recovery Secret after CreateResource failure: %s", s.Name)
		}
	}

	// Even if the request context is canceled during Database creation, the
	// rollback Secret delete runs under context.WithoutCancel and leaves no leak.
	cancelCtx, cancel := context.WithCancel(ctx)
	svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
		Create: func(c context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*appv1alpha1.Database); ok {
				cancel()
				return context.Canceled
			}
			return cl.Create(c, obj, opts...)
		},
		Delete: func(c context.Context, cl client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if err := c.Err(); err != nil {
				return err
			}
			return cl.Delete(c, obj, opts...)
		},
	})
	if _, err := svc.Recover(cancelCtx, "dpg-src", RecoverRequest{Name: "copy-cancel", TargetTime: new("2026-12-10T00:00:00Z")}); err == nil {
		t.Fatal("Recover succeeded despite canceled Database create")
	}
	secs = corev1.SecretList{}
	if err := baseCl.List(ctx, &secs, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	for _, s := range secs.Items {
		if s.Name != "dpg-src-app" {
			t.Fatalf("leaked recovery Secret after canceled CreateResource: %s", s.Name)
		}
	}
}

// A rotated source whose default credential is named datadog (created before
// the name was reserved) recovers with that credential as the copy's default,
// so Datadog monitoring on the copy is refused as it is on the source, and the
// refusal leaves no recovery credential Secret behind.
func TestRecoverRotatedDatadogDefaultRefusesMonitoringWithoutASecret(t *testing.T) {
	ctx := context.Background()
	svc, cl := newServicePostgresResources()
	seedDatabaseSpec(t, cl, "dpg-src", appv1alpha1.DatabaseSpec{
		Plan: "basic-1gb", Version: "18", DatabaseName: "orders", DatabaseUser: "orders_owner", StorageGB: 10,
		DefaultUser: appv1alpha1.DatadogMonitorRole,
		Users:       []appv1alpha1.DatabaseUser{{Name: appv1alpha1.DatadogMonitorRole, SecretName: "dpg-src-user-1", OwnerPrivileges: true}},
	}, true)
	seedBarmanRecoveryWindow(t, cl, "dpg-src", "2026-12-01T00:00:00Z", "2026-12-11T00:00:00Z")

	key := datadogKey
	_, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z"), DatadogAPIKey: &key})
	if err == nil || !strings.Contains(err.Error(), "datadog") {
		t.Fatalf("Recover = %v, want POSTGRES_DATADOG_ROLE_TAKEN", err)
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "POSTGRES_DATADOG_ROLE_TAKEN" {
		t.Fatalf("Recover error = %#v, want code POSTGRES_DATADOG_ROLE_TAKEN", err)
	}
	if coded.Params["field"] != "datadogApiKey" {
		t.Fatalf("refusal is at %v, want a recovery's datadogApiKey", coded.Params["field"])
	}
	var secs corev1.SecretList
	if err := cl.List(ctx, &secs, client.InNamespace("default")); err != nil {
		t.Fatal(err)
	}
	for _, sec := range secs.Items {
		if strings.Contains(sec.Name, "-user-") && sec.Name != "dpg-src-user-1" {
			t.Fatalf("a refused recovery left credential Secret %s", sec.Name)
		}
	}

	// Without monitoring the same recovery goes ahead with the datadog default.
	empty := ""
	view, err := svc.Recover(ctx, "dpg-src", RecoverRequest{Name: "copy", TargetTime: new("2026-12-10T00:00:00Z"), DatadogAPIKey: &empty})
	if err != nil {
		t.Fatalf("Recover without Datadog: %v", err)
	}
	if got := getDatabase(t, cl, view.ID); got.Spec.DefaultUser != appv1alpha1.DatadogMonitorRole || got.Spec.Datadog != nil {
		t.Fatalf("recovered spec = %+v", got.Spec)
	}
}

// w5/m1056 t002: deleteUser and retireOwner enforce:
//   - 409 Conflict on 2nd+ in-flight rotations across REST (/credentials and
//     /users), GraphQL, and MCP, while still allowing deletion of non-default
//     non-serving auxiliary users during rotation;
//   - 409 POSTGRES_CREDENTIAL_IN_USE when deleting an active logical-replication
//     publisher or subscriber role (both deleteUser and retireOwner);
//   - password Secret preservation when CR optimistic patch conflicts exhaust;
//   - zero AuditAllowed rows on every 409 refusal (deferred write audit).
func TestDeleteUserAndRetireOwnerHardening(t *testing.T) {
	ctx := ctxAsCaller()

	newRotatedDB := func(name string, converged bool, lr *appv1alpha1.DatabaseLogicalReplication) (*appv1alpha1.Database, []*corev1.Secret) {
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: "default", UID: types.UID("uid-" + name),
				Labels: map[string]string{core.LabelTenant: "tea-hard"},
			},
			Spec: appv1alpha1.DatabaseSpec{
				Name: name, Plan: "1c-2g", DatabaseName: "orders", DatabaseUser: "orders_owner",
				DefaultUser: "cred2",
				Users: []appv1alpha1.DatabaseUser{
					{Name: "cred1", SecretName: name + "-user-1", OwnerPrivileges: true},
					{Name: "cred2", SecretName: name + "-user-2", OwnerPrivileges: true},
					{Name: "reporting", SecretName: name + "-user-rep"},
					{Name: "cdc_pub", SecretName: name + "-user-pub"},
				},
				LogicalReplication: lr,
			},
			Status: appv1alpha1.DatabaseStatus{
				Phase:       appv1alpha1.DBPhaseReady,
				Provisioned: true,
				SecretName:  appv1alpha1.CredentialConnectionSecretName(name, name+"-user-1"),
			},
		}
		if converged {
			db.Status.SecretName = db.ConnectionSecretName()
		}
		var secs []*corev1.Secret
		for _, u := range db.Spec.Users {
			secs = append(secs, newPostgresUserSecret("default", u.SecretName, u.Name, "pw-"+u.Name))
		}
		return db, secs
	}

	t.Run("2nd+ in-flight rotation returns 409 across REST, GraphQL, and MCP with zero allowed audit rows", func(t *testing.T) {
		db, secs := newRotatedDB("dpg-rot-inflight", false, nil)
		objs := make([]client.Object, 0, len(secs)+1)
		objs = append(objs, db)
		for _, s := range secs {
			objs = append(objs, s)
		}
		svc, cl := newService(objs...)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}

		// REST DELETE /credentials/cred1 and /users/cred1 -> 409
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		for _, path := range []string{
			"/v1/postgres/dpg-rot-inflight/credentials/cred1",
			"/v1/postgres/dpg-rot-inflight/users/cred1",
		} {
			w := doReqWithCtx(t, mux, ctx, http.MethodDelete, path, "")
			if w.Code != http.StatusConflict {
				t.Fatalf("DELETE %s = %d %s, want 409", path, w.Code, w.Body.String())
			}
		}

		// GraphQL deleteDatabaseCredential and deleteDatabaseUser -> public core.ErrConflict
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`mutation { deleteDatabaseCredential(id: "dpg-rot-inflight", username: "cred1") { username } }`,
			`mutation { deleteDatabaseUser(id: "dpg-rot-inflight", name: "cred1") }`,
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
			if len(res.Errors) != 1 {
				t.Fatalf("GraphQL %s errors = %+v", q, res.Errors)
			}
			orig := res.Errors[0].OriginalError()
			if ge, ok := orig.(*gqlerrors.Error); ok {
				orig = ge.OriginalError
			}
			if !errors.Is(orig, core.ErrConflict) {
				t.Fatalf("GraphQL %s err = %v, want core.ErrConflict", q, orig)
			}
		}

		// MCP delete_postgres_credential and delete_postgres_user -> conflict error
		cs := newAuthPostgresMCPClient(t, svc, ctx)
		for _, tc := range []struct {
			tool string
			args map[string]any
		}{
			{"delete_postgres_credential", map[string]any{"postgresId": "dpg-rot-inflight", "username": "cred1"}},
			{"delete_postgres_user", map[string]any{"postgresId": "dpg-rot-inflight", "name": "cred1"}},
		} {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil || !res.IsError {
				t.Fatalf("MCP %s: err=%v res=%+v", tc.tool, err, res)
			}
			if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(strings.ToLower(text), "conflict") {
				t.Fatalf("MCP %s text = %q, want conflict", tc.tool, text)
			}
		}

		// Zero allowed write audits emitted on all 409 refusals, and cred1 + its Secret stay intact.
		assertNoAllowedAudit(t, sink, "in-flight rotation 409s")
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-rot-inflight-user-1"}, &corev1.Secret{}); err != nil {
			t.Fatalf("cred1 Secret was removed on 409: %v", err)
		}

		// Deleting a non-default, non-serving auxiliary user during the same in-flight
		// rotation still succeeds and deletes its Secret.
		if err := svc.DeleteUser(ctx, db.Name, "reporting"); err != nil {
			t.Fatalf("DeleteUser(non-serving auxiliary user during rotation): %v", err)
		}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-rot-inflight-user-rep"}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
			t.Fatalf("reporting Secret survived successful delete: %v", err)
		}
		assertOneAllowedAudit(t, sink, core.AuditVerbPostgresCredentialsDeleted, "", core.DatabaseTarget(db.Name))

		// Once operator converges status.secretName to cred2, deleting cred1 succeeds.
		cur := getDatabase(t, cl, db.Name)
		cur.Status.SecretName = cur.ConnectionSecretName()
		if err := cl.Update(ctx, cur); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.DeleteCredential(ctx, db.Name, "cred1"); err != nil {
			t.Fatalf("DeleteCredential(cred1 after convergence): %v", err)
		}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-rot-inflight-user-1"}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
			t.Fatalf("cred1 Secret survived converged delete: %v", err)
		}
	})

	t.Run("active logical-replication publisher and subscriber roles return 409 POSTGRES_CREDENTIAL_IN_USE", func(t *testing.T) {
		lr := &appv1alpha1.DatabaseLogicalReplication{
			PublisherRole:  "cdc_pub",
			SubscriberRole: "orders_owner",
			Schemas:        []string{"public"},
		}
		db, secs := newRotatedDB("dpg-lr-guard", true, lr)
		objs := make([]client.Object, 0, len(secs)+1)
		objs = append(objs, db)
		for _, s := range secs {
			objs = append(objs, s)
		}
		svc, cl := newService(objs...)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = allowAllRelations{}

		// REST /credentials and /users refuse cdc_pub (deleteUser) and orders_owner (retireOwner).
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		for _, path := range []string{
			"/v1/postgres/dpg-lr-guard/credentials/cdc_pub",
			"/v1/postgres/dpg-lr-guard/users/cdc_pub",
			"/v1/postgres/dpg-lr-guard/credentials/orders_owner",
		} {
			w := doReqWithCtx(t, mux, ctx, http.MethodDelete, path, "")
			if w.Code != http.StatusConflict {
				t.Fatalf("DELETE %s = %d %s, want 409", path, w.Code, w.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["code"] != PostgresCredentialInUseCode {
				t.Fatalf("DELETE %s body = %s, want code %s", path, w.Body.String(), PostgresCredentialInUseCode)
			}
		}

		// GraphQL & MCP refuse with the same code/conflict and emit zero allowed audit rows.
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`mutation { deleteDatabaseCredential(id: "dpg-lr-guard", username: "cdc_pub") { username } }`,
			`mutation { deleteDatabaseCredential(id: "dpg-lr-guard", username: "orders_owner") { username } }`,
			`mutation { deleteDatabaseUser(id: "dpg-lr-guard", name: "cdc_pub") }`,
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
			if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != PostgresCredentialInUseCode {
				t.Fatalf("GraphQL %s errors = %+v, want code %s", q, res.Errors, PostgresCredentialInUseCode)
			}
		}
		cs := newAuthPostgresMCPClient(t, svc, ctx)
		for _, role := range []string{"cdc_pub", "orders_owner"} {
			res, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      "delete_postgres_credential",
				Arguments: map[string]any{"postgresId": "dpg-lr-guard", "username": role},
			})
			if err != nil || !res.IsError {
				t.Fatalf("MCP delete_postgres_credential(%s): err=%v res=%+v", role, err, res)
			}
			if text := res.Content[0].(*mcp.TextContent).Text; !strings.Contains(text, "logical replication") {
				t.Fatalf("MCP refusal text = %q, want logical replication message", text)
			}
		}

		assertNoAllowedAudit(t, sink, "logical-replication 409s")
		// Both roles and cdc_pub's Secret remain intact.
		got := getDatabase(t, cl, db.Name)
		if !slices.ContainsFunc(got.Spec.Users, func(u appv1alpha1.DatabaseUser) bool { return u.Name == "cdc_pub" }) {
			t.Fatalf("cdc_pub removed on 409: %+v", got.Spec.Users)
		}
		if slices.Contains(got.Spec.DeletedUsers, "orders_owner") || slices.Contains(got.Spec.DeletedUsers, "cdc_pub") {
			t.Fatalf("roles tombstoned on 409: %v", got.Spec.DeletedUsers)
		}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-lr-guard-user-pub"}, &corev1.Secret{}); err != nil {
			t.Fatalf("cdc_pub Secret removed on 409: %v", err)
		}

		// When a single role is both publisher and subscriber, the refusal names both usages.
		cur := getDatabase(t, cl, db.Name)
		cur.Spec.LogicalReplication.PublisherRole = "orders_owner"
		cur.Spec.LogicalReplication.SubscriberRole = "orders_owner"
		if err := cl.Update(ctx, cur); err != nil {
			t.Fatal(err)
		}
		_, err = svc.DeleteCredential(ctx, db.Name, "orders_owner")
		var ce *core.CodedError
		if !errors.As(err, &ce) || ce.Code != PostgresCredentialInUseCode || !strings.Contains(ce.Error(), "publisher and subscriber") {
			t.Fatalf("DeleteCredential(owner as both pub+sub) = %v, want POSTGRES_CREDENTIAL_IN_USE naming publisher and subscriber", err)
		}
	})

	t.Run("transient CR patch conflict preserves Secret until retry commits", func(t *testing.T) {
		db, secs := newRotatedDB("dpg-patch-retry", true, nil)
		objs := make([]client.Object, 0, len(secs)+1)
		objs = append(objs, db)
		for _, s := range secs {
			objs = append(objs, s)
		}
		svc, baseCl := newService(objs...)
		var patchCalls int
		svc.Client = interceptor.NewClient(baseCl.(client.WithWatch), interceptor.Funcs{
			Patch: func(c context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if _, ok := obj.(*appv1alpha1.Database); ok {
					patchCalls++
					if patchCalls == 1 {
						// Secret must still exist before the retry commits.
						if err := cl.Get(c, client.ObjectKey{Namespace: "default", Name: "dpg-patch-retry-user-1"}, &corev1.Secret{}); err != nil {
							t.Errorf("Secret deleted before CR patch succeeded: %v", err)
						}
						return apierrors.NewConflict(appv1alpha1.SchemeGroupVersion.WithResource("databases").GroupResource(), obj.GetName(), errors.New("stale"))
					}
				}
				return cl.Patch(c, obj, patch, opts...)
			},
		})
		if err := svc.DeleteUser(ctx, db.Name, "cred1"); err != nil {
			t.Fatalf("DeleteUser after transient conflict: %v", err)
		}
		if patchCalls != 2 {
			t.Fatalf("patchCalls = %d, want 2", patchCalls)
		}
		if err := baseCl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-patch-retry-user-1"}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
			t.Fatalf("Secret survived committed tombstone retry: %v", err)
		}
	})

	t.Run("exhausted CR patch conflicts never delete password Secret", func(t *testing.T) {
		db, secs := newRotatedDB("dpg-patch-race", true, nil)
		objs := make([]client.Object, 0, len(secs)+1)
		objs = append(objs, db)
		for _, s := range secs {
			objs = append(objs, s)
		}
		svc, baseCl := newService(objs...)
		svc.Client = &conflictPatchClient{Client: baseCl, failFirst: 100}

		if err := svc.DeleteUser(ctx, db.Name, "cred1"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("DeleteUser = %v, want core.ErrConflict", err)
		}
		if err := baseCl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-patch-race-user-1"}, &corev1.Secret{}); err != nil {
			t.Fatalf("password Secret was deleted despite failed CR patch: %v", err)
		}
	})
}

// applyManagedRolesToPostgres applies the exact topological role transitions
// produced by operator managedRoles (retired roles first with NOLOGIN PASSWORD
// NULL and all memberships revoked, then owner, then active users) against a
// real PostgreSQL server, proving zero circular-membership (0LP01) errors.
func applyManagedRolesToPostgres(t *testing.T, ctx context.Context, admin *pgx.Conn, roles []managedRoleStep) {
	t.Helper()
	for _, r := range roles {
		var exists bool
		if err := admin.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)`, r.name).Scan(&exists); err != nil {
			t.Fatalf("check role %s: %v", r.name, err)
		}
		if !exists {
			stmt := fmt.Sprintf(`CREATE ROLE %s`, pgx.Identifier{r.name}.Sanitize())
			if r.login {
				stmt += fmt.Sprintf(` LOGIN PASSWORD '%s'`, r.password)
			} else {
				stmt += ` NOLOGIN PASSWORD NULL`
			}
			if r.createdb {
				stmt += ` CREATEDB`
			}
			if _, err := admin.Exec(ctx, stmt); err != nil {
				t.Fatalf("create role %s: %v", r.name, err)
			}
		} else {
			stmt := fmt.Sprintf(`ALTER ROLE %s`, pgx.Identifier{r.name}.Sanitize())
			if r.login {
				stmt += fmt.Sprintf(` LOGIN PASSWORD '%s'`, r.password)
			} else {
				stmt += ` NOLOGIN PASSWORD NULL`
			}
			if r.createdb {
				stmt += ` CREATEDB`
			} else {
				stmt += ` NOCREATEDB`
			}
			if _, err := admin.Exec(ctx, stmt); err != nil {
				t.Fatalf("alter role %s: %v", r.name, err)
			}
		}
		// Reconcile pg_auth_members memberships exactly as CNPG does: revoke
		// memberships not in r.inRoles, then grant missing ones.
		rows, err := admin.Query(ctx, `
			SELECT r.rolname
			FROM pg_auth_members m
			JOIN pg_roles r ON r.oid = m.roleid
			JOIN pg_roles member ON member.oid = m.member
			WHERE member.rolname = $1`, r.name)
		if err != nil {
			t.Fatalf("read memberships of %s: %v", r.name, err)
		}
		var current []string
		for rows.Next() {
			var parent string
			if err := rows.Scan(&parent); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			current = append(current, parent)
		}
		rows.Close()
		for _, parent := range current {
			if !slices.Contains(r.inRoles, parent) {
				if _, err := admin.Exec(ctx, fmt.Sprintf(`REVOKE %s FROM %s`, pgx.Identifier{parent}.Sanitize(), pgx.Identifier{r.name}.Sanitize())); err != nil {
					t.Fatalf("revoke %s from %s: %v", parent, r.name, err)
				}
			}
		}
		for _, parent := range r.inRoles {
			if !slices.Contains(current, parent) {
				if _, err := admin.Exec(ctx, fmt.Sprintf(`GRANT %s TO %s`, pgx.Identifier{parent}.Sanitize(), pgx.Identifier{r.name}.Sanitize())); err != nil {
					t.Fatalf("grant %s to %s: %v", parent, r.name, err)
				}
			}
		}
	}
}

// pgDumpReaches reports whether the pg_dump on PATH can dump the server at
// uri: pg_dump refuses a server of a newer major ("aborting because of server
// version mismatch"), as the hosted runner's 16 does against CI's PostgreSQL
// 17, so the export check runs only where the client is new enough.
func pgDumpReaches(t *testing.T, pgDump, uri string) bool {
	t.Helper()
	out, err := exec.Command(pgDump, "--version").Output()
	if err != nil {
		t.Fatalf("pg_dump --version: %v", err)
	}
	var client int
	if fields := strings.Fields(string(out)); len(fields) >= 3 {
		client, _ = strconv.Atoi(strings.SplitN(fields[2], ".", 2)[0])
	}
	server := 0
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, uri)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if err := conn.QueryRow(ctx, `SELECT current_setting('server_version_num')::int / 10000`).Scan(&server); err != nil {
		t.Fatalf("server version: %v", err)
	}
	if client < server {
		t.Logf("skipping the export check: pg_dump %d cannot dump a PostgreSQL %d server", client, server)
		return false
	}
	return true
}

type managedRoleStep struct {
	name     string
	login    bool
	createdb bool
	password string
	inRoles  []string
}

// TestRecoveredRotatedRolesRealPostgresIntegration proves against a real
// PostgreSQL server that our recovered role projection converges with zero
// circular-membership errors across post-rotation, pre-rotation, same-name
// reissue, and unrotated-default recoveries; that the recovered default reads,
// writes, and introspects tables owned by both the original owner and earlier
// rotated defaults; and that every non-default login is rejected (NOLOGIN).
func TestRecoveredRotatedRolesRealPostgresIntegration(t *testing.T) {
	base := testDBURI(t)
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("admin connect: %v", err)
	}
	defer func() { _ = admin.Close(ctx) }()

	suffix := fmt.Sprintf("m1056_%d", time.Now().UnixNano()%100000)
	dbname := "db_" + suffix
	owner := "own_" + suffix
	cred1 := "c1_" + suffix
	cred2 := "c2_" + suffix
	aux := "aux_" + suffix
	allRoles := []string{cred2, cred1, aux, owner}

	cleanup := func() {
		_, _ = admin.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, dbname)
		_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS `+dbname)
		for _, r := range allRoles {
			_, _ = admin.Exec(ctx, `DROP ROLE IF EXISTS `+r)
		}
	}
	cleanup()
	t.Cleanup(cleanup)

	// 1. Seed source-like PGDATA after two rotations: owner created t_owner,
	// cred1 (member of owner) created t_cred1, cred2 (member of owner, cred1)
	// created t_cred2, and aux is an active LOGIN role.
	for _, stmt := range []string{
		fmt.Sprintf(`CREATE ROLE %s LOGIN CREATEDB PASSWORD 'old_owner_pw'`, owner),
		fmt.Sprintf(`GRANT pg_monitor TO %s`, owner),
		fmt.Sprintf(`CREATE DATABASE %s OWNER %s`, dbname, owner),
		fmt.Sprintf(`CREATE ROLE %s LOGIN CREATEDB PASSWORD 'old_c1_pw'`, cred1),
		fmt.Sprintf(`GRANT %s TO %s`, owner, cred1),
		fmt.Sprintf(`CREATE ROLE %s LOGIN CREATEDB PASSWORD 'old_c2_pw'`, cred2),
		fmt.Sprintf(`GRANT %s, %s TO %s`, owner, cred1, cred2),
		fmt.Sprintf(`CREATE ROLE %s LOGIN PASSWORD 'old_aux_pw'`, aux),
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed %s: %v", stmt, err)
		}
	}
	execAs(t, withRole(t, base, dbname, owner, "old_owner_pw"),
		`CREATE TABLE t_owner (id int PRIMARY KEY, v text)`,
		`INSERT INTO t_owner VALUES (1, 'by_owner')`,
	)
	execAs(t, withRole(t, base, dbname, cred1, "old_c1_pw"),
		`CREATE TABLE t_cred1 (id int PRIMARY KEY, v text)`,
		`INSERT INTO t_cred1 VALUES (1, 'by_cred1')`,
	)
	execAs(t, withRole(t, base, dbname, cred2, "old_c2_pw"),
		`CREATE TABLE t_cred2 (id int PRIMARY KEY, v text)`,
		`INSERT INTO t_cred2 VALUES (1, 'by_cred2')`,
	)

	// 2. Apply recovered rotated managedRoles (topological order: retired
	// non-owner logins first, then retired owner, then fresh cred2 default).
	applyManagedRolesToPostgres(t, ctx, admin, []managedRoleStep{
		{name: cred1, login: false},
		{name: aux, login: false},
		{name: owner, login: false, inRoles: []string{"pg_monitor"}},
		{name: cred2, login: true, createdb: true, password: "fresh_rec_c2_pw", inRoles: []string{owner, cred1, aux}},
	})

	// 3. Recovered default reads, writes, and runs full table scans (logical
	// export permissions) on tables created by owner, cred1, and cred2, and
	// inherits pg_monitor through owner for Insights visibility.
	recURI := withRole(t, base, dbname, cred2, "fresh_rec_c2_pw")
	execAs(t, recURI,
		`INSERT INTO t_owner VALUES (2, 'from_recovered')`,
		`INSERT INTO t_cred1 VALUES (2, 'from_recovered')`,
		`INSERT INTO t_cred2 VALUES (2, 'from_recovered')`,
	)
	for _, tbl := range []string{"t_owner", "t_cred1", "t_cred2"} {
		if !queryBool(t, recURI, fmt.Sprintf(`SELECT count(*) = 2 FROM %s`, tbl)) {
			t.Fatalf("recovered default did not read 2 rows from %s", tbl)
		}
	}
	if !queryBool(t, recURI, `SELECT pg_has_role(current_user, 'pg_monitor', 'USAGE')`) {
		t.Fatal("recovered default did not inherit pg_monitor through owner")
	}
	if pgDump, lookErr := exec.LookPath("pg_dump"); lookErr == nil && pgDumpReaches(t, pgDump, recURI) {
		dumpDir := t.TempDir() + "/export"
		cmd := exec.CommandContext(ctx, pgDump, "--format=directory", "--file="+dumpDir, recURI)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("pg_dump as recovered default failed: %v\n%s", err, out)
		}
	}
	// Old password for cred2 AND every non-default source user must fail login.
	for _, attempt := range []struct{ user, pw string }{
		{cred2, "old_c2_pw"},
		{owner, "old_owner_pw"},
		{cred1, "old_c1_pw"},
		{aux, "old_aux_pw"},
	} {
		conn, err := pgx.Connect(ctx, withRole(t, base, dbname, attempt.user, attempt.pw))
		if err == nil {
			_ = conn.Close(ctx)
			t.Fatalf("login as %s with source password unexpectedly succeeded", attempt.user)
		}
	}

	// 4. Same-name reissue mid-window recovery: in PGDATA cred2 is currently a
	// member of cred1, and the recovered spec retires cred2 while making cred1
	// the default (inRoles: [owner, cred2, aux]). Topological ordering revokes
	// cred2's memberships BEFORE granting cred2 to cred1 — zero cycle error.
	applyManagedRolesToPostgres(t, ctx, admin, []managedRoleStep{
		{name: cred2, login: false},
		{name: aux, login: false},
		{name: owner, login: false, inRoles: []string{"pg_monitor"}},
		{name: cred1, login: true, createdb: true, password: "fresh_rec_c1_pw", inRoles: []string{owner, cred2, aux}},
	})
	recC1URI := withRole(t, base, dbname, cred1, "fresh_rec_c1_pw")
	execAs(t, recC1URI,
		`INSERT INTO t_owner VALUES (3, 'reissued_c1')`,
		`INSERT INTO t_cred2 VALUES (3, 'reissued_c1')`,
	)

	// 5. Unrotated default recovery (DefaultUser == "") where owner is active
	// default and retired cred1/cred2 previously held owner membership:
	// topological order strips cred1/cred2 memberships first, then grants them
	// to owner — zero cycle error and owner reads/writes t_cred1 and t_cred2.
	applyManagedRolesToPostgres(t, ctx, admin, []managedRoleStep{
		{name: cred1, login: false},
		{name: cred2, login: false},
		{name: aux, login: false},
		{name: owner, login: true, createdb: true, password: "fresh_owner_pw", inRoles: []string{"pg_monitor", cred1, cred2, aux}},
	})
	recOwnerURI := withRole(t, base, dbname, owner, "fresh_owner_pw")
	execAs(t, recOwnerURI,
		`INSERT INTO t_cred1 VALUES (4, 'by_active_owner')`,
		`INSERT INTO t_cred2 VALUES (4, 'by_active_owner')`,
	)

	// 6. Pre-rotation TargetTime recovery: in PGDATA only owner exists (neither
	// retired cred1 nor active default cred2 existed at TargetTime). Emitting
	// retired roles before active default creates cred1 first so cred2's GRANT
	// succeeds in one pass, and cred2 reads/writes owner's table while owner is
	// retired (NOLOGIN).
	preDB := "db_pre_" + suffix
	preOwner := "pown_" + suffix
	preCred1 := "pc1_" + suffix
	preCred2 := "pc2_" + suffix
	preCleanup := func() {
		_, _ = admin.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, preDB)
		_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS `+preDB)
		for _, r := range []string{preCred2, preCred1, preOwner} {
			_, _ = admin.Exec(ctx, `DROP ROLE IF EXISTS `+r)
		}
	}
	preCleanup()
	t.Cleanup(preCleanup)
	for _, stmt := range []string{
		fmt.Sprintf(`CREATE ROLE %s LOGIN CREATEDB PASSWORD 'pre_owner_pw'`, preOwner),
		fmt.Sprintf(`GRANT pg_monitor TO %s`, preOwner),
		fmt.Sprintf(`CREATE DATABASE %s OWNER %s`, preDB, preOwner),
	} {
		if _, err := admin.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed pre-rotation %s: %v", stmt, err)
		}
	}
	execAs(t, withRole(t, base, preDB, preOwner, "pre_owner_pw"),
		`CREATE TABLE t_pre (id int PRIMARY KEY, v text)`,
		`INSERT INTO t_pre VALUES (1, 'before_rotation')`,
	)
	applyManagedRolesToPostgres(t, ctx, admin, []managedRoleStep{
		{name: preCred1, login: false},
		{name: preOwner, login: false, inRoles: []string{"pg_monitor"}},
		{name: preCred2, login: true, createdb: true, password: "fresh_pre_c2_pw", inRoles: []string{preOwner, preCred1}},
	})
	preURI := withRole(t, base, preDB, preCred2, "fresh_pre_c2_pw")
	execAs(t, preURI, `INSERT INTO t_pre VALUES (2, 'after_pre_recovery')`)
	if !queryBool(t, preURI, `SELECT count(*) = 2 FROM t_pre`) {
		t.Fatal("pre-rotation recovered default did not read 2 rows from t_pre")
	}
	if conn, err := pgx.Connect(ctx, withRole(t, base, preDB, preOwner, "pre_owner_pw")); err == nil {
		_ = conn.Close(ctx)
		t.Fatal("retired owner unexpectedly logged in on pre-rotation recovery")
	}
}
