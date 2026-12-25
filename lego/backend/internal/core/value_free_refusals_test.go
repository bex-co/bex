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
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// valueFreeMarker stands for a secret pasted into the wrong field.
const valueFreeMarker = "SECRET-MARKER-7f3a"

// assertValueFree fails when the marker reaches any part of err a client
// reads: its text, the REST body WriteErr writes (message, error, params) and
// the GraphQL extensions a coded error carries (w22/m1214).
func assertValueFree(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("err = nil, want a refusal")
	}
	if strings.Contains(err.Error(), valueFreeMarker) {
		t.Errorf("Error() = %q repeats the value", err.Error())
	}
	rec := httptest.NewRecorder()
	WriteErr(rec, err)
	if strings.Contains(rec.Body.String(), valueFreeMarker) {
		t.Errorf("REST body = %s repeats the value", rec.Body)
	}
	var ext interface{ Extensions() map[string]any }
	if errors.As(err, &ext) {
		raw, _ := json.Marshal(ext.Extensions())
		if strings.Contains(string(raw), valueFreeMarker) {
			t.Errorf("extensions = %s repeat the value", raw)
		}
	}
}

// A refused environment variable or secret file name names the rule, never
// the name: a refused name is often a `KEY=value` line or a token pasted into
// the key field (w34-routine/470).
func TestConfigKeyRefusalsDoNotRepeatTheName(t *testing.T) {
	for _, tc := range []struct {
		name  string
		check func(string) error
		in    string
		code  string
		rule  string
	}{
		{"env line", CheckEnvKey, valueFreeMarker + "=sk_live_value", "ENVIRONMENT_VARIABLE_INVALID", "invalid environment variable name: use " + EnvKeyRule},
		{"env with a space", CheckEnvKey, "export " + valueFreeMarker, "ENVIRONMENT_VARIABLE_INVALID", "invalid environment variable name: use " + EnvKeyRule},
		{"env dot-dot", CheckEnvKey, ".." + valueFreeMarker, "ENVIRONMENT_VARIABLE_INVALID", "invalid environment variable name: must not start with '..'"},
		{"secret file path", CheckSecretFileName, "../" + valueFreeMarker, "SECRET_FILE_INVALID", "invalid secret file name: must not start with '..'"},
		{"secret file slash", CheckSecretFileName, "dir/" + valueFreeMarker, "SECRET_FILE_INVALID", "invalid secret file name: use " + SecretFileNameRule},
		{"projection of a bad key", func(k string) error { return EnvKeyProjectionRefused(k, "") }, valueFreeMarker + "=x", "ENVIRONMENT_VARIABLE_INVALID", "invalid environment variable name: use " + EnvKeyRule},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.check(tc.in)
			var coded *CodedError
			if !errors.Is(err, ErrBadRequest) || !errors.As(err, &coded) || coded.Code != tc.code {
				t.Fatalf("err = %v, want 400 %s", err, tc.code)
			}
			if err.Error() != tc.rule {
				t.Errorf("Error() = %q, want %q", err.Error(), tc.rule)
			}
			assertValueFree(t, err)
		})
	}
}

// An org id that names no org the caller is in is not repeated in the
// message or params (w34-routine/468).
func TestOrganizationNotFoundDoesNotRepeatTheID(t *testing.T) {
	err := NewOrganizationNotFoundError(valueFreeMarker)
	if !errors.Is(err, ErrForbidden) || err.Code != CodeOrganizationNotFound {
		t.Fatalf("err = %v (%s), want 403 %s", err, err.Code, CodeOrganizationNotFound)
	}
	assertValueFree(t, err)
}

// An unknown login method names its index in loginMethods and the methods
// offered; saml-sso, a closed name, is still named (w34-routine/538).
func TestUnknownLoginMethodNamesTheIndexNotTheValue(t *testing.T) {
	_, err := ParseLoginMethods([]string{LoginMethodNameGoogle, valueFreeMarker})
	var coded *CodedError
	if !errors.Is(err, ErrBadRequest) || !errors.As(err, &coded) || coded.Code != CodeInvalidLoginMethod {
		t.Fatalf("err = %v, want 400 %s", err, CodeInvalidLoginMethod)
	}
	if got, want := err.Error(), "loginMethods[1] must be pwd or google"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	assertValueFree(t, err)
}

// The shared list-filter validators name the key and its values, never the
// value sent (w34-routine/429).
func TestListFilterEnumsDoNotRepeatTheValue(t *testing.T) {
	_, err := ParseEnum("verificationStatus", valueFreeMarker, "unverified", "verified")
	if !errors.Is(err, ErrBadRequest) || err.Error() != "bad request: verificationStatus must be one of unverified|verified" {
		t.Errorf("ParseEnum = %v", err)
	}
	assertValueFree(t, err)
}

// A list's name refusal never repeats the name, so it names the entry by its
// index instead, in the message and in params.index (w22/m1214).
func TestListNameRefusalNamesTheEntry(t *testing.T) {
	bad := valueFreeMarker + "=sk_live_value"
	for _, tc := range []struct {
		err        error
		code, want string
	}{
		{ApplyEnvVarPatch(map[string]string{}, []EnvVarPatch{{Key: "A", GenerateValue: true}, {Key: bad, GenerateValue: true}}),
			"ENVIRONMENT_VARIABLE_INVALID", "envVars[1].key: invalid environment variable name: use " + EnvKeyRule},
		{ApplyEnvVarPatch(map[string]string{}, []EnvVarPatch{{Key: "A", FromKey: bad}}),
			"ENVIRONMENT_VARIABLE_INVALID", "envVars[0].fromKey: invalid environment variable name: use " + EnvKeyRule},
		{ApplySecretFilePatch(map[string]string{"a": "1"}, []SecretFilePatch{{Name: "a", Delete: true}, {Name: "b", FromName: bad}}),
			"SECRET_FILE_INVALID", "secretFiles[1].fromName: invalid secret file name: use " + SecretFileNameRule},
		{CheckEnvKeyAt(2, valueFreeMarker+"=sk_live_value"), "ENVIRONMENT_VARIABLE_INVALID", "envVars[2].key: invalid environment variable name: use " + EnvKeyRule},
		{CheckSecretFileNameAt(0, "../"+valueFreeMarker), "SECRET_FILE_INVALID", "secretFiles[0].name: invalid secret file name: must not start with '..'"},
	} {
		var coded *CodedError
		if !errors.As(tc.err, &coded) || coded.Code != tc.code || coded.Error() != tc.want {
			t.Fatalf("refusal = %v, want %s %q", tc.err, tc.code, tc.want)
		}
		if coded.Params["index"] == nil || strings.Contains(fmt.Sprint(coded.Params), valueFreeMarker) {
			t.Errorf("params = %v, want an index and no name", coded.Params)
		}
		if field := fmt.Sprint("].", coded.Params["field"], ": "); !strings.Contains(tc.want, field) {
			t.Errorf("params.field = %v, want the field %q names", coded.Params["field"], tc.want)
		}
	}
	if CheckEnvKeyAt(0, "DATABASE_URL") != nil || CheckSecretFileNameAt(0, "cert.pem") != nil {
		t.Error("a valid name was refused")
	}
}
