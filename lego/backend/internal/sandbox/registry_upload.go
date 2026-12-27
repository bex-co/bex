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
	"errors"
	"fmt"
	"io"
	"net/http"
)

// defaultUploadChunk is the most one request writes to the sandbox registry.
// Zot reads each request for at most its readTimeout, 60 s on bex's registry
// when this was written (lego/operator/internal/registry/zotconfig.go), and
// go-containerregistry sends a layer as one PATCH that streams it from the
// source as the source serves it. A layer the source and bex-api took longer
// than that to pass on was cut, and its import failed internal_error (w22/047:
// python:3.13's 243 MB layer took 22 to 41 s on production; anaconda3's is
// 1.4 GB). A chunk is read into memory before it is sent, so its PATCH lasts as
// long as bex-api takes to hand 16 MiB to Zot in-cluster, however slowly the
// source serves the layer.
// The cost is one buffer per layer in flight (go-containerregistry writes four
// at once, an import replica two images) and one request per chunk.
const defaultUploadChunk = 16 << 20

// chunkedUploads sends a streamed blob upload, a PATCH with no Content-Range,
// as consecutive chunked PATCHes of at most chunk bytes, each to the Location
// the one before it answered, and returns the last answer, whose Location the
// commit goes to (the distribution spec's chunked upload, which Zot and
// go-containerregistry's own registry serve). Every other request passes
// through as it is.
type chunkedUploads struct {
	next  http.RoundTripper
	chunk int
}

func (t chunkedUploads) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodPatch || req.Body == nil || req.Body == http.NoBody || req.Header.Get("Content-Range") != "" {
		return t.next.RoundTrip(req)
	}
	defer func() { _ = req.Body.Close() }()
	size := int64(t.chunk)
	if req.ContentLength > 0 {
		size = min(size, req.ContentLength)
	}
	buf := make([]byte, size)
	at := req.URL
	var sent int64
	var last *http.Response
	for {
		n, err := io.ReadFull(req.Body, buf)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, err
		}
		if n == 0 && last != nil {
			return last, nil
		}
		chunk := buf[:n]
		part := req.Clone(req.Context())
		part.URL, part.Host = at, ""
		part.ContentLength = int64(n)
		part.Body = io.NopCloser(bytes.NewReader(chunk))
		// The transport may send it again on a fresh connection when Zot has
		// closed the idle one while the source was slow.
		part.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(chunk)), nil }
		if n > 0 {
			part.Header.Set("Content-Range", fmt.Sprintf("%d-%d", sent, sent+int64(n)-1))
		}
		resp, err := t.next.RoundTrip(part)
		if err != nil {
			return nil, err
		}
		sent += int64(n)
		if resp.StatusCode != http.StatusAccepted || n < len(buf) {
			return resp, nil
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		resp.Body = http.NoBody
		next, err := resp.Location()
		if err != nil {
			return nil, fmt.Errorf("the sandbox registry accepted a chunk without saying where the next goes: %w", err)
		}
		if next.Host != req.URL.Host {
			return nil, fmt.Errorf("the sandbox registry moved an upload to another host, %s", next.Host)
		}
		at, last = next, resp
	}
}
