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

package identity

import (
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestLegacyByteIdentity(t *testing.T) {
	id := ForApp("hello", "")
	if id.Scoped() {
		t.Fatal("unlabeled App must not be scoped")
	}
	if got, want := id.Repo(), "hello"; got != want {
		t.Errorf("Repo = %q, want %q", got, want)
	}
	if got, want := id.ZotUsername(), "app-hello"; got != want {
		t.Errorf("ZotUsername = %q, want %q", got, want)
	}
	if got, want := id.PullSecretName(), "reg-pull-hello"; got != want {
		t.Errorf("PullSecretName = %q, want %q", got, want)
	}
	if got, want := id.StaticPrefix("rev-7"), "hello/rev-7/"; got != want {
		t.Errorf("StaticPrefix = %q, want %q", got, want)
	}
	if got, want := id.CacheRepo(), "hello_cache"; got != want {
		t.Errorf("CacheRepo = %q, want %q", got, want)
	}
	if id.DualRead() {
		t.Error("unlabeled App must not dual-read")
	}
	if got, want := id.Key(), "hello"; got != want {
		t.Errorf("Key = %q, want %q", got, want)
	}
}

func TestWorkspaceScopedFormats(t *testing.T) {
	const ws = "tea-c185th5c2rvvnhbfiltg"
	id := ForApp("hello", ws)
	if !id.Scoped() {
		t.Fatal("labeled App must be scoped")
	}
	if got, want := id.Repo(), ws+"/hello"; got != want {
		t.Errorf("Repo = %q, want %q", got, want)
	}
	if got, want := id.ZotUsername(), "app-"+ws+"-hello"; got != want {
		t.Errorf("ZotUsername = %q, want %q", got, want)
	}
	if got, want := id.PullSecretName(), "reg-pull-"+ws+"-hello"; got != want {
		t.Errorf("PullSecretName = %q, want %q", got, want)
	}
	if got, want := id.StaticPrefix("rev-7"), ws+"/hello/rev-7/"; got != want {
		t.Errorf("StaticPrefix = %q, want %q", got, want)
	}
	if got, want := id.CacheRepo(), ws+"/hello_cache"; got != want {
		t.Errorf("CacheRepo = %q, want %q — last-component _cache, not a third segment", got, want)
	}
	if got, want := id.LegacyRepo(), "hello"; got != want {
		t.Errorf("LegacyRepo = %q, want %q", got, want)
	}
	if !id.DualRead() {
		t.Error("labeled untombstoned App must dual-read")
	}
	id.Tombstoned = true
	if id.DualRead() {
		t.Error("tombstoned App must not dual-read")
	}
}

func TestSameNameDifferentWorkspacesAreDisjoint(t *testing.T) {
	a := ForApp("web", "tea-aaaaaaaaaaaaaaaaaaaa")
	b := ForApp("web", "tea-bbbbbbbbbbbbbbbbbbbb")
	if a.Repo() == b.Repo() || a.ZotUsername() == b.ZotUsername() || a.PullSecretName() == b.PullSecretName() {
		t.Fatalf("same App name in two workspaces collided: a=%+v b=%+v", a, b)
	}
	if a.StaticPrefix("rev-1") == b.StaticPrefix("rev-1") {
		t.Fatal("static prefixes collided")
	}
	if a.CacheRepo() == b.CacheRepo() {
		t.Fatal("cache repos collided")
	}
}

func TestPullSecretNameTruncatesOverlong(t *testing.T) {
	long := strings.Repeat("n", 250)
	id := ForApp(long, "tea-c185th5c2rvvnhbfiltg")
	got := id.PullSecretName()
	if len(got) > maxSecretName {
		t.Errorf("PullSecretName length %d exceeds %d: %q", len(got), maxSecretName, got)
	}
	other := ForApp(long+"x", "tea-c185th5c2rvvnhbfiltg")
	if got == other.PullSecretName() {
		t.Error("truncated names for distinct identities must not collide")
	}
}

func TestAppLevelPrefix(t *testing.T) {
	cases := []struct{ in, want string }{
		{"web/rev-7/", "web/"},
		{"tea-x/web/rev-7/", "tea-x/web/"},
		{"web/", "web/"},
		{"", ""},
	}
	for _, c := range cases {
		if got := AppLevelPrefix(c.in); got != c.want {
			t.Errorf("AppLevelPrefix(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPurgePrefixesTombstoneAddsLegacy(t *testing.T) {
	id := ForApp("web", "tea-aaaaaaaaaaaaaaaaaaaa")
	got := id.PurgePrefixes(id.StaticPrefix("rev-7"))
	if len(got) != 1 || got[0] != "tea-aaaaaaaaaaaaaaaaaaaa/web/" {
		t.Errorf("untombstoned purge = %v", got)
	}
	id.Tombstoned = true
	got = id.PurgePrefixes(id.StaticPrefix("rev-7"))
	want := map[string]bool{"tea-aaaaaaaaaaaaaaaaaaaa/web/": true, "web/": true}
	if len(got) != 2 {
		t.Fatalf("tombstoned purge = %v, want 2 prefixes", got)
	}
	for _, p := range got {
		if !want[p] {
			t.Errorf("unexpected purge prefix %q", p)
		}
	}
}

func TestCharsetNoColonOrUnderscore(t *testing.T) {
	id := ForApp("hello-go", "tea-c185th5c2rvvnhbfiltg")
	for _, s := range []string{id.Repo(), id.ZotUsername(), id.PullSecretName()} {
		if strings.ContainsAny(s, ":_") {
			t.Errorf("%q contains illegal ':' or '_'", s)
		}
	}
	if strings.Contains(id.CacheRepo(), ":") {
		t.Errorf("%q contains illegal ':'", id.CacheRepo())
	}
}

// TestCacheRepoIsNeverAnAppsImageRepository (w5/m135): the cache used to be
// Repo()+"-cache", the image repository of an App named <name>-cache, and the
// two Apps' grants, revocations and deletions reached each other. App names
// are DNS labels, which never contain the "_" the cache now carries.
func TestCacheRepoIsNeverAnAppsImageRepository(t *testing.T) {
	for _, ws := range []string{"", "tea-c185th5c2rvvnhbfiltg"} {
		web, sibling := ForApp("web", ws), ForApp("web-cache", ws)
		if web.CacheRepo() == sibling.Repo() {
			t.Errorf("workspace %q: web's cache %q is web-cache's image repository", ws, web.CacheRepo())
		}
		if web.PriorCacheRepo() != sibling.Repo() {
			t.Errorf("workspace %q: PriorCacheRepo = %q, want the name web-cache owns, %q", ws, web.PriorCacheRepo(), sibling.Repo())
		}
	}
}

// w9/m492: an App lifetime's S3 build caches live under one root keyed by its
// UID, in its workspace's column, so recreation starts cold and deletion
// removes exactly that root.
func TestBuildCacheRootIsOneAppLifetime(t *testing.T) {
	if got := ForApp("web", "tea-x").BuildCacheRoot("uid-1"); got != "bc-tea-x/uid-1/" {
		t.Errorf("scoped root = %q", got)
	}
	if got := ForApp("web", "").BuildCacheRoot("uid-1"); got != "uid-1/" {
		t.Errorf("legacy root = %q", got)
	}
	if ForApp("web", "tea-x").BuildCacheRoot("uid-1") == ForApp("web", "tea-x").BuildCacheRoot("uid-2") {
		t.Error("a recreated App shares its predecessor's cache root")
	}
	// An empty UID would make the root the workspace, or the whole bucket.
	if got := ForApp("web", "tea-x").BuildCacheRoot(""); got != "" {
		t.Errorf("empty UID root = %q, want none", got)
	}
}

// A workspace's caches live under the one prefix its own key reaches
// (${aws:username}/ in infra/wasabi/build-cache-workspace-policy.json), which
// is neither another workspace's nor the layout the bucket-wide key wrote.
func TestBuildCacheRootIsTheWorkspaceKeysOwnPrefix(t *testing.T) {
	const workspace = "tea-00000000000000000001"
	root := ForApp("web", workspace).BuildCacheRoot("uid-1")
	if !strings.HasPrefix(root, BuildCacheUser(workspace)+"/") {
		t.Errorf("root %q lies outside its workspace key's prefix %q", root, BuildCacheUser(workspace)+"/")
	}
	if BuildCacheUser(workspace) == workspace {
		t.Error("the build-cache user shares the workspace backup user's name")
	}
	other := ForApp("web", "tea-00000000000000000002").BuildCacheRoot("uid-1")
	if strings.HasPrefix(other, BuildCacheUser(workspace)+"/") {
		t.Errorf("another workspace's root %q lies under %q", other, BuildCacheUser(workspace)+"/")
	}
	if got := ForApp("web", workspace).LegacyBuildCacheRoot("uid-1"); got != workspace+"/uid-1/" {
		t.Errorf("legacy root = %q", got)
	}
	if got := ForApp("web", "").LegacyBuildCacheRoot("uid-1"); got != "" {
		t.Errorf("an unlabeled App's root never moved, yet its legacy root = %q", got)
	}
	if got := ForApp("web", workspace).LegacyBuildCacheRoot(""); got != "" {
		t.Errorf("empty UID legacy root = %q, want none", got)
	}
}

// A revision's variants sit beside it, under the App's purge prefix, and are
// no revision prefix (w6/m744).
func TestStaticVariantPrefixSitsBesideTheRevisionUnderThePurge(t *testing.T) {
	id := ForApp("web", "tea-x")
	revision := id.StaticPrefix("rev-7")
	got := StaticVariantPrefix(revision)
	if got != "tea-x/web/rev-7.encoded/" {
		t.Fatalf("StaticVariantPrefix(%q) = %q", revision, got)
	}
	if strings.HasPrefix(got, revision) {
		t.Errorf("%q lies under the revision prefix %q, where a request path could name it", got, revision)
	}
	purged := false
	for _, p := range id.PurgePrefixes(revision) {
		purged = purged || strings.HasPrefix(got, p)
	}
	if !purged {
		t.Errorf("%q is outside every purge prefix %v", got, id.PurgePrefixes(revision))
	}
	if appv1alpha1.ValidStaticPublicationPrefix(got) {
		t.Errorf("%q has a revision prefix's shape, so a rollback could copy it", got)
	}
}

// A revision's manifest sits beside its variants (w37/m1137), so it too is
// outside the revision and under the purge, whether or not the prefix ends
// with a slash.
func TestStaticManifestKeySitsBesideTheVariants(t *testing.T) {
	for _, revision := range []string{"ws/app/rev-1/", "ws/app/rev-1"} {
		if got := StaticManifestKey(revision); got != "ws/app/rev-1.encoded/manifest.gz" {
			t.Errorf("StaticManifestKey(%q) = %q", revision, got)
		}
	}
	id := ForApp("web", "tea-x")
	revision := id.StaticPrefix("rev-7")
	if got := StaticManifestKey(revision); !strings.HasPrefix(got, StaticVariantPrefix(revision)) || strings.HasPrefix(got, revision) {
		t.Errorf("StaticManifestKey(%q) = %q, want it under the variant prefix and outside the revision", revision, got)
	}
}
