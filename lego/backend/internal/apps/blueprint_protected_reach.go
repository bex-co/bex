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
	"fmt"
	"maps"
	"slices"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// requireStackReach refuses, before any write, a file that reaches further
// than whoever applies it may (docs/ADR032-environments.md § Blueprint syncs
// and protected environments).
//
// A member reads what the file wires, so the datastores it references and the
// services it copies variables from are theirs to read
// (requireReadableDatastoreRefs, requireReadableCopies) and the groups it links
// theirs to link (requireLinkableGroups), and putting a resource of a protected
// environment under a Blueprint takes an Admin, since every later push may
// then change it. So does the first copy of a variable that holds the credential
// of a datastore there, since every later push keeps it. A push has no member to
// ask: it keeps what the Blueprint already manages or uses, and adds to a
// protected environment where the Blueprint already manages something. Whatever
// it would newly take over or read in one, move out of one, or place first in
// one waits for one Manual sync by an Admin.
//
// An existing service or build source counts for the secrets it runs with too,
// wherever it is: declaring it takes over its env groups and datastore
// credentials (runsWith), and copying a variable reads the one that gives the
// value (suppliers).
//
// adopts is whether the apply puts the resources it declares under a
// Blueprint; blueprintID is that Blueprint, "" for one that does not exist yet.
func (s *Service) requireStackReach(ctx context.Context, st parsedStack, blueprintID string, adopts bool, snap *workspaceSnapshot) error {
	r := stackReach{s: s, st: st, blueprintID: blueprintID, snap: snap, push: core.BlueprintSync(ctx)}
	if !r.push {
		if err := s.requireReadableCopies(ctx, st, snap); err != nil {
			return err
		}
		if err := s.requireReadableDatastoreRefs(ctx, st, blueprintID, snap); err != nil || !adopts && !st.namesEnvGroups() {
			return err
		}
	}
	if err := r.read(ctx); err != nil {
		return err
	}
	if !r.push {
		if err := r.requireLinkableGroups(ctx); err != nil || !adopts {
			return err
		}
	}
	var reached []reachedResource
	if adopts {
		declared, err := r.declared(ctx)
		if err != nil {
			return err
		}
		reached = declared
	}
	copied, err := r.copied(ctx)
	if err != nil {
		return err
	}
	reached = append(reached, copied...)
	if r.push {
		referenced, err := r.referenced(ctx)
		if err != nil {
			return err
		}
		leaving, entering, err := r.moved(ctx)
		if err != nil {
			return err
		}
		reached = slices.Concat(reached, leaving, referenced, entering)
	}
	return r.refuseProtected(ctx, reached)
}

// reachedResource is a live resource of the workspace that a file declares or
// reads and that its Blueprint does not manage, or that the file moves out of
// its environment; or a resource, live or not, that the file places in another.
type reachedResource struct {
	kind          BlueprintResourceKind
	name          string
	environmentID string
	// linked says that environmentID is that of a service the env group links,
	// not the group's own.
	linked bool
	// leaves says that the file moves the resource out of environmentID, and
	// enters that it creates it there or moves it in.
	leaves, enters bool
	// app is the service, whose own row says whether it is protected; nil for
	// the other kinds and for one that leaves or enters environmentID.
	app *appv1alpha1.App
	// use is what the file reads, as used spells it; "" when the file
	// declares the resource.
	use string
	// adopted is the existing service or build source, as the refusal names it,
	// that the file declares and that runs with the resource's secrets; "" when
	// the file reaches the resource any other way.
	adopted string
	// copied is the copy of a service's variable that the resource gives, as
	// copyUse spells it, and copiedFrom that service, as the refusal names it.
	copied, copiedFrom string
}

// stackReach finds what a file reaches beyond what its Blueprint manages.
type stackReach struct {
	s           *Service
	st          parsedStack
	blueprintID string
	snap        *workspaceSnapshot
	// push is a Blueprint's own sync, which no member applies.
	push   bool
	owners map[store.BlueprintResourceKey]string
	// groupIDs and groupEnvironments are the workspace's env groups by name,
	// and groupClaims the ones the Blueprint manages, by declared name. Read
	// (readGroups) only for a file that reaches a group.
	groupIDs, groupEnvironments, groupClaims map[string]string
	// protectedLinks is protectedLink's answers, by group id.
	protectedLinks map[string]string
}

// read loads who manages what. A failed read is the caller's error: taken for
// "nobody manages it", it would refuse, or ask an Admin for, what the
// Blueprint has long managed.
func (r *stackReach) read(ctx context.Context) error {
	var err error
	if r.owners, err = r.snap.claimOwners(ctx); err != nil || !r.st.namesEnvGroups() {
		return err
	}
	return r.readGroups(ctx)
}

// readGroups loads the workspace's env groups, once.
func (r *stackReach) readGroups(ctx context.Context) error {
	if r.s.EnvGroups == nil || r.groupIDs != nil {
		return nil
	}
	var err error
	if r.groupIDs, err = r.s.EnvGroups.GroupIDsByName(ctx); err != nil {
		return err
	}
	if r.s.EnvGroupPlacements != nil {
		if r.groupEnvironments, err = r.s.EnvGroupPlacements(ctx); err != nil {
			return err
		}
	}
	if r.s.Blueprints != nil && r.blueprintID != "" {
		if r.groupClaims, err = r.s.Blueprints.BlueprintEnvGroupClaims(ctx, r.snap.claimTenantID(ctx), r.blueprintID); err != nil {
			return fmt.Errorf("reading the Blueprint's env group claims: %w", err)
		}
	}
	return nil
}

// namesEnvGroups reports whether the file declares or links an env group.
func (st parsedStack) namesEnvGroups() bool {
	return len(st.envGroups) > 0 ||
		slices.ContainsFunc(st.envDeclarations(), func(svc parsedService) bool { return len(svc.groupLinks) > 0 })
}

func (r *stackReach) owner(kind store.BlueprintClaimKind, name string, labels map[string]string) string {
	return blueprintResourceOwner(r.owners, r.blueprintID, kind, name, labels[core.LabelBlueprint])
}

func (r *stackReach) manages(kind store.BlueprintClaimKind, name string, labels map[string]string) bool {
	return r.blueprintID != "" && r.owner(kind, name, labels) == r.blueprintID
}

func (r *stackReach) managesGroup(groupID string) bool {
	return slices.Contains(slices.Collect(maps.Values(r.groupClaims)), groupID)
}

// declared is each live resource the file declares that its Blueprint does not
// manage, and what a service or build source among them runs with. A push never
// takes one from another Blueprint, whose ownership conflict says which
// (refuseUnconfirmedTakeover), so it is left out for one. Build sources belong
// to a project, never to an environment, so only what they run with counts.
func (r *stackReach) declared(ctx context.Context) ([]reachedResource, error) {
	var out []reachedResource
	takes := func(claim store.BlueprintClaimKind, name string, labels map[string]string) bool {
		return !r.manages(claim, name, labels) && (!r.push || r.owner(claim, name, labels) == "")
	}
	add := func(claim store.BlueprintClaimKind, name string, labels map[string]string, app *appv1alpha1.App) {
		if takes(claim, name, labels) {
			out = append(out, reachedResource{kind: blueprintClaimResourceKind(claim), name: name, environmentID: labels[core.LabelEnvironment], app: app})
		}
	}
	addSecrets := func(claim store.BlueprintClaimKind, name string, app *appv1alpha1.App) error {
		if !takes(claim, name, app.Labels) {
			return nil
		}
		secrets, err := r.runsWith(ctx, app)
		for _, res := range secrets {
			res.adopted = namedResource(blueprintClaimResourceKind(claim), name)
			out = append(out, res)
		}
		return err
	}
	if len(r.st.services) > 0 {
		services, err := r.snap.services(ctx)
		if err != nil {
			return nil, err
		}
		for _, svc := range r.st.services {
			if app := services[svc.req.Name]; app != nil {
				add(store.BlueprintClaimService, svc.req.Name, app.Labels, app)
				if err := addSecrets(store.BlueprintClaimService, svc.req.Name, app); err != nil {
					return nil, err
				}
			}
		}
	}
	if len(r.st.buildSources) > 0 {
		carriers, err := r.snap.buildSources(ctx)
		if err != nil {
			return nil, err
		}
		for _, b := range r.st.buildSources {
			if carrier := carriers[b.name]; carrier != nil {
				if err := addSecrets(store.BlueprintClaimBuildSource, b.name, carrier); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, db := range r.st.databases {
		found, err := r.database(ctx, db.name)
		if err != nil {
			return nil, err
		}
		if found != nil {
			add(store.BlueprintClaimDatabase, db.name, found.Labels, nil)
		}
	}
	for _, kv := range r.st.keyValues {
		found, err := r.keyValue(ctx, kv.name)
		if err != nil {
			return nil, err
		}
		if found != nil {
			add(store.BlueprintClaimKeyValue, kv.name, found.Labels, nil)
		}
	}
	for _, g := range r.st.envGroups {
		// A group the Blueprint claimed under this name and someone renamed
		// is not listed by it: the apply renames that one back.
		if groupID := r.groupIDs[g.name]; groupID != "" && !r.managesGroup(groupID) {
			group, err := r.group(ctx, g.name, "")
			if err != nil {
				return nil, err
			}
			out = append(out, group)
		}
	}
	return out, nil
}

// moved is each live resource that the file takes out of the environment it is
// in, to another or to none, and, for each existing environment, the first
// resource that the file creates there or moves in, which answers for the rest.
// One the file no longer declares stays where it is. A service is where its row
// is, as the write's own check has it (stampStackServiceMove).
func (r *stackReach) moved(ctx context.Context) (leaving, entering []reachedResource, err error) {
	if r.s.BlueprintGroups == nil || !r.st.hasPlacementIntent() {
		return nil, nil, nil
	}
	placements, err := r.s.blueprintEnvironmentPlacements(ctx, r.snap, r.st.groupings)
	if err != nil {
		return nil, nil, err
	}
	renames, err := r.s.renamedBlueprintEnvGroups(ctx, r.blueprintID, r.st.envGroups, r.groupIDs)
	if err != nil {
		return nil, nil, err
	}
	declared, err := r.s.declaredPlacements(ctx, r.st, r.snap, renames)
	if err != nil {
		return nil, nil, err
	}
	for _, d := range declared {
		if d.app != nil {
			if d.current.environmentID, err = r.rowEnvironment(ctx, d.app); err != nil {
				return nil, nil, err
			}
		}
		if placements.stays(d.grouping, d.ungrouped, d.current) {
			continue
		}
		if from := d.current.environmentID; from != "" {
			leaving = append(leaving, reachedResource{kind: d.kind, name: d.name, environmentID: from, leaves: true})
		}
		// "" is no environment, or one the apply has yet to create.
		to := placements.targets[d.grouping].environmentID
		if to != "" && !slices.ContainsFunc(entering, func(res reachedResource) bool { return res.environmentID == to }) {
			entering = append(entering, reachedResource{kind: d.kind, name: d.name, environmentID: to, enters: true})
		}
	}
	return leaving, entering, nil
}

// rowEnvironment is the environment that the service app's row is in.
func (r *stackReach) rowEnvironment(ctx context.Context, app *appv1alpha1.App) (string, error) {
	stored, err := r.s.storedEnvironment(ctx, app)
	return ids.EnvironmentStorageID(stored), err
}

// referenced is each secret the file reads by naming a live resource that it
// neither declares nor, by its Blueprint, manages: a datastore's credentials, a
// linked group's variables.
func (r *stackReach) referenced(ctx context.Context) ([]reachedResource, error) {
	var out []reachedResource
	databases, keyValues := undeclaredBlueprintRefs(r.st)
	for _, svc := range r.st.envDeclarations() {
		for _, ref := range svc.databaseRefs {
			if ref.FromDatabase == nil || !databases[ref.FromDatabase.Name] || !credentialSecretKeys[dbPropertyKey[ref.FromDatabase.Property]] {
				continue
			}
			found, err := r.database(ctx, ref.FromDatabase.Name)
			if err != nil {
				return nil, err
			}
			if found != nil && !r.manages(store.BlueprintClaimDatabase, ref.FromDatabase.Name, found.Labels) {
				out = append(out, reachedResource{kind: BlueprintResourcePostgres, name: ref.FromDatabase.Name,
					environmentID: found.Labels[core.LabelEnvironment], use: databaseUse(found.Name)})
			}
		}
		for _, ref := range svc.kvRefs {
			if ref.FromService == nil || !keyValues[ref.FromService.Name] || !credentialSecretKeys[kvPropertyKey[ref.FromService.Property]] {
				continue
			}
			found, err := r.keyValue(ctx, ref.FromService.Name)
			if err != nil {
				return nil, err
			}
			if found != nil && !r.manages(store.BlueprintClaimKeyValue, ref.FromService.Name, found.Labels) {
				out = append(out, reachedResource{kind: BlueprintResourceKeyValue, name: ref.FromService.Name,
					environmentID: found.Labels[core.LabelEnvironment], use: keyValueUse(found.Name)})
			}
		}
		for _, name := range svc.groupLinks {
			if _, declared := parsedBlueprintEnvGroup(r.st, name); declared {
				continue
			}
			groups, err := r.unmanagedGroups(ctx, name)
			if err != nil {
				return nil, err
			}
			out = append(out, groups...)
		}
	}
	return out, nil
}

// copied is what gives each variable the file copies from a live service that it
// neither declares nor, by its Blueprint, manages, and for a push that service
// too: the copy's own read asks a member for it (requireReadableCopies).
func (r *stackReach) copied(ctx context.Context) ([]reachedResource, error) {
	var out []reachedResource
	for _, svc := range r.st.envDeclarations() {
		for _, c := range svc.generatedCopies {
			if _, declared := parsedBlueprintService(r.st, c.source); declared {
				continue
			}
			services, err := r.snap.services(ctx)
			if err != nil {
				return nil, err
			}
			source := services[c.source]
			if source == nil || r.manages(store.BlueprintClaimService, c.source, source.Labels) {
				continue
			}
			use := copyUse(source, c.sourceKey)
			if r.push {
				out = append(out, reachedResource{kind: BlueprintResourceService, name: c.source,
					environmentID: source.Labels[core.LabelEnvironment], app: source, use: use})
			}
			suppliers, err := r.suppliers(ctx, c, services)
			if err != nil {
				return nil, err
			}
			for _, res := range suppliers {
				res.copied, res.copiedFrom = use, namedResource(BlueprintResourceService, c.source)
				out = append(out, res)
			}
		}
	}
	return out, nil
}

// runsWith is each env group app links and each datastore whose credential it
// holds, except those the Blueprint manages.
func (r *stackReach) runsWith(ctx context.Context, app *appv1alpha1.App) ([]reachedResource, error) {
	var out []reachedResource
	for _, e := range app.Spec.Env {
		datastores, err := r.credential(ctx, e)
		if err != nil {
			return nil, err
		}
		out = append(out, datastores...)
	}
	if r.s.EnvGroups == nil {
		return out, nil
	}
	if err := r.readGroups(ctx); err != nil {
		return nil, err
	}
	linked, err := r.s.EnvGroups.LinkedGroupNames(ctx, app)
	if err != nil {
		return nil, err
	}
	groups, err := r.unmanagedGroups(ctx, linked...)
	return append(out, groups...), err
}

// suppliers is the env group or the datastore that gives the variable c copies
// from a service of apps, none when it is a setting of the service's own. For a
// member it is the datastore alone: the copy's own read asks for the group.
func (r *stackReach) suppliers(ctx context.Context, c generatedCopy, apps map[string]*appv1alpha1.App) ([]reachedResource, error) {
	var out []reachedResource
	for _, e := range apps[c.source].Spec.Env {
		if e.Name != c.sourceKey {
			continue
		}
		datastores, err := r.credential(ctx, e)
		if err != nil {
			return nil, err
		}
		out = append(out, datastores...)
	}
	if !r.push {
		return out, nil
	}
	if err := r.readGroups(ctx); err != nil {
		return nil, err
	}
	read, err := r.s.readLiveCopy(ctx, r.st, c, apps, r.groupIDs, true)
	if err != nil {
		return nil, err
	}
	groups, err := r.unmanagedGroups(ctx, read.group)
	return append(out, groups...), err
}

// credential is the datastore whose credential e holds, none when the
// Blueprint manages it.
func (r *stackReach) credential(ctx context.Context, e appv1alpha1.EnvVar) ([]reachedResource, error) {
	secret := credentialSecret(e)
	if secret == "" {
		return nil, nil
	}
	databases, err := r.snap.databases(ctx)
	if err != nil {
		return nil, err
	}
	keyValues, err := r.snap.keyValues(ctx)
	if err != nil {
		return nil, err
	}
	var out []reachedResource
	databaseID, _ := appv1alpha1.DatabaseIDFromSecretName(secret)
	for _, db := range databases.Items {
		if db.Name == databaseID && !r.manages(store.BlueprintClaimDatabase, db.Spec.Name, db.Labels) {
			out = append(out, reachedResource{kind: BlueprintResourcePostgres, name: db.Spec.Name,
				environmentID: db.Labels[core.LabelEnvironment], use: databaseUse(db.Name)})
		}
	}
	for _, kv := range keyValues.Items {
		if kv.Name == secret && !r.manages(store.BlueprintClaimKeyValue, kv.Spec.Name, kv.Labels) {
			out = append(out, reachedResource{kind: BlueprintResourceKeyValue, name: kv.Spec.Name,
				environmentID: kv.Labels[core.LabelEnvironment], use: keyValueUse(kv.Name)})
		}
	}
	return out, nil
}

// unmanagedGroups is each env group in names that the workspace has and the
// Blueprint does not manage.
func (r *stackReach) unmanagedGroups(ctx context.Context, names ...string) ([]reachedResource, error) {
	var out []reachedResource
	for _, name := range names {
		groupID := r.groupIDs[name]
		if groupID == "" || r.managesGroup(groupID) {
			continue
		}
		group, err := r.group(ctx, name, groupUse(groupID))
		if err != nil {
			return nil, err
		}
		out = append(out, group)
	}
	return out, nil
}

// group is the env group name. A service it links in a protected environment
// runs with its variables, so the group reaches that environment, whatever its
// own scope.
func (r *stackReach) group(ctx context.Context, name, use string) (reachedResource, error) {
	res := reachedResource{kind: BlueprintResourceEnvVarGroup, name: name, environmentID: ids.EnvironmentStorageID(r.groupEnvironments[name]), use: use}
	linked, err := r.protectedLink(ctx, name)
	if linked != "" {
		res.environmentID, res.linked = linked, true
	}
	return res, err
}

// protectedLink is the protected environment, other than its own, of a service
// that the env group name links, "" when none is in one.
func (r *stackReach) protectedLink(ctx context.Context, name string) (string, error) {
	groupID := r.groupIDs[name]
	if groupID == "" || r.s.EnvGroupProtectedLink == nil {
		return "", nil
	}
	if environmentID, ok := r.protectedLinks[groupID]; ok {
		return environmentID, nil
	}
	environmentID, err := r.s.EnvGroupProtectedLink(ctx, groupID)
	if err != nil {
		return "", err
	}
	if r.protectedLinks == nil {
		r.protectedLinks = map[string]string{}
	}
	r.protectedLinks[groupID] = environmentID
	return environmentID, nil
}

// requireLinkableGroups refuses, before any write, a member's apply that links
// a service or build source to an existing env group whose values are an
// Admin's for the services it already links, as the link itself does
// (envgroups.Service.LinkEnvGroup). A link the service has stays.
func (r *stackReach) requireLinkableGroups(ctx context.Context) error {
	for _, svc := range r.st.envDeclarations() {
		for _, name := range svc.groupLinks {
			environmentID, err := r.protectedLink(ctx, name)
			if err != nil {
				return err
			}
			if environmentID == "" {
				continue
			}
			live, err := r.snap.live(ctx, svc)
			if err != nil {
				return err
			}
			joins, err := r.s.groupsToJoin(ctx, live, []string{name})
			if err != nil {
				return err
			}
			if len(joins) == 0 {
				continue
			}
			// One answer for the whole file: the Admin role is the workspace's.
			return core.ProtectedAdminError(environmentID, core.VerbEnvironmentVariables, r.s.AuthorizeFresh(ctx, core.RelCanManage))
		}
	}
	return nil
}

// live is the service or build source svc declares, nil when the workspace has
// none by its name.
func (snap *workspaceSnapshot) live(ctx context.Context, svc parsedService) (*appv1alpha1.App, error) {
	if source := svc.req.buildSource; source != nil {
		carriers, err := snap.buildSources(ctx)
		return carriers[source.name], err
	}
	services, err := snap.services(ctx)
	return services[svc.req.Name], err
}

// gitFileKey marks an apply of the file its Blueprint's Git source holds.
type gitFileKey struct{}

// withGitFile marks ctx's apply as one of the file read from its Blueprint's
// Git source, at the branch tip or a reviewed commit. Every other file (a
// sync's bexYaml, a deploy's, a stored one) is the caller's own.
func withGitFile(ctx context.Context) context.Context {
	return context.WithValue(ctx, gitFileKey{}, true)
}

func gitFile(ctx context.Context) bool {
	fromGit, _ := ctx.Value(gitFileKey{}).(bool)
	return fromGit
}

func (r *stackReach) database(ctx context.Context, name string) (*appv1alpha1.Database, error) {
	databases, err := r.snap.databases(ctx)
	if err != nil {
		return nil, err
	}
	found, _ := uniqueDatabaseByDisplayName(databases.Items, r.snap.tenantID != "", r.snap.tenantID, name)
	return found, nil
}

func (r *stackReach) keyValue(ctx context.Context, name string) (*appv1alpha1.KeyValue, error) {
	keyValues, err := r.snap.keyValues(ctx)
	if err != nil {
		return nil, err
	}
	found, _ := uniqueKeyValueByDisplayName(keyValues.Items, r.snap.tenantID != "", r.snap.tenantID, name)
	return found, nil
}

// credentialSecretKeys are the connection Secret keys that open a datastore.
// The rest (host, port, user, database name) are its address.
var credentialSecretKeys = map[string]bool{"uri": true, "password": true}

// credentialSecret is the connection Secret whose credential e holds, "" for
// any other variable.
func credentialSecret(e appv1alpha1.EnvVar) string {
	if e.ValueFrom == nil || e.ValueFrom.SecretKeyRef == nil || !credentialSecretKeys[e.ValueFrom.SecretKeyRef.Key] {
		return ""
	}
	return e.ValueFrom.SecretKeyRef.Name
}

// The spellings of one thing a service reads, by the id that survives a rename.
func databaseUse(id string) string   { return "postgres/" + id }
func keyValueUse(id string) string   { return "keyvalue/" + id }
func groupUse(groupID string) string { return "envgroup/" + groupID }
func copyUse(source *appv1alpha1.App, key string) string {
	return core.AppPublicID(source) + "/" + key
}

// used is everything the Blueprint's live services and build sources already
// read. The stored file does not say: a refused sync may have staged it.
func (r *stackReach) used(ctx context.Context) (map[string]bool, error) {
	services, err := r.snap.services(ctx)
	if err != nil {
		return nil, err
	}
	carriers, err := r.snap.buildSources(ctx)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	add := func(kind store.BlueprintClaimKind, name string, app *appv1alpha1.App) error {
		if !r.manages(kind, name, app.Labels) {
			return nil
		}
		for _, e := range app.Spec.Env {
			secret := credentialSecret(e)
			if secret == "" {
				continue
			}
			if id, ok := appv1alpha1.DatabaseIDFromSecretName(secret); ok {
				used[databaseUse(id)] = true
			}
			used[keyValueUse(secret)] = true // a Key Value's Secret has its name
		}
		for _, use := range blueprintEnvCopies(app) {
			used[use] = true
		}
		if len(r.groupIDs) == 0 {
			return nil
		}
		linked, err := r.s.EnvGroups.LinkedGroupNames(ctx, app)
		for _, name := range linked {
			if groupID := r.groupIDs[name]; groupID != "" {
				used[groupUse(groupID)] = true
			}
		}
		return err
	}
	for name, app := range services {
		if err := add(store.BlueprintClaimService, name, app); err != nil {
			return nil, err
		}
	}
	for name, carrier := range carriers {
		if err := add(store.BlueprintClaimBuildSource, name, carrier); err != nil {
			return nil, err
		}
	}
	return used, nil
}

// refuseProtected refuses the first of reached that is in a protected
// environment, unless the Blueprint already reads it, it enters one where the
// Blueprint already manages something, or an Admin is applying the file.
func (r *stackReach) refuseProtected(ctx context.Context, reached []reachedResource) error {
	var used, managed map[string]bool
	for _, res := range reached {
		protected, err := r.protected(ctx, res)
		if err != nil {
			return err
		}
		if !protected {
			continue
		}
		if res.use != "" {
			if used == nil {
				if used, err = r.used(ctx); err != nil {
					return err
				}
			}
			if used[res.use] || used[res.copied] {
				continue
			}
		}
		if res.enters {
			if managed == nil {
				if managed, err = r.managedEnvironments(ctx); err != nil {
					return err
				}
			}
			if managed[res.environmentID] {
				continue
			}
		}
		if r.push {
			return r.refusal(ctx, res)
		}
		// One answer for the whole file: the Admin role is the workspace's.
		err = r.s.AuthorizeFresh(ctx, core.RelCanManage)
		if core.IsRoleRefusal(err) {
			return r.refusal(ctx, res)
		}
		return err
	}
	return nil
}

func (r *stackReach) protected(ctx context.Context, res reachedResource) (bool, error) {
	if res.app != nil {
		return r.s.appProtected(ctx, res.app)
	}
	return core.EnvironmentProtected(ctx, r.s.environmentProtectionStore(), res.environmentID)
}

func (r *stackReach) refusal(ctx context.Context, res reachedResource) error {
	what := r.located(ctx, res)
	if res.adopted != "" {
		what = res.adopted + ", which runs with the secrets of " + what + ","
	}
	var msg string
	switch {
	case !r.push:
		msg = "only workspace Admins can put " + what + " under this Blueprint"
		if res.copiedFrom != "" {
			msg = "only workspace Admins can let this Blueprint copy from " + res.copiedFrom + " the secrets of " + what
		}
		if r.blueprintID != "" {
			msg += ": one must sync it once"
		}
	case res.leaves:
		msg = "a push cannot move " + what + ": a workspace Admin must run Manual sync once, and later pushes then apply"
	case res.enters:
		msg = "a push cannot place " + what + ", where this Blueprint manages nothing yet: a workspace Admin must run Manual sync once, and later pushes then apply"
	case res.use == "" || res.adopted != "":
		msg = "a push cannot put " + what + " under this Blueprint: a workspace Admin must run Manual sync once, and later pushes then update it"
	case res.copiedFrom != "":
		msg = "a push cannot start copying from " + res.copiedFrom + " the secrets of " + what + ": a workspace Admin must run Manual sync once, and later pushes then apply"
	default:
		msg = "a push cannot start reading the secrets of " + what + ": a workspace Admin must run Manual sync once, and later pushes then apply"
	}
	return reachRefusal(res, msg)
}

// reachRefusal is the coded refusal msg of res.
func reachRefusal(res reachedResource, msg string) error {
	return core.NewForbiddenError(core.ProtectedPlacementCode, msg, map[string]any{
		"environmentId": ids.EnvironmentPublicID(res.environmentID), "resource": res.name, "kind": string(res.kind),
	})
}

// located names res and the protected environment it is in, linked to or
// leaves.
func (r *stackReach) located(ctx context.Context, res reachedResource) string {
	in := "in"
	switch {
	case res.linked:
		in = "linked to a service in"
	case res.leaves:
		in = "out of"
	}
	return fmt.Sprintf("%s %s %s", namedResource(res.kind, res.name), in, r.environmentName(ctx, res.environmentID))
}

// namedResource names a resource as the refusals do.
func namedResource(kind BlueprintResourceKind, name string) string {
	return fmt.Sprintf("%s %q", blueprintKindNoun(kind), name)
}

// environmentName is the protected environment as the plan names it, "project /
// environment", or its public id when the listing cannot say.
func (r *stackReach) environmentName(ctx context.Context, environmentID string) string {
	if r.s.BlueprintGroups != nil {
		if placements, err := r.s.blueprintEnvironmentPlacements(ctx, r.snap, nil); err == nil && placements.envLabels[environmentID] != "" {
			return fmt.Sprintf("the protected environment %q", placements.envLabels[environmentID])
		}
	}
	if environmentID == "" { // an App not labelled yet, protected by its row
		return "a protected environment"
	}
	return "the protected environment " + ids.EnvironmentPublicID(environmentID)
}

// requireSourceAdmin refuses a change of where the pushes that apply to the
// Blueprint blueprintID come from (its branch or path) or of whether they
// apply at all (Auto Sync turned on), unless an Admin makes it, while the
// Blueprint manages a resource in a protected environment. A push changes
// what its Blueprint manages there whoever pushed, so the source it comes from
// is an Admin's to choose, as putting a resource under the Blueprint is
// (docs/ADR032-environments.md § Blueprint syncs and protected environments).
// It asks what moving a resource out of the environment asks; a refusal with
// a cause of its own, such as the credential class, passes through.
func (s *Service) requireSourceAdmin(ctx context.Context, tenantID, blueprintID string) error {
	r := stackReach{s: s, blueprintID: blueprintID, snap: &workspaceSnapshot{s: s, tenantID: tenantID}}
	res, err := r.managedProtected(ctx)
	if err != nil || res == nil {
		return err
	}
	if err := s.placementAdmin(ctx, tenantID); !core.IsRoleRefusal(err) {
		return err
	}
	return reachRefusal(*res, "only workspace Admins can change this Blueprint's branch or path, or turn on its Auto Sync, while it manages "+r.located(ctx, *res))
}

// managedProtected is the first resource the Blueprint manages in a protected
// environment: a service, a Postgres, a Key Value, or an environment group in
// one or linked to a service in one, in that order. nil when it manages none
// there. A read that fails is the caller's error, never "none".
func (r *stackReach) managedProtected(ctx context.Context) (*reachedResource, error) {
	if err := r.read(ctx); err != nil {
		return nil, err
	}
	managed, err := r.managed(ctx)
	if err != nil {
		return nil, err
	}
	for _, res := range managed {
		protected, err := r.protected(ctx, res)
		if err != nil {
			return nil, err
		}
		if protected {
			return &res, nil
		}
	}
	return nil, nil
}

// managedEnvironments is each environment that holds a resource the Blueprint
// manages. A service is in its row's. An env group is in its own: linking it to
// a service places nothing beside that service.
func (r *stackReach) managedEnvironments(ctx context.Context) (map[string]bool, error) {
	managed, err := r.managed(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, res := range managed {
		environmentID := res.environmentID
		switch {
		case res.app != nil:
			if environmentID, err = r.rowEnvironment(ctx, res.app); err != nil {
				return nil, err
			}
		case res.linked:
			environmentID = ids.EnvironmentStorageID(r.groupEnvironments[res.name])
		}
		out[environmentID] = true
	}
	return out, nil
}

// managed is each service, Postgres, Key Value and environment group the
// Blueprint manages, in that order.
func (r *stackReach) managed(ctx context.Context) ([]reachedResource, error) {
	var managed []reachedResource
	if r.s.Client != nil {
		services, err := r.snap.services(ctx)
		if err != nil {
			return nil, err
		}
		for _, name := range slices.Sorted(maps.Keys(services)) {
			if app := services[name]; r.manages(store.BlueprintClaimService, name, app.Labels) {
				managed = append(managed, reachedResource{kind: BlueprintResourceService, name: name, environmentID: app.Labels[core.LabelEnvironment], app: app})
			}
		}
		databases, err := r.snap.databases(ctx)
		if err != nil {
			return nil, err
		}
		for _, d := range databases.Items {
			if r.manages(store.BlueprintClaimDatabase, d.Spec.Name, d.Labels) {
				managed = append(managed, reachedResource{kind: BlueprintResourcePostgres, name: d.Spec.Name, environmentID: d.Labels[core.LabelEnvironment]})
			}
		}
		keyValues, err := r.snap.keyValues(ctx)
		if err != nil {
			return nil, err
		}
		for _, kv := range keyValues.Items {
			if r.manages(store.BlueprintClaimKeyValue, kv.Spec.Name, kv.Labels) {
				managed = append(managed, reachedResource{kind: BlueprintResourceKeyValue, name: kv.Spec.Name, environmentID: kv.Labels[core.LabelEnvironment]})
			}
		}
	}
	if err := r.readGroups(ctx); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(r.groupIDs)) {
		if !r.managesGroup(r.groupIDs[name]) {
			continue
		}
		group, err := r.group(ctx, name, "")
		if err != nil {
			return nil, err
		}
		managed = append(managed, group)
	}
	return managed, nil
}
