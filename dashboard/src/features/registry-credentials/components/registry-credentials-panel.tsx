import { useMemo, useRef, useState } from "react";
import { AlertTriangle, KeyRound, ShieldAlert } from "lucide-react";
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
import { isForbiddenError } from "@/common/lib/graphql-error";
import { useTranslations } from "@/common/hooks/use-translations";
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
import { REGISTRY_CREDENTIAL_COLUMNS } from "@/features/registry-credentials/lib/columns";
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
 * overflow menu. Where the table does not fit, below 640 px of card (a phone),
 * Render's stacked list draws the same rows instead; the switch is a container
 * query, so the server's markup is the one that stays.
 */
export function RegistryCredentialsPanel() {
  const { t } = useTranslations();
  const { credentials, loading, error, refetch } = useRegistryCredentials({
    withCreators: true,
    primed: true,
  });
  const { remove, deleting } = useDeleteRegistryCredential();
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
  const initialLoading = loading && credentials.length === 0;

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
  const rowProps = { onEdit: openEdit, onRemove: openRemove };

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
        {error ? (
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
            <div className="hidden @min-[640px]:block">
              <Table className="table-fixed">
                <colgroup>
                  {REGISTRY_CREDENTIAL_COLUMNS.map(({ key, width }) => (
                    <col key={key} className={width} />
                  ))}
                  <col className={REGISTRY_CREDENTIAL_ACTIONS_WIDTH} />
                </colgroup>
                <TableHeader>
                  <TableRow>
                    {REGISTRY_CREDENTIAL_COLUMNS.map(({ key, label }) => (
                      <SortableTableHead
                        key={key}
                        label={t(label)}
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
              className="@min-[640px]:hidden"
            >
              <div className="border-b px-2 py-2.5 text-sm">
                <SortHeaderButton
                  label={t("registryCredentials.colName")}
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
