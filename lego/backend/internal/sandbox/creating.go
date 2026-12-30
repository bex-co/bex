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
	"log"
	"strconv"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The create answers at once (w22/m791, ADR104 § The create answers at once).
//
// Render's create answers 201 with the sandbox `creating`, and its CLI's
// --wait and its SDKs' waits poll the sandbox until it runs. OpenSandbox's
// create answers only once the pod runs, which for a first pull of a large
// image takes longer than a request may (core.RequestBudget). So a Render
// create answers once everything that can refuse it has passed and its group
// slot, name, allow-list policy and record are written; the OpenSandbox create
// then goes on after the answer (finishCreate). The record answers reads until
// OpenSandbox lists the sandbox, and exactly one of the replica that started
// the create, every replica's sweep (settleCreates) and a terminate
// (endCreating) settles, fails or ends it: SettleSandboxCreate,
// FailSandboxCreate and EndSandboxCreate claim the record. Agent-session
// sandboxes keep their synchronous create (createResolved).

// pendingCreate is a Render create every check has passed: its group slot,
// its name and an allow-list sandbox's own policy are held.
type pendingCreate struct {
	createSpec
	ws, id, groupID string
	name            *string
	policy          *NetworkPolicy
	// mounts are the shared filesystems the sandbox mounts (w6/m888), which
	// its record keeps.
	mounts []store.SandboxSharedFilesystemMount
	// creating is the sandbox's view while its create runs: the answer, and
	// what its record holds.
	creating Sandbox
	restored *store.SandboxSnapshot
	started  time.Time
}

// prepareCreate resolves a Render create and takes what it holds before
// OpenSandbox is asked: the sandbox's name and its exposed ports, written
// under the id about to be created so a listed sandbox never appears without
// them, and an allow-list sandbox's own policy, which exists before the Pod
// does so the Pod is never selected by anything looser than its own rules.
// Nothing is held when it fails, except the slot, which the caller gives back.
func (s *Service) prepareCreate(ctx context.Context, req CreateRequest, ws, publicID, groupID, template string, tmpl Template, plan Plan, timeout, idle int, policy *NetworkPolicy, ports []int, restored *store.SandboxSnapshot) (*pendingCreate, error) {
	p := &pendingCreate{ws: ws, id: publicID, groupID: groupID, policy: policy, restored: restored}
	allowList := policy.Default == NetworkPolicyAllowList
	if allowList && s.SandboxEgress == nil {
		return nil, fmt.Errorf("%w: sandbox allow-list network policies are not configured", core.ErrSandboxesUnavailable)
	}
	extra := map[string]string{
		metadataPublicID:    publicID,
		metadataIdleTimeout: strconv.Itoa(idle),
		metadataEgress:      string(policy.Default),
	}
	if groupID != "" {
		extra[metadataSandboxGroup] = groupID
	}
	https, err := s.sandboxHTTPS(ctx, ws, groupID, policy.Default)
	if err != nil {
		return nil, err
	}
	if https != "" {
		extra[metadataHTTPS] = https
	}
	if restored != nil {
		extra[metadataSourceImage] = restored.ID
		if restored.SourceBuildID != nil && *restored.SourceBuildID != "" {
			extra[metadataSourceBuild] = *restored.SourceBuildID
		}
	} else if buildID := importedBuildID(tmpl.Image); buildID != "" {
		extra[metadataSourceImage] = buildID
		extra[metadataSourceBuild] = buildID
	}
	var env map[string]string
	tmpl.Entrypoint, env = s.Broker.Inject(ctx, policy, tmpl, req.Env)
	spec, err := s.resolveCreate(ctx, ws, template, tmpl, plan, timeout, policy, env, extra)
	if err != nil {
		return nil, err
	}
	// Once the payment and billing gates have passed, and before anything
	// else is held: each shared filesystem is resolved (created when the
	// workspace has none by its name) and its directory is made on the store
	// before OpenSandbox is asked, so the pod's first write is under its
	// quota. A filesystem stays when the create fails after this, as one
	// POST /v1/shared-filesystems made would.
	if p.mounts, spec.volumes, err = s.resolveSharedFilesystemMounts(ctx, ws, req.SharedFilesystems); err != nil {
		return nil, err
	}
	stampSharedFilesystems(spec.metadata, p.mounts)
	p.createSpec = spec
	if req.Name != "" {
		if err := s.Names.SetSandboxName(ctx, ws, publicID, req.Name); err != nil {
			return nil, err
		}
		p.name = &req.Name
	}
	if err := s.exposeCreatePorts(ctx, ws, publicID, ports); err != nil {
		s.dropHolds(ctx, ws, Sandbox{ID: publicID, Name: p.name})
		return nil, err
	}
	if allowList {
		if err := s.SandboxEgress.Apply(ctx, store.SandboxNamespace(ws), publicID, groupID, ruleDomains(policy.Rules)); err != nil {
			s.dropHolds(ctx, ws, Sandbox{ID: publicID, Name: p.name})
			return nil, err
		}
	}
	p.creating = s.createdView(p, spec.pending())
	return p, nil
}

// sandboxHTTPS is the metadataHTTPS stamp of a sandbox in groupID whose Pod is
// starting (w8-routine/m989, ADR122 D6 item 8). An allow-all sandbox is direct
// until its group's first brokered credential, enabled or disabled, is
// created, so its TCP 443 leaves directly as every other port does, and
// brokered from then on, even once the group's credentials are deleted
// (w8-routine/492), so the broker injects every credential the group gets.
// Render's gateway likewise reads a group's credentials as the sandbox starts:
// one started before its group's very first credential gets it after a
// suspend and resume (render.com/docs/sandboxes-brokered-credentials, FAQ).
// No other sandbox is stamped: deny-all reaches nothing, an allow-list
// sandbox's own policy hands its 443 to the broker whatever its group holds,
// and a sandbox outside a group is never redirected. Without a credential
// store bex stamps nothing, so the redirect keeps today's selection. A failed
// lookup refuses the start: a guessed direct would cost a credentialed group's
// sandbox its injection.
func (s *Service) sandboxHTTPS(ctx context.Context, ws, groupID string, policy NetworkPolicyDefault) (string, error) {
	if groupID == "" || policy != NetworkPolicyAllowAll || s.Credentials == nil {
		return "", nil
	}
	brokered, err := s.Credentials.SandboxGroupBrokered(ctx, ws, groupID)
	if err != nil {
		return "", fmt.Errorf("read the sandbox group's credentials: %w", err)
	}
	if brokered {
		return appv1alpha1.SandboxHTTPSBrokered, nil
	}
	return appv1alpha1.SandboxHTTPSDirect, nil
}

// createdView is the sandbox's public read shape from raw, with what its
// create holds outside OpenSandbox: its group, its name, its shared
// filesystems and an allow-list's rules.
func (s *Service) createdView(p *pendingCreate, raw osSandbox) Sandbox {
	box := s.sandboxView(raw)
	box.SandboxGroupID, box.Name = p.groupID, p.name
	box.sharedFilesystems = mountViews(p.mounts)
	if p.policy.Default == NetworkPolicyAllowList {
		box.NetworkPolicy = p.policy
	}
	return box
}

// createNow creates the sandbox within the request and answers it running.
// It serves a deployment without the control-plane store (Records nil), which
// has no record to answer for a sandbox OpenSandbox does not list yet, or to
// keep a failure after the answer.
func (s *Service) createNow(ctx context.Context, p *pendingCreate) (Sandbox, error) {
	raw, err := s.startSandbox(ctx, p.ws, p.createSpec, nil)
	if err != nil {
		s.dropHolds(ctx, p.ws, p.creating)
		s.releaseFailedCreate(ctx, p.ws, p.id, err)
		return Sandbox{}, err
	}
	s.Metrics.observeCreate(nil, s.Now().Sub(p.started))
	s.recordCreated(ctx, p.ws, p.creating)
	s.settleCreated(ctx, p.ws, raw, manualCause(ctx))
	s.createUsed(ctx, p)
	return s.createdView(p, raw), nil
}

// answerCreate records the sandbox creating, starts its create and answers
// it.
func (s *Service) answerCreate(ctx context.Context, p *pendingCreate) (Sandbox, error) {
	if err := s.recordCreating(ctx, p.ws, p.creating, p.mounts); err != nil {
		s.dropHolds(ctx, p.ws, p.creating)
		s.releaseSlot(ctx, p.ws, p.id)
		return Sandbox{}, err
	}
	s.recordCreated(ctx, p.ws, p.creating)
	s.createUsed(ctx, p)
	if s.pendingCreates != nil {
		s.pendingCreates.Add(1)
	}
	go func() {
		if s.pendingCreates != nil {
			defer s.pendingCreates.Done()
		}
		s.finishCreate(context.WithoutCancel(ctx), p)
	}()
	return p.creating, nil
}

// createUsed records what a create used: the snapshot it restored, whose
// lifetime restarts, and the product event.
func (s *Service) createUsed(ctx context.Context, p *pendingCreate) {
	s.snapshotUsed(ctx, p.restored)
	s.ObserveProductActivity(ctx, core.ProductActivity{WorkspaceID: p.ws, ResourceID: p.id, ResourceType: "sandbox", EventType: "created"})
}

// finishCreate runs a create that has answered, after its request, and
// settles it. It is measured here, so the create histogram keeps timing the
// pod's start (Metrics.observeCreate).
func (s *Service) finishCreate(ctx context.Context, p *pendingCreate) {
	ctx, cancel := context.WithTimeout(ctx, createLease)
	defer cancel()
	raw, err := s.startSandbox(ctx, p.ws, p.createSpec, nil)
	s.Metrics.observeCreate(err, s.Now().Sub(p.started))
	if err == nil {
		s.settleCreate(ctx, p.ws, p.key, raw, manualCause(ctx))
		return
	}
	// OpenSandbox may have made the sandbox all the same: a create the runtime
	// did not serve (IsTransientCreateFailure) can still come up.
	rows, listErr := s.Client.ListByMetadata(ctx, p.key, map[string]string{metadataPublicID: p.id})
	if listErr != nil {
		log.Printf("sandbox: create of %s failed (%v) and listing it failed (%v); the sweep settles it", p.id, err, listErr)
		return
	}
	for _, row := range rows {
		if row.Metadata[metadataPublicID] != p.id {
			continue
		}
		switch {
		case hasRun(row):
			s.settleCreate(ctx, p.ws, p.key, row, manualCause(ctx))
			return
		case mapOpenSandboxStatus(row.Status.State) == StatusCreating:
			log.Printf("sandbox: create of %s failed (%v) while OpenSandbox still starts it; the sweep settles it", p.id, err)
			return
		}
	}
	s.failCreate(ctx, p.ws, p.key, p.creating, err)
}

// hasRun reports whether raw is in a state only a sandbox that has run reaches,
// so that its create settles. A by-id read shows a sandbox running up to a
// second before its create is answered, and minutes before the sweep settles
// one no replica waits for, so it can be suspended by then: failing the create
// would delete it with its disk (w6/536).
func hasRun(raw osSandbox) bool {
	return store.SandboxHasRun(canonicalMeterPhase(raw.Status.State))
}

// settleCreate settles a create whose sandbox has run, once across replicas.
// When a terminate ended the sandbox during its create, or the sweep failed
// it, what the create made is removed instead.
func (s *Service) settleCreate(ctx context.Context, ws, key string, raw osSandbox, cause lifecycleCause) {
	id := canonicalID(raw)
	settled, err := s.Records.SettleSandboxCreate(ctx, ws, id)
	if err != nil {
		log.Printf("sandbox: settle the create of %s: %v; the sweep settles it", id, err)
		return
	}
	if settled {
		s.settleCreated(ctx, ws, raw, cause)
		return
	}
	r, err := s.Records.GetSandboxRecord(ctx, ws, id)
	if errors.Is(err, store.ErrNotFound) {
		// The record was cascaded away (workspace delete) or expired while the
		// create was in flight; remove whatever OpenSandbox created so it is
		// never stranded as an unbilled or orphaned pod (w33/m1059).
		s.endCreate(ctx, ws, key, s.sandboxView(raw))
		return
	}
	if err != nil {
		log.Printf("sandbox: read the record of %s after its create: %v", id, err)
		return
	}
	if r.TerminatedAt == nil {
		return // another replica's sweep settled it
	}
	box, err := s.recordView(r)
	if err != nil {
		log.Printf("sandbox: %v", err)
		return
	}
	s.endCreate(ctx, ws, key, box)
}

// settleCreated is what follows a create whose sandbox has run: its slot's
// lease shortens to the list's lag, it is metered from now, and it records
// ready.
//
// A terminate can end the sandbox as soon as the create has settled, so the
// running sample here can land after the terminate's own. A terminate records
// the end before it samples the meter: an end read after the running sample
// closes the meter again, and one recorded later is sampled later too.
func (s *Service) settleCreated(ctx context.Context, ws string, raw osSandbox, cause lifecycleCause) {
	id := canonicalID(raw)
	s.settleSlot(ctx, ws, id)
	s.Meter.Observe(ctx, raw)
	s.Meter.Label(ctx, raw)
	if s.Records != nil {
		if r, err := s.Records.GetSandboxRecord(ctx, ws, id); err == nil && r.TerminatedAt != nil {
			s.meterTerminated(ctx, raw)
			return
		}
	}
	s.recordLifecycleAt(ctx, ws, id, LifecycleReady, cause, s.readyAt(ctx, ws, raw))
}

// readyAt is when a sandbox whose create settles started, for its ready event:
// when OpenSandbox says it reached its state, or now when it does not say. A
// suspend can come first, up to a second before the create is answered and
// minutes before a sweep settles it, so the event is dated ahead of whatever
// was recorded since. After the suspend, it would hide the suspension's
// completion (settleLifecycle pairs the latest event).
func (s *Service) readyAt(ctx context.Context, ws string, raw osSandbox) time.Time {
	at := s.Now()
	if reached := raw.transitionAt(); reached != nil && reached.Before(at) && raw.Created != nil && reached.After(*raw.Created) {
		at = *reached
	}
	if s.Lifecycle == nil {
		return at
	}
	events, err := s.Lifecycle.SandboxLifecycleEvents(ctx, ws, canonicalID(raw))
	if err != nil {
		log.Printf("sandbox: read the events of %s before its ready event: %v", canonicalID(raw), err)
	}
	for _, e := range events {
		if e.LifecycleType != LifecycleCreated && !e.At.After(at) {
			at = e.At.Add(-time.Microsecond) // the store's resolution
		}
	}
	return at
}

// meterTerminated closes the meter of a sandbox that has ended, so it is
// charged for nothing after now.
func (s *Service) meterTerminated(ctx context.Context, raw osSandbox) {
	raw.Status.State = string(StatusTerminated)
	s.Meter.Observe(ctx, raw)
}

// failCreate ends a create that failed after its answer: whatever OpenSandbox
// made of it is terminated, its record reads errored, and its slot, name and
// policy are given back. Until what it made is gone the record stays creating,
// so the sweep tries again.
func (s *Service) failCreate(ctx context.Context, ws, key string, box Sandbox, cause error) {
	if err := s.terminateCreated(ctx, key, box.ID); err != nil {
		log.Printf("sandbox: create of %s failed (%v), and terminating what it made failed: %v", box.ID, cause, err)
		return
	}
	failed, err := s.Records.FailSandboxCreate(ctx, ws, box.ID, s.Now().UTC())
	if err != nil {
		log.Printf("sandbox: record the failed create of %s (%v): %v", box.ID, cause, err)
		return
	}
	s.dropHolds(ctx, ws, box)
	s.releaseSlot(ctx, ws, box.ID)
	if !failed {
		s.clearCreate(ctx, ws, box.ID) // a terminate ended it during its create
		return
	}
	log.Printf("sandbox: create of %s failed after its answer: %v", box.ID, cause)
	s.recordLifecycle(ctx, ws, box.ID, LifecycleErrored, systemCause)
}

// endCreate removes what the create of a sandbox a terminate ended during it
// made, and then forgets the create.
func (s *Service) endCreate(ctx context.Context, ws, key string, box Sandbox) {
	if err := s.terminateCreated(ctx, key, box.ID); err != nil {
		log.Printf("sandbox: terminate what the create of terminated %s made: %v", box.ID, err)
		return
	}
	s.dropHolds(ctx, ws, box)
	s.releaseSlot(ctx, ws, box.ID)
	s.clearCreate(ctx, ws, box.ID)
}

func (s *Service) clearCreate(ctx context.Context, ws, id string) {
	if err := s.Records.ClearSandboxCreate(ctx, ws, id); err != nil {
		log.Printf("sandbox: clear the create of %s: %v", id, err)
	}
}

// terminateCreated terminates every object OpenSandbox holds for the sandbox
// id, and closes its meter, which a poll or a read may have found it running
// on. A terminate that finds it gone succeeds.
func (s *Service) terminateCreated(ctx context.Context, key, id string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), egressCleanupTimeout)
	defer cancel()
	rows, err := s.Client.ListByMetadata(ctx, key, map[string]string{metadataPublicID: id})
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Metadata[metadataPublicID] != id {
			continue
		}
		if err := s.Client.Terminate(ctx, key, row.ID); err != nil {
			return err
		}
		s.meterTerminated(ctx, row)
	}
	return nil
}

// dropHolds removes a create's name, its exposed ports and an allow-list
// sandbox's own policy. Each is best effort: a name the create left is pruned
// with its sandbox, and ports or a policy that select nothing only take room.
func (s *Service) dropHolds(ctx context.Context, ws string, box Sandbox) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), egressCleanupTimeout)
	defer cancel()
	if box.Name != nil && s.Names != nil {
		if err := s.Names.DeleteSandboxName(cleanupCtx, ws, box.ID); err != nil {
			log.Printf("sandbox: remove name of failed create %s: %v", box.ID, err)
		}
	}
	if box.NetworkPolicy != nil && box.NetworkPolicy.Default == NetworkPolicyAllowList && s.SandboxEgress != nil {
		if err := s.SandboxEgress.Delete(cleanupCtx, store.SandboxNamespace(ws), box.ID); err != nil {
			log.Printf("sandbox: remove allow-list policy of failed create %s: %v", box.ID, err)
		}
	}
	s.dropExposedPorts(cleanupCtx, ws, box.ID)
}

// settleCreates settles the creates of one workspace no replica is waiting
// for any more, as a bex-api restart leaves them, from the sweep's complete
// list: a sandbox OpenSandbox lists running, or suspended since, is settled,
// and one that has not run by its record's deadline is failed. A sandbox a
// terminate ended during its create is terminated once OpenSandbox lists it.
func (s *Service) settleCreates(ctx context.Context, key store.SandboxTenantKey, rows []osSandbox) {
	if s.Records == nil {
		return
	}
	ws := key.WorkspaceID
	records, err := s.Records.CreatingSandboxes(ctx, ws)
	if err != nil {
		log.Printf("sandbox: list creates in flight workspace=%s: %v", ws, err)
		return
	}
	if len(records) == 0 {
		return
	}
	listed := make(map[string]osSandbox, len(rows))
	for _, raw := range rows {
		if validOwnedSandbox(raw, ws) {
			listed[canonicalID(raw)] = raw
		}
	}
	now := s.Now()
	for _, r := range records {
		box, err := s.recordView(r)
		if err != nil {
			log.Printf("sandbox: %v", err)
			continue
		}
		raw, ok := listed[r.SandboxID]
		due := r.CreatingUntil != nil && !now.Before(*r.CreatingUntil)
		switch {
		case r.TerminatedAt != nil:
			if ok || due {
				s.endCreate(ctx, ws, key.APIKey, box)
			}
		case ok && hasRun(raw):
			s.settleCreate(ctx, ws, key.APIKey, raw, systemCause)
		case due:
			s.failCreate(ctx, ws, key.APIKey, box, fmt.Errorf("not running at the create's deadline %s", r.CreatingUntil.UTC().Format(time.RFC3339)))
		}
	}
}

// liveOrRecorded resolves a sandbox by id for a by-id verb: the live one,
// or, when OpenSandbox does not list it or lists only what the create of an
// ended one still makes (ownedSandbox), a nil live sandbox and its record's
// view, whose status says whether it is creating or ended. A create can settle
// between the live lookup and the record read, which leaves a record that is
// neither: the live lookup then runs once more. A sandbox the caller may not
// see, live or recorded, is the not-found of one that exists nowhere.
func (s *Service) liveOrRecorded(ctx context.Context, key, ws, id string) (*osSandbox, Sandbox, error) {
	raw, err := s.ownedSandbox(ctx, key, ws, id)
	if err != nil {
		record, readErr := s.recordAfterMiss(ctx, ws, id, err)
		if readErr != nil {
			return nil, Sandbox{}, readErr
		}
		if box, creating, cerr := s.creatingView(ctx, ws, record); cerr != nil || creating {
			return nil, box, cerr
		}
		if record != nil && record.CreatingUntil == nil && record.TerminatedAt == nil {
			raw, err = s.ownedSandbox(ctx, key, ws, id)
		}
	}
	if err != nil {
		box, err := s.orEnded(ctx, ws, id, err)
		return nil, box, err
	}
	return &raw, Sandbox{}, nil
}

// recordAfterMiss checks the durable state only when the live lookup missed.
func (s *Service) recordAfterMiss(ctx context.Context, ws, id string, err error) (*store.SandboxRecord, error) {
	if !validOpenSandboxID(id) || s.Records == nil || !errors.Is(err, core.ErrNotFound) {
		return nil, nil
	}
	r, err := s.Records.GetSandboxRecord(ctx, ws, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// creatingView is the view of a record whose create answered and that
// OpenSandbox does not list yet, creating. ok is false for any other record,
// and for one the caller may not see, by endedSandbox's boundary.
func (s *Service) creatingView(ctx context.Context, ws string, r *store.SandboxRecord) (Sandbox, bool, error) {
	if r == nil || r.CreatingUntil == nil || r.TerminatedAt != nil {
		return Sandbox{}, false, nil
	}
	if allowed, err := s.ownerCheck(ctx, ws)(r.Owner); err != nil || !allowed {
		return Sandbox{}, false, err
	}
	if sees, err := s.agentSessionGate(ctx).sees(r.AgentSessionID); err != nil || !sees {
		return Sandbox{}, false, err
	}
	box, err := s.recordView(*r)
	if err != nil {
		return Sandbox{}, false, err
	}
	box.Status = StatusCreating
	return box, true, nil
}

// createsInFlight are ws's records whose create is in flight, those a terminate
// ended during it included; none without a record store. A caller that also
// lists OpenSandbox reads them first: a create that settles between the two is
// then in the list, and an ended one's record keeps creating_until until
// OpenSandbox no longer holds what it made (endCreate).
func (s *Service) createsInFlight(ctx context.Context, ws string) ([]store.SandboxRecord, error) {
	if s.Records == nil {
		return nil, nil
	}
	return s.Records.CreatingSandboxes(ctx, ws)
}

// endedCreates are the ids, among creates in flight, that a terminate ended.
// OpenSandbox goes on with such a create, and what it lists of it, in whatever
// state, only waits to be removed (endCreate): the sandbox has ended, and its
// record answers for it (w6/485).
func endedCreates(creating []store.SandboxRecord) map[string]bool {
	ended := map[string]bool{}
	for _, r := range creating {
		if r.TerminatedAt != nil {
			ended[r.SandboxID] = true
		}
	}
	return ended
}

// withCreating adds to a list the sandboxes of creating the caller may see that
// OpenSandbox does not list yet, less any agent session's that gate hides, as
// creatingView does for one.
func (s *Service) withCreating(ctx context.Context, ws string, live []Sandbox, creating []store.SandboxRecord, gate agentSessionGate) ([]Sandbox, error) {
	if len(creating) == 0 {
		return live, nil
	}
	listed := make(map[string]bool, len(live))
	for _, box := range live {
		listed[box.ID] = true
	}
	visible := s.ownerCheck(ctx, ws)
	for _, r := range creating {
		if r.TerminatedAt != nil || listed[r.SandboxID] {
			continue
		}
		if ok, err := visible(r.Owner); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		if ok, err := gate.sees(r.AgentSessionID); err != nil {
			return nil, err
		} else if !ok {
			continue
		}
		box, err := s.recordView(r)
		if err != nil {
			return nil, err
		}
		box.Status = StatusCreating
		live = append(live, box)
	}
	return live, nil
}

// endCreating ends a sandbox whose create is in flight: its record reads
// terminated, its slot and its holds are given back, and finishCreate or
// settleCreates removes whatever OpenSandbox still makes (endCreate). It
// reports whether it did. When the create settled, failed or was ended since
// the caller read the record, on any replica, nothing changes, and the caller
// must look at the sandbox again: it may run now (w6/484).
func (s *Service) endCreating(ctx context.Context, ws string, box Sandbox, cause lifecycleCause) (bool, error) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordWriteTimeout)
	defer cancel()
	ended, err := s.Records.EndSandboxCreate(writeCtx, ws, box.ID, s.Now().UTC())
	if err != nil || !ended {
		return false, err
	}
	s.releaseSlot(ctx, ws, box.ID)
	s.dropHolds(ctx, ws, box)
	s.recordLifecycle(ctx, ws, box.ID, LifecycleTerminated, cause)
	return true, nil
}

// creatingLifecycle is a lifecycle verb on a sandbox whose create answered and
// that OpenSandbox does not list yet, as on one it lists creating: a
// terminate ends it, and a suspend or a resume is refused. It reports false
// when a terminate found the create no longer in flight (endCreating).
func (s *Service) creatingLifecycle(ctx context.Context, ws string, box Sandbox, phase Status) (bool, error) {
	switch phase {
	case StatusTerminated:
		ended, err := s.endCreating(ctx, ws, box, manualCause(ctx))
		return ended, store.MapError(err)
	case StatusSuspended:
		return true, core.NewConflictError(CodeSandboxNotRunning,
			fmt.Sprintf("sandbox %s is %s, not running", box.ID, StatusCreating),
			map[string]any{"id": box.ID, "status": string(StatusCreating)})
	default:
		return true, core.NewConflictError("SANDBOX_LIFECYCLE_CONFLICT",
			fmt.Sprintf("sandbox %s is %s; wait for it to settle and retry", box.ID, StatusCreating),
			map[string]any{"id": box.ID, "status": string(StatusCreating)})
	}
}

// terminateErrored ends an errored sandbox, one whose create failed after its
// answer, as terminated: Render's terminate answers 204 from any status.
func (s *Service) terminateErrored(ctx context.Context, ws string, box Sandbox) {
	ended, err := s.Records.EndErroredSandbox(ctx, ws, box.ID, s.Now().UTC())
	if err != nil {
		log.Printf("sandbox: end errored %s: %v", box.ID, err)
		return
	}
	if ended {
		s.recordLifecycle(ctx, ws, box.ID, LifecycleTerminated, manualCause(ctx))
	}
}

// CodeSandboxCreating answers an exec, a file transfer or a connect-token mint
// whose sandbox is still being created at the end of the request's wait. The
// create goes on; a retry finds it running.
const CodeSandboxCreating = "SANDBOX_CREATING"

func sandboxCreatingError(id string, waited time.Duration) error {
	return core.NewUnavailableError(CodeSandboxCreating,
		fmt.Sprintf("sandbox %s is still being created after %ds; retry the command in a few seconds", id, int(waited.Seconds())),
		map[string]any{"id": id, "status": string(StatusCreating)})
}

// awaitListed is the live sandbox for a verb that uses it (an exec, a file
// transfer, a connect-token mint): one whose create answered and that
// OpenSandbox does not list yet is waited for, within the request's resume
// wait. An ended one, or one whose create fails meanwhile, is Render's 409.
func (s *Service) awaitListed(ctx context.Context, key, ws, id string) (osSandbox, error) {
	budget := resumeWait(ctx)
	poll := s.resumePoll()
	for waited := time.Duration(0); ; waited += poll {
		raw, recorded, err := s.liveOrRecorded(ctx, key, ws, id)
		switch {
		case err != nil:
			return osSandbox{}, err
		case raw != nil:
			return *raw, nil
		case recorded.Status != StatusCreating:
			return osSandbox{}, sandboxEndedError(recorded)
		case waited >= budget:
			return osSandbox{}, sandboxCreatingError(id, budget)
		}
		if err := sleepCtx(ctx, poll); err != nil {
			return osSandbox{}, err
		}
	}
}
