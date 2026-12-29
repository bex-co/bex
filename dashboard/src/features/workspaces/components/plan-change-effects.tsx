import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import type { PlanChangeEffect } from "@/features/workspaces/hooks/use-plan-change-effects";
import { quotedName } from "@/common/lib/utils/shown-name";

/** How many resource names an effect lists inline before folding the rest
 *  into "and N others", matching Render's warning builder (`j([...list], 3)`). */
const MAX_NAMED_ITEMS = 3;

/** Formats a list of affected resource names as Render's warning builder does:
 *  up to three inline, then ", and 1 other" or ", and N others". */
function formatEffectItems(names: readonly string[], t: Translate): string {
  const items = names.map(quotedName);
  if (items.length <= MAX_NAMED_ITEMS) return items.join(", ");
  const head = items.slice(0, MAX_NAMED_ITEMS).join(", ");
  const rest = items.length - MAX_NAMED_ITEMS;
  return t("workspaces.planEffectItemsAndMore", { items: head, count: rest });
}

interface EffectCopy {
  lead: string;
  detail: string;
}

function effectCopy(
  effect: PlanChangeEffect,
  t: Translate,
  customDomainPrice: string,
): EffectCopy | null {
  const from = effect.from ?? 0;
  const to = effect.to ?? 0;
  const count = effect.items.length;
  const list = count > 0 ? formatEffectItems(effect.items, t) : "";

  switch (effect.kind) {
    case "organization_removed":
      return {
        lead: t("workspaces.updatePlanRemovesOrganization"),
        detail: t("workspaces.updatePlanRemovesOrganizationDetail"),
      };
    case "organization_login_enforcement":
      return {
        lead: t("workspaces.planEffectOrgLoginEnforcementLead"),
        detail: t("workspaces.planEffectOrgLoginEnforcementDetail"),
      };
    case "login_enforcement": {
      const names = effect.items.map((item) =>
        item === "google"
          ? t("workspaces.planEffectLoginEnforcementGoogleLogin")
          : t("workspaces.planEffectLoginEnforcementTwoFactor"),
      );
      return {
        lead: t("workspaces.planEffectLoginEnforcementLead"),
        detail: t("workspaces.planEffectLoginEnforcementDetail", {
          list: formatEffectItems(names, t),
        }),
      };
    }
    case "pitr_retention":
      return {
        lead: t("workspaces.planEffectPitrRetentionLead", { from, to }),
        detail:
          count > 0
            ? t("workspaces.planEffectPitrRetentionAffectedDetail", {
                count,
                list,
              })
            : t("workspaces.planEffectPitrRetentionDetail", { to }),
      };
    case "logs_metrics_retention":
      return {
        lead: t("workspaces.planEffectLogsMetricsRetentionLead", { from, to }),
        detail: t("workspaces.planEffectLogsMetricsRetentionDetail", { to }),
      };
    case "kept_builds":
      return {
        lead: t("workspaces.planEffectKeptBuildsLead", { from, to }),
        detail: t("workspaces.planEffectKeptBuildsDetail", { to }),
      };
    case "autoscaling":
      return count > 0
        ? {
            lead: t("workspaces.planEffectAutoscalingActiveLead"),
            detail: t("workspaces.planEffectAutoscalingActiveDetail", {
              count,
              list,
            }),
          }
        : {
            lead: t("workspaces.planEffectAutoscalingUnavailableLead"),
            detail: t("workspaces.planEffectAutoscalingUnavailableDetail"),
          };
    case "webhooks":
      if (to === 0) {
        return count > 0
          ? {
              lead: t("workspaces.planEffectWebhooksExistingLead"),
              detail: t("workspaces.planEffectWebhooksExistingDetail", {
                list,
              }),
            }
          : {
              lead: t("workspaces.planEffectWebhooksUnavailableLead"),
              detail: t("workspaces.planEffectWebhooksUnavailableDetail"),
            };
      }
      return {
        lead: t("workspaces.planEffectWebhooksLimitLead", { from, to }),
        detail:
          count > 0
            ? t("workspaces.planEffectWebhooksLimitExistingDetail", {
                list,
                to,
              })
            : t(
                to === 1
                  ? "workspaces.planEffectWebhooksLimitOneDetail"
                  : "workspaces.planEffectWebhooksLimitManyDetail",
                { to },
              ),
      };
    case "request_logs_and_metrics":
      return {
        lead: t("workspaces.planEffectRequestLogsLead"),
        detail: t("workspaces.planEffectRequestLogsDetail"),
      };
    case "audit_logs":
      return {
        lead: t("workspaces.planEffectAuditLogsLead"),
        detail: t("workspaces.planEffectAuditLogsDetail"),
      };
    case "managed_oidc":
      return {
        lead: t("workspaces.planEffectManagedOidcLead"),
        detail: t("workspaces.planEffectManagedOidcDetail", { count, list }),
      };
    case "billing_email_reset":
      return {
        lead: t("workspaces.planEffectBillingEmailLead"),
        detail: t("workspaces.planEffectBillingEmailDetail"),
      };
    case "custom_domains_metered":
      return {
        lead: t("workspaces.planEffectCustomDomainsLead", { to }),
        detail:
          count > 0
            ? t("workspaces.planEffectCustomDomainsWorkspacesDetail", {
                count,
                list,
                to,
                price: customDomainPrice,
              })
            : t("workspaces.planEffectCustomDomainsDetail", {
                from,
                to,
                price: customDomainPrice,
              }),
      };
    case "agent_idle_timeout":
      return {
        lead: t("workspaces.planEffectAgentIdleTimeoutLead"),
        detail: t("workspaces.planEffectAgentIdleTimeoutDetail"),
      };
    default:
      return null;
  }
}

/**
 * The downgrade confirmation's list of effects (w3/165), matching Render's
 * Confirm downgrade section: "To initiate the changes to your plan, including:"
 * over a bulleted list where each item opens with a bold lead followed by a
 * sentence, driven by bex-api's `workspacePlanChangeEffects`.
 */
export function PlanChangeEffects({
  effects,
  customDomainPrice,
}: {
  effects: readonly PlanChangeEffect[];
  /** The metered extra-domain price from bex-api's plan catalog, formatted
   *  ("$0.175"); empty while the catalog is unknown. */
  customDomainPrice: string;
}) {
  const { t } = useTranslations();
  const rows = effects
    .map((effect) => ({
      kind: effect.kind,
      copy: effectCopy(effect, t, customDomainPrice),
    }))
    .filter(
      (row): row is { kind: string; copy: EffectCopy } => row.copy !== null,
    );
  if (rows.length === 0) return null;
  return (
    <div className="space-y-2 text-sm" data-testid="plan-change-effects">
      <p>{t("workspaces.updatePlanConfirmChangesIncluding")}</p>
      <ul className="list-disc space-y-1 pl-5">
        {rows.map(({ kind, copy }) => (
          <li key={kind}>
            <span className="font-semibold">{copy.lead}</span> {copy.detail}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** Pending placeholder for the downgrade effects list, preserving its lead-in
 *  and bullet geometry while bex-api answers. */
export function PlanChangeEffectsSkeleton({ rows = 4 }: { rows?: number }) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2 text-sm">
      <p className="relative">
        <ReservedText>
          {t("workspaces.updatePlanConfirmChangesIncluding")}
        </ReservedText>
      </p>
      <ul className="list-disc space-y-1.5 pl-5">
        {Array.from({ length: rows }, (_, i) => (
          <li key={i}>
            <Skeleton className="h-4 w-full max-w-xl" />
          </li>
        ))}
      </ul>
    </div>
  );
}
