import { ACCOUNT_API_KEYS_HASH } from "@/common/lib/account-settings-anchors";
import type { ApiKeyView } from "@/features/api-keys/types";
import { AlertTriangle, KeyRound, ShieldAlert } from "lucide-react";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
  CardContent,
} from "@/common/components/ui/card";
import { PanelCenteredState } from "@/common/components/panel-states";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { useTranslations } from "@/common/hooks/use-translations";
import { useApiKeys } from "@/features/api-keys/hooks/use-api-keys";
import { useRevokeApiKey } from "@/features/api-keys/hooks/use-revoke-api-key";
import { ApiKeyRow } from "@/features/api-keys/components/api-key-row";
import { CreateApiKeyDialog } from "@/features/api-keys/components/create-api-key-dialog";
import { ApiKeysTableFrame } from "@/features/api-keys/components/api-keys-panel-skeleton";
import { ApiKeysTable } from "@/features/api-keys/components/api-keys-table";

/**
 * Settings → API Keys (w4/m8): lists the caller's bex-minted machine
 * credentials and lets them mint or revoke them — the m3 lifecycle's
 * human-facing surface, so handing an agent a credential no longer requires
 * `curl`. Every member role mints keys here and sees only the keys they
 * created, as on Render's Account Settings (w9/m514, w9/137).
 */
export function ApiKeysPanel({
  openCreateFromLink,
  onDismissCreateLink,
}: {
  openCreateFromLink?: boolean;
  onDismissCreateLink?: () => void;
}) {
  const { t } = useTranslations();
  const { keys, loading, error, stale, refetch } = useApiKeys();
  const { revoke, revoking } = useRevokeApiKey();

  const forbidden = isForbiddenError(error);
  const initialLoading = loading && keys.length === 0;

  async function handleRevoke({ id, name, workspaceId }: ApiKeyView) {
    const ok = await revoke(id, name, workspaceId);
    if (ok) await refetch();
    return ok;
  }

  // `#api-keys` is Render's anchor for this card, where search's API Keys
  // shortcut lands (w4/711).
  return (
    <Card
      id={ACCOUNT_API_KEYS_HASH}
      className={SECTION_NAVIGATION_TARGET_CLASS}
    >
      <CardHeader>
        <CardTitle as="h3">{t("apiKeys.title")}</CardTitle>
        <CardDescription>
          {t("apiKeys.description")}{" "}
          <a
            className="underline underline-offset-4 hover:text-foreground"
            href="https://bex.co/docs/cli"
            target="_blank"
            rel="noreferrer"
          >
            {t("apiKeys.cliGuide")}
          </a>
        </CardDescription>
        <CardAction>
          <CreateApiKeyDialog
            onCreated={() => void refetch()}
            openFromLink={openCreateFromLink}
            onDismissLink={onDismissCreateLink}
          />
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-4">
        {stale ? <RefreshErrorNotice className="mb-4" /> : null}
        {error && !stale ? (
          <PanelCenteredState
            icon={forbidden ? <ShieldAlert /> : <AlertTriangle />}
            title={t(
              forbidden ? "apiKeys.forbiddenTitle" : "apiKeys.errorTitle",
            )}
            body={t(forbidden ? "apiKeys.forbiddenBody" : "apiKeys.errorBody")}
          />
        ) : initialLoading ? (
          <ApiKeysTableFrame />
        ) : keys.length === 0 ? (
          <PanelCenteredState
            icon={<KeyRound />}
            title={t("apiKeys.emptyTitle")}
            body={t("apiKeys.emptyBody")}
          />
        ) : (
          <ApiKeysTable>
            {keys.map((entry) => (
              <ApiKeyRow
                key={entry.id}
                entry={entry}
                onRevoke={handleRevoke}
                revoking={revoking === entry.id}
              />
            ))}
          </ApiKeysTable>
        )}
      </CardContent>
    </Card>
  );
}
