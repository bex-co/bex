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

package registryread

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"

	v1 "github.com/google/go-containerregistry/pkg/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A verdict's reason is isDeployableImage's failureReason. It states what
// failed and never repeats the reference, its host, repository or tag, or the
// registry client's text, which quotes the URL it read: a reference may be a
// secret pasted into the wrong field (ADR006, w22/120).
func TestCheckReasonsDoNotRepeatTheReference(t *testing.T) {
	const marker = "sk-live-M1214MARKER"
	lower := strings.ToLower(marker) // a host and a repository are lower case
	host := lower + ".test"
	repoTag := "acme/" + lower + ":" + marker
	reference := host + "/" + repoTag
	ctx := context.Background()

	answering := func(status int) func(*fakeRegistry) {
		return func(f *fakeRegistry) {
			f.pushImage(repoTag, DefaultPlatform)
			f.override = func(w http.ResponseWriter, r *http.Request) bool {
				if strings.Contains(r.URL.Path, "/manifests/") {
					http.Error(w, `{"errors":[{"code":"DENIED","message":"requested access to the resource is denied"}]}`, status)
					return true
				}
				return false
			}
		}
	}
	for _, tc := range []struct {
		name         string
		private      bool
		setup        func(*fakeRegistry)
		cred         *Credential
		code, reason string
	}{
		{name: "404", setup: answering(http.StatusNotFound),
			code: FailureDoesNotExist, reason: "the registry has no such image"},
		{name: "401 to an anonymous read", setup: answering(http.StatusUnauthorized),
			code: FailureDoesNotExist, reason: "the registry refused an anonymous read"},
		{name: "403 to a credential", setup: answering(http.StatusForbidden), cred: &Credential{Username: user, Password: password},
			code: FailureDoesNotExist, reason: "the credential cannot read this image"},
		{name: "the token endpoint refuses the credential", private: true, cred: &Credential{Username: user, Password: "not-it"},
			code: FailureInvalidRegistryCredential, reason: "the registry refused the credential"},
		{name: "429", setup: answering(http.StatusTooManyRequests), reason: "the registry is limiting reads; try again later"},
		{name: "500", setup: answering(http.StatusInternalServerError), reason: "the registry answered HTTP 500"},
		{name: "an image for another platform", setup: func(f *fakeRegistry) { f.pushImage(repoTag, linuxARM64) },
			code: FailureUnsupportedPlatform, reason: "the image is a linux/arm64 image; images must be built for linux/amd64"},
		{name: "an index without the platform", setup: func(f *fakeRegistry) { f.pushIndex(repoTag, linuxARM64) },
			code: FailureUnsupportedPlatform, reason: "the image's index has no linux/amd64 image"},
		{name: "too large", setup: func(f *fakeRegistry) { f.pushSized(repoTag, appv1alpha1.MaxImageCompressedBytes+1) },
			code: FailureImageTooLarge, reason: "the image is 10000000001 bytes compressed; the limit is 10000000000 bytes"},
		{name: "a config size out of range", setup: func(f *fakeRegistry) { f.pushEdited(repoTag, func(m *v1.Manifest) { m.Config.Size = 0 }) },
			reason: "the image cannot be read: its manifest declares a 0-byte config"},
		{name: "a layer size out of range", setup: func(f *fakeRegistry) { f.pushEdited(repoTag, func(m *v1.Manifest) { m.Layers[0].Size = -1 }) },
			reason: "the image has an unreadable manifest: layer sizes out of range"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeRegistry(t, tc.private)
			if tc.setup != nil {
				tc.setup(f)
			}
			c := &Checker{Transport: routes{host: f.srv, registryHost: f.srv, cdnHost: f.srv}}
			wantValueFree(t, c.Check(ctx, reference, tc.cred), tc.code, tc.reason, lower)
		})
	}

	// Nothing answers: the host does not resolve, or the dial fails.
	for _, tc := range []struct {
		name         string
		err          error
		code, reason string
	}{
		{"no such host", &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}, FailureDoesNotExist, "the registry host does not exist"},
		{"no answer", errors.New("connection refused"), "", "the registry could not be read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &Checker{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, tc.err })}
			wantValueFree(t, c.Check(ctx, reference, nil), tc.code, tc.reason, lower)
		})
	}

	t.Run("unparseable", func(t *testing.T) {
		wantValueFree(t, (&Checker{}).Check(ctx, host+"/acme/"+lower+":::"+marker, nil),
			FailureInvalidInputURL, "image reference is malformed; name one as", lower)
	})
}

// wantValueFree fails unless got refuses with code and a reason that says
// reason, and fails when that reason repeats marker in any case.
func wantValueFree(t *testing.T, got Verdict, code, reason, marker string) {
	t.Helper()
	if got.Deployable || got.Code != code || !strings.Contains(got.Reason, reason) {
		t.Errorf("verdict = %+v, want code %q and a reason that says %q", got, code, reason)
	}
	if strings.Contains(strings.ToLower(got.Reason), marker) {
		t.Errorf("reason %q repeats the reference", got.Reason)
	}
}
