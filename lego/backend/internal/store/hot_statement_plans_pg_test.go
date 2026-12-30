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

package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// planNode is the part of EXPLAIN (FORMAT JSON) a plan check reads.
type planNode struct {
	NodeType  string     `json:"Node Type"`
	Relation  string     `json:"Relation Name"`
	Index     string     `json:"Index Name"`
	IndexCond string     `json:"Index Cond"`
	Parent    string     `json:"Parent Relationship"`
	Plans     []planNode `json:"Plans"`
}

func (n planNode) walk(visit func(planNode)) {
	visit(n)
	for _, child := range n.Plans {
		child.walk(visit)
	}
}

// TestPGHotStatementsReadThroughTheirIndexes (w22/m1130): statements that run
// on every model-credential mint, every inventory poll, every build-minutes,
// bandwidth and free-hours sweep, every outbox metrics refresh and quarantine
// pass, every disk meter pass and every usage summary and unmetered-hour
// refresh read their tables through an index, whichever plan Postgres picks,
// and never compile with JIT. On bex-db the ceiling check read all of
// agent_model_usage_events per mint, the inventory check all of
// product_inventory_batches per poll, the sweeps' month sums and the outbox
// metrics all of usage_hourly's hot window (w22/104, w22/105, w22/106), the
// disk meter's cursor all of usage_hourly (w22/109), the quarantine pass every
// pending row to move the few with an expired attempt (w22/110), and the
// coverage reads every workspace's month of evidence or every window of the
// last 49 hours against every stream (w22/107). So does a read of a cron job's
// run lines, which a wrong guess of how many runs touch would have read every
// run fact twice for (w3-routine/341), and of the deploys of a page of a
// service's log (w3-routine/345). A small table makes a
// sequential scan the right choice, so the tables are seeded the way
// production's are skewed and analyzed first: one workspace holds nearly every
// recorded model request, inventory holds weeks of five-minute buckets,
// usage_hourly three months of every service's hourly rows and a few disks',
// and the coverage tables ten days of hourly evidence for every stream in 200
// workspaces and five weeks of a churning workspace's short-lived services,
// with the newest hours written after the analysis. Nor does any of them run a
// subplan once per row, as the bandwidth sweep's attack-window test did. Both
// plan kinds are forced because pgx's cached statements run custom plans five
// times per connection and then the generic plan when it looks cheaper. The
// pool is bex-api's own (NewControlPlanePool).
func TestPGHotStatementsReadThroughTheirIndexes(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := NewControlPlanePool(ctx, uri, 1) // PREPARE and SET belong to one session
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := NewPGStore(pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}

	stamp := time.Now().Format("150405.000000000")
	busy, err := s.CreateTenant(ctx, "plans-busy-"+stamp, PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	quiet, err := s.CreateTenant(ctx, "plans-quiet-"+stamp, PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	// Inventory and usage rows sit in 2001, behind every bucket and month
	// another test reads.
	inventoryFrom := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	coverageWorkspaces := "tea-plans-" + stamp + "-"
	t.Cleanup(func() {
		for _, id := range []string{busy.ID, quiet.ID} {
			_, _ = s.Pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, id)
		}
		_, _ = s.Pool.Exec(ctx, `DELETE FROM tenants WHERE starts_with(id, $1)`, coverageWorkspaces)
		_, _ = s.Pool.Exec(ctx, `DELETE FROM product_inventory_batches WHERE bucket < $1`, inventoryFrom.AddDate(1, 0, 0))
	})

	ceiling := int64(10_000_000)
	root := lineageSession(t, s, busy.ID, "", &ceiling)
	child := lineageSession(t, s, busy.ID, root.ID, &ceiling)
	leaf := lineageSession(t, s, busy.ID, child.ID, nil)
	exec(`INSERT INTO agent_sessions (id, workspace_id, repo, branch, max_spend_microusd)
		SELECT $1 || g, CASE WHEN g <= 40 THEN $2 ELSE $3 END, '', '', 10000000
		FROM generate_series(1, 44) g`, "ags-plans-"+stamp+"-", busy.ID, quiet.ID)
	// 20,000 requests, all but 50 in the busy workspace, spread over its
	// sessions; the quiet workspace's fall on its own four.
	exec(`INSERT INTO agent_model_usage_events (request_id, workspace_id, session_id, model, window_start, price_microusd)
		SELECT $1 || g,
		       CASE WHEN g % 400 = 0 THEN $3 ELSE $2 END,
		       CASE WHEN g % 400 = 0 THEN $4 || (41 + g % 4)
		            WHEN g % 43 = 0 THEN $5 WHEN g % 43 = 1 THEN $6 WHEN g % 43 = 2 THEN $7
		            ELSE $4 || (1 + g % 40) END,
		       'm/a', now(), 100
		FROM generate_series(1, 20000) g`,
		"req-plans-"+stamp+"-", busy.ID, quiet.ID, "ags-plans-"+stamp+"-", root.ID, child.ID, leaf.ID)
	// Every source's five-minute buckets for 42 days.
	exec(`INSERT INTO product_inventory_batches (source, bucket, observed_at, complete)
		SELECT src, $1::timestamptz + g * interval '5 minutes', $1::timestamptz + g * interval '5 minutes', g % 97 <> 0
		FROM unnest(ARRAY['services','postgres','keyvalue','domains']) src, generate_series(0, 12095) g`, inventoryFrom)
	// Three months of hourly rows for 24 services in the two workspaces: each
	// service meters instance, egress and build every hour, and as on bex-db
	// most build hours are zero and some egress hours are. A third of the
	// services run Free, and a Free service spun down for the hour meters a
	// zero. Every row is exported but the newest 51 hours': the two days the
	// 48-hour seal holds back and a short backlog. An exported row keeps its
	// attempt, and three services' backlog is being sent, so as on bex-db
	// nearly every pending row has no attempt. They sit in 2001, below the
	// floor of every other test's outbox read.
	exec(`INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, window_start, quantity, billing_export_state,
		                          billing_export_attempted_at, billing_export_transaction_id)
		SELECT CASE WHEN s % 2 = 0 THEN $2 ELSE $3 END, $4 || s, k,
		       CASE WHEN k <> 'instance_seconds' THEN '' WHEN s % 3 = 0 THEN 'free' ELSE 'starter' END,
		       $1::timestamptz + h * interval '1 hour',
		       CASE k WHEN 'build_seconds' THEN CASE WHEN (s + h) % 23 = 0 THEN 120 ELSE 0 END
		              WHEN 'egress_bytes' THEN CASE WHEN (s + h) % 5 < 2 THEN 0 ELSE 1000 END
		              ELSE CASE WHEN s % 3 = 0 AND (s + h) % 4 = 0 THEN 0 ELSE 3600 END END,
		       CASE WHEN h >= 2183 - 50 THEN 'pending' ELSE 'emitted' END,
		       a.at, CASE WHEN a.at IS NOT NULL THEN $4 || s || '-' || k || '-' || h END
		FROM generate_series(1, 24) s, generate_series(0, 2183) h,
		     unnest(ARRAY['instance_seconds', 'egress_bytes', 'build_seconds']) k,
		     LATERAL (SELECT CASE WHEN h < 2183 - 50 OR (h < 2183 - 47 AND s % 8 = 0)
		                          THEN $1::timestamptz + (h + 49) * interval '1 hour' END AS at) a`,
		inventoryFrom, busy.ID, quiet.ID, "srv-plans-"+stamp+"-")
	// Three of the services have a disk, which the disk meter writes a row
	// for every hour: one usage_hourly row in 25, near bex-db's one in 29.
	exec(`INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, window_start, quantity, billing_export_state)
		SELECT $2, $3 || s, $4, '', $1::timestamptz + h * interval '1 hour', 36000,
		       CASE WHEN h >= 2183 - 50 THEN 'pending' ELSE 'emitted' END
		FROM generate_series(8, 24, 8) s, generate_series(0, 2183) h`,
		inventoryFrom, busy.ID, "srv-plans-"+stamp+"-", UsageKindDiskGBSeconds)
	// Coverage streams for 200 workspaces: the busy one runs 30 services and
	// each other three, and every service meters instance, egress and build. A
	// fifth of the workspaces deleted a service on February 3. Each stream has
	// a health row for every hour of the ten days to February 8 but a few
	// never metered, and a few degraded or unavailable. A churning workspace,
	// like bex-canary's QA runs on bex-db, starts a service every 15 minutes
	// from January 1 and deletes it two hours later, so most of its streams
	// closed before the month. The meters write the hours in order. They sit in
	// 2001, behind every other test's coverage reads.
	coverageFrom := time.Date(2001, 1, 29, 0, 0, 0, 0, time.UTC)
	coverageServices := "srv-plans-cov-" + stamp + "-"
	exec(`INSERT INTO tenants (id, name, plan) SELECT $1 || g, $1 || g, 'pro' FROM generate_series(1, 199) g`, coverageWorkspaces)
	churn := coverageWorkspaces + "199"
	exec(`INSERT INTO usage_source_streams (workspace_id, resource_kind, service_id, kind, source, expected_from, expected_through)
		SELECT ws.id, 'service', $5 || ws.n || '-' || s, k.kind, k.source, $1,
		       CASE WHEN ws.n % 5 = 0 AND s = 1 THEN $1::timestamptz + interval '5 days' END
		FROM unnest(ARRAY[$2::text, $3] || ARRAY(SELECT $4 || g FROM generate_series(1, 198) g)) WITH ORDINALITY AS ws(id, n),
		     generate_series(1, CASE WHEN ws.n = 1 THEN 30 ELSE 3 END) s,
		     (VALUES ('instance_seconds', 'instance'), ('egress_bytes', 'http'), ('build_seconds', 'build')) k(kind, source)`,
		coverageFrom, busy.ID, quiet.ID, coverageWorkspaces, coverageServices)
	exec(`INSERT INTO usage_source_streams (workspace_id, resource_kind, service_id, kind, source, expected_from, expected_through)
		SELECT $2, 'service', $3 || 'churn-' || s, k.kind, k.source,
		       date_trunc('hour', $1::timestamptz + s * interval '15 minutes'),
		       date_trunc('hour', $1::timestamptz + s * interval '15 minutes') + interval '2 hours'
		FROM generate_series(0, 38*24*4 - 1) s,
		     (VALUES ('instance_seconds', 'instance'), ('egress_bytes', 'http'), ('build_seconds', 'build')) k(kind, source)`,
		time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), churn, coverageServices)
	coverageClosed := coverageFrom.Add(240 * time.Hour)
	// The newest 60 hours are written after the tables are analyzed: on bex-db
	// usage_source_health is analyzed once a tenth of it changes, every few
	// days, so the unmetered-hour gauge's 49 hours lie past what the planner
	// has seen.
	coverageHealth := func(from, to time.Time) {
		t.Helper()
		exec(`INSERT INTO usage_source_health (workspace_id, resource_kind, service_id, kind, source, window_start, state)
			SELECT stream.workspace_id, stream.resource_kind, stream.service_id, stream.kind, stream.source, w.at,
			       CASE WHEN n.h % 53 = 0 THEN 'degraded' WHEN n.h % 71 = 0 THEN 'unavailable' ELSE 'healthy' END
			FROM usage_source_streams AS stream,
			     generate_series(greatest(stream.expected_from, $2), least(COALESCE(stream.expected_through, $3), $3) - interval '1 hour',
			                     interval '1 hour') AS w(at),
			     LATERAL (SELECT (extract(epoch FROM w.at - stream.expected_from) / 3600)::int AS h) n
			WHERE starts_with(stream.service_id, $1) AND n.h % 89 <> 1
			ORDER BY w.at`,
			coverageServices, from, to)
	}
	coverageHealth(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC), coverageClosed.Add(-60*time.Hour))
	// A week of a cron job that runs every minute.
	cronFrom := inventoryFrom
	cronJob, err := s.CreateApp(ctx, App{TenantID: busy.ID, Name: "plans-cron", Image: "nginx:1", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO service_event_facts (source_key, app_id, fact_type, at, status)
		SELECT 'cron:' || $2::text || ':job-' || m || f.phase, $2, f.fact_type, $1::timestamptz + (m + f.after) * interval '1 minute', f.status
		FROM generate_series(1, 7*24*60) m,
		     (VALUES (':started', 'cron_job_run_started', 0, ''), (':ended', 'cron_job_run_ended', 1, 'succeeded')) f(phase, fact_type, after, status)`,
		cronFrom, cronJob.ID)
	// A month of a service deployed every four minutes, each with a build.
	deploysFrom := inventoryFrom
	deployed, err := s.CreateApp(ctx, App{TenantID: busy.ID, Name: "plans-deploys", Image: "nginx:1", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO deploys (id, app_id, trigger, image, generation, status, created_at, started_at, finished_at)
		SELECT $3 || m, $2, 'manual', 'nginx:1', m, 'deactivated', c.at, c.at, c.at + interval '50 seconds'
		FROM generate_series(1, 30*24*15) m, LATERAL (SELECT $1::timestamptz + m * interval '4 minutes' AS at) c`,
		deploysFrom, deployed.ID, "dep-plans-"+stamp+"-")
	exec(`INSERT INTO service_event_facts (source_key, app_id, fact_type, at, deploy_id)
		SELECT 'deploy:' || id || $2, app_id, 'build_started', created_at, id FROM deploys WHERE app_id = $1`, deployed.ID, buildStartedKeySuffix)
	exec(`ANALYZE agent_sessions, agent_model_usage_events, product_inventory_batches, usage_hourly, usage_monthly,
		usage_source_streams, usage_source_health, service_event_facts, deploys`)
	coverageHealth(coverageClosed.Add(-60*time.Hour), coverageClosed)
	sweepMonth := literals(inventoryFrom.AddDate(0, 2, 0).Format(time.RFC3339), inventoryFrom.AddDate(0, 2, 19).Format(time.RFC3339))
	// The emitter's outbox metrics an hour after the last seeded window, with
	// production's fast seal for the agent model cost meter and the payment
	// method required: once with the floor at the oldest hour Stripe takes, and
	// once raised three weeks past it, so there are rows below it to count.
	statsNow := inventoryFrom.Add(2184 * time.Hour)
	oldestSendable := statsNow.Add(-billingRepairHorizon)
	outboxStats := func(floor time.Time) string {
		return literals(floor.Format(time.RFC3339), statsNow.Add(-48*time.Hour).Format(time.RFC3339),
			statsNow.Format(time.RFC3339), "true", "{"+UsageKindAgentModelCostMicroUSD+"}",
			statsNow.Add(-65*time.Minute).Format(time.RFC3339), "{}", oldestSendable.Format(time.RFC3339))
	}

	// A usage summary on February 8 reads its month so far, and the
	// unmetered-hour gauge every workspace's last 49 hours.
	workspaceCoverage := func(workspaceID string) string {
		return literals(time.Date(2001, 2, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339),
			coverageClosed.Format(time.RFC3339), workspaceID)
	}
	fleetCoverage := literals(usageSettledBefore(coverageClosed).Format(time.RFC3339), coverageClosed.Format(time.RFC3339))

	const deployWindowTypes = "text, timestamptz, timestamptz, timestamptz, bigint"
	deployWindow := literals(deployed.ID, deploysFrom.AddDate(0, 0, 23).Format(time.RFC3339), deploysFrom.AddDate(0, 0, 30).Format(time.RFC3339)) + ", NULL, 101"

	lastBucket := inventoryFrom.Add(12095 * productInventoryInterval)
	for _, c := range []struct {
		name, types, sql, args string
		// Each lookup's table is read through that index by that column, and
		// never sequentially.
		lookups []indexLookup
		// unsorted statements sort nothing: their caller orders what it needs.
		unsorted bool
		// boundedSubplans, when set, says why a subplan run once per row is
		// bounded in this statement, and lets it pass.
		boundedSubplans string
	}{
		{
			name: "ceiling_headroom", types: "text, text", sql: agentSessionCeilingHeadroomSQL,
			args:    literals(busy.ID, leaf.ID),
			lookups: []indexLookup{{"agent_model_usage_events", "agent_model_usage_events_session_idx", "session_id"}},
		},
		{
			name: "inventory_collected", types: "text, timestamptz", sql: productInventoryCollectedSQL,
			args:    literals("services", lastBucket.Add(-time.Hour).Format(time.RFC3339)),
			lookups: []indexLookup{{"product_inventory_batches", "product_inventory_batches_pkey", "source"}},
		},
		{
			name: "build_minutes_sweep", types: "timestamptz, timestamptz", sql: buildSecondsByWorkspaceSQL,
			args:    sweepMonth,
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_build_seconds_month_idx", "window_start"}},
		},
		{
			name: "bandwidth_sweep", types: "timestamptz, timestamptz", sql: egressBytesByWorkspaceSQL,
			args:    sweepMonth,
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_egress_bytes_month_idx", "window_start"}},
		},
		{
			name: "free_hours_sweep", types: "timestamptz, timestamptz", sql: freeInstanceSecondsByWorkspaceSQL,
			args:    sweepMonth,
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_free_instance_month_idx", "window_start"}},
		},
		{
			name: "outbox_stats", types: "timestamptz, timestamptz, timestamptz, boolean, text[], timestamptz, text[], timestamptz",
			sql: billingExportStatsSQL, args: outboxStats(oldestSendable),
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_billing_pending_idx", "window_start"}},
		},
		{
			name: "outbox_stats_raised_floor", types: "timestamptz, timestamptz, timestamptz, boolean, text[], timestamptz, text[], timestamptz",
			sql: billingExportStatsSQL, args: outboxStats(oldestSendable.Add(21 * 24 * time.Hour)),
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_billing_pending_idx", "window_start"}},
		},
		{
			// Settled export on (w2/m1204): the same index range, with the
			// settled predicate read per row.
			name: "outbox_stats_settled", types: "timestamptz, timestamptz, timestamptz, boolean, text[], timestamptz, text[], timestamptz, timestamptz",
			sql: billingExportStatsQuery("$9"), args: outboxStats(oldestSendable) + ", " + literals(statsNow.Add(-65*time.Minute).Format(time.RFC3339)),
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_billing_pending_idx", "window_start"}},
			boundedSubplans: "settledUsage sits in an OR after the ceiling's test, so only pending rows above the 48h ceiling read it: " +
				"about two days of rows, each one primary-key probe of usage_settled_watermarks or a sandbox meter's workspace index",
		},
		{
			// MAX reads the index backwards from its newest entry, with no
			// condition to look it up by.
			name: "disk_cursor", sql: latestDiskUsageWindowSQL,
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_disk_window_idx", ""}},
		},
		{
			// The emitter's pass quarantines attempts past Stripe's 24-hour
			// window. EXPLAIN without ANALYZE moves nothing.
			name: "quarantine_attempts", types: "timestamptz, timestamptz", sql: quarantineOldUsageAttemptsSQL,
			args:    literals(statsNow.Add(-24*time.Hour).Format(time.RFC3339), statsNow.Format(time.RFC3339)),
			lookups: []indexLookup{{"usage_hourly", "usage_hourly_billing_attempted_idx", "billing_export_attempted_at"}},
		},
		{
			// A workspace that holds most streams, as bex-canary does on bex-db,
			// is rightly read whole when the planner knows it.
			name: "coverage_workspace_streams", types: "timestamptz, timestamptz, text", sql: workspaceUsageCoverageStreamsSQL,
			args:     workspaceCoverage(quiet.ID),
			lookups:  []indexLookup{{"usage_source_streams", "usage_source_streams_workspace_idx", "workspace_id"}},
			unsorted: true,
		},
		{
			name: "coverage_workspace_health", types: "timestamptz, timestamptz, text", sql: workspaceUsageCoverageHealthSQL,
			args:     workspaceCoverage(churn),
			lookups:  []indexLookup{{"usage_source_health", "usage_source_health_workspace_window_idx", "workspace_id"}},
			unsorted: true,
		},
		{
			// Every stream is read, so its table may be read whole.
			name: "coverage_fleet_streams", types: "timestamptz, timestamptz", sql: fleetUsageCoverageStreamsSQL,
			args: fleetCoverage, unsorted: true,
		},
		{
			name: "coverage_fleet_health", types: "timestamptz, timestamptz", sql: fleetUsageCoverageHealthSQL,
			args:     fleetCoverage,
			lookups:  []indexLookup{{"usage_source_health", "usage_source_health_window_idx", "window_start"}},
			unsorted: true,
		},
		{
			// A search of a cron job's log for the runs that failed.
			name: "cron_run_lines", types: "text, timestamptz, timestamptz, bigint, boolean, text[], integer[]", sql: cronRunsBetweenNewestFirst,
			args: literals(cronJob.ID, cronFrom.Format(time.RFC3339), cronFrom.AddDate(0, 0, 7).Format(time.RFC3339), "101", "true", "{succeeded,canceled}", "{}"),
			lookups: []indexLookup{
				{"service_event_facts", "service_event_facts_app_at_idx", "app_id"},
				{"service_event_facts", "service_event_facts_pkey", "source_key"},
			},
			boundedSubplans: "each ending the read keeps looks up its run's start by primary key, and the read stops at its limit of them",
		},
		{
			// The newest page of a service's log, a week of it.
			name: "deploys_in_window", types: deployWindowTypes, sql: deploysLastFinishedFirstSQL, args: deployWindow,
			lookups: []indexLookup{
				{"deploys", "deploys_app_open_idx", "app_id"},
				{"service_event_facts", "service_event_facts_pkey", "source_key"},
			},
			unsorted:        true,
			boundedSubplans: "each deploy of the batch looks up its build by primary key",
		},
		{
			name: "deploys_in_window_forward", types: deployWindowTypes, sql: deploysFirstCreatedFirstSQL, args: deployWindow,
			lookups: []indexLookup{
				{"deploys", "deploys_app_open_idx", "app_id"},
				{"service_event_facts", "service_event_facts_pkey", "source_key"},
			},
			unsorted:        true,
			boundedSubplans: "each deploy of the batch looks up its build by primary key",
		},
	} {
		prepared, executed := c.name, c.name
		if c.types != "" {
			prepared, executed = fmt.Sprintf("%s (%s)", c.name, c.types), fmt.Sprintf("%s (%s)", c.name, c.args)
		}
		exec(fmt.Sprintf(`PREPARE %s AS %s`, prepared, c.sql))
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			exec(`SET plan_cache_mode = ` + mode)
			var raw []byte
			if err := pool.QueryRow(ctx, `EXPLAIN (FORMAT JSON) EXECUTE `+executed).Scan(&raw); err != nil {
				t.Fatalf("%s under %s: %v", c.name, mode, err)
			}
			var explained []struct {
				Plan planNode        `json:"Plan"`
				JIT  json.RawMessage `json:"JIT"`
			}
			if err := json.Unmarshal(raw, &explained); err != nil || len(explained) != 1 {
				t.Fatalf("%s under %s: unreadable plan %s (%v)", c.name, mode, raw, err)
			}
			indexed := map[indexLookup]bool{}
			explained[0].Plan.walk(func(n planNode) {
				for _, l := range c.lookups {
					if n.NodeType == "Seq Scan" && n.Relation == l.table {
						t.Errorf("%s under %s reads all of %s:\n%s", c.name, mode, l.table, raw)
					}
					if n.Index == l.index && strings.Contains(n.IndexCond, l.column) {
						indexed[l] = true
					}
				}
				if n.Parent == "SubPlan" && c.boundedSubplans == "" {
					t.Errorf("%s under %s runs a subplan once per row:\n%s", c.name, mode, raw)
				}
				if c.unsorted && strings.HasSuffix(n.NodeType, "Sort") {
					t.Errorf("%s under %s sorts its rows:\n%s", c.name, mode, raw)
				}
			})
			for _, l := range c.lookups {
				switch {
				case indexed[l]:
				case l.column == "":
					t.Errorf("%s under %s does not read %s:\n%s", c.name, mode, l.index, raw)
				default:
					t.Errorf("%s under %s does not look up %s by %s:\n%s", c.name, mode, l.index, l.column, raw)
				}
			}
			if explained[0].JIT != nil {
				t.Errorf("%s under %s compiles with JIT: %s", c.name, mode, explained[0].JIT)
			}
		}
	}
}

// indexLookup is a table a statement reads through index by column, or
// through index at all when column is empty.
type indexLookup struct{ table, index, column string }

// literals quotes each value as an SQL string literal for EXECUTE's arguments.
func literals(values ...string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return strings.Join(quoted, ", ")
}
