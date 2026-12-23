import { useState } from "react";
import { EmailText } from "@/common/components/email-address";
import { MoreHorizontal } from "lucide-react";
import { InstantTooltip } from "@/common/components/instant-tooltip";
import { TableActionsHead } from "@/common/components/panel-states";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  Table,
  TableBody,
  TableCell,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatFromNow } from "@/common/lib/format";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import { nextSortState } from "@/features/projects/lib/resource-sort";
import { CancelInviteDialog } from "@/features/organizations/components/organization-member-dialogs";
import type { OrganizationInvite } from "@/features/organizations/hooks/use-organization-members";
import { MEMBER_ROW_CLASS } from "@/features/organizations/components/organization-members-frame";
import {
  DEFAULT_INVITE_SORT,
  sortInvites,
  type InviteSortKey,
} from "@/features/organizations/lib/invite-sort";
import { toOrganizationRole } from "@/features/organizations/types";

/**
 * The org Members page's Pending invites tab, as Render's draws it
 * (`Members-*` chunk, read 2026-12-14 for w10/m1108): each invite's email and
 * its Invite expiry (how long until it lapses, or since it did, with the
 * instant on hover), sorted by email first and sortable by either column, and
 * for an Owner a menu whose Cancel invite asks first. An invite makes a
 * Member, as Render's does (w10/072); one made earlier to be an Owner still
 * says so beside the email, as the members table marks an Owner.
 */
export function OrganizationInvitesTable({
  invites,
  canCancel,
  onCancel,
}: {
  invites: readonly OrganizationInvite[];
  canCancel: boolean;
  /** Null once cancelled, else the refusal. */
  onCancel: (invite: OrganizationInvite) => Promise<string | null>;
}) {
  const { t } = useTranslations();
  const [sort, setSort] = useState(DEFAULT_INVITE_SORT);
  const direction = (key: InviteSortKey) =>
    sort.key === key ? sort.direction : null;
  const sortBy = (key: InviteSortKey) =>
    setSort((current) => nextSortState(current, key));

  return (
    <Table>
      <TableHeader>
        <TableRow>
          <SortableTableHead
            label={t("organizations.colEmail")}
            sortDirection={direction("email")}
            onSort={() => sortBy("email")}
          />
          <SortableTableHead
            label={t("organizations.colInviteExpiry")}
            sortDirection={direction("expiry")}
            onSort={() => sortBy("expiry")}
          />
          <TableActionsHead />
        </TableRow>
      </TableHeader>
      <TableBody>
        {sortInvites(invites, sort).map((invite) => (
          <InviteRow
            key={invite.id}
            invite={invite}
            canCancel={canCancel}
            onCancel={() => onCancel(invite)}
          />
        ))}
      </TableBody>
    </Table>
  );
}

function InviteRow({
  invite,
  canCancel,
  onCancel,
}: {
  invite: OrganizationInvite;
  canCancel: boolean;
  onCancel: () => Promise<string | null>;
}) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  const [confirming, setConfirming] = useState(false);
  const expiry = formatFromNow(invite.expiresAt, {
    now,
    language: i18n.language,
    justNow: t("common.justNow"),
  });
  return (
    <TableRow className={MEMBER_ROW_CLASS}>
      <TableCell className="w-full max-w-0">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <EmailText className="min-w-0 max-w-full break-words">
            {invite.email}
          </EmailText>
          {toOrganizationRole(invite.role) === "OWNER" ? (
            <Badge variant="secondary" className="shrink-0">
              {t("organizations.roleOwner")}
            </Badge>
          ) : null}
        </div>
      </TableCell>
      <TableCell className="whitespace-nowrap text-sm">
        {invite.expiresAt && expiry ? (
          <InstantTooltip value={invite.expiresAt}>{expiry}</InstantTooltip>
        ) : (
          "—"
        )}
      </TableCell>
      <TableCell className="text-right">
        {canCancel ? (
          <>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t("organizations.inviteActions", {
                    email: invite.email,
                  })}
                >
                  <MoreHorizontal />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuItem
                  variant="destructive"
                  onSelect={() => setConfirming(true)}
                >
                  {t("organizations.cancelInvite")}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
            <CancelInviteDialog
              email={invite.email}
              open={confirming}
              onOpenChange={setConfirming}
              onConfirm={onCancel}
            />
          </>
        ) : null}
      </TableCell>
    </TableRow>
  );
}
