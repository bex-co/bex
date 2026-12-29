import { useId, useState, type RefObject } from "react";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useTranslations } from "@/common/hooks/use-translations";
import { mutationErrorMessage } from "@/common/lib/graphql-error";
import { quotedName } from "@/common/lib/utils/shown-name";
import { CredentialFieldError } from "@/features/registry-credentials/components/credential-field-error";
import { MessageWithNodes } from "@/features/registry-credentials/components/registry-help";
import { useRegistryCredentialReplacement } from "@/features/registry-credentials/hooks/use-registry-credential-replacement";
import {
  authTokenError,
  usernameError,
} from "@/features/registry-credentials/lib/credential-fields";
import {
  registryHostOrLabel,
  canReplace,
} from "@/features/registry-credentials/lib/registries";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";
import { useWorkspace } from "@/features/workspaces/context/hooks";

const NEW_CREDENTIAL = "new";

/** Move existing service bindings before removing a credential they use. */
export function RemoveRegistryCredentialDialog({
  entry,
  credentials,
  removing,
  onRemove,
  onClose,
  returnFocusRef,
}: {
  entry: RegistryCredentialView;
  credentials: RegistryCredentialView[];
  removing: boolean;
  /** Where the focus goes when it closes: the row's menu trigger. */
  returnFocusRef: RefObject<HTMLElement | null>;
  /** Resolves null once removed, else the reason. */
  onRemove: (
    entry: RegistryCredentialView,
    movedCount?: number,
  ) => Promise<string | null>;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const replacement = useRegistryCredentialReplacement(entry.id);
  const prefix = useId();
  const [error, setError] = useState<string | null>(null);
  const [working, setWorking] = useState(false);
  const [validated, setValidated] = useState(false);
  const [createdID, setCreatedID] = useState<string>();
  const [selected, setSelected] = useState<string>();
  const [name, setName] = useState("");
  const [username, setUsername] = useState("");
  const [token, setToken] = useState("");
  const compatible = credentials.filter(
    (credential) =>
      credential.id !== entry.id &&
      credential.status !== "expired" &&
      canReplace(credential, entry),
  );
  const selection = selected ?? (compatible.length ? "" : NEW_CREDENTIAL);
  const adding = selection === NEW_CREDENTIAL;
  const replacementName = adding
    ? name.trim() || registryHostOrLabel(entry)
    : compatible.find((credential) => credential.id === selection)?.name;
  const usernameReason = usernameError(username);
  const tokenReason = authTokenError(token);
  const needsReplacement = replacement.services.length > 0;
  const busy = working || removing;

  async function confirm() {
    setError(null);
    setWorking(true);
    try {
      if (needsReplacement) {
        const candidate = {
          ownerId: currentWorkspaceId,
          registryType: entry.registry,
          host: entry.host,
          name: name.trim(),
          username: username.trim(),
          authToken: token,
        };
        if (!validated) {
          const result = await replacement.validate(
            adding ? candidate : selection,
          );
          if (result?.valid) {
            setValidated(true);
          } else {
            const services = (result?.invalidServices ?? [])
              .flatMap((service) =>
                service?.name ? [quotedName(service.name)] : [],
              )
              .join(", ");
            setError(
              services
                ? t("registryCredentials.replaceInvalidServices", { services })
                : t("registryCredentials.replaceError"),
            );
          }
          return;
        }

        let replacementID = adding ? createdID : selection;
        if (!replacementID && adding) {
          replacementID =
            (await replacement.createReplacement(candidate)) ?? undefined;
          if (replacementID) {
            setCreatedID(replacementID);
            setToken("");
          }
        }
        if (
          !replacementID ||
          !(await replacement.moveBindings(replacementID))
        ) {
          setError(t("registryCredentials.replaceError"));
          return;
        }
      }

      const reason = await (needsReplacement
        ? onRemove(entry, replacement.services.length)
        : onRemove(entry));
      if (reason === null) onClose();
      else setError(reason);
    } catch (err) {
      setError(
        mutationErrorMessage(err, t("registryCredentials.replaceError")),
      );
    } finally {
      setWorking(false);
    }
  }

  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open && !busy) onClose();
      }}
      closeOnConfirm={false}
      returnFocusRef={returnFocusRef}
      title={t(
        needsReplacement
          ? "registryCredentials.replaceTitle"
          : "registryCredentials.removeTitle",
      )}
      description={
        <span className="block space-y-4">
          <span className="block">
            <MessageWithNodes
              id="registryCredentials.removeBody"
              nodes={{
                name: (
                  <code className="bg-muted rounded px-1 font-mono text-xs">
                    {entry.name}
                  </code>
                ),
              }}
            />
          </span>
          <span className="block">
            {needsReplacement
              ? t("registryCredentials.replaceBody", {
                  count: replacement.services.length,
                })
              : t("registryCredentials.removeWarning")}
          </span>
        </span>
      }
      cancelLabel={t("registryCredentials.createCancel")}
      confirmLabel={t(
        needsReplacement
          ? validated
            ? "registryCredentials.replaceConfirm"
            : "registryCredentials.replaceValidate"
          : "registryCredentials.removeConfirm",
      )}
      pending={busy}
      confirmDisabled={
        replacement.loading ||
        Boolean(replacement.error) ||
        (needsReplacement &&
          !validated &&
          (!selection ||
            (adding &&
              (!username.trim() ||
                !token ||
                !!usernameReason ||
                !!tokenReason))))
      }
      destructive={!needsReplacement || validated}
      contentClassName="max-h-[85dvh] overflow-y-auto [overflow-wrap:anywhere]"
      onConfirm={() => void confirm()}
    >
      {replacement.loading ? <p role="status">{t("common.loading")}</p> : null}
      {replacement.error ? (
        <p role="alert" className="text-destructive text-sm">
          {mutationErrorMessage(
            replacement.error,
            t("registryCredentials.replaceLoadError"),
          )}
          <Button
            type="button"
            variant="link"
            onClick={() => void replacement.refetch().catch(() => undefined)}
          >
            {t("registryCredentials.replaceRetry")}
          </Button>
        </p>
      ) : null}
      {needsReplacement && !validated ? (
        <div className="space-y-3">
          <div className="space-y-2">
            <Label htmlFor={`${prefix}-replacement`}>
              {t("registryCredentials.replaceChoice")}
            </Label>
            <select
              id={`${prefix}-replacement`}
              value={selection}
              disabled={busy}
              className="border-input bg-background focus-visible:ring-ring w-full rounded-md border px-3 py-2 text-sm focus-visible:ring-2"
              onChange={(event) => {
                setSelected(event.target.value);
                setError(null);
              }}
            >
              <option value="" disabled>
                {t("registryCredentials.replaceSelect")}
              </option>
              {compatible.map((credential) => (
                <option key={credential.id} value={credential.id}>
                  {credential.name}
                </option>
              ))}
              <option value={NEW_CREDENTIAL}>
                {t("registryCredentials.replaceNew")}
              </option>
            </select>
          </div>
          {adding ? (
            <div className="space-y-3">
              <div className="space-y-2">
                <Label htmlFor={`${prefix}-name`}>
                  {t("registryCredentials.fieldName")}
                </Label>
                <Input
                  id={`${prefix}-name`}
                  value={name}
                  disabled={busy}
                  onChange={(event) => setName(event.target.value)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor={`${prefix}-username`}>
                  {t("registryCredentials.fieldUsername")}
                </Label>
                <Input
                  id={`${prefix}-username`}
                  value={username}
                  disabled={busy}
                  aria-invalid={!!usernameReason}
                  aria-describedby={
                    usernameReason ? `${prefix}-username-error` : undefined
                  }
                  onChange={(event) => setUsername(event.target.value)}
                />
                <CredentialFieldError
                  id={`${prefix}-username-error`}
                  reason={usernameReason}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor={`${prefix}-token`}>
                  {t("registryCredentials.fieldAuthToken")}
                </Label>
                <Input
                  id={`${prefix}-token`}
                  type="password"
                  autoComplete="new-password"
                  value={token}
                  disabled={busy}
                  aria-invalid={!!tokenReason}
                  aria-describedby={
                    tokenReason ? `${prefix}-token-error` : undefined
                  }
                  onChange={(event) => setToken(event.target.value)}
                />
                <CredentialFieldError
                  id={`${prefix}-token-error`}
                  reason={tokenReason}
                />
              </div>
            </div>
          ) : null}
        </div>
      ) : null}
      {validated && replacementName ? (
        <p className="text-sm">
          <span className="text-muted-foreground block">
            {t("registryCredentials.replaceChoice")}
          </span>
          <strong>{replacementName}</strong>
        </p>
      ) : null}
      {validated && !createdID ? (
        <Button
          type="button"
          variant="link"
          disabled={busy}
          onClick={() => {
            setValidated(false);
            setError(null);
          }}
        >
          {t("registryCredentials.replaceChange")}
        </Button>
      ) : null}
      {error ? (
        <p role="alert" className="text-destructive text-sm">
          {error}
        </p>
      ) : null}
    </ConfirmDialog>
  );
}
