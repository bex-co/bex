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

// blueprint_live_copy.go (w4/m742): a fromService.envVarKey copy whose value
// the file does not give (generatedCopy.live) takes the value its source runs
// with. Render's spec lets the source be any existing workspace service, and
// a sibling's variable may come from a linked group or have been set outside
// the file. The source's own variables win, then its linked groups, the most
// recently created first (ADR013 § Precedence). Every read is the reveal it
// is: services.env.view and the service's own sensitive and
// protected-environment checks (secrets.envVarValue), and
// envgroups.values.view and the group's (EnvGroupApplier.GroupEnvValue).

import (
	"context"
	"fmt"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/types/renderenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// liveCopyRead is what a live copy's sources hold for its variable.
type liveCopyRead struct {
	value string
	// found: a source has the variable, and value is it unless pending.
	found bool
	// pending: the variable is a group's generated value this apply mints.
	pending bool
	// unknown: a lenient check could not read a source, so the apply decides.
	unknown bool
	// group is the existing env group that gives value, "" when the source's
	// own settings or the file do.
	group string
}

// liveCopyProblems refuses, before any write, each live copy whose source the
// file does not declare and the workspace does not hold, or holds as another
// type, and each whose variable none of the source's sources hold. strict
// (the apply) propagates a refused or failed read; validation leaves it to
// the apply, so a viewer's validate is neither refused nor told what the
// variables are.
func (s *Service) liveCopyProblems(ctx context.Context, st parsedStack, apps map[string]*appv1alpha1.App, strict bool) (blueprintResourceErrors, error) {
	var groupIDs map[string]string
	var problems blueprintResourceErrors
	for _, consumer := range st.services {
		for _, c := range consumer.generatedCopies {
			if !c.live {
				continue
			}
			if groupIDs == nil {
				ids, err := s.liveCopyGroupIDs(ctx)
				if err != nil && strict {
					return nil, err
				}
				groupIDs = ids
				if groupIDs == nil {
					groupIDs = map[string]string{}
				}
			}
			refuse := func(err error) {
				problems = append(problems, blueprintResourceError{kind: BlueprintResourceService, name: consumer.req.Name, err: atEnvEntry(c.index, err)})
			}
			if _, declared := parsedBlueprintService(st, c.source); !declared {
				app := apps[c.source]
				if app == nil {
					refuse(fmt.Errorf("%w: service %q: fromService references unknown service %q (declare it under services: or create it in this workspace first)", core.ErrBadRequest, consumer.req.Name, c.source))
					continue
				}
				if err := serviceRefTypeError(consumer.req.Name, c.key, c.refType, c.source, effectiveType(app.Spec.Type)); err != nil {
					refuse(err)
					continue
				}
			}
			read, err := s.readLiveCopy(ctx, st, c, apps, groupIDs, strict)
			if err != nil {
				return nil, err
			}
			if !read.found && !read.unknown {
				refuse(missingLiveCopyError(consumer.req.Name, c))
			}
		}
	}
	return problems, nil
}

func missingLiveCopyError(consumer string, c generatedCopy) error {
	if renderenv.ExcludedFromBlueprintReferences(c.sourceKey) {
		return excludedRefError(consumer, c.key, c.source, c.sourceKey)
	}
	return envRefError(consumer, c.key, fmt.Errorf("fromService.envVarKey references env %q on service %q, which has no such variable", c.sourceKey, c.source))
}

// requireReadableCopies refuses, before any write, an apply that copies a
// variable of an existing service (fromService.envVarKey) for a scoped API key
// without services.env.view, whether the file declares the variable or the
// service's own settings hold it: the copy reads what the service runs with
// (secrets.envVarValue asks again as it does). A service the apply creates has
// only the variables the apply gives it, so a new stack that shares a generated
// value needs no read. It then makes each live copy's reads, whose own checks
// may refuse the caller, so that a refused create leaves no Blueprint and a
// refused sync no stored file.
func (s *Service) requireReadableCopies(ctx context.Context, st parsedStack, snap *workspaceSnapshot) error {
	if !slices.ContainsFunc(st.services, func(svc parsedService) bool { return len(svc.generatedCopies) > 0 }) {
		return nil
	}
	services, err := snap.services(ctx)
	if err != nil {
		return err
	}
	existing := func(c generatedCopy) bool { return services[c.source] != nil }
	if slices.ContainsFunc(st.services, func(svc parsedService) bool { return slices.ContainsFunc(svc.generatedCopies, existing) }) {
		if err := s.RequireKeyGrant(ctx, core.KeyServicesEnv); err != nil {
			return err
		}
	}
	// What a copy lacks (its problems) is deployParsedStack's to refuse.
	_, err = s.liveCopyProblems(ctx, st, services, true)
	return err
}

// requireCopyDeployGrant refuses, before any write, an apply that copies a value
// into an existing service for a scoped API key without deploys.run: storing the
// value deploys the service, so the write asks for it (secrets.WriteEnvCopies).
// Like the write, it asks nothing for a copy without a value, of a sync:false
// variable nobody has answered. A service the apply creates takes its copies
// with its first write, which asks for no more. Services go in the order they
// take their copies (applyStackServices), so the refusal names the same one.
func (s *Service) requireCopyDeployGrant(ctx context.Context, st parsedStack, services map[string]*appv1alpha1.App) error {
	if granted, err := s.KeyGrantAllows(ctx, core.KeyDeploysRun); err != nil || granted {
		return err
	}
	for _, svc := range referencedFirst(st.services, nil) {
		if services[svc.req.Name] == nil {
			continue
		}
		for _, c := range svc.generatedCopies {
			written, err := s.copyHasValue(ctx, st, c, services[c.source])
			if err != nil {
				return err
			}
			if written {
				return fmt.Errorf("copying values into %q: %w", svc.req.Name, core.NewKeyPermissionDeniedError([]core.KeyAction{core.KeyDeploysRun}))
			}
		}
	}
	return nil
}

// copyHasValue reports whether the apply has a value for c, whose source is the
// existing service source, nil for one it creates.
func (s *Service) copyHasValue(ctx context.Context, st parsedStack, c generatedCopy, source *appv1alpha1.App) (bool, error) {
	if c.live || !c.optional {
		return true, nil // without one the apply is refused
	}
	if svc, declared := parsedBlueprintService(st, c.source); declared {
		if _, answered := svc.seedLiterals[c.sourceKey]; answered {
			return true, nil
		}
	}
	if source == nil {
		return false, nil
	}
	_, held, err := s.ownCopyValue(ctx, source, c)
	return held, err
}

// ownCopyValue is c's variable as source, an existing service, sets it itself
// (its env store and spec, references resolved), and whether it does.
func (s *Service) ownCopyValue(ctx context.Context, source *appv1alpha1.App, c generatedCopy) (string, bool, error) {
	sourceCtx, ref := stackServiceTarget(ctx, source)
	values, err := s.EnvCopier.CopiedEnvValues(sourceCtx, []core.EnvVarCopy{{From: ref, FromKey: c.sourceKey, ToKey: c.key, Optional: true}})
	value, held := values[c.key]
	return value, held, err
}

// copiesLive reports whether a service copies what a source runs with.
func (st parsedStack) copiesLive() bool {
	for _, svc := range st.services {
		if slices.ContainsFunc(svc.generatedCopies, func(c generatedCopy) bool { return c.live }) {
			return true
		}
	}
	return false
}

// undeclaredCopies is each variable svc copies from a service of apps the file
// does not declare, as copyUse spells it, sorted.
func (st parsedStack) undeclaredCopies(svc parsedService, apps map[string]*appv1alpha1.App) []string {
	var uses []string
	for _, c := range svc.generatedCopies {
		if _, declared := parsedBlueprintService(st, c.source); declared || apps[c.source] == nil {
			continue
		}
		uses = append(uses, copyUse(apps[c.source], c.sourceKey))
	}
	slices.Sort(uses)
	return slices.Compact(uses)
}

// liveCopyGroupIDs is the workspace's env groups by name, nil when there is
// no group store.
func (s *Service) liveCopyGroupIDs(ctx context.Context) (map[string]string, error) {
	if s.EnvGroups == nil {
		return nil, nil
	}
	return s.EnvGroups.GroupIDsByName(ctx)
}

// liveCopyValues reads consumer's live copies among copies, keyed by the
// consumer's key, once every group the apply writes exists (groupIDs is read
// after them). apps is the workspace before the apply: a source the apply
// creates has no variables of its own beyond those the file gives it.
func (s *Service) liveCopyValues(ctx context.Context, st parsedStack, consumer string, copies []generatedCopy, apps map[string]*appv1alpha1.App, groupIDs map[string]string) (map[string]string, error) {
	var values map[string]string
	for _, c := range copies {
		if !c.live {
			continue
		}
		if err := requireDeployAuthority(ctx, s); err != nil {
			return nil, err
		}
		read, err := s.readLiveCopy(ctx, st, c, apps, groupIDs, true)
		if err != nil {
			return nil, err
		}
		if !read.found || read.pending {
			return nil, missingLiveCopyError(consumer, c)
		}
		if values == nil {
			values = map[string]string{}
		}
		values[c.key] = read.value
	}
	return values, nil
}

// readLiveCopy reads c's variable from what its source runs with: an existing
// source's own variables (its env store and spec, references resolved), a
// sync:false value the apply seeds on it, then its linked groups, the most
// recently created first.
func (s *Service) readLiveCopy(ctx context.Context, st parsedStack, c generatedCopy, apps map[string]*appv1alpha1.App, groupIDs map[string]string, strict bool) (liveCopyRead, error) {
	var out liveCopyRead
	tolerate := func(err error) error {
		if err != nil && !strict {
			out.unknown = true
			return nil
		}
		return err
	}
	app := apps[c.source]
	if app != nil {
		if s.EnvCopier == nil {
			// With no store configured, only an explicit seed or group
			// below can make an excluded default a copyable setting.
			out.unknown = !renderenv.ExcludedFromBlueprintReferences(c.sourceKey)
		} else {
			value, held, err := s.ownCopyValue(ctx, app, c)
			if err := tolerate(err); err != nil {
				return liveCopyRead{}, err
			}
			if held {
				return liveCopyRead{value: value, found: true}, nil
			}
		}
	}
	// A sync:false value the file gives its source and its store does not
	// hold yet is seeded by this apply (seed-once), and the store projects
	// over the source's groups (w4/774).
	if svc, declared := parsedBlueprintService(st, c.source); declared {
		if value, seeded := svc.seedLiterals[c.sourceKey]; seeded {
			return liveCopyRead{value: value, found: true}, nil
		}
	}
	groups, err := s.liveCopyGroups(ctx, st, c.source, app, groupIDs)
	if err := tolerate(err); err != nil {
		return liveCopyRead{}, err
	}
	for _, name := range groups {
		decl, declared := parsedBlueprintEnvGroup(st, name)
		_, literal := decl.literals[c.sourceKey]
		inFile := declared && (literal || slices.Contains(decl.generates, c.sourceKey))
		if groupIDs[name] == "" {
			// A group this apply creates holds what the file gives it.
			if inFile {
				return liveCopyRead{value: decl.literals[c.sourceKey], found: true, pending: !literal}, nil
			}
			continue
		}
		if s.EnvGroups == nil {
			out.unknown = true
			continue
		}
		var value string
		var ok bool
		var err error
		if !strict {
			err = s.RequireKeyGrant(ctx, core.KeyEnvGroupsValues)
		}
		if err == nil {
			value, ok, err = s.EnvGroups.GroupEnvValue(ctx, name, c.sourceKey)
		}
		if err := tolerate(err); err != nil {
			return liveCopyRead{}, err
		}
		switch {
		case ok:
			return liveCopyRead{value: value, found: true, group: name}, nil
		case inFile:
			// A key the file adds to an existing group, written by this apply.
			return liveCopyRead{value: decl.literals[c.sourceKey], found: true, pending: !literal}, nil
		}
	}
	return out, nil
}

// liveCopyGroups is the groups source runs with once the apply is done, most
// recently created first, the order in which they win (ADR013 § Precedence,
// w4/m355): an existing source's current links and the links the file
// declares for it. A group this apply creates (no id yet: the pre-write
// check) is newer than every existing one, so an existing group it shadows
// is never read.
func (s *Service) liveCopyGroups(ctx context.Context, st parsedStack, source string, app *appv1alpha1.App, groupIDs map[string]string) ([]string, error) {
	var links []string
	if app != nil && s.EnvGroups != nil {
		current, err := s.EnvGroups.LinkedGroupNames(ctx, app)
		if err != nil {
			return nil, err
		}
		links = append(links, current...)
	}
	if svc, declared := parsedBlueprintService(st, source); declared {
		links = append(links, svc.groupLinks...)
	}
	slices.Sort(links)
	links = slices.Compact(links)
	slices.SortStableFunc(links, func(a, b string) int {
		idA, idB := groupIDs[a], groupIDs[b]
		switch {
		case idA == idB:
			return 0
		case idA == "":
			return -1
		case idB == "":
			return 1
		case idA > idB: // an xid sorts by its creation time
			return -1
		}
		return 1
	})
	return links, nil
}
