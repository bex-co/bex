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
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/types/dockerhub"
	"github.com/bex-co/bex/lego/types/imageplatform"
	"github.com/bex-co/bex/lego/types/netutil"
	"github.com/bex-co/bex/lego/types/registrylogin"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The image check before a service is created (w1/m673): Render's
// isDeployableImage. It reads the manifest a deploy would pull, with the
// credential the deploy would use, and answers deployable or one of Render's
// five failure codes. The table it follows is in
// docs/render-artifacts/new-service-wizard.md § The image check.

// Render's UndeployableImageFailureCode values.
const (
	FailureDoesNotExist              = "does_not_exist"
	FailureImageTooLarge             = "image_too_large"
	FailureInvalidInputURL           = "invalid_input_url"
	FailureInvalidRegistryCredential = "invalid_registry_credential"
	FailureUnsupportedPlatform       = "unsupported_platform"
)

// FailureCodes lists Render's codes in its enum's order.
var FailureCodes = []string{
	FailureDoesNotExist, FailureImageTooLarge, FailureInvalidInputURL,
	FailureInvalidRegistryCredential, FailureUnsupportedPlatform,
}

// Verdict is Render's IsDeployableImageResult. Code is "" when the image is
// deployable, and also when the registry failed in a way none of Render's
// codes names (it did not answer, or answered 429 or 5xx).
type Verdict struct {
	Deployable bool
	Code       string
	Reason     string
}

// Refused is an undeployable verdict.
func Refused(code, reason string) Verdict { return Verdict{Code: code, Reason: reason} }

// Credential is the username and secret a deploy's pull secret carries.
type Credential struct {
	Username string
	Password string
}

// DefaultPlatform is production's node pool, the operator's default.
var DefaultPlatform = v1.Platform{OS: "linux", Architecture: "amd64"}

// ParsePlatform parses BEX_IMAGE_PLATFORM through the shared rule both this
// admission check and the operator's image metadata reads obey
// (lego/types/imageplatform): "" is DefaultPlatform, otherwise "linux/amd64"
// or "linux/arm64", and anything else is refused. The conversion into
// v1.Platform stays here because the manifest reads below speak
// go-containerregistry.
func ParsePlatform(value string) (v1.Platform, error) {
	shared, err := imageplatform.ParsePlatform(value)
	if err != nil {
		return v1.Platform{}, err
	}
	if shared == imageplatform.DefaultPlatform {
		return DefaultPlatform, nil
	}
	return v1.Platform{OS: shared.OS, Architecture: shared.Architecture}, nil
}

const (
	defaultTimeout      = 10 * time.Second
	defaultPerWorkspace = 3
)

// Checker reads an image the way a deploy will. The zero value checks
// linux/amd64 through GuardedTransport.
type Checker struct {
	// Transport carries every registry request; nil is GuardedTransport.
	// Tests reach an in-process registry through their own.
	Transport http.RoundTripper
	// Platform is the hosting node pool's (BEX_IMAGE_PLATFORM); zero is
	// DefaultPlatform.
	Platform v1.Platform
	// MaxBytes is the compressed-size limit; 0 is Render's 10 GB
	// (appv1alpha1.MaxImageCompressedBytes), as the deploy applies it.
	MaxBytes int64
	// Timeout bounds the read; 0 is 10 s. A public Docker Hub image's HEAD has
	// as long of its own, and the mirror dockerhub.MirrorTimeout.
	Timeout time.Duration
	// PerWorkspace is how many checks one workspace runs at once on this
	// replica; 0 is 3.
	PerWorkspace int

	mu       sync.Mutex
	inFlight map[string]int
}

func (c *Checker) platform() v1.Platform {
	if c.Platform.OS == "" {
		return DefaultPlatform
	}
	return c.Platform
}

// Acquire takes one of workspace's check slots, without waiting. ok is false
// when the workspace already runs PerWorkspace checks.
func (c *Checker) Acquire(workspace string) (release func(), ok bool) {
	limit := c.PerWorkspace
	if limit <= 0 {
		limit = defaultPerWorkspace
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.inFlight == nil {
		c.inFlight = map[string]int{}
	}
	if c.inFlight[workspace] >= limit {
		return nil, false
	}
	c.inFlight[workspace]++
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.inFlight[workspace]--; c.inFlight[workspace] <= 0 {
				delete(c.inFlight, workspace)
			}
		})
	}, true
}

// malformedReference is the rule store.ValidateImage states for a reference
// its grammar refuses, worded the same.
const malformedReference = "image reference is malformed; name one as [REGISTRY/]REPOSITORY[:TAG|@DIGEST], such as docker.io/library/nginx:1.27"

// Check reads ref with cred (nil reads anonymously) and classifies what the
// registry answers. ref must already pass the reference rules create applies
// (store.ValidateImage); the caller answers invalid_input_url for one that
// does not, without a dial.
//
// A public Docker Hub image is read from Docker Hub's mirror when it has the
// image, since Docker Hub counts a read of its own as a pull (checkMirror).
//
// A verdict's reason states what failed and never repeats ref, its host,
// repository or tag, or the registry client's text, which quotes its URL: a
// reference may be a secret pasted into the wrong field (ADR006, w22/120).
func (c *Checker) Check(ctx context.Context, ref string, cred *Credential) Verdict {
	parsed, err := name.ParseReference(ref)
	if err != nil {
		return Refused(FailureInvalidInputURL, malformedReference)
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	auth := authn.Anonymous
	if cred != nil {
		auth = authn.FromConfig(authn.AuthConfig{Username: cred.Username, Password: cred.Password})
	}
	next := c.Transport
	if next == nil {
		next = GuardedTransport
	}
	host := parsed.Context().RegistryStr()
	fail := func(err error) Verdict { return classify(err, host, cred != nil, timeout) }
	registry, err := remote.NewPuller(
		remote.WithAuth(auth), remote.WithPlatform(c.platform()),
		remote.WithTransport(CapManifests{Next: next}),
		// One attempt: the check answers while someone types, and the next
		// keystroke checks again.
		remote.WithRetryBackoff(remote.Backoff{Duration: time.Millisecond, Steps: 1}),
		remote.WithRetryStatusCodes(),
	)
	if err != nil {
		return fail(err)
	}

	if cred == nil && dockerhub.IsHost(host) {
		verdict, served, err := c.checkMirror(ctx, registry, parsed, timeout)
		if err != nil {
			return fail(err)
		}
		if served {
			return verdict
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	image, err := registry.Get(ctx, parsed)
	if err != nil {
		return fail(err)
	}
	verdict, err := c.judge(image)
	if err != nil {
		return fail(err)
	}
	return verdict
}

// checkMirror judges a public Docker Hub image without a pull that Docker Hub
// counts, under the rules of dockerhub.ReadMirror, which the operator's reads
// follow too. An error is Docker Hub's own answer. served is false when the
// mirror has no such copy; the caller then reads Docker Hub.
func (c *Checker) checkMirror(ctx context.Context, anonymous *remote.Puller, ref name.Reference, timeout time.Duration) (verdict Verdict, served bool, err error) {
	var named v1.Descriptor // ref's manifest, as Docker Hub describes it
	served, err = dockerhub.ReadMirror(ctx, slog.Default(), ref.Identifier(),
		func(ctx context.Context) (string, error) {
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			answer, err := anonymous.Head(ctx, ref)
			if err == nil {
				named = *answer
				return named.Digest.String(), nil
			}
			_, refused := errors.AsType[*transport.Error](err)
			_, failed := errors.AsType[*url.Error](err)
			if refused || failed {
				return "", err
			}
			return "", nil // it has the image, and its answer names no digest
		},
		func(ctx context.Context, digest string) error {
			var err error
			verdict, err = c.judgeCopy(ctx, anonymous, ref.Context().RepositoryStr()+"@"+digest, named.MediaType)
			if err != nil {
				return errors.New(FailureText(err)) // it is logged, so without the image's name
			}
			return nil
		})
	return verdict, served, err
}

// judgeCopy judges the mirror's copy of a Docker Hub image, which Docker Hub
// serves as mediaType: a digest covers a manifest and not its type.
func (c *Checker) judgeCopy(ctx context.Context, anonymous *remote.Puller, repoDigest string, mediaType types.MediaType) (Verdict, error) {
	ref, err := name.NewDigest(dockerhub.MirrorHost + "/" + repoDigest)
	if err != nil {
		return Verdict{}, err
	}
	image, err := anonymous.Get(ctx, ref)
	if err != nil {
		return Verdict{}, err
	}
	if image.MediaType != mediaType {
		return Verdict{}, errors.New("the mirror serves the manifest as another type")
	}
	return c.judge(image)
}

// judge reads the rest of image, an index or a manifest, from the registry it
// came from and gives the verdict on it. An error is a read that failed.
func (c *Checker) judge(image *remote.Descriptor) (Verdict, error) {
	platform := c.platform()
	var img v1.Image
	var err error
	if image.MediaType.IsIndex() {
		idx, err := image.ImageIndex()
		if err != nil {
			return Verdict{}, err
		}
		manifest, err := idx.IndexManifest()
		if err != nil {
			return Verdict{}, err
		}
		child, ok := platformChild(manifest, platform)
		if !ok {
			return Refused(FailureUnsupportedPlatform,
				fmt.Sprintf("the image's index has no %s image; images must be built for %s", platformName(platform), platformName(platform))), nil
		}
		if img, err = idx.Image(child.Digest); err != nil {
			return Verdict{}, err
		}
	} else if img, err = image.Image(); err != nil {
		return Verdict{}, err
	}

	manifest, err := img.Manifest()
	if err != nil {
		return Verdict{}, err
	}
	if err := CheckManifestConfigSize(manifest); err != nil {
		return Refused("", "the image cannot be read: "+err.Error()), nil
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return Verdict{}, err
	}
	if cfg.OS != platform.OS || cfg.Architecture != platform.Architecture {
		return Refused(FailureUnsupportedPlatform,
			fmt.Sprintf("the image is a %s/%s image; images must be built for %s", cfg.OS, cfg.Architecture, platformName(platform))), nil
	}
	size, err := layerBytes(manifest)
	if err != nil {
		return Refused("", "the image has an unreadable manifest: "+err.Error()), nil
	}
	limit := c.MaxBytes
	if limit <= 0 {
		limit = appv1alpha1.MaxImageCompressedBytes
	}
	if size > limit {
		return Refused(FailureImageTooLarge,
			fmt.Sprintf("the image is %d bytes compressed; the limit is %d bytes", size, limit)), nil
	}
	return Verdict{Deployable: true}, nil
}

func platformName(p v1.Platform) string { return p.OS + "/" + p.Architecture }

// platformChild is an index's image entry for platform. An arm64 entry may
// name its variant (v8); amd64 entries carry none.
func platformChild(m *v1.IndexManifest, platform v1.Platform) (v1.Descriptor, bool) {
	for _, d := range m.Manifests {
		if d.Platform != nil && d.MediaType.IsImage() && d.Platform.Satisfies(platform) {
			return d, true
		}
	}
	return v1.Descriptor{}, false
}

// layerBytes sums a manifest's compressed layer sizes, refusing the negative
// or overflowing sizes a hostile manifest could carry.
func layerBytes(m *v1.Manifest) (int64, error) {
	var total int64
	for _, l := range m.Layers {
		if l.Size < 0 || total > (1<<62)-l.Size {
			return 0, errors.New("layer sizes out of range")
		}
		total += l.Size
	}
	return total, nil
}

// classify names a failed read with Render's code, or none. A request on the
// registry's own /v2/ API is the image's answer; any other request is the
// token endpoint's, which refuses a credential, not an image. The registry
// client's text names the request's URL, with the reference's host,
// repository and tag in it, so no reason carries it.
//
// ECR is the exception (ecrRefusedLogin): it has no token endpoint, so its
// registry API also answers for the credential.
func classify(err error, host string, withCredential bool, timeout time.Duration) Verdict {
	if errors.Is(err, netutil.ErrBlockedAddress) {
		return Refused(FailureInvalidInputURL, "the registry host resolves to a private or reserved address")
	}
	if errors.Is(err, netutil.ErrDisallowedPort) {
		return Refused(FailureInvalidInputURL, "the registry port is not allowed by the egress proxy: external registries must serve HTTPS on TCP 443")
	}
	var dns *net.DNSError
	if errors.As(err, &dns) && dns.IsNotFound {
		return Refused(FailureDoesNotExist, "the registry host does not exist")
	}
	var terr *transport.Error
	if errors.As(err, &terr) {
		registryAPI := terr.Request != nil && terr.Request.URL != nil && strings.HasPrefix(terr.Request.URL.Path, "/v2/")
		if withCredential && registryAPI && registrylogin.Serves(registrylogin.AWSECR, host) && ecrRefusedLogin(terr) {
			return Refused(FailureInvalidRegistryCredential, "the registry refused the credential")
		}
		switch terr.StatusCode {
		case http.StatusNotFound:
			if !registryAPI { // not the image's answer, which FailureText would call it
				return Refused("", "the registry answered HTTP 404")
			}
			return Refused(FailureDoesNotExist, "the registry has no such image")
		case http.StatusUnauthorized, http.StatusForbidden:
			switch {
			case !withCredential:
				return Refused(FailureDoesNotExist, "the registry refused an anonymous read")
			case registryAPI:
				return Refused(FailureDoesNotExist, "the credential cannot read this image")
			default:
				return Refused(FailureInvalidRegistryCredential, "the registry refused the credential")
			}
		}
		return Refused("", FailureText(err))
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return Refused("", fmt.Sprintf("the registry did not answer within %s", timeout))
	}
	return Refused("", FailureText(err))
}

// ecrRefusedLogin reports whether ECR's answer refuses the credential itself:
// 400 for a token it cannot read, 401 for a login name that is not its own and
// 403 for an expired token, which its message names. Its other 403 is a good
// login with no permission on the repository.
func ecrRefusedLogin(answer *transport.Error) bool {
	switch answer.StatusCode {
	case http.StatusBadRequest, http.StatusUnauthorized:
		return true
	case http.StatusForbidden:
		return slices.ContainsFunc(answer.Errors, func(d transport.Diagnostic) bool {
			return strings.Contains(strings.ToLower(d.Message), "authorization token")
		})
	}
	return false
}

// FailureText is what a registry's failure was, by kind and without the
// registry client's text, which quotes the reference's URL (ADR006,
// w22/m1215).
func FailureText(err error) string {
	var terr *transport.Error
	if errors.As(err, &terr) {
		switch terr.StatusCode {
		case http.StatusNotFound:
			return "the registry has no such image"
		case http.StatusUnauthorized, http.StatusForbidden:
			return "the registry refused the read"
		case http.StatusTooManyRequests:
			return "the registry is limiting reads; try again later"
		}
		return fmt.Sprintf("the registry answered HTTP %d", terr.StatusCode)
	}
	var dns *net.DNSError
	switch {
	case errors.As(err, &dns) && dns.IsNotFound:
		return "the registry host does not exist"
	case errors.Is(err, netutil.ErrBlockedAddress):
		return "the registry host resolves to a private or reserved address"
	case errors.Is(err, context.DeadlineExceeded):
		return "the registry did not answer in time"
	case errors.Is(err, ErrManifestTooLarge):
		return ErrManifestTooLarge.Error()
	}
	return "the registry could not be read"
}
