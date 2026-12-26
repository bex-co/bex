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
	"log"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// PushFileLister lists the files a pushed repository changed between two of
// its commits, through the GitHub App installation that delivered the push
// (w2/m1206). github.Service's PushFiles adapter satisfies it.
type PushFileLister interface {
	// ChangedFiles lists the files that differ from the merge base of base
	// and head to head, a renamed file under both its names. A non-nil error
	// means bex cannot list them all.
	ChangedFiles(ctx context.Context, installationID int64, repoURL, base, head string) ([]string, error)
}

// GitHub's caps on a push payload. Its push schema (github/rest-api-description,
// and docs.github.com's webhook-events-and-payloads#push) says "A maximum of
// 3000 changed files will be reported per commit" and "The array includes a
// maximum of 2048 commits". What GitHub sends lists fewer commits: on
// 2026-12-26 three pushes of 2,000 commits each listed only their newest
// 1,000, while a push of 1,000 commits arrived whole (w2/m1207/t009). A list
// at the smaller cap may be cut.
const (
	maxPushCommitFiles = 3000
	maxPushCommits     = 1000
)

// pushCompareTimeout bounds the one compare a force push may need.
const pushCompareTimeout = 10 * time.Second

// pushChanges is what one push changed, as the services' Root Directory and
// Build Filters and the Blueprints' auto-sync judge it (w2/m1206). The
// payload's file lists are the whole change unless GitHub cut them (cut) or
// the push was forced over an existing branch (forced): a force push's
// commits are only the ones it added, so the files of the commits it dropped
// are read from GitHub, once for the delivery, only when a verdict needs them.
type pushChanges struct {
	listed         []string
	cut, forced    bool
	before, after  string
	repoURL        string
	installationID int64 // 0 unless the GitHub App signed the delivery
	files          PushFileLister

	compared  bool
	dropped   []string
	droppedOK bool
}

// newPushChanges reads ev's changes. Only a GitHub App-signed delivery names
// an installation bex may read through.
func newPushChanges(ev pushEvent, key verifiedKey, files PushFileLister) *pushChanges {
	c := &pushChanges{
		listed:  ev.changedPaths(),
		cut:     ev.listsCut(),
		forced:  ev.Forced && validGitObjectID(ev.Before) && !isZeroSHA(ev.Before),
		before:  ev.Before,
		after:   ev.After,
		repoURL: ev.Repository.CloneURL,
		files:   files,
	}
	if c.repoURL == "" {
		c.repoURL = ev.Repository.HTMLURL
	}
	if key == keyGitHubApp {
		c.installationID = ev.Installation.ID
	}
	return c
}

// listsCut reports whether GitHub may have left files out of the push's
// lists: a commit lists as many files as GitHub reports, or the push carries
// as many commits as it sends.
func (ev pushEvent) listsCut() bool {
	if len(ev.Commits) >= maxPushCommits {
		return true
	}
	for _, c := range ev.Commits {
		if len(c.Added)+len(c.Removed)+len(c.Modified) >= maxPushCommitFiles {
			return true
		}
	}
	return false
}

// ignoredReason is commitIgnoredReason for one service on this push. A skip
// phrase skips whatever the files. A path verdict, root_directory or
// build_filter, stands only on files bex knows: a cut list deploys, and a
// force push is judged with the files of the commits it dropped as well, or
// deploys when GitHub cannot list them.
func (c *pushChanges) ignoredReason(ctx context.Context, spec *appv1alpha1.AppSpec, message string) string {
	reason := commitIgnoredReason(spec, message, c.listed)
	switch {
	case reason == "" || reason == store.EventReasonSkipPhrase:
		return reason
	case c.cut:
		return ""
	case !c.forced:
		return reason
	}
	dropped, ok := c.droppedFiles(ctx)
	if !ok {
		return ""
	}
	return pathsIgnoredReason(spec.RootDir, spec.BuildFilter, slices.Concat(c.listed, dropped))
}

// droppedFiles lists the files of the commits a force push dropped, read once
// for the delivery: GitHub's compare of after...before runs from their merge
// base to before. ok is false when bex cannot list them all: the GitHub App
// did not deliver the push, no lister is wired, or GitHub failed or may have
// cut its list.
func (c *pushChanges) droppedFiles(ctx context.Context) ([]string, bool) {
	if c.compared {
		return c.dropped, c.droppedOK
	}
	c.compared = true
	if c.files == nil || c.installationID == 0 {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, pushCompareTimeout)
	defer cancel()
	files, err := c.files.ChangedFiles(ctx, c.installationID, c.repoURL, c.after, c.before)
	if err != nil {
		log.Printf("webhook: list the files a force push to %s dropped: %v", c.repoURL, err)
		return nil, false
	}
	c.dropped, c.droppedOK = files, true
	return files, true
}

// blueprintChanged reports whether this push changed b's file. A file the
// push lists changed. When the lists cannot be trusted, a file they leave out
// is read at before and at after: it changed when the two differ, when it is
// missing at only one of them, or when either read fails; missing at both is
// no change.
func (c *pushChanges) blueprintChanged(ctx context.Context, fetcher BlueprintFetcher, b store.Blueprint) bool {
	if blueprintManifestPathChanged(b.Path, c.listed) {
		return true
	}
	if !c.cut && !c.forced {
		return false
	}
	bpPath := autoSyncPath(b.Path)
	// The sync re-validates the stored path before its token-backed read, and
	// so does this one; the sync then reports a path it refuses.
	if _, err := approvedBlueprintPath(bpPath); err != nil || fetcher == nil || !validGitObjectID(c.before) || isZeroSHA(c.before) {
		return true
	}
	before, beforeErr := fetcher.FetchBlueprintFileAtCommit(ctx, b.TenantID, b.Repo, c.before, bpPath)
	after, afterErr := fetcher.FetchBlueprintFileAtCommit(ctx, b.TenantID, b.Repo, c.after, bpPath)
	if beforeErr == nil && afterErr == nil {
		return before != after
	}
	return !notFound(beforeErr) || !notFound(afterErr)
}
