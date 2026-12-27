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

package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// Repository environment builds (ADR111): one repository's setup steps baked
// into the image its sessions boot from.

// The build statuses (ADR111 D2).
const (
	AgentRepoEnvironmentBuildQueued    = "queued"
	AgentRepoEnvironmentBuildBuilding  = "building"
	AgentRepoEnvironmentBuildSuccess   = "success"
	AgentRepoEnvironmentBuildFailed    = "failed"
	AgentRepoEnvironmentBuildCancelled = "cancelled"
)

// Failure codes the store itself records; the rest come from the builder.
const (
	AgentRepoEnvironmentBuildInternalError = "internal_error"
	AgentRepoEnvironmentBuildTimeout       = "build_timeout"
)

// The statuses as SQL literals. Interpolated, not bound: a bound status
// would keep a generic plan off the partial indexes keyed on it.
const (
	buildQueuedSQL    = "'" + AgentRepoEnvironmentBuildQueued + "'"
	buildBuildingSQL  = "'" + AgentRepoEnvironmentBuildBuilding + "'"
	buildSuccessSQL   = "'" + AgentRepoEnvironmentBuildSuccess + "'"
	buildFailedSQL    = "'" + AgentRepoEnvironmentBuildFailed + "'"
	buildCancelledSQL = "'" + AgentRepoEnvironmentBuildCancelled + "'"
)

// AgentRepoEnvironmentCloneOnlyVersion is the version of an empty setup
// list: the SHA-256 of "[]", as UpsertAgentRepoEnvironment hashes it. A
// repository with no environment, or one with checks only, has it, and its
// build is a clone-only build (ADR111 D7, D12).
const AgentRepoEnvironmentCloneOnlyVersion = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"

// cloneOnlyVersionSQL is the clone-only version as a SQL literal.
const cloneOnlyVersionSQL = "'" + AgentRepoEnvironmentCloneOnlyVersion + "'"

// ErrAgentRepoEnvironmentBuildBusy is an only-if-idle queue for a repository
// that already has a build queued or running, or an only-if-never-built
// queue for one that has any build.
var ErrAgentRepoEnvironmentBuildBusy = errors.New("agent repo environment build already queued or running")

// CloneOnlyAgentRepoEnvironment is the environment of a repository that has
// none: no setup steps, no checks, the clone-only version.
func CloneOnlyAgentRepoEnvironment(workspaceID, repo string) AgentRepoEnvironment {
	return AgentRepoEnvironment{WorkspaceID: workspaceID, Repo: repo, Setup: json.RawMessage("[]"), Checks: json.RawMessage("[]"),
		Version: AgentRepoEnvironmentCloneOnlyVersion}
}

// AgentRepoEnvironmentBuildRateError is a queue past the repository's build
// starts in the window; NextAt is when the next one may start.
type AgentRepoEnvironmentBuildRateError struct {
	Limit  int
	NextAt time.Time
}

func (e *AgentRepoEnvironmentBuildRateError) Error() string {
	return fmt.Sprintf("agent repo environment build rate limit (%d) reached until %s", e.Limit, e.NextAt.UTC().Format(time.RFC3339))
}

// AgentRepoEnvironmentBuild is one row of agent_repo_environment_builds.
type AgentRepoEnvironmentBuild struct {
	ID          string
	WorkspaceID string
	Repo        string
	Version     string
	Trigger     string
	Status      string
	// FailureCode and FailureReason are set on a failed build, and the reason
	// also on a cancelled one.
	FailureCode   string
	FailureReason string
	SandboxID     string
	BaseImage     string
	// ImageDigest names the build's image; empty for a build without one.
	// ImageDeletedAt marks an image retired from use.
	ImageDeletedAt *time.Time
	ImageDigest    string
	SizeBytes      *int64
	HeadSHA        string
	// Steps, the redacted log, is read by GetAgentRepoEnvironmentBuild only.
	Steps       json.RawMessage
	CreatedAt   time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
	HeartbeatAt *time.Time
}

// HasImage reports whether a session may boot from the build's image.
func (b AgentRepoEnvironmentBuild) HasImage() bool {
	return b.ImageDigest != "" && b.ImageDeletedAt == nil
}

const agentRepoEnvironmentBuildColumns = `id, workspace_id, repo, version, trigger, status,
	coalesce(failure_code, ''), coalesce(failure_reason, ''), coalesce(sandbox_id, ''), coalesce(base_image, ''),
	image_deleted_at, coalesce(image_digest, ''), size_bytes, coalesce(head_sha, ''),
	created_at, started_at, finished_at, heartbeat_at`

func buildFields(b *AgentRepoEnvironmentBuild) []any {
	return []any{&b.ID, &b.WorkspaceID, &b.Repo, &b.Version, &b.Trigger, &b.Status,
		&b.FailureCode, &b.FailureReason, &b.SandboxID, &b.BaseImage,
		&b.ImageDeletedAt, &b.ImageDigest, &b.SizeBytes, &b.HeadSHA,
		&b.CreatedAt, &b.StartedAt, &b.FinishedAt, &b.HeartbeatAt}
}

func scanAgentRepoEnvironmentBuild(row pgx.Row) (AgentRepoEnvironmentBuild, error) {
	var b AgentRepoEnvironmentBuild
	err := row.Scan(buildFields(&b)...)
	return b, err
}

// lockAgentRepoEnvironmentBuilds serializes the queue of one repository's
// builds, so the rate count and the replaced queued build are read under it.
func lockAgentRepoEnvironmentBuilds(ctx context.Context, tx pgx.Tx, workspaceID, repo string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`,
		"agent-repo-environment-builds:"+workspaceID+"/"+repo)
	return err
}

// NewAgentRepoEnvironmentBuild is a build to queue.
type NewAgentRepoEnvironmentBuild struct {
	WorkspaceID string
	Repo        string
	Trigger     string
	// RateLimit builds may start per repository in RateWindow (0: no limit).
	RateLimit  int
	RateWindow time.Duration
	// IfIdle queues nothing (ErrAgentRepoEnvironmentBuildBusy) when the
	// repository already has a build queued or running, rather than replacing
	// the queued one: the daily refresh's mode.
	IfIdle bool
	// IfNeverBuilt queues nothing (ErrAgentRepoEnvironmentBuildBusy) when the
	// repository has any build at all: a session's first use (ADR111 D12).
	IfNeverBuilt bool
}

// QueueAgentRepoEnvironmentBuild queues a build of the repository's current
// environment: a clone-only build when it has no setup steps or no
// environment (ADR111 D12). A build already queued for it is cancelled,
// replaced by this one; a running one is left alone (ADR111 D3). Past
// RateLimit starts in RateWindow it is an *AgentRepoEnvironmentBuildRateError.
func (s *PGStore) QueueAgentRepoEnvironmentBuild(ctx context.Context, in NewAgentRepoEnvironmentBuild) (AgentRepoEnvironmentBuild, error) {
	var out AgentRepoEnvironmentBuild
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockAgentRepoEnvironmentBuilds(ctx, tx, in.WorkspaceID, in.Repo); err != nil {
			return err
		}
		version := AgentRepoEnvironmentCloneOnlyVersion
		if err := tx.QueryRow(ctx, `SELECT version FROM agent_repo_environments
			WHERE workspace_id = $1 AND repo = $2`, in.WorkspaceID, in.Repo).Scan(&version); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if in.IfIdle || in.IfNeverBuilt {
			var busy bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_repo_environment_builds
				WHERE workspace_id = $1 AND repo = $2 AND ($3 OR status IN (`+buildQueuedSQL+`, `+buildBuildingSQL+`)))`,
				in.WorkspaceID, in.Repo, in.IfNeverBuilt).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return ErrAgentRepoEnvironmentBuildBusy
			}
		}
		if in.RateLimit > 0 {
			rows, err := tx.Query(ctx, `SELECT started_at FROM agent_repo_environment_builds
				WHERE workspace_id = $1 AND repo = $2 AND started_at > now() - make_interval(secs => $3)
				ORDER BY started_at`, in.WorkspaceID, in.Repo, in.RateWindow.Seconds())
			if err != nil {
				return err
			}
			starts, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
			if err != nil {
				return err
			}
			if len(starts) >= in.RateLimit {
				return &AgentRepoEnvironmentBuildRateError{Limit: in.RateLimit, NextAt: starts[len(starts)-in.RateLimit].Add(in.RateWindow)}
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE agent_repo_environment_builds
			SET status = `+buildCancelledSQL+`, failure_reason = 'a newer build replaced it', finished_at = now()
			WHERE workspace_id = $1 AND repo = $2 AND status = `+buildQueuedSQL, in.WorkspaceID, in.Repo); err != nil {
			return err
		}
		var err error
		out, err = scanAgentRepoEnvironmentBuild(tx.QueryRow(ctx, `INSERT INTO agent_repo_environment_builds
			(id, workspace_id, repo, version, trigger) VALUES ($1, $2, $3, $4, $5)
			RETURNING `+agentRepoEnvironmentBuildColumns,
			ids.New(ids.AgentRepoEnvironmentBuild), in.WorkspaceID, in.Repo, version, in.Trigger))
		return err
	})
	var rate *AgentRepoEnvironmentBuildRateError
	if errors.Is(err, ErrAgentRepoEnvironmentBuildBusy) || errors.As(err, &rate) {
		return AgentRepoEnvironmentBuild{}, err
	}
	if err != nil {
		return AgentRepoEnvironmentBuild{}, fmt.Errorf("queue agent repo environment build: %w", err)
	}
	return out, nil
}

// AgentRepoEnvironmentBuildLimits bounds which queued build a claim may start.
type AgentRepoEnvironmentBuildLimits struct {
	// PerWorkspace builds run at once in one workspace.
	PerWorkspace int
	// LiveSandboxes is the workspace's concurrent agent sandbox limit, which
	// builds share with sessions (ADR111 D3); 0 is none.
	LiveSandboxes int
}

// ClaimedAgentRepoEnvironmentBuild is a build a claim started, with the
// environment it builds, read in the claim's transaction so the steps the
// builder runs are the version the build records.
type ClaimedAgentRepoEnvironmentBuild struct {
	Build       AgentRepoEnvironmentBuild
	Environment AgentRepoEnvironment
}

// maxClaimCandidates bounds the queued builds one claim looks at.
const maxClaimCandidates = 32

// ClaimAgentRepoEnvironmentBuild starts the oldest queued build whose
// repository runs none, whose workspace runs fewer than PerWorkspace and has
// a free agent sandbox slot, and returns it, or ErrNotFound when none may
// start. Every replica claims: a workspace's counts are read
// under its advisory lock, taken with try so a claim skips a workspace another
// is claiming in rather than waiting, and only the started row is locked.
func (s *PGStore) ClaimAgentRepoEnvironmentBuild(ctx context.Context, limits AgentRepoEnvironmentBuildLimits) (ClaimedAgentRepoEnvironmentBuild, error) {
	var out *ClaimedAgentRepoEnvironmentBuild
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT b.id, b.workspace_id, b.repo FROM agent_repo_environment_builds b
			WHERE b.status = `+buildQueuedSQL+` AND NOT EXISTS (SELECT 1 FROM agent_repo_environment_builds r
				WHERE r.workspace_id = b.workspace_id AND r.repo = b.repo AND r.status = `+buildBuildingSQL+`)
			ORDER BY b.created_at LIMIT $1`, maxClaimCandidates)
		if err != nil {
			return err
		}
		type candidate struct{ id, workspace, repo string }
		candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (candidate, error) {
			var c candidate
			err := row.Scan(&c.id, &c.workspace, &c.repo)
			return c, err
		})
		if err != nil {
			return err
		}
		admitted := map[string]bool{}
		for _, c := range candidates {
			ok, seen := admitted[c.workspace]
			if !seen {
				if ok, err = admitBuild(ctx, tx, c.workspace, limits); err != nil {
					return err
				}
				admitted[c.workspace] = ok
			}
			if !ok {
				continue
			}
			if out, err = startQueuedBuild(ctx, tx, c.id, c.workspace, c.repo); err != nil || out != nil {
				return err
			}
		}
		// Committed even when nothing started: it keeps the cancellations.
		return nil
	})
	if err != nil {
		return ClaimedAgentRepoEnvironmentBuild{}, fmt.Errorf("claim agent repo environment build: %w", err)
	}
	if out == nil {
		return ClaimedAgentRepoEnvironmentBuild{}, ErrNotFound
	}
	return *out, nil
}

// admitBuild reports whether a workspace may start one more build: its lock
// is free, it runs fewer than PerWorkspace, and it has a free agent sandbox
// slot.
func admitBuild(ctx context.Context, tx pgx.Tx, workspaceID string, limits AgentRepoEnvironmentBuildLimits) (bool, error) {
	var locked bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1, 0))`,
		"agent-repo-environment-builds:"+workspaceID).Scan(&locked); err != nil || !locked {
		return false, err
	}
	if limits.PerWorkspace > 0 {
		var building int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM agent_repo_environment_builds
			WHERE workspace_id = $1 AND status = `+buildBuildingSQL, workspaceID).Scan(&building); err != nil || building >= limits.PerWorkspace {
			return false, err
		}
	}
	if limits.LiveSandboxes > 0 {
		live, err := countActiveAgentSessions(ctx, tx, workspaceID, AgentSessionCount{WithSandbox: true})
		if err != nil || live >= limits.LiveSandboxes {
			return false, err
		}
	}
	return true, nil
}

// startQueuedBuild starts one queued build with its environment's current
// version, a clone-only build for a repository with no environment (ADR111
// D12), or returns nil when another claim took it.
func startQueuedBuild(ctx context.Context, tx pgx.Tx, id, workspaceID, repo string) (*ClaimedAgentRepoEnvironmentBuild, error) {
	env, err := scanAgentRepoEnvironment(tx.QueryRow(ctx, `SELECT `+agentRepoEnvironmentColumns+`
		FROM agent_repo_environments WHERE workspace_id = $1 AND repo = $2`, workspaceID, repo))
	if errors.Is(err, pgx.ErrNoRows) {
		env, err = CloneOnlyAgentRepoEnvironment(workspaceID, repo), nil
	}
	if err != nil {
		return nil, err
	}
	build, err := scanAgentRepoEnvironmentBuild(tx.QueryRow(ctx, `UPDATE agent_repo_environment_builds
		SET status = `+buildBuildingSQL+`, version = $2, started_at = now(), heartbeat_at = now()
		WHERE id = $1 AND status = `+buildQueuedSQL+` RETURNING `+agentRepoEnvironmentBuildColumns, id, env.Version))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ClaimedAgentRepoEnvironmentBuild{Build: build, Environment: env}, nil
}

// SetAgentRepoEnvironmentBuilder records a running build's builder sandbox
// and the agent image it runs. false when the build is no longer running.
func (s *PGStore) SetAgentRepoEnvironmentBuilder(ctx context.Context, id, sandboxID, baseImage string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_repo_environment_builds
		SET sandbox_id = $2, base_image = $3, heartbeat_at = now() WHERE id = $1 AND status = `+buildBuildingSQL, id, sandboxID, baseImage)
	return tag.RowsAffected() == 1, err
}

// HeartbeatAgentRepoEnvironmentBuild says a running build's worker is alive.
// false when the build is no longer running (cancelled, or failed by the
// sweeper), which stops the worker.
func (s *PGStore) HeartbeatAgentRepoEnvironmentBuild(ctx context.Context, id string) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_repo_environment_builds SET heartbeat_at = now()
		WHERE id = $1 AND status = `+buildBuildingSQL, id)
	return tag.RowsAffected() == 1, err
}

// ReserveAgentRepoEnvironmentBuildImage records a running build's image size
// before the image is copied, under the workspace's storage lock that imports
// take too, refused with *SandboxStorageLimitError when the workspace's
// retained images would pass limitBytes (ADR111 D9). The reservation counts
// while the build runs and stays with its image.
func (s *PGStore) ReserveAgentRepoEnvironmentBuildImage(ctx context.Context, workspaceID, buildID string, sizeBytes, limitBytes int64) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if err := lockSandboxStorage(ctx, tx, workspaceID); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, sandboxStorageBytesSQL, workspaceID).Scan(&used); err != nil {
			return err
		}
		if used+sizeBytes > limitBytes {
			return &SandboxStorageLimitError{UsedBytes: used}
		}
		tag, err := tx.Exec(ctx, `UPDATE agent_repo_environment_builds SET size_bytes = $3
			WHERE id = $1 AND workspace_id = $2 AND status = `+buildBuildingSQL, buildID, workspaceID, sizeBytes)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// AgentRepoEnvironmentBuildImage is a successful build's image and log.
type AgentRepoEnvironmentBuildImage struct {
	Digest    string
	SizeBytes int64
	HeadSHA   string
	Steps     json.RawMessage
}

// SucceedAgentRepoEnvironmentBuild settles a running build with its image.
// false when it is no longer running, and its image is then named by nothing.
func (s *PGStore) SucceedAgentRepoEnvironmentBuild(ctx context.Context, id string, image AgentRepoEnvironmentBuildImage) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_repo_environment_builds
		SET status = `+buildSuccessSQL+`, image_digest = $2, size_bytes = $3, head_sha = NULLIF($4, ''), steps = $5, finished_at = now()
		WHERE id = $1 AND status = `+buildBuildingSQL, id, image.Digest, image.SizeBytes, image.HeadSHA, storableJSON(orEmptyJSON(image.Steps, "[]")))
	return tag.RowsAffected() == 1, err
}

// FailAgentRepoEnvironmentBuild settles a running build as failed, releasing
// any storage it reserved. false when it is no longer running.
func (s *PGStore) FailAgentRepoEnvironmentBuild(ctx context.Context, id, code, reason string, steps json.RawMessage) (bool, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE agent_repo_environment_builds
		SET status = `+buildFailedSQL+`, failure_code = $2, failure_reason = $3, steps = $4, size_bytes = NULL, finished_at = now()
		WHERE id = $1 AND status = `+buildBuildingSQL, id, code, storable(reason), storableJSON(orEmptyJSON(steps, "[]")))
	return tag.RowsAffected() == 1, err
}

// FailStaleAgentRepoEnvironmentBuilds fails the running builds whose worker
// stopped saying it is alive for staleAfter (internal_error), or that have run
// past maxDuration (build_timeout), and returns them so their builders are
// terminated.
func (s *PGStore) FailStaleAgentRepoEnvironmentBuilds(ctx context.Context, staleAfter, maxDuration time.Duration) ([]AgentRepoEnvironmentBuild, error) {
	rows, err := collectWith(scanAgentRepoEnvironmentBuild)(s.Pool.Query(ctx, `UPDATE agent_repo_environment_builds
		SET status = `+buildFailedSQL+`, size_bytes = NULL, finished_at = now(),
		    failure_code = CASE WHEN started_at < now() - make_interval(secs => $2) THEN $3 ELSE $4 END,
		    failure_reason = CASE WHEN started_at < now() - make_interval(secs => $2)
		        THEN 'the build ran past its time limit' ELSE 'the build was interrupted; it runs again on its next trigger' END
		WHERE status = `+buildBuildingSQL+` AND (heartbeat_at < now() - make_interval(secs => $1) OR started_at < now() - make_interval(secs => $2))
		RETURNING `+agentRepoEnvironmentBuildColumns, staleAfter.Seconds(), maxDuration.Seconds(),
		AgentRepoEnvironmentBuildTimeout, AgentRepoEnvironmentBuildInternalError))
	if err != nil {
		return nil, fmt.Errorf("fail stale agent repo environment builds: %w", err)
	}
	return rows, nil
}

// GetAgentRepoEnvironmentBuild returns one build with its log, or ErrNotFound.
func (s *PGStore) GetAgentRepoEnvironmentBuild(ctx context.Context, id string) (AgentRepoEnvironmentBuild, error) {
	var b AgentRepoEnvironmentBuild
	err := s.Pool.QueryRow(ctx, `SELECT `+agentRepoEnvironmentBuildColumns+`, steps
		FROM agent_repo_environment_builds WHERE id = $1`, id).Scan(append(buildFields(&b), &b.Steps)...)
	if err != nil {
		return AgentRepoEnvironmentBuild{}, classify("agent repo environment build", err)
	}
	return b, nil
}

// AgentRepoEnvironmentBuildBinding is what binds a build principal to its
// builder: its workspace, repository, status and builder sandbox.
type AgentRepoEnvironmentBuildBinding struct {
	ID          string
	WorkspaceID string
	Repo        string
	Status      string
	SandboxID   string
}

// GetAgentRepoEnvironmentBuildBinding returns one build's binding, or
// ErrNotFound.
func (s *PGStore) GetAgentRepoEnvironmentBuildBinding(ctx context.Context, id string) (AgentRepoEnvironmentBuildBinding, error) {
	var b AgentRepoEnvironmentBuildBinding
	err := s.Pool.QueryRow(ctx, `SELECT id, workspace_id, repo, status, coalesce(sandbox_id, '')
		FROM agent_repo_environment_builds WHERE id = $1`, id).Scan(&b.ID, &b.WorkspaceID, &b.Repo, &b.Status, &b.SandboxID)
	if err != nil {
		return AgentRepoEnvironmentBuildBinding{}, classify("agent repo environment build", err)
	}
	return b, nil
}

// AgentRepoEnvironmentBuilds lists a repository's builds, newest first.
func (s *PGStore) AgentRepoEnvironmentBuilds(ctx context.Context, workspaceID, repo string, limit int) ([]AgentRepoEnvironmentBuild, error) {
	rows, err := collectWith(scanAgentRepoEnvironmentBuild)(s.Pool.Query(ctx, `SELECT `+agentRepoEnvironmentBuildColumns+`
		FROM agent_repo_environment_builds WHERE workspace_id = $1 AND repo = $2
		ORDER BY created_at DESC, id DESC LIMIT $3`, workspaceID, repo, limit))
	if err != nil {
		return nil, fmt.Errorf("list agent repo environment builds: %w", err)
	}
	return rows, nil
}

// LatestAgentRepoEnvironmentBuilds returns each repository's newest build in
// the workspace.
func (s *PGStore) LatestAgentRepoEnvironmentBuilds(ctx context.Context, workspaceID string) ([]AgentRepoEnvironmentBuild, error) {
	rows, err := collectWith(scanAgentRepoEnvironmentBuild)(s.Pool.Query(ctx, `SELECT DISTINCT ON (repo) `+agentRepoEnvironmentBuildColumns+`
		FROM agent_repo_environment_builds WHERE workspace_id = $1
		ORDER BY repo, created_at DESC, id DESC`, workspaceID))
	if err != nil {
		return nil, fmt.Errorf("list latest agent repo environment builds: %w", err)
	}
	return rows, nil
}

// AgentRepoEnvironmentBuildRef names a build's image.
type AgentRepoEnvironmentBuildRef struct {
	ID          string
	ImageDigest string
}

// NewestAgentRepoEnvironmentBuildImage returns the repository's newest
// successful build of version whose image a session may still boot from and
// that runs baseImage (ADR111 D4): one its builder ran on baseImage, with its
// own image, or one re-based onto baseImage, with that image. Else
// ErrNotFound.
func (s *PGStore) NewestAgentRepoEnvironmentBuildImage(ctx context.Context, workspaceID, repo, version, baseImage string) (AgentRepoEnvironmentBuildRef, error) {
	var out AgentRepoEnvironmentBuildRef
	err := s.Pool.QueryRow(ctx, `SELECT b.id, CASE WHEN b.base_image = $4 THEN b.image_digest ELSE r.image_digest END
		FROM agent_repo_environment_builds b
		LEFT JOIN agent_repo_environment_build_rebases r ON r.build_id = b.id AND r.base_image = $4
		WHERE b.workspace_id = $1 AND b.repo = $2 AND b.version = $3 AND (b.base_image = $4 OR r.build_id IS NOT NULL)
		  AND b.status = `+buildSuccessSQL+` AND b.image_digest IS NOT NULL AND b.image_deleted_at IS NULL
		ORDER BY b.finished_at DESC, b.id DESC LIMIT 1`, workspaceID, repo, version, baseImage).Scan(&out.ID, &out.ImageDigest)
	if err != nil {
		return AgentRepoEnvironmentBuildRef{}, classify("agent repo environment build", err)
	}
	return out, nil
}

// RetainAgentRepoEnvironmentBuilds applies a repository's retention (ADR111
// D8): every image but those of its keepImages newest successful builds is
// retired, and its terminal builds past the keepRecords newest that hold no
// image are removed.
func (s *PGStore) RetainAgentRepoEnvironmentBuilds(ctx context.Context, workspaceID, repo string, keepImages, keepRecords int) error {
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE agent_repo_environment_builds SET image_deleted_at = now()
			WHERE workspace_id = $1 AND repo = $2 AND image_digest IS NOT NULL AND image_deleted_at IS NULL
			  AND id NOT IN (SELECT id FROM agent_repo_environment_builds
			                 WHERE workspace_id = $1 AND repo = $2 AND status = `+buildSuccessSQL+`
			                 ORDER BY finished_at DESC, id DESC LIMIT $3)`, workspaceID, repo, keepImages); err != nil {
			return fmt.Errorf("retain agent repo environment build images: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM agent_repo_environment_builds
			WHERE workspace_id = $1 AND repo = $2 AND image_digest IS NULL
			  AND status IN (`+buildSuccessSQL+`, `+buildFailedSQL+`, `+buildCancelledSQL+`)
			  AND id NOT IN (SELECT id FROM agent_repo_environment_builds
			                 WHERE workspace_id = $1 AND repo = $2
			                 ORDER BY created_at DESC, id DESC LIMIT $3)`, workspaceID, repo, keepRecords); err != nil {
			return fmt.Errorf("retain agent repo environment build records: %w", err)
		}
		return nil
	})
}

// AgentRepoEnvironmentBuildImageIDs lists the workspace's builds whose images
// the registry may still hold, for a workspace delete.
func (s *PGStore) AgentRepoEnvironmentBuildImageIDs(ctx context.Context, workspaceID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id FROM agent_repo_environment_builds
		WHERE workspace_id = $1 AND image_digest IS NOT NULL`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list agent repo environment build images: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// AgentRepoEnvironmentBuildPurge paces the deletion of retired images.
type AgentRepoEnvironmentBuildPurge struct {
	// Grace is how long a retired image stays in the registry.
	Grace time.Duration
	// Backoff is the wait after a claim, doubled per earlier attempt up to
	// MaxBackoff: the next claim of an image whose delete failed.
	Backoff    time.Duration
	MaxBackoff time.Duration
	Limit      int
}

// ClaimAgentRepoEnvironmentBuildPurges claims retired images past their grace
// whose delete is due, and defers each one's next attempt, so one replica
// deletes each and a failure backs off.
func (s *PGStore) ClaimAgentRepoEnvironmentBuildPurges(ctx context.Context, p AgentRepoEnvironmentBuildPurge) ([]AgentRepoEnvironmentBuild, error) {
	rows, err := collectWith(scanAgentRepoEnvironmentBuild)(s.Pool.Query(ctx, `UPDATE agent_repo_environment_builds
		SET purge_attempts = purge_attempts + 1,
		    purge_after = now() + least(make_interval(secs => $2) * power(2, purge_attempts), make_interval(secs => $3))
		WHERE id IN (SELECT id FROM agent_repo_environment_builds
		             WHERE image_digest IS NOT NULL AND image_deleted_at < now() - make_interval(secs => $1)
		               AND (purge_after IS NULL OR purge_after <= now())
		             ORDER BY image_deleted_at LIMIT $4 FOR UPDATE SKIP LOCKED)
		RETURNING `+agentRepoEnvironmentBuildColumns, p.Grace.Seconds(), p.Backoff.Seconds(), p.MaxBackoff.Seconds(), p.Limit))
	if err != nil {
		return nil, fmt.Errorf("claim agent repo environment build purges: %w", err)
	}
	return rows, nil
}

// ClearAgentRepoEnvironmentBuildImage records that the registry no longer
// holds a retired build's image.
func (s *PGStore) ClearAgentRepoEnvironmentBuildImage(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE agent_repo_environment_builds SET image_digest = NULL
		WHERE id = $1 AND image_deleted_at IS NOT NULL`, id)
	return err
}

// agentRepoSnapshotSetSQL is the repositories that keep a snapshot (ADR111
// D12), as (workspace_id, repo): every repository with an environment, every
// one a session of the workspace was active on within the window ($1
// seconds), and every one an enabled automation names. A session's
// updated_at moves with each of its dispatches.
const agentRepoSnapshotSetSQL = `SELECT workspace_id, repo FROM agent_repo_environments
	UNION SELECT workspace_id, repo FROM agent_sessions WHERE repo <> '' AND updated_at > now() - make_interval(secs => $1)
	UNION SELECT workspace_id, lower(template->>'repo') FROM agent_automations WHERE enabled AND coalesce(template->>'repo', '') <> ''`

// AgentRepoEnvironmentRefresh is a repository that keeps a snapshot and has
// no build queued or running, with its environment's version (the clone-only
// version without one) and its newest build if it has one: a candidate for
// the daily refresh. Newest carries its status, failure code, version, agent
// image and times, and InternalFailures is how many of its latest builds, the
// newest included, bex itself failed in a row, among the ones still recorded.
type AgentRepoEnvironmentRefresh struct {
	WorkspaceID      string
	Repo             string
	Version          string
	Newest           *AgentRepoEnvironmentBuild
	InternalFailures int
}

// AgentRepoEnvironmentRefreshes lists every refresh candidate among the
// repositories that keep a snapshot, with sessions active within window.
func (s *PGStore) AgentRepoEnvironmentRefreshes(ctx context.Context, window time.Duration) ([]AgentRepoEnvironmentRefresh, error) {
	rows, err := s.Pool.Query(ctx, `WITH used AS (`+agentRepoSnapshotSetSQL+`)
		SELECT u.workspace_id, u.repo, coalesce(e.version, `+cloneOnlyVersionSQL+`),
		       b.status, coalesce(b.failure_code, ''), b.version, coalesce(b.base_image, ''), b.created_at, b.finished_at,
		       (SELECT count(*) FROM (SELECT bool_and(f.status = '`+AgentRepoEnvironmentBuildFailed+`' AND coalesce(f.failure_code, '') = 'internal_error')
		                                     OVER (ORDER BY f.created_at DESC, f.id DESC) AS internal
		                              FROM agent_repo_environment_builds f
		                              WHERE f.workspace_id = u.workspace_id AND f.repo = u.repo) f WHERE f.internal)
		FROM used u
		LEFT JOIN agent_repo_environments e ON e.workspace_id = u.workspace_id AND e.repo = u.repo
		LEFT JOIN LATERAL (SELECT status, failure_code, version, base_image, created_at, finished_at
		                   FROM agent_repo_environment_builds b
		                   WHERE b.workspace_id = u.workspace_id AND b.repo = u.repo
		                   ORDER BY created_at DESC, id DESC LIMIT 1) b ON true
		WHERE length(u.repo) BETWEEN 3 AND 255 AND coalesce(b.status, '') NOT IN (`+buildQueuedSQL+`, `+buildBuildingSQL+`)
		ORDER BY u.workspace_id, u.repo`, window.Seconds())
	if err != nil {
		return nil, fmt.Errorf("list agent repo environment refreshes: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AgentRepoEnvironmentRefresh, error) {
		var r AgentRepoEnvironmentRefresh
		var status, code, version, base *string
		var created *time.Time
		var finished *time.Time
		if err := row.Scan(&r.WorkspaceID, &r.Repo, &r.Version, &status, &code, &version, &base, &created, &finished, &r.InternalFailures); err != nil {
			return r, err
		}
		if status != nil {
			r.Newest = &AgentRepoEnvironmentBuild{WorkspaceID: r.WorkspaceID, Repo: r.Repo, Status: *status, FailureCode: *code,
				Version: *version, BaseImage: *base, CreatedAt: *created, FinishedAt: finished}
		}
		return r, nil
	})
}

// AgentRepoSnapshotInUse reports whether a repository keeps a snapshot: it
// has an environment, a session of the workspace was active on it within
// window, or an enabled automation names it (ADR111 D12).
func (s *PGStore) AgentRepoSnapshotInUse(ctx context.Context, workspaceID, repo string, window time.Duration) (bool, error) {
	var used bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM (`+agentRepoSnapshotSetSQL+`) u WHERE u.workspace_id = $2 AND u.repo = $3)`,
		window.Seconds(), workspaceID, repo).Scan(&used)
	if err != nil {
		return false, fmt.Errorf("read agent repo snapshot use: %w", err)
	}
	return used, nil
}

// AgentRepoSnapshotRepositories lists, by name, the workspace's repositories
// that keep a snapshot but have no environment: those a session was active
// on within window or an enabled automation names.
func (s *PGStore) AgentRepoSnapshotRepositories(ctx context.Context, workspaceID string, window time.Duration) ([]string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.repo FROM (`+agentRepoSnapshotSetSQL+`) u WHERE u.workspace_id = $2
		EXCEPT SELECT repo FROM agent_repo_environments WHERE workspace_id = $2
		ORDER BY 1`, window.Seconds(), workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list agent repo snapshot repositories: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// RetireUnusedAgentRepoEnvironmentBuilds ends the builds of every repository
// that no longer keeps a snapshot (ADR111 D8, D12): its queued builds are
// cancelled and its images retired, so no session boots from them and the
// purge deletes them. A running build finishes, and the next pass retires its
// image. It returns how many images it retired.
func (s *PGStore) RetireUnusedAgentRepoEnvironmentBuilds(ctx context.Context, window time.Duration) (int64, error) {
	var retired int64
	err := s.withTx(ctx, func(tx pgx.Tx) error {
		unused := `NOT EXISTS (SELECT 1 FROM (` + agentRepoSnapshotSetSQL + `) u WHERE u.workspace_id = b.workspace_id AND u.repo = b.repo)`
		if _, err := tx.Exec(ctx, `UPDATE agent_repo_environment_builds b
			SET status = `+buildCancelledSQL+`, failure_reason = $2, finished_at = now()
			WHERE status = `+buildQueuedSQL+` AND `+unused, window.Seconds(), buildUnusedReason); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE agent_repo_environment_builds b SET image_deleted_at = now()
			WHERE image_digest IS NOT NULL AND image_deleted_at IS NULL AND status = `+buildSuccessSQL+` AND `+unused, window.Seconds())
		retired = tag.RowsAffected()
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("retire unused agent repo environment builds: %w", err)
	}
	return retired, nil
}

// buildUnusedReason is why a queued build of a repository that no longer
// keeps a snapshot was cancelled.
const buildUnusedReason = "no session or automation uses the repository any more"

// AgentRepoEnvironmentBuildsToRebase lists, oldest first and at most limit,
// the builds to re-base onto baseImage (ADR111 D4): each repository's newest
// successful clone-only build, while clone-only is its environment's version,
// whose image is not retired, which its builder ran on another agent image
// and which has not been re-based onto baseImage.
func (s *PGStore) AgentRepoEnvironmentBuildsToRebase(ctx context.Context, baseImage string, limit int) ([]AgentRepoEnvironmentBuild, error) {
	rows, err := collectWith(scanAgentRepoEnvironmentBuild)(s.Pool.Query(ctx, `SELECT `+agentRepoEnvironmentBuildColumns+` FROM (
			SELECT DISTINCT ON (b.workspace_id, b.repo) b.* FROM agent_repo_environment_builds b
			LEFT JOIN agent_repo_environments e ON e.workspace_id = b.workspace_id AND e.repo = b.repo
			WHERE b.status = `+buildSuccessSQL+` AND b.version = `+cloneOnlyVersionSQL+`
			  AND coalesce(e.version, `+cloneOnlyVersionSQL+`) = `+cloneOnlyVersionSQL+`
			ORDER BY b.workspace_id, b.repo, b.finished_at DESC, b.id DESC) b
		WHERE b.image_digest IS NOT NULL AND b.image_deleted_at IS NULL AND coalesce(b.base_image, '') NOT IN ('', $1)
		  AND NOT EXISTS (SELECT 1 FROM agent_repo_environment_build_rebases r WHERE r.build_id = b.id AND r.base_image = $1)
		ORDER BY b.finished_at LIMIT $2`, baseImage, limit))
	if err != nil {
		return nil, fmt.Errorf("list agent repo environment builds to rebase: %w", err)
	}
	return rows, nil
}

// RecordAgentRepoEnvironmentBuildRebase records a build's image re-based onto
// baseImage. A second record for the same agent image keeps the first.
func (s *PGStore) RecordAgentRepoEnvironmentBuildRebase(ctx context.Context, buildID, baseImage, digest string) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO agent_repo_environment_build_rebases (build_id, base_image, image_digest)
		VALUES ($1, $2, $3) ON CONFLICT (build_id, base_image) DO NOTHING`, buildID, baseImage, digest)
	if err != nil {
		return fmt.Errorf("record agent repo environment build rebase: %w", err)
	}
	return nil
}
