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
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	controllerconfig "sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// requestLog records every request sent through a rest.Config it wraps, as
// "METHOD path?query".
type requestLog struct {
	mu       sync.Mutex
	requests []string
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func (l *requestLog) wrap(next http.RoundTripper) http.RoundTripper {
	return roundTripFunc(func(req *http.Request) (*http.Response, error) {
		l.mu.Lock()
		l.requests = append(l.requests, req.Method+" "+req.URL.Path+"?"+req.URL.RawQuery)
		l.mu.Unlock()
		return next.RoundTrip(req)
	})
}

func (l *requestLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests = nil
}

// matching returns the recorded requests that start with prefix.
func (l *requestLog) matching(prefix string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(l.requests), func(r string) bool { return !strings.HasPrefix(r, prefix) })
}

// The manager's client as cmd/manager builds it (ManagerClientOptions), run as
// a user bound to the operator's own generated ClusterRole, so the API server
// answers it as it answers the operator on production (w22/m1132).
var _ = Describe("The manager client's unstructured reads (w22/m1132)", func() {
	It("serves Middleware reads from its cache and reads ObjectStores direct, which it may not list", func() {
		admin := k8sClient
		suffix := fmt.Sprintf("%d", time.Now().UnixNano())
		userName := "manager-client-" + suffix

		roles := parseClusterRoles(filepath.Join("..", "..", "config", "rbac", "role.yaml"))
		Expect(roles).To(HaveLen(1))
		role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: userName}, Rules: roles[0].Rules}
		Expect(admin.Create(ctx, role)).To(Succeed())
		DeferCleanup(func() { _ = admin.Delete(context.Background(), role) })
		binding := &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: userName},
			RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: userName},
			Subjects:   []rbacv1.Subject{{Kind: "User", Name: userName}},
		}
		Expect(admin.Create(ctx, binding)).To(Succeed())
		DeferCleanup(func() { _ = admin.Delete(context.Background(), binding) })

		user, err := testEnv.AddUser(envtest.User{Name: userName, Groups: []string{"system:authenticated"}}, cfg)
		Expect(err).NotTo(HaveOccurred())
		userConfig := rest.CopyConfig(user.Config())
		log := &requestLog{}
		userConfig.WrapTransport = log.wrap

		By("checking the operator's ClusterRole may get ObjectStores but not list them")
		direct, err := client.New(user.Config(), client.Options{Scheme: admin.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		stores := &unstructured.UnstructuredList{}
		stores.SetGroupVersionKind(barmanCloudObjectStoreGVK.GroupVersion().WithKind("ObjectStoreList"))
		Expect(direct.List(ctx, stores)).To(MatchError(apierrors.IsForbidden, "listing ObjectStores is forbidden"))

		skipNameValidation := true
		mgr, err := ctrl.NewManager(userConfig, ctrl.Options{
			Scheme:     admin.Scheme(),
			Cache:      NamespacedSecretCacheOptions("default"),
			Client:     ManagerClientOptions(),
			Metrics:    metricsserver.Options{BindAddress: "0"},
			Controller: controllerconfig.Controller{SkipNameValidation: &skipNameValidation},
		})
		Expect(err).NotTo(HaveOccurred())
		backupSecret := "manager-client-s3-" + suffix
		Expect((&DatabaseReconciler{
			Client: mgr.GetClient(), Scheme: mgr.GetScheme(),
			// Secrets and ConfigMaps go through clients of their own on
			// production too; neither is what this spec is about.
			SecretClient: admin, ConfigMapClient: admin,
			BackupSourceNamespace: "default",
			Backup: BackupStore{
				DestinationPath: "s3://bex-test/postgres", EndpointURL: "https://s3.example.test", S3Secret: backupSecret,
			},
			s3HTTP: &archiveStore{},
		}).SetupWithManager(mgr)).To(Succeed())
		managerCtx, stop := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- mgr.Start(managerCtx) }()
		DeferCleanup(func() {
			stop()
			Eventually(done, 30*time.Second).Should(Receive(BeNil()))
		})
		Expect(mgr.GetCache().WaitForCacheSync(ctx)).To(BeTrue())
		cached := mgr.GetClient()

		By("reading Middlewares, absent and present, from the cache")
		owner := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "manager-client-" + suffix, Namespace: "default"},
			Spec:       appv1alpha1.AppSpec{Image: "traefik/whoami", Port: 3000, Suspended: true},
		}
		Expect(admin.Create(ctx, owner)).To(Succeed())
		DeferCleanup(func() { _ = admin.Delete(context.Background(), owner) })
		present, absent := owner.Name+"-present", owner.Name+"-absent"
		spec := cidrMiddlewareSpec([]string{"203.0.113.0/24"})
		Expect(upsertOwned(ctx, cached, mgr.GetScheme(), owner, traefikHTTPMiddlewareGVK, present, spec)).To(Succeed())
		Eventually(func() error {
			mw := &unstructured.Unstructured{}
			mw.SetGroupVersionKind(traefikHTTPMiddlewareGVK)
			return cached.Get(ctx, types.NamespacedName{Namespace: "default", Name: present}, mw)
		}, 10*time.Second, 50*time.Millisecond).Should(Succeed(), "the Middleware informer must see the create")

		log.reset()
		Expect(deleteOwned(ctx, cached, owner, traefikHTTPMiddlewareGVK, absent)).To(Succeed())
		Expect(upsertOwned(ctx, cached, mgr.GetScheme(), owner, traefikHTTPMiddlewareGVK, present, spec)).To(Succeed())
		middlewares := "/apis/traefik.io/v1alpha1/namespaces/default/middlewares/"
		Expect(log.matching("GET "+middlewares)).To(BeEmpty(), "a cached Middleware read must not reach the API server")
		Expect(log.matching("PUT "+middlewares)).To(BeEmpty(), "a present Middleware with its spec needs no write")
		Expect(log.matching("DELETE "+middlewares)).To(BeEmpty(), "an absent Middleware needs no delete")

		By("reconciling a backup-enabled Database in a workspace namespace")
		workspace := "manager-client-" + suffix
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: workspace}})).To(Succeed())
		source := &unstructured.Unstructured{}
		source.SetGroupVersionKind(barmanCloudObjectStoreGVK)
		source.SetNamespace("default")
		source.SetName(tenantBackupObjectStoreName)
		Expect(unstructured.SetNestedMap(source.Object, map[string]any{
			"configuration": map[string]any{"destinationPath": "s3://bex-test/postgres"},
		}, "spec")).To(Succeed())
		Expect(admin.Create(ctx, source)).To(Succeed())
		DeferCleanup(func() { _ = admin.Delete(context.Background(), source) })
		credential := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: backupSecret, Namespace: "default"},
			Data:       map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("k"), "AWS_SECRET_ACCESS_KEY": []byte("s")},
		}
		Expect(admin.Create(ctx, credential)).To(Succeed())
		DeferCleanup(func() { _ = admin.Delete(context.Background(), credential) })
		db := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{
				Name: "manager-client-db", Namespace: workspace,
				Labels: map[string]string{labelWorkspace: workspace},
			},
			Spec: appv1alpha1.DatabaseSpec{Name: "manager-client-db", Plan: "basic-256mb"},
		}
		Expect(admin.Create(ctx, db)).To(Succeed())
		DeferCleanup(func() {
			current := &appv1alpha1.Database{}
			if admin.Get(context.Background(), client.ObjectKeyFromObject(db), current) == nil {
				current.Finalizers = nil
				_ = admin.Update(context.Background(), current)
				_ = admin.Delete(context.Background(), current)
			}
		})

		Eventually(func(g Gomega) {
			store := &unstructured.Unstructured{}
			store.SetGroupVersionKind(barmanCloudObjectStoreGVK)
			g.Expect(admin.Get(ctx, types.NamespacedName{Namespace: workspace, Name: tenantBackupObjectStoreName}, store)).
				To(Succeed(), "the ObjectStore is projected into the workspace")
			cluster := &unstructured.Unstructured{}
			cluster.SetGroupVersionKind(cnpgClusterGVK)
			g.Expect(admin.Get(ctx, client.ObjectKeyFromObject(db), cluster)).
				To(Succeed(), "the reconcile goes on past the backup store to the Cluster")
			current := &appv1alpha1.Database{}
			g.Expect(admin.Get(ctx, client.ObjectKeyFromObject(db), current)).To(Succeed())
			g.Expect(current.Status.Phase).NotTo(Equal(appv1alpha1.DBPhaseFailed))
		}, 20*time.Second, 100*time.Millisecond).Should(Succeed())

		objectStores := "/apis/barmancloud.cnpg.io/v1/"
		Expect(log.matching("GET "+objectStores+"namespaces/default/objectstores/"+tenantBackupObjectStoreName)).
			NotTo(BeEmpty(), "the source ObjectStore is read from the API server")
		Expect(log.matching("GET "+objectStores+"objectstores?")).
			To(BeEmpty(), "nothing may list or watch ObjectStores cluster-wide")
	})
})
