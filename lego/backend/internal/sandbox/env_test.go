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

package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// withTLSEnv is the environment a create sends OpenSandbox for env: Render's
// TLS variables, which every sandbox gets (TestBrokerConfigInjectMatrix), and
// env over them.
func withTLSEnv(env map[string]string) map[string]string {
	merged := tlsEnv(false)
	maps.Copy(merged, env)
	return merged
}

// w32/m297: Render's create-time env reaches the sandbox and no response
// carries a value back, even when OpenSandbox echoes it.
func TestCreateInjectsEnvAndNeverEchoesIt(t *testing.T) {
	const secret = "s3cr3t-value"
	var got createRequest
	svc := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode create body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"id":"os-1","status":{"state":"Running"},"env":{"API_KEY":%q}}`, secret)
	})
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	body := fmt.Sprintf(`{"plan":"starter","template":"node","env":{"API_KEY":%q,"lower.case-name":"x","EMPTY":""}}`, secret)
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(body)).WithContext(callerCtx()))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d: %s", rec.Code, rec.Body.String())
	}
	if want := withTLSEnv(map[string]string{"API_KEY": secret, "lower.case-name": "x", "EMPTY": ""}); !maps.Equal(got.Env, want) {
		t.Errorf("OpenSandbox env = %v, want %v", got.Env, want)
	}
	if strings.Contains(rec.Body.String(), secret) || strings.Contains(rec.Body.String(), `"env"`) {
		t.Errorf("create response carries the env: %s", rec.Body.String())
	}
}

// w22/m1088: Render reserves no env name, so every name bex once refused
// (the BEX_, EXECD_ and OPENSANDBOX_ prefixes, and the names OpenSandbox's
// server and start used to drop, hide or run) reaches the OpenSandbox create
// unchanged on REST, GraphQL and MCP, beside an ordinary one.
func TestPlatformEnvNamesAgreeAcrossRESTGraphQLAndMCP(t *testing.T) {
	accepted := map[string]string{
		"OTHER":                   "1",
		"BEX_AGENT_MODEL_API_KEY": "k",
		"BEX_X":                   "1",
		"EXECD":                   "/bin/false",
		"EXECD_ENVS":              "/root/marker",
		"EXECD_TOKEN":             "t",
		"OPENSANDBOX_X":           "o",
		"OPENSANDBOX_EGRESS_MODE": "dns",
		"OPENSANDBOX_EGRESS_FOO":  "f",
		"OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT": "1",
		"BOOTSTRAP_CMD":   "exit 1",
		"BOOTSTRAP_SHELL": "/bin/false",
	}

	svc, got := recordingUpstream(t)
	for surface, create := range envCreates(t, svc, callerCtx()) {
		*got = createRequest{}
		if refusal := create(accepted); refusal != "" {
			t.Errorf("%s refused %v: %s", surface, slices.Sorted(maps.Keys(accepted)), refusal)
		} else if want := withTLSEnv(accepted); !maps.Equal(got.Env, want) {
			t.Errorf("%s: OpenSandbox env = %v, want %v", surface, got.Env, want)
		}
	}
}

// envCreates is a create with an env on each surface, as the caller ctx names.
// Each returns the refusal it reads, or nothing for a sandbox.
func envCreates(t *testing.T, svc *Service, ctx context.Context) map[string]func(env map[string]string) (refusal string) {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := newGQLDriver(t, svc).schema
	client := mcpClientAs(t, svc, ctx)
	return map[string]func(env map[string]string) string{
		"REST": func(env map[string]string) string {
			body, _ := json.Marshal(map[string]any{"template": "node", "env": env})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(string(body))).WithContext(ctx))
			if rec.Code == http.StatusCreated {
				return ""
			}
			return fmt.Sprintf("%d %s", rec.Code, rec.Body)
		},
		"GraphQL": func(env map[string]string) string {
			var pairs []string
			for k, v := range env {
				pairs = append(pairs, fmt.Sprintf(`{key: %q, value: %q}`, k, v))
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
				RequestString: `mutation { createSandbox(template: "node", env: [` + strings.Join(pairs, ", ") + `]) { id } }`})
			if len(res.Errors) == 0 {
				return ""
			}
			return fmt.Sprintf("%v %v", res.Errors[0].Extensions["code"], res.Errors[0].Message)
		},
		"MCP": func(env map[string]string) string {
			res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "spawn_sandbox", Arguments: map[string]any{"template": "node", "env": env}})
			if err != nil {
				t.Fatal(err)
			}
			if !res.IsError {
				return ""
			}
			return res.Content[0].(*mcp.TextContent).Text
		},
	}
}

// classCaller is a caller acting for id-a, and what the export class tells it:
// nothing when it admits it.
type classCaller struct {
	who     string
	ctx     context.Context
	refusal string
}

// oauthToken is id-a's own token from client.
func oauthToken(client string, scopes ...string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject: "id-a", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: strings.Join(scopes, " "),
	})
}

// connectedApp is id-a's token from an app they connected with OAuth.
func connectedApp(scopes ...string) context.Context { return oauthToken("claude", scopes...) }

// exportClassCallers wires svc with the registries the export class reads and
// returns a caller of each kind.
func exportClassCallers(svc *Service, workspace string) []classCaller {
	svc.Base.Workspace = fakeWorkspace{"id-a": workspace, "key-a": workspace, "key-orphan": workspace}
	svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	svc.Base.KeyCreators = coretest.KeyCreators{"key-a": "id-a", "key-orphan": ""}
	key := func(id string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}
	const connected = "apps connected with OAuth cannot do this"
	return []classCaller{
		{"session", callerCtx(), ""},
		{"key", key("key-a"), ""},
		{"cli", oauthToken("bex-cli", core.ScopeRead, core.ScopeWrite), ""},
		{"a connected app with every scope", connectedApp(core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents), connected},
		{"a connected app with bex.write alone", connectedApp(core.ScopeWrite), connected},
		{"a key with no recorded creator", key("key-orphan"), "no recorded creator"},
	}
}

// A sandbox starts through its image's own shell, so the options that shell
// starts with take the export class, as the image does (ADR012 §7): a session,
// the bex CLI and an attributed key set them on every surface. Everybody else
// who may create a sandbox is refused that one variable, told which, and sets
// any other.
func TestAShellsOptionsTakeTheExportClass(t *testing.T) {
	svc, got := recordingUpstream(t)
	options := map[string]string{"SHELLOPTS": "errexit", "OTHER": "1"}
	others := map[string]string{"shellopts": "errexit", "BASHOPTS": "extglob", "BASH_ENV": "/etc/profile", "PS4": "> ", "OTHER": "1"}
	for _, caller := range exportClassCallers(svc, "tea-a") {
		for surface, create := range envCreates(t, svc, caller.ctx) {
			admitted := func(env map[string]string) {
				t.Helper()
				*got = createRequest{}
				if refusal := create(env); refusal != "" || !maps.Equal(got.Env, withTLSEnv(env)) {
					t.Errorf("%s on %s: refusal %q, OpenSandbox env = %v; want %v", caller.who, surface, refusal, got.Env, withTLSEnv(env))
				}
			}
			admitted(others)
			if caller.refusal == "" {
				admitted(options)
				continue
			}
			*got = createRequest{}
			refusal := create(options)
			if !strings.Contains(refusal, caller.refusal) || !strings.Contains(refusal, "SHELLOPTS") {
				t.Errorf("%s on %s = %q, want a refusal naming SHELLOPTS and saying %q", caller.who, surface, refusal, caller.refusal)
			}
			// graphql-go reads a code off an unwrapped error only; the server
			// adds it (sanitizeGraphQLErrors).
			if surface != "GraphQL" && !strings.Contains(refusal, "FORBIDDEN") {
				t.Errorf("%s on %s = %q, want FORBIDDEN", caller.who, surface, refusal)
			}
			if got.Env != nil {
				t.Errorf("%s on %s: a refused create reached OpenSandbox with %v", caller.who, surface, got.Env)
			}
		}
	}
}

func TestValidateSandboxEnv(t *testing.T) {
	many := func(n int) map[string]string {
		env := make(map[string]string, n)
		for i := range n {
			env[fmt.Sprintf("V%d", i)] = "1"
		}
		return env
	}
	// spread fills total bytes across names and values in entries well under
	// execve's per-entry limit.
	spread := func(total int) map[string]string {
		env := map[string]string{}
		for i := 0; total > 0; i++ {
			name := fmt.Sprintf("V%02d", i)
			n := min(total-len(name), 100_000)
			env[name] = strings.Repeat("a", n)
			total -= len(name) + n
		}
		return env
	}
	for _, tc := range []struct {
		name    string
		env     map[string]string
		wantErr string // a substring of the message; empty means accepted
	}{
		{"none", nil, ""},
		{"empty map (the SDK sends env:{} for env={})", map[string]string{}, ""},
		{"Render's 100 variables", many(100), ""},
		{"101 variables", many(101), "at most 100"},
		{"256 KB across names and values", spread(256 * 1024), ""},
		{"one byte over 256 KB", spread(256*1024 + 1), "the limit is 262144"},
		{"empty name", map[string]string{"": "1"}, "invalid environment variable name"},
		{"equals sign", map[string]string{"A=B": "1"}, "invalid environment variable name"},
		{"dotted name, as Render's templates use", map[string]string{"discovery.type": "single-node"}, ""},
		{"NUL in a value", map[string]string{"BIN": "a\x00b"}, "NUL byte"},
		{"one entry over execve's limit", map[string]string{"HUGE": strings.Repeat("a", 131072)}, "too large"},
		// Render reserves no name (w22/m1088): neither does bex, including
		// the names OpenSandbox's server and start once acted on.
		{"bex's prefix", map[string]string{"BEX_AGENT_MODEL_API_KEY": "x"}, ""},
		{"bex's prefix, lower case", map[string]string{"bex_x": "x"}, ""},
		{"an exec daemon name", map[string]string{"EXECD_TOKEN": "x"}, ""},
		{"OpenSandbox's prefix", map[string]string{"OPENSANDBOX_X": "x"}, ""},
		{"the runtime's EXECD", map[string]string{"EXECD": "/bin/false"}, ""},
		{"bootstrap.sh's env file", map[string]string{"EXECD_ENVS": "/root/marker"}, ""},
		{"bootstrap.sh's command and shell", map[string]string{"BOOTSTRAP_CMD": "exit 1", "BOOTSTRAP_SHELL": "/bin/false"}, ""},
		{"an egress sidecar name", map[string]string{"OPENSANDBOX_EGRESS_MODE": "dns"}, ""},
		{"an unknown egress name", map[string]string{"OPENSANDBOX_EGRESS_FOO": "x"}, ""},
		{"the transparent-proxy wait", map[string]string{"OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT": "1"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSandboxEnv(tc.env)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want one naming %q", err, tc.wantErr)
			}
			if !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("err = %v is not a 400", err)
			}
			for _, v := range tc.env {
				if len(v) > 1 && strings.Contains(err.Error(), v) {
					t.Errorf("refusal leaks a value: %v", err)
				}
			}
		})
	}
}

// GraphQL's `[{key, value}]` form adds two refusals of its own: a generated
// value and a repeated key. Each names the entry by its index.
func TestGraphQLEnvArgs(t *testing.T) {
	env, err := envFromArgs([]any{
		map[string]any{"key": "A", "value": "1"},
		map[string]any{"key": "B"},
	})
	if err != nil || env["A"] != "1" || env["B"] != "" || len(env) != 2 {
		t.Fatalf("env = %v, %v", env, err)
	}
	if env, err := envFromArgs(nil); env != nil || err != nil {
		t.Fatalf("omitted env = %v, %v", env, err)
	}
	for name, tc := range map[string]struct {
		raw   []any
		entry string
	}{
		"generateValue": {[]any{map[string]any{"key": "A", "generateValue": true}}, "env[0]"},
		"repeated key":  {[]any{map[string]any{"key": "A", "value": "1"}, map[string]any{"key": "A", "value": "2"}}, "env[1]"},
	} {
		if _, err := envFromArgs(tc.raw); err == nil || !strings.Contains(err.Error(), tc.entry) {
			t.Errorf("%s: err = %v, want a refusal naming %s", name, err, tc.entry)
		}
	}
}

// w32/019: a template's own environment (the base template's HOME, Render's
// /home/render) reaches the sandbox under the caller's env, and a caller's
// variable of the same name wins.
func TestCreateMergesTheTemplateEnvUnderTheCallers(t *testing.T) {
	var got createRequest
	svc := stubServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode create body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"os-1","status":{"state":"Running"}}`))
	})
	tmpl := svc.Templates["node"]
	tmpl.Env = map[string]string{"HOME": "/home/render", "LANG": "C.UTF-8"}
	svc.Templates["node"] = tmpl
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for body, want := range map[string]map[string]string{
		`{"template":"node"}`:                               {"HOME": "/home/render", "LANG": "C.UTF-8"},
		`{"template":"node","env":{"HOME":"/srv","X":"1"}}`: {"HOME": "/srv", "LANG": "C.UTF-8", "X": "1"},
	} {
		got = createRequest{}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(body)).WithContext(callerCtx()))
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s = %d: %s", body, rec.Code, rec.Body.String())
		}
		if want := withTLSEnv(want); !maps.Equal(got.Env, want) {
			t.Errorf("create %s: OpenSandbox env = %v, want %v", body, got.Env, want)
		}
	}
	if svc.Templates["node"].Env["X"] != "" {
		t.Error("a caller's env leaked into the shared template")
	}
}

// createSandbox authorizes before it judges env: a caller with no access reads
// FORBIDDEN, with one denied audit row, and an authorized one keeps the 400
// (w34-routine/204).
func TestGraphQLCreateSandboxAuthorizesBeforeJudgingEnv(t *testing.T) {
	create := func(t *testing.T, svc *Service, env string) string {
		t.Helper()
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
			RequestString: `mutation { createSandbox(ownerId: "tea-a", env: [` + env + `]) { id } }`})
		if len(res.Errors) != 1 {
			t.Fatalf("createSandbox(%s) = %v, %v; want one error", env, res.Data, res.Errors)
		}
		return res.Errors[0].Message
	}
	for env, want := range map[string]string{
		`{key: "A", generateValue: true}`:                "generateValue is not supported for sandboxes",
		`{key: "A", value: "1"}, {key: "A", value: "2"}`: "is given more than once",
	} {
		denied := groupLimitService()
		rows := &executionAuditRows{}
		denied.Authz, denied.Audit = denyAll{}, rows
		if got := create(t, denied, env); !strings.Contains(strings.ToLower(got), "forbidden") || strings.Contains(got, want) {
			t.Errorf("unauthorized env [%s] => %q, want forbidden", env, got)
		}
		if len(rows.events) != 1 || rows.events[0].Verb != "sandbox.Create" || rows.events[0].Outcome != core.AuditDenied {
			t.Errorf("unauthorized env [%s] recorded %+v, want one denied sandbox.Create", env, rows.events)
		}
		if got := create(t, groupLimitService(), env); !strings.Contains(got, want) {
			t.Errorf("authorized env [%s] => %q, want %q", env, got, want)
		}
	}
}
