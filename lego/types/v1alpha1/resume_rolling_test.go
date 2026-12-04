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

package v1alpha1

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// TestResumeRolling is w5/m773's marker: only a suspended App whose current,
// uncanceled release is the one its Resume opened rolls while suspended.
func TestResumeRolling(t *testing.T) {
	var nilApp *App
	if nilApp.ResumeRolling() {
		t.Fatal("a nil App must not report ResumeRolling")
	}
	for _, tc := range []struct {
		name        string
		suspended   bool
		annotations map[string]string
		want        bool
	}{
		{"suspended, the resume's release current", true, map[string]string{
			AnnotationResumeReleaseGeneration: "7", AnnotationReleaseGeneration: "7"}, true},
		{"lifted: no longer suspended", false, map[string]string{
			AnnotationResumeReleaseGeneration: "7", AnnotationReleaseGeneration: "7"}, false},
		{"suspended with no resume", true, map[string]string{AnnotationReleaseGeneration: "7"}, false},
		{"a newer release replaced the resume's", true, map[string]string{
			AnnotationResumeReleaseGeneration: "7", AnnotationReleaseGeneration: "8"}, false},
		{"the resume's release was canceled", true, map[string]string{
			AnnotationResumeReleaseGeneration: "7", AnnotationReleaseGeneration: "7", AnnotationCanceledReleaseGeneration: "7"}, false},
		{"an older cancel does not end it", true, map[string]string{
			AnnotationResumeReleaseGeneration: "7", AnnotationReleaseGeneration: "7", AnnotationCanceledReleaseGeneration: "5"}, true},
		{"a malformed marker", true, map[string]string{
			AnnotationResumeReleaseGeneration: "x", AnnotationReleaseGeneration: "7"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &App{ObjectMeta: metav1.ObjectMeta{Annotations: tc.annotations}, Spec: AppSpec{Suspended: tc.suspended}}
			if got := app.ResumeRolling(); got != tc.want {
				t.Fatalf("ResumeRolling() = %v, want %v", got, tc.want)
			}
			if release, ok := app.ResumeRollingRelease(); ok != tc.want || ok && release != 7 {
				t.Fatalf("ResumeRollingRelease() = %d, %v; want 7, %v", release, ok, tc.want)
			}
		})
	}
}
