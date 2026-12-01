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
	"fmt"
	"strconv"
	"strings"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestResolveKVPlan(t *testing.T) {
	// known plan (from the shared lego/types/tiers valkey family)
	if p, gb := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "standard"}); p.Memory != "1Gi" || gb != 5 {
		t.Errorf("standard => mem %q storage %d, want 1Gi/5", p.Memory, gb)
	}
	// unknown plan falls back to free, Render's in-memory 25 MB (w4/m726)
	if p, gb := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "nonsense"}); p.Memory != "25Mi" || gb != 0 {
		t.Errorf("unknown plan should default to free (25Mi, no volume), got %q, %d GB", p.Memory, gb)
	}
	// storage only grows: a request below the plan floor is raised to the floor
	if _, gb := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "standard", StorageGB: 2}); gb != 5 {
		t.Errorf("storage below plan floor should be raised to 5, got %d", gb)
	}
	// a larger request is honored
	if _, gb := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 10}); gb != 10 {
		t.Errorf("larger storage request should be honored, got %d", gb)
	}
}

func TestValkeyImage(t *testing.T) {
	if got := valkeyImage(""); got != kvDefaultImage {
		t.Errorf("empty version => %q, want default %q", got, kvDefaultImage)
	}
	// w1/m73: an explicit version resolves to its own PINNED image, not to the
	// composed `valkey/valkey:7-alpine` tag this used to assert.
	if got := valkeyImage("7"); got != kvVersionImages["7"] {
		t.Errorf("version 7 => %q, want the pinned %q", got, kvVersionImages["7"])
	}
	if got := valkeyImage("8"); got != kvDefaultImage {
		t.Errorf("version 8 => %q, want the pinned default %q", got, kvDefaultImage)
	}
}

// TestKeyValuePublicFrontDoor pins the current SNI-proxy contract: the CR keeps
// its external hostname/allowlist intent and receives a TLS certificate.
func TestKeyValuePublicFrontDoor(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	scheme.AddKnownTypeWithName(certManagerCertificateGVK, &unstructured.Unstructured{})

	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "acl-kv", Namespace: "default", UID: "kv-public-test"},
		Spec: appv1alpha1.KeyValueSpec{
			Plan: "free", Public: true,
			IPAllowList: []appv1alpha1.IPAllowEntry{
				{CIDR: "203.0.113.0/24", Description: "office"},
				{CIDR: "10.0.0.0/8"},
			},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme, KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "acl-kv", Namespace: "default"}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	if kv.Status.ExternalHost != "acl-kv.kv.example.test" {
		t.Fatalf("external host = %q", kv.Status.ExternalHost)
	}
	if len(kv.Spec.IPAllowList) != 2 {
		t.Fatal("allowlist intent was mutated")
	}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: "acl-kv-kv-tls", Namespace: "default"}, certificate); err != nil {
		t.Fatalf("public TLS Certificate not created: %v", err)
	}
	// The fake client does not assign server UIDs; withdrawal persists this
	// Certificate lifetime before deleting the producer.
	certificate.SetUID("certificate-public-test")
	NewWithT(t).Expect(cl.Update(ctx, certificate)).To(Succeed())
	if dnsNames, _, _ := unstructured.NestedStringSlice(certificate.Object, "spec", "dnsNames"); len(dnsNames) != 1 || dnsNames[0] != "acl-kv.kv.example.test" {
		t.Fatalf("Certificate dnsNames = %v", dnsNames)
	}
	var service corev1.Service
	if err := cl.Get(ctx, nn, &service); err != nil {
		t.Fatal(err)
	}
	// w8/m562: and the allow-list refusal port (TestKeyValueInternalProxyAnswersAllowListRefusalsWithTheTLSPort).
	if len(service.Spec.Ports) != 3 || service.Spec.Ports[1].Port != kvTLSPort {
		t.Fatalf("public Service ports = %#v, want plaintext %d + TLS %d + allow-list refusal", service.Spec.Ports, kvPort, kvTLSPort)
	}
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	expectStartsTLSFromMountedCertificate(t, &sts)

	// External clear must retain the internal Service and immutable password.
	var before corev1.Secret
	if err := cl.Get(ctx, nn, &before); err != nil {
		t.Fatal(err)
	}
	if len(before.Data["password"]) == 0 {
		t.Fatal("initial connection has no password")
	}
	kv.Spec.Public = false
	kv.Spec.IPAllowList = nil
	if err := cl.Update(ctx, kv); err != nil {
		t.Fatal(err)
	}
	// The connection-info Secret is immutable. Its rebuild takes one extra
	// reconcile but must never rotate the separate auth Secret.
	for range 2 {
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatalf("reconcile external disable: %v", err)
		}
	}
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	if kv.Status.ExternalHost != "" {
		t.Fatalf("disabled resource retained external hostname %q", kv.Status.ExternalHost)
	}
	// w9/134: the host stays reserved, so connection info keeps answering the
	// string a client copied, and a later rule reopens the same host.
	if kv.Status.ReservedExternalHost != "acl-kv.kv.example.test" {
		t.Fatalf("disabled resource reserved host = %q, want acl-kv.kv.example.test", kv.Status.ReservedExternalHost)
	}
	if err := cl.Get(ctx, nn, &service); err != nil {
		t.Fatal(err)
	}
	if len(service.Spec.Ports) != 1 || service.Spec.Ports[0].Port != kvPort {
		t.Fatalf("internal Service must retain only plaintext %d: %#v", kvPort, service.Spec.Ports)
	}
	var after corev1.Secret
	if err := cl.Get(ctx, nn, &after); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"password", "username", "host", "port", "uri"} {
		if string(after.Data[field]) != string(before.Data[field]) {
			t.Errorf("external disable changed internal connection field %s", field)
		}
	}
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if sts.Spec.Replicas == nil || *sts.Spec.Replicas != 1 {
		t.Fatal("external disable stopped the internal datastore")
	}
}

// TestKeyValueExternalToggleKeepsThePodTemplate is w4/m233, for an older store
// whose template runs the static listener: the listener and its certificate
// stay once the store has run them, so turning external access off and on
// again leaves the pod template alone and the store keeps running with its
// data. Access is withdrawn at the Service and the proxy route.
func TestKeyValueExternalToggleKeepsThePodTemplate(t *testing.T) {
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "toggle-kv", Namespace: "default", UID: "kv-toggle-test"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: true, IPAllowList: []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24"}}},
	}
	cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "toggle-kv", Namespace: "default"}
	var sts appsv1.StatefulSet
	setPublic := func(public bool) {
		t.Helper()
		if err := cl.Get(ctx, nn, kv); err != nil {
			t.Fatal(err)
		}
		kv.Spec.Public = public
		if err := cl.Update(ctx, kv); err != nil {
			t.Fatal(err)
		}
		// The immutable connection Secret's rebuild takes one extra pass.
		for range 2 {
			if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
				t.Fatalf("reconcile public=%v: %v", public, err)
			}
		}
		if err := cl.Get(ctx, nn, kv); err != nil {
			t.Fatal(err)
		}
		if err := cl.Get(ctx, nn, &sts); err != nil {
			t.Fatal(err)
		}
	}

	setPublic(true)
	useStaticTLSLayout(t, cl, kv, true)
	setPublic(true)
	if !kv.Status.TLSListener || kv.Status.TLSRuntimeSwitch {
		t.Fatalf("status does not report the running static TLS listener: %+v", kv.Status)
	}
	listening := sts.Spec.Template.DeepCopy()

	setPublic(false)
	if !equality.Semantic.DeepEqual(sts.Spec.Template, *listening) {
		t.Fatalf("external disable changed the pod template, which restarts the store:\nbefore %+v\nafter  %+v", listening.Spec, sts.Spec.Template.Spec)
	}
	if !kv.Status.TLSListener || kv.Status.ExternalHost != "" {
		t.Fatalf("disabled store: listener %v, external host %q", kv.Status.TLSListener, kv.Status.ExternalHost)
	}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: keyValueTLSName(kv), Namespace: "default"}, certificate); err != nil {
		t.Fatalf("the retained listener's Certificate was deleted: %v", err)
	}

	setPublic(true)
	if kv.Status.ExternalHost != "toggle-kv.kv.example.test" {
		t.Fatalf("re-enabled external host = %q", kv.Status.ExternalHost)
	}
	if !equality.Semantic.DeepEqual(sts.Spec.Template, *listening) {
		t.Fatal("external re-enable changed the pod template, which restarts the store")
	}
}

// TestKeyValueConnectionSecretRebuildKeepsAServingStoreReady: an access flip
// rewrites the immutable connection Secret, which touches no pod. A serving
// store stays Ready through that pass, so bex-api can read the flip as
// restart-free; a store not yet serving still reports the rebuild.
func TestKeyValueConnectionSecretRebuildKeepsAServingStoreReady(t *testing.T) {
	for _, serving := range []bool{true, false} {
		t.Run(fmt.Sprintf("serving=%v", serving), func(t *testing.T) {
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "flip-kv", Namespace: "default", UID: "kv-flip-test"},
				Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: true},
			}
			cl := fake.NewClientBuilder().WithScheme(keyValueBackupTestScheme(t)).WithObjects(kv).
				WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
			r := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod"}
			ctx := context.Background()
			nn := types.NamespacedName{Name: "flip-kv", Namespace: "default"}
			for range 2 {
				if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
					t.Fatal(err)
				}
			}
			if err := cl.Get(ctx, nn, kv); err != nil {
				t.Fatal(err)
			}
			// Turning access off withdraws the Certificate, which records its
			// lifetime first; the fake client assigns no UIDs.
			certificate := &unstructured.Unstructured{}
			certificate.SetGroupVersionKind(certManagerCertificateGVK)
			if err := cl.Get(ctx, types.NamespacedName{Name: keyValueTLSName(kv), Namespace: "default"}, certificate); err != nil {
				t.Fatal(err)
			}
			certificate.SetUID("certificate-flip-test")
			if err := cl.Update(ctx, certificate); err != nil {
				t.Fatal(err)
			}
			if serving {
				kv.Status.Phase = appv1alpha1.KVPhaseReady
				meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{Type: appv1alpha1.ConditionReady,
					Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: kv.Generation})
				if err := cl.Status().Update(ctx, kv); err != nil {
					t.Fatal(err)
				}
			}
			kv.Spec.Public = false
			if err := cl.Update(ctx, kv); err != nil {
				t.Fatal(err)
			}
			res, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			if err != nil || res.RequeueAfter == 0 {
				t.Fatalf("rebuild pass: %+v, %v", res, err)
			}
			if err := cl.Get(ctx, nn, kv); err != nil {
				t.Fatal(err)
			}
			ready := meta.FindStatusCondition(kv.Status.Conditions, appv1alpha1.ConditionReady)
			if serving && (kv.Status.Phase != appv1alpha1.KVPhaseReady || ready.Status != metav1.ConditionTrue) {
				t.Fatalf("a serving store left Ready during the Secret rebuild: phase %s, %+v", kv.Status.Phase, ready)
			}
			if !serving && (kv.Status.Phase != appv1alpha1.KVPhaseProvisioning || ready.Reason != appv1alpha1.ReasonConnectionSecretRebuilding) {
				t.Fatalf("a store not yet serving hid the rebuild: phase %s, %+v", kv.Status.Phase, ready)
			}
		})
	}
}

// TestKeyValueFirstExternalEnableAddsTheListener: an older store created
// private has no listener in its template, so its first enable must restart it
// once (bex-api announces that). The roll adopts the runtime switch, so that
// is the last external-access restart it takes (w8/m134).
func TestKeyValueFirstExternalEnableAddsTheListener(t *testing.T) {
	scheme := keyValueBackupTestScheme(t)
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "private-kv", Namespace: "default", UID: "kv-private-test"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme, KvDomain: "kv.example.test"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "private-kv", Namespace: "default"}
	reconcileTwice := func() {
		t.Helper()
		for range 2 {
			if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
				t.Fatalf("reconcile: %v", err)
			}
		}
		if err := cl.Get(ctx, nn, kv); err != nil {
			t.Fatal(err)
		}
	}
	reconcileTwice()
	useStaticTLSLayout(t, cl, kv, false)
	reconcileTwice()
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if kv.Status.TLSListener || kv.Status.TLSRuntimeSwitch || keyValueTLSVolume(sts.Spec.Template.Spec.Volumes) != nil {
		t.Fatalf("an older private store gained TLS unasked (that restarts it): %+v", kv.Status)
	}

	// The issuer arrives later; the older store still keeps its template
	// until it is enabled.
	r.ClusterIssuer = "letsencrypt-prod"
	before := sts.Spec.Template.DeepCopy()
	reconcileTwice()
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if !equality.Semantic.DeepEqual(sts.Spec.Template, *before) || kv.Status.TLSRuntimeSwitch {
		t.Fatal("an older private store's template changed without an enable")
	}

	kv.Spec.Public = true
	if err := cl.Update(ctx, kv); err != nil {
		t.Fatal(err)
	}
	reconcileTwice()
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if !kv.Status.TLSRuntimeSwitch || !keyValueVolumesSwitchTLS(sts.Spec.Template.Spec.Volumes) || keyValueTemplateListens(&sts) {
		t.Fatalf("the first enable did not adopt the runtime TLS switch: %+v", kv.Status)
	}
	enabled := sts.Spec.Template.DeepCopy()

	// Private again, with no issuer, nothing rolls and nothing fails.
	kv.Spec.Public = false
	if err := cl.Update(ctx, kv); err != nil {
		t.Fatal(err)
	}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: keyValueTLSName(kv), Namespace: "default"}, certificate); err != nil {
		t.Fatalf("the enabled store's Certificate: %v", err)
	}
	certificate.SetUID("certificate-private-test")
	if err := cl.Update(ctx, certificate); err != nil {
		t.Fatal(err)
	}
	r.ClusterIssuer = ""
	reconcileTwice()
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if !equality.Semantic.DeepEqual(sts.Spec.Template, *enabled) || kv.Status.Phase == appv1alpha1.KVPhaseFailed || !kv.Status.TLSRuntimeSwitch {
		t.Fatalf("disabling external access touched the pod template or failed: %+v", kv.Status)
	}
}

// TestKeyValueKeepsAListenerItsStatusReports: a cached StatefulSet read can lag
// a first enable, so the status alone keeps the listener; nothing short of
// suspension or a store that was never public drops it.
func TestKeyValueKeepsAListenerItsStatusReports(t *testing.T) {
	plan, storage := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "free"})
	for name, tc := range map[string]struct {
		spec      appv1alpha1.KeyValueSpec
		listening bool
		runtime   bool
		domain    string
		want      bool
	}{
		"public":                  {appv1alpha1.KeyValueSpec{Public: true}, false, false, "kv.example.test", true},
		"private, listening":      {appv1alpha1.KeyValueSpec{}, true, false, "kv.example.test", true},
		"private, never listened": {appv1alpha1.KeyValueSpec{}, false, false, "kv.example.test", false},
		"suspended":               {appv1alpha1.KeyValueSpec{Suspended: true}, true, false, "kv.example.test", false},
		"no external domain":      {appv1alpha1.KeyValueSpec{}, true, false, "", false},
		// w8/m134: a runtime switch keeps the Certificate only while public.
		"runtime, public":  {appv1alpha1.KeyValueSpec{Public: true}, false, true, "kv.example.test", true},
		"runtime, private": {appv1alpha1.KeyValueSpec{}, true, true, "kv.example.test", false},
	} {
		t.Run(name, func(t *testing.T) {
			kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "kv"}, Spec: tc.spec}
			if got := keyValueIntentFor(kv, plan, storage, tc.domain, tc.listening, tc.runtime).tlsListener; got != tc.want {
				t.Fatalf("tlsListener = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestKeyValuePublicFrontDoorFailsClosedWithoutIssuer(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	scheme.AddKnownTypeWithName(certManagerCertificateGVK, &unstructured.Unstructured{})

	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "no-issuer", Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", Public: true},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme, KvDomain: "kv.example.test"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "no-issuer", Namespace: "default"}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err == nil {
		t.Fatal("public Key Value unexpectedly reconciled without a TLS issuer")
	}
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	if kv.Status.Phase != appv1alpha1.KVPhaseFailed || kv.Status.ExternalHost != "" {
		t.Fatalf("status = phase %q host %q, want failed with no public host", kv.Status.Phase, kv.Status.ExternalHost)
	}
}

func TestKvResources(t *testing.T) {
	plan, _ := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "starter"})
	got := kvResources(plan)
	// Guaranteed QoS: requests == limits, from the catalog.
	if !got.Requests.Cpu().Equal(*got.Limits.Cpu()) || !got.Requests.Memory().Equal(*got.Limits.Memory()) {
		t.Errorf("requests must equal limits (Guaranteed QoS): req=%+v lim=%+v", got.Requests, got.Limits)
	}
	if got.Requests.Memory().String() != "256Mi" {
		t.Errorf("starter memory request = %s, want 256Mi", got.Requests.Memory())
	}
}

func assertValkeyPodHardening(t *testing.T, sts *appsv1.StatefulSet) {
	t.Helper()
	pod := sts.Spec.Template.Spec
	if amt := pod.AutomountServiceAccountToken; amt == nil || *amt {
		t.Error("Valkey pod must not automount the ServiceAccount token")
	}
	security := pod.SecurityContext
	if security == nil || security.FSGroup == nil || *security.FSGroup != valkeyRunAsGroup ||
		security.FSGroupChangePolicy == nil || *security.FSGroupChangePolicy != corev1.FSGroupChangeOnRootMismatch {
		t.Errorf("Valkey PVC group contract = %#v, want fsGroup %d with OnRootMismatch", security, valkeyRunAsGroup)
	}
	for _, container := range pod.Containers {
		assertValkeyContainerHardening(t, container)
	}
}

func assertValkeyContainerHardening(t *testing.T, container corev1.Container) {
	t.Helper()
	security := container.SecurityContext
	if security == nil {
		t.Fatalf("container %q has no SecurityContext", container.Name)
	}
	if security.AllowPrivilegeEscalation == nil || *security.AllowPrivilegeEscalation {
		t.Errorf("container %q: AllowPrivilegeEscalation must be false", container.Name)
	}
	if security.Capabilities == nil || len(security.Capabilities.Drop) == 0 || security.Capabilities.Drop[0] != "ALL" {
		t.Errorf("container %q: must drop ALL capabilities", container.Name)
	}
	if security.SeccompProfile == nil || security.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
		t.Errorf("container %q: seccomp must be RuntimeDefault", container.Name)
	}
	if container.Name == "valkey" && (security.RunAsNonRoot == nil || !*security.RunAsNonRoot || security.RunAsUser == nil || *security.RunAsUser != valkeyRunAsUser ||
		security.RunAsGroup == nil || *security.RunAsGroup != valkeyRunAsGroup) {
		t.Errorf("Valkey runtime identity = %#v, want non-root %d:%d", security, valkeyRunAsUser, valkeyRunAsGroup)
	}
}

// TestKeyValuePlanChangeReconcile confirms that updating spec.plan on an
// existing KeyValue CR results in the StatefulSet container resources being
// updated on the very next reconcile — the "plan/version bump rolls" contract
// documented in the reconciler (the pod template is reapplied every reconcile).
func TestKeyValuePlanChangeReconcile(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	scheme.AddKnownTypeWithName(certManagerCertificateGVK, &unstructured.Unstructured{})

	// A Free store with a volume, as every one created before w4/m726 has,
	// keeps the 128Mi it was created with; an in-memory one's move to a paid
	// plan replaces its StatefulSet (keyvalue_free_in_memory_test.go).
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "plan-change-kv", Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 1},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "plan-change-kv", Namespace: "default"}

	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("initial reconcile: %v", err)
	}
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatalf("StatefulSet not created: %v", err)
	}
	freeMem := sts.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()
	if freeMem != "128Mi" {
		t.Errorf("free plan memory = %s, want 128Mi", freeMem)
	}

	// w1/m53: the managed Valkey pod is hardened like tenant Deployments.
	assertValkeyPodHardening(t, &sts)

	// Patch spec.plan to "standard" and reconcile again.
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatalf("get kv: %v", err)
	}
	kv.Spec.Plan = "standard"
	if err := cl.Update(ctx, kv); err != nil {
		t.Fatalf("update plan: %v", err)
	}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("plan-change reconcile: %v", err)
	}
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatalf("get StatefulSet after plan change: %v", err)
	}
	standardMem := sts.Spec.Template.Spec.Containers[0].Resources.Requests.Memory().String()
	if standardMem != "1Gi" {
		t.Errorf("standard plan memory after change = %s, want 1Gi (plan change must update pod resources)", standardMem)
	}
}

func TestStatefulSetRolloutReadyRejectsOldRevision(t *testing.T) {
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Generation: 2},
		Status: appsv1.StatefulSetStatus{
			ObservedGeneration: 2, CurrentRevision: "rev-old", UpdateRevision: "rev-new",
			CurrentReplicas: 1, UpdatedReplicas: 0, ReadyReplicas: 1, AvailableReplicas: 1,
		},
	}
	if statefulSetRolloutReady(sts, 1) {
		t.Fatal("old ready revision reported as the current StatefulSet rollout")
	}
	sts.Status.CurrentRevision = "rev-new"
	sts.Status.UpdatedReplicas = 1
	if !statefulSetRolloutReady(sts, 1) {
		t.Fatal("converged StatefulSet revision did not report ready")
	}
}

func TestKeyValuePVCExpansionAndStorageClassFailure(t *testing.T) {
	for _, tc := range []struct {
		name       string
		expandable bool
		wantFailed bool
		wantGB     int32
	}{
		{name: "expandable", expandable: true, wantGB: 5},
		{name: "not-expandable", expandable: false, wantFailed: true, wantGB: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			_ = clientgoscheme.AddToScheme(scheme)
			_ = appv1alpha1.AddToScheme(scheme)
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "resize-kv", Namespace: "default", Generation: 2},
				Spec:       appv1alpha1.KeyValueSpec{Plan: "standard"},
				Status:     appv1alpha1.KeyValueStatus{AllocatedStorageGB: 1},
			}
			sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
			pvc := &corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{Name: keyValuePVCName(kv.Name), Namespace: kv.Namespace},
				Spec: corev1.PersistentVolumeClaimSpec{
					StorageClassName: new(defaultDatastoreStorageClass),
					Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
						corev1.ResourceStorage: resource.MustParse("1Gi"),
					}},
				},
				Status: corev1.PersistentVolumeClaimStatus{
					Phase:    corev1.ClaimBound,
					Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
				},
			}
			sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: defaultDatastoreStorageClass}, AllowVolumeExpansion: &tc.expandable}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv, pvc, sc).Build()
			r := &KeyValueReconciler{Client: cl, Scheme: scheme}
			state, err := r.reconcileKeyValueStorage(context.Background(), kv, sts, starterValkeyTier(), 5)
			if err != nil {
				t.Fatal(err)
			}
			if state.failed != tc.wantFailed {
				t.Fatalf("state.failed = %t, want %t (state=%+v)", state.failed, tc.wantFailed, state)
			}
			got := &corev1.PersistentVolumeClaim{}
			if err := cl.Get(context.Background(), client.ObjectKeyFromObject(pvc), got); err != nil {
				t.Fatal(err)
			}
			if size := pvcRequestedStorageGB(got); size != tc.wantGB {
				t.Fatalf("PVC request = %d GB, want %d GB", size, tc.wantGB)
			}
			if tc.wantFailed && state.reason != "StorageClassNotExpandable" {
				t.Fatalf("failure reason = %q", state.reason)
			}
		})
	}
}

// TestKeyValuePVCExpansionBlockedByNamespaceQuota proves a namespace
// requests.storage quota rejection on the KeyValue PVC resize surfaces as an
// observable, backed-off status rather than a hot-looping reconcile error
// (ADR045 Finding 4, w7/m59).
func TestKeyValuePVCExpansionBlockedByNamespaceQuota(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "quota-kv", Namespace: "tea-kv", Generation: 2},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "standard"},
		Status:     appv1alpha1.KeyValueStatus{AllocatedStorageGB: 1},
	}
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: keyValuePVCName(kv.Name), Namespace: kv.Namespace},
		Spec: corev1.PersistentVolumeClaimSpec{
			StorageClassName: new(defaultDatastoreStorageClass),
			Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceStorage: resource.MustParse("1Gi"),
			}},
		},
		Status: corev1.PersistentVolumeClaimStatus{
			Phase:    corev1.ClaimBound,
			Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
		},
	}
	expandable := true
	sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: defaultDatastoreStorageClass}, AllowVolumeExpansion: &expandable}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv, pvc, sc).
		WithInterceptorFuncs(interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if _, ok := obj.(*corev1.PersistentVolumeClaim); ok {
					return apierrors.NewForbidden(schema.GroupResource{Resource: "persistentvolumeclaims"}, obj.GetName(),
						fmt.Errorf("exceeded quota: tenant-quota, requested: requests.storage=5Gi, used: requests.storage=1Gi, limited: requests.storage=2Gi"))
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme}

	state, err := r.reconcileKeyValueStorage(context.Background(), kv, sts, starterValkeyTier(), 5)
	if err != nil {
		t.Fatalf("quota-blocked resize returned a bare error (should surface + back off): %v", err)
	}
	if !state.failed || state.reason != "StorageBlockedByQuota" {
		t.Fatalf("state = %+v, want a failed StorageBlockedByQuota", state)
	}
	if state.requeue != kvStorageFailureRequeue {
		t.Fatalf("requeue = %s, want the storage-failure backoff", state.requeue)
	}
	if c := meta.FindStatusCondition(kv.Status.Conditions, "StorageReady"); c == nil || c.Reason != "StorageBlockedByQuota" {
		t.Fatalf("StorageReady condition = %+v, want reason StorageBlockedByQuota", c)
	}
}

func TestKeyValueStorageShrinkIsRejectedBeforePVCMutation(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "shrink-kv", Namespace: "default", Generation: 2},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 1},
		Status: appv1alpha1.KeyValueStatus{
			AllocatedStorageGB: 5, ObservedStorageGB: 5, StorageCapacityGB: 5,
		},
	}
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace},
		Spec: appsv1.StatefulSetSpec{VolumeClaimTemplates: []corev1.PersistentVolumeClaim{{
			Spec: corev1.PersistentVolumeClaimSpec{Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
				corev1.ResourceStorage: resource.MustParse("5Gi"),
			}}},
		}}},
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: keyValuePVCName(kv.Name), Namespace: kv.Namespace},
		Spec: corev1.PersistentVolumeClaimSpec{Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
			corev1.ResourceStorage: resource.MustParse("5Gi"),
		}}},
		Status: corev1.PersistentVolumeClaimStatus{Capacity: corev1.ResourceList{
			corev1.ResourceStorage: resource.MustParse("5Gi"),
		}},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv, sts, pvc).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme}
	nn := types.NamespacedName{Name: kv.Name, Namespace: kv.Namespace}

	result, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn})
	if err != nil {
		t.Fatal(err)
	}
	if result.RequeueAfter != 0 {
		t.Fatalf("rejected shrink requeued immediately: %+v", result)
	}
	gotPVC := &corev1.PersistentVolumeClaim{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(pvc), gotPVC); err != nil {
		t.Fatal(err)
	}
	if got := pvcRequestedStorageGB(gotPVC); got != 5 {
		t.Fatalf("rejected shrink mutated PVC request to %d GB, want 5", got)
	}
	gotKV := &appv1alpha1.KeyValue{}
	if err := cl.Get(context.Background(), nn, gotKV); err != nil {
		t.Fatal(err)
	}
	ready := meta.FindStatusCondition(gotKV.Status.Conditions, "Ready")
	storage := meta.FindStatusCondition(gotKV.Status.Conditions, "StorageReady")
	if gotKV.Status.Phase != appv1alpha1.KVPhaseFailed || ready == nil || storage == nil ||
		ready.Reason != appv1alpha1.ReasonStorageShrinkRejected || storage.Reason != appv1alpha1.ReasonStorageShrinkRejected {
		t.Fatalf("shrink status = phase %q ready %+v storage %+v", gotKV.Status.Phase, ready, storage)
	}
}

// TestKeyValueLogicalStorageIgnoresPhysicalFloor pins w4/m193: a provider
// that rounds a 1 Gi claim up to a 10 Gi volume (Hetzner's minimum) must not
// promote that physical capacity into the logical allocation the metrics
// surfaces report. It drives the real producer — keyValueStorageIntent then
// reconcileKeyValueStorage, twice — and reads the consumer projection
// (tiers.Valkey.EffectiveStorageGB) the REST/GraphQL/MCP capacity series use.
func TestKeyValueLogicalStorageIgnoresPhysicalFloor(t *testing.T) {
	for _, tc := range []struct {
		name          string
		spec          appv1alpha1.KeyValueSpec
		status        appv1alpha1.KeyValueStatus
		requestGi     string
		capacityGi    string
		wantAllocated int32
		wantRequestGB int32
		wantReady     bool
		wantReason    string
	}{
		{
			name:      "default Free store on a 10 Gi floor stays 1 GB",
			spec:      appv1alpha1.KeyValueSpec{Plan: "free"},
			requestGi: "1Gi", capacityGi: "10Gi",
			wantAllocated: 1, wantRequestGB: 1, wantReady: true, wantReason: appv1alpha1.ReasonStorageProvisioned,
		},
		{
			name:      "explicit growth below the floor grows the request, not to the floor",
			spec:      appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 5},
			status:    appv1alpha1.KeyValueStatus{AllocatedStorageGB: 1},
			requestGi: "1Gi", capacityGi: "10Gi",
			wantAllocated: 5, wantRequestGB: 5, wantReady: true, wantReason: appv1alpha1.ReasonStorageProvisioned,
		},
		{
			name:      "a higher plan floor is accepted growth",
			spec:      appv1alpha1.KeyValueSpec{Plan: "standard"},
			status:    appv1alpha1.KeyValueStatus{AllocatedStorageGB: 1},
			requestGi: "1Gi", capacityGi: "10Gi",
			wantAllocated: 5, wantRequestGB: 5, wantReady: true, wantReason: appv1alpha1.ReasonStorageProvisioned,
		},
		{
			name:      "a downgrade keeps accepted growth",
			spec:      appv1alpha1.KeyValueSpec{Plan: "free"},
			status:    appv1alpha1.KeyValueStatus{AllocatedStorageGB: 5},
			requestGi: "5Gi", capacityGi: "10Gi",
			wantAllocated: 5, wantRequestGB: 5, wantReady: true, wantReason: appv1alpha1.ReasonStorageProvisioned,
		},
		{
			name: "an ambiguous legacy high-water is never silently decreased",
			// Pre-m193 stores recorded the floor; bookkeeping cannot tell that
			// apart from real growth, so it round-trips unchanged.
			spec:      appv1alpha1.KeyValueSpec{Plan: "free"},
			status:    appv1alpha1.KeyValueStatus{AllocatedStorageGB: 10},
			requestGi: "10Gi", capacityGi: "10Gi",
			wantAllocated: 10, wantRequestGB: 10, wantReady: true, wantReason: appv1alpha1.ReasonStorageProvisioned,
		},
		{
			name:      "growth past physical capacity stays actionable while the resize lands",
			spec:      appv1alpha1.KeyValueSpec{Plan: "free", StorageGB: 20},
			status:    appv1alpha1.KeyValueStatus{AllocatedStorageGB: 1},
			requestGi: "1Gi", capacityGi: "10Gi",
			wantAllocated: 20, wantRequestGB: 20, wantReason: appv1alpha1.ReasonPVCResizePending,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			scheme := runtime.NewScheme()
			_ = clientgoscheme.AddToScheme(scheme)
			_ = appv1alpha1.AddToScheme(scheme)
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "floor-kv", Namespace: "default", Generation: 1},
				Spec:       tc.spec,
				Status:     tc.status,
			}
			pvc := &corev1.PersistentVolumeClaim{
				ObjectMeta: metav1.ObjectMeta{Name: keyValuePVCName(kv.Name), Namespace: kv.Namespace},
				Spec: corev1.PersistentVolumeClaimSpec{
					StorageClassName: new(defaultDatastoreStorageClass),
					Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
						corev1.ResourceStorage: resource.MustParse(tc.requestGi),
					}},
				},
				Status: corev1.PersistentVolumeClaimStatus{
					Phase:    corev1.ClaimBound,
					Capacity: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(tc.capacityGi)},
				},
			}
			expandable := true
			sc := &storagev1.StorageClass{ObjectMeta: metav1.ObjectMeta{Name: defaultDatastoreStorageClass}, AllowVolumeExpansion: &expandable}
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv, pvc, sc).Build()
			r := &KeyValueReconciler{Client: cl, Scheme: scheme}
			ctx := context.Background()

			// Two passes: the second proves the result is a fixed point, not a
			// value that drifts toward the floor on the next reconcile.
			for pass := 1; pass <= 2; pass++ {
				_, desiredGB := resolveKVPlan(kv.Spec)
				sts, storageGB, _, done, err := r.keyValueStorageIntent(ctx, kv, desiredGB)
				if err != nil || done {
					t.Fatalf("pass %d: storage intent done=%t err=%v", pass, done, err)
				}
				state, err := r.reconcileKeyValueStorage(ctx, kv, sts, tiers.Valkey.ForStore(kv.Spec.Plan, storageGB), storageGB)
				if err != nil {
					t.Fatalf("pass %d: %v", pass, err)
				}
				if state.ready != tc.wantReady || state.reason != tc.wantReason {
					t.Fatalf("pass %d: state = %+v, want ready=%t reason=%s", pass, state, tc.wantReady, tc.wantReason)
				}
				if kv.Status.AllocatedStorageGB != tc.wantAllocated {
					t.Fatalf("pass %d: allocated = %d GB, want %d (physical capacity leaked into the logical allocation)",
						pass, kv.Status.AllocatedStorageGB, tc.wantAllocated)
				}
				if want := quantityGiCeil(resource.MustParse(tc.capacityGi)); kv.Status.StorageCapacityGB != want {
					t.Fatalf("pass %d: storageCapacityGB = %d, want physical %d", pass, kv.Status.StorageCapacityGB, want)
				}
				got := &corev1.PersistentVolumeClaim{}
				if err := cl.Get(ctx, client.ObjectKeyFromObject(pvc), got); err != nil {
					t.Fatal(err)
				}
				if size := pvcRequestedStorageGB(got); size != tc.wantRequestGB {
					t.Fatalf("pass %d: PVC request = %d GB, want %d", pass, size, tc.wantRequestGB)
				}
			}
			bytes := int64(tiers.Valkey.EffectiveStorageGB(kv.Spec.Plan, kv.Spec.StorageGB, kv.Status.AllocatedStorageGB)) * bytesPerGi
			if want := int64(tc.wantAllocated) * bytesPerGi; bytes != want {
				t.Fatalf("reported logical capacity = %d bytes, want %d", bytes, want)
			}
		})
	}
}

var _ = Describe("KeyValue Controller", func() {
	var name string
	var fixtureNumber int
	ctx := context.Background()
	var nn types.NamespacedName

	// k8sClient is only set in BeforeSuite — build the reconciler lazily, never
	// in the container body. KvDomain is left empty so the reconcile takes the
	// internal-only path.
	var r *KeyValueReconciler
	BeforeEach(func() {
		// envtest has no garbage collector: each spec must own distinct children.
		fixtureNumber++
		name = fmt.Sprintf("smoke-kv-%d", fixtureNumber)
		nn = types.NamespacedName{Name: name, Namespace: "default"}
		r = &KeyValueReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
	})
	reconcileN := func() {
		for range 2 {
			_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
	}
	AfterEach(func() {
		if kv := (&appv1alpha1.KeyValue{}); k8sClient.Get(ctx, nn, kv) == nil {
			Expect(k8sClient.Delete(ctx, kv)).To(Succeed())
		}
	})

	It("reconciles a tier-sized StatefulSet + ClusterIP Service + credentials Secret, owner-referenced", func() {
		By("creating a standard KeyValue")
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "standard"},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		reconcileN()

		By("projecting the tier's compute + storage onto the StatefulSet")
		sts := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, nn, sts)).To(Succeed())
		Expect(*sts.Spec.Replicas).To(Equal(int32(1)), "MVP plans are single-instance")
		c := sts.Spec.Template.Spec.Containers[0]
		Expect(c.Image).To(Equal(kvDefaultImage))
		Expect(c.Resources.Requests.Memory().String()).To(Equal("1Gi"), "standard memory")
		Expect(c.Resources.Limits.Memory().Equal(*c.Resources.Requests.Memory())).To(BeTrue(), "Guaranteed QoS")
		pvc := sts.Spec.VolumeClaimTemplates[0]
		Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("5Gi"), "standard storage floor")
		Expect(*pvc.Spec.StorageClassName).To(Equal(defaultDatastoreStorageClass))
		Expect(sts.Spec.Template.Annotations).To(HaveKeyWithValue("cluster-autoscaler.kubernetes.io/safe-to-evict", "false"),
			"singleton stateful pod must not be bin-packed away by the autoscaler")

		By("creating a ClusterIP Service giving the internal DNS name")
		svc := &corev1.Service{}
		Expect(k8sClient.Get(ctx, nn, svc)).To(Succeed())
		// w1/m166: a headless Service's A record changes on every restart and
		// CoreDNS caches the stale answer (~28s measured), so it must be a VIP.
		Expect(svc.Spec.ClusterIP).NotTo(BeEmpty())
		Expect(svc.Spec.ClusterIP).NotTo(Equal(corev1.ClusterIPNone), "a stable VIP, not per-restart pod A records")
		Expect(svc.Spec.Ports[0].Port).To(Equal(int32(kvPort)))

		By("creating a credentials Secret with a stable password + connection URI")
		sec := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, nn, sec)).To(Succeed())
		firstPw := string(sec.Data["password"])
		Expect(firstPw).NotTo(BeEmpty())
		// w9/m521: a new store's template carries its id user, so the
		// credentialed strings name the id from the first pass, as Render's do.
		Expect(string(sec.Data["uri"])).To(Equal("redis://"+name+":"+firstPw+"@"+name+":6379"), "internal URI form")
		Expect(string(sec.Data["username"])).To(Equal(name))
		Expect(valkeyHasUser(sts.Spec.Template.Spec.Containers, name)).To(BeTrue(), "a new template carries the id user")
		Expect(string(sec.Data["host"])).To(Equal(name + ".default.svc"))
		Expect(sec.Immutable).NotTo(BeNil())
		Expect(*sec.Immutable).To(BeTrue(), "client-facing connection Secret is immutable")
		auth := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name + "-auth", Namespace: "default"}, auth)).To(Succeed())
		Expect(auth.Immutable).NotTo(BeNil())
		Expect(*auth.Immutable).To(BeTrue(), "Valkey password authority is immutable")
		Expect(string(auth.Data["password"])).To(Equal(firstPw))
		Expect(c.Env[0].ValueFrom.SecretKeyRef.Name).To(Equal(name + "-auth"))
		Expect(sts.Spec.Template.Annotations).To(HaveKeyWithValue("app.bex.co/credential-revision",
			appv1alpha1.KeyValueCredentialRevision(auth.Data["password"])))

		By("keeping the platform user's password in its own Secret that nothing reveals (w5/m110)")
		platform := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name + "-platform", Namespace: "default"}, platform)).To(Succeed())
		Expect(platform.Immutable).NotTo(BeNil())
		Expect(*platform.Immutable).To(BeTrue(), "platform password is immutable")
		Expect(platform.Labels).To(HaveKeyWithValue(appv1alpha1.LabelProtectedFromTenantMount, appv1alpha1.ProtectedFromTenantMount),
			"a co-located App must be refused a mount of the platform password")
		platformPw := string(platform.Data[kvPasswordKey])
		Expect(platformPw).NotTo(BeEmpty())
		Expect(platformPw).NotTo(Equal(firstPw), "the platform user has its own password")
		for key, value := range sec.Data {
			Expect(string(value)).NotTo(ContainSubstring(platformPw), "connection Secret key %q reveals the platform password", key)
		}
		Expect(c.Env).To(ContainElement(kvSecretEnv(kvPlatformPasswordEnv, name+"-platform")),
			"the server's platform user reads its password from the platform Secret")

		By("rejecting unsupported direct password mutation at the Kubernetes API")
		auth.Data["password"] = []byte("unsupported-direct-mutation")
		Expect(k8sClient.Update(ctx, auth)).NotTo(Succeed())
		// a second reconcile must not rotate the password
		reconcileN()
		Expect(k8sClient.Get(ctx, nn, sec)).To(Succeed())
		Expect(string(sec.Data["password"])).To(Equal(firstPw), "password is reused, not regenerated")
		Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name + "-platform", Namespace: "default"}, platform)).To(Succeed())
		Expect(string(platform.Data[kvPasswordKey])).To(Equal(platformPw), "platform password is reused, not regenerated")

		By("recording status coordinates")
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		Expect(kv.Status.Host).To(Equal(name + ".default.svc"))
		Expect(kv.Status.SecretName).To(Equal(name))
		Expect(kv.Status.CredentialSecretName).To(Equal(name + "-auth"))
		Expect(kv.Status.Port).To(Equal(int32(kvPort)))
		Expect(kv.Status.Username).To(Equal(name), "the id user holds from the first pass")

		// Delete cascade: envtest runs no garbage-collector controller, so it
		// can't collect the children here. The owner references asserted below
		// are exactly what k8s GC uses to cascade-delete in a real cluster —
		// controller=true pointing at the KeyValue — so this is the verifiable
		// half of "deleting the KeyValue removes the owned objects."
		By("owner-referencing every owned object to the KeyValue (drives delete cascade)")
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		for _, obj := range []metav1.Object{sts, svc, sec, auth, platform} {
			Expect(metav1.IsControlledBy(obj, kv)).To(BeTrue())
		}
	})

	It("replaces a pre-w1/m166 headless Service with a ClusterIP one", func() {
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "starter"},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())

		By("seeding the legacy headless Service the old operator authored")
		legacy := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: corev1.ServiceSpec{
				ClusterIP: corev1.ClusterIPNone,
				Selector:  map[string]string{labelKeyValue: name},
				Ports:     []corev1.ServicePort{{Port: kvPort, Name: "valkey"}},
			},
		}
		Expect(controllerutil.SetControllerReference(kv, legacy, k8sClient.Scheme())).To(Succeed())
		Expect(k8sClient.Create(ctx, legacy)).To(Succeed())
		Expect(k8sClient.Get(ctx, nn, legacy)).To(Succeed())

		reconcileN()

		svc := &corev1.Service{}
		Expect(k8sClient.Get(ctx, nn, svc)).To(Succeed())
		Expect(svc.UID).NotTo(Equal(legacy.UID), "clusterIP is immutable: the Service must be recreated")
		Expect(svc.Spec.ClusterIP).NotTo(Equal(corev1.ClusterIPNone))
		Expect(svc.Spec.Selector).To(Equal(map[string]string{labelKeyValue: name}))
		Expect(metav1.IsControlledBy(svc, kv)).To(BeTrue())

		By("leaving a headless Service it does not control alone")
		foreign := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-foreign", Namespace: "default"},
			Spec:       corev1.ServiceSpec{ClusterIP: corev1.ClusterIPNone, Ports: []corev1.ServicePort{{Port: kvPort}}},
		}
		Expect(k8sClient.Create(ctx, foreign)).To(Succeed())
		retired, err := r.retireHeadlessKeyValueService(ctx, &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: foreign.Name, Namespace: "default", UID: kv.UID},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(retired).To(BeFalse())
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(foreign), &corev1.Service{})).To(Succeed())
		Expect(k8sClient.Delete(ctx, foreign)).To(Succeed())
	})

	It("scales to zero when suspended and back on resume, preserving the Secret", func() {
		By("creating a running KeyValue")
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "free"},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		reconcileN()
		sts := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, nn, sts)).To(Succeed())
		Expect(*sts.Spec.Replicas).To(Equal(int32(1)), "running => one replica")
		sec := &corev1.Secret{}
		Expect(k8sClient.Get(ctx, nn, sec)).To(Succeed())
		pw := string(sec.Data["password"])

		By("suspending: the StatefulSet scales to zero, the Secret is kept")
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		kv.Spec.Suspended = true
		Expect(k8sClient.Update(ctx, kv)).To(Succeed())
		reconcileN()
		Expect(k8sClient.Get(ctx, nn, sts)).To(Succeed())
		Expect(*sts.Spec.Replicas).To(Equal(int32(0)), "suspended => zero replicas")
		Expect(k8sClient.Get(ctx, nn, sec)).To(Succeed())
		Expect(string(sec.Data["password"])).To(Equal(pw), "password preserved across suspend")
		// A suspended store settles Ready (it desires zero replicas) with a
		// Suspended reason — distinct from the running Provisioned reason.
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		Expect(kv.Status.Phase).To(Equal(appv1alpha1.KVPhaseReady))
		Expect(meta.IsStatusConditionTrue(kv.Status.Conditions, "Ready")).To(BeTrue())
		Expect(meta.FindStatusCondition(kv.Status.Conditions, "Ready").Reason).To(Equal("Suspended"))

		By("resuming: the StatefulSet scales back to one replica with the same password")
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		kv.Spec.Suspended = false
		Expect(k8sClient.Update(ctx, kv)).To(Succeed())
		reconcileN()
		Expect(k8sClient.Get(ctx, nn, sts)).To(Succeed())
		Expect(*sts.Spec.Replicas).To(Equal(int32(1)), "resumed => one replica")
		Expect(k8sClient.Get(ctx, nn, sec)).To(Succeed())
		Expect(string(sec.Data["password"])).To(Equal(pw), "password preserved across resume")
	})

	It("expands the live PVC and waits for capacity plus the current StatefulSet revision", func() {
		expand := true
		sc := &storagev1.StorageClass{
			ObjectMeta:  metav1.ObjectMeta{Name: defaultDatastoreStorageClass},
			Provisioner: "example.test/noop", AllowVolumeExpansion: &expand,
		}
		Expect(k8sClient.Create(ctx, sc)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), sc) })

		// Starter's 1 GB volume, which Standard grows; a Free store has none
		// (w4/m726).
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "starter"},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		reconcileN()

		pvc := &corev1.PersistentVolumeClaim{
			ObjectMeta: metav1.ObjectMeta{Name: keyValuePVCName(name), Namespace: "default", Labels: map[string]string{labelKeyValue: name}},
			Spec: corev1.PersistentVolumeClaimSpec{
				AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
				StorageClassName: &sc.Name,
				VolumeName:       "pv-smoke-kv",
				Resources: corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse("1Gi"),
				}},
			},
		}
		Expect(k8sClient.Create(ctx, pvc)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(context.Background(), pvc) })
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(pvc), pvc)).To(Succeed())
		pvc.Status.Phase = corev1.ClaimBound
		pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}
		Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())

		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		kv.Spec.Plan = "standard"
		Expect(k8sClient.Update(ctx, kv)).To(Succeed())
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(pvc), pvc)).To(Succeed())
		Expect(pvc.Spec.Resources.Requests.Storage().String()).To(Equal("5Gi"))
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		Expect(kv.Status.Phase).To(Equal(appv1alpha1.KVPhaseProvisioning))
		Expect(meta.FindStatusCondition(kv.Status.Conditions, "StorageReady").Reason).To(Equal("PVCResizePending"))

		pvc.Status.Capacity = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("5Gi")}
		Expect(k8sClient.Status().Update(ctx, pvc)).To(Succeed())
		sts := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, nn, sts)).To(Succeed())
		sts.Status.ObservedGeneration = sts.Generation
		sts.Status.CurrentRevision = "rev-2"
		sts.Status.UpdateRevision = "rev-2"
		sts.Status.Replicas = 1
		sts.Status.CurrentReplicas = 1
		sts.Status.UpdatedReplicas = 1
		sts.Status.ReadyReplicas = 1
		sts.Status.AvailableReplicas = 1
		Expect(k8sClient.Status().Update(ctx, sts)).To(Succeed())
		_, err = r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		Expect(kv.Status.Phase).To(Equal(appv1alpha1.KVPhaseReady))
		Expect(meta.IsStatusConditionTrue(kv.Status.Conditions, "StorageReady")).To(BeTrue())
		Expect(kv.Status.AllocatedStorageGB).To(Equal(int32(5)))
		Expect(kv.Status.StorageCapacityGB).To(Equal(int32(5)))
	})

	It("treats a reconciled-then-deleted KeyValue as a clean no-op", func() {
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: name, Plan: "free"},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		reconcileN()
		Expect(k8sClient.Get(ctx, nn, kv)).To(Succeed())
		Expect(k8sClient.Delete(ctx, kv)).To(Succeed())

		// Once the KeyValue is gone, Reconcile's Get returns NotFound and is
		// ignored — no error, no re-creation attempt.
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
		Expect(err).NotTo(HaveOccurred())
	})
})

// The w4/m29 admission contract through a REAL apiserver (envtest): the
// pre-m24 bare-CIDR-string serialization was normalized fleet-wide and the CRD
// field is structural again —
// a string entry (or an object missing cidr) is REJECTED at admission, the
// structured shape round-trips with descriptions preserved, and descriptions
// never influence the rendered middleware. This inverts the m24-era test that
// pinned legacy acceptance; that contract was retired deliberately.
var _ = Describe("KeyValue ipAllowList structural schema", func() {
	const name = "structural-acl-kv"
	ctx := context.Background()
	nn := types.NamespacedName{Name: name, Namespace: "default"}

	AfterEach(func() {
		if kv := (&appv1alpha1.KeyValue{}); k8sClient.Get(ctx, nn, kv) == nil {
			Expect(k8sClient.Delete(ctx, kv)).To(Succeed())
		}
	})

	It("rejects the retired string shape at admission and round-trips structured entries", func() {
		By("refusing the pre-m24 serialization (bare CIDR strings) at the apiserver")
		legacy := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "app.bex.co/v1alpha1",
			"kind":       "KeyValue",
			"metadata":   map[string]any{"name": name, "namespace": "default"},
			"spec": map[string]any{
				"name":        name,
				"plan":        "free",
				"public":      true,
				"ipAllowList": []any{"203.0.113.0/24", "10.0.0.0/8"},
			},
		}}
		Expect(k8sClient.Create(ctx, legacy)).NotTo(Succeed(),
			"the w4/m29 structural schema must reject bare-string entries")

		By("refusing an object entry missing its required cidr")
		nocidr := &unstructured.Unstructured{Object: map[string]any{
			"apiVersion": "app.bex.co/v1alpha1",
			"kind":       "KeyValue",
			"metadata":   map[string]any{"name": name, "namespace": "default"},
			"spec": map[string]any{
				"name":        name,
				"plan":        "free",
				"public":      true,
				"ipAllowList": []any{map[string]any{"description": "no cidr"}},
			},
		}}
		Expect(k8sClient.Create(ctx, nocidr)).NotTo(Succeed(),
			"cidr is required on every entry")

		By("accepting and round-tripping the structured shape, descriptions preserved")
		kv := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec: appv1alpha1.KeyValueSpec{
				Name:   name,
				Plan:   "free",
				Public: true,
				IPAllowList: []appv1alpha1.IPAllowEntry{
					{CIDR: "203.0.113.0/24", Description: "office"},
					{CIDR: "10.0.0.0/8"},
				},
			},
		}
		Expect(k8sClient.Create(ctx, kv)).To(Succeed())
		got := &appv1alpha1.KeyValue{}
		Expect(k8sClient.Get(ctx, nn, got)).To(Succeed())
		Expect(got.Spec.IPAllowList).To(Equal(kv.Spec.IPAllowList))
		// Description-blind middleware rendering is a pure function pinned by
		// TestIPAllowListMiddlewareSpec (database_test.go) — not re-asserted
		// through the apiserver here.
	})
})

// w8/m134: a private store's pod must be able to start. A newborn private store
// runs no TLS listener and mounts its TLS Secret optional (its Certificate is
// requested only for a public store), so w8/181's birth listener, which
// required a Secret nothing would create, cannot recur: that left every
// default `bex kv create` in `creating`.
func TestKeyValueNewPrivateStoreMountsNoCertificateItNeverRequests(t *testing.T) {
	scheme := keyValueBackupTestScheme(t)
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "fresh-kv", Namespace: "default", UID: "kv-fresh-test"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme, KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "fresh-kv", Namespace: "default"}
	for range 2 {
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
	}
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if keyValueTemplateListens(&sts) || !keyValueVolumesSwitchTLS(sts.Spec.Template.Spec.Volumes) {
		t.Fatalf("a private newborn store requires a TLS Secret that is never created, so its pod can never start: volumes %+v", sts.Spec.Template.Spec.Volumes)
	}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: keyValueTLSName(kv), Namespace: "default"}, certificate); !apierrors.IsNotFound(err) {
		t.Fatalf("a private newborn store requested a public certificate (ACME latency and quota on every create): %v", err)
	}
	for _, c := range sts.Spec.Template.Spec.Containers {
		for _, arg := range c.Args {
			if arg == "--tls-port" {
				t.Fatalf("a private newborn store starts the TLS listener (args %v)", c.Args)
			}
		}
	}
	if err := cl.Get(ctx, nn, kv); err != nil {
		t.Fatal(err)
	}
	if kv.Status.TLSListener || !kv.Status.TLSRuntimeSwitch {
		t.Fatalf("status of a private newborn store: %+v", kv.Status)
	}
	// w9/134: the store keeps its external host from birth, as every Render
	// store answers an external string, and nothing routes it: no externalHost
	// for the edge, no Certificate (above) and no TLS port on its Service.
	if kv.Status.ReservedExternalHost != "fresh-kv.kv.example.test" || kv.Status.ExternalHost != "" {
		t.Fatalf("private newborn store: reserved host %q, routed host %q; want fresh-kv.kv.example.test and none",
			kv.Status.ReservedExternalHost, kv.Status.ExternalHost)
	}
	var service corev1.Service
	if err := cl.Get(ctx, nn, &service); err != nil {
		t.Fatal(err)
	}
	for _, port := range service.Spec.Ports {
		if port.Port == kvTLSPort || port.Port == KeyValueAllowListRefusalPort {
			t.Fatalf("a private store's Service carries an external port: %#v", service.Spec.Ports)
		}
	}

	// Where the platform has no Key Value domain, no store has an external
	// host to keep.
	bare := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "bare-kv", Namespace: "default", UID: "kv-bare-test"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free"},
	}
	cl = fake.NewClientBuilder().WithScheme(scheme).WithObjects(bare).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r = &KeyValueReconciler{Client: cl, Scheme: scheme}
	nn = types.NamespacedName{Name: "bare-kv", Namespace: "default"}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatalf("reconcile without a domain: %v", err)
	}
	if err := cl.Get(ctx, nn, bare); err != nil {
		t.Fatal(err)
	}
	if bare.Status.ReservedExternalHost != "" || bare.Status.ExternalHost != "" || bare.Status.Host == "" {
		t.Fatalf("store reconciled without a domain: %+v", bare.Status)
	}
}

// A store created public starts with the listener, and its Certificate is
// requested in the same reconcile, so the Secret its pod mounts can exist.
func TestKeyValueNewPublicStoreRequestsTheCertificateItMounts(t *testing.T) {
	scheme := keyValueBackupTestScheme(t)
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "pub-kv", Namespace: "default", UID: "kv-pub-test"},
		Spec:       appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff, Public: true},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(kv).
		WithStatusSubresource(&appv1alpha1.KeyValue{}).Build()
	r := &KeyValueReconciler{Client: cl, Scheme: scheme, KvDomain: "kv.example.test", ClusterIssuer: "letsencrypt-prod"}
	ctx := context.Background()
	nn := types.NamespacedName{Name: "pub-kv", Namespace: "default"}
	for range 2 {
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatalf("reconcile: %v", err)
		}
	}
	var sts appsv1.StatefulSet
	if err := cl.Get(ctx, nn, &sts); err != nil {
		t.Fatal(err)
	}
	if !keyValueVolumesSwitchTLS(sts.Spec.Template.Spec.Volumes) {
		t.Fatal("a public newborn store does not mount its certificate")
	}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: keyValueTLSName(kv), Namespace: "default"}, certificate); err != nil {
		t.Fatalf("the Secret the pod mounts has no Certificate to create it: %v", err)
	}
}

// expectStartsTLSFromMountedCertificate asserts the runtime-switch layout: an
// optional certificate mount and the start wrapper that opens the listener
// when the files are present.
func expectStartsTLSFromMountedCertificate(t *testing.T, sts *appsv1.StatefulSet) {
	t.Helper()
	args := sts.Spec.Template.Spec.Containers[0].Args
	if !keyValueVolumesSwitchTLS(sts.Spec.Template.Spec.Volumes) || len(args) < 3 || args[2] != kvTLSWrapperScript ||
		!strings.Contains(args[2], "--tls-port "+strconv.Itoa(kvTLSPort)) {
		t.Fatalf("Valkey does not start its TLS listener from the mounted certificate: %v", args)
	}
}
