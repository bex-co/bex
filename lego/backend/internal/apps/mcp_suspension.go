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
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp_suspension.go is Render's suspend_service and resume_service
// (render-oss/render-mcp-server pkg/service/repo.go, #291, behind its
// service-suspend feature; pinned at aad66ef by w5/m774): the arguments, the
// result, its four statuses and the refusals, with bex's product names. Both
// tools read the service first and write nothing when there is nothing to do,
// then call the same Suspend and Resume REST and GraphQL call.

// The outcomes suspensionResult.Status reports, Render's four.
const (
	suspensionSuspended        = "suspended"
	suspensionAlreadySuspended = "already_suspended"
	suspensionResumeStarted    = "resume_started"
	suspensionNotSuspended     = "not_suspended"
)

// suspensionResult is Render's SuspensionResult. Suspenders is set only when
// the service was already suspended.
type suspensionResult struct {
	ServiceID  string   `json:"serviceId"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Status     string   `json:"status"`
	Suspenders []string `json:"suspenders,omitempty"`
	Message    string   `json:"message"`
}

func newSuspensionResult(v AppView, status, message string) suspensionResult {
	svc := toRenderService(v)
	return suspensionResult{ServiceID: svc.ID, Name: svc.Name, Type: svc.Type, Status: status, Message: message}
}

// suspendServiceMCP suspends a service that is running. One already suspended
// is reported with its suspenders and not written to, which includes one bex
// suspended for billing: suspending it would change nothing a caller can see.
// A service whose Resume deploy is rolling reads suspended but is coming back,
// so it is suspended, which ends that resume as a Suspend does on every
// surface.
func (s *Service) suspendServiceMCP(ctx context.Context, in serviceConfirmArgs) (suspensionResult, error) {
	id, err := suspensionServiceID(in.ServiceID)
	if err != nil {
		return suspensionResult{}, err
	}
	v, err := s.Get(ctx, id)
	if err != nil {
		return suspensionResult{}, err
	}
	if v.Suspended && !v.ResumeRolling {
		return alreadySuspendedResult(v), nil
	}
	v, err = s.Suspend(core.WithSettleDeployRow(core.WithConfirm(ctx, in.Confirm)), id)
	if err != nil {
		return suspensionResult{}, err
	}
	return newSuspensionResult(v, suspensionSuspended,
		"The service is suspended and no longer runs or serves traffic. The service, its settings, "+
			"environment variables, and disk are kept. Call resume_service to bring it back."), nil
}

// resumeServiceMCP resumes a service a user suspended. One that is not
// suspended is reported as such, and one a resume would not bring back is
// refused with what lifts each hold, both without a write.
func (s *Service) resumeServiceMCP(ctx context.Context, in serviceArgs) (suspensionResult, error) {
	id, err := suspensionServiceID(in.ServiceID)
	if err != nil {
		return suspensionResult{}, err
	}
	v, err := s.Get(ctx, id)
	if err != nil {
		return suspensionResult{}, err
	}
	if !v.Suspended {
		return newSuspensionResult(v, suspensionNotSuspended,
			"The service is not suspended, so there was nothing to resume and nothing was changed. "+
				"If it is not working, check list_deploys and list_logs."), nil
	}
	if err := resumeBlocked(v, v.Suspenders()); err != nil {
		return suspensionResult{}, err
	}
	if v, err = s.Resume(core.WithSettleDeployRow(ctx), id); err != nil {
		return suspensionResult{}, err
	}
	return newSuspensionResult(v, suspensionResumeStarted,
		"bex accepted the resume. Most services come back through a new deploy, which for a service "+
			"built from a Git repo builds the latest commit on its branch: follow it with list_deploys, "+
			"and the service is back once that deploy is live. A web service on the free plan resumes "+
			"without a new deploy. In both cases get_service reports suspended as not_suspended once "+
			"the resume has taken effect."), nil
}

// suspensionServiceID trims raw and refuses, before the lookup, a blank id and
// a Postgres or Key Value id, as Render's tools do: a 400 that reads as
// Render's sentence alone, with no "bad request: " lead (w5/204).
func suspensionServiceID(raw string) (string, error) {
	id, err := mcputil.ServiceID(raw)
	if err != nil {
		return "", err
	}
	var datastore string
	switch kind, _ := ids.KindOf(id); kind {
	case ids.Postgres:
		datastore = "a Postgres database"
	case ids.KeyValue:
		datastore = "a Key Value instance"
	default:
		return id, nil
	}
	return "", core.BadRequestSentence(fmt.Sprintf("%s is %s, not a service. suspend_service and resume_service "+
		"work on web services, private services, background workers, static sites, and cron jobs. Suspend or "+
		"resume a datastore with suspend_postgres, resume_postgres, suspend_keyvalue or resume_keyvalue",
		id, datastore))
}

// alreadySuspendedResult reports a service suspended before this call, with
// who suspended it, offering resume_service only when it would be let through.
func alreadySuspendedResult(v AppView) suspensionResult {
	suspenders := v.Suspenders()
	next := "Call resume_service to bring it back."
	if resumeBlocked(v, suspenders) != nil {
		next = "resume_service cannot bring it back as things stand."
	}
	result := newSuspensionResult(v, suspensionAlreadySuspended,
		"The service was already suspended, so nothing was changed. "+explainSuspenders(v, suspenders)+" "+next)
	result.Suspenders = suspenders
	return result
}

// resumeBlocked refuses a resume that would not bring v back, held by
// suspenders: one no user suspended, and one a user suspended beside a hold a
// resume does not lift. A resume lifts the user's suspension and a crash
// loop's; it does not lift a billing hold, or a suspender this code does not
// know, so a kind added later is refused until someone decides how a resume
// handles it. The refusal is a 409 that reads as Render's sentence alone, with
// no "conflict: " lead (w5/204).
func resumeBlocked(v AppView, suspenders []string) error {
	if !slices.Contains(suspenders, core.SuspenderUser) {
		return core.ConflictSentence(fmt.Sprintf("service %s is suspended, but not by a user. resume_service "+
			"only resumes a service that a user suspended, so nothing was changed. %s",
			toRenderService(v).ID, explainSuspenders(v, suspenders)))
	}
	held := slices.DeleteFunc(slices.Clone(suspenders), func(suspender string) bool {
		return suspender == core.SuspenderUser || suspender == core.SuspenderCrashLoop
	})
	if len(held) > 0 {
		return core.ConflictSentence(fmt.Sprintf("service %s was suspended by a user and also by bex. "+
			"resume_service would not bring it back while bex's suspension is in place, so nothing was "+
			"changed. %s Once that is resolved, call resume_service again.",
			toRenderService(v).ID, explainSuspenders(v, held)))
	}
	return nil
}

// explainSuspenders says, for each suspender, why the service is suspended
// and what lifts it.
func explainSuspenders(v AppView, suspenders []string) string {
	if len(suspenders) == 0 {
		return "bex does not report who suspended it. Check the service in the bex Dashboard."
	}
	explanations := make([]string, 0, len(suspenders))
	for _, suspender := range suspenders {
		explanations = append(explanations, suspender+": "+explainSuspender(v, suspender))
	}
	return "Suspended by " + strings.Join(explanations, " ")
}

func explainSuspender(v AppView, suspender string) string {
	switch suspender {
	case core.SuspenderUser:
		return "a user suspended it."
	case core.SuspenderBilling:
		switch v.BillingSuspension {
		case BillingSuspensionFreeHours:
			return "bex suspended it because the workspace has used its monthly Free instance hours. Free " +
				"web services resume at the start of next month, or the user can move it to a paid plan " +
				"in the bex Dashboard to run it now."
		case BillingSuspensionBandwidth:
			return "bex suspended it because the workspace has used the outbound bandwidth its plan " +
				"includes this month. Its services resume at the start of next month, or the user can add " +
				"a payment method in the bex Dashboard to run them now."
		case BillingSuspensionHighEgress:
			return "bex suspended this Free web service due to a high volume of service-initiated traffic " +
				"to the public internet. It stays suspended until the user moves it to a paid compute plan " +
				"in the bex Dashboard."
		}
		return "bex suspended it for a billing reason, such as an unpaid invoice. The user has to fix the " +
			"workspace's billing in the bex Dashboard."
	case core.SuspenderCrashLoop:
		return "bex suspended it because it kept crashing. Find the crash with list_logs, then the user " +
			"can resume it from the bex Dashboard."
	}
	return "this server does not know this kind of suspension. Check the service in the bex Dashboard."
}

// cronSuspendedMCP words run_cron_job's refusal of a suspended cron job as
// Render's MCP server does since #291, naming resume_service. REST and
// GraphQL keep the shared CRON_SUSPENDED text, which names no tool.
func cronSuspendedMCP(err error) error {
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != CronErrorSuspended {
		return err
	}
	return core.NewConflictError(CronErrorSuspended,
		fmt.Sprintf("cron job %v is suspended and cannot run. Resume it first: with resume_service if this "+
			"server offers that tool, otherwise in the bex Dashboard", coded.Params["serviceId"]), coded.Params)
}
