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
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/registryread/registrytest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestRegistryLogin(t *testing.T) {
	const account = "123456789012"
	for host, want := range map[string]string{
		registrytest.ECRHost:                              "AWS",
		account + ".dkr.ecr-fips.us-east-1.amazonaws.com": "AWS",
		account + ".dkr-ecr.us-east-1.on.aws":             "AWS",
		account + ".dkr.ecr.cn-north-1.amazonaws.com.cn":  "AWS",
		"https://" + registrytest.ECRHost + "/":           "AWS", // stored before w4/149
		registrytest.ECRHost + ".example.com":             account,
		account + "-dkr-ecr.us-east-1.elb.amazonaws.com":  account,
		"dkr.ecr.example.com":                             account,
		"us-docker.pkg.dev":                               account,
		"docker.io":                                       account,
		"registry.example.com:5000":                       account,
	} {
		if got := registryLogin(host, account, "token"); got != (registryread.Credential{Username: want, Password: "token"}) {
			t.Errorf("registryLogin(%q) = %+v, want the name %q", host, got, want)
		}
	}
}

// w27/006: Render has an ECR credential name the AWS account ID as its
// Username, and ECR signs in only "AWS". Whatever name is stored, every login
// bex sends ECR carries that one, and the credential still shows what was
// entered. Any other registry gets the stored name.
func TestEveryRegistryLoginUsesTheRegistrysName(t *testing.T) {
	newECR := func(t *testing.T) *registrytest.Registry { return registrytest.NewECR(t, registrytest.ECRHost) }
	newOther := func(t *testing.T) *registrytest.Registry { return registrytest.New(t) }
	for _, tc := range []struct {
		name          string
		registry      func(*testing.T) *registrytest.Registry
		host, token   string
		stored, login string
	}{
		{"ECR, an account ID", newECR, registrytest.ECRHost, registrytest.ECRToken, "123456789012", "AWS"},
		{"ECR, a dashed account ID", newECR, registrytest.ECRHost, registrytest.ECRToken, "1234-5678-9012", "AWS"},
		{"ECR, AWS", newECR, registrytest.ECRHost, registrytest.ECRToken, "AWS", "AWS"},
		{"another registry", newOther, registrytest.Host, registrytest.Password, registrytest.Username, registrytest.Username},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			s, _, _ := newTestService()
			reg := tc.registry(t)
			s.ImageCheck = &registryread.Checker{Transport: reg.Transport()}
			reg.Push("private/app:1", registryread.DefaultPlatform)
			image := tc.host + "/private/app:1"
			request := CreateRequest{Host: tc.host, Username: tc.stored, Secret: tc.token}
			old, err := s.Create(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			app := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"},
				Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: image, RegistryCredentialID: &old.ID},
			}
			if err := s.Client.Create(ctx, app); err != nil {
				t.Fatal(err)
			}

			// The image check.
			if verdict, err := s.IsDeployableImage(ctx, image, old.ID); err != nil || !verdict.Deployable {
				t.Fatalf("image check = %+v, %v", verdict, err)
			}

			// The pull Secret.
			name, ok, err := s.materializePullSecret(ctx, core.DefaultTenant, app, image, &old.ID)
			if err != nil || !ok {
				t.Fatalf("materialize: ok %v, %v", ok, err)
			}
			wantPullLogin(t, s, name, tc.host, tc.login, tc.token)

			// A replacement with a new credential, then with a stored one.
			if result, err := s.ValidateRegistryCredentialUpdate(ctx, old.ID, "", &request); err != nil || !result.Valid {
				t.Fatalf("replacement by a new credential = %+v, %v", result, err)
			}
			replacement, err := s.Create(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			s.RebindService = func(ctx context.Context, name, _, newID string) error {
				app.Spec.RegistryCredentialID = &newID
				return s.Client.Update(ctx, app)
			}
			if err := s.UpdateRegistryCredentialOnServices(ctx, old.ID, replacement.ID); err != nil {
				t.Fatalf("replacement by a stored credential: %v", err)
			}
			wantPullLogin(t, s, appv1alpha1.ExternalRegistryPullSecretName("web", replacement.ID), tc.host, tc.login, tc.token)

			// The refresh a restart or rollback makes, through the replaced
			// credential's Secret.
			rotated := "rotated-token"
			if _, err := s.Update(ctx, replacement.ID, UpdateRequest{Secret: &rotated}); err != nil {
				t.Fatal(err)
			}
			name, err = s.DeployPullSecretSource().RefreshHistoricalPullSecret(ctx, core.DefaultTenant, app, old.ID)
			if err != nil {
				t.Fatal(err)
			}
			wantPullLogin(t, s, name, tc.host, tc.login, rotated)

			logins := reg.Logins()
			if len(logins) == 0 || slices.ContainsFunc(logins, func(login string) bool { return login != tc.login }) {
				t.Errorf("the registry was sent the names %q, want only %q", logins, tc.login)
			}
			for _, id := range []string{old.ID, replacement.ID} {
				if row, err := s.Get(ctx, id); err != nil || row.Username != tc.stored {
					t.Errorf("credential %s shows username %q, %v; want %q as entered", id, row.Username, err, tc.stored)
				}
			}
		})
	}
}

// wantPullLogin checks the login the pull Secret name holds for host, in both
// forms pullers read.
func wantPullLogin(t *testing.T, s *Service, name, host, username, password string) {
	t.Helper()
	var secret corev1.Secret
	if err := s.Client.Get(t.Context(), client.ObjectKey{Namespace: "default", Name: name}, &secret); err != nil {
		t.Fatal(err)
	}
	type login struct{ Username, Password, Auth string }
	var doc struct{ Auths map[string]login }
	if err := json.Unmarshal(secret.Data[corev1.DockerConfigJsonKey], &doc); err != nil {
		t.Fatal(err)
	}
	want := login{username, password, base64.StdEncoding.EncodeToString([]byte(username + ":" + password))}
	if got := doc.Auths[host]; got != want || len(doc.Auths) != 1 {
		t.Fatalf("pull Secret %s holds %+v, want %+v for %s alone", name, doc.Auths, want, host)
	}
}
