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

package registrycreds

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/registryread/registrytest"
	"github.com/bex-co/bex/lego/types/registrylogin"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	eastHost = registrytest.ECRHost
	westHost = "210987654321.dkr.ecr.eu-west-1.amazonaws.com"
)

// wantPullHosts checks that the pull Secret name signs in to exactly hosts, as
// username with password, and leaves a Dockerfile build the same login for
// registry ("" for a credential that names its host).
func wantPullHosts(t *testing.T, s *Service, step, name string, hosts []string, registry, username, password string) {
	t.Helper()
	var secret corev1.Secret
	if err := s.Client.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: name}, &secret); err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	var doc struct {
		Auths map[string]struct{ Username, Password, Auth string }
	}
	if err := json.Unmarshal(secret.Data[corev1.DockerConfigJsonKey], &doc); err != nil {
		t.Fatalf("%s: %v", step, err)
	}
	got := slices.Sorted(maps.Keys(doc.Auths))
	if want := slices.Sorted(slices.Values(hosts)); !slices.Equal(got, want) {
		t.Errorf("%s: %s signs in to %v, want %v", step, name, got, want)
	}
	for host, login := range doc.Auths {
		if login.Username != username || login.Password != password || login.Auth != base64.StdEncoding.EncodeToString([]byte(username+":"+password)) {
			t.Errorf("%s: %s signs in to %s as %+v, want %s with the credential's token", step, name, host, login, username)
		}
	}
	raw, ok := secret.Data[registrylogin.SecretKey]
	if registry == "" {
		if ok {
			t.Errorf("%s: %s offers a build every host of a registry, but the credential names one", step, name)
		}
		return
	}
	var login registrylogin.Login
	if err := json.Unmarshal(raw, &login); err != nil || login != (registrylogin.Login{Registry: registry, Username: username, Password: password}) {
		t.Errorf("%s: %s leaves a build %+v, %v; want the %s login", step, name, login, err, registry)
	}
}

// w27/m1136: one ECR credential created as Render's are, with a registry and
// no host, through a service's life. The image always names the host, so any
// step that fell back to a stored one would sign in to "" here.
func TestCredentialWithoutAHostThroughAServicesLife(t *testing.T) {
	ctx := t.Context()
	s, _, _ := newTestService()
	east, west := registrytest.NewECR(t, eastHost), registrytest.NewECR(t, westHost)
	s.ImageCheck = &registryread.Checker{Transport: registrytest.Route(east, west)}
	east.Push("private/app:1", registryread.DefaultPlatform)
	west.Push("private/app:2", registryread.DefaultPlatform)
	eastImage, westImage := eastHost+"/private/app:1", westHost+"/private/app:2"
	pulls := s.DeployPullSecretSource()

	request := CreateRequest{Registry: "AWS_ECR", Username: "123456789012", Secret: registrytest.ECRToken}
	cred, err := s.Create(ctx, request)
	if err != nil || cred.Host != "" || cred.Registry != "AWS_ECR" {
		t.Fatalf("create = %+v, %v", cred, err)
	}
	for _, image := range []string{eastImage, westImage} {
		if verdict, err := s.IsDeployableImage(ctx, image, cred.ID); err != nil || !verdict.Deployable {
			t.Fatalf("image check of %s = %+v, %v", image, verdict, err)
		}
	}

	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: eastImage, RegistryCredentialID: &cred.ID},
	}
	if err := s.Client.Create(ctx, app); err != nil {
		t.Fatal(err)
	}
	secretName := appv1alpha1.ExternalRegistryPullSecretName("web", cred.ID)
	want := func(step, name string, hosts ...string) {
		t.Helper()
		wantPullHosts(t, s, step, name, hosts, "AWS_ECR", "AWS", registrytest.ECRToken)
	}
	deploy := func(step string, hosts ...string) {
		t.Helper()
		if name, ok, err := pulls.MaterializePullSecret(ctx, core.DefaultTenant, app, app.Spec.Image, app.Spec.RegistryCredentialID); err != nil || !ok || name != secretName {
			t.Fatalf("%s: %q, %v, %v", step, name, ok, err)
		}
		want(step, secretName, hosts...)
	}
	deploy("first deploy", eastHost)
	app.Status.Image = eastImage

	// The image moves to another account, and that deploy fails: the serving
	// release has to pull again wherever its pod moves.
	app.Spec.Image = westImage
	deploy("image moved to another account", eastHost, westHost)
	if refreshed, err := pulls.RefreshHistoricalPullSecret(ctx, core.DefaultTenant, app, eastImage, cred.ID); err != nil ||
		refreshed != (appv1alpha1.ReleaseRegistryBinding{CredentialID: cred.ID, PullSecret: secretName}) {
		t.Fatalf("restart refreshed %+v, %v", refreshed, err)
	}
	want("restart of the serving release", secretName, eastHost, westHost)

	// The next one goes live, and the old account's host is dropped.
	app.Status.Image = westImage
	deploy("a deploy after the move", westHost)
	digest := "@sha256:" + strings.Repeat("a", 64)
	if _, err := pulls.RefreshHistoricalPullSecret(ctx, core.DefaultTenant, app, eastHost+"/private/app"+digest, cred.ID); err != nil {
		t.Fatal(err)
	}
	want("rollback to the other account", secretName, eastHost, westHost)
	app.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 3, Image: eastHost + "/private/app" + digest}
	deploy("a deploy while that rollback pulls", eastHost, westHost)
	app.Spec.ReleaseConfig = nil

	// A release bex serves from its own registry pulls nothing with it.
	if _, err := pulls.RefreshHistoricalPullSecret(ctx, core.DefaultTenant, app, "zot.bex-system.svc:5000/web"+digest, cred.ID); err != nil {
		t.Fatal(err)
	}
	want("restart of an image in bex's registry", secretName, westHost)

	// Replaced by another one of its registry, which an earlier release's
	// Secret signs in with too.
	next := request
	next.Name = "rotated"
	replacement, err := s.Create(ctx, next)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Client.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	s.RebindService = func(ctx context.Context, _, _, newID string) error {
		app.Spec.RegistryCredentialID = &newID
		return s.Client.Update(ctx, app)
	}
	if err := s.UpdateRegistryCredentialOnServices(ctx, cred.ID, replacement.ID); err != nil {
		t.Fatal(err)
	}
	replacementName := appv1alpha1.ExternalRegistryPullSecretName("web", replacement.ID)
	want("the replacement", replacementName, westHost)
	want("the replaced credential's Secret", secretName, westHost)
	if _, err := pulls.RefreshHistoricalPullSecret(ctx, core.DefaultTenant, app, eastImage, cred.ID); err != nil {
		t.Fatal(err)
	}
	want("rollback past the replacement", secretName, eastHost, westHost)

	// Deleting both leaves no copy of either token.
	if err := s.Delete(ctx, cred.ID); err != nil {
		t.Fatal(err)
	}
	app.Spec.RegistryCredentialID = nil
	if err := s.Client.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, replacement.ID); err != nil {
		t.Fatal(err)
	}
	var left corev1.SecretList
	if err := s.Client.List(ctx, &left); err != nil || len(left.Items) != 0 {
		t.Errorf("%d pull Secrets outlive their credentials, %v", len(left.Items), err)
	}
	for host, registry := range map[string]*registrytest.Registry{eastHost: east, westHost: west} {
		if logins := registry.Logins(); len(logins) == 0 || slices.ContainsFunc(logins, func(name string) bool { return name != "AWS" }) {
			t.Errorf("%s was sent the names %q, want only AWS", host, logins)
		}
	}
}

// A Google credential without a host serves each location and gcr.io, under
// the username it stores.
func TestGoogleCredentialWithoutAHostServesEveryLocation(t *testing.T) {
	ctx := t.Context()
	s, _, _ := newTestService()
	hosts := []string{"us-docker.pkg.dev", "europe-west1-docker.pkg.dev", "eu.gcr.io"}
	var regs []*registrytest.Registry
	for _, host := range hosts {
		reg := registrytest.NewAt(t, host)
		reg.Push("private/app:1", registryread.DefaultPlatform)
		regs = append(regs, reg)
	}
	s.ImageCheck = &registryread.Checker{Transport: registrytest.Route(regs...)}
	cred, err := s.Create(ctx, CreateRequest{Registry: "GOOGLE_ARTIFACT", Username: registrytest.Username, Secret: registrytest.Password})
	if err != nil {
		t.Fatal(err)
	}
	for _, host := range hosts {
		image := host + "/private/app:1"
		if verdict, err := s.IsDeployableImage(ctx, image, cred.ID); err != nil || !verdict.Deployable {
			t.Errorf("image check of %s = %+v, %v", image, verdict, err)
		}
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: appv1alpha1.AppSpec{Image: image}}
		name, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, image, &cred.ID)
		if err != nil {
			t.Fatal(err)
		}
		wantPullHosts(t, s, host, name, []string{host}, "GOOGLE_ARTIFACT", registrytest.Username, registrytest.Password)
	}
}

type noRequests struct{ t *testing.T }

func (n noRequests) RoundTrip(req *http.Request) (*http.Response, error) {
	n.t.Errorf("a request reached %s", req.URL.Host)
	return nil, errors.New("no request may be made")
}

// Choosing a service's credential takes less permission than reading one, so
// the token must go to no host outside the credential's registry: not one that
// only looks like it, nor, for a credential with a host, any other.
func TestCredentialNeverSignsInOutsideItsScope(t *testing.T) {
	ctx := t.Context()
	s, _, kv := newTestService()
	s.ImageCheck = &registryread.Checker{Transport: noRequests{t}}
	google := []string{"x-docker.pkg.dev.example.com", "us-docker.pkg.dev.example.com", "gcr.io.example.com", "example-gcr.io", "us-npm.pkg.dev", eastHost}
	ecr := []string{eastHost + ".example.com", "123456789012-dkr-ecr.us-east-1.elb.amazonaws.com", "123456789012.dkr.ecr.a.us-east-1.elb.amazonaws.com",
		"dkr.ecr.example.com", "123456789012.dkr-ecr.lambda-url.us-east-1.on.aws", "public.ecr.aws", "us-docker.pkg.dev"}
	for _, tc := range []struct {
		request CreateRequest
		names   string // what the refusal calls the credential's registry
		hosts   []string
	}{
		{CreateRequest{Registry: "GOOGLE_ARTIFACT"}, "Google Artifact", google},
		{CreateRequest{Registry: "AWS_ECR"}, "AWS ECR", ecr},
		{CreateRequest{Registry: "GOOGLE_ARTIFACT", Host: "us-docker.pkg.dev"}, "us-docker.pkg.dev", append(google, "eu-docker.pkg.dev", "gcr.io")},
		{CreateRequest{Registry: "AWS_ECR", Host: eastHost}, eastHost, append(ecr, westHost)},
	} {
		tc.request.Username, tc.request.Secret = "u", "fixture-token"
		cred, err := s.Create(ctx, tc.request)
		if err != nil {
			t.Fatal(err)
		}
		// Refused before the token is read at all.
		kv.failGet = errors.New("the stored token was read")
		wantReason := "the registry credential is for " + tc.names + "; it cannot pull from another registry"
		for _, host := range append(tc.hosts, "docker.io", "ghcr.io") {
			image := host + "/acme/app:1"
			verdict, err := s.IsDeployableImage(ctx, image, cred.ID)
			if err != nil || verdict.Deployable || verdict.Code != registryread.FailureInvalidRegistryCredential || verdict.Reason != wantReason {
				t.Errorf("%s credential, image check on %s = %+v, %v; want refused as %q", tc.names, host, verdict, err, wantReason)
			}
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: appv1alpha1.AppSpec{Image: image}}
			if _, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, image, &cred.ID); !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), wantReason) {
				t.Errorf("%s credential, pull Secret for %s: %v, want refused as %q", tc.names, host, err, wantReason)
			}
		}
		kv.failGet = nil
	}
	var written corev1.SecretList
	if err := s.Client.List(ctx, &written); err != nil || len(written.Items) != 0 {
		t.Errorf("%d pull Secrets written for refused images, %v", len(written.Items), err)
	}
}

// A credential stored with a host keeps to it, whatever the App runs, and
// offers a build that host alone.
func TestCredentialWithAHostKeepsToIt(t *testing.T) {
	ctx := t.Context()
	s, st, _ := newTestService()
	cred, err := s.Create(ctx, CreateRequest{Registry: "AWS_ECR", Host: eastHost, Username: "u", Secret: "fixture-token"})
	if err != nil {
		t.Fatal(err)
	}
	// A row written before the registry column reads the same.
	row := st.rows[cred.ID]
	row.Registry = ""
	st.rows[cred.ID] = row
	if got, err := s.Get(ctx, cred.ID); err != nil || got.Registry != "AWS_ECR" || got.Host != eastHost {
		t.Errorf("read of a row without a registry = %+v, %v", got, err)
	}
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
		Spec: appv1alpha1.AppSpec{Image: eastHost + "/app:1"}, Status: appv1alpha1.AppStatus{Image: westHost + "/app:1"}}
	for _, image := range []string{app.Spec.Image, ""} { // an image, and a Dockerfile build
		name, _, err := s.materializePullSecret(ctx, core.DefaultTenant, app, image, &cred.ID)
		if err != nil {
			t.Fatal(err)
		}
		wantPullHosts(t, s, "image "+image, name, []string{eastHost}, "", "AWS", "fixture-token")
	}
}

// The services linked to an image-backed build source pull its image with its
// Secret, so the image they still serve keeps its host after the source moves.
func TestBuildSourceSecretKeepsItsServicesHosts(t *testing.T) {
	ctx := t.Context()
	s, _, _ := newTestService()
	cred, err := s.Create(ctx, CreateRequest{Registry: "AWS_ECR", Username: "u", Secret: "fixture-token"})
	if err != nil {
		t.Fatal(err)
	}
	source := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "source", Namespace: "default"},
		Spec: appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Image: westHost + "/app:2", RegistryCredentialID: &cred.ID}}
	linked := func(name, source, serving string) *appv1alpha1.App {
		return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
			Spec:   appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, BuildSource: &appv1alpha1.BuildSourceLink{Name: source}},
			Status: appv1alpha1.AppStatus{Image: serving}}
	}
	const otherHost = "111122223333.dkr.ecr.us-east-1.amazonaws.com"
	for _, app := range []*appv1alpha1.App{source, linked("web", "source", eastHost+"/app:1"), linked("other", "another", otherHost+"/app:1")} {
		if err := s.Client.Create(ctx, app); err != nil {
			t.Fatal(err)
		}
	}
	name, _, err := s.materializePullSecret(ctx, core.DefaultTenant, source, source.Spec.Image, &cred.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantPullHosts(t, s, "after the move", name, []string{eastHost, westHost}, "AWS_ECR", "AWS", "fixture-token")
}

// A replacement must serve every image the old credential served: the same
// registry, and the same host wherever either names one.
func TestReplacementServesWhatTheOldCredentialDid(t *testing.T) {
	east, west := CreateRequest{Registry: "AWS_ECR", Host: eastHost}, CreateRequest{Registry: "AWS_ECR", Host: westHost}
	anyECR, anyGoogle := CreateRequest{Registry: "AWS_ECR"}, CreateRequest{Registry: "GOOGLE_ARTIFACT"}
	docker := appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: "https://github.com/acme/app", Builder: "dockerfile"}
	image := appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: eastHost + "/private/app:1"}
	for name, tc := range map[string]struct {
		old, replacement CreateRequest
		service          appv1alpha1.AppSpec
		refused          string
		valid            bool
	}{
		"no host by no host":                      {anyECR, anyECR, image, "", true},
		"a host by no host":                       {east, anyECR, image, "", true},
		"no host by the image's host":             {anyECR, east, image, "", true},
		"no host by another host":                 {anyECR, west, image, "", false},
		"a host by another host":                  {east, west, image, "replacement must use the same registry host", false},
		"another registry":                        {anyECR, anyGoogle, image, "replacement must use the same registry", false},
		"a Dockerfile's bases by no host":         {anyECR, anyECR, docker, "", true},
		"a Dockerfile's bases by a host":          {anyECR, east, docker, "", false},
		"a Dockerfile's bases, a host by no host": {east, anyECR, docker, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			s, _, _ := newTestService()
			registry, other := registrytest.NewECR(t, eastHost), registrytest.NewECR(t, westHost)
			registry.Push("private/app:1", registryread.DefaultPlatform)
			s.ImageCheck = &registryread.Checker{Transport: registrytest.Route(registry, other)}
			for _, request := range []*CreateRequest{&tc.old, &tc.replacement} {
				request.Username, request.Secret = "u", registrytest.ECRToken
			}
			old, err := s.Create(ctx, tc.old)
			if err != nil {
				t.Fatal(err)
			}
			stored, err := s.Create(ctx, tc.replacement)
			if err != nil {
				t.Fatal(err)
			}
			tc.service.RegistryCredentialID = &old.ID
			if err := s.Client.Create(ctx, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}, Spec: tc.service}); err != nil {
				t.Fatal(err)
			}
			for kind, validate := range map[string]func() (replacementValidation, error){
				"stored": func() (replacementValidation, error) {
					return s.ValidateRegistryCredentialUpdate(ctx, old.ID, stored.ID, nil)
				},
				"new": func() (replacementValidation, error) {
					return s.ValidateRegistryCredentialUpdate(ctx, old.ID, "", &tc.replacement)
				},
			} {
				result, err := validate()
				if tc.refused != "" {
					if !errors.Is(err, core.ErrBadRequest) || !strings.HasSuffix(err.Error(), tc.refused) {
						t.Errorf("%s: %+v, %v; want refused as %q", kind, result, err, tc.refused)
					}
					continue
				}
				if err != nil || result.Valid != tc.valid || (len(result.InvalidServices) == 0) != tc.valid {
					t.Errorf("%s = %+v, %v; want valid %v", kind, result, err, tc.valid)
				}
			}
		})
	}
}
