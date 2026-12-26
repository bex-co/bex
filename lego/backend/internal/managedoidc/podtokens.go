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

package managedoidc

import (
	"cmp"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"

	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The claims a TokenReview of a pod-bound ServiceAccount token carries in
// status.user.extra: the pod the kubelet asked for the token for.
const (
	extraPodName = "authentication.kubernetes.io/pod-name"
	extraPodUID  = "authentication.kubernetes.io/pod-uid"
)

// PodTokens answers the node driver managed-oidc.csi.bex.co with one pod's
// token files (docs/ADR116-managed-oidc.md D9, w41/m9), on bex-api's
// in-cluster listener at appv1alpha1.ManagedOIDCPodTokensPath. The driver
// proves the pod with the pod's own ServiceAccount token, which the kubelet
// requested for the driver's audience. PodTokens reviews it, reads the Pod it
// names and the App that owns that Pod, and signs every file the Pod's volume
// lists, each token with a jti of its own (oidcissuer.Issuer.Mint). It signs
// from the App and from what the operator wrote into the Pod's spec, never
// from what the driver says, so a node obtains tokens only for the pods the
// kubelet runs there.
type PodTokens struct {
	// Client creates TokenReviews and reads Pods and Apps; bex-api's own
	// identity, uncached.
	Client  client.Client
	Issuer  *oidcissuer.Issuer
	Metrics *Metrics
}

// podTokenRefusal is an answer other than the files: its status, and the
// message the driver logs.
type podTokenRefusal struct {
	status int
	msg    string
}

func (e *podTokenRefusal) Error() string { return e.msg }

func refuse(status int, format string, args ...any) error {
	return &podTokenRefusal{status: status, msg: fmt.Sprintf(format, args...)}
}

// errWithheld is the 204 answer: no new tokens for this pod.
var errWithheld = errors.New("no new tokens")

// The results bex_managed_oidc_pod_token_requests_total counts.
const (
	podTokensIssued   = "issued"
	podTokensWithheld = "withheld"
	podTokensRefused  = "refused"
	podTokensFailed   = "failed"
)

// ServeHTTP answers one POST (appv1alpha1.ManagedOIDCPodTokensPath; the mux
// pattern names the method).
func (h *PodTokens) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	files, err := h.files(r)
	var refusal *podTokenRefusal
	switch {
	case err == nil:
		h.Metrics.podTokens(podTokensIssued)
		w.Header().Set("Cache-Control", "no-store")
		core.WriteJSON(w, http.StatusOK, appv1alpha1.ManagedOIDCPodTokens{Files: files})
	case errors.Is(err, errWithheld):
		h.Metrics.podTokens(podTokensWithheld)
		w.WriteHeader(http.StatusNoContent)
	case errors.As(err, &refusal):
		result := podTokensRefused
		if refusal.status >= http.StatusInternalServerError {
			result = podTokensFailed
			log.Printf("managed oidc: pod tokens: %s", refusal.msg)
		}
		h.Metrics.podTokens(result)
		http.Error(w, refusal.msg, refusal.status)
	default:
		h.Metrics.podTokens(podTokensFailed)
		log.Printf("managed oidc: pod tokens: %v", err)
		http.Error(w, "the pod's tokens could not be signed", http.StatusInternalServerError)
	}
}

// files is the pod's token directory, keyed by file name.
func (h *PodTokens) files(r *http.Request) (map[string][]byte, error) {
	ctx := r.Context()
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if token = strings.TrimSpace(token); !ok || token == "" {
		return nil, refuse(http.StatusUnauthorized, "a pod's ServiceAccount token is required as the bearer")
	}
	review := &authenticationv1.TokenReview{Spec: authenticationv1.TokenReviewSpec{
		Token:     token,
		Audiences: []string{appv1alpha1.ManagedOIDCCSIDriver},
	}}
	if err := h.Client.Create(ctx, review); err != nil {
		return nil, refuse(http.StatusServiceUnavailable, "reviewing the pod's token: %v", err)
	}
	st := review.Status
	if !st.Authenticated || !slices.Contains(st.Audiences, appv1alpha1.ManagedOIDCCSIDriver) {
		return nil, refuse(http.StatusUnauthorized, "the token does not review for audience %s", appv1alpha1.ManagedOIDCCSIDriver)
	}
	namespace, account, ok := serviceAccountOf(st.User.Username)
	podName, podUID := one(st.User.Extra[extraPodName]), one(st.User.Extra[extraPodUID])
	if !ok || podName == "" || podUID == "" {
		return nil, refuse(http.StatusUnauthorized, "the token is not a ServiceAccount token bound to a pod")
	}

	var pod corev1.Pod
	switch err := h.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: podName}, &pod); {
	case apierrors.IsNotFound(err):
		return nil, refuse(http.StatusNotFound, "pod %s/%s is gone", namespace, podName)
	case err != nil:
		return nil, refuse(http.StatusServiceUnavailable, "reading pod %s/%s: %v", namespace, podName, err)
	}
	if string(pod.UID) != podUID {
		return nil, refuse(http.StatusNotFound, "pod %s/%s is another pod than the token's", namespace, podName)
	}
	if sa := cmp.Or(pod.Spec.ServiceAccountName, "default"); sa != account {
		return nil, refuse(http.StatusForbidden, "pod %s/%s runs as %s, not the token's %s", namespace, podName, sa, account)
	}
	decision, err := podDecision(&pod)
	if err != nil {
		return nil, refuse(http.StatusForbidden, "pod %s/%s: %v", namespace, podName, err)
	}

	appName := pod.Labels[appv1alpha1.LabelApp]
	if appName == "" {
		return nil, refuse(http.StatusForbidden, "pod %s/%s belongs to no App", namespace, podName)
	}
	// The App's metadata alone: its uid, labels and deletion are all the
	// answer reads, and a status can be large.
	var app metav1.PartialObjectMetadata
	app.SetGroupVersionKind(appv1alpha1.SchemeGroupVersion.WithKind("App"))
	switch err := h.Client.Get(ctx, client.ObjectKey{Namespace: namespace, Name: appName}, &app); {
	case apierrors.IsNotFound(err):
		return nil, refuse(http.StatusForbidden, "pod %s/%s belongs to no App: %s is gone", namespace, podName, appName)
	case err != nil:
		return nil, refuse(http.StatusServiceUnavailable, "reading App %s/%s: %v", namespace, appName, err)
	}
	current := &appv1alpha1.App{ObjectMeta: app.ObjectMeta}
	if !isPodOf(&pod, current) {
		return nil, refuse(http.StatusForbidden, "pod %s/%s is not a pod of the current App %s: %s or %s names another App, or it carries neither",
			namespace, podName, appName, appv1alpha1.LabelAppUID, core.LabelAppID)
	}
	// Below Pro, without an issuer or for a service being deleted: the pod
	// keeps what it holds, as a downgraded release's pods keep only
	// expiring tokens.
	if app.DeletionTimestamp != nil || app.Labels[appv1alpha1.LabelManagedOIDC] != appv1alpha1.ManagedOIDCEnabled {
		return nil, errWithheld
	}

	files, _, err := signGrants(h.Issuer.Mint, subjectOf(current), grantsOf(decision, decision.MountedProviders(), false))
	switch {
	case errors.Is(err, oidcissuer.ErrNotLoaded), errors.Is(err, oidcissuer.ErrStale), errors.Is(err, oidcissuer.ErrNoSigningKey):
		return nil, refuse(http.StatusServiceUnavailable, "signing %s's tokens: %v", appName, err)
	case err != nil:
		return nil, fmt.Errorf("signing %s/%s's tokens: %w", namespace, appName, err)
	}
	return files, nil
}

// isPodOf reports whether pod's labels tie it to app itself, not only to app's
// name, which outlives an App. The operator labels an instance and a cron run
// with the service's id, a job, shell, pre-deploy or initial deploy hook pod
// with the App's uid (it may not carry the id, which the service's Services
// select on), and an instance or run under a widened container policy with
// both. So a pod needs one of the two, and each it carries must be app's.
func isPodOf(pod *corev1.Pod, app *appv1alpha1.App) bool {
	uid, hasUID := pod.Labels[appv1alpha1.LabelAppUID]
	id, hasID := pod.Labels[core.LabelAppID]
	return (hasUID || hasID) &&
		(!hasUID || uid == string(app.UID)) &&
		(!hasID || id == core.AppIncarnationID(app))
}

// podDecision is the decision pod's one volume of the driver records.
func podDecision(pod *corev1.Pod) (*appv1alpha1.ManagedOIDCStatus, error) {
	var found []*corev1.CSIVolumeSource
	for i := range pod.Spec.Volumes {
		if v := pod.Spec.Volumes[i].CSI; v != nil && v.Driver == appv1alpha1.ManagedOIDCCSIDriver {
			found = append(found, v)
		}
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("it has %d volumes of %s, not one", len(found), appv1alpha1.ManagedOIDCCSIDriver)
	}
	return appv1alpha1.ManagedOIDCStatusFromCSIAttributes(found[0].VolumeAttributes)
}

// serviceAccountOf splits a ServiceAccount's username,
// system:serviceaccount:<namespace>:<name>.
func serviceAccountOf(username string) (namespace, name string, ok bool) {
	rest, ok := strings.CutPrefix(username, "system:serviceaccount:")
	if !ok {
		return "", "", false
	}
	namespace, name, ok = strings.Cut(rest, ":")
	return namespace, name, ok && namespace != "" && name != ""
}

// one is the single value of a TokenReview extra, or "" for none or several.
func one(values authenticationv1.ExtraValue) string {
	if len(values) != 1 {
		return ""
	}
	return values[0]
}
