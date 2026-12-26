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

	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A static site's extract runs beside the upload, which holds the store's
// credential, only for the image this release's own carrier build pushed. The
// build Job says so, not the App's settings, which read as a native build in
// every case here. Any other image's extract ends before the upload starts.
func TestOnlyACarriersExtractRunsBesideTheUpload(t *testing.T) {
	const namespace, registry = "default", "zot:5000"
	digest := "@sha256:" + strings.Repeat("a", 64)
	for name, tc := range map[string]struct {
		builder string // the release's build Job; "" for none
		image   string // the image it publishes
		first   string // the publish pod's first init container
	}{
		"the release's carrier":      {build.BuilderNative, registry + "/site:gen-3" + digest, ""},
		"a Dockerfile build":         {build.BuilderDockerfile, registry + "/site:gen-3" + digest, "extract"},
		"an earlier release's image": {build.BuilderNative, registry + "/site:gen-2" + digest, "extract"},
		"an image the user names":    {build.BuilderNative, "docker.io/library/nginx:latest", "extract"},
		"a build whose Job is gone":  {"", registry + "/site:gen-3" + digest, "extract"},
	} {
		t.Run(name, func(t *testing.T) {
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: namespace, UID: "uid-site"},
				Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: "dist",
					Builder: build.BuilderNative, BuildCommand: "npm run build"},
				Status: appv1alpha1.AppStatus{ReleaseGeneration: 3},
			}
			objects := fake.NewClientBuilder().WithScheme(deletionScheme(t)).
				WithObjects(app, staticPurgeCreds(namespace)).WithStatusSubresource(&appv1alpha1.App{}, &batchv1.Job{})
			if tc.builder != "" {
				o := build.Options{Name: app.Name, AppUID: string(app.UID), AppNamespace: namespace, Namespace: namespace,
					Repo: app.Spec.Repo, Registry: registry, Revision: "gen-3", Builder: tc.builder,
					StaticSite: true, StaticPublishPath: "dist", BuildCommand: "npm run build"}
				objects = objects.WithObjects(build.BuildJob(o, o.ImageRef()))
			}
			cl := objects.Build()
			r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes, Registry: registry, BackupHelperImage: "ghcr.io/bex-co/bex:test",
				StaticStore: publish.Store{Bucket: "static", Endpoint: "https://s3.example", Secret: "static-creds"}}
			ctx := context.Background()
			if err := cl.Get(ctx, types.NamespacedName{Namespace: namespace, Name: app.Name}, app); err != nil {
				t.Fatal(err)
			}

			if _, err := r.publishStaticRevision(ctx, app, tc.image, "rev-3"); err != nil {
				t.Fatal(err)
			}
			var job batchv1.Job
			if err := cl.Get(ctx, types.NamespacedName{Namespace: namespace, Name: publish.JobName(app.Name, "rev-3")}, &job); err != nil {
				t.Fatal(err)
			}
			pod := job.Spec.Template.Spec
			first := ""
			if len(pod.InitContainers) > 0 {
				first = pod.InitContainers[0].Name
			}
			if beside := pod.Containers[0].Name == "extract"; first != tc.first || beside != (tc.first == "") {
				t.Errorf("init container %q, first container %q; want init container %q", first, pod.Containers[0].Name, tc.first)
			}
		})
	}
}

// A publish whose input Ensure refuses ends its release at once: no retry of
// the same release could start it, so holding the deploy open would only delay
// its failure (w4/877).
func TestAPublishThatCannotEverStartEndsItsRelease(t *testing.T) {
	const namespace = "builds"
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "site", Namespace: namespace, UID: "uid-site"},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "https://github.com/bex-co/site", PublishPath: "dist",
			ReleaseConfig: &appv1alpha1.ReleaseConfigReference{Generation: 3, StaticPrefix: "other-site/rev-1/"}},
		Status: appv1alpha1.AppStatus{ReleaseGeneration: 3, ActiveRevision: "rev-2"},
	}
	app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}
	cl := fake.NewClientBuilder().WithScheme(deletionScheme(t)).
		WithObjects(app, staticPurgeCreds(namespace)).WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: cl.Scheme(), Mode: ModeKubernetes,
		StaticStore: publish.Store{Bucket: "static", Endpoint: "https://s3.example", Secret: "static-creds"}}
	if err := cl.Get(t.Context(), types.NamespacedName{Namespace: namespace, Name: app.Name}, app); err != nil {
		t.Fatal(err)
	}
	if staticRestoreSelection(app) == nil {
		t.Fatal("the fixture's release does not restore a publication")
	}

	if _, err := r.publishStaticRevision(t.Context(), app, "", "rev-3"); err == nil {
		t.Fatal("a publication of another App's was accepted")
	}
	if failure := failedPublish(app); failure == nil || !strings.Contains(failure.Message, "not one of this App's revisions") {
		t.Fatalf("recorded failure = %+v, want the release ended with the refusal", failure)
	}
}
