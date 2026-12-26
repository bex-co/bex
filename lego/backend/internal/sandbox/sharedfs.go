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
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Render's shared filesystems (w6/m888, render.com/docs/shared-filesystems
// read 2026-12-09): a workspace's named directory its sandboxes mount by name.
// The wire contract is the pinned Render CLI v2.41.1's generated client
// (pkg/client/sharedfilesystems): `GET /shared-filesystems?ownerId=` answers a
// plain array, and `POST /shared-filesystems` with {name, ownerId} answers 201
// with a new filesystem, or 200 with the one the workspace already has under
// that name in that region, changing nothing; a name the workspace has in
// another region is a 409. A name is unique in its workspace.
//
// Since Render CLI v2.46.0 and SDK 1.17.0/1.18.0 (2026-12-22, w8-routine/m986)
// `DELETE /shared-filesystems/{sharedFilesystemId}` deletes a filesystem and
// its data: 204, a 404 "shared filesystem not found" for one the workspace
// does not have, and a 409 shared_filesystem_in_use while a sandbox that has
// not ended, a suspended one included, mounts it (the CLI's fake API,
// internal/fakes/renderapi/sharedfilesystems.go). "The name can be used again
// right away: a sandbox that mounts it afterwards gets a new, empty
// filesystem. The data is removed in the background a few minutes later."
// (`render shared-filesystems delete --help`). Render's API has no
// single-filesystem GET; its CLI finds the id in the list.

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
	// CodeSharedFilesystemNotFound is the 404 of a delete of a filesystem the
	// workspace does not have. Render's answer carries no code.
	CodeSharedFilesystemNotFound = "SHARED_FILESYSTEM_NOT_FOUND"
	// CodeSharedFilesystemInUse is Render's 409 for a delete of a filesystem
	// a sandbox that has not ended mounts, which its SDKs read as
	// SharedFilesystemInUseError (ErrSharedFilesystemInUse in Go).
	CodeSharedFilesystemInUse = "shared_filesystem_in_use"
	// CodeSharedFilesystemDeleted refuses a sandbox create whose shared
	// filesystem was deleted while the create resolved it. Render documents no
	// code; a create sent again mounts a new filesystem by that name.
	CodeSharedFilesystemDeleted = "SHARED_FILESYSTEM_DELETED"

	maxSharedFilesystemName = 63
)

// sharedFilesystemName is Render's name rule: "1-63 lowercase letters,
// digits, or hyphens, starting and ending with a letter or digit". Migration
// 0392's CHECK holds the same pattern.
var sharedFilesystemName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// SharedFilesystemStore is where shared filesystems live; *store.PGStore
// implements it. nil (store off) answers every route 503.
type SharedFilesystemStore interface {
	EnsureSharedFilesystem(ctx context.Context, workspaceID, region, name string) (store.SharedFilesystem, bool, error)
	SharedFilesystems(ctx context.Context, workspaceID string) ([]store.SharedFilesystem, error)
	SharedFilesystemWorkspace(ctx context.Context, id string) (string, error)
	DeleteSharedFilesystem(ctx context.Context, workspaceID, id string, now time.Time) error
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

// errSharedFilesystemsNeedStore answers a shared-filesystem call in a
// deployment without the control-plane store, which keeps the filesystems and
// the sandbox records that mount them.
var errSharedFilesystemsNeedStore = core.NewUnavailableError(CodeSharedFilesystemsUnavailable, "shared filesystems need the control-plane store", nil)

// sharedFilesystemNameRule is Render's name rule, as each refusal states it.
const sharedFilesystemNameRule = "1-63 lowercase letters, digits, or hyphens, starting and ending with a letter or digit"

func (s *Service) requireSharedFilesystems() error {
	if s.SharedFilesystems == nil {
		return errSharedFilesystemsNeedStore
	}
	return nil
}

// validateSharedFilesystemName refuses a name outside Render's rule.
func validateSharedFilesystemName(name string) error {
	if sharedFilesystemName.MatchString(name) {
		return nil
	}
	return core.NewBadRequestError(CodeSharedFilesystemNameInvalid,
		"a shared filesystem name is "+sharedFilesystemNameRule,
		map[string]any{"field": "name", "maxLength": maxSharedFilesystemName})
}

// RequireOwnerID is the workspace a REST request's ownerId values name, read
// as Render's sandbox routes read them (live read 2026-12-24, w6/366): a
// blank value is dropped and the one left is trimmed. None left is Render's
// 400 `ownerId is required`, more than one `ownerId accepts at most one
// value`, both `invalid_owner_id` ("the workspace ID is missing or
// repeated"). The routes and the request gate run it before authorization,
// because there is no workspace to authorize on yet.
func RequireOwnerID(owners []string) (string, error) {
	var named []string
	for _, owner := range owners {
		if owner = strings.TrimSpace(owner); owner != "" {
			named = append(named, owner)
		}
	}
	switch len(named) {
	case 1:
		return named[0], nil
	case 0:
		return "", core.NewBadRequestError(CodeInvalidOwnerID, "ownerId is required", map[string]any{"field": "ownerId"})
	}
	return "", core.NewBadRequestError(CodeInvalidOwnerID, "ownerId accepts at most one value", map[string]any{"field": "ownerId"})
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

func sharedFilesystemNotFound(id string) error {
	return core.NewNotFoundError(CodeSharedFilesystemNotFound, "shared filesystem not found", idParams(ids.SharedFilesystem, id))
}

// scopeSharedFilesystem resolves the workspace a delete acts in: an explicit
// ownerId decides, otherwise the filesystem's own workspace does, so a member
// of several workspaces deletes by id as Render's route, which takes no owner,
// allows. A filesystem held in no workspace the caller belongs to, like one
// that does not exist, stays on the default path and answers not found.
func (s *Service) scopeSharedFilesystem(ctx context.Context, ownerID, id string) (context.Context, error) {
	return s.ScopeByVisibleID(ctx, ownerID, func(ctx context.Context) ([]string, error) {
		if s.SharedFilesystems == nil || !ids.Is(ids.SharedFilesystem, id) {
			return nil, nil
		}
		return store.OwnerWorkspaces(s.SharedFilesystems.SharedFilesystemWorkspace(ctx, id))
	})
}

// DeleteSharedFilesystem deletes a shared filesystem and its data, as
// Render's delete-shared-filesystem does: the name is free once it answers,
// and the store's agent removes the data after the answer (purgeDeleted). A
// filesystem the workspace does not have, another workspace's included, is
// the same 404 as an id that exists nowhere; one a sandbox that has not ended
// mounts is Render's 409 shared_filesystem_in_use. Authorization (can_create,
// as a create's) comes first and records the filesystem's id.
func (s *Service) DeleteSharedFilesystem(ctx context.Context, ownerID, id string) error {
	ctx, err := s.scopeSharedFilesystem(ctx, ownerID, id)
	if err != nil {
		return err
	}
	if err := s.AuthorizeTarget(ctx, core.RelCanCreate, id); err != nil {
		return err
	}
	if err := s.requireSharedFilesystems(); err != nil {
		return err
	}
	if !ids.Is(ids.SharedFilesystem, id) {
		return sharedFilesystemNotFound(id)
	}
	ws := s.WorkspaceOrDefault(ctx)
	switch err := s.SharedFilesystems.DeleteSharedFilesystem(ctx, ws, id, s.Now()); {
	case errors.Is(err, store.ErrNotFound):
		return sharedFilesystemNotFound(id)
	case errors.Is(err, store.ErrSharedFilesystemInUse):
		return core.NewConflictError(CodeSharedFilesystemInUse,
			"shared filesystem is mounted by a sandbox that has not ended; terminate those sandboxes before deleting it",
			map[string]any{"id": id})
	case err != nil:
		return store.MapError(err)
	}
	s.purgeDeleted(ctx, ws, id)
	return nil
}

// sharedFilesystemPurgeBackoff is the pause before each retry of a deleted
// filesystem's purge. A purge every attempt failed is left to the orphan
// sweep (OrphanSweeper.sweepSharedFilesystems).
var sharedFilesystemPurgeBackoff = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

// purgeDeleted asks the store's agent, after the delete answered, to remove a
// deleted filesystem's directory with its data and quota, retrying a failure.
// It never fails the delete: the row is gone and the name free, and what a
// purge leaves the orphan sweep removes. A deployment with no store agent has
// no data to remove.
func (s *Service) purgeDeleted(ctx context.Context, ws, id string) {
	if s.SharedFilesystemAgent == nil {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		for attempt := 0; ; attempt++ {
			err := s.SharedFilesystemAgent.Delete(ctx, ws, id)
			if err == nil {
				return
			}
			if attempt == len(sharedFilesystemPurgeBackoff) {
				log.Printf("sandbox: purge of deleted shared filesystem %s in %s failed %d times, left to the orphan sweep: %v", id, ws, attempt+1, err)
				return
			}
			time.Sleep(sharedFilesystemPurgeBackoff[attempt])
		}
	}()
}

func (s *Service) registerSharedFilesystemREST(mux *http.ServeMux) {
	s.handle(mux, "GET /v1/shared-filesystems", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		owner, err := RequireOwnerID(r.URL.Query()["ownerId"])
		if err != nil {
			return nil, err
		}
		return s.ListSharedFilesystems(r.Context(), owner)
	}))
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
		owner, err := RequireOwnerID(owners)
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
	s.handle(mux, "DELETE /v1/shared-filesystems/{sharedFilesystemId}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		// Render's clients send no owner; one sent names the workspace once.
		var owner string
		if owners, sent := r.URL.Query()["ownerId"]; sent {
			var err error
			if owner, err = RequireOwnerID(owners); err != nil {
				return err
			}
		}
		return s.DeleteSharedFilesystem(r.Context(), owner, r.PathValue("sharedFilesystemId"))
	}))
}
