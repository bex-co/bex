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
	"maps"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
)

// modelPath is the deployed authorization model, from this package's
// directory.
const modelPath = "../../../../deploy/gitops/authz/model.fga"

// modelRoleRelations is the workspace relations each role holds, and
// modelRelations every relation some role holds, both read from model.fga
// rather than restated: a relation the model gives a role later reaches every
// test here without an edit. A restated table missed can_view_billing and
// can_view_activity, and so did the ceiling it pinned (w22/043).
var modelRoleRelations, modelRelations = readModelRoleRelations()

// readModelRoleRelations reads the workspace type's definitions: a role is a
// relation defined as [user], and it holds each relation whose definition
// names it as an operand (`define can_view: viewer or … or billing`).
func readModelRoleRelations() (map[string][]string, []string) {
	src, err := os.ReadFile(modelPath)
	if err != nil {
		panic(fmt.Sprintf("read the authorization model: %v", err))
	}
	type definition struct{ name, expr string }
	var defs []definition
	inWorkspace := false
	for line := range strings.Lines(string(src)) {
		line = strings.TrimSpace(line)
		if kind, isType := strings.CutPrefix(line, "type "); isType {
			inWorkspace = kind == "workspace"
			continue
		}
		rest, isDefine := strings.CutPrefix(line, "define ")
		name, expr, ok := strings.Cut(rest, ":")
		if inWorkspace && isDefine && ok {
			defs = append(defs, definition{strings.TrimSpace(name), strings.TrimSpace(expr)})
		}
	}
	roles := map[string][]string{}
	for _, d := range defs {
		if d.expr == "[user]" {
			roles[d.name] = nil
		}
	}
	var relations []string
	for _, d := range defs {
		for _, operand := range strings.Split(d.expr, " or ") {
			if _, isRole := roles[operand]; isRole {
				roles[operand] = append(roles[operand], d.name)
				if !slices.Contains(relations, d.name) {
					relations = append(relations, d.name)
				}
			}
		}
	}
	if len(roles["developer"]) == 0 || len(roles["admin"]) == 0 {
		panic(fmt.Sprintf("%s: no relation names the developer or admin role; the model's shape changed", modelPath))
	}
	return roles, relations
}

// roleModel is OpenFGA's workspace type as role tuples: a subject holds a
// relation on a workspace when any role tuple it has there grants it. cached
// stands in for a positive cache that still answers from tuples that have
// since been revoked (nil: the cache is the store).
type roleModel struct {
	mu          sync.Mutex
	tuples      map[string]map[string]bool // "user:<subject>|workspace:<id>" -> roles
	cached      map[string]map[string]bool
	freshChecks []string // the subjects asked uncached, in order
}

func newRoleModel() *roleModel { return &roleModel{tuples: map[string]map[string]bool{}} }

func (m *roleModel) grant(subject, workspace, role string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := "user:" + subject + "|" + WorkspaceObject(workspace)
	if m.tuples[key] == nil {
		m.tuples[key] = map[string]bool{}
	}
	m.tuples[key][role] = true
}

func (m *roleModel) revoke(subject, workspace, role string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tuples["user:"+subject+"|"+WorkspaceObject(workspace)], role)
}

func holds(roles map[string]bool, relation string) bool {
	for role := range roles {
		if slices.Contains(modelRoleRelations[role], relation) {
			return true
		}
	}
	return false
}

func (m *roleModel) Check(_ context.Context, subject, relation, object string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cached != nil {
		return holds(m.cached[subject+"|"+object], relation), nil
	}
	return holds(m.tuples[subject+"|"+object], relation), nil
}

func (m *roleModel) CheckFresh(_ context.Context, subject, relation, object string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.freshChecks = append(m.freshChecks, subject)
	return holds(m.tuples[subject+"|"+object], relation), nil
}

// keyCreators is a KeyCreatorResolver: a client id in the map is a bex API
// key minted by the mapped subject ("" for one with no stamp); anything else
// is not a key.
type keyCreators struct {
	creators map[string]string
	err      error
}

func (k keyCreators) APIKeyCreator(_ context.Context, clientID string) (string, bool, error) {
	if k.err != nil {
		return "", false, k.err
	}
	creator, ok := k.creators[clientID]
	return creator, ok, nil
}

func keyContext(clientID string) context.Context {
	return WithIdentity(context.Background(), Identity{Subject: clientID, ClientID: clientID, Method: MethodOAuth2})
}

// A key's tuple still says admin because its revoke failed after its
// creator's demotion to Developer (I1): every Admin-only relation is refused
// on every path, fresh and cached, and the Developer relations still pass.
func TestKeyIsRefusedWhatItsDemotedCreatorMayNotDo(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "developer") // demoted
	m.grant("key-a", "tea-a", "admin")        // the revoke that failed
	b := &Base{Authz: m, Workspace: fakeWorkspace{"key-a": "tea-a"}, KeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a"}}}
	ctx := keyContext("key-a")

	for _, rel := range []string{RelCanManage, RelCanManageBilling} {
		if err := b.Authorize(ctx, rel); !errors.Is(err, ErrForbidden) {
			t.Errorf("Authorize(%s) = %v, want ErrForbidden: the creator is a Developer now", rel, err)
		}
		if err := b.AuthorizeFreshOn(ctx, rel, WorkspaceObject("tea-a")); !errors.Is(err, ErrForbidden) {
			t.Errorf("AuthorizeFreshOn(%s) = %v, want ErrForbidden", rel, err)
		}
		if d := b.CanDecision(ctx, rel); d.Allowed() {
			t.Errorf("CanDecision(%s) allowed, want refused on the cached path too", rel)
		}
		if ok, err := b.HoldsFresh(ctx, rel, WorkspaceObject("tea-a")); ok || err != nil {
			t.Errorf("HoldsFresh(%s) = %v, %v, want false, nil", rel, ok, err)
		}
	}
	for _, rel := range modelRoleRelations["developer"] {
		if err := b.Authorize(ctx, rel); err != nil {
			t.Errorf("Authorize(%s) = %v, want allowed: the creator is still a Developer", rel, err)
		}
	}
}

// The ceiling asks about the creator through the same path the key's own
// decision took: uncached before a write, so a creator demoted on another
// replica is seen at once, exactly as the creator's own write would see it.
func TestKeyCeilingChecksTheCreatorAsFreshlyAsTheKey(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "admin")
	m.grant("key-a", "tea-a", "admin")
	b := &Base{Authz: m, Workspace: fakeWorkspace{"key-a": "tea-a"}, KeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a"}}}
	ctx := keyContext("key-a")

	if err := b.Authorize(ctx, RelCanManage); err != nil {
		t.Fatalf("an Admin's key: %v", err)
	}
	if want := []string{"user:key-a", "user:person-a"}; !slices.Equal(m.freshChecks, want) {
		t.Fatalf("uncached checks = %v, want %v", m.freshChecks, want)
	}
	// A positive cache that still remembers the creator as Admin cannot carry
	// the key's write: the creator's tuple is gone from the store.
	m.cached = map[string]map[string]bool{
		"user:person-a|workspace:tea-a": {"admin": true},
		"user:key-a|workspace:tea-a":    {"admin": true},
	}
	m.revoke("person-a", "tea-a", "admin")
	m.grant("person-a", "tea-a", "viewer")
	if err := b.Authorize(ctx, RelCanManage); !errors.Is(err, ErrForbidden) {
		t.Fatalf("write after the creator's demotion = %v, want ErrForbidden", err)
	}
	// A read rides the cache for the creator exactly as it does for the key,
	// and as the creator's own read would (the same staleness, never more).
	if err := b.Authorize(ctx, RelCanView); err != nil {
		t.Fatalf("cached read = %v, want the cached answer the creator would get", err)
	}
}

// I2: a key acts only in the workspace it was minted in. Its creator being an
// Admin of workspace B gives the key nothing there, on any verb.
func TestKeyActsOnlyInItsOwnWorkspace(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "admin")
	m.grant("person-a", "tea-b", "admin")
	m.grant("key-a", "tea-a", "admin")
	b := &Base{Authz: m, Workspace: fakeWorkspace{"key-a": "tea-a"}, KeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a"}}}
	ctx := keyContext("key-a")

	for _, rel := range modelRelations {
		if err := b.AuthorizeOn(ctx, rel, WorkspaceObject("tea-b")); !errors.Is(err, ErrForbidden) {
			t.Errorf("AuthorizeOn(%s, tea-b) = %v, want ErrForbidden", rel, err)
		}
		if ok, _ := b.HoldsFresh(ctx, rel, WorkspaceObject("tea-b")); ok {
			t.Errorf("HoldsFresh(%s, tea-b) = true, want false", rel)
		}
		// Naming the other workspace is refused before any check: the key is
		// no member of it.
		if err := b.Authorize(WithWorkspace(ctx, "tea-b"), rel); !errors.Is(err, ErrForbidden) {
			t.Errorf("Authorize(%s) naming tea-b = %v, want ErrForbidden", rel, err)
		}
		if err := b.Authorize(ctx, rel); err != nil {
			t.Errorf("Authorize(%s) in its own workspace = %v, want allowed", rel, err)
		}
	}
}

// I3: a key minted before the created-by stamp never acts above a Developer,
// whatever tuple it has been given.
func TestUnattributedKeyNeverPassesAnAdminRelation(t *testing.T) {
	m := newRoleModel()
	m.grant("key-old", "tea-a", "admin") // a hand-written grant
	b := &Base{Authz: m, Workspace: fakeWorkspace{"key-old": "tea-a"}, KeyCreators: keyCreators{creators: map[string]string{"key-old": ""}}}
	ctx := keyContext("key-old")

	developer := modelRoleRelations["developer"]
	for _, rel := range RelCanRelations() {
		err := b.AuthorizeOn(ctx, rel, WorkspaceObject("tea-a"))
		switch {
		case slices.Contains(developer, rel) && err != nil:
			t.Errorf("AuthorizeOn(%s) = %v, want the Developer binding it always had", rel, err)
		case !slices.Contains(developer, rel) && !errors.Is(err, ErrForbidden):
			t.Errorf("AuthorizeOn(%s) = %v, want ErrForbidden: a Developer does not hold it", rel, err)
		}
	}
}

// I3's ceiling is exactly what model.fga gives a Developer, so a relation the
// model adds to the Developer reaches a key with no recorded creator too, and
// one it gives only above the Developer never does. can_view_billing (w9/m620)
// and can_view_activity (w9/m621) came after the list and were missing from
// it: such a key was refused its usage, events, deploys and metrics (w22/043).
func TestUnattributedKeyCeilingIsTheModelsDeveloper(t *testing.T) {
	want := slices.Sorted(slices.Values(modelRoleRelations["developer"]))
	if got := slices.Sorted(maps.Keys(unattributedKeyRelations)); !slices.Equal(got, want) {
		t.Fatalf("unattributedKeyRelations = %v, want the Developer's relations in %s: %v", got, modelPath, want)
	}
}

// A creator lookup that cannot answer refuses every key decision as
// unavailable, never as an allow; a client that is not a bex API key is
// decided by its own tuples, as before.
func TestKeyCeilingFailsClosedAndLeavesOtherClientsAlone(t *testing.T) {
	m := newRoleModel()
	m.grant("key-a", "tea-a", "developer")
	m.grant("platform-client", "tea-a", "admin")
	b := &Base{Authz: m, Workspace: fakeWorkspace{"key-a": "tea-a", "platform-client": "tea-a"}, KeyCreators: keyCreators{err: errors.New("hydra down")}}
	if err := b.Authorize(keyContext("key-a"), RelCanView); !errors.Is(err, ErrAuthzUnavailable) {
		t.Fatalf("Hydra down = %v, want ErrAuthzUnavailable", err)
	}
	if _, err := b.HoldsFresh(keyContext("key-a"), RelCanView, WorkspaceObject("tea-a")); !errors.Is(err, ErrAuthzUnavailable) {
		t.Fatalf("HoldsFresh with Hydra down = %v, want ErrAuthzUnavailable", err)
	}

	b.KeyCreators = keyCreators{creators: map[string]string{}}
	if err := b.Authorize(keyContext("platform-client"), RelCanManage); err != nil {
		t.Fatalf("a platform client = %v, want its own tuple to decide", err)
	}
	// A person is never looked up as a key.
	session := WithIdentity(context.Background(), Identity{Subject: "platform-client", Method: MethodSession})
	b.KeyCreators = keyCreators{err: errors.New("must not be asked")}
	if err := b.Authorize(session, RelCanManage); err != nil {
		t.Fatalf("a session = %v, want no key lookup", err)
	}
}

// A key minted by another key (possible only before minting became
// human-only) is held to that key's decision, which is held to its person.
func TestKeyMintedByAKeyIsCappedThroughTheChain(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "viewer")
	m.grant("key-1", "tea-a", "admin")
	m.grant("key-2", "tea-a", "admin")
	b := &Base{Authz: m, Workspace: fakeWorkspace{"key-2": "tea-a"}, KeyCreators: keyCreators{creators: map[string]string{"key-1": "person-a", "key-2": "key-1"}}}
	ctx := keyContext("key-2")
	if err := b.Authorize(ctx, RelCanCreate); !errors.Is(err, ErrForbidden) {
		t.Fatalf("key-2 can_create = %v, want ErrForbidden: its chain ends at a Viewer", err)
	}
	if err := b.Authorize(ctx, RelCanView); err != nil {
		t.Fatalf("key-2 can_view = %v, want allowed", err)
	}
	// A chain longer than any real one fails closed.
	b.KeyCreators = keyCreators{creators: map[string]string{"key-2": "key-1", "key-1": "key-0", "key-0": "key-2"}}
	m.grant("key-0", "tea-a", "admin")
	if err := b.Authorize(ctx, RelCanView); !errors.Is(err, ErrForbidden) {
		t.Fatalf("a cyclic chain = %v, want ErrForbidden", err)
	}
}

// AuthorizeExportClass (webhook create and repoint): the mint-class callers,
// plus a bex API key a person minted. A key with no recorded creator, any
// other machine client and a delegated third-party token stay refused.
func TestAuthorizeExportClassAdmitsOnlyAttributedKeysBeyondTheMintClass(t *testing.T) {
	b := &Base{KeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a", "key-old": ""}}}
	cases := []struct {
		name string
		id   Identity
		want error
	}{
		{"session", Identity{Subject: "person-a", Method: MethodSession}, nil},
		{"attributed key", Identity{Subject: "key-a", ClientID: "key-a", Method: MethodOAuth2}, nil},
		{"key with no creator", Identity{Subject: "key-old", ClientID: "key-old", Method: MethodOAuth2}, ErrForbidden},
		{"other machine client", Identity{Subject: "svc", ClientID: "svc", Method: MethodOAuth2}, ErrForbidden},
		{"delegated third-party token", Identity{Subject: "person-a", ClientID: "third-party", Method: MethodOAuth2, Human: true, CanonicalScopes: "bex.read bex.write"}, ErrForbidden},
	}
	for _, tc := range cases {
		err := b.AuthorizeExportClass(WithIdentity(context.Background(), tc.id))
		if (tc.want == nil) != (err == nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: AuthorizeExportClass = %v, want %v", tc.name, err, tc.want)
		}
		// The mint verbs themselves stay human-only (I4).
		if tc.name == "attributed key" {
			if err := b.AuthorizeMintClass(WithIdentity(context.Background(), tc.id)); !errors.Is(err, ErrAPIKeyRefused) || IsRoleRefusal(err) {
				t.Errorf("AuthorizeMintClass(attributed key) = %v, want ErrAPIKeyRefused", err)
			}
		}
	}
	// A refusal no role would change says what to use instead, under
	// ErrForbidden's own code.
	b.PlatformClients = platformClients{}
	for name, tc := range map[string]struct {
		id   Identity
		says string
	}{
		"connected app":       {cases[4].id, "use the bex dashboard or CLI"},
		"key with no creator": {cases[2].id, "create a new API key"},
	} {
		err := b.AuthorizeExportClass(WithIdentity(context.Background(), tc.id))
		var coded *CodedError
		if !errors.As(err, &coded) || coded.Code != "FORBIDDEN" || !strings.Contains(err.Error(), tc.says) || IsRoleRefusal(err) {
			t.Errorf("%s = %v, want a FORBIDDEN that says %q", name, err, tc.says)
		}
	}
	// Only an API key is told what API keys cannot do: another credential
	// that is no person's keeps the bare refusal.
	ssh := WithIdentity(context.Background(), Identity{Subject: "person-a", Method: MethodSSH})
	if err := b.AuthorizeMintClass(ssh); !errors.Is(err, ErrForbidden) || errors.Is(err, ErrAPIKeyRefused) {
		t.Errorf("AuthorizeMintClass(SSH key) = %v, want the bare ErrForbidden", err)
	}
	b.KeyCreators = keyCreators{err: errors.New("hydra down")}
	if err := b.AuthorizeExportClass(keyContext("key-a")); !errors.Is(err, ErrAuthzUnavailable) {
		t.Errorf("Hydra down = %v, want ErrAuthzUnavailable", err)
	}
	// With no resolver nothing can attribute a key, so none passes.
	b.KeyCreators = nil
	if err := b.AuthorizeExportClass(keyContext("key-a")); !errors.Is(err, ErrForbidden) {
		t.Errorf("no resolver = %v, want ErrForbidden", err)
	}
}

// The property of I1 and I2 over random histories: whatever sequence of role
// changes, failed or partial tuple writes and re-seats happens, a key's
// allowed relations on every workspace are a subset of its creator's at that
// moment, and empty outside the workspace it was minted in. I3 rides along:
// the unattributed key never holds more than a Developer. Every creator
// starts at any of the five roles, each key seated at its creator's, since
// every member mints keys (w9/m514, I9).
func TestKeyNeverExceedsItsCreatorOverRandomHistories(t *testing.T) {
	roles := []string{"admin", "developer", "contributor", "viewer", "billing"}
	workspaces := []string{"tea-a", "tea-b"}
	rng := rand.New(rand.NewPCG(481, 1))
	started := map[string]bool{}
	for history := range 500 {
		m := newRoleModel()
		creators := keyCreators{creators: map[string]string{"key-a1": "person-a", "key-a2": "person-a", "key-b": "person-b", "key-old": ""}}
		home := map[string]string{"key-a1": "tea-a", "key-a2": "tea-a", "key-b": "tea-a", "key-old": "tea-a"}
		b := &Base{Authz: m, Workspace: fakeWorkspace(home), KeyCreators: creators}
		roleA, roleB := roles[rng.IntN(len(roles))], roles[rng.IntN(len(roles))]
		started[roleA], started[roleB] = true, true
		m.grant("person-a", "tea-a", roleA)
		m.grant("person-a", "tea-b", roles[rng.IntN(len(roles))])
		m.grant("person-b", "tea-a", roleB)
		// Mint seats each key at its creator's role (store.BindClientForCreator).
		m.grant("key-a1", "tea-a", roleA)
		m.grant("key-a2", "tea-a", roleA)
		m.grant("key-b", "tea-a", roleB)
		m.grant("key-old", "tea-a", roles[rng.IntN(len(roles))])
		for step := range 30 {
			subject := []string{"person-a", "person-b", "key-a1", "key-a2", "key-b"}[rng.IntN(5)]
			workspace := workspaces[rng.IntN(2)]
			role := roles[rng.IntN(len(roles))]
			switch rng.IntN(4) {
			case 0: // a grant that landed (a re-seat, or a stale write)
				m.grant(subject, workspace, role)
			case 1: // a revoke that landed
				m.revoke(subject, workspace, role)
			case 2: // a role change: the person's tuple moves, their keys' may not
				for _, r := range roles {
					m.revoke(subject, workspace, r)
				}
				m.grant(subject, workspace, role)
			case 3: // nothing: a write that failed
			}
			for key, creator := range creators.creators {
				for _, ws := range workspaces {
					for _, rel := range modelRelations {
						ctx := keyContext(key)
						keyAllowed := b.AuthorizeOn(ctx, rel, WorkspaceObject(ws)) == nil
						if !keyAllowed {
							continue
						}
						switch {
						case ws != home[key]:
							t.Fatalf("history %d step %d: %s allowed %s in %s, outside its workspace %s", history, step, key, rel, ws, home[key])
						case creator == "" && !slices.Contains(modelRoleRelations["developer"], rel):
							t.Fatalf("history %d step %d: unattributed %s allowed %s", history, step, key, rel)
						case creator != "":
							person := WithIdentity(context.Background(), Identity{Subject: creator, Method: MethodSession})
							if b.AuthorizeOn(person, rel, WorkspaceObject(ws)) != nil {
								t.Fatalf("history %d step %d: %s allowed %s in %s, which its creator %s is not (tuples %v)",
									history, step, key, rel, ws, creator, describe(m))
							}
						}
					}
				}
			}
		}
	}
	for _, role := range roles {
		if !started[role] {
			t.Errorf("no history started a creator as %s", role)
		}
	}
}

func describe(m *roleModel) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for key, roles := range m.tuples {
		for role := range roles {
			out = append(out, key+"="+role)
		}
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

// ActingSubject names the person behind a request for a deploy or a cancel
// (w1/m805): a key's recorded creator; everyone else, and a key nothing can
// attribute, is their own subject. A lookup that fails never fails the write.
// KeyCreatorSubjects is ActingSubject for stored subjects (w37/m948): each
// attributed key maps to its creator, once per distinct subject; a person, an
// unstamped key and an unknown client are absent; and the first failure ends
// the walk, so an outage costs one lookup however many keys a page names.
func TestKeyCreatorSubjectsNamesEachAttributedKeyOnce(t *testing.T) {
	asked := map[string]int{}
	keys := countingKeyCreators{keyCreators{creators: map[string]string{"key-a": "person-a", "key-b": "person-b", "key-old": ""}}, asked}
	got := KeyCreatorSubjects(context.Background(), keys, []string{"key-a", "person-a", "key-old", "", "key-a", "platform-client", "key-b"})
	if want := map[string]string{"key-a": "person-a", "key-b": "person-b"}; !maps.Equal(got, want) {
		t.Errorf("KeyCreatorSubjects = %v, want %v", got, want)
	}
	if asked["key-a"] != 1 || asked[""] != 0 || len(asked) != 5 {
		t.Errorf("lookups = %v, want each non-empty subject once", asked)
	}

	failed := map[string]int{}
	down := countingKeyCreators{keyCreators{err: errors.New("hydra down")}, failed}
	if got := KeyCreatorSubjects(context.Background(), down, []string{"key-a", "key-b"}); len(got) != 0 || len(failed) != 1 {
		t.Errorf("an outage = %v after %v lookups, want nothing after one", got, failed)
	}
	if got := KeyCreatorSubjects(context.Background(), nil, []string{"key-a"}); len(got) != 0 {
		t.Errorf("no resolver = %v, want nothing", got)
	}
}

type countingKeyCreators struct {
	keyCreators
	asked map[string]int
}

func (k countingKeyCreators) APIKeyCreator(ctx context.Context, clientID string) (string, bool, error) {
	k.asked[clientID]++
	return k.keyCreators.APIKeyCreator(ctx, clientID)
}

func TestActingSubjectNamesAnAttributedKeysCreator(t *testing.T) {
	keys := keyCreators{creators: map[string]string{"key-a": "person-a", "key-old": "", "key-minted-by-key": "key-a"}}
	cases := []struct {
		name string
		ctx  context.Context
		keys KeyCreatorResolver
		want string
	}{
		{"no identity", context.Background(), keys, ""},
		{"session", WithIdentity(context.Background(), Identity{Subject: "person-b", Method: MethodSession}), keyCreators{err: errors.New("must not be asked")}, "person-b"},
		{"delegated token", WithIdentity(context.Background(), Identity{Subject: "person-b", ClientID: "cli", Method: MethodOAuth2, Human: true}), keyCreators{err: errors.New("must not be asked")}, "person-b"},
		{"attributed key", keyContext("key-a"), keys, "person-a"},
		{"key with no recorded creator", keyContext("key-old"), keys, "key-old"},
		// The creator is recorded as it is; a key's client is never a person.
		{"key a key minted", keyContext("key-minted-by-key"), keys, "key-a"},
		{"operator client", keyContext("platform-client"), keys, "platform-client"},
		{"failed lookup", keyContext("key-a"), keyCreators{err: errors.New("hydra down")}, "key-a"},
		{"no resolver", keyContext("key-a"), nil, "key-a"},
	}
	for _, tc := range cases {
		if got := ActingSubject(tc.ctx, tc.keys); got != tc.want {
			t.Errorf("%s: ActingSubject = %q, want %q", tc.name, got, tc.want)
		}
		if got := (&Base{KeyCreators: tc.keys}).ActingSubject(tc.ctx); got != tc.want {
			t.Errorf("%s: Base.ActingSubject = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// RefuseConnectedApp (the billing reads) refuses an app a person connected
// over OAuth, in the class gates' words, and nobody else: a key with no
// recorded creator, which the export class refuses, and a client bex
// provisioned that holds only bex.read still read. It asks the registry, not
// the token's flag, and fails closed when the registry cannot say whose a
// client is.
func TestRefuseConnectedAppRefusesOnlyAConnectedApp(t *testing.T) {
	person := func(clientID string, scopes ...string) Identity {
		return Identity{Subject: "person-a", Method: MethodOAuth2, Human: true, ClientID: clientID, CanonicalScopes: strings.Join(scopes, " ")}
	}
	as := func(id Identity) context.Context { return WithIdentity(context.Background(), id) }
	b := &Base{PlatformClients: platformClients{"bex-cli": true}}
	for name, ctx := range map[string]context.Context{
		"session":                as(Identity{Subject: "person-a", Method: MethodSession}),
		"bex CLI with bex.read":  as(person("bex-cli", ScopeRead)),
		"key with no creator":    as(Identity{Subject: "key-old", ClientID: "key-old", Method: MethodOAuth2}),
		"other machine client":   as(Identity{Subject: "svc", ClientID: "svc", Method: MethodOAuth2}),
		"SSH key of a person":    as(Identity{Subject: "person-a", Method: MethodSSH}),
		"bex CLI, every scope":   as(person("bex-cli", ScopeRead, ScopeWrite, ScopeSensitive)),
		"no identity on context": context.Background(),
	} {
		if err := b.RefuseConnectedApp(ctx); err != nil {
			t.Errorf("%s = %v, want it to read", name, err)
		}
	}

	app := person("claude", ScopeRead, ScopeWrite, ScopeSensitive)
	flagged := app
	flagged.PlatformClient = true
	for name, id := range map[string]Identity{"connected app": app, "connected app the token calls bex's": flagged} {
		err := b.RefuseConnectedApp(as(id))
		var coded *CodedError
		if !errors.As(err, &coded) || coded.Code != "FORBIDDEN" || !strings.Contains(err.Error(), "use the bex dashboard or CLI") || IsRoleRefusal(err) {
			t.Errorf("%s = %v, want the class gates' FORBIDDEN that names the dashboard", name, err)
		}
	}

	b.PlatformClients = failingPlatformClients{}
	if err := b.RefuseConnectedApp(as(person("bex-cli", ScopeRead))); !errors.Is(err, ErrAuthzUnavailable) {
		t.Errorf("registry down = %v, want ErrAuthzUnavailable", err)
	}
	b.PlatformClients = nil
	if err := b.RefuseConnectedApp(as(person("bex-cli", ScopeRead))); !errors.Is(err, ErrForbidden) {
		t.Errorf("no registry = %v, want ErrForbidden", err)
	}
	if err := (*Base)(nil).RefuseConnectedApp(as(app)); !errors.Is(err, ErrForbidden) {
		t.Errorf("no Base = %v, want ErrForbidden", err)
	}
}

// failingPlatformClients is a registry that cannot answer.
type failingPlatformClients struct{}

func (failingPlatformClients) IsPlatformClient(context.Context, string) (bool, error) {
	return false, errors.New("registry unreadable")
}

func (f failingPlatformClients) IsPlatformClientFresh(ctx context.Context, clientID string) (bool, error) {
	return f.IsPlatformClient(ctx, clientID)
}

// platformClients is the operator's registry: a client id in it is bex's own.
type platformClients map[string]bool

func (p platformClients) IsPlatformClient(_ context.Context, clientID string) (bool, error) {
	return p[clientID], nil
}

func (p platformClients) IsPlatformClientFresh(ctx context.Context, clientID string) (bool, error) {
	return p.IsPlatformClient(ctx, clientID)
}

// A stream a key opened is held to its creator as the key's requests are,
// whichever ticket or token carries it: a tuple that outlived the creator's
// demotion gives it nothing more.
func TestAStreamAKeyOpenedIsCappedAtItsCreator(t *testing.T) {
	m := newRoleModel()
	m.grant("person-a", "tea-a", "viewer")    // demoted
	m.grant("key-a", "tea-a", "developer")    // the re-seat that lags
	m.grant("person-b", "tea-a", "developer") // still a Developer
	m.grant("key-b", "tea-a", "developer")
	m.grant("key-b", "tea-b", "developer") // a stray tuple
	m.grant("key-old", "tea-a", "admin")
	m.grant("person-b", "tea-b", "developer")
	b := &Base{
		Authz:             m,
		Workspace:         fakeWorkspace{"key-a": "tea-a", "key-b": "tea-a", "key-old": "tea-a", "person-b": "tea-a"},
		KeyCreators:       keyCreators{err: errors.New("the key registry must not be asked about a stream")},
		StreamKeyCreators: keyCreators{creators: map[string]string{"key-a": "person-a", "key-b": "person-b", "key-old": ""}},
	}
	for _, method := range []string{MethodSSH, MethodShell, MethodAgentAttach, MethodSandboxExec, MethodSandboxConnect, MethodSandboxFileConnect} {
		for _, tc := range []struct {
			subject, relation, workspace string
			allowed                      bool
		}{
			{"key-a", RelCanViewSensitive, "tea-a", false},
			{"key-a", RelCanCreate, "tea-a", false},
			{"key-a", RelCanView, "tea-a", true},
			{"key-b", RelCanViewSensitive, "tea-a", true},
			{"key-b", RelCanViewSensitive, "tea-b", false}, // not its workspace
			{"key-old", RelCanViewSensitive, "tea-a", true},
			{"key-old", RelCanManage, "tea-a", false},
			// A person works in each of their workspaces, not only the first.
			{"person-b", RelCanViewSensitive, "tea-a", true},
			{"person-b", RelCanViewSensitive, "tea-b", true},
		} {
			ctx := WithIdentity(context.Background(), Identity{Subject: tc.subject, Method: method})
			for name, authorize := range map[string]func(context.Context, string, string) error{"cached": b.checkAuthz, "fresh": b.AuthorizeFreshOn} {
				err := authorize(ctx, tc.relation, WorkspaceObject(tc.workspace))
				if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, ErrForbidden) {
					t.Errorf("%s %s: %s on %s = %v, want allowed %v", method, name, tc.subject+" "+tc.relation, tc.workspace, err, tc.allowed)
				}
			}
		}
	}

	b.StreamKeyCreators = keyCreators{err: errors.New("store down")}
	ctx := WithIdentity(context.Background(), Identity{Subject: "key-b", Method: MethodShell})
	if err := b.AuthorizeFreshOn(ctx, RelCanViewSensitive, WorkspaceObject("tea-a")); !errors.Is(err, ErrAuthzUnavailable) {
		t.Fatalf("a creator that cannot be read = %v, want ErrAuthzUnavailable", err)
	}
}
