// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

// The few registry calls that put Docker's layer into a pushed image (bex,
// w9-routine/m1196). nerdctl can commit and push an image, not edit one.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	dockerManifestType = "application/vnd.docker.distribution.manifest.v2+json"
	ociManifestType    = "application/vnd.oci.image.manifest.v1+json"
	dockerTarType      = "application/vnd.docker.image.rootfs.diff.tar"
	ociTarType         = "application/vnd.oci.image.layer.v1.tar"

	// maxManifestBytes bounds a manifest or an image config read back.
	maxManifestBytes = 8 << 20
)

// registryCredentialsPath is where the Job mounts them. A variable for tests.
var registryCredentialsPath = "/var/run/opensandbox/registry/config.json"

// blobChunkBytes is how much of a layer one request carries: the registry ends
// a request that takes longer than 10 minutes (ADR042 D5). A variable for tests.
var blobChunkBytes = int64(1 << 30)

// registryRepository is one repository of the snapshot registry.
type registryRepository struct {
	base, name     string
	user, password string
	client         *http.Client
}

// registryFor is the repository and tag an image reference names, with the
// credentials nerdctl logs in with.
func registryFor(uri string) (*registryRepository, string, error) {
	host, rest, _ := strings.Cut(uri, "/")
	i := strings.LastIndex(rest, ":")
	if host == "" || i <= 0 || i == len(rest)-1 {
		return nil, "", fmt.Errorf("%q names no repository and tag", uri)
	}
	scheme := "https"
	if shouldUseInsecureRegistry(host) {
		scheme = "http"
	}
	r := &registryRepository{base: scheme + "://" + host, name: rest[:i], client: &http.Client{Transport: &http.Transport{
		// A registry that hashes a large layer answers late, so nothing here
		// bounds the wait for an answer: the Job's deadline does.
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	}, CheckRedirect: func(*http.Request, []*http.Request) error {
		// A redirect may name any address, and the credential would go with it.
		return http.ErrUseLastResponse
	}}}
	if _, err := os.Stat(registryCredentialsPath); err == nil {
		if r.user, r.password, err = registryCredentials(registryCredentialsPath, host); err != nil {
			return nil, "", err
		}
	}
	return r, rest[i+1:], nil
}

// do sends a request and returns the answer when its status is one of want. The
// credential goes with it, so the target, which can be an address the registry
// answered with, must be the registry's.
func (r *registryRepository) do(method, target string, header map[string]string, body io.Reader, length int64, want ...int) (*http.Response, error) {
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		return nil, err
	}
	if origin := req.URL.Scheme + "://" + req.URL.Host; origin != r.base {
		return nil, fmt.Errorf("%s %s: %s is not the registry's address", method, req.URL.Path, origin)
	}
	if body != nil {
		req.ContentLength = length
	}
	for key, value := range header {
		req.Header.Set(key, value)
	}
	if r.user != "" {
		req.SetBasicAuth(r.user, r.password)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}
	for _, status := range want {
		if resp.StatusCode == status {
			return resp, nil
		}
	}
	text, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	resp.Body.Close()
	return nil, &registryStatusError{method: method, path: req.URL.Path, status: resp.StatusCode, text: strings.TrimSpace(string(text))}
}

type registryStatusError struct {
	method, path string
	status       int
	text         string
}

func (e *registryStatusError) Error() string {
	return fmt.Sprintf("%s %s: status %d: %s", e.method, e.path, e.status, e.text)
}

func (r *registryRepository) url(parts ...string) string {
	return r.base + "/v2/" + r.name + "/" + strings.Join(parts, "/")
}

// read returns a small object, in full.
func (r *registryRepository) read(target string, header map[string]string, want ...int) ([]byte, http.Header, error) {
	resp, err := r.do(http.MethodGet, target, header, nil, 0, want...)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxManifestBytes+1))
	if err == nil && len(body) > maxManifestBytes {
		err = fmt.Errorf("%s: more than %d bytes", target, maxManifestBytes)
	}
	return body, resp.Header, err
}

// pushBlob uploads size bytes of blob unless the registry has them already, as
// it does when an earlier attempt sent the same data.
func (r *registryRepository) pushBlob(blob io.ReaderAt, size int64, digest string) error {
	resp, err := r.do(http.MethodHead, r.url("blobs", digest), nil, nil, 0, http.StatusOK, http.StatusNotFound)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp, err = r.do(http.MethodPost, r.url("blobs", "uploads", ""), nil, http.NoBody, 0, http.StatusAccepted); err != nil {
		return err
	}
	resp.Body.Close()
	upload, err := resp.Location()
	if err != nil {
		return err
	}
	for offset := int64(0); offset < size; {
		n := min(blobChunkBytes, size-offset)
		resp, err = r.do(http.MethodPatch, upload.String(), map[string]string{
			"Content-Type":  "application/octet-stream",
			"Content-Range": fmt.Sprintf("%d-%d", offset, offset+n-1),
		}, io.NewSectionReader(blob, offset, n), n, http.StatusAccepted)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if upload, err = resp.Location(); err != nil {
			return err
		}
		offset += n
	}
	query := upload.Query()
	query.Set("digest", digest)
	upload.RawQuery = query.Encode()
	if resp, err = r.do(http.MethodPut, upload.String(), nil, http.NoBody, 0, http.StatusCreated); err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// layerDescriptor is a layer's entry in a manifest.
type layerDescriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

// replaceDockerLayer tags the image whose manifest is committed as tag, without
// the Docker layers it has and with layer last, when there is one. Fields it
// does not know stay as they are. It returns the new manifest's digest.
func (r *registryRepository) replaceDockerLayer(committed, tag string, layer *dockerLayer) (string, error) {
	body, header, err := r.read(r.url("manifests", committed), map[string]string{"Accept": dockerManifestType + ", " + ociManifestType}, http.StatusOK)
	if err != nil {
		return "", err
	}
	mediaType := header.Get("Content-Type")
	tarType := map[string]string{dockerManifestType: dockerTarType, ociManifestType: ociTarType}[mediaType]
	if tarType == "" {
		return "", fmt.Errorf("the saved image's manifest is %q", mediaType)
	}
	var manifest, configRef, config, rootfs map[string]json.RawMessage
	var layers []json.RawMessage
	var configDigest string
	var diffIDs []string
	if err := json.Unmarshal(body, &manifest); err != nil {
		return "", fmt.Errorf("the saved image's manifest: %w", err)
	}
	if err := errors.Join(json.Unmarshal(manifest["config"], &configRef), json.Unmarshal(manifest["layers"], &layers)); err != nil {
		return "", fmt.Errorf("the saved image's manifest: %w", err)
	}
	if err := json.Unmarshal(configRef["digest"], &configDigest); err != nil {
		return "", fmt.Errorf("the saved image's manifest: %w", err)
	}
	if body, _, err = r.read(r.url("blobs", configDigest), nil, http.StatusOK); err != nil {
		return "", err
	}
	if err := json.Unmarshal(body, &config); err != nil {
		return "", fmt.Errorf("the saved image's config: %w", err)
	}
	if err := json.Unmarshal(config["rootfs"], &rootfs); err != nil {
		return "", fmt.Errorf("the saved image's config: %w", err)
	}
	if err := json.Unmarshal(rootfs["diff_ids"], &diffIDs); err != nil {
		return "", fmt.Errorf("the saved image's config: %w", err)
	}
	if len(diffIDs) != len(layers) {
		return "", fmt.Errorf("the saved image has %d layers and %d diff ids", len(layers), len(diffIDs))
	}

	var keptLayers []json.RawMessage
	var keptIDs []string
	dropped := make([]bool, len(layers))
	for i, raw := range layers {
		if dropped[i], err = r.isDockerLayer(raw); err != nil {
			return "", err
		}
		if !dropped[i] {
			keptLayers, keptIDs = append(keptLayers, raw), append(keptIDs, diffIDs[i])
		}
	}
	history, err := historyWithout(config["history"], dropped)
	if err != nil {
		return "", err
	}
	if layer != nil {
		raw, err := json.Marshal(layerDescriptor{MediaType: tarType, Digest: layer.digest, Size: layer.size})
		if err != nil {
			return "", err
		}
		keptLayers, keptIDs = append(keptLayers, raw), append(keptIDs, layer.digest)
		if history != nil {
			history = append(history, json.RawMessage(`{"created_by":"bex: Docker's data"}`))
		}
	}
	if err := errors.Join(set(rootfs, "diff_ids", keptIDs), set(config, "rootfs", rootfs), set(manifest, "layers", keptLayers)); err != nil {
		return "", err
	}
	if history != nil {
		if err := set(config, "history", history); err != nil {
			return "", err
		}
	}
	newConfig, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	if err := r.pushBlob(bytes.NewReader(newConfig), int64(len(newConfig)), sha256Digest(newConfig)); err != nil {
		return "", err
	}
	if err := errors.Join(set(configRef, "digest", sha256Digest(newConfig)), set(configRef, "size", len(newConfig)), set(manifest, "config", configRef)); err != nil {
		return "", err
	}
	newManifest, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	resp, err := r.do(http.MethodPut, r.url("manifests", url.PathEscape(tag)), map[string]string{"Content-Type": mediaType},
		bytes.NewReader(newManifest), int64(len(newManifest)), http.StatusCreated, http.StatusOK)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	return sha256Digest(newManifest), nil
}

// isDockerLayer reads the start of a layer that could be one of ours, an
// uncompressed tar, and looks at what it holds.
func (r *registryRepository) isDockerLayer(raw json.RawMessage) (bool, error) {
	var layer layerDescriptor
	if err := json.Unmarshal(raw, &layer); err != nil {
		return false, fmt.Errorf("a layer of the saved image: %w", err)
	}
	if layer.MediaType != dockerTarType && layer.MediaType != ociTarType || layer.Size < layerHeaderBytes {
		return false, nil
	}
	resp, err := r.do(http.MethodGet, r.url("blobs", layer.Digest), map[string]string{"Range": fmt.Sprintf("bytes=0-%d", layerHeaderBytes-1)},
		nil, 0, http.StatusOK, http.StatusPartialContent)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	head := make([]byte, layerHeaderBytes)
	if _, err := io.ReadFull(resp.Body, head); err != nil {
		return false, err
	}
	return isDockerLayer(head, layer.Size), nil
}

// historyWithout is an image's history without the entries of the dropped
// layers, or nil when the history does not name each layer once and so has
// nothing to say about them.
func historyWithout(raw json.RawMessage, dropped []bool) ([]json.RawMessage, error) {
	var history []json.RawMessage
	if raw != nil {
		if err := json.Unmarshal(raw, &history); err != nil {
			return nil, fmt.Errorf("the saved image's history: %w", err)
		}
	}
	kept, layer := []json.RawMessage{}, 0
	for _, entry := range history {
		var fields struct {
			EmptyLayer bool `json:"empty_layer"`
		}
		if err := json.Unmarshal(entry, &fields); err != nil {
			return nil, fmt.Errorf("the saved image's history: %w", err)
		}
		if !fields.EmptyLayer {
			if layer++; layer <= len(dropped) && dropped[layer-1] {
				continue
			}
		}
		kept = append(kept, entry)
	}
	if layer != len(dropped) {
		return nil, nil
	}
	return kept, nil
}

func set(object map[string]json.RawMessage, key string, value any) error {
	raw, err := json.Marshal(value)
	object[key] = raw
	return err
}

func sha256Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// deleteTag removes a tag and nothing else: the layers under it are the
// published image's too.
func (r *registryRepository) deleteTag(tag string) error {
	resp, err := r.do(http.MethodDelete, r.url("manifests", url.PathEscape(tag)), nil, nil, 0, http.StatusAccepted, http.StatusOK, http.StatusNoContent, http.StatusNotFound)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
