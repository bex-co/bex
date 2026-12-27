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
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
)

// DatabaseDatadog is a Database's Datadog monitoring, Render's Postgres
// datadogAPIKey and datadogSite (render.com/docs/datadog; w6/m1097). While it
// is set, every instance of the database runs a Datadog agent beside
// PostgreSQL that reports its Postgres, disk, network, CPU and memory metrics
// to the site, tagged database-id:<id>. The key itself is never on the
// Database: bex-api writes it into the Secret APIKeySecretName names.
type DatabaseDatadog struct {
	// Site is Render's Datadog site id (DatadogSites).
	// +kubebuilder:validation:Enum=US1;US3;US5;EU1
	Site string `json:"site"`

	// APIKeySecretName names the Secret in the Database's namespace whose
	// DatadogAPIKeySecretKey entry holds the key. bex-api names it after the
	// key's digest (DatadogAPIKeySecretName), so a new key is a new name, and
	// a new name restarts the database, as Render restarts it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	APIKeySecretName string `json:"apiKeySecretName"`
}

// DatadogSites maps Render's Datadog site ids to the Datadog site each names
// (the agent's DD_SITE). Render's docs list "US1, US3, US5, and EU1"; its
// dashboard's id for the last is EU, labelled "EU1 - datadoghq.eu", which
// bex-api takes as EU1.
var DatadogSites = map[string]string{
	"US1": "datadoghq.com",
	"US3": "us3.datadoghq.com",
	"US5": "us5.datadoghq.com",
	"EU1": "datadoghq.eu",
}

const (
	// DatadogDefaultSite is the site a key set without one reports to, as
	// Render's datadogSite "Defaults to 'US1'".
	DatadogDefaultSite = "US1"

	// DatadogMonitorRole is the PostgreSQL role the agent reads statistics as,
	// a member of pg_monitor. Render refuses the username for a new database
	// for the same reason, so no credential can take it.
	DatadogMonitorRole = "datadog"

	// DatadogAPIKeySecretKey is the entry of the key's Secret that holds it,
	// named as the agent's variable so the Secret is the agent's environment.
	DatadogAPIKeySecretKey = "DD_API_KEY"
)

// DatadogAgentDataPath is where the agent sees the database's data volume:
// CNPG's mount path for it, which the agent's disk check is held to.
const DatadogAgentDataPath = "/var/lib/postgresql/data"

// DatadogAgentCheckFiles are the agent's checks, the agent Secret's entries
// it mounts as its conf.d: Render's Postgres, Disk and Network integrations
// and the cpu and memory checks behind system.cpu.* and system.mem.*.
var DatadogAgentCheckFiles = []string{"cpu.yaml", "disk.yaml", "memory.yaml", "network.yaml", "postgres.yaml"}

// OwnsDatadogRole reports whether one of d's own credentials, the owner or an
// added user, is named datadog (one created before the name was reserved):
// that role is never the agent's.
func OwnsDatadogRole(d *Database) bool {
	if d.Spec.EffectiveDatabaseUser(d.Name) == DatadogMonitorRole {
		return true
	}
	for _, u := range d.Spec.Users {
		if u.Name == DatadogMonitorRole {
			return true
		}
	}
	return false
}

// DatadogAgentSecretName is the Secret the operator writes for database id
// while Datadog is on: the monitor role's username and password, which CNPG
// sets on the role, and the agent's check configuration, which names them.
// A read replica's agent uses its primary's.
func DatadogAgentSecretName(id string) string {
	return id + datadogAgentSecretSuffix
}

const datadogAgentSecretSuffix = "-datadog-agent"

// DatadogAPIKeySecretName is the Secret bex-api writes a Datadog key into for
// database id. The name is a digest of the id and the key, so the same key
// keeps its Secret, a new key gets a new one (and the Database a new name,
// which restarts it), and two databases given one key share nothing.
func DatadogAPIKeySecretName(id, key string) string {
	digest := sha256.Sum256([]byte(id + "\x00" + key))
	return fmt.Sprintf("%s-datadog-%x", id, digest[:8])
}

// datadogAPIKeySecretSuffix is what DatadogAPIKeySecretName adds to the id.
var datadogAPIKeySecretSuffix = regexp.MustCompile(`^-datadog-[0-9a-f]{16}$`)

// AreDatadogSecretNames reports whether agentSecret and keySecret are the
// agent's Secret and a key's Secret of one and the same database
// (DatadogAgentSecretName, DatadogAPIKeySecretName).
func AreDatadogSecretNames(agentSecret, keySecret string) bool {
	id, ok := strings.CutSuffix(agentSecret, datadogAgentSecretSuffix)
	if !ok || id == "" {
		return false
	}
	suffix, ok := strings.CutPrefix(keySecret, id)
	return ok && datadogAPIKeySecretSuffix.MatchString(suffix)
}

// The labels and annotations the operator puts on every instance Pod of a
// Database with Datadog monitoring (through the CNPG Cluster's
// inheritedMetadata) and the Pod webhook reads to add the agent.
const (
	// LabelDatadogAgent selects the Pods the webhook adds the agent to.
	LabelDatadogAgent = "app.bex.co/datadog-agent"
	// DatadogAgentEnabled is LabelDatadogAgent's value.
	DatadogAgentEnabled = "enabled"
	// AnnotationDatadogSite is the Pod's Datadog site id.
	AnnotationDatadogSite = "app.bex.co/datadog-site"
	// AnnotationDatadogAPIKeySecret names the key's Secret.
	AnnotationDatadogAPIKeySecret = "app.bex.co/datadog-api-key-secret"
	// AnnotationDatadogDatabaseID is the database-id tag the Pod's metrics carry.
	AnnotationDatadogDatabaseID = "app.bex.co/datadog-database-id"
	// AnnotationDatadogAgentSecret names the agent's Secret
	// (DatadogAgentSecretName): a read replica's is its primary's.
	AnnotationDatadogAgentSecret = "app.bex.co/datadog-agent-secret"
	// AnnotationDatadogPlanMemory is the plan's RAM as Render sells it
	// (tiers.PostgresTier.Memory, not the container's), a quantity: the
	// agent's system.mem.total (w6/m1157).
	AnnotationDatadogPlanMemory = "app.bex.co/datadog-plan-memory"
	// AnnotationDatadogPlanCPU is the plan's CPU, a quantity: what the
	// agent's system.cpu.* are shares of (w6/m1157).
	AnnotationDatadogPlanCPU = "app.bex.co/datadog-plan-cpu"
)
