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
	"context"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// When bex's image metadata read passed but the node's kubelet then fails the
// pull, the rollout's stall text and its settled failure name the Render cause
// the kubelet's message carries, worded from the same templates as a refused
// read, and keep the ImagePullBackOff reason bex-api closes the deploy with as
// image_pull_failed (w4/m669). A pod with a pull secret pulls with the
// service's credential; a message that names no cause is one fixed sentence.
func TestAKubeletPullFailureNamesRendersCause(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	const (
		image    = "docker.io/acme/private:v1"
		revision = "rev-3"
		notFound = `Back-off pulling image "docker.io/acme/private:v1": ErrImagePull: rpc error: code = NotFound desc = failed to pull and unpack image "docker.io/acme/private:v1": failed to resolve reference "docker.io/acme/private:v1": docker.io/acme/private:v1: not found`
		refused  = `rpc error: code = Unknown desc = failed to pull and unpack image "docker.io/acme/private:v1": failed to resolve reference "docker.io/acme/private:v1": failed to authorize: failed to fetch oauth token: unexpected status from POST request to https://auth.docker.io/token: 401 Unauthorized`
		bare     = `Back-off pulling image "docker.io/acme/private:v1"`
		digest   = `failed to pull and unpack image "docker.io/acme/private:v1": failed commit on ref "layer-sha256:11": unexpected commit digest sha256:aaaa, expected sha256:1111: failed precondition`
		status   = `failed to pull and unpack image "docker.io/acme/private:v1": failed to copy: httpReadSeeker: failed open: unexpected status from GET request to https://cdn.example/x: 400 Bad Request`
		token    = `failed to authorize: failed to fetch anonymous token: invalid character '#' looking for beginning of value`
		proxy    = `failed to pull and unpack image "docker.io/acme/private:v1": failed to resolve reference "docker.io/acme/private:v1": failed to do request: Head "https://registry-1.docker.io/v2/acme/private/manifests/v1": proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout`
		timeout  = `failed to pull and unpack image "docker.io/acme/private:v1": failed to resolve reference "docker.io/acme/private:v1": failed to do request: Head "https://registry-1.docker.io/v2/acme/private/manifests/v1": dial tcp 98.85.153.80:443: i/o timeout`
	)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: revision}}},
		},
	}
	param := func(name, value string) appv1alpha1.DeployReasonParam {
		return appv1alpha1.DeployReasonParam{Name: name, Value: value}
	}
	for _, tc := range []struct {
		name      string
		reason    string
		kubelet   string
		secret    bool
		want      string
		permanent bool
	}{
		{"a missing tag", imagePullBackOff, notFound, false,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound, param("image", image)), true},
		{"a refused credential", "ErrImagePull", refused, true,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageCredential, param("host", "docker.io"), param("image", image), param("status", "401")), true},
		{"a refusal without a credential", "ErrImagePull", refused, false,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageAccess, param("image", image), param("host", "docker.io")), true},
		{"a throttled pull", "ErrImagePull", "unexpected status from HEAD request: 429 Too Many Requests", false,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryRateLimited, param("host", "docker.io"), param("image", image)), false},
		{"a registry down", "ErrImagePull", "unexpected status from HEAD request: 502 Bad Gateway", false,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryUnavailable, param("host", "docker.io"), param("image", image)), false},
		{"a registry that times out", "ErrImagePull", timeout, false,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageRegistryUnavailable, param("host", "docker.io"), param("image", image)), false},
		{"the platform's own proxy unreachable", "ErrImagePull", proxy, false,
			appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalRetrying, param("image", image)), false},
		{"no cause named", imagePullBackOff, bare, false, predeploy.UnnamedPullFailure(image), false},
		{"a layer that is not what its digest says", "ErrImagePull", digest, false, predeploy.UnnamedPullFailure(image), false},
		{"an answer with no cause of its own", "ErrImagePull", status, false, predeploy.UnnamedPullFailure(image), false},
		{"a token answer that is not JSON", "ErrImagePull", token, true, predeploy.UnnamedPullFailure(image), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pod := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{
					Name: "web-1", Namespace: "default", Labels: map[string]string{"app": "web", labelRevision: revision},
					CreationTimestamp: metav1.NewTime(time.Now().Add(-5 * time.Minute)),
				},
				Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
					Name: appContainerName, Image: image,
					State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: tc.reason, Message: tc.kubelet}},
				}}},
			}
			if tc.secret {
				pod.Spec.ImagePullSecrets = []corev1.LocalObjectReference{{Name: "web-registry-rgc-0123456789abcdefghij"}}
			}
			r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).WithObjects(pod).Build()}

			reason, msg := r.stuckPodMessage(context.Background(), &appv1alpha1.App{}, dep, 0)
			if reason != imagePullBackOff || msg != tc.want {
				t.Errorf("stall = (%q, %q), want (%q, %q)", reason, msg, imagePullBackOff, tc.want)
			}
			reason, msg = r.permanentRolloutPullFailure(context.Background(), dep, time.Now())
			switch {
			case tc.permanent && (reason != imagePullBackOff || msg != appv1alpha1.TerminalStallText(tc.want)):
				t.Errorf("settled = (%q, %q), want (%q, %q)", reason, msg, imagePullBackOff, appv1alpha1.TerminalStallText(tc.want))
			case !tc.permanent && msg != "":
				t.Errorf("a pull that may recover settled the rollout: %q", msg)
			}
		})
	}
}

// The kubelet's line for an error that names no cause is in the operator's log
// with the App's name, once per image and interval, however many pods and
// passes over the stalled rollout word it.
func TestAPullErrorWithoutACauseIsLogged(t *testing.T) {
	const kubelet = "unexpected commit digest sha256:aaaa, expected sha256:1111"
	var logged capturedLog
	ctx := logged.into(context.Background())
	r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).Build()}
	message := func(pod, image string) {
		p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: pod, Namespace: "tea-ws", Labels: map[string]string{labelApp: "web"}}}
		cs := corev1.ContainerStatus{Name: appContainerName, Image: image,
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: kubelet}}}
		if got, want := r.pullFailureMessage(ctx, p, cs), predeploy.UnnamedPullFailure(image); got != want {
			t.Errorf("message = %q, want %q", got, want)
		}
	}
	message("web-1", "docker.io/acme/web:v1")
	message("web-2", "docker.io/acme/web:v1")
	message("web-1", "docker.io/acme/web:v1")
	message("web-3", "docker.io/acme/web:v2")
	if len(logged.lines) != 2 {
		t.Fatalf("logged %d lines, want one per image: %q", len(logged.lines), logged.lines)
	}
	for _, line := range logged.lines {
		if !strings.Contains(line, kubelet) || !strings.Contains(line, `"app"="web"`) {
			t.Errorf("line = %s, want the kubelet's text and the App's name", line)
		}
	}
	r.pullErrorLogged.Store("tea-ws/web", pullErrorLog{image: "docker.io/acme/web:v2", at: time.Now().Add(-pullErrorLogInterval)})
	if message("web-3", "docker.io/acme/web:v2"); len(logged.lines) != 3 {
		t.Errorf("logged %d lines, want the error again after the interval", len(logged.lines))
	}
}

// A one-off job whose image can never be pulled names the cause a deploy of
// the same image does, a build's in product terms, and never the kubelet's
// line for an error it has no words for.
func TestAppJobPullFailureNamesTheDeploysCause(t *testing.T) {
	const (
		image = "docker.io/acme/job:v1"
		build = "zot.bex-registry.svc:5000/tea-ws/web:gen-8"
		head  = "The job's image could not be pulled: "
	)
	r := &AppReconciler{Client: fake.NewClientBuilder().WithScheme(wakeScheme()).Build(), Registry: "zot.bex-registry.svc:5000"}
	for _, tc := range []struct{ name, image, reason, kubelet, want string }{
		{"a missing tag", image, "ErrImagePull", "404 Not Found",
			head + appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound, appv1alpha1.DeployReasonParam{Name: "image", Value: image})},
		{"a refusal", image, "ErrImagePull", "unexpected status from GET request to https://cdn.example/x: 403 Forbidden",
			head + appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageAccess,
				appv1alpha1.DeployReasonParam{Name: "image", Value: image}, appv1alpha1.DeployReasonParam{Name: "host", Value: "docker.io"})},
		{"no cause named", image, "ErrImagePull", "unexpected commit digest sha256:aaaa, expected sha256:1111",
			head + "the image " + image + " could not be downloaded or unpacked; check that it can be pulled from its registry"},
		{"an invalid reference", "Bad/Image:TAG", reasonInvalidImageName, "invalid reference format", head + "invalid reference format"},
		{"a build that is gone", build, "ErrImagePull", build + ": not found",
			head + "the build this release runs on (tea-ws/web:gen-8) is no longer stored, so its image cannot be pulled. " +
				"Only a service's recent builds are kept. Deploy the commit again to build it."},
		{"a build's refused pull", build, "ErrImagePull", "401 Unauthorized",
			head + appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalFailed, appv1alpha1.DeployReasonParam{Name: "image", Value: "tea-ws/web:gen-8"})},
	} {
		cs := corev1.ContainerStatus{Name: appContainerName, Image: tc.image,
			State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: tc.reason, Message: tc.kubelet}}}
		if got := r.appJobPullFailure(context.Background(), &corev1.Pod{}, cs); got != tc.want {
			t.Errorf("%s: message = %q, want %q", tc.name, got, tc.want)
		}
	}
}
