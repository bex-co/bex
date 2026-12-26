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
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const jobSecretsNamespace = "tea-jobs"

// jobRun is one way a one-off job reaches the operator.
type jobRun struct {
	name     string
	kind     appv1alpha1.AppJobKind
	snapshot bool // bex-api saved its configuration when it was created
}

var jobRuns = []jobRun{
	{"command with a saved configuration", appv1alpha1.AppJobKindCommand, true},
	{"command without one", appv1alpha1.AppJobKindCommand, false},
	{"ephemeral shell", appv1alpha1.AppJobKindShell, false},
}

// jobSecrets is a namespace holding an App, its Secrets and one job of it.
type jobSecrets struct {
	t    *testing.T
	cl   client.Client
	jobs *AppJobReconciler
	app  *appv1alpha1.App
	job  *appv1alpha1.AppJob
	// failRead names a Secret whose reads fail.
	failRead string
}

func jobSecret(name string, protected bool) *corev1.Secret {
	secret := envSecret(jobSecretsNamespace, name, map[string]string{"value": name})
	if protected {
		secret.Labels = map[string]string{appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount}
	}
	return secret
}

func newJobSecrets(t *testing.T, run jobRun, configure func(*appv1alpha1.App), secrets ...*corev1.Secret) *jobSecrets {
	t.Helper()
	h := &jobSecrets{t: t}
	h.app = &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: jobSecretsNamespace, UID: "uid-web",
			Labels: map[string]string{labelWorkspace: jobSecretsNamespace}},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: "nginx:1", Tier: "starter", Port: 8080},
	}
	configure(h.app)
	h.job = &appv1alpha1.AppJob{
		ObjectMeta: metav1.ObjectMeta{Name: "job-1", Namespace: jobSecretsNamespace, UID: "uid-job",
			CreationTimestamp: metav1.Now(), Finalizers: []string{appv1alpha1.AppJobFinalizer},
			OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: h.app.Name, UID: h.app.UID}}},
		Spec: appv1alpha1.AppJobSpec{AppName: h.app.Name, Kind: run.kind, Tier: "starter", ConfigSnapshot: run.snapshot,
			Release: appv1alpha1.AppJobRelease{Generation: 1, Image: "nginx:1"}},
	}
	if run.kind == appv1alpha1.AppJobKindCommand {
		h.job.Spec.Command = "true"
	}
	objects := append(make([]client.Object, 0, 2+len(secrets)), h.app, h.job)
	for _, secret := range secrets {
		objects = append(objects, secret)
	}
	scheme := protectedSecretScheme(t)
	h.cl = fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).
		WithStatusSubresource(&appv1alpha1.App{}, &appv1alpha1.AppJob{}).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, isSecret := obj.(*corev1.Secret); isSecret && key.Name == h.failRead {
					return apierrors.NewInternalError(errors.New("etcd leader changed"))
				}
				return c.Get(ctx, key, obj, opts...)
			},
		}).Build()
	h.jobs = &AppJobReconciler{Client: h.cl, Scheme: scheme, Apps: &AppReconciler{
		Client: h.cl, BuildClient: h.cl, Scheme: scheme, Mode: ModeKubernetes, Registry: "zot.test:5000",
		BackupHelperImage:      "ghcr.io/bex-co/bex-operator@sha256:" + strings.Repeat("2", 64),
		DiskSnapshots:          DiskSnapshotStore{S3Secret: "bex-disk-snapshot", AgeSecret: "bex-disk-snapshot-age"},
		DatastoreBackupSecrets: []string{"bex-db-backup-s3", "bex-kv-backup-s3"},
	}}
	if run.snapshot {
		h.saveConfig()
	}
	return h
}

// saveConfig writes what bex-api does when it creates a job: an immutable copy
// of each source the App names, then the record of them. The copies carry no
// label of their sources.
func (h *jobSecrets) saveConfig() {
	h.t.Helper()
	config := h.app.SavedJobConfig()
	raw, err := json.Marshal(config)
	if err != nil {
		h.t.Fatal(err)
	}
	write := func(name string, data map[string][]byte) {
		h.t.Helper()
		if err := h.cl.Create(h.t.Context(), &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: h.job.Namespace, Labels: map[string]string{appv1alpha1.LabelJob: h.job.Name},
				OwnerReferences: []metav1.OwnerReference{*metav1.NewControllerRef(h.job, appv1alpha1.SchemeGroupVersion.WithKind("AppJob"))}},
			Immutable: new(true), Data: data,
		}); err != nil {
			h.t.Fatal(err)
		}
	}
	for source, name := range config.PinSources(h.job) {
		write(name, map[string][]byte{"value": []byte(source)})
	}
	write(h.job.ConfigSecretName(), map[string][]byte{appv1alpha1.AppJobConfigKey: raw})
}

func (h *jobSecrets) reconcile() error {
	_, err := h.jobs.Reconcile(h.t.Context(), reconcile.Request{NamespacedName: client.ObjectKeyFromObject(h.job)})
	return err
}

// state reads the job back, with its Kubernetes Job, or nil when it has none.
func (h *jobSecrets) state() (*appv1alpha1.AppJob, *batchv1.Job) {
	h.t.Helper()
	job, run := &appv1alpha1.AppJob{}, &batchv1.Job{}
	if err := h.cl.Get(h.t.Context(), client.ObjectKeyFromObject(h.job), job); err != nil {
		h.t.Fatal(err)
	}
	if err := h.cl.Get(h.t.Context(), client.ObjectKeyFromObject(h.job), run); apierrors.IsNotFound(err) {
		return job, nil
	} else if err != nil {
		h.t.Fatal(err)
	}
	return job, run
}

func (h *jobSecrets) expectRefused() {
	h.t.Helper()
	if err := h.reconcile(); err != nil {
		h.t.Fatalf("a refusal must end the job, not retry it: %v", err)
	}
	job, run := h.state()
	if run != nil {
		h.t.Fatal("a Kubernetes Job was created")
	}
	if job.Status.Phase != appv1alpha1.AppJobFailed || job.Status.Reason != appv1alpha1.AppJobReasonProtectedSecretReference || job.Status.Message == "" {
		h.t.Fatalf("job status = %+v, want Failed/%s with a message", job.Status, appv1alpha1.AppJobReasonProtectedSecretReference)
	}
	var copies corev1.SecretList
	if err := h.cl.List(h.t.Context(), &copies, client.MatchingLabels{appv1alpha1.LabelJob: h.job.Name}); err != nil {
		h.t.Fatal(err)
	}
	if len(copies.Items) != 0 {
		h.t.Fatalf("%d configuration copies outlived the refused job", len(copies.Items))
	}
}

// TestJobIsRefusedTheSecretsItsServiceIs pins that a one-off job runs under
// its App's Secret rule: whatever way the App names a platform Secret, and
// whether the label or only the configured name marks it, nothing runs.
func TestJobIsRefusedTheSecretsItsServiceIs(t *testing.T) {
	const labeled, namedOnly = "platform-credential", "bex-disk-snapshot"
	secrets := []*corev1.Secret{jobSecret(labeled, true), jobSecret(namedOnly, false)}
	for field, set := range secretMountFields {
		for _, secret := range []string{labeled, namedOnly} {
			name := func(a *appv1alpha1.App) { set(a, secret) }
			for _, run := range jobRuns {
				t.Run(run.name+"/"+field+"/"+secret, func(t *testing.T) {
					newJobSecrets(t, run, name, secrets...).expectRefused()
				})
			}
			// The job keeps the configuration it was created with, so an App
			// that no longer names the Secret does not clear it.
			t.Run("saved configuration only/"+field+"/"+secret, func(t *testing.T) {
				h := newJobSecrets(t, jobRuns[0], name, secrets...)
				h.app.Annotations, h.app.Spec.Env, h.app.Spec.EnvFromSecret = nil, nil, ""
				h.app.Spec.EnvFromSecrets, h.app.Spec.FilesFromSecrets = nil, nil
				if err := h.cl.Update(t.Context(), h.app); err != nil {
					t.Fatal(err)
				}
				h.expectRefused()
			})
			// Nor does a clean saved configuration clear an App that names it now.
			t.Run("service only/"+field+"/"+secret, func(t *testing.T) {
				h := newJobSecrets(t, jobRuns[0], func(*appv1alpha1.App) {}, secrets...)
				name(h.app)
				if err := h.cl.Update(t.Context(), h.app); err != nil {
					t.Fatal(err)
				}
				h.expectRefused()
			})
		}
	}
}

// TestJobReadsConnectionSecretsNotPrivateKeys is
// TestServicesReadConnectionSecretsNotPrivateKeys for a one-off job.
func TestJobReadsConnectionSecretsNotPrivateKeys(t *testing.T) {
	keys, connections := controllerSecrets(jobSecretsNamespace)
	secrets := slices.Concat(keys, connections)
	for _, run := range jobRuns {
		for _, field := range []string{"envFromSecrets", "filesFromSecrets", "env secretKeyRef"} {
			for _, secret := range keys {
				t.Run(run.name+"/"+field+"/"+secret.Name, func(t *testing.T) {
					newJobSecrets(t, run, func(a *appv1alpha1.App) { secretMountFields[field](a, secret.Name) }, secrets...).expectRefused()
				})
			}
			for _, secret := range connections {
				t.Run(run.name+"/"+field+"/"+secret.Name, func(t *testing.T) {
					h := newJobSecrets(t, run, func(a *appv1alpha1.App) { secretMountFields[field](a, secret.Name) }, secrets...)
					if err := h.reconcile(); err != nil {
						t.Fatal(err)
					}
					if job, started := h.state(); started == nil {
						t.Fatalf("the job did not start: %+v", job.Status)
					}
				})
			}
		}
	}
}

// ordinaryPullSecret is App web's own pull Secret for one registry credential.
var ordinaryPullSecret = appv1alpha1.ExternalRegistryPullSecretName("web", "rgc-cv0a1b2c3d4e5f6g7h8i")

// ordinaryApp names every kind of Secret a service legitimately does.
func ordinaryApp(a *appv1alpha1.App) {
	a.Spec.EnvFromSecret = "web-env"
	a.Spec.EnvFromSecrets = []string{"evg-1-env"}
	a.Spec.FilesFromSecrets = []string{"evg-1-files", "web-files"}
	a.Spec.Env = []appv1alpha1.EnvVar{{Name: "PLAIN", Value: "1"}, secretKeyRef("DATABASE_URL", "dpg-1-app"), secretKeyRef("REDIS_URL", "red-1")}
	a.Spec.CloneSecret = appv1alpha1.CloneSecretName(a.Name)
	a.Spec.ExternalRegistryPullSecret = ordinaryPullSecret
	a.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 10}
}

// ordinarySecrets are ordinaryApp's Secrets beside the platform's own, as a
// workspace namespace holds them.
func ordinarySecrets() []*corev1.Secret {
	named := []string{"web-env", "evg-1-env", "evg-1-files", "web-files", "dpg-1-app", "red-1"}
	platform := []string{
		appv1alpha1.CloneSecretName("web"), ordinaryPullSecret, "web-oidc", "red-1-platform",
		"bex-disk-snapshot", "bex-disk-snapshot-age", "bex-db-backup-s3", "bex-kv-backup-s3",
	}
	out := make([]*corev1.Secret, 0, len(named)+len(platform))
	for _, name := range named {
		out = append(out, jobSecret(name, false))
	}
	for _, name := range platform {
		out = append(out, jobSecret(name, true))
	}
	return out
}

// expectOrdinaryRun checks the job started with every Secret its service names.
func (h *jobSecrets) expectOrdinaryRun() {
	h.t.Helper()
	if err := h.reconcile(); err != nil {
		h.t.Fatal(err)
	}
	job, run := h.state()
	if run == nil || job.Status.Phase != appv1alpha1.AppJobPending || job.Status.JobName != run.Name {
		h.t.Fatalf("the job did not start: %+v", job.Status)
	}
	// source is the Secret a copy the pod names was made from.
	source := func(name string) string {
		h.t.Helper()
		var secret corev1.Secret
		if err := h.cl.Get(h.t.Context(), client.ObjectKey{Namespace: h.job.Namespace, Name: name}, &secret); err != nil {
			h.t.Fatalf("the pod names a Secret it cannot read: %v", err)
		}
		return string(secret.Data["value"])
	}
	pod := run.Spec.Template.Spec
	names := podSecretNames(&pod)
	config := make([]string, 0, len(names))
	var refs []string
	for _, name := range names {
		config = append(config, source(name))
	}
	for _, variable := range pod.Containers[0].Env {
		if variable.ValueFrom != nil && variable.ValueFrom.SecretKeyRef != nil {
			refs = append(refs, variable.ValueFrom.SecretKeyRef.Name)
		}
	}
	pulls := make([]string, 0, len(pod.ImagePullSecrets))
	for _, pull := range pod.ImagePullSecrets {
		pulls = append(pulls, pull.Name)
	}
	for _, check := range []struct {
		what      string
		got, want []string
	}{
		{"env and secret files", config, []string{"evg-1-env", "web-env", "evg-1-files", "web-files"}},
		{"datastore variables", refs, []string{"dpg-1-app", "red-1"}},
		{"image pull", pulls, []string{ordinaryPullSecret}},
	} {
		if !slices.Equal(check.got, check.want) {
			h.t.Errorf("%s Secrets = %q, want %q", check.what, check.got, check.want)
		}
	}
}

// TestOrdinaryJobKeepsEverySecret pins the other side: a job of a normal App,
// with its own labeled clone and registry Secrets, starts with all it needs.
func TestOrdinaryJobKeepsEverySecret(t *testing.T) {
	for _, run := range jobRuns {
		t.Run(run.name, func(t *testing.T) {
			newJobSecrets(t, run, ordinaryApp, ordinarySecrets()...).expectOrdinaryRun()
		})
	}
	t.Run("sources that do not exist", func(t *testing.T) {
		h := newJobSecrets(t, jobRuns[1], ordinaryApp)
		if err := h.reconcile(); err != nil {
			t.Fatal(err)
		}
		if _, run := h.state(); run == nil {
			t.Fatal("a missing optional source kept the job from starting")
		}
	})
}

// TestJobRetriesASecretItCouldNotRead pins that a failed read is not a refusal:
// the job waits and starts on a later pass.
func TestJobRetriesASecretItCouldNotRead(t *testing.T) {
	for _, run := range jobRuns {
		for _, secret := range []string{"web-env", "evg-1-files", "dpg-1-app"} {
			t.Run(run.name+"/"+secret, func(t *testing.T) {
				h := newJobSecrets(t, run, ordinaryApp, ordinarySecrets()...)
				h.failRead = secret
				if err := h.reconcile(); err == nil || errors.Is(err, errProtectedSecretRef) {
					t.Fatalf("reconcile = %v, want the read error so the pass is retried", err)
				}
				if job, started := h.state(); started != nil || job.Status.Phase.Terminal() {
					t.Fatalf("after a failed read: started %t, status %+v; want neither started nor ended", started != nil, job.Status)
				}
				h.failRead = ""
				h.expectOrdinaryRun()
			})
		}
	}
}

// TestWaitingJobReadsNoServiceSecret pins the order of the two checks: a job
// whose configuration is not saved yet comes back every second.
func TestWaitingJobReadsNoServiceSecret(t *testing.T) {
	h := newJobSecrets(t, jobRuns[0], ordinaryApp, ordinarySecrets()...)
	if err := h.cl.Delete(t.Context(), jobSecret(h.job.ConfigSecretName(), false)); err != nil {
		t.Fatal(err)
	}
	h.failRead = "web-env"
	if err := h.reconcile(); err != nil {
		t.Fatalf("a waiting job read its service's Secrets: %v", err)
	}
	if job, run := h.state(); run != nil || job.Status.Phase.Terminal() {
		t.Fatalf("a waiting job started or ended: %+v", job.Status)
	}
}
