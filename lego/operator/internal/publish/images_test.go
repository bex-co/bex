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
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

func imagesOptions() Options {
	o := testOptions()
	o.Image, o.PublishPath, o.HelperImage = "", "", testHelperImage
	o.Workspace, o.AppNamespace = "tea-x", "tea-x"
	return o
}

// The step that decodes a customer's images holds no credential: no
// environment, no Secret volume in the pod and no ServiceAccount token. It
// runs between the two that hold the store's, never beside them, and reads
// the images and writes the forms in volumes of the pod's own.
func TestTheImagePassDecodesAwayFromTheStoresCredential(t *testing.T) {
	o := imagesOptions()
	o.Store.Region = "eu-central-2"
	job := ImagesJob(o, time.Now())
	pod := job.Spec.Template.Spec
	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken || pod.ServiceAccountName != "" {
		t.Error("the pod mounts a ServiceAccount token")
	}
	for _, v := range pod.Volumes {
		if v.EmptyDir == nil {
			t.Errorf("volume %s is not an emptyDir: %+v", v.Name, v.VolumeSource)
		}
	}
	if len(pod.Containers) != 1 || len(pod.InitContainers) != 2 {
		t.Fatalf("steps = %q then %q, want two in turn and then one", containerNames(pod.InitContainers), containerNames(pod.Containers))
	}
	for _, c := range pod.InitContainers {
		if c.RestartPolicy != nil {
			t.Errorf("%s runs beside the steps after it", c.Name)
		}
	}
	fetch, encode, store := pod.InitContainers[0], pod.InitContainers[1], pod.Containers[0]
	if encode.Command[0] != VariantsBinary || len(encode.Env) != 0 || len(encode.EnvFrom) != 0 {
		t.Errorf("the step that encodes runs %q with %+v and %+v, want no credential", encode.Command[0], encode.Env, encode.EnvFrom)
	}
	for _, c := range []corev1.Container{fetch, store} {
		if c.Command[0] != PublishBinary || len(c.EnvFrom) != 1 || c.EnvFrom[0].SecretRef.Name != o.Store.Secret || len(c.Env) != 1 {
			t.Errorf("%s runs %q with %+v, want the uploader with the store's credential", c.Name, c.Command[0], c.EnvFrom)
		}
		args := strings.Join(c.Command, " ")
		for _, want := range []string{"-endpoint " + o.Store.Endpoint, "-bucket " + o.Store.Bucket, "-prefix " + o.Prefix()} {
			if !strings.Contains(args, want) {
				t.Errorf("%s command %q lacks %q", c.Name, args, want)
			}
		}
	}
	mounts := func(c corev1.Container) (out []string) {
		for _, m := range c.VolumeMounts {
			mode := "rw"
			if m.ReadOnly {
				mode = "ro"
			}
			out = append(out, m.MountPath+":"+mode)
		}
		return out
	}
	for name, got := range map[string][2][]string{
		"fetch": {mounts(fetch), {leftMount + ":rw"}}, "images": {mounts(encode), {leftMount + ":ro", formsMount + ":rw"}}, "store": {mounts(store), {formsMount + ":ro"}},
	} {
		if !slices.Equal(got[0], got[1]) {
			t.Errorf("%s mounts %q, want %q", name, got[0], got[1])
		}
	}
}

// A pass costs customers no room: it asks for a tenth of a core and runs under
// the class every other pod is put before, losing its room is no failure of
// it, and it ends while the static server still asks for what it makes.
func TestTheImagePassIsBoundedAndYields(t *testing.T) {
	now := time.Date(2026, 12, 31, 23, 50, 0, 0, time.FixedZone("", 8*3600))
	job := ImagesJob(imagesOptions(), now)
	pod := job.Spec.Template.Spec
	if pod.PriorityClassName != BackgroundPriorityClass || len(pod.Tolerations) != 0 {
		t.Errorf("the pod runs under class %q with tolerations %+v", pod.PriorityClassName, pod.Tolerations)
	}
	var volumes resource.Quantity
	for _, v := range pod.Volumes {
		volumes.Add(*v.EmptyDir.SizeLimit)
		if v.Name == formsVolume && v.EmptyDir.SizeLimit.Value() < imagesMaxBytes+256<<20 {
			t.Errorf("the forms' volume holds %s, their budget is %d", v.EmptyDir.SizeLimit, imagesMaxBytes)
		}
	}
	for _, c := range append(slices.Clone(pod.InitContainers), pod.Containers...) {
		for name, want := range map[corev1.ResourceName][2]string{
			corev1.ResourceCPU: {"100m", variantsCPULimit}, corev1.ResourceMemory: {"128Mi", variantsMemoryLimit}, corev1.ResourceEphemeralStorage: {"1Gi", volumes.String()},
		} {
			req, limit := c.Resources.Requests[name], c.Resources.Limits[name]
			if req.Cmp(resource.MustParse(want[0])) != 0 || limit.Cmp(resource.MustParse(want[1])) != 0 {
				t.Errorf("%s %s = %s to %s, want %s to %s", c.Name, name, req.String(), limit.String(), want[0], want[1])
			}
		}
	}
	rules := job.Spec.PodFailurePolicy.Rules
	if len(rules) != 1 || rules[0].Action != batchv1.PodFailurePolicyActionIgnore || rules[0].OnPodConditions[0].Type != corev1.DisruptionTarget {
		t.Errorf("failure policy = %+v, want a lost pod ignored", rules)
	}
	if got := *job.Spec.ActiveDeadlineSeconds; got != int64(ImagesTimeout/time.Second) || ImagesTimeout >= staticmanifest.LateWindow {
		t.Errorf("deadline = %d s, the server asks for %v", got, staticmanifest.LateWindow)
	}
	// However long the pod waited for a node, the last step has its time.
	encode := pod.InitContainers[1].Command
	if i := slices.Index(encode, "-until"); i < 0 || encode[i+1] != "2026-12-31T16:12:00Z" || imagesEncodeTimeout+imagesStoreTime > ImagesTimeout {
		t.Errorf("the step that encodes runs %q, want it to end by 22 minutes after the Job's creation", encode)
	}
}

// The Job and its pod are known for what they are: no publish, build or
// service, and one Job a revision.
func TestTheImagePassIsLabelledAsItself(t *testing.T) {
	o := imagesOptions()
	job := ImagesJob(o, time.Now())
	for _, labels := range []map[string]string{job.Labels, job.Spec.Template.Labels} {
		if labels[execution.LabelComponent] != ImagesComponent || labels["app.bex.co/publish"] != "" || labels["app.bex.co/build"] != "" {
			t.Errorf("labels = %v", labels)
		}
		owned := execution.ArtifactIdentity{Name: o.AppID, UID: o.AppUID, Workspace: o.Workspace, Namespace: o.AppNamespace}
		if labels[execution.LabelAppUID] != owned.UID || labels[execution.LabelApp] != owned.Name {
			t.Errorf("labels = %v, want the App's own", labels)
		}
	}
	next := o
	next.Revision = "rev-4"
	if job.Name == JobName(o.AppID, o.Revision) || job.Name == ImagesJobName(o.AppID, next.Revision) || job.Name != ImagesJob(o, time.Now().Add(time.Hour)).Name {
		t.Errorf("Job name %q is not the revision's own", job.Name)
	}
}

// StoredAt is when the pod that stored the revision finished: the last
// container end its statuses record, the same moment the manifest it stored
// carries as its store time, which the server's late-manifest window counts
// from. A container still running, or with no end recorded, counts for
// nothing.
func TestStoredAtIsWhenTheStoringPodFinished(t *testing.T) {
	at := func(minutes int) metav1.Time {
		return metav1.NewTime(time.Date(2026, 12, 31, 0, minutes, 0, 0, time.UTC))
	}
	ended := func(name string, minutes int) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{FinishedAt: at(minutes)}}}
	}
	pod := &corev1.Pod{Status: corev1.PodStatus{
		InitContainerStatuses: []corev1.ContainerStatus{ended(cloneStep, 1)},
		ContainerStatuses: []corev1.ContainerStatus{
			ended(variantsStep, 5), ended(uploadStep, 9),
			{Name: extractStep},
			{Name: "later", State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}},
		},
	}}
	if got, want := storedAt(pod), at(9).Time; !got.Equal(want) {
		t.Errorf("stored at %v, want %v", got, want)
	}
	if got := storedAt(&corev1.Pod{}); !got.IsZero() {
		t.Errorf("a pod with no container end stored at %v, want zero", got)
	}
}

// The operator takes the number of images left from the step that knows it,
// the variants step or a restore's copy, and nothing from any other.
func TestImagesLeftIsReadFromTheStepThatKnows(t *testing.T) {
	report := identity.ImagesLeftReport(166)
	ended := func(name, message string) corev1.ContainerStatus {
		return corev1.ContainerStatus{Name: name, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: message}}}
	}
	for name, tc := range map[string]struct {
		steps []corev1.ContainerStatus
		want  int
	}{
		"a publish":                    {[]corev1.ContainerStatus{ended(variantsStep, report), ended(uploadStep, "lineFeed a\n")}, 166},
		"a restore":                    {[]corev1.ContainerStatus{ended(restoreStep, report)}, 166},
		"nothing left":                 {[]corev1.ContainerStatus{ended(variantsStep, ""), ended(uploadStep, "")}, 0},
		"another step":                 {[]corev1.ContainerStatus{ended(uploadStep, report), ended(extractStep, report)}, 0},
		"another text":                 {[]corev1.ContainerStatus{ended(variantsStep, "img-web-rev-1 now, please")}, 0},
		"a step that has not finished": {[]corev1.ContainerStatus{{Name: variantsStep}}, 0},
	} {
		if got := imagesLeft(&corev1.Pod{Status: corev1.PodStatus{ContainerStatuses: tc.steps}}); got != tc.want {
			t.Errorf("%s: %d images left, want %d", name, got, tc.want)
		}
	}
}
