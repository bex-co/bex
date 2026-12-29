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

package sandboxfiles

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandboxdir"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	files "github.com/bex-co/bex/lego/backend/internal/sandboxfiles"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

type executorFunc func(context.Context, []string, io.Reader, io.Writer) (int, error)

func (f executorFunc) Execute(ctx context.Context, _ apps.SSHInstanceTarget, command []string, _ bool, _ remotecommand.TerminalSizeQueue, stdin io.Reader, stdout, _ io.Writer) (int, error) {
	return f(ctx, command, stdin, stdout)
}

var testSecret = []byte("file-transfer-test-secret")

func serverFor(exec executorFunc) *Server {
	return &Server{Secret: testSecret, Executor: exec,
		Nonces: &sshgateway.NonceGuard{Store: &gatewaytest.FakeStore{}}, TransferTimeout: time.Second}
}

func requestFor(t *testing.T, method string, body []byte) *http.Request {
	t.Helper()
	op := files.OperationUpload
	if method == http.MethodGet {
		op = files.OperationDownload
	}
	token, err := files.Mint(testSecret, files.Claims{Subject: "caller", Workspace: "tea-a", SandboxID: "os-a", Namespace: "tea-a-sandbox",
		Operation: op, Path: "/workspace/file", IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(method, "http://gateway"+files.GatewayPath, bytes.NewReader(body))
	r.Header.Set(files.TicketHeader, token)
	r.Header.Set("Content-Type", "application/octet-stream")
	return r
}

func archive(t *testing.T, headers ...*tar.Header) []byte {
	t.Helper()
	var body bytes.Buffer
	tw := tar.NewWriter(&body)
	for _, h := range headers {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := io.CopyN(tw, zeroReader{}, h.Size); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }

func gzipBytes(t *testing.T, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUploadPublishesOnlyAfterCompleteValidation(t *testing.T) {
	valid := archive(t, &tar.Header{Name: "empty", Typeflag: tar.TypeReg, Mode: 0644})
	badGzip := gzipBytes(t, valid)
	badGzip = badGzip[:len(badGzip)-4]
	// The gzip footer opens with the CRC-32 of everything before it.
	badChecksum := gzipBytes(t, valid)
	badChecksum[len(badChecksum)-8] ^= 0xff
	for _, tc := range []struct {
		name            string
		body            []byte
		media, encoding string
		status          int
	}{
		{"raw", []byte("binary\x00data"), "application/octet-stream", "", 204},
		{"empty raw", nil, "application/octet-stream", "", 204},
		{"directory", valid, "application/x-tar", "", 204},
		{"gzip directory", gzipBytes(t, valid), "application/x-tar", "gzip", 204},
		{"truncated tar boundary", valid[:512], "application/x-tar", "", 400},
		{"truncated gzip footer", badGzip, "application/x-tar", "gzip", 400},
		{"corrupt gzip checksum", badChecksum, "application/x-tar", "gzip", 400},
		{"traversal", archive(t, &tar.Header{Name: "../escape", Typeflag: tar.TypeReg}), "application/x-tar", "", 400},
		// A symlink is kept with its target, as on Render (w32/m380); nothing
		// can be written through it.
		{"symlink", archive(t, &tar.Header{Name: "escape", Typeflag: tar.TypeSymlink, Linkname: "../outside"}), "application/x-tar", "", 204},
		{"child under a symlink", archive(t,
			&tar.Header{Name: "escape", Typeflag: tar.TypeSymlink, Linkname: "/etc"},
			&tar.Header{Name: "escape/passwd", Typeflag: tar.TypeReg}), "application/x-tar", "", 400},
		{"hardlink to an unseen name", archive(t, &tar.Header{Name: "link", Typeflag: tar.TypeLink, Linkname: "file"}), "application/x-tar", "", 400},
		{"fifo", archive(t, &tar.Header{Name: "fifo", Typeflag: tar.TypeFifo}), "application/x-tar", "", 204},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checks, publishes, cleanups := 0, 0, 0
			s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
				switch {
				case input != nil:
					// Model tar's dangerous behavior: even a malformed/truncated
					// input can look like clean EOF to the remote process.
					_, _ = io.Copy(io.Discard, input)
				case scriptOf(cmd) == checkScript:
					checks++
				case scriptOf(cmd) == publishScript:
					publishes++
				default:
					cleanups++
				}
				return 0, nil
			})
			r := requestFor(t, http.MethodPut, tc.body)
			r.Header.Set("Content-Type", tc.media)
			r.Header.Set("Content-Encoding", tc.encoding)
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status = %d: %s", w.Code, w.Body.String())
			}
			if (publishes == 1) != (tc.status == 204) {
				t.Fatalf("published %d times for status %d", publishes, w.Code)
			}
			wantCleanups := 1
			if tc.status == 204 {
				wantCleanups = 0
			}
			if cleanups != wantCleanups || checks != 1 {
				t.Fatalf("cleanup count = %d, destination checks = %d", cleanups, checks)
			}
		})
	}
}

// w8/313: a refused destination is refused before any of the upload is sent.
// The stage exec models the real stall: a remote that exits without reading
// stdin leaves a pods/exec stream that never ends, so reaching it with a
// refused destination would hang until the request's own deadline.
func TestARefusedDestinationAnswersBeforeTheUploadStreams(t *testing.T) {
	for _, tc := range []struct {
		name, media string
		body        []byte
		code        int
		status      int
	}{
		{"file onto a directory", "application/octet-stream", []byte("data"), 73, http.StatusConflict},
		{"directory onto an existing one", "application/x-tar", archive(t, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Size: 1}), 73, http.StatusConflict},
		{"file into a missing parent", "application/octet-stream", []byte("data"), 66, http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var staged, cleaned atomic.Bool
			s := serverFor(func(ctx context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
				switch {
				case scriptOf(cmd) == checkScript:
					return tc.code, nil
				case input != nil:
					staged.Store(true)
					<-ctx.Done()
					return 126, ctx.Err()
				default:
					cleaned.Store(true)
					return 0, nil
				}
			})
			s.TransferTimeout = time.Minute
			r := requestFor(t, http.MethodPut, tc.body)
			r.Header.Set("Content-Type", tc.media)
			w := httptest.NewRecorder()
			done := make(chan struct{})
			go func() { s.Handler().ServeHTTP(w, r); close(done) }()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("a refused upload streamed into the stage exec")
			}
			if w.Code != tc.status || staged.Load() || cleaned.Load() {
				t.Fatalf("answered %d %s (staged %v, cleaned %v), want %d before staging", w.Code, w.Body, staged.Load(), cleaned.Load(), tc.status)
			}
		})
	}
}

func TestRawUploadLengthAndSizeRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		length int64
		status int
	}{
		{"unknown", -1, 411}, {"oversized", files.MaxTransferBytes + 1, 413}, {"short body", 8, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			published := false
			s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
				if input != nil {
					_, _ = io.Copy(io.Discard, input)
				}
				if scriptOf(cmd) == publishScript {
					published = true
				}
				return 0, nil
			})
			r := requestFor(t, http.MethodPut, []byte("short"))
			r.ContentLength = tc.length
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != tc.status || published {
				t.Fatalf("status=%d published=%v: %s", w.Code, published, w.Body.String())
			}
		})
	}
}

// scriptOf is the script that the step cmd runs, or that it gives the pod's
// helper to fall back to.
func scriptOf(cmd []string) string {
	if cmd[2] == sandboxdir.HandToHelper {
		return cmd[6]
	}
	return cmd[2]
}

// positional is step cmd's $n, counted as its script counts them: after the
// starting-directory record's path, which shell puts first.
func positional(cmd []string, n int) string {
	return cmd[slices.Index(cmd, startDirRecord)+n]
}

func TestChunkedEmptyRawUploadMatchesPinnedCLI(t *testing.T) {
	published := false
	s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
		if input != nil {
			if n, err := io.Copy(io.Discard, input); n != 0 || err != nil {
				t.Errorf("empty body = %d bytes, %v", n, err)
			}
		}
		if scriptOf(cmd) == publishScript {
			published = true
			if size := positional(cmd, 6); size != "0" {
				t.Errorf("published length = %q", size)
			}
		}
		return 0, nil
	})
	r := requestFor(t, http.MethodPut, nil)
	r.ContentLength = -1
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	if w.Code != 204 || !published {
		t.Fatalf("status=%d published=%v: %s", w.Code, published, w.Body.String())
	}
}

// w32/041: Render documents two upload content types. Render's TypeScript SDK
// still offers application/gzip, left over from before Render moved
// compression into Content-Encoding, so a caller who picks it is refused before
// the sandbox is touched, and told the documented way to send the same bytes.
func TestAnUploadInAnotherContentTypeIsRefusedWithTheDocumentedForms(t *testing.T) {
	gzippedTar := gzipBytes(t, archive(t, &tar.Header{Name: "a.txt", Typeflag: tar.TypeReg, Mode: 0644, Size: 2}))
	for _, tc := range []struct {
		name, media, encoding string
	}{
		{"gzip, as the TypeScript SDK can send it", "application/gzip", ""},
		{"gzip with a gzip encoding", "application/gzip", "gzip"},
		{"x-gzip", "application/x-gzip", ""},
		{"text", "text/plain; charset=utf-8", ""},
		{"none", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var execs atomic.Int32
			s := serverFor(func(context.Context, []string, io.Reader, io.Writer) (int, error) {
				execs.Add(1)
				return 0, nil
			})
			r := requestFor(t, http.MethodPut, gzippedTar)
			r.Header.Del("Content-Type")
			if tc.media != "" {
				r.Header.Set("Content-Type", tc.media)
			}
			if tc.encoding != "" {
				r.Header.Set("Content-Encoding", tc.encoding)
			}
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			var body struct{ Message string }
			if w.Code != http.StatusUnsupportedMediaType || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Message != errUploadContentType.message {
				t.Fatalf("answered %d %q, want 415 %q", w.Code, w.Body, errUploadContentType.message)
			}
			for _, documented := range []string{"application/octet-stream", "application/x-tar", "Content-Encoding: gzip"} {
				if !strings.Contains(body.Message, documented) {
					t.Fatalf("message %q does not name %s", body.Message, documented)
				}
			}
			if n := execs.Load(); n != 0 {
				t.Fatalf("a refused upload ran %d sandbox commands", n)
			}
		})
	}
}

// w32/045: Render's contract gzips a single file as it does an archive
// (connect-sandbox-files: "For gzip compression, also set Content-Encoding:
// gzip"). The file is stored with its decoded bytes, and it publishes as that
// many, with or without a Content-Length: the gzip trailer proves it whole.
func TestAGzippedFileIsStoredDecoded(t *testing.T) {
	data := []byte("decoded \x00\xff bytes\n")
	for _, chunked := range []bool{false, true} {
		t.Run(fmt.Sprintf("chunked=%t", chunked), func(t *testing.T) {
			var staged bytes.Buffer
			var size string
			s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
				switch {
				case input != nil:
					_, _ = io.Copy(&staged, input)
				case scriptOf(cmd) == publishScript:
					size = positional(cmd, 6)
				}
				return 0, nil
			})
			r := requestFor(t, http.MethodPut, gzipBytes(t, data))
			r.Header.Set("Content-Encoding", "gzip")
			if chunked {
				r.ContentLength = -1
			}
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != http.StatusNoContent || !bytes.Equal(staged.Bytes(), data) || size != strconv.Itoa(len(data)) {
				t.Fatalf("answered %d %s, staged %q, published as %q bytes; want 204, %q as %d bytes", w.Code, w.Body, staged.Bytes(), size, data, len(data))
			}
		})
	}
}

// w32/045: a gzipped file that does not decode whole, or decodes past the
// 256 MiB bound, is refused, and nothing is published. A stage it began is
// removed.
func TestABadGzippedFileIsRefusedAndNotPublished(t *testing.T) {
	data := []byte("binary\x00data")
	truncated := gzipBytes(t, data)
	truncated = truncated[:len(truncated)-4]
	// The trailer is the CRC-32 of the decoded bytes, then their length.
	badChecksum := gzipBytes(t, data)
	badChecksum[len(badChecksum)-8] ^= 0xff
	badLength := gzipBytes(t, data)
	badLength[len(badLength)-1] ^= 0xff
	// 257 gzip members of 1 MiB each: one stream to gunzip, past the bound.
	oversized := bytes.Repeat(gzipBytes(t, make([]byte, 1<<20)), 257)
	for _, tc := range []struct {
		name   string
		body   []byte
		status int
	}{
		{"truncated trailer", truncated, http.StatusBadRequest},
		{"corrupt checksum", badChecksum, http.StatusBadRequest},
		{"wrong length", badLength, http.StatusBadRequest},
		{"not gzip", data, http.StatusBadRequest},
		{"empty", nil, http.StatusBadRequest},
		{"over the bound once decoded", oversized, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var staged, published, cleaned atomic.Bool
			s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
				switch {
				case input != nil:
					// As tar or cat would: a cut stream can look like a clean EOF.
					staged.Store(true)
					_, _ = io.Copy(io.Discard, input)
				case scriptOf(cmd) == publishScript:
					published.Store(true)
				case scriptOf(cmd) != checkScript:
					cleaned.Store(true)
				}
				return 0, nil
			})
			s.TransferTimeout = time.Minute
			r := requestFor(t, http.MethodPut, tc.body)
			r.Header.Set("Content-Encoding", "gzip")
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != tc.status || published.Load() || staged.Load() != cleaned.Load() {
				t.Fatalf("answered %d %s (published %v, staged %v, stage removed %v), want %d and nothing published",
					w.Code, w.Body, published.Load(), staged.Load(), cleaned.Load(), tc.status)
			}
			if tc.status == http.StatusBadRequest && !strings.Contains(w.Body.String(), errBadGzip.Error()) {
				t.Fatalf("answered %s, want it to say %q", w.Body, errBadGzip)
			}
		})
	}
}

// w32/045: gzip is the one encoding Render documents, for either type. Any
// other is refused before the sandbox is touched.
func TestAnUploadInAnotherEncodingIsRefused(t *testing.T) {
	for _, media := range []string{"application/octet-stream", "application/x-tar"} {
		for _, encoding := range []string{"br", "deflate", "zstd"} {
			t.Run(media+"/"+encoding, func(t *testing.T) {
				var execs atomic.Int32
				s := serverFor(func(context.Context, []string, io.Reader, io.Writer) (int, error) {
					execs.Add(1)
					return 0, nil
				})
				r := requestFor(t, http.MethodPut, []byte("data"))
				r.Header.Set("Content-Type", media)
				r.Header.Set("Content-Encoding", encoding)
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, r)
				var body struct{ Message string }
				if w.Code != http.StatusUnsupportedMediaType || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Message != errUploadEncoding.message {
					t.Fatalf("answered %d %q, want 415 %q", w.Code, w.Body, errUploadEncoding.message)
				}
				if n := execs.Load(); n != 0 {
					t.Fatalf("a refused upload ran %d sandbox commands", n)
				}
			})
		}
	}
}

func TestArchiveEntryPolicyAndBudgets(t *testing.T) {
	for _, name := range []string{"/", "/absolute", "a/../b", "../b", "a//b", strings.Repeat("a", files.MaxPathBytes+1), strings.Repeat("d/", files.MaxPathDepth) + "f"} {
		t.Run(name, func(t *testing.T) {
			data := archive(t, &tar.Header{Name: name, Typeflag: tar.TypeDir})
			_, err := copyArchive(io.Discard, bytes.NewReader(data), "tea-a")
			// The refusal names the member, at most maxNamedEntry bytes of it
			// (w8-routine/452).
			named := entryName(name)
			if len(named) > maxNamedEntry {
				named = named[:maxNamedEntry] + "..."
			}
			if want := fmt.Sprintf("%v: unsafe entry: %q", errBadArchive, named); err == nil || err.Error() != want {
				t.Fatalf("copyArchive = %v, want %s", err, want)
			}
		})
	}
	for _, headers := range [][]*tar.Header{
		{{Name: "same", Typeflag: tar.TypeReg}, {Name: "same", Typeflag: tar.TypeReg}},
		{{Name: "missing/child", Typeflag: tar.TypeReg}},
	} {
		if _, err := copyArchive(io.Discard, bytes.NewReader(archive(t, headers...)), "tea-a"); err == nil {
			t.Fatal("duplicate/missing parent accepted")
		}
	}
	var large bytes.Buffer
	tw := tar.NewWriter(&large)
	if err := tw.WriteHeader(&tar.Header{Name: "huge", Typeflag: tar.TypeReg, Size: files.MaxTransferBytes + 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := copyArchive(io.Discard, &large, "tea-a"); err == nil {
		t.Fatal("oversized member accepted")
	}
	if _, err := io.Copy(io.Discard, &boundedReader{reader: strings.NewReader("123456789"), remaining: 8}); !errors.Is(err, errTooLarge) {
		t.Fatalf("byte cap = %v", err)
	}
}

// w8-routine/452: a name with a backslash or a control character, a symlink
// to one and a hard link with one cross the gateway byte for byte in both
// directions, as Render's SDK archives every name under a directory. Before,
// any one of them refused the whole archive: an upload with 400, and a
// download that met it after its first member with an abort that bex-api
// answered as 503.
func TestNamesWithBackslashesAndControlCharactersCrossTheGateway(t *testing.T) {
	headers := []*tar.Header{
		{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755},
		{Name: "./plain.txt", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2},
	}
	want := []member{{"plain.txt", tar.TypeReg, "", "\x00\x00"}}
	for _, name := range []string{"a\\b", "t\tx.txt", "n\nl", "esc\x1b[31m", "del\x7f", "c1\u0085"} {
		headers = append(headers, &tar.Header{Name: "./" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: 1})
		want = append(want, member{name, tar.TypeReg, "", "\x00"})
	}
	headers = append(headers,
		&tar.Header{Name: "./dir\\with\ttab/", Typeflag: tar.TypeDir, Mode: 0o755},
		&tar.Header{Name: "./dir\\with\ttab/in\\side", Typeflag: tar.TypeReg, Mode: 0o644, Size: 1},
		&tar.Header{Name: "./link", Typeflag: tar.TypeSymlink, Linkname: "t\tx.txt"},
		&tar.Header{Name: "./hard\\link", Typeflag: tar.TypeLink, Linkname: "./a\\b"})
	want = append(want,
		member{"dir\\with\ttab", tar.TypeDir, "", ""},
		member{"dir\\with\ttab/in\\side", tar.TypeReg, "", "\x00"},
		member{"link", tar.TypeSymlink, "t\tx.txt", ""},
		member{"hard\\link", tar.TypeLink, "a\\b", ""})
	sandboxTar := archive(t, headers...)

	t.Run("download", func(t *testing.T) {
		s := serverFor(func(_ context.Context, _ []string, _ io.Reader, out io.Writer) (int, error) {
			_, _ = io.WriteString(out, "directory\n")
			_, err := out.Write(sandboxTar)
			return 0, err
		})
		// A real server: a stream cut after its first member must read as a
		// failed body, as the client sees it.
		srv := httptest.NewServer(s.Handler())
		defer srv.Close()
		req := requestFor(t, http.MethodGet, nil)
		req.RequestURI = ""
		req.URL.Scheme, req.URL.Host = "http", strings.TrimPrefix(srv.URL, "http://")
		client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
		defer client.CloseIdleConnections()
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("download = %d %s", resp.StatusCode, body)
		}
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(gz)
		if err != nil {
			t.Fatalf("download ended after %d bytes: %v", len(got), err)
		}
		equalMembers(t, members(t, got), want...)
	})
	t.Run("upload", func(t *testing.T) {
		var staged bytes.Buffer
		published := false
		s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
			switch {
			case input != nil:
				_, err := io.Copy(&staged, input)
				return 0, err
			case scriptOf(cmd) == publishScript:
				published = true
			}
			return 0, nil
		})
		r := requestFor(t, http.MethodPut, sandboxTar)
		r.Header.Set("Content-Type", "application/x-tar")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != http.StatusNoContent || !published {
			t.Fatalf("upload = %d %s (published %v)", w.Code, w.Body, published)
		}
		equalMembers(t, members(t, staged.Bytes()), want...)
	})
}

// streamArchive is a tar stream of the headers next yields, until it yields
// nil. The test's end stops it.
func streamArchive(t *testing.T, next func(i int) *tar.Header) io.Reader {
	t.Helper()
	r, w := io.Pipe()
	go func() {
		buffered := bufio.NewWriterSize(w, 64<<10)
		tw := tar.NewWriter(buffered)
		for i := 0; ; i++ {
			h := next(i)
			if h == nil {
				break
			}
			if err := tw.WriteHeader(h); err != nil {
				_ = w.CloseWithError(err)
				return
			}
		}
		err := tw.Close()
		if err == nil {
			err = buffered.Flush()
		}
		_ = w.CloseWithError(err)
	}()
	t.Cleanup(func() { _ = r.Close() })
	return bufio.NewReaderSize(r, 64<<10)
}

// The old 10,000-entry cap counted links and skipped entries too (w32/023).
func TestManyLinksAndSkippedEntriesAreCopied(t *testing.T) {
	const n = 25_000
	src := streamArchive(t, func(i int) *tar.Header {
		switch {
		case i == 0:
			return &tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o755}
		case i == 1:
			return &tar.Header{Name: "d/", Typeflag: tar.TypeDir, Mode: 0o755}
		case i > n+1:
			return nil
		}
		name := fmt.Sprintf("d/e%d", i)
		switch (i - 2) % 4 {
		case 0:
			return &tar.Header{Name: name, Typeflag: tar.TypeReg, Mode: 0o644}
		case 1:
			return &tar.Header{Name: name, Typeflag: tar.TypeSymlink, Linkname: "e2"}
		case 2:
			return &tar.Header{Name: name, Typeflag: tar.TypeLink, Linkname: fmt.Sprintf("d/e%d", i-2)}
		default:
			return &tar.Header{Name: name, Typeflag: tar.TypeFifo}
		}
	})
	var out bytes.Buffer
	if _, err := copyArchive(&out, src, "tea-a"); err != nil {
		t.Fatal(err)
	}
	counts := map[byte]int{}
	for _, m := range members(t, out.Bytes()) {
		counts[m.typeflag]++
	}
	if want := map[byte]int{tar.TypeDir: 1, tar.TypeReg: n / 4, tar.TypeSymlink: n / 4, tar.TypeLink: n / 4}; !maps.Equal(counts, want) {
		t.Fatalf("copied %v, want %v (FIFOs skipped)", counts, want)
	}
}

type countingWriter struct{ n int64 }

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += int64(len(p))
	return len(p), nil
}

// The byte bound is the only bound on an archive's size: a stream of empty
// files runs until its 256 MiB, past half a million entries (w32/023).
func TestTheByteBoundIsAnArchivesOnlySizeLimit(t *testing.T) {
	src := streamArchive(t, func(i int) *tar.Header {
		return &tar.Header{Name: fmt.Sprintf("e%d", i), Typeflag: tar.TypeReg, Mode: 0o644}
	})
	var out countingWriter
	if _, err := copyArchive(&out, src, "tea-a"); !errors.Is(err, errTooLarge) {
		t.Fatalf("copyArchive = %v, want %v", err, errTooLarge)
	}
	if out.n != files.MaxTransferBytes {
		t.Fatalf("copied %d bytes before the refusal, want %d", out.n, files.MaxTransferBytes)
	}
}

// heldBy is what workspace's indexes hold of b.
func (b *indexBudget) heldBy(workspace string) int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.held[workspace]
}

// withIndexBudget gives the archives the test copies an index budget of
// their own: total bytes, at most share of them per workspace.
func withIndexBudget(t *testing.T, total, share int64) {
	t.Helper()
	saved := archiveIndexMemory
	archiveIndexMemory = newIndexBudget(total, share)
	t.Cleanup(func() { archiveIndexMemory = saved })
}

// holdIndex pipes entries empty files into an archive of workspace's and
// leaves it open, so its index keeps what it charged until finish ends it.
// The pipe hands over a header only once copyArchive has finished the one
// before, so on return every entry but perhaps the last is charged. A count
// one past a chunk's worth of entries would leave the last chunk unsettled.
func holdIndex(t *testing.T, workspace string, entries int) (finish func() error) {
	t.Helper()
	r, w := io.Pipe()
	t.Cleanup(func() { _ = w.CloseWithError(errors.New("the test ended")) })
	done := make(chan error, 1)
	go func() {
		_, err := copyArchive(io.Discard, r, workspace)
		_ = r.CloseWithError(err)
		done <- err
	}()
	tw := tar.NewWriter(w)
	for i := range entries {
		if err := tw.WriteHeader(&tar.Header{Name: fmt.Sprintf("e%d", i), Typeflag: tar.TypeReg, Mode: 0o644}); err != nil {
			t.Fatalf("holding %s's index at entry %d: %v", workspace, i, err)
		}
	}
	return func() error {
		if err := tw.Close(); err != nil {
			return err
		}
		_ = w.Close()
		return <-done
	}
}

// wantTransfersRefused checks that a download of one and an upload of it,
// both requestFor's workspace's, each answer 503 with want's message.
func wantTransfersRefused(t *testing.T, metrics *sshgateway.Metrics, one []byte, want *statusError) {
	t.Helper()
	down := serverFor(func(_ context.Context, _ []string, _ io.Reader, out io.Writer) (int, error) {
		_, _ = io.WriteString(out, "directory\n")
		_, _ = out.Write(one)
		return 0, nil
	})
	up := serverFor(func(_ context.Context, _ []string, input io.Reader, _ io.Writer) (int, error) {
		if input != nil {
			_, _ = io.Copy(io.Discard, input)
		}
		return 0, nil
	})
	upload := requestFor(t, http.MethodPut, one)
	upload.Header.Set("Content-Type", "application/x-tar")
	for _, tc := range []struct {
		name string
		s    *Server
		r    *http.Request
	}{{"download", down, requestFor(t, http.MethodGet, nil)}, {"upload", up, upload}} {
		tc.s.Metrics = metrics
		rec := httptest.NewRecorder()
		tc.s.Handler().ServeHTTP(rec, tc.r)
		if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), want.message) {
			t.Fatalf("a %s = %d %s, want 503 %q", tc.name, rec.Code, rec.Body, want.message)
		}
	}
}

// Every archive in the process draws on one index budget (w32/025): while one
// holds it all, another workspace's is refused as retryable, and the budget
// returns whole when the first ends.
func TestArchiveIndexesShareOneBudget(t *testing.T) {
	withIndexBudget(t, 2*indexReserveChunk, 2*indexReserveChunk)
	// One entry past a chunk reserves the second chunk, and the extra entry
	// proves that reservation was made.
	finish := holdIndex(t, "tea-b", indexReserveChunk/indexEntryCost+2)
	one := archive(t, &tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644})
	_, err := copyArchive(io.Discard, bytes.NewReader(one), "tea-a")
	if !errors.Is(err, errGatewayBusy) {
		t.Fatalf("a second archive while the budget is held = %v, want %v", err, errGatewayBusy)
	}
	reg := prometheus.NewRegistry()
	wantTransfersRefused(t, sshgateway.NewMetrics(reg), one, errGatewayBusy)
	if got := gatewaytest.MetricValue(t, reg, "bex_ssh_gateway_limit_rejections_total", map[string]string{"scope": "archive_index_memory"}); got != 2 {
		t.Errorf("refusals counted for the gateway's budget = %v, want 2", got)
	}
	if err := finish(); err != nil {
		t.Fatalf("the archive holding the budget: %v", err)
	}
	if err := archiveIndexMemory.take("tea-b", 2*indexReserveChunk); err != nil {
		t.Fatalf("the finished archive did not return its budget: %v", err)
	}
	archiveIndexMemory.give("tea-b", 2*indexReserveChunk)
	if _, err := copyArchive(io.Discard, bytes.NewReader(one), "tea-a"); err != nil {
		t.Fatalf("an archive after the budget returned: %v", err)
	}
}

// One workspace's archives hold at most its share of the budget (w32/030):
// while two of its slow archives hold the whole share, another workspace's
// 25,000-entry tree still copies on the same process, and the first
// workspace's next archive, upload or download is refused.
func TestOneWorkspaceHoldsAtMostItsShareOfTheIndexBudget(t *testing.T) {
	withIndexBudget(t, archiveIndexBudget, workspaceIndexShare)
	half := int(workspaceIndexShare / 2 / indexEntryCost)
	finishes := []func() error{holdIndex(t, "tea-a", half), holdIndex(t, "tea-a", half)}

	src := streamArchive(t, func(i int) *tar.Header {
		if i == 25_000 {
			return nil
		}
		return &tar.Header{Name: fmt.Sprintf("e%d", i), Typeflag: tar.TypeReg, Mode: 0o644}
	})
	if _, err := copyArchive(io.Discard, src, "tea-b"); err != nil {
		t.Fatalf("another workspace's 25,000-entry archive while tea-a holds its share: %v", err)
	}
	one := archive(t, &tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644})
	if _, err := copyArchive(io.Discard, bytes.NewReader(one), "tea-a"); !errors.Is(err, errWorkspaceBusy) {
		t.Fatalf("a third archive of the workspace holding its share = %v, want %v", err, errWorkspaceBusy)
	}
	reg := prometheus.NewRegistry()
	wantTransfersRefused(t, sshgateway.NewMetrics(reg), one, errWorkspaceBusy)
	if got := gatewaytest.MetricValue(t, reg, "bex_ssh_gateway_limit_rejections_total", map[string]string{"scope": "archive_index_workspace"}); got != 2 {
		t.Errorf("refusals counted for the workspace's share = %v, want 2", got)
	}
	for _, finish := range finishes {
		if err := finish(); err != nil {
			t.Fatalf("an archive holding tea-a's share: %v", err)
		}
	}
	if _, err := copyArchive(io.Discard, bytes.NewReader(one), "tea-a"); err != nil {
		t.Fatalf("an archive of tea-a after its holders ended: %v", err)
	}
}

// The share is no routine cap (w32/030): the most entries the byte bound
// admits, each a symlink so that the kept targets fill too, index about
// 40 MiB, and that lone worst-case archive still copies on an idle process.
func TestALoneWorstCaseArchiveFitsAWorkspacesShare(t *testing.T) {
	withIndexBudget(t, archiveIndexBudget, workspaceIndexShare)
	// Each entry is one header block; the end marker takes two.
	entries := int((files.MaxTransferBytes - 1024) / 512)
	var held int64
	src := streamArchive(t, func(i int) *tar.Header {
		if i == entries {
			// Read before the end marker is written, so the index still holds
			// every entry but the few the pipe's buffers carry.
			held = archiveIndexMemory.heldBy("tea-a")
			return nil
		}
		return &tar.Header{Name: fmt.Sprintf("e%d", i), Typeflag: tar.TypeSymlink, Linkname: "t"}
	})
	var out countingWriter
	if _, err := copyArchive(&out, src, "tea-a"); err != nil {
		t.Fatalf("a lone archive of %d entries: %v", entries, err)
	}
	if out.n != files.MaxTransferBytes {
		t.Fatalf("copied %d bytes, want %d", out.n, files.MaxTransferBytes)
	}
	t.Logf("the index held %d KiB of a %d KiB share", held>>10, workspaceIndexShare>>10)
	if held < 39<<20 {
		t.Fatalf("the index held only %d KiB: the archive is not the worst case", held>>10)
	}
}

// The budget bounds memory only if an index charges at least the heap it
// holds (w32/025). That depends on Go's map layout and allocation size
// classes, so the live heap is read here rather than trusted to the measured
// constants: an archive is refused before its index holds more than the
// budget, for plain names and for kept symlink targets alike.
func TestAnArchiveIsRefusedBeforeItsIndexHoldsMoreThanTheBudget(t *testing.T) {
	const budget = 4 << 20
	// slack covers what an archive holds besides its index: the copy buffer,
	// the tar reader and writer, the index's empty maps.
	const slack = 256 << 10
	// A 3,457-byte copy takes a 4,096-byte allocation, the most rounding
	// below files.MaxPathBytes.
	worstRounded := strings.Repeat("t", 3457)
	live := func() int64 {
		var m runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&m)
		return int64(m.HeapAlloc)
	}
	for _, tc := range []struct {
		name  string
		every int // entries between heap reads
		entry func(i int) *tar.Header
	}{
		{"names", 1024, func(i int) *tar.Header {
			return &tar.Header{Name: fmt.Sprintf("e%d", i), Typeflag: tar.TypeReg, Mode: 0o644}
		}},
		{"symlink targets", 8, func(i int) *tar.Header {
			return &tar.Header{Name: fmt.Sprintf("s%d", i), Typeflag: tar.TypeSymlink, Linkname: worstRounded}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A lone archive meets its workspace's share and the total at
			// once, and the share answers.
			withIndexBudget(t, budget, budget)
			base := live()
			r, w := io.Pipe()
			done := make(chan error, 1)
			go func() {
				_, err := copyArchive(io.Discard, r, "tea-a")
				_ = r.CloseWithError(err)
				done <- err
			}()
			tw := tar.NewWriter(w)
			var peak int64
			// The pipe hands over a header only once copyArchive has
			// finished the one before, so each read sees every earlier entry
			// indexed.
			for i := 0; tw.WriteHeader(tc.entry(i)) == nil; i++ {
				if i%tc.every == 0 {
					peak = max(peak, live()-base)
				}
			}
			if err := <-done; !errors.Is(err, errWorkspaceBusy) {
				t.Fatalf("copyArchive = %v, want %v", err, errWorkspaceBusy)
			}
			t.Logf("peak index heap %d KiB of a %d KiB budget", peak>>10, budget>>10)
			if peak > budget+slack {
				t.Fatalf("the index held %d bytes before the refusal, past the %d-byte budget", peak, budget)
			}
			if peak < budget/2 {
				t.Fatalf("the index held only %d bytes before the refusal: it was refused long before the budget", peak)
			}
		})
	}
}

// Symlink targets are the tenant's bytes, so an archive keeps a bounded
// amount of them; only a hard link to a symlink past that is refused.
func TestAHardLinkToASymlinkPastTheKeptTargetsIsRefused(t *testing.T) {
	target := strings.Repeat("t", files.MaxPathBytes)
	kept := maxKeptSymlinkTargets / keptSymlinkCost(target)
	var out bytes.Buffer
	_, err := copyArchive(&out, streamArchive(t, func(i int) *tar.Header {
		switch {
		case i <= kept:
			return &tar.Header{Name: fmt.Sprintf("s%d", i), Typeflag: tar.TypeSymlink, Linkname: target}
		case i == kept+1:
			return &tar.Header{Name: "to-the-last-kept", Typeflag: tar.TypeLink, Linkname: fmt.Sprintf("s%d", kept-1)}
		case i == kept+2:
			return &tar.Header{Name: "to-the-first-dropped", Typeflag: tar.TypeLink, Linkname: fmt.Sprintf("s%d", kept)}
		}
		return nil
	}), "tea-a")
	if !errors.Is(err, errBadArchive) || !strings.Contains(err.Error(), "too many symlink targets") {
		t.Fatalf("a hard link to a symlink past the kept targets = %v, want %v", err, errBadArchive)
	}
	if !bytes.Contains(out.Bytes(), []byte("to-the-last-kept")) {
		t.Fatal("the hard link to the last kept symlink was not copied")
	}
}

func TestDownloadGzipFinalizesOnlyAfterExecutorSuccess(t *testing.T) {
	validTar := archive(t, &tar.Header{Name: "empty", Typeflag: tar.TypeReg})
	for _, tc := range []struct {
		name, marker string
		body         []byte
	}{
		{"binary", "file\n", []byte("\x00\xffhello")}, {"empty", "file\n", nil}, {"directory", "directory\n", validTar},
	} {
		for _, exitCode := range []int{0, 7} {
			t.Run(tc.name+"/"+string(rune('0'+exitCode)), func(t *testing.T) {
				s := serverFor(func(_ context.Context, _ []string, _ io.Reader, out io.Writer) (int, error) {
					_, _ = io.WriteString(out, tc.marker)
					_, _ = out.Write(tc.body)
					return exitCode, nil // Failure occurs AFTER every artifact byte.
				})
				srv := httptest.NewServer(s.Handler())
				defer srv.Close()
				req := requestFor(t, http.MethodGet, nil)
				req.RequestURI = ""
				req.URL.Scheme, req.URL.Host = "http", strings.TrimPrefix(srv.URL, "http://")
				client := &http.Client{Transport: &http.Transport{DisableCompression: true}}
				defer client.CloseIdleConnections()
				resp, err := client.Do(req)
				if err != nil {
					if exitCode == 0 {
						t.Fatal(err)
					}
					return
				}
				defer resp.Body.Close()
				gz, err := gzip.NewReader(resp.Body)
				if err != nil {
					if exitCode == 0 {
						t.Fatal(err)
					}
					return
				}
				defer gz.Close()
				body, err := io.ReadAll(gz)
				if exitCode != 0 {
					if err == nil {
						t.Fatal("late executor failure looked like a complete file")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if tc.marker == "file\n" && !bytes.Equal(body, tc.body) {
					t.Fatalf("download = %q", body)
				}
				if tc.marker == "directory\n" {
					if _, err := tar.NewReader(bytes.NewReader(body)).Next(); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestFileGatewayRequiresDurableReplayGuard(t *testing.T) {
	store := &gatewaytest.FakeStore{}
	exec := executorFunc(func(context.Context, []string, io.Reader, io.Writer) (int, error) { return 66, nil })
	first, second := serverFor(exec), serverFor(exec)
	first.Nonces.Store, second.Nonces.Store = store, store
	r := requestFor(t, http.MethodGet, nil)
	for i, s := range []*Server{first, second} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r.Clone(context.Background()))
		want := 404
		if i == 1 {
			want = 409
		}
		if w.Code != want {
			t.Fatalf("replica %d status = %d: %s", i, w.Code, w.Body.String())
		}
	}
	missing := serverFor(exec)
	missing.Nonces.Store = nil
	w := httptest.NewRecorder()
	missing.Handler().ServeHTTP(w, requestFor(t, http.MethodGet, nil))
	if w.Code != 503 {
		t.Fatalf("without durable store status = %d", w.Code)
	}
}

type revalidatorFunc func(context.Context, files.Claims) error

func (f revalidatorFunc) RevalidateFiles(ctx context.Context, claims files.Claims) error {
	return f(ctx, claims)
}

func TestUploadRevocationStopsBodyAndDoesNotPublish(t *testing.T) {
	var calls atomic.Int32
	var published atomic.Bool
	stopped := make(chan struct{})
	s := serverFor(func(ctx context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
		if input != nil {
			_, _ = io.Copy(io.Discard, input)
			close(stopped)
			return 0, ctx.Err()
		}
		if scriptOf(cmd) == publishScript {
			published.Store(true)
		}
		return 0, nil
	})
	s.RevalidateInterval = time.Millisecond
	s.Revalidator = revalidatorFunc(func(context.Context, files.Claims) error {
		if calls.Add(1) > 1 {
			return errors.New("revoked")
		}
		return nil
	})
	r := requestFor(t, http.MethodPut, nil)
	pr, pw := io.Pipe()
	defer pw.Close()
	r.Body, r.ContentLength = pr, 100
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	select {
	case <-stopped:
	default:
		t.Fatal("executor survived revoked transfer")
	}
	if published.Load() {
		t.Fatal("revoked transfer published")
	}
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), errRevoked.message) {
		t.Fatalf("revoked upload answered %d %q, want 403 %q as the exec stream answers a revocation", w.Code, w.Body, errRevoked.message)
	}
}

// TestDownloadRevocationAnswersForbidden (w5/139): a download revoked before
// its first byte answered the 503 of an outage. It answers 403 and counts the
// session revoked, as a revoked upload and the exec stream do, and one revoked
// after its first byte is aborted and still counted. A transfer that runs out
// its time, or whose client leaves, while a watchdog check is in flight is
// neither: that check fails only because its own context ended.
func TestDownloadRevocationAnswersForbidden(t *testing.T) {
	refuseLater := func(calls *atomic.Int32) revalidatorFunc {
		return func(context.Context, files.Claims) error {
			if calls.Add(1) > 1 {
				return errors.New("revoked")
			}
			return nil
		}
	}
	inFlight := func(calls *atomic.Int32) revalidatorFunc {
		return func(ctx context.Context, _ files.Claims) error {
			if calls.Add(1) == 1 {
				return nil
			}
			<-ctx.Done()
			return ctx.Err()
		}
	}
	untilDone := func(ctx context.Context, _ []string, _ io.Reader, _ io.Writer) (int, error) {
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond) // the exec stream's teardown
		return 0, ctx.Err()
	}
	streaming := func(ctx context.Context, _ []string, _ io.Reader, out io.Writer) (int, error) {
		_, _ = out.Write([]byte("file\nsome bytes"))
		<-ctx.Done()
		return 0, ctx.Err()
	}
	for name, tc := range map[string]struct {
		exec        executorFunc
		revalidator func(*atomic.Int32) revalidatorFunc
		timeout     time.Duration
		leave       bool // the client goes away
		want        int  // 0: the response was aborted; -1: anything but 403
		revoked     float64
	}{
		"revoked before its first byte": {exec: untilDone, revalidator: refuseLater, timeout: 10 * time.Second, want: http.StatusForbidden, revoked: 1},
		"revoked while streaming":       {exec: streaming, revalidator: refuseLater, timeout: 10 * time.Second, revoked: 1},
		"timed out mid-check":           {exec: untilDone, revalidator: inFlight, timeout: 50 * time.Millisecond, want: http.StatusGatewayTimeout},
		"left by its client mid-check":  {exec: untilDone, revalidator: inFlight, timeout: 10 * time.Second, leave: true, want: -1},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			reg := prometheus.NewRegistry()
			s := serverFor(tc.exec)
			s.Metrics = sshgateway.NewMetrics(reg)
			s.TransferTimeout = tc.timeout
			s.RevalidateInterval = 5 * time.Millisecond
			s.Revalidator = tc.revalidator(&calls)
			r := requestFor(t, http.MethodGet, nil)
			if tc.leave {
				ctx, cancel := context.WithCancel(r.Context())
				time.AfterFunc(30*time.Millisecond, cancel)
				r = r.WithContext(ctx)
			}
			w := httptest.NewRecorder()
			aborted := func() (aborted bool) {
				defer func() { aborted = recover() == http.ErrAbortHandler }()
				s.Handler().ServeHTTP(w, r)
				return false
			}()
			switch {
			case tc.want == 0 && !aborted:
				t.Errorf("download answered %d, want it aborted", w.Code)
			case tc.want < 0 && w.Code == http.StatusForbidden:
				t.Error("download answered 403, but nothing revoked it")
			case tc.want > 0 && w.Code != tc.want:
				t.Errorf("download answered %d %q, want %d", w.Code, w.Body, tc.want)
			}
			if got := gatewaytest.MetricValue(t, reg, "bex_ssh_gateway_sessions_total", map[string]string{"result": "revoked"}); got != tc.revoked {
				t.Errorf("sessions counted revoked = %v, want %v", got, tc.revoked)
			}
		})
	}
}

// TestAnExecutorFailureAnswersWithoutItsText (w5/131): the endpoint wrote an
// executor's error to the client, and a Kubernetes exec error names the API
// server, the pod and the node. One wrapping io.ErrUnexpectedEOF or a deadline
// was even answered as the client's bad upload (400) or a timeout (504). An
// executor's failure now answers the fixed 503 sentence and its cause is
// logged, as is any other unclassified failure's, such as a failed read of the
// upload. A terminated target still answers its own 404.
func TestAnExecutorFailureAnswersWithoutItsText(t *testing.T) {
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })
	answers := func(t *testing.T, s *Server, r *http.Request, status int, body, logged string) {
		t.Helper()
		logs.Reset()
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if w.Code != status || w.Body.String() != body {
			t.Fatalf("answered %d %q, want %d %q", w.Code, w.Body.String(), status, body)
		}
		if logged != "" && !strings.Contains(logs.String(), logged) {
			t.Fatalf("the cause was not logged: %q", logs.String())
		}
	}
	const failed = `{"error":"sandbox file operation failed","id":"unavailable","message":"sandbox file operation failed"}` + "\n"
	const execURL = "https://10.96.0.1:443/api/v1/namespaces/tea-a-sandbox/pods/os-a/exec"
	for name, tc := range map[string]struct {
		err          error
		status       int
		body, logged string
	}{
		"dropped stream":    {&url.Error{Op: "Post", URL: execURL, Err: io.ErrUnexpectedEOF}, http.StatusServiceUnavailable, failed, execURL},
		"exec deadline":     {&url.Error{Op: "Post", URL: execURL, Err: context.DeadlineExceeded}, http.StatusServiceUnavailable, failed, execURL},
		"terminated target": {fmt.Errorf("%w: pod no longer exists", sshgateway.ErrTargetTerminated), http.StatusNotFound, `{"error":"sandbox target terminated: pod no longer exists","id":"not_found","message":"sandbox target terminated: pod no longer exists"}` + "\n", ""},
		// A Pod on a NotReady node: out of reach for now, never gone.
		"target not ready": {fmt.Errorf("%w: its node may be NotReady or unreachable", sshgateway.ErrTargetNotReady), http.StatusServiceUnavailable, `{"error":"sandbox is not reachable right now: its pod is not ready","id":"unavailable","message":"sandbox is not reachable right now: its pod is not ready"}` + "\n", ""},
	} {
		for _, method := range []string{http.MethodPut, http.MethodGet} {
			t.Run(name+"/"+method, func(t *testing.T) {
				s := serverFor(func(_ context.Context, _ []string, input io.Reader, _ io.Writer) (int, error) {
					if input != nil {
						_, _ = io.Copy(io.Discard, input)
					}
					return 126, tc.err
				})
				answers(t, s, requestFor(t, method, []byte("data")), tc.status, tc.body, tc.logged)
			})
		}
	}

	const readFailure = "read tcp 10.244.0.7:2222->10.244.1.9:40312: i/o timeout"
	drained := serverFor(func(_ context.Context, _ []string, input io.Reader, _ io.Writer) (int, error) {
		if input != nil {
			_, _ = io.Copy(io.Discard, input)
		}
		return 0, nil
	})
	t.Run("unreadable upload", func(t *testing.T) {
		r := requestFor(t, http.MethodPut, nil)
		r.Body, r.ContentLength = io.NopCloser(iotest.ErrReader(errors.New(readFailure))), -1
		answers(t, drained, r, http.StatusServiceUnavailable, failed, readFailure)
	})
	t.Run("unreadable archive", func(t *testing.T) {
		valid := archive(t, &tar.Header{Name: "file", Typeflag: tar.TypeReg, Size: 4, Mode: 0644})
		r := requestFor(t, http.MethodPut, nil)
		r.Header.Set("Content-Type", "application/x-tar")
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(valid[:100]), iotest.ErrReader(errors.New(readFailure))))
		answers(t, drained, r, http.StatusServiceUnavailable, failed, readFailure)
	})
	t.Run("bad download marker", func(t *testing.T) {
		// Refusing the marker cancels the stream; the log names the refusal,
		// not that cancellation.
		s := serverFor(func(ctx context.Context, _ []string, _ io.Reader, out io.Writer) (int, error) {
			_, _ = io.WriteString(out, "symlink\n")
			<-ctx.Done()
			return 126, ctx.Err()
		})
		answers(t, s, requestFor(t, http.MethodGet, nil), http.StatusServiceUnavailable, failed, "invalid sandbox transfer response")
	})
}

// A platform (SystemSubject) ticket is only ever an upload into an agent
// session's attachments directory: bex-api's copy-in. Any other platform
// transfer is refused at redeem, before the executor runs.
func TestPlatformTicketsAreLimitedToTheAttachmentsCopy(t *testing.T) {
	ran := false
	server := serverFor(func(context.Context, []string, io.Reader, io.Writer) (int, error) {
		ran = true
		return 0, nil
	})
	for name, claims := range map[string]files.Claims{
		"other path":    {Operation: files.OperationUpload, Path: "/workspace/x", AgentSessionID: "ags-a"},
		"download":      {Operation: files.OperationDownload, Path: files.AgentAttachmentsPath, AgentSessionID: "ags-a"},
		"plain sandbox": {Operation: files.OperationUpload, Path: files.AgentAttachmentsPath},
	} {
		t.Run(name, func(t *testing.T) {
			claims.Subject, claims.Workspace, claims.SandboxID, claims.Namespace = sandboxexec.SystemSubject, "tea-a", "os-a", "tea-a-sandbox"
			claims.IssuedAt, claims.ExpiresAt = time.Now().Unix(), time.Now().Add(time.Minute).Unix()
			token, err := files.Mint(testSecret, claims)
			if err != nil {
				t.Fatal(err)
			}
			method := http.MethodPut
			if claims.Operation == files.OperationDownload {
				method = http.MethodGet
			}
			r := httptest.NewRequest(method, "http://gateway"+files.GatewayPath, bytes.NewReader(archive(t)))
			r.Header.Set(files.TicketHeader, token)
			r.Header.Set("Content-Type", "application/x-tar")
			rec := httptest.NewRecorder()
			server.Handler().ServeHTTP(rec, r)
			if rec.Code != http.StatusForbidden || ran {
				t.Fatalf("status %d, executor ran %v", rec.Code, ran)
			}
		})
	}
}

// Platform copies queue per session, not behind one shared subject: the
// per-subject cap must not let five busy sessions block a sixth's dispatch.
func TestPlatformCopiesAreLimitedPerSession(t *testing.T) {
	limits := sshgateway.NewSessionLimiter(0, 1)
	a := files.Claims{Subject: sandboxexec.SystemSubject, AgentSessionID: "ags-a"}
	b := files.Claims{Subject: sandboxexec.SystemSubject, AgentSessionID: "ags-b"}
	if ok, _ := limits.Acquire(a.LimitKey(sandboxexec.SystemSubject)); !ok {
		t.Fatal("first copy refused")
	}
	if ok, _ := limits.Acquire(b.LimitKey(sandboxexec.SystemSubject)); !ok {
		t.Fatal("another session's copy queued behind the first")
	}
	user := files.Claims{Subject: "alice", AgentSessionID: "ags-a"}
	if user.LimitKey(sandboxexec.SystemSubject) != "alice" {
		t.Fatal("a user's transfers must stay limited per user")
	}
}

// A missing remote path is Render's `file_not_found` 404, in a JSON body: the
// Render SDK raises SandboxFileNotFoundError on that code and otherwise reads a
// 404 as the sandbox being gone (w32/m284). The code and status are the ones
// the SDK contract marks as the file gateway's (w22/m445, re-read by w3/182
// and w22/052), and every such code has its executor exit here.
func TestAMissingPathIsAFileNotFoundCode(t *testing.T) {
	exits := map[string]int{"file_not_found": 66}
	raw, err := os.ReadFile(filepath.Join("..", "..", "sandbox", "testdata", "sdk-v1.18.0-contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Codes []struct {
			Code, AnsweredBy string
			Status           int
		}
	}
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	answered := 0
	for _, row := range contract.Codes {
		if row.AnsweredBy != "file-gateway" {
			continue
		}
		exit, ok := exits[row.Code]
		if !ok {
			t.Errorf("the SDK contract names %s as the file gateway's, and no executor exit here answers it", row.Code)
			continue
		}
		answered++
		for _, method := range []string{http.MethodPut, http.MethodGet} {
			s := serverFor(func(_ context.Context, _ []string, input io.Reader, _ io.Writer) (int, error) {
				if input != nil {
					_, _ = io.Copy(io.Discard, input)
				}
				return exit, nil
			})
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, requestFor(t, method, []byte("data")))
			var body struct{ Code, Message string }
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("%s: body %q is not JSON: %v", method, w.Body, err)
			}
			if w.Code != row.Status || body.Code != row.Code || body.Message == "" ||
				w.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("%s answered %d %q (%s), want %d %s JSON", method, w.Code, w.Body, w.Header().Get("Content-Type"), row.Status, row.Code)
			}
		}
	}
	if answered != len(exits) {
		t.Errorf("the SDK contract names %d file-gateway codes, want %d (%v)", answered, len(exits), exits)
	}
}

// An upload through a symlinked ancestor names that cause, not the
// existing-destination one (w32/024).
func TestASymlinkedUploadAncestorAnswersItsCause(t *testing.T) {
	s := serverFor(func(context.Context, []string, io.Reader, io.Writer) (int, error) { return 74, nil })
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, requestFor(t, http.MethodPut, []byte("data")))
	var body struct{ Message string }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusConflict || body.Message != "sandbox upload path passes through a symlink" {
		t.Fatalf("upload answered %d %s (%v), want 409 naming the symlink", w.Code, w.Body, err)
	}
}

// w32/018: the publish step receives the mode upload chose: the archive
// root's for a directory, 0755 when the archive has none, 0644 for a file.
func TestUploadPublishesWithTheChosenMode(t *testing.T) {
	for _, tc := range []struct {
		name, media string
		body        []byte
		want        string
	}{
		{"file", "application/octet-stream", []byte("abc"), "644"},
		{"directory with a root", "application/x-tar", archive(t, &tar.Header{Name: "./", Typeflag: tar.TypeDir, Mode: 0o750}), "750"},
		{"directory without a root", "application/x-tar", archive(t, &tar.Header{Name: "f", Typeflag: tar.TypeReg, Mode: 0o600, Size: 1}), "755"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mode string
			s := serverFor(func(_ context.Context, cmd []string, input io.Reader, _ io.Writer) (int, error) {
				if input != nil {
					_, _ = io.Copy(io.Discard, input)
				} else if scriptOf(cmd) == publishScript {
					mode = positional(cmd, 5)
				}
				return 0, nil
			})
			r := requestFor(t, http.MethodPut, tc.body)
			r.Header.Set("Content-Type", tc.media)
			w := httptest.NewRecorder()
			s.Handler().ServeHTTP(w, r)
			if w.Code != http.StatusNoContent || mode != tc.want {
				t.Fatalf("status %d, published with mode %q; want 204 and %q", w.Code, mode, tc.want)
			}
		})
	}
}

// w22/m623: one caller's concurrent transfers are held only to the sandbox
// stream pool, never to the SSH session limiter's 5 per identity. At the
// pool's edge the gateway answers 429, and an agent session's platform copy
// keeps a pool of its own.
func TestOneCallerHoldsMoreThanFiveTransfers(t *testing.T) {
	registry := prometheus.NewRegistry()
	started, release := make(chan struct{}, 16), make(chan struct{})
	s := serverFor(func(ctx context.Context, _ []string, _ io.Reader, _ io.Writer) (int, error) {
		started <- struct{}{}
		select {
		case <-release:
		case <-ctx.Done():
		}
		return 0, nil
	})
	s.Metrics = sshgateway.NewMetrics(registry)
	s.Limits = sshgateway.NewSandboxStreamLimits(8, 0, 1, 0, 0)
	s.TransferTimeout = time.Minute
	handler := s.Handler()
	var held sync.WaitGroup
	defer held.Wait()
	defer close(release)
	for i := range 8 {
		method := http.MethodGet
		if i%2 == 0 {
			method = http.MethodPut
		}
		r := requestFor(t, method, []byte("data"))
		held.Go(func() { handler.ServeHTTP(httptest.NewRecorder(), r) })
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatalf("transfer %d of one caller never reached the executor", i+1)
		}
	}
	refused := httptest.NewRecorder()
	handler.ServeHTTP(refused, requestFor(t, http.MethodGet, nil))
	if refused.Code != http.StatusTooManyRequests {
		t.Fatalf("a transfer past the pool = %d, want 429", refused.Code)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_limit_rejections_total", map[string]string{"scope": "sandbox_global"}); got != 1 {
		t.Fatalf("limit_rejections_total{sandbox_global} = %v, want 1", got)
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_active_sandbox_streams", map[string]string{"pool": "caller"}); got != 8 {
		t.Fatalf("active_sandbox_streams{caller} = %v, want 8", got)
	}
	token, err := files.Mint(testSecret, files.Claims{Subject: sandboxexec.SystemSubject, Workspace: "tea-a", SandboxID: "os-a", Namespace: "tea-a-sandbox",
		AgentSessionID: "ags-a", Operation: files.OperationUpload, Path: files.AgentAttachmentsPath,
		IssuedAt: time.Now().Unix(), ExpiresAt: time.Now().Add(time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	platform := httptest.NewRequest(http.MethodPut, "http://gateway"+files.GatewayPath, bytes.NewReader(archive(t)))
	platform.Header.Set(files.TicketHeader, token)
	platform.Header.Set("Content-Type", "application/x-tar")
	held.Go(func() { handler.ServeHTTP(httptest.NewRecorder(), platform) })
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("an agent session's copy queued behind a full caller pool")
	}
	if got := gatewaytest.MetricValue(t, registry, "bex_ssh_gateway_active_sandbox_streams", map[string]string{"pool": "platform"}); got != 1 {
		t.Fatalf("active_sandbox_streams{platform} = %v, want 1", got)
	}
}
