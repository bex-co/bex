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

package apps

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// pushdelivery.go answers a question `autoDeploy` cannot: the stored boolean is
// the user's on/off SETTING, while this is whether a push can be DELIVERED to
// bex at all for this service's specific repo (w6/m99). Reporting only the
// setting made every surface — dashboard hint, REST, GraphQL, MCP — claim "a
// push to the tracked branch redeploys automatically via the GitHub app" for a
// github.com repo the workspace's GitHub App installation does not cover, where
// GitHub never sends a push event and no deploy can ever fire.
//
// A bex extension with no Render counterpart: Render can only create a service
// from a repo its connection already covers, so the state this field describes
// is unreachable there (docs/ADR026-github-integration.md, ADR018 parity notes).
const (
	// PushDeliveryGitHubApp: this repo belongs to the workspace's GitHub App
	// installation, so a push delivers an app-signed webhook with no per-repo
	// setup — the mechanism the "via the GitHub app" copy describes.
	PushDeliveryGitHubApp = "github_app"
	// PushDeliveryManualWebhook: the service builds from a repo the GitHub App
	// cannot deliver for (a non-github.com host, no connection for the repo's
	// account, or a github.com repo outside the installation's grant). A push
	// redeploys only through a manually configured webhook.
	PushDeliveryManualWebhook = "manual_webhook"
	// PushDeliveryUnavailable: the same repos as manual_webhook, on an install
	// that rejects the shared manual webhook key (multitenant: the key has no
	// workspace binding, so every delivery is a 403). No push can reach bex, so
	// promising a webhook would lose deploys silently (w4/483). The Deploy Hook
	// still triggers a deploy.
	PushDeliveryUnavailable = "unavailable"
	// PushDeliveryNone: no repo at all (image-backed) — push-to-deploy does not
	// apply. Not "no": there is no push to deliver.
	PushDeliveryNone = "none"
	// PushDeliveryUnknown: the grant could not be determined (a GitHub failure).
	// Reported honestly rather than guessed in either direction — a wrong
	// "github_app" is the bug this file exists to fix, and a wrong
	// "manual_webhook" would send a correctly-connected user off to build a
	// webhook they don't need. Never fails the read.
	PushDeliveryUnknown = "unknown"
)

const (
	// pushDeliveryTTL bounds how stale a cached grant answer may be. The check
	// costs GitHub round-trips (mint an installation token, ask whether it can
	// see the repo), and the dashboard's service-detail page reads the service
	// repeatedly, so the answer is memoized rather than re-asked per read. A
	// minute of staleness is a display concern only: the live check still runs
	// on every deploy trigger (mintCloneSecret), which is what actually decides
	// whether a private clone gets a token.
	pushDeliveryTTL = time.Minute
	// pushDeliveryUnknownTTL keeps a GitHub outage from costing every read its
	// full timeout, without pinning "unknown" for a whole minute after recovery.
	pushDeliveryUnknownTTL = 5 * time.Second
	// pushDeliveryTimeout bounds one grant lookup. A slow GitHub must not hold a
	// service read open; the answer degrades to unknown instead.
	pushDeliveryTimeout = 3 * time.Second
)

// pushDeliveryState is the per-(workspace, repo) answer cache. core.TTLCache
// is the module's shared positive-cache primitive — same expiry-on-read and
// CacheMax sweep discipline the auth gate and OpenFGA checker use, and it is
// paired with a singleflight.Group here for the same reason they pair it:
// without coalescing, every concurrent reader of one cold key fires its own
// GitHub round-trip.
type pushDeliveryState struct {
	memo   *core.TTLCache[string]
	flight singleflight.Group
}

// pushDeliveryInit guards every Service's lazily built pushDelivery pointer.
// One package lock rather than a per-Service one keeps Service free of locks,
// so withClient can copy it.
var pushDeliveryInit sync.Mutex

// pushDeliveryCache returns the answer cache, built on first use so every
// existing Service literal (tests included) keeps working without construction
// ceremony.
func (s *Service) pushDeliveryCache() *pushDeliveryState {
	pushDeliveryInit.Lock()
	defer pushDeliveryInit.Unlock()
	if s.pushDelivery == nil {
		s.pushDelivery = &pushDeliveryState{memo: core.NewTTLCache[string]()}
	}
	return s.pushDelivery
}

// manualPushDelivery is the answer for a repo the GitHub App cannot deliver
// for: a manual webhook where the shared key is accepted, otherwise nothing.
func (s *Service) manualPushDelivery() string {
	if s.ManualWebhookDisabled {
		return PushDeliveryUnavailable
	}
	return PushDeliveryManualWebhook
}

// pushDeliveryMethod reports how a git push to this App's tracked branch can
// reach bex. It is computed on READ, never snapshotted at create time: a
// workspace's installation grant is edited on GitHub's side at any moment, and
// a stale snapshot would only make this milestone's bug harder to see.
//
// The grant test is CloneTokenSource.RepoGranted — literally the call
// mintCloneSecret makes on every deploy trigger, with the token dropped — not a
// second grant-check code path free to drift from what a deploy really does.
func (s *Service) pushDeliveryMethod(ctx context.Context, a *appv1alpha1.App) string {
	repo := a.Spec.Repo
	switch {
	case repo == "":
		return PushDeliveryNone
	case s.GitHub == nil:
		// The GitHub App isn't wired on this install, so it can never be the
		// delivery mechanism — but the shared manual webhook still redeploys, so
		// this is manual_webhook, not "not applicable". Matches what the
		// dashboard already (correctly) shows for a workspace with no connection.
		return s.manualPushDelivery()
	}
	workspaceID := s.AppWorkspace(ctx, a)
	// "\n" cannot occur in a workspace id, so the two fields can't run together
	// into one key two different pairs share.
	key := workspaceID + "\n" + repo
	cache := s.pushDeliveryCache()
	memo := cache.memo
	if method, ok := memo.Get(key); ok {
		return method
	}
	// Coalesce concurrent misses for the same workspace+repo into one lookup —
	// the TTLCache+singleflight pairing the auth gate and OpenFGA checker use.
	// Waiters share the leader's answer, including an "unknown" the leader
	// reached because ITS caller went away; that self-corrects in
	// pushDeliveryUnknownTTL and is cheaper than every waiter re-asking GitHub.
	answer, _, _ := cache.flight.Do(key, func() (any, error) {
		lookup, cancel := context.WithTimeout(ctx, pushDeliveryTimeout)
		defer cancel()
		granted, err := s.GitHub.RepoGranted(lookup, workspaceID, repo)
		method, ttl := s.manualPushDelivery(), pushDeliveryTTL
		switch {
		case err != nil:
			method, ttl = PushDeliveryUnknown, pushDeliveryUnknownTTL
		case granted:
			method = PushDeliveryGitHubApp
		}
		memo.Put(key, method, time.Now().Add(ttl))
		return method, nil
	})
	method, ok := answer.(string)
	if !ok {
		return PushDeliveryUnknown
	}
	return method
}

// autoSyncUnreachableReason is why a repo whose pushes cannot reach bex gets
// no Blueprint auto-sync, and the way out: auto-sync runs only on pushes bex
// receives (ADR026 § 8).
const autoSyncUnreachableReason = "bex doesn't receive this repo's pushes. Sync the Blueprint manually, or connect the repo through the GitHub app"

// autoSyncOffNotice is the planned create's warning when it was asked for
// auto-sync on such a repo, or left it at its default true, and stored it off
// (w32/069, w34-routine/575).
const autoSyncOffNotice = "autoSync is off: " + autoSyncUnreachableReason

// errAutoSyncUnreachable refuses turning Blueprint auto-sync on for such a
// repo.
func errAutoSyncUnreachable() error {
	return fmt.Errorf("%w: autoSync needs a connected Git provider: %s", core.ErrBadRequest, autoSyncUnreachableReason)
}

// repoPushesUnreachable reports whether no git push to repo, in tenantID's
// workspace, can reach bex. "unknown" (a GitHub failure) may still deliver, so
// it does not count. Only an install that rejects the shared manual webhook
// key can answer "unavailable", so no other install asks GitHub.
func (s *Service) repoPushesUnreachable(ctx context.Context, tenantID, repo string) bool {
	return s.ManualWebhookDisabled && s.pushDeliveryMethod(ctx, newServiceProbe(tenantID, repo)) == PushDeliveryUnavailable
}

// newServiceProbe is the App a service on repo in tenantID would be, as far as
// pushDeliveryMethod reads it (its repo and workspace).
func newServiceProbe(tenantID, repo string) *appv1alpha1.App {
	a := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Repo: repo}}
	if tenantID != "" {
		a.Labels = map[string]string{core.LabelTenant: tenantID}
	}
	return a
}
