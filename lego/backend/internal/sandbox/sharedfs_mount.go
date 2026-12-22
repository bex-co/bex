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
	"errors"
	"fmt"
	"maps"
	"path"
	"strings"
	"unicode"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A sandbox create that mounts a shared filesystem (w6/m888 t004): Render's
// `sharedFilesystems: [{name, mountPath}]` (pinned CLI sandboxes_gen.go
// SandboxSharedFilesystem, `render sandboxes create --shared-filesystem
// NAME:MOUNT_PATH`, repeatable since CLI v2.44.0). Render's create-sandbox
// schema (render-oss/sdk 1f8af44) allows up to four: "Each shared filesystem
// may appear once, and no mount path may equal or lie inside another." "The first sandbox to use a
// name creates the filesystem. Other sandboxes in the workspace that use the
// same name share that filesystem." The mount path is "Absolute path in the
// sandbox where the filesystem is mounted. Must not be `/` or inside a system
// directory such as `/proc`, `/etc`, or `/usr`." A sandbox's read answers its
// mounts, "Absent when there are none". Since Render CLI v2.46.0 and SDK
// 1.17.0/1.18.0 (2026-12-22, w8-routine/m986) a mount takes `readOnly`:
// "Whether the sandbox can only read the filesystem. Writes to a read-only
// mount fail. Other sandboxes can still mount the same filesystem read-write.
// Defaults to false." (CLI pkg/client/sandboxes/sandboxes_gen.go
// SandboxSharedFilesystem, `readOnly *bool` with omitempty on the request and
// on every read).
//
// The store (ADR104 § Shared filesystems) is one NFS export that each
// workspace's `<workspace>-sandbox` namespace sees as the ReadWriteMany claim
// `shared-filesystems`; a sandbox mounts its filesystem's directory of it
// (subPath sfs-…). OpenSandbox creates the claim on the namespace's first
// mount, and the bex-sandbox-pods admission policy admits only that claim and
// only an sfs- subPath in the sandbox container.

// SandboxSharedFilesystem is Render's SandboxSharedFilesystem: a shared
// filesystem a sandbox mounts, by the name it has in the workspace. A read
// answers readOnly only for a read-only mount, as Render's clients omit it
// when false.
type SandboxSharedFilesystem struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
}

const (
	// CodeSharedFilesystemMountInvalid refuses a create's sharedFilesystems
	// that asks for more than four filesystems, repeats one, nests one mount
	// path in another, or names a mount path Render's rule refuses. Render
	// documents no code.
	CodeSharedFilesystemMountInvalid = "SHARED_FILESYSTEM_MOUNT_INVALID"

	// maxSharedFilesystemMounts is Render's create-sandbox maxItems (4).
	maxSharedFilesystemMounts = 4

	// sharedFilesystemsClaim is the claim every sandbox mounts its filesystem
	// from, the one name the admission policy admits; sharedFilesystemsStorageClass
	// provisions it on the store's export (t002).
	sharedFilesystemsClaim        = "shared-filesystems"
	sharedFilesystemsStorageClass = "bex-sfs"
	// sharedFilesystemsClaimRequest is the claim's storage request. NFS ignores
	// it (each filesystem's quota is the store's), but OpenSandbox's claim
	// carries one and the namespace's requests.storage quota counts it, so it
	// is the smallest round size.
	sharedFilesystemsClaimRequest = "1Gi"

	// metadataSharedFilesystem stamps the id of the first shared filesystem a
	// sandbox mounts on its BatchSandbox and pod, so a resume asks the store's
	// agent for that filesystem's directory before the pod starts again. The
	// second to fourth are stamped under metadataSharedFilesystemKey(n), one
	// id per key because a metadata value is a label value (63 characters).
	// A sandbox created with one mount has only this key.
	metadataSharedFilesystem = "bex.co/shared-filesystem"
)

// metadataSharedFilesystemKey is the metadata key that holds the id of the
// n-th (1-based) shared filesystem a sandbox mounts.
func metadataSharedFilesystemKey(n int) string {
	if n <= 1 {
		return metadataSharedFilesystem
	}
	return fmt.Sprintf("%s-%d", metadataSharedFilesystem, n)
}

// stampSharedFilesystems records each mounted filesystem's id in metadata.
func stampSharedFilesystems(metadata map[string]string, mounts []store.SandboxSharedFilesystemMount) {
	for i, m := range mounts {
		metadata[metadataSharedFilesystemKey(i+1)] = m.SharedFilesystemID
	}
}

// mountedSharedFilesystemIDs reads back every id stampSharedFilesystems wrote.
func mountedSharedFilesystemIDs(metadata map[string]string) []string {
	var ids []string
	for n := 1; n <= maxSharedFilesystemMounts; n++ {
		if id := metadata[metadataSharedFilesystemKey(n)]; id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// systemDirectories are the directories Render's mount path rule calls system
// directories ("such as /proc, /etc, or /usr"): the root filesystem's own,
// which a mount over them or inside them would hide or replace.
var systemDirectories = []string{
	"/bin", "/boot", "/dev", "/etc", "/lib", "/lib32", "/lib64", "/libx32",
	"/proc", "/run", "/sbin", "/sys", "/usr", "/var/lock", "/var/run",
}

// runtimeMounts are where the sandbox runtime mounts its own files in every
// sandbox: OpenSandbox's execd and bootstrap (/opt/opensandbox, which every
// exec runs through) and bex's /tmp keeper (batchsandbox-template.yaml). A
// shared filesystem over either, or inside either, would break the sandbox.
var runtimeMounts = []string{"/opt/opensandbox", "/tmp/.bex-keep"}

// errSharedFilesystemStoreUnset answers a sandbox that would mount a shared
// filesystem in a deployment that runs no store agent (BEX_SFS_AGENT_URL
// unset): nothing could make the filesystem's directory with its quota.
var errSharedFilesystemStoreUnset = core.NewUnavailableError(CodeSharedFilesystemsUnavailable,
	"this deployment runs no shared filesystem store, so no sandbox here can mount a shared filesystem (sharedFilesystems, --shared-filesystem)",
	map[string]any{"field": "sharedFilesystems", "flag": "--shared-filesystem"})

// mountRefusal is a 400 about a create's sharedFilesystems, which names the
// field and the CLI's flag.
func mountRefusal(code, message string, params map[string]any) error {
	all := map[string]any{"field": "sharedFilesystems", "flag": "--shared-filesystem"}
	maps.Copy(all, params)
	return core.NewBadRequestError(code, message, all)
}

// validateSharedFilesystemMounts checks a create's sharedFilesystems against
// Render's rules, before anything is read or written: at most four entries, each filesystem once, no mount path equal to or inside
// another, a
// name by the name rule of a shared filesystem create, and an allowed mount
// path. It returns the entries with each mount path cleaned, which is the
// path mounted and the one a read answers. A refusal names an entry by its
// index, never by the name or path it holds (ADR006, w22/m1214).
func validateSharedFilesystemMounts(mounts []SandboxSharedFilesystem) ([]SandboxSharedFilesystem, error) {
	if len(mounts) == 0 {
		return nil, nil
	}
	if len(mounts) > maxSharedFilesystemMounts {
		return nil, mountRefusal(CodeSharedFilesystemMountInvalid,
			fmt.Sprintf("a sandbox mounts at most %d shared filesystems: sharedFilesystems (--shared-filesystem) has %d entries", maxSharedFilesystemMounts, len(mounts)),
			map[string]any{"max": maxSharedFilesystemMounts})
	}
	out := make([]SandboxSharedFilesystem, 0, len(mounts))
	for i, m := range mounts {
		if !sharedFilesystemName.MatchString(m.Name) {
			return nil, mountRefusal(CodeSharedFilesystemNameInvalid,
				fmt.Sprintf("sharedFilesystems[%d].name (--shared-filesystem NAME:MOUNT_PATH) must be 1-63 lowercase letters, digits, or hyphens, starting and ending with a letter or digit", i),
				map[string]any{"index": i, "maxLength": maxSharedFilesystemName})
		}
		mountPath, err := cleanMountPath(i, m.MountPath)
		if err != nil {
			return nil, err
		}
		for j, prev := range out {
			if prev.Name == m.Name {
				return nil, mountRefusal(CodeSharedFilesystemMountInvalid,
					fmt.Sprintf("sharedFilesystems[%d].name (--shared-filesystem NAME:MOUNT_PATH) repeats sharedFilesystems[%d].name; each shared filesystem is mounted once per sandbox", i, j),
					map[string]any{"index": i, "otherIndex": j})
			}
			if within(mountPath, prev.MountPath) || within(prev.MountPath, mountPath) {
				return nil, mountRefusal(CodeSharedFilesystemMountInvalid,
					fmt.Sprintf("sharedFilesystems[%d].mountPath (--shared-filesystem NAME:MOUNT_PATH) equals or lies inside sharedFilesystems[%d].mountPath, or the reverse; no mount path may equal or lie inside another", i, j),
					map[string]any{"index": i, "otherIndex": j})
			}
		}
		out = append(out, SandboxSharedFilesystem{Name: m.Name, MountPath: mountPath, ReadOnly: m.ReadOnly})
	}
	return out, nil
}

// cleanMountPath is Render's mount path rule: absolute, not `/`, and not a
// system directory or inside one. bex also refuses the runtime's own mounts
// and control characters, which no mount point can hold. The path is cleaned
// first (path.Clean), so `/data/` mounts at /data and no `..` reaches a
// refused directory. raw is sharedFilesystems[i].mountPath.
func cleanMountPath(i int, raw string) (string, error) {
	refuse := func(reason string) error {
		return mountRefusal(CodeSharedFilesystemMountInvalid,
			fmt.Sprintf("sharedFilesystems[%d].mountPath (--shared-filesystem NAME:MOUNT_PATH) %s", i, reason),
			map[string]any{"index": i})
	}
	if !strings.HasPrefix(raw, "/") {
		return "", refuse("must be an absolute path")
	}
	if strings.ContainsFunc(raw, unicode.IsControl) {
		return "", refuse("must not contain control characters")
	}
	clean := path.Clean(raw)
	if clean == "/" {
		return "", refuse("must not be /")
	}
	for _, dir := range systemDirectories {
		if within(clean, dir) {
			return "", refuse(fmt.Sprintf("must not be the system directory %s or inside it; mount it elsewhere, such as /data", dir))
		}
	}
	for _, dir := range runtimeMounts {
		if within(clean, dir) {
			return "", refuse(fmt.Sprintf("must not be %s or inside it, where the sandbox runtime keeps its own files", dir))
		}
	}
	return clean, nil
}

// within reports whether the clean absolute path p is dir or inside it.
func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}

// requireSharedFilesystemMounts is the deployment a mount needs: the
// shared-filesystem store, the sandbox records that keep the mount, and the
// store's agent.
func (s *Service) requireSharedFilesystemMounts() error {
	if err := s.requireSharedFilesystems(); err != nil {
		return err
	}
	if s.Records == nil {
		return core.NewUnavailableError(CodeSharedFilesystemsUnavailable, "shared filesystems need the control-plane store", nil)
	}
	if s.SharedFilesystemAgent == nil {
		return errSharedFilesystemStoreUnset
	}
	return nil
}

// resolveSharedFilesystemMounts resolves a validated create's mounts in
// workspace ws: each name to the workspace's shared filesystem, created when
// the workspace has none by that name, then its directory and quota on the
// store, and the volume OpenSandbox mounts it from, read-only when the mount
// asks for it. A read-only mount of a name the workspace does not have
// creates the filesystem, as a read-write one does.
//
// Permission: the caller has can_create on ws, which a sandbox create
// already checked, and that is all a mount needs, the creation of a missing
// filesystem included. Render names no other permission for it: "The first
// sandbox to use a name creates the filesystem" (pinned CLI
// SandboxSharedFilesystem.name; render.com/docs/shared-filesystems), so an API
// key that may create sandboxes but not shared filesystems still creates one
// by mounting it. A filesystem made this way is the one
// POST /v1/shared-filesystems makes (ensureSharedFilesystem), and lists with
// it.
func (s *Service) resolveSharedFilesystemMounts(ctx context.Context, ws string, mounts []SandboxSharedFilesystem) ([]store.SandboxSharedFilesystemMount, []osVolume, error) {
	if len(mounts) == 0 {
		return nil, nil, nil
	}
	resolved := make([]store.SandboxSharedFilesystemMount, 0, len(mounts))
	volumes := make([]osVolume, 0, len(mounts))
	for _, m := range mounts {
		fs, _, err := s.ensureSharedFilesystem(ctx, ws, s.region(), m.Name)
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == CodeSharedFilesystemRegionConflict {
			// A sandbox mounts only a filesystem of its own region.
			return nil, nil, core.NewConflictError(CodeSharedFilesystemRegionConflict,
				fmt.Sprintf("sharedFilesystems name %q (--shared-filesystem): %s, where this sandbox runs", m.Name, coded.Error()),
				map[string]any{"field": "sharedFilesystems", "flag": "--shared-filesystem", "region": coded.Params["region"]})
		}
		if err != nil {
			return nil, nil, err
		}
		if err := s.SharedFilesystemAgent.Ensure(ctx, ws, fs.ID); err != nil {
			return nil, nil, err
		}
		resolved = append(resolved, store.SandboxSharedFilesystemMount{SharedFilesystemID: fs.ID, Name: fs.Name, MountPath: m.MountPath, ReadOnly: m.ReadOnly})
		volumes = append(volumes, sharedFilesystemVolume(fs.ID, m.MountPath, m.ReadOnly))
	}
	return resolved, volumes, nil
}

// sharedFilesystemVolume is the OpenSandbox volume that mounts shared
// filesystem sfsID at mountPath, read-only or read-write: its directory
// (subPath) of the namespace's shared-filesystems claim, which OpenSandbox
// creates on the namespace's first mount with the store's StorageClass and
// never deletes. The volume is named after the filesystem, a DNS label unique
// in the pod. The read-only bit is the container mount's: the pod volume of
// the claim is read-write unless every mount of it is read-only
// (deploy/opensandbox/patches/server-shared-claim-read-only.py), so one
// sandbox mounts one filesystem read-only and another read-write.
func sharedFilesystemVolume(sfsID, mountPath string, readOnly bool) osVolume {
	return osVolume{
		Name: sfsID,
		PVC: &osPVC{
			ClaimName:         sharedFilesystemsClaim,
			CreateIfNotExists: true,
			StorageClass:      sharedFilesystemsStorageClass,
			Storage:           sharedFilesystemsClaimRequest,
			AccessModes:       []string{"ReadWriteMany"},
		},
		MountPath: mountPath,
		ReadOnly:  readOnly,
		SubPath:   sfsID,
	}
}

// mountViews are a record's mounts as a sandbox read answers them.
func mountViews(mounts []store.SandboxSharedFilesystemMount) []SandboxSharedFilesystem {
	if len(mounts) == 0 {
		return nil
	}
	out := make([]SandboxSharedFilesystem, 0, len(mounts))
	for _, m := range mounts {
		out = append(out, SandboxSharedFilesystem{Name: m.Name, MountPath: m.MountPath, ReadOnly: m.ReadOnly})
	}
	return out
}

// withSharedFilesystems fills each sandbox's mounts from its record, which
// holds them for a live sandbox, a create in flight and an ended one alike.
// A deployment without shared filesystems has none to read.
func (s *Service) withSharedFilesystems(ctx context.Context, ws string, boxes []Sandbox) ([]Sandbox, error) {
	if s.Records == nil || s.SharedFilesystems == nil || len(boxes) == 0 {
		return boxes, nil
	}
	sandboxIDs := make([]string, 0, len(boxes))
	for _, box := range boxes {
		sandboxIDs = append(sandboxIDs, box.ID)
	}
	mounts, err := s.Records.SandboxSharedFilesystems(ctx, ws, sandboxIDs)
	if err != nil {
		return nil, err
	}
	for i := range boxes {
		boxes[i].sharedFilesystems = mountViews(mounts[boxes[i].ID])
	}
	return boxes, nil
}

// ensureMountedSharedFilesystem asks the store's agent for the directory of
// each shared filesystem raw mounts, before OpenSandbox starts raw's pod again
// (a resume): the controller rebuilds the pod from the BatchSandbox's spec,
// which carries the volume, and the directory must exist with its quota by
// then, as at create. The call is idempotent. A sandbox that mounts none needs
// nothing.
func (s *Service) ensureMountedSharedFilesystem(ctx context.Context, raw osSandbox) error {
	ids := mountedSharedFilesystemIDs(raw.Metadata)
	if len(ids) == 0 {
		return nil
	}
	if s.SharedFilesystemAgent == nil {
		return errSharedFilesystemStoreUnset
	}
	for _, id := range ids {
		if err := s.SharedFilesystemAgent.Ensure(ctx, raw.Metadata[metadataWorkspace], id); err != nil {
			return err
		}
	}
	return nil
}
