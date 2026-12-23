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

package registrycreds

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/ecr"
	"github.com/bex-co/bex/lego/types/registrylogin"
)

// renderRegistries is Render's registryCredentialRegistry enum (w4/420). A bex
// credential stores its registry and may store a host too, bex's extension,
// which also names a registry the enum has no value for.
var renderRegistries = []string{"GITHUB", "GITLAB", "DOCKER", registrylogin.GoogleArtifact, registrylogin.AWSECR}

// renderRegistryHosts are the enum values with one fixed host. Google
// Artifact Registry and ECR hosts carry a location or an account and region,
// so a credential for one names no host, and the image does (registryScope).
var renderRegistryHosts = map[string]string{
	"DOCKER": "docker.io",
	"GITHUB": "ghcr.io",
	"GITLAB": "registry.gitlab.com",
}

// registryLabels name the registries whose credential may have no host, as
// the dashboard labels them.
var registryLabels = map[string]string{
	registrylogin.GoogleArtifact: "Google Artifact",
	registrylogin.AWSECR:         "AWS ECR",
}

// renderRegistry is the enum value for a host, "" for a self-hosted registry
// Render has no value for.
func renderRegistry(host string) string {
	canonical, err := canonicalRegistryHost(host)
	if err != nil {
		return ""
	}
	for _, registry := range renderRegistries {
		if canonical == renderRegistryHosts[registry] || registrylogin.Serves(registry, canonical) {
			return registry
		}
	}
	return ""
}

// checkRenderRegistry refuses a registry outside Render's enum, naming the
// field and the enum but not the value: a token pasted into the wrong field
// would come back in the error (w34-routine/430).
func checkRenderRegistry(field, registry string) error {
	if !slices.Contains(renderRegistries, registry) {
		return fmt.Errorf("%w: %s must be one of %s", core.ErrBadRequest, field, strings.Join(renderRegistries, ", "))
	}
	return nil
}

// registryScope is where a credential signs in: its one host, or, when it
// names none, every host of its registry (w27/m1136). Every check, login and
// pull Secret asks it, so none can send a token anywhere else.
type registryScope struct {
	// registry is Render's enum, "" for a self-hosted registry it cannot name.
	registry string
	// host is "" for a Google Artifact Registry or ECR credential created as
	// Render's are, with a registry alone.
	host string
}

// scopeOf is a stored credential's scope. A row a replica from before the
// registry column wrote has only its host, which says the registry, and a row
// stored before hosts were canonicalized may carry a scheme or an alias.
func scopeOf(c store.RegistryCredential) registryScope {
	scope := registryScope{registry: c.Registry, host: c.Host}
	if canonical, err := canonicalRegistryHost(c.Host); err == nil {
		scope.host = canonical
	}
	if scope.registry == "" {
		scope.registry = renderRegistry(scope.host)
	}
	return scope
}

// createScope resolves a create's registry and host: either alone, or both
// when they agree. The zero scope is a create that gave neither.
func createScope(registry, host string) (registryScope, error) {
	registry, host = strings.TrimSpace(registry), strings.TrimSpace(host)
	if registry != "" {
		if err := checkRenderRegistry("registry", registry); err != nil {
			return registryScope{}, err
		}
	}
	if host == "" {
		return registryScope{registry: registry, host: renderRegistryHosts[registry]}, nil
	}
	canonical, err := canonicalRegistryHost(host)
	if err != nil {
		return registryScope{}, err
	}
	got := renderRegistry(canonical)
	if registry != "" && got != registry {
		// registry passed the enum check; host is the caller's and stays out.
		return registryScope{}, fmt.Errorf("%w: registry %s does not match host; %s takes %s", core.ErrBadRequest, registry, registry, registryHostRule(registry))
	}
	return registryScope{registry: got, host: canonical}, nil
}

// registryHostRule names the hosts an enum value covers, as renderRegistry
// maps them, so a mismatch says what host would fit without repeating the
// one the caller sent.
func registryHostRule(registry string) string {
	switch registry {
	case registrylogin.GoogleArtifact:
		return "gcr.io, a *.gcr.io host or a *-docker.pkg.dev host"
	case registrylogin.AWSECR:
		return "an <account>.dkr.ecr.<region>.amazonaws.com host, or the FIPS, dual-stack or China form of one"
	}
	return renderRegistryHosts[registry]
}

// serves reports whether the credential signs in to host (a registryHost
// result).
func (r registryScope) serves(host string) bool {
	if r.host != "" {
		return r.host == foldRegistryHost(host)
	}
	return registrylogin.Serves(r.registry, host)
}

// name is the credential's own host, else its registry's label: what an
// unnamed credential is called and what a refusal names.
func (r registryScope) name() string { return cmp.Or(r.host, registryLabels[r.registry]) }

// login is what the credential signs in with: every read and pull Secret takes
// it, so none sends a username the registry refuses. Render has an ECR
// credential name the AWS account ID as its Username
// (render.com/docs/deploying-an-image), and ECR takes only its own login name,
// so an ECR credential gets that one whatever is stored. The stored username
// stays what the user entered and is what every surface shows.
func (r registryScope) login(username, password string) registryread.Credential {
	if r.registry == registrylogin.AWSECR {
		username = ecr.LoginName
	}
	return registryread.Credential{Username: username, Password: password}
}

// checkReplaces refuses r as a replacement for old unless both are for one
// registry and, where each names a host, one host. When only one names a host,
// the images decide (checkReplacementImages).
func (r registryScope) checkReplaces(old registryScope) error {
	if old.host != "" && r.host != "" {
		if r.host != old.host {
			return fmt.Errorf("%w: replacement must use the same registry host", core.ErrBadRequest)
		}
		return nil
	}
	if r.registry != old.registry {
		return fmt.Errorf("%w: replacement must use the same registry", core.ErrBadRequest)
	}
	return nil
}
