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
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A native build's creation links the platform's copy of the base its image
// is built on into the App's own repository, with the builder's credential,
// and only the layers that copy's manifest names (w8-routine/m985): the
// common base for a service, the carrier's busybox for a static site
// (w37/m1139).
func TestLinkNativeBaseLinksThePlatformCopyIntoTheAppsRepository(t *testing.T) {
	for _, base := range build.NativeImageBases() {
		t.Run(base, func(t *testing.T) { testLinkNativeBase(t, base) })
	}
}

func testLinkNativeBase(t *testing.T, base string) {
	tag, err := registry.PlatformBaseTag(base, registry.DefaultPlatform)
	if err != nil {
		t.Fatal(err)
	}
	layers := []string{"sha256:" + strings.Repeat("1", 64), "sha256:" + strings.Repeat("2", 64)}
	builderAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("bex-builder:s3cret"))
	var (
		mu     sync.Mutex
		linked []string // repo@digest from=repo
		auths  []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		auths = append(auths, r.Header.Get("Authorization"))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/"+registry.PlatformBaseRepository+"/manifests/"+tag:
			body, _ := json.Marshal(map[string]any{
				"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
				"config": map[string]string{"digest": "sha256:" + strings.Repeat("c", 64)},
				"layers": []map[string]string{{"digest": layers[0]}, {"digest": layers[1]}},
			})
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			_, _ = w.Write(body)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/blobs/uploads/"):
			repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/v2/"), "/blobs/uploads/")
			linked = append(linked, repo+"@"+r.URL.Query().Get("mount")+" from="+r.URL.Query().Get("from"))
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := strings.TrimPrefix(srv.URL, "http://")
	cfg, _ := json.Marshal(map[string]any{"auths": map[string]any{
		host: map[string]string{"auth": strings.TrimPrefix(builderAuth, "Basic ")},
	}})
	cl := fake.NewClientBuilder().WithScheme(rollbackRebaseScheme(t)).WithObjects(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "bex-build", Name: "bex-registry-push"},
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: cfg},
	}).Build()
	r := &AppReconciler{Client: cl, HTTPClient: srv.Client(), Registry: host, RegistryPushSecret: "bex-registry-push", BuildNamespace: "bex-build"}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-w1", Labels: map[string]string{labelWorkspace: "tea-w1"}}}

	if done := r.linkNativeBase(context.Background(), app, build.BuilderNative, base); done != nil {
		<-done
	}
	mu.Lock()
	defer mu.Unlock()

	want := []string{
		"tea-w1/web@" + layers[0] + " from=" + registry.PlatformBaseRepository,
		"tea-w1/web@" + layers[1] + " from=" + registry.PlatformBaseRepository,
	}
	if strings.Join(linked, "\n") != strings.Join(want, "\n") {
		t.Fatalf("linked\n%s\nwant\n%s", strings.Join(linked, "\n"), strings.Join(want, "\n"))
	}
	for _, a := range auths {
		if a != builderAuth {
			t.Fatalf("a request carried %q, not the builder's credential", a)
		}
	}

	// A Dockerfile build pushes whatever its FROM names: nothing is linked.
	linked, auths = nil, nil
	if done := r.linkNativeBase(context.Background(), app, build.BuilderDockerfile, base); done != nil {
		t.Fatal("a Dockerfile build started a link")
	}
	if len(auths) != 0 {
		t.Fatalf("a Dockerfile build asked the registry %d times", len(auths))
	}

	// Without the push Secret there is no builder credential, and nothing is
	// asked of the registry anonymously.
	r.RegistryPushSecret = "missing"
	if done := r.linkNativeBase(context.Background(), app, build.BuilderNative, base); done != nil {
		t.Fatal("a link started without the builder's credential")
	}
	if len(auths) != 0 {
		t.Fatalf("the registry was asked %d times without the builder's credential", len(auths))
	}
}
