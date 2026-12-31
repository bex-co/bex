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
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// Render ignores a key it does not know on an envVars entry or in its
// fromService, though its published schema closes the entry
// (w8-routine/m998). The compiler takes such keys out of the document and
// records them (BlueprintSource.ignoredKeys); a plan warns about each, and a
// refusal one may have caused names it.

// blueprintEnvVarEntryPath matches one envVars[] entry of a service or env
// group, at any nesting the Blueprint allows, or that entry's fromService.
var blueprintEnvVarEntryPath = regexp.MustCompile(`^#/((ungrouped|projects/[0-9]+/environments/[0-9]+)/)?(services|envVarGroups)/[0-9]+/envVars/[0-9]+(/fromService)?$`)

// blueprintEnvKeys are the keys the pinned schema names on an envVars entry,
// of any form, and in its fromService.
var blueprintEnvKeys = sync.OnceValue(func() (keys struct{ entry, fromService map[string]bool }) {
	keys.entry, keys.fromService = map[string]bool{}, map[string]bool{}
	var document struct {
		Definitions map[string]struct {
			Properties map[string]struct {
				Properties map[string]any `json:"properties"`
			} `json:"properties"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(renderBlueprintSchemaSource, &document); err != nil {
		return keys
	}
	for _, form := range []blueprintCapabilityKind{blueprintCapabilityEnvKeyValue, blueprintCapabilityEnvDatabase, blueprintCapabilityEnvService, blueprintCapabilityEnvGroupReference} {
		for key := range document.Definitions[string(form)].Properties {
			keys.entry[key] = true
		}
	}
	for key := range document.Definitions[string(blueprintCapabilityEnvService)].Properties["fromService"].Properties {
		keys.fromService[key] = true
	}
	return keys
})

// blueprintEnvKeysAt is the keys read from the mapping at pointer when it
// ignores every other one, else nil: there an unknown key is a schema refusal.
func blueprintEnvKeysAt(pointer string) map[string]bool {
	switch {
	case !blueprintEnvVarEntryPath.MatchString(pointer):
		return nil
	case strings.HasSuffix(pointer, "/fromService"):
		return blueprintEnvKeys().fromService
	default:
		return blueprintEnvKeys().entry
	}
}

// blueprintIgnoredKeyWarnings locates each ignored key, up to
// blueprintMaxProblems of them, in source order. Who writes `prefix:
// "https://"` expects a URL, so it says what the variable gets instead.
func blueprintIgnoredKeyWarnings(source *BlueprintSource) []BlueprintValidationError {
	if source == nil {
		return nil
	}
	messages := map[string]string{}
	for at, keys := range source.ignoredKeys {
		location := strings.Split(strings.TrimSuffix(strings.TrimPrefix(at, "#/"), "/fromService"), "/")
		entry, _ := blueprintInstanceAt(source.Value, location).(map[string]any)
		for _, key := range keys {
			messages[at+"/"+blueprintPointerEscaper.Replace(key)] = quotedBlueprintKey(key) + " does nothing here; " + blueprintEnvEntryGets(entry)
		}
	}
	paths := source.inSourceOrder(messages)
	warnings := make([]BlueprintValidationError, 0, min(len(paths), blueprintMaxProblems+1))
	for _, path := range paths[:min(len(paths), blueprintMaxProblems)] {
		warnings = append(warnings, blueprintLocatedError(source, messages[path], path))
	}
	if len(paths) > len(warnings) {
		warnings = append(warnings, BlueprintValidationError{Error: fmt.Sprintf("only the first %d of %d keys that do nothing are listed", len(warnings), len(paths))})
	}
	return warnings
}

// blueprintEnvEntryGets says what an envVars entry does, in the order the
// parse reads it. It never quotes a value.
func blueprintEnvEntryGets(entry map[string]any) string {
	reference := func(field, noun string) string {
		ref, _ := entry[field].(map[string]any)
		if copied := blueprintObjectString(ref, "envVarKey"); copied != "" {
			return "the variable gets the " + noun + "'s " + quotedBlueprintKey(copied)
		}
		return "the variable gets the " + noun + "'s " + blueprintObjectString(ref, "property")
	}
	service, _ := entry["fromService"].(map[string]any)
	switch {
	case entry["fromGroup"] != nil:
		return "the entry links the environment group"
	case entry["fromDatabase"] != nil:
		return reference("fromDatabase", "database")
	case isKeyValueType(blueprintObjectString(service, "type")):
		return reference("fromService", "Key Value instance")
	case service != nil:
		return reference("fromService", "service")
	case entry["generateValue"] == true:
		return "the variable gets a generated value"
	case entry["sync"] == false:
		return "the entry is read without it"
	case entry["value"] != nil:
		return "the variable gets its declared value"
	default:
		return "the variable is set to an empty value"
	}
}

// ignoredKeysNote names, for a refusal, keys ignored in the mapping at pointer.
func (source *BlueprintSource) ignoredKeysNote(pointer string) string {
	keys := source.ignoredKeys[pointer]
	if len(keys) == 0 {
		return ""
	}
	var names []string
	for _, key := range keys[:min(len(keys), 5)] {
		names = append(names, quotedBlueprintKey(key))
	}
	noun := "key"
	if len(keys) > 1 {
		noun = "keys"
	}
	return "; unknown " + noun + " " + strings.Join(names, ", ")
}

// namingIgnoredKeys adds to err, the refusal of a service's envVars entry, the
// keys ignored there: a misspelled property is why a reference has none.
func (source *BlueprintSource) namingIgnoredKeys(ir BlueprintIR, service string, err error) error {
	var entry *envEntryError
	resource, ok := blueprintIRResource(ir, BlueprintResourceService, service)
	if !ok || !errors.As(err, &entry) {
		return err
	}
	path := fmt.Sprintf("%s/envVars/%d", resource.SourcePath, entry.index)
	if note := source.ignoredKeysNote(path) + source.ignoredKeysNote(path+"/fromService"); note != "" {
		return fmt.Errorf("%w%s", err, note)
	}
	return err
}

// quotedBlueprintKey is a key as a message names it: the file chose it.
func quotedBlueprintKey(key string) string {
	return fmt.Sprintf("%q", core.BoundText(key, 100))
}
