import { useState } from "react";
import { toast } from "sonner";
import { AlertCircle, MoreHorizontal } from "lucide-react";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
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
  CredentialsAddRuleFrame,
  CredentialsHeader,
  CredentialsRulesHeading,
} from "./group-page-skeletons";

type Open =
  | { kind: "create" }
  | { kind: "edit" | "history" | "delete"; credential: SandboxGroupCredential };

/**
 * A sandbox group's Credentials page, Render's "Credential Brokering" as its
 * bundle of 2026-12-22 draws it (w6/m1161, docs/render-artifacts/
 * sandbox-groups.md § Credentials): a header with Add rule up to the group's
 * 25 rules, then the rules the group's sandboxes' outbound requests are
 * matched against, each opening Edit or its version history, with a menu of
 * Version history, Edit credential and Delete credential. A save, a restore
 * and a delete are said in a toast. Who may do what is ADR122's split: anyone
 * who can read the group reads the rules, a Developer adds rules and edits a
 * rule's configuration (Render's create needs no Admin since 2026-12-22,
 * w6/332), and an Admin deletes and restores rules and changes a rule's
 * domain and secret.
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
  const [deleting, setDeleting] = useState(false);

  const atLimit = credentials.length >= MAX_GROUP_CREDENTIALS;
  const close = () => setOpen(null);
  const done = (message: string) => {
    setOpen(null);
    toast.success(message);
    void refetch();
  };

  const confirmDelete = async (credential: SandboxGroupCredential) => {
    if (deleting) return;
    setDeleting(true);
    const failure = await mutations.deleteCredential(credential.id);
    setDeleting(false);
    // A failure keeps the confirmation open, as Render's does.
    if (failure) toast.error(failure);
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
            onSelect={() => setOpen({ kind: "delete", credential })}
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
        <CredentialsRulesHeading pending />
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
        <CredentialsRulesHeading />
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
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-x-2">
                      <span className="text-sm font-semibold [overflow-wrap:anywhere]">
                        {credential.id}
                      </span>
                      <span className="text-muted-foreground text-sm [overflow-wrap:anywhere]">
                        {credential.domain}
                      </span>
                      {!credential.enabled ? (
                        <Badge variant="outline">
                          {t("sandboxGroups.credDisabled")}
                        </Badge>
                      ) : null}
                    </span>
                    <span className="text-muted-foreground block text-xs [overflow-wrap:anywhere]">
                      {credential.methods.join(", ") ||
                        t("sandboxGroups.credAllMethods")}
                      {" · "}
                      {credential.paths.join(", ") ||
                        t("sandboxGroups.credAllPaths")}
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
      <CredentialsHeader
        action={
          capsLoading ? (
            <CredentialsAddRuleFrame />
          ) : canView && canEdit ? (
            <Button
              disabled={atLimit}
              onClick={() => setOpen({ kind: "create" })}
            >
              {t("sandboxGroups.credAddRule")}
            </Button>
          ) : null
        }
      />
      {body}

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
        />
      ) : null}
    </div>
  );
}
