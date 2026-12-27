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

// Package authz is the production authorization checker: OpenFGA over its HTTP
// API, satisfying core.Checker. It is a peer feature package — the feature
// services gate on core.Checker (fake in tests, this in production); the
// composition root wires NewOpenFGAChecker onto each service's Base.Authz.
// It leans on the core leaf only, never on a feature package, so an
// authorization check cannot drag a feature's store/github dependencies
// (depguard checker-leans-on-core, lego/backend/.golangci.yml).
package authz

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// openfgaChecker implements core.Checker over OpenFGA's HTTP API. The store is
// resolved by name once (deduplicated across concurrent cold-start checks);
// positive checks are cached briefly (revocation takes effect within the TTL),
// negatives never are (a fresh grant applies immediately); concurrent identical
// checks within one tuple-write epoch coalesce into one upstream call, which
// also writes the cache once.
type openfgaChecker struct {
	baseURL string
	token   string // preshared API key
	client  *http.Client
	group   singleflight.Group

	mu      sync.Mutex
	storeID string
	// writeEpoch counts completed tuple writes (grants and deletes alike) and
	// evictions. A Check snapshots it before asking upstream and may only
	// cache its positive while the epoch is unchanged, so a revoke that lands
	// mid-flight cannot be resurrected by the answer it was meant to
	// invalidate; and the epoch is part of the coalescing key, so a Check
	// that begins after any write completed cannot join a call issued before
	// it — whose answer predates the write in either direction (a stale
	// positive after a revoke, a stale negative after a grant).
	writeEpoch uint64
	cache      *core.TTLCache[bool]
}

// NewOpenFGAChecker returns the production core.Checker talking to the
// cluster-internal OpenFGA API with its preshared key.
func NewOpenFGAChecker(baseURL, token string) core.Checker {
	return &openfgaChecker{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		token:   token,
		client:  &http.Client{Timeout: 5 * time.Second, Transport: core.OryTransport},
		cache:   core.NewTTLCache[bool](),
	}
}

func (o *openfgaChecker) Check(ctx context.Context, subject, relation, object string) (bool, error) {
	key := subject + "\x00" + relation + "\x00" + object
	if allowed, ok := o.cache.Get(key); ok {
		return allowed, nil // only positives are ever put
	}
	return o.checkMissed(ctx, key, subject, relation, object)
}

// checkMissed is Check past its cache miss: it joins the identical check in
// flight, or starts one.
func (o *openfgaChecker) checkMissed(ctx context.Context, key, subject, relation, object string) (bool, error) {
	// The epoch is part of the coalescing key: a Check that starts after a
	// tuple write completed must not join a call issued before it, whose
	// answer predates the write and would be handed back as this caller's
	// decision.
	epoch := o.writeGeneration()
	v, err, _ := o.group.Do(strconv.FormatUint(epoch, 10)+"\x00"+key, func() (any, error) {
		// An identical check may have cached its positive and left the group
		// since this caller's miss. A revoke evicts what it invalidates, so a
		// hit here is as current as a hit in Check.
		if allowed, ok := o.cache.Get(key); ok {
			return allowed, nil
		}
		allowed, err := o.checkUpstream(ctx, subject, relation, object)
		if err == nil && allowed {
			o.cachePositive(key, epoch)
		}
		return allowed, err
	})
	if err != nil {
		return false, err
	}
	return v.(bool), nil
}

// writeGeneration snapshots the tuple-write counter. Taken before the upstream
// question so a write completing while it is in flight invalidates the answer.
func (o *openfgaChecker) writeGeneration() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.writeEpoch
}

// cachePositive stores a positive only when no revocation completed since
// epoch. The compare and the Put share mu with the revoke's increment, so a
// stale answer can neither be written after its eviction nor slip in between
// the increment and the eviction. An unrelated concurrent revoke only costs one
// missed cache entry, never a wrong decision.
func (o *openfgaChecker) cachePositive(key string, epoch uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.writeEpoch != epoch {
		return
	}
	o.cache.Put(key, true, time.Now().Add(core.PositiveTTL))
}

// CheckFresh answers a decision straight from OpenFGA, bypassing the positive
// cache entirely (it neither reads nor populates it). It satisfies
// core.FreshChecker so an issuance verb can fail closed on a just-revoked
// membership/key inside the ≤PositiveTTL window a cached Check would still allow
// (round-5 finding 4). Not singleflighted: issuance is rare, so coalescing buys
// nothing and would risk sharing a cached-elsewhere positive.
func (o *openfgaChecker) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	return o.checkUpstream(ctx, subject, relation, object)
}

// checkRequest is OpenFGA's check body (a tagged struct keeps the hot path free
// of map allocation + key sorting).
type checkRequest struct {
	TupleKey tupleKey `json:"tuple_key"`
}

func (o *openfgaChecker) checkUpstream(ctx context.Context, subject, relation, object string) (bool, error) {
	storeID, err := o.store(ctx)
	if err != nil {
		return false, err
	}
	var req checkRequest
	req.TupleKey.User, req.TupleKey.Relation, req.TupleKey.Object = subject, relation, object
	body, _ := json.Marshal(req)
	var out struct {
		Allowed bool `json:"allowed"`
	}
	if err := core.DoJSONRead(ctx, o.client, o.baseURL+"/stores/"+storeID+"/check", o.token, body, http.StatusOK, &out); err != nil {
		return false, err
	}
	return out.Allowed, nil
}

// tupleKey is one OpenFGA tuple (user/relation/object) — shared by writes and
// deletes so the hot path stays allocation-light.
type tupleKey struct {
	User     string `json:"user"`
	Relation string `json:"relation"`
	Object   string `json:"object"`
}

// writeRequest is OpenFGA's /write body — a batch of tuples to add and/or
// remove. Only the non-empty side is sent (OpenFGA rejects an empty writes or
// deletes block), so grant marshals writes and revoke marshals deletes.
type writeRequest struct {
	Writes  *tupleBatch `json:"writes,omitempty"`
	Deletes *tupleBatch `json:"deletes,omitempty"`
}

type tupleBatch struct {
	TupleKeys []tupleKey `json:"tuple_keys"`
	// OnDuplicate (writes) and OnMissing (deletes) are "ignore" on every batch
	// bex sends. Without them OpenFGA answers 400 write_failed_due_to_invalid_input
	// to a write of a tuple that already exists and to a delete of one that does
	// not, so a retried grant or revoke failed the same way forever (w21/099).
	OnDuplicate string `json:"on_duplicate,omitempty"`
	OnMissing   string `json:"on_missing,omitempty"`
}

// ignoreConflict is the value both options take: the tuple is already in the
// state the write asks for.
const ignoreConflict = "ignore"

// maxTuplesPerWrite is OpenFGA's default cap on the tuples of one /write
// (OPENFGA_MAX_TUPLES_PER_WRITE, 100).
const maxTuplesPerWrite = 100

// writeTuple sends one add (delete=false) or remove (delete=true) to OpenFGA's
// /write — the shared path for every grant/revoke membership write, idempotent
// on both sides (see tupleBatch). Production runs OpenFGA v1.18.1 and the
// backend suite v1.18.3; both honor the options.
func (o *openfgaChecker) writeTuple(ctx context.Context, del bool, tk tupleKey) error {
	return o.writeTuples(ctx, del, []tupleKey{tk})
}

// writeTuples is writeTuple for many tuples, in requests of at most
// maxTuplesPerWrite.
func (o *openfgaChecker) writeTuples(ctx context.Context, del bool, keys []tupleKey) error {
	storeID, err := o.store(ctx)
	if err != nil {
		return err
	}
	for start := 0; start < len(keys); start += maxTuplesPerWrite {
		batch := keys[start:min(start+maxTuplesPerWrite, len(keys))]
		var req writeRequest
		if del {
			req.Deletes = &tupleBatch{TupleKeys: batch, OnMissing: ignoreConflict}
		} else {
			req.Writes = &tupleBatch{TupleKeys: batch, OnDuplicate: ignoreConflict}
		}
		body, _ := json.Marshal(req)
		if err := core.DoJSON(ctx, o.client, http.MethodPost, o.baseURL+"/stores/"+storeID+"/write", o.token, body, http.StatusOK, nil); err != nil {
			return err
		}
		// The batch is in OpenFGA now: bump the epoch so a Check that begins
		// after this write cannot join (or cache from) a call issued before
		// it. Per batch, not per call, so a failure mid-call still invalidates
		// the batches that landed; a failed batch bumps nothing. Grants bump
		// without evicting — a cached positive stays valid under a grant
		// (TestOrganizationWritesEvictNothing) — only the coalescing changes.
		o.mu.Lock()
		o.writeEpoch++
		o.mu.Unlock()
	}
	return nil
}

// evict drops every cached positive whose key matches, and bumps the epoch
// under the same lock that guards cachePositive, so a Check that read
// upstream before the change re-checks the epoch and skips its now-stale
// positive.
func (o *openfgaChecker) evict(match func(key string) bool) {
	o.mu.Lock()
	o.writeEpoch++
	o.cache.DeleteKeyIf(match)
	o.mu.Unlock()
}

// GrantWorkspaceAdmin writes the membership tuple `<subject> admin
// workspace:<tenantID>` — how a freshly minted tenant becomes a real OpenFGA
// workspace, replacing the model's `workspace:default` placeholder (w1/m2). It
// satisfies store.MembershipGranter (and workspaces.WorkspaceGranter)
// structurally, so those packages keep no dependency on this one.
func (o *openfgaChecker) GrantWorkspaceAdmin(ctx context.Context, tenantID, subject string) error {
	return o.GrantWorkspaceRole(ctx, tenantID, subject, "admin")
}

// GrantWorkspaceMember writes `<subject> developer workspace:<tenantID>` — the
// membership a minted API key gets (w1/m9). developer is least privilege that
// still covers every resource verb (can_create/can_operate/
// can_view_sensitive/can_manage_keys/can_view_logs/can_view): a machine
// credential manages resources, not org settings (members/billing), which
// admin would unlock.
func (o *openfgaChecker) GrantWorkspaceMember(ctx context.Context, tenantID, subject string) error {
	return o.GrantWorkspaceRole(ctx, tenantID, subject, "developer")
}

// GrantWorkspaceRole writes an arbitrary role tuple `<subject> <relation>
// workspace:<tenantID>` — the general membership write the w4/m12 team surface
// uses to seat any of Render's five roles (viewer/contributor/developer/admin/
// billing), where GrantWorkspaceAdmin/GrantWorkspaceMember cover only the two
// fixed cases (owner, bound key). A role change is a Revoke of the old relation
// then a Grant of the new; a redeemed invite is a Grant of its role. relation is
// the FGA relation name, which equals the tenant_members.role string.
func (o *openfgaChecker) GrantWorkspaceRole(ctx context.Context, tenantID, subject, relation string) error {
	return o.writeTuple(ctx, false, tupleKey{User: subject, Relation: relation, Object: "workspace:" + tenantID})
}

// GrantAgentSessionWorkspace makes an agent session a first-class OpenFGA
// object. Every session decision derives through this parent tuple; no caller
// tuple is copied onto the session, so later workspace role changes take effect
// without rewriting every session (ADR047 gap 6 / w3/m39).
func (o *openfgaChecker) GrantAgentSessionWorkspace(ctx context.Context, sessionID, workspaceID string) error {
	return o.writeTuple(ctx, false, tupleKey{
		User:     "workspace:" + workspaceID,
		Relation: "workspace",
		Object:   core.AgentSessionObject(sessionID),
	})
}

// RevokeWorkspaceMember removes a subject's membership tuple from a workspace —
// the delete side of both workspace teardown (workspaces.WorkspaceRevoker) and
// API-key revoke (w1/m9: the bound client stops authorizing, subject to
// bex-api's ≤30s positive-check cache). relation is the member's role ("admin"
// for a workspace owner, "developer" for a bound key; w4/m12's roles revoke
// through the same path). A tuple that's already gone is not an error, so a
// retried revoke/delete is idempotent (writeTuple).
func (o *openfgaChecker) RevokeWorkspaceMember(ctx context.Context, tenantID, subject, relation string) error {
	if err := o.writeTuple(ctx, true, tupleKey{User: subject, Relation: relation, Object: "workspace:" + tenantID}); err != nil {
		return err
	}
	// Evict every cached positive for the revoked subject (round-6 #16): the
	// key layout is subject\x00relation\x00object, so the subject prefix covers
	// the workspace decision AND every resource-scoped decision derived from
	// the membership. Same-replica revocation is then immediate; other
	// replicas' caches still drain within PositiveTTL, which is why the
	// destructive/issuance verbs additionally use CheckFresh.
	//
	o.evict(func(key string) bool { return strings.HasPrefix(key, subject+"\x00") })
	return nil
}

// WriteOrganizationTuples applies an org change's tuples (w7/m464, ADR115
// D5), satisfying core.OrganizationTupleWriter: the deletes first, so a write
// that fails never leaves a removed grant standing, then the writes. Both
// sides are idempotent (tupleBatch). A delete evicts every cached positive it
// can have fed: the deleted subject's (a role tuple), and every decision on
// the deleted tuple's object (a workspace's org or public link feeds every
// member's can_join on it).
func (o *openfgaChecker) WriteOrganizationTuples(ctx context.Context, writes, deletes []core.Tuple) error {
	keys := func(tuples []core.Tuple) []tupleKey {
		out := make([]tupleKey, len(tuples))
		for i, t := range tuples {
			out[i] = tupleKey(t)
		}
		return out
	}
	if len(deletes) > 0 {
		if err := o.writeTuples(ctx, true, keys(deletes)); err != nil {
			return err
		}
		o.evict(func(key string) bool {
			for _, t := range deletes {
				if strings.HasPrefix(key, t.User+"\x00") || strings.HasSuffix(key, "\x00"+t.Object) {
					return true
				}
			}
			return false
		})
	}
	if len(writes) == 0 {
		return nil
	}
	return o.writeTuples(ctx, false, keys(writes))
}

// store resolves the `bex` store id by name once, deduplicating the lookup
// across concurrent cold-start checks.
func (o *openfgaChecker) store(ctx context.Context) (string, error) {
	o.mu.Lock()
	id := o.storeID
	o.mu.Unlock()
	if id != "" {
		return id, nil
	}
	v, err, _ := o.group.Do("\x00store", func() (any, error) {
		var out struct {
			Stores []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"stores"`
		}
		if err := core.DoJSON(ctx, o.client, http.MethodGet, o.baseURL+"/stores?page_size=100", o.token, nil, http.StatusOK, &out); err != nil {
			return "", err
		}
		for _, s := range out.Stores {
			if s.Name == "bex" {
				o.mu.Lock()
				o.storeID = s.ID
				o.mu.Unlock()
				return s.ID, nil
			}
		}
		return "", core.Err(`openfga store "bex" not found — run scripts/ops/authz-model.sh`)
	})
	if err != nil {
		return "", err
	}
	return v.(string), nil
}
