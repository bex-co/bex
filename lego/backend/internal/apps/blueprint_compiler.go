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
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"gopkg.in/yaml.v3"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// BlueprintSourceLocation identifies an input value rather than a transformed
// Go struct field. It survives schema validation so REST, GraphQL, MCP, and
// the dashboard can show the same actionable source location.
type BlueprintSourceLocation struct {
	Line   int
	Column int
}

// BlueprintSourceProblem is the source/schema compiler's stable diagnostic.
// The path is an RFC 6901 JSON Pointer; it is never populated with a secret
// value. Adapter-specific error envelopes translate this one type later.
type BlueprintSourceProblem struct {
	Code    string
	Path    string
	Message string
	Line    int
	Column  int
}

// BlueprintSource is the source-preserving JSON-compatible representation of
// a YAML document. Locations map every explicit JSON Pointer to its YAML node.
// Value is safe to hand to the pinned JSON Schema validator.
type BlueprintSource struct {
	Value     any
	Locations map[string]BlueprintSourceLocation
	// keyLocations map each mapping entry's JSON Pointer to its key, which
	// is what an unknown-property refusal names (w4/632).
	keyLocations map[string]BlueprintSourceLocation
	// authoredPaths maps normalized alias paths back to the customer's YAML.
	authoredPaths map[string]string
	// declaredServiceNames maps a create_new copy's service names to the ones
	// the YAML spells, for secret prompts.
	declaredServiceNames map[string]string
	// services names each declared service's resource (blueprintServiceNames).
	services blueprintServiceNames
	// inertPreviewFields are the JSON Pointers of preview-only fields a
	// Blueprint that enables no preview environment declares: accepted with
	// no effect, each earning a warning notice (w32/032, w4/810).
	inertPreviewFields []string
	// plainText maps each YAML boolean's and number's JSON Pointer to its
	// authored text, which it becomes where the schema wants a string
	// (w8-routine/469, w8-routine/m998).
	plainText map[string]string
	// unreadNumbers holds, by JSON Pointer, the refusal of each number JSON
	// cannot spell (0x1F, 08). Value has its text, which a field that wants a
	// string takes; any other field gives the refusal.
	unreadNumbers map[string]BlueprintSourceProblem
	// ignoredKeys lists, by the JSON Pointer of an envVars entry or of its
	// fromService, the keys there that Render ignores, in the order written.
	// Value does not have them (blueprintIgnoredKeyWarnings).
	ignoredKeys map[string][]string
}

var renderBlueprintSchemaOnce = sync.OnceValues(compileRenderBlueprintSchema)

// CompileBlueprintSource parses exactly one YAML document, rejects YAML forms
// that have no unambiguous JSON meaning, validates it against the reviewed
// Render schema plus the local x-bex overlay, and returns the independently
// actionable parse/schema errors it can discover, the first
// blueprintMaxProblems of them. It performs no auth, state lookup, or mutation.
func CompileBlueprintSource(manifest string) (*BlueprintSource, []BlueprintSourceProblem) {
	source, problems := parseBlueprintSource(manifest)
	if len(problems) > 0 {
		return source, listBlueprintSourceProblems(problems, true)
	}
	registry, err := RenderBlueprintCapabilityRegistry()
	if err != nil {
		return source, []BlueprintSourceProblem{{
			Code:    "BLUEPRINT_SCHEMA_UNAVAILABLE",
			Path:    "#",
			Message: "the reviewed Render Blueprint capability registry could not be loaded",
		}}
	}
	if problems := normalizeBlueprintAliases(source, registry); len(problems) > 0 {
		return source, listBlueprintSourceProblems(problems, true)
	}
	dropEmptyUnreadFields(source)
	schema, err := renderBlueprintSchemaOnce()
	if err != nil {
		return source, []BlueprintSourceProblem{{
			Code:    "BLUEPRINT_SCHEMA_UNAVAILABLE",
			Path:    "#",
			Message: "the reviewed Render Blueprint schema could not be loaded",
		}}
	}
	problems, all := blueprintSchemaProblems(schema, source, blueprintSchemaWindow)
	problems = append(problems, blueprintCapabilityProblems(source, registry)...)
	for i := range problems {
		if authored := source.authoredPath(problems[i].Path); authored != problems[i].Path {
			problems[i].Path = authored
			location := lookupBlueprintLocation(authored, source.Locations)
			problems[i].Line, problems[i].Column = location.Line, location.Column
		}
	}
	return source, listBlueprintSourceProblems(problems, all)
}

// blueprintSourceProblemsError adapts compiler diagnostics to stack callers
// that still use an error return. Validation adapters consume the complete
// problem list directly; mutation callers receive the first deterministic
// diagnostic and never reach a write.
func blueprintSourceProblemsError(problems []BlueprintSourceProblem) error {
	if len(problems) == 0 {
		return nil
	}
	problem := problems[0]
	return fmt.Errorf("%w: %s", core.ErrBadRequest, problem.Message)
}

// blueprintCapabilityProblems rejects source constructs that the upstream
// schema intentionally permits but bex cannot represent truthfully. Keeping
// this immediately after schema validation means every caller fails before a
// state lookup or write, with the source path that needs changing.
//
// A preview-only field (previewValue, w32/032; previewPlan,
// previewDiskSizeGB and a service's previews.plan and previews.numInstances,
// w4/810; the deprecated root previewsExpireAfterDays, w4/816) is judged by
// the whole file: Render applies it only in preview environments, so in a
// file that enables none it changes nothing and is recorded for a warning; in
// a file that enables them it is refused with the toggle, so preview intent is
// never silently dropped.
func blueprintCapabilityProblems(source *BlueprintSource, registry *BlueprintCapabilityRegistry) []BlueprintSourceProblem {
	var previews blueprintPreviewScan
	problems := blueprintCapabilityProblemsAt(source.Value, nil, source.Locations, registry, blueprintCapabilityContext{kind: blueprintCapabilityRoot}, &previews)
	if previews.enabled {
		return append(problems, previews.previewOnly...)
	}
	inert := previews.previewOnly // in source order, as the notices read
	sort.SliceStable(inert, func(i, j int) bool {
		if inert[i].Line != inert[j].Line {
			return inert[i].Line < inert[j].Line
		}
		return inert[i].Column < inert[j].Column
	})
	for _, problem := range inert {
		source.inertPreviewFields = append(source.inertPreviewFields, problem.Path)
	}
	return problems
}

// blueprintPreviewSizing returns a previews object that turns nothing on
// (generation absent or off, which Render reads as off) but sets what
// previews would use, a service's previews.plan and previews.numInstances,
// without its generation, so the walk judges each setting as a preview-only
// field (w4/810). ok is false for any other object.
func blueprintPreviewSizing(value any, context blueprintCapabilityContext, registry *BlueprintCapabilityRegistry) (map[string]any, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	if generation, present := object["generation"]; present && generation != "off" {
		return nil, false
	}
	sizing := make(map[string]any, len(object))
	for field, setting := range object {
		if field == "generation" {
			continue
		}
		if !registry.Fields[blueprintFieldCapabilityPointer(context, field)].AcceptWithoutPreviews {
			return nil, false
		}
		sizing[field] = setting
	}
	return sizing, len(sizing) > 0
}

// previewOnlyFieldName is the preview-only field at a JSON Pointer as a
// Blueprint spells it: a service's previews.plan and previews.numInstances
// keep their parent, which a bare plan would lose.
func previewOnlyFieldName(pointer string) string {
	field := pointerLeaf(pointer)
	if strings.HasSuffix(pointer, "/previews/"+field) {
		return "previews." + field
	}
	return field
}

// blueprintPreviewScan is what one capability walk learns about previews:
// whether a preview toggle enables them, and the refusal each preview-only
// field would earn if one does.
type blueprintPreviewScan struct {
	enabled     bool
	previewOnly []BlueprintSourceProblem
}

// blueprintCapabilityContext identifies the reviewed schema object currently
// being visited. It is deliberately independent of the Go decoder structs: a
// field must pass this gate before an adapter is allowed to approximate it.
// base is used for inline schema objects whose registry entries are not a
// named definition (for example serverService.scaling).
type blueprintCapabilityContext struct {
	kind blueprintCapabilityKind
	base string
}

type blueprintCapabilityKind string

// blueprintEnvironmentPropertyPrefix is the schema pointer prefix for a
// project environment's own (non-resource) properties.
const blueprintEnvironmentPropertyPrefix = "#/definitions/environment/allOf/1/properties/"

const (
	blueprintCapabilityRoot               blueprintCapabilityKind = "root"
	blueprintCapabilityResources          blueprintCapabilityKind = "resources"
	blueprintCapabilityProject            blueprintCapabilityKind = "project"
	blueprintCapabilityEnvironment        blueprintCapabilityKind = "environment"
	blueprintCapabilityServices           blueprintCapabilityKind = "services"
	blueprintCapabilityServer             blueprintCapabilityKind = "serverService"
	blueprintCapabilityCron               blueprintCapabilityKind = "cronService"
	blueprintCapabilityStatic             blueprintCapabilityKind = "staticService"
	blueprintCapabilityWorkflow           blueprintCapabilityKind = "workflowService"
	blueprintCapabilityDatabase           blueprintCapabilityKind = "database"
	blueprintCapabilityKeyValue           blueprintCapabilityKind = "redisServer"
	blueprintCapabilityEnvGroup           blueprintCapabilityKind = "envVarGroup"
	blueprintCapabilityEnvKeyValue        blueprintCapabilityKind = "envVarFromKeyValue"
	blueprintCapabilityEnvDatabase        blueprintCapabilityKind = "envVarFromDatabase"
	blueprintCapabilityEnvService         blueprintCapabilityKind = "envVarFromService"
	blueprintCapabilityEnvGroupReference  blueprintCapabilityKind = "envVarFromGroup"
	blueprintCapabilityImage              blueprintCapabilityKind = "image"
	blueprintCapabilityRegistryCredential blueprintCapabilityKind = "registryCredential"
	blueprintCapabilityBuildFilter        blueprintCapabilityKind = "buildFilter"
	blueprintCapabilityDisk               blueprintCapabilityKind = "disk"
	blueprintCapabilityIPAllowList        blueprintCapabilityKind = "ipAllowList"
	blueprintCapabilityReadReplica        blueprintCapabilityKind = "readReplica"
	blueprintCapabilityHeader             blueprintCapabilityKind = "header"
	blueprintCapabilityRoute              blueprintCapabilityKind = "route"
	blueprintCapabilityRootPreviews       blueprintCapabilityKind = "rootPreviews"
	blueprintCapabilityServicePreviews    blueprintCapabilityKind = "servicePreviews"
	blueprintCapabilityStaticPreviews     blueprintCapabilityKind = "staticServicePreviews"
	blueprintCapabilityBuildSource        blueprintCapabilityKind = "buildSource"
	blueprintCapabilityBuildSourceGit     blueprintCapabilityKind = "buildSourceGit"
)

func blueprintCapabilityProblemsAt(value any, path []string, locations map[string]BlueprintSourceLocation, registry *BlueprintCapabilityRegistry, context blueprintCapabilityContext, previews *blueprintPreviewScan) []BlueprintSourceProblem {
	if list, ok := value.([]any); ok {
		var problems []BlueprintSourceProblem
		for index, item := range list {
			itemContext := context
			if context.kind == blueprintCapabilityServices {
				itemContext = blueprintServiceCapabilityContext(item)
			} else if context.kind == blueprintCapabilityEnvKeyValue || context.kind == blueprintCapabilityEnvDatabase || context.kind == blueprintCapabilityEnvService || context.kind == blueprintCapabilityEnvGroupReference {
				itemContext = blueprintEnvVarCapabilityContext(item)
			}
			problems = append(problems, blueprintCapabilityProblemsAt(item, append(path, strconv.Itoa(index)), locations, registry, itemContext, previews)...)
		}
		return problems
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	if problem, refused := blueprintWholeEntryProblem(path, locations, context); refused {
		return []BlueprintSourceProblem{problem}
	}
	var problems []BlueprintSourceProblem
	problems = append(problems, blueprintProjectEnvironmentsProblems(object, path, locations, context)...)
	problems = append(problems, blueprintPrebuiltImageProblems(object, path, locations, context)...)
	problems = append(problems, blueprintServiceRuntimeProblems(object, path, locations, context)...)
	for field, child := range object {
		fieldPath := append(append([]string(nil), path...), field)
		pointer := renderSchemaPointer(fieldPath)
		location := lookupBlueprintLocation(pointer, locations)
		located := func(code, message string) BlueprintSourceProblem {
			return BlueprintSourceProblem{Code: code, Path: pointer, Message: message, Line: location.Line, Column: location.Column}
		}
		problem := func(code, message string) {
			problems = append(problems, located(code, message))
		}
		if field == "builder" {
			problem("BLUEPRINT_EXTENSION_REQUIRED", "bex build strategy must be written as x-bex.builder; builder is not a Render Blueprint field")
			continue
		}
		if field == "x-bex" {
			continue // local extension vocabulary is validated by its own schema.
		}
		capabilityPointer := blueprintFieldCapabilityPointer(context, field)
		capability := registry.Fields[capabilityPointer]
		if capability.AcceptPreviewOptOut {
			if child == false || previewsDisabled(child) {
				continue // explicitly disabled: no preview state to materialize
			}
			childContext := blueprintChildCapabilityContext(context, field, child)
			if sizing, ok := blueprintPreviewSizing(child, childContext, registry); ok {
				problems = append(problems, blueprintCapabilityProblemsAt(sizing, fieldPath, locations, registry, childContext, previews)...)
				continue // turns nothing on; each size is a preview-only field
			}
			previews.enabled = true // refused below
		}
		if capability.AcceptWithoutPreviews {
			previews.previewOnly = append(previews.previewOnly, located("BLUEPRINT_CAPABILITY_UNSUPPORTED", blueprintUnsupportedCapabilityMessage(registry, previewOnlyFieldName(pointer), capabilityPointer)))
			continue
		}
		if blueprintCapabilityUnsupported(registry, capabilityPointer) {
			problem("BLUEPRINT_CAPABILITY_UNSUPPORTED", blueprintUnsupportedCapabilityMessage(registry, field, capabilityPointer))
			continue
		}
		if enumPointer := blueprintFieldEnumCapabilityPointer(context, field); enumPointer != "" && blueprintEnumCapabilityUnsupported(registry, enumPointer, blueprintEncodedValue(child)) {
			problem("BLUEPRINT_CAPABILITY_UNSUPPORTED", blueprintUnsupportedEnumMessage(registry, field, enumPointer, blueprintEncodedValue(child)))
			continue
		}
		childContext := blueprintChildCapabilityContext(context, field, child)
		problems = append(problems, blueprintCapabilityProblemsAt(child, fieldPath, locations, registry, childContext, previews)...)
	}
	return problems
}

// blueprintWholeEntryProblem refuses a services[] entry whose kind bex does
// not offer at all with ONE diagnostic on its type, instead of one per field:
// every workflowService field is classified unsupported, but five "X is not
// available" lines for a single declaration read as five independent edits.
func blueprintWholeEntryProblem(path []string, locations map[string]BlueprintSourceLocation, context blueprintCapabilityContext) (BlueprintSourceProblem, bool) {
	if context.kind != blueprintCapabilityWorkflow {
		return BlueprintSourceProblem{}, false
	}
	pointer := renderSchemaPointer(append(append([]string(nil), path...), "type"))
	location := lookupBlueprintLocation(pointer, locations)
	return BlueprintSourceProblem{
		Code:    "BLUEPRINT_CAPABILITY_UNSUPPORTED",
		Path:    pointer,
		Message: "Render Workflows (type: workflow) are not available on bex",
		Line:    location.Line,
		Column:  location.Column,
	}, true
}

// blueprintProjectEnvironmentsProblems keeps a project declaring at least one
// environment. Render's 2026-10 schema stopped requiring projects[].environments
// so a project can carry only buildSources, but the Blueprint spec still says
// "Each project must have at least one environment", and bex materializes a
// project from its environments: an environment-less project would apply as a
// silent no-op, the false success ADR049 exists to prevent. An empty list is
// as environment-less as a missing key (w8/407).
func blueprintProjectEnvironmentsProblems(object map[string]any, path []string, locations map[string]BlueprintSourceLocation, context blueprintCapabilityContext) []BlueprintSourceProblem {
	if context.kind != blueprintCapabilityProject {
		return nil
	}
	environments, declared := object["environments"]
	if list, isList := environments.([]any); declared && (!isList || len(list) > 0) {
		return nil // a non-list value is the schema's refusal
	}
	// A project may hold only build sources (Render's 2026-10 schema); the
	// apply creates the project itself for them (ADR097 § Blueprints).
	if sources, _ := object["buildSources"].([]any); len(sources) > 0 {
		return nil
	}
	if declared {
		path = append(append([]string(nil), path...), "environments")
	}
	pointer := renderSchemaPointer(path)
	location := lookupBlueprintLocation(pointer, locations)
	return []BlueprintSourceProblem{{
		Code:    "BLUEPRINT_PROJECT_ENVIRONMENTS_REQUIRED",
		Path:    pointer,
		Message: "a project must define at least one environment",
		Line:    location.Line,
		Column:  location.Column,
	}}
}

// blueprintRuntimeField is a service field that only some build strategies
// read.
type blueprintRuntimeField struct {
	field  string
	unread bool // the service's build strategy does not read it
	// message says what does read it.
	message string
}

// blueprintRuntimeFields judges the fields whose meaning depends on the build
// strategy the service at context selects.
func blueprintRuntimeFields(object map[string]any, context blueprintCapabilityContext) []blueprintRuntimeField {
	if context.kind != blueprintCapabilityServer && context.kind != blueprintCapabilityCron {
		return nil
	}
	runtime, _ := object["runtime"].(string)
	runtime = strings.ToLower(strings.TrimSpace(runtime))
	switch {
	case runtime == "", blueprintNativeRuntime(runtime), runtime == "docker", runtime == "image", runtime == "static":
	default:
		// The schema refuses a runtime outside its enum at services[N].runtime.
		// Judging the build fields against it would only add a false second
		// error calling a misspelled native runtime a Dockerfile or
		// prebuilt-image service (w8/238).
		return nil
	}
	_, hasImage := object["image"]
	// Beside buildSource the service declares no runtime: the build source's
	// decides, so the link judges dockerCommand (buildSourceStartRule, w3/069).
	_, linked := object["buildSource"]
	// runtime docker beside x-bex.builder: buildpack is a buildpack build
	// (w5/m117), so only runtime docker without it reads a Dockerfile.
	extension, _ := object["x-bex"].(map[string]any)
	builder, _ := extension["builder"].(string)
	dockerfileBuild := runtime == "docker" && !strings.EqualFold(builder, buildBuildpack)
	return []blueprintRuntimeField{
		{
			field:   "buildCommand",
			unread:  hasImage || !blueprintNativeRuntime(runtime),
			message: "buildCommand requires a native runtime (elixir, go, node, python, ruby, or rust); bex does not run it for Dockerfile or prebuilt-image services",
		},
		{
			field:   "dockerCommand",
			unread:  !linked && !blueprintReadsDockerCommand(runtime, builder),
			message: "dockerCommand requires a Dockerfile build or a prebuilt image: runtime docker, without x-bex.builder buildpack, or runtime image; a native or buildpack build takes startCommand",
		},
		{
			field:   "dockerfilePath",
			unread:  hasImage || !dockerfileBuild,
			message: "dockerfilePath requires a Dockerfile build: runtime docker, without x-bex.builder buildpack",
		},
		{
			field:   "dockerContext",
			unread:  !dockerfileBuild,
			message: "dockerContext requires a Dockerfile build: runtime docker, without x-bex.builder buildpack",
		},
	}
}

// dropEmptyUnreadFields takes out of each service an empty field its build
// strategy does not read, so it is as if left out: Render syncs `buildCommand:
// ""` on a Docker service (w8-routine/m998). One with a value is refused
// (blueprintServiceRuntimeProblems).
func dropEmptyUnreadFields(source *BlueprintSource) {
	root, _ := source.Value.(map[string]any)
	forEachBlueprintContainer(root, func(c blueprintContainer) {
		services, _ := c.value["services"].([]any)
		for _, entry := range services {
			service, _ := entry.(map[string]any)
			if _, linked := service["buildSource"]; linked {
				continue // the schema refuses the build fields beside it, empty or not
			}
			for _, field := range blueprintRuntimeFields(service, blueprintServiceCapabilityContext(service)) {
				if value := service[field.field]; field.unread && (value == nil || value == "") {
					delete(service, field.field)
				}
			}
		}
	})
}

// blueprintServiceRuntimeProblems refuses a field the service's build strategy
// does not read. The registry classifies the field as translated because
// native runtimes implement it; this check prevents a Dockerfile or
// prebuilt-image service from retaining the field without an effect.
func blueprintServiceRuntimeProblems(object map[string]any, path []string, locations map[string]BlueprintSourceLocation, context blueprintCapabilityContext) []BlueprintSourceProblem {
	_, hasImage := object["image"]
	var problems []BlueprintSourceProblem
	for _, rule := range blueprintRuntimeFields(object, context) {
		if _, declared := object[rule.field]; !declared || !rule.unread {
			continue
		}
		// blueprintPrebuiltImageProblems refuses it beside an image (w5/090).
		if hasImage && slices.ContainsFunc(prebuiltImageSourceFields, func(f prebuiltImageSourceField) bool { return f.blueprintName == rule.field }) {
			continue
		}
		fieldPath := append(append([]string(nil), path...), rule.field)
		pointer := renderSchemaPointer(fieldPath)
		location := lookupBlueprintLocation(pointer, locations)
		problems = append(problems, BlueprintSourceProblem{
			Code:    "BLUEPRINT_CAPABILITY_INCOMPATIBLE",
			Path:    pointer,
			Message: rule.message,
			Line:    location.Line,
			Column:  location.Column,
		})
	}
	return problems
}

// nativeRuntimes is the closed set of Render native source-build runtimes.
var nativeRuntimes = []string{"elixir", "go", "node", "python", "ruby", "rust"}

func blueprintNativeRuntime(runtime string) bool {
	return slices.Contains(nativeRuntimes, runtime)
}

type prebuiltImageSourceField struct {
	blueprintName string
	createName    string
	// declaredInCreate probes the direct create API's spelling of the field;
	// nil marks a Blueprint-only field the create API does not expose.
	declaredInCreate func(CreateRequest) bool
}

// prebuiltImageSourceFields is the shared policy for settings that only have
// meaning while a service builds from Git. The Blueprint compiler rejects the
// declared build fields; the direct create API checks the subset it exposes.
// An entry with no blueprintName is create-only: the compiler's loop finds no
// such top-level field, and the Blueprint spelling (x-bex.builder) reaches the
// create check through the parse. Auto-Deploy is create-only too: on a
// Blueprint image entry it has no effect, and parseService drops it (w8/405).
// Its two rows are the two names a create takes it under (autoDeployField).
var prebuiltImageSourceFields = []prebuiltImageSourceField{
	{blueprintName: "repo", createName: "repo", declaredInCreate: func(req CreateRequest) bool { return req.Repo != "" }},
	{blueprintName: "branch", createName: "branch", declaredInCreate: func(req CreateRequest) bool { return req.Branch != "" }},
	{blueprintName: "rootDir", createName: "rootDir", declaredInCreate: func(req CreateRequest) bool { return req.RootDir != "" }},
	{blueprintName: "buildFilter", createName: "buildFilter", declaredInCreate: func(req CreateRequest) bool { return req.BuildFilter != nil }},
	{blueprintName: "buildCommand", createName: "buildCommand", declaredInCreate: func(req CreateRequest) bool { return req.BuildCommand != "" }},
	{blueprintName: "dockerfilePath", createName: "dockerfilePath", declaredInCreate: func(req CreateRequest) bool { return req.DockerfilePath != "" }},
	{createName: "autoDeploy", declaredInCreate: func(req CreateRequest) bool { return autoDeployOnAs(req, "autoDeploy") }},
	{createName: "autoDeployTrigger", declaredInCreate: func(req CreateRequest) bool { return autoDeployOnAs(req, "autoDeployTrigger") }},
	// A prebuilt image builds nothing, so a builder other than the default is
	// never used (w5/090).
	{createName: "builder", declaredInCreate: func(req CreateRequest) bool {
		builder := strings.ToLower(strings.TrimSpace(req.Builder))
		return builder != "" && builder != "auto"
	}},
}

// autoDeployField is the argument a write sent Auto-Deploy as. Only
// autoDeployTrigger sets checksPass (parseAutoDeploy, w34-routine/582).
func autoDeployField(checksPass *bool) string {
	if checksPass != nil {
		return "autoDeployTrigger"
	}
	return "autoDeploy"
}

// autoDeployOnAs reports whether req turns Auto-Deploy on under the name field.
func autoDeployOnAs(req CreateRequest, field string) bool {
	return req.AutoDeploy != nil && *req.AutoDeploy && autoDeployField(req.AutoDeployChecksPass) == field
}

// errPrebuiltImageField refuses a build-from-git setting on a prebuilt-image
// service, on create and on every later write alike (w4/m99, w4/417).
func errPrebuiltImageField(field string) error {
	return fmt.Errorf("%w: %s", core.ErrBadRequest, prebuiltImageSourceFieldMessage(field))
}

func prebuiltImageSourceFieldMessage(field string) string {
	if field == "repo" {
		return "a service cannot declare both image and repo; remove repo or deploy from repo instead"
	}
	return "prebuilt image services cannot declare " + field + "; remove it or deploy from repo instead"
}

// blueprintPrebuiltImageProblems rejects source-build settings on a service
// that supplies a prebuilt image. The App controller intentionally skips all
// build and git-push behavior for such a service, so retaining these settings
// in the CR would make a successful Blueprint apply a silent no-op.
func blueprintPrebuiltImageProblems(object map[string]any, path []string, locations map[string]BlueprintSourceLocation, context blueprintCapabilityContext) []BlueprintSourceProblem {
	if context.kind != blueprintCapabilityServer && context.kind != blueprintCapabilityCron && context.kind != blueprintCapabilityStatic {
		return nil
	}
	runtime, _ := object["runtime"].(string)
	_, hasImage := object["image"]
	if !hasImage && !strings.EqualFold(runtime, "image") {
		return nil
	}
	// A static site has no prebuilt-image path at all (ADR029): the schema's
	// runtime enum is shared, so `runtime: static` + image validates as a
	// server service — the image field itself is the incompatibility here,
	// not the build-from-git settings beside it (repo is required for static).
	if context.kind == blueprintCapabilityStatic {
		fieldPath := append(append([]string(nil), path...), "image")
		pointer := renderSchemaPointer(fieldPath)
		location := lookupBlueprintLocation(pointer, locations)
		return []BlueprintSourceProblem{{
			Code:    "BLUEPRINT_CAPABILITY_INCOMPATIBLE",
			Path:    pointer,
			Message: "a static site builds from a Git repo; a prebuilt image is not supported",
			Line:    location.Line,
			Column:  location.Column,
		}}
	}
	problems := make([]BlueprintSourceProblem, 0, len(prebuiltImageSourceFields))
	for _, sourceField := range prebuiltImageSourceFields {
		if _, declared := object[sourceField.blueprintName]; !declared {
			continue
		}
		fieldPath := append(append([]string(nil), path...), sourceField.blueprintName)
		pointer := renderSchemaPointer(fieldPath)
		location := lookupBlueprintLocation(pointer, locations)
		problems = append(problems, BlueprintSourceProblem{
			Code:    "BLUEPRINT_CAPABILITY_INCOMPATIBLE",
			Path:    pointer,
			Message: prebuiltImageSourceFieldMessage(sourceField.blueprintName),
			Line:    location.Line,
			Column:  location.Column,
		})
	}
	// A prebuilt image builds nothing, so a builder beside it is never used
	// (w5/090); "auto" is the default and names no build.
	if extension, _ := object["x-bex"].(map[string]any); extension != nil {
		if builder, _ := extension["builder"].(string); builder != "" && !strings.EqualFold(builder, "auto") {
			fieldPath := append(append([]string(nil), path...), "x-bex", "builder")
			pointer := renderSchemaPointer(fieldPath)
			location := lookupBlueprintLocation(pointer, locations)
			problems = append(problems, BlueprintSourceProblem{
				Code:    "BLUEPRINT_CAPABILITY_INCOMPATIBLE",
				Path:    pointer,
				Message: prebuiltImageSourceFieldMessage("x-bex.builder"),
				Line:    location.Line,
				Column:  location.Column,
			})
		}
	}
	return problems
}

func blueprintFieldCapabilityPointer(context blueprintCapabilityContext, field string) string {
	if context.base != "" {
		return context.base + "/properties/" + field
	}
	switch context.kind {
	case blueprintCapabilityRoot:
		switch field {
		case "services", "databases", "envVarGroups":
			return "#/definitions/resources/properties/" + field
		case "buildSources", "previews", "previewsEnabled", "previewsExpireAfterDays", "projects", "ungrouped", "version":
			return "#/allOf/1/properties/" + field
		}
	case blueprintCapabilityResources:
		// The resources kind is the ungrouped block, whose own buildSources
		// property sits beside the shared resource collections.
		if field == "buildSources" {
			return "#/allOf/1/properties/ungrouped/properties/" + field
		}
		return "#/definitions/resources/properties/" + field
	case blueprintCapabilityEnvironment:
		switch field {
		case "services", "databases", "envVarGroups":
			return "#/definitions/resources/properties/" + field
		default:
			return blueprintEnvironmentPropertyPrefix + field
		}
	case blueprintCapabilityIPAllowList:
		return "#/definitions/ipAllowList/items/properties/" + field
	}
	if context.kind == "" {
		return ""
	}
	return "#/definitions/" + string(context.kind) + "/properties/" + field
}

// blueprintResourceChildContexts maps a resources-family collection field to
// its child capability context — the same triple under the root, the ungrouped
// resources block, and a project environment.
var blueprintResourceChildContexts = map[string]blueprintCapabilityContext{
	"services":     {kind: blueprintCapabilityServices},
	"databases":    {kind: blueprintCapabilityDatabase},
	"envVarGroups": {kind: blueprintCapabilityEnvGroup},
	"buildSources": {kind: blueprintCapabilityBuildSource},
}

// blueprintEnvVarChildContexts is shared by the four env-var entry kinds:
// which reference form an entry uses is decided per item, so every kind
// resolves the same two reference objects.
var blueprintEnvVarChildContexts = map[string]blueprintCapabilityContext{
	"fromDatabase": {base: "#/definitions/envVarFromDatabase/properties/fromDatabase"},
	"fromService":  {base: "#/definitions/envVarFromService/properties/fromService"},
}

// blueprintServiceChildContexts builds the shared service child-context row.
// scaling and maintenanceMode are inline schema objects under the service
// kind's own definition, and the previews child kind differs per service kind.
func blueprintServiceChildContexts(kind, previews blueprintCapabilityKind) map[string]blueprintCapabilityContext {
	return map[string]blueprintCapabilityContext{
		"image":              {kind: blueprintCapabilityImage},
		"registryCredential": {kind: blueprintCapabilityRegistryCredential},
		"envVars":            {kind: blueprintCapabilityEnvKeyValue},
		"buildFilter":        {kind: blueprintCapabilityBuildFilter},
		"disk":               {kind: blueprintCapabilityDisk},
		"ipAllowList":        {kind: blueprintCapabilityIPAllowList},
		"previews":           {kind: previews},
		"scaling":            {base: "#/definitions/" + string(kind) + "/properties/scaling"},
		"maintenanceMode":    {base: "#/definitions/" + string(kind) + "/properties/maintenanceMode"},
		"headers":            {kind: blueprintCapabilityHeader},
		"routes":             {kind: blueprintCapabilityRoute},
	}
}

// blueprintChildContexts resolves (parent kind, field) to the child's
// capability context. A field absent from its kind's row — including every
// field under the previews kinds — yields the zero context.
var blueprintChildContexts = map[blueprintCapabilityKind]map[string]blueprintCapabilityContext{
	blueprintCapabilityRoot: mergedBlueprintMaps(blueprintResourceChildContexts, map[string]blueprintCapabilityContext{
		"ungrouped": {kind: blueprintCapabilityResources},
		"projects":  {kind: blueprintCapabilityProject},
		"previews":  {kind: blueprintCapabilityRootPreviews},
	}),
	blueprintCapabilityResources: blueprintResourceChildContexts,
	blueprintCapabilityProject: {
		"environments": {kind: blueprintCapabilityEnvironment},
		"buildSources": {kind: blueprintCapabilityBuildSource},
	},
	blueprintCapabilityEnvironment: mergedBlueprintMaps(blueprintResourceChildContexts, map[string]blueprintCapabilityContext{
		"networking":  {base: blueprintEnvironmentPropertyPrefix + "networking"},
		"permissions": {base: blueprintEnvironmentPropertyPrefix + "permissions"},
	}),
	blueprintCapabilityServer: blueprintServiceChildContexts(blueprintCapabilityServer, blueprintCapabilityServicePreviews),
	blueprintCapabilityCron:   blueprintServiceChildContexts(blueprintCapabilityCron, blueprintCapabilityServicePreviews),
	blueprintCapabilityStatic: blueprintServiceChildContexts(blueprintCapabilityStatic, blueprintCapabilityStaticPreviews),
	blueprintCapabilityDatabase: {
		"ipAllowList":      {kind: blueprintCapabilityIPAllowList},
		"readReplicas":     {kind: blueprintCapabilityReadReplica},
		"highAvailability": {base: "#/definitions/database/properties/highAvailability"},
	},
	blueprintCapabilityKeyValue: {
		"ipAllowList": {kind: blueprintCapabilityIPAllowList},
	},
	blueprintCapabilityEnvGroup: {
		"envVars": {kind: blueprintCapabilityEnvKeyValue},
	},
	blueprintCapabilityBuildSource: {
		"git":   {kind: blueprintCapabilityBuildSourceGit},
		"image": {kind: blueprintCapabilityImage},
	},
	blueprintCapabilityBuildSourceGit: {
		"registryCredential": {kind: blueprintCapabilityRegistryCredential},
		"buildFilter":        {kind: blueprintCapabilityBuildFilter},
		"envVars":            {kind: blueprintCapabilityEnvKeyValue},
	},
	blueprintCapabilityEnvKeyValue:       blueprintEnvVarChildContexts,
	blueprintCapabilityEnvDatabase:       blueprintEnvVarChildContexts,
	blueprintCapabilityEnvService:        blueprintEnvVarChildContexts,
	blueprintCapabilityEnvGroupReference: blueprintEnvVarChildContexts,
}

func blueprintChildCapabilityContext(context blueprintCapabilityContext, field string, _ any) blueprintCapabilityContext {
	if context.base != "" {
		return blueprintCapabilityContext{base: context.base + "/properties/" + field}
	}
	return blueprintChildContexts[context.kind][field]
}

func blueprintServiceCapabilityContext(value any) blueprintCapabilityContext {
	service, _ := value.(map[string]any)
	serviceType, _ := service["type"].(string)
	if isKeyValueType(serviceType) {
		return blueprintCapabilityContext{kind: blueprintCapabilityKeyValue}
	}
	if serviceType == "cron" {
		return blueprintCapabilityContext{kind: blueprintCapabilityCron}
	}
	if serviceType == "workflow" {
		return blueprintCapabilityContext{kind: blueprintCapabilityWorkflow}
	}
	if runtime, _ := service["runtime"].(string); runtime == "static" {
		return blueprintCapabilityContext{kind: blueprintCapabilityStatic}
	}
	return blueprintCapabilityContext{kind: blueprintCapabilityServer}
}

func blueprintEnvVarCapabilityContext(value any) blueprintCapabilityContext {
	entry, _ := value.(map[string]any)
	switch {
	case entry["fromDatabase"] != nil:
		return blueprintCapabilityContext{kind: blueprintCapabilityEnvDatabase}
	case entry["fromService"] != nil:
		return blueprintCapabilityContext{kind: blueprintCapabilityEnvService}
	case entry["fromGroup"] != nil:
		return blueprintCapabilityContext{kind: blueprintCapabilityEnvGroupReference}
	default:
		return blueprintCapabilityContext{kind: blueprintCapabilityEnvKeyValue}
	}
}

// blueprintCommonServiceEnumPointers covers the enum fields the server and
// cron service kinds share; static deliberately has no plan/runtime enum
// pointer. plan is per kind: Render split its one shared plan enum into
// serverPlan/cronPlan/keyValuePlan/postgresPlan (schema pin 2026-10-02).
var blueprintCommonServiceEnumPointers = map[string]string{
	"runtime":           "#/definitions/runtime/enum",
	"autoDeployTrigger": "#/definitions/autoDeployTrigger/enum",
}

var blueprintPreviewsEnumPointers = map[string]string{
	"generation": "#/definitions/previewsGeneration/enum",
}

// blueprintBaseEnumPointers resolves (inline-object base, field) to the enum
// pointer the registry classifies that field's values under.
var blueprintBaseEnumPointers = map[string]map[string]string{
	blueprintEnvironmentPropertyPrefix + "networking": {
		"isolation": blueprintEnvironmentPropertyPrefix + "networking/properties/isolation/enum",
	},
	blueprintEnvironmentPropertyPrefix + "permissions": {
		"protection": blueprintEnvironmentPropertyPrefix + "permissions/properties/protection/enum",
	},
	"#/definitions/envVarFromDatabase/properties/fromDatabase": {
		"property": "#/definitions/databaseEnvVarProperty/enum",
	},
	"#/definitions/envVarFromService/properties/fromService": {
		"property": "#/definitions/serviceEnvVarProperty/enum",
		"type":     "#/definitions/serviceType/enum",
	},
}

// blueprintKindEnumPointers is blueprintBaseEnumPointers' counterpart for
// named-definition contexts.
var blueprintKindEnumPointers = map[blueprintCapabilityKind]map[string]string{
	blueprintCapabilityServer: mergedBlueprintMaps(blueprintCommonServiceEnumPointers, map[string]string{
		"type":                  "#/definitions/serverService/properties/type/enum",
		"renderSubdomainPolicy": "#/definitions/serverService/properties/renderSubdomainPolicy/enum",
		"plan":                  "#/definitions/serverPlan/enum",
	}),
	blueprintCapabilityCron: mergedBlueprintMaps(blueprintCommonServiceEnumPointers, map[string]string{
		"plan": "#/definitions/cronPlan/enum",
	}),
	blueprintCapabilityStatic: {
		"renderSubdomainPolicy": "#/definitions/staticService/properties/renderSubdomainPolicy/enum",
		"autoDeployTrigger":     "#/definitions/autoDeployTrigger/enum",
	},
	blueprintCapabilityDatabase: {
		"plan":                 "#/definitions/postgresPlan/enum",
		"postgresMajorVersion": "#/definitions/database/properties/postgresMajorVersion/enum",
		"connectionPool":       "#/definitions/connectionPool/enum",
		"region":               "#/definitions/region/enum",
	},
	blueprintCapabilityKeyValue: {
		"type":            "#/definitions/redisServer/properties/type/enum",
		"maxmemoryPolicy": "#/definitions/redisServer/properties/maxmemoryPolicy/enum",
		"persistenceMode": "#/definitions/redisServer/properties/persistenceMode/enum",
		"plan":            "#/definitions/keyValuePlan/enum",
		"region":          "#/definitions/region/enum",
	},
	blueprintCapabilityRoute: {
		"type": "#/definitions/route/properties/type/enum",
	},
	blueprintCapabilityBuildSourceGit: {
		"runtime": "#/definitions/buildSourceRuntime/enum",
		"region":  "#/definitions/region/enum",
	},
	blueprintCapabilityRootPreviews:    blueprintPreviewsEnumPointers,
	blueprintCapabilityServicePreviews: blueprintPreviewsEnumPointers,
	blueprintCapabilityStaticPreviews:  blueprintPreviewsEnumPointers,
}

func blueprintFieldEnumCapabilityPointer(context blueprintCapabilityContext, field string) string {
	if pointer := blueprintBaseEnumPointers[context.base][field]; pointer != "" {
		return pointer
	}
	return blueprintKindEnumPointers[context.kind][field]
}

func blueprintEncodedValue(value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func blueprintUnsupportedCapabilityMessage(registry *BlueprintCapabilityRegistry, field, pointer string) string {
	switch pointer {
	case "#/definitions/cronService/properties/preDeployCommand":
		return "preDeployCommand: cron jobs do not run a pre-deploy phase on bex; put the command at the start of startCommand instead"
	case "#/definitions/staticService/properties/preDeployCommand":
		return "preDeployCommand: static sites do not run a pre-deploy phase; put the command in buildCommand instead"
	case "#/definitions/serverService/properties/disk":
		return "persistent service disks are not available on bex"
	case "#/allOf/1/properties/previews", "#/allOf/1/properties/previewsEnabled", "#/definitions/serverService/properties/previews", "#/definitions/serverService/properties/pullRequestPreviewsEnabled", "#/definitions/staticService/properties/previews", "#/definitions/staticService/properties/pullRequestPreviewsEnabled":
		return "preview environments are not available on bex"
	}
	capability := registry.Fields[pointer]
	if capability.AcceptWithoutPreviews {
		return field + " is not available on bex because preview environments are not available; a Blueprint that enables none accepts it with no effect"
	}
	if reason := tenantFacingReason(capability.Reason); reason != "" {
		return fmt.Sprintf("%s is not available on bex: %s", field, reason)
	}
	return fmt.Sprintf("%s is not available on bex", field)
}

func blueprintUnsupportedEnumMessage(registry *BlueprintCapabilityRegistry, field, pointer, encodedValue string) string {
	var value string
	if json.Unmarshal([]byte(encodedValue), &value) != nil {
		value = encodedValue
	}
	switch pointer {
	case "#/definitions/database/properties/postgresMajorVersion/enum":
		// The create API's wording and supported list, from one source (w8/054).
		return field + ": " + postgres.UnsupportedVersionMessage(value)
	case "#/definitions/serverPlan/enum", "#/definitions/cronPlan/enum", "#/definitions/keyValuePlan/enum", "#/definitions/postgresPlan/enum":
		return "plan names a Render compute plan size that bex does not offer"
	case "#/definitions/serviceType/enum":
		return "fromService type workflow refers to Render Workflows, which are not available on bex"
	case "#/definitions/serviceEnvVarProperty/enum":
		return "fromService property slug is defined only for Render Workflows, which are not available on bex"
	}
	if reason := tenantFacingReason(registry.EnumValues[pointer][encodedValue].Reason); reason != "" {
		return fmt.Sprintf("%s %s is not available on bex: %s", field, encodedValue, reason)
	}
	return fmt.Sprintf("%s uses an unsupported Render Blueprint value", field)
}

// tenantFacingReason is a registry reason cut before its first parenthetical
// or em dash — where reviewed entries cite ADRs, milestones and DO_NOT_DO
// lines a tenant cannot act on (w8/054). The guard test pins that no
// unsupported entry's message leaks such a reference.
func tenantFacingReason(reason string) string {
	// Whole families already have a tenant sentence; reuse it rather than the
	// maintainer's rationale for the classification.
	for _, family := range []struct{ marker, sentence string }{
		{"PR preview environments", "preview environments are not available on bex"},
		{"Render Workflows", "Render Workflows are not available on bex"},
	} {
		if strings.Contains(reason, family.marker) {
			return family.sentence
		}
	}
	for _, cut := range []string{" (", " — "} {
		if i := strings.Index(reason, cut); i >= 0 {
			reason = reason[:i]
		}
	}
	return strings.TrimRight(strings.TrimSpace(reason), ".;:,")
}

// blueprintCapabilityUnsupported makes reviewed registry state authoritative
// for a refusal. A field can occur in several schema definitions; it remains
// unavailable only while every applicable definition is classified unsupported.
// Per-resource handlers refine these candidates as their equivalence work lands.
func blueprintCapabilityUnsupported(registry *BlueprintCapabilityRegistry, pointers ...string) bool {
	if registry == nil || len(pointers) == 0 {
		return false
	}
	for _, pointer := range pointers {
		capability, ok := registry.Fields[pointer]
		if !ok || capability.State != BlueprintCapabilityUnsupported {
			return false
		}
	}
	return true
}

func blueprintEnumCapabilityUnsupported(registry *BlueprintCapabilityRegistry, pointer, encodedValue string) bool {
	if registry == nil {
		return false
	}
	capability, ok := registry.EnumValues[pointer][encodedValue]
	return ok && capability.State == BlueprintCapabilityUnsupported
}

func parseBlueprintSource(manifest string) (*BlueprintSource, []BlueprintSourceProblem) {
	// The byte cap must run BEFORE yaml.Decode: the walk budgets below bound
	// what the walk materializes, but the decoder has already built the full
	// node graph by then — compact flow YAML amplifies ~100× into yaml.Node
	// structs, so an uncapped 2 MiB body (BEX_MAX_BODY_BYTES) allocates
	// ~200 MB before the first budget check (codex r7 #9). 512 KiB is far
	// above any real Blueprint while keeping the pre-walk allocation bounded.
	if len(manifest) > blueprintMaxManifestBytes {
		return &BlueprintSource{Locations: map[string]BlueprintSourceLocation{}}, []BlueprintSourceProblem{{
			Code: "BLUEPRINT_YAML_TOO_LARGE", Path: "#",
			Message: ErrBlueprintTooLarge.Error(),
		}}
	}
	decoder := yaml.NewDecoder(strings.NewReader(manifest))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if err == io.EOF {
			return &BlueprintSource{Locations: map[string]BlueprintSourceLocation{}}, []BlueprintSourceProblem{{
				Code: "BLUEPRINT_YAML_EMPTY", Path: "#", Message: "Blueprint must contain one YAML document",
			}}
		}
		line, column := yamlSyntaxLocation(err, manifest)
		return &BlueprintSource{Locations: map[string]BlueprintSourceLocation{}}, []BlueprintSourceProblem{{
			Code: "BLUEPRINT_YAML_SYNTAX", Path: "#", Message: "Blueprint is not valid YAML: " + yamlSyntaxReason(err), Line: line, Column: column,
		}}
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); err != io.EOF {
		return &BlueprintSource{Locations: map[string]BlueprintSourceLocation{}}, []BlueprintSourceProblem{{
			Code: "BLUEPRINT_YAML_MULTIDOC", Path: "#", Message: "Blueprint must contain exactly one YAML document", Line: extra.Line, Column: extra.Column,
		}}
	}

	source := &BlueprintSource{Locations: map[string]BlueprintSourceLocation{}}
	if len(document.Content) != 1 {
		return source, []BlueprintSourceProblem{{Code: "BLUEPRINT_YAML_EMPTY", Path: "#", Message: "Blueprint must contain one YAML document"}}
	}
	budget := &blueprintWalkBudget{keys: map[string]BlueprintSourceLocation{}, plainText: map[string]string{}, unreadNumbers: map[string]BlueprintSourceProblem{}, ignoredKeys: map[string][]string{}}
	value, problems := yamlNodeToBlueprintValue(document.Content[0], "#", "", source.Locations, 0, budget)
	source.Value, source.keyLocations, source.plainText = value, budget.keys, budget.plainText
	source.unreadNumbers, source.ignoredKeys = budget.unreadNumbers, budget.ignoredKeys
	return source, problems
}

// Structural budgets for Blueprint YAML materialization. The manifest byte
// cap (blueprintMaxManifestBytes, checked before yaml.Decode) bounds input
// bytes, but bytes do not bound the amplified in-memory shape: aliases are
// walked once per use, so a small document can spread into millions of
// tiny nodes — each materializing a Go value plus one locations-map entry —
// or nest pathologically deep. Every budget is checked during the walk,
// before the allocation it guards, and the first breach refuses the whole
// document. The limits are far above any real Blueprint (hundreds of nodes)
// and far below yaml.v3's own 10k nesting ceiling.
const (
	// blueprintMaxManifestBytes is the pre-decode byte cap (see
	// parseBlueprintSource); the budgets below govern the post-decode walk.
	blueprintMaxManifestBytes = 512 << 10 // 512 KiB

	blueprintMaxDepth             = 100
	blueprintMaxNodes             = 100_000
	blueprintMaxCollectionEntries = 10_000
	// blueprintMaxResources bounds the aggregate declarations that the
	// Blueprint compiler can normalize and plan. It is deliberately above the
	// paid plan's normal resource quotas, but prevents a byte-small manifest
	// from fanning out thousands of downstream actions.
	blueprintMaxResources = 500
	// Kept below the manifest byte cap so a single oversized scalar is
	// still reported as a scalar breach, not a document-size one.
	blueprintMaxScalarBytes = 256 << 10 // 256 KiB
	// The locations map holds one pointer-string entry per value node — the
	// most expensive per-node allocation — so it is capped tighter than raw
	// nodes (whose count also includes mapping keys): a keyless document
	// trips this budget first, a key-heavy one trips blueprintMaxNodes first.
	blueprintMaxLocations = 75_000
	// blueprintMaxTextBytes bounds the text the document spells out: every
	// value's pointer, and every scalar once per use. A file without aliases
	// stays under half of it: 75,000 pointers as long as the schema's longest
	// are 6.4 MiB, and its scalars are part of the 512 KiB.
	blueprintMaxTextBytes = 16 << 20 // 16 MiB
)

// ErrBlueprintTooLarge keeps transport refusals and compiler diagnostics on
// the same manifest byte limit, including bodies refused before YAML decoding.
var ErrBlueprintTooLarge = fmt.Errorf("Blueprint manifests are limited to %d KiB", blueprintMaxManifestBytes>>10)

// blueprintWalkBudget enforces the structural budgets above while a Blueprint
// YAML document is materialized: it counts nodes as the walk visits them and,
// on the first breach, bails the whole walk out fail-fast so an over-budget
// document stops allocating immediately instead of after full amplification.
type blueprintWalkBudget struct {
	nodes     int
	text      int
	resources int
	bailed    bool
	// keys records each mapping key's position under its entry's pointer; the
	// others are the BlueprintSource fields of the same names. All of it is
	// already charged as nodes, so the node budget bounds it.
	keys          map[string]BlueprintSourceLocation
	plainText     map[string]string
	unreadNumbers map[string]BlueprintSourceProblem
	ignoredKeys   map[string][]string
}

// fail marks the walk bailed — every later yamlNodeToBlueprintValue call
// returns at once without allocating — and returns the breach diagnostic.
func (b *blueprintWalkBudget) fail(code, pointer, message string, node *yaml.Node) []BlueprintSourceProblem {
	b.bailed = true
	return []BlueprintSourceProblem{{Code: code, Path: pointer, Message: message, Line: node.Line, Column: node.Column}}
}

// countNode charges one node against the walk budget, returning nil while the
// document stays inside it and the breach diagnostic once it does not. Both the
// value walk and the mapping-key loop charge through here so the two cannot
// drift on the limit or its message.
func (b *blueprintWalkBudget) countNode(pointer string, node *yaml.Node) []BlueprintSourceProblem {
	b.nodes++
	if b.nodes <= blueprintMaxNodes {
		return nil
	}
	return b.fail("BLUEPRINT_YAML_NODES", pointer, fmt.Sprintf("Blueprint contains more than %d YAML nodes", blueprintMaxNodes), node)
}

// countText charges size bytes of pointer or scalar text.
func (b *blueprintWalkBudget) countText(size int, pointer string, node *yaml.Node) []BlueprintSourceProblem {
	b.text += size
	if b.text <= blueprintMaxTextBytes {
		return nil
	}
	return b.fail("BLUEPRINT_YAML_TEXT", pointer, fmt.Sprintf("Blueprint spells out more than %d MiB of field paths and values, counting an aliased value once per use", blueprintMaxTextBytes>>20), node)
}

// child is the pointer to field of the value at pointer, charged before it is
// built.
func (b *blueprintWalkBudget) child(pointer, field string, node *yaml.Node) (string, []BlueprintSourceProblem) {
	field = blueprintPointerEscaper.Replace(field)
	if breach := b.countText(len(pointer)+1+len(field), pointer, node); breach != nil {
		return "", breach
	}
	return pointer + "/" + field, nil
}

// countCollection checks one sequence's or mapping's entry count against the
// per-collection budget.
func (b *blueprintWalkBudget) countCollection(pointer string, node *yaml.Node, entries int) []BlueprintSourceProblem {
	if entries <= blueprintMaxCollectionEntries {
		return nil
	}
	return b.fail("BLUEPRINT_YAML_COLLECTION", pointer, fmt.Sprintf("Blueprint collections are limited to %d entries", blueprintMaxCollectionEntries), node)
}

// countResources checks the aggregate declaration count before the sequence is
// materialized into []any. Resource collections are identified by their schema
// field name; all valid root, ungrouped, and project-environment placements use
// one of these three names.
func (b *blueprintWalkBudget) countResources(field, pointer string, node *yaml.Node, entries int) []BlueprintSourceProblem {
	switch field {
	case "services", "databases", "envVarGroups":
		b.resources += entries
		if b.resources > blueprintMaxResources {
			return b.fail("BLUEPRINT_RESOURCE_COUNT", pointer, fmt.Sprintf("Blueprints are limited to %d resource declarations", blueprintMaxResources), node)
		}
	}
	return nil
}

// yamlSyntaxReason renders the YAML parser's own reason without its
// "yaml: line N:" prefix — the position already travels as Line/Column, and
// the reason is what tells the author what to fix (w4/397). yaml.v3 reasons
// name grammar, never manifest content; cap the length regardless so a
// parser pathology cannot smuggle a document fragment into the error.
func yamlSyntaxReason(err error) string {
	reason := err.Error()
	if i := strings.Index(reason, ": "); strings.HasPrefix(reason, "yaml") && i >= 0 {
		reason = reason[i+2:]
	}
	if idx := yamlSyntaxLine.FindStringIndex(reason); idx != nil && idx[0] < 10 {
		// A retained "line N: " lead after the yaml: prefix came off.
		if rest := strings.TrimPrefix(reason[idx[1]:], ": "); rest != "" {
			reason = rest
		}
	}
	return core.BoundText(reason, 200)
}

var yamlSyntaxLine = regexp.MustCompile(`(?i)line\s+(\d+)`)

// yamlNodeToBlueprintValue materializes node, the value at pointer and of the
// mapping key field ("" for the root and for a list's entry).
func yamlNodeToBlueprintValue(node *yaml.Node, pointer, field string, locations map[string]BlueprintSourceLocation, depth int, budget *blueprintWalkBudget) (any, []BlueprintSourceProblem) {
	if budget.bailed {
		return nil, nil
	}
	if depth > blueprintMaxDepth {
		return nil, budget.fail("BLUEPRINT_YAML_DEPTH", pointer, fmt.Sprintf("Blueprint nests deeper than the supported %d levels", blueprintMaxDepth), node)
	}
	if breach := budget.countNode(pointer, node); breach != nil {
		return nil, breach
	}
	if len(locations) >= blueprintMaxLocations {
		return nil, budget.fail("BLUEPRINT_YAML_LOCATIONS", pointer, fmt.Sprintf("Blueprint maps more than %d source locations", blueprintMaxLocations), node)
	}
	locations[pointer] = BlueprintSourceLocation{Line: node.Line, Column: node.Column}
	switch node.Kind {
	case yaml.DocumentNode:
		if len(node.Content) != 1 {
			return nil, []BlueprintSourceProblem{{Code: "BLUEPRINT_YAML_EMPTY", Path: pointer, Message: "Blueprint must contain one YAML document", Line: node.Line, Column: node.Column}}
		}
		return yamlNodeToBlueprintValue(node.Content[0], pointer, field, locations, depth, budget)
	case yaml.AliasNode:
		// An alias is its anchored node, walked in place under the same budgets,
		// so an alias bomb fails on the node budget; locations come from the anchor.
		return yamlNodeToBlueprintValue(node.Alias, pointer, field, locations, depth+1, budget)
	case yaml.SequenceNode:
		if breach := budget.countCollection(pointer, node, len(node.Content)); breach != nil {
			return nil, breach
		}
		if breach := budget.countResources(field, pointer, node, len(node.Content)); breach != nil {
			return nil, breach
		}
		values := make([]any, len(node.Content))
		var problems []BlueprintSourceProblem
		for i, child := range node.Content {
			if budget.bailed {
				break
			}
			childPointer, breach := budget.child(pointer, strconv.Itoa(i), child)
			if breach != nil {
				problems = append(problems, breach...)
				break
			}
			value, childProblems := yamlNodeToBlueprintValue(child, childPointer, "", locations, depth+1, budget)
			values[i] = value
			problems = append(problems, childProblems...)
		}
		return values, problems
	case yaml.MappingNode:
		entries := len(node.Content) / 2
		if breach := budget.countCollection(pointer, node, entries); breach != nil {
			return nil, breach
		}
		values := make(map[string]any, entries)
		seen := make(map[string]BlueprintSourceLocation, entries)
		known := blueprintEnvKeysAt(pointer)
		var problems []BlueprintSourceProblem
		for i := 0; i < len(node.Content); i += 2 {
			if budget.bailed {
				break
			}
			key, value := node.Content[i], node.Content[i+1]
			if breach := budget.countNode(pointer, key); breach != nil {
				problems = append(problems, breach...)
				break
			}
			if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
				problems = append(problems, BlueprintSourceProblem{Code: "BLUEPRINT_YAML_MAPPING_KEY", Path: pointer, Message: "Blueprint mapping keys must be strings", Line: key.Line, Column: key.Column})
				continue
			}
			if len(key.Value) > blueprintMaxScalarBytes {
				problems = append(problems, budget.fail("BLUEPRINT_YAML_SCALAR_SIZE", pointer, fmt.Sprintf("Blueprint mapping keys are limited to %d bytes", blueprintMaxScalarBytes), key)...)
				break
			}
			if !core.ValidText(key.Value) {
				problems = append(problems, blueprintInvalidTextProblem("mapping key in", pointer, key))
				continue
			}
			// Render's Deploy-to-Render templates annotate an env var with
			// prompt metadata its published schema does not list; Render
			// accepts and ignores them, so bex does too (w5/m143). They say
			// nothing about the value, so no warning names them.
			if known["key"] && blueprintEnvVarTemplateMetadata[key.Value] {
				continue
			}
			childPointer, breach := budget.child(pointer, key.Value, key)
			if breach != nil {
				problems = append(problems, breach...)
				break
			}
			if first, duplicate := seen[key.Value]; duplicate {
				problems = append(problems, BlueprintSourceProblem{
					Code: "BLUEPRINT_DUPLICATE_KEY", Path: childPointer,
					Message: fmt.Sprintf("duplicate key %q (first declared at line %d, column %d)", key.Value, first.Line, first.Column),
					Line:    key.Line, Column: key.Column,
				})
				continue
			}
			seen[key.Value] = BlueprintSourceLocation{Line: key.Line, Column: key.Column}
			if budget.keys != nil {
				budget.keys[childPointer] = seen[key.Value]
			}
			// Render ignores a key it does not know here, whatever its value.
			if known != nil && !known[key.Value] {
				budget.ignoredKeys[pointer] = append(budget.ignoredKeys[pointer], key.Value)
				locations[childPointer] = seen[key.Value]
				continue
			}
			child, childProblems := yamlNodeToBlueprintValue(value, childPointer, key.Value, locations, depth+1, budget)
			values[key.Value] = child
			problems = append(problems, childProblems...)
		}
		return values, problems
	case yaml.ScalarNode:
		if len(node.Value) > blueprintMaxScalarBytes {
			return nil, budget.fail("BLUEPRINT_YAML_SCALAR_SIZE", pointer, fmt.Sprintf("Blueprint scalar values are limited to %d bytes", blueprintMaxScalarBytes), node)
		}
		if breach := budget.countText(len(node.Value), pointer, node); breach != nil {
			return nil, breach
		}
		// An environment value keeps its own refusal, which names the variable
		// (core.EnvValueSentence).
		if !core.ValidText(node.Value) && !blueprintEnvValuePath.MatchString(pointer) {
			return nil, []BlueprintSourceProblem{blueprintInvalidTextProblem("value of", pointer, node)}
		}
		value, problems := blueprintJSONScalar(node, pointer)
		switch node.Tag {
		case "!!int", "!!float":
			if len(problems) > 0 && !blueprintEnvValuePath.MatchString(pointer) {
				budget.unreadNumbers[pointer] = problems[0]
				return node.Value, nil
			}
			budget.plainText[pointer] = node.Value
		case "!!bool":
			budget.plainText[pointer] = node.Value
		}
		return value, problems
	default:
		return nil, []BlueprintSourceProblem{{Code: "BLUEPRINT_YAML_NODE", Path: pointer, Message: "Blueprint contains an unsupported YAML node", Line: node.Line, Column: node.Column}}
	}
}

// blueprintInvalidTextProblem refuses text no store can hold. The API boundary
// refuses the same text in a request (core.NewInvalidTextError), but it sees
// only the Blueprint's source, where "\0" is still a backslash and a zero. The
// message says the field and the line itself, because a deploy and a sync
// answer with the message alone, and never quotes the text.
func blueprintInvalidTextProblem(what, pointer string, node *yaml.Node) BlueprintSourceProblem {
	where := cmp.Or(blueprintDisplayPath(pointer), "the Blueprint")
	return BlueprintSourceProblem{
		Code: "BLUEPRINT_INVALID_TEXT", Path: pointer,
		Message: core.NewInvalidTextError(fmt.Sprintf("%s %s on line %d", what, where, node.Line)).Error(),
		Line:    node.Line, Column: node.Column,
	}
}

// blueprintEnvValuePath matches an envVars[].value under a service or env
// group, at any nesting the Blueprint allows.
var blueprintEnvValuePath = regexp.MustCompile(`^#/((ungrouped|projects/[0-9]+/environments/[0-9]+)/)?(services|envVarGroups)/[0-9]+/envVars/[0-9]+/value$`)

// blueprintEnvVarsPath matches a service's or env group's envVars list, and
// blueprintPlanPath a service's or database's plan (w5/m143).
var (
	blueprintEnvVarsPath = regexp.MustCompile(`^#/((ungrouped|projects/[0-9]+/environments/[0-9]+)/)?(services|envVarGroups)/[0-9]+/envVars$`)
	blueprintPlanPath    = regexp.MustCompile(`^#/((ungrouped|projects/[0-9]+/environments/[0-9]+)/)?(services|databases)/[0-9]+/plan$`)
)

// blueprintEnvVarTemplateMetadata are the env-var keys Render's templates use
// to prompt for a value at deploy time; they configure nothing.
var blueprintEnvVarTemplateMetadata = map[string]bool{
	"displayName": true, "description": true, "sensitive": true, "required": true,
}

func blueprintJSONScalar(node *yaml.Node, pointer string) (any, []BlueprintSourceProblem) {
	problem := func(code, message string) (any, []BlueprintSourceProblem) {
		return nil, []BlueprintSourceProblem{{Code: code, Path: pointer, Message: message, Line: node.Line, Column: node.Column}}
	}
	// Render's own Deploy-to-Render templates write `value: true`, `plan:
	// Starter` and a bare `envVars:`, which its published schema forbids but
	// Render accepts (w5/m143): an env value is the string the service
	// receives, a plan name is case-insensitive, and an empty list is a list.
	switch node.Tag {
	case "!!str":
		if blueprintPlanPath.MatchString(pointer) {
			return strings.ToLower(node.Value), nil
		}
		return node.Value, nil
	case "!!null":
		if blueprintEnvVarsPath.MatchString(pointer) {
			return []any{}, nil
		}
		return nil, nil
	case "!!bool":
		value, err := strconv.ParseBool(node.Value)
		if err != nil {
			return problem("BLUEPRINT_YAML_SCALAR", "Blueprint contains an invalid boolean")
		}
		if blueprintEnvValuePath.MatchString(pointer) {
			return strconv.FormatBool(value), nil
		}
		return value, nil
	case "!!int":
		value := strings.ReplaceAll(node.Value, "_", "")
		if strings.HasPrefix(value, "0x") || strings.HasPrefix(value, "0X") || strings.HasPrefix(value, "0o") || strings.HasPrefix(value, "0O") || strings.HasPrefix(value, "0b") || strings.HasPrefix(value, "0B") {
			return problem("BLUEPRINT_YAML_SCALAR", "Blueprint numbers must use JSON decimal syntax")
		}
		integer, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			// An env value is passed on as its decimal text, so one past int64
			// but within uint64 keeps every digit (w8/104). Bounded numeric
			// settings keep the int64 refusal at their own field.
			if unsigned, uerr := strconv.ParseUint(value, 10, 64); uerr == nil && blueprintEnvValuePath.MatchString(pointer) {
				return json.Number(strconv.FormatUint(unsigned, 10)), nil
			}
			return problem("BLUEPRINT_YAML_SCALAR", "Blueprint contains an invalid integer")
		}
		return integer, nil
	case "!!float":
		value := strings.ReplaceAll(node.Value, "_", "")
		// A whole number too wide for 64 bits resolves as a YAML float, which
		// an integer schema would then accept because it is integral (w6/092).
		// It is an invalid integer, except that an env value keeps its digits.
		if whole, ok := new(big.Int).SetString(value, 10); ok {
			if blueprintEnvValuePath.MatchString(pointer) {
				return json.Number(whole.String()), nil
			}
			return problem("BLUEPRINT_YAML_SCALAR", "Blueprint contains an invalid integer")
		}
		if strings.EqualFold(value, ".nan") || strings.Contains(strings.ToLower(value), "inf") {
			return problem("BLUEPRINT_YAML_SCALAR", "Blueprint numbers must be finite JSON numbers")
		}
		floating, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return problem("BLUEPRINT_YAML_SCALAR", "Blueprint contains an invalid number")
		}
		return floating, nil
	case "!!timestamp":
		return problem("BLUEPRINT_YAML_SCALAR", "quote timestamp-looking values so their string type is explicit")
	default:
		return problem("BLUEPRINT_YAML_SCALAR", "Blueprint contains an unsupported YAML scalar type")
	}
}

func compileRenderBlueprintSchema() (*jsonschema.Schema, error) {
	data, err := renderBlueprintValidationSchema()
	if err != nil {
		return nil, err
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode Render Blueprint validation schema: %w", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("https://render.com/schema/render.yaml.json", document); err != nil {
		return nil, fmt.Errorf("register Render Blueprint validation schema: %w", err)
	}
	schema, err := compiler.Compile("https://render.com/schema/render.yaml.json")
	if err != nil {
		return nil, fmt.Errorf("compile Render Blueprint validation schema: %w", err)
	}
	return schema, nil
}

func renderBlueprintValidationSchema() ([]byte, error) {
	var document map[string]any
	if err := json.Unmarshal(renderBlueprintSchemaSource, &document); err != nil {
		return nil, fmt.Errorf("decode embedded Render Blueprint schema: %w", err)
	}
	var extension map[string]any
	if err := json.Unmarshal(bexBlueprintExtensionSchemaSource, &extension); err != nil {
		return nil, fmt.Errorf("decode x-bex extension schema: %w", err)
	}
	delete(extension, "$id")
	if err := normalizeRenderResourceContainers(document); err != nil {
		return nil, err
	}
	if err := allowEnvGroupWithoutEnvVars(document); err != nil {
		return nil, err
	}
	if err := addBlueprintExtension(document, extension); err != nil {
		return nil, err
	}
	closeBlueprintSchemaObjects(document)
	return json.Marshal(document)
}

// normalizeRenderResourceContainers expands the Render schema's three
// resource containers before compiling it. The reviewed schema expresses them
// with $ref + allOf + unevaluatedProperties. jsonschema/v6 validates the
// subschemas correctly but does not carry evaluated-property annotations
// through that combination, causing valid services/databases to be reported
// as a "false schema". Expanding the equivalent closed objects keeps the
// upstream vocabulary and closed-world behavior intact without accepting a
// second dialect.
func normalizeRenderResourceContainers(document map[string]any) error {
	definitions, ok := document["definitions"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no definitions")
	}
	resources, ok := definitions["resources"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no resources definition")
	}
	resourceProperties, ok := resources["properties"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no resource properties")
	}

	rootAllOf, ok := document["allOf"].([]any)
	if !ok || len(rootAllOf) < 2 {
		return fmt.Errorf("embedded Render Blueprint schema has no root resource container")
	}
	rootTail, ok := rootAllOf[1].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has invalid root resource container")
	}
	rootProperties, ok := rootTail["properties"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no root properties")
	}
	document["properties"] = mergedBlueprintMaps(resourceProperties, rootProperties)
	document["additionalProperties"] = false
	delete(document, "allOf")
	delete(document, "unevaluatedProperties")

	environment, ok := definitions["environment"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no environment definition")
	}
	environmentAllOf, ok := environment["allOf"].([]any)
	if !ok || len(environmentAllOf) < 2 {
		return fmt.Errorf("embedded Render Blueprint schema has invalid environment resource container")
	}
	environmentTail, ok := environmentAllOf[1].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has invalid environment properties")
	}
	environmentProperties, ok := environmentTail["properties"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no environment properties")
	}
	environment["properties"] = mergedBlueprintMaps(resourceProperties, environmentProperties)
	environment["additionalProperties"] = false
	delete(environment, "allOf")
	delete(environment, "unevaluatedProperties")

	rootProperties, _ = document["properties"].(map[string]any)
	ungrouped, ok := rootProperties["ungrouped"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no ungrouped definition")
	}
	ungroupedProperties, _ := ungrouped["properties"].(map[string]any)
	ungrouped["properties"] = mergedBlueprintMaps(resourceProperties, ungroupedProperties)
	ungrouped["additionalProperties"] = false
	delete(ungrouped, "allOf")
	delete(ungrouped, "unevaluatedProperties")
	return nil
}

func mergedBlueprintMaps[V any](groups ...map[string]V) map[string]V {
	merged := map[string]V{}
	for _, group := range groups {
		for key, value := range group {
			merged[key] = value
		}
	}
	return merged
}

// Render's published schema leaves a few nested object definitions open (for
// example scaling). Blueprint parity is intentionally closed-world: a typo is
// never allowed to disappear before an adapter sees it. The exceptions are an
// envVars entry and its fromService, whose unknown keys the walk has taken out
// and the plan warns about (blueprintEnvKeysAt). Closing only schema
// nodes that already declare named properties preserves all documented fields
// while making the compiler's unknown-field contract uniform.
//
// Conditional subschemas (if/then/else) are left exactly as published: they
// constrain a few named fields of an object whose own definition is already
// closed, so closing them too would reject every OTHER field of that object
// whenever the condition held (serverService's buildSource branch lists only
// the fields it forbids).
func closeBlueprintSchemaObjects(value any) {
	object, ok := value.(map[string]any)
	if !ok {
		switch list := value.(type) {
		case []any:
			for _, item := range list {
				closeBlueprintSchemaObjects(item)
			}
		}
		return
	}
	if _, hasProperties := object["properties"].(map[string]any); hasProperties {
		if _, hasAdditionalProperties := object["additionalProperties"]; !hasAdditionalProperties {
			object["additionalProperties"] = false
		}
	}
	for key, child := range object {
		if key == "if" || key == "then" || key == "else" {
			continue
		}
		closeBlueprintSchemaObjects(child)
	}
}

// allowEnvGroupWithoutEnvVars drops envVars from what an env group requires.
// The published schema wants it, but Render syncs a group that is only a name
// (w8-routine/m998): an empty group, filled in the dashboard.
func allowEnvGroupWithoutEnvVars(document map[string]any) error {
	definitions, _ := document["definitions"].(map[string]any)
	group, _ := definitions["envVarGroup"].(map[string]any)
	required, ok := group["required"].([]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no required envVarGroup fields")
	}
	group["required"] = slices.DeleteFunc(required, func(field any) bool { return field == "envVars" })
	return nil
}

func addBlueprintExtension(document, extension map[string]any) error {
	rootProperties, ok := document["properties"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no root properties")
	}
	rootProperties["x-bex"] = extension

	definitions, ok := document["definitions"].(map[string]any)
	if !ok {
		return fmt.Errorf("embedded Render Blueprint schema has no definitions")
	}
	for _, name := range []string{"serverService", "staticService", "cronService", "redisServer"} {
		definition, ok := definitions[name].(map[string]any)
		if !ok {
			return fmt.Errorf("embedded Render Blueprint schema has no %s definition", name)
		}
		properties, ok := definition["properties"].(map[string]any)
		if !ok {
			return fmt.Errorf("embedded Render Blueprint schema has no %s properties", name)
		}
		properties["x-bex"] = extension
	}
	return nil
}

// visitBlueprintSchemaLeaves calls leaf on each leaf refusal under
// validation that the compiler reports.
func visitBlueprintSchemaLeaves(validation *jsonschema.ValidationError, instance any, leaf func(*jsonschema.ValidationError)) {
	if len(validation.Causes) == 0 {
		leaf(validation)
		return
	}
	// A failed anyOf reports every alternative. Report the branch the
	// instance actually declared (type/runtime const, or which env-var key is
	// present). Leaf count is last resort: it prefers the shallowest failure
	// and otherwise names an unrelated kind.
	if _, isAnyOf := validation.ErrorKind.(*kind.AnyOf); isAnyOf && len(validation.Causes) > 1 {
		branchInstance := blueprintInstanceAt(instance, validation.InstanceLocation)
		cause := selectBlueprintAnyOfCause(validation.Causes, branchInstance)
		// An unknown service type matches no branch, so the closest one is
		// arbitrary; its other leaves (redisServer's required ipAllowList)
		// would point at the wrong fix. Report only the type, as Render does
		// (w32/002).
		if typeLeaf := blueprintUnknownServiceTypeLeaf(cause, validation.InstanceLocation, branchInstance); typeLeaf != nil {
			cause = typeLeaf
		}
		visitBlueprintSchemaLeaves(cause, instance, leaf)
		return
	}
	for _, cause := range validation.Causes {
		visitBlueprintSchemaLeaves(cause, instance, leaf)
	}
}

func blueprintSchemaLeafProblems(validation *jsonschema.ValidationError, source *BlueprintSource) []BlueprintSourceProblem {
	// Each unknown property is its own problem at its key, not its value
	// (w4/632). The validator names a mapping's unknown keys in Go map order,
	// so one problem per key is also what keeps the output stable (w8/365).
	if additional, ok := validation.ErrorKind.(*kind.AdditionalProperties); ok {
		problems := make([]BlueprintSourceProblem, 0, len(additional.Properties))
		for _, key := range additional.Properties {
			leaf := *validation
			leaf.ErrorKind = &kind.AdditionalProperties{Properties: []string{key}}
			path := renderSchemaPointer(append(append([]string(nil), validation.InstanceLocation...), key))
			location, ok := source.keyLocations[path]
			if !ok {
				location = lookupBlueprintLocation(path, source.Locations)
			}
			problems = append(problems, BlueprintSourceProblem{Code: "BLUEPRINT_SCHEMA_INVALID", Path: path, Message: leaf.Error(), Line: location.Line, Column: location.Column})
		}
		return problems
	}
	path := renderSchemaPointer(validation.InstanceLocation)
	if _, mistyped := validation.ErrorKind.(*kind.Type); mistyped {
		if problem, ok := source.unreadNumbers[source.authoredPath(path)]; ok {
			return []BlueprintSourceProblem{problem}
		}
	}
	// Only cronPlan lacks free among the service plan enums. A free cron is
	// refused by the service stage beside a free worker or private service
	// instead, so a file with several of them reports each in one run
	// (w8/241); this stage would stop at the first.
	if got, ok := blueprintSchemaGotValue(validation.ErrorKind); ok && got == "free" && blueprintServicePlanLocation(validation.InstanceLocation) {
		return nil
	}
	location := lookupBlueprintLocation(path, source.Locations)
	message := "Blueprint does not satisfy the reviewed Render schema"
	if validation.ErrorKind != nil {
		message = blueprintSchemaLeafMessage(validation)
	}
	if _, missing := validation.ErrorKind.(*kind.Required); missing {
		message += source.ignoredKeysNote(path)
	}
	return []BlueprintSourceProblem{{Code: "BLUEPRINT_SCHEMA_INVALID", Path: path, Message: message, Line: location.Line, Column: location.Column}}
}

// blueprintServiceTypeValues is the union of services[] discriminators.
const blueprintServiceTypeValues = "'web', 'worker', 'pserv', 'cron', 'keyvalue', 'redis'"

// blueprintFreePlanMessage is freePlanForTypeMessage in Blueprint spelling,
// so following it validates (w6/093, w8/241): a cron lists the named rungs of
// the pinned schema's cronPlan enum, a worker or private service the
// selectable paid ladder written as serverPlan writes it ("pro plus", not the
// API's pro_plus).
func blueprintFreePlanMessage(svcType string) string {
	plans := blueprintCronPlanNames()
	if svcType != appv1alpha1.TypeCronJob {
		plans = paidRenderPlans()
		for i, plan := range plans {
			plans[i] = strings.ReplaceAll(plan, "_", " ")
		}
	}
	return fmt.Sprintf("a %s requires a paid plan; plan must be one of %s", svcType, strings.Join(plans, "|"))
}

// blueprintCronPlanNames is the cronPlan enum without its size ids.
var blueprintCronPlanNames = sync.OnceValue(func() []string {
	var document struct {
		Definitions map[string]struct {
			Enum []any `json:"enum"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(renderBlueprintSchemaSource, &document); err != nil {
		return nil
	}
	var names []string
	for _, value := range document.Definitions["cronPlan"].Enum {
		if plan, ok := value.(string); ok && !strings.ContainsAny(plan, "0123456789") {
			names = append(names, plan)
		}
	}
	return names
})

func blueprintSchemaLeafMessage(validation *jsonschema.ValidationError) string {
	message := validation.Error()
	if loc := validation.InstanceLocation; blueprintServiceTypeLocation(loc) {
		if got, ok := blueprintSchemaGotValue(validation.ErrorKind); ok && !blueprintKnownServiceType(got) {
			if i := strings.LastIndex(message, ": "); i >= 0 {
				return message[:i+2] + "value must be one of " + blueprintServiceTypeValues
			}
			return "value must be one of " + blueprintServiceTypeValues
		}
	}
	return message
}

func blueprintServiceTypeLocation(location []string) bool {
	return blueprintServiceFieldLocation(location, "type")
}

func blueprintServicePlanLocation(location []string) bool {
	return blueprintServiceFieldLocation(location, "plan")
}

// blueprintServiceFieldLocation reports whether location is a service's own
// field: it ends in services/<n>/field, at the root or under a project
// environment. A deeper field of the same name (a route's type, a
// fromService's type) is not the service's and keeps its own schema message
// (w8/252).
func blueprintServiceFieldLocation(location []string, field string) bool {
	n := len(location)
	if n < 3 || location[n-1] != field || location[n-3] != "services" {
		return false
	}
	_, err := strconv.Atoi(location[n-2])
	return err == nil
}

func blueprintSchemaGotValue(errorKind jsonschema.ErrorKind) (string, bool) {
	switch k := errorKind.(type) {
	case *kind.Enum:
		s, ok := k.Got.(string)
		return s, ok
	case *kind.Const:
		s, ok := k.Got.(string)
		return s, ok
	default:
		return "", false
	}
}

func blueprintKnownServiceType(value string) bool {
	switch value {
	case "web", "worker", "pserv", "cron", "keyvalue", "redis", "workflow":
		return true
	default:
		return false
	}
}

// blueprintUnknownServiceTypeLeaf returns the leaf of cause that rejects the
// object's own `type` when that type is a string no services[] branch knows;
// otherwise nil.
func blueprintUnknownServiceTypeLeaf(cause *jsonschema.ValidationError, objectLocation []string, instance any) *jsonschema.ValidationError {
	object, _ := instance.(map[string]any)
	declared, ok := object["type"].(string)
	if !ok || blueprintKnownServiceType(declared) {
		return nil
	}
	want := renderSchemaPointer(append(append([]string(nil), objectLocation...), "type"))
	var find func(*jsonschema.ValidationError) *jsonschema.ValidationError
	find = func(v *jsonschema.ValidationError) *jsonschema.ValidationError {
		if len(v.Causes) == 0 {
			if renderSchemaPointer(v.InstanceLocation) == want {
				return v
			}
			return nil
		}
		for _, c := range v.Causes {
			if leaf := find(c); leaf != nil {
				return leaf
			}
		}
		return nil
	}
	return find(cause)
}

func selectBlueprintAnyOfCause(causes []*jsonschema.ValidationError, instance any) *jsonschema.ValidationError {
	object, _ := instance.(map[string]any)
	bestScore := -1
	var matched []*jsonschema.ValidationError
	for _, cause := range causes {
		score := blueprintAnyOfDiscriminatorScore(cause, object)
		if score < 0 {
			continue
		}
		if score > bestScore {
			bestScore = score
			matched = []*jsonschema.ValidationError{cause}
			continue
		}
		if score == bestScore {
			matched = append(matched, cause)
		}
	}
	pool := causes
	if len(matched) > 0 {
		pool = matched
	}
	closest := pool[0]
	for _, cause := range pool[1:] {
		if blueprintSchemaLeafCount(cause) < blueprintSchemaLeafCount(closest) {
			closest = cause
		}
	}
	return closest
}

func blueprintAnyOfDiscriminatorScore(cause *jsonschema.ValidationError, object map[string]any) int {
	if object == nil {
		return 0
	}
	switch blueprintSchemaBranchName(cause) {
	case "redisServer":
		return blueprintEnumMatch(blueprintObjectString(object, "type"), "keyvalue", "redis")
	case "cronService":
		return blueprintConstMatch(blueprintObjectString(object, "type"), "cron")
	case "workflowService":
		return blueprintConstMatch(blueprintObjectString(object, "type"), "workflow")
	case "staticService":
		typeScore := blueprintConstMatch(blueprintObjectString(object, "type"), "web")
		runtimeScore := blueprintConstMatch(blueprintObjectString(object, "runtime"), "static")
		if typeScore < 0 || runtimeScore < 0 {
			return -1
		}
		return typeScore + runtimeScore
	case "serverService":
		if blueprintObjectString(object, "type") == "web" && blueprintObjectString(object, "runtime") == "static" {
			return -1
		}
		return blueprintEnumMatch(blueprintObjectString(object, "type"), "web", "worker", "pserv")
	case "envVarFromDatabase":
		return blueprintPresenceMatch(object, "fromDatabase")
	case "envVarFromService":
		return blueprintPresenceMatch(object, "fromService")
	case "envVarFromGroup":
		return blueprintPresenceMatch(object, "fromGroup")
	case "envVarFromKeyValue":
		if _, fromRef := object["fromDatabase"]; fromRef {
			return -1
		}
		if _, fromRef := object["fromService"]; fromRef {
			return -1
		}
		if _, fromRef := object["fromGroup"]; fromRef {
			return -1
		}
		if _, ok := object["value"]; ok {
			return 1
		}
		if _, ok := object["generateValue"]; ok {
			return 1
		}
		if _, ok := object["key"]; ok {
			return 0
		}
		return -1
	default:
		return 0
	}
}

func blueprintSchemaBranchName(cause *jsonschema.ValidationError) string {
	url := cause.SchemaURL
	if ref, ok := cause.ErrorKind.(*kind.Reference); ok && ref.URL != "" {
		url = ref.URL
	}
	const marker = "#/definitions/"
	if i := strings.Index(url, marker); i >= 0 {
		name := url[i+len(marker):]
		if j := strings.IndexAny(name, "/?#"); j >= 0 {
			name = name[:j]
		}
		return name
	}
	return ""
}

func blueprintObjectString(object map[string]any, key string) string {
	value, _ := object[key].(string)
	return value
}

func blueprintConstMatch(got, want string) int {
	if got == "" {
		return 0
	}
	if got == want {
		return 2
	}
	return -1
}

func blueprintEnumMatch(got string, want ...string) int {
	if got == "" {
		return 0
	}
	for _, allowed := range want {
		if got == allowed {
			return 1
		}
	}
	return -1
}

func blueprintPresenceMatch(object map[string]any, key string) int {
	if _, ok := object[key]; ok {
		return 2
	}
	return -1
}

func blueprintInstanceAt(root any, location []string) any {
	current := root
	for _, token := range location {
		switch node := current.(type) {
		case map[string]any:
			current = node[token]
		case []any:
			index, err := strconv.Atoi(token)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			current = node[index]
		default:
			return nil
		}
	}
	return current
}

func blueprintSchemaLeafCount(validation *jsonschema.ValidationError) int {
	if len(validation.Causes) == 0 {
		return 1
	}
	count := 0
	for _, cause := range validation.Causes {
		count += blueprintSchemaLeafCount(cause)
	}
	return count
}

func lookupBlueprintLocation(path string, locations map[string]BlueprintSourceLocation) BlueprintSourceLocation {
	for path != "" {
		if location, ok := locations[path]; ok {
			return location
		}
		if path == "#" {
			break
		}
		path = path[:strings.LastIndex(path, "/")]
	}
	return BlueprintSourceLocation{}
}

// blueprintMaxProblems is how many problems one answer lists.
const blueprintMaxProblems = 100

// listBlueprintSourceProblems is an answer's problems: the first
// blueprintMaxProblems in source-path order. A last one says when those, or
// the problems found (all is false), are not every one.
func listBlueprintSourceProblems(problems []BlueprintSourceProblem, all bool) []BlueprintSourceProblem {
	problems = sortBlueprintSourceProblems(problems)
	if len(problems) <= blueprintMaxProblems && all {
		return problems
	}
	listed := slices.Clone(problems[:min(len(problems), blueprintMaxProblems)])
	return append(listed, BlueprintSourceProblem{
		Code: "BLUEPRINT_MORE_PROBLEMS", Path: "#",
		Message: fmt.Sprintf("only the first %d problems are listed; fix them, then validate the Blueprint again", len(listed)),
	})
}

func sortBlueprintSourceProblems(problems []BlueprintSourceProblem) []BlueprintSourceProblem {
	if len(problems) < 2 {
		return problems
	}
	sort.SliceStable(problems, func(i, j int) bool {
		if problems[i].Path != problems[j].Path {
			return problems[i].Path < problems[j].Path
		}
		if problems[i].Line != problems[j].Line {
			return problems[i].Line < problems[j].Line
		}
		if problems[i].Column != problems[j].Column {
			return problems[i].Column < problems[j].Column
		}
		return problems[i].Code < problems[j].Code
	})
	return problems
}
