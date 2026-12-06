import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import { createLocalSetting } from "@/features/logs/lib/local-setting";
import { ManagedOidcRecommendedProvidersDocument } from "@/graphql/definitions";
import {
  isOidcProvider,
  type OidcProvider,
} from "@/features/services/lib/oidc-recommendation";

/**
 * The providers bex may recommend Managed OIDC for (w1/m701): none on an
 * install without the issuer, and only those whose delivery passed live.
 * Asked once per editor or linked-groups card (w1/212), whatever they hold,
 * so the request says nothing about them; a failed read recommends nothing.
 * `loading` holds the cards in their frame until it answers, so the banner
 * never pushes the page down after the rows have drawn. It rides the same
 * batched request as the cards' own reads.
 */
export function useOidcRecommendedProviders(skip: boolean): {
  providers: readonly OidcProvider[];
  loading: boolean;
} {
  const { data, loading } = useQuery(ManagedOidcRecommendedProvidersDocument, {
    skip,
    errorPolicy: "all",
  });
  const list = data?.managedOidcRecommendedProviders;
  const providers = useMemo(() => (list ?? []).filter(isOidcProvider), [list]);
  return { providers, loading: !skip && loading && data === undefined };
}

/**
 * Where a browser keeps the providers whose recommendation was dismissed, as
 * Render keeps them under `render-oidc-recommendation-dismissed`: a JSON list
 * of provider ids, for every service and group in this browser, heard by
 * every tab. Blocked storage keeps a dismissal for the page's life.
 */
export const OIDC_DISMISSED_KEY = "bex-oidc-recommendation-dismissed";

const dismissedSetting = createLocalSetting<string>(
  OIDC_DISMISSED_KEY,
  "",
  (raw) => raw ?? "",
);

/** The stored list's providers; anything else stored there reads as none. */
function parseDismissed(raw: string): OidcProvider[] {
  if (!raw) return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    return Array.isArray(parsed) ? parsed.filter(isOidcProvider) : [];
  } catch {
    return [];
  }
}

function dismiss(providers: readonly OidcProvider[]) {
  dismissedSetting.write(
    JSON.stringify([
      ...new Set([...parseDismissed(dismissedSetting.read()), ...providers]),
    ]),
  );
}

/**
 * The dismissed providers and the way to dismiss more. The server render and
 * the hydrating one read none dismissed; the browser's list follows at once.
 */
export function useOidcDismissals(): {
  dismissed: readonly OidcProvider[];
  dismiss: (providers: readonly OidcProvider[]) => void;
} {
  const raw = dismissedSetting.useValue();
  const dismissed = useMemo(() => parseDismissed(raw), [raw]);
  return { dismissed, dismiss };
}
