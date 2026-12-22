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

package publish

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

const testVariantsImage = "ghcr.io/bex-co/bex@sha256:0000000000000000000000000000000000000000000000000000000000000000"

// variantsJob is the publish Job of o with the variants step.
func variantsJob(o Options) corev1.PodSpec {
	o.VariantsImage = testVariantsImage
	return PublishJob(o).Spec.Template.Spec
}

// Every source mode stages the site, then runs the variants step from bex's
// own image over it, then uploads: the step reads the staged site and writes
// only its own volume.
func TestEverySourceModeRunsTheVariantsStepAfterStaging(t *testing.T) {
	clone := testOptions()
	clone.Image, clone.Repo = "", "https://github.com/bex-co/site"
	for name, o := range map[string]Options{"extract": testOptions(), "clone": clone, "fetch": retainedOptions()} {
		t.Run(name, func(t *testing.T) {
			pod := variantsJob(o)
			if len(pod.InitContainers) != 2 || pod.InitContainers[0].Name != name || pod.InitContainers[1].Name != variantsStep {
				t.Fatalf("init containers = %v, want %s then %s", containerNames(pod.InitContainers), name, variantsStep)
			}
			step := pod.InitContainers[1]
			if step.Image != testVariantsImage || step.Command[0] != VariantsBinary {
				t.Errorf("variants step runs %s %v, want bex's image's %s", step.Image, step.Command, VariantsBinary)
			}
			mounts := map[string]corev1.VolumeMount{}
			for _, m := range step.VolumeMounts {
				mounts[m.Name] = m
			}
			if out := mounts[outVolume]; out.MountPath != outMount || !out.ReadOnly {
				t.Errorf("variants step mounts the site as %+v, want %s read-only", out, outMount)
			}
			if v := mounts[variantsVolume]; v.MountPath != variantsMount || v.ReadOnly || len(mounts) != 2 {
				t.Errorf("variants step mounts %+v, want only its own volume writable", mounts)
			}
			if len(step.EnvFrom) != 0 || len(step.Env) != 0 {
				t.Error("the variants step must hold no credential")
			}
			sc := step.SecurityContext
			if sc == nil || sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation || sc.Capabilities == nil ||
				!slices.Equal(sc.Capabilities.Drop, []corev1.Capability{"ALL"}) || len(sc.Capabilities.Add) != 0 ||
				sc.ReadOnlyRootFilesystem == nil || !*sc.ReadOnlyRootFilesystem {
				t.Errorf("variants step security context = %+v, want no escalation, every capability dropped, a read-only root", sc)
			}
			args := strings.Join(step.Command, " ")
			for _, want := range []string{
				"-site " + outMount, "-out " + variantsTree, "-staging " + variantsStaging,
				"-max-bytes " + strconv.Itoa(variantsMaxBytes), "-max-duration " + variantsTimeout.String(),
			} {
				if !strings.Contains(args, want) {
					t.Errorf("variants step command %q lacks %q", args, want)
				}
			}
			upload := pod.Containers[0]
			if got := envOf(upload)["VARIANTS_URI"]; !strings.HasSuffix(got, ".encoded/") || !strings.HasPrefix(got, "s3://bex-static/mysite/rev-") {
				t.Errorf("upload VARIANTS_URI = %q, want the revision's variant prefix", got)
			}
		})
	}
}

// The step's footprint is bounded: its own emptyDir holds its byte budget
// with room to spare, the upload container's ephemeral-storage limit grows by
// that volume so a site that fits today still fits beside its variants, and
// the Job's deadline grows by the step's time budget.
func TestTheVariantsStepIsBoundedInSpaceAndTime(t *testing.T) {
	plain := PublishJob(testOptions())
	o := testOptions()
	o.VariantsImage = testVariantsImage
	job := PublishJob(o)
	pod := job.Spec.Template.Spec
	var volume *corev1.EmptyDirVolumeSource
	for _, v := range pod.Volumes {
		if v.Name == variantsVolume {
			volume = v.EmptyDir
		}
	}
	if volume == nil || volume.SizeLimit == nil || volume.SizeLimit.Value() < variantsMaxBytes+32<<20 {
		t.Fatalf("variants volume = %+v, want an emptyDir bounded above the %d-byte budget", volume, variantsMaxBytes)
	}
	before := plain.Spec.Template.Spec.Containers[0].Resources.Limits[corev1.ResourceEphemeralStorage]
	after := pod.Containers[0].Resources.Limits[corev1.ResourceEphemeralStorage]
	before.Add(*volume.SizeLimit)
	if after.Cmp(before) != 0 {
		t.Errorf("upload ephemeral-storage limit = %s, want %s (the site's limit plus the variants volume)", after.String(), before.String())
	}
	if got := modestResources().Limits[corev1.ResourceEphemeralStorage]; got.Cmp(resource.MustParse(publishEphemeralLimit)) != 0 {
		t.Errorf("growing the upload's limit changed the shared limit to %s", got.String())
	}
	wantDeadline := *plain.Spec.ActiveDeadlineSeconds + int64(variantsTimeout/time.Second)
	if got := *job.Spec.ActiveDeadlineSeconds; got != wantDeadline {
		t.Errorf("deadline = %ds, want %ds", got, wantDeadline)
	}
}

// Without bex's image the Job is exactly what it was before the step.
func TestNoVariantsImageLeavesThePublishJobAsItWas(t *testing.T) {
	pod := PublishJob(testOptions()).Spec.Template.Spec
	if len(pod.InitContainers) != 1 || len(pod.Volumes) != 1 || pod.Containers[0].Command != nil || pod.Containers[0].Args[0] != "s3" {
		t.Fatalf("a Job without VariantsImage = init %v, volumes %d, args %v", containerNames(pod.InitContainers), len(pod.Volumes), pod.Containers[0].Args)
	}
}

// The step keeps the bex-build Job admission shape (deploy/gitops/base/
// operator-workload-admission.yaml): emptyDir volumes only, no escalation, no
// added capability.
func TestTheVariantsStepSatisfiesTheBuildJobShapePolicy(t *testing.T) {
	pod := variantsJob(testOptions())
	for _, v := range pod.Volumes {
		if v.EmptyDir == nil {
			t.Errorf("volume %q is not an emptyDir", v.Name)
		}
	}
	if pod.HostUsers == nil || *pod.HostUsers || pod.SecurityContext == nil || pod.SecurityContext.SeccompProfile == nil {
		t.Error("the publish pod lost its user namespace or RuntimeDefault seccomp")
	}
	for _, c := range append(slices.Clone(pod.InitContainers), pod.Containers...) {
		if sc := c.SecurityContext; sc != nil && (sc.Privileged != nil && *sc.Privileged ||
			sc.AllowPrivilegeEscalation != nil && *sc.AllowPrivilegeEscalation || sc.Capabilities != nil && len(sc.Capabilities.Add) > 0) {
			t.Errorf("container %q is privileged, escalates or adds capabilities", c.Name)
		}
	}
}

// A variants step that dies (OOM, a node problem) names its step, as a
// platform fault.
func TestAFailedVariantsStepNamesItself(t *testing.T) {
	obs := failedPublishObservation(t, variantsStep, 137, "")
	if obs.UserError || !strings.Contains(obs.Message, "compressed copies") || !strings.Contains(obs.Message, "platform fault") {
		t.Errorf("variants failure = %+v, want a named platform fault", obs)
	}
}

// The aws calls runUpload's fake CLI can fail.
const (
	failNothing  = ""
	failVariants = "variants"
	failRemoval  = "removal"
)

// runUpload executes the upload container's own script against a fake aws
// CLI that logs each call and fails the one named by fail. It returns the
// logged calls and the exit code.
func runUpload(t *testing.T, fail string) ([]string, int) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	dir := t.TempDir()
	bin, calls := filepath.Join(dir, "bin"), filepath.Join(dir, "calls")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\necho \"$*\" >> \"$CALLS\"\n"
	switch fail {
	case failVariants:
		stub += "case \"$4\" in *.encoded/) echo 'upload failed' >&2; exit 1;; esac\n"
	case failRemoval:
		stub += "case \"$2\" in rm) echo 'delete failed' >&2; exit 1;; esac\n"
	}
	stub += "exit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "aws"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	upload := variantsJob(testOptions()).Containers[0]
	cmd := exec.Command(upload.Command[0], append(upload.Command[1:], upload.Args...)...)
	cmd.Env = []string{"PATH=" + bin + ":" + os.Getenv("PATH"), "CALLS=" + calls}
	for name, value := range envOf(upload) {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	logged, _ := os.ReadFile(calls)
	return strings.Split(strings.TrimSpace(string(logged)), "\n"), code
}

// The upload removes the revision's manifest, then syncs the site to the
// revision, then the variants and the new manifest beside it, both with
// --delete and neither following a symlink; the removal and the variants
// sync print only errors, and the sync stores no guessed type.
func TestTheUploadSyncsTheSiteThenItsVariants(t *testing.T) {
	calls, code := runUpload(t, failNothing)
	if code != 0 || len(calls) != 3 {
		t.Fatalf("upload = %d calls %q, exit %d; want the removal, two syncs and success", len(calls), calls, code)
	}
	if want := "s3 rm s3://bex-static/mysite/rev-3.encoded/manifest.gz --endpoint-url https://s3.eu-central-2.wasabisys.com --only-show-errors"; calls[0] != want {
		t.Errorf("first call = %q, want the manifest's removal %q", calls[0], want)
	}
	if want := "s3 sync /out s3://bex-static/mysite/rev-3/ --endpoint-url https://s3.eu-central-2.wasabisys.com --no-follow-symlinks --delete"; calls[1] != want {
		t.Errorf("site sync = %q, want %q", calls[1], want)
	}
	if want := "s3 sync " + variantsTree + " s3://bex-static/mysite/rev-3.encoded/ --endpoint-url https://s3.eu-central-2.wasabisys.com --no-follow-symlinks --delete --no-guess-mime-type --only-show-errors"; calls[2] != want {
		t.Errorf("variants sync = %q, want %q", calls[2], want)
	}
}

// A failure to store the variants leaves the site published: its files are
// served identity, and the revision has no manifest an earlier attempt
// stored, which the removal took away first.
func TestAFailedVariantsUploadStillPublishesTheSite(t *testing.T) {
	calls, code := runUpload(t, failVariants)
	if code != 0 || len(calls) != 3 {
		t.Fatalf("upload with a failing variants sync = %d calls, exit %d; want all three tried and success", len(calls), code)
	}
}

// A manifest that cannot be removed fails the attempt before the site is
// synced, so no manifest of an earlier attempt's files describes this one's:
// the Job tries again.
func TestAFailedManifestRemovalFailsTheAttempt(t *testing.T) {
	calls, code := runUpload(t, failRemoval)
	if code == 0 || len(calls) != 1 {
		t.Fatalf("upload with a failing removal = %d calls %q, exit %d; want it to stop there and fail", len(calls), calls, code)
	}
}

func containerNames(cs []corev1.Container) []string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, c.Name)
	}
	return names
}

func envOf(c corev1.Container) map[string]string {
	env := map[string]string{}
	for _, e := range c.Env {
		env[e.Name] = e.Value
	}
	return env
}
