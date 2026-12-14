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
	"regexp"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	nodev1 "k8s.io/api/node/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// w9/m1116 (ADR104 D6): a sandbox namespace may enforce Pod Security
// `privileged` because bex-sandbox-pods is its floor. In such a namespace the
// deployed policy admits a Docker sandbox (SYS_ADMIN and NET_ADMIN on the
// sandbox container of a Pod on the Docker RuntimeClass, an emptyDir at
// /var/lib/docker) and refuses everything else today's baseline namespace
// refuses. Each baseline case is offered to both namespaces: Pod Security
// refuses it in the baseline one, so the case is a real baseline check, and
// the policy refuses it in the privileged one.
var _ = Describe("Sandbox Pod admission: the baseline floor and Docker", func() {
	It("admits Docker's capabilities only on the Docker class and keeps every baseline refusal", func() {
		admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(admissionEnv.Stop)
		config, err := admissionEnv.Start()
		Expect(err).NotTo(HaveOccurred())
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())

		const policyPath = "../../../../deploy/gitops/base/sandbox-pod-admission.yaml"
		data, err := os.ReadFile(policyPath)
		Expect(err).NotTo(HaveOccurred())
		// The class is the policy's parameter (t003 may rename it).
		match := regexp.MustCompile(`name: dockerRuntimeClass\n\s+expression: "'([a-z0-9-]+)'"`).FindSubmatch(data)
		Expect(match).NotTo(BeNil(), "the policy names its Docker RuntimeClass in variables.dockerRuntimeClass")
		dockerClass := string(match[1])
		Expect(dockerClass).NotTo(Equal("gvisor"))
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
		for class, handler := range map[string]string{"gvisor": "runsc", dockerClass: "runsc-docker", "runc": "runc"} {
			Expect(admin.Create(ctx, &nodev1.RuntimeClass{ObjectMeta: metav1.ObjectMeta{Name: class}, Handler: handler})).To(Succeed())
		}
		namespace := func(name, enforce string) string {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{
				"app.bex.co/regime":                          "sandbox",
				"pod-security.kubernetes.io/enforce":         enforce,
				"pod-security.kubernetes.io/enforce-version": "latest",
				"pod-security.kubernetes.io/warn":            "restricted",
				"pod-security.kubernetes.io/warn-version":    "latest",
				"pod-security.kubernetes.io/audit":           "restricted",
				"pod-security.kubernetes.io/audit-version":   "latest",
			}}})).To(Succeed())
			Expect(admin.Create(ctx, &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: name}})).To(Succeed())
			return name
		}
		privileged := namespace("tea-00000000000000000001-sandbox", "privileged")
		baseline := namespace("tea-00000000000000000002-sandbox", "baseline")

		// Today's sandbox Pod, as the OpenSandbox server and the template build it.
		sandboxPod := func(ns string) *corev1.Pod {
			return &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{GenerateName: "sbx-", Namespace: ns, Labels: map[string]string{
					"app.bex.co/regime": "sandbox",
				}},
				Spec: corev1.PodSpec{
					RuntimeClassName:             new("gvisor"),
					AutomountServiceAccountToken: new(false),
					NodeSelector:                 map[string]string{"bex.co/pool": "sandbox"},
					Volumes: []corev1.Volume{{Name: "opensandbox-bin", VolumeSource: corev1.VolumeSource{
						EmptyDir: &corev1.EmptyDirVolumeSource{},
					}}},
					InitContainers: []corev1.Container{{
						Name: "execd-installer", Image: "execd",
						VolumeMounts: []corev1.VolumeMount{{Name: "opensandbox-bin", MountPath: "/opt/opensandbox"}},
					}},
					Containers: []corev1.Container{{
						Name: "sandbox", Image: "busybox",
						VolumeMounts: []corev1.VolumeMount{{Name: "opensandbox-bin", MountPath: "/opt/opensandbox"}},
					}},
				},
			}
		}
		dockerCaps := func(c *corev1.Container, extra ...corev1.Capability) {
			c.SecurityContext = &corev1.SecurityContext{Capabilities: &corev1.Capabilities{
				Add: append([]corev1.Capability{"SYS_ADMIN", "NET_ADMIN"}, extra...),
			}}
		}
		// The Pod patches/server-sandbox-docker.py renders on the Docker class.
		dockerPod := func(ns string) *corev1.Pod {
			p := sandboxPod(ns)
			p.Spec.RuntimeClassName = new(dockerClass)
			p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "bex-docker-data", VolumeSource: corev1.VolumeSource{
				EmptyDir: &corev1.EmptyDirVolumeSource{Medium: corev1.StorageMediumMemory},
			}})
			sandbox := &p.Spec.Containers[0]
			sandbox.VolumeMounts = append(sandbox.VolumeMounts, corev1.VolumeMount{Name: "bex-docker-data", MountPath: "/var/lib/docker"})
			dockerCaps(sandbox)
			return p
		}
		with := func(p *corev1.Pod, change func(*corev1.Pod)) *corev1.Pod { change(p); return p }
		offer := func(p *corev1.Pod) error { return admin.Create(ctx, p, client.DryRunAll) }
		byPolicy := func(err error) bool {
			return apierrors.IsForbidden(err) && strings.Contains(err.Error(), "bex-sandbox-pods")
		}
		byPodSecurity := func(err error) bool {
			return apierrors.IsForbidden(err) && strings.Contains(err.Error(), "violates PodSecurity")
		}

		// The binding takes a moment to apply.
		Eventually(func() bool {
			return byPolicy(offer(with(dockerPod(privileged), func(p *corev1.Pod) { p.Spec.RuntimeClassName = new("gvisor") })))
		}, 20*time.Second, 100*time.Millisecond).Should(BeTrue(), "Docker's capabilities on the gvisor class must be refused once the binding is active")

		Expect(offer(dockerPod(privileged))).To(Succeed(), "a Docker sandbox in a privileged sandbox namespace")
		Expect(offer(sandboxPod(privileged))).To(Succeed(), "today's sandbox Pod in a privileged sandbox namespace")
		Expect(offer(sandboxPod(baseline))).To(Succeed(), "today's sandbox Pod in a baseline sandbox namespace")
		Expect(byPodSecurity(offer(dockerPod(baseline)))).To(BeTrue(), "a baseline namespace refuses Docker's capabilities itself")

		// The Docker exception is exactly two capabilities, on one container,
		// on one class; the bex placement rules still hold.
		for name, bad := range map[string]func(*corev1.Pod){
			"the Docker Pod on the gvisor class": func(p *corev1.Pod) { p.Spec.RuntimeClassName = new("gvisor") },
			"the Docker Pod on runc":             func(p *corev1.Pod) { p.Spec.RuntimeClassName = new("runc") },
			"the Docker Pod with no class":       func(p *corev1.Pod) { p.Spec.RuntimeClassName = nil },
			"NET_RAW as well":                    func(p *corev1.Pod) { dockerCaps(&p.Spec.Containers[0], "NET_RAW") },
			"SYS_PTRACE as well":                 func(p *corev1.Pod) { dockerCaps(&p.Spec.Containers[0], "SYS_PTRACE") },
			"Docker's capabilities on the init container": func(p *corev1.Pod) {
				dockerCaps(&p.Spec.InitContainers[0])
			},
			"Docker's capabilities on a second container": func(p *corev1.Pod) {
				side := corev1.Container{Name: "side", Image: "busybox"}
				dockerCaps(&side)
				p.Spec.Containers = append(p.Spec.Containers, side)
			},
			"privileged on the Docker class": func(p *corev1.Pod) {
				p.Spec.Containers[0].SecurityContext.Privileged = new(true)
			},
			"a host path at /var/lib/docker": func(p *corev1.Pod) {
				p.Spec.Volumes[1].VolumeSource = corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/var/lib/docker"}}
			},
			"no automountServiceAccountToken: false": func(p *corev1.Pod) { p.Spec.AutomountServiceAccountToken = nil },
			"no sandbox pool nodeSelector":           func(p *corev1.Pod) { p.Spec.NodeSelector = nil },
			"hostNetwork on the Docker class":        func(p *corev1.Pod) { p.Spec.HostNetwork = true },
			"hostPID on the Docker class":            func(p *corev1.Pod) { p.Spec.HostPID = true },
		} {
			Expect(byPolicy(offer(with(dockerPod(privileged), bad)))).To(BeTrue(), name)
		}

		// Every baseline check, on today's Pod: Pod Security refuses each in the
		// baseline namespace, and the policy in the privileged one.
		sc := func(p *corev1.Pod) *corev1.SecurityContext {
			c := &p.Spec.Containers[0]
			if c.SecurityContext == nil {
				c.SecurityContext = &corev1.SecurityContext{}
			}
			return c.SecurityContext
		}
		podSC := func(p *corev1.Pod) *corev1.PodSecurityContext {
			if p.Spec.SecurityContext == nil {
				p.Spec.SecurityContext = &corev1.PodSecurityContext{}
			}
			return p.Spec.SecurityContext
		}
		for name, bad := range map[string]func(*corev1.Pod){
			"a privileged container": func(p *corev1.Pod) { sc(p).Privileged = new(true) },
			"a privileged init container": func(p *corev1.Pod) {
				p.Spec.InitContainers[0].SecurityContext = &corev1.SecurityContext{Privileged: new(true)}
			},
			"SYS_ADMIN": func(p *corev1.Pod) {
				sc(p).Capabilities = &corev1.Capabilities{Add: []corev1.Capability{"SYS_ADMIN"}}
			},
			"NET_RAW on the init container": func(p *corev1.Pod) {
				p.Spec.InitContainers[0].SecurityContext = &corev1.SecurityContext{
					Capabilities: &corev1.Capabilities{Add: []corev1.Capability{"NET_RAW"}},
				}
			},
			"hostNetwork": func(p *corev1.Pod) { p.Spec.HostNetwork = true },
			"hostPID":     func(p *corev1.Pod) { p.Spec.HostPID = true },
			"hostIPC":     func(p *corev1.Pod) { p.Spec.HostIPC = true },
			"a host path": func(p *corev1.Pod) {
				p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "host", VolumeSource: corev1.VolumeSource{
					HostPath: &corev1.HostPathVolumeSource{Path: "/"},
				}})
			},
			"a host port": func(p *corev1.Pod) {
				p.Spec.Containers[0].Ports = []corev1.ContainerPort{{ContainerPort: 8080, HostPort: 8080}}
			},
			"Unconfined seccomp on the container": func(p *corev1.Pod) {
				sc(p).SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined}
			},
			"Unconfined seccomp on the Pod": func(p *corev1.Pod) {
				podSC(p).SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined}
			},
			"Unconfined AppArmor on the container": func(p *corev1.Pod) {
				sc(p).AppArmorProfile = &corev1.AppArmorProfile{Type: corev1.AppArmorProfileTypeUnconfined}
			},
			"Unconfined AppArmor on the Pod": func(p *corev1.Pod) {
				podSC(p).AppArmorProfile = &corev1.AppArmorProfile{Type: corev1.AppArmorProfileTypeUnconfined}
			},
			"an unconfined AppArmor annotation": func(p *corev1.Pod) {
				p.Annotations = map[string]string{"container.apparmor.security.beta.kubernetes.io/sandbox": "unconfined"}
			},
			"an SELinux type": func(p *corev1.Pod) { sc(p).SELinuxOptions = &corev1.SELinuxOptions{Type: "spc_t"} },
			"an SELinux user": func(p *corev1.Pod) { sc(p).SELinuxOptions = &corev1.SELinuxOptions{User: "system_u"} },
			"an SELinux role on the Pod": func(p *corev1.Pod) {
				podSC(p).SELinuxOptions = &corev1.SELinuxOptions{Role: "system_r"}
			},
			"an unsafe sysctl": func(p *corev1.Pod) {
				podSC(p).Sysctls = []corev1.Sysctl{{Name: "kernel.msgmax", Value: "65536"}}
			},
			"a probe at another host": func(p *corev1.Pod) {
				p.Spec.Containers[0].ReadinessProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{
					HTTPGet: &corev1.HTTPGetAction{Host: "10.0.0.1", Port: intstr.FromInt32(80)},
				}}
			},
			"a TCP probe at another host": func(p *corev1.Pod) {
				p.Spec.Containers[0].LivenessProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{
					TCPSocket: &corev1.TCPSocketAction{Host: "10.0.0.1", Port: intstr.FromInt32(80)},
				}}
			},
			"a lifecycle hook at another host": func(p *corev1.Pod) {
				p.Spec.Containers[0].Lifecycle = &corev1.Lifecycle{PreStop: &corev1.LifecycleHandler{
					HTTPGet: &corev1.HTTPGetAction{Host: "10.0.0.1", Port: intstr.FromInt32(80)},
				}}
			},
		} {
			Expect(byPodSecurity(offer(with(sandboxPod(baseline), bad)))).To(BeTrue(), "Pod Security baseline refuses %s", name)
			Expect(byPolicy(offer(with(sandboxPod(privileged), bad)))).To(BeTrue(), "bex-sandbox-pods refuses %s", name)
		}
		// What baseline admits, the floor admits too.
		for name, fine := range map[string]func(*corev1.Pod){
			"baseline's capabilities": func(p *corev1.Pod) {
				sc(p).Capabilities = &corev1.Capabilities{Add: []corev1.Capability{"CHOWN", "SETUID", "NET_BIND_SERVICE"}}
			},
			"RuntimeDefault seccomp and AppArmor": func(p *corev1.Pod) {
				sc(p).SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}
				podSC(p).AppArmorProfile = &corev1.AppArmorProfile{Type: corev1.AppArmorProfileTypeRuntimeDefault}
			},
			"a safe sysctl": func(p *corev1.Pod) {
				podSC(p).Sysctls = []corev1.Sysctl{{Name: "net.ipv4.ip_unprivileged_port_start", Value: "0"}}
			},
			"an allowed SELinux type": func(p *corev1.Pod) { sc(p).SELinuxOptions = &corev1.SELinuxOptions{Type: "container_t"} },
		} {
			Expect(offer(with(sandboxPod(baseline), fine))).To(Succeed(), "Pod Security baseline admits %s", name)
			Expect(offer(with(sandboxPod(privileged), fine))).To(Succeed(), "bex-sandbox-pods admits %s", name)
		}

		// An ephemeral container is held to the floor too, and never gets
		// Docker's capabilities.
		pod := dockerPod(privileged)
		Expect(admin.Create(ctx, pod)).To(Succeed())
		debug := func(security *corev1.SecurityContext) error {
			p := &corev1.Pod{}
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(pod), p)).To(Succeed())
			p.Spec.EphemeralContainers = append(p.Spec.EphemeralContainers, corev1.EphemeralContainer{
				EphemeralContainerCommon: corev1.EphemeralContainerCommon{Name: "debug", Image: "busybox", SecurityContext: security},
			})
			return admin.SubResource("ephemeralcontainers").Update(ctx, p, client.DryRunAll)
		}
		Expect(byPolicy(debug(&corev1.SecurityContext{Privileged: new(true)}))).To(BeTrue(), "a privileged ephemeral container")
		Expect(byPolicy(debug(&corev1.SecurityContext{Capabilities: &corev1.Capabilities{
			Add: []corev1.Capability{"SYS_ADMIN"},
		}}))).To(BeTrue(), "Docker's capabilities on an ephemeral container")
		Expect(debug(nil)).To(Succeed(), "a plain ephemeral container")
	})
})
