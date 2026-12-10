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
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's shared filesystems (w6/m888, render.com/docs/shared-filesystems
// read 2026-12-09): a workspace's named directory its sandboxes mount by name.
// The wire contract is the pinned Render CLI v2.41.1's generated client
// (pkg/client/sharedfilesystems): `GET /shared-filesystems?ownerId=` answers a
// plain array, and `POST /shared-filesystems` with {name, ownerId} answers 201
// with a new filesystem, or 200 with the one the workspace already has under
// that name in that region, changing nothing; a name the workspace has in
// another region is a 409. A name is unique in its workspace. Render has no
// delete.

const (
	// CodeSharedFilesystemNameInvalid refuses a name outside Render's rule.
	// Render documents no code for it.
	CodeSharedFilesystemNameInvalid = "SHARED_FILESYSTEM_NAME_INVALID"
	// CodeSharedFilesystemRegionConflict is Render's 409 for a create of a name
	// the workspace already has in another region. Render documents no code.
	CodeSharedFilesystemRegionConflict = "SHARED_FILESYSTEM_REGION_CONFLICT"
	// CodeSharedFilesystemsUnavailable is the 503 of a deployment with no
	// control-plane store, where shared filesystems cannot be kept.
	CodeSharedFilesystemsUnavailable = "SHARED_FILESYSTEMS_UNAVAILABLE"

	maxSharedFilesystemName = 63
)

// sharedFilesystemName is Render's name rule: "1-63 lowercase letters,
// digits, or hyphens, starting and ending with a letter or digit". Migration
// 0392's CHECK holds the same pattern.
var sharedFilesystemName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// SharedFilesystemStore is where shared filesystems live; *store.PGStore
// implements it. nil (store off) answers both routes 503.
type SharedFilesystemStore interface {
	EnsureSharedFilesystem(ctx context.Context, workspaceID, region, name string) (store.SharedFilesystem, bool, error)
	SharedFilesystems(ctx context.Context, workspaceID string) ([]store.SharedFilesystem, error)
}

// SharedFilesystem is Render's shared filesystem, the pinned client's
// SharedFilesystem schema.
type SharedFilesystem struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	Name      string    `json:"name"`
	Region    string    `json:"region"`
	CreatedAt time.Time `json:"createdAt"`
}

func sharedFilesystemView(fs store.SharedFilesystem) SharedFilesystem {
	return SharedFilesystem{ID: fs.ID, OwnerID: fs.WorkspaceID, Name: fs.Name, Region: fs.Region, CreatedAt: fs.CreatedAt}
}

func (s *Service) requireSharedFilesystems() error {
	if s.SharedFilesystems == nil {
		return core.NewUnavailableError(CodeSharedFilesystemsUnavailable, "shared filesystems need the control-plane store", nil)
	}
	return nil
}

// validateSharedFilesystemName refuses a name outside Render's rule.
func validateSharedFilesystemName(name string) error {
	if sharedFilesystemName.MatchString(name) {
		return nil
	}
	return core.NewBadRequestError(CodeSharedFilesystemNameInvalid,
		"a shared filesystem name is 1-63 lowercase letters, digits, or hyphens, starting and ending with a letter or digit",
		map[string]any{"field": "name", "maxLength": maxSharedFilesystemName})
}

// requireOwnerID refuses a REST request that names no workspace, or names one
// twice: Render's `invalid_owner_id` ("the workspace ID is missing or
// repeated"). The routes run it before authorization because there is no
// workspace to authorize on yet, as the request gate does for Render's own
// operations.
func requireOwnerID(owners []string) (string, error) {
	if len(owners) != 1 || strings.TrimSpace(owners[0]) == "" {
		return "", core.NewBadRequestError(CodeInvalidOwnerID, "ownerId is required exactly once",
			map[string]any{"field": "ownerId"})
	}
	return owners[0], nil
}

// ensureSharedFilesystem returns workspaceID's shared filesystem called name
// in region, creating it when there is none; created reports which. A name
// the workspace already has in another region is Render's 409, since a name is
// unique in its workspace and a sandbox mounts only a filesystem of its own
// region. It is the one get-or-create both the create route and a sandbox
// create that mounts a filesystem by name use. The caller has already
// authorized can_create on workspaceID; the name is checked here, before
// anything is written.
func (s *Service) ensureSharedFilesystem(ctx context.Context, workspaceID, region, name string) (SharedFilesystem, bool, error) {
	if err := s.requireSharedFilesystems(); err != nil {
		return SharedFilesystem{}, false, err
	}
	if err := validateSharedFilesystemName(name); err != nil {
		return SharedFilesystem{}, false, err
	}
	fs, created, err := s.SharedFilesystems.EnsureSharedFilesystem(ctx, workspaceID, region, name)
	if err != nil {
		return SharedFilesystem{}, false, store.MapError(err)
	}
	if fs.Region != region {
		return SharedFilesystem{}, false, core.NewConflictError(CodeSharedFilesystemRegionConflict,
			fmt.Sprintf("this workspace's shared filesystem %q is in %s, not %s", name, fs.Region, region),
			map[string]any{"field": "name", "region": fs.Region})
	}
	return sharedFilesystemView(fs), created, nil
}

// CreateSharedFilesystem creates a shared filesystem in ownerID, in the
// region its sandboxes run in (region), or returns the one it already has
// under that name there; created reports which. Authorization comes first,
// then the name, then the write.
func (s *Service) CreateSharedFilesystem(ctx context.Context, ownerID, name string) (SharedFilesystem, bool, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanCreate); err != nil {
		return SharedFilesystem{}, false, err
	}
	return s.ensureSharedFilesystem(ctx, s.WorkspaceOrDefault(ctx), s.region(), name)
}

// ListSharedFilesystems returns ownerID's shared filesystems, newest first:
// Render's list is a plain array with no cursor.
func (s *Service) ListSharedFilesystems(ctx context.Context, ownerID string) ([]SharedFilesystem, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	if err := s.requireSharedFilesystems(); err != nil {
		return nil, err
	}
	rows, err := s.SharedFilesystems.SharedFilesystems(ctx, s.WorkspaceOrDefault(ctx))
	if err != nil {
		return nil, store.MapError(err)
	}
	out := make([]SharedFilesystem, 0, len(rows))
	for _, fs := range rows {
		out = append(out, sharedFilesystemView(fs))
	}
	return out, nil
}

func (s *Service) registerSharedFilesystemREST(mux *http.ServeMux) {
	s.handle(mux, "GET /v1/shared-filesystems", func(w http.ResponseWriter, r *http.Request) {
		owner, err := requireOwnerID(r.URL.Query()["ownerId"])
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		out, err := s.ListSharedFilesystems(r.Context(), owner)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, out)
	})
	s.handle(mux, "POST /v1/shared-filesystems", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OwnerID string `json:"ownerId"`
			Name    string `json:"name"`
		}
		r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		if err := core.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			core.WriteErrStatus(w, http.StatusBadRequest, err.Error())
			return
		}
		owners := r.URL.Query()["ownerId"]
		if len(owners) == 0 {
			owners = []string{body.OwnerID}
		}
		owner, err := requireOwnerID(owners)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		fs, created, err := s.CreateSharedFilesystem(r.Context(), owner, body.Name)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		core.WriteJSON(w, status, fs)
	})
}
