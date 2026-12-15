import { useId } from "react";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  DATADOG_SITES,
  DEFAULT_DATADOG_SITE,
} from "@/features/databases/lib/datadog";

/**
 * Render's Datadog Region options: each site titled by its id, the first
 * "US1 (default)", and EU1 as Render's list titles it, "EU" (w6/m1098).
 */
export function DatadogSiteItems() {
  const { t } = useTranslations();
  return DATADOG_SITES.map((site) => (
    <SelectItem key={site} value={site}>
      {site === DEFAULT_DATADOG_SITE
        ? t("databases.datadogSiteDefault", { site })
        : site === "EU1"
          ? "EU"
          : site}
    </SelectItem>
  ));
}

/**
 * Render's "Datadog API Key" and "Datadog Region", one over the other, as its
 * Add Datadog API Key dialog and its recovery form lay them out: Customize
 * Recovery and the dialog share them (w6/m1098). The key is a plain text
 * field, as Render's is, and is never filled from a read.
 */
export function DatadogFields({
  apiKey,
  site,
  onApiKeyChange,
  onSiteChange,
  keyHint,
  siteHint,
  keyError,
}: {
  apiKey: string;
  site: string;
  onApiKeyChange: (value: string) => void;
  onSiteChange: (value: string) => void;
  keyHint?: string;
  siteHint?: string;
  keyError?: string;
}) {
  const { t } = useTranslations();
  const keyId = useId();
  const keyNoteId = useId();
  const siteId = useId();
  const siteNoteId = useId();
  const keyNote = keyError ?? keyHint;
  return (
    <div className="space-y-4">
      <div className="space-y-2">
        <Label htmlFor={keyId}>{t("databases.datadogKeyLabel")}</Label>
        <Input
          id={keyId}
          value={apiKey}
          autoComplete="off"
          spellCheck={false}
          aria-invalid={keyError ? true : undefined}
          aria-describedby={keyNote ? keyNoteId : undefined}
          onChange={(event) => onApiKeyChange(event.target.value)}
        />
        {keyNote ? (
          <p
            id={keyNoteId}
            role={keyError ? "alert" : undefined}
            className={
              keyError
                ? "text-sm text-destructive"
                : "text-sm text-muted-foreground"
            }
          >
            {keyNote}
          </p>
        ) : null}
      </div>
      <div className="space-y-2">
        <Label htmlFor={siteId}>{t("databases.datadogSiteLabel")}</Label>
        <Select value={site} onValueChange={onSiteChange}>
          <SelectTrigger
            id={siteId}
            className="w-full"
            aria-describedby={siteHint ? siteNoteId : undefined}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <DatadogSiteItems />
          </SelectContent>
        </Select>
        {siteHint ? (
          <p id={siteNoteId} className="text-sm text-muted-foreground">
            {siteHint}
          </p>
        ) : null}
      </div>
    </div>
  );
}
