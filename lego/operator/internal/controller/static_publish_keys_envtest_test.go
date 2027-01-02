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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A workspace has a publishing key of its own from its first static site until
// its last one is gone, one being deleted included: its purge holds the key.
var _ = Describe("Workspace publishing keys", func() {
	It("come with a workspace's first static site and go after its last", func() {
		const workspace, builds = "tea-0000000000000000sk01", "static-keys-builds"
		ctx := context.Background()
		for _, name := range []string{workspace, builds, "bex-system"} {
			Expect(client.IgnoreAlreadyExists(k8sClient.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}))).To(Succeed())
		}
		minter := cacheKeyMinterSecret()
		minter.Name = staticPublishKeySpec.minter
		Expect(k8sClient.Create(ctx, minter)).To(Succeed())
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, minter) })

		app := func(name string, kind string) *appv1alpha1.App {
			a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: workspace, Labels: map[string]string{labelWorkspace: workspace}},
				Spec: appv1alpha1.AppSpec{Type: kind, Repo: "https://github.com/bex-co/site", PublishPath: "dist"}}
			Expect(k8sClient.Create(ctx, a)).To(Succeed())
			return a
		}
		now := time.Now()
		iam := newCacheKeyIAM(nil)
		iam.now = now
		keys := &StaticPublishCredentials{Apps: k8sClient, Client: k8sClient, Namespace: builds, iamHTTP: iam}
		pass := func() {
			GinkgoHelper()
			Expect(keys.reconcile(ctx, now, true, nil)).To(Succeed())
		}
		secret := func() (*corev1.Secret, error) {
			s := &corev1.Secret{}
			return s, k8sClient.Get(ctx, client.ObjectKey{Namespace: builds, Name: publish.WorkspaceSecretName(workspace)}, s)
		}
		const user = "st-" + workspace

		service := app("api", appv1alpha1.TypeWebService)
		DeferCleanup(func() { _ = k8sClient.Delete(ctx, service) })
		pass()
		Expect(iam.users).NotTo(HaveKey(user), "a workspace with no static site needs no key")

		site := app("site", appv1alpha1.TypeStaticSite)
		pass()
		key, err := secret()
		Expect(err).NotTo(HaveOccurred())
		Expect(holdsS3Key(key)).To(BeTrue())
		Expect(key.Labels).To(HaveKeyWithValue(execution.LabelProtectedFromTenantMount, execution.ProtectedFromTenantMount))
		Expect(iam.users).To(HaveKey(user))
		Expect(iam.users[user].policy).To(BeTrue())

		By("deleting the site, whose finalizer still has files to purge")
		controllerutil.AddFinalizer(site, finalizer)
		Expect(k8sClient.Update(ctx, site)).To(Succeed())
		Expect(k8sClient.Delete(ctx, site)).To(Succeed())
		pass()
		_, err = secret()
		Expect(err).NotTo(HaveOccurred(), "the purge holds the key")
		Expect(iam.users).To(HaveKey(user))

		By("letting the last site go")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(site), site)).To(Succeed())
		controllerutil.RemoveFinalizer(site, finalizer)
		Expect(k8sClient.Update(ctx, site)).To(Succeed())
		Eventually(func() bool {
			return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(site), &appv1alpha1.App{}))
		}).Should(BeTrue())
		pass()
		_, err = secret()
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
		Expect(iam.users).NotTo(HaveKey(user))
	})
})
