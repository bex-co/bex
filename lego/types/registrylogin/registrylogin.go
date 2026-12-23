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

// Package registrylogin is a registry credential that names a registry and no
// host, as Render's do for Google Artifact Registry and AWS ECR: their hosts
// carry a location or an account and region, so the image names the host. It
// holds the hosts each of the two serves, and the form in which bex-api hands
// such a credential to the operator for a Dockerfile build, whose private
// bases are known only once the build reads the Dockerfile (w27/m1136).
// Neither module may import the other, so the rule lives in the module both
// import.
package registrylogin

import (
	"regexp"
	"strings"

	"github.com/bex-co/bex/lego/types/ecr"
)

// The values of Render's registryCredentialRegistry whose credential may name
// no host. Every other value has one fixed host.
const (
	GoogleArtifact = "GOOGLE_ARTIFACT"
	AWSECR         = "AWS_ECR"
)

// hosts are the whole hosts a credential without one signs in to, lowercase.
// Each expression is anchored at both ends, unlike the substring match
// Render's dashboard lists credentials by (*pkg.dev*, *dkr.ecr*): binding a
// credential to a service takes less permission than reading it, so a host
// anybody else can name must never receive its token.
var hosts = map[string]*regexp.Regexp{
	// Artifact Registry's <location>-docker.pkg.dev, and Container Registry's
	// names, which Artifact Registry serves.
	GoogleArtifact: regexp.MustCompile(`^(([a-z0-9-]+\.)?gcr\.io|[a-z0-9-]+-docker\.pkg\.dev)$`),
	AWSECR:         regexp.MustCompile(ecr.HostPattern),
}

// HostPattern is the lowercase hosts registry serves, as an expression both Go
// and POSIX grep -E read; "" for a registry whose credential names its host.
func HostPattern(registry string) string {
	if pattern, ok := hosts[registry]; ok {
		return pattern.String()
	}
	return ""
}

// Serves reports whether a credential that names only registry signs in to
// host.
func Serves(registry, host string) bool {
	pattern, ok := hosts[registry]
	return ok && pattern.MatchString(strings.ToLower(host))
}

// SecretKey is where a registry pull Secret holds a Login as JSON, beside the
// dockerconfigjson that names the hosts of the App's own images. A credential
// with a host has no such key: its dockerconfigjson says everything.
const SecretKey = "registry-login.json"

// Login is a credential that signs in to every host Registry serves.
type Login struct {
	Registry string `json:"registry"`
	Username string `json:"username"`
	Password string `json:"password"`
}
