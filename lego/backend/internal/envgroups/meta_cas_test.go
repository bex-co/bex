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
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A rename that commits while a content save is between writing its maps and
// releasing them survives the save: the release owns content columns only.
func TestContentSavePreservesConcurrentRename(t *testing.T) {
	ctx := testCtx()
	kv := newFakeStore()
	svc := newService(kv)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:    "shared",
		EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	groups := svc.fakeGroups()
	var armed atomic.Bool
	entered, proceed := make(chan struct{}), make(chan struct{})
	groups.OnRelease = func(string) {
		if armed.CompareAndSwap(false, true) {
			close(entered)
			<-proceed
		}
	}

	errCh := make(chan error, 1)
	go func() {
		_, patchErr := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
			ExpectedRevision: &group.Revision,
			SaveMode:         SaveModeOnly,
			EnvVars:          []EnvVarPatch{{Key: "TOKEN", Value: "after"}},
		})
		errCh <- patchErr
	}()
	<-entered
	if _, err := svc.RenameEnvGroup(ctx, group.ID, "renamed"); err != nil {
		t.Fatalf("rename during content save: %v", err)
	}
	close(proceed)
	if err := <-errCh; err != nil {
		t.Fatalf("content save: %v", err)
	}
	got, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "renamed" {
		t.Fatalf("name = %q, want renamed (content save must not restore stale meta)", got.Name)
	}
	env, err := svc.GetEnvGroupVar(ctx, group.ID, "TOKEN")
	if err != nil || env.Value != "after" {
		t.Fatalf("TOKEN = %+v err=%v", env, err)
	}
}

func TestContentCompensationPreservesConcurrentRename(t *testing.T) {
	ctx := testCtx()
	kv := &failOneFilesPutStore{fakeStore: newFakeStore()}
	svc := newService(kv)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "shared",
		EnvVars:     []CreateEnvVarInput{{Key: "A", Value: "before-env"}},
		SecretFiles: []SecretFileView{{Name: "a.pem", Content: "before-file"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	groups := svc.fakeGroups()
	var armed atomic.Bool
	entered, proceed := make(chan struct{}), make(chan struct{})
	groups.OnRelease = func(string) {
		if armed.CompareAndSwap(false, true) {
			close(entered)
			<-proceed
		}
	}
	kv.fail = true

	errCh := make(chan error, 1)
	go func() {
		_, patchErr := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
			ExpectedRevision: &group.Revision,
			SaveMode:         SaveModeOnly,
			EnvVars:          []EnvVarPatch{{Key: "A", Value: "failed-env"}},
			SecretFiles:      []SecretFilePatch{{Name: "a.pem", Content: "failed-file"}},
		})
		errCh <- patchErr
	}()
	<-entered
	if _, err := svc.RenameEnvGroup(ctx, group.ID, "kept-name"); err != nil {
		t.Fatalf("rename during failing save: %v", err)
	}
	close(proceed)
	if err := <-errCh; !errors.Is(err, core.ErrConflict) {
		t.Fatalf("patch error = %v, want conflict after restore", err)
	}
	got, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "kept-name" {
		t.Fatalf("name = %q after compensation, want kept-name", got.Name)
	}
	value, err := svc.GetEnvGroupVar(ctx, group.ID, "A")
	if err != nil || value.Value != "before-env" {
		t.Fatalf("A after compensation = %+v err=%v, want the restored before-env", value, err)
	}
}

func TestConcurrentLinksPreserveBothMemberships(t *testing.T) {
	ctx := testCtx()
	web, worker := sampleApp("web"), sampleApp("worker")
	kv := newFakeStore()
	cl := fakeClient(web, worker)
	base := func() *Service {
		return withGroups(&Service{
			Base:  &core.Base{Client: cl, Namespace: "default", Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }},
			Store: kv,
		})
	}
	creator := base()
	group, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	services := []*Service{base(), base()}
	start := make(chan struct{})
	errs := make(chan error, 2)
	targets := []string{"web", "worker"}
	for i, svc := range services {
		serviceID := targets[i]
		go func() {
			<-start
			_, err := svc.LinkService(ctx, group.ID, serviceID, "")
			errs <- err
		}()
	}
	close(start)
	for range services {
		if err := <-errs; err != nil {
			t.Fatalf("link: %v", err)
		}
	}
	got, err := creator.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	links := append([]string{}, got.ServiceLinks...)
	slices.Sort(links)
	if !slices.Equal(links, []string{"web", "worker"}) {
		t.Fatalf("links = %v, want both web and worker", got.ServiceLinks)
	}
	for _, name := range targets {
		app := getApp(t, cl, name)
		if !slices.Contains(app.Spec.EnvFromSecrets, envSecretName(group.ID)) {
			t.Fatalf("%s missing env secret ref", name)
		}
	}
}

func TestPruneStaleLinksPreservesConcurrentLink(t *testing.T) {
	ctx := testCtx()
	web, gone := sampleApp("web"), sampleApp("gone")
	kv := newFakeStore()
	svc := newService(kv, web, gone)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "shared", ServiceIDs: []string{"web", "gone"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Client.Delete(ctx, gone); err != nil {
		t.Fatal(err)
	}

	groups := svc.fakeGroups()
	var armed atomic.Bool
	entered, proceed := make(chan struct{}), make(chan struct{})
	groups.AfterGet = func(string) {
		if armed.CompareAndSwap(false, true) {
			close(entered)
			<-proceed
		}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		svc.pruneStaleLinks(ctx, group.ID, []string{"gone"})
	}()
	<-entered
	worker := sampleApp("worker")
	if err := svc.Client.Create(ctx, worker); err != nil {
		t.Fatal(err)
	}
	linker := newService(kv, web, worker)
	if _, err := linker.LinkService(ctx, group.ID, "worker", ""); err != nil {
		t.Fatalf("concurrent link: %v", err)
	}
	close(proceed)
	<-done

	got, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	links := append([]string{}, got.ServiceLinks...)
	slices.Sort(links)
	if !slices.Equal(links, []string{"web", "worker"}) {
		t.Fatalf("links after prune = %v, want web+worker (gone removed, worker kept)", got.ServiceLinks)
	}
}

// A deleted group's id cannot be written again: its row is gone, every later
// metadata or content write is a compare-and-set that matches nothing, and no
// tombstone is needed (w4/m97, w8/m114).
func TestDelayedWritesDoNotResurrectDeletedGroup(t *testing.T) {
	ctx := testCtx()
	kv := newFakeStore()
	svc := newService(kv, sampleApp("web"))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "ephemeral"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := svc.fakeGroups().Row(group.ID)
	if err := svc.DeleteEnvGroup(ctx, group.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.mutateGroup(ctx, group.ID, func(cur *store.EnvGroup) error {
		cur.Name = "zombie"
		return nil
	})
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("metadata write after delete = %v, want ErrNotFound", err)
	}
	if _, err := svc.claimContent(ctx, before, store.EnvGroupOp{ID: "ego-late", Kind: opKindPatch}); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("content claim after delete = %v, want ErrNotFound", err)
	}
	if _, err := svc.GetEnvGroup(ctx, group.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("GetEnvGroup after delete = %v, want ErrNotFound", err)
	}
}

func TestConcurrentRenamesLeaveOneCommittedName(t *testing.T) {
	ctx := testCtx()
	kv := newFakeStore()
	creator := newService(kv)
	group, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "original"})
	if err != nil {
		t.Fatal(err)
	}
	// Both renames read the row before either writes; the second write then
	// finds the name it read already changed.
	var reads atomic.Int32
	both := make(chan struct{})
	creator.fakeGroups().AfterGet = func(string) {
		if n := reads.Add(1); n == 2 {
			close(both)
		} else if n < 2 {
			<-both
		}
	}
	services := []*Service{newService(kv), newService(kv)}
	start := make(chan struct{})
	errs := make(chan error, 2)
	names := []string{"alpha", "bravo"}
	for i, svc := range services {
		name := names[i]
		go func() {
			<-start
			_, renameErr := svc.mutateGroup(ctx, group.ID, func(cur *store.EnvGroup) error {
				if cur.Name != "original" {
					return envGroupMetadataConflict()
				}
				cur.Name = name
				return nil
			})
			errs <- renameErr
		}()
	}
	close(start)
	var successes, conflicts int
	for range services {
		err := <-errs
		switch {
		case err == nil:
			successes++
		case errors.Is(err, core.ErrConflict):
			conflicts++
		default:
			t.Fatalf("rename error = %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d conflicts=%d, want 1/1", successes, conflicts)
	}
	creator.fakeGroups().AfterGet = nil
	got, err := creator.GetEnvGroup(ctx, group.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "alpha" && got.Name != "bravo" {
		t.Fatalf("committed name = %q", got.Name)
	}
	other := "alpha"
	if got.Name == "alpha" {
		other = "bravo"
	}
	if _, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: other}); err != nil {
		t.Fatalf("losing name should be free: %v", err)
	}
	if _, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: got.Name}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("committed name should be taken: %v", err)
	}
}

func TestMutateGroupRejectsHardConflictWithoutClobber(t *testing.T) {
	ctx := testCtx()
	kv := newFakeStore()
	svc := newService(kv)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	var attempts atomic.Int32
	entered, proceed := make(chan struct{}), make(chan struct{})
	svc.fakeGroups().AfterGet = func(string) {
		if attempts.Add(1) == 1 {
			close(entered)
			<-proceed
		}
	}
	errCh := make(chan error, 1)
	go func() {
		_, err := svc.mutateGroup(ctx, group.ID, func(cur *store.EnvGroup) error {
			if cur.Name != "shared" {
				return envGroupMetadataConflict()
			}
			cur.Name = "from-stale"
			return nil
		})
		errCh <- err
	}()
	<-entered
	if _, err := svc.RenameEnvGroup(ctx, group.ID, "winner"); err != nil {
		t.Fatal(err)
	}
	close(proceed)
	if err := <-errCh; !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale rename = %v, want metadata conflict", err)
	}
	got, _ := svc.GetEnvGroup(ctx, group.ID)
	if got.Name != "winner" {
		t.Fatalf("name = %q, want winner", got.Name)
	}
}

// twoPartyBarrier synchronizes two goroutines at a point inside a critical
// section and aborts cleanly if either side errors before reaching it.
type twoPartyBarrier struct {
	arrived   atomic.Int32
	ready     chan struct{}
	readyOnce sync.Once
	aborted   chan struct{}
	abortOnce sync.Once
}

func newTwoPartyBarrier() *twoPartyBarrier {
	return &twoPartyBarrier{
		ready:   make(chan struct{}),
		aborted: make(chan struct{}),
	}
}

func (b *twoPartyBarrier) abort() {
	b.abortOnce.Do(func() { close(b.aborted) })
}

func (b *twoPartyBarrier) arrive() {
	if b.arrived.Add(1) == 2 {
		b.readyOnce.Do(func() { close(b.ready) })
		return
	}
	select {
	case <-b.ready:
	case <-b.aborted:
	}
}

// lockOverlapParticipant wraps a shared GroupStore per caller so a caller that
// enters the lock multiple times (such as WithInitialEnvGroups) counts once
// toward the two-party barrier. If either side takes an exclusive lock instead
// of a shared lock, the second caller fails immediately with
// store.ErrEnvGroupChanged and aborts the barrier.
type lockOverlapParticipant struct {
	GroupStore
	gid     string
	barrier *twoPartyBarrier
	entered atomic.Bool
}

func (p *lockOverlapParticipant) wrap(id string, lock func(func(context.Context) error) error, fn func(context.Context) error) error {
	err := lock(func(ctx context.Context) error {
		if id == p.gid && p.entered.CompareAndSwap(false, true) {
			p.barrier.arrive()
		}
		return fn(ctx)
	})
	if err != nil && id == p.gid {
		p.barrier.abort()
	}
	return err
}

func (p *lockOverlapParticipant) WithEnvGroupContentLock(ctx context.Context, id string, fn func(context.Context) error) error {
	return p.wrap(id, func(inner func(context.Context) error) error {
		return p.GroupStore.WithEnvGroupContentLock(ctx, id, inner)
	}, fn)
}

func (p *lockOverlapParticipant) WithEnvGroupContentReadLock(ctx context.Context, id string, fn func(context.Context) error) error {
	return p.wrap(id, func(inner func(context.Context) error) error {
		return p.GroupStore.WithEnvGroupContentReadLock(ctx, id, inner)
	}, fn)
}

func checkRevealedRESTGroup(code int, body []byte, wantVar, wantFile string) ([]serviceLink, error) {
	if code != http.StatusOK {
		return nil, fmt.Errorf("status %d: %s", code, body)
	}
	var got struct {
		EnvVars      []EnvVarView        `json:"envVars"`
		SecretFiles  []SecretFileContent `json:"secretFiles"`
		ServiceLinks []serviceLink       `json:"serviceLinks"`
	}
	if err := json.Unmarshal(body, &got); err != nil {
		return nil, fmt.Errorf("decode %s: %w", body, err)
	}
	if len(got.EnvVars) != 1 || got.EnvVars[0].Value != wantVar {
		return nil, fmt.Errorf("REST response did not reveal env var value: %s", body)
	}
	if len(got.SecretFiles) != 1 || got.SecretFiles[0].Content != wantFile {
		return nil, fmt.Errorf("REST response did not reveal secret file content: %s", body)
	}
	return got.ServiceLinks, nil
}

func TestConcurrentReadAndLinkCallSitesOverlapUnderSharedLock(t *testing.T) {
	type pair struct {
		name string
		runA func(ctx context.Context, svc *Service, gid string) error
		runB func(ctx context.Context, svc *Service, gid string) error
		post func(t *testing.T, svc *Service, gid string)
	}
	cases := []pair{
		{
			name: "two LinkService calls",
			runA: func(ctx context.Context, svc *Service, gid string) error {
				_, err := svc.LinkService(ctx, gid, "web", "")
				return err
			},
			runB: func(ctx context.Context, svc *Service, gid string) error {
				_, err := svc.LinkService(ctx, gid, "worker", "")
				return err
			},
			post: func(t *testing.T, svc *Service, gid string) {
				got, err := svc.GetEnvGroup(testCtx(), gid)
				if err != nil {
					t.Fatal(err)
				}
				links := slices.Clone(got.ServiceLinks)
				slices.Sort(links)
				if !slices.Equal(links, []string{"web", "worker"}) {
					t.Fatalf("links = %v, want [web worker]", links)
				}
			},
		},
		{
			name: "two WithInitialEnvGroups calls",
			runA: func(ctx context.Context, svc *Service, _ string) error {
				a := sampleApp("init-a")
				return svc.WithInitialEnvGroups(ctx, []string{"shared"}, a, func() error {
					return svc.Client.Create(ctx, a)
				}, nil)
			},
			runB: func(ctx context.Context, svc *Service, _ string) error {
				b := sampleApp("init-b")
				return svc.WithInitialEnvGroups(ctx, []string{"shared"}, b, func() error {
					return svc.Client.Create(ctx, b)
				}, nil)
			},
			post: func(t *testing.T, svc *Service, gid string) {
				got, err := svc.GetEnvGroup(testCtx(), gid)
				if err != nil {
					t.Fatal(err)
				}
				links := slices.Clone(got.ServiceLinks)
				slices.Sort(links)
				if !slices.Equal(links, []string{"init-a", "init-b"}) {
					t.Fatalf("links = %v, want [init-a init-b]", links)
				}
			},
		},
		{
			name: "two GetEnvGroupVar calls",
			runA: func(ctx context.Context, svc *Service, gid string) error {
				v, err := svc.GetEnvGroupVar(ctx, gid, "TOKEN")
				if err != nil {
					return err
				}
				if v.Value != "secret-val" {
					return fmt.Errorf("TOKEN = %q, want secret-val", v.Value)
				}
				return nil
			},
			runB: func(ctx context.Context, svc *Service, gid string) error {
				v, err := svc.GetEnvGroupVar(ctx, gid, "TOKEN")
				if err != nil {
					return err
				}
				if v.Value != "secret-val" {
					return fmt.Errorf("TOKEN = %q, want secret-val", v.Value)
				}
				return nil
			},
		},
		{
			name: "two GetEnvGroupFile calls",
			runA: func(ctx context.Context, svc *Service, gid string) error {
				f, err := svc.GetEnvGroupFile(ctx, gid, "cert.pem")
				if err != nil {
					return err
				}
				if f.Content != "pem-body" {
					return fmt.Errorf("cert.pem = %q, want pem-body", f.Content)
				}
				return nil
			},
			runB: func(ctx context.Context, svc *Service, gid string) error {
				f, err := svc.GetEnvGroupFile(ctx, gid, "cert.pem")
				if err != nil {
					return err
				}
				if f.Content != "pem-body" {
					return fmt.Errorf("cert.pem = %q, want pem-body", f.Content)
				}
				return nil
			},
		},
		{
			name: "two GroupWritesOwed calls",
			runA: func(ctx context.Context, svc *Service, _ string) error {
				owed, err := GroupWritesOwed(svc)(ctx, "shared", map[string]string{"TOKEN": "secret-val"}, nil)
				if err != nil {
					return err
				}
				if owed {
					return errors.New("GroupWritesOwed = true for matching literal, want false")
				}
				return nil
			},
			runB: func(ctx context.Context, svc *Service, _ string) error {
				owed, err := GroupWritesOwed(svc)(ctx, "shared", map[string]string{"TOKEN": "different"}, nil)
				if err != nil {
					return err
				}
				if !owed {
					return errors.New("GroupWritesOwed = false for changed literal, want true")
				}
				return nil
			},
		},
		{
			name: "two REST GET env-group reveals",
			runA: func(ctx context.Context, svc *Service, gid string) error {
				rec := serveRESTContext(ctx, svc, http.MethodGet, "/v1/env-groups/"+gid, "")
				_, err := checkRevealedRESTGroup(rec.Code, rec.Body.Bytes(), "secret-val", "pem-body")
				return err
			},
			runB: func(ctx context.Context, svc *Service, gid string) error {
				rec := serveRESTContext(ctx, svc, http.MethodGet, "/v1/env-groups/"+gid, "")
				_, err := checkRevealedRESTGroup(rec.Code, rec.Body.Bytes(), "secret-val", "pem-body")
				return err
			},
		},
		{
			name: "LinkService overlapping REST GET env-group reveal",
			runA: func(ctx context.Context, svc *Service, gid string) error {
				_, err := svc.LinkService(ctx, gid, "web", "")
				return err
			},
			runB: func(ctx context.Context, svc *Service, gid string) error {
				rec := serveRESTContext(ctx, svc, http.MethodGet, "/v1/env-groups/"+gid, "")
				_, err := checkRevealedRESTGroup(rec.Code, rec.Body.Bytes(), "secret-val", "pem-body")
				return err
			},
			post: func(t *testing.T, svc *Service, gid string) {
				got, err := svc.GetEnvGroup(testCtx(), gid)
				if err != nil {
					t.Fatal(err)
				}
				if !slices.Equal(got.ServiceLinks, []string{"web"}) {
					t.Fatalf("links = %v, want [web]", got.ServiceLinks)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := testCtx()
			kv := newFakeStore()
			cl := fakeClient(sampleApp("web"), sampleApp("worker"))
			makeSvc := func() *Service {
				return withGroups(&Service{
					Base:  &core.Base{Client: cl, Namespace: "default", Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }},
					Store: kv,
				})
			}
			creator := makeSvc()
			group, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{
				Name:        "shared",
				EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "secret-val"}},
				SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "pem-body"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			barrier := newTwoPartyBarrier()
			svcA, svcB := makeSvc(), makeSvc()
			svcA.Groups = &lockOverlapParticipant{GroupStore: svcA.Groups, gid: group.ID, barrier: barrier}
			svcB.Groups = &lockOverlapParticipant{GroupStore: svcB.Groups, gid: group.ID, barrier: barrier}

			errA, errB := make(chan error, 1), make(chan error, 1)
			go func() {
				defer barrier.abort()
				errA <- tc.runA(ctx, svcA, group.ID)
			}()
			go func() {
				defer barrier.abort()
				errB <- tc.runB(ctx, svcB, group.ID)
			}()
			if err := <-errA; err != nil {
				t.Fatalf("caller A failed: %v", err)
			}
			if err := <-errB; err != nil {
				t.Fatalf("caller B failed: %v", err)
			}
			if got := barrier.arrived.Load(); got != 2 {
				t.Fatalf("barrier arrivals = %d, want 2 (callers did not overlap inside content lock)", got)
			}
			if tc.post != nil {
				tc.post(t, creator, group.ID)
			}
		})
	}
}

// kvGetBarrier forces two concurrent revealGroups calls to overlap inside
// OpenBao reads (while holding the content lock) so REST POST link read-back
// (committedRevealed) and GET /v1/env-groups/{id} must share the lock without
// either returning 409 or silently degrading to a masked response.
type kvGetBarrier struct {
	*fakeStore
	barrier *twoPartyBarrier
}

func (k *kvGetBarrier) Get(ctx context.Context, path string) (map[string]string, error) {
	vals, err := k.fakeStore.Get(ctx, path)
	if err == nil && strings.HasSuffix(path, "/env") {
		k.barrier.arrive()
	}
	return vals, err
}

func TestRESTLinkReadBackOverlapsConcurrentGetWithoutMasking(t *testing.T) {
	ctx := testCtx()
	barrier := newTwoPartyBarrier()
	kv := &kvGetBarrier{fakeStore: newFakeStore(), barrier: barrier}
	cl := fakeClient(sampleApp("web"), sampleApp("worker"))
	makeSvc := func() *Service {
		return withGroups(&Service{
			Base:  &core.Base{Client: cl, Namespace: "default", Clock: func() time.Time { return time.Unix(1_000_000, 0).UTC() }},
			Store: kv,
		})
	}
	creator := makeSvc()
	group, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "shared",
		EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "secret-val"}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "pem-body"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	type restResp struct {
		code int
		body []byte
	}
	postCh, getCh := make(chan restResp, 1), make(chan restResp, 1)
	go func() {
		defer barrier.abort()
		rec := serveRESTContext(ctx, makeSvc(), http.MethodPost, "/v1/env-groups/"+group.ID+"/services/web", "")
		postCh <- restResp{code: rec.Code, body: rec.Body.Bytes()}
	}()
	go func() {
		defer barrier.abort()
		rec := serveRESTContext(ctx, makeSvc(), http.MethodGet, "/v1/env-groups/"+group.ID, "")
		getCh <- restResp{code: rec.Code, body: rec.Body.Bytes()}
	}()

	postRes, getRes := <-postCh, <-getCh
	if got := barrier.arrived.Load(); got != 2 {
		t.Fatalf("OpenBao /env read arrivals = %d, want 2 (POST committedRevealed and GET did not overlap)", got)
	}
	postLinks, err := checkRevealedRESTGroup(postRes.code, postRes.body, "secret-val", "pem-body")
	if err != nil {
		t.Fatalf("POST link: %v", err)
	}
	if len(postLinks) != 1 || postLinks[0].ID != "web" {
		t.Fatalf("POST link serviceLinks = %+v, want [web]", postLinks)
	}
	if _, err := checkRevealedRESTGroup(getRes.code, getRes.body, "secret-val", "pem-body"); err != nil {
		t.Fatalf("GET group: %v", err)
	}
}
