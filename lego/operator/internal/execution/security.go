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

// Package execution owns the common identity and pod-level defaults for every
// short-lived workload that executes tenant-controlled source or images.
package execution

import (
	"context"
	"slices"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	// LabelApp aliases the canonical App label in lego/types (v1alpha1),
	// which the backend also reads; like LabelAppUID below it, this name
	// stays so execution's callers keep their convention.
	LabelApp    = appv1alpha1.LabelApp
	LabelAppUID = appv1alpha1.LabelAppUID
	// LabelContainerPolicy is operator-authored admission evidence, never a
	// tenant-selected capability list. Only widened-policy (image-v1,
	// render-v1) workloads carry it.
	LabelContainerPolicy = "app.bex.co/container-policy"
	// LabelDatabaseUID and LabelKeyValueUID are LabelAppUID's siblings for the
	// two other parent kinds that own cleanup Jobs. All three bind a Job to one
	// exact parent lifetime, so a recreated parent never adopts the old Job.
	LabelDatabaseUID = "app.bex.co/database-uid"
	LabelKeyValueUID = "app.bex.co/keyvalue-uid"
	LabelComponent   = appv1alpha1.LabelComponent
	LabelWorkspace   = appv1alpha1.LabelWorkspace
	// LabelEnvironment is a pod's environment id, the identity an isolated
	// environment's network boundary selects (w4/m342). Aliases the
	// canonical key in lego/types (v1alpha1).
	LabelEnvironment   = appv1alpha1.LabelEnvironment
	LabelAppNamespace  = "app.bex.co/app-namespace"
	LabelVerifyImage   = "app.bex.co/verify-image"
	VerifyImageEnabled = "enabled"
	// ManagedByLabel marks objects the operator (not a tenant) owns: the
	// NetworkPolicies its reconcilers CreateOrUpdate and the registry Secrets
	// they mint. ManagedByOperator is its only value. The controllers and the
	// registry alias these instead of hand-writing the key, so a rename cannot
	// orphan the objects from their owner.
	ManagedByLabel    = "app.bex.co/managed-by"
	ManagedByOperator = "bex-operator"
	// LabelFreePlan marks the pods of a free-plan App. The platform's
	// deny-free-plan-smtp-egress policy (deploy/gitops/base/tenant-node-egress.yaml)
	// selects it to refuse outbound TCP 25/465/587, as Render does for free
	// instances (w8/m127), and the egress meter gives it Render's Free
	// outbound connection cap (w41/m8). Paid Apps carry no label, so their
	// templates are unchanged. It aliases the canonical key in lego/types
	// (v1alpha1), which the meter reads without importing this package.
	LabelFreePlan = appv1alpha1.LabelFreePlan
	FreePlanValue = appv1alpha1.FreePlanValue
	// LabelPrivateNetwork marks a pod that sends private network traffic but
	// receives none. On Render, background workers, cron jobs and free
	// instances "can send private network requests, but they can't receive
	// them" (render.com/docs/private-network). The platform's
	// deny-send-only-private-ingress policy
	// (deploy/gitops/base/tenant-node-egress.yaml) refuses every
	// workspace-labeled source to a pod carrying it (w6/m640).
	// PrivateNetworkSendOnly is its only value.
	LabelPrivateNetwork    = "app.bex.co/private-network"
	PrivateNetworkSendOnly = "send-only"
	// NodePoolLabel/UntrustedNodePool alias the canonical node-pool key in
	// lego/types (v1alpha1), shared with bex-api's outbound-IP selection.
	NodePoolLabel     = appv1alpha1.LabelNodePool
	UntrustedNodePool = appv1alpha1.NodePoolTenant

	// BuildPoolTaintKey/Value name the taint the dedicated build node pools
	// (bex-tenant-lg, bex-tenant-burst) register with at bootstrap
	// (docs/ADR060 § dedicated build pool). Only build pods tolerate it:
	// serving, pre-deploy, and publish pods must keep being repelled so a
	// long-lived workload can never land on — and pin — an elastic build node
	// (observed 2026-08: single-instance CNPG PDBs kept bex-tenant-burst
	// undrainable for 6 days).
	BuildPoolTaintKey   = "bex.co/build-only"
	BuildPoolTaintValue = "true"

	// ServingPoolKey is both the node label and the NoSchedule taint key of
	// the dedicated serving pools (bex-tenant-xl, bex-tenant-xxl; w2/m250)
	// for the compute tiers a standard bex-tenant-0 node cannot hold. The
	// value is the pool name the tier names in lego/types/tiers (servingPool).
	// Those nodes still carry bex.co/pool=tenant; the taint keeps every other
	// workload — smaller tiers, builds, datastores — off them, so a pool node
	// exists (and is billed) only while such a service runs.
	ServingPoolKey = "bex.co/serving-pool"

	// OverflowTaintKey/Value name the NoSchedule (and PreferNoSchedule) taint
	// of bex-tenant-0-overflow, the cpx42 nodes the cluster autoscaler adds
	// when bex-tenant-0's eight cx43 are full and removes once their pods fit
	// back on them (docs/ADR053-node-instance-types.md § Overflow onto cpx).
	// Only a pod the autoscaler can move back tolerates it (TolerateOverflow).
	OverflowTaintKey   = "bex.co/overflow"
	OverflowTaintValue = "true"

	// SafeToEvictAnnotation set to "false" on a pod keeps the cluster
	// autoscaler from removing its node while it runs.
	SafeToEvictAnnotation = "cluster-autoscaler.kubernetes.io/safe-to-evict"

	// LabelProtectedFromTenantMount marks an operator-projected Secret that a
	// tenant workload must never mount (codex F1) — e.g. the shared S3 backup
	// credential the Database/KeyValue reconcilers copy into a datastore's own
	// namespace. Kubelet secret projection needs no pod-side API token, so pod
	// hardening alone does not stop a co-located tenant App from naming such a
	// Secret in EnvFrom/volume/env; the App reconcile rejects any reference to a
	// Secret carrying this label. The canonical constant lives in the shared
	// types module so bex-api stamps the same label on the operational Secrets
	// it writes (round-11 #1); these aliases keep the operator's import sites
	// stable.
	LabelProtectedFromTenantMount = appv1alpha1.LabelProtectedFromTenantMount
	ProtectedFromTenantMount      = appv1alpha1.ProtectedFromTenantMount
)

// ProtectFromTenantMount adds LabelProtectedFromTenantMount to an existing
// Secret that lacks it, and writes nothing else. A failure is logged and not
// returned: the label only hardens the mount refusal, so it never holds up
// what the Secret is for, and the next pass tries again.
func ProtectFromTenantMount(ctx context.Context, c client.Client, secret *corev1.Secret) {
	if secret.Labels[LabelProtectedFromTenantMount] == ProtectedFromTenantMount {
		return
	}
	before := client.MergeFrom(secret.DeepCopy())
	metav1.SetMetaDataLabel(&secret.ObjectMeta, LabelProtectedFromTenantMount, ProtectedFromTenantMount)
	if err := c.Patch(ctx, secret, before); err != nil {
		logf.FromContext(ctx).Error(err, "labelling a Secret protected from tenant mounts failed; continuing",
			"namespace", secret.Namespace, "secret", secret.Name)
	}
}

// PodLabels returns the common labels that let logging, admission, and network
// policy select every execution variant consistently. Extra mechanism-specific
// labels can be added by the caller.
func PodLabels(app, appUID, component, workspace, appNamespace string, verifyImage bool) map[string]string {
	labels := map[string]string{
		LabelApp:       app,
		LabelComponent: component,
	}
	if appUID != "" {
		labels[LabelAppUID] = appUID
	}
	if workspace != "" {
		labels[LabelWorkspace] = workspace
	}
	if appNamespace != "" {
		labels[LabelAppNamespace] = appNamespace
	}
	if verifyImage {
		labels[LabelVerifyImage] = VerifyImageEnabled
	}
	return labels
}

// HardenPod applies the defaults shared by all untrusted execution pods. A
// mechanism may add a narrower container security context, but it must not
// restore the ambient Kubernetes API token or broaden node placement.
func HardenPod(spec *corev1.PodSpec) {
	spec.AutomountServiceAccountToken = new(false)
	spec.HostUsers = new(false) // pod user namespace; requires containerd 2.x + UserNamespacesSupport
	spec.NodeSelector = map[string]string{NodePoolLabel: UntrustedNodePool}
	if spec.SecurityContext == nil {
		spec.SecurityContext = &corev1.PodSecurityContext{}
	}
	if spec.SecurityContext.SeccompProfile == nil {
		spec.SecurityContext.SeccompProfile = &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault}
	}
}

// RestrictedContainerSecurityContext is the container hardening every tenant
// container and build/publish step shares: no privilege escalation, all
// capabilities dropped, RuntimeDefault seccomp. runAsNonRoot is deliberately
// absent — tenant images may run as root (PSS baseline, not restricted; see
// docs/ADR022-tenant-isolation.md). A mechanism that needs a narrower context
// (a fixed non-root UID, restored file ownership) layers extra fields on top
// of it; it must not relax these three.
func RestrictedContainerSecurityContext() *corev1.SecurityContext {
	return &corev1.SecurityContext{
		AllowPrivilegeEscalation: new(false),
		Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		SeccompProfile:           &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
	}
}

// PlaceOnServingPool sets a tenant pod's serving-pool placement from its
// tier's pool (a compute or Key Value tier's servingPool): for a named pool, a toleration of
// exactly that pool's taint and a REQUIRED node affinity to its label, so the
// pod lands only there — never on a standard node it cannot fit, nor on the
// other pool. An empty pool clears both, so the projection is idempotent and a
// tier change back down leaves the pod with today's placement. It owns the
// whole Tolerations/Affinity of the pods it is applied to (serving, cron,
// pre-deploy and Valkey pods carry no other), and never widens beyond the
// `bex.co/pool=tenant` set the pool's nodes also belong to.
func PlaceOnServingPool(spec *corev1.PodSpec, pool string) {
	spec.Tolerations, spec.Affinity = nil, nil
	if pool == "" {
		return
	}
	TolerateServingPool(spec, pool)
	spec.Affinity = &corev1.Affinity{NodeAffinity: &corev1.NodeAffinity{
		RequiredDuringSchedulingIgnoredDuringExecution: &corev1.NodeSelector{
			NodeSelectorTerms: []corev1.NodeSelectorTerm{{
				MatchExpressions: []corev1.NodeSelectorRequirement{{
					Key:      ServingPoolKey,
					Operator: corev1.NodeSelectorOpIn,
					Values:   []string{pool},
				}},
			}},
		},
	}}
}

// TolerateOverflow settles an App's own pod's overflow toleration (ADR053 §
// Overflow onto cpx): Equal bex.co/overflow=true:NoSchedule when the pod is
// one the cluster autoscaler can move back off an overflow node, none
// otherwise. That is a pod with no serving pool, no persistentVolumeClaim and
// no emptyDir: a serving-pool pod belongs on its own pool, and a volume of
// either kind would keep the autoscaler from handing the node back. The pod
// does not tolerate the pool's PreferNoSchedule taint, so the scheduler still
// prefers a bex-tenant-0 node with room. Call it after PlaceOnServingPool and
// after the last volume is added; the admission policy
// (operator-workload-admission.yaml) refuses the toleration anywhere else.
func TolerateOverflow(spec *corev1.PodSpec) {
	spec.Tolerations = slices.DeleteFunc(spec.Tolerations, func(t corev1.Toleration) bool { return t.Key == OverflowTaintKey })
	if len(spec.Tolerations) == 0 {
		spec.Tolerations = nil
	}
	if !movableToOverflow(spec) {
		return
	}
	spec.Tolerations = append(spec.Tolerations, corev1.Toleration{
		Key:      OverflowTaintKey,
		Operator: corev1.TolerationOpEqual,
		Value:    OverflowTaintValue,
		Effect:   corev1.TaintEffectNoSchedule,
	})
}

// movableToOverflow reports a pod TolerateOverflow lets onto the overflow
// pool: no serving-pool toleration, no persistentVolumeClaim, no emptyDir.
func movableToOverflow(spec *corev1.PodSpec) bool {
	return !slices.ContainsFunc(spec.Tolerations, func(t corev1.Toleration) bool { return t.Key == ServingPoolKey }) &&
		!slices.ContainsFunc(spec.Volumes, func(v corev1.Volume) bool {
			return v.PersistentVolumeClaim != nil || v.EmptyDir != nil
		})
}

// TolerateServingPool lets a pod that must sit beside an App's own pod — the
// disk snapshot Job mounting its ReadWriteOnce volume — schedule onto that
// App's dedicated serving pool, without requiring it: the App may be parked
// with its volume free to attach anywhere. An empty pool adds nothing.
func TolerateServingPool(spec *corev1.PodSpec, pool string) {
	if pool == "" {
		return
	}
	spec.Tolerations = append(spec.Tolerations, corev1.Toleration{
		Key:      ServingPoolKey,
		Operator: corev1.TolerationOpEqual,
		Value:    pool,
		Effect:   corev1.TaintEffectNoSchedule,
	})
}

// TolerateBuildPool lets a build pod schedule onto the tainted dedicated
// build node pools in addition to the untainted tenant pool. It widens
// eligibility within the untrusted `bex.co/pool=tenant` selector set by
// HardenPod, never beyond it.
func TolerateBuildPool(spec *corev1.PodSpec) {
	spec.Tolerations = append(spec.Tolerations, corev1.Toleration{
		Key:      BuildPoolTaintKey,
		Operator: corev1.TolerationOpEqual,
		Value:    BuildPoolTaintValue,
		Effect:   corev1.TaintEffectNoSchedule,
	})
}
