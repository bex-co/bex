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
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	pushtransport "github.com/bex-co/bex/lego/backend/internal/notifications/push"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestEveryAlertIsWrittenInEveryLanguage: each text has a title and a body in
// the eight languages of the app and the dashboard, with English's values in
// them, and fits the push providers' limits beside a long name.
func TestEveryAlertIsWrittenInEveryLanguage(t *testing.T) {
	languages := []string{"de", "en", "es", "ja", "ko", "pt", "ru", "zh"}
	values := regexp.MustCompile(`\{[^}]*\}`)
	for key, words := range alertTexts {
		if got := slices.Sorted(maps.Keys(words)); !slices.Equal(got, languages) {
			t.Errorf("%s is written in %v, want %v", key, got, languages)
			continue
		}
		for _, language := range languages {
			in, english := words[language], words["en"]
			if in.Title == "" || in.Body == "" || language != "en" && (in.Title == english.Title || in.Body == english.Body) {
				t.Errorf("%s has no words of its own in %s: %+v", key, language, in)
			}
			got, want := values.FindAllString(in.Body, -1), values.FindAllString(english.Body, -1)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) || values.MatchString(in.Title) {
				t.Errorf("%s in %s has the values %v in its body, want %v there and none in its title", key, language, got, want)
			}
			long := strings.Repeat("n", 300)
			title, body := writeAlert(words, language, store.AlertText{Key: key, Name: long, Detail: long})
			if len(title) > pushtransport.MaxTitleBytes || len(body) > pushtransport.MaxBodyBytes {
				t.Errorf("%s in %s takes %d and %d bytes, over a push's limits", key, language, len(title), len(body))
			}
		}
	}
}

// alertProjections is one projection for each text, by its key.
func alertProjections(t *testing.T) map[string]projectedPush {
	t.Helper()
	out := map[string]projectedPush{}
	add := func(push projectedPush, ok bool) {
		t.Helper()
		if !ok {
			t.Fatalf("projection declined: %+v", push)
		}
		out[push.text.Key] = push
	}
	fact := func(factType, reason, key, detail string) {
		t.Helper()
		add(projectPushEvent(store.WebhookEventRow{
			Source: store.EventSourceFact, FactType: factType, ReasonCode: reason, Key: key, ServiceName: "web",
			Status: store.EventStatusFailed, // read for a cron run only
		}, detail))
	}
	deploy := func(phase, status string) {
		t.Helper()
		add(projectPushEvent(store.WebhookEventRow{Source: store.EventSourceDeploy, Phase: phase, Status: status, ServiceName: "web"}, ""))
	}
	failed := string(store.EventFactServerFailed)
	deploy(store.EventPhaseStarted, "")
	deploy(store.EventPhaseEnded, store.DeployLive)
	deploy(store.EventPhaseEnded, store.DeployUpdateFailed)
	fact(failed, store.EventReasonReadinessFailed, "fact:observed:srv:failed:1", "")
	fact(failed, store.EventReasonNonZeroExit, "fact:observed:srv:failed:1", "137")
	fact(failed, store.EventReasonEarlyExit, "fact:observed:srv:failed:1", "")
	fact(failed, store.EventReasonOOMKilled, "fact:observed:srv:failed:1", "")
	fact(failed, store.EventReasonOOMKilled, "fact:observed:srv:failed:1", "512MB")
	fact(failed, store.EventReasonEvicted, "fact:evict:srv:web-a:1", "Size of ephemeral filesystem exceeded the limit of 1GB.")
	fact(failed, "", "fact:unhealthy:srv:web-a:1", "")
	fact(failed, store.EventReasonDiskRestoreFailed, "fact:observed:srv:failed:1", "")
	for _, factType := range []string{
		string(store.EventFactServerHardwareFailure), string(store.EventFactServerAvailable),
		string(store.EventFactServiceSuspended), string(store.EventFactServiceResumed), string(store.EventFactCronRunEnded),
		string(store.DatastoreFactPostgresUnavailable), string(store.DatastoreFactPostgresAvailable),
		string(store.DatastoreFactKeyValueUnhealthy), string(store.DatastoreFactKeyValueAvailable),
		string(store.DatastoreFactPostgresBackupFailed), string(store.DatastoreFactPostgresPITRCheckpointFailed),
		string(store.DatastoreFactPostgresWALArchiveFailed), string(store.DatastoreFactPostgresRestoreFailed),
		string(store.DatastoreFactPostgresUpgradeFailed),
	} {
		fact(factType, "", "", "")
	}
	fact(string(store.EventFactCronRunEnded), store.EventReasonEvicted, "", "")
	add(projectAgentSessionPush(store.AgentSession{Phase: "completed", PRURL: "https://github.com/o/r/pull/1"}))
	add(projectAgentSessionPush(store.AgentSession{Phase: "completed"}))
	add(projectAgentSessionPush(store.AgentSession{Phase: "failed"}))
	add(projectAutomationPausePush(), true)
	return out
}

// TestEveryProjectionHasAText: a push names a text that exists, and no text is
// left without a push. Its stored words are the English ones.
func TestEveryProjectionHasAText(t *testing.T) {
	projections := alertProjections(t)
	if got, want := slices.Sorted(maps.Keys(projections)), slices.Sorted(maps.Keys(alertTexts)); !slices.Equal(got, want) {
		t.Fatalf("pushes have the texts %v, and alert_texts.json has %v", got, want)
	}
	for key, want := range map[string]string{
		"deploy_failed":               "Deploy failed: web deploy failed.",
		"server_failed":               "Service unavailable: web is unavailable.",
		"server_failed_exit":          "Service unavailable: web is unavailable. An instance exited with status 137.",
		"server_failed_early_exit":    "Service unavailable: web is unavailable. An instance exited early, with status 0. A service is expected to keep running.",
		"server_failed_memory":        "Service unavailable: web is unavailable. An instance ran out of memory.",
		"server_failed_memory_limit":  "Service unavailable: web is unavailable. An instance ran out of memory (512MB limit).",
		"server_failed_evicted":       "Service unavailable: web lost an instance to an eviction. Size of ephemeral filesystem exceeded the limit of 1GB.",
		"server_failed_hardware":      "Service unavailable: web lost an instance to a hardware failure.",
		"cron_failed_evicted":         "Cron job failed: web cron run was evicted.",
		"postgres_wal_archive_failed": "Backups failing: web stopped archiving WAL; point-in-time recovery is not advancing.",
	} {
		if got := projections[key].title + ": " + projections[key].body; got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for key, push := range projections {
		for _, language := range []string{"", "ja"} {
			title, body := alertIn(language, store.PushNotification{Title: push.title, Body: push.body, Text: push.text})
			if strings.ContainsAny(title+body, "{}") || strings.TrimSpace(body) != body {
				t.Errorf("%s in %q reads %q: %q", key, language, title, body)
			}
		}
	}
}

func TestAlertInTheReadersLanguage(t *testing.T) {
	exit := store.PushNotification{
		Title: "Service unavailable", Body: "web is unavailable. An instance exited with status 137.",
		Text: store.AlertText{Key: "server_failed_exit", Name: "web", Detail: "137"},
	}
	for language, want := range map[string]string{
		"":      exit.Title + ": " + exit.Body,
		"en-GB": exit.Title + ": " + exit.Body,
		"fr":    exit.Title + ": " + exit.Body,
		"ja":    "サービスが利用不可: web は利用できません。インスタンスがステータス 137 で終了しました。",
		"pt-BR": "Serviço indisponível: web está indisponível. Uma instância terminou com o status 137.",
		"DE":    "Service nicht verfügbar: web ist nicht verfügbar. Eine Instanz wurde mit Status 137 beendet.",
	} {
		if title, body := alertIn(language, exit); title+": "+body != want {
			t.Errorf("in %q = %q: %q, want %q", language, title, body, want)
		}
	}
	// A name that looks like a value is a name.
	odd := exit
	odd.Text.Name = "{detail}"
	if _, body := alertIn("de", odd); !strings.HasPrefix(body, "{detail} ist nicht verfügbar.") {
		t.Errorf("a service named {detail} reads %q", body)
	}
	for _, key := range []string{"", "a_newer_text"} {
		stored := exit
		stored.Text.Key = key
		if title, body := alertIn("ja", stored); title != exit.Title || body != exit.Body {
			t.Errorf("text %q in ja = %q: %q, want the stored words", key, title, body)
		}
	}
}

// TestPushWorkerWritesEachPushInItsReadersLanguage: one alert of one member
// reaches every phone and browser in the language that one registered with, and
// the inbox keeps it in English with what another language needs.
func TestPushWorkerWritesEachPushInItsReadersLanguage(t *testing.T) {
	now := time.Date(2026, time.December, 28, 12, 0, 10, 0, time.UTC)
	queue := policyProjectionQueue(now, nil, store.WebhookEventRow{
		Key: "dep-one:ended", Source: store.EventSourceDeploy, Phase: store.EventPhaseEnded, Status: store.DeployBuildFailed,
	})
	device := func(id, provider, platform string) store.PushRecipient {
		return store.PushRecipient{TenantID: "tea-one", Subject: "alice", Role: "admin", DeviceID: id, Provider: provider, Platform: platform, Token: id, CreatedAt: now.Add(-time.Hour)}
	}
	queue.destinations = []store.PushRecipient{device("phone", "expo", "ios"), device("browser", "webpush", "web"), device("old-app", "expo", "android")}
	queue.languages = map[string]string{"phone": "ja", "browser": "de"}
	sender := &fakePushSender{}
	worker := &PushWorker{Store: queue, Sender: sender, Clock: func() time.Time { return now }}
	if err := worker.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, request := range sender.messages {
		got[request.Token] = request.Title + ": " + request.Body
	}
	if want := map[string]string{
		"phone":   "デプロイ失敗: api のデプロイに失敗しました。",
		"browser": "Deployment fehlgeschlagen: Das Deployment von api ist fehlgeschlagen.",
		"old-app": "Deploy failed: api deploy failed.",
	}; !maps.Equal(got, want) {
		t.Fatalf("pushes = %v, want %v", got, want)
	}
	for _, n := range queue.notifications {
		if n.Title != "Deploy failed" || n.Body != "api deploy failed." || n.Text != (store.AlertText{Key: "deploy_failed", Name: "api"}) {
			t.Errorf("inbox row = %+v, want English words and their text", n)
		}
	}
}

// TestInboxIsWrittenInTheLanguageAsked over REST and GraphQL alike.
func TestInboxIsWrittenInTheLanguageAsked(t *testing.T) {
	svc, st, ctx, ownID, _ := inboxFixture(t)
	st.push[[2]string{"tea-a", "alice"}][0].Text = store.AlertText{Key: "deploy_failed", Name: "web"}
	st.push[[2]string{"tea-a", "alice"}][0].Body = "web deploy failed."
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	rest := func(language string) (int, string) {
		rec := serveInboxREST(svc, ctx, "/v1/notifications?language="+url.QueryEscape(language))
		return rec.Code, rec.Body.String()
	}
	gql := func(language string) (string, []string) {
		result := graphql.Do(graphql.Params{
			Schema: schema, Context: ctx, VariableValues: map[string]any{"language": language},
			RequestString: `query ($language: String) { notificationInbox(language: $language) { id title body } }`,
		})
		var refusals []string
		for _, e := range result.Errors {
			refusals = append(refusals, e.Message)
		}
		raw, _ := json.Marshal(result.Data)
		return string(raw), refusals
	}
	for language, want := range map[string][2]string{
		"":   {"Deploy failed", "web deploy failed."},
		"ko": {"배포 실패", "web 배포가 실패했습니다."},
		"fr": {"Deploy failed", "web deploy failed."},
	} {
		code, body := rest(language)
		var items []PushNotificationView
		if err := json.Unmarshal([]byte(body), &items); err != nil || code != http.StatusOK {
			t.Fatalf("REST in %q = %d %s", language, code, body)
		}
		if items[0].ID != ownID || items[0].Title != want[0] || items[0].Body != want[1] {
			t.Errorf("REST in %q = %q: %q, want %q", language, items[0].Title, items[0].Body, want)
		}
		// The other row has no text, so it keeps its words.
		if items[1].Title != "Deploy live" || items[1].Body != "Healthy" {
			t.Errorf("REST in %q changed a row without a text: %+v", language, items[1])
		}
		if data, refusals := gql(language); len(refusals) > 0 || !strings.Contains(data, `"title":"`+want[0]+`"`) || !strings.Contains(data, want[1]) {
			t.Errorf("GraphQL in %q = %s %v, want %q", language, data, refusals, want)
		}
	}
	const refusal = "language must be a language tag, such as ja or pt-BR"
	if code, body := rest("ja; drop"); code != http.StatusBadRequest || !strings.Contains(body, refusal) {
		t.Errorf("REST in a malformed language = %d %s", code, body)
	}
	if _, refusals := gql("ja\x00"); len(refusals) != 1 || !strings.Contains(refusals[0], refusal) {
		t.Errorf("GraphQL in a malformed language = %v", refusals)
	}
}

// TestRegistrationKeepsTheLanguage: a phone and a browser are stored with the
// language they name, the next registration replaces it, and what is no language
// tag is refused.
func TestRegistrationKeepsTheLanguage(t *testing.T) {
	ctx := inboxTestCtx()
	st := newFakeStore()
	svc := newTestService(st, fakeWorkspace{"alice": "tea-a"}, nil, nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	browser := testBrowser(t)
	browserIn := func(language string) string {
		browser.Language = language
		raw, err := json.Marshal(browser)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	post := func(path, body string) (int, string) {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)).WithContext(ctx))
		return rec.Code, rec.Body.String()
	}
	const phone = `{"deviceId":"phone","sessionId":"session","provider":"expo","platform":"ios","token":"ExponentPushToken[one]"`
	stored := func() [2]string {
		return [2]string{st.devices[[3]string{"tea-a", "alice", "phone"}].Language, st.browsers[[3]string{"tea-a", "alice", browser.BrowserID}].Language}
	}
	for _, language := range []string{"ja", "pt-BR", "fr"} {
		for path, body := range map[string]string{
			"/v1/notification-device-subscriptions":  phone + `,"language":" ` + language + `"}`,
			"/v1/notification-webpush-subscriptions": browserIn(language),
		} {
			if code, answer := post(path, body); code != http.StatusCreated {
				t.Fatalf("%s in %s = %d %s", path, language, code, answer)
			}
		}
		if got := stored(); got != [2]string{language, language} {
			t.Fatalf("stored languages = %v, want %s", got, language)
		}
	}
	result := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `mutation {
		registerNotificationDeviceSubscription(deviceId:"phone", sessionId:"session", provider:"expo", platform:"ios", token:"ExponentPushToken[one]", language:"zh") { deviceId }
		registerNotificationWebPushSubscription(browserId:"` + browser.BrowserID + `", endpoint:"` + browser.Endpoint + `", p256dh:"` + browser.P256dh + `", auth:"` + browser.Auth + `", language:"zh") { browserId }
	}`})
	if len(result.Errors) > 0 || stored() != [2]string{"zh", "zh"} {
		t.Fatalf("GraphQL = %v, stored %v", result.Errors, stored())
	}
	// An app from before this names none.
	if code, answer := post("/v1/notification-device-subscriptions", phone+"}"); code != http.StatusCreated || stored()[0] != "" {
		t.Fatalf("without a language = %d %s, stored %q", code, answer, stored()[0])
	}
	if _, err := svc.RegisterDeviceSubscription(ctx, RegisterDeviceInput{
		DeviceID: "phone", SessionID: "session", Provider: "expo", Platform: "ios", Token: "ExponentPushToken[one]", Language: "日本語",
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("a phone's malformed language = %v, want bad request", err)
	}
	if code, answer := post("/v1/notification-webpush-subscriptions", browserIn("ja_JP")); code != http.StatusBadRequest {
		t.Errorf("a browser's malformed language = %d %s, want 400", code, answer)
	}
}
