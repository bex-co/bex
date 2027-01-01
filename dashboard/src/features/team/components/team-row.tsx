import {
  Loader2,
  MoreHorizontal,
  ShieldAlert,
  ShieldCheck,
} from "lucide-react";
import { TableCell, TableRow } from "@/common/components/ui/table";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatFromNow } from "@/common/lib/format";
import { UserAvatar } from "@/features/avatars/components/avatar";
import {
  MemberIdentity,
  RoleSelect,
} from "@/features/team/components/member-controls";
import {
  REMOVAL_ACTION_KEYS,
  rowActions,
  rowIdentity,
  rowKey,
  rowRole,
  type TeamRow,
  type TeamRowAction,
} from "@/features/team/lib/team-rows";
import {
  ROLES,
  type InviteView,
  type MemberView,
  type Role,
} from "@/features/team/types";

export interface TeamRowProps {
  row: TeamRow;
  /** Whether the caller manages members (an Admin): the role selects and the
   *  Remove and invite actions. Read-only rows otherwise. */
  canManage: boolean;
  /** The roles the workspace's plan lets a role select offer (w10/m1107). */
  assignableRoles: readonly Role[];
  /** The workspace has one member, so a member row has no menu: there is
   *  nobody else to remove, and its one Admin cannot leave (Render's rule). */
  soleMember: boolean;
  /** The workspace requires two-factor authentication (w22/m402): a member
   *  without it is flagged, since they cannot use the workspace until then. */
  requireTwoFactor?: boolean;
  /** A change to this row is in flight: its controls wait. */
  busy: boolean;
  onChangeRole: (role: Role) => void;
  onAction: (action: TeamRowAction) => void;
}

/**
 * One row of Render's Team table (w10/m1107): a member or a pending invite.
 *
 * A member shows their email (their usr- id when the email cannot be looked
 * up, never blank), "(you)" on the caller's own row, and the usr- id on a
 * muted line below (w6/m10); an Admin gets a role select over the plan's
 * roles, everyone else the role's name. A pending invite shows its email with
 * Render's "Pending invite" badge, whose tooltip says when it expires or
 * expired, and its role's name.
 *
 * The row's menu is Render's: your own row holds Leave workspace, another
 * member's Remove team member (for an Admin), and an invite Cancel invite,
 * after bex's Resend invite (w1/m33). A workspace with one member gives its
 * member rows no menu.
 *
 * While the workspace requires two-factor authentication (w22/m402), a member
 * with no second factor carries "2FA required, not enabled" in place of the
 * enrolled badge. An unresolved identity is not flagged: its `mfaEnabled` is an
 * honest false from a lookup miss, not a known absence of a factor.
 */
export function TeamRowView({
  row,
  canManage,
  assignableRoles,
  soleMember,
  requireTwoFactor = false,
  busy,
  onChangeRole,
  onAction,
}: TeamRowProps) {
  const { t } = useTranslations();
  const identity = rowIdentity(row);
  const actions = rowActions(row, canManage, soleMember);

  return (
    <TableRow>
      {/* w-full max-w-0: the identity column takes the width the role and
          action columns leave instead of squeezing them. Badges that don't
          fit beside the name wrap to their own line. */}
      <TableCell className="w-full max-w-0">
        {row.kind === "member" ? (
          <MemberCell
            member={row.member}
            identity={identity}
            requireTwoFactor={requireTwoFactor}
          />
        ) : (
          <MemberIdentity
            identity={identity}
            isSelf={false}
            avatar={<UserAvatar email={row.invite.email} size="small" />}
          >
            <PendingInviteBadge invite={row.invite} />
          </MemberIdentity>
        )}
      </TableCell>
      <TableCell>
        {row.kind === "member" && canManage ? (
          <RoleSelect
            id={rowKey(row)}
            value={row.member.role}
            roles={selectableRoles(assignableRoles, row.member.role)}
            label={(role) => t(`team.role.${role}`)}
            description={(role) => t(`team.roleDescription.${role}`)}
            ariaLabel={t("team.roleFor", { identity })}
            disabled={busy}
            onChange={onChangeRole}
          />
        ) : (
          <span className="whitespace-nowrap">
            {t(`team.role.${rowRole(row)}`)}
          </span>
        )}
      </TableCell>
      <TableCell className="text-right">
        {actions.length > 0 ? (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                disabled={busy}
                aria-label={t("team.rowActions", { identity })}
              >
                {busy ? (
                  <Loader2 className="animate-spin" />
                ) : (
                  <MoreHorizontal />
                )}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {actions.includes("resend") ? (
                <>
                  <DropdownMenuItem onSelect={() => onAction("resend")}>
                    {t("team.resendInvite")}
                  </DropdownMenuItem>
                  <DropdownMenuSeparator />
                </>
              ) : null}
              {actions.map((action) =>
                action === "resend" ? null : (
                  <DropdownMenuItem
                    key={action}
                    variant="destructive"
                    onSelect={() => onAction(action)}
                  >
                    {t(REMOVAL_ACTION_KEYS[action])}
                  </DropdownMenuItem>
                ),
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
      </TableCell>
    </TableRow>
  );
}

/** The plan's roles for a member's select, with the member's own role kept
 *  in place when the plan no longer offers it, so the select still names it. */
function selectableRoles(
  assignable: readonly Role[],
  current: Role,
): readonly Role[] {
  return ROLES.filter((role) => role === current || assignable.includes(role));
}

function MemberCell({
  member,
  identity,
  requireTwoFactor,
}: {
  member: MemberView;
  identity: string;
  requireTwoFactor: boolean;
}) {
  const { t } = useTranslations();
  const twoFactorMissing =
    requireTwoFactor && member.identityResolved && !member.mfaEnabled;
  return (
    <>
      <MemberIdentity
        identity={identity}
        isSelf={member.isSelf}
        selfMarker="suffix"
        avatar={
          <UserAvatar
            email={member.email}
            imageURL={member.avatarURL}
            size="small"
          />
        }
      >
        {!member.identityResolved ? (
          <Badge
            variant="outline"
            className="shrink-0 text-muted-foreground"
            title={t("team.identityUnresolvedTooltip")}
          >
            {t("team.identityUnresolved")}
          </Badge>
        ) : null}
        {member.mfaEnabled ? (
          <Badge
            variant="outline"
            className="shrink-0 gap-1 text-muted-foreground"
            title={t("team.mfaEnabledTooltip")}
          >
            <ShieldCheck className="size-3" aria-hidden />
            {t("team.mfaEnabled")}
          </Badge>
        ) : null}
        {twoFactorMissing ? (
          <Badge
            variant="outline"
            className="shrink-0 gap-1 border-destructive/50 text-destructive"
            title={t("team.twoFactorRequiredNotEnabledTooltip")}
          >
            <ShieldAlert className="size-3" aria-hidden />
            {t("team.twoFactorRequiredNotEnabled")}
          </Badge>
        ) : null}
      </MemberIdentity>
      {identity !== member.userId ? (
        <div
          className="truncate font-mono text-xs text-muted-foreground"
          title={member.userId}
        >
          {member.userId}
        </div>
      ) : null}
    </>
  );
}

/**
 * Render's "Pending invite" badge. Its tooltip says when the invite expires,
 * or that it expired ("Expires in 7 days", "Expired 2 days ago"), as Render's
 * does; the badge takes the focus so a keyboard reaches it too.
 */
function PendingInviteBadge({ invite }: { invite: InviteView }) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  const badge = (
    <Badge variant="secondary" className="shrink-0">
      {t("team.pendingInvite")}
    </Badge>
  );
  const when = formatFromNow(invite.expiresAt, {
    now,
    language: i18n.language,
    justNow: t("common.justNow"),
  });
  if (!when || !invite.expiresAt) return badge;
  const expired = Date.parse(invite.expiresAt) < now;
  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <span
          className="inline-flex shrink-0 rounded-md focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          // eslint-disable-next-line jsx-a11y-x/no-noninteractive-tabindex -- the badge is the tooltip's trigger, focusable so a keyboard reaches the expiry Render shows on hover
          tabIndex={0}
        >
          {badge}
        </span>
      </TooltipTrigger>
      <TooltipContent>
        <span suppressHydrationWarning>
          {t(expired ? "team.inviteExpired" : "team.inviteExpires", { when })}
        </span>
      </TooltipContent>
    </Tooltip>
  );
}
