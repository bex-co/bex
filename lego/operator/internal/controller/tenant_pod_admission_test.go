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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	ctrlwebhook "sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/webhook"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The rules of tenant-pod-admission.yaml, by message.
const (
	podHostRule     = "a Pod here shares nothing with its node: no host namespace, port or path, no privileged container, no capability beyond the baseline set outside a Pod user namespace, and no node named at creation"
	podVolumeRule   = "a Pod here mounts only emptyDir, Secret, ConfigMap, projected, downward API, PersistentVolumeClaim and image volumes, and no CSI volume but managed-oidc.csi.bex.co's, read-only"
	podPriorityRule = "a Pod here runs under no priority class, or under bex-datastore or bex-background"
	podPoolRule     = "a Pod here runs on the tenant pools: it may tolerate only the serving, build-only and overflow pools' taints and Kubernetes' node conditions"
)

// admissionPod is the Pod a workload's controller makes from its template; a
// StatefulSet's mounts its claims.
func admissionPod(workload client.Object) *corev1.Pod {
	template := admissionPodTemplate(workload).DeepCopy()
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{GenerateName: workload.GetName() + "-", Namespace: workload.GetNamespace(),
		Labels: template.Labels, Annotations: template.Annotations}, Spec: template.Spec}
	if set, ok := workload.(*appsv1.StatefulSet); ok {
		for _, claim := range set.Spec.VolumeClaimTemplates {
			pod.Spec.Volumes = append(pod.Spec.Volumes, corev1.Volume{Name: claim.Name, VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: claim.Name + "-" + workload.GetName() + "-0"}}})
		}
	}
	return pod
}

// cnpgPods are the Pods CloudNativePG 1.30.1 makes for the Clusters and Poolers
// bex writes, as pkg/specs shapes them: an instance (pods.go), with the backup
// plugin's sidecar and marked for the Datadog agent, the Pod of each Job that
// makes an instance's volume (jobs.go: initdb, a standby's join, a recovery),
// and PgBouncer's (pgbouncer/deployments.go). No Cluster or Pooler of bex's
// places its Pods, so none has a node selector or a toleration.
func cnpgPods(namespace string) []*corev1.Pod {
	mounts := []corev1.VolumeMount{{Name: "scratch-data", MountPath: "/controller"}}
	container := func(name string, ports ...int32) corev1.Container {
		c := corev1.Container{Name: name, Image: "ghcr.io/cloudnative-pg/postgresql:18", VolumeMounts: mounts,
			SecurityContext: &corev1.SecurityContext{
				Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}, Privileged: new(false), RunAsNonRoot: new(true),
				ReadOnlyRootFilesystem: new(true), AllowPrivilegeEscalation: new(false),
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			}}
		for _, port := range ports {
			c.Ports = append(c.Ports, corev1.ContainerPort{ContainerPort: port})
		}
		return c
	}
	emptyDir := func(name string, medium corev1.StorageMedium) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{Medium: medium}}}
	}
	secret := func(name string) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: "dpg-x-" + name}}}
	}
	pod := func(name string, uid int64, main corev1.Container) *corev1.Pod {
		return &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace, Labels: map[string]string{"cnpg.io/cluster": "dpg-x", "app.kubernetes.io/managed-by": "cloudnative-pg"}},
			Spec: corev1.PodSpec{
				Hostname: name, ServiceAccountName: "dpg-x", PriorityClassName: appv1alpha1.DatastorePriorityClassName,
				SecurityContext: &corev1.PodSecurityContext{RunAsUser: &uid, RunAsGroup: &uid, FSGroup: &uid, RunAsNonRoot: new(true),
					SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
				InitContainers: []corev1.Container{container("bootstrap-controller")},
				Containers:     []corev1.Container{main},
				Volumes:        []corev1.Volume{emptyDir("scratch-data", "")},
			},
		}
	}
	data := corev1.Volume{Name: "pgdata", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "dpg-x-1"}}}
	postgres := func(name, main string, ports ...int32) *corev1.Pod {
		p := pod(name, 26, container(main, ports...))
		p.Spec.Volumes = append(p.Spec.Volumes, data, emptyDir("shm", corev1.StorageMediumMemory))
		return p
	}
	instance := postgres("dpg-x-1", "postgres", 5432, 9187, 8000)
	instance.Labels["cnpg.io/podRole"] = "instance"
	// The Barman Cloud plugin adds itself as a sidecar (an init container that
	// restarts), and its socket directory.
	plugin := container("plugin-barman-cloud")
	plugin.RestartPolicy = new(corev1.ContainerRestartPolicyAlways)
	instance.Spec.InitContainers = append(instance.Spec.InitContainers, plugin)
	instance.Spec.Volumes = append(instance.Spec.Volumes, emptyDir("plugins", ""))
	monitored := instance.DeepCopy()
	monitored.Name = "dpg-x-2"
	monitored.Labels[appv1alpha1.LabelDatadogAgent] = appv1alpha1.DatadogAgentEnabled
	monitored.Annotations = map[string]string{
		appv1alpha1.AnnotationDatadogSite: "EU1", appv1alpha1.AnnotationDatadogDatabaseID: "dpg-x",
		appv1alpha1.AnnotationDatadogAPIKeySecret: "dpg-x-datadog-0011223344556677", appv1alpha1.AnnotationDatadogAgentSecret: "dpg-x-datadog-agent",
		appv1alpha1.AnnotationDatadogPlanMemory: "1Gi", appv1alpha1.AnnotationDatadogPlanCPU: "500m",
	}
	monitored.OwnerReferences = []metav1.OwnerReference{{APIVersion: "postgresql.cnpg.io/v1", Kind: "Cluster", Name: "dpg-x", UID: "cluster-uid", Controller: new(true)}}
	pods := []*corev1.Pod{instance, monitored}
	for _, role := range []string{"initdb", "join", "full-recovery"} {
		job := postgres("dpg-x-1-"+role, role)
		job.Spec.RestartPolicy = corev1.RestartPolicyNever
		pods = append(pods, job)
	}
	pooler := pod("dpg-x-pooler-0", 998, container("pgbouncer", 5432, 9127))
	pooler.Spec.Volumes = append(pooler.Spec.Volumes, secret("ca"), secret("server-tls"))
	return append(pods, pooler)
}

// acmeSolverPod is the Pod cert-manager answers an HTTP-01 challenge with, in
// the certificate's namespace (pkg/issuer/acme/http/pod.go; bex's issuers set
// no pod template).
func acmeSolverPod(namespace string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{GenerateName: "cm-acme-http-solver-", Namespace: namespace, Labels: map[string]string{"acme.cert-manager.io/http01-solver": "true"}},
		Spec: corev1.PodSpec{
			AutomountServiceAccountToken: new(false), EnableServiceLinks: new(false), RestartPolicy: corev1.RestartPolicyOnFailure,
			NodeSelector:    map[string]string{"kubernetes.io/os": "linux"},
			SecurityContext: &corev1.PodSecurityContext{RunAsNonRoot: new(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}},
			Containers: []corev1.Container{{Name: "acmesolver", Image: "quay.io/jetstack/cert-manager-acmesolver:v1.20.3",
				Ports: []corev1.ContainerPort{{Name: "http", ContainerPort: 8089}},
				SecurityContext: &corev1.SecurityContext{AllowPrivilegeEscalation: new(false), ReadOnlyRootFilesystem: new(true),
					Capabilities: &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}}}}},
		},
	}
}

// servedPods is every Pod created in a workspace's namespace, and in the
// legacy apps namespace: the services', jobs' and disks' at every container
// policy, on every pool, Key Value's, Postgres's and the ACME solver. A
// preview's are its service's. Nothing of the platform's own (the log shipper,
// the egress meter, the image pre-pulls) runs in either.
func servedPods(namespace string) []*corev1.Pod {
	GinkgoHelper()
	workloads := slices.Concat(admissionEdgeCacheWorkloads(namespace), admissionPlatformWorkloads(namespace))
	for _, policy := range []string{appv1alpha1.ContainerPolicyImageV1, appv1alpha1.ContainerPolicyRenderV1, appv1alpha1.ContainerPolicyStrictV1, ""} {
		workloads = append(workloads, admissionTierWorkloads(namespace, policy, "free")...)
	}
	for _, tier := range []string{"pro-plus", "pro-ultra"} {
		workloads = append(workloads, admissionTierWorkloads(namespace, appv1alpha1.ContainerPolicyRenderV1, tier, "*")...)
	}
	// A disk whose image runs as another user, and Managed OIDC's volume.
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "disk-nonroot", Namespace: namespace, UID: "disk-nonroot-uid"}, Spec: appv1alpha1.AppSpec{
		Type: appv1alpha1.TypeWebService, Tier: "starter", Image: "busybox:latest", ContainerPolicy: appv1alpha1.ContainerPolicyRenderV1,
		Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10}}}
	disk := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: app.Name, Namespace: namespace}}
	applyDeploymentSpec(disk, app, deploymentParams{image: app.Spec.Image, port: 9000, replicas: 1, userNamespaces: true,
		diskChownImage: "ghcr.io/bex-co/bex:test", diskOwner: &diskOwnership{uid: 65532, gid: 65532}})
	Expect(disk.Spec.Template.Spec.InitContainers).NotTo(BeEmpty(), "the disk's init container is under admission")
	oidc := disk.DeepCopy()
	oidc.Name = "oidc"
	oidc.Spec.Template.Spec.Volumes = append(oidc.Spec.Template.Spec.Volumes, corev1.Volume{Name: managedOIDCVolumeName, VolumeSource: corev1.VolumeSource{
		CSI: &corev1.CSIVolumeSource{Driver: appv1alpha1.ManagedOIDCCSIDriver, ReadOnly: new(true)}}})

	pods := append(cnpgPods(namespace), acmeSolverPod(namespace))
	for _, workload := range append(workloads, disk, oidc) {
		pods = append(pods, admissionPod(workload))
	}
	return pods
}

// buildPods is every Pod created in the build namespaces: a build's, from
// BuildKit in bex-build and from kpack in bex-build-kpack, a static site's
// publish, image pass and purge, and a build cache's purge.
func buildPods(workspace string) []*corev1.Pod {
	GinkgoHelper()
	const namespace = "bex-build"
	options := build.Options{Repo: "https://github.com/bex-co/hello", Ref: "main", Name: "hello", AppUID: "uid-hello",
		Registry: "zot.bex-registry.svc:5000", Revision: "gen-7", Namespace: namespace}
	purge, err := build.CachePurgeJob("hello", "uid-hello", workspace, workspace, admissionCacheStore, true, namespace, buildCachePurgeJobPrefix+"hello")
	Expect(err).NotTo(HaveOccurred())
	image := kpackAdmissionImage()
	builds, publishes := admissionBuildJobShapes(options), admissionPublishJobShapes(namespace, workspace)
	pods := make([]*corev1.Pod, 0, 3+len(builds)+len(publishes))
	pods = append(pods, admissionPod(purge), kpackBuildPod(image, false), kpackBuildPod(image, true))
	for _, shape := range builds {
		pods = append(pods, admissionPod(admissionBuildJob(shape.opts)))
	}
	for _, shape := range publishes {
		pods = append(pods, admissionPod(shape.job))
	}
	return pods
}

// podChange is what a mutation makes of a Pod.
type podChange = func(*corev1.Pod)

// podAdmissionServer is an API server of its own that holds the objects of
// files (under deploy/; of the build boundary, its Namespace alone) and sends
// each new Pod to bex's two mutating webhooks, as they are deployed. While
// instead holds a change, the webhooks answer that in place of their own.
func podAdmissionServer(files ...string) (admin client.Client, instead *atomic.Pointer[podChange]) {
	GinkgoHelper()
	var hooks *admissionregistrationv1.MutatingWebhookConfiguration
	for _, object := range yamlObjects("../../config/webhook/manifests.yaml") {
		if object.GetKind() == "MutatingWebhookConfiguration" {
			hooks = &admissionregistrationv1.MutatingWebhookConfiguration{}
			Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, hooks)).To(Succeed())
		}
	}
	Expect(hooks).NotTo(BeNil())
	env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir(),
		WebhookInstallOptions: envtest.WebhookInstallOptions{MutatingWebhooks: []*admissionregistrationv1.MutatingWebhookConfiguration{hooks}}}
	DeferCleanup(env.Stop)
	config, err := env.Start()
	Expect(err).NotTo(HaveOccurred())
	config.QPS = -1 // hundreds of dry runs against its own API server
	admin, err = client.New(config, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())

	instead = &atomic.Pointer[podChange]{}
	mutate := func(own admission.Handler) admission.Handler {
		return admission.HandlerFunc(func(ctx context.Context, req admission.Request) admission.Response {
			change := instead.Load()
			if change == nil {
				return own.Handle(ctx, req)
			}
			var pod corev1.Pod
			if err := json.Unmarshal(req.Object.Raw, &pod); err != nil {
				return admission.Errored(http.StatusBadRequest, err)
			}
			(*change)(&pod)
			raw, err := json.Marshal(&pod)
			if err != nil {
				return admission.Errored(http.StatusInternalServerError, err)
			}
			return admission.PatchResponseFromRaw(req.Object.Raw, raw)
		})
	}
	served := env.WebhookInstallOptions
	server := ctrlwebhook.NewServer(ctrlwebhook.Options{Host: served.LocalServingHost, Port: served.LocalServingPort, CertDir: served.LocalServingCertDir})
	server.Register(webhook.InstanceIDPath, &admission.Webhook{Handler: mutate(webhook.InstanceIDStamper{})})
	server.Register(webhook.DatadogAgentPath, &admission.Webhook{Handler: mutate(webhook.DatadogAgentInjector{})})
	serving, stop := context.WithCancel(ctx)
	stopped := make(chan error, 1)
	go func() { stopped <- server.Start(serving) }()
	DeferCleanup(func() {
		stop()
		Eventually(stopped, 30*time.Second).Should(Receive(BeNil()))
	})

	for _, path := range files {
		for _, object := range yamlObjects(filepath.Join("../../../../deploy", path)) {
			if path == "gitops/base/build-boundary.yaml" && object.GetKind() != "Namespace" {
				continue
			}
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
	}
	return admin, instead
}

var _ = Describe("Tenant Pod admission", func() {
	It("keeps each Pod of a workspace, a build and the legacy namespace off its node and on the tenant pools, as mutation left it", func() {
		const workspace = "tea-00000000000000000000"
		admin, instead := podAdmissionServer("gitops/base/tenant-pod-admission.yaml", "gitops/base/datastore-priority.yaml",
			"gitops/base/background-priority.yaml", "gitops/base/build-boundary.yaml", "opensandbox/gvisor-runtimeclass.yaml")
		// No Pod Security here, so that every refusal below is the policy's.
		for name, regime := range map[string]string{workspace: "hosting", workspace + "-sandbox": "sandbox", "bex-system": ""} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{"app.bex.co/regime": regime}}})).To(Succeed())
		}
		create := func(pod *corev1.Pod) (*corev1.Pod, error) {
			fresh := pod.DeepCopy()
			return fresh, admin.Create(ctx, fresh, client.DryRunAll)
		}

		// Every change that takes a Pod to its node or to another pool, by the
		// rule that refuses it.
		changes := map[string]struct {
			rule   string
			change podChange
		}{
			"the node's network":   {podHostRule, func(p *corev1.Pod) { p.Spec.HostNetwork, p.Spec.HostUsers = true, nil }},
			"the node's processes": {podHostRule, func(p *corev1.Pod) { p.Spec.HostPID, p.Spec.HostUsers = true, nil }},
			"the node's IPC":       {podHostRule, func(p *corev1.Pod) { p.Spec.HostIPC, p.Spec.HostUsers = true, nil }},
			"a node of its own":    {podHostRule, func(p *corev1.Pod) { p.Spec.NodeName = "node-1" }},
			"a port of the node": {podHostRule, func(p *corev1.Pod) {
				p.Spec.Containers[0].Ports = []corev1.ContainerPort{{ContainerPort: 22, HostPort: 22}}
			}},
			"a privileged process": {podHostRule, func(p *corev1.Pod) {
				p.Spec.Containers[0].SecurityContext = &corev1.SecurityContext{Privileged: new(true)}
			}},
			"a capability too many":   {podHostRule, func(p *corev1.Pod) { p.Spec.HostUsers = nil; addCapability(&p.Spec.Containers[0], "SYS_ADMIN") }},
			"every capability":        {podHostRule, func(p *corev1.Pod) { p.Spec.HostUsers = nil; addCapability(&p.Spec.Containers[0], "ALL") }},
			"a directory of the node": {podHostRule, mounting(corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}})},
			"a privileged init container": {podHostRule, func(p *corev1.Pod) {
				p.Spec.InitContainers = append(p.Spec.InitContainers, corev1.Container{Name: "init", Image: "busybox", SecurityContext: &corev1.SecurityContext{Privileged: new(true)}})
			}},
			"another server's files":          {podVolumeRule, mounting(corev1.VolumeSource{NFS: &corev1.NFSVolumeSource{Server: "10.0.0.1", Path: "/"}})},
			"another CSI driver's volume":     {podVolumeRule, mounting(corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{Driver: "csi.hetzner.cloud", ReadOnly: new(true)}})},
			"Managed OIDC's volume, writable": {podVolumeRule, mounting(corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{Driver: appv1alpha1.ManagedOIDCCSIDriver}})},
			// The API server has set the number by the time a webhook is asked.
			"the node's own priority": {podPriorityRule, func(p *corev1.Pod) { p.Spec.PriorityClassName, p.Spec.Priority = "system-node-critical", nil }},
			"another runtime class":   {podPoolRule, func(p *corev1.Pod) { p.Spec.NodeSelector, p.Spec.RuntimeClassName = nil, new("gvisor") }},
			"every taint":             {podPoolRule, tolerating("")},
			"the control plane":       {podPoolRule, tolerating("node-role.kubernetes.io/control-plane")},
			"the platform pool":       {podPoolRule, tolerating("bex.co/platform")},
			"the sandbox pool":        {podPoolRule, tolerating("bex.co/sandbox")},
		}

		plain := func(namespace string) *corev1.Pod {
			return &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{GenerateName: "web-", Namespace: namespace, Labels: map[string]string{labelApp: "web"}},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "busybox"}}},
			}
		}
		setPodSecurity(admin, kpackBuildNamespace, "")
		for _, namespace := range []string{workspace, "default", "bex-build", kpackBuildNamespace} {
			By("refusing a Pod in " + namespace + " its node and another pool, whoever asks")
			pod := plain(namespace)
			Eventually(func() string {
				p := pod.DeepCopy()
				p.Spec.HostNetwork = true
				_, err := create(p)
				return operatorRefusal(err)
			}, 20*time.Second, 100*time.Millisecond).Should(Equal(podHostRule), "the binding must become active")
			_, err := create(pod)
			Expect(err).NotTo(HaveOccurred(), "the Pod every change starts from")
			var wrong []string
			for name, c := range changes {
				asked := pod.DeepCopy()
				c.change(asked)
				_, err := create(asked)
				if got := operatorRefusal(err); got != c.rule {
					wrong = append(wrong, fmt.Sprintf("created with %s: %s", name, cmp.Or(got, "admitted")))
				}
				instead.Store(&c.change)
				_, err = create(pod)
				instead.Store(nil)
				if got := operatorRefusal(err); got != c.rule {
					wrong = append(wrong, fmt.Sprintf("mutated to %s: %s", name, cmp.Or(got, "admitted")))
				}
			}
			slices.Sort(wrong)
			Expect(wrong).To(BeEmpty(), "each Pod must be refused by its rule of "+namespace+"'s binding")
		}

		By("admitting every Pod that is created there")
		setPodSecurity(admin, kpackBuildNamespace, "restricted")
		tolerated, classes, mutated := map[string]bool{}, map[string]bool{}, map[string]bool{}
		for _, pod := range slices.Concat(servedPods(workspace), servedPods(metav1.NamespaceDefault), buildPods(workspace)) {
			name := pod.Namespace + "/" + cmp.Or(pod.Name, pod.GenerateName)
			stored, err := create(pod)
			Expect(err).NotTo(HaveOccurred(), name)
			for _, toleration := range stored.Spec.Tolerations {
				tolerated[toleration.Key] = true
			}
			classes[stored.Spec.PriorityClassName] = true
			if len(stored.Spec.Containers) > len(pod.Spec.Containers) {
				mutated[name] = true
			}
		}
		Expect(tolerated).To(Equal(map[string]bool{execution.ServingPoolKey: true, execution.BuildPoolTaintKey: true, execution.OverflowTaintKey: true,
			corev1.TaintNodeNotReady: true, corev1.TaintNodeUnreachable: true}), "the Pods under admission reach every pool the policy allows")
		Expect(classes).To(Equal(map[string]bool{"": true, appv1alpha1.DatastorePriorityClassName: true, publish.BackgroundPriorityClass: true}), "and run under every priority class it allows")
		Expect(mutated).To(Equal(map[string]bool{workspace + "/dpg-x-2": true, "default/dpg-x-2": true}), "a monitored database's Pod gets its agent")

		By("leaving other namespaces' Pods alone")
		for _, namespace := range []string{"bex-system", workspace + "-sandbox"} {
			for name, c := range changes {
				pod := plain(namespace)
				c.change(pod)
				_, err := create(pod)
				Expect(err).NotTo(HaveOccurred(), namespace+" "+name)
			}
		}
	})
})

// mounting adds a volume of source.
func mounting(source corev1.VolumeSource) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "added", VolumeSource: source})
	}
}

// tolerating adds a toleration of the taints key names, "" being every taint.
func tolerating(key string) func(*corev1.Pod) {
	return func(p *corev1.Pod) {
		p.Spec.Tolerations = append(p.Spec.Tolerations, corev1.Toleration{Key: key, Operator: corev1.TolerationOpExists})
	}
}

func addCapability(c *corev1.Container, capability corev1.Capability) {
	c.SecurityContext = &corev1.SecurityContext{Capabilities: &corev1.Capabilities{Add: []corev1.Capability{capability}}}
}
