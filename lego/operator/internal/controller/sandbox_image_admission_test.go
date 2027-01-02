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
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("Sandbox Pod admission images", func() {
	It("admits bex's own sandbox images by digest and the namespace's own images, in every container", func() {
		admin := sandboxPodAdmission()
		const (
			commit   = "4d7186650c2c3d0799f2b0e40de6e0d8125840cf"
			registry = "zot.bex-registry.svc:5000/"
			own      = registry + "snapshots/" + sandboxAdmissionNamespace + "/"
			disk     = "0b5f3a52-6a4c-4c43-9d2a-3a1f6c1f9f10-sandbox"
		)
		digest := "@sha256:" + strings.Repeat("a", 64)
		base := "ghcr.io/bex-co/bex-operator:sandbox-base-" + commit + digest
		execd := "ghcr.io/bex-co/bex-operator:sandbox-execd-" + commit + digest

		// pod runs image beside the execd installer, as every sandbox Pod does.
		pod := func(image string) *corev1.Pod {
			p := admissionSandboxPod(nil, nil, []corev1.VolumeMount{{Name: "opensandbox-bin", MountPath: "/opt/opensandbox"}})
			p.Spec.InitContainers[0].Image, p.Spec.Containers[0].Image = execd, image
			return p
		}
		// A Pod from before the policy, with an image it does not admit.
		const unlisted = "docker.io/library/busybox:1.37"
		older := pod(unlisted)
		Expect(admin.Create(ctx, older)).To(Succeed())

		for _, object := range yamlObjects("../../../../deploy/gitops/overlays/prod/sandbox-image-admission.yaml") {
			if object.GetKind() == "ValidatingAdmissionPolicyBinding" {
				// What the rule refuses, also while production only records it.
				Expect(unstructured.SetNestedStringSlice(object.Object, []string{"Deny"}, "spec", "validationActions")).To(Succeed())
			}
			Expect(admin.Create(ctx, object)).To(Succeed())
		}
		refused := MatchError(ContainSubstring("bex-sandbox-images"))
		create := func(p *corev1.Pod) error { return admin.Create(ctx, p, client.DryRunAll) }
		Eventually(func() error { return create(pod(unlisted)) }, 20*time.Second, 100*time.Millisecond).
			Should(refused, "the binding must become active")

		live := pod(base)
		Expect(admin.Create(ctx, live)).To(Succeed())
		// offers puts image in each place a Pod can name one.
		offers := map[string]func(image string) error{
			"the sandbox container": func(image string) error { return create(pod(image)) },
			"an init container": func(image string) error {
				p := pod(base)
				p.Spec.InitContainers[0].Image = image
				return create(p)
			},
			"an ephemeral container": func(image string) error {
				p := live.DeepCopy()
				p.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{
					Name: "debug", Image: image,
				}}}
				return admin.SubResource("ephemeralcontainers").Update(ctx, p, client.DryRunAll)
			},
			"a changed container": func(image string) error {
				p := live.DeepCopy()
				p.Spec.Containers[0].Image = image
				return admin.Update(ctx, p, client.DryRunAll)
			},
		}
		for place, offer := range offers {
			for name, image := range map[string]string{
				"the base image":                        base,
				"the agent image":                       "ghcr.io/bex-co/bex-agent-sandbox" + digest,
				"the execd image":                       execd,
				"an imported image":                     own + "images/sbb-cph1rs3idesc73a2b2mg" + digest,
				"a repository environment build":        own + "images/arb-cph1rs3idesc73a2b2mg" + digest,
				"a stopped agent turn's image":          own + "images/ari-cph1rs3idesc73a2b2mg" + digest,
				"a snapshot":                            own + "snapshots/snp-cph1rs3idesc73a2b2mg" + digest,
				"a suspended disk":                      own + disk + ":snap-gen2" + digest,
				"a suspended disk, by its tag alone":    own + disk + ":snap-gen2",
				"a snapshot's source, by its tag alone": own + disk + ":snap-f67ab73fdb134a0bb1972cefaa7ddae2",
			} {
				Expect(offer(image)).To(Succeed(), "%s in %s", name, place)
			}
			for name, image := range map[string]string{
				"an address":                                "10.96.0.1:443/x/y:1",
				"another registry":                          "registry.example/bex-co/bex-operator" + digest,
				"no registry":                               "busybox" + digest,
				"another organization":                      "ghcr.io/other/bex-operator" + digest,
				"another repository of bex's":               "ghcr.io/bex-co/opensandbox-controller" + digest,
				"a repository that begins like bex's":       "ghcr.io/bex-co/bex-operator-x" + digest,
				"a path that ends like bex's":               "registry.example/ghcr.io/bex-co/bex-operator" + digest,
				"more than a digest":                        base + "0",
				"bex's image by its tag alone":              "ghcr.io/bex-co/bex-operator:sandbox-base-" + commit,
				"another workspace's image":                 registry + "snapshots/tea-11111111111111111111-sandbox/images/sbb-cph1rs3idesc73a2b2mg" + digest,
				"a namespace that begins like the Pod's":    registry + "snapshots/" + sandboxAdmissionNamespace + "-x/disk" + digest,
				"another workspace's image by a climb":      own + "../tea-11111111111111111111-sandbox/disk" + digest,
				"a climb from an image of its own":          own + "disk/../../tea-11111111111111111111-sandbox/disk" + digest,
				"a service's image in the sandbox registry": registry + sandboxAdmissionWorkspace + "/app" + digest,
				"the namespace's path at another port":      "zot.bex-registry.svc:443/snapshots/" + sandboxAdmissionNamespace + "/disk" + digest,
				"the namespace's path in another registry":  "registry.example/snapshots/" + sandboxAdmissionNamespace + "/disk" + digest,
				"a path that ends like the namespace's":     "registry.example/" + own + "disk" + digest,
			} {
				Expect(offer(image)).To(refused, "%s in %s", name, place)
			}
		}

		By("keeping the images a Pod already has")
		annotated := older.DeepCopy()
		annotated.Annotations = map[string]string{"bex.co/matrix": "probe"}
		Expect(admin.Update(ctx, annotated, client.DryRunAll)).To(Succeed(), "an annotation")
		changed := older.DeepCopy()
		changed.Spec.Containers[0].Image = base
		Expect(admin.Update(ctx, changed, client.DryRunAll)).To(Succeed(), "to an image the policy admits")
		changed.Spec.Containers[0].Image = "docker.io/library/busybox:1.36"
		Expect(admin.Update(ctx, changed, client.DryRunAll)).To(refused, "to another the policy does not")

		By("leaving other namespaces alone")
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: sandboxAdmissionWorkspace}})).To(Succeed())
		Expect(admin.Create(ctx, &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: sandboxAdmissionWorkspace}})).To(Succeed())
		service := pod(unlisted)
		service.Namespace = sandboxAdmissionWorkspace
		Expect(create(service)).To(Succeed())
	})
})
