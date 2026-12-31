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
	"slices"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
)

// The rules of build-pod-admission.yaml, by message.
const (
	buildUserRule      = "a Pod of bex-build runs in a Pod user namespace (hostUsers=false), unless every container of it is non-root and adds no capability"
	buildContainerRule = "in a Pod of bex-build only the buildkit container may be powerful, within its pinned capability set and a Pod user namespace; every other container is restricted, with allowPrivilegeEscalation set to false, ALL capabilities dropped and RuntimeDefault seccomp"
	buildMountRule     = "a Pod of bex-build runs as the default or a bex-kpack- ServiceAccount, with no token, and mounts only emptyDir, a non-crown Secret, a projected volume whose every source is a non-crown Secret, or the native builds' ready copy"
	buildReadyCopyRule = "the only image a Pod of bex-build may mount as a volume is the native builds' ready copy, ghcr.io/bex-co/bex-cnb-run by digest, read-only and in the buildkit container alone"
)

// podStep is the container of p, init or not, that is called name.
func podStep(p *corev1.Pod, name string) *corev1.Container {
	GinkgoHelper()
	for _, containers := range [][]corev1.Container{p.Spec.InitContainers, p.Spec.Containers} {
		for i := range containers {
			if containers[i].Name == name {
				return &containers[i]
			}
		}
	}
	Fail("no container " + name)
	return nil
}

var _ = Describe("Build Pod admission", func() {
	It("holds each Pod of bex-build to the limits of a build's Job, as mutation left it", func() {
		const workspace = "tea-00000000000000000000"
		admin, instead := podAdmissionServer("gitops/base/build-pod-admission.yaml", "gitops/base/build-boundary.yaml", "gitops/base/background-priority.yaml")
		create := func(pod *corev1.Pod) string {
			return operatorRefusal(admin.Create(ctx, pod.DeepCopy(), client.DryRunAll))
		}
		bare := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "bare", Namespace: "bex-build"},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "busybox"}}}}
		Eventually(func() string { return create(bare) }, 20*time.Second, 100*time.Millisecond).
			Should(Equal(buildUserRule), "the binding must become active")
		elsewhere := bare.DeepCopy()
		elsewhere.Namespace = metav1.NamespaceDefault
		Expect(create(elsewhere)).To(BeEmpty(), "another namespace's Pod is not judged")

		By("admitting every Pod a build, a publish and kpack create")
		for _, pod := range buildPods(workspace) {
			Expect(create(pod)).To(BeEmpty(), cmp.Or(pod.Name, pod.GenerateName))
		}

		// The three kinds of Pod every change below starts from.
		shapes := admissionBuildJobShapes(build.Options{Repo: "https://github.com/bex-co/hello", Ref: "main", Name: "hello", AppUID: "uid-hello",
			Registry: "zot.bex-registry.svc:5000", Revision: "gen-7", Namespace: "bex-build"})
		readyCopy := slices.IndexFunc(shapes, func(s admissionBuildJobShape) bool { return s.opts.NativeReadyImage != "" })
		native := admissionPod(admissionBuildJob(shapes[readyCopy].opts))
		site := admissionPod(admissionPublishJobShapes("bex-build", workspace)[0].job)
		kpack := kpackBuildPod(kpackAdmissionImage(), false)

		step := func(name string, change func(*corev1.Container)) podChange {
			return func(p *corev1.Pod) { change(podStep(p, name)) }
		}
		adding := func(capability corev1.Capability) func(*corev1.Container) {
			return func(c *corev1.Container) {
				c.SecurityContext.Capabilities.Add = append(c.SecurityContext.Capabilities.Add, capability)
			}
		}
		mounting := func(source corev1.VolumeSource) podChange {
			return func(p *corev1.Pod) {
				p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "another", VolumeSource: source})
			}
		}
		projecting := func(sources ...corev1.VolumeProjection) podChange {
			return mounting(corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: sources}})
		}
		readyMount := func(c *corev1.Container) *corev1.VolumeMount {
			return &c.VolumeMounts[slices.IndexFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == build.NativeReadyVolume })]
		}
		type mutation struct {
			pod    *corev1.Pod
			rule   string
			change podChange
		}
		mutations := map[string]mutation{
			"a build with no user namespace":   {native, buildUserRule, func(p *corev1.Pod) { p.Spec.HostUsers = nil }},
			"a build with the node's users":    {native, buildUserRule, func(p *corev1.Pod) { p.Spec.HostUsers = new(true) }},
			"a publish with no user namespace": {site, buildUserRule, func(p *corev1.Pod) { p.Spec.HostUsers = nil }},
			"kpack's Pod as any user":          {kpack, buildUserRule, func(p *corev1.Pod) { p.Spec.SecurityContext.RunAsNonRoot = nil }},
			"a kpack step as root":             {kpack, buildUserRule, step("build", func(c *corev1.Container) { c.SecurityContext.RunAsNonRoot = new(false) })},
			"a kpack step with a capability":   {kpack, buildUserRule, step("build", adding("NET_RAW"))},

			"BuildKit privileged":                {native, buildContainerRule, step("buildkit", func(c *corev1.Container) { c.SecurityContext.Privileged = new(true) })},
			"BuildKit with /proc unmasked":       {native, buildContainerRule, step("buildkit", func(c *corev1.Container) { c.SecurityContext.ProcMount = new(corev1.UnmaskedProcMount) })},
			"BuildKit with another capability":   {native, buildContainerRule, step("buildkit", adding("SYS_PTRACE"))},
			"BuildKit with every capability":     {native, buildContainerRule, step("buildkit", adding("ALL"))},
			"BuildKit's rights in another step":  {native, buildContainerRule, func(p *corev1.Pod) { podStep(p, "push").SecurityContext = podStep(p, "buildkit").SecurityContext }},
			"a build step reading any file":      {native, buildContainerRule, step("push", adding("DAC_OVERRIDE"))},
			"a publish step with more than that": {site, buildContainerRule, step("upload", adding("CHOWN"))},
			"BuildKit's name in kpack's Pod": {kpack, buildContainerRule, step("build", func(c *corev1.Container) {
				c.Name, c.SecurityContext.AllowPrivilegeEscalation = "buildkit", new(true)
			})},
			"an added init container": {native, buildContainerRule, func(p *corev1.Pod) {
				p.Spec.InitContainers = append(p.Spec.InitContainers, corev1.Container{Name: "added", Image: "busybox"})
			}},

			"another ServiceAccount": {native, buildMountRule, func(p *corev1.Pod) { p.Spec.ServiceAccountName = "another" }},
			"a directory of the node": {native, buildMountRule,
				mounting(corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}})},
			"a claim": {native, buildMountRule,
				mounting(corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "disk"}})},
			"a crown Secret":           {native, buildMountRule, mounting(corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "bex-ca"}})},
			"a projected crown Secret": {native, buildMountRule, projecting(admissionSecretProjection("hello-env"), admissionSecretProjection("bex-kubeconfig"))},
			"a ServiceAccount's token": {native, buildMountRule, func(p *corev1.Pod) {
				p.Spec.ServiceAccountName = "default"
				projecting(corev1.VolumeProjection{ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token"}})(p)
			}},

			"another image":       {native, buildReadyCopyRule, mounting(corev1.VolumeSource{Image: &corev1.ImageVolumeSource{Reference: "zot.bex-registry.svc:5000/another:gen-1"}})},
			"a second ready copy": {native, buildReadyCopyRule, mounting(corev1.VolumeSource{Image: &corev1.ImageVolumeSource{Reference: shapes[readyCopy].opts.NativeReadyImage}})},
			"another image as the ready copy": {native, buildReadyCopyRule, func(p *corev1.Pod) {
				i := slices.IndexFunc(p.Spec.Volumes, func(v corev1.Volume) bool { return v.Image != nil })
				p.Spec.Volumes[i].Image.Reference = "ghcr.io/bex-co/bex-cnb-run:native-ready"
			}},
			"the ready copy writable": {native, buildReadyCopyRule, step("buildkit", func(c *corev1.Container) { readyMount(c).ReadOnly = false })},
			"the ready copy in another step": {native, buildReadyCopyRule, func(p *corev1.Pod) {
				push := podStep(p, "push")
				push.VolumeMounts = append(push.VolumeMounts, *readyMount(podStep(p, "buildkit")))
			}},
		}
		for _, loosened := range admissionLoosenedContainers() {
			mutations["a build step with "+loosened.name] = mutation{native, buildContainerRule, step("push", loosened.change)}
		}
		By("refusing one that mutation takes past a limit")
		var wrong []string
		for name, m := range mutations {
			instead.Store(&m.change)
			got := create(m.pod)
			instead.Store(nil)
			if got != m.rule {
				wrong = append(wrong, fmt.Sprintf("%s: %s", name, cmp.Or(got, "admitted")))
			}
		}

		By("holding a container added to a running Pod to the same limits")
		restricted := execution.RestrictedContainerSecurityContext
		for _, added := range []struct {
			name string
			pod  *corev1.Pod
			rule string
			with *corev1.SecurityContext
		}{
			{"a restricted container in a build", native, "", restricted()},
			{"any other container in a build", native, buildContainerRule, nil},
			{"a privileged container in a build", native, buildContainerRule, &corev1.SecurityContext{Privileged: new(true)}},
			{"a restricted container in kpack's Pod", kpack, "", restricted()},
			{"a container as root in kpack's Pod", kpack, buildUserRule, func() *corev1.SecurityContext {
				root := restricted()
				root.RunAsNonRoot, root.RunAsUser = new(false), new(int64(0))
				return root
			}()},
		} {
			running := added.pod.DeepCopy()
			running.Name, running.GenerateName = "", "running-"
			Expect(admin.Create(ctx, running)).To(Succeed(), added.name)
			running.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{
				Name: "debug", Image: "busybox", SecurityContext: added.with}}}
			if got := operatorRefusal(admin.SubResource("ephemeralcontainers").Update(ctx, running, client.DryRunAll)); got != added.rule {
				wrong = append(wrong, fmt.Sprintf("%s: %s", added.name, cmp.Or(got, "admitted")))
			}
		}
		slices.Sort(wrong)
		Expect(wrong).To(BeEmpty(), "each Pod must be refused by its rule, and a restricted container admitted")
	})
})
