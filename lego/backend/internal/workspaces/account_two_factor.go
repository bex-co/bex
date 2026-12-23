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

package workspaces

import (
	"context"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

type accountTwoFactorView struct {
	Enrolled   bool
	RequiredBy []string
}

var accountTwoFactorRequirementsType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AccountTwoFactorRequirements",
	Fields: graphql.Fields{
		"enrolled": gqlutil.ReqBoolField(func(v accountTwoFactorView) any { return v.Enrolled }),
		"requiredBy": gqlutil.Typed(
			graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
			func(v accountTwoFactorView) any { return v.RequiredBy },
		),
	},
})

// Account settings can explain a requirement even when the account does not
// meet it. The query takes no subject or workspace argument.
func (s *Service) accountTwoFactorRequirements(ctx context.Context) (accountTwoFactorView, error) {
	id, ok := core.IdentityFrom(ctx)
	if ok && id.IsAPIKey() {
		return accountTwoFactorView{}, core.ErrAPIKeyRefused
	}
	if !ok || (id.Method != core.MethodSession && !id.Human) {
		return accountTwoFactorView{}, core.ErrForbidden
	}
	policy, ok := s.Store.(interface {
		TwoFactorRequirementNames(context.Context, string) ([]string, error)
	})
	if !ok || s.Identities == nil {
		return accountTwoFactorView{}, core.ErrWorkspacesUnavailable
	}
	names, err := policy.TwoFactorRequirementNames(ctx, id.Subject)
	if err != nil {
		return accountTwoFactorView{}, err
	}
	enrolled, human, err := s.Identities.MFAEnrolled(ctx, id.Subject)
	if err != nil || !human {
		return accountTwoFactorView{}, core.ErrAuthzUnavailable
	}
	if names == nil {
		names = []string{}
	}
	return accountTwoFactorView{Enrolled: enrolled, RequiredBy: names}, nil
}
