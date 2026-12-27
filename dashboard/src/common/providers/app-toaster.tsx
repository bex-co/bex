import { useEffect } from "react";
import { toast, useSonner } from "sonner";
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
      <ReplayEarlyToasts />
      <SettleOutcomeUnknown />
    </>
  );
}

/**
 * Shows toasts raised before the `<Toaster />` subscribed (e.g. during
 * hydration or before mount).
 *
 * sonner delivers a toast only to Toasters subscribed when it is raised and
 * never replays its store into one that subscribes later (w4/158). This renders
 * after `<Toaster />`, so its mount effect runs after the Toaster's own
 * subscribe effect and re-publishes each still-active toast in place by id.
 * The sonner behavior it relies on is pinned by app-toaster.test.tsx.
 */
function ReplayEarlyToasts() {
  useEffect(() => {
    for (const early of toast.getToasts()) {
      if ("dismiss" in early && early.dismiss) continue;
      const { title, ...rest } = early as Parameters<
        typeof toast.message
      >[1] & {
        title?: Parameters<typeof toast.message>[0];
      };
      toast.message(title ?? "", rest);
    }
  }, []);
  return null;
}

/** "Couldn't confirm this change" stays until dismissed or answered. */
function SettleOutcomeUnknown() {
  const { toasts } = useSonner();
  useEffect(() => settleOutcomeUnknown(toasts), [toasts]);
  return null;
}
