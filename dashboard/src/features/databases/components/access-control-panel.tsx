import { useState, useId } from "react";
import { Loader2, Plus, Trash2, Eye, EyeOff } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import { Badge } from "@/common/components/ui/badge";
import { Switch } from "@/common/components/ui/switch";
import { Skeleton } from "@/common/components/ui/skeleton";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { ConnectionField } from "@/common/components/connection-field";
import { IPAllowListEditor } from "@/common/components/ip-allow-list-editor";
import {
  InboundIPLevels,
  InboundIPLevelsSkeleton,
} from "@/common/components/inbound-ip-levels";
import {
  ipAllowListEntryKey,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import { useTranslations } from "@/common/hooks/use-translations";
import { useAccessControl } from "@/features/databases/hooks/use-access-control";
import {
  generatedCredentialUsername,
  isReservedPostgresRole,
} from "@/features/databases/lib/identifiers";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useUpdateDatabaseConnectionPool } from "@/features/databases/hooks/use-update-database-connection-pool";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import type { DatabaseDetailView } from "@/features/databases/types";
import {
  connectionURLPassword,
  maskSecret,
} from "@/features/databases/lib/mask-secret";

export interface AccessControlPanelProps {
  database: Pick<
    DatabaseDetailView,
    | "id"
    | "name"
    | "plan"
    | "poolerEnabled"
    | "highAvailabilityEnabled"
    | "databaseUser"
  >;
  /** Called after a connection-pool toggle is accepted, to re-read the page. */
  onChanged: () => void;
}

/**
 * The database detail's Access Control section: the external-endpoint IP
 * allowlist (editable CIDR list), Render's credentials (a new one becomes the
 * default; the default can't be deleted), Render's Connection Pool toggle
 * (w2/m307) and an on-demand reveal of the pooled connection strings. Mirrors
 * the services env-vars panel shape.
 */
export function AccessControlPanel({
  database,
  onChanged,
}: AccessControlPanelProps) {
  const { t } = useTranslations();
  const access = useAccessControl(database.id);
  const { instanceTypes } = useDatabaseInstanceTypes();
  const planUnsupported =
    instanceTypes.find((it) => it.id === database.plan)
      ?.supportsConnectionPooling === false;
  // In a protected environment only an Admin changes the IP rules or reads
  // the pooled strings, which carry the password (w4/m594).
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
        />
        <PoolerSection
          database={database}
          access={access}
          planUnsupported={planUnsupported}
          onChanged={onChanged}
          revealReason={adminOnly("view_connection_info")}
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
          saved={access.allowList}
          draft={draft ?? access.allowList}
          ownType={t("common.inboundIpTypePostgres")}
          headingLevel="h4"
        />
      )}
      <IPAllowListEditor
        entries={access.allowList}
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
}: {
  access: Access;
  databaseUser: string | null;
}) {
  const { t } = useTranslations();
  const reservedId = useId();
  const [name, setName] = useState("");
  // Retiring a login breaks every client on it at once, so Delete asks first,
  // as the page's other destructive controls do (w4/551). The name outlives
  // the open flag so the dialog keeps it while it fades out.
  const [doomed, setDoomed] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);

  // A reserved role wedged the database's reconcile (w4/m170); bex-api refuses
  // it too, but say so before the click.
  const reserved = isReservedPostgresRole(name.trim());

  // The username is optional, as on Render: left blank, one is generated
  // from the owner role, and the new row and the toast name it (w6/197).
  async function create() {
    const username = name.trim() || generatedCredentialUsername(databaseUser);
    if (await access.createCredential(username)) {
      setName("");
    }
  }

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
              disabled={c.default}
              onClick={() => {
                setDoomed(c.username);
                setConfirming(true);
              }}
            >
              <Trash2 />
            </Button>
          </li>
        ))}
      </ul>
      {/* Wraps at a phone's width, so neither the field nor the button is cut
          off (w6/197). */}
      <div className="flex flex-wrap gap-2">
        <Input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder={t("databases.accessCredentialNamePlaceholder")}
          aria-label={t("databases.accessCredentialName")}
          aria-invalid={reserved}
          aria-describedby={reserved ? reservedId : undefined}
          className="max-w-xs"
        />
        <Button
          variant="outline"
          size="sm"
          onClick={() => void create()}
          disabled={reserved || access.creatingCredential}
        >
          {access.creatingCredential ? (
            <Loader2 className="animate-spin" />
          ) : (
            <Plus />
          )}
          {t("databases.accessCredentialAdd")}
        </Button>
      </div>
      {reserved ? (
        <p id={reservedId} role="alert" className="text-sm text-destructive">
          {t("databases.fieldPhysicalNameReserved", { name: name.trim() })}
        </p>
      ) : null}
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

// Render's Info > General > Connection Pool (w2/m307): a switch that asks
// first, because either direction restarts the database (or fails over to the
// standby when HA is on). Free plans can't pool, so enabling is refused there;
// a pooler left on can always be turned off, as bex-api allows.
function PoolerSection({
  database,
  access,
  planUnsupported,
  onChanged,
  revealReason,
}: AccessControlPanelProps & {
  access: Access;
  planUnsupported: boolean;
  /** Why the pooled strings may not be revealed now (w4/m594). */
  revealReason: string | undefined;
}) {
  const { id, name, poolerEnabled, highAvailabilityEnabled } = database;
  const { t } = useTranslations();
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const { updateConnectionPool, busy } = useUpdateDatabaseConnectionPool();
  const [target, setTarget] = useState<boolean | null>(null);
  const hasPooledStrings = Boolean(
    access.pooled?.internal || access.pooled?.external,
  );
  // The pooled strings carry the database password, so they stay masked until
  // shown, as the Connections panel's strings do (w5/185). Copy is unmasked.
  const [passwordShown, setPasswordShown] = useState(false);
  const pooledPassword = connectionURLPassword(
    access.pooled?.internal || access.pooled?.external || "",
  );
  const pooledField = (label: string, value: string) => (
    <ConnectionField
      key={label}
      label={label}
      value={value}
      displayValue={passwordShown ? value : maskSecret(value, pooledPassword)}
      copiedText={t("databases.copied")}
      copyErrorText={t("databases.copyError")}
    />
  );

  async function handleToggle(enabled: boolean) {
    if (await updateConnectionPool(id, name, enabled)) {
      setTarget(null);
      access.resetPooled();
      onChanged();
    }
  }

  return (
    <section className="space-y-2">
      <div className="flex items-center justify-between gap-4">
        <h3 className="text-sm font-medium">{t("databases.accessPooler")}</h3>
        <PermissionTooltip reason={createReason}>
          <Switch
            aria-label={t("databases.poolerToggleLabel")}
            checked={poolerEnabled}
            disabled={
              createDenied || busy || (!poolerEnabled && planUnsupported)
            }
            onCheckedChange={setTarget}
          />
        </PermissionTooltip>
      </div>
      <p className="text-xs text-muted-foreground">
        {t("databases.accessPoolerHint")}
      </p>
      {access.pooled && hasPooledStrings ? (
        <div className="space-y-2">
          {pooledPassword ? (
            <div className="flex justify-end">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setPasswordShown((shown) => !shown)}
              >
                {passwordShown ? <EyeOff /> : <Eye />}
                {passwordShown
                  ? t("databases.connHidePassword")
                  : t("databases.connShowPassword")}
              </Button>
            </div>
          ) : null}
          {pooledField(
            t("databases.accessPoolerInternal"),
            access.pooled.internal,
          )}
          {access.pooled.external
            ? pooledField(
                t("databases.accessPoolerExternal"),
                access.pooled.external,
              )
            : null}
          {access.pooled.replicas.flatMap(({ name, internal, external }) => [
            internal
              ? pooledField(
                  t("databases.accessPoolerReplicaInternal", { name }),
                  internal,
                )
              : null,
            external
              ? pooledField(
                  t("databases.accessPoolerReplicaExternal", { name }),
                  external,
                )
              : null,
          ])}
        </div>
      ) : !poolerEnabled ? (
        <p className="text-sm text-muted-foreground">
          {t(
            planUnsupported
              ? "databases.accessPoolerPlanUnsupported"
              : "databases.accessPoolerDisabled",
          )}
        </p>
      ) : (
        <>
          {access.pooled ? (
            // Enabled, but the operator hasn't published the pooler's hosts
            // yet; Reveal stays so the strings can be read once it has.
            <p className="text-sm text-muted-foreground">
              {t("databases.accessPoolerStarting")}
            </p>
          ) : null}
          <PermissionTooltip reason={revealReason}>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void access.revealPooled()}
              disabled={access.poolLoading || revealReason != null}
            >
              {access.poolLoading ? (
                <Loader2 className="animate-spin" />
              ) : (
                <Eye />
              )}
              {t("databases.accessPoolerReveal")}
            </Button>
          </PermissionTooltip>
        </>
      )}

      <ConfirmDialog
        open={target != null}
        onOpenChange={(open) => {
          if (!open && !busy) setTarget(null);
        }}
        title={t(
          target
            ? "databases.poolerEnableTitle"
            : "databases.poolerDisableTitle",
          { name },
        )}
        description={t(
          target
            ? highAvailabilityEnabled
              ? "databases.poolerEnableBodyHA"
              : "databases.poolerEnableBody"
            : highAvailabilityEnabled
              ? "databases.poolerDisableBodyHA"
              : "databases.poolerDisableBody",
        )}
        confirmLabel={t(
          target
            ? "databases.poolerEnableConfirm"
            : "databases.poolerDisableConfirm",
        )}
        destructive={!target}
        pending={busy}
        closeOnConfirm={false}
        onConfirm={() => {
          if (target != null) void handleToggle(target);
        }}
      />
    </section>
  );
}
