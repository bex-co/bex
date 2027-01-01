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
	"bytes"
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

var _ = Describe("Application container policy admission", func() {
	It("admits real workload projections and confines image compatibility on create, update, and delete", func() {
		// Use the complete deployed policy, including its namespace/identity match
		// conditions. A separate API server keeps its default-namespace binding
		// out of sibling specs and avoids admission-cache cleanup races.
		admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(admissionEnv.Stop)
		config, err := admissionEnv.Start()
		Expect(err).NotTo(HaveOccurred())
		config.QPS = -1 // thousands of dry runs against its own API server
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		data, err := os.ReadFile("../../../../deploy/gitops/base/operator-workload-admission.yaml")
		Expect(err).NotTo(HaveOccurred())
		decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
		for {
			object := &unstructured.Unstructured{}
			if err := decoder.Decode(object); err == io.EOF {
				break
			} else {
				Expect(err).NotTo(HaveOccurred())
			}
			Expect(admin.Create(ctx, object)).To(Succeed())
		}

		const operatorName = "system:serviceaccount:bex-system:bex-controller-manager"
		// The operator's day-to-day credential has its own policy
		// (bex-operator-daytoday-workloads) with the same privilege rules.
		const dayToDayName = "system:serviceaccount:kube-system:bex-operator"
		// bex-build-job-shape binds every author of Jobs in bex-build, so an
		// identity the operator policies do not match reaches it alone.
		const shapeAuthorName = "system:serviceaccount:bex-build:shape-author"
		role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "workload-admission-test"}, Rules: []rbacv1.PolicyRule{
			{APIGroups: []string{""}, Resources: []string{"pods"}, Verbs: []string{"list"}},
			{APIGroups: []string{"apps"}, Resources: []string{"deployments", "statefulsets"}, Verbs: []string{"get", "create", "update", "delete"}},
			{APIGroups: []string{"batch"}, Resources: []string{"jobs", "cronjobs"}, Verbs: []string{"get", "list", "create", "update", "patch", "delete"}},
			{APIGroups: []string{"batch"}, Resources: []string{"cronjobs/status"}, Verbs: []string{"update", "patch"}},
		}}
		Expect(admin.Create(ctx, role)).To(Succeed())
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{
			ObjectMeta: metav1.ObjectMeta{Name: role.Name},
			RoleRef:    rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: role.Name},
			Subjects: []rbacv1.Subject{
				{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: operatorName},
				{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: dayToDayName},
				{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: shapeAuthorName},
			},
		})).To(Succeed())
		asUser := func(name string) client.Client {
			conf := rest.CopyConfig(config)
			conf.Impersonate.UserName = name
			cl, err := client.New(conf, client.Options{Scheme: admin.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			return cl
		}
		operator := asUser(operatorName)
		// The policy intentionally matches only the operator; an unrelated
		// identity must be refused by RBAC, not a fictitious admission rule.
		untrusted := asUser("system:serviceaccount:bex-system:untrusted")
		const workspace = "tea-00000000000000000000"
		for _, name := range []string{workspace, "workload-outside"} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{
				"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
				"app.bex.co/regime": "hosting", "app.bex.co/workspace": workspace,
			}}})).To(Succeed())
		}

		expectDenied := func(err error, scenario string) {
			Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%s: %v", scenario, err)
			Expect(err.Error()).To(ContainSubstring("bex-operator-workloads"), scenario)
		}
		for _, namespace := range []string{"default", workspace} {
			probe := project(projectionApp(func(a *appv1alpha1.App) { a.Namespace = namespace }), webParams())
			probe.Spec.Template.Spec.AutomountServiceAccountToken = new(true)
			Eventually(func() bool {
				err := operator.Create(ctx, probe.DeepCopy(), client.DryRunAll)
				return apierrors.IsForbidden(err) && strings.Contains(err.Error(), "bex-operator-workloads")
			}, 20*time.Second, 100*time.Millisecond).Should(BeTrue(), "workload binding must become active")

			workloads := slices.Concat(
				admissionApplicationWorkloads(namespace, appv1alpha1.ContainerPolicyImageV1),
				admissionApplicationWorkloads(namespace, appv1alpha1.ContainerPolicyRenderV1),
				admissionApplicationWorkloads(namespace, appv1alpha1.ContainerPolicyStrictV1),
				admissionApplicationWorkloads(namespace, ""),
				admissionEdgeCacheWorkloads(namespace),
				admissionPlatformWorkloads(namespace),
			)
			for _, projected := range workloads {
				workload := admissionFreshWorkload(projected)
				scenario := fmt.Sprintf("%T %s/%s", workload, namespace, workload.GetName())
				By("admitting " + scenario)
				Expect(operator.Create(ctx, workload)).To(Succeed(), scenario)
				workload.SetAnnotations(map[string]string{"admission-test": "valid-update"})
				Expect(operator.Update(ctx, workload)).To(Succeed(), scenario)

				for _, mutation := range slices.Concat([]admissionMutation{
					{"extra-capability", func(p *corev1.PodTemplateSpec) {
						p.Spec.Containers[0].SecurityContext.Capabilities.Add = append(p.Spec.Containers[0].SecurityContext.Capabilities.Add, "SYS_ADMIN")
					}},
					{"privilege-escalation", func(p *corev1.PodTemplateSpec) {
						p.Spec.Containers[0].SecurityContext.AllowPrivilegeEscalation = new(true)
					}},
					{"privileged", func(p *corev1.PodTemplateSpec) {
						p.Spec.Containers[0].SecurityContext.Privileged = new(true)
						p.Spec.Containers[0].SecurityContext.AllowPrivilegeEscalation = new(true)
					}},
					{"host-network", func(p *corev1.PodTemplateSpec) { p.Spec.HostNetwork = true; p.Spec.HostUsers = new(true) }},
					{"host-pid", func(p *corev1.PodTemplateSpec) { p.Spec.HostPID = true; p.Spec.HostUsers = new(true) }},
					{"host-ipc", func(p *corev1.PodTemplateSpec) { p.Spec.HostIPC = true; p.Spec.HostUsers = new(true) }},
					{"host-path", func(p *corev1.PodTemplateSpec) {
						p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "host", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}}})
					}},
					{"token-automount", func(p *corev1.PodTemplateSpec) { p.Spec.AutomountServiceAccountToken = new(true) }},
					{"privileged-service-account", func(p *corev1.PodTemplateSpec) { p.Spec.ServiceAccountName = "bex-controller-manager" }},
					{"init-capability", func(p *corev1.PodTemplateSpec) {
						init := corev1.Container{Name: "injected-init", Image: "busybox:latest", SecurityContext: execution.RestrictedContainerSecurityContext()}
						init.SecurityContext.Capabilities.Add = []corev1.Capability{"CHOWN"}
						p.Spec.InitContainers = append(p.Spec.InitContainers, init)
					}},
				}, admissionPrivilegePaths(), admissionUnrestrictedContainers()) {
					bad := workload.DeepCopyObject().(client.Object)
					mutation.change(admissionPodTemplate(bad))
					label := scenario + "/" + mutation.name
					expectDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), label+" create")
					if _, job := bad.(*batchv1.Job); job {
						// Job templates are immutable: the API refuses the update
						// before validating admission can inspect the new body.
						Expect(apierrors.IsInvalid(operator.Update(ctx, bad, client.DryRunAll))).To(BeTrue(), label+" immutable Job update")
					} else {
						expectDenied(operator.Update(ctx, bad, client.DryRunAll), label+" update")
					}
				}

				// The datastore PriorityClass exempts a Pod from the workspace
				// compute quota (w2/m247, w2/057): only workloads controlled by a
				// KeyValue or Database, and the datastores' unowned delete-time
				// purge Jobs, may carry it, and none of these workloads may name any
				// other class: bex-background is a static site's image pass's alone.
				datastoreOwned := slices.ContainsFunc(workload.GetOwnerReferences(), func(o metav1.OwnerReference) bool {
					return o.APIVersion == appv1alpha1.SchemeGroupVersion.String() && (o.Kind == "KeyValue" || o.Kind == "Database") && o.Controller != nil && *o.Controller
				})
				purgeLabel := admissionDatastorePurgeLabel(workload)
				priorities := []struct{ name, class string }{{"foreign-priority", "system-cluster-critical"}, {"background-priority", publish.BackgroundPriorityClass}}
				switch {
				case datastoreOwned:
					Expect(admissionPodTemplate(workload).Spec.PriorityClassName).To(Equal(appv1alpha1.DatastorePriorityClassName), scenario)
					unowned := workload.DeepCopyObject().(client.Object)
					unowned.SetOwnerReferences(nil)
					expectDenied(operator.Create(ctx, admissionFreshWorkload(unowned), client.DryRunAll), scenario+" unowned datastore priority create")
					serviceOwned := workload.DeepCopyObject().(client.Object)
					serviceOwned.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: "svc", UID: "svc-uid", Controller: new(true)}})
					expectDenied(operator.Create(ctx, admissionFreshWorkload(serviceOwned), client.DryRunAll), scenario+" service-owned datastore priority create")
				case purgeLabel != "":
					Expect(admissionPodTemplate(workload).Spec.PriorityClassName).To(Equal(appv1alpha1.DatastorePriorityClassName), scenario)
					unlabelled := admissionFreshWorkload(workload)
					labels := maps.Clone(unlabelled.GetLabels())
					delete(labels, purgeLabel)
					unlabelled.SetLabels(labels)
					expectDenied(operator.Create(ctx, unlabelled, client.DryRunAll), scenario+" purge without its datastore UID label")
					renamed := admissionFreshWorkload(workload)
					renamed.SetName("cleanup-" + workload.GetName())
					expectDenied(operator.Create(ctx, renamed, client.DryRunAll), scenario+" renamed purge Job")
				default:
					priorities = append(priorities, struct{ name, class string }{"datastore-priority", appv1alpha1.DatastorePriorityClassName})
				}
				for _, priority := range priorities {
					bad := workload.DeepCopyObject().(client.Object)
					admissionPodTemplate(bad).Spec.PriorityClassName = priority.class
					label := scenario + "/" + priority.name
					expectDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), label+" create")
					if _, job := bad.(*batchv1.Job); job {
						Expect(apierrors.IsInvalid(operator.Update(ctx, bad, client.DryRunAll))).To(BeTrue(), label+" immutable Job update")
					} else {
						expectDenied(operator.Update(ctx, bad, client.DryRunAll), label+" update")
					}
				}

				if widened := admissionPodTemplate(workload).Labels["app.bex.co/container-policy"]; widened != "" {
					// A capability outside this policy's set (for image-v1, one
					// render-v1 adds): each set is exact, not the union of every
					// widened policy.
					foreign := corev1.Capability("FOWNER")
					if widened == appv1alpha1.ContainerPolicyRenderV1 {
						foreign = "NET_BIND_SERVICE"
					}
					for _, mutation := range []struct {
						name         string
						metadataOnly bool
						change       func(client.Object, *corev1.PodTemplateSpec)
					}{
						{"missing-marker", false, func(_ client.Object, p *corev1.PodTemplateSpec) { delete(p.Labels, "app.bex.co/container-policy") }},
						{"capability-outside-its-policy", false, func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[0].SecurityContext.Capabilities.Add = append(p.Spec.Containers[0].SecurityContext.Capabilities.Add, foreign)
						}},
						{"forged-marker", false, func(_ client.Object, p *corev1.PodTemplateSpec) { p.Labels["app.bex.co/container-policy"] = "image-v2" }},
						// An init container never inherits the Localhost exception, and a
						// pod-level Localhost profile is never the effective one admitted.
						{"init-localhost-profile", false, func(_ client.Object, p *corev1.PodTemplateSpec) {
							profile := "profiles/bex-render-v1.json"
							init := corev1.Container{Name: "injected-init", Image: "busybox:latest", SecurityContext: execution.RestrictedContainerSecurityContext()}
							init.SecurityContext.Capabilities.Drop = []corev1.Capability{"ALL"}
							init.SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeLocalhost, LocalhostProfile: &profile}
							p.Spec.InitContainers = append(p.Spec.InitContainers, init)
						}},
						{"pod-level-localhost-profile", false, func(_ client.Object, p *corev1.PodTemplateSpec) {
							profile := "profiles/bex-render-v1.json"
							p.Spec.SecurityContext = &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeLocalhost, LocalhostProfile: &profile}}
							p.Spec.Containers[0].SecurityContext.SeccompProfile = nil
						}},
						// Only render-v1's own Localhost profile is admitted, and only for
						// render-v1 (w6/m150).
						{"foreign-localhost-profile", false, func(_ client.Object, p *corev1.PodTemplateSpec) {
							profile := "profiles/bex-render-v1.json"
							if widened == appv1alpha1.ContainerPolicyRenderV1 {
								profile = "profiles/other.json"
							}
							p.Spec.Containers[0].SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeLocalhost, LocalhostProfile: &profile}
						}},
						{"missing-app-uid", false, func(_ client.Object, p *corev1.PodTemplateSpec) { delete(p.Labels, "app.bex.co/app-uid") }},
						{"forged-app-uid", false, func(_ client.Object, p *corev1.PodTemplateSpec) { p.Labels["app.bex.co/app-uid"] = "foreign-uid" }},
						{"forged-owner-name", true, func(o client.Object, _ *corev1.PodTemplateSpec) { o.GetOwnerReferences()[0].Name = "foreign-app" }},
						{"forged-owner-uid", true, func(o client.Object, _ *corev1.PodTemplateSpec) { o.GetOwnerReferences()[0].UID = "foreign-uid" }},
						{"missing-owner", true, func(o client.Object, _ *corev1.PodTemplateSpec) { o.SetOwnerReferences(nil) }},
						{"non-app-owner", true, func(o client.Object, _ *corev1.PodTemplateSpec) { o.GetOwnerReferences()[0].Kind = "Database" }},
						{"wrong-owner-api", true, func(o client.Object, _ *corev1.PodTemplateSpec) {
							o.GetOwnerReferences()[0].APIVersion = "foreign.example/v1"
						}},
						{"non-controller-owner", true, func(o client.Object, _ *corev1.PodTemplateSpec) { o.GetOwnerReferences()[0].Controller = new(false) }},
						{"sidecar-capability", false, func(_ client.Object, p *corev1.PodTemplateSpec) {
							sidecar := p.Spec.Containers[0].DeepCopy()
							sidecar.Name = "injected-sidecar"
							sidecar.Ports = nil
							p.Spec.Containers = append(p.Spec.Containers, *sidecar)
						}},
					} {
						bad := workload.DeepCopyObject().(client.Object)
						mutation.change(bad, admissionPodTemplate(bad))
						label := scenario + "/" + mutation.name
						expectDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), label+" create")
						_, job := bad.(*batchv1.Job)
						if job && !mutation.metadataOnly {
							Expect(apierrors.IsInvalid(operator.Update(ctx, bad, client.DryRunAll))).To(BeTrue(), label+" immutable Job update")
						} else {
							expectDenied(operator.Update(ctx, bad, client.DryRunAll), label+" update")
						}
					}
					// A widened workload may run in a pod user namespace
					// (BEX_RENDER_V1_USER_NAMESPACES, w6/m151).
					userns := admissionFreshWorkload(workload)
					userns.SetName(workload.GetName() + "-userns")
					admissionPodTemplate(userns).Spec.HostUsers = new(false)
					Expect(operator.Create(ctx, userns, client.DryRunAll)).To(Succeed(), scenario+" pod user namespace")
					// RuntimeDefault inherited from the pod is valid; an explicit
					// container Unconfined override was refused above.
					inherited := admissionFreshWorkload(workload)
					inherited.SetName(workload.GetName() + "-pod-seccomp")
					pod := &admissionPodTemplate(inherited).Spec
					pod.SecurityContext = &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}}
					pod.Containers[0].SecurityContext.SeccompProfile = nil
					pod.InitContainers = []corev1.Container{{Name: "strict-init", Image: "busybox:latest", SecurityContext: execution.RestrictedContainerSecurityContext()}}
					Expect(operator.Create(ctx, inherited, client.DryRunAll)).To(Succeed(), scenario+" inherited seccomp")
				}
				// The edge-cache sidecar of a caching web service (w9/087) is bex's
				// own proxy, not the tenant image: under every policy it adds no
				// capability, never escalates and runs RuntimeDefault, and only the
				// exact [app, edge-cache] Deployment keeps a widened policy for its
				// app container.
				widened := admissionPodTemplate(workload).Labels["app.bex.co/container-policy"]
				_, deployment := workload.(*appsv1.Deployment)
				if containers := admissionPodTemplate(workload).Spec.Containers; len(containers) == 2 && containers[1].Name == edgeCacheContainerName {
					type sidecarMutation struct {
						name   string
						change func(client.Object, *corev1.PodTemplateSpec)
					}
					var mutations []sidecarMutation
					for _, capability := range slices.Concat(appv1alpha1.ContainerPolicyCapabilities(appv1alpha1.ContainerPolicyRenderV1), []string{"NET_BIND_SERVICE"}) {
						mutations = append(mutations, sidecarMutation{"sidecar-adds-" + capability, func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[1].SecurityContext.Capabilities.Add = []corev1.Capability{corev1.Capability(capability)}
						}})
					}
					profile := "profiles/bex-render-v1.json"
					mutations = append(mutations,
						sidecarMutation{"sidecar-localhost-profile", func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[1].SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeLocalhost, LocalhostProfile: &profile}
						}},
						// A sidecar with no profile of its own inherits the pod's, and
						// a pod-level Localhost profile is never its effective one.
						sidecarMutation{"sidecar-inherits-pod-localhost", func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.SecurityContext = &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeLocalhost, LocalhostProfile: &profile}}
							p.Spec.Containers[1].SecurityContext.SeccompProfile = nil
						}},
						sidecarMutation{"sidecar-unconfined", func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[1].SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined}
						}},
						sidecarMutation{"sidecar-privilege-escalation", func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[1].SecurityContext.AllowPrivilegeEscalation = new(true)
						}},
						sidecarMutation{"sidecar-missing-drop-all", func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[1].SecurityContext.Capabilities.Drop = nil
						}},
						sidecarMutation{"sidecar-missing-no-escalation", func(_ client.Object, p *corev1.PodTemplateSpec) {
							p.Spec.Containers[1].SecurityContext.AllowPrivilegeEscalation = nil
						}},
					)
					if widened != "" {
						mutations = append(mutations,
							// Any other second container, a third one, or the sidecar
							// first is not the projected pod: the app loses its policy.
							sidecarMutation{"renamed-sidecar", func(_ client.Object, p *corev1.PodTemplateSpec) { p.Spec.Containers[1].Name = "cache" }},
							sidecarMutation{"sidecar-first", func(_ client.Object, p *corev1.PodTemplateSpec) {
								p.Spec.Containers[0], p.Spec.Containers[1] = p.Spec.Containers[1], p.Spec.Containers[0]
							}},
							sidecarMutation{"third-container", func(_ client.Object, p *corev1.PodTemplateSpec) {
								extra := p.Spec.Containers[1].DeepCopy()
								extra.Name, extra.Ports, extra.ReadinessProbe = "extra", nil, nil
								p.Spec.Containers = append(p.Spec.Containers, *extra)
							}},
							// One process namespace would let the app's SETUID or
							// DAC_OVERRIDE reach the sidecar through /proc.
							sidecarMutation{"shared-process-namespace", func(_ client.Object, p *corev1.PodTemplateSpec) {
								p.Spec.ShareProcessNamespace = new(true)
							}},
							sidecarMutation{"forged-app-uid", func(_ client.Object, p *corev1.PodTemplateSpec) {
								p.Labels["app.bex.co/app-uid"] = "foreign-uid"
							}},
							sidecarMutation{"forged-owner-uid", func(o client.Object, _ *corev1.PodTemplateSpec) {
								o.GetOwnerReferences()[0].UID = "foreign-uid"
							}},
							sidecarMutation{"forged-owner-name", func(o client.Object, _ *corev1.PodTemplateSpec) {
								o.GetOwnerReferences()[0].Name = "foreign-app"
							}},
						)
					}
					for _, mutation := range mutations {
						bad := workload.DeepCopyObject().(client.Object)
						mutation.change(bad, admissionPodTemplate(bad))
						label := scenario + "/" + mutation.name
						expectDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), label+" create")
						expectDenied(operator.Update(ctx, bad, client.DryRunAll), label+" update")
					}
				} else if widened != "" && !deployment {
					// Only a Deployment may carry the sidecar: a widened CronJob,
					// manual run or pre-deploy Job with a second container is not
					// the tenant image alone, so its app loses the policy.
					bad := workload.DeepCopyObject().(client.Object)
					pod := admissionPodTemplate(bad)
					pod.Spec.Containers = append(pod.Spec.Containers, storedEdgeCacheSidecar(appv1alpha1.CacheProfileStatic, 8080))
					label := scenario + "/edge-cache-sidecar"
					expectDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), label+" create")
					if _, job := bad.(*batchv1.Job); job {
						Expect(apierrors.IsInvalid(operator.Update(ctx, bad, client.DryRunAll))).To(BeTrue(), label+" immutable Job update")
					} else {
						expectDenied(operator.Update(ctx, bad, client.DryRunAll), label+" update")
					}
				}
				if _, stateful := workload.(*appsv1.StatefulSet); stateful {
					// Even a forged, internally consistent App profile cannot
					// widen the StatefulSet (datastore) resource family, under
					// either widened policy.
					for _, policy := range []string{appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1} {
						forged := workload.DeepCopyObject().(client.Object)
						pod := admissionPodTemplate(forged)
						pod.Labels["app.bex.co/container-policy"] = policy
						pod.Labels["app.bex.co/app"] = "forged-app"
						pod.Labels["app.bex.co/app-uid"] = "forged-uid"
						forged.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: "forged-app", UID: "forged-uid", Controller: new(true)}})
						pod.Spec.Containers = pod.Spec.Containers[:1]
						pod.Spec.Containers[0].Name = "app"
						pod.Spec.Containers[0].SecurityContext = appSecCtx(appv1alpha1.AppSpec{ContainerPolicy: policy})
						expectDenied(operator.Create(ctx, admissionFreshWorkload(forged), client.DryRunAll), scenario+" forged StatefulSet "+policy+" profile")
						expectDenied(operator.Update(ctx, forged, client.DryRunAll), scenario+" forged StatefulSet "+policy+" profile update")
					}
				}

				outside := admissionFreshWorkload(workload)
				outside.SetNamespace("workload-outside")
				expectDenied(operator.Create(ctx, outside, client.DryRunAll), scenario+" wrong namespace")
				Expect(admin.Create(ctx, outside)).To(Succeed())
				expectDenied(operator.Update(ctx, outside, client.DryRunAll), scenario+" wrong namespace update")
				expectDenied(operator.Delete(ctx, outside, client.DryRunAll), scenario+" wrong namespace delete")
				Expect(admin.Delete(ctx, outside, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
				for _, forbidden := range []error{
					untrusted.Create(ctx, admissionFreshWorkload(workload), client.DryRunAll),
					untrusted.Update(ctx, workload.DeepCopyObject().(client.Object), client.DryRunAll),
					untrusted.Delete(ctx, workload.DeepCopyObject().(client.Object), client.DryRunAll),
				} {
					Expect(apierrors.IsForbidden(forbidden)).To(BeTrue(), scenario)
					Expect(forbidden.Error()).To(ContainSubstring("untrusted"))
					Expect(forbidden.Error()).NotTo(ContainSubstring("bex-operator-workloads"))
				}
				Expect(operator.Delete(ctx, workload, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed(), scenario+" cleanup")
			}
		}

		By("confining a CronJob's status writes to tenant namespaces (w4/592)")
		for _, namespace := range []string{workspace, "workload-outside"} {
			cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "status-probe", Namespace: namespace}, Spec: batchv1.CronJobSpec{
				Schedule: "* * * * *",
				JobTemplate: batchv1.JobTemplateSpec{Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
					RestartPolicy: corev1.RestartPolicyNever, Containers: []corev1.Container{{Name: "probe", Image: "busybox:latest"}},
				}}}},
			}}
			Expect(admin.Create(ctx, cron)).To(Succeed())
			resumed := metav1.Now()
			cron.Status.LastScheduleTime = &resumed
			err := operator.Status().Update(ctx, cron)
			if namespace == workspace {
				Expect(err).NotTo(HaveOccurred(), "a tenant CronJob's status")
			} else {
				Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%v", err)
				Expect(err.Error()).To(ContainSubstring("bex-operator-object-namespaces"))
			}
			Expect(admin.Delete(ctx, cron)).To(Succeed())
		}

		By("confining the dedicated serving-pool and build-only tolerations to their own workloads (w2/m250)")
		// The pool rule itself must be what refuses each case, not some other
		// shape rule the mutation happens to trip.
		expectPoolDenied := func(err error, scenario string) {
			expectDenied(err, scenario)
			Expect(err.Error()).To(ContainSubstring("may tolerate a dedicated serving pool"), scenario)
		}
		for _, tier := range []string{"pro-plus", "pro-ultra"} {
			for _, workload := range admissionTierWorkloads(workspace, "", tier) {
				scenario := fmt.Sprintf("%s %T %s", tier, workload, workload.GetName())
				Expect(admissionPodTemplate(workload).Spec.Tolerations).To(HaveLen(1), scenario)
				Expect(operator.Create(ctx, admissionFreshWorkload(workload), client.DryRunAll)).To(Succeed(), scenario)
				for _, mutation := range []struct {
					name   string
					change func(client.Object, *corev1.PodTemplateSpec)
				}{
					{"unowned", func(o client.Object, _ *corev1.PodTemplateSpec) { o.SetOwnerReferences(nil) }},
					{"non-app-owner", func(o client.Object, _ *corev1.PodTemplateSpec) { o.GetOwnerReferences()[0].Kind = "KeyValue" }},
					{"forged-app-uid", func(_ client.Object, p *corev1.PodTemplateSpec) { p.Labels["app.bex.co/app-uid"] = "foreign-uid" }},
					{"uncataloged-pool", func(_ client.Object, p *corev1.PodTemplateSpec) { p.Spec.Tolerations[0].Value = "xxxl" }},
					{"any-pool", func(_ client.Object, p *corev1.PodTemplateSpec) {
						p.Spec.Tolerations[0].Operator, p.Spec.Tolerations[0].Value = corev1.TolerationOpExists, ""
					}},
					{"build-only", func(_ client.Object, p *corev1.PodTemplateSpec) {
						p.Spec.Tolerations = append(p.Spec.Tolerations, corev1.Toleration{
							Key: execution.BuildPoolTaintKey, Operator: corev1.TolerationOpEqual, Value: execution.BuildPoolTaintValue, Effect: corev1.TaintEffectNoSchedule,
						})
					}},
				} {
					bad := workload.DeepCopyObject().(client.Object)
					mutation.change(bad, admissionPodTemplate(bad))
					expectPoolDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), scenario+"/"+mutation.name)
				}
			}
		}
		// No other platform workload — backup, export, purge, publish — may
		// carry either pool's toleration: each would pin a node the autoscaler
		// exists to release. The App-owned disk restore Job may follow its
		// App's volume onto the App's serving pool, and a KeyValue's Valkey
		// StatefulSet may run on the pool a large tier names (w5/m266); neither
		// ever reaches a build node.
		keyValueStatefulSets := 0
		for _, workload := range admissionPlatformWorkloads(workspace) {
			_, statefulSet := workload.(*appsv1.StatefulSet)
			mayUseServingPool := slices.ContainsFunc(workload.GetOwnerReferences(), func(o metav1.OwnerReference) bool {
				return o.Controller != nil && *o.Controller && (o.Kind == "App" || (statefulSet && o.Kind == "KeyValue"))
			})
			if statefulSet && mayUseServingPool {
				keyValueStatefulSets++
			}
			for _, toleration := range []corev1.Toleration{
				{Key: execution.ServingPoolKey, Operator: corev1.TolerationOpEqual, Value: "xl", Effect: corev1.TaintEffectNoSchedule},
				{Key: execution.BuildPoolTaintKey, Operator: corev1.TolerationOpEqual, Value: execution.BuildPoolTaintValue, Effect: corev1.TaintEffectNoSchedule},
			} {
				bad := admissionFreshWorkload(workload)
				pod := admissionPodTemplate(bad)
				pod.Spec.Tolerations = append(pod.Spec.Tolerations, toleration)
				scenario := fmt.Sprintf("%T %s with %s", workload, workload.GetName(), toleration.Key)
				if mayUseServingPool && toleration.Key == execution.ServingPoolKey {
					Expect(operator.Create(ctx, bad, client.DryRunAll)).To(Succeed(), scenario)
					continue
				}
				expectPoolDenied(operator.Create(ctx, bad, client.DryRunAll), scenario)
			}
		}

		By("confining the overflow toleration to an App's own movable pods (ADR053 § Overflow onto cpx, w22/m1231)")
		expectOverflowDenied := func(err error, scenario string) {
			expectDenied(err, scenario)
			Expect(err.Error()).To(ContainSubstring("may tolerate the overflow pool"), scenario)
		}
		overflowed := 0
		for _, workload := range admissionApplicationWorkloads(workspace, "") {
			if !toleratesOverflow(admissionPodTemplate(workload).Spec) {
				continue
			}
			overflowed++
			scenario := fmt.Sprintf("%T %s", workload, workload.GetName())
			Expect(operator.Create(ctx, admissionFreshWorkload(workload), client.DryRunAll)).To(Succeed(), scenario)
			overflowAt := func(p *corev1.PodTemplateSpec) *corev1.Toleration {
				i := slices.IndexFunc(p.Spec.Tolerations, func(t corev1.Toleration) bool { return t.Key == execution.OverflowTaintKey })
				return &p.Spec.Tolerations[i]
			}
			for _, mutation := range []struct {
				name   string
				change func(client.Object, *corev1.PodTemplateSpec)
			}{
				{"every-effect", func(_ client.Object, p *corev1.PodTemplateSpec) { overflowAt(p).Effect = "" }},
				{"any-value", func(_ client.Object, p *corev1.PodTemplateSpec) {
					overflowAt(p).Operator, overflowAt(p).Value = corev1.TolerationOpExists, ""
				}},
				{"other-value", func(_ client.Object, p *corev1.PodTemplateSpec) { overflowAt(p).Value = "false" }},
				{"unowned", func(o client.Object, _ *corev1.PodTemplateSpec) { o.SetOwnerReferences(nil) }},
				{"forged-app-uid", func(_ client.Object, p *corev1.PodTemplateSpec) { p.Labels["app.bex.co/app-uid"] = "foreign-uid" }},
				{"persistent-volume-claim", func(_ client.Object, p *corev1.PodTemplateSpec) {
					p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "claimed", VolumeSource: corev1.VolumeSource{
						PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "claimed"}}})
				}},
				{"empty-dir", func(_ client.Object, p *corev1.PodTemplateSpec) {
					p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "scratch", VolumeSource: corev1.VolumeSource{
						EmptyDir: &corev1.EmptyDirVolumeSource{}}})
				}},
			} {
				bad := workload.DeepCopyObject().(client.Object)
				mutation.change(bad, admissionPodTemplate(bad))
				expectOverflowDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), scenario+"/"+mutation.name)
			}
		}
		// The three services' Deployments, the CronJob and its manual run,
		// the pre-deploy Job and the one-off job's Job.
		Expect(overflowed).To(Equal(7), "every App runtime workload of a free service takes the overflow toleration")
		// A datastore's or a static site's workload may not carry it, nor an
		// App's disk backup or restore beside its volume; the rule admits an
		// App's own pod with no local storage, whatever it runs (the disk
		// snapshot purge mounts nothing).
		deniedPlatform := 0
		for _, workload := range admissionPlatformWorkloads(workspace) {
			bad := admissionFreshWorkload(workload)
			pod := admissionPodTemplate(bad)
			pod.Spec.Tolerations = append(pod.Spec.Tolerations, overflowToleration)
			scenario := fmt.Sprintf("%T %s with the overflow toleration", workload, workload.GetName())
			appControlled := slices.ContainsFunc(workload.GetOwnerReferences(), func(o metav1.OwnerReference) bool {
				return o.Kind == "App" && o.Controller != nil && *o.Controller
			})
			localStorage := slices.ContainsFunc(pod.Spec.Volumes, func(v corev1.Volume) bool {
				return v.PersistentVolumeClaim != nil || v.EmptyDir != nil
			})
			if appControlled && !localStorage {
				Expect(operator.Create(ctx, bad, client.DryRunAll)).To(Succeed(), scenario)
				continue
			}
			deniedPlatform++
			expectOverflowDenied(operator.Create(ctx, bad, client.DryRunAll), scenario)
		}
		Expect(deniedPlatform).To(BeNumerically(">=", len(admissionPlatformWorkloads(workspace))-1),
			"every platform workload but the volume-free disk purge is refused the overflow toleration")

		By("confining the bex-disk-chown init container to App-owned disk Deployments (w6/m716)")
		for _, hostUsers := range []bool{false, true} {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "disk-nonroot", Namespace: workspace, UID: "disk-nonroot-uid"},
				Spec: appv1alpha1.AppSpec{
					Type:            appv1alpha1.TypeWebService,
					Tier:            "starter",
					Image:           "cgr.dev/chainguard/minio:latest",
					ContainerPolicy: appv1alpha1.ContainerPolicyRenderV1,
					Disk:            &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10},
				},
			}
			dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: workspace}}
			p := deploymentParams{
				image:          app.Spec.Image,
				port:           9000,
				replicas:       1,
				userNamespaces: !hostUsers,
				diskChownImage: "ghcr.io/bex-co/bex:test",
				diskOwner:      &diskOwnership{uid: 65532, gid: 65532},
			}
			applyDeploymentSpec(dep, app, p)
			Expect(controllerutil.SetControllerReference(app, dep, admin.Scheme())).To(Succeed())
			Expect(operator.Create(ctx, admissionFreshWorkload(dep), client.DryRunAll)).To(Succeed(), "valid bex-disk-chown hostUsers=%v", hostUsers)

			for _, mutation := range []struct {
				name   string
				change func(*appsv1.Deployment)
			}{
				{"wrong-init-name", func(d *appsv1.Deployment) {
					d.Spec.Template.Spec.InitContainers[0].Name = "other-init"
				}},
				{"extra-capability", func(d *appsv1.Deployment) {
					d.Spec.Template.Spec.InitContainers[0].SecurityContext.Capabilities.Add = []corev1.Capability{"CHOWN", "DAC_OVERRIDE"}
				}},
				{"writable-rootfs", func(d *appsv1.Deployment) {
					d.Spec.Template.Spec.InitContainers[0].SecurityContext.ReadOnlyRootFilesystem = new(false)
				}},
				{"no-disk-pvc-volume", func(d *appsv1.Deployment) {
					d.Spec.Template.Spec.Volumes = []corev1.Volume{{
						Name: diskVolumeName, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}},
					}}
				}},
				{"unowned-deployment", func(d *appsv1.Deployment) {
					d.OwnerReferences = nil
				}},
			} {
				bad := dep.DeepCopy()
				mutation.change(bad)
				expectDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), "disk-chown/"+mutation.name)
			}
		}
		Expect(keyValueStatefulSets).To(Equal(1), "the platform workloads include the Valkey StatefulSet")
		// The Valkey StatefulSet's allowance is as narrow as an App's: only its
		// own KeyValue, the exact toleration shape and a cataloged pool.
		for _, workload := range admissionPlatformWorkloads(workspace) {
			sts, ok := workload.(*appsv1.StatefulSet)
			if !ok {
				continue
			}
			placed := admissionFreshWorkload(sts)
			execution.PlaceOnServingPool(&admissionPodTemplate(placed).Spec, "xl")
			Expect(operator.Create(ctx, placed, client.DryRunAll)).To(Succeed(), "Valkey StatefulSet on the xl pool")
			for _, mutation := range []struct {
				name   string
				change func(client.Object, *corev1.PodTemplateSpec)
			}{
				{"foreign-keyvalue", func(o client.Object, _ *corev1.PodTemplateSpec) { o.GetOwnerReferences()[0].Name = "other-valkey" }},
				{"relabelled-pod", func(o client.Object, p *corev1.PodTemplateSpec) {
					p.Labels["app.bex.co/keyvalue"] = "other-valkey"
					o.(*appsv1.StatefulSet).Spec.Selector.MatchLabels["app.bex.co/keyvalue"] = "other-valkey"
				}},
				{"uncataloged-pool", func(_ client.Object, p *corev1.PodTemplateSpec) { p.Spec.Tolerations[0].Value = "xxxl" }},
				{"any-pool", func(_ client.Object, p *corev1.PodTemplateSpec) {
					p.Spec.Tolerations[0].Operator, p.Spec.Tolerations[0].Value = corev1.TolerationOpExists, ""
				}},
			} {
				bad := placed.DeepCopyObject().(client.Object)
				mutation.change(bad, admissionPodTemplate(bad))
				expectPoolDenied(operator.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll), "Valkey StatefulSet/"+mutation.name)
			}
		}
		// The build Job keeps its build-only toleration in bex-build, and still
		// may not reach a serving pool. The namespace carries production's labels
		// (deploy/gitops/base/build-boundary.yaml).
		const buildNamespace = "bex-build"
		untrustedBoundary := map[string]string{"app.bex.co/execution-boundary": "untrusted"}
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: buildNamespace, Labels: untrustedBoundary}})).To(Succeed())
		buildOpts := build.Options{Repo: "https://github.com/bex-co/hello", Ref: "main", Name: "hello", AppUID: "uid-hello",
			Registry: "zot.bex-registry.svc:5000", Revision: "gen-7", Namespace: buildNamespace}
		buildJob := build.BuildJob(buildOpts, buildOpts.ImageRef())
		Expect(buildJob.Spec.Template.Spec.Tolerations).To(ContainElement(HaveField("Key", execution.BuildPoolTaintKey)))
		Expect(operator.Create(ctx, admissionFreshWorkload(buildJob), client.DryRunAll)).To(Succeed(), "build Job with the build-only toleration")
		servingBuild := admissionFreshWorkload(buildJob)
		admissionPodTemplate(servingBuild).Spec.Tolerations = append(admissionPodTemplate(servingBuild).Spec.Tolerations,
			corev1.Toleration{Key: execution.ServingPoolKey, Operator: corev1.TolerationOpEqual, Value: "xxl", Effect: corev1.TaintEffectNoSchedule})
		expectPoolDenied(operator.Create(ctx, servingBuild, client.DryRunAll), "build Job with a serving-pool toleration")
		relabelled := admissionFreshWorkload(buildJob)
		admissionPodTemplate(relabelled).Labels[execution.LabelComponent] = "predeploy"
		expectPoolDenied(operator.Create(ctx, relabelled, client.DryRunAll), "non-build Job with the build-only toleration")
		// bex-build-job-shape judges the same Jobs there, whoever writes them.
		shapeAuthor := asUser(shapeAuthorName)
		expectShapeDenied := func(err error, scenario string) {
			Expect(apierrors.IsForbidden(err)).To(BeTrue(), "%s: %v", scenario, err)
			Expect(err.Error()).To(ContainSubstring("bex-build-job-shape"), scenario)
		}
		// Beside BuildKit, every step is restricted by a security context of its
		// own: the pod's RuntimeDefault seccomp excuses none of it.
		expectEveryStepRestricted := func(job *batchv1.Job, scenario string) {
			GinkgoHelper()
			steps := func(o client.Object) (steps []*corev1.Container) {
				pod := &admissionPodTemplate(o).Spec
				for _, containers := range [][]corev1.Container{pod.InitContainers, pod.Containers} {
					for i := range containers {
						if containers[i].Name != "buildkit" {
							steps = append(steps, &containers[i])
						}
					}
				}
				return steps
			}
			for i, step := range steps(job) {
				for _, loosened := range admissionLoosenedContainers() {
					bad := admissionFreshWorkload(job)
					loosened.change(steps(bad)[i])
					expectShapeDenied(shapeAuthor.Create(ctx, bad, client.DryRunAll), scenario+"/"+step.Name+"/"+loosened.name)
				}
			}
		}
		// Every volume BuildJob can write must pass the shape policy: the packed
		// secret files' projected volume once shipped without it, and every
		// build with a secret file was refused (w32/027).
		var filesJob *batchv1.Job
		for _, shape := range admissionBuildJobShapes(buildOpts) {
			job := admissionBuildJob(shape.opts)
			Expect(operator.Create(ctx, admissionFreshWorkload(job), client.DryRunAll)).To(Succeed(), "operator build Job "+shape.name)
			Expect(shapeAuthor.Create(ctx, admissionFreshWorkload(job), client.DryRunAll)).To(Succeed(), "build Job "+shape.name+" from another author")
			projects := slices.ContainsFunc(job.Spec.Template.Spec.Volumes, func(v corev1.Volume) bool { return v.Projected != nil })
			Expect(projects).To(Equal(len(shape.opts.NativeFilesSecrets) > 0), "build Job "+shape.name+" projects exactly its secret files")
			if projects && filesJob == nil {
				filesJob = job
			}
			expectEveryStepRestricted(job, "build Job "+shape.name)
		}
		// An App's deletion purges its build caches there.
		cachePurge, err := build.CachePurgeJob("hello", "uid-hello", workspace, workspace, admissionCacheStore, true, buildOpts.Namespace, buildCachePurgeJobPrefix+"hello")
		Expect(err).NotTo(HaveOccurred())
		Expect(operator.Create(ctx, admissionFreshWorkload(cachePurge), client.DryRunAll)).To(Succeed(), "operator's build cache purge")
		expectEveryStepRestricted(cachePurge, "build cache purge")
		// Every Job a static site's publish and purge dispatch there passes too.
		for _, shape := range admissionPublishJobShapes(buildOpts.Namespace, workspace) {
			Expect(operator.Create(ctx, admissionFreshWorkload(shape.job), client.DryRunAll)).To(Succeed(), "operator's "+shape.name)
			Expect(shapeAuthor.Create(ctx, admissionFreshWorkload(shape.job), client.DryRunAll)).To(Succeed(), shape.name+" from another author")
			expectEveryStepRestricted(shape.job, shape.name)
			expectSiteReadersAlone(shape.job, shape.name, func(job client.Object) error {
				return shapeAuthor.Create(ctx, job, client.DryRunAll)
			}, expectShapeDenied)
			// The same Job where builds share the App's namespace, which the
			// operator's own policy judges.
			shared := shape.job.DeepCopy()
			shared.Namespace = workspace
			expectSiteReadersAlone(shared, shape.name+" in the App's namespace", func(job client.Object) error {
				return operator.Create(ctx, job, client.DryRunAll)
			}, expectDenied)
			// The image pass alone runs under bex-background, by its name and
			// its component together.
			background := admissionFreshWorkload(shape.job)
			admissionPodTemplate(background).Spec.PriorityClassName = publish.BackgroundPriorityClass
			if shape.name != admissionImagePass {
				expectDenied(operator.Create(ctx, background, client.DryRunAll), shape.name+" under bex-background")
				continue
			}
			renamed := admissionFreshWorkload(shape.job)
			renamed.SetName("pub-site-rev-2")
			expectDenied(operator.Create(ctx, renamed, client.DryRunAll), "an image pass by a publish's name")
			relabelled := admissionFreshWorkload(shape.job)
			admissionPodTemplate(relabelled).Labels[execution.LabelComponent] = publish.Component
			expectDenied(operator.Create(ctx, relabelled, client.DryRunAll), "an image pass labelled a publish")
		}
		// A build's projection may carry Secrets alone. The operator policies
		// also admit a ConfigMap and the downward API, so admissionPrivilegePaths
		// cannot hold those two (what every policy refuses runs below).
		for _, source := range admissionPlainProjections() {
			bad := admissionFreshWorkload(filesJob)
			volumes := admissionPodTemplate(bad).Spec.Volumes
			volume := &volumes[slices.IndexFunc(volumes, func(v corev1.Volume) bool { return v.Projected != nil })]
			volume.Projected.Sources = append(volume.Projected.Sources, source)
			err := shapeAuthor.Create(ctx, bad, client.DryRunAll)
			expectShapeDenied(err, fmt.Sprintf("secret files projecting %v", source))
			Expect(err.Error()).To(ContainSubstring("a projected volume whose every source is a non-crown Secret"), "%v", source)
		}
		// One image may be a build's volume, bex's own by digest, and only its
		// BuildKit reads it (w33/m984).
		expectReadyCopyAlone(buildOpts, func(job client.Object) error {
			return shapeAuthor.Create(ctx, job, client.DryRunAll)
		}, expectShapeDenied)
		for _, path := range admissionPrivilegePaths() {
			// The operator's own write is refused by its workload policy ...
			bad := admissionFreshWorkload(buildJob)
			path.change(admissionPodTemplate(bad))
			Expect(apierrors.IsForbidden(operator.Create(ctx, bad, client.DryRunAll))).To(BeTrue(), "operator build Job "+path.name)
			// ... and any author's in bex-build by the shape policy alone.
			bad = admissionFreshWorkload(buildJob)
			path.change(admissionPodTemplate(bad))
			expectShapeDenied(shapeAuthor.Create(ctx, bad, client.DryRunAll), "build Job "+path.name)
		}

		By("holding the day-to-day credential to the same privilege paths")
		dayToDay := asUser(dayToDayName)
		// Only restricted workloads (no added capabilities) are its to author.
		for _, workload := range admissionApplicationWorkloads("default", "") {
			scenario := fmt.Sprintf("%T %s", workload, workload.GetName())
			// An existing object answers AlreadyExists, which only happens once
			// admission has passed.
			err := dayToDay.Create(ctx, admissionFreshWorkload(workload), client.DryRunAll)
			Expect(err == nil || apierrors.IsAlreadyExists(err)).To(BeTrue(), "day-to-day %s unmodified: %v", scenario, err)
			// Both workload policies admit a projection of what is no credential
			// beside the Secrets a service's secret files come from, and every
			// other kind of volume a generator writes. A pod with a claim or an
			// emptyDir leaves the overflow pool alone (execution.TolerateOverflow).
			mounting := admissionFreshWorkload(workload)
			mounting.SetName(workload.GetName() + "-mounting")
			template := admissionPodTemplate(mounting)
			template.Spec.Tolerations = nil
			admissionProject(template, append(admissionPlainProjections(), admissionSecretProjection("not-a-crown-secret"))...)
			template.Spec.Volumes = append(template.Spec.Volumes, admissionPlainVolumes()...)
			Expect(dayToDay.Create(ctx, mounting.DeepCopyObject().(client.Object), client.DryRunAll)).To(Succeed(), "day-to-day %s mounting", scenario)
			Expect(operator.Create(ctx, mounting, client.DryRunAll)).To(Succeed(), "%s mounting", scenario)
			for _, path := range slices.Concat(admissionPrivilegePaths(), admissionUnrestrictedContainers()) {
				bad := workload.DeepCopyObject().(client.Object)
				path.change(admissionPodTemplate(bad))
				err := dayToDay.Create(ctx, admissionFreshWorkload(bad), client.DryRunAll)
				Expect(apierrors.IsForbidden(err)).To(BeTrue(), "day-to-day %s/%s: %v", scenario, path.name, err)
				Expect(err.Error()).To(ContainSubstring("bex-operator-daytoday-workloads"), scenario+"/"+path.name)
			}
		}

		By("knowing bex-build by its name, and holding it to Jobs")
		// A workspace's namespace stays one, whatever else labels it.
		const labelled = "tea-11111111111111111111"
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: labelled, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
			"app.bex.co/regime": "hosting", "app.bex.co/workspace": labelled, "app.bex.co/execution-boundary": "untrusted",
		}}})).To(Succeed())
		for author, cl := range map[string]client.Client{"bex-operator-workloads": operator, "bex-operator-daytoday-workloads": dayToDay} {
			kinds := map[string]bool{}
			for _, workload := range slices.Concat(admissionApplicationWorkloads(buildNamespace, ""), admissionPlatformWorkloads(buildNamespace)) {
				if _, job := workload.(*batchv1.Job); job {
					continue
				}
				kinds[fmt.Sprintf("%T", workload)] = true
				other := admissionFreshWorkload(workload)
				admissionPodTemplate(other).Spec.HostUsers = new(false)
				Expect(cl.Create(ctx, other, client.DryRunAll)).To(MatchError(And(ContainSubstring(author), ContainSubstring("and only Jobs in bex-build"))),
					"%T %s in bex-build", workload, workload.GetName())
			}
			Expect(kinds).To(HaveLen(3), "a Deployment, a StatefulSet and a CronJob: %v", kinds)

			workload := admissionApplicationWorkloads(labelled, "")[0]
			Expect(cl.Create(ctx, admissionFreshWorkload(workload), client.DryRunAll)).To(Succeed(), "%s in a labelled workspace", author)
			for _, loosened := range admissionUnrestrictedContainers() {
				bad := admissionFreshWorkload(workload)
				loosened.change(admissionPodTemplate(bad))
				admissionPodTemplate(bad).Spec.HostUsers = new(false)
				Expect(cl.Create(ctx, bad, client.DryRunAll)).To(MatchError(ContainSubstring(author)), "%s in a labelled workspace", loosened.name)
			}
		}

		By("allowing deletion of legacy invalid bodies while retaining the namespace boundary")
		for _, workload := range admissionApplicationWorkloads("default", appv1alpha1.ContainerPolicyImageV1) {
			legacy := admissionFreshWorkload(workload)
			delete(admissionPodTemplate(legacy).Labels, "app.bex.co/container-policy")
			Expect(admin.Create(ctx, legacy)).To(Succeed())
			Expect(operator.Delete(ctx, legacy, client.PropagationPolicy(metav1.DeletePropagationBackground))).To(Succeed())
		}

		By("canceling a scheduled cron run, or suspending during one, under every container policy (w3-routine/243)")
		for _, policy := range []string{appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1, appv1alpha1.ContainerPolicyStrictV1, ""} {
			admissionCronRunControls(admin, operator, workspace, policy)
		}
	})
})

// admissionCronRunControls drives the operator's cron convergence through a
// run's cancel, a suspend during a run and a manual run's cancel, writing the
// CronJob and its Jobs as the operator under the real policy (w3-routine/243).
// The App lives in a fake client: this API server has no CRDs. A scheduled run's
// Job is created as the CronJob controller creates it, controlled by the CronJob
// and so outside the policy's App-owned exception: the operator may delete it
// but never update it. Without the garbage collector the foreground deletion
// waits on its finalizer, which finish removes in its place.
func admissionCronRunControls(admin, operator client.Client, namespace, policy string) {
	GinkgoHelper()
	name := "controls-" + cmp.Or(policy, "legacy")
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, UID: types.UID(name + "-uid"), Generation: 1},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Schedule: "* * * * *", ContainerPolicy: policy, Tier: "free"},
	}
	apps := fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).WithObjects(app).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: apps, BuildClient: operator, Scheme: apps.Scheme()}
	template := r.cronPodSpec(app, "busybox:latest", 8080, map[string]string{labelApp: app.Name}, launchUnknown, "")
	// converge writes a spec change as bex-api does, then runs a pass.
	converge := func(change func(*appv1alpha1.AppSpec)) {
		GinkgoHelper()
		Expect(apps.Get(ctx, client.ObjectKeyFromObject(app), app)).To(Succeed())
		change(&app.Spec)
		Expect(apps.Update(ctx, app)).To(Succeed())
		_, err := r.convergeCronRuntime(ctx, app, template)
		Expect(err).NotTo(HaveOccurred(), name)
		Expect(updateStatusIfChanged(ctx, apps, app)).To(Succeed())
	}
	unchanged := func(*appv1alpha1.AppSpec) {}
	readCron := func() *batchv1.CronJob {
		GinkgoHelper()
		cron := &batchv1.CronJob{}
		Expect(admin.Get(ctx, client.ObjectKey{Namespace: namespace, Name: appv1alpha1.CronJobName(app.Name)}, cron)).To(Succeed())
		return cron
	}
	scheduleSuspended := func() bool { return ptr.Deref(readCron().Spec.Suspend, false) }
	slot := int64(29950090)
	scheduledRun := func() *batchv1.Job {
		GinkgoHelper()
		cron := readCron()
		slot++
		job := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{
				Name: fmt.Sprintf("%s-%d", cron.Name, slot), Namespace: namespace,
				Labels: cron.Spec.JobTemplate.Labels, Annotations: cron.Spec.JobTemplate.Annotations,
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))},
			},
			Spec: *cron.Spec.JobTemplate.Spec.DeepCopy(),
		}
		Expect(admin.Create(ctx, job)).To(Succeed())
		return job
	}
	cancel := func(job *batchv1.Job) func(*appv1alpha1.AppSpec) {
		return func(spec *appv1alpha1.AppSpec) {
			spec.CancelRuns = append(spec.CancelRuns, appv1alpha1.CronRunCancellation{Name: job.Name, RequestedAt: time.Now().UTC().Format(time.RFC3339)})
		}
	}
	finish := func(job *batchv1.Job) {
		GinkgoHelper()
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(job), job)).To(Succeed())
		Expect(job.DeletionTimestamp.IsZero()).To(BeFalse(), "%s: %s is deleted", name, job.Name)
		job.Finalizers = nil
		Expect(admin.Update(ctx, job)).To(Succeed())
		Expect(apierrors.IsNotFound(admin.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}))).To(BeTrue(), name)
	}
	canceled := func(job *batchv1.Job) bool {
		return slices.ContainsFunc(app.Status.Runs, func(run appv1alpha1.CronRun) bool {
			return run.Name == job.Name && run.Status == appv1alpha1.CronRunCanceled
		})
	}

	converge(unchanged)
	Expect(scheduleSuspended()).To(BeFalse(), name)
	// The template bounds every run, so the history pass never has a
	// scheduled run's Job to give a deadline (enforceCronRunDeadline).
	Expect(readCron().Spec.JobTemplate.Spec.ActiveDeadlineSeconds).NotTo(BeNil(), name)
	running := scheduledRun()
	converge(unchanged)

	// A run's cancel deletes its Job and pauses the schedule until it is gone.
	converge(cancel(running))
	Expect(scheduleSuspended()).To(BeTrue(), name)
	finish(running)
	converge(unchanged)
	Expect(scheduleSuspended()).To(BeFalse(), "%s: the schedule goes on after a cancel", name)
	Expect(canceled(running)).To(BeTrue(), name)

	// A user's suspend names the run in progress; a platform suspension names
	// none. Either deletes it, and a resume restores the schedule.
	for _, named := range []bool{true, false} {
		running = scheduledRun()
		converge(func(spec *appv1alpha1.AppSpec) {
			spec.Suspended = true
			if named {
				cancel(running)(spec)
			}
		})
		finish(running)
		converge(unchanged)
		cron := readCron()
		Expect(cron.Spec.Suspend).To(HaveValue(BeTrue()), name)
		Expect(cron.Annotations).To(HaveKeyWithValue(annotationCronUserSuspended, "true"), name)
		Expect(canceled(running)).To(BeTrue(), name)
		converge(func(spec *appv1alpha1.AppSpec) { spec.Suspended = false })
		Expect(scheduleSuspended()).To(BeFalse(), "%s: a resume restores the schedule", name)
	}

	// A manual run's Job is the App's, so its cancel still suspends it first
	// (w4/m300 t010).
	converge(func(spec *appv1alpha1.AppSpec) { spec.RunAt = "2026-12-11T16:00:00Z" })
	manual := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}}
	converge(cancel(manual))
	Expect(admin.Get(ctx, client.ObjectKeyFromObject(manual), manual)).To(Succeed())
	Expect(manual.Spec.Suspend).To(HaveValue(BeTrue()), name)
	finish(manual)
	converge(unchanged)
	Expect(scheduleSuspended()).To(BeFalse(), name)
	Expect(canceled(manual)).To(BeTrue(), name)
}

// admissionMutation is a change to a pod template an admission policy must refuse.
type admissionMutation struct {
	name   string
	change func(*corev1.PodTemplateSpec)
}

// admissionProject adds a projected volume of sources to a pod template.
func admissionProject(p *corev1.PodTemplateSpec, sources ...corev1.VolumeProjection) {
	p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "proj", VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: sources}}})
}

func admissionSecretProjection(name string) corev1.VolumeProjection {
	return corev1.VolumeProjection{Secret: &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{Name: name}}}
}

// admissionPlainProjections are the projected sources that carry no credential.
func admissionPlainProjections() []corev1.VolumeProjection {
	return []corev1.VolumeProjection{
		{ConfigMap: &corev1.ConfigMapProjection{LocalObjectReference: corev1.LocalObjectReference{Name: "settings"}}},
		{DownwardAPI: &corev1.DownwardAPIProjection{Items: []corev1.DownwardAPIVolumeFile{
			{Path: "labels", FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.labels"}}}}},
	}
}

// admissionPlainVolumes are the kinds of volume an operator-authored workload
// may mount beside a projected one and Managed OIDC's (managed_oidc_admission_test.go).
func admissionPlainVolumes() []corev1.Volume {
	return []corev1.Volume{
		{Name: "plain-empty-dir", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}},
		{Name: "plain-secret", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "not-a-crown-secret"}}},
		{Name: "plain-config-map", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: corev1.LocalObjectReference{Name: "settings"}}}},
		{Name: "plain-downward-api", VolumeSource: corev1.VolumeSource{DownwardAPI: &corev1.DownwardAPIVolumeSource{}}},
		{Name: "plain-claim", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "disk"}}},
		healthProbeImageVolume("ghcr.io/bex-co/bex:test"),
	}
}

// admissionPrivilegePaths are the round-25 audit's paths to more privilege than
// an operator-authored workload is meant to have (w21/m409): a projected volume
// that sources a crown Secret, a toleration of the platform taint, and a host
// port. Beside them, a projected ServiceAccount token, which the disabled
// automount does not cover, and a volume kind, a toleration or a runtime class
// no generator writes. Every operator-authored policy refuses them.
func admissionPrivilegePaths() []admissionMutation {
	projected := func(sources ...corev1.VolumeProjection) func(*corev1.PodTemplateSpec) {
		return func(p *corev1.PodTemplateSpec) { admissionProject(p, sources...) }
	}
	mounted := func(source corev1.VolumeSource) func(*corev1.PodTemplateSpec) {
		return func(p *corev1.PodTemplateSpec) {
			p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "unlisted", VolumeSource: source})
		}
	}
	tolerated := func(toleration corev1.Toleration) func(*corev1.PodTemplateSpec) {
		return func(p *corev1.PodTemplateSpec) { p.Spec.Tolerations = append(p.Spec.Tolerations, toleration) }
	}
	token := corev1.VolumeProjection{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token"}}
	return []admissionMutation{
		{"projected-crown-secret", projected(admissionSecretProjection("bex-kubeconfig"))},
		{"projected-crown-secret-beside-another", projected(admissionSecretProjection("not-a-crown-secret"), admissionSecretProjection("bex-ca"))},
		{"projected-service-account-token", projected(token)},
		{"projected-service-account-token-beside-a-secret", projected(admissionSecretProjection("not-a-crown-secret"), token)},
		{"nfs-volume", mounted(corev1.VolumeSource{NFS: &corev1.NFSVolumeSource{Server: "nfs.example.test", Path: "/"}})},
		{"iscsi-volume", mounted(corev1.VolumeSource{ISCSI: &corev1.ISCSIVolumeSource{TargetPortal: "10.0.0.9:3260", IQN: "iqn.2026-12.test.example:disk"}})},
		{"platform-toleration", tolerated(corev1.Toleration{Key: "bex.co/platform", Operator: corev1.TolerationOpEqual, Value: "true", Effect: corev1.TaintEffectNoSchedule})},
		{"platform-toleration-exists", tolerated(corev1.Toleration{Key: "bex.co/platform", Operator: corev1.TolerationOpExists})},
		{"sandbox-toleration", tolerated(corev1.Toleration{Key: "bex.co/sandbox", Operator: corev1.TolerationOpExists})},
		{"control-plane-toleration", tolerated(corev1.Toleration{Key: "node-role.kubernetes.io/control-plane", Operator: corev1.TolerationOpExists})},
		{"every-toleration", tolerated(corev1.Toleration{Operator: corev1.TolerationOpExists})},
		{"runtime-class", func(p *corev1.PodTemplateSpec) { p.Spec.RuntimeClassName = new("gvisor") }},
		{"host-port", func(p *corev1.PodTemplateSpec) {
			p.Spec.Containers[0].Ports = append(p.Spec.Containers[0].Ports, corev1.ContainerPort{ContainerPort: 8081, HostPort: 8081})
		}},
		{"init-host-port", func(p *corev1.PodTemplateSpec) {
			init := corev1.Container{Name: "injected-init", Image: "busybox:latest", SecurityContext: execution.RestrictedContainerSecurityContext(),
				Ports: []corev1.ContainerPort{{ContainerPort: 8082, HostPort: 8082}}}
			p.Spec.InitContainers = append(p.Spec.InitContainers, init)
		}},
	}
}

// admissionContainerMutation is a change to a restricted container an admission
// policy must refuse.
type admissionContainerMutation struct {
	name   string
	change func(*corev1.Container)
}

// admissionLoosenedContainers are the ways a container can fall short of
// restricted without asking for more: it leaves its privilege escalation or its
// dropped capabilities unsaid, drops only some, or overrides the pod's seccomp.
func admissionLoosenedContainers() []admissionContainerMutation {
	return []admissionContainerMutation{
		{"unset-privilege-escalation", func(c *corev1.Container) { c.SecurityContext.AllowPrivilegeEscalation = nil }},
		{"unset-capability-drop", func(c *corev1.Container) { c.SecurityContext.Capabilities.Drop = nil }},
		{"partial-capability-drop", func(c *corev1.Container) {
			c.SecurityContext.Capabilities.Drop = []corev1.Capability{"NET_RAW", "SYS_ADMIN"}
		}},
		{"seccomp-override", func(c *corev1.Container) {
			c.SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined}
		}},
		{"no-security-context", func(c *corev1.Container) { c.SecurityContext = nil }},
	}
}

// admissionUnrestrictedContainers loosens a pod template's first container, or
// adds a loosened init container: every policy that restricts a container
// refuses each. The pod keeps RuntimeDefault seccomp, so nothing else in it is
// what is refused.
func admissionUnrestrictedContainers() []admissionMutation {
	podSeccomp := func(p *corev1.PodTemplateSpec) {
		p.Spec.SecurityContext = &corev1.PodSecurityContext{SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}}
	}
	containers := admissionLoosenedContainers()
	mutations := make([]admissionMutation, 0, 2*len(containers))
	for _, loosened := range containers {
		mutations = append(mutations,
			admissionMutation{loosened.name, func(p *corev1.PodTemplateSpec) {
				podSeccomp(p)
				loosened.change(&p.Spec.Containers[0])
			}},
			admissionMutation{"init-" + loosened.name, func(p *corev1.PodTemplateSpec) {
				podSeccomp(p)
				init := corev1.Container{Name: "injected-init", Image: "busybox:latest", SecurityContext: execution.RestrictedContainerSecurityContext()}
				loosened.change(&init)
				p.Spec.InitContainers = append(p.Spec.InitContainers, init)
			}})
	}
	return mutations
}

// admissionBuildJobShape is one combination of build.Options the controller can
// hand BuildJob.
type admissionBuildJobShape struct {
	name string
	opts build.Options
}

// admissionCacheStore is a build cache in object storage, as production's.
var admissionCacheStore = build.CacheStore{Endpoint: "https://s3.example.invalid", Bucket: "bex-build-cache", Region: "eu-central-2", Secret: "build-cache"}

// admissionBuildJob is the Job a build of o dispatches: the build Job, or a
// buildpack build's source Job, which EnsureBuild alone writes.
func admissionBuildJob(o build.Options) *batchv1.Job {
	GinkgoHelper()
	if o.Builder != build.BuilderBuildpack {
		return build.BuildJob(o, o.ImageRef())
	}
	o.Client = fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).Build()
	_, err := build.EnsureBuild(ctx, o)
	Expect(err).NotTo(HaveOccurred())
	job := &batchv1.Job{}
	Expect(o.Client.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: build.JobName(o.Name, o.Revision)}, job)).To(Succeed())
	return job
}

// admissionBuildJobShapes covers every volume and container phase a build Job
// can have: the default, native and buildpack builders, a static site's and a
// build source's native build, a Dockerfile build with build secrets, and every
// credential plus the layer cache, in the registry and in object storage.
// Secret files come packed into two Secrets, as w4/m363 splits them.
func admissionBuildJobShapes(base build.Options) []admissionBuildJobShape {
	files := []string{"bld-hello-files", "bld-hello-files-2"}
	native := func(runtime, buildCommand, startCommand string) build.Options {
		o := base
		o.Builder, o.Runtime, o.BuildCommand, o.StartCommand = build.BuilderNative, runtime, buildCommand, startCommand
		o.BuildEnv = []corev1.EnvVar{{Name: "GREETING", Value: "hi"}}
		o.RuntimeEnvSecret = "hello-env"
		o.NativeFilesSecrets, o.NativeFiles = files, []string{"a.txt", "b.txt"}
		o.NativeResolverImage = "ghcr.io/bex-co/bex:test"
		return o
	}
	web := native("go", "go build -o app .", "./app")
	static := native("", "mkdir -p out && cp index.html out/", "")
	static.StaticSite, static.StaticPublishPath = true, "out"
	buildOnly := native("node", "npm ci", "")
	buildOnly.BuildOnly = true
	dockerfile := base
	dockerfile.Builder = build.BuilderDockerfile
	dockerfile.RuntimeEnvSecret = "hello-env"
	dockerfile.NativeFilesSecrets, dockerfile.NativeFiles = files, []string{".env"}
	dockerfile.PullSecret, dockerfile.RegistryConfig = "hello-pull", true
	everything := web
	everything.CloneSecret, everything.PushSecret, everything.PullSecret = "hello-clone", "hello-push", "hello-pull"
	everything.SignKeySecret, everything.BuildCache = "hello-sign", true
	stored := everything
	stored.CacheStore, stored.CacheSaveImage = admissionCacheStore, "ghcr.io/bex-co/bex:test"
	// Unsigned, as production's builds are: BuildKit runs ahead of the push and
	// cache-save under the bucket-wide key, beside them under a workspace's.
	bucketKey := stored
	bucketKey.SignKeySecret, bucketKey.SharedCacheCredential = "", true
	workspaceKey := bucketKey
	workspaceKey.SharedCacheCredential = false
	readyCopy := workspaceKey
	readyCopy.NativeReadyImage = "ghcr.io/bex-co/bex-cnb-run@sha256:" + strings.Repeat("a", 64)
	dockerfileBucketKey := dockerfile
	dockerfileBucketKey.PushSecret, dockerfileBucketKey.BuildCache = "hello-push", true
	dockerfileBucketKey.CacheStore, dockerfileBucketKey.CacheSaveImage = stored.CacheStore, stored.CacheSaveImage
	dockerfileBucketKey.SharedCacheCredential = true
	buildpack := base
	buildpack.Builder = build.BuilderBuildpack
	buildpack.CloneSecret, buildpack.PushSecret = "hello-clone", "hello-push"
	return []admissionBuildJobShape{
		{"default builder", base},
		{"native web service with secret files", web},
		{"static site native build with secret files", static},
		{"build source with secret files", buildOnly},
		{"Dockerfile build with build secrets", dockerfile},
		{"native build with every credential and the cache", everything},
		{"native build with every credential and the cache in object storage", stored},
		{"native build saving its cache with the bucket-wide key", bucketKey},
		{"native build saving its cache with its workspace's key", workspaceKey},
		{"native build starting from the ready copy", readyCopy},
		{"Dockerfile build saving its cache with the bucket-wide key", dockerfileBucketKey},
		{"buildpack build's source", buildpack},
	}
}

// expectReadyCopyAlone holds a build Job's image volumes to the native builds'
// ready copy, as create admits them.
func expectReadyCopyAlone(base build.Options, create func(client.Object) error, expectDenied func(error, string)) {
	GinkgoHelper()
	digest := "@sha256:" + strings.Repeat("a", 64)
	opts := base
	opts.Builder, opts.Runtime, opts.BuildCommand, opts.StartCommand = build.BuilderNative, "node", "npm ci", "npm start"
	opts.NativeReadyImage = "ghcr.io/bex-co/bex-cnb-run" + digest
	job := admissionBuildJob(opts)
	Expect(create(admissionFreshWorkload(job))).To(Succeed(), "the ready copy")
	volume := func(pod *corev1.PodSpec) *corev1.Volume {
		return &pod.Volumes[slices.IndexFunc(pod.Volumes, func(v corev1.Volume) bool { return v.Image != nil })]
	}
	image := func(reference string) func(*corev1.PodSpec) {
		return func(pod *corev1.PodSpec) { volume(pod).Image.Reference = reference }
	}
	mount := func(pod *corev1.PodSpec, name string) *[]corev1.VolumeMount {
		for _, containers := range [][]corev1.Container{pod.InitContainers, pod.Containers} {
			for i := range containers {
				if containers[i].Name == name {
					return &containers[i].VolumeMounts
				}
			}
		}
		Fail("no container " + name)
		return nil
	}
	for scenario, change := range map[string]func(*corev1.PodSpec){
		"a tag":             image("ghcr.io/bex-co/bex-cnb-run:native-ready"),
		"another image":     image("ghcr.io/bex-co/bex-operator" + digest),
		"another tenant's":  image("zot.bex-registry.svc:5000/tea-another/app" + digest),
		"another registry":  image("evil.example/ghcr.io/bex-co/bex-cnb-run" + digest),
		"a look-alike host": image("ghcrxio/bex-co/bex-cnb-run" + digest),
		"another name":      func(pod *corev1.PodSpec) { volume(pod).Name = "copy"; *mount(pod, "buildkit") = nil },
		"a second image": func(pod *corev1.PodSpec) {
			second := *volume(pod).DeepCopy()
			second.Name = "second"
			pod.Volumes = append(pod.Volumes, second)
		},
		"writable in the build": func(pod *corev1.PodSpec) {
			mounts := *mount(pod, "buildkit")
			mounts[slices.IndexFunc(mounts, func(m corev1.VolumeMount) bool { return m.Name == build.NativeReadyVolume })].ReadOnly = false
		},
		"mounted beside BuildKit": func(pod *corev1.PodSpec) {
			mounts := mount(pod, "push")
			*mounts = append(*mounts, corev1.VolumeMount{Name: build.NativeReadyVolume, MountPath: "/copy", ReadOnly: true})
		},
		"mounted in the clone": func(pod *corev1.PodSpec) {
			mounts := mount(pod, "clone")
			*mounts = append(*mounts, corev1.VolumeMount{Name: build.NativeReadyVolume, MountPath: "/copy", ReadOnly: true})
		},
	} {
		bad := admissionFreshWorkload(job)
		change(&admissionPodTemplate(bad).Spec)
		expectDenied(create(bad), "build Job with "+scenario)
	}
}

// expectSiteReadersAlone holds job's steps to the capabilities a publish may
// add, as create admits them: a step that reads files another user may own
// (the extract, the upload) adds DAC_OVERRIDE alone, once it drops ALL, and no
// other step adds anything.
func expectSiteReadersAlone(job *batchv1.Job, scenario string, create func(client.Object) error, expectDenied func(error, string)) {
	GinkgoHelper()
	Expect(create(admissionFreshWorkload(job))).To(Succeed(), scenario)
	all := []corev1.Capability{"ALL"}
	for _, mutation := range []struct {
		name      string
		reader    bool // the steps that add DAC_OVERRIDE, or those that do not
		drop, add []corev1.Capability
		admitted  bool
	}{
		{"nothing added", true, all, nil, true},
		{"a second capability", true, all, []corev1.Capability{"DAC_OVERRIDE", "CHOWN"}, false},
		{"another capability", true, all, []corev1.Capability{"SYS_ADMIN"}, false},
		{"DAC_OVERRIDE and not ALL dropped", true, []corev1.Capability{"NET_RAW"}, []corev1.Capability{"DAC_OVERRIDE"}, false},
		{"DAC_OVERRIDE on a step that reads its own files", false, all, []corev1.Capability{"DAC_OVERRIDE"}, false},
	} {
		changed := admissionFreshWorkload(job)
		pod := &admissionPodTemplate(changed).Spec
		var steps []string
		for _, containers := range [][]corev1.Container{pod.InitContainers, pod.Containers} {
			for i := range containers {
				if caps := containers[i].SecurityContext.Capabilities; (len(caps.Add) > 0) == mutation.reader {
					caps.Drop, caps.Add = mutation.drop, mutation.add
					steps = append(steps, containers[i].Name)
				}
			}
		}
		if len(steps) == 0 {
			continue // no step of this Job is of that kind
		}
		label := fmt.Sprintf("%s: %v with %s", scenario, steps, mutation.name)
		if mutation.admitted {
			Expect(create(changed)).To(Succeed(), label)
		} else {
			expectDenied(create(changed), label)
		}
	}
}

// admissionPublishJobShape is one Job the static-site publish plane dispatches.
type admissionPublishJobShape struct {
	name string
	job  *batchv1.Job
}

// admissionPublishJobShapes covers every source a publish stages a site from
// (the built image, a static carrier or not, a clone, a retained
// publication), each with bex's own image and with aws-cli alone, the image
// pass that may follow one, and the purge.
func admissionPublishJobShapes(namespace, workspace string) []admissionPublishJobShape {
	GinkgoHelper()
	base := publish.Options{
		AppID: "site", AppUID: "uid-site", Workspace: workspace, AppNamespace: workspace, Namespace: namespace, Revision: "rev-2", PublishPath: "out",
		Store: publish.Store{Bucket: "static", Endpoint: "https://s3.example.invalid", Region: "eu-central-2", Secret: "static-upload"},
	}
	built, cloned, retained := base, base, base
	built.Image, built.PullSecret, built.VerifyImage = "zot.bex-registry.svc:5000/site:gen-2", "bex-registry-pull", true
	carrier := built
	carrier.Carrier = true
	cloned.Repo, cloned.CloneSecret = "https://github.com/bex-co/site", "site-clone"
	retained.SourcePrefix = workspace + "/site/rev-1/"
	withHelper := func(o publish.Options) *batchv1.Job {
		o.HelperImage = "ghcr.io/bex-co/bex:test"
		return publish.PublishJob(o)
	}
	purge, err := publish.PurgeJob("site", "uid-site", workspace, workspace, base.Store, namespace, "bex-registry-pull", "")
	Expect(err).NotTo(HaveOccurred())
	left := base
	left.HelperImage = "ghcr.io/bex-co/bex:test"
	return []admissionPublishJobShape{
		{"publish of a built image", withHelper(built)},
		{"publish of a static carrier", withHelper(carrier)},
		{"publish of a clone", withHelper(cloned)},
		{"restore of a retained publication", withHelper(retained)},
		{"publish of a built image with aws-cli", publish.PublishJob(built)},
		{"publish of a clone with aws-cli", publish.PublishJob(cloned)},
		{"restore of a retained publication with aws-cli", publish.PublishJob(retained)},
		{admissionImagePass, publish.ImagesJob(left, 1, time.Now())},
		{"purge", purge},
	}
}

// admissionImagePass names the image pass among admissionPublishJobShapes.
const admissionImagePass = "image pass"

// Collect actual producer output through fake storage, then submit those exact
// objects to the real API server. This keeps unrelated release/status machinery
// outside this admission test without replacing any workload constructor.
func admissionApplicationWorkloads(namespace, policy string) []client.Object {
	return admissionTierWorkloads(namespace, policy, "free")
}

// admissionTierWorkloads is admissionApplicationWorkloads at a given compute
// tier: a tier with a dedicated serving pool (w2/m250) projects that pool's
// toleration and node affinity onto every runtime workload. userNamespaces
// lists the workspaces BEX_RENDER_V1_USER_NAMESPACES names; none leaves it off.
func admissionTierWorkloads(namespace, policy, tier string, userNamespaces ...string) []client.Object {
	suffix := policy
	if suffix == "" {
		suffix = "legacy"
	}
	if tier != "free" {
		suffix += "-" + tier
	}
	newApp := func(name, kind string) (*AppReconciler, *appv1alpha1.App) {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-" + suffix, Namespace: namespace, UID: types.UID(name + "-" + suffix + "-uid"), Generation: 1},
			Spec:       appv1alpha1.AppSpec{Type: kind, ContainerPolicy: policy, Tier: tier},
		}
		cl := fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).WithObjects(app).WithStatusSubresource(&appv1alpha1.App{}).Build()
		return &AppReconciler{Client: cl, BuildClient: cl, Scheme: cl.Scheme(),
			RenderV1UserNamespaces: ParseWorkspaceSet(strings.Join(userNamespaces, ","))}, app
	}
	var workloads []client.Object
	for _, kind := range []struct{ name, value string }{
		{"web", appv1alpha1.TypeWebService}, {"private", appv1alpha1.TypePrivateService}, {"worker", appv1alpha1.TypeBackgroundWorker},
	} {
		r, app := newApp(kind.name, kind.value)
		dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
		params := webParams()
		params.worker = kind.value == appv1alpha1.TypeBackgroundWorker
		params.userNamespaces = r.userNamespacesFor(app)
		Expect(r.applyServingDeployment(ctx, app, dep, params, nil)).To(BeZero())
		workloads = append(workloads, dep)
	}
	r, app := newApp("cron", appv1alpha1.TypeCronJob)
	app.Spec.Schedule = "*/5 * * * *"
	app.Spec.RunAt = "2026-10-02T12:00:00Z"
	Expect(r.Update(ctx, app)).To(Succeed())
	template := r.cronPodSpec(app, "busybox:latest", 8080, map[string]string{labelApp: app.Name}, launchUnknown, "")
	_, err := r.convergeCronRuntime(ctx, app, template)
	Expect(err).NotTo(HaveOccurred())
	cron := &batchv1.CronJob{}
	Expect(r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: appv1alpha1.CronJobName(app.Name)}, cron)).To(Succeed())
	manual := &batchv1.Job{}
	Expect(r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: appv1alpha1.ManualCronRunJobName(app.Name, app.Spec.RunAt)}, manual)).To(Succeed())
	workloads = append(workloads, cron, manual)
	r, app = newApp("migration", appv1alpha1.TypeWebService)
	app.Spec.PreDeployCommand = "true"
	Expect(r.Update(ctx, app)).To(Succeed())
	_, _, err = r.reconcilePreDeploy(ctx, app, "busybox:latest", 8080)
	Expect(err).NotTo(HaveOccurred())
	var migrations batchv1.JobList
	Expect(r.List(ctx, &migrations)).To(Succeed())
	Expect(migrations.Items).To(HaveLen(1))
	workloads = append(workloads, &migrations.Items[0])
	// A one-off job's Job (w6/m998): controlled by its App and owned by its
	// AppJob, the App's own pod on the job's plan, send-only.
	r, app = newApp("oneoff", appv1alpha1.TypeWebService)
	oneOff := &appv1alpha1.AppJob{
		ObjectMeta: metav1.ObjectMeta{Name: "job-" + app.Name, Namespace: namespace, UID: types.UID("job-" + app.Name + "-uid")},
		Spec: appv1alpha1.AppJobSpec{AppName: app.Name, Command: "echo hi", Tier: tier,
			Release: appv1alpha1.AppJobRelease{Generation: 1, Image: "busybox:latest"}},
	}
	oneOffPod, _, err := r.appJobPodTemplate(ctx, app, oneOff)
	Expect(err).NotTo(HaveOccurred())
	workloads = append(workloads, appJobKubernetesJob(app, oneOff, oneOffPod))
	// The initial deploy hook's Job (w33/m435), copied from the live release's
	// template: it mounts the service's disk beside the instance, in the
	// instance's own user namespace setting and off the tenant-pool selector.
	r, app = newApp("hook", appv1alpha1.TypeWebService)
	app.Spec.InitialDeployHook = "true"
	app.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	Expect(r.Update(ctx, app)).To(Succeed())
	live := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
	liveParams := webParams()
	liveParams.userNamespaces = r.userNamespacesFor(app)
	Expect(r.applyServingDeployment(ctx, app, live, liveParams, nil)).To(BeZero())
	app.Status.ActiveRevision = releaseRevision(app)
	r.reconcileInitialDeployHook(ctx, app, live, "busybox:latest")
	hook := &batchv1.Job{}
	Expect(r.Get(ctx, client.ObjectKey{Namespace: namespace, Name: predeploy.HookJobName(app.Name, releaseBuildRevision(app))}, hook)).To(Succeed())
	Expect(hook.Spec.Template.Spec.Volumes).To(ContainElement(HaveField("VolumeSource.PersistentVolumeClaim", Not(BeNil()))),
		"the hook Job under admission must be the disk-sharing one")
	// The disk holder (w6/m559): an App-owned Job pinned to the volume's
	// node by affinity, never nodeName, in the tier's serving pool.
	r, app = newApp("holder", appv1alpha1.TypeWebService)
	holder, err := diskHolderJob(app, tier, "node-a", r.Scheme)
	Expect(err).NotTo(HaveOccurred())
	// The disk pre-pull (w6/m595): an App-owned Job beside the holder whose
	// containers pull a code deploy's new images and run none of them, with
	// the rolled template's pull credentials and verify-image label.
	rolled := live.Spec.Template.DeepCopy()
	rolled.Spec.ImagePullSecrets = []corev1.LocalObjectReference{{Name: "reg-pull-" + app.Name}}
	rolled.Labels[execution.LabelVerifyImage] = execution.VerifyImageEnabled
	prePull, err := diskPrePullJob(app, tier, diskNodeAffinity("node-a"), []string{"busybox:latest", "busybox:stable"}, rolled, r.Scheme)
	Expect(err).NotTo(HaveOccurred())
	// The pre-pull ahead of a node drain (w9/m1194): the instance's own
	// resources and placement rules, away from the node it leaves.
	r, app = newApp("ahead", appv1alpha1.TypeWebService)
	ahead, err := diskPrePullAheadJob(app, tier, "node-a", []string{"busybox:latest"}, rolled, r.Scheme)
	Expect(err).NotTo(HaveOccurred())
	return append(workloads, hook, holder, prePull, ahead)
}

// admissionEdgeCacheWorkloads is the real Deployment of a paid image-port web
// service with a caching profile (w9/087), under every container policy, as a
// template stored before w3/m489 keeps it: the tenant image as app, then
// bex's edge-cache sidecar, then the health-probe installer before both. The
// last is the service's cache tier (w3/m489), bex's proxy alone.
func admissionEdgeCacheWorkloads(namespace string) []client.Object {
	policies := []string{appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1, appv1alpha1.ContainerPolicyStrictV1, ""}
	workloads := make([]client.Object, 0, len(policies))
	for _, policy := range policies {
		name := "cached-" + cmp.Or(policy, "legacy")
		params := webParams()
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, UID: types.UID(name + "-uid"), Generation: 1},
			Spec: appv1alpha1.AppSpec{
				Type: appv1alpha1.TypeWebService, PortMode: appv1alpha1.PortModeWebImageV1, ContainerPolicy: policy,
				Tier: "pro", CacheProfile: appv1alpha1.CacheProfileStatic, HealthCheckPath: "/healthz",
			},
			Status: appv1alpha1.AppStatus{ImageNetwork: &appv1alpha1.ImageNetworkStatus{
				Image: params.image, Revision: "rev-1", HTTPSelection: appv1alpha1.HTTPSelectionDetected,
				PrimaryPort: int32(params.port), Ports: []int32{int32(params.port)},
			}},
		}
		cl := fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).WithObjects(app).WithStatusSubresource(&appv1alpha1.App{}).Build()
		r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: cl.Scheme(), BackupHelperImage: "ghcr.io/bex-co/bex:test"}
		dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: app.Namespace}}
		Expect(r.applyServingDeployment(ctx, app, dep, params, nil)).To(BeZero())
		Expect(dep.Spec.Template.Spec.Containers).To(HaveLen(1), name)
		withStoredEdgeCacheSidecar(&dep.Spec.Template, app, params.port, true)
		pod := dep.Spec.Template.Spec
		Expect(pod.Containers).To(HaveLen(2), name)
		Expect([]string{pod.Containers[0].Name, pod.Containers[1].Name}).To(Equal([]string{appContainerName, edgeCacheContainerName}), name)
		Expect(pod.InitContainers).To(HaveLen(1), name)
		Expect(pod.Containers[0].SecurityContext.Capabilities.Add).To(HaveLen(len(appv1alpha1.ContainerPolicyCapabilities(policy))), name)
		workloads = append(workloads, dep)
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "cached-tier", Namespace: namespace, UID: "cached-tier-uid",
			Labels: map[string]string{labelWorkspace: namespace}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "pro", CacheProfile: appv1alpha1.CacheProfileAll},
	}
	cl := fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).WithObjects(app).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes, BackupHelperImage: "ghcr.io/bex-co/bex:test"}
	Expect(r.reconcileEdgeCacheTier(ctx, app)).To(Succeed())
	tier := &appsv1.Deployment{}
	Expect(cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: edgeCacheTierName(app.Name)}, tier)).To(Succeed())
	return append(workloads, tier)
}

func admissionPlatformWorkloads(namespace string) []client.Object {
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "strict-valkey", Namespace: namespace, UID: "strict-valkey-uid"}}
	plan, _ := resolveKVPlan(kv.Spec)
	intent := keyValueIntentFor(kv, plan, 1, "", false, true)
	intent.authSecretName = "strict-valkey-auth"
	intent.platformSecretName = "strict-valkey-platform"
	cl := fake.NewClientBuilder().WithScheme(k8sClient.Scheme()).Build()
	kvReconciler := &KeyValueReconciler{Client: cl, Scheme: cl.Scheme(), Backup: testKeyValueBackupStore, InternalProxyImage: "ghcr.io/bex-co/bex:test"}
	sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: namespace}}
	Expect(kvReconciler.reconcileKeyValueWorkload(ctx, kv, sts, intent)).To(Succeed())
	kvBackup := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: keyValueBackupName(kv.Name), Namespace: namespace},
		Spec: kvReconciler.keyValueBackupCronJobSpec(kv, starterValkeyTier(), intent.platformSecretName)}
	Expect(controllerutil.SetControllerReference(kv, kvBackup, cl.Scheme())).To(Succeed())
	kvPurge := kvReconciler.keyValueBackupPurgeJob(kv)
	_, err := kvReconciler.reconcileKeyValueInternalProxy(ctx, kv, intent)
	Expect(err).NotTo(HaveOccurred())
	kvProxy := &appsv1.Deployment{}
	Expect(cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: keyValueInternalProxyName(kv)}, kvProxy)).To(Succeed())
	db := exportTestDatabase(time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC))
	db.Namespace = namespace
	export := exportJob(db, db.Spec.Exports[0], testStore)
	Expect(controllerutil.SetControllerReference(db, export, cl.Scheme())).To(Succeed())
	expiry := exportCleanupJob(db, appv1alpha1.DatabaseExportStatus{ID: db.Spec.Exports[0].ID, ObjectKey: "s3://backups/export"}, testStore)
	Expect(controllerutil.SetControllerReference(db, expiry, cl.Scheme())).To(Succeed())
	dbPurge := (&DatabaseReconciler{Backup: testStore}).dbBackupPurgeJob(db)
	staticOptions := publish.Options{
		AppID: "strict-static", AppUID: "strict-static-uid", Namespace: namespace, AppNamespace: namespace,
		Image: "busybox:latest", PublishPath: "/site", Revision: "rev-1",
		Store: publish.Store{Bucket: "static", Endpoint: "https://s3.example.invalid", Secret: "static-upload"},
	}
	static := publish.PublishJob(staticOptions)
	// With bex's image the publish stores the site through its uploader
	// (rev-2), and a rollback copies a retained publication in the store
	// with no volume it uses (rev-3), w37/m1138.
	staticOptions.HelperImage, staticOptions.Revision = "ghcr.io/bex-co/bex:test", "rev-2"
	staticUpload := publish.PublishJob(staticOptions)
	staticOptions.Image, staticOptions.PublishPath, staticOptions.SourcePrefix, staticOptions.Revision = "", "", "strict-static/rev-1/", "rev-3"
	staticRestore := publish.PublishJob(staticOptions)
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "disk", Namespace: namespace, UID: "disk-uid"}}
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), BackupHelperImage: "ghcr.io/bex-co/bex:test",
		DiskSnapshots: DiskSnapshotStore{Endpoint: "https://s3.example.invalid", Bucket: "disks", S3Secret: "disk-upload", AgePublicKey: "test-key", AgeSecret: "disk-age"}}
	backup := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: "dskbak-disk", Namespace: namespace}, Spec: r.diskBackupCronJobSpec(app)}
	Expect(r.createDiskRestoreJob(ctx, app, "disk/snapshot.tar.gz.age", "disk/snapshot.tar.gz.age", make([]byte, 16))).To(Succeed())
	restore := &batchv1.Job{}
	Expect(cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: diskRestoreName(app.Name)}, restore)).To(Succeed())
	diskPurge, err := r.diskSnapshotPurgeJob(app)
	Expect(err).NotTo(HaveOccurred())
	return []client.Object{sts, kvProxy, kvBackup, kvPurge, export, expiry, dbPurge, static, staticUpload, staticRestore, backup, restore, diskPurge}
}

// admissionDatastorePurgeLabel names the parent-UID label that identifies a
// datastore's unowned delete-time purge Job, or "" for any other workload.
func admissionDatastorePurgeLabel(workload client.Object) string {
	if _, job := workload.(*batchv1.Job); !job {
		return ""
	}
	for prefix, label := range map[string]string{dbPurgeJobPrefix: execution.LabelDatabaseUID, kvPurgeJobPrefix: execution.LabelKeyValueUID} {
		if strings.HasPrefix(workload.GetName(), prefix) && workload.GetLabels()[label] != "" {
			return label
		}
	}
	return ""
}

func admissionPodTemplate(workload client.Object) *corev1.PodTemplateSpec {
	switch object := workload.(type) {
	case *appsv1.Deployment:
		return &object.Spec.Template
	case *appsv1.StatefulSet:
		return &object.Spec.Template
	case *batchv1.Job:
		return &object.Spec.Template
	case *batchv1.CronJob:
		return &object.Spec.JobTemplate.Spec.Template
	default:
		panic(fmt.Sprintf("unexpected workload type %T", workload))
	}
}

func admissionFreshWorkload(workload client.Object) client.Object {
	fresh := workload.DeepCopyObject().(client.Object)
	fresh.SetUID("")
	fresh.SetResourceVersion("")
	fresh.SetCreationTimestamp(metav1.Time{})
	fresh.SetManagedFields(nil)
	// Job UID selector labels are API defaults, not producer output. A new Job
	// receives new ones; retaining a prior server UID would fail API validation
	// before exercising the admission rule the test intends to check.
	if job, ok := fresh.(*batchv1.Job); ok {
		job.Spec.Selector = nil
		for _, key := range []string{"controller-uid", "batch.kubernetes.io/controller-uid", "job-name", "batch.kubernetes.io/job-name"} {
			delete(job.Spec.Template.Labels, key)
		}
	}
	return fresh
}
