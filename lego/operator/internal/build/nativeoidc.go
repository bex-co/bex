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
	"fmt"
	"regexp"
	"slices"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Managed OIDC at build time (docs/ADR116-managed-oidc.md D12, w2/m480).
// Both native and Dockerfile builds snapshot credentials into private scratch
// space and supply them to BuildKit through secret inputs. Native builds
// generate the mounts and SDK file environment for the build command.
// Dockerfile builds expose the documented IDs and let the Dockerfile pick each
// mount and SDK file environment (render.com/docs/docker-secrets).

const (
	// managedOIDCVolume is the build Pod's volume of the build token Secret.
	managedOIDCVolume       = "managed-oidc"
	managedOIDCPrepareMount = "/managed-oidc"
	managedOIDCFilesEnv     = "BEX_MANAGED_OIDC_FILES"
	// nativeOIDCDir is the preparer's snapshot of the files, beside the
	// generated Dockerfile.
	nativeOIDCDir = "/native/oidc"
	dockerOIDCDir = dockerBuildInputsMount + "/oidc"
)

// nativeOIDCFileEnvPattern is a shell variable name: each provider's file
// variable is written into the env loader as `export NAME=path`.
var nativeOIDCFileEnvPattern = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// buildManagedOIDC is the set of credential files available to a service build.
func buildManagedOIDC(o Options) []appv1alpha1.ManagedOIDCProvider {
	if o.ManagedOIDCSecret == "" || o.BuildOnly || o.Builder == BuilderBuildpack {
		return nil
	}
	return o.ManagedOIDC
}

// managedOIDCFiles is the Secret keys, each also its file name, that o's
// providers read, in provider order.
func managedOIDCFiles(o Options) []string {
	var files []string
	for _, p := range buildManagedOIDC(o) {
		files = append(files, p.Files()...)
	}
	return files
}

// nativeOIDCSecretID is the BuildKit secret id carrying file. File names are
// the platform's own (ManagedOIDCProviders), in the Secret-key charset.
func nativeOIDCSecretID(file string) string { return "bex-oidc-" + file }

// validateManagedOIDC checks that a Secret and its providers come
// together and that every name spliced into the Dockerfile, the buildctl
// arguments and the loader is one the build can carry unquoted.
func validateManagedOIDC(o Options) error {
	if (o.ManagedOIDCSecret == "") != (len(o.ManagedOIDC) == 0) {
		return fmt.Errorf("build: Managed OIDC needs both a Secret and its providers")
	}
	for _, p := range o.ManagedOIDC {
		if !nativeOIDCFileEnvPattern.MatchString(p.FileEnv) {
			return fmt.Errorf("build: invalid Managed OIDC file variable %q", p.FileEnv)
		}
		for _, f := range p.Files() {
			if !validNativeFileName(f) {
				return fmt.Errorf("build: invalid Managed OIDC file name %q", f)
			}
		}
	}
	return nil
}

// nativeOIDCMounts is the authored build RUN's secret mount flags, one per
// file at its runtime path. required=true makes a missing transport fail the
// build instead of running the command without its token.
func nativeOIDCMounts(o Options) string {
	var flags strings.Builder
	for _, f := range managedOIDCFiles(o) {
		fmt.Fprintf(&flags, " --mount=type=secret,id=%s,target=%s/%s,required=true",
			nativeOIDCSecretID(f), appv1alpha1.ManagedOIDCMountPath, f)
	}
	return flags.String()
}

// nativeOIDCExports is the env loader's lines that set each provider's file
// variable, after the service's own values.
func nativeOIDCExports(o Options) string {
	var lines strings.Builder
	for _, p := range buildManagedOIDC(o) {
		fmt.Fprintf(&lines, "export %s=%s\n", p.FileEnv, p.FileEnvPath())
	}
	return lines.String()
}

// managedOIDCSecretArgs is buildctl's --secret flags for the
// snapshot of the files.
func managedOIDCSecretArgs(o Options) []string {
	files := managedOIDCFiles(o)
	args := make([]string, 0, 2*len(files))
	for _, f := range files {
		id, dir := f, dockerOIDCDir
		if o.Builder == BuilderNative {
			id, dir = nativeOIDCSecretID(f), nativeOIDCDir
		}
		args = append(args, "--secret", "id="+id+",src="+dir+"/"+f)
	}
	return args
}

// buildOIDCVolume is the build token Secret's volume, listing each file so
// the container does not start before every token exists: the operator copies
// the tokens next to the Job only once bex-api has minted them for this
// build. nil without providers.
func buildOIDCVolume(o Options) *corev1.Volume {
	files := managedOIDCFiles(o)
	if len(files) == 0 {
		return nil
	}
	items := make([]corev1.KeyToPath, 0, len(files))
	for _, f := range files {
		items = append(items, corev1.KeyToPath{Key: f, Path: f})
	}
	volume := secretVolume(managedOIDCVolume, o.ManagedOIDCSecret)
	volume.Secret.Items = items
	return &volume
}

func mountBuildOIDC(c *corev1.Container, files []string) {
	c.Env = append(c.Env, corev1.EnvVar{Name: managedOIDCFilesEnv, Value: execution.KubernetesLiteral(strings.Join(files, "\n"))})
	c.VolumeMounts = append(c.VolumeMounts, corev1.VolumeMount{Name: managedOIDCVolume, MountPath: managedOIDCPrepareMount, ReadOnly: true})
}

// snapshotBuildOIDC fixes the file contents for one build attempt, even if the
// Secret rotates while BuildKit is using them. Scratch stays outside the source.
func snapshotBuildOIDC(dir string) string {
	return `
(
umask 077
mkdir -p ` + dir + `
# Names are the platform's own, in the Secret-key charset.
for name in $` + managedOIDCFilesEnv + `; do
  cp "` + managedOIDCPrepareMount + `/$name" "` + dir + `/$name"
done
)
`
}

// SpentManagedOIDC reports that pod, one attempt of a build, read the build's
// Managed OIDC files and failed (w41/021): a container that snapshots them
// (mountBuildOIDC) started, so the attempt may have exchanged them, and a
// relying party that checks jti refuses them to the attempt after it. An
// attempt that failed before that container started read nothing, and the
// next one may read the same files.
func SpentManagedOIDC(pod *corev1.Pod) bool {
	if pod.Status.Phase != corev1.PodFailed {
		return false
	}
	readers := map[string]bool{}
	for _, containers := range [][]corev1.Container{pod.Spec.InitContainers, pod.Spec.Containers} {
		for _, c := range containers {
			if slices.ContainsFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == managedOIDCVolume }) {
				readers[c.Name] = true
			}
		}
	}
	for _, statuses := range [][]corev1.ContainerStatus{pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses} {
		for _, s := range statuses {
			if readers[s.Name] && (s.State.Running != nil || s.State.Terminated != nil || s.LastTerminationState.Terminated != nil) {
				return true
			}
		}
	}
	return false
}

// spentManagedOIDCAttempts is how many of job's attempts spent the build's
// Managed OIDC files (SpentManagedOIDC) while the Job will start another; 0
// once it will not (FailureTarget), so a build that ends there gets no tokens
// signed for an attempt that never comes.
func spentManagedOIDCAttempts(job *batchv1.Job, pods []corev1.Pod) int32 {
	if execution.JobHasCondition(job, batchv1.JobFailureTarget) {
		return 0
	}
	var spent int32
	for i := range pods {
		if SpentManagedOIDC(&pods[i]) {
			spent++
		}
	}
	return spent
}
