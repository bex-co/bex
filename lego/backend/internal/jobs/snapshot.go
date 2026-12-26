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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"time"

	"golang.org/x/sync/errgroup"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

var (
	errSnapshotUnknown = errors.New("could not confirm job creation")
	errSnapshotFailed  = errors.New("could not save the job configuration")
	errSnapshotRefused = fmt.Errorf("%w: the service names a Secret that services and jobs may not use", core.ErrConflict)
	errSnapshotChanged = fmt.Errorf("%w: the service configuration changed while creating the job, try again", core.ErrConflict)
)

// submitCommand creates the owner first. No command can start until the last
// Secret exists, and even a crashed submitter leaves every copy owned.
func (s *Service) submitCommand(ctx context.Context, app *appv1alpha1.App, job *appv1alpha1.AppJob) error {
	if err := s.Client.Create(ctx, job); err != nil {
		// A timeout can hide a successful create. Recover its UID before
		// attaching copies, and never adopt an unrelated namesake.
		existing := &appv1alpha1.AppJob{}
		if s.Client.Get(ctx, client.ObjectKeyFromObject(job), existing) != nil ||
			existing.Spec != job.Spec || !existing.OwnedByApp(app) || !existing.DeletionTimestamp.IsZero() {
			return err
		}
		job = existing
		if job.Status.JobName != "" || job.Status.Phase.Terminal() {
			return nil
		}
		// If publication already succeeded, later saves have no bearing
		// on this job. Never replace or roll back a committed snapshot.
		_, readErr := s.readConfigSecret(ctx, job, job.ConfigSecretName())
		if !apierrors.IsNotFound(readErr) {
			return readErr
		}
	}
	err := s.captureConfig(ctx, app, job)
	if err != nil && !errors.Is(err, errSnapshotUnknown) {
		// A cancel (including one before first reconcile) follows the same
		// finalizer. If delete fails the operator expires incomplete captures.
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_ = s.Client.Delete(cleanup, job, client.Preconditions{UID: &job.UID})
	}
	return err
}

func (s *Service) captureConfig(ctx context.Context, app *appv1alpha1.App, job *appv1alpha1.AppJob) error {
	if !job.Spec.ConfigSnapshot { // an older CRD pruned the field
		return errSnapshotFailed
	}
	config := app.SavedJobConfig()
	raw, err := json.Marshal(config)
	if err != nil {
		return errSnapshotFailed
	}
	// Linked groups each add an environment and file source. Limit the
	// number of full Secrets held at once as well as concurrent API calls.
	const parallel = 8
	copies := config.PinSources(job)
	sources := slices.Collect(maps.Keys(copies))
	versions := make([]string, len(sources))
	writes, writeCtx := errgroup.WithContext(ctx)
	writes.SetLimit(parallel)
	for i, source := range sources {
		writes.Go(func() error {
			var secret corev1.Secret
			key := client.ObjectKey{Namespace: app.Namespace, Name: source}
			if err := s.Client.Get(writeCtx, key, &secret); err != nil && !apierrors.IsNotFound(err) {
				return errSnapshotFailed
			}
			// The copy would not carry the label, so it is refused here, as the
			// operator refuses the service that names it.
			if secret.Labels[appv1alpha1.LabelProtectedFromTenantMount] == appv1alpha1.ProtectedFromTenantMount {
				return errSnapshotRefused
			}
			// Absent optional sources contribute nothing, even if created later.
			versions[i] = secret.ResourceVersion
			if err := s.writeConfigSecret(writeCtx, job, copies[source], secret.Data); err != nil {
				return errSnapshotFailed
			}
			return nil
		})
	}
	if err := writes.Wait(); err != nil {
		return err
	}

	// Validate the read set around one common instant. A source version
	// check only needs metadata, even for a nearly 1 MiB file Secret.
	var current appv1alpha1.App
	if err := s.Client.Get(ctx, client.ObjectKeyFromObject(app), &current); err != nil {
		return errSnapshotFailed
	}
	if current.UID != app.UID || !current.DeletionTimestamp.IsZero() || !reflect.DeepEqual(app.SavedJobConfig(), current.SavedJobConfig()) {
		return errSnapshotChanged
	}
	reads, readCtx := errgroup.WithContext(ctx)
	reads.SetLimit(parallel)
	for i, source := range sources {
		reads.Go(func() error {
			meta := &metav1.PartialObjectMetadata{}
			meta.SetGroupVersionKind(corev1.SchemeGroupVersion.WithKind("Secret"))
			key := client.ObjectKey{Namespace: app.Namespace, Name: source}
			if err := s.Client.Get(readCtx, key, meta); err != nil && !apierrors.IsNotFound(err) {
				return errSnapshotFailed
			}
			if meta.ResourceVersion != versions[i] {
				return errSnapshotChanged
			}
			return nil
		})
	}
	if err := reads.Wait(); err != nil {
		return err
	}
	return s.writeConfigSecret(ctx, job, job.ConfigSecretName(), map[string][]byte{appv1alpha1.AppJobConfigKey: raw})
}

// Never surface a Kubernetes Secret write error. It can contain submitted
// data. Only a matching immutable copy owned by this UID proves the write.
func (s *Service) writeConfigSecret(ctx context.Context, job *appv1alpha1.AppJob, name string, data map[string][]byte) error {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: job.Namespace,
			Labels: map[string]string{appv1alpha1.LabelJob: job.Name}},
		Immutable: new(true),
		Data:      data,
	}
	if err := controllerutil.SetControllerReference(job, secret, s.Client.Scheme(), controllerutil.WithBlockOwnerDeletion(false)); err != nil {
		return errSnapshotFailed
	}
	if err := s.Client.Create(ctx, secret); err == nil {
		return nil
	}
	check, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	existing, err := s.readConfigSecret(check, job, name)
	if apierrors.IsNotFound(err) || (err == nil && !maps.EqualFunc(existing.Data, data, bytes.Equal)) {
		return errSnapshotFailed
	}
	return err
}

func (s *Service) readConfigSecret(ctx context.Context, job *appv1alpha1.AppJob, name string) (*corev1.Secret, error) {
	var existing corev1.Secret
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: job.Namespace, Name: name}, &existing); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, err
		}
		return nil, errSnapshotUnknown
	}
	if !metav1.IsControlledBy(&existing, job) || !existing.DeletionTimestamp.IsZero() || existing.Immutable == nil || !*existing.Immutable {
		return nil, errSnapshotFailed
	}
	return &existing, nil
}
