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
	"net/url"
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
)

var (
	kpackImageGVK = appv1alpha1.KpackGroupVersion.WithKind("Image")
	kpackBuildGVK = appv1alpha1.KpackGroupVersion.WithKind("Build")
	// ClusterBuilderGVK is the cluster-scoped kpack builder the metrics
	// collector reads without importing kpack's Go types.
	ClusterBuilderGVK = schema.GroupVersionKind{Group: "kpack.io", Version: "v1alpha2", Kind: "ClusterBuilder"}
)

// KpackImage constructs the kpack Image resource for one App generation. It is
// unstructured on purpose: the operator needs only this narrow stable contract,
// avoiding kpack's controller implementation and large Knative dependency graph.
func KpackImage(o Options) *unstructured.Unstructured {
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
		// node-local disk, and bex-build carries no namespace LimitRange/Quota —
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
		"source": map[string]any{
			"git": map[string]any{
				// kpack fetches a GitHub SSH spelling as its HTTPS URL, as every
				// other plane does (execution.GitHTTPSTransport): kpack holds no
				// SSH key, so an SSH fetch could never succeed (w8/130).
				"url":      appv1alpha1.GitHubHTTPSRepo(o.Repo),
				"revision": o.Ref,
			},
			"subPath": o.RootDir,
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
			"namespace": o.Namespace,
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
// it creates the per-generation kpack Image if absent and returns its current
// Observation without blocking (ADR060 §D1). kpack reports a single Ready
// condition rather than pod scheduling, so a not-yet-terminal Image is reported
// PhaseBuilding — kpack owns its own queueing/caching. BuildTimeout is enforced
// by the Image's own spec.build.buildTimeout, not an operator-side clock.
func ensureBuildpack(ctx context.Context, o Options) (Observation, error) {
	// bex-api admits an https repository or a GitHub SSH spelling, which
	// KpackImage fetches as https. Anything else reached the App CR some other
	// way, and kpack would try it over a transport no build plane allows (plain
	// http, or SSH with no key): fail the build for good, before creating
	// anything, and name the forms that build.
	if !strings.HasPrefix(appv1alpha1.GitHubHTTPSRepo(o.Repo), "https://") {
		return Observation{Phase: PhaseFailed, Message: kpackSourceRule, FailedStep: clonePhase,
			Tail: kpackSourceRule, Fault: FaultTenant}, nil
	}
	if err := ensureKpackCredentials(ctx, o); err != nil {
		return Observation{}, fmt.Errorf("build: prepare kpack credentials: %w", err)
	}
	image := KpackImage(o)
	key := client.ObjectKeyFromObject(image)
	if err := o.Client.Create(ctx, image); err != nil && !apierrors.IsAlreadyExists(err) {
		return Observation{}, fmt.Errorf("build: create kpack image %s: %w", key.Name, err)
	}
	cur := newKpackImage()
	if err := o.Client.Get(ctx, key, cur); err != nil {
		return Observation{}, fmt.Errorf("build: get kpack image %s: %w", key.Name, err)
	}
	if err := checkKpackArtifact(cur, o, kpackImagePurpose); err != nil {
		return Observation{}, fmt.Errorf("build: check kpack image identity %s: %w", key.Name, err)
	}
	condition, found := kpackCondition(cur, kpackReadyCondition)
	if found {
		switch condition.Status {
		case corev1.ConditionTrue:
			latest, _, _ := unstructured.NestedString(cur.Object, "status", "latestImage")
			if latest == "" {
				return Observation{}, fmt.Errorf("build: kpack image %s is Ready but status.latestImage is empty", key.Name)
			}
			return Observation{Phase: PhaseSucceeded, Image: canonicalKpackImage(o, latest)}, nil
		case corev1.ConditionFalse:
			// The kpack message is the buildpack builder's own words (condition
			// text / step logs) — tenant-appropriate output, unlike the Job
			// path's Kubernetes condition text. Carry it as the quoted tail so
			// the composed failure reason keeps showing it (w6/m123).
			msg := kpackFailureMessage(ctx, o.Client, cur, condition)
			return Observation{Phase: PhaseFailed, Message: msg,
				FailedStep: "buildpack build", Tail: failureTail(msg)}, nil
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
	kpackGitSecretPurpose      = "git-credential"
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

func ensureKpackCredentials(ctx context.Context, o Options) error {
	var secretRefs []corev1.ObjectReference
	var imagePullSecrets []corev1.LocalObjectReference
	if o.PushSecret != "" {
		name, err := ensureKpackRegistrySecret(ctx, o)
		if err != nil {
			return err
		}
		secretRefs = append(secretRefs, corev1.ObjectReference{Name: name})
		imagePullSecrets = append(imagePullSecrets, corev1.LocalObjectReference{Name: name})
	}
	if o.CloneSecret != "" {
		name, err := ensureKpackGitSecret(ctx, o)
		if err != nil {
			return err
		}
		secretRefs = append(secretRefs, corev1.ObjectReference{Name: name})
	}
	if o.SignKeySecret != "" {
		secretRefs = append(secretRefs, corev1.ObjectReference{Name: o.SignKeySecret})
	}

	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: kpackServiceAccountName(o), Namespace: o.Namespace}}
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

func ensureKpackRegistrySecret(ctx context.Context, o Options) (string, error) {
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
	dst := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: o.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, o.Client, dst, func() error {
		if err := claimKpackArtifact(dst, o, kpackRegistrySecretPurpose); err != nil {
			return err
		}
		dst.Type = corev1.SecretTypeDockerConfigJson
		dst.Data = map[string][]byte{corev1.DockerConfigJsonKey: data}
		return nil
	})
	return name, err
}

func ensureKpackGitSecret(ctx context.Context, o Options) (string, error) {
	var source corev1.Secret
	if err := o.Client.Get(ctx, client.ObjectKey{Namespace: o.Namespace, Name: o.CloneSecret}, &source); err != nil {
		return "", fmt.Errorf("get clone secret %s: %w", o.CloneSecret, err)
	}
	token := source.Data["token"]
	if len(token) == 0 {
		return "", fmt.Errorf("clone secret %s has no token key", o.CloneSecret)
	}
	// SECURITY (codex #5): the clone token is a GitHub installation token — it
	// must only be presented to github.com, never to the (tenant-mutable) repo
	// origin. kpack annotates the BasicAuth secret with this origin and presents
	// it whenever kpack fetches that host; a non-github.com origin would leak the
	// token to an attacker-controlled server. Reject any origin that is not
	// exactly github.com when a clone token is present. The origin is the URL
	// KpackImage hands kpack, so a GitHub SSH spelling's token attaches to
	// https://github.com, where kpack fetches it.
	origin, err := gitHTTPOrigin(appv1alpha1.GitHubHTTPSRepo(o.Repo))
	if err != nil {
		return "", err
	}
	if origin != "https://github.com" {
		return "", fmt.Errorf("kpack clone token is github-scoped but repo origin is %q; refusing to send token to non-github origin", origin)
	}
	name := kpackArtifactName(o, "bld-"+o.Name+"-kpack-git", kpackGitSecretPurpose)
	dst := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: o.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, o.Client, dst, func() error {
		if err := claimKpackArtifact(dst, o, kpackGitSecretPurpose); err != nil {
			return err
		}
		dst.Annotations = map[string]string{"kpack.io/git": origin}
		dst.Type = corev1.SecretTypeBasicAuth
		dst.Data = map[string][]byte{
			corev1.BasicAuthUsernameKey: []byte("x-access-token"),
			corev1.BasicAuthPasswordKey: token,
		}
		return nil
	})
	return name, err
}

func gitHTTPOrigin(repo string) (string, error) {
	u, err := url.Parse(repo)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", fmt.Errorf("kpack token authentication requires an http(s) repository URL, got %q", repo)
	}
	return u.Scheme + "://" + u.Host, nil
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
// namespace's; the caller supplies the selector) — in total and per workspace
// label.
func activeKpackImages(ctx context.Context, cl client.Client, namespace string, sel client.MatchingLabels) (int, map[string]int, error) {
	images, err := listKpackImages(ctx, cl, namespace, sel)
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
func listKpackImages(ctx context.Context, cl client.Client, namespace string, sel client.MatchingLabels) ([]unstructured.Unstructured, error) {
	images := newKpackImageList()
	if err := cl.List(ctx, images, client.InNamespace(namespace), sel); err != nil {
		if missingKpack(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list kpack Images in %s: %w", namespace, err)
	}
	return images.Items, nil
}

func kpackImageTerminal(image *unstructured.Unstructured) bool {
	condition, found := kpackCondition(image, kpackReadyCondition)
	return found && (condition.Status == corev1.ConditionTrue || condition.Status == corev1.ConditionFalse)
}
