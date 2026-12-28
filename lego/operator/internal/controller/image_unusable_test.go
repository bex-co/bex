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
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// wantImageReadFailure asserts that app ended on its image's read under
// ReasonImagePullFailed, on the conditions bex-api reads, with a reason that
// reads as code, and returns that reason's values.
func wantImageReadFailure(t *testing.T, app appv1alpha1.App, code string) map[string]string {
	t.Helper()
	if app.Status.Phase != appv1alpha1.PhaseFailed {
		t.Fatalf("phase %s, want Failed", app.Status.Phase)
	}
	values := map[string]string{}
	for _, condition := range []string{appv1alpha1.ConditionReady, appv1alpha1.ConditionRollout} {
		c := meta.FindStatusCondition(app.Status.Conditions, condition)
		if c == nil || c.Status != metav1.ConditionFalse || c.Reason != appv1alpha1.ReasonImagePullFailed {
			t.Fatalf("%s = %+v, want False under %s", condition, c, appv1alpha1.ReasonImagePullFailed)
		}
		got, params, ok := appv1alpha1.ParseDeployReason(c.Message)
		if !ok || got != code {
			t.Fatalf("%s message %q reads as %q, want %q", condition, c.Message, got, code)
		}
		for _, p := range params {
			values[p.Name] = p.Value
		}
	}
	return values
}

// w9-routine/178: a first deploy whose image the registry served, but which bex
// cannot run, was read again on every pass and said what was wrong without
// naming the image, and an image pushed later put the failed deploy live. It now
// ends on its first read, for every kind of service, with a reason that names
// the image and what to do.
func TestAnUnusableImageEndsItsFirstDeploy(t *testing.T) {
	const image = "registry.example.com/acme/app:v1"
	served := func(body string) *http.Response {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
	}
	for name, tc := range map[string]struct {
		answer func() *http.Response
		code   string
		values map[string]string
	}{
		"an index without linux/amd64": {
			answer: func() *http.Response {
				return served(`{"schemaVersion":2,"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[{"digest":"sha256:` +
					strings.Repeat("a", 64) + `","platform":{"os":"linux","architecture":"arm64"}}]}`)
			},
			code:   appv1alpha1.DeployReasonImagePlatform,
			values: map[string]string{"image": image, "platform": "linux/amd64"},
		},
		"a manifest that is not one": {
			answer: func() *http.Response { return served(`{"schemaVersion":1,"name":"acme/app"}`) },
			code:   appv1alpha1.DeployReasonImageUnreadable,
			values: map[string]string{"image": image, "cause": "unsupported image manifest schema"},
		},
		"a token realm that is not https": {
			answer: func() *http.Response {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: http.NoBody,
					Header: http.Header{"Www-Authenticate": {`Bearer realm="http://auth.example.com/token"`}}}
			},
			code:   appv1alpha1.DeployReasonImageUnreadable,
			values: map[string]string{"image": image, "cause": "registry Bearer realm on auth.example.com is not https"},
		},
	} {
		for kind := range imageServiceKinds {
			t.Run(name+"/"+kind, func(t *testing.T) {
				app, _, _ := prebuiltImageApp(kind, image, false)
				r, cl, nn := buildSourceReconciler(t, app)
				reads, usable := 0, false
				r.HTTPClient = &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
					reads++
					if usable {
						return imageConfigRegistry(t, `"80/tcp":{}`).Transport.RoundTrip(request)
					}
					return tc.answer(), nil
				})}

				reconcileTwice(t, r, nn)
				usable = true
				reconcileTwice(t, r, nn)

				if reads != 1 {
					t.Errorf("the registry was asked %d times, want once", reads)
				}
				if got := wantImageReadFailure(t, liveApp(t, cl, nn), tc.code); fmt.Sprint(got) != fmt.Sprint(tc.values) {
					t.Errorf("the reason carries %v, want %v", got, tc.values)
				}
			})
		}
	}
}

// secretOutage makes r's reads of the Secret named secret fail while down is
// set, as an API server that does not answer.
func secretOutage(r *AppReconciler, cl client.Client, secret string, down *bool) {
	r.BuildClient = interceptor.NewClient(cl.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*corev1.Secret); ok && *down && key.Name == secret {
				return errors.New("dial tcp 10.96.0.1:443: connect: connection refused")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})
}

// credentialedRegistry serves imageConfigRegistry's image and records what each
// read sent.
func credentialedRegistry(t *testing.T, sent *[]string) *http.Client {
	served := imageConfigRegistry(t, `"80/tcp":{}`).Transport
	return &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
		*sent = append(*sent, request.Header.Get("Authorization"))
		return served.RoundTrip(request)
	})}
}

// wantCredentialWait asserts that the deploy is open on a read the cluster
// stopped: no verdict closes it, and its message blames neither the registry nor
// the user, nor names the Secret.
func wantCredentialWait(t *testing.T, app appv1alpha1.App, res reconcile.Result) {
	t.Helper()
	ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if app.Status.Phase != appv1alpha1.PhaseDeploying || ready == nil || ready.Message != imageInternalWaitMessage {
		t.Fatalf("phase %s, Ready %+v; want the deploy waiting with %q", app.Status.Phase, ready, imageInternalWaitMessage)
	}
	if rolloutFailedFor(&app, releaseGeneration(&app)) {
		t.Fatalf("conditions %+v close the deploy", app.Status.Conditions)
	}
	if res.RequeueAfter <= 0 || res.RequeueAfter > registryCredsPendingRequeue {
		t.Fatalf("requeue %v, want the Secret read again within %v", res.RequeueAfter, registryCredsPendingRequeue)
	}
}

// w9-routine/178: a failed read of the registry credential's Secret says nothing
// about the image. It must not end the deploy as an unusable image does: the
// deploy stays open, the registry is not asked, and it goes on by itself once
// the Secret is read. One that never is ends as the platform's failure.
func TestADeployOutlivesAFailedCredentialRead(t *testing.T) {
	const image = "registry.example.com/acme/private:v1"
	setup := func(t *testing.T, kind string, linked bool) (r *AppReconciler, cl client.Client, nn types.NamespacedName, down *bool, sent *[]string) {
		app, carrier, holder := prebuiltImageApp(kind, image, linked)
		secret := registryLogin(holder)
		holder.Spec.ExternalRegistryPullSecret = secret.Name
		r, cl, nn = buildSourceReconciler(t, app, carrier, secret)
		down, sent = new(true), &[]string{}
		r.HTTPClient = credentialedRegistry(t, sent)
		secretOutage(r, cl, secret.Name, down)
		return r, cl, nn, down, sent
	}
	waiting := func(t *testing.T, r *AppReconciler, cl client.Client, nn types.NamespacedName, sent *[]string) {
		t.Helper()
		for range 2 {
			reconcileOnce(t, r, nn)
		}
		res, err := r.Reconcile(t.Context(), reconcile.Request{NamespacedName: nn})
		if err != nil {
			t.Fatal(err)
		}
		wantCredentialWait(t, liveApp(t, cl, nn), res)
		if len(*sent) != 0 {
			t.Fatalf("the registry was asked with %q before the credential was read", *sent)
		}
	}
	for kind := range imageServiceKinds {
		for name, linked := range map[string]bool{"its own credential": false, "its source's credential": true} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				r, cl, nn, down, sent := setup(t, kind, linked)
				waiting(t, r, cl, nn, sent)
				*down = false
				reconcileTwice(t, r, nn)
				if len(*sent) == 0 || slices.ContainsFunc(*sent, func(auth string) bool { return auth != "Basic Ym90OnMzY3JldA==" }) {
					t.Errorf("the registry was asked with %q, want the credential", *sent)
				}
				if got := workloadPod(t, cl, nn, kind).Containers[0].Image; !strings.HasPrefix(got, "registry.example.com/acme/private@sha256:") {
					t.Errorf("the workload runs %q, want the image the registry served", got)
				}
			})
		}
	}

	t.Run("over a served release", func(t *testing.T) {
		r, cl, nn, down, sent := setup(t, appv1alpha1.TypeBackgroundWorker, false)
		*down = false
		rev, serving := serveReleaseOne(t, r, cl, nn)
		*down, *sent = true, nil
		app := liveApp(t, cl, nn)
		app.Spec.Image = strings.Replace(image, ":v1", ":v2", 1)
		app.Spec.RestartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		app.Generation++
		metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, fmt.Sprint(app.Generation))
		if err := cl.Update(t.Context(), &app); err != nil {
			t.Fatal(err)
		}
		waiting(t, r, cl, nn, sent)
		if got := liveApp(t, cl, nn).Status.ActiveRevision; got != rev && got != "rev-"+rev || deploymentImage(t, cl, nn) != serving {
			t.Fatalf("active %q on %q; want the served release %q on %q", got, deploymentImage(t, cl, nn), rev, serving)
		}
		*down = false
		reconcileTwice(t, r, nn)
		if len(*sent) == 0 {
			t.Error("the registry was not asked once the credential was read")
		}
	})

	t.Run("never read", func(t *testing.T) {
		r, cl, nn, down, sent := setup(t, appv1alpha1.TypeBackgroundWorker, false)
		clock := &fakeClock{now: time.Now()}
		r.registryReads().now = clock.Now
		waiting(t, r, cl, nn, sent)
		clock.Advance(registryWaitBound + time.Second)
		reconcileTwice(t, r, nn)
		if got := wantImageReadFailure(t, liveApp(t, cl, nn), appv1alpha1.DeployReasonImagePullInternalFailed); got["image"] != image {
			t.Errorf("the reason carries %v, want the image %s", got, image)
		}
		*down = false
		reconcileTwice(t, r, nn)
		if len(*sent) != 0 {
			t.Errorf("the failed deploy asked the registry with %q", *sent)
		}
	})
}
