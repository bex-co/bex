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

package sandbox

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// GatewayBrokerCACertPath is the internal :8081 path on bex-ssh-gateway
	// that serves ONLY the public Sandbox Broker CA certificate PEM to bex-api
	// (w2/m535, ADR122 D6).
	GatewayBrokerCACertPath = "/sandbox-broker-ca.crt"

	// SandboxBrokerCACertFile is the standalone public Sandbox Broker CA PEM
	// materialized inside allow-all and allow-list /v1/sandboxes Pods (used by
	// NODE_EXTRA_CA_CERTS).
	SandboxBrokerCACertFile = "/etc/bex/sandbox-broker-ca.crt"

	// SandboxBrokerCABundleFile is the CA bundle materialized inside every
	// /v1/sandboxes Pod: public CAs, and the Sandbox Broker CA in allow-all and
	// allow-list ones. Every CA variable names it but an allow-all or allow-list
	// Pod's NODE_EXTRA_CA_CERTS.
	SandboxBrokerCABundleFile = "/etc/bex/sandbox-broker-ca-bundle.crt"

	// suppliedRootsFile holds the public CAs bex supplies to an image with none
	// of its own, such as debian or ubuntu (w3-routine/310). The execd-installer
	// init container copies it into every sandbox Pod (deploy/opensandbox).
	suppliedRootsFile = "/opt/opensandbox/bex-ca-roots.crt"

	defaultBrokerCACacheTTL = 5 * time.Minute
	maxBrokerCAPEMBytes     = 64 * 1024
)

var defaultBrokerCAHTTPClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// BrokerConfig makes allow-all and allow-list /v1/sandboxes Pods trust the
// Sandbox Broker CA that bex-ssh-gateway's outbound HTTPS credential broker
// signs its leaves with (w2/m535, ADR122 D6). With a zero ProxyURL, or a nil
// BrokerConfig, no Pod gets that CA and each still gets Render's TLS variables
// (Inject).
//
// Only the PUBLIC Sandbox Broker CA certificate ever enters bex-api or a
// sandbox Pod; ValidatePublicBrokerCAPEM rejects any PEM containing a private
// key block.
type BrokerConfig struct {
	// ProxyURL is the cluster-internal HTTP proxy origin for the broker
	// listener (e.g. http://bex-ssh-gateway.bex-system.svc.cluster.local:8086).
	// Only its presence is read: set, it switches the CA wiring on. No sandbox
	// env carries it, since a group sandbox's TCP 443 reaches the broker
	// through Cilium's redirect.
	ProxyURL string
	// CACertPath is an optional path on disk to the public-only Broker CA PEM.
	CACertPath string
	// CACertURL is an optional internal URL on bex-ssh-gateway (:8081) serving
	// the public-only Broker CA PEM.
	CACertURL string
	// CACertPEM is an optional pre-loaded public-only Broker CA PEM (tests).
	CACertPEM []byte
	// HTTP overrides the client used to fetch CACertURL.
	HTTP *http.Client
	// CacheTTL bounds how long a loaded CA PEM is cached before re-reading.
	CacheTTL time.Duration
	// Now overrides the clock for tests.
	Now func() time.Time

	mu        sync.Mutex
	cachedPEM []byte
	cachedAt  time.Time
}

// Enabled reports whether sandbox credential broker Pod wiring is configured.
func (b *BrokerConfig) Enabled() bool {
	return b != nil && strings.TrimSpace(b.ProxyURL) != ""
}

func (b *BrokerConfig) now() time.Time {
	if b != nil && b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

func (b *BrokerConfig) cacheTTL() time.Duration {
	if b != nil && b.CacheTTL > 0 {
		return b.CacheTTL
	}
	return defaultBrokerCACacheTTL
}

// ValidateBrokerProxyURL validates BEX_SANDBOX_BROKER_URL: empty (disabled) or
// a plain http://host:port origin with no userinfo, path, query, or fragment.
func ValidateBrokerProxyURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("BEX_SANDBOX_BROKER_URL: %w", err)
	}
	if u.Scheme != "http" {
		return "", fmt.Errorf("BEX_SANDBOX_BROKER_URL must use http://, got %q", u.Scheme)
	}
	if u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("BEX_SANDBOX_BROKER_URL must be a bare http://host:port origin")
	}
	host := u.Hostname()
	portStr := u.Port()
	if host == "" || portStr == "" {
		return "", errors.New("BEX_SANDBOX_BROKER_URL must include both host and port")
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", fmt.Errorf("BEX_SANDBOX_BROKER_URL port %q is invalid", portStr)
	}
	return "http://" + u.Host, nil
}

// ValidatePublicBrokerCAPEM validates that raw contains ONLY a single valid,
// currently-active X.509 CA CERTIFICATE PEM block and ZERO private-key or
// other PEM blocks. Returns a canonical re-encoded CERTIFICATE PEM.
func ValidatePublicBrokerCAPEM(raw []byte, now time.Time) ([]byte, error) {
	if len(raw) == 0 {
		return nil, errors.New("sandbox broker CA PEM is empty")
	}
	if len(raw) > maxBrokerCAPEMBytes {
		return nil, fmt.Errorf("sandbox broker CA PEM exceeds %d bytes", maxBrokerCAPEMBytes)
	}
	rest := raw
	var certBlock *pem.Block
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			if len(bytes.TrimSpace(rest)) != 0 {
				return nil, errors.New("sandbox broker CA PEM contains trailing non-PEM data")
			}
			break
		}
		if block.Type != "CERTIFICATE" {
			return nil, fmt.Errorf("sandbox broker CA PEM must contain only CERTIFICATE blocks, found %q", block.Type)
		}
		if certBlock != nil {
			return nil, errors.New("sandbox broker CA PEM must contain exactly one CERTIFICATE block")
		}
		certBlock = block
	}
	if certBlock == nil {
		return nil, errors.New("sandbox broker CA PEM contains no CERTIFICATE block")
	}
	cert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse sandbox broker CA certificate: %w", err)
	}
	if !cert.IsCA {
		return nil, errors.New("sandbox broker CA certificate is not a CA (IsCA=false)")
	}
	checkAt := now.UTC()
	if checkAt.Before(cert.NotBefore) || !checkAt.Before(cert.NotAfter) {
		return nil, errors.New("sandbox broker CA certificate is expired or not yet valid")
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}), nil
}

// ResolveCAPEM returns the canonical public Sandbox Broker CA PEM. Caches
// validated results for CacheTTL; on a transient refresh error after a prior
// valid load, returns the still-valid cached PEM rather than disrupting new
// sandboxes.
func (b *BrokerConfig) ResolveCAPEM(ctx context.Context) ([]byte, error) {
	if !b.Enabled() {
		return nil, errors.New("sandbox broker is not configured")
	}
	now := b.now()
	if len(b.CACertPEM) > 0 {
		return ValidatePublicBrokerCAPEM(b.CACertPEM, now)
	}

	b.mu.Lock()
	cached := b.cachedPEM
	fresh := len(cached) > 0 && now.Sub(b.cachedAt) < b.cacheTTL()
	b.mu.Unlock()
	if fresh {
		return bytes.Clone(cached), nil
	}

	var (
		raw []byte
		err error
	)
	switch {
	case strings.TrimSpace(b.CACertPath) != "":
		raw, err = os.ReadFile(b.CACertPath)
	case strings.TrimSpace(b.CACertURL) != "":
		raw, err = b.fetchCAFromURL(ctx, b.CACertURL)
	default:
		return nil, errors.New("sandbox broker CA source is not configured")
	}
	if err == nil {
		var canonical []byte
		canonical, err = ValidatePublicBrokerCAPEM(raw, now)
		if err == nil {
			b.mu.Lock()
			b.cachedPEM = bytes.Clone(canonical)
			b.cachedAt = now
			b.mu.Unlock()
			return canonical, nil
		}
	}
	// If a previously cached CA cert is still valid (not expired), prefer it
	// over failing during a brief gateway restart.
	if len(cached) > 0 {
		if valid, validErr := ValidatePublicBrokerCAPEM(cached, now); validErr == nil {
			log.Printf("sandbox broker: CA refresh failed (%v); reusing cached public CA", err)
			return valid, nil
		}
	}
	return nil, err
}

func (b *BrokerConfig) fetchCAFromURL(ctx context.Context, caURL string) ([]byte, error) {
	httpClient := b.HTTP
	if httpClient == nil {
		httpClient = defaultBrokerCAHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, caURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch sandbox broker CA %s: HTTP %d", caURL, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBrokerCAPEMBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxBrokerCAPEMBytes {
		return nil, fmt.Errorf("fetch sandbox broker CA: response exceeds %d bytes", maxBrokerCAPEMBytes)
	}
	return body, nil
}

// Inject returns the sandbox container entrypoint and env updated with the CA
// bootstrap script and the eight TLS variables Render sets in every sandbox.
//
// Invariants:
//   - Every /v1/sandboxes Pod gets the eight, whatever its network policy and
//     with or without a broker (w3-routine/311). SessionOnly (agent-session)
//     templates pass through unchanged.
//   - Only an allow-all or allow-list Pod gets the public Sandbox Broker CA. A
//     deny-all Pod (zero egress) never meets the broker, so its bundle holds
//     public roots alone, as does every Pod's when ProxyURL is unset or the CA
//     cannot be read.
//   - Sets no proxy variable (w4/m1208, ADR122 D6 item 8): a group sandbox's
//     TCP 443 reaches the broker through Cilium's redirect whatever its client
//     does with HTTPS_PROXY, and Render's sandboxes have none.
//   - The variables sit below user-provided env so explicit caller values win.
//   - Zero credential secret values ever enter env or the entrypoint script.
func (b *BrokerConfig) Inject(ctx context.Context, policy *NetworkPolicy, tmpl Template, userEnv map[string]string) ([]string, map[string]string) {
	if tmpl.SessionOnly {
		return tmpl.Entrypoint, userEnv
	}
	var caPEM []byte
	if b.Enabled() && policy != nil && policy.Default != NetworkPolicyDenyAll {
		var err error
		if caPEM, err = b.ResolveCAPEM(ctx); err != nil {
			log.Printf("sandbox broker: CA unavailable, so this sandbox trusts public roots alone: %v", err)
		}
	}
	merged := tlsEnv(len(caPEM) > 0)
	maps.Copy(merged, userEnv)
	return wrapEntrypointWithBrokerCA(tmpl.Entrypoint, caPEM), merged
}

// tlsEnv returns the TLS variables Render overrides during sandbox boot, with
// no exception for a network policy (render.com/docs/sandboxes-creating § Image
// runtime behavior, read 2026-12-29). They name the bundle, since most of them
// replace a client's roots (w4/859). NODE_EXTRA_CA_CERTS adds to Node's built-in
// roots, so in a brokered sandbox it names the one certificate those lack, the
// broker's. With no broker's certificate it names the bundle, a file that exists.
func tlsEnv(brokered bool) map[string]string {
	nodeExtra := SandboxBrokerCABundleFile
	if brokered {
		nodeExtra = SandboxBrokerCACertFile
	}
	return map[string]string{
		"SSL_CERT_FILE":                    SandboxBrokerCABundleFile,
		"REQUESTS_CA_BUNDLE":               SandboxBrokerCABundleFile,
		"CURL_CA_BUNDLE":                   SandboxBrokerCABundleFile,
		"NODE_EXTRA_CA_CERTS":              nodeExtra,
		"AWS_CA_BUNDLE":                    SandboxBrokerCABundleFile,
		"PIP_CERT":                         SandboxBrokerCABundleFile,
		"DENO_CERT":                        SandboxBrokerCABundleFile,
		"GRPC_DEFAULT_SSL_ROOTS_FILE_PATH": SandboxBrokerCABundleFile,
	}
}

// brokerCABootstrapScript returns an idempotent POSIX sh snippet that writes
// SandboxBrokerCABundleFile, the file the TLS variables name.
//
// The bundle's public CAs are the image's own: its system bundle, else
// certifi's. An image with neither gets suppliedRootsFile, since Render's page
// asks an image for no CA bundle (w3-routine/310). Those are read from the Pod at
// each boot and never saved as the image's: a sandbox restored from a snapshot
// gets its own Pod's, and one that has installed ca-certificates since gets the
// image's from its next resume.
//
// Only the image decides what its python3 runs when asked for certifi, never
// the sandbox's variables: -I ignores Python's own and the user's packages, and
// an empty BASH_ENV covers a python3 that is a bash script, as a version
// manager's is. A certifi that only PYTHONPATH or the user's packages hold is
// not found, and the bundle then holds suppliedRootsFile.
//
// With caPEM, the public Sandbox Broker CA, it also writes that to
// SandboxBrokerCACertFile, adds it to the bundle, and copies the bundle over the
// image's existing system bundle files so tools that ignore SSL_CERT_FILE trust
// both too. It saves the original system bundle first, so resumes and snapshot
// restores never duplicate entries and pick up CA rotations cleanly.
//
// With no caPEM the bundle is the public CAs alone and nothing of the image's
// changes (w3-routine/311). The saved original still comes first, for a sandbox
// restored from the snapshot of one whose system files hold the broker's CA.
//
// A Pod from an execd image before suppliedRootsFile has none. Its image, when
// that has no public CAs either, gets the broker's certificate alone; without a
// broker there is nothing to write, so the script keeps the bundle the sandbox
// already has, and otherwise leaves an empty file for the variables to name.
//
// It needs no program beyond /bin/sh, mkdir and cat, which Render requires of
// every image (render.com/docs/sandboxes-creating § Image requirements, read
// 2026-12-29; w3-routine/m765): a copy is cat into a redirection. A new file
// is written beside its path and moved into place, so a command that starts
// while a resumed sandbox's entrypoint still runs reads the whole bundle its
// suspend kept, never half of the new one. An image without mv gets the file
// written in place.
//
// caPEM MUST be empty or canonical PEM produced by ValidatePublicBrokerCAPEM
// (ASCII base64 + BEGIN/END CERTIFICATE only — never arbitrary untrusted text).
func brokerCABootstrapScript(caPEM []byte) string {
	script := fmt.Sprintf(`(
umask 022
_bex_bundle=%s
_bex_orig=/etc/bex/system-ca-bundle.orig.crt
_bex_roots=%s
_bex_sys_cas="/etc/ssl/certs/ca-certificates.crt /etc/pki/tls/certs/ca-bundle.crt /etc/ssl/cert.pem /etc/ssl/ca-bundle.pem"
_bex_put() {
  if command -v mv >/dev/null 2>&1; then cat >"$1.tmp" && mv -f "$1.tmp" "$1"; else cat >"$1"; fi
}
mkdir -p /etc/bex
_bex_own="$_bex_orig"
if [ ! -s "$_bex_own" ]; then
  for _bex_ca in $_bex_sys_cas; do
    if [ -s "$_bex_ca" ]; then
      _bex_own="$_bex_ca"
      break
    fi
  done
  if [ ! -s "$_bex_own" ] && command -v python3 >/dev/null 2>&1; then
    _bex_own="$(BASH_ENV= python3 -I -c 'import certifi; print(certifi.where())' 2>/dev/null || true)"
  fi
fi
if [ -s "$_bex_own" ]; then _bex_roots="$_bex_own"; fi
`, SandboxBrokerCABundleFile, suppliedRootsFile)
	if len(caPEM) == 0 {
		return script + `if [ -s "$_bex_roots" ]; then
  _bex_put "$_bex_bundle" <"$_bex_roots"
elif [ ! -e "$_bex_bundle" ]; then
  : >"$_bex_bundle"
fi
)`
	}
	return script + fmt.Sprintf(`_bex_cert=%s
_bex_put "$_bex_cert" <<'BEX_SANDBOX_BROKER_CA_EOF'
%s
BEX_SANDBOX_BROKER_CA_EOF
if [ -s "$_bex_own" ] && [ ! -s "$_bex_orig" ]; then _bex_put "$_bex_orig" <"$_bex_own"; fi
{ if [ -s "$_bex_roots" ]; then cat "$_bex_roots"; echo; fi; cat "$_bex_cert"; } | _bex_put "$_bex_bundle"
for _bex_ca in $_bex_sys_cas; do
  if [ -f "$_bex_ca" ] && [ ! -L "$_bex_ca" ] && [ -w "$_bex_ca" ]; then
    cat "$_bex_bundle" >"$_bex_ca"
  fi
done
)`, SandboxBrokerCACertFile, strings.TrimRight(string(caPEM), "\n"))
}

// KeepRunning is how a sandbox's entrypoint ends: with the process that keeps
// the container up until the sandbox is terminated. An image that has sleep
// gets `exec sleep infinity`. Render requires no sleep of an image, only
// /bin/sh, cat, mkdir, mount, pivot_root and umount
// (render.com/docs/sandboxes-creating § Image requirements, read 2026-12-29),
// so an image without it waits on a cat whose input is a pipe the cat itself
// holds open for writing: it never reads the pipe's end and uses no CPU (seen
// on runc and under gVisor, w3-routine/m765).
//
// The shell stays as that cat's parent and hands on the SIGTERM bex's
// bootstrap.sh forwards to the entrypoint, so terminating the sandbox does
// not wait out the Pod's grace period.
const KeepRunning = `if command -v sleep >/dev/null 2>&1; then exec sleep infinity; fi
trap 'kill "$!" 2>/dev/null' TERM
: | cat 0<>/proc/self/fd/0 &
wait "$!"`

func wrapEntrypointWithBrokerCA(entry []string, caPEM []byte) []string {
	bootstrap := brokerCABootstrapScript(caPEM)
	if len(entry) == 0 {
		return []string{"/bin/sh", "-c", bootstrap + "\n" + KeepRunning}
	}
	if len(entry) >= 3 && (entry[0] == "/bin/sh" || entry[0] == "sh") && entry[1] == "-c" {
		out := make([]string, 0, len(entry))
		out = append(out, entry[0], "-c", bootstrap+"\n"+entry[2])
		out = append(out, entry[3:]...)
		return out
	}
	out := make([]string, 0, 4+len(entry))
	out = append(out, "/bin/sh", "-c", bootstrap+"\nexec \"$@\"", "--")
	out = append(out, entry...)
	return out
}
