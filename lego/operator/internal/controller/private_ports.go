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
	"fmt"
	"slices"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/portscan"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's private network (render.com/docs/private-network; ADR089 D3 phase
// 2, w3/m273, w3/m276): a web or private service receives private traffic on
// any port it binds, up to 75, and a web service's port 10000 always reaches
// its primary HTTP server. bex publishes both on the stable ClusterIP Services
// and lists the listeners in openPorts. The listeners are a Ready instance's
// own socket table, read by the listener reader on its node (w6/m530,
// listener_reads.go), or, for a node without a reader, the w8/177 connect
// sweep of the pod IP. Either way a loopback-only listener is never found.

// privatePortScanInterval spaces the scans of one service once its current
// revision has been scanned, while its listeners keep changing (it doubles
// after each sweep that finds no change, up to privatePortBackoffDoublings), so
// a listener opened after readiness is published within one interval.
const privatePortScanInterval = 2 * time.Minute

const (
	// privatePortBackoffDoublings caps the spacing of a service whose
	// listeners hold still at 2, 4, 8 and 16 minutes. A sweep dials thousands
	// of ports of the pod for its whole 15 s timeout, so sweeping every
	// service every two minutes was 93% of the manager's CPU (w21/m421 t002).
	// A reader's read costs far less (w6/m530); the cadence is unchanged.
	privatePortBackoffDoublings = 3
	// privatePortRescanSlots is how many rescans of an already-swept revision
	// run at once, so the manager's CPU for sweeps has a ceiling whatever the
	// number of services. A new revision's first sweep, which gates what the
	// service publishes, never waits for one.
	privatePortRescanSlots = 2
)

// privatePortHistory is how long a revision's listeners have held still.
type privatePortHistory struct {
	revision string
	stable   int
}

// privatePortHistoryOf is key's history for revision: zero for another one.
func (r *AppReconciler) privatePortHistoryOf(key, revision string) privatePortHistory {
	if v, ok := r.privatePortStable.Load(key); ok {
		if h := v.(privatePortHistory); h.revision == revision {
			return h
		}
	}
	return privatePortHistory{revision: revision}
}

// privatePortRescanEvery is the spacing before key's next rescan of revision.
func (r *AppReconciler) privatePortRescanEvery(key, revision string) time.Duration {
	every := privatePortScanInterval
	if r.portDetectEvery > 0 {
		every = r.portDetectEvery
	}
	return every << min(r.privatePortHistoryOf(key, revision).stable, privatePortBackoffDoublings)
}

// notePrivateSweep records whether a finished sweep found the listeners the
// record already held: a failed sweep proves nothing and changes nothing.
func (r *AppReconciler) notePrivateSweep(key, revision string, prev, next *appv1alpha1.RuntimePortsStatus) {
	if next == nil {
		return
	}
	h := r.privatePortHistoryOf(key, revision)
	if prev != nil && prev.Revision == revision && slices.Equal(prev.Ports, next.Ports) {
		h.stable++
	} else {
		h.stable = 0
	}
	r.privatePortStable.Store(key, h)
}

// acquireRescanSlot takes one of the rescan slots without waiting; a pass that
// finds none leaves the rescan to its next pass.
func (r *AppReconciler) acquireRescanSlot() (release func(), ok bool) {
	if r.privatePortRescans.Add(1) > privatePortRescanSlots {
		r.privatePortRescans.Add(-1)
		return nil, false
	}
	return func() { r.privatePortRescans.Add(-1) }, true
}

// discoverPrivatePorts scans a web or private service's current revision when
// a scan is due and records what it binds in status.runtimePorts. rolloutDone
// clears the previous revision's retained ports: no instance serving them
// remains. A changed set is written to both stable Services before status
// records it, so openPorts never names a port the hostname does not serve.
func (r *AppReconciler) discoverPrivatePorts(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, port int, rolloutDone bool) error {
	if !app.Spec.InternallyAddressable() {
		app.Status.RuntimePorts = nil
		return nil
	}
	next := r.scanPrivatePorts(ctx, app, dep)
	if next == nil {
		next = app.Status.RuntimePorts.DeepCopy()
	}
	if rolloutDone && next != nil {
		next.Retained = nil
	}
	if equality.Semantic.DeepEqual(next, app.Status.RuntimePorts) {
		return nil
	}
	projected := app.DeepCopy()
	projected.Status.RuntimePorts = next
	if !slices.Equal(projected.OpenPorts(), app.OpenPorts()) {
		if err := r.applyClusterIPService(ctx, projected, app.Name, port); err != nil {
			return err
		}
		if err := r.reconcileSlugService(ctx, projected, port); err != nil {
			return err
		}
		logf.FromContext(ctx).Info("private network listeners changed", "app", app.Name,
			"openPorts", projected.OpenPorts(), "was", app.OpenPorts())
	}
	app.Status.RuntimePorts = next
	return nil
}

// privatePortSweep is one listener sweep of a service's revision, run off the
// reconcile worker. next is set before done closes; nil means the sweep proved
// nothing and the last record stands.
type privatePortSweep struct {
	uid      types.UID
	revision string
	done     chan struct{}
	next     *appv1alpha1.RuntimePortsStatus
}

// scanPrivatePorts returns the new runtime-port record, or nil when no sweep
// finished since the last pass: none was due, no instance was Ready, the sweep
// is still running, or it failed (the last record stands).
//
// The sweep runs in the background (w4/665). Tenant pods drop probes to
// closed ports, so a full sweep never finishes and always lasts the whole
// portDetectTimeout. Run inside the pass, every Running web and private
// service held one of the App controller's two workers for 15 s every two
// minutes: the workers stayed saturated, and every other App's deploy waited
// 20–90 s in the queue behind those sweeps. A pass now starts the sweep, and
// the pass its end wakes takes the record.
func (r *AppReconciler) scanPrivatePorts(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment) *appv1alpha1.RuntimePortsStatus {
	revision := dep.Spec.Template.Labels[labelRevision]
	if !r.readsListeners() || revision == "" {
		return nil
	}
	key := app.Namespace + "/" + app.Name
	if v, ok := r.privatePortSweeps.Load(key); ok {
		sweep := v.(*privatePortSweep)
		select {
		case <-sweep.done:
		default:
			return nil // still sweeping
		}
		r.privatePortSweeps.Delete(key)
		if sweep.uid == app.UID && sweep.revision == revision {
			r.notePrivateSweep(key, revision, app.Status.RuntimePorts, sweep.next)
			return sweep.next
		}
		// A revision this App no longer runs: its new one is due at once below.
	}
	prev := app.Status.RuntimePorts
	sameRevision := prev != nil && prev.Revision == revision
	if last, ok := r.privatePortScanned.Load(key); ok && sameRevision && time.Since(last.(time.Time)) < r.privatePortRescanEvery(key, revision) {
		return nil
	}
	// A rescan of a revision already scanned waits until the App is Running: a
	// wake keeps its revision, and the sweep (up to portDetectTimeout) on the
	// pass that first sees the woken pod Ready held Running and Ready=True back
	// while that pod was already serving (w4/517). The known listeners stand.
	if sameRevision && app.Status.Phase != appv1alpha1.PhaseRunning {
		return nil
	}
	pod := r.readyPod(ctx, dep, revision)
	if pod == nil {
		return nil
	}
	release := func() {}
	if sameRevision {
		slot, ok := r.acquireRescanSlot()
		if !ok {
			return nil
		}
		release = slot
	}
	r.privatePortScanned.Store(key, time.Now())
	sweep := &privatePortSweep{uid: app.UID, revision: revision, done: make(chan struct{})}
	r.privatePortSweeps.Store(key, sweep)
	snapshot := app.DeepCopy()
	go func() {
		defer release()
		sweep.next = r.sweepPrivatePorts(context.WithoutCancel(ctx), snapshot, revision, pod)
		close(sweep.done) // before the wake, so the woken pass finds the record
		r.wakeApp(client.ObjectKeyFromObject(snapshot))
	}()
	return nil
}

// wakeApp enqueues an App whose background work ended. A full channel drops the
// wake, which it reports, and the App's own requeue takes the result.
func (r *AppReconciler) wakeApp(app client.ObjectKey) bool {
	if r.appWoken == nil {
		return true
	}
	select {
	case r.appWoken <- event.GenericEvent{Object: &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}}:
		return true
	default:
		return false
	}
}

// wakeAppAfter enqueues app once wait has passed, for a pass with no requeue of
// its own to take the step that is due then. No other pass may come for hours,
// so it tries a dropped wake again.
func (r *AppReconciler) wakeAppAfter(app *appv1alpha1.App, wait time.Duration) {
	key := client.ObjectKeyFromObject(app)
	var wake func()
	wake = func() {
		if !r.wakeApp(key) {
			time.AfterFunc(time.Second, wake)
		}
	}
	time.AfterFunc(wait, wake)
}

// sweepPrivatePorts reads the listeners of pod, a Ready instance of app's
// revision, and returns the runtime-port record the read proves; nil when it
// failed. A reader's answer is complete; only a sweep can be partial.
func (r *AppReconciler) sweepPrivatePorts(ctx context.Context, app *appv1alpha1.App, revision string, pod *corev1.Pod) *appv1alpha1.RuntimePortsStatus {
	prev := app.Status.RuntimePorts
	sameRevision := prev != nil && prev.Revision == revision
	open, err := r.podListeners(ctx, pod, r.fullSweep)
	partial := errors.Is(err, portscan.ErrPartial)
	if err != nil && !partial {
		logf.FromContext(ctx).Info("private network port scan failed; keeping the last listeners", "app", app.Name, "error", err.Error())
		return nil
	}
	found := listenerSet(open.Ports)
	next := &appv1alpha1.RuntimePortsStatus{Revision: revision, Ports: found}
	network := releaseNetwork(app, revision)
	if partial {
		// The sweep did not reach every port. A rescan may add, and a new
		// release's first record keeps its image's declared ports as unproven;
		// either way a declared port the direct check shows nothing binds goes.
		switch {
		case sameRevision:
			next.Ports = mergePorts(prev.Ports, found)
		case network != nil:
			next.Ports = mergePorts(found, network.Ports)
		}
		next.Ports = capPorts(withoutPorts(next.Ports, r.declaredPortsClosed(ctx, pod.Status.PodIP, network, next.Ports, found)))
	}
	if sameRevision {
		next.Retained = prev.Retained
		return next
	}
	if prev != nil {
		// A new revision: the old instances still serve what they bound until
		// the rollout replacing them completes.
		next.Retained = capPorts(withoutPorts(mergePorts(prev.Ports, prev.Retained), next.Ports))
	}
	return next
}

// declaredCheckTimeout bounds the direct check of a release's declared ports
// after its sweep ran out of time. ScanPorts dials 64 at once with a 400 ms
// connect timeout, so 75 declared ports and a control finish in two rounds.
const declaredCheckTimeout = 3 * time.Second

// releaseNetwork is the image network of the release at revision: the
// candidate's, else the serving one's; nil when neither is that release.
func releaseNetwork(app *appv1alpha1.App, revision string) *appv1alpha1.ImageNetworkStatus {
	for _, network := range []*appv1alpha1.ImageNetworkStatus{app.Status.ImageNetwork, app.Status.ServingNetwork} {
		if network != nil && network.Revision == revision {
			return network
		}
	}
	return nil
}

// declaredPortsClosed is the ports of listed that network declares, that a
// sweep which ran out of time did not find, and that a direct connect shows
// nothing binds (w3/m276 t008). Closed ports that drop probes keep a
// production sweep from finishing, so without this an image-declared port
// nothing listens on stayed in openPorts for the life of its release. A port
// the sweep found open, the primary when it can, is dialed in the same pass as
// a control: unless it answers, the pod is not answering and the check proves
// nothing.
func (r *AppReconciler) declaredPortsClosed(ctx context.Context, ip string, network *appv1alpha1.ImageNetworkStatus, listed, found []int32) []int32 {
	bounded, ok := r.PortScanner.(portsScanner)
	if !ok || network == nil || len(found) == 0 {
		return nil
	}
	unproven := withoutPorts(slices.DeleteFunc(slices.Clone(listed), func(p int32) bool { return !slices.Contains(network.Ports, p) }), found)
	if len(unproven) == 0 {
		return nil
	}
	control := found[0]
	if slices.Contains(found, network.PrimaryPort) {
		control = network.PrimaryPort
	}
	dial := []int{int(control)}
	for _, p := range unproven {
		dial = append(dial, int(p))
	}
	checkCtx, cancel := context.WithTimeout(ctx, declaredCheckTimeout)
	defer cancel()
	open, err := bounded.ScanPorts(checkCtx, ip, dial)
	if err != nil || !slices.Contains(open, int(control)) {
		return nil
	}
	return withoutPorts(unproven, listenerSet(open))
}

// detectPrivatePrimary rescues the release of a private image-port service
// whose process never binds the primary its image declares (w3/m273 t010):
// Render serves a private service on the port it binds, but the probe targets
// the declared primary, and scanPrivatePorts reads only Ready instances.
// While the TCP check fails for a service with no PORT or configured port, it
// scans the unready candidate; when the primary is closed and the same other
// listener (3000 if open, else the lowest) answers two scans in a row, that
// listener becomes the candidate network's primary and joins its ports, so
// the next pass probes and publishes on it. It returns text for the stall
// message: between scans, the last scan's.
func (r *AppReconciler) detectPrivatePrimary(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment, port int) string {
	if !r.privatePrimaryRescueApplies(app, dep, port) {
		return ""
	}
	key, pod := r.dueUnreadyScan(ctx, app, dep)
	if pod == nil {
		return r.replayPortHint(ctx, key, dep, port)
	}
	return r.keepPortHint(key, pod, port, r.scanForPrivatePrimary(ctx, app, key, pod, port))
}

// privatePrimaryRescueApplies reports whether the release still needs its
// private primary rescued: the service can be scanned, has neither a PORT nor
// a configured port, and its image network is the serving release's with no
// rollout still in flight.
func (r *AppReconciler) privatePrimaryRescueApplies(app *appv1alpha1.App, dep *appsv1.Deployment, port int) bool {
	network := app.Status.ImageNetwork
	if !r.readsListeners() || !app.Spec.UsesImagePorts() || app.Spec.HTTPHealthCheckPath() != "" {
		return false
	}
	if _, configured := app.ConfiguredImagePort(); configured {
		return false
	}
	return network != nil && int(network.PrimaryPort) == port &&
		network.Revision == releaseRevision(app) &&
		dep.Spec.Template.Labels[labelRevision] == network.Revision &&
		rolloutDeadline(app, dep) == nil
}

// scanForPrivatePrimary is detectPrivatePrimary's read of pod.
func (r *AppReconciler) scanForPrivatePrimary(ctx context.Context, app *appv1alpha1.App, key string, pod *corev1.Pod, port int) string {
	network := app.Status.ImageNetwork
	open, err := r.boundPortListeners(ctx, pod, port)
	if err != nil {
		logf.FromContext(ctx).Info("private primary port scan failed", "app", app.Name, "error", err.Error())
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintNoOpenServicePort, portParam(int32(port)))
	}
	found := listenerSet(open.Ports)
	if len(found) == 0 || slices.Contains(found, network.PrimaryPort) {
		return "" // nothing to choose, or the primary answers now and the check will pass
	}
	chosen := preferredPort(found)
	if !slices.Contains(network.Ports, chosen) && len(network.Ports) >= appv1alpha1.MaxImagePorts {
		return ""
	}
	if !r.candidateConfirmed(key, int(chosen)) {
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintListening, portParam(chosen))
	}
	logf.FromContext(ctx).Info("selected the port the process listens on as the private primary", "app", app.Name,
		"port", chosen, "was", network.PrimaryPort)
	network.PrimaryPort = chosen
	network.Ports = mergePorts(network.Ports, []int32{chosen})
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintListeningPrimary, portParam(chosen))
}

// listenerSet is a scan's answer as a sorted, deduplicated status set without
// reserved ports, within the CRD's 75 entries.
func listenerSet(open []int) []int32 {
	var ports []int32
	for _, p := range open {
		if p > 0 && p <= 65535 && !appv1alpha1.IsReservedImagePort(int32(p)) {
			ports = append(ports, int32(p))
		}
	}
	return capPorts(mergePorts(ports))
}

func mergePorts(sets ...[]int32) []int32 {
	out := slices.Concat(sets...)
	slices.Sort(out)
	return slices.Compact(out)
}

// withoutPorts is ports without any port in drop, as a new slice.
func withoutPorts(ports, drop []int32) []int32 {
	return slices.DeleteFunc(slices.Clone(ports), func(p int32) bool { return slices.Contains(drop, p) })
}

// capPorts bounds a set to the CRD's 75 entries; an empty set is nil, as
// status reads it back, so an unchanged record compares equal.
func capPorts(ports []int32) []int32 {
	if len(ports) == 0 {
		return nil
	}
	if len(ports) > appv1alpha1.MaxImagePorts {
		return ports[:appv1alpha1.MaxImagePorts]
	}
	return ports
}

// readyPod is a Ready, running pod of the given revision with an address, or nil.
func (r *AppReconciler) readyPod(ctx context.Context, dep *appsv1.Deployment, revision string) *corev1.Pod {
	if dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return nil
	}
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return nil
	}
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.DeletionTimestamp == nil && p.Status.Phase == corev1.PodRunning && p.Status.PodIP != "" &&
			p.Labels[labelRevision] == revision && podReady(p) {
			return p
		}
	}
	return nil
}

// wakeReadySince is when a parked App came back: the earliest Ready time of a
// Ready pod of its current revision, for an App whose Ready condition is about
// to flip from AutoHibernated or Suspended. The woken pod serves held requests
// from that moment, and the pass that writes Ready=True can land well after it
// (w4/517), so bex-api's woken/resumed event is stamped from this time. Zero
// (SetStatusCondition then stamps now) for any other transition, or with no
// such pod.
func (r *AppReconciler) wakeReadySince(ctx context.Context, app *appv1alpha1.App, dep *appsv1.Deployment) metav1.Time {
	cur := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if dep == nil || cur == nil || cur.Status != metav1.ConditionFalse ||
		(cur.Reason != reasonAutoHibernated && cur.Reason != reasonSuspended) ||
		dep.Spec.Selector == nil || len(dep.Spec.Selector.MatchLabels) == 0 {
		return metav1.Time{}
	}
	revision := dep.Spec.Template.Labels[labelRevision]
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(dep.Namespace), client.MatchingLabels(dep.Spec.Selector.MatchLabels)); err != nil {
		return metav1.Time{}
	}
	var since metav1.Time
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.DeletionTimestamp != nil || p.Labels[labelRevision] != revision {
			continue
		}
		for _, c := range p.Status.Conditions {
			if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue && !c.LastTransitionTime.IsZero() &&
				(since.IsZero() || c.LastTransitionTime.Before(&since)) {
				since = c.LastTransitionTime
			}
		}
	}
	// Never after the write itself, nor before the park it ends.
	if now := metav1.Now(); since.IsZero() || now.Before(&since) || since.Before(&cur.LastTransitionTime) {
		return metav1.Time{}
	}
	return since
}

// withPrivateNetworkPorts adds what a stable Service serves on the private
// network beyond the service's own ports: a web or private service's
// discovered listeners, each targeting itself, and a web service's port 10000
// targeting its primary port's own target (the serving listener or the image
// network's primary), which is how a caching web service's edge-cache tier
// reaches it whatever its port (w3/m489). An image that declares 10000 beside
// another primary has it retargeted, as Render routes 10000 to the primary
// HTTP server.
// Appended entries keep the first port, which release planning reads, first.
func withPrivateNetworkPorts(app *appv1alpha1.App, ports []corev1.ServicePort) []corev1.ServicePort {
	numbers := make([]int32, len(ports))
	for i, p := range ports {
		numbers[i] = p.Port
	}
	for _, n := range app.RuntimeOnlyPorts(numbers) {
		ports = append(ports, corev1.ServicePort{Name: fmt.Sprintf("tcp-%d", n), Port: n, TargetPort: intstr.FromInt32(n)})
	}
	if web := app.Spec.Type == "" || app.Spec.Type == appv1alpha1.TypeWebService; web && len(ports) > 0 {
		primary := ports[0].Port
		if network := app.ActiveImageNetwork(); network != nil {
			primary = network.PrimaryPort
		}
		at := slices.IndexFunc(ports, func(p corev1.ServicePort) bool { return p.Port == primary })
		if primary != appv1alpha1.PrivateHTTPPort && at >= 0 {
			target := ports[at].TargetPort
			if alias := slices.IndexFunc(ports, func(p corev1.ServicePort) bool { return p.Port == appv1alpha1.PrivateHTTPPort }); alias >= 0 {
				ports[alias].TargetPort = target
			} else {
				ports = append(ports, corev1.ServicePort{Name: fmt.Sprintf("tcp-%d", appv1alpha1.PrivateHTTPPort), Port: appv1alpha1.PrivateHTTPPort, TargetPort: target})
			}
		}
	}
	applyServicePortServerDefaults(ports)
	return ports
}
