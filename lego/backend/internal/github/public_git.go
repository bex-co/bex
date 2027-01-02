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

package github

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/netutil"
)

const (
	publicGitAdvertisementType = "application/x-git-upload-pack-advertisement"
	maxPublicGitAdvertisement  = 1 << 20
	maxPublicGitPacket         = 65520
	maxPublicGitPackets        = 16384
)

var anonymousPublicGitClient = &http.Client{
	Timeout: publicCommitResolveTimeout,
	Transport: &http.Transport{
		Proxy:                  nil,
		DialContext:            netutil.SafeDialContext(publicCommitResolveTimeout),
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    publicCommitResolveTimeout,
		ResponseHeaderTimeout:  publicCommitResolveTimeout,
		MaxResponseHeaderBytes: 64 << 10,
		MaxIdleConns:           16,
		MaxIdleConnsPerHost:    2,
		IdleConnTimeout:        90 * time.Second,
		DisableCompression:     true,
	},
	CheckRedirect: publicGitRedirect,
}

// resolvePublicGitCommit reads only the anonymous upload-pack advertisement:
// no GitHub token, Git subprocess, credential helper, packfile or object fetch.
// Failure is a cached miss like resolvePublicCommit, so provenance never stops
// a deploy or distinguishes private, missing, malformed and unreachable repos.
//
// An explicit full SHA resolves to its advertised peeled tag target, else to
// itself, whatever the lookup found. The advertisement cannot vouch for a
// historical commit, yet that SHA is exactly what the build pins: the clone
// fetches it and fails the deploy unless the checkout matches
// (EXPECTED_COMMIT). So it is recorded as requested, as Render does (w8/209:
// explicit-SHA GitLab deploys recorded no commit and logged "@main"). Echoing
// the caller's own SHA reveals nothing about the repository.
//
// On gitlab.com and bitbucket.org, a hex ref the advertisement does not
// resolve (a short SHA, or a commit no ref tip names) is asked of the host's
// commit API (w8/345): it answers the full SHA with its message and time, or
// that the repository has no such commit (store.ErrCommitNotFound). When it
// cannot say, a full SHA is still recorded as requested.
func (s *Service) resolvePublicGitCommit(ctx context.Context, repoURL, ref string) (store.CommitInfo, bool, error) {
	endpoint, ok := publicGitAdvertisementURL(repoURL)
	if !ok || !validPublicGitRef(ref) {
		return store.CommitInfo{}, false, nil
	}
	entry := s.lookupPublicGitCommit(ctx, endpoint, ref)
	if !entry.ok && commitNameRef(ref) {
		entry = s.lookupPublicHostCommit(ctx, repoURL, ref)
	}
	if !entry.ok && !entry.notFound && core.ValidCommitSHA(ref) {
		return store.CommitInfo{Hash: strings.ToLower(ref)}, true, nil
	}
	return publicCommitAnswer(entry)
}

// lookupPublicGitCommit is the cached, singleflighted advertisement read.
func (s *Service) lookupPublicGitCommit(ctx context.Context, endpoint, ref string) cachedPublicCommit {
	return s.memoPublicCommit(ctx, "git-http:"+endpoint+"\x00"+ref, func(ctx context.Context) (cachedPublicCommit, time.Duration) {
		if hash := s.readPublicGitCommit(ctx, endpoint, ref); hash != "" {
			return cachedPublicCommit{info: store.CommitInfo{Hash: hash}, ok: true}, publicCommitCacheTTL
		}
		return cachedPublicCommit{}, publicCommitMissTTL
	})
}

// ErrNotPublicGit refuses a source whose host answered that no public Git
// repository is there, in ValidateRepo's GitHub refusal's terms.
var ErrNotPublicGit = core.NewBadRequestError(CodeRepositoryNotAccessible,
	"repository is not accessible as public Git; check its URL, or use a public repository", nil)

// publicGitDefaultBranch is ValidateRepo for a repository on another HTTPS Git
// host (w8/343): one anonymous advertisement read, the request a clone's
// discovery makes, cached and collapsed like the commit lookups.
//
//   - An advertisement answers the branch its HEAD names, or "" when it names
//     none (an empty repository, or a server that sends no symref).
//   - An answer no clone gets past refuses the source before anything is
//     written, as GitHub's does: 401, 403, 404 or 410, a host name that does
//     not exist, or a 200 that is not Git. Private and missing answer alike.
//   - A host that is not public refuses outright, without a read, in every
//     spelling (publicGitNonPublicHost): which non-canonical spelling a
//     resolver reads back to a non-public address varies by resolver, the
//     build plane's included, so the refusal cannot ride on this read
//     failing to resolve the name.
//   - A host that did not answer (a timeout, a reset, a 5xx or 429, anything
//     else) has no opinion: an outage at someone else's Git host never refuses
//     a create, which keeps its request-shape branch as before.
func (s *Service) publicGitDefaultBranch(ctx context.Context, repoURL string) (string, error) {
	endpoint, ok := publicGitAdvertisementURL(repoURL)
	if !ok {
		if publicGitNonPublicHost(repoURL) {
			return "", ErrNotPublicGit
		}
		return "", nil
	}
	entry := s.lookupPublicGitHead(ctx, endpoint)
	if entry.notFound {
		return "", ErrNotPublicGit
	}
	return entry.branch, nil
}

// lookupPublicGitHead is the cached, singleflighted HEAD discovery read:
// ok=true means a public Git repository answered (branch may be "" when empty
// or detached), notFound=true means the host refused access, and neither means
// the host gave no definitive answer (timeout, 5xx, rate limit).
func (s *Service) lookupPublicGitHead(ctx context.Context, endpoint string) cachedPublicCommit {
	return s.memoPublicCommit(ctx, "git-head:"+endpoint, func(ctx context.Context) (cachedPublicCommit, time.Duration) {
		return s.readPublicGitHead(ctx, endpoint), publicCommitCacheTTL
	})
}

// githubPublicAdvertisementURL builds the anonymous smart-HTTP discovery URL
// for a public github.com repository so public-repo checks and Blueprint
// creates do not share api.github.com's 60 req/h/IP anonymous REST budget
// across every workspace (w6/185).
func githubPublicAdvertisementURL(owner, repo string) string {
	return githubAdvertisementURL(defaultGitBaseURL, owner, repo)
}

// githubAdvertisementURL is the discovery URL a clone of owner/repo reads
// from the Git host at base.
func githubAdvertisementURL(base, owner, repo string) string {
	return base + "/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/info/refs?service=git-upload-pack"
}

// readPublicGitHead classifies one advertisement read for
// publicGitDefaultBranch: ok (with the HEAD branch when there is one),
// notFound, or zero when the host gave no definitive answer.
func (s *Service) readPublicGitHead(ctx context.Context, endpoint string) cachedPublicCommit {
	answer, err := s.getPublicGitAdvertisement(ctx, endpoint)
	switch {
	case publicGitRefused(answer, err):
		return cachedPublicCommit{notFound: true}
	case err != nil:
		log.Printf("github: public Git repository check of %s had no answer: %v", endpoint, err)
		return cachedPublicCommit{}
	case answer.advertisement():
		_, target, ok := publicGitHead(answer.body)
		if !ok {
			return cachedPublicCommit{ok: true} // calls itself Git: never refused
		}
		branch, isBranch := strings.CutPrefix(target, "refs/heads/")
		if !isBranch {
			branch = "" // HEAD names no branch to build
		}
		return cachedPublicCommit{ok: true, branch: branch}
	case answer.status == http.StatusOK && dumbPublicGitRefs(answer.body):
		return cachedPublicCommit{ok: true} // dumb HTTP refs (cloneable, no HEAD symref)
	}
	return cachedPublicCommit{} // no answer (5xx, 429, rate-limited 403, etc.)
}

// publicGitRefused reports whether one advertisement read is an answer no
// clone gets past: a host name that does not exist, 401, 403 (unless rate
// limited), 404 or 410, or a 200 that is neither an advertisement nor a
// dumb-HTTP refs listing. A timeout, a reset, a 5xx or a rate limit is no
// answer, never a refusal.
func publicGitRefused(answer publicGitAnswer, err error) bool {
	if err != nil {
		var dns *net.DNSError
		return errors.As(err, &dns) && dns.IsNotFound
	}
	if answer.rateLimited {
		return false
	}
	switch answer.status {
	case http.StatusOK:
		return !answer.advertisement() && !dumbPublicGitRefs(answer.body)
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return true
	}
	return false
}

// dumbPublicGitRefs reports whether body is a dumb-HTTP info/refs listing,
// "<commit>\t<ref>" lines, which a host without smart HTTP serves at the same
// URL and Git still clones from.
func dumbPublicGitRefs(body []byte) bool {
	line, _, _ := bytes.Cut(body, []byte{'\n'})
	hash, name, ok := strings.Cut(string(line), "\t")
	return ok && core.ValidCommitSHA(hash) && strings.HasPrefix(name, "refs/")
}

func publicGitDestination(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || strings.Contains(u.Hostname(), "%") {
		return false
	}
	// Every spelling netutil refuses — a non-public IP literal, a legacy
	// inet_aton form, a single-label or local/internal-suffixed name — is
	// not a destination a clone may be read from or redirected to, least of
	// all one this process's resolver happens not to resolve.
	if netutil.UnsafeOriginHost(u.Hostname()) {
		return false
	}
	if port := u.Port(); port != "" {
		value, err := strconv.Atoi(port)
		if err != nil || value < 1 || value > 65535 {
			return false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return false
	}
	return true
}

// publicGitNonPublicHost reports whether raw parses to a URL naming a host
// no public Git clone may use: netutil.UnsafeOriginHost(host), a non-public
// IP literal or legacy spelling of one, a single-label name, or a local or
// cluster-internal suffix. publicGitDefaultBranch refuses such a host
// outright; the provenance readers keep having no opinion, and simply
// never read it.
func publicGitNonPublicHost(raw string) bool {
	if len(raw) > 4096 {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	return netutil.UnsafeOriginHost(u.Hostname())
}

func publicGitAdvertisementURL(raw string) (string, bool) {
	if len(raw) > 4096 {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || !publicGitDestination(u) || u.RawQuery != "" || u.ForceQuery {
		return "", false
	}
	path := strings.TrimRight(u.Path, "/")
	if path == "" || strings.Contains(path, "\\") {
		return "", false
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	// Preserve escaped path components (and case) rather than using the
	// GitHub-oriented CanonicalRepo, which lowercases repository paths.
	escaped := strings.TrimRight(u.EscapedPath(), "/")
	if strings.HasSuffix(strings.ToLower(escaped), "%2f") {
		return "", false
	}
	u.Scheme = "https"
	u.Host = strings.ToLower(u.Host)
	u.Path, u.RawPath = path+"/info/refs", escaped+"/info/refs"
	u.RawQuery = "service=git-upload-pack"
	return u.String(), true
}

func publicGitRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 3 || !publicGitDestination(req.URL) {
		return errors.New("public Git redirect is not permitted")
	}
	req.Header.Del("Authorization")
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("Cookie")
	return nil
}

// noPublicGitRedirect hands a redirect back as the answer. The web pages of
// gitlab.com and bitbucket.org send a repository they do not show to sign in,
// and that page answers 200.
func noPublicGitRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

// publicGitAnswer is one anonymous advertisement GET: the host's status and
// media type, and for a 200 at most maxPublicGitAdvertisement+1 body bytes.
type publicGitAnswer struct {
	status      int
	media       string
	body        []byte
	rateLimited bool
}

// advertisement reports whether the host answered with an upload-pack
// advertisement, the only answer whose body is parsed as one.
func (a publicGitAnswer) advertisement() bool {
	return a.status == http.StatusOK && a.media == publicGitAdvertisementType
}

// anonymousGitClient is the SSRF-safe anonymous client, or the test seam's,
// with no cookie jar, the public-read timeout and checkRedirect's policy.
func (s *Service) anonymousGitClient(checkRedirect func(*http.Request, []*http.Request) error) *http.Client {
	client := *anonymousPublicGitClient
	if s.publicGitHTTPClient != nil {
		client = *s.publicGitHTTPClient
		client.Timeout = publicCommitResolveTimeout
	}
	client.Jar = nil
	client.CheckRedirect = checkRedirect
	return &client
}

// getPublicGitAdvertisement makes the request a clone's discovery makes,
// anonymously. A non-nil error is a host that gave no complete answer.
func (s *Service) getPublicGitAdvertisement(ctx context.Context, endpoint string) (publicGitAnswer, error) {
	return getGitAdvertisement(ctx, s.anonymousGitClient(publicGitRedirect), endpoint, "")
}

// getGitAdvertisement is one discovery read through client, as the clone's
// x-access-token user when token is set, else anonymously. The caller's
// client must drop the credential on any redirect (publicGitRedirect).
func getGitAdvertisement(ctx context.Context, client *http.Client, endpoint, token string) (publicGitAnswer, error) {
	answer, body, err := openGitAdvertisement(ctx, client, endpoint, token)
	if body != nil {
		defer func() { _ = body.Close() }()
		answer.body, err = io.ReadAll(io.LimitReader(body, maxPublicGitAdvertisement+1))
	}
	return answer, err
}

// openGitAdvertisement makes getGitAdvertisement's request. An
// advertisement's body is returned unread, for the caller to read and close;
// any other answer's is read here and body is nil.
func openGitAdvertisement(ctx context.Context, client *http.Client, endpoint, token string) (answer publicGitAnswer, body io.ReadCloser, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return publicGitAnswer{}, nil, err
	}
	req.Header.Set("Accept", publicGitAdvertisementType)
	if token != "" {
		req.SetBasicAuth("x-access-token", token)
	}
	// No Git-Protocol header requests protocolv0: its advertisement includes
	// refs directly. Protocolv2 would require a second ls-refs operation.
	response, err := client.Do(req)
	if err != nil {
		return publicGitAnswer{}, nil, err
	}
	media, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	answer = publicGitAnswer{status: response.StatusCode, media: media}
	if answer.advertisement() {
		return answer, response.Body, nil
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
		answer.body, err = io.ReadAll(io.LimitReader(response.Body, maxPublicGitAdvertisement+1))
	case http.StatusTooManyRequests:
		answer.rateLimited = true
	case http.StatusForbidden:
		errBody, _ := io.ReadAll(io.LimitReader(response.Body, 4<<10))
		answer.rateLimited = response.Header.Get("X-Ratelimit-Remaining") == "0" ||
			strings.TrimSpace(response.Header.Get("Retry-After")) != "" ||
			rateLimitBody(string(errBody))
	}
	return answer, nil, err
}

func (s *Service) readPublicGitCommit(ctx context.Context, endpoint, ref string) string {
	answer, err := s.getPublicGitAdvertisement(ctx, endpoint)
	if err != nil || !answer.advertisement() {
		return ""
	}
	return advertisedRefCommit(answer.body, ref)
}

// maxBranchScan bounds the bytes a branch lookup reads of one advertisement
// (scanAdvertisedBranches). gitlab-org/gitlab's last branch is 15 MB into its
// 83 MB, behind 115,000 refs/environments/ (2026-12-09).
const maxBranchScan = 32 << 20

// errAdvertisementTooLarge is an advertisement whose branches run past what
// one read gets through: maxBranchScan bytes, or the read's time bound.
var errAdvertisementTooLarge = errors.New("github: git advertisement's branches exceed their size bound")

// errAdvertisementUnreadable is a host's answer that names no branches bex
// can read: a malformed advertisement, or dumb-HTTP refs. The host answered,
// so it is no outage.
var errAdvertisementUnreadable = errors.New("github: git advertisement is not one bex reads")

// advertisedBranchesNamed answers which of names are branches of the
// repository at endpoint, in the order asked, from one discovery read
// (getGitAdvertisement's) as it streams in (w2/m863, w2/092).
// ErrRepoNotFoundOrNoAccess: an answer no clone gets past (publicGitRefused).
// errAdvertisementTooLarge, errAdvertisementUnreadable: as they say. Any other
// error: the host gave no complete answer.
func advertisedBranchesNamed(ctx context.Context, client *http.Client, endpoint, token string, names []string) ([]string, error) {
	answer, body, err := openGitAdvertisement(ctx, client, endpoint, token)
	if body != nil {
		defer func() { _ = body.Close() }()
		return scanAdvertisedBranches(body, names)
	}
	switch {
	case publicGitRefused(answer, err):
		return nil, ErrRepoNotFoundOrNoAccess
	case err != nil:
		return nil, fmt.Errorf("github: git advertisement: %w", err)
	case answer.status == http.StatusOK:
		return nil, errAdvertisementUnreadable
	}
	return nil, fmt.Errorf("github: git advertisement answered status %d", answer.status)
}

// scanAdvertisedBranches answers which of names are branches from an
// upload-pack advertisement, reading it a packet at a time. Git sends the refs
// sorted ("The stream MUST be sorted by name according to the C locale
// ordering", https://git-scm.com/docs/gitprotocol-pack), so every branch
// comes before the first ref that sorts past refs/heads/ and the read stops
// there: GitHub's refs/pull/ and GitLab's refs/merge-requests/ and
// refs/pipelines/ are never read, however many there are. A ref out of that
// order is an advertisement bex does not read.
func scanAdvertisedBranches(body io.Reader, names []string) ([]string, error) {
	in := gitPacketReader{r: bufio.NewReaderSize(body, 64<<10), budget: maxBranchScan}
	header, flush, err := in.next()
	if err != nil {
		return nil, err
	}
	if flush || string(bytes.TrimSuffix(header, []byte{'\n'})) != "# service=git-upload-pack" {
		return nil, errAdvertisementUnreadable
	}
	if _, flush, err = in.next(); err != nil {
		return nil, err
	} else if !flush {
		return nil, errAdvertisementUnreadable
	}
	want := uniqueBranchNames(names)
	matched := []string{}
	previous := ""
	for records := 0; ; records++ {
		payload, flush, err := in.next()
		if err != nil {
			return nil, err
		}
		if flush {
			break
		}
		line := strings.TrimSuffix(string(payload), "\n")
		if records == 0 && line == "version 1" {
			continue
		}
		record, _, _ := strings.Cut(line, "\x00")
		hash, name, ok := strings.Cut(record, " ")
		if !ok || !core.ValidCommitSHA(hash) {
			return nil, errAdvertisementUnreadable
		}
		// HEAD comes first; a peeled tag follows its tag, and an empty
		// repository advertises only capabilities^{}.
		if name == "HEAD" || strings.HasSuffix(name, "^{}") {
			continue
		}
		if name < previous {
			return nil, errAdvertisementUnreadable
		}
		previous = name
		if branch, isBranch := strings.CutPrefix(name, "refs/heads/"); isBranch {
			if slices.Contains(want, branch) {
				matched = append(matched, branch)
			}
		} else if name > "refs/heads/" {
			break
		}
	}
	return branchesAmong(matched, want), nil
}

// gitPacketReader reads pkt-lines from a stream, at most budget bytes of it.
type gitPacketReader struct {
	r      *bufio.Reader
	budget int
	buf    [maxPublicGitPacket]byte
}

// next is the stream's next packet, framed as publicGitPacket frames one: its
// payload, or flush for "0000". errAdvertisementTooLarge: the packet ends
// past the budget. errAdvertisementUnreadable: framing Git never sends. Any
// other error: the stream failed or ended before its last flush.
func (p *gitPacketReader) next() (payload []byte, flush bool, err error) {
	var header [4]byte
	if _, err := io.ReadFull(p.r, header[:]); err != nil {
		return nil, false, gitStreamError(err)
	}
	size, ok := pktLineSize(header[:])
	switch {
	case !ok:
		return nil, false, errAdvertisementUnreadable
	case max(size, 4) > p.budget:
		return nil, false, errAdvertisementTooLarge
	case size == 0:
		p.budget -= 4
		return nil, true, nil
	}
	p.budget -= size
	if _, err := io.ReadFull(p.r, p.buf[:size-4]); err != nil {
		return nil, false, gitStreamError(err)
	}
	return p.buf[:size-4], false, nil
}

// gitStreamError is a read that failed mid-advertisement. The host was
// sending it, so running out of the read's time bound is
// errAdvertisementTooLarge, as running out of maxBranchScan is:
// gitlab-org/gitlab's 15 MB up to its last branch took 2 to 6 s from one
// host (2026-12-09). An advertisement that ends early was cut off, never sent
// that way.
func gitStreamError(err error) error {
	var netErr net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout():
		return fmt.Errorf("%w: %w", errAdvertisementTooLarge, err)
	case errors.Is(err, io.EOF):
		err = io.ErrUnexpectedEOF
	}
	return fmt.Errorf("github: git advertisement: %w", err)
}

// advertisedRefCommit is the commit an upload-pack advertisement names for
// ref, "" when it names none or is malformed. Past the size bound only HEAD's
// branch is readable (oversizedPublicGitHead).
func advertisedRefCommit(data []byte, ref string) string {
	if len(data) > maxPublicGitAdvertisement {
		return oversizedPublicGitHead(data, ref)
	}
	refs, head, ok := parsePublicGitAdvertisement(data)
	if !ok {
		return ""
	}
	return publicGitAdvertisedCommit(refs, head, ref)
}

// publicGitPacket enforces Git's four-hex-digit, length-includes-header framing.
// See https://git-scm.com/docs/http-protocol#_smart_server_response and
// https://git-scm.com/docs/protocol-common#_pkt_line_format .
func publicGitPacket(data []byte) (payload, rest []byte, flush, ok bool) {
	if len(data) < 4 {
		return nil, nil, false, false
	}
	size, ok := pktLineSize(data[:4])
	if !ok || size > len(data) {
		return nil, nil, false, false
	}
	if size == 0 {
		return nil, data[4:], true, true
	}
	return data[4:size], data[size:], false, true
}

// pktLineSize reads a pkt-line's four-hex-digit length, which counts the
// header itself: 0 for a flush, else 4 to maxPublicGitPacket.
func pktLineSize(header []byte) (int, bool) {
	for _, c := range header {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return 0, false
		}
	}
	size, err := strconv.ParseUint(string(header), 16, 16)
	if err != nil || (size != 0 && (size < 4 || size > maxPublicGitPacket)) {
		return 0, false
	}
	return int(size), true
}

func parsePublicGitAdvertisement(data []byte) (map[string]string, string, bool) {
	header, data, flush, ok := publicGitPacket(data)
	if !ok || flush || string(bytes.TrimSuffix(header, []byte{'\n'})) != "# service=git-upload-pack" {
		return nil, "", false
	}
	_, data, flush, ok = publicGitPacket(data)
	if !ok || !flush {
		return nil, "", false
	}
	refs := map[string]string{}
	head := ""
	first := true
	versionSeen := false
	for count := 0; count < maxPublicGitPackets; count++ {
		payload, rest, flush, ok := publicGitPacket(data)
		if !ok {
			return nil, "", false
		}
		data = rest
		if flush {
			return refs, head, len(data) == 0
		}
		line := strings.TrimSuffix(string(payload), "\n")
		if first && line == "version 1" {
			if versionSeen {
				return nil, "", false
			}
			versionSeen = true
			continue
		}
		record, capabilities, hasCaps := strings.Cut(line, "\x00")
		if first != hasCaps {
			return nil, "", false
		}
		hash, name, ok := strings.Cut(record, " ")
		if !ok || !core.ValidCommitSHA(hash) {
			return nil, "", false
		}
		if first {
			for capability := range strings.FieldsSeq(capabilities) {
				if target, ok := strings.CutPrefix(capability, "symref=HEAD:"); ok {
					head = target
				}
			}
		}
		first = false
		if name == "capabilities^{}" && strings.Trim(hash, "0") == "" {
			continue
		}
		plain := strings.TrimSuffix(name, "^{}")
		if plain != name && !strings.HasPrefix(plain, "refs/tags/") {
			return nil, "", false
		}
		if (plain != "HEAD" && !strings.HasPrefix(plain, "refs/")) || !validPublicGitRef(plain) || strings.Trim(hash, "0") == "" {
			return nil, "", false
		}
		hash = strings.ToLower(hash)
		if previous, present := refs[name]; present && previous != hash {
			return nil, "", false
		}
		refs[name] = hash
	}
	return nil, "", false
}

// oversizedPublicGitHead resolves only the default branch of an advertisement
// past the bound: its first record is HEAD, whose symref names the branch.
// gitlab-org/gitlab advertises 82 MB with refs/heads/master 13 MB in, behind
// refs/environments, so a full parse would miss even its default branch.
func oversizedPublicGitHead(data []byte, ref string) string {
	hash, target, _ := publicGitHead(data)
	if hash == "" || target == "" || (ref != "HEAD" && ref != target && "refs/heads/"+ref != target) {
		return ""
	}
	return hash
}

// publicGitHead reads an advertisement's first record, which Git sends as
// HEAD with the capabilities that carry its symref: HEAD's commit and the ref
// it names, "" for either one it does not give. The rest of the refs is never
// needed, so a body of any size answers. ok=false: not an upload-pack
// advertisement at all.
func publicGitHead(data []byte) (hash, target string, ok bool) {
	header, data, flush, ok := publicGitPacket(data)
	if !ok || flush || string(bytes.TrimSuffix(header, []byte{'\n'})) != "# service=git-upload-pack" {
		return "", "", false
	}
	if _, data, flush, ok = publicGitPacket(data); !ok || !flush {
		return "", "", false
	}
	payload, data, flush, ok := publicGitPacket(data)
	if ok && !flush && string(payload) == "version 1\n" {
		payload, _, flush, ok = publicGitPacket(data)
	}
	if !ok || flush {
		return "", "", true
	}
	record, capabilities, _ := strings.Cut(strings.TrimSuffix(string(payload), "\n"), "\x00")
	hash, name, _ := strings.Cut(record, " ")
	if name != "HEAD" || !core.ValidCommitSHA(hash) || strings.Trim(hash, "0") == "" {
		return "", "", true
	}
	for capability := range strings.FieldsSeq(capabilities) {
		if symref, found := strings.CutPrefix(capability, "symref=HEAD:"); found {
			target = symref
		}
	}
	return strings.ToLower(hash), target, true
}

func validPublicGitRef(ref string) bool {
	return ref == "HEAD" || core.ValidCommitSHA(ref) || (len(ref) <= 1024 && core.ValidGitRefName(ref))
}

// Under Git's v0 advertisement contract, an annotated tag MUST have a
// peeled ^{} entry. A tag without one is treated as lightweight; independently
// checking object types would require fetching Git objects or a packfile.
func publicGitAdvertisedCommit(refs map[string]string, head, ref string) string {
	if core.ValidCommitSHA(ref) {
		ref = strings.ToLower(ref)
		// A custom ref can advertise the same tag object as refs/tags/*.
		// Prefer its known peeled target independently of map iteration order.
		for name, hash := range refs {
			if hash == ref && strings.HasPrefix(name, "refs/tags/") && !strings.HasSuffix(name, "^{}") {
				if peeled := refs[name+"^{}"]; peeled != "" {
					return peeled
				}
			}
		}
		for _, hash := range refs {
			if hash == ref {
				return hash
			}
		}
		return ""
	}
	if ref == "HEAD" {
		if hash := refs["HEAD"]; hash != "" {
			return hash
		}
		return refs[head]
	}
	if strings.HasPrefix(ref, "refs/") {
		if hash := refs[ref+"^{}"]; hash != "" && strings.HasPrefix(ref, "refs/tags/") {
			return hash
		}
		return refs[ref]
	}
	if hash := refs["refs/heads/"+ref]; hash != "" {
		return hash
	}
	tag := "refs/tags/" + ref
	if hash := refs[tag+"^{}"]; hash != "" {
		return hash
	}
	return refs[tag]
}
