import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";

/**
 * Whether the caller's role is known to lack `can_create`, which every
 * service and datastore setting needs (docs/ADR024-members.md § No settings),
 * and its reason. Only a confirmed denial counts: while the role is still
 * checked, the page draws its rows held, as before (w1/m1200).
 */
export function useSettingsDenied(): { denied: boolean; reason?: string } {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  if (!capabilities.denied("can_create")) return { denied: false };
  const reasonKey = capabilities.reasonKey("can_create");
  return {
    denied: true,
    reason: t(reasonKey ?? "capabilities.reasonCanCreate"),
  };
}
