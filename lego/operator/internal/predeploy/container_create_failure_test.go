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

package predeploy

import (
	"cmp"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// uncreatedText is the kubelet's message for an image whose USER it does not
// have, and uncreatedMessage what the step says instead.
const (
	uncreatedText    = "failed to create containerd container: no users found"
	uncreatedMessage = "The image was pulled, but its container could not be created. " +
		"If the image sets a USER, check that the image has that user; the pre-deploy command never ran"
)

// A pending step whose container the runtime cannot create ends 10 minutes
// after its pod was scheduled, as a cron run does (#731). It waited out the
// Job's 30-minute deadline before, and then read as a command that overran its
// window. The kubelet's next try may pass, as one does on a new node that has
// no seccomp profile yet, and that pod had waited minutes for the node.
func TestCreateFailure(t *testing.T) {
	created := time.Date(2026, 12, 31, 7, 0, 0, 0, time.UTC)
	scheduled := created.Add(6 * time.Minute)
	uncreated := corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: appv1alpha1.ReasonCreateContainerError, Message: uncreatedText}}
	waiting := func(reason string) corev1.ContainerState {
		return corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason}}
	}
	for _, tc := range []struct {
		name      string
		uid       types.UID
		step      Step
		scheduled corev1.ConditionStatus
		state     corev1.ContainerState
		at        time.Time
		want      string
	}{
		{name: "first try on a new node", state: uncreated, at: scheduled.Add(5 * time.Second)},
		{name: "ten minutes after creation", state: uncreated, at: created.Add(ContainerCreateGrace)},
		{name: "a second before the bound", state: uncreated, at: scheduled.Add(ContainerCreateGrace - time.Second)},
		{name: "at the bound", state: uncreated, at: scheduled.Add(ContainerCreateGrace), want: uncreatedMessage},
		{name: "the initial deploy hook", step: StepInitialDeployHook, state: uncreated, at: scheduled.Add(ContainerCreateGrace),
			want: strings.Replace(uncreatedMessage, "the pre-deploy command", "the initial deploy hook", 1)},
		{name: "not known to be scheduled", scheduled: corev1.ConditionFalse, state: uncreated, at: scheduled.Add(time.Hour)},
		{name: "another Job's pod", uid: "9f1e-earlier-run", state: uncreated, at: scheduled.Add(time.Hour)},
		// A large image can take longer than the bound to pull.
		{name: "still pulling", state: waiting(appv1alpha1.ReasonContainerCreating), at: scheduled.Add(time.Hour)},
		// Its Secret can still arrive.
		{name: "a missing Secret", state: waiting(appv1alpha1.ReasonCreateContainerConfigError), at: scheduled.Add(time.Hour)},
		{name: "running", state: corev1.ContainerState{Running: &corev1.ContainerStateRunning{}}, at: scheduled.Add(time.Hour)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "predeploy-web-gen-3", Namespace: "tea-ws", UID: jobUID,
				Labels: map[string]string{LabelStep: string(tc.step)}}}
			pod := jobPod(cmp.Or(tc.uid, jobUID), job.Namespace, tc.state)
			pod.CreationTimestamp = metav1.NewTime(created)
			pod.Status.Conditions = []corev1.PodCondition{{
				Type: corev1.PodScheduled, Status: cmp.Or(tc.scheduled, corev1.ConditionTrue), LastTransitionTime: metav1.NewTime(scheduled),
			}}
			if got := CreateFailure(t.Context(), fakeClient(job, pod), job, tc.at); got != tc.want {
				t.Fatalf("message = %q, want %q", got, tc.want)
			}
		})
	}
}
