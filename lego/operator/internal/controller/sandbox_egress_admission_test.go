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
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// bex-api may write a CiliumNetworkPolicy only in the shapes it renders. The
// shapes come from its own renderer (sessionegress's
// TestRenderedPoliciesGolden) and meet the deployed policies under its deployed
// ClusterRole and the CRD of the Cilium production runs.
var _ = Describe("Sandbox egress admission", func() {
	It("admits every policy bex-api renders and no other field", func() {
		const (
			identity  = "system:serviceaccount:bex-system:bex-api"
			workspace = "tea-00000000000000000000"
			namespace = workspace + "-sandbox"
			gitops    = "../../../../deploy/gitops/base/"
			crd       = "cilium.io_ciliumnetworkpolicies.yaml"
		)
		// A Cilium upgrade brings a new CRD, and maybe new defaults, which the
		// API server fills in before admission.
		lock, err := os.ReadFile("../../../../deploy/helm-artifacts.lock")
		Expect(err).NotTo(HaveOccurred())
		Expect(string(lock)).To(ContainSubstring("\ncilium|1.20.5|"), "refresh testdata/%s to the pinned Cilium, then this version", crd)

		env := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir(), ErrorIfCRDPathMissing: true,
			CRDDirectoryPaths: []string{filepath.Join("testdata", crd)}}
		DeferCleanup(env.Stop)
		config, err := env.Start()
		Expect(err).NotTo(HaveOccurred())
		config.QPS, config.Burst = 100, 200
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		for _, file := range []string{"bex-api-namespace-admission.yaml", "bex-api-namespace-rbac.yaml"} {
			for _, object := range yamlObjects(gitops + file) {
				if object.GetKind() != "ClusterRoleBinding" {
					Expect(admin.Create(ctx, object)).To(Succeed(), object.GetName())
				}
			}
		}
		Expect(admin.Create(ctx, &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: "bex-api"},
			RoleRef:  rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "bex-api-namespaces"},
			Subjects: []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: identity}}})).To(Succeed())
		Expect(admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: namespace, Labels: map[string]string{
			"app.kubernetes.io/managed-by": "bex-controlplane", "app.kubernetes.io/part-of": "bex",
			"app.bex.co/regime": "sandbox", labelWorkspace: workspace,
		}}})).To(Succeed())
		apiConfig := rest.CopyConfig(config)
		apiConfig.Impersonate.UserName = identity
		api, err := client.New(apiConfig, client.Options{Scheme: admin.Scheme()})
		Expect(err).NotTo(HaveOccurred())

		raw, err := os.ReadFile("../../../backend/internal/sessionegress/testdata/rendered-policies.json")
		Expect(err).NotTo(HaveOccurred())
		var rendered map[string]map[string]any
		Expect(json.Unmarshal(raw, &rendered)).To(Succeed())
		policy := func(name string) *unstructured.Unstructured {
			GinkgoHelper()
			Expect(rendered).To(HaveKey(name))
			return (&unstructured.Unstructured{Object: rendered[name]}).DeepCopy()
		}

		type fields = map[string]any
		// rule returns the policy's first egress rule with the given peer kind and
		// port, and entry that rule's one toPorts entry.
		rule := func(p *unstructured.Unstructured, peer, port string) fields {
			GinkgoHelper()
			for _, item := range p.Object["spec"].(fields)["egress"].([]any) {
				r := item.(fields)
				ports := r["toPorts"].([]any)[0].(fields)["ports"].([]any)
				if r[peer] != nil && ports[0].(fields)["port"] == port {
					return r
				}
			}
			Fail("no " + peer + " rule on port " + port)
			return nil
		}
		entry := func(r fields) fields { return r["toPorts"].([]any)[0].(fields) }
		all := []any{"all"}
		everything := fields{"endpointSelector": fields{}, "egress": []any{fields{"toEntities": all}}, "ingress": []any{fields{"fromEntities": all}}}
		secret := fields{"secret": fields{"name": "x", "namespace": "y"}}
		selector := []any{fields{"key": "x", "operator": "Exists"}}
		inRule := func(peer, port, field string, value any) func(*unstructured.Unstructured) {
			return func(p *unstructured.Unstructured) { rule(p, peer, port)[field] = value }
		}
		inPorts := func(peer, port, field string, value any) func(*unstructured.Unstructured) {
			return func(p *unstructured.Unstructured) { entry(rule(p, peer, port))[field] = value }
		}
		inSpec := func(field string, value any) func(*unstructured.Unstructured) {
			return func(p *unstructured.Unstructured) { p.Object["spec"].(fields)[field] = value }
		}
		foreign := fields{"name": "x", "envoyConfig": fields{"kind": "CiliumClusterwideEnvoyConfig", "name": "other"}}
		// Every rendered shape has a DNS rule.
		anywhere := map[string]func(*unstructured.Unstructured){
			"specs":              func(p *unstructured.Unstructured) { p.Object["specs"] = []any{everything} },
			"ingress":            inSpec("ingress", everything["ingress"]),
			"ingressDeny":        inSpec("ingressDeny", everything["ingress"]),
			"egressDeny":         inSpec("egressDeny", everything["egress"]),
			"enableDefaultDeny":  inSpec("enableDefaultDeny", fields{"egress": false}),
			"description":        inSpec("description", "x"),
			"DNS authentication": inRule("toEndpoints", "53", "authentication", fields{"mode": "disabled"}),
			"DNS serverNames":    inPorts("toEndpoints", "53", "serverNames", []any{"example.com"}),
			"DNS listener":       inPorts("toEndpoints", "53", "listener", foreign),
			"DNS peer expression": func(p *unstructured.Unstructured) {
				rule(p, "toEndpoints", "53")["toEndpoints"].([]any)[0].(fields)["matchExpressions"] = selector
			},
			"DNS port range": func(p *unstructured.Unstructured) {
				entry(rule(p, "toEndpoints", "53"))["ports"].([]any)[0].(fields)["endPort"] = int64(65535)
			},
		}
		public := map[string]func(*unstructured.Unstructured){
			"authentication":   inRule("toFQDNs", "443", "authentication", fields{"mode": "disabled"}),
			"toCIDR":           inRule("toFQDNs", "443", "toCIDR", []any{"0.0.0.0/0"}),
			"toCIDRSet":        inRule("toFQDNs", "443", "toCIDRSet", []any{fields{"cidr": "0.0.0.0/0"}}),
			"toEntities":       inRule("toFQDNs", "443", "toEntities", all),
			"toServices":       inRule("toFQDNs", "443", "toServices", []any{fields{"k8sService": fields{"serviceName": "x", "namespace": "y"}}}),
			"toGroups":         inRule("toFQDNs", "443", "toGroups", []any{fields{"aws": fields{"region": "x"}}}),
			"toNodes":          inRule("toFQDNs", "443", "toNodes", []any{fields{}}),
			"icmps":            inRule("toFQDNs", "443", "icmps", []any{fields{"fields": []any{fields{"type": int64(8)}}}}),
			"foreign listener": inPorts("toFQDNs", "443", "listener", foreign),
			"terminatingTLS":   inPorts("toFQDNs", "443", "terminatingTLS", secret),
			"originatingTLS":   inPorts("toFQDNs", "443", "originatingTLS", secret),
			"HTTP rules":       inPorts("toFQDNs", "443", "rules", fields{"http": []any{fields{"method": "GET"}}}),
			"port range": func(p *unstructured.Unstructured) {
				entry(rule(p, "toFQDNs", "443"))["ports"].([]any)[0].(fields)["endPort"] = int64(65535)
			},
		}
		gateway := map[string]func(*unstructured.Unstructured){
			"gateway toEntities": inRule("toEndpoints", "8082", "toEntities", all),
			"gateway listener":   inPorts("toEndpoints", "8082", "listener", foreign),
			"gateway TLS":        inPorts("toEndpoints", "8082", "terminatingTLS", secret),
			"gateway port range": func(p *unstructured.Unstructured) {
				entry(rule(p, "toEndpoints", "8082"))["ports"].([]any)[0].(fields)["endPort"] = int64(65535)
			},
			"gateway peer expression": func(p *unstructured.Unstructured) {
				rule(p, "toEndpoints", "8082")["toEndpoints"].([]any)[0].(fields)["matchExpressions"] = selector
			},
		}

		By("refusing each field no rendered policy has, on create and on update")
		const session, sandbox = "bex-api-session-egress", "bex-api-sandbox-egress"
		type changes = map[string]func(*unstructured.Unstructured)
		for _, shape := range []struct {
			name, policy string
			forged       []changes
		}{
			{"session agent registries", session, []changes{anywhere, public, gateway}},
			{"session agent full", session, []changes{anywhere, gateway}},
			{"session build custom", session, []changes{anywhere, public, gateway}},
			{"sandbox mixed", sandbox, []changes{anywhere, public}},
			{"sandbox mixed in a group", sandbox, []changes{anywhere, public}},
		} {
			live := policy(shape.name)
			Expect(admin.Create(ctx, live)).To(Succeed())
			for _, group := range shape.forged {
				for field, change := range group {
					forged := policy(shape.name)
					change(forged)
					// Retried, so that each policy is known to be active before the
					// writes it must admit.
					denied := MatchError(ContainSubstring(shape.policy))
					forged.SetName(strings.TrimRight(forged.GetName(), "0123456789abcdef") + "0123456789abcdef")
					Eventually(func() error { return api.Create(ctx, forged.DeepCopy(), client.DryRunAll) }, 20*time.Second, 100*time.Millisecond).
						Should(denied, "%s: create with %s", shape.name, field)
					forged.SetName(live.GetName())
					forged.SetResourceVersion(live.GetResourceVersion())
					Expect(api.Update(ctx, forged, client.DryRunAll)).To(denied, "%s: update with %s", shape.name, field)
				}
			}
			// One that already holds such a field can be corrected or removed.
			live.Object["specs"] = []any{everything}
			Expect(admin.Update(ctx, live)).To(Succeed())
			corrected := policy(shape.name)
			corrected.SetResourceVersion(live.GetResourceVersion())
			Expect(api.Update(ctx, corrected, client.DryRunAll)).To(Succeed(), shape.name)
			Expect(api.Delete(ctx, live)).To(Succeed(), shape.name)
		}

		By("admitting every rendered policy on create, update and delete")
		for name := range rendered {
			live := policy(name)
			Expect(api.Create(ctx, live)).To(Succeed(), name)
			again := policy(name)
			again.SetResourceVersion(live.GetResourceVersion())
			Expect(api.Update(ctx, again)).To(Succeed(), name)
			Expect(api.Delete(ctx, again)).To(Succeed(), name)
		}
		By("admitting a session's move from setup to agent")
		for _, tier := range []string{"registries", "custom", "full"} {
			setup, agent := policy("session setup "+tier), policy("session agent "+tier)
			Expect(api.Create(ctx, setup)).To(Succeed(), tier)
			agent.SetResourceVersion(setup.GetResourceVersion())
			Expect(api.Update(ctx, agent)).To(Succeed(), tier)
			Expect(api.Delete(ctx, agent)).To(Succeed(), tier)
		}
	})
})
