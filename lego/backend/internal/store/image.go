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
	_ "crypto/sha256" // Register OCI digest algorithms independently of other imports.
	_ "crypto/sha512"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"

	"github.com/distribution/reference"
	digest "github.com/opencontainers/go-digest"

	"github.com/bex-co/bex/lego/types/netutil"
)

// ValidateImage checks an OCI image reference's grammar and registry policy.
// Short Docker Hub names and tag+digest references are accepted without rewriting
// the stored value. Like Render, any public registry is accepted (w5/171). The
// kubelet pulls from the node network, outside pod egress policy, so a host that
// names the platform's own network is refused: a private/reserved IP, localhost,
// a single-label name, or a cluster/local-network suffix. DNS is not resolved
// here (the kubelet's later lookup could rebind); the node bootstrap instead
// denies containerd's own cgroup any link-local destination, which covers the
// instance-metadata service (infra/clusterapi bootstrap, ADR022).
//
// A refusal states the rule the reference breaks and never repeats it, its
// registry host or a parser's text quoting it: it may be a secret pasted into
// the wrong field (ADR006, w22/m1215).
func ValidateImage(v string) error {
	if v == "" {
		return fmt.Errorf("image reference is required")
	}
	if len(v) > 512 {
		return fmt.Errorf("image reference must be at most 512 bytes")
	}
	// The reference grammar can reject a short digest before the digest parser
	// sees it. Validate the suffix first so callers get the actual digest reason.
	if _, checksum, ok := strings.Cut(v, "@"); ok {
		if _, err := digest.Parse(checksum); err != nil {
			return errors.New(imageDigestRule(err))
		}
	}
	named, err := reference.ParseNormalizedNamed(v)
	if err != nil {
		return errors.New(imageReferenceRule(err))
	}
	registry := reference.Domain(named)
	// Preserve the explicit host before Docker Hub alias normalization; parsing
	// index.docker.io as docker.io must not expand the platform's trusted set.
	if segment, _, ok := registrySegment(v); ok {
		registry = segment
	}
	host := (&url.URL{Host: registry}).Hostname()
	if strings.EqualFold(host, "localhost") {
		return errors.New("image registry host is private or reserved")
	}
	// A legacy spelling of a private IP (127.1, 0177.0.0.1, one integer)
	// is refused with the canonical spelling: ParseIP cannot read it, but
	// the kubelet's resolver may.
	if ip := net.ParseIP(host); ip != nil {
		if netutil.UnsafeOriginIP(ip) {
			return errors.New("image registry host is private or reserved")
		}
	} else if netutil.IsLegacyIPv4Literal(host) {
		return errors.New("image registry host is private or reserved")
	}
	switch {
	case PublicImageRegistries && !publicImageRegistry(host):
		return errors.New("image registry host is not a public registry")
	case !PublicImageRegistries && !trustedImageRegistry(host):
		return errors.New("image registry host is not trusted")
	}
	return nil
}

// imageDigestRule is the rule a reference's @DIGEST breaks, by the digest
// parser's sentinel rather than its text.
func imageDigestRule(err error) string {
	switch {
	case errors.Is(err, digest.ErrDigestUnsupported):
		return "image digest is invalid: unsupported digest algorithm; use sha256 or sha512"
	case errors.Is(err, digest.ErrDigestInvalidLength):
		return "image digest is invalid: wrong digest length for its algorithm"
	default:
		return "image digest is invalid: wrong digest format; use ALGORITHM:HEX in lower-case hex, such as sha256: and 64 hex digits"
	}
}

// imageReferenceRule is the rule a reference the grammar refuses breaks. The
// parser's own errors quote the reference, so only their class is read.
func imageReferenceRule(err error) string {
	const malformed = "image reference is malformed"
	switch text := err.Error(); {
	case errors.Is(err, reference.ErrNameTooLong):
		return fmt.Sprintf("%s: the repository name must be at most %d characters", malformed, reference.RepositoryNameTotalLengthMax)
	case errors.Is(err, reference.ErrNameContainsUppercase), strings.Contains(text, "must be lowercase"):
		return malformed + ": the repository name must be lowercase"
	case strings.Contains(text, "64-byte hexadecimal"):
		return malformed + ": the repository name must not be a 64-character hexadecimal string"
	case errors.Is(err, reference.ErrTagInvalidFormat):
		return malformed + ": a tag is up to 128 letters, digits, _, . and -, and starts with a letter, digit or _"
	default:
		return malformed + "; name one as [REGISTRY/]REPOSITORY[:TAG|@DIGEST], such as docker.io/library/nginx:1.27"
	}
}

// ImageRepository returns the registry host + repository of an image reference
// with Docker Hub's short forms normalized (`nginx` and
// `docker.io/library/nginx` are one repository) and the tag/digest dropped.
// Render's imageUrl contract compares exactly this: a per-deploy image must
// keep the service's configured host, repository and image name.
func ImageRepository(v string) (string, error) {
	named, err := reference.ParseNormalizedNamed(v)
	if err != nil {
		return "", errors.New(imageReferenceRule(err))
	}
	return strings.ToLower(reference.Domain(named)) + "/" + reference.Path(named), nil
}

// RenderImagePath returns the fully qualified form Render reads a service's
// imagePath back in (w9/110): Docker Hub's short forms expand
// (`nginx` → `docker.io/library/nginx`) and a reference with neither tag nor
// digest gains the default `latest` tag, so `nginx` reads back as
// `docker.io/library/nginx:latest`. An explicit tag or digest is kept. Render's
// Terraform provider takes image_url and tag out of this form, and only when
// it holds a `:` or `@`. The stored value, and so the image a service runs, is
// never rewritten: this runs at the read projection. A value the reference
// grammar refuses is returned as is.
func RenderImagePath(v string) string {
	named, err := reference.ParseNormalizedNamed(v)
	if err != nil {
		return v
	}
	return reference.TagNameOnly(named).String()
}

// SameImageRef reports whether a and b name one image in the form a service
// reads its imagePath back in (RenderImagePath): `nginx`, `nginx:latest` and
// `docker.io/library/nginx:latest` are one reference. Comparing a stored image
// with one a caller sends needs this, since a caller that writes back what it
// read sends the qualified form while the stored value keeps its spelling
// (w34-routine/382). Two tags of one digest stay two references.
//
// The host folds case and Docker Hub's aliases (docker.io,
// index.docker.io, registry-1.docker.io) name one registry however spelled:
// create admits a host in any case as written, and the operator's copy
// (sameExternalImage) judges the same spellings the same way.
func SameImageRef(a, b string) bool {
	return canonicalImageRef(a) == canonicalImageRef(b)
}

// canonicalImageRef is RenderImagePath with the registry host lowercased and
// Docker Hub's aliases folded to docker.io (a path with no repository
// segment left gaining library/). A value the reference grammar refuses
// canonicalizes to itself, so two spellings of it match only when identical.
func canonicalImageRef(v string) string {
	named, err := reference.ParseNormalizedNamed(v)
	if err != nil {
		return v
	}
	qualified := reference.TagNameOnly(named).String()
	// The version suffix (tag and/or digest) starts at the first ":" or "@"
	// past the last "/".
	repo, suffix := qualified, ""
	if last := strings.LastIndex(qualified, "/"); last >= 0 {
		if at := strings.IndexAny(qualified[last+1:], ":@"); at >= 0 {
			repo, suffix = qualified[:last+1+at], qualified[last+1+at:]
		}
	}
	host, path, found := strings.Cut(repo, "/")
	if !found {
		return qualified
	}
	host = strings.ToLower(host)
	switch host {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		host = "docker.io"
		if !strings.Contains(path, "/") {
			path = "library/" + path
		}
	}
	return host + "/" + path + suffix
}

// PublicImageRef returns the tenant-facing form of a stored deploy image
// reference (w4/m236). A reference whose registry host is cluster-internal
// (the platform's own zot build registry, any *.svc or *.cluster.local host)
// loses that host, keeping the repository path with its tag/digest, so no
// tenant surface prints cluster-internal DNS. Every other reference — a
// user-supplied image above all — passes through byte-identical. The stored
// value is never changed; this runs at the read-projection boundary only, so
// rollback still runs the exact stored image.
func PublicImageRef(v string) string {
	if rest, ok := platformImageRest(v); ok {
		return rest
	}
	return v
}

// PlatformImage reports whether v names an image in a cluster-internal
// registry (the platform's own zot build registry, any *.svc or
// *.cluster.local host): a build bex made and retains, never a tenant's
// registry image.
func PlatformImage(v string) bool {
	_, ok := platformImageRest(v)
	return ok
}

// PulledDigest is the manifest digest d pulled: its image.sha, else the digest
// its resolved reference pins, "" when it recorded neither.
func (d Deploy) PulledDigest() string {
	_, resolved, _ := strings.Cut(d.ResolvedImage, "@")
	for _, candidate := range []string{d.ImageSHA, resolved} {
		if digest.Digest(candidate).Validate() == nil {
			return candidate
		}
	}
	return ""
}

// PinDigest is image's repository at the manifest digest pulled, its tag
// dropped: the exact image a deploy that pulled it through image ran (w41/006,
// w41/014). image as is when it already names a digest or pulled is "".
func PinDigest(image, pulled string) string {
	if pulled == "" || strings.Contains(image, "@") {
		return image
	}
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		image = image[:i]
	}
	return image + "@" + pulled
}

// DeployGitBacked reports whether a deploy row represents a Git-backed build
// or deploy from the row's own recorded provenance rather than the resource's
// mutable current Spec (w36/m834 t004).
//
//   - Recorded repo, commit, or runtime is always Git-backed.
//   - On a service that deploys builds (appBuilds: from its repository or a
//     build source, core.DeploysBuilds), a cluster-internal built image
//     (PlatformImage) is a Git rollback/config-change artifact and omits
//     image, whatever the row lacks (w34-routine/639), whereas an external
//     image (with empty repo, commit, and runtime) is a historical image
//     deploy and keeps its image even after the service or build source
//     switches to Git.
//   - When no image is recorded on the row, fall back to appBuilds.
func DeployGitBacked(repo, commit, runtime, image string, appBuilds bool) bool {
	if repo != "" || commit != "" || runtime != "" {
		return true
	}
	if image != "" {
		return appBuilds && PlatformImage(image)
	}
	return appBuilds
}

func platformImageRest(v string) (string, bool) {
	segment, rest, ok := registrySegment(v)
	if !ok {
		return "", false
	}
	hostname := normalizeRegistryHost((&url.URL{Host: segment}).Hostname())
	return rest, strings.HasSuffix(hostname, ".svc") || strings.HasSuffix(hostname, ".cluster.local")
}

// registrySegment returns the explicit registry host segment (host[:port]) of
// an image reference and the remainder after it. A first path segment counts
// as a registry only when it contains a dot or a port colon — the reference
// grammar's own rule, which keeps Docker Hub short forms (`traefik/whoami`)
// from being mistaken for a host.
func registrySegment(v string) (segment, rest string, ok bool) {
	segment, rest, hasSlash := strings.Cut(v, "/")
	if !hasSlash || !strings.ContainsAny(segment, ".:") {
		return "", "", false
	}
	return segment, rest, true
}

func normalizeRegistryHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

// PublicImageRegistries selects the registry policy: any public registry, as on
// Render (the default), or the fixed allowlist a cluster keeps until every node
// carries the containerd link-local deny (BEX_PUBLIC_IMAGE_REGISTRIES=false).
// Set once at startup.
var PublicImageRegistries = true

// trustedImageRegistry is the fixed allowlist PublicImageRegistries=false keeps.
func trustedImageRegistry(host string) bool {
	host = normalizeRegistryHost(host)
	switch host {
	case "docker.io", "registry-1.docker.io", "ghcr.io", "quay.io", "gcr.io",
		"registry.k8s.io", "public.ecr.aws", "mcr.microsoft.com",
		"zot.bex-registry.svc", "zot.bex-registry.svc.cluster.local":
		return true
	}
	return strings.HasSuffix(host, ".pkg.dev")
}

// internalRegistrySuffixes name cluster and local networks, never a public
// registry.
var internalRegistrySuffixes = []string{".svc", ".cluster.local", ".local", ".localhost", ".internal", ".home.arpa", ".lan"}

// publicImageRegistry reports whether host names a public registry: any
// dotted DNS name or public IP outside the platform's own networks, plus the
// platform's own Zot, which the node bootstrap maps to a loopback NodePort.
func publicImageRegistry(host string) bool {
	host = normalizeRegistryHost(host)
	switch host {
	case "zot.bex-registry.svc", "zot.bex-registry.svc.cluster.local":
		return true
	}
	if net.ParseIP(host) != nil {
		return true // private and reserved addresses were refused already
	}
	if !strings.Contains(host, ".") {
		return false
	}
	for _, suffix := range internalRegistrySuffixes {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}
