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
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// alertWords is one alert's title and body, where {name} is the resource and
// {detail} the text's own value (store.AlertText).
type alertWords struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

//go:embed alert_texts.json
var alertTextsJSON []byte

// alertTexts holds every alert's words by text key, then by language. An event
// can have several texts: server_failed names what became of the instance. The
// words are the dashboard's and the app's own for the same things.
var alertTexts = func() map[string]map[string]alertWords {
	var texts map[string]map[string]alertWords
	if err := json.Unmarshal(alertTextsJSON, &texts); err != nil {
		panic(fmt.Sprintf("alert_texts.json: %v", err))
	}
	return texts
}()

const defaultAlertLanguage = "en"

// languageTag is a language as a phone, a browser or a reader names it: "ja",
// "pt-BR".
var languageTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8}){0,3}$`)

// normalizeLanguage checks a language tag. One that bex does not write is
// accepted and reads English, so that a newer client is not refused; "" names
// none.
func normalizeLanguage(tag string) (string, error) {
	tag = strings.TrimSpace(tag)
	if tag != "" && !languageTag.MatchString(tag) {
		return "", fmt.Errorf("%w: language must be a language tag, such as ja or pt-BR", core.ErrBadRequest)
	}
	return tag, nil
}

// alertIn is a stored alert's title and body in language, or in English when
// bex does not write that one. A row from before its text was kept, or with a
// text of a newer bex-api, has the words it was stored with.
func alertIn(language string, n store.PushNotification) (title, body string) {
	words, known := alertTexts[n.Text.Key]
	if !known {
		return n.Title, n.Body
	}
	return writeAlert(words, language, n.Text)
}

// exitTextKey names the text of a server_failed whose instance's process exited
// (store.IsExitFailure), by why and with the value its fact kept. It is "" when
// that is too little to say more than that the service is unavailable.
func exitTextKey(reasonCode, value string) string {
	switch {
	case reasonCode == store.EventReasonEarlyExit:
		return "server_failed_early_exit"
	case reasonCode == store.EventReasonOOMKilled && value == "":
		return "server_failed_memory"
	case reasonCode == store.EventReasonOOMKilled:
		return "server_failed_memory_limit"
	case reasonCode == store.EventReasonNonZeroExit && value != "":
		return "server_failed_exit"
	}
	return ""
}

// exitSentence is that text's English after its first sentence, for the alert
// email, whose heading says that the service is unavailable.
func exitSentence(reasonCode, value string) string {
	_, sentence, _ := strings.Cut(alertTexts[exitTextKey(reasonCode, value)][defaultAlertLanguage].Body, ". ")
	return strings.ReplaceAll(sentence, "{detail}", value)
}

func writeAlert(words map[string]alertWords, language string, text store.AlertText) (title, body string) {
	primary, _, _ := strings.Cut(strings.ToLower(language), "-")
	in, ok := words[primary]
	if !ok {
		in = words[defaultAlertLanguage]
	}
	fill := strings.NewReplacer("{name}", text.Name, "{detail}", text.Detail)
	return in.Title, strings.TrimSpace(fill.Replace(in.Body))
}
