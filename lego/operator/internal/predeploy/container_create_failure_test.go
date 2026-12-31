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
	"context"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The bound is the cron run's transient-pull timeout (#731): a container the
// runtime cannot create may still start on a new node that has no seccomp
// profile yet, so it is judged from scheduling, not at once.
func TestContainerCreateGraceMirrorsTheCronBound(t *testing.T) {
	if ContainerCreateGrace != 10*time.Minute {
		t.Fatalf("ContainerCreateGrace = %v, want 10m (cronRunTransientPullTimeout)", ContainerCreateGrace)
	}
}

func scheduledWaitingPod(uid types.UID, namespace string, state corev1.ContainerState, scheduledAt time.Time) *corev1.Pod {
	p := jobPod(uid, namespace, state)
	p.CreationTimestamp = metav1.NewTime(scheduledAt.Add(-time.Minute))
	if !scheduledAt.IsZero() {
		p.Status.Conditions = []corev1.PodCondition{{
			Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: metav1.NewTime(scheduledAt),
		}}
	}
	return p
}

func uncreatedWaiting(kubelet string) corev1.ContainerState {
	return corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
		Reason:  appv1alpha1.ReasonCreateContainerError,
		Message: kubelet,
	}}
}

const kubeletCreateText = `failed to create containerd container: /run/containerd/io.containerd.runtime.v2.task/k8s.io/abc: unejected USER "ghost"`

// CreateFailure ends a pending pre-deploy Job whose container the runtime
// cannot create (#702, #731, #744 judged the same wait for one-off jobs, cron
// runs and services). Until now it waited out the 30-minute Job deadline and
// read as a window overrun for a command that never ran.
func TestCreateFailureAfterGrace(t *testing.T) {
	now := time.Date(2026, 12, 31, 7, 8, 0, 0, time.UTC)
	job := failedJob("")
	job.Status.Conditions = nil
	for name, tc := range map[string]struct {
		pod  *corev1.Pod
		fail bool
	}{
		"uncreated past grace": {
			pod:  scheduledWaitingPod(jobUID, job.Namespace, uncreatedWaiting(kubeletCreateText), now.Add(-ContainerCreateGrace-time.Minute)),
			fail: true,
		},
		"uncreated inside grace": {
			pod: scheduledWaitingPod(jobUID, job.Namespace, uncreatedWaiting(kubeletCreateText), now.Add(-ContainerCreateGrace+time.Minute)),
		},
		"uncreated, never scheduled": {
			pod: scheduledWaitingPod(jobUID, job.Namespace, uncreatedWaiting(kubeletCreateText), time.Time{}),
		},
		"still creating": {
			pod: scheduledWaitingPod(jobUID, job.Namespace, corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: "ContainerCreating"}}, now.Add(-time.Hour)),
		},
		// A missing Secret can legitimately arrive while the step waits, as
		// on a rollout: not settled here, bounded by the Job deadline.
		"config error waits": {
			pod: scheduledWaitingPod(jobUID, job.Namespace, corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: appv1alpha1.ReasonCreateContainerConfigError}}, now.Add(-time.Hour)),
		},
		"another Job's pod": {
			pod:  scheduledWaitingPod("9f1e-earlier-run", job.Namespace, uncreatedWaiting(kubeletCreateText), now.Add(-time.Hour)),
			fail: false,
		},
	} {
		got := CreateFailure(context.Background(), fakeClient(job, tc.pod), job, now)
		if (got != "") != tc.fail {
			t.Errorf("%s: CreateFailure = %q, want fail=%v", name, got, tc.fail)
			continue
		}
		if tc.fail {
			want := "The image was pulled, but its container could not be created. If the image sets a USER, check that the image has that user; the pre-deploy command never ran"
			if got != want {
				t.Errorf("%s: message = %q, want %q", name, got, want)
			}
			if strings.Contains(got, "ghost") || strings.Contains(got, "containerd") {
				t.Errorf("%s: message %q leaks kubelet text", name, got)
			}
		}
	}
}

// A Job that nevertheless ended (its deadline) with the container still
// uncreated names the create failure, not the window it never used.
func TestFailureMessageNamesAnUncreatedContainer(t *testing.T) {
	job := failedJob(batchv1.JobReasonDeadlineExceeded)
	now := time.Now()
	pod := scheduledWaitingPod(jobUID, job.Namespace, uncreatedWaiting(kubeletCreateText), now.Add(-time.Hour))
	got := FailureMessage(context.Background(), fakeClient(job, pod), job, nil)
	want := "The image was pulled, but its container could not be created. If the image sets a USER, check that the image has that user; the pre-deploy command never ran"
	if got != want {
		t.Fatalf("message = %q, want %q", got, want)
	}
}

// The initial deploy hook's Job shares the plane: its failure names the hook.
func TestCreateFailureWordsTheHook(t *testing.T) {
	now := time.Date(2026, 12, 31, 7, 8, 0, 0, time.UTC)
	job := failedJob("")
	job.Status.Conditions = nil
	job.Labels = map[string]string{LabelStep: string(StepInitialDeployHook)}
	pod := scheduledWaitingPod(jobUID, job.Namespace, uncreatedWaiting(kubeletCreateText), now.Add(-time.Hour))
	got := CreateFailure(context.Background(), fakeClient(job, pod), job, now)
	if !strings.Contains(got, "the initial deploy hook never ran") || strings.Contains(got, "pre-deploy command") {
		t.Fatalf("message = %q, want hook wording", got)
	}
}
