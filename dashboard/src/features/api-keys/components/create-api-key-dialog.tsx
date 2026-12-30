import { useId, useMemo, useState, type FormEvent } from "react";
import { Plus } from "lucide-react";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/common/components/ui/dialog";
import { Button } from "@/common/components/ui/button";
import { Badge } from "@/common/components/ui/badge";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { CopyButton } from "@/common/components/copy-button";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { config } from "@/config/config";
import { ApiKeyPermissionsPicker } from "@/features/api-keys/components/api-key-permissions-picker";
import {
  PICKER_DIALOG_BODY_CLASS,
  PICKER_DIALOG_CLASS,
  SCROLLING_DIALOG_CLASS,
} from "@/features/api-keys/components/picker-dialog-layout";
import { useApiKeyPermissionCatalog } from "@/features/api-keys/hooks/use-api-key-permission-catalog";
import { useCreateApiKey } from "@/features/api-keys/hooks/use-create-api-key";
import { curlExample } from "@/features/api-keys/lib/bearer-key";
import {
  CLEARED_SELECTION,
  selectionToInput,
} from "@/features/api-keys/lib/permissions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import type {
  CreatedApiKey,
  PermissionSelection,
} from "@/features/api-keys/types";

export interface CreateApiKeyDialogProps {
  /** Called once a create succeeds (before the key is dismissed). */
  onCreated: () => void;
  openFromLink?: boolean;
  onDismissLink?: () => void;
}

/** Keeps each one-time credential inside a single open dialog. */
export function CreateApiKeyDialog({
  onCreated,
  openFromLink,
  onDismissLink,
}: CreateApiKeyDialogProps) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const isOpen = open || openFromLink === true;

  return (
    <Dialog
      open={isOpen}
      onOpenChange={(next) => {
        setOpen(next);
        if (!next && openFromLink) onDismissLink?.();
      }}
    >
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <Plus /> {t("apiKeys.create")}
        </Button>
      </DialogTrigger>
      {isOpen ? <CreateKeyContent onCreated={onCreated} /> : null}
    </Dialog>
  );
}

function CreateKeyContent({ onCreated }: { onCreated: () => void }) {
  const [created, setCreated] = useState<CreatedApiKey | null>(null);
  return (
    <DialogContent
      className={cn(SCROLLING_DIALOG_CLASS, !created && PICKER_DIALOG_CLASS)}
    >
      {created ? (
        <CreatedKeyStep created={created} />
      ) : (
        <CreateKeyForm
          onCreated={(key) => {
            setCreated(key);
            onCreated();
          }}
        />
      )}
    </DialogContent>
  );
}

function CreateKeyForm({
  onCreated,
}: {
  onCreated: (key: CreatedApiKey) => void;
}) {
  const { t } = useTranslations();
  const { workspaces, currentWorkspaceId, loading, error } = useWorkspace();
  const [step, setStep] = useState<"name" | "workspace" | "permissions">(
    "name",
  );
  const [name, setName] = useState("");
  const [workspaceId, setWorkspaceId] = useState<string | null>(null);
  const chosenWorkspace = workspaces.find(({ id }) => id === workspaceId);
  const { create, busy } = useCreateApiKey(chosenWorkspace?.id ?? null);
  const catalog = useApiKeyPermissionCatalog(
    step === "permissions" ? (chosenWorkspace?.id ?? null) : null,
  );
  const [selection, setSelection] =
    useState<PermissionSelection>(CLEARED_SELECTION);
  const options = useMemo(
    () =>
      [...workspaces].sort(
        (left, right) =>
          Number(right.id === currentWorkspaceId) -
            Number(left.id === currentWorkspaceId) ||
          left.name.localeCompare(right.name),
      ),
    [currentWorkspaceId, workspaces],
  );
  const permissions = selectionToInput(selection, catalog.areas ?? []);
  const canGenerate =
    !!chosenWorkspace &&
    !!catalog.areas &&
    !catalog.error &&
    (permissions.all === true || (permissions.grants?.length ?? 0) > 0);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!name.trim() || busy) return;
    if (step === "name") {
      setName(name.trim());
      setStep("workspace");
      return;
    }
    if (step !== "permissions" || !canGenerate) return;
    const key = await create(name.trim(), permissions);
    if (key) onCreated(key);
  }

  return (
    <form className="contents" onSubmit={(event) => void handleSubmit(event)}>
      <DialogHeader>
        <DialogTitle>{t("apiKeys.createTitle")}</DialogTitle>
        <DialogDescription>
          {step === "name"
            ? t("apiKeys.createDescription")
            : step === "workspace"
              ? t("apiKeys.chooseWorkspace")
              : t("apiKeys.permissionsWorkspace", {
                  workspace: chosenWorkspace?.name ?? "",
                })}
        </DialogDescription>
      </DialogHeader>
      <div className={cn(PICKER_DIALOG_BODY_CLASS, "space-y-6")}>
        {step === "name" ? (
          <div className="space-y-2">
            <Label htmlFor="api-key-name">{t("apiKeys.fieldName")}</Label>
            <Input
              id="api-key-name"
              maxLength={100}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("apiKeys.fieldNamePlaceholder")}
              autoComplete="off"
              autoFocus
            />
          </div>
        ) : step === "workspace" ? (
          error ? (
            <p role="alert">{t("apiKeys.workspacesError")}</p>
          ) : options.length ? (
            <ul className="space-y-2">
              {options.map(({ id, name: workspaceName }) => (
                <li key={id}>
                  <Button
                    type="button"
                    variant="outline"
                    className="w-full justify-between"
                    onClick={() => {
                      if (id !== workspaceId) setSelection(CLEARED_SELECTION);
                      setWorkspaceId(id);
                      setStep("permissions");
                    }}
                  >
                    <span className="min-w-0 truncate">{workspaceName}</span>
                    {id === currentWorkspaceId ? (
                      <Badge variant="secondary">
                        {t("apiKeys.currentWorkspace")}
                      </Badge>
                    ) : null}
                  </Button>
                </li>
              ))}
            </ul>
          ) : (
            <p role="status">
              {t(
                loading ? "apiKeys.loadingWorkspaces" : "apiKeys.noWorkspaces",
              )}
            </p>
          )
        ) : (
          <ApiKeyPermissionsPicker
            areas={catalog.areas}
            error={catalog.error}
            errorMessage={t("apiKeys.permCatalogError")}
            refetch={catalog.refetch}
            value={selection}
            onChange={setSelection}
            disabled={busy}
          />
        )}
      </div>
      <DialogFooter>
        {step === "name" ? (
          <DialogClose asChild>
            <Button type="button" variant="outline">
              {t("apiKeys.createCancel")}
            </Button>
          </DialogClose>
        ) : (
          <Button
            type="button"
            variant="outline"
            disabled={busy}
            onClick={() =>
              setStep(step === "permissions" ? "workspace" : "name")
            }
          >
            {t("common.goBack")}
          </Button>
        )}
        {step === "workspace" ? null : (
          <Button
            type="submit"
            disabled={step === "name" ? !name.trim() : !canGenerate}
            loading={busy}
          >
            {t(
              step === "name"
                ? "apiKeys.createContinue"
                : "apiKeys.createSubmit",
            )}
          </Button>
        )}
      </DialogFooter>
    </form>
  );
}

/** The one-time display of a minted key. */
function CreatedKeyStep({ created }: { created: CreatedApiKey }) {
  const { t } = useTranslations();
  return (
    <>
      <DialogHeader>
        <DialogTitle>{t("apiKeys.createdTitle")}</DialogTitle>
        <DialogDescription>{t("apiKeys.createdWarning")}</DialogDescription>
      </DialogHeader>
      <div className="-mx-6 -my-1 min-h-0 space-y-4 overflow-y-auto px-6 py-1">
        <div className="space-y-2">
          <CredentialField
            label={t("apiKeys.fieldKey")}
            value={created.key}
            copyLabel={t("apiKeys.copyKey")}
          />
          <p className="text-muted-foreground text-sm">
            {t("apiKeys.keyHelp")}
          </p>
        </div>
        <CredentialField
          block
          label={t("apiKeys.curlTitle")}
          value={curlExample(config.publicApiBaseUrl, created.key)}
          copyLabel={t("apiKeys.copyCurl")}
        />
        <details className="rounded-md border">
          <summary className="cursor-pointer rounded-md px-3 py-2 text-sm font-medium">
            {t("apiKeys.oauthDetails")}
          </summary>
          <div className="space-y-3 border-t p-3">
            <CredentialField
              label={t("apiKeys.fieldClientId")}
              value={created.id}
              copyLabel={t("apiKeys.copyClientId")}
            />
            <CredentialField
              label={t("apiKeys.fieldSecret")}
              value={created.secret}
              copyLabel={t("apiKeys.copySecret")}
            />
            <p className="text-muted-foreground text-sm [overflow-wrap:anywhere] whitespace-pre-line">
              {t("apiKeys.exchangeHelp", {
                tokenEndpoint: config.oauthTokenEndpoint,
              })}
            </p>
          </div>
        </details>
      </div>
      <DialogFooter>
        <DialogClose asChild>
          <Button>{t("apiKeys.createdDone")}</Button>
        </DialogClose>
      </DialogFooter>
    </>
  );
}

/**
 * One labelled value with its copy button. `block` is a multi-line code sample
 * (the curl): it keeps its line breaks and indentation, and its copy button
 * moves up beside the label so the sample has the full width. Either way the
 * value wraps anywhere inside its box, so a 67-character key or a long URL
 * never widens the dialog.
 */
function CredentialField({
  label,
  value,
  copyLabel,
  block = false,
}: {
  label: string;
  value: string;
  copyLabel: string;
  block?: boolean;
}) {
  const { t } = useTranslations();
  const labelId = useId();
  const copy = (
    <CopyButton
      value={value}
      label={copyLabel}
      successText={t("apiKeys.copied")}
      errorText={t("apiKeys.copyError")}
    />
  );
  return (
    <div role="group" aria-labelledby={labelId} className="space-y-1.5">
      {block ? (
        <>
          <div className="flex items-center justify-between gap-2">
            <Label id={labelId}>{label}</Label>
            {copy}
          </div>
          <pre className="rounded-md border bg-muted/50 p-3 font-mono text-xs break-all whitespace-pre-wrap">
            {value}
          </pre>
        </>
      ) : (
        <>
          <Label id={labelId}>{label}</Label>
          <div className="flex items-center gap-2 rounded-md border bg-muted/50 p-3">
            <code className="min-w-0 flex-1 overflow-x-auto font-mono text-sm break-all">
              {value}
            </code>
            {copy}
          </div>
        </>
      )}
    </div>
  );
}
