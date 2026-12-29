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

package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// appjob_types.go is the one-off job intent (w6/m998): Render's
// POST /v1/services/{id}/jobs, render.com/docs/one-off-jobs. bex-api writes an
// AppJob; the operator, the only identity allowed to author tenant Pods
// (deploy/gitops/base/operator-workload-admission.yaml), runs it as one
// Kubernetes Job in the App's namespace, as it does a cron job's Trigger Run.
// bex-api never creates a Job or Pod (codex round-9 #2).
//
// A job runs its command on the base service's most recent successful
// release (spec.release) with the configuration saved at job creation,
// copied into Secrets the job owns so a later save changes nothing it
// runs with. It runs on its own plan, never mounts the service's disk, takes no
// traffic, outlives a redeploy or suspend of its service, and stops after 30
// days.

// AppJobKind is what an AppJob runs. A kind field from the start, so
// ephemeral shells (w6/m1000) are a second kind of the same resource.
// +kubebuilder:validation:Enum=command;shell
type AppJobKind string

const (
	// AppJobKindCommand runs spec.command to completion: a one-off job.
	AppJobKindCommand AppJobKind = "command"
	// AppJobKindShell is an ephemeral shell instance (render.com/docs/ssh §
	// Ephemeral shell instances): the release's image, configuration and plan
	// running bex's idle helper instead of the start command, so the pod
	// stays up for the SSH gateway to open a shell in. It takes no traffic,
	// has no disk, and ends when the gateway deletes the AppJob or after
	// AppJobShellDeadlineSeconds.
	AppJobKindShell AppJobKind = "shell"
)

// AppJobPhase is an AppJob's lifecycle, Render's job statuses
// (pending, running, succeeded, failed, canceled).
type AppJobPhase string

const (
	AppJobPending   AppJobPhase = "Pending"
	AppJobRunning   AppJobPhase = "Running"
	AppJobSucceeded AppJobPhase = "Succeeded"
	AppJobFailed    AppJobPhase = "Failed"
	AppJobCanceled  AppJobPhase = "Canceled"
)

// Terminal reports a phase that never changes again.
func (p AppJobPhase) Terminal() bool {
	return p == AppJobSucceeded || p == AppJobFailed || p == AppJobCanceled
}

// Why an AppJob ended without its command's own outcome (status.reason). A
// run that ended on its own takes a cron run's reasons (CronRunReason*):
// NonZeroExit, OOMKilled, Evicted, DeadlineExceeded.
const (
	AppJobReasonServiceNotFound          = "ServiceNotFound"
	AppJobReasonConfigUnavailable        = "ConfigUnavailable"
	AppJobReasonReleaseUnavailable       = "ReleaseUnavailable"
	AppJobReasonProtectedSecretReference = "ProtectedSecretReference"
	AppJobReasonJobLost                  = "JobLost"
	AppJobReasonImagePullFailed          = "ImagePullFailed"
	AppJobReasonContainerCreateFailed    = "ContainerCreateFailed"
	AppJobReasonCanceled                 = "Canceled"
)

// AppJobFinalizer lets the operator stop a run and remove its configuration
// even if the API receives a cancel before the first reconcile.
const AppJobFinalizer = "app.bex.co/appjob"

// AppJobDeadlineSeconds is how long a job may run: "If a one-off job hasn't
// exited after 30 days, Render automatically terminates it"
// (render.com/docs/one-off-jobs).
const AppJobDeadlineSeconds int64 = 30 * 24 * 60 * 60

// AppJobShellDeadlineSeconds is how long an ephemeral shell may live: "Render
// cleans up any ephemeral instance that has been running for 24 hours"
// (render.com/docs/ssh).
const AppJobShellDeadlineSeconds int64 = 24 * 60 * 60

// ComponentJob is LabelComponent's value on a one-off job's Job and pod. The
// component label keeps the pod out of the service's instances (bex-api's
// OwnAppPods, the operator's instancePods), as for a pre-deploy pod.
const ComponentJob = "job"

// LabelJob carries the job's public id (`job-…`) on its Job, its pod and the
// configuration Secrets it owns. The log shipper attributes the pod's lines to
// it (deploy/gitops/base/log-shipper.yaml), so a log read by the job's id
// returns them and a read of its service does not.
const LabelJob = "app.bex.co/job"

// AppJobRelease is the release a job runs, captured by bex-api when the job
// is created.
type AppJobRelease struct {
	// Generation is the base service's most recent successful release
	// generation when the job was created; the job runs that release's image,
	// launched the way that release launches its own command.
	// +kubebuilder:validation:Minimum=1
	Generation int64 `json:"generation"`

	// Image is the image bex-api saw that release serve, used only when the
	// release's record is gone.
	// +optional
	Image string `json:"image,omitempty"`
}

// AppJobSpec is immutable: a job is defined once, when it is created.
// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="an AppJob's spec is immutable"
// +kubebuilder:validation:XValidation:rule="(has(self.kind) && self.kind == 'shell') || (has(self.command) && size(self.command) > 0)",message="a command job needs a command"
type AppJobSpec struct {
	// AppName is the base service: the App, in this namespace, whose release
	// and configuration the job runs.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	AppName string `json:"appName"`

	// Kind is what the job runs.
	// +kubebuilder:default=command
	// +optional
	Kind AppJobKind `json:"kind,omitempty"`

	// Command is Render's startCommand: the command the job runs, launched as
	// the base service launches its own start command. No length cap, like
	// App.spec.startCommand. A shell runs no command: it is empty.
	// +optional
	Command string `json:"command,omitempty"`

	// Tier is the compute tier (lego/types/tiers) the job runs on, resolved
	// by bex-api from Render's planId.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Tier string `json:"tier"`

	// PlanID is Render's plan id for the job (`plan-srv-006`, `plan-crn-003`),
	// as its API answers it.
	// +optional
	// +kubebuilder:validation:MaxLength=63
	PlanID string `json:"planId,omitempty"`

	// ConfigSnapshot requires the immutable configuration Secrets owned by
	// this job. Shells and commands created by older APIs snapshot at startup.
	// +optional
	ConfigSnapshot bool `json:"configSnapshot,omitempty"`

	// Release is the release the job runs.
	Release AppJobRelease `json:"release"`
}

// AppJobStatus mirrors the job's Kubernetes Job.
type AppJobStatus struct {
	// Phase is the job's state, Render's job status.
	// +optional
	Phase AppJobPhase `json:"phase,omitempty"`

	// JobName is the Kubernetes Job the operator created. Empty until it
	// exists, so a Job that disappears after it was created is told apart
	// from one never created.
	// +optional
	JobName string `json:"jobName,omitempty"`

	// Image is the image the job runs, resolved from its release.
	// +optional
	Image string `json:"image,omitempty"`

	// PodName is the pod a shell's session is opened in, set once that pod
	// is running.
	// +optional
	PodName string `json:"podName,omitempty"`

	// StartedAt is when the job's command started running.
	// +optional
	StartedAt *metav1.Time `json:"startedAt,omitempty"`

	// FinishedAt is when it ended: exited, timed out, or was canceled.
	// +optional
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`

	// ExitCode is the command's exit status, once it exited.
	// +optional
	ExitCode *int32 `json:"exitCode,omitempty"`

	// Reason is a stable word for why a job ended Failed or Canceled
	// (NonZeroExit, DeadlineExceeded, OOMKilled, Canceled, ...).
	// +optional
	Reason string `json:"reason,omitempty"`

	// Message explains Reason in the service owner's terms.
	// +optional
	Message string `json:"message,omitempty"`

	// MemoryLimit is the app container's memory limit (e.g. "512Mi", "2Gi")
	// when Reason is OOMKilled, captured from the killed pod's spec so later
	// plan changes never rewrite historical OOM events (w38/m1052).
	// +kubebuilder:validation:MaxLength=32
	// +optional
	MemoryLimit string `json:"memoryLimit,omitempty"`

	// EvictionReason is the bounded kubelet message when Reason is Evicted
	// (e.g. ephemeral storage limit or node pressure), which the control plane
	// maps onto Render's evictionReason (w38/m1052).
	// +kubebuilder:validation:MaxLength=256
	// +optional
	EvictionReason string `json:"evictionReason,omitempty"`
}

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.spec.appName`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// AppJob is a one-off job: a command run on a service's release, as a
// Kubernetes Job the operator owns.
type AppJob struct {
	metav1.TypeMeta `json:",inline"`
	// +optional
	metav1.ObjectMeta `json:"metadata,omitzero"`

	// +required
	Spec AppJobSpec `json:"spec"`
	// +optional
	Status AppJobStatus `json:"status,omitzero"`
}

// +kubebuilder:object:root=true

// AppJobList contains a list of AppJob.
type AppJobList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitzero"`
	Items           []AppJob `json:"items"`
}

func init() {
	SchemeBuilder.Register(&AppJob{}, &AppJobList{})
}
