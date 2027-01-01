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
	"slices"
	"testing"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/operator/internal/execution"
)

const kpackTestNamespace = "builds-kpack"

// kpackNamespaceOptions is a buildpack release that pushes with a credential and
// signs, both kept beside the build Jobs, and that kpack builds elsewhere.
func kpackNamespaceOptions() Options {
	o := opts()
	o.Builder, o.KpackNamespace = BuilderBuildpack, kpackTestNamespace
	o.PushSecret, o.SignKeySecret = "reg-pull-hello", "cosign-key"
	return o
}

func kpackNamespaceSecrets(o Options) []client.Object {
	return []client.Object{
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: o.PushSecret, Namespace: o.Namespace},
			Data: map[string][]byte{corev1.DockerConfigJsonKey: []byte(`{"auths":{"zot.bex-registry.svc:5000":{"auth":"redacted"}}}`)}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: o.SignKeySecret, Namespace: o.Namespace},
			Data: map[string][]byte{"cosign.key": []byte("redacted-key"), "cosign.password": []byte("redacted-password")}},
	}
}

// kpackObjects names every kpack Image, service account and Secret in namespace.
func kpackObjects(t *testing.T, cl client.Client, namespace string) []string {
	t.Helper()
	images := newKpackImageList()
	var accounts corev1.ServiceAccountList
	var secrets corev1.SecretList
	for _, list := range []client.ObjectList{images, &accounts, &secrets} {
		if err := cl.List(context.Background(), list, client.InNamespace(namespace)); err != nil {
			t.Fatal(err)
		}
	}
	names := make([]string, 0, len(images.Items)+len(accounts.Items)+len(secrets.Items))
	for i := range images.Items {
		names = append(names, "Image "+images.Items[i].GetName())
	}
	for i := range accounts.Items {
		names = append(names, "ServiceAccount "+accounts.Items[i].Name)
	}
	for i := range secrets.Items {
		names = append(names, "Secret "+secrets.Items[i].Name)
	}
	slices.Sort(names)
	return names
}

// A buildpack release's Image, service account and Secrets are written where
// kpack builds, and its source Job stays with the other build Jobs: kpack's
// namespace then holds what that build uses and nothing else.
func TestKpackBuildsInItsOwnNamespace(t *testing.T) {
	ctx := context.Background()
	o := kpackNamespaceOptions()
	job := finishedJob(kpackSourceJob(o), batchv1.JobComplete, "")
	beside := kpackNamespaceSecrets(o)
	o.Client = fakeClient(append(beside, job, sourcePod(job, exited(sourcePushPhase, 0, testSourceDigest+"\n")))...)
	if job.Namespace != o.Namespace {
		t.Errorf("the source Job runs in %q, want %q", job.Namespace, o.Namespace)
	}
	for pass := range 2 { // the second adopts the Image the first created
		if obs, err := EnsureBuild(ctx, o); err != nil || obs.Phase != PhaseBuilding {
			t.Fatalf("pass %d: EnsureBuild = %+v, %v", pass, obs, err)
		}
	}

	registry := kpackArtifactName(o, "bld-"+o.Name+"-kpack-registry", kpackRegistrySecretPurpose)
	signing := kpackArtifactName(o, "bld-"+o.Name+"-kpack-signing", kpackSigningKeyPurpose)
	want := []string{"Image " + kpackImageName(o), "Secret " + registry, "Secret " + signing, "ServiceAccount " + kpackServiceAccountName(o)}
	slices.Sort(want)
	if got := kpackObjects(t, o.Client, kpackTestNamespace); !slices.Equal(got, want) {
		t.Errorf("kpack's namespace holds %v, want %v", got, want)
	}
	if got := kpackObjects(t, o.Client, o.Namespace); !slices.Equal(got, []string{"Secret " + o.SignKeySecret, "Secret " + o.PushSecret}) {
		t.Errorf("the build Jobs' namespace holds %v, want the two Secrets it had", got)
	}

	// kpack signs with the Secret of the service account that has a cosign.key.
	var account corev1.ServiceAccount
	if err := o.Client.Get(ctx, client.ObjectKey{Namespace: kpackTestNamespace, Name: kpackServiceAccountName(o)}, &account); err != nil {
		t.Fatal(err)
	}
	if listed := account.Secrets; len(listed) != 2 || listed[0].Name != registry || listed[1].Name != signing {
		t.Errorf("the service account lists %v, want %s and %s", listed, registry, signing)
	}
	var key corev1.Secret
	if err := o.Client.Get(ctx, client.ObjectKey{Namespace: kpackTestNamespace, Name: signing}, &key); err != nil {
		t.Fatal(err)
	}
	if string(key.Data["cosign.key"]) != "redacted-key" || string(key.Data["cosign.password"]) != "redacted-password" {
		t.Error("the signing key's copy does not hold the key and its password")
	}
}

// A release whose Image an operator without KpackNamespace created is built to
// its end where it runs, and not once more in kpack's own namespace.
func TestKpackBuildStartedBesideTheJobsEndsThere(t *testing.T) {
	for name, tc := range map[string]struct {
		status corev1.ConditionStatus
		phase  Phase
	}{
		"still building": {corev1.ConditionUnknown, PhaseBuilding},
		"built":          {corev1.ConditionTrue, PhaseSucceeded},
		"failed":         {corev1.ConditionFalse, PhaseFailed},
	} {
		t.Run(name, func(t *testing.T) {
			o := kpackNamespaceOptions()
			before := o
			before.KpackNamespace = ""
			o.Client = fakeClient(append(kpackNamespaceSecrets(o), kpackImageWithCondition(before, tc.status, "", "", "zot/hello@sha256:1"))...)
			obs, err := EnsureBuild(context.Background(), o)
			if err != nil || obs.Phase != tc.phase || obs.Created {
				t.Fatalf("EnsureBuild = %+v, %v; want phase %v and nothing dispatched", obs, err, tc.phase)
			}
			if got := kpackObjects(t, o.Client, kpackTestNamespace); len(got) != 0 {
				t.Errorf("a second build was prepared: %v", got)
			}
			var account corev1.ServiceAccount
			if err := o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: kpackServiceAccountName(o)}, &account); err != nil {
				t.Fatalf("the running build lost its service account: %v", err)
			}
			if listed := account.Secrets; len(listed) != 2 || listed[1].Name != o.SignKeySecret {
				t.Errorf("the service account lists %v, want the signing key beside it, %s", listed, o.SignKeySecret)
			}
		})
	}
}

// Every reader of the build plane finds a kpack Image in kpack's own namespace
// and in the build Jobs'.
func TestKpackImagesAreFoundInBothNamespaces(t *testing.T) {
	ctx := context.Background()
	identity := execution.ArtifactIdentity{Name: opts().Name, UID: opts().AppUID}
	for _, kpackNamespace := range []string{kpackTestNamespace, ""} {
		t.Run("in "+Options{Namespace: "default", KpackNamespace: kpackNamespace}.kpackNamespace(), func(t *testing.T) {
			o := kpackNamespaceOptions()
			o.Revision, o.Workspace, o.KpackNamespace = "gen-3", "tea-one", kpackNamespace
			in := Namespaces{Jobs: o.Namespace, Kpack: kpackTestNamespace}
			o.Client = fakeClient(append(kpackNamespaceSecrets(o), KpackImage(o, testSourceDigest))...)
			if err := ensureKpackCredentials(ctx, o, o.kpackNamespace()); err != nil {
				t.Fatal(err)
			}

			if total, byWorkspace, err := ActiveBuildsByWorkspace(ctx, o.Client, in); err != nil || total != 1 || byWorkspace["tea-one"] != 1 {
				t.Errorf("active builds = %d, %v, %v; want the one", total, byWorkspace, err)
			}
			if census, err := CountBuilds(ctx, o.Client, in, signalsEpoch); err != nil || census.Active != 1 {
				t.Errorf("census = %+v, %v; want the one build", census, err)
			}
			if started, err := ReleaseBuildStarted(ctx, o.Client, in, o.Name, o.AppUID, "gen-3"); err != nil || !started {
				t.Errorf("the release's build started = %t, %v", started, err)
			}
			if err := StopRevision(ctx, o.Client, in, identity, "gen-3"); err != nil {
				t.Fatal(err)
			}
			if total, _, err := ActiveBuildsByWorkspace(ctx, o.Client, in); err != nil || total != 0 {
				t.Errorf("active builds after the stop = %d, %v", total, err)
			}
			if err := PruneKpackRevisions(ctx, o.Client, in, identity, "gen-4"); err != nil {
				t.Fatal(err)
			}
			left := append(kpackObjects(t, o.Client, kpackTestNamespace), kpackObjects(t, o.Client, o.Namespace)...)
			if !slices.Equal(left, []string{"Secret " + o.SignKeySecret, "Secret " + o.PushSecret}) {
				t.Errorf("gen-4's stored build left %v, want the two Secrets that are not kpack's", left)
			}
		})
	}
}

// The App's label names its namespace on a build Pod that runs in another one,
// as the log-shipper reads it: kpack's namespace counts, not the Jobs'.
func TestKpackBuildPodNamesItsAppsNamespace(t *testing.T) {
	o := opts()
	o.AppNamespace, o.KpackNamespace = o.Namespace, kpackTestNamespace
	if got := KpackImage(o, testSourceDigest).GetLabels()[execution.LabelAppNamespace]; got != o.Namespace {
		t.Errorf("the Image's App namespace label = %q, want %q", got, o.Namespace)
	}
	o.KpackNamespace = ""
	if got, ok := KpackImage(o, testSourceDigest).GetLabels()[execution.LabelAppNamespace]; ok {
		t.Errorf("an Image in the App's own namespace is labelled %q", got)
	}
}
