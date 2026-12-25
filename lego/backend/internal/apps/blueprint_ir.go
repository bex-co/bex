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
	"reflect"
	"sort"
	"strings"
)

// BlueprintResourceKind is the resource family a normalized declaration
// creates or synchronizes. Key Value remains a Render service-list entry in
// source, but gets its own target kind before planning.
type BlueprintResourceKind string

const (
	BlueprintResourceService     BlueprintResourceKind = "service"
	BlueprintResourcePostgres    BlueprintResourceKind = "postgres"
	BlueprintResourceKeyValue    BlueprintResourceKind = "key_value"
	BlueprintResourceEnvVarGroup BlueprintResourceKind = "env_var_group"
	// BlueprintResourceBuildSource is a Render Build Source (ADR097 §
	// Blueprints): a carrier that builds once for every service linked to it.
	BlueprintResourceBuildSource BlueprintResourceKind = "build_source"
	// BlueprintResourceEnvironment is a projects[].environments[] entry. It
	// is no IR resource: the plan lists it from the parsed groupings, so an
	// approval applies its own settings too (w9/095).
	BlueprintResourceEnvironment BlueprintResourceKind = "environment"
)

// BlueprintField preserves the distinction the old typed decoder loses:
// declared with null, declared with a zero/empty value, and absent (not in the
// resource's Fields map at all). Value is compiler-internal and must not be
// serialized into user-visible plans because it can contain an env secret.
type BlueprintField struct {
	Null     bool
	Value    any
	Location BlueprintSourceLocation
}

// BlueprintResourceIR is one normalized declaration. SourcePath always points
// at the original YAML object; Project/Environment are declaration placement,
// not inferred current state.
type BlueprintResourceIR struct {
	Kind        BlueprintResourceKind
	Name        string
	SourcePath  string
	Project     string
	Environment string
	Ungrouped   bool
	Fields      map[string]BlueprintField
}

// BlueprintIR is an order-independent, source-preserving intermediate form.
// Parsing and validation happen once; subsequent planners and adapters consume
// this instead of re-unmarshalling the manifest.
type BlueprintIR struct {
	Resources []BlueprintResourceIR
}

// BlueprintPlanOperation is intentionally small at this stage. Field-specific
// policies add conflict/unsupported actions without forcing adapters to invent
// their own action vocabulary.
type BlueprintPlanOperation string

const (
	BlueprintPlanCreate BlueprintPlanOperation = "create"
	BlueprintPlanUpdate BlueprintPlanOperation = "update"
	BlueprintPlanNoop   BlueprintPlanOperation = "noop"
	BlueprintPlanError  BlueprintPlanOperation = "error"
	BlueprintPlanDetach BlueprintPlanOperation = "detach"
	// BlueprintPlanAssociate brings an existing resource that matches the
	// file, and that no Blueprint manages, under this one: Render's Capture*
	// actions, "Associate <type> <name> with this Blueprint" (w36/m950). The
	// apply claims and labels it and changes nothing else.
	BlueprintPlanAssociate BlueprintPlanOperation = "associate"
)

// BlueprintFieldChange carries the changed field path and optional safe
// non-secret display values. From/To are populated strictly from an explicit
// allowlist of non-secret fields (blueprint_plan_values.go): plan output must
// remain safe for `value`, generated env vars, secret files, and credentials.
// They are never equal: a change they cannot tell apart shows neither
// (setDisplayValues).
type BlueprintFieldChange struct {
	Path                 string                         `json:"path"`
	From                 string                         `json:"from,omitempty"`
	To                   string                         `json:"to,omitempty"`
	ReplicaChanges       *BlueprintReplicaChanges       `json:"replicaChanges,omitempty"`
	EnvChanges           *BlueprintEnvChanges           `json:"envChanges,omitempty"`
	MaintenanceURIChange *BlueprintMaintenanceURIChange `json:"maintenanceUriChange,omitempty"`
	DiskChange           *BlueprintDiskChange           `json:"diskChange,omitempty"`
}

// BlueprintDiskChange is a service's disk before and after: From and To on the
// field are its mount path, which reads the same when only the size, which can
// never be undone, or the name changes (w34-routine/628). From is absent for a
// disk the sync adds.
type BlueprintDiskChange struct {
	From *ServiceDiskView `json:"from,omitempty"`
	To   *ServiceDiskView `json:"to,omitempty"`
}

// BlueprintMaintenanceURIChange accompanies a simultaneous toggle. An
// empty URI denotes the default page, including when removing a custom one.
type BlueprintMaintenanceURIChange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// BlueprintEnvChanges records a service update at plan time. Only names
// belong here. Released variables stay on the service. Partial means that
// additional changes could not be established for this reader.
type BlueprintEnvChanges struct {
	AddedGroups []string `json:"addedGroups,omitempty"`
	Created     []string `json:"created,omitempty"`
	Updated     []string `json:"updated,omitempty"`
	Released    []string `json:"released,omitempty"`
	Partial     bool     `json:"partial,omitempty"`
}

// BlueprintReplicaChanges records membership at review time. A replacement
// is one field change on the database, including when the counts match.
type BlueprintReplicaChanges struct {
	Removed []string `json:"removed,omitempty"`
	Added   []string `json:"added,omitempty"`
}

// BlueprintPlanAction is a deterministic authorized-current-state decision.
type BlueprintPlanAction struct {
	Operation     BlueprintPlanOperation `json:"operation"`
	Kind          BlueprintResourceKind  `json:"kind"`
	Name          string                 `json:"name"`
	DisplayName   string                 `json:"displayName,omitempty"`
	SourcePath    string                 `json:"sourcePath"`
	ResourceID    string                 `json:"resourceId,omitempty"`
	ServiceType   string                 `json:"serviceType,omitempty"`
	Plan          string                 `json:"plan,omitempty"`
	BuildSource   string                 `json:"buildSource,omitempty"`
	Project       string                 `json:"project,omitempty"`
	ChangedFields []BlueprintFieldChange `json:"changedFields,omitempty"`
	Message       string                 `json:"message,omitempty"`
	// Associate is set on an update of a resource no Blueprint manages yet:
	// the apply brings it under this one too, so the sync's page reads Render's
	// Associate sentence beside the update's (w36/m950).
	Associate bool `json:"associate,omitempty"`
	// sheds is set by the current-state planner on a Postgres, Key Value or
	// service update that only sheds or keeps what is billed, judged by the
	// rule the kind's API meets under dunning enforcement: the one update
	// stackShedsOnly lets through (w5/229, w5/230). It is never serialized,
	// so a plan read back from storage sheds nothing.
	sheds bool
}

// BlueprintPlan is the shared planning result. It is intentionally distinct
// from the older declaration-count validation summary.
type BlueprintPlan struct {
	Actions []BlueprintPlanAction `json:"actions"`
}

// BlueprintCurrentResource is the non-secret readable snapshot required for
// planning. A resolver must scope lookup to the authorized workspace; the IR
// never contains an owner id guessed from a resource name.
type BlueprintCurrentResource struct {
	ID     string
	Fields map[string]any
}

// BlueprintStateResolver is the only current-state seam the generic planner
// needs. The production implementation arrives with the entrypoint migration;
// tests and feature-specific planners can supply a minimal authorized view.
type BlueprintStateResolver interface {
	ResolveBlueprintResource(context.Context, BlueprintResourceKind, string) (BlueprintCurrentResource, bool, error)
}

// BlueprintActionResolver is an optional richer resolver. It lets a
// production planner reuse the same presence-aware policies that execution
// uses, rather than comparing raw YAML field names to unrelated CRD names.
// The generic resolver remains useful for pure IR tests and callers with a
// canonical field snapshot.
type BlueprintActionResolver interface {
	BlueprintStateResolver
	PlanBlueprintResource(context.Context, BlueprintResourceIR, BlueprintCurrentResource, bool) (BlueprintPlanAction, error)
}

// NormalizeBlueprintIR turns a compiler-validated source tree into all root,
// environment-scoped, and ungrouped resource declarations. It does not apply
// field defaults or resolve references; those require the capability handlers
// and current state added by subsequent tasks.
func NormalizeBlueprintIR(source *BlueprintSource) (BlueprintIR, []BlueprintSourceProblem) {
	if source == nil {
		return BlueprintIR{}, []BlueprintSourceProblem{{Code: "BLUEPRINT_IR_SOURCE", Path: "#", Message: "Blueprint source is required"}}
	}
	root, ok := source.Value.(map[string]any)
	if !ok {
		return BlueprintIR{}, []BlueprintSourceProblem{{Code: "BLUEPRINT_IR_ROOT", Path: "#", Message: "Blueprint root must be an object"}}
	}
	ir := BlueprintIR{}
	var problems []BlueprintSourceProblem
	forEachBlueprintContainer(root, func(c blueprintContainer) {
		normalizeBlueprintResourceLists(&ir, &problems, source, c.value, c.path, c.project, c.environment, c.ungrouped)
	})
	// A project declares build sources beside its environments, not inside
	// one: they are scoped to the project (ADR097 § Blueprints).
	projects, _ := root["projects"].([]any)
	for projectIndex, rawProject := range projects {
		if project, ok := rawProject.(map[string]any); ok {
			projectName, _ := project["name"].(string)
			normalizeBlueprintBuildSources(&ir, &problems, source, project, []string{"projects", fmt.Sprintf("%d", projectIndex)}, projectName)
		}
	}

	seen := map[BlueprintResourceKind]map[string]BlueprintResourceIR{}
	for _, resource := range ir.Resources {
		byName := seen[resource.Kind]
		if byName == nil {
			byName = map[string]BlueprintResourceIR{}
			seen[resource.Kind] = byName
		}
		if first, duplicate := byName[resource.Name]; duplicate {
			location := source.Locations[resource.SourcePath]
			problems = append(problems, BlueprintSourceProblem{
				Code: "BLUEPRINT_DUPLICATE_RESOURCE", Path: resource.SourcePath,
				Message: fmt.Sprintf("duplicate name %q for %s (first declared at %s)", resource.Name, resource.Kind, first.SourcePath),
				Line:    location.Line, Column: location.Column,
			})
			continue
		}
		byName[resource.Name] = resource
	}
	problems = append(problems, blueprintDuplicateHostProblems(source, ir)...)
	sort.SliceStable(ir.Resources, func(i, j int) bool {
		return blueprintResourceOrder(ir.Resources[i], ir.Resources[j])
	})
	return ir, sortBlueprintSourceProblems(problems)
}

// CompileBlueprintIR is the canonical Blueprint intake boundary. It preserves
// source locations while returning the normalized resource view required by
// every downstream adapter.
func CompileBlueprintIR(manifest string) (*BlueprintSource, BlueprintIR, []BlueprintSourceProblem) {
	return compileBlueprintIRFor(manifest, "")
}

// blueprintContainer is one object that declares resource lists: the root,
// ungrouped, or a projects[].environments[] entry.
type blueprintContainer struct {
	value                map[string]any
	path                 []string
	project, environment string
	ungrouped            bool
}

// forEachBlueprintContainer visits every container in root, in document order.
func forEachBlueprintContainer(root map[string]any, visit func(blueprintContainer)) {
	visit(blueprintContainer{value: root})
	if ungrouped, ok := root["ungrouped"].(map[string]any); ok {
		visit(blueprintContainer{value: ungrouped, path: []string{"ungrouped"}, ungrouped: true})
	}
	projects, _ := root["projects"].([]any)
	for projectIndex, rawProject := range projects {
		project, ok := rawProject.(map[string]any)
		if !ok {
			continue
		}
		projectName, _ := project["name"].(string)
		environments, _ := project["environments"].([]any)
		for environmentIndex, rawEnvironment := range environments {
			environment, ok := rawEnvironment.(map[string]any)
			if !ok {
				continue
			}
			environmentName, _ := environment["name"].(string)
			visit(blueprintContainer{value: environment, project: projectName, environment: environmentName,
				path: []string{"projects", fmt.Sprintf("%d", projectIndex), "environments", fmt.Sprintf("%d", environmentIndex)}})
		}
	}
}

// blueprintResourceDeclarations are the fields that declare resources in a
// container; Key Value instances are services entries.
var blueprintResourceDeclarations = []struct {
	Field string
	Kind  BlueprintResourceKind
}{
	{Field: "services", Kind: BlueprintResourceService},
	{Field: "databases", Kind: BlueprintResourcePostgres},
	{Field: "envVarGroups", Kind: BlueprintResourceEnvVarGroup},
}

// The services list and fromService both distinguish Key Value from
// ordinary services. Web, worker and other service names must remain
// unique across subtypes so validation can report a type mismatch.
func blueprintEntryKind(kind BlueprintResourceKind, entry map[string]any) BlueprintResourceKind {
	if kind == BlueprintResourceService {
		if typ, _ := entry["type"].(string); isKeyValueType(typ) {
			return BlueprintResourceKeyValue
		}
	}
	return kind
}

func normalizeBlueprintResourceLists(ir *BlueprintIR, problems *[]BlueprintSourceProblem, source *BlueprintSource, container map[string]any, basePath []string, project, environment string, ungrouped bool) {
	// Only the root and ungrouped declare unscoped build sources; the schema
	// admits none inside an environment.
	if environment == "" {
		normalizeBlueprintBuildSources(ir, problems, source, container, basePath, "")
	}
	for _, declaration := range blueprintResourceDeclarations {
		entries, _ := container[declaration.Field].([]any)
		for index, rawEntry := range entries {
			entry, ok := rawEntry.(map[string]any)
			if !ok {
				continue
			}
			path := append(append([]string(nil), basePath...), declaration.Field, fmt.Sprintf("%d", index))
			kind := blueprintEntryKind(declaration.Kind, entry)
			resource := blueprintResourceFromMap(source, kind, entry, path, project, environment, ungrouped)
			// One resource name for every IR consumer (plan, preview, the
			// resource list, error locations, the duplicate check): a free-form
			// Blueprint service name maps onto its resource name here
			// (w5/m150). A Postgres or Key Value name is a free-form label
			// already (w5/m153), so it stays as written.
			if resource.Kind == BlueprintResourceService && resource.Name != "" {
				resource.Name = blueprintResourceSlug(resource.Name)
			}
			if resource.Name == "" {
				location := source.Locations[resource.SourcePath]
				*problems = append(*problems, BlueprintSourceProblem{Code: "BLUEPRINT_IR_NAME", Path: resource.SourcePath + "/name", Message: "Blueprint resource is missing its name", Line: location.Line, Column: location.Column})
				continue
			}
			ir.Resources = append(ir.Resources, resource)
		}
	}
}

// normalizeBlueprintBuildSources adds container's buildSources entries, scoped
// to project ("" for the root and ungrouped).
func normalizeBlueprintBuildSources(ir *BlueprintIR, problems *[]BlueprintSourceProblem, source *BlueprintSource, container map[string]any, basePath []string, project string) {
	entries, _ := container["buildSources"].([]any)
	for index, rawEntry := range entries {
		entry, ok := rawEntry.(map[string]any)
		if !ok {
			continue
		}
		path := append(append([]string(nil), basePath...), "buildSources", fmt.Sprintf("%d", index))
		resource := blueprintResourceFromMap(source, BlueprintResourceBuildSource, entry, path, project, "", false)
		if resource.Name == "" {
			location := source.Locations[resource.SourcePath]
			*problems = append(*problems, BlueprintSourceProblem{Code: "BLUEPRINT_IR_NAME", Path: resource.SourcePath + "/name", Message: "Blueprint resource is missing its name", Line: location.Line, Column: location.Column})
			continue
		}
		ir.Resources = append(ir.Resources, resource)
	}
}

func blueprintResourceFromMap(source *BlueprintSource, kind BlueprintResourceKind, entry map[string]any, path []string, project, environment string, ungrouped bool) BlueprintResourceIR {
	resourcePath := renderSchemaPointer(path)
	fields := make(map[string]BlueprintField, len(entry))
	for name, value := range entry {
		fieldPath := resourcePath + "/" + renderSchemaPointer([]string{name})[2:]
		fields[name] = BlueprintField{Null: value == nil, Value: value, Location: source.Locations[fieldPath]}
	}
	name, _ := entry["name"].(string)
	// An env group's identity is its trimmed name, as parseEnvGroup and apply
	// read it, or a padded declaration plans a create beside the existing
	// group (w8/094). A whitespace-only name keeps reaching the parser's error.
	if trimmed := strings.TrimSpace(name); (kind == BlueprintResourceEnvVarGroup || kind == BlueprintResourceBuildSource) && trimmed != "" {
		name = trimmed
	}
	return BlueprintResourceIR{Kind: kind, Name: name, SourcePath: resourcePath, Project: project, Environment: environment, Ungrouped: ungrouped, Fields: fields}
}

// PlanBlueprintIR resolves each normalized declaration exactly once under the
// caller-provided context. It records only field names in an update action,
// retaining the no-secret plan invariant while field-specific handlers decide
// actual patch semantics later.
//
// A resource's refusal (blueprintResourceErrors) does not stop the others'
// plans: every refusal is returned together, as Render's validation lists "a
// list of validation errors" (w36/m952). The list reads and unwraps as its
// first, under the first refused resource's name, so an apply reports what it
// did when this stopped at the first. Any other error stops the plan, and a
// refusal found before it stands in its place, as it did then.
func PlanBlueprintIR(ctx context.Context, ir BlueprintIR, resolver BlueprintStateResolver) (BlueprintPlan, error) {
	if resolver == nil {
		return BlueprintPlan{}, fmt.Errorf("Blueprint current-state resolver is required")
	}
	resources := append([]BlueprintResourceIR(nil), ir.Resources...)
	sort.SliceStable(resources, func(i, j int) bool { return blueprintResourceOrder(resources[i], resources[j]) })
	plan := BlueprintPlan{Actions: make([]BlueprintPlanAction, 0, len(resources))}
	var refused blueprintResourceErrors
	var firstRefused BlueprintResourceIR
	refusal := func() error {
		return fmt.Errorf("plan %s %q: %w", firstRefused.Kind, firstRefused.Name, refused)
	}
	for _, resource := range resources {
		current, exists, err := resolver.ResolveBlueprintResource(ctx, resource.Kind, resource.Name)
		if err != nil {
			if len(refused) > 0 {
				return BlueprintPlan{}, refusal()
			}
			return BlueprintPlan{}, fmt.Errorf("resolve %s %q: %w", resource.Kind, resource.Name, err)
		}
		if actionResolver, ok := resolver.(BlueprintActionResolver); ok {
			action, err := actionResolver.PlanBlueprintResource(ctx, resource, current, exists)
			var more blueprintResourceErrors
			switch {
			case errors.As(err, &more):
				if len(refused) == 0 {
					firstRefused = resource
				}
				refused = append(refused, more...)
				continue
			case err != nil && len(refused) > 0:
				return BlueprintPlan{}, refusal()
			case err != nil:
				return BlueprintPlan{}, fmt.Errorf("plan %s %q: %w", resource.Kind, resource.Name, err)
			}
			if action.Kind == "" {
				action.Kind = resource.Kind
			}
			if action.Name == "" {
				action.Name = resource.Name
			}
			if action.SourcePath == "" {
				action.SourcePath = resource.SourcePath
			}
			plan.Actions = append(plan.Actions, action)
			continue
		}
		action := BlueprintPlanAction{Kind: resource.Kind, Name: resource.Name, SourcePath: resource.SourcePath}
		if !exists {
			action.Operation = BlueprintPlanCreate
			plan.Actions = append(plan.Actions, action)
			continue
		}
		action.ResourceID = current.ID
		action.ChangedFields = changedBlueprintFields(resource.Fields, current.Fields)
		if len(action.ChangedFields) == 0 {
			action.Operation = BlueprintPlanNoop
		} else {
			action.Operation = BlueprintPlanUpdate
		}
		plan.Actions = append(plan.Actions, action)
	}
	if len(refused) > 0 {
		return BlueprintPlan{}, refusal()
	}
	return plan, nil
}

func changedBlueprintFields(desired map[string]BlueprintField, current map[string]any) []BlueprintFieldChange {
	var changes []BlueprintFieldChange
	for name, field := range desired {
		want := field.Value
		if field.Null {
			want = nil
		}
		if got, ok := current[name]; !ok || !reflect.DeepEqual(want, got) {
			changes = append(changes, BlueprintFieldChange{Path: name})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes
}

func blueprintResourceOrder(left, right BlueprintResourceIR) bool {
	leftRank, rightRank := blueprintResourceRank(left.Kind), blueprintResourceRank(right.Kind)
	if leftRank != rightRank {
		return leftRank < rightRank
	}
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	return left.SourcePath < right.SourcePath
}

func blueprintResourceRank(kind BlueprintResourceKind) int {
	switch kind {
	case BlueprintResourceEnvVarGroup:
		return 0
	case BlueprintResourcePostgres:
		return 1
	case BlueprintResourceKeyValue:
		return 2
	case BlueprintResourceBuildSource:
		return 3
	case BlueprintResourceService:
		return 4
	default:
		return 5
	}
}

// blueprintDuplicateHostProblems refuses a host two declarations claim, or a
// host and its www/apex sibling, which a claim reserves too
// (hostClaims.claimedElsewhere). The apply would create the first service and
// refuse the second, half-applying the Blueprint; validation never saw it,
// because its host checks compare each service with existing ones only
// (w5/105). One service may list its own sibling.
func blueprintDuplicateHostProblems(source *BlueprintSource, ir BlueprintIR) []BlueprintSourceProblem {
	type claim struct {
		resource int
		pointer  string
	}
	claimed := map[string]claim{}
	var problems []BlueprintSourceProblem
	for index, resource := range ir.Resources {
		check := func(value any, pointer string) {
			host, _ := value.(string)
			if host = normalizeHostname(host); host == "" {
				return
			}
			for _, key := range []string{host, wwwSibling(host)} {
				if first, ok := claimed[key]; ok && first.resource != index {
					location := source.Locations[pointer]
					problems = append(problems, BlueprintSourceProblem{
						Code: "BLUEPRINT_DUPLICATE_HOST", Path: pointer,
						Message: fmt.Sprintf("host %q is already claimed at %s; a host, and its www or apex sibling, can belong to one service", host, first.pointer),
						Line:    location.Line, Column: location.Column,
					})
					return
				}
			}
			if _, ok := claimed[host]; !ok {
				claimed[host] = claim{index, pointer}
			}
		}
		domains, _ := resource.Fields["domains"].Value.([]any)
		for i, value := range domains {
			check(value, fmt.Sprintf("%s/domains/%d", resource.SourcePath, i))
		}
		// parseService reads domain only when domains is empty.
		if field, ok := resource.Fields["domain"]; ok && len(domains) == 0 {
			check(field.Value, resource.SourcePath+"/domain")
		}
	}
	return problems
}
