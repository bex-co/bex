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
	"maps"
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

// sandboxAdmissionNamespace is the sandbox namespace sandboxPodAdmission makes,
// labelled as sandboxAdmissionWorkspace's.
const (
	sandboxAdmissionWorkspace = "tea-00000000000000000000"
	sandboxAdmissionNamespace = sandboxAdmissionWorkspace + "-sandbox"
)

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
	for class, handler := range map[string]string{"gvisor": "runsc", "gvisor-docker": "runsc-docker"} {
		Expect(admin.Create(ctx, &nodev1.RuntimeClass{ObjectMeta: metav1.ObjectMeta{Name: class}, Handler: handler})).To(Succeed())
	}
	Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: sandboxAdmissionNamespace, Labels: map[string]string{
		"app.bex.co/regime": "sandbox", appv1alpha1.LabelWorkspace: sandboxAdmissionWorkspace,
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

	// Each label may be absent: a sandbox created before one existed resumes
	// without it.
	It("holds a new Pod to its namespace's workspace and to the sandbox id, egress and execd values bex stamps, with no id or egress on an agent session", func() {
		admin := sandboxPodAdmission()
		const (
			workspace = "bex.co/workspace"
			group     = appv1alpha1.LabelSandboxGroup
			id        = appv1alpha1.LabelSandboxID
			session   = appv1alpha1.LabelAgentSession
			egress    = appv1alpha1.LabelSandboxEgress
			execd     = "bex.co/execd"
			sandboxID = "sbx-cph1rs3idesc73a2b2mg"
			sessionID = "ags-cph1rs3idesc73a2b2mg"
		)
		offer := func(labels map[string]string) error {
			p := admissionSandboxPod(nil, nil, nil)
			maps.Copy(p.Labels, labels)
			return admin.Create(ctx, p, client.DryRunAll)
		}
		with := func(base map[string]string, key, value string) map[string]string {
			labels := maps.Clone(base)
			labels[key] = value
			return labels
		}
		sandbox := map[string]string{
			workspace: sandboxAdmissionWorkspace, id: sandboxID, group: "sbg-cph1rs3idesc73a2b2mg",
			egress: appv1alpha1.SandboxEgressAllowAll, execd: "none",
		}
		agent := map[string]string{workspace: sandboxAdmissionWorkspace, session: sessionID, execd: "none"}

		for name, labels := range map[string]map[string]string{
			"a sandbox":                      sandbox,
			"an allow-list sandbox":          with(sandbox, egress, appv1alpha1.SandboxEgressAllowList),
			"a deny-all sandbox":             with(sandbox, egress, appv1alpha1.SandboxEgressDenyAll),
			"an agent session":               agent,
			"a repository environment build": with(agent, session, "arb-cph1rs3idesc73a2b2mg"),
			"a Pod with none of the labels":  {},
		} {
			Expect(offer(labels)).To(Succeed(), name)
		}
		for key := range sandbox {
			older := maps.Clone(sandbox)
			delete(older, key)
			Expect(offer(older)).To(Succeed(), "a sandbox without %s", key)
		}

		var admitted []string
		for name, labels := range map[string]map[string]string{
			"another workspace's sandbox":           with(sandbox, workspace, "tea-11111111111111111111"),
			"another workspace's agent session":     with(agent, workspace, "tea-11111111111111111111"),
			"a sandbox id that is no id":            with(sandbox, id, "bogus"),
			"a sandbox id with more after it":       with(sandbox, id, sandboxID+"0"),
			"another kind's id as the sandbox id":   with(sandbox, id, sessionID),
			"an unknown egress":                     with(sandbox, egress, "bogus"),
			"an unknown execd":                      with(sandbox, execd, "bogus"),
			"an agent session with a sandbox id":    with(agent, id, sandboxID),
			"an agent session with an egress":       with(agent, egress, appv1alpha1.SandboxEgressAllowAll),
			"a sandbox with an empty agent session": with(map[string]string{id: sandboxID}, session, ""),
			"an egress with an empty agent session": with(map[string]string{egress: appv1alpha1.SandboxEgressDenyAll}, session, ""),
		} {
			if !deniedBySandboxPods(offer(labels)) {
				admitted = append(admitted, name)
			}
		}
		Expect(admitted).To(BeEmpty(), "Pods the policy must refuse at create")
	})

	// bex-api stamps an agent session's repository and branch digests
	// (agentsession.BindingLabels), none for a session without a repository,
	// and the turn it dispatches as it creates the sandbox, and the Pod keeps
	// them for life: another turn's Pod is another create.
	It("keeps the repository, branch and dispatch turn labels an agent session's Pod was created with", func() {
		admin := sandboxPodAdmission()
		keys := []string{"bex.co/agent-repository", "bex.co/agent-branch", "bex.co/agent-dispatch-turn"}
		sessionPod := func(labels map[string]string) *corev1.Pod {
			p := admissionSandboxPod(nil, nil, nil)
			p.Labels[appv1alpha1.LabelAgentSession] = "ags-cph1rs3idesc73a2b2mg"
			maps.Copy(p.Labels, labels)
			Expect(admin.Create(ctx, p)).To(Succeed(), "an agent session's Pod with %v", labels)
			return p
		}
		bound := sessionPod(map[string]string{keys[0]: "repository-digest", keys[1]: "branch-digest", keys[2]: "1"})
		unbound := sessionPod(nil)
		for _, key := range keys {
			for name, c := range map[string]struct {
				live   *corev1.Pod
				change func(map[string]string)
			}{
				"changed": {bound, func(labels map[string]string) { labels[key] = "another-digest" }},
				"removed": {bound, func(labels map[string]string) { delete(labels, key) }},
				"added":   {unbound, func(labels map[string]string) { labels[key] = "another-digest" }},
			} {
				p := c.live.DeepCopy()
				c.change(p.Labels)
				Expect(deniedBySandboxPods(admin.Update(ctx, p, client.DryRunAll))).To(BeTrue(), "%s %s", key, name)
			}
		}
		for _, live := range []*corev1.Pod{bound, unbound} {
			p := live.DeepCopy()
			p.Annotations = map[string]string{"bex.co/matrix": "probe"}
			Expect(admin.Update(ctx, p, client.DryRunAll)).To(Succeed(), "an annotation on a Pod labelled %v", live.Labels)
		}
	})
})

// bex-sandbox-pods keeps Secrets out of a sandbox Pod's volumes and out of the
// environment of its containers, init and ephemeral ones included, and holds
// the Pod to its namespace's default ServiceAccount with no token of it in a
// volume. The kubelet's imagePullSecrets, ConfigMaps and the downward API stay.
var _ = Describe("Sandbox Pod admission credentials", func() {
	It("admits the Pods sandboxes and agent sessions run as, and no Secret or ServiceAccount token in them", func() {
		admin := sandboxPodAdmission()
		offer := func(p *corev1.Pod) error { return admin.Create(ctx, p, client.DryRunAll) }
		settings := corev1.LocalObjectReference{Name: "settings"}
		secret := corev1.LocalObjectReference{Name: "a-secret"}
		projecting := func(sources ...corev1.VolumeProjection) corev1.VolumeSource {
			return corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: append(admissionPlainProjections(), sources...)}}
		}

		// A Pod with every source a sandbox may use, in each of its containers.
		sandboxPod := func(class string) *corev1.Pod {
			volumes := []corev1.Volume{
				{Name: "settings", VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: settings}}},
				{Name: "projected", VolumeSource: projecting()},
				{Name: "sfs", VolumeSource: corev1.VolumeSource{
					PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "shared-filesystems"},
				}},
			}
			p := admissionSandboxPod(volumes,
				[]corev1.VolumeMount{{Name: "sfs", MountPath: "/data", SubPath: "sfs-cph1rs3idesc73a2b2mg"}, {Name: "projected", MountPath: "/projected"}},
				[]corev1.VolumeMount{{Name: "opensandbox-bin", MountPath: "/opt/opensandbox"}})
			p.Spec.RuntimeClassName = &class
			p.Spec.ImagePullSecrets = []corev1.LocalObjectReference{secret}
			p.Spec.ServiceAccountName = "default" // as the API server's ServiceAccount admission sets it
			for _, c := range []*corev1.Container{&p.Spec.InitContainers[0], &p.Spec.Containers[0]} {
				c.EnvFrom = []corev1.EnvFromSource{{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: settings}}}
				c.Env = []corev1.EnvVar{
					{Name: "PLAIN", Value: "value"},
					{Name: "SETTING", ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: settings, Key: "key"}}},
				}
			}
			return p
		}
		credentialVolumes := map[string]corev1.VolumeSource{
			"a Secret volume":                  {Secret: &corev1.SecretVolumeSource{SecretName: secret.Name}},
			"a projected Secret":               projecting(admissionSecretProjection(secret.Name)),
			"a projected ServiceAccount token": projecting(corev1.VolumeProjection{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token"}}),
		}
		secretEnvironments := map[string]func(*corev1.Container){
			"envFrom a Secret": func(c *corev1.Container) {
				c.EnvFrom = append(c.EnvFrom, corev1.EnvFromSource{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: secret}})
			},
			"a variable from a Secret's key": func(c *corev1.Container) {
				c.Env = append(c.Env, corev1.EnvVar{Name: "VALUE", ValueFrom: &corev1.EnvVarSource{
					SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: secret, Key: "key"},
				}})
			},
		}

		for _, class := range []string{"gvisor", "gvisor-docker"} {
			Expect(offer(sandboxPod(class))).To(Succeed(), "a sandbox on %s", class)
			session := sandboxPod(class)
			session.Labels[appv1alpha1.LabelAgentSession] = "ags-cph1rs3idesc73a2b2mg"
			Expect(offer(session)).To(Succeed(), "an agent session on %s", class)

			// A volume belongs to the Pod: refused there, no container mounts it.
			for name, source := range credentialVolumes {
				p := sandboxPod(class)
				p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "extra", VolumeSource: source})
				Expect(deniedBySandboxPods(offer(p))).To(BeTrue(), "%s on %s", name, class)
			}

			unnamed := sandboxPod(class)
			unnamed.Spec.ServiceAccountName = ""
			Expect(offer(unnamed)).To(Succeed(), "no ServiceAccount named on %s", class)
			other := sandboxPod(class)
			other.Spec.ServiceAccountName = "another"
			Expect(deniedBySandboxPods(offer(other))).To(BeTrue(), "another ServiceAccount on %s", class)

			live := sandboxPod(class)
			Expect(admin.Create(ctx, live)).To(Succeed())
			debug := func(c corev1.Container) error {
				p := live.DeepCopy()
				p.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon(c)}}
				return admin.SubResource("ephemeralcontainers").Update(ctx, p, client.DryRunAll)
			}
			ephemeral := func() corev1.Container {
				c := *live.Spec.Containers[0].DeepCopy()
				c.Name, c.VolumeMounts = "debug", nil
				return c
			}
			Expect(debug(ephemeral())).To(Succeed(), "an ephemeral container without a Secret on %s", class)
			for name, add := range secretEnvironments {
				p := sandboxPod(class)
				add(&p.Spec.Containers[0])
				Expect(deniedBySandboxPods(offer(p))).To(BeTrue(), "%s in the sandbox container on %s", name, class)

				p = sandboxPod(class)
				add(&p.Spec.InitContainers[0])
				Expect(deniedBySandboxPods(offer(p))).To(BeTrue(), "%s in an init container on %s", name, class)

				c := ephemeral()
				add(&c)
				Expect(deniedBySandboxPods(debug(c))).To(BeTrue(), "%s in an ephemeral container on %s", name, class)
			}
		}
	})
})
