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

package build

import (
	"context"
	"errors"
	"fmt"
	"strings"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// ArtifactInventory is the complete cross-namespace execution inventory owned
// by one App lifetime. Every count must reach zero before the App finalizer can
// be released.
type ArtifactInventory struct {
	Jobs            int
	Pods            int
	Secrets         int
	ServiceAccounts int
	NetworkPolicies int
	KpackImages     int
	KpackBuilds     int
}

func (i ArtifactInventory) Empty() bool {
	return i == (ArtifactInventory{})
}

// Listing names the Secrets and NetworkPolicies, every owner's, that a
// namespace held when ReclaimAppArtifacts listed it, so a caller deleting one
// of them by name can skip the read of a name the listing lacks (w22/131). It
// also names what of the App could still write to the static-site store.
type Listing struct {
	secrets, policies map[string]bool // nil: that kind's list failed
	listedRuns        bool            // both the Job and the pod list succeeded
	storeWriter       string
}

// LacksSecret reports whether the listing proves the namespace held no Secret
// named name. A failed list, like the zero Listing, proves nothing.
func (l Listing) LacksSecret(name string) bool {
	return l.secrets != nil && !l.secrets[name]
}

// LacksNetworkPolicy reports whether the listing proves the namespace held no
// NetworkPolicy named name. A failed list, like the zero Listing, proves nothing.
func (l Listing) LacksNetworkPolicy(name string) bool {
	return l.policies != nil && !l.policies[name]
}

// StoreWriter names a Job or pod of the App that could still write to the
// static-site store, or "" when the listing proves there was none. A failed
// Job or pod list, like the zero Listing, proves nothing.
func (l Listing) StoreWriter() string {
	if !l.listedRuns {
		return "Jobs and pods that could not be listed"
	}
	return l.storeWriter
}

// storeWriter is Listing.StoreWriter's answer for the App's own jobs and pods:
// the first pod that has not ended, else the first Job that could still start
// one. A pod ends when its containers have, so one that is only being deleted
// still writes until then (w8-routine/m1003).
func storeWriter(jobs []*batchv1.Job, pods []*corev1.Pod) string {
	for _, pod := range pods {
		if writesToStore(pod) && pod.Status.Phase != corev1.PodSucceeded && pod.Status.Phase != corev1.PodFailed {
			return "pod " + pod.Name
		}
	}
	for _, job := range jobs {
		if writesToStore(job) && !execution.JobFinished(job) {
			return "Job " + job.Name
		}
	}
	return ""
}

// writesToStore reports whether obj, a Job or a pod, holds the static-site
// store's credential to write with.
func writesToStore(obj client.Object) bool {
	component := obj.GetLabels()[execution.LabelComponent]
	return component == publish.Component || component == publish.ImagesComponent
}

type artifactObjects struct {
	inventory ArtifactInventory
	listing   Listing
	jobs      []*batchv1.Job
	pods      []*corev1.Pod
	secrets   []*corev1.Secret
	accounts  []*corev1.ServiceAccount
	policies  []*networkingv1.NetworkPolicy
}

// ReclaimAppArtifacts deletes and then verifies all cross-namespace artifacts
// for identity. done is true only when a fresh inventory observes none. API
// errors are joined so one broken kind cannot hide cleanup progress in others.
// listing is what the namespace held before this call's deletes.
func ReclaimAppArtifacts(ctx context.Context, identity execution.ArtifactIdentity, namespace string, cl client.Client) (done bool, inventory ArtifactInventory, listing Listing, err error) {
	if identity.UID == "" {
		return false, inventory, listing, fmt.Errorf("reclaim build artifacts: empty App UID")
	}
	objects, kpackImages, kpackBuilds, inspectErr := inspectAppArtifacts(ctx, identity, namespace, cl)
	inventory = objects.inventory
	inventory.KpackImages = len(kpackImages)
	inventory.KpackBuilds = len(kpackBuilds)
	listing = objects.listing
	if inventory.Empty() && inspectErr == nil {
		return true, inventory, listing, nil
	}

	var errs []error
	if inspectErr != nil {
		errs = append(errs, inspectErr)
	}
	deleteObject := func(kind string, obj client.Object, options ...client.DeleteOption) {
		if deleteErr := deleteArtifact(ctx, cl, kind, obj, options...); deleteErr != nil {
			errs = append(errs, deleteErr)
		}
	}
	for _, obj := range objects.jobs {
		deleteObject("Job", obj, client.PropagationPolicy(metav1.DeletePropagationBackground))
	}
	for _, obj := range objects.pods {
		deleteObject("Pod", obj)
	}
	for _, obj := range objects.secrets {
		deleteObject("Secret", obj)
	}
	for _, obj := range objects.accounts {
		deleteObject("ServiceAccount", obj)
	}
	for _, obj := range objects.policies {
		deleteObject("NetworkPolicy", obj)
	}
	for _, obj := range kpackBuilds {
		deleteObject("kpack Build", obj)
	}
	for _, obj := range kpackImages {
		deleteObject("kpack Image", obj)
	}
	return false, inventory, listing, errors.Join(errs...)
}

// deleteArtifact deletes obj unless its deletion is already under way; an
// object already gone is not an error.
func deleteArtifact(ctx context.Context, cl client.Client, kind string, obj client.Object, options ...client.DeleteOption) error {
	if !obj.GetDeletionTimestamp().IsZero() {
		return nil
	}
	if err := cl.Delete(ctx, obj, options...); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("delete %s %s: %w", kind, obj.GetName(), err)
	}
	return nil
}

// PruneKpackRevisions deletes an App's kpack Images, service accounts and
// credential Secrets from every build revision but keep. Each release builds
// under its own revision, so without this they last as long as the App: every
// build list grows with release history, and kpack rebuilds each Image whenever
// its branch moves or the ClusterBuilder changes (w5/129). The caller has
// stored keep's artifact, and a build runs to completion before the next
// release dispatches (ADR060 §D1a), so every other revision is spent, including
// an Image kpack is rebuilding on its own. kpack's Builds go with their Image,
// their controller owner.
func PruneKpackRevisions(ctx context.Context, cl client.Client, in Namespaces, identity execution.ArtifactIdentity, keep string) error {
	if identity.UID == "" {
		return errors.New("prune kpack revisions: empty App UID")
	}
	keep = kpackRevision(Options{Revision: keep})
	sel := AppBuildSelector(identity.Name, identity.UID)
	images, err := listKpackImages(ctx, cl, in, sel)
	if err != nil {
		return err
	}
	var errs []error
	prune := func(kind string, obj client.Object) {
		revision, ok := obj.GetLabels()[appv1alpha1.LabelBuildRevision]
		if !ok || revision == keep || !appArtifactOwned(identity, obj) {
			return
		}
		if err := deleteArtifact(ctx, cl, kind, obj); err != nil {
			errs = append(errs, err)
		}
	}
	for i := range images {
		prune("kpack Image", &images[i])
	}
	for _, namespace := range in.kpack() {
		var secrets corev1.SecretList
		var accounts corev1.ServiceAccountList
		credentials := []client.ListOption{client.InNamespace(namespace), sel, client.HasLabels{kpackPurposeLabel}}
		if err := cl.List(ctx, &secrets, credentials...); err != nil {
			errs = append(errs, fmt.Errorf("list kpack credential Secrets in %s: %w", namespace, err))
		}
		if err := cl.List(ctx, &accounts, credentials...); err != nil {
			errs = append(errs, fmt.Errorf("list kpack service accounts in %s: %w", namespace, err))
		}
		for i := range secrets.Items {
			prune("Secret", &secrets.Items[i])
		}
		for i := range accounts.Items {
			prune("ServiceAccount", &accounts.Items[i])
		}
	}
	return errors.Join(errs...)
}

// StopRevision deletes one build revision's work while it may still run: its
// build Job, unless the Job has finished (StopJob), and its kpack Image. A canceled
// release's build otherwise runs to the end and holds a build-cap slot,
// though it can never promote (w5/149). Only identity's objects go: a
// namesake App's build of the same revision carries another UID. kpack's
// Builds go with their Image, their controller owner, and a cluster without
// kpack has no Image to stop.
func StopRevision(ctx context.Context, cl client.Client, in Namespaces, identity execution.ArtifactIdentity, revision string) error {
	if identity.UID == "" {
		return errors.New("stop build revision: empty App UID")
	}
	var errs []error
	job := &batchv1.Job{}
	switch err := cl.Get(ctx, client.ObjectKey{Namespace: in.Jobs, Name: JobName(identity.Name, revision)}, job); {
	case apierrors.IsNotFound(err):
	case err != nil:
		errs = append(errs, fmt.Errorf("get build Job: %w", err))
	case appArtifactOwned(identity, job):
		errs = append(errs, StopJob(ctx, cl, job))
	}
	images, err := listKpackImages(ctx, cl, in, client.MatchingLabels(appv1alpha1.ReleaseBuildLabels(identity.Name, identity.UID, kpackRevision(Options{Revision: revision}))))
	errs = append(errs, err)
	for i := range images {
		if appArtifactOwned(identity, &images[i]) {
			errs = append(errs, deleteArtifact(ctx, cl, "kpack Image", &images[i]))
		}
	}
	return errors.Join(errs...)
}

// StopJob deletes job, a build's or a static site's image pass, unless it has
// finished. A Job between retries is still running and still holds a build-cap
// slot, so it goes too; a finished one stays for its history.
func StopJob(ctx context.Context, cl client.Client, job *batchv1.Job) error {
	if execution.JobFinished(job) {
		return nil
	}
	uid := job.UID
	return deleteArtifact(ctx, cl, "Job", job, client.Preconditions{UID: &uid}, client.PropagationPolicy(metav1.DeletePropagationBackground))
}

func inspectAppArtifacts(ctx context.Context, identity execution.ArtifactIdentity, namespace string, cl client.Client) (artifactObjects, []client.Object, []client.Object, error) {
	owned := func(obj client.Object) bool { return appArtifactOwned(identity, obj) }
	out, errs := inspectNamespacedArtifacts(ctx, namespace, cl, owned)
	imageObjects, buildObjects, kpackErrs := inspectKpackArtifacts(ctx, namespace, cl, owned)
	errs = append(errs, kpackErrs...)
	return out, imageObjects, buildObjects, errors.Join(errs...)
}

func appArtifactOwned(identity execution.ArtifactIdentity, obj client.Object) bool {
	if !identity.Owns(obj) {
		return false
	}
	switch obj.GetLabels()[execution.LabelComponent] {
	case "build", "predeploy", publish.Component, publish.ImagesComponent, "copied-secret", "clone-secret", "build-registry-secret", "native-env-secret", "native-files-secret", "execution-network-policy":
		return true
	default:
		return false
	}
}

func inspectNamespacedArtifacts(ctx context.Context, namespace string, cl client.Client, owned func(client.Object) bool) (artifactObjects, []error) {
	var out artifactObjects
	var errs []error
	listOpts := []client.ListOption{client.InNamespace(namespace)}
	// A pod is made by its Job, so the Jobs are listed first: a pod made
	// between the two lists is in the second.
	var jobs batchv1.JobList
	if listErr := cl.List(ctx, &jobs, listOpts...); listErr != nil {
		errs = append(errs, fmt.Errorf("list Jobs: %w", listErr))
	} else {
		for idx := range jobs.Items {
			if owned(&jobs.Items[idx]) {
				out.jobs = append(out.jobs, &jobs.Items[idx])
			}
		}
	}
	var pods corev1.PodList
	if listErr := cl.List(ctx, &pods, listOpts...); listErr != nil {
		errs = append(errs, fmt.Errorf("list Pods: %w", listErr))
	} else {
		for idx := range pods.Items {
			if owned(&pods.Items[idx]) {
				out.pods = append(out.pods, &pods.Items[idx])
			}
		}
	}
	if len(errs) == 0 {
		out.listing.listedRuns, out.listing.storeWriter = true, storeWriter(out.jobs, out.pods)
	}
	var secrets corev1.SecretList
	if listErr := cl.List(ctx, &secrets, listOpts...); listErr != nil {
		errs = append(errs, fmt.Errorf("list Secrets: %w", listErr))
	} else {
		out.listing.secrets = make(map[string]bool, len(secrets.Items))
		for idx := range secrets.Items {
			out.listing.secrets[secrets.Items[idx].Name] = true
			if owned(&secrets.Items[idx]) {
				out.secrets = append(out.secrets, &secrets.Items[idx])
			}
		}
	}
	var accounts corev1.ServiceAccountList
	if listErr := cl.List(ctx, &accounts, listOpts...); listErr != nil {
		errs = append(errs, fmt.Errorf("list ServiceAccounts: %w", listErr))
	} else {
		for idx := range accounts.Items {
			if owned(&accounts.Items[idx]) {
				out.accounts = append(out.accounts, &accounts.Items[idx])
			}
		}
	}
	var policies networkingv1.NetworkPolicyList
	if listErr := cl.List(ctx, &policies, listOpts...); listErr != nil {
		errs = append(errs, fmt.Errorf("list NetworkPolicies: %w", listErr))
	} else {
		out.listing.policies = make(map[string]bool, len(policies.Items))
		for idx := range policies.Items {
			out.listing.policies[policies.Items[idx].Name] = true
			if owned(&policies.Items[idx]) {
				out.policies = append(out.policies, &policies.Items[idx])
			}
		}
	}
	out.inventory = ArtifactInventory{Jobs: len(out.jobs), Pods: len(out.pods), Secrets: len(out.secrets), ServiceAccounts: len(out.accounts), NetworkPolicies: len(out.policies)}
	return out, errs
}

func inspectKpackArtifacts(ctx context.Context, namespace string, cl client.Client, owned func(client.Object) bool) ([]client.Object, []client.Object, []error) {
	var errs []error
	listOpts := []client.ListOption{client.InNamespace(namespace)}
	var imageObjects []client.Object
	images := newKpackImageList()
	if listErr := cl.List(ctx, images, listOpts...); listErr != nil {
		if !missingKpack(listErr) {
			errs = append(errs, fmt.Errorf("list kpack Images: %w", listErr))
		}
	} else {
		for idx := range images.Items {
			if owned(&images.Items[idx]) {
				imageObjects = append(imageObjects, &images.Items[idx])
			}
		}
	}
	var buildObjects []client.Object
	builds := newKpackBuildList()
	if listErr := cl.List(ctx, builds, listOpts...); listErr != nil {
		if !missingKpack(listErr) {
			errs = append(errs, fmt.Errorf("list kpack Builds: %w", listErr))
		}
	} else {
		for idx := range builds.Items {
			if owned(&builds.Items[idx]) {
				buildObjects = append(buildObjects, &builds.Items[idx])
			}
		}
	}
	return imageObjects, buildObjects, errs
}

func missingKpack(err error) bool {
	return apierrors.IsNotFound(err) || strings.Contains(err.Error(), "no matches for kind")
}
