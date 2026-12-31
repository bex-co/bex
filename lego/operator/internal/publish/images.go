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
// § Images left). A publish gives a site's images a few seconds, so that a deploy
// takes no longer for them, and its manifest lists those it did not get to.
// Once the revision is live the App reconciler starts one ImagesJob for them.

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
	// imagesEncodeTimeout is what the step that encodes may spend of it, and
	// imagesStoreTime what it leaves of it to the step after it, however late
	// the pod started.
	imagesEncodeTimeout = 15 * time.Minute
	imagesStoreTime     = 3 * time.Minute
	// imagesMaxBytes bounds the forms one pass writes, within
	// imagesFormsLimit with room for filesystem overhead. The images it reads
	// are some of the site's, which a publish stages within
	// publishEmptyDirLimit.
	imagesMaxBytes   = 2 << 30
	imagesFormsLimit = "2560Mi"
	// imagesDiskLimit is the two volumes together.
	imagesDiskLimit = "4608Mi"
)

const (
	leftVolume   = "left"
	leftMount    = "/left"
	formsVolume  = "forms"
	formsMount   = "/forms"
	formsTree    = formsMount + "/encoded"
	formsStaging = formsMount + "/partial"
)

// ImagesJob is the image pass over o.Revision, created now: it makes the forms of the images
// the revision's manifest lists as left, stores them beside the revision and
// then lists them in its late manifest (identity.StaticLateManifestKey), which
// the static server asks for.
//
// Its steps run in turn, each a container of its own: "fetch" reads the images
// from the store into a volume, "images" encodes them into another, and
// "store" stores what is there. Nothing waits for a pass, so unlike the
// publish's steps they need not run beside each other, and the store's
// credential is in no process while a customer's image is decoded: the first
// and the last hold it, and the one between them has none. A repeated pass
// stores the same thing.
func ImagesJob(o Options, now time.Time) *batchv1.Job {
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
				prefixFlag, o.Prefix(), "-max-bytes", strconv.Itoa(imagesMaxBytes), "-max-duration", imagesEncodeTimeout.String(),
				"-until", now.Add(ImagesTimeout - imagesStoreTime).UTC().Format(time.RFC3339)},
				corev1.VolumeMount{Name: leftVolume, MountPath: leftMount, ReadOnly: true},
				corev1.VolumeMount{Name: formsVolume, MountPath: formsMount}),
		},
		Containers: []corev1.Container{
			withStore(step("store", o.storeStep("store-late", "-variants", formsTree),
				corev1.VolumeMount{Name: formsVolume, MountPath: formsMount, ReadOnly: true})),
		},
	}
	execution.HardenPod(&pod)

	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: ImagesJobName(o.AppID, o.Revision), Namespace: o.Namespace, Labels: o.labels(ImagesComponent, false)},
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

// imagesResources are the variants step's, which encodes images under the same
// limits, with the disk a pass takes. The request stays small: a pass uses
// what no other pod asks for.
func imagesResources() corev1.ResourceRequirements {
	r := variantsResources()
	r.Limits[corev1.ResourceEphemeralStorage] = resource.MustParse(imagesDiskLimit)
	return r
}

// ImagesJobName is the deterministic name of a revision's image pass.
func ImagesJobName(appID, revision string) string {
	return appv1alpha1.RevisionJobName("img-", appID, revision)
}

// storedAt is when pod, the pod that stored a revision, finished: the last
// container end its statuses record. The manifest that pod stored carries
// about that moment as its store time (the upload stores it last), which is
// the epoch the static server counts its late-manifest window from
// (staticmanifest.LateWindow), so the image pass's start window must count
// from here too, not from when the operator first saw the pod done: an
// operator that was down or rolling while the publish finished would
// otherwise start a pass the server has stopped asking for, and store a late
// manifest it never reads.
func storedAt(pod *corev1.Pod) time.Time {
	var at time.Time
	for _, statuses := range [][]corev1.ContainerStatus{pod.Status.InitContainerStatuses, pod.Status.ContainerStatuses} {
		for _, cs := range statuses {
			if cs.State.Terminated != nil && cs.State.Terminated.FinishedAt.After(at) {
				at = cs.State.Terminated.FinishedAt.Time
			}
		}
	}
	return at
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
