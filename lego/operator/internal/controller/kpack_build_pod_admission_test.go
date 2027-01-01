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
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	authorizationv1 "k8s.io/api/authorization/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bex-co/bex/lego/operator/internal/build"
)

const (
	kpackBuildPodsPolicy = "bex-kpack-build-pods"
	kpackControllerUser  = "system:serviceaccount:kpack:controller"
	kpackChart           = "../../../../deploy/gitops/charts/kpack/"
	kpackBuildNamespace  = "bex-build-kpack"
)

// barePod sets nothing that Pod Security's restricted level or a build Pod's
// policy asks for.
func barePod(namespace string) *corev1.Pod {
	return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{GenerateName: "bare-", Namespace: namespace},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "busybox"}}}}
}

// setPodSecurity makes namespace enforce level ("" for none), so that a test can
// ask an admission policy alone about a Pod that Pod Security would refuse too.
func setPodSecurity(admin client.Client, namespace, level string) {
	GinkgoHelper()
	enforce := "null" // removes the label
	if level != "" {
		enforce = strconv.Quote(level)
	}
	Expect(admin.Patch(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace}},
		client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"metadata":{"labels":{"pod-security.kubernetes.io/enforce":%s}}}`, enforce)))).To(Succeed())
	Eventually(func() bool {
		err := admin.Create(ctx, barePod(namespace), client.DryRunAll)
		return err != nil && strings.Contains(err.Error(), "violates PodSecurity")
	}, 20*time.Second, 100*time.Millisecond).Should(Equal(level == "restricted"), "the API server must see the namespace's level")
}

// kpackAdmissionImage is the Image the operator writes for a signed buildpack
// release of one App.
func kpackAdmissionImage() *unstructured.Unstructured {
	return build.KpackImage(build.Options{
		Name: "web", AppUID: "0b5f3a52-6a4c-4c43-9d2a-3a1f6c1f9f10", Revision: "gen-3", Builder: build.BuilderBuildpack,
		Namespace: kpackBuildNamespace, Workspace: "tea-00000000000000000000", AppNamespace: "tea-00000000000000000000",
		Registry: "zot.bex-registry.svc:5000", KpackRegistry: "zot.local:5000",
		PushSecret: "reg-push-web", SignKeySecret: "sign-web",
		BuildEnv: []corev1.EnvVar{{Name: "BP_NODE_VERSION", Value: "22"}},
	}, "sha256:"+strings.Repeat("5e", 32))
}

// kpackBuildPod is the Pod kpack v0.18.0 makes for the first Build of image
// (pkg/apis/build/v1alpha2/build_pod.go: BuildPod, or rebasePod when rebase),
// with the controller's flags as deployed: no injected sidecars, no priority
// classes. The Image's ServiceAccount lists its registry credential and its
// signing key, which kpack mounts as Secret volumes; the source and the cache
// are registry images, so the Pod has no claim. The builder is amd64, as
// production's nodes are, and uid 1001 and gid 1000 stand in for its
// CNB_USER_ID and CNB_GROUP_ID.
func kpackBuildPod(image *unstructured.Unstructured, rebase bool) *corev1.Pod {
	GinkgoHelper()
	var spec struct {
		ServiceAccountName string `json:"serviceAccountName"`
		Build              struct {
			BuildTimeout *int64                      `json:"buildTimeout"`
			NodeSelector map[string]string           `json:"nodeSelector"`
			Tolerations  []corev1.Toleration         `json:"tolerations"`
			Resources    corev1.ResourceRequirements `json:"resources"`
		} `json:"build"`
	}
	raw, err := json.Marshal(image.Object["spec"])
	Expect(err).NotTo(HaveOccurred())
	Expect(json.Unmarshal(raw, &spec)).To(Succeed())

	buildName := image.GetName() + "-build-1"
	labels := map[string]string{
		"image.kpack.io/buildNumber": "1", "image.kpack.io/image": image.GetName(),
		"image.kpack.io/imageGeneration": "1", "kpack.io/build": buildName,
	}
	maps.Copy(labels, image.GetLabels())
	const registryCredential, signingKey = "bld-web-kpack-registry", "sign-web"
	builder := "zot.local:5000/bex-cnb-builder:clusterbuilder-bex@sha256:" + strings.Repeat("d3", 32)
	kpackImage := func(name string) string {
		return "ghcr.io/buildpacks-community/kpack/" + name + "@sha256:" + strings.Repeat("7c", 32)
	}
	restricted := func() *corev1.SecurityContext {
		return &corev1.SecurityContext{
			RunAsNonRoot: new(true), AllowPrivilegeEscalation: new(false), Privileged: new(false),
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			Capabilities:   &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		}
	}
	mount := func(volume, path string) corev1.VolumeMount { return corev1.VolumeMount{Name: volume, MountPath: path} }
	step := func(name, image, command string, mounts ...corev1.VolumeMount) corev1.Container {
		return corev1.Container{
			Name: name, Image: image, Command: []string{command}, Resources: spec.Build.Resources,
			SecurityContext: restricted(), VolumeMounts: mounts, ImagePullPolicy: corev1.PullIfNotPresent,
		}
	}
	secretVolume := func(name, secret string) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: secret}}}
	}
	emptyDir := func(name string) corev1.Volume {
		return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{}}}
	}
	credential := mount("secret-volume-0", "/var/build-secrets/"+registryCredential)
	key := mount("secret-volume-1", "/var/build-secrets/cosign/"+signingKey)
	layers, workspace, home := mount("layers-dir", "/layers"), mount("workspace-dir", "/workspace"), mount("home-dir", "/builder/home")
	platform, report := mount("platform-dir", "/platform"), mount("report-dir", "/var/report")
	notary := corev1.VolumeMount{Name: "notary-dir", MountPath: "/var/notary/v1", ReadOnly: true}
	completion := step("completion", kpackImage("completion"), "/cnb/process/completion", credential, key, home, report, notary)
	completion.TerminationMessagePath, completion.TerminationMessagePolicy = "/tmp/termination-log", corev1.TerminationMessageFallbackToLogsOnError

	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: buildName + "-build-pod", Namespace: image.GetNamespace(), Labels: labels,
			Annotations: map[string]string{
				"image.kpack.io/reason": "CONFIG", "image.kpack.io/buildChanges": "[]",
				"image.kpack.io/builderName": "bex", "image.kpack.io/builderKind": "ClusterBuilder",
				"sidecar.istio.io/inject": "false",
			},
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "kpack.io/v1alpha2", Kind: "Build", Name: buildName,
				UID: "11111111-1111-1111-1111-111111111111", Controller: new(true), BlockOwnerDeletion: new(true),
			}},
		},
		Spec: corev1.PodSpec{
			RestartPolicy:         corev1.RestartPolicyNever,
			ActiveDeadlineSeconds: spec.Build.BuildTimeout,
			ServiceAccountName:    spec.ServiceAccountName,
			NodeSelector:          map[string]string{"kubernetes.io/arch": "amd64"},
			Tolerations:           spec.Build.Tolerations,
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: new(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
				FSGroup: new(int64(1000)), RunAsUser: new(int64(1001)), RunAsGroup: new(int64(1000)),
			},
			InitContainers: []corev1.Container{
				step("prepare", kpackImage("build-init"), "/cnb/process/build-init", credential,
					corev1.VolumeMount{Name: "registry-source-pull-secrets-dir", MountPath: "/registrySourcePullSecrets", ReadOnly: true},
					platform, workspace, home, mount("layers-dir", "/projectMetadata")),
				step("analyze", builder, "/cnb/lifecycle/analyzer", layers, workspace, home),
				step("detect", builder, "/cnb/lifecycle/detector", layers, platform, workspace),
				step("restore", builder, "/cnb/lifecycle/restorer", layers, home),
				step("build", builder, "/cnb/lifecycle/builder", layers, platform, workspace),
				step("export", builder, "/cnb/lifecycle/exporter", layers, workspace, home, report),
			},
			Containers: []corev1.Container{completion},
			Volumes: []corev1.Volume{
				secretVolume("secret-volume-0", registryCredential), secretVolume("secret-volume-1", signingKey),
				emptyDir("layers-dir"), emptyDir("home-dir"), emptyDir("workspace-dir"), emptyDir("platform-dir"),
				emptyDir("report-dir"), emptyDir("network-wait-launcher-dir"),
				emptyDir("registry-source-pull-secrets-dir"), emptyDir("notary-dir"),
			},
		},
	}
	maps.Copy(pod.Spec.NodeSelector, spec.Build.NodeSelector)
	if rebase {
		// A rebase rewrites registry manifests only: one init container, no
		// builder image, no architecture and no builder uid.
		pod.Spec.ActiveDeadlineSeconds = nil
		pod.Spec.NodeSelector = spec.Build.NodeSelector
		pod.Spec.SecurityContext = &corev1.PodSecurityContext{
			RunAsNonRoot: new(true), SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		}
		pod.Spec.InitContainers = []corev1.Container{step("rebase", kpackImage("rebase"), "/cnb/process/rebase", credential, report)}
		completion.VolumeMounts = []corev1.VolumeMount{report, notary, credential, key}
		pod.Spec.Containers = []corev1.Container{completion}
		pod.Spec.Volumes = []corev1.Volume{
			secretVolume("secret-volume-0", registryCredential), secretVolume("secret-volume-1", signingKey),
			emptyDir("report-dir"), emptyDir("notary-dir"),
		}
	}
	return pod
}

// kpackRefusal is the bex-kpack-build-pods rule that refused a write, "" when
// the write was admitted, and the whole error when something else refused it.
func kpackRefusal(err error) string {
	const denied = "ValidatingAdmissionPolicy '" + kpackBuildPodsPolicy + "' with binding '" + kpackBuildPodsPolicy + "' denied request: "
	if err == nil {
		return ""
	}
	if _, rule, ok := strings.Cut(err.Error(), denied); ok && apierrors.IsForbidden(err) {
		return rule
	}
	return err.Error()
}

var _ = Describe("kpack build Pod admission", func() {
	It("holds kpack's controller to the build Pods bex asks for", func() {
		admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		DeferCleanup(admissionEnv.Stop)
		config, err := admissionEnv.Start()
		Expect(err).NotTo(HaveOccurred())
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		for _, object := range yamlObjects("../../../../deploy/gitops/base/kpack-build-pod-admission.yaml") {
			Expect(admin.Create(ctx, object)).To(Succeed())
		}
		for _, object := range yamlObjects("../../../../deploy/gitops/base/build-boundary.yaml") {
			if object.GetKind() == "Namespace" {
				Expect(admin.Create(ctx, object)).To(Succeed())
			}
		}
		for _, name := range []string{"argocd", "bex-system"} {
			Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}})).To(Succeed())
		}
		// kpack's controller with the rights its chart gives it (the upstream
		// bindings, the ClusterRole that replaces upstream's, and the Roles),
		// and with any right at all: the policy holds whatever those grow into.
		rbac := slices.DeleteFunc(yamlObjects(kpackChart+"upstream/release-0.18.0.yaml"), func(object *unstructured.Unstructured) bool {
			return !strings.HasPrefix(object.GetKind(), "ClusterRole") || !strings.HasPrefix(object.GetName(), "kpack-controller") ||
				object.GetKind() == "ClusterRole" && object.GetName() == "kpack-controller-admin"
		})
		rbac = append(rbac, yamlObjects(kpackChart+"controller-cluster-role.yaml")...)
		rbac = append(rbac, yamlObjects(kpackChart+"controller-roles.yaml")...)
		for _, object := range rbac {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
		as := func(groups ...string) client.Client {
			conf := rest.CopyConfig(config)
			conf.Impersonate = rest.ImpersonationConfig{UserName: kpackControllerUser,
				Groups: append([]string{"system:serviceaccounts", "system:serviceaccounts:kpack", "system:authenticated"}, groups...)}
			c, err := client.New(conf, client.Options{Scheme: admin.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			return c
		}
		kpack, anyRight := as(), as("system:masters")

		image := kpackAdmissionImage()
		buildPod := func() *corev1.Pod { return kpackBuildPod(image, false) }
		account := buildPod().Spec.ServiceAccountName
		Expect(account).To(HavePrefix("bex-kpack-"))
		for _, sa := range []string{kpackBuildNamespace + "/" + account, kpackBuildNamespace + "/default", "bex-build/" + account, "kube-system/" + account, "kube-system/default",
			"argocd/argocd-application-controller"} {
			namespace, name, _ := strings.Cut(sa, "/")
			Expect(admin.Create(ctx, &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
				AutomountServiceAccountToken: new(name != account)})).To(Succeed())
		}

		// The policy's rules, by message.
		const (
			place      = "kpack's controller writes only its own build Pods, in bex-build-kpack"
			identity   = "a kpack build Pod runs as an operator-made bex-kpack- ServiceAccount, with no token"
			scheduling = "a kpack build Pod is scheduled onto the tenant pool like any build, with no node, priority class or toleration of its own"
			host       = "a kpack build Pod shares no host namespace and mounts only emptyDir and Secret volumes"
			rights     = "every kpack build container is restricted: non-root, no privilege escalation, ALL capabilities dropped, RuntimeDefault seccomp and AppArmor, no host port"
			update     = "an update of a kpack build Pod keeps its labels and images"
		)

		// A Pod of another shape altogether: privileged, on a control-plane
		// node, with the node's network, processes and whole disk.
		nodeAgent := func(namespace string) *corev1.Pod {
			return &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{GenerateName: "node-agent-", Namespace: namespace},
				Spec: corev1.PodSpec{
					NodeName: "bex-control-plane-4sf4g", HostNetwork: true, HostPID: true,
					Tolerations: []corev1.Toleration{{Operator: corev1.TolerationOpExists}},
					Containers: []corev1.Container{{
						Name: "agent", Image: "busybox", SecurityContext: &corev1.SecurityContext{Privileged: new(true)},
						VolumeMounts: []corev1.VolumeMount{{Name: "host", MountPath: "/host"}},
					}},
					Volumes: []corev1.Volume{{Name: "host", VolumeSource: corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}}}},
				},
			}
		}
		Eventually(func() string { return kpackRefusal(anyRight.Create(ctx, nodeAgent("kube-system"), client.DryRunAll)) },
			20*time.Second, 100*time.Millisecond).Should(Equal(place), "the binding must become active")

		// The namespace enforces Pod Security's restricted level, which the Pods
		// kpack makes meet.
		Expect(admin.Create(ctx, barePod(kpackBuildNamespace), client.DryRunAll)).To(MatchError(ContainSubstring(`violates PodSecurity "restricted:latest"`)))

		// kpack's own writes, with its own rights: the build Pod, and once
		// the scheduler has bound it, the two patches the controller makes
		// (pkg/reconciler/build/build.go: setBuildReady, cleanupIfNeeded).
		Expect(kpack.Create(ctx, kpackBuildPod(image, true), client.DryRunAll)).To(Succeed(), "the rebase Pod")
		running := buildPod()
		Expect(kpack.Create(ctx, running)).To(Succeed(), "the build Pod")
		Expect(admin.SubResource("binding").Create(ctx, running, &corev1.Binding{
			ObjectMeta: metav1.ObjectMeta{Name: running.Name, Namespace: running.Namespace},
			Target:     corev1.ObjectReference{Kind: "Node", Name: "bex-tenant-0-gk6gs-57sxk"},
		})).To(Succeed())
		for _, patch := range []string{
			`{"metadata":{"annotations":{"build.kpack.io/ready":"true"}}}`,
			`{"spec":{"activeDeadlineSeconds":1}}`,
		} {
			Expect(kpack.Patch(ctx, running.DeepCopy(), client.RawPatch(types.MergePatchType, []byte(patch)))).To(Succeed(), patch)
		}

		// What else its rights reach: its builds' Secrets and logs, the
		// builder's credential, the ServiceAccounts that name those Secrets, and
		// what its informers list, across namespaces. Nothing else there or in
		// any other namespace.
		type access struct{ verb, resource, namespace, name string }
		for ask, allowed := range map[access]bool{
			{"get", "secrets", kpackBuildNamespace, "bld-web-kpack-registry"}: true,
			{"get", "secrets", kpackBuildNamespace, "sign-web"}:               true,
			{"get", "secrets", "bex-system", "bex-registry-push-kpack"}:       true,
			{"get", "pods/log", kpackBuildNamespace, running.Name}:            true,
			{"get", "pods", kpackBuildNamespace, running.Name}:                true,
			{"get", "serviceaccounts", kpackBuildNamespace, account}:          true,
			{"list", "serviceaccounts", kpackBuildNamespace, ""}:              true,
			{"get", "serviceaccounts", "bex-system", "bex-kpack-builder"}:     true,
			{"list", "pods", "", ""}:                                          true,
			{"watch", "pods", "", ""}:                                         true,
			{"list", "persistentvolumeclaims", "", ""}:                        true,
			{"watch", "persistentvolumeclaims", "", ""}:                       true,

			// Where every other build's credentials are, it holds nothing.
			{"get", "secrets", "bex-build", "bex-static-publish-s3"}:  false,
			{"get", "secrets", "bex-build", "bex-build-cache-s3"}:     false,
			{"get", "secrets", "bex-build", "web-native-env"}:         false,
			{"get", "secrets", "bex-build", "bld-web-kpack-registry"}: false,
			{"get", "pods/log", "bex-build", "bld-web-gen-3-abcde"}:   false,
			{"create", "pods", "bex-build", ""}:                       false,
			{"patch", "pods", "bex-build", "bld-web-gen-3-abcde"}:     false,

			{"list", "secrets", kpackBuildNamespace, ""}:                  false,
			{"get", "secrets", "bex-system", "another"}:                   false,
			{"get", "secrets", "argocd", "another"}:                       false,
			{"get", "pods/log", "argocd", "another"}:                      false,
			{"create", "pods", "argocd", ""}:                              false,
			{"patch", "pods", "argocd", "another"}:                        false,
			{"delete", "pods", "argocd", "another"}:                       false,
			{"delete", "pods", kpackBuildNamespace, running.Name}:         false,
			{"create", "pods/exec", kpackBuildNamespace, running.Name}:    false,
			{"create", "persistentvolumeclaims", kpackBuildNamespace, ""}: false,
			{"delete", "persistentvolumeclaims", "argocd", "data"}:        false,
		} {
			resource, subresource, _ := strings.Cut(ask.resource, "/")
			review := &authorizationv1.SelfSubjectAccessReview{Spec: authorizationv1.SelfSubjectAccessReviewSpec{
				ResourceAttributes: &authorizationv1.ResourceAttributes{Verb: ask.verb, Resource: resource, Subresource: subresource,
					Namespace: ask.namespace, Name: ask.name}}}
			Expect(kpack.Create(ctx, review)).To(Succeed())
			Expect(review.Status.Allowed).To(Equal(allowed), "%+v", ask)
		}

		// Pods the controller did not make: a node agent and a BuildKit build.
		agent := nodeAgent("kube-system")
		Expect(admin.Create(ctx, agent)).To(Succeed())
		buildkit := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "bld-web-gen-3-abcde", Namespace: "bex-build", Labels: map[string]string{"app.bex.co/component": "build"}},
			Spec: corev1.PodSpec{RestartPolicy: corev1.RestartPolicyNever, AutomountServiceAccountToken: new(false),
				Containers: []corev1.Container{{Name: "buildkit", Image: "moby/buildkit"}}},
		}
		Expect(admin.Create(ctx, buildkit)).To(Succeed())

		// Pod Security refuses many of the writes below as well: without it, each
		// refusal is the policy's.
		setPodSecurity(admin, kpackBuildNamespace, "")
		patch := func(pod client.Object, patch string) error {
			return anyRight.Patch(ctx, pod.DeepCopyObject().(client.Object), client.RawPatch(types.StrategicMergePatchType, []byte(patch)), client.DryRunAll)
		}
		type change = func(*corev1.Pod)
		pod := func(changes ...change) error {
			p := buildPod()
			p.GenerateName, p.Name = p.Name+"-", "" // beside the running one
			for _, c := range changes {
				c(p)
			}
			return anyRight.Create(ctx, p, client.DryRunAll)
		}
		inits := func(c func(*corev1.Container)) change { return func(p *corev1.Pod) { c(&p.Spec.InitContainers[0]) } }
		volume := func(source corev1.VolumeSource) change {
			return func(p *corev1.Pod) {
				p.Spec.Volumes = append(p.Spec.Volumes, corev1.Volume{Name: "extra", VolumeSource: source})
			}
		}
		toleration := func(t corev1.Toleration) change {
			return func(p *corev1.Pod) { p.Spec.Tolerations = append(p.Spec.Tolerations, t) }
		}
		var wrong []string
		for name, write := range map[string]struct {
			err  error
			rule string
		}{
			"a node agent in kube-system":        {anyRight.Create(ctx, nodeAgent("kube-system"), client.DryRunAll), place},
			"a node agent beside kpack's builds": {anyRight.Create(ctx, nodeAgent(kpackBuildNamespace), client.DryRunAll), place},
			"a node agent as a build": {func() error {
				p := nodeAgent(kpackBuildNamespace)
				p.Labels = map[string]string{"kpack.io/build": "x"}
				return anyRight.Create(ctx, p, client.DryRunAll)
			}(), identity},
			"the build Pod in bex-build":   {pod(func(p *corev1.Pod) { p.Namespace = "bex-build" }), place},
			"the build Pod in kube-system": {pod(func(p *corev1.Pod) { p.Namespace = "kube-system" }), place},
			"the build Pod unlabelled":     {pod(func(p *corev1.Pod) { delete(p.Labels, "kpack.io/build") }), place},
			"Argo CD's application controller": {anyRight.Create(ctx, &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: "argocd-x", Namespace: "argocd"},
				Spec: corev1.PodSpec{ServiceAccountName: "argocd-application-controller",
					Containers: []corev1.Container{{Name: "x", Image: "busybox"}}},
			}, client.DryRunAll), place},

			"another ServiceAccount": {pod(func(p *corev1.Pod) { p.Spec.ServiceAccountName = "default" }), identity},
			"a token":                {pod(func(p *corev1.Pod) { p.Spec.AutomountServiceAccountToken = new(true) }), identity},

			"a control-plane node":      {pod(func(p *corev1.Pod) { p.Spec.NodeName = "bex-control-plane-4sf4g" }), scheduling},
			"another pool":              {pod(func(p *corev1.Pod) { p.Spec.NodeSelector["bex.co/pool"] = "platform" }), scheduling},
			"another scheduler":         {pod(func(p *corev1.Pod) { p.Spec.SchedulerName = "bex-binder" }), scheduling},
			"a priority class":          {pod(func(p *corev1.Pod) { p.Spec.PriorityClassName = "system-node-critical" }), scheduling},
			"a toleration of any taint": {pod(toleration(corev1.Toleration{Operator: corev1.TolerationOpExists})), scheduling},
			"the control-plane taint": {pod(toleration(corev1.Toleration{Key: "node-role.kubernetes.io/control-plane",
				Operator: corev1.TolerationOpExists, Effect: corev1.TaintEffectNoSchedule})), scheduling},

			"the node's network":   {pod(func(p *corev1.Pod) { p.Spec.HostNetwork = true }), host},
			"the node's processes": {pod(func(p *corev1.Pod) { p.Spec.HostPID = true }), host},
			"the node's IPC":       {pod(func(p *corev1.Pod) { p.Spec.HostIPC = true }), host},
			"the node's disk":      {pod(volume(corev1.VolumeSource{HostPath: &corev1.HostPathVolumeSource{Path: "/"}})), host},
			"a claim":              {pod(volume(corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "c"}})), host},
			"a projected token": {pod(volume(corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{{
				ServiceAccountToken: &corev1.ServiceAccountTokenProjection{Path: "token"}}}}})), host},

			"a privileged init container": {pod(inits(func(c *corev1.Container) {
				c.SecurityContext.Privileged, c.SecurityContext.AllowPrivilegeEscalation = new(true), nil
			})), rights},
			"privilege escalation": {pod(inits(func(c *corev1.Container) { c.SecurityContext.AllowPrivilegeEscalation = nil })), rights},
			"a capability":         {pod(inits(func(c *corev1.Container) { c.SecurityContext.Capabilities.Add = []corev1.Capability{"SYS_ADMIN"} })), rights},
			"root":                 {pod(inits(func(c *corev1.Container) { c.SecurityContext.RunAsUser = new(int64(0)) })), rights},
			"the pod as root":      {pod(func(p *corev1.Pod) { p.Spec.SecurityContext.RunAsUser = new(int64(0)) }), rights},
			"no seccomp": {pod(inits(func(c *corev1.Container) {
				c.SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeUnconfined}
			})), rights},
			"no AppArmor": {pod(inits(func(c *corev1.Container) {
				c.SecurityContext.AppArmorProfile = &corev1.AppArmorProfile{Type: corev1.AppArmorProfileTypeUnconfined}
			})), rights},
			"a host port": {pod(inits(func(c *corev1.Container) {
				c.Ports = []corev1.ContainerPort{{ContainerPort: 22, HostPort: 22}}
			})), rights},

			"another image in a node agent":     {patch(agent, `{"spec":{"containers":[{"name":"agent","image":"alpine"}]}}`), place},
			"a BuildKit Pod made a kpack build": {patch(buildkit, `{"metadata":{"labels":{"kpack.io/build":"x"}}}`), place},
			"another image in the build Pod":    {patch(running, `{"spec":{"containers":[{"name":"completion","image":"busybox"}]}}`), update},
			"another label on the build Pod":    {patch(running, `{"metadata":{"labels":{"app.bex.co/workspace":"tea-11111111111111111111"}}}`), update},
			"an ephemeral container": {func() error {
				p := &corev1.Pod{}
				Expect(admin.Get(ctx, client.ObjectKeyFromObject(running), p)).To(Succeed())
				p.Spec.EphemeralContainers = []corev1.EphemeralContainer{{EphemeralContainerCommon: corev1.EphemeralContainerCommon{
					Name: "debug", Image: "busybox", SecurityContext: &corev1.SecurityContext{Privileged: new(true)}}}}
				return anyRight.SubResource("ephemeralcontainers").Update(ctx, p, client.DryRunAll)
			}(), place},
		} {
			if got := kpackRefusal(write.err); got != write.rule {
				wrong = append(wrong, fmt.Sprintf("%s: %s", name, cmp.Or(got, "admitted")))
			}
		}
		slices.Sort(wrong)
		Expect(wrong).To(BeEmpty(), "each write must be refused by its rule of "+kpackBuildPodsPolicy)
	})
})
