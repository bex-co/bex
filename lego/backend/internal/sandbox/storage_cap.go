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

package sandbox

import (
	"context"
	"fmt"
	"log"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// CodeSandboxStorageLimit is a suspend refused because the workspace's retained
// sandbox images are at its storage cap (ADR104 D11).
const CodeSandboxStorageLimit = "SANDBOX_STORAGE_LIMIT"

// DefaultMaxStorageGBPerWorkspace is the workspace storage cap when
// BEX_SANDBOX_MAX_STORAGE_GB_PER_WORKSPACE is unset: none, as on Render, which
// documents no cap on the storage a workspace's suspended sandboxes hold and
// bills it per GB-month (render.com/docs/sandboxes-limits, read 2026-12-20;
// w4/855). An operator may still set one.
const DefaultMaxStorageGBPerWorkspace = 0

// StorageUsage reads the bytes a workspace's suspended sandboxes retain: the
// storage meter's open, sized objects. It also reserves a repository
// environment build image's bytes, or a stopped agent turn's retained image's,
// under the workspace's storage lock, refused with
// *store.SandboxStorageLimitError past limitBytes (ADR111 D9, ADR047 D6).
type StorageUsage interface {
	SandboxStorageBytes(ctx context.Context, workspaceID string) (int64, error)
	ReserveAgentRepoEnvironmentBuildImage(ctx context.Context, workspaceID, buildID string, sizeBytes, limitBytes int64) error
	ReserveAgentSessionRetainedImage(ctx context.Context, workspaceID, imageID string, sizeBytes, limitBytes int64) error
}

// checkStorageCap refuses the suspend (verb) of a running sandbox whose
// workspace already retains MaxStorageBytes of images: the suspend would
// commit one more. A builder's pause is one too (verb "build").
// The refused sandbox keeps running, which is billed as compute, so the cap
// never costs the customer more than leaving the sandbox up. A read failure
// does not refuse: the cap bounds bex's registry, and blocking every suspend on
// a database blip would keep every idle sandbox billing.
func (s *Service) checkStorageCap(ctx context.Context, raw osSandbox, verb string) error {
	used, full := s.storageFull(ctx, raw.Metadata[metadataWorkspace])
	if !full {
		return nil
	}
	return s.storageLimitError(used, 0, verb)
}

// storageLimitError is the named 429 for a suspend, a build's pause or an
// import refused by the workspace's storage cap; adding is the import's size
// (0 otherwise).
func (s *Service) storageLimitError(used, adding int64, verb string) error {
	s.Metrics.observeRefusal("storage", verb)
	details := map[string]any{"limitBytes": s.MaxStorageBytes, "usedBytes": used}
	held := fmt.Sprintf("this workspace's suspended sandboxes and sandbox images already hold %s of its %s sandbox storage limit",
		formatGB(used), formatGB(s.MaxStorageBytes))
	if adding > 0 {
		details["sizeBytes"] = adding
		held = fmt.Sprintf("this %s image would take this workspace's suspended sandboxes and sandbox images from %s past its %s sandbox storage limit",
			formatGB(adding), formatGB(used), formatGB(s.MaxStorageBytes))
	}
	then := verb + " again"
	return core.NewTooManyRequestsError(CodeSandboxStorageLimit,
		fmt.Sprintf("%s; terminate sandboxes or delete sandbox groups you no longer need, then %s", held, then), details)
}

// storageFull reports whether the workspace's retained images (suspended
// sandboxes' and imported ones, w2/m358) have reached MaxStorageBytes, and
// how much they hold. A read failure is not full: the cap bounds bex's
// registry, and refusing on every outage would cost more than it saves. An
// import's own size is checked where the build is recorded
// (store.CreateSandboxBuild).
//
// Shared filesystems do not count toward this cap (w6/m888 t006): their bytes
// live on the shared filesystem store, not in the registry this cap bounds,
// and Render holds them only to their own limits, 100 GB per filesystem and
// 200 GB per workspace, which the store's quotas enforce (a write past either
// fails with ENOSPC). A suspend commits the root filesystem alone, never a
// mount, so a full shared filesystem neither refuses a suspend nor grows what
// one retains.
func (s *Service) storageFull(ctx context.Context, workspace string) (int64, bool) {
	if s.MaxStorageBytes <= 0 || s.Storage == nil {
		return 0, false
	}
	used, err := s.Storage.SandboxStorageBytes(ctx, workspace)
	if err != nil {
		log.Printf("sandbox storage: cap check workspace=%s: %v", workspace, err)
		return 0, false
	}
	return used, used >= s.MaxStorageBytes
}

func formatGB(bytes int64) string {
	return fmt.Sprintf("%.1f GB", float64(bytes)/float64(store.BytesPerDecimalGB))
}
