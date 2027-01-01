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
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The deployed bex-api-app-namespaces policy, met by bex-api's identity under
// its deployed ClusterRole: a resource is created in its workspace's namespace,
// and the bootstrap namespace takes no new one. The dry-run half is what
// core.DryRunCreate (lego/backend) needs to preview a workspace's first
// resource.
var _ = Describe("bex-api App admission", func() {
	It("stores a new resource only in its workspace's namespace, and dry-runs one in the bootstrap namespace", func() {
		const (
			identity  = "system:serviceaccount:bex-system:bex-api"
			workspace = "tea-00000000000000000000"
			another   = "tea-11111111111111111111"
			bootstrap = "default"
			platform  = "bex-system"
			rule      = "bex-api may create an App, AppJob, Database or KeyValue only in its own tea-<id> workspace namespace, " +
				"or unlabeled as a dry run in the bootstrap namespace; what the bootstrap namespace already holds it may update or delete, " +
				"an App or AppJob only unlabeled"
		)
		env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir(), ErrorIfCRDPathMissing: true,
			CRDDirectoryPaths: []string{filepath.Join("..", "..", "config", "crd", "bases")}}
		DeferCleanup(env.Stop)
		config, err := env.Start()
		Expect(err).NotTo(HaveOccurred())
		config.QPS, config.Burst = 100, 200
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		for _, name := range []string{workspace, another, platform} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}})).To(Succeed())
		}
		for _, object := range yamlObjects("../../../../deploy/gitops/base/bex-api-app-admission.yaml") {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
		// bex-api's own rights, so that a refusal is the policy's and not RBAC's.
		for _, object := range yamlObjects("../../config/api/rbac.yaml") {
			if object.GetKind() == "ClusterRole" {
				Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
				Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: object.GetName()},
					RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: object.GetName()},
					Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: identity}}})).To(Succeed())
			}
		}
		apiConfig := rest.CopyConfig(config)
		apiConfig.Impersonate.UserName = identity
		api, err := client.New(apiConfig, client.Options{Scheme: admin.Scheme()})
		Expect(err).NotTo(HaveOccurred())

		// meta names an object in a namespace with a workspace label; "" is none.
		meta := func(namespace, label string) metav1.ObjectMeta {
			m := metav1.ObjectMeta{Name: "web", Namespace: namespace}
			if label != "" {
				m.Labels = map[string]string{labelWorkspace: label}
			}
			return m
		}
		kinds := []struct {
			name string
			// twin: the bootstrap namespace may hold a labeled one (ADR043 D8).
			twin bool
			// fixed: bex-api never updates one (its ClusterRole has no such verb).
			fixed bool
			make  func(namespace, label string) client.Object
		}{
			{name: "App", make: func(namespace, label string) client.Object {
				return &appv1alpha1.App{ObjectMeta: meta(namespace, label), Spec: appv1alpha1.AppSpec{Image: "nginx:1", Port: 3000, Replicas: 1}}
			}},
			{name: "AppJob", fixed: true, make: func(namespace, label string) client.Object {
				return &appv1alpha1.AppJob{ObjectMeta: meta(namespace, label), Spec: appv1alpha1.AppJobSpec{
					AppName: "web", Kind: appv1alpha1.AppJobKindCommand, Command: "true", Tier: "starter", Release: appv1alpha1.AppJobRelease{Generation: 1}}}
			}},
			{name: "Database", twin: true, make: func(namespace, label string) client.Object {
				return &appv1alpha1.Database{ObjectMeta: meta(namespace, label), Spec: appv1alpha1.DatabaseSpec{Name: "web", Plan: "basic-1gb"}}
			}},
			{name: "KeyValue", twin: true, make: func(namespace, label string) client.Object {
				return &appv1alpha1.KeyValue{ObjectMeta: meta(namespace, label), Spec: appv1alpha1.KeyValueSpec{Name: "web", Plan: "starter"}}
			}},
		}
		Eventually(func() string { return operatorRefusal(api.Create(ctx, kinds[0].make(platform, ""), client.DryRunAll)) },
			20*time.Second, 100*time.Millisecond).Should(Equal(rule), "the binding must become active")

		var wrong []string
		verdict := func(name string, err error, want string) {
			if got := operatorRefusal(err); got != want {
				wrong = append(wrong, fmt.Sprintf("%s: %s", name, cmp.Or(got, "admitted")))
			}
		}
		for _, kind := range kinds {
			update := func(where string, stored client.Object, want string) {
				if kind.fixed {
					return
				}
				changed := stored.DeepCopyObject().(client.Object)
				changed.SetAnnotations(map[string]string{"admission-test": "update"})
				verdict(kind.name+" updated "+where, api.Update(ctx, changed, client.DryRunAll), want)
			}

			// In its own namespace: everything.
			own := kind.make(workspace, workspace)
			verdict(kind.name+" dry-run in its namespace", api.Create(ctx, kind.make(workspace, workspace), client.DryRunAll), "")
			verdict(kind.name+" created in its namespace", api.Create(ctx, own), "")
			update("in its namespace", own, "")
			verdict(kind.name+" deleted in its namespace", api.Delete(ctx, own), "")

			// In the bootstrap namespace: no new object, only an unlabeled dry
			// run. What is already there stays bex-api's to change and remove,
			// an App or AppJob only without a label.
			for label, name := range map[string]string{"": "unlabeled", workspace: "labeled"} {
				where, dryRun, held := name+" in the bootstrap namespace", "", ""
				if label != "" {
					dryRun = rule
					if !kind.twin {
						held = rule
					}
				}
				verdict(kind.name+" dry-run "+where, api.Create(ctx, kind.make(bootstrap, label), client.DryRunAll), dryRun)
				verdict(kind.name+" created "+where, api.Create(ctx, kind.make(bootstrap, label)), rule)
				stored := kind.make(bootstrap, label)
				Expect(client.IgnoreAlreadyExists(admin.Create(ctx, stored))).To(Succeed())
				update(where, stored, held)
				verdict(kind.name+" deleted "+where, api.Delete(ctx, stored), held)
				Expect(client.IgnoreNotFound(admin.Delete(ctx, stored))).To(Succeed())
			}
			// A server-side apply of a new object is a create too.
			if !kind.fixed {
				fields, err := runtime.DefaultUnstructuredConverter.ToUnstructured(kind.make(bootstrap, ""))
				Expect(err).NotTo(HaveOccurred())
				applied := &unstructured.Unstructured{Object: fields}
				applied.SetGroupVersionKind(appv1alpha1.SchemeGroupVersion.WithKind(kind.name))
				verdict(kind.name+" applied in the bootstrap namespace",
					api.Apply(ctx, client.ApplyConfigurationFromUnstructured(applied), client.FieldOwner("admission-test")), rule)
			}

			// In any other namespace: nothing, whatever the label.
			for place, object := range map[string]client.Object{
				"in another workspace's namespace":           kind.make(another, workspace),
				"unlabeled in another workspace's namespace": kind.make(another, ""),
				"in a platform namespace":                    kind.make(platform, workspace),
				"labeled with the platform namespace's name": kind.make(platform, platform),
				"unlabeled in a platform namespace":          kind.make(platform, ""),
			} {
				verdict(kind.name+" created "+place, api.Create(ctx, object.DeepCopyObject().(client.Object)), rule)
				verdict(kind.name+" dry-run "+place, api.Create(ctx, object.DeepCopyObject().(client.Object), client.DryRunAll), rule)
				Expect(client.IgnoreAlreadyExists(admin.Create(ctx, object))).To(Succeed())
				update(place, object, rule)
				verdict(kind.name+" deleted "+place, api.Delete(ctx, object), rule)
				Expect(client.IgnoreNotFound(admin.Delete(ctx, object))).To(Succeed())
			}
		}
		slices.Sort(wrong)
		Expect(wrong).To(BeEmpty(), "each verdict that differs from the policy's")
	})
})
