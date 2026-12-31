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
	_ "embed"
	"encoding/json"
	"fmt"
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

// nativeImage is what ImageMetadata returns of one pinned image: its
// linux/amd64 config's environment and build history.
type nativeImage struct {
	Image   string   `json:"image"`
	Env     []string `json:"env"`
	History []string `json:"history"`
}

// nativeImageTable is nativeImagesJSON by digest, and the digests by
// repo:tag.
type nativeImageTable struct {
	byDigest map[string]nativeImage
	digests  map[string]string
}

var nativeImages = sync.OnceValue(func() nativeImageTable {
	var images []nativeImage
	if err := json.Unmarshal(nativeImagesJSON, &images); err != nil {
		// It is part of the binary, and TestReviewedImagesShipTheirMetadata reads it.
		panic(fmt.Sprintf("native-images.json: %v", err))
	}
	table := nativeImageTable{map[string]nativeImage{}, map[string]string{}}
	for _, image := range images {
		ref, digest, _ := strings.Cut(image.Image, "@")
		table.byDigest[digest], table.digests[ref] = image, digest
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

// shippedBuilds are the tags with prefix that bex pins of one release's builds.
// hexpm publishes a release again under a new tag for each Debian date, and
// every listing asked of it names one release (pinErlangVersion,
// commonBookwormOTP), so a pinned build settles the listing. Any other
// repository's tags are releases, whose newest only the registry knows.
func shippedBuilds(repo, prefix string) []string {
	if repo != hexpmElixirRepo && repo != hexpmErlangRepo {
		return nil
	}
	var tags []string
	for ref := range nativeImages().digests {
		if tag, ok := strings.CutPrefix(ref, repo+":"); ok && strings.HasPrefix(tag, prefix) {
			tags = append(tags, tag)
		}
	}
	return tags
}
