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

package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's Postgres Datadog monitoring (render.com/docs/datadog, w6/m1097):
// datadogAPIKey and datadogSite on create, update and recovery. The key is
// written once, into a Secret beside the database that the agent reads as its
// environment, and never read back: a read answers only whether one is set
// (GraphQL hasDatadogAPIKey). ADR009 § Datadog monitoring.

// labelDatadogAPIKeyOf marks a key's Secret with the database it belongs to,
// so a change can remove every key Secret but the current one.
const labelDatadogAPIKeyOf = "app.bex.co/datadog-api-key-of"

// datadogAPIKeyMaxBytes bounds a key. Datadog's are 32 hexadecimal
// characters; the bound only keeps an arbitrary value out of a Secret.
const datadogAPIKeyMaxBytes = 256

// datadogSiteIDs is the order the refusal lists Render's sites in.
var datadogSiteIDs = []string{"US1", "US3", "US5", "EU1"}

// resolveDatadogSite reads a datadogSite as sent, case-insensitively: Render's
// docs' ids, with EU (its dashboard's id for EU1) taken as EU1. Empty is the
// default, US1.
func resolveDatadogSite(site string) (string, error) {
	id := strings.ToUpper(strings.TrimSpace(site))
	if id == "EU" {
		id = "EU1"
	}
	if id == "" {
		return appv1alpha1.DatadogDefaultSite, nil
	}
	if _, ok := appv1alpha1.DatadogSites[id]; !ok {
		return "", core.NewBadRequestError(
			"POSTGRES_DATADOG_SITE_UNKNOWN",
			"datadogSite must be one of "+strings.Join(datadogSiteIDs, ", "),
			map[string]any{"field": "datadogSite", "supportedSites": slices.Clone(datadogSiteIDs)},
		)
	}
	return id, nil
}

// The names a call sends the key under: a create's and an update's, and a
// recovery's, as Render's REST spells each. GraphQL's recovery takes both.
const (
	datadogKeyField         = "datadogAPIKey"
	datadogKeyFieldRecovery = "datadogApiKey"
)

// checkDatadogAPIKey refuses a key no Datadog key looks like, without echoing
// it. field is the name it was sent under.
func checkDatadogAPIKey(field, key string) error {
	if len(key) > datadogAPIKeyMaxBytes || strings.IndexFunc(key, func(r rune) bool {
		return unicode.IsSpace(r) || !unicode.IsPrint(r)
	}) >= 0 {
		return core.NewBadRequestError(
			"POSTGRES_DATADOG_API_KEY_INVALID",
			fmt.Sprintf("%s must be a Datadog API key: at most %d printable characters, no spaces", field, datadogAPIKeyMaxBytes),
			map[string]any{"field": field},
		)
	}
	return nil
}

// authorizeDatadogAPIKey takes the export class when a request sets a Datadog
// key (ADR012 §7): the setting outlives the caller's own access. Every other
// request passes: an empty key removes the monitoring, and a recovery that
// names no key keeps its source's.
func (s *Service) authorizeDatadogAPIKey(ctx context.Context, key *string) error {
	if key == nil || *key == "" {
		return nil
	}
	return s.AuthorizeExportClass(ctx)
}

// datadogAPIKeySecretName is the key's Secret for database id. Its name is a
// digest of the id and the key, so the same key keeps its Secret, a new key
// gets a new one (and the Database a new name, which restarts it), and two
// databases given one key share nothing.
func datadogAPIKeySecretName(id, key string) string {
	digest := sha256.Sum256([]byte(id + "\x00" + key))
	return fmt.Sprintf("%s-datadog-%x", id, digest[:8])
}

// datadogChange is what a request's datadogAPIKey and datadogSite resolve to
// for one database: the monitoring to set (nil removes it) and the key to
// write, "" when the current Secret stays.
type datadogChange struct {
	spec *appv1alpha1.DatabaseDatadog
	key  string
	// restartAt restarts the database when the monitoring changes, as Render
	// "Restarts Postgres on change". Zero for a new database.
	restartAt time.Time
}

// resolveDatadog reads a request's key and site against the database's
// current monitoring (nil for a new database). Omitted key and site change
// nothing (nil). An empty key removes the monitoring. A key sets it, at the
// site given, else the current one, else US1. A site alone moves an existing
// key to it, and needs a key to move. keyField is the name the key is sent
// under.
func resolveDatadog(id string, current *appv1alpha1.DatabaseDatadog, keyField string, key, site *string) (*datadogChange, error) {
	if key == nil && site == nil {
		return nil, nil
	}
	siteID := ""
	if site != nil {
		var err error
		if siteID, err = resolveDatadogSite(*site); err != nil {
			return nil, err
		}
	}
	if key != nil && *key == "" {
		return &datadogChange{}, nil
	}
	if key == nil {
		if current == nil {
			if strings.TrimSpace(*site) == "" {
				return nil, nil
			}
			return nil, core.NewBadRequestError(
				"POSTGRES_DATADOG_KEY_REQUIRED",
				"datadogSite needs a Datadog API key: send "+keyField+" with it",
				map[string]any{"field": keyField},
			)
		}
		next := *current
		next.Site = siteID
		return &datadogChange{spec: &next}, nil
	}
	if err := checkDatadogAPIKey(keyField, *key); err != nil {
		return nil, err
	}
	if site == nil && current != nil {
		siteID = current.Site
	}
	if siteID == "" {
		siteID = appv1alpha1.DatadogDefaultSite
	}
	return &datadogChange{
		spec: &appv1alpha1.DatabaseDatadog{Site: siteID, APIKeySecretName: datadogAPIKeySecretName(id, *key)},
		key:  *key,
	}, nil
}

// apply sets the change on d, and restarts d when its monitoring changes.
func (c *datadogChange) apply(d *appv1alpha1.Database) {
	if c == nil || equalDatadog(d.Spec.Datadog, c.spec) {
		return
	}
	d.Spec.Datadog = c.spec.DeepCopy()
	if !c.restartAt.IsZero() {
		d.Spec.RestartedAt = monotonicTimestamp(c.restartAt, d.Spec.RestartedAt)
	}
}

func equalDatadog(a, b *appv1alpha1.DatabaseDatadog) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// refuseDatadogRoleConflict refuses monitoring for a database one of whose
// own roles is named datadog (created before the name was reserved): the
// agent's role would take that credential's password.
func refuseDatadogRoleConflict(d *appv1alpha1.Database, keyField string, c *datadogChange) error {
	if c == nil || c.spec == nil {
		return nil
	}
	if !appv1alpha1.OwnsDatadogRole(d) {
		return nil
	}
	return core.NewBadRequestError(
		"POSTGRES_DATADOG_ROLE_TAKEN",
		"Datadog monitoring reads the database as the role datadog, which one of this database's credentials already uses; delete that credential first",
		map[string]any{"field": keyField},
	)
}

// writeDatadogAPIKey writes c's key into its Secret, owned by d so it goes
// with the database. A Secret already there holds the same key (its name is
// the key's digest), so it is left as it is.
func (s *Service) writeDatadogAPIKey(ctx context.Context, d *appv1alpha1.Database, c *datadogChange) error {
	if c == nil || c.spec == nil || c.key == "" {
		return nil
	}
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      c.spec.APIKeySecretName,
			Namespace: d.Namespace,
			Labels: map[string]string{
				labelDatadogAPIKeyOf:                      d.Name,
				appv1alpha1.LabelProtectedFromTenantMount: appv1alpha1.ProtectedFromTenantMount,
			},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{appv1alpha1.DatadogAPIKeySecretKey: []byte(c.key)},
	}
	if err := controllerutil.SetOwnerReference(d, sec, s.Client.Scheme()); err != nil {
		return err
	}
	if err := s.Client.Create(ctx, sec); err != nil && !apierrors.IsAlreadyExists(err) {
		return core.HideCause(fmt.Errorf("%w: the Datadog API key could not be stored; retry", core.ErrUnavailable), err)
	}
	return nil
}

// pruneDatadogAPIKeys removes d's key Secrets other than the one kept names
// (all of them when kept is nil). Best effort: a Secret left behind is owned
// by d and goes with it.
func (s *Service) pruneDatadogAPIKeys(ctx context.Context, d *appv1alpha1.Database, kept *appv1alpha1.DatabaseDatadog) {
	var list corev1.SecretList
	if err := s.Client.List(ctx, &list, client.InNamespace(d.Namespace), client.MatchingLabels{labelDatadogAPIKeyOf: d.Name}); err != nil {
		return
	}
	for i := range list.Items {
		sec := &list.Items[i]
		if kept != nil && sec.Name == kept.APIKeySecretName {
			continue
		}
		_ = s.Client.Delete(ctx, sec)
	}
}

// datadogAPIKeyOf reads d's key from its Secret, for a recovery that copies
// it. "" when d has no monitoring.
func (s *Service) datadogAPIKeyOf(ctx context.Context, d *appv1alpha1.Database) (string, error) {
	if d.Spec.Datadog == nil {
		return "", nil
	}
	var sec corev1.Secret
	if err := s.Client.Get(ctx, client.ObjectKey{Namespace: d.Namespace, Name: d.Spec.Datadog.APIKeySecretName}, &sec); err != nil {
		if apierrors.IsNotFound(err) {
			return "", nil
		}
		return "", core.HideCause(fmt.Errorf("%w: the source database's Datadog API key could not be read; retry", core.ErrUnavailable), err)
	}
	return string(sec.Data[appv1alpha1.DatadogAPIKeySecretKey]), nil
}

// datadogSiteOf is d's Datadog site, "" without monitoring.
func datadogSiteOf(d *appv1alpha1.Database) string {
	if d.Spec.Datadog == nil {
		return ""
	}
	return d.Spec.Datadog.Site
}
