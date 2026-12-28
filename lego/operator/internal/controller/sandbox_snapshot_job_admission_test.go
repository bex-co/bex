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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

const committerDigest = "@sha256:94b11361969bcc2594e143fcd1e8edf3ec9b19df966b53057418db9637b6aae0"

// sandboxSnapshotJob is a Job production's OpenSandbox controller made to save
// a suspended sandbox with Docker's data. That every Job the controller can
// build is admitted is deploy/opensandbox/controller's test, which has its code.
func sandboxSnapshotJob() *batchv1.Job {
	hostPath := func(name, path string, kind *corev1.HostPathType) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: path, Type: kind}}}
	}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "pause-commit-", Namespace: "opensandbox-snapshot"},
		Spec: batchv1.JobSpec{BackoffLimit: new(int32(0)), Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			NodeName:      "bex-sandbox-2rntg-6hhdw",
			Containers: []corev1.Container{{
				Name:    "commit",
				Image:   "ghcr.io/bex-co/opensandbox-controller:image-committer-v0.1.0-bex-freezefirst" + committerDigest,
				Command: []string{"/usr/local/bin/image-committer"},
				Args:    []string{"sbx-0", "tea-00000000000000000000-sandbox", "sandbox:zot.bex-registry.svc:5000/snapshots/tea-00000000000000000000-sandbox/sbx-sandbox:snap-gen2"},
				Env: []corev1.EnvVar{
					{Name: "CONTAINERD_SOCKET", Value: "/var/run/containerd/containerd.sock"},
					{Name: "SNAPSHOT_REGISTRY_INSECURE", Value: "true"},
					{Name: "SNAPSHOT_KEEP_PAUSED", Value: "true"},
					{Name: "SNAPSHOT_FROZEN_MARKER", Value: "/tmp/frozen"},
					{Name: "SNAPSHOT_DEADLINE", Value: "2026-12-26T00:00:00Z"},
					{Name: "SNAPSHOT_DOCKER_DATA", Value: "sandbox:/run/bex/docker-data"},
				},
				ReadinessProbe: &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"test", "-f", "/tmp/frozen"}}}},
				SecurityContext: &corev1.SecurityContext{
					RunAsUser: new(int64(0)), AllowPrivilegeEscalation: new(false),
					Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}, Add: []corev1.Capability{"DAC_READ_SEARCH"}},
				},
				VolumeMounts: []corev1.VolumeMount{
					{Name: "containerd-sock", MountPath: "/var/run/containerd/containerd.sock"},
					{Name: "containerd-fifo", MountPath: "/run/containerd/fifo"},
					{Name: "registry-creds", MountPath: "/var/run/opensandbox/registry", ReadOnly: true},
					{Name: "docker-data", MountPath: "/run/bex/docker-data", ReadOnly: true},
				},
			}},
			Volumes: []corev1.Volume{
				hostPath("containerd-sock", "/run/containerd/containerd.sock", nil),
				hostPath("containerd-fifo", "/run/containerd/fifo", new(corev1.HostPathDirectoryOrCreate)),
				{Name: "registry-creds", VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "bex-snapshot-push"}}},
				hostPath("docker-data", "/var/lib/kubelet/pods/0b5f3a52-6a4c-4c43-9d2a-3a1f6c1f9f10/volumes/kubernetes.io~empty-dir/bex-docker-data", new(corev1.HostPathDirectory)),
			},
			AutomountServiceAccountToken: new(false),
		}}},
	}
}

var _ = Describe("Sandbox snapshot Job admission", func() {
	It("holds the OpenSandbox controller's Jobs to the image committer on a sandbox node", func() {
		admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(admissionEnv.Stop)
		config, err := admissionEnv.Start()
		Expect(err).NotTo(HaveOccurred())
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		for _, object := range yamlObjects("../../../../deploy/gitops/overlays/prod/sandbox-snapshot-job-admission.yaml") {
			// The stricter policy only records on production so far; here it refuses.
			if object.GetKind() == "ValidatingAdmissionPolicyBinding" {
				Expect(unstructured.SetNestedStringSlice(object.Object, []string{"Deny"}, "spec", "validationActions")).To(Succeed())
			}
			Expect(admin.Create(ctx, object)).To(Succeed())
		}
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "opensandbox-snapshot"}})).To(Succeed())
		as := func(user string) client.Client {
			conf := rest.CopyConfig(config)
			// RBAC, which lets the controller write Jobs only here, is not under test.
			conf.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: []string{"system:masters"}}
			c, err := client.New(conf, client.Options{Scheme: admin.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			return c
		}
		controller := as("system:serviceaccount:opensandbox-system:opensandbox-controller-manager")
		create := func(job *batchv1.Job) error { return controller.Create(ctx, job, client.DryRunAll) }

		// A Job of another shape altogether: a privileged Pod on a control-plane
		// node with the node's whole disk.
		foreign := &batchv1.Job{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "foreign-", Namespace: "opensandbox-snapshot"},
			Spec: batchv1.JobSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
				RestartPolicy: corev1.RestartPolicyNever,
				NodeSelector:  map[string]string{"node-role.kubernetes.io/control-plane": ""},
				Tolerations:   []corev1.Toleration{{Operator: corev1.TolerationOpExists}},
				Containers: []corev1.Container{{
					Name: "main", Image: "busybox", SecurityContext: &corev1.SecurityContext{Privileged: new(true)},
					VolumeMounts: []corev1.VolumeMount{{Name: "host", MountPath: "/host"}},
				}},
				Volumes: []corev1.Volume{{Name: "host", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}}}},
			}}},
		}
		Eventually(func() error { return create(foreign.DeepCopy()) }, 20*time.Second, 100*time.Millisecond).
			Should(MatchError(ContainSubstring("bex-sandbox-snapshot-jobs")), "the binding must become active")
		// The runbook's hand-made Jobs are an administrator's.
		Expect(as("admin").Create(ctx, foreign.DeepCopy(), client.DryRunAll)).To(Succeed())

		for _, node := range []string{"bex-sandbox-2rntg-6hhdw", "bex-sandbox-metal-abcde-fghij", "bm-bex-3121194"} {
			job := sandboxSnapshotJob()
			job.Spec.Template.Spec.NodeName = node
			Expect(controller.Create(ctx, job)).To(Succeed(), node)
			job.Annotations = map[string]string{"admission-test": "valid-update"}
			Expect(controller.Update(ctx, job)).To(Succeed(), node)
		}

		const (
			node    = "must be bound to a sandbox node"
			program = "must run the image committer"
			target  = "must name one sandbox"
			mounts  = "may mount only"
			rights  = "may not run privileged"

			sandboxes = "tea-00000000000000000000-sandbox"
			snapshots = "zot.bex-registry.svc:5000/snapshots/"
		)
		type podChange = func(*corev1.PodSpec)
		committer := func(change func(*corev1.Container)) podChange {
			return func(p *corev1.PodSpec) { change(&p.Containers[0]) }
		}
		volume := func(source corev1.VolumeSource) podChange {
			return func(p *corev1.PodSpec) {
				p.Volumes = append(p.Volumes, corev1.Volume{Name: "extra", VolumeSource: source})
			}
		}
		nodePath := func(path string) podChange {
			return volume(corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: path}})
		}
		onNode := func(name string) podChange { return func(p *corev1.PodSpec) { p.NodeName = name } }
		image := func(ref string) podChange { return committer(func(c *corev1.Container) { c.Image = ref }) }
		args := func(args ...string) podChange { return committer(func(c *corev1.Container) { c.Args = args }) }
		probe := func(handler corev1.ProbeHandler) podChange {
			return committer(func(c *corev1.Container) { c.ReadinessProbe = &corev1.Probe{ProbeHandler: handler} })
		}
		dockerData := func(value string) podChange {
			return committer(func(c *corev1.Container) { c.Env[len(c.Env)-1].Value = value })
		}
		for name, change := range map[string]podChange{
			"two containers":           args("sbx-0", sandboxes, "sandbox:"+snapshots+sandboxes+"/sbx-sandbox:snap-gen2", "web:"+snapshots+sandboxes+"/sbx-web:snap-gen2"),
			"an unpause":               args("unpause", "sbx-0", sandboxes, "sandbox"),
			"a stop":                   args("stop", "sbx-0", sandboxes, "sandbox", "web"),
			"no probe":                 committer(func(c *corev1.Container) { c.ReadinessProbe = nil }),
			"no Docker data":           committer(func(c *corev1.Container) { c.Env, c.VolumeMounts = c.Env[:len(c.Env)-1], c.VolumeMounts[:3] }),
			"no push Secret":           committer(func(c *corev1.Container) { c.VolumeMounts = c.VolumeMounts[:2] }),
			"another container's data": dockerData("web:/run/bex/docker-data"),
		} {
			job := sandboxSnapshotJob()
			change(&job.Spec.Template.Spec)
			Expect(create(job)).To(Succeed(), name)
		}
		for name, refused := range map[string]struct {
			change podChange
			rule   string
		}{
			"no node":              {onNode(""), node},
			"a control-plane node": {onNode("bex-control-plane-4sf4g"), node},
			"a platform node":      {onNode("bex-platform-n6n2g-25qjp"), node},
			"a tenant node":        {onNode("bex-tenant-0-gk6gs-57sxk"), node},

			"another image":          {image("ghcr.io/bex-co/bex-operator" + committerDigest), program},
			"another registry":       {image("example.com/ghcr.io/bex-co/opensandbox-controller" + committerDigest), program},
			"an image by tag":        {image("ghcr.io/bex-co/opensandbox-controller:image-committer-v0.1.0-bex-freezefirst"), program},
			"another program":        {committer(func(c *corev1.Container) { c.Command = []string{"/bin/sh", "-c", "id"} }), program},
			"the image's entrypoint": {committer(func(c *corev1.Container) { c.Command = nil }), program},
			"another variable":       {committer(func(c *corev1.Container) { c.Env = append(c.Env, corev1.EnvVar{Name: "PATH", Value: "/tmp"}) }), program},
			"variables from a Secret": {committer(func(c *corev1.Container) {
				c.EnvFrom = []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: "s"}}}}
			}), program},
			"another probe":                               {committer(func(c *corev1.Container) { c.ReadinessProbe.Exec.Command = []string{"id"} }), program},
			"a probe over HTTP":                           {probe(corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{Host: "192.0.2.10", Port: intstr.FromInt32(80)}}), program},
			"a probe over TCP":                            {probe(corev1.ProbeHandler{TCPSocket: &corev1.TCPSocketAction{Host: "192.0.2.10", Port: intstr.FromInt32(80)}}), program},
			"a probe over gRPC":                           {probe(corev1.ProbeHandler{GRPC: &corev1.GRPCAction{Port: 80}}), program},
			"Docker's data from another directory":        {dockerData("sandbox:/var/run/opensandbox/registry"), program},
			"Docker's data from a directory with a colon": {dockerData("sandbox:/var/run/opensandbox/registry/x:/run/bex/docker-data"), program},
			"a liveness probe": {committer(func(c *corev1.Container) {
				c.LivenessProbe = &corev1.Probe{ProbeHandler: corev1.ProbeHandler{Exec: &corev1.ExecAction{Command: []string{"id"}}}}
			}), program},
			"a hook": {committer(func(c *corev1.Container) {
				c.Lifecycle = &corev1.Lifecycle{PostStart: &corev1.LifecycleHandler{Exec: &corev1.ExecAction{Command: []string{"id"}}}}
			}), program},
			"a second container": {func(p *corev1.PodSpec) {
				p.Containers = append(p.Containers, corev1.Container{Name: "second", Image: p.Containers[0].Image})
			}, program},
			"an init container": {func(p *corev1.PodSpec) {
				p.InitContainers = []corev1.Container{{Name: "first", Image: p.Containers[0].Image}}
			}, program},

			"no arguments":                      {args(), target},
			"no image":                          {args("sbx-0", sandboxes), target},
			"another repository":                {args("sbx-0", sandboxes, "sandbox:zot.bex-registry.svc:5000/app:gen-7"), target},
			"another namespace's repository":    {args("sbx-0", sandboxes, "sandbox:"+snapshots+"tea-11111111111111111111-sandbox/sbx-sandbox:snap-gen2"), target},
			"a path out of the repository":      {args("sbx-0", sandboxes, "sandbox:"+snapshots+sandboxes+"/../app:gen-7"), target},
			"another image registry":            {args("sbx-0", sandboxes, "sandbox:registry.example.com/snapshots/"+sandboxes+"/sbx-sandbox:snap-gen2"), target},
			"a second image elsewhere":          {args("sbx-0", sandboxes, "sandbox:"+snapshots+sandboxes+"/sbx-sandbox:snap-gen2", "web:registry.example.com/app:1"), target},
			"a Pod that is no sandbox":          {args("web-0", "monitoring", "web:"+snapshots+"monitoring/web:snap-gen2"), target},
			"stopping a Pod that is no sandbox": {args("stop", "web-0", "monitoring", "web"), target},

			"the node's disk":                          {nodePath("/"), mounts},
			"a directory of the node":                  {nodePath("/etc/kubernetes"), mounts},
			"every Pod's volumes":                      {nodePath("/var/lib/kubelet/pods"), mounts},
			"another volume of a Pod":                  {nodePath("/var/lib/kubelet/pods/0b5f3a52-6a4c-4c43-9d2a-3a1f6c1f9f10/volumes/kubernetes.io~projected/token"), mounts},
			"another Secret":                           {volume(corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "other"}}), mounts},
			"a claim":                                  {volume(corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "c"}}), mounts},
			"a mount over the program":                 {committer(func(c *corev1.Container) { c.VolumeMounts[3].MountPath = "/usr/local/bin" }), mounts},
			"the push Secret at another path":          {committer(func(c *corev1.Container) { c.VolumeMounts[3].Name = "registry-creds" }), mounts},
			"another volume at the push Secret's path": {committer(func(c *corev1.Container) { c.VolumeMounts[2].Name = "docker-data" }), mounts},

			"privileged": {committer(func(c *corev1.Container) {
				c.SecurityContext = &corev1.SecurityContext{Privileged: new(true), Capabilities: c.SecurityContext.Capabilities}
			}), rights},
			"privilege escalation":     {committer(func(c *corev1.Container) { c.SecurityContext.AllowPrivilegeEscalation = nil }), rights},
			"the default capabilities": {committer(func(c *corev1.Container) { c.SecurityContext.Capabilities.Drop = nil }), rights},
			"another capability":       {committer(func(c *corev1.Container) { c.SecurityContext.Capabilities.Add = []corev1.Capability{"SYS_ADMIN"} }), rights},
			"the node's network":       {func(p *corev1.PodSpec) { p.HostNetwork = true }, rights},
			"the node's processes":     {func(p *corev1.PodSpec) { p.HostPID = true }, rights},
			"the node's IPC":           {func(p *corev1.PodSpec) { p.HostIPC = true }, rights},
			"a ServiceAccount":         {func(p *corev1.PodSpec) { p.ServiceAccountName = "other" }, rights},
			"a ServiceAccount token":   {func(p *corev1.PodSpec) { p.AutomountServiceAccountToken = new(true) }, rights},
			"the default token":        {func(p *corev1.PodSpec) { p.AutomountServiceAccountToken = nil }, rights},
			"names of its own": {func(p *corev1.PodSpec) {
				p.HostAliases = []corev1.HostAlias{{IP: "192.0.2.10", Hostnames: []string{"zot.bex-registry.svc"}}}
			}, rights},
			"a DNS server of its own": {func(p *corev1.PodSpec) { p.DNSConfig = &corev1.PodDNSConfig{Nameservers: []string{"192.0.2.10"}} }, rights},
			"a port":                  {committer(func(c *corev1.Container) { c.Ports = []corev1.ContainerPort{{ContainerPort: 80}} }), rights},
			"a port of the node":      {committer(func(c *corev1.Container) { c.Ports = []corev1.ContainerPort{{ContainerPort: 80, HostPort: 80}} }), rights},
		} {
			job := sandboxSnapshotJob()
			refused.change(&job.Spec.Template.Spec)
			Expect(create(job)).To(MatchError(And(ContainSubstring("bex-sandbox-snapshot-jobs"), ContainSubstring(refused.rule))), name)
		}
	})
})
