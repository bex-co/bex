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
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// slowGroupKV is an OpenBao whose every call takes a round trip, which makes a
// save hold its group's lock for about half a second, as on production.
type slowGroupKV struct{ *fakeStore }

const kvRoundTrip = 55 * time.Millisecond

func (f slowGroupKV) Get(ctx context.Context, path string) (map[string]string, error) {
	time.Sleep(kvRoundTrip)
	return f.fakeStore.Get(ctx, path)
}

func (f slowGroupKV) Put(ctx context.Context, path string, values map[string]string) error {
	time.Sleep(kvRoundTrip)
	return f.fakeStore.Put(ctx, path, values)
}

func (f slowGroupKV) Delete(ctx context.Context, path string) error {
	time.Sleep(kvRoundTrip)
	return f.fakeStore.Delete(ctx, path)
}

// w34-routine/601: of the writes of one group that overlapped, all but one were
// refused with "the environment group changed; refresh it before saving
// again", though none had sent a revision and each named its own variable.
func TestWritesAtOnceOfOneGroupAreAllSaved(t *testing.T) {
	const writers = 20
	for title, w := range map[string]struct {
		file, deletes bool
		do            func(ctx context.Context, svc *Service, gid, name string) error
	}{
		"set a variable": {do: func(ctx context.Context, svc *Service, gid, name string) error {
			_, err := svc.SetEnvGroupVar(ctx, gid, name, "saved")
			return err
		}},
		"set a file": {file: true, do: func(ctx context.Context, svc *Service, gid, name string) error {
			_, err := svc.SetEnvGroupFile(ctx, gid, name, "saved")
			return err
		}},
		"patch": {do: func(ctx context.Context, svc *Service, gid, name string) error {
			_, err := svc.PatchEnvironment(ctx, gid, EnvironmentPatch{SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: name, Value: "saved"}}})
			return err
		}},
		"delete a variable": {deletes: true, do: func(ctx context.Context, svc *Service, gid, name string) error {
			return svc.DeleteEnvGroupVar(ctx, gid, name)
		}},
	} {
		runBubble(t, title, func(t *testing.T) {
			ctx := testCtx()
			names, saved, vars := make([]string, writers), map[string]string{}, []CreateEnvVarInput{}
			for i := range names {
				names[i] = fmt.Sprintf("NAME_%02d", i)
				if w.deletes {
					vars = append(vars, CreateEnvVarInput{Key: names[i], Value: "stored"})
				} else {
					saved[names[i]] = "saved"
				}
			}
			kv := newFakeStore()
			g, err := newService(kv).CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", EnvVars: vars})
			if err != nil {
				t.Fatal(err)
			}
			svc := newService(slowGroupKV{kv})
			tries := &lockOrderSpy{GroupStore: svc.Groups}
			svc.Groups = tries
			errs := make([]error, writers)
			var wg sync.WaitGroup
			for i, name := range names {
				wg.Go(func() { errs[i] = w.do(ctx, svc, g.ID, name) })
			}
			wg.Wait()
			if err := errors.Join(errs...); err != nil {
				t.Fatalf("a write was refused:\n%v", err)
			}
			// Each try opens a connection to bex-db: one at once, and one more
			// when its turn comes. Trying for themselves, they made about 500.
			if n := tries.exclusiveCalls.Load(); n > 3*writers {
				t.Errorf("%d writes tried for the lock %d times, want about twice each", writers, n)
			}
			path, projection := envPath(g.ID), envSecretName(g.ID)
			row, _ := groupsOf(kv).Row(g.ID)
			rowNames := row.EnvKeys
			if w.file {
				path, projection, rowNames = filesPath(g.ID), filesSecretName(g.ID), row.FileNames
			}
			if stored, err := kv.Get(groupCtx(ctx, g.OwnerID), path); err != nil || !maps.Equal(stored, saved) {
				t.Errorf("stored %v, %v; want %v", stored, err, saved)
			}
			if !slices.Equal(rowNames, core.SortedKeys(saved)) {
				t.Errorf("the group lists %v, want %v", rowNames, core.SortedKeys(saved))
			}
			if got := secret(t, svc.Client, projection).Data; len(got) != len(saved) {
				t.Errorf("the group's Secret holds %d names, want %d", len(got), len(saved))
			}
		})
	}
}

// duringASave runs call while another call's save of LATE holds the group's
// lock, lets the save go on after held, and returns how long call took.
func duringASave(t *testing.T, held time.Duration, call func(ctx context.Context, svc *Service, g EnvGroupView)) time.Duration {
	t.Helper()
	ctx := testCtx()
	kv := &pausedGroupKV{fakeStore: newFakeStore(), verb: "Put", suffix: "/env", entered: make(chan struct{}), resume: make(chan struct{})}
	writer := newService(kv, sampleApp("web"))
	g, err := writer.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "shared",
		EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "pem"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	other := newService(kv)
	other.Client = writer.Client
	kv.armed.Store(true)
	saved := make(chan error, 1)
	go func() {
		_, err := writer.PatchEnvironment(ctx, g.ID, EnvironmentPatch{SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: "TOKEN", Delete: true}, {Key: "LATE", Value: "after"}}})
		saved <- err
	}()
	<-kv.entered
	time.AfterFunc(held, func() { close(kv.resume) })
	began := time.Now()
	call(ctx, other, g)
	took := time.Since(began)
	if err := <-saved; err != nil {
		t.Fatalf("the save = %v", err)
	}
	return took
}

// overlapping are the calls that need a group's lock, each checking the group
// it finds once the save of duringASave has ended.
var overlapping = map[string]struct {
	read bool
	do   func(ctx context.Context, svc *Service, g EnvGroupView) error
}{
	"reveal a variable": {read: true, do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		v, err := svc.GetEnvGroupVar(ctx, g.ID, "LATE")
		if err == nil && v.Value != "after" {
			err = fmt.Errorf("value %q", v.Value)
		}
		return err
	}},
	"reveal a file": {read: true, do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		_, err := svc.GetEnvGroupFile(ctx, g.ID, "cert.pem")
		return err
	}},
	"blueprint plan": {read: true, do: func(ctx context.Context, svc *Service, _ EnvGroupView) error {
		owed, err := GroupWritesOwed(svc)(ctx, "shared", map[string]string{"LATE": "after"}, nil)
		if owed {
			err = errors.New("the plan owes a value the save wrote")
		}
		return err
	}},
	"blueprint export": {read: true, do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		_, keys, err := svc.ExportEnvGroup(ctx, g.ID)
		if err == nil && !slices.Equal(keys, []string{"LATE"}) {
			err = fmt.Errorf("exported %v", keys)
		}
		return err
	}},
	"link": {do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		_, err := svc.LinkService(ctx, g.ID, "web", "")
		return err
	}},
	"link at a create": {do: func(ctx context.Context, svc *Service, _ EnvGroupView) error {
		return svc.WithInitialEnvGroups(ctx, []string{"shared"}, sampleApp("new"), func() error { return nil }, nil)
	}},
	"replace the variables": {do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		_, err := svc.SetEnvGroupVars(ctx, g.ID, []EnvVarView{{Key: "ONLY", Value: "1", ValueSet: true}})
		return err
	}},
	"blueprint apply": {do: func(ctx context.Context, svc *Service, _ EnvGroupView) error {
		_, err := svc.ApplyEnvGroup(ctx, "shared", map[string]string{"APPLIED": "1"}, nil)
		return err
	}},
	"clone": {do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		clone, err := svc.CloneEnvGroup(ctx, g.ID, CloneEnvGroupRequest{Name: "clone"})
		if err == nil && (len(clone.EnvVars) != 1 || clone.EnvVars[0].Key != "LATE") {
			err = fmt.Errorf("cloned %v", clone.EnvVars)
		}
		return err
	}},
	"delete": {do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		return svc.DeleteEnvGroup(ctx, g.ID)
	}},
	"purge the workspace": {do: func(ctx context.Context, svc *Service, g EnvGroupView) error {
		return (&WorkspacePurger{Service: svc}).PurgeWorkspace(ctx, g.OwnerID)
	}},
}

func TestACallThatStartsDuringASaveAnswersOnceItEnds(t *testing.T) {
	const held = 5 * time.Second
	for title, call := range overlapping {
		runBubble(t, title, func(t *testing.T) {
			took := duringASave(t, held, func(ctx context.Context, svc *Service, g EnvGroupView) {
				if err := call.do(ctx, svc, g); err != nil {
					t.Error(err)
				}
			})
			if took < held || took > held+time.Second {
				t.Errorf("answered after %s, want soon after the save ends at %s", took, held)
			}
		})
	}
}

// A lock that is never let go ends every call within its bound, and the refusal
// is true for a caller that sent no revision.
func TestACallThatNeverGetsTheLockEndsAndSaysSo(t *testing.T) {
	for title, call := range overlapping {
		runBubble(t, title, func(t *testing.T) {
			want := "conflict: this change was not saved because other changes to the environment group were being saved at the same time; send the same request again"
			if call.read {
				want = "conflict: the environment group is being changed; read it again"
			}
			took := duringASave(t, time.Minute, func(ctx context.Context, svc *Service, g EnvGroupView) {
				assertRefusal(t, call.do(ctx, svc, g), errors.New(want))
			})
			if took > contentLockWait {
				t.Errorf("refused after %s, want at most %s", took, contentLockWait)
			}
		})
	}
}

// Calls that wait behind another's turn end within the same bound, or with
// their own request, and leave nothing behind.
func TestCallsQueuedForALockThatIsNeverLetGoEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		duringASave(t, time.Minute, func(ctx context.Context, svc *Service, g EnvGroupView) {
			var wg sync.WaitGroup
			for range 5 {
				wg.Go(func() {
					began := time.Now()
					_, err := svc.GetEnvGroupVar(ctx, g.ID, "LATE")
					if took := time.Since(began); !sameRefusal(err, groupBeingChanged()) || took > contentLockWait {
						t.Errorf("a queued read = %v after %s, want %v within %s", err, took, groupBeingChanged(), contentLockWait)
					}
				})
				wg.Go(func() {
					gone, cancel := context.WithTimeout(ctx, 3*time.Second)
					defer cancel()
					began := time.Now()
					err := svc.DeleteEnvGroup(gone, g.ID)
					if took := time.Since(began); !errors.Is(err, context.DeadlineExceeded) || took != 3*time.Second {
						t.Errorf("a queued delete = %v after %s, want its request's deadline at 3s", err, took)
					}
				})
			}
			wg.Wait()
			if len(svc.lockQueue.groups) != 0 {
				t.Errorf("the queue still holds %v", svc.lockQueue.groups)
			}
		})
	})
}

// A GET that starts during a save first reads a row that lists no names. It
// answers what the save left, not that row with nothing in it.
func TestARESTReadThatStartsDuringASaveAnswersWhatItLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		duringASave(t, time.Second, func(ctx context.Context, svc *Service, g EnvGroupView) {
			rec := serveRESTContext(ctx, svc, http.MethodGet, "/v1/env-groups/"+g.ID, "")
			var got struct {
				EnvVars      []EnvVarView        `json:"envVars"`
				SecretFiles  []SecretFileContent `json:"secretFiles"`
				Revision     string              `json:"revision"`
				Availability string              `json:"availability"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s, %v", rec.Code, rec.Body, err)
			}
			if len(got.EnvVars) != 1 || got.EnvVars[0].Key != "LATE" || got.EnvVars[0].Value != "after" ||
				len(got.SecretFiles) != 1 || got.SecretFiles[0].Content != "pem" ||
				got.Revision == "" || got.Revision == g.Revision || got.Availability != "" {
				t.Errorf("GET = %s, want the saved variable, the file and the new revision", rec.Body)
			}
		})
	})
}

// A caller that sent a revision waits like any other, and the save it waited
// for makes that revision stale.
func TestAStaleRevisionIsRefusedAfterTheWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		duringASave(t, time.Second, func(ctx context.Context, svc *Service, g EnvGroupView) {
			_, err := svc.PatchEnvironment(ctx, g.ID, EnvironmentPatch{
				ExpectedRevision: &g.Revision, SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: "MINE", Value: "1"}},
			})
			assertCodedError(t, err, "ENV_GROUP_REVISION_CONFLICT")
			if now, _ := svc.GetEnvGroup(ctx, g.ID); len(now.EnvVars) != 1 || now.EnvVars[0].Key != "LATE" {
				t.Errorf("the group holds %v, want the save's LATE alone", now.EnvVars)
			}
		})
	})
}

// revocableChecker allows everything until it is revoked, and then refuses an
// uncached check.
type revocableChecker struct{ revoked atomic.Bool }

func (*revocableChecker) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (c *revocableChecker) CheckFresh(context.Context, string, string, string) (bool, error) {
	return !c.revoked.Load(), nil
}

// A caller whose access is revoked while it waits is refused: the save it
// waited for may have written a value it was never allowed to read.
func TestAccessRevokedDuringTheWaitIsRefused(t *testing.T) {
	for title, call := range overlapping {
		// The names an export answers are not values; a replaced or applied set,
		// a delete and a purge show none.
		if !slices.Contains([]string{"reveal a variable", "reveal a file", "blueprint plan", "link", "link at a create", "clone"}, title) {
			continue
		}
		runBubble(t, title, func(t *testing.T) {
			duringASave(t, 2*time.Second, func(ctx context.Context, svc *Service, g EnvGroupView) {
				checker := &revocableChecker{}
				svc.Authz = checker
				time.AfterFunc(time.Second, func() { checker.revoked.Store(true) })
				if err := call.do(ctx, svc, g); !errors.Is(err, core.ErrForbidden) {
					t.Errorf("err = %v, want ErrForbidden", err)
				}
			})
		})
	}
}

// So is a Developer's when the group was moved into a protected environment
// meanwhile, where only an Admin reads or changes its values.
func TestAGroupProtectedDuringTheWaitIsRefused(t *testing.T) {
	for title, do := range map[string]func(ctx context.Context, svc *Service, gid string) error{
		"reveal": func(ctx context.Context, svc *Service, gid string) error {
			_, err := svc.GetEnvGroupVar(ctx, gid, "LATE")
			return err
		},
		"set": func(ctx context.Context, svc *Service, gid string) error {
			_, err := svc.SetEnvGroupVar(ctx, gid, "MINE", "1")
			return err
		},
		"patch": func(ctx context.Context, svc *Service, gid string) error {
			_, err := svc.PatchEnvironment(ctx, gid, EnvironmentPatch{SaveMode: SaveModeOnly, EnvVars: []EnvVarPatch{{Key: "MINE", Value: "1"}}})
			return err
		},
		"clone": func(ctx context.Context, svc *Service, gid string) error {
			_, err := svc.CloneEnvGroup(ctx, gid, CloneEnvGroupRequest{Name: "clone"})
			return err
		},
	} {
		runBubble(t, title, func(t *testing.T) {
			duringASave(t, 2*time.Second, func(ctx context.Context, svc *Service, g EnvGroupView) {
				svc.Authz = developer
				svc.Protection = protectionStatuses{prodEnv: core.ProtectedStatusProtected}
				time.AfterFunc(time.Second, func() {
					row, _ := svc.fakeGroups().Row(g.ID)
					row.EnvironmentID = prodEnv
					svc.fakeGroups().Set(row)
				})
				if err := do(ctx, svc, g.ID); !adminOnlyRefusal(err) {
					t.Errorf("err = %v, want the coded admin-only refusal", err)
				}
			})
		})
	}
}

// Metadata writes that merge, such as links of different services, read the row
// and compare-and-set it. 4 tries at once lost one of more than 4.
func TestMetadataWritesAtOnceAllLand(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := testCtx()
		svc := newService(newFakeStore())
		g, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
		if err != nil {
			t.Fatal(err)
		}
		svc.fakeGroups().AfterGet = func(string) { time.Sleep(5 * time.Millisecond) }
		const writers = 20
		errs, want := make([]error, writers), make([]string, writers)
		var wg sync.WaitGroup
		for i := range writers {
			want[i] = fmt.Sprintf("srv-%02d", i)
			wg.Go(func() {
				_, errs[i] = svc.mutateGroup(ctx, g.ID, func(cur *store.EnvGroup) error {
					cur.ServiceLinks = core.AddString(cur.ServiceLinks, want[i])
					return nil
				})
			})
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			t.Fatalf("a write was refused:\n%v", err)
		}
		row, _ := svc.fakeGroups().Row(g.ID)
		if links := slices.Sorted(slices.Values(row.ServiceLinks)); !slices.Equal(links, want) {
			t.Errorf("links = %v, want %v", links, want)
		}

		svc.fakeGroups().UpdateErr = func(store.EnvGroup) error { return store.ErrEnvGroupChanged }
		began := time.Now()
		_, err = svc.RenameEnvGroup(ctx, g.ID, "renamed")
		assertRefusal(t, err, groupWritesInProgress())
		if took := time.Since(began); took > core.ContentionBound+time.Second {
			t.Errorf("a write that never wins took %s, want at most %s and one try", took, core.ContentionBound)
		}
	})
}

// A save cut short leaves its group busy. An export finishes it, as a read of
// its values does, and answers the names it leaves.
func TestAnExportFinishesASaveThatWasCutShort(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore())
	g, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}}})
	if err != nil {
		t.Fatal(err)
	}
	strand(t, svc, g.ID, opKindPatch, opPhaseFilesWritten, map[string]string{"TOKEN": "before"}, map[string]string{"NEW": "1"})
	crashed := svc.nowTime()
	svc.Base.Clock = func() time.Time { return crashed.Add(time.Hour) }
	name, keys, err := svc.ExportEnvGroup(ctx, g.ID)
	if err != nil || name != "shared" || strings.Join(keys, ",") != "NEW" {
		t.Fatalf("export = %q, %v, %v; want shared with NEW", name, keys, err)
	}
}
