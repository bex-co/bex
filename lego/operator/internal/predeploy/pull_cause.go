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

package predeploy

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/registrylogin"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// PullCredential is the registry credential a read or a pull of an image the
// user supplied carries, and where its owner sets it.
type PullCredential struct {
	// Held says it carries one.
	Held bool
	// OnSource says the image is the service's build source's, whose credential
	// reads and pulls it (ADR097): the owner adds, fixes or removes it there.
	OnSource bool
}

// ImageOnSource reports whether app runs its build source's image, not one of
// its own. A source built from Git has no registry credential to name, but its
// builds live in the platform's registry, which refuses in other words
// (BuildPullCause).
func ImageOnSource(app *appv1alpha1.App) bool {
	return app.Spec.Image == "" && app.Spec.BuildSource != nil
}

// PodCredential is what a pod of the service named app pulls an image the user
// supplied with. A build's pull secret is the platform's, so any pull secret on
// such a pod is the registry credential.
func PodCredential(ctx context.Context, cl client.Reader, namespace, app string, secrets []corev1.LocalObjectReference) PullCredential {
	cred := PullCredential{Held: len(secrets) > 0}
	var service appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: app}, &service); err == nil {
		cred.OnSource = ImageOnSource(&service)
	}
	return cred
}

// RegistryRefusal says why a registry refused image, as one of the causes
// Render lists for an Image Pull Failed event: "Image not found (404 error)",
// "Authentication error" and "Rate limited (429 error)", each with what to do
// (render.com/docs/deploying-an-image). status is the registry's HTTP answer.
// A 401 or 403 to a pull that held cred means the registry refused that
// credential, which is what the owner must fix (Docker Hub answers 401, GHCR
// 403, even for a public image; w4/m301), and so does ECR's 400
// (ECRRefusedLogin); to one that held none, that the image may need one. Both
// name where the credential is set: this service, or its build source. Any
// other status keeps naming itself. Worded from the shared templates, which the
// dashboard words in its own language (w4/566).
func RegistryRefusal(image string, status int, cred PullCredential) string {
	refusedCredential, refusedAccess := appv1alpha1.DeployReasonImageCredential, appv1alpha1.DeployReasonImageAccess
	if cred.OnSource {
		refusedCredential, refusedAccess = appv1alpha1.DeployReasonImageSourceCredential, appv1alpha1.DeployReasonImageSourceAccess
	}
	imageParam := appv1alpha1.DeployReasonParam{Name: "image", Value: image}
	hostParam := appv1alpha1.DeployReasonParam{Name: "host", Value: RegistryHost(image)}
	statusParam := appv1alpha1.DeployReasonParam{Name: "status", Value: strconv.Itoa(status)}
	denied := status == http.StatusUnauthorized || status == http.StatusForbidden
	switch {
	case status == http.StatusNotFound:
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound, imageParam)
	case cred.Held && denied, ECRRefusedLogin(image, status, cred.Held):
		return appv1alpha1.FormatDeployReason(refusedCredential, hostParam, imageParam, statusParam)
	case denied:
		return appv1alpha1.FormatDeployReason(refusedAccess, imageParam, hostParam)
	case status == http.StatusTooManyRequests:
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryRateLimited, hostParam, imageParam)
	}
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRead, imageParam, statusParam)
}

// ECRRefusedLogin reports whether status is ECR refusing the credential a read
// of image carried where another registry's would say nothing about it: ECR
// answers a token it cannot read with 400, and only an expired one with 403.
func ECRRefusedLogin(image string, status int, credentialed bool) bool {
	return credentialed && status == http.StatusBadRequest && registrylogin.Serves(registrylogin.AWSECR, RegistryHost(image))
}

// UserPullFailure is a node's failed pull of an image the user supplied,
// worded as the Render cause the kubelet's message names, as a refused image
// metadata read is (RegistryRefusal). A registry that answered 5xx or could
// not be reached is Render's "Registry unavailable"; a pull the platform's
// own proxy stopped asked no registry, and is the platform's failure
// (internalPullFailure). ok is false when the message names no cause (a
// back-off line without the error behind it), or the pod reports no image to
// name: the caller answers UnnamedPullFailure. cred is RegistryRefusal's.
func UserPullFailure(image, kubelet string, cred PullCredential) (msg string, ok bool) {
	status := kubeletPullStatus(kubelet)
	switch {
	case status == 0 || image == "":
		return "", false
	case status == pullProxyFailed:
		return internalPullFailure(image), true
	case status == http.StatusServiceUnavailable:
		return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryUnavailable,
			appv1alpha1.DeployReasonParam{Name: "host", Value: RegistryHost(image)},
			appv1alpha1.DeployReasonParam{Name: "image", Value: image}), true
	}
	return RegistryRefusal(image, status, cred), true
}

// UnnamedPullFailure is the stall text of a failed pull whose error names no
// cause (UserPullFailure): one sentence, whatever the error says. The
// kubelet's line quotes the node's own requests and digests, so a caller
// writes it to the operator's log and never into a status.
func UnnamedPullFailure(image string) string {
	return fmt.Sprintf("%s: the image %s could not be downloaded or unpacked; check that it can be pulled from its registry",
		appv1alpha1.ImagePullStallWaiting, cmp.Or(image, "of this release"))
}

// internalPullFailure is the stall text of a pull the platform itself failed,
// worded for a node that still retries it; a caller whose step has ended
// restates it (appv1alpha1.TerminalStallText).
func internalPullFailure(image string) string {
	return appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalRetrying,
		appv1alpha1.DeployReasonParam{Name: "image", Value: image})
}

// pullProxyFailed stands, among the HTTP statuses execution.KubeletPullStatus
// returns, for a pull that never left the platform (w27/014): containerd on a
// tenant node asks every outside registry through bex-image-pull-proxy.
const pullProxyFailed = execution.PullProxyFailed

// kubeletPullStatus is the registry answer a kubelet's pull error names, or
// pullProxyFailed; 0 when it names neither. The vocabulary lives in execution
// (execution.KubeletPullStatus) so build Jobs classify a pull refusal by the
// same answers.
func kubeletPullStatus(kubelet string) int { return execution.KubeletPullStatus(kubelet) }

// RegistryHost is the registry an image reference names: its first path
// segment when that looks like a host, else Docker Hub.
func RegistryHost(image string) string {
	if host, _, ok := strings.Cut(image, "/"); ok && (strings.ContainsAny(host, ".:") || host == "localhost") {
		return host
	}
	return "docker.io"
}
