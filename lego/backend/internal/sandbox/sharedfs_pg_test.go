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
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w6/m888 t003, against the real control-plane Postgres: concurrent creates
// of one name through the REST route, as the pinned CLI sends them, all
// answer the same filesystem, exactly one of them 201 and the rest 200, and
// the list then holds that one filesystem.
func TestSharedFilesystemConcurrentCreatesReturnOneIDPG(t *testing.T) {
	st := openGroupsPG(t)
	stamp := time.Now().UnixNano()
	tenant, err := st.CreateWorkspace(context.Background(), fmt.Sprintf("sfs-rest-%d", stamp), store.PlanHobby, fmt.Sprintf("sfs-rest-owner-%d", stamp))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	svc := refusingUpstream(t)
	svc.Base = &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": tenant.ID}}
	svc.SharedFilesystems = st
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	const callers = 12
	body := fmt.Sprintf(`{"ownerId":%q,"name":"agent-data"}`, tenant.ID)
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		codes = map[int]int{}
		seen  = map[string]bool{}
	)
	start := make(chan struct{})
	for range callers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/shared-filesystems", strings.NewReader(body)).WithContext(callerCtx()))
			var fs SharedFilesystem
			_ = json.Unmarshal(rec.Body.Bytes(), &fs)
			mu.Lock()
			defer mu.Unlock()
			codes[rec.Code]++
			seen[fs.ID] = true
		}()
	}
	close(start)
	wg.Wait()
	if codes[http.StatusCreated] != 1 || codes[http.StatusOK] != callers-1 || len(seen) != 1 {
		t.Fatalf("%d concurrent creates answered %v with ids %v, want one 201, the rest 200, one id", callers, codes, seen)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/shared-filesystems?ownerId="+tenant.ID, nil).WithContext(callerCtx()))
	var listed []SharedFilesystem
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil || rec.Code != http.StatusOK || len(listed) != 1 || !seen[listed[0].ID] {
		t.Fatalf("list = %d %s, want the one filesystem", rec.Code, rec.Body)
	}
}
