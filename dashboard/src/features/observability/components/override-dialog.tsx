import { useState } from "react";
import { Loader2 } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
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
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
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
import { cn } from "@/common/lib/utils/utils";
import { logEndpointError } from "@/features/observability/lib/endpoint";
import {
  STORED_TOKEN_HELP,
  storedTokenFate,
} from "@/features/observability/lib/stored-token";
import type {
  LogStreamEligibilityView,
  LogStreamOverrideView,
} from "@/features/observability/types";

export interface OverrideTarget {
  id: string;
  name: string;
}

/**
 * Render's "Override default log stream" dialog (docs/render-artifacts/
 * observability-page.md): send one service's logs to a different destination
 * (Scale and higher) or forward none of them (Pro and higher). Render opens it
 * from the service's own Settings; here it opens from the page's Overrides
 * list, where a new override names its service first. The token is write-only,
 * as in the default stream's dialog.
 */
export function OverrideDialog({
  existing,
  target,
  targets,
  eligibility,
  busy,
  onSave,
  onClose,
}: {
  /** The override being edited; absent for a new one. */
  existing?: LogStreamOverrideView;
  /** The service being edited. With it, the dialog does not ask which service. */
  target?: OverrideTarget;
  /** The services a new override can name. */
  targets: OverrideTarget[];
  eligibility: LogStreamEligibilityView;
  busy: boolean;
  /** Resolves null once saved, else the reason, shown in the dialog. */
  onSave: (
    resourceId: string,
    write: { setting: "send" | "drop"; endpoint?: string; token?: string },
  ) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const [resourceId, setResourceId] = useState(
    existing?.resourceId ?? target?.id ?? "",
  );
  const [choice, setChoice] = useState<"send" | "drop">(
    existing?.setting ?? (eligibility.canRedirect ? "send" : "drop"),
  );
  const [endpoint, setEndpoint] = useState(existing?.endpoint ?? "");
  const [token, setToken] = useState("");
  const [error, setError] = useState<string | null>(null);

  const endpointReason = choice === "send" ? logEndpointError(endpoint) : null;
  const tokenFate = storedTokenFate({
    hasToken: existing?.hasToken ?? false,
    sameEndpoint: endpoint.trim() === existing?.endpoint,
    token,
  });
  const canSave =
    resourceId !== "" &&
    (choice === "drop"
      ? eligibility.canDrop
      : eligibility.canRedirect &&
        endpoint.trim() !== "" &&
        endpointReason === null);
  const name = shownName(
    target?.name ?? targets.find((s) => s.id === resourceId)?.name,
    resourceId,
  );

  async function submit() {
    if (!canSave || busy) return;
    setError(null);
    const reason = await onSave(
      resourceId,
      choice === "drop"
        ? { setting: "drop" }
        : { setting: "send", endpoint, token },
    );
    if (reason === null) onClose();
    else setError(reason);
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("observability.overrideTitle")}</DialogTitle>
          <DialogDescription>
            {name
              ? t("observability.overrideDescriptionFor", { name })
              : t("observability.overrideDescription")}
          </DialogDescription>
        </DialogHeader>
        <DialogForm onSubmit={() => void submit()}>
          <div className="space-y-4">
            {existing || target ? null : (
              <div className="space-y-2">
                <Label htmlFor="override-service">
                  {t("observability.fieldService")}
                </Label>
                <Select value={resourceId} onValueChange={setResourceId}>
                  <SelectTrigger id="override-service" className="w-full">
                    <SelectValue
                      placeholder={t("observability.fieldServicePlaceholder")}
                    />
                  </SelectTrigger>
                  <SelectContent>
                    {targets.map((s) => (
                      <SelectItem key={s.id} value={s.id}>
                        {shownName(s.name, s.id)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
            )}
            <fieldset className="space-y-2">
              <legend className="mb-2 text-sm font-medium">
                {t("observability.overrideChoice")}
              </legend>
              <ChoiceCard
                id="override-send"
                checked={choice === "send"}
                disabled={!eligibility.canRedirect}
                onSelect={() => setChoice("send")}
                title={t("observability.choiceSend")}
                hint={t("observability.choiceSendHint")}
                badge={
                  eligibility.canRedirect ? null : (
                    <Badge variant="secondary">
                      {t("observability.planScale")}
                    </Badge>
                  )
                }
              >
                <div className="space-y-3 pt-3">
                  <div className="space-y-2">
                    <Label htmlFor="override-endpoint">
                      {t("observability.fieldEndpoint")}
                    </Label>
                    <Input
                      id="override-endpoint"
                      value={endpoint}
                      onChange={(e) => setEndpoint(e.target.value)}
                      placeholder={t("observability.fieldEndpointPlaceholder")}
                      autoComplete="off"
                      spellCheck={false}
                      aria-invalid={endpointReason !== null}
                      aria-describedby={
                        endpointReason ? "override-endpoint-error" : undefined
                      }
                      className="font-mono text-sm"
                    />
                    {endpointReason ? (
                      <p
                        id="override-endpoint-error"
                        role="alert"
                        className="text-destructive text-xs"
                      >
                        {t(endpointReason)}
                      </p>
                    ) : null}
                  </div>
                  <div className="space-y-2">
                    <Label htmlFor="override-token">
                      {t("observability.fieldToken")}
                    </Label>
                    <Input
                      id="override-token"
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
                    {tokenFate ? (
                      <p className="text-muted-foreground text-xs">
                        {t(STORED_TOKEN_HELP[tokenFate])}
                      </p>
                    ) : null}
                  </div>
                </div>
              </ChoiceCard>
              <ChoiceCard
                id="override-drop"
                checked={choice === "drop"}
                disabled={!eligibility.canDrop}
                onSelect={() => setChoice("drop")}
                title={t("observability.choiceDrop")}
                hint={t("observability.choiceDropHint")}
                badge={
                  eligibility.canDrop ? null : (
                    <Badge variant="secondary">
                      {t("observability.planPro")}
                    </Badge>
                  )
                }
              />
            </fieldset>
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
              {t("observability.saveOverride")}
            </Button>
          </DialogFooter>
        </DialogForm>
      </DialogContent>
    </Dialog>
  );
}

function ChoiceCard({
  id,
  checked,
  disabled,
  onSelect,
  title,
  hint,
  badge,
  children,
}: {
  id: string;
  checked: boolean;
  disabled: boolean;
  onSelect: () => void;
  title: string;
  hint: string;
  badge?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <div
      className={cn(
        "rounded-md border p-3",
        checked && "border-primary",
        disabled && "opacity-60",
      )}
    >
      <div className="flex items-start gap-3">
        <input
          id={id}
          type="radio"
          name="override-choice"
          checked={checked}
          disabled={disabled}
          onChange={onSelect}
          aria-describedby={`${id}-hint`}
          className="accent-primary mt-1 size-4 cursor-pointer"
        />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <label htmlFor={id} className="cursor-pointer text-sm font-medium">
              {title}
            </label>
            {badge}
          </div>
          <p id={`${id}-hint`} className="text-muted-foreground text-xs">
            {hint}
          </p>
        </div>
      </div>
      {checked ? children : null}
    </div>
  );
}
