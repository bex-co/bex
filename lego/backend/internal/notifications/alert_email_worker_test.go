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
	"net/textproto"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestClassifyAlertEmail(t *testing.T) {
	fact := func(typ store.ServiceEventFactType, status string) store.WebhookEventRow {
		return store.WebhookEventRow{Source: store.EventSourceFact, FactType: string(typ), Status: status}
	}
	for _, tc := range []struct {
		name  string
		row   store.WebhookEventRow
		event string
	}{
		{"unhealthy", fact(store.EventFactServerFailed, ""), store.AlertEmailServerFailed},
		{"lost with its node", fact(store.EventFactServerHardwareFailure, ""), store.AlertEmailServerFailed},
		{"image pull", fact(store.EventFactImagePullFailed, ""), store.AlertEmailImagePullFailed},
		{"cron failed", fact(store.EventFactCronRunEnded, store.EventStatusFailed), store.AlertEmailCronFailed},
		{"cron succeeded", fact(store.EventFactCronRunEnded, store.EventStatusSucceeded), ""},
		{"cron canceled", fact(store.EventFactCronRunEnded, store.EventStatusCanceled), ""},
		{"one-off job failed (Render: Slack only)", fact(store.EventFactJobRunEnded, store.EventStatusFailed), ""},
		{"recovered (Render: Slack only)", fact(store.EventFactServerAvailable, ""), ""},
		{"suspended by a user", fact(store.EventFactServiceSuspended, ""), ""},
		{"deploy row", store.WebhookEventRow{Source: store.EventSourceDeploy, Status: store.DeployBuildFailed}, ""},
	} {
		event, _, ok := classifyAlertEmail(tc.row)
		if event != tc.event || ok != (tc.event != "") {
			t.Errorf("%s: classify = %q,%v want %q", tc.name, event, ok, tc.event)
		}
	}
}

func TestFailurePolicyDecidesWhoIsMailed(t *testing.T) {
	on := store.AlertEmailRecipient{DeployFailed: true}
	off := store.AlertEmailRecipient{DeployFailed: false}
	for _, tc := range []struct {
		toSend, notifyOnFail string
		wantOn, wantOff      bool
	}{
		{"", "", true, false},
		{appv1alpha1.NotificationsToSendDefault, "", true, false},
		{appv1alpha1.NotificationsToSendNone, "", false, false},
		{appv1alpha1.NotificationsToSendFailure, "", true, true},
		{appv1alpha1.NotificationsToSendAll, "", true, true},
		{"", "notify", true, true},
		{"", "ignore", false, false},
		// The richer policy wins over the legacy field.
		{appv1alpha1.NotificationsToSendNone, "notify", false, false},
	} {
		// Under Render's default workspace policy (email on, failure only).
		policy := emailPolicy{owner: defaultOwnerPolicy, service: appv1alpha1.EffectiveNotificationsToSendFor(tc.toSend, tc.notifyOnFail)}
		if got := policy.wants(levelFailure, toggleFailed, alertPrefs(on)); got != tc.wantOn {
			t.Errorf("%q/%q opted-in member = %v, want %v", tc.toSend, tc.notifyOnFail, got, tc.wantOn)
		}
		if got := policy.wants(levelFailure, toggleFailed, alertPrefs(off)); got != tc.wantOff {
			t.Errorf("%q/%q opted-out member = %v, want %v", tc.toSend, tc.notifyOnFail, got, tc.wantOff)
		}
	}
}

func TestAlertEmailCopy(t *testing.T) {
	at := time.Date(2026, 11, 3, 1, 2, 3, 0, time.UTC)
	single, msg := alertEmail(store.AlertEmailStream{
		Event: store.AlertEmailServerFailed, ResourceID: "srv-1", ResourceName: "api",
		Occurrences: []time.Time{at}, PendingCount: 1,
	}, "https://dashboard.example/services/srv-1/events")
	if single != "Service unavailable: api" || !strings.Contains(msg.Text(), "2026-11-03 01:02:03 UTC") ||
		!strings.Contains(msg.Text(), "https://dashboard.example/services/srv-1/events") {
		t.Errorf("single = %q / %q", single, msg.Text())
	}

	last := at.Add(-time.Hour)
	times := make([]time.Time, 0, store.AlertEmailOccurrenceCap+5)
	for i := store.AlertEmailOccurrenceCap + 4; i >= 0; i-- { // unsorted on purpose
		times = append(times, at.Add(time.Duration(i)*time.Second))
	}
	digest, msg := alertEmail(store.AlertEmailStream{
		Event: store.AlertEmailCronFailed, ResourceName: "nightly",
		Occurrences: times, PendingCount: 40, LastMailedAt: &last,
	}, "")
	text := msg.Text()
	if digest != "Cron job failed: nightly (40 times)" {
		t.Errorf("digest subject = %q", digest)
	}
	newest := at.Add(time.Duration(store.AlertEmailOccurrenceCap+4) * time.Second)
	for _, want := range []string{"40 times since 2026-11-03 00:02 UTC", "and 20 earlier", newest.Format("15:04:05")} {
		if !strings.Contains(text, want) {
			t.Errorf("digest text lacks %q: %q", want, text)
		}
	}
	if strings.Contains(text, at.Format("15:04:05 UTC")) {
		t.Errorf("digest listed more than the newest %d times", store.AlertEmailOccurrenceCap)
	}

	// w6/m634: a health check's result is its own paragraph after the lead.
	_, msg = alertEmail(store.AlertEmailStream{
		Event: store.AlertEmailServerFailed, ResourceName: "api", Detail: "HTTP health check failed (timed out after 5 seconds)",
		Occurrences: []time.Time{at}, PendingCount: 1,
	}, "")
	if len(msg.Paragraphs) < 2 || msg.Paragraphs[1] != "HTTP health check failed (timed out after 5 seconds)" {
		t.Errorf("server failed with a result = %q", msg.Paragraphs)
	}

	blueprint, msg := alertEmail(store.AlertEmailStream{
		Event: store.AlertEmailBlueprintSyncFailed, ResourceName: "stack", Detail: "unknown plan",
		Occurrences: []time.Time{at}, PendingCount: 1,
	}, "")
	if blueprint != "Blueprint sync failed: stack" || !strings.Contains(msg.Text(), "unknown plan") {
		t.Errorf("blueprint = %q / %q", blueprint, msg.Text())
	}
}

type fakeAlertStore struct {
	AlertEmailStore
	streams    []store.AlertEmailStream
	completed  []store.AlertEmailStream
	dropped    []store.AlertEmailStream
	retried    map[string]time.Time
	results    map[string]string
	resultKeys []string
	own        map[string]string
}

func (f *fakeAlertStore) IsMember(context.Context, string, string) (bool, error) {
	return true, nil
}

func (f *fakeAlertStore) WorkspaceEmails(context.Context, []string) (map[string]string, error) {
	return f.own, nil
}

func (f *fakeAlertStore) AlertFactMessages(_ context.Context, rows []store.WebhookEventRow) (map[string]string, error) {
	for _, r := range rows {
		f.resultKeys = append(f.resultKeys, r.Key)
	}
	return f.results, nil
}

func (f *fakeAlertStore) DropAlertEmailStream(_ context.Context, st store.AlertEmailStream) (bool, error) {
	f.dropped = append(f.dropped, st)
	return true, nil
}

func (f *fakeAlertStore) ClaimDueAlertEmailStreams(context.Context, time.Time, time.Time, int) ([]store.AlertEmailStream, error) {
	out := f.streams
	f.streams = nil
	return out, nil
}

func (f *fakeAlertStore) CompleteAlertEmailStream(_ context.Context, st store.AlertEmailStream, _ time.Time, _ time.Duration) (bool, error) {
	f.completed = append(f.completed, st)
	return true, nil
}

func (f *fakeAlertStore) RetryAlertEmailStream(_ context.Context, st store.AlertEmailStream, next time.Time) (bool, error) {
	if f.retried == nil {
		f.retried = map[string]time.Time{}
	}
	f.retried[st.Subject] = next
	return true, nil
}

type scriptedMailer map[string]error

func (m scriptedMailer) Send(_ context.Context, to, _, _, _ string) error { return m[to] }

type staticEmails struct {
	addrs map[string]string
	err   error
}

func (e staticEmails) LookupEmails(context.Context, []string) (map[string]string, error) {
	return e.addrs, e.err
}

func TestAlertEmailSendOutcomes(t *testing.T) {
	now := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	stream := func(subject string, attempts int) store.AlertEmailStream {
		return store.AlertEmailStream{Subject: subject, Event: store.AlertEmailServerFailed, ResourceID: "srv-1",
			ResourceName: "api", PendingCount: 1, Occurrences: []time.Time{now}, Attempts: attempts}
	}
	st := &fakeAlertStore{streams: []store.AlertEmailStream{
		stream("ok", 0), stream("noaddr", 0), stream("rejected", 0), stream("flaky", 2), stream("exhausted", alertEmailMaxAttempts-1),
	}}
	w := &AlertEmailWorker{
		Store: st, Clock: func() time.Time { return now },
		Identities: staticEmails{addrs: map[string]string{"ok": "ok@x", "rejected": "rejected@x", "flaky": "flaky@x", "exhausted": "exhausted@x"}},
		Mailer: scriptedMailer{
			"rejected@x":  &textproto.Error{Code: 550, Msg: "no such mailbox"},
			"flaky@x":     errors.New("connection reset"),
			"exhausted@x": errors.New("connection reset"),
		},
	}
	if err := w.send(t.Context()); err == nil {
		t.Fatal("a transient failure must surface as a tick error")
	}
	completed := map[string]bool{}
	for _, c := range st.completed {
		completed[c.Subject] = true
	}
	if len(st.dropped) != 1 || st.dropped[0].Subject != "exhausted" {
		t.Errorf("dropped = %+v, want only the exhausted stream (not recorded as mailed)", st.dropped)
	}
	for _, s := range []string{"ok", "noaddr", "rejected"} {
		if !completed[s] {
			t.Errorf("%s not completed (completed=%v)", s, completed)
		}
	}
	if completed["flaky"] {
		t.Error("a transient failure was completed instead of retried")
	}
	if next, ok := st.retried["flaky"]; !ok || next != now.Add(pushRetryDelay(3)) {
		t.Errorf("flaky retried at %v, want %v (attempt 3 backoff)", next, now.Add(pushRetryDelay(3)))
	}

	// An identity lookup that failed leaves an unresolved stream for retry.
	st = &fakeAlertStore{streams: []store.AlertEmailStream{stream("unread", 0)}}
	w.Store, w.Identities = st, staticEmails{err: errors.New("kratos down")}
	_ = w.send(t.Context())
	if _, ok := st.retried["unread"]; !ok || len(st.completed) != 0 {
		t.Errorf("unresolved address: retried=%v completed=%v", st.retried, st.completed)
	}
}

type enqueueRecorder struct {
	own        map[string]string
	recipients []store.AlertEmailRecipient
	watermark  string
	items      []store.AlertEmailItem
}

func (r *enqueueRecorder) WorkspaceEmails(context.Context, []string) (map[string]string, error) {
	return r.own, nil
}

func (r *enqueueRecorder) ListAlertEmailRecipientsFor(_ context.Context, tenantID string) ([]store.AlertEmailRecipient, error) {
	var out []store.AlertEmailRecipient
	for _, rec := range r.recipients {
		if rec.TenantID == tenantID {
			out = append(out, rec)
		}
	}
	return out, nil
}

func (r *enqueueRecorder) EnqueueAlertEmails(_ context.Context, watermark string, items []store.AlertEmailItem, _ time.Duration, _ time.Time, _ string) error {
	r.watermark = watermark
	r.items = append(r.items, items...)
	return nil
}

// w2/m253: a crash-loop suspension is a failure notification for the
// suspended service's workspace only, keyed so replicas mail it once.
func TestCrashLoopNotifierEnqueuesTheSuspension(t *testing.T) {
	since := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	rec := &enqueueRecorder{recipients: []store.AlertEmailRecipient{
		{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
		{TenantID: "tea-a", Subject: "bob", DeployFailed: false},
		{TenantID: "tea-b", Subject: "carol", DeployFailed: true},
	}}
	n := CrashLoopNotifier{Store: rec, Window: 24 * time.Hour,
		Policy: func(context.Context, string, string) (string, error) {
			return appv1alpha1.NotificationsToSendDefault, nil
		}}
	if err := n.NotifyCrashLoopSuspended(t.Context(), "tea-a", "srv-1", "api", since, since.Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if rec.watermark != "" || len(rec.items) != 1 {
		t.Fatalf("watermark=%q items=%+v, want one cursor-less item for alice", rec.watermark, rec.items)
	}
	item := rec.items[0]
	if item.Subject != "alice" || item.Event != store.AlertEmailServiceSuspended || item.SourceKey != "crashloop:srv-1:2026-11-02T12:00:00Z" {
		t.Errorf("item = %+v", item)
	}
	subject, msg := alertEmail(store.AlertEmailStream{Event: item.Event, ResourceName: item.ResourceName, Detail: item.Detail,
		Occurrences: []time.Time{item.OccurredAt}, PendingCount: 1}, "")
	if subject != "Service suspended: api" || !strings.Contains(msg.Text(), "over 24 hours") || strings.Contains(msg.Text(), "24h0m0s") {
		t.Errorf("suspension mail = %q / %q", subject, msg.Text())
	}

	rec.items = nil
	n.Policy = func(context.Context, string, string) (string, error) { return appv1alpha1.NotificationsToSendNone, nil }
	if err := n.NotifyCrashLoopSuspended(t.Context(), "tea-a", "srv-1", "api", since, since); err != nil || len(rec.items) != 0 {
		t.Errorf("policy none: err=%v items=%+v", err, rec.items)
	}
}

// w2/m255: a disk over 80% is a failure notification; back below 80% is sent
// only to "all notifications", as Render documents.
func TestDiskUsageNotifierLevels(t *testing.T) {
	d := store.DiskUsageDetails{DiskID: "dsk-1", DiskName: "data", MountPath: "/data", UsagePercent: 85.5, ThresholdPercent: 80}
	for _, tc := range []struct {
		policy    string
		workspace string // the workspace policy's level; "" = no row (Render's default)
		high      bool
		wantItems int
	}{
		{appv1alpha1.NotificationsToSendDefault, "", true, 1},
		{appv1alpha1.NotificationsToSendDefault, "", false, 0},
		{appv1alpha1.NotificationsToSendFailure, "", false, 0},
		{appv1alpha1.NotificationsToSendAll, "", false, 2},
		{appv1alpha1.NotificationsToSendNone, "", true, 0},
		// w3/m271: a service on default follows the workspace policy. "all"
		// sends the recovery to every member (no member preference speaks
		// about it); "none" suppresses even the failure.
		{appv1alpha1.NotificationsToSendDefault, appv1alpha1.NotificationsToSendAll, false, 2},
		{appv1alpha1.NotificationsToSendDefault, appv1alpha1.NotificationsToSendNone, true, 0},
		// An explicit service override still wins over the workspace.
		{appv1alpha1.NotificationsToSendFailure, appv1alpha1.NotificationsToSendAll, false, 0},
		{appv1alpha1.NotificationsToSendAll, appv1alpha1.NotificationsToSendNone, false, 2},
	} {
		rec := &enqueueRecorder{recipients: []store.AlertEmailRecipient{
			{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
			{TenantID: "tea-a", Subject: "bob", DeployFailed: false},
		}}
		policy := tc.policy
		n := DiskUsageNotifier{Store: rec, Policy: func(context.Context, string, string) (string, error) { return policy, nil }}
		if tc.workspace != "" {
			n.Owners = staticOwners(OwnerPolicy{EmailEnabled: true, NotificationsToSend: tc.workspace})
		}
		if err := n.NotifyDiskUsage(t.Context(), "tea-a", "srv-1", "db", tc.high, d, "disk_usage:dsk-1:x:1", time.Now()); err != nil {
			t.Fatal(err)
		}
		if len(rec.items) != tc.wantItems {
			t.Errorf("policy %s workspace %q high=%v: %d items, want %d", tc.policy, tc.workspace, tc.high, len(rec.items), tc.wantItems)
		}
	}
	subject, msg := alertEmail(store.AlertEmailStream{Event: store.AlertEmailDiskUsageHigh, ResourceName: "db",
		Detail: diskUsageDetail(d), Occurrences: []time.Time{time.Now()}, PendingCount: 1}, "")
	if subject != "Disk usage high: db" || !strings.Contains(msg.Text(), `"data" mounted at /data is 85.5% full (threshold 80%)`) {
		t.Errorf("mail = %q / %q", subject, msg.Text())
	}
}

// TestAlertFeedAppliesTheServicePolicyBySrvID: the feed row names its service
// by the App CR name and carries the srv- id in AppID; the production policy
// resolver matches the CR's bex.co/app-id label, so a service on `none` mails
// nobody and one on `failure` mails a member who turned failure email off
// (w2/m252 dev-2 walk, 2026-11-05).
func TestAlertFeedAppliesTheServicePolicyBySrvID(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cr := func(name, srv, toSend string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "tea-a-" + name, Namespace: "tea-a", Labels: map[string]string{
				core.LabelTenant: "tea-a", core.LabelAppID: srv,
			}},
			Spec: appv1alpha1.AppSpec{Image: "nginx:1", NotificationsToSend: toSend},
		}
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		cr("quiet", "srv-quiet", appv1alpha1.NotificationsToSendNone),
		cr("loud", "srv-loud", appv1alpha1.NotificationsToSendFailure),
		cr("plain", "srv-plain", ""),
	).Build()
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {
		{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
		{TenantID: "tea-a", Subject: "bob", DeployFailed: false},
	}}
	// w6/m634: a failed health check's email names what it got back.
	results := &fakeAlertStore{results: map[string]string{"fact:loud": "HTTP health check failed with status code 503"}}
	w := &AlertEmailWorker{Store: results, Policy: AppNotificationPolicy(cl), DashboardBaseURL: "https://dashboard.example"}
	row := func(name string) store.WebhookEventRow {
		return store.WebhookEventRow{TenantID: "tea-a", ServiceID: "tea-a-" + name, AppID: "srv-" + name, ServiceName: name,
			Key: "fact:" + name, Source: store.EventSourceFact, FactType: string(store.EventFactServerFailed)}
	}
	items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{row("quiet"), row("loud"), row("plain")}, byTenant)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"fact:quiet", "fact:loud", "fact:plain"}; !slices.Equal(results.resultKeys, want) {
		t.Errorf("results read for %v, want %v", results.resultKeys, want)
	}
	var got []string
	for _, it := range items {
		got = append(got, it.Subject+"/"+it.ResourceID)
		if want := results.results[it.SourceKey]; it.Detail != want {
			t.Errorf("%s detail = %q, want %q", it.SourceKey, it.Detail, want)
		}
		if url := w.dashboardURL(store.AlertEmailStream{ResourceID: it.ResourceID, Event: it.Event}); url != "https://dashboard.example/services/"+it.ResourceID+"/events" {
			t.Errorf("link = %q", url)
		}
	}
	if want := "alice/srv-loud,bob/srv-loud,alice/srv-plain"; strings.Join(got, ",") != want {
		t.Errorf("alerts = %v, want %s (none silent; failure mails everyone; default follows each member)", got, want)
	}
}

// A failed cron run's email opens the cron job's Runs page, where the run and
// its logs are (w2/m360); every other service alert opens Events.
func TestAlertEmailLinksCronFailuresToRuns(t *testing.T) {
	w := &AlertEmailWorker{DashboardBaseURL: "https://dashboard.example"}
	for event, want := range map[string]string{
		store.AlertEmailCronFailed:   "https://dashboard.example/services/srv-1/runs",
		store.AlertEmailServerFailed: "https://dashboard.example/services/srv-1/events",
	} {
		if got := w.dashboardURL(store.AlertEmailStream{ResourceID: "srv-1", Event: event}); got != want {
			t.Errorf("%s link = %q, want %q", event, got, want)
		}
	}
}

// An Image Pull Failed email names the cause the deploy failed with, one of
// Render's four, and what to do, under its lead, as a sentence; a fact
// recorded before the cause was kept mails the lead alone (w4/m669).
func TestImagePullFailedEmailNamesTheCause(t *testing.T) {
	const cause = "The image docker.io/acme/web:nope was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists"
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {{TenantID: "tea-a", Subject: "alice", DeployFailed: true}}}
	facts := &fakeAlertStore{results: map[string]string{"fact:named": cause}}
	w := &AlertEmailWorker{Store: facts}
	row := func(key string) store.WebhookEventRow {
		return store.WebhookEventRow{TenantID: "tea-a", ServiceID: "tea-a-web", AppID: "srv-web", ServiceName: "web",
			Key: key, Source: store.EventSourceFact, FactType: string(store.EventFactImagePullFailed)}
	}
	items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{row("fact:named"), row("fact:older")}, byTenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Event != store.AlertEmailImagePullFailed {
		t.Fatalf("items = %+v, want two image pull alerts", items)
	}
	want := "The image docker.io/acme/web:nope was not found in its registry: the repository or tag does not exist. Check the image URL and tag, or deploy a digest that exists."
	if items[0].Detail != want || items[1].Detail != "" {
		t.Errorf("details = %q / %q, want %q / none", items[0].Detail, items[1].Detail, want)
	}
	subject, msg := alertEmail(store.AlertEmailStream{Event: items[0].Event, ResourceName: "web", Detail: items[0].Detail,
		Occurrences: []time.Time{time.Now()}, PendingCount: 1}, "")
	text := msg.Text()
	lead := `"web" could not pull its Docker image, so the new version did not start.`
	if subject != "Image pull failed: web" || !strings.Contains(text, lead) || !strings.Contains(text, want) ||
		strings.Index(text, want) < strings.Index(text, lead) {
		t.Errorf("mail = %q / %q, want the cause under the lead", subject, text)
	}
}

// The image availability check's Image Pull Failed email says the service
// still runs: its own stream and lead, then the cause and what it means
// (w4/m671). A deploy's failed pull keeps its own email.
func TestAnUnavailableImageEmailsARunningServiceLead(t *testing.T) {
	const image = "ttl.sh/m671@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound, appv1alpha1.DeployReasonParam{Name: "image", Value: image})
	message := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageUnavailableServing, appv1alpha1.DeployReasonParam{Name: "cause", Value: cause})
	key := "fact:" + store.ImageAvailabilitySourceKey("srv-web", time.Date(2026, 11, 26, 14, 15, 0, 0, time.UTC))
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {{TenantID: "tea-a", Subject: "alice", DeployFailed: true}}}
	w := &AlertEmailWorker{Store: &fakeAlertStore{results: map[string]string{key: message}}}
	row := func(key string) store.WebhookEventRow {
		return store.WebhookEventRow{TenantID: "tea-a", ServiceID: "tea-a-web", AppID: "srv-web", ServiceName: "web",
			Key: key, Source: store.EventSourceFact, FactType: string(store.EventFactImagePullFailed)}
	}
	items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{row(key), row("fact:deploy:dep-1:image_pull_failed")}, byTenant)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Event != store.AlertEmailImageUnavailable || items[1].Event != store.AlertEmailImagePullFailed {
		t.Fatalf("items = %+v, want the availability check's own alert and a deploy's", items)
	}
	subject, msg := alertEmail(store.AlertEmailStream{Event: items[0].Event, ResourceName: "web", Detail: items[0].Detail,
		Occurrences: []time.Time{time.Now()}, PendingCount: 1}, "")
	text := msg.Text()
	lead := `The Docker image of "web" can no longer be pulled from its registry.`
	detail := "The image " + image + " was not found in its registry"
	if subject != "Image pull failed: web" || !strings.Contains(text, lead) || !strings.Contains(text, detail) ||
		!strings.Contains(text, "Running instances are unaffected") || strings.Contains(text, "the new version did not start") ||
		strings.Index(text, detail) < strings.Index(text, lead) {
		t.Errorf("mail = %q / %q, want the running-service lead, then the cause", subject, text)
	}
}

// w10/m780: an Instance Failed email for an evicted instance says so under
// the lead, then why, in Render's words.
func TestAnEvictionEmailSaysTheInstanceWasEvictedAndWhy(t *testing.T) {
	const key = "fact:evict:srv-web:web-a:1"
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {{TenantID: "tea-a", Subject: "alice", DeployFailed: true}}}
	w := &AlertEmailWorker{Store: &fakeAlertStore{results: map[string]string{key: "Size of ephemeral filesystem exceeded the limit of 1GB."}}}
	items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{{TenantID: "tea-a", ServiceID: "tea-a-web", AppID: "srv-web", ServiceName: "web",
		Key: key, Source: store.EventSourceFact, FactType: string(store.EventFactServerFailed)}}, byTenant)
	if err != nil {
		t.Fatal(err)
	}
	const want = "An instance was evicted and replaced. Size of ephemeral filesystem exceeded the limit of 1GB."
	if len(items) != 1 || items[0].Event != store.AlertEmailServerFailed || items[0].Detail != want {
		t.Fatalf("items = %+v, want one Instance Failed alert with %q", items, want)
	}
}

// w5/m816: an instance the platform restarted for its failing health check is
// a failure email under the failure setting: it says so under the lead, with
// what the check got back when that was recorded. A service on "none" mails
// nobody, and a member who turned failure email off gets none.
// The email of an instance whose process exited says how, in its push's words.
func TestAnExitEmailSaysHowTheInstanceExited(t *testing.T) {
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {{TenantID: "tea-a", Subject: "alice", DeployFailed: true}}}
	for _, tc := range []struct{ reason, value, want string }{
		{store.EventReasonNonZeroExit, "7", "An instance exited with status 7."},
		{store.EventReasonNonZeroExit, "", ""},
		{store.EventReasonEarlyExit, "", "An instance exited early, with status 0. A service is expected to keep running."},
		{store.EventReasonOOMKilled, "512MB", "An instance ran out of memory (512MB limit)."},
		{store.EventReasonOOMKilled, "", "An instance ran out of memory."},
	} {
		const key = "fact:observed:srv-web:failed:1"
		w := &AlertEmailWorker{Store: &fakeAlertStore{results: map[string]string{key: tc.value}}}
		items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{{TenantID: "tea-a", ServiceID: "tea-a-web", AppID: "srv-web", ServiceName: "web",
			Key: key, Source: store.EventSourceFact, FactType: string(store.EventFactServerFailed), ReasonCode: tc.reason}}, byTenant)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 1 || items[0].Detail != tc.want {
			t.Errorf("%s %q emails %+v, want one with %q", tc.reason, tc.value, items, tc.want)
		}
	}
}

func TestAHealthCheckRestartEmailSaysTheInstanceWasRestarted(t *testing.T) {
	const withResult, bare = "fact:unhealthy:srv-web:web-a:1", "fact:unhealthy:srv-web:web-b:3"
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {
		{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
		{TenantID: "tea-a", Subject: "bob", DeployFailed: false},
	}}
	row := func(key string) store.WebhookEventRow {
		return store.WebhookEventRow{TenantID: "tea-a", ServiceID: "tea-a-web", AppID: "srv-web", ServiceName: "web",
			Key: key, Source: store.EventSourceFact, FactType: string(store.EventFactServerFailed)}
	}
	for _, tc := range []struct {
		level string
		want  []string
	}{
		{appv1alpha1.NotificationsToSendDefault, []string{
			"An instance failed its health check and was restarted. HTTP health check failed with status code 500",
			"An instance failed its health check and was restarted.",
		}},
		{appv1alpha1.NotificationsToSendNone, nil},
	} {
		level := tc.level
		w := &AlertEmailWorker{
			Store:  &fakeAlertStore{results: map[string]string{withResult: "HTTP health check failed with status code 500"}},
			Policy: func(context.Context, string, string) (string, error) { return level, nil },
		}
		items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{row(withResult), row(bare)}, byTenant)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, item := range items {
			if item.Event != store.AlertEmailServerFailed || item.Subject != "alice" {
				t.Errorf("level %s: item %+v, want an Instance Failed alert to alice only", level, item)
			}
			got = append(got, item.Detail)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("level %s: details = %q, want %q", level, got, tc.want)
		}
	}
}

// A service a failed disk restore left stopped is a failure email that says so,
// not one about an instance that stopped running.
func TestAFailedDiskRestoreEmailSaysTheServiceIsStopped(t *testing.T) {
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {{TenantID: "tea-a", Subject: "alice", DeployFailed: true}}}
	w := &AlertEmailWorker{Store: &fakeAlertStore{}}
	items, err := w.projectFeed(t.Context(), []store.WebhookEventRow{{TenantID: "tea-a", ServiceID: "tea-a-web", AppID: "srv-web", ServiceName: "web",
		Key: "fact:observed:srv-web:failed:1", Source: store.EventSourceFact, FactType: string(store.EventFactServerFailed),
		ReasonCode: store.EventReasonDiskRestoreFailed}}, byTenant)
	if err != nil {
		t.Fatal(err)
	}
	const want = "Restoring its disk from a snapshot failed, so the service is stopped. Restore a snapshot again to bring it back."
	if len(items) != 1 || items[0].Event != store.AlertEmailServerFailed || items[0].Detail != want {
		t.Fatalf("items = %+v, want one Instance Failed alert with %q", items, want)
	}
}

// w35/m932: a cron run that failed its image pull writes both cron_job_run_ended
// (status=failed, reason_code=image_pull_backoff) and image_pull_failed. The
// worker sends exactly ONE Image Pull Failed email carrying the w4/m669 cause
// and remedy (never a duplicate generic Cron job failed email), honors the
// service's notificationsToSend policy, and keeps sending AlertEmailCronFailed
// for non-pull cron failures.
func TestCronRunImagePullFailedEmailsOnceWithCauseAndHonorsPolicy(t *testing.T) {
	const img = "docker.io/acme/job:missing"
	cause := appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonImageNotFound,
		appv1alpha1.DeployReasonParam{Name: "image", Value: img})
	pullKey := "fact:cron:srv-cron:nightly-100:image_pull_failed"
	endedPullKey := "fact:cron:srv-cron:nightly-100:ended"
	endedExitKey := "fact:cron:srv-cron:nightly-101:ended"
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {
		{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
		{TenantID: "tea-a", Subject: "bob", DeployFailed: false},
	}}
	rows := []store.WebhookEventRow{
		{
			TenantID: "tea-a", ServiceID: "tea-a-nightly", AppID: "srv-cron", ServiceName: "nightly",
			Key: endedPullKey, Source: store.EventSourceFact,
			FactType: string(store.EventFactCronRunEnded), Status: store.EventStatusFailed,
			ReasonCode: store.EventReasonImagePullBackoff,
		},
		{
			TenantID: "tea-a", ServiceID: "tea-a-nightly", AppID: "srv-cron", ServiceName: "nightly",
			Key: pullKey, Source: store.EventSourceFact,
			FactType:   string(store.EventFactImagePullFailed),
			ReasonCode: store.EventReasonImagePullBackoff,
		},
		{
			TenantID: "tea-a", ServiceID: "tea-a-nightly", AppID: "srv-cron", ServiceName: "nightly",
			Key: endedExitKey, Source: store.EventSourceFact,
			FactType: string(store.EventFactCronRunEnded), Status: store.EventStatusFailed,
			ReasonCode: store.EventReasonNonZeroExit,
		},
	}

	for _, tc := range []struct {
		level string
		want  []string // "<subject>:<event>"
	}{
		// default follows each member's preference (alice opted in, bob opted out).
		{appv1alpha1.NotificationsToSendDefault, []string{"alice:" + store.AlertEmailImagePullFailed, "alice:" + store.AlertEmailCronFailed}},
		// Explicit failure override sends to every workspace member (ADR052 D2).
		{appv1alpha1.NotificationsToSendFailure, []string{
			"alice:" + store.AlertEmailImagePullFailed, "bob:" + store.AlertEmailImagePullFailed,
			"alice:" + store.AlertEmailCronFailed, "bob:" + store.AlertEmailCronFailed,
		}},
		{appv1alpha1.NotificationsToSendNone, nil},
	} {
		level := tc.level
		w := &AlertEmailWorker{
			Store:  &fakeAlertStore{results: map[string]string{pullKey: cause}},
			Policy: func(context.Context, string, string) (string, error) { return level, nil },
		}
		items, err := w.projectFeed(t.Context(), rows, byTenant)
		if err != nil {
			t.Fatalf("level %s: %v", level, err)
		}
		var got []string
		for _, item := range items {
			got = append(got, item.Subject+":"+item.Event)
			if item.Event == store.AlertEmailImagePullFailed {
				if item.SourceKey != pullKey || !strings.HasPrefix(item.Detail, "The image "+img) || !strings.HasSuffix(item.Detail, ".") {
					t.Errorf("level %s: pull email item = %+v, want cause sentence for %s", level, item, img)
				}
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("level %s: deliveries = %v, want %v (items: %+v)", level, got, tc.want, items)
		}
	}
}

// w35/m933: a cron run ended by a platform disruption (reason_code = evicted)
// sends AlertEmailCronFailed stating the run was evicted from its node instead
// of a generic failure without cause, honors notificationsToSend, and leaves
// non-evicted cron failure emails unchanged.
func TestCronRunEvictedEmailsWithEvictionDetailAndHonorsPolicy(t *testing.T) {
	evictedKey := "fact:cron:srv-cron:nightly-200:ended"
	exitKey := "fact:cron:srv-cron:nightly-201:ended"
	byTenant := map[string][]store.AlertEmailRecipient{"tea-a": {
		{TenantID: "tea-a", Subject: "alice", DeployFailed: true},
		{TenantID: "tea-a", Subject: "bob", DeployFailed: false},
	}}
	rows := []store.WebhookEventRow{
		{
			TenantID: "tea-a", ServiceID: "tea-a-nightly", AppID: "srv-cron", ServiceName: "nightly",
			Key: evictedKey, Source: store.EventSourceFact,
			FactType: string(store.EventFactCronRunEnded), Status: store.EventStatusFailed,
			ReasonCode: store.EventReasonEvicted,
		},
		{
			TenantID: "tea-a", ServiceID: "tea-a-nightly", AppID: "srv-cron", ServiceName: "nightly",
			Key: exitKey, Source: store.EventSourceFact,
			FactType: string(store.EventFactCronRunEnded), Status: store.EventStatusFailed,
			ReasonCode: store.EventReasonNonZeroExit,
		},
	}

	const wantEvictedDetail = "The run was evicted from its node before it finished."
	for _, tc := range []struct {
		level string
		want  []string
	}{
		{appv1alpha1.NotificationsToSendDefault, []string{"alice:" + evictedKey, "alice:" + exitKey}},
		{appv1alpha1.NotificationsToSendFailure, []string{"alice:" + evictedKey, "bob:" + evictedKey, "alice:" + exitKey, "bob:" + exitKey}},
		{appv1alpha1.NotificationsToSendNone, nil},
	} {
		level := tc.level
		w := &AlertEmailWorker{
			Store:  &fakeAlertStore{},
			Policy: func(context.Context, string, string) (string, error) { return level, nil },
		}
		items, err := w.projectFeed(t.Context(), rows, byTenant)
		if err != nil {
			t.Fatalf("level %s: %v", level, err)
		}
		var got []string
		for _, item := range items {
			got = append(got, item.Subject+":"+item.SourceKey)
			if item.Event != store.AlertEmailCronFailed {
				t.Errorf("level %s: event = %q, want %q", level, item.Event, store.AlertEmailCronFailed)
			}
			if item.SourceKey == evictedKey && item.Detail != wantEvictedDetail {
				t.Errorf("level %s: evicted detail = %q, want %q", level, item.Detail, wantEvictedDetail)
			}
			if item.SourceKey == exitKey && item.Detail != "" {
				t.Errorf("level %s: non-zero-exit detail = %q, want empty", level, item.Detail)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("level %s: deliveries = %v, want %v (items: %+v)", level, got, tc.want, items)
		}
	}

	at := time.Date(2026, 12, 13, 14, 0, 0, 0, time.UTC)
	subject, msg := alertEmail(store.AlertEmailStream{
		Event: store.AlertEmailCronFailed, ResourceID: "srv-cron", ResourceName: "nightly",
		Detail: wantEvictedDetail, Occurrences: []time.Time{at}, PendingCount: 1,
	}, "https://dashboard.example/services/srv-cron/runs")
	if subject != "Cron job failed: nightly" || !strings.Contains(msg.Text(), wantEvictedDetail) || !strings.Contains(msg.HTML(), wantEvictedDetail) {
		t.Fatalf("evicted cron email = %q / %q", subject, msg.Text())
	}
}
