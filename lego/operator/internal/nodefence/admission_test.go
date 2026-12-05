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

package nodefence

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	coordinationv1 "k8s.io/api/coordination/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/yaml"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	"github.com/bex-co/bex/lego/operator/internal/capi"
)

// fenceUser is the identity the admission policy confines.
const fenceUser = "system:serviceaccount:bex-capi:bex-node-fence"

// TestAdmissionPolicyConfinesTheFence runs the production policy
// (deploy/gitops/base/node-fence-admission.yaml) in a real API server. The
// identity holds cluster-admin here, so every denial below is the policy's,
// not RBAC's.
func TestAdmissionPolicyConfinesTheFence(t *testing.T) {
	env := &envtest.Environment{BinaryAssetsDirectory: envtestAssets(t), CRDs: []*apiextensionsv1.CustomResourceDefinition{machineCRD()}}
	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("envtest: %v", err)
	}
	t.Cleanup(func() { _ = env.Stop() })
	ctx := context.Background()
	admin, err := client.New(cfg, client.Options{Scheme: testScheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	applyPolicy(ctx, t, admin)
	must(t, admin.Create(ctx, &rbacv1.ClusterRoleBinding{
		ObjectMeta: metav1.ObjectMeta{Name: "node-fence-test-admin"},
		RoleRef:    rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: "cluster-admin"},
		Subjects:   []rbacv1.Subject{{Kind: rbacv1.UserKind, APIGroup: rbacv1.GroupName, Name: fenceUser}},
	}))
	must(t, admin.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: capiNS}}))

	// Fixtures, created as admin: a Machine, an unreachable node, a Ready one,
	// and a fenced node that is Ready again.
	m := createMachine(ctx, t, admin, machine("m-a", dead, server))
	down := createNode(ctx, t, admin, silent(dead, server))
	up := createNode(ctx, t, admin, reachable("tenant-b", "2"))
	backNode := reachable("tenant-c", "3")
	backNode.Annotations = map[string]string{FencedAtAnnotation: "2026-12-04T12:00:30Z"}
	backNode.Spec.Taints = []corev1.Taint{{Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute}}
	back := createNode(ctx, t, admin, backNode)
	// An out-of-service taint someone else put on, while the node is down
	// and once it is Ready again.
	manualNode := silent("tenant-d", "4")
	manualNode.Spec.Taints = append(manualNode.Spec.Taints,
		corev1.Taint{Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute})
	manual := createNode(ctx, t, admin, manualNode)
	manualBackNode := reachable("tenant-e", "5")
	manualBackNode.Spec.Taints = []corev1.Taint{{Key: corev1.TaintNodeOutOfService, Value: OutOfServiceValue, Effect: corev1.TaintEffectNoExecute}}
	manualBack := createNode(ctx, t, admin, manualBackNode)

	impersonated := rest.CopyConfig(cfg)
	impersonated.Impersonate = rest.ImpersonationConfig{UserName: fenceUser}
	fence, err := client.New(impersonated, client.Options{Scheme: testScheme(t)})
	if err != nil {
		t.Fatal(err)
	}
	merge := func(obj client.Object, patch string) func() error {
		return func() error {
			return fence.Patch(ctx, obj, client.RawPatch(types.MergePatchType, []byte(patch)), client.DryRunAll)
		}
	}
	// taints is a merge patch replacing node's taints with its own plus extra.
	taints := func(node *corev1.Node, annotations string, extra ...string) func() error {
		parts := make([]string, 0, len(node.Spec.Taints)+len(extra))
		for _, t := range node.Spec.Taints {
			parts = append(parts, `{"key":"`+t.Key+`","value":"`+t.Value+`","effect":"`+string(t.Effect)+`"}`)
		}
		parts = append(parts, extra...)
		return merge(node, `{"metadata":{"annotations":`+annotations+`},"spec":{"taints":[`+strings.Join(parts, ",")+`]}}`)
	}
	oos := `{"key":"node.kubernetes.io/out-of-service","value":"nodeshutdown","effect":"NoExecute"}`
	// unfenced is node as read, without the out-of-service taint: the API
	// server adds taints of its own on create (not-ready), which a lift keeps.
	unfenced := func(node *corev1.Node) *corev1.Node {
		live := &corev1.Node{}
		must(t, admin.Get(ctx, client.ObjectKeyFromObject(node), live))
		live.Spec.Taints = slices.DeleteFunc(live.Spec.Taints, isOutOfService)
		return live
	}
	mark := `{"` + FencedAtAnnotation + `":"2026-12-04T12:00:30Z"}`

	waitDenied(t, merge(down, `{"metadata":{"labels":{"bex.co/pool":"platform"}}}`))

	cases := []struct {
		name  string
		allow bool
		write func() error
	}{
		{"node: fence an unreachable node", true, taints(down, mark, oos)},
		{"node: the taint without the mark", false, taints(down, `{}`, oos)},
		{"node: the mark without the taint", false, merge(down, `{"metadata":{"annotations":`+mark+`}}`)},
		{"node: fence a Ready node", false, taints(up, mark, oos)},
		{"node: the taint with another value", false, taints(down, mark, `{"key":"node.kubernetes.io/out-of-service","value":"x","effect":"NoExecute"}`)},
		{"node: the taint as NoSchedule", false, taints(down, mark, `{"key":"node.kubernetes.io/out-of-service","value":"nodeshutdown","effect":"NoSchedule"}`)},
		{"node: the taint under both effects", false, taints(down, mark, oos, `{"key":"node.kubernetes.io/out-of-service","value":"nodeshutdown","effect":"NoSchedule"}`)},
		{"node: a mark that is not a time", false, taints(down, `{"`+FencedAtAnnotation+`":"soon"}`, oos)},
		{"node: another taint", false, taints(down, `{}`, `{"key":"x","effect":"NoSchedule"}`)},
		{"node: drop the unreachable taint", false, merge(down, `{"spec":{"taints":[]}}`)},
		{"node: fence plus a label", false, merge(down, `{"metadata":{"labels":{"x":"y"}}}`)},
		{"node: another annotation", false, merge(down, `{"metadata":{"annotations":{"x":"y"}}}`)},
		{"node: cordon", false, merge(up, `{"spec":{"unschedulable":true}}`)},
		{"node: lift from a Ready node", true, taints(unfenced(back), `{"`+FencedAtAnnotation+`":null}`)},
		{"node: lift the taint, keep the mark", false, taints(unfenced(back), `{}`)},
		{"node: lift every taint", false, merge(back, `{"metadata":{"annotations":{"`+FencedAtAnnotation+`":null}},"spec":{"taints":[]}}`)},
		{"node: adopt a taint someone else put on", false, merge(manual, `{"metadata":{"annotations":`+mark+`}}`)},
		{"node: lift a taint someone else put on", false, taints(unfenced(manualBack), `{}`)},
		{"node: a status write", false, func() error {
			return fence.Status().Patch(ctx, up, client.RawPatch(types.MergePatchType,
				[]byte(`{"status":{"conditions":[{"type":"Ready","status":"Unknown","reason":"forged"}]}}`)), client.DryRunAll)
		}},
		{"node: delete", false, func() error { return fence.Delete(ctx, up, client.DryRunAll) }},
		{"node: create", false, func() error {
			return fence.Create(ctx, &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "forged"}}, client.DryRunAll)
		}},
		{"machine: the joined label", true, merge(m, `{"metadata":{"labels":{"`+JoinedLabel+`":"true"}}}`)},
		{"machine: the joined label as false", false, merge(m, `{"metadata":{"labels":{"`+JoinedLabel+`":"false"}}}`)},
		{"machine: another label", false, merge(m, `{"metadata":{"labels":{"x":"y"}}}`)},
		{"machine: drop its pool label", false, merge(m, `{"metadata":{"labels":{"nodepool":null}}}`)},
		{"machine: an annotation", false, merge(m, `{"metadata":{"annotations":{"cluster.x-k8s.io/remediate-machine":""}}}`)},
		{"machine: a spec field", false, merge(m, `{"spec":{"providerID":"hcloud://1"}}`)},
		{"machine: delete", false, func() error { return fence.Delete(ctx, m, client.DryRunAll) }},
		{"machine: a status write", false, func() error {
			return fence.Status().Patch(ctx, m, client.RawPatch(types.MergePatchType, []byte(`{"status":{"phase":"Failed"}}`)), client.DryRunAll)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.write()
			switch {
			case tc.allow && err != nil:
				t.Fatalf("denied, want allowed: %v", err)
			case !tc.allow && err == nil:
				t.Fatal("allowed, want denied by the policy")
			case !tc.allow && !deniedByPolicy(err):
				t.Fatalf("denied, but not by the node fence policy: %v", err)
			}
		})
	}

	// The fence's own code, not a hand-written patch, passes the policy with
	// the identity it confines: it fences the unreachable node, lifts the
	// fence from the Ready one, and stamps the Machine.
	f := &fixture{p: &fakeProvider{off: map[string]bool{server: true}}, now: lost.Add(time.Hour)}
	f.r = &Reconciler{
		Machines: fence, MachineNamespace: capiNS, MachineSelector: labels.SelectorFromSet(labels.Set{"nodepool": "bex-tenant-0"}),
		Nodes: fence, Live: fence, NodeSelector: labels.Everything(), Provider: f.p, MaxUnreachable: DefaultMaxUnreachable,
		UnreachableFor: DefaultUnreachableFor, Now: func() time.Time { return f.now },
	}
	must(t, admin.Create(ctx, &coordinationv1.Lease{ObjectMeta: metav1.ObjectMeta{Namespace: corev1.NamespaceNodeLease, Name: dead}}))
	createMachine(ctx, t, admin, machine("m-b", "tenant-b", "2"))
	createMachine(ctx, t, admin, machine("m-c", "tenant-c", "3"))
	liveDown := &corev1.Node{}
	must(t, admin.Get(ctx, client.ObjectKey{Name: dead}, liveDown))
	for range 2 { // the sighting, then the fence once the wait has passed
		if _, err := f.r.fence(ctx, liveDown); err != nil {
			t.Fatalf("fence: %v", err)
		}
		f.now = f.now.Add(DefaultUnreachableFor)
	}
	if _, err := f.r.ReconcileNode(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: "tenant-c"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.ReconcileMachine(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Namespace: capiNS, Name: "m-b"}}); err != nil {
		t.Fatal(err)
	}
	got := &corev1.Node{}
	must(t, admin.Get(ctx, client.ObjectKey{Name: dead}, got))
	if outOfServiceTaint(got) == nil {
		t.Fatalf("the fence's own taint was not applied: %+v", got.Spec.Taints)
	}
	must(t, admin.Get(ctx, client.ObjectKey{Name: "tenant-c"}, got))
	if outOfServiceTaint(got) != nil || got.Annotations[FencedAtAnnotation] != "" {
		t.Fatalf("the fence's own lift was not applied: %+v %v", got.Spec.Taints, got.Annotations)
	}
	stamped := capi.NewMachine()
	must(t, admin.Get(ctx, client.ObjectKey{Namespace: capiNS, Name: "m-b"}, stamped))
	if stamped.GetLabels()[JoinedLabel] != "true" {
		t.Fatalf("the fence's own stamp was not applied: %v", stamped.GetLabels())
	}

	// The policy confines only the fence: another identity may still taint.
	if err := admin.Patch(ctx, up, client.RawPatch(types.MergePatchType, []byte(`{"spec":{"taints":[`+oos+`]}}`)), client.DryRunAll); err != nil {
		t.Fatalf("the policy denied another identity: %v", err)
	}
}

// createMachine creates m with its status (the node it runs), which a create
// alone drops.
func createMachine(ctx context.Context, t *testing.T, c client.Client, m *unstructured.Unstructured) *unstructured.Unstructured {
	t.Helper()
	status := m.Object["status"]
	must(t, c.Create(ctx, m))
	m.Object["status"] = status
	must(t, c.Status().Update(ctx, m))
	return m
}

// createNode creates node with its status, which a create alone drops.
func createNode(ctx context.Context, t *testing.T, c client.Client, node *corev1.Node) *corev1.Node {
	t.Helper()
	status := node.Status
	must(t, c.Create(ctx, node))
	node.Status = status
	must(t, c.Status().Update(ctx, node))
	return node
}

// envtestAssets finds the API server binaries `make test` downloads, or skips.
func envtestAssets(t *testing.T) string {
	t.Helper()
	if dir := os.Getenv("KUBEBUILDER_ASSETS"); dir != "" {
		return dir
	}
	matches, _ := filepath.Glob(filepath.Join("..", "..", "bin", "k8s", "*"))
	if len(matches) == 0 {
		t.Skip("no envtest binaries: run through `make test`")
	}
	return matches[0]
}

// machineCRD is just enough of CAPI's Machine for admission to see one.
func machineCRD() *apiextensionsv1.CustomResourceDefinition {
	preserve := true
	return &apiextensionsv1.CustomResourceDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "machines.cluster.x-k8s.io"},
		Spec: apiextensionsv1.CustomResourceDefinitionSpec{
			Group: capi.MachineGVK.Group,
			Names: apiextensionsv1.CustomResourceDefinitionNames{Plural: "machines", Singular: "machine", Kind: "Machine", ListKind: "MachineList"},
			Scope: apiextensionsv1.NamespaceScoped,
			Versions: []apiextensionsv1.CustomResourceDefinitionVersion{{
				Name: capi.MachineGVK.Version, Served: true, Storage: true,
				Schema:       &apiextensionsv1.CustomResourceValidation{OpenAPIV3Schema: &apiextensionsv1.JSONSchemaProps{Type: "object", XPreserveUnknownFields: &preserve}},
				Subresources: &apiextensionsv1.CustomResourceSubresources{Status: &apiextensionsv1.CustomResourceSubresourceStatus{}},
			}},
		},
	}
}

func applyPolicy(ctx context.Context, t *testing.T, c client.Client) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "deploy", "gitops", "base", "node-fence-admission.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	for {
		obj := &unstructured.Unstructured{}
		if err := decoder.Decode(obj); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			t.Fatal(err)
		}
		must(t, c.Create(ctx, obj))
	}
}

func waitDenied(t *testing.T, write func() error) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		if err := write(); deniedByPolicy(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the node fence admission policy never took effect")
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func deniedByPolicy(err error) bool {
	return err != nil && strings.Contains(err.Error(), "bex-node-fence-writes")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
