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
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const buildCacheMinterName = "bex-build-cache-minter"

// BuildCacheSecretName is the build-namespace Secret holding one workspace's
// own build-cache key, which reaches only identity.BuildCacheUser's prefix.
func BuildCacheSecretName(workspace string) string { return "build-cache-" + workspace }

// BuildCacheCredentials mints each workspace's build-cache key, for every
// workspace with a source-built App (docs/ADR060 D3, the credential boundary).
// A build that finds no key kicks it and runs uncached.
type BuildCacheCredentials = WorkspaceKeys[buildCacheKeys]

type buildCacheKeys struct{}

var buildCacheKeySpec = &workspaceKeySpec{
	name: "build-cache key", logger: "build-cache-credentials",
	minter: buildCacheMinterName, created: "app.bex.co/build-cache-key-created",
	userPrefix: identity.BuildCacheUser(""), secret: BuildCacheSecretName,
	needs: func(app *appv1alpha1.App) bool { return app.Spec.Repo != "" },
	ready: prometheus.NewDesc(
		"bex_build_cache_minter_ready",
		"1 when bex-system/bex-build-cache-minter can mint workspace build-cache keys (it exists, names Wasabi IAM, a policy and a key), 0 otherwise. Exported only where builds hold workspace keys (BEX_BUILD_CACHE_KEYS=workspace).",
		nil, nil,
	),
	pending: prometheus.NewDesc(
		"bex_build_cache_key_pending_seconds",
		"How long the workspace that has waited longest for its own build-cache key has waited; its builds run uncached meanwhile. 0 when none waits, and on a replica that is not the leader. Exported only where builds hold workspace keys.",
		nil, nil,
	),
}

func (buildCacheKeys) spec() *workspaceKeySpec { return buildCacheKeySpec }
