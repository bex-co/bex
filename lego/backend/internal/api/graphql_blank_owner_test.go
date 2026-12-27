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
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// TestAMutationThatRequiresOwnerIDRefusesABlankOne holds a mutation that
// requires ownerId to the rule graphQLBlankArguments holds an optional one
// to, since the census lists optional arguments only: sent blank, it is
// refused once the caller is authorized, not read as the caller's default
// workspace (w7/114). The authorize-first sweep blanks optional arguments
// only, so a caller with no access is held here too.
func TestAMutationThatRequiresOwnerIDRefusesABlankOne(t *testing.T) {
	env := newCensusEnv(t, blankCensusExtras()...)
	mutations := env.schema.MutationType().Fields()
	var required []string
	for _, name := range slices.Sorted(maps.Keys(mutations)) {
		for _, arg := range mutations[name].Args {
			if _, nonNull := arg.Type.(*graphql.NonNull); nonNull && arg.Name() == "ownerId" && ownerJudgedByVerb[name] == "" {
				required = append(required, name)
			}
		}
	}
	if len(required) == 0 {
		t.Fatal("no mutation requires ownerId; the check would be vacuous")
	}
	for _, name := range required {
		if a, badRequest := env.blankMutation(name, mutations[name], "ownerId"); !badRequest || !strings.Contains(a.message, blankOwnerRefusal) {
			t.Errorf("%s with ownerId blank answers %s, not a 400 saying %q", name, a, blankOwnerRefusal)
		}
	}

	f := newAuthzFirstFixture(t, sweepIdentity)
	for _, name := range required {
		field := f.schema.MutationType().Fields()[name]
		doc := strings.Replace(gqlOperation("mutation", name, field), `ownerId: "x"`, `ownerId: ""`, 1)
		if !strings.Contains(doc, `ownerId: ""`) {
			t.Fatalf("%s: no ownerId to blank in %s", name, doc)
		}
		if c := f.callGraphQL("GQL Mutation."+name, doc); !c.refusedFirst() {
			t.Errorf("%s with ownerId blank answered a caller with no access %s, not its refusal", name, c.text)
		}
	}
}
