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

package store

import (
	"strings"
	"testing"
)

// An image reference refusal states the rule it breaks and never repeats the
// reference, its registry host or the parser's text quoting it: a secret
// pasted into an image field must not come back (ADR006, w22/m1215).
func TestImageRefusalsDoNotRepeatTheReference(t *testing.T) {
	const marker = "sk-live-m1214marker"
	for _, tc := range []struct {
		name, image, rule string
	}{
		{"uppercase repository", "ghcr.io/" + strings.ToUpper(marker) + "/web:1", "the repository name must be lowercase"},
		{"malformed", "docker.io/library/" + marker + ":not a tag", "image reference is malformed; name one as"},
		{"bad tag", "docker.io/library/web:-" + marker, "image reference is malformed"},
		{"hex repository", strings.Repeat("ab", 32), "must not be a 64-character hexadecimal string"},
		{"digest format", "nginx@sha256:" + marker + strings.Repeat("0", 64-len(marker)), "wrong digest format"},
		{"digest algorithm", "nginx@" + marker + ":abc", "image digest is invalid"},
		{"digest length", "nginx@sha256:" + strings.Repeat("a", 63), "wrong digest length"},
		{"private host", marker + ".lan/web:1", "image registry host is not a public registry"},
		{"local host", marker + ".local:5000/web:1", "image registry host is not a public registry"},
		{"repository too long", "ghcr.io/" + marker + "/" + strings.Repeat("r", 256), "at most 255 characters"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateImage(tc.image)
			if err == nil || !strings.Contains(err.Error(), tc.rule) {
				t.Fatalf("ValidateImage(%q) = %v, want %q", tc.image, err, tc.rule)
			}
			if strings.Contains(strings.ToLower(err.Error()), marker) {
				t.Errorf("ValidateImage(%q) = %q repeats the reference", tc.image, err)
			}
		})
	}

	defer func(policy bool) { PublicImageRegistries = policy }(PublicImageRegistries)
	PublicImageRegistries = false
	if err := ValidateImage(marker + ".example.com/web:1"); err == nil || err.Error() != "image registry host is not trusted" {
		t.Errorf("untrusted host = %v, want the rule alone", err)
	}

	if _, err := ImageRepository(strings.ToUpper(marker)); err == nil || strings.Contains(strings.ToLower(err.Error()), marker) {
		t.Errorf("ImageRepository = %v, want a refusal that does not repeat the reference", err)
	}
}
