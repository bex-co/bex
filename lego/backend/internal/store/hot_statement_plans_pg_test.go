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

	"github.com/jackc/pgx/v5/pgxpool"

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
// bandwidth and free-hours sweep and every outbox metrics refresh read their
// table through an index, whichever plan Postgres picks, and never compile
// with JIT. On bex-db the ceiling check read all of agent_model_usage_events
// per mint, the inventory check all of product_inventory_batches per poll, and
// the sweeps' month sums and the outbox metrics all of usage_hourly's hot
// window (w22/104, w22/105, w22/106). A small table makes a
// sequential scan the right choice, so the tables are seeded the way
// production's are skewed and analyzed first: one workspace holds nearly every
// recorded model request, inventory holds weeks of five-minute buckets, and
// usage_hourly three months of every service's hourly rows. Nor does any of
// them run a subplan once per row, as the bandwidth sweep's attack-window test
// did. Both plan kinds are forced because pgx's cached statements run custom
// plans five times per connection and then the generic plan when it looks
// cheaper. The pool is bex-api's own (ControlPlanePoolConfig).
func TestPGHotStatementsReadThroughTheirIndexes(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := Migrate(uri); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	cfg, err := ControlPlanePoolConfig(uri)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1 // PREPARE and SET belong to one session
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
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
	t.Cleanup(func() {
		for _, id := range []string{busy.ID, quiet.ID} {
			_, _ = s.Pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, id)
		}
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
	// 48-hour seal holds back and a short backlog. They sit in 2001, below the
	// floor of every other test's outbox read.
	exec(`INSERT INTO usage_hourly (workspace_id, service_id, kind, tier, window_start, quantity, billing_export_state)
		SELECT CASE WHEN s % 2 = 0 THEN $2 ELSE $3 END, $4 || s, k,
		       CASE WHEN k <> 'instance_seconds' THEN '' WHEN s % 3 = 0 THEN 'free' ELSE 'starter' END,
		       $1::timestamptz + h * interval '1 hour',
		       CASE k WHEN 'build_seconds' THEN CASE WHEN (s + h) % 23 = 0 THEN 120 ELSE 0 END
		              WHEN 'egress_bytes' THEN CASE WHEN (s + h) % 5 < 2 THEN 0 ELSE 1000 END
		              ELSE CASE WHEN s % 3 = 0 AND (s + h) % 4 = 0 THEN 0 ELSE 3600 END END,
		       CASE WHEN h >= 2183 - 50 THEN 'pending' ELSE 'emitted' END
		FROM generate_series(1, 24) s, generate_series(0, 2183) h,
		     unnest(ARRAY['instance_seconds', 'egress_bytes', 'build_seconds']) k`,
		inventoryFrom, busy.ID, quiet.ID, "srv-plans-"+stamp+"-")
	exec(`ANALYZE agent_sessions, agent_model_usage_events, product_inventory_batches, usage_hourly, usage_monthly`)
	sweepMonth := literals(inventoryFrom.AddDate(0, 2, 0).Format(time.RFC3339), inventoryFrom.AddDate(0, 2, 19).Format(time.RFC3339))
	// The emitter's outbox metrics an hour after the last seeded window, with
	// production's fast seal for the agent model cost meter and the payment
	// method required.
	statsNow := inventoryFrom.Add(2184 * time.Hour)
	outboxStats := literals(statsNow.Add(-34*24*time.Hour).Format(time.RFC3339), statsNow.Add(-48*time.Hour).Format(time.RFC3339),
		statsNow.Format(time.RFC3339), "true", "{"+UsageKindAgentModelCostMicroUSD+"}",
		statsNow.Add(-65*time.Minute).Format(time.RFC3339), "{}")

	lastBucket := inventoryFrom.Add(12095 * productInventoryInterval)
	for _, c := range []struct {
		name, types, sql, args string
		table, index, column   string
	}{
		{
			name: "ceiling_headroom", types: "text, text", sql: agentSessionCeilingHeadroomSQL,
			args:  literals(busy.ID, leaf.ID),
			table: "agent_model_usage_events", index: "agent_model_usage_events_session_idx", column: "session_id",
		},
		{
			name: "inventory_collected", types: "text, timestamptz", sql: productInventoryCollectedSQL,
			args:  literals("services", lastBucket.Add(-time.Hour).Format(time.RFC3339)),
			table: "product_inventory_batches", index: "product_inventory_batches_pkey", column: "source",
		},
		{
			name: "build_minutes_sweep", types: "timestamptz, timestamptz", sql: buildSecondsByWorkspaceSQL,
			args:  sweepMonth,
			table: "usage_hourly", index: "usage_hourly_build_seconds_month_idx", column: "window_start",
		},
		{
			name: "bandwidth_sweep", types: "timestamptz, timestamptz", sql: egressBytesByWorkspaceSQL,
			args:  sweepMonth,
			table: "usage_hourly", index: "usage_hourly_egress_bytes_month_idx", column: "window_start",
		},
		{
			name: "free_hours_sweep", types: "timestamptz, timestamptz", sql: freeInstanceSecondsByWorkspaceSQL,
			args:  sweepMonth,
			table: "usage_hourly", index: "usage_hourly_free_instance_month_idx", column: "window_start",
		},
		{
			name: "outbox_stats", types: "timestamptz, timestamptz, timestamptz, boolean, text[], timestamptz, text[]",
			sql: billingExportStatsSQL, args: outboxStats,
			table: "usage_hourly", index: "usage_hourly_billing_pending_idx", column: "window_start",
		},
	} {
		exec(fmt.Sprintf(`PREPARE %s (%s) AS %s`, c.name, c.types, c.sql))
		for _, mode := range []string{"force_custom_plan", "force_generic_plan"} {
			exec(`SET plan_cache_mode = ` + mode)
			var raw []byte
			if err := pool.QueryRow(ctx, fmt.Sprintf(`EXPLAIN (FORMAT JSON) EXECUTE %s (%s)`, c.name, c.args)).Scan(&raw); err != nil {
				t.Fatalf("%s under %s: %v", c.name, mode, err)
			}
			var explained []struct {
				Plan planNode        `json:"Plan"`
				JIT  json.RawMessage `json:"JIT"`
			}
			if err := json.Unmarshal(raw, &explained); err != nil || len(explained) != 1 {
				t.Fatalf("%s under %s: unreadable plan %s (%v)", c.name, mode, raw, err)
			}
			indexed := false
			explained[0].Plan.walk(func(n planNode) {
				if n.NodeType == "Seq Scan" && n.Relation == c.table {
					t.Errorf("%s under %s reads all of %s:\n%s", c.name, mode, c.table, raw)
				}
				if n.Parent == "SubPlan" {
					t.Errorf("%s under %s runs a subplan once per row:\n%s", c.name, mode, raw)
				}
				if n.Index == c.index && strings.Contains(n.IndexCond, c.column) {
					indexed = true
				}
			})
			if !indexed {
				t.Errorf("%s under %s does not look up %s by %s:\n%s", c.name, mode, c.index, c.column, raw)
			}
			if explained[0].JIT != nil {
				t.Errorf("%s under %s compiles with JIT: %s", c.name, mode, explained[0].JIT)
			}
		}
	}
}

// literals quotes each value as an SQL string literal for EXECUTE's arguments.
func literals(values ...string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return strings.Join(quoted, ", ")
}
