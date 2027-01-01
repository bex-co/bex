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

package dockerhub

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var digest = "sha256:" + strings.Repeat("a", 64)

// logged collects what ReadMirror logs, one line per call.
type logged []string

func (l *logged) Info(msg string, keysAndValues ...any) {
	*l = append(*l, strings.TrimSpace(msg+" "+fmt.Sprintln(keysAndValues...)))
}

func TestReadMirror(t *testing.T) {
	other := "sha256:" + strings.Repeat("b", 64)
	hubAnswer, mirrorAnswer := errors.New("hub answered 404"), errors.New("mirror answered 429")
	for name, tc := range map[string]struct {
		reference, named string
		headErr, readErr error
		asked            string // the digest the mirror is asked for, "" when it is not asked
		served           bool
		err              error
		log              string
	}{
		"a tag the mirror serves": {reference: "1.27", named: digest, asked: digest, served: true,
			log: "read the image's metadata from the Docker Hub mirror digest " + digest},
		"a digest the mirror serves": {reference: digest, named: digest, asked: digest, served: true,
			log: "read the image's metadata from the Docker Hub mirror digest " + digest},
		"the mirror fails": {reference: "1.27", named: digest, readErr: mirrorAnswer, asked: digest,
			log: "the Docker Hub mirror did not serve the image; reading it from Docker Hub digest " + digest + " reason mirror answered 429"},
		"Docker Hub's failure is the answer": {reference: "1.27", named: digest, headErr: hubAnswer, err: hubAnswer},
		"no digest named":                    {reference: "1.27", log: "Docker Hub named no digest for the image; reading it from Docker Hub"},
		"not a sha256 digest":                {reference: "1.27", named: "sha512:" + strings.Repeat("a", 128), log: "Docker Hub named no digest for the image; reading it from Docker Hub"},
		"another digest than the one asked":  {reference: digest, named: other, log: "Docker Hub named no digest for the image; reading it from Docker Hub"},
	} {
		t.Run(name, func(t *testing.T) {
			var log logged
			var asked string
			served, err := ReadMirror(t.Context(), &log, tc.reference,
				func(context.Context) (string, error) { return tc.named, tc.headErr },
				func(_ context.Context, digest string) error {
					asked = digest
					return tc.readErr
				})
			if served != tc.served || !errors.Is(err, tc.err) || asked != tc.asked {
				t.Errorf("served %v, err %v, the mirror was asked for %q; want %v, %v, %q", served, err, asked, tc.served, tc.err, tc.asked)
			}
			if got := strings.Join(log, "\n"); got != tc.log {
				t.Errorf("log = %q, want %q", got, tc.log)
			}
		})
	}
}

// A mirror that never answers is given up on, and Docker Hub's HEAD does not
// spend the mirror's time.
func TestReadMirrorLimitsTheMirrorAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		served, err := ReadMirror(t.Context(), new(logged), "1.27",
			func(ctx context.Context) (string, error) {
				time.Sleep(2 * MirrorTimeout)
				return digest, ctx.Err()
			},
			func(ctx context.Context, _ string) error {
				<-ctx.Done()
				return ctx.Err()
			})
		if took := time.Since(started); served || err != nil || took != 3*MirrorTimeout {
			t.Fatalf("served %v, err %v after %s; want the mirror given up on %s after the HEAD", served, err, took, MirrorTimeout)
		}
	})
}

func TestIsHost(t *testing.T) {
	for host, want := range map[string]bool{
		"docker.io": true, "index.docker.io": true, APIHost: true,
		"": false, "ghcr.io": false, MirrorHost: false, "docker.io.example.com": false, "docker.io:443": false,
	} {
		if got := IsHost(host); got != want {
			t.Errorf("IsHost(%q) = %v, want %v", host, got, want)
		}
	}
}
