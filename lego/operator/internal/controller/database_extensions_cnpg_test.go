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
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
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

// TestAnExistingDatabaseMovesOntoTheOperandOnCNPG is w8/m92's existing-parent
// transition, on the same real CloudNativePG and operands as
// TestApplicationDatabaseExtensionsOnCNPG. A database created on the upstream
// image, as every cluster was before w21/m584 and as ADR092 D4's rollback
// leaves one, holds rows, the vector its CNPG Database child preinstalled
// (w8/m84) behind an HNSW index, hstore, and CloudNativePG's
// pg_stat_statements, and its owner can create none of PostGIS, pg_partman
// and pg_duckdb. The operator's projection then moves it onto the bex operand
// as production did: the image first, with the connection preload held while
// the instance still runs the upstream image (holdConnectionPreload, w21/125),
// so CloudNativePG rolls it with one restart; then the preload by reload with no
// second restart; and the child released (w21/m586). Afterwards every row,
// installed extension version and index answer is unchanged, and the owner
// runs m92's original PostGIS migration and a GiST-indexed geography table,
// then m104's original pg_partman migration and partitions pg_partman makes
// and maintains, then m109's original pg_duckdb command and analytics DuckDB
// executes, then m110's pg_ivm views and m111's pg_similarity distances and
// operators, in the same database.
//
// The database is C, as every database made on the upstream image was: bex
// named no locale before w8-routine/m983, and by then every major ran on its
// operand. It keeps C through the move. An en_US.UTF8 database is ordered by
// glibc, 2.36 on the operands' bookworm and 2.31 on the bullseye upstream
// images 13-18, so moving one between them changes its collation version
// (PostgreSQL then warns on every connection): ADR092 § Base distribution's
// reindex step, not this projection.
func TestAnExistingDatabaseMovesOntoTheOperandOnCNPG(t *testing.T) {
	cl, kubeconfig, operands := operandQualificationCluster(t)
	migration, err := os.ReadFile("testdata/postgis-migration.sql")
	if err != nil {
		t.Fatal(err)
	}
	partman, err := os.ReadFile("testdata/partman-migration.sql")
	if err != nil {
		t.Fatal(err)
	}
	analytics, err := os.ReadFile("testdata/duckdb-analytics.sql")
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := os.ReadFile("testdata/ivm-maintenance.sql")
	if err != nil {
		t.Fatal(err)
	}
	similarity, err := os.ReadFile("testdata/similarity-levenshtein.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, major := range slices.Sorted(maps.Keys(operands)) {
		t.Run("PG"+major, func(t *testing.T) {
			db := operandMove{t: t, ctx: context.Background(), cl: cl, kubeconfig: kubeconfig, major: major,
				dbname: "shop_prod", owner: "shop_app", operands: operands}
			withBexOperands(t, map[string]string{})
			beforeRendersLocale(func() {
				db.ns, db.asOwner = startCNPGDatabase(t, cl, kubeconfig, "bex-transition-it", major, db.dbname, db.owner, nil)
			})
			child, before := db.preFix()
			withBexOperands(t, operands)
			db.move(child, before.startedAt)
			db.verifyKept(before)
			db.verifyKeptC()
			db.verifyPostGIS(string(migration))
			db.verifyPartman(string(partman))
			db.verifyDuckdb(string(analytics))
			db.verifyIvm(string(maintenance))
			db.verifySimilarity(string(similarity))
		})
	}
}

// operandMove drives one database through TestAnExistingDatabaseMovesOntoTheOperandOnCNPG.
type operandMove struct {
	t                     *testing.T
	ctx                   context.Context
	cl                    client.Client
	kubeconfig, ns, major string
	dbname, owner         string
	operands              map[string]string
	asOwner               func(sql string) (string, error)
}

// operandMoveSnapshot is what the database held on the upstream image.
type operandMoveSnapshot struct{ rows, extensions, startedAt string }

const (
	operandMoveRows      = "SELECT count(*), md5(string_agg(note, ',' ORDER BY id)) FROM orders"
	operandMoveNearest   = "SET enable_seqscan = off; SELECT id FROM items ORDER BY embedding <-> '[1,1,2]' LIMIT 1"
	operandMoveInstalled = "SELECT string_agg(extname || ' ' || extversion, ',' ORDER BY extname) FROM pg_extension"
	operandMoveStartedAt = "SELECT pg_postmaster_start_time()"
	operandMovePreload   = "SHOW local_preload_libraries"
	operandMoveSuperuser = "SELECT rolsuper FROM pg_roles WHERE rolname = current_user"
	// statementTextsRead fetches every statement text pg_stat_statements
	// holds, as deploy/pg-operand/check.sh's statement_texts_read does.
	statementTextsRead = "SELECT count(*) > 0 AND bool_and(octet_length(query) >= 0) FROM pg_stat_statements WHERE query IS NOT NULL"
)

func (m *operandMove) run(sql string) string {
	m.t.Helper()
	return mustOwner(m.t, m.asOwner, sql)
}

func (m *operandMove) superuser(sql string) string {
	m.t.Helper()
	out, err := execCNPGSuperuserSQL(m.kubeconfig, m.ns, m.dbname, sql)
	if err != nil {
		m.t.Fatalf("%s: %v %q", sql, err, out)
	}
	return out
}

// preFix makes the database a pre-fix one: vector installed by the CNPG
// Database child (w8/m84), rows, an HNSW index and hstore, and none of
// PostGIS, pg_partman, pg_duckdb, pg_ivm and pg_similarity in the image.
func (m *operandMove) preFix() (*unstructured.Unstructured, operandMoveSnapshot) {
	t := m.t
	child := &unstructured.Unstructured{}
	child.SetGroupVersionKind(cnpgDatabaseGVK)
	child.SetName("pg-app")
	child.SetNamespace(m.ns)
	child.Object["spec"] = applicationDatabaseSpec("pg", m.dbname, m.owner)
	if err := m.cl.Create(m.ctx, child); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Minute, "CNPG to apply the application database", func() bool {
		return m.cl.Get(m.ctx, client.ObjectKeyFromObject(child), child) == nil &&
			extensionsVerdict.condition(child, 1, nil).Status == metav1.ConditionTrue
	})
	m.run("CREATE TABLE orders (id int PRIMARY KEY, note text);" +
		" INSERT INTO orders SELECT g, md5(g::text) FROM generate_series(1, 1000) g;" +
		" CREATE TABLE items (id int PRIMARY KEY, embedding vector(3));" +
		" INSERT INTO items VALUES (1, '[1,2,3]'), (2, '[4,5,6]'), (3, '[1,1,1]');" +
		" CREATE INDEX ON items USING hnsw (embedding vector_l2_ops);" +
		" CREATE EXTENSION hstore; CREATE TABLE attrs (id int PRIMARY KEY, a hstore); INSERT INTO attrs VALUES (1, 'color=>red')")
	for _, name := range []string{"postgis", "pg_partman", "pg_duckdb", "pg_ivm", "pg_similarity"} {
		if out, err := m.asOwner("CREATE EXTENSION " + name); !missingFromImage(name, out, err) {
			t.Fatalf("on the upstream image the owner's CREATE EXTENSION %s = %v %q, want it missing from the image", name, err, out)
		}
	}
	before := operandMoveSnapshot{rows: m.run(operandMoveRows), extensions: m.superuser(operandMoveInstalled), startedAt: m.run(operandMoveStartedAt)}
	if !strings.Contains(before.extensions, "vector ") || !strings.Contains(before.extensions, "pg_stat_statements ") {
		t.Fatalf("before the move the database has %q, want vector and pg_stat_statements", before.extensions)
	}
	if out := m.run(operandMoveNearest); !strings.HasSuffix(out, "3") {
		t.Fatalf("before the move the HNSW nearest neighbour = %q, want 3", out)
	}
	return child, before
}

// beforeRendersLocale runs start as the operator before w8-routine/m983, which
// named no locale (nor data checksums, w6/294), so CloudNativePG's webhook
// admits the cluster with C.
func beforeRendersLocale(start func()) {
	saved := renderInitdb
	renderInitdb = nil
	defer func() { renderInitdb = saved }()
	start()
}

// verifyKeptC: the moved database is still C, and its Cluster still records
// the C it was admitted with, though the operator now gives a new cluster
// en_US.UTF8 (keepInitdb).
func (m *operandMove) verifyKeptC() {
	t := m.t
	if out := m.run("SELECT datcollate || '/' || datctype FROM pg_database WHERE datname = current_database()"); out != "C/C" {
		t.Fatalf("after the move the database's collation/ctype = %q, want C/C", out)
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := m.cl.Get(m.ctx, client.ObjectKey{Namespace: m.ns, Name: "pg"}, cluster); err != nil {
		t.Fatal(err)
	}
	collate, _, _ := unstructured.NestedString(cluster.Object, "spec", "bootstrap", "initdb", "localeCollate")
	ctype, _, _ := unstructured.NestedString(cluster.Object, "spec", "bootstrap", "initdb", "localeCType")
	if collate != "C" || ctype != "C" {
		t.Fatalf("after the move the Cluster's bootstrap.initdb localeCollate/localeCType = %q/%q, want C/C", collate, ctype)
	}
}

// project writes what reconcileCluster writes on one pass over an existing
// Cluster, and returns the Cluster it wrote and whether the connection
// preload was held.
func (m *operandMove) project() (*unstructured.Unstructured, bool) {
	t := m.t
	t.Helper()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := m.cl.Get(m.ctx, client.ObjectKey{Namespace: m.ns, Name: "pg"}, cluster); err != nil {
		t.Fatal(err)
	}
	plan, _ := resolvePlan(appv1alpha1.DatabaseSpec{})
	spec := cnpgClusterSpec(clusterParams{name: cluster.GetName(), plan: plan, storageGB: 1, version: m.major, dbname: m.dbname, owner: m.owner, namespace: m.ns})
	delete(spec["storage"].(map[string]any), "storageClass")
	keepInitdb(cluster, spec)
	held, err := (&DatabaseReconciler{Client: m.cl}).holdConnectionPreload(m.ctx, cluster, spec)
	if err != nil {
		t.Fatal(err)
	}
	if err := projectUnstructuredSpec(cluster, spec); err != nil {
		t.Fatal(err)
	}
	if err := m.cl.Update(m.ctx, cluster); err != nil {
		t.Fatal(err)
	}
	return cluster, held
}

// move is the operator's move onto the adopted operand: the image with the
// connection preload held while pg-1 runs the upstream image (w21/125), one
// restart, then the preload by reload with none, then the child released
// (w21/m586).
func (m *operandMove) move(child *unstructured.Unstructured, upstreamStart string) {
	t := m.t
	if _, held := m.project(); !held {
		t.Fatal("the first pass onto the operand did not hold the connection preload while pg-1 runs the upstream image")
	}
	waitFor(t, 10*time.Minute, "CloudNativePG to roll pg-1 onto the operand", func() bool {
		var pod corev1.Pod
		if m.cl.Get(m.ctx, client.ObjectKey{Namespace: m.ns, Name: "pg-1"}, &pod) != nil || !podReady(&pod) {
			return false
		}
		c := postgresContainer(&pod)
		return c != nil && c.Image == m.operands[m.major]
	})
	waitFor(t, 2*time.Minute, "the owner to connect to the rolled instance", func() bool {
		out, err := m.asOwner(operandMoveStartedAt)
		return err == nil && out != upstreamStart
	})
	rolledStart := m.run(operandMoveStartedAt)
	if out := m.run(operandMovePreload); out != "" {
		t.Fatalf("before the second pass local_preload_libraries = %q, want it held", out)
	}
	// The image now carries PostGIS; without pgextwlist the owner still cannot
	// create it, so the allowlist is what lets the owner do so.
	if out, err := m.asOwner("CREATE EXTENSION postgis"); err == nil || !strings.Contains(out, `permission denied to create extension "postgis"`) {
		t.Fatalf("on the operand with the preload held the owner's CREATE EXTENSION postgis = %v %q, want permission denied", err, out)
	}
	live, held := m.project()
	if held {
		t.Fatal("the pass after the roll still held the connection preload")
	}
	waitFor(t, 2*time.Minute, "the reload to apply the connection preload", func() bool {
		out, err := m.asOwner(operandMovePreload)
		return err == nil && out == "pgextwlist"
	})
	if out := m.run(operandMoveStartedAt); out != rolledStart {
		t.Fatalf("the preload restarted the server: started %s after the roll, now %s", rolledStart, out)
	}
	if !allowlistAdmits(live, "vector") {
		t.Fatal("the operand's allowlist does not admit vector, so the operator would keep the child")
	}
	if err := m.cl.Delete(m.ctx, child); err != nil {
		t.Fatal(err)
	}
	waitFor(t, time.Minute, "the child to be deleted", func() bool {
		return apierrors.IsNotFound(m.cl.Get(m.ctx, client.ObjectKeyFromObject(child), child.DeepCopy()))
	})
}

// verifyKept: the rows, every installed extension and version, and the
// index answers are those of the upstream image.
func (m *operandMove) verifyKept(before operandMoveSnapshot) {
	t := m.t
	if out := m.run(operandMoveRows); out != before.rows {
		t.Fatalf("after the move orders = %q, want %q", out, before.rows)
	}
	if out := m.superuser(operandMoveInstalled); out != before.extensions {
		t.Fatalf("after the move the installed extensions are %q, want %q", out, before.extensions)
	}
	for _, step := range []struct{ sql, want string }{
		{operandMoveNearest, "3"},
		{"SELECT a -> 'color' FROM attrs", "red"},
		{"CREATE EXTENSION IF NOT EXISTS vector; SELECT count(*) FROM items", "3"},
		{"SELECT count(*) > 0 FROM pg_stat_statements", "t"},
		{operandMoveSuperuser, "f"},
	} {
		if out := m.run(step.sql); !strings.HasSuffix(out, step.want) {
			t.Fatalf("after the move %s = %q, want suffix %q", step.sql, out, step.want)
		}
	}
}

// verifyPostGIS: the PostGIS the upstream image could not supply, in the same
// database: m92's original migration, unchanged, then a committed geography
// table behind a GiST index, with the owner still no superuser.
func (m *operandMove) verifyPostGIS(migration string) {
	t := m.t
	if out := m.run(migration); !strings.Contains(out, `"distance_m": 111319.491`) || !strings.Contains(out, `"wkt": "POINT(0 0)"`) {
		t.Fatalf("after the move the original PostGIS migration = %q", out)
	}
	for _, step := range []struct{ sql, want string }{
		{"CREATE EXTENSION postgis; CREATE TABLE places (id int PRIMARY KEY, at geography(Point, 4326));" +
			" INSERT INTO places VALUES (1, 'SRID=4326;POINT(0 0)'), (2, 'SRID=4326;POINT(1 0)'), (3, 'SRID=4326;POINT(5 5)');" +
			" CREATE INDEX places_at ON places USING gist (at);" +
			" SELECT round(ST_Distance(a.at, b.at)::numeric, 3) FROM places a, places b WHERE a.id = 1 AND b.id = 2", "111319.491"},
		{"SET enable_seqscan = off; SELECT string_agg(id::text, ',' ORDER BY id) FROM places WHERE ST_DWithin(at, 'SRID=4326;POINT(0 0)'::geography, 200000)", "1,2"},
		{"SET enable_seqscan = off; EXPLAIN (COSTS OFF) SELECT id FROM places WHERE ST_DWithin(at, 'SRID=4326;POINT(0 0)'::geography, 200000)", "places_at"},
	} {
		if out := m.run(step.sql); !strings.Contains(out, step.want) {
			t.Fatalf("after the move %s = %q, want %q", step.sql, out, step.want)
		}
	}
	if out := m.run(operandMoveSuperuser); out != "f" {
		t.Fatalf("after the owner created PostGIS rolsuper = %q, want f", out)
	}
}

// verifyPartman: the pg_partman the upstream image could not supply (w8/m104),
// in the same database, as Render runs it from 14 on, with no background
// worker: m104's original migration, unchanged, installs it into the owner's
// own schema and rolls back; then a committed install generates id- and
// time-range children, routes rows to them, keeps the owner's retention
// setting, and makes the next child when the owner runs maintenance.
func (m *operandMove) verifyPartman(migration string) {
	t := m.t
	if m.major == "13" {
		if out, err := m.asOwner("CREATE EXTENSION pg_partman"); !missingFromImage("pg_partman", out, err) {
			t.Fatalf("on 13 the owner's CREATE EXTENSION pg_partman = %v %q, want it missing from the operand, as Render offers it from 14", err, out)
		}
		return
	}
	const schema = "qa428_3ce8f8_partman" // the migration's own schema
	version := m.run("SELECT default_version FROM pg_available_extensions WHERE name = 'pg_partman'")
	if out := m.run(migration); !strings.Contains(out, fmt.Sprintf(`{"schema": %q, "extension": %q}`, schema, version)) {
		t.Fatalf("after the move the original pg_partman migration = %q, want pg_partman %s in %s", out, version, schema)
	}
	if out := m.run("SELECT (SELECT count(*) FROM pg_extension WHERE extname = 'pg_partman') + (SELECT count(*) FROM pg_namespace WHERE nspname = '" + schema + "')"); out != "0" {
		t.Fatalf("after the original migration rolled back %q of its extension and schema are left, want none", out)
	}
	for _, step := range []struct{ sql, want string }{
		{"CREATE SCHEMA partman; CREATE EXTENSION pg_partman SCHEMA partman;" +
			" SELECT extversion || ' ' || extnamespace::regnamespace FROM pg_extension WHERE extname = 'pg_partman'", version + " partman"},
		{"CREATE SCHEMA app_data; CREATE TABLE app_data.events (id bigint NOT NULL, label text NOT NULL) PARTITION BY RANGE (id);" +
			" SELECT partman.create_parent(p_parent_table := 'app_data.events', p_control := 'id', p_interval := '10'," +
			" p_premake := 2, p_start_partition := '0', p_jobmon := false);" +
			" INSERT INTO app_data.events VALUES (1, 'Crème brûlée'), (12, '李'), (19, 'two words');" +
			" SELECT string_agg(id || ':' || label || ':' || tableoid::regclass, ',' ORDER BY id) FROM app_data.events",
			"1:Crème brûlée:app_data.events_p0,12:李:app_data.events_p10,19:two words:app_data.events_p10"},
		// Maintenance the owner runs makes the child the next row needs.
		{"CALL partman.run_maintenance_proc(); INSERT INTO app_data.events VALUES (25, 'manual maintenance');" +
			" SELECT tableoid::regclass FROM app_data.events WHERE id = 25", "app_data.events_p20"},
		{"CREATE TABLE app_data.ticks (at timestamptz NOT NULL, v int) PARTITION BY RANGE (at);" +
			" SELECT partman.create_parent(p_parent_table := 'app_data.ticks', p_control := 'at', p_interval := '1 day', p_premake := 3, p_jobmon := false);" +
			" UPDATE partman.part_config SET retention = '30 days' WHERE parent_table = 'app_data.ticks';" +
			" SELECT partman.run_maintenance('app_data.ticks', false, false); INSERT INTO app_data.ticks VALUES (now(), 1);" +
			" SELECT tableoid::regclass::text <> 'app_data.ticks_default' AND (SELECT retention FROM partman.part_config WHERE parent_table = 'app_data.ticks') = '30 days'" +
			" FROM app_data.ticks", "t"},
		{operandMoveSuperuser, "f"},
	} {
		if out := m.run(step.sql); !strings.HasSuffix(out, step.want) {
			t.Fatalf("after the move %s = %q, want suffix %q", step.sql, out, step.want)
		}
	}
	// No background worker: none is preloaded, none runs, and the owner cannot
	// load one.
	if out := m.superuser("SELECT current_setting('shared_preload_libraries') LIKE '%partman%' OR EXISTS (SELECT FROM pg_stat_activity WHERE backend_type LIKE 'pg_partman%')"); out != "f" {
		t.Fatalf("pg_partman's background worker is preloaded or running (%q), and Render runs it without", out)
	}
	if out, err := m.asOwner("LOAD 'pg_partman_bgw'"); err == nil || !strings.Contains(out, `access to library "pg_partman_bgw" is not allowed`) {
		t.Fatalf("the owner's LOAD 'pg_partman_bgw' = %v %q, want it refused", err, out)
	}
}

// verifyDuckdb: the pg_duckdb the upstream image could not supply (w8/m109),
// in the same database, as Render offers it from 16. m109's original command,
// CREATE EXTENSION IF NOT EXISTS pg_duckdb, then own-table analytics with
// Unicode and signed amounts that roll back, twice, so the second run's
// command finds it installed. DuckDB, not PostgreSQL, computes the grouped
// totals, by its own plan's row counts. DuckDB reaches no file and no network,
// installs nothing, and starts with the plan's bounds, whose settings the
// owner cannot change. (The owner's own session can still raise DuckDB's
// limits through duckdb.raw_query, which upstream grants to PUBLIC, as it can
// raise work_mem.) After each run the owner reads every statement text
// pg_stat_statements holds, as Top Queries does, under the cluster's
// track = top; the image gate (deploy/pg-operand/check.sh) reads them under
// track = all, which records the scan itself. pg_duckdb before v1.2.3
// recorded its scan with freed text (duckdb/pg_duckdb#1150, fixed by #1153),
// and every read then failed with invalid byte sequence for encoding "UTF8"
// (w8/m109 t001).
func (m *operandMove) verifyDuckdb(analytics string) {
	t := m.t
	if !carriesPgDuckdb(m.major) {
		if out, err := m.asOwner("CREATE EXTENSION pg_duckdb"); !missingFromImage("pg_duckdb", out, err) {
			t.Fatalf("on %s the owner's CREATE EXTENSION pg_duckdb = %v %q, want it missing from the operand, as Render offers it from 16", m.major, err, out)
		}
		return
	}
	// Single-transaction search_path preservation (w3/m808): both a custom
	// session search_path and the default search_path must survive
	// CREATE EXTENSION pg_duckdb inside one transaction and after COMMIT.
	tableSchema := func(name string) string {
		return m.run("SELECT n.nspname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE c.relname = '" + name + "'")
	}
	out := m.run("CREATE SCHEMA duckdb_custom; SET search_path = duckdb_custom, public;" +
		" BEGIN; CREATE EXTENSION pg_duckdb; SHOW search_path; CREATE TABLE duckdb_tx_custom (x int); COMMIT; SHOW search_path;")
	if strings.Count(out, "duckdb_custom, public") < 2 {
		t.Fatalf("custom search_path across CREATE EXTENSION pg_duckdb = %q, want duckdb_custom, public inside and after COMMIT", out)
	}
	if got := tableSchema("duckdb_tx_custom"); got != "duckdb_custom" {
		t.Fatalf("duckdb_tx_custom schema = %q, want duckdb_custom", got)
	}
	// Since pg_duckdb 1.2.0 the control file names no schema
	// (duckdb/pg_duckdb#1023), so the extension installs into the first schema
	// of the caller's search_path and its operator class goes with it.
	if got := m.run("SELECT extnamespace::regnamespace || ' ' || (SELECT n.nspname FROM pg_opclass o JOIN pg_namespace n ON n.oid = o.opcnamespace" +
		" WHERE o.opcname = 'duckdb_unresolved_type_hash_ops') FROM pg_extension WHERE extname = 'pg_duckdb'"); got != "duckdb_custom duckdb_custom" {
		t.Fatalf("pg_duckdb and duckdb_unresolved_type_hash_ops schemas = %q, want both duckdb_custom", got)
	}
	m.run("DROP EXTENSION pg_duckdb; DROP SCHEMA duckdb_custom CASCADE;")
	out = m.run("BEGIN; CREATE EXTENSION pg_duckdb; SHOW search_path; CREATE TABLE duckdb_tx_default (x int); COMMIT;")
	if !strings.Contains(out, `"$user", public`) {
		t.Fatalf("default search_path inside single-transaction CREATE EXTENSION pg_duckdb = %q, want '\"$user\", public'", out)
	}
	if got := tableSchema("duckdb_tx_default"); got != "public" {
		t.Fatalf("duckdb_tx_default schema = %q, want public", got)
	}
	m.run("BEGIN; CREATE EXTENSION IF NOT EXISTS pg_duckdb; CREATE TABLE duckdb_tx_exists (x int); COMMIT;")
	if got := tableSchema("duckdb_tx_exists"); got != "public" {
		t.Fatalf("duckdb_tx_exists schema = %q, want public", got)
	}
	m.run("DROP TABLE duckdb_tx_default, duckdb_tx_exists;")
	const totals = "café:李|2|1500\nnorth|2|1975\nwest|1|0"
	for run := 1; run <= 2; run++ {
		out := m.run(analytics)
		if !strings.Contains(out, totals) {
			t.Fatalf("run %d of the original pg_duckdb analytics = %q, want the totals %q", run, out, totals)
		}
		if !strings.Contains(out, "Custom Scan (DuckDBScan)") || duckdbOperatorRows(out, "Hash Group By") != "3" || duckdbOperatorRows(out, "Table Scan") != "5" {
			t.Fatalf("run %d: DuckDB did not group the 5 rows into 3 itself: %q", run, out)
		}
		if out, err := m.asOwner(statementTextsRead); err != nil || out != "t" {
			t.Fatalf("after run %d of the original pg_duckdb analytics the owner's read of every pg_stat_statements text = %v %q, want t", run, err, out)
		}
	}
	for _, step := range []struct{ sql, want string }{
		{"SELECT count(*) FROM pg_namespace WHERE nspname = 'm109_sales'", "0"},
		{"SELECT e.extversion = a.default_version FROM pg_extension e JOIN pg_available_extensions a ON a.name = e.extname WHERE e.extname = 'pg_duckdb'", "t"},
		{operandMoveSuperuser, "f"},
	} {
		if out := m.run(step.sql); out != step.want {
			t.Fatalf("after the original pg_duckdb analytics %s = %q, want %q", step.sql, out, step.want)
		}
	}
	settings := "SELECT current_setting('duckdb.postgres_role') || ' ' || current_setting('duckdb.max_memory') || ' ' ||" +
		" current_setting('duckdb.threads') || ' ' || current_setting('duckdb.enable_external_access')"
	if out := m.superuser(settings); out != m.owner+" 32MB 1 off" {
		t.Fatalf("DuckDB's settings on Free = %q, want the owner's role, 32MB, one thread and no external access", out)
	}
	for _, refused := range []struct{ sql, want string }{
		{"SET duckdb.force_execution = true; SELECT count(*) FROM read_csv('/etc/passwd')", "LocalFileSystem has been disabled"},
		{"SELECT count(*) FROM read_parquet('https://example.com/data.parquet')", "disabled by configuration"},
		{"SELECT duckdb.install_extension('httpfs')", "permission denied"},
		{"SET duckdb.enable_external_access = true", "permission denied"},
		{"SET duckdb.max_memory = '4096'", "permission denied"},
	} {
		if out, err := m.asOwner(refused.sql); err == nil || !strings.Contains(out, refused.want) {
			t.Errorf("the owner's %s = %v %q, want %q", refused.sql, err, out, refused.want)
		}
	}
}

// verifyIvm runs the finding's original command and its IMMV consumer
// (testdata/ivm-maintenance.sql, w8/m110) twice in the moved database: the
// IMMV must answer every snapshot ivmSnapshots computes on its own, through
// insert, update and delete, with no refresh, and the rollback must leave
// nothing. Then an IMMV the owner commits is maintained from a session that
// never ran CREATE EXTENSION, which is what the preload is for, and refuses
// direct writes.
func (m *operandMove) verifyIvm(maintenance string) {
	t := m.t
	want := ivmSnapshots()
	for run := 1; run <= 2; run++ {
		if got := jsonLinesIn[ivmSnapshot](t, m.run(maintenance)); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d of the original pg_ivm command and IMMV = %v, want %v", run, got, want)
		}
	}
	for _, step := range []struct{ sql, want string }{
		{"SELECT count(*) FROM pg_namespace WHERE nspname = 'qa447_ivm'", "0"},
		{"SELECT count(*) FROM pgivm.pg_ivm_immv", "0"},
		{"SELECT e.extversion = a.default_version FROM pg_extension e JOIN pg_available_extensions a ON a.name = e.extname WHERE e.extname = 'pg_ivm'", "t"},
		{operandMoveSuperuser, "f"},
		{"CREATE TABLE ivm_orders (id int PRIMARY KEY, region text NOT NULL, cents int NOT NULL);" +
			" INSERT INTO ivm_orders VALUES (1, 'café:李', 1999), (2, 'west', -1);" +
			" SELECT pgivm.create_immv('ivm_totals', 'SELECT region, count(*) AS cnt, sum(cents) AS total FROM ivm_orders GROUP BY region')", "2"},
		{"INSERT INTO ivm_orders VALUES (3, 'west', 5); DELETE FROM ivm_orders WHERE id = 1;" +
			" SELECT string_agg(region || '|' || cnt || '|' || total, ',') FROM ivm_totals", "west|2|4"},
	} {
		if out := m.run(step.sql); !strings.HasSuffix(out, step.want) {
			t.Fatalf("after the original pg_ivm command %s = %q, want %q", step.sql, out, step.want)
		}
	}
	if out := m.superuser("SHOW shared_preload_libraries"); !slices.Contains(strings.Split(out, ","), "pg_ivm") {
		t.Fatalf("shared_preload_libraries = %q, want pg_ivm among them", out)
	}
	if out, err := m.asOwner("INSERT INTO ivm_totals VALUES ('x', 1, 1)"); err == nil || !strings.Contains(out, "cannot change materialized view") {
		t.Fatalf("the owner's direct write into an IMMV = %v %q, want it refused", err, out)
	}
}

// ivmSnapshot is one jsonb snapshot testdata/ivm-maintenance.sql prints.
type ivmSnapshot struct {
	Phase string  `json:"phase"`
	Rows  [][]any `json:"rows"`
}

// ivmSnapshots computes, without PostgreSQL, what the finding's IMMV holds
// after each step: region, row count and sum of cents, ordered by bytes.
func ivmSnapshots() []ivmSnapshot {
	type row struct {
		region string
		cents  int
	}
	rows := map[int]row{1: {"north", 1250}, 2: {"north", 725}, 3: {"café:李", 1999}, 4: {"café:李", -499}, 5: {"west", 0}}
	phases := []string{"initial", "insert", "update", "delete"}
	out := make([]ivmSnapshot, 0, len(phases))
	for _, phase := range phases {
		switch phase {
		case "insert":
			rows[6] = row{"north", 300}
		case "update":
			rows[2] = row{"south", -125}
		case "delete":
			delete(rows, 4)
		}
		count, total := map[string]int{}, map[string]int{}
		for _, r := range rows {
			count[r.region]++
			total[r.region] += r.cents
		}
		snapshot := ivmSnapshot{Phase: phase}
		for _, region := range slices.Sorted(maps.Keys(count)) {
			snapshot.Rows = append(snapshot.Rows, []any{region, float64(count[region]), float64(total[region])})
		}
		out = append(out, snapshot)
	}
	return out
}

// jsonLinesIn reads the jsonb lines a testdata script prints out of psql's
// output, skipping its command tags.
func jsonLinesIn[T any](t *testing.T, out string) []T {
	t.Helper()
	var rows []T
	for line := range strings.SplitSeq(out, "\n") {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var row T
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		rows = append(rows, row)
	}
	return rows
}

// verifySimilarity: the pg_similarity the upstream image could not supply
// (w8/m111, w3/m806), in the same database, on 13-18, the majors whose operand
// carries it (ADR092 D1; 19 stays without it until PGDG ships a PG19 package
// and eulerto/pg_similarity#47 is fixed). The finding's original command and
// Levenshtein cases (testdata/similarity-levenshtein.sql) run twice and roll
// back, and each run must print exactly what similarityCases computes on its
// own: raw and normalized distances, and the ~== operator at its default
// threshold and a lowered one. Then sessions that never ran CREATE EXTENSION
// call lev() and query a committed table through the extension's GIN operator
// class. The owner's plain DROP EXTENSION is refused while that index needs
// it, and CASCADE drops the index and keeps the rows; the owner then creates
// it again. Nothing preloads it.
func (m *operandMove) verifySimilarity(cases string) {
	t := m.t
	if m.major == "19" {
		if out, err := m.asOwner("CREATE EXTENSION pg_similarity"); !missingFromImage("pg_similarity", out, err) {
			t.Fatalf("on %s the owner's CREATE EXTENSION pg_similarity = %v %q, want it missing from the operand, which carries it on 13-18", m.major, err, out)
		}
		return
	}
	want := similarityCases()
	for run := 1; run <= 2; run++ {
		if got := jsonLinesIn[similarityCase](t, m.run(cases)); !reflect.DeepEqual(got, want) {
			t.Fatalf("run %d of the original pg_similarity command and cases = %v, want %v", run, got, want)
		}
	}
	euler := strconv.FormatFloat(similarityLev("Euler", "Euller", true), 'g', -1, 64)
	for _, step := range []struct{ sql, want string }{
		{"SELECT count(*) FROM pg_namespace WHERE nspname = 'qa450_similarity'", "0"},
		{"SELECT (e.extversion = a.default_version) || ' ' || e.extnamespace::regnamespace FROM pg_extension e" +
			" JOIN pg_available_extensions a ON a.name = e.extname WHERE e.extname = 'pg_similarity'", "true public"},
		{operandMoveSuperuser, "f"},
		{"SELECT lev('Euler', 'Euller') || ' ' || ('Euler' ~== 'Euller')", euler + " true"},
		{"CREATE TABLE similar_words (w text NOT NULL);" +
			" INSERT INTO similar_words SELECT 'word ' || g FROM generate_series(1, 2000) g;" +
			" INSERT INTO similar_words VALUES ('kitten sat'), ('kitten sitting');" +
			" CREATE INDEX similar_words_gin ON similar_words USING gin (w gin_similarity_ops); ANALYZE similar_words;" +
			" SELECT count(*) FROM similar_words", "2002"},
		{"SET enable_seqscan = off; SELECT string_agg(w, ',' ORDER BY w) FROM similar_words WHERE w ~?? 'kitten sitting'", "kitten sitting"},
	} {
		if out := m.run(step.sql); !strings.HasSuffix(out, step.want) {
			t.Fatalf("after the original pg_similarity command %s = %q, want suffix %q", step.sql, out, step.want)
		}
	}
	if out := m.run("SET enable_seqscan = off; EXPLAIN (COSTS OFF) SELECT w FROM similar_words WHERE w ~?? 'kitten sitting'"); !strings.Contains(out, "Index Scan on similar_words_gin") {
		t.Fatalf("the jaccard query's plan = %q, want the GIN index", out)
	}
	if out := m.superuser("SHOW shared_preload_libraries"); slices.Contains(strings.Split(out, ","), "pg_similarity") {
		t.Fatalf("shared_preload_libraries = %q, want no pg_similarity: its functions load it", out)
	}
	if out, err := m.asOwner("DROP EXTENSION pg_similarity"); err == nil || !strings.Contains(out, "other objects depend on it") {
		t.Fatalf("the owner's DROP EXTENSION pg_similarity with its GIN index = %v %q, want it refused", err, out)
	}
	for _, step := range []struct{ sql, want string }{
		{"DROP EXTENSION pg_similarity CASCADE; SELECT count(*) || ' ' || (SELECT count(*) FROM pg_class WHERE relname = 'similar_words_gin')" +
			" || ' ' || (SELECT count(*) FROM pg_extension WHERE extname = 'pg_similarity') FROM similar_words", "2002 0 0"},
		{"CREATE EXTENSION pg_similarity; SELECT 'kitten' ~== 'sitting'", "f"},
		{operandMoveSuperuser, "f"},
	} {
		if out := m.run(step.sql); !strings.HasSuffix(out, step.want) {
			t.Fatalf("%s = %q, want suffix %q", step.sql, out, step.want)
		}
	}
}

// similarityCase is one jsonb line testdata/similarity-levenshtein.sql prints.
type similarityCase struct {
	Case string  `json:"case"`
	Rows [][]any `json:"rows"`
}

// similarityPairs are the SQL file's pairs, by id: the finding's three ASCII
// pairs, identical Unicode and the empty pair, then an accented pair that
// differs.
var similarityPairs = [][2]string{{"kitten", "sitting"}, {"book", "back"}, {"Euler", "Euller"}, {"café:李", "café:李"}, {"", ""}, {"café", "cafe"}}

// similarityLev computes, without PostgreSQL, what pg_similarity's lev()
// answers: the edit distance over bytes, since it measures strlen and not
// characters, or 1 minus that distance over the longer length when
// normalized; and 1 for two empty strings in either mode, upstream's
// convention (levenshtein.c: "if one string has zero length then return
// one").
func similarityLev(a, b string, normalized bool) float64 {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			substitute := prev[j-1]
			if a[i-1] != b[j-1] {
				substitute++
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, substitute)
		}
		prev = cur
	}
	longest, distance := float64(max(len(a), len(b))), float64(prev[len(b)])
	switch {
	case longest == 0:
		return 1
	case normalized:
		return 1 - distance/longest
	default:
		return distance
	}
}

// similarityCases is what the SQL file prints for every pair: lev() raw, then
// normalized, then a ~== b, which compares the normalized value with
// pg_similarity.levenshtein_threshold, at its default 0.7 and at 0.5.
func similarityCases() []similarityCase {
	cases := []similarityCase{{Case: "raw"}, {Case: "normalized"}, {Case: "threshold 0.7"}, {Case: "threshold 0.5"}}
	for i, pair := range similarityPairs {
		id, normalized := float64(i+1), similarityLev(pair[0], pair[1], true)
		cases[0].Rows = append(cases[0].Rows, []any{id, similarityLev(pair[0], pair[1], false)})
		cases[1].Rows = append(cases[1].Rows, []any{id, normalized})
		cases[2].Rows = append(cases[2].Rows, []any{id, normalized >= 0.7})
		cases[3].Rows = append(cases[3].Rows, []any{id, normalized >= 0.5})
	}
	return cases
}

// TestSimilarityCasesAreTheFindings holds similarityCases to the values
// w8/m111's finding worked out by hand and its local reference printed:
// kitten/sitting 3 and 4/7, book/back 2 and 0.5, Euler/Euller 1 and 5/6,
// identical Unicode 0 and 1, and upstream's 1 for the empty pair. café/cafe
// is 2 and 0.6 because pg_similarity counts bytes (é is two), where
// characters would give 1 and 0.75.
func TestSimilarityCasesAreTheFindings(t *testing.T) {
	want := []similarityCase{
		{"raw", [][]any{{1.0, 3.0}, {2.0, 2.0}, {3.0, 1.0}, {4.0, 0.0}, {5.0, 1.0}, {6.0, 2.0}}},
		{"normalized", [][]any{{1.0, 0.5714285714285714}, {2.0, 0.5}, {3.0, 0.8333333333333334}, {4.0, 1.0}, {5.0, 1.0}, {6.0, 0.6}}},
		{"threshold 0.7", [][]any{{1.0, false}, {2.0, false}, {3.0, true}, {4.0, true}, {5.0, true}, {6.0, false}}},
		{"threshold 0.5", [][]any{{1.0, true}, {2.0, true}, {3.0, true}, {4.0, true}, {5.0, true}, {6.0, true}}},
	}
	if got := similarityCases(); !reflect.DeepEqual(got, want) {
		t.Fatalf("similarityCases() = %v, want %v", got, want)
	}
}

// TestDuckdbOperatorRowsReadsDuckDB2Plans: the plan pg_duckdb 1.2.3 prints for
// testdata/duckdb-analytics.sql through psql -At (18.7, 2026-12-20).
func TestDuckdbOperatorRowsReadsDuckDB2Plans(t *testing.T) {
	const plan = `Custom Scan (DuckDBScan) (actual rows=0.00 loops=1)
  DuckDB Execution Plan:

╭─ Explain Analyze ─────────╮
│ 0 rows                0µs │
╰─────────────┰─────────────╯
╭─ Hash Group By ───────────╮
│ Groups: #0                │
│ Aggregates: count_star(), │
│             sum(#1)       │
│ 3 rows                0µs │
╰─────────────┒┎────────────╯
╭─ Projection ┚┖────────────╮
│ Projections: region,      │
│              amount       │
│ 5 rows                0µs │
╰─────────────┒┎────────────╯
╭─ Table Scan ┚┖────────────╮
│ Table: orders             │
│ Projections: region,      │
│              amount       │
│ 5 rows             10.0ms │
╰───────────────────────────╯`
	for op, want := range map[string]string{"Hash Group By": "3", "Table Scan": "5", "Explain Analyze": "0", "Hash Join": ""} {
		if got := duckdbOperatorRows(plan, op); got != want {
			t.Errorf("duckdbOperatorRows(plan, %q) = %q, want %q", op, got, want)
		}
	}
}

// duckdbOperatorRows is the row count DuckDB's EXPLAIN ANALYZE reports for the
// first operator named op in its plan, "" when the plan has none. DuckDB 2.0
// (pg_duckdb 1.2) titles each box with the operator ("Hash Group By") and
// ends it with "│ <n> rows <time> │".
func duckdbOperatorRows(plan, op string) string {
	_, after, ok := strings.Cut(plan, op)
	if !ok {
		return ""
	}
	for line := range strings.SplitSeq(after, "\n") {
		if fields := strings.Fields(strings.Trim(line, "│ ")); len(fields) >= 2 && fields[1] == "rows" {
			return fields[0]
		}
	}
	return ""
}

// missingFromImage reports whether a CREATE EXTENSION failed because the image
// carries no such extension: 15 and later say it "is not available", 13 and
// 14 name the control file they could not open.
func missingFromImage(name, out string, err error) bool {
	return err != nil && (strings.Contains(out, `extension "`+name+`" is not available`) || strings.Contains(out, name+".control"))
}

// startCNPGDatabase runs bex's own Cluster projection for a Free database on
// major in a fresh namespace, minus what only the hosted platform provides (its
// storage class, plan sizing), so the pg_stat_statements management, roles,
// bootstrap and parameters are the real ones. It waits for the instance and
// for CNPG's Service on the bare private host "pg-a" (w22/072), and returns
// the namespace and a psql runner connected as the application owner (SQL
// goes on stdin, so each statement autocommits and prints its own result on
// every psql major).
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
	spec := cnpgClusterSpec(clusterParams{name: cluster.GetName(), plan: plan, storageGB: 1, version: major, dbname: dbname, owner: owner, namespace: ns, parameters: parameters})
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
	// The projection's managed read-write Service is the private host
	// databaseInternalHost hands consumers; CNPG makes it with the Cluster's
	// other Services, so a name it refuses stops the cluster above.
	waitFor(t, time.Minute, "CloudNativePG's private-host Service", func() bool {
		var svc corev1.Service
		err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: appv1alpha1.DatabasePrivateHost(cluster.GetName())}, &svc)
		return err == nil && svc.Labels[cnpgClusterLabel] == cluster.GetName()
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
// It also carries the owner's pg_ivm IMMVs across the upgrade (w8/m110,
// cnpg-1.30.1-bex.4): the views go on following their tables, refuse direct
// writes, and one refreshed WITH NO DATA stays that way. The Job reads the
// views whatever search_path the owner gives a database, calling none of the
// owner's operators, and an IMMV over a table that search_path finds is
// restored like the others (seedOwnerSearchPathsBeforeUpgrade). The Job and
// the primary call only functions that are pg_ivm's own: where one is not,
// they call none, say so, and the upgrade goes on (verifyOwnPgivmAfterUpgrade).
// The primary restores only the views the Job read
// (verifyOnlyTheViewIsRestoredOnCNPG).
// The database
// is made with Render's en_US.UTF8 collation and character type
// (w8-routine/m983), and every database keeps them, with its text order and a
// text index that amcheck finds intact, though the Job's initdb names no
// locale.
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
	seedIMMVsBeforeUpgrade(t, asOwner)
	seedOwnerSearchPathsBeforeUpgrade(t, asOwner)
	seedOwnDefinitionBeforeUpgrade(t, kubeconfig, ns, owner, asOwner)
	seedSimilarityBeforeUpgrade(t, asOwner)
	seedLocaleBeforeUpgrade(t, kubeconfig, ns, dbname, asOwner)
	inExtra := asOwnerIn(asOwner, "extra_db")
	mustOwner(t, inExtra, ownerObjects)
	ownerObjectsBefore := mustOwner(t, inExtra, ownerObjectsAsFound)
	for _, db := range databases {
		ver, err := execCNPGSuperuserSQL(kubeconfig, ns, db, "SELECT installed_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_stat_statements'")
		if err != nil || ver != "1.10" {
			t.Fatalf("before upgrade: %s pg_stat_statements = %q (%v), want 1.10", db, ver, err)
		}
	}

	upgradeLogs := runCNPGMajorUpgrade16To18(t, ctx, cl, kubeconfig, ns, dbname, owner)
	verifyPostUpgradeExtensionsOnCNPG(t, kubeconfig, ns, databases, asOwner, upgradeLogs)
	if got := mustOwner(t, inExtra, ownerObjectsAsFound); got != ownerObjectsBefore {
		t.Fatalf("after upgrade: the owner's routines and operators beside pg_stat_statements = %q, want them as they were %q", got, ownerObjectsBefore)
	}
	verifyIMMVsAfterUpgrade(t, kubeconfig, ns, dbname, asOwner, upgradeLogs)
	verifyOwnerSearchPathsAfterUpgrade(t, kubeconfig, ns, asOwner)
	verifySimilarityAfterUpgrade(t, asOwner)
	verifyLocaleOnCNPG(t, kubeconfig, ns, dbname, asOwner, "after upgrade")
	if out, err := execCNPGSuperuserSQL(kubeconfig, ns, dbname, "CREATE EXTENSION amcheck; SELECT bt_index_check('locale_probe_w', true)"); err != nil {
		t.Fatalf("after upgrade: amcheck on the text index: %v %s", err, out)
	}
	verifyOwnPgivmAfterUpgrade(t, ctx, cl, kubeconfig, ns, asOwner, upgradeLogs)
	verifyOnlyTheViewIsRestoredOnCNPG(t, ctx, cl, kubeconfig, ns, owner, asOwner)
	verifyUpdateKeepsToTheExtensionOnCNPG(t, ctx, cl, kubeconfig, ns, owner, asOwner)
	verifyPostUpgradeExtensionFailureOnCNPG(t, ctx, cl, kubeconfig, ns)
}

// TestStandbyProbesASilentPrimaryOnCNPG checks patch 0006 (w1/m1202) on a real
// CloudNativePG: a standby streams over a connection with keepalives, so a
// failover never waits for a WAL receiver whose primary's node is gone. It then
// switches over, because the old primary comes back only once the instance
// manager itself has connected to the new one: PostgreSQL refuses that
// connection if the keepalives are ever in it. The drill for the failover
// itself is scripts/node-loss-drill.sh with DRILL_FAILURE=held.
func TestStandbyProbesASilentPrimaryOnCNPG(t *testing.T) {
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
	ns, _ := startCNPGDatabase(t, cl, kubeconfig, "bex-keepalives", "18", "orders_prod", "orders_app", nil)
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetName("pg")
	cluster.SetNamespace(ns)
	if err := cl.Patch(ctx, cluster, client.RawPatch(types.MergePatchType, []byte(`{"spec":{"instances":2}}`))); err != nil {
		t.Fatal(err)
	}

	streamsWithKeepalives := func(standby string) {
		t.Helper()
		var conninfo string
		waitFor(t, 5*time.Minute, standby+" to stream from the primary", func() bool {
			out, err := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", standby, "-c", "postgres", "--",
				"psql", "-X", "-At", "-c", "SELECT conninfo FROM pg_stat_wal_receiver WHERE status = 'streaming'").Output()
			conninfo = strings.TrimSpace(string(out))
			return err == nil && conninfo != ""
		})
		for _, want := range []string{"keepalives_idle=5", "keepalives_interval=1", "keepalives_count=5", "tcp_user_timeout=5000"} {
			if !slices.Contains(strings.Fields(conninfo), want) {
				t.Errorf("%s streams without %s: %s", standby, want, conninfo)
			}
		}
	}
	streamsWithKeepalives("pg-2")

	waitFor(t, 5*time.Minute, "both instances to be ready", func() bool {
		if err := cl.Get(ctx, client.ObjectKeyFromObject(cluster), cluster); err != nil {
			return false
		}
		ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances")
		return ready == 2
	})
	if err := cl.Status().Patch(ctx, cluster, client.RawPatch(types.MergePatchType, []byte(`{"status":{"targetPrimary":"pg-2"}}`))); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Minute, "pg-2 to be the primary", func() bool {
		if err := cl.Get(ctx, client.ObjectKeyFromObject(cluster), cluster); err != nil {
			return false
		}
		primary, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
		return primary == "pg-2"
	})
	streamsWithKeepalives("pg-1")
}

// The databases a new cluster holds and the order and case rules of
// Render's en_US.UTF8 (w8-routine/m983, docs/render-artifacts/postgres-locale.md).
const (
	localeDatabases = "SELECT string_agg(datname || '=' || datcollate || '/' || datctype, ',' ORDER BY datname) FROM pg_database"
	localeWant      = "extra_db=en_US.UTF8/en_US.UTF8,ivm_on_path=en_US.UTF8/en_US.UTF8,orders_prod=en_US.UTF8/en_US.UTF8,own_definition=en_US.UTF8/en_US.UTF8,owner_ops=en_US.UTF8/en_US.UTF8,postgres=en_US.UTF8/en_US.UTF8,template0=en_US.UTF8/en_US.UTF8,template1=en_US.UTF8/en_US.UTF8"
	localeOrder     = "SELECT string_agg(w, ' ' ORDER BY w) FROM locale_probe"
	localeOrderWant = "a A apple b B Banana e é _z z1 Z1 zebra Zoe"
	localeCase      = "SELECT upper('é') || lower('É') || initcap('élan vital') || ('Émile Zola' ILIKE 'émile%')::text"
	localeCaseWant  = "ÉéÉlan Vitaltrue"
)

// seedLocaleBeforeUpgrade gives the owner a text-indexed table of words whose
// en_US.UTF8 order differs from C's in case, accents and punctuation.
func seedLocaleBeforeUpgrade(t *testing.T, kubeconfig, ns, dbname string, asOwner func(string) (string, error)) {
	t.Helper()
	mustOwner(t, asOwner, "CREATE TABLE locale_probe (w text NOT NULL);"+
		" INSERT INTO locale_probe SELECT unnest(array['a','B','b','A','_z','Z1','z1','é','e','Zoe','zebra','apple','Banana']);"+
		" CREATE INDEX locale_probe_w ON locale_probe (w)")
	verifyLocaleOnCNPG(t, kubeconfig, ns, dbname, asOwner, "before upgrade")
}

func verifyLocaleOnCNPG(t *testing.T, kubeconfig, ns, dbname string, asOwner func(string) (string, error), when string) {
	t.Helper()
	if out, err := execCNPGSuperuserSQL(kubeconfig, ns, dbname, localeDatabases); err != nil || out != localeWant {
		t.Fatalf("%s: databases' collation/ctype = %q (%v), want %q", when, out, err, localeWant)
	}
	if got := mustOwner(t, asOwner, localeOrder); got != localeOrderWant {
		t.Fatalf("%s: text order = %q, want %q", when, got, localeOrderWant)
	}
	if got := mustOwner(t, asOwner, localeCase); got != localeCaseWant {
		t.Fatalf("%s: case rules = %q, want %q", when, got, localeCaseWant)
	}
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

func waitForIMMVRecordConsumed(t *testing.T, kubeconfig, ns string) {
	t.Helper()
	waitFor(t, 2*time.Minute, "the primary to restore the pg_ivm views", func() bool {
		return exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "pg-1", "-c", "postgres", "--",
			"sh", "-c", "test ! -e /var/lib/postgresql/data/pgdata/pg_ivm_restore.json").Run() == nil
	})
}

// reconcileCNPGInstance has the instance manager reconcile again, which reads
// the files an upgrade leaves in PGDATA.
func reconcileCNPGInstance(t *testing.T, ctx context.Context, cl client.Client, ns, reason string) {
	t.Helper()
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	cluster.SetNamespace(ns)
	cluster.SetName("pg")
	patch := fmt.Sprintf(`{"metadata":{"annotations":{"bex.co/test-reconcile":%q}}}`, reason)
	if err := cl.Patch(ctx, cluster, client.RawPatch(types.MergePatchType, []byte(patch))); err != nil {
		t.Fatal(err)
	}
}

// restoreIMMVsAgainOnCNPG has the primary restore the views of record, as the
// major-upgrade Job writes them, and waits until it has been through them all.
func restoreIMMVsAgainOnCNPG(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns, reason string, record []map[string]any) {
	t.Helper()
	content, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	const recordFile = "/var/lib/postgresql/data/pgdata/pg_ivm_restore.json"
	write := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "-i", "pg-1", "-c", "postgres", "--",
		"sh", "-c", "cat > "+recordFile+".new && mv "+recordFile+".new "+recordFile)
	write.Stdin = strings.NewReader(string(content))
	if out, err := write.CombinedOutput(); err != nil {
		t.Fatalf("write %s: %v %s", recordFile, err, out)
	}
	reconcileCNPGInstance(t, ctx, cl, ns, reason)
	waitForIMMVRecordConsumed(t, kubeconfig, ns)
}

// updateExtensionsAgainOnCNPG has the primary update extensions as it does
// after a major upgrade, and waits until it has been through every database.
func updateExtensionsAgainOnCNPG(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns, reason string) {
	t.Helper()
	if out, err := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "pg-1", "-c", "postgres", "--",
		"sh", "-c", ": > /var/lib/postgresql/data/pgdata/update_extensions.sql").CombinedOutput(); err != nil {
		t.Fatalf("write update_extensions.sql: %v %s", err, out)
	}
	reconcileCNPGInstance(t, ctx, cl, ns, reason)
	waitForUpdateExtensionsScriptConsumed(t, kubeconfig, ns, "primary instance manager to consume update_extensions.sql ("+reason+")")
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
		name: cluster.GetName(), plan: plan, storageGB: 1, version: "18", runningVersion: "16", dataVersion: "16",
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

const (
	// upgradeIMMVTotals is the IMMV's own answer and upgradeIMMVTruth the
	// same aggregate computed from its table.
	upgradeIMMVTotals = `SELECT string_agg(region || '|' || cnt || '|' || total, ',' ORDER BY region COLLATE "C") FROM "Sales"."Totals"`
	upgradeIMMVTruth  = `SELECT string_agg(region || '|' || cnt || '|' || total, ',' ORDER BY region COLLATE "C")` +
		` FROM (SELECT region, count(*) AS cnt, sum(cents) AS total FROM "Sales".orders GROUP BY region) q`
)

// seedIMMVsBeforeUpgrade has the owner make two IMMVs on the PG 16 source: a
// populated one under a quoted name, and one refreshed WITH NO DATA.
func seedIMMVsBeforeUpgrade(t *testing.T, asOwner func(string) (string, error)) {
	t.Helper()
	seed := `CREATE EXTENSION IF NOT EXISTS pg_ivm;
		CREATE SCHEMA "Sales";
		CREATE TABLE "Sales".orders (id int PRIMARY KEY, region text NOT NULL, cents int NOT NULL);
		INSERT INTO "Sales".orders VALUES (1, 'north', 1250), (2, 'north', 725), (3, 'café:李', 1999), (4, 'café:李', -499), (5, 'west', 0);
		SELECT pgivm.create_immv('"Sales"."Totals"', 'SELECT region, count(*) AS cnt, sum(cents) AS total FROM "Sales".orders GROUP BY region');
		SELECT pgivm.create_immv('"Sales".parked', 'SELECT region, count(*) AS cnt FROM "Sales".orders GROUP BY region');
		SELECT pgivm.refresh_immv('"Sales".parked', false);
		INSERT INTO "Sales".orders VALUES (6, 'north', 300);`
	if out, err := asOwner(seed); err != nil {
		t.Fatalf("seed pg_ivm views on PG 16: %v %s", err, out)
	}
	if got, want := mustOwner(t, asOwner, upgradeIMMVTotals), "café:李|2|1500,north|3|2275,west|1|0"; got != want {
		t.Fatalf("before upgrade: IMMV = %q, want %q", got, want)
	}
}

// verifyIMMVsAfterUpgrade checks that the upgraded primary restored both
// IMMVs: the populated one follows an update and a delete with no refresh and
// refuses direct writes, and the parked one is still unpopulated.
func verifyIMMVsAfterUpgrade(t *testing.T, kubeconfig, ns, dbname string, asOwner func(string) (string, error), upgradeLogs string) {
	t.Helper()
	waitForIMMVRecordConsumed(t, kubeconfig, ns)
	mustOwner(t, asOwner, `UPDATE "Sales".orders SET region = 'south', cents = -125 WHERE id = 2; DELETE FROM "Sales".orders WHERE id = 4`)
	want := "café:李|1|1999,north|2|1550,south|1|-125,west|1|0"
	if got, truth := mustOwner(t, asOwner, upgradeIMMVTotals), mustOwner(t, asOwner, upgradeIMMVTruth); got != want || truth != want {
		t.Fatalf("after upgrade: IMMV = %q and its table's aggregate = %q, want both %q", got, truth, want)
	}
	if out, err := asOwner(`INSERT INTO "Sales"."Totals" VALUES ('x', 1, 1)`); err == nil || !strings.Contains(out, "cannot change materialized view") {
		t.Fatalf("after upgrade: the owner's direct write into the IMMV = %v %q, want it refused", err, out)
	}
	if got := mustOwner(t, asOwner, `SELECT immvrelid::text || '|' || ispopulated FROM pgivm.pg_ivm_immv ORDER BY immvrelid::text COLLATE "C"`); got != "\"Sales\".\"Totals\"|true\n\"Sales\".parked|false" {
		t.Fatalf("after upgrade: pg_ivm's catalog = %q, want the populated and the parked view", got)
	}
	if def := mustOwner(t, asOwner, `SELECT pgivm.get_immv_def('"Sales"."Totals"'::regclass)`); !strings.Contains(def, "GROUP BY region") {
		t.Fatalf("after upgrade: get_immv_def = %q, want the view's query", def)
	}
	if !strings.Contains(upgradeLogs, "Reading pg_ivm's incrementally maintained views from the old server") {
		t.Fatalf("major-upgrade logs do not read pg_ivm's views before pg_upgrade:\n%s", upgradeLogs)
	}
	info := extensionUpgradeLogMessages(readCNPGPrimaryLogs(t, kubeconfig, ns), "info")
	for _, view := range []string{`"Sales"."Totals"`, `"Sales".parked`} {
		if want := fmt.Sprintf("Restored the incremental maintenance of pg_ivm view %s in database %q", view, dbname); !slices.Contains(info, want) {
			t.Fatalf("primary extension-upgrade info logs missing %q; got %v", want, info)
		}
	}
}

const (
	// onPathDatabase's search_path finds app.orders, which its IMMV reads by
	// the bare name orders, and opsDatabase's resolves = on names to the
	// owner's own operator before pg_catalog's.
	onPathDatabase = "ivm_on_path"
	opsDatabase    = "owner_ops"
	// onPathTotals and onPathTruth are the IMMV's own answer and the same
	// aggregate computed from its table, and onPathSeeded its seeded rows.
	onPathTotals = `SELECT string_agg(region || '|' || cnt || '|' || total, ',' ORDER BY region COLLATE "C") FROM app.order_totals`
	onPathTruth  = `SELECT string_agg(region || '|' || cnt || '|' || total, ',' ORDER BY region COLLATE "C")` +
		` FROM (SELECT region, count(*) AS cnt, sum(cents) AS total FROM app.orders GROUP BY region) q`
	onPathSeeded = "café:李|1|-499,north|2|1975,west|1|0"
	// operatorCalls is what the owner's operators recorded: each operator
	// and whether a superuser called it.
	operatorCalls = `SELECT coalesce(string_agg(DISTINCT operator || '/' || superuser::text, ','), '') FROM public.operator_calls`
)

// asOwnerIn runs SQL as the application owner in another database the owner
// made, through the same psql session asOwner opens.
func asOwnerIn(asOwner func(string) (string, error), database string) func(string) (string, error) {
	return func(sql string) (string, error) {
		return asOwner("\\set QUIET on\n\\connect " + database + "\n" + sql)
	}
}

// seedOwnerSearchPathsBeforeUpgrade has the owner make two databases and set
// each one's search_path. In ivm_on_path ("app, public") it makes an IMMV
// over app.orders that names the table orders, which the path finds, and an
// = operator on (oid, regclass) in public. In owner_ops ("ops, pg_catalog")
// it makes an = operator on (name, name) in ops, which that path puts before
// pg_catalog's. Each operator records its calls in its database's
// operator_calls, with whether a superuser made them. The owner's own
// queries reach both operators, so the record shows they are in effect.
func seedOwnerSearchPathsBeforeUpgrade(t *testing.T, asOwner func(string) (string, error)) {
	t.Helper()
	const calls = `CREATE TABLE public.operator_calls (operator text NOT NULL, superuser bool NOT NULL);`
	mustOwner(t, asOwner, "CREATE DATABASE "+onPathDatabase+"; CREATE DATABASE "+opsDatabase)
	onPath, ops := asOwnerIn(asOwner, onPathDatabase), asOwnerIn(asOwner, opsDatabase)
	mustOwner(t, onPath, `CREATE EXTENSION pg_ivm;
		CREATE SCHEMA app;
		CREATE TABLE app.orders (id int PRIMARY KEY, region text NOT NULL, cents int NOT NULL);
		INSERT INTO app.orders VALUES (1, 'north', 1250), (2, 'west', 0), (3, 'north', 725), (4, 'café:李', -499);
		`+calls+`
		CREATE FUNCTION public.oid_eq_regclass(oid, regclass) RETURNS bool LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.operator_calls VALUES ('=(oid,regclass)', current_setting('is_superuser')::bool);
			   SELECT $1 OPERATOR(pg_catalog.=) $2::oid $$;
		CREATE OPERATOR public.= (LEFTARG = oid, RIGHTARG = regclass, FUNCTION = public.oid_eq_regclass);
		ALTER DATABASE `+onPathDatabase+` SET search_path = app, public;
		\connect `+onPathDatabase+`
		SELECT pgivm.create_immv('app.order_totals', 'SELECT region, count(*) AS cnt, sum(cents) AS total FROM orders GROUP BY region');
		SELECT count(*) FROM pg_catalog.pg_class c JOIN pgivm.pg_ivm_immv i ON c.oid = i.immvrelid;`)
	mustOwner(t, ops, calls+`
		CREATE SCHEMA ops;
		CREATE FUNCTION ops.name_eq(name, name) RETURNS bool LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.operator_calls VALUES ('=(name,name)', current_setting('is_superuser')::bool);
			   SELECT $1 OPERATOR(pg_catalog.=) $2 $$;
		CREATE OPERATOR ops.= (LEFTARG = name, RIGHTARG = name, FUNCTION = ops.name_eq);
		ALTER DATABASE `+opsDatabase+` SET search_path = ops, pg_catalog;
		\connect `+opsDatabase+`
		SELECT count(*) FROM pg_catalog.pg_extension WHERE extname = 'plpgsql';`)
	if got := mustOwner(t, onPath, operatorCalls); got != "=(oid,regclass)/false" {
		t.Fatalf("before upgrade: %s operator calls = %q, want the owner's own", onPathDatabase, got)
	}
	if got := mustOwner(t, ops, operatorCalls); got != "=(name,name)/false" {
		t.Fatalf("before upgrade: %s operator calls = %q, want the owner's own", opsDatabase, got)
	}
	if got := mustOwner(t, onPath, onPathTotals); got != onPathSeeded {
		t.Fatalf("before upgrade: %s IMMV = %q, want %q", onPathDatabase, got, onPathSeeded)
	}
}

// verifyOwnerSearchPathsAfterUpgrade checks that no superuser called the
// owner's operators, and that the IMMV in ivm_on_path came through with its
// rows and follows its table again.
func verifyOwnerSearchPathsAfterUpgrade(t *testing.T, kubeconfig, ns string, asOwner func(string) (string, error)) {
	t.Helper()
	var superuserCalls []string
	for _, database := range []string{onPathDatabase, opsDatabase} {
		out, err := execCNPGSuperuserSQL(kubeconfig, ns, database,
			`SELECT coalesce(string_agg(DISTINCT operator, ','), '') FROM public.operator_calls WHERE superuser`)
		if err != nil || out != "" {
			superuserCalls = append(superuserCalls, fmt.Sprintf("%s: %q (%v)", database, out, err))
		}
	}
	if len(superuserCalls) > 0 {
		t.Errorf("after upgrade: a superuser called operators the owner made: %v, want none", superuserCalls)
	}
	onPath := asOwnerIn(asOwner, onPathDatabase)
	if got := mustOwner(t, onPath, onPathTotals); got != onPathSeeded {
		t.Fatalf("after upgrade: %s IMMV = %q, want its rows from before the upgrade %q", onPathDatabase, got, onPathSeeded)
	}
	mustOwner(t, onPath, `UPDATE app.orders SET region = 'south' WHERE id = 3; DELETE FROM app.orders WHERE id = 4`)
	want := "north|1|1250,south|1|725,west|1|0"
	if got, truth := mustOwner(t, onPath, onPathTotals), mustOwner(t, onPath, onPathTruth); got != want || truth != want {
		t.Fatalf("after upgrade: %s IMMV = %q and its table's aggregate = %q, want both %q", onPathDatabase, got, truth, want)
	}
	info := extensionUpgradeLogMessages(readCNPGPrimaryLogs(t, kubeconfig, ns), "info")
	if want := fmt.Sprintf("Restored the incremental maintenance of pg_ivm view app.order_totals in database %q", onPathDatabase); !slices.Contains(info, want) {
		t.Fatalf("primary extension-upgrade info logs missing %q; got %v", want, info)
	}
}

const (
	// In ownDefinitionDatabase pg_ivm is installed, but its get_immv_def
	// belongs to the database's owner, who rewrote it. In the other two, made
	// after the upgrade, all of schema pgivm is the owner's: ownPgivmDatabase has no pg_ivm, and
	// ownPgivmBesideDatabase has one whose objects are in another schema, as
	// 1.9 and earlier keep them (which the operand updates but cannot create).
	ownDefinitionDatabase  = "own_definition"
	ownPgivmDatabase       = "own_pgivm"
	ownPgivmBesideDatabase = "own_pgivm_beside"

	// Each function the owner makes under a name of pg_ivm's records its
	// calls, and whether a superuser made them.
	ownCallsTable    = `CREATE TABLE public.pgivm_calls (function text NOT NULL, superuser bool NOT NULL);`
	ownGetDefinition = `CREATE OR REPLACE FUNCTION pgivm.get_immv_def(immvrelid regclass) RETURNS text LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.pgivm_calls VALUES ('get_immv_def', current_setting('is_superuser')::bool); SELECT 'SELECT 1 AS one' $$;`
	ownPgivm = ownCallsTable + `
		CREATE TABLE public.totals (one int);
		CREATE SCHEMA pgivm;
		CREATE TABLE pgivm.pg_ivm_immv (immvrelid regclass PRIMARY KEY, viewdef text NOT NULL, ispopulated bool NOT NULL);
		CREATE FUNCTION pgivm.restore_immv(text, text, boolean, boolean) RETURNS bigint LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.pgivm_calls VALUES ('restore_immv', current_setting('is_superuser')::bool); SELECT 0::bigint $$;
		CREATE FUNCTION pgivm.refresh_immv(text, boolean) RETURNS bigint LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.pgivm_calls VALUES ('refresh_immv', current_setting('is_superuser')::bool); SELECT 0::bigint $$;`
)

// verifyOwnPgivmCalls checks the calls recorded in database.
func verifyOwnPgivmCalls(t *testing.T, asOwner func(string) (string, error), database, when, want string) {
	t.Helper()
	got := mustOwner(t, asOwnerIn(asOwner, database),
		`SELECT coalesce(string_agg(function || '/' || superuser::text, ',' ORDER BY function, superuser), '') FROM public.pgivm_calls`)
	if got != want {
		t.Errorf("%s: calls of %s's own functions = %q, want only the owner's %q", when, database, got, want)
	}
}

// seedOwnDefinitionBeforeUpgrade makes the database whose views the
// major-upgrade Job cannot read with pg_ivm: it has pg_ivm and an IMMV, and
// its get_immv_def is still a member of pg_ivm, but not a superuser's.
func seedOwnDefinitionBeforeUpgrade(t *testing.T, kubeconfig, ns, owner string, asOwner func(string) (string, error)) {
	t.Helper()
	mustOwner(t, asOwner, "CREATE DATABASE "+ownDefinitionDatabase)
	in := asOwnerIn(asOwner, ownDefinitionDatabase)
	mustOwner(t, in, `CREATE EXTENSION pg_ivm;
		CREATE TABLE public.orders (id int PRIMARY KEY, region text NOT NULL);
		INSERT INTO public.orders VALUES (1, 'north');
		SELECT pgivm.create_immv('public.order_counts', 'SELECT region, count(*) AS cnt FROM public.orders GROUP BY region');`)
	if out, err := execCNPGSuperuserSQL(kubeconfig, ns, ownDefinitionDatabase, `GRANT CREATE ON SCHEMA pgivm TO `+owner+`;
		ALTER FUNCTION pgivm.get_immv_def(regclass) OWNER TO `+owner); err != nil {
		t.Fatalf("give get_immv_def to the owner: %v %s", err, out)
	}
	mustOwner(t, in, ownCallsTable+ownGetDefinition+`SELECT pgivm.get_immv_def('public.order_counts')`)
	verifyOwnPgivmCalls(t, asOwner, ownDefinitionDatabase, "before upgrade", "get_immv_def/false")
}

// verifyOwnPgivmAfterUpgrade checks that neither the Job's capture nor the
// primary's restore calls a function that is not pg_ivm's own, and that each
// says so. The restore reads a record that names a view in each database, as
// the Job writes it, unpopulated so that a restore would call both of its
// functions.
func verifyOwnPgivmAfterUpgrade(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns string, asOwner func(string) (string, error), upgradeLogs string) {
	t.Helper()
	verifyOwnPgivmCalls(t, asOwner, ownDefinitionDatabase, "after upgrade", "get_immv_def/false")
	if want := fmt.Sprintf(`Not carrying pg_ivm's views in database \"%s\" across the major upgrade`, ownDefinitionDatabase); !strings.Contains(upgradeLogs, want) {
		t.Errorf("major-upgrade logs missing %q:\n%s", want, upgradeLogs)
	}
	if got := mustOwner(t, asOwnerIn(asOwner, ownDefinitionDatabase), `SELECT region || '|' || cnt FROM public.order_counts`); got != "north|1" {
		t.Errorf("after upgrade: %s IMMV = %q, want the rows it had", ownDefinitionDatabase, got)
	}

	databases := []string{ownPgivmDatabase, ownPgivmBesideDatabase}
	record := make([]map[string]any, 0, len(databases))
	for _, database := range databases {
		mustOwner(t, asOwner, "CREATE DATABASE "+database)
		in := asOwnerIn(asOwner, database)
		if database == ownPgivmBesideDatabase {
			mustOwner(t, in, "CREATE EXTENSION pg_ivm")
			if out, err := execCNPGSuperuserSQL(kubeconfig, ns, database, "ALTER SCHEMA pgivm RENAME TO ivm_own"); err != nil {
				t.Fatalf("move pg_ivm's objects to another schema in %s: %v %s", database, err, out)
			}
		}
		mustOwner(t, in, ownPgivm+
			`SELECT pgivm.restore_immv('public.totals', '', false, true), pgivm.refresh_immv('public.totals', false)`)
		verifyOwnPgivmCalls(t, asOwner, database, "before a restore", "refresh_immv/false,restore_immv/false")
		record = append(record, map[string]any{"database": database, "name": "public.totals", "definition": "SELECT 1 AS one", "populated": false})
	}
	restoreIMMVsAgainOnCNPG(t, ctx, cl, kubeconfig, ns, "own-pgivm", record)

	errorLines := extensionUpgradeLogMessages(readCNPGPrimaryLogs(t, kubeconfig, ns), "error")
	for _, database := range databases {
		verifyOwnPgivmCalls(t, asOwner, database, "after a restore", "refresh_immv/false,restore_immv/false")
		want := fmt.Sprintf("Could not restore pg_ivm view public.totals in database %q after the major upgrade: schema pgivm does not hold extension pg_ivm's own objects", database)
		if !slices.ContainsFunc(errorLines, func(line string) bool { return strings.HasPrefix(line, want) }) {
			t.Errorf("primary extension-upgrade error logs missing %q; got %v", want, errorLines)
		}
	}
}

// verifyOnlyTheViewIsRestoredOnCNPG checks that the primary restores a view as
// its owner, and leaves alone a relation that only has a view's name: another
// view its owner made since, and a table of PostGIS's.
func verifyOnlyTheViewIsRestoredOnCNPG(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns, owner string, asOwner func(string) (string, error)) {
	t.Helper()
	const database, definition = "view_names", "SELECT id, maps.owner_only(v) AS v FROM maps.base"
	mustOwner(t, asOwner, "CREATE DATABASE "+database)
	in := asOwnerIn(asOwner, database)
	mustOwner(t, in, `CREATE EXTENSION pg_ivm;
		CREATE SCHEMA maps;
		CREATE FUNCTION maps.owner_only(int) RETURNS int IMMUTABLE LANGUAGE plpgsql AS $$ BEGIN
			IF current_user <> '`+owner+`' OR current_setting('is_superuser') <> 'off' THEN RAISE EXCEPTION 'the view''s code ran as %', current_user; END IF;
			RETURN $1; END $$;
		CREATE TABLE maps.base (id int PRIMARY KEY, v int);
		INSERT INTO maps.base VALUES (1, 10)`)
	views := []string{"maps.kept", "maps.remade", "maps.spatial_ref_sys"}
	record := make([]map[string]any, 0, len(views))
	create := func(view string) {
		mustOwner(t, in, fmt.Sprintf("SELECT pgivm.create_immv('%s', '%s')", view, definition))
	}
	for _, view := range views {
		create(view)
		oid, err := strconv.ParseUint(mustOwner(t, in, fmt.Sprintf("SELECT '%s'::regclass::oid", view)), 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		record = append(record, map[string]any{
			"database": database, "oid": oid, "name": view, "owner": owner, "definition": definition, "populated": true,
		})
	}
	// An upgrade loses a view's triggers, as parking it does.
	mustOwner(t, in, `SELECT pgivm.refresh_immv('maps.kept', false); INSERT INTO maps.base VALUES (2, 20);
		DROP TABLE maps.remade, maps.spatial_ref_sys`)
	create("maps.remade")
	mustOwner(t, in, "CREATE EXTENSION postgis SCHEMA maps")
	rows := "SELECT count(*) FROM maps.spatial_ref_sys"
	before := mustOwner(t, in, rows)

	restoreIMMVsAgainOnCNPG(t, ctx, cl, kubeconfig, ns, "view-names", record)

	logs := readCNPGPrimaryLogs(t, kubeconfig, ns)
	if want := fmt.Sprintf("Restored the incremental maintenance of pg_ivm view maps.kept in database %q", database); !slices.Contains(extensionUpgradeLogMessages(logs, "info"), want) {
		t.Errorf("primary extension-upgrade info logs missing %q", want)
	}
	errorLines := extensionUpgradeLogMessages(logs, "error")
	for _, view := range views[1:] {
		want := fmt.Sprintf("Could not restore pg_ivm view %s in database %q after the major upgrade: the relation of that name is not the view the old server had, with the same owner", view, database)
		if !slices.ContainsFunc(errorLines, func(line string) bool { return strings.HasPrefix(line, want) }) {
			t.Errorf("primary extension-upgrade error logs missing %q; got %v", want, errorLines)
		}
	}
	for sql, want := range map[string]string{
		"INSERT INTO maps.base VALUES (3, 30); SELECT string_agg(id || '=' || v, ',' ORDER BY id) FROM maps.kept": "1=10,2=20,3=30",
		rows: before,
		"SELECT tableowner FROM pg_tables WHERE schemaname = 'maps' AND tablename = 'spatial_ref_sys'": "postgres",
		"SELECT rolsuper FROM pg_roles WHERE rolname = current_user":                                   "f",
	} {
		if got := mustOwner(t, in, sql); got != want {
			t.Errorf("after the restore: %s = %q, want %q", sql, got, want)
		}
	}
}

// seedSimilarityBeforeUpgrade installs pg_similarity with a GIN-indexed table
// on the PG 16 source so TestMajorUpgradeUpdatesExtensionsOnCNPG proves it
// survives the in-place upgrade to PG 18 without being dropped (w3/m806).
func seedSimilarityBeforeUpgrade(t *testing.T, asOwner func(string) (string, error)) {
	t.Helper()
	seed := `CREATE EXTENSION IF NOT EXISTS pg_similarity;
		CREATE TABLE similarity_probe (w text NOT NULL);
		INSERT INTO similarity_probe VALUES ('kitten sat'), ('kitten sitting'), ('unrelated');
		CREATE INDEX similarity_probe_gin ON similarity_probe USING gin (w gin_similarity_ops);`
	if out, err := asOwner(seed); err != nil {
		t.Fatalf("seed pg_similarity on PG 16: %v %s", err, out)
	}
}

// verifySimilarityAfterUpgrade confirms pg_similarity, its rows and its
// gin_similarity_ops index survive the in-place upgrade onto PG 18 (w3/m806).
func verifySimilarityAfterUpgrade(t *testing.T, asOwner func(string) (string, error)) {
	t.Helper()
	if got := mustOwner(t, asOwner, `SELECT extversion FROM pg_extension WHERE extname = 'pg_similarity'`); got != "1.0" {
		t.Fatalf("after upgrade: pg_similarity version = %q, want 1.0", got)
	}
	if got := mustOwner(t, asOwner, `SELECT round(lev('kitten', 'sitting')::numeric, 2) || '|' || (SELECT string_agg(w, ',' ORDER BY w) FROM similarity_probe WHERE w ~?? 'kitten sitting')`); got != "0.57|kitten sitting" {
		t.Fatalf("after upgrade: pg_similarity query = %q, want 0.57|kitten sitting", got)
	}
}

const (
	// ownerObjects is a routine of every kind and an operator of the owner's
	// own, in the schema pg_stat_statements is installed and updated in, with
	// a table that depends on one of them.
	ownerObjects = `CREATE FUNCTION public.format(text, name, text) RETURNS text LANGUAGE sql AS 'SELECT $3';
		CREATE FUNCTION public.pick(text, OUT a text, VARIADIC b text[]) LANGUAGE sql AS 'SELECT $1';
		CREATE PROCEDURE public.settle(int, INOUT total int) LANGUAGE sql AS 'SELECT $1';
		CREATE AGGREGATE public.product(int) (SFUNC = int4mul, STYPE = int, INITCOND = '1');
		CREATE OPERATOR public.=== (LEFTARG = int, RIGHTARG = int, FUNCTION = int4eq);
		CREATE TABLE public.formatted (v text DEFAULT public.format('a', 'b', 'c'));`
	ownerObjectsAsFound = `SELECT string_agg(o, ' ' ORDER BY o) FROM (
			SELECT p.oid::regprocedure || '/' || pronamespace::regnamespace || '/' || md5(prosrc) || '/' || coalesce(proacl::text, '') FROM pg_proc p WHERE proowner = current_user::regrole
			UNION ALL SELECT o.oid::regoperator || '/' || oprnamespace::regnamespace FROM pg_operator o WHERE oprowner = current_user::regrole
			UNION ALL SELECT pg_get_expr(adbin, adrelid) FROM pg_attrdef WHERE adrelid = 'public.formatted'::regclass) q(o)`
)

// verifyUpdateKeepsToTheExtensionOnCNPG checks the primary's extension update
// itself (patch 0002) in a database of the owner's. Extension update_probe is
// the test's own, and its update script calls format() and lower() without a
// schema and makes its SECURITY DEFINER function anew. The database has the
// owner's functions of those names in the same schema, which record their
// calls. The update must call pg_catalog's and leave the owner's where they
// were, and leave the SECURITY DEFINER function to the owner, as the
// after-create script does. That script must run under an empty search_path,
// though the update script set another, and a schema of the owner's whose name
// starts as the one the update keeps things in does must stay as it is. ltree,
// to which the owner added a function, must stay at its version, with a log
// line that names the function.
func verifyUpdateKeepsToTheExtensionOnCNPG(t *testing.T, ctx context.Context, cl client.Client, kubeconfig, ns, owner string, asOwner func(string) (string, error)) {
	t.Helper()
	const database, dir = "update_probe", "/var/lib/postgresql/data/update_probe"
	files := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "-i", "pg-1", "-c", "postgres", "--", "sh", "-eu")
	files.Stdin = strings.NewReader(`mkdir -p ` + dir + `/extension ` + dir + `/extwlist/update_probe
cd ` + dir + `
echo "default_version = '2.0'" > extension/update_probe.control
cat > extension/update_probe--1.0.sql <<'SQL'
CREATE FUNCTION probe() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1';
SQL
cat > extension/update_probe--1.0--2.0.sql <<'SQL'
DROP FUNCTION probe();
CREATE FUNCTION probe() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 2';
CREATE TABLE probed AS SELECT format('%s'::text, 'x'::name, 'y'::text) || lower('Z'::name) AS v;
SELECT set_config('search_path', 'public', false);
SQL
cat > extwlist/update_probe/after-create.sql <<'SQL'
ALTER FUNCTION public.probe() OWNER TO "@database_owner@";
CREATE TABLE public.found AS SELECT pg_catalog.current_setting('search_path') AS path;
SQL
`)
	if out, err := files.CombinedOutput(); err != nil {
		t.Fatalf("write extension update_probe: %v %s", err, out)
	}
	mustOwner(t, asOwner, "CREATE DATABASE "+database)
	in := asOwnerIn(asOwner, database)
	mustOwner(t, in, `CREATE TABLE public.calls (function text NOT NULL, superuser bool NOT NULL);
		CREATE FUNCTION public.format(text, name, text) RETURNS text LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.calls VALUES ('format', current_setting('is_superuser')::bool); SELECT 'owner' $$;
		CREATE FUNCTION public.lower(name) RETURNS text LANGUAGE sql SET search_path = pg_catalog AS
			$$ INSERT INTO public.calls VALUES ('lower', current_setting('is_superuser')::bool); SELECT 'owner' $$;
		SELECT format('%s'::text, 'x'::name, 'y'::text) || lower('Z'::name);
		CREATE SCHEMA cnpg_extension_update_0;
		CREATE EXTENSION ltree VERSION '1.2';
		CREATE FUNCTION public.added(int) RETURNS int LANGUAGE sql AS 'SELECT $1';
		ALTER EXTENSION ltree ADD FUNCTION public.added(int);`)
	if out, err := execCNPGSuperuserSQL(kubeconfig, ns, database, `ALTER DATABASE `+database+` SET extension_control_path = '`+dir+`:$system';
		ALTER DATABASE `+database+` SET extwlist.custom_path = '`+dir+`/extwlist';
		\connect
		CREATE EXTENSION update_probe VERSION '1.0' SCHEMA public;
		ALTER FUNCTION public.probe() OWNER TO `+owner); err != nil {
		t.Fatalf("install update_probe 1.0: %v %s", err, out)
	}
	updateExtensionsAgainOnCNPG(t, ctx, cl, kubeconfig, ns, "update-probe")

	for sql, want := range map[string]string{
		"SELECT string_agg(function || '/' || superuser::text, ',' ORDER BY function) FROM public.calls": "format/false,lower/false",
		"SELECT v FROM public.probed": "xz",
		"SELECT public.probe() || '/' || proowner::regrole::text FROM pg_proc WHERE oid = 'public.probe()'::regprocedure":                                            "2/" + owner,
		"SELECT string_agg(oid::regprocedure::text, ' ' ORDER BY proname) FROM pg_proc WHERE proowner = '" + owner + "'::regrole AND proname IN ('format', 'lower')": "format(text,name,text) lower(name)",
		"SELECT string_agg(extname || ' ' || extversion, ', ' ORDER BY extname) FROM pg_extension WHERE extname IN ('ltree', 'update_probe')":                        "ltree 1.2, update_probe 2.0",
		"SELECT string_agg(nspname, ',' ORDER BY nspname) FROM pg_namespace WHERE nspname LIKE 'cnpg%'":                                                              "cnpg_extension_update_0",
		"SELECT path FROM public.found": `""`,
	} {
		if got, err := execCNPGSuperuserSQL(kubeconfig, ns, database, sql); err != nil || got != want {
			t.Errorf("after the update: %s = %q (%v), want %q", sql, got, err, want)
		}
	}
	errorLines := extensionUpgradeLogMessages(readCNPGPrimaryLogs(t, kubeconfig, ns), "error")
	want := fmt.Sprintf(`Could not update extension "ltree" in database %q from 1.2 to 1.3: it holds public.added(integer), which it did not create`, database)
	if !slices.ContainsFunc(errorLines, func(line string) bool { return strings.HasPrefix(line, want) }) {
		t.Errorf("primary extension-upgrade error logs missing %q; got %v", want, errorLines)
	}
}

func mustOwner(t *testing.T, asOwner func(string) (string, error), sql string) string {
	t.Helper()
	out, err := asOwner(sql)
	if err != nil {
		t.Fatalf("%s: %v %q", sql, err, out)
	}
	return out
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
	updateExtensionsAgainOnCNPG(t, ctx, cl, kubeconfig, ns, "extension-failure")

	if ver, err := execCNPGSuperuserSQL(kubeconfig, ns, "extra_db", "SELECT installed_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_trgm'"); err != nil || ver != "1.6" {
		t.Fatalf("failure path: extra_db pg_trgm = %q (%v), want 1.6 (sibling extension must still update)", ver, err)
	}
	if ver, err := execCNPGSuperuserSQL(kubeconfig, ns, "extra_db", "SELECT installed_version FROM pg_catalog.pg_available_extensions WHERE name = 'pg_stat_statements'"); err != nil || ver != "1.10" {
		t.Fatalf("failure path: extra_db pg_stat_statements = %q (%v), want 1.10", ver, err)
	}
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg"}, cluster); err != nil {
		t.Fatal(err)
	}
	if ready, _, _ := unstructured.NestedInt64(cluster.Object, "status", "readyInstances"); ready != 1 {
		t.Fatalf("failure path: cluster readyInstances = %d, want 1", ready)
	}

	primaryLogs := readCNPGPrimaryLogs(t, kubeconfig, ns)
	// update_probe's ltree cannot update either: read extra_db's line.
	var errMsg string
	for _, line := range extensionUpgradeLogMessages(primaryLogs, "error") {
		if strings.Contains(line, `in database "extra_db"`) {
			errMsg = line
		}
	}
	if errMsg == "" {
		t.Fatalf("failure path: expected an extension-upgrade error log line for extra_db; full logs:\n%s", primaryLogs)
	}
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
