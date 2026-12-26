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
	"fmt"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeProtection answers every environment's protection with one status.
type fakeProtection struct{ protected bool }

func (f fakeProtection) GetEnvironmentProtectedStatus(context.Context, string) (string, error) {
	if f.protected {
		return ProtectedStatusProtected, nil
	}
	return ProtectedStatusUnprotected, nil
}

// TestRestrictedDecision pins the projection of RequireEnvironmentAdmin
// (w4/m578): a restricted verb on a protected member reads as the fresh admin
// check's answer, with a role refusal named so a client can say only an Admin
// may, and every other case reads as the verb's own permission. A caller the
// verb refuses anyway pays neither read, and an unanswerable protection read
// is never a role refusal.
func TestRestrictedDecision(t *testing.T) {
	allowed := Decision{Outcome: DecisionAllowed}
	denied := Decision{Outcome: DecisionDenied, Reason: ReasonInsufficientPermission}
	cases := []struct {
		name          string
		verb          string
		operate       Decision
		protected     bool
		protectedErr  error
		adminErr      error
		want          Decision
		wantProtected bool
		wantReads     int // protection reads + admin checks
	}{
		{name: "a caller who may not operate pays no read", verb: "suspend", operate: denied, protected: true,
			want: denied},
		{name: "a verb Render leaves open is the operate answer", verb: "restart", operate: allowed, protected: true, adminErr: ErrForbidden,
			want: allowed},
		{name: "an unprotected member is the operate answer, with no admin check", verb: "resume", operate: allowed, adminErr: ErrForbidden,
			want: allowed, wantReads: 1},
		{name: "an Admin on a protected member is allowed", verb: "suspend", operate: allowed, protected: true,
			want: allowed, wantProtected: true, wantReads: 2},
		{name: "a Developer on a protected member is refused as admin-only", verb: "resume", operate: allowed, protected: true, adminErr: ErrForbidden,
			want: Decision{Outcome: DecisionDenied, Reason: ReasonProtectedEnvironmentAdmin}, wantProtected: true, wantReads: 2},
		{name: "a token missing the scope keeps its reason", verb: "suspend", operate: allowed, protected: true, adminErr: NewInsufficientScopeError(ScopeWrite),
			want: Decision{Outcome: DecisionDenied, Reason: ReasonMissingOAuthScope}, wantProtected: true, wantReads: 2},
		{name: "a coded refusal is not reported as admin-only", verb: "suspend", operate: allowed, protected: true,
			adminErr: NewForbiddenError("TWO_FACTOR_REQUIRED", "enable two-factor authentication", nil),
			want:     Decision{Outcome: DecisionDenied, Reason: ReasonInsufficientPermission}, wantProtected: true, wantReads: 2},
		{name: "an authorizer outage is unavailable", verb: "suspend", operate: allowed, protected: true, adminErr: fmt.Errorf("%w: down", ErrAuthzUnavailable),
			want: Decision{Outcome: DecisionUnavailable, Reason: ReasonAuthzUnavailable}, wantProtected: true, wantReads: 2},
		{name: "a failed protection read is unavailable, never a role refusal", verb: "suspend", operate: allowed, protectedErr: errors.New("db down"), adminErr: ErrForbidden,
			want: Decision{Outcome: DecisionUnavailable, Reason: ReasonAuthzUnavailable}, wantReads: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reads := 0
			got, isProtected := RestrictedDecision(tc.verb, tc.operate,
				func() (bool, error) { reads++; return tc.protected, tc.protectedErr },
				func() error { reads++; return tc.adminErr })
			if got != tc.want || isProtected != tc.wantProtected {
				t.Fatalf("RestrictedDecision = %+v protected=%t, want %+v protected=%t", got, isProtected, tc.want, tc.wantProtected)
			}
			if reads != tc.wantReads {
				t.Fatalf("reads = %d, want %d", reads, tc.wantReads)
			}
		})
	}
}

// TestRestrictedDecisionAgreesWithRequireEnvironmentAdmin: for every verb and
// every protection and admin answer, the projection is allowed exactly when
// the guard passes, so a client gating on it never offers a verb the guard
// refuses or hides one it admits; and the projection reads admin-only exactly
// when the guard answers the coded refusal (w4/728), so a raced click names
// the reason the disabled control showed.
func TestRestrictedDecisionAgreesWithRequireEnvironmentAdmin(t *testing.T) {
	verbs := []string{"create", "move", "delete", "suspend", "resume", VerbToggleMaintenanceMode, "shell",
		VerbViewCredentials, VerbManageCredentials, VerbChangeAccessControl, VerbEnvironmentVariables, VerbModifyEnvironment, "restart", "deploy"}
	for _, verb := range verbs {
		for _, protected := range []bool{true, false} {
			for _, adminErr := range []error{nil, ErrForbidden} {
				store := fakeProtection{protected: protected}
				guard := RequireEnvironmentAdmin(t.Context(), store, "env-1", verb, func() error { return adminErr })
				d, _ := RestrictedDecision(verb, Decision{Outcome: DecisionAllowed},
					func() (bool, error) { return EnvironmentProtected(t.Context(), store, "env-1") },
					func() error { return adminErr })
				if d.Allowed() != (guard == nil) {
					t.Errorf("%s protected=%t admin=%v: projection %+v, guard %v", verb, protected, adminErr, d, guard)
				}
				var coded *CodedError
				if adminOnly := d.Reason == ReasonProtectedEnvironmentAdmin; adminOnly != (errors.As(guard, &coded) && coded.Code == ProtectedPlacementCode) {
					t.Errorf("%s protected=%t admin=%v: projection %+v, guard %v", verb, protected, adminErr, d, guard)
				}
			}
		}
	}
}

// TestRequireEnvironmentAdminCodesTheRoleRefusal (w4/728): on a protected
// member every restricted verb answers a non-Admin with the coded 403 naming
// the environment by its public id and, in words, the action; a refusal coded
// with its own cause and an outage keep their own answer, so neither reads as
// a role refusal.
func TestRequireEnvironmentAdminCodesTheRoleRefusal(t *testing.T) {
	store := fakeProtection{protected: true}
	for verb, want := range map[string]string{
		"create":                  "only workspace Admins can create resources in a protected environment",
		"delete":                  "only workspace Admins can delete resources in a protected environment",
		"suspend":                 "only workspace Admins can suspend resources in a protected environment",
		"resume":                  "only workspace Admins can resume resources in a protected environment",
		VerbToggleMaintenanceMode: "only workspace Admins can toggle maintenance mode in a protected environment",
		"shell":                   "only workspace Admins can open a shell in a protected environment",
		VerbViewCredentials:       "only workspace Admins can view credentials in a protected environment",
		VerbManageCredentials:     "only workspace Admins can manage credentials in a protected environment",
		VerbChangeAccessControl:   "only workspace Admins can change access control in a protected environment",
		VerbEnvironmentVariables:  "only workspace Admins can view or change environment variables in a protected environment",
		VerbModifyEnvironment:     "only workspace Admins can modify a protected environment",
	} {
		err := RequireEnvironmentAdmin(t.Context(), store, "env-d00000000000000000a0", verb, func() error { return fmt.Errorf("check: %w", ErrForbidden) })
		var coded *CodedError
		if !errors.As(err, &coded) || coded.Code != ProtectedPlacementCode || !errors.Is(err, ErrForbidden) ||
			coded.Params["environmentId"] != "evm-d00000000000000000a0" {
			t.Errorf("%s: %#v, want the coded refusal naming evm-d00000000000000000a0", verb, err)
			continue
		}
		if coded.Error() != want {
			t.Errorf("%s: message %q, want %q", verb, coded.Error(), want)
		}
	}
	for _, own := range []error{
		NewForbiddenError("TWO_FACTOR_REQUIRED", "enable two-factor authentication", nil),
		NewInsufficientScopeError(ScopeWrite),
		fmt.Errorf("%w: down", ErrAuthzUnavailable),
	} {
		if err := RequireEnvironmentAdmin(t.Context(), store, "env-1", "suspend", func() error { return own }); err != own {
			t.Errorf("RequireEnvironmentAdmin with admin %v = %v, want it unchanged", own, err)
		}
	}
}

type fakeAppProtection struct {
	protected bool
	err       error
}

func (f fakeAppProtection) AppProtected(context.Context, *appv1alpha1.App) (bool, error) {
	return f.protected, f.err
}

func TestRequireAppAdmin(t *testing.T) {
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{LabelEnvironment: "env-d00000000000000000a0"}}}
	deny := func() error { return ErrForbidden }
	allow := func() error { return nil }

	if err := RequireAppAdmin(t.Context(), nil, app, "shell", deny); err != nil {
		t.Fatalf("nil reader = %v, want nil", err)
	}
	if err := RequireAppAdmin(t.Context(), fakeAppProtection{protected: true}, app, "restart", deny); err != nil {
		t.Fatalf("unrestricted verb = %v, want nil", err)
	}
	if err := RequireAppAdmin(t.Context(), fakeAppProtection{protected: false}, app, "shell", deny); err != nil {
		t.Fatalf("unprotected app = %v, want nil", err)
	}
	if err := RequireAppAdmin(t.Context(), fakeAppProtection{protected: true}, app, "shell", allow); err != nil {
		t.Fatalf("admin on protected app = %v, want nil", err)
	}
	err := RequireAppAdmin(t.Context(), fakeAppProtection{protected: true}, app, "shell", deny)
	var coded *CodedError
	if !errors.As(err, &coded) || coded.Code != ProtectedPlacementCode || !errors.Is(err, ErrForbidden) ||
		coded.Params["environmentId"] != "evm-d00000000000000000a0" {
		t.Fatalf("non-admin on protected app = %#v, want coded %s", err, ProtectedPlacementCode)
	}
	readErr := errors.New("db down")
	if err := RequireAppAdmin(t.Context(), fakeAppProtection{err: readErr}, app, "shell", allow); !errors.Is(err, readErr) {
		t.Fatalf("reader error = %v, want %v", err, readErr)
	}
}

// PlacementRefusal and ProtectedAdminError name the Admin rule only for a role
// refusal. A refusal with a cause of its own (the credential's class, a
// missing scope), an outage and nil pass through, so an Admin whose connected
// app is refused is not told that only Admins may.
func TestOnlyARoleRefusalReadsAsTheAdminRule(t *testing.T) {
	for name, code := range map[string]func(error) error{
		"PlacementRefusal":    func(err error) error { return PlacementRefusal("env-1", err) },
		"ProtectedAdminError": func(err error) error { return ProtectedAdminError("env-1", "delete", err) },
	} {
		for _, role := range []error{ErrForbidden, fmt.Errorf("web: %w", ErrForbidden)} {
			var coded *CodedError
			if err := code(role); !errors.As(err, &coded) || coded.Code != ProtectedPlacementCode {
				t.Errorf("%s(%v) = %v, want %s", name, role, err, ProtectedPlacementCode)
			}
		}
		for _, other := range []error{nil, errConnectedApp, errUnattributedKey, ErrAPIKeyRefused, NewInsufficientScopeError(ScopeWrite), ErrAuthzUnavailable} {
			if err := code(other); err != other { //nolint:errorlint // the very error, not one wrapping it
				t.Errorf("%s(%v) = %v, want it unchanged", name, other, err)
			}
		}
	}
}
