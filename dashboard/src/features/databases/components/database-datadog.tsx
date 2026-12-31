import { useId, useState, type FormEvent } from "react";
import { ExternalLink, Loader2, TriangleAlert } from "lucide-react";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Switch } from "@/common/components/ui/switch";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatches } from "@/common/lib/sudo-command";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { DatadogFields } from "@/features/databases/components/datadog-fields";
import {
  useUpdateDatabaseDatadog,
  type UseUpdateDatabaseDatadogResult,
} from "@/features/databases/hooks/use-update-database-datadog";
import {
  DATADOG_API_KEY_MAX_LENGTH,
  DATADOG_DOCS_URL,
  DEFAULT_DATADOG_SITE,
  datadogErrorHref,
} from "@/features/databases/lib/datadog";
import type { DatabaseDetailView } from "@/features/databases/types";
import { failureTitle } from "@/common/lib/graphql-error";

/** The phrase Render's removal asks for. */
const REMOVE_DATADOG_KEY_PHRASE = "sudo delete datadog key";

/**
 * Render's Info › General › Datadog API Key (w6/m1098): a switch reading
 * Configured or Not configured from `hasDatadogAPIKey`, between the read
 * replicas and Connection Pool, as Render's General lists Storage
 * Autoscaling, Datadog API Key and then Connection Pool. Turning it on opens
 * Render's Add Datadog API Key dialog; turning it off asks for
 * `sudo delete datadog key`, as Render's does. Render shows the row on a
 * primary only; bex has no read replica page, so every page that has it is a
 * primary's. A member who can change the database's settings (can_create)
 * may turn it either way, as Render's `updatePermission` gates it.
 */
export function DatabaseDatadogField({
  database,
  onChanged,
}: {
  database: Pick<DatabaseDetailView, "id" | "hasDatadogAPIKey">;
  /** Called after a key is added or removed, to re-read the page. */
  onChanged: () => void;
}) {
  const { t } = useTranslations();
  const { denied, reason } = useCapabilityGate("canCreate");
  const datadog = useUpdateDatabaseDatadog();
  const configured = database.hasDatadogAPIKey === true;
  const [dialog, setDialog] = useState<"add" | "remove" | null>(null);
  const [phrase, setPhrase] = useState("");
  const labelId = useId();
  const stateId = useId();

  function closeRemove() {
    setDialog(null);
    setPhrase("");
  }

  return (
    <>
      <div className="mt-4 flex items-center justify-between gap-4 border-t pt-4">
        <span id={labelId} className="text-sm font-medium">
          {t("databases.datadogKeyLabel")}
        </span>
        <div className="flex shrink-0 items-center gap-2">
          <PermissionTooltip reason={reason}>
            <Switch
              aria-labelledby={labelId}
              aria-describedby={stateId}
              checked={configured}
              disabled={denied || datadog.busy}
              onCheckedChange={() => setDialog(configured ? "remove" : "add")}
            />
          </PermissionTooltip>
          <span id={stateId} className="text-sm text-muted-foreground">
            {t(
              configured
                ? "databases.datadogConfigured"
                : "databases.datadogNotConfigured",
            )}
          </span>
        </div>
      </div>
      <AddDatadogAPIKeyDialog
        databaseId={database.id}
        open={dialog === "add"}
        onClose={() => setDialog(null)}
        onAdded={onChanged}
        datadog={datadog}
      />
      <ConfirmDialog
        open={dialog === "remove"}
        onOpenChange={(open) => {
          if (!open && !datadog.busy) closeRemove();
        }}
        title={t("databases.datadogRemoveTitle")}
        description={withNodes(
          {
            restart: (
              <strong className="font-semibold text-foreground">
                {t("databases.datadogRemoveRestart")}
              </strong>
            ),
          },
          (values) => t("databases.datadogRemoveBody", values),
        )}
        confirmLabel={
          <>
            {datadog.busy ? <Loader2 className="animate-spin" /> : null}
            {t("databases.datadogRemoveTitle")}
          </>
        }
        confirmDisabled={!sudoCommandMatches(phrase, REMOVE_DATADOG_KEY_PHRASE)}
        pending={datadog.busy}
        closeOnConfirm={false}
        onConfirm={() =>
          void datadog.remove(database.id).then((removed) => {
            if (!removed) return;
            closeRemove();
            onChanged();
          })
        }
      >
        <SudoCommandField
          id="datadog-remove-confirm"
          promptKey="databases.deleteConfirmPrompt"
          phrase={REMOVE_DATADOG_KEY_PHRASE}
          value={phrase}
          onValueChange={setPhrase}
          hideLabel
        />
      </ConfirmDialog>
    </>
  );
}

/**
 * Render's Add Datadog API Key: its text and Read the docs, a required key of
 * at most 100 characters, the region (US1 by default), the restart warning,
 * Cancel and Enable Datadog. A refusal stays in the dialog, linked as
 * Render's is: to Datadog's authentication docs for an invalid key, else to
 * the docs, which are bex's (`datadogErrorHref`).
 */
function AddDatadogAPIKeyDialog({
  databaseId,
  open,
  onClose,
  onAdded,
  datadog,
}: {
  databaseId: string;
  open: boolean;
  onClose: () => void;
  onAdded: () => void;
  datadog: UseUpdateDatabaseDatadogResult;
}) {
  const { t } = useTranslations();
  const [apiKey, setApiKey] = useState("");
  const [site, setSite] = useState<string>(DEFAULT_DATADOG_SITE);
  const [keyError, setKeyError] = useState<string | undefined>();
  const [refusal, setRefusal] = useState<string | null>(null);

  function close() {
    setApiKey("");
    setSite(DEFAULT_DATADOG_SITE);
    setKeyError(undefined);
    setRefusal(null);
    onClose();
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    // Checked on submit, as Render's form checks it.
    const key = apiKey.trim();
    const problem =
      key === ""
        ? t("databases.datadogKeyRequired")
        : key.length > DATADOG_API_KEY_MAX_LENGTH
          ? t("databases.datadogKeyTooLong", {
              max: DATADOG_API_KEY_MAX_LENGTH,
            })
          : undefined;
    setKeyError(problem);
    if (problem) return;
    const refused = await datadog.add(databaseId, key, site);
    setRefusal(refused);
    if (refused != null) return;
    close();
    onAdded();
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next && !datadog.busy) close();
      }}
    >
      <DialogContent>
        <form noValidate onSubmit={(event) => void submit(event)}>
          <DialogHeader>
            <DialogTitle>{t("databases.datadogAddTitle")}</DialogTitle>
            <DialogDescription>
              {t("databases.datadogAddBody")}{" "}
              <a
                href={DATADOG_DOCS_URL}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 font-medium text-foreground underline underline-offset-2"
              >
                {t("databases.datadogReadDocs")}
                <ExternalLink aria-hidden="true" className="size-3.5" />
              </a>
            </DialogDescription>
          </DialogHeader>
          <div className="mt-6 space-y-6">
            <DatadogFields
              apiKey={apiKey}
              site={site}
              onApiKeyChange={setApiKey}
              onSiteChange={setSite}
              keyError={keyError}
            />
            {refusal ? (
              <Alert variant="destructive">
                <AlertTitle>
                  {failureTitle(t("databases.datadogAddErrorTitle"), refusal)}
                </AlertTitle>
                <AlertDescription>
                  <a
                    href={datadogErrorHref(refusal)}
                    target="_blank"
                    rel="noreferrer"
                    className="break-words underline underline-offset-2"
                  >
                    {refusal}
                  </a>
                </AlertDescription>
              </Alert>
            ) : null}
            <div className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm">
              <TriangleAlert
                aria-hidden="true"
                className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
              />
              <p>{t("databases.datadogAddWarning")}</p>
            </div>
          </div>
          <DialogFooter className="mt-6">
            <Button
              type="button"
              variant="outline"
              disabled={datadog.busy}
              onClick={close}
            >
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={datadog.busy}>
              {datadog.busy ? <Loader2 className="animate-spin" /> : null}
              {t("databases.datadogAddSubmit")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
