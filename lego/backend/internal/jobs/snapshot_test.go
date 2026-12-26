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

package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestCommandCapturesSavedInputsBeforeResponding(t *testing.T) {
	h := newJobsHarness(t, allowAllChecker{}, func(app *appv1alpha1.App) {
		app.Spec.Env = []appv1alpha1.EnvVar{{Name: "LITERAL", Value: "literal-private"}}
		app.Spec.EnvFromSecrets = []string{"group-env"}
		app.Spec.FilesFromSecrets = []string{"group-files"}
		app.Annotations = map[string]string{appv1alpha1.PendingEnvSecretAnnotation: "web-env", appv1alpha1.PendingFilesSecretAnnotation: "web-files"}
		app.Status.ConfigSnapshotGeneration = 3
	})
	ctx := t.Context()
	sources := []string{"group-env", "web-env", "group-files", "web-files"}
	for _, source := range sources {
		if err := h.cl.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Namespace: h.namespace, Name: source},
			Data:       map[string][]byte{"key": []byte(source + "-private")},
		}); err != nil {
			t.Fatal(err)
		}
	}
	rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"true"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("job create = %d", rec.Code)
	}
	job := h.appJobs(t)[0]
	wire, err := json.Marshal(job)
	if err != nil || strings.Contains(string(wire)+rec.Body.String(), "-private") {
		t.Fatal("AppJob or response exposed configuration")
	}
	read := func(name string) *corev1.Secret {
		t.Helper()
		var secret corev1.Secret
		if err := h.cl.Get(ctx, client.ObjectKey{Namespace: h.namespace, Name: name}, &secret); err != nil {
			t.Fatal(err)
		}
		if !metav1.IsControlledBy(&secret, &job) || secret.Immutable == nil || !*secret.Immutable || secret.Labels[appv1alpha1.LabelJob] != job.Name {
			t.Fatalf("%s: expected immutable job-owned copy", name)
		}
		return &secret
	}
	var config appv1alpha1.AppJobConfig
	record := read(job.ConfigSecretName())
	if err := json.Unmarshal(record.Data[appv1alpha1.AppJobConfigKey], &config); err != nil || len(config.Env) != 1 || config.Env[0].Value != "literal-private" {
		t.Fatal("missing saved literal")
	}
	// A second submission of the same intent after a save must recover
	// the committed owner, even if a source has since disappeared.
	var app appv1alpha1.App
	if err := h.cl.Get(ctx, client.ObjectKey{Namespace: h.namespace, Name: "web"}, &app); err != nil {
		t.Fatal(err)
	}
	if err := h.cl.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: h.namespace, Name: "web-env"}}); err != nil {
		t.Fatal(err)
	}
	retry := job.DeepCopy()
	retry.ResourceVersion, retry.UID = "", ""
	if err := h.svc.submitCommand(ctx, &app, retry); err != nil {
		t.Fatal(err)
	}
	if !h.appJobs(t)[0].DeletionTimestamp.IsZero() {
		t.Fatal("retry deleted the accepted AppJob")
	}
	copies := config.PinSources(&job)
	for _, source := range sources {
		if string(read(copies[source]).Data["key"]) != source+"-private" {
			t.Fatalf("%s: missing saved value", source)
		}
	}
}

func TestInterruptedCommandCapture(t *testing.T) {
	for _, tc := range []struct {
		fault  string
		code   int
		status string
	}{
		{"lost AppJob reply", http.StatusCreated, store.JobPending},
		{"lost record reply", http.StatusCreated, store.JobPending},
		{"lost record and lookup replies", http.StatusInternalServerError, store.JobPending},
		{"failed record", http.StatusInternalServerError, store.JobFailed},
		{"concurrent save", http.StatusConflict, store.JobFailed},
	} {
		t.Run(tc.fault, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, func(a *appv1alpha1.App) { a.Spec.EnvFromSecret = "web-env" })
			env := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: h.namespace, Name: "web-env"}, Data: map[string][]byte{"MODE": []byte("before")}}
			if err := h.cl.Create(t.Context(), env); err != nil {
				t.Fatal(err)
			}
			fault := errors.New("simulated failure including private contents")
			var record string
			h.svc.Client = interceptor.NewClient(h.cl.(client.WithWatch), interceptor.Funcs{
				Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
					if job, ok := obj.(*appv1alpha1.AppJob); ok {
						record = job.ConfigSecretName()
						if tc.fault == "lost AppJob reply" {
							if err := c.Create(ctx, job.DeepCopy(), opts...); err != nil {
								t.Fatal(err)
							}
							return fault
						}
					}
					if obj.GetName() == record && tc.fault == "failed record" {
						return fault
					}
					if err := c.Create(ctx, obj, opts...); err != nil {
						return err
					}
					if obj.GetName() == record && strings.HasPrefix(tc.fault, "lost record") {
						return fault
					}
					if _, isCopy := obj.(*corev1.Secret); isCopy && tc.fault == "concurrent save" {
						env.Data["MODE"] = []byte("after")
						return c.Update(ctx, env)
					}
					return nil
				},
				Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
					if key.Name == record && tc.fault == "lost record and lookup replies" {
						return fault
					}
					return c.Get(ctx, key, obj, opts...)
				},
			})
			rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"true"}`)
			if rec.Code != tc.code || strings.Contains(rec.Body.String(), "private contents") {
				t.Fatalf("create = %d, want %d without private details", rec.Code, tc.code)
			}
			job := h.appJobs(t)[0]
			if row := h.store.jobs[job.Name]; row.Status != tc.status || (tc.status == store.JobFailed) == job.DeletionTimestamp.IsZero() {
				t.Fatalf("job %s deleting=%t, want %s and only failed jobs deleting", row.Status, !job.DeletionTimestamp.IsZero(), tc.status)
			}
			var copies corev1.SecretList
			if err := h.cl.List(t.Context(), &copies, client.MatchingLabels{appv1alpha1.LabelJob: job.Name}); err != nil {
				t.Fatal(err)
			}
			want := 2
			if tc.status == store.JobFailed {
				want = 1 // only the partial input, waiting for the operator's finalizer
			}
			if len(copies.Items) != want {
				t.Fatalf("snapshot has %d Secrets, want %d", len(copies.Items), want)
			}
			for i := range copies.Items {
				if !metav1.IsControlledBy(&copies.Items[i], &job) {
					t.Fatal("orphaned job input")
				}
			}
		})
	}
}

// TestCaptureRefusesAProtectedSource pins that no copy is made of a Secret
// labeled protected, whichever way the service names it, and that the job ends.
func TestCaptureRefusesAProtectedSource(t *testing.T) {
	for field, set := range map[string]func(*appv1alpha1.App){
		"envFromSecret":    func(a *appv1alpha1.App) { a.Spec.EnvFromSecret = "platform" },
		"envFromSecrets":   func(a *appv1alpha1.App) { a.Spec.EnvFromSecrets = []string{"platform"} },
		"filesFromSecrets": func(a *appv1alpha1.App) { a.Spec.FilesFromSecrets = []string{"platform"} },
		"pending env": func(a *appv1alpha1.App) {
			a.Annotations = map[string]string{appv1alpha1.PendingEnvSecretAnnotation: "platform"}
		},
		"pending files": func(a *appv1alpha1.App) {
			a.Annotations = map[string]string{appv1alpha1.PendingFilesSecretAnnotation: "platform"}
		},
	} {
		t.Run(field, func(t *testing.T) {
			h := newJobsHarness(t, allowAllChecker{}, set)
			if err := h.cl.Create(t.Context(), &corev1.Secret{
				ObjectMeta: metav1.ObjectMeta{Namespace: h.namespace, Name: "platform",
					Labels: map[string]string{appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount}},
				Data: map[string][]byte{"key": []byte("platform-private")},
			}); err != nil {
				t.Fatal(err)
			}
			rec := h.do(t, http.MethodPost, "/v1/services/"+jobsServiceID+"/jobs", `{"startCommand":"true"}`)
			if rec.Code != http.StatusConflict || strings.Contains(rec.Body.String(), "platform") {
				t.Fatalf("create = %d %s, want 409 that does not name the Secret", rec.Code, rec.Body)
			}
			job := h.appJobs(t)[0]
			if row := h.store.jobs[job.Name]; row.Status != store.JobFailed || job.DeletionTimestamp.IsZero() {
				t.Fatalf("job %s deleting=%t, want a failed job deleting", row.Status, !job.DeletionTimestamp.IsZero())
			}
			var copies corev1.SecretList
			if err := h.cl.List(t.Context(), &copies, client.MatchingLabels{appv1alpha1.LabelJob: job.Name}); err != nil {
				t.Fatal(err)
			}
			if len(copies.Items) != 0 {
				t.Fatalf("the refused job has %d configuration Secrets, want none", len(copies.Items))
			}
		})
	}
}
