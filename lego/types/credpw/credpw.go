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

// Package credpw generates the random passwords bex writes into Kubernetes
// Secrets for platform-managed credentials: a managed KeyValue instance's
// password (the operator, internal/controller/keyvalue_controller.go), a new
// Postgres's owner password (the operator,
// internal/controller/database_application_secret.go) and an added Postgres
// role's password (bex-api, internal/postgres/access.go).
//
// It is a leaf utility shared by both sides of the App CR boundary on
// purpose. The callers used to carry byte-identical copies, and nothing tied
// them together: changing one (the length, the alphabet) would silently
// diverge the others. One mint path keeps the scheme they promise in their
// comments true.
package credpw

import (
	"crypto/rand"
	"math/big"
	"strings"
)

// Length is a password's length: Render's, whose Postgres and Key Value
// passwords are 32 alphanumeric characters (its Terraform provider's
// recordings, and the 32-character checks of its Postgres resource test;
// w22/078).
const Length = 32

// alphabet is Render's: letters and digits, so a password embeds in a
// `postgresql://user:<password>@host` or `redis://default:<password>@host`
// URI, a pgpass line or a JDBC query string without escaping. 32 draws from
// 62 symbols carry about 190 bits.
const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// Shaped reports whether password has the shape Generate mints, Render's:
// exactly Length letters and digits. A Key Value store minted before w22/078
// holds 32 base64url characters, which hold a `-` or `_` and fail it about
// two times in three (w22/m1092).
func Shaped(password []byte) bool {
	if len(password) != Length {
		return false
	}
	for _, c := range password {
		if strings.IndexByte(alphabet, c) < 0 {
			return false
		}
	}
	return true
}

// Generate returns a fresh password of Length alphanumeric characters, each
// drawn uniformly from crypto/rand.
func Generate() (string, error) {
	out := make([]byte, Length)
	limit := big.NewInt(int64(len(alphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		out[i] = alphabet[n.Int64()]
	}
	return string(out), nil
}
