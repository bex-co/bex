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
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type countingRoundTripper struct {
	next  http.RoundTripper
	calls atomic.Int32
}

func (c *countingRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	return c.next.RoundTrip(r)
}

func TestExternalRegistryClientSeparatesExternalReadsFromZot(t *testing.T) {
	baseClient := imageConfigRegistry(t, `"8080/tcp":{}`)
	directCounter := &countingRoundTripper{next: baseClient.Transport}
	externalCounter := &countingRoundTripper{next: baseClient.Transport}

	r := &AppReconciler{
		Registry:                   "zot.bex-registry.svc:5000",
		HTTPClient:                 &http.Client{Transport: directCounter},
		ExternalRegistryHTTPClient: &http.Client{Transport: externalCounter},
		ImageCheckInterval:         time.Hour,
	}

	// 1. External image metadata read must use ExternalRegistryHTTPClient only.
	reader := tarpitApp("tea-test", "app-read", "registry.example.test/acme/app:v1")
	if _, err := r.readExternalImageConfig(context.Background(), reader, reader.Spec.Image, "registry.example.test", "acme/app", "v1", ""); err != nil {
		t.Fatalf("readExternalImageConfig: %v", err)
	}
	if externalCounter.calls.Load() == 0 {
		t.Fatal("readExternalImageConfig did not use ExternalRegistryHTTPClient")
	}
	if directCounter.calls.Load() != 0 {
		t.Fatalf("readExternalImageConfig leaked %d calls onto direct HTTPClient", directCounter.calls.Load())
	}

	// 2. External image availability check (app-image-check) must also use ExternalRegistryHTTPClient.
	extBefore := externalCounter.calls.Load()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "app-ext", Namespace: "tea-test", UID: "uid-ext"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "registry.example.test/acme/app:v1"},
		Status:     appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, Image: "registry.example.test/acme/app:v1"},
	}
	r.checkServedImage(context.Background(), app, app, app.Status.Image, &app.Status, time.Now())
	if externalCounter.calls.Load() <= extBefore {
		t.Fatal("checkServedImage did not use ExternalRegistryHTTPClient")
	}
	if directCounter.calls.Load() != 0 {
		t.Fatalf("checkServedImage leaked %d calls onto direct HTTPClient", directCounter.calls.Load())
	}

	// 3. Internal Zot image reads must stay direct on HTTPClient and NEVER hit ExternalRegistryHTTPClient.
	extBeforeZot := externalCounter.calls.Load()
	zotApp := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "app-zot", Namespace: "tea-test"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, PortMode: appv1alpha1.PortModeImageV1},
	}
	zotImage := "zot.bex-registry.svc:5000/" + appIdentity(zotApp).Repo() + ":v1"
	if _, _, err := r.resolveImageNetwork(context.Background(), zotApp, zotImage); err != nil {
		t.Fatalf("resolveImageNetwork(zot): %v", err)
	}
	if directCounter.calls.Load() == 0 {
		t.Fatal("internal Zot resolveImageNetwork did not use direct HTTPClient")
	}
	if externalCounter.calls.Load() != extBeforeZot {
		t.Fatalf("internal Zot read leaked %d calls onto ExternalRegistryHTTPClient", externalCounter.calls.Load()-extBeforeZot)
	}
}
