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
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// StaticPublishCredentials mints each workspace's publishing key, for every
// workspace with a static site (docs/ADR029-static-sites.md § Workspace
// publishing keys). A publish cannot go on without it, so the key is asked for
// when a site is first seen, and a publish that is early waits for it.
type StaticPublishCredentials = WorkspaceKeys[staticPublishKeys]

type staticPublishKeys struct{}

var staticPublishKeySpec = &workspaceKeySpec{
	name: "static-publish key", logger: "static-publish-credentials",
	minter: "bex-static-publish-minter", created: "app.bex.co/static-publish-key-created",
	userPrefix: identity.StaticPublishUser(""), secret: publish.WorkspaceSecretName,
	needs: func(app *appv1alpha1.App) bool { return app.Spec.Type == appv1alpha1.TypeStaticSite },
	ready: prometheus.NewDesc(
		"bex_static_publish_minter_ready",
		"1 when bex-system/bex-static-publish-minter can mint workspace publishing keys (it exists, names Wasabi IAM, a policy and a key), 0 otherwise. Exported only where static sites are published with workspace keys (BEX_STATIC_PUBLISH_KEYS=workspace).",
		nil, nil,
	),
	pending: prometheus.NewDesc(
		"bex_static_publish_key_pending_seconds",
		"How long the workspace that has waited longest for its own publishing key has waited; its static deploys and deletions wait meanwhile. 0 when none waits, and on a replica that is not the leader. Exported only where static sites are published with workspace keys.",
		nil, nil,
	),
}

func (staticPublishKeys) spec() *workspaceKeySpec { return staticPublishKeySpec }
