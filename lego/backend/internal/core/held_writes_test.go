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
	"errors"
	"testing"
)

// heldCaller is a signed-in caller of the held-rows tests.
func heldCaller() context.Context {
	return WithIdentity(context.Background(), Identity{Subject: "user-1", Method: "session"})
}

// rows returns the outcome and verb of every row the sink received, in order.
func (f *fakeAuditSink) rows() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.events))
	for _, ev := range f.events {
		out = append(out, string(ev.Outcome)+" "+ev.Verb)
	}
	return out
}

// w37/m947: under a buffer, an allowed write's row waits for its call's
// answer; Commit writes it once, Drop never does.
func TestHeldWritesWriteOnCommitAndNeverOnDrop(t *testing.T) {
	for _, tc := range []struct {
		name      string
		succeeded bool
		want      int
	}{{"commit", true, 1}, {"drop", false, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			sink := &fakeAuditSink{}
			b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
			ctx, held := WithHeldWrites(heldCaller())
			if err := suspendLikeVerb(ctx, b); err != nil {
				t.Fatal(err)
			}
			if sink.len() != 0 {
				t.Fatalf("the allowed row was written at authorization: %v", sink.rows())
			}
			held.Settle(tc.succeeded)
			held.Settle(true) // a second settle writes nothing more
			if sink.len() != tc.want {
				t.Fatalf("after %s: rows %v, want %d", tc.name, sink.rows(), tc.want)
			}
			if tc.want == 1 && sink.events[0].Verb != "core.suspendLikeVerb" {
				t.Errorf("committed row's verb = %q, want the authorizing verb's", sink.events[0].Verb)
			}
		})
	}
}

// A denial is the record of a refusal and is written at once, buffer or not,
// whatever the call's answer.
func TestHeldWritesNeverHoldADenial(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeDenyChecker{}, Audit: sink}
	ctx, held := WithHeldWrites(heldCaller())
	if err := suspendLikeVerb(ctx, b); !errors.Is(err, ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if got := sink.rows(); len(got) != 1 || got[0] != "denied core.suspendLikeVerb" {
		t.Fatalf("rows at authorization = %v, want the one denial", got)
	}
	held.Drop()
	if sink.len() != 1 {
		t.Fatalf("drop removed or added rows: %v", sink.rows())
	}
}

// A call with no buffer (an operator command, a background sweep) writes at
// authorization, as it always did; so does a call whose buffer has settled (a
// goroutine still running after its request answered).
func TestWithoutAnOpenBufferRowsAreWrittenAtAuthorization(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	if err := suspendLikeVerb(heldCaller(), b); err != nil {
		t.Fatal(err)
	}
	if sink.len() != 1 {
		t.Fatalf("no buffer: rows %v, want one written at authorization", sink.rows())
	}
	ctx, held := WithHeldWrites(heldCaller())
	held.Drop()
	if err := suspendLikeVerb(ctx, b); err != nil {
		t.Fatal(err)
	}
	if sink.len() != 2 {
		t.Fatalf("settled buffer: rows %v, want the second written at authorization", sink.rows())
	}
}

// A verb run in-process by another (a project delete deleting a service) keeps
// its row when it succeeded and its caller then failed, and loses it when it
// was refused itself.
func TestRunHeldKeepsAnInnerVerbsRowWhenItsCallerFails(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx, outer := WithHeldWrites(heldCaller())
	if err := deleteWorkspaceLikeVerb(ctx, b, WorkspaceObject(DefaultTenant)); err != nil {
		t.Fatal(err)
	}
	if err := RunHeld(ctx, func(ctx context.Context) error { return suspendLikeVerb(ctx, b) }); err != nil {
		t.Fatal(err)
	}
	refused := errors.New("refused after authorization")
	if err := RunHeld(ctx, func(ctx context.Context) error {
		_ = suspendLikeVerb(ctx, b)
		return refused
	}); !errors.Is(err, refused) {
		t.Fatalf("RunHeld returned %v, want fn's error", err)
	}
	if got := sink.rows(); len(got) != 1 || got[0] != "allowed core.suspendLikeVerb" {
		t.Fatalf("before the outer call answered: rows %v, want only the inner verb that succeeded", got)
	}
	outer.Drop()
	if got := sink.rows(); len(got) != 1 {
		t.Fatalf("the outer drop touched the inner row: %v", got)
	}
}

// With no buffer, RunHeld adds none: the inner verb writes at authorization.
func TestRunHeldWithoutABufferWritesAtAuthorization(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	_ = RunHeld(heldCaller(), func(ctx context.Context) error {
		_ = suspendLikeVerb(ctx, b)
		if sink.len() != 1 {
			t.Fatalf("inside RunHeld with no buffer: rows %v, want one at authorization", sink.rows())
		}
		return errors.New("refused")
	})
	if sink.len() != 1 {
		t.Fatalf("rows %v, want the one written at authorization kept", sink.rows())
	}
}

// A deferred verb still writes nothing at authorization, and its own row,
// written once its write landed, is not held: it already knows it happened.
func TestHeldWritesLeaveDeferredVerbsAsTheyAre(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: sink}
	ctx, held := WithHeldWrites(heldCaller())
	if err := suspendLikeVerb(WithDeferredAllowedWriteAudit(ctx), b); err != nil {
		t.Fatal(err)
	}
	b.RecordAllowedWrite(ctx, "core.suspendLikeVerb", RelCanOperate, DefaultTenant, "", "")
	if got := sink.rows(); len(got) != 1 {
		t.Fatalf("rows %v, want only RecordAllowedWrite's, at once", got)
	}
	held.Drop()
	if sink.len() != 1 {
		t.Fatalf("drop removed a recorded row: %v", sink.rows())
	}
}

// The committed row outlives its request's context: a client that hung up
// after its write landed still leaves the row.
func TestHeldWritesCommitAfterTheCallsContextEnded(t *testing.T) {
	sink := &fakeAuditSink{}
	b := &Base{Authz: &fakeAllowChecker{}, Audit: canceledContextSink{sink}}
	ctx, cancel := context.WithCancel(heldCaller())
	ctx, held := WithHeldWrites(ctx)
	if err := suspendLikeVerb(ctx, b); err != nil {
		t.Fatal(err)
	}
	cancel()
	held.Commit()
	if sink.len() != 1 {
		t.Fatalf("rows %v, want the row written despite the ended context", sink.rows())
	}
}

// canceledContextSink refuses a write whose context has ended, as a database
// sink does.
type canceledContextSink struct{ *fakeAuditSink }

func (s canceledContextSink) Record(ctx context.Context, ev AuditEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.fakeAuditSink.Record(ctx, ev)
}
