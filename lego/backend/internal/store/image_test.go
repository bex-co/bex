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

func TestImageRepositoryNormalizesDockerHubAndDropsVersion(t *testing.T) {
	for in, want := range map[string]string{
		"nginx":                         "docker.io/library/nginx",
		"nginx:1.27":                    "docker.io/library/nginx",
		"docker.io/library/nginx:1.27":  "docker.io/library/nginx",
		"index.docker.io/library/nginx": "docker.io/library/nginx",
		"traefik/whoami@sha256:" + strings.Repeat("a", 64): "docker.io/traefik/whoami",
		"ghcr.io/acme/web:v1":                              "ghcr.io/acme/web",
		"GHCR.io/acme/web:v1":                              "ghcr.io/acme/web",
		"zot.bex-registry.svc:5000/t/app:3":                "zot.bex-registry.svc:5000/t/app",
	} {
		if got, err := ImageRepository(in); err != nil || got != want {
			t.Errorf("ImageRepository(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := ImageRepository("Bad Ref"); err == nil {
		t.Error("malformed reference accepted")
	}
}

func TestRenderImagePathQualifiesLikeRender(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	for in, want := range map[string]string{
		// Render's own recordings: a create naming `nginx` reads back
		// `docker.io/library/nginx:latest`, and a qualified tag is kept.
		"nginx":                               "docker.io/library/nginx:latest",
		"docker.io/library/nginx:stable-perl": "docker.io/library/nginx:stable-perl",
		"nginx:1.27":                          "docker.io/library/nginx:1.27",
		"traefik/whoami":                      "docker.io/traefik/whoami:latest",
		"index.docker.io/library/redis":       "docker.io/library/redis:latest",
		"ghcr.io/o/i":                         "ghcr.io/o/i:latest",
		"ghcr.io/o/i@" + digest:               "ghcr.io/o/i@" + digest,
		"ghcr.io/o/i:v1@" + digest:            "ghcr.io/o/i:v1@" + digest,
		"nginx@" + digest:                     "docker.io/library/nginx@" + digest,
		"myreg.example.com:5000/team/app":     "myreg.example.com:5000/team/app:latest",
		// Nothing to qualify: an image-less service, and a value the grammar
		// refuses, read back as stored.
		"":        "",
		"Bad Ref": "Bad Ref",
	} {
		if got := RenderImagePath(in); got != want {
			t.Errorf("RenderImagePath(%q) = %q; want %q", in, got, want)
		}
	}
}

// The operator keeps a copy (sameExternalImage) with the same table.
func TestSameImageRefIgnoresSpelling(t *testing.T) {
	digest, other := "@sha256:"+strings.Repeat("a", 64), "@sha256:"+strings.Repeat("b", 64)
	for _, tc := range []struct {
		a, b string
		want bool
	}{
		{"traefik/whoami:v1.10.3", "docker.io/traefik/whoami:v1.10.3", true},
		{"nginx", "nginx:latest", true},
		{"nginx", "docker.io/library/nginx:latest", true},
		{"index.docker.io/library/nginx:1", "nginx:1", true},
		{"nginx" + digest, "docker.io/library/nginx" + digest, true},
		{"nginx:1" + digest, "docker.io/library/nginx:1" + digest, true},
		{"ghcr.io/acme/web", "ghcr.io/acme/web:latest", true},
		{"reg.example.com:5000/app", "reg.example.com:5000/app:latest", true},
		// A registry host spelled in another case is the same host (DNS is
		// case-insensitive and create admits the spelling as written), and
		// Docker Hub's aliases name one registry however they are cased.
		{"GHCR.IO/acme/web:1", "ghcr.io/acme/web:1", true},
		{"DOCKER.IO/library/nginx:1", "docker.io/library/nginx:1", true},
		{"DOCKER.IO/nginx", "nginx", true},
		{"Index.Docker.IO/nginx:1", "nginx:1", true},
		{"registry-1.docker.io/library/nginx:1", "nginx:1", true},
		{"", "", true},
		{"", "nginx", false},
		{"traefik/whoami:v1.10.3", "traefik/whoami:v1.10.4", false},
		{"ghcr.io/traefik/whoami:v1", "docker.io/traefik/whoami:v1", false},
		{"nginx" + digest, "nginx" + other, false},
		{"nginx" + digest, "nginx:latest", false},
		{"nginx:1" + digest, "nginx" + digest, false},
	} {
		if got := SameImageRef(tc.a, tc.b); got != tc.want {
			t.Errorf("SameImageRef(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
		if got := SameImageRef(tc.b, tc.a); got != tc.want {
			t.Errorf("SameImageRef(%q, %q) = %v, want %v", tc.b, tc.a, got, tc.want)
		}
	}
}

func TestPublicImageRefStripsOnlyClusterInternalHosts(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	for in, want := range map[string]string{
		// Cluster-internal build registry: host dropped, tag+digest kept.
		"zot.bex-registry.svc:5000/ws/ws-svc:gen-2@" + digest:  "ws/ws-svc:gen-2@" + digest,
		"zot.bex-registry.svc.cluster.local:5000/ws/app:gen-1": "ws/app:gen-1",
		"registry.bex-system.svc/ws/app:gen-3":                 "ws/app:gen-3",
		"mirror.corp.cluster.local/app:1":                      "app:1",
		"ZOT.BEX-REGISTRY.SVC:5000/ws/app:gen-1":               "ws/app:gen-1",
		"zot.bex-registry.svc.:5000/ws/app:gen-1":              "ws/app:gen-1",
		// User-supplied images pass through byte-identical.
		"docker.io/traefik/whoami:v1.10":    "docker.io/traefik/whoami:v1.10",
		"ghcr.io/acme/web:v1@" + digest:     "ghcr.io/acme/web:v1@" + digest,
		"myreg.example.com:5000/team/app:2": "myreg.example.com:5000/team/app:2",
		"traefik/whoami:v1.10":              "traefik/whoami:v1.10",
		"nginx":                             "nginx",
		"":                                  "",
		// A look-alike public host merely containing the suffix text in a
		// non-final label is not internal.
		"svc.example.com/app:1":           "svc.example.com/app:1",
		"cluster.local.example.com/app:1": "cluster.local.example.com/app:1",
	} {
		if got := PublicImageRef(in); got != want {
			t.Errorf("PublicImageRef(%q) = %q; want %q", in, got, want)
		}
	}
}

// A registry host that is a private or reserved IP in a non-canonical
// spelling — shortened, octal, hex, or one integer, as inet_aton and the
// WHATWG URL parser read them — is refused like its canonical spelling:
// the kubelet's resolver may read 127.1 or 0177.0.0.1 as loopback, and
// ValidateImage resolves nothing itself. netutil.UnsafeOriginHost refuses
// the same spellings for webhook origins.
func TestValidateImageRefusesLegacyPrivateRegistryHosts(t *testing.T) {
	for _, ref := range []string{
		"127.1/app:tag",
		"127.1:5000/app:tag",
		"0177.0.0.1/app:tag",
		"0x7f.0.0.1/app:tag",
		"127.0x1/app:tag",
		"0177.0.0.0x1:5000/app:tag",
		"192.168.1/app:tag",
		"0300.0250.0.1/app:tag",
		"2852039166:5000/app:tag", // 169.254.169.254 as one integer
		"2130706433:5000/app:tag", // 127.0.0.1 as one integer
		"0:5000/app:tag",          // 0.0.0.0 as one integer
		"0177.1/app@sha256:" + strings.Repeat("a", 64),
	} {
		err := ValidateImage(ref)
		if err == nil || !strings.Contains(err.Error(), "private or reserved") {
			t.Errorf("ValidateImage(%q) = %v; want private or reserved refusal", ref, err)
		}
		if err != nil && strings.Contains(err.Error(), ref) {
			t.Errorf("ValidateImage(%q) refusal echoes the reference: %v", ref, err)
		}
	}
	// Canonical public IP hosts and ordinary registries stay accepted.
	for _, ref := range []string{
		"8.8.8.8/app:tag",
		"8.8.8.8:5000/app:tag",
		"ghcr.io/acme/web:v1",
		"2130706433/app:tag", // no port: a Docker Hub namespace, not a host
	} {
		if err := ValidateImage(ref); err != nil {
			t.Errorf("ValidateImage(%q) = %v; want accepted", ref, err)
		}
	}
}
