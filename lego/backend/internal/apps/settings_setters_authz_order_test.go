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

package apps

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// workspaceAllowChecker allows every relation on the single workspace it names
// and denies every other workspace — modeling a caller who can write in their
// own workspace ("tea-own") targeting a service in a foreign workspace
// ("tea-foreign"), as well as a Viewer/Contributor denied can_create when
// allowedWorkspace is empty.
type workspaceAllowChecker struct {
	allowedObject string
}

func (c workspaceAllowChecker) Check(_ context.Context, _, relation, object string) (bool, error) {
	if c.allowedObject == "" {
		return false, nil
	}
	return relation == core.RelCanCreate && object == c.allowedObject, nil
}

// TestSettingsSettersAuthorizeBeforeValidation pins w34-routine/202: all five
// service-settings setters (SetNotifyOnFail, SetNotificationsToSend,
// SetPreviewNotificationsEnabled, SetSubdomainPolicy, SetIPAllowList) must
// authorize RelCanCreate (under deferred allowed-write audit) before validating
// caller-supplied values, across both direct Service calls and GraphQL
// mutations. Unauthorized callers (Viewer/Contributor/non-member, foreign
// workspace) receive ErrForbidden/FORBIDDEN with a denied audit row and zero
// allowed rows; authorized callers targeting a nonexistent service ID receive
// ErrNotFound/NOT_FOUND with zero allowed rows; authorized callers targeting an
// existing service still receive each setter's ErrBadRequest with zero allowed
// rows.
func TestSettingsSettersAuthorizeBeforeValidation(t *testing.T) {
	const (
		ownWorkspace     = "tea-own"
		foreignWorkspace = "tea-foreign"
		missingServiceID = "srv-00000000000000000000"
	)

	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: core.MethodSession})

	makeApp := func(name, workspaceID string) *appv1alpha1.App {
		a := sampleApp(name)
		a.Labels = map[string]string{
			core.LabelTenant:      workspaceID,
			core.LabelAppID:       "srv-" + name,
			core.LabelServiceName: name,
		}
		return a
	}

	newFixture := func(authz core.Checker, apps ...*appv1alpha1.App) (*Service, *captureAuditSink) {
		svc, _ := newService(nil, apps...)
		sink := &captureAuditSink{}
		svc.Audit = sink
		svc.Workspace = fakeWorkspace{"user-a": ownWorkspace}
		svc.Authz = authz
		return svc, sink
	}

	assertDeniedAudit := func(t *testing.T, sink *captureAuditSink, verb, label string) {
		t.Helper()
		var denied, allowed int
		for _, ev := range sink.events {
			switch ev.Outcome {
			case core.AuditDenied:
				if ev.Verb == verb {
					denied++
				}
			case core.AuditAllowed:
				allowed++
			}
		}
		if denied != 1 || allowed != 0 {
			t.Errorf("%s: audit events = %+v, want exactly 1 denied %s row and 0 allowed rows", label, sink.events, verb)
		}
	}

	assertZeroAudit := func(t *testing.T, sink *captureAuditSink, label string) {
		t.Helper()
		if len(sink.events) != 0 {
			t.Errorf("%s: audit events = %+v, want 0 rows", label, sink.events)
		}
	}

	cases := []struct {
		name     string
		verb     string
		wantBad  string
		callVerb func(*Service, context.Context, string) error
		gql      func(id string) string
	}{
		{
			name:    "SetNotifyOnFail/bogus",
			verb:    core.AuditVerbSetNotifyOnFail,
			wantBad: "notifyOnFail must be one of default|notify|ignore",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetNotifyOnFail(ctx, id, "bogus")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setNotifyOnFail(id: %q, value: "bogus") { id } }`, id)
			},
		},
		{
			name:    "SetNotifyOnFail/empty",
			verb:    core.AuditVerbSetNotifyOnFail,
			wantBad: "notifyOnFail must be one of default|notify|ignore",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetNotifyOnFail(ctx, id, "")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setNotifyOnFail(id: %q, value: "") { id } }`, id)
			},
		},
		{
			name:    "SetNotificationsToSend/bogus",
			verb:    core.AuditVerbSetNotificationsToSend,
			wantBad: "notificationsToSend must be one of default|none|failure|all",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetNotificationsToSend(ctx, id, "bogus")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setNotificationsToSend(id: %q, value: "bogus") { id } }`, id)
			},
		},
		{
			name:    "SetNotificationsToSend/empty",
			verb:    core.AuditVerbSetNotificationsToSend,
			wantBad: "notificationsToSend must be one of default|none|failure|all",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetNotificationsToSend(ctx, id, "")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setNotificationsToSend(id: %q, value: "") { id } }`, id)
			},
		},
		{
			name:    "SetPreviewNotificationsEnabled/bogus",
			verb:    core.AuditVerbSetPreviewNotificationsEnabled,
			wantBad: "previewNotificationsEnabled must be one of default|false",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetPreviewNotificationsEnabled(ctx, id, "bogus")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setPreviewNotificationsEnabled(id: %q, value: "bogus") { id } }`, id)
			},
		},
		{
			name:    "SetPreviewNotificationsEnabled/empty",
			verb:    core.AuditVerbSetPreviewNotificationsEnabled,
			wantBad: "previewNotificationsEnabled must be one of default|false|true",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetPreviewNotificationsEnabled(ctx, id, "")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setPreviewNotificationsEnabled(id: %q, value: "") { id } }`, id)
			},
		},
		{
			name:    "SetSubdomainPolicy/bogus",
			verb:    core.AuditVerbSetSubdomainPolicy,
			wantBad: "renderSubdomainPolicy must be enabled or disabled",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetSubdomainPolicy(ctx, id, "bogus")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setSubdomainPolicy(id: %q, policy: "bogus") { id } }`, id)
			},
		},
		{
			name:    "SetSubdomainPolicy/empty",
			verb:    core.AuditVerbSetSubdomainPolicy,
			wantBad: "renderSubdomainPolicy must be one of enabled|disabled",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetSubdomainPolicy(ctx, id, "")
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setSubdomainPolicy(id: %q, policy: "") { id } }`, id)
			},
		},
		{
			name: "SetIPAllowList/invalid-cidr",
			verb: core.AuditVerbSetIPAllowList,
			// The verb says ipAllowList[0], the mutation entries[0].cidrBlock.
			wantBad: " is not a valid CIDR block",
			callVerb: func(s *Service, ctx context.Context, id string) error {
				_, err := s.SetIPAllowList(ctx, id, []core.IPAllowListEntry{{CIDRBlock: "not-a-cidr"}})
				return err
			},
			gql: func(id string) string {
				return fmt.Sprintf(`mutation { setServiceIpAllowList(id: %q, entries: [{cidrBlock: "not-a-cidr"}]) { id } }`, id)
			},
		},
	}

	assertGQLCode := func(t *testing.T, res *graphql.Result, wantCode, rejectMsg, label string) {
		t.Helper()
		if len(res.Errors) == 0 {
			t.Fatalf("%s: expected GraphQL error %s, got no errors", label, wantCode)
		}
		err0 := res.Errors[0]
		code, _ := err0.Extensions["code"].(string)
		if code != wantCode || strings.Contains(err0.Message, rejectMsg) {
			t.Errorf("%s: got code=%q message=%q, want code=%q (not %q)", label, code, err0.Message, wantCode, rejectMsg)
		}
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("unauthorized caller gets FORBIDDEN before validation", func(t *testing.T) {
				svc, sink := newFixture(workspaceAllowChecker{}, makeApp("web", ownWorkspace))
				schema := blueprintSchema(t, svc)

				err := tc.callVerb(svc, ctx, "srv-web")
				if !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) {
					t.Errorf("verb: got %v, want ErrForbidden (not ErrBadRequest)", err)
				}
				assertDeniedAudit(t, sink, tc.verb, "verb unauthorized")

				sink.events = nil
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql("srv-web")})
				assertGQLCode(t, res, "FORBIDDEN", tc.wantBad, "graphql unauthorized")
				assertDeniedAudit(t, sink, tc.verb, "graphql unauthorized")
			})

			t.Run("foreign workspace target gets FORBIDDEN before validation", func(t *testing.T) {
				svc, sink := newFixture(
					workspaceAllowChecker{allowedObject: core.WorkspaceObject(ownWorkspace)},
					makeApp("foreign", foreignWorkspace),
				)
				schema := blueprintSchema(t, svc)

				err := tc.callVerb(svc, ctx, "srv-foreign")
				if !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) {
					t.Errorf("verb: got %v, want ErrForbidden (not ErrBadRequest)", err)
				}
				assertDeniedAudit(t, sink, tc.verb, "verb foreign workspace")

				sink.events = nil
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql("srv-foreign")})
				assertGQLCode(t, res, "FORBIDDEN", tc.wantBad, "graphql foreign workspace")
				assertDeniedAudit(t, sink, tc.verb, "graphql foreign workspace")
			})

			t.Run("nonexistent service ID gets NOT_FOUND before validation", func(t *testing.T) {
				svc, sink := newFixture(workspaceAllowChecker{allowedObject: core.WorkspaceObject(ownWorkspace)})
				schema := blueprintSchema(t, svc)

				err := tc.callVerb(svc, ctx, missingServiceID)
				if !errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrBadRequest) {
					t.Errorf("verb: got %v, want ErrNotFound (not ErrBadRequest)", err)
				}
				assertZeroAudit(t, sink, "verb nonexistent service")

				sink.events = nil
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql(missingServiceID)})
				assertGQLCode(t, res, "NOT_FOUND", tc.wantBad, "graphql nonexistent service")
				assertZeroAudit(t, sink, "graphql nonexistent service")
			})

			t.Run("unauthorized caller on nonexistent service ID gets FORBIDDEN before validation", func(t *testing.T) {
				svc, sink := newFixture(workspaceAllowChecker{})
				schema := blueprintSchema(t, svc)

				err := tc.callVerb(svc, ctx, missingServiceID)
				if !errors.Is(err, core.ErrForbidden) || errors.Is(err, core.ErrBadRequest) {
					t.Errorf("verb: got %v, want ErrForbidden (not ErrBadRequest)", err)
				}
				assertDeniedAudit(t, sink, tc.verb, "verb unauthorized nonexistent")

				sink.events = nil
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql(missingServiceID)})
				assertGQLCode(t, res, "FORBIDDEN", tc.wantBad, "graphql unauthorized nonexistent")
				assertDeniedAudit(t, sink, tc.verb, "graphql unauthorized nonexistent")
			})

			t.Run("authorized caller on existing service gets ErrBadRequest with zero audit rows", func(t *testing.T) {
				svc, sink := newFixture(
					workspaceAllowChecker{allowedObject: core.WorkspaceObject(ownWorkspace)},
					makeApp("web", ownWorkspace),
				)
				schema := blueprintSchema(t, svc)

				err := tc.callVerb(svc, ctx, "srv-web")
				if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.wantBad) {
					t.Errorf("verb: got %v, want ErrBadRequest containing %q", err, tc.wantBad)
				}
				assertZeroAudit(t, sink, "verb authorized bad input")

				sink.events = nil
				res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql("srv-web")})
				if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.wantBad) {
					t.Errorf("graphql: got %+v, want error containing %q", res.Errors, tc.wantBad)
				}
				assertZeroAudit(t, sink, "graphql authorized bad input")
			})
		})
	}
}
