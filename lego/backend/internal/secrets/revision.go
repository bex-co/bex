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

package secrets

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	envRevisionPrefix = "evr1_"
	// envSpecRevisionPrefix spells an envToken whose service carries spec.Env
	// variables; one with none keeps the evr1_ spelling it always had.
	envSpecRevisionPrefix = "evr2_"
)

var errInvalidEnvRevision = errors.New("invalid environment revision")

// encodeEnvRevision keeps the OpenBao KV version opaque at the API boundary.
// It is a concurrency token, not a credential: encoding prevents callers from
// depending on the backend's integer representation without adding false
// cryptographic meaning.
func encodeEnvRevision(version uint64) string {
	return core.EncodeOpaqueRevision(envRevisionPrefix, version)
}

// decodeEnvRevision accepts only the one canonical fixed-width encoding. Its
// error is deliberately constant and never echoes the supplied token.
func decodeEnvRevision(token string) (uint64, error) {
	version, ok := core.DecodeOpaqueRevision(envRevisionPrefix, token)
	if !ok {
		return 0, errInvalidEnvRevision
	}
	return version, nil
}

// envToken is the environment revision the API lists and checks: the store's
// version and a digest of the variables spec.Env carries. The store is not the
// only writer of a service's environment: a Blueprint sync writes its declared
// variables to spec.Env and never touches the store (apps.mergeBlueprintEnv),
// and every read lists them (mergeManifestEnv). A revision of the store alone
// stayed put across a sync, so a save checked against a revision listed before
// it replaced the sync's value with one decided on the old listing (w8/425).
type envToken struct {
	store uint64
	spec  uint64
}

func (t envToken) String() string {
	if t.spec == 0 {
		return encodeEnvRevision(t.store)
	}
	var raw [16]byte
	binary.BigEndian.PutUint64(raw[:8], t.store)
	binary.BigEndian.PutUint64(raw[8:], t.spec)
	return envSpecRevisionPrefix + base64.RawURLEncoding.EncodeToString(raw[:])
}

// decodeEnvToken accepts the one canonical spelling of each token: evr1_ for
// a service with no spec.Env variable, as every token was before w8/425, and
// evr2_ otherwise.
func decodeEnvToken(token string) (envToken, error) {
	if version, err := decodeEnvRevision(token); err == nil {
		return envToken{store: version}, nil
	}
	encoded, ok := strings.CutPrefix(token, envSpecRevisionPrefix)
	if !ok {
		return envToken{}, errInvalidEnvRevision
	}
	raw, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || len(raw) != 16 || base64.RawURLEncoding.EncodeToString(raw) != encoded {
		return envToken{}, errInvalidEnvRevision
	}
	t := envToken{store: binary.BigEndian.Uint64(raw[:8]), spec: binary.BigEndian.Uint64(raw[8:])}
	if t.spec == 0 {
		return envToken{}, errInvalidEnvRevision
	}
	return t, nil
}

// specEnvDigest is the spec.Env part of a's envToken: 0 when spec.Env carries
// no variable a read lists, and a digest of each one's name and literal value
// or Secret reference otherwise, so a write that changes none of them (a sync
// writing back the same values) moves nothing. It is keyed with the App's UID,
// which no API surface shows: the keys-only list carries the revision too, and
// an unkeyed hash would let a caller who may not read the values test guesses
// of them against it.
func specEnvDigest(a *appv1alpha1.App) uint64 {
	var listed []byte
	for _, item := range a.Spec.Env {
		if !specEnvVariable(item) {
			continue
		}
		fields := []string{item.Name, item.Value}
		if ref := item.ValueFrom; ref != nil {
			fields = []string{item.Name, ref.SecretKeyRef.Name, ref.SecretKeyRef.Key}
		}
		// Counted and length-prefixed, so no two lists encode alike.
		listed = binary.BigEndian.AppendUint64(listed, uint64(len(fields)))
		for _, field := range fields {
			listed = binary.BigEndian.AppendUint64(listed, uint64(len(field)))
			listed = append(listed, field...)
		}
	}
	if listed == nil {
		return 0
	}
	mac := hmac.New(sha256.New, []byte(a.UID))
	mac.Write(listed)
	return max(binary.BigEndian.Uint64(mac.Sum(nil)), 1)
}
