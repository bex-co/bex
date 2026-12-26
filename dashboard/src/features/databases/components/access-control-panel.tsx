import { useState, useId, type FormEvent } from "react";
import { Loader2, Plus, Trash2, TriangleAlert } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/common/components/ui/dialog";
import { Input } from "@/common/components/ui/input";
import { Badge } from "@/common/components/ui/badge";
import { Skeleton } from "@/common/components/ui/skeleton";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { IPAllowListEditor } from "@/common/components/ip-allow-list-editor";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { InboundIPLevels } from "@/common/components/inbound-ip-levels";
import { InboundIPLevelsSkeleton } from "@/common/components/inbound-ip-levels-skeleton";
import {
  ipAllowListEntryKey,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { useAccessControl } from "@/features/databases/hooks/use-access-control";
import {
  MAX_TYPED_CREDENTIAL_USERNAME,
  generatedCredentialUsername,
  reservedRoleMessageKey,
  reservedRoleOwner,
} from "@/features/databases/lib/identifiers";
import { isSuspended } from "@/features/databases/lib/status";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import type { DatabaseDetailView } from "@/features/databases/types";

export interface AccessControlPanelProps {
  database: Pick<DatabaseDetailView, "id" | "databaseUser" | "suspended">;
  /** Called after a credential rotation, to re-read the page (w5/m1056). */
  onChanged: () => void;
}

/**
 * The database detail's Access Control section: the external-endpoint IP
 * allowlist (editable CIDR list) and Render's credentials (a new one becomes
 * the default; the default can't be deleted). Mirrors the services env-vars
 * panel shape. The Connection Pool switch is General's and the pooled URLs
 * are Connections', as on Render (w6/m1096).
 */
export function AccessControlPanel({
  database,
  onChanged,
}: AccessControlPanelProps) {
  const { t } = useTranslations();
  const access = useAccessControl(database.id, isSuspended(database));
  // In a protected environment only an Admin changes the IP rules or
  // manages credentials (w4/m594, w5/m1056).
  const adminOnly = useAdminOnlyActions("database", database.id);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("databases.accessTitle")}</CardTitle>
        <CardDescription>{t("databases.accessDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        {/* key remounts the editable draft from the server list whenever it
            changes (e.g. after a save), avoiding an effect-based state sync. */}
        <AllowListSection
          key={ipAllowListEntryKey(access.allowList)}
          access={access}
          disabledReason={adminOnly("update_ip_allow_list")}
        />
        <CredentialsSection
          access={access}
          databaseUser={database.databaseUser}
          onChanged={onChanged}
          disabledReason={adminOnly("manage_credentials")}
        />
      </CardContent>
    </Card>
  );
}

type Access = ReturnType<typeof useAccessControl>;

function AllowListSection({
  access,
  disabledReason,
}: {
  access: Access;
  disabledReason: string | undefined;
}) {
  const { t } = useTranslations();
  const [draft, setDraft] = useState<IPAllowListEntryDraft[] | null>(null);
  // A save replaces the whole list, so an unread one offers no edit (w35/m1144).
  if (access.allowList === null && !access.allowListPending) {
    return (
      <section className="space-y-2">
        <h3 className="text-sm font-medium">
          {t("databases.accessAllowList")}
        </h3>
        <ResourceLoadError onRetry={access.retryAllowList} />
      </section>
    );
  }
  const allowList = access.allowList ?? [];
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-medium">{t("databases.accessAllowList")}</h3>
      {access.isPublic === false ? (
        <p className="text-xs text-muted-foreground">
          {t("databases.accessAllowListInternalOnly")}
        </p>
      ) : null}
      {/* Render's Networking view: the workspace's and the environment's
          rules also apply, a primary's only (w4/m710). */}
      {access.allowListPending ? (
        <InboundIPLevelsSkeleton
          environment={false}
          ownType={t("common.inboundIpTypePostgres")}
        />
      ) : (
        <InboundIPLevels
          environmentId={access.environmentId}
          saved={allowList}
          draft={draft ?? allowList}
          ownType={t("common.inboundIpTypePostgres")}
          headingLevel="h4"
        />
      )}
      <IPAllowListEditor
        entries={allowList}
        onDraftChange={setDraft}
        // A dashboard-created database is public by default, so its unknown
        // list previews the effective allow-all pair (0.0.0.0/0, ::/0).
        pendingRows={access.allowListPending ? 2 : undefined}
        saving={access.savingAllowList}
        onSave={access.saveAllowList}
        disabledReason={disabledReason}
        labels={{
          hint: t("databases.accessAllowListHint"),
          empty: t("databases.accessAllowListEmpty"),
          descriptionPlaceholder: t("databases.accessAllowListDescription"),
          cidr: t("databases.accessAllowListCIDR"),
          cidrRule: (number) =>
            t("databases.accessAllowListCIDRRule", { number }),
          description: t("databases.accessAllowListDescriptionLabel"),
          descriptionRule: (number) =>
            t("databases.accessAllowListDescriptionRule", { number }),
          add: t("databases.accessAllowListAdd"),
          save: t("databases.accessAllowListSave"),
          invalid: t("databases.accessAllowListInvalid"),
          remove: (cidr) => t("databases.accessAllowListRemove", { cidr }),
          moveUp: (cidr) => t("databases.accessAllowListMoveUp", { cidr }),
          moveDown: (cidr) => t("databases.accessAllowListMoveDown", { cidr }),
        }}
      />
    </section>
  );
}

// Passwords are read through the connection info, never shown here (Render).
function CredentialsSection({
  access,
  databaseUser,
  onChanged,
  disabledReason,
}: {
  access: Access;
  databaseUser: string | null;
  onChanged: () => void;
  /** Why credentials may not be added or deleted now (w5/m1056). */
  disabledReason: string | undefined;
}) {
  const { t } = useTranslations();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const manageReason = createReason ?? disabledReason;
  const manageDisabled = createDenied || disabledReason != null;
  // Retiring a login breaks every client on it at once, so Delete asks first,
  // as the page's other destructive controls do (w4/551). The name outlives
  // the open flag so the dialog keeps it while it fades out.
  const [doomed, setDoomed] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);

  async function deleteDoomed(username: string) {
    if (await access.deleteCredential(username)) setConfirming(false);
  }

  return (
    <section className="space-y-2">
      <h3 className="text-sm font-medium">
        {t("databases.accessCredentials")}
      </h3>
      <p className="text-xs text-muted-foreground">
        {t("databases.accessCredentialsHint")}
      </p>
      <ul className="space-y-1">
        {access.credentialsPending ? <CredentialRowSkeleton /> : null}
        {access.credentials.map((c) => (
          <li key={c.username} className={credentialRowClass}>
            <span className="flex min-w-0 items-center gap-2">
              <code className="truncate font-mono text-sm">{c.username}</code>
              {c.default ? (
                <Badge variant="secondary">
                  {t("databases.accessCredentialDefault")}
                </Badge>
              ) : null}
            </span>
            <PermissionTooltip reason={c.default ? undefined : manageReason}>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("databases.accessCredentialDelete", {
                  name: c.username,
                })}
                title={
                  c.default
                    ? t("databases.accessCredentialDefaultLocked")
                    : undefined
                }
                disabled={c.default || manageDisabled}
                onClick={() => {
                  setDoomed(c.username);
                  setConfirming(true);
                }}
              >
                <Trash2 />
              </Button>
            </PermissionTooltip>
          </li>
        ))}
      </ul>
      <NewDefaultCredential
        access={access}
        databaseUser={databaseUser}
        onCreated={onChanged}
        disabled={manageDisabled}
        disabledReason={manageReason}
      />
      <ConfirmDialog
        open={confirming}
        onOpenChange={(open) => {
          if (!open && !access.deletingCredential) setConfirming(false);
        }}
        title={t("databases.accessCredentialDeleteTitle", {
          name: doomed ?? "",
        })}
        description={t("databases.accessCredentialDeleteBody", {
          name: doomed ?? "",
        })}
        confirmLabel={t("databases.accessCredentialDeleteConfirm")}
        pending={access.deletingCredential}
        closeOnConfirm={false}
        onConfirm={() => {
          if (doomed != null) void deleteDoomed(doomed);
        }}
      />
    </section>
  );
}

/**
 * Render's "+ New default credential" and the New Default Credential dialog
 * it opens (w6/m1093, read from Render's dashboard bundle 2026-12-26): the
 * Blueprint-sync warning, "Give your credential a unique username, like
 * database_user. This is optional.", the username field, Cancel and Create
 * Credential. Nothing is created until Create Credential; a failure keeps the
 * dialog and the typed name, and the toast says why.
 */
function NewDefaultCredential({
  access,
  databaseUser,
  onCreated,
  disabled,
  disabledReason,
}: {
  access: Access;
  databaseUser: string | null;
  onCreated: () => void;
  disabled: boolean;
  disabledReason: string | undefined;
}) {
  const { t } = useTranslations();
  const problemId = useId();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState("");
  const pending = access.creatingCredential;

  // A reserved role wedged the database's reconcile (w4/m170); bex-api refuses
  // it too, but say so before the click, naming who reserves it (w6/290).
  // Render's add-user form also takes at most 50 characters, and refuses a
  // username the list already holds, which bex-api refuses as well.
  const typed = name.trim();
  const reservedBy = reservedRoleOwner(typed, "credential");
  const problem =
    reservedBy != null
      ? t(reservedRoleMessageKey[reservedBy], { name: typed })
      : typed.length > MAX_TYPED_CREDENTIAL_USERNAME
        ? t("databases.accessCredentialNameTooLong", {
            max: MAX_TYPED_CREDENTIAL_USERNAME,
          })
        : access.credentials.some((c) => c.username === typed)
          ? t("databases.accessCredentialNameTaken")
          : null;

  function close() {
    setName("");
    setOpen(false);
  }

  // The username is optional, as on Render: left blank, one is generated
  // from the owner role, and the new row and the toast name it (w6/197).
  // Re-reading the page updates General's User row and remounts Connections
  // on the new defaultUser, so its old URLs (pooled ones too) need a fresh
  // Reveal (w5/m1056).
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (problem != null || pending) return;
    const username = typed || generatedCredentialUsername(databaseUser);
    if (await access.createCredential(username)) {
      close();
      onCreated();
    }
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (next) setOpen(true);
        else if (!pending) close();
      }}
    >
      <div>
        <PermissionTooltip reason={disabledReason}>
          <DialogTrigger asChild>
            <Button variant="outline" size="sm" disabled={disabled}>
              <Plus />
              {t("databases.accessCredentialAdd")}
            </Button>
          </DialogTrigger>
        </PermissionTooltip>
      </div>
      <DialogContent>
        <form noValidate onSubmit={(event) => void submit(event)}>
          <DialogHeader>
            <DialogTitle>
              {t("databases.accessCredentialCreateTitle")}
            </DialogTitle>
          </DialogHeader>
          <div className="mt-4 space-y-4">
            <div className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm">
              <TriangleAlert
                aria-hidden="true"
                className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
              />
              <p>{t("databases.accessCredentialCreateWarning")}</p>
            </div>
            <DialogDescription>
              {withNodes(
                {
                  example: (
                    <code className="font-mono text-foreground">
                      database_user
                    </code>
                  ),
                },
                (values) => t("databases.accessCredentialCreateBody", values),
              )}
            </DialogDescription>
            <Input
              autoFocus
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t("databases.accessCredentialNamePlaceholder")}
              aria-label={t("databases.accessCredentialName")}
              aria-invalid={problem != null}
              aria-describedby={problem != null ? problemId : undefined}
              autoComplete="off"
              spellCheck={false}
            />
            {problem != null ? (
              <p
                id={problemId}
                role="alert"
                className="text-sm text-destructive"
              >
                {problem}
              </p>
            ) : null}
          </div>
          <DialogFooter className="mt-6">
            <Button
              type="button"
              variant="outline"
              disabled={pending}
              onClick={close}
            >
              {t("common.cancel")}
            </Button>
            <Button type="submit" disabled={pending || problem != null}>
              {pending ? <Loader2 className="animate-spin" /> : null}
              {t("databases.accessCredentialCreateConfirm")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

// Shared by the ready row and its placeholder so the two keep one height.
const credentialRowClass =
  "flex items-center justify-between gap-2 rounded-md border px-3 py-2";

// The default credential's row while the list loads (w4/681).
function CredentialRowSkeleton() {
  return (
    <li
      aria-hidden
      data-preview="credential-row"
      className={credentialRowClass}
    >
      <div className="flex min-w-0 items-center gap-2">
        <Skeleton className="h-5 w-40 max-w-full" />
        <Skeleton className="h-[22px] w-14 shrink-0" />
      </div>
      <Skeleton className="size-8 shrink-0" />
    </li>
  );
}
