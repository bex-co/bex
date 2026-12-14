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
	"fmt"

	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/build"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// resolveRollbackNativeBase implements w35/m1080: when a rollback selects a
// platform-built native image, place its app layers onto the current native
// runtime base bex ships for that language version without running a build Job
// or modifying the target deploy's stored artifact. Non-native (Dockerfile,
// buildpack, external image-backed) rollbacks return ref.Image byte-for-byte
// unchanged with no RollbackRuntime status.
func (r *AppReconciler) resolveRollbackNativeBase(
	ctx context.Context,
	app *appv1alpha1.App,
	decision appReleaseDecision,
	image string,
) (string, error) {
	ref := app.ActiveReleaseConfig()
	if ref == nil || !ref.RebaseNativeBase || ref.Image == "" || directStaticPublish(app) {
		return image, nil
	}
	// Already resolved for this rollback generation on an earlier reconcile pass,
	// or already live (avoiding uncached Secret reads on steady-state resyncs).
	if rr := app.Status.RollbackRuntime; rr != nil && rr.Generation == ref.Generation && app.Status.ArtifactImage != "" {
		return app.Status.ArtifactImage, nil
	}
	if app.Status.ActiveRevision == fmt.Sprintf("rev-%d", ref.Generation) && app.Status.ArtifactImage != "" {
		return app.Status.ArtifactImage, nil
	}
	// Offline tests and clusters without an HTTP registry client keep the target
	// image untouched rather than attempting network or uncached Secret reads.
	if r.HTTPClient == nil || r.Registry == "" {
		return ref.Image, nil
	}
	// Only platform-built images in this App's own repository can be native
	// builds; external / prebuilt / linked images stay byte-for-byte unchanged.
	if _, own := r.ownImageReference(app, ref.Image); !own {
		return ref.Image, nil
	}
	if !r.isNativeRollbackTarget(ctx, app, ref) {
		return ref.Image, nil
	}

	var resolved, note string
	if r.TenantSignKeySecret != "" {
		resolved = ref.Image
		note = "Keeping target deploy's original image for rollback: image signing is enabled"
	} else {
		authHdr, authErr := r.rollbackRegistryAuth(ctx, app)
		if authErr != nil {
			logf.FromContext(ctx).Info("native rollback rebase fell back to target image",
				"app", app.Name, "generation", ref.Generation, "reason", "auth_unavailable", "error", authErr.Error())
			resolved = ref.Image
			note = "Keeping target deploy's original image for rollback: could not update native runtime base"
		} else {
			rebaseFn := r.nativeRollbackRebase
			if rebaseFn == nil {
				rebaseFn = build.NativeRollbackRebase
			}
			res := rebaseFn(ctx, build.RebaseNativeOptions{
				TargetImage:        ref.Image,
				DestTag:            appv1alpha1.BuildRevision(ref.Generation),
				PlatformHTTPClient: r.HTTPClient,
				PlatformAuth:       authHdr,
				ExternalHTTPClient: r.externalRegistryHTTPClient(),
			})
			if res.Err != nil {
				logf.FromContext(ctx).Info("native rollback rebase fell back to target image",
					"app", app.Name, "generation", ref.Generation, "reason", res.Reason, "error", res.Err.Error())
			}
			resolved = res.Image
			note = res.Note
		}
	}

	app.Status.ArtifactFingerprint = decision.desired.artifact
	app.Status.ArtifactImage = resolved
	app.Status.RollbackRuntime = &appv1alpha1.RollbackRuntimeStatus{
		Generation: ref.Generation,
		Message:    note,
	}
	if err := updateStatusIfChanged(ctx, r.Client, app); err != nil {
		return "", err
	}
	return resolved, nil
}

// isNativeRollbackTarget reports whether the rollback target deploy was built
// on bex's native builder. It checks the target release record's adoptedSpec
// first so a service that later switched between native and Docker still treats
// each historical deploy according to how it was built.
func (r *AppReconciler) isNativeRollbackTarget(ctx context.Context, app *appv1alpha1.App, ref *appv1alpha1.ReleaseConfigReference) bool {
	if ref.SourceGeneration > 0 {
		adopted, err := r.adoptedReleaseSpec(ctx, app, ref.SourceGeneration)
		if err != nil {
			logf.FromContext(ctx).Info("could not read target release record for native rollback check",
				"app", app.Name, "sourceGeneration", ref.SourceGeneration, "error", err.Error())
		} else if adopted != nil {
			return effectiveBuilder(*adopted) == build.BuilderNative
		}
	}
	return effectiveBuilder(app.Spec) == build.BuilderNative
}

// rollbackRegistryAuth returns a read/write Authorization header for the
// platform Zot registry. It prefers the shared builder push credential and
// falls back to the App's own registry credential when no shared push secret
// is configured.
func (r *AppReconciler) rollbackRegistryAuth(ctx context.Context, app *appv1alpha1.App) (string, error) {
	if r.RegistryPushSecret != "" {
		return r.builderAuthHeader(ctx, app)
	}
	if r.PerAppRegistry != nil {
		hdr, ready, err := r.registryAuthHeader(ctx, app)
		if err != nil {
			return "", err
		}
		if !ready {
			return "", fmt.Errorf("per-app registry credential not active yet")
		}
		return hdr, nil
	}
	return "", nil
}
