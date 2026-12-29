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
	"crypto/tls"
	"errors"
	"fmt"
	"maps"
	"net"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/record"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The node failover check (w6/m1094, ADR009 § Failover).
//
// CloudNativePG fails an HA database over only once the primary's Pod is not
// Ready, and a Pod on a node that hangs or loses its network stays Ready until
// Kubernetes has missed the node's heartbeats for 50 s. Such a failover took
// about two minutes, where Render's starts after 30 seconds.
//
// The check reads two Leases a second: the primary's, which its instance
// manager renews every 2 s, and its node's, which the kubelet renews every
// 10 s. Once neither has been renewed for nodeFailoverSilence it names the
// standby the Cluster's target primary, as a manual failover does. The standby
// then watches the primary's Lease on its own clock (standbyPrimaryLease)
// before it promotes itself, and never does while it still receives WAL. The
// check then points the database's Services at it. A database fault leaves the
// node's Lease fresh and stays CloudNativePG's (haFailoverDelaySeconds).
//
// A false failover can lose the last asynchronous writes and a slow one only
// time, so every signal it cannot read clearly makes it refuse, which leaves
// the failover to CloudNativePG.
const (
	nodeFailoverInterval = time.Second
	// nodeFailoverPassTimeout bounds one pass's reads and writes, so an API
	// server that hangs counts as one that cannot be read.
	nodeFailoverPassTimeout = 5 * time.Second
	// nodeFailoverSilence is how long both Leases go unrenewed before a
	// failover starts, and how long the check watches again after a moment it
	// could not judge.
	nodeFailoverSilence = 15 * time.Second
	// nodeLateAfter is when a node counts as silent beside the primary's own:
	// past a healthy kubelet's 10 s, and before nodeFailoverSilence, so that
	// nodes lost at the same moment all count by the time the first is due.
	nodeLateAfter = 12 * time.Second
	// primaryAnswerTimeout bounds the last question, put to the primary itself.
	primaryAnswerTimeout = time.Second

	cnpgPhaseHealthy = "Cluster in healthy state"
)

// Why the check left a silent primary alone: the outcome label of
// bex_database_node_failovers_total, beside nodeFailoverStarted.
const (
	nodeFailoverStarted   = "started"
	refusedLeasesUnread   = "leases_unreadable"
	refusedSeveralNodes   = "several_nodes_silent"
	refusedSuspended      = "suspended"
	refusedUpgrading      = "upgrading"
	refusedClusterBusy    = "cluster_busy"
	refusedFailingOver    = "failing_over"
	refusedNoStandby      = "no_ready_standby"
	refusedStandbyNode    = "standby_node_silent"
	refusedPrimaryAnswers = "primary_answers"
)

var nodeFailovers = prometheus.NewCounterVec(prometheus.CounterOpts{
	Name: "bex_database_node_failovers_total",
	Help: "Failovers of an HA database whose primary and its node both fell silent, by outcome: started, or why the check " +
		"refused (several_nodes_silent, suspended, upgrading, cluster_busy, failing_over, no_ready_standby, standby_node_silent, " +
		"primary_answers), once per fault. leases_unreadable counts every pass that could not read the Leases.",
}, []string{"outcome"})

func init() { ctrlmetrics.Registry.MustRegister(nodeFailovers) }

// DatabaseNodeFailover is the node failover check. It runs on the leader only,
// and reads nothing of a database without high availability.
type DatabaseNodeFailover struct {
	// Client serves Databases, Clusters and Pods from the manager's cache and
	// writes the target primary.
	client.Client
	// Live reads past the cache: every Lease, and the Cluster and standby a
	// failover is about to act on.
	Live client.Reader
	// Recorder says on the Database what the check did, or why it did not.
	Recorder record.EventRecorder
	// Answers reports whether the instance manager at a Pod address answers.
	Answers func(ctx context.Context, podIP string) bool
	// Now is a test clock. Nil uses time.Now.
	Now func() time.Time

	// nodes and primaries are the last renewal seen of each node's and each
	// watched database's Lease.
	nodes     map[string]renewal
	primaries map[client.ObjectKey]renewal
	// unclearAt is the last moment the check could not tell one failed node
	// from a wider fault, and unclearWhy the refusal it causes.
	unclearAt  time.Time
	unclearWhy string
	// told is the last outcome reported for each database's present fault.
	told map[client.ObjectKey]string
	// promoting is the standby of each failover the check started and has not
	// yet seen through.
	promoting map[client.ObjectKey]string
}

// renewal is a Lease's version and when the check first read it, on the
// check's own clock: a Lease's timestamps are its holder's.
type renewal struct {
	version string
	read    time.Time
}

// unrenewedFor is how long a Lease has demonstrably kept one version: from the
// end of the read that first returned it to the start of this one. Passes that
// failed in between do not matter to it.
func unrenewedFor[K comparable](seen map[K]renewal, key K, version string, asked, read time.Time) time.Duration {
	if last, ok := seen[key]; ok && last.version == version {
		return asked.Sub(last.read)
	}
	seen[key] = renewal{version: version, read: read}
	return 0
}

// watchedPrimary is an HA database and its primary's Pod, as the manager's
// cache has them.
type watchedPrimary struct {
	db  *appv1alpha1.Database
	key client.ObjectKey
	pod *corev1.Pod
}

// The ClusterRole reads one Lease by name in the namespace of each database;
// config/node-leases adds the list of the nodes' Leases.
// +kubebuilder:rbac:groups=coordination.k8s.io,resources=leases,verbs=get

// NeedLeaderElection keeps a standby operator from acting beside the leader. A
// new leader has seen no renewal yet, so it starts no failover before it has
// watched for nodeFailoverSilence itself.
func (f *DatabaseNodeFailover) NeedLeaderElection() bool { return true }

// Start implements manager.Runnable and runs until ctx ends.
func (f *DatabaseNodeFailover) Start(ctx context.Context) error {
	ctx = logf.IntoContext(ctx, logf.Log.WithName("database-node-failover"))
	tick := time.NewTicker(nodeFailoverInterval)
	defer tick.Stop()
	for {
		f.pass(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// pass reads the Leases once and acts on every primary due a failover.
func (f *DatabaseNodeFailover) pass(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, nodeFailoverPassTimeout)
	defer cancel()
	watched, err := f.watched(ctx)
	if err != nil {
		logf.FromContext(ctx).Error(err, "list the HA databases")
		return
	}
	f.forgetAllBut(watched)
	if len(watched) == 0 {
		return
	}
	for i := range watched {
		if w := &watched[i]; f.promoting[w.key] == w.pod.Name {
			f.serve(ctx, w)
		}
	}
	nodes, silent, err := f.readLeases(ctx, watched)
	if err != nil {
		if !errors.Is(ctx.Err(), context.Canceled) {
			f.blind(ctx, watched, err)
		}
		return
	}
	late := 0
	for _, unrenewed := range nodes {
		if unrenewed >= nodeLateAfter {
			late++
		}
	}
	if late > 1 {
		f.unclearAt, f.unclearWhy = f.now(), refusedSeveralNodes
	}

	var due []*nodeFailover
	for i := range watched {
		w := &watched[i]
		if min(nodes[w.pod.Spec.NodeName], silent[w.key]) < nodeFailoverSilence {
			delete(f.told, w.key)
			continue
		}
		failover, why, detail := f.judge(ctx, w, nodes)
		switch {
		case failover != nil:
			due = append(due, failover)
		case why != "":
			f.refuse(ctx, w, why, detail)
		}
	}
	f.failOver(ctx, due)
}

// watched lists the primaries of the HA databases from the cache. A database
// whose Cluster or primary Pod does not exist has no silent primary to judge.
func (f *DatabaseNodeFailover) watched(ctx context.Context) ([]watchedPrimary, error) {
	var databases appv1alpha1.DatabaseList
	if err := f.List(ctx, &databases); err != nil {
		return nil, err
	}
	var out []watchedPrimary
	for i := range databases.Items {
		db := &databases.Items[i]
		if !db.Spec.HighAvailability || !db.DeletionTimestamp.IsZero() {
			continue
		}
		key := client.ObjectKeyFromObject(db)
		cluster := newCNPGCluster()
		if err := f.Get(ctx, key, cluster); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return nil, err
		}
		instance, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
		if instance == "" {
			continue
		}
		var pod corev1.Pod
		if err := f.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: instance}, &pod); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return nil, err
		}
		if pod.Spec.NodeName != "" {
			out = append(out, watchedPrimary{db: db, key: key, pod: &pod})
		}
	}
	return out, nil
}

// forgetAllBut drops what the check remembers of databases it no longer
// watches, and everything once it watches none.
func (f *DatabaseNodeFailover) forgetAllBut(watched []watchedPrimary) {
	if len(watched) == 0 || f.nodes == nil {
		f.nodes, f.primaries = map[string]renewal{}, map[client.ObjectKey]renewal{}
		f.told, f.promoting = map[client.ObjectKey]string{}, map[client.ObjectKey]string{}
		return
	}
	keep := make(map[client.ObjectKey]bool, len(watched))
	for i := range watched {
		keep[watched[i].key] = true
	}
	maps.DeleteFunc(f.primaries, func(k client.ObjectKey, _ renewal) bool { return !keep[k] })
	for _, m := range []map[client.ObjectKey]string{f.told, f.promoting} {
		maps.DeleteFunc(m, func(k client.ObjectKey, _ string) bool { return !keep[k] })
	}
}

// readLeases reads every node's Lease and each watched primary's, and returns
// how long each has gone unrenewed. A primary whose Lease is missing or held
// by another instance is starting, stopping or switching over: it has no
// entry, and so is not silent.
func (f *DatabaseNodeFailover) readLeases(
	ctx context.Context, watched []watchedPrimary,
) (nodes map[string]time.Duration, primaries map[client.ObjectKey]time.Duration, err error) {
	var leases coordinationv1.LeaseList
	asked := f.now()
	if err := f.Live.List(ctx, &leases, client.InNamespace(corev1.NamespaceNodeLease)); err != nil {
		return nil, nil, fmt.Errorf("list the nodes' Leases: %w", err)
	}
	read := f.now()
	nodes = make(map[string]time.Duration, len(leases.Items))
	for i := range leases.Items {
		l := &leases.Items[i]
		nodes[l.Name] = unrenewedFor(f.nodes, l.Name, l.ResourceVersion, asked, read)
	}
	maps.DeleteFunc(f.nodes, func(name string, _ renewal) bool { _, ok := nodes[name]; return !ok })

	primaries = make(map[client.ObjectKey]time.Duration, len(watched))
	for i := range watched {
		w := &watched[i]
		// CloudNativePG names the primary's Lease after its Cluster.
		var lease coordinationv1.Lease
		asked := f.now()
		if err := f.Live.Get(ctx, w.key, &lease); err != nil {
			if apierrors.IsNotFound(err) {
				delete(f.primaries, w.key)
				continue
			}
			return nil, nil, fmt.Errorf("read the primary Lease of %s: %w", w.key, err)
		}
		if ptr.Deref(lease.Spec.HolderIdentity, "") != w.pod.Name {
			delete(f.primaries, w.key)
			continue
		}
		primaries[w.key] = unrenewedFor(f.primaries, w.key, lease.ResourceVersion, asked, f.now())
	}
	return nodes, primaries, nil
}

// blind records a pass that could not read the Leases. Whatever stopped it may
// also have kept healthy nodes from renewing, so the check then watches for
// nodeFailoverSilence again.
func (f *DatabaseNodeFailover) blind(ctx context.Context, watched []watchedPrimary, err error) {
	f.unclearAt, f.unclearWhy = f.now(), refusedLeasesUnread
	nodeFailovers.WithLabelValues(refusedLeasesUnread).Inc()
	for i := range watched {
		w := &watched[i]
		if f.told[w.key] == "" {
			f.tell(ctx, w, refusedLeasesUnread, corev1.EventTypeWarning, "NodeFailoverRefused",
				fmt.Sprintf("the operator cannot read the Leases that show a failed node: %v", err))
		}
	}
}

// nodeFailover is a failover the check may start: cluster as the API server
// has it now, and the standby to promote.
type nodeFailover struct {
	*watchedPrimary
	cluster *unstructured.Unstructured
	target  string
}

// judge decides on a primary that is silent together with its node: the
// failover to start, or why there is none. It returns neither once the
// failover it started is under way, and after a failed read, which the next
// pass repeats.
func (f *DatabaseNodeFailover) judge(
	ctx context.Context, w *watchedPrimary, nodes map[string]time.Duration,
) (failover *nodeFailover, why, detail string) {
	cluster := newCNPGCluster()
	if err := f.Live.Get(ctx, w.key, cluster); err != nil {
		logf.FromContext(ctx).Error(err, "read the Cluster of a silent primary", "database", w.key)
		return nil, "", ""
	}
	current, _, _ := unstructured.NestedString(cluster.Object, "status", "currentPrimary")
	target, _, _ := unstructured.NestedString(cluster.Object, "status", "targetPrimary")
	phase, _, _ := unstructured.NestedString(cluster.Object, "status", "phase")
	switch {
	case current != w.pod.Name:
		// Already failed over; the cache is behind.
		return nil, "", ""
	case target != current:
		if f.told[w.key] == nodeFailoverStarted {
			return nil, "", ""
		}
		return nil, refusedFailingOver, "a failover to " + target + " is already under way"
	case w.db.Spec.Suspended || cluster.GetAnnotations()[hibernationAnnotation] == "on":
		return nil, refusedSuspended, "the database is suspended"
	case w.db.IsUpgrading():
		return nil, refusedUpgrading, "a major version upgrade is under way or waiting"
	case phase != cnpgPhaseHealthy:
		return nil, refusedClusterBusy, fmt.Sprintf("the Cluster is in phase %q", phase)
	}

	standby, detail, err := f.readyStandby(ctx, cluster, w)
	if err != nil {
		logf.FromContext(ctx).Error(err, "read the standby of a silent primary", "database", w.key)
		return nil, "", ""
	}
	if standby == nil {
		return nil, refusedNoStandby, detail
	}
	if unrenewed, ok := nodes[standby.Spec.NodeName]; !ok || unrenewed >= nodeLateAfter {
		return nil, refusedStandbyNode, "the standby's node " + standby.Spec.NodeName + " is not renewing its Lease"
	}
	if f.now().Sub(f.unclearAt) < nodeFailoverSilence {
		detail = "more than one node was silent"
		if f.unclearWhy == refusedLeasesUnread {
			detail = "the operator could not read the Leases"
		}
		return nil, f.unclearWhy, fmt.Sprintf("%s less than %s ago, so the fault may not be this node's", detail, nodeFailoverSilence)
	}
	return &nodeFailover{watchedPrimary: w, cluster: cluster, target: standby.Name}, "", ""
}

// readyStandby returns the Cluster's one Ready standby, or why there is none.
// An HA database has one standby; with several, only CloudNativePG knows which
// holds the most WAL.
func (f *DatabaseNodeFailover) readyStandby(
	ctx context.Context, cluster *unstructured.Unstructured, w *watchedPrimary,
) (*corev1.Pod, string, error) {
	instances, _, _ := unstructured.NestedStringSlice(cluster.Object, "status", "instanceNames")
	var standby *corev1.Pod
	for _, name := range instances {
		if name == w.pod.Name {
			continue
		}
		var pod corev1.Pod
		if err := f.Live.Get(ctx, client.ObjectKey{Namespace: w.key.Namespace, Name: name}, &pod); err != nil {
			if apierrors.IsNotFound(err) {
				continue
			}
			return nil, "", err
		}
		if !podReady(&pod) || !pod.DeletionTimestamp.IsZero() {
			continue
		}
		if standby != nil {
			return nil, "it has several standbys, and CloudNativePG chooses between them", nil
		}
		standby = &pod
	}
	if standby == nil {
		return nil, "no standby is Ready", nil
	}
	return standby, "", nil
}

// failOver asks each silent primary itself, all at once because each unanswered
// question takes primaryAnswerTimeout, and starts the failover of those that
// do not answer. A primary that answers has only lost its way to the API
// server, with its kubelet, as when one API server of several goes away.
func (f *DatabaseNodeFailover) failOver(ctx context.Context, due []*nodeFailover) {
	answers := make([]bool, len(due))
	var asking sync.WaitGroup
	for i := range due {
		asking.Go(func() { answers[i] = f.Answers(ctx, due[i].pod.Status.PodIP) })
	}
	asking.Wait()
	for i, d := range due {
		if answers[i] {
			f.refuse(ctx, d.watchedPrimary, refusedPrimaryAnswers, "the primary still answers the operator")
			continue
		}
		// The lock refuses the write if anything changed the Cluster since
		// judge read it; the next pass judges it again.
		if err := patchTargetPrimary(ctx, f.Client, d.cluster, d.target, client.MergeFromWithOptimisticLock{}); err != nil {
			logf.FromContext(ctx).Error(err, "start the failover of a silent primary", "database", d.key)
			continue
		}
		f.promoting[d.key] = d.target
		nodeFailovers.WithLabelValues(nodeFailoverStarted).Inc()
		f.tell(ctx, d.watchedPrimary, nodeFailoverStarted, corev1.EventTypeNormal, "NodeFailoverStarted",
			fmt.Sprintf("the primary %s and its node %s have been silent for %s; failing over to %s",
				d.pod.Name, d.pod.Spec.NodeName, nodeFailoverSilence, d.target))
	}
}

// serve labels an instance that the check had promoted, and that has promoted
// itself, as the primary, so that the database's Services select it. That is
// CloudNativePG's label and it writes the same one, but only after two rounds
// of status questions that the lost instance lets time out, about 8 s later.
func (f *DatabaseNodeFailover) serve(ctx context.Context, w *watchedPrimary) {
	pod := w.pod.DeepCopy()
	for _, label := range []string{cnpgInstanceRoleLabel, cnpgLegacyRoleLabel} {
		metav1.SetMetaDataLabel(&pod.ObjectMeta, label, cnpgPrimaryRole)
	}
	if err := f.Patch(ctx, pod, client.MergeFrom(w.pod)); err != nil {
		logf.FromContext(ctx).Error(err, "point the Services at the new primary", "database", w.key)
		return
	}
	delete(f.promoting, w.key)
}

// refuse says once per fault and reason why a silent primary is left to
// CloudNativePG.
func (f *DatabaseNodeFailover) refuse(ctx context.Context, w *watchedPrimary, why, detail string) {
	if f.told[w.key] == why {
		return
	}
	nodeFailovers.WithLabelValues(why).Inc()
	f.tell(ctx, w, why, corev1.EventTypeWarning, "NodeFailoverRefused",
		fmt.Sprintf("the primary %s and its node %s are silent, but bex starts no failover: %s", w.pod.Name, w.pod.Spec.NodeName, detail))
}

func (f *DatabaseNodeFailover) tell(ctx context.Context, w *watchedPrimary, outcome, eventType, reason, message string) {
	f.told[w.key] = outcome
	logf.FromContext(ctx).Info(message, "database", w.key, "outcome", outcome)
	if f.Recorder != nil {
		f.Recorder.Event(w.db, eventType, reason, message)
	}
}

func (f *DatabaseNodeFailover) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func newCNPGCluster() *unstructured.Unstructured {
	cluster := &unstructured.Unstructured{}
	cluster.SetGroupVersionKind(cnpgClusterGVK)
	return cluster
}

// patchTargetPrimary names target the Cluster's target primary, which its
// instance managers carry out as a switchover: the present primary stops if it
// still can, and target promotes itself once it holds the primary's Lease.
func patchTargetPrimary(
	ctx context.Context, c client.Client, cluster *unstructured.Unstructured, target string, opts ...client.MergeFromOption,
) error {
	named := cluster.DeepCopy()
	if err := unstructured.SetNestedField(named.Object, target, "status", "targetPrimary"); err != nil {
		return err
	}
	return c.Status().Patch(ctx, named, client.MergeFromWithOptions(cluster, opts...))
}

// InstanceManagerAnswers reports whether CloudNativePG's instance manager at
// podIP answers.
func InstanceManagerAnswers(ctx context.Context, podIP string) bool {
	return answersTLS(ctx, net.JoinHostPort(podIP, cnpgInstanceManagerStatusPort))
}

// answersTLS reports whether whatever listens at address completes its side of
// a TLS handshake. A frozen node's kernel still accepts connections, so an open
// port alone proves nothing. The certificate goes unverified on purpose:
// whoever answers, the address is not silent, and an answer only ever holds a
// failover back.
func answersTLS(ctx context.Context, address string) bool {
	ctx, cancel := context.WithTimeout(ctx, primaryAnswerTimeout)
	defer cancel()
	conn, err := netutil.SafeDialContextFunc(primaryAnswerTimeout, netutil.UnsafeMetadataIP)(ctx, "tcp", address)
	if err != nil {
		return false
	}
	defer func() { _ = conn.Close() }()
	err = tls.Client(conn, &tls.Config{ServerName: "primary", MinVersion: tls.VersionTLS12}).HandshakeContext(ctx)
	_, unverified := errors.AsType[*tls.CertificateVerificationError](err)
	return err == nil || unverified
}
