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
	"reflect"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Logical replication through failover and recovery (w34/m543).

func pgParameters(spec map[string]any) map[string]any {
	return spec["postgresql"].(map[string]any)["parameters"].(map[string]any)
}

// CNPG's logical slot synchronization and the settings its webhook requires
// beside it are projected only for a publisher with a standby (w34/m543 DoD
// 1, w8/m781 DoD 2): natively, with sync_replication_slots, on a cluster
// running 17 or later; through pg_failover_slots, with the pg_hba rule its
// worker needs and never sync_replication_slots, on 13-16. During an upgrade
// from 16 the module stays until pg_upgrade has moved the data directory,
// and the native settings wait for the target to run. Every other database
// projects none of it, so it is unchanged.
func TestLogicalSlotSyncOnlyForHAPublishers(t *testing.T) {
	publisher := &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader", Schemas: []string{"public"}}
	const native, module = "native", "module"
	for _, tc := range []struct {
		name                   string
		ha                     bool
		lr                     *appv1alpha1.DatabaseLogicalReplication
		running, data, version string
		creating               bool
		want                   string
	}{
		{name: "HA publisher on 17", ha: true, lr: publisher, running: "17", want: native},
		{name: "HA publisher on 18", ha: true, lr: publisher, running: "18", version: "18", want: native},
		{name: "HA publisher created on 18", ha: true, lr: publisher, version: "18", creating: true, want: native},
		{name: "HA publisher on 16", ha: true, lr: publisher, running: "16", data: "16", version: "16", want: module},
		{name: "HA publisher on 15", ha: true, lr: publisher, running: "15", version: "15", want: module},
		{name: "HA publisher on 14", ha: true, lr: publisher, running: "14", want: module},
		{name: "HA publisher on 13", ha: true, lr: publisher, running: "13", data: "13", version: "13", want: module},
		{name: "HA publisher created on 16", ha: true, lr: publisher, version: "16", creating: true, want: module},
		{name: "HA publisher upgrading from 16 to 17", ha: true, lr: publisher, running: "16", data: "16", version: "17", want: module},
		{name: "HA publisher whose data pg_upgrade moved to 17", ha: true, lr: publisher, running: "16", data: "17", version: "17"},
		{name: "HA publisher whose major is not known yet", ha: true, lr: publisher},
		{name: "publisher without a standby on 18", lr: publisher, running: "18"},
		{name: "publisher without a standby on 16", lr: publisher, running: "16"},
		{name: "HA subscriber only on 18", ha: true, lr: &appv1alpha1.DatabaseLogicalReplication{SubscriberRole: "cdc_reader"}, running: "18"},
		{name: "HA subscriber only on 16", ha: true, lr: &appv1alpha1.DatabaseLogicalReplication{SubscriberRole: "cdc_reader"}, running: "16"},
		{name: "HA, not enabled, on 16", ha: true, running: "16"},
		{name: "HA, not enabled, on 18", ha: true, running: "18"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := publisherParams(tc.lr)
			p.highAvailability, p.runningVersion, p.dataVersion, p.version, p.creating = tc.ha, tc.running, tc.data, tc.version, tc.creating
			// A legacy declared value of either setting, in any spelling,
			// gives way while the projection owns it. One in
			// pg_failover_slots' namespace never reaches CNPG, which would
			// preload the module for it.
			p.parameters = map[string]string{
				"Hot_Standby_Feedback": "off", "sync_replication_slots": "off", "work_mem": "8MB",
				"PG_Failover_Slots.synchronize_slot_names": "name:other", "pg_failover_slots.drop_extra_slots": "off",
			}
			spec := cnpgClusterSpec(p)
			params := pgParameters(spec)
			for name := range params {
				if strings.HasPrefix(strings.ToLower(name), failoverSlotsNamespace) && name != paramFailoverSlotNames {
					t.Fatalf("parameters = %v, want no declared pg_failover_slots setting", params)
				}
			}
			if params["work_mem"] != "8MB" {
				t.Fatalf("parameters = %v, want the tenant's work_mem kept", params)
			}
			slots, projected := spec["replicationSlots"]
			hba, hasHBA, _ := unstructured.NestedFieldNoCopy(spec, "postgresql", "pg_hba")
			if tc.want == "" {
				if projected || hasHBA {
					t.Fatalf("replicationSlots = %v, pg_hba = %v, want neither", slots, hba)
				}
				if _, set := params[paramFailoverSlotNames]; set {
					t.Fatalf("parameters = %v, want pg_failover_slots off", params)
				}
				if params["Hot_Standby_Feedback"] != "off" || params["sync_replication_slots"] != "off" {
					t.Fatalf("a database the rule leaves alone lost its declared settings: %v", params)
				}
				return
			}
			want := map[string]any{"highAvailability": map[string]any{"synchronizeLogicalDecoding": true}}
			if !reflect.DeepEqual(slots, want) {
				t.Fatalf("replicationSlots = %v, want %v", slots, want)
			}
			if _, legacy := params["Hot_Standby_Feedback"]; legacy || params[paramHotStandbyFeedback] != "on" {
				t.Fatalf("parameters = %v, want hot_standby_feedback on and the legacy spelling dropped", params)
			}
			if _, legacy := params["sync_replication_slots"]; legacy && tc.want == module {
				t.Fatalf("parameters = %v, want sync_replication_slots dropped: 16 refuses to start with it", params)
			}
			switch tc.want {
			case native:
				if params[paramSyncReplicationSlots] != "on" || hasHBA {
					t.Fatalf("parameters = %v, pg_hba = %v, want sync_replication_slots on and no pg_hba rule", params, hba)
				}
				if _, set := params[paramFailoverSlotNames]; set {
					t.Fatalf("parameters = %v, want pg_failover_slots off from 17", params)
				}
			case module:
				if params[paramFailoverSlotNames] != "name_like:%" {
					t.Fatalf("parameters = %v, want pg_failover_slots synchronizing every logical slot", params)
				}
				if !reflect.DeepEqual(hba, []any{"hostssl all streaming_replica all cert map=cnpg_streaming_replica"}) {
					t.Fatalf("pg_hba = %v, want the standby's streaming_replica admitted to every database by certificate", hba)
				}
			}
		})
	}
}

// Turning the synchronization on merges into CNPG's defaulted stanza, and
// turning it off removes what bex projected, so CNPG's own defaults return
// (its webhook re-defaults the stanza) and the settings go, on 18 and on 16,
// whether the publisher is disabled or loses its standby, and when an
// upgrade moves a 16 publisher to the native kind.
func TestLogicalSlotSyncWithdraws(t *testing.T) {
	for _, tc := range []struct {
		name     string
		major    string
		withdraw func(*clusterParams)
		left     []string // settings the next projection keeps
	}{
		{name: "disabled on 18", major: "18", withdraw: func(p *clusterParams) { p.logicalReplication = nil }},
		{name: "disabled on 16", major: "16", withdraw: func(p *clusterParams) { p.logicalReplication = nil }},
		{name: "standby removed on 16", major: "16", withdraw: func(p *clusterParams) { p.highAvailability = false }},
		{name: "upgraded from 16 to 17", major: "16", withdraw: func(p *clusterParams) {
			p.version, p.runningVersion, p.dataVersion = "17", "17", "17"
		}, left: []string{paramHotStandbyFeedback, paramSyncReplicationSlots}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := publisherParams(&appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader", Schemas: []string{"public"}})
			p.highAvailability, p.version, p.runningVersion = true, tc.major, tc.major
			cluster := &unstructured.Unstructured{Object: map[string]any{}}
			before := publisherParams(nil)
			before.version, before.runningVersion = tc.major, tc.major
			if err := projectUnstructuredSpec(cluster, cnpgClusterSpec(before)); err != nil {
				t.Fatal(err)
			}
			// CNPG's webhook defaults the stanza on the Cluster bex created.
			if err := unstructured.SetNestedMap(cluster.Object, map[string]any{
				"highAvailability":    map[string]any{"enabled": true, "slotPrefix": "_cnpg_"},
				"synchronizeReplicas": map[string]any{"enabled": true},
				"updateInterval":      int64(30),
			}, "spec", "replicationSlots"); err != nil {
				t.Fatal(err)
			}
			if err := projectUnstructuredSpec(cluster, cnpgClusterSpec(p)); err != nil {
				t.Fatal(err)
			}
			ha, _, _ := unstructured.NestedMap(cluster.Object, "spec", "replicationSlots", "highAvailability")
			if !reflect.DeepEqual(ha, map[string]any{"enabled": true, "slotPrefix": "_cnpg_", "synchronizeLogicalDecoding": true}) {
				t.Fatalf("highAvailability = %v, want CNPG's defaults plus synchronizeLogicalDecoding", ha)
			}
			tc.withdraw(&p)
			if err := projectUnstructuredSpec(cluster, cnpgClusterSpec(p)); err != nil {
				t.Fatal(err)
			}
			slots, synchronized, _ := unstructured.NestedMap(cluster.Object, "spec", "replicationSlots")
			if (len(tc.left) > 0) != synchronized {
				t.Fatalf("replicationSlots after %s = %v, want it kept only while a kind of synchronization holds", tc.name, slots)
			}
			if hba, found, _ := unstructured.NestedFieldNoCopy(cluster.Object, "spec", "postgresql", "pg_hba"); found {
				t.Fatalf("pg_hba after %s = %v, want the rule withdrawn", tc.name, hba)
			}
			params, _, _ := unstructured.NestedMap(cluster.Object, "spec", "postgresql", "parameters")
			for _, name := range []string{paramHotStandbyFeedback, paramSyncReplicationSlots, paramFailoverSlotNames} {
				if _, ok := params[name]; ok != slices.Contains(tc.left, name) {
					t.Errorf("after %s, %s projected = %v, want %v: %v", tc.name, name, ok, slices.Contains(tc.left, name), params)
				}
			}
		})
	}
}

// A tenant's pg_failover_slots setting never reaches CNPG, on any database:
// any parameter in the module's namespace makes CNPG preload it, which its
// webhook refuses without a standby, so a declared value could otherwise
// enable the module or block every later Cluster update.
func TestDeclaredFailoverSlotsSettingsAreDropped(t *testing.T) {
	for _, tc := range []struct {
		name    string
		ha      bool
		lr      *appv1alpha1.DatabaseLogicalReplication
		running string
	}{
		{name: "plain 16", running: "16"},
		{name: "HA 16, not enabled", ha: true, running: "16"},
		{name: "publisher without a standby on 15", lr: &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader"}, running: "15"},
		{name: "HA publisher on 18", ha: true, lr: &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader"}, running: "18"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := publisherParams(tc.lr)
			p.highAvailability, p.runningVersion = tc.ha, tc.running
			p.parameters = map[string]string{"pg_failover_slots.synchronize_slot_names": "name_like:%", " PG_FAILOVER_SLOTS.worker_nap_time": "1000"}
			for name := range pgParameters(cnpgClusterSpec(p)) {
				if strings.Contains(strings.ToLower(name), "pg_failover_slots") {
					t.Fatalf("declared %q reached the Cluster", name)
				}
			}
		})
	}
}

// A read replica of an HA publisher on 16 copies the primary's settings but
// not pg_failover_slots: it is no failover target, and copying the module's
// setting would preload it there and start its worker against the primary.
func TestReadReplicaLeavesFailoverSlotsWithThePrimary(t *testing.T) {
	p := publisherParams(&appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader", Schemas: []string{"public"}})
	p.highAvailability, p.version, p.runningVersion = true, "16", "16"
	primary := cnpgClusterSpec(p)
	if pgParameters(primary)[paramFailoverSlotNames] == nil {
		t.Fatal("the primary does not run pg_failover_slots: the case is not exercised")
	}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "pub", Namespace: "tea-a"}}
	spec := readReplicaClusterSpec(db, "a", primary, nil)
	params := pgParameters(spec)
	if _, copied := params[paramFailoverSlotNames]; copied {
		t.Fatalf("replica parameters = %v, want no pg_failover_slots setting", params)
	}
	if params["max_connections"] != pgParameters(primary)["max_connections"] {
		t.Fatalf("replica parameters = %v, want the primary's other settings", params)
	}
	if _, copied := pgParameters(primary)[paramFailoverSlotNames]; !copied {
		t.Fatal("building the replica's spec changed the primary's")
	}
}

// A recovered copy runs no logical replication worker, so the subscriptions
// its source's backup restored do not start (DoD 5): from its Cluster's
// creation, and for as long as the live Cluster carries the guard, until the
// copy is enabled as a subscriber. A copy recovered before the rule, whose
// live Cluster lacks it, is never restarted for it; a database that was not
// recovered never gets it.
func TestRecoveredCopyHoldsItsLogicalWorkers(t *testing.T) {
	recovered := &appv1alpha1.DatabaseRecovery{SourceDatabase: "dpg-source"}
	live := func(value string) *unstructured.Unstructured {
		params := map[string]any{"work_mem": "8MB"}
		if value != "" {
			params[paramMaxLogicalReplicationWorkers] = value
		}
		return &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{"postgresql": map[string]any{"parameters": params}}}}
	}
	for _, tc := range []struct {
		name     string
		recovery *appv1alpha1.DatabaseRecovery
		lr       *appv1alpha1.DatabaseLogicalReplication
		live     *unstructured.Unstructured
		creating bool
		want     bool
	}{
		{name: "a copy being created", recovery: recovered, live: live(""), creating: true, want: true},
		{name: "a copy whose Cluster holds them", recovery: recovered, live: live("0"), want: true},
		{name: "a copy recovered before the rule", recovery: recovered, live: live("")},
		{name: "a copy enabled as a subscriber", recovery: recovered, lr: &appv1alpha1.DatabaseLogicalReplication{SubscriberRole: "orders_user"}, live: live("0")},
		{name: "a copy enabled with a subscription bex creates", recovery: recovered, lr: &appv1alpha1.DatabaseLogicalReplication{Subscriptions: []appv1alpha1.DatabaseLogicalSubscription{{Name: "s"}}}, live: live("0")},
		{name: "a copy enabled only as a publisher", recovery: recovered, lr: &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "orders_user"}, live: live("0"), want: true},
		{name: "a database created empty", live: live(""), creating: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := &appv1alpha1.Database{Spec: appv1alpha1.DatabaseSpec{Recovery: tc.recovery, LogicalReplication: tc.lr}}
			got := holdsRecoveredSubscriptions(db, tc.live, tc.creating)
			if got != tc.want {
				t.Fatalf("holdsRecoveredSubscriptions = %v, want %v", got, tc.want)
			}
			p := publisherParams(tc.lr)
			p.holdLogicalWorkers = got
			p.parameters = map[string]string{"Max_Logical_Replication_Workers": "8"}
			params := pgParameters(cnpgClusterSpec(p))
			value, projected := params[paramMaxLogicalReplicationWorkers]
			if _, legacy := params["Max_Logical_Replication_Workers"]; got != (projected && value == "0") || got == legacy {
				t.Fatalf("parameters = %v; guard %v", params, got)
			}
		})
	}
}
