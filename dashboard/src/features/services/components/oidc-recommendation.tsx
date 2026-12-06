import { KeyRound, X } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { conjunctionList } from "@/common/lib/format/language";
import { cn } from "@/common/lib/utils/utils";
import { useOidcDismissals } from "@/features/services/hooks/use-oidc-recommendation";
import type { OidcProvider } from "@/features/services/lib/oidc-recommendation";

/**
 * bex's Managed OIDC setup page (w1/m701 t006), one section per provider at
 * Render's anchors (`#aws-setup`, `#gcp-setup`, `#anthropic-setup`,
 * `#openai-setup`). Render's banner links render.com/docs/oidc.
 */
export const OIDC_DOCS_URL = "https://bex.co/docs/platform/oidc";

/** Render's names and setup anchors (`Tn`). */
const PROVIDERS: Record<OidcProvider, { name: string; anchor: string }> = {
  openai: { name: "OpenAI", anchor: "openai-setup" },
  anthropic: { name: "Anthropic", anchor: "anthropic-setup" },
  aws: { name: "AWS", anchor: "aws-setup" },
  gcp: { name: "Google Cloud", anchor: "gcp-setup" },
};

/**
 * Render's OIDC recommendation (`kn`, w1/m701): under an Environment card
 * whose rows hold long-lived provider credentials, "Use OIDC for more secure
 * authentication", with a setup link per provider. Dismissing it hides it for
 * those providers in this browser, in every tab, until a provider not yet
 * dismissed is found; it then lists every provider found again, as Render's
 * does. It only points the way: it never changes, copies or moves a variable,
 * and it sends nothing anywhere.
 */
export function OidcRecommendation({
  providers,
  className,
}: {
  /** The providers found in the card that bex may recommend, in order. */
  providers: readonly OidcProvider[];
  /** Placement where it sits in something other than a card's list. */
  className?: string;
}) {
  const { t, i18n } = useTranslations();
  const { dismissed, dismiss } = useOidcDismissals();
  const shown = providers.some((provider) => !dismissed.includes(provider))
    ? providers
    : [];
  if (shown.length === 0) return null;
  const names = conjunctionList(i18n.language).format(
    shown.map((provider) => PROVIDERS[provider].name),
  );
  // "API keys" only when every provider found sells API keys, as Render's.
  const apiKeys = shown.every(
    (provider) => provider === "openai" || provider === "anthropic",
  );
  return (
    <div
      role="status"
      className={cn(
        "mt-6 flex items-start gap-3 rounded-lg border border-sky-500/40 bg-sky-500/10 px-4 py-3 text-sm",
        className,
      )}
    >
      <KeyRound
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-sky-600 dark:text-sky-400"
      />
      <div className="min-w-0 flex-1 space-y-1">
        <p className="font-medium">{t("services.oidcRecommendationTitle")}</p>
        <p className="max-md:text-base">
          {t(
            apiKeys
              ? "services.oidcRecommendationBodyApiKeys"
              : "services.oidcRecommendationBodyKeys",
            { providers: names },
          )}
        </p>
        <p className="flex flex-wrap gap-x-4 gap-y-1 pt-1">
          {shown.map((provider) => (
            <a
              key={provider}
              href={`${OIDC_DOCS_URL}#${PROVIDERS[provider].anchor}`}
              target="_blank"
              rel="noreferrer"
              className="font-medium underline underline-offset-2 max-md:text-base"
            >
              {shown.length === 1
                ? t("services.oidcRecommendationSetUp")
                : t("services.oidcRecommendationSetUpProvider", {
                    provider: PROVIDERS[provider].name,
                  })}
            </a>
          ))}
        </p>
      </div>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        className="-my-1 -mr-2 size-8 shrink-0"
        aria-label={t("services.oidcRecommendationDismiss")}
        onClick={() => dismiss(shown)}
      >
        <X aria-hidden="true" />
      </Button>
    </div>
  );
}
