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

package store

import "context"

// sandboxCostKinds are the meters a sandbox's own rows bill on, and the parts
// of SandboxUsage, which pricing.Sheet.SandboxMicroUSD prices.
var sandboxCostKinds = []string{
	UsageKindSandboxComputeSeconds, UsageKindSandboxCPUSeconds,
	UsageKindSandboxMemoryGBSeconds, UsageKindSandboxSnapshotGBSeconds,
}

// SandboxBilledUsage is what the bill charges one sandbox so far, kind by kind
// (w1/m759): the sum of its billed rows (resource_kind sandbox, service_id the
// sandbox id) in workspaceID, in usage_hourly and usage_monthly alike, since a
// compacted month keeps only its billed total (CompactUsage). A row the usage
// read shows and never bills (hourlyUsageShown, monthlyUsageShown: UsageMonthToDate's
// own classification) counts for nothing, so the figure is the sandbox's line
// on the usage page, every month of it. The retained image of a suspended
// sandbox is keyed by the sandbox id; a named snapshot is keyed by its own
// snp- id and is not the sandbox's.
func (s *PGStore) SandboxBilledUsage(ctx context.Context, workspaceID, sandboxID string) (SandboxUsage, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT kind, SUM(quantity)::bigint
		FROM (
			SELECT h.kind, h.quantity
			FROM usage_hourly h
			WHERE h.workspace_id = $1 AND h.resource_kind = $2 AND h.service_id = $3 AND h.kind = ANY($4::text[])
			  AND NOT `+hourlyUsageShown("h", "$5::text[]", "$6::timestamptz", "$7::timestamptz")+`
			  AND NOT `+egressAttackHour("h")+`
			UNION ALL
			SELECT m.kind, m.quantity
			FROM usage_monthly m
			WHERE m.workspace_id = $1 AND m.resource_kind = $2 AND m.service_id = $3 AND m.kind = ANY($4::text[])
			  AND NOT `+monthlyUsageShown("m", "$5::text[]", "$6::timestamptz", "$7::timestamptz")+`
		) u
		GROUP BY kind`,
		workspaceID, ResourceKindSandbox, sandboxID, sandboxCostKinds,
		sandboxUsageKinds, s.sandboxUsageBilledFrom(), s.storageCapacityBilledFrom())
	if err != nil {
		return SandboxUsage{}, err
	}
	defer rows.Close()
	var u SandboxUsage
	for rows.Next() {
		var kind string
		var total int64
		if err := rows.Scan(&kind, &total); err != nil {
			return SandboxUsage{}, err
		}
		switch kind {
		case UsageKindSandboxComputeSeconds:
			u.ComputeMilliSeconds = total
		case UsageKindSandboxCPUSeconds:
			u.CPUSeconds = total
		case UsageKindSandboxMemoryGBSeconds:
			u.MemoryGBSeconds = total
		case UsageKindSandboxSnapshotGBSeconds:
			u.SnapshotGBSeconds = total
		}
	}
	return u, rows.Err()
}
