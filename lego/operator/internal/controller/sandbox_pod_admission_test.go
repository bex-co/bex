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
	"io"
	"os"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	nodev1 "k8s.io/api/node/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// sandboxAdmissionNamespace is the sandbox namespace sandboxPodAdmission makes.
const sandboxAdmissionNamespace = "tea-00000000000000000000-sandbox"

// sandboxPodAdmission starts an API server of its own with the deployed
// bex-sandbox-pods policy and a sandbox namespace, and returns its admin client
// once the policy's binding is active.
func sandboxPodAdmission() client.Client {
	admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
	DeferCleanup(admissionEnv.Stop)
	config, err := admissionEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	data, err := os.ReadFile("../../../../deploy/gitops/base/sandbox-pod-admission.yaml")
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
	Expect(admin.Create(ctx, &nodev1.RuntimeClass{ObjectMeta: metav1.ObjectMeta{Name: "gvisor"}, Handler: "runsc"})).To(Succeed())
	Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: sandboxAdmissionNamespace, Labels: map[string]string{
		"app.bex.co/regime": "sandbox",
	}}})).To(Succeed())
	Expect(admin.Create(ctx, &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: sandboxAdmissionNamespace}})).To(Succeed())

	// The binding takes a moment to apply: wait until a host path is refused.
	hostPath := admissionSandboxPod([]corev1.Volume{{Name: "sfs", VolumeSource: corev1.VolumeSource{
		HostPath: &corev1.HostPathVolumeSource{Path: "/var/lib/bex-sfs"},
	}}}, []corev1.VolumeMount{{Name: "sfs", MountPath: "/data"}}, nil)
	Eventually(func() bool { return deniedBySandboxPods(admin.Create(ctx, hostPath.DeepCopy(), client.DryRunAll)) }, 20*time.Second, 100*time.Millisecond).
		Should(BeTrue(), "a host path must be refused once the binding is active")
	return admin
}

// admissionSandboxPod is a Pod the policy admits in sandboxAdmissionNamespace,
// plus the given volumes and mounts.
func admissionSandboxPod(volumes []corev1.Volume, mounts []corev1.VolumeMount, initMounts []corev1.VolumeMount) *corev1.Pod {
	p := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "sbx-", Namespace: sandboxAdmissionNamespace, Labels: map[string]string{
			"app.bex.co/regime": "sandbox",
		}},
		Spec: corev1.PodSpec{
			RuntimeClassName:             new("gvisor"),
			AutomountServiceAccountToken: new(false),
			NodeSelector:                 map[string]string{"bex.co/pool": "sandbox"},
			Volumes: append([]corev1.Volume{{Name: "opensandbox-bin", VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{},
			}}}, volumes...),
			Containers: []corev1.Container{{
				Name: "sandbox", Image: "busybox",
				VolumeMounts: append([]corev1.VolumeMount{{Name: "opensandbox-bin", MountPath: "/opt/opensandbox"}}, mounts...),
			}},
		},
	}
	if initMounts != nil {
		p.Spec.InitContainers = []corev1.Container{{Name: "execd-installer", Image: "busybox", VolumeMounts: initMounts}}
	}
	return p
}

// deniedBySandboxPods reports whether err is bex-sandbox-pods' refusal.
func deniedBySandboxPods(err error) bool {
	return apierrors.IsForbidden(err) && strings.Contains(err.Error(), "bex-sandbox-pods")
}

// w6/m888 (ADR104 § Shared filesystems): the deployed bex-sandbox-pods policy
// admits a sandbox Pod's own namespace's shared-filesystems claim at one
// shared filesystem's directory, and refuses a host path, an inline NFS
// volume, any other claim, and the claim mounted whole or in an init
// or ephemeral container. Namespaces are per workspace, so a Pod cannot name
// another workspace's store.
var _ = Describe("Sandbox Pod admission volumes", func() {
	It("admits only the namespace's shared-filesystems claim at an sfs- subPath besides local volumes", func() {
		admin := sandboxPodAdmission()
		pod := admissionSandboxPod
		denied := func(p *corev1.Pod) bool { return deniedBySandboxPods(admin.Create(ctx, p, client.DryRunAll)) }

		const sfsID = "sfs-cph1rs3idesc73a2b2mg"
		claim := func(name string) corev1.Volume {
			return corev1.Volume{Name: "sfs", VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: name},
			}}
		}
		sfsMount := []corev1.VolumeMount{{Name: "sfs", MountPath: "/data", SubPath: sfsID}}

		Expect(admin.Create(ctx, pod(nil, nil, nil), client.DryRunAll)).To(Succeed(), "a Pod with only emptyDir volumes")
		Expect(admin.Create(ctx, pod([]corev1.Volume{claim("shared-filesystems")}, sfsMount, nil), client.DryRunAll)).
			To(Succeed(), "the namespace's shared-filesystems claim at an sfs- subPath")

		for name, bad := range map[string]*corev1.Pod{
			"an inline NFS volume naming the store": pod([]corev1.Volume{{Name: "sfs", VolumeSource: corev1.VolumeSource{
				NFS: &corev1.NFSVolumeSource{Server: "sfs-store.bex-sfs", Path: "/tea-11111111111111111111-sandbox"},
			}}}, sfsMount, nil),
			"another claim":                      pod([]corev1.Volume{claim("data")}, sfsMount, nil),
			"the claim mounted whole":            pod([]corev1.Volume{claim("shared-filesystems")}, []corev1.VolumeMount{{Name: "sfs", MountPath: "/data"}}, nil),
			"the claim at a path outside an SFS": pod([]corev1.Volume{claim("shared-filesystems")}, []corev1.VolumeMount{{Name: "sfs", MountPath: "/data", SubPath: "tea-11111111111111111111"}}, nil),
			"the claim through subPathExpr": pod([]corev1.Volume{claim("shared-filesystems")}, []corev1.VolumeMount{{
				Name: "sfs", MountPath: "/data", SubPathExpr: "$(SFS)",
			}}, nil),
			"the claim in an init container": pod([]corev1.Volume{claim("shared-filesystems")}, sfsMount,
				[]corev1.VolumeMount{{Name: "sfs", MountPath: "/data", SubPath: sfsID}}),
		} {
			Expect(denied(bad)).To(BeTrue(), name)
		}

		// Nor does an ephemeral container mount it, at any path.
		live := pod([]corev1.Volume{claim("shared-filesystems")}, sfsMount, nil)
		Expect(admin.Create(ctx, live)).To(Succeed())
		debug := func(mounts ...corev1.VolumeMount) error {
			p := live.DeepCopy()
			p.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{
				Name: "debug", Image: "busybox", VolumeMounts: mounts,
			}}}
			return admin.SubResource("ephemeralcontainers").Update(ctx, p, client.DryRunAll)
		}
		Expect(debug(corev1.VolumeMount{Name: "sfs", MountPath: "/data"})).To(MatchError(ContainSubstring("bex-sandbox-pods")))
		Expect(debug()).To(Succeed(), "an ephemeral container with no mounts")
		Expect(debug(corev1.VolumeMount{Name: "opensandbox-bin", MountPath: "/bin2"})).To(Succeed(), "an ephemeral container with a local volume")
	})
})

// w8-routine/m989 (ADR122 D6 item 8): bex.co/sandbox-https says whether an
// allow-all group sandbox's TCP 443 reaches the credential broker. bex-api
// stamps it as the Pod starts, so the policy admits only its two values, or
// none, and keeps the value a Pod was created with: a Pod relabelled direct
// would leave the broker's redirect, and one relabelled brokered would join it.
var _ = Describe("Sandbox Pod admission labels", func() {
	It("admits bex.co/sandbox-https only as direct, brokered or absent, and never changes it", func() {
		admin := sandboxPodAdmission()
		const key = appv1alpha1.LabelSandboxHTTPS
		labelled := func(value string) *corev1.Pod {
			p := admissionSandboxPod(nil, nil, nil)
			if value != "" {
				p.Labels[key] = value
			}
			return p
		}
		for _, value := range []string{"", appv1alpha1.SandboxHTTPSDirect, appv1alpha1.SandboxHTTPSBrokered} {
			Expect(admin.Create(ctx, labelled(value), client.DryRunAll)).To(Succeed(), "%s=%q at create", key, value)
		}
		for _, value := range []string{"Direct", "passthrough", "true"} {
			Expect(deniedBySandboxPods(admin.Create(ctx, labelled(value), client.DryRunAll))).To(BeTrue(), "%s=%q at create", key, value)
		}

		for _, change := range []struct{ from, to string }{
			{appv1alpha1.SandboxHTTPSBrokered, appv1alpha1.SandboxHTTPSDirect},
			{appv1alpha1.SandboxHTTPSDirect, appv1alpha1.SandboxHTTPSBrokered},
			{"", appv1alpha1.SandboxHTTPSDirect},
			{appv1alpha1.SandboxHTTPSDirect, ""},
		} {
			live := labelled(change.from)
			Expect(admin.Create(ctx, live)).To(Succeed())
			changed := live.DeepCopy()
			if change.to == "" {
				delete(changed.Labels, key)
			} else {
				changed.Labels[key] = change.to
			}
			Expect(deniedBySandboxPods(admin.Update(ctx, changed, client.DryRunAll))).
				To(BeTrue(), "%s changed from %q to %q", key, change.from, change.to)

			// The same Pod's other metadata still changes.
			annotated := live.DeepCopy()
			annotated.Annotations = map[string]string{"bex.co/matrix": "probe"}
			Expect(admin.Update(ctx, annotated, client.DryRunAll)).To(Succeed(), "an annotation on a Pod with %s=%q", key, change.from)
		}
	})
})
