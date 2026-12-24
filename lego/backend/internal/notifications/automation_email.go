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

package notifications

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/agenttranscript"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/email"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Agent automation emails (w9/m343, ADR101 D7). Devin Automations offer an
// Email notification action sent Always, On failure or On success, and send
// failure notifications on a backoff (after the 1st, 3rd, 9th... consecutive
// failure, resuming on the next success). Each automation's notify_email
// picks the outcomes; a platform auto-pause is always mailed. Notices are
// claimed before they are sent, so each is mailed at most once and never
// retried, as the build-minutes notices are. A notice older than
// automationEmailMaxAge when claimed (the worker was down, or mail was not
// configured yet) is dropped rather than mailed late.
const (
	automationEmailPollInterval = 15 * time.Second
	automationEmailBatch        = 50
	automationEmailMaxAge       = 24 * time.Hour
	// maxFinalResponseChars bounds the final response an email quotes, as
	// the session outcome's summary is bounded (ADR094 D7).
	maxFinalResponseChars = 4000
)

// AutomationNoticeStore is the durable seam; *store.PGStore satisfies it.
type AutomationNoticeStore interface {
	ClaimAutomationRunNotices(ctx context.Context, now time.Time, limit int) ([]store.AutomationRunNotice, error)
	ClaimAutomationPauseNotices(ctx context.Context, now time.Time, limit int) ([]store.AgentAutomation, error)
}

// AutomationFinalResponseReader reads the final agent response of the session
// an automation's run started, as the automation's creator;
// agentsessions.AutomationFinalResponses satisfies it.
type AutomationFinalResponseReader interface {
	AutomationFinalResponse(ctx context.Context, a store.AgentAutomation, sessionID string) (string, error)
}

// AutomationEmailWorker mails an automation's creator about its runs and its
// platform pauses. Without SMTP or an identity lookup it still claims notices,
// so the backlog cannot build up and be mailed in bulk once mail is configured.
// Without FinalResponses an email that should quote the final response says
// it is not available.
type AutomationEmailWorker struct {
	Store            AutomationNoticeStore
	FinalResponses   AutomationFinalResponseReader
	Mailer           Mailer
	Identities       EmailLookup
	DashboardBaseURL string
	Clock            func() time.Time
	PollInterval     time.Duration
}

// automationMail is one notice due to its automation's creator.
type automationMail struct {
	automation store.AgentAutomation
	kind       string
	subject    string
	msg        email.Message
}

// Run polls until cancellation.
func (w *AutomationEmailWorker) Run(ctx context.Context) {
	interval := w.PollInterval
	if interval <= 0 {
		interval = automationEmailPollInterval
	}
	core.Poll(ctx, "notifications: automation email worker", interval, w.RunOnce)
}

func (w *AutomationEmailWorker) now() time.Time {
	if w.Clock != nil {
		return w.Clock()
	}
	return time.Now()
}

// RunOnce claims one batch of run notices and one of pause notices and mails
// the ones due.
func (w *AutomationEmailWorker) RunOnce(ctx context.Context) error {
	if w.Store == nil {
		return errors.New("automation email worker store is required")
	}
	now := w.now()
	runs, err := w.Store.ClaimAutomationRunNotices(ctx, now, automationEmailBatch)
	if err != nil {
		return fmt.Errorf("claim automation run notices: %w", err)
	}
	links := resourcemeta.Config{DashboardBaseURL: w.DashboardBaseURL}
	var due []automationMail
	for _, n := range runs {
		if now.Sub(n.EndedAt) > automationEmailMaxAge ||
			!automationRunMailDue(n.Automation.NotifyEmail, n.Result, n.Automation.NotifyFailureStreak) {
			continue
		}
		subject, msg := automationRunEmail(n, links, w.finalResponse(ctx, n))
		due = append(due, automationMail{n.Automation, "run " + n.Result, subject, msg})
	}
	pauses, err := w.Store.ClaimAutomationPauseNotices(ctx, now, automationEmailBatch)
	if err != nil {
		return fmt.Errorf("claim automation pause notices: %w", err)
	}
	for _, a := range pauses {
		if a.PausedAt != nil && now.Sub(*a.PausedAt) > automationEmailMaxAge {
			continue
		}
		subject, msg := automationPauseEmail(a, links)
		due = append(due, automationMail{a, "pause " + a.PausedReason, subject, msg})
	}
	w.mailCreators(ctx, due)
	return nil
}

// finalResponse is the paragraphs a run's email quotes its session's final
// agent response in (Devin's include_final_response), nil when it quotes
// none: only an automation that asks for it, and only a run-end email, one
// for a run whose session completed or failed (Devin's end_success and
// failed). A canceled run, a run that started no session and an email that
// cannot be sent read nothing. A response that cannot be read, or that the
// creator may no longer read, is quoted as not available.
func (w *AutomationEmailWorker) finalResponse(ctx context.Context, n store.AutomationRunNotice) []string {
	if !n.Automation.NotifyIncludeFinalResponse || n.Run.SessionID == "" ||
		(n.Result != store.AutomationRunResultSucceeded && n.Result != store.AutomationRunResultFailed) ||
		w.Mailer == nil || w.Identities == nil {
		return nil
	}
	text := ""
	if w.FinalResponses != nil {
		if read, err := w.FinalResponses.AutomationFinalResponse(ctx, n.Automation, n.Run.SessionID); err != nil {
			log.Printf("notifications: automation %s run final response not read: %v", n.Automation.ID, err)
		} else {
			text = read
		}
	}
	return finalResponseParagraphs(text)
}

// mailCreators sends each notice to its automation's creator, resolving every
// creator's address in one lookup. Notices are already claimed, so a failure
// is logged, not retried; log lines never carry the address.
func (w *AutomationEmailWorker) mailCreators(ctx context.Context, due []automationMail) {
	if len(due) == 0 {
		return
	}
	if w.Mailer == nil || w.Identities == nil {
		log.Printf("notifications: %d automation notices not emailed (SMTP or identity lookup unavailable)", len(due))
		return
	}
	subjects := make([]string, 0, len(due))
	for _, m := range due {
		if !slices.Contains(subjects, m.automation.CreatedBy) {
			subjects = append(subjects, m.automation.CreatedBy)
		}
	}
	emails, lookupErr := w.Identities.LookupEmails(ctx, subjects)
	for _, m := range due {
		a := m.automation
		addr := emails[a.CreatedBy]
		if addr == "" {
			log.Printf("notifications: automation %s %s notice not emailed (creator address unresolved: %v)", a.ID, m.kind, lookupErr)
			continue
		}
		if err := w.Mailer.Send(ctx, addr, m.subject, m.msg.Text(), m.msg.HTML()); err != nil {
			if permanentRejection(err) {
				log.Printf("notifications: automation %s %s notice not emailed (address rejected: %v)", a.ID, m.kind, err)
			} else {
				log.Printf("notifications: automation %s %s notice not emailed: %v", a.ID, m.kind, err)
			}
			continue
		}
		log.Printf("notifications: automation %s %s notice emailed to its creator", a.ID, m.kind)
	}
}

// automationRunMailDue applies the email setting to one run's result. A
// failure is mailed only when the consecutive-failure streak (counting this
// run) is a power of three: the 1st, 3rd, 9th, 27th... A canceled run is
// mailed only under always.
func automationRunMailDue(setting, result string, failureStreak int) bool {
	switch result {
	case store.AutomationRunResultSucceeded:
		return setting == store.AutomationNotifyAlways || setting == store.AutomationNotifyOnSuccess
	case store.AutomationRunResultFailed:
		return (setting == store.AutomationNotifyAlways || setting == store.AutomationNotifyOnFailure) &&
			failureBackoffDue(failureStreak)
	default:
		return setting == store.AutomationNotifyAlways
	}
}

func failureBackoffDue(streak int) bool {
	if streak < 1 {
		return false
	}
	for streak%3 == 0 {
		streak /= 3
	}
	return streak == 1
}

// Dashboard routes the notices link to.
const (
	automationsDashboardRoute   = "automations"
	agentSessionsDashboardRoute = "agents"
)

// automationRunEmail is a run's email; finalResponse is the paragraphs that
// quote the session's final agent response (AutomationEmailWorker.finalResponse).
func automationRunEmail(n store.AutomationRunNotice, links resourcemeta.Config, finalResponse []string) (string, email.Message) {
	a, run := n.Automation, n.Run
	fired := run.FireAt.UTC().Format("2006-01-02 15:04 UTC")
	var title, paragraph string
	switch n.Result {
	case store.AutomationRunResultSucceeded:
		title = fmt.Sprintf("Automation %s finished its run", a.Name)
		paragraph = fmt.Sprintf("The run of automation %s that fired at %s finished: its agent session completed.", a.Name, fired)
	case store.AutomationRunResultCanceled:
		title = fmt.Sprintf("Automation %s's run was canceled", a.Name)
		paragraph = fmt.Sprintf("The agent session started by automation %s at %s was canceled before it finished.", a.Name, fired)
	default:
		title = fmt.Sprintf("Automation %s's run failed", a.Name)
		switch run.Outcome {
		case store.AutomationRunDenied:
			paragraph = fmt.Sprintf("Automation %s could not run at %s: %s", a.Name, fired, runErrorText(run.Error))
		case store.AutomationRunFailedCreate:
			paragraph = fmt.Sprintf("Automation %s could not start its agent session at %s: %s", a.Name, fired, runErrorText(run.Error))
		default:
			paragraph = fmt.Sprintf("The agent session started by automation %s at %s failed: %s", a.Name, fired, runErrorText(n.SessionFailureReason))
		}
	}
	msg := email.Message{Title: title, Paragraphs: []string{paragraph}}
	if n.Result == store.AutomationRunResultFailed && a.NotifyFailureStreak > 1 {
		// Only always mails the next success (automationRunMailDue), so only
		// it may promise that email; on_failure's count merely resets.
		tail := "and the count starts over when it next succeeds."
		if a.NotifyEmail == store.AutomationNotifyAlways {
			tail = "and again after it next succeeds."
		}
		msg.Paragraphs = append(msg.Paragraphs, fmt.Sprintf(
			"It has failed %d runs in a row. While it keeps failing, bex emails after the 1st, 3rd and 9th failure and so on, %s",
			a.NotifyFailureStreak, tail))
	}
	msg.Paragraphs = append(msg.Paragraphs, finalResponse...)
	if url := links.DashboardURL(agentSessionsDashboardRoute, run.SessionID); url != "" {
		msg.CTA = &email.CTA{Lead: "See what the agent did", Label: "Open the session", URL: url}
	} else if url := links.DashboardURL(automationsDashboardRoute, a.ID); url != "" {
		msg.CTA = &email.CTA{Lead: "See the automation's runs", Label: "Open the automation", URL: url}
	}
	msg.Footer = []string{"You get this email because of the automation's email notification setting. Change it on the automation's page."}
	return "[bex] " + title, msg
}

// finalResponseParagraphs quotes a final agent response as the email's own
// paragraphs, split at blank lines, which the email builder escapes in HTML. A
// response over maxFinalResponseChars keeps its head and tail around the
// marker the session outcome's summary uses, and says so.
func finalResponseParagraphs(text string) []string {
	quoted := agenttranscript.ClipHeadTail(text, maxFinalResponseChars)
	shortened := quoted != text
	quoted = strings.TrimSpace(strings.ReplaceAll(quoted, "\r\n", "\n"))
	if quoted == "" {
		return []string{"The agent's final response is not available to include here; the session shows everything it did."}
	}
	out := []string{"The agent's final response:"}
	for _, p := range strings.Split(quoted, "\n\n") {
		if strings.TrimSpace(p) != "" {
			out = append(out, strings.Trim(p, "\n"))
		}
	}
	if shortened {
		out = append(out, "The response was shortened in the middle; the session has all of it.")
	}
	return out
}

// htmlPage finds where a provider's HTML error page begins in a failure
// reason. The dashboard drops the page the same way (agent-sessions
// lib/failure-text.ts).
var htmlPage = regexp.MustCompile(`(?i)<(?:!doctype|html|head|body|title|meta|style|script|center|h1|div)\b`)

// runErrorText is a failure reason as the email shows it. A model provider's
// failure is already one sentence (w9/m1195); a reason the driver could not
// classify may still quote an HTML page, which is left out.
func runErrorText(text string) string {
	if text == "" {
		return "no reason was recorded."
	}
	if at := htmlPage.FindStringIndex(text); at != nil {
		return text[:at[0]] + "[HTML page omitted]"
	}
	return text
}

func automationPauseEmail(a store.AgentAutomation, links resourcemeta.Config) (string, email.Message) {
	title := fmt.Sprintf("Automation %s was paused", a.Name)
	var why string
	switch a.PausedReason {
	case store.AutomationPausedRepeatedFailures:
		why = "three runs in a row could not start an agent session"
	case store.AutomationPausedCreatorLostAccess:
		why = "its creator can no longer start agent sessions in this workspace; a workspace admin can take it over"
	case store.AutomationPausedTemplateInvalid:
		why = "its saved schedule or session template no longer validates; edit it before resuming"
	case store.AutomationPausedAppDisconnected:
		why = "the connected app that set it up was disconnected"
	default:
		why = "the platform stopped it"
	}
	msg := email.Message{Title: title, Paragraphs: []string{
		fmt.Sprintf("bex paused automation %s because %s.", a.Name, why),
		"It will not run again until it is resumed.",
	}}
	if url := links.DashboardURL(automationsDashboardRoute, a.ID); url != "" {
		msg.CTA = &email.CTA{Lead: "See the reason and resume it", Label: "Open the automation", URL: url}
	}
	return "[bex] " + title, msg
}
