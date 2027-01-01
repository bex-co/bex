// Copyright 2026 Tian Pan
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

import { useQuery } from "@apollo/client/react";
import { useKeptAnswer } from "@/common/hooks/use-last-answer";
import { skipPollWhenHidden } from "@/common/lib/polling";
import { PRIMED_FETCH_POLICY } from "@/common/lib/fetch-policy";
import { useMemo } from "react";
import { UsageDocument } from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * One meter's contribution to a resource's cost. Rate and quantity are both
 * quoted in `unit`, so `rateUsd × quantity = costUsd` reads correctly on the
 * page — the backend owns that conversion because it owns the price sheet.
 */
export interface ChargeLine {
  kind: string;
  tier: string;
  /** Display unit for both rate and quantity: "hr", "GB", "min", "GB-mo", "vCPU-hr". */
  unit: string;
  rateUsd: string;
  quantity: string;
  /**
   * The part of `quantity` the workspace plan's included build minutes
   * covered (w6/m308); empty or absent when none did. `costUsd` prices only
   * the rest.
   */
  included?: string;
  costUsd: string;
  /**
   * Sandbox CPU or memory recorded before
   * `EstimatedCost.sandboxUsageBilledFrom` (w22/m314), or for an agent
   * session's sandbox before `EstimatedCost.agentSandboxUsageBilledFrom`
   * (w6/m566): shown at a rate of 0, because the sandbox compute line charged
   * for those hours. Also the datastore storage reading that does not bill on
   * its side of `EstimatedCost.storageCapacityBilledFrom` (w4/m713).
   */
  unbilled?: boolean;
}

/** One resource's estimated cost for the period, with its charge lines. */
export interface ResourceEstimate {
  serviceId: string;
  /**
   * User-facing display name. Retained across the resource's deletion (w2/m96),
   * so it is empty only when bex never recorded a name for the id — fall back
   * to serviceId then.
   */
  serviceName: string;
  /** The named resource no longer exists; the charge is for something deleted. */
  deleted: boolean;
  resourceKind: string;
  costUsd: string;
  charges: ChargeLine[];
}

export interface EstimatedCost {
  totalUsd: string;
  resources: ResourceEstimate[];
  /**
   * RFC3339 instant from which a running sandbox is billed for the CPU it uses
   * and the memory it is allocated instead of the weighted sandbox compute
   * charge (w22/m314). Empty or absent when the period has no sandbox usage.
   */
  sandboxUsageBilledFrom?: string;
  /**
   * RFC3339 instant from which an agent session's sandbox is billed the same
   * way; before it, it kept the weighted sandbox compute charge (w6/m566).
   * Empty or absent when `sandboxUsageBilledFrom` is.
   */
  agentSandboxUsageBilledFrom?: string;
  /**
   * RFC3339 instant from which a Postgres database is billed for its storage
   * capacity and the storage it uses is an `unbilled` line, and a Key Value's
   * storage is not charged (w4/m713). Empty or absent when the period has no
   * datastore storage.
   */
  storageCapacityBilledFrom?: string;
}

/**
 * A normalized Stripe invoice amount over a period (m48/m50).
 *
 * Three figures, not one: under a credit grant Stripe's invoice total is
 * already net of the credit, so a single number could not say both what the
 * period cost and what is owed — a fully-credited period read "$0.00 month to
 * date" beside a nonzero charge tree (w6/m98).
 */
export interface BillingAmount {
  /** Gross rated charge, before discounts, credit, and tax. */
  amountUsd: string;
  /** Billing credit Stripe applied to this period; "0.00" without a grant. */
  creditsAppliedUsd: string;
  /** What Stripe actually collects, after discounts, credit, and tax. */
  amountDueUsd: string;
  currency: string;
  periodStart: string; // RFC3339
  periodEnd: string; // RFC3339
}

/** One finalized Stripe invoice (m48/m50); same three-figure split. */
export interface BillingInvoice {
  id: string;
  /** Stripe's status, upper-cased: OPEN, PAID, VOID or UNCOLLECTIBLE. */
  status: string;
  /** "cycle" or "agent_model_charge" (a charge made when agent model spend reached its threshold). */
  kind: string;
  amountUsd: string;
  creditsAppliedUsd: string;
  amountDueUsd: string;
  currency: string;
  periodStart: string;
  periodEnd: string;
  /** Stripe's hosted invoice page, where an open invoice is paid (Pay Now); null when Stripe gives none (w6/m625). */
  hostedInvoiceUrl: string | null;
  /** Stripe's PDF of the invoice (Download PDF); null when Stripe gives none. */
  invoicePdfUrl: string | null;
}

/** One active credit grant's remaining balance (w5/m70). */
export interface BillingCreditGrant {
  name: string;
  remainingUsd: string;
  /** RFC3339; empty for a grant that never expires. Earliest-expiring first. */
  expiresAt: string;
}

/**
 * Remaining Stripe billing-credit balance (w5/m70). null when the balance is
 * zero or the read degrades — the UI hides credit chrome entirely then.
 */
export interface BillingCredits {
  availableUsd: string;
  currency: string;
  grants: BillingCreditGrant[];
}

/**
 * Real Stripe billing (m48/m50). Distinct from the advisory estimatedCost:
 * this is what the workspace is actually charged. null when there is no bex
 * Subscription, Mode A excludes billing, Stripe is off, or the read degrades.
 */
export interface Billing {
  currentCost: BillingAmount | null;
  invoices: BillingInvoice[];
  credits: BillingCredits | null;
}

/**
 * How complete the metering behind `estimatedCost` is (ADR040). `state` is
 * "complete" | "partial" | "unknown": a degraded source turns the estimate
 * `partial` rather than failing the read, so a money figure built on incomplete
 * data can be caveated (w4/048). `through` bounds a partial estimate (RFC3339,
 * empty when unknown/complete) and `degradedSources` names the unhealthy meters.
 */
export interface Coverage {
  state: string;
  through: string;
  degradedSources: string[];
}

/** Hours Free web services ran this period against the monthly allowance. */
export interface FreeInstanceHours {
  used: number;
  included: number;
}

/**
 * Build minutes this period against the minutes the workspace plan includes
 * (w6/m308); `included` is 0 where no plan applies.
 */
export interface BuildMinutes {
  used: number;
  included: number;
}

/**
 * Outbound bandwidth this period, in GB, against the bandwidth the workspace
 * plan includes (w6/m319); `included` is 0 where no plan applies.
 */
export interface IncludedBandwidth {
  used: number;
  included: number;
}

/**
 * The workspace's verified custom domains now against the count its plan
 * includes (w7/m429; bex-api's `core.IncludedCustomDomains`), `unlimited` on
 * Enterprise.
 * Each domain above it is charged per domain-month (the
 * `custom_domain_seconds` charge line); none is refused for the count.
 */
export interface CustomDomainsUsage {
  used: number;
  included: number;
  unlimited: boolean;
}

/** The monthly fee of the plan the workspace is on (w4/m689). */
export interface PlanFee {
  plan: string;
  /** The plan's listed price, "17.50". */
  usdPerMonth: string;
  /** RFC3339; in the future while the workspace has notice of the fee. */
  chargedFrom: string;
}

/** One model's share of the period's agent model spend (ADR091 D6). */
export interface AgentModelBreakdown {
  model: string;
  costUsd: string;
  inputTokens: number;
  outputTokens: number;
  cacheReadTokens: number;
  cacheWriteTokens: number;
  /** Stopped requests whose usage never arrived, charged on an estimate. */
  estimatedRequests: number;
  /** Their part of `costUsd`. */
  estimatedCostUsd: string;
}

/**
 * The period's bex-provided agent model spend (ADR091 D6), billed at the
 * model provider's cost + 30%; models are highest cost first.
 */
export interface AgentModelUsage {
  monthToDateUsd: string;
  models: AgentModelBreakdown[];
}

export interface UsageSummary {
  workspaceId: string;
  period: string; // "YYYY-MM"
  coverage: Coverage;
  freeInstanceHours: FreeInstanceHours;
  buildMinutes: BuildMinutes;
  includedBandwidth: IncludedBandwidth;
  /** null for a past period (the count is the present one) and where no plan applies. */
  customDomains: CustomDomainsUsage | null;
  /** null where no fee applies, and for a past period without one. */
  planFee: PlanFee | null;
  agentModel: AgentModelUsage | null;
  estimatedCost: EstimatedCost | null;
  billing: Billing | null;
}

export interface UseUsageResult {
  summary: UsageSummary | null;
  loading: boolean;
  error: Error | undefined;
}

/** How often the Usage page re-reads its usage and limits. */
export const USAGE_POLL_INTERVAL_MS = 60_000;

export function useUsage(
  period?: string,
  { skip = false }: { skip?: boolean } = {},
): UseUsageResult {
  const { currentWorkspaceId } = useWorkspace();
  const resolved = currentWorkspaceId != null;
  const { data, loading, error } = useKeptAnswer(
    useQuery(UsageDocument, {
      // { ownerId } and { period, ownerId } key into separate Apollo cache
      // entries — intentional so current-month and historical queries never
      // share a cache slot. Skipped until the switcher's selection resolves, so
      // this never fires with a null ownerId (which the backend would silently
      // route to the caller's default workspace, w6/m18) then refetch once it does.
      variables: period
        ? { period, ownerId: currentWorkspaceId }
        : { ownerId: currentWorkspaceId },
      // `skip`: the caller's role may not view billing details (w9/m620), so
      // the read would only be refused, and each refusal audited.
      skip: !resolved || skip,
      pollInterval: USAGE_POLL_INTERVAL_MS,
      skipPollAttempt: skipPollWhenHidden,
      fetchPolicy: PRIMED_FETCH_POLICY,
      errorPolicy: "none",
    }),
  );

  const raw = data?.usage;
  const summary = useMemo<UsageSummary | null>(
    () =>
      raw
        ? {
            workspaceId: raw.workspaceId ?? "",
            period: raw.period ?? "",
            coverage: {
              state: raw.coverage?.state ?? "unknown",
              through: raw.coverage?.through ?? "",
              degradedSources: (raw.coverage?.degradedSources ?? []).filter(
                Boolean,
              ),
            },
            freeInstanceHours: {
              used: raw.freeInstanceHours?.used ?? 0,
              included: raw.freeInstanceHours?.included ?? 750,
            },
            buildMinutes: {
              used: raw.buildMinutes?.used ?? 0,
              included: raw.buildMinutes?.included ?? 0,
            },
            includedBandwidth: {
              used: raw.includedBandwidth?.used ?? 0,
              included: raw.includedBandwidth?.included ?? 0,
            },
            customDomains: raw.customDomains
              ? {
                  used: raw.customDomains.used,
                  included: raw.customDomains.included,
                  unlimited: raw.customDomains.unlimited,
                }
              : null,
            planFee: raw.planFee
              ? {
                  plan: raw.planFee.plan,
                  usdPerMonth: raw.planFee.usdPerMonth,
                  chargedFrom: raw.planFee.chargedFrom,
                }
              : null,
            agentModel: raw.agentModel
              ? {
                  monthToDateUsd: raw.agentModel.monthToDateUsd,
                  models: raw.agentModel.models.map((m) => ({
                    model: m.model,
                    costUsd: m.costUsd,
                    inputTokens: m.inputTokens,
                    outputTokens: m.outputTokens,
                    cacheReadTokens: m.cacheReadTokens,
                    cacheWriteTokens: m.cacheWriteTokens,
                    estimatedRequests: m.estimatedRequests,
                    estimatedCostUsd: m.estimatedCostUsd,
                  })),
                }
              : null,
            estimatedCost: raw.estimatedCost
              ? {
                  totalUsd: raw.estimatedCost.totalUsd ?? "0.00",
                  sandboxUsageBilledFrom:
                    raw.estimatedCost.sandboxUsageBilledFrom ?? "",
                  agentSandboxUsageBilledFrom:
                    raw.estimatedCost.agentSandboxUsageBilledFrom ?? "",
                  storageCapacityBilledFrom:
                    raw.estimatedCost.storageCapacityBilledFrom ?? "",
                  resources: (raw.estimatedCost.resources ?? [])
                    .filter(Boolean)
                    .map((r) => ({
                      serviceId: r!.serviceId ?? "",
                      serviceName: r!.serviceName ?? "",
                      deleted: r!.deleted ?? false,
                      resourceKind: r!.resourceKind ?? "service",
                      costUsd: r!.costUsd ?? "0.00",
                      charges: (r!.charges ?? []).filter(Boolean).map((c) => ({
                        kind: c!.kind ?? "",
                        tier: c!.tier ?? "",
                        unit: c!.unit ?? "",
                        rateUsd: c!.rateUsd ?? "0",
                        quantity: c!.quantity ?? "0",
                        included: c!.included ?? "",
                        costUsd: c!.costUsd ?? "0.00",
                        unbilled: c!.unbilled ?? false,
                      })),
                    })),
                }
              : null,
            billing: raw.billing
              ? {
                  currentCost: raw.billing.currentCost
                    ? {
                        amountUsd: raw.billing.currentCost.amountUsd ?? "0.00",
                        creditsAppliedUsd:
                          raw.billing.currentCost.creditsAppliedUsd ?? "0.00",
                        amountDueUsd:
                          raw.billing.currentCost.amountDueUsd ?? "0.00",
                        currency: raw.billing.currentCost.currency ?? "USD",
                        periodStart: raw.billing.currentCost.periodStart ?? "",
                        periodEnd: raw.billing.currentCost.periodEnd ?? "",
                      }
                    : null,
                  invoices: (raw.billing.invoices ?? [])
                    .filter(Boolean)
                    .map((i) => ({
                      id: i!.id ?? "",
                      status: i!.status ?? "",
                      kind: i!.kind ?? "cycle",
                      amountUsd: i!.amountUsd ?? "0.00",
                      creditsAppliedUsd: i!.creditsAppliedUsd ?? "0.00",
                      amountDueUsd: i!.amountDueUsd ?? "0.00",
                      currency: i!.currency ?? "USD",
                      periodStart: i!.periodStart ?? "",
                      periodEnd: i!.periodEnd ?? "",
                      hostedInvoiceUrl: i!.hostedInvoiceUrl ?? null,
                      invoicePdfUrl: i!.invoicePdfUrl ?? null,
                    })),
                  credits: raw.billing.credits
                    ? {
                        availableUsd:
                          raw.billing.credits.availableUsd ?? "0.00",
                        currency: raw.billing.credits.currency ?? "USD",
                        grants: (raw.billing.credits.grants ?? [])
                          .filter(Boolean)
                          .map((g) => ({
                            name: g!.name ?? "",
                            remainingUsd: g!.remainingUsd ?? "0.00",
                            expiresAt: g!.expiresAt ?? "",
                          })),
                      }
                    : null,
                }
              : null,
          }
        : null,
    [raw],
  );

  return { summary, loading: !resolved || loading, error };
}
