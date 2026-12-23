import { useRef, type ReactNode } from "react";
import { MoreHorizontal } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { TableRow, TableCell } from "@/common/components/ui/table";
import { RelativeAge } from "@/common/components/relative-time";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { useMemberAvatarURL } from "@/features/avatars/hooks/use-member-avatar";
import { registryLabel } from "@/features/registry-credentials/lib/registries";
import type {
  FieldColumn,
  FieldKey,
} from "@/features/registry-credentials/lib/columns";
import { RegistryIcon } from "@/features/registry-credentials/components/registry-icon";
import type { RegistryCredentialView } from "@/features/registry-credentials/types";

/** The overflow menu's column: its 32 px button and the cell's sides. */
export const REGISTRY_CREDENTIAL_ACTIONS_WIDTH = "w-12";

/** The table cell's own classes: the times muted, as bex's other lists. */
const FIELD_CELL_CLASS: Record<FieldKey, string> = {
  registry: "text-sm",
  createdByEmail: "",
  createdAt: "text-muted-foreground truncate text-sm",
  updatedAt: "text-muted-foreground truncate text-sm",
};

function fieldValues(
  entry: RegistryCredentialView,
): Record<FieldKey, ReactNode> {
  return {
    registry: <RegistryName entry={entry} />,
    createdByEmail: <CreatedBy email={entry.createdByEmail} />,
    createdAt: <RelativeAge value={entry.createdAt} />,
    updatedAt: <RelativeAge value={entry.updatedAt} />,
  };
}

export interface RegistryCredentialRowProps {
  entry: RegistryCredentialView;
  /** The columns after Name the viewer sees (`fieldColumns`). */
  fields: readonly FieldColumn[];
  /** Each receives the menu's trigger, which takes the focus back when the
   *  dialog it opens closes: the menu item that opened it is gone by then. */
  onEdit: (entry: RegistryCredentialView, trigger: HTMLElement | null) => void;
  onRemove: (
    entry: RegistryCredentialView,
    trigger: HTMLElement | null,
  ) => void;
}

/** One credential in the table: each cell on one line, a long value cut short. */
export function RegistryCredentialRow({
  entry,
  fields,
  onEdit,
  onRemove,
}: RegistryCredentialRowProps) {
  const values = fieldValues(entry);
  return (
    <TableRow>
      <TableCell className="truncate text-sm" title={entry.name}>
        {entry.name}
      </TableCell>
      {fields.map(({ key }) => (
        <TableCell key={key} className={FIELD_CELL_CLASS[key]}>
          {values[key]}
        </TableCell>
      ))}
      <TableCell className="text-right">
        <RegistryCredentialMenu
          entry={entry}
          onEdit={onEdit}
          onRemove={onRemove}
        />
      </TableCell>
    </TableRow>
  );
}

/**
 * One credential in Render's stacked list, which its DataTable draws when the
 * table does not fit (a phone): the name over the overflow menu's row, then
 * each other column as a label and its value. The name wraps here, as
 * Render's does.
 */
export function RegistryCredentialItem({
  entry,
  fields,
  onEdit,
  onRemove,
}: RegistryCredentialRowProps) {
  const { t } = useTranslations();
  const values = fieldValues(entry);
  return (
    <li className="border-b last:border-b-0">
      <div className="flex items-center justify-between gap-2">
        <p className="min-w-0 px-2 py-3 text-sm font-medium break-words">
          {entry.name}
        </p>
        <RegistryCredentialMenu
          entry={entry}
          onEdit={onEdit}
          onRemove={onRemove}
        />
      </div>
      <dl className="px-2 pb-3 text-sm">
        {fields.map(({ key, label }) => (
          <StackedField key={key} label={t(label)}>
            {values[key]}
          </StackedField>
        ))}
      </dl>
    </li>
  );
}

function StackedField({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-10 items-center gap-x-4 border-b py-2 last:border-b-0">
      <dt className="text-muted-foreground w-28 shrink-0 text-xs font-medium break-words">
        {label}
      </dt>
      <dd className="min-w-0 flex-1 break-words">{children}</dd>
    </div>
  );
}

/**
 * The row's actions in Render's place, an overflow menu: bex's Edit, then
 * Render's Remove.
 */
function RegistryCredentialMenu({
  entry,
  onEdit,
  onRemove,
}: Omit<RegistryCredentialRowProps, "fields">) {
  const { t } = useTranslations();
  const triggerRef = useRef<HTMLButtonElement>(null);
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={triggerRef}
          variant="ghost"
          size="icon-sm"
          aria-label={t("registryCredentials.actions", { name: entry.name })}
        >
          <MoreHorizontal />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem onSelect={() => onEdit(entry, triggerRef.current)}>
          {t("registryCredentials.edit")}
        </DropdownMenuItem>
        <DropdownMenuItem
          variant="destructive"
          onSelect={() => onRemove(entry, triggerRef.current)}
        >
          {t("registryCredentials.remove")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

/**
 * Render's Registry cell (its `GitRepoURL` chunk, w4/857): the registry's
 * icon in a 20 px box, then its label, or a self-hosted registry's host, cut
 * short.
 */
function RegistryName({ entry }: { entry: RegistryCredentialView }) {
  const label = registryLabel(entry);
  return (
    <span className="flex min-w-0 items-center">
      <span className="mr-1 inline-flex w-5 shrink-0">
        <RegistryIcon registry={entry.registry} />
      </span>
      <span className="truncate" title={label}>
        {label}
      </span>
    </span>
  );
}

/**
 * Render's "Created by" cell: the creator's avatar at `small` (20 px) and
 * their email, cut short with the whole email as its title. The image is the
 * current member's upload, looked up by email in the roster the page already
 * reads, else their Gravatar, else their monogram; no person known reads "—".
 */
function CreatedBy({ email }: { email: string | null }) {
  const avatarURL = useMemberAvatarURL(email);
  if (!email) {
    return <span className="text-muted-foreground text-sm">—</span>;
  }
  return (
    <span className="flex min-w-0 items-center gap-1 text-sm">
      <UserAvatar email={email} imageURL={avatarURL} size="small" />
      <EmailText className="truncate" title={email}>
        {email}
      </EmailText>
    </span>
  );
}
