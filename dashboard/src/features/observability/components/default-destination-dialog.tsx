import { useState } from "react";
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
import { useTranslations } from "@/common/hooks/use-translations";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import { logEndpointError } from "@/features/observability/lib/endpoint";
import { LOG_STREAM_TOKENS_DOCS } from "@/features/observability/lib/log-stream-anchors";
import {
  STORED_TOKEN_HELP,
  storedTokenFate,
} from "@/features/observability/lib/stored-token";
import type { LogStreamDefaultView } from "@/features/observability/types";

/**
 * Render's Add Log Stream and Edit Log Stream dialog: a Log Endpoint and an
 * optional Token (docs/render-artifacts/observability-page.md). The token is
 * write-only: an edit opens with the field empty, and the dialog says what a
 * save does to the stored token.
 */
export function DefaultDestinationDialog({
  current,
  busy,
  onSave,
  onClose,
}: {
  current: LogStreamDefaultView;
  busy: boolean;
  /** Resolves null once saved, else the reason, shown in the dialog. */
  onSave: (write: {
    endpoint: string;
    token: string;
  }) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const editing = current.endpoint !== "";
  const [endpoint, setEndpoint] = useState(current.endpoint);
  const [token, setToken] = useState("");
  const [error, setError] = useState<string | null>(null);

  const endpointReason = logEndpointError(endpoint);
  const sameEndpoint = endpoint.trim() === current.endpoint;
  const changed = !sameEndpoint || token.trim() !== "";
  const canSave =
    endpoint.trim() !== "" && endpointReason === null && (!editing || changed);
  const tokenFate = storedTokenFate({
    hasToken: editing && current.hasToken,
    sameEndpoint,
    token,
  });

  async function submit() {
    if (!canSave || busy) return;
    setError(null);
    const reason = await onSave({ endpoint, token });
    if (reason === null) onClose();
    else setError(reason);
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {t(editing ? "observability.editTitle" : "observability.addTitle")}
          </DialogTitle>
          <DialogDescription>
            {t("observability.dialogDescription")}
          </DialogDescription>
        </DialogHeader>
        <DialogForm onSubmit={() => void submit()}>
          <div className="space-y-4">
            <div className="space-y-2">
              <Label htmlFor="log-endpoint">
                {t("observability.fieldEndpoint")}
              </Label>
              <Input
                id="log-endpoint"
                value={endpoint}
                onChange={(e) => setEndpoint(e.target.value)}
                placeholder={t("observability.fieldEndpointPlaceholder")}
                autoComplete="off"
                spellCheck={false}
                autoFocus
                aria-invalid={endpointReason !== null}
                aria-describedby={
                  endpointReason ? "log-endpoint-error" : undefined
                }
                className="font-mono text-sm"
              />
              {endpointReason ? (
                <p
                  id="log-endpoint-error"
                  role="alert"
                  className="text-destructive text-xs"
                >
                  {t(endpointReason)}
                </p>
              ) : null}
            </div>
            <div className="space-y-2">
              <Label htmlFor="log-token">{t("observability.fieldToken")}</Label>
              <Input
                id="log-token"
                type="password"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder={t(
                  tokenFate === "kept"
                    ? "observability.fieldTokenStoredPlaceholder"
                    : "observability.fieldTokenPlaceholder",
                )}
                autoComplete="new-password"
                spellCheck={false}
                className="font-mono text-sm"
              />
              <p className="text-muted-foreground text-xs">
                {t(
                  tokenFate
                    ? STORED_TOKEN_HELP[tokenFate]
                    : "observability.fieldTokenHelp",
                )}{" "}
                <a
                  href={LOG_STREAM_TOKENS_DOCS}
                  target="_blank"
                  rel="noreferrer"
                  className={INLINE_LINK_CLASS}
                >
                  {t("observability.docsLink")}
                </a>
              </p>
            </div>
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
                  : "observability.addStream",
              )}
            </Button>
          </DialogFooter>
        </DialogForm>
      </DialogContent>
    </Dialog>
  );
}
