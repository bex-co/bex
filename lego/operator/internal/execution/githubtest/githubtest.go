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

// Package githubtest serves a fake https://github.com for the clone scripts'
// tests (w41/m12): Git's smart HTTP and the Git LFS batch API behind TLS,
// reached through an HTTPS proxy, so a script's own git and git-lfs ask the
// credential helper for protocol=https and host=github.com exactly as they do
// in a clone pod, and nothing leaves the machine.
package githubtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/cgi"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// LFS is how the fake answers a Git LFS download.
type LFS int

const (
	// Serve answers each object with its download.
	Serve LFS = iota
	// OverQuota answers the batch request as GitHub does for a repository
	// over its LFS data quota (community.render.com thread 21668).
	OverQuota
	// Missing answers each object with GitHub's 404 object error, as a
	// commit whose LFS object never reached the server gets.
	Missing
	// Refused answers the batch request 401 whatever credential it carries.
	Refused
	// Stalled accepts each object's download and never sends a byte.
	Stalled
	// Unreachable closes each object's download connection unanswered.
	Unreachable
)

// SignedQuery is the query of every download link the fake hands out, as a
// signed link's would be: a message that quotes the link quotes it.
const SignedQuery = "X-Amz-Signature=w41m12signedlink"

// Server is a fake github.com.
type Server struct {
	// BatchRequests counts LFS batch requests, answered or refused.
	BatchRequests atomic.Int64

	// token is the password a request must carry as basic auth (the App's
	// x-access-token); "" serves the public.
	token string
	lfs   LFS

	root, caFile string
	proxyAddr    string
	objects      map[string][]byte
	mu           sync.Mutex
	conns        []net.Conn
}

// New starts a fake github.com that serves the repositories Repo adds.
func New(t *testing.T, token string, lfs LFS) *Server {
	t.Helper()
	if _, err := exec.LookPath("git-lfs"); err != nil {
		t.Skip("git-lfs unavailable")
	}
	s := &Server{token: token, lfs: lfs, root: t.TempDir(), objects: map[string][]byte{}}
	cert, caPEM := certificate(t)
	s.caFile = filepath.Join(t.TempDir(), "ca.pem")
	write(t, s.caFile, string(caPEM))
	site := &http.Server{
		Handler:      s,
		TLSNextProto: map[string]func(*http.Server, *tls.Conn, http.Handler){},
		ReadTimeout:  time.Minute,
	}
	tunnels := &listener{conns: make(chan net.Conn), done: make(chan struct{})}
	go func() { _ = site.Serve(tunnels) }()
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{"http/1.1"}}
	proxy := &http.Server{ReadHeaderTimeout: time.Minute, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "the fake github.com is reached through CONNECT", http.StatusMethodNotAllowed)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		s.track(conn)
		if _, err := conn.Write([]byte("HTTP/1.1 200 Connection established\r\n\r\n")); err != nil {
			_ = conn.Close()
			return
		}
		select {
		case tunnels.conns <- tls.Server(conn, tlsConfig):
		case <-tunnels.done:
			_ = conn.Close()
		}
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.proxyAddr = ln.Addr().String()
	go func() { _ = proxy.Serve(ln) }()
	t.Cleanup(func() {
		_ = proxy.Close()
		_ = site.Close()
		tunnels.close()
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, c := range s.conns {
			_ = c.Close()
		}
	})
	return s
}

// Env is what a clone script needs to reach the fake for github.com: the
// proxy, the fake's certificate authority, and a system Git configuration
// holding the clone image's LFS filters (filter.lfs.required, as `git lfs
// install --system` leaves it), with one retry of a failed transfer where
// git-lfs makes eight, so a network fault fails in a second. SSH fails at
// once, so a script that sends LFS to SSH fails instead of leaving the
// machine.
func (s *Server) Env(t *testing.T) []string {
	t.Helper()
	system := filepath.Join(t.TempDir(), "gitconfig")
	write(t, system, "[filter \"lfs\"]\n\tclean = git-lfs clean -- %f\n\tsmudge = git-lfs smudge -- %f\n\tprocess = git-lfs filter-process\n\trequired = true\n"+
		"[lfs \"transfer\"]\n\tmaxretries = 1\n\tmaxretrydelay = 1\n")
	proxy := "http://" + s.proxyAddr
	return []string{
		"HTTPS_PROXY=" + proxy, "https_proxy=" + proxy, "HTTP_PROXY=" + proxy, "http_proxy=" + proxy,
		"ALL_PROXY=", "all_proxy=", "NO_PROXY=", "no_proxy=",
		"GIT_SSL_CAINFO=" + s.caFile, "GIT_CONFIG_SYSTEM=" + system, "GIT_SSH_COMMAND=false",
		"GIT_LFS_SKIP_SMUDGE=", "GIT_TERMINAL_PROMPT=0",
	}
}

// Submodule is a gitlink a fixture commit pins at Path, declared in
// .gitmodules with URL.
type Submodule struct{ Path, URL, Commit string }

// Repo publishes a one-commit repository at https://github.com/<name> on
// branch main: files as they are, lfs (path → content) as Git LFS pointers
// whose objects the fake holds, and the submodules. It returns the commit.
func (s *Server) Repo(t *testing.T, name string, files map[string]string, lfs map[string][]byte, submodules ...Submodule) string {
	t.Helper()
	work := t.TempDir()
	var attributes strings.Builder
	for path, body := range lfs {
		sum := sha256.Sum256(body)
		s.mu.Lock()
		s.objects[hex.EncodeToString(sum[:])] = body
		s.mu.Unlock()
		write(t, filepath.Join(work, path), pointer(body))
		attributes.WriteString("/" + path + " filter=lfs diff=lfs merge=lfs -text\n")
	}
	if attributes.Len() > 0 {
		write(t, filepath.Join(work, ".gitattributes"), attributes.String())
	}
	for path, body := range files {
		write(t, filepath.Join(work, path), body)
	}
	// No system or global configuration: the pointers are committed as they
	// are, whatever filters the machine has.
	run(t, work, "init", "-q", "-b", "main")
	run(t, work, "add", ".")
	// After `add .`, which drops a gitlink absent on disk.
	for _, m := range submodules {
		run(t, work, "config", "--file", ".gitmodules", "submodule."+m.Path+".path", m.Path)
		run(t, work, "config", "--file", ".gitmodules", "submodule."+m.Path+".url", m.URL)
		run(t, work, "update-index", "--add", "--cacheinfo", "160000,"+m.Commit+","+m.Path)
		run(t, work, "add", ".gitmodules")
	}
	run(t, work, "commit", "-q", "-m", "fixture")
	bare := filepath.Join(s.root, filepath.FromSlash(name)+".git")
	run(t, work, "clone", "-q", "--bare", work, bare)
	return run(t, work, "rev-parse", "HEAD")
}

// pointer is the Git LFS pointer of body.
func pointer(body []byte) string {
	sum := sha256.Sum256(body)
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", hex.EncodeToString(sum[:]), len(body))
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if repo, ok := strings.CutSuffix(r.URL.Path, ".git/info/lfs/objects/batch"); ok && r.Method == http.MethodPost {
		s.BatchRequests.Add(1)
		if !s.authorized(w, r) {
			return
		}
		if s.lfs == Refused {
			refuse(w)
			return
		}
		s.batch(w, r, strings.TrimPrefix(repo, "/"))
		return
	}
	if oid, ok := strings.CutPrefix(r.URL.Path, "/media/"); ok {
		s.download(w, r, oid)
		return
	}
	if !s.authorized(w, r) {
		return
	}
	git, err := exec.LookPath("git")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	(&cgi.Handler{
		Path: git, Args: []string{"http-backend"}, Dir: s.root,
		Env: []string{"GIT_PROJECT_ROOT=" + s.root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"},
	}).ServeHTTP(w, r)
}

// authorized answers 401 to a request without the token, as GitHub answers
// one for a private repository.
func (s *Server) authorized(w http.ResponseWriter, r *http.Request) bool {
	if s.token == "" {
		return true
	}
	if _, password, ok := r.BasicAuth(); ok && password == s.token {
		return true
	}
	refuse(w)
	return false
}

func refuse(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
	w.Header().Set("Content-Type", "application/vnd.git-lfs+json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"message":"Requires authentication","documentation_url":"https://docs.github.com"}`))
}

type object struct {
	OID     string         `json:"oid"`
	Size    int64          `json:"size"`
	Actions map[string]any `json:"actions,omitempty"`
	Error   map[string]any `json:"error,omitempty"`
}

func (s *Server) batch(w http.ResponseWriter, r *http.Request, repo string) {
	var req struct {
		Objects []object `json:"objects"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.git-lfs+json")
	if s.lfs == OverQuota {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"This repository is over its data quota. Account responsible for LFS bandwidth should purchase more data packs to restore access.","documentation_url":"https://docs.github.com/lfs"}`))
		return
	}
	answer := make([]object, 0, len(req.Objects))
	for _, o := range req.Objects {
		s.mu.Lock()
		_, held := s.objects[o.OID]
		s.mu.Unlock()
		if s.lfs == Missing || !held {
			o.Error = map[string]any{"code": 404, "message": "Object does not exist on the server"}
		} else {
			o.Actions = map[string]any{"download": map[string]any{
				"href": "https://github.com/media/" + o.OID + "?repo=" + repo + "&" + SignedQuery, "expires_in": 3600,
			}}
		}
		answer = append(answer, o)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"transfer": "basic", "objects": answer})
}

func (s *Server) download(w http.ResponseWriter, r *http.Request, oid string) {
	switch s.lfs {
	case Stalled:
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		return
	case Unreachable:
		if conn, _, err := w.(http.Hijacker).Hijack(); err == nil {
			_ = conn.Close()
		}
		return
	}
	s.mu.Lock()
	body, ok := s.objects[oid]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write(body)
}

func (s *Server) track(c net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns = append(s.conns, c)
}

// listener hands the fake's server each tunnel the proxy opened.
type listener struct {
	conns chan net.Conn
	done  chan struct{}
	once  sync.Once
}

func (l *listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *listener) close() { l.once.Do(func() { close(l.done) }) }

func (l *listener) Close() error { l.close(); return nil }

func (l *listener) Addr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)} }

// certificate is a leaf for github.com and the PEM of the authority that
// signed it.
func certificate(t *testing.T) (tls.Certificate, []byte) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "githubtest CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "github.com"}, DNSNames: []string{"github.com"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: key},
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// run runs a fixture's git in dir, with no configuration but its own.
func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=qa", "GIT_AUTHOR_EMAIL=qa@example.com", "GIT_COMMITTER_NAME=qa", "GIT_COMMITTER_EMAIL=qa@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
