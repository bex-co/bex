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
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	failoverDB   = "dpg-ha"
	primaryNode  = "node-primary"
	standbyNode  = "node-standby"
	bystander    = "node-other"
	controlPlane = "node-control-plane"
)

// failoverWorld is a cluster of four nodes with one HA database, on a clock of
// its own: each second the live kubelets and the live primary renew their
// Leases at their real pace, and the check makes one pass.
type failoverWorld struct {
	t      *testing.T
	client client.Client
	check  *DatabaseNodeFailover
	clock  time.Time
	second int

	events *record.FakeRecorder
	// silent holds the nodes, and failoverDB for the primary, that stopped
	// renewing.
	silent map[string]bool
	// answers is what the primary's instance manager does when asked, and
	// asked counts the questions.
	answers bool
	asked   int
	// unreadable fails every live read, and reads records them.
	unreadable bool
	reads      []string
	// patches counts the check's writes to the Cluster.
	patches int
}

func newFailoverWorld(t *testing.T) *failoverWorld {
	t.Helper()
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{clientgoscheme.AddToScheme, appv1alpha1.AddToScheme} {
		if err := add(scheme); err != nil {
			t.Fatal(err)
		}
	}
	scheme.AddKnownTypeWithName(cnpgClusterGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(cnpgClusterGVK.GroupVersion().WithKind("ClusterList"), &unstructured.UnstructuredList{})

	w := &failoverWorld{
		t: t, clock: time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC),
		events: record.NewFakeRecorder(100), silent: map[string]bool{},
	}
	nodeLease := func(node string) *coordinationv1.Lease {
		return &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Name: node, Namespace: corev1.NamespaceNodeLease}}
	}
	objects := []client.Object{
		haDatabase(failoverDB), haCluster(failoverDB), primaryLease(failoverDB),
		instancePod(failoverDB+"-1", primaryNode), instancePod(failoverDB+"-2", standbyNode),
		nodeLease(primaryNode), nodeLease(standbyNode), nodeLease(bystander), nodeLease(controlPlane),
	}
	w.client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).WithStatusSubresource(newCNPGCluster()).Build()
	w.check = w.newCheck()
	return w
}

// newCheck is the check as a freshly started operator runs it.
func (w *failoverWorld) newCheck() *DatabaseNodeFailover {
	watching := w.client.(client.WithWatch)
	return &DatabaseNodeFailover{
		Client: interceptor.NewClient(watching, interceptor.Funcs{
			SubResourcePatch: func(ctx context.Context, c client.Client, sub string, obj client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
				w.patches++
				return c.SubResource(sub).Patch(ctx, obj, patch, opts...)
			},
		}),
		Live: interceptor.NewClient(watching, interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				w.reads = append(w.reads, key.String())
				if w.unreadable {
					return errors.New("the API server does not answer")
				}
				return c.Get(ctx, key, obj, opts...)
			},
			List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
				w.reads = append(w.reads, "list")
				if w.unreadable {
					return errors.New("the API server does not answer")
				}
				return c.List(ctx, list, opts...)
			},
		}),
		Recorder: w.events,
		Answers: func(_ context.Context, podIP string) bool {
			w.asked++
			return w.answers && podIP != ""
		},
		Now: func() time.Time { return w.clock },
	}
}

func haDatabase(name string) *appv1alpha1.Database {
	return &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-a"},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "1c-2g", Version: "18", HighAvailability: true},
		Status:     appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, CurrentVersion: "18"},
	}
}

func haCluster(name string) *unstructured.Unstructured {
	c := newCNPGCluster()
	c.SetName(name)
	c.SetNamespace("tea-a")
	c.Object["status"] = map[string]any{
		"phase": cnpgPhaseHealthy, "currentPrimary": name + "-1", "targetPrimary": name + "-1",
		"instanceNames": []any{name + "-1", name + "-2"},
	}
	return c
}

func primaryLease(name string) *coordinationv1.Lease {
	return &coordinationv1.Lease{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-a"},
		Spec:       coordinationv1.LeaseSpec{HolderIdentity: new(name + "-1")},
	}
}

func instancePod(name, node string) *corev1.Pod {
	role := cnpgReplicaRole
	if node == primaryNode {
		role = cnpgPrimaryRole
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-a",
			Labels: map[string]string{cnpgInstanceRoleLabel: role, cnpgLegacyRoleLabel: role}},
		Spec: corev1.PodSpec{NodeName: node},
		Status: corev1.PodStatus{PodIP: "10.0.0.1", Conditions: []corev1.PodCondition{
			{Type: corev1.PodReady, Status: corev1.ConditionTrue},
		}},
	}
}

func (w *failoverWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

// update reads one of the database's objects, changes it and writes it back,
// its status subresource included.
func update[T client.Object](w *failoverWorld, name string, obj T, change func(T)) {
	w.t.Helper()
	ctx := context.Background()
	w.must(w.client.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: name}, obj))
	change(obj)
	w.must(w.client.Update(ctx, obj))
	change(obj)
	w.must(client.IgnoreNotFound(w.client.Status().Update(ctx, obj)))
}

func (w *failoverWorld) setClusterStatus(field string, value any) {
	w.t.Helper()
	update(w, failoverDB, newCNPGCluster(), func(c *unstructured.Unstructured) {
		w.must(unstructured.SetNestedField(c.Object, value, "status", field))
	})
}

func (w *failoverWorld) renew(namespace, name string) {
	w.t.Helper()
	var lease coordinationv1.Lease
	w.must(w.client.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: name}, &lease))
	// Every holder's clock is a day behind the operator's.
	lease.Spec.RenewTime = &metav1.MicroTime{Time: w.clock.Add(-24 * time.Hour)}
	w.must(w.client.Update(context.Background(), &lease))
}

// pass lets one second go by.
func (w *failoverWorld) pass() {
	w.t.Helper()
	w.second++
	w.clock = w.clock.Add(time.Second)
	for i, node := range []string{primaryNode, standbyNode, bystander, controlPlane} {
		if !w.silent[node] && (w.second+3*i)%10 == 0 {
			w.renew(corev1.NamespaceNodeLease, node)
		}
	}
	if !w.silent[failoverDB] && w.second%2 == 0 {
		w.renew("tea-a", failoverDB)
	}
	w.check.pass(context.Background())
}

func (w *failoverWorld) run(seconds int) {
	w.t.Helper()
	for range seconds {
		w.pass()
	}
}

// loseNode silences the primary and its node right after both renewed.
func (w *failoverWorld) loseNode() {
	w.t.Helper()
	for w.second%10 != 0 {
		w.pass()
	}
	w.silent[primaryNode], w.silent[failoverDB] = true, true
}

func (w *failoverWorld) target() string {
	w.t.Helper()
	live, _ := liveObject(w.t, w.client, cnpgClusterGVK, "tea-a", failoverDB)
	target, _, _ := unstructured.NestedString(live.Object, "status", "targetPrimary")
	return target
}

// promoted has the standby finish the failover it was named for.
func (w *failoverWorld) promoted() {
	w.t.Helper()
	w.setClusterStatus("currentPrimary", failoverDB+"-2")
	update(w, failoverDB, &coordinationv1.Lease{}, func(l *coordinationv1.Lease) { l.Spec.HolderIdentity = new(failoverDB + "-2") })
	w.silent[failoverDB] = false
}

// role is the instance role on a Pod's labels, which must agree.
func (w *failoverWorld) role(name string) string {
	w.t.Helper()
	var pod corev1.Pod
	w.must(w.client.Get(context.Background(), client.ObjectKey{Namespace: "tea-a", Name: name}, &pod))
	role := pod.Labels[cnpgInstanceRoleLabel]
	if legacy := pod.Labels[cnpgLegacyRoleLabel]; legacy != role {
		w.t.Fatalf("%s: role label %q beside instance role %q", name, legacy, role)
	}
	return role
}

// told drains the events the check wrote.
func (w *failoverWorld) told() []string {
	var out []string
	for {
		select {
		case e := <-w.events.Events:
			out = append(out, e)
		default:
			return out
		}
	}
}

// TestSilentNodeFailsOverOnce (w6/m1094): once the primary's Lease and its
// node's have both gone unrenewed for 15 s, the check names the standby the
// target primary, once, and says so. The new primary is then watched like any
// other.
func TestSilentNodeFailsOverOnce(t *testing.T) {
	w := newFailoverWorld(t)
	w.run(30)
	w.loseNode()
	started := testutil.ToFloat64(nodeFailovers.WithLabelValues(nodeFailoverStarted))

	w.run(14)
	if got := w.target(); got != failoverDB+"-1" {
		t.Fatalf("14 s into the silence the target primary is %q, want no failover yet", got)
	}
	w.run(1)
	if got := w.target(); got != failoverDB+"-2" {
		t.Fatalf("15 s into the silence the target primary is %q, want the standby", got)
	}
	w.run(20)
	if got := w.role(failoverDB + "-2"); got != cnpgReplicaRole {
		t.Fatalf("the standby is labelled %q before it has promoted itself", got)
	}
	// The standby has promoted itself and holds the Lease; its node is alive,
	// and the old primary's is still lost.
	w.promoted()
	w.run(1)
	if got := w.role(failoverDB + "-2"); got != cnpgPrimaryRole {
		t.Errorf("a second after the promotion the new primary is labelled %q, so no Service selects it", got)
	}
	w.run(60)

	if w.patches != 1 {
		t.Errorf("the check wrote the target primary %d times for one fault, want once", w.patches)
	}
	if got := w.target(); got != failoverDB+"-2" {
		t.Errorf("the target primary became %q after the failover, want the standby kept", got)
	}
	if got := testutil.ToFloat64(nodeFailovers.WithLabelValues(nodeFailoverStarted)) - started; got != 1 {
		t.Errorf("counted %v started failovers, want 1", got)
	}
	if events := w.told(); len(events) != 1 || !strings.HasPrefix(events[0], "Normal NodeFailoverStarted") || !strings.Contains(events[0], primaryNode) {
		t.Errorf("events = %q, want the one start, naming the node", events)
	}
}

// TestOthersFailoversKeepTheirLabels: the labels are CloudNativePG's to move
// after a failover the check did not start, a manual one included.
func TestOthersFailoversKeepTheirLabels(t *testing.T) {
	w := newFailoverWorld(t)
	w.run(5)
	w.setClusterStatus("targetPrimary", failoverDB+"-2")
	w.run(5)
	w.promoted()
	w.run(30)
	if got := w.role(failoverDB + "-2"); got != cnpgReplicaRole {
		t.Fatalf("the check labelled the new primary %q after a failover it did not start", got)
	}
}

// TestOneSilentLeaseIsNoFailover: a database fault leaves the node's Lease
// fresh and belongs to CloudNativePG's delay, and a kubelet that stops alone
// leaves the primary serving. Nor is a silence shorter than the threshold one.
func TestOneSilentLeaseIsNoFailover(t *testing.T) {
	for name, silent := range map[string][]string{
		"the primary's Lease only": {failoverDB},
		"the node's Lease only":    {primaryNode},
		"neither":                  nil,
	} {
		t.Run(name, func(t *testing.T) {
			w := newFailoverWorld(t)
			w.run(30)
			for _, s := range silent {
				w.silent[s] = true
			}
			w.run(120)
			if got := w.target(); got != failoverDB+"-1" || w.patches != 0 || w.asked != 0 {
				t.Fatalf("target primary %q after %d writes and %d questions, want the primary left alone", got, w.patches, w.asked)
			}
			if events := w.told(); len(events) != 0 {
				t.Fatalf("events = %q, want none", events)
			}
		})
	}
	t.Run("both for 14 s", func(t *testing.T) {
		w := newFailoverWorld(t)
		w.loseNode()
		w.run(14)
		w.renew("tea-a", failoverDB)
		w.renew(corev1.NamespaceNodeLease, primaryNode)
		w.silent = map[string]bool{}
		w.run(60)
		if got := w.target(); got != failoverDB+"-1" || w.patches != 0 {
			t.Fatalf("target primary %q after %d writes, want no failover", got, w.patches)
		}
	})
}

// TestNodeFailoverRefusals: each signal the check cannot read clearly, and
// each state of the Cluster that has its own way out, keeps a silent primary
// where it is, with one event and one count that say why.
func TestNodeFailoverRefusals(t *testing.T) {
	const holdsBack = "bex starts no failover"
	for why, arrange := range map[string]func(w *failoverWorld){
		refusedNoStandby: func(w *failoverWorld) {
			update(w, failoverDB+"-2", &corev1.Pod{}, func(p *corev1.Pod) { p.Status.Conditions[0].Status = corev1.ConditionFalse })
		},
		refusedStandbyNode:  func(w *failoverWorld) { w.silent[standbyNode] = true },
		refusedSeveralNodes: func(w *failoverWorld) { w.silent[bystander] = true },
		refusedSuspended: func(w *failoverWorld) {
			update(w, failoverDB, &appv1alpha1.Database{}, func(db *appv1alpha1.Database) { db.Spec.Suspended = true })
		},
		refusedUpgrading: func(w *failoverWorld) {
			update(w, failoverDB, &appv1alpha1.Database{}, func(db *appv1alpha1.Database) { db.Spec.Version = "19" })
		},
		refusedClusterBusy:    func(w *failoverWorld) { w.setClusterStatus("phase", "Primary instance is being restarted in-place") },
		refusedFailingOver:    func(w *failoverWorld) { w.setClusterStatus("targetPrimary", "pending") },
		refusedPrimaryAnswers: func(w *failoverWorld) { w.answers = true },
	} {
		t.Run(why, func(t *testing.T) {
			w := newFailoverWorld(t)
			w.run(30)
			w.loseNode()
			arrange(w)
			before := testutil.ToFloat64(nodeFailovers.WithLabelValues(why))
			w.run(60)
			if w.patches != 0 {
				t.Fatalf("the check wrote the target primary (%q), want it refused", w.target())
			}
			if got := testutil.ToFloat64(nodeFailovers.WithLabelValues(why)) - before; got != 1 {
				t.Errorf("counted %v refusals as %s, want 1", got, why)
			}
			if events := w.told(); len(events) != 1 || !strings.HasPrefix(events[0], "Warning NodeFailoverRefused") || !strings.Contains(events[0], holdsBack) {
				t.Errorf("events = %q, want one refusal", events)
			}
		})
	}

	t.Run("several standbys", func(t *testing.T) {
		w := newFailoverWorld(t)
		w.must(w.client.Create(context.Background(), instancePod(failoverDB+"-3", bystander)))
		w.setClusterStatus("instanceNames", []any{failoverDB + "-1", failoverDB + "-2", failoverDB + "-3"})
		w.loseNode()
		w.run(60)
		if events := w.told(); w.patches != 0 || len(events) != 1 || !strings.Contains(events[0], "several standbys") {
			t.Fatalf("%d writes and events %q, want the choice left to CloudNativePG", w.patches, events)
		}
	})
}

// TestARefusalEndsWithItsCause: a refusal is judged again every second, so the
// failover starts once what held it back is gone and the node is still silent.
func TestARefusalEndsWithItsCause(t *testing.T) {
	w := newFailoverWorld(t)
	w.answers = true
	w.loseNode()
	w.run(30)
	if w.patches != 0 {
		t.Fatal("failed over a primary that answers")
	}
	w.answers = false
	w.run(1)
	if got := w.target(); got != failoverDB+"-2" {
		t.Fatalf("target primary = %q once the primary stopped answering, want the standby", got)
	}
}

// TestAWiderFaultIsWatchedAgain: when the nodes come back from a fault they
// shared, one is the last to renew, and it must not look like the one that
// failed. The check watches for a full threshold after the last moment several
// were silent.
func TestAWiderFaultIsWatchedAgain(t *testing.T) {
	w := newFailoverWorld(t)
	w.run(30)
	w.loseNode()
	w.silent[standbyNode], w.silent[bystander], w.silent[controlPlane] = true, true, true
	w.run(40)
	for _, node := range []string{standbyNode, bystander, controlPlane} {
		w.renew(corev1.NamespaceNodeLease, node)
		w.silent[node] = false
	}
	w.run(14)
	if w.patches != 0 {
		t.Fatal("failed over within 15 s of a fault that several nodes shared")
	}
	w.run(2)
	if got := w.target(); got != failoverDB+"-2" {
		t.Fatalf("target primary = %q with only the primary's node still silent, want the standby", got)
	}
}

// TestUnreadableLeasesStartNoFailover: while the operator cannot read the
// Leases it knows nothing, and what kept it from reading may have kept healthy
// nodes from renewing. It says so once per database, counts every such pass,
// and then watches for a full threshold.
func TestUnreadableLeasesStartNoFailover(t *testing.T) {
	w := newFailoverWorld(t)
	w.run(30)
	w.loseNode()
	before := testutil.ToFloat64(nodeFailovers.WithLabelValues(refusedLeasesUnread))
	w.unreadable = true
	w.run(20)
	if got := testutil.ToFloat64(nodeFailovers.WithLabelValues(refusedLeasesUnread)) - before; got != 20 {
		t.Errorf("counted %v unreadable passes, want 20", got)
	}
	if events := w.told(); len(events) != 1 || !strings.Contains(events[0], "cannot read the Leases") {
		t.Errorf("events = %q, want one", events)
	}
	w.unreadable = false
	w.run(14)
	if w.patches != 0 {
		t.Fatal("failed over within 15 s of not being able to read the Leases")
	}
	w.run(2)
	if got := w.target(); got != failoverDB+"-2" {
		t.Fatalf("target primary = %q, want the failover once it had watched for 15 s", got)
	}
}

// TestANewLeaderWatchesAFullThresholdFirst: an operator that has just started
// finds Leases whose timestamps are a day old, which proves only that clocks
// differ. It times the silence itself.
func TestANewLeaderWatchesAFullThresholdFirst(t *testing.T) {
	w := newFailoverWorld(t)
	w.loseNode()
	w.run(10)
	w.check = w.newCheck()
	w.run(15)
	if w.patches != 0 {
		t.Fatal("a new leader failed over before it had watched for 15 s")
	}
	w.run(1)
	if got := w.target(); got != failoverDB+"-2" {
		t.Fatalf("target primary = %q 15 s after the new leader's first look, want the standby", got)
	}
}

// TestOnlyHADatabasesAreRead: a database without high availability is never
// read, and with no other the check asks the API server for nothing at all.
func TestOnlyHADatabasesAreRead(t *testing.T) {
	w := newFailoverWorld(t)
	update(w, failoverDB, &appv1alpha1.Database{}, func(db *appv1alpha1.Database) { db.Spec.HighAvailability = false })
	w.silent[primaryNode], w.silent[failoverDB] = true, true
	w.run(60)
	if len(w.reads) != 0 || w.patches != 0 {
		t.Fatalf("%d live reads (%v) and %d writes without an HA database, want none", len(w.reads), w.reads, w.patches)
	}

	const ha = "dpg-ha-2"
	for _, obj := range []client.Object{
		haDatabase(ha), haCluster(ha), primaryLease(ha), instancePod(ha+"-1", bystander), instancePod(ha+"-2", standbyNode),
	} {
		w.must(w.client.Create(context.Background(), obj))
	}
	w.run(60)
	if !slices.Contains(w.reads, "tea-a/"+ha) {
		t.Fatalf("live reads = %v, want the HA database's Lease", w.reads)
	}
	if i := slices.IndexFunc(w.reads, func(r string) bool { return strings.HasPrefix(r, "tea-a/"+failoverDB+"-1") || r == "tea-a/"+failoverDB }); i >= 0 {
		t.Fatalf("read %s of a database without high availability", w.reads[i])
	}
	if got := w.target(); got != failoverDB+"-1" {
		t.Fatalf("target primary of a database without high availability = %q, want it untouched", got)
	}
}

// TestAReleasedPrimaryLeaseIsNoSilence: an instance that shuts down cleanly
// blanks its Lease, and one that is starting does not hold it yet. Neither has
// fallen silent.
func TestAReleasedPrimaryLeaseIsNoSilence(t *testing.T) {
	w := newFailoverWorld(t)
	update(w, failoverDB, &coordinationv1.Lease{}, func(l *coordinationv1.Lease) { l.Spec.HolderIdentity = new("") })
	w.silent[primaryNode], w.silent[failoverDB] = true, true
	w.run(60)
	if w.patches != 0 || w.asked != 0 {
		t.Fatalf("%d writes and %d questions for a primary that released its Lease, want none", w.patches, w.asked)
	}
}

// TestOnlyALivePrimaryAnswers: an instance manager answers whatever its
// certificate says. A frozen node's kernel accepts the connection and nobody
// answers on it.
func TestOnlyALivePrimaryAnswers(t *testing.T) {
	live := httptest.NewTLSServer(http.NotFoundHandler())
	defer live.Close()
	if !answersTLS(t.Context(), live.Listener.Addr().String()) {
		t.Error("a TLS server with a certificate of its own did not count as an answer")
	}

	frozen, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = frozen.Close() }()
	begun := time.Now()
	if answersTLS(t.Context(), frozen.Addr().String()) {
		t.Error("a port that accepts and never answers counted as an answer")
	}
	if took := time.Since(begun); took > 3*primaryAnswerTimeout {
		t.Errorf("waited %s for a frozen node, want about %s", took, primaryAnswerTimeout)
	}

	gone := frozen.Addr().String()
	_ = frozen.Close()
	if answersTLS(t.Context(), gone) {
		t.Error("a closed port counted as an answer")
	}
}
