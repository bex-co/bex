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

package core

import "testing"

func TestCanonicalRepo(t *testing.T) {
	// Every form of the same repo canonicalizes to one key.
	want := "github.com/octo/app"
	for _, u := range []string{
		"https://github.com/octo/app",
		"https://github.com/octo/app.git",
		"HTTPS://GitHub.com/Octo/App.git",
		"git@github.com:octo/app.git",
		"ssh://git@github.com/octo/app",
		"git://github.com/octo/app.git",
		"https://github.com/octo/app/",
		"http://github.com/octo/app",
		"https://user@github.com/octo/app",
		"https://github.com:443/octo/app",
		"ssh://git@github.com:22/octo/app.git",
		"github.com:octo/app",
		" https://github.com/octo/app.git/ ",
	} {
		if got := CanonicalRepo(u); got != want {
			t.Errorf("CanonicalRepo(%q) = %q, want %q", u, got, want)
		}
	}
	// A different repo canonicalizes differently.
	if CanonicalRepo("https://github.com/octo/other") == want {
		t.Error("distinct repos must not collide")
	}
}

// The key's host is the one Git connects to: the path never names it, another
// port is another host, and a value that is no Git URL equals only itself.
func TestCanonicalRepoKeepsTheURLsOwnHost(t *testing.T) {
	for u, want := range map[string]string{
		"https://git.example/@github.com/octo/app":      "git.example/@github.com/octo/app",
		"https://git.example/x@github.com:octo/app.git": "git.example/x@github.com:octo/app",
		"https://127.0.0.1/@github.com/a/b":             "127.0.0.1/@github.com/a/b",
		"https://github.com@git.example/octo/app":       "git.example/octo/app",
		"git@git.example:@github.com/octo/app":          "git.example/@github.com/octo/app",
		"git.example:x@github.com:octo/app":             "git.example/x@github.com:octo/app",
		"https://github.com:8443/octo/app":              "github.com:8443/octo/app",
		"https://gitea.example:3000/Octo/App.git":       "gitea.example:3000/octo/app",
		"ssh://git@github.com:443/octo/app":             "github.com:443/octo/app",
		"http://[::1]:80/octo/app":                      "[::1]/octo/app",
		"https://github.com/a/b/octo/app":               "github.com/a/b/octo/app",
		"https://github.com/octo%2Fapp":                 "github.com/octo%2fapp",
		"https://github.com/octo/app?x=1":               "github.com/octo/app?x=1",
		// No URL of a Git scheme with a host.
		"ftp://github.com/octo/app":                "ftp://github.com/octo/app",
		"https:///github.com/octo/app":             "https:///github.com/octo/app",
		"https://github.com:port/octo/app":         "https://github.com:port/octo/app",
		`https://github.com\@git.example/octo/app`: `https://github.com\@git.example/octo/app`,
		"": "",
	} {
		if got := CanonicalRepo(u); got != want {
			t.Errorf("CanonicalRepo(%q) = %q, want %q", u, got, want)
		}
	}
}

func TestValidGitRefName(t *testing.T) {
	// Git accepts non-ASCII names, NBSP and NEL included, and so does the
	// public-Git ref check; the agent branch gate refuses those on top.
	for _, ref := range []string{"main", "feature/fix-login", "release-1.2", "bex-agent/ags-1/fix", "refs/heads/x", "users/a_b", "a\u00a0b", "a\u0085b"} {
		if !ValidGitRefName(ref) {
			t.Errorf("ValidGitRefName(%q) = false, want true", ref)
		}
	}
	for _, ref := range []string{"", "/x", "x/", "a//b", ".x", "a/.b", "a.", "a.lock", "a/b.lock/c", "a..b", "a@{1}",
		"a b", "a\tb", "a~1", "a^", "a:b", "a?", "a*", "a[", `a\b`, "a\x7fb"} {
		if ValidGitRefName(ref) {
			t.Errorf("ValidGitRefName(%q) = true, want false", ref)
		}
	}
}
