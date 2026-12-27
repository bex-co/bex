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

package apps

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// checkRuntime is Render's PATCH serviceDetails.runtime (w5/m152) under the
// same rules create applies (resolveBuildStrategy): a repo-backed service may
// move between Render's native runtimes and docker, a native runtime needs
// its build and start commands, and an image service stays image (a source
// change, not a runtime change, moves it to a repo). It returns the runtime
// and the builder it selects.
func checkRuntime(a *appv1alpha1.App, runtime string) (string, string, error) {
	if a.Spec.Type == appv1alpha1.TypeStaticSite {
		return "", "", fmt.Errorf("%w: a static site has no runtime to change", core.ErrBadRequest)
	}
	if a.Spec.BuildSource != nil {
		return "", "", fmt.Errorf("%w: a service linked to a build source gets its runtime from the build source", core.ErrBadRequest)
	}
	trimmed := strings.ToLower(strings.TrimSpace(runtime))
	if trimmed == "" {
		return "", "", fmt.Errorf("%w: runtime is required", core.ErrBadRequest)
	}
	if trimmed == "docker" && a.Spec.Repo == "" {
		return "", "", fmt.Errorf("%w: runtime docker requires repo and no image", core.ErrBadRequest)
	}
	return resolveBuildStrategy(a.Spec.Type, CreateRequest{
		Repo: a.Spec.Repo, Image: a.Spec.Image, Runtime: trimmed,
		BuildCommand: a.Spec.BuildCommand, StartCommand: a.Spec.StartCommand,
	})
}

// applyRuntimeChange applies a validated runtime/builder change to spec.
// Moving from a non-Docker build (native or buildpack) to docker clears the
// stale native buildCommand and, unless the caller explicitly supplied a
// command in the same patch, clears startCommand so the old native command
// does not become a /bin/sh Docker Command override on the new Dockerfile.
// Moving to a build that reads no Dockerfile clears the Dockerfile path and
// build context, as a Blueprint sync does (ApplyBlueprintServiceSpec), so no
// read shows them and a later switch back starts from Render's defaults
// (w33/m973).
func applyRuntimeChange(spec *appv1alpha1.AppSpec, runtime, builder string, dropNativeStart bool) {
	wasDocker := readsDockerCommand(buildStrategy(*spec))
	spec.Runtime, spec.Builder = runtime, builder
	if runtime == "docker" && !wasDocker {
		spec.BuildCommand = ""
		if dropNativeStart {
			spec.StartCommand = ""
		}
	}
	if buildStrategy(*spec) != buildDockerfile {
		spec.DockerfilePath, spec.DockerContext = "", ""
	}
}

// isNoopRuntimeChange reports whether setting (runtime, builder) leaves spec
// unchanged: echoing "image" on a prebuilt-image service (retaining prior
// git build fields for switch-back, w4/m202, w32/103), or echoing the
// already-configured (runtime, builder) on a repo service (w34-routine/131).
func isNoopRuntimeChange(spec appv1alpha1.AppSpec, runtime, builder string) bool {
	return (prebuiltImageSource(spec) && runtime == "image") ||
		(spec.Runtime == runtime && spec.Builder == builder)
}

// SetRuntime changes a service's runtime and rebuilds it with the builder the
// runtime selects, as Render does when a service's runtime changes. Render's
// change asks for the build and start commands unless the new runtime is
// Docker (native-runtimes, "Changing a service's runtime"); given here, they
// land in the same write (w33/028), so a Docker service with no Docker Command
// moves to a native runtime in one step.
func (s *Service) SetRuntime(ctx context.Context, name, runtime string, buildCommand, startCommand *string) (AppView, error) {
	if buildCommand != nil || startCommand != nil {
		return s.setRuntimeAndCommands(ctx, name, ServicePatch{
			Runtime: &runtime, BuildCommand: buildCommand, StartCommand: startCommand,
		})
	}
	return s.setRuntime(ctx, name, runtime)
}

// setRuntime is a runtime change alone: SetRuntime's without commands, and
// REST PATCH's runtime row, whose preflight has already judged the commands a
// row ahead of it sets. It names its verb because that row calls it from a
// function literal (w21/093).
func (s *Service) setRuntime(ctx context.Context, name, runtime string) (AppView, error) {
	a, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbSetRuntime, core.RelCanCreate, name)
	if err != nil {
		return AppView{}, err
	}
	runtime, builder, err := checkRuntime(a, runtime)
	if err != nil {
		return AppView{}, err
	}
	if isNoopRuntimeChange(a.Spec, runtime, builder) {
		return s.view(a), nil
	}
	dropNativeStart := !patchHasExplicitStart(ctx)
	return s.recordedPatch(ctx, core.AuditVerbSetRuntime, a, func(a *appv1alpha1.App) {
		applyRuntimeChange(&a.Spec, runtime, builder, dropNativeStart)
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
}

// setRuntimeAndCommands judges a runtime and its commands exactly as REST
// PATCH judges the same three fields: servicePatchTable's rows against one
// probe, the commands ahead of the runtime, then the finished service whole and
// through the API server's admission. A refused command or runtime therefore
// changes nothing. The accepted change is one write that rebuilds the service,
// as a runtime change alone is, recorded as the two settings REST records.
func (s *Service) setRuntimeAndCommands(ctx context.Context, name string, p ServicePatch) (AppView, error) {
	ctx = core.WithRequestMemo(ctx)
	ctx, a, probe, err := s.preflightServicePatch(ctx, name, p, false)
	if err != nil {
		return AppView{}, err
	}
	if reflect.DeepEqual(a.Spec, probe.Spec) {
		return s.view(a), nil
	}
	read := a.Spec.DeepCopy()
	view, err := s.patchFetched(ctx, a, func(a *appv1alpha1.App) {
		applySpecChange(&a.Spec, read, &probe.Spec)
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339)
	})
	if err != nil {
		return AppView{}, err
	}
	s.RecordAppConfigChanges(ctx, a, core.AuditVerbSetCommands, core.AuditVerbSetRuntime)
	return view, nil
}
