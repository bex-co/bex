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

// Package identity is the one derivation for workspace-scoped shared-sink
// names (w2/m75, docs/ADR074-workspace-scoped-artifact-identity.md): Zot
// repository, htpasswd user, pull Secret, static-site prefix, and the
// future build-cache repository. Call sites must not concatenate App.Name
// into those identities themselves. It also holds the one rule for which
// static-site keys the store can name, and how a publish reports the files
// it leaves out by it (statickey.go, w8-routine/m988).
package identity

import (
	"crypto/sha256"
	"fmt"
	"path"
	"strings"
)

const (
	maxSecretName = 253
	hashLength    = 12
)

// Identity is one App's shared-sink naming inputs. An App with no workspace
// label, as an operator without the control plane runs, is named by its bare
// Name.
type Identity struct {
	Name      string
	Workspace string
}

// ForApp builds an Identity from metadata.name and the app.bex.co/workspace
// label value, "" for an unlabeled App.
func ForApp(name, workspace string) Identity {
	return Identity{Name: name, Workspace: workspace}
}

// Key is the process-local map key for activation/cred state. Unlabeled Apps
// keep using the bare name so existing memoization stays byte-identical.
func (id Identity) Key() string {
	if id.Workspace == "" {
		return id.Name
	}
	return id.Workspace + "/" + id.Name
}

// Scoped reports whether this Identity uses the workspace-scoped column.
func (id Identity) Scoped() bool { return id.Workspace != "" }

// Repo is the OCI repository path (no registry host, no tag).
func (id Identity) Repo() string {
	if !id.Scoped() {
		return id.Name
	}
	return id.Workspace + "/" + id.Name
}

// CacheRepo is the w7/m86 build-cache repository: the last path component of
// Repo() plus "_cache". No Kubernetes name contains "_", so it is never another
// App's image repository, as PriorCacheRepo is for an App named <name>-cache
// (w5/m135).
func (id Identity) CacheRepo() string { return id.Repo() + "_cache" }

// PriorCacheRepo is CacheRepo's name before w5/m135, Repo() plus "-cache": the
// image repository of an App named <name>-cache when one exists. It exists only
// so this App can give back its own claim on that name, and nothing more.
func (id Identity) PriorCacheRepo() string { return id.Repo() + "-cache" }

// ZotUsername is the htpasswd user for this App's repository ACL.
func (id Identity) ZotUsername() string {
	if !id.Scoped() {
		return "app-" + id.Name
	}
	return "app-" + id.Workspace + "-" + id.Name
}

// BuildCacheUser is the Wasabi IAM user whose key holds one workspace's build
// caches, "bc-<workspace>", and so the top-level prefix those caches live
// under: the user's policy reaches only "${aws:username}/" in the bucket
// (infra/wasabi/build-cache-workspace-policy.json). Its "bc-" keeps it apart
// from the workspace's backup user, which IAM's one account-wide namespace
// names after the bare workspace.
func BuildCacheUser(workspace string) string { return "bc-" + workspace }

// BuildCacheRoot is the object-key prefix, with its trailing slash, that every
// BEX_BUILD_CACHE=s3 cache of one App lifetime lives under (w9/m492):
// "bc-<workspace>/<app-uid>/", or "<app-uid>/" for an unlabeled App. It is
// keyed by the App's UID rather than its name, so an App recreated under the
// same name starts cold instead of inheriting a deleted App's layers, and
// deleting the App removes exactly this prefix. A workspace's caches share
// its BuildCacheUser's prefix, the only one that workspace's own key reaches.
// Empty when the UID is.
func (id Identity) BuildCacheRoot(appUID string) string {
	if appUID == "" {
		return ""
	}
	if !id.Scoped() {
		return appUID + "/"
	}
	return BuildCacheUser(id.Workspace) + "/" + appUID + "/"
}

// LegacyBuildCacheRoot is where BuildCacheRoot was before workspace keys,
// "<workspace>/<app-uid>/". Nothing writes it any more; it exists so App
// deletion can still remove it while the bucket-wide key that reaches it
// remains, and the bucket's 30-day expiry removes the rest. Empty for an
// unlabeled App, whose root never moved, and when the UID is empty.
func (id Identity) LegacyBuildCacheRoot(appUID string) string {
	if appUID == "" || !id.Scoped() {
		return ""
	}
	return id.Workspace + "/" + appUID + "/"
}

// PullSecretName is the kubernetes.io/dockerconfigjson Secret in the App
// namespace (and its build-namespace mirror). Truncated to 253 with a stable
// hash suffix when the concatenated name would overflow.
func (id Identity) PullSecretName() string {
	raw := "reg-pull-" + id.Name
	if id.Scoped() {
		raw = "reg-pull-" + id.Workspace + "-" + id.Name
	}
	return secretName(raw, id.Workspace, id.Name)
}

// StaticAppPrefix is the object-key prefix root (no revision, no trailing
// slash) this App publishes under.
func (id Identity) StaticAppPrefix() string {
	if !id.Scoped() {
		return id.Name
	}
	return id.Workspace + "/" + id.Name
}

// StaticPublishUser is the Wasabi IAM user whose key publishes one workspace's
// static sites, "st-<workspace>", and so the top-level prefix those sites live
// under: the user's policy reaches only "${aws:username}/" in the bucket
// (infra/wasabi/static-publish-workspace-policy.json). Its "st-" keeps it apart
// from the workspace's backup user, which IAM's one account-wide namespace
// names after the bare workspace.
func StaticPublishUser(workspace string) string { return "st-" + workspace }

// OwnStatic is id with its static prefixes under its workspace's own root, the
// only one the workspace's own key reaches: "st-<workspace>/<name>/<revision>/"
// (docs/ADR029-static-sites.md § Workspace publishing keys). An unlabeled App
// has no such root and stays as it is.
func (id Identity) OwnStatic() Identity {
	if !id.Scoped() {
		return id
	}
	return ForApp(id.Name, StaticPublishUser(id.Workspace))
}

// InOwnStatic reports whether prefix lies under this App's own root
// (OwnStatic).
func (id Identity) InOwnStatic(prefix string) bool {
	return id.Scoped() && strings.HasPrefix(prefix, id.OwnStatic().StaticAppPrefix()+"/")
}

// OwnsStatic reports whether revisionPrefix is a revision's under one of the
// roots this App has or had: "<workspace>/<name>/", its own (OwnStatic), or the
// bare "<name>/", which holds what it published before it got its workspace label
// (docs/ADR074).
func (id Identity) OwnsStatic(revisionPrefix string) bool {
	revision := path.Base(revisionPrefix)
	return revisionPrefix == id.StaticPrefix(revision) || revisionPrefix == id.OwnStatic().StaticPrefix(revision) ||
		revisionPrefix == ForApp(id.Name, "").StaticPrefix(revision)
}

// StaticPrefix is the full object-key prefix a revision publishes under,
// including the trailing slash: "<app-prefix>/<revision>/".
func (id Identity) StaticPrefix(revision string) string {
	if revision == "" {
		revision = "latest"
	}
	return id.StaticAppPrefix() + "/" + revision + "/"
}

// StaticVariantPrefix is where a publish stores the br and gzip variants of a
// revision's large compressible files (w6/m744, docs/ADR029-static-sites.md §
// Brotli bounds): the revision prefix with ".encoded" on its last segment,
// "tea-x/web/rev-7/" → "tea-x/web/rev-7.encoded/". It sits beside the
// revision, so no request path can name a variant (the static server builds
// keys under the revision prefix only), and under the App's prefix, so the
// delete-time purge removes it. It is no revision prefix, so no rollback
// copies it as one.
func StaticVariantPrefix(revisionPrefix string) string {
	return strings.TrimSuffix(revisionPrefix, "/") + ".encoded/"
}

// StaticManifestName is the name of a revision's manifest, the list of its
// files and stored variants (w37/m1137, docs/ADR029-static-sites.md §
// Revision manifest), under its StaticVariantPrefix beside the variants' br/
// and gzip/ trees.
const StaticManifestName = "manifest.gz"

// StaticManifestKey is where a publish stores the manifest of a revision:
// "tea-x/web/rev-7/" → "tea-x/web/rev-7.encoded/manifest.gz". Under the
// variant prefix, no request path names it, and the purge removes it.
func StaticManifestKey(revisionPrefix string) string {
	return StaticVariantPrefix(revisionPrefix) + StaticManifestName
}

// StaticLateManifestName is the name of a revision's late manifest
// (w8-routine/m1003, docs/ADR029-static-sites.md § Images left), beside the
// first: the list of the image forms made after the publish, stored once they all
// are. It sorts before their trees, so a listing of the prefix that finds it
// goes on to find every form it names.
const StaticLateManifestName = "late.gz"

// StaticLateManifestKey is where the late manifest of a revision is stored.
func StaticLateManifestKey(revisionPrefix string) string {
	return StaticVariantPrefix(revisionPrefix) + StaticLateManifestName
}

// ServedStaticPrefix is the object-key prefix a published static revision is
// served from: the one its publish recorded in status, else the bare
// "<name>/<revision>/" of a site published before status recorded one
// (docs/ADR074). Empty when nothing was published.
func ServedStaticPrefix(statusPrefix, name, activeRevision string) string {
	if statusPrefix != "" {
		return statusPrefix
	}
	if activeRevision == "" {
		return ""
	}
	return ForApp(name, "").StaticPrefix(activeRevision)
}

// AppLevelPrefix strips the trailing revision segment from a full static
// prefix ("tea-x/web/rev-7/" → "tea-x/web/", "web/rev-7/" → "web/").
func AppLevelPrefix(revisionPrefix string) string {
	p := strings.Trim(revisionPrefix, "/")
	if p == "" {
		return ""
	}
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i] + "/"
	}
	return p + "/"
}

// PurgePrefixes are the S3 prefix roots a delete-time purge must remove: this
// App's own prefix and the app level of the recorded published prefix, which
// differs for an App labeled after it was published.
func (id Identity) PurgePrefixes(publishedPrefix string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		if !strings.HasSuffix(p, "/") {
			p += "/"
		}
		if _, ok := seen[p]; ok {
			return
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	add(id.StaticAppPrefix() + "/")
	if publishedPrefix != "" {
		add(AppLevelPrefix(publishedPrefix))
	}
	return out
}

func secretName(raw string, parts ...string) string {
	raw = strings.ToLower(raw)
	if len(raw) <= maxSecretName && isDNSSubdomain(raw) {
		return raw
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	suffix := fmt.Sprintf("%x", sum[:hashLength/2])
	maxBase := max(maxSecretName-1-len(suffix), 1)
	if len(raw) > maxBase {
		raw = raw[:maxBase]
	}
	raw = strings.TrimRight(raw, "-.")
	return raw + "-" + suffix
}

func isDNSSubdomain(s string) bool {
	if s == "" || len(s) > maxSecretName {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == '-' && i > 0 && i < len(s)-1:
		default:
			return false
		}
	}
	return true
}
