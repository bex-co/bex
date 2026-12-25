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

// NoticeEmailStore also says who belongs to a workspace (*store.PGStore).
type NoticeEmailStore interface {
	WorkspaceEmailReader
	IsMember(ctx context.Context, subject, workspaceID string) (bool, error)
}

// AddressVerifier names the account that has verified an address with the
// identity provider (*workspaces.KratosIdentities), "" when none has.
type AddressVerifier interface {
	AddressHolder(ctx context.Context, address string) (subject string, err error)
}

// WorkspaceNoticeEmail is the address workspaceID's notices go to beside its
// members (w39/m6): the email it set, while MemberAddress allows it. "" when it
// set none, also when emails keeps no such setting.
func WorkspaceNoticeEmail(ctx context.Context, emails, identities any, workspaceID string) (string, error) {
	st, ok := emails.(NoticeEmailStore)
	if !ok {
		return "", nil
	}
	set, err := st.WorkspaceEmails(ctx, []string{workspaceID})
	if err != nil || set[workspaceID] == "" {
		return "", err
	}
	return MemberAddress(ctx, st, identities, workspaceID, set[workspaceID])
}

// MemberAddress is address while the account that verified it belongs to
// workspaceID, else "". An Admin can type any address, so a typo, a stranger
// and another bex user who never joined get none of the workspace's notices, and
// a member who leaves stops getting them.
func MemberAddress(ctx context.Context, members NoticeEmailStore, identities any, workspaceID, address string) (string, error) {
	verifier, ok := identities.(AddressVerifier)
	if !ok || address == "" {
		return "", nil
	}
	holder, err := verifier.AddressHolder(ctx, address)
	if err != nil || holder == "" {
		return "", err
	}
	member, err := members.IsMember(ctx, holder, workspaceID)
	if err != nil || !member {
		return "", err
	}
	return address, nil
}
