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
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func kpackSourceURL(t *testing.T, image *unstructured.Unstructured) string {
	t.Helper()
	url, found, err := unstructured.NestedString(image.Object, "spec", "source", "git", "url")
	if err != nil || !found {
		t.Fatalf("kpack Image has no spec.source.git.url (found=%v err=%v)", found, err)
	}
	return url
}

// TestKpackImageFetchesGitHubSSHSpellingsOverHTTPS pins the kpack plane to the
// rewrite every other build plane applies (w8/130): bex-api admits GitHub's SSH
// spellings, and kpack, which holds no SSH key, must be handed the HTTPS URL or
// every build of such a service fails. An HTTPS URL is passed through as is.
func TestKpackImageFetchesGitHubSSHSpellingsOverHTTPS(t *testing.T) {
	for _, repo := range []string{
		"git@github.com:o/r.git",
		"ssh://git@github.com/o/r.git",
		"ssh://github.com/o/r.git",
	} {
		o := opts()
		o.Repo = repo
		if got := kpackSourceURL(t, KpackImage(o)); got != "https://github.com/o/r.git" {
			t.Errorf("Repo %q: spec.source.git.url = %q, want https://github.com/o/r.git", repo, got)
		}
	}
	for _, repo := range []string{"https://github.com/o/r.git", "https://gitlab.example/Group/Sub/r"} {
		o := opts()
		o.Repo = repo
		if got := kpackSourceURL(t, KpackImage(o)); got != repo {
			t.Errorf("spec.source.git.url = %q, want the HTTPS repo %q byte for byte", got, repo)
		}
	}
}

func kpackCloneOptions(repo string) Options {
	o := opts()
	o.Repo = repo
	o.CloneSecret = "hello-clone"
	clone := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: o.CloneSecret, Namespace: o.Namespace},
		Data: map[string][]byte{"token": []byte("redacted-token")}}
	o.Client = fakeClient(clone)
	return o
}

// TestKpackCloneTokenAcceptsGitHubSSHSpelling: bex-api mints a clone token for
// a private repo spelled git@github.com:…, and kpack fetches it from
// https://github.com, so the token must attach to that origin. Refusing the
// spelling failed every deploy of such a service at dispatch.
func TestKpackCloneTokenAcceptsGitHubSSHSpelling(t *testing.T) {
	o := kpackCloneOptions("git@github.com:o/r.git")
	if err := ensureKpackCredentials(context.Background(), o); err != nil {
		t.Fatalf("ensureKpackCredentials: %v", err)
	}
	var git corev1.Secret
	gitName := kpackArtifactName(o, "bld-"+o.Name+"-kpack-git", kpackGitSecretPurpose)
	if err := o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: gitName}, &git); err != nil {
		t.Fatalf("git Secret: %v", err)
	}
	if got := git.Annotations["kpack.io/git"]; got != "https://github.com" {
		t.Errorf("git Secret kpack.io/git = %q, want https://github.com", got)
	}
	if git.Type != corev1.SecretTypeBasicAuth || string(git.Data[corev1.BasicAuthPasswordKey]) != "redacted-token" {
		t.Errorf("git Secret = type %s, password %q; want the clone token as BasicAuth", git.Type, git.Data[corev1.BasicAuthPasswordKey])
	}
}

// TestKpackCloneTokenRefusesNonGitHubOrigins: the rewrite widens nothing. A
// lookalike of a GitHub SSH spelling is not rewritten, and a token is still
// presented to no origin but https://github.com.
func TestKpackCloneTokenRefusesNonGitHubOrigins(t *testing.T) {
	for _, repo := range []string{
		"https://evil.example/o/r.git",
		"git@github.com.evil.example:o/r.git",
		"ssh://git@github.com.evil.example/o/r.git",
		"ssh://git@github.com:22/o/r.git",
	} {
		if err := ensureKpackCredentials(context.Background(), kpackCloneOptions(repo)); err == nil {
			t.Errorf("Repo %q: clone token accepted for a non-github.com origin", repo)
		}
	}
}

// TestKpackRefusesASourceItCannotFetchOverHTTPS: a repository bex-api would
// not admit (an App CR written some other way) fails the build for good,
// naming the forms that build, before any kpack object is created. A GitHub
// SSH spelling is not such a repository.
func TestKpackRefusesASourceItCannotFetchOverHTTPS(t *testing.T) {
	for _, repo := range []string{
		"http://github.com/o/r.git",
		"git@gitlab.com:o/r.git",
		"ssh://git@github.com:22/o/r.git",
		"/srv/git/r.git",
		"",
	} {
		o := opts()
		o.Builder = BuilderBuildpack
		o.Repo = repo
		o.Client = fakeClient()
		obs, err := EnsureBuild(context.Background(), o)
		if err != nil {
			t.Fatalf("Repo %q: EnsureBuild: %v (want a terminal failure, not a retried error)", repo, err)
		}
		if obs.Phase != PhaseFailed || obs.Fault != FaultTenant || !strings.Contains(obs.Tail, "git@github.com:owner/repo.git") {
			t.Errorf("Repo %q: observation = %+v; want a tenant build failure naming the supported forms", repo, obs)
		}
		image := newKpackImage()
		if err := o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: kpackImageName(o)}, image); !apierrors.IsNotFound(err) {
			t.Errorf("Repo %q: kpack Image lookup = %v; want none created", repo, err)
		}
	}

	o := opts()
	o.Builder = BuilderBuildpack
	o.Repo = "git@github.com:o/r.git"
	o.Client = fakeClient()
	obs, err := EnsureBuild(context.Background(), o)
	if err != nil || obs.Phase != PhaseBuilding {
		t.Fatalf("GitHub SSH spelling: EnsureBuild = %+v, %v; want the kpack Image dispatched", obs, err)
	}
	image := newKpackImage()
	if err := o.Client.Get(context.Background(), client.ObjectKey{Namespace: o.Namespace, Name: kpackImageName(o)}, image); err != nil {
		t.Fatalf("GitHub SSH spelling: kpack Image: %v", err)
	}
	if got := kpackSourceURL(t, image); got != "https://github.com/o/r.git" {
		t.Errorf("dispatched kpack Image fetches %q, want https://github.com/o/r.git", got)
	}
}
