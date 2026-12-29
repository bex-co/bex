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
	"encoding/json"
	"reflect"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func failoverClusterParams(t *testing.T, highAvailability bool) clusterParams {
	t.Helper()
	plan, gb := resolvePlan(appv1alpha1.DatabaseSpec{Plan: "basic-4gb"})
	return clusterParams{name: "dpg-x", plan: plan, storageGB: gb, dbname: "d", owner: "d_user", highAvailability: highAvailability}
}

// TestOnlyAStandbyWaitsBeforeFailover (w6/m1094): Render fails over once the
// primary has been unavailable for 30 seconds, so a Cluster with a standby
// carries CNPG's failoverDelay and the primary Lease its standby waits out. A
// lone instance has nothing to promote and keeps CNPG's defaults.
func TestOnlyAStandbyWaitsBeforeFailover(t *testing.T) {
	for _, key := range []string{"failoverDelay", "primaryLease"} {
		if spec := cnpgClusterSpec(failoverClusterParams(t, false)); spec[key] != nil {
			t.Fatalf("single instance: %s = %v, want CNPG's default (key absent)", key, spec[key])
		}
	}
	spec := cnpgClusterSpec(failoverClusterParams(t, true))
	if spec["instances"] != int64(2) || spec["failoverDelay"] != haFailoverDelaySeconds {
		t.Fatalf("HA: instances = %v, failoverDelay = %v, want 2 and %d", spec["instances"], spec["failoverDelay"], haFailoverDelaySeconds)
	}
}

// TestAStandbyIsPromotedAfterRendersThirtySeconds (w6/m1094): what the
// operator projects and what its check waits for add up to a promotion 25 to
// 35 s after a node fails. The rest is what dev-6 measured (ADR009 § Failover):
// a silence is seen 1 s early (the primary's last renewal) to 3.5 s late, the
// standby looks at the Lease every 2 s, and promotes itself in 1 to 2.5 s.
func TestAStandbyIsPromotedAfterRendersThirtySeconds(t *testing.T) {
	lease := standbyPrimaryLease()
	duration := time.Duration(lease["leaseDurationSeconds"].(int64)) * time.Second
	if renewal := time.Duration(lease["renewDeadlineSeconds"].(int64)) * time.Second; renewal >= duration {
		t.Fatalf("CNPG refuses a renew deadline of %s for a %s Lease", renewal, duration)
	}
	soonest := nodeFailoverSilence - time.Second + duration + time.Second
	latest := nodeFailoverSilence + 3500*time.Millisecond + duration + 2*time.Second + 2500*time.Millisecond
	if soonest < 25*time.Second || latest > 35*time.Second {
		t.Fatalf("a standby is promoted %s to %s after its primary's node fails, want 25 to 35 s", soonest, latest)
	}
	// The liveness check ends a primary that is cut off, and the smart
	// shutdown its open sessions, before the latest promotion.
	liveness := standbyLiveness()
	stopped := time.Duration(liveness["periodSeconds"].(int64)*liveness["failureThreshold"].(int64)+smartShutdownTimeoutSeconds) * time.Second
	if stopped > soonest {
		t.Fatalf("a primary cut off from its cluster takes writes for up to %s, past a promotion at %s", stopped, soonest)
	}
	// Three failures 10 s apart, 5 s each, are what CNPG's own check needs to
	// end an instance that answers late. This one may ask for no less.
	if window := liveness["failureThreshold"].(int64) * liveness["timeoutSeconds"].(int64); window < 25 {
		t.Fatalf("%d s of late answers would restart a busy primary, sooner than CNPG's 25 s", window)
	}
}

// TestADeletedInstanceEndsOpenSessionsBeforeTheFailover (w6/288): a deleted
// HA primary keeps the primary lease until PostgreSQL stops, and CNPG's 180 s
// smart shutdown waits that long for any session a pool or PgBouncer holds.
// Every Cluster, primary or read replica, with a standby or without, ends its
// open sessions after smartShutdownTimeoutSeconds, short enough that the old
// primary has stopped before CNPG's failover delay runs out.
func TestADeletedInstanceEndsOpenSessionsBeforeTheFailover(t *testing.T) {
	// The old primary's fast shutdown took about 5 s on production (ADR009 §
	// Failover), and it must end inside the failover delay.
	if smartShutdownTimeoutSeconds+5 >= haFailoverDelaySeconds {
		t.Fatalf("smart shutdown %d s + a 5 s fast shutdown outlasts the %d s failover delay", smartShutdownTimeoutSeconds, haFailoverDelaySeconds)
	}
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-x", Namespace: "tea-a"},
		Spec: appv1alpha1.DatabaseSpec{Plan: "basic-4gb", ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}}}}
	for _, ha := range []bool{false, true} {
		primary := cnpgClusterSpec(failoverClusterParams(t, ha))
		if got := primary["smartShutdownTimeout"]; got != smartShutdownTimeoutSeconds {
			t.Errorf("HA %v: primary smartShutdownTimeout = %v, want %d", ha, got, smartShutdownTimeoutSeconds)
		}
		if got := readReplicaClusterSpec(db, "a", primary, nil)["smartShutdownTimeout"]; got != smartShutdownTimeoutSeconds {
			t.Errorf("HA %v: read replica smartShutdownTimeout = %v, want %d", ha, got, smartShutdownTimeoutSeconds)
		}
	}
}

// TestPrimaryClusterServesNoReadService (w6/m1094): no Service reaches an HA
// standby, as on Render. The primary Cluster keeps its private host and
// disables CNPG's `-ro` (the standby) and `-r` (any instance), whether or not
// it has a standby.
func TestPrimaryClusterServesNoReadService(t *testing.T) {
	for _, ha := range []bool{false, true} {
		spec := cnpgClusterSpec(failoverClusterParams(t, ha))
		services, _, _ := unstructured.NestedMap(spec, "managed", "services")
		if got := services["disabledDefaultServices"]; !reflect.DeepEqual(got, []any{"ro", "r"}) {
			t.Fatalf("HA %v: disabledDefaultServices = %v, want [ro r]", ha, got)
		}
		additional, _ := services["additional"].([]any)
		if len(additional) != 1 {
			t.Fatalf("HA %v: additional = %v, want only the private host", ha, additional)
		}
		name, _, _ := unstructured.NestedString(additional[0].(map[string]any), "serviceTemplate", "metadata", "name")
		if name != appv1alpha1.DatabasePrivateHost("dpg-x") {
			t.Fatalf("HA %v: additional Service = %q, want the private host", ha, name)
		}
	}
}

// TestExistingHAClusterAdoptsFailoverDelayInPlace (w6/m1094, w6/288): an HA
// Cluster projected before the delay, holding CNPG's defaulted failoverDelay 0,
// smartShutdownTimeout 180 and its default read Services, takes the delay, the
// primary Lease and the shorter smart shutdown and drops the Services on the
// next pass without a Pod roll. A second pass writes nothing, and turning HA off withdraws the
// delay so CNPG's default applies again, and keeps the smart shutdown.
func TestExistingHAClusterAdoptsFailoverDelayInPlace(t *testing.T) {
	ha := cnpgClusterSpec(failoverClusterParams(t, true))
	before := runtime.DeepCopyJSONValue(ha).(map[string]any)
	delete(before, "failoverDelay")
	delete(before, "primaryLease")
	delete(before, "smartShutdownTimeout")
	unstructured.RemoveNestedField(before, "managed", "services", "disabledDefaultServices")

	cluster := &unstructured.Unstructured{Object: map[string]any{}}
	cluster.SetResourceVersion("1")
	if err := projectUnstructuredSpec(cluster, before); err != nil {
		t.Fatal(err)
	}
	// CNPG's webhook records its defaults on the live object.
	if err := unstructured.SetNestedField(cluster.Object, int64(0), "spec", "failoverDelay"); err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(cluster.Object, int64(180), "spec", "smartShutdownTimeout"); err != nil {
		t.Fatal(err)
	}
	if clusterPodsRoll(cluster, ha, false, "") {
		t.Fatal("the delay, the smart shutdown and the disabled Services were treated as a Pod roll")
	}

	if err := projectUnstructuredSpec(cluster, ha); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := unstructured.NestedInt64(cluster.Object, "spec", "failoverDelay"); got != haFailoverDelaySeconds {
		t.Fatalf("live failoverDelay = %d, want %d", got, haFailoverDelaySeconds)
	}
	if got, _, _ := unstructured.NestedMap(cluster.Object, "spec", "primaryLease"); !reflect.DeepEqual(got, standbyPrimaryLease()) {
		t.Fatalf("live primaryLease = %v, want %v", got, standbyPrimaryLease())
	}
	if got, _, _ := unstructured.NestedInt64(cluster.Object, "spec", "smartShutdownTimeout"); got != smartShutdownTimeoutSeconds {
		t.Fatalf("live smartShutdownTimeout = %d, want %d", got, smartShutdownTimeoutSeconds)
	}
	if got, _, _ := unstructured.NestedStringSlice(cluster.Object, "spec", "managed", "services", "disabledDefaultServices"); !reflect.DeepEqual(got, []string{"ro", "r"}) {
		t.Fatalf("live disabledDefaultServices = %v, want [ro r]", got)
	}

	first, err := json.Marshal(cluster.Object)
	if err != nil {
		t.Fatal(err)
	}
	if err := projectUnstructuredSpec(cluster, ha); err != nil {
		t.Fatal(err)
	}
	second, err := json.Marshal(cluster.Object)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("a second projection changed the Cluster:\nfirst  %s\nsecond %s", first, second)
	}

	if err := projectUnstructuredSpec(cluster, cnpgClusterSpec(failoverClusterParams(t, false))); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"failoverDelay", "primaryLease"} {
		if v, found, _ := unstructured.NestedFieldNoCopy(cluster.Object, "spec", key); found {
			t.Fatalf("turning HA off left %s = %v, want it withdrawn", key, v)
		}
	}
	if got, _, _ := unstructured.NestedInt64(cluster.Object, "spec", "smartShutdownTimeout"); got != smartShutdownTimeoutSeconds {
		t.Fatalf("turning HA off left smartShutdownTimeout = %d, want %d", got, smartShutdownTimeoutSeconds)
	}
}
