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
	"fmt"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/registryread"
	"github.com/bex-co/bex/lego/types/ecr"
)

// renderRegistries is Render's registryCredentialRegistry enum (w4/420). bex
// stores a registry host, a superset of it: the enum maps onto a host, and a
// host maps back onto the enum when Render has a value for it.
var renderRegistries = []string{"GITHUB", "GITLAB", "DOCKER", "GOOGLE_ARTIFACT", "AWS_ECR"}

// renderRegistryHosts are the enum values with one fixed host. Google
// Artifact Registry and ECR hosts carry a project or account and region, so
// those need an explicit host.
var renderRegistryHosts = map[string]string{
	"DOCKER": "docker.io",
	"GITHUB": "ghcr.io",
	"GITLAB": "registry.gitlab.com",
}

// renderRegistry is the enum value for a stored host, "" for a self-hosted
// registry Render has no value for.
func renderRegistry(host string) string {
	canonical, err := canonicalRegistryHost(host)
	if err != nil {
		return ""
	}
	for registry, fixed := range renderRegistryHosts {
		if canonical == fixed {
			return registry
		}
	}
	switch {
	case canonical == "gcr.io" || strings.HasSuffix(canonical, ".gcr.io") || strings.HasSuffix(canonical, "-docker.pkg.dev"):
		return "GOOGLE_ARTIFACT"
	case ecr.IsHost(canonical):
		return "AWS_ECR"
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

// createHost resolves a create's registry and host: either alone, or both
// when they agree.
func createHost(registry, host string) (string, error) {
	registry = strings.TrimSpace(registry)
	if registry == "" {
		return host, nil
	}
	if err := checkRenderRegistry("registry", registry); err != nil {
		return "", err
	}
	if strings.TrimSpace(host) == "" {
		if fixed, ok := renderRegistryHosts[registry]; ok {
			return fixed, nil
		}
		return "", fmt.Errorf("%w: registry %s needs host: its registry host names a project or account and region (e.g. us-docker.pkg.dev or 123456789012.dkr.ecr.us-east-1.amazonaws.com)", core.ErrBadRequest, registry)
	}
	if _, err := canonicalRegistryHost(host); err != nil {
		return "", err
	}
	if got := renderRegistry(host); got != registry {
		// registry passed the enum check; host is the caller's and stays out.
		return "", fmt.Errorf("%w: registry %s does not match host; %s takes %s", core.ErrBadRequest, registry, registry, registryHostRule(registry))
	}
	return host, nil
}

// registryHostRule names the hosts an enum value covers, as renderRegistry
// maps them, so a mismatch says what host would fit without repeating the
// one the caller sent.
func registryHostRule(registry string) string {
	switch registry {
	case "GOOGLE_ARTIFACT":
		return "gcr.io, a *.gcr.io host or a *-docker.pkg.dev host"
	case "AWS_ECR":
		return "an <account>.dkr.ecr.<region>.amazonaws.com host, or the FIPS, dual-stack or China form of one"
	}
	return renderRegistryHosts[registry]
}

// registryLogin is what a stored credential for host signs in with: every read
// and pull Secret takes it, so none sends a username the registry refuses.
// Render has an ECR credential name the AWS account ID as its Username
// (render.com/docs/deploying-an-image), and ECR takes only its own login name,
// so an ECR host gets that one whatever is stored. The stored username stays
// what the user entered and is what every surface shows.
func registryLogin(host, username, password string) registryread.Credential {
	if renderRegistry(host) == "AWS_ECR" {
		username = ecr.LoginName
	}
	return registryread.Credential{Username: username, Password: password}
}
