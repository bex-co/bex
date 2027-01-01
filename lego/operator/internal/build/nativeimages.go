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

package build

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

// What the reviewed runtime images hold (w8-routine/m1004). Every native build
// reads its runtime image's environment and build history to move the runtime
// onto the common base. Docker Hub counts those reads by address, every
// workspace's builds leave through the same few, and a build it refused failed
// before its first step. The images are pinned by digest, so what they hold
// never changes, and it ships here in place of being asked again.
//
// Render's default for the day a service was created is pinned here too where
// it is not its line's reviewed patch, so no build looks a default's tag up
// (shippedDigest).
//
// The images are those toolchain-freshness.json pins. toolchain-freshness.py's
// native-images writes the file from the registry, checked against each digest,
// and native-images --check compares the two weekly.
//
//go:embed native-images.json
var nativeImagesJSON []byte

// nativeImage is one pinned image: bex's copy of it, and what ImageMetadata
// returns of it, its linux/amd64 config's environment and build history.
//
// An Elixir or Erlang image has two small images beside its copy, and a build
// takes those in its place (native-image-copies.yml). Erlang is the same
// Erlang/OTP release compiled for the common base (w8-routine/m1007). Tools is
// the image's own layers of rebar, rebar3 and Elixir, and no other
// (w8-routine/634); one of hexpm's has Elixir alone, and no Erlang beside it.
type nativeImage struct {
	Image   string   `json:"image"`
	Copy    string   `json:"copy"`
	Env     []string `json:"env"`
	History []string `json:"history"`
	Erlang  string   `json:"erlang"`
	Tools   string   `json:"tools"`
}

// nativeImageTable is nativeImagesJSON by digest, the digests by repo:tag, and
// an image of each Erlang/OTP release that bex has compiled, by release.
type nativeImageTable struct {
	byDigest map[string]nativeImage
	digests  map[string]string
	erlangs  map[string]nativeImage
}

var nativeImages = sync.OnceValue(func() nativeImageTable {
	var images []nativeImage
	if err := json.Unmarshal(nativeImagesJSON, &images); err != nil {
		// It is part of the binary, and TestReviewedImagesShipTheirMetadata reads it.
		panic(fmt.Sprintf("native-images.json: %v", err))
	}
	table := nativeImageTable{map[string]nativeImage{}, map[string]string{}, map[string]nativeImage{}}
	for _, image := range images {
		ref, digest, _ := strings.Cut(image.Image, "@")
		table.byDigest[digest], table.digests[ref] = image, digest
		if image.Erlang != "" {
			otp, err := commonImageVariable(image.Env, "OTP_VERSION")
			if err != nil {
				panic(fmt.Sprintf("native-images.json: %s: %v", image.Image, err))
			}
			table.erlangs[otp] = image
		}
	}
	return table
})

// shippedImage is what the image of digest holds, false when the binary does
// not know it: a version bex has not reviewed, or a platform other than the one
// the file describes.
func shippedImage(digest string) (nativeImage, bool) {
	if registry.HostingPlatform() != registry.DefaultPlatform {
		return nativeImage{}, false
	}
	image, ok := nativeImages().byDigest[digest]
	return image, ok
}

// shippedDigest is the reviewed digest of repo:tag, "" when bex pins none. A
// service that names the version of a pinned default gets the same image.
func shippedDigest(repo, tag string) string { return nativeImages().digests[repo+":"+tag] }

// shippedRelease is an image of an Erlang/OTP release that bex has compiled,
// empty when there is none for the platform.
func shippedRelease(otp string) nativeImage {
	if registry.HostingPlatform() != registry.DefaultPlatform {
		return nativeImage{}
	}
	return nativeImages().erlangs[otp]
}

// shippedErlang is bex's image of an Erlang/OTP release compiled for the common
// base, "" when bex has none for the platform. It serves whichever official
// image the build chose the release from: all compile the same source.
func shippedErlang(otp string) string { return shippedRelease(otp).Erlang }

// newestShippedErlang is the newest Erlang/OTP release that a request covers and
// that a build would have to compile if bex had not, "" when there is none. A
// release on the common base's own Debian is not one: 28.0.2, of Render's default
// pair, would hold a service on 28.0 back from 28.0.4, whose official image a
// build can use.
func newestShippedErlang(request string) string {
	newest := ""
	for otp, image := range nativeImages().erlangs {
		if suite, _ := nativeDebianSuite(image.History); suite == commonDebian || shippedErlang(otp) == "" {
			continue
		}
		if otpMatches(otp, request) && (newest == "" || compareOTP(otp, newest) > 0) {
			newest = otp
		}
	}
	return newest
}

// shippedTools is bex's image of the layers a build takes from an Elixir or
// Erlang image beside Erlang, "" when bex has made none. Without it BuildKit
// pulls and unpacks the image whole to copy one file of it.
func shippedTools(image string) string {
	_, digest, _ := strings.Cut(image, "@")
	shipped, _ := shippedImage(digest)
	return shipped.Tools
}

// shippedTag is the first by name of the tags FindTag looks for that bex pins an
// image of, "" when it pins none.
func shippedTag(repo, prefix string, want *regexp.Regexp) string {
	first := ""
	for ref := range nativeImages().digests {
		if tag, ok := strings.CutPrefix(ref, repo+":"); ok && strings.HasPrefix(tag, prefix) && want.MatchString(tag) && (first == "" || tag < first) {
			first = tag
		}
	}
	return first
}

// nativeImageRef is a digest-pinned image reference in a generated Dockerfile.
var nativeImageRef = regexp.MustCompile(`[A-Za-z0-9][A-Za-z0-9._:/-]*@(sha256:[0-9a-f]{64})`)

// PullNativeImagesFromCopies is the resolve phase's last word on the Dockerfile
// at path (pulledFromCopies). It comes after ResolveNativeBuildExact, for which,
// as for the annotations and the build log's lines, an image goes by its
// upstream name.
func PullNativeImagesFromCopies(path string) error {
	dockerfile, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(pulledFromCopies(string(dockerfile))), 0o600)
}

// pulledFromCopies names bex's own copy in place of every Docker Hub image that
// a resolved Dockerfile takes from a reviewed pin (docs/ADR060 D7,
// w8-routine/m1004). A copy has its upstream's digest, so what a build installs
// is the same bytes. An exact version bex has not reviewed keeps its official
// image. Up to the source copy every line is the platform's own; what follows
// holds the customer's build command and is left alone.
func pulledFromCopies(dockerfile string) string {
	toolchain, rest, found := cutAtSource(dockerfile)
	toolchain = nativeImageRef.ReplaceAllStringFunc(toolchain, copyOfImage)
	if !found {
		return toolchain
	}
	return toolchain + "\n" + nativeSourceCopyLine + "\n" + rest
}

// copyOfImage is bex's copy of a digest-pinned image, or image itself when bex
// has none.
func copyOfImage(image string) string {
	_, digest, _ := strings.Cut(image, "@")
	return cmp.Or(nativeImages().byDigest[digest].Copy, image)
}

// upstreamOfCopy is the Docker Hub image that a copy, of a runtime or of a tool,
// was made from, or ref itself when it is none.
func upstreamOfCopy(ref string) string {
	_, digest, _ := strings.Cut(ref, "@")
	return cmp.Or(copiedImages()[digest], ref)
}

// copiedImages is every image toolchain-freshness.json pins on Docker Hub, by
// digest.
var copiedImages = sync.OnceValue(func() map[string]string {
	inventory, err := LoadToolchainInventory()
	if err != nil {
		panic(err) // part of the binary, and TestLoadToolchainInventory reads it
	}
	images := map[string]string{}
	for _, image := range inventory.Images {
		if strings.HasPrefix(image.Upstream, dockerHubHost+"/") {
			images[image.Digest()] = image.Committed
		}
	}
	return images
})
