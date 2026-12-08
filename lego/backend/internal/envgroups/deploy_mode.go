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

package envgroups

import (
	"context"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// DeployMode is how an owner's link or unlink reaches the service's running
// release: Render's GraphQL DeployMode, which its dashboard sends on
// addEnvGroupToServiceV2 and removeEnvGroupFromServiceV2 from the Link
// control's choices and the Unlink dialog's (w4/m740,
// docs/render-artifacts/env-groups-live-parity.md § Link, unlink and delete).
// "" asks for Render's default (ownerMode).
type DeployMode string

const (
	// DeployModeBuildAndDeploy is "Link, rebuild, and deploy" (a build
	// source's "Link and rebuild", a static site's "Link and deploy"): the
	// change ships with a new build.
	DeployModeBuildAndDeploy DeployMode = "BUILD_AND_DEPLOY"
	// DeployModeDeployOnly is "Link and deploy": the change ships now on the
	// build the service serves.
	DeployModeDeployOnly DeployMode = "DEPLOY_ONLY"
	// DeployModeNoDeploy is "Link only": the service keeps its release and
	// takes the change at its next deploy.
	DeployModeNoDeploy DeployMode = "NO_DEPLOY"
)

// DeployModes are the values a caller may send, in Render's order.
var DeployModes = []string{string(DeployModeBuildAndDeploy), string(DeployModeDeployOnly), string(DeployModeNoDeploy)}

// validate refuses a mode Render does not have; "" is the default.
func (m DeployMode) validate() error {
	if m == "" || slices.Contains(DeployModes, string(m)) {
		return nil
	}
	return core.NewBadRequestError(
		"ENV_GROUP_DEPLOY_MODE_INVALID",
		"deployMode must be one of "+strings.Join(DeployModes, ", "),
		map[string]any{"deployMode": string(m)},
	)
}

// ownerMode is the mode an owner's link or unlink of a applies: the one
// requested, or Render's dashboard default when none is. Render's dashboard
// offers each kind of service its own choices (VariablesActionButtons `xt`,
// relabeled by `At`) and preselects the first when the service has
// Auto-Deploy on, "Link only" when it is off (`St`). Render's REST link and
// unlink take no mode and its docs are silent on what they deploy, so an
// omitted mode follows the dashboard's default.
//
// "Auto-Deploy off" is autoDeployGated's: a repo-backed service with the
// toggle off, or one built from a build source with it off (its toggle is
// its owner's choice, ADR097, the cell the dashboard's deploysOnChange
// already leads with "only", w1/m700). An image-backed service defaults
// spec.autoDeploy to false only for want of a branch, never by its owner's
// choice, so it keeps deploying as it did before modes existed.
func ownerMode(a *appv1alpha1.App, requested DeployMode) DeployMode {
	switch {
	case a.Spec.Suspended:
		// A suspended service deploys nothing (w4/m234). Render offers it
		// one plain "Link", which sends NO_DEPLOY.
		return DeployModeNoDeploy
	case core.IsBuildSource(a):
		// A build source has nothing to deploy: "Link and rebuild" builds
		// a git build source, and anything else (or an image-backed carrier
		// during legacy unlink cleanup) waits without building (w2/m254, w36/m835).
		if requested == DeployModeBuildAndDeploy && !core.IsImageBuildSource(a) {
			return requested
		}
		return DeployModeNoDeploy
	case requested != "":
		return requested
	case autoDeployGated(a):
		return DeployModeNoDeploy
	case buildable(a):
		return DeployModeBuildAndDeploy
	default:
		return DeployModeDeployOnly
	}
}

// gatedMode is the mode a change nobody chose one for applies, a Blueprint
// sync's link and a group delete's unlink: Render's modify rule, which
// deploys only a service with Auto-Deploy on (autoDeployGated).
func gatedMode(a *appv1alpha1.App) DeployMode {
	if autoDeployGated(a) {
		return DeployModeNoDeploy
	}
	return DeployModeDeployOnly
}

// buildable is Render's test for offering a rebuild: the service builds its
// own repository, so it is neither image-backed nor built from a build
// source.
func buildable(a *appv1alpha1.App) bool {
	return a.Spec.Repo != "" && a.Spec.BuildSource == nil
}

// LinkStarted is what an owner's link or unlink started, which the dashboard
// opens as Render's does (w4/773): Render's addEnvGroupToServiceV2 answers
// {build {id} deploy {id} envGroup} and removeEnvGroupFromServiceV2 {build
// deploy removed}, and its Environment page then opens that deploy, a cron
// job's rebuild, or a build source's build. Both are empty when nothing
// started: a staged change ("Link only"), a suspended service, a link
// already in place.
type LinkStarted struct {
	// DeployID is the deploy a service's change opened: the roll of its
	// served build (DEPLOY_ONLY) or its rebuild (BUILD_AND_DEPLOY).
	DeployID string
	// BuildID is the build a build source's "Link and rebuild" started.
	BuildID string
}

// requireLinkDeployKeyGrant enforces the deploy/build grant for a link or
// unlink whose resolved mode rolls or rebuilds the target (w34-routine/078),
// ahead of mutating the App CR or group links.
func (s *Service) requireLinkDeployKeyGrant(ctx context.Context, a *appv1alpha1.App, mode DeployMode) error {
	if mode == DeployModeNoDeploy {
		return nil
	}
	if core.IsBuildSource(a) {
		return s.RequireMissingKeyGrants(ctx, core.KeyBuildSourcesBuild, core.KeyDeploysRun)
	}
	return s.RequireKeyGrant(ctx, core.KeyDeploysRun)
}

// rebuildLinked starts the build a BUILD_AND_DEPLOY link or unlink asks for,
// once the change is staged: the release that build mints carries it
// (rollout.PrepareGroupRefsForRelease). A build source builds itself; any
// other service rebuilds through the same verb a group's rebuild save uses.
// It reports the deploy or build it started.
func (s *Service) rebuildLinked(ctx context.Context, a *appv1alpha1.App) (LinkStarted, error) {
	id := core.AppPublicID(a)
	if core.IsBuildSource(a) {
		if err := s.RequireMissingKeyGrants(ctx, core.KeyBuildSourcesBuild, core.KeyDeploysRun); err != nil {
			return LinkStarted{}, err
		}
		if s.BuildBuildSource == nil {
			return LinkStarted{}, core.ErrDeploysUnavailable
		}
		build, err := s.BuildBuildSource(ctx, id)
		return LinkStarted{BuildID: build}, err
	}
	if err := s.RequireKeyGrant(ctx, core.KeyDeploysRun); err != nil {
		return LinkStarted{}, err
	}
	if s.RebuildService == nil {
		return LinkStarted{}, core.ErrDeploysUnavailable
	}
	deploy, err := s.RebuildService(ctx, id)
	return LinkStarted{DeployID: deploy}, err
}

// rebuildChanged is rebuildLinked for a link or unlink already recorded: a
// refusal comes back as a rebuildRefusedError, so GraphQL can answer the
// change beside it (linkAnswer) while REST and MCP answer the refusal as
// before.
func (s *Service) rebuildChanged(ctx context.Context, a *appv1alpha1.App) (LinkStarted, error) {
	started, err := s.rebuildLinked(ctx, a)
	if err != nil {
		return started, &rebuildRefusedError{err: err}
	}
	return started, nil
}

// rebuildRefusedError is a rebuild refused after the link or unlink that
// asked for it stood. It reads and unwraps as the refusal itself, so every
// surface that answers the error answers it unchanged.
type rebuildRefusedError struct{ err error }

func (e *rebuildRefusedError) Error() string { return e.err.Error() }
func (e *rebuildRefusedError) Unwrap() error { return e.err }
