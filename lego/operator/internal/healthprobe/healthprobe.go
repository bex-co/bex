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

// Package healthprobe is the no-redirect HTTP health check the operator
// projects as an exec probe (w8/m133). Render counts a "2xx or 3xx status code
// within five seconds" as healthy; the kubelet's HTTP prober instead follows
// every same-host redirect (every relative Location) up to ten hops and scores
// the final response, so a health path that answers 302 never became Ready.
// This check makes one request, follows nothing, and scores that response.
package healthprobe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// UserAgent is the User-Agent every HTTP health check sends: Render's own,
// which apps match exactly to keep health checks out of access logs, bot rules
// and tracing (w8-routine/437). Render's docs do not name it; its application
// logs show `"GET /health HTTP/1.1" 200 … "Render/1.0"` for every check.
const UserAgent = "Render/1.0"

// Healthy reports whether an HTTP status is a passing health check: 2xx or 3xx.
func Healthy(status int) bool { return status >= 200 && status < 400 }

// A failed check prints one line in Render's words (w6/m634): "HTTP health
// check failed (timed out after 5 seconds)" and "HTTP health check failed with
// status code <N>" (render.com/docs/troubleshooting-deploys). A check that
// could not connect names the dial error, which carries the "connection
// refused" or "i/o timeout" Render's restart events show, and a TCP check is
// worded the same way. The kubelet puts the line in the pod's Unhealthy event,
// and the operator records it as the App's last health-check result.
const (
	HTTPFailed = "HTTP health check failed"
	TCPFailed  = "TCP health check failed"
	// NoOpenPorts is the any-open-port check finding nothing listening, as
	// Render's port scan words it ("No open ports detected").
	NoOpenPorts = TCPFailed + ": no open ports detected"
)

// StatusFailure is the failure of an HTTP check that answered status.
func StatusFailure(status int) string {
	return fmt.Sprintf("%s with status code %d", HTTPFailed, status)
}

// TimeoutFailure is the failure of a check of kind, HTTPFailed or TCPFailed,
// that had no answer within timeout.
func TimeoutFailure(kind string, timeout time.Duration) string {
	n := strconv.FormatFloat(timeout.Seconds(), 'f', -1, 64)
	unit := "seconds"
	if n == "1" {
		unit = "second"
	}
	return fmt.Sprintf("%s (timed out after %s %s)", kind, n, unit)
}

// requestFailure words an HTTP check that got no answer: any deadline as
// Render's timeout of timeout, anything else as the error under the request
// (the dial's "connect: connection refused"), without the URL.
func requestFailure(err error, timeout time.Duration) error {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &netErr) && netErr.Timeout() {
		return errors.New(TimeoutFailure(HTTPFailed, timeout))
	}
	if urlErr := (*url.Error)(nil); errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return fmt.Errorf("%s: %w", HTTPFailed, err)
}

// parseCheckPath validates an authored HTTP health-check path as an origin-form
// request target rooted at "/" (empty keeps the root "/"). Rejecting malformed
// or scheme-relative inputs fails closed instead of silently probing "/".
func parseCheckPath(path string) (*url.URL, error) {
	if path == "" {
		return nil, nil
	}
	if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") ||
		strings.Contains(path, "#") ||
		strings.ContainsFunc(path, func(r rune) bool { return r <= 0x20 || r == 0x7f || unicode.IsSpace(r) }) {
		return nil, fmt.Errorf("%s: invalid health check path", HTTPFailed)
	}
	rel, err := url.ParseRequestURI(path)
	if err != nil || rel.Scheme != "" || rel.Host != "" || rel.User != nil || rel.Opaque != "" {
		return nil, fmt.Errorf("%s: invalid health check path", HTTPFailed)
	}
	if _, err := url.QueryUnescape(rel.RawQuery); err != nil {
		return nil, fmt.Errorf("%s: invalid health check path", HTTPFailed)
	}
	return rel, nil
}

// Check makes one GET to http://addr:port<path> with Host header host (empty:
// the URL's own), never following a redirect, and returns nil when the status
// is healthy. The request is bounded by timeout, or by ctx when it ends
// sooner; a failure is one line in Render's words, its timeout named as
// timeout.
func Check(ctx context.Context, addr string, port int, path, host string, timeout time.Duration) error {
	rel, err := parseCheckPath(path)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	target := url.URL{Scheme: "http", Host: net.JoinHostPort(addr, strconv.Itoa(port))}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return err
	}
	// The path is passed through as authored, query string included.
	if rel != nil {
		req.URL.Path, req.URL.RawPath, req.URL.RawQuery = rel.Path, rel.RawPath, rel.RawQuery
	}
	if host != "" {
		req.Host = host
	}
	req.Header.Set("User-Agent", UserAgent)
	client := &http.Client{
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return requestFailure(err, timeout)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if !Healthy(resp.StatusCode) {
		return errors.New(StatusFailure(resp.StatusCode))
	}
	return nil
}

// PodAddrs lists this pod's non-loopback unicast addresses, IPv4 first: the
// address the kubelet's HTTP probe would have dialed, so an app that listens
// only on its pod IP, or on all interfaces, is checked exactly as before.
func PodAddrs() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var v4, v6 []string
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok || !ipnet.IP.IsGlobalUnicast() {
			continue
		}
		if ipnet.IP.To4() != nil {
			v4 = append(v4, ipnet.IP.String())
		} else {
			v6 = append(v6, ipnet.IP.String())
		}
	}
	return append(v4, v6...)
}

// Install copies the running executable to dest (mode 0555) through a
// temporary sibling, so a pod restart never leaves a half-written binary where
// the probe is exec'd. The init container runs this against the shared volume.
// It copies each of bex's other helpers that sits beside the executable into
// dest's directory the same way, so a pod that installs the helpers has them
// all where an image volume would mount them (Helpers). Only the probe's own
// copy can fail the install: the probe gates the pod, and the other helpers
// serve nothing it needs to start.
func Install(dest string) error {
	src, err := os.Executable()
	if err != nil {
		return err
	}
	return install(src, dest)
}

// install is Install with the executable it copies named.
func install(src, dest string) error {
	if err := installFile(src, dest); err != nil {
		return err
	}
	for _, name := range Helpers {
		err := installFile(filepath.Join(filepath.Dir(src), name), filepath.Join(filepath.Dir(dest), name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			_, _ = fmt.Fprintf(os.Stderr, "health-probe install: %s: %v\n", name, err)
		}
	}
	return nil
}

// Helpers are the binaries bex's image keeps beside the health probe, in the
// directory a tenant pod mounts at /bex-health: ssh-helper, which serves a
// service's file transfer over SSH (w6/m996, v1alpha1.SSHHelperPath).
var Helpers = []string{"ssh-helper"}

// installFile copies src to dest (mode 0555) through a temporary sibling.
func installFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".install-*")
	if err != nil {
		return err
	}
	// Removing the temporary name after a successful rename is a no-op.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o555); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}
