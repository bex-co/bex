import { useState } from "react";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";

/**
 * Whether the member may read one group's values, and why not: the role's
 * reason, or else the group's own. `blockedReason` is what envGroupActions
 * says of the group's `view_env_vars` (`useAdminOnlyActions`), which covers a
 * protected environment's Admin rule. `settledReason` is the reason without
 * the moments it is being checked again, for a sentence that stays on the
 * page; it belongs to one group, so the caller is keyed by group.
 */
export function useEnvGroupValuesAccess(blockedReason: string | undefined): {
  denied: boolean;
  reason: string | undefined;
  settledReason: string | undefined;
} {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const denied = !capabilities.canViewSensitive || blockedReason != null;
  const roleReasonKey = capabilities.reasonKey("can_view_sensitive");
  const reason = roleReasonKey ? t(roleReasonKey) : blockedReason;
  const checking =
    denied && (reason == null || reason === t("capabilities.actionChecking"));
  const [kept, setKept] = useState<string>();
  const settledReason = checking ? kept : reason;
  if (settledReason !== kept) setKept(settledReason);
  return { denied, reason, settledReason };
}
