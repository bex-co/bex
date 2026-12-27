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
	"slices"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// blankOwnerRefusal is what a mutation answers for an ownerId sent blank.
const blankOwnerRefusal = "ownerId must name a workspace; leave it out to use your default workspace, or the one the resource is in"

// ownerJudgedByVerb is each mutation whose own verb refuses a blank ownerId,
// with why.
var ownerJudgedByVerb = map[string]string{
	"cloneEnvGroup": "ownerId names the workspace to clone into, and the clone refuses a blank one in its own words (w34-routine/619)",
}

// refuseBlankOwnerOnceAuthorized has every root mutation that takes ownerId
// refuse one sent blank, "" or spaces, once the verb's gate admits the caller
// (core.RefuseOnceAuthorized), as ADR006 refuses a blank argument that names
// something. Read as left out, it acted in the caller's default workspace, or
// the one the resource is in, and answered success (w7/114), while MCP refuses
// a blank workspaceId. The features read ownerId in several ways
// (gqlutil.OwnerScoped, gqlutil.Str into core.WithWorkspace), so the rule
// lives here, where a new mutation gets it too.
func refuseBlankOwnerOnceAuthorized(schema *graphql.Schema) {
	root := schema.MutationType()
	if root == nil {
		return
	}
	for name, f := range root.Fields() {
		takesOwner := slices.ContainsFunc(f.Args, func(a *graphql.Argument) bool { return a.Name() == "ownerId" })
		if f.Resolve == nil || !takesOwner || ownerJudgedByVerb[name] != "" {
			continue
		}
		resolve := f.Resolve
		f.Resolve = func(p graphql.ResolveParams) (any, error) {
			p.Context = core.RefuseOnceAuthorized(p.Context, core.BlankArgument(gqlutil.StrPtr(p.Args, "ownerId"), blankOwnerRefusal))
			return resolve(p)
		}
	}
}
