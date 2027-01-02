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
	"maps"
	"slices"
	"strings"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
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

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func deletionApp(name string) *appv1alpha1.App {
	now := metav1.Now()
	return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: name, Namespace: "default", UID: types.UID("uid-" + name),
		Finalizers: []string{finalizer}, DeletionTimestamp: &now,
	}}
}

func deletionScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	scheme.AddKnownTypeWithName(certManagerCertificateGVK, &unstructured.Unstructured{})
	return scheme
}

func TestAppDeletionRetainsFinalizerAcrossTransientInventoryFailure(t *testing.T) {
	app := deletionApp("retry-app")
	failOnce := true
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app).
		WithStatusSubresource(&appv1alpha1.App{}).
		WithInterceptorFuncs(interceptor.Funcs{List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if _, ok := list.(*batchv1.JobList); ok && failOnce {
				failOnce = false
				return errors.New("transient Job inventory failure")
			}
			return c.List(ctx, list, opts...)
		}}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}); err == nil {
		t.Fatal("transient inventory failure was swallowed")
	}
	var current appv1alpha1.App
	if err := cl.Get(context.Background(), nn, &current); err != nil {
		t.Fatal(err)
	}
	if !controllerutil.ContainsFinalizer(&current, finalizer) {
		t.Fatal("inventory failure released the App finalizer")
	}
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), nn, &current); !apierrors.IsNotFound(err) {
		t.Fatalf("successful retry did not finish deletion: %v", err)
	}
}

// What kpack built an App's releases with goes before the App does, in kpack's
// own namespace and beside the build Jobs, where an operator without one wrote
// it. Another App's stays.
func TestAppDeletionRemovesBuildpackArtifactsFromBothNamespaces(t *testing.T) {
	ctx := context.Background()
	app := deletionApp("buildpack")
	app.Namespace = "apps"
	app.Spec.Repo = "https://github.com/acme/buildpack"
	artifacts := func(name, uid, kpackNamespace string) []client.Object {
		image := build.KpackImage(build.Options{Name: name, AppUID: uid, Revision: "gen-1", Repo: app.Spec.Repo,
			Registry: "zot.example", Namespace: "builds", KpackNamespace: kpackNamespace, AppNamespace: app.Namespace}, testSourceDigest)
		meta := metav1.ObjectMeta{Name: image.GetName(), Namespace: image.GetNamespace(), Labels: image.GetLabels()}
		return []client.Object{image, &corev1.Secret{ObjectMeta: meta}, &corev1.ServiceAccount{ObjectMeta: meta}, &corev1.Pod{ObjectMeta: meta}}
	}
	own := slices.Concat(artifacts(app.Name, string(app.UID), "builds-kpack"), artifacts(app.Name, string(app.UID), ""))
	others := artifacts("other", "uid-other", "builds-kpack")
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(slices.Concat([]client.Object{app}, own, others)...).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	r := &AppReconciler{Client: cl, BuildClient: cl, BuildNamespace: "builds", KpackNamespace: "builds-kpack", Scheme: cl.Scheme(), Mode: ModeKubernetes}
	if result, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil || result.RequeueAfter == 0 {
		t.Fatalf("first cleanup pass = result %+v err %v, want pending requeue", result, err)
	}
	if err := cl.Get(ctx, nn, &appv1alpha1.App{}); err != nil {
		t.Fatalf("the App went before its builds were seen gone: %v", err)
	}
	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, nn, &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the App outlived its builds: %v", err)
	}
	for _, obj := range own {
		if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), obj); !apierrors.IsNotFound(err) {
			t.Errorf("%T %s/%s outlived its App: %v", obj, obj.GetNamespace(), obj.GetName(), err)
		}
	}
	for _, obj := range others {
		if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
			t.Errorf("another App's %T is gone: %v", obj, err)
		}
	}
}

func TestAppDeletionDuringFirstBuildConvergesAcrossManagerRestart(t *testing.T) {
	app := deletionApp("first-build")
	app.Namespace = "apps"
	app.Spec.Repo = "https://github.com/acme/first-build"
	app.Labels = map[string]string{labelWorkspace: "tea-test"}
	o := build.Options{
		Repo: app.Spec.Repo, Ref: "main", Name: app.Name, AppUID: string(app.UID),
		Registry: "zot.example", Revision: "gen-1", Namespace: "builds",
		AppNamespace: app.Namespace, Workspace: app.Labels[labelWorkspace],
	}
	job := build.BuildJob(o, o.ImageRef())
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{
		Name: "first-build-pod", Namespace: "builds",
		Labels: execution.PodLabels(app.Name, string(app.UID), "build", app.Labels[labelWorkspace], app.Namespace, false),
	}}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app, job, pod).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	req := reconcile.Request{NamespacedName: nn}
	r := &AppReconciler{Client: cl, BuildClient: cl, BuildNamespace: "builds", Scheme: cl.Scheme(), Mode: ModeKubernetes}
	if result, err := r.Reconcile(context.Background(), req); err != nil || result.RequeueAfter == 0 {
		t.Fatalf("first cleanup pass = result %+v err %v, want pending requeue", result, err)
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); err != nil {
		t.Fatalf("finalizer released before fresh absence inventory: %v", err)
	}
	for _, obj := range []client.Object{
		&batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: job.Name, Namespace: job.Namespace}},
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: pod.Name, Namespace: pod.Namespace}},
	} {
		if err := cl.Get(context.Background(), client.ObjectKeyFromObject(obj), obj); !apierrors.IsNotFound(err) {
			t.Fatalf("first-build artifact %T survived delete pass: %v", obj, err)
		}
	}

	// A fresh reconciler models manager restart: no in-memory cleanup state is
	// required; it inventories the build namespace again and releases only after
	// observing the old UID's artifacts absent.
	restarted := &AppReconciler{Client: cl, BuildClient: cl, BuildNamespace: "builds", Scheme: cl.Scheme(), Mode: ModeKubernetes}
	if _, err := restarted.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Fatalf("App survived fresh absence proof after manager restart: %v", err)
	}
}

func TestAppDeletionRemovesHistoricalTLSSecretBeforeFinalizer(t *testing.T) {
	app := deletionApp("tls-history")
	app.Annotations = map[string]string{annotTLSSecretHistory: `["tls-history-tls-old.example.com"]`}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "tls-history-tls-old.example.com", Namespace: "default"}}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app, secret).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(secret), &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("historical TLS Secret survived: %v", err)
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); err != nil {
		t.Fatal("finalizer released before absence verification")
	}
	if _, err := r.Reconcile(context.Background(), reconcile.Request{NamespacedName: nn}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Fatalf("App remained after TLS absence was proven: %v", err)
	}
}

func TestTLSSecretHistoryStaysBoundedUnderChurn(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "tls-churn", Namespace: "default"}}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes}
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}

	// Each pass swaps in a fresh second host: index 0's "<app>-tls" name is
	// host-independent, so exactly one NEW Secret name enters the history per
	// pass — the delete/re-add cycle round 18 bounds.
	for i := range maxTLSSecretHistoryEntries + 50 {
		var current appv1alpha1.App
		if err := cl.Get(ctx, nn, &current); err != nil {
			t.Fatal(err)
		}
		current.Spec.Hosts = []string{"stable.example.com", fmt.Sprintf("h%d.example.com", i)}
		if err := r.recordTLSSecretHistory(ctx, &current); err != nil {
			t.Fatalf("record pass %d: %v", i, err)
		}
	}

	var final appv1alpha1.App
	if err := cl.Get(ctx, nn, &final); err != nil {
		t.Fatal(err)
	}
	names := tlsSecretHistory(&final)
	if len(names) != maxTLSSecretHistoryEntries {
		t.Fatalf("history len = %d, want the %d-entry cap", len(names), maxTLSSecretHistoryEntries)
	}
	newest := appv1alpha1.TLSSecretName(final.Name, false, fmt.Sprintf("h%d.example.com", maxTLSSecretHistoryEntries+49))
	if !slices.Contains(names, newest) {
		t.Errorf("newest name %q trimmed; the cap must keep the most recent entries", newest)
	}
	if oldest := appv1alpha1.TLSSecretName(final.Name, false, "h0.example.com"); slices.Contains(names, oldest) {
		t.Errorf("oldest churned name %q retained past the cap", oldest)
	}
	if !slices.Contains(names, final.Name+"-tls") {
		t.Errorf("the stable first-host name %q must survive", final.Name+"-tls")
	}
}

func TestDeleteTLSSecretsUsesUncachedClientForTenantNamespace(t *testing.T) {
	ctx := context.Background()
	scheme := deletionScheme(t)
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{
		Name: "tenant-tls", Namespace: "tea-test",
		Annotations: map[string]string{annotTLSSecretHistory: `["tenant-tls-tls"]`},
	}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "tenant-tls-tls", Namespace: app.Namespace}}
	cached := fake.NewClientBuilder().WithScheme(scheme).
		WithInterceptorFuncs(interceptor.Funcs{List: func(_ context.Context, _ client.WithWatch, list client.ObjectList, _ ...client.ListOption) error {
			if _, ok := list.(*corev1.SecretList); ok {
				return errors.New("unknown namespace for the cache")
			}
			return nil
		}}).Build()
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: app.Namespace}}
	direct := fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace, secret).Build()
	r := &AppReconciler{Client: cached, BuildClient: direct, Scheme: scheme}

	done, err := r.deleteTLSSecrets(ctx, app)
	if err != nil || done {
		t.Fatalf("first TLS cleanup pass = done %v err %v, want pending delete", done, err)
	}
	done, err = r.deleteTLSSecrets(ctx, app)
	if err != nil || !done {
		t.Fatalf("second TLS cleanup pass = done %v err %v, want observed absence", done, err)
	}
	if err := direct.Get(ctx, client.ObjectKeyFromObject(secret), &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("tenant TLS Secret survived direct-client cleanup: %v", err)
	}
}

func TestDeleteTLSSecretsConvergesWhenTenantNamespaceIsTerminating(t *testing.T) {
	ctx := context.Background()
	scheme := deletionScheme(t)
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "tenant-tls", Namespace: "tea-deleting"}}
	now := metav1.Now()
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name: app.Namespace, DeletionTimestamp: &now, Finalizers: []string{"kubernetes"},
	}}
	direct := fake.NewClientBuilder().WithScheme(scheme).WithObjects(namespace).
		WithInterceptorFuncs(interceptor.Funcs{List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return apierrors.NewForbidden(corev1.Resource("secrets"), "", errors.New("tenant RoleBinding already removed"))
		}}).Build()
	r := &AppReconciler{Client: direct, BuildClient: direct, Scheme: scheme}

	done, err := r.deleteTLSSecrets(ctx, app)
	if err != nil || !done {
		t.Fatalf("terminating namespace TLS cleanup = done %v err %v, want converged", done, err)
	}
}

func TestAppDeletionQuiescesIngressAndCertificateBeforeTLSSecret(t *testing.T) {
	app := deletionApp("tls-live")
	app.Annotations = map[string]string{annotTLSSecretHistory: `["tls-live-tls"]`}
	ingress := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
	certificate := &unstructured.Unstructured{}
	certificate.SetGroupVersionKind(certManagerCertificateGVK)
	certificate.SetName("tls-live-tls")
	certificate.SetNamespace(app.Namespace)
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "tls-live-tls", Namespace: app.Namespace}}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app, ingress, certificate, secret).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes, ClusterIssuer: "letsencrypt-prod"}
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	req := reconcile.Request{NamespacedName: nn}

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(ingress), &networkingv1.Ingress{}); !apierrors.IsNotFound(err) {
		t.Fatalf("Ingress survived first cleanup stage: %v", err)
	}
	firstCertificateProbe := &unstructured.Unstructured{}
	firstCertificateProbe.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(certificate), firstCertificateProbe); err != nil {
		t.Fatalf("Certificate removed before Ingress absence was observed: %v", err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(secret), &corev1.Secret{}); err != nil {
		t.Fatalf("TLS Secret removed while its producer was live: %v", err)
	}

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	probeCertificate := &unstructured.Unstructured{}
	probeCertificate.SetGroupVersionKind(certManagerCertificateGVK)
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(certificate), probeCertificate); !apierrors.IsNotFound(err) {
		t.Fatalf("Certificate survived second cleanup stage: %v", err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(secret), &corev1.Secret{}); err != nil {
		t.Fatalf("TLS Secret removed before Certificate absence was observed: %v", err)
	}

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(secret), &corev1.Secret{}); !apierrors.IsNotFound(err) {
		t.Fatalf("TLS Secret survived producer shutdown: %v", err)
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); err != nil {
		t.Fatal("finalizer released before TLS Secret absence was observed")
	}

	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Fatalf("App survived ordered TLS teardown: %v", err)
	}
}

// ingressOwnershipFixture is a reconciler over a fake API server that gives
// each new object a UID, as a real one does: the same name with another UID is
// another object.
func ingressOwnershipFixture(t *testing.T, issuer string, apps ...*appv1alpha1.App) (*AppReconciler, client.Client) {
	t.Helper()
	scheme := newHostRedirectScheme()
	scheme.AddKnownTypeWithName(certManagerCertificateGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(certManagerCertificateGVK.GroupVersion().WithKind("CertificateList"), &unstructured.UnstructuredList{})
	created := 0
	builder := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(&appv1alpha1.App{}).
		WithInterceptorFuncs(interceptor.Funcs{Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			created++
			obj.SetUID(types.UID(fmt.Sprintf("created-%d", created)))
			obj.SetCreationTimestamp(metav1.Now())
			return c.Create(ctx, obj, opts...)
		}})
	for _, app := range apps {
		builder = builder.WithObjects(app)
	}
	cl := builder.Build()
	return &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes, BaseDomain: "onbex.co",
		HTTPSRedirect: true, ClusterIssuer: issuer, WildcardClusterIssuer: issuer}, cl
}

// pairedSpec serves example.com and redirects www.example.com to it, unless
// change says otherwise.
func pairedSpec(change ...func(*appv1alpha1.AppSpec)) appv1alpha1.AppSpec {
	spec := appv1alpha1.AppSpec{
		Hosts:         []string{"example.com", "www.example.com"},
		HostRedirects: map[string]string{"www.example.com": "example.com"},
	}
	for _, c := range change {
		c(&spec)
	}
	return spec
}

func exposedApp(name string, spec appv1alpha1.AppSpec) *appv1alpha1.App {
	app := deletionApp(name)
	app.DeletionTimestamp = nil
	app.Spec = spec
	app.Spec.Expose = true
	return app
}

// writeIngresses brings app's Ingresses to what its spec asks for.
func writeIngresses(t *testing.T, r *AppReconciler, app *appv1alpha1.App) {
	t.Helper()
	ctx := context.Background()
	if err := r.recordTLSSecretHistory(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcileIngress(ctx, app, app.Spec.EffectiveHosts(app.Name, r.BaseDomain), app.Name, 3000, nil); err != nil {
		t.Fatal(err)
	}
}

// issueForIngresses does what cert-manager's ingress-shim does between two
// passes of the operator: every TLS entry of every live Ingress that names an
// issuer has its Certificate, made again when it was deleted, and its Secret.
func issueForIngresses(t *testing.T, cl client.Client) {
	t.Helper()
	ctx := context.Background()
	var ingresses networkingv1.IngressList
	if err := cl.List(ctx, &ingresses); err != nil {
		t.Fatal(err)
	}
	for i := range ingresses.Items {
		ing := &ingresses.Items[i]
		if ing.Annotations[certManagerClusterIssuerAnnotation] == "" || !ing.DeletionTimestamp.IsZero() {
			continue
		}
		for name := range ingressTLSSecretNames(ing) {
			certificate := &unstructured.Unstructured{}
			certificate.SetGroupVersionKind(certManagerCertificateGVK)
			certificate.SetName(name)
			certificate.SetNamespace(ing.Namespace)
			if err := controllerutil.SetControllerReference(ing, certificate, cl.Scheme()); err != nil {
				t.Fatal(err)
			}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ing.Namespace}}
			for _, obj := range []client.Object{certificate, secret} {
				if err := cl.Create(ctx, obj); err != nil && !apierrors.IsAlreadyExists(err) {
					t.Fatal(err)
				}
			}
		}
	}
}

// deleteToCompletion deletes app and runs finalizer passes, cert-manager acting
// after each, until the App is gone. Ten is well above what its stages need.
func deleteToCompletion(t *testing.T, r *AppReconciler, cl client.Client, app *appv1alpha1.App) {
	t.Helper()
	ctx := context.Background()
	if err := cl.Delete(ctx, app); err != nil {
		t.Fatal(err)
	}
	nn := client.ObjectKeyFromObject(app)
	for range 10 {
		if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: nn}); err != nil {
			t.Fatal(err)
		}
		issueForIngresses(t, cl)
		if err := cl.Get(ctx, nn, &appv1alpha1.App{}); apierrors.IsNotFound(err) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
	}
	t.Fatalf("App %s still has its finalizer after ten passes", app.Name)
}

// ingressAndTLSObjects names every Ingress, Certificate and Secret there is.
func ingressAndTLSObjects(t *testing.T, cl client.Client) []string {
	t.Helper()
	names := make([]string, 0, 8)
	for _, gvk := range []schema.GroupVersionKind{
		networkingv1.SchemeGroupVersion.WithKind("Ingress"), certManagerCertificateGVK, corev1.SchemeGroupVersion.WithKind("Secret"),
	} {
		list := &metav1.PartialObjectMetadataList{}
		list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
		if err := cl.List(context.Background(), list); err != nil {
			t.Fatal(err)
		}
		for i := range list.Items {
			names = append(names, gvk.Kind+"/"+list.Items[i].Name)
		}
	}
	slices.Sort(names)
	return names
}

// A deleted App takes every Ingress it owns with it, and so every Certificate
// and TLS Secret, whatever custom domains it had.
func TestAppDeletionRemovesEveryIngressTheAppOwns(t *testing.T) {
	const issuer = "letsencrypt-prod"
	for _, tc := range []struct {
		name     string
		spec     appv1alpha1.AppSpec
		noIssuer bool
		// before changes the cluster after the Ingresses were written and
		// before the App is deleted.
		before func(*testing.T, client.Client, *appv1alpha1.App)
		want   []string // the Ingresses the App had
	}{
		{name: "web service with a www/apex pair", spec: pairedSpec(), want: []string{"web", "web.host-redirects"}},
		{
			name: "static site with a www/apex pair",
			spec: pairedSpec(func(s *appv1alpha1.AppSpec) { s.Type = appv1alpha1.TypeStaticSite }),
			want: []string{"web", "web.host-redirects"},
		},
		{
			name: "only the redirecting half is verified",
			spec: pairedSpec(func(s *appv1alpha1.AppSpec) { s.Hosts = []string{"www.example.com"} }),
			want: []string{"web", "web.host-redirects"},
		},
		{
			name: "a pair and a wildcard",
			spec: pairedSpec(func(s *appv1alpha1.AppSpec) { s.Hosts = append(s.Hosts, "*.example.com") }),
			want: []string{"web", "web.host-redirects", "web.wildcard"},
		},
		{
			name: "the domain is removed and no reconcile follows",
			spec: pairedSpec(),
			before: func(t *testing.T, cl client.Client, app *appv1alpha1.App) {
				app.Spec.Hosts, app.Spec.HostRedirects = nil, nil
				if err := cl.Update(context.Background(), app); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"web", "web.host-redirects"},
		},
		{
			name: "the serving Ingress is already gone",
			spec: pairedSpec(),
			before: func(t *testing.T, cl client.Client, app *appv1alpha1.App) {
				if err := cl.Delete(context.Background(), &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"web", "web.host-redirects"},
		},
		{name: "no cluster issuer", spec: pairedSpec(), noIssuer: true, want: []string{"web", "web.host-redirects"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := exposedApp("web", tc.spec)
			clusterIssuer := issuer
			if tc.noIssuer {
				clusterIssuer = ""
			}
			r, cl := ingressOwnershipFixture(t, clusterIssuer, app)
			writeIngresses(t, r, app)
			issueForIngresses(t, cl)
			var had []string
			for _, name := range ingressAndTLSObjects(t, cl) {
				if ingress, ok := strings.CutPrefix(name, "Ingress/"); ok {
					had = append(had, ingress)
				}
			}
			if !slices.Equal(had, tc.want) {
				t.Fatalf("Ingresses before the deletion = %v, want %v", had, tc.want)
			}
			if tc.before != nil {
				tc.before(t, cl, app)
			}

			deleteToCompletion(t, r, cl, app)
			if left := ingressAndTLSObjects(t, cl); len(left) > 0 {
				t.Errorf("the deleted App left %v", left)
			}
		})
	}
}

// A service may be called "<app>-host-redirects", the name <app>'s redirect
// Ingress had. Neither deleting nor reconciling one of the two touches the
// Ingress the other controls.
func TestAppKeepsTheIngressAnotherAppControls(t *testing.T) {
	const shared = "web-host-redirects"
	for _, tc := range []struct {
		name      string
		web       appv1alpha1.AppSpec
		holder    string // the App that controls the Ingress named shared
		reconcile bool   // reconcile the other App instead of deleting it
	}{
		{name: "deleting web", holder: shared},
		{name: "deleting the service called web-host-redirects", web: pairedSpec(), holder: "web"},
		{name: "reconciling web", holder: shared, reconcile: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			apps := map[string]*appv1alpha1.App{"web": exposedApp("web", tc.web), shared: exposedApp(shared, appv1alpha1.AppSpec{})}
			r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", apps["web"], apps[shared])
			writeIngresses(t, r, apps[tc.holder])
			if tc.holder == "web" {
				backToPriorRedirectIngress(t, r, cl, apps["web"])
			}
			key := client.ObjectKey{Namespace: "default", Name: shared}
			var before, after networkingv1.Ingress
			if err := cl.Get(ctx, key, &before); err != nil {
				t.Fatal(err)
			}
			if before.UID == "" || !metav1.IsControlledBy(&before, apps[tc.holder]) {
				t.Fatalf("the Ingress is not %s's own: %+v", tc.holder, before.ObjectMeta)
			}

			other := apps["web"]
			if tc.holder == "web" {
				other = apps[shared]
			}
			if tc.reconcile {
				writeIngresses(t, r, other)
			} else {
				deleteToCompletion(t, r, cl, other)
			}

			if err := cl.Get(ctx, key, &after); err != nil {
				t.Fatalf("%s lost its Ingress: %v", tc.holder, err)
			}
			if after.UID != before.UID {
				t.Errorf("%s's Ingress was replaced: UID %s, was %s", tc.holder, after.UID, before.UID)
			}
		})
	}
}

// backToPriorRedirectIngress gives app's redirect Ingress the name it had
// until 2027-01-02, with its Certificates, as an operator of then left them.
func backToPriorRedirectIngress(t *testing.T, r *AppReconciler, cl client.Client, app *appv1alpha1.App) *networkingv1.Ingress {
	t.Helper()
	ctx := context.Background()
	var current networkingv1.Ingress
	if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: hostRedirectIngressName(app.Name)}, &current); err != nil {
		t.Fatal(err)
	}
	prior := &networkingv1.Ingress{
		ObjectMeta: metav1.ObjectMeta{Name: app.Name + "-host-redirects", Namespace: app.Namespace,
			Labels: current.Labels, Annotations: current.Annotations, OwnerReferences: current.OwnerReferences},
		Spec: current.Spec,
	}
	if err := cl.Create(ctx, prior); err != nil {
		t.Fatal(err)
	}
	if err := r.adoptCertificates(ctx, prior, &current); err != nil {
		t.Fatal(err)
	}
	if err := cl.Delete(ctx, &current); err != nil {
		t.Fatal(err)
	}
	return prior
}

// A service called "web-host-redirects" and web's redirects each have an
// Ingress, whichever was written first, and each outlives the other.
func TestAServiceMayBeNamedLikeAnothersRedirects(t *testing.T) {
	const named = "web-host-redirects"
	for _, order := range [][]string{{"web", named}, {named, "web"}} {
		for _, deleted := range order {
			t.Run(order[0]+" first, "+deleted+" deleted", func(t *testing.T) {
				apps := map[string]*appv1alpha1.App{"web": exposedApp("web", pairedSpec()), named: exposedApp(named, appv1alpha1.AppSpec{})}
				r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", apps["web"], apps[named])
				for range 2 {
					for _, name := range order {
						writeIngresses(t, r, apps[name])
					}
					issueForIngresses(t, cl)
				}
				hosts := map[string][]string{"web": {"web.onbex.co", "example.com", "www.example.com"}, named: {named + ".onbex.co"}}
				requireDistinctTraefikRouters(t, cl, slices.Concat(hosts["web"], hosts[named])...)

				deleteToCompletion(t, r, cl, apps[deleted])
				kept := order[0]
				if kept == deleted {
					kept = order[1]
				}
				requireDistinctTraefikRouters(t, cl, hosts[kept]...)
			})
		}
	}
}

// An App whose redirect Ingress has the name it had until 2027-01-02 moves to
// the new one in one pass. Its hosts are routed at every step, and each
// Certificate stays the one it was: deleting the prior Ingress takes only what
// it still controls.
func TestRedirectIngressMovesOffItsPriorName(t *testing.T) {
	ctx := context.Background()
	spec := pairedSpec(func(s *appv1alpha1.AppSpec) {
		s.Hosts = append(s.Hosts, "example.org", "www.example.org")
		s.HostRedirects["www.example.org"] = "example.org"
	})
	app := exposedApp("web", spec)
	r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", app)
	writeIngresses(t, r, app)
	issueForIngresses(t, cl)
	prior := backToPriorRedirectIngress(t, r, cl, app)
	certificate := func(host string) *unstructured.Unstructured {
		t.Helper()
		cert := &unstructured.Unstructured{}
		cert.SetGroupVersionKind(certManagerCertificateGVK)
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: appv1alpha1.TLSSecretName("web", false, host)}, cert); err != nil {
			t.Fatal(err)
		}
		return cert
	}
	// One the operator took over for another issuer is the App's, not the
	// Ingress's, and stays so.
	takenOverBefore := certificate("www.example.org")
	takenOverBefore.SetOwnerReferences([]metav1.OwnerReference{*metav1.NewControllerRef(app, appv1alpha1.SchemeGroupVersion.WithKind("App"))})
	if err := cl.Update(ctx, takenOverBefore); err != nil {
		t.Fatal(err)
	}
	before := certificate("www.example.com")
	if !metav1.IsControlledBy(before, prior) {
		t.Fatalf("the prior Ingress does not control its Certificate: %v", before.GetOwnerReferences())
	}

	var atDelete error
	deleted := 0
	r.Client = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
		if obj.GetName() == prior.Name {
			deleted++
			var current networkingv1.Ingress
			atDelete = c.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web.host-redirects"}, &current)
			if atDelete == nil && !metav1.IsControlledBy(certificate("www.example.com"), &current) {
				atDelete = errors.New("the prior Ingress still controls the Certificate")
			}
		}
		return c.Delete(ctx, obj, opts...)
	}})
	writeIngresses(t, r, app)
	if deleted != 1 || atDelete != nil {
		t.Fatalf("prior Ingress deleted %d times, want once; the new one then: %v", deleted, atDelete)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(prior), &networkingv1.Ingress{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the prior Ingress is still there: %v", err)
	}
	requireDistinctTraefikRouters(t, cl, app.Spec.EffectiveHosts("web", r.BaseDomain)...)
	if after := certificate("www.example.com"); after.GetUID() != before.GetUID() {
		t.Errorf("the Certificate was replaced: UID %s, was %s", after.GetUID(), before.GetUID())
	}
	if after := certificate("www.example.org"); !metav1.IsControlledBy(after, app) {
		t.Errorf("the Certificate the App took over is now %v's", after.GetOwnerReferences())
	}

	// The next pass gives each host its one path back, and so the router name
	// and metric series it had before the move.
	writeIngresses(t, r, app)
	for _, host := range []string{"www.example.com", "www.example.org"} {
		if n := ingressPaths(t, cl, "default", "web.host-redirects", host); n != 1 {
			t.Errorf("%s has %d paths after the move, want 1", host, n)
		}
		if was, is := appv1alpha1.TraefikRouterKey("default", prior.Name, host, "/"), appv1alpha1.TraefikRouterKey("default", "web.host-redirects", host, "/"); was != is {
			t.Errorf("%s's router key was %q and is %q", host, was, is)
		}
	}
}

// Deleting an App removes its TLS Secrets, one no record of its names
// included, and leaves those of a live App whose name begins like them.
func TestAppDeletionKeepsTheTLSSecretsOfAnAppNamedLikeThem(t *testing.T) {
	ctx := context.Background()
	web := exposedApp("web", appv1alpha1.AppSpec{Hosts: []string{"example.com"}})
	shop := exposedApp("web-tls-shop", appv1alpha1.AppSpec{Host: "shop.example", Hosts: []string{"www.shop.example"}})
	// A host shop served once: only its history names the Secret now.
	shop.Annotations = map[string]string{annotTLSSecretHistory: `["web-tls-shop-tls-old.shop.example"]`}
	r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", web, shop)
	for _, app := range []*appv1alpha1.App{web, shop} {
		writeIngresses(t, r, app)
	}
	issueForIngresses(t, cl)
	for _, name := range []string{"web-tls-shop-tls-old.shop.example", "web-tls-unrecorded.example.com"} {
		if err := cl.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"}}); err != nil {
			t.Fatal(err)
		}
	}
	secrets := func() map[string]types.UID {
		var list corev1.SecretList
		if err := cl.List(ctx, &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]types.UID{}
		for i := range list.Items {
			out[list.Items[i].Name] = list.Items[i].UID
		}
		return out
	}
	want := secrets()
	for _, name := range []string{"web-tls-example.com", "web-tls-unrecorded.example.com"} {
		if _, ok := want[name]; !ok {
			t.Fatalf("web has no Secret %s before its deletion: %v", name, want)
		}
		delete(want, name)
	}
	if len(want) != 3 {
		t.Fatalf("Secrets of web-tls-shop = %v, want its first host's, its second's and its old one's", want)
	}

	deleteToCompletion(t, r, cl, web)
	if got := secrets(); !maps.Equal(got, want) {
		t.Errorf("Secrets after web's deletion = %v, want web-tls-shop's untouched: %v", got, want)
	}
}

// Every host of every service has a Certificate and a Secret of its own,
// whatever the services and their hosts are called and whichever is written
// first, and deleting one service leaves the other's as they were.
func TestEveryServiceKeepsItsCertificates(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ host, other, otherHost string }{
		{"shop-tls-foo.com", "web-tls-shop", "foo.com"},
		{"tls-foo.com", "web-tls", "foo.com"},
		{"shop-tls--wildcard.foo.com", "web-tls-shop", "*.foo.com"},
	} {
		for _, webFirst := range []bool{true, false} {
			for _, deleted := range []string{"web", tc.other} {
				t.Run(fmt.Sprintf("web at %s, %s at %s, web first %v, %s deleted", tc.host, tc.other, tc.otherHost, webFirst, deleted), func(t *testing.T) {
					apps := map[string]*appv1alpha1.App{
						"web":    exposedApp("web", appv1alpha1.AppSpec{Hosts: []string{tc.host}}),
						tc.other: exposedApp(tc.other, appv1alpha1.AppSpec{Hosts: []string{tc.otherHost}}),
					}
					order := []string{"web", tc.other}
					if !webFirst {
						slices.Reverse(order)
					}
					r, cl := ingressOwnershipFixture(t, "letsencrypt-prod", apps["web"], apps[tc.other])
					for _, name := range order {
						writeIngresses(t, r, apps[name])
						issueForIngresses(t, cl)
					}
					// certificateOf is the UIDs of app's one Certificate and its
					// Secret, the Certificate its own Ingress's.
					certificateOf := func(app string) [2]types.UID {
						t.Helper()
						var ingresses networkingv1.IngressList
						if err := cl.List(ctx, &ingresses); err != nil {
							t.Fatal(err)
						}
						var out [2]types.UID
						for i := range ingresses.Items {
							ing := &ingresses.Items[i]
							if !metav1.IsControlledBy(ing, apps[app]) {
								continue
							}
							for name := range ingressTLSSecretNames(ing) {
								cert, secret := &unstructured.Unstructured{}, &corev1.Secret{}
								cert.SetGroupVersionKind(certManagerCertificateGVK)
								for _, obj := range []client.Object{cert, secret} {
									if err := cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: name}, obj); err != nil {
										t.Fatal(err)
									}
								}
								if !metav1.IsControlledBy(cert, ing) {
									t.Fatalf("%s's Certificate %s is %v's", app, name, cert.GetOwnerReferences())
								}
								out = [2]types.UID{cert.GetUID(), secret.GetUID()}
							}
						}
						if out[0] == "" || out[1] == "" {
							t.Fatalf("%s has no Certificate", app)
						}
						return out
					}
					kept := order[0]
					if kept == deleted {
						kept = order[1]
					}
					certificateOf(deleted)
					before := certificateOf(kept)
					deleteToCompletion(t, r, cl, apps[deleted])
					if after := certificateOf(kept); after != before {
						t.Errorf("%s's Certificate and Secret were replaced: %v, were %v", kept, after, before)
					}
				})
			}
		}
	}
}

func TestStaticAppDeletionWaitsForPurgeCompletionAndJobAbsence(t *testing.T) {
	app := deletionApp("static-delete")
	app.Spec.Type = appv1alpha1.TypeStaticSite
	creds := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "static-creds", Namespace: app.Namespace}, Data: map[string][]byte{
		"AWS_ACCESS_KEY_ID":     []byte("test-access"),
		"AWS_SECRET_ACCESS_KEY": []byte("test-secret"),
	}}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).WithObjects(app, creds).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).Build()
	store := publish.Store{Bucket: "static", Endpoint: "https://s3.example", Secret: "static-creds"}
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes, StaticStore: store}
	nn := types.NamespacedName{Name: app.Name, Namespace: app.Namespace}
	req := reconcile.Request{NamespacedName: nn}
	if _, err := r.Reconcile(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	desired := staticPurgeJob(t, app, store)
	var job batchv1.Job
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(desired), &job); err != nil {
		t.Fatalf("static purge Job not persisted: %v", err)
	}
	job.Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := cl.Status().Update(context.Background(), &job); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if _, err := r.Reconcile(context.Background(), req); err != nil {
			t.Fatal(err)
		}
	}
	if err := cl.Get(context.Background(), nn, &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Fatalf("static App survived proven purge completion: %v", err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(desired), &batchv1.Job{}); !apierrors.IsNotFound(err) {
		t.Fatalf("static purge Job survived finalization: %v", err)
	}
}

// TestAppDeletionReadsNoGoneBuildArtifactOnPendingPasses pins w22/131. A
// finalization that a running cleanup holds pending requeues every two
// seconds, and each pass used to ask the API server, through the uncached
// build-plane client, for every build Secret the App's builds may have copied
// and for the retired execution-egress policy, gone or not: about nine GETs
// answered 404 a pass on production. A name the reclaim's listing of the build
// namespace lacks is no longer read, so across the whole finalization, a
// manager restart included, each costs at most one such GET. The owner-gated
// deletes still remove what the App owns and keep a same-named foreign Secret.
func TestAppDeletionReadsNoGoneBuildArtifactOnPendingPasses(t *testing.T) {
	ctx := context.Background()
	const buildNS = "bex-build"
	app := staticDeletionApp("held")
	// Built from a repository, so revoking its registry credentials takes a
	// pass of its own after the purge.
	app.Spec.Repo = "https://example.test/held.git"
	app.Spec.EnvFromSecrets = []string{"shared-env"}
	// The managed OIDC copy's component is outside the reclaim's set, so only
	// the by-name sweep deletes it.
	oidc := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: buildManagedOIDCSecretName(app.Name), Namespace: buildNS,
		Labels: artifactLabels(app, "managed-oidc-secret"),
	}}
	foreign := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "shared-env", Namespace: buildNS,
		Labels: execution.ArtifactIdentity{Name: "other", UID: "uid-other"}.Labels("copied-secret"),
	}}
	execPolicy := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
		Name: build.JobName(app.Name, "execution-egress"), Namespace: buildNS,
		Labels: artifactLabels(app, "execution-network-policy"),
	}}
	pullSecret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: appIdentity(app).PullSecretName(), Namespace: app.Namespace,
		Labels: artifactLabels(app, buildRegistryComponent),
	}}
	recording := false
	gone := map[string]int{} // "<kind>/<name>" in the build namespace -> the finalizer's GETs answered 404
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).
		WithObjects(app, oidc, foreign, execPolicy, pullSecret, staticPurgeCreds(buildNS)).
		WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{}).
		WithInterceptorFuncs(interceptor.Funcs{Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			err := c.Get(ctx, key, obj, opts...)
			if recording && key.Namespace == buildNS && apierrors.IsNotFound(err) {
				switch obj.(type) {
				case *corev1.Secret:
					gone["Secret/"+key.Name]++
				case *networkingv1.NetworkPolicy:
					gone["NetworkPolicy/"+key.Name]++
				}
			}
			return err
		}}).Build()
	newReconciler := func() *AppReconciler {
		return &AppReconciler{
			Client: cl, BuildClient: cl, BuildNamespace: buildNS, Scheme: cl.Scheme(), Mode: ModeKubernetes,
			StaticStore: publish.Store{Bucket: "static", Endpoint: "https://s3.example", Secret: "static-creds"},
			PerAppRegistry: &registry.Creds{
				Client: cl, ZotNamespace: "zot", HTPasswdName: "zot-htpasswd", ConfigName: "zot-config",
			},
		}
	}
	req := reconcile.Request{NamespacedName: types.NamespacedName{Name: app.Name, Namespace: app.Namespace}}
	reconcilePass := func(r *AppReconciler) reconcile.Result {
		t.Helper()
		recording = true
		defer func() { recording = false }()
		result, err := r.Reconcile(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	r := newReconciler()
	for pass := range 5 {
		if result := reconcilePass(r); result.RequeueAfter != settleRequeue {
			t.Fatalf("pass %d requeue = %v, want settleRequeue while the purge runs", pass, result.RequeueAfter)
		}
	}
	for _, obj := range []client.Object{oidc, execPolicy} {
		if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), obj); !apierrors.IsNotFound(err) {
			t.Fatalf("owned %T %s survived the pending passes: %v", obj, obj.GetName(), err)
		}
	}

	// The purge completes, and a restarted manager finishes the finalization.
	var jobs batchv1.JobList
	if err := cl.List(ctx, &jobs, client.InNamespace(buildNS)); err != nil || len(jobs.Items) != 1 {
		t.Fatalf("purge Jobs = %+v err %v, want the one running purge", jobs.Items, err)
	}
	jobs.Items[0].Status.Conditions = []batchv1.JobCondition{{Type: batchv1.JobComplete, Status: corev1.ConditionTrue}}
	if err := cl.Status().Update(ctx, &jobs.Items[0]); err != nil {
		t.Fatal(err)
	}
	r = newReconciler()
	for range 4 {
		reconcilePass(r)
	}
	if err := cl.Get(ctx, req.NamespacedName, &appv1alpha1.App{}); !apierrors.IsNotFound(err) {
		t.Fatalf("App survived its completed finalization: %v", err)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(foreign), &corev1.Secret{}); err != nil {
		t.Fatalf("a same-named foreign build Secret was deleted: %v", err)
	}
	for key, n := range gone {
		if n > 1 {
			t.Errorf("%s: %d GETs answered 404, want at most one", key, n)
		}
	}
}
