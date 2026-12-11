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

package postgres

import (
	"cmp"
	"maps"
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's passwordEncryption (OpenAPI round 12, w2/106) is PostgreSQL's
// password_encryption: the format a password set from now on is stored in.
// Its read is "Configured default for future password changes. Existing role
// passwords may use a different format", and its PATCH is "Switch the default
// for future password changes to SCRAM". Render publishes no values for either
// (no enum in its OpenAPI, its generated SDKs or its reference page), so bex
// answers PostgreSQL's own two spellings.
const (
	PasswordEncryptionSCRAM = "scram-sha-256"
	PasswordEncryptionMD5   = "md5"

	passwordEncryptionParameter = "password_encryption"
	// scramDefaultMajor is the first PostgreSQL major whose default
	// password_encryption is scram-sha-256 (PostgreSQL 14's release notes).
	// CloudNativePG keeps PostgreSQL's default and only follows it in pg_hba.
	scramDefaultMajor = 14
)

// passwordEncryptionOf is the database's configured default for future
// password changes: the password_encryption it declares (a legacy parameter,
// or a switch to SCRAM through PATCH), else PostgreSQL's default for the major
// it runs, scram-sha-256 from 14 and md5 before.
func passwordEncryptionOf(d *appv1alpha1.Database) string {
	if value, ok := declaredPasswordEncryption(d.Spec.Parameters); ok {
		if strings.EqualFold(value, PasswordEncryptionSCRAM) {
			return PasswordEncryptionSCRAM
		}
		// Any other value PostgreSQL accepts (on, true, yes, 1 before 14) is md5.
		return PasswordEncryptionMD5
	}
	major, err := strconv.Atoi(cmp.Or(currentPostgresVersion(d), appv1alpha1.DefaultPostgresVersion))
	if err == nil && major < scramDefaultMajor {
		return PasswordEncryptionMD5
	}
	return PasswordEncryptionSCRAM
}

// isPasswordEncryptionParameter matches the name however it is cased, as
// PostgreSQL does.
func isPasswordEncryptionParameter(name string) bool {
	return strings.EqualFold(strings.TrimSpace(name), passwordEncryptionParameter)
}

func declaredPasswordEncryption(params map[string]string) (string, bool) {
	for name, value := range params {
		if value = strings.TrimSpace(value); isPasswordEncryptionParameter(name) && value != "" {
			return value, true
		}
	}
	return "", false
}

// requestsSCRAM reports whether a PATCH's passwordEncryption asks for SCRAM,
// the one switch Render describes. With no published spelling, PostgreSQL's
// scram-sha-256 and the bare SCRAM of Render's description both read as it,
// in any case.
func requestsSCRAM(value string) bool {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, PasswordEncryptionSCRAM) || strings.EqualFold(value, "scram")
}

func passwordEncryptionUnsupportedError() error {
	return core.NewBadRequestError(
		"POSTGRES_PASSWORD_ENCRYPTION_UNSUPPORTED",
		"passwordEncryption can only switch the default for future password changes to SCRAM: send "+PasswordEncryptionSCRAM,
		map[string]any{"field": "passwordEncryption", "supported": []string{PasswordEncryptionSCRAM}},
	)
}

// switchToSCRAM declares password_encryption = scram-sha-256 on a database
// whose default is still md5. The operator projects declared parameters to
// postgresql.conf on the primary, its standby and its read replicas, and
// PostgreSQL reloads this one without a restart. A database already on SCRAM
// is left as it is, so the PATCH writes nothing.
func switchToSCRAM(d *appv1alpha1.Database) {
	if passwordEncryptionOf(d) == PasswordEncryptionSCRAM {
		return
	}
	params := maps.Clone(d.Spec.Parameters)
	if params == nil {
		params = map[string]string{}
	}
	maps.DeleteFunc(params, func(name, _ string) bool { return isPasswordEncryptionParameter(name) })
	params[passwordEncryptionParameter] = PasswordEncryptionSCRAM
	d.Spec.Parameters = params
}
