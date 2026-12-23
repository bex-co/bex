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

import "context"

// WorkspaceEmailReader reads the emails workspaces set for themselves
// (*store.PGStore); a workspace that set none is absent.
type WorkspaceEmailReader interface {
	WorkspaceEmails(ctx context.Context, workspaceIDs []string) (map[string]string, error)
}

// AddressVerifier says whether an account has verified an address with the
// identity provider (*workspaces.KratosIdentities).
type AddressVerifier interface {
	AddressVerified(ctx context.Context, address string) (bool, error)
}

// WorkspaceNoticeEmail is the address workspaceID's notices go to beside its
// members (w39/m6): the email it set, once an account has verified it, so a
// typo or a stranger without an account is never mailed. "" otherwise, also
// when emails keeps no such setting or identities cannot verify.
func WorkspaceNoticeEmail(ctx context.Context, emails, identities any, workspaceID string) (string, error) {
	st, ok := emails.(WorkspaceEmailReader)
	if !ok {
		return "", nil
	}
	set, err := st.WorkspaceEmails(ctx, []string{workspaceID})
	if err != nil || set[workspaceID] == "" {
		return "", err
	}
	return VerifiedAddress(ctx, identities, set[workspaceID])
}

// VerifiedAddress is address when an account has verified it, else "".
func VerifiedAddress(ctx context.Context, identities any, address string) (string, error) {
	verifier, ok := identities.(AddressVerifier)
	if !ok || address == "" {
		return "", nil
	}
	verified, err := verifier.AddressVerified(ctx, address)
	if err != nil || !verified {
		return "", err
	}
	return address, nil
}
