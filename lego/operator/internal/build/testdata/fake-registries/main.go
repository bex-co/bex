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

// Command fake-registries is the HTTP proxy of a BuildKit test: it answers for
// every registry host, each holding the one image base:1 whose /base.txt is
// the host's name, and appends each request's host and Authorization header to
// the file in its first argument. A host ending in the second argument asks
// for no login, so one sent there anyway shows.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
)

func digest(b []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }

// image is host's manifest, configuration and only layer.
func image(host string) (manifest, config, layer []byte) {
	var files, zipped bytes.Buffer
	tw := tar.NewWriter(&files)
	check(tw.WriteHeader(&tar.Header{Name: "base.txt", Mode: 0o644, Size: int64(len(host))}))
	_, err := tw.Write([]byte(host))
	check(err)
	check(tw.Close())
	gz := gzip.NewWriter(&zipped)
	_, err = gz.Write(files.Bytes())
	check(err)
	check(gz.Close())
	config, err = json.Marshal(map[string]any{"architecture": runtime.GOARCH, "os": "linux", "config": map[string]any{},
		"rootfs": map[string]any{"type": "layers", "diff_ids": []string{digest(files.Bytes())}}})
	check(err)
	blob := func(mediaType string, b []byte) map[string]any {
		return map[string]any{"mediaType": mediaType, "digest": digest(b), "size": len(b)}
	}
	manifest, err = json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": manifestType,
		"config": blob("application/vnd.oci.image.config.v1+json", config),
		"layers": []any{blob("application/vnd.oci.image.layer.v1.tar+gzip", zipped.Bytes())}})
	check(err)
	return manifest, config, zipped.Bytes()
}

const manifestType = "application/vnd.oci.image.manifest.v1+json"

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	requests, err := os.OpenFile(os.Args[1], os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	check(err)
	open := os.Args[2]
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if _, err := fmt.Fprintf(requests, "%s %s\n", r.Host, auth); err != nil {
			log.Fatal(err)
		}
		if auth == "" && !strings.HasSuffix(r.Host, open) {
			w.Header().Set("WWW-Authenticate", `Basic realm="https://`+r.Host+`/"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		manifest, config, layer := image(r.Host)
		w.Header().Set("Content-Type", "application/octet-stream")
		body := manifest
		switch {
		case strings.Contains(r.URL.Path, "/manifests/"):
			w.Header().Set("Content-Type", manifestType)
		case strings.HasSuffix(r.URL.Path, digest(config)):
			body = config
		case strings.HasSuffix(r.URL.Path, digest(layer)):
			body = layer
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Docker-Content-Digest", digest(body))
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(body)
		}
	})
	listener, err := net.Listen("tcp", "127.0.0.1:3128")
	check(err)
	check(http.Serve(listener, nil))
}
