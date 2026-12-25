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

package core

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// EnvVarPatch and SecretFilePatch are the neutral sparse configuration
// vocabulary shared by service-local environments and Environment Groups.
// Omitted entries are preserved, and a rename carries the existing opaque
// value without returning it to the caller.
type EnvVarPatch struct {
	Key     string `json:"key" jsonschema:"the variable to set or delete, or the new name in a rename: at most 253 letters, digits, hyphens, underscores or periods, not starting with \"..\". Each entry sends exactly one of value, generateValue, fromKey or delete; a variable no entry names is kept"`
	FromKey string `json:"fromKey,omitempty" jsonschema:"renames this stored variable to key and keeps its value; refused when key is already stored, unless an earlier entry deletes it"`
	Value   string `json:"value,omitempty" jsonschema:"the new value; an empty string is a value. KEY=value at most 131071 bytes, with no NUL byte"`
	// ValueSet distinguishes an explicit empty literal from an omitted value.
	// It is populated by JSON adapters and explicit internal constructors.
	ValueSet      bool `json:"-"`
	GenerateValue bool `json:"generateValue,omitempty" jsonschema:"true to store a random value, 256 bits in base64"`
	Delete        bool `json:"delete,omitempty" jsonschema:"true to remove the variable"`
}

func (p *EnvVarPatch) UnmarshalJSON(data []byte) error {
	type wire EnvVarPatch
	var decoded wire
	set, err := UnmarshalPresence(data, &decoded, "value")
	if err != nil {
		return err
	}
	*p = EnvVarPatch(decoded)
	p.ValueSet = set
	return nil
}

// UnmarshalPresence decodes data into v, which must not be a type whose own
// UnmarshalJSON calls this, and reports whether data carries field with a
// value. An omitted field and a JSON null are both "not sent": Render types an
// env var's value and a secret file's content as strings that are never null,
// so a typed client's null means it had none, and reading it as "" wiped a
// stored value (w33/m803).
func UnmarshalPresence(data []byte, v any, field string) (bool, error) {
	if err := json.Unmarshal(data, v); err != nil {
		return false, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return false, err
	}
	raw, ok := fields[field]
	return ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")), nil
}

// InvalidEnvVarValueInput is the stable literal-or-generate validation error
// shared by service and Environment Group patches and every public adapter. It
// names the variable, so a list of them says which entry to correct
// (w34-routine/604): check key against the name rule first (CheckEnvKey), since
// a refused name can be a pasted secret and is never repeated.
func InvalidEnvVarValueInput(key string) error {
	return NewBadRequestError(
		"ENVIRONMENT_VALUE_INPUT_INVALID",
		fmt.Sprintf("environment variable %q: provide exactly one of value or generateValue", key),
		map[string]any{"key": key},
	)
}

// InvalidSecretFileContentInput is the refusal shared by every secret-file
// item write that carries no content: Render's update-secret-files-for-service
// and servicePOST schemas require [name, content] on each item (w33/m803), so
// a missing or null content is a 400, never an empty file. Deliberately
// codeless, as Render's REST answers the same 400 without an errorCode.
func InvalidSecretFileContentInput(name string) error {
	return fmt.Errorf("%w: secret file %q needs content", ErrBadRequest, name)
}

// SecretFileContent is the content of a single-file secret-file write, or
// InvalidSecretFileContentInput when the caller left it out or sent null. An
// explicit empty string is an empty file. One check for the REST and GraphQL
// writes (w2/m1036).
func SecretFileContent(name string, content *string) (string, error) {
	if content == nil {
		return "", InvalidSecretFileContentInput(name)
	}
	return *content, nil
}

type SecretFilePatch struct {
	Name     string `json:"name" jsonschema:"the file to write or delete, or the new name in a rename; a service reads it at /etc/secrets/<name>: at most 253 letters, digits, hyphens, underscores or periods, not starting with \"..\". Each entry sends exactly one of content, fromName or delete; a file no entry names is kept"`
	FromName string `json:"fromName,omitempty" jsonschema:"renames this stored file to name and keeps its contents; refused when name is already stored, unless an earlier entry deletes it"`
	Content  string `json:"content,omitempty" jsonschema:"the file's whole new contents; an empty string makes an empty file. All files together hold at most 1 MiB"`
	// ContentSet distinguishes an explicit empty file from an omitted content,
	// as EnvVarPatch.ValueSet does for a value.
	ContentSet bool `json:"-"`
	Delete     bool `json:"delete,omitempty" jsonschema:"true to remove the file"`
}

func (p *SecretFilePatch) UnmarshalJSON(data []byte) error {
	type wire SecretFilePatch
	var decoded wire
	set, err := UnmarshalPresence(data, &decoded, "content")
	if err != nil {
		return err
	}
	*p = SecretFilePatch(decoded)
	p.ContentSet = set
	return nil
}

// ApplyEnvVarPatch applies validated sparse operations to env in request
// order. The caller owns transactionality; this helper owns the shared
// secrecy-preserving rename/delete/generation semantics. A refused name is
// named by its index in writes (envVars[i].key), so a caller whose writes are
// not the list its own caller sent checks the names of that list first.
func ApplyEnvVarPatch(env map[string]string, writes []EnvVarPatch) error {
	ops := make([]mapPatchOp, len(writes))
	for i, write := range writes {
		write := write
		hasValue := write.ValueSet || write.Value != ""
		ops[i] = mapPatchOp{
			key:        write.Key,
			fromKey:    write.FromKey,
			remove:     write.Delete,
			hasPayload: write.GenerateValue || hasValue,
			value: func(key string) (string, error) {
				if write.GenerateValue == hasValue {
					return "", InvalidEnvVarValueInput(key)
				}
				if write.GenerateValue {
					return GenerateValue()
				}
				return write.Value, CheckEnvValue(key, write.Value)
			},
		}
	}
	return applyMapPatch(env, ops, mapPatchWording{
		key:             envVarKey,
		renameConflicts: "delete, value, or generateValue",
		deleteConflicts: "a value or generateValue",
	})
}

// ApplySecretFilePatch is ApplyEnvVarPatch's secret-file counterpart. A write
// carries its content, "" included, as each item of Render's secret-file
// replace-all does: a patch that names a file and sends no content is refused,
// never stored as an empty file (w33/m803).
func ApplySecretFilePatch(files map[string]string, writes []SecretFilePatch) error {
	ops := make([]mapPatchOp, len(writes))
	for i, write := range writes {
		write := write
		hasContent := write.ContentSet || write.Content != ""
		ops[i] = mapPatchOp{
			key:        write.Name,
			fromKey:    write.FromName,
			remove:     write.Delete,
			hasPayload: hasContent,
			value: func(name string) (string, error) {
				if !hasContent {
					return "", fmt.Errorf("%w: secret file %q needs content, a delete, or a fromName", ErrBadRequest, name)
				}
				return write.Content, nil
			},
		}
	}
	return applyMapPatch(files, ops, mapPatchWording{
		key:             secretFileKey,
		renameConflicts: "delete or content",
		deleteConflicts: "content",
	})
}

// PatchedNamesOnly narrows a patch answer's names (every variable key and
// secret-file name the environment holds after the save) to those the
// patch's own operations name, trimmed as the apply reads them. A caller
// that may write the environment but not read its names learns from the
// answer only what it sent (w36/006). A name the patch deleted or renamed
// away is already gone from the answer's set.
func PatchedNamesOnly(envVarKeys, secretFileNames []string, envVars []EnvVarPatch, secretFiles []SecretFilePatch) (keys, names []string) {
	sentKeys := make(map[string]bool, len(envVars))
	for _, op := range envVars {
		sentKeys[strings.TrimSpace(op.Key)] = true
	}
	sentNames := make(map[string]bool, len(secretFiles))
	for _, op := range secretFiles {
		sentNames[strings.TrimSpace(op.Name)] = true
	}
	return onlySent(envVarKeys, sentKeys), onlySent(secretFileNames, sentNames)
}

// onlySent is names in order without those sent lacks, never nil: an
// answer's lists are JSON arrays.
func onlySent(names []string, sent map[string]bool) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		if sent[name] {
			out = append(out, name)
		}
	}
	return out
}

type mapPatchOp struct {
	key        string
	fromKey    string
	remove     bool
	hasPayload bool
	value      func(key string) (string, error)
}

type mapPatchWording struct {
	key             configKeyKind
	renameConflicts string
	deleteConflicts string
}

// nameUse records what earlier operations in one batch did to a name, so a
// later operation can be checked against it.
type nameUse uint8

const (
	nameWritten  nameUse = iota + 1 // a value, generated value, or rename landed here
	nameDeleted                     // explicitly deleted; one opaque rename may refill it
	nameConsumed                    // a rename moved this name's value away; one plain write may refill it
)

// admits reports whether op may follow an earlier operation on its name: an
// opaque rename from a distinct source into an explicitly deleted name, how a
// staged editor replaces a destination it removed (w4/m195); or a value write
// into a name a rename vacated, how it puts a new value at a moved one's old
// name (w4/234).
func (u nameUse) admits(key, fromKey string, remove bool) bool {
	switch u {
	case nameDeleted:
		return fromKey != "" && fromKey != key
	case nameConsumed:
		return fromKey == "" && !remove
	}
	return false
}

// applyRenameOp applies op, entry i of the patch, which moves fromKey's value to
// key.
func applyRenameOp(m map[string]string, used map[string]nameUse, i int, op mapPatchOp, key, fromKey string, wording mapPatchWording) error {
	// Renaming a stored key away is how an inadmissible name gets fixed.
	if _, stored := m[fromKey]; wording.key.problem(fromKey) != "" && !stored {
		return wording.key.refuseAt(i, wording.key.from, fromKey)
	}
	if op.remove || op.hasPayload {
		return fmt.Errorf("%w: %s rename %q cannot combine with %s", ErrBadRequest, wording.key.noun, key, wording.renameConflicts)
	}
	if _, duplicate := used[fromKey]; duplicate && fromKey != key {
		return fmt.Errorf("%w: conflicting %s operation for %q", ErrBadRequest, wording.key.noun, fromKey)
	}
	value, ok := m[fromKey]
	if !ok {
		return fmt.Errorf("%w: source %s %q", ErrNotFound, wording.key.noun, fromKey)
	}
	if _, occupied := m[key]; occupied && key != fromKey {
		return fmt.Errorf("%w: %s rename destination %q already exists", ErrBadRequest, wording.key.noun, key)
	}
	if fromKey != key {
		used[fromKey] = nameConsumed
	}
	delete(m, fromKey)
	m[key] = value
	return nil
}

// applyMapPatch applies ops to m. A name the platform owns
// (wording.key.reserved) is refused only on a write: a delete or a rename
// *away from* one stays legal so an already-stored one can be removed.
func applyMapPatch(m map[string]string, ops []mapPatchOp, wording mapPatchWording) error {
	used := make(map[string]nameUse, len(ops))
	for i, op := range ops {
		key := strings.TrimSpace(op.key)
		// A key already stored can always be deleted, even one a later rule
		// (the 253-character cap, the ".." prefix) no longer admits —
		// refusing would strand it.
		if _, stored := m[key]; wording.key.problem(key) != "" && !(op.remove && stored) {
			return wording.key.refuseAt(i, wording.key.field, key)
		}
		fromKey := strings.TrimSpace(op.fromKey)
		if use, ok := used[key]; ok && !use.admits(key, fromKey, op.remove) {
			return fmt.Errorf("%w: duplicate %s operation for %q", ErrBadRequest, wording.key.noun, key)
		}
		if op.remove && fromKey == "" {
			used[key] = nameDeleted
		} else {
			used[key] = nameWritten
		}
		if fromKey != "" {
			if err := applyRenameOp(m, used, i, op, key, fromKey, wording); err != nil {
				return err
			}
			continue
		}
		if op.remove {
			if op.hasPayload {
				return fmt.Errorf("%w: %s %q cannot combine delete with %s", ErrBadRequest, wording.key.noun, key, wording.deleteConflicts)
			}
			delete(m, key)
			continue
		}
		value, err := op.value(key)
		if err != nil {
			return err
		}
		m[key] = value
	}
	return nil
}
