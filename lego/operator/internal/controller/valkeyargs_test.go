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

package controller

import (
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A plain unit test (not the envtest Ginkgo suite): valkeyArgs is a pure function,
// so its persistence/eviction mapping is verifiable without a control plane.
func TestValkeyArgs(t *testing.T) {
	plan := tiers.ValkeyTier{Memory: "256Mi", StorageGB: 1} // 256*1024*1024 = 268435456 bytes

	t.Run("empty spec preserves the prior default (appendonly yes, no maxmemory)", func(t *testing.T) {
		args := valkeyArgs(appv1alpha1.KeyValueSpec{}, plan, "")
		if !hasArgPair(args, "--appendonly", "yes") {
			t.Errorf("want --appendonly yes, got %v", args)
		}
		if slices.Contains(args, "--maxmemory") || slices.Contains(args, "--maxmemory-policy") {
			t.Errorf("empty MaxmemoryPolicy must not set maxmemory, got %v", args)
		}
	})

	t.Run("persistence off disables AOF and RDB", func(t *testing.T) {
		args := valkeyArgs(appv1alpha1.KeyValueSpec{PersistenceMode: "off"}, plan, "")
		if !hasArgPair(args, "--appendonly", "no") || !hasArgPair(args, "--save", "") {
			t.Errorf("want --appendonly no + --save \"\", got %v", args)
		}
	})

	t.Run("snapshot keeps RDB but no AOF", func(t *testing.T) {
		args := valkeyArgs(appv1alpha1.KeyValueSpec{PersistenceMode: "snapshot"}, plan, "")
		if !hasArgPair(args, "--appendonly", "no") {
			t.Errorf("want --appendonly no, got %v", args)
		}
		if slices.Contains(args, "--save") {
			t.Errorf("snapshot must not clear save points, got %v", args)
		}
	})

	t.Run("maxmemory policy sets the budget to 80% of plan RAM", func(t *testing.T) {
		args := valkeyArgs(appv1alpha1.KeyValueSpec{MaxmemoryPolicy: "allkeys-lru"}, plan, "")
		if !hasArgPair(args, "--maxmemory-policy", "allkeys-lru") {
			t.Errorf("want --maxmemory-policy allkeys-lru, got %v", args)
		}
		// 268435456 * 4 / 5 = 214748364
		if !hasArgPair(args, "--maxmemory", "214748364") {
			t.Errorf("want --maxmemory 214748364 (80%% of 256Mi), got %v", args)
		}
	})

	// The tenant's password rides an explicit default-user ACL that lacks every
	// @admin verb (a bare --requirepass would leave it +@all), and the control
	// plane's clients log in as their own user, so the tenant restriction can't
	// lock the persistence handoff, exporter or backups out.
	t.Run("tenant ACL is first and drops @admin; the platform user owns its own password", func(t *testing.T) {
		args := valkeyArgs(appv1alpha1.KeyValueSpec{}, plan, "")
		rule := valkeyTenantUserRule(kvDefaultUser, ">$(VALKEY_PASSWORD)")
		if len(args) < 1+len(rule) || args[0] != "--user" || !slices.Equal(args[1:1+len(rule)], rule) {
			t.Fatalf("want --user %v first, got %v", rule, args)
		}
		if slices.Contains(args, "--requirepass") {
			t.Errorf("a bare --requirepass would leave the default user +@all: %v", args)
		}
		if all, admin := slices.Index(rule, "+@all"), slices.Index(rule, "-@admin"); all < 0 || admin < all {
			t.Errorf("default user must grant +@all and then drop @admin: %v", rule)
		}
		for _, readOnly := range []string{"+config|get", "+client|list", "+slowlog|get", "+slowlog|len"} {
			if !slices.Contains(rule, readOnly) {
				t.Errorf("default user lost read-only introspection %s: %v", readOnly, rule)
			}
		}
		platform := valkeyPlatformUserRule("$(" + kvPlatformPasswordEnv + ")")
		rest := args[1+len(rule):]
		if len(rest) < 1+len(platform) || rest[0] != "--user" || !slices.Equal(rest[1:1+len(platform)], platform) {
			t.Fatalf("want --user %v second, got %v", platform, args)
		}
		if platform[0] != kvPlatformUser || !slices.Contains(platform, "+@all") {
			t.Errorf("platform user rule = %v", platform)
		}
	})
}

// TestValkeyArgsInMemory: Render's Free Key Value (w4/m726) has no volume, so
// its server persists nothing whatever the spec says, and the plan's 25 MB is
// its whole budget; a Free store with a volume keeps both as before.
func TestValkeyArgsInMemory(t *testing.T) {
	free := tiers.Valkey.ForStore("free", 0)
	for _, mode := range []string{"", "journal-snapshot", "snapshot", "off"} {
		args := valkeyArgs(appv1alpha1.KeyValueSpec{PersistenceMode: mode, MaxmemoryPolicy: "allkeys-lru"}, free, "")
		if !hasArgPair(args, "--appendonly", "no") || !hasArgPair(args, "--save", "") {
			t.Errorf("mode %q: want --appendonly no + --save \"\", got %v", mode, args)
		}
		if !hasArgPair(args, "--maxmemory", "26214400") {
			t.Errorf("mode %q: want --maxmemory 26214400 (25Mi), got %v", mode, args)
		}
	}
	older := tiers.Valkey.ForStore("free", 1)
	if args := valkeyArgs(appv1alpha1.KeyValueSpec{PersistenceMode: "journal-snapshot", MaxmemoryPolicy: "allkeys-lru"}, older, ""); !hasArgPair(args, "--appendonly", "yes") || !hasArgPair(args, "--maxmemory", "107374182") {
		t.Errorf("a Free store with a volume keeps its journal and 80%% of 128Mi, got %v", args)
	}
}

// hasArgPair reports whether args carries flag followed by value.
func hasArgPair(args []string, flag, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag && args[i+1] == value {
			return true
		}
	}
	return false
}
