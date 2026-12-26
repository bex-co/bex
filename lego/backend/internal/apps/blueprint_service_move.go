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
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A sync that moves a service writes where it is in two places: its App, whose
// labels are its network identity, in the one write that gives it the settings
// the file declares there, and its row, which every protected-environment check
// reads. The two are written so that the checks are never those of the less
// protected of the two environments: the row follows the App, except into a
// protected environment, where it goes first (moveStackService). A mark on the
// App (core.MarkServiceMove) keeps the projector from bringing it to the row
// without the settings.

// stackServiceMove is a service's move between the App write that makes it and
// the row write that follows.
type stackServiceMove struct {
	managed    bool // it has a row
	assignment core.EnvironmentAssignment
	exit       core.EnvironmentExitGuard
	labels     *core.ServiceMove // the move of a service with no row
}

// stampStackServiceMove puts existing in assignment's environment, for the
// caller's App write: its labels, its inbound-IP layer and, until its row
// follows, the mark of the move. It vets the environment the service leaves.
func (s *Service) stampStackServiceMove(ctx context.Context, existing *appv1alpha1.App, assignment core.EnvironmentAssignment) (*stackServiceMove, error) {
	fromProject, fromEnvironment := existing.Labels[core.LabelProject], existing.Labels[core.LabelEnvironment]
	move := &stackServiceMove{managed: managedAppID(existing) != "", assignment: assignment}
	if move.managed {
		if _, ok := s.Store.(EnvironmentAssigner); !ok {
			return nil, core.ErrWorkspacesUnavailable
		}
		var err error
		if fromEnvironment, err = s.storedEnvironment(ctx, existing); err != nil {
			return nil, err
		}
	}
	var err error
	if move.exit, err = s.stackServiceExit(ctx, existing); err != nil {
		return nil, err
	}
	if err := move.exit(leftEnvironment(fromEnvironment, assignment.ID)...); err != nil {
		if move.managed {
			err = fmt.Errorf("assigning Blueprint environment: %w", err)
		}
		return nil, err
	}
	// Leaving an environment sheds its isolation and its inbound-IP layer
	// (w4/m28), also for one without them.
	delete(existing.Labels, core.LabelProject)
	delete(existing.Labels, core.LabelEnvironment)
	delete(existing.Labels, core.LabelNetworkIsolation)
	existing.Spec.EnvironmentIPAllowList = nil
	stampEnvironmentMembership(existing, assignment)
	if move.managed {
		core.MarkServiceMove(existing, fromEnvironment, assignment.ID)
	} else {
		move.labels = placementMove(fromProject, fromEnvironment, assignment.ProjectID, assignment.ID)
	}
	return move, nil
}

// stackServiceExit is the guard of a's move out of its environment.
func (s *Service) stackServiceExit(ctx context.Context, a *appv1alpha1.App) (core.EnvironmentExitGuard, error) {
	exit, err := s.ExitGuards.Load(ctx, s.resolveTenantID(ctx))
	if err != nil {
		return nil, err
	}
	return s.linkedEnvGroupHold(ctx, a, exit)
}

// finishStackServiceMove brings the row to where app, as written, is, and
// records the move as the REST move records it (w9/093): service_moved, once,
// by the apply's own actor. A change of network isolation alone moves nothing.
func (s *Service) finishStackServiceMove(ctx context.Context, app *appv1alpha1.App, move *stackServiceMove) error {
	if !move.managed {
		if move.labels != nil {
			s.RecordServiceMoved(ctx, core.AuditVerbEnvironmentServiceMoved, app, *move.labels)
		}
		return nil
	}
	return s.moveServiceRow(ctx, app, move.assignment.ProjectID, move.assignment.ID, move.exit)
}

// moveServiceRow places app's row, and records the move it makes. The store
// vets the environment the row leaves with exit (w4/m232).
func (s *Service) moveServiceRow(ctx context.Context, app *appv1alpha1.App, projectID, environmentID string, exit core.EnvironmentExitGuard) error {
	rows, ok := s.Store.(EnvironmentAssigner)
	if !ok {
		return core.ErrWorkspacesUnavailable
	}
	move, err := rows.SetAppEnvironment(ctx, managedAppID(app), projectID, environmentID, exit)
	if err != nil {
		return fmt.Errorf("assigning Blueprint environment: %w", err)
	}
	if move != nil {
		s.RecordServiceMoved(ctx, core.AuditVerbEnvironmentServiceMoved, app, *move)
	}
	return nil
}

// moveStackService runs write, the sync's whole update of the existing service
// svc declares: its store's variables, its group links and its App. listed is
// its App, nil for one the sync creates.
//
// A service that enters a protected environment from one that is not has its
// row there first, since what write gives it is that environment's. When write
// fails before the App is there, the service is left as it was: the groups the
// sync linked it to are unlinked, and its row goes back. What cannot be undone
// leaves the row in the protected environment, for the next sync to finish.
func (s *Service) moveStackService(ctx context.Context, svc parsedService, listed *appv1alpha1.App, assignment core.EnvironmentAssignment, write func() error) error {
	if listed == nil || !svc.req.EnvironmentSpecified {
		return write()
	}
	app, err := s.currentStackService(ctx, listed)
	if err != nil {
		return err
	}
	if app == nil || managedAppID(app) == "" || app.Labels[core.LabelEnvironment] == assignment.ID {
		return write()
	}
	joins, err := s.groupsToJoin(ctx, app, svc.groupLinks)
	if err != nil {
		return err
	}
	enters, err := s.entersProtection(ctx, app, assignment)
	if err != nil {
		return err
	}
	from, err := s.storedEnvironment(ctx, app)
	if err != nil {
		return err
	}
	if enters {
		err = s.enterEnvironmentFirst(ctx, app, from, assignment)
	}
	if err == nil {
		err = write()
	}
	if err == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stackServiceUndoTime)
	defer cancel()
	undo := s.unlinkStackGroups(ctx, svc.req.Name, app, assignment, joins, err)
	if undo == nil && enters {
		undo = s.returnServiceRow(ctx, app, from, assignment)
	}
	logServiceNotBack(app, undo)
	return err
}

// logServiceNotBack logs why undo, taking back app's refused move, left it.
func logServiceNotBack(app *appv1alpha1.App, undo error) {
	if undo != nil && !errors.Is(undo, errStackServiceMoved) {
		log.Printf("blueprint: service %s is not back where it was before its refused move, which the next sync finishes: %v", app.Name, undo)
	}
}

// enteringService is an existing service that a sync takes into a protected
// environment from one that is not, with its row where it was so far.
type enteringService struct {
	app        *appv1alpha1.App
	from       string
	assignment core.EnvironmentAssignment
	placed     bool // its row is in the new environment
}

// stackServicesEntering are the services of st that enter a protected
// environment, for the groups whose variables they run with (stackGroupEntry).
func (s *Service) stackServicesEntering(ctx context.Context, st parsedStack, assignments map[string]core.EnvironmentAssignment, snap *workspaceSnapshot) ([]*enteringService, error) {
	services, err := snap.services(ctx)
	if err != nil {
		return nil, err
	}
	var entering []*enteringService
	for _, svc := range st.services {
		listed, assignment := services[svc.req.Name], assignments[svc.grouping]
		if listed == nil || assignment.ID == "" || listed.Labels[core.LabelEnvironment] == assignment.ID {
			continue
		}
		app, err := s.currentStackService(ctx, listed)
		if err != nil {
			return nil, err
		}
		if app == nil || managedAppID(app) == "" || app.Labels[core.LabelEnvironment] == assignment.ID {
			continue
		}
		if enters, err := s.entersProtection(ctx, app, assignment); err != nil {
			return nil, err
		} else if !enters {
			continue
		}
		from, err := s.storedEnvironment(ctx, app)
		if err != nil {
			return nil, err
		}
		entering = append(entering, &enteringService{app: app, from: from, assignment: assignment})
	}
	return entering, nil
}

// stackGroupEntry is what the sync places before it writes g's variables. A
// linked service runs with them, so they are those of every environment g or
// its services are in: where the sync takes one of these into a protected
// environment, its row goes there first, as it does before the service's own
// settings are written (moveStackService). The group follows its services, or
// goes first when none holds it. held is what the group is held for meanwhile.
func (s *Service) stackGroupEntry(ctx context.Context, g parsedEnvGroup, assignments map[string]core.EnvironmentAssignment, entering []*enteringService, held heldGroups) (*core.EnvGroupEntry, error) {
	entry := core.EnvGroupEntry{Hold: held.hold(g.name)}
	if g.grouping != "" {
		target := assignments[g.grouping].ID
		protected, err := core.EnvironmentProtected(ctx, s.environmentProtectionStore(), target)
		if err != nil {
			return nil, err
		}
		if protected {
			entry.EnvironmentID = target
		}
	}
	if len(entering) > 0 {
		entry.Services = func(ctx context.Context) (func(), error) {
			return s.enterGroupServices(ctx, g.name, entering)
		}
	}
	return &entry, nil
}

// enterGroupServices moves the rows of the services among entering that link
// group ahead of their Apps. A service whose write is refused later stays there
// for the next sync, since the group has the new variables by then.
func (s *Service) enterGroupServices(ctx context.Context, group string, entering []*enteringService) (leave func(), err error) {
	var placed []*enteringService
	leave = func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stackServiceUndoTime)
		defer cancel()
		for _, e := range placed {
			undo := requireDeployAuthority(ctx, s)
			if undo == nil {
				undo = s.returnServiceRow(ctx, e.app, e.from, e.assignment)
			}
			logServiceNotBack(e.app, undo)
			e.placed = undo != nil
		}
	}
	place := func(e *enteringService) error {
		linked, err := s.EnvGroups.LinkedGroupNames(ctx, e.app)
		if err != nil || !slices.Contains(linked, group) {
			return err
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return err
		}
		placed, e.placed = append(placed, e), true
		return s.enterEnvironmentFirst(ctx, e.app, e.from, e.assignment)
	}
	for _, e := range entering {
		if e.placed {
			continue
		}
		if err := place(e); err != nil {
			leave()
			return nil, err
		}
	}
	return leave, nil
}

// stackServiceUndoTime bounds taking back a move whose write failed, also when
// the sync itself has ended.
const stackServiceUndoTime = 30 * time.Second

// errStackServiceMoved says the service is where the sync moves it, so there is
// nothing to take back.
var errStackServiceMoved = errors.New("the service has moved")

// unlinkStackGroups takes back the links to joins that a failed write of app,
// declared as name, made for the release it did not stamp. It fails, and so
// keeps the row where it is, when the App is in its new environment already, or
// when variables of that environment stay in the service's store.
func (s *Service) unlinkStackGroups(ctx context.Context, name string, app *appv1alpha1.App, assignment core.EnvironmentAssignment, joins []string, cause error) error {
	if err := requireDeployAuthority(ctx, s); err != nil {
		return err
	}
	if err := core.RereadApp(ctx, s.Client, app); err != nil {
		return err
	}
	if app.Labels[core.LabelEnvironment] == assignment.ID {
		return errStackServiceMoved
	}
	if core.VariablesKept(cause) {
		return cause
	}
	verbCtx, ref := stackServiceTarget(ctx, app)
	for _, group := range joins {
		if err := s.EnvGroups.UnlinkEnvGroup(verbCtx, group, ref); err != nil {
			return fmt.Errorf("unlinking env group %q from %q: %w", group, name, err)
		}
	}
	return nil
}

// returnServiceRow takes app's row back to the environment from, and to the
// project its labels still name, unless another call has moved it on.
func (s *Service) returnServiceRow(ctx context.Context, app *appv1alpha1.App, from string, assignment core.EnvironmentAssignment) error {
	at, err := s.storedEnvironment(ctx, app)
	if err != nil {
		return err
	}
	still := func(environments ...string) error {
		for _, id := range environments {
			if id != assignment.ID {
				return errStackServiceMoved
			}
		}
		return nil
	}
	switch at {
	case assignment.ID:
		if err := s.moveServiceRow(ctx, app, app.Labels[core.LabelProject], from, still); err != nil {
			return err
		}
	case from: // its own move was refused
	default:
		return errStackServiceMoved
	}
	_, err = s.patchUntracked(ctx, app, func(a *appv1alpha1.App) { core.EndServiceMove(a) })
	return err
}

// entersProtection reports whether app's move to assignment takes it from an
// environment that is not protected into one that is.
func (s *Service) entersProtection(ctx context.Context, app *appv1alpha1.App, assignment core.EnvironmentAssignment) (bool, error) {
	protected, err := core.EnvironmentProtected(ctx, s.environmentProtectionStore(), assignment.ID)
	if err != nil || !protected {
		return false, err
	}
	// Not the answer of an earlier step of the sync, which may have moved it.
	already, err := s.appProtected(core.WithRequestMemo(ctx), app)
	return !already, err
}

// enterEnvironmentFirst moves app's row to assignment's environment ahead of its
// App, which it marks first.
func (s *Service) enterEnvironmentFirst(ctx context.Context, app *appv1alpha1.App, from string, assignment core.EnvironmentAssignment) error {
	exit, err := s.stackServiceExit(ctx, app)
	if err != nil {
		return err
	}
	if _, err := s.patchUntracked(ctx, app, func(a *appv1alpha1.App) { core.MarkServiceMove(a, from, assignment.ID) }); err != nil {
		return err
	}
	return s.moveServiceRow(ctx, app, assignment.ProjectID, assignment.ID, exit)
}
