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
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
)

func TestReclaimAppArtifactsInventoriesEveryKindAndIsolatesRecreation(t *testing.T) {
	old := execution.ArtifactIdentity{Name: "hello", UID: "uid-old", Workspace: "tea-one", Namespace: "apps"}
	labels := old.Labels("build")
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "build-old", Namespace: "build", Labels: labels}}
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "build-old-pod", Namespace: "build", Labels: labels}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "copy-old", Namespace: "build", Labels: old.Labels("copied-secret")}}
	account := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "sa-old", Namespace: "build", Labels: labels}}
	policy := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: "np-old", Namespace: "build", Labels: old.Labels("execution-network-policy")}}
	image := newKpackImage()
	image.SetName("image-old")
	image.SetNamespace("build")
	image.SetLabels(labels)
	build := newKpackBuild()
	build.SetName("kpack-build-old")
	build.SetNamespace("build")
	build.SetLabels(labels)

	newIdentity := execution.ArtifactIdentity{Name: "hello", UID: "uid-new", Workspace: "tea-one", Namespace: "apps"}
	newJob := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "build-new", Namespace: "build", Labels: newIdentity.Labels("build")}}
	cl := fakeClient(job, pod, secret, account, policy, image, build, newJob)

	done, inventory, _, err := ReclaimAppArtifacts(context.Background(), old, "build", cl)
	if err != nil {
		t.Fatal(err)
	}
	if done || inventory != (ArtifactInventory{Jobs: 1, Pods: 1, Secrets: 1, ServiceAccounts: 1, NetworkPolicies: 1, KpackImages: 1, KpackBuilds: 1}) {
		t.Fatalf("first inventory = %+v done=%v", inventory, done)
	}
	done, inventory, _, err = ReclaimAppArtifacts(context.Background(), old, "build", cl)
	if err != nil || !done || !inventory.Empty() {
		t.Fatalf("verified absence = %+v done=%v err=%v", inventory, done, err)
	}
	var jobs batchv1.JobList
	if err := cl.List(context.Background(), &jobs, client.InNamespace("build")); err != nil {
		t.Fatal(err)
	}
	if len(jobs.Items) != 1 || jobs.Items[0].Name != newJob.Name {
		t.Fatalf("same-name recreation artifact was touched: %+v", jobs.Items)
	}
}

// The listing names what the namespace held before the reclaim's deletes,
// every owner's objects included, and a kind whose list failed proves nothing
// absent: the App finalizer skips a by-name delete only on that proof
// (w22/131).
func TestReclaimAppArtifactsListingProvesOnlyWhatItListed(t *testing.T) {
	ctx := context.Background()
	identity := execution.ArtifactIdentity{Name: "hello", UID: "uid-current"}
	owned := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "copy", Namespace: "build", Labels: identity.Labels("copied-secret")}}
	platform := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "platform", Namespace: "build"}}
	policy := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: "default-deny", Namespace: "build"}}
	cl := fakeClient(owned, platform, policy)

	_, _, listing, err := ReclaimAppArtifacts(ctx, identity, "build", cl)
	if err != nil {
		t.Fatal(err)
	}
	if listing.LacksSecret("copy") || listing.LacksSecret("platform") || listing.LacksNetworkPolicy("default-deny") {
		t.Fatalf("listing %+v lacks an object the namespace held", listing)
	}
	if !listing.LacksSecret("never-there") || !listing.LacksNetworkPolicy("never-there") {
		t.Fatalf("listing %+v does not prove an absent name absent", listing)
	}

	_, _, listing, err = ReclaimAppArtifacts(ctx, identity, "build", secretListFails{cl})
	if err == nil {
		t.Fatal("a failed Secret list was swallowed")
	}
	if listing.LacksSecret("never-there") {
		t.Fatal("a failed Secret list proved a Secret absent")
	}
	if !listing.LacksNetworkPolicy("never-there") {
		t.Fatal("the NetworkPolicy list that succeeded beside it proved nothing")
	}
	if (Listing{}).LacksSecret("never-there") || (Listing{}).LacksNetworkPolicy("never-there") {
		t.Fatal("the zero Listing proved an absence")
	}
}

// StoreWriter names what could still store an object of a static site, and
// says nothing could only on two lists that worked: the purge of a deleted
// site starts on that proof (w8-routine/m1003).
func TestReclaimAppArtifactsNamesWhatCanStillWriteToTheStaticStore(t *testing.T) {
	identity := execution.ArtifactIdentity{Name: "hello", UID: "uid-current"}
	job := func(name, component string, done batchv1.JobConditionType) *batchv1.Job {
		j := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "build", Labels: identity.Labels(component)}}
		if done != "" {
			j.Status.Conditions = []batchv1.JobCondition{{Type: done, Status: corev1.ConditionTrue}}
		}
		return j
	}
	pod := func(name, component string, phase corev1.PodPhase) *corev1.Pod {
		return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "build", Labels: identity.Labels(component)}, Status: corev1.PodStatus{Phase: phase}}
	}
	foreign := pod("pub-other-1", "publish", corev1.PodRunning)
	foreign.Labels = execution.ArtifactIdentity{Name: "hello", UID: "uid-other"}.Labels("publish")
	for name, tc := range map[string]struct {
		held []client.Object
		want string
	}{
		"nothing":                         {nil, ""},
		"another App's publish":           {[]client.Object{foreign}, ""},
		"a build":                         {[]client.Object{job("build-1", "build", ""), pod("build-1-a", "build", corev1.PodRunning)}, ""},
		"a publish with no pod yet":       {[]client.Object{job("pub-1", "publish", "")}, "Job pub-1"},
		"a publish waiting for a node":    {[]client.Object{job("pub-1", "publish", ""), pod("pub-1-a", "publish", corev1.PodPending)}, "pod pub-1-a"},
		"a running pod of a failed Job":   {[]client.Object{job("pub-1", "publish", batchv1.JobFailed), pod("pub-1-a", "publish", corev1.PodRunning)}, "pod pub-1-a"},
		"a running pod without its Job":   {[]client.Object{pod("pub-1-a", "publish", corev1.PodRunning)}, "pod pub-1-a"},
		"a publish between its two tries": {[]client.Object{job("pub-1", "publish", ""), pod("pub-1-a", "publish", corev1.PodFailed)}, "Job pub-1"},
		"a publish that has ended":        {[]client.Object{job("pub-1", "publish", batchv1.JobComplete), pod("pub-1-a", "publish", corev1.PodSucceeded)}, ""},
		"an image pass":                   {[]client.Object{job("img-1", "static-images", ""), pod("img-1-a", "static-images", corev1.PodRunning)}, "pod img-1-a"},
		"an image pass that has ended":    {[]client.Object{job("img-1", "static-images", batchv1.JobFailed), pod("img-1-a", "static-images", corev1.PodFailed)}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, listing, err := ReclaimAppArtifacts(context.Background(), identity, "build", fakeClient(tc.held...))
			if err != nil {
				t.Fatal(err)
			}
			if got := listing.StoreWriter(); got != tc.want {
				t.Fatalf("StoreWriter = %q, want %q", got, tc.want)
			}
		})
	}
	for name, cl := range map[string]client.Client{"Jobs": jobListFails{fakeClient()}, "pods": podListFails{fakeClient()}} {
		_, _, listing, err := ReclaimAppArtifacts(context.Background(), identity, "build", cl)
		if err == nil || listing.StoreWriter() == "" {
			t.Fatalf("a failed list of %s proved that nothing writes (err %v)", name, err)
		}
	}
	if (Listing{}).StoreWriter() == "" {
		t.Fatal("the zero Listing proved that nothing writes")
	}
}

type jobListFails struct{ client.Client }

func (c jobListFails) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if _, ok := list.(*batchv1.JobList); ok {
		return errors.New("jobs list refused")
	}
	return c.Client.List(ctx, list, opts...)
}

type podListFails struct{ client.Client }

func (c podListFails) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if _, ok := list.(*corev1.PodList); ok {
		return errors.New("pods list refused")
	}
	return c.Client.List(ctx, list, opts...)
}

type secretListFails struct{ client.Client }

func (c secretListFails) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if _, ok := list.(*corev1.SecretList); ok {
		return errors.New("secrets list refused")
	}
	return c.Client.List(ctx, list, opts...)
}

func TestReclaimAppArtifactsRequiresAppUID(t *testing.T) {
	done, inventory, _, err := ReclaimAppArtifacts(context.Background(), execution.ArtifactIdentity{Name: "hello"}, "build", fakeClient())
	if err == nil || done || !inventory.Empty() {
		t.Fatalf("empty UID reclaim = inventory %+v done=%v err=%v", inventory, done, err)
	}
}

func TestReclaimAppArtifactsRequiresCanonicalLifetimeLabels(t *testing.T) {
	identity := execution.ArtifactIdentity{Name: "hello", UID: "uid-current"}
	canonical := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: "canonical", Namespace: "build", Labels: identity.Labels("build"),
	}}
	mechanismOnly := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: "mechanism-only", Namespace: "build", Labels: map[string]string{"app.bex.co/build": "hello"},
	}}
	missingUID := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: "missing-uid", Namespace: "build", Labels: map[string]string{
			execution.LabelApp: "hello", execution.LabelComponent: "build",
		},
	}}
	otherLifetime := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: "other-lifetime", Namespace: "build", Labels: execution.ArtifactIdentity{Name: "hello", UID: "uid-old"}.Labels("build"),
	}}
	cl := fakeClient(canonical, mechanismOnly, missingUID, otherLifetime)

	done, inventory, _, err := ReclaimAppArtifacts(context.Background(), identity, "build", cl)
	if err != nil || done || inventory.Jobs != 1 {
		t.Fatalf("canonical inventory = %+v done=%v err=%v", inventory, done, err)
	}
	done, inventory, _, err = ReclaimAppArtifacts(context.Background(), identity, "build", cl)
	if err != nil || !done || !inventory.Empty() {
		t.Fatalf("verified canonical absence = %+v done=%v err=%v", inventory, done, err)
	}
	var jobs batchv1.JobList
	if err := cl.List(context.Background(), &jobs, client.InNamespace("build")); err != nil {
		t.Fatal(err)
	}
	if len(jobs.Items) != 3 {
		t.Fatalf("non-canonical artifacts were touched: %+v", jobs.Items)
	}
}
