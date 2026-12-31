import { Fragment, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  CircleArrowRight,
  CircleCheck,
  CircleHelp,
  CircleX,
  Clock,
  LoaderCircle,
} from "lucide-react";
import { quotedName } from "@/common/lib/utils/shown-name";
import type { en } from "@/i18n";
import { withSupport } from "@/common/lib/with-support";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import {
  SYNC_ACTION_SENTENCE,
  SYNC_STATE_LABEL,
  changingSyncActions,
  syncActionError,
} from "@/features/blueprints/lib/sync-state";
import {
  SYNC_FIELD_LABEL_KEY,
  describeActionResource,
  expandSyncActionRows,
  findBlueprintResource,
  type ServiceEnvChange,
  formatPaidPlanLabel,
  maintenanceModeChanges,
  resolveBuildSourceHref,
  syncBuildSourceName,
  type SyncActionDisplayRow,
} from "@/features/blueprints/lib/sync-action-format";
import { blueprintResourceHref } from "../lib/resource-href";
import type {
  BlueprintFieldChange,
  BlueprintPlanAction,
  BlueprintResource,
  BlueprintSyncAction,
} from "@/features/blueprints/types";

type TranslationKey = keyof typeof en;
type TranslateFn = ReturnType<typeof useTranslations>["t"];

// Each action state's icon on Render's sync page (the row's leading mark):
// waiting an outlined arrow, pending a clock, running a spinner, success a
// check, error a cross, anything else an unknown mark.
const ACTION_STATE_ICON: Record<
  string,
  { Icon: typeof CircleCheck; tone: string }
> = {
  created: { Icon: CircleArrowRight, tone: "text-muted-foreground" },
  pending: { Icon: Clock, tone: "text-amber-600 dark:text-amber-500" },
  running: {
    Icon: LoaderCircle,
    tone: "animate-spin text-muted-foreground motion-reduce:animate-none",
  },
  success: { Icon: CircleCheck, tone: "text-primary" },
  error: { Icon: CircleX, tone: "text-destructive" },
};
const UNKNOWN_STATE = { Icon: CircleHelp, tone: "text-muted-foreground" };

const SLOT_DELIMITER = "\uFFFC";
const SENTINEL_RE = /(\uFFFC[a-zA-Z0-9_]+\uFFFC)/g;

/** Substitute named sentinel tokens in a translated string with React nodes. */
function renderSlots(
  t: TranslateFn,
  key: TranslationKey,
  slots: Record<string, ReactNode>,
  plainParams?: Record<string, string | number>,
): ReactNode {
  const params: Record<string, string | number> = { ...plainParams };
  for (const name of Object.keys(slots)) {
    params[name] = `${SLOT_DELIMITER}${name}${SLOT_DELIMITER}`;
  }
  const formatted = t(key, params);
  const parts = formatted.split(SENTINEL_RE);
  return parts.map((part, idx) => {
    if (part.startsWith(SLOT_DELIMITER) && part.endsWith(SLOT_DELIMITER)) {
      const slotName = part.slice(1, -1);
      if (Object.hasOwn(slots, slotName)) {
        return <Fragment key={idx}>{slots[slotName]}</Fragment>;
      }
    }
    return <Fragment key={idx}>{part}</Fragment>;
  });
}

function InlineCode({ children }: { children: ReactNode }) {
  return (
    <code className="rounded bg-muted px-1 py-0.5 font-mono text-xs">
      {children}
    </code>
  );
}

function ResourceName({ name, href }: { name: string; href: string | null }) {
  if (href) {
    return (
      <Link
        to={href as never}
        className="font-semibold underline underline-offset-2 hover:text-primary"
      >
        {quotedName(name)}
      </Link>
    );
  }
  return <strong className="font-semibold">{quotedName(name)}</strong>;
}

const TOGGLE_SETTING_KEY: Record<string, TranslationKey> = {
  highAvailability: "blueprints.syncSettingHighAvailability",
  storageAutoscalingEnabled: "blueprints.syncSettingStorageAutoscaling",
  connectionPool: "blueprints.syncSettingConnectionPooling",
  renderSubdomainPolicy: "blueprints.syncSettingSubdomain",
};

function renderToggle(
  t: TranslateFn,
  setting: TranslationKey,
  enabled: boolean,
  resource: ReactNode,
) {
  return renderSlots(
    t,
    enabled
      ? "blueprints.syncActionEnableSetting"
      : "blueprints.syncActionDisableSetting",
    { resource },
    { setting: t(setting) },
  );
}

/**
 * Render's `<type> <Link|strong>` resource fragment (`qR`–`$R`):
 * e.g. `web service api`, `database app-db`, `Key Value cache`,
 * `build source shared`, `environment group shared-env`, `environment prod / staging`.
 */
function ResourceFragment({
  typeLabel,
  displayName,
  href,
}: {
  typeLabel: string;
  displayName: string;
  href: string | null;
}) {
  return (
    <>
      {typeLabel} <ResourceName name={displayName} href={href} />
    </>
  );
}

const ENV_KEY_SENTENCE = {
  created: "blueprints.syncActionCreateEnvVar",
  updated: "blueprints.syncActionUpdateEnvVar",
  released: "blueprints.syncActionReleaseEnvVar",
} as const;

function renderServiceEnvSentence(
  change: ServiceEnvChange,
  service: ReactNode,
  t: TranslateFn,
  resources?: readonly BlueprintResource[] | null,
) {
  if (change.kind === "partial") {
    return renderSlots(t, "blueprints.syncActionPossibleEnvChanges", {
      resource: service,
    });
  }
  if (change.kind === "addedGroups") {
    const group = findBlueprintResource(
      "env_var_group",
      change.name,
      resources,
    );
    return renderSlots(t, "blueprints.syncActionAddEnvGroup", {
      group: (
        <ResourceName
          name={change.name}
          href={blueprintResourceHref("env_var_group", group?.id)}
        />
      ),
      resource: service,
    });
  }
  return renderSlots(t, ENV_KEY_SENTENCE[change.kind], {
    key: <InlineCode>{change.name}</InlineCode>,
    resource: service,
  });
}

// Maintenance edits share the sync page's sentences. When variable names
// replace the planner message, preserve what it says the sync replaces as well.
export function ServiceChangeLines({
  action,
  changes,
  maintenance,
  disk,
}: {
  action: BlueprintPlanAction;
  changes: readonly ServiceEnvChange[];
  maintenance?: BlueprintFieldChange;
  disk?: BlueprintFieldChange;
}) {
  const { t } = useTranslations();
  const { typeKey, displayName, href } = describeActionResource(action);
  const service = (
    <ResourceFragment
      typeLabel={typeKey ? t(typeKey) : action.kind}
      displayName={displayName}
      href={href}
    />
  );
  const replaced =
    changes.length > 0 &&
    action.changedFields?.find(
      (field) =>
        ["image", "build", "commit"].includes(field.path) &&
        field.from &&
        field.to,
    );
  return (
    <>
      {changes.map((change, index) => (
        <span className="block" key={index}>
          {renderServiceEnvSentence(change, service, t)}
        </span>
      ))}
      {maintenance &&
        renderFieldUpdateSentence(action, maintenance, service, href, null, t)}
      {disk && renderDiskChanges(action, disk, service, href, t)}
      {replaced && (
        <span className="block">
          {renderFieldUpdateSentence(action, replaced, service, href, null, t)}
        </span>
      )}
    </>
  );
}

// Render keeps the replica list under one database update. A replica
// name has no destination of its own in this plan, so only the parent links.
export function ReplicaChangeLines({
  changes,
  database,
  href,
}: {
  changes: NonNullable<BlueprintFieldChange["replicaChanges"]>;
  database: string;
  href: string | null;
}) {
  const { t } = useTranslations();
  const parent = <ResourceName name={database} href={href} />;
  return (
    <>
      {(["removed", "added"] as const).map((kind) =>
        changes[kind].map((name) => (
          <span key={name} className="block">
            {renderSlots(
              t,
              kind === "removed"
                ? "blueprints.syncActionRemoveReplica"
                : "blueprints.syncActionAddReplica",
              {
                replica: <ResourceName name={name} href={null} />,
                database: parent,
              },
            )}
          </span>
        )),
      )}
    </>
  );
}

// What changes about a service's disk, one line a part: Render's sentence
// names the mount path alone, and a review must also show the size, which can
// only grow (w34-routine/628).
function renderDiskChanges(
  action: BlueprintPlanAction,
  field: BlueprintFieldChange,
  service: ReactNode,
  href: string | null,
  t: TranslateFn,
) {
  const { from, to } = field.diskChange ?? {};
  return (
    <>
      {to && from?.mountPath !== to.mountPath && (
        <span className="block">
          {renderFieldUpdateSentence(action, field, service, href, null, t)}
        </span>
      )}
      {from && to && from.sizeGB !== to.sizeGB && (
        <span className="block">
          {renderSlots(
            t,
            "blueprints.syncActionUpdateDiskSize",
            { resource: service },
            { from: from.sizeGB, to: to.sizeGB },
          )}
        </span>
      )}
      {from && to && from.name !== to.name && (
        <span className="block">
          {renderSlots(t, "blueprints.previewRenameDisk", {
            resource: service,
            from: <InlineCode>{from.name}</InlineCode>,
            to: <InlineCode>{to.name}</InlineCode>,
          })}
        </span>
      )}
    </>
  );
}

/** Format one changed field into Render's `WR` per-field sentence. */
// eslint-disable-next-line complexity -- a flat ladder of early returns, one per field path Render words its own way
function renderFieldUpdateSentence(
  action: BlueprintPlanAction,
  field: BlueprintFieldChange,
  resourceNode: ReactNode,
  resourceHref: string | null,
  buildSourceHref: string | null,
  t: TranslateFn,
): ReactNode {
  const rawPath = field.path;
  const normalizedPath =
    action.kind === "build_source" && rawPath.startsWith("git.")
      ? rawPath.slice(4)
      : rawPath;
  const from = field.from ?? "";
  const to = field.to ?? "";

  if (normalizedPath === "envVars") {
    if (action.kind === "env_var_group") {
      return renderSlots(
        t,
        "blueprints.syncActionUpdate",
        { name: <ResourceName name={action.name} href={resourceHref} /> },
        { kind: t("blueprints.syncTypeEnvGroup") },
      );
    }
    return renderSlots(t, "blueprints.syncActionUpdateEnvVars", {
      resource: resourceNode,
    });
  }

  if (normalizedPath === "name" && from && to) {
    return renderSlots(t, "blueprints.syncActionRename", {
      resource: resourceNode,
      from: <InlineCode>{from}</InlineCode>,
      to: <InlineCode>{to}</InlineCode>,
    });
  }

  if (normalizedPath === "readReplicas" && field.replicaChanges) {
    return (
      <ReplicaChangeLines
        changes={field.replicaChanges}
        database={action.name}
        href={resourceHref}
      />
    );
  }

  if (normalizedPath === "diskSizeGB" && from && to) {
    return renderSlots(
      t,
      "blueprints.syncActionUpdateDiskSize",
      { resource: resourceNode },
      { from, to },
    );
  }

  if (Object.hasOwn(TOGGLE_SETTING_KEY, normalizedPath)) {
    const setting = TOGGLE_SETTING_KEY[normalizedPath];
    if (to === "true" || to === "enabled") {
      return renderToggle(t, setting, true, resourceNode);
    }
    if (to === "false" || to === "disabled") {
      return renderToggle(t, setting, false, resourceNode);
    }
  }

  const maintenance = maintenanceModeChanges(field);
  if (maintenance) {
    return (
      <>
        {maintenance.enabled !== undefined && (
          <span className="block">
            {renderToggle(
              t,
              "blueprints.syncSettingMaintenanceMode",
              maintenance.enabled,
              resourceNode,
            )}
          </span>
        )}
        {maintenance.uri !== undefined && (
          <span className="block">
            {maintenance.uri
              ? renderSlots(t, "blueprints.syncActionUpdateMaintenanceUri", {
                  resource: resourceNode,
                  value: <InlineCode>{maintenance.uri}</InlineCode>,
                })
              : renderSlots(t, "blueprints.syncActionDefaultMaintenancePage", {
                  resource: resourceNode,
                })}
          </span>
        )}
      </>
    );
  }

  if (normalizedPath === "disk") {
    // Render's sentence names the mount path whichever part changed. A plan
    // whose mount path stays has it only in diskChange.
    const mountPath = to || field.diskChange?.to?.mountPath;
    if (mountPath) {
      return renderSlots(
        t,
        from || field.diskChange?.from
          ? "blueprints.syncActionUpdateDisk"
          : "blueprints.syncActionAddDisk",
        {
          resource: resourceNode,
          value: <InlineCode>{mountPath}</InlineCode>,
        },
      );
    }
  }

  if (normalizedPath === "scaling") {
    if (!from && to) {
      return renderSlots(
        t,
        "blueprints.syncActionAddAutoscaling",
        { resource: resourceNode },
        { value: to },
      );
    }
    if (from && !to) {
      return renderSlots(t, "blueprints.syncActionRemoveAutoscaling", {
        resource: resourceNode,
      });
    }
    if (to) {
      return renderSlots(
        t,
        "blueprints.syncActionUpdateAutoscaling",
        { resource: resourceNode },
        { value: to },
      );
    }
  }

  if (normalizedPath === "buildFilter") {
    if (!from && to) {
      return renderSlots(t, "blueprints.syncActionAddBuildFilter", {
        resource: resourceNode,
      });
    }
    if (from && !to) {
      return renderSlots(t, "blueprints.syncActionRemoveBuildFilter", {
        resource: resourceNode,
      });
    }
    return renderSlots(t, "blueprints.syncActionUpdateBuildFilter", {
      resource: resourceNode,
    });
  }

  if (normalizedPath === "buildSource") {
    if (to) {
      return renderSlots(t, "blueprints.syncActionUpdateBuildSource", {
        resource: resourceNode,
        buildSource: <ResourceName name={to} href={buildSourceHref} />,
      });
    }
    if (from) {
      return renderSlots(t, "blueprints.syncActionRemoveBuildSource", {
        resource: resourceNode,
        buildSource: <ResourceName name={from} href={buildSourceHref} />,
      });
    }
  }

  if (normalizedPath === "image") {
    if (from && to) {
      return renderSlots(t, "blueprints.syncActionUpdateImageFromTo", {
        resource: resourceNode,
        from: <InlineCode>{from}</InlineCode>,
        to: <InlineCode>{to}</InlineCode>,
      });
    }
    if (to) {
      return renderSlots(t, "blueprints.syncActionUpdateImageTo", {
        resource: resourceNode,
        to: <InlineCode>{to}</InlineCode>,
      });
    }
    if (from && !to) {
      return renderSlots(t, "blueprints.syncActionRemoveImage", {
        resource: resourceNode,
      });
    }
  }

  // The build a rollback runs, and the one the sync deploys (w34-routine/644).
  if (normalizedPath === "build" && from && to) {
    return renderSlots(t, "blueprints.syncActionUpdateBuildFromTo", {
      resource: resourceNode,
      from: <InlineCode>{from}</InlineCode>,
      to: <InlineCode>{to}</InlineCode>,
    });
  }

  // The commit a rollback runs, and the branch whose latest one the sync builds
  // (w34-routine/650).
  if (normalizedPath === "commit" && from && to) {
    return renderSlots(t, "blueprints.syncActionUpdateCommitFromTo", {
      resource: resourceNode,
      from: <InlineCode>{from.slice(0, 7)}</InlineCode>,
      branch: <InlineCode>{to}</InlineCode>,
    });
  }

  if (normalizedPath === "environment") {
    if (to === "ungrouped" && from) {
      return renderSlots(t, "blueprints.syncActionRemoveEnvironment", {
        resource: resourceNode,
        from: <InlineCode>{from}</InlineCode>,
      });
    }
    if (!from && to && to !== "ungrouped") {
      return renderSlots(t, "blueprints.syncActionAddEnvironment", {
        resource: resourceNode,
        to: <InlineCode>{to}</InlineCode>,
      });
    }
    if (from && to && to !== "ungrouped") {
      return renderSlots(t, "blueprints.syncActionUpdateEnvironment", {
        resource: resourceNode,
        from: <InlineCode>{from}</InlineCode>,
        to: <InlineCode>{to}</InlineCode>,
      });
    }
  }

  if (
    (normalizedPath === "networking.isolation" ||
      normalizedPath === "permissions.protection" ||
      normalizedPath === "networkIsolation") &&
    to
  ) {
    return renderSlots(t, "blueprints.syncActionUpdateState", {
      resource: resourceNode,
      value: <InlineCode>{to}</InlineCode>,
    });
  }

  const labelKey = SYNC_FIELD_LABEL_KEY[normalizedPath];
  const fieldLabel = labelKey ? t(labelKey) : rawPath;

  if (normalizedPath === "maxShutdownDelaySeconds" && to) {
    return renderSlots(
      t,
      "blueprints.syncActionUpdateFieldTo",
      {
        resource: resourceNode,
        value: (
          <InlineCode>
            {t("blueprints.syncSecondsValue", { seconds: to })}
          </InlineCode>
        ),
      },
      { field: fieldLabel },
    );
  }

  if (to || from) {
    return renderSlots(
      t,
      "blueprints.syncActionUpdateFieldTo",
      {
        resource: resourceNode,
        value: <InlineCode>{to || t("blueprints.syncEmptyValue")}</InlineCode>,
      },
      { field: fieldLabel },
    );
  }

  return renderSlots(
    t,
    "blueprints.syncActionUpdateField",
    { resource: resourceNode },
    { field: fieldLabel },
  );
}

function ActionRow({
  row,
  syncState,
  resources,
  workspaceSourceIds,
}: {
  row: SyncActionDisplayRow;
  syncState: string;
  resources?: readonly BlueprintResource[] | null;
  workspaceSourceIds?: ReadonlyMap<string, string>;
}) {
  const { t } = useTranslations();
  const { action, state } = row.syncAction;
  const { Icon, tone } = ACTION_STATE_ICON[state] ?? UNKNOWN_STATE;
  // An action a failed sync never reached keeps the state of a planned one,
  // and awaits no approval.
  const stateKey =
    state === "created" && syncState === "error"
      ? "blueprints.syncActionNotApplied"
      : SYNC_STATE_LABEL[state];
  const { typeKey, displayName, href } = row.resource;
  const typeLabel = typeKey ? t(typeKey) : action.kind;
  const resourceNode = (
    <ResourceFragment
      typeLabel={typeLabel}
      displayName={displayName}
      href={href}
    />
  );
  const paidPlan =
    action.operation === "create" ? formatPaidPlanLabel(action.plan) : null;
  const buildSourceHref = resolveBuildSourceHref(
    syncBuildSourceName(action, row.fieldChange),
    resources,
    workspaceSourceIds,
  );

  let sentence: ReactNode;
  if (row.envChange) {
    sentence = renderServiceEnvSentence(
      row.envChange,
      resourceNode,
      t,
      resources,
    );
  } else if (action.operation === "update" && row.fieldChange) {
    sentence = renderFieldUpdateSentence(
      action,
      row.fieldChange,
      resourceNode,
      href,
      buildSourceHref,
      t,
    );
  } else if (action.operation === "create" && action.buildSource) {
    sentence = renderSlots(t, "blueprints.syncActionCreateWithBuildSource", {
      resource: resourceNode,
      buildSource: (
        <ResourceName name={action.buildSource} href={buildSourceHref} />
      ),
    });
  } else {
    sentence = renderSlots(
      t,
      SYNC_ACTION_SENTENCE[action.operation],
      { name: <ResourceName name={displayName} href={href} /> },
      { kind: typeLabel },
    );
  }

  const errorReason = row.showErrorReason && syncActionError(row.syncAction);

  return (
    <li className="flex items-start gap-3 text-sm leading-5">
      <Icon
        role="img"
        aria-label={
          stateKey ? t(stateKey) : t("blueprints.syncActionStateUnknown")
        }
        className={cn("mt-0.5 size-4 shrink-0", tone)}
      />
      <div className="min-w-0 space-y-0.5">
        <p className="break-words">
          {sentence}
          {paidPlan ? (
            <span className="text-muted-foreground"> ({paidPlan})</span>
          ) : null}
        </p>
        {action.operation === "detach" ? (
          <p className="break-words text-xs text-muted-foreground">
            {t("blueprints.syncActionDetachNote")}
          </p>
        ) : null}
        {errorReason ? (
          <p className="break-words text-xs text-destructive">{errorReason}</p>
        ) : null}
      </div>
    </li>
  );
}

/**
 * The actions a sync planned, one row per action (splitting updates into one
 * row per changed field), as Render's sync page lists them (w3/m678, w3/m719,
 * docs/render-artifacts/blueprint-pages.md § A sync's page): **Resources
 * already up to date** for a plan with none, Render's critical line for a
 * failed sync that has neither actions nor errors, and, for a sync recorded
 * before every sync kept its actions, a line saying so.
 */
export function BlueprintSyncActions({
  state,
  actions,
  actionsRecorded,
  hasErrors,
  resources,
  workspaceSourceIds,
}: {
  state: string;
  actions: readonly BlueprintSyncAction[];
  actionsRecorded: boolean;
  hasErrors: boolean;
  resources?: readonly BlueprintResource[] | null;
  workspaceSourceIds?: ReadonlyMap<string, string>;
}) {
  const { t } = useTranslations();
  if (!actionsRecorded) {
    return (
      <p className="text-sm text-muted-foreground">
        {t("blueprints.syncActionsNotRecorded")}
      </p>
    );
  }
  const rows = expandSyncActionRows(changingSyncActions(actions), resources);
  if (rows.length > 0) {
    return (
      <ul aria-label={t("blueprints.plannedActions")} className="space-y-3">
        {rows.map((row) => (
          <ActionRow
            key={row.key}
            row={row}
            syncState={state}
            resources={resources}
            workspaceSourceIds={workspaceSourceIds}
          />
        ))}
      </ul>
    );
  }
  if (state === "error" && !hasErrors) {
    return (
      <div
        role="alert"
        className="rounded-md border border-destructive/50 p-3 text-sm"
      >
        <p className="font-medium text-destructive">
          {t("blueprints.syncNotFullySynced")}
        </p>
        <p className="text-muted-foreground">
          {withSupport((values) =>
            t("blueprints.syncNotFullySyncedBody", values),
          )}
        </p>
      </div>
    );
  }
  return <p className="text-sm">{t("blueprints.syncUpToDate")}</p>;
}
