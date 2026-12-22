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

package projects

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestAMissingIDIsAuthorizedBeforeItsNotFound pins what a project, view or
// environment id that resolves to no row answers: a caller without the verb's
// relation in the workspace they act in is refused with one denied row naming
// the verb, and a caller who holds it reads the not-found and leaves no row.
func TestAMissingIDIsAuthorizedBeforeItsNotFound(t *testing.T) {
	const prj, svs, evm = "prj-00000000000000000000", "svs-00000000000000000000", "evm-00000000000000000000"
	type call func(ctx context.Context, s *Service) error
	verbs := []struct {
		name  string
		write bool
		call  call
	}{
		{"projects.Get", false, func(ctx context.Context, s *Service) error { _, err := s.Get(ctx, prj); return err }},
		{"projects.Rename", true, func(ctx context.Context, s *Service) error { _, err := s.Rename(ctx, prj, "renamed"); return err }},
		{"projects.Delete", true, func(ctx context.Context, s *Service) error { return s.Delete(ctx, prj) }},
		{"projects.DeleteIfEmpty", true, func(ctx context.Context, s *Service) error { return s.DeleteIfEmpty(ctx, prj) }},
		{"projects.SetServices", true, func(ctx context.Context, s *Service) error { _, err := s.SetServices(ctx, prj, nil); return err }},
		{"projects.SetDatabases", true, func(ctx context.Context, s *Service) error { _, err := s.SetDatabases(ctx, prj, nil); return err }},
		{"projects.SetKeyValues", true, func(ctx context.Context, s *Service) error { _, err := s.SetKeyValues(ctx, prj, nil); return err }},
		{"projects.SavedSearches", false, func(ctx context.Context, s *Service) error { _, err := s.SavedSearches(ctx, prj, ""); return err }},
		{"projects.SavedSearch", false, func(ctx context.Context, s *Service) error { _, err := s.SavedSearch(ctx, svs); return err }},
		{"projects.CreateSavedSearch", true, func(ctx context.Context, s *Service) error {
			_, err := s.CreateSavedSearch(ctx, prj, savedsearch.TypeApplicationLogs, "view", nil)
			return err
		}},
		{"projects.UpdateSavedSearch", true, func(ctx context.Context, s *Service) error {
			_, err := s.UpdateSavedSearch(ctx, svs, SavedSearchEdit{})
			return err
		}},
		{"projects.DuplicateSavedSearch", true, func(ctx context.Context, s *Service) error { _, err := s.DuplicateSavedSearch(ctx, svs); return err }},
		{"projects.DeleteSavedSearch", true, func(ctx context.Context, s *Service) error { return s.DeleteSavedSearch(ctx, svs) }},
		{"projects.ProjectScopeResources", false, func(ctx context.Context, s *Service) error {
			_, _, err := s.ProjectScopeResources(ctx, "", evm)
			return err
		}},
		{"projects.ProjectScopeResources", false, func(ctx context.Context, s *Service) error {
			_, _, err := s.ProjectScopeResources(ctx, prj, evm)
			return err
		}},
	}
	wired := func() ProjectStore {
		return &scopeGetterStore{viewStore: newViewStore(ownProject), envs: map[string]store.Environment{}}
	}
	member := ctxAs("member")

	for _, tc := range []struct {
		name     string
		authz    core.Checker
		store    ProjectStore
		ctx      context.Context
		read     error // what a read verb answers
		write    error // what a write verb answers
		resource string
	}{
		{"no access", denyObjectChecker(core.WorkspaceObject("tea-own")), wired(), member, core.ErrForbidden, core.ErrForbidden, "tea-own"},
		{"viewer", viewerChecker{}, wired(), member, core.ErrNotFound, core.ErrForbidden, "tea-own"},
		{"editor", allowChecker{}, wired(), member, core.ErrNotFound, core.ErrNotFound, ""},
		{"editor naming their workspace", allowChecker{}, wired(), core.WithWorkspace(member, "tea-own"), core.ErrNotFound, core.ErrNotFound, ""},
		{"naming a workspace they are not in", allowChecker{}, wired(), core.WithWorkspace(member, "tea-other"), core.ErrForbidden, core.ErrForbidden, "tea-other"},
		{"no access, no store", denyObjectChecker(core.WorkspaceObject("tea-own")), nil, member, core.ErrForbidden, core.ErrForbidden, "tea-own"},
		{"editor, no store", allowChecker{}, nil, member, core.ErrUnavailable, core.ErrUnavailable, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, v := range verbs {
				sink := &recordingSink{}
				svc := &Service{Base: &core.Base{Authz: tc.authz, Audit: sink, Workspace: coretest.Workspaces{"tea-own"}}, Store: tc.store}
				want := tc.read
				if v.write {
					want = tc.write
				}
				if err := v.call(tc.ctx, svc); !errors.Is(err, want) {
					t.Errorf("%s = %v, want %v", v.name, err, want)
				}
				if !errors.Is(want, core.ErrForbidden) {
					if len(sink.events) != 0 {
						t.Errorf("%s audit = %+v, want no row: nothing was refused or changed", v.name, sink.events)
					}
					continue
				}
				if len(sink.events) != 1 || sink.events[0].Outcome != core.AuditDenied || sink.events[0].Verb != v.name ||
					sink.events[0].Resource != core.WorkspaceObject(tc.resource) {
					t.Errorf("%s audit = %+v, want one denied row on %s", v.name, sink.events, tc.resource)
				}
			}
		})
	}
}

// A lookup that fails for another reason is not a missing id: it is returned
// as it is, never as a refusal or a not-found.
func TestAFailedProjectLookupIsNotAMissingID(t *testing.T) {
	outage := errors.New("connection refused")
	svc := &Service{Base: &core.Base{Authz: denyObjectChecker(core.DefaultWorkspace)}, Store: failingProjectStore{err: outage}}
	if _, err := svc.Get(ctxAs("member"), "prj-any"); !errors.Is(err, outage) {
		t.Fatalf("Get = %v, want the store's own failure", err)
	}
}

type failingProjectStore struct {
	ProjectStore
	err error
}

func (f failingProjectStore) GetProject(context.Context, string) (store.Project, error) {
	return store.Project{}, f.err
}
