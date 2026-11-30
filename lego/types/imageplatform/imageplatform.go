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

// Package imageplatform is the one place bex parses BEX_IMAGE_PLATFORM, the
// hosting node pool's image platform. The backend admission check
// (lego/backend/internal/registryread, Render's isDeployableImage) and the
// operator's image metadata reads (lego/operator/internal/registry) must
// agree on the accepted values: a platform one side admits and the other
// refuses is a deploy the preflight passes and the rollout then fails, or a
// working image the preflight blocks. Neither module may import the other, so
// the rule lives here, the leaf module both import; each side keeps only its
// own platform representation (go-containerregistry's v1.Platform in the
// backend, the registry package's Platform alias here in the operator) and a
// thin conversion or re-export pinned by a delegation guard test.
package imageplatform

import (
	"fmt"
	"strings"
)

// Platform is the OS/architecture of the hosting node pool: the platform
// manifest an index resolves to and the config every image must declare.
type Platform struct {
	OS           string
	Architecture string
}

// DefaultPlatform is production's node pool. Every cluster but the local
// arm64 development mock runs it.
var DefaultPlatform = Platform{OS: "linux", Architecture: "amd64"}

// ParsePlatform parses BEX_IMAGE_PLATFORM: "" is DefaultPlatform; otherwise
// exactly "linux/amd64" or "linux/arm64", the architectures native builds
// support. Anything else is an invalid-configuration error naming the
// accepted values, so both binaries refuse startup the same way.
func ParsePlatform(value string) (Platform, error) {
	if value == "" {
		return DefaultPlatform, nil
	}
	switch value {
	case "linux/amd64", "linux/arm64":
		goos, arch, _ := strings.Cut(value, "/")
		return Platform{OS: goos, Architecture: arch}, nil
	}
	return Platform{}, fmt.Errorf("image platform %q is not linux/amd64 or linux/arm64", value)
}

// String names the platform the way refusals do, e.g. "Linux/amd64".
func (p Platform) String() string {
	if p.OS == "linux" {
		return "Linux/" + p.Architecture
	}
	return p.OS + "/" + p.Architecture
}
