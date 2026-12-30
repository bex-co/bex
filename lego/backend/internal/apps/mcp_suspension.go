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
	"fmt"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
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

func (s *Service) parseSuspensionServiceID(ctx context.Context, verb, raw string) (string, error) {
	id, err := suspensionServiceID(raw)
	if err != nil {
		if authErr := s.AuthorizeAs(core.WithDeferredAllowedWriteAudit(ctx), verb, core.RelCanOperate); authErr != nil {
			return "", authErr
		}
		return "", err
	}
	return id, nil
}

// suspendServiceMCP suspends a service that is running. One already suspended
// is reported with its suspenders and not written to, which includes one bex
// suspended for billing: suspending it would change nothing a caller can see.
// A service whose Resume deploy is rolling reads suspended but is coming back,
// so it is suspended, which ends that resume as a Suspend does on every
// surface. Authorization (RelCanOperate + requireUnprotected) always runs
// first in the single-fetch suspend path (w9/m801, w31/485).
func (s *Service) suspendServiceMCP(ctx context.Context, in serviceConfirmArgs) (suspensionResult, error) {
	id, err := s.parseSuspensionServiceID(ctx, core.AuditVerbSuspend, in.ServiceID)
	if err != nil {
		return suspensionResult{}, err
	}
	v, changed, err := s.suspend(core.WithSettleDeployRow(core.WithConfirm(ctx, in.Confirm)), id, true)
	if err != nil {
		return suspensionResult{}, mcputil.RelayedMissingService(err, id)
	}
	if !changed {
		return alreadySuspendedResult(v), nil
	}
	return newSuspensionResult(v, suspensionSuspended,
		"The service is suspended and no longer runs or serves traffic. The service, its settings, "+
			"environment variables, and disk are kept. Call resume_service to bring it back."), nil
}

// resumeServiceMCP resumes a service a user suspended. One that is not
// suspended is reported as such, and one a resume would not bring back is
// refused with what lifts each hold, both without a write. Authorization
// (RelCanOperate + requireUnprotected) always runs first in the single-fetch
// resumeService path (w9/m801, w31/485).
func (s *Service) resumeServiceMCP(ctx context.Context, in serviceArgs) (suspensionResult, error) {
	id, err := s.parseSuspensionServiceID(ctx, core.AuditVerbResume, in.ServiceID)
	if err != nil {
		return suspensionResult{}, err
	}
	v, resumed, err := s.resumeService(core.WithSettleDeployRow(ctx), id, resumeMCP)
	if err != nil {
		return suspensionResult{}, mcputil.RelayedMissingService(err, id)
	}
	if !resumed {
		return newSuspensionResult(v, suspensionNotSuspended,
			"The service is not suspended, so there was nothing to resume and nothing was changed. "+
				"If it is not working, check list_deploys and list_logs."), nil
	}
	return newSuspensionResult(v, suspensionResumeStarted,
		"bex accepted the resume. Most services come back through a new deploy, which for a service "+
			"built from a Git repo builds the latest commit on its branch: follow it with list_deploys, "+
			"and the service is back once that deploy is live. A web service on the free plan resumes "+
			"without a new deploy. In both cases get_service reports suspended as not_suspended once "+
			"the resume has taken effect."), nil
}

// checkSuspensionServiceID is suspend_service's and resume_service's check of
// a call that names no workspace (mcputil.AddTool): Render's handler refuses a
// blank or datastore id before it reads the workspace, with no check of the
// caller first, so the authorization parseSuspensionServiceID makes ahead of
// the refusal does not run there; the gate has checked the call's scope.
func checkSuspensionServiceID(raw string) error {
	_, err := suspensionServiceID(raw)
	return err
}

// suspensionServiceID trims raw and refuses, before the lookup, a blank id and
// a Postgres or Key Value id (matching Render's dpg-/red- prefix check,
// including Render-format IDs with w-z or short suffixes, w9/m801 / w31/510),
// as Render's tools do: a 400 that reads as Render's sentence alone, with no
// "bad request: " lead (w5/204).
func suspensionServiceID(raw string) (string, error) {
	id, err := mcputil.ServiceID(raw)
	if err != nil {
		return "", err
	}
	var datastore string
	switch {
	case strings.HasPrefix(id, "dpg-"):
		datastore = "a Postgres database"
	case strings.HasPrefix(id, "red-"):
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

type mcpCronRulesKey struct{}

// withMCPCronRules marks a cron run verb's call coming from an MCP tool, so
// its post-authz refusal of a service that is not a cron job, and
// run_cron_job's and cancel_cron_job_run's of a suspended one, use pinned
// render-mcp-server's exact bare guidance sentences while REST and GraphQL
// keep their own errors (w9/m801, w31/519, w34-routine/586).
func withMCPCronRules(ctx context.Context) context.Context {
	return context.WithValue(ctx, mcpCronRulesKey{}, true)
}

func isMCPCronRules(ctx context.Context) bool {
	v, _ := ctx.Value(mcpCronRulesKey{}).(bool)
	return v
}

// mcpCronJobRefusal enforces pinned render-oss/render-mcp-server@b9c331b
// pkg/service/repo.go's getCronJob refusals on an already-authorized App for
// both run_cron_job and cancel_cron_job_run.
func mcpCronJobRefusal(a *appv1alpha1.App) error {
	if a.Spec.Type != appv1alpha1.TypeCronJob {
		return mcpNotCronJob(a)
	}
	if a.Spec.Suspended {
		return core.ConflictSentence(fmt.Sprintf(
			"cron job %s is suspended and cannot run. Resume it first: with resume_service if this server offers that tool, otherwise in the bex Dashboard",
			publicID(a)))
	}
	return nil
}

func mcpNotCronJob(a *appv1alpha1.App) error {
	return core.BadRequestSentence(fmt.Sprintf(
		"service %s is a %s, not a cron job. Cron job runs only apply to cron jobs; use trigger_deploy to redeploy other service types",
		publicID(a), effectiveType(a.Spec.Type)))
}

// notCronJob is a cron run read's refusal of the service a, which the caller
// may read and which is not a cron job: its type on MCP, as run_cron_job says
// it, and absent on REST and GraphQL. A suspended cron job's runs still read.
func notCronJob(ctx context.Context, a *appv1alpha1.App, absent error) error {
	if isMCPCronRules(ctx) {
		return mcpNotCronJob(a)
	}
	return absent
}
