import { useState, type RefObject } from "react";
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
import { LabelError } from "@/common/components/label-error";
import {
  isInvalidLabel,
  isValidLabel,
} from "@/common/lib/utils/resource-label";
import { useTranslations } from "@/common/hooks/use-translations";
import { CredentialFieldError } from "@/features/registry-credentials/components/credential-field-error";
import {
  authTokenError,
  usernameError,
} from "@/features/registry-credentials/lib/credential-fields";
import { useUpdateRegistryCredential } from "@/features/registry-credentials/hooks/use-update-registry-credential";
import { useRegistryCredential } from "@/features/registry-credentials/hooks/use-registry-credential";
import { RegistryHelp } from "@/features/registry-credentials/components/registry-help";
import { registryLabel } from "@/features/registry-credentials/lib/registries";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

export interface EditRegistryCredentialDialogProps {
  entry: RegistryCredentialView;
  /** Opened from the row's overflow menu (w1/222), which owns the state. */
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Where the focus goes when it closes: the row's menu trigger, as the
   *  menu item that opened it is gone. */
  returnFocusRef?: RefObject<HTMLElement | null>;
}

/**
 * Edit / rotate an existing registry credential (w5/m60): rename, change the
 * username, or rotate the token. Render has no edit, so this is bex's own,
 * the Edit item of the row's overflow menu (w1/222). The editable fields
 * prefill from the dedicated `registryCredential` detail read; the registry
 * and its host are immutable, so they're shown read-only, in Render's field
 * order (w4/m670).
 * The token field is always blank with "leave blank to keep" semantics — the
 * stored secret is never returned by the server, so it can never be echoed here.
 *
 * No list refetch on save: the update mutation returns the whole
 * `RegistryCredential` selection set keyed by id, so Apollo merges it into the
 * normalized row the list already renders.
 */
export function EditRegistryCredentialDialog({
  entry,
  open,
  onOpenChange,
  returnFocusRef,
}: EditRegistryCredentialDialogProps) {
  const { t } = useTranslations();

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        onCloseAutoFocus={(event) => {
          const trigger = returnFocusRef?.current;
          if (!trigger?.isConnected) return;
          event.preventDefault();
          trigger.focus();
        }}
      >
        <DialogHeader>
          <DialogTitle>{t("registryCredentials.editTitle")}</DialogTitle>
          <DialogDescription>
            {t("registryCredentials.editDescription")}
          </DialogDescription>
        </DialogHeader>
        {open ? (
          <EditFormLoader entry={entry} onSaved={() => onOpenChange(false)} />
        ) : null}
      </DialogContent>
    </Dialog>
  );
}

/**
 * Fetches the detail read and mounts the form — only rendered while the dialog
 * is open, so the `registryCredential` query never runs (and never needs an
 * Apollo client) for the closed dialogs sitting in every list row. The detail
 * resolves from the normalized cache, so the seed is usually synchronous; the
 * form is keyed on whether it has arrived, re-seeding once without an effect.
 */
function EditFormLoader({
  entry,
  onSaved,
}: {
  entry: RegistryCredentialView;
  onSaved: () => void;
}) {
  const { credential } = useRegistryCredential(entry.id);
  const seed = credential ?? entry;
  return (
    <EditForm
      key={credential ? "detail" : "entry"}
      seed={seed}
      onSaved={onSaved}
    />
  );
}

/**
 * The editable body, mounted fresh (seeded via lazy initial state) each time the
 * dialog opens and re-seeded once the detail read resolves — so no effect ever
 * writes state. host is immutable; a blank token keeps the stored secret.
 */
function EditForm({
  seed,
  onSaved,
}: {
  seed: RegistryCredentialView;
  onSaved: () => void;
}) {
  const { t } = useTranslations();
  const { update, busy } = useUpdateRegistryCredential();
  const [name, setName] = useState(seed.name);
  const [username, setUsername] = useState(seed.username);
  const [authToken, setAuthToken] = useState("");

  // The username and token the server refuses are marked in place and hold Save
  // (w21/053); the registry and host are immutable.
  const usernameReason = usernameError(username);
  const tokenReason = authTokenError(authToken);
  const canSubmit =
    isValidLabel(name) && username.trim() && !usernameReason && !tokenReason;

  async function handleSubmit() {
    if (!canSubmit || busy) return;
    const ok = await update({
      id: seed.id,
      name: name.trim(),
      username: username.trim(),
      // Blank token => keep the stored secret (never rotated, never echoed).
      authToken: authToken.trim() || undefined,
    });
    if (ok) onSaved();
  }

  return (
    <DialogForm onSubmit={() => void handleSubmit()}>
      <div className="space-y-4">
        <div className="space-y-2">
          <Label htmlFor="rc-edit-name">
            {t("registryCredentials.fieldName")}
          </Label>
          <Input
            id="rc-edit-name"
            maxLength={100}
            aria-invalid={isInvalidLabel(name)}
            aria-describedby={
              isInvalidLabel(name) ? "rc-edit-name-error" : undefined
            }
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <LabelError id="rc-edit-name-error" value={name} />
        </div>
        <div className="space-y-2">
          <Label htmlFor="rc-edit-registry">
            {t("registryCredentials.fieldRegistry")}
          </Label>
          {/* Read only, as Render's Update Credential shows it: the registry,
              with its host when it names one, or a self-hosted one's host. */}
          <Input
            id="rc-edit-registry"
            value={
              seed.registry && seed.host
                ? `${registryLabel(seed)} (${seed.host})`
                : registryLabel(seed)
            }
            disabled
            aria-describedby="rc-edit-registry-hint"
          />
          <p
            id="rc-edit-registry-hint"
            className="text-muted-foreground text-xs"
          >
            {t("registryCredentials.fieldRegistryImmutable")}
          </p>
          {seed.registry ? (
            <RegistryHelp registry={seed.registry} name={name} />
          ) : null}
        </div>
        <div className="space-y-2">
          <Label htmlFor="rc-edit-username">
            {t("registryCredentials.fieldUsername")}
          </Label>
          <Input
            id="rc-edit-username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="off"
            aria-invalid={usernameReason !== null}
            aria-describedby={
              usernameReason ? "rc-edit-username-error" : undefined
            }
            className="font-mono text-sm"
          />
          <CredentialFieldError
            id="rc-edit-username-error"
            reason={usernameReason}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="rc-edit-auth-token">
            {t(
              seed.registry === "DOCKER"
                ? "registryCredentials.fieldAuthTokenOrPassword"
                : "registryCredentials.fieldAuthToken",
            )}
          </Label>
          <Input
            id="rc-edit-auth-token"
            type="password"
            value={authToken}
            onChange={(e) => setAuthToken(e.target.value)}
            autoComplete="new-password"
            placeholder={t("registryCredentials.fieldAuthTokenKeep")}
            aria-invalid={tokenReason !== null}
            aria-describedby={
              tokenReason ? "rc-edit-auth-token-error" : undefined
            }
            className="font-mono text-sm"
          />
          <CredentialFieldError
            id="rc-edit-auth-token-error"
            reason={tokenReason}
          />
          <p className="text-muted-foreground text-xs">
            {t("registryCredentials.fieldAuthTokenKeepHint")}
          </p>
        </div>
      </div>
      <DialogFooter>
        <DialogClose asChild>
          <Button type="button" variant="outline" disabled={busy}>
            {t("registryCredentials.createCancel")}
          </Button>
        </DialogClose>
        <Button type="submit" disabled={!canSubmit || busy}>
          {busy ? <Loader2 className="animate-spin" /> : null}
          {t("registryCredentials.editSubmit")}
        </Button>
      </DialogFooter>
    </DialogForm>
  );
}
