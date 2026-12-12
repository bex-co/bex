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
	"cmp"
	"slices"
	"strconv"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// AppJobConfigKey holds the JSON-encoded AppJobConfig in the record.
const AppJobConfigKey = "config"

// AppJobConfig is the contents of the last immutable Secret published by a
// command create. Keep even literal values out of the AppJob. Store one copy
// per source so that several large file Secrets still fit individually.
type AppJobConfig struct {
	Env              []EnvVar `json:"env,omitempty"`
	EnvFromSecret    string   `json:"envFromSecret,omitempty"`
	EnvFromSecrets   []string `json:"envFromSecrets,omitempty"`
	FilesFromSecrets []string `json:"filesFromSecrets,omitempty"`
}

// SavedEnvSecret includes the first save-only edit, before a deploy has
// promoted the service's pending source into spec.
func (a *App) SavedEnvSecret() string {
	return cmp.Or(a.Spec.EnvFromSecret, a.Annotations[PendingEnvSecretAnnotation])
}

// SavedFileSecrets orders the /etc/secrets projection. A service's file
// overrides a linked group's file even if the service added its file first.
func (a *App) SavedFileSecrets() []string {
	own := a.Name + "-files"
	var files []string
	for _, source := range a.Spec.FilesFromSecrets {
		if source != "" && source != own {
			files = append(files, source)
		}
	}
	if slices.Contains(a.Spec.FilesFromSecrets, own) {
		files = append(files, own)
	}
	if pending := a.Annotations[PendingFilesSecretAnnotation]; pending != "" && !slices.Contains(files, pending) {
		files = append(files, pending)
	}
	return files
}

// SavedJobConfig selects saved inputs, independent of the serving release.
func (a *App) SavedJobConfig() AppJobConfig {
	return AppJobConfig{
		Env:              a.Spec.Env,
		EnvFromSecret:    a.SavedEnvSecret(),
		EnvFromSecrets:   slices.Clone(a.Spec.EnvFromSecrets),
		FilesFromSecrets: a.SavedFileSecrets(),
	}
}

// OwnedByApp checks the lifetime of the service that submitted the job.
func (j *AppJob) OwnedByApp(app *App) bool {
	return slices.ContainsFunc(j.OwnerReferences, func(owner metav1.OwnerReference) bool {
		return owner.Kind == "App" && owner.Name == app.Name && owner.UID == app.UID
	})
}

// ConfigSecretName names the record whose presence commits the snapshot.
func (j *AppJob) ConfigSecretName() string { return j.Name + "-config" }

// PinSources replaces each distinct source with its job-local name in
// projection order and returns the copies to write or verify. Individual
// env valueFrom references (rotating credentials) deliberately stay live.
func (c *AppJobConfig) PinSources(job *AppJob) map[string]string {
	copies := make(map[string]string)
	pin := func(source string) string {
		if source == "" {
			return ""
		}
		if copies[source] == "" {
			copies[source] = job.ConfigSecretName() + "-" + strconv.Itoa(len(copies))
		}
		return copies[source]
	}
	for i, source := range c.EnvFromSecrets {
		c.EnvFromSecrets[i] = pin(source)
	}
	c.EnvFromSecret = pin(c.EnvFromSecret)
	for i, source := range c.FilesFromSecrets {
		c.FilesFromSecrets[i] = pin(source)
	}
	return copies
}
