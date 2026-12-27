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

package controller

import (
	"encoding/json"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m998 t002: an AppJob runs as one Kubernetes Job built from its App's
// served release and saved configuration, on its own plan, with no disk and no
// traffic, and nothing the App's own reconcile does touches it. The API server
// here has no Job controller or garbage collector, so a Job's state is written
// by hand and a deleted Job keeps no pods to stop.
var _ = Describe("One-off jobs (AppJob)", func() {
	const servedImage = "registry.test/web@sha256:1111111111111111111111111111111111111111111111111111111111111111"

	type fixture struct {
		apps *AppReconciler
		jobs *AppJobReconciler
		app  *appv1alpha1.App
	}
	// setUp creates a web App whose release 1 served servedImage, with a
	// saved env var in its own env Secret and a disk.
	setUp := func(name string) fixture {
		GinkgoHelper()
		env := &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name + "-env", Namespace: "default"},
			Data:       map[string][]byte{"GREETING": []byte("old")},
		}
		Expect(k8sClient.Create(ctx, env)).To(Succeed())
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{labelAppID: "srv-" + name}},
			Spec: appv1alpha1.AppSpec{
				Image: servedImage, Tier: "starter", Port: 8080,
				Env:           []appv1alpha1.EnvVar{{Name: "LITERAL", Value: "one"}},
				EnvFromSecret: name + "-env",
				Disk:          &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10},
			},
		}
		Expect(k8sClient.Create(ctx, app)).To(Succeed())
		app.Status.ActiveRevision = "rev-1"
		app.Status.Image = servedImage
		Expect(k8sClient.Status().Update(ctx, app)).To(Succeed())
		tmpl, err := json.Marshal(corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: servedImage}}}})
		Expect(err).NotTo(HaveOccurred())
		spec, err := json.Marshal(appv1alpha1.ReleaseRecordSpec{Version: 1})
		Expect(err).NotTo(HaveOccurred())
		Expect(k8sClient.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.ReleaseRecordName(name, 1), Namespace: "default"},
			Data:       map[string][]byte{appv1alpha1.ReleaseRecordPodTemplateKey: tmpl, appv1alpha1.ReleaseRecordSpecKey: spec},
		})).To(Succeed())
		apps := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, Registry: "zot.test:5000"}
		return fixture{apps: apps, jobs: &AppJobReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Apps: apps}, app: app}
	}
	newCommand := func(f fixture, id, command, tier string) *appv1alpha1.AppJob {
		GinkgoHelper()
		job := &appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: f.app.Namespace, Finalizers: []string{appv1alpha1.AppJobFinalizer},
				OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: f.app.Name, UID: f.app.UID}}},
			Spec: appv1alpha1.AppJobSpec{
				AppName: f.app.Name, Kind: appv1alpha1.AppJobKindCommand, Command: command, Tier: tier, ConfigSnapshot: true,
				Release: appv1alpha1.AppJobRelease{Generation: 1},
			},
		}
		Expect(k8sClient.Create(ctx, job)).To(Succeed())
		return job
	}
	readSecret := func(name string) *corev1.Secret {
		GinkgoHelper()
		var secret corev1.Secret
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: name}, &secret)).To(Succeed())
		return &secret
	}
	writeCopy := func(job *appv1alpha1.AppJob, name string, data map[string][]byte) {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: job.Namespace,
				Labels:          map[string]string{appv1alpha1.LabelJob: job.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(job, appv1alpha1.SchemeGroupVersion.WithKind("AppJob"))}},
			Immutable: new(true), Data: data,
		})).To(Succeed())
	}
	// Publish the API's immutable copies and finally its configuration record.
	create := func(f fixture, id, command, tier string) *appv1alpha1.AppJob {
		GinkgoHelper()
		job := newCommand(f, id, command, tier)
		config := f.app.SavedJobConfig()
		raw, err := json.Marshal(config)
		Expect(err).NotTo(HaveOccurred())
		for source, name := range config.PinSources(job) {
			writeCopy(job, name, readSecret(source).Data)
		}
		writeCopy(job, job.ConfigSecretName(), map[string][]byte{appv1alpha1.AppJobConfigKey: raw})
		return job
	}
	reconcileJob := func(f fixture, id string) {
		GinkgoHelper()
		_, err := f.jobs.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Namespace: f.app.Namespace, Name: id}})
		Expect(err).NotTo(HaveOccurred())
	}
	kubeJob := func(id string) *batchv1.Job {
		GinkgoHelper()
		kj := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: id}, kj)).To(Succeed())
		return kj
	}
	appJob := func(id string) *appv1alpha1.AppJob {
		GinkgoHelper()
		job := &appv1alpha1.AppJob{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: id}, job)).To(Succeed())
		return job
	}
	copiedEnv := func(kj *batchv1.Job) string {
		GinkgoHelper()
		froms := kj.Spec.Template.Spec.Containers[0].EnvFrom
		Expect(froms).To(HaveLen(1))
		return string(readSecret(froms[0].SecretRef.Name).Data["GREETING"])
	}

	It("runs the served release's image on the job's plan, with no disk, no traffic and a 30-day deadline", func() {
		f := setUp("appjob-shape")
		create(f, "job-shape00000000000000001", "echo hi", "standard")
		reconcileJob(f, "job-shape00000000000000001")

		kj := kubeJob("job-shape00000000000000001")
		pod := kj.Spec.Template
		Expect(pod.Spec.Containers).To(HaveLen(1))
		c := pod.Spec.Containers[0]
		Expect(c.Name).To(Equal(appContainerName))
		Expect(c.Image).To(Equal(servedImage))
		Expect(c.Command).To(Equal([]string{"echo", "hi"}), "a Docker image service's command runs as its Docker Command does")
		Expect(c.Resources).To(Equal(resourcesForTier("standard")), "the job's plan, not the service's starter")
		Expect(c.Ports).To(BeEmpty())
		Expect(c.ReadinessProbe).To(BeNil())
		for _, v := range pod.Spec.Volumes {
			Expect(v.PersistentVolumeClaim).To(BeNil(), "a job never mounts its service's disk")
		}
		Expect(pod.Labels).To(HaveKeyWithValue(execution.LabelPrivateNetwork, execution.PrivateNetworkSendOnly))
		Expect(pod.Labels).To(HaveKeyWithValue(appv1alpha1.LabelJob, "job-shape00000000000000001"))
		Expect(pod.Labels).To(HaveKeyWithValue(appv1alpha1.LabelComponent, appv1alpha1.ComponentJob))
		Expect(pod.Labels).To(HaveKeyWithValue(labelApp, f.app.Name))
		Expect(pod.Labels).NotTo(HaveKey(labelAppID), "the service's Services select bex.co/app-id")
		Expect(pod.Labels).To(HaveKeyWithValue(execution.LabelAppUID, string(f.app.UID)), "what bex-api ties the pod's Managed OIDC tokens to")
		Expect(pod.Labels).NotTo(HaveKey(labelRevision))
		Expect(kj.Labels).NotTo(HaveKey(labelApp), "cron history and preemption list Jobs by app.bex.co/app")
		Expect(*kj.Spec.ActiveDeadlineSeconds).To(Equal(int64(30 * 24 * 60 * 60)))
		Expect(*kj.Spec.BackoffLimit).To(BeZero())
		Expect(pod.Spec.RestartPolicy).To(Equal(corev1.RestartPolicyNever))
		Expect(metav1.GetControllerOf(kj).Kind).To(Equal("App"))
		Expect(kj.OwnerReferences).To(ContainElement(HaveField("Kind", "AppJob")))
		Expect(copiedEnv(kj)).To(Equal("old"))
		Expect(c.Env).To(ContainElement(corev1.EnvVar{Name: "LITERAL", Value: "one"}))

		job := appJob("job-shape00000000000000001")
		Expect(job.Status.Phase).To(Equal(appv1alpha1.AppJobPending))
		Expect(job.Status.JobName).To(Equal(kj.Name))
		Expect(job.Status.Image).To(Equal(servedImage))
		Expect(job.Finalizers).To(ContainElement(appv1alpha1.AppJobFinalizer))
	})

	It("uses creation-time variables, groups and files even when the first reconcile is delayed", func() {
		f := setUp("appjob-snapshot")
		app := f.app
		app.Spec.Env = append(app.Spec.Env, appv1alpha1.EnvVar{Name: "DB", ValueFrom: &appv1alpha1.EnvVarSource{
			SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "live-db", Key: "uri"},
		}})
		app.Spec.EnvFromSecrets = []string{"appjob-group-env"}
		app.Spec.FilesFromSecrets = []string{app.Name + "-files", "appjob-group-files"}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		for name, value := range map[string]string{
			"appjob-group-env": "group-old", "appjob-group-files": "group-file-old", app.Name + "-files": "file-old",
		} {
			Expect(k8sClient.Create(ctx, &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: app.Namespace, Name: name},
				Data:       map[string][]byte{"GREETING": []byte(value)},
			})).To(Succeed())
		}
		before := create(f, "job-snap000000000000000001", "env", "starter")
		for name, value := range map[string]string{
			app.Name + "-env": "new", "appjob-group-env": "group-new", "appjob-group-files": "group-file-new", app.Name + "-files": "file-new",
		} {
			secret := readSecret(name)
			secret.Data["GREETING"] = []byte(value)
			Expect(k8sClient.Update(ctx, secret)).To(Succeed())
		}
		app.Spec.Env[0].Value = "two"
		app.Spec.EnvFromSecret = ""
		app.Annotations = map[string]string{appv1alpha1.PendingEnvSecretAnnotation: app.Name + "-env", appv1alpha1.PendingFilesSecretAnnotation: app.Name + "-files"}
		app.Spec.FilesFromSecrets = []string{"appjob-group-files"}
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		after := create(f, "job-snap000000000000000002", "env", "starter")

		// Both links disappear before either job has reconciled.
		app.Spec.EnvFromSecrets, app.Spec.FilesFromSecrets = nil, nil
		app.Annotations = nil
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		check := func(job *appv1alpha1.AppJob, literal, value string) {
			GinkgoHelper()
			reconcileJob(f, job.Name)
			pod := kubeJob(job.Name).Spec.Template.Spec
			c := pod.Containers[0]
			Expect(c.Env).To(ContainElement(corev1.EnvVar{Name: "LITERAL", Value: literal}))
			Expect(c.Env).To(ContainElement(corev1.EnvVar{Name: "DB", ValueFrom: &corev1.EnvVarSource{
				SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "live-db"}, Key: "uri"},
			}}))
			Expect(c.EnvFrom).To(HaveLen(2))
			expectCopy := func(name, want string) {
				GinkgoHelper()
				copyOf := readSecret(name)
				Expect(metav1.IsControlledBy(copyOf, job)).To(BeTrue())
				Expect(string(copyOf.Data["GREETING"])).To(Equal(want))
			}
			expectCopy(c.EnvFrom[0].SecretRef.Name, "group-"+value)
			expectCopy(c.EnvFrom[1].SecretRef.Name, value)
			Expect(pod.Volumes).To(HaveLen(1))
			files := pod.Volumes[0].Projected.Sources
			Expect(files).To(HaveLen(2))
			expectCopy(files[0].Secret.Name, "group-file-"+value)
			expectCopy(files[1].Secret.Name, "file-"+value)
		}
		check(before, "one", "old")
		check(after, "two", "new")

		// A retry rebuilding the template must select the same job inputs
		// after even the original service Secret has gone away.
		Expect(k8sClient.Delete(ctx, readSecret(app.Name+"-env"))).To(Succeed())
		retry, _, err := f.apps.appJobPodTemplate(ctx, app, before)
		Expect(err).NotTo(HaveOccurred())
		Expect(retry.Spec.Containers[0].EnvFrom).To(Equal(kubeJob(before.Name).Spec.Template.Spec.Containers[0].EnvFrom))
	})

	It("waits for the record, then fails a stranded capture and removes only its own copies", func() {
		f := setUp("appjob-incomplete")
		job := newCommand(f, "job-incomplete", "env", "starter")
		writeCopy(job, job.ConfigSecretName()+"-0", nil)
		foreign := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Namespace: job.Namespace, Name: job.ConfigSecretName(), Labels: map[string]string{appv1alpha1.LabelJob: job.Name},
		}, Immutable: new(true), Data: map[string][]byte{appv1alpha1.AppJobConfigKey: []byte("{}")}}
		Expect(k8sClient.Create(ctx, foreign)).To(Succeed())
		reconcileJob(f, job.Name)
		Expect(appJob(job.Name).Status.Phase.Terminal()).To(BeFalse())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}))).To(BeTrue())
		f.jobs.Now = func() time.Time { return job.CreationTimestamp.Add(3 * time.Minute) }
		reconcileJob(f, job.Name)
		Expect(appJob(job.Name).Status.Phase).To(Equal(appv1alpha1.AppJobFailed))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{Namespace: job.Namespace, Name: job.ConfigSecretName() + "-0"}, &corev1.Secret{}))).To(BeTrue())
		Expect(readSecret(foreign.Name).UID).To(Equal(foreign.UID))
	})

	It("drops a complete snapshot on cancellation before first reconcile", func() {
		f := setUp("appjob-early-cancel")
		job := create(f, "job-early-cancel", "env", "starter")
		Expect(k8sClient.Delete(ctx, job)).To(Succeed())
		reconcileJob(f, job.Name)
		var copies corev1.SecretList
		Expect(k8sClient.List(ctx, &copies, client.MatchingLabels{appv1alpha1.LabelJob: job.Name})).To(Succeed())
		Expect(copies.Items).To(BeEmpty())
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}))).To(BeTrue())
	})

	It("mirrors the run onto the AppJob and drops its configuration copies when it ends", func() {
		f := setUp("appjob-status")
		create(f, "job-stat000000000000000001", "exit 3", "starter")
		reconcileJob(f, "job-stat000000000000000001")
		kj := kubeJob("job-stat000000000000000001")
		copyName := kj.Spec.Template.Spec.Containers[0].EnvFrom[0].SecretRef.Name

		started := metav1.NewTime(time.Now().Add(-90 * time.Second).Truncate(time.Second))
		finished := metav1.NewTime(started.Add(80 * time.Second))
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: kj.Name + "-abcde", Namespace: "default", Labels: kj.Spec.Template.Labels},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: servedImage}}},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: appContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: started}}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		reconcileJob(f, kj.Name)
		job := appJob(kj.Name)
		Expect(job.Status.Phase).To(Equal(appv1alpha1.AppJobRunning))
		Expect(job.Status.StartedAt.Time).To(BeTemporally("==", started.Time))

		pod.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: appContainerName, State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{ExitCode: 3, StartedAt: started, FinishedAt: finished}}}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
		kj.Status.StartTime = &started
		kj.Status.Conditions = []batchv1.JobCondition{
			{Type: batchv1.JobFailureTarget, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded, LastTransitionTime: finished},
			{Type: batchv1.JobFailed, Status: corev1.ConditionTrue, Reason: batchv1.JobReasonBackoffLimitExceeded, LastTransitionTime: finished},
		}
		Expect(k8sClient.Status().Update(ctx, kj)).To(Succeed())
		reconcileJob(f, kj.Name)

		job = appJob(kj.Name)
		Expect(job.Status.Phase).To(Equal(appv1alpha1.AppJobFailed))
		Expect(job.Status.Reason).To(Equal("NonZeroExit"))
		Expect(*job.Status.ExitCode).To(Equal(int32(3)))
		Expect(job.Status.FinishedAt.Time).To(BeTemporally("==", finished.Time))
		err := k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: copyName}, &corev1.Secret{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "an ended job's configuration copy is deleted")
	})

	It("ends a job whose image still cannot be pulled 30 minutes after its pod was scheduled, but never cuts a retry", func() {
		f := setUp("appjob-pull-limit")
		create(f, "job-pull000000000000000001", "exit 0", "starter")
		reconcileJob(f, "job-pull000000000000000001")
		kj := kubeJob("job-pull000000000000000001")
		copyName := kj.Spec.Template.Spec.Containers[0].EnvFrom[0].SecretRef.Name

		scheduled := metav1.NewTime(time.Now().Truncate(time.Second))
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: kj.Name + "-abcde", Namespace: "default", Labels: kj.Spec.Template.Labels},
			Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: servedImage}}},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodScheduled, Status: corev1.ConditionTrue, LastTransitionTime: scheduled}}
		const cause = "429 Too Many Requests"
		observeAt := func(after time.Duration, reason, message string) {
			GinkgoHelper()
			pod.Status.ContainerStatuses = []corev1.ContainerStatus{{
				Name: appContainerName, Image: servedImage,
				State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{Reason: reason, Message: message}},
			}}
			Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
			f.jobs.Now = func() time.Time { return scheduled.Add(after) }
			reconcileJob(f, kj.Name)
		}
		expectPending := func(why string) {
			GinkgoHelper()
			status := appJob(kj.Name).Status
			Expect(status.Phase).To(Equal(appv1alpha1.AppJobPending), why)
			Expect(status.Reason+status.Message).To(BeEmpty(), why)
			kubeJob(kj.Name)
		}
		event := func(reason string, after time.Duration) {
			GinkgoHelper()
			Expect(k8sClient.Create(ctx, &corev1.Event{
				ObjectMeta: metav1.ObjectMeta{Name: pod.Name + "." + strings.ToLower(reason), Namespace: "default"},
				InvolvedObject: corev1.ObjectReference{Kind: "Pod", Namespace: "default", Name: pod.Name, UID: pod.UID,
					FieldPath: "spec.containers{" + appContainerName + "}"},
				Reason: reason, Type: corev1.EventTypeNormal, LastTimestamp: metav1.NewTime(scheduled.Add(after)),
			})).To(Succeed())
		}

		observeAt(29*time.Minute, "ErrImagePull", cause)
		expectPending("before the limit")
		observeAt(31*time.Minute, imagePullBackOff, "Back-off pulling image: ErrImagePull: "+cause)
		expectPending("in back-off, whose next attempt may be running")
		event("Pulling", 35*time.Minute)
		observeAt(36*time.Minute, "ErrImagePull", cause)
		expectPending("while a retry runs under the last error")

		event("Failed", 37*time.Minute)
		observeAt(37*time.Minute, "ErrImagePull", cause)
		status := appJob(kj.Name).Status
		Expect(status.Phase).To(Equal(appv1alpha1.AppJobFailed))
		Expect(status.Reason).To(Equal(appv1alpha1.AppJobReasonImagePullFailed))
		Expect(status.Message).To(HavePrefix("The job's image could not be pulled: "))
		Expect(status.Message).To(ContainSubstring("registry.test"))
		Expect(status.Message).To(ContainSubstring("rate"))
		Expect(status.StartedAt).To(BeNil(), "a job that never started is not billed")
		Expect(status.FinishedAt.Time).To(BeTemporally("==", scheduled.Add(37*time.Minute)))
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKeyFromObject(kj), &batchv1.Job{}))).To(BeTrue(), "the Job is deleted")
		Expect(apierrors.IsNotFound(k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: copyName}, &corev1.Secret{}))).To(BeTrue())
	})

	// w6/m1000 t001: an ephemeral shell is the same release and plan running
	// bex's idle helper in place of the start command.
	for _, imageVolume := range []bool{true, false} {
		It("runs an ephemeral shell as the idle helper on the release's plan, with no disk, no traffic and a 24-hour deadline", func() {
			name := "appjob-shell-install"
			if imageVolume {
				name = "appjob-shell-volume"
			}
			f := setUp(name)
			f.apps.BackupHelperImage = "ghcr.io/bex-co/bex-operator@sha256:" + strings.Repeat("2", 64)
			f.apps.HealthProbeImageVolume = imageVolume
			id := "job-" + strings.TrimPrefix(name, "appjob-")
			shell := &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: "default"},
				Spec: appv1alpha1.AppJobSpec{
					AppName: f.app.Name, Kind: appv1alpha1.AppJobKindShell, Tier: "standard",
					Release: appv1alpha1.AppJobRelease{Generation: 1},
				},
			}
			Expect(k8sClient.Create(ctx, shell)).To(Succeed(), "a shell has no command")
			reconcileJob(f, id)

			kj := kubeJob(id)
			pod := kj.Spec.Template
			c := pod.Spec.Containers[0]
			Expect(c.Image).To(Equal(servedImage), "an image with no shell still starts: the helper is the process")
			Expect(c.Command).To(Equal([]string{appv1alpha1.SSHHelperPath, "idle"}))
			Expect(c.Args).To(BeEmpty())
			Expect(c.Resources).To(Equal(resourcesForTier("standard")))
			Expect(c.Ports).To(BeEmpty())
			Expect(c.ReadinessProbe).To(BeNil())
			Expect(c.VolumeMounts).To(ContainElement(healthProbeMount(imageVolume)))
			var helper *corev1.Volume
			for i, v := range pod.Spec.Volumes {
				Expect(v.PersistentVolumeClaim).To(BeNil(), "a shell never mounts its service's disk")
				if v.Name == healthProbeVolumeName {
					helper = &pod.Spec.Volumes[i]
				}
			}
			Expect(helper).NotTo(BeNil())
			if imageVolume {
				Expect(helper.Image).NotTo(BeNil())
				Expect(pod.Spec.InitContainers).To(BeEmpty())
			} else {
				Expect(pod.Spec.InitContainers).To(HaveLen(1))
				Expect(pod.Spec.InitContainers[0].Name).To(Equal(healthProbeInitName))
			}
			Expect(pod.Labels).To(HaveKeyWithValue(execution.LabelPrivateNetwork, execution.PrivateNetworkSendOnly))
			Expect(pod.Labels).To(HaveKeyWithValue(appv1alpha1.LabelJob, id))
			Expect(pod.Labels).NotTo(HaveKey(labelAppID), "the service's Services select bex.co/app-id")
			Expect(pod.Labels).To(HaveKeyWithValue(execution.LabelAppUID, string(f.app.UID)), "what bex-api ties the pod's Managed OIDC tokens to")
			Expect(*kj.Spec.ActiveDeadlineSeconds).To(Equal(int64(24 * 60 * 60)))
			Expect(*kj.Spec.BackoffLimit).To(BeZero())

			// Running, it reports its pod for the gateway to open a shell in.
			started := metav1.NewTime(time.Now().Add(-5 * time.Second).Truncate(time.Second))
			p := &corev1.Pod{
				ObjectMeta: metav1.ObjectMeta{Name: id + "-abcde", Namespace: "default", Labels: pod.Labels},
				Spec:       corev1.PodSpec{Containers: []corev1.Container{{Name: appContainerName, Image: servedImage}}},
			}
			Expect(k8sClient.Create(ctx, p)).To(Succeed())
			p.Status.ContainerStatuses = []corev1.ContainerStatus{{Name: appContainerName, State: corev1.ContainerState{Running: &corev1.ContainerStateRunning{StartedAt: started}}}}
			Expect(k8sClient.Status().Update(ctx, p)).To(Succeed())
			reconcileJob(f, id)
			job := appJob(id)
			Expect(job.Status.Phase).To(Equal(appv1alpha1.AppJobRunning))
			Expect(job.Status.PodName).To(Equal(p.Name))

			// Deleting the AppJob ends the session's instance.
			Expect(k8sClient.Delete(ctx, job)).To(Succeed())
			reconcileJob(f, id)
			err := k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: id}, &batchv1.Job{})
			if err == nil {
				Expect(kubeJob(id).DeletionTimestamp).NotTo(BeNil())
			} else {
				Expect(apierrors.IsNotFound(err)).To(BeTrue())
			}
		})
	}

	It("refuses a command job with no command", func() {
		f := setUp("appjob-nocmd")
		err := k8sClient.Create(ctx, &appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: "job-nocmd0000000000000001", Namespace: "default"},
			Spec:       appv1alpha1.AppJobSpec{AppName: f.app.Name, Tier: "starter", Release: appv1alpha1.AppJobRelease{Generation: 1}},
		})
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("a command job needs a command"))
	})

	It("is canceled by deleting its AppJob, which deletes its Job", func() {
		f := setUp("appjob-cancel")
		create(f, "job-canc000000000000000001", "sleep 3600", "starter")
		reconcileJob(f, "job-canc000000000000000001")
		kubeJob("job-canc000000000000000001")

		Expect(k8sClient.Delete(ctx, appJob("job-canc000000000000000001"))).To(Succeed())
		reconcileJob(f, "job-canc000000000000000001")

		err := k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: "job-canc000000000000000001"}, &batchv1.Job{})
		if err == nil {
			// No garbage collector here: a background delete leaves the Job
			// marked for deletion.
			Expect(kubeJob("job-canc000000000000000001").DeletionTimestamp).NotTo(BeNil())
		} else {
			Expect(apierrors.IsNotFound(err)).To(BeTrue())
		}
		err = k8sClient.Get(ctx, types.NamespacedName{Namespace: "default", Name: "job-canc000000000000000001"}, &appv1alpha1.AppJob{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue(), "the finalizer lets the canceled AppJob go")
	})

	It("ends a job whose service is gone without running anything", func() {
		f := setUp("appjob-orphan")
		missing := &appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: "job-orph000000000000000001", Namespace: "default"},
			Spec:       appv1alpha1.AppJobSpec{AppName: "appjob-missing", Command: "echo hi", Tier: "starter", Release: appv1alpha1.AppJobRelease{Generation: 1}},
		}
		Expect(k8sClient.Create(ctx, missing)).To(Succeed())
		reconcileJob(f, missing.Name)
		Expect(appJob(missing.Name).Status.Phase).To(Equal(appv1alpha1.AppJobFailed))
		err := k8sClient.Get(ctx, client.ObjectKeyFromObject(missing), &batchv1.Job{})
		Expect(apierrors.IsNotFound(err)).To(BeTrue())
	})

	It("refuses a change to its spec", func() {
		f := setUp("appjob-immutable")
		job := create(f, "job-immu000000000000000001", "echo hi", "starter")
		job.Spec.Command = "echo bye"
		Expect(k8sClient.Update(ctx, job)).NotTo(Succeed())
	})
})

// A cron job's suspend cancels its runs in progress (w5/m775) and a manual
// run preempts the others; neither may reach a one-off job running on it,
// which on Render a suspend leaves running.
var _ = Describe("Suspending a cron job with a one-off job running", func() {
	It("leaves the one-off job's Job in place", func() {
		name := "appjob-cron-suspend"
		nn := types.NamespacedName{Name: name, Namespace: "default"}
		Expect(k8sClient.Create(ctx, &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: nn.Namespace},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "busybox:1.37", Schedule: "* * * * *", Command: "sleep 600", Tier: "starter"},
		})).To(Succeed())
		apps := &AppReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Mode: ModeKubernetes, Registry: "zot.test:5000"}
		pass := func() {
			GinkgoHelper()
			_, err := apps.Reconcile(ctx, reconcile.Request{NamespacedName: nn})
			Expect(err).NotTo(HaveOccurred())
		}
		for range 3 {
			pass()
		}
		jobs := &AppJobReconciler{Client: k8sClient, Scheme: k8sClient.Scheme(), Apps: apps}
		job := &appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: "job-cron000000000000000001", Namespace: nn.Namespace},
			Spec: appv1alpha1.AppJobSpec{
				AppName: name, Command: "sleep 3600", Tier: "starter",
				Release: appv1alpha1.AppJobRelease{Generation: 1, Image: "busybox:1.37"},
			},
		}
		Expect(k8sClient.Create(ctx, job)).To(Succeed())
		_, err := jobs.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(job)})
		Expect(err).NotTo(HaveOccurred())
		kj := &batchv1.Job{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), kj)).To(Succeed())
		now := metav1.Now()
		kj.Status.StartTime = &now
		kj.Status.Active = 1
		Expect(k8sClient.Status().Update(ctx, kj)).To(Succeed())

		app := &appv1alpha1.App{}
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.Suspended = true
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass()
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		app.Spec.RunAt = time.Now().UTC().Format(time.RFC3339)
		app.Spec.Suspended = false
		Expect(k8sClient.Update(ctx, app)).To(Succeed())
		pass()

		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(job), kj)).To(Succeed())
		Expect(kj.DeletionTimestamp).To(BeNil(), "a suspend or a manual run never stops a one-off job")
		Expect(k8sClient.Get(ctx, nn, app)).To(Succeed())
		Expect(app.Status.Runs).NotTo(ContainElement(HaveField("Name", job.Name)), "a one-off job is not one of the cron job's runs")
	})
})
