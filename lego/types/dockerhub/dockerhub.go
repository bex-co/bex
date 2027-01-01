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

// Package dockerhub is how bex reads a public Docker Hub image's metadata
// without a pull that Docker Hub counts. Every GET of a manifest counts against
// the anonymous limit of the address it comes from, and all of bex's reads
// leave through the same few addresses; a HEAD does not count (w4/429).
//
// The operator reads an image this way before its first pod
// (lego/operator/internal/registry), and bex-api when the New Service form
// checks one (lego/backend/internal/registryread, w4/892). Neither module may
// import the other, so what is asked of whom, and which failure ends the read,
// live here, in the module both import. Each side brings its own registry
// client.
package dockerhub

import (
	"context"
	"regexp"
	"time"
)

// APIHost is the host of Docker Hub's registry API.
const APIHost = "registry-1.docker.io"

// MirrorHost serves copies of Docker Hub's public images to anyone. It is
// Google's and promises nothing, so a read never depends on it.
const MirrorHost = "mirror.gcr.io"

// MirrorTimeout bounds what the mirror may add to a read that then goes to
// Docker Hub.
const MirrorTimeout = 3 * time.Second

// IsHost reports whether the registry host of an image reference is Docker Hub.
func IsHost(host string) bool {
	switch host {
	case "docker.io", "index.docker.io", APIHost:
		return true
	}
	return false
}

var digestPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

// Logger is what logr.Logger and *slog.Logger have in common.
type Logger interface {
	Info(msg string, keysAndValues ...any)
}

// ReadMirror reads the metadata of the Docker Hub image that reference, a tag
// or a digest, names. The caller must hold no credential for the image: the
// mirror is for images anyone may read.
//
// head asks Docker Hub for the image's digest with a HEAD. Its error is Docker
// Hub's own answer and ends the read, so the mirror never hears of an image
// that Docker Hub does not serve anonymously.
//
// read then reads the image at MirrorHost by that digest. It must check each
// manifest and the config against the digest that names it, so the mirror's
// copy is Docker Hub's, or it is not used.
//
// served is false when the mirror has no such copy, for whatever reason. The
// caller then reads Docker Hub as if it had asked nobody.
func ReadMirror(ctx context.Context, log Logger, reference string,
	head func(ctx context.Context) (digest string, err error),
	read func(ctx context.Context, digest string) error,
) (served bool, err error) {
	digest, err := head(ctx)
	if err != nil {
		return false, err
	}
	if !digestPattern.MatchString(digest) || digestPattern.MatchString(reference) && digest != reference {
		log.Info("Docker Hub named no digest for the image; reading it from Docker Hub")
		return false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, MirrorTimeout)
	defer cancel()
	if err := read(ctx, digest); err != nil {
		log.Info("the Docker Hub mirror did not serve the image; reading it from Docker Hub", "digest", digest, "reason", err.Error())
		return false, nil
	}
	log.Info("read the image's metadata from the Docker Hub mirror", "digest", digest)
	return true, nil
}
