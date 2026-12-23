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

package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakekeys"
)

// walkArgument is the string a keyWalk call names everything by, as
// gqlSampleLiteral and sampleSchemaValue do.
const walkArgument = "x"

// keyWalk calls any operation by its scope-matrix name, with placeholder
// arguments its schema accepts, as an API key.
type keyWalk struct {
	srv          *Server
	tools        map[string]map[string]any // each MCP tool's required arguments
	descriptions map[string]string         // each MCP tool's description
}

func newKeyWalk(t *testing.T) (*keyWalk, *grantStore) {
	t.Helper()
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	srv := NewServer(&core.Base{
		Client: fakeClient(sampleApp("web")), Namespace: "default",
		Workspace: coretest.Workspaces{"tea-a", walkArgument}, KeyGrants: grants,
	}, Deps{
		ObjectAccessKeys: objectstorage.NewAccessKeys(fakekeys.NewRepo(), fakekeys.NewKV()),
		APIKeys:          newFakeKeyStore(), NotificationsStore: &ownerPolicyStore{},
	})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	w := &keyWalk{srv: srv, tools: map[string]map[string]any{}, descriptions: map[string]string{}}
	listed, err := mcpSession(t, srv).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range listed.Tools {
		encoded, _ := json.Marshal(tool.InputSchema)
		var in map[string]any
		_ = json.Unmarshal(encoded, &in)
		w.tools[tool.Name] = schemaArgVariants(in)[0]
		w.descriptions[tool.Name] = tool.Description
	}
	return w, grants
}

// keyAnswer is what a call read: the zero value when it was no error.
type keyAnswer struct {
	code, message string
	required      []string // the permissions the refusal says are needed
}

func (a keyAnswer) isError() bool { return a.code != "" || a.message != "" }

func (a keyAnswer) refusedEveryKey() bool {
	return a.code == "FORBIDDEN" && a.message == core.ErrAPIKeyRefused.Error() && len(a.required) == 0
}

// call runs op as key and returns what it read.
func (w *keyWalk) call(t *testing.T, key core.Identity, op string) keyAnswer {
	t.Helper()
	surface, name, _ := strings.Cut(op, " ")
	switch surface {
	case "REST":
		method, path := splitPattern(name)
		body := "{}"
		if method == http.MethodGet {
			body = ""
		}
		_, out := restAs(t, w.srv, key, method, fillWildcards(path, walkArgument), body)
		code, _ := out["code"].(string)
		message, _ := out["message"].(string)
		return keyAnswer{code, message, restRequiredGrants(out)}
	case "GQL":
		root, field, _ := strings.Cut(name, ".")
		kind, fields := "query", w.srv.schema.QueryType().Fields()
		if root == "Mutation" {
			kind, fields = "mutation", w.srv.schema.MutationType().Fields()
		}
		out := graphqlDo(t, w.srv, key, gqlOperation(kind, field, fields[field]))
		return keyAnswer{graphqlCode(out), graphqlMessage(out), graphqlRequiredGrants(out)}
	case "MCP":
		res := mcpCall(t, w.srv, key, name, w.tools[name])
		if !res.IsError {
			return keyAnswer{}
		}
		code, message, coded := strings.Cut(mcpText(res), ": ")
		if !coded {
			code, message = "", code
		}
		return keyAnswer{code: code, message: message}
	}
	t.Fatalf("%s names no surface", op)
	return keyAnswer{}
}

// w34-routine/555: every operation no permission covers is called as a scoped
// key and as one with All. Where the mint gate refuses both, both read the one
// sentence that says no API key may; a scoped key is told to create a key with
// All only where such a key gets an answer (allKeyOps); and no refusal sends
// the internal marker "-" as a permission.
func TestNoKeyIsSentToAnAllKeyThatIsRefusedToo(t *testing.T) {
	w, grants := newKeyWalk(t)
	scoped, all := keyOf("key-scoped"), keyOf("key-all")
	grants.set(scoped.Subject, grantOf("services:read"))
	grants.set(all.Subject, core.AllKeyGrant())
	gated := classGateCensusOps(classGateCensus) // a KeyNoGrant operation's gate is the mint one (censusKeyProblems)

	mintOps := 0
	for _, op := range slices.Sorted(maps.Keys(keyPermissionOps)) {
		if !slices.Contains(keyPermissionOps[op], core.KeyNoGrant) {
			continue
		}
		if classifiedOps[op] == core.OpClassMint {
			mintOps++
		}
		asScoped, asAll := w.call(t, scoped, op), w.call(t, all, op)
		if slices.Contains(asScoped.required, string(core.KeyNoGrant)) {
			t.Errorf("%s sends a scoped key the internal marker: %v", op, asScoped.required)
		}
		if allKeyOps[op] {
			if asScoped.code != core.KeyPermissionDeniedCode || !strings.Contains(asScoped.message, "create a key with All") {
				t.Errorf("%s as a scoped key = %+v, want %s saying to create a key with All", op, asScoped, core.KeyPermissionDeniedCode)
			}
			if asAll.isError() {
				t.Errorf("allKeyOps lists %s, which refuses a key with All: %+v", op, asAll)
			}
			continue
		}
		if !asScoped.refusedEveryKey() {
			t.Errorf("%s as a scoped key = %+v, want %q", op, asScoped, core.ErrAPIKeyRefused)
		}
		if gated[op] && !asAll.refusedEveryKey() {
			t.Errorf("%s as a key with All = %+v, want %q", op, asAll, core.ErrAPIKeyRefused)
		}
		if !asAll.isError() {
			t.Errorf("%s answers a key with All: list it in allKeyOps", op)
		}
	}
	if mintOps < 71 {
		t.Errorf("walked %d mint operations no permission covers, want at least the 71 of w34-routine/555", mintOps)
	}
	for op := range allKeyOps {
		if !slices.Contains(keyPermissionOps[op], core.KeyNoGrant) {
			t.Errorf("allKeyOps lists %s, which is not a KeyNoGrant operation", op)
		}
	}
}

// A tool no API key may call says so in its description, so an agent holding
// a key does not try it (w34-routine/555), and no other tool does.
func TestMCPToolsNoKeyMayCallSaySo(t *testing.T) {
	w, _ := newKeyWalk(t)
	const note = "API keys cannot call this tool."
	own := map[string]string{
		// A key with All revokes itself, and lists its organizations: none.
		"revoke_api_key":     "An API key with All permissions revokes only itself; a key with chosen permissions and a connected app revoke none.",
		"list_organizations": "An API key belongs to none.",
	}
	for name, description := range w.descriptions {
		want, special := own[name]
		if !special {
			want = note
		}
		if refuses := refusesEveryKey("MCP " + name); refuses != strings.Contains(description, want) {
			t.Errorf("%s refuses every key: %v, but its description reads %q", name, refuses, description)
		}
	}
}
