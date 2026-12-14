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
import { DATADOG_SITES } from "@/features/databases/lib/datadog";

/**
 * Render's Datadog API key and site, as one pair of inputs: the Info page's
 * editor and Customize recovery share it. The key is write-only (a password
 * input, never filled from a read), and the site is one of Datadog's.
 */
export function DatadogFields({
  apiKey,
  site,
  onApiKeyChange,
  onSiteChange,
  keyHint,
}: {
  apiKey: string;
  site: string;
  onApiKeyChange: (value: string) => void;
  onSiteChange: (value: string) => void;
  keyHint?: string;
}) {
  const { t } = useTranslations();
  const keyId = useId();
  const siteId = useId();
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="space-y-2">
        <Label htmlFor={keyId}>{t("databases.datadogKeyLabel")}</Label>
        <Input
          id={keyId}
          type="password"
          value={apiKey}
          autoComplete="off"
          placeholder={t("databases.datadogKeyPlaceholder")}
          onChange={(event) => onApiKeyChange(event.target.value)}
        />
        {keyHint ? (
          <p className="text-sm text-muted-foreground">{keyHint}</p>
        ) : null}
      </div>
      <div className="space-y-2">
        <Label htmlFor={siteId}>{t("databases.datadogSiteLabel")}</Label>
        <Select value={site} onValueChange={onSiteChange}>
          <SelectTrigger id={siteId} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {DATADOG_SITES.map((code) => (
              <SelectItem key={code} value={code}>
                {code}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </div>
  );
}
