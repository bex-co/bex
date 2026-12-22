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

package agentsession

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

type upstreamFailureStore struct {
	session store.AgentSession
	turn    int
	status  int
}

func (s *upstreamFailureStore) GetAgentSession(_ context.Context, id string) (store.AgentSession, error) {
	if id != s.session.ID {
		return store.AgentSession{}, store.ErrNotFound
	}
	return s.session, nil
}

func (s *upstreamFailureStore) RecordAgentSessionModelFailure(_ context.Context, _ string, turn, status int) error {
	s.turn, s.status = turn, status
	return nil
}

func TestUpstreamFailureIsRecordedOnTheCurrentTurnOfTheReportingSandbox(t *testing.T) {
	report := ModelUpstreamFailureReport{SessionID: "ags-one", Workspace: "tea-a", PodName: "sbx-1-0", PodUID: "uid-one", Status: 503}
	for name, tc := range map[string]struct {
		change func(*ModelUpstreamFailureReport, *store.AgentSession)
		want   error
	}{
		"the live turn's sandbox":                     {func(*ModelUpstreamFailureReport, *store.AgentSession) {}, nil},
		"a sibling sandbox":                           {func(r *ModelUpstreamFailureReport, _ *store.AgentSession) { r.PodName = "sbx-9-0" }, ErrForbidden},
		"another workspace":                           {func(r *ModelUpstreamFailureReport, _ *store.AgentSession) { r.Workspace = "tea-b" }, ErrForbidden},
		"an unknown session":                          {func(r *ModelUpstreamFailureReport, _ *store.AgentSession) { r.SessionID = "ags-two" }, ErrForbidden},
		"a finished session":                          {func(_ *ModelUpstreamFailureReport, s *store.AgentSession) { s.Phase = "failed" }, ErrForbidden},
		"a status that is no failure of the provider": {func(r *ModelUpstreamFailureReport, _ *store.AgentSession) { r.Status = 400 }, ErrInvalidRequest},
	} {
		t.Run(name, func(t *testing.T) {
			st := &upstreamFailureStore{session: activeSession()}
			st.session.Turns = 3
			rep := report
			tc.change(&rep, &st.session)
			resp, err := (&ModelUpstreamFailureRecorder{Store: st}).Record(context.Background(), rep)
			if !errors.Is(err, tc.want) || resp.Acknowledged != (tc.want == nil) {
				t.Fatalf("resp = %+v err = %v, want %v", resp, err, tc.want)
			}
			if tc.want == nil && (st.turn != 3 || st.status != 503) {
				t.Fatalf("recorded turn %d status %d, want 3 and 503", st.turn, st.status)
			}
			if tc.want != nil && st.status != 0 {
				t.Fatalf("a refused report recorded status %d", st.status)
			}
		})
	}
}
