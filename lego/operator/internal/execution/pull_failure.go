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

package execution

import (
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ImagePullGrace is how long a pod may wait on a permanent image-pull refusal
// (404/401/403) before failing (w8/m44, shared with cron runs in w35/m932).
// The kubelet's first ErrImagePull can be a registry blip; by 90s it has
// retried with back-off, and a tag that does not exist will not appear.
// Waiting out the Job deadline instead only delayed the same verdict behind a
// message about a command that never ran.
const ImagePullGrace = 90 * time.Second

// ContainerCreateGrace is how long after its pod was scheduled a pod may keep
// failing to create its container (CreateContainerError) before it ends. The
// kubelet's next try may pass: on a new node the container fails this way
// until the node has its seccomp profile. Counted from scheduling (BoundAt),
// so the wait for that node is free.
const ContainerCreateGrace = 10 * time.Minute

// BoundAt is when pod was bound to its node, zero when its status does not say
// yet.
func BoundAt(pod *corev1.Pod) time.Time {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionTrue {
			return c.LastTransitionTime.Time
		}
	}
	return time.Time{}
}

// PermanentPullStatus reports whether a kubelet pull error message names a
// permanent registry refusal (404 not found, 401/403 access or credential
// denied) rather than a transient rate limit, 5xx, network error or bare
// backoff.
func PermanentPullStatus(kubelet string) bool {
	switch KubeletPullStatus(kubelet) {
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		return true
	}
	return false
}

// PermanentPullFailure is shared by pre-deploy Jobs, rollout pods, cron runs
// and build Jobs. Malformed references cannot recover through retries.
// Missing-image and denied-auth answers wait through ImagePullGrace; network
// errors and plain backoff cannot shorten the deadline. Docker Hub answers a
// missing repository with "pull access denied, repository does not exist …
// insufficient_scope" rather than a 404, so that vocabulary counts too
// (w8/131): a fixed tag or credential arrives with a new deploy. GHCR answers
// every missing, private or wrong-credential pull with "403 Forbidden" at its
// token endpoint, so a 403 (and the "denied:" code) counts the same way
// (w4/392); rate limits and 5xx stay transient.
func PermanentPullFailure(w *corev1.ContainerStateWaiting, created, now time.Time) bool {
	if w == nil {
		return false
	}
	if w.Reason == appv1alpha1.ReasonInvalidImageName {
		return true
	}
	if (w.Reason != "ErrImagePull" && w.Reason != appv1alpha1.ReasonImagePullBackOff) ||
		created.IsZero() || now.Sub(created) < ImagePullGrace {
		return false
	}
	return PermanentPullStatus(w.Message)
}

// PullProxyFailed stands, among the HTTP statuses KubeletPullStatus returns,
// for a pull that never left the platform (w27/014): containerd on a tenant
// node asks every outside registry through bex-image-pull-proxy.
const PullProxyFailed = -1

// kubeletPullAnswers are the registry answers a kubelet's pull error carries
// (containerd's resolver and fetcher wording, the CRI's "registry is
// unavailable", and Docker Hub's and GHCR's own codes), by the HTTP status
// each stands for; 503 stands for every 5xx and network failure, and
// PullProxyFailed for a pull that asked no registry. The first family that
// matches wins, so a throttled pull is never read as a refusal. A refusal is
// also what makes a pull failure permanent (PermanentPullFailure).
var kubeletPullAnswers = []struct {
	status  int
	answers []string
}{
	// net/http's names for a proxy it could not reach, and for the proxy's own
	// 503 to a CONNECT it has no room for: a bare status text after the quoted
	// URL, where a registry's answer keeps its number. First, since the dial's
	// "i/o timeout" would read as the registry's. No image reference holds a
	// space, so an image's name never matches.
	{PullProxyFailed, []string{"proxyconnect tcp", `": service unavailable`}},
	{http.StatusTooManyRequests, []string{"429 too many requests", "toomanyrequests", "rate limit"}},
	{http.StatusNotFound, []string{"code = notfound", "manifest unknown", "manifest_unknown", ": not found", "404 not found"}},
	{http.StatusForbidden, []string{"403 forbidden", "denied:"}},
	// Docker Hub answers a missing repository as it does a private one:
	// "pull access denied, repository does not exist or may require
	// authorization … insufficient_scope" (w8/131), as its metadata read
	// answers 401.
	{http.StatusUnauthorized, []string{"401 unauthorized", "unauthorized", "authentication required", "pull access denied",
		"repository does not exist", "insufficient_scope"}},
	{http.StatusServiceUnavailable, []string{"registry is unavailable", "500 internal server error", "502 bad gateway",
		"503 service unavailable", "504 gateway timeout", "no such host", "i/o timeout", "connection refused",
		"connection reset", "tls handshake timeout", "network is unreachable", "context deadline exceeded", "server misbehaving"}},
}

// KubeletPullStatus is the registry answer a kubelet's pull error names, or
// PullProxyFailed (kubeletPullAnswers); 0 when it names neither.
func KubeletPullStatus(kubelet string) int {
	lower := strings.ToLower(kubelet)
	for _, family := range kubeletPullAnswers {
		if slices.ContainsFunc(family.answers, func(answer string) bool { return strings.Contains(lower, answer) }) {
			return family.status
		}
	}
	return 0
}
