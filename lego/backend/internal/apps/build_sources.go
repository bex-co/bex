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
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/datacenters"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render Build Sources (w2/m254, docs/ADR097-build-sources.md). A build source
// is a carrier App the operator builds and never runs. It is created through
// the service create path (so it gets the same validation, clone secret,
// registry credential and release stamping) and edited through the service
// setters, resolved under core.WithBuildSources after the id is checked to
// name a carrier.

// buildSourceCreate is a carrier create's internal half of a CreateRequest.
type buildSourceCreate struct {
	id, name, scopeProjectID string
	created                  *appv1alpha1.App
}

// shape turns the background-worker spec the create path derived into a
// carrier's: it builds, exposes nothing and is labeled with its name.
func (b *buildSourceCreate) shape(spec *appv1alpha1.AppSpec) {
	spec.Type = appv1alpha1.TypeBuildSource
	spec.Expose = false
	spec.DisplayName = b.name
}

func (b *buildSourceCreate) rowID() string {
	if b == nil {
		return ""
	}
	return b.id
}

func (b *buildSourceCreate) scope() string {
	if b == nil {
		return ""
	}
	return b.scopeProjectID
}

// BuildSourceGit is Render's git-backed build source configuration.
type BuildSourceGit struct {
	RepoURL              string           `json:"repoUrl,omitempty" jsonschema:"the repository to build, which a create requires: an https URL with no credentials in it, or a GitHub SSH URL (git@github.com:owner/repo.git)"`
	Branch               string           `json:"branch,omitempty" jsonschema:"the branch to build; default the repository's default branch"`
	BuildCommand         string           `json:"buildCommand,omitempty" jsonschema:"the command a native runtime builds with; omitted or empty runs none. Refused with docker"`
	BuildFilter          *BuildFilterView `json:"buildFilter,omitempty" jsonschema:"which changed files make a push to the branch start a build; omitted, any file under rootDir does"`
	DockerContext        string           `json:"dockerContext,omitempty" jsonschema:"docker only: the build context directory, relative to rootDir; default rootDir itself"`
	DockerfilePath       string           `json:"dockerfilePath,omitempty" jsonschema:"docker only: the path to the Dockerfile, relative to rootDir; default Dockerfile"`
	Runtime              string           `json:"runtime,omitempty" jsonschema:"what builds the repository, which a create requires: docker, elixir, go, node, python, ruby or rust"`
	RegistryCredentialID *string          `json:"registryCredentialId,omitempty" jsonschema:"docker only: the stored credential that pulls a private FROM image, by id (list_registry_credentials); omitted, images are pulled anonymously"`
	Region               string           `json:"region,omitempty" jsonschema:"Render region: frankfurt, ohio, oregon, singapore or virginia; default frankfurt. It is recorded and read back, and does not change where the build runs"`
	RootDir              string           `json:"rootDir,omitempty" jsonschema:"the directory to build from, relative to the repository root and not starting with /; default the root"`
}

// BuildSourceImage is Render's image-backed build source configuration.
type BuildSourceImage struct {
	OwnerID              string  `json:"ownerId,omitempty" jsonschema:"the build source's own workspace (tea-…), which is the default; any other is refused"`
	ImageURL             string  `json:"imageUrl,omitempty" jsonschema:"the prebuilt image, by tag or digest, such as ghcr.io/acme/api:1.4; required except to update a source that already has an image"`
	RegistryCredentialID *string `json:"registryCredentialId,omitempty" jsonschema:"the stored credential that pulls a private image, by id (list_registry_credentials); empty for none. Omitted, a new source pulls anonymously and an update keeps the one it has"`
}

// BuildSourceServiceLink names a service linked to a build source.
type BuildSourceServiceLink struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BuildSourceLatestBuild is a build source's newest build, returned on GraphQL
// BuildSource.latestBuild so a table of build sources renders each source's
// latest build state, id and timestamp in one read (w3/142). REST and MCP omit
// it because Render's public REST BuildSource object carries none.
type BuildSourceLatestBuild struct {
	ID        string
	Status    string
	CreatedAt string
	UpdatedAt string
}

// BuildSourceView is Render's build source object.
type BuildSourceView struct {
	ID           string                   `json:"id"`
	Name         string                   `json:"name"`
	OwnerID      string                   `json:"ownerId"`
	ProjectID    string                   `json:"projectId,omitempty"`
	Git          *BuildSourceGit          `json:"git,omitempty"`
	Image        *BuildSourceImage        `json:"image,omitempty"`
	CreatedAt    string                   `json:"createdAt"`
	UpdatedAt    string                   `json:"updatedAt"`
	ServiceLinks []BuildSourceServiceLink `json:"serviceLinks"`
	LatestBuild  *BuildSourceLatestBuild  `json:"-"`
	// DataCenter is where the carrier builds, served on GraphQL only
	// (resourcemeta.ResourceDataCenter, ADR128).
	DataCenter datacenters.DataCenter `json:"-"`
}

// CreateBuildSourceRequest is Render's create-build-source body.
type CreateBuildSourceRequest struct {
	OwnerID   string            `json:"ownerId"`
	Name      string            `json:"name"`
	ProjectID string            `json:"projectId,omitempty"`
	Git       *BuildSourceGit   `json:"git,omitempty"`
	Image     *BuildSourceImage `json:"image,omitempty"`
	// EnvVars and SecretFiles seed the build-time environment, as a service
	// create seeds its own (w2/m254 t004).
	EnvVars     []envVarInput     `json:"envVars,omitempty"`
	SecretFiles []secretFileInput `json:"secretFiles,omitempty"`
	// ServiceIDs are linked to the new build source, and EnvGroupIDs linked
	// into its build-time environment (git sources only), as Render's create
	// does (w9/m180 t001). Every link is checked before anything is written.
	ServiceIDs  []string `json:"serviceIds,omitempty" jsonschema:"service ids (srv-… or crn-…) to link to the new build source; each is checked as a PATCH buildSourceId is, and none deploys until the deploy API is called"`
	EnvGroupIDs []string `json:"envGroupIds,omitempty" jsonschema:"environment group ids (evg-…) to link into the build-time environment; git sources only, and not groups scoped to an environment"`
	// invalid is a projectId or git.branch a GraphQL or MCP call sent blank
	// (from), refused once the caller is authorized.
	invalid error
}

// BuildSourceGitPatch is Render's PATCH /build-sources/{id} git body:
// omitted (nil) preserves the stored value, while an explicit "" clears or
// resets optional fields, matching ServicePatch (w36/m836).
type BuildSourceGitPatch struct {
	RepoURL              *string          `json:"repoUrl,omitempty" jsonschema:"the repository to build, required to switch an image source to git: an https URL with no credentials in it, or a GitHub SSH URL (git@github.com:owner/repo.git)"`
	Branch               *string          `json:"branch,omitempty" jsonschema:"the branch to build. Omitted, it stays, or becomes the new repository's default branch when repoUrl names another one; empty returns to that default, or to main on the same repository"`
	BuildCommand         *string          `json:"buildCommand,omitempty" jsonschema:"the command a native runtime builds with; empty runs none. Refused with docker"`
	BuildFilter          *BuildFilterView `json:"buildFilter,omitempty" jsonschema:"replaces which changed files make a push to the branch start a build; both lists empty removes the filter"`
	DockerContext        *string          `json:"dockerContext,omitempty" jsonschema:"docker only: the build context directory, relative to rootDir; empty returns to rootDir itself"`
	DockerfilePath       *string          `json:"dockerfilePath,omitempty" jsonschema:"docker only: the path to the Dockerfile, relative to rootDir; empty returns to Dockerfile"`
	Runtime              *string          `json:"runtime,omitempty" jsonschema:"what builds the repository: docker, elixir, go, node, python, ruby or rust. A move to docker drops the build command, and a move off docker drops dockerfilePath and dockerContext"`
	RegistryCredentialID *string          `json:"registryCredentialId,omitempty" jsonschema:"docker only: the stored credential that pulls a private FROM image, by id (list_registry_credentials); empty removes it. Omitted, it stays, unless repoUrl is sent, which removes it"`
	Region               *string          `json:"region,omitempty" jsonschema:"only to switch an image source to git, refused otherwise. Render region: frankfurt, ohio, oregon, singapore or virginia; default the one the source has. It is recorded and read back, and does not change where the build runs"`
	RootDir              *string          `json:"rootDir,omitempty" jsonschema:"the directory to build from, relative to the repository root and not starting with /; empty returns to the root"`
}

// UpdateBuildSourceRequest is Render's update-build-source body: each
// top-level field is a true patch.
type UpdateBuildSourceRequest struct {
	Name  *string              `json:"name,omitempty"`
	Git   *BuildSourceGitPatch `json:"git,omitempty"`
	Image *BuildSourceImage    `json:"image,omitempty"`
}

// buildSourceRuntimes is Render's git build source runtime enum.
var buildSourceRuntimes = []string{"docker", "elixir", "go", "node", "python", "ruby", "rust"}

// BuildSourceLimitCode refuses a build source past the workspace's ceiling.
const BuildSourceLimitCode = "BUILD_SOURCE_LIMIT"

// MaxBuildSourceLinkedServices is Render's per-Build-Source ceiling on linked
// services (index-C1TLYQNg.js, w36/m838).
const MaxBuildSourceLinkedServices = 150

// BuildSourceLinkedServicesLimitCode refuses linking another service to a build
// source that already has MaxBuildSourceLinkedServices linked services.
const BuildSourceLinkedServicesLimitCode = "BUILD_SOURCE_LINKED_SERVICES_LIMIT"

func errBuildSourceLinkedServicesLimit() error {
	return core.NewBadRequestError(BuildSourceLinkedServicesLimitCode,
		fmt.Sprintf("A Build Source can have at most %d linked services.", MaxBuildSourceLinkedServices),
		map[string]any{"limit": MaxBuildSourceLinkedServices})
}

// BuildSourceNameTakenCode refuses a name another build source in the
// workspace has: Render's Blueprint schema makes it unique, and a sync finds a
// carrier by it (ADR097 Blueprints §1, w9/m180 t004). A 409 conflict, as an
// env group's ENV_GROUP_NAME_EXISTS is; Render's create and update document
// no code for it.
const BuildSourceNameTakenCode = "BUILD_SOURCE_NAME_TAKEN"

// BuildSourcePartiallyLinkedCode reports a create that wrote its build source
// and linked some of its serviceIds before a later link failed.
const BuildSourcePartiallyLinkedCode = "BUILD_SOURCE_PARTIALLY_LINKED"

func errBuildSourceNameTaken(name string) error {
	return core.NewConflictError(BuildSourceNameTakenCode,
		fmt.Sprintf("a build source named %q already exists in this workspace", name), map[string]any{"name": name})
}

func (s *Service) resolveCarrierTenant(ctx context.Context, tenantID string) string {
	if tenantID != "" {
		return tenantID
	}
	resolved, _ := s.Tenant(ctx)
	return resolved
}

// checkBuildSourceName refuses name when another build source than selfID in
// tenantID has it, so a rename is refused before its CR patch. A create relies
// on the store's locked check (store.ErrBuildSourceNameTaken), which refuses
// before the row is written.
func (s *Service) checkBuildSourceName(ctx context.Context, tenantID, name, selfID string) error {
	tenantID = s.resolveCarrierTenant(ctx, tenantID)
	var list appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &list, tenantID); err != nil {
		return err
	}
	for i := range list.Items {
		a := &list.Items[i]
		if core.IsBuildSource(a) && core.NotFoundIfDeleting(a) == nil && a.Name != selfID && buildSourceName(a) == name {
			return errBuildSourceNameTaken(name)
		}
	}
	return nil
}

// CreateBuildSource is Render's create: a carrier built from git or named by
// an image. It builds once it exists, as a new service does.
func (s *Service) CreateBuildSource(ctx context.Context, req CreateBuildSourceRequest) (BuildSourceView, error) {
	ctx = core.WithWorkspace(ctx, req.OwnerID)
	// The one CreateBuildSourceEvent is written once the build source exists,
	// naming it: a create refused by validation, a link check or a link the
	// undo rolls back records none, while a denial is still recorded here
	// (w4/679).
	if err := s.Authorize(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate); err != nil {
		return BuildSourceView{}, err
	}
	var needed []core.KeyAction
	if len(req.EnvVars) > 0 || len(req.SecretFiles) > 0 {
		needed = append(needed, core.KeyBuildSourcesEnvSet)
	}
	if len(req.EnvGroupIDs) > 0 {
		needed = append(needed, core.KeyEnvGroupsManage, core.KeyEnvGroupsValues)
	}
	if len(req.ServiceIDs) > 0 {
		needed = append(needed, core.KeyServicesManage)
	}
	if err := s.RequireMissingKeyGrants(ctx, needed...); err != nil {
		return BuildSourceView{}, err
	}
	targetTenantID, _ := s.Tenant(ctx)
	if targetTenantID != "" {
		ctx = core.WithWorkspace(ctx, targetTenantID)
	}
	if req.invalid != nil {
		return BuildSourceView{}, req.invalid
	}
	// Validation first (authorization and its key grants already ran above):
	// a bad name, git/image shape, env seeding, runtime, repo, docker
	// context, image URL or owner, or region is a 400 on its own merits,
	// never masked by the billing refusal a valid create meets below, as
	// an invalid custom domain does (#488).
	trimmedName, err := core.TrimmedLabel(req.Name)
	if err != nil {
		return BuildSourceView{}, err
	}
	req.Name = trimmedName
	switch {
	case req.Name == "":
		return BuildSourceView{}, fmt.Errorf("%w: name is required", core.ErrBadRequest)
	case (req.Git == nil) == (req.Image == nil):
		return BuildSourceView{}, fmt.Errorf("%w: exactly one of git or image is required", core.ErrBadRequest)
	case req.Image != nil && (len(req.EnvVars) > 0 || len(req.SecretFiles) > 0 || len(req.EnvGroupIDs) > 0):
		// Render: the build-time environment is only valid for git sources;
		// the request fails if any is provided with image.
		return BuildSourceView{}, fmt.Errorf("%w: envVars, secretFiles and envGroupIds are only valid for git build sources", core.ErrBadRequest)
	}
	env, err := toEnvVars(req.EnvVars)
	if err != nil {
		return BuildSourceView{}, err
	}
	create := CreateRequest{OwnerID: cmp.Or(req.OwnerID, targetTenantID), Type: appv1alpha1.TypeBackgroundWorker, Env: env}
	for _, f := range req.SecretFiles {
		create.SecretFiles = append(create.SecretFiles, core.SecretFile{Name: f.Name, Content: f.Content})
	}
	if g := req.Git; g != nil {
		if !slices.Contains(buildSourceRuntimes, g.Runtime) {
			return BuildSourceView{}, fmt.Errorf("%w: git.runtime must be one of %s", core.ErrBadRequest, strings.Join(buildSourceRuntimes, "|"))
		}
		if strings.TrimSpace(g.RepoURL) == "" {
			return BuildSourceView{}, fmt.Errorf("%w: git.repoUrl is required", core.ErrBadRequest)
		}
		if g.Runtime != "docker" {
			switch {
			case strings.TrimSpace(g.DockerfilePath) != "":
				return BuildSourceView{}, errDockerRuntimeOnly("git.dockerfilePath")
			case g.DockerContext != "":
				return BuildSourceView{}, errDockerRuntimeOnly("git.dockerContext")
			}
		}
		create.Repo, create.Branch, create.Runtime, create.BuildCommand = g.RepoURL, g.Branch, g.Runtime, g.BuildCommand
		create.DockerfilePath, create.DockerContext, create.RootDir = g.DockerfilePath, g.DockerContext, g.RootDir
		create.BuildFilter, create.RegistryCredentialID, create.Region = g.BuildFilter, g.RegistryCredentialID, g.Region
	} else {
		if strings.TrimSpace(req.Image.ImageURL) == "" {
			return BuildSourceView{}, fmt.Errorf("%w: image.imageUrl is required", core.ErrBadRequest)
		}
		tenantID, _ := s.Tenant(ctx)
		if err := checkBuildSourceImageOwner(req.Image.OwnerID, cmp.Or(strings.TrimSpace(req.OwnerID), tenantID)); err != nil {
			return BuildSourceView{}, err
		}
		create.Image, create.RegistryCredentialID = req.Image.ImageURL, req.Image.RegistryCredentialID
	}
	if err := resourcemeta.CheckRequestedRegion(create.Region); err != nil {
		return BuildSourceView{}, err
	}
	// The carrier's create checks these too, but only after this first
	// billing check. Report invalid Git environment variables here.
	if err := checkSpecEnv(create.Env); err != nil {
		return BuildSourceView{}, err
	}
	if err := s.RequireBillingMutation(ctx, targetTenantID); err != nil {
		return BuildSourceView{}, err
	}
	native := req.Git != nil && blueprintNativeRuntime(req.Git.Runtime)
	links, err := s.checkBuildSourceCreateLinks(ctx, targetTenantID, req.ServiceIDs, native)
	if err != nil {
		return BuildSourceView{}, err
	}
	groups, err := s.buildSourceCreateGroups(ctx, req.EnvGroupIDs)
	if err != nil {
		return BuildSourceView{}, err
	}
	id, carrier, err := s.createBuildSourceCarrier(ctx, create, req.Name, req.ProjectID)
	if err != nil {
		return BuildSourceView{}, err
	}
	// Undoing a create that is never recorded records no delete either.
	undoCtx := core.WithDeferredAllowedWriteAudit(ctx)
	// The group links only touch the carrier: a refusal there (an env group
	// scoped to an environment, which Render refuses) deletes it again, so the
	// create writes nothing. The service links were checked above.
	for _, g := range groups {
		if err := s.EnvGroups.LinkEnvGroup(core.WithBuildSources(ctx), g, id); err != nil {
			if undo := s.DeleteBuildSource(undoCtx, id); undo != nil {
				log.Printf("apps: delete build source %s after a refused env group link: %v", id, undo)
			}
			return BuildSourceView{}, fmt.Errorf("linking env group %q: %w", g, err)
		}
	}
	// A build source is an App carrier, so its target is the service-kind
	// one its update and delete rows name; the per-service events feed reads
	// only its own verbs, never this one.
	recordCreated := func() {
		s.RecordAllowedWrite(ctx, "apps.CreateBuildSource", core.RelCanCreate, s.WorkspaceOrDefault(ctx), core.ServiceTarget(id), req.Name)
	}
	// Every service link was checked above, so a failure here is transient.
	// Before any link lands, the carrier is deleted again and a retry starts
	// clean; a link rewrites the service's own source, which no undo can
	// restore, so after one the source stays and the error names what linked.
	for i, service := range links {
		if _, err := s.LinkBuildSource(ctx, service, id, nil, false); err != nil {
			if i == 0 {
				if undo := s.DeleteBuildSource(undoCtx, id); undo != nil {
					log.Printf("apps: delete build source %s after a failed service link: %v", id, undo)
				}
				return BuildSourceView{}, fmt.Errorf("linking service %s: %w", service, err)
			}
			// The build source exists and stays, so its create is recorded.
			recordCreated()
			return BuildSourceView{}, core.NewConflictError(BuildSourcePartiallyLinkedCode,
				fmt.Sprintf("build source %s was created and linked to %s; linking service %s failed: %v", id, strings.Join(links[:i], ", "), service, err),
				map[string]any{"buildSourceId": id, "linkedServiceIds": links[:i], "failedServiceId": service})
		}
	}
	recordCreated()
	// The carrier is already stored in Postgres and Kubernetes, so its answer is
	// a 201: GetBuildSource would refuse a token without bex.read (w36/037). The
	// reread picks up what an env group link changed, and a post-create informer
	// cache miss leaves the carrier as created (w33/018, w36/m836 t001).
	if err := core.RereadApp(ctx, s.Client, carrier); err != nil {
		log.Printf("apps: reread created build source %s: %v", id, err)
	}
	return s.buildSourceView(ctx, carrier)
}

// checkBuildSourceCreateLinks checks each service a create links before the
// carrier exists, so a refused link writes nothing: linkableService's checks
// plus Render's start-command rule for a source that is native or not. A
// service links whatever region it and the source name: builds and services
// run in one data center, so a region partitions nothing (ADR128, w10/m1020),
// where Render answers 400 build_source_region_mismatch.
func (s *Service) checkBuildSourceCreateLinks(ctx context.Context, targetTenantID string, serviceIDs []string, native bool) ([]string, error) {
	if len(serviceIDs) > MaxBuildSourceLinkedServices {
		return nil, errBuildSourceLinkedServicesLimit()
	}
	seen := map[string]bool{}
	for i, id := range serviceIDs {
		if seen[id] {
			return nil, fmt.Errorf("%w: serviceIds contains a duplicate service id at index %d", core.ErrBadRequest, i)
		}
		seen[id] = true
		a, err := s.linkableService(ctx, id)
		if err != nil {
			return nil, core.AtEntry("serviceIds", i, err)
		}
		if targetTenantID != "" && a.Labels[core.LabelTenant] != targetTenantID {
			return nil, fmt.Errorf("%w: serviceIds[%d] does not name a service in this workspace", core.ErrBadRequest, i)
		}
		existing := linkStartCommand(a.Spec.Type, a.Spec.StartCommand, a.Spec.Command)
		if _, err := buildSourceLinkCommand(native, nil, false, existing, "being created", bothCommands); err != nil {
			return nil, core.AtEntry("serviceIds", i, err)
		}
	}
	return serviceIDs, nil
}

// linkableService authorizes linking service name to a build source and
// checks what every link requires of it: it is not in a protected
// environment (linking repoints what it runs, the rule a repo or image change
// follows, w4/m126, w8/187) and its type builds from a build source.
func (s *Service) linkableService(ctx context.Context, name string) (*appv1alpha1.App, error) {
	a, err := s.AuthorizeApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, name)
	if err != nil {
		return nil, err
	}
	// PATCH with a build source is the same update-service deploy row: once
	// authorized, it spends the service's bucket (core.SettleDeployRowSpend).
	if err := core.SettleDeployRowSpend(ctx, s.ServiceDeployRate, s.Now(), core.AppPublicID(a)); err != nil {
		return nil, err
	}
	if err := s.requireUnprotected(ctx, a, "repoint"); err != nil {
		return nil, err
	}
	if err := linkableType(a.Spec.Type); err != nil {
		return nil, err
	}
	return a, nil
}

func linkableType(svcType string) error {
	if !slices.Contains(buildSourceLinkTypes, svcType) {
		return fmt.Errorf("%w: a %s cannot build from a build source", core.ErrBadRequest, svcType)
	}
	return nil
}

// buildSourceCreateGroups resolves a create's envGroupIds to the names the
// link writes by, refusing an id that names no env group in the workspace
// before anything is written.
func (s *Service) buildSourceCreateGroups(ctx context.Context, groupIDs []string) ([]string, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	if s.EnvGroups == nil {
		return nil, fmt.Errorf("%w: env groups need the secret store", core.ErrUnavailable)
	}
	byName, err := s.EnvGroups.GroupIDsByName(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(byName))
	for name, id := range byName {
		names[id] = name
	}
	var out []string
	for i, id := range groupIDs {
		name, ok := names[id]
		if !ok {
			return nil, fmt.Errorf("%w: envGroupIds[%d] does not name an env group in this workspace", core.ErrBadRequest, i)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// createBuildSourceCarrier creates the carrier of build source name, scoped to
// projectID, from create's source and build fields, and returns its id and
// stored App snapshot.
func (s *Service) createBuildSourceCarrier(ctx context.Context, create CreateRequest, name, projectID string) (string, *appv1alpha1.App, error) {
	id := ids.New(ids.BuildSource)
	create.Name = id
	create.buildSource = &buildSourceCreate{id: id, name: name, scopeProjectID: projectID}
	if err := resourcemeta.CheckRequestedRegion(create.Region); err != nil {
		return "", nil, err
	}
	if err := s.checkBuildSourceProject(ctx, projectID); err != nil {
		return "", nil, err
	}
	if _, err := s.create(ctx, create); err != nil {
		if errors.Is(err, store.ErrBuildSourceNameTaken) {
			return "", nil, errBuildSourceNameTaken(name)
		}
		return "", nil, err
	}
	return id, create.buildSource.created, nil
}

// checkBuildSourceProject refuses a project scope outside the workspace.
func (s *Service) checkBuildSourceProject(ctx context.Context, projectID string) error {
	if projectID == "" {
		return nil
	}
	getter, ok := s.Store.(interface {
		GetProject(ctx context.Context, id string) (store.Project, error)
	})
	if !ok {
		return fmt.Errorf("%w: projectId is not supported without the control plane", core.ErrBadRequest)
	}
	tenantID, _ := s.Tenant(ctx)
	p, err := getter.GetProject(ctx, projectID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.MapError(err)
	}
	if err != nil || p.TenantID != tenantID {
		return fmt.Errorf("%w: projectId does not name a project in this workspace", core.ErrBadRequest)
	}
	return nil
}

// buildSourceCeilingRoom returns how many more build sources tenantID's plan
// allows, along with the plan's ceiling, or ok=false when the store does not
// track tenants/build-source counts.
func (s *Service) buildSourceCeilingRoom(ctx context.Context, tenantID string) (room, limit int64, ok bool, err error) {
	counter, hasCounter := s.Store.(interface {
		CountBuildSourcesForTenant(context.Context, string) (int, error)
		GetTenant(context.Context, string) (store.Tenant, error)
	})
	if !hasCounter || tenantID == "" {
		return 0, 0, false, nil
	}
	tenant, err := counter.GetTenant(ctx, tenantID)
	if err != nil {
		return 0, 0, false, err
	}
	existing, err := counter.CountBuildSourcesForTenant(ctx, tenantID)
	if err != nil {
		return 0, 0, false, err
	}
	limit = store.QuotaCapsForPlan(tenant.Plan).BuildSources
	return limit - int64(existing), limit, true, nil
}

// checkBuildSourceCeiling refuses a build source past the plan's ceiling.
func (s *Service) checkBuildSourceCeiling(ctx context.Context, tenantID string) error {
	room, limit, ok, err := s.buildSourceCeilingRoom(ctx, tenantID)
	if err != nil || !ok {
		return err
	}
	if room <= 0 {
		return errBuildSourceLimit(limit)
	}
	return nil
}

func errBuildSourceLimit(limit int64) error {
	return core.NewBadRequestError(BuildSourceLimitCode,
		fmt.Sprintf("this workspace already has %d build sources, the limit for its plan", limit),
		map[string]any{"limit": limit})
}

// buildSourceApp authorizes relation on build source id. Unexported so the
// audit verb walk names the exported verb calling it.
func (s *Service) buildSourceApp(ctx context.Context, relation, id string) (context.Context, *appv1alpha1.App, error) {
	ctx = core.WithBuildSources(ctx)
	a, err := core.BuildSourceOrNotFound(s.AuthorizeApp(ctx, relation, id))
	return ctx, a, err
}

// GetBuildSource returns one build source.
func (s *Service) GetBuildSource(ctx context.Context, id string) (BuildSourceView, error) {
	ctx, a, err := s.buildSourceApp(ctx, core.RelCanView, id)
	if err != nil {
		return BuildSourceView{}, err
	}
	return s.buildSourceView(ctx, a)
}

// parseBuildSourceFilter reads Render's list-build-sources filters, get
// returning each by its Render name (projectId, createdBefore, …) as nil when
// omitted, so a bound sent empty is refused like any other malformed one.
func parseBuildSourceFilter(names []string, get func(string) *string) (BuildSourceFilter, error) {
	// A blank name is dropped and the others are taken as sent, as REST reads
	// its pieces on every surface (core.ListValues, w6/414).
	f := BuildSourceFilter{Names: core.ListValues(names)}
	if p := get("projectId"); p != nil {
		f.ProjectID = *p
	}
	// Render's filter parser words a time that does not parse
	// (core.FilterFieldTimes, w6/417).
	parsed, err := core.FilterFieldTimes.ParseArgs(
		[]string{"createdBefore", "createdAfter", "updatedBefore", "updatedAfter"},
		[]*string{get("createdBefore"), get("createdAfter"), get("updatedBefore"), get("updatedAfter")})
	if err != nil {
		return BuildSourceFilter{}, err
	}
	f.CreatedBefore, f.CreatedAfter, f.UpdatedBefore, f.UpdatedAfter = parsed[0], parsed[1], parsed[2], parsed[3]
	return f, nil
}

// listBuildSourcesRaw authorizes the workspace first, then parses and validates
// the caller's query filters so unauthorized callers receive 403 before 400.
func (s *Service) listBuildSourcesRaw(ctx context.Context, ownerID string, names []string, get func(string) *string) ([]BuildSourceView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(ctx, "apps.ListBuildSources", core.RelCanView); err != nil {
		return nil, err
	}
	f, err := parseBuildSourceFilter(names, get)
	if err != nil {
		return nil, err
	}
	return s.listBuildSourcesAuthorized(ctx, f)
}

// listBuildSourcesPageRaw is one page of listBuildSourcesRaw, authorizing the
// workspace before validating limit or filter parameters.
func (s *Service) listBuildSourcesPageRaw(ctx context.Context, ownerID string, names []string, get func(string) *string, after string, parseLimit func() (int, error)) ([]BuildSourceView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.AuthorizeAs(ctx, "apps.ListBuildSources", core.RelCanView); err != nil {
		return nil, err
	}
	if err := core.CheckBareCursor(after, nil, ids.BuildSource); err != nil {
		return nil, err
	}
	limit, err := parseLimit()
	if err != nil {
		return nil, err
	}
	f, err := parseBuildSourceFilter(names, get)
	if err != nil {
		return nil, err
	}
	views, err := s.listBuildSourcesAuthorized(ctx, f)
	if err != nil {
		return nil, err
	}
	return core.StablePage(views, after, limit, true, func(v BuildSourceView) string { return v.ID }), nil
}

func toBuildSourceList(views []BuildSourceView) []buildSourceWithCursor {
	out := make([]buildSourceWithCursor, len(views))
	for i, v := range views {
		out[i] = buildSourceWithCursor{BuildSource: v, Cursor: v.ID}
	}
	return out
}

// BuildSourceFilter is Render's list-build-sources query.
type BuildSourceFilter struct {
	Names                                                    []string
	ProjectID                                                string
	CreatedBefore, CreatedAfter, UpdatedBefore, UpdatedAfter time.Time
}

// ListBuildSources lists the workspace's build sources matching f.
func (s *Service) ListBuildSources(ctx context.Context, ownerID string, f BuildSourceFilter) ([]BuildSourceView, error) {
	ctx = core.WithWorkspace(ctx, ownerID)
	if err := s.Authorize(ctx, core.RelCanView); err != nil {
		return nil, err
	}
	return s.listBuildSourcesAuthorized(ctx, f)
}

func (s *Service) listBuildSourcesAuthorized(ctx context.Context, f BuildSourceFilter) ([]BuildSourceView, error) {
	tenantID, _ := s.Tenant(ctx)
	var list appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &list, tenantID); err != nil {
		return nil, err
	}
	var carriers []*appv1alpha1.App
	var views []BuildSourceView
	for i := range list.Items {
		a := &list.Items[i]
		if !core.IsBuildSource(a) || core.NotFoundIfDeleting(a) != nil {
			continue
		}
		v, err := s.buildSourceViewBase(ctx, a)
		if err != nil {
			return nil, err
		}
		if buildSourceMatches(v, f) {
			carriers = append(carriers, a)
			views = append(views, v)
		}
	}
	if len(views) == 0 {
		return views, nil
	}
	if !s.CanDecisionOn(ctx, core.RelCanViewActivity, core.WorkspaceObject(s.WorkspaceOrDefault(ctx))).Allowed() {
		return views, nil
	}
	appIDs := make([]string, len(views))
	for i, v := range views {
		appIDs[i] = v.ID
	}
	latest, err := s.latestDeploysByApp(ctx, appIDs)
	if err != nil {
		return nil, err
	}
	for i, a := range carriers {
		if d, ok := latest[views[i].ID]; ok {
			views[i].LatestBuild = buildSourceLatestBuild(a, d)
		}
	}
	return views, nil
}

func buildSourceMatches(v BuildSourceView, f BuildSourceFilter) bool {
	if len(f.Names) > 0 && !slices.Contains(f.Names, v.Name) {
		return false
	}
	if f.ProjectID != "" && v.ProjectID != f.ProjectID {
		return false
	}
	created, _ := time.Parse(time.RFC3339, v.CreatedAt)
	updated, _ := time.Parse(time.RFC3339, v.UpdatedAt)
	switch {
	case !f.CreatedBefore.IsZero() && !created.Before(f.CreatedBefore),
		!f.CreatedAfter.IsZero() && !created.After(f.CreatedAfter),
		!f.UpdatedBefore.IsZero() && !updated.Before(f.UpdatedBefore),
		!f.UpdatedAfter.IsZero() && !updated.After(f.UpdatedAfter):
		return false
	}
	return true
}

// buildSourceView renders a carrier as Render's build source object, including
// its latest build for callers with activity visibility (w36/m835 t004).
func (s *Service) buildSourceView(ctx context.Context, a *appv1alpha1.App) (BuildSourceView, error) {
	out, err := s.buildSourceViewBase(ctx, a)
	if err != nil {
		return BuildSourceView{}, err
	}
	if !s.CanDecisionOn(ctx, core.RelCanViewActivity, core.WorkspaceObject(cmp.Or(a.Labels[core.LabelTenant], s.WorkspaceOrDefault(ctx)))).Allowed() {
		return out, nil
	}
	latest, err := s.latestDeploysByApp(ctx, []string{out.ID})
	if err != nil {
		return BuildSourceView{}, err
	}
	if d, ok := latest[out.ID]; ok {
		out.LatestBuild = buildSourceLatestBuild(a, d)
	}
	return out, nil
}

// buildSourceViewBase renders a carrier without loading its latest build so
// ListBuildSources can batch that lookup across all matching carriers in one query.
func (s *Service) buildSourceViewBase(ctx context.Context, a *appv1alpha1.App) (BuildSourceView, error) {
	v := s.view(a)
	out := BuildSourceView{
		ID: v.ID, Name: buildSourceName(a), OwnerID: v.OwnerID,
		CreatedAt: v.CreatedAt, UpdatedAt: cmp.Or(v.UpdatedAt, v.CreatedAt),
		ServiceLinks: []BuildSourceServiceLink{}, DataCenter: v.DataCenter,
	}
	if a.Spec.Image != "" {
		out.Image = &BuildSourceImage{OwnerID: v.OwnerID, ImageURL: a.Spec.Image, RegistryCredentialID: v.RegistryCredentialID}
	} else {
		out.Git = &BuildSourceGit{RepoURL: v.Repo, Branch: v.Branch, BuildCommand: v.BuildCommand, BuildFilter: v.BuildFilter,
			DockerContext: v.DockerContext, DockerfilePath: v.DockerfilePath, Runtime: v.Runtime,
			RegistryCredentialID: v.RegistryCredentialID, Region: v.Region, RootDir: v.RootDir}
	}
	lister, ok := s.Store.(interface {
		ListBuildSourceLinks(context.Context, string) ([]store.App, error)
		GetApp(context.Context, string) (store.App, error)
	})
	if s.Store == nil || !ok {
		return out, nil
	}
	if row, err := lister.GetApp(ctx, out.ID); err == nil {
		out.ProjectID = row.ScopeProjectID
	}
	links, err := lister.ListBuildSourceLinks(ctx, out.ID)
	if err != nil {
		return BuildSourceView{}, err
	}
	for _, l := range links {
		out.ServiceLinks = append(out.ServiceLinks, BuildSourceServiceLink{ID: l.ID, Name: cmp.Or(l.DisplayName, l.Name)})
	}
	return out, nil
}

// latestDeploysByApp loads the newest deploy row per app in appIDs, using
// PGStore's single-query batch read when available and falling back to
// per-app ListDeploys(Limit: 1) for minimal test doubles.
func (s *Service) latestDeploysByApp(ctx context.Context, appIDs []string) (map[string]store.Deploy, error) {
	if s.Store == nil || len(appIDs) == 0 {
		return nil, nil
	}
	if batch, ok := s.Store.(interface {
		LatestDeploysByApp(context.Context, []string) (map[string]store.Deploy, error)
	}); ok {
		return batch.LatestDeploysByApp(ctx, appIDs)
	}
	lister, ok := s.Store.(interface {
		ListDeploys(context.Context, string, store.DeployFilter) ([]store.Deploy, error)
	})
	if !ok {
		return nil, nil
	}
	out := make(map[string]store.Deploy, len(appIDs))
	for _, id := range appIDs {
		rows, err := lister.ListDeploys(ctx, id, store.DeployFilter{Limit: 1})
		if err != nil {
			return nil, err
		}
		if len(rows) > 0 {
			out[id] = rows[0]
		}
	}
	return out, nil
}

func buildSourceLatestBuild(a *appv1alpha1.App, d store.Deploy) *BuildSourceLatestBuild {
	if d.ID == "" {
		return nil
	}
	buildID, ok := ids.Rekind(ids.Build, d.ID)
	if !ok {
		return nil
	}
	status := store.BuildRunStatus(d.Status)
	if !store.DeployGitBacked(d.Repo, d.Commit, d.Runtime, d.Image, a != nil && a.Spec.Repo != "") {
		status = store.BuildRunSucceeded
	}
	createdAt := ""
	if !d.CreatedAt.IsZero() {
		createdAt = d.CreatedAt.UTC().Format(time.RFC3339Nano)
	}
	updated := cmp.Or(d.UpdatedAt, d.CreatedAt)
	updatedAt := ""
	if !updated.IsZero() {
		updatedAt = updated.UTC().Format(time.RFC3339Nano)
	}
	return &BuildSourceLatestBuild{
		ID:        buildID,
		Status:    status,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}
}

// UpdateBuildSource is Render's update: each top-level field is a true patch,
// saved without building (a build is triggered separately). Every field is
// validated before anything is written, and the edit lands as one untracked
// patch marked source-pending when source/build settings change, so the
// operator keeps the current build until a build is triggered — no deploy row,
// no build. A new image is the exception: it needs no build, and Render's
// trigger-build refuses an image source, so nothing would ever release it
// (w34-routine/616). It is current at once (saveSourceImage). Either way no
// linked service deploys; each takes the source's build with its next deploy.
func (s *Service) UpdateBuildSource(ctx context.Context, id string, req UpdateBuildSourceRequest) (BuildSourceView, error) {
	ctx, a, err := s.buildSourceApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, id)
	if err != nil {
		return BuildSourceView{}, err
	}
	tenantID := a.Labels[core.LabelTenant]
	if tenantID != "" {
		ctx = core.WithWorkspace(ctx, tenantID)
	}
	if req.Git != nil && req.Image != nil {
		return BuildSourceView{}, fmt.Errorf("%w: git and image are mutually exclusive", core.ErrBadRequest)
	}
	oldName := buildSourceName(a)
	name, err := s.updateBuildSourceName(ctx, a, tenantID, oldName, req)
	if err != nil {
		return BuildSourceView{}, err
	}
	nameChanged := name != "" && name != oldName
	patch, build, targetRegion, err := buildSourcePatch(a, req)
	if err != nil {
		return BuildSourceView{}, err
	}
	next, sourceChanged, err := s.checkSourcePatch(ctx, a, patch)
	if err != nil {
		return BuildSourceView{}, err
	}
	probe := a.DeepCopy()
	if sourceChanged {
		next.applySourceChange(probe)
	}
	if err := build.apply(probe); err != nil {
		return BuildSourceView{}, err
	}
	if targetRegion != "" {
		resourcemeta.StampRegion(probe, targetRegion)
	}
	if buildSourceNative(probe.Spec) != buildSourceNative(a.Spec) {
		field := "git.runtime"
		if req.Image != nil {
			field = "image"
		}
		if err := s.checkBuildSourceUpdateLinks(ctx, a, probe, tenantID, field); err != nil {
			return BuildSourceView{}, err
		}
	}
	regionChanged := targetRegion != "" && targetRegion != a.GetAnnotations()[resourcemeta.AnnotRegion]
	buildChanged := sourceChanged || !equalBuildSettings(probe.Spec, a.Spec) || regionChanged
	if !nameChanged && !buildChanged {
		return s.buildSourceView(ctx, a)
	}
	imageBacked := buildChanged && core.IsImageBuildSource(probe)
	// A source that has not built yet takes a new image into its first build,
	// and a suspended one releases nothing.
	newImage := imageBacked && probe.Spec.Image != a.Spec.Image && core.CurrentBuild(a) != "" && !a.Spec.Suspended
	pullSecret, err := s.updateBuildSourcePrepareImage(ctx, a, probe, imageBacked, newImage)
	if err != nil {
		return BuildSourceView{}, err
	}
	// Commit a rename before mutating live source or marking source-pending so
	// a concurrent 409 BUILD_SOURCE_NAME_TAKEN leaves the source intact.
	if err := s.updateBuildSourceRename(ctx, id, name, nameChanged); err != nil {
		return BuildSourceView{}, err
	}
	if err := s.updateBuildSourceHoldSource(ctx, a, id, next, buildChanged, sourceChanged); err != nil {
		return BuildSourceView{}, err
	}
	oldCloneSecret, repoChanged := a.Spec.CloneSecret, sourceChanged && next.repo != a.Spec.Repo
	save := s.patchUntracked
	switch {
	case newImage:
		save = s.saveSourceImage
	case buildChanged:
		save = s.patchHeldSource
	}
	if _, err := save(ctx, a, func(app *appv1alpha1.App) {
		if sourceChanged {
			next.applySourceChange(app)
			// Git-backed carriers auto-build on matching pushes (ADR097 § Git-push
			// auto-builds); keep spec.autoDeploy aligned across image↔git switches.
			app.Spec.AutoDeploy = app.Spec.Repo != ""
		}
		if imageBacked {
			app.Spec.ExternalRegistryPullSecret = pullSecret
		}
		if buildChanged {
			_ = build.apply(app) // validated on the probe above
			if targetRegion != "" {
				resourcemeta.StampRegion(app, targetRegion)
			}
		}
		if nameChanged {
			app.Spec.DisplayName = name
		}
	}); err != nil {
		return BuildSourceView{}, err
	}
	if repoChanged && oldCloneSecret != "" {
		if err := s.deleteCloneSecret(ctx, a.Namespace, a.Name); err != nil {
			log.Printf("apps: clear stale clone secret for build source %s: %v", id, err)
		}
	}
	if buildChanged {
		s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetSourceAndRegistryCredential)
	} else if nameChanged {
		s.RecordDisplayNameChanged(ctx, a, oldName, name)
	}
	// Not GetBuildSource: it would answer 403 to a token without bex.read, whose
	// edit is already live (w36/037).
	return s.buildSourceView(ctx, a)
}

// updateBuildSourceName validates the name an update requests, "" when it
// sends none, and checks a new one is free in the workspace.
func (s *Service) updateBuildSourceName(ctx context.Context, a *appv1alpha1.App, tenantID, oldName string, req UpdateBuildSourceRequest) (name string, err error) {
	if req.Name != nil {
		name, err = core.TrimmedLabel(*req.Name)
		if err != nil {
			return "", err
		}
		if name == "" {
			return "", fmt.Errorf("%w: name cannot be empty", core.ErrBadRequest)
		}
		if name != oldName {
			if err := s.checkBuildSourceName(ctx, tenantID, name, a.Name); err != nil {
				return "", err
			}
		}
	}
	return name, nil
}

// updateBuildSourcePrepareImage readies an image-backed update before any
// write: it ensures the pull Secret, returned, and waits for the operator to
// adopt the build ahead of a new image.
func (s *Service) updateBuildSourcePrepareImage(ctx context.Context, a, probe *appv1alpha1.App, imageBacked, newImage bool) (pullSecret string, err error) {
	if imageBacked {
		// The linked services pull with this Secret. A Git source's build
		// trigger writes its own, and an image source has no build to trigger.
		if pullSecret, err = s.ensureExternalRegistryPullSecret(ctx, probe); err != nil {
			return "", err
		}
	}
	if newImage {
		// Before any write, so a request that ends while it waits saves nothing.
		lister, _ := s.Store.(rollout.DeployLister)
		if err := rollout.AwaitAdoption(ctx, s.Client, lister, a, 0); err != nil {
			return "", err
		}
	}
	return pullSecret, nil
}

// updateBuildSourceRename commits an update's new name to the store.
func (s *Service) updateBuildSourceRename(ctx context.Context, id, name string, nameChanged bool) error {
	if nameChanged && s.Store != nil {
		if err := s.Store.SetAppDisplayName(ctx, id, name); err != nil {
			if errors.Is(err, store.ErrBuildSourceNameTaken) {
				return errBuildSourceNameTaken(name)
			}
			return err
		}
	}
	return nil
}

// updateBuildSourceHoldSource marks a build-changing update source-pending and
// writes a changed source to the store's source of truth.
func (s *Service) updateBuildSourceHoldSource(ctx context.Context, a *appv1alpha1.App, id string, next sourceFields, buildChanged, sourceChanged bool) error {
	if buildChanged {
		if err := s.markSourcePending(ctx, a); err != nil {
			return err
		}
		if sourceChanged && s.Store != nil {
			if _, err := s.Store.SetAppSource(ctx, id, next.repo, next.image, next.branch, clonePtr(next.registryCredentialID)); err != nil {
				return fmt.Errorf("update source of truth: %w", err)
			}
			s.recordGitHubRepoID(ctx, id, next)
		}
	}
	return nil
}

// saveSourceImage is the App write of an edit that gives a built carrier
// another image: the image's own build, released and recorded like the one a
// create opens, with nothing to run. No linked service deploys it
// (BuildDeployScopeNone): Render's update "does not build", and only a build
// deploys the services with auto-deploy on. The caller has waited for the
// operator to adopt the build ahead, as before any release.
func (s *Service) saveSourceImage(ctx context.Context, a *appv1alpha1.App, mutate func(*appv1alpha1.App)) (AppView, error) {
	var release int64
	err := rollout.PatchAppLocked(ctx, s.Client, a, func(a *appv1alpha1.App) error {
		if err := core.NotFoundIfDeleting(a); err != nil {
			return err
		}
		release = a.Generation + 1
		s.applyChange(a, mutate)
		resourcemeta.StampRelease(a, release, s.Now())
		a.Spec.RestartedAt = s.Now().UTC().Format(time.RFC3339Nano)
		return nil
	})
	if mapped, ok := core.InvalidFieldsError(err); ok {
		return AppView{}, mapped
	}
	if err != nil {
		return AppView{}, err
	}
	s.recordRelease(store.WithBuildDeployScope(ctx, store.BuildDeployScopeNone), a, store.TriggerAPI, release, store.CommitInfo{}, s.ActingSubject(ctx))
	return s.view(a), nil
}

// checkBuildSourceUpdateLinks verifies every service currently linked to build
// source a remains compatible after a native↔Docker/image runtime transition
// (buildSourceStartRule), which the request's field makes. No command fits both
// sides: a native source's service needs one, sent as startCommand, and a
// container's takes one only as dockerCommand. An image→git switch keeps every
// link whatever region the source and each service name (ADR128, w10/m1020).
func (s *Service) checkBuildSourceUpdateLinks(ctx context.Context, a, probe *appv1alpha1.App, tenantID, field string) error {
	tenantID = s.resolveCarrierTenant(ctx, tenantID)
	var list appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &list, tenantID); err != nil {
		return err
	}
	native := buildSourceNative(probe.Spec)
	for _, svc := range core.ServiceApps(list.Items) {
		if !svc.DeletionTimestamp.IsZero() || svc.Spec.BuildSource == nil || svc.Spec.BuildSource.Name != a.Name {
			continue
		}
		if native || strings.TrimSpace(linkStartCommand(svc.Spec.Type, svc.Spec.StartCommand, svc.Spec.Command)) != "" {
			return errLinkedServiceKeepsRuntime(field, core.AppPublicID(&svc), native)
		}
	}
	return nil
}

// errLinkedServiceKeepsRuntime refuses field, the setting that would switch a
// build source to a native runtime or away from one, while service id is
// linked. No command given to the service first would let it through, so the
// advice is to move its link (w34-routine/631).
func errLinkedServiceKeepsRuntime(field, id string, native bool) error {
	runtime, back := "a Docker or image runtime, which takes no startCommand", "without one"
	if native {
		runtime, back = "a native runtime, which needs each service's startCommand", "with one"
	}
	return core.NewBadRequestError("BUILD_SOURCE_COMMAND_INCOMPATIBLE", fmt.Sprintf(
		"service %s is linked to this build source, so %s cannot switch it to %s. Link the service to another build source, change this one, then link the service back %s",
		id, field, runtime, back), map[string]any{"field": field, "serviceId": id})
}

// buildSettings are the git build fields a build source patch may change.
type buildSettings struct {
	runtime, buildCommand, dockerfilePath, dockerContext, rootDir *string
	buildFilter                                                   *BuildFilterView
}

// apply writes the settings onto a's spec, resolving a runtime to its builder
// and judging and storing the paths as create does: the Root Directory, the
// Dockerfile path and the Docker context are relative paths inside the
// repository, and the context is stored relative to the Root Directory,
// rebased when only the Root Directory moves (w8/294).
func (b buildSettings) apply(a *appv1alpha1.App) error {
	if b.buildCommand != nil {
		a.Spec.BuildCommand = *b.buildCommand
	}
	if b.dockerfilePath != nil {
		path := strings.TrimSpace(*b.dockerfilePath)
		if err := checkRepoPath("git.dockerfilePath", path); err != nil {
			return err
		}
		if !sameDockerfilePath(a.Spec, path) {
			a.Spec.DockerfilePath = path
		}
	}
	if b.dockerContext != nil {
		if err := checkDockerContextPath("git.dockerContext", *b.dockerContext); err != nil {
			return err
		}
	}
	if b.rootDir != nil {
		rootDir := store.NormalizeRootDir(*b.rootDir)
		if err := checkRepoPath("git.rootDir", rootDir); err != nil {
			return err
		}
		a.Spec.DockerContext = rebaseDockerContext(a.Spec.RootDir, rootDir, a.Spec.DockerContext)
		a.Spec.RootDir = rootDir
	}
	if b.dockerContext != nil {
		a.Spec.DockerContext = storedDockerContext(a.Spec.RootDir, *b.dockerContext)
	}
	if b.buildFilter != nil {
		filter, err := normalizeBuildFilter(b.buildFilter)
		if err != nil {
			return err
		}
		a.Spec.BuildFilter = filter
	}
	if b.runtime != nil {
		runtime, builder, err := resolveBuildStrategy(appv1alpha1.TypeBackgroundWorker, CreateRequest{
			Runtime: *b.runtime, Repo: a.Spec.Repo, Image: a.Spec.Image, BuildCommand: a.Spec.BuildCommand,
			buildSource: &buildSourceCreate{},
		})
		if err != nil {
			return err
		}
		a.Spec.Runtime, a.Spec.Builder = runtime, builder
		// A switch to Docker drops the build command the native build ran,
		// as a service's runtime change does (applyRuntimeChange); one sent
		// with the switch is refused below (w33/m972).
		if runtime == "docker" && b.buildCommand == nil {
			a.Spec.BuildCommand = ""
		}
		// A switch off Docker drops the Dockerfile path and context the
		// caller did not resend, as a service's runtime change does, so it is
		// never refused over a context it left behind; one sent with the
		// switch is refused below (w33/m973).
		if runtime != "docker" {
			a.Spec.DockerfilePath = ""
			if b.dockerContext == nil {
				a.Spec.DockerContext = ""
			}
		}
	}
	if b.buildCommand != nil {
		if err := checkBuildCommandRuns(buildStrategy(a.Spec), *b.buildCommand); err != nil {
			return err
		}
	}
	// What the call sends is judged, not what is stored: a native source that
	// saved a Dockerfile path before this check still takes its other settings
	// (w34-routine/568).
	if buildStrategy(a.Spec) != buildDockerfile {
		switch {
		case b.dockerfilePath != nil && strings.TrimSpace(*b.dockerfilePath) != "":
			return errDockerRuntimeOnly("git.dockerfilePath")
		case b.dockerContext != nil && a.Spec.DockerContext != "":
			return errDockerRuntimeOnly("git.dockerContext")
		}
	}
	return nil
}

// errDockerRuntimeOnly refuses a Docker build setting sent for a build source
// that builds with a native runtime. Render's OpenAPI says it of dockerContext
// and its Blueprint schema (buildSourceGit) of both fields; create and update
// answer alike.
func errDockerRuntimeOnly(field string) error {
	return fmt.Errorf("%w: %s is only valid for the docker runtime", core.ErrBadRequest, field)
}

func equalBuildSettings(a, b appv1alpha1.AppSpec) bool {
	return a.Runtime == b.Runtime && a.Builder == b.Builder && a.BuildCommand == b.BuildCommand &&
		a.DockerfilePath == b.DockerfilePath && a.DockerContext == b.DockerContext && a.RootDir == b.RootDir &&
		reflect.DeepEqual(a.BuildFilter, b.BuildFilter)
}

// buildSourcePatch splits a patch into its source change (repo/image/branch/
// credential, switching backing when git or image is supplied), its build
// settings, and any region to stamp on an image→git switch, refusing what
// Render refuses, but for one rule: Render's git.region "must match the prior
// build region when switching back to build", since its build cluster is
// pinned to a region. bex builds in one data center, and every carrier
// records a region from its create (resourcemeta.StampRegion), so a prior
// build region cannot be told from an image source's own; a switch to git
// records whichever Render region it names (ADR128, w10/m1020).
func buildSourcePatch(a *appv1alpha1.App, req UpdateBuildSourceRequest) (sourcePatch, buildSettings, string, error) {
	var patch sourcePatch
	var build buildSettings
	var targetRegion string
	opt := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	imageBacked := a.Spec.Image != ""
	if g := req.Git; g != nil {
		if g.Runtime != nil && !slices.Contains(buildSourceRuntimes, *g.Runtime) {
			return patch, build, "", fmt.Errorf("%w: git.runtime must be one of %s", core.ErrBadRequest, strings.Join(buildSourceRuntimes, "|"))
		}
		if g.Region != nil {
			if !imageBacked {
				return patch, build, "", fmt.Errorf("%w: git.region can only be set when switching an image build source to git", core.ErrBadRequest)
			}
			region := strings.TrimSpace(*g.Region)
			if region == "" {
				return patch, build, "", resourcemeta.UnknownRegionError()
			}
			if err := resourcemeta.CheckRequestedRegion(region); err != nil {
				return patch, build, "", err
			}
			targetRegion = region
		}
		if imageBacked {
			if g.RepoURL == nil || strings.TrimSpace(*g.RepoURL) == "" {
				return patch, build, "", fmt.Errorf("%w: git.repoUrl is required to switch an image build source to git", core.ErrBadRequest)
			}
			if targetRegion == "" {
				targetRegion = resourcemeta.ResourceRegion(a)
			}
		}
		patch.Repo, patch.Branch, patch.RegistryCredentialID = g.RepoURL, g.Branch, g.RegistryCredentialID
		build = buildSettings{runtime: g.Runtime, buildCommand: g.BuildCommand, dockerfilePath: g.DockerfilePath,
			dockerContext: g.DockerContext, rootDir: g.RootDir, buildFilter: g.BuildFilter}
	}
	if img := req.Image; img != nil {
		if err := checkBuildSourceImageOwner(img.OwnerID, a.Labels[core.LabelTenant]); err != nil {
			return patch, build, "", err
		}
		if strings.TrimSpace(img.ImageURL) == "" && !imageBacked {
			return patch, build, "", fmt.Errorf("%w: image.imageUrl is required to switch a git build source to an image", core.ErrBadRequest)
		}
		patch.Image, patch.RegistryCredentialID = opt(img.ImageURL), img.RegistryCredentialID
	}
	return patch, build, targetRegion, nil
}

func checkBuildSourceImageOwner(imageOwnerID, effectiveOwnerID string) error {
	imageOwner := strings.TrimSpace(imageOwnerID)
	if imageOwner != "" && effectiveOwnerID != "" && imageOwner != effectiveOwnerID {
		return fmt.Errorf("%w: image.ownerId must be the build source's ownerId", core.ErrBadRequest)
	}
	return nil
}

// DeleteBuildSource deletes a build source; one that services still link is
// a conflict (unlink them first).
func (s *Service) DeleteBuildSource(ctx context.Context, id string) error {
	// The service delete's relation (Delete), re-checked by it below. The
	// allowed row waits for the delete and is this verb's alone: one
	// DeleteBuildSourceEvent once the source is gone, none for its carrier
	// App's own delete or for a delete refused below (w9/m449). A caller that
	// deferred allowed rows (the undo of a create never recorded) records none.
	record := !core.DefersAllowedWriteAudit(ctx)
	ctx, a, err := s.buildSourceApp(core.WithDeferredAllowedWriteAudit(ctx), core.RelCanCreate, id)
	if err != nil {
		return err
	}
	if lister, ok := s.Store.(interface {
		ListBuildSourceLinks(context.Context, string) ([]store.App, error)
	}); ok {
		links, err := lister.ListBuildSourceLinks(ctx, canonicalBuildSourceID(a, id))
		if err != nil {
			return err
		}
		if len(links) > 0 {
			return core.NewConflictError("BUILD_SOURCE_LINKED",
				fmt.Sprintf("build source %s is linked to %d service(s); unlink them before deleting it", id, len(links)),
				map[string]any{"serviceCount": len(links)})
		}
	}
	if err := s.Delete(ctx, id); err != nil {
		return err
	}
	if record {
		s.RecordAllowedWrite(ctx, "apps.DeleteBuildSource", core.RelCanCreate,
			cmp.Or(a.Labels[core.LabelTenant], core.DefaultTenant), core.ServiceTarget(core.AppPublicID(a)), buildSourceName(a))
	}
	if s.EnsureNamespaces != nil {
		if tenantID := s.resolveCarrierTenant(ctx, a.Labels[core.LabelTenant]); tenantID != "" {
			// Give the carrier's App quota room back (roomForBuildSources).
			_ = s.EnsureNamespaces(ctx, tenantID)
		}
	}
	return nil
}

// --- REST: Render's /v1/build-sources (w2/m254 t003) ---

type buildSourceWithCursor struct {
	BuildSource BuildSourceView `json:"buildSource"`
	Cursor      string          `json:"cursor"`
}

func (s *Service) registerBuildSourceRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/build-sources", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[CreateBuildSourceRequest](r)
		if err != nil {
			return nil, err
		}
		return s.CreateBuildSource(r.Context(), req)
	}))
	mux.HandleFunc("GET /v1/build-sources", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		names := core.QueryList(q, "name")
		// An owner the caller cannot find lists no row (read live 2026-12-25,
		// w6/421).
		get := func(k string) *string { return core.QueryArg(q, k) }
		views, err := core.ListForCaller(r.Context(), s.Base, core.OwnersSkipped, core.ListedValues(q, "ownerId"), func(ctx context.Context, owner string) ([]BuildSourceView, error) {
			return s.listBuildSourcesRaw(ctx, owner, names, get)
		})
		if err != nil {
			return nil, err
		}
		// The filters are judged when no owner named is found too.
		if _, err := parseBuildSourceFilter(names, get); err != nil {
			return nil, err
		}
		after, limit := core.ZeroEveryRow.PageParams(q)
		return toBuildSourceList(core.StablePage(views, after, limit, true, func(v BuildSourceView) string { return v.ID })), nil
	}))
	mux.HandleFunc("GET /v1/build-sources/{buildSourceId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetBuildSource(r.Context(), r.PathValue("buildSourceId"))
	}))
	mux.HandleFunc("PATCH /v1/build-sources/{buildSourceId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[UpdateBuildSourceRequest](r)
		if err != nil {
			return nil, err
		}
		return s.UpdateBuildSource(r.Context(), r.PathValue("buildSourceId"), req)
	}))
	mux.HandleFunc("DELETE /v1/build-sources/{buildSourceId}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteBuildSource(r.Context(), r.PathValue("buildSourceId"))
	}))
}

// --- Linking a service to a build source (w2/m254 t005) ---

// buildSourceLinkOmitted are the create fields a build source provides, which
// Render says to omit when buildSourceId is set.
var buildSourceLinkOmitted = []struct {
	name string
	set  func(CreateRequest) bool
}{
	{"repo", func(r CreateRequest) bool { return r.Repo != "" }},
	{"branch", func(r CreateRequest) bool { return r.Branch != "" }},
	{"image", func(r CreateRequest) bool { return r.Image != "" }},
	{"buildFilter", func(r CreateRequest) bool { return r.BuildFilter != nil }},
	{"runtime", func(r CreateRequest) bool { return r.Runtime != "" }},
	{"buildCommand", func(r CreateRequest) bool { return r.BuildCommand != "" }},
	{"dockerfilePath", func(r CreateRequest) bool { return r.DockerfilePath != "" }},
	{"dockerContext", func(r CreateRequest) bool { return r.DockerContext != "" }},
	{"rootDir", func(r CreateRequest) bool { return r.RootDir != "" }},
	{"registryCredentialId", func(r CreateRequest) bool { return r.RegistryCredentialID != nil }},
}

// validateBuildSourceLinkCreate refuses the source and build fields a linked
// create must omit, by name.
func validateBuildSourceLinkCreate(req CreateRequest) error {
	for _, f := range buildSourceLinkOmitted {
		if f.set(req) {
			return fmt.Errorf("%w: %s cannot be set with buildSourceId; the build source provides it", core.ErrBadRequest, f.name)
		}
	}
	return nil
}

// buildSourceLinkTypes are the service types Render links to a build source.
var buildSourceLinkTypes = []string{"", appv1alpha1.TypeWebService, appv1alpha1.TypePrivateService,
	appv1alpha1.TypeBackgroundWorker, appv1alpha1.TypeCronJob}

func (s *Service) buildSourceLinkedServiceIDs(ctx context.Context, tenantID string, carrier *appv1alpha1.App, buildSourceID string) (map[string]bool, error) {
	out := map[string]bool{}
	if lister, ok := s.Store.(interface {
		ListBuildSourceLinks(context.Context, string) ([]store.App, error)
	}); ok {
		links, err := lister.ListBuildSourceLinks(ctx, buildSourceID)
		if err != nil {
			return nil, err
		}
		for _, l := range links {
			if l.ID != "" {
				out[l.ID] = true
			}
		}
		return out, nil
	}
	if s.Client == nil || carrier == nil {
		return out, nil
	}
	var list appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &list, s.resolveCarrierTenant(ctx, tenantID)); err != nil {
		return nil, err
	}
	for _, svc := range core.ServiceApps(list.Items) {
		if svc.DeletionTimestamp.IsZero() && svc.Spec.BuildSource != nil && svc.Spec.BuildSource.Name == carrier.Name {
			out[core.AppPublicID(&svc)] = true
		}
	}
	return out, nil
}

// canonicalBuildSourceID is the id every build_source_id row and every link
// count query uses: the resolved carrier's public id. Callers accept any
// spelling GetApp resolves (the public id, the carrier's object name), so the
// raw request string must never reach the store — a second spelling would
// count a second, disjoint linked set.
func canonicalBuildSourceID(carrier *appv1alpha1.App, fallback string) string {
	if carrier != nil {
		if id := core.AppPublicID(carrier); id != "" {
			return id
		}
	}
	return fallback
}

// checkBuildSourceLinkedServicesCap enforces Render's 150-linked-services
// ceiling per Build Source. A service already linked to buildSourceID is
// allowed through (idempotent re-link or start-command edit).
func (s *Service) checkBuildSourceLinkedServicesCap(ctx context.Context, tenantID string, carrier *appv1alpha1.App, buildSourceID string, existingApp *appv1alpha1.App) error {
	buildSourceID = canonicalBuildSourceID(carrier, buildSourceID)
	if existingApp != nil && core.BuildSourceIDOfLink(existingApp.Labels[core.LabelTenant], existingApp.Spec.BuildSource) == buildSourceID {
		return nil
	}
	linked, err := s.buildSourceLinkedServiceIDs(ctx, tenantID, carrier, buildSourceID)
	if err != nil {
		return err
	}
	if existingApp != nil && linked[core.AppPublicID(existingApp)] {
		return nil
	}
	return checkLinkedServicesRoom(linked, 1)
}

// checkLinkedServicesRoom refuses adding services to a build source that
// already links linked when it would pass MaxBuildSourceLinkedServices.
func checkLinkedServicesRoom(linked map[string]bool, adding int) error {
	if len(linked)+adding > MaxBuildSourceLinkedServices {
		return errBuildSourceLinkedServicesLimit()
	}
	return nil
}

// BuildSourceLinksCheck supplies deploys' link-services-to-build-source
// (w2/m914) with checkBuildSourceLinks, its batch ceiling check. Only that
// verb calls it, after authorizing the build source.
func (s *Service) BuildSourceLinksCheck() func(context.Context, *appv1alpha1.App, []string) (map[string]bool, error) {
	return s.checkBuildSourceLinks
}

// checkBuildSourceLinks refuses, before anything links, a batch that would
// take build source carrier past MaxBuildSourceLinkedServices: Render's
// "Nothing links when the build source would pass 150 linked services". Each
// distinct requested id not already linked counts, by canonical public id —
// LinkServices resolves every requested spelling first, so an already-linked
// service never counts as new however it is spelled. It answers the services
// already linked, by public id.
func (s *Service) checkBuildSourceLinks(ctx context.Context, carrier *appv1alpha1.App, serviceIDs []string) (map[string]bool, error) {
	linked, err := s.buildSourceLinkedServiceIDs(ctx, carrier.Labels[core.LabelTenant], carrier, canonicalBuildSourceID(carrier, ""))
	if err != nil {
		return nil, err
	}
	adding := 0
	for _, id := range serviceIDs {
		if !linked[id] {
			adding++
		}
	}
	if err := checkLinkedServicesRoom(linked, adding); err != nil {
		return nil, err
	}
	return linked, nil
}

// buildSourceLink resolves a svcType service's link to build source id in
// tenantID: the carrier, the build the service deploys (its current one, or
// none until it has built) and the service's command. start nil keeps
// existing for a native source and drops it for a Docker or image one, which
// takes no startCommand; a native source requires one (Render). docker reports
// that start was given as dockerCommand, which only a Docker or image source
// takes, and words how the call names both (buildSourceStartRule).
//
// It also returns the carrier, whose source fields the image rules read for
// the linked service (sourceForImageRules).
func (s *Service) buildSourceLink(ctx context.Context, tenantID, id, svcType string, start *string, docker bool, existing string, words commandWords) (*appv1alpha1.BuildSourceLink, string, *appv1alpha1.App, error) {
	if err := linkableType(svcType); err != nil {
		return nil, "", nil, err
	}
	if strings.TrimSpace(id) == "" {
		return nil, "", nil, fmt.Errorf("%w: buildSourceId is required", core.ErrBadRequest)
	}
	_, carrier, err := s.buildSourceApp(ctx, core.RelCanView, id)
	// A narrowed token's scope shortfall (and a login-gate refusal) is the
	// caller's, not the id's: it passes through, never the 400 below, as
	// the org-key and audit-log mappings do (core.IsInsufficientScope).
	if core.IsLoginRefusal(err) || core.IsInsufficientScope(err) {
		return nil, "", nil, err
	}
	if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrForbidden) {
		return nil, "", nil, fmt.Errorf("%w: buildSourceId names no build source in this workspace", core.ErrBadRequest)
	}
	if err != nil {
		return nil, "", nil, err
	}
	if tenantID != "" && carrier.Labels[core.LabelTenant] != tenantID {
		return nil, "", nil, fmt.Errorf("%w: buildSourceId names no build source in this workspace", core.ErrBadRequest)
	}
	command, err := buildSourceLinkCommand(buildSourceNative(carrier.Spec), start, docker, existing, id, words)
	if err != nil {
		return nil, "", nil, err
	}
	return core.BuildSourceLinkTo(carrier), command, carrier, nil
}

// buildSourceNative reports whether a carrier builds with a native runtime,
// which needs each linked service's start command (Render).
func buildSourceNative(carrier appv1alpha1.AppSpec) bool {
	return carrier.Image == "" && blueprintNativeRuntime(carrier.Runtime)
}

// buildSourceLinkCommand is the command a service linked to build source ref
// runs: start when given, else existing for a native source and none for a
// Docker or image one, checked against Render's command rule.
func buildSourceLinkCommand(native bool, start *string, docker bool, existing, ref string, words commandWords) (string, error) {
	command := ""
	switch {
	case start != nil:
		command = strings.TrimSpace(*start)
	case native:
		command, docker = existing, false
	}
	if err := buildSourceStartRule(native, command, docker, ref, words); err != nil {
		return "", err
	}
	return command, nil
}

// sourceForImageRules is the spec whose source fields (repo, image, runtime,
// builder) decide a service's image port mode and container policy: the
// carrier's for a service linked to a build source, whose own spec has them
// cleared (linkBuildSourceSpec), and the service's own otherwise (w9/m180
// t003).
func sourceForImageRules(spec appv1alpha1.AppSpec, carrier *appv1alpha1.App) appv1alpha1.AppSpec {
	if carrier == nil {
		return spec
	}
	source := spec
	source.Repo, source.Image = carrier.Spec.Repo, carrier.Spec.Image
	source.Runtime, source.Builder = carrier.Spec.Runtime, carrier.Spec.Builder
	return source
}

// linkedBuildView is app as a REST, GraphQL, or MCP read states it: a service
// linked to a build source reads the source's runtime, which Render's
// serviceDetails requires as runtime and env and which "the build source
// provides" (Render's create-service), and the source's build settings, which
// the service's own spec has cleared (linkBuildSourceSpec). envSpecificDetails
// then takes that runtime's shape around the service's own command (w3/070;
// MCP since w3/071; GraphQL reads and mutations since w34-routine/019).
// carriers caches each build source for a page; one that cannot be read
// leaves app as it is.
func (s *Service) linkedBuildView(ctx context.Context, app AppView, carriers map[string]*appv1alpha1.App) AppView {
	if app.BuildSourceID == "" {
		return app
	}
	key := app.OwnerID + "/" + app.BuildSourceID
	carrier, seen := carriers[key]
	if !seen {
		carrier = s.linkedBuildSource(ctx, app.OwnerID, app.BuildSourceID)
		carriers[key] = carrier
	}
	if carrier == nil {
		return app
	}
	app.Runtime = core.EffectiveRuntime(carrier.Spec, carrier.Spec.Type)
	app.BuildCommand = carrier.Spec.BuildCommand
	app.DockerContext, app.DockerfilePath = viewDockerContext(carrier.Spec), viewDockerfilePath(carrier.Spec)
	return app
}

// linkedBuildSource is the carrier of build source id in workspace ownerID,
// nil when there is none to read.
func (s *Service) linkedBuildSource(ctx context.Context, ownerID, id string) *appv1alpha1.App {
	labels := client.MatchingLabels{core.LabelAppID: id}
	if ownerID != "" {
		labels[core.LabelTenant] = ownerID
	}
	var list appv1alpha1.AppList
	if err := s.Client.List(ctx, &list, labels); err != nil {
		log.Printf("apps: read build source %s of a linked service: %v", id, err)
		return nil
	}
	for i := range list.Items {
		if core.IsBuildSource(&list.Items[i]) {
			return &list.Items[i]
		}
	}
	return nil
}

// buildSourceStartRule is Render's command rule for a service linked to build
// source ref. A native source needs the service's startCommand and takes no
// dockerCommand. A Docker or image one takes no startCommand, and its optional
// dockerCommand overrides the image's command: Render's schema allows
// dockerCommand beside buildSource, and its REST link refuses a start command
// for such a source (w3/069). docker reports that command was given as
// dockerCommand. A refusal names the field at fault, where a Blueprint
// locates it, and speaks in words.
func buildSourceStartRule(native bool, command string, docker bool, ref string, words commandWords) error {
	refuse := func(field, format string) error {
		return core.NewBadRequestError("BUILD_SOURCE_COMMAND_INCOMPATIBLE", fmt.Sprintf(format, ref), map[string]any{"field": field})
	}
	switch {
	case native && docker && command != "":
		return refuse("dockerCommand", "build source %s builds with a native runtime, so the service takes startCommand, not dockerCommand")
	case native && command == "":
		return refuse(words.start, "build source %s builds with a native runtime, so the service needs a "+words.start)
	case !native && !docker && command != "":
		return refuse(words.start, "build source %s uses a Docker or image runtime, which takes no "+words.start+"; "+words.override+" to override the image's command")
	}
	return nil
}

// commandWords is how buildSourceStartRule's refusals speak to one call: start
// is the name it sends the service's start command under, and override what its
// caller does to run another command than a Docker or image source's own
// (ADR006 § "A refusal names the field", w34-routine/631).
type commandWords struct{ start, override string }

// bothCommands is for a call that takes both spellings: a create, a Blueprint
// and a REST PATCH.
var bothCommands = commandWords{start: startCommandKeyNative, override: "set " + startCommandKeyDocker}

// A link takes startCommand alone, so a container's command is set after it,
// with what each surface has for that.
type linkOverrideKey struct{}

const (
	linkOverrideREST    = "link without it, then set dockerCommand in a PATCH of its own"
	linkOverrideGraphQL = "link without it, then use setStartCommand"
	linkOverrideMCP     = "link without it, then set update_service's startCommand"
)

// withLinkOverride makes LinkBuildSource's refusal of a start command advise
// override in place of linkOverrideREST.
func withLinkOverride(ctx context.Context, override string) context.Context {
	return context.WithValue(ctx, linkOverrideKey{}, override)
}

func linkWords(ctx context.Context) commandWords {
	override, _ := ctx.Value(linkOverrideKey{}).(string)
	return commandWords{start: startCommandKeyNative, override: cmp.Or(override, linkOverrideREST)}
}

// linkStartCommand is the command a service linked to a build source runs: a
// cron job's command, or the startCommand a Blueprint gives a cron (Render's
// render.yaml names a cron's command startCommand, w3/m367), and any other
// service's start command.
func linkStartCommand(svcType, startCommand, command string) string {
	if svcType == appv1alpha1.TypeCronJob {
		return cmp.Or(command, startCommand)
	}
	return startCommand
}

// buildSourceLinker is the store's link write, absent without the control
// plane.
func (s *Service) buildSourceLinker() (interface {
	SetAppBuildSource(ctx context.Context, id, carrierID, image string) (bool, error)
}, bool) {
	linker, ok := s.Store.(interface {
		SetAppBuildSource(ctx context.Context, id, carrierID, image string) (bool, error)
	})
	return linker, ok
}

// linkBuildSourceSpec links spec to a build source: it drops the source and
// build configuration the build source now provides.
func linkBuildSourceSpec(spec *appv1alpha1.AppSpec, link appv1alpha1.BuildSourceLink) {
	spec.Repo, spec.Image, spec.Branch, spec.BuildCommit = "", "", "", ""
	spec.CloneSecret, spec.ExternalRegistryPullSecret, spec.RegistryCredentialID = "", "", nil
	spec.Runtime, spec.Builder, spec.BuildCommand, spec.BuildFilter = "", "", "", nil
	spec.DockerfilePath, spec.DockerContext, spec.RootDir = "", "", ""
	spec.BuildSource = &link
}

func buildSourceLinkImage(link *appv1alpha1.BuildSourceLink) string {
	if link == nil {
		return ""
	}
	return link.Image
}

// requireLinkKeyGrants refuses a scoped API key that may not link a service to
// a build source.
func (s *Service) requireLinkKeyGrants(ctx context.Context) error {
	return s.RequireMissingKeyGrants(ctx, core.KeyBuildSourcesManage, core.KeyServicesManage)
}

// refuseLinkBuildSource is refuseServicePatch for a patch that names a build
// source: refusal, once the caller is authorized as LinkBuildSource would
// authorize it.
func (s *Service) refuseLinkBuildSource(ctx context.Context, name string, refusal error) error {
	if err := s.requireLinkKeyGrants(ctx); err != nil {
		return err
	}
	if _, err := s.AuthorizeAppAs(core.WithDeferredAllowedWriteAudit(ctx), core.AuditVerbLinkBuildSource, core.RelCanCreate, name); err != nil {
		return err
	}
	return refusal
}

// LinkBuildSource is Render's PATCH buildSourceId: the service now builds and
// deploys from build source buildSourceID, which provides all its source and
// build configuration. startCommand (nil: Render's default — see
// buildSourceLink) is the only other field Render accepts with it. Like Render,
// the link is saved without deploying: a deploy picks it up. dryRun runs every
// check and writes nothing.
func (s *Service) LinkBuildSource(ctx context.Context, name, buildSourceID string, startCommand *string, dryRun bool) (AppView, error) {
	if err := s.requireLinkKeyGrants(ctx); err != nil {
		return AppView{}, err
	}
	a, err := s.linkableService(ctx, name)
	if err != nil {
		return AppView{}, err
	}
	cron := a.Spec.Type == appv1alpha1.TypeCronJob
	existing := linkStartCommand(a.Spec.Type, a.Spec.StartCommand, a.Spec.Command)
	link, start, carrier, err := s.buildSourceLink(ctx, a.Labels[core.LabelTenant], buildSourceID, a.Spec.Type, startCommand, false, existing, linkWords(ctx))
	if err != nil {
		return AppView{}, err
	}
	if err := s.checkBuildSourceLinkedServicesCap(ctx, a.Labels[core.LabelTenant], carrier, buildSourceID, a); err != nil {
		return AppView{}, err
	}
	probe := a.Spec
	linkBuildSourceSpec(&probe, *link)
	nextPort, nextPortMode, portChanged, err := reconcilePortMode(&probe, sourceForImageRules(probe, carrier), s.PrivateImagePortsDisabled)
	if err != nil {
		return AppView{}, err
	}
	linker, ok := s.buildSourceLinker()
	id := managedAppID(a)
	if id != "" && !ok {
		return AppView{}, fmt.Errorf("%w: build sources need the control plane", core.ErrUnavailable)
	}
	applyLink := func(app *appv1alpha1.App) {
		spec := &app.Spec
		linkBuildSourceSpec(spec, *link)
		core.SetGitHubRepoID(app, 0)
		if portChanged {
			spec.Port, spec.PortMode = nextPort, nextPortMode
		}
		forgetSwitchBackCommands(app)
		if cron {
			// A cron's command lives in Command; a startCommand left from a
			// Blueprint would read as its command again (linkStartCommand).
			spec.Command, spec.StartCommand = start, ""
		} else {
			spec.StartCommand = start
		}
	}
	if a.Spec.BuildSource != nil && *a.Spec.BuildSource == *link && existing == start && !portChanged && core.GitHubRepoID(a) == 0 {
		return s.view(a), nil
	}
	if dryRun {
		preview := a.DeepCopy()
		applyLink(preview)
		return s.view(preview), nil
	}
	if err := s.markSourcePending(ctx, a); err != nil {
		return AppView{}, err
	}
	if id != "" {
		if _, err := linker.SetAppBuildSource(ctx, id, canonicalBuildSourceID(carrier, buildSourceID), link.Image); err != nil {
			return AppView{}, fmt.Errorf("update source of truth: %w", err)
		}
		if portChanged && s.Store != nil {
			if err := s.Store.SetAppPort(ctx, id, nextPort, nextPortMode); err != nil {
				return AppView{}, fmt.Errorf("update source of truth: %w", err)
			}
		}
	}
	oldCloneSecret := a.Spec.CloneSecret
	fromBuildSourceID := core.BuildSourceIDOfLink(a.Labels[core.LabelTenant], a.Spec.BuildSource)
	updated, err := s.patchHeldSource(ctx, a, applyLink)
	if err != nil {
		return AppView{}, err
	}
	if oldCloneSecret != "" {
		if err := s.deleteCloneSecret(ctx, a.Namespace, a.Name); err != nil {
			log.Printf("apps: clear clone secret for %s after linking a build source: %v", a.Name, err)
		}
	}
	if fromBuildSourceID != buildSourceID {
		s.RecordServiceBuildSourceLinked(ctx, a, fromBuildSourceID, buildSourceID)
	} else if existing != start {
		s.RecordAppConfigChanged(ctx, a, core.AuditVerbSetCommands)
	}
	return updated, nil
}
