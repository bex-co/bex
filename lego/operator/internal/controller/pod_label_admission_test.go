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
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/edgecache"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// startOperatorPodAdmission starts an API server enforcing the production
// bex-operator-pod-labels policy and returns an admin client and a client that
// acts as the operator. The policy matches only the operator's identity, but
// each caller gets its own API server anyway: admission's compiled cache
// outlives a policy delete.
func startOperatorPodAdmission() (admin, operator client.Client) {
	admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
	DeferCleanup(admissionEnv.Stop)
	admissionConfig, err := admissionEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	admin, err = client.New(admissionConfig, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())

	data, err := os.ReadFile("../../../../deploy/gitops/base/operator-pod-label-admission.yaml")
	Expect(err).NotTo(HaveOccurred())
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	for {
		object := &unstructured.Unstructured{}
		err := decoder.Decode(object)
		if err == io.EOF {
			break
		}
		Expect(err).NotTo(HaveOccurred())
		Expect(admin.Create(ctx, object)).To(Succeed())
	}

	operatorName := "system:serviceaccount:bex-system:bex-controller-manager"
	binding := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{GenerateName: "pod-label-test-"},
		RoleRef:  rbacv1.RoleRef{APIGroup: "rbac.authorization.k8s.io", Kind: "ClusterRole", Name: "cluster-admin"},
		Subjects: []rbacv1.Subject{{Kind: "User", APIGroup: "rbac.authorization.k8s.io", Name: operatorName}}}
	Expect(admin.Create(ctx, binding)).To(Succeed())
	conf := rest.CopyConfig(admissionConfig)
	conf.Impersonate.UserName = operatorName
	operator, err = client.New(conf, client.Options{Scheme: admin.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	return admin, operator
}

// awaitOperatorPodAdmission waits until the policy denies the operator a
// label change on pod, without persisting one.
func awaitOperatorPodAdmission(operator client.Client, pod *corev1.Pod) {
	Eventually(func() bool {
		current := &corev1.Pod{}
		Expect(operator.Get(ctx, client.ObjectKeyFromObject(pod), current)).To(Succeed())
		patch := client.MergeFrom(current.DeepCopy())
		current.Labels["app.bex.co/workspace"] = "tea-other"
		err := operator.Patch(ctx, current, patch, client.DryRunAll)
		return err != nil && strings.Contains(err.Error(), "bex-operator-pod-labels")
	}, 20*time.Second, 100*time.Millisecond).Should(BeTrue())
}

// w3/055: the operator's in-place relabel of a running Valkey pod must pass the
// production bex-operator-pod-labels policy for every key in inPlacePodLabels.
// The policy once admitted only the isolation label, so moving a Key Value into
// an environment was denied and the serving store read Failed.
var _ = Describe("Operator pod label admission", func() {
	It("admits the Key Value in-place relabel and the zot reload stamp, and denies every other pod change", func() {
		admin, operator := startOperatorPodAdmission()

		const kvName = "red-podlabeladmission"
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: kvName + "-0", Namespace: "default",
				Labels: map[string]string{labelKeyValue: kvName, "app.bex.co/workspace": "tea-podlabel"},
				OwnerReferences: []metav1.OwnerReference{{
					APIVersion: "apps/v1", Kind: "StatefulSet", Name: kvName, UID: "sts-uid", Controller: new(true),
				}},
			},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "valkey", Image: "valkey/valkey:8"}}},
		}
		Expect(admin.Create(ctx, pod)).To(Succeed())

		denied := func(change func(*corev1.Pod)) bool {
			current := &corev1.Pod{}
			Expect(operator.Get(ctx, client.ObjectKeyFromObject(pod), current)).To(Succeed())
			patch := client.MergeFrom(current.DeepCopy())
			change(current)
			err := operator.Patch(ctx, current, patch, client.DryRunAll)
			return err != nil && strings.Contains(err.Error(), "bex-operator-pod-labels")
		}
		// Await the binding's activation without persisting a forbidden change.
		awaitOperatorPodAdmission(operator, pod)

		r := &KeyValueReconciler{Client: operator, Scheme: admin.Scheme()}
		relabel := func(labels map[string]string) map[string]string {
			kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: kvName, Namespace: "default", Labels: labels}}
			Expect(r.syncKeyValuePodIsolation(ctx, kv)).To(Succeed())
			got := &corev1.Pod{}
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(pod), got)).To(Succeed())
			return got.Labels
		}
		// Join an environment, become isolated, move environments, then leave.
		Expect(relabel(map[string]string{labelEnvironment: "evm-a"})).To(HaveKeyWithValue(labelEnvironment, "evm-a"))
		got := relabel(map[string]string{labelEnvironment: "evm-a", labelNetworkIsolation: "evm-a"})
		Expect(got).To(HaveKeyWithValue(labelNetworkIsolation, "evm-a"))
		got = relabel(map[string]string{labelEnvironment: "evm-b"})
		Expect(got).To(HaveKeyWithValue(labelEnvironment, "evm-b"))
		Expect(got).NotTo(HaveKey(labelNetworkIsolation))
		got = relabel(nil)
		Expect(got).NotTo(HaveKey(labelEnvironment))
		Expect(got).To(HaveKeyWithValue(labelKeyValue, kvName))
		// w4/m712: a running store gains its region in place.
		inRegion := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: kvName, Namespace: "default",
			Annotations: map[string]string{appv1alpha1.AnnotationRegion: "oregon"}}}
		Expect(r.syncKeyValuePodIsolation(ctx, inRegion)).To(Succeed())
		regional := &corev1.Pod{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(pod), regional)).To(Succeed())
		Expect(regional.Labels).To(HaveKeyWithValue(labelRegion, "oregon"))

		for name, change := range map[string]func(*corev1.Pod){
			"other label":  func(p *corev1.Pod) { p.Labels[labelKeyValue] = "red-foreign" },
			"drop label":   func(p *corev1.Pod) { delete(p.Labels, "app.bex.co/workspace") },
			"image":        func(p *corev1.Pod) { p.Spec.Containers[0].Image = "evil/valkey:8" },
			"annotation":   func(p *corev1.Pod) { p.Annotations = map[string]string{"x": "y"} },
			"finalizer":    func(p *corev1.Pod) { p.Finalizers = []string{"bex.co/hold"} },
			"owner rename": func(p *corev1.Pod) { p.OwnerReferences[0].Name = "foreign" },
		} {
			Expect(denied(change)).To(BeTrue(), name)
		}

		// w4/m347: the registry's hot-reload nudge (registry.nudgeZot) stamps one
		// annotation on bex-registry/zot-0. Production denied it until the policy
		// excepted exactly that key on exactly that pod, so a new App's credential
		// waited for the kubelet's periodic sync instead of activating in seconds.
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "bex-registry"}})).To(Succeed())
		zot := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: "zot-0", Namespace: "bex-registry",
				Labels: map[string]string{registry.ZotPodLabelKey: registry.ZotPodLabelValue}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "zot", Image: "ghcr.io/project-zot/zot:v2.1.22"}}},
		}
		Expect(admin.Create(ctx, zot)).To(Succeed())
		stamp := func(target *corev1.Pod, key, value string) error {
			return operator.Patch(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: target.Name, Namespace: target.Namespace}},
				client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"metadata":{"annotations":{%q:%q}}}`, key, value)))
		}
		Expect(stamp(zot, registry.ZotReloadAnnotation, "2026-11-16T21:40:00Z")).To(Succeed())
		Expect(stamp(zot, registry.ZotReloadAnnotation, "2026-11-16T21:40:05Z")).To(Succeed(), "a later nudge restamps")
		stamped := &corev1.Pod{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(zot), stamped)).To(Succeed())
		Expect(stamped.Annotations).To(HaveKeyWithValue(registry.ZotReloadAnnotation, "2026-11-16T21:40:05Z"))

		for name, err := range map[string]error{
			"other annotation on zot":       stamp(zot, "x", "y"),
			"reload stamp on another pod":   stamp(pod, registry.ZotReloadAnnotation, "2026-11-16T21:40:00Z"),
			"zot image":                     operator.Patch(ctx, zot, client.RawPatch(types.StrategicMergePatchType, []byte(`{"spec":{"containers":[{"name":"zot","image":"evil/zot:1"}]}}`))),
			"reload stamp removed from zot": operator.Patch(ctx, zot, client.RawPatch(types.MergePatchType, []byte(`{"metadata":{"annotations":{"`+registry.ZotReloadAnnotation+`":null}}}`))),
		} {
			Expect(err).To(HaveOccurred(), name)
			Expect(err.Error()).To(ContainSubstring("bex-operator-pod-labels"), name)
		}
	})

	// w3/m486, w3/m489: a purge, a successful deploy and a profile switch
	// reach a running edge-cache proxy through three annotations the operator
	// patches on its tier pod (annotateEdgeCacheTierPods). The policy let the
	// operator change no pod annotation, so on production every such patch
	// would have been refused.
	It("admits the edge-cache control annotations on a pod running the proxy, and nothing more", func() {
		admin, operator := startOperatorPodAdmission()

		// Purges after the pods were created: a pod born after one is not
		// handed it.
		purge := func(after time.Duration) string { return time.Now().Add(after).UTC().Format(time.RFC3339Nano) }
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "srv-podlabelcache", Namespace: "default",
			Annotations: map[string]string{appv1alpha1.CachePurgedAtAnnotation: purge(time.Minute)}},
			Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Tier: "starter", CacheProfile: appv1alpha1.CacheProfileStatic}}
		pod := tierPod(app, app.Name+"-tier-abc")
		pod.OwnerReferences = nil
		Expect(admin.Create(ctx, pod)).To(Succeed())
		plain := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "srv-podlabelplain-abc", Namespace: app.Namespace,
			Labels: map[string]string{labelEdgeCacheTier: app.Name}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: "registry.example/app:1"}}}}
		Expect(admin.Create(ctx, plain)).To(Succeed())
		awaitOperatorPodAdmission(operator, pod)

		r := &AppReconciler{Client: operator, Scheme: admin.Scheme()}
		Expect(r.annotateEdgeCacheTierPods(ctx, app, "rev-1")).To(Succeed(), "a purge")
		app.Spec.CacheProfile = appv1alpha1.CacheProfileAll
		second := purge(2 * time.Minute)
		app.Annotations[appv1alpha1.CachePurgedAtAnnotation] = second
		Expect(r.annotateEdgeCacheTierPods(ctx, app, "rev-2")).To(Succeed(), "a switch, a deploy and a second purge")
		got := &corev1.Pod{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(pod), got)).To(Succeed())
		Expect(got.Annotations).To(HaveKeyWithValue(edgecache.PurgedAtAnnotation, second))
		Expect(got.Annotations).To(HaveKeyWithValue(edgecache.ProfileAnnotation, appv1alpha1.CacheProfileAll))
		Expect(got.Annotations).To(HaveKeyWithValue(edgecache.RevisionAnnotation, "rev-2"))

		stamp := func(target *corev1.Pod, patch string) error {
			return operator.Patch(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: target.Name, Namespace: target.Namespace}},
				client.RawPatch(types.MergePatchType, []byte(patch)))
		}
		for name, err := range map[string]error{
			"other annotation on a caching pod": stamp(pod, `{"metadata":{"annotations":{"x":"y"}}}`),
			"purge stamp removed":               stamp(pod, `{"metadata":{"annotations":{"`+edgecache.PurgedAtAnnotation+`":null}}}`),
			"purge stamp on a pod without the proxy": stamp(plain,
				`{"metadata":{"annotations":{"`+edgecache.PurgedAtAnnotation+`":"`+second+`"}}}`),
			"proxy image": operator.Patch(ctx, pod, client.RawPatch(types.StrategicMergePatchType,
				[]byte(`{"spec":{"containers":[{"name":"edge-cache","image":"evil/bex:1"}]}}`))),
		} {
			Expect(err).To(HaveOccurred(), name)
			Expect(err.Error()).To(ContainSubstring("bex-operator-pod-labels"), name)
		}
	})

	// w6/m557: a disk grow reaches the filesystem when the kubelet syncs the
	// pod, so the operator stamps the running instance (nudgeDiskPods). The
	// policy let it change no pod annotation, so on production that stamp
	// would have been refused and the grow left to the one-minute sync.
	It("admits the disk grow stamp on a pod mounting a disk, and nothing more", func() {
		admin, operator := startOperatorPodAdmission()

		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "srv-podlabeldisk", Namespace: "default"},
			Spec: appv1alpha1.AppSpec{Disk: &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}}}
		owner := []metav1.OwnerReference{{APIVersion: "apps/v1", Kind: kindReplicaSet, Name: app.Name + "-abc", UID: "rs-uid", Controller: new(true)}}
		pod := func(name string, volumes []corev1.Volume) *corev1.Pod {
			p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace,
				Labels: map[string]string{labelApp: app.Name}, OwnerReferences: owner},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: "registry.example/app:1"}}, Volumes: volumes}}
			Expect(admin.Create(ctx, p)).To(Succeed())
			p.Status.Phase = corev1.PodRunning
			Expect(admin.Status().Update(ctx, p)).To(Succeed())
			return p
		}
		serving := pod(app.Name+"-abc-1", []corev1.Volume{{Name: diskVolumeName, VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: diskPVCName(app.Name)}}}})
		plain := pod("srv-podlabelplain-abc-1", []corev1.Volume{{Name: diskVolumeName, VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{}}}})
		awaitOperatorPodAdmission(operator, serving)

		r := &AppReconciler{Client: operator, Scheme: admin.Scheme()}
		r.nudgeDiskPods(ctx, app, 11)
		r.nudgeDiskPods(ctx, app, 12)
		got := &corev1.Pod{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(serving), got)).To(Succeed())
		Expect(got.Annotations).To(HaveKeyWithValue(annotDiskResizeRequested, "12"), "a grow and the next one")

		stamp := func(target *corev1.Pod, patch string) error {
			return operator.Patch(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: target.Name, Namespace: target.Namespace}},
				client.RawPatch(types.MergePatchType, []byte(patch)))
		}
		for name, err := range map[string]error{
			"other annotation on a disk pod": stamp(serving, `{"metadata":{"annotations":{"x":"y"}}}`),
			"grow stamp removed":             stamp(serving, `{"metadata":{"annotations":{"`+annotDiskResizeRequested+`":null}}}`),
			"grow stamp on a pod without a disk claim": stamp(plain,
				`{"metadata":{"annotations":{"`+annotDiskResizeRequested+`":"12"}}}`),
			"image": operator.Patch(ctx, serving, client.RawPatch(types.StrategicMergePatchType,
				[]byte(`{"spec":{"containers":[{"name":"`+appContainerName+`","image":"evil/app:1"}]}}`))),
		} {
			Expect(err).To(HaveOccurred(), name)
			Expect(err.Error()).To(ContainSubstring("bex-operator-pod-labels"), name)
		}
	})

	// w3-routine/272: a certificate issued while the store runs reaches its pod
	// when the kubelet syncs it, so the operator stamps the pod
	// (projectKeyValueTLSFiles) instead of having Valkey log errors about
	// missing files until the one-minute sync.
	It("admits the Key Value certificate stamp on a pod mounting one, and nothing more", func() {
		admin, operator := startOperatorPodAdmission()

		kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-podlabeltls", Namespace: "default"},
			Spec: appv1alpha1.KeyValueSpec{Plan: "free", PersistenceMode: appv1alpha1.KeyValuePersistenceOff}}
		plan, storage := resolveKVPlan(kv.Spec)
		volumes := func(runtimeSwitch bool) []corev1.Volume {
			sts := &appsv1.StatefulSet{}
			intent := keyValueIntentFor(kv, plan, storage, "", false, runtimeSwitch)
			intent.tlsSecretName = keyValueTLSName(kv)
			applyKeyValueStatefulSet(sts, kv, intent)
			// Only the certificate volume matters here.
			if v := keyValueTLSVolume(sts.Spec.Template.Spec.Volumes); v != nil {
				return []corev1.Volume{*v}
			}
			return nil
		}
		pod := func(name, container string, volumes []corev1.Volume) *corev1.Pod {
			p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: kv.Namespace, Labels: map[string]string{labelKeyValue: kv.Name}},
				Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: container, Image: "valkey/valkey:8"}}, Volumes: volumes}}
			Expect(admin.Create(ctx, p)).To(Succeed())
			return p
		}
		serving := pod(kv.Name+"-0", keyValueContainerName, volumes(true))
		Expect(serving.Spec.Volumes).NotTo(BeEmpty())
		private := pod("red-podlabelprivate-0", keyValueContainerName, volumes(false))
		other := pod("srv-podlabelother-1", appContainerName, volumes(true))
		awaitOperatorPodAdmission(operator, serving)

		r := &KeyValueReconciler{Client: operator, Scheme: admin.Scheme()}
		for _, version := range []string{"41", "42"} {
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{ResourceVersion: version}}
			Expect(r.projectKeyValueTLSFiles(ctx, serving, secret, kvTLSProjectionWait)).To(BeTrue(), "certificate "+version)
		}
		got := &corev1.Pod{}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(serving), got)).To(Succeed())
		Expect(got.Annotations).To(HaveKeyWithValue(annotKVTLSSwitch, HavePrefix("42 ")), "a certificate and the next one")

		stamp := func(target *corev1.Pod, patch string) error {
			return operator.Patch(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: target.Name, Namespace: target.Namespace}},
				client.RawPatch(types.MergePatchType, []byte(patch)))
		}
		for name, err := range map[string]error{
			"other annotation on a Key Value pod":      stamp(serving, `{"metadata":{"annotations":{"x":"y"}}}`),
			"certificate stamp removed":                stamp(serving, `{"metadata":{"annotations":{"`+annotKVTLSSwitch+`":null}}}`),
			"certificate stamp on a pod mounting none": stamp(private, `{"metadata":{"annotations":{"`+annotKVTLSSwitch+`":"42 x"}}}`),
			"certificate stamp on another pod":         stamp(other, `{"metadata":{"annotations":{"`+annotKVTLSSwitch+`":"42 x"}}}`),
			"image": operator.Patch(ctx, serving, client.RawPatch(types.StrategicMergePatchType,
				[]byte(`{"spec":{"containers":[{"name":"`+keyValueContainerName+`","image":"evil/valkey:8"}]}}`))),
		} {
			Expect(err).To(HaveOccurred(), name)
			Expect(err.Error()).To(ContainSubstring("bex-operator-pod-labels"), name)
		}
	})

	// w6/m456 t006: production refused the Key Value client-limit pass's record
	// of the limit it applied, because it was a pod annotation, so a settled
	// store was dialed again on every pass. The record lives on the
	// StatefulSet, which this policy does not govern.
	It("lets the Key Value client-limit pass record what it applied", func() {
		admin, operator := startOperatorPodAdmission()

		kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-maxclientsrecord", Namespace: "default"},
			Spec: appv1alpha1.KeyValueSpec{Plan: "starter"}}
		plan, storage := resolveKVPlan(kv.Spec)
		intent := keyValueIntentFor(kv, plan, storage, "", false, true)
		intent.authSecretName, intent.platformSecretName, intent.tlsSecretName = kv.Name, kv.Name+"-platform", kv.Name+"-tls"
		sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: kv.Namespace}}
		applyKeyValueStatefulSet(sts, kv, intent)
		dropValkeyMaxclients(sts) // as the operator upgrade found it
		Expect(admin.Create(ctx, sts)).To(Succeed())
		sts.Status.ObservedGeneration, sts.Status.UpdateRevision = sts.Generation, kv.Name+"-1"
		Expect(admin.Status().Update(ctx, sts)).To(Succeed())

		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: kv.Name + "-0", Namespace: kv.Namespace,
			Labels:          map[string]string{labelKeyValue: kv.Name, "app.bex.co/workspace": "tea-podlabel", appsv1.StatefulSetRevisionLabel: kv.Name + "-1"},
			OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(sts, appsv1.SchemeGroupVersion.WithKind("StatefulSet"))}},
			Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: keyValueContainerName, Image: "valkey/valkey:8",
				Args: valkeyContainerArgs(sts.Spec.Template.Spec.Containers)}}}}
		Expect(admin.Create(ctx, pod)).To(Succeed())
		pod.Status = corev1.PodStatus{PodIP: "10.0.0.7", ContainerStatuses: []corev1.ContainerStatus{{Name: keyValueContainerName,
			ContainerID: "containerd://valkey", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}}}}
		Expect(admin.Status().Update(ctx, pod)).To(Succeed())
		awaitOperatorPodAdmission(operator, pod)

		var dialed []string
		r := &KeyValueReconciler{Client: operator, Scheme: admin.Scheme(),
			setMaxclients: func(_ context.Context, _ *corev1.Pod, _ *corev1.Secret, maxclients string) error {
				dialed = append(dialed, maxclients)
				return nil
			}}
		pass := func() {
			current := &appsv1.StatefulSet{}
			Expect(operator.Get(ctx, client.ObjectKeyFromObject(sts), current)).To(Succeed())
			Expect(r.reconcileKeyValueMaxclients(ctx, kv, current, &corev1.Secret{}, intent)).To(BeFalse())
		}
		pass()
		pass()
		Expect(dialed).To(Equal([]string{"260"}), "a settled store was dialed again")
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(sts), sts)).To(Succeed())
		Expect(sts.Annotations).To(HaveKeyWithValue(annotKVMaxclients, "260/containerd://valkey-0"))
	})
})
