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

package apps

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/events"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// w37/028 on real Postgres: a dashboard (GraphQL) Resume of a service only a
// crash loop held reads as one suspender_removed, actor stuck_crashlooping and
// resumedByUser the user who resumed it, with no actor-user event beside it,
// on the feed's List and Get and on REST, which MCP's list_events and
// get_service_event render the same way (toRenderEvent). A service its user
// suspended too keeps the user's suspender_removed, and the crash loop's lift
// is the platform's beside it, naming no user (w37/m977).
func TestPGAResumeOfACrashLoopAloneIsThatHoldsLift(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	if err := store.Migrate(uri); err != nil {
		t.Fatal(err)
	}
	const actor, email = "id-ana", "ana@example.com"
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: actor, Method: "session"})
	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	st := store.NewPGStore(pool)
	ws, err := st.CreateWorkspace(ctx, "crash-resume-"+ids.New(ids.Owner), store.PlanHobby, actor)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM audit_events WHERE workspace_id = $1`, ws.ID)
		_ = st.DeleteTenant(context.Background(), ws.ID)
	})

	baseClient := fakeClient()
	svc := &Service{
		Base: &core.Base{
			Client:    baseClient,
			Namespace: "default",
			Workspace: fakeWorkspace{actor: ws.ID},
			Audit:     st,
		},
		Store:         st,
		EventFacts:    st,
		ActorEmails:   fakeEmails{actor: email},
		DomainTraffic: allowDomainTraffic{},
	}
	feed := &events.Service{Base: svc.Base, Store: st, Identities: fakeEmails{actor: email}}
	rest := http.NewServeMux()
	feed.RegisterREST(rest)

	for _, tc := range []struct {
		name string
		user bool
		// want is each suspender_removed as "actor resumedByUser", sorted.
		want []string
	}{
		{name: "crash-only", want: []string{core.SuspenderCrashLoop + " " + actor}},
		{name: "crash-and-user", user: true, want: []string{core.SuspenderCrashLoop + " ", "user " + actor}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view, err := svc.Create(ctx, CreateRequest{Name: tc.name, Image: "nginx:1"})
			if err != nil {
				t.Fatalf("create: %v", err)
			}
			a := getTenantApp(t, baseClient, ws.ID, tc.name)
			held := time.Now().UTC().Format(time.RFC3339)
			a.Spec.Suspended = true
			a.Annotations[core.AnnotCrashLoopSuspended] = held
			if tc.user {
				a.Annotations[core.AnnotUserSuspended] = held
			}
			if err := baseClient.Update(ctx, a); err != nil {
				t.Fatal(err)
			}
			if err := st.SetAppSuspended(ctx, a.Labels[store.LabelAppID], true); err != nil {
				t.Fatal(err)
			}

			if _, err := svc.Resume(ctx, view.ID); err != nil {
				t.Fatalf("resume: %v", err)
			}
			if got := getTenantApp(t, baseClient, ws.ID, tc.name); got.Spec.Suspended || len(core.AppSuspenders(got)) != 0 {
				t.Fatalf("after the resume: suspended %v by %v, want running", got.Spec.Suspended, core.AppSuspenders(got))
			}

			evs, err := feed.List(ctx, view.ID, events.Filter{Types: []string{events.TypeSuspenderRemoved}})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, ev := range evs {
				byID, err := feed.Get(ctx, ev.ID)
				if err != nil {
					t.Fatalf("Get(%s): %v", ev.ID, err)
				}
				if byID.Details.Actor != ev.Details.Actor || resumer(byID.Details.ResumedByUser) != resumer(ev.Details.ResumedByUser) {
					t.Errorf("Get(%s) = %q by %q, List read %q by %q", ev.ID, byID.Details.Actor, resumer(byID.Details.ResumedByUser),
						ev.Details.Actor, resumer(ev.Details.ResumedByUser))
				}
				if u := ev.Details.ResumedByUser; u != nil && u.Email != email {
					t.Errorf("resumedByUser = %+v, want %s's email", u, actor)
				}
				got = append(got, ev.Details.Actor+" "+resumer(ev.Details.ResumedByUser))
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("suspender_removed events = %q, want %q", got, tc.want)
			}

			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/services/"+view.ID+"/events?type=suspender_removed", nil)
			rec := httptest.NewRecorder()
			rest.ServeHTTP(rec, req)
			var page []struct {
				Event struct {
					Details struct {
						Actor         string `json:"actor"`
						ResumedByUser *struct {
							ID    string `json:"id"`
							Email string `json:"email"`
						} `json:"resumedByUser"`
					} `json:"details"`
				} `json:"event"`
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("REST list = %d %s", rec.Code, rec.Body)
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
				t.Fatalf("REST list %s: %v", rec.Body, err)
			}
			var restGot []string
			for _, item := range page {
				by := ""
				if u := item.Event.Details.ResumedByUser; u != nil {
					by = u.ID
				}
				restGot = append(restGot, item.Event.Details.Actor+" "+by)
			}
			slices.Sort(restGot)
			if !slices.Equal(restGot, tc.want) {
				t.Errorf("REST suspender_removed events = %q, want %q", restGot, tc.want)
			}
		})
	}
}

// resumer is u's id, "" for no user.
func resumer(u *core.UserRef) string {
	if u == nil {
		return ""
	}
	return u.ID
}
