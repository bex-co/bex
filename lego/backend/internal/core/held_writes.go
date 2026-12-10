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

package core

import (
	"context"
	"sync"
)

// HeldWrites holds the allowed-write rows a call's authorizations record until
// the call knows whether its write landed (w37/m947). Render's audit-log status
// "indicates whether the event's associated action succeeded", so a write
// refused after it was authorized (a not-found, a failed validation, a
// protected environment, a conflict) must not leave a `success` row.
//
// Every adapter that runs verbs for a caller opens one per call: REST per
// request, GraphQL per root field, MCP per tools/call, the S3 gateway per
// request. The adapter settles it once the call answered: Commit writes the
// held rows, Drop discards them. A denial is never held (it is written at
// once, as before), and neither is a row a verb records itself once its write
// landed (RecordAllowedWrite and the typed recorders). A call with no buffer
// (an operator command, a background sweep, the reconciler) keeps writing its
// allowed rows at authorization.
//
// Once settled, a buffer holds nothing more: a row authorized after the
// answer (a goroutine the call started) is written at once.
type HeldWrites struct {
	mu      sync.Mutex
	rows    []heldRow
	settled bool
}

// heldRow is one allowed row and what writing it needs: the Base whose sink
// it goes to and the authorizing call's context (identity, request origin).
type heldRow struct {
	base *Base
	ctx  context.Context
	ev   AuditEvent
}

type heldWritesKey struct{}

// WithHeldWrites returns ctx carrying a new buffer, and the buffer. A buffer
// opened inside another one is independent of it: settling the inner one
// writes or drops its own rows whatever later happens to the outer one, so a
// verb that runs another verb in-process (a project delete deleting its
// services) keeps the row of an inner verb that succeeded when it then fails
// itself (RunHeld).
func WithHeldWrites(ctx context.Context) (context.Context, *HeldWrites) {
	h := &HeldWrites{}
	return context.WithValue(ctx, heldWritesKey{}, h), h
}

// RunHeld runs fn, an in-process call of another verb (a project delete
// deleting one of its services), so that the inner verb's rows stand or fall
// with its own result, not with its caller's: under a call's buffer, fn gets a
// buffer of its own, settled on fn's error. A call with no buffer runs fn as
// it is, writing at authorization as before.
func RunHeld(ctx context.Context, fn func(context.Context) error) error {
	if _, held := ctx.Value(heldWritesKey{}).(*HeldWrites); !held {
		return fn(ctx)
	}
	ctx, held := WithHeldWrites(ctx)
	err := fn(ctx)
	held.Settle(err == nil)
	return err
}

// HeldVerb is verb, a write verb another verb runs in-process on one resource
// (DeletePostgres for a project delete), run through RunHeld.
func HeldVerb(verb func(context.Context, string) error) func(context.Context, string) error {
	return func(ctx context.Context, id string) error {
		return RunHeld(ctx, func(ctx context.Context) error { return verb(ctx, id) })
	}
}

// hold queues ev when ctx carries an unsettled buffer and reports whether it did.
func (b *Base) hold(ctx context.Context, ev AuditEvent) bool {
	h, _ := ctx.Value(heldWritesKey{}).(*HeldWrites)
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.settled {
		return false
	}
	h.rows = append(h.rows, heldRow{base: b, ctx: ctx, ev: ev})
	return true
}

// Commit writes the held rows, in the order they were authorized, and settles
// the buffer. The write outlives the call's own context: a client that hung up
// after its write landed still leaves the row. Safe on a nil buffer.
func (h *HeldWrites) Commit() {
	for _, row := range h.settle() {
		row.base.recordAudit(context.WithoutCancel(row.ctx), row.ev)
	}
}

// Drop discards the held rows and settles the buffer. Safe on a nil buffer.
func (h *HeldWrites) Drop() { h.settle() }

// Settle commits when the call succeeded and drops otherwise.
func (h *HeldWrites) Settle(succeeded bool) {
	if succeeded {
		h.Commit()
		return
	}
	h.Drop()
}

// settle marks the buffer settled and returns what it held. A second settle
// returns nothing, so an adapter may settle early (on the response status) and
// again on its way out.
func (h *HeldWrites) settle() []heldRow {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rows := h.rows
	h.rows, h.settled = nil, true
	return rows
}
