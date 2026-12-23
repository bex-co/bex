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
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/remote/transport"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/types/netutil"
)

// refusalMarker stands for a secret pasted into the wrong field. A refusal
// names the field, its rule and a list entry's index, and never repeats it
// (ADR006 § A refusal names the field and what it accepts, w22/m1214;
// w34-routine/442, 446, 459, 466, 467).
const refusalMarker = "SECRET-MARKER-7f3a"

// lowerMarker is the marker where a field's rule takes only lower case, so
// the value passes the shape check and reaches a later refusal.
var lowerMarker = strings.ToLower(refusalMarker)

// assertValueFree fails when err is not sentinel's refusal with code ("" for
// an uncoded one), or repeats marker in its message, its REST params, its
// fields or its GraphQL extensions.
func assertValueFree(t *testing.T, what string, err error, sentinel error, code, marker string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: no refusal", what)
	}
	if !errors.Is(err, sentinel) {
		t.Errorf("%s: %v is not %v", what, err, sentinel)
	}
	if strings.Contains(err.Error(), marker) {
		t.Errorf("%s: message %q repeats what the caller sent", what, err.Error())
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) {
		if code != "" {
			t.Errorf("%s: %v carries no code, want %s", what, err, code)
		}
		return
	}
	if coded.Code != code {
		t.Errorf("%s: code = %s, want %s", what, coded.Code, code)
	}
	for part, v := range map[string]any{"params": coded.Params, "fields": coded.Fields, "extensions": coded.Extensions()} {
		raw, jerr := json.Marshal(v)
		if jerr != nil {
			t.Fatalf("%s: %s: %v", what, part, jerr)
		}
		if strings.Contains(string(raw), marker) {
			t.Errorf("%s: %s %s repeats what the caller sent", what, part, raw)
		}
	}
}

// w34-routine/442: the create, list and import validators name the field
// and what it accepts.
func TestSandboxValidatorsDoNotRepeatTheValue(t *testing.T) {
	now := time.Now()
	_, ttlErr := snapshotTTL(CreateSnapshotRequest{Kind: refusalMarker}, now)
	_, imageErr := (&Images{}).resolveSource(context.Background(), refusalMarker+":::invalid", nil)
	_, typeErr := normalizeNetworkPolicy(&NetworkPolicy{Type: NetworkPolicyDefault(refusalMarker)})
	_, aliasErr := normalizeNetworkPolicy(&NetworkPolicy{Type: NetworkPolicyAllowAll, Default: NetworkPolicyDefault(refusalMarker)})
	_, protocolErr := normalizeNetworkPolicy(&NetworkPolicy{Type: NetworkPolicyAllowList,
		Rules: []NetworkPolicyRule{{Domain: "example.com"}, {Domain: lowerMarker + ".example.com", Protocol: refusalMarker}}})
	for _, tc := range []struct {
		what   string
		err    error
		code   string
		marker string
		names  string
	}{
		{"snapshot id", validateSnapshotID(refusalMarker), CodeInvalidSnapshotID, refusalMarker, "snp-"},
		{"snapshot kind", ttlErr, CodeSandboxSnapshotInvalid, refusalMarker, "use filesystem"},
		{"build id", validateBuildID(refusalMarker), CodeSandboxImageInvalid, refusalMarker, "sbb-"},
		{"sourceImage", imageErr, CodeSandboxImageInvalid, refusalMarker, "sourceImage"},
		{"networkPolicy.type", typeErr, "SANDBOX_NETWORK_POLICY_INVALID", refusalMarker, "allow-all, deny-all, allow-list"},
		{"networkPolicy.default", aliasErr, "SANDBOX_NETWORK_POLICY_INVALID", refusalMarker, "networkPolicy.default"},
		{"a rule's protocol", protocolErr, "SANDBOX_NETWORK_POLICY_INVALID", refusalMarker, "networkPolicy.rules[1].protocol"},
		// The rule's domain rode the protocol refusal's params.
		{"a rule's domain", protocolErr, "SANDBOX_NETWORK_POLICY_INVALID", lowerMarker, "networkPolicy.rules[1]"},
		{"plan", invalidPlan(Plan(refusalMarker)), CodeInvalidSandboxPlan, refusalMarker, "unknown sandbox plan; use one of"},
	} {
		assertValueFree(t, tc.what, tc.err, core.ErrBadRequest, tc.code, tc.marker)
		if tc.err != nil && !strings.Contains(tc.err.Error(), tc.names) {
			t.Errorf("%s: %q does not name %q", tc.what, tc.err.Error(), tc.names)
		}
	}

	_, err := refusingUpstream(t).Create(callerCtx(), CreateRequest{Template: refusalMarker})
	assertValueFree(t, "template", err, core.ErrBadRequest, "", refusalMarker)
	if err != nil && !strings.Contains(err.Error(), "unknown template; use one of node") {
		t.Errorf("template: %q does not name the templates a create takes", err.Error())
	}
}

// w34-routine/442 (sibling): a buildName or snapshotName that names nothing
// is the 404 of the group, not repeated.
func TestSandboxNameLookupsDoNotRepeatTheName(t *testing.T) {
	ctx := context.Background()
	svc := &Service{
		Images:    &Images{Store: fakeImageLimitStore{}},
		Snapshots: &Snapshots{Store: fakeSnapshotLimitStore{}},
	}
	group := ids.New(ids.SandboxGroup)
	buildErr := svc.noSucceededBuild(ctx, "tea-a", group, refusalMarker)
	assertValueFree(t, "buildName", buildErr, core.ErrNotFound, CodeBuildNotFound, refusalMarker)
	snapErr := svc.noAvailableSnapshot(ctx, "tea-a", group, refusalMarker, time.Now())
	assertValueFree(t, "snapshotName", snapErr, core.ErrNotFound, CodeSnapshotNotFound, refusalMarker)
	for what, err := range map[string]error{"buildName": buildErr, "snapshotName": snapErr} {
		if err != nil && (!strings.Contains(err.Error(), what) || !strings.Contains(err.Error(), group)) {
			t.Errorf("%s: %q does not name the field and the group", what, err.Error())
		}
	}
}

// w34-routine/446: a credential's methods, paths and injection.name.
func TestSandboxCredentialValidatorsDoNotRepeatTheValue(t *testing.T) {
	_, methodErr := NormalizeCredentialMethods([]string{"GET", refusalMarker})
	_, wildcardErr := NormalizeCredentialPaths([]string{"/v1", "/v1/*" + refusalMarker})
	_, relativeErr := NormalizeCredentialPaths([]string{refusalMarker})
	_, queryErr := NormalizeCredentialPaths([]string{"/v1/" + refusalMarker + "?x"})
	_, spaceErr := NormalizeCredentialPaths([]string{"/v1/" + refusalMarker + " x"})
	_, headerErr := ValidateCredentialInjection(&GroupCredentialInjection{Type: CredentialInjectionHeader, Name: "X-Forwarded-" + refusalMarker}, "v")
	for _, tc := range []struct {
		what, field, names string
		err                error
	}{
		{"methods", "methods", "methods[1]", methodErr},
		{"a wildcard inside a segment", "paths", "paths[1]", wildcardErr},
		{"a relative path", "paths", "paths[0]", relativeErr},
		{"a query string", "paths", "paths[0]", queryErr},
		{"whitespace", "paths", "paths[0]", spaceErr},
		{"injection.name", "injection.name", "injection.name", headerErr},
	} {
		assertValueFree(t, tc.what, tc.err, core.ErrBadRequest, CodeSandboxCredentialInvalid, refusalMarker)
		var coded *core.CodedError
		if errors.As(tc.err, &coded) && (coded.Params["field"] != tc.field || !strings.Contains(coded.Error(), tc.names)) {
			t.Errorf("%s: %q with params %v, want field %s and %q named", tc.what, coded.Error(), coded.Params, tc.field, tc.names)
		}
	}
}

// w34-routine/459: a sandbox group id, a list cursor and a group's region.
func TestSandboxGroupValidatorsDoNotRepeatTheValue(t *testing.T) {
	assertValueFree(t, "sandbox group id", validateGroupID(refusalMarker), core.ErrBadRequest, CodeInvalidSandboxGroupID, refusalMarker)
	assertValueFree(t, "cursor", checkListCursor(refusalMarker, ids.SandboxGroup), core.ErrBadRequest, CodeInvalidCursor, refusalMarker)
	assertValueFree(t, "a cursor of another list", checkListCursor(refusalMarker, ids.SandboxBuild), core.ErrBadRequest, CodeInvalidCursor, refusalMarker)
	regionErr := (&Service{Region: "frankfurt"}).validateGroupRegion(refusalMarker)
	assertValueFree(t, "region", regionErr, core.ErrBadRequest, CodeSandboxGroupRegionInvalid, refusalMarker)
	if regionErr != nil && !strings.Contains(regionErr.Error(), "frankfurt") {
		t.Errorf("region: %q does not name the region groups run in", regionErr.Error())
	}
}

// w34-routine/466: GraphQL createSandbox's env entries are named by index,
// in the message and in extensions, for a key no rule has checked yet.
func TestGraphQLSandboxEnvRefusalsNameTheEntryNotTheKey(t *testing.T) {
	svc := groupLimitService()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ env, entry string }{
		{`{key: "` + refusalMarker + `", generateValue: true}`, "env[0].generateValue"},
		{`{key: "A", value: "1"}, {key: "` + refusalMarker + `", value: "1"}, {key: "` + refusalMarker + `", value: "2"}`, "env[2].key"},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
			RequestString: `mutation { createSandbox(ownerId: "tea-a", env: [` + tc.env + `]) { id } }`})
		if len(res.Errors) != 1 {
			t.Fatalf("createSandbox(env: [%s]) = %v, %v; want one error", tc.env, res.Data, res.Errors)
		}
		got := res.Errors[0]
		ext, _ := json.Marshal(got.Extensions)
		if got.Extensions["code"] != CodeSandboxEnvInvalid || !strings.Contains(got.Message, tc.entry) {
			t.Errorf("env [%s] => %q %s, want %s naming %s", tc.env, got.Message, ext, CodeSandboxEnvInvalid, tc.entry)
		}
		if strings.Contains(got.Message, refusalMarker) || strings.Contains(string(ext), refusalMarker) {
			t.Errorf("env [%s] => %q %s repeats the key", tc.env, got.Message, ext)
		}
	}
}

// missingExecutions holds no execution.
type missingExecutions struct{ ExecutionStore }

func (missingExecutions) SandboxExecution(context.Context, string, string, string) (store.SandboxExecution, error) {
	return store.SandboxExecution{}, store.ErrNotFound
}

// w34-routine/467: a not-found names the id looked up only when it is a
// well-formed id of the kind looked up; a credential's, a name its creator
// chose, never.
func TestSandboxNotFoundsCarryOnlyAWellFormedID(t *testing.T) {
	svc := &Service{Executions: missingExecutions{}}
	_, execErr := svc.executionRecord(context.Background(), historyTarget{workspace: "tea-a", sandboxID: ids.New(ids.Sandbox)}, refusalMarker)
	for _, tc := range []struct {
		what string
		err  error
		code string
	}{
		{"sandbox", sandboxNotFound(refusalMarker), "SANDBOX_NOT_FOUND"},
		{"sandbox ports", ingressNotFound(refusalMarker), CodeSandboxIngressNotFound},
		{"execution", execErr, "SANDBOX_EXECUTION_NOT_FOUND"},
		{"credential", mapCredentialStoreErr(store.ErrNotFound, refusalMarker, 0), CodeSandboxCredentialNotFound},
		{"build", buildNotFound(refusalMarker), CodeBuildNotFound},
		{"snapshot", snapshotNotFound(refusalMarker), CodeSnapshotNotFound},
		{"shared filesystem", sharedFilesystemNotFound(refusalMarker), CodeSharedFilesystemNotFound},
	} {
		assertValueFree(t, tc.what, tc.err, core.ErrNotFound, tc.code, refusalMarker)
	}

	// A well-formed id of the kind looked up still rides params.id; one of
	// another kind does not.
	sandboxID, buildID := ids.New(ids.Sandbox), ids.New(ids.SandboxBuild)
	for what, tc := range map[string]struct {
		err    error
		wantID any
	}{
		"a sandbox id":            {sandboxNotFound(sandboxID), sandboxID},
		"a build id as a sandbox": {sandboxNotFound(buildID), nil},
		"a build id":              {buildNotFound(buildID), buildID},
	} {
		var coded *core.CodedError
		if !errors.As(tc.err, &coded) || coded.Params["id"] != tc.wantID {
			t.Errorf("%s: params = %v, want id %v", what, coded.Params, tc.wantID)
		}
	}
}

// Siblings in this package: an exposed port's protocol, a port that is no
// number, a run operation, and a create's sharedFilesystems entries.
func TestSandboxPortsRunsAndMountsDoNotRepeatTheValue(t *testing.T) {
	_, protocolErr := createPorts([]PortRequest{{Protocol: refusalMarker, Port: 8080}})
	assertValueFree(t, "exposedPorts protocol", protocolErr, core.ErrBadRequest, CodeSandboxPortInvalid, refusalMarker)
	assertValueFree(t, "a port path segment", InvalidPortError(refusalMarker), core.ErrBadRequest, CodeSandboxPortInvalid, refusalMarker)
	// A number is no secret, and the pinned CLI reads it back
	// (lego/cli/testdata/sandbox-ports-contract.json).
	for _, port := range []any{float64(70000), "0"} {
		if err := InvalidPortError(port); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("port %v is outside", port)) {
			t.Errorf("a number out of range, %v = %v, want it named", port, err)
		}
	}
	assertValueFree(t, "run operation", checkRunOperation(refusalMarker), core.ErrBadRequest, "", refusalMarker)

	for _, tc := range []struct {
		what, marker, code, names string
		mounts                    []SandboxSharedFilesystem
	}{
		{"an invalid name", refusalMarker, CodeSharedFilesystemNameInvalid, "sharedFilesystems[1].name",
			[]SandboxSharedFilesystem{{Name: "data", MountPath: "/data"}, {Name: refusalMarker, MountPath: "/x"}}},
		{"a relative mount path", refusalMarker, CodeSharedFilesystemMountInvalid, "sharedFilesystems[0].mountPath",
			[]SandboxSharedFilesystem{{Name: "data", MountPath: refusalMarker}}},
		{"a system directory", refusalMarker, CodeSharedFilesystemMountInvalid, "sharedFilesystems[0].mountPath",
			[]SandboxSharedFilesystem{{Name: "data", MountPath: "/proc/" + refusalMarker}}},
		{"a repeated name", lowerMarker, CodeSharedFilesystemMountInvalid, "sharedFilesystems[1].name",
			[]SandboxSharedFilesystem{{Name: lowerMarker, MountPath: "/a"}, {Name: lowerMarker, MountPath: "/b"}}},
		{"nested mount paths", lowerMarker, CodeSharedFilesystemMountInvalid, "sharedFilesystems[1].mountPath",
			[]SandboxSharedFilesystem{{Name: "a", MountPath: "/" + lowerMarker}, {Name: "b", MountPath: "/" + lowerMarker + "/x"}}},
	} {
		_, err := validateSharedFilesystemMounts(tc.mounts)
		assertValueFree(t, tc.what, err, core.ErrBadRequest, tc.code, tc.marker)
		if err != nil && !strings.Contains(err.Error(), tc.names) {
			t.Errorf("%s: %q does not name %s", tc.what, err.Error(), tc.names)
		}
	}
}

// w22/m1215: a rule's domain refusal names the rule by its index in the
// request, on the service and on REST, never the domain.
func TestNetworkPolicyRuleRefusalNamesTheIndexNotTheDomain(t *testing.T) {
	for _, tc := range []struct {
		domain string
		reason string
	}{
		{"https://" + lowerMarker + ".example.com", "not_a_hostname"},
		{refusalMarker + ".example.com", "not_lowercase"},
		{lowerMarker + ".internal", "private_name"},
		{"docs.example.com", "duplicate"},
	} {
		_, err := normalizeNetworkPolicy(&NetworkPolicy{Type: NetworkPolicyAllowList,
			Rules: []NetworkPolicyRule{{Domain: "docs.example.com"}, {Domain: tc.domain}}})
		assertValueFree(t, tc.reason, err, core.ErrBadRequest, "SANDBOX_NETWORK_POLICY_INVALID", lowerMarker)
		assertValueFree(t, tc.reason, err, core.ErrBadRequest, "SANDBOX_NETWORK_POLICY_INVALID", refusalMarker)
		var coded *core.CodedError
		if errors.As(err, &coded) && (coded.Params["reason"] != tc.reason || coded.Params["index"] != 1 || coded.Params["field"] != "networkPolicy.rules") {
			t.Errorf("%s: params = %v, want networkPolicy.rules index 1", tc.reason, coded.Params)
		}
	}

	mux := http.NewServeMux()
	policyAdapterService(t).RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/sandboxes", strings.NewReader(
		`{"networkPolicy":{"type":"allow-list","rules":[{"domain":"docs.example.com"},{"domain":"https://`+lowerMarker+`.example.com"}]}}`,
	)).WithContext(callerCtx()))
	if body := rec.Body.String(); rec.Code != http.StatusBadRequest || strings.Contains(strings.ToLower(body), lowerMarker) || !strings.Contains(body, `"index":1`) {
		t.Errorf("REST = %d %s, want a 400 naming index 1 and not the domain", rec.Code, body)
	}
}

// w22/m1215: an import's refusals and a failed build's reason name
// sourceImage and what failed by kind, never the reference or the registry
// client's text, which quotes the reference's URL.
func TestImportRefusalsDoNotRepeatTheSourceImage(t *testing.T) {
	marker := lowerMarker // a repository name takes only lower case
	repeats := func(text string) bool { return strings.Contains(strings.ToLower(text), marker) }
	f := newImageFixture(t)
	img, _ := pushImage(t, hostOf(f.source)+"/library/"+marker+"-base:1", linuxAMD64, 256)
	foreign, err := random.Layer(128, types.DockerForeignLayer)
	if err != nil {
		t.Fatal(err)
	}
	withForeign, err := mutate.Append(img, mutate.Addendum{Layer: foreign, MediaType: types.DockerForeignLayer,
		URLs: []string{"https://downloads.example/layer.tar.gz"}})
	if err != nil {
		t.Fatal(err)
	}
	foreignRef, err := name.ParseReference(hostOf(f.source) + "/library/" + marker + "-foreign:1")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(foreignRef, withForeign); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ source, code, says string }{
		{hostOf(f.source) + "/library/" + marker + ":1", CodeSandboxImageUnavailable, "the registry could not serve sourceImage: the registry has no such image"},
		{hostOf(f.sink) + "/library/" + marker + ":1", CodeSandboxImageInvalid, "sourceImage is in the sandbox registry itself"},
		{foreignRef.String(), CodeSandboxImageInvalid, "sourceImage has a blob bex would not hold"},
	} {
		code, body := f.importImage(t, fmt.Sprintf(`{"name":"refused","sourceImage":%q}`, tc.source))
		if code != http.StatusBadRequest || errCode(body) != tc.code || !strings.Contains(body, tc.says) || repeats(body) {
			t.Errorf("import of %s = %d %s, want 400 %s saying %q and not the reference", tc.source, code, body, tc.code, tc.says)
		}
	}
}

// w22/m1215: a source registry's refusal during the copy settles the build
// with a reason by kind, never the registry client's text, which quotes the
// reference's URL.
func TestBuildFailureReasonNamesTheRegistrysAnswerByKind(t *testing.T) {
	marker := lowerMarker // a repository name takes only lower case
	repeats := func(text string) bool { return strings.Contains(strings.ToLower(text), marker) }
	request := httptest.NewRequest(http.MethodGet, "https://registry.example/v2/library/"+marker+"/manifests/1", nil)
	for _, tc := range []struct {
		err        error
		code, says string
	}{
		{&transport.Error{StatusCode: http.StatusNotFound, Request: request}, buildFailedNotFound, "the registry has no such image"},
		{&transport.Error{StatusCode: http.StatusUnauthorized, Request: request}, buildFailedAccessDenied, "the registry refused the read"},
		{&transport.Error{StatusCode: http.StatusBadGateway, Request: request}, buildFailedPull, "the registry answered HTTP 502"},
		{&net.DNSError{Name: marker + ".example", Err: "no such host", IsNotFound: true}, buildFailedPull, "the registry host does not exist"},
		{fmt.Errorf("read %s: %w", marker, netutil.ErrBlockedAddress), buildFailedPull, "private or reserved address"},
		{fmt.Errorf("pull %s: unexpected EOF", marker), buildFailedPull, "the registry could not be read"},
	} {
		code, reason := buildFailureOf(sourceError{tc.err})
		if code != tc.code || !strings.Contains(reason, tc.says) || repeats(reason) {
			t.Errorf("buildFailureOf(%v) = %s %q, want %s saying %q and not the reference", tc.err, code, reason, tc.code, tc.says)
		}
	}
	// A failure bex does not trace to the source registry is bex's own, and
	// its text, a source layer's URL read during the write, is not repeated.
	leak := fmt.Errorf("PUT blob: Get %q: dial tcp: i/o timeout", "https://registry.example/v2/library/"+marker+"/blobs/sha256:00")
	if code, reason := buildFailureOf(leak); code != buildFailedInternal || repeats(reason) {
		t.Errorf("buildFailureOf(%v) = %s %q, want %s repeating nothing", leak, code, reason, buildFailedInternal)
	}
}
