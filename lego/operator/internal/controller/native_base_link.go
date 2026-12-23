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
	"time"

	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// nativeBaseLinkTimeout bounds linkNativeBase: a mount per layer of the base
// (about twenty for the common base, one for a static site's busybox), each in
// Zot's store. Zot may hold each for seconds behind its own background tasks
// (registry.LinkPlatformBase), and the link runs beside the reconcile, so the
// bound is the head start the build has on its push, not a worker's patience.
const nativeBaseLinkTimeout = 2 * time.Minute

// linkNativeBase links the platform's copy of base, the image app's native
// build exports its image on (build.NativeImageBase), into app's image
// repository once app's native build Job exists (builder is the build's, and
// only a native build is linked), so the build's push finds the base there
// and sends only the layers it made: a new service's first push no longer
// sends the whole base again (w8-routine/m985, ADR060 D4), nor a new static
// site's the busybox its carrier is built on (w37/m1139). It runs with the
// builder's credential and links only what the platform's own manifest names.
// It only saves time: whatever it leaves undone, the push uploads, so a
// failure is logged and the build goes on.
//
// The mounts run off the reconcile, which returns at once: the App has two
// reconcile workers, and each mount can wait seconds on Zot. The channel
// closes when they are done, nil when none started.
func (r *AppReconciler) linkNativeBase(ctx context.Context, app *appv1alpha1.App, builder, base string) <-chan struct{} {
	if builder != build.BuilderNative || r.HTTPClient == nil || r.Registry == "" || base == "" {
		return nil
	}
	log := logf.FromContext(ctx).WithValues("app", app.Name)
	auth, err := r.builderAuthHeader(ctx, app)
	if err != nil {
		log.Info("native base not linked; the push uploads it", "error", err.Error())
		return nil
	}
	repo := appIdentity(app).Repo()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), nativeBaseLinkTimeout)
		defer cancel()
		linked, err := registry.LinkPlatformBase(ctx, r.HTTPClient, r.Registry, auth, base, repo)
		if err != nil {
			log.Info("native base not linked whole; the push uploads the rest", "base", base, "linked", linked, "error", err.Error())
			return
		}
		log.V(1).Info("linked the native base into the app's repository", "base", base, "layers", linked)
	}()
	return done
}
