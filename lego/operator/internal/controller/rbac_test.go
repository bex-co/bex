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
	"os"
	"path/filepath"
	"slices"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	rbacv1 "k8s.io/api/rbac/v1"
	sigsyaml "sigs.k8s.io/yaml"
)

// parseClusterRoles reads a (possibly multi-document) YAML file and returns all ClusterRole objects.
func parseClusterRoles(path string) []rbacv1.ClusterRole {
	raw, err := os.ReadFile(path)
	Expect(err).NotTo(HaveOccurred(), "reading %s", path)

	var roles []rbacv1.ClusterRole
	for doc := range bytes.SplitSeq(raw, []byte("---")) {
		doc = bytes.TrimSpace(doc)
		if len(doc) == 0 {
			continue
		}
		var cr rbacv1.ClusterRole
		if err := sigsyaml.Unmarshal(doc, &cr); err != nil {
			continue
		}
		if cr.Kind == "ClusterRole" {
			roles = append(roles, cr)
		}
	}
	return roles
}

// parseRoles reads a (possibly multi-document) YAML file and returns all Role objects.
func parseRoles(path string) []rbacv1.Role {
	raw, err := os.ReadFile(path)
	Expect(err).NotTo(HaveOccurred(), "reading %s", path)

	var roles []rbacv1.Role
	for doc := range bytes.SplitSeq(raw, []byte("---")) {
		doc = bytes.TrimSpace(doc)
		if len(doc) == 0 {
			continue
		}
		var r rbacv1.Role
		if err := sigsyaml.Unmarshal(doc, &r); err != nil {
			continue
		}
		if r.Kind == "Role" {
			roles = append(roles, r)
		}
	}
	return roles
}

// clusterRoleHasSecretsRead returns true if any rule grants get/list/watch/* on secrets.
func clusterRoleHasSecretsRead(cr rbacv1.ClusterRole) bool {
	for _, rule := range cr.Rules {
		if !ruleCoversSecrets(rule) {
			continue
		}
		for _, v := range rule.Verbs {
			if v == "get" || v == "list" || v == "watch" || v == "*" {
				return true
			}
		}
	}
	return false
}

func ruleCoversSecrets(rule rbacv1.PolicyRule) bool {
	for _, r := range rule.Resources {
		if r == "secrets" || r == "*" {
			return true
		}
	}
	return false
}

// grants flattens rules to "group/resource[name]: verbs", one line per
// resource, so splitting or reordering a rule changes nothing and any widening,
// a wildcard included, is a line of its own.
func grants(rules []rbacv1.PolicyRule) []string {
	verbs := map[string][]string{}
	for _, rule := range rules {
		for _, url := range rule.NonResourceURLs {
			verbs["url "+url] = append(verbs["url "+url], rule.Verbs...)
		}
		names := rule.ResourceNames
		if len(names) == 0 {
			names = []string{""}
		}
		for _, group := range rule.APIGroups {
			for _, resource := range rule.Resources {
				for _, name := range names {
					key := strings.TrimPrefix(group+"/"+resource, "/")
					if name != "" {
						key += "[" + name + "]"
					}
					verbs[key] = append(verbs[key], rule.Verbs...)
				}
			}
		}
	}
	lines := make([]string, 0, len(verbs))
	for key, granted := range verbs {
		slices.Sort(granted)
		lines = append(lines, key+": "+strings.Join(slices.Compact(granted), " "))
	}
	slices.Sort(lines)
	return lines
}

var _ = Describe("RBAC least-privilege invariants", func() {
	// Paths relative to this file's directory (lego/operator/internal/controller/).
	operatorClusterRole := filepath.Join("..", "..", "config", "rbac", "role.yaml")
	apiClusterRole := filepath.Join("..", "..", "config", "api", "rbac.yaml")
	operatorAppsRole := filepath.Join("..", "..", "..", "..", "deploy", "gitops", "base", "operator-apps-rbac.yaml")

	It("operator ClusterRole (manager-role) has no cluster-wide secrets read", func() {
		for _, cr := range parseClusterRoles(operatorClusterRole) {
			Expect(clusterRoleHasSecretsRead(cr)).To(BeFalse(),
				"ClusterRole %q must not grant cluster-wide secrets read — scope it to the apps namespace Role in deploy/gitops/base/operator-apps-rbac.yaml",
				cr.Name)
		}
	})

	It("operator ClusterRole can read ReplicaSets for rollout diagnosis", func() {
		var verbs []string
		for _, cr := range parseClusterRoles(operatorClusterRole) {
			for _, rule := range cr.Rules {
				if !slices.Contains(rule.APIGroups, "apps") || !slices.Contains(rule.Resources, "replicasets") {
					continue
				}
				verbs = append(verbs, rule.Verbs...)
			}
		}
		Expect(verbs).To(ContainElements("get", "list", "watch"),
			"rolloutQuotaBlockMessage lists ReplicaSets through the cluster-wide manager cache")
		for _, verb := range []string{"create", "update", "patch", "delete", "*"} {
			Expect(verbs).NotTo(ContainElement(verb),
				"the operator only diagnoses ReplicaSet status; the Deployment controller owns ReplicaSet mutation")
		}
	})

	// w4/m364: the autoscaler reads pod utilization from metrics.k8s.io with
	// the manager's ServiceAccount. Without this grant every read was refused
	// on production and every autoscaled service held its count, while every
	// test passed: envtest runs without RBAC and the unit tests fake the reader.
	It("operator ClusterRole can read pod metrics for the autoscaler", func() {
		var verbs []string
		for _, cr := range parseClusterRoles(operatorClusterRole) {
			for _, rule := range cr.Rules {
				if !slices.Contains(rule.APIGroups, "metrics.k8s.io") || !slices.Contains(rule.Resources, "pods") {
					continue
				}
				verbs = append(verbs, rule.Verbs...)
			}
		}
		Expect(verbs).To(ContainElements("get", "list"),
			"NewMetricsServerReader lists /apis/metrics.k8s.io/v1beta1/namespaces/<ns>/pods; keep the "+
				"+kubebuilder:rbac:groups=metrics.k8s.io marker beside the App reconciler and re-run `make manifests`")
	})

	It("bex-api ClusterRole (api-role) has no cluster-wide secrets read", func() {
		for _, cr := range parseClusterRoles(apiClusterRole) {
			Expect(clusterRoleHasSecretsRead(cr)).To(BeFalse(),
				"ClusterRole %q must not grant cluster-wide secrets read — scope it to the apps namespace Role in deploy/gitops/base/bex-api-apps-rbac.yaml",
				cr.Name)
		}
	})

	It("operator-apps Role covers full secrets CRUD for tenant-namespace operations", func() {
		roles := parseRoles(operatorAppsRole)
		Expect(roles).To(HaveLen(1), "operator-apps-rbac.yaml should define exactly one Role")

		var secretsVerbs []string
		for _, rule := range roles[0].Rules {
			if ruleCoversSecrets(rule) {
				secretsVerbs = append(secretsVerbs, rule.Verbs...)
			}
		}
		Expect(secretsVerbs).To(ContainElements("get", "list", "watch", "create", "update", "patch", "delete"),
			"operator-apps Role must grant full secrets CRUD for keyvalue + database + clone-secret operations")
	})

	// Its own namespace holds the platform's keys: the operator reads the three it
	// uses by name and lists none.
	It("operator reads exactly its named keys in bex-system", func() {
		roles := parseRoles(filepath.Join("..", "..", "..", "..", "deploy", "gitops", "base", "operator-backup-minter-rbac.yaml"))
		Expect(roles).To(HaveLen(1), "operator-backup-minter-rbac.yaml should define exactly one Role")
		Expect(roles[0].Namespace).To(Equal("bex-system"))
		Expect(grants(roles[0].Rules)).To(Equal([]string{
			"secrets[bex-build-cache-minter]: get",
			"secrets[bex-disk-snapshot-age]: get",
			"secrets[bex-tenant-backup-minter]: get",
		}))
	})

	It("bex-api ClusterRole covers keyvalues (bex-api manages KeyValue CRs)", func() {
		var hasKeyvalues bool
		for _, cr := range parseClusterRoles(apiClusterRole) {
			for _, rule := range cr.Rules {
				for _, res := range rule.Resources {
					if res == "keyvalues" {
						hasKeyvalues = true
					}
				}
			}
		}
		Expect(hasKeyvalues).To(BeTrue(),
			"api-role ClusterRole must grant keyvalues access — bex-api/internal/keyvalue/service.go uses List/Get/Create/Delete")
	})

	// The NamespaceReconciler binds these ClusterRoles into every workspace's
	// namespaces (lego/backend/internal/store/namespaces.go), Secrets included,
	// and Argo CD applies the file once it is on main. Six of the seven could be
	// widened to every verb on every resource with no check failing (2026-12-23).
	// To change a grant, change it here too and say in the commit why the
	// component needs it.
	It("tenant ClusterRoles grant exactly what this lists", func() {
		const crud = "create delete get list patch update watch"
		want := map[string][]string{
			"bex-tenant-operator": {
				"configmaps: create get update",
				"secrets: " + crud,
				"serviceaccounts: " + crud,
			},
			"bex-tenant-api": {
				"acme.cert-manager.io/challenges: list",
				"acme.cert-manager.io/orders: list",
				"barmancloud.cnpg.io/objectstores[bex-tenant-postgres]: get",
				"batch/jobs: get list",
				"cert-manager.io/certificates: list",
				"networking.k8s.io/ingresses: get list",
				"pods/log: get",
				"pods: get list",
				"postgresql.cnpg.io/backups: list",
				"secrets: create delete get list patch update",
			},
			"bex-tenant-ssh-gateway": {
				"app.bex.co/appjobs: delete get",
				"app.bex.co/apps: get list",
				"pods/exec: create get",
				"pods: get list",
			},
			"bex-tenant-sandbox-api": {
				"pods: get list",
			},
			"bex-tenant-sandbox-server": {
				"configmaps: " + crud,
				"persistentvolumeclaims: " + crud,
				"pods/exec: create get",
				"pods/log: " + crud,
				"pods: " + crud,
				"sandbox.opensandbox.io/batchsandboxes: " + crud,
				"sandbox.opensandbox.io/pools: " + crud,
				"sandbox.opensandbox.io/sandboxsnapshots: " + crud,
				"services: " + crud,
			},
			"bex-operator-snapshot-pull": {
				"secrets: create get patch update",
			},
			"bex-tenant-sandbox-controller": {
				"batch/jobs/status: get patch update",
				"batch/jobs: " + crud,
				"configmaps: get list watch",
				"events: " + crud,
				"pods/status: get patch update",
				"pods: " + crud,
				"sandbox.opensandbox.io/batchsandboxes/finalizers: update",
				"sandbox.opensandbox.io/batchsandboxes/status: get patch update",
				"sandbox.opensandbox.io/batchsandboxes: " + crud,
				"sandbox.opensandbox.io/pools/finalizers: update",
				"sandbox.opensandbox.io/pools/status: get patch update",
				"sandbox.opensandbox.io/pools: " + crud,
				"sandbox.opensandbox.io/sandboxsnapshots/finalizers: update",
				"sandbox.opensandbox.io/sandboxsnapshots/status: get patch update",
				"sandbox.opensandbox.io/sandboxsnapshots: " + crud,
			},
		}
		got := map[string][]string{}
		for _, cr := range parseClusterRoles(filepath.Join("..", "..", "..", "..", "deploy", "gitops", "base", "tenant-namespace-clusterroles.yaml")) {
			Expect(got).NotTo(HaveKey(cr.Name), "two ClusterRoles named %s", cr.Name)
			Expect(cr.AggregationRule).To(BeNil(), "%s would also grant whatever its aggregation selects", cr.Name)
			got[cr.Name] = grants(cr.Rules)
		}
		for name, lines := range want {
			Expect(got[name]).To(Equal(lines), "ClusterRole %s", name)
		}
		Expect(got).To(HaveLen(len(want)), "a tenant ClusterRole this does not list, or one it lists is gone")
	})
})
