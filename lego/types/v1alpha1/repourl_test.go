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

package v1alpha1

import "testing"

// TestGitHubHTTPSRepo pins the one mapping every fetch plane and bex-api's
// token minting share: each GitHub SSH spelling becomes its https://github.com/
// URL, and anything else, a lookalike host included, is returned untouched.
func TestGitHubHTTPSRepo(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"git@github.com:o/r.git", "https://github.com/o/r.git"},
		{"ssh://git@github.com/o/r.git", "https://github.com/o/r.git"},
		{"ssh://github.com/o/r", "https://github.com/o/r"},
		{"https://github.com/o/r.git", "https://github.com/o/r.git"},
		{"https://gitlab.com/o/r.git", "https://gitlab.com/o/r.git"},
		{"http://github.com/o/r", "http://github.com/o/r"},
		{"git@gitlab.com:o/r.git", "git@gitlab.com:o/r.git"},
		{"ssh://git@github.com.evil.example/o/r", "ssh://git@github.com.evil.example/o/r"},
		{"git@github.com.evil.example:o/r", "git@github.com.evil.example:o/r"},
		{" git@github.com:o/r.git", " git@github.com:o/r.git"},
		{"", ""},
	} {
		if got := GitHubHTTPSRepo(c.in); got != c.want {
			t.Errorf("GitHubHTTPSRepo(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, prefix := range GitHubSSHRepoPrefixes {
		if got, want := GitHubHTTPSRepo(prefix+"o/r"), "https://github.com/o/r"; got != want {
			t.Errorf("GitHubHTTPSRepo(%q) = %q, want %q: every admitted SSH spelling must be rewritten", prefix+"o/r", got, want)
		}
	}
}
