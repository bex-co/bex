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
	"os"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeNoticeStore hands out each queued notice once, as the claim does.
type fakeNoticeStore struct {
	runs   []store.AutomationRunNotice
	pauses []store.AgentAutomation
	claims int
	err    error
}

func (f *fakeNoticeStore) ClaimAutomationRunNotices(context.Context, time.Time, int) ([]store.AutomationRunNotice, error) {
	f.claims++
	if f.err != nil {
		return nil, f.err
	}
	out := f.runs
	f.runs = nil
	return out, nil
}

func (f *fakeNoticeStore) ClaimAutomationPauseNotices(context.Context, time.Time, int) ([]store.AgentAutomation, error) {
	f.claims++
	out := f.pauses
	f.pauses = nil
	return out, nil
}

func automationFixture(setting string, streak int) store.AgentAutomation {
	return store.AgentAutomation{ID: "aut-c185th5c2rvvnhbfiltg", WorkspaceID: "tea-a", Name: "rt-fix-logic-bugs",
		CreatedBy: "alice", NotifyEmail: setting, NotifyFailureStreak: streak}
}

var noticeFiredAt = time.Date(2026, time.November, 12, 8, 0, 0, 0, time.UTC)

func runNotice(setting, result, outcome string, streak int) store.AutomationRunNotice {
	n := store.AutomationRunNotice{Automation: automationFixture(setting, streak), Result: result, EndedAt: noticeFiredAt,
		Run: store.AgentAutomationRun{FireAt: noticeFiredAt, Outcome: outcome}}
	if outcome == store.AutomationRunStarted {
		n.Run.SessionID = "ags-c185th5c2rvvnhbfiltg"
	}
	return n
}

func TestFailureBackoffMailsPowersOfThree(t *testing.T) {
	var due []int
	for streak := 0; streak <= 30; streak++ {
		if failureBackoffDue(streak) {
			due = append(due, streak)
		}
	}
	if want := []int{1, 3, 9, 27}; len(due) != len(want) || due[0] != 1 || due[1] != 3 || due[2] != 9 || due[3] != 27 {
		t.Fatalf("failures mailed at %v, want %v", due, want)
	}
}

func TestAutomationRunMailDueMatrix(t *testing.T) {
	results := []string{store.AutomationRunResultSucceeded, store.AutomationRunResultFailed, store.AutomationRunResultCanceled}
	want := map[string][]bool{ // succeeded, failed (streak 1), canceled
		store.AutomationNotifyAlways:    {true, true, true},
		store.AutomationNotifyOnFailure: {false, true, false},
		store.AutomationNotifyOnSuccess: {true, false, false},
		store.AutomationNotifyNever:     {false, false, false},
	}
	for setting, row := range want {
		for i, result := range results {
			if got := automationRunMailDue(setting, result, 1); got != row[i] {
				t.Errorf("%s / %s = %v, want %v", setting, result, got, row[i])
			}
		}
		// The backoff applies to every failure mail, Always included.
		if automationRunMailDue(setting, store.AutomationRunResultFailed, 2) {
			t.Errorf("%s mailed the 2nd consecutive failure", setting)
		}
	}
}

func TestAutomationEmailWorkerMailsTheCreatorPerSetting(t *testing.T) {
	st := &fakeNoticeStore{
		runs: []store.AutomationRunNotice{
			runNotice(store.AutomationNotifyOnFailure, store.AutomationRunResultFailed, store.AutomationRunFailedCreate, 1),
			runNotice(store.AutomationNotifyOnFailure, store.AutomationRunResultFailed, store.AutomationRunFailedCreate, 2),
			runNotice(store.AutomationNotifyOnFailure, store.AutomationRunResultSucceeded, store.AutomationRunStarted, 0),
			runNotice(store.AutomationNotifyOnSuccess, store.AutomationRunResultSucceeded, store.AutomationRunStarted, 0),
			runNotice(store.AutomationNotifyNever, store.AutomationRunResultFailed, store.AutomationRunDenied, 1),
		},
	}
	st.runs[0].Run.Error = "the repository bex-co/gone is not connected"
	mailer := &fakeMailer{}
	w := &AutomationEmailWorker{Store: st, Mailer: mailer, Identities: fakeIdentities{"alice": "alice@example.com"},
		DashboardBaseURL: "https://dashboard.bex.co", Clock: func() time.Time { return noticeFiredAt.Add(time.Hour) }}
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 2 {
		t.Fatalf("sent %d mails, want 2 (the 1st failure and the on_success run): %+v", len(mailer.sent), mailer.sent)
	}
	failure, success := mailer.sent[0], mailer.sent[1]
	if failure.to != "alice@example.com" || failure.subject != "[bex] Automation rt-fix-logic-bugs's run failed" ||
		!strings.Contains(failure.body, "could not start its agent session at 2026-11-12 08:00 UTC: the repository bex-co/gone is not connected") ||
		!strings.Contains(failure.body, "https://dashboard.bex.co/automations/aut-c185th5c2rvvnhbfiltg") {
		t.Fatalf("failure mail = %+v", failure)
	}
	if success.subject != "[bex] Automation rt-fix-logic-bugs finished its run" ||
		!strings.Contains(success.body, "https://dashboard.bex.co/agents/ags-c185th5c2rvvnhbfiltg") {
		t.Fatalf("success mail = %+v", success)
	}
}

func TestAutomationRunEmailNamesTheStreakAndTheSessionFailure(t *testing.T) {
	n := runNotice(store.AutomationNotifyOnFailure, store.AutomationRunResultFailed, store.AutomationRunStarted, 3)
	n.SessionFailureReason = "the turn ran out of time"
	subject, msg := automationRunEmail(n, resourcemeta.Config{}, nil)
	body := msg.Text()
	if subject != "[bex] Automation rt-fix-logic-bugs's run failed" ||
		!strings.Contains(body, "The agent session started by automation rt-fix-logic-bugs at 2026-11-12 08:00 UTC failed: the turn ran out of time") ||
		!strings.Contains(body, "It has failed 3 runs in a row") || msg.CTA != nil {
		t.Fatalf("mail = %q\n%s", subject, body)
	}
	// The streak paragraph must agree with the mail-due matrix for this
	// setting: on_failure never mails a success, so it may not promise
	// "again after it next succeeds"; always does mail the next success.
	if strings.Contains(body, "again after it next succeeds") {
		t.Fatalf("on_failure mail promises a success email it will never send:\n%s", body)
	}
	always := runNotice(store.AutomationNotifyAlways, store.AutomationRunResultFailed, store.AutomationRunStarted, 3)
	if _, msg := automationRunEmail(always, resourcemeta.Config{}, nil); !strings.Contains(msg.Text(), "again after it next succeeds") {
		t.Fatalf("always mail does not promise the success email its setting sends:\n%s", msg.Text())
	}
	denied := runNotice(store.AutomationNotifyAlways, store.AutomationRunResultFailed, store.AutomationRunDenied, 1)
	denied.Run.Error = "the connected app that set up this automation was disconnected"
	if _, msg := automationRunEmail(denied, resourcemeta.Config{}, nil); !strings.Contains(msg.Text(), "could not run at") || !strings.Contains(msg.Text(), denied.Run.Error) {
		t.Fatalf("denied mail = %s", msg.Text())
	}
}

// A provider failure reads as its sentence, and a reason that quotes the
// provider's HTML error page never puts the page in the mail (w9/m1195).
func TestAutomationRunEmailNeverCarriesAProvidersHTMLPage(t *testing.T) {
	sentence := "The model provider was unavailable (503) after 10 attempts; retry the session, or wait for the next run if an automation started it."
	for reason, want := range map[string]string{
		sentence: "failed: " + sentence,
		"Internal error: Muse SDK turn failed: API error 503: <!DOCTYPE html><html><body>Error</body></html> (code -32603)": "failed: Internal error: Muse SDK turn failed: API error 503: [HTML page omitted]",
	} {
		n := runNotice(store.AutomationNotifyOnFailure, store.AutomationRunResultFailed, store.AutomationRunStarted, 1)
		n.SessionFailureReason = reason
		_, msg := automationRunEmail(n, resourcemeta.Config{}, nil)
		if text := msg.Text(); !strings.Contains(text, want) || strings.Contains(text, "<") {
			t.Errorf("text = %s\nwant it to hold %q and no markup", text, want)
		}
		if html := msg.HTML(); strings.Contains(html, "&lt;") || strings.Contains(html, "<body>Error") {
			t.Errorf("the HTML mail carries the provider's page:\n%s", html)
		}
	}
}

// The dashboard drops the same page (agent-sessions lib/failure-text.ts), so the
// two patterns must stay equal.
func TestHTMLPagePatternMatchesDashboard(t *testing.T) {
	source, err := os.ReadFile("../../../../dashboard/src/features/agent-sessions/lib/failure-text.ts")
	if err != nil {
		t.Fatal(err)
	}
	if want := "/" + strings.TrimPrefix(htmlPage.String(), "(?i)") + "/i;"; !strings.Contains(string(source), want) {
		t.Errorf("failure-text.ts does not hold %s", want)
	}
}

func TestAutomationEmailWorkerMailsEveryPlatformPause(t *testing.T) {
	never := automationFixture(store.AutomationNotifyNever, 3)
	never.PausedReason = store.AutomationPausedRepeatedFailures
	never.PausedAt = &noticeFiredAt
	st := &fakeNoticeStore{pauses: []store.AgentAutomation{never}}
	mailer := &fakeMailer{}
	w := &AutomationEmailWorker{Store: st, Mailer: mailer, Identities: fakeIdentities{"alice": "alice@example.com"},
		DashboardBaseURL: "https://dashboard.bex.co/", Clock: func() time.Time { return noticeFiredAt.Add(time.Minute) }}
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 1 {
		t.Fatalf("sent %d pause mails, want 1 whatever the email setting", len(mailer.sent))
	}
	mail := mailer.sent[0]
	if mail.subject != "[bex] Automation rt-fix-logic-bugs was paused" ||
		!strings.Contains(mail.body, "three runs in a row could not start an agent session") ||
		!strings.Contains(mail.body, "https://dashboard.bex.co/automations/aut-c185th5c2rvvnhbfiltg") {
		t.Fatalf("pause mail = %+v", mail)
	}
	for reason, phrase := range map[string]string{
		store.AutomationPausedCreatorLostAccess: "a workspace admin can take it over",
		store.AutomationPausedTemplateInvalid:   "no longer validates",
		store.AutomationPausedAppDisconnected:   "the connected app that set it up was disconnected",
	} {
		a := automationFixture(store.AutomationNotifyOnFailure, 0)
		a.PausedReason = reason
		if _, msg := automationPauseEmail(a, resourcemeta.Config{}); !strings.Contains(msg.Text(), phrase) {
			t.Errorf("%s pause mail = %s", reason, msg.Text())
		}
	}
}

// Without SMTP the worker still claims (and drops) notices, so nothing piles
// up to be mailed in bulk once mail is configured; a notice that ended more
// than a day before it was claimed is dropped too, and a creator with no
// address is skipped.
func TestAutomationEmailWorkerDropsWhatItCannotMailInTime(t *testing.T) {
	fresh := runNotice(store.AutomationNotifyAlways, store.AutomationRunResultSucceeded, store.AutomationRunStarted, 0)
	st := &fakeNoticeStore{runs: []store.AutomationRunNotice{fresh}}
	clock := func() time.Time { return noticeFiredAt.Add(time.Hour) }
	if err := (&AutomationEmailWorker{Store: st, Clock: clock}).RunOnce(context.Background()); err != nil || st.claims != 2 || len(st.runs) != 0 {
		t.Fatalf("no mailer: err=%v claims=%d left=%d, want the notice claimed and dropped", err, st.claims, len(st.runs))
	}

	stale := fresh
	stale.EndedAt = noticeFiredAt.Add(-25 * time.Hour)
	pausedLongAgo := automationFixture(store.AutomationNotifyOnFailure, 3)
	pausedLongAgo.PausedReason = store.AutomationPausedRepeatedFailures
	longAgo := noticeFiredAt.Add(-48 * time.Hour)
	pausedLongAgo.PausedAt = &longAgo
	noAddress := fresh
	noAddress.Automation.CreatedBy = "bob"
	st = &fakeNoticeStore{runs: []store.AutomationRunNotice{stale, noAddress}, pauses: []store.AgentAutomation{pausedLongAgo}}
	mailer := &fakeMailer{}
	w := &AutomationEmailWorker{Store: st, Mailer: mailer, Identities: fakeIdentities{"alice": "alice@example.com"}, Clock: clock}
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 0 {
		t.Fatalf("mailed a stale or unaddressable notice: %+v", mailer.sent)
	}
	st.err = errors.New("db down")
	if err := w.RunOnce(context.Background()); err == nil {
		t.Fatal("a failed claim was not reported")
	}
}

// fakeFinalResponses answers each session's final response, recording what
// was asked.
type fakeFinalResponses struct {
	texts map[string]string
	err   error
	asked []string
}

func (f *fakeFinalResponses) AutomationFinalResponse(_ context.Context, a store.AgentAutomation, sessionID string) (string, error) {
	f.asked = append(f.asked, a.ID+" "+sessionID)
	return f.texts[sessionID], f.err
}

// Devin's include_final_response: off by default, and when on only a run-end
// email (a run whose session completed or failed) quotes the session's final
// agent response. A canceled run, a run that started no session and an
// automation that did not ask quote nothing, and their response is not read.
func TestAutomationEmailWorkerQuotesTheFinalResponseOnlyWhenAsked(t *testing.T) {
	notice := func(id, setting, result, outcome string, include bool) store.AutomationRunNotice {
		n := runNotice(setting, result, outcome, 1)
		n.Automation.ID, n.Automation.Name, n.Automation.NotifyIncludeFinalResponse = id, id, include
		if n.Run.SessionID != "" {
			n.Run.SessionID = "ags-" + id
		}
		return n
	}
	st := &fakeNoticeStore{runs: []store.AutomationRunNotice{
		notice("succeeded-on", store.AutomationNotifyAlways, store.AutomationRunResultSucceeded, store.AutomationRunStarted, true),
		notice("failed-on", store.AutomationNotifyAlways, store.AutomationRunResultFailed, store.AutomationRunStarted, true),
		notice("succeeded-off", store.AutomationNotifyAlways, store.AutomationRunResultSucceeded, store.AutomationRunStarted, false),
		notice("canceled-on", store.AutomationNotifyAlways, store.AutomationRunResultCanceled, store.AutomationRunStarted, true),
		notice("nosession-on", store.AutomationNotifyAlways, store.AutomationRunResultFailed, store.AutomationRunFailedCreate, true),
	}}
	responses := &fakeFinalResponses{texts: map[string]string{
		"ags-succeeded-on":  "Opened PR #12 bumping 3 dependencies.",
		"ags-failed-on":     "The test suite failed on node 22.",
		"ags-succeeded-off": "never quoted",
		"ags-canceled-on":   "never quoted",
	}}
	mailer := &fakeMailer{}
	w := &AutomationEmailWorker{Store: st, FinalResponses: responses, Mailer: mailer, Identities: fakeIdentities{"alice": "creator@example.com"},
		Clock: func() time.Time { return noticeFiredAt.Add(time.Hour) }}
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"succeeded-on ags-succeeded-on", "failed-on ags-failed-on"}; !slices.Equal(responses.asked, want) {
		t.Fatalf("read the final response of %v, want only %v", responses.asked, want)
	}
	if len(mailer.sent) != 5 {
		t.Fatalf("sent %d mails, want 5", len(mailer.sent))
	}
	for i, quoted := range []string{"Opened PR #12 bumping 3 dependencies.", "The test suite failed on node 22.", "", "", ""} {
		mail := mailer.sent[i]
		if mail.to != "creator@example.com" {
			t.Errorf("mail %d went to someone other than the creator", i)
		}
		if got := strings.Contains(mail.body, "The agent's final response:"); got != (quoted != "") ||
			(quoted != "" && !strings.Contains(mail.body, "The agent's final response:\n\n"+quoted)) {
			t.Errorf("mail %d (%s) quotes the response = %v, want %q:\n%s", i, mail.subject, got, quoted, mail.body)
		}
		if strings.Contains(mail.body, "never quoted") {
			t.Errorf("mail %d quotes a response it was not asked to:\n%s", i, mail.body)
		}
	}

	// A response that cannot be read still sends the run's email, saying the
	// response is not available.
	responses.err = errors.New("forbidden")
	st.runs = []store.AutomationRunNotice{notice("succeeded-on", store.AutomationNotifyAlways, store.AutomationRunResultSucceeded, store.AutomationRunStarted, true)}
	mailer.sent = nil
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(mailer.sent) != 1 || strings.Contains(mailer.sent[0].body, "Opened PR") ||
		!strings.Contains(mailer.sent[0].body, "The agent's final response is not available to include here") {
		t.Fatalf("unreadable response mail = %+v", mailer.sent)
	}

	// An email that cannot be sent reads no response.
	responses.asked = nil
	st.runs = []store.AutomationRunNotice{notice("succeeded-on", store.AutomationNotifyAlways, store.AutomationRunResultSucceeded, store.AutomationRunStarted, true)}
	if err := (&AutomationEmailWorker{Store: st, FinalResponses: responses, Clock: w.Clock}).RunOnce(context.Background()); err != nil || len(responses.asked) != 0 {
		t.Fatalf("without mail: err=%v, read %v", err, responses.asked)
	}
}

// The quoted response is bounded like the session outcome's summary, says it
// was shortened, and is text the HTML body escapes.
func TestFinalResponseIsBoundedAndEscaped(t *testing.T) {
	n := runNotice(store.AutomationNotifyOnSuccess, store.AutomationRunResultSucceeded, store.AutomationRunStarted, 0)
	long := "First finding.\n\n" + strings.Repeat("x", 9000) + "\n\nLast finding."
	_, msg := automationRunEmail(n, resourcemeta.Config{}, finalResponseParagraphs(long))
	quoted := strings.Join(msg.Paragraphs[2:len(msg.Paragraphs)-1], "\n\n")
	if !strings.HasPrefix(quoted, "First finding.") || !strings.HasSuffix(quoted, "Last finding.") ||
		!strings.Contains(quoted, "[bex: 5031 chars clipped]") || utf8.RuneCountInString(quoted) > maxFinalResponseChars+40 {
		t.Fatalf("quoted %d chars:\n%.300s", utf8.RuneCountInString(quoted), quoted)
	}
	if last := msg.Paragraphs[len(msg.Paragraphs)-1]; last != "The response was shortened in the middle; the session has all of it." {
		t.Fatalf("last paragraph = %q", last)
	}
	short := "All green."
	if _, msg := automationRunEmail(n, resourcemeta.Config{}, finalResponseParagraphs(short)); strings.Contains(msg.Text(), "shortened") {
		t.Fatalf("a short response says it was shortened:\n%s", msg.Text())
	}

	markup := "Fixed <script>alert(1)</script> & <b>bold</b> claims.\nSecond line."
	_, msg = automationRunEmail(n, resourcemeta.Config{}, finalResponseParagraphs(markup))
	if !strings.Contains(msg.Text(), markup) {
		t.Fatalf("the text body does not carry the response as written:\n%s", msg.Text())
	}
	html := msg.HTML()
	if strings.Contains(html, "<script>") || strings.Contains(html, "<b>bold") ||
		!strings.Contains(html, "&lt;script&gt;alert(1)&lt;/script&gt; &amp; &lt;b&gt;bold&lt;/b&gt;") {
		t.Fatalf("the HTML body does not escape the response:\n%s", html)
	}
}
