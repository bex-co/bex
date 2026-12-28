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

package build

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// kpack_source.go is w41/m14. A buildpack build's source comes from the build
// clone, as a native, static or Dockerfile build's does, so its Git LFS files
// arrive with their content and its submodules with their files.
//
// kpack v0.18.0 fetches a source.git URL with go-git v5.16.4, which runs no
// smudge filter (an LFS file arrives as its pointer text), and a kpack Image
// that sets no initializeSubmodules leaves every submodule empty; both were
// seen on kind (w41/m14/t001). kpack also builds from an image in a registry
// (source.registry): its build-init extracts the image's layers into the app
// directory. So a buildpack build runs a source Job first: the build clone,
// unchanged, then a step that writes the checkout's root directory as a
// one-layer image, then a push of it to the App's own repository. The kpack
// Image names that image by digest, so kpack reads no Git and holds no clone
// token.
//
// The source Job is the build's Job: it takes the name and labels a BuildKit
// build Job of the same release would (JobName, buildJobLabels), so the build
// pod's network policy, the release's cancel and stop, the build log's
// attribution, the active-build gate and the build-minute meter all treat it
// as the build it is, and the kpack Build that follows is the rest of it.

const (
	// sourcePackPhase writes the checkout's root directory as an OCI image
	// layout. It runs with no credential.
	sourcePackPhase = "source-pack"
	// sourcePushPhase pushes the layout to the App's repository and reports
	// its digest as the container's termination message.
	sourcePushPhase = "source-push"

	sourceImageVolume = "source-image"
	sourceImageMount  = "/source-image"
	sourceLayoutDir   = sourceImageMount + "/oci"
	// sourceDigestFile is where skopeo writes the pushed manifest's digest,
	// private to the push container.
	sourceDigestFile = "/tmp/bex-source-digest"
)

// kpackSourceRef is the tag a buildpack build's source image takes in the
// App's repository, on the host the build Job pushes to. Its prefix has a
// retention rule of its own (registry.SourceTagPrefix), so a source tag never
// takes a build's place among the tags a rollback reaches.
func (o Options) kpackSourceRef() string {
	return fmt.Sprintf("%s/%s:%s%s", o.Registry, o.RepoPath(), registry.SourceTagPrefix, cmp.Or(o.Revision, defaultRevision))
}

// kpackSourceImage is the source image as kpack reads it: by digest, on the
// HTTP-only in-cluster alias kpack pushes and reads its cache through
// (Options.KpackRegistry), where the kpack Image's service account holds the
// registry credential.
func (o Options) kpackSourceImage(digest string) string {
	return o.kpackRegistry() + "/" + o.RepoPath() + "@" + digest
}

// sourcePack writes the root directory of the checkout at /source, the whole
// checkout when the App has none, as a one-layer OCI image layout,
// gzip-compressed, for the push beside it.
//
// The root directory is the layer's own root, so kpack extracts it into the
// root of the volume it mounts at /workspace, which the build pod's fsGroup
// makes writable for the app's group. As a directory inside the layer it would
// be one ExtractTar creates under its umask, and an app that writes beside its
// source, as NGINX does, would exit at start (w9-routine/186).
//
// kpack's registry fetch extracts only a layer's directories and regular
// files (pkg/archive ExtractTar in v0.18.0): a symbolic link would vanish
// from the build's source, where a git checkout keeps it. So each link the
// checkout holds outside .git becomes a copy of what it points to in the
// repository, the target resolved from the link's own place as git would
// resolve it. A link to a directory is copied once the directory holds no
// link itself, so a nested link is resolved from where it was committed; a
// link that points outside the repository or nowhere, or that only leads back
// into itself, is left out, as kpack would leave it. The build log says how
// many of each, never a path, which is the tenant's text. The whole checkout's
// links are settled before the root directory is packed, so one that leads out
// of the root directory into the repository still finds its target.
//
// The clone step refused a root directory that is missing or a link out of the
// repository (sourcePathChecks). One that is a link inside it is read before
// the links are settled, as every other builder reads it.
//
// A whole checkout's layer keeps .git, as the build clone left it
// (checkoutGit): Paketo's git buildpack reads the commit from it, as it read
// go-git's. A root directory's layer holds only that directory.
const sourcePack = `set -eu
cd "$BEX_ROOT_DIR_PATH"
bex_app="$(pwd -P)"
cd /source
bex_root="$(pwd -P)"
bex_links() { find . -path ./.git -prune -o -type l -exec printf x \; | wc -c | tr -d ' '; }
bex_copied=0
bex_left=0
bex_pending="$(bex_links)"
while [ "$bex_pending" -gt 0 ]; do
  find . -path ./.git -prune -o -type l -exec sh -eu -c '
    root=$1
    shift
    for link; do
      [ -L "$link" ] || continue
      target="$(readlink -f "$link" 2>/dev/null)" || target=
      case "$target" in
        "$root"/*) ;;
        *) rm -f "$link"; echo left; continue ;;
      esac
      if [ -f "$target" ]; then
        rm -f "$link"
        cp -p "$target" "$link"
        echo copied
      elif [ -d "$target" ]; then
        case "$(cd "$(dirname "$link")" && pwd -P)/" in
          "$target"/*) rm -f "$link"; echo left; continue ;;
        esac
        [ -z "$(find "$target" -type l | head -n 1)" ] || continue
        rm -f "$link"
        cp -Rp "$target" "$link"
        echo copied
      else
        rm -f "$link"
        echo left
      fi
    done
  ' sh "$bex_root" {} + > /tmp/bex-links
  bex_copied=$((bex_copied + $(grep -c '^copied$' /tmp/bex-links || :)))
  bex_left=$((bex_left + $(grep -c '^left$' /tmp/bex-links || :)))
  bex_now="$(bex_links)"
  if [ "$bex_now" -ge "$bex_pending" ]; then
    find . -path ./.git -prune -o -type l -exec rm -f {} +
    bex_left=$((bex_left + bex_now))
    break
  fi
  bex_pending="$bex_now"
done
[ "$bex_copied" -eq 0 ] || echo "==> The buildpack builder keeps no symbolic links: $bex_copied became copies of the files they point to"
[ "$bex_left" -eq 0 ] || echo "==> $bex_left symbolic links point outside the repository or nowhere, so the buildpack build leaves them out"
bex_layout=` + sourceLayoutDir + `
mkdir -p "$bex_layout/blobs/sha256"
bex_blob() {
  bex_digest="$(sha256sum "$1" | cut -d ' ' -f 1)"
  bex_size="$(wc -c < "$1" | tr -d ' ')"
  mv "$1" "$bex_layout/blobs/sha256/$bex_digest"
}
tar -C "$bex_app" -cf - . | gzip -1n > "$bex_layout/layer"
bex_diff="$(gzip -dc "$bex_layout/layer" | sha256sum | cut -d ' ' -f 1)"
bex_blob "$bex_layout/layer"
bex_layer="\"mediaType\":\"application/vnd.oci.image.layer.v1.tar+gzip\",\"digest\":\"sha256:$bex_digest\",\"size\":$bex_size"
printf '{"architecture":"amd64","os":"linux","config":{},"rootfs":{"type":"layers","diff_ids":["sha256:%s"]}}' "$bex_diff" > "$bex_layout/config"
bex_blob "$bex_layout/config"
bex_config="\"mediaType\":\"application/vnd.oci.image.config.v1+json\",\"digest\":\"sha256:$bex_digest\",\"size\":$bex_size"
printf '{"schemaVersion":2,"mediaType":"application/vnd.oci.image.manifest.v1+json","config":{%s},"layers":[{%s}]}' "$bex_config" "$bex_layer" > "$bex_layout/manifest"
bex_blob "$bex_layout/manifest"
printf '{"schemaVersion":2,"manifests":[{"mediaType":"application/vnd.oci.image.manifest.v1+json","digest":"sha256:%s","size":%s}]}' "$bex_digest" "$bex_size" > "$bex_layout/index.json"
printf '{"imageLayoutVersion":"1.0.0"}' > "$bex_layout/oci-layout"
`

// sourcePush pushes the layout and leaves the manifest's digest as the
// container's termination message, where kpackSourceDigest reads it. skopeo's
// own records stay out of the build log (bex_skopeo, w8/286).
var sourcePush = skopeoQuiet + `bex_skopeo "$@" >/dev/null || { bex_failed=$?; echo '==> Uploading the source failed' >&2; exit $bex_failed; }
cat ` + sourceDigestFile + ` > /dev/termination-log
`

// kpackSourceJob is a buildpack build's source Job for o: the build clone,
// the pack step and the push, with the build Job's name, labels, placement,
// hardening, bounds and retry policy.
func kpackSourceJob(o Options) *batchv1.Job {
	gitImage := cmp.Or(o.GitImage, defaultGitImage)
	pushImage := cmp.Or(o.PushImage, defaultPushImage)

	clone := buildCloneContainer(o, gitImage)
	pack := corev1.Container{
		Name:    sourcePackPhase,
		Image:   gitImage,
		Command: []string{"sh", "-c", sourcePack},
		Env:     []corev1.EnvVar{{Name: "BEX_ROOT_DIR_PATH", Value: execution.KubernetesLiteral(boundedSourceDir(o.RootDir))}},
		VolumeMounts: []corev1.VolumeMount{
			{Name: sourceVolume, MountPath: sourceMount},
			{Name: sourceImageVolume, MountPath: sourceImageMount},
		},
		SecurityContext: execution.RestrictedContainerSecurityContext(),
		Resources:       sourceStepResources(),
	}
	push := corev1.Container{
		Name:    sourcePushPhase,
		Image:   pushImage,
		Command: []string{"sh", "-c", sourcePush, sourcePushPhase},
		// Whole-blob retry, as the build Job's push (docs/ADR060 D4).
		Args: skopeoCopyArgs(o, "oci:"+sourceLayoutDir, "docker://"+o.kpackSourceRef(),
			"--retry-times", "3", "--digestfile", sourceDigestFile),
		VolumeMounts:    []corev1.VolumeMount{{Name: sourceImageVolume, MountPath: sourceImageMount, ReadOnly: true}},
		SecurityContext: execution.RestrictedContainerSecurityContext(),
		Resources:       pushPhaseResources(),
	}
	mountRegistryCred(&push, "push-registry-cred", o.PushSecret)

	volumes := []corev1.Volume{emptyDirVolume(sourceVolume), emptyDirVolume("output"), emptyDirVolume(sourceImageVolume)}
	if o.PushSecret != "" {
		volumes = append(volumes, secretVolume("push-registry-cred", o.PushSecret))
	}
	podSpec := corev1.PodSpec{
		EnableServiceLinks:            new(false),
		RestartPolicy:                 corev1.RestartPolicyNever,
		TerminationGracePeriodSeconds: new(int64(stopGraceSeconds)),
		InitContainers:                []corev1.Container{clone, pack},
		Containers:                    []corev1.Container{push},
		DNSConfig:                     appNamespaceDNS(o),
		Volumes:                       volumes,
	}
	execution.HardenPod(&podSpec)
	execution.TolerateBuildPool(&podSpec)
	podSpec.SecurityContext.FSGroup = new(int64(0))
	captureFailureTail(&podSpec)
	endPhasesOnStop(&podSpec)

	deadline := int64(BuildTimeout / time.Second)
	backoff := int32(2)
	ttl := int32(3600)
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      JobName(o.Name, o.Revision),
			Namespace: o.Namespace,
			Labels:    buildJobLabels(o),
		},
		Spec: batchv1.JobSpec{
			BackoffLimit: &backoff,
			// Only the build clone runs on tenant input: its tenant refusals
			// fail the Job at once, and a disruption is not an attempt.
			PodFailurePolicy:        clonePodFailurePolicy(),
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: buildJobLabels(o)},
				Spec:       podSpec,
			},
		},
	}
}

// kpackSourceDigest is the source image's digest, read off the push's
// termination message on a pod where it exited 0, and how many pods the Job
// has. The digest is "" while no pod reports one yet, or any longer.
func kpackSourceDigest(ctx context.Context, o Options, jobName string) (string, int, error) {
	pods, err := listJobPods(ctx, o.Client, o.Namespace, jobName)
	if err != nil {
		return "", 0, err
	}
	for i := range pods {
		for _, cs := range pods[i].Status.ContainerStatuses {
			t := cs.State.Terminated
			if cs.Name != sourcePushPhase || t == nil || t.ExitCode != 0 {
				continue
			}
			digest := strings.TrimSpace(t.Message)
			if !registry.IsDigest(digest) {
				return "", len(pods), fmt.Errorf("the source push of pod %s reported %q, not a digest", pods[i].Name, execution.FailureTail(digest))
			}
			return digest, len(pods), nil
		}
	}
	return "", len(pods), nil
}
