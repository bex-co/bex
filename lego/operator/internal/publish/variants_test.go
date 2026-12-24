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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

const testHelperImage = "ghcr.io/bex-co/bex@sha256:0000000000000000000000000000000000000000000000000000000000000000"

// variantsJob is the publish Job of o with the variants step.
func variantsJob(o Options) corev1.PodSpec {
	o.HelperImage = testHelperImage
	return PublishJob(o).Spec.Template.Spec
}

// Every staging source mode stages the site, then runs the variants step from
// bex's own image over it beside the upload, not before it: the kubelet
// starts a pod's next step about a second after the one before it ends
// (w37/045). The step reads the staged site and writes only its own volume,
// and starts first. The upload waits on the lock the step holds while it
// runs. A retained copy stages nothing (restorePod).
func TestEverySourceModeRunsTheVariantsStepBesideTheUpload(t *testing.T) {
	clone := testOptions()
	clone.Image, clone.Repo = "", "https://github.com/bex-co/site"
	for name, o := range map[string]Options{"extract": testOptions(), "clone": clone} {
		t.Run(name, func(t *testing.T) {
			pod := variantsJob(o)
			if len(pod.InitContainers) != 1 || pod.InitContainers[0].Name != name {
				t.Fatalf("init containers = %v, want %s alone", containerNames(pod.InitContainers), name)
			}
			if got := containerNames(pod.Containers); !slices.Equal(got, []string{variantsStep, "upload"}) {
				t.Fatalf("containers = %v, want %s, then upload", got, variantsStep)
			}
			step := pod.Containers[0]
			if step.Image != testHelperImage || step.Command[0] != VariantsBinary {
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
				"-site " + outMount, "-out " + variantsTree, "-staging " + variantsStaging, "-running " + variantsRunning, "-prefix mysite/rev-3/",
				"-max-bytes " + strconv.Itoa(variantsMaxBytes), "-max-duration " + variantsTimeout.String(),
			} {
				if !strings.Contains(args, want) {
					t.Errorf("variants step command %q lacks %q", args, want)
				}
			}
			if strings.HasPrefix(variantsRunning, variantsTree+"/") || strings.HasPrefix(variantsRunning, variantsStaging+"/") {
				t.Errorf("the step's lock %s must sit outside the tree the upload stores", variantsRunning)
			}
			upload := pod.Containers[1]
			if want := []string{PublishBinary, "upload", "-endpoint", o.Store.Endpoint, "-bucket", "bex-static",
				"-prefix", "mysite/rev-3/", "-site", outMount, "-variants", variantsTree, "-variants-running", variantsRunning,
				"-termination-log", "/dev/termination-log"}; upload.Image != testHelperImage ||
				!slices.Equal(upload.Command, want) || len(upload.Args) != 0 {
				t.Errorf("upload runs %s %q %q, want bex's image's %q", upload.Image, upload.Command, upload.Args, want)
			}
		})
	}
}

// The upload's report of what it left out (identity.UnpublishedReport) fits
// its termination message whole: the kubelet keeps 4 KiB of one container's
// and 12 KiB of a pod's, split evenly among its containers, and cuts the
// rest, so a step added to the pod would cut the report's closing count.
func TestTheUploadsReportFitsItsTerminationMessage(t *testing.T) {
	clone := testOptions()
	clone.Image, clone.Repo = "", "https://github.com/bex-co/site"
	for name, o := range map[string]Options{"extract": testOptions(), "clone": clone} {
		pod := variantsJob(o)
		steps := len(pod.InitContainers) + len(pod.Containers)
		if share := min(4<<10, (12<<10)/steps); identity.MaxUnpublishedReportBytes > share {
			t.Errorf("%s: the report holds %d bytes, but the kubelet keeps %d of each of the pod's %d containers' messages",
				name, identity.MaxUnpublishedReportBytes, share, steps)
		}
	}
}

// The step's footprint is bounded: its own emptyDir holds its byte budget
// with room to spare, the upload container's ephemeral-storage limit grows by
// that volume so a site that fits today still fits beside its variants, and
// the Job's deadline grows by the step's time budget.
func TestTheVariantsStepIsBoundedInSpaceAndTime(t *testing.T) {
	plain := PublishJob(testOptions())
	o := testOptions()
	o.HelperImage = testHelperImage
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
	after := uploadOf(t, pod).Resources.Limits[corev1.ResourceEphemeralStorage]
	before.Add(*volume.SizeLimit)
	if after.Cmp(before) != 0 {
		t.Errorf("upload ephemeral-storage limit = %s, want %s (the site's limit plus the variants volume)", after.String(), before.String())
	}
	if got := modestResources().Limits[corev1.ResourceEphemeralStorage]; got.Cmp(resource.MustParse(publishEphemeralLimit)) != 0 {
		t.Errorf("growing the upload's limit changed the shared limit to %s", got.String())
	}
	// A core for each of the step's encoders, its request unchanged.
	step := pod.Containers[0].Resources
	if lim, req := step.Limits[corev1.ResourceCPU], step.Requests[corev1.ResourceCPU]; lim.Cmp(resource.MustParse("2")) != 0 ||
		req.Cmp(modestResources().Requests[corev1.ResourceCPU]) != 0 {
		t.Errorf("variants step CPU = request %s, limit %s; want the modest request and 2 cores", req.String(), lim.String())
	}
	if got := modestResources().Limits[corev1.ResourceCPU]; got.Cmp(resource.MustParse("1")) != 0 {
		t.Errorf("raising the step's CPU changed the shared limit to %s", got.String())
	}
	wantDeadline := *plain.Spec.ActiveDeadlineSeconds + int64(variantsTimeout/time.Second)
	if got := *job.Spec.ActiveDeadlineSeconds; got != wantDeadline {
		t.Errorf("deadline = %ds, want %ds", got, wantDeadline)
	}
}

// Without bex's image the Job is exactly what it was before the step.
func TestNoHelperImageLeavesThePublishJobAsItWas(t *testing.T) {
	pod := PublishJob(testOptions()).Spec.Template.Spec
	if len(pod.InitContainers) != 1 || len(pod.Volumes) != 1 || pod.Containers[0].Command != nil || pod.Containers[0].Args[0] != "s3" {
		t.Fatalf("a Job without HelperImage = init %v, volumes %d, args %v", containerNames(pod.InitContainers), len(pod.Volumes), pod.Containers[0].Args)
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
// platform fault. Beside the upload it dies while the upload stores the site
// and exits 0, so its pod never reads as stored
// (TestAPublishSucceedsOnceAPodOfItsJobStoredTheRevision).
func TestAFailedVariantsStepNamesItself(t *testing.T) {
	obs := failedPublishObservation(t, variantsStep, 137, "")
	if obs.UserError || !strings.Contains(obs.Message, "compressed copies") || !strings.Contains(obs.Message, "platform fault") {
		t.Errorf("variants failure = %+v, want a named platform fault", obs)
	}
}

// The upload runs bex's PublishBinary with the publish credential, reads the
// site and the variants without writing either, and reads them as aws-cli
// did: root in the pod's user namespace, keeping DAC_OVERRIDE alone so a file
// the staging step left unreadable to its group still publishes. It holds the
// credential, so it never echoes its logs. What the binary does with these
// arguments is cmd/static-publish's TestThePublishJobsStepsRunAgainstTheStore.
func TestTheUploadRunsBexsUploaderAsAWSCLIRan(t *testing.T) {
	o := testOptions()
	upload := uploadOf(t, variantsJob(o))
	if len(upload.EnvFrom) != 1 || upload.EnvFrom[0].SecretRef.Name != o.Store.Secret {
		t.Fatalf("upload envFrom = %+v, want the publish credential", upload.EnvFrom)
	}
	mounts := map[string]corev1.VolumeMount{}
	for _, m := range upload.VolumeMounts {
		mounts[m.Name] = m
	}
	if out, v := mounts[outVolume], mounts[variantsVolume]; out.MountPath != outMount || !out.ReadOnly || v.MountPath != variantsMount || !v.ReadOnly {
		t.Errorf("upload mounts = %+v, want the site and the variants read-only", mounts)
	}
	sc := upload.SecurityContext
	if sc == nil || sc.RunAsUser == nil || *sc.RunAsUser != 0 || sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation ||
		sc.ReadOnlyRootFilesystem == nil || !*sc.ReadOnlyRootFilesystem || sc.Capabilities == nil || len(sc.Capabilities.Add) != 0 {
		t.Fatalf("upload security context = %+v, want root, no escalation, a read-only root, nothing added", sc)
	}
	if slices.Contains(sc.Capabilities.Drop, "DAC_OVERRIDE") || slices.Contains(sc.Capabilities.Drop, "ALL") || len(sc.Capabilities.Drop) != 13 {
		t.Errorf("upload drops %v, want every default capability but DAC_OVERRIDE", sc.Capabilities.Drop)
	}
	if upload.TerminationMessagePolicy == corev1.TerminationMessageFallbackToLogsOnError {
		t.Error("upload carries the credential and must not echo its logs")
	}
}

// uploadOf is pod's upload container.
func uploadOf(t *testing.T, pod corev1.PodSpec) corev1.Container {
	t.Helper()
	for _, c := range pod.Containers {
		if c.Name == "upload" {
			return c
		}
	}
	t.Fatalf("no upload container in %v", containerNames(pod.Containers))
	return corev1.Container{}
}

func containerNames(cs []corev1.Container) []string {
	names := make([]string, 0, len(cs))
	for _, c := range cs {
		names = append(names, c.Name)
	}
	return names
}
