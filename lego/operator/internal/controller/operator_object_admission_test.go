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
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv1 "k8s.io/api/autoscaling/v1"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apiresource "k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	operatorIdentity   = "system:serviceaccount:bex-system:bex-controller-manager"
	operatorRoleFile   = "../../config/rbac/role.yaml"
	operatorPolicyGlob = "../../../../deploy/gitops/base/operator-*-admission.yaml"
)

// yamlObjects decodes every document of a manifest.
func yamlObjects(path string) []*unstructured.Unstructured {
	GinkgoHelper()
	file, err := os.Open(path)
	Expect(err).NotTo(HaveOccurred())
	defer file.Close() //nolint:errcheck // read-only
	decoder := yaml.NewYAMLOrJSONDecoder(file, 4096)
	var objects []*unstructured.Unstructured
	for {
		object := &unstructured.Unstructured{}
		err := decoder.Decode(object)
		if err == io.EOF {
			return objects
		}
		Expect(err).NotTo(HaveOccurred(), path)
		if len(object.Object) > 0 {
			objects = append(objects, object)
		}
	}
}

// operatorPolicies returns the deployed policies that hold every request of
// the operator's identity they match: they select on nothing else, fail
// closed, and an unscoped binding denies.
func operatorPolicies() []admissionregistrationv1.ValidatingAdmissionPolicy {
	GinkgoHelper()
	paths, err := filepath.Glob(operatorPolicyGlob)
	Expect(err).NotTo(HaveOccurred())
	var policies []admissionregistrationv1.ValidatingAdmissionPolicy
	denied := map[string]bool{}
	for _, path := range paths {
		for _, object := range yamlObjects(path) {
			switch object.GetKind() {
			case "ValidatingAdmissionPolicy":
				var policy admissionregistrationv1.ValidatingAdmissionPolicy
				Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, &policy)).To(Succeed())
				match := policy.Spec.MatchConstraints
				if len(policy.Spec.MatchConditions) == 1 &&
					policy.Spec.MatchConditions[0].Expression == "request.userInfo.username == '"+operatorIdentity+"'" &&
					policy.Spec.FailurePolicy != nil && *policy.Spec.FailurePolicy == admissionregistrationv1.Fail &&
					match.NamespaceSelector == nil && match.ObjectSelector == nil && len(match.ExcludeResourceRules) == 0 {
					policies = append(policies, policy)
				}
			case "ValidatingAdmissionPolicyBinding":
				var binding admissionregistrationv1.ValidatingAdmissionPolicyBinding
				Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, &binding)).To(Succeed())
				if binding.Spec.MatchResources == nil && slices.Contains(binding.Spec.ValidationActions, admissionregistrationv1.Deny) {
					denied[binding.Spec.PolicyName] = true
				}
			}
		}
	}
	return slices.DeleteFunc(policies, func(p admissionregistrationv1.ValidatingAdmissionPolicy) bool { return !denied[p.Name] })
}

// ungovernedGrants lists each write roles grant that no policy matches.
func ungovernedGrants(roles []rbacv1.ClusterRole, policies []admissionregistrationv1.ValidatingAdmissionPolicy) []string {
	operations := map[string][]admissionregistrationv1.OperationType{
		"create": {admissionregistrationv1.Create}, "update": {admissionregistrationv1.Update}, "patch": {admissionregistrationv1.Update},
		"delete": {admissionregistrationv1.Delete}, "deletecollection": {admissionregistrationv1.Delete},
		"get": nil, "list": nil, "watch": nil,
	}
	governed := func(group, resource string, operation admissionregistrationv1.OperationType) bool {
		parent, _, sub := strings.Cut(resource, "/")
		for _, policy := range policies {
			for _, rule := range policy.Spec.MatchConstraints.ResourceRules {
				if len(rule.ResourceNames) == 0 && slices.Contains(rule.APIGroups, group) && slices.Contains(rule.Operations, operation) &&
					(slices.Contains(rule.Resources, resource) || (sub && slices.Contains(rule.Resources, parent+"/*"))) {
					return true
				}
			}
		}
		return false
	}
	var missing []string
	for _, role := range roles {
		for _, rule := range role.Rules {
			for _, verb := range rule.Verbs {
				writes, known := operations[verb]
				if !known { // a wildcard or a special verb needs a decision of its own
					missing = append(missing, fmt.Sprintf("%s %v/%v", verb, rule.APIGroups, rule.Resources))
				}
				for _, group := range rule.APIGroups {
					for _, resource := range rule.Resources {
						for _, operation := range writes {
							if !governed(group, resource, operation) {
								missing = append(missing, fmt.Sprintf("%s %s/%s", verb, group, resource))
							}
						}
					}
				}
			}
		}
	}
	return missing
}

// operatorAdmissionServer starts an API server with the policies that hold the
// operator's identity and the CRDs it writes, crds added, and returns its
// administrator and the operator.
func operatorAdmissionServer(crds ...string) (admin, operator client.Client) {
	GinkgoHelper()
	env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir(), ErrorIfCRDPathMissing: true,
		CRDDirectoryPaths: append([]string{filepath.Join("..", "..", "config", "crd", "bases"), filepath.Join("testdata", "crds")}, crds...)}
	DeferCleanup(env.Stop)
	config, err := env.Start()
	Expect(err).NotTo(HaveOccurred())
	config.QPS, config.Burst = 100, 200
	admin, err = client.New(config, client.Options{Scheme: k8sClient.Scheme()})
	Expect(err).NotTo(HaveOccurred())

	paths, err := filepath.Glob(operatorPolicyGlob)
	Expect(err).NotTo(HaveOccurred())
	for _, path := range append(paths, operatorRoleFile) {
		for _, object := range yamlObjects(path) {
			Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
		}
	}
	// The operator runs with its own ClusterRole. The second role holds the
	// Secret access its namespaced Roles give it, and writes its ClusterRole
	// leaves out, so that a denial is the policy's and not RBAC's.
	Expect(admin.Create(ctx, &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "object-admission-test"}, Rules: []rbacv1.PolicyRule{
		{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"*"}},
		{APIGroups: []string{"apps"}, Resources: []string{"daemonsets"}, Verbs: []string{"create", "patch", "delete"}},
		{APIGroups: []string{"barmancloud.cnpg.io"}, Resources: []string{"objectstores"}, Verbs: []string{"delete"}},
	}})).To(Succeed())
	for _, role := range []string{"manager-role", "object-admission-test"} {
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: role},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: operatorIdentity}}})).To(Succeed(), role)
	}
	operatorConfig := rest.CopyConfig(config)
	operatorConfig.Impersonate.UserName = operatorIdentity
	operator, err = client.New(operatorConfig, client.Options{Scheme: admin.Scheme()})
	Expect(err).NotTo(HaveOccurred())
	return admin, operator
}

var _ = Describe("Operator object admission", func() {
	It("matches every write the operator's ClusterRole grants", func() {
		// The grants no policy needs to hold, each with its reason.
		exempt := map[string]string{
			"create /events": "an Event is a record nothing acts on",
			"patch /events":  "an Event is a record nothing acts on",
			"update /events": "an Event is a record nothing acts on",
		}
		roles, policies := parseClusterRoles(operatorRoleFile), operatorPolicies()
		Expect(roles).NotTo(BeEmpty())
		var missing []string
		for _, grant := range ungovernedGrants(roles, policies) {
			if exempt[grant] == "" {
				missing = append(missing, grant)
			}
		}
		Expect(missing).To(BeEmpty(), "add each to a policy in deploy/gitops/base/operator-workload-admission.yaml that admits only what its controller writes, or exempt it here with a reason")

		// The check sees a resource leave a policy, and a write leave its rule.
		without := func(change func(*admissionregistrationv1.NamedRuleWithOperations)) []string {
			changed := make([]admissionregistrationv1.ValidatingAdmissionPolicy, 0, len(policies))
			for i := range policies {
				policy := policies[i].DeepCopy()
				for j := range policy.Spec.MatchConstraints.ResourceRules {
					change(&policy.Spec.MatchConstraints.ResourceRules[j])
				}
				changed = append(changed, *policy)
			}
			return ungovernedGrants(roles, changed)
		}
		Expect(without(func(r *admissionregistrationv1.NamedRuleWithOperations) {
			r.Resources = slices.DeleteFunc(r.Resources, func(s string) bool { return s == "endpointslices" })
		})).To(ContainElement("create discovery.k8s.io/endpointslices"))
		Expect(without(func(r *admissionregistrationv1.NamedRuleWithOperations) {
			if slices.Contains(r.Resources, "objectstores") {
				r.Operations = []admissionregistrationv1.OperationType{admissionregistrationv1.Delete}
			}
		})).To(ContainElement("patch barmancloud.cnpg.io/objectstores"))
	})

	It("admits what the controllers write and nothing else of those kinds", func() {
		const workspace = "tea-00000000000000000000"
		admin, operator := operatorAdmissionServer()
		create := func(objects ...client.Object) {
			GinkgoHelper()
			for _, object := range objects {
				Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
			}
		}

		tenant := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: workspace, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
			"app.bex.co/regime": "hosting", labelWorkspace: workspace,
		}}}
		create(tenant, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "bex-system"}}, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "auth"}})

		// The SNI proxies as they are deployed.
		var proxies []*appsv1.DaemonSet
		for _, name := range []string{"kv-sni-proxy", "pg-sni-proxy"} {
			for _, object := range yamlObjects(filepath.Join("..", "..", "config", name, "daemonset.yaml")) {
				if object.GetKind() != "DaemonSet" {
					continue
				}
				ds := &appsv1.DaemonSet{}
				Expect(runtime.DefaultUnstructuredConverter.FromUnstructured(object.Object, ds)).To(Succeed())
				ds.Name, ds.Namespace = "bex-"+name, "bex-system"
				metav1.SetMetaDataAnnotation(&ds.ObjectMeta, "argocd.argoproj.io/tracking-id", "bex-operator")
				create(ds)
				proxies = append(proxies, ds)
			}
		}
		Expect(proxies).To(HaveLen(2))
		other := proxies[0].DeepCopy()
		other.ObjectMeta = metav1.ObjectMeta{Name: "bex-other", Namespace: "bex-system"}
		foreign := proxies[0].DeepCopy()
		foreign.ObjectMeta = metav1.ObjectMeta{Name: "bex-kv-sni-proxy", Namespace: "auth"}
		create(other, foreign)

		store := func(namespace, name string) *unstructured.Unstructured {
			object := &unstructured.Unstructured{Object: map[string]any{"spec": map[string]any{
				"configuration": map[string]any{"destinationPath": "s3://example/postgres", "endpointURL": "https://s3.example.test",
					"s3Credentials": map[string]any{"inheritFromIAMRole": true}},
			}}}
			object.SetGroupVersionKind(barmanCloudObjectStoreGVK)
			object.SetNamespace(namespace)
			object.SetName(name)
			return object
		}
		pooledSlice := func(namespace, service string) *discoveryv1.EndpointSlice {
			return pooledEndpointSlice(&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: service, Namespace: namespace, UID: "svc-uid"}}, nil)
		}
		budget := func(namespace string) *policyv1.PodDisruptionBudget {
			return &policyv1.PodDisruptionBudget{ObjectMeta: metav1.ObjectMeta{Name: "budget", Namespace: namespace},
				Spec: policyv1.PodDisruptionBudgetSpec{Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"a": "b"}}}}
		}
		job := func(namespace string) *appv1alpha1.AppJob {
			return &appv1alpha1.AppJob{ObjectMeta: metav1.ObjectMeta{Name: "job-admission", Namespace: namespace},
				Spec: appv1alpha1.AppJobSpec{AppName: "gone", Kind: appv1alpha1.AppJobKindCommand, Command: "true", Tier: "starter",
					Release: appv1alpha1.AppJobRelease{Generation: 1}}}
		}

		// Every refusal comes first and is retried, so that each policy is known
		// to be active before the writes it must admit.
		denied := func(policy, scenario string, write func() error) {
			GinkgoHelper()
			Eventually(write, 20*time.Second, 100*time.Millisecond).Should(MatchError(ContainSubstring(policy)), scenario)
		}
		// changed writes as the controllers do: an EndpointSlice by update, which
		// is all their role grants, and every other kind by patch.
		changed := func(object client.Object, change func(client.Object)) func() error {
			return func() error {
				current := object.DeepCopyObject().(client.Object)
				if err := admin.Get(ctx, client.ObjectKeyFromObject(object), current); err != nil {
					return err
				}
				before := current.DeepCopyObject().(client.Object)
				change(current)
				if _, slice := current.(*discoveryv1.EndpointSlice); slice {
					return operator.Update(ctx, current, client.DryRunAll)
				}
				return operator.Patch(ctx, current, client.MergeFrom(before), client.DryRunAll)
			}
		}
		created := func(object client.Object) func() error {
			return func() error { return operator.Create(ctx, object.DeepCopyObject().(client.Object), client.DryRunAll) }
		}
		deleted := func(object client.Object) func() error {
			return func() error { return operator.Delete(ctx, object, client.DryRunAll) }
		}
		label := func(o client.Object) { o.SetLabels(map[string]string{"x": "y"}) }

		const daemonSets, objects, services = "bex-operator-daemonsets", "bex-operator-object-namespaces", "bex-operator-service-namespaces"
		stamp := func(o client.Object) { o.SetAnnotations(map[string]string{NewPodsReadyAnnotation: "1/1"}) }
		for _, ds := range proxies {
			for scenario, change := range map[string]func(client.Object){
				"image": func(o client.Object) {
					o.(*appsv1.DaemonSet).Spec.Template.Spec.Containers[0].Image = "example.test/other:1"
				},
				"host PID":          func(o client.Object) { o.(*appsv1.DaemonSet).Spec.Template.Spec.HostPID = true },
				"rollout strategy":  func(o client.Object) { o.(*appsv1.DaemonSet).Spec.MinReadySeconds = 60 },
				"label":             label,
				"finalizer":         func(o client.Object) { o.SetFinalizers([]string{"bex.co/hold"}) },
				"annotation":        func(o client.Object) { o.GetAnnotations()["x"] = "y" },
				"annotation change": func(o client.Object) { o.GetAnnotations()["argocd.argoproj.io/tracking-id"] = "other" },
				"annotation drop":   func(o client.Object) { delete(o.GetAnnotations(), "argocd.argoproj.io/tracking-id") },
				"owner": func(o client.Object) {
					o.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "v1", Kind: "ConfigMap", Name: "x", UID: "x"}})
				},
				"stamp with a spec change": func(o client.Object) {
					o.GetAnnotations()[NewPodsReadyAnnotation] = "1/1"
					o.(*appsv1.DaemonSet).Spec.Template.Spec.HostNetwork = true
				},
			} {
				denied(daemonSets, ds.Name+" "+scenario, changed(ds, change))
			}
			denied(daemonSets, ds.Name+" delete", deleted(ds))
		}
		denied(daemonSets, "stamp on another DaemonSet", changed(other, stamp))
		denied(daemonSets, "stamp outside bex-system", changed(foreign, stamp))
		fresh := other.DeepCopy()
		fresh.ObjectMeta = metav1.ObjectMeta{Name: "bex-new", Namespace: "bex-system"}
		denied(daemonSets, "create", created(fresh))

		source := store("default", tenantBackupObjectStoreName)
		redirect := func(o client.Object) {
			Expect(unstructured.SetNestedField(o.(*unstructured.Unstructured).Object, "https://other.example.test", "spec", "configuration", "endpointURL")).To(Succeed())
		}
		for _, object := range []*unstructured.Unstructured{source, store("bex-system", "bex-db"), store("auth", "auth-dbs"),
			store("auth", tenantBackupObjectStoreName), store(workspace, "other")} {
			scenario := "ObjectStore " + object.GetNamespace() + "/" + object.GetName()
			denied(objects, scenario+" create", created(object))
			create(object)
			denied(objects, scenario+" patch", changed(object, redirect))
			denied(objects, scenario+" delete", deleted(object))
		}

		for _, namespace := range []string{"bex-system", "auth"} {
			for _, object := range []client.Object{pooledSlice(namespace, "db"), budget(namespace)} {
				scenario := fmt.Sprintf("%T in %s", object, namespace)
				denied(objects, scenario+" create", created(object))
				create(object)
				denied(objects, scenario+" update", changed(object, func(o client.Object) { o.SetAnnotations(map[string]string{"x": "y"}) }))
				denied(objects, scenario+" delete", deleted(object))
			}
			platformJob := job(namespace)
			create(platformJob)
			denied(objects, "AppJob update in "+namespace, changed(platformJob, label))
			denied(objects, "AppJob delete in "+namespace, deleted(platformJob))
			denied(objects, "AppJob status in "+namespace, func() error {
				current := platformJob.DeepCopy()
				current.Status.Phase = appv1alpha1.AppJobFailed
				return operator.Status().Update(ctx, current, client.DryRunAll)
			})
		}

		for _, namespace := range []string{"bex-system", "auth", "default"} {
			challenge := testChallenge(namespace, "platform", time.Now(), true)
			create(challenge)
			denied(objects, "Challenge delete in "+namespace, deleted(challenge))
		}

		apiService := &corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: "kubernetes", Namespace: "default"}}
		denied(services, "API server Service update", changed(apiService, label))
		denied(services, "API server Service delete", deleted(apiService))
		apiSlice := &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Name: "kubernetes", Namespace: "default"}}
		readdress := func(o client.Object) {
			o.(*discoveryv1.EndpointSlice).Endpoints = []discoveryv1.Endpoint{{Addresses: []string{"10.9.9.9"}}}
		}
		denied(objects, "API server EndpointSlice update", changed(apiSlice, readdress))
		denied(objects, "API server EndpointSlice delete", deleted(apiSlice))
		denied(objects, "a second EndpointSlice for the API server", created(pooledSlice("default", "kubernetes")))
		misnamed := pooledSlice("default", "db")
		misnamed.Name = "db-other"
		denied(objects, "an EndpointSlice not named for its Service", created(misnamed))
		managed := pooledSlice(workspace, "managed")
		managed.Labels[discoveryv1.LabelManagedBy] = "endpointslice-controller.k8s.io"
		denied(objects, "an EndpointSlice another controller manages, create", created(managed))
		create(managed)
		denied(objects, "an EndpointSlice another controller manages, takeover", changed(managed, func(o client.Object) {
			o.GetLabels()[discoveryv1.LabelManagedBy] = pooledEndpointsManager
		}))
		denied(objects, "an EndpointSlice another controller manages, delete", deleted(managed))

		expectGone := func(object client.Object) {
			GinkgoHelper()
			Expect(apierrors.IsNotFound(admin.Get(ctx, client.ObjectKeyFromObject(object), object))).To(BeTrue(), "%T %s remains", object, object.GetName())
		}

		By("stamping, restamping and unstamping the SNI proxies")
		rollout := &SNIProxyRolloutReconciler{Client: operator, Namespace: "bex-system"}
		for _, ds := range proxies {
			stampAfter := func(desired int32) string {
				GinkgoHelper()
				Expect(admin.Get(ctx, client.ObjectKeyFromObject(ds), ds)).To(Succeed())
				ds.Status = appsv1.DaemonSetStatus{ObservedGeneration: ds.Generation, DesiredNumberScheduled: desired}
				Expect(admin.Status().Update(ctx, ds)).To(Succeed())
				_, err := rollout.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(ds)})
				Expect(err).NotTo(HaveOccurred())
				Expect(admin.Get(ctx, client.ObjectKeyFromObject(ds), ds)).To(Succeed())
				return ds.Annotations[NewPodsReadyAnnotation]
			}
			Expect(stampAfter(0)).To(Equal("1/0"))
			ds.Spec.MinReadySeconds++
			Expect(admin.Update(ctx, ds)).To(Succeed())
			Expect(stampAfter(0)).To(Equal("2/0"))
			Expect(stampAfter(1)).To(BeEmpty())
			Expect(ds.Annotations).To(HaveKey("argocd.argoproj.io/tracking-id"))
		}

		By("moving a running Free instance's CPU limit, and nothing else of any pod")
		const podResize = "bex-operator-pod-resize"
		instance := func(namespace, name, tier string) *corev1.Pod {
			pod := admissionPod(project(projectionApp(func(a *appv1alpha1.App) { a.Name, a.Namespace, a.Spec.Tier = name, namespace, tier }), webParams()))
			pod.GenerateName, pod.Name = "", name
			return pod
		}
		account := func(namespace string) *corev1.ServiceAccount {
			return &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default", Namespace: namespace}}
		}
		for _, namespace := range []string{"default", workspace, "bex-system"} {
			create(account(namespace))
		}
		cpuLimit := func(value string) func(*corev1.Container) {
			return func(c *corev1.Container) { c.Resources.Limits[corev1.ResourceCPU] = apiresource.MustParse(value) }
		}
		resized := func(pod *corev1.Pod, change func(*corev1.Container)) func() error {
			return func() error {
				current := pod.DeepCopy()
				if err := admin.Get(ctx, client.ObjectKeyFromObject(pod), current); err != nil {
					return err
				}
				before := current.DeepCopy()
				change(&current.Spec.Containers[0])
				return operator.SubResource("resize").Patch(ctx, current, client.StrategicMergeFrom(before), client.DryRunAll)
			}
		}
		running := instance(workspace, "web-free", tierFree)
		paidInstance, misplaced := instance(workspace, "web-paid", "starter"), instance("bex-system", "web-free", tierFree)
		unlabelled := instance(workspace, "bare", tierFree)
		unlabelled.Labels = nil
		create(running, paidInstance, misplaced, unlabelled)
		for scenario, write := range map[string]func() error{
			"above the plan's limit": resized(running, cpuLimit("401m")),
			"the memory limit": resized(running, func(c *corev1.Container) {
				c.Resources.Limits[corev1.ResourceMemory] = apiresource.MustParse("1Gi")
			}),
			"the CPU request": resized(running, func(c *corev1.Container) {
				c.Resources.Requests[corev1.ResourceCPU] = apiresource.MustParse("200m")
			}),
			"a pod outside the tenant namespaces": resized(misplaced, cpuLimit("101m")),
			"a pod that is no service's":          resized(unlabelled, cpuLimit("101m")),
		} {
			denied(podResize, scenario, write)
		}
		// A paid instance's limit is its request; a resize that keeps its QoS
		// class is refused by the policy, any other by the API server.
		Expect(resized(paidInstance, cpuLimit("600m"))()).NotTo(Succeed(), "a paid instance")
		for _, limit := range []string{"101m", "400m"} {
			Expect(resized(running, cpuLimit(limit))()).To(Succeed(), limit)
		}
		free, _ := tiers.Compute.ByID(tierFree)
		Expect(free.CPULimit).To(Equal("400m"), "the policy's ceiling is the catalog's cpuLimit: move both")

		// The pass itself, on a node with little CPU left.
		node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "full"}}
		create(node)
		node.Status.Allocatable = corev1.ResourceList{corev1.ResourceCPU: apiresource.MustParse("1"),
			corev1.ResourceMemory: apiresource.MustParse("16Gi"), corev1.ResourceEphemeralStorage: apiresource.MustParse("100Gi"), corev1.ResourcePods: apiresource.MustParse("110")}
		Expect(admin.Status().Update(ctx, node)).To(Succeed())
		Expect(admin.SubResource("binding").Create(ctx, running, &corev1.Binding{Target: corev1.ObjectReference{Kind: "Node", Name: node.Name}})).To(Succeed())
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(running), running)).To(Succeed())
		running.Status.Phase = corev1.PodRunning
		running.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: appContainerName, Started: new(true),
			State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}, Resources: running.Spec.Containers[0].Resources.DeepCopy()}}
		Expect(admin.Status().Update(ctx, running)).To(Succeed())
		Expect((&CPURoom{Client: operator}).pass(ctx)).To(Succeed())
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(running), running)).To(Succeed())
		Expect(running.Spec.Containers[0].Resources.Limits.Cpu().String()).To(Equal("101m"))
		Expect(running.Spec.Containers[0].Resources.Requests.Cpu().String()).To(Equal("100m"))

		By("stopping the ReplicaSet of a tenant's canceled release, and no other write to one")
		replicaSetIn := func(namespace string) *appsv1.ReplicaSet {
			dep := project(projectionApp(func(a *appv1alpha1.App) { a.Name, a.Namespace = "web-canceled", namespace }), webParams())
			return &appsv1.ReplicaSet{ObjectMeta: metav1.ObjectMeta{Name: dep.Name, Namespace: namespace, Labels: dep.Spec.Template.Labels},
				Spec: appsv1.ReplicaSetSpec{Replicas: new(int32(1)), Selector: &metav1.LabelSelector{MatchLabels: dep.Spec.Template.Labels}, Template: dep.Spec.Template}}
		}
		controller := &AppReconciler{Client: operator}
		ended, platform := replicaSetIn(workspace), replicaSetIn("bex-system")
		create(ended, platform)
		denied(objects, "a platform ReplicaSet's scale", func() error { return controller.stopReplicaSet(ctx, platform) })
		denied(objects, "a ReplicaSet's scale up", func() error {
			up := &autoscalingv1.Scale{ObjectMeta: metav1.ObjectMeta{Name: ended.Name, Namespace: workspace}, Spec: autoscalingv1.ScaleSpec{Replicas: 2}}
			return operator.SubResource("scale").Update(ctx, ended, client.WithSubResourceBody(up), client.DryRunAll)
		})
		Expect(apierrors.IsForbidden(operator.Update(ctx, ended.DeepCopy(), client.DryRunAll))).To(BeTrue(), "its template")
		// An instance that turns ready is counted in the ReplicaSet's status.
		read := ended.DeepCopy()
		ended.Status = appsv1.ReplicaSetStatus{Replicas: 1, ReadyReplicas: 1}
		Expect(admin.Status().Update(ctx, ended)).To(Succeed())
		Expect(apierrors.IsConflict(controller.stopReplicaSet(ctx, read))).To(BeTrue(), "one that changed since it was read")
		Expect(controller.stopReplicaSet(ctx, ended)).To(Succeed())
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(ended), ended)).To(Succeed())
		Expect(*ended.Spec.Replicas).To(BeZero())

		By("projecting, refreshing and removing a tenant's backup store")
		const credential = "bex-db-backup-s3"
		create(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: credential, Namespace: "default"},
			Data: map[string][]byte{"AWS_ACCESS_KEY_ID": []byte("k"), "AWS_SECRET_ACCESS_KEY": []byte("s")}})
		databases := &DatabaseReconciler{Client: operator, Scheme: admin.Scheme(), BackupSourceNamespace: "default",
			Backup: BackupStore{DestinationPath: "s3://example/postgres", EndpointURL: "https://s3.example.test", S3Secret: credential}}
		database := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-admission", Namespace: workspace, UID: "db-uid",
			Labels: map[string]string{labelWorkspace: workspace}}}
		projected := store(workspace, tenantBackupObjectStoreName)
		for _, retention := range []string{"30d", "14d"} {
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(source), source)).To(Succeed())
			Expect(unstructured.SetNestedField(source.Object, retention, "spec", "retentionPolicy")).To(Succeed())
			Expect(admin.Update(ctx, source)).To(Succeed())
			_, err := databases.reconcileTenantBackupStore(ctx, database)
			Expect(err).NotTo(HaveOccurred())
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(projected), projected)).To(Succeed())
			got, _, _ := unstructured.NestedString(projected.Object, "spec", "retentionPolicy")
			Expect(got).To(Equal(retention))
		}
		Expect(databases.deleteLastTenantBackupStore(ctx, database)).To(Succeed())
		expectGone(projected)

		By("giving a workspace's challenge's slot to one that waits")
		held, waiting := testChallenge(workspace, "held", time.Now(), true), testChallenge(workspace, "waiting", time.Now(), false)
		for _, challenge := range []*unstructured.Unstructured{held, waiting} {
			status := challenge.Object["status"]
			create(challenge)
			challenge.Object["status"] = status
			Expect(admin.Status().Update(ctx, challenge)).To(Succeed())
		}
		turns := &ChallengeTurns{Client: operator}
		Expect(turns.pass(ctx, time.Now())).To(Succeed())
		Expect(admin.Get(ctx, client.ObjectKeyFromObject(held), held)).To(Succeed())
		Expect(turns.pass(ctx, time.Now().Add(challengeTurn+time.Minute))).To(Succeed())
		for challenge, given := range map[*unstructured.Unstructured]bool{held: true, waiting: false} {
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(challenge), challenge)).To(Succeed())
			Expect(challenge.GetDeletionTimestamp() != nil).To(Equal(given), challenge.GetName())
		}

		for _, namespace := range []string{"default", workspace} {
			By("serving, following and dropping a pooled database's direct host in " + namespace)
			pooled := database.DeepCopy()
			pooled.Namespace = namespace
			const host = "dpg-admission-a"
			create(&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: host, Namespace: namespace, Labels: map[string]string{cnpgClusterLabel: pooled.Name}},
				Spec: corev1.ServiceSpec{Ports: []corev1.ServicePort{{Name: pooledPortName, Port: appv1alpha1.PoolerPort, TargetPort: intstr.FromString(pooledPortName)}}}})
			slice := &discoveryv1.EndpointSlice{}
			follow := func(endpoints int) {
				GinkgoHelper()
				serving, err := databases.reconcilePooledHost(ctx, pooled, pooled.Name, host, "pooler")
				Expect(err).NotTo(HaveOccurred())
				Expect(serving).To(BeTrue())
				Expect(admin.Get(ctx, client.ObjectKey{Namespace: namespace, Name: host + pooledEndpointsSuffix}, slice)).To(Succeed())
				Expect(slice.Endpoints).To(HaveLen(endpoints))
			}
			follow(0)
			pod := pgbouncerPod("pooler-1", namespace, pooled.Name, "pooler", "10.0.0.7", true)
			pod.Spec.Containers[0].Image = "example.test/pgbouncer:1"
			status := pod.Status
			create(pod)
			pod.Status = status
			Expect(admin.Status().Update(ctx, pod)).To(Succeed())
			follow(1)
			Expect(databases.removePooledHost(ctx, pooled, host)).To(Succeed())
			expectGone(slice)

			By("creating, correcting and removing an edge-cache tier's budget in " + namespace)
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "srv-admission", Namespace: namespace},
				Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "example.test/app:1", Tier: "pro", CacheProfile: appv1alpha1.CacheProfileAll}}
			if namespace == workspace {
				app.Labels = map[string]string{labelWorkspace: workspace}
			}
			create(app)
			apps := &AppReconciler{Client: operator, Scheme: admin.Scheme(), Mode: ModeKubernetes, BackupHelperImage: "ghcr.io/bex-co/bex:test"}
			Expect(apps.reconcileEdgeCacheTier(ctx, app)).To(Succeed())
			tier := &policyv1.PodDisruptionBudget{ObjectMeta: metav1.ObjectMeta{Name: edgeCacheTierName(app.Name), Namespace: namespace}}
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(tier), tier)).To(Succeed())
			tier.Spec.MaxUnavailable = new(intstr.FromInt32(2))
			Expect(admin.Update(ctx, tier)).To(Succeed())
			Expect(apps.reconcileEdgeCacheTier(ctx, app)).To(Succeed())
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(tier), tier)).To(Succeed())
			Expect(tier.Spec.MaxUnavailable.IntValue()).To(Equal(1))
			app.Spec.CacheProfile = appv1alpha1.CacheProfileNone
			Expect(apps.reconcileEdgeCacheTier(ctx, app)).To(Succeed())
			expectGone(tier)

			By("running a one-off job's record from its finalizer to its removal in " + namespace)
			record := job(namespace)
			create(record)
			now := time.Now()
			jobs := &AppJobReconciler{Client: operator, Scheme: admin.Scheme(), Apps: apps, Now: func() time.Time { return now }}
			pass := func() {
				GinkgoHelper()
				_, err := jobs.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKeyFromObject(record)})
				Expect(err).NotTo(HaveOccurred())
			}
			pass() // its service is gone, so it ends at once
			Expect(admin.Get(ctx, client.ObjectKeyFromObject(record), record)).To(Succeed())
			Expect(record.Finalizers).To(ContainElement(appv1alpha1.AppJobFinalizer))
			Expect(record.Status.Phase).To(Equal(appv1alpha1.AppJobFailed))
			now = now.Add(appJobRetention + time.Hour)
			pass() // expired: deleted, held by the finalizer
			pass() // finalized
			expectGone(record)
		}
	})
})
