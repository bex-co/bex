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
	"crypto/x509"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// useStaticTLSLayout rewrites a reconciled store into the layout an operator
// before w8/m134 wrote: the static listener (or none) in the template and no
// runtime switch.
func useStaticTLSLayout(t *testing.T, cl client.Client, kv *appv1alpha1.KeyValue, listening bool) {
	t.Helper()
	ctx := context.Background()
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, client.ObjectKeyFromObject(kv), &sts); err != nil {
		t.Fatal(err)
	}
	spec := &sts.Spec.Template.Spec
	c := &spec.Containers[slices.IndexFunc(spec.Containers, func(c corev1.Container) bool { return c.Name == keyValueContainerName })]
	if len(c.Args) > 4 && c.Args[0] == "sh" {
		c.Args = slices.Clone(c.Args[4:])
	}
	spec.Volumes = nil
	c.VolumeMounts = []corev1.VolumeMount{{Name: "data", MountPath: kvDataPath}}
	c.Ports = []corev1.ContainerPort{{ContainerPort: kvPort, Name: keyValueContainerName}}
	if listening {
		c.Args = append(c.Args, valkeyTLSArgs()...)
		c.Ports = append(c.Ports, corev1.ContainerPort{ContainerPort: kvTLSPort, Name: "valkey-tls"})
		c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: kvTLSVolume, MountPath: kvTLSMountPath, ReadOnly: true})
		spec.Volumes = []corev1.Volume{{Name: kvTLSVolume, VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{SecretName: keyValueTLSName(kv)},
		}}}
	}
	if err := cl.Update(ctx, &sts); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(kv), kv); err != nil {
		t.Fatal(err)
	}
	kv.Status.TLSRuntimeSwitch = false
	kv.Status.TLSListener = listening
	if err := cl.Status().Update(ctx, kv); err != nil {
		t.Fatal(err)
	}
}

// runtimeTLSFixture is a store reconciled through a fake API server, with its
// server's TLS listener stubbed to record each switch.
type runtimeTLSFixture struct {
	t        *testing.T
	ctx      context.Context
	cl       client.Client
	r        *KeyValueReconciler
	kv       *appv1alpha1.KeyValue
	nn       types.NamespacedName
	result   reconcile.Result
	calls    []bool
	template *corev1.PodTemplateSpec
	spec     *appsv1.StatefulSetSpec

	listening bool              // the server's TLS listener is open
	files     *x509.Certificate // the certificate projected into the pod
	served    *x509.Certificate // the certificate the server last read from there
	readErr   error             // what reading the listener's state fails with
	switchErr error             // what a switch fails with
	servedErr error             // what a handshake with the listener fails with
	nudges    []string          // each annotKVTLSSwitch written to the pod
	nudgeErr  error             // what the API server refuses that write with
	slowNode  bool              // that write brings no files
}

func newRuntimeTLSFixture(t *testing.T) *runtimeTLSFixture {
	f := &runtimeTLSFixture{t: t, ctx: context.Background(), nn: types.NamespacedName{Name: "cache-kv", Namespace: "default"}}
	t.Cleanup(func() { forgetServedCertificateFailures(f.nn) })
	f.kv = &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "cache-kv", Namespace: "default", UID: "kv-runtime-tls"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff},
	}
	// The API server assigns every object a UID; the Certificate's lifetime
	// cleanup relies on it.
	f.cl = fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(f.kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if obj.GetUID() == "" {
				obj.SetUID(types.UID("uid-" + obj.GetName()))
			}
			return c.Create(ctx, obj, opts...)
		},
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if _, ok := obj.(*corev1.Pod); ok {
				if f.nudgeErr != nil {
					return f.nudgeErr
				}
				f.nudges = append(f.nudges, obj.GetAnnotations()[annotKVTLSSwitch])
				if !f.slowNode {
					f.projectCertificate()
				}
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	}).Build()
	dialed := func(pod *corev1.Pod, platform *corev1.Secret) {
		if pod.Status.PodIP != "10.0.0.7" || platform.Name != "cache-kv-platform" {
			t.Fatalf("dialed pod %q as %q", pod.Status.PodIP, platform.Name)
		}
	}
	f.r = &KeyValueReconciler{Client: f.cl, Scheme: f.cl.Scheme(), KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod",
		readTLS: func(_ context.Context, pod *corev1.Pod, platform *corev1.Secret) (bool, error) {
			dialed(pod, platform)
			return f.listening, f.readErr
		},
		switchTLS: func(_ context.Context, pod *corev1.Pod, platform *corev1.Secret, on bool) error {
			dialed(pod, platform)
			f.calls = append(f.calls, on)
			if f.switchErr == nil {
				f.listening, f.served = on, f.files
			}
			return f.switchErr
		},
		servedTLS: func(_ context.Context, pod *corev1.Pod) (*x509.Certificate, error) {
			if pod.Status.PodIP != "10.0.0.7" || !f.listening {
				t.Fatalf("a handshake with pod %q, listening %v", pod.Status.PodIP, f.listening)
			}
			return f.served, f.servedErr
		}}
	return f
}

func (f *runtimeTLSFixture) reconcileTwice() {
	f.t.Helper()
	for range 2 {
		var err error
		if f.result, err = f.r.Reconcile(f.ctx, reconcile.Request{NamespacedName: f.nn}); err != nil {
			f.t.Fatalf("reconcile: %v", err)
		}
	}
	if err := f.cl.Get(f.ctx, f.nn, f.kv); err != nil {
		f.t.Fatal(err)
	}
}

func (f *runtimeTLSFixture) setPublic(public bool) {
	f.t.Helper()
	if err := f.cl.Get(f.ctx, f.nn, f.kv); err != nil {
		f.t.Fatal(err)
	}
	f.kv.Spec.Public = public
	f.kv.Spec.IPAllowList = nil
	if public {
		f.kv.Spec.IPAllowList = []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.7/32", Description: "qa"}}
	}
	if err := f.cl.Update(f.ctx, f.kv); err != nil {
		f.t.Fatal(err)
	}
	f.reconcileTwice()
}

func (f *runtimeTLSFixture) statefulSet() *appsv1.StatefulSet {
	f.t.Helper()
	sts := &appsv1.StatefulSet{}
	if err := f.cl.Get(f.ctx, f.nn, sts); err != nil {
		f.t.Fatal(err)
	}
	return sts
}

// startPod stands in for the StatefulSet controller: one serving pod.
func (f *runtimeTLSFixture) startPod() {
	f.t.Helper()
	sts := f.statefulSet()
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "cache-kv-0", Namespace: "default", Labels: map[string]string{labelKeyValue: "cache-kv"},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sts, appsv1.SchemeGroupVersion.WithKind("StatefulSet"))}},
		Spec:   *sts.Spec.Template.Spec.DeepCopy(),
		Status: corev1.PodStatus{PodIP: "10.0.0.7", Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}},
	}
	if err := f.cl.Create(f.ctx, pod); err != nil {
		f.t.Fatal(err)
	}
	f.reconcileTwice()
	sts = f.statefulSet()
	f.template, f.spec = sts.Spec.Template.DeepCopy(), sts.Spec.DeepCopy()
}

// issueCertificate stands in for cert-manager writing the Secret.
func (f *runtimeTLSFixture) issueCertificate() {
	f.t.Helper()
	if err := f.cl.Create(f.ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: keyValueTLSName(f.kv), Namespace: "default", Labels: map[string]string{execution.LabelKeyValueUID: string(f.kv.UID)}},
		Type:       corev1.SecretTypeTLS,
		Data:       newCertificateData(f.t),
	}); err != nil {
		f.t.Fatal(err)
	}
}

func newCertificateData(t *testing.T) map[string][]byte {
	certPEM, keyPEM := selfSignedValkeyCertificate(t)
	return map[string][]byte{corev1.TLSCertKey: certPEM, corev1.TLSPrivateKeyKey: keyPEM}
}

// projectCertificate stands in for the kubelet writing the Secret's files.
func (f *runtimeTLSFixture) projectCertificate() {
	f.t.Helper()
	f.files = f.issued()
}

// issued is the certificate the Secret holds, as a handshake presents it.
func (f *runtimeTLSFixture) issued() *x509.Certificate {
	f.t.Helper()
	chain, err := certificateChain(f.certificateSecret())
	if err != nil {
		f.t.Fatal(err)
	}
	return chain[0]
}

// renewCertificate stands in for cert-manager writing the Secret again.
func (f *runtimeTLSFixture) renewCertificate() {
	f.t.Helper()
	secret := f.certificateSecret()
	secret.Data = newCertificateData(f.t)
	if err := f.cl.Update(f.ctx, secret); err != nil {
		f.t.Fatal(err)
	}
}

func (f *runtimeTLSFixture) certificateSecret() *corev1.Secret {
	f.t.Helper()
	secret := &corev1.Secret{}
	if err := f.cl.Get(f.ctx, types.NamespacedName{Name: keyValueTLSName(f.kv), Namespace: "default"}, secret); err != nil {
		f.t.Fatal(err)
	}
	return secret
}

func (f *runtimeTLSFixture) certificateErr() error {
	c := &unstructured.Unstructured{}
	c.SetGroupVersionKind(certManagerCertificateGVK)
	return f.cl.Get(f.ctx, types.NamespacedName{Name: keyValueTLSName(f.kv), Namespace: "default"}, c)
}

// unrolled fails the test if the StatefulSet's spec changed since the pod
// started: any template change restarts the store and empties a Persistence
// Off one. Its metadata may change: a record there restarts nothing.
func (f *runtimeTLSFixture) unrolled(step string) {
	f.t.Helper()
	sts := f.statefulSet()
	if !equality.Semantic.DeepEqual(sts.Spec, *f.spec) {
		f.t.Fatalf("%s changed the StatefulSet, which restarts the store:\nbefore %+v\nafter  %+v", step, f.template.Spec, sts.Spec.Template.Spec)
	}
}

func (f *runtimeTLSFixture) lastCall() any {
	if len(f.calls) == 0 {
		return nil
	}
	return f.calls[len(f.calls)-1]
}

// TestKeyValueRuntimeTLSSwitchRestartsNothing is w8/m134 t003: a store created
// private, with persistence off, starts with no TLS listener and no
// Certificate. Its first external enable opens the listener in the running
// process once the Secret exists, and disabling closes it; neither changes the
// pod template, so the StatefulSet never rolls and the keyspace survives.
func TestKeyValueRuntimeTLSSwitchRestartsNothing(t *testing.T) {
	synctest.Test(t, testKeyValueRuntimeTLSSwitchRestartsNothing)
}

func testKeyValueRuntimeTLSSwitchRestartsNothing(t *testing.T) {
	f := newRuntimeTLSFixture(t)
	f.reconcileTwice()
	if err := f.certificateErr(); !apierrors.IsNotFound(err) {
		t.Fatalf("a private store requested a certificate: %v", err)
	}
	f.startPod()
	if f.kv.Status.TLSListener || !f.kv.Status.TLSRuntimeSwitch || slices.Contains(f.calls, true) {
		t.Fatalf("private store: status %+v, switch calls %v", f.kv.Status, f.calls)
	}

	// Enabled: the Certificate is requested; until its Secret exists the
	// listener cannot open, so the store keeps serving and polls quickly.
	f.setPublic(true)
	f.unrolled("the first enable")
	if slices.Contains(f.calls, true) || f.kv.Status.TLSListener || f.kv.Status.ExternalHost != "cache-kv.kv.example.test" {
		t.Fatalf("enable before the certificate: status %+v, switch calls %v", f.kv.Status, f.calls)
	}
	if f.result.RequeueAfter == 0 || f.result.RequeueAfter > kvRuntimePendingRequeue {
		t.Fatalf("a pending listener requeues after %v", f.result.RequeueAfter)
	}
	if err := f.certificateErr(); err != nil {
		t.Fatalf("the enable requested no certificate: %v", err)
	}
	f.issueCertificate()
	f.reconcileTwice()
	time.Sleep(kvTLSProjectionWait)
	f.reconcileTwice()
	f.unrolled("opening the listener")
	if !f.kv.Status.TLSListener || f.lastCall() != true || f.kv.Status.Phase == appv1alpha1.KVPhaseFailed {
		t.Fatalf("issued certificate: status %+v, switch calls %v", f.kv.Status, f.calls)
	}

	// Disabled: tls-port 0 in the running process, and the Certificate goes.
	f.setPublic(false)
	f.unrolled("disabling external access")
	if f.kv.Status.TLSListener || f.lastCall() != false || f.kv.Status.ExternalHost != "" {
		t.Fatalf("disabled store: status %+v, switch calls %v", f.kv.Status, f.calls)
	}
	if err := f.certificateErr(); !apierrors.IsNotFound(err) {
		t.Fatalf("a private store kept its certificate: %v", err)
	}

	// Enabled again: the kept Secret opens the listener straight away.
	f.setPublic(true)
	f.unrolled("enabling external access again")
	if !f.kv.Status.TLSListener || f.lastCall() != true {
		t.Fatalf("re-enabled store: status %+v, switch calls %v", f.kv.Status, f.calls)
	}
}

// publicTLSFixture is a serving store with external access on and its
// certificate just issued, before the pass that sees it.
func publicTLSFixture(t *testing.T) *runtimeTLSFixture {
	f := newRuntimeTLSFixture(t)
	f.reconcileTwice()
	f.startPod()
	f.setPublic(true)
	if len(f.nudges) != 0 || len(f.calls) != 0 {
		t.Fatalf("before the certificate: nudges %q, switch calls %v", f.nudges, f.calls)
	}
	f.issueCertificate()
	return f
}

// expect asserts how many times the kubelet was asked for the certificate,
// each switch of the server, and whether the store reports its listener.
func (f *runtimeTLSFixture) expect(step string, nudges int, calls []bool, listening bool) {
	f.t.Helper()
	if len(f.nudges) != nudges || !slices.Equal(f.calls, calls) || f.kv.Status.TLSListener != listening {
		f.t.Fatalf("%s: nudges %q, want %d; switch calls %v, want %v; listener %v, want %v",
			step, f.nudges, nudges, f.calls, calls, f.kv.Status.TLSListener, listening)
	}
	f.unrolled(step)
	if !listening && (f.result.RequeueAfter == 0 || f.result.RequeueAfter > kvRuntimePendingRequeue) {
		f.t.Fatalf("%s: a pending listener requeues after %v", step, f.result.RequeueAfter)
	}
}

// w3-routine/272: a server told to open its listener before the kubelet has
// projected the certificate writes four error lines to the customer's log. The
// operator annotates the pod once per certificate, which brings the files, and
// opens the listener only after giving the kubelet the time to.
func TestKeyValueTLSListenerOpensOnceTheCertificateIsProjected(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := publicTLSFixture(t)
		f.reconcileTwice()
		f.expect("the certificate's first passes", 1, nil, false)
		if version, _, _ := strings.Cut(f.nudges[0], " "); version != f.certificateSecret().ResourceVersion {
			t.Fatalf("the pod was asked for %q, want the Secret's version %s", f.nudges[0], f.certificateSecret().ResourceVersion)
		}
		time.Sleep(kvTLSProjectionWait - time.Second)
		f.reconcileTwice()
		f.expect("passes within the wait", 1, nil, false)
		time.Sleep(time.Second)
		f.reconcileTwice()
		f.expect("after the wait", 1, []bool{true}, true)

		f.setPublic(false)
		f.renewCertificate()
		f.setPublic(true)
		f.expect("reopening with a certificate the pod was not asked for", 2, []bool{true, false}, false)
		time.Sleep(kvTLSProjectionWait)
		f.reconcileTwice()
		f.expect("after its wait", 2, []bool{true, false, true}, true)

		f.setPublic(false)
		f.setPublic(true)
		f.expect("reopening with the same certificate", 2, []bool{true, false, true, false, true}, true)
	})
}

// A store restarted while public starts with the files and its listener open,
// so its new pod is asked for nothing.
func TestKeyValueTLSListenerAlreadyOpenAsksForNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := publicTLSFixture(t)
		f.startListening()
		f.reconcileTwice()
		f.expect("a pod that started listening", 0, nil, true)
	})
}

// startListening stands in for a server started with the certificate mounted.
func (f *runtimeTLSFixture) startListening() {
	f.t.Helper()
	f.projectCertificate()
	f.listening, f.served = true, f.files
}

// staticTLSFixture is an older store whose template runs the static listener,
// serving its first certificate.
func staticTLSFixture(t *testing.T) *runtimeTLSFixture {
	f := newRuntimeTLSFixture(t)
	f.reconcileTwice()
	f.setPublic(true)
	useStaticTLSLayout(t, f.cl, f.kv, true)
	f.issueCertificate()
	f.startListening()
	f.startPod()
	if f.kv.Status.TLSRuntimeSwitch {
		t.Fatalf("the store left its static layout: %+v", f.kv.Status)
	}
	return f
}

// listeningTLSFixture is a store with the runtime switch, serving its first
// certificate.
func listeningTLSFixture(t *testing.T) *runtimeTLSFixture {
	f := publicTLSFixture(t)
	f.startListening()
	f.reconcileTwice()
	return f
}

// w4/882: Valkey never rereads its certificate files by itself, so a store
// that ran longer than its certificate presented an expired one. A renewal
// has the kubelet project the new files, then has the server read them, with
// the listener open and the pod template untouched throughout.
func TestKeyValueServesItsRenewedCertificate(t *testing.T) {
	for name, fixture := range map[string]func(*testing.T) *runtimeTLSFixture{
		"runtime switch":  listeningTLSFixture,
		"static listener": staticTLSFixture,
		"static listener kept while private": func(t *testing.T) *runtimeTLSFixture {
			f := staticTLSFixture(t)
			f.setPublic(false)
			return f
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := fixture(t)
				f.expect("the first certificate", 0, nil, true)
				if f.result.RequeueAfter <= kvRuntimePendingRequeue {
					t.Fatalf("a settled store is polled every %v", f.result.RequeueAfter)
				}

				f.renewCertificate()
				f.reconcileTwice()
				f.expect("the renewal's first passes", 1, nil, true)
				if f.result.RequeueAfter > kvRuntimePendingRequeue {
					t.Fatalf("a pending renewal requeues after %v", f.result.RequeueAfter)
				}
				time.Sleep(kvTLSProjectionWait)
				f.reconcileTwice()
				f.expect("after the wait", 1, []bool{true}, true)
				if !f.served.Equal(f.issued()) {
					t.Fatal("the listener still presents the previous certificate")
				}
				if f.result.RequeueAfter <= kvRuntimePendingRequeue {
					t.Fatalf("a renewed store is polled every %v", f.result.RequeueAfter)
				}
				if got := f.failures(); len(got) != 0 {
					t.Fatalf("a normal renewal counted failures: %v", got)
				}
			})
		})
	}
}

// A server told to read files the kubelet has not replaced yet accepts the
// previous ones again, so its answer alone does not end the renewal.
func TestKeyValueRenewalWaitsForASlowNode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := listeningTLSFixture(t)
		f.renewCertificate()
		f.slowNode = true
		f.reconcileTwice()
		time.Sleep(kvTLSProjectionWait)
		f.reconcileTwice()
		f.expect("files not replaced yet", 2, []bool{true}, true)
		f.projectCertificate()
		time.Sleep(kvTLSRefusedRetry)
		f.reconcileTwice()
		f.expect("the retry", 2, []bool{true, true}, true)
		if !f.served.Equal(f.issued()) {
			t.Fatal("the listener still presents the previous certificate")
		}
	})
}

// A listener that cannot be asked for its certificate keeps serving, and its
// pod is asked for nothing: what it presents is unknown, not outdated.
func TestKeyValueRenewalNeedsTheServedCertificate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := listeningTLSFixture(t)
		f.renewCertificate()
		f.servedErr = errors.New("dial tcp 10.0.0.7:6380: i/o timeout")
		f.reconcileTwice()
		f.expect("an unreachable listener", 0, nil, true)
		f.servedErr = nil
		f.reconcileTwice()
		f.expect("once it answers", 1, nil, true)
	})
}

// failures is what servedCertificateFailures counted for the store, by reason.
func (f *runtimeTLSFixture) failures() map[string]float64 {
	f.t.Helper()
	registry := prometheus.NewRegistry()
	registry.MustRegister(servedCertificateFailures)
	families, err := registry.Gather()
	if err != nil {
		f.t.Fatal(err)
	}
	counted := map[string]float64{}
	for _, family := range families {
		for _, m := range family.Metric {
			labels := map[string]string{}
			for _, l := range m.Label {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["namespace"] == f.nn.Namespace && labels["name"] == f.nn.Name {
				counted[labels["reason"]] = m.Counter.GetValue()
			}
		}
	}
	return counted
}

// A public store that keeps failing to take its renewed certificate, or to
// show which one it presents, is counted on every try, under the step that
// failed. It was only logged, so nothing told anyone before clients refused it.
func TestKeyValueCountsAServedCertificateItCannotEstablish(t *testing.T) {
	for reason, fail := range map[string]func(*runtimeTLSFixture){
		servedCertificateListener:  func(f *runtimeTLSFixture) { f.readErr = errors.New("dial tcp 10.0.0.7:6379: i/o timeout") },
		servedCertificateHandshake: func(f *runtimeTLSFixture) { f.servedErr = errors.New("dial tcp 10.0.0.7:6380: i/o timeout") },
		servedCertificateSwitch: func(f *runtimeTLSFixture) {
			f.renewCertificate()
			f.slowNode = true
		},
		servedCertificateSecret: func(f *runtimeTLSFixture) {
			secret := f.certificateSecret()
			secret.Data[corev1.TLSCertKey] = []byte("not a certificate")
			if err := f.cl.Update(f.ctx, secret); err != nil {
				f.t.Fatal(err)
			}
		},
	} {
		t.Run(reason, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := listeningTLSFixture(t)
				if got := f.failures(); len(got) != 0 {
					t.Fatalf("a healthy store counted %v", got)
				}
				fail(f)
				// KeyValueServedCertificateFailing needs more than 5 in 10
				// minutes, at the operator's own pace, from every one of them.
				for start := time.Now(); time.Since(start) < 10*time.Minute; time.Sleep(f.result.RequeueAfter) {
					var err error
					if f.result, err = f.r.Reconcile(f.ctx, reconcile.Request{NamespacedName: f.nn}); err != nil {
						t.Fatal(err)
					}
				}
				got := f.failures()
				t.Logf("ten minutes counted %v", got)
				if got[reason] <= 10 || len(got) != 1 {
					t.Fatalf("ten minutes of failures counted %v, want %q well above 5", got, reason)
				}
				f.reconcileTwice()
				if c := f.publicCertificate(); c.Status != metav1.ConditionTrue {
					t.Fatalf("the certificate it serves is still valid, but the store reads %s/%s", c.Status, c.Reason)
				}

				// The store's series go with it.
				if err := f.cl.Get(f.ctx, f.nn, f.kv); err != nil {
					t.Fatal(err)
				}
				f.kv.Finalizers = nil
				if err := f.cl.Update(f.ctx, f.kv); err != nil {
					t.Fatal(err)
				}
				if err := f.cl.Delete(f.ctx, f.kv); err != nil {
					t.Fatal(err)
				}
				if _, err := f.r.Reconcile(f.ctx, reconcile.Request{NamespacedName: f.nn}); err != nil {
					t.Fatal(err)
				}
				if got := f.failures(); len(got) != 0 {
					t.Fatalf("a deleted store still exports %v", got)
				}
			})
		})
	}
}

// Nobody reaches the listener a store keeps while private, and a suspended
// store runs none, so neither counts a failure.
func TestKeyValueCountsNoCertificateFailureNobodyMeets(t *testing.T) {
	for name, quiet := range map[string]func(*runtimeTLSFixture){
		"private": func(f *runtimeTLSFixture) { f.setPublic(false) },
		"suspended": func(f *runtimeTLSFixture) {
			f.kv.Spec.Suspended = true
			if err := f.cl.Update(f.ctx, f.kv); err != nil {
				f.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				f := staticTLSFixture(t)
				quiet(f)
				f.renewCertificate()
				f.servedErr = errors.New("dial tcp 10.0.0.7:6380: i/o timeout")
				f.reconcileTwice()
				if got := f.failures(); len(got) != 0 {
					t.Fatalf("counted %v", got)
				}
			})
		})
	}
}

func (f *runtimeTLSFixture) publicCertificate() metav1.Condition {
	f.t.Helper()
	c := meta.FindStatusCondition(f.kv.Status.Conditions, appv1alpha1.ConditionPublicCertificateReady)
	if c == nil {
		f.t.Fatal("a public store carries no PublicCertificateReady condition")
	}
	return *c
}

// The condition follows the certificate the store presents. A renewal it has
// not taken yet changes nothing while the previous one is valid, and once that
// expires the store stops reading trusted, however new the Secret's is.
func TestKeyValuePublicCertificateFollowsTheServedOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := listeningTLSFixture(t)
		issued := f.publicCertificate()
		unchanged := func(step string) {
			t.Helper()
			if got := f.publicCertificate(); got != issued {
				t.Fatalf("%s: condition %+v, want it left at %+v", step, got, issued)
			}
		}
		if issued.Status != metav1.ConditionTrue {
			t.Fatalf("a serving store reads %+v", issued)
		}

		// Half an hour before the served certificate ends, a renewal the store
		// does not take.
		time.Sleep(30 * time.Minute)
		f.renewCertificate()
		f.slowNode = true
		f.reconcileTwice()
		unchanged("a renewal waiting for its files")
		time.Sleep(kvTLSProjectionWait)
		f.reconcileTwice()
		unchanged("a renewal not taken")

		time.Sleep(30 * time.Minute)
		f.reconcileTwice()
		stuck := f.publicCertificate()
		if stuck.Status != metav1.ConditionFalse || stuck.Reason != reasonRenewalNotServed {
			t.Fatalf("a store serving an expired certificate reads %s/%s, want False/%s", stuck.Status, stuck.Reason, reasonRenewalNotServed)
		}
		if !f.kv.Status.TLSListener {
			t.Fatal("the listener was reported closed")
		}
		f.servedErr = errors.New("dial tcp 10.0.0.7:6380: i/o timeout")
		f.reconcileTwice()
		if got := f.publicCertificate(); got != stuck {
			t.Fatalf("one unread pass turned %+v into %+v", stuck, got)
		}

		f.servedErr = nil
		f.projectCertificate()
		time.Sleep(kvTLSRefusedRetry)
		f.reconcileTwice()
		if got := f.publicCertificate(); got.Status != metav1.ConditionTrue || got.Reason != appv1alpha1.ReasonPublicCertificateIssued {
			t.Fatalf("a store that took its renewal reads %s/%s", got.Status, got.Reason)
		}
	})
}

type valkeyRefusal string

func (e valkeyRefusal) Error() string { return string(e) }
func (valkeyRefusal) RedisError()     {}

// A server that still refuses is asked again after kvTLSRefusedRetry, not on
// every pass, and the kubelet is asked for the files again. One that could not
// be reached wrote nothing to the customer's log, so the next pass retries.
func TestKeyValueTLSListenerRetriesARefusalLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := publicTLSFixture(t)
		f.reconcileTwice()
		time.Sleep(kvTLSProjectionWait)
		f.switchErr = valkeyRefusal("ERR CONFIG SET failed (possibly related to argument 'tls-port') - Unable to update TLS configuration. Check server logs.")
		f.reconcileTwice()
		f.expect("the refusal", 2, []bool{true}, false)
		for range 5 {
			time.Sleep(kvRuntimePendingRequeue)
			f.reconcileTwice()
		}
		f.expect("passes after the refusal", 2, []bool{true}, false)

		f.switchErr = errors.New("dial tcp 10.0.0.7:6379: i/o timeout")
		time.Sleep(kvRuntimePendingRequeue)
		f.reconcileTwice()
		f.expect("an unreachable server", 2, []bool{true, true, true}, false)
		f.switchErr = nil
		f.reconcileTwice()
		f.expect("the retry", 2, []bool{true, true, true, true}, true)
	})
}

// A pod the operator may not annotate gets the files on the kubelet's own
// schedule, so its listener is tried on every pass and still opens.
func TestKeyValueTLSListenerOpensWithoutTheAnnotation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := publicTLSFixture(t)
		f.nudgeErr = apierrors.NewForbidden(corev1.Resource("pods"), "cache-kv-0", errors.New("denied by policy"))
		f.switchErr = valkeyRefusal("ERR CONFIG SET failed")
		f.reconcileTwice()
		f.expect("a denied annotation", 0, []bool{true, true}, false)
		f.switchErr = nil
		f.projectCertificate()
		f.reconcileTwice()
		f.expect("once the files are there", 0, []bool{true, true, true}, true)
	})
}

// TestKeyValueTLSWrapperStartsTheListenerFromTheMountedCertificate runs the
// pod's real start command with a stand-in valkey-server: a pod (re)started
// while the certificate is mounted starts the listener, one started without
// it does not, and the server args pass through verbatim either way.
func TestKeyValueTLSWrapperStartsTheListenerFromTheMountedCertificate(t *testing.T) {
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "wrap-kv", Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff},
	}
	plan, storage := resolveKVPlan(kv.Spec)
	sts := &appsv1.StatefulSet{}
	applyKeyValueStatefulSet(sts, kv, keyValueIntentFor(kv, plan, storage, "kv.example.test", false, true))
	container := sts.Spec.Template.Spec.Containers[0]
	volume := keyValueTLSVolume(sts.Spec.Template.Spec.Volumes)
	if volume == nil || volume.Secret.SecretName != keyValueTLSName(kv) || volume.Secret.Optional == nil || !*volume.Secret.Optional {
		t.Fatalf("certificate volume %+v, want the store's TLS Secret mounted optional", volume)
	}
	if !slices.ContainsFunc(container.VolumeMounts, func(m corev1.VolumeMount) bool {
		return m.Name == kvTLSVolume && m.MountPath == kvTLSMountPath && m.ReadOnly
	}) {
		t.Fatalf("server mounts %+v", container.VolumeMounts)
	}
	if len(container.Command) != 0 || container.Args[0] != "sh" || container.Args[1] != "-c" || container.Args[3] != "valkey-server" {
		t.Fatalf("the server must start through the image entrypoint and the wrapper: %q %q", container.Command, container.Args[:4])
	}
	server := container.Args[4:]
	if !slices.Equal(server, append(valkeyArgs(kv.Spec, plan, kv.Name), "--dir", "/tmp")) {
		t.Fatalf("server args %q", server)
	}

	dir := t.TempDir()
	tlsDir, bin := filepath.Join(dir, "tls"), filepath.Join(dir, "bin")
	for _, d := range []string{tlsDir, bin} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The stand-in prints one argument per line, so empty ones stay visible.
	if err := os.WriteFile(filepath.Join(bin, "valkey-server"), []byte("#!/bin/sh\nfor a in \"$@\"; do printf '[%s]\\n' \"$a\"; done\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	start := func() []string {
		t.Helper()
		script := strings.ReplaceAll(container.Args[2], kvTLSMountPath+"/", tlsDir+"/")
		cmd := exec.Command("sh", append([]string{"-c", script, "valkey-server"}, server...)...)
		cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("wrapper: %v\n%s", err, out)
		}
		return strings.Split(strings.TrimSpace(string(out)), "\n")
	}
	bracket := func(args []string) []string {
		out := make([]string, len(args))
		for i, a := range args {
			out[i] = "[" + a + "]"
		}
		return out
	}
	if got := start(); !slices.Equal(got, bracket(server)) {
		t.Fatalf("started without a certificate: %q, want the server args only", got)
	}
	// The kubelet projects the Secret's keys as files.
	for _, f := range []string{corev1.TLSCertKey, corev1.TLSPrivateKeyKey} {
		if err := os.WriteFile(filepath.Join(tlsDir, f), []byte("pem"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	flags := strings.Split(strings.ReplaceAll(strings.Join(valkeyTLSArgs(), "\n"), kvTLSMountPath+"/", tlsDir+"/"), "\n")
	if got := start(); !slices.Equal(got, bracket(append(slices.Clone(server), flags...))) {
		t.Fatalf("restarted with the certificate mounted: %q, want the listener flags appended", got)
	}
}

// TestKeyValueTLSRuntimeLayoutLeavesOlderStoresAlone: the operator upgrade
// must restart no running store. Only a new StatefulSet, one already
// switching, or an older store's first enable (which restarts anyway) uses
// the runtime switch.
func TestKeyValueTLSRuntimeLayoutLeavesOlderStoresAlone(t *testing.T) {
	existing := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{ResourceVersion: "7"}}
	switching := existing.DeepCopy()
	switching.Spec.Template.Spec.Volumes = []corev1.Volume{{Name: kvTLSVolume, VolumeSource: corev1.VolumeSource{
		Secret: &corev1.SecretVolumeSource{SecretName: "s", Optional: new(true)}}}}
	static := existing.DeepCopy()
	static.Spec.Template.Spec.Volumes = []corev1.Volume{{Name: kvTLSVolume, VolumeSource: corev1.VolumeSource{
		Secret: &corev1.SecretVolumeSource{SecretName: "s"}}}}
	for name, tc := range map[string]struct {
		sts       *appsv1.StatefulSet
		spec      appv1alpha1.KeyValueSpec
		status    appv1alpha1.KeyValueStatus
		listening bool
		want      bool
	}{
		"new store":                        {&appsv1.StatefulSet{}, appv1alpha1.KeyValueSpec{}, appv1alpha1.KeyValueStatus{}, false, true},
		"already switching":                {switching, appv1alpha1.KeyValueSpec{}, appv1alpha1.KeyValueStatus{}, false, true},
		"status says switching":            {existing, appv1alpha1.KeyValueSpec{}, appv1alpha1.KeyValueStatus{TLSRuntimeSwitch: true}, false, true},
		"older private store":              {existing, appv1alpha1.KeyValueSpec{}, appv1alpha1.KeyValueStatus{}, false, false},
		"older store, static listener":     {static, appv1alpha1.KeyValueSpec{Public: true}, appv1alpha1.KeyValueStatus{TLSListener: true}, true, false},
		"older private store's 1st enable": {existing, appv1alpha1.KeyValueSpec{Public: true}, appv1alpha1.KeyValueStatus{}, false, true},
	} {
		t.Run(name, func(t *testing.T) {
			kv := &appv1alpha1.KeyValue{Spec: tc.spec, Status: tc.status}
			if got := keyValueTLSRuntime(kv, tc.sts, "kv.example.test", tc.listening); got != tc.want {
				t.Fatalf("runtime switch = %v, want %v", got, tc.want)
			}
		})
	}
	if keyValueTemplateListens(switching) || !keyValueTemplateListens(static) {
		t.Fatal("an optional mount is the runtime switch, a required one the static listener")
	}
}

// The runtime enable and the startup flags are one configuration.
func TestValkeyTLSArgsMatchTheRuntimeConfig(t *testing.T) {
	want := []string{"--tls-cert-file", "/tls/tls.crt", "--tls-key-file", "/tls/tls.key", "--tls-ca-cert-file", "/tls/tls.crt",
		"--tls-auth-clients", "no", "--tls-port", "6380"}
	if got := valkeyTLSArgs(); !slices.Equal(got, want) {
		t.Fatalf("TLS args %q", got)
	}
	if config := valkeyTLSConfig(); config[len(config)-1][0] != "tls-port" {
		t.Fatal("the port must be set last, after the certificate files it loads")
	}
}
