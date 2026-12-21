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

// nativeBaseLinkTimeout bounds linkNativeBase: about twenty in-cluster mounts,
// each a link in Zot's store.
const nativeBaseLinkTimeout = 10 * time.Second

// linkNativeBase links the platform's copy of the native common base into
// app's image repository once app's native build Job exists (builder is the
// build's, and only a native build is linked), so the build's
// push finds the base there and sends only the layers it made: a new
// service's first push no longer sends the whole base again
// (w8-routine/m985, ADR060 D4). It runs with the builder's credential and
// links only what the platform's own manifest names. It only saves time:
// whatever it leaves undone, the push uploads, so a failure is logged and the
// build goes on.
func (r *AppReconciler) linkNativeBase(ctx context.Context, app *appv1alpha1.App, builder string) {
	image := build.NativeCommonBase()
	if builder != build.BuilderNative || r.HTTPClient == nil || r.Registry == "" || image == "" {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, nativeBaseLinkTimeout)
	defer cancel()
	log := logf.FromContext(ctx)
	auth, err := r.builderAuthHeader(ctx, app)
	if err != nil {
		log.Info("native base not linked; the push uploads it", "app", app.Name, "error", err.Error())
		return
	}
	linked, err := registry.LinkPlatformBase(ctx, r.HTTPClient, r.Registry, auth, image, appIdentity(app).Repo())
	if err != nil {
		log.Info("native base not linked whole; the push uploads the rest", "app", app.Name, "linked", linked, "error", err.Error())
		return
	}
	log.V(1).Info("linked the native base into the app's repository", "app", app.Name, "layers", linked)
}
