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
	"net/http"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// imageServiceKinds are the services that run a prebuilt image, with the port
// mode each is created in.
var imageServiceKinds = map[string]string{
	appv1alpha1.TypeWebService:       appv1alpha1.PortModeWebImageV1,
	appv1alpha1.TypePrivateService:   appv1alpha1.PortModeImageV1,
	appv1alpha1.TypeBackgroundWorker: "",
	appv1alpha1.TypeCronJob:          "",
}

// prebuiltImageApp is a service of kind that runs image, its own or, linked,
// that of the build source carrier. holder is the one whose registry credential
// reads it.
func prebuiltImageApp(kind, image string, linked bool) (app, carrier, holder *appv1alpha1.App) {
	app, carrier = workerLinkedTo(image), carrierApp(image)
	app.Spec.Type, app.Spec.PortMode = kind, imageServiceKinds[kind]
	if kind == appv1alpha1.TypeCronJob {
		app.Spec.Schedule = "0 0 1 1 *"
	}
	if linked {
		return app, carrier, carrier
	}
	app.Spec.Image, app.Spec.BuildSource = image, nil
	return app, carrier, app
}

// registryLogin is holder's pull Secret for registry.example.com, sent as
// "Basic Ym90OnMzY3JldA==" (bot:s3cret).
func registryLogin(holder *appv1alpha1.App) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ExternalRegistryPullSecretName(holder.Name, "rgc-aaaaaaaaaaaaaaaaaaaa"), Namespace: holder.Namespace},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"registry.example.com":{"username":"bot","password":"s3cret"}}}`)},
	}
}

// w9-routine/171: a registry behind a plain password answers an anonymous read
// with a Basic challenge. The deploy failed with the registry client's own
// "returned status 401 without a Bearer challenge", under a reason bex-api
// records no image_pull_failed for, and read the image again without end. It
// now ends as Docker Hub's and GHCR's refusals do, for every kind of service,
// and says where the credential belongs: on the service, or on the build source
// whose image it runs.
func TestAPrivateImageOnAPasswordRegistryNamesWhereTheCredentialBelongs(t *testing.T) {
	const image = "registry.example.com/acme/private:v1"
	for name, tc := range map[string]struct {
		linked, credential bool
		code               string
	}{
		"its own image, no credential":        {false, false, appv1alpha1.DeployReasonImageAccess},
		"its own image, a refused credential": {false, true, appv1alpha1.DeployReasonImageCredential},
		"its source's image, no credential":   {true, false, appv1alpha1.DeployReasonImageSourceAccess},
		"its source's image, a refused one":   {true, true, appv1alpha1.DeployReasonImageSourceCredential},
	} {
		for kind := range imageServiceKinds {
			t.Run(name+"/"+kind, func(t *testing.T) {
				app, carrier, holder := prebuiltImageApp(kind, image, tc.linked)
				secret := registryLogin(holder)
				if tc.credential {
					holder.Spec.ExternalRegistryPullSecret = secret.Name
				}
				r, cl, nn := buildSourceReconciler(t, app, carrier, secret)
				var sent []string
				r.Registry, r.HTTPClient = "registry.test", &http.Client{Transport: imageNetworkTransport(func(request *http.Request) (*http.Response, error) {
					if request.URL.Host != "registry.example.com" {
						t.Errorf("a request reached %s", request.URL.Host)
					}
					sent = append(sent, request.Header.Get("Authorization"))
					return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{"Www-Authenticate": {`Basic realm="Registry"`}}, Body: http.NoBody}, nil
				})}

				reconcileTwice(t, r, nn)
				reconcileTwice(t, r, nn)

				want := ""
				if tc.credential {
					want = "Basic Ym90OnMzY3JldA==" // bot:s3cret
				}
				if !slices.Equal(sent, []string{want}) {
					t.Fatalf("the registry was read with %q, want once with %q", sent, want)
				}
				live := liveApp(t, cl, nn)
				ready := meta.FindStatusCondition(live.Status.Conditions, appv1alpha1.ConditionReady)
				if live.Status.Phase != appv1alpha1.PhaseFailed || ready == nil || ready.Reason != appv1alpha1.ReasonImagePullFailed {
					t.Fatalf("phase %s, Ready %+v; want Failed under %s", live.Status.Phase, ready, appv1alpha1.ReasonImagePullFailed)
				}
				code, _, ok := appv1alpha1.ParseDeployReason(ready.Message)
				if !ok || code != tc.code || !strings.Contains(ready.Message, image) || !strings.Contains(ready.Message, "registry.example.com") {
					t.Fatalf("message %q reads as %q, want %q with the image and its registry", ready.Message, code, tc.code)
				}
			})
		}
	}
}

// A node's pull of a build source's image names the source too, whether the
// source's credential was refused or it holds none.
func TestANodesPullOfASourcesImageNamesTheSource(t *testing.T) {
	const image = "registry.example.com/acme/private:v1"
	app := workerLinkedTo(image)
	r, _, _ := buildSourceReconciler(t, app, carrierApp(image))
	r.Registry = "registry.test"
	for secret, want := range map[string]string{
		"": appv1alpha1.DeployReasonImageSourceAccess,
		appv1alpha1.LegacyExternalRegistryPullSecretName("src"): appv1alpha1.DeployReasonImageSourceCredential,
	} {
		pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "worker-1", Namespace: app.Namespace, Labels: map[string]string{labelApp: app.Name}}}
		if secret != "" {
			pod.Spec.ImagePullSecrets = []corev1.LocalObjectReference{{Name: secret}}
		}
		msg := r.pullFailureMessage(t.Context(), pod, corev1.ContainerStatus{Image: image, State: corev1.ContainerState{
			Waiting: &corev1.ContainerStateWaiting{Reason: "ErrImagePull", Message: "unexpected status from HEAD request: 401 Unauthorized"},
		}})
		if code, _, ok := appv1alpha1.ParseDeployReason(msg); !ok || code != want {
			t.Errorf("with the pull secret %q: %q reads as %q, want %q", secret, msg, code, want)
		}
	}
}
