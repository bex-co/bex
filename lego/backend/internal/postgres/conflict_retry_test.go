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
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/graphql-go/graphql/gqlerrors"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// conflictPatchClient injects Kubernetes 409 Conflict on the first N Database
// Patch calls, optionally invoking onConflict before returning the 409 to
// simulate a concurrent writer mutating the CR between attempts.
type conflictPatchClient struct {
	client.Client
	failFirst  int
	attempts   atomic.Int32
	onConflict func(ctx context.Context, cl client.Client, attempt int)
}

func (c *conflictPatchClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	if _, ok := obj.(*appv1alpha1.Database); ok {
		n := int(c.attempts.Add(1))
		if n <= c.failFirst {
			if c.onConflict != nil {
				c.onConflict(ctx, c.Client, n)
			}
			return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "databases"}, obj.GetName(), errors.New("object has been modified"))
		}
	}
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func conflictTestDB(name string) *appv1alpha1.Database {
	d := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: "default",
			UID:       types.UID("uid-" + name),
			Labels: map[string]string{
				core.LabelTenant:      "tea-race",
				core.LabelProject:     "prj-1",
				core.LabelEnvironment: "env-1",
			},
		},
		Spec: appv1alpha1.DatabaseSpec{
			Name: name,
			Plan: "1c-2g",
			Users: []appv1alpha1.DatabaseUser{
				{Name: "appuser", SecretName: name + "-user-appuser"},
				{Name: "newowner", SecretName: name + "-user-newowner", OwnerPrivileges: true},
			},
			DefaultUser: "newowner",
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:          appv1alpha1.DBPhaseReady,
			BackupsEnabled: true,
		},
	}
	d.Status.SecretName = d.ConnectionSecretName()
	return d
}

// TestOptimisticLockPostgresMutationsRetryAndMapExhaustedConflicts verifies
// w36/m842 t005: transient K8s 409 Conflicts retry cleanly, exhausted conflicts
// return typed core.ErrConflict (409, never 500 internal error) across REST,
// MCP, and GraphQL, and concurrent placement/domain invariant changes are
// honored on retry.
func TestOptimisticLockPostgresMutationsRetryAndMapExhaustedConflicts(t *testing.T) {
	ctx := context.Background()

	// 1. Transient single-attempt 409 Conflict succeeds on retry for every site.
	t.Run("transient conflict retries cleanly across all Postgres CR writers", func(t *testing.T) {
		cases := []struct {
			name string
			run  func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database)
		}{
			{
				name: "CreateExport",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					exp, err := svc.CreateExport(ctx, db.Name)
					if err != nil {
						t.Fatalf("CreateExport: %v", err)
					}
					got := getDatabase(t, cl, db.Name)
					if len(got.Spec.Exports) != 1 || got.Spec.Exports[0].ID != exp.ID {
						t.Fatalf("exports = %+v, want %s", got.Spec.Exports, exp.ID)
					}
				},
			},
			{
				name: "CreateUser",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					res, err := svc.CreateUser(ctx, db.Name, "alice")
					if err != nil {
						t.Fatalf("CreateUser: %v", err)
					}
					if res.Name != "alice" || res.Password == "" {
						t.Fatalf("CreateUser result = %+v", res)
					}
					var secs corev1.SecretList
					if err := cl.List(ctx, &secs, client.InNamespace("default")); err != nil {
						t.Fatal(err)
					}
					// Only one newly generated Secret created (reused across conflict retry).
					found := 0
					for _, s := range secs.Items {
						if string(s.Data["username"]) == "alice" {
							found++
						}
					}
					if found != 1 {
						t.Fatalf("alice Secrets = %d, want 1", found)
					}
				},
			},
			{
				name: "CreateCredential",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if _, err := svc.CreateCredential(ctx, db.Name, "cred2"); err != nil {
						t.Fatalf("CreateCredential: %v", err)
					}
					if got := getDatabase(t, cl, db.Name); got.Spec.DefaultUser != "cred2" {
						t.Fatalf("DefaultUser = %q, want cred2", got.Spec.DefaultUser)
					}
				},
			},
			{
				name: "DeleteUser",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if err := svc.DeleteUser(ctx, db.Name, "appuser"); err != nil {
						t.Fatalf("DeleteUser: %v", err)
					}
					got := getDatabase(t, cl, db.Name)
					for _, u := range got.Spec.Users {
						if u.Name == "appuser" {
							t.Fatalf("appuser still in Spec.Users after DeleteUser")
						}
					}
				},
			},
			{
				name: "DeleteCredential retireOwner",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					owner := db.Spec.EffectiveDatabaseUser(db.Name)
					if _, err := svc.DeleteCredential(ctx, db.Name, owner); err != nil {
						t.Fatalf("DeleteCredential(owner): %v", err)
					}
					got := getDatabase(t, cl, db.Name)
					if len(got.Spec.DeletedUsers) != 1 || got.Spec.DeletedUsers[0] != owner {
						t.Fatalf("DeletedUsers = %v, want [%s]", got.Spec.DeletedUsers, owner)
					}
				},
			},
			{
				name: "writeLogicalReplication",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					want := &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "appuser", Schemas: []string{"public"}}
					updated, err := svc.writeLogicalReplication(ctx, db, want)
					if err != nil {
						t.Fatalf("writeLogicalReplication: %v", err)
					}
					if updated.Spec.LogicalReplication == nil || updated.Spec.LogicalReplication.PublisherRole != "appuser" {
						t.Fatalf("LogicalReplication = %+v", updated.Spec.LogicalReplication)
					}
				},
			},
			{
				name: "SetProjectID",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if err := svc.SetProjectID(ctx, db.Name, "env-1", "prj-2"); err != nil {
						t.Fatalf("SetProjectID: %v", err)
					}
					if got := getDatabase(t, cl, db.Name); got.Labels[core.LabelProject] != "prj-2" {
						t.Fatalf("project = %q, want prj-2", got.Labels[core.LabelProject])
					}
				},
			},
			{
				name: "RepairProjectID",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if err := svc.RepairProjectID(ctx, db.Name, "env-1", "prj-repaired"); err != nil {
						t.Fatalf("RepairProjectID: %v", err)
					}
					got := getDatabase(t, cl, db.Name)
					if got.Labels[core.LabelProject] != "prj-repaired" || got.Labels[core.LabelEnvironment] != "env-1" {
						t.Fatalf("labels = %v", got.Labels)
					}
				},
			},
			{
				name: "SetEnvironmentID",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if err := svc.SetEnvironmentID(ctx, db.Name, "env-1", "env-2"); err != nil {
						t.Fatalf("SetEnvironmentID: %v", err)
					}
					if got := getDatabase(t, cl, db.Name); got.Labels[core.LabelEnvironment] != "env-2" {
						t.Fatalf("env = %q, want env-2", got.Labels[core.LabelEnvironment])
					}
				},
			},
			{
				name: "SetEnvironmentIPAllowList",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if err := svc.SetEnvironmentIPAllowList(ctx, db.Name, "env-1", []string{"198.51.100.0/24"}); err != nil {
						t.Fatalf("SetEnvironmentIPAllowList: %v", err)
					}
					if got := getDatabase(t, cl, db.Name); len(got.Spec.EnvironmentIPAllowList) != 1 {
						t.Fatalf("EnvironmentIPAllowList = %v", got.Spec.EnvironmentIPAllowList)
					}
				},
			},
			{
				name: "SetEnvironmentIsolation",
				run: func(t *testing.T, svc *Service, cl client.Client, db *appv1alpha1.Database) {
					if err := svc.SetEnvironmentIsolation(ctx, db.Name, "env-1", true); err != nil {
						t.Fatalf("SetEnvironmentIsolation: %v", err)
					}
					if got := getDatabase(t, cl, db.Name); !core.HasNetworkIsolation(got.Labels) {
						t.Fatalf("isolation label missing: %v", got.Labels)
					}
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				db := conflictTestDB("dpg-retry")
				sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-retry-user-appuser", Namespace: "default"}}
				svc, baseCl := newService(db, sec)
				wrapped := &conflictPatchClient{Client: baseCl, failFirst: 1}
				svc.Client = wrapped
				tc.run(t, svc, baseCl, db)
				if got := wrapped.attempts.Load(); got != 2 {
					t.Fatalf("patch attempts = %d, want 2 (1 conflict + 1 retry)", got)
				}
			})
		}
	})

	// 2. Persistent 409 Conflict exhausts retries and returns typed 409 Conflict across REST, MCP, and GraphQL (never 500).
	t.Run("exhausted conflicts return 409 Conflict across REST, MCP, and GraphQL", func(t *testing.T) {
		db := conflictTestDB("dpg-exhaust")
		svc, baseCl := newService(db)
		wrapped := &conflictPatchClient{Client: baseCl, failFirst: 100}
		svc.Client = wrapped

		// Service-level checks across all writers.
		if _, err := svc.CreateExport(ctx, db.Name); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("CreateExport err = %v, want core.ErrConflict", err)
		}
		if _, err := svc.CreateUser(ctx, db.Name, "bob"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("CreateUser err = %v, want core.ErrConflict", err)
		}
		// Verify CreateUser cleaned up its Secret after exhausted conflicts.
		var secs corev1.SecretList
		if err := baseCl.List(ctx, &secs, client.InNamespace("default")); err != nil {
			t.Fatal(err)
		}
		for _, s := range secs.Items {
			if string(s.Data["username"]) == "bob" {
				t.Fatalf("CreateUser left leaked Secret %s after exhausted conflicts", s.Name)
			}
		}
		if err := svc.DeleteUser(ctx, db.Name, "appuser"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("DeleteUser err = %v, want core.ErrConflict", err)
		}
		if _, err := svc.DeleteCredential(ctx, db.Name, db.Spec.EffectiveDatabaseUser(db.Name)); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("DeleteCredential(owner) err = %v, want core.ErrConflict", err)
		}
		if _, err := svc.writeLogicalReplication(ctx, db.DeepCopy(), &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "appuser"}); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("writeLogicalReplication err = %v, want core.ErrConflict", err)
		}
		if err := svc.SetProjectID(ctx, db.Name, "env-1", "prj-2"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("SetProjectID err = %v, want core.ErrConflict", err)
		}
		if err := svc.RepairProjectID(ctx, db.Name, "env-1", "prj-2"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("RepairProjectID err = %v, want core.ErrConflict", err)
		}
		if err := svc.SetEnvironmentID(ctx, db.Name, "env-1", "env-2"); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("SetEnvironmentID err = %v, want core.ErrConflict", err)
		}
		if err := svc.SetEnvironmentIPAllowList(ctx, db.Name, "env-1", []string{"198.51.100.0/24"}); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("SetEnvironmentIPAllowList err = %v, want core.ErrConflict", err)
		}
		if err := svc.SetEnvironmentIsolation(ctx, db.Name, "env-1", true); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("SetEnvironmentIsolation err = %v, want core.ErrConflict", err)
		}

		// REST: HTTP 409 Conflict (never 500 internal error).
		w := serveREST(svc, http.MethodPost, "/v1/postgres/dpg-exhaust/users", `{"name":"restbob"}`)
		if w.Code != http.StatusConflict {
			t.Fatalf("REST exhausted conflict => %d, want 409: %s", w.Code, w.Body.String())
		}

		// MCP: conflict error text, never redacted "internal error".
		session, cleanup := pgMCPSession(t, svc)
		defer cleanup()
		mcpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "create_postgres_user",
			Arguments: map[string]any{"postgresId": "dpg-exhaust", "name": "mcpbob"},
		})
		if err != nil || !mcpRes.IsError {
			t.Fatalf("MCP create_postgres_user: err=%v res=%+v", err, mcpRes)
		}
		if text := mcpRes.Content[0].(*mcp.TextContent).Text; strings.Contains(text, "internal error") || !strings.Contains(strings.ToLower(text), "conflict") {
			t.Fatalf("MCP exhausted conflict text = %q, want conflict (never internal error)", text)
		}

		// GraphQL: public core.ErrConflict (so the GraphQL error formatter maps
		// it as a public conflict, never redacting to INTERNAL / "internal error").
		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { createDatabaseUser(id: "dpg-exhaust", name: "gqlbob") { name } }`,
		})
		if len(gqlRes.Errors) != 1 {
			t.Fatalf("GraphQL errors = %+v", gqlRes.Errors)
		}
		origErr := gqlRes.Errors[0].OriginalError()
		if ge, ok := origErr.(*gqlerrors.Error); ok {
			origErr = ge.OriginalError
		}
		if !errors.Is(origErr, core.ErrConflict) || !core.IsPublicError(origErr) {
			t.Fatalf("GraphQL original error = %v (msg=%q), want public core.ErrConflict", origErr, gqlRes.Errors[0].Message)
		}
	})

	// 3. Concurrent invariant changes during conflict retry are enforced cleanly.
	t.Run("concurrent move during retry returns RESOURCE_PLACEMENT_CHANGED", func(t *testing.T) {
		db := conflictTestDB("dpg-moved")
		svc, baseCl := newService(db)
		wrapped := &conflictPatchClient{
			Client:    baseCl,
			failFirst: 1,
			onConflict: func(ctx context.Context, cl client.Client, _ int) {
				var cur appv1alpha1.Database
				if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: db.Name}, &cur); err != nil {
					t.Errorf("get in onConflict: %v", err)
					return
				}
				cur.Labels[core.LabelEnvironment] = "env-other"
				if err := cl.Update(ctx, &cur); err != nil {
					t.Errorf("update in onConflict: %v", err)
				}
			},
		}
		svc.Client = wrapped
		err := svc.SetEnvironmentID(ctx, db.Name, "env-1", "env-2")
		if errorCode(err) != "RESOURCE_PLACEMENT_CHANGED" {
			t.Fatalf("SetEnvironmentID after concurrent move = %v, want RESOURCE_PLACEMENT_CHANGED", err)
		}
	})

	t.Run("concurrent duplicate user during retry returns 400 and cleans up Secret", func(t *testing.T) {
		db := conflictTestDB("dpg-dupuser")
		svc, baseCl := newService(db)
		wrapped := &conflictPatchClient{
			Client:    baseCl,
			failFirst: 1,
			onConflict: func(ctx context.Context, cl client.Client, _ int) {
				var cur appv1alpha1.Database
				if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: db.Name}, &cur); err != nil {
					t.Errorf("get in onConflict: %v", err)
					return
				}
				cur.Spec.Users = append(cur.Spec.Users, appv1alpha1.DatabaseUser{Name: "racer", SecretName: "winner-sec"})
				if err := cl.Update(ctx, &cur); err != nil {
					t.Errorf("update in onConflict: %v", err)
				}
			},
		}
		svc.Client = wrapped
		if _, err := svc.CreateUser(ctx, db.Name, "racer"); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("CreateUser duplicate on retry = %v, want ErrBadRequest", err)
		}
		var secs corev1.SecretList
		if err := baseCl.List(ctx, &secs, client.InNamespace("default")); err != nil {
			t.Fatal(err)
		}
		for _, s := range secs.Items {
			if string(s.Data["username"]) == "racer" {
				t.Fatalf("loser CreateUser left leaked Secret %s", s.Name)
			}
		}
	})

	// w6/472: no new default waits for the resume of a database suspended
	// while the create was writing it.
	t.Run("concurrent suspend during retry returns not found and cleans up Secret", func(t *testing.T) {
		db := conflictTestDB("dpg-suspendrace")
		svc, baseCl := newService(db)
		svc.Client = &conflictPatchClient{
			Client:    baseCl,
			failFirst: 1,
			onConflict: func(ctx context.Context, cl client.Client, _ int) {
				var cur appv1alpha1.Database
				if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: db.Name}, &cur); err != nil {
					t.Errorf("get in onConflict: %v", err)
					return
				}
				cur.Spec.Suspended = true
				if err := cl.Update(ctx, &cur); err != nil {
					t.Errorf("update in onConflict: %v", err)
				}
			},
		}
		if _, err := svc.CreateCredential(ctx, db.Name, "racer"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("CreateCredential after a concurrent suspend = %v, want ErrNotFound", err)
		}
		if got := getDatabase(t, baseCl, db.Name); got.Spec.DefaultUser == "racer" {
			t.Fatal("the refused credential became the default")
		}
		var secs corev1.SecretList
		if err := baseCl.List(ctx, &secs, client.InNamespace("default")); err != nil {
			t.Fatal(err)
		}
		for _, s := range secs.Items {
			if string(s.Data["username"]) == "racer" {
				t.Fatalf("the refused create left Secret %s", s.Name)
			}
		}
	})

	t.Run("concurrent logicalReplication mutation during retry returns core.ErrConflict", func(t *testing.T) {
		db := conflictTestDB("dpg-lrrace")
		svc, baseCl := newService(db)
		wrapped := &conflictPatchClient{
			Client:    baseCl,
			failFirst: 1,
			onConflict: func(ctx context.Context, cl client.Client, _ int) {
				var cur appv1alpha1.Database
				if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: db.Name}, &cur); err != nil {
					t.Errorf("get in onConflict: %v", err)
					return
				}
				cur.Spec.LogicalReplication = &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "other"}
				if err := cl.Update(ctx, &cur); err != nil {
					t.Errorf("update in onConflict: %v", err)
				}
			},
		}
		svc.Client = wrapped
		_, err := svc.writeLogicalReplication(ctx, db, &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "appuser"})
		if !errors.Is(err, core.ErrConflict) {
			t.Fatalf("writeLogicalReplication concurrent edit = %v, want core.ErrConflict", err)
		}
	})
}
