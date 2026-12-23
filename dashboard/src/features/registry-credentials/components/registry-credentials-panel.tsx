import { useMemo, useRef, useState } from "react";
import { AlertTriangle, KeyRound, ShieldAlert } from "lucide-react";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
  CardContent,
} from "@/common/components/ui/card";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
} from "@/common/components/ui/table";
import {
  PanelCenteredState,
  TableActionsHead,
} from "@/common/components/panel-states";
import { Badge } from "@/common/components/ui/badge";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { useTranslations } from "@/common/hooks/use-translations";
import { usePersonalWorkspace } from "@/common/hooks/use-personal-workspace";
import {
  SortableTableHead,
  SortHeaderButton,
} from "@/features/projects/components/sortable-table-head";
import {
  nextSortState,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import { useRegistryCredentials } from "@/features/registry-credentials/hooks/use-registry-credentials";
import { useDeleteRegistryCredential } from "@/features/registry-credentials/hooks/use-delete-registry-credential";
import {
  REGISTRY_CREDENTIAL_ACTIONS_WIDTH,
  RegistryCredentialItem,
  RegistryCredentialRow,
} from "@/features/registry-credentials/components/registry-credential-row";
import { CreateRegistryCredentialDialog } from "@/features/registry-credentials/components/create-registry-credential-dialog";
import { EditRegistryCredentialDialog } from "@/features/registry-credentials/components/edit-registry-credential-dialog";
import { RemoveRegistryCredentialDialog } from "@/features/registry-credentials/components/remove-registry-credential-dialog";
import { RegistryCredentialsLoadingFrame } from "@/features/registry-credentials/components/registry-credentials-panel-skeleton";
import {
  fieldColumns,
  visibleColumns,
} from "@/features/registry-credentials/lib/columns";
import {
  DEFAULT_REGISTRY_CREDENTIAL_SORT,
  sortRegistryCredentials,
  type RegistryCredentialSortKey,
} from "@/features/registry-credentials/lib/sort";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";

/**
 * Workspace Settings → Container Registry Credentials (w2/m14; in Render's
 * place since w3/m305): a workspace's stored credentials for private external
 * image registries (Docker Hub, GHCR, GitLab Container Registry, ECR, etc.),
 * so an existing-image service can pull from a non-public, non-Zot source.
 *
 * The list is Render's DataTable (w1/222): its columns, sorted by Updated,
 * newest first, until a header is chosen, and each row's actions in an
 * overflow menu. Its first header carries the row count, each Registry cell
 * the registry's icon, and Created by is left out of the viewer's personal
 * workspace (w4/857). Where the table does not fit, below 640 px of card (a
 * phone), or 460 without Created by, Render's stacked list draws the same
 * rows instead; the switch is a container query, so the server's markup is
 * the one that stays.
 */
export function RegistryCredentialsPanel() {
  const { t } = useTranslations();
  const { credentials, loading, error, stale, refetch } =
    useRegistryCredentials({
      withCreators: true,
      primed: true,
    });
  const { remove, deleting } = useDeleteRegistryCredential();
  const { personal, loading: rosterLoading } = usePersonalWorkspace();
  const columns = visibleColumns(!personal);
  const breakpoint = personal
    ? STACK_BREAKPOINT.withoutCreatedBy
    : STACK_BREAKPOINT.withCreatedBy;
  const [sort, setSort] = useState<SortState<RegistryCredentialSortKey>>(
    DEFAULT_REGISTRY_CREDENTIAL_SORT,
  );
  const [editing, setEditing] = useState<RegistryCredentialView | null>(null);
  const [removing, setRemoving] = useState<RegistryCredentialView | null>(null);
  const rows = useMemo(
    () => sortRegistryCredentials(credentials, sort),
    [credentials, sort],
  );

  const forbidden = isForbiddenError(error);
  // A list waits for the roster too, which says whether Created by is drawn,
  // so the column never appears and then goes.
  const initialLoading = credentials.length === 0 ? loading : rosterLoading;

  async function handleRemove(
    entry: RegistryCredentialView,
    movedCount?: number,
  ) {
    const reason = await (movedCount
      ? remove(entry.id, entry.name, movedCount)
      : remove(entry.id, entry.name));
    if (reason === null) void refetch();
    return reason;
  }

  const directionFor = (key: RegistryCredentialSortKey) =>
    sort.key === key ? sort.direction : null;
  const sortBy = (key: RegistryCredentialSortKey) => () =>
    setSort((current) => nextSortState(current, key));
  // The row's menu trigger, which takes the focus back from either dialog.
  const returnFocusRef = useRef<HTMLElement | null>(null);
  function openEdit(
    entry: RegistryCredentialView,
    trigger: HTMLElement | null,
  ) {
    returnFocusRef.current = trigger;
    setEditing(entry);
  }
  function openRemove(
    entry: RegistryCredentialView,
    trigger: HTMLElement | null,
  ) {
    returnFocusRef.current = trigger;
    setRemoving(entry);
  }
  const rowProps = {
    fields: fieldColumns(columns),
    onEdit: openEdit,
    onRemove: openRemove,
  };
  const nameHeader = <NameHeader count={rows.length} />;

  return (
    <Card id="registry-credentials" className={SECTION_NAVIGATION_TARGET_CLASS}>
      <CardHeader>
        <CardTitle>{t("registryCredentials.title")}</CardTitle>
        <CardDescription>
          {t("registryCredentials.description")}
        </CardDescription>
        <CardAction>
          <CreateRegistryCredentialDialog onCreated={() => void refetch()} />
        </CardAction>
      </CardHeader>
      <CardContent>
        {stale ? <RefreshErrorNotice className="mb-4" /> : null}
        {error && !stale ? (
          <PanelCenteredState
            icon={forbidden ? <ShieldAlert /> : <AlertTriangle />}
            title={t(
              forbidden
                ? "registryCredentials.forbiddenTitle"
                : "registryCredentials.errorTitle",
            )}
            body={t(
              forbidden
                ? "registryCredentials.forbiddenBody"
                : "registryCredentials.errorBody",
            )}
          />
        ) : initialLoading ? (
          <RegistryCredentialsLoadingFrame />
        ) : credentials.length === 0 ? (
          <PanelCenteredState
            icon={<KeyRound />}
            title={t("registryCredentials.emptyTitle")}
            body={t("registryCredentials.emptyBody")}
          />
        ) : (
          <div className="@container">
            <div className={breakpoint.table}>
              <Table className="table-fixed">
                <colgroup>
                  {columns.map(({ key, width }) => (
                    <col key={key} className={width} />
                  ))}
                  <col className={REGISTRY_CREDENTIAL_ACTIONS_WIDTH} />
                </colgroup>
                <TableHeader>
                  <TableRow>
                    {columns.map(({ key, label }) => (
                      <SortableTableHead
                        key={key}
                        label={key === "name" ? nameHeader : t(label)}
                        sortDirection={directionFor(key)}
                        onSort={sortBy(key)}
                        className="whitespace-nowrap"
                      />
                    ))}
                    <TableActionsHead />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((entry) => (
                    <RegistryCredentialRow
                      key={entry.id}
                      entry={entry}
                      {...rowProps}
                    />
                  ))}
                </TableBody>
              </Table>
            </div>
            <div
              data-testid="registry-credentials-stacked"
              className={breakpoint.stacked}
            >
              <div className="border-b px-2 py-2.5 text-sm">
                <SortHeaderButton
                  label={nameHeader}
                  sortDirection={directionFor("name")}
                  onSort={sortBy("name")}
                />
              </div>
              <ul>
                {rows.map((entry) => (
                  <RegistryCredentialItem
                    key={entry.id}
                    entry={entry}
                    {...rowProps}
                  />
                ))}
              </ul>
            </div>
          </div>
        )}
        {editing ? (
          <EditRegistryCredentialDialog
            entry={editing}
            returnFocusRef={returnFocusRef}
            open
            onOpenChange={(open) => {
              if (!open) setEditing(null);
            }}
          />
        ) : null}
        {removing ? (
          <RemoveRegistryCredentialDialog
            entry={removing}
            credentials={credentials}
            removing={deleting === removing.id}
            returnFocusRef={returnFocusRef}
            onRemove={handleRemove}
            onClose={() => setRemoving(null)}
          />
        ) : null}
      </CardContent>
    </Card>
  );
}

/**
 * Where the table gives way to Render's stacked list: below 640 px of card,
 * or 460 once Created by's 180 px are left out, where Render's stacks below
 * 768 px of table, or 620 without Created by (its DataTable's `small` and
 * `smaller` breakpoints, w4/857). Each is written out whole for Tailwind.
 */
const STACK_BREAKPOINT = {
  withCreatedBy: {
    table: "hidden @min-[640px]:block",
    stacked: "@min-[640px]:hidden",
  },
  withoutCreatedBy: {
    table: "hidden @min-[460px]:block",
    stacked: "@min-[460px]:hidden",
  },
} as const;

/**
 * The Name header as Render's DataTable draws its first header: the title,
 * then the row count in a small neutral badge, whose words ("3 total rows")
 * a screen reader reads instead of the bare number. In a narrow column the
 * title is cut short and the count stays.
 */
function NameHeader({ count }: { count: number }) {
  const { t, i18n } = useTranslations();
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className="truncate">{t("registryCredentials.colName")}</span>
      <Badge
        variant="secondary"
        aria-hidden="true"
        data-testid="registry-credentials-row-count"
        className="h-4 rounded-sm px-1 py-0 text-[0.625rem] tabular-nums"
      >
        {count.toLocaleString(i18n.language)}
      </Badge>
      {/* Keeps the words apart from the title in its accessible name; a
          flex container draws no whitespace-only text. */}{" "}
      <span className="sr-only">
        {t("registryCredentials.rowCount", { count })}
      </span>
    </span>
  );
}
