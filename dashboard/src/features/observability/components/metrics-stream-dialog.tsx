import { Fragment, useState } from "react";
import { Loader2 } from "lucide-react";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  METRICS_PROVIDERS,
  metricsUrlError,
  normalizeMetricsUrl,
  providerSpec,
  type MetricsProvider,
  type ProviderSpec,
} from "@/features/observability/lib/metrics-providers";
import {
  STORED_TOKEN_HELP,
  storedTokenFate,
} from "@/features/observability/lib/stored-token";
import type { MetricsStreamView } from "@/features/observability/hooks/use-metrics-stream";

/**
 * Render's Add Metrics Stream and Edit Metrics Stream dialog
 * (docs/render-artifacts/observability-page.md): a provider, then its two
 * fields. The token is write-only. An edit keeps the provider and opens with
 * the token blank, which keeps a stored one while the URL stays the same;
 * bex-api removes it when the URL changes, so the dialog says which it will be.
 */
export function MetricsStreamDialog({
  current,
  busy,
  onSave,
  onClose,
}: {
  /** The stream being edited; absent for a new one. */
  current: MetricsStreamView | null;
  busy: boolean;
  /** Resolves null once saved, else the reason, shown in the dialog. */
  onSave: (write: {
    provider: MetricsProvider;
    url: string;
    token: string;
  }) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const editing = current !== null;
  const [provider, setProvider] = useState<MetricsProvider | "">(
    (current && providerSpec(current.provider)?.value) || "",
  );
  const [url, setUrl] = useState(current?.url ?? "");
  const [token, setToken] = useState("");
  const [touched, setTouched] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const spec: ProviderSpec | undefined = provider
    ? providerSpec(provider)
    : undefined;
  const urlReason =
    spec && provider
      ? metricsUrlError(provider, url)
      : "observability.metricsRequired";
  const shownUrlReason = touched || url !== "" ? urlReason : null;
  const tokenBlank = token.trim() === "";
  const tokenMissing = !editing && tokenBlank;
  const sameUrl =
    provider !== "" && normalizeMetricsUrl(provider, url) === current?.url;
  const unchanged = tokenBlank && sameUrl;
  const tokenFate = storedTokenFate({
    hasToken: current?.hasToken ?? false,
    sameEndpoint: sameUrl,
    token,
  });
  const canSave =
    spec !== undefined && urlReason === null && !tokenMissing && !unchanged;

  function pickProvider(next: string) {
    // Changing the provider clears both fields, as Render's dialog does.
    setProvider(next as MetricsProvider);
    setUrl("");
    setToken("");
    setTouched(false);
  }

  async function submit() {
    setTouched(true);
    if (!canSave || busy || !spec || provider === "") return;
    setError(null);
    const reason = await onSave({
      provider,
      url: normalizeMetricsUrl(provider, url),
      token,
    });
    if (reason === null) onClose();
    else setError(reason);
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {editing
              ? t("observability.metricsEditTitle", {
                  provider: spec?.name ?? "",
                })
              : t("observability.metricsAddTitle")}
          </DialogTitle>
          <DialogDescription>
            {t("observability.metricsDialogDescription")}
          </DialogDescription>
        </DialogHeader>
        <DialogForm onSubmit={() => void submit()}>
          <div className="space-y-4">
            {editing ? null : (
              <div className="flex flex-col gap-2">
                <Label htmlFor="metrics-provider">
                  {t("observability.metricsProvider")}
                </Label>
                <Select value={provider} onValueChange={pickProvider}>
                  <SelectTrigger id="metrics-provider" className="w-full">
                    <SelectValue
                      placeholder={t(
                        "observability.metricsProviderPlaceholder",
                      )}
                    />
                  </SelectTrigger>
                  <SelectContent>
                    {METRICS_PROVIDERS.map((p) => (
                      <Fragment key={p.value}>
                        {p.value === "CUSTOM" ? <SelectSeparator /> : null}
                        <SelectItem value={p.value}>{p.name}</SelectItem>
                      </Fragment>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}
            {spec ? (
              <>
                <div className="space-y-2">
                  <Label htmlFor="metrics-url">{spec.url.label}</Label>
                  {spec.url.options ? (
                    <Select value={url} onValueChange={setUrl}>
                      <SelectTrigger
                        id="metrics-url"
                        aria-invalid={shownUrlReason !== null}
                        aria-describedby={
                          shownUrlReason ? "metrics-url-error" : undefined
                        }
                        className="w-full"
                      >
                        <SelectValue
                          placeholder={t("observability.metricsSelect")}
                        />
                      </SelectTrigger>
                      <SelectContent>
                        {spec.url.options.map((o) => (
                          <SelectItem key={o.url} value={o.url}>
                            {o.label}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  ) : (
                    <Input
                      id="metrics-url"
                      value={url}
                      onChange={(e) => setUrl(e.target.value)}
                      placeholder={spec.url.placeholder}
                      autoComplete="off"
                      spellCheck={false}
                      aria-invalid={shownUrlReason !== null}
                      aria-describedby={
                        shownUrlReason ? "metrics-url-error" : undefined
                      }
                      className="font-mono text-sm"
                    />
                  )}
                  {shownUrlReason ? (
                    <p
                      id="metrics-url-error"
                      role="alert"
                      className="text-destructive text-xs"
                    >
                      {t(shownUrlReason)}
                    </p>
                  ) : null}
                  <p className="text-muted-foreground text-xs">
                    {spec.url.help}
                  </p>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="metrics-token">{spec.token.label}</Label>
                  <Input
                    id="metrics-token"
                    type="password"
                    value={token}
                    onChange={(e) => setToken(e.target.value)}
                    placeholder={
                      tokenFate === "kept"
                        ? t("observability.fieldTokenStoredPlaceholder")
                        : spec.token.placeholder
                    }
                    autoComplete="new-password"
                    spellCheck={false}
                    aria-invalid={touched && tokenMissing}
                    aria-describedby={
                      touched && tokenMissing
                        ? "metrics-token-error"
                        : undefined
                    }
                    className="font-mono text-sm"
                  />
                  {touched && tokenMissing ? (
                    <p
                      id="metrics-token-error"
                      role="alert"
                      className="text-destructive text-xs"
                    >
                      {t("observability.metricsRequired")}
                    </p>
                  ) : null}
                  <p className="text-muted-foreground text-xs">
                    {tokenFate ? `${t(STORED_TOKEN_HELP[tokenFate])} ` : ""}
                    {spec.token.help}
                  </p>
                </div>
              </>
            ) : null}
            {error ? (
              <p role="alert" className="text-destructive text-sm">
                {error}
              </p>
            ) : null}
          </div>
          <DialogFooter>
            <DialogClose asChild>
              <Button type="button" variant="outline" disabled={busy}>
                {t("observability.cancel")}
              </Button>
            </DialogClose>
            <Button type="submit" disabled={!canSave || busy}>
              {busy ? <Loader2 className="animate-spin" /> : null}
              {t(
                editing
                  ? "observability.saveChanges"
                  : "observability.metricsAddConfirm",
              )}
            </Button>
          </DialogFooter>
        </DialogForm>
      </DialogContent>
    </Dialog>
  );
}
