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

// The store-backed service against a real OpenBao KV v2 engine and a real
// control-plane Postgres (w8/m114): the row carries every non-secret fact, so
// OpenBao holds only the group's value maps, and the unique index answers a
// duplicate name.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

func realStores(t *testing.T) (core.SecretKV, *store.PGStore) {
	t.Helper()
	uri := os.Getenv("BEX_TEST_DB_URI")
	addr, token := os.Getenv("BEX_TEST_OPENBAO_KV_URL"), os.Getenv("BEX_TEST_OPENBAO_KV_TOKEN")
	if uri == "" || addr == "" || token == "" {
		testenv.Skip(t, "requires BEX_TEST_DB_URI, BEX_TEST_OPENBAO_KV_URL and BEX_TEST_OPENBAO_KV_TOKEN")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := store.NewControlPlanePool(context.Background(), uri, store.APIPoolConns)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	kv, remove, err := secrets.NewOpenBaoTestStore(context.Background(), addr, token)
	if err != nil {
		t.Fatalf("openbao: %v", err)
	}
	t.Cleanup(remove)
	return kv, store.NewPGStore(pool)
}

// allKeys lists every secret under root in prefix, depth first.
func allKeys(t *testing.T, kv core.SecretKV, prefix, root string) []string {
	t.Helper()
	ctx := groupCtx(context.Background(), prefix)
	var out []string
	var walk func(path string)
	walk = func(path string) {
		data, err := kv.Get(ctx, path)
		if err != nil {
			t.Fatalf("get %s: %v", path, err)
		}
		if len(data) > 0 {
			out = append(out, path) // a path may be a secret and a folder
		}
		children, err := kv.List(ctx, path)
		if err != nil {
			t.Fatalf("list %s: %v", path, err)
		}
		for _, child := range children {
			walk(path + "/" + child)
		}
	}
	walk(root)
	slices.Sort(out)
	return out
}

func TestServiceAgainstRealOpenBaoAndPostgres(t *testing.T) {
	kv, pg := realStores(t)
	ctx := context.Background()
	tenant, err := pg.CreateTenant(ctx, "envgroups-real-"+time.Now().Format("150405.000000000"), store.PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(context.Background(), tenant.ID) })
	svc := &Service{
		Base:   &core.Base{Client: fakeClient(), Namespace: "default", Workspace: coretest.Workspaces{tenant.ID}},
		Store:  kv,
		Groups: pg,
	}
	sctx := tctx(t)
	created, err := svc.CreateEnvGroup(sctx, CreateEnvGroupRequest{
		Name:        "real",
		EnvVars:     []CreateEnvVarInput{{Key: "A", Value: "1"}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "PEM"}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var coded *core.CodedError
	if _, err := svc.CreateEnvGroup(sctx, CreateEnvGroupRequest{Name: "real"}); !errors.As(err, &coded) || coded.Code != "ENV_GROUP_NAME_EXISTS" {
		t.Fatalf("duplicate create = %v, want ENV_GROUP_NAME_EXISTS", err)
	}

	before, err := pg.GetEnvGroup(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetEnvGroupVar(sctx, created.ID, "B", "2"); err != nil {
		t.Fatalf("save: %v", err)
	}
	row, err := pg.GetEnvGroup(ctx, created.ID)
	if err != nil || row.TenantID != tenant.ID || !slices.Equal(row.EnvKeys, []string{"A", "B"}) ||
		!slices.Equal(row.FileNames, []string{"cert.pem"}) || row.Content.State != store.EnvGroupIdle {
		t.Fatalf("row after save = %+v, %v", row, err)
	}
	view, err := svc.GetEnvGroup(sctx, created.ID)
	if err != nil || view.Revision != encodeEnvGroupRevision(before.Content.Generation+1) {
		t.Fatalf("view after save = %+v, %v; want generation %d", view, err, before.Content.Generation+1)
	}
	if got, err := svc.GetEnvGroupVar(sctx, created.ID, "B"); err != nil || got.Value != "2" {
		t.Fatalf("reveal = %+v, %v", got, err)
	}
	// The save's recovery maps are gone; only the two value maps remain. The
	// paths are spelled out to pin ADR013's layout, not the package's helpers.
	want := []string{"env-groups/" + created.ID + "/env", "env-groups/" + created.ID + "/files"}
	if got := allKeys(t, kv, tenant.ID, "env-groups"); !slices.Equal(got, want) {
		t.Fatalf("OpenBao keys = %v, want only the value maps %v", got, want)
	}

	if err := svc.DeleteEnvGroup(sctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := pg.GetEnvGroup(ctx, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("row after delete = %v, want ErrNotFound", err)
	}
	if got := allKeys(t, kv, tenant.ID, "env-groups"); len(got) != 0 {
		t.Fatalf("OpenBao keys after delete = %v, want none", got)
	}
}

type realKVGetBarrier struct {
	core.SecretKV
	barrier *twoPartyBarrier
}

func (k *realKVGetBarrier) Get(ctx context.Context, path string) (map[string]string, error) {
	vals, err := k.SecretKV.Get(ctx, path)
	if err == nil && strings.HasSuffix(path, "/env") {
		k.barrier.arrive()
	}
	return vals, err
}

func TestServiceConcurrentRESTLinksAndReadsAgainstRealOpenBaoAndPostgres(t *testing.T) {
	kv, pg := realStores(t)
	ctx := context.Background()
	tenant, err := pg.CreateTenant(ctx, "envgroups-shared-"+time.Now().Format("150405.000000000"), store.PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(context.Background(), tenant.ID) })

	nsBase := &core.Base{Namespace: "default", Workspace: coretest.Workspaces{tenant.ID}}
	web, worker := ownedApp("web", tenant.ID), ownedApp("worker", tenant.ID)
	web.Namespace, worker.Namespace = nsBase.AppNamespace(tenant.ID), nsBase.AppNamespace(tenant.ID)
	cl := fakeClient(web, worker)
	newSvc := func(storeKV core.SecretKV) *Service {
		return &Service{
			Base:   &core.Base{Client: cl, Namespace: "default", Workspace: coretest.Workspaces{tenant.ID}},
			Store:  storeKV,
			Groups: pg,
		}
	}
	sctx := core.WithWorkspace(tctx(t), tenant.ID)
	created, err := newSvc(kv).CreateEnvGroup(sctx, CreateEnvGroupRequest{
		Name:        "shared-real",
		EnvVars:     []CreateEnvVarInput{{Key: "TOKEN", Value: "secret-val"}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "pem-body"}},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Barrier inside real OpenBao /env read guarantees POST link's committedRevealed
	// and concurrent GET /v1/env-groups/{id} simultaneously hold Postgres shared advisory locks.
	barrier := newTwoPartyBarrier()
	barrierKV := &realKVGetBarrier{SecretKV: kv, barrier: barrier}
	type restRes struct {
		code int
		body []byte
	}
	postCh, getCh := make(chan restRes, 1), make(chan restRes, 1)
	go func() {
		defer barrier.abort()
		rec := serveRESTContext(sctx, newSvc(barrierKV), http.MethodPost, "/v1/env-groups/"+created.ID+"/services/web", "")
		postCh <- restRes{code: rec.Code, body: rec.Body.Bytes()}
	}()
	go func() {
		defer barrier.abort()
		rec := serveRESTContext(sctx, newSvc(barrierKV), http.MethodGet, "/v1/env-groups/"+created.ID, "")
		getCh <- restRes{code: rec.Code, body: rec.Body.Bytes()}
	}()
	postRes, getRes := <-postCh, <-getCh
	postLinks, err := checkRevealedRESTGroup(postRes.code, postRes.body, "secret-val", "pem-body")
	if err != nil {
		t.Fatalf("real POST link (arrivals=%d, get=%d %s): %v", barrier.arrived.Load(), getRes.code, getRes.body, err)
	}
	if len(postLinks) != 1 || postLinks[0].ID != "web" {
		t.Fatalf("real POST link serviceLinks = %+v, want [web]", postLinks)
	}
	if _, err := checkRevealedRESTGroup(getRes.code, getRes.body, "secret-val", "pem-body"); err != nil {
		t.Fatalf("real GET group (arrivals=%d): %v", barrier.arrived.Load(), err)
	}
	if got := barrier.arrived.Load(); got != 2 {
		t.Fatalf("real OpenBao /env read arrivals = %d, want 2", got)
	}

	// A writer waits while a real Postgres shared read holds the advisory lock.
	entered, release := make(chan struct{}), make(chan struct{})
	releaseOnce := sync.OnceFunc(func() { close(release) })
	defer releaseOnce()
	readDone := make(chan error, 1)
	go func() {
		readDone <- pg.WithEnvGroupContentReadLock(sctx, created.ID, func(context.Context) error {
			close(entered)
			<-release
			return nil
		})
	}()
	<-entered
	var released atomic.Bool
	time.AfterFunc(300*time.Millisecond, func() {
		released.Store(true)
		releaseOnce()
	})
	if _, err := newSvc(kv).SetEnvGroupVar(sctx, created.ID, "TOKEN", "waited"); err != nil || !released.Load() {
		t.Fatalf("write during a real shared read = %v (read released: %v), want it saved after the read", err, released.Load())
	}
	if err := <-readDone; err != nil {
		t.Fatalf("real shared read lock = %v", err)
	}
}

// w34-routine/601 against Postgres's own refusal of a held lock: 20 writes at
// once that each name their own variable, then file, and the calls that start
// among them.
func TestCallsAtOnceOfOneGroupAgainstRealOpenBaoAndPostgres(t *testing.T) {
	kv, pg := realStores(t)
	ctx := context.Background()
	tenant, err := pg.CreateTenant(ctx, "envgroups-parallel-"+time.Now().Format("150405.000000000"), store.PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.DeleteTenant(context.Background(), tenant.ID) })
	base := &core.Base{Namespace: "default", Workspace: coretest.Workspaces{tenant.ID}}
	web := ownedApp("web", tenant.ID)
	web.Namespace = base.AppNamespace(tenant.ID)
	base.Client = fakeClient(web)
	svc := &Service{Base: base, Store: kv, Groups: pg}
	sctx := core.WithWorkspace(tctx(t), tenant.ID)
	g, err := svc.CreateEnvGroup(sctx, CreateEnvGroupRequest{Name: "parallel", EnvVars: []CreateEnvVarInput{{Key: "KEPT", Value: "kept"}}})
	if err != nil {
		t.Fatal(err)
	}
	// What waits here is how many saves are made one after another, not how
	// long one takes: on a loaded machine 20 pass the wait a caller gets, which
	// overlapping_calls_test.go pins.
	limit := contentLockWait
	contentLockWait = 5 * time.Minute
	t.Cleanup(func() { contentLockWait = limit })
	const writers = 20
	for kind, set := range map[string]func(name string) error{
		"variable": func(name string) error {
			_, err := svc.SetEnvGroupVar(sctx, g.ID, name, "saved")
			return err
		},
		"file": func(name string) error {
			_, err := svc.SetEnvGroupFile(sctx, g.ID, name, "saved")
			return err
		},
	} {
		calls := []func() error{
			func() error {
				v, err := svc.GetEnvGroupVar(sctx, g.ID, "KEPT")
				if err == nil && v.Value != "kept" {
					err = fmt.Errorf("revealed %q", v.Value)
				}
				return err
			},
			func() error {
				_, err := svc.LinkService(sctx, g.ID, "web", DeployModeNoDeploy)
				return err
			},
			func() error {
				owed, err := GroupWritesOwed(svc)(sctx, "parallel", map[string]string{"KEPT": "kept"}, nil)
				if owed {
					err = errors.New("the plan owes a variable the group holds")
				}
				return err
			},
		}
		for i := range writers {
			calls = append(calls, func() error { return set(fmt.Sprintf("NAME_%02d", i)) })
		}
		errs := make([]error, len(calls))
		var wg sync.WaitGroup
		for i, call := range calls {
			wg.Go(func() { errs[i] = call() })
		}
		wg.Wait()
		if err := errors.Join(errs...); err != nil {
			t.Fatalf("%s: a call was refused:\n%v", kind, err)
		}
	}
	row, err := pg.GetEnvGroup(ctx, g.ID)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := svc.readGroupContents(sctx, row)
	if err != nil || len(contents.env) != writers+1 || len(contents.files) != writers ||
		!slices.Equal(row.EnvKeys, core.SortedKeys(contents.env)) || !slices.Equal(row.FileNames, core.SortedKeys(contents.files)) {
		t.Fatalf("stored %v, %v; row lists %v and %v, want %d variables and %d files", contents, err, row.EnvKeys, row.FileNames, writers+1, writers)
	}
	if !slices.Equal(row.ServiceLinks, []string{"web"}) {
		t.Fatalf("links = %v, want [web]", row.ServiceLinks)
	}
}
