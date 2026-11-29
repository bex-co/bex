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

package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestApplicationDatabaseVectorOnCNPG is w8/m84's actual-CNPG gate, on the
// upstream images a cluster runs when no bex operand is adopted (the
// adoption's rollback): on a real CloudNativePG (BEX_CNPG_KUBECONFIG names a
// cluster running it, e.g. kind plus the cnpg chart the platform pins) and
// each of bex's pinned upstream major images (BEX_CNPG_MAJORS narrows them,
// e.g. "18"), the application owner's `CREATE EXTENSION IF NOT EXISTS vector`
// is refused until the operator's CNPG Database child is applied, then
// succeeds as a no-op and real vector values, distance, an HNSW index and the
// hstore and pg_stat_statements neighbors all work for that owner. Deleting
// the child, as the operator does once the cluster's allowlist admits vector
// (w21/m586), keeps the database, the extension, its rows and the HNSW
// answer (retain), and reapplying it changes nothing. Opt-in: needs the
// cluster and kubectl.
func TestApplicationDatabaseVectorOnCNPG(t *testing.T) {
	kubeconfig := os.Getenv("BEX_CNPG_KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("set BEX_CNPG_KUBECONFIG to a cluster running CloudNativePG")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	cl, err := client.New(cfg, client.Options{})
	if err != nil {
		t.Fatal(err)
	}
	majors := slices.Sorted(maps.Keys(cnpgExportImages))
	if only := os.Getenv("BEX_CNPG_MAJORS"); only != "" {
		majors = strings.Split(only, ",")
	}
	withBexOperands(t, map[string]string{})
	for _, major := range majors {
		t.Run("PG"+major, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			const dbname, owner = "orders_prod", "orders_app"
			ns, asOwner := startCNPGDatabase(t, cl, kubeconfig, "bex-vector-it", major, dbname, owner, nil)
			const migration = "CREATE EXTENSION IF NOT EXISTS vector"
			if out, err := asOwner(migration); err == nil || !strings.Contains(out, "permission denied") {
				t.Fatalf("before the child, the owner's migration = %v %q, want permission denied", err, out)
			}

			child := &unstructured.Unstructured{}
			child.SetGroupVersionKind(cnpgDatabaseGVK)
			child.SetName("pg-app")
			child.SetNamespace(ns)
			child.Object["spec"] = applicationDatabaseSpec("pg", dbname, owner)
			applyChild := func() {
				t.Helper()
				fresh := child.DeepCopy()
				if err := cl.Create(ctx, fresh); err != nil {
					t.Fatal(err)
				}
				waitFor(t, 2*time.Minute, "CNPG to apply the application database", func() bool {
					if err := cl.Get(ctx, client.ObjectKeyFromObject(fresh), fresh); err != nil {
						return false
					}
					return extensionsVerdict.condition(fresh, 1, nil).Status == metav1.ConditionTrue
				})
			}
			applyChild()

			for _, step := range []struct{ sql, want string }{
				{migration, ""},
				{"SELECT extversion IS NOT NULL FROM pg_extension WHERE extname = 'vector'", "t"},
				{"CREATE TABLE items (id bigserial PRIMARY KEY, embedding vector(3)); INSERT INTO items (embedding) VALUES ('[1,2,3]'), ('[4,5,6]'), ('[1,1,1]')", "INSERT 0 3"},
				{"CREATE INDEX ON items USING hnsw (embedding vector_l2_ops)", "CREATE INDEX"},
				{"SELECT id FROM items ORDER BY embedding <-> '[1,1,2]' LIMIT 1", "3"},
				{"SELECT round((embedding <=> '[2,4,6]')::numeric, 6) FROM items WHERE id = 1", "0.000000"},
				{"CREATE EXTENSION IF NOT EXISTS hstore; SELECT 'a=>1'::hstore -> 'a'", "1"},
			} {
				out, err := asOwner(step.sql)
				if err != nil || !strings.HasSuffix(out, step.want) {
					t.Fatalf("%s = %v %q, want suffix %q", step.sql, err, out, step.want)
				}
			}
			// pg_stat_statements keeps CNPG's own management beside vector: still
			// installed in the application database and readable by the platform's
			// superuser connection.
			superuser := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "pg-1", "-c", "postgres", "--",
				"psql", "-X", "-At", "-d", dbname, "-c", "SELECT string_agg(extname, ',' ORDER BY extname) FROM pg_extension",
				"-c", "SELECT count(*) >= 0 FROM pg_stat_statements")
			if out, err := superuser.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "hstore,pg_stat_statements,plpgsql,vector\nt" {
				t.Fatalf("application database extensions = %v %q, want hstore, pg_stat_statements, plpgsql, vector and a readable pg_stat_statements", err, out)
			}

			// Withdrawing the child keeps the database: retain.
			if err := cl.Delete(ctx, child.DeepCopy()); err != nil {
				t.Fatal(err)
			}
			waitFor(t, time.Minute, "the child to be deleted", func() bool {
				return apierrors.IsNotFound(cl.Get(ctx, client.ObjectKeyFromObject(child), child.DeepCopy()))
			})
			if out, err := asOwner("SELECT count(*), (SELECT count(*) FROM pg_extension WHERE extname = 'vector') FROM items"); err != nil || out != "3|1" {
				t.Fatalf("after deleting the child: %v %q, want the database, vector and its 3 rows kept", err, out)
			}
			if out, err := asOwner("SET enable_seqscan = off; SELECT id FROM items ORDER BY embedding <-> '[1,1,2]' LIMIT 1"); err != nil || !strings.HasSuffix(out, "3") {
				t.Fatalf("after deleting the child: %v %q, want the HNSW nearest neighbour still item 3", err, out)
			}
			// CNPG's refusal reaches the condition: a child naming an owner
			// role that does not exist fails, with CNPG's message.
			broken := child.DeepCopy()
			broken.SetName("pg-broken")
			broken.Object["spec"] = applicationDatabaseSpec("pg", "other_db", "missing_role")
			if err := cl.Create(ctx, broken); err != nil {
				t.Fatal(err)
			}
			waitFor(t, 2*time.Minute, "CNPG to refuse the broken child", func() bool {
				if err := cl.Get(ctx, client.ObjectKeyFromObject(broken), broken); err != nil {
					return false
				}
				condition := extensionsVerdict.condition(broken, 1, nil)
				return condition.Status == metav1.ConditionFalse && condition.Message != ""
			})
			// Re-adopting an existing database with vector installed changes nothing.
			applyChild()
			if out, err := asOwner("SELECT count(*), (SELECT count(*) FROM pg_extension WHERE extname = 'vector') FROM items"); err != nil || out != "3|1" {
				t.Fatalf("after re-adopting: %v %q, want the 3 rows and vector kept", err, out)
			}

		})
	}
}

// startCNPGDatabase runs bex's own Cluster projection for a Free database on
// major in a fresh namespace, minus what only the hosted platform provides (its
// storage class, plan sizing), so the pg_stat_statements management, roles,
// bootstrap and parameters are the real ones. It waits for the instance and
// returns the namespace and a psql runner connected as the application owner
// (SQL goes on stdin, so each statement autocommits and prints its own result
// on every psql major).
func startCNPGDatabase(t *testing.T, cl client.Client, kubeconfig, prefix, major, dbname, owner string, parameters map[string]string) (string, func(sql string) (string, error)) {
	t.Helper()
	ctx := context.Background()
	ns := fmt.Sprintf("%s-%s-%d", prefix, major, os.Getpid())
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}
	if err := cl.Create(ctx, namespace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cl.Delete(ctx, namespace, client.Preconditions{UID: &namespace.UID}) })

	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetName("pg")
	cluster.SetNamespace(ns)
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{})
	spec := cnpgClusterSpec(clusterParams{plan: plan, storageGB: 1, version: major, dbname: dbname, owner: owner, namespace: ns, parameters: parameters})
	delete(spec["storage"].(map[string]any), "storageClass")
	if _, operand := cnpgOperandImage(major); !operand {
		delete(spec, "resources")
	}
	if err := projectUnstructuredSpec(cluster, spec); err != nil {
		t.Fatal(err)
	}
	if err := cl.Create(ctx, cluster); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Minute, "the cluster to be ready", func() bool {
		if err := cl.Get(ctx, client.ObjectKeyFromObject(cluster), cluster); err != nil {
			return false
		}
		ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
		return ready == 1
	})
	var app corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg-app"}, &app); err != nil {
		t.Fatal(err)
	}
	return ns, func(sql string) (string, error) {
		cmd := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "-i", "pg-1", "-c", "postgres", "--",
			"env", "PGPASSWORD="+string(app.Data["password"]), "PGOPTIONS=-c client_min_messages=warning",
			"psql", "-X", "-v", "ON_ERROR_STOP=1", "-At", "-h", "localhost", "-U", owner, "-d", dbname)
		cmd.Stdin = strings.NewReader(sql)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
}

func waitFor(t *testing.T, timeout time.Duration, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
		if done() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// TestMajorUpgradeUpdatesExtensionsOnCNPG is w3/m724's real-CloudNativePG
// major-upgrade proof: on a cluster running bex's patched CNPG operator
// (cnpg-1.30.1-bex.2), an in-place PG 16 -> PG 18 upgrade automatically runs
// ALTER EXTENSION ... UPDATE as superuser across every accessible database
// (updating pg_stat_statements from 1.10 to 1.12 in the application database,
// an extra user-created database, postgres, and template1), consumes
// $PGDATA/update_extensions.sql, replaces the major-upgrade Job's unreachable
// PGDATA instruction, and logs actionable per-extension errors under
// logger="extension-upgrade" when an extension is blocked by a dependent view
// while continuing to update other extensions and keeping the cluster healthy.
func TestMajorUpgradeUpdatesExtensionsOnCNPG(t *testing.T) {
	kubeconfig := os.Getenv("BEX_CNPG_KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("set BEX_CNPG_KUBECONFIG to a cluster running CloudNativePG")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	cl, err := client.New(cfg, client.Options{})
	if err != nil {
		t.Fatal(err)
	}
	verifyCNPGOperandController(t, cl, cfg.Host)

	ctx := context.Background()
	const dbname, owner = "orders_prod", "orders_app"
	ns, asOwner := startCNPGDatabase(t, cl, kubeconfig, "bex-upgrade-ext", "16", dbname, owner, nil)
	databases := []string{dbname, "extra_db", "postgres", "template1"}

	if out, err := asOwner("CREATE TABLE upgrade_probe (id int primary key, note text); INSERT INTO upgrade_probe VALUES (1, 'm724-ok'); CREATE DATABASE extra_db;"); err != nil {
		t.Fatalf("seed PG 16 database: %v %s", err, out)
	}
	for _, db := range databases {
		ver, err := execCNPGSuperuserSQL(kubeconfig, ns, db, "SELECT installed_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_stat_statements'")
		if err != nil || ver != "1.10" {
			t.Fatalf("before upgrade: %s pg_stat_statements = %q (%v), want 1.10", db, ver, err)
		}
	}

	upgradeLogs := runCNPGMajorUpgrade16To18(t, ctx, cl, kubeconfig, ns, dbname, owner)
	verifyPostUpgradeExtensionsOnCNPG(t, kubeconfig, ns, databases, asOwner, upgradeLogs)
	verifyPostUpgradeExtensionFailureOnCNPG(t, ctx, cl, kubeconfig, ns)
}

func execCNPGSuperuserSQL(kubeconfig, ns, db, sql string) (string, error) {
	cmd := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "-i", "pg-1", "-c", "postgres", "--",
		"psql", "-X", "-v", "ON_ERROR_STOP=1", "-At", "-d", db)
	cmd.Stdin = strings.NewReader(sql)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func waitForUpdateExtensionsScriptConsumed(t *testing.T, kubeconfig, ns, what string) {
	t.Helper()
	waitFor(t, 2*time.Minute, what, func() bool {
		cmd := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "pg-1", "-c", "postgres", "--",
			"sh", "-c", "test ! -e /var/lib/postgresql/data/pgdata/update_extensions.sql")
		return cmd.Run() == nil
	})
}

func readCNPGPrimaryLogs(t *testing.T, kubeconfig, ns string) string {
	t.Helper()
	out, err := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "logs", "pg-1", "-c", "postgres").CombinedOutput()
	if err != nil {
		t.Fatalf("read pg-1 logs: %v %s", err, out)
	}
	return string(out)
}

func extensionUpgradeLogMessages(logs, level string) []string {
	var msgs []string
	for line := range strings.SplitSeq(logs, "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) == nil && entry["logger"] == "extension-upgrade" && entry["level"] == level {
			if msg, ok := entry["msg"].(string); ok {
				msgs = append(msgs, msg)
			}
		}
	}
	return msgs
}

func runCNPGMajorUpgrade16To18(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns, dbname, owner string) string {
	t.Helper()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg"}, cluster); err != nil {
		t.Fatal(err)
	}
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{})
	pendingSpec := cnpgClusterSpec(clusterParams{
		plan: plan, storageGB: 1, version: "18", runningVersion: "16", dataVersion: "16",
		dbname: dbname, owner: owner, namespace: ns,
	})
	delete(pendingSpec["storage"].(map[string]any), "storageClass")
	if err := projectUnstructuredSpec(cluster, pendingSpec); err != nil {
		t.Fatal(err)
	}
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}

	var upgradeLogs string
	waitFor(t, 10*time.Minute, "CNPG to complete PG 16 -> 18 major upgrade", func() bool {
		var pods corev1.PodList
		if err := cl.List(ctx, &pods, client.InNamespace(ns)); err == nil {
			for _, p := range pods.Items {
				if strings.Contains(p.Name, "major-upgrade") {
					if out, err := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "logs", p.Name, "-c", "major-upgrade").CombinedOutput(); err == nil && len(out) > 0 {
						upgradeLogs = string(out)
					}
				}
			}
		}
		if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg"}, cluster); err != nil {
			return false
		}
		major, _, _ := unstructured.NestedInt64(cluster.Object, "status", "pgDataImageInfo", "majorVersion")
		ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
		phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase")
		return major == 18 && ready == 1 && phase == "Cluster in healthy state"
	})
	return upgradeLogs
}

func verifyPostUpgradeExtensionsOnCNPG(t *testing.T, kubeconfig, ns string, databases []string, asOwner func(string) (string, error), upgradeLogs string) {
	t.Helper()
	waitForUpdateExtensionsScriptConsumed(t, kubeconfig, ns, "primary instance manager to consume update_extensions.sql")

	if out, err := asOwner("SELECT current_setting('server_version_num'), (SELECT note FROM upgrade_probe WHERE id = 1)"); err != nil || out != "180007|m724-ok" {
		t.Fatalf("after upgrade: version/data = %q (%v), want 180007|m724-ok", out, err)
	}
	for _, db := range databases {
		out, err := execCNPGSuperuserSQL(kubeconfig, ns, db, "SELECT installed_version || '|' || default_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_stat_statements'")
		if err != nil || out != "1.12|1.12" {
			t.Fatalf("after upgrade: %s pg_stat_statements = %q (%v), want 1.12|1.12", db, out, err)
		}
		lagging, err := execCNPGSuperuserSQL(kubeconfig, ns, db, "SELECT count(*) FROM pg_catalog.pg_available_extensions WHERE installed_version IS NOT NULL AND default_version IS NOT NULL AND installed_version <> default_version")
		if err != nil || lagging != "0" {
			t.Fatalf("after upgrade: %s lagging extensions = %q (%v), want 0", db, lagging, err)
		}
	}

	if !strings.Contains(upgradeLogs, "Installed extensions will be updated automatically once the upgraded server starts.") {
		t.Fatalf("major-upgrade logs missing automatic update notice:\n%s", upgradeLogs)
	}
	if strings.Contains(upgradeLogs, "pg_upgrade emitted update_extensions.sql in PGDATA on the primary") {
		t.Fatalf("major-upgrade logs still tell user to run update_extensions.sql in PGDATA:\n%s", upgradeLogs)
	}

	infoLines := extensionUpgradeLogMessages(readCNPGPrimaryLogs(t, kubeconfig, ns), "info")
	for _, db := range databases {
		want := fmt.Sprintf("Updated extension %q in database %q from 1.10 to 1.12", "pg_stat_statements", db)
		if !slices.Contains(infoLines, want) {
			t.Fatalf("primary extension-upgrade info logs missing %q; got %v", want, infoLines)
		}
	}
	t.Logf("PG 16 -> 18 extension-upgrade info lines (%d): %v", len(infoLines), infoLines)
}

func verifyPostUpgradeExtensionFailureOnCNPG(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns string) {
	t.Helper()
	if out, err := execCNPGSuperuserSQL(kubeconfig, ns, "extra_db", `
		DROP EXTENSION pg_stat_statements;
		CREATE EXTENSION pg_stat_statements VERSION '1.10';
		CREATE VIEW public.blocking_ext_view AS SELECT query FROM pg_stat_statements;
		CREATE EXTENSION pg_trgm VERSION '1.5';
	`); err != nil {
		t.Fatalf("seed failure-path extensions in extra_db: %v %s", err, out)
	}
	if out, err := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "pg-1", "-c", "postgres", "--",
		"sh", "-c", ": > /var/lib/postgresql/data/pgdata/update_extensions.sql").CombinedOutput(); err != nil {
		t.Fatalf("create update_extensions.sql trigger: %v %s", err, out)
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg"}, cluster); err != nil {
		t.Fatal(err)
	}
	ann := cluster.GetAnnotations()
	if ann == nil {
		ann = map[string]string{}
	}
	ann["bex.co/m724-reconcile"] = "1"
	cluster.SetAnnotations(ann)
	if err := cl.Update(ctx, cluster); err != nil {
		t.Fatal(err)
	}

	waitForUpdateExtensionsScriptConsumed(t, kubeconfig, ns, "primary instance manager to process failure-path update_extensions.sql")

	if ver, err := execCNPGSuperuserSQL(kubeconfig, ns, "extra_db", "SELECT installed_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_trgm'"); err != nil || ver != "1.6" {
		t.Fatalf("failure path: extra_db pg_trgm = %q (%v), want 1.6 (sibling extension must still update)", ver, err)
	}
	if ver, err := execCNPGSuperuserSQL(kubeconfig, ns, "extra_db", "SELECT installed_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_stat_statements'"); err != nil || ver != "1.10" {
		t.Fatalf("failure path: extra_db pg_stat_statements = %q (%v), want 1.10", ver, err)
	}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg"}, cluster); err != nil {
		t.Fatal(err)
	}
	if ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances"); ready != 1 {
		t.Fatalf("failure path: cluster readyInstances = %d, want 1", ready)
	}

	primaryLogs := readCNPGPrimaryLogs(t, kubeconfig, ns)
	errorLines := extensionUpgradeLogMessages(primaryLogs, "error")
	if len(errorLines) == 0 {
		t.Fatalf("failure path: expected an extension-upgrade error log line; full logs:\n%s", primaryLogs)
	}
	errMsg := errorLines[len(errorLines)-1]
	for _, want := range []string{
		`Could not update extension "pg_stat_statements" in database "extra_db" from 1.10 to 1.12`,
		`blocking_ext_view`,
		`ALTER EXTENSION "pg_stat_statements" UPDATE`,
	} {
		if !strings.Contains(errMsg, want) {
			t.Errorf("failure-path error log %q missing %q", errMsg, want)
		}
	}
	t.Logf("failure-path extension-upgrade error line: %s", errMsg)
}
