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
	"path/filepath"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	policyv1 "k8s.io/api/policy/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The rules of operator-workload-admission.yaml this file holds, by message.
const (
	serviceNamespaceRule = "the bex operator may mutate Services only in canonical tenant hosting or legacy bootstrap namespaces"
	objectNamespaceRule  = "the bex operator may mutate managed objects only in canonical tenant hosting or legacy bootstrap namespaces, and only NetworkPolicies in bex-build and kpack objects in bex-build-kpack"
	pooledSliceRule      = "a PgBouncer EndpointSlice may list only Pods of its own namespace on port 5432"
	poolerTemplateRule   = "a Pooler may choose no ServiceAccount, and its Pod template may set only the PgBouncer container's command and resources and the priority class bex-datastore"
	clusterPodRule       = "a Cluster may not patch its Pods, place them on chosen nodes, change their security context, identity or volumes, or name a priority class but bex-datastore"
	serviceExposureRule  = "a Service the bex operator writes, or asks CloudNativePG for, has the type ClusterIP or ExternalName and no external IPs"
	imagePlacementRule   = "a kpack Image may place its builds only on the tenant pool, tolerating only the build-only pool's taint, with no affinity, runtime class, scheduler, service binding or volume cache"
)

// operatorRefusal is the message of the admission rule that refused a write,
// "" when the write was admitted, and the whole error when something else
// refused it.
func operatorRefusal(err error) string {
	if err == nil {
		return ""
	}
	if _, rule, ok := strings.Cut(err.Error(), "denied request: "); ok && apierrors.IsForbidden(err) {
		return rule
	}
	return err.Error()
}

var _ = Describe("Operator datastore and build object admission", func() {
	It("holds CloudNativePG's and kpack's Pods, PgBouncer's endpoints and bex-build to what the operator writes", func() {
		const workspace = "tea-00000000000000000000"
		admin, operator := operatorAdmissionServer(
			filepath.Join("testdata", "postgresql.cnpg.io_poolers.yaml"),
			filepath.Join("..", "..", "..", "..", "deploy", "gitops", "charts", "kpack", "upstream", "release-0.18.0.yaml"))
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: workspace, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
			"app.bex.co/regime": "hosting", labelWorkspace: workspace,
		}}})).To(Succeed())
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "bex-system"}})).To(Succeed())
		for _, object := range yamlObjects("../../../../deploy/gitops/base/build-boundary.yaml") {
			if object.GetKind() == "Namespace" {
				Expect(admin.Create(ctx, object)).To(Succeed())
			}
		}

		object := func(gvk schema.GroupVersionKind, namespace, name string, spec map[string]any) *unstructured.Unstructured {
			o := &unstructured.Unstructured{}
			o.SetGroupVersionKind(gvk)
			o.SetNamespace(namespace)
			o.SetName(name)
			if spec != nil {
				o.Object["spec"] = spec
			}
			return o
		}
		create := func(o client.Object) error {
			return operator.Create(ctx, o.DeepCopyObject().(client.Object), client.DryRunAll)
		}
		type refusal struct {
			err  error
			rule string
		}
		refused := map[string]refusal{}

		service := func(namespace string, spec corev1.ServiceSpec) *corev1.Service {
			return &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "svc", Namespace: namespace}, Spec: spec}
		}
		clusterIP := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 80}}}
		// Both policies are active once each has refused a platform namespace.
		for _, probe := range []client.Object{service("bex-system", clusterIP), object(cnpgClusterGVK, "bex-system", "db", map[string]any{})} {
			Eventually(func() string { return operatorRefusal(create(probe)) }, 20*time.Second, 100*time.Millisecond).
				Should(HavePrefix("the bex operator may mutate"), "%T", probe)
		}

		By("writing in bex-build only NetworkPolicies, and in bex-build-kpack only kpack's objects")
		slice := func(namespace string, pods ...corev1.Pod) *discoveryv1.EndpointSlice {
			return pooledEndpointSlice(&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "db", Namespace: namespace, UID: "svc-uid"}}, pods)
		}
		egressPolicy := func(namespace string) *networkingv1.NetworkPolicy {
			return &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: buildEgressPolicyName("web"), Namespace: namespace}}
		}
		for _, namespace := range []string{"bex-build", kpackBuildNamespace} {
			refused["a Service in "+namespace] = refusal{create(service(namespace, clusterIP)), serviceNamespaceRule}
			refused["an ExternalName Service in "+namespace] = refusal{
				create(service(namespace, corev1.ServiceSpec{Type: corev1.ServiceTypeExternalName, ExternalName: "db.example.test"})), serviceNamespaceRule}
			meta := metav1.ObjectMeta{Name: "extra", Namespace: namespace}
			for kind, o := range map[string]client.Object{
				"an Ingress":            &networkingv1.Ingress{ObjectMeta: meta, Spec: networkingv1.IngressSpec{DefaultBackend: ingressBackend("svc")}},
				"a PodDisruptionBudget": &policyv1.PodDisruptionBudget{ObjectMeta: meta},
				"a PersistentVolumeClaim": &corev1.PersistentVolumeClaim{ObjectMeta: meta, Spec: corev1.PersistentVolumeClaimSpec{
					AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
					Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")}}}},
				"an EndpointSlice": slice(namespace),
				"a Cluster":        object(cnpgClusterGVK, namespace, "db", map[string]any{}),
				"a Pooler":         object(cnpgPoolerGVK, namespace, "db", map[string]any{}),
			} {
				refused[kind+" in "+namespace] = refusal{create(o), objectNamespaceRule}
			}
		}
		image := kpackAdmissionImage()
		Expect(operator.Create(ctx, image)).To(Succeed())
		Expect(operator.Delete(ctx, image)).To(Succeed())
		// One that an earlier operator wrote beside the build Jobs still goes.
		beside := kpackAdmissionImage()
		beside.SetNamespace("bex-build")
		refused["an Image in bex-build"] = refusal{create(beside), objectNamespaceRule}
		Expect(admin.Create(ctx, beside)).To(Succeed())
		Expect(operator.Delete(ctx, beside)).To(Succeed())
		refused["a NetworkPolicy in bex-build-kpack"] = refusal{create(egressPolicy(kpackBuildNamespace)), objectNamespaceRule}
		egress := egressPolicy("bex-build")
		Expect(operator.Create(ctx, egress)).To(Succeed())
		egress.Labels = map[string]string{"admission-test": "update"}
		Expect(operator.Update(ctx, egress)).To(Succeed())
		Expect(operator.Delete(ctx, egress)).To(Succeed())

		By("placing kpack's builds only where the operator's Image does")
		buildOnly := map[string]any{"key": "bex.co/build-only", "operator": "Exists"}
		for name, change := range map[string]struct {
			value any
			path  []string
		}{
			"no node selector":                   {map[string]any{}, []string{"build", "nodeSelector"}},
			"another pool":                       {map[string]any{"bex.co/pool": "platform"}, []string{"build", "nodeSelector"}},
			"a second node label":                {map[string]any{"bex.co/pool": "tenant", "kubernetes.io/hostname": "node-1"}, []string{"build", "nodeSelector"}},
			"a toleration of every taint":        {[]any{map[string]any{"operator": "Exists"}}, []string{"build", "tolerations"}},
			"a second toleration":                {[]any{buildOnly, map[string]any{"key": "bex.co/sandbox", "operator": "Exists"}}, []string{"build", "tolerations"}},
			"an affinity":                        {map[string]any{}, []string{"build", "affinity"}},
			"a runtime class":                    {"gvisor", []string{"build", "runtimeClassName"}},
			"a scheduler":                        {"other", []string{"build", "schedulerName"}},
			"a service binding":                  {[]any{map[string]any{"kind": "Secret", "name": "s"}}, []string{"build", "services"}},
			"a CNB binding":                      {[]any{map[string]any{"name": "b"}}, []string{"build", "cnbBindings"}},
			"a volume cache":                     {map[string]any{"volume": map[string]any{"size": "1Gi"}}, []string{"cache"}},
			"a volume cache beside the registry": {map[string]any{"size": "1Gi"}, []string{"cache", "volume"}},
			"no build section":                   {nil, []string{"build"}},
		} {
			bad := kpackAdmissionImage()
			path := append([]string{"spec"}, change.path...)
			if change.value == nil {
				unstructured.RemoveNestedField(bad.Object, path...)
			} else {
				Expect(unstructured.SetNestedField(bad.Object, change.value, path...)).To(Succeed(), name)
			}
			refused["an Image with "+name] = refusal{create(bad), imagePlacementRule}
			// One an administrator stored is deleted whatever it holds.
			bad.SetName("stored")
			Expect(admin.Create(ctx, bad)).To(Succeed(), name)
			Expect(operator.Delete(ctx, bad)).To(Succeed(), name)
		}

		By("listing only PgBouncer Pods of the slice's namespace on their port")
		pod := pgbouncerPod("pooler-1", workspace, "db", "pooler", "10.0.0.7", true)
		pooled := slice(workspace, *pod)
		Expect(create(slice(workspace))).To(Succeed(), "a slice with no PgBouncer up, which has no ports")
		Expect(operator.Create(ctx, pooled)).To(Succeed(), "a slice with one PgBouncer")
		for name, change := range map[string]func(*discoveryv1.EndpointSlice){
			"on another port":       func(s *discoveryv1.EndpointSlice) { s.Ports[0].Port = new(int32(10250)) },
			"on every port":         func(s *discoveryv1.EndpointSlice) { s.Ports[0].Port = nil },
			"on another named port": func(s *discoveryv1.EndpointSlice) { s.Ports[0].Name = new("metrics") },
			"over UDP":              func(s *discoveryv1.EndpointSlice) { s.Ports[0].Protocol = new(corev1.ProtocolUDP) },
			"on a second port": func(s *discoveryv1.EndpointSlice) {
				s.Ports = append(s.Ports, discoveryv1.EndpointPort{Name: new("x"), Port: new(int32(80))})
			},
			"with no target":           func(s *discoveryv1.EndpointSlice) { s.Endpoints[0].TargetRef = nil },
			"targeting a Node":         func(s *discoveryv1.EndpointSlice) { s.Endpoints[0].TargetRef.Kind = "Node" },
			"targeting another tenant": func(s *discoveryv1.EndpointSlice) { s.Endpoints[0].TargetRef.Namespace = "default" },
			"with a second bare target": func(s *discoveryv1.EndpointSlice) {
				s.Endpoints = append(s.Endpoints, discoveryv1.Endpoint{Addresses: []string{"10.0.0.8"}})
			},
		} {
			bad := pooled.DeepCopy()
			change(bad)
			refused["an EndpointSlice updated "+name] = refusal{operator.Update(ctx, bad, client.DryRunAll), pooledSliceRule}
			fresh := bad.DeepCopy()
			fresh.ObjectMeta = slice(workspace).ObjectMeta
			fresh.Labels[discoveryv1.LabelServiceName], fresh.Name = "other", "other"+pooledEndpointsSuffix
			refused["an EndpointSlice created "+name] = refusal{create(fresh), pooledSliceRule}
		}
		named := slice(workspace)
		named.AddressType, named.Endpoints = discoveryv1.AddressTypeFQDN, []discoveryv1.Endpoint{{Addresses: []string{"db.example.test"},
			TargetRef: &corev1.ObjectReference{Kind: "Pod", Namespace: workspace, Name: "pooler-1"}}}
		refused["an EndpointSlice of names"] = refusal{create(named), pooledSliceRule}

		By("writing every Cluster, read replica and Pooler the operator builds, twice")
		databases := &DatabaseReconciler{Client: operator, Scheme: admin.Scheme()}
		cluster, pooler := &unstructured.Unstructured{}, object(cnpgPoolerGVK, workspace, poolerName("dpg-0"), nil)
		built := 0
		for _, tier := range []string{"free", "basic-256mb", "pro-4gb"} {
			for _, ha := range []bool{false, true} {
				db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("dpg-%d", built), Namespace: workspace, UID: "db-uid",
					Labels: map[string]string{labelWorkspace: workspace, labelEnvironment: "evm-1"}},
					Spec: appv1alpha1.DatabaseSpec{Name: "db", Plan: tier, Pooler: true}}
				plan, gb := resolvePlan(db.Spec)
				params := clusterParams{name: db.Name, plan: plan, storageGB: gb, version: "17", dbname: "d", owner: "d_user", namespace: workspace,
					highAvailability: ha, pooled: true, creating: true, serverAltDNSNames: []string{"db.example.test"}, store: &testStore, backupServerName: "s"}
				if ha {
					params.recovery = &appv1alpha1.DatabaseRecovery{SourceDatabase: "src", TargetTime: "2026-12-01T00:00:00Z"}
					params.serverTLSSecret, params.serverCASecret = "tls", "ca"
				}
				spec := cnpgClusterSpec(params)
				primary := object(cnpgClusterGVK, workspace, db.Name, nil)
				replica := object(cnpgClusterGVK, workspace, db.Name+"-rr", nil)
				for o, desired := range map[*unstructured.Unstructured]map[string]any{
					primary: spec, replica: readReplicaClusterSpec(db, "one", spec, nil),
				} {
					Expect(projectUnstructuredSpec(o, desired)).To(Succeed())
					Expect(operator.Create(ctx, o)).To(Succeed(), o.GetName())
				}
				// Suspend, and the status write that hands over to a standby.
				setLifecycleAnnotations(primary, true, "2026-12-27T00:00:00Z")
				Expect(operator.Update(ctx, primary)).To(Succeed(), db.Name)
				before := primary.DeepCopy()
				Expect(unstructured.SetNestedField(primary.Object, db.Name+"-2", "status", "targetPrimary")).To(Succeed())
				Expect(operator.Status().Patch(ctx, primary, client.MergeFrom(before))).To(Succeed(), db.Name)
				for _, certificate := range []string{"abcd", "ef01"} {
					Expect(databases.upsertPooler(ctx, db, primary, poolerName(db.Name), plan, certificate, nil)).To(Succeed(), db.Name)
				}
				cluster = primary
				built++
			}
		}
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(pooler), pooler)).To(Succeed())
		template, _, _ := unstructured.NestedMap(pooler.Object, "spec", "template", "spec")
		Expect(template).To(HaveKey("containers"), "the Pooler under admission carries the operator's template")

		By("shaping CloudNativePG's Pods no further")
		// Each change is refused on a stored object and on a new one.
		forge := func(stored *unstructured.Unstructured, name, rule string, change func(*unstructured.Unstructured)) {
			bad := stored.DeepCopy()
			change(bad)
			refused[name+", updated"] = refusal{operator.Update(ctx, bad, client.DryRunAll), rule}
			spec, _, _ := unstructured.NestedMap(bad.Object, "spec")
			fresh := object(bad.GroupVersionKind(), workspace, "fresh", spec)
			fresh.SetAnnotations(bad.GetAnnotations())
			refused[name+", created"] = refusal{create(fresh), rule}
		}
		set := func(value any, path ...string) func(*unstructured.Unstructured) {
			return func(o *unstructured.Unstructured) {
				GinkgoHelper()
				Expect(unstructured.SetNestedField(o.Object, value, path...)).To(Succeed())
			}
		}
		for _, field := range []string{"projectedVolumeTemplate", "podSecurityContext", "securityContext", "seccompProfile", "serviceAccountName",
			"serviceAccountTemplate", "schedulerName", "env", "envFrom", "ephemeralVolumeSource", "tablespaces"} {
			forge(cluster, "a Cluster with "+field, clusterPodRule, set("x", "spec", field))
		}
		for _, field := range []string{"tolerations", "nodeSelector", "nodeAffinity"} {
			forge(cluster, "a Cluster with affinity."+field, clusterPodRule, set("x", "spec", "affinity", field))
		}
		forge(cluster, "a Cluster with another priority class", clusterPodRule, set("system-node-critical", "spec", "priorityClassName"))
		patchedPods := func(o *unstructured.Unstructured) { o.SetAnnotations(map[string]string{"cnpg.io/podPatch": "[]"}) }
		forge(cluster, "a Cluster with a Pod patch", clusterPodRule, patchedPods)

		for field, value := range map[string]any{
			"hostNetwork": true, "hostPID": true, "hostIPC": true, "nodeName": "node-1",
			"nodeSelector":       map[string]any{"bex.co/pool": "platform"},
			"tolerations":        []any{map[string]any{"key": "node-role.kubernetes.io/control-plane", "operator": "Exists"}},
			"volumes":            []any{map[string]any{"name": "v", "nfs": map[string]any{"server": "nfs.example.test", "path": "/"}}},
			"initContainers":     []any{map[string]any{"name": "init"}},
			"serviceAccountName": "other", "securityContext": map[string]any{"runAsUser": int64(0)},
			"priorityClassName": "system-node-critical",
		} {
			forge(pooler, "a Pooler template with "+field, poolerTemplateRule, set(value, "spec", "template", "spec", field))
		}
		containers := func(change func([]any) []any) func(*unstructured.Unstructured) {
			return func(o *unstructured.Unstructured) {
				GinkgoHelper()
				live, _, err := unstructured.NestedSlice(o.Object, "spec", "template", "spec", "containers")
				Expect(err).NotTo(HaveOccurred())
				Expect(live).To(HaveLen(1))
				set(change(live), "spec", "template", "spec", "containers")(o)
			}
		}
		forge(pooler, "a Pooler template with a second container", poolerTemplateRule, containers(func(live []any) []any {
			return append(live, map[string]any{"name": "other"})
		}))
		for field, value := range map[string]any{
			"image": "example.test/other:1", "securityContext": map[string]any{"privileged": true}, "volumeMounts": []any{}, "env": []any{},
		} {
			forge(pooler, "a Pooler template whose PgBouncer sets "+field, poolerTemplateRule, containers(func(live []any) []any {
				live[0].(map[string]any)[field] = value
				return live
			}))
		}
		forge(pooler, "a Pooler with a ServiceAccount", poolerTemplateRule, set("other", "spec", "serviceAccountName"))
		forge(pooler, "a Pooler with a ServiceAccount and no template", poolerTemplateRule, func(o *unstructured.Unstructured) {
			unstructured.RemoveNestedField(o.Object, "spec", "template")
			set("other", "spec", "serviceAccountName")(o)
		})

		By("reaching every Service inside the cluster alone")
		second := func(spec map[string]any) func(*unstructured.Unstructured) {
			return func(o *unstructured.Unstructured) {
				GinkgoHelper()
				live, _, err := unstructured.NestedSlice(o.Object, "spec", "managed", "services", "additional")
				Expect(err).NotTo(HaveOccurred())
				Expect(live).To(HaveLen(1), "the private host")
				set(append(live, map[string]any{"selectorType": cnpgReadWrite, "serviceTemplate": map[string]any{
					"metadata": map[string]any{"name": "second"}, "spec": spec}}), "spec", "managed", "services", "additional")(o)
			}
		}
		inside := service(workspace, clusterIP)
		Expect(operator.Create(ctx, inside)).To(Succeed())
		for name, outside := range map[string]corev1.ServiceSpec{
			"a load balancer": {Type: corev1.ServiceTypeLoadBalancer}, "a node port": {Type: corev1.ServiceTypeNodePort}, "an external IP": {ExternalIPs: []string{"192.0.2.1"}},
		} {
			outside.Ports = clusterIP.Ports
			fresh := service(workspace, outside)
			fresh.Name = "outside"
			refused["a Service with "+name+", created"] = refusal{create(fresh), serviceExposureRule}
			changed := inside.DeepCopy()
			changed.Spec.Type, changed.Spec.ExternalIPs = cmp.Or(outside.Type, changed.Spec.Type), outside.ExternalIPs
			refused["a Service with "+name+", updated"] = refusal{operator.Update(ctx, changed, client.DryRunAll), serviceExposureRule}

			spec, err := runtime.DefaultUnstructuredConverter.ToUnstructured(&outside)
			Expect(err).NotTo(HaveOccurred())
			forge(pooler, "a Pooler's Service with "+name, serviceExposureRule, set(spec, "spec", "serviceTemplate", "spec"))
			forge(cluster, "a Cluster's second Service with "+name, serviceExposureRule, second(spec))

			// One an administrator stored may change in every other way.
			exposed := object(cnpgClusterGVK, workspace, "exposed", cluster.DeepCopy().Object["spec"].(map[string]any))
			second(spec)(exposed)
			Expect(admin.Create(ctx, fresh)).To(Succeed(), name)
			Expect(admin.Create(ctx, exposed)).To(Succeed(), name)
			for _, stored := range []client.Object{fresh, exposed} {
				stored.SetLabels(map[string]string{"admission-test": "update"})
				Expect(operator.Update(ctx, stored)).To(Succeed(), "%T with %s", stored, name)
				Expect(operator.Delete(ctx, stored)).To(Succeed(), "%T with %s", stored, name)
			}
		}

		// A stored object is deleted whatever it holds.
		forged := object(cnpgClusterGVK, workspace, "forged", map[string]any{"env": []any{}})
		patchedPods(forged)
		for _, stored := range []*unstructured.Unstructured{
			forged, object(cnpgPoolerGVK, workspace, "forged", map[string]any{"serviceAccountName": "other"}),
		} {
			Expect(admin.Create(ctx, stored)).To(Succeed())
			Expect(operator.Delete(ctx, stored)).To(Succeed(), "%s delete", stored.GetKind())
		}

		var wrong []string
		for name, write := range refused {
			if got := operatorRefusal(write.err); got != write.rule {
				wrong = append(wrong, fmt.Sprintf("%s: %s", name, cmp.Or(got, "admitted")))
			}
		}
		slices.Sort(wrong)
		Expect(wrong).To(BeEmpty(), "each write must be refused by its rule of operator-workload-admission.yaml")
	})
})
