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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/predeploy"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestImageRefusedBeforeDispatchKeepsThePriorReleaseServing is w4/533: a
// deploy of a missing tag over a serving image service failed before any pod
// was dispatched, yet the service read Failed and bex-api recorded a phantom
// server_failed. Over a served release the phase and Ready keep describing the
// release that serves, and the Rollout verdict carries the failure to the
// deploy row; with nothing served it stays an ordinary failure.
func TestImageRefusedBeforeDispatchKeepsThePriorReleaseServing(t *testing.T) {
	ctx := context.Background()
	refused := errors.New("image metadata request returned status 404")
	setup := func(t *testing.T, served bool) (*AppReconciler, *appv1alpha1.App) {
		t.Helper()
		one := int32(1)
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Generation: 2,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}},
			Spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "docker.io/traefik/whoami:qa-no-such-tag", Replicas: 1},
			Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 2},
		}
		if served {
			app.Status.ActiveRevision = "rev-1"
		}
		dep := &appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"}, Spec: appsv1.DeploymentSpec{Replicas: &one}}
		scheme := wakeScheme()
		cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app, dep).Build()
		return wakeReconciler(cl, scheme), app
	}

	t.Run("over a served release", func(t *testing.T) {
		r, app := setup(t, true)
		if _, err := r.failBeforeDispatch(ctx, app, "ImageMetadataUnavailable", refused); !errors.Is(err, refused) {
			t.Fatalf("err = %v, want the refusal for a retry", err)
		}
		got := &appv1alpha1.App{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), got); err != nil {
			t.Fatal(err)
		}
		ready := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionReady)
		rollout := meta.FindStatusCondition(got.Status.Conditions, appv1alpha1.ConditionRollout)
		if got.Status.Phase != appv1alpha1.PhaseRunning || ready == nil || ready.Status != metav1.ConditionTrue ||
			ready.Reason != reasonPriorReleaseServing {
			t.Fatalf("phase %q ready %+v, want Running and the prior release serving", got.Status.Phase, ready)
		}
		if rollout == nil || rollout.Status != metav1.ConditionFalse || rollout.ObservedGeneration != 2 || rollout.Message != refused.Error() {
			t.Fatalf("rollout verdict = %+v, want the refusal for release 2", rollout)
		}
	})

	t.Run("with nothing served", func(t *testing.T) {
		r, app := setup(t, false)
		if _, err := r.failBeforeDispatch(ctx, app, "ImageMetadataUnavailable", refused); err != nil {
			t.Fatalf("err = %v, want none: the verdict is final (w9-routine/178)", err)
		}
		got := &appv1alpha1.App{}
		if err := r.Get(ctx, client.ObjectKeyFromObject(app), got); err != nil {
			t.Fatal(err)
		}
		if got.Status.Phase != appv1alpha1.PhaseFailed || !rolloutFailedFor(got, 2) {
			t.Fatalf("phase %q, conditions %+v; want Failed with release 2's verdict", got.Status.Phase, got.Status.Conditions)
		}
	})
}

// w4/534: a missing tag failed with the registry client's "image metadata
// request returned status 404", naming neither the image nor the fix.
func TestImageRefusalNamesTheImageAndTheFix(t *testing.T) {
	const image = "docker.io/traefik/whoami:qa-no-such-tag"
	for _, tc := range []struct {
		name   string
		err    error
		want   []string
		absent string
	}{
		{"missing tag", &registry.RefusedError{Status: 404}, []string{image, "was not found", "repository or tag does not exist"}, "returned status"},
		{"refused access", &registry.RefusedError{Status: 401}, []string{image, "refused access", "registry credential for docker.io"}, "returned status"},
		{"forbidden on another host", &registry.RefusedError{Status: 403}, []string{"registry credential for ghcr.io"}, ""},
		{"other refusal", &registry.RefusedError{Status: 400}, []string{image, "HTTP 400"}, ""},
		{"refused registry port", netutil.ErrDisallowedPort, []string{image, "egress proxy does not allow", "TCP 443"}, "HTTP 0"},
	} {
		ref := image
		if tc.name == "forbidden on another host" {
			ref = "ghcr.io/acme/private:1"
		}
		got := imageRefusalError(ref, fmt.Errorf("wrapped: %w", tc.err), predeploy.PullCredential{}).Error()
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q, want it to contain %q", tc.name, got, want)
			}
		}
		if tc.absent != "" && strings.Contains(got, tc.absent) {
			t.Errorf("%s: %q still carries %q", tc.name, got, tc.absent)
		}
	}
	other := errors.New("image port discovery cannot parse image")
	if got := imageRefusalError(image, other, predeploy.PullCredential{}); got != other {
		t.Errorf("a non-refusal = %v, want it unchanged", got)
	}
	// w4/m301 (done/476): with the service's selected credential, Docker
	// Hub's 401 and GHCR's 403 both name the registry and the credential.
	for _, c := range []struct {
		ref    string
		status int
		host   string
	}{{image, 401, "docker.io"}, {"ghcr.io/traefik/whoami:latest", 403, "ghcr.io"}} {
		got := imageRefusalError(c.ref, &registry.RefusedError{Status: c.status}, predeploy.PullCredential{Held: true}).Error()
		for _, want := range []string{c.host + " refused this service's registry credential", c.ref, fmt.Sprintf("HTTP %d", c.status), "remove the credential"} {
			if !strings.Contains(got, want) {
				t.Errorf("credentialed %d: %q, want %q", c.status, got, want)
			}
		}
	}
}

// w4/734: the refusal names the image's compressed size in GB rounded up to
// the hundredth, so a size just over the limit never reads as the limit, and
// bex-api parses it back as image_too_large with both values.
func TestImageTooLargeNamesItsSizeRoundedUp(t *testing.T) {
	for size, want := range map[int64]string{
		10_000_000_001: "10.01",
		10_010_000_000: "10.01",
		10_010_000_001: "10.02",
		12_345_678_901: "12.35",
		99_999_999_999: "100.00",
	} {
		msg := newImageTooLargeError("ghcr.io/acme/web:v1", size).Error()
		code, params, ok := appv1alpha1.ParseDeployReason(msg)
		wantParams := []appv1alpha1.DeployReasonParam{{Name: "image", Value: "ghcr.io/acme/web:v1"}, {Name: "size", Value: want}}
		if !ok || code != appv1alpha1.DeployReasonImageTooLarge || !reflect.DeepEqual(params, wantParams) {
			t.Errorf("%d bytes: %q parses as %s %v (ok=%v), want size %s", size, msg, code, params, ok, want)
		}
	}
}

// w2/072: Render reports a missing image or tag, and a refused credential, as
// an Image Pull Failed service event and email. The registry's refusal of the
// image metadata read is that case caught before any pod is dispatched, so it
// fails the deploy under ReasonImagePullFailed, which bex-api records as
// image_pull_failed, as it does an image bex cannot run (w9-routine/178); any
// other metadata failure keeps ImageMetadataUnavailable.
func TestImageRefusalFailsUnderImagePullFailed(t *testing.T) {
	// The registry's real answer for a tag that does not exist.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[{"code":"MANIFEST_UNKNOWN","message":"manifest unknown"}]}`))
	}))
	defer srv.Close()
	_, missing := registry.ReadImageConfig(context.Background(), srv.Client(), strings.TrimPrefix(srv.URL, "http://"), "library/busybox", "no-such-tag", "")
	if missing == nil {
		t.Fatal("a 404 manifest read succeeded")
	}

	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"missing tag (MANIFEST_UNKNOWN)", missing, appv1alpha1.ReasonImagePullFailed},
		{"refused credential", fmt.Errorf("wrapped: %w", &registry.RefusedError{Status: http.StatusUnauthorized}), appv1alpha1.ReasonImagePullFailed},
		{"forbidden", &registry.RefusedError{Status: http.StatusForbidden}, appv1alpha1.ReasonImagePullFailed},
		{"other refusal", &registry.RefusedError{Status: http.StatusBadRequest}, appv1alpha1.ReasonImagePullFailed},
		{"refused registry port (no registry status)", &registry.RefusedError{}, appv1alpha1.ReasonImagePullFailed},
		{"image over 10 GB (w4/734)", newImageTooLargeError("docker.io/acme/big:v1", 10_000_000_001), appv1alpha1.ReasonImagePullFailed},
		{"unusable image (w9-routine/178)", fmt.Errorf("wrapped: %w", &registry.UnusableImageError{Platform: "linux/amd64"}), appv1alpha1.ReasonImagePullFailed},
		{"unparseable image", errors.New("image port discovery cannot parse image"), "ImageMetadataUnavailable"},
	} {
		if got := imageMetadataFailureReason(tc.err); got != tc.want {
			t.Errorf("%s: reason = %q, want %q", tc.name, got, tc.want)
		}
	}

	// The reason reaches the condition bex-api reads: Rollout over a served
	// release, Ready with nothing served.
	for _, served := range []bool{true, false} {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Generation: 2,
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}},
			Spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "docker.io/library/busybox:no-such-tag", Replicas: 1},
			Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 2},
		}
		condition := appv1alpha1.ConditionReady
		if served {
			app.Status.ActiveRevision = "rev-1"
			condition = appv1alpha1.ConditionRollout
		}
		scheme := wakeScheme()
		cl := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(app).WithObjects(app).Build()
		r := wakeReconciler(cl, scheme)
		_, _ = r.failBeforeDispatch(context.Background(), app, imageMetadataFailureReason(missing), imageRefusalError(app.Spec.Image, missing, predeploy.PullCredential{}))
		got := &appv1alpha1.App{}
		if err := r.Get(context.Background(), client.ObjectKeyFromObject(app), got); err != nil {
			t.Fatal(err)
		}
		c := meta.FindStatusCondition(got.Status.Conditions, condition)
		if c == nil || c.Status != metav1.ConditionFalse || c.Reason != appv1alpha1.ReasonImagePullFailed ||
			!strings.Contains(c.Message, "was not found in its registry") {
			t.Errorf("served=%v: %s = %+v, want False/%s naming the missing image", served, condition, c, appv1alpha1.ReasonImagePullFailed)
		}
	}
}

// w4/754: checksExternalImage, reusableVerifiedImage, servesSavedImage and
// releaseImageSource cover prebuilt workers, cron jobs and configured-port
// services without touching platform builds or offline test reconcilers.
func TestVerifiedExternalImageHelpers(t *testing.T) {
	r := &AppReconciler{Registry: "zot.bex-registry.svc:5000", HTTPClient: &http.Client{}}
	const (
		tag    = "docker.io/acme/worker:v1"
		digest = "docker.io/acme/worker@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		built  = "zot.bex-registry.svc:5000/tea-a/worker:gen-1"
	)

	for _, tc := range []struct {
		name  string
		rec   *AppReconciler
		app   *appv1alpha1.App
		image string
		want  bool
	}{
		{"nil HTTPClient skips check", &AppReconciler{Registry: r.Registry}, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: tag}}, tag, false},
		{"worker with external image", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: tag}}, tag, true},
		{"cron with external image", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: tag}}, tag, true},
		{"configured-port web with external image", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: tag, Port: 8080}}, tag, true},
		{"static site skipped", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Image: tag}}, tag, false},
		{"platform build image skipped", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: tag}}, built, false},
		{"repo-only app skipped", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Repo: "https://github.com/acme/repo"}}, tag, false},
		{"linked external build source", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, BuildSource: &appv1alpha1.BuildSourceLink{Name: "src", Image: tag}}}, tag, true},
		{"linked platform build source skipped", r, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, BuildSource: &appv1alpha1.BuildSourceLink{Name: "src", Image: built}}}, built, false},
	} {
		if got := tc.rec.checksExternalImage(tc.app, tc.image); got != tc.want {
			t.Errorf("%s: checksExternalImage = %v, want %v", tc.name, got, tc.want)
		}
	}

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Generation: 2},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Image: tag},
		Status: appv1alpha1.AppStatus{
			ReleaseGeneration: 2,
			VerifiedImage:     &appv1alpha1.VerifiedImageStatus{Image: digest, Source: tag, Revision: "rev-2"},
		},
	}
	if reusableVerifiedImage(app, nil, tag) {
		t.Error("nil cache should not be reusable")
	}
	if !reusableVerifiedImage(app, app.Status.VerifiedImage, tag) {
		t.Error("same tag on same revision should reuse cache")
	}
	if !reusableVerifiedImage(app, app.Status.VerifiedImage, digest) {
		t.Error("same verified digest should reuse cache")
	}
	nextRev := app.DeepCopy()
	nextRev.Status.ReleaseGeneration = 3
	if reusableVerifiedImage(nextRev, nextRev.Status.VerifiedImage, tag) {
		t.Error("same tag on a new release must re-read the manifest")
	}
	if !reusableVerifiedImage(nextRev, nextRev.Status.VerifiedImage, digest) {
		t.Error("immutable verified digest on a new release can reuse cache")
	}

	if !servesSavedImage(app, digest, "") {
		t.Error("verified digest of saved tag should satisfy servesSavedImage")
	}
	override := app.DeepCopy()
	override.Status.VerifiedImage.Source = "docker.io/acme/worker:canary"
	if servesSavedImage(override, digest, "") {
		t.Error("verified digest of an override tag must not satisfy servesSavedImage")
	}
	if !servesSavedImage(override, digest, tag) {
		t.Error("recordedSource matching spec.image should satisfy servesSavedImage on rollback")
	}
	if got := r.releaseImageSource(context.Background(), app, corev1.PodTemplateSpec{
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: digest}}},
	}); got != tag {
		t.Errorf("releaseImageSource = %q, want %q", got, tag)
	}
}
