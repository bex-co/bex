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

package registry

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	boundedhttp "github.com/bex-co/bex/lego/operator/internal/httpclient"
	"github.com/bex-co/bex/lego/types/dockerhub"
	"github.com/bex-co/bex/lego/types/imageplatform"
	"github.com/bex-co/bex/lego/types/netutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Platform is the hosting node pool's image platform. An alias for the shared
// type: every signature in this package keeps spelling registry.Platform
// while the representation lives in one place.
type Platform = imageplatform.Platform

// DefaultPlatform is production's node pool. An alias for the shared default
// (every cluster but the local arm64 CAPD mock runs it, w2/m293 t007).
var DefaultPlatform = imageplatform.DefaultPlatform

// ParsePlatform is a direct re-export of the shared BEX_IMAGE_PLATFORM
// parser — an assignment, not a wrapper func, so the delegation guard test
// can prove by function identity that no local fork has crept back in. See
// the shared package for its documentation.
var ParsePlatform = imageplatform.ParsePlatform

// hostingPlatform is set once at manager startup, before any reconcile.
var hostingPlatform = DefaultPlatform

// SetHostingPlatform selects the platform every image metadata read resolves
// and verifies. The manager calls it once, before starting controllers.
func SetHostingPlatform(p Platform) { hostingPlatform = p }

// HostingPlatform is the platform SetHostingPlatform selected, DefaultPlatform
// without one.
func HostingPlatform() Platform { return hostingPlatform }

// ImageConfig is verified metadata for an immutable image reference, with its
// hosting-platform config (Linux/amd64 in production) selected for the
// current hosting node pool.
type ImageConfig struct {
	// Digest identifies the requested reference: the outer index for a multiarch
	// image, or the manifest itself for a single-platform image.
	Digest string
	// PlatformDigest identifies the verified hosting-platform manifest whose config
	// supplied TCPPorts. It equals Digest for a single-platform reference.
	PlatformDigest string
	// TCPPorts is every usable TCP port the config declares (privateTCPPorts),
	// ascending and not yet capped at 75.
	TCPPorts []int32
	// CompressedBytes is the sum of the platform manifest's compressed layer
	// sizes: the image's size as Render's 10 GB limit counts it (w4/734).
	CompressedBytes int64
	// User is the hosting-platform config's configured runtime user
	// (e.g. "", "65532", "1000:0", "www-data:www-data", "nobody").
	User string
}

// TransientError is a registry answer a later read may not repeat: a rate
// limit (429), a server error (5xx) or a failed request (Status 0). A deploy
// waits on it rather than failing (w4/m243 t008). RetryAfter is the
// registry's Retry-After, zero when it named none.
type TransientError struct {
	Status     int
	RetryAfter time.Duration
	err        error
}

// RetryFirst and RetryMost bound the wait between two asks of a registry that
// gives no answer: an image deploy's reads and a native build's.
const (
	RetryFirst = 30 * time.Second
	RetryMost  = 5 * time.Minute
)

// RetryDelay is the wait after the nth consecutive transient failure:
// RetryFirst, doubling to RetryMost.
func RetryDelay(failures int) time.Duration {
	return min(RetryFirst<<min(max(failures-1, 0), 4), RetryMost)
}

// NewTransientError wraps err as a transient failure that a caller may retry
// after retryAfter (zero for no registry-stated delay).
func NewTransientError(err error, retryAfter time.Duration) *TransientError {
	return &TransientError{RetryAfter: retryAfter, err: err}
}

func (e *TransientError) Error() string { return e.err.Error() }
func (e *TransientError) Unwrap() error { return e.err }

// RefusedError is the registry's definitive refusal: a status that is neither
// a rate limit nor a server error, such as 404 for a repository or tag that
// does not exist, or 401/403 for an image it will not serve without a
// credential. Callers name the image and the fix from Status (w4/534).
type RefusedError struct {
	Status int
	err    error
}

func (e *RefusedError) Error() string { return e.err.Error() }
func (e *RefusedError) Unwrap() error { return e.err }

// UnusableImageError is an image bex cannot run because of what the registry
// served: no build for the hosting platform, or a manifest, a config, a layer or
// a token answer it cannot read. No later read of the same image differs, so a
// caller ends on it as it does on a RefusedError (w9-routine/178).
type UnusableImageError struct {
	// Platform is the hosting platform the image is not built for, as
	// "linux/amd64"; "" when the image could not be read.
	Platform string
	err      error
}

func (e *UnusableImageError) Error() string { return e.err.Error() }
func (e *UnusableImageError) Unwrap() error { return e.err }

// unusable is err, met while reading an image, as the image's own fault, unless
// the registry refused the read or a later one may answer it.
func unusable(err error) error {
	_, refused := errors.AsType[*RefusedError](err)
	_, transient := errors.AsType[*TransientError](err)
	_, typed := errors.AsType[*UnusableImageError](err)
	if refused || transient || typed {
		return err
	}
	return &UnusableImageError{err: err}
}

// notBuiltFor is an image without a build for platform.
func notBuiltFor(platform Platform, err error) error {
	return &UnusableImageError{Platform: platform.OS + "/" + platform.Architecture, err: err}
}

// answerBody is a registry answer's body. A read of it that breaks off (a reset
// connection, a timeout) is a failed request like one that never answered, not
// a fault of the image it was part of.
type answerBody struct{ io.Reader }

func (b answerBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		err = &TransientError{err: err}
	}
	return n, err
}

// StatusFailure classifies a non-200 registry answer: 429 and 5xx are
// transient, anything else is the registry's definitive refusal.
func StatusFailure(what string, status int, header http.Header) error {
	return copyStatusError(status, header, fmt.Errorf("%s returned status %d", what, status))
}

// retryAfter is the registry's Retry-After answer in seconds, as an HTTP
// date, or zero when it named none.
func retryAfter(header http.Header) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if seconds, perr := strconv.Atoi(value); perr == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	} else if at, perr := http.ParseTime(value); perr == nil {
		return max(time.Until(at), 0)
	}
	return time.Duration(0)
}

var imageDigestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// IsDigest reports whether s is a sha256 content digest, "sha256:<64 hex>".
func IsDigest(s string) bool { return imageDigestPattern.MatchString(s) }

var imageTagPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
var imageRepoPattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-]+[a-z0-9]+)*(?:/[a-z0-9]+(?:[._-]+[a-z0-9]+)*)*$`)

// imageRepoBase validates the reference before any request and refuses to
// carry credentials over plaintext HTTP to an off-cluster registry.
func imageRepoBase(registryHost, repo, reference, authorization string) (string, error) {
	if !imageRepoPattern.MatchString(repo) || (!imageDigestPattern.MatchString(reference) && !imageTagPattern.MatchString(reference)) {
		return "", fmt.Errorf("invalid image metadata reference")
	}
	base, err := baseFor(registryHost, authorization)
	if err != nil {
		return "", err
	}
	return base + "/v2/" + repo + "/", nil
}

// maxRedirects bounds the hops a manifest or blob read may take.
const maxRedirects = 3

// ReadImageConfig reads only the authorized repository, verifies both manifest
// and config digests, and never downloads layers.
//
// Manifest and blob reads both follow a short https redirect chain
// (redirectPolicy), credentialed or not. registry.k8s.io answers every
// manifest read with a 307 to a regional Artifact Registry mirror (w32/080),
// and the kubelet follows the same redirect when it pulls. Following protects
// as much as refusing did: the credential is dropped on every hop and a
// redirect target's 401 is never exchanged for a token, so the credential
// stays on the registry the tenant named; the shared dialer's address refusals
// apply to every hop; and the digest pinned is the sha256 of the bytes read,
// which the kubelet verifies when it pulls by that digest.
func ReadImageConfig(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string) (ImageConfig, error) {
	return readImageConfig(ctx, httpClient, registryHost, repo, reference, authorization, hostingPlatform)
}

func readImageConfig(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string, platform Platform) (ImageConfig, error) {
	digest, platformDigest, document, err := readImageConfigDocument(ctx, httpClient, registryHost, repo, reference, authorization, platform)
	if err != nil {
		return ImageConfig{}, err
	}
	size, err := compressedBytes(document.layers)
	if err != nil {
		return ImageConfig{}, unusable(err)
	}
	return ImageConfig{
		Digest:          digest,
		PlatformDigest:  platformDigest,
		TCPPorts:        privateTCPPorts(document.Config.ExposedPorts),
		CompressedBytes: size,
		User:            document.Config.User,
	}, nil
}

// compressedBytes sums a manifest's compressed layer sizes, refusing the
// negative or overflowing sizes a hostile manifest could carry.
func compressedBytes(layers []layerDescriptor) (int64, error) {
	var total int64
	for _, layer := range layers {
		if layer.Size < 0 || total > math.MaxInt64-layer.Size {
			return 0, errors.New("image manifest layer sizes are out of range")
		}
		total += layer.Size
	}
	return total, nil
}

// RevisionLabel is the OCI annotation bex's builds stamp with the commit the
// image was built from (w5/m148).
const RevisionLabel = "org.opencontainers.image.revision"

// ReadImageLabels is ReadImageConfig for the image's config labels, which
// bex's builds stamp with its provenance (RevisionLabel) and with what its
// entrypoint does (build.NativeInitAnnouncesLabel): the same authorized,
// digest-verified, layer-free read, without the port rules, which say nothing
// about either. nil when the image carries no labels.
func ReadImageLabels(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string) (map[string]string, error) {
	_, _, document, err := readImageConfigDocument(ctx, httpClient, registryHost, repo, reference, authorization, hostingPlatform)
	if err != nil {
		return nil, err
	}
	return document.Config.Labels, nil
}

// ReadImageRuntimeMetadata reads environment and build provenance through the
// same bounded, digest-verified path as the image's ports and revision.
func ReadImageRuntimeMetadata(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string) (env, history []string, err error) {
	_, _, document, err := readImageConfigDocument(ctx, httpClient, registryHost, repo, reference, authorization, hostingPlatform)
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range document.History {
		history = append(history, entry.CreatedBy)
	}
	return document.Config.Env, history, nil
}

type imageConfigDocument struct {
	OS           string `json:"os"`
	Architecture string `json:"architecture"`
	History      []struct {
		CreatedBy  string `json:"created_by"`
		EmptyLayer bool   `json:"empty_layer"`
	} `json:"history"`
	Config struct {
		Env          []string                   `json:"Env"`
		ExposedPorts map[string]json.RawMessage `json:"ExposedPorts"`
		Labels       map[string]string          `json:"Labels"`
		User         string                     `json:"User"`
	} `json:"config"`
	// layers are the platform manifest's, in order (not part of the config).
	layers []layerDescriptor
}

type layerDescriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

// fetchOnce sends method (GET, or HEAD for a check that reads no body) to
// target under redirectPolicy. redirected reports that the answer came from a
// redirect target rather than the registry itself.
func fetchOnce(ctx context.Context, client *http.Client, method, target, authorization, bearer string) (data []byte, status int, header http.Header, redirected bool, err error) {
	resp, redirected, err := fetchStreamOnce(ctx, client, method, target, authorization, bearer)
	if err != nil {
		if resp != nil {
			return nil, resp.StatusCode, nil, redirected, err
		}
		return nil, 0, nil, redirected, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, resp.Header, redirected, nil
	}
	data, err = boundedhttp.ReadAll(answerBody{resp.Body})
	return data, resp.StatusCode, resp.Header, redirected, err
}

// fetchStreamOnce sends method to target under redirectPolicy and returns the
// open response for callers that stream large blobs without buffering.
func fetchStreamOnce(ctx context.Context, client *http.Client, method, target, authorization, bearer string) (resp *http.Response, redirected bool, err error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Accept", manifestAccept)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	hops := *client
	hops.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		redirected = true
		return redirectPolicy(next, via)
	}
	resp, err = hops.Do(req)
	if err != nil {
		var hop *url.Error
		if resp != nil && errors.As(err, &hop) {
			_ = resp.Body.Close()
			// The policy refused a hop. A retry meets the same redirect, so the
			// redirect is the registry's definitive answer.
			return resp, true, &RefusedError{Status: resp.StatusCode, err: hop.Err}
		}
		if errors.Is(err, netutil.ErrDisallowedPort) {
			// The egress proxy refuses this port on every retry, so the read
			// is refused, not transient: a deploy waits on a transient read
			// for its whole rollout budget, while a refused read fails fast.
			return nil, redirected, &RefusedError{err: err}
		}
		return nil, redirected, &TransientError{err: err}
	}
	return resp, redirected, nil
}

// bearerChallenge returns the parameters of the first Bearer challenge a 401
// carries, ok false when it carries none. A registry may offer several schemes,
// in one WWW-Authenticate header or in one each (RFC 9110 § 11.6.1), and scheme
// names have no case. Bearer wins wherever it stands, as containerd prefers it
// among the headers when the node pulls (ParseAuthHeader), so a read and the
// pull that follows it take the same way in.
func bearerChallenge(header http.Header) (params map[string]string, ok bool) {
	for _, value := range header.Values("WWW-Authenticate") {
		for _, item := range splitUnquoted(value) {
			name, setting, assigns := strings.Cut(item, "=")
			// "Bearer realm=…" opens a challenge with its first parameter, and a
			// scheme may stand alone. Any other item is a parameter of the
			// challenge already open.
			scheme, first, pair := strings.Cut(strings.TrimSpace(name), " ")
			if pair || !assigns {
				if ok {
					return params, true
				}
				if ok = strings.EqualFold(scheme, "Bearer"); ok {
					params = map[string]string{}
				}
				name = first
			}
			if name = strings.TrimSpace(name); ok && name != "" {
				params[strings.ToLower(name)] = strings.Trim(strings.TrimSpace(setting), `"`)
			}
		}
		if ok {
			return params, true
		}
	}
	return nil, false
}

// splitUnquoted splits a header value at the commas outside its quoted strings,
// so scope="repository:x:pull,push" stays one item. Empty items are left out.
func splitUnquoted(value string) []string {
	var items []string
	add := func(item string) {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	start, quoted := 0, false
	for i := range len(value) {
		switch {
		case value[i] == '"':
			quoted = !quoted
		case value[i] == ',' && !quoted:
			add(value[start:i])
			start = i + 1
		}
	}
	add(value[start:])
	return items
}

// bearerToken answers a registry's Bearer challenge (bearerChallenge): GET the
// realm with the challenge's service/scope and return the issued token. basic
// is "" for a public image (w4/m243), or the workspace credential's Basic
// header for a private one (w6/095); like the registry request itself, it
// travels only over https. The realm is the registry's word, so it is parsed
// and checked by parseBearerRealm, and service and scope are escaped as query
// values.
func bearerToken(ctx context.Context, client *http.Client, params map[string]string, basic string) (string, error) {
	tokenURL, err := parseBearerRealm(params["realm"])
	if err != nil {
		return "", err
	}
	query := tokenURL.Query()
	if params["service"] != "" {
		query.Set("service", params["service"])
	}
	if params["scope"] != "" {
		query.Set("scope", params["scope"])
	}
	tokenURL.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL.String(), nil)
	if err != nil {
		return "", err
	}
	if basic != "" {
		req.Header.Set("Authorization", basic)
	}
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, netutil.ErrDisallowedPort) {
			// A token realm on a port the egress proxy refuses is refused on
			// every retry, like the registry read itself.
			return "", &RefusedError{err: err}
		}
		return "", &TransientError{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", StatusFailure("registry token request", resp.StatusCode, resp.Header)
	}
	data, err := boundedhttp.ReadAll(answerBody{resp.Body})
	if err != nil {
		return "", err
	}
	var body struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return "", fmt.Errorf("decode registry token: %w", err)
	}
	if body.Token != "" {
		return body.Token, nil
	}
	if body.AccessToken != "" {
		return body.AccessToken, nil
	}
	return "", fmt.Errorf("registry token response has no token")
}

// parseBearerRealm accepts a Bearer realm that is https, or http on exactly
// 127.0.0.1, localhost or ::1 (local registries in tests), with no userinfo
// and no fragment. A string-prefix test let `http://127.0.0.1@host/...`,
// `127.0.0.1.attacker.example` and `127.0.0.100` through, and a tenant's registry
// could aim the operator's plaintext GET at an in-cluster host (R25-03). The
// error reaches the deploy's owner, so it never quotes the realm, whose userinfo
// or query may hold a secret.
func parseBearerRealm(realm string) (*url.URL, error) {
	u, err := url.Parse(realm)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("registry Bearer realm is not a plain URL")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopbackRealmHost(u.Hostname())) {
		return nil, fmt.Errorf("registry Bearer realm on %s is not https", u.Host)
	}
	return u, nil
}

func isLoopbackRealmHost(host string) bool {
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

// redirectPolicy bounds the redirects of a registry read: blob storage
// (w8/201) and manifest mirrors (w32/080). The chain is short and https, and
// the registry credential never travels with it.
func redirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return fmt.Errorf("image metadata redirected more than %d times", maxRedirects)
	}
	if req.URL.Scheme != "https" {
		return errors.New("image metadata redirected to a non-https URL")
	}
	req.Header.Del("Authorization")
	return nil
}

// exchangesForBearer returns the Bearer challenge a 401 is answered with a token
// for: an anonymous read's, or a Basic credential's when the registry asks for a
// token instead. Without one that names a realm, the 401 is the registry's
// answer: a registry that asks for a password (a plain registry:2 with htpasswd,
// AWS ECR) refuses an anonymous read with a Basic challenge (w9-routine/171).
func exchangesForBearer(authorization string, header http.Header) (params map[string]string, ok bool) {
	if authorization != "" && !strings.HasPrefix(authorization, "Basic ") {
		return nil, false
	}
	params, _ = bearerChallenge(header)
	return params, params["realm"] != ""
}

// repoSession reads one repository of a tenant-named registry. One token
// serves every manifest and blob read of the repository.
//
// Registries serve blobs from storage: Docker Hub, GHCR, ECR and GCR all
// answer a blob GET with a redirect to a CDN or presigned URL (w8/201), and
// registry.k8s.io serves manifests from a regional mirror (w32/080). fetchOnce
// follows them under redirectPolicy, without the credential (presigned URLs
// carry their own authorization); the token request does not.
type repoSession struct {
	client, tokens              *http.Client
	base, authorization, bearer string
}

func newRepoSession(httpClient *http.Client, base, authorization string) *repoSession {
	if httpClient == nil {
		httpClient = defaultHTTPClient
	}
	tokens := *httpClient
	tokens.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &repoSession{client: httpClient, tokens: &tokens, base: base, authorization: authorization}
}

// do sends method to the repository's path and returns a 200's body and header;
// any other answer is StatusFailure's.
//
// A registry may answer with a Bearer challenge: an anonymous read (w4/m243)
// fetches a token without credentials, a Basic-credentialed read (w6/095)
// exchanges its credential at the realm, then retries once. A registry that
// accepts Basic directly never challenges a credentialed read, and its 401 to
// an anonymous one is a refusal. A redirect target's challenge is
// refused as it stands: its realm is the target's word, so exchanging there
// would hand a Basic credential to a host the tenant never named, and the
// token would never reach the target anyway (redirectPolicy drops it).
func (s *repoSession) do(ctx context.Context, method, path string) ([]byte, http.Header, error) {
	exchanged := false
	for {
		data, status, header, redirected, err := fetchOnce(ctx, s.client, method, s.base+path, s.authorization, s.bearer)
		if err != nil {
			return nil, nil, err
		}
		if status == http.StatusOK {
			return data, header, nil
		}
		if status == http.StatusUnauthorized && !exchanged && !redirected {
			if challenge, ok := exchangesForBearer(s.authorization, header); ok {
				if s.bearer, err = bearerToken(ctx, s.tokens, challenge, s.authorization); err != nil {
					return nil, nil, err
				}
				exchanged = true
				continue
			}
		}
		return nil, nil, StatusFailure("image metadata request", status, header)
	}
}

// doStream is do for callers that stream a layer blob without buffering it.
// The caller owns resp.Body on nil error.
func (s *repoSession) doStream(ctx context.Context, method, path string) (*http.Response, error) {
	exchanged := false
	for {
		resp, redirected, err := fetchStreamOnce(ctx, s.client, method, s.base+path, s.authorization, s.bearer)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusOK {
			return resp, nil
		}
		status, header := resp.StatusCode, resp.Header
		_ = resp.Body.Close()
		if status == http.StatusUnauthorized && !exchanged && !redirected {
			if challenge, ok := exchangesForBearer(s.authorization, header); ok {
				if s.bearer, err = bearerToken(ctx, s.tokens, challenge, s.authorization); err != nil {
					return nil, err
				}
				exchanged = true
				continue
			}
		}
		return nil, StatusFailure("image layer request", status, header)
	}
}

// CheckImageManifest asks whether the registry still serves reference's
// manifest: one HEAD, with the same authorization, token exchange, redirect
// policy and address refusals as ReadImageConfig, that downloads no manifest,
// config or layer (w4/m671). Docker Hub does not count it as a pull ("Using
// GET emulates a real pull and counts towards the limit. Using HEAD won't",
// docs.docker.com/docker-hub/usage/pulls). nil means the registry served it;
// a *RefusedError is its definitive answer (404, or 401/403 for an image it
// will not serve with this authorization), and a *TransientError a rate
// limit, a server error or a failed request.
func CheckImageManifest(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string) error {
	base, err := imageRepoBase(registryHost, repo, reference, authorization)
	if err != nil {
		return err
	}
	_, err = newRepoSession(httpClient, base, authorization).headDigest(ctx, reference)
	return err
}

// headDigest asks the registry for reference's manifest with one HEAD and
// returns the digest its answer names, "" when it names none.
func (s *repoSession) headDigest(ctx context.Context, reference string) (string, error) {
	ctx, cancel := boundedhttp.WithTimeout(ctx)
	defer cancel()
	_, header, err := s.do(ctx, http.MethodHead, "manifests/"+reference)
	return header.Get("Docker-Content-Digest"), err
}

func readImageConfigDocument(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string, platform Platform) (string, string, imageConfigDocument, error) {
	digest, platformDigest, doc, _, err := readImageConfigDocumentWithSession(ctx, httpClient, registryHost, repo, reference, authorization, platform)
	if err != nil {
		return "", "", imageConfigDocument{}, unusable(err)
	}
	return digest, platformDigest, doc, nil
}

// readImageConfigDocumentWithSession also returns the session of the registry
// the image names, for reads of its layers.
func readImageConfigDocumentWithSession(ctx context.Context, httpClient *http.Client, registryHost, repo, reference, authorization string, platform Platform) (string, string, imageConfigDocument, *repoSession, error) {
	base, err := imageRepoBase(registryHost, repo, reference, authorization)
	if err != nil {
		return "", "", imageConfigDocument{}, nil, err
	}
	session := newRepoSession(httpClient, base, authorization)
	if registryHost == dockerhub.APIHost && authorization == "" {
		digest, platformDigest, document, served, err := readDockerHubMirror(ctx, session, repo, reference, platform)
		if served || err != nil {
			return digest, platformDigest, document, session, err
		}
	}
	ctx, cancel := boundedhttp.WithTimeout(ctx)
	defer cancel()
	digest, platformDigest, document, err := session.readDocument(ctx, reference, platform)
	return digest, platformDigest, document, session, err
}

// readDocument reads reference's manifests and hosting-platform config,
// each checked against the digest that names it.
func (s *repoSession) readDocument(ctx context.Context, reference string, platform Platform) (string, string, imageConfigDocument, error) {
	fetch := func(path, expectedDigest string) ([]byte, string, error) {
		data, _, err := s.do(ctx, http.MethodGet, path)
		if err != nil {
			return nil, "", err
		}
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
		if expectedDigest != "" && digest != expectedDigest {
			return nil, "", fmt.Errorf("image metadata digest mismatch")
		}
		return data, digest, nil
	}
	// The first verified response is the digest users see when pinning a tag.
	// Keep it even while traversing nested indexes to the platform manifest.
	requestedDigest := ""
	for range 3 {
		expected := ""
		if imageDigestPattern.MatchString(reference) {
			expected = reference
		}
		body, digest, err := fetch("manifests/"+reference, expected)
		if err != nil {
			return "", "", imageConfigDocument{}, err
		}
		requestedDigest = cmp.Or(requestedDigest, digest)
		var manifest struct {
			SchemaVersion int    `json:"schemaVersion"`
			MediaType     string `json:"mediaType"`
			Config        struct {
				Digest string `json:"digest"`
			} `json:"config"`
			Layers    []layerDescriptor `json:"layers"`
			Manifests []struct {
				Digest   string `json:"digest"`
				Platform struct {
					OS           string `json:"os"`
					Architecture string `json:"architecture"`
				} `json:"platform"`
			} `json:"manifests"`
		}
		if err := json.Unmarshal(body, &manifest); err != nil {
			return "", "", imageConfigDocument{}, fmt.Errorf("decode image manifest: %w", err)
		}
		if manifest.SchemaVersion != 2 {
			return "", "", imageConfigDocument{}, fmt.Errorf("unsupported image manifest schema")
		}
		switch manifest.MediaType {
		case "application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json":
			reference = ""
			for _, child := range manifest.Manifests {
				if child.Platform.OS == platform.OS && child.Platform.Architecture == platform.Architecture {
					if !imageDigestPattern.MatchString(child.Digest) {
						return "", "", imageConfigDocument{}, fmt.Errorf("invalid image manifest digest")
					}
					reference = child.Digest
					break
				}
			}
			if reference == "" {
				return "", "", imageConfigDocument{}, notBuiltFor(platform, fmt.Errorf("image has no %s manifest", platform))
			}
			continue
		case "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json":
		default:
			return "", "", imageConfigDocument{}, fmt.Errorf("unsupported image manifest media type")
		}
		if !imageDigestPattern.MatchString(manifest.Config.Digest) {
			return "", "", imageConfigDocument{}, fmt.Errorf("invalid image config digest")
		}
		config, _, err := fetch("blobs/"+manifest.Config.Digest, manifest.Config.Digest)
		if err != nil {
			return "", "", imageConfigDocument{}, err
		}
		var document imageConfigDocument
		if err := json.Unmarshal(config, &document); err != nil {
			return "", "", imageConfigDocument{}, fmt.Errorf("decode image config: %w", err)
		}
		if document.OS != platform.OS || document.Architecture != platform.Architecture {
			return "", "", imageConfigDocument{}, notBuiltFor(platform, fmt.Errorf("image config is not %s", platform))
		}
		document.layers = manifest.Layers
		return requestedDigest, digest, document, nil
	}
	return "", "", imageConfigDocument{}, fmt.Errorf("image index nesting exceeds the supported limit")
}

// privateTCPPorts is every TCP port an image's EXPOSE declares, ascending. No
// declaration fails the read, as none fails a deploy on Render (w6/181): a
// UDP, SCTP or malformed one and a reserved port (18012, 18013, 19099, which
// Render's private network does not carry) are left out. A key with no
// protocol is TCP, as the OCI image spec says. The set is not capped here:
// the network keeps its primary and the lowest others within Render's 75.
func privateTCPPorts(exposed map[string]json.RawMessage) []int32 {
	ports := make([]int32, 0, len(exposed))
	for key := range exposed {
		number, protocol, _ := strings.Cut(key, "/")
		if protocol != "" && !strings.EqualFold(protocol, "tcp") {
			continue
		}
		port, err := strconv.ParseInt(number, 10, 32)
		if err != nil || port < 1 || port > 65535 || appv1alpha1.IsReservedImagePort(int32(port)) {
			continue
		}
		ports = append(ports, int32(port))
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}
