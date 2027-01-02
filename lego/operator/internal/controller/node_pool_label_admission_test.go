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
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

var _ = Describe("Node pool label admission", func() {
	It("has a kubelet register its Node with its own pool's labels and change none of them", func() {
		admissionEnv := &envtest.Environment{BinaryAssetsDirectory: getFirstFoundEnvTestBinaryDir()}
		// Kubelets are authorized and restricted as on production.
		admissionEnv.ControlPlane.GetAPIServer().Configure().
			Set("authorization-mode", "Node,RBAC").Append("enable-admission-plugins", "NodeRestriction")
		DeferCleanup(admissionEnv.Stop)
		config, err := admissionEnv.Start()
		Expect(err).NotTo(HaveOccurred())
		config.QPS, config.Burst = 100, 200
		admin, err := client.New(config, client.Options{Scheme: k8sClient.Scheme()})
		Expect(err).NotTo(HaveOccurred())
		for _, object := range yamlObjects("../../../../deploy/gitops/overlays/prod/node-pool-label-admission.yaml") {
			if object.GetKind() == "ValidatingAdmissionPolicyBinding" {
				// What the rules refuse, also while production only records it.
				Expect(unstructured.SetNestedStringSlice(object.Object, []string{"Deny"}, "spec", "validationActions")).To(Succeed())
			}
			Expect(admin.Create(ctx, object)).To(Succeed())
		}

		as := func(user string, groups ...string) client.Client {
			GinkgoHelper()
			conf := rest.CopyConfig(config)
			conf.Impersonate = rest.ImpersonationConfig{UserName: user, Groups: groups}
			c, err := client.New(conf, client.Options{Scheme: admin.Scheme()})
			Expect(err).NotTo(HaveOccurred())
			return c
		}
		kubelet := func(node string) client.Client {
			GinkgoHelper()
			return as("system:node:"+node, "system:nodes", "system:authenticated")
		}
		// Cluster API's account; its RBAC is not under test.
		clusterAPI := as("system:serviceaccount:capi-system:capi-manager", "system:masters")

		type nodeLabels = map[string]string
		node := func(name string, labels nodeLabels) *corev1.Node {
			return &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels}}
		}
		// write is how a label is sent: to the Node, or to its status.
		type write func(c client.Client, name string, patch []byte) error
		writes := map[string]write{
			"through the Node": func(c client.Client, name string, patch []byte) error {
				return c.Patch(ctx, node(name, nil), client.RawPatch(types.MergePatchType, patch), client.DryRunAll)
			},
			"through its status": func(c client.Client, name string, patch []byte) error {
				return c.Status().Patch(ctx, node(name, nil), client.RawPatch(types.MergePatchType, patch), client.DryRunAll)
			},
		}
		// labelPatch sets each label, and removes one whose value is nil.
		labelPatch := func(labels map[string]any) []byte {
			GinkgoHelper()
			patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"labels": labels}})
			Expect(err).NotTo(HaveOccurred())
			return patch
		}
		refusedBy := func(rule string) OmegaMatcher {
			// Forbidden, or a kubelet whose registration is refused does not go on with the Node it has.
			return And(MatchError(And(ContainSubstring("bex-kubelet-pool-labels"), ContainSubstring(rule))), Satisfy(apierrors.IsForbidden))
		}
		const (
			change   = "may not change its Node's"
			register = "may register its Node only with"

			general, build, large = "bex-tenant-0-65cgp-tlpzk", "bex-tenant-burst-5vxnv-f9kvb", "bex-tenant-xl-jbhpq-24wb8"
			sandbox, platform     = "bex-sandbox-pjr7k-hjnd6", "bex-platform-n6n2g-25qjp"
			controlPlane          = "bex-control-plane-kwfn2"
		)

		By("registering each pool's first node with its --node-labels")
		pools := map[string]nodeLabels{
			general:                             {"bex.co/pool": "tenant"},
			"bex-tenant-0-overflow-abcde-fghij": {"bex.co/pool": "tenant"},
			build:                               {"bex.co/pool": "tenant"},
			"bex-tenant-lg-4pqx5-wmj4x":         {"bex.co/pool": "tenant"},
			large:                               {"bex.co/pool": "tenant", "bex.co/serving-pool": "xl"},
			"bex-tenant-xxl-abcde-fghij":        {"bex.co/pool": "tenant", "bex.co/serving-pool": "xxl"},
			sandbox:                             {"bex.co/pool": "sandbox", "bex.co/sandbox": "true"},
			platform:                            {"bex.co/pool": "platform"},
			controlPlane:                        {},
		}
		for name, labels := range pools {
			labels[corev1.LabelHostname], labels[corev1.LabelArchStable] = name, "amd64"
			Expect(kubelet(name).Create(ctx, node(name, labels))).To(Succeed(), name)
		}
		Expect(clusterAPI.Patch(ctx, node(build, nil), client.RawPatch(types.MergePatchType,
			labelPatch(map[string]any{"node.cluster.x-k8s.io/build": "true"})))).To(Succeed())
		const bare = "bex-control-plane-qhxw7"
		Expect(admin.Create(ctx, node(bare, nil))).To(Succeed())

		Eventually(func() error {
			return writes["through the Node"](kubelet(general), general, labelPatch(map[string]any{"bex.co/pool": "platform"}))
		}, 20*time.Second, 100*time.Millisecond).Should(refusedBy(change), "the binding must become active")

		By("admitting what a kubelet keeps writing")
		for name, labels := range pools {
			// A restart registers first, and learns that the Node is there.
			Expect(apierrors.IsAlreadyExists(kubelet(name).Create(ctx, node(name, labels)))).To(BeTrue(), name)
		}
		for _, name := range []string{general, build, large, sandbox, platform, controlPlane, bare} {
			heartbeat := []byte(`{"status":{"conditions":[{"type":"Ready","status":"True","reason":"KubeletReady"}]}}`)
			Expect(writes["through its status"](kubelet(name), name, heartbeat)).To(Succeed(), name)
			for through, send := range writes {
				Expect(send(kubelet(name), name, labelPatch(map[string]any{
					corev1.LabelArchStable: "arm64", corev1.LabelInstanceTypeStable: "cx43", "csi.hetzner.cloud/location": "nbg1",
					// A domain that only ends alike is not bex's.
					"notbex.co/pool": "platform",
				}))).To(Succeed(), "%s %s", name, through)
			}
			Expect(writes["through the Node"](kubelet(name), name,
				[]byte(`{"metadata":{"annotations":{"volumes.kubernetes.io/controller-managed-attach-detach":"true"}}}`))).To(Succeed(), name)
		}

		By("refusing a kubelet's change of a label that places pods")
		for name, refused := range map[string]struct {
			node   string
			labels map[string]any
		}{
			"another pool":                      {general, map[string]any{"bex.co/pool": "platform"}},
			"another pool, on a build node":     {build, map[string]any{"bex.co/pool": "platform"}},
			"another pool, on a sandbox node":   {sandbox, map[string]any{"bex.co/pool": "tenant"}},
			"no pool":                           {general, map[string]any{"bex.co/pool": nil}},
			"an empty pool":                     {general, map[string]any{"bex.co/pool": ""}},
			"a pool where there is none":        {controlPlane, map[string]any{"bex.co/pool": "platform"}},
			"a first label":                     {bare, map[string]any{"bex.co/pool": "platform"}},
			"a serving pool":                    {general, map[string]any{"bex.co/serving-pool": "xl"}},
			"a new label without a value":       {general, map[string]any{"bex.co/other": ""}},
			"a label of a bex.co subdomain":     {general, map[string]any{"egress.bex.co/gateway": "active"}},
			"a label of Cluster API's":          {general, map[string]any{"node.cluster.x-k8s.io/build": "true"}},
			"a label of Cluster API's, removed": {build, map[string]any{"node.cluster.x-k8s.io/build": nil}},
			"another label of Cluster API's":    {general, map[string]any{"cluster.x-k8s.io/other": "x"}},
			"a label of a Cluster API subdomain": {general, map[string]any{
				"x.node.cluster.x-k8s.io/build": "true"}},
			"a pool beside the kubelet's own labels": {general, map[string]any{
				corev1.LabelArchStable: "arm64", "bex.co/pool": "platform"}},
		} {
			for through, send := range writes {
				Expect(send(kubelet(refused.node), refused.node, labelPatch(refused.labels))).To(refusedBy(change), "%s, %s", name, through)
				Expect(send(clusterAPI, refused.node, labelPatch(refused.labels))).To(Succeed(), "%s, %s, by Cluster API", name, through)
				Expect(send(admin, refused.node, labelPatch(refused.labels))).To(Succeed(), "%s, %s, by an administrator", name, through)
			}
		}
		applied := func(labels nodeLabels) error {
			object := node(general, labels)
			object.TypeMeta = metav1.TypeMeta{APIVersion: "v1", Kind: "Node"}
			patch, err := json.Marshal(object)
			Expect(err).NotTo(HaveOccurred())
			return kubelet(general).Patch(ctx, object, client.RawPatch(types.ApplyPatchType, patch),
				client.DryRunAll, client.ForceOwnership, client.FieldOwner("kubelet"))
		}
		Expect(applied(nodeLabels{"bex.co/pool": "tenant", corev1.LabelArchStable: "arm64"})).To(Succeed(), "a server-side apply of its own pool")
		Expect(applied(nodeLabels{"bex.co/pool": "platform"})).To(refusedBy(change), "a server-side apply of another pool")

		By("refusing a registration under another pool's labels")
		for _, refused := range []struct {
			node   string
			labels nodeLabels
		}{
			{"bex-tenant-0-abcde-fghij", nodeLabels{"bex.co/pool": "platform"}},
			{"bex-tenant-burst-abcde-fghij", nodeLabels{"bex.co/pool": "platform"}},
			{"bex-sandbox-abcde-fghij", nodeLabels{"bex.co/pool": "platform"}},
			{"bex-platform-abcde-fghij", nodeLabels{"bex.co/pool": "tenant"}},
			{"bex-platform-abcde-fghij", nodeLabels{"bex.co/pool": ""}},
			{"bex-control-plane-abcde", nodeLabels{"bex.co/pool": "platform"}},
			{"other-node", nodeLabels{"bex.co/pool": "platform"}},
			{"bex-platformer", nodeLabels{"bex.co/pool": "platform"}},
			{"bex-tenant-0-abcde-fghij", nodeLabels{"bex.co/pool": "tenant", "bex.co/serving-pool": "xl"}},
			{"bex-tenant-xl-abcde-fghij", nodeLabels{"bex.co/pool": "tenant", "bex.co/serving-pool": "xxl"}},
			{"bex-tenant-0-abcde-fghij", nodeLabels{"bex.co/pool": "tenant", "bex.co/sandbox": "true"}},
			{"bex-tenant-0-abcde-fghij", nodeLabels{"bex.co/pool": "tenant", "egress.bex.co/gateway": "active"}},
			{"bex-tenant-0-abcde-fghij", nodeLabels{"bex.co/pool": "tenant", "node.cluster.x-k8s.io/build": "true"}},
			{"bex-tenant-0-abcde-fghij", nodeLabels{"bex.co/pool": "tenant", "cluster.x-k8s.io/other": "x"}},
		} {
			Expect(kubelet(refused.node).Create(ctx, node(refused.node, refused.labels), client.DryRunAll)).
				To(refusedBy(register), "%s with %v", refused.node, refused.labels)
			Expect(admin.Create(ctx, node(refused.node, refused.labels), client.DryRunAll)).To(Succeed(), "by an administrator")
		}

		By("registering a node again once its Node is gone")
		Expect(admin.Delete(ctx, node(build, nil))).To(Succeed())
		Expect(kubelet(build).Create(ctx, node(build, nodeLabels{"bex.co/pool": "platform"}))).To(refusedBy(register))
		Expect(kubelet(build).Create(ctx, node(build, pools[build]))).To(Succeed())
		Expect(kubelet("other-node").Create(ctx, node("other-node", nil))).To(Succeed(), "a Node without labels")
	})
})
