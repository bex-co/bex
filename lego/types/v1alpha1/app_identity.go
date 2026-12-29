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

package v1alpha1

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	apiequality "k8s.io/apimachinery/pkg/api/equality"
)

// SpecIdentityClass is the exhaustive policy for deciding what an AppSpec
// mutation means. Artifact fields can require source access/a build. Release
// fields can require pre-deploy and a workload rollout. Operational fields are
// reconciled against the current release and must do neither.
//
// The classification lives in the CRD contract module rather than the operator
// because both sides of the control plane need it: the operator to fingerprint
// artifact/release identity (release_fingerprint.go), and
// bex-api to decide whether a spec patch it is about to make will roll a new
// release — and therefore owes the user a deploy-history row (w6/m51). Two
// copies of this policy would drift, and a drifted copy is exactly the bug
// w6/m51 was filed for: a rollout nothing recorded.
type SpecIdentityClass uint8

const (
	IdentityOperational SpecIdentityClass = 0
	IdentityArtifact    SpecIdentityClass = 1 << 0
	IdentityRelease     SpecIdentityClass = 1 << 1
)

// AppSpecIdentityClasses deliberately names every AppSpec field. The operator's
// guard tests fail when the CRD contract gains a field without a deploy-
// semantics decision here, and when a field's real fingerprint behavior stops
// matching its declared class.
var AppSpecIdentityClasses = map[string]SpecIdentityClass{
	"ContainerPolicy":             IdentityRelease,
	"DisplayName":                 IdentityOperational,
	"Type":                        IdentityRelease,
	"Schedule":                    IdentityOperational,
	"Command":                     IdentityRelease, // operational for a native cron: CronCommandOperational
	"RunAt":                       IdentityOperational,
	"CancelRun":                   IdentityOperational,
	"CancelRuns":                  IdentityOperational,
	"PublishPath":                 IdentityRelease,
	"Routes":                      IdentityOperational,
	"Headers":                     IdentityOperational,
	"Repo":                        IdentityArtifact | IdentityRelease,
	"Image":                       IdentityArtifact | IdentityRelease,
	"BuildSource":                 IdentityArtifact | IdentityRelease,
	"RootDir":                     IdentityArtifact | IdentityRelease,
	"BuildFilter":                 IdentityOperational,
	"DockerfilePath":              IdentityArtifact | IdentityRelease,
	"DockerContext":               IdentityArtifact | IdentityRelease,
	"Branch":                      IdentityArtifact | IdentityRelease,
	"BuildCommit":                 IdentityArtifact | IdentityRelease,
	"CloneSecret":                 IdentityOperational,
	"ExternalRegistryPullSecret":  IdentityArtifact | IdentityRelease,
	"RegistryCredentialID":        IdentityArtifact | IdentityRelease,
	"Runtime":                     IdentityArtifact | IdentityRelease,
	"BuildCommand":                IdentityArtifact | IdentityRelease,
	"StartCommand":                IdentityArtifact | IdentityRelease,
	"Builder":                     IdentityArtifact | IdentityRelease,
	"Replicas":                    IdentityOperational,
	"Port":                        IdentityRelease,
	"PortMode":                    IdentityRelease,
	"Env":                         IdentityArtifact | IdentityRelease,
	"EnvFromSecret":               IdentityArtifact | IdentityRelease,
	"EnvFromSecrets":              IdentityArtifact | IdentityRelease,
	"FilesFromSecrets":            IdentityArtifact | IdentityRelease,
	"HealthCheckPath":             IdentityRelease,
	"MaxShutdownDelaySeconds":     IdentityRelease,
	"CacheProfile":                IdentityOperational,
	"AutoDeploy":                  IdentityOperational,
	"AutoDeployTrigger":           IdentityOperational,
	"NotifyOnFail":                IdentityOperational,
	"NotificationsToSend":         IdentityOperational,
	"PreviewNotificationsEnabled": IdentityOperational,
	"PreDeployCommand":            IdentityRelease,
	"InitialDeployHook":           IdentityRelease,
	"IdleTTLSeconds":              IdentityOperational,
	"RestartedAt":                 IdentityArtifact | IdentityRelease,
	"ReleaseConfig":               IdentityRelease,
	"Suspended":                   IdentityOperational,
	"Autoscaling":                 IdentityOperational,
	// A disk is a release input because attaching, detaching, or remounting one
	// rewrites the pod template — Render redeploys the service for exactly that
	// reason. Its SIZE deliberately is not: a grow is applied to the live volume
	// online, and rolling the pod for it would turn Render's no-downtime resize
	// into an outage. See the projection in desiredAppReleaseIdentity.
	"Disk":                   IdentityRelease,
	"Tier":                   IdentityRelease,
	"Host":                   IdentityOperational,
	"Expose":                 IdentityOperational,
	"Subdomain":              IdentityOperational,
	"Hosts":                  IdentityOperational,
	"HostRedirects":          IdentityOperational,
	"SubdomainPolicy":        IdentityOperational,
	"IPAllowList":            IdentityOperational,
	"IPAllowListEntries":     IdentityOperational,
	"EnvironmentIPAllowList": IdentityOperational,
	"WorkspaceIPAllowList":   IdentityOperational,
	"MaintenanceMode":        IdentityOperational,
}

// SpecRollsRelease reports whether moving an App from the before spec to the
// after spec changes any field the operator treats as artifact or release
// identity — that is, whether the patch will make the operator rebuild the
// image or roll new pods rather than reconcile the running release in place.
//
// This is the deploy-history gate (w6/m51): a spec patch that answers true is a
// real rollout a user must be able to see, retry, and roll back, so its writer
// owes it a deploy row. A patch that answers false changed only operational
// intent (scale, autoDeploy, custom domains, notification policy) and must NOT
// mint a spurious deploy.
//
// Disk is compared through the same mount-path-only projection the operator's
// release fingerprint uses: growing a disk resizes the live volume online, and
// recording that as a deploy would imply an outage that never happens.
//
// A native cron's command is compared the same way the fingerprint reads it:
// not at all (CronCommandOperational), so a command edit opens no deploy.
//
// Branch, Port and Type are compared through the normalizations the
// fingerprint applies (artifactIdentityOf defaults a repository service's
// branch, releaseFingerprintOf reads the effective port and defaults an
// empty type to a web service): writers store the caller's spelling, so
// naming a default a caller omitted is not a rollout.
func SpecRollsRelease(before, after AppSpec) bool {
	beforeValue := reflect.ValueOf(before)
	afterValue := reflect.ValueOf(after)
	specType := beforeValue.Type()
	commandOperational := CronCommandOperational(before) && CronCommandOperational(after)
	for i := range specType.NumField() {
		name := specType.Field(i).Name
		if AppSpecIdentityClasses[name] == IdentityOperational || (name == "Command" && commandOperational) {
			continue
		}
		switch name {
		case "Branch":
			if effectiveBranch(before) != effectiveBranch(after) {
				return true
			}
			continue
		case "Port":
			if before.EffectivePort() != after.EffectivePort() {
				return true
			}
			continue
		case "Type":
			if effectiveType(before) != effectiveType(after) {
				return true
			}
			continue
		}
		if name == "Disk" {
			if DiskRollsRelease(before.Disk, after.Disk) {
				return true
			}
			continue
		}
		// Semantic equality so a nil slice/map and its empty counterpart — which
		// list mutations like "remove the last linked env group" produce
		// interchangeably — are not read as a change and do not open a deploy
		// row for a patch that changed nothing.
		if !apiequality.Semantic.DeepEqual(beforeValue.Field(i).Interface(), afterValue.Field(i).Interface()) {
			return true
		}
	}
	return false
}

// Builders of a repository (AppSpec.Builder).
const (
	BuilderAuto       = "auto"
	BuilderDockerfile = "dockerfile"
	BuilderBuildpack  = "buildpack"
	BuilderNative     = "native"
)

// launchInputs are the build inputs a release also applies when it starts its
// image: a native build bakes them in, and a release that reruns that build
// runs its own.
var launchInputs = []string{"StartCommand", "Env", "EnvFromSecret", "EnvFromSecrets", "FilesFromSecrets"}

// SpecBuilds reports whether moving a repo-backed App from the before spec to
// the after spec changes an input of its build, so that the operator builds it
// again (a static site with nothing to build publishes again) rather than
// reuse the artifact it has. It reads what the operator's artifact fingerprint
// reads: a launch input counts only for a builder that bakes it in.
func SpecBuilds(before, after AppSpec) bool {
	builder := EffectiveBuilder(after)
	var notBaked []string
	switch builder {
	case BuilderNative:
	case BuilderBuildpack:
		notBaked = []string{"FilesFromSecrets"}
	default:
		notBaked = launchInputs
	}
	before.Env, after.Env = BakedEnv(builder, before.Env), BakedEnv(builder, after.Env)
	return artifactInputsDiffer(before, after, notBaked)
}

// SpecChangesBuildSettings reports whether moving an App from the before spec
// to the after spec changes a setting only a build applies: its source, root
// directory, build command, Dockerfile or runtime. Neither a launch input nor
// what a deploy stamps on every trigger is one.
func SpecChangesBuildSettings(before, after AppSpec) bool {
	return artifactInputsDiffer(before, after, append([]string{"RestartedAt", "BuildCommit", "ExternalRegistryPullSecret"}, launchInputs...))
}

// artifactInputsDiffer compares the artifact identity fields of two specs,
// leaving out those skip names. A branch and a builder left to their defaults
// equal the ones they resolve to.
func artifactInputsDiffer(before, after AppSpec, skip []string) bool {
	before.Branch, after.Branch = cmp.Or(before.Branch, DefaultBranch), cmp.Or(after.Branch, DefaultBranch)
	before.Builder, after.Builder = EffectiveBuilder(before), EffectiveBuilder(after)
	beforeValue, afterValue := reflect.ValueOf(before), reflect.ValueOf(after)
	for i := range beforeValue.NumField() {
		name := beforeValue.Type().Field(i).Name
		if AppSpecIdentityClasses[name]&IdentityArtifact != 0 && !slices.Contains(skip, name) &&
			!apiequality.Semantic.DeepEqual(beforeValue.Field(i).Interface(), afterValue.Field(i).Interface()) {
			return true
		}
	}
	return false
}

// BakedEnv is the variables of env builder reads: never one without a name or
// one that names a Secret key, and only the buildpacks' own configuration for a
// buildpack.
func BakedEnv(builder string, env []EnvVar) []EnvVar {
	return slices.DeleteFunc(slices.Clone(env), func(v EnvVar) bool {
		return v.Name == "" || v.ValueFrom != nil ||
			(builder == BuilderBuildpack && !strings.HasPrefix(v.Name, "BP_") && !strings.HasPrefix(v.Name, "BPE_"))
	})
}

// EffectiveBuilder is the builder that builds spec's repository. It keeps the
// App CR itself Render-compatible: direct CR users may set runtime/build/start
// without knowing bex's internal builder enum. The API performs the same
// projection before persistence, while this final mapping makes the mechanism
// robust for hand-applied Apps and older control planes.
func EffectiveBuilder(spec AppSpec) string {
	// A static site with a declared buildCommand and no other strategy input
	// builds natively so the command actually runs — the auto/CNB path would
	// silently ignore it (ADR029; the API performs the same projection).
	if spec.Type == TypeStaticSite && strings.TrimSpace(spec.BuildCommand) != "" &&
		strings.TrimSpace(spec.DockerfilePath) == "" && spec.Runtime == "" &&
		(spec.Builder == "" || spec.Builder == BuilderAuto) {
		return BuilderNative
	}
	switch spec.Runtime {
	case "docker":
		return BuilderDockerfile
	case "elixir", "go", "node", "python", "ruby", "rust":
		return BuilderNative
	}
	return spec.Builder
}

// effectiveBranch is the branch artifactIdentityOf fingerprints: the default
// branch when a repository service names none, the spelling itself otherwise.
func effectiveBranch(spec AppSpec) string {
	if spec.Repo != "" {
		return cmp.Or(spec.Branch, DefaultBranch)
	}
	return spec.Branch
}

// effectiveType is the type releaseFingerprintOf fingerprints: an empty type
// is a web service.
func effectiveType(spec AppSpec) string {
	if spec.Type == "" {
		return TypeWebService
	}
	return spec.Type
}

// DiskRollsRelease compares only what a disk contributes to the pod template:
// whether there is one, and where it is mounted.
func DiskRollsRelease(before, after *DiskSpec) bool {
	if (before == nil) != (after == nil) {
		return true
	}
	return before != nil && before.MountPath != after.MountPath
}

// CronCommandOperational reports whether spec is a cron job whose command
// (spec.command) each run reads, so that changing it is operational, like its
// schedule, rather than release identity: a cron built from its own
// repository by the native builder (EffectiveBuilder). Render's dashboard
// saves such a cron's Command with updateCronJobCommand, which starts no
// build, and since 2026-12-07 every run uses the environment its last
// successful deploy carried, so the edit reaches the next run and nothing saved
// but not deployed does (docs/render-artifacts/cron-runs.md, w10/m866). A
// Docker or prebuilt-image cron's Docker Command starts a build on Render
// (updateCronJobDockerCommand), so its command stays release identity.
func CronCommandOperational(spec AppSpec) bool {
	return spec.Type == TypeCronJob && spec.Repo != "" && EffectiveBuilder(spec) == BuilderNative
}
