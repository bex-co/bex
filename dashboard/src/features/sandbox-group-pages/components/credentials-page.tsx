import { useState } from "react";
import { AlertCircle, KeyRound, MoreHorizontal, Plus } from "lucide-react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  useSandboxGroupCredentialMutations,
  useSandboxGroupCredentials,
  type SandboxGroupCredential,
} from "@/features/sandbox-groups/hooks/use-sandbox-group-credentials";
import {
  MAX_GROUP_CREDENTIALS,
  presetForDomain,
} from "@/features/sandbox-groups/lib/credential-presets";
import {
  ProviderTile,
  TrafficRuleDialog,
} from "@/features/sandbox-groups/components/traffic-rule-dialog";
import { CredentialHistorySheet } from "@/features/sandbox-groups/components/credential-history-sheet";
import { useSandboxGroupDetail } from "@/features/sandbox-group-pages/lib/group-detail";
import {
  CredentialRulesSkeleton,
  CredentialsDescription,
  CredentialsToolbarFrame,
} from "./group-page-skeletons";

type Open =
  | { kind: "create" }
  | { kind: "secrets" }
  | { kind: "edit" | "history" | "delete"; credential: SandboxGroupCredential };

/**
 * A sandbox group's Credentials page, Render's "Credential Brokering"
 * (w6/m865, docs/render-artifacts/sandbox-groups.md § Credentials): the rules
 * the group's sandboxes' outbound requests are matched against, each opening
 * Edit or its version history, with a menu of Version history, Edit
 * credential and Delete credential, Manage secrets, and Add rule up to the
 * group's 25. Who may do what is ADR122's split: anyone who can read the
 * group reads the rules, a Developer adds rules and edits a rule's
 * configuration (Render's create needs no Admin since 2026-12-22, w6/332), and
 * an Admin deletes and restores rules and changes a rule's domain and secret.
 */
export function SandboxGroupCredentialsPage() {
  const { t } = useTranslations();
  const { group } = useSandboxGroupDetail();
  const {
    canView,
    canCreate: canEdit,
    canManage: canManageSecrets,
    loading: capsLoading,
  } = useCapabilities();
  const { credentials, loading, error, unavailable, refetch } =
    useSandboxGroupCredentials(group.id, group.ownerId);
  const mutations = useSandboxGroupCredentialMutations(group.id, group.ownerId);
  const [open, setOpen] = useState<Open | null>(null);
  const [status, setStatus] = useState("");
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState("");

  const atLimit = credentials.length >= MAX_GROUP_CREDENTIALS;
  const close = () => setOpen(null);
  const done = (message: string) => {
    setOpen(null);
    setStatus(message);
    void refetch();
  };
  const create = () => {
    setStatus("");
    setOpen({ kind: "create" });
  };

  const confirmDelete = async (credential: SandboxGroupCredential) => {
    if (deleting) return;
    setDeleting(true);
    setDeleteError("");
    const failure = await mutations.deleteCredential(credential.id);
    setDeleting(false);
    if (failure) setDeleteError(failure);
    else done(t("sandboxGroups.credDeleted"));
  };

  const menu = (credential: SandboxGroupCredential) => (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label={t("sandboxGroups.credActionsLabel", {
            id: credential.id,
          })}
        >
          <MoreHorizontal className="size-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem
          onSelect={() => setOpen({ kind: "history", credential })}
        >
          {t("sandboxGroups.credMenuHistory")}
        </DropdownMenuItem>
        {canEdit ? (
          <DropdownMenuItem
            onSelect={() => setOpen({ kind: "edit", credential })}
          >
            {t("sandboxGroups.credMenuEdit")}
          </DropdownMenuItem>
        ) : null}
        {canManageSecrets ? (
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => {
              setDeleteError("");
              setOpen({ kind: "delete", credential });
            }}
          >
            {t("sandboxGroups.credMenuDelete")}
          </DropdownMenuItem>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );

  const loadError = (
    <div className="space-y-3">
      <Alert variant="destructive">
        <AlertCircle className="size-4" />
        <AlertDescription>
          {unavailable
            ? t("sandboxGroups.credErrorUnavailable")
            : t("sandboxGroups.credLoadError")}
        </AlertDescription>
      </Alert>
      <Button size="sm" variant="outline" onClick={() => void refetch()}>
        {t("common.tryAgain")}
      </Button>
    </div>
  );

  let body;
  if (capsLoading) {
    body = (
      <>
        <CredentialsToolbarFrame />
        <CredentialRulesSkeleton rows={group.credentialCount ?? 0} />
      </>
    );
  } else if (!canView) {
    body = (
      <Alert role="note">
        <AlertDescription>
          {t("sandboxGroups.credNoViewPermission")}
        </AlertDescription>
      </Alert>
    );
  } else {
    body = (
      <>
        <div
          data-skeleton-region="credentials-toolbar"
          className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3"
        >
          <h3 className="text-base font-semibold">
            {t("sandboxGroups.credRules")}
          </h3>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() => setOpen({ kind: "secrets" })}
            >
              {t("sandboxGroups.credManageSecrets")}
            </Button>
            {canEdit ? (
              <Button size="sm" disabled={atLimit} onClick={create}>
                <Plus aria-hidden="true" />
                {t("sandboxGroups.credAddRule")}
              </Button>
            ) : null}
          </div>
        </div>
        {status ? (
          <Alert role="status">
            <AlertDescription>{status}</AlertDescription>
          </Alert>
        ) : null}
        {atLimit ? (
          <Alert role="note">
            <AlertDescription>
              {t("sandboxGroups.credLimitReached", {
                max: MAX_GROUP_CREDENTIALS,
              })}
            </AlertDescription>
          </Alert>
        ) : null}
        {loading && credentials.length === 0 ? (
          <CredentialRulesSkeleton rows={group.credentialCount ?? 0} />
        ) : error && credentials.length === 0 ? (
          loadError
        ) : credentials.length === 0 ? (
          <div
            data-skeleton-region="credentials-list"
            className="rounded-lg border py-10 text-center"
          >
            <p className="text-sm font-semibold">
              {t("sandboxGroups.credEmptyTitle")}
            </p>
            <p className="text-muted-foreground mt-1 text-xs">
              {canEdit
                ? t("sandboxGroups.credEmptyAdmin")
                : t("sandboxGroups.credEmptyReadOnly")}
            </p>
          </div>
        ) : (
          <ul
            data-skeleton-region="credentials-list"
            className="divide-y rounded-lg border"
          >
            {credentials.map((credential) => (
              <li
                key={credential.id}
                className="flex items-center gap-1 px-2 py-1"
              >
                <button
                  type="button"
                  className="hover:bg-accent focus-visible:ring-ring flex min-w-0 flex-1 cursor-pointer items-center gap-3 rounded-md px-2 py-2 text-left outline-none focus-visible:ring-2"
                  onClick={() =>
                    setOpen({ kind: canEdit ? "edit" : "history", credential })
                  }
                >
                  <ProviderTile preset={presetForDomain(credential.domain)} />
                  <span className="grid min-w-0 flex-1 items-center gap-x-4 gap-y-1 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
                    <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
                      <span className="text-sm font-semibold [overflow-wrap:anywhere]">
                        {credential.id}
                      </span>
                      {!credential.enabled ? (
                        <Badge variant="outline">
                          {t("sandboxGroups.credDisabled")}
                        </Badge>
                      ) : null}
                    </span>
                    <span className="min-w-0">
                      <span className="block text-sm [overflow-wrap:anywhere]">
                        {credential.domain}
                      </span>
                      <span className="text-muted-foreground block font-mono text-xs [overflow-wrap:anywhere]">
                        {credential.methods.join(", ") ||
                          t("sandboxGroups.credAllMethods")}
                        {" · "}
                        {credential.paths.join(", ") ||
                          t("sandboxGroups.credAllPaths")}
                      </span>
                    </span>
                  </span>
                </button>
                {menu(credential)}
              </li>
            ))}
          </ul>
        )}
      </>
    );
  }

  return (
    <div className="space-y-4">
      <CredentialsDescription />
      {body}

      {open?.kind === "secrets" ? (
        <Dialog open onOpenChange={(next) => !next && close()}>
          <DialogContent className="flex max-h-[calc(100dvh-4rem)] flex-col">
            <DialogHeader className="shrink-0">
              <DialogTitle>{t("sandboxGroups.credSecretsTitle")}</DialogTitle>
              <DialogDescription>
                {t("sandboxGroups.credSecretsDescription")}
              </DialogDescription>
            </DialogHeader>
            <div className="min-h-0 overflow-y-auto">
              {loading && credentials.length === 0 ? (
                <CredentialRulesSkeleton rows={group.credentialCount ?? 0} />
              ) : error && credentials.length === 0 ? (
                <p role="alert" className="text-destructive text-sm">
                  {t("sandboxGroups.credSecretsLoadError")}
                </p>
              ) : credentials.length === 0 ? (
                <p className="text-muted-foreground text-sm">
                  {t("sandboxGroups.credSecretsEmpty")}
                </p>
              ) : (
                <ul className="divide-y">
                  {credentials.map((credential) => (
                    <li key={credential.id} className="flex items-center gap-2">
                      <button
                        type="button"
                        className="hover:bg-accent flex min-w-0 flex-1 cursor-pointer items-center gap-3 rounded-md py-2 text-left"
                        onClick={() => setOpen({ kind: "history", credential })}
                      >
                        <span className="bg-muted text-muted-foreground flex size-8 shrink-0 items-center justify-center rounded-md">
                          <KeyRound className="size-4" aria-hidden="true" />
                        </span>
                        <span className="min-w-0">
                          <span className="block text-sm break-all">
                            {credential.id}
                          </span>
                          <span
                            className="text-muted-foreground block font-mono text-xs"
                            aria-label={t("sandboxGroups.credSecretHidden")}
                          >
                            ••••••••••••••••••••
                          </span>
                        </span>
                      </button>
                      {menu(credential)}
                    </li>
                  ))}
                </ul>
              )}
              {atLimit ? (
                <p className="text-muted-foreground mt-3 text-xs">
                  {t("sandboxGroups.credLimitReached", {
                    max: MAX_GROUP_CREDENTIALS,
                  })}
                </p>
              ) : null}
            </div>
            {canEdit ? (
              <DialogFooter className="shrink-0">
                <Button disabled={atLimit} onClick={create}>
                  {t("sandboxGroups.credAddCredential")}
                </Button>
              </DialogFooter>
            ) : null}
          </DialogContent>
        </Dialog>
      ) : null}

      {(open?.kind === "create" || open?.kind === "edit") && canEdit ? (
        <TrafficRuleDialog
          credential={open.kind === "edit" ? open.credential : undefined}
          canManageSecrets={canManageSecrets}
          onClose={close}
          onSaved={() => done(t("sandboxGroups.credSaved"))}
          onCreate={mutations.createCredential}
          onUpdate={mutations.updateCredential}
        />
      ) : null}

      {open?.kind === "history" ? (
        <CredentialHistorySheet
          sandboxGroupId={group.id}
          ownerId={group.ownerId}
          credential={
            credentials.find((c) => c.id === open.credential.id) ??
            open.credential
          }
          canRestore={canManageSecrets}
          onClose={close}
          onRestored={() => done(t("sandboxGroups.credRestored"))}
          onRestore={mutations.restoreCredential}
        />
      ) : null}

      {open?.kind === "delete" && canManageSecrets ? (
        <ConfirmDialog
          open
          onOpenChange={(next) => {
            if (!next && !deleting) close();
          }}
          title={t("sandboxGroups.credDeleteTitle")}
          description={t("sandboxGroups.credDeleteBody")}
          confirmLabel={t("sandboxGroups.credMenuDelete")}
          phrase={open.credential.id}
          pending={deleting}
          closeOnConfirm={false}
          onConfirm={() => void confirmDelete(open.credential)}
        >
          {deleteError ? (
            <Alert variant="destructive" role="alert">
              <AlertCircle className="size-4" />
              <AlertDescription>{deleteError}</AlertDescription>
            </Alert>
          ) : null}
        </ConfirmDialog>
      ) : null}
    </div>
  );
}
