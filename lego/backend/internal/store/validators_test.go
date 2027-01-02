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

// validators_test.go pins the build-from-git input validators added in w6/m6
// (t003 injection audit): repo URL scheme, git ref format, and root-directory
// path traversal. Each case is an adversarial input an untrusted caller might
// send; the validators are the API boundary that keeps it out of the BuildKit
// context string. A regression here is a security regression, not just a bug.

func TestValidRepo(t *testing.T) {
	cases := []struct {
		name string
		repo string
		want bool
	}{
		{"https", "https://github.com/bex-co/bex.git", true},
		{"http-rejected", "http://gitea.internal:3000/x/y", false},
		{"ssh", "ssh://git@github.com/bex-co/bex.git", true},
		{"scp-form", "git@github.com:bex-co/bex.git", true},
		{"empty-rejected", "", false},
		{"file-scheme-rejected", "file:///etc/passwd", false},
		{"local-path-rejected", "/etc/passwd", false},
		{"bare-host-rejected", "github.com/x/y", false},
		{"git-scheme-rejected", "git://github.com/x/y", false},
		{"newline-injected", "https://github.com/x/y\n--upload-pack=malicious", false},
		{"crlf-injected", "https://github.com/x/y\r\nX", false},
		{"space-injected", "https://github.com/x/y evil", false},
		{"control-char", "https://github.com/x/\x00y", false},
		// Repo, ref, and rootDir are separately validated intent. A URL-fragment
		// ref/subdir would create a second, ambiguous source for the latter two.
		{"fragment-bypass-rejected", "https://github.com/x/y.git#--evil-ref:../../escape", false},
		// Embedded credentials (round-6 #13): the stored URL is echoed to every
		// workspace viewer, so userinfo would leak a member's token. Only the
		// password-less ssh:// username (git@, matched above) is legitimate.
		{"https-user-pass-rejected", "https://user:ghp_token@github.com/x/y.git", false},
		{"https-token-as-user-rejected", "https://ghp_token@github.com/x/y.git", false},
		{"http-userinfo-rejected", "http://user:pw@gitea.internal:3000/x/y", false},
		{"ssh-password-rejected", "ssh://git:secret@github.com/x/y.git", false},
		// Colon-less git@ values are LOCAL paths to git (2026-08 F5): the local
		// transport is where a fetch-injected --upload-pack option would execute
		// in the credential-holding clone container. The colon is what makes an
		// SCP form a remote.
		{"colonless-git-host-rejected", "git@x", false},
		{"colonless-git-host-path-rejected", "git@x/y", false},
		// An SSH spelling is fetched over HTTPS, which the operator can do only
		// for GitHub (w8/130): another host's, or a form the rewrite does not
		// cover, would be accepted and then fail every build.
		{"https-any-host", "https://gitlab.com/x/y.git", true},
		{"ssh-without-user", "ssh://github.com/bex-co/bex.git", true},
		{"scp-form-other-host-rejected", "git@gitlab.com:x/y.git", false},
		{"ssh-other-host-rejected", "ssh://git@gitlab.com/x/y.git", false},
		{"ssh-port-rejected", "ssh://git@github.com:22/x/y.git", false},
		// The host of an accepted SSH spelling is github.com and nothing else:
		// a second "@" or a backslash cannot move it.
		{"scp-form-second-at-rejected", "git@github.com@evil.example:x/y.git", false},
		{"scp-form-backslash-rejected", `git@github.com\evil.example:x/y.git`, false},
		{"ssh-second-at-rejected", "ssh://git@github.com@evil.example/x/y.git", false},
		{"https-backslash-userinfo-rejected", `https://github.com\@evil.example/x/y.git`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidRepo(tc.repo); got != tc.want {
				t.Errorf("ValidRepo(%q) = %v, want %v", tc.repo, got, tc.want)
			}
		})
	}
}

func TestValidateImage(t *testing.T) {
	sha256 := "sha256:" + strings.Repeat("a", 64)
	sha512 := "sha512:" + strings.Repeat("b", 128)
	maxLength := "ghcr.io/" + strings.Repeat("r", 239) + ":" + strings.Repeat("T", 128) + "@" + sha512
	cases := []struct {
		name    string
		image   string
		wantErr string
	}{
		{"registry-tag", "registry.example.com:5000/myapp:rev-abc", ""},
		{"public-tag", "docker.io/library/nginx:1.25", ""},
		{"sha256", "ghcr.io/org/repo@" + sha256, ""},
		{"sha512", "ghcr.io/org/repo@" + sha512, ""},
		{"tag-and-digest", "ghcr.io/org/repo:Release_1.2@" + sha256, ""},
		{"short", "nginx", ""},
		{"short-tag", "nginx:1.25", ""},
		{"short-digest", "nginx@" + sha256, ""},
		{"docker-hub-namespace", "library/nginx:1.25", ""},
		{"repository-separators", "ghcr.io/org/my--app__v2.test:latest", ""},
		{"uppercase-host-and-tag", "GHCR.IO/org/repo:Release_1.2", ""},
		{"exact-size-limit", maxLength, ""},
		{"over-size-limit", maxLength + "b", "at most 512 bytes"},
		{"empty-rejected", "", "required"},
		{"scheme-rejected", "https://ghcr.io/org/repo:tag", "malformed"},
		{"empty-path-component", "ghcr.io/org//repo:tag", "malformed"},
		{"empty-tag", "nginx:", "malformed"},
		{"trailing-slash", "ghcr.io/org/repo/", "malformed"},
		{"invalid-tag-start", "nginx:-tag", "malformed"},
		{"repeated-colon", "nginx::latest", "malformed"},
		{"uppercase-repository", "ghcr.io/Org/repo:tag", "must be lowercase"},
		{"uppercase-short", "Nginx:tag", "must be lowercase"},
		{"bad-repository-separator", "ghcr.io/org/my..app:tag", "malformed"},
		{"repository-too-long", "ghcr.io/" + strings.Repeat("r", 256), "255"},
		{"tag-too-long", "nginx:" + strings.Repeat("t", 129), "malformed"},
		{"digest-too-short", "ghcr.io/org/repo@sha256:deadbeefcafebabe", "digest length"},
		{"digest-wrong-length", "nginx@sha256:" + strings.Repeat("a", 63), "digest length"},
		{"sha512-wrong-length", "nginx@sha512:" + strings.Repeat("b", 127), "digest length"},
		{"digest-not-hex", "nginx@sha256:" + strings.Repeat("g", 64), "digest format"},
		{"digest-uppercase-hex", "nginx@sha256:" + strings.Repeat("A", 64), "digest format"},
		{"digest-missing", "nginx@", "image digest is invalid"},
		{"digest-unsupported", "nginx@md5:" + strings.Repeat("a", 32), "unsupported digest algorithm"},
		// w1/m53: the SSRF-adjacent shapes — whitespace/control/shell-meta chars —
		// must be refused so the operator never gets a weaponizable image string.
		{"space-rejected", "nginx latest", "malformed"},
		{"newline-rejected", "nginx\nevil", "malformed"},
		{"control-char-rejected", "nginx\x00", "malformed"},
		{"backtick-rejected", "nginx`whoami`", "malformed"},
		{"substitution-rejected", "nginx$(whoami)", "malformed"},
		{"leading-slash-rejected", "/etc/passwd", "malformed"},
		{"leading-dash-rejected", "-flag", "malformed"},
		{"too-long-rejected", strings.Repeat("a", 513), "at most 512 bytes"},
		// codex round-7 F6: the kubelet pulls tenant images from node network
		// context, outside every pod egress policy — a private/loopback/link-local/
		// CGNAT/metadata IP-literal host or localhost turns spec.Image into a
		// node-origin probe with tenant-visible pull errors. No public registry
		// is affected.
		{"loopback-host-rejected", "127.0.0.1/myapp:latest", "private or reserved"},
		{"loopback-host-port-rejected", "127.0.0.1:5000/myapp", "private or reserved"},
		{"localhost-rejected", "localhost/myapp", "private or reserved"},
		{"localhost-port-rejected", "localhost:5000/myapp", "private or reserved"},
		{"uppercase-localhost-rejected", "LOCALHOST/myapp", "private or reserved"},
		{"private-host-rejected", "10.0.0.5:5000/myapp", "private or reserved"},
		{"private-host-noport-rejected", "192.168.1.4/myapp", "private or reserved"},
		{"metadata-host-rejected", "169.254.169.254/latest/meta-data", "private or reserved"},
		{"cgnat-host-rejected", "100.64.0.9:5000/myapp", "private or reserved"},
		{"linklocal-v6-rejected", "[fe80::1]:5000/myapp", "private or reserved"},
		{"loopback-v6-rejected", "[::1]/myapp", "private or reserved"},
		// Like Render, any public registry is accepted (w5/171); names of the
		// platform's own networks are not.
		{"public-ip-literal-allowed", "1.2.3.4:5000/myapp", ""},
		{"any-public-registry-allowed", "cgr.dev/chainguard/minio:latest", ""},
		{"index-docker-io-allowed", "index.docker.io/library/nginx:latest", ""},
		{"metadata-dns-rejected", "metadata.google.internal/myapp", "not a public registry"},
		{"cluster-service-rejected", "registry.default.svc:5000/myapp", "not a public registry"},
		{"cluster-local-rejected", "registry.default.svc.cluster.local/myapp", "not a public registry"},
		{"mdns-rejected", "nas.local:5000/myapp", "not a public registry"},
		{"single-label-rejected", "registry:5000/myapp", "not a public registry"},
		{"artifact-registry-allowed", "us-central1-docker.pkg.dev/org/repo/image:tag", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateImage(tc.image)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateImage(%q): %v", tc.image, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ValidateImage(%q) = %v, want %q", tc.image, err, tc.wantErr)
			}
		})
	}
}

func TestValidGitRef(t *testing.T) {
	cases := []struct {
		name string
		ref  string
		want bool
	}{
		{"branch", "main", true},
		{"feature-slash", "feature/add-thing", true},
		{"refsprefix", "refs/heads/main", true},
		{"tag", "v1.2.3", true},
		{"sha", "abcdef1234567890abcdef1234567890abcdef12", true},
		{"empty-rejected", "", false},
		// argument-injection class: a leading dash could be read as a git flag.
		{"leading-dash-rejected", "--upload-pack=malicious", false},
		{"shell-semicolon-rejected", "main; rm -rf /", false},
		{"pipe-rejected", "main | cat", false},
		{"backtick-rejected", "main`whoami`", false},
		{"substitution-rejected", "main$(whoami)", false},
		{"newline-rejected", "main\nrefs/heads/evil", false},
		{"space-rejected", "main evil", false},
		{"leading-dot-rejected", ".git/refs", false},
		{"leading-slash-rejected", "/refs/heads/main", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidGitRef(tc.ref); got != tc.want {
				t.Errorf("ValidGitRef(%q) = %v, want %v", tc.ref, got, tc.want)
			}
		})
	}
}

func TestRootDirProblemAcceptsOnlyARelativePathInside(t *testing.T) {
	cases := []struct {
		name    string
		rootDir string
		want    bool
	}{
		{"empty-repo-root", "", true},
		{"simple", "apps/web", true},
		{"nested", "apps/web/dist", true},
		{"dot-segment", "./apps", true},
		{"parent-traversal-rejected", "../escape", false},
		{"mid-traversal-rejected", "apps/../escape", false},
		{"absolute-rejected", "/etc/passwd", false},
		{"double-separator-rejected", "apps//web", false},
		{"newline-rejected", "apps\n/web", false},
		{"control-char-rejected", "apps/\x00web", false},
		{"backslash-rejected", "apps\\web", false},
		{"too-long-rejected", "a/" + strings.Repeat("x", 600), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if problem := RootDirProblem(tc.rootDir); (problem == "") != tc.want {
				t.Errorf("RootDirProblem(%q) = %q, want valid %v", tc.rootDir, problem, tc.want)
			}
		})
	}
}

func TestValidGlob(t *testing.T) {
	cases := []struct {
		name string
		glob string
		want bool
	}{
		{"empty-rejected", "", false},
		{"simple-star", "src/*", true},
		{"globstar", "src/**", true},
		{"double-globstar-suffix", "**/*.md", true},
		{"single-char", "src/main.?s", true},
		{"char-class", "src/[abc].go", true},
		{"negated-class", "src/[^abc].go", true},
		{"range-class", "src/[a-z].go", true},
		{"unclosed-class-rejected", "src/[", false},
		{"parent-traversal-rejected", "../escape/**", false},
		{"mid-traversal-rejected", "src/../escape", false},
		{"absolute-rejected", "/etc/passwd", false},
		{"backslash-rejected", "src\\**", false},
		{"newline-rejected", "src\n/**", false},
		{"control-char-rejected", "src/\x00", false},
		{"too-long-rejected", "a/" + strings.Repeat("x", 600), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ValidGlob(tc.glob); got != tc.want {
				t.Errorf("ValidGlob(%q) = %v, want %v", tc.glob, got, tc.want)
			}
		})
	}
}

// TestRedactRepoURL pins round-6 #13's read side: legacy rows that embedded
// credentials in the repo URL are redacted before any viewer sees them, while
// clean URLs (and the legitimate ssh:// username) pass through unchanged.
func TestRedactRepoURL(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://github.com/x/y.git", "https://github.com/x/y.git"},
		{"ssh://git@github.com/x/y.git", "ssh://git@github.com/x/y.git"},
		{"git@github.com:x/y.git", "git@github.com:x/y.git"},
		{"https://user:ghp_token@github.com/x/y.git", "https://github.com/x/y.git"},
		{" https://user:ghp_token@github.com/x/y.git ", "https://github.com/x/y.git"},
		{"https://ghp_token@github.com/x/y.git", "https://github.com/x/y.git"},
		{"ssh://git:secret@github.com/x/y.git", "ssh://github.com/x/y.git"},
	}
	for _, tc := range cases {
		if got := RedactRepoURL(tc.in); got != tc.want {
			t.Errorf("RedactRepoURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// A cluster whose nodes predate the containerd link-local deny keeps the fixed
// allowlist (BEX_PUBLIC_IMAGE_REGISTRIES=false, w5/171).
func TestValidateImageKeepsTheAllowlistWhenPublicRegistriesAreOff(t *testing.T) {
	PublicImageRegistries = false
	t.Cleanup(func() { PublicImageRegistries = true })
	if err := ValidateImage("cgr.dev/chainguard/minio:latest"); err == nil || !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("allowlist mode accepted cgr.dev: %v", err)
	}
	if err := ValidateImage("ghcr.io/acme/web:1"); err != nil {
		t.Fatalf("allowlist mode refused ghcr.io: %v", err)
	}
	if err := ValidateImage("10.0.0.5:5000/x"); err == nil || !strings.Contains(err.Error(), "private or reserved") {
		t.Fatalf("a private address must be refused in either mode: %v", err)
	}
}

// The platform's own registry holds the images bex built; a service's image
// names a registry of the customer's choosing, under either policy.
func TestValidateImageRefusesThePlatformRegistry(t *testing.T) {
	t.Cleanup(func() { PublicImageRegistries = true })
	for _, policy := range []struct {
		name   string
		public bool
		reason string
	}{
		{"any public registry", true, "image registry host is not a public registry"},
		{"allowlist", false, "image registry host is not trusted"},
	} {
		PublicImageRegistries = policy.public
		for _, image := range []string{
			"zot.bex-registry.svc:5000/myapp:rev-abc",
			"zot.bex-registry.svc:5000/myapp@sha256:" + strings.Repeat("a", 64),
			"zot.bex-registry.svc/myapp",
			"ZOT.BEX-REGISTRY.SVC:5000/myapp",
			"zot.bex-registry.svc.cluster.local/myapp",
			"zot.bex-registry.svc.cluster.local:5000/myapp",
			"zot.bex-registry:5000/myapp",
			"zot.bex-registry/myapp",
		} {
			if err := ValidateImage(image); err == nil || err.Error() != policy.reason {
				t.Errorf("%s: ValidateImage(%q) = %v, want %q", policy.name, image, err, policy.reason)
			}
		}
	}
}
