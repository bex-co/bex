import { cn } from "@/common/lib/utils/utils";
import { useTranslations } from "@/common/hooks/use-translations";
import { LocalDateTime } from "@/common/components/local-time";
import { Skeleton } from "@/common/components/ui/skeleton";
import type { EnvGroupView } from "@/features/env-groups/types";
import { useWorkspace } from "@/features/workspaces/context";

/** An Environment lookup that has not produced a name: still loading, or the
 *  scope read failed. Neither may be rendered as "Unknown Environment" — that
 *  is reserved for a lookup that succeeded without the id (w4/304). */
export type EnvironmentLookupStatus = "loading" | "error";

export function EnvGroupMetadata({
  group,
  environmentLabel,
  environmentStatus,
  className,
}: {
  group: EnvGroupView;
  environmentLabel?: string;
  /** When set, replaces `environmentLabel` in the Environment value slot. */
  environmentStatus?: EnvironmentLookupStatus;
  className?: string;
}) {
  const { t } = useTranslations();
  const { workspaces, loading: workspacesLoading } = useWorkspace();
  // The owner reads as its workspace name, as every other surface names it;
  // while the workspace list is still loading, hold a placeholder rather than
  // flashing the raw `tea-…` id (w3/168). Once the list settles, the id stays
  // in the tooltip and is the fallback if the workspace is not in the list
  // (w4/514).
  const ownerName = workspaces.find((w) => w.id === group.ownerId)?.name;
  const ownerPending = Boolean(group.ownerId && !ownerName && workspacesLoading);
  return (
    <dl className={cn("grid gap-3 text-sm sm:grid-cols-4", className)}>
      <MetadataItem
        label={t("envGroups.ownerLabel")}
        value={ownerName || group.ownerId}
        pending={ownerPending}
        title={group.ownerId ?? undefined}
      />
      <MetadataItem
        label={t("envGroups.environmentLabel")}
        value={
          environmentStatus === "loading"
            ? t("envGroups.environmentLookupLoading")
            : environmentStatus === "error"
              ? t("envGroups.environmentLookupFailed")
              : (environmentLabel ?? null)
        }
        status={environmentStatus}
      />
      <MetadataItem
        label={t("envGroups.createdAtLabel")}
        value={group.createdAt}
        timestamp
      />
      <MetadataItem
        label={t("envGroups.updatedAtLabel")}
        value={group.updatedAt}
        timestamp
      />
      {group.availability ? (
        <MetadataItem
          label={t("envGroups.availabilityLabel")}
          value={
            group.availability === "busy"
              ? t("envGroups.availabilityBusy")
              : t("envGroups.availabilityRepairRequired")
          }
        />
      ) : null}
    </dl>
  );
}

function MetadataItem({
  label,
  value,
  timestamp = false,
  status,
  pending = false,
  title,
}: {
  label: string;
  value: string | null;
  timestamp?: boolean;
  status?: EnvironmentLookupStatus;
  pending?: boolean;
  title?: string;
}) {
  return (
    <div className="min-w-0">
      <dt className="text-xs font-medium text-muted-foreground">{label}</dt>
      {/* A status or pending value keeps the same 16px single-line slot so the
          card never shifts when the lookup settles. */}
      {pending ? (
        <dd
          className="flex h-4 items-center"
          data-lookup-status="loading"
          aria-busy="true"
        >
          <Skeleton className="h-3 w-24 max-w-full" />
        </dd>
      ) : (
        <dd
          className={cn(
            "truncate font-mono text-xs",
            status && "text-muted-foreground",
          )}
          title={title ?? value ?? undefined}
          data-lookup-status={status}
        >
          {status === "loading" ? (
            <span role="status">{value}</span>
          ) : timestamp && value ? (
            <LocalDateTime value={value} fallback={value} />
          ) : (
            (value ?? "—")
          )}
        </dd>
      )}
    </div>
  );
}
