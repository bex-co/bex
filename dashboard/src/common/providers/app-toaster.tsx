import { useEffect } from "react";
import { useSonner } from "sonner";
import { Toaster } from "@/common/components/ui/sonner";
import { useTranslations } from "@/common/hooks/use-translations";
import { settleOutcomeUnknown } from "@/common/lib/outcome-unknown-toast";

/**
 * The app-wide sonner `<Toaster />` without `react-intl` or `@ory/elements-react`
 * (w36/m1146 t001). Ory settings flow toasts (`OryToast`) provide their own
 * fallback `<IntlProvider>`, so non-Ory pages never download `OryLocales`.
 */
export function AppToaster() {
  const { t } = useTranslations();
  return (
    <>
      {/* sonner's names default to English (w21/017). */}
      <Toaster
        containerAriaLabel={t("common.navNotifications")}
        toastOptions={{ closeButtonAriaLabel: t("common.close") }}
      />
      <SettleOutcomeUnknown />
    </>
  );
}

/** "Couldn't confirm this change" stays until dismissed or answered. */
function SettleOutcomeUnknown() {
  const { toasts } = useSonner();
  useEffect(() => settleOutcomeUnknown(toasts), [toasts]);
  return null;
}
