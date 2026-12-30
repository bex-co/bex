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
	"slices"
	"strings"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// platform_pull_failure_test.go is w8/m156 t004. A release whose build
// retention removed failed with the kubelet's line verbatim:
//
//	image pull is failing: zot.bex-registry.svc:5000/…: Back-off pulling image …
//	failed to resolve image: … not found
//
// It printed a cluster-internal host and never said that the build is gone
// and has to be made again.
func TestPlatformPullFailureReadsInProductTerms(t *testing.T) {
	r := &AppReconciler{Registry: "zot.bex-registry.svc:5000"}
	build := "zot.bex-registry.svc:5000/ws-1/web:gen-8@sha256:" + strings.Repeat("a", 64)

	missing := `Back-off pulling image "` + build + `": ErrImagePull: failed to pull and unpack image "` + build +
		`": failed to resolve image: ` + build + `: not found`
	msg, own := r.platformPullFailure(build, missing)
	if !own {
		t.Fatal("a build in the platform registry was not recognised")
	}
	for _, want := range []string{appv1alpha1.ImagePullStallWaiting, "ws-1/web:gen-8", "no longer stored", "Deploy the commit again"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q does not say %q", msg, want)
		}
	}
	for _, leak := range []string{"zot.bex-registry.svc", "sha256:", "failed to resolve", "Back-off"} {
		if strings.Contains(msg, leak) {
			t.Errorf("message %q still prints %q", msg, leak)
		}
	}
	// The rollout's sentences are pinned: the pre-deploy plane shares their
	// cause, never their ending.
	if want := "image pull is failing: the build this release runs on (ws-1/web:gen-8) is no longer stored, so its image cannot be pulled." +
		" Only a service's recent builds are kept. Deploy the commit again to build it."; msg != want {
		t.Errorf("missing build message = %q, want %q", msg, want)
	}
	// The terminal form swaps the same prefix every stall message uses.
	if got := appv1alpha1.TerminalStallText(msg); !strings.HasPrefix(got, appv1alpha1.ImagePullStallFailed+": the build") {
		t.Errorf("terminal message = %q", got)
	}

	// Any other failure of a build is the platform's to fix, and says so
	// without the registry's host or the runtime's error. Once the deploy has
	// failed nothing retries the pull: it asks for a new deploy (w27/014).
	const head = "The image ws-1/web:gen-8 could not be pulled because of an internal system error, not a problem with your code or settings. "
	for _, kubelet := range []string{"dial tcp 10.0.0.1:5000: i/o timeout", "proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout"} {
		msg, own = r.platformPullFailure(build, `Back-off pulling image "`+build+`": `+kubelet)
		if want := head + "The pull is retried"; !own || msg != want {
			t.Errorf("%s: in-flight message = %q (own %v), want %q", kubelet, msg, own, want)
		}
		if got, want := appv1alpha1.TerminalStallText(msg), head+"Deploy again to retry"; got != want {
			t.Errorf("%s: failed message = %q, want %q", kubelet, got, want)
		}
	}

	// An image the user names keeps naming itself and the registry's answer.
	if _, own := r.platformPullFailure("docker.io/acme/private:v1", "pull access denied"); own {
		t.Error("an external image was treated as a platform build")
	}
}

// A build's pull that can never succeed settles the rollout at once, as an
// outcome: the failed deploy neither says that the image pull is failing nor
// that the pull is retried (w27/014). Two pods stuck for different reasons
// always read as the first by name, whatever order the cache lists them in.
func TestABuildsPermanentPullFailureSettlesAsTheOutcome(t *testing.T) {
	const (
		host     = "zot.bex-registry.svc:5000"
		revision = "rev-3"
	)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "ws-1"},
		Spec: appsv1.DeploymentSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
			Template: corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{labelRevision: revision}}},
		},
	}
	stuck := func(name, kubelet string) corev1.Pod {
		return corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: "ws-1", Labels: map[string]string{"app": "web", labelRevision: revision},
				CreationTimestamp: metav1.NewTime(time.Now().Add(-5 * time.Minute)),
			},
			Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{{
				Name: appContainerName, Image: host + "/ws-1/web:gen-8",
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: kubelet}},
			}}},
		}
	}
	listing := func(pods ...corev1.Pod) *AppReconciler {
		return &AppReconciler{Registry: host, Client: interceptor.NewClient(fake.NewClientBuilder().Build(), interceptor.Funcs{
			List: func(_ context.Context, _ client.WithWatch, list client.ObjectList, _ ...client.ListOption) error {
				list.(*corev1.PodList).Items = slices.Clone(pods)
				return nil
			},
		})}
	}
	refused, gone := stuck("web-a", "401 Unauthorized"), stuck("web-b", host+"/ws-1/web:gen-8: not found")
	for want, pod := range map[string]corev1.Pod{
		appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImagePullInternalFailed, appv1alpha1.DeployReasonParam{Name: "image", Value: "ws-1/web:gen-8"}): refused,
		"image pull failed: the build this release runs on (ws-1/web:gen-8) is no longer stored, so its image cannot be pulled." +
			" Only a service's recent builds are kept. Deploy the commit again to build it.": gone,
	} {
		if reason, msg := listing(pod).permanentRolloutPullFailure(t.Context(), dep, time.Now()); reason != imagePullBackOff || msg != want {
			t.Errorf("settled = (%q, %q), want (%q, %q)", reason, msg, imagePullBackOff, want)
		}
	}
	_, one := listing(refused, gone).stuckPodMessage(t.Context(), &appv1alpha1.App{}, dep, 0)
	_, other := listing(gone, refused).stuckPodMessage(t.Context(), &appv1alpha1.App{}, dep, 0)
	if one != other || !strings.Contains(one, "internal system error") {
		t.Errorf("stall text depends on the listing order: %q, then %q", one, other)
	}
}
