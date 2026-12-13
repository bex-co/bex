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
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func versionDatabase(name, plan, version string, backupsEnabled bool) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: plan, Version: version},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, CurrentVersion: version,
			BackupsEnabled: backupsEnabled,
		},
	}
}

// completedVersionBackup is a completed CNPG Backup of cluster name that
// records serverName, as CloudNativePG's in-tree Barman backups do.
func completedVersionBackup(name, serverName string) *unstructured.Unstructured {
	backup := pluginBackup(name, name+"-backup-1", "completed", "2026-11-21T03:00:00Z", 0)
	backup.Object["status"].(map[string]any)["serverName"] = serverName
	return backup
}

// pluginBackup is a CNPG Backup of cluster as the Barman Cloud plugin leaves
// it: no serverName, and the PostgreSQL major CloudNativePG recorded (0: none,
// an object older than CloudNativePG 1.26). stoppedAt "" is a backup that has
// not finished.
func pluginBackup(cluster, name, phase, stoppedAt string, major int64) *unstructured.Unstructured {
	status := map[string]any{"phase": phase, "method": "plugin"}
	if stoppedAt != "" {
		status["stoppedAt"] = stoppedAt
	}
	if major != 0 {
		status["majorVersion"] = major
	}
	backup := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "postgresql.cnpg.io/v1",
		"kind":       "Backup",
		"metadata": map[string]any{
			"name": name, "namespace": "default",
			"labels": map[string]any{labelCNPGCluster: cluster},
		},
		"status": status,
	}}
	backup.SetGroupVersionKind(cnpgBackupGVK)
	return backup
}

func codedErrorCode(err error) string {
	var coded *core.CodedError
	if errors.As(err, &coded) {
		return coded.Code
	}
	return ""
}

func TestSetVersionValidationAndBackupGuard(t *testing.T) {
	tests := []struct {
		name               string
		plan               string
		current            string
		target             string
		backupsEnabled     bool
		backupServerName   string
		backupObjectServer string
		unobserved         bool
		wantCode           string
		wantVersion        string
	}{
		{name: "free upward", plan: "free", target: "17", wantVersion: "17"},
		{name: "version not observed", plan: "free", target: "17", unobserved: true, wantCode: "POSTGRES_VERSION_NOT_OBSERVED", wantVersion: "16"},
		{name: "unknown", plan: "free", target: "20", wantCode: "POSTGRES_VERSION_UNKNOWN", wantVersion: "16"},
		{name: "same", plan: "free", target: "16", wantCode: "POSTGRES_VERSION_NOT_NEWER", wantVersion: "16"},
		{name: "downgrade", plan: "free", target: "15", wantCode: "POSTGRES_VERSION_NOT_NEWER", wantVersion: "16"},
		{name: "13 to 14 below upgrade floor", plan: "free", current: "13", target: "14", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED", wantVersion: "13"},
		{name: "13 to 15 below upgrade floor", plan: "free", current: "13", target: "15", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED", wantVersion: "13"},
		{name: "14 to 15 below upgrade floor", plan: "free", current: "14", target: "15", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED", wantVersion: "14"},
		{name: "13 to floor", plan: "free", current: "13", target: "16", wantVersion: "16"},
		{name: "15 to 18", plan: "free", current: "15", target: "18", wantVersion: "18"},
		{name: "16 to 19 above the in-place ceiling", plan: "free", target: "19", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED", wantVersion: "16"},
		{name: "18 to 19 above the in-place ceiling", plan: "free", current: "18", target: "19", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED", wantVersion: "18"},
		{name: "durable backup disabled", plan: "basic-1gb", target: "17", wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED", wantVersion: "16"},
		{name: "durable backup pending", plan: "basic-1gb", target: "17", backupsEnabled: true, wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED", wantVersion: "16"},
		{name: "durable completed backup", plan: "basic-1gb", target: "17", backupsEnabled: true, backupObjectServer: "upgrade-db", wantVersion: "17"},
		{name: "durable stale generation", plan: "basic-1gb", current: "17", target: "18", backupsEnabled: true, backupServerName: "upgrade-db-pg17", backupObjectServer: "upgrade-db", wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED", wantVersion: "17"},
		{name: "durable current generation", plan: "basic-1gb", current: "17", target: "18", backupsEnabled: true, backupServerName: "upgrade-db-pg17", backupObjectServer: "upgrade-db-pg17", wantVersion: "18"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			current := tt.current
			if current == "" {
				current = "16"
			}
			db := versionDatabase("upgrade-db", tt.plan, current, tt.backupsEnabled)
			if tt.unobserved {
				db.Status.CurrentVersion = ""
			}
			db.Status.BackupServerName = tt.backupServerName
			objects := []client.Object{db}
			if tt.backupObjectServer != "" {
				objects = append(objects, completedVersionBackup("upgrade-db", tt.backupObjectServer))
			}
			svc, cl := newService(objects...)
			_, err := svc.SetVersion(context.Background(), "upgrade-db", tt.target)
			if got := codedErrorCode(err); got != tt.wantCode {
				t.Fatalf("error code = %q (err %v), want %q", got, err, tt.wantCode)
			}
			var got appv1alpha1.Database
			if getErr := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "upgrade-db"}, &got); getErr != nil {
				t.Fatal(getErr)
			}
			if got.Spec.Version != tt.wantVersion {
				t.Errorf("spec.version = %q, want %q", got.Spec.Version, tt.wantVersion)
			}
		})
	}
}

// checkVersionUpgradeTarget is the I/O-free prefix of the gate SetVersion
// runs. Each cell pins the code SetVersion answers for the same live state.
func TestCheckVersionUpgradeTargetMatrix(t *testing.T) {
	for _, tt := range []struct {
		name      string
		current   string
		spec      string
		phase     appv1alpha1.DatabasePhase
		suspended bool
		target    string
		wantCode  string
	}{
		{name: "upward", current: "16", spec: "16", target: "17"},
		{name: "unknown", current: "16", spec: "16", target: "20", wantCode: "POSTGRES_VERSION_UNKNOWN"},
		{name: "suspended blocks upgrade", current: "16", spec: "16", phase: appv1alpha1.DBPhaseReady, suspended: true, target: "17", wantCode: "POSTGRES_SUSPENDED"},
		{name: "running upgrade blocks a retarget", current: "16", spec: "17", phase: appv1alpha1.DBPhaseUpgrading, target: "18", wantCode: "POSTGRES_UPGRADE_IN_PROGRESS"},
		{name: "pre-observation pending upgrade blocks a retarget", current: "16", spec: "17", phase: appv1alpha1.DBPhaseReady, target: "18", wantCode: "POSTGRES_UPGRADE_IN_PROGRESS"},
		{name: "pre-observation pending upgrade blocks same-target retry", current: "16", spec: "17", phase: appv1alpha1.DBPhaseReady, target: "17", wantCode: "POSTGRES_UPGRADE_IN_PROGRESS"},
		{name: "unobserved", current: "", spec: "16", target: "17", wantCode: "POSTGRES_VERSION_NOT_OBSERVED"},
		{name: "same", current: "16", spec: "16", target: "16", wantCode: "POSTGRES_VERSION_NOT_NEWER"},
		{name: "downgrade", current: "16", spec: "16", target: "15", wantCode: "POSTGRES_VERSION_NOT_NEWER"},
		{name: "below floor", current: "14", spec: "14", target: "15", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED"},
		{name: "above the in-place ceiling", current: "18", spec: "18", target: "19", wantCode: "POSTGRES_UPGRADE_TARGET_UNSUPPORTED"},
		{name: "19 has nowhere newer to go", current: "19", spec: "19", target: "19", wantCode: "POSTGRES_VERSION_NOT_NEWER"},
		{name: "19 never goes back", current: "19", spec: "19", target: "18", wantCode: "POSTGRES_VERSION_NOT_NEWER"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := versionDatabase("upgrade-db", "free", tt.spec, false)
			db.Status.CurrentVersion = tt.current
			db.Status.Phase = tt.phase
			db.Spec.Suspended = tt.suspended
			if got := codedErrorCode(checkVersionUpgradeTarget(db, tt.target)); got != tt.wantCode {
				t.Fatalf("code = %q, want %q", got, tt.wantCode)
			}
		})
	}
}

// TestVersionUpgradeRefusesSuspendedAndPendingUpgradesAcrossSurfaces (w5/m1057 t002):
// suspended databases and pre-observation pending upgrades (spec.version > status.currentVersion
// while status.phase is still Ready) return 409 Conflict across REST, GraphQL, and MCP
// without mutating spec.version.
func TestVersionUpgradeRefusesSuspendedAndPendingUpgradesAcrossSurfaces(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name        string
		id          string
		setup       func(*appv1alpha1.Database)
		target      string
		wantCode    string
		wantVersion string
	}{
		{
			name:        "suspended database",
			id:          "dpg-upg-suspended",
			setup:       func(db *appv1alpha1.Database) { db.Spec.Suspended = true },
			target:      "17",
			wantCode:    "POSTGRES_SUSPENDED",
			wantVersion: "16",
		},
		{
			name: "pre-observation pending upgrade",
			id:   "dpg-upg-pending",
			setup: func(db *appv1alpha1.Database) {
				db.Spec.Version = "17"
				db.Status.CurrentVersion = "16"
				db.Status.Phase = appv1alpha1.DBPhaseReady
			},
			target:      "18",
			wantCode:    "POSTGRES_UPGRADE_IN_PROGRESS",
			wantVersion: "17",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := versionDatabase(tc.id, "free", "16", false)
			tc.setup(db)
			svc, cl := newService(db)

			// Service SetVersion + UpdatePostgresDryRun
			if _, err := svc.SetVersion(ctx, tc.id, tc.target); !errors.Is(err, core.ErrConflict) || codedErrorCode(err) != tc.wantCode {
				t.Fatalf("SetVersion err = %v (code=%q), want 409 %s", err, codedErrorCode(err), tc.wantCode)
			}
			target := tc.target
			if _, err := svc.UpdatePostgresDryRun(ctx, tc.id, PostgresPatch{Version: &target}); !errors.Is(err, core.ErrConflict) || codedErrorCode(err) != tc.wantCode {
				t.Fatalf("UpdatePostgresDryRun err = %v (code=%q), want 409 %s", err, codedErrorCode(err), tc.wantCode)
			}

			// REST PATCH /v1/postgres/{id}
			rec := serveREST(svc, http.MethodPatch, "/v1/postgres/"+tc.id, fmt.Sprintf(`{"version":%q}`, tc.target))
			if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Fatalf("REST PATCH => %d %s, want 409 %s", rec.Code, rec.Body.String(), tc.wantCode)
			}

			// GraphQL updateDatabaseVersion + upgradeDatabase
			schema, err := graphql.NewSchema(graphql.SchemaConfig{
				Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
				Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, q := range []string{
				fmt.Sprintf(`mutation { updateDatabaseVersion(id: %q, version: %q) { id } }`, tc.id, tc.target),
				fmt.Sprintf(`mutation { upgradeDatabase(id: %q, newVersion: %q) { id } }`, tc.id, tc.target),
			} {
				res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: ctx})
				if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != tc.wantCode {
					t.Fatalf("GraphQL %s errors = %+v, want single %s", q, res.Errors, tc.wantCode)
				}
			}

			// MCP update_postgres
			cs := newPostgresMCPClient(t, svc)
			mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
				Name:      "update_postgres",
				Arguments: map[string]any{"postgresId": tc.id, "version": tc.target},
			})
			if err != nil || mcpRes == nil || !mcpRes.IsError || len(mcpRes.Content) == 0 {
				t.Fatalf("MCP update_postgres = %+v err=%v, want tool error", mcpRes, err)
			}
			if text, ok := mcpRes.Content[0].(*mcp.TextContent); !ok || !strings.Contains(text.Text, tc.wantCode) {
				t.Fatalf("MCP update_postgres error = %+v, want %s", mcpRes.Content, tc.wantCode)
			}

			// Spec.Version must remain unchanged across every refusal.
			var after appv1alpha1.Database
			if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: tc.id}, &after); err != nil {
				t.Fatal(err)
			}
			if after.Spec.Version != tc.wantVersion {
				t.Fatalf("spec.version mutated to %q, want %q", after.Spec.Version, tc.wantVersion)
			}
		})
	}
}

func TestRESTVersionUpgradeNamedErrorsAndPatch(t *testing.T) {
	svc, cl := newService(versionDatabase("rest-upgrade", "free", "16", false))

	bad := serveREST(svc, "PATCH", "/v1/postgres/rest-upgrade", `{"version":"20"}`)
	if bad.Code != 400 {
		t.Fatalf("unknown version = %d: %s", bad.Code, bad.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(bad.Body.Bytes(), &body)
	if body["code"] != "POSTGRES_VERSION_UNKNOWN" {
		t.Errorf("error code = %v", body["code"])
	}

	ok := serveREST(svc, "PATCH", "/v1/postgres/rest-upgrade", `{"version":"17"}`)
	if ok.Code != 200 {
		t.Fatalf("upgrade = %d: %s", ok.Code, ok.Body.String())
	}
	var got appv1alpha1.Database
	_ = cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "rest-upgrade"}, &got)
	if got.Spec.Version != "17" {
		t.Errorf("spec.version = %q", got.Spec.Version)
	}
}

func TestGraphQLAndMCPVersionUpgradeParity(t *testing.T) {
	ctx := context.Background()

	t.Run("graphql", func(t *testing.T) {
		svc, cl := newService(versionDatabase("gql-upgrade", "free", "16", false))
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `mutation { updateDatabaseVersion(id:"gql-upgrade", version:"17") { id version } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("mutation errors: %v", res.Errors)
		}
		var got appv1alpha1.Database
		_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "gql-upgrade"}, &got)
		if got.Spec.Version != "17" {
			t.Errorf("spec.version = %q", got.Spec.Version)
		}
	})

	t.Run("mcp", func(t *testing.T) {
		svc, cl := newService(versionDatabase("mcp-upgrade", "free", "16", false))
		server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(server)
		serverTransport, clientTransport := mcp.NewInMemoryTransports()
		if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
			t.Fatal(err)
		}
		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer session.Close()
		// w1/m74 folded update_postgres_version into the resource's patch tool.
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_postgres", Arguments: map[string]any{"postgresId": "mcp-upgrade", "version": "17"}})
		if err != nil || result.IsError {
			t.Fatalf("tool: err=%v result=%+v", err, result)
		}
		var got appv1alpha1.Database
		_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "mcp-upgrade"}, &got)
		if got.Spec.Version != "17" {
			t.Errorf("spec.version = %q", got.Spec.Version)
		}
	})
}

// A target below CNPG's in-place upgrade floor is refused on every surface,
// real and dry-run, before any write (w4/308): the stored intent and its
// generation stay on the running major.
func TestUpgradeTargetBelowFloorRefusedEverywhere(t *testing.T) {
	ctx := context.Background()
	const name = "floor-db"
	assertUnchanged := func(t *testing.T, cl client.Client, generation int64) {
		t.Helper()
		var got appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Version != "13" || got.Generation != generation {
			t.Errorf("spec.version=%q generation=%d, want 13 at %d", got.Spec.Version, got.Generation, generation)
		}
	}
	generationOf := func(cl client.Client) int64 {
		var got appv1alpha1.Database
		_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &got)
		return got.Generation
	}

	for _, body := range []string{`{"version":"14"}`, `{"version":"15","dryRun":true}`} {
		t.Run("rest "+body, func(t *testing.T) {
			svc, cl := newService(versionDatabase(name, "free", "13", false))
			gen := generationOf(cl)
			rec := serveREST(svc, "PATCH", "/v1/postgres/"+name, body)
			var resp map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &resp)
			if rec.Code != 400 || resp["code"] != "POSTGRES_UPGRADE_TARGET_UNSUPPORTED" {
				t.Fatalf("PATCH %s = %d %s", body, rec.Code, rec.Body.String())
			}
			assertUnchanged(t, cl, gen)
		})
	}

	t.Run("graphql", func(t *testing.T) {
		svc, cl := newService(versionDatabase(name, "free", "13", false))
		gen := generationOf(cl)
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `mutation { updateDatabaseVersion(id:"floor-db", version:"14") { id version } }`})
		if len(res.Errors) != 1 || res.Errors[0].Extensions["code"] != "POSTGRES_UPGRADE_TARGET_UNSUPPORTED" {
			t.Fatalf("errors = %+v", res.Errors)
		}
		assertUnchanged(t, cl, gen)
	})

	for _, dryRun := range []bool{false, true} {
		t.Run(fmt.Sprintf("mcp dryRun=%v", dryRun), func(t *testing.T) {
			svc, cl := newService(versionDatabase(name, "free", "13", false))
			gen := generationOf(cl)
			server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
			svc.RegisterMCP(server)
			serverTransport, clientTransport := mcp.NewInMemoryTransports()
			if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
				t.Fatal(err)
			}
			session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_postgres", Arguments: map[string]any{"postgresId": name, "version": "15", "dryRun": dryRun}})
			if err != nil || !result.IsError {
				t.Fatalf("tool: err=%v result=%+v, want a tool error", err, result)
			}
			text, _ := result.Content[0].(*mcp.TextContent)
			if text == nil || !strings.Contains(text.Text, "POSTGRES_UPGRADE_TARGET_UNSUPPORTED") {
				t.Fatalf("tool error = %+v", result.Content)
			}
			assertUnchanged(t, cl, gen)
		})
	}

	// A patch without a version is not an upgrade and is unaffected.
	t.Run("omitted version", func(t *testing.T) {
		svc, cl := newService(versionDatabase(name, "free", "13", false))
		rec := serveREST(svc, "PATCH", "/v1/postgres/"+name, `{"name":"renamed"}`)
		if rec.Code != 200 {
			t.Fatalf("rename = %d %s", rec.Code, rec.Body.String())
		}
		var got appv1alpha1.Database
		_ = cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, &got)
		if got.Spec.Version != "13" {
			t.Errorf("spec.version = %q, want 13", got.Spec.Version)
		}
	})
}

// w3/150: a fresh recovery (upgrade clone) starts its upgrade as soon as it is
// available — before its own first backup completes — when its live source
// holds a completed backup in the restored generation. Once the clone itself
// has moved to a post-upgrade generation, or if its source is gone or unbacked,
// the backup guard still requires a completed backup.
func TestFreshRecoveryUpgradeUsesSourceBackup(t *testing.T) {
	ctx := context.Background()
	now := metav1.NewTime(time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC))

	newClone := func(name string, rec *appv1alpha1.DatabaseRecovery) *appv1alpha1.Database {
		d := versionDatabase(name, "basic-1gb", "16", true)
		d.Spec.Name = "orders-upgrade-clone-ab12"
		d.Spec.Recovery = rec
		d.Labels = map[string]string{core.LabelTenant: "tea-a"}
		d.Status.BackupServerName = name
		return d
	}
	newSource := func(name string) *appv1alpha1.Database {
		d := versionDatabase(name, "basic-1gb", "16", true)
		d.Spec.Name = "orders"
		d.Labels = map[string]string{core.LabelTenant: "tea-a"}
		d.Status.BackupServerName = name
		return d
	}

	tests := []struct {
		name     string
		setup    func() ([]client.Object, string)
		target   string
		wantCode string
	}{
		{
			name: "fresh clone backed by source plugin backup",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16),
					pluginBackup("dpg-clone", "clone-b1", "running", "", 16),
				}, ""
			},
			target: "18",
		},
		{
			name: "fresh clone backed by source ObjectStore window only",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				src.Status.BackupServerName = "tea-a-dpg-src"
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "tea-a-dpg-src",
				})
				return []client.Object{src, clone}, "tea-a-dpg-src"
			},
			target: "18",
		},
		{
			name: "fresh clone whose source already upgraded still has its PG-16 backup",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				src.Spec.Version = "18"
				src.Status.CurrentVersion = "18"
				src.Status.BackupServerName = "dpg-src-pg18"
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b16", "completed", "2026-11-29T10:00:00Z", 16),
				}, ""
			},
			target: "18",
		},
		{
			name: "fresh clone with omitted SourceBackupServerName defaults to source archive base",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-src"})
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16),
				}, ""
			},
			target: "18",
		},
		{
			name: "fresh clone refused when source was deleted",
			setup: func() ([]client.Object, string) {
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				return []client.Object{clone}, "dpg-src"
			},
			target:   "18",
			wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED",
		},
		{
			name: "fresh clone refused when source is deleting",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				src.DeletionTimestamp = &now
				src.Finalizers = []string{"app.bex.co/db-cleanup"}
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16),
				}, ""
			},
			target:   "18",
			wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED",
		},
		{
			name: "fresh clone refused when source has no completed backup in that generation",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b1", "running", "", 16),
				}, ""
			},
			target:   "18",
			wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED",
		},
		{
			name: "clone already upgraded once needs its own new-generation backup",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				clone.Spec.Version = "17"
				clone.Status.CurrentVersion = "17"
				clone.Status.BackupServerName = "dpg-clone-pg17"
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16),
				}, "dpg-src"
			},
			target:   "18",
			wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED",
		},
		{
			name: "non-recovered database named like an upgrade clone still needs its own backup",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				fakeClone := newClone("dpg-clone", nil)
				return []client.Object{
					src, fakeClone,
					pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16),
				}, "dpg-src"
			},
			target:   "18",
			wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED",
		},
		{
			name: "cross-tenant source in shared namespace cannot satisfy backup guard",
			setup: func() ([]client.Object, string) {
				src := newSource("dpg-src")
				src.Labels = map[string]string{core.LabelTenant: "tea-other"}
				clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
					SourceDatabase:         "dpg-src",
					SourceBackupServerName: "dpg-src",
				})
				return []client.Object{
					src, clone,
					pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16),
				}, "dpg-src"
			},
			target:   "18",
			wantCode: "POSTGRES_UPGRADE_BACKUP_REQUIRED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			objs, windowServer := tt.setup()
			svc, cl := newServicePostgresResources(objs...)
			if windowServer != "" {
				seedBarmanRecoveryWindow(t, cl, windowServer, "2026-11-29T09:00:00Z", "2026-11-29T10:00:00Z")
			}
			_, err := svc.SetVersion(ctx, "dpg-clone", tt.target)
			if got := codedErrorCode(err); got != tt.wantCode {
				t.Fatalf("SetVersion error code = %q (err %v), want %q", got, err, tt.wantCode)
			}
			var got appv1alpha1.Database
			if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-clone"}, &got); err != nil {
				t.Fatal(err)
			}
			if tt.wantCode == "" && got.Spec.Version != tt.target {
				t.Errorf("spec.version = %q, want %q", got.Spec.Version, tt.target)
			}
		})
	}

	// Production databases live in their workspace namespace (<ws>), where the
	// operator prefixes status.backupServerName with "<ws>-".
	t.Run("workspace namespace fresh clone accepted across REST dryRun and SetVersion", func(t *testing.T) {
		src := newSource("dpg-src")
		src.Namespace = "tea-a"
		src.Status.BackupServerName = "tea-a-dpg-src"
		clone := newClone("dpg-clone", &appv1alpha1.DatabaseRecovery{
			SourceDatabase:         "dpg-src",
			SourceBackupServerName: "tea-a-dpg-src",
		})
		clone.Namespace = "tea-a"
		clone.Status.BackupServerName = "tea-a-dpg-clone"
		backup := pluginBackup("dpg-src", "src-b1", "completed", "2026-11-29T10:00:00Z", 16)
		backup.SetNamespace("tea-a")

		svc, cl := newServicePostgresResources(src, clone, backup)
		svc.Namespace = "tea-a"

		if code, errCode := upgradeDryRunREST(t, svc, "dpg-clone"); code != 200 {
			t.Fatalf("dryRun upgrade = %d %s, want 200", code, errCode)
		}
		if _, err := svc.SetVersion(ctx, "dpg-clone", "18"); err != nil {
			t.Fatalf("SetVersion: %v", err)
		}
		var got appv1alpha1.Database
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "dpg-clone"}, &got); err != nil {
			t.Fatal(err)
		}
		if got.Spec.Version != "18" {
			t.Errorf("spec.version = %q, want 18", got.Spec.Version)
		}
	})
}

// TestSimultaneousPlanAndVersionUpgradeCanonicalizesRenderAliases (w36/m840):
// Render plan aliases (basic_256mb, 0.1c-256mb, basic_1gb, 0.5c-1g, pro_4gb,
// 1c-4g) must trigger 409 POSTGRES_UPGRADE_BACKUP_REQUIRED identically to
// canonical plan IDs on simultaneous plan + major-version upgrades across
// UpdatePostgres, UpdatePostgresDryRun, REST PATCH, and MCP update_postgres.
func TestSimultaneousPlanAndVersionUpgradeCanonicalizesRenderAliases(t *testing.T) {
	cases := []struct {
		alias     string
		canonical string
	}{
		{"basic-256mb", "basic-256mb"},
		{"basic_256mb", "basic-256mb"},
		{"0.1c-256mb", "basic-256mb"},
		{"basic_1gb", "basic-1gb"},
		{"0.5c-1g", "basic-1gb"},
		{"pro_4gb", "pro-4gb"},
		{"1c-4g", "pro-4gb"},
	}
	for _, tc := range cases {
		t.Run(tc.alias, func(t *testing.T) {
			db := versionDatabase("dpg-free-up", "free", "16", false)
			svc, _ := newService(db)
			svc.Payment = &switchablePaymentGate{bound: true}
			ctx := context.Background()

			targetVer := "17"
			plan := tc.alias

			for _, dryRun := range []bool{false, true} {
				var err error
				if dryRun {
					_, err = svc.UpdatePostgresDryRun(ctx, db.Name, PostgresPatch{Plan: &plan, Version: &targetVer})
				} else {
					_, err = svc.UpdatePostgres(ctx, db.Name, PostgresPatch{Plan: &plan, Version: &targetVer})
				}
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != "POSTGRES_UPGRADE_BACKUP_REQUIRED" {
					t.Fatalf("dryRun=%v: err = %v, want 409 POSTGRES_UPGRADE_BACKUP_REQUIRED", dryRun, err)
				}
				if gotPlan := coded.Params["plan"]; gotPlan != tc.canonical {
					t.Fatalf("dryRun=%v: coded plan param = %v, want canonical %q", dryRun, gotPlan, tc.canonical)
				}
			}

			// REST PATCH ?dryRun=true
			res := serveREST(svc, http.MethodPatch, "/v1/postgres/"+db.Name+"?dryRun=true",
				fmt.Sprintf(`{"plan":%q,"version":"17"}`, tc.alias))
			if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), "POSTGRES_UPGRADE_BACKUP_REQUIRED") {
				t.Fatalf("REST PATCH alias=%s => %d %s, want 409 POSTGRES_UPGRADE_BACKUP_REQUIRED", tc.alias, res.Code, res.Body)
			}

			// MCP update_postgres
			session, cleanup := pgMCPSession(t, svc)
			defer cleanup()
			mcpRes, err := session.CallTool(ctx, &mcp.CallToolParams{
				Name: "update_postgres",
				Arguments: map[string]any{
					"postgresId": db.Name,
					"plan":       tc.alias,
					"version":    "17",
					"dryRun":     true,
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !mcpRes.IsError {
				t.Fatalf("MCP update_postgres alias=%s succeeded, want POSTGRES_UPGRADE_BACKUP_REQUIRED error", tc.alias)
			}
		})
	}
}
