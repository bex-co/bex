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
	"maps"
	"slices"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// w6/287: Render's "you can't connect to a HA database's standby instance".
// No workspace pod reaches an HA Postgres's standby, whatever its
// environment, while the standby keeps its replication and the primary its
// isolation check.

const (
	postgresPort   = 5432
	cnpgStatusPort = 8000
	poolerPort     = 6432
)

// instance is a CNPG instance pod of cluster in env ("" for none), as CNPG and
// the operator label it.
func instance(cluster, env, role string) map[string]string {
	pod := map[string]string{
		core.PodLabelCNPGCluster: cluster, "cnpg.io/podRole": "instance",
		core.PodLabelCNPGInstanceRole: role,
	}
	if env != "" {
		pod[core.LabelEnvironment] = env
	}
	return pod
}

func TestHAStandbyIsOutsideEveryPrivateNetwork(t *testing.T) {
	bothConverges(t, testHAStandbyIsOutsideEveryPrivateNetwork)
}

func testHAStandbyIsOutsideEveryPrivateNetwork(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.ensure(t)

	app := map[string]string{core.LabelEnvironment: "evm-open"}
	primary := instance("dpg-x", "evm-open", core.CNPGPrimaryRole)
	standby := instance("dpg-x", "evm-open", core.CNPGReplicaRole)
	// A read replica's one instance is its replica cluster's designated
	// primary.
	reader := instance("dpg-x-ro-a", "evm-open", core.CNPGPrimaryRole)
	pooler := map[string]string{"cnpg.io/poolerName": "dpg-x-pooler", "cnpg.io/podRole": "pooler", core.LabelEnvironment: "evm-open"}
	isoApp := map[string]string{core.LabelEnvironment: "evm-iso"}
	isoPrimary := instance("dpg-y", "evm-iso", core.CNPGPrimaryRole)
	isoStandby := instance("dpg-y", "evm-iso", core.CNPGReplicaRole)
	isoPooler := map[string]string{"cnpg.io/poolerName": "dpg-y-pooler", "cnpg.io/podRole": "pooler", core.LabelEnvironment: "evm-iso"}

	for _, c := range []struct {
		what     string
		from, to map[string]string
		port     int
		want     bool
	}{
		{"a service to the primary", app, primary, postgresPort, true},
		{"a service to a read replica", app, reader, postgresPort, true},
		{"a service to the pooler", app, pooler, poolerPort, true},
		{"the pooler to the primary", pooler, primary, postgresPort, true},
		{"a service to the standby", app, standby, postgresPort, false},
		{"a service to the standby's status port", app, standby, cnpgStatusPort, false},
		{"the pooler to the standby", pooler, standby, postgresPort, false},
		{"the standby to a service", standby, app, 3000, false},
		{"another database's primary to the standby", reader, standby, postgresPort, false},
		{"the standby streaming from its primary", standby, primary, postgresPort, true},
		{"the primary's isolation check of its standby", primary, standby, cnpgStatusPort, true},
		{"the primary to its standby's PostgreSQL", primary, standby, postgresPort, false},
		{"the standby to its primary's status port", standby, primary, cnpgStatusPort, false},
		{"an isolated service to its environment's primary", isoApp, isoPrimary, postgresPort, true},
		{"an isolated service to its environment's standby", isoApp, isoStandby, postgresPort, false},
		{"an isolated standby streaming from its primary", isoStandby, isoPrimary, postgresPort, true},
		{"an isolated primary's isolation check", isoPrimary, isoStandby, cnpgStatusPort, true},
		{"the workspace to an isolated primary", app, isoPrimary, postgresPort, false},
		{"an isolated service to its environment's pooler", isoApp, isoPooler, poolerPort, true},
		{"an isolated pooler to its primary", isoPooler, isoPrimary, postgresPort, true},
		{"the workspace to an isolated pooler", app, isoPooler, poolerPort, false},
		{"an isolated service to the workspace's pooler", isoApp, pooler, poolerPort, false},
	} {
		if got := h.reachableOn(t, c.from, c.to, c.port); got != c.want {
			t.Errorf("%s on %d: reachable = %v, want %v", c.what, c.port, got, c.want)
		}
	}

	// A failover moves CNPG's role labels, and the policies follow them: the
	// promoted standby joins the workspace's network, and the old primary,
	// back as the standby, leaves it.
	promoted, demoted := maps.Clone(standby), maps.Clone(primary)
	promoted[core.PodLabelCNPGInstanceRole] = core.CNPGPrimaryRole
	demoted[core.PodLabelCNPGInstanceRole] = core.CNPGReplicaRole
	if !h.reachableOn(t, app, promoted, postgresPort) {
		t.Error("a service must reach the promoted standby")
	}
	if h.reachableOn(t, app, demoted, postgresPort) {
		t.Error("a service must not reach the old primary once it is the standby")
	}
	if !h.reachableOn(t, demoted, promoted, postgresPort) || !h.reachableOn(t, promoted, demoted, cnpgStatusPort) {
		t.Error("the new standby must stream from the new primary, and the new primary must reach its status port")
	}
}

// replicates reports whether env's standby streams from env's primary, and
// the primary's isolation check reaches the standby.
func (h *isolationHarness) replicates(t *testing.T, env string) bool {
	t.Helper()
	primary, standby := instance("dpg-"+env, env, core.CNPGPrimaryRole), instance("dpg-"+env, env, core.CNPGReplicaRole)
	return h.reachableOn(t, standby, primary, postgresPort) && h.reachableOn(t, primary, standby, cnpgStatusPort)
}

// crossesReplication reports whether an instance of from reaches one of to on
// either replication path.
func (h *isolationHarness) crossesReplication(t *testing.T, from, to string) bool {
	t.Helper()
	return h.reachableOn(t, instance("dpg-"+from, from, core.CNPGReplicaRole), instance("dpg-"+to, to, core.CNPGPrimaryRole), postgresPort) ||
		h.reachableOn(t, instance("dpg-"+from, from, core.CNPGPrimaryRole), instance("dpg-"+to, to, core.CNPGReplicaRole), cnpgStatusPort)
}

// The replication allow holds an isolated environment's boundary, as the
// private networks do: its instances exchange replication traffic with each
// other only. Outside every isolated environment the peers stay any instance
// in the other role.
func TestReplicationStaysInsideAnIsolatedEnvironment(t *testing.T) {
	bothConverges(t, testReplicationStaysInsideAnIsolatedEnvironment)
}

func testReplicationStaysInsideAnIsolatedEnvironment(t *testing.T, h *isolationHarness) {
	const ungrouped = "" // an instance in no environment carries no label
	isolated := map[string]bool{"evm-iso": true, "evm-iso2": true, "evm-open": false, "evm-open2": false}
	for env, on := range isolated {
		h.setIsolation(env, on)
	}
	h.ensure(t)
	scopes := []string{ungrouped, "evm-iso", "evm-iso2", "evm-open", "evm-open2"}
	for _, from := range scopes {
		if !h.replicates(t, from) {
			t.Errorf("a database in %q must keep its replication", from)
		}
		for _, to := range scopes {
			if from == to {
				continue
			}
			if got, want := h.crossesReplication(t, from, to), !isolated[from] && !isolated[to]; got != want {
				t.Errorf("replication from %q to %q reachable = %v, want %v", from, to, got, want)
			}
		}
	}
}

// Turning an environment's isolation on, off and on again never leaves its
// database, or a neighbour's, without replication between two writes, and the
// environment's own allow goes with its isolation.
func TestReplicationHoldsThroughAnIsolationToggle(t *testing.T) {
	bothConverges(t, testReplicationHoldsThroughAnIsolationToggle)
}

func testReplicationHoldsThroughAnIsolationToggle(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-a", false)
	h.setIsolation("evm-open", false)
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	h.afterWrite = func() {
		for _, env := range []string{"evm-a", "evm-open", "evm-iso"} {
			if !h.replicates(t, env) {
				t.Errorf("a converge write cut %s's standby off its primary, writes so far: %v", env, h.writes)
			}
		}
		if h.crossesReplication(t, "evm-open", "evm-iso") || h.crossesReplication(t, "evm-iso", "evm-open") {
			t.Errorf("toggling evm-a opened evm-iso's boundary, writes so far: %v", h.writes)
		}
	}
	for _, on := range []bool{true, false, true} {
		h.setIsolation("evm-a", on)
		h.ensure(t)
		if len(h.writes) == 0 {
			t.Fatalf("isolation %v wrote nothing, so this test proves nothing", on)
		}
		if got := h.policy(t, "allow-postgres-replication-evm-a") != nil; got != on {
			t.Errorf("isolation %v: evm-a's own replication allow exists = %v", on, got)
		}
		for _, pair := range [][2]string{{"evm-a", "evm-open"}, {"evm-open", "evm-a"}} {
			if got := h.crossesReplication(t, pair[0], pair[1]); got == on {
				t.Errorf("isolation %v: replication from %s to %s reachable = %v", on, pair[0], pair[1], got)
			}
		}
	}
}

// A workspace converged before w6/287 keeps its standbys replicating through
// the upgrade, in an ordinary and in an isolated environment: the standby's
// own path is written before any private network leaves it out, by the full
// converge and by an isolation toggle's alike.
func TestStandbyKeepsReplicatingThroughTheUpgrade(t *testing.T) {
	bothConverges(t, testStandbyKeepsReplicatingThroughTheUpgrade)
}

func testStandbyKeepsReplicatingThroughTheUpgrade(t *testing.T, h *isolationHarness) {
	h.setIsolation("evm-iso", true)
	h.ensure(t)
	ctx := context.Background()
	// The shape an older bex-api left: no replication allow, and private
	// networks without the standby clause.
	if err := h.cl.Delete(ctx, h.policy(t, "allow-postgres-replication")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"allow-same-namespace", "isolate-evm-iso"} {
		np := h.policy(t, name)
		for _, sel := range []*metav1.LabelSelector{&np.Spec.PodSelector, np.Spec.Ingress[0].From[0].PodSelector, np.Spec.Egress[0].To[0].PodSelector} {
			sel.MatchExpressions = slices.DeleteFunc(sel.MatchExpressions, func(r metav1.LabelSelectorRequirement) bool {
				return r.Key == core.PodLabelCNPGInstanceRole
			})
		}
		if err := h.cl.Update(ctx, np); err != nil {
			t.Fatal(err)
		}
	}
	type database struct{ app, primary, standby map[string]string }
	databases := []database{
		{map[string]string{core.LabelEnvironment: "evm-open"}, instance("dpg-x", "evm-open", core.CNPGPrimaryRole), instance("dpg-x", "evm-open", core.CNPGReplicaRole)},
		{map[string]string{core.LabelEnvironment: "evm-iso"}, instance("dpg-y", "evm-iso", core.CNPGPrimaryRole), instance("dpg-y", "evm-iso", core.CNPGReplicaRole)},
	}
	for _, db := range databases {
		if !h.reachableOn(t, db.app, db.standby, postgresPort) {
			t.Fatal("the old shape must still admit the standby, or this test proves nothing")
		}
	}

	h.afterWrite = func() {
		for _, db := range databases {
			if !h.reachableOn(t, db.standby, db.primary, postgresPort) || !h.reachableOn(t, db.primary, db.standby, cnpgStatusPort) {
				t.Errorf("a converge write cut the %s standby off its primary, writes so far: %v", db.standby[core.LabelEnvironment], h.writes)
			}
		}
	}
	h.ensure(t)
	h.afterWrite = nil
	if len(h.writes) == 0 || h.writes[0] != "create allow-postgres-replication" {
		t.Errorf("the replication allow must be the converge's first write, writes: %v", h.writes)
	}
	for _, db := range databases {
		if h.reachableOn(t, db.app, db.standby, postgresPort) {
			t.Errorf("after the converge a %s service must not reach its standby", db.app[core.LabelEnvironment])
		}
	}
}
