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

package apps

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Safe non-secret value extractors for BlueprintFieldChange (w3/m719).
//
// Every helper below uses an explicit allowlist of non-secret fields so that
// env-var values, secret files, generated values, passwords, and tokens can
// never enter planned action JSON or GraphQL responses.

func stripRepoURLUserinfo(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.Contains(trimmed, "://") {
		return trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.User == nil {
		return trimmed
	}
	parsed.User = nil
	return parsed.String()
}

func effectiveBlueprintServicePlan(svcType, rawPlan string) string {
	if svcType == appv1alpha1.TypeStaticSite {
		return ""
	}
	if tier, err := resolveTierForType(svcType, rawPlan); err == nil {
		return tier
	}
	return strings.TrimSpace(rawPlan)
}

func effectiveSpecReplicas(spec appv1alpha1.AppSpec) int32 {
	if spec.Replicas <= 0 {
		return 1
	}
	return spec.Replicas
}

func effectiveServiceCommand(spec appv1alpha1.AppSpec) string {
	if effectiveType(spec.Type) == appv1alpha1.TypeCronJob && spec.Command != "" {
		return spec.Command
	}
	return spec.StartCommand
}

func formatShutdownDelay(delay *int32) string {
	if delay == nil {
		return "30"
	}
	return strconv.Itoa(int(*delay))
}

func effectiveSubdomainPolicy(policy string) string {
	if policy == "" {
		return "enabled"
	}
	return policy
}

func formatAutoscalingSummary(spec *appv1alpha1.AutoscalingSpec) string {
	if spec == nil || !spec.Enabled {
		return ""
	}
	parts := make([]string, 0, 3)
	if spec.TargetCPUPercent != nil && *spec.TargetCPUPercent > 0 {
		parts = append(parts, fmt.Sprintf("CPU: %d%%", *spec.TargetCPUPercent))
	}
	if spec.TargetMemoryPercent != nil && *spec.TargetMemoryPercent > 0 {
		parts = append(parts, fmt.Sprintf("Memory: %d%%", *spec.TargetMemoryPercent))
	}
	minR := spec.MinReplicas
	if minR <= 0 {
		minR = 1
	}
	parts = append(parts, fmt.Sprintf("Instances: %d-%d", minR, spec.MaxReplicas))
	return strings.Join(parts, ", ")
}

func diskMountPath(disk *appv1alpha1.DiskSpec) string {
	if disk == nil {
		return ""
	}
	return disk.MountPath
}

func buildFilterConfigured(filter *appv1alpha1.BuildFilterSpec) string {
	if filter == nil || (len(filter.Paths) == 0 && len(filter.IgnoredPaths) == 0) {
		return ""
	}
	return "configured"
}

func joinServiceDomains(spec appv1alpha1.AppSpec) string {
	raw := blueprintDomainList(spec)
	domains := make([]string, 0, len(raw))
	for _, host := range raw {
		if target := effectiveHostRedirect(spec, host); target != "" {
			domains = append(domains, host+" -> "+target)
		} else {
			domains = append(domains, host)
		}
	}
	return strings.Join(domains, ", ")
}

func effectiveMaintenanceMode(m *appv1alpha1.MaintenanceModeSpec) MaintenanceModeView {
	mode := maintenanceModeView(m)
	mode.URI = strings.TrimSpace(mode.URI)
	return mode
}

// setDisplayValues shows from and to, or neither when they read the same: the
// field changed in a part they do not show, and two equal values would say
// that nothing did (w34-routine/628).
func (c *BlueprintFieldChange) setDisplayValues(from, to string) {
	if from == to {
		from, to = "", ""
	}
	c.From, c.To = from, to
}

// enrichDiskChange shows the mount path, which Render's sentence names, and
// carries the whole disk beside it.
func enrichDiskChange(change *BlueprintFieldChange, from, to *appv1alpha1.DiskSpec) {
	change.setDisplayValues(diskMountPath(from), diskMountPath(to))
	if before, after := serviceDiskView(from), serviceDiskView(to); !ptr.Equal(before, after) {
		change.DiskChange = &BlueprintDiskChange{From: before, To: after}
	}
}

// Keep the single-edit display values understood by older clients. When
// both settings change, the toggle retains its slot and the page travels
// alongside it on the same field.
func enrichMaintenanceChange(change *BlueprintFieldChange, from, to MaintenanceModeView) {
	if from.Enabled != to.Enabled {
		change.From, change.To = "disabled", "enabled"
		if from.Enabled {
			change.From, change.To = "enabled", "disabled"
		}
	}
	if from.URI != to.URI {
		if from.Enabled == to.Enabled {
			change.From, change.To = "uri:"+from.URI, "uri:"+to.URI
		} else {
			change.MaintenanceURIChange = &BlueprintMaintenanceURIChange{From: from.URI, To: to.URI}
		}
	}
}

// serviceFieldDisplayValues returns safe non-secret (from, to) display strings
// for an allowlisted service field path. Any unlisted path — including envVars,
// secretFiles, ipAllowList, routes, and headers — returns ("", "").
func serviceFieldDisplayValues(path string, served, probe appv1alpha1.AppSpec, currentBuildSource, desiredBuildSource, regCredName string) (string, string) {
	switch path {
	case "type":
		return effectiveType(served.Type), effectiveType(probe.Type)
	case "plan":
		return cmp.Or(served.Tier, "free"), cmp.Or(probe.Tier, "free")
	case "runtime":
		return core.EffectiveRuntime(served, effectiveType(served.Type)), core.EffectiveRuntime(probe, effectiveType(probe.Type))
	case "repo":
		return stripRepoURLUserinfo(served.Repo), stripRepoURLUserinfo(probe.Repo)
	case "branch":
		return served.Branch, probe.Branch
	case "builder":
		return served.Builder, probe.Builder
	case "rootDir":
		return served.RootDir, probe.RootDir
	case "buildCommand":
		return served.BuildCommand, probe.BuildCommand
	case "startCommand", "dockerCommand":
		return effectiveServiceCommand(served), effectiveServiceCommand(probe)
	case "preDeployCommand":
		return served.PreDeployCommand, probe.PreDeployCommand
	case "dockerfilePath":
		return served.DockerfilePath, probe.DockerfilePath
	case "dockerContext":
		return served.DockerContext, probe.DockerContext
	case "registryCredential":
		return "", strings.TrimSpace(regCredName)
	case "schedule":
		return served.Schedule, probe.Schedule
	case "healthCheckPath":
		return served.HealthCheckPath, probe.HealthCheckPath
	case "staticPublishPath":
		return served.PublishPath, probe.PublishPath
	case "numInstances":
		return strconv.Itoa(int(effectiveSpecReplicas(served))), strconv.Itoa(int(effectiveSpecReplicas(probe)))
	case "maxShutdownDelaySeconds":
		return formatShutdownDelay(served.MaxShutdownDelaySeconds), formatShutdownDelay(probe.MaxShutdownDelaySeconds)
	case "autoDeploy":
		return strconv.FormatBool(served.AutoDeploy), strconv.FormatBool(probe.AutoDeploy)
	case "autoDeployTrigger":
		return renderAutoDeployTrigger(served), renderAutoDeployTrigger(probe)
	case "renderSubdomainPolicy":
		return effectiveSubdomainPolicy(served.SubdomainPolicy), effectiveSubdomainPolicy(probe.SubdomainPolicy)
	case "scaling":
		return formatAutoscalingSummary(served.Autoscaling), formatAutoscalingSummary(probe.Autoscaling)
	case "buildFilter":
		return buildFilterConfigured(served.BuildFilter), buildFilterConfigured(probe.BuildFilter)
	case "buildSource":
		return currentBuildSource, desiredBuildSource
	case "image":
		return store.PublicImageRef(served.Image), store.PublicImageRef(probe.Image)
	case "domains", "domain":
		return joinServiceDomains(served), joinServiceDomains(probe)
	case "initialDeployHook":
		return served.InitialDeployHook, probe.InitialDeployHook
	default:
		return "", ""
	}
}

func enrichServiceFieldChanges(changes []BlueprintFieldChange, served, probe appv1alpha1.AppSpec, currentBuildSource, desiredBuildSource, regCredName string) {
	for i := range changes {
		switch changes[i].Path {
		case "maintenanceMode":
			enrichMaintenanceChange(&changes[i], effectiveMaintenanceMode(served.MaintenanceMode), effectiveMaintenanceMode(probe.MaintenanceMode))
		case "disk":
			enrichDiskChange(&changes[i], served.Disk, probe.Disk)
		default:
			changes[i].setDisplayValues(serviceFieldDisplayValues(changes[i].Path, served, probe, currentBuildSource, desiredBuildSource, regCredName))
		}
	}
}

func enrichBuildSourceFieldChanges(changes []BlueprintFieldChange, served, probe appv1alpha1.AppSpec, regCredName string) {
	for i := range changes {
		field := strings.TrimPrefix(changes[i].Path, "git.")
		if field == "envVars" {
			continue
		}
		changes[i].setDisplayValues(serviceFieldDisplayValues(field, served, probe, "", "", regCredName))
	}
}

// Keep the order of the source list. The plan admits at most five replicas.
func replicaNamesOnlyIn(source, other []appv1alpha1.DatabaseReadReplica) []string {
	var names []string
	for _, replica := range source {
		if !slices.ContainsFunc(other, func(r appv1alpha1.DatabaseReadReplica) bool { return r.Name == replica.Name }) {
			names = append(names, replica.Name)
		}
	}
	return names
}

func enrichDatabaseFieldChanges(changes []BlueprintFieldChange, live, probe *appv1alpha1.Database) {
	for i := range changes {
		switch changes[i].Path {
		case "plan":
			changes[i].setDisplayValues(cmp.Or(live.Spec.Plan, "free"), cmp.Or(probe.Spec.Plan, "free"))
		case "readReplicas":
			removed := replicaNamesOnlyIn(live.Spec.ReadReplicas, probe.Spec.ReadReplicas)
			added := replicaNamesOnlyIn(probe.Spec.ReadReplicas, live.Spec.ReadReplicas)
			if len(removed)+len(added) > 0 {
				changes[i].ReplicaChanges = &BlueprintReplicaChanges{Removed: removed, Added: added}
			}
		case "diskSizeGB":
			// The size in effect, which the sync judges a declared one
			// against: spec.storageGB is unset on a database created
			// before a create stored it.
			changes[i].setDisplayValues(strconv.Itoa(int(postgres.DatabaseStorageHighWater(live))), strconv.Itoa(int(postgres.DatabaseStorageHighWater(probe))))
		case "highAvailability":
			changes[i].setDisplayValues(strconv.FormatBool(live.Spec.HighAvailability), strconv.FormatBool(probe.Spec.HighAvailability))
		case "storageAutoscalingEnabled":
			changes[i].setDisplayValues(strconv.FormatBool(live.Spec.DiskAutoscaling), strconv.FormatBool(probe.Spec.DiskAutoscaling))
		case "connectionPool":
			changes[i].setDisplayValues(strconv.FormatBool(live.Spec.Pooler), strconv.FormatBool(probe.Spec.Pooler))
		}
	}
}

func enrichKeyValueFieldChanges(changes []BlueprintFieldChange, live, probe appv1alpha1.KeyValueSpec) {
	for i := range changes {
		switch changes[i].Path {
		case "plan":
			changes[i].setDisplayValues(cmp.Or(live.Plan, "free"), cmp.Or(probe.Plan, "free"))
		case "maxmemoryPolicy":
			changes[i].setDisplayValues(live.MaxmemoryPolicy, probe.MaxmemoryPolicy)
		case "persistenceMode":
			changes[i].setDisplayValues(live.PersistenceMode, probe.PersistenceMode)
		}
	}
}

func isolationLabel(isolated bool) string {
	if isolated {
		return "isolated"
	}
	return "unisolated"
}

func protectionLabel(protected bool) string {
	if protected {
		return "protected"
	}
	return "unprotected"
}

// blueprintPlacementDisplayName is where a declaration places a resource, as
// a plan's environment change shows it: its grouping, or "ungrouped".
func blueprintPlacementDisplayName(grouping string, ungrouped bool) string {
	if ungrouped {
		return "ungrouped"
	}
	return blueprintGroupingDisplayName(grouping)
}

func blueprintGroupingDisplayName(grouping string) string {
	if grouping == "" {
		return ""
	}
	project, env, ok := strings.Cut(grouping, "\x00")
	if !ok || project == "" {
		return env
	}
	return project + " / " + env
}

func currentBuildSourceDisplayName(spec appv1alpha1.AppSpec, carriers map[string]*appv1alpha1.App) string {
	if spec.BuildSource == nil || spec.BuildSource.Name == "" {
		return ""
	}
	for name, carrier := range carriers {
		if carrier != nil && (carrier.Name == spec.BuildSource.Name || core.AppPublicID(carrier) == spec.BuildSource.Name) {
			return name
		}
	}
	return spec.BuildSource.Name
}
