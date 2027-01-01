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

package build

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/k8sname"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	kpackAPIVersion = "kpack.io/v1alpha2"
	// ClusterBuilderName is the GitOps-managed Paketo ClusterBuilder the
	// buildpack path uses and freshness metrics observe.
	ClusterBuilderName        = "bex"
	kpackReadyCondition       = "Ready"
	kpackSucceededCondition   = "Succeeded"
	kpackServiceAccountPrefix = "bex-kpack-"
	kpackPurposeLabel         = "app.bex.co/kpack-purpose"
	// kpackBuildLabel is on every pod kpack creates; the bex-kpack-build-pods
	// admission policy requires it.
	kpackBuildLabel = "kpack.io/build"
)

var (
	kpackImageGVK = appv1alpha1.KpackGroupVersion.WithKind("Image")
	kpackBuildGVK = appv1alpha1.KpackGroupVersion.WithKind("Build")
	// ClusterBuilderGVK is the cluster-scoped kpack builder the metrics
	// collector reads without importing kpack's Go types.
	ClusterBuilderGVK = schema.GroupVersionKind{Group: "kpack.io", Version: "v1alpha2", Kind: "ClusterBuilder"}
)

// Namespaces are where builds run: their Jobs in Jobs, and the kpack Images of
// buildpack builds in Kpack, "" being beside the Jobs.
type Namespaces struct {
	Jobs  string
	Kpack string
}

// kpack lists where a kpack Image can be, the namespace this operator writes it
// to first. The Jobs' namespace is always one: an operator without a namespace
// for kpack wrote there.
func (n Namespaces) kpack() []string {
	if n.Kpack == "" || n.Kpack == n.Jobs {
		return []string{n.Jobs}
	}
	return []string{n.Kpack, n.Jobs}
}

// namespaces are the build's own.
func (o Options) namespaces() Namespaces {
	return Namespaces{Jobs: o.Namespace, Kpack: o.KpackNamespace}
}

// kpackNamespace is where the build's kpack objects are written.
func (o Options) kpackNamespace() string {
	return o.namespaces().kpack()[0]
}

// KpackImage constructs the kpack Image resource for one App generation, built
// from the source image its source Job pushed (kpackSourceJob), named by
// sourceDigest. It is unstructured on purpose: the operator needs only this
// narrow stable contract, avoiding kpack's controller implementation and large
// Knative dependency graph.
func KpackImage(o Options, sourceDigest string) *unstructured.Unstructured {
	env := make([]any, 0, len(o.BuildEnv))
	for _, item := range o.BuildEnv {
		// kpack rejects SecretKeyRef in Image env. The controller already
		// supplies literal BP_/BPE_ entries only; keep this boundary defensive.
		if item.Name == "" || item.ValueFrom != nil {
			continue
		}
		// kpack v0.18 copies these values into its prepare Pod's PLATFORM_ENV_
		// variables before writing buildpack env files: escape that kubelet pass.
		env = append(env, map[string]any{"name": item.Name, "value": execution.KubernetesLiteral(item.Value)})
	}

	build := map[string]any{
		"buildTimeout": int64(BuildTimeout / time.Second),
		"nodeSelector": map[string]any{execution.NodePoolLabel: execution.UntrustedNodePool},
		"tolerations": []any{map[string]any{
			"key":      execution.BuildPoolTaintKey,
			"operator": "Equal",
			"value":    execution.BuildPoolTaintValue,
			"effect":   "NoSchedule",
		}},
		// Ephemeral-storage matches the Dockerfile/native build bound (round-13
		// #4): buildpack steps executing tenant-controlled Git source can fill
		// node-local disk, and bex-build-kpack carries no namespace LimitRange/Quota —
		// the per-workload spec is the only bound. Same 10Gi/16G the build Job's
		// workspace containers carry.
		"resources": map[string]any{
			"requests": map[string]any{"cpu": buildCPURequest, "memory": buildMemoryRequest, "ephemeral-storage": buildEphemeralRequest},
			"limits":   map[string]any{"cpu": buildCPULimit, "memory": buildMemoryLimit, "ephemeral-storage": buildEphemeralLimit},
		},
	}
	if len(env) > 0 {
		build["env"] = env
	}

	spec := map[string]any{
		"tag":                o.KpackImageRef(),
		"serviceAccountName": kpackServiceAccountName(o),
		"builder": map[string]any{
			"name": ClusterBuilderName,
			"kind": "ClusterBuilder",
		},
		// The source image is the root directory itself (sourcePack), so no
		// subPath: kpack would mount that directory of its source volume,
		// which the app's group cannot write to, instead of the volume's root.
		"source": map[string]any{
			"registry": map[string]any{"image": o.kpackSourceImage(sourceDigest)},
		},
		"failedBuildHistoryLimit":  int64(1),
		"successBuildHistoryLimit": int64(1),
		"imageTaggingStrategy":     "None",
		"cache": map[string]any{
			"registry": map[string]any{"tag": o.KpackCacheRef()},
		},
		"build": build,
	}
	if o.SignKeySecret != "" {
		// kpack discovers the cosign key through the Image service account.
		spec["cosign"] = map[string]any{}
	}

	image := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": kpackAPIVersion,
		"kind":       "Image",
		"metadata": map[string]any{
			"name":      kpackImageName(o),
			"namespace": o.kpackNamespace(),
		},
		"spec": spec,
	}}
	image.SetLabels(kpackArtifactLabels(o, kpackImagePurpose))
	return image
}

// kpackSourceRule is the failure a kpack build reports for a repository it
// cannot fetch over HTTPS. It names the forms bex-api admits.
const kpackSourceRule = "the buildpack builder fetches source only over HTTPS: the repository must be an https URL, " +
	"or a GitHub SSH URL (git@github.com:owner/repo.git or ssh://git@github.com/owner/repo.git)"

// ensureBuildpack is the kpack (Cloud Native Buildpack) mirror of EnsureBuild:
// it runs the release's source Job (kpackSourceJob), then creates the
// per-generation kpack Image from the source image it pushed, and returns the
// build's current Observation without blocking (ADR060 §D1). Until the source
// Job has pushed, the Observation is the Job's, exactly as a BuildKit build
// Job's: a failed clone fails the build with the same step, reason and fault.
// kpack reports a single Ready condition rather than pod scheduling, so a
// not-yet-terminal Image is reported PhaseBuilding — kpack owns its own
// queueing/caching. BuildTimeout is enforced by the Job's and the Image's own
// deadlines, not an operator-side clock.
func ensureBuildpack(ctx context.Context, o Options) (Observation, error) {
	// bex-api admits an https repository or a GitHub SSH spelling, which the
	// build clone fetches as https. Anything else reached the App CR some
	// other way, and no build plane allows its transport (plain http, or SSH
	// with no key): fail the build for good, before creating anything, and
	// name the forms that build.
	if !strings.HasPrefix(appv1alpha1.GitHubHTTPSRepo(o.Repo), "https://") {
		return Observation{Phase: PhaseFailed, Message: kpackSourceRule, FailedStep: clonePhase,
			Tail: kpackSourceRule, Fault: FaultTenant}, nil
	}
	// Once the release's Image exists it is the build: a source Job its TTL
	// reaped since is not run again. Its service account is kept as this
	// operator writes it, without the clone token an older one gave kpack.
	switch started, err := startedKpackImage(ctx, o); {
	case err != nil:
		return Observation{}, err
	case started != nil:
		if err := ensureKpackCredentials(ctx, o, started.GetNamespace()); err != nil {
			return Observation{}, fmt.Errorf("build: prepare kpack credentials: %w", err)
		}
		return observeKpackImage(ctx, o, started)
	}

	owned := execution.ArtifactIdentity{Name: o.Name, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
	job, created, err := execution.EnsureOwnedJob(ctx, o.Client, kpackSourceJob(o), owned, "build")
	if err != nil {
		return Observation{}, err
	}
	// Every Observation of this pass reports the source Job's dispatch.
	dispatched := func(obs Observation) Observation {
		obs.Created, obs.CloneLines, obs.CloneNarrated = created, cloneWritesLines(job), cloneHasEnv(job, cloneNarratedEnv)
		return obs
	}
	if obs := observeBuildJob(ctx, o, job, ""); obs.Phase != PhaseSucceeded {
		return dispatched(obs), nil
	}
	digest, pods, err := kpackSourceDigest(ctx, o, job.Name)
	if err != nil {
		return Observation{}, fmt.Errorf("build: read the source image of %s: %w", job.Name, err)
	}
	if digest == "" {
		// The Job's verdict can reach this pass before its pod's does. A
		// finished Job whose pods are gone said its digest to nobody: run it
		// again.
		if pods == 0 && execution.JobFinished(job) {
			if err := deleteArtifact(ctx, o.Client, "build Job", job, client.Preconditions{UID: &job.UID},
				client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil {
				return Observation{}, err
			}
		}
		return dispatched(Observation{Phase: PhaseBuilding}), nil
	}

	image := KpackImage(o, digest)
	if err := ensureKpackCredentials(ctx, o, image.GetNamespace()); err != nil {
		return Observation{}, fmt.Errorf("build: prepare kpack credentials: %w", err)
	}
	if err := o.Client.Create(ctx, image); err != nil && !apierrors.IsAlreadyExists(err) {
		return Observation{}, fmt.Errorf("build: create kpack image %s: %w", image.GetName(), err)
	}
	if err := o.Client.Get(ctx, client.ObjectKeyFromObject(image), image); err != nil {
		return Observation{}, fmt.Errorf("build: get kpack image %s: %w", image.GetName(), err)
	}
	obs, err := observeKpackImage(ctx, o, image)
	return dispatched(obs), err
}

// startedKpackImage is the release's kpack Image, nil before it has one. A build
// that an operator without KpackNamespace started is finished where it runs.
func startedKpackImage(ctx context.Context, o Options) (*unstructured.Unstructured, error) {
	for _, namespace := range o.namespaces().kpack() {
		image := newKpackImage()
		key := client.ObjectKey{Namespace: namespace, Name: kpackImageName(o)}
		if err := o.Client.Get(ctx, key, image); err == nil {
			return image, nil
		} else if !apierrors.IsNotFound(err) {
			return nil, fmt.Errorf("build: get kpack image %s: %w", key, err)
		}
	}
	return nil, nil
}

// observeKpackImage is the build's Observation once its kpack Image exists.
func observeKpackImage(ctx context.Context, o Options, cur *unstructured.Unstructured) (Observation, error) {
	if err := checkKpackArtifact(cur, o, kpackImagePurpose); err != nil {
		return Observation{}, fmt.Errorf("build: check kpack image identity %s: %w", cur.GetName(), err)
	}
	condition, found := kpackCondition(cur, kpackReadyCondition)
	if found {
		switch condition.Status {
		case corev1.ConditionTrue:
			latest, _, _ := unstructured.NestedString(cur.Object, "status", "latestImage")
			if latest == "" {
				return Observation{}, fmt.Errorf("build: kpack image %s is Ready but status.latestImage is empty", cur.GetName())
			}
			return Observation{Phase: PhaseSucceeded, Image: canonicalKpackImage(o, latest)}, nil
		case corev1.ConditionFalse:
			// The kpack message is the buildpack builder's own words (condition
			// text / step logs) — tenant-appropriate output, unlike the Job
			// path's Kubernetes condition text. Carry it as the quoted tail so
			// the composed failure reason keeps showing it (w6/m123).
			msg := kpackFailureMessage(ctx, o.Client, cur, condition)
			return Observation{Phase: PhaseFailed, Message: msg,
				FailedStep: "buildpack build", Tail: execution.FailureTail(msg)}, nil
		}
	}
	return Observation{Phase: PhaseBuilding}, nil
}

// canonicalKpackImage maps the HTTP-only in-cluster alias back to the operator's
// canonical registry name. Both names reach the same Zot Service; keeping the
// canonical name in App status preserves kubelet hosts.toml, pull-secret, and
// admission-verifier behavior shared with Dockerfile builds.
func canonicalKpackImage(o Options, image string) string {
	if o.kpackRegistry() == o.Registry {
		return image
	}
	prefix := o.KpackRegistry + "/"
	if !strings.HasPrefix(image, prefix) {
		return image
	}
	return o.Registry + "/" + strings.TrimPrefix(image, prefix)
}

type kpackStatusCondition struct {
	Type    string
	Status  corev1.ConditionStatus
	Reason  string
	Message string
}

func kpackCondition(obj *unstructured.Unstructured, conditionType string) (kpackStatusCondition, bool) {
	conditions, found, _ := unstructured.NestedSlice(obj.Object, "status", "conditions")
	if !found {
		return kpackStatusCondition{}, false
	}
	for _, raw := range conditions {
		m, ok := raw.(map[string]any)
		if !ok || stringValue(m["type"]) != conditionType {
			continue
		}
		return kpackStatusCondition{
			Type:    conditionType,
			Status:  corev1.ConditionStatus(stringValue(m["status"])),
			Reason:  stringValue(m["reason"]),
			Message: stringValue(m["message"]),
		}, true
	}
	return kpackStatusCondition{}, false
}

func kpackFailureMessage(ctx context.Context, cl client.Client, image *unstructured.Unstructured, ready kpackStatusCondition) string {
	if ref, _, _ := unstructured.NestedString(image.Object, "status", "latestBuildRef"); ref != "" {
		build := newKpackBuild()
		if err := cl.Get(ctx, client.ObjectKey{Namespace: image.GetNamespace(), Name: ref}, build); err == nil {
			if condition, ok := kpackCondition(build, kpackSucceededCondition); ok {
				return conditionMessage(condition)
			}
		}
	}
	return conditionMessage(ready)
}

func conditionMessage(condition kpackStatusCondition) string {
	switch {
	case condition.Reason != "" && condition.Message != "":
		return condition.Reason + ": " + condition.Message
	case condition.Message != "":
		return condition.Message
	case condition.Reason != "":
		return condition.Reason
	default:
		return "unknown build failure"
	}
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func newKpackImage() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(kpackImageGVK)
	return u
}

func newKpackBuild() *unstructured.Unstructured {
	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(kpackBuildGVK)
	return u
}

func newKpackImageList() *unstructured.UnstructuredList {
	u := &unstructured.UnstructuredList{}
	u.SetGroupVersionKind(kpackImageGVK.GroupVersion().WithKind("ImageList"))
	return u
}

func newKpackBuildList() *unstructured.UnstructuredList {
	u := &unstructured.UnstructuredList{}
	u.SetGroupVersionKind(kpackBuildGVK.GroupVersion().WithKind("BuildList"))
	return u
}

const (
	kpackImagePurpose          = "image"
	kpackServiceAccountPurpose = "service-account"
	kpackRegistrySecretPurpose = "registry-credential"
	kpackSigningKeyPurpose     = "signing-key"
)

func kpackRevision(o Options) string {
	if o.Revision == "" {
		return defaultRevision
	}
	return strings.ToLower(o.Revision)
}

func kpackArtifactName(o Options, readable, purpose string) string {
	return k8sname.Stable(readable,
		"kpack", strings.ToLower(o.Name), o.AppUID, kpackRevision(o), purpose)
}

func kpackImageName(o Options) string {
	return kpackArtifactName(o, "bld-"+o.Name+"-"+kpackRevision(o), kpackImagePurpose)
}

func kpackServiceAccountName(o Options) string {
	return kpackArtifactName(o, kpackServiceAccountPrefix+o.Name, kpackServiceAccountPurpose)
}

func kpackArtifactLabels(o Options, purpose string) map[string]string {
	o.Namespace = o.kpackNamespace() // the log-shipper compares it with the App's
	labels := buildLabels(o)
	labels[kpackPurposeLabel] = purpose
	labels[appv1alpha1.LabelBuildRevision] = kpackRevision(o)
	return labels
}

func checkKpackArtifact(obj metav1.Object, o Options, purpose string) error {
	identity := execution.ArtifactIdentity{Name: o.Name, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
	if err := identity.CheckOwner(obj); err != nil {
		return err
	}
	labels := obj.GetLabels()
	if labels[kpackPurposeLabel] != purpose || labels[appv1alpha1.LabelBuildRevision] != kpackRevision(o) {
		return fmt.Errorf("artifact %s/%s has mismatched kpack purpose or revision", obj.GetNamespace(), obj.GetName())
	}
	return nil
}

// claimKpackArtifact validates a deterministic name before CreateOrUpdate can
// mutate it. Empty metadata denotes a new object; any persisted or labeled
// object must already belong to the exact App UID, revision, and purpose.
func claimKpackArtifact(obj metav1.Object, o Options, purpose string) error {
	if obj.GetResourceVersion() != "" || obj.GetUID() != "" || len(obj.GetLabels()) > 0 {
		if err := checkKpackArtifact(obj, o, purpose); err != nil {
			return err
		}
	}
	obj.SetLabels(kpackArtifactLabels(o, purpose))
	return nil
}

// ensureKpackCredentials writes the service account kpack builds the release
// with, and the Secrets it lists, to namespace.
func ensureKpackCredentials(ctx context.Context, o Options, namespace string) error {
	var secretRefs []corev1.ObjectReference
	var imagePullSecrets []corev1.LocalObjectReference
	if o.PushSecret != "" {
		name, err := ensureKpackRegistrySecret(ctx, o, namespace)
		if err != nil {
			return err
		}
		secretRefs = append(secretRefs, corev1.ObjectReference{Name: name})
		imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{Name: name})
	}
	if o.SignKeySecret != "" {
		name, err := ensureKpackSigningKey(ctx, o, namespace)
		if err != nil {
			return err
		}
		secretRefs = append(secretRefs, corev1.ObjectReference{Name: name})
	}

	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: kpackServiceAccountName(o), Namespace: namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, o.Client, sa, func() error {
		if err := claimKpackArtifact(sa, o, kpackServiceAccountPurpose); err != nil {
			return err
		}
		sa.Secrets = secretRefs
		sa.ImagePullSecrets = imagePullSecrets
		sa.AutomountServiceAccountToken = new(false)
		return nil
	})
	return err
}

func ensureKpackRegistrySecret(ctx context.Context, o Options, namespace string) (string, error) {
	var source corev1.Secret
	if err := o.Client.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.PushSecret}, &source); err != nil {
		return "", fmt.Errorf("get registry push secret %s: %w", o.PushSecret, err)
	}
	data := source.Data[corev1.DockerConfigJsonKey]
	if len(data) == 0 {
		data = source.Data["config.json"]
	}
	if len(data) == 0 {
		return "", fmt.Errorf("registry push secret %s has neither %s nor config.json", o.PushSecret, corev1.DockerConfigJsonKey)
	}
	var config struct {
		Auths map[string]json.RawMessage `json:"auths"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("parse registry push secret %s: %w", o.PushSecret, err)
	}
	if config.Auths == nil {
		config.Auths = map[string]json.RawMessage{}
	}
	registry := o.kpackRegistry()
	if _, exists := config.Auths[registry]; !exists && registry != o.Registry {
		if auth, ok := config.Auths[o.Registry]; ok {
			config.Auths[registry] = auth
		}
	}
	data, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	name := kpackArtifactName(o, "bld-"+o.Name+"-kpack-registry", kpackRegistrySecretPurpose)
	return name, writeKpackSecret(ctx, o, client.ObjectKey{Namespace: namespace, Name: name}, kpackRegistrySecretPurpose,
		corev1.SecretTypeDockerConfigJson, map[string][]byte{corev1.DockerConfigJsonKey: data})
}

// ensureKpackSigningKey names the signing key in namespace. kpack reads only the
// Secrets beside its Image, so elsewhere than in the Jobs' namespace, where the
// install keeps the key, the build gets a copy of its own.
func ensureKpackSigningKey(ctx context.Context, o Options, namespace string) (string, error) {
	if namespace == o.Namespace {
		return o.SignKeySecret, nil
	}
	var key corev1.Secret
	if err := o.Client.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.SignKeySecret}, &key); err != nil {
		return "", fmt.Errorf("get signing key secret %s: %w", o.SignKeySecret, err)
	}
	name := kpackArtifactName(o, "bld-"+o.Name+"-kpack-signing", kpackSigningKeyPurpose)
	return name, writeKpackSecret(ctx, o, client.ObjectKey{Namespace: namespace, Name: name}, kpackSigningKeyPurpose, key.Type, key.Data)
}

func writeKpackSecret(ctx context.Context, o Options, key client.ObjectKey, purpose string, kind corev1.SecretType, data map[string][]byte) error {
	dst := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: key.Name, Namespace: key.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, o.Client, dst, func() error {
		if err := claimKpackArtifact(dst, o, purpose); err != nil {
			return err
		}
		dst.Type, dst.Data = kind, data
		return nil
	})
	return err
}

func buildLabels(o Options) map[string]string {
	appNamespace := ""
	if o.AppNamespace != "" && o.AppNamespace != o.Namespace {
		appNamespace = o.AppNamespace
	}
	labels := execution.PodLabels(o.Name, o.AppUID, buildComponent, o.Workspace, appNamespace, false)
	labels[appv1alpha1.LabelBuild] = o.Name
	return labels
}

// buildJobLabels are a BuildKit build Job's labels: the shared build labels
// plus the release revision, as kpack artifacts carry, so bex-api can attribute
// a Job to its release (w1/m184: platform rebuilds meter no build minutes).
func buildJobLabels(o Options) map[string]string {
	labels := buildLabels(o)
	labels[appv1alpha1.LabelBuildRevision] = o.Revision
	return labels
}

// activeKpackImages counts the non-terminal kpack Images matching sel — the
// kpack half of every active-build counter (one workspace's or the whole build
// plane's; the caller supplies the selector) — in total and per workspace
// label.
func activeKpackImages(ctx context.Context, cl client.Client, in Namespaces, sel client.MatchingLabels) (int, map[string]int, error) {
	images, err := listKpackImages(ctx, cl, in, sel)
	active, byWorkspace := 0, map[string]int{}
	for i := range images {
		if !kpackImageTerminal(&images[i]) {
			active++
			byWorkspace[images[i].GetLabels()[execution.LabelWorkspace]]++
		}
	}
	return active, byWorkspace, err
}

// listKpackImages lists the kpack Images matching sel. A cluster with no kpack
// CRDs installed has none, and that is not an error: kpack is one of two
// builders, and an operator that only ever runs Dockerfile builds must not have
// its admission gate fail closed on a missing API group.
func listKpackImages(ctx context.Context, cl client.Client, in Namespaces, sel client.MatchingLabels) ([]unstructured.Unstructured, error) {
	var found []unstructured.Unstructured
	for _, namespace := range in.kpack() {
		images := newKpackImageList()
		if err := cl.List(ctx, images, client.InNamespace(namespace), sel); err != nil {
			if missingKpack(err) {
				return nil, nil
			}
			return nil, fmt.Errorf("list kpack Images in %s: %w", namespace, err)
		}
		found = append(found, images.Items...)
	}
	return found, nil
}

func kpackImageTerminal(image *unstructured.Unstructured) bool {
	condition, found := kpackCondition(image, kpackReadyCondition)
	return found && (condition.Status == corev1.ConditionTrue || condition.Status == corev1.ConditionFalse)
}
