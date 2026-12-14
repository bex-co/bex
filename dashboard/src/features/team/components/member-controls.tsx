import { useId, type ReactNode } from "react";
import { Badge } from "@/common/components/ui/badge";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/common/components/ui/select";
import {
  Table,
  TableBody,
  TableCell,
  TableRow,
} from "@/common/components/ui/table";
import { PanelTableHeader } from "@/common/components/panel-states";
import { useTranslations } from "@/common/hooks/use-translations";

/*
 * The pieces a member table is built from, shared by a workspace's Team card
 * and an organization's Members card (w7/m464), which differ only in their
 * roles and copy.
 */

/**
 * A member's identity cell content: the full identity, wrapping at its own
 * break points (an email's hyphen or dot), since a phone has no hover to
 * reveal a truncation, then the "You" badge on the caller's own row and any
 * further badges (`children`), which wrap to their own line when they don't
 * fit beside the name.
 */
export function MemberIdentity({
  identity,
  isSelf,
  selfMarker = "badge",
  avatar,
  details,
  children,
}: {
  identity: string;
  isSelf: boolean;
  /** How the caller's own row says so: a "You" badge, or Render's Team
   *  table's muted "(you)" after the email (w10/m1107). */
  selfMarker?: "badge" | "suffix";
  /** The member's avatar before their name, as Render's members list draws
   *  it (w1/m648). */
  avatar?: ReactNode;
  /** Render's org Members table: the avatar and the underlined name are one
   *  link (`href="#<member id>"`) that opens the member's details in place. */
  details?: { href: string; open: (opener: HTMLElement) => void };
  children?: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
      {details ? (
        <a
          href={details.href}
          data-slot="member-details-link"
          className="inline-flex min-w-0 max-w-full items-center gap-2 rounded-sm"
          onClick={(event) => {
            event.preventDefault();
            details.open(event.currentTarget);
          }}
        >
          {/* The name names the link; an avatar's alt would repeat it. */}
          <span aria-hidden="true" className="flex shrink-0">
            {avatar}
          </span>
          <span className="min-w-0 break-words underline">{identity}</span>
        </a>
      ) : (
        <>
          {avatar}
          <span className="min-w-0 max-w-full break-words">{identity}</span>
        </>
      )}
      {isSelf && selfMarker === "suffix" ? (
        <span className="shrink-0 text-muted-foreground">
          {t("team.youSuffix")}
        </span>
      ) : isSelf ? (
        <Badge variant="secondary" className="shrink-0">
          {t("team.you")}
        </Badge>
      ) : null}
      {children}
    </div>
  );
}

/**
 * One role in a role picker: its name, with Render's description of the role
 * under it when `description` is given (its member-roles chunk, w10/m1107).
 * The option is named by the role alone and described by the sentence; a
 * picker that shows descriptions names the chosen role in its trigger itself
 * (`SelectValue`'s children), so the sentence stays in the list.
 */
export function RoleSelectItem({
  value,
  label,
  description,
}: {
  value: string;
  label: string;
  description?: string;
}) {
  const labelId = useId();
  const descriptionId = useId();
  if (!description) {
    return <SelectItem value={value}>{label}</SelectItem>;
  }
  return (
    <SelectItem
      value={value}
      textValue={label}
      aria-labelledby={labelId}
      aria-describedby={descriptionId}
    >
      <span className="flex min-w-0 flex-col gap-0.5">
        <span id={labelId}>{label}</span>
        <span
          id={descriptionId}
          className="text-xs whitespace-normal text-muted-foreground"
        >
          {description}
        </span>
      </span>
    </SelectItem>
  );
}

/** A member row's role dropdown over `roles`, each named by `label` and,
 *  when given, described by `description`. */
export function RoleSelect<R extends string>({
  value,
  roles,
  label,
  description,
  ariaLabel,
  disabled,
  onChange,
}: {
  value: R;
  roles: readonly R[];
  label: (role: R) => string;
  description?: (role: R) => string;
  ariaLabel: string;
  disabled?: boolean;
  onChange: (role: R) => void;
}) {
  return (
    <Select
      value={value}
      disabled={disabled}
      onValueChange={(next) => onChange(next as R)}
    >
      <SelectTrigger
        size="sm"
        className="w-[7.5rem] @md:w-[150px]"
        aria-label={ariaLabel}
      >
        <SelectValue>{description ? label(value) : undefined}</SelectValue>
      </SelectTrigger>
      <SelectContent
        className={description ? "w-60 max-w-[calc(100vw-2rem)]" : undefined}
      >
        {roles.map((role) => (
          <RoleSelectItem
            key={role}
            value={role}
            label={label(role)}
            description={description?.(role)}
          />
        ))}
      </SelectContent>
    </Select>
  );
}

/**
 * The pending-invite list under a member table: each invite's email, its role
 * as a badge, and its row actions. `actions` receives the id of the email's
 * element, for a button the email describes.
 */
export function PendingInvitesTable<I extends { id: string; email: string }>({
  title,
  columns,
  invites,
  roleLabel,
  actions,
}: {
  title: string;
  /** The email and role column labels. */
  columns: [string, string];
  invites: readonly I[];
  roleLabel: (invite: I) => string;
  actions: (invite: I, emailId: string) => ReactNode;
}) {
  const idPrefix = useId();
  return (
    <div className="space-y-2">
      <h3 className="text-sm font-medium text-muted-foreground">{title}</h3>
      <Table>
        <PanelTableHeader columns={columns} />
        <TableBody>
          {invites.map((invite) => {
            const emailId = `${idPrefix}-${invite.id}`;
            return (
              <TableRow key={invite.id}>
                <TableCell className="w-full max-w-0">
                  <span id={emailId} className="block break-words">
                    {invite.email}
                  </span>
                </TableCell>
                <TableCell>
                  <Badge variant="secondary">{roleLabel(invite)}</Badge>
                </TableCell>
                <TableCell className="text-right">
                  {actions(invite, emailId)}
                </TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </div>
  );
}
