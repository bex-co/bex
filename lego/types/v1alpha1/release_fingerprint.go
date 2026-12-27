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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// The fingerprints of an AppSpec's artifact and release identity live beside the
// policy they are built from (AppSpecIdentityClasses): the operator stores them
// in the App's status and the release records, and bex-api compares a saved
// configuration with the one a release runs (RecordedSettingsMatch,
// w34-routine/658). A stored fingerprint outlives the binary that wrote it, so
// a change to what one encodes needs a new version and an adoption path.

// artifactIdentityInput contains only inputs that can change produced bytes or
// select a different prebuilt image. Credential values never enter the App spec
// and Secret names are represented only by the resulting one-way fingerprint.
type artifactIdentityInput struct {
	Repo                       string   `json:"repo,omitempty"`
	Image                      string   `json:"image,omitempty"`
	RootDir                    string   `json:"rootDir,omitempty"`
	DockerfilePath             string   `json:"dockerfilePath,omitempty"`
	DockerContext              string   `json:"dockerContext,omitempty"`
	Branch                     string   `json:"branch,omitempty"`
	BuildCommit                string   `json:"buildCommit,omitempty"`
	ExternalRegistryPullSecret string   `json:"externalRegistryPullSecret,omitempty"`
	RegistryCredentialID       *string  `json:"registryCredentialId,omitempty"`
	Runtime                    string   `json:"runtime,omitempty"`
	BuildCommand               string   `json:"buildCommand,omitempty"`
	StartCommand               string   `json:"startCommand,omitempty"`
	Builder                    string   `json:"builder,omitempty"`
	BuildEnv                   []EnvVar `json:"buildEnv,omitempty"`
	RuntimeEnvSecret           string   `json:"runtimeEnvSecret,omitempty"`
	EnvFromSecrets             []string `json:"envFromSecrets,omitempty"`
	FilesFromSecrets           []string `json:"filesFromSecrets,omitempty"`
	RestartedAt                string   `json:"restartedAt,omitempty"`
	// BuildSource is the carrier and build a linked service deploys (ADR097);
	// linking another source or selecting another build is a new artifact.
	BuildSource *BuildSourceLink `json:"buildSource,omitempty"`
}

type releaseIdentityInput struct {
	ReleaseConfig              *ReleaseConfigReference `json:"releaseConfig,omitempty"`
	ContainerPolicy            string                  `json:"containerPolicy,omitempty"`
	Artifact                   string                  `json:"artifact"`
	Type                       string                  `json:"type"`
	Command                    string                  `json:"command,omitempty"`
	PublishPath                string                  `json:"publishPath,omitempty"`
	ExternalRegistryPullSecret string                  `json:"externalRegistryPullSecret,omitempty"`
	RegistryCredentialID       *string                 `json:"registryCredentialId,omitempty"`
	StartCommand               string                  `json:"startCommand,omitempty"`
	Port                       int32                   `json:"port"`
	PortMode                   string                  `json:"portMode,omitempty"`
	Env                        []EnvVar                `json:"env,omitempty"`
	EnvFromSecret              string                  `json:"envFromSecret,omitempty"`
	EnvFromSecrets             []string                `json:"envFromSecrets,omitempty"`
	FilesFromSecrets           []string                `json:"filesFromSecrets,omitempty"`
	HealthCheckPath            string                  `json:"healthCheckPath,omitempty"`
	MaxShutdownDelaySeconds    *int32                  `json:"maxShutdownDelaySeconds,omitempty"`
	CacheProfile               string                  `json:"cacheProfile,omitempty"`
	PreDeployCommand           string                  `json:"preDeployCommand,omitempty"`
	InitialDeployHook          string                  `json:"initialDeployHook,omitempty"`
	RestartedAt                string                  `json:"restartedAt,omitempty"`
	Tier                       string                  `json:"tier,omitempty"`
	Disk                       *releaseDiskIdentity    `json:"disk,omitempty"`
}

// releaseDiskIdentity is the part of a persistent disk that shapes the pod:
// whether there is one at all, and where it is mounted. Size is excluded on
// purpose — see the "Disk" entry in AppSpecIdentityClasses.
type releaseDiskIdentity struct {
	MountPath string `json:"mountPath"`
}

// Release identity versions. release-v2 encodes HealthCheckPath verbatim, so an
// empty path (TCP check) and "/" (HTTP GET /) are different releases, exactly as
// the probe projection and SpecRollsRelease already treat them.
// release-v1 folded empty into "/" (w2/m56), which made a TCP <-> HTTP-root
// switch roll pods under the old release generation and left its deploy row
// unadopted (w4/m191). A release-v1 status fingerprint is adopted once by
// adoptLegacyReleaseIdentity; it is never compared against a release-v2 one.
const (
	ReleaseIdentityVersion       = "release-v2"
	LegacyReleaseIdentityVersion = "release-v1"
)

// LegacyReleaseFingerprint is spec's release-v1 fingerprint, byte-for-byte what
// operators before w4/m191 stored in status.releaseFingerprint and in release
// records' SettingsFingerprint. Only legacy adoption reads it.
func LegacyReleaseFingerprint(spec AppSpec) string {
	if spec.HealthCheckPath == "" {
		spec.HealthCheckPath = "/"
	}
	_, release := ReleaseIdentityWith(spec, LegacyReleaseIdentityVersion, "")
	return release
}

// ReleaseIdentityWith is spec's artifact and release fingerprints, with
// cacheProfile among the release inputs, as operators from w5/m151 to w3/m486
// fingerprinted the edge-cache profile; "" leaves it out, as today.
func ReleaseIdentityWith(spec AppSpec, version, cacheProfile string) (artifact, release string) {
	artifact = identityFingerprint("artifact-v1", artifactIdentityOf(spec))
	return artifact, releaseFingerprintOf(spec, version, cacheProfile, artifact)
}

// artifactIdentityOf is the input of spec's artifact fingerprint.
func artifactIdentityOf(spec AppSpec) artifactIdentityInput {
	builder := EffectiveBuilder(spec)
	branch := spec.Branch
	if spec.Repo != "" && branch == "" {
		branch = DefaultBranch
	}

	artifactInput := artifactIdentityInput{
		Repo:                       spec.Repo,
		Image:                      spec.Image,
		RootDir:                    spec.RootDir,
		DockerfilePath:             spec.DockerfilePath,
		DockerContext:              spec.DockerContext,
		Branch:                     branch,
		BuildCommit:                spec.BuildCommit,
		ExternalRegistryPullSecret: spec.ExternalRegistryPullSecret,
		RegistryCredentialID:       spec.RegistryCredentialID,
		Runtime:                    spec.Runtime,
		BuildCommand:               spec.BuildCommand,
		Builder:                    builder,
		RestartedAt:                spec.RestartedAt,
		BuildSource:                spec.BuildSource,
	}
	// Native/buildpack builders bake the launch command into the image. Their
	// selected literal build env must also participate in the artifact identity;
	// BakedEnv applies the same native-vs-BP_/BPE_ filter as the build plane.
	// Dockerfile/prebuilt services apply these to the release pod below; a
	// Dockerfile build also passes them as build args, refreshed on a rebuild
	// request like the env Secrets (see the secret-files note below).
	// A prebuilt image that kept native settings (w4/m202) still lands here; that
	// only re-fingerprints it, since reusableArtifactImage runs spec.image unbuilt.
	if builder == BuilderNative || builder == BuilderBuildpack {
		artifactInput.StartCommand = spec.StartCommand
		artifactInput.BuildEnv = BakedEnv(builder, spec.Env)
		// Both the service's own Secret and the linked group Secrets enter the
		// native build's env bundle (w4/m93) and the kpack build's BP_/BPE_
		// projection (w1/121), so a direct edit to either list must produce a
		// fresh artifact, exactly like an API link's restartedAt bump does.
		artifactInput.RuntimeEnvSecret = spec.EnvFromSecret
		artifactInput.EnvFromSecrets = spec.EnvFromSecrets
	}
	// Only the native build bakes secret files into its artifact identity
	// (w4/m163). A Dockerfile build also reads the env Secrets and secret files
	// (build args and build secrets, w1/m178), but a new value reaches it only
	// on a rebuild request — spec.restartedAt, above — exactly as Render's
	// "Save, rebuild, and deploy" versus "Save and deploy" choice
	// (docs/render-artifacts/docker-build-env.md). Counting their Secret names
	// here would also change every existing Dockerfile App's fingerprint and
	// rebuild the whole fleet on the next operator upgrade.
	if builder == BuilderNative {
		artifactInput.FilesFromSecrets = spec.FilesFromSecrets
	}
	return artifactInput
}

// releaseFingerprintOf is the release identity of spec's release inputs run
// on the artifact the artifact fingerprint names. A native cron's command is
// operational from release-v2 on (CronCommandOperational,
// w10/m866): each run reads it, so editing it opens no release. A release-v1
// fingerprint keeps it, as the operators that stored one computed it.
func releaseFingerprintOf(spec AppSpec, version, cacheProfile, artifact string) string {
	if version == ReleaseIdentityVersion && CronCommandOperational(spec) {
		spec.Command = ""
	}
	return releaseInputsFingerprint(spec, version, cacheProfile, artifact)
}

// CommandReleaseFingerprint is the release-v2 fingerprint an operator before
// w10/m866 computed for spec, with a native cron's command in it, on the
// artifact built names: spec's own artifact when built is "".
func CommandReleaseFingerprint(spec AppSpec, built string) string {
	if built == "" {
		built = identityFingerprint("artifact-v1", artifactIdentityOf(spec))
	}
	return releaseInputsFingerprint(spec, ReleaseIdentityVersion, "", built)
}

// releaseInputsFingerprint fingerprints every release input spec carries.
func releaseInputsFingerprint(spec AppSpec, version, cacheProfile, artifact string) string {
	serviceType := spec.Type
	if serviceType == "" {
		serviceType = TypeWebService
	}
	port := spec.EffectivePort()
	return identityFingerprint(version, releaseIdentityInput{
		ReleaseConfig:              spec.ReleaseConfig,
		ContainerPolicy:            spec.ContainerPolicy,
		Artifact:                   artifact,
		Type:                       serviceType,
		Command:                    spec.Command,
		PublishPath:                spec.PublishPath,
		ExternalRegistryPullSecret: spec.ExternalRegistryPullSecret,
		RegistryCredentialID:       spec.RegistryCredentialID,
		StartCommand:               spec.StartCommand,
		Port:                       port,
		PortMode:                   spec.PortMode,
		Env:                        spec.Env,
		EnvFromSecret:              spec.EnvFromSecret,
		EnvFromSecrets:             spec.EnvFromSecrets,
		FilesFromSecrets:           spec.FilesFromSecrets,
		HealthCheckPath:            spec.HealthCheckPath,
		MaxShutdownDelaySeconds:    spec.MaxShutdownDelaySeconds,
		CacheProfile:               cacheProfile,
		PreDeployCommand:           spec.PreDeployCommand,
		InitialDeployHook:          spec.InitialDeployHook,
		RestartedAt:                spec.RestartedAt,
		Tier:                       spec.Tier,
		Disk:                       releaseDisk(spec.Disk),
	})
}

// ReleaseSettingsFingerprint is the release identity of spec's saved settings
// alone. It drops the inputs a deploy stamps on every trigger — the restart
// stamp, the resolved commit, the release-config selector and the per-deploy
// pull Secret name (the credential itself stays, via RegistryCredentialID) — so
// a redeploy of unchanged settings fingerprints the same as the release it
// would have replaced.
func ReleaseSettingsFingerprint(spec AppSpec) string {
	_, release := ReleaseIdentityWith(SettingsIdentitySpec(spec), ReleaseIdentityVersion, "")
	return release
}

// SettingsIdentitySpec is spec without what a deploy stamps on every trigger
// (ReleaseSettingsFingerprint).
func SettingsIdentitySpec(spec AppSpec) AppSpec {
	spec.RestartedAt, spec.BuildCommit, spec.ExternalRegistryPullSecret = "", "", ""
	spec.ReleaseConfig = nil
	return spec
}

// BuildSettingsIdentityVersion versions BuildSettingsFingerprint. The
// operator that introduced the field (w32/058) stored the whole artifact
// identity there, with an artifact-v1 prefix.
const BuildSettingsIdentityVersion = "build-v1"

// BuildSettingsFingerprint identifies the build settings of spec's saved
// settings (ReleaseSettingsFingerprint's spec): what a build dispatched from
// spec reads, the repository or image, branch, root directory, build command,
// Dockerfile and runtime. It leaves out the start command and environment a
// native build also bakes in, which a release applies when it starts the image
// and its settings fingerprint names: a rerun of the serving build runs the
// saved ones on it (w32/048), so they are not settings that build waits on
// (w32/060).
func BuildSettingsFingerprint(spec AppSpec) string {
	input := artifactIdentityOf(SettingsIdentitySpec(spec))
	input.StartCommand, input.BuildEnv, input.RuntimeEnvSecret = "", nil, ""
	input.EnvFromSecrets, input.FilesFromSecrets = nil, nil
	return identityFingerprint(BuildSettingsIdentityVersion, input)
}

// SelectedSettingsFingerprint is the settings fingerprint of a release that
// runs runtime's settings on an image another release built from the settings
// built names (its BuildSettingsFingerprint): a Restart or rollback, which
// runs its target's image and recorded settings with the saved plan and disk
// (render.com/docs/rollbacks), or an environment "Save and deploy" or group
// deploy, which reruns the serving build with the saved settings (w4/m180,
// w4/708). RecordedSettingsMatch then reads saved build settings that image
// was not built from as undeployed until the next deploy builds them, and the
// image's own put back as deployed (w32/058, w32/060).
func SelectedSettingsFingerprint(runtime AppSpec, built string) string {
	return releaseFingerprintOf(SettingsIdentitySpec(runtime), ReleaseIdentityVersion, "", built)
}

// RecordedSettingsMatch reports whether a release record's SettingsFingerprint
// identifies spec's saved settings: as a release built from them names them
// (ReleaseSettingsFingerprint), or as a release that runs them on their own
// build does (SelectedSettingsFingerprint). A release-v1 fingerprint cannot
// tell an empty health path from "/", so it matches only when the record's own
// path — which the record carries separately — equals spec's. An older record
// without a fingerprint cannot prove equality.
func RecordedSettingsMatch(rec ReleaseRecordSpec, spec AppSpec) bool {
	fp := rec.SettingsFingerprint
	if fp == ReleaseSettingsFingerprint(spec) || fp == SelectedSettingsFingerprint(spec, BuildSettingsFingerprint(spec)) ||
		CacheProfileFingerprint(fp, SettingsIdentitySpec(spec)) || commandSettingsFingerprint(fp, spec) ||
		emptyCredentialSettingsFingerprint(fp, spec) {
		return true
	}
	return rec.HealthCheckPath != nil && *rec.HealthCheckPath == spec.HealthCheckPath &&
		fp == LegacyReleaseFingerprint(SettingsIdentitySpec(spec))
}

// emptyCredentialSettingsFingerprint reports whether fp is the settings
// fingerprint an operator before w3-routine/256 recorded for a release that
// runs spec's saved settings on their own build, when spec binds the explicit
// empty registry credential: it projected that binding as none (nil), which
// fingerprints apart from "" though both pull anonymously.
func emptyCredentialSettingsFingerprint(fp string, spec AppSpec) bool {
	if spec.RegistryCredentialID == nil || *spec.RegistryCredentialID != "" {
		return false
	}
	built := BuildSettingsFingerprint(spec)
	spec.RegistryCredentialID = nil
	return fp == SelectedSettingsFingerprint(spec, built)
}

// commandSettingsFingerprint reports whether fp is a settings fingerprint an
// operator before w10/m866 recorded for spec's saved settings, a native cron's
// command in it: as a release built from them names them, or as one that runs
// them on their own build does. Only a saved command can have been in it.
func commandSettingsFingerprint(fp string, spec AppSpec) bool {
	if spec.Command == "" || !CronCommandOperational(spec) {
		return false
	}
	settings := SettingsIdentitySpec(spec)
	return fp == CommandReleaseFingerprint(settings, "") || fp == CommandReleaseFingerprint(settings, BuildSettingsFingerprint(spec))
}

func releaseDisk(disk *DiskSpec) *releaseDiskIdentity {
	if disk == nil {
		return nil
	}
	return &releaseDiskIdentity{MountPath: disk.MountPath}
}

func identityFingerprint(version string, value any) string {
	b, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("marshal %s identity: %v", version, err))
	}
	sum := sha256.Sum256(b)
	return version + ":" + hex.EncodeToString(sum[:])
}

// CacheProfileFingerprint reports whether fp is the release-v2 fingerprint an
// operator before w3/m486 computed for spec's release inputs under some
// edge-cache profile. That profile was release identity from w5/m151 until
// w3/m486 made it operational, so such a fingerprint names the same release as
// spec's own, whatever profile spec saves now. An empty profile was never in
// the input, so only the CRD's three values are tried.
func CacheProfileFingerprint(fp string, spec AppSpec) bool {
	for _, profile := range []string{CacheProfileNone, CacheProfileStatic, CacheProfileAll} {
		if _, release := ReleaseIdentityWith(spec, ReleaseIdentityVersion, profile); fp == release {
			return true
		}
	}
	return false
}
