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

package envgroups

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type pausedGroupKV struct {
	*fakeStore
	armed   atomic.Bool
	verb    string
	suffix  string
	entered chan struct{}
	resume  chan struct{}
}

func (f *pausedGroupKV) pause(verb, path string) {
	if verb == f.verb && strings.HasSuffix(path, f.suffix) && f.armed.CompareAndSwap(true, false) {
		close(f.entered)
		<-f.resume
	}
}

func (f *pausedGroupKV) Get(ctx context.Context, path string) (map[string]string, error) {
	values, err := f.fakeStore.Get(ctx, path)
	f.pause("Get", path)
	return values, err
}

func (f *pausedGroupKV) Put(ctx context.Context, path string, values map[string]string) error {
	err := f.fakeStore.Put(ctx, path, values)
	f.pause("Put", path)
	return err
}

func TestTwoReplicasCannotRecoverOverEachOthersContentEffects(t *testing.T) {
	for _, paused := range []string{"recovery", "original writer past its lease"} {
		runBubble(t, paused, func(t *testing.T) {
			ctx := testCtx()
			kv := &pausedGroupKV{fakeStore: newFakeStore(), entered: make(chan struct{}), resume: make(chan struct{})}
			writer := newService(kv)
			g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
				Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			independent, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "independent"})
			if err != nil {
				t.Fatal(err)
			}
			replica := newService(kv)
			replica.Client = writer.Client
			replica.Base.Clock = func() time.Time { return writer.nowTime().Add(time.Hour) }
			if paused == "recovery" {
				strand(t, writer, g.ID, opKindPatch, opPhaseEnvWritten, map[string]string{"TOKEN": "before"}, map[string]string{"TOKEN": "half"})
				if err := writer.writeSlot(ctx, g.OwnerID, g.ID, envSlot, map[string]string{"TOKEN": "half"}); err != nil {
					t.Fatal(err)
				}
				writer.Base.Clock = func() time.Time { return time.Unix(1_000_000, 0).UTC().Add(time.Hour) }
				kv.verb, kv.suffix = "Get", "/old-env"
			} else {
				kv.verb, kv.suffix = "Put", "/env"
			}
			stale, _ := writer.readGroup(ctx, g.ID)
			kv.armed.Store(true)
			first := make(chan error, 1)
			go func() {
				if paused == "recovery" {
					_, err := writer.GetEnvGroupVar(ctx, g.ID, "TOKEN")
					first <- err
				} else {
					_, err := writer.SetEnvGroupVar(ctx, g.ID, "TOKEN", "writer")
					first <- err
				}
			}()
			<-kv.entered
			// Both paths would observe an expired operation, but its original live
			// instance still owns the side-effect lock. They wait for it, and are
			// refused before KV or projection changes when it is not let go.
			if _, err := replica.GetEnvGroupVar(ctx, g.ID, "TOKEN"); !sameRefusal(err, groupBeingChanged()) {
				close(kv.resume)
				<-first
				t.Fatalf("second replica's reveal = %v, want %v", err, groupBeingChanged())
			}
			if err := replica.DeleteEnvGroup(ctx, g.ID); !sameRefusal(err, groupWritesInProgress()) {
				close(kv.resume)
				<-first
				t.Fatalf("delete during content effects = %v, want %v", err, groupWritesInProgress())
			}
			if _, err := replica.SetEnvGroupVar(ctx, independent.ID, "OTHER", "independent"); err != nil {
				close(kv.resume)
				<-first
				t.Fatalf("another group was serialized behind this one: %v", err)
			}
			close(kv.resume)
			if err := <-first; err != nil {
				t.Fatalf("original instance = %v", err)
			}
			if _, err := replica.SetEnvGroupVar(ctx, g.ID, "TOKEN", "newest"); err != nil {
				t.Fatal(err)
			}
			// A recoverer that read its row before either owner finished must
			// re-read after taking the lock; its old snapshot cannot restore maps.
			if err := writer.withGroupContent(ctx, stale.ID, nil, func(context.Context, store.EnvGroup) error { return nil }); err != nil {
				t.Fatal(err)
			}
			value, err := replica.GetEnvGroupVar(ctx, g.ID, "TOKEN")
			if err != nil || value.Value != "newest" || string(secret(t, writer.Client, envSecretName(g.ID)).Data["TOKEN"]) != "newest" {
				t.Fatalf("late recovery replaced the newest source/projection: %+v, %v", value, err)
			}
		})
	}
}

// runBubble is t.Run in a synctest bubble, where the wait for a lock that is
// never let go takes no real time.
func runBubble(t *testing.T, name string, f func(*testing.T)) {
	t.Run(name, func(t *testing.T) { synctest.Test(t, f) })
}

// sameRefusal reports whether err is the conflict want, word for word and with
// no code.
func sameRefusal(err, want error) bool {
	var coded *core.CodedError
	return errors.Is(err, core.ErrConflict) && !errors.As(err, &coded) && err.Error() == want.Error()
}

func assertRefusal(t *testing.T, err, want error) {
	t.Helper()
	if !sameRefusal(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func assertCodedError(t *testing.T, err error, wantCode string) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != wantCode {
		t.Fatalf("err = %v, want coded %s", err, wantCode)
	}
}

func TestWriterAndDeleteAreRefusedWhileASharedReadKeepsTheLock(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := testCtx()
		kv := &pausedGroupKV{
			fakeStore: newFakeStore(),
			verb:      "Get",
			suffix:    "/env",
			entered:   make(chan struct{}),
			resume:    make(chan struct{}),
		}
		reader := newService(kv, sampleApp("web"))
		g, err := reader.CreateEnvGroup(ctx, CreateEnvGroupRequest{
			Name:        "shared",
			EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
			SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "before-pem"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		replica := newService(kv.fakeStore)
		replica.Client = reader.Client

		kv.armed.Store(true)
		readDone := make(chan error, 1)
		go func() {
			v, err := reader.GetEnvGroupVar(ctx, g.ID, "TOKEN")
			if err == nil && v.Value != "before" {
				err = errors.New("unexpected value " + v.Value)
			}
			readDone <- err
		}()
		<-kv.entered
		resume := sync.OnceFunc(func() { close(kv.resume) })
		defer resume()

		// All 6 exclusive paths are refused when the shared read keeps the lock.
		_, err = replica.SetEnvGroupVar(ctx, g.ID, "TOKEN", "race")
		assertRefusal(t, err, groupWritesInProgress())

		_, err = replica.PatchEnvironment(ctx, g.ID, EnvironmentPatch{
			ExpectedRevision: &g.Revision,
			SaveMode:         SaveModeOnly,
			EnvVars:          []EnvVarPatch{{Key: "TOKEN", Value: "race"}},
		})
		assertRefusal(t, err, groupWritesInProgress())

		_, err = replica.SetEnvGroupVars(ctx, g.ID, []EnvVarView{{Key: "TOKEN", Value: "race", ValueSet: true}})
		assertRefusal(t, err, groupWritesInProgress())

		_, err = replica.ApplyEnvGroup(ctx, "shared", map[string]string{"TOKEN": "race"}, nil, nil)
		assertRefusal(t, err, groupWritesInProgress())

		_, err = replica.CloneEnvGroup(ctx, g.ID, CloneEnvGroupRequest{Name: "cloned", OwnerID: g.OwnerID})
		assertRefusal(t, err, groupWritesInProgress())

		err = replica.DeleteEnvGroup(ctx, g.ID)
		assertRefusal(t, err, groupWritesInProgress())

		// Meanwhile another shared reader succeeds concurrently.
		if f, err := replica.GetEnvGroupFile(ctx, g.ID, "cert.pem"); err != nil || f.Content != "before-pem" {
			t.Fatalf("concurrent file read during shared var read = %+v, %v", f, err)
		}

		resume()
		if err := <-readDone; err != nil {
			t.Fatalf("paused shared read = %v", err)
		}
		if v, err := replica.GetEnvGroupVar(ctx, g.ID, "TOKEN"); err != nil || v.Value != "before" {
			t.Fatalf("TOKEN after blocked writers = %+v, %v", v, err)
		}
	})
}

func TestReaderAndLinkerAreRefusedWhileAWriteKeepsTheLockWithZeroOpenBaoCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := testCtx()
		kv := &pausedGroupKV{
			fakeStore: newFakeStore(),
			verb:      "Put",
			suffix:    "/env",
			entered:   make(chan struct{}),
			resume:    make(chan struct{}),
		}
		writer := newService(kv, sampleApp("web"))
		g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
			Name:        "shared",
			EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
			SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "before-pem"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		obsKV := &observedGroupKV{fakeStore: kv.fakeStore}
		replica := newService(obsKV)
		replica.Client = writer.Client

		kv.armed.Store(true)
		writeDone := make(chan error, 1)
		go func() {
			_, err := writer.SetEnvGroupVar(ctx, g.ID, "TOKEN", "after")
			writeDone <- err
		}()
		<-kv.entered
		resume := sync.OnceFunc(func() { close(kv.resume) })
		defer resume()

		obsKV.calls = nil
		_, err = replica.GetEnvGroupVar(ctx, g.ID, "TOKEN")
		assertRefusal(t, err, groupBeingChanged())

		_, err = replica.GetEnvGroupFile(ctx, g.ID, "cert.pem")
		assertRefusal(t, err, groupBeingChanged())

		_, err = replica.LinkService(ctx, g.ID, "web", "")
		assertRefusal(t, err, groupWritesInProgress())

		err = replica.WithInitialEnvGroups(ctx, []string{"shared"}, sampleApp("new-app"), func() error {
			t.Fatal("initial link reached App create during active write")
			return nil
		}, nil)
		assertRefusal(t, err, groupWritesInProgress())

		_, err = GroupWritesOwed(replica)(ctx, "shared", map[string]string{"TOKEN": "before"}, nil)
		assertRefusal(t, err, groupBeingChanged())

		rec := serveRESTContext(ctx, replica, http.MethodGet, "/v1/env-groups/"+g.ID, "")
		if rec.Code != http.StatusConflict {
			t.Fatalf("GET during active write = %d: %s, want 409", rec.Code, rec.Body.String())
		}
		var errBody struct{ Code, Message string }
		if err := json.Unmarshal(rec.Body.Bytes(), &errBody); err != nil || errBody.Code != "" || errBody.Message != groupBeingChanged().Error() {
			t.Fatalf("GET during active write body = %s, want %q and no code", rec.Body.String(), groupBeingChanged())
		}

		if len(obsKV.calls) != 0 {
			t.Fatalf("blocked readers/linkers touched OpenBao during active write: %v", obsKV.calls)
		}

		resume()
		if err := <-writeDone; err != nil {
			t.Fatalf("active write = %v", err)
		}
	})
}

type lockOrderSpy struct {
	GroupStore
	sharedDepth    atomic.Int32
	sharedCalls    atomic.Int32
	exclusiveCalls atomic.Int32
	nestedUpgrade  atomic.Bool
}

func (s *lockOrderSpy) WithEnvGroupContentReadLock(ctx context.Context, id string, fn func(context.Context) error) error {
	s.sharedCalls.Add(1)
	s.sharedDepth.Add(1)
	defer s.sharedDepth.Add(-1)
	return s.GroupStore.WithEnvGroupContentReadLock(ctx, id, fn)
}

func (s *lockOrderSpy) WithEnvGroupContentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	s.exclusiveCalls.Add(1)
	if s.sharedDepth.Load() > 0 {
		s.nestedUpgrade.Store(true)
	}
	return s.GroupStore.WithEnvGroupContentLock(ctx, id, fn)
}

func TestWithGroupContentReadFastFailsWithoutUpgradingAndFallsBackSafely(t *testing.T) {
	t.Run("active lease busy fast-fails without upgrading or touching OpenBao", func(t *testing.T) {
		ctx := testCtx()
		obs := &observedGroupKV{fakeStore: newFakeStore()}
		svc := newService(obs, sampleApp("web"))
		g, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
			Name:    "shared",
			EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		row, _ := svc.fakeGroups().Row(g.ID)
		row.Content.State = store.EnvGroupBusy
		row.Content.Op = &store.EnvGroupOp{
			ID: "ego-live", Kind: opKindPatch, Phase: opPhaseEnvWritten,
			LeaseUntil: svc.nowTime().Add(time.Hour), EnvChanged: true,
		}
		svc.fakeGroups().Set(row)
		spy := &lockOrderSpy{GroupStore: svc.Groups}
		svc.Groups = spy
		obs.calls = nil

		_, err = svc.GetEnvGroupVar(ctx, g.ID, "TOKEN")
		assertRefusal(t, err, groupBeingChanged())
		_, err = svc.LinkService(ctx, g.ID, "web", "")
		assertRefusal(t, err, groupWritesInProgress())
		if len(obs.calls) != 0 {
			t.Fatalf("active lease touched OpenBao: %v", obs.calls)
		}
		if spy.exclusiveCalls.Load() != 0 {
			t.Fatalf("active lease upgraded to exclusive lock %d times, want 0", spy.exclusiveCalls.Load())
		}
		if spy.sharedCalls.Load() != 2 {
			t.Fatalf("shared calls = %d, want 2", spy.sharedCalls.Load())
		}
	})

	t.Run("non-idle row with nil Op fast-fails without upgrading or touching OpenBao", func(t *testing.T) {
		for _, state := range []string{store.EnvGroupRepairRequired, store.EnvGroupBusy} {
			t.Run(state, func(t *testing.T) {
				ctx := testCtx()
				obs := &observedGroupKV{fakeStore: newFakeStore()}
				svc := newService(obs, sampleApp("web"))
				g, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
					Name:    "shared",
					EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
				})
				if err != nil {
					t.Fatal(err)
				}
				row, _ := svc.fakeGroups().Row(g.ID)
				row.Content.State = state
				row.Content.Op = nil
				svc.fakeGroups().Set(row)
				spy := &lockOrderSpy{GroupStore: svc.Groups}
				svc.Groups = spy
				obs.calls = nil

				_, err = svc.GetEnvGroupVar(ctx, g.ID, "TOKEN")
				assertCodedError(t, err, "ENV_GROUP_RESTORATION_FAILED")
				_, err = svc.LinkService(ctx, g.ID, "web", "")
				assertCodedError(t, err, "ENV_GROUP_RESTORATION_FAILED")
				if len(obs.calls) != 0 {
					t.Fatalf("nil-Op non-idle row touched OpenBao: %v", obs.calls)
				}
				if spy.exclusiveCalls.Load() != 0 {
					t.Fatalf("nil-Op non-idle row upgraded to exclusive lock %d times, want 0", spy.exclusiveCalls.Load())
				}
			})
		}
	})

	t.Run("expired busy row releases shared lock before exclusive recovery", func(t *testing.T) {
		for _, caller := range []string{"reader", "linker"} {
			t.Run(caller, func(t *testing.T) {
				ctx := testCtx()
				kv := newFakeStore()
				writer := newService(kv, sampleApp("web"))
				g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
					Name:    "shared",
					EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
				})
				if err != nil {
					t.Fatal(err)
				}
				opID := strand(t, writer, g.ID, opKindPatch, opPhaseFilesWritten,
					map[string]string{"TOKEN": "before"}, map[string]string{"TOKEN": "after"})
				svc := newService(kv)
				svc.Client = writer.Client
				svc.Base.Clock = func() time.Time { return writer.nowTime().Add(time.Hour) }
				spy := &lockOrderSpy{GroupStore: svc.Groups}
				svc.Groups = spy

				if caller == "reader" {
					v, err := svc.GetEnvGroupVar(ctx, g.ID, "TOKEN")
					if err != nil || v.Value != "after" {
						t.Fatalf("reader recovery = %+v, %v; want after", v, err)
					}
				} else {
					if _, err := svc.LinkService(ctx, g.ID, "web", ""); err != nil {
						t.Fatalf("linker recovery = %v", err)
					}
				}
				if spy.nestedUpgrade.Load() {
					t.Fatal("withGroupContentRead attempted exclusive lock while still holding shared lock")
				}
				if spy.sharedCalls.Load() != 1 || spy.exclusiveCalls.Load() != 1 {
					t.Fatalf("lock calls = shared:%d exclusive:%d, want 1/1", spy.sharedCalls.Load(), spy.exclusiveCalls.Load())
				}
				row, _ := writer.fakeGroups().Row(g.ID)
				if row.Content.State != store.EnvGroupIdle || row.Content.Op != nil || row.Content.Generation != 2 {
					t.Fatalf("recovered row = %+v, want idle gen 2 with Op cleared", row.Content)
				}
				if n := opMapsLeft(writer, g.OwnerID, g.ID, opID); n != 0 {
					t.Fatalf("%d op maps survived recovery", n)
				}
			})
		}
	})

	t.Run("repair_required with Op releases shared lock before exclusive recovery", func(t *testing.T) {
		ctx := testCtx()
		kv := newFakeStore()
		writer := newService(kv)
		g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
			Name:    "shared",
			EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		opID := strand(t, writer, g.ID, opKindPatch, opPhaseEnvWritten,
			map[string]string{"TOKEN": "before"}, map[string]string{"TOKEN": "half"})
		if err := writer.writeSlot(ctx, g.OwnerID, g.ID, envSlot, map[string]string{"TOKEN": "half"}); err != nil {
			t.Fatal(err)
		}
		row, _ := writer.fakeGroups().Row(g.ID)
		row.Content.State = store.EnvGroupRepairRequired
		writer.fakeGroups().Set(row)

		svc := newService(kv)
		svc.Client = writer.Client
		spy := &lockOrderSpy{GroupStore: svc.Groups}
		svc.Groups = spy

		v, err := svc.GetEnvGroupVar(ctx, g.ID, "TOKEN")
		if err != nil || v.Value != "before" {
			t.Fatalf("repair_required reader recovery = %+v, %v; want restored before", v, err)
		}
		if spy.nestedUpgrade.Load() {
			t.Fatal("withGroupContentRead attempted exclusive lock while still holding shared lock")
		}
		if spy.sharedCalls.Load() != 1 || spy.exclusiveCalls.Load() != 1 {
			t.Fatalf("lock calls = shared:%d exclusive:%d, want 1/1", spy.sharedCalls.Load(), spy.exclusiveCalls.Load())
		}
		after, _ := writer.fakeGroups().Row(g.ID)
		if after.Content.State != store.EnvGroupIdle || after.Content.Op != nil || after.Content.Generation != 1 {
			t.Fatalf("recovered row = %+v, want idle gen 1 with Op cleared", after.Content)
		}
		if n := opMapsLeft(writer, g.OwnerID, g.ID, opID); n != 0 {
			t.Fatalf("%d op maps survived recovery", n)
		}
	})

	t.Run("idle row with retained Op releases shared lock before exclusive cleanup", func(t *testing.T) {
		for _, caller := range []string{"reader", "linker"} {
			t.Run(caller, func(t *testing.T) {
				ctx := testCtx()
				kv := &interruptedGroupKV{fakeStore: newFakeStore()}
				writer := newService(kv, sampleApp("web"))
				g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
					Name:    "shared",
					EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
				})
				if err != nil {
					t.Fatal(err)
				}
				kv.failCleanup = true
				if _, err := writer.PatchEnvironment(ctx, g.ID, EnvironmentPatch{
					ExpectedRevision: &g.Revision,
					SaveMode:         SaveModeOnly,
					EnvVars:          []EnvVarPatch{{Key: "TOKEN", Value: "after"}},
				}); err != nil {
					t.Fatal(err)
				}
				kv.failCleanup = false
				beforeRow, _ := writer.fakeGroups().Row(g.ID)
				if beforeRow.Content.State != store.EnvGroupIdle || beforeRow.Content.Op == nil || beforeRow.Content.Generation != 2 {
					t.Fatalf("setup row = %+v, want idle gen 2 with retained Op", beforeRow.Content)
				}

				svc := newService(kv)
				svc.Client = writer.Client
				spy := &lockOrderSpy{GroupStore: svc.Groups}
				svc.Groups = spy

				if caller == "reader" {
					v, err := svc.GetEnvGroupVar(ctx, g.ID, "TOKEN")
					if err != nil || v.Value != "after" {
						t.Fatalf("reader cleanup = %+v, %v; want after", v, err)
					}
				} else {
					if _, err := svc.LinkService(ctx, g.ID, "web", ""); err != nil {
						t.Fatalf("linker cleanup = %v", err)
					}
				}
				if spy.nestedUpgrade.Load() {
					t.Fatal("withGroupContentRead attempted exclusive lock while still holding shared lock")
				}
				if spy.sharedCalls.Load() != 1 || spy.exclusiveCalls.Load() != 1 {
					t.Fatalf("lock calls = shared:%d exclusive:%d, want 1/1", spy.sharedCalls.Load(), spy.exclusiveCalls.Load())
				}
				after, _ := writer.fakeGroups().Row(g.ID)
				if after.Content.State != store.EnvGroupIdle || after.Content.Op != nil || after.Content.Generation != 2 {
					t.Fatalf("row after cleanup = %+v, want idle gen 2 with Op cleared", after.Content)
				}
				for key := range kv.m {
					if strings.Contains(key, "/op/") {
						t.Fatalf("cleanup left op map behind: %s", key)
					}
				}
			})
		}
	})

	t.Run("read-lock unlock error skips exclusive fallback", func(t *testing.T) {
		ctx := testCtx()
		kv := newFakeStore()
		writer := newService(kv)
		g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
			Name:    "shared",
			EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		strand(t, writer, g.ID, opKindPatch, opPhaseFilesWritten,
			map[string]string{"TOKEN": "before"}, map[string]string{"TOKEN": "after"})
		svc := newService(kv)
		svc.Client = writer.Client
		svc.Base.Clock = func() time.Time { return writer.nowTime().Add(time.Hour) }
		unlockErr := errors.New("shared advisory unlock lost")
		spy := &lockOrderSpy{GroupStore: svc.Groups}
		svc.Groups = &unlockErrGroups{GroupStore: spy, err: unlockErr}

		if _, err := svc.GetEnvGroupVar(ctx, g.ID, "TOKEN"); !errors.Is(err, unlockErr) {
			t.Fatalf("GetEnvGroupVar with read-lock unlock error = %v, want %v", err, unlockErr)
		}
		if spy.exclusiveCalls.Load() != 0 {
			t.Fatalf("exclusive fallback ran %d times after read-lock error, want 0", spy.exclusiveCalls.Load())
		}
	})
}

type unlockErrGroups struct {
	GroupStore
	err error
}

func (u *unlockErrGroups) WithEnvGroupContentReadLock(ctx context.Context, id string, fn func(context.Context) error) error {
	if err := u.GroupStore.WithEnvGroupContentReadLock(ctx, id, fn); err != nil {
		return err
	}
	return u.err
}
