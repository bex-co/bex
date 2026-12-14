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

package deploys

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRebaseNativeBaseFlagSetOnlyOnNonStaticRollback(t *testing.T) {
	t.Run("non-static rollback sets RebaseNativeBase", func(t *testing.T) {
		svc, cl, d1 := rollbackFixture(t, true)
		if _, err := svc.Rollback(context.Background(), "web", d1.ID); err != nil {
			t.Fatal(err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.ReleaseConfig == nil || !got.Spec.ReleaseConfig.RebaseNativeBase {
			t.Fatalf("rollback ReleaseConfig = %+v, want RebaseNativeBase=true", got.Spec.ReleaseConfig)
		}
	})

	t.Run("restart leaves RebaseNativeBase false", func(t *testing.T) {
		svc, cl, _ := rollbackFixture(t, true)
		if _, err := svc.Restart(context.Background(), "web"); err != nil {
			t.Fatal(err)
		}
		got := getApp(t, cl, "web")
		if got.Spec.ReleaseConfig != nil && got.Spec.ReleaseConfig.RebaseNativeBase {
			t.Fatalf("restart must not set RebaseNativeBase: %+v", got.Spec.ReleaseConfig)
		}
	})

	t.Run("static site rollback leaves RebaseNativeBase false", func(t *testing.T) {
		ctx := context.Background()
		ds := newFakeStore()
		d1, _ := ds.CreateDeploy(ctx, "srv-static", "create", "", 1, store.CommitInfo{}, "")
		if won, err := ds.CloseDeploy(ctx, d1.ID, store.DeployLive, "zot.local:5000/tea-w1/site:gen-1"); err != nil || !won {
			t.Fatalf("close d1: %v %v", won, err)
		}
		d2, _ := ds.CreateDeploy(ctx, "srv-static", "manual", "", 2, store.CommitInfo{}, "")
		if won, err := ds.CloseDeploy(ctx, d2.ID, store.DeployLive, "zot.local:5000/tea-w1/site:gen-2"); err != nil || !won {
			t.Fatalf("close d2: %v %v", won, err)
		}
		app := sampleApp("site", "srv-static")
		app.UID = "uid-site"
		app.Generation = 2
		app.Spec.Type = appv1alpha1.TypeStaticSite
		app.Spec.Repo = "https://github.com/example/site"
		app.Spec.Image = ""
		isCtrl := true
		pubSecret := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      appv1alpha1.StaticPublicationRecordName("site", 1),
				Namespace: "default",
				OwnerReferences: []metav1.OwnerReference{{
					APIVersion: appv1alpha1.SchemeGroupVersion.String(),
					Kind:       "App",
					Name:       app.Name,
					UID:        app.UID,
					Controller: &isCtrl,
				}},
			},
			Data: map[string][]byte{
				appv1alpha1.StaticPublicationPrefixKey: []byte("tea-w1/site/rev-1/"),
			},
		}
		svc, cl := newService(ds, []client.Object{app, pubSecret}...)
		if _, err := svc.Rollback(ctx, "site", d1.ID); err != nil {
			t.Fatal(err)
		}
		got := getApp(t, cl, "site")
		if got.Spec.ReleaseConfig == nil || got.Spec.ReleaseConfig.StaticPrefix != "tea-w1/site/rev-1/" || got.Spec.ReleaseConfig.RebaseNativeBase {
			t.Fatalf("static rollback ReleaseConfig = %+v, want StaticPrefix set and RebaseNativeBase=false", got.Spec.ReleaseConfig)
		}
	})
}
