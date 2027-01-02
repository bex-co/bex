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

package v1alpha1

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
)

// CloneSecretName and ExternalRegistryPullSecretName derive the two
// build-plane Secrets bex-api mints for an App from the App's own name, and
// then writes into spec.cloneSecret / spec.externalRegistryPullSecret.
//
// They live in the leaf contract module for the same reason BuildJobName and
// DiskPVCName do: both sides of the App CR boundary must derive them
// identically. bex-api creates the Secrets and sets the spec fields; the
// operator recognizes those exact names as an App's OWN build-plane Secrets
// when it enforces LabelProtectedFromTenantMount (rejectProtectedSecretRefs).
// Hand-copied spellings drifting apart is exactly the failure w6/m97 shipped
// to production — the operator refused every App the deploy pipeline had just
// pointed at its own clone Secret — so there is one spelling, here.
//
// Unlike those two, these do NOT run through k8sname.Fit: they are plain
// suffixes on a CR name that already fits, and hash-truncating them would
// silently alias two Apps' credentials onto one Secret.
func CloneSecretName(appName string) string { return appName + "-clone" }

// The clone Secret's "access" key (w6/m771, w6/224). bex-api writes
// CloneAccessLost there, beside an empty token, when no installation in the
// workspace grants the repository and either the workspace holds a GitHub
// connection for a github.com repository or the service previously held a
// grant for it. Both a build's clone step and a static site's direct publish
// then write Render's lost-access notice and clone anonymously, as Render does.
const (
	CloneSecretAccessKey = "access"
	CloneAccessLost      = "lost"
)

// ExternalRegistryPullSecretName is CloneSecretName's counterpart for the
// dockerconfigjson Secret materialized from the workspace's stored registry
// credential credentialID (w2/m14). Each (App, credential) pair has its own
// Secret, so materializing another credential never rewrites the one a serving
// release pulls with: a switch that fails leaves Restart, rollback and every
// re-pull on the old credential (w8/m529).
func ExternalRegistryPullSecretName(appName, credentialID string) string {
	return LegacyExternalRegistryPullSecretName(appName) + "-" + credentialID
}

// LegacyExternalRegistryPullSecretName is the one per-App Secret every
// credential materialized into before w8/m529. Releases that went live then
// still name it, so it stays an App's own Secret until the App is deleted.
func LegacyExternalRegistryPullSecretName(appName string) string { return appName + "-registry-pull" }

// IsExternalRegistryPullSecretName reports whether name is one of appName's own
// external registry pull Secrets: the legacy one, or one per credential. The
// credential part must be a minted registry credential id, which has no
// hyphen, so another App's Secret ("<app>-registry-pull-rgc-x-clone" of an App
// named "<app>-registry-pull-rgc-x") never passes for this App's.
func IsExternalRegistryPullSecretName(appName, name string) bool {
	legacy := LegacyExternalRegistryPullSecretName(appName)
	credentialID, ok := strings.CutPrefix(name, legacy+"-")
	return name == legacy || ok && registryCredentialIDPattern.MatchString(credentialID)
}

// registryCredentialIDPattern is a minted registry credential id: "rgc-" and
// an xid (lego/backend/internal/id).
var registryCredentialIDPattern = regexp.MustCompile(`^rgc-[0-9a-v]{20}$`)

// Labels on every per-credential pull Secret, so App delete and credential
// delete find the copies they reap without knowing every credential an App
// ever used, or every App a credential reached (w8/m529).
const (
	LabelRegistryPullApp        = "app.bex.co/registry-pull-app"
	LabelRegistryPullCredential = "app.bex.co/registry-pull-credential"
)

// TLSSecretName is the Secret the operator issues a host's certificate into,
// and the one bex-api looks for to report the host verified (w5/m121). Each
// host has its own, so one domain's failed issuance or renewal (a customer's
// deleted CNAME) cannot block the others. The App's first effective host keeps
// the legacy "<app>-tls": renaming it would point the Ingress at an empty
// Secret until cert-manager re-issued. Any other is "<app>-tls-<host>", a
// wildcard "*.<base>" is "<app>-tls--wildcard.<base>", and past the
// 253-character Secret name limit either is "<app>-tls-<hash of the host>", so
// a long host still gets a name of its own.
//
// No two hosts of one App share a name, which is what keeps their
// certificates apart. A host starts with a letter or digit, so the hyphen
// that leads a wildcard's part keeps "*.example.com" from the concrete
// "wildcard.example.com". Spelled plain "wildcard", both named one Secret,
// so cert-manager issued only one of their two certificates and bex-api
// reported both hosts issued. A hash has no dot, which every host has.
//
// No two Apps share one either, so each has its own certificates whatever the
// services of a workspace are called. An App's name has no dot, so the last
// "-tls-" before the name's first dot is where the host begins. A host whose
// first label would move that place, such as "shop-tls-eu.example.com", takes
// the hash too.
func TLSSecretName(app string, first bool, host string) string {
	if first {
		return app + "-tls"
	}
	part := host
	if base, ok := strings.CutPrefix(host, WildcardHostPrefix); ok {
		part = "-wildcard." + base
	}
	name := app + "-tls-" + part
	label, _, _ := strings.Cut(host, ".")
	if strings.Contains("-"+label, "-tls-") || len(name) > validation.DNS1123SubdomainMaxLength {
		sum := sha256.Sum256([]byte(host))
		name = fmt.Sprintf("%s-tls-%x", app, sum[:8])
	}
	return name
}

// TLSSecretNameFor is TLSSecretName for host, first when it leads the hosts
// EffectiveHosts serves: a custom primary in spec.host, or spec.hosts[0] when
// no primary and no platform host precede it. baseDomain must be the
// operator's BEX_BASE_DOMAIN, which bex-api shares.
func (s AppSpec) TLSSecretNameFor(name, baseDomain, host string) string {
	hosts := s.EffectiveHosts(name, baseDomain)
	return TLSSecretName(name, len(hosts) > 0 && hosts[0] == host, host)
}
