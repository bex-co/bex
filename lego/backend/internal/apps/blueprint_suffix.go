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

// Render's existingResources: create_new (w2/m261): "creates a separate set of
// resources, leaving existing resources unchanged … via a random suffix that is
// assigned to this Blueprint and appended to the name of all resources this
// Blueprint manages". The suffix is applied to the decoded source between
// schema validation and normalization, so every later step — references,
// adoption by name, the plan, requiredManualEnvVars — sees the suffixed names,
// and source locations (keyed by JSON pointer) still point at the customer's
// YAML. Projects and environments group resources rather than being managed
// copies of them, so they keep their names.

// compileBlueprintIRFor compiles manifest as the Blueprint with suffix manages
// it. Callers go through compileBlueprint, which bounds how many run at once.
func compileBlueprintIRFor(manifest, suffix string) (*BlueprintSource, BlueprintIR, []BlueprintSourceProblem) {
	source, problems := CompileBlueprintSource(manifest)
	if len(problems) > 0 {
		return source, BlueprintIR{}, problems
	}
	source.declaredServiceNames = suffixBlueprintResources(source.Value, suffix)
	ir, problems := NormalizeBlueprintIR(source)
	if len(problems) > 0 {
		return source, BlueprintIR{}, problems
	}
	return source, ir, nil
}

// suffixBlueprintResources appends "-<suffix>" to every resource the document
// declares and to every reference to one, in place. References keep their
// original name when the file declares no target of that kind. The returned
// map keeps each service's name as the file spells it, by its copy's name, for
// secret prompts.
func suffixBlueprintResources(root any, suffix string) map[string]string {
	doc, ok := root.(map[string]any)
	if suffix == "" || !ok {
		return nil
	}
	serviceNames := make(map[string]string)
	declared := make(map[suffixTarget]bool)
	suffixList := func(container map[string]any, field string, kind BlueprintResourceKind) {
		entries, _ := container[field].([]any)
		for _, raw := range entries {
			entry, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			if name, ok := entry["name"].(string); ok && name != "" {
				target := suffixTarget{blueprintEntryKind(kind, entry), name}
				declared[target] = true
				copyName := name + "-" + suffix
				entry["name"] = copyName
				if target.kind == BlueprintResourceService {
					serviceNames[copyName] = name
				}
			}
		}
	}
	forEachBlueprintContainer(doc, func(c blueprintContainer) {
		if c.environment == "" {
			suffixList(c.value, "buildSources", BlueprintResourceBuildSource)
		}
		for _, declaration := range blueprintResourceDeclarations {
			suffixList(c.value, declaration.Field, declaration.Kind)
		}
	})
	projects, _ := doc["projects"].([]any)
	for _, rawProject := range projects {
		if project, ok := rawProject.(map[string]any); ok {
			suffixList(project, "buildSources", BlueprintResourceBuildSource)
		}
	}
	suffixReferences(doc, suffix, declared)
	return serviceNames
}

type suffixTarget struct {
	kind BlueprintResourceKind
	name string
}

var referenceTargets = map[string]BlueprintResourceKind{
	"fromService":  BlueprintResourceService,
	"fromDatabase": BlueprintResourcePostgres,
	"fromGroup":    BlueprintResourceEnvVarGroup,
	"buildSource":  BlueprintResourceBuildSource,
}

// suffixReferences renames every fromService/fromDatabase target and fromGroup
// link that names a declared resource, anywhere in the document.
func suffixReferences(node any, suffix string, declared map[suffixTarget]bool) {
	switch v := node.(type) {
	case map[string]any:
		for key, child := range v {
			kind, isReference := referenceTargets[key]
			if !isReference {
				suffixReferences(child, suffix, declared)
				continue
			}
			switch ref := child.(type) {
			case map[string]any: // fromService / fromDatabase: {name, …}
				name, _ := ref["name"].(string)
				if declared[suffixTarget{blueprintEntryKind(kind, ref), name}] {
					ref["name"] = name + "-" + suffix
				}
			case string: // fromGroup: <name>
				if declared[suffixTarget{kind, ref}] {
					v[key] = ref + "-" + suffix
				}
			}
		}
	case []any:
		for _, child := range v {
			suffixReferences(child, suffix, declared)
		}
	}
}
