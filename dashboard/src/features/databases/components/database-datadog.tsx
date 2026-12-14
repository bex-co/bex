import { useState } from "react";
import { Loader2 } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { DatadogFields } from "@/features/databases/components/datadog-fields";
import { useUpdateDatabaseDatadog } from "@/features/databases/hooks/use-update-database-datadog";
import { DEFAULT_DATADOG_SITE } from "@/features/databases/lib/datadog";
import type { DatabaseDetailView } from "@/features/databases/types";

/**
 * Render's Datadog API key, a field of the Info page's General card
 * (docs/render-artifacts/postgres-dashboard.md): whether the database sends
 * its metrics to a Datadog account, and where. A saved key is never shown;
 * Edit takes a new one (and the site), Remove stops the monitoring. A member
 * who can change the database's settings (can_create) may edit it (w2/130).
 */
export function DatabaseDatadog({
  database,
}: {
  database: DatabaseDetailView;
}) {
  const { t } = useTranslations();
  const { denied, reason } = useCapabilityGate("canCreate");
  const { update, busy } = useUpdateDatabaseDatadog();
  const site = database.datadogSite ?? null;
  const [editing, setEditing] = useState(false);
  const [apiKey, setApiKey] = useState("");
  const [chosenSite, setChosenSite] = useState(site ?? DEFAULT_DATADOG_SITE);

  async function save(input: { apiKey?: string; site?: string }) {
    if (await update(database.id, input)) {
      setEditing(false);
      setApiKey("");
    }
  }

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-4">
        <div className="min-w-0">
          <p className="text-sm font-medium">
            {t("databases.datadogKeyLabel")}
          </p>
          <p className="text-sm text-muted-foreground">
            {site
              ? t("databases.datadogInfoOn", { site })
              : t("databases.datadogInfoOff")}
          </p>
        </div>
        {editing ? null : (
          <PermissionTooltip reason={reason}>
            <Button
              variant="outline"
              size="sm"
              disabled={denied}
              onClick={() => {
                setChosenSite(site ?? DEFAULT_DATADOG_SITE);
                setEditing(true);
              }}
            >
              {t("databases.datadogEdit")}
            </Button>
          </PermissionTooltip>
        )}
      </div>
      {editing ? (
        <div className="space-y-3">
          <DatadogFields
            apiKey={apiKey}
            site={chosenSite}
            onApiKeyChange={setApiKey}
            onSiteChange={setChosenSite}
            keyHint={site ? t("databases.datadogReplaceHint") : undefined}
          />
          <div className="flex flex-wrap justify-end gap-2">
            {site ? (
              <Button
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={() => void save({ apiKey: "" })}
              >
                {t("databases.datadogRemove")}
              </Button>
            ) : null}
            <Button
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={() => {
                setEditing(false);
                setApiKey("");
              }}
            >
              {t("databases.datadogCancel")}
            </Button>
            <Button
              size="sm"
              // A saved database changes its site without a new key; an
              // unmonitored one needs a key to send anything.
              disabled={
                busy || (apiKey === "" && (!site || chosenSite === site))
              }
              onClick={() =>
                void save({
                  ...(apiKey ? { apiKey } : {}),
                  site: chosenSite,
                })
              }
            >
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t("databases.datadogSave")}
            </Button>
          </div>
        </div>
      ) : null}
    </div>
  );
}
