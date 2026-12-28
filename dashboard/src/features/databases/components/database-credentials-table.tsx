import { useState, type ReactNode } from "react";
import { Trash2 } from "lucide-react";
import { TableActionsHead } from "@/common/components/panel-states";
import { StackedField } from "@/common/components/stacked-field";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useTranslations } from "@/common/hooks/use-translations";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import { InstantLabel } from "@/common/components/instant-label";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import {
  DEFAULT_CREDENTIAL_SORT,
  sortCredentials,
  type CredentialSortKey,
} from "@/features/databases/lib/credential-sort";
import type { DatabaseCredentialView } from "@/features/databases/types";
import {
  CountedColumnTitle,
  SortableTableHead,
  SortHeaderButton,
} from "@/features/projects/components/sortable-table-head";
import {
  nextSortState,
  type SortState,
} from "@/features/projects/lib/resource-sort";

/**
 * Render's columns after Username, in its order, each as wide as its title in
 * the longest language (ru "Открытые подключения" at 204 px). Username takes
 * what is left, and below 700 px of card, where a generated username would no
 * longer fit it, the stacked list takes over.
 */
const FIELDS = [
  {
    key: "password",
    label: "databases.connPassword",
    width: "w-32",
    sortable: false,
  },
  {
    key: "openConnections",
    label: "databases.credentialOpenConnections",
    width: "w-51",
    sortable: true,
  },
  {
    key: "createdAt",
    label: "databases.credentialCreated",
    width: "w-24",
    sortable: true,
  },
] as const;

type FieldKey = (typeof FIELDS)[number]["key"];

export interface DatabaseCredentialsTableProps {
  credentials: readonly DatabaseCredentialView[];
  /** The first read is in flight: one row stands for the default credential
   *  every Postgres has (w4/681). */
  pending: boolean;
  /** Why the viewer may not delete a credential; undefined when they may. */
  disabledReason: string | undefined;
  onDelete: (username: string) => void;
}

/**
 * Render's credentials table (w6/470, read from its dashboard bundle
 * 2026-12-28): each username with the default's badge, a hidden password whose
 * tooltip says where to find it, its open connections, which say when an old
 * credential is safe to delete, and its age. Newest first until a header is
 * chosen. The default, which can't be deleted, has no delete button. Where the
 * table does not fit (a phone), Render's stacked list draws the same rows.
 */
export function DatabaseCredentialsTable({
  credentials,
  pending,
  disabledReason,
  onDelete,
}: DatabaseCredentialsTableProps) {
  const { t } = useTranslations();
  const [sort, setSort] = useState<SortState<CredentialSortKey>>(
    DEFAULT_CREDENTIAL_SORT,
  );
  const rows = sortCredentials(credentials, sort);
  const headerProps = (key: CredentialSortKey) => ({
    sortDirection: sort.key === key ? sort.direction : null,
    onSort: () => setSort((current) => nextSortState(current, key)),
  });
  const username = t("databases.accessCredentialName");
  const usernameTitle = pending ? (
    username
  ) : (
    <CountedColumnTitle title={username} count={rows.length} />
  );
  const deleteButton = (credential: DatabaseCredentialView) =>
    credential.default ? null : (
      <PermissionTooltip reason={disabledReason}>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t("databases.accessCredentialDelete", {
            name: credential.username,
          })}
          disabled={disabledReason !== undefined}
          onClick={() => onDelete(credential.username)}
        >
          <Trash2 />
        </Button>
      </PermissionTooltip>
    );

  return (
    <div className="@container">
      <div className="hidden @min-[700px]:block">
        <Table className="table-fixed">
          <colgroup>
            <col />
            {FIELDS.map(({ key, width }) => (
              <col key={key} className={width} />
            ))}
            <col className="w-12" />
          </colgroup>
          <TableHeader>
            <TableRow>
              <SortableTableHead
                label={usernameTitle}
                className="whitespace-nowrap"
                {...headerProps("username")}
              />
              {FIELDS.map((field) => (
                <SortableTableHead
                  key={field.key}
                  label={t(field.label)}
                  className="whitespace-nowrap"
                  {...(field.sortable ? headerProps(field.key) : undefined)}
                />
              ))}
              <TableActionsHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {pending ? (
              <TableRow
                aria-hidden
                data-preview="credential-row"
                className="h-12"
              >
                <TableCell>
                  <UsernameSkeleton />
                </TableCell>
                {FIELDS.map(({ key }) => (
                  <TableCell key={key}>{FIELD_SKELETON}</TableCell>
                ))}
                <TableCell />
              </TableRow>
            ) : null}
            {rows.map((credential) => {
              const values = fieldValues(credential);
              return (
                <TableRow key={credential.username} className="h-12">
                  <TableCell>
                    <Username credential={credential} truncate />
                  </TableCell>
                  {FIELDS.map(({ key }) => (
                    <TableCell key={key}>{values[key]}</TableCell>
                  ))}
                  <TableCell className="text-right">
                    {deleteButton(credential)}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </div>
      <div data-testid="credentials-stacked" className="@min-[700px]:hidden">
        <div className="border-b px-2 py-2.5 text-sm">
          <SortHeaderButton
            label={usernameTitle}
            {...headerProps("username")}
          />
        </div>
        <ul>
          {pending ? (
            <li aria-hidden data-preview="credential-row">
              <div className="flex min-h-12 items-center px-2">
                <UsernameSkeleton />
              </div>
              <StackedFields
                values={{
                  password: FIELD_SKELETON,
                  openConnections: FIELD_SKELETON,
                  createdAt: FIELD_SKELETON,
                }}
              />
            </li>
          ) : null}
          {rows.map((credential) => (
            <li key={credential.username} className="border-b last:border-b-0">
              <div className="flex min-h-12 items-center justify-between gap-2 pl-2">
                <Username credential={credential} />
                {deleteButton(credential)}
              </div>
              <StackedFields values={fieldValues(credential)} />
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

function fieldValues(
  credential: DatabaseCredentialView,
): Record<FieldKey, ReactNode> {
  return {
    password: <HiddenPassword isDefault={credential.default} />,
    openConnections: <OpenConnections count={credential.openConnections} />,
    createdAt: <InstantLabel value={credential.createdAt} direction="past" />,
  };
}

function StackedFields({ values }: { values: Record<FieldKey, ReactNode> }) {
  const { t } = useTranslations();
  return (
    <dl className="px-2 pb-3 text-sm">
      {FIELDS.map(({ key, label }) => (
        <StackedField key={key} label={t(label)}>
          {values[key]}
        </StackedField>
      ))}
    </dl>
  );
}

/** A username takes up to 63 characters: the table cuts it short, the stacked
 *  list wraps it. */
function Username({
  credential,
  truncate = false,
}: {
  credential: DatabaseCredentialView;
  truncate?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span
        className={cn(
          "text-sm",
          truncate ? "truncate" : "min-w-0 font-medium break-words",
        )}
        title={truncate ? credential.username : undefined}
      >
        {credential.username}
      </span>
      {credential.default ? (
        <Badge variant="secondary">
          {t("databases.accessCredentialDefault")}
        </Badge>
      ) : null}
    </span>
  );
}

/**
 * Render's twelve dots, whose tooltip says where the password is. bex keeps an
 * earlier credential's password but shows it nowhere, so its tooltip does not
 * say, as Render's does, that it is not stored. A tap opens the tooltip too,
 * as a touch screen has no hover.
 */
function HiddenPassword({ isDefault }: { isDefault: boolean }) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const section = t("databases.connTitle");
  return (
    <Tooltip open={open} onOpenChange={setOpen}>
      <TooltipTrigger
        type="button"
        aria-label={
          isDefault
            ? t("databases.credentialPasswordDefault", { section })
            : t("databases.credentialPasswordOther")
        }
        className="focus-visible:outline-ring rounded-sm font-mono text-sm focus-visible:outline-2 focus-visible:outline-offset-2"
        onClick={(event) => {
          // Opens on a tap; the trigger's own click would close it.
          event.preventDefault();
          setOpen(true);
        }}
      >
        <span aria-hidden="true">{"•".repeat(12)}</span>
      </TooltipTrigger>
      {/* On a phone's width the sentence wraps instead of leaving the screen. */}
      <TooltipContent
        collisionPadding={8}
        className="max-w-(--radix-tooltip-content-available-width)"
      >
        {isDefault
          ? withNodes(
              { section: <strong className="font-semibold">{section}</strong> },
              (values) => t("databases.credentialPasswordDefault", values),
            )
          : t("databases.credentialPasswordOther")}
      </TooltipContent>
    </Tooltip>
  );
}

function OpenConnections({
  count,
}: {
  count: DatabaseCredentialView["openConnections"];
}) {
  const { i18n } = useTranslations();
  if (count === undefined) return <Skeleton className="h-5 w-8" />;
  if (count === null) return "—";
  return (
    <span className="tabular-nums">{count.toLocaleString(i18n.language)}</span>
  );
}

function UsernameSkeleton() {
  return (
    <div className="flex min-w-0 items-center gap-2">
      <Skeleton className="h-5 w-40 max-w-full" />
      <Skeleton className="h-[22px] w-14 shrink-0" />
    </div>
  );
}

const FIELD_SKELETON = <Skeleton className="h-5 w-16" />;
