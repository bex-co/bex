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

package egressquery

import (
	"fmt"
	"regexp"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// mustMatchPod compiles the selector the way Prometheus does — fully anchored,
// `^(?:re)$` — so a test can never pass on a substring match the real matcher
// would reject.
func mustMatchPod(t *testing.T, objectName, pod string) bool {
	t.Helper()
	re, err := regexp.Compile(`^(?:` + PodNameRegex(objectName) + `)$`)
	if err != nil {
		t.Fatalf("PodNameRegex(%q) does not compile: %v", objectName, err)
	}
	return re.MatchString(pod)
}

// TestPodNameRegexMatchesTruncatedNames is w6/m110 Defect B: Kubernetes'
// generateName truncates "<obj>-<hash>-" at 58 chars, and when the cut eats the
// separating hyphen the pod name collapses from two segments to one. The pod
// names below are the ones observed live in the QA workspace (Loki's `instance`
// label), which is why the long one is exactly 63 characters.
func TestPodNameRegexMatchesTruncatedNames(t *testing.T) {
	cases := []struct {
		name       string
		objectName string
		pod        string
		want       bool
	}{{
		name:       "untruncated two-segment pod",
		objectName: "tea-d98210cbbpdc73dcrkvg-block-eden-mono",
		pod:        "tea-d98210cbbpdc73dcrkvg-block-eden-mono-5f557c45fd-ll7x9",
		want:       true,
	}, {
		name:       "truncated single-segment pod (23-char service name)",
		objectName: "tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc",
		pod:        "tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc-55d855bcb7sxgd",
		want:       true,
	}, {
		name:       "truncated single-segment pod, second replica set",
		objectName: "tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc",
		pod:        "tea-d98210cbbpdc73dcrkvg-qa-20260826-webhook-svc-6d6cfb74ddh5dr",
		want:       true,
	}, {
		name:       "cron Job pod: <cronjob>-<timestamp>-<5 random>",
		objectName: "tea-d98210cbbpdc73dcrkvg-nightly",
		pod:        "tea-d98210cbbpdc73dcrkvg-nightly-29168400-k4w25",
		want:       true,
	}, {
		// The property the old two-segment-only selector was defended on, and
		// which the truncation alternative must not give up.
		name:       "sibling App's untruncated pod is not this App's",
		objectName: "tea-d98210cbbpdc73dcrkvg-web",
		pod:        "tea-d98210cbbpdc73dcrkvg-web-api-5f557c45fd-ll7x9",
		want:       false,
	}, {
		name:       "sibling App's truncated pod is not this App's",
		objectName: "tea-d98210cbbpdc73dcrkvg-web",
		pod:        "tea-d98210cbbpdc73dcrkvg-web-api-55d855bcb7sxgd",
		want:       false,
	}, {
		name:       "another tenant's same-named App is not this App's",
		objectName: "tea-d98210cbbpdc73dcrkvg-web",
		pod:        "tea-aaaaaaaaaaaaaaaaaaaa-web-5f557c45fd-ll7x9",
		want:       false,
	}, {
		name:       "a name that merely starts the same is not this App's",
		objectName: "tea-d98210cbbpdc73dcrkvg-web",
		pod:        "tea-d98210cbbpdc73dcrkvg-webhook-5f557c45fd-ll7x9",
		want:       false,
	}, {
		name:       "the workload's own object name is not one of its pods",
		objectName: "tea-d98210cbbpdc73dcrkvg-web",
		pod:        "tea-d98210cbbpdc73dcrkvg-web",
		want:       false,
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mustMatchPod(t, tc.objectName, tc.pod); got != tc.want {
				t.Errorf("PodNameRegex(%q) match %q = %v, want %v\nregex: %s",
					tc.objectName, tc.pod, got, tc.want, PodNameRegex(tc.objectName))
			}
		})
	}
}

// TestPodNameRegexCoversEveryGeneratedName walks the generator itself rather
// than a sample: for every service-name length ValidResourceName allows and every
// pod-template-hash length Kubernetes produces, it reproduces
// SimpleNameGenerator exactly and asserts the selector matches what came out.
// This is the check that would have caught Defect B at the 22-character
// threshold, where the two-segment-only selector started returning nothing.
func TestPodNameRegexCoversEveryGeneratedName(t *testing.T) {
	const tenant = "tea-d98210cbbpdc73dcrkvg" // 24 chars, the real id shape
	for svcLen := 1; svcLen <= 30; svcLen++ { // ValidResourceName caps at 30
		service := ""
		for len(service) < svcLen {
			service += "a"
		}
		object := tenant + "-" + service
		for hashLen := 6; hashLen <= 10; hashLen++ { // observed live: 6–10
			hash := ""
			for len(hash) < hashLen {
				hash += "b"
			}
			base := object + "-" + hash + "-"
			if len(base) > maxGeneratedNameLength {
				base = base[:maxGeneratedNameLength]
			}
			pod := base + "c2d4e" // utilrand.String(5), alphanumeric
			// The operator's instance-id webhook names the pod itself, with
			// no cut (w4/m322 t009); the API server keeps that name.
			stamped := object + "-" + hash + "-c2d4e"
			if !mustMatchPod(t, object, stamped) {
				t.Errorf("service name %d chars, hash %d chars: webhook-named pod %q unmatched", svcLen, hashLen, stamped)
			}
			if !mustMatchPod(t, object, pod) {
				t.Errorf("service name %d chars, hash %d chars: pod %q (%d chars) unmatched\nregex: %s",
					svcLen, hashLen, pod, len(pod), PodNameRegex(object))
			}
			if len(pod) > maxPodNameLength {
				t.Errorf("generated pod name %q exceeds %d chars — test model is wrong", pod, maxPodNameLength)
			}
		}
	}
}

// TestPodNameRegexCoversLongObjectNames walks the generator at the object
// lengths past TestPodNameRegexCoversEveryGeneratedName's 55-char ceiling:
// a service recreated while its predecessor tears down takes CRName plus a
// "-xxxx" suffix (appObjectName), so object names reach 60 chars. At 58 the
// generateName cut eats the separating hyphen itself (pod = object + five
// random, no hyphen); past 58 the cut lands inside the object name, so the
// pod carries only its first 58 chars. The selector must still name those
// pods — they are what the API server produces while the naming webhook is
// unreachable — and no other tenant's.
func TestPodNameRegexCoversLongObjectNames(t *testing.T) {
	const tenant = "tea-d98210cbbpdc73dcrkvg" // 24 chars, the real id shape
	generatePod := func(object, hash string) string {
		base := object + "-" + hash + "-"
		if len(base) > maxGeneratedNameLength {
			base = base[:maxGeneratedNameLength]
		}
		return base + "c2d4e"
	}
	for objLen := 50; objLen <= 60; objLen++ {
		rest := ""
		for len(tenant)+1+len(rest) < objLen {
			rest += "a"
		}
		object := tenant + "-" + rest
		if len(object) != objLen {
			t.Fatalf("object %q is %d chars, want %d", object, len(object), objLen)
		}
		for _, hash := range []string{"5f557c45fd", "6d6cfb"} {
			pod := generatePod(object, hash)
			if !mustMatchPod(t, object, pod) {
				t.Errorf("object %d chars, hash %d chars: generated pod %q unmatched\nregex: %s",
					objLen, len(hash), pod, PodNameRegex(object))
			}
			stamped := object + "-" + hash + "-c2d4e"
			if !mustMatchPod(t, object, stamped) {
				t.Errorf("object %d chars, hash %d chars: webhook-named pod %q unmatched", objLen, len(hash), stamped)
			}
		}
		// Another tenant's long-named App stays out in either shape.
		other := "tea-aaaaaaaaaaaaaaaaaaaa" + object[len(tenant):]
		for _, pod := range []string{generatePod(other, "5f557c45fd"), other + "-5f557c45fd-c2d4e"} {
			if mustMatchPod(t, object, pod) {
				t.Errorf("object %d chars: sibling pod %q is selected", objLen, pod)
			}
		}
	}
	// The recreated shape itself: CRName(24+1+30) plus "-xxxx" is 60 chars.
	recreated := tenant + "-" + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" + "-x7q2"
	if len(recreated) != 60 {
		t.Fatalf("recreated %q is %d chars, want 60", recreated, len(recreated))
	}
	if pod := generatePod(recreated, "5f557c45fd"); !mustMatchPod(t, recreated, pod) {
		t.Errorf("recreated object: generated pod %q unmatched\nregex: %s", pod, PodNameRegex(recreated))
	}
}

// TestPodNameMatcherIsShared pins the matcher string both the usage meter and
// the metrics feature build from, so the two can never drift into charging for
// pods the Metrics page does not chart.
func TestPodNameMatcherIsShared(t *testing.T) {
	got := PodNameMatcher("tea-abc", "tea-abc-web")
	want := fmt.Sprintf(`namespace="tea-abc",pod=~%q,container!=""`, PodNameRegex("tea-abc-web"))
	if got != want {
		t.Errorf("PodNameMatcher:\n got %s\nwant %s", got, want)
	}
}

// w4/m322: every run pod of a cron App is selected, scheduled or manual, at
// every service name length, and no sibling App's pod is. The run pod names
// are built from the same contract functions the operator names the Jobs with.
func TestPodNameRegexSelectsEveryCronRunPod(t *testing.T) {
	const tenant = "tea-daif693dqjvc73e7as3g-"
	runAt := "2026-11-11T06:42:59.123456Z"
	// generatePod is what the API server names a Job's pod: the generateName
	// base "<job>-", cut to 58 characters, then five random ones.
	generatePod := func(job string) string {
		base := job + "-"
		if len(base) > maxGeneratedNameLength {
			base = base[:maxGeneratedNameLength]
		}
		return base + "wkvfv"
	}
	// stampPod is what the operator's instance-id webhook names it: the same
	// base and five random characters, never cut (instance_id.go), which is
	// the shape production runs.
	stampPod := func(job string) string { return job + "-wkvfv" }
	for _, service := range []string{"qa-20261111-cr81", "qa-20261111-cron-mid-25x", "qa-2026111-cronjob-name-22ch", "qa-20261111-cr81-longname-0030"} {
		obj := tenant + service
		scheduledJob := appv1alpha1.CronJobName(obj) + "-29906350"
		manualJob := appv1alpha1.ManualCronRunJobName(obj, runAt)
		for _, pod := range []string{generatePod(scheduledJob), generatePod(manualJob), stampPod(scheduledJob), stampPod(manualJob)} {
			if !mustMatchPod(t, obj, pod) {
				t.Errorf("%s: run pod %q is not selected", service, pod)
			}
		}
		// A sibling web service named "<service>-run" stays out, whatever its
		// ReplicaSet hash looks like.
		sibling := obj + "-run"
		for _, pod := range []string{sibling + "-5f557c45-ll7x9", sibling + "-5f557c45fd-ll7x9", sibling + "-r1c18537e-wkvfv"} {
			if mustMatchPod(t, obj, pod) {
				t.Errorf("%s: sibling pod %q is selected", service, pod)
			}
		}
	}
	// The live shape (round 81, a kind cluster's Job of the same name): the
	// long name's scheduled pod, cut to 63 characters.
	long := tenant + "qa-20261111-cr81-longname-0030"
	if !mustMatchPod(t, long, "tea-daif693dqjvc73e7as3g-qa-20261111-cr-5cb8a9072637-29906dsdzn") {
		t.Error("the long-name scheduled run pod is not selected")
	}
	// The production shape (round 166, t009): a 30-character cron's pods are
	// named by the webhook, 67 characters scheduled and 68 manual. Their
	// hostnames were these names cut at 63.
	prod := tenant + "qa-20261112-r166-longcronjob12"
	for _, pod := range []string{
		"tea-daif693dqjvc73e7as3g-qa-20261112-r1-5309e6408859-29907625-k8x2q",
		"tea-daif693dqjvc73e7as3g-qa-20261112-r1-5309e6408859-r6d3f1282-p4m7z",
	} {
		if got := appv1alpha1.CronJobName(prod); got != pod[:len(got)] {
			t.Fatalf("CronJobName(%q) = %q, not the live prefix of %q", prod, got, pod)
		}
		if !mustMatchPod(t, prod, pod) {
			t.Errorf("the production run pod %q (%d chars) is not selected", pod, len(pod))
		}
	}
	// Another long-named App of the same 39-character prefix hashes to a
	// different CronJob name, so its run pods stay out in either shape.
	other := tenant + "qa-20261112-r166-longcronjob13"
	otherJob := appv1alpha1.CronJobName(other)
	if otherJob == appv1alpha1.CronJobName(prod) {
		t.Fatalf("CronJobName collides for %q and %q", prod, other)
	}
	for _, pod := range []string{stampPod(otherJob + "-29907625"), stampPod(otherJob + "-r6d3f1282"), generatePod(otherJob + "-29907625")} {
		if mustMatchPod(t, prod, pod) {
			t.Errorf("a sibling cron's run pod %q is selected", pod)
		}
	}
	// A web service whose object name extends the hashed CronJob name keeps a
	// hyphen after its own segment, untruncated or cut, so it stays out too.
	webObj := appv1alpha1.CronJobName(prod) + "-x"
	for _, pod := range []string{webObj + "-5f557c45fd-ll7x9", generatePod(webObj + "-5f557c45fd")} {
		if mustMatchPod(t, prod, pod) {
			t.Errorf("web pod %q of object %q is selected", pod, webObj)
		}
	}
}
