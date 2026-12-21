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

package core

import (
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/id/idtest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/467: a CR an etcd restore re-applied reads the creation its id
// records, not the restore's creationTimestamp.
func TestCreatedAt(t *testing.T) {
	minted := time.Date(2026, 11, 3, 8, 56, 37, 0, time.UTC)
	restored := metav1.NewTime(time.Date(2026, 12, 18, 9, 13, 34, 0, time.UTC))
	meta := func(name string, labels map[string]string, created metav1.Time) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Labels: labels, CreationTimestamp: created}
	}
	for _, tc := range []struct {
		name string
		obj  metav1.Object
		want time.Time
	}{
		{"service: its srv- id's mint", &appv1alpha1.App{ObjectMeta: meta("hello-go", map[string]string{LabelAppID: idtest.At(ids.Service, minted)}, restored)}, minted},
		{"cron job: its crn- id's mint", &appv1alpha1.App{ObjectMeta: meta("nightly", map[string]string{LabelAppID: idtest.At(ids.CronJob, minted)}, restored)}, minted},
		{"Key Value: its red- name's mint", &appv1alpha1.KeyValue{ObjectMeta: meta(idtest.At(ids.KeyValue, minted), nil, restored)}, minted},
		{"Postgres: its dpg- name's mint", &appv1alpha1.Database{ObjectMeta: meta(idtest.At(ids.Postgres, minted), nil, restored)}, minted},
		{"legacy name: the creationTimestamp", &appv1alpha1.App{ObjectMeta: meta("hello-go", nil, restored)}, restored.Time},
		{"unregistered prefix: the creationTimestamp", &appv1alpha1.App{ObjectMeta: meta("zzz"+idtest.At(ids.Service, minted)[3:], nil, restored)}, restored.Time},
		{"id minted after creation: the creationTimestamp", &appv1alpha1.KeyValue{ObjectMeta: meta(idtest.At(ids.KeyValue, restored.Add(time.Hour)), nil, restored)}, restored.Time},
		{"no creationTimestamp: zero", &appv1alpha1.Database{ObjectMeta: meta(idtest.At(ids.Postgres, minted), nil, metav1.Time{})}, time.Time{}},
	} {
		if got := CreatedAt(tc.obj); !got.Equal(tc.want) {
			t.Errorf("%s: CreatedAt = %s, want %s", tc.name, got, tc.want)
		}
	}
}
