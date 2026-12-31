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
	"github.com/bex-co/bex/lego/operator/internal/stagesignal"
	"github.com/bex-co/bex/lego/types/renderlog"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const testHelperImage = "ghcr.io/bex-co/bex@sha256:0000000000000000000000000000000000000000000000000000000000000000"

// carrierOptions is testOptions for a static carrier, whose extract runs
// beside the upload.
func carrierOptions() Options {
	o := testOptions()
	o.Carrier = true
	return o
}

// variantsJob is the publish Job of o with the variants step.
func variantsJob(o Options) corev1.PodSpec {
	o.HelperImage = testHelperImage
	return PublishJob(o).Spec.Template.Spec
}

// Every staging source mode stages the site and runs the variants step from
// bex's own image over it beside the upload, not after it: the kubelet
// starts a pod's next step about a second after the one before it ends
// (w37/045). The step reads the staged site and writes only its own volume,
// and starts before the upload, which waits on the lock the step holds
// while it runs. A static carrier's extract runs beside both, first
// (w37/m1147). Any other image's, whose shell and cp are not bex's own, has
// ended before the upload, which holds the store's credential, starts, and so
// has a clone. A retained copy stages nothing (restorePod).
func TestEverySourceModeRunsTheVariantsStepBesideTheUpload(t *testing.T) {
	clone := testOptions()
	clone.Image, clone.Repo = "", "https://github.com/bex-co/site"
	for name, tc := range map[string]struct {
		o          Options
		init, main []string
	}{
		"a carrier's extract":       {carrierOptions(), nil, []string{extractStep, variantsStep, "upload"}},
		"any other image's extract": {testOptions(), []string{extractStep}, []string{variantsStep, "upload"}},
		"clone":                     {clone, []string{cloneStep}, []string{variantsStep, "upload"}},
	} {
		t.Run(name, func(t *testing.T) {
			o := tc.o
			pod := variantsJob(o)
			if got := containerNames(pod.InitContainers); !slices.Equal(got, tc.init) {
				t.Fatalf("init containers = %v, want %v", got, tc.init)
			}
			if got := containerNames(pod.Containers); !slices.Equal(got, tc.main) {
				t.Fatalf("containers = %v, want %v", got, tc.main)
			}
			beside := tc.init == nil
			step := pod.Containers[len(pod.Containers)-2]
			if step.Image != testHelperImage || step.Command[0] != VariantsBinary {
				t.Errorf("variants step runs %s %v, want bex's image's %s", step.Image, step.Command, VariantsBinary)
			}
			checkVariantsStep(t, step, beside)
			if strings.HasPrefix(variantsRunning, variantsTree+"/") || strings.HasPrefix(variantsRunning, variantsStaging+"/") {
				t.Errorf("the step's lock %s must sit outside the tree the upload stores", variantsRunning)
			}
			upload := pod.Containers[len(pod.Containers)-1]
			want := []string{PublishBinary, "upload", "-endpoint", o.Store.Endpoint, "-bucket", "bex-static",
				"-prefix", "mysite/rev-3/", "-site", outMount, "-variants", variantsTree, "-variants-running", variantsRunning,
				"-termination-log", "/dev/termination-log"}
			if beside {
				want = append(want, "-staged", stagedForUpload)
			}
			if upload.Image != testHelperImage || !slices.Equal(upload.Command, want) || len(upload.Args) != 0 {
				t.Errorf("upload runs %s %q %q, want bex's image's %q", upload.Image, upload.Command, upload.Args, want)
			}
		})
	}
}

// checkVariantsStep checks the variants step's mounts, credentials, context
// and arguments, beside the staging step (its FIFO) or after it.
func checkVariantsStep(t *testing.T, step corev1.Container, beside bool) {
	t.Helper()
	mounts := map[string]corev1.VolumeMount{}
	for _, m := range step.VolumeMounts {
		mounts[m.Name] = m
	}
	if out := mounts[outVolume]; out.MountPath != outMount || !out.ReadOnly {
		t.Errorf("variants step mounts the site as %+v, want %s read-only", out, outMount)
	}
	wantMounts := 2
	if beside {
		// Its FIFO, which the extract writes to (stageBeside).
		wantMounts = 3
		if staged := mounts[stagedVolume]; staged.MountPath != stagedMount || staged.ReadOnly {
			t.Errorf("variants step mounts the staging signal as %+v, want %s writable", staged, stagedMount)
		}
	}
	if v := mounts[variantsVolume]; v.MountPath != variantsMount || v.ReadOnly || len(mounts) != wantMounts {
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
	wantArgs := []string{
		"-site " + outMount, "-out " + variantsTree, "-staging " + variantsStaging, "-running " + variantsRunning, "-prefix mysite/rev-3/",
		"-max-bytes " + strconv.Itoa(variantsMaxBytes), "-max-duration " + variantsTimeout.String(),
		"-termination-log /dev/termination-log",
	}
	if beside {
		wantArgs = append(wantArgs, "-staged "+stagedForVariants)
	} else if strings.Contains(args, "-staged") {
		t.Errorf("variants step command %q waits for a staging step that ran before it", args)
	}
	for _, want := range wantArgs {
		if !strings.Contains(args, want) {
			t.Errorf("variants step command %q lacks %q", args, want)
		}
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
	step := pod.Containers[slices.IndexFunc(pod.Containers, func(c corev1.Container) bool { return c.Name == variantsStep })].Resources
	if lim, req := step.Limits[corev1.ResourceCPU], step.Requests[corev1.ResourceCPU]; lim.Cmp(resource.MustParse("2")) != 0 ||
		req.Cmp(modestResources().Requests[corev1.ResourceCPU]) != 0 {
		t.Errorf("variants step CPU = request %s, limit %s; want the modest request and 2 cores", req.String(), lim.String())
	}
	// Memory for the images it decodes, which its request does not grow by.
	if lim, req := step.Limits[corev1.ResourceMemory], step.Requests[corev1.ResourceMemory]; lim.Cmp(resource.MustParse("1Gi")) != 0 ||
		req.Cmp(modestResources().Requests[corev1.ResourceMemory]) != 0 {
		t.Errorf("variants step memory = request %s, limit %s; want the modest request and 1Gi", req.String(), lim.String())
	}
	for name, want := range map[corev1.ResourceName]string{corev1.ResourceCPU: "1", corev1.ResourceMemory: "512Mi"} {
		if got := modestResources().Limits[name]; got.Cmp(resource.MustParse(want)) != 0 {
			t.Errorf("raising the step's %s changed the shared limit to %s", name, got.String())
		}
	}
	wantDeadline := *plain.Spec.ActiveDeadlineSeconds + int64(variantsTimeout/time.Second)
	if got := *job.Spec.ActiveDeadlineSeconds; got != wantDeadline {
		t.Errorf("deadline = %ds, want %ds", got, wantDeadline)
	}
}

// Without bex's image the Job is exactly what it was before the step.
func TestNoHelperImageLeavesThePublishJobAsItWas(t *testing.T) {
	for _, o := range []Options{testOptions(), carrierOptions()} {
		pod := PublishJob(o).Spec.Template.Spec
		if len(pod.InitContainers) != 1 || len(pod.Volumes) != 1 || pod.Containers[0].Command != nil || pod.Containers[0].Args[0] != "s3" {
			t.Fatalf("a Job without HelperImage, carrier %t = init %v, volumes %d, args %v", o.Carrier,
				containerNames(pod.InitContainers), len(pod.Volumes), pod.Containers[0].Args)
		}
	}
}

// publishPods is the pod of every Job a publish can dispatch, by source and
// uploader, the image pass's that may follow it, and the purge's.
func publishPods(t *testing.T) map[string]corev1.PodSpec {
	t.Helper()
	clone := testOptions()
	clone.Image, clone.Repo, clone.CloneSecret = "", "https://github.com/bex-co/site", "web-clone"
	pods := map[string]corev1.PodSpec{
		"purge": testPurgeJob(t, "mysite", "uid-mysite", "").Spec.Template.Spec,
	}
	for source, o := range map[string]Options{"extract": testOptions(), "clone": clone, "retained": retainedOptions()} {
		pods[source] = PublishJob(o).Spec.Template.Spec
		pods[source+" with bex's image"] = variantsJob(o)
	}
	pods["a carrier's extract with bex's image"] = variantsJob(carrierOptions())
	pods["image pass"] = ImagesJob(imagesOptions(), time.Now()).Spec.Template.Spec
	return pods
}

// Every step of every publish pod keeps the bex-build Job admission shape
// (deploy/gitops/base/operator-workload-admission.yaml): emptyDir volumes
// only, the pod user namespace, and in each step a context of its own that
// refuses privilege escalation, drops every capability and runs under
// RuntimeDefault seccomp. The one capability any step adds is DAC_OVERRIDE,
// on the steps that read files another user may own: the extract, whose root
// otherwise fails on a file its site's owner keeps private (COPY --chown),
// and the upload, which reads what a non-root extract staged.
func TestEveryPublishStepIsRestricted(t *testing.T) {
	steps := 0
	for name, pod := range publishPods(t) {
		t.Run(name, func(t *testing.T) {
			for _, v := range pod.Volumes {
				if v.EmptyDir == nil {
					t.Errorf("volume %q is not an emptyDir", v.Name)
				}
			}
			if pod.HostUsers == nil || *pod.HostUsers || pod.SecurityContext == nil || pod.SecurityContext.SeccompProfile == nil {
				t.Error("the pod lost its user namespace or RuntimeDefault seccomp")
			}
			for _, c := range append(slices.Clone(pod.InitContainers), pod.Containers...) {
				steps++
				var added []corev1.Capability
				if c.Name == extractStep || c.Name == uploadStep {
					added = []corev1.Capability{"DAC_OVERRIDE"}
				}
				sc := c.SecurityContext
				if sc == nil || sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation || sc.Privileged != nil && *sc.Privileged {
					t.Errorf("container %q does not refuse privilege escalation: %+v", c.Name, sc)
					continue
				}
				if sc.Capabilities == nil || !slices.Equal(sc.Capabilities.Drop, []corev1.Capability{"ALL"}) || !slices.Equal(sc.Capabilities.Add, added) {
					t.Errorf("container %q capabilities = %+v, want ALL dropped and %v added", c.Name, sc.Capabilities, added)
				}
				if sc.SeccompProfile == nil || sc.SeccompProfile.Type != corev1.SeccompProfileTypeRuntimeDefault {
					t.Errorf("container %q seccomp = %+v, want RuntimeDefault", c.Name, sc.SeccompProfile)
				}
				// An image not bex's own runs as its own user, root or not.
				if c.Image != testHelperImage && (sc.RunAsUser != nil || sc.RunAsGroup != nil || sc.RunAsNonRoot != nil) {
					t.Errorf("container %q overrides its image's user: %+v", c.Name, sc)
				}
			}
		})
	}
	// The purge; extract, clone and fetch, each with its upload; extract
	// before and beside bex's steps, and clone before them; the restore; the
	// image pass's three.
	if steps != 1+3*2+3*3+1+3 {
		t.Errorf("checked %d steps", steps)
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
		sc.ReadOnlyRootFilesystem == nil || !*sc.ReadOnlyRootFilesystem || sc.Capabilities == nil ||
		!slices.Equal(sc.Capabilities.Add, []corev1.Capability{"DAC_OVERRIDE"}) {
		t.Fatalf("upload security context = %+v, want root, no escalation, a read-only root, DAC_OVERRIDE alone", sc)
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

// With bex's image a static carrier's extract is the pod's first container,
// beside the steps it stages for, with no init container before them
// (w37/m1147): the kubelet starts all three in the pass that starts the pod.
// It still runs the built image alone, with no credential, its stderr readable
// on a failure, and the pod keeps the label signature admission selects it by.
// It shares with the upload only the volume of FIFOs, bounded as small as
// an emptyDir goes, and a Job of the earlier shape reads as staged the
// same way, so neither replaces the other.
func TestTheExtractRunsBesideTheStepsItStagesFor(t *testing.T) {
	o := carrierOptions()
	o.HelperImage, o.VerifyImage, o.PullSecret = testHelperImage, true, "bex-registry-pull"
	job := PublishJob(o)
	pod := job.Spec.Template.Spec
	if len(pod.InitContainers) != 0 || pod.Containers[0].Name != extractStep {
		t.Fatalf("pod = init %v, containers %v; want the extract first and no init container",
			containerNames(pod.InitContainers), containerNames(pod.Containers))
	}
	extract := pod.Containers[0]
	if extract.Image != o.Image || len(extract.EnvFrom) != 0 || len(extract.Env) != 1 || extract.Env[0].Name != "PUBLISH_PATH" ||
		extract.TerminationMessagePolicy != corev1.TerminationMessageFallbackToLogsOnError {
		t.Errorf("extract = image %s, envFrom %v, env %v, termination %s; want the built image alone, no credential, its stderr kept",
			extract.Image, extract.EnvFrom, extract.Env, extract.TerminationMessagePolicy)
	}
	if len(pod.ImagePullSecrets) != 1 || pod.ImagePullSecrets[0].Name != o.PullSecret {
		t.Errorf("pull secrets = %v, want the build namespace's for the built image", pod.ImagePullSecrets)
	}
	if job.Spec.Template.Labels["app.bex.co/verify-image"] == "" {
		t.Error("the pod lost the label signature admission selects it by")
	}
	for _, c := range pod.Containers {
		for _, m := range c.VolumeMounts {
			if m.Name == stagedVolume && (m.MountPath != stagedMount || m.SubPath != "") {
				t.Errorf("%s mounts the staging signal as %+v", c.Name, m)
			}
		}
	}
	mounts := map[string]bool{}
	for _, m := range extract.VolumeMounts {
		mounts[m.Name+":"+strconv.FormatBool(m.ReadOnly)] = true
	}
	if !mounts[outVolume+":false"] || !mounts[stagedVolume+":false"] || len(mounts) != 2 {
		t.Errorf("extract mounts %v, want the site and the staging signal, writable", mounts)
	}
	var staged *corev1.EmptyDirVolumeSource
	for _, v := range pod.Volumes {
		if v.Name == stagedVolume {
			staged = v.EmptyDir
		}
	}
	if staged == nil || staged.SizeLimit == nil || staged.SizeLimit.Cmp(resource.MustParse("1Mi")) != 0 {
		t.Errorf("staging signal volume = %+v, want an emptyDir of 1Mi", staged)
	}
}

// The extract beside the upload opens the FIFOs before anything it can fail
// at, so a failure reads as not staged at once, and writes Staged only after
// the copy. A Job of either shape reads as staged by the extract, so
// neither replaces the other.
func TestTheExtractBesideTheUploadSignalsOnceTheCopySucceeded(t *testing.T) {
	o := carrierOptions()
	o.HelperImage = testHelperImage
	job := PublishJob(o)
	script := job.Spec.Template.Spec.Containers[0].Command[2]
	for _, want := range []string{stagedForVariants, stagedForUpload, `cp -RP "$PUBLISH_PATH"/.`} {
		if !strings.Contains(script, want) {
			t.Errorf("extract script lacks %q:\n%s", want, script)
		}
	}
	opened, copied := strings.Index(script, "exec 3>"), strings.Index(script, "cp -RP")
	if opened < 0 || opened > strings.Index(script, "[ ! -d") || copied > strings.LastIndex(script, "printf k") {
		t.Errorf("extract must open the FIFOs before anything it can fail at, and write Staged after the copy:\n%s", script)
	}
	if got := stageStep(job); got != extractStep || stageStep(PublishJob(testOptions())) != got {
		t.Errorf("staged by %q beside the upload and %q before it, want %s both", got, stageStep(PublishJob(testOptions())), extractStep)
	}
}

// A staging step beside the upload that fails, or is killed mid-copy, fails
// the publish under its own name: the steps beside it exited
// stagesignal.NotStagedExit, having only waited for it. A missing publish
// directory reads in Render's sentence and as the tenant's error, a kill
// as the step's fallback, and a step that never ran (its image unpulled)
// as the same, whatever order the kubelet lists the statuses in.
func TestAStagingStepBesideTheUploadFailsUnderItsOwnName(t *testing.T) {
	ended := func(name string, code int32, message string) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: code, Message: message}}}
	}
	waiting := corev1.ContainerStatus{Name: extractStep, State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ImagePullBackOff"}}}
	waited := []corev1.ContainerStatus{ended(uploadStep, stagesignal.NotStagedExit, ""), ended(variantsStep, stagesignal.NotStagedExit, "")}
	for name, tc := range map[string]struct {
		extract corev1.ContainerStatus
		want    string
		userErr bool
	}{
		"no publish directory": {ended(extractStep, missingDirectoryExit, renderlog.MissingPublishDirectoryHead+"out"+renderlog.MissingPublishDirectoryEnd),
			appv1alpha1.FormatBuildFailed(appv1alpha1.PublishStep, renderlog.MissingPublishDirectoryHead+"out"+renderlog.MissingPublishDirectoryEnd), true},
		"killed mid-copy": {ended(extractStep, 137, ""), extractStep + ": " + stepFailureFallback(extractStep) + " (exit 137)", false},
		"never ran":       {waiting, extractStep + ": " + stepFailureFallback(extractStep), false},
	} {
		for _, order := range [][]corev1.ContainerStatus{
			append([]corev1.ContainerStatus{tc.extract}, waited...),
			append(slices.Clone(waited), tc.extract),
		} {
			pods := []corev1.Pod{{Status: corev1.PodStatus{ContainerStatuses: order}}}
			if got, userErr := failedContainerDetail(pods); got != tc.want || userErr != tc.userErr {
				t.Errorf("%s, statuses %v: %q (user error %v), want %q (%v)", name, statusNames(order), got, userErr, tc.want, tc.userErr)
			}
		}
	}
	// A step beside it that failed on its own is still named.
	pods := []corev1.Pod{{Status: corev1.PodStatus{ContainerStatuses: []corev1.ContainerStatus{
		ended(extractStep, 0, ""), ended(uploadStep, 1, ""), ended(variantsStep, 0, ""),
	}}}}
	if got, _ := failedContainerDetail(pods); !strings.HasPrefix(got, uploadStep+": ") {
		t.Errorf("an upload failure beside a staged site = %q, want it under the upload's name", got)
	}
}

func statusNames(statuses []corev1.ContainerStatus) []string {
	names := make([]string, 0, len(statuses))
	for _, cs := range statuses {
		names = append(names, cs.Name)
	}
	return names
}
