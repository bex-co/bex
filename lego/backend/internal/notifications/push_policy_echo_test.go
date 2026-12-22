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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

const pushEchoMarker = "SECRET-MARKER-7f3a"

// w34-routine/483: fmt.Sscanf read "09:0a" and "+9:+0" as 09:00, so a push
// schedule stored garbage. A clock is exactly two digits, a colon and two
// digits, from 00:00 to 23:59.
func TestParseClockMinuteIsStrictHHMM(t *testing.T) {
	for _, bad := range []string{"09:0a", "+9:+0", " 9: 0", "09:0+", "9a:00", "-1:00", "24:00", "12:60", "0900", "09-00", "9:00", "09:000", "０9:00", ""} {
		if minute, err := parseClockMinute(bad); err == nil {
			t.Errorf("parseClockMinute(%q) = %d, want a refusal", bad, minute)
		} else if bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("parseClockMinute(%q) repeats the value: %v", bad, err)
		}
	}
	for hour := range 24 {
		for minute := range 60 {
			clock := fmt.Sprintf("%02d:%02d", hour, minute)
			if got, err := parseClockMinute(clock); err != nil || got != hour*60+minute {
				t.Fatalf("parseClockMinute(%q) = %d, %v; want %d", clock, got, err, hour*60+minute)
			}
		}
	}
}

// A push policy's refusal names the field, the entry's index and what it
// accepts, on the service and on REST, and repeats none of what was sent: a
// garbage clock with a distinct end, which used to be saved, is refused too.
func TestPushSettingsRefusalsNeverRepeatTheValue(t *testing.T) {
	marker := pushEchoMarker
	urgency := DeliveryUrgency(marker)
	events := []DeliveryEvent{DeliveryEventDeployFailed, DeliveryEvent(marker)}
	on := true
	for _, tc := range []struct {
		name, want string
		mutate     func(*PushSettingsView)
	}{
		{"event", "events[1] must be one of deploy_started|", func(v *PushSettingsView) { v.Events = events }},
		{"override event", "serviceOverrides[0].events[1] must be one of deploy_started|", func(v *PushSettingsView) {
			v.ServiceOverrides = []PushServiceOverrideView{{ServiceID: testPushServiceID, Events: &events}}
		}},
		{"minimum urgency", "minimumUrgency must be one of routine|important|critical", func(v *PushSettingsView) { v.MinimumUrgency = urgency }},
		{"override minimum urgency", "serviceOverrides[0].minimumUrgency must be one of routine|important|critical", func(v *PushSettingsView) {
			v.ServiceOverrides = []PushServiceOverrideView{{ServiceID: testPushServiceID, MinimumUrgency: &urgency}}
		}},
		{"time zone", "timeZone must be an IANA time zone", func(v *PushSettingsView) { v.TimeZone = marker }},
		{"weekday", "quietHours[0].weekdays[1] must be one of sunday|monday|", func(v *PushSettingsView) {
			v.QuietHours = []PushClockRangeView{{Weekdays: []string{"monday", marker}, Start: "22:00", End: "06:00"}}
		}},
		{"start", "workingHours[0].start must be a 24-hour HH:MM time", func(v *PushSettingsView) {
			v.WorkingHours = []PushClockRangeView{{Weekdays: []string{"monday"}, Start: marker, End: "17:00"}}
		}},
		{"end", "workingHours[1].end must be a 24-hour HH:MM time", func(v *PushSettingsView) {
			v.WorkingHours = []PushClockRangeView{
				{Weekdays: []string{"monday"}, Start: "09:00", End: "17:00"},
				{Weekdays: []string{"tuesday"}, Start: "09:00", End: marker},
			}
		}},
		{"garbage clock", "workingHours[0].start must be a 24-hour HH:MM time", func(v *PushSettingsView) {
			v.WorkingHours = []PushClockRangeView{{Weekdays: []string{"monday"}, Start: "09:0a", End: "17:00"}}
		}},
		{"repeated service", "serviceOverrides[1].serviceId is already in an earlier override", func(v *PushSettingsView) {
			v.ServiceOverrides = []PushServiceOverrideView{{ServiceID: testPushServiceID, Enabled: &on}, {ServiceID: testPushServiceID, Enabled: &on}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := clonePushSettings(defaultPushSettings)
			tc.mutate(&input)
			svc := newTestService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil, nil)
			_, err := svc.UpdatePushSettings(pushContext("alice"), input)
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("UpdatePushSettings = %v, want a 400 saying %q", err, tc.want)
			}
			for _, sent := range []string{marker, "09:0a", testPushServiceID} {
				if strings.Contains(err.Error(), sent) {
					t.Errorf("UpdatePushSettings repeats %q: %v", sent, err)
				}
			}
		})
	}

	// The REST answer carries no more than the service's.
	svc := newTestService(newFakeStore(), fakeWorkspace{"alice": "tea-a"}, nil, nil)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	for _, body := range []string{
		`{"enabled":true,"events":["` + marker + `"],"minimumUrgency":"important","timeZone":"UTC","workingHours":[],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`,
		`{"enabled":true,"events":["deploy_failed"],"minimumUrgency":"` + marker + `","timeZone":"UTC","workingHours":[],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`,
		`{"enabled":true,"events":["deploy_failed"],"minimumUrgency":"important","timeZone":"` + marker + `","workingHours":[],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`,
		`{"enabled":true,"events":["deploy_failed"],"minimumUrgency":"important","timeZone":"UTC","workingHours":[{"weekdays":["` + marker + `"],"start":"09:00","end":"17:00"}],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`,
		`{"enabled":true,"events":["deploy_failed"],"minimumUrgency":"important","timeZone":"UTC","workingHours":[{"weekdays":["monday"],"start":"` + marker + `","end":"17:00"}],"quietHours":[],"maxDeferralSeconds":3600,"serviceOverrides":[]}`,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/notification-settings/push", strings.NewReader(body)).WithContext(pushContext("alice")))
		if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), marker) {
			t.Errorf("PATCH %s = %d %s, want a 400 without the marker", body, rec.Code, rec.Body)
		}
	}
}
