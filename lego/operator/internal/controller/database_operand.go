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
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// bexOperandImages are the published bex managed-Postgres operand images
// (ADR092 D1: deploy/pg-operand, .github/workflows/pg-operand-image.yml),
// adopted per major by a reviewed commit (ADR060 D7). A major listed here
// serves and exports from this image instead of cnpgExportImages' upstream
// one, and its clusters get the extension allowlist (pgExtensionParameters).
// Adopting a digest restarts every managed cluster of that major once, which
// runs off-peak with health checks and a recorded rollback (ADR092 D4).
//
// Adopted 2026-11-23 (w21/m584): pg-operand-image.yml run 45254127793 gated
// each digest on arm64 and natively on amd64, with TimescaleDB held out of
// the allowlist. The rollback is this map emptied, which returns every major
// to cnpgExportImages and its upstream projection (one more restart). A
// re-adoption after it moves each cluster as the first adoption should have,
// with no pod deleted by hand (holdConnectionPreload).
//
// 16, 17 and 18 re-adopted 2026-11-27 (w3/m702) from pg-operand-image.yml run
// 45989504801 (a884bdf1a0), gated on both architectures: pg_duckdb.so finds
// libduckdb.so beside itself ($ORIGIN), so CloudNativePG's major-upgrade copy
// of a 16 or 17 source starts on the target's image. 18 moves with them so no
// source runs an extension library newer than its target's (that run's PGDG
// packages are newer than the 2026-11-23 18's: pg_partman 5.5.1 for 5.5.0).
// 13-15 carry no pg_duckdb and keep their digests.
//
// 19 adopted 2026-12-03 (w3/m748) from pg-operand-image.yml run 47182854656
// (818bc30a95), gated on both architectures: PostgreSQL 19.0 with the
// extensions 18 admits less pg_duckdb, and no TimescaleDB (ADR092 D1). No
// cluster ran 19 before bex-api offered it, so this adoption restarts none.
//
// 13-19 re-adopted 2026-12-04 (w8/421) from pg-operand-image.yml run
// 47467103871 (52df93d108), gated on both architectures: the owner's
// after-create grants name the schema the extension is installed in, so a
// CREATE EXTENSION IF NOT EXISTS that skips the create no longer fails, and a
// PostGIS that CASCADE installs gets its grant too. 16-19 carry the same
// packages as the digests they replace; 13-15 move to newer Debian revisions,
// and 14-15 to pg_partman 5.5.1, what 16+ carry. Every managed cluster
// restarts once. The rollback is this map as of 52df93d108 (one more restart).
// 16, 17 and 18 re-adopted 2026-12-06 (w3/m806) from pg-operand-image.yml run
// 47655330459 (be5cdbda37), gated on both architectures: each adds PGDG's
// postgresql-<major>-similarity=1.0-9.pgdg12+2 with every other package
// unchanged (owner_restore_pg_similarity=PASS on arm64 and amd64). 13-15
// already carry pg_similarity and 19 stays without it (ADR092 D1), so those
// four keep their 52df93d108 digests and do not restart. Every managed cluster
// on 16-18 restarts once (no preload hold). Rollback: the 52df93d108 digests
// for 16 (c6d29b90…), 17 (a043bb86…) and 18 (574b6a00…), one more restart.
//
// 16, 17 and 18 re-adopted 2026-12-06 (w3/m808) from pg-operand-image.yml run
// 47673977198 (87830964c5), gated on both architectures: rewrites the three
// non-LOCAL search_path statements in pg_duckdb--1.0.0.sql to SET LOCAL so
// CREATE EXTENSION pg_duckdb preserves the caller's search_path across the
// rest of the transaction and after COMMIT. 13-15 and 19 carry no pg_duckdb
// and keep their 52df93d108 digests so they do not restart. Every managed
// cluster on 16-18 restarts once (no preload hold). Rollback: the be5cdbda37
// digests for 16 (7aee678c…), 17 (da945563…) and 18 (44751711…), one more
// restart.
//
// 19's recipe carries pg_duckdb v1.2.3 from 2026-12-20 (w3-routine/m834), but
// its digest below is still 52df93d108's, built without the library, so its
// clusters keep their projection (operandsWithoutPgDuckdb) until a 19 digest
// built from that recipe is adopted.
//
// 16, 17 and 18 re-adopted 2026-12-20 (w8-routine/236) from
// pg-operand-image.yml run 50735910875 (f52e1cb7cf), gated on both architectures
// with pg_stat_statements.track = all: pg_duckdb v1.2.3 keeps a DuckDB scan's
// query text alive for pg_stat_statements (duckdb/pg_duckdb#1153) and plans
// its Postgres scans through planner(), so they no longer segfault next to
// TimescaleDB (#845). PostGIS and pg_similarity move to newer Debian revisions
// of the same versions. 13-15 and 19 keep their 52df93d108 digests and do not
// restart. Every managed cluster on 16-18 restarts once (no preload hold).
// Rollback: the 87830964c5 digests for 16 (d2db88f2…), 17 (8f35b567…) and 18
// (1ce647f9…), one more restart.
var bexOperandImages = map[string]string{
	"13": "ghcr.io/bex-co/bex-operator:13.22-postgres-52df93d1087dec67597457057e6865e3723c15ab@sha256:22cd1c153bbc5fa8b8ff6f1f21528a98f7e079092e07881255500662e44f8181",
	"14": "ghcr.io/bex-co/bex-operator:14.25-postgres-52df93d1087dec67597457057e6865e3723c15ab@sha256:ca387e66e53b2341e2ce2b853d5dc023324a483407c906c417355f996c3e34b4",
	"15": "ghcr.io/bex-co/bex-operator:15.20-postgres-52df93d1087dec67597457057e6865e3723c15ab@sha256:eff50cbf7fbc9339632007ee0cf88b9419c7e6a62b8e52e14bc880c2ba26ab25",
	"16": "ghcr.io/bex-co/bex-operator:16.16-postgres-f52e1cb7cf038c36aa954bcbd0a656e6a4b6adf8@sha256:1ecfff5cdc294801e94091d47c0d8c0b2f9e5794eda9b73667df6bda4546f38b",
	"17": "ghcr.io/bex-co/bex-operator:17.12-postgres-f52e1cb7cf038c36aa954bcbd0a656e6a4b6adf8@sha256:ab9e9a71b5eef857514e3736c2d50364d973afeeb8e666e4ed01671e59442edc",
	"18": "ghcr.io/bex-co/bex-operator:18.7-postgres-f52e1cb7cf038c36aa954bcbd0a656e6a4b6adf8@sha256:f86e57c02b136aaf118956fdeef539abf55cbfd0a92f76b94c861eb0729257b3",
	"19": "ghcr.io/bex-co/bex-operator:19.0-postgres-52df93d1087dec67597457057e6865e3723c15ab@sha256:081e9a99dc1d05905a7f4f9c6539444e23821365ec2734b878ed2142b3094171",
}

const (
	postgresDisabled = "false"
	postgresEnabled  = "true"
)

// bexOperandRepository is where pg-operand-image.yml publishes every bex
// operand, tagged <major>.<minor>-postgres-<commit>. The same repository also
// holds the operator and bex's CloudNativePG build, under other tags.
const bexOperandRepository = "ghcr.io/bex-co/bex-operator:"

// connectionPreload is the one operand setting a running server applies to
// each new connection after a reload, with no restart: it loads pgextwlist
// into every backend.
const connectionPreload = "local_preload_libraries"

// operandPreloadRequeue polls a Cluster whose connection preload is held
// while its instances roll onto a bex operand, about the pace of that roll.
const operandPreloadRequeue = 10 * time.Second

// carriesPgextwlist reports whether a postgres image is a bex operand, which
// ships pgextwlist in $libdir/plugins: the adopted digest, or an earlier one
// that a cluster still runs while it rolls onto a newer one. CloudNativePG's
// upstream images have no pgextwlist.
func carriesPgextwlist(image string) bool {
	tag, ok := strings.CutPrefix(image, bexOperandRepository)
	return ok && strings.Contains(tag, "-postgres-")
}

// holdConnectionPreload removes local_preload_libraries from a Cluster spec
// while any instance of the Cluster still runs an image without pgextwlist,
// and reports whether it did (w21/125, ADR092 D4). PostgreSQL applies the
// setting at the next connection without a restart, so CloudNativePG's reload
// of a spec that moved onto a bex operand and named pgextwlist in one update
// made the instance still on the upstream image refuse every new backend, its
// instance manager's status probe included, and CloudNativePG then never
// rolled the Pod. Everything else the operand adds is a placeholder until its
// library loads, or waits for a restart, and the roll onto the new image is
// that restart. So a Cluster moves onto the operand with one restart, and the
// preload follows by reload once no instance runs another image. A Cluster
// with no instance Pods (new, or hibernated) keeps it, because CloudNativePG
// creates each Pod from the Cluster's current image. A finished Pod runs
// nothing and is not counted.
func (r *DatabaseReconciler) holdConnectionPreload(ctx context.Context, cluster *unstructured.Unstructured, spec map[string]any) (bool, error) {
	postgresql, _ := spec["postgresql"].(map[string]any)
	parameters, _ := postgresql["parameters"].(map[string]any)
	if _, set := parameters[connectionPreload]; !set {
		return false, nil
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(cluster.GetNamespace()), client.MatchingLabels{
		cnpgClusterLabel: cluster.GetName(), cnpgPodRoleLabel: cnpgPodRoleInstance,
	}); err != nil {
		return false, fmt.Errorf("list CloudNativePG instances of %s: %w", cluster.GetName(), err)
	}
	for i := range pods.Items {
		pod := &pods.Items[i]
		if pod.Status.Phase == corev1.PodSucceeded || pod.Status.Phase == corev1.PodFailed {
			continue
		}
		if c := postgresContainer(pod); c == nil || !carriesPgextwlist(c.Image) {
			delete(parameters, connectionPreload)
			return true, nil
		}
	}
	return false, nil
}

// preloadRequeue is how soon to look again at a Cluster whose connection
// preload holdConnectionPreload held: nothing watches its Pods.
func preloadRequeue(held bool) time.Duration {
	if held {
		return operandPreloadRequeue
	}
	return 0
}

// pgExtensionAllowlist is the extwlist.extensions value per major: the
// non-trusted extensions a database owner may CREATE EXTENSION, as Render
// documents them (render.com/docs/postgresql-extensions), that passed their
// own ADR092 D3 gate on that major. DuckDB access and per-connection
// resources are projected with the owner and plan below.
// deploy/pg-operand/matrix.json "admitted" carries the same lists for the
// image gate, which fails when an admitted extension fails or a passing one
// is left out; TestPGExtensionAllowlistMatchesTheImageGate keeps them equal.
var pgExtensionAllowlist = map[string][]string{
	"13": admittedExtensions(13), "14": admittedExtensions(14), "15": admittedExtensions(15),
	"16": admittedExtensions(16), "17": admittedExtensions(17), "18": admittedExtensions(18),
	"19": admittedExtensions(19),
}

// admittedExtensions applies Render's per-major restrictions to the
// extensions the image carries, less those whose gate failed. TimescaleDB is
// carried and preloaded on 13-18 but held out: its ordinary owner cannot run
// timescaledb_pre_restore() ("permission denied to set parameter
// timescaledb.restoring"), so property 5 fails on every major. The 19 image
// carries none (carriesTimescaledb), as Render offers none there. Admitting an
// extension later is a reload of extwlist.extensions, never a restart
// (ADR092 D3, D4). pgvector comes with CNPG's base image and is not trusted,
// so the owner creates and drops it through this list, as Render documents
// (`CREATE EXTENSION vector;`), and a new database gets none preinstalled
// (reconcileApplicationDatabase, w21/m586).
func admittedExtensions(major int) []string {
	list := []string{"postgis", "postgis_raster", "postgis_topology", "postgis_tiger_geocoder"}
	if major >= 14 {
		list = append(list, "pg_partman")
	}
	list = append(list, "pg_ivm")
	// PGDG publishes postgresql-{13..18}-similarity; 19 has no PGDG package yet
	// (eulerto/pg_similarity#44) and upstream master fails its test5 regression
	// suite (eulerto/pg_similarity#47), so 19 stays out until fixed (ADR092 D1).
	if major <= 18 {
		list = append(list, "pg_similarity")
	}
	if carriesPgDuckdb(strconv.Itoa(major)) {
		list = append(list, "pg_duckdb")
	}
	if major >= 16 {
		list = append(list, "pg_repack")
	}
	list = append(list, "vector")
	return append(list, untrustedContribExtensions(major)...)
}

// untrustedContribExtensions are the modules on Render's list that the base
// image already carries but PostgreSQL does not mark trusted, on the majors
// where they exist: pg_surgery from 14, adminpack until 16 and old_snapshot on
// 14-16 (PostgreSQL 17 removed both). Each is admitted with PostgreSQL's own
// grants unchanged, so a superuser-only function stays superuser-only (ADR092
// D1, w21/m585). pg_stat_statements is also what CloudNativePG creates as the
// superuser in every database for query insights (pg_stat_statements.track);
// admitting it is what lets the owner's restore of its own export run the
// dump's COMMENT ON EXTENSION pg_stat_statements, and the owner drop it and run
// Render's CREATE EXTENSION pg_stat_statements (w21/124).
func untrustedContribExtensions(major int) []string {
	list := []string{"amcheck", "autoinc", "bloom", "dblink", "dict_xsyn", "earthdistance", "file_fdw",
		"insert_username", "intagg", "moddatetime", "pageinspect", "pg_buffercache", "pg_freespacemap", "pg_prewarm",
		"pg_stat_statements"}
	if major >= 14 {
		list = append(list, "pg_surgery")
	}
	list = append(list, "pg_visibility", "pgaudit", "pgrowlocks", "pgstattuple", "refint", "sslinfo", "xml2")
	if major <= 16 {
		list = append(list, "adminpack")
	}
	if major >= 14 && major <= 16 {
		list = append(list, "old_snapshot")
	}
	return list
}

// pgExtensionPreloadLibraries join pg_stat_statements in
// shared_preload_libraries on a bex operand: every library the image carries
// that must be preloaded, whether or not its extension is admitted yet, so a
// later admission needs no restart. pg_partman_bgw is deliberately absent:
// Render runs pg_partman without its background worker.
func pgExtensionPreloadLibraries(version string) []any {
	var libraries []any
	if carriesTimescaledb(version) {
		libraries = append(libraries, "timescaledb")
	}
	// pg_ivm's preload is required for maintenance even in sessions that did
	// not themselves CREATE EXTENSION. pgextwlist remains a local preload.
	libraries = append(libraries, "pg_ivm")
	if carriesPgDuckdb(version) {
		libraries = append(libraries, "pg_duckdb")
	}
	// pgaudit refuses to load from anywhere but shared_preload_libraries. It
	// is listed here rather than enabled through CloudNativePG's pgaudit.*
	// parameters, which would also CREATE EXTENSION pgaudit in every database
	// (ADR092 D2).
	return append(libraries, "pgaudit")
}

// carriesPgDuckdb reports whether a major's operand recipe carries pg_duckdb,
// which Render offers on 16 and later. 19 carries v1.2.3, the first build for
// PostgreSQL 19 whose DuckDB scans leave pg_stat_statements' texts readable
// under pg_stat_statements.track = all (duckdb/pg_duckdb#1153; w3-routine/m834,
// ADR092 D1 § PostgreSQL 19). A digest adopted before its recipe carried the
// library does not serve it (servesPgDuckdb).
func carriesPgDuckdb(major string) bool {
	n, _ := strconv.Atoi(major)
	return n >= 16
}

// operandsWithoutPgDuckdb are adopted operand digests built before their
// major's recipe carried pg_duckdb: 19's from 52df93d108 (w8/421), which has
// no pg_duckdb.so. A server does not start with a preload it cannot find, so
// a Cluster served by one keeps the projection it had before the recipe
// changed (withoutPgDuckdb), and nothing restarts or reloads until a digest
// that carries the library is adopted. That adoption (w3-routine/m834/t003)
// lifts the hold by itself and deletes this list, servesPgDuckdb and
// withoutPgDuckdb with it.
var operandsWithoutPgDuckdb = []string{
	"ghcr.io/bex-co/bex-operator:19.0-postgres-52df93d1087dec67597457057e6865e3723c15ab@sha256:081e9a99dc1d05905a7f4f9c6539444e23821365ec2734b878ed2142b3094171",
}

// servesPgDuckdb reports whether a Cluster whose extension settings are
// major's operand gets pg_duckdb: the recipe carries it, and the adopted
// digest was built from that recipe.
func servesPgDuckdb(major string) bool {
	return carriesPgDuckdb(major) && !slices.Contains(operandsWithoutPgDuckdb, bexOperandImages[major])
}

// operandExtensionSettings are the settings and the preloads (after
// pg_stat_statements) of a Cluster whose extension settings are major's bex
// operand: the recipe's (pgExtensionParameters, pgExtensionPreloadLibraries),
// less pg_duckdb on a digest built without it (servesPgDuckdb), and with
// pgUpgradeMixedTransactions while a major upgrade from a source that serves
// pg_duckdb is pending.
func operandExtensionSettings(p clusterParams, major string) (map[string]any, []any) {
	recipe := p
	recipe.version = major
	parameters := pgExtensionParameters(recipe)
	preload := pgExtensionPreloadLibraries(major)
	if !servesPgDuckdb(major) {
		return parameters, withoutPgDuckdb(parameters, preload)
	}
	if _, pending := pendingUpgradeSource(p); pending {
		parameters[pgUpgradeMixedTransactions] = postgresEnabled
	}
	return parameters, preload
}

// withoutPgDuckdb takes pg_duckdb out of an operand's settings and preloads:
// its allowlist entry, its duckdb.* settings and its shared_preload_libraries
// entry. It returns the preloads.
func withoutPgDuckdb(parameters map[string]any, preload []any) []any {
	maps.DeleteFunc(parameters, func(name string, _ any) bool { return strings.HasPrefix(name, "duckdb.") })
	allowlist, _ := parameters["extwlist.extensions"].(string)
	parameters["extwlist.extensions"] = strings.Join(slices.DeleteFunc(strings.Split(allowlist, ","),
		func(name string) bool { return name == "pg_duckdb" }), ",")
	return slices.DeleteFunc(preload, func(library any) bool { return library == "pg_duckdb" })
}

// carriesTimescaledb reports whether a major's operand carries TimescaleDB,
// and so preloads it. The 19 operand does not: PGDG builds no TimescaleDB for
// PostgreSQL 19, and Render's extension table says "Currently not available
// for PostgreSQL 19" (read 2026-12-03, w3/m748). A server does not start with
// a preload it cannot find, so the library and its settings stay off there.
// Carrying it later is a new digest and a restart, not a reload (ADR092 D4).
func carriesTimescaledb(major string) bool {
	return major != "19"
}

// pgUpgradeMixedTransactions lets pg_upgrade restore a database that has
// pg_duckdb installed (w3/m702). pg_restore re-creates the extension's
// sequences and views before its table access method, so pg_duckdb 1.1.1
// takes them for DuckDB tables and refuses the restore's transaction as a
// mixed write ("Writing to DuckDB and Postgres tables in the same transaction
// block is not supported", duckdb/pg_duckdb#1074, still open at v1.2.3). The
// setting is PGC_USERSET, so any role can already set it for its own session;
// the Cluster carries it only while an upgrade is pending, which is when the
// upgrade Job writes the new server's configuration, and drops it with the
// target's own settings before the target's instance starts.
const pgUpgradeMixedTransactions = "duckdb.unsafe_allow_mixed_transactions"

func managedExtensionParameter(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == "local_preload_libraries" || name == "session_preload_libraries" || name == "output_plugin_libraries" ||
		strings.HasPrefix(name, "extwlist.") || strings.HasPrefix(name, "timescaledb.") || strings.HasPrefix(name, "duckdb.")
}

// cnpgOperandImage resolves the serving image for a major and whether it is a
// bex operand carrying the extensions. Unknown and empty majors resolve to ""
// so the caller leaves CNPG's own default in place.
func cnpgOperandImage(version string) (image string, bexOperand bool) {
	if image, ok := bexOperandImages[version]; ok {
		return image, true
	}
	return cnpgExportImages[version], false
}

func effectivePostgresVersion(spec, observed string, creating bool) string {
	version := cmp.Or(spec, observed)
	if version == "" && creating {
		version = appv1alpha1.DefaultPostgresVersion
	}
	return version
}

func adoptedOperandMajor(image string) string {
	for major, adopted := range bexOperandImages {
		if adopted != "" && adopted == image {
			return major
		}
	}
	return ""
}

// unversionedOperandImage resolves the serving image for a Database with no
// spec.version. Such a cluster runs CNPG's own default image. It moves onto a
// bex operand only for the major it is known to run: status.currentVersion,
// or CNPG's default major while the Cluster is first created. Then it gets the
// same single restart as every other cluster of that major (ADR092 D4). An
// existing cluster whose major is not yet observed is left alone, because a
// wrong-major image would ask CNPG for a major upgrade. "" leaves CNPG's
// default in place.
func unversionedOperandImage(running string, creating bool) (image, major string) {
	major = effectivePostgresVersion("", running, creating)
	if major == "" {
		return "", ""
	}
	return bexOperandImages[major], major
}

// pgExtensionParameters are the postgresql.conf settings that make a bex
// operand's allowlist work (ADR092 D3). They are the platform's, applied after
// the tenant's parameters so none can be overridden: pgextwlist's GUCs are
// superuser-only inside the server, and here they are never tenant-supplied.
func pgExtensionParameters(p clusterParams) map[string]any {
	parameters := map[string]any{
		// local_preload_libraries loads pgextwlist into every session from
		// $libdir/plugins. The reconcile holds it back while an instance
		// still runs an image without it (holdConnectionPreload).
		connectionPreload:                     "pgextwlist",
		"extwlist.extensions":                 strings.Join(pgExtensionAllowlist[p.version], ","),
		"extwlist.restrict_to_database_owner": "on",
		// The image's after-create grants that let the owner use what an
		// extension created as the bootstrap superuser.
		"extwlist.custom_path": "/usr/share/bex/extwlist",
	}
	if carriesTimescaledb(p.version) {
		// Render excludes TimescaleDB's Community features. The image carries
		// no TSL module either; this keeps the server's own refusal explicit.
		parameters["timescaledb.license"] = "apache"
		parameters["timescaledb.telemetry_level"] = "off"
	}
	// wal2json is the logical-decoding output plugin Render lists. The minor
	// releases the 14-19 bases carry refuse any plugin a slot names that is
	// not in output_plugin_libraries (default "pgoutput, test_decoding";
	// postgres/postgres 4e1252ee56). PostgreSQL 13 has no such setting, and
	// an unknown one would stop its server.
	if p.version != "13" {
		parameters["output_plugin_libraries"] = "pgoutput,test_decoding,wal2json"
	}
	// Sized from the plan's RAM, as Render's 64 MB shared_buffers on a
	// basic_256mb is, not from the larger container a 256 MB plan runs in
	// (w6/m1156).
	memory := resource.MustParse(p.plan.Memory)
	memoryMB := memory.Value() / (1024 * 1024)
	// Leave headroom for the mandatory preloads in the 256Mi Free instance.
	// Preserve explicit user buffer tuning, including canonicalized names.
	buffers := false
	for name := range p.parameters {
		buffers = buffers || strings.EqualFold(strings.TrimSpace(name), "shared_buffers")
	}
	if !buffers {
		parameters["shared_buffers"] = strconv.FormatInt(max(16, memoryMB/4), 10) + "MB"
	}
	if carriesPgDuckdb(p.version) {
		// Execution uses the existing owner directly; no privilege-proxy role
		// or extra memberships. Other roles need normal owner authorization.
		if !appv1alpha1.ReservedPostgresRole(p.owner) {
			parameters["duckdb.postgres_role"] = p.owner
		}
		parameters["duckdb.max_memory"] = strconv.FormatInt(max(1, memoryMB/8), 10)
		parameters["duckdb.threads"] = "1"
		parameters["duckdb.enable_external_access"] = postgresDisabled
		parameters["duckdb.autoinstall_known_extensions"] = postgresDisabled
		parameters["duckdb.autoload_known_extensions"] = postgresDisabled
	}
	return parameters
}
