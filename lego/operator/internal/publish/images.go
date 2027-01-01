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
	"strconv"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The image pass after a deploy (w8-routine/m1003, docs/ADR029-static-sites.md
// § Images left). No deploy waits for its site's images (w8-routine/611): the
// publish's manifest lists them, and once the revision is live the App
// reconciler starts an ImagesJob that makes their forms, and another as long as
// one leaves some (w8-routine/620).

// ImagesComponent is the execution component label of an image pass's Job and
// pod. It is not Component: a pass is no publish, so nothing takes one for a
// deploy. Both write to the store, so a deleted site's purge waits for either.
const ImagesComponent = "static-images"

// BackgroundPriorityClass is the PriorityClass an image pass runs under
// (deploy/gitops/base/background-priority.yaml): any other pod takes its room
// when the pool is full, it takes no pod's, and no node is added for it.
const BackgroundPriorityClass = "bex-background"

const (
	// ImagesTimeout bounds one image pass, its wait for a node included.
	ImagesTimeout = 25 * time.Minute
	// imagesEncodeTimeout is the most the step that encodes may spend of it
	// (ImagesEncodeTime), and imagesStoreTime what it leaves of it to the step
	// after it, however late the pod started.
	imagesEncodeTimeout = 15 * time.Minute
	imagesStoreTime     = 3 * time.Minute
	// MaxImagesPasses bounds the passes over one revision. Together they may
	// encode for two and a quarter hours.
	MaxImagesPasses = 12
	// imagesMaxBytes bounds the forms one pass writes, within
	// imagesFormsLimit with room for filesystem overhead. The images it reads
	// are some of the site's, which a publish stages within
	// publishEmptyDirLimit.
	imagesMaxBytes   = 2 << 30
	imagesFormsLimit = "2560Mi"
	// imagesDiskLimit is the two volumes together.
	imagesDiskLimit = "4608Mi"
	// imagesMemoryLimit is a step's. The one that encodes bounds the process it
	// decodes the images in to less (cmd/static-variants, imageDataLimit), since
	// a step the kernel ends for its memory takes the forms it made with it.
	imagesMemoryLimit = "1Gi"
)

// ImagesEncodeTime is how long a revision's pass number pass, from 1, may encode:
// a minute, then twice as long each time, up to imagesEncodeTimeout. A pass
// stores what it made only at its end, so a site whose images take long has the
// first of them soon.
func ImagesEncodeTime(pass int) time.Duration {
	return min(time.Minute<<(pass-1), imagesEncodeTimeout)
}

const (
	// imagesStoreStep is the step that says what a pass left (ImagesPassDone).
	imagesStoreStep = "store"

	leftVolume   = "left"
	leftMount    = "/left"
	formsVolume  = "forms"
	formsMount   = "/forms"
	formsTree    = formsMount + "/encoded"
	formsStaging = formsMount + "/partial"
)

// ImagesJob is pass number pass over o.Revision, created now: it makes the forms
// of the images the revision's manifests list as left, stores them beside the
// revision and then lists them in its late manifest
// (identity.StaticLateManifestKey), which the static server asks for. The images
// its time does not reach are listed there as left (ImagesPassDone).
//
// Its steps run in turn, each a container of its own: "fetch" reads the images
// from the store into a volume, "images" encodes them into another, and
// "store" stores what is there. Nothing waits for a pass, so unlike the
// publish's steps they need not run beside each other, and the store's
// credential is in no process while a customer's image is decoded: the first
// and the last hold it, and the one between them has none. A repeated pass
// stores the same thing, or goes on from what it stored.
func ImagesJob(o Options, pass int, now time.Time) *batchv1.Job {
	step := func(name string, command []string, mounts ...corev1.VolumeMount) corev1.Container {
		return corev1.Container{Name: name, Image: o.HelperImage, Command: command, VolumeMounts: mounts,
			SecurityContext: helperSecurityContext(), Resources: imagesResources()}
	}
	withStore := func(c corev1.Container) corev1.Container {
		c.Env, c.EnvFrom = o.Store.env(), o.Store.envFrom()
		return c
	}
	pod := corev1.PodSpec{
		EnableServiceLinks: new(false),
		RestartPolicy:      corev1.RestartPolicyNever,
		PriorityClassName:  BackgroundPriorityClass,
		Volumes:            []corev1.Volume{emptyDir(leftVolume, publishEmptyDirLimit), emptyDir(formsVolume, imagesFormsLimit)},
		InitContainers: []corev1.Container{
			withStore(step("fetch", o.storeStep("fetch-left", "-site", leftMount),
				corev1.VolumeMount{Name: leftVolume, MountPath: leftMount})),
			step("images", []string{VariantsBinary, "late", "-site", leftMount, "-out", formsTree, "-staging", formsStaging,
				prefixFlag, o.Prefix(), "-max-bytes", strconv.Itoa(imagesMaxBytes), "-max-duration", ImagesEncodeTime(pass).String(),
				"-until", now.Add(ImagesTimeout - imagesStoreTime).UTC().Format(time.RFC3339)},
				corev1.VolumeMount{Name: leftVolume, MountPath: leftMount, ReadOnly: true},
				corev1.VolumeMount{Name: formsVolume, MountPath: formsMount}),
		},
		Containers: []corev1.Container{
			withStore(step(imagesStoreStep, o.storeStep("store-late", "-variants", formsTree, "-termination-log", "/dev/termination-log"),
				corev1.VolumeMount{Name: formsVolume, MountPath: formsMount, ReadOnly: true})),
		},
	}
	execution.HardenPod(&pod)

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: ImagesJobName(o.AppID, o.Revision, pass), Namespace: o.Namespace, Labels: o.labels(ImagesComponent, false)},
		Spec: batchv1.JobSpec{
			BackoffLimit: new(int32(1)),
			// A pod that gave its room up is not a pass that failed.
			PodFailurePolicy: &batchv1.PodFailurePolicy{Rules: []batchv1.PodFailurePolicyRule{{
				Action:          batchv1.PodFailurePolicyActionIgnore,
				OnPodConditions: []batchv1.PodFailurePolicyOnPodConditionsPattern{{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue}},
			}}},
			ActiveDeadlineSeconds:   new(int64(ImagesTimeout / time.Second)),
			TTLSecondsAfterFinished: new(int32(3600)),
			Template:                corev1.PodTemplateSpec{ObjectMeta: metav1.ObjectMeta{Labels: o.labels(ImagesComponent, false)}, Spec: pod},
		},
	}
}

// imagesResources are the variants step's, which has as many encoders, with the
// memory and the disk a pass takes. The request stays small: a pass uses what
// no other pod asks for.
func imagesResources() corev1.ResourceRequirements {
	r := variantsResources()
	r.Limits[corev1.ResourceMemory] = resource.MustParse(imagesMemoryLimit)
	r.Limits[corev1.ResourceEphemeralStorage] = resource.MustParse(imagesDiskLimit)
	return r
}

// ImagesJobName is the deterministic name of a revision's image pass number pass.
func ImagesJobName(appID, revision string, pass int) string {
	return appv1alpha1.RevisionJobName("img-", appID, revision+"-"+strconv.Itoa(pass))
}

// ImagesPassDone reports whether pod, of an image pass, ended with no image left
// to another: the step that stores said so by ending well and naming none.
func ImagesPassDone(pod *corev1.Pod) bool {
	for _, cs := range pod.Status.ContainerStatuses {
		if t := cs.State.Terminated; cs.Name == imagesStoreStep && t != nil {
			return t.ExitCode == 0 && identity.ParseImagesLeftReport(t.Message) == 0
		}
	}
	return false
}

// imagesLeft is how many images the publish of pod, the pod that stored the
// revision, left without their forms, as the step that knows reported it: the
// variants step, or a restore's copy. That step reads a customer's files, or
// what one wrote, so this takes a number from it and nothing else.
func imagesLeft(pod *corev1.Pod) int {
	for _, cs := range pod.Status.ContainerStatuses {
		if (cs.Name == variantsStep || cs.Name == restoreStep) && cs.State.Terminated != nil {
			if n := identity.ParseImagesLeftReport(cs.State.Terminated.Message); n > 0 {
				return n
			}
		}
	}
	return 0
}
