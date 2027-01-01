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

package registry

import (
	"encoding/json"
	"reflect"
	"slices"
)

// The Zot config document. The operator owns only parts of it — the storage
// policy, the builder grants, and one ACL entry per tenant repository — so
// every read-modify-write below edits a decoded map[string]any rather than
// round-tripping through the typed base config: a typed round-trip would
// silently erase every field this package does not model (extensions, TLS,
// alternate auth backends, storage drivers) on the next reconcile.
//
// The typed shape at the bottom of this file therefore has exactly one job:
// producing the canonical document the operator installs and migrates toward.
const (
	// zotConfigKey is the data key of the Zot config Secret.
	zotConfigKey = "config.json"

	zotActionRead   = "read"
	zotActionCreate = "create"
	zotActionUpdate = "update"
	zotActionDelete = "delete"

	// zotBuilderUser is the platform's registry identity, which reaches every
	// repository: the operator itself authenticates as it, and no build does
	// where each App has a credential of its own.
	zotBuilderUser = "bex-builder"

	// zotKpackBuilderUser is the identity kpack's controller publishes the
	// shared builder image with. platformBuilderRepository is the only
	// repository that grants it anything. scripts/registry-secrets.sh mints it.
	zotKpackBuilderUser = "bex-kpack-builder"

	// defaultRetentionCount is the image history kept per repository when
	// BEX_ZOT_RETENTION_COUNT is unset.
	defaultRetentionCount = 5
	// LiveTagPrefix marks a manifest a release has run on (the operator pushes
	// it as live-<generation> on promotion). Retention keeps the newest
	// liveRetentionCount of them per repository on top of the pushed window,
	// so a run of builds that never go live cannot evict the image a running
	// service needs to reschedule (2026-10-24 beancount.io outage), and recent
	// rollback targets survive with it. An App whose workspace plan sets how
	// many builds it keeps (appv1alpha1.LabelKeptBuilds, w7/m429) has that
	// count plus the serving build in place of liveRetentionCount
	// (keptBuildsPolicies, w41/m5).
	//
	// Its keepTags entry must come BEFORE the catch-all (zotKeepTags). Zot
	// gives a tag to the first entry whose pattern matches and counts inside
	// that entry's own group, so behind `.*` the live rule never saw a tag:
	// a repository kept its five newest tags of any kind, and five builds
	// that failed at startup removed the image the live release ran on
	// (w8/m156, 2026-11-11: a Free service was down for 12 minutes at its
	// next wake). scripts/verify-zot-retention.py runs both orders on a real
	// Zot.
	LiveTagPrefix      = "live-"
	liveRetentionCount = 10

	// SourceTagPrefix marks a buildpack build's source image, the build
	// clone's checkout that kpack builds from (w41/m14). Its keepTags entry
	// also comes before the catch-all, so source tags count in a group of
	// their own and never take the place of a build a rollback reaches. The
	// newest sourceRetentionCount stay: the serving release's and one newer,
	// since kpack reads the serving release's source again when it rebuilds
	// its Image for a new builder.
	SourceTagPrefix      = "source-"
	sourceRetentionCount = 2

	// ZotGCDelay is how long an untagged/dangling blob survives before garbage
	// collection may remove it. It MUST stay above the worst-case push duration
	// or GC can delete blobs belonging to a push that is still in flight
	// (docs/ADR060 D4). The bound that matters is the build Job's own deadline,
	// since a push cannot outlive the build that produces it — the invariant
	// ZotGCDelay >= build.BuildTimeout is asserted by gc_invariant_test.go, so
	// neither value can drift away from the other unnoticed.
	// Pinned explicitly rather than left to Zot, whose GC defaults change.
	// Exported only so that invariant test can live in the external
	// registry_test package: build now imports registry for the shared
	// cluster-local host predicate, so an in-package test importing build
	// would close an import cycle.
	ZotGCDelay = "3h"
	// gcInterval is how often GC runs; equal to the delay by design, so a blob
	// is examined at most one interval after it becomes eligible.
	zotGCInterval = ZotGCDelay

	// ZotHTTPReadTimeout and ZotHTTPWriteTimeout bound a single registry HTTP
	// request/response (such as nerdctl push streaming a 10 GiB sandbox rootfs
	// layer in one monolithic PUT, w3-routine/m807). Zot's 60s default cut a
	// 10 GiB layer upload at ~8.5 GiB (~145 MiB/s) with "i/o timeout" -> HTTP
	// 500. 10m matches opensandbox-controller's --commit-job-timeout and
	// bex-api's LongResumeWait while keeping a finite bound for in-cluster
	// clients.
	ZotHTTPReadTimeout  = "10m"
	ZotHTTPWriteTimeout = "10m"
)

var (
	// zotReadWriteActions is a tenant's grant on its own repository: its build
	// pushes there and its kubelet pulls from there.
	zotReadWriteActions = []string{zotActionRead, zotActionCreate, zotActionUpdate, zotActionDelete}

	// zotPushActions is the grant of an identity that publishes images and
	// deletes none: the kpack builder's and the sandbox importer's.
	zotPushActions = []string{zotActionRead, zotActionCreate, zotActionUpdate}

	// zotReadOnlyActions is a snapshot consumer's grant. The commit Job pushes
	// sandbox rootfs snapshots as SandboxCommitterUser, so no tenant identity
	// ever needs write.
	zotReadOnlyActions = []string{zotActionRead}
)

// -- accessors ----------------------------------------------------------------

// zotAccessControl returns data's http.accessControl block, or nil when absent.
// It never mutates data, so predicates cannot disturb the document they read.
func zotAccessControl(data map[string]any) map[string]any {
	httpBlock, _ := data["http"].(map[string]any)
	ac, _ := httpBlock["accessControl"].(map[string]any)
	return ac
}

// zotHTTPFor returns data's http block, creating it when absent. Mutations to
// the result reach data.
func zotHTTPFor(data map[string]any) map[string]any {
	httpBlock, ok := data["http"].(map[string]any)
	if !ok {
		httpBlock = map[string]any{}
		data["http"] = httpBlock
	}
	return httpBlock
}

// zotAccessControlFor returns data's http.accessControl block, creating the
// intermediate maps as needed. Mutations to the result reach data.
func zotAccessControlFor(data map[string]any) map[string]any {
	httpBlock := zotHTTPFor(data)
	ac, ok := httpBlock["accessControl"].(map[string]any)
	if !ok {
		ac = map[string]any{}
		httpBlock["accessControl"] = ac
	}
	return ac
}

// zotRepos returns data's repository ACL map, or nil when absent. Read-only.
func zotRepos(data map[string]any) map[string]any {
	repos, _ := zotAccessControl(data)["repositories"].(map[string]any)
	return repos
}

// zotReposFor returns data's repository ACL map, creating it as needed.
// Mutations to the result reach data.
func zotReposFor(data map[string]any) map[string]any {
	ac := zotAccessControlFor(data)
	repos, ok := ac["repositories"].(map[string]any)
	if !ok {
		repos = map[string]any{}
		ac["repositories"] = repos
	}
	return repos
}

// sameStrings reports whether a JSON-decoded list holds exactly want, in any
// order. want must be duplicate-free.
func sameStrings(got []any, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for _, w := range want {
		if !slices.Contains(got, any(w)) {
			return false
		}
	}
	return true
}

func anySlice(values []string) []any {
	out := make([]any, len(values))
	for i, v := range values {
		out[i] = v
	}
	return out
}

// -- repository ACLs ----------------------------------------------------------

// zotGrant is one user's actions on a repository.
type zotGrant struct {
	user    string
	actions []string
}

// zotRepoGrantsWith reports whether repo's ACL grants user exactly actions,
// plus each of extra (the platform's own grants on that repository), and
// nothing else. Exactness is the tenant-isolation property: an extra user on a
// repository is a cross-tenant grant and an extra action is an unintended
// privilege, so either must be repaired rather than accepted as converged.
func zotRepoGrantsWith(data map[string]any, repo, user string, actions []string, extra []zotGrant) bool {
	entry, _ := zotRepos(data)[repo].(map[string]any)
	policies, _ := entry["policies"].([]any)
	want := append([]zotGrant{{user, actions}}, extra...)
	if len(policies) != len(want) {
		return false
	}
	for _, w := range want {
		found := false
		for _, p := range policies {
			policy, _ := p.(map[string]any)
			users, _ := policy["users"].([]any)
			granted, _ := policy["actions"].([]any)
			if sameStrings(users, []string{w.user}) && sameStrings(granted, w.actions) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// setZotRepoPolicy grants user exactly actions on repo, replacing whatever
// policy that repository carried.
func setZotRepoPolicy(data map[string]any, repo, user string, actions []string) {
	setZotRepoPolicyWith(data, repo, user, actions, nil)
}

// setZotRepoPolicyWith grants user exactly actions on repo, plus each of extra,
// replacing whatever policies that repository carried.
func setZotRepoPolicyWith(data map[string]any, repo, user string, actions []string, extra []zotGrant) {
	policies := make([]any, 0, 1+len(extra))
	for _, g := range append([]zotGrant{{user, actions}}, extra...) {
		policies = append(policies, map[string]any{
			"users":   []any{g.user},
			"actions": anySlice(g.actions),
		})
	}
	zotReposFor(data)[repo] = map[string]any{"policies": policies}
}

// zotHasRepo reports whether repo carries any ACL entry.
func zotHasRepo(data map[string]any, repo string) bool {
	_, ok := zotRepos(data)[repo]
	return ok
}

// zotRepoUserGrants reports whether repo already has a policy granting user
// exactly actions. Other policies on the same repo are ignored.
func zotRepoUserGrants(data map[string]any, repo, user string, actions []string) bool {
	entry, _ := zotRepos(data)[repo].(map[string]any)
	policies, _ := entry["policies"].([]any)
	for _, p := range policies {
		policy, _ := p.(map[string]any)
		users, _ := policy["users"].([]any)
		granted, _ := policy["actions"].([]any)
		if sameStrings(users, []string{user}) && sameStrings(granted, actions) {
			return true
		}
	}
	return false
}

// zotRepoHasUser reports whether any policy on repo names user.
func zotRepoHasUser(data map[string]any, repo, user string) bool {
	entry, _ := zotRepos(data)[repo].(map[string]any)
	policies, _ := entry["policies"].([]any)
	for _, p := range policies {
		policy, _ := p.(map[string]any)
		users, _ := policy["users"].([]any)
		if slices.Contains(users, any(user)) {
			return true
		}
	}
	return false
}

// addZotRepoUser appends a policy granting user actions on repo. Existing
// policies stay.
func addZotRepoUser(data map[string]any, repo, user string, actions []string) {
	entry, _ := zotReposFor(data)[repo].(map[string]any)
	if entry == nil {
		setZotRepoPolicy(data, repo, user, actions)
		return
	}
	policies, _ := entry["policies"].([]any)
	entry["policies"] = append(policies, map[string]any{
		"users":   []any{user},
		"actions": anySlice(actions),
	})
	zotReposFor(data)[repo] = entry
}

// dropZotRepoUser takes user off repo's policies when it holds one, leaving
// other users' policies there, and reports whether it did. The platform
// builder repository is never touched.
func dropZotRepoUser(data map[string]any, repo, user string) bool {
	if repo == platformBuilderRepository || !zotRepoHasUser(data, repo, user) {
		return false
	}
	removeZotRepoUser(data, repo, user)
	return true
}

// removeZotRepoUser drops every policy that names user from repo. The
// repository entry is deleted when no policies remain.
func removeZotRepoUser(data map[string]any, repo, user string) {
	entry, _ := zotRepos(data)[repo].(map[string]any)
	if entry == nil {
		return
	}
	policies, _ := entry["policies"].([]any)
	kept := make([]any, 0, len(policies))
	for _, p := range policies {
		policy, _ := p.(map[string]any)
		users, _ := policy["users"].([]any)
		if slices.Contains(users, any(user)) {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		delete(zotRepos(data), repo)
		return
	}
	entry["policies"] = kept
	zotRepos(data)[repo] = entry
}

// -- platform grants ----------------------------------------------------------

// zotHasBuilderAdminPolicy reports whether zotBuilderUser holds the global
// actions buildkitd and cosign need. A ** repository policy is not sufficient:
// Zot applies only the longest repository match, so an exact per-App rule
// shadows the builder's ** rule.
func zotHasBuilderAdminPolicy(data map[string]any) bool {
	admin, _ := zotAccessControl(data)["adminPolicy"].(map[string]any)
	users, _ := admin["users"].([]any)
	actions, _ := admin["actions"].([]any)
	if !slices.Contains(users, any(zotBuilderUser)) {
		return false
	}
	for _, action := range zotReadWriteActions {
		if !slices.Contains(actions, any(action)) {
			return false
		}
	}
	return true
}

// setZotBuilderAdminPolicy installs the canonical global builder grant.
// zot-config is operator-managed, so this policy is authoritative.
func setZotBuilderAdminPolicy(data map[string]any) {
	zotAccessControlFor(data)["adminPolicy"] = map[string]any{
		"users":   []any{zotBuilderUser},
		"actions": anySlice(zotReadWriteActions),
	}
}

// zotHasPlatformBuilderPolicy reports whether every authenticated identity can
// pull the shared kpack builder, and zotKpackBuilderUser alone can push it. App
// builds authenticate as app-<name>, so their repository-scoped credential must
// cover this one platform input as well as their own output repository.
func zotHasPlatformBuilderPolicy(data map[string]any) bool {
	entry, _ := zotRepos(data)[platformBuilderRepository].(map[string]any)
	actions, _ := entry["defaultPolicy"].([]any)
	return sameStrings(actions, zotReadOnlyActions) &&
		zotRepoGrantsWith(data, platformBuilderRepository, zotKpackBuilderUser, zotPushActions, nil)
}

// setZotPlatformBuilderPolicy installs the exact rule for the shared kpack
// builder repository: zotKpackBuilderUser pushes, everyone else authenticated
// reads. No tenant identity can create, update, or delete the builder image.
func setZotPlatformBuilderPolicy(data map[string]any) {
	setZotRepoPolicy(data, platformBuilderRepository, zotKpackBuilderUser, zotPushActions)
	entry, _ := zotRepos(data)[platformBuilderRepository].(map[string]any)
	entry["defaultPolicy"] = anySlice(zotReadOnlyActions)
}

// zotKeepTags is a repository's retention: the newest live live- tags, the
// newest sourceRetentionCount source- tags, then the newest retentionCount of
// every other tag. The order is the rule (see LiveTagPrefix). Every count
// must be positive: Zot reads a zero count as no count rule at all and keeps
// every tag the pattern matches.
func zotKeepTags(live, retentionCount int) []zotKeepTag {
	return []zotKeepTag{{
		Patterns:                []string{"^" + LiveTagPrefix + ".*"},
		MostRecentlyPushedCount: live,
	}, {
		Patterns:                []string{"^" + SourceTagPrefix + ".*"},
		MostRecentlyPushedCount: sourceRetentionCount,
	}, {
		Patterns:                []string{".*"},
		MostRecentlyPushedCount: retentionCount,
	}}
}

// zotStorageFor is the operator-owned storage block: GC, and retention with
// kept (the per-plan policies, keptBuildsPolicies) ahead of the catch-all
// "**" policy every other repository falls to. Zot applies to a repository
// the FIRST policy one of whose globs matches it (pkg/retention
// policyManager.getRepoPolicy), so the catch-all must come last.
func zotStorageFor(retentionCount int, kept []zotRetentionPolicy) zotStorage {
	return zotStorage{
		RootDirectory: "/var/lib/registry",
		Dedupe:        true,
		GC:            true,
		GCDelay:       ZotGCDelay,
		GCInterval:    zotGCInterval,
		Retention: zotRetention{
			Policies: append(slices.Clone(kept), zotRetentionPolicy{
				Repositories:   []string{"**"},
				DeleteUntagged: true,
				KeepTags:       zotKeepTags(liveRetentionCount, retentionCount),
			}),
		},
	}
}

// setZotStorage replaces the operator-owned storage block, reporting whether
// anything moved. Returning false keeps the caller from rewriting a converged
// Secret, which Go's randomized map ordering would otherwise do on every pass.
func setZotStorage(data, desired map[string]any) bool {
	if current, _ := data["storage"].(map[string]any); reflect.DeepEqual(current, desired) {
		return false
	}
	data["storage"] = desired
	return true
}

// setZotHTTPTimeouts converges http.readTimeout and http.writeTimeout onto
// existing zot-config Secrets without disturbing other http fields, returning
// true only when either value moved.
func setZotHTTPTimeouts(data map[string]any) bool {
	httpBlock := zotHTTPFor(data)
	changed := false
	if got, _ := httpBlock["readTimeout"].(string); got != ZotHTTPReadTimeout {
		httpBlock["readTimeout"] = ZotHTTPReadTimeout
		changed = true
	}
	if got, _ := httpBlock["writeTimeout"].(string); got != ZotHTTPWriteTimeout {
		httpBlock["writeTimeout"] = ZotHTTPWriteTimeout
		changed = true
	}
	return changed
}

// -- canonical base config ----------------------------------------------------

// The typed canonical document. Used only to PRODUCE config bytes — never to
// parse an existing config, which would drop the fields it does not model.
type (
	zotKeepTag struct {
		Patterns                []string `json:"patterns"`
		MostRecentlyPushedCount int      `json:"mostRecentlyPushedCount"`
	}
	zotRetentionPolicy struct {
		Repositories   []string     `json:"repositories"`
		DeleteUntagged bool         `json:"deleteUntagged"`
		KeepTags       []zotKeepTag `json:"keepTags"`
	}
	zotRetention struct {
		DryRun   bool                 `json:"dryRun"`
		Policies []zotRetentionPolicy `json:"policies"`
	}
	zotStorage struct {
		RootDirectory string       `json:"rootDirectory"`
		Dedupe        bool         `json:"dedupe"`
		GC            bool         `json:"gc"`
		GCDelay       string       `json:"gcDelay"`
		GCInterval    string       `json:"gcInterval"`
		Retention     zotRetention `json:"retention"`
	}
	zotScrub struct {
		Enable   bool   `json:"enable"`
		Interval string `json:"interval"`
	}
	zotExtensions struct {
		Scrub zotScrub `json:"scrub"`
	}
	zotHTPasswdAuth struct {
		Path string `json:"path"`
	}
	zotAuth struct {
		HTPasswd zotHTPasswdAuth `json:"htpasswd"`
	}
	zotPolicy struct {
		Users   []string `json:"users"`
		Actions []string `json:"actions"`
	}
	zotRepoACL struct {
		Policies      []zotPolicy `json:"policies"`
		DefaultPolicy []string    `json:"defaultPolicy,omitempty"`
	}
	zotAccessControlBlock struct {
		Repositories map[string]zotRepoACL `json:"repositories"`
		AdminPolicy  zotPolicy             `json:"adminPolicy"`
	}
	zotHTTPBlock struct {
		Address       string                `json:"address"`
		Port          string                `json:"port"`
		Compat        []string              `json:"compat"`
		ReadTimeout   string                `json:"readTimeout"`
		WriteTimeout  string                `json:"writeTimeout"`
		Auth          zotAuth               `json:"auth"`
		AccessControl zotAccessControlBlock `json:"accessControl"`
	}
	zotLogBlock struct {
		Level string `json:"level"`
	}
	zotDocument struct {
		DistSpecVersion string        `json:"distSpecVersion"`
		Storage         zotStorage    `json:"storage"`
		HTTP            zotHTTPBlock  `json:"http"`
		Log             zotLogBlock   `json:"log"`
		Extensions      zotExtensions `json:"extensions"`
	}
)

// baseZotConfig returns the operator-canonical Zot config JSON. It replaces the
// Helm-embedded configFiles stanza (removed in w7/m36). The bex-puller shared
// user is NOT present: per-App users ("app-<name>") are added dynamically.
func (c *Creds) baseZotConfig() []byte {
	c.baseOnce.Do(c.buildBaseZotConfig)
	return c.baseJSON
}

// canonicalStorage returns the decoded storage block of the canonical config —
// the one subtree the operator force-migrates onto existing configs. Callers
// treat it as immutable; it is shared across every reconcile.
func (c *Creds) canonicalStorage() map[string]any {
	c.baseOnce.Do(c.buildBaseZotConfig)
	return c.baseStorage
}

// retentionCount is the pushed window of every repository's retention:
// RetentionCount (BEX_ZOT_RETENTION_COUNT), or defaultRetentionCount.
func (c *Creds) retentionCount() int {
	if c.RetentionCount == 0 {
		return defaultRetentionCount
	}
	return c.RetentionCount
}

// buildBaseZotConfig renders the canonical document once per process. Its only
// input is RetentionCount, fixed at construction, and it would otherwise be
// rebuilt and re-marshalled on every reconcile of every App.
func (c *Creds) buildBaseZotConfig() {
	builderGrant := zotPolicy{Users: []string{zotBuilderUser}, Actions: zotReadWriteActions}

	c.baseJSON, _ = json.Marshal(zotDocument{
		DistSpecVersion: "1.1.0",
		Storage:         zotStorageFor(c.retentionCount(), nil),
		// Scrub re-verifies blob digests against their content, so silent
		// corruption surfaces as a log line rather than as a deploy pulling a
		// corrupt layer. Single-replica Zot's integrity tripwire (ADR060 D4).
		Extensions: zotExtensions{Scrub: zotScrub{Enable: true, Interval: "24h"}},
		HTTP: zotHTTPBlock{
			Address:      "0.0.0.0",
			Port:         zotHTTPPort,
			Compat:       []string{"docker2s2"},
			ReadTimeout:  ZotHTTPReadTimeout,
			WriteTimeout: ZotHTTPWriteTimeout,
			Auth:         zotAuth{HTPasswd: zotHTPasswdAuth{Path: zotHTPasswdPath}},
			AccessControl: zotAccessControlBlock{
				Repositories: map[string]zotRepoACL{
					// Anonymous access is denied by the empty defaultPolicy;
					// only the builder may reach an unclaimed repository.
					"**": {Policies: []zotPolicy{builderGrant}, DefaultPolicy: []string{}},
					platformBuilderRepository: {
						Policies:      []zotPolicy{{Users: []string{zotKpackBuilderUser}, Actions: zotPushActions}},
						DefaultPolicy: zotReadOnlyActions,
					},
				},
				AdminPolicy: builderGrant,
			},
		},
		Log: zotLogBlock{Level: "info"},
	})

	var decoded map[string]any
	_ = json.Unmarshal(c.baseJSON, &decoded)
	c.baseStorage, _ = decoded["storage"].(map[string]any)
}
