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
	"context"
	"errors"
	"maps"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// EnvVar is the neutral env-var projection the apps GraphQL surface renders
// nested under a Service (Render dashboard shape: `service{ envVarKeys{ id key } }`).
// The secrets feature (internal/secrets) produces these; apps' GraphQL consumes
// them through the EnvVarReader seam below, so neither feature imports the other —
// the composition root injects the reader into the request context. bex has no
// separate id per variable (the key is unique within a service), so ID == Key.
type EnvVar struct {
	ID    string
	Key   string
	Value string
	// Revision is the opaque whole-environment revision observed with this
	// value. Every key returned by one masked list carries the same revision;
	// the single-key reveal carries the revision of the map it read. Callers
	// may echo it into the one-key CAS mutation without learning the backend's
	// native KV version.
	Revision string
	// ManagedBy names the Blueprint whose render.yaml declares the variable
	// with a value. Empty for the ordinary case. ManagedByBlueprint means the
	// next Blueprint sync writes the file's value back: a write elsewhere
	// changes it until then, as on Render (w4/m120, w4/m741).
	ManagedBy string
}

// ManagedByBlueprint marks an env var a render.yaml manifest declares with a
// value, which the next Blueprint sync writes back.
const ManagedByBlueprint = "blueprint"

// EnvVarReader is the seam apps' Service GraphQL type uses to nest a service's
// env vars: EnvVarKeys lists keys only (value empty — Render fetches values on
// demand, "Show secret"), EnvVarValue reads one variable's value. The secrets
// Service satisfies it. This lives in the kernel (not apps or secrets) so the
// nesting needs no feature-to-feature import.
type EnvVarReader interface {
	EnvVarKeys(ctx context.Context, service string) ([]EnvVar, error)
	EnvVarValue(ctx context.Context, service, key string) (EnvVar, error)
}

type envVarReaderCtxKey struct{}

// WithEnvVars returns ctx carrying the env-var reader — the composition root's
// setter, so apps' GraphQL resolvers reach the secrets feature via context
// instead of a closure (the shared Service GraphQL type stays stateless).
func WithEnvVars(ctx context.Context, r EnvVarReader) context.Context {
	return context.WithValue(ctx, envVarReaderCtxKey{}, r)
}

// EnvVarsFrom returns the env-var reader the root attached (false when none is
// wired — the env-var fields then report ErrSecretsUnavailable).
func EnvVarsFrom(ctx context.Context) (EnvVarReader, bool) {
	r, ok := ctx.Value(envVarReaderCtxKey{}).(EnvVarReader)
	return r, ok && r != nil
}

// EnvCopyApply applies companion service settings with the same App patch
// as the environment a Blueprint sync writes. It reports whether it consumed
// the edit; a nil edit means that write stored nothing new.
type EnvCopyApply func(edit func(*appv1alpha1.App) error) (bool, error)

// The refusals of an environment write, a service's and an environment group's,
// that failed halfway and could not be taken back.
const (
	CodeEnvironmentRestorationFailed = "ENVIRONMENT_RESTORATION_FAILED"
	CodeEnvGroupRestorationFailed    = "ENV_GROUP_RESTORATION_FAILED"
)

type keptVariables struct{ error }

func (k keptVariables) Unwrap() error { return k.error }

// KeepVariables is err, the failure of an environment write, saying that what
// it wrote could not be taken back either (VariablesKept).
func KeepVariables(err error) error { return keptVariables{err} }

// VariablesKept reports whether the environment write that failed with err may
// have left its variables with the service or the group.
func VariablesKept(err error) bool {
	var kept keptVariables
	var coded *CodedError
	return errors.As(err, &kept) || errors.As(err, &coded) &&
		(coded.Code == CodeEnvironmentRestorationFailed || coded.Code == CodeEnvGroupRestorationFailed)
}

// EnvGroupHold is each protected environment that a sync of BlueprintID ("" for a
// deploy of a file no Blueprint has) places an environment group in, or links it
// to a service in. The group is held for them from before the sync's first write
// of it until everything the sync writes has landed (w36/065).
type EnvGroupHold struct {
	BlueprintID    string
	EnvironmentIDs []string
}

// EnvGroupEntry is what a Blueprint sync places before it writes an environment
// group's variables: they are those of a protected environment that the group,
// or a service it links, is on its way into.
type EnvGroupEntry struct {
	// EnvironmentID is that environment for the group itself, "" when the sync
	// leaves it in none that is protected.
	EnvironmentID string
	// Hold gives the group the protection of these environments first, until
	// the sync releases it.
	Hold EnvGroupHold
	// Services places the services that link the group and enter one with it. It
	// runs only when there are variables to write, and leave takes it back when
	// they are refused. nil places none.
	Services func(ctx context.Context) (leave func(), err error)
}

// EnvSeeds are the variables a Blueprint gives a service once: each is written
// only while the service has none of that name.
type EnvSeeds struct {
	Literals  map[string]string // sync: false values
	Generated map[string]string // a minted value for each generateValue key
}

// Values is each seeded variable's value; a literal wins over a generated one.
func (s EnvSeeds) Values() map[string]string {
	values := make(map[string]string, len(s.Literals)+len(s.Generated))
	maps.Copy(values, s.Generated)
	maps.Copy(values, s.Literals)
	return values
}

// EnvVarCopy is one Blueprint fromService.envVarKey copy of a sibling's
// generated value: ToKey on the receiving service takes FromKey's value from
// service From.
type EnvVarCopy struct {
	From, FromKey, ToKey string
	// Optional skips a copy whose source key is not set yet (an unanswered
	// sync:false value) instead of failing.
	Optional bool
}
