import { useRef, useState } from "react";
import { Loader2, MoreHorizontal } from "lucide-react";
import { Card, CardContent } from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import {
  Table,
  TableBody,
  TableCell,
  TableRow,
} from "@/common/components/ui/table";
import { TabsContent } from "@/common/components/ui/tabs";
import { PanelTableHeader } from "@/common/components/panel-states";
import { useTranslations } from "@/common/hooks/use-translations";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { MemberIdentity } from "@/features/team/components/member-controls";
import {
  useOrganizationMembers,
  type OrganizationMember,
} from "@/features/organizations/hooks/use-organization-members";
import {
  useOrganizationMemberActions,
  type OrganizationRoleChange,
} from "@/features/organizations/hooks/use-organization-member-actions";
import { InviteOrganizationMemberDialog } from "@/features/organizations/components/invite-organization-member-dialog";
import { OrganizationInvitesTable } from "@/features/organizations/components/organization-invites-table";
import { OrganizationMemberDetailsDialog } from "@/features/organizations/components/organization-member-details-dialog";
import {
  PromoteMemberDialog,
  RemoveMemberDialog,
} from "@/features/organizations/components/organization-member-dialogs";
import {
  MEMBER_ROW_CLASS,
  OrganizationMembersCardHeader,
  OrganizationMembersFailed,
  OrganizationMembersForbidden,
  OrganizationMembersTabs,
  type OrganizationMembersTab,
} from "@/features/organizations/components/organization-members-frame";
import { OrganizationMembersTableFrame } from "@/features/organizations/components/organization-route-skeletons";
import {
  MEMBER_COLUMN_KEYS,
  ORGANIZATION_ROLE_LABEL_KEYS,
  toOrganizationRole,
  type OrganizationRole,
  type OrganizationWorkspace,
} from "@/features/organizations/types";

/** What an Owner's row menu can do to someone else's membership. */
interface MemberRowControls {
  /** Promote to owner is offered but disabled for a Guest. */
  promoteGuests: boolean;
  workspace: (id: string) => OrganizationWorkspace | undefined;
  changeRole: (change: OrganizationRoleChange) => void;
  promote: () => Promise<string | null>;
  remove: () => Promise<string | null>;
}

function MemberRow({
  member,
  busy,
  workspaceName,
  controls,
  onViewDetails,
}: {
  member: OrganizationMember;
  busy: boolean;
  workspaceName: (id: string) => string | undefined;
  /** An Owner's controls, on anyone's row but their own. */
  controls: MemberRowControls | null;
  onViewDetails: (opener: HTMLElement | null) => void;
}) {
  const { t } = useTranslations();
  const identity = member.email || member.userId;
  const role = toOrganizationRole(member.role);
  const guestWorkspace = member.workspaces[0];

  return (
    <TableRow className={MEMBER_ROW_CLASS}>
      <TableCell className="w-full max-w-0">
        <MemberIdentity
          identity={identity}
          isSelf={member.isSelf}
          avatar={
            <UserAvatar
              email={member.email}
              imageURL={member.avatarDownload?.url}
              size="small"
            />
          }
          details={{
            href: `#${member.userId}`,
            open: onViewDetails,
          }}
        />
      </TableCell>
      <TableCell>
        <span className="whitespace-nowrap text-sm">
          {role ? t(ORGANIZATION_ROLE_LABEL_KEYS[role]) : member.role}
        </span>
        {role === "GUEST" ? (
          <span className="mt-1 block text-xs text-muted-foreground">
            {guestWorkspace
              ? t("organizations.guestWorkspace", {
                  workspace: workspaceName(guestWorkspace) ?? guestWorkspace,
                })
              : t("organizations.guestNoWorkspace")}
          </span>
        ) : null}
      </TableCell>
      <TableCell className="text-right">
        <MemberRowMenu
          member={member}
          role={role}
          busy={busy}
          controls={controls}
          onViewDetails={onViewDetails}
        />
      </TableCell>
    </TableRow>
  );
}

/**
 * Render's row menu: View details on every row; then, for an Owner on anyone
 * else's, Promote to owner (which asks first; disabled for a Guest while the
 * org's login methods leave out email and password, as Render's is) or
 * Demote from owner (which does not), bex's Make guest or Make member (Render
 * makes Guests through its identity provider, which bex has not), and Remove
 * member behind Render's typed confirmation.
 */
function MemberRowMenu({
  member,
  role,
  busy,
  controls,
  onViewDetails,
}: {
  member: OrganizationMember;
  role: OrganizationRole | null;
  busy: boolean;
  controls: MemberRowControls | null;
  onViewDetails: (opener: HTMLElement | null) => void;
}) {
  const { t } = useTranslations();
  const [asked, setAsked] = useState<"promote" | "remove" | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const identity = member.email || member.userId;
  const dialog = (kind: "promote" | "remove") => ({
    open: asked === kind,
    onOpenChange: (open: boolean) => setAsked(open ? kind : null),
  });
  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            ref={trigger}
            variant="ghost"
            size="icon"
            disabled={busy}
            aria-label={t("organizations.memberActions", { identity })}
          >
            {busy ? <Loader2 className="animate-spin" /> : <MoreHorizontal />}
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={() => onViewDetails(trigger.current)}>
            {t("organizations.viewDetails")}
          </DropdownMenuItem>
          {controls ? (
            <>
              <DropdownMenuSeparator />
              {role === "OWNER" ? (
                <DropdownMenuItem
                  onSelect={() => controls.changeRole("demote")}
                >
                  {t("organizations.demoteItem")}
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem
                  disabled={role === "GUEST" && !controls.promoteGuests}
                  onSelect={() => setAsked("promote")}
                >
                  {t("organizations.promoteItem")}
                </DropdownMenuItem>
              )}
              {role === "MEMBER" ? (
                <DropdownMenuItem onSelect={() => controls.changeRole("guest")}>
                  {t("organizations.makeGuestItem")}
                </DropdownMenuItem>
              ) : role === "GUEST" ? (
                <DropdownMenuItem
                  onSelect={() => controls.changeRole("member")}
                >
                  {t("organizations.makeMemberItem")}
                </DropdownMenuItem>
              ) : null}
              <DropdownMenuItem
                variant="destructive"
                onSelect={() => setAsked("remove")}
              >
                {t("organizations.removeMemberItem")}
              </DropdownMenuItem>
            </>
          ) : null}
        </DropdownMenuContent>
      </DropdownMenu>
      {controls ? (
        <>
          <PromoteMemberDialog
            member={member}
            {...dialog("promote")}
            onConfirm={controls.promote}
          />
          <RemoveMemberDialog
            member={member}
            workspace={controls.workspace}
            {...dialog("remove")}
            onConfirm={controls.remove}
          />
        </>
      ) : null}
    </>
  );
}

/**
 * Org → Members (w7/m464), as Render's Members page (w10/m1108): Members and
 * Pending invites tabs. Owners, Members and Guests with their org role, a
 * Guest with the one workspace they belong to; an Owner invites (as Owner or
 * Member), changes anyone else's org role from the row menu, removes people
 * from the org, and cancels pending invites, each listed with its expiry. A
 * Guest is refused the list. Each row's menu, and its email (w1/160), open the
 * member's details (w1/m657): their workspaces and, for an Owner, their login
 * methods and 2FA.
 */
export function OrganizationMembersCard({
  organizationId,
  organizationName,
  role,
  allowedLoginMethods,
  workspaceName,
  workspace,
}: {
  organizationId: string;
  /** The org's name, which the invite dialog's title names. */
  organizationName: string;
  role: OrganizationRole | null;
  /** The org's allowed login methods ("pwd", "google"; [] allows any). */
  allowedLoginMethods: readonly string[];
  workspaceName: (id: string) => string | undefined;
  workspace: (id: string) => OrganizationWorkspace | undefined;
}) {
  const { t } = useTranslations();
  const isOwner = role === "OWNER";
  // The member whose details are open, and what opened them, which has the
  // focus back when they close.
  const [details, setDetails] = useState<{
    member: OrganizationMember;
    opener: HTMLElement | null;
  } | null>(null);
  const [tab, setTab] = useState<OrganizationMembersTab>("members");
  const { members, invites, loading, forbidden, failed } =
    useOrganizationMembers(organizationId, isOwner);
  const { changeRole, remove, cancelInvite, busy } =
    useOrganizationMemberActions(organizationId, workspaceName);
  // Render's page goes back to Members when the last invite goes.
  if (tab === "invites" && invites.length === 0) setTab("members");
  // Render disables a Guest's Promote to owner while the org allows login
  // methods and email and password is not one of them.
  const promoteGuests =
    allowedLoginMethods.length === 0 || allowedLoginMethods.includes("pwd");

  const controlsFor = (
    member: OrganizationMember,
  ): MemberRowControls | null => {
    // The caller's own org role and membership are another Owner's to change
    // (CANNOT_CHANGE_OWN_ROLE, CANNOT_REMOVE_SELF): Render's org Members menu
    // offers Promote and Demote on every row but your own.
    if (!isOwner || member.isSelf) return null;
    const identity = member.email || member.userId;
    return {
      promoteGuests,
      workspace,
      changeRole: (change) => void changeRole(member.userId, identity, change),
      // Render's promotion closes its dialog either way, a refusal in a toast.
      promote: async () => {
        await changeRole(member.userId, identity, "promote");
        return null;
      },
      remove: () => remove(member.userId, identity),
    };
  };

  return (
    <Card>
      <OrganizationMembersCardHeader
        action={
          isOwner ? (
            <InviteOrganizationMemberDialog
              organizationId={organizationId}
              organizationName={organizationName}
            />
          ) : null
        }
      />
      <CardContent className="space-y-6">
        {forbidden ? (
          <OrganizationMembersForbidden />
        ) : failed ? (
          <OrganizationMembersFailed />
        ) : loading ? (
          <OrganizationMembersTableFrame role={role} />
        ) : (
          <OrganizationMembersTabs
            value={tab}
            onValueChange={setTab}
            invitesDisabled={invites.length === 0}
          >
            <TabsContent value="members">
              <Table>
                <PanelTableHeader
                  columns={MEMBER_COLUMN_KEYS.map((key) => t(key))}
                />
                <TableBody>
                  {members.map((member) => (
                    <MemberRow
                      key={member.userId}
                      member={member}
                      busy={busy === member.userId}
                      workspaceName={workspaceName}
                      controls={controlsFor(member)}
                      onViewDetails={(opener) => setDetails({ member, opener })}
                    />
                  ))}
                </TableBody>
              </Table>
            </TabsContent>
            <TabsContent value="invites">
              <OrganizationInvitesTable
                invites={invites}
                canCancel={isOwner}
                onCancel={(invite) => cancelInvite(invite.id, invite.email)}
              />
            </TabsContent>
          </OrganizationMembersTabs>
        )}
      </CardContent>
      {details ? (
        <OrganizationMemberDetailsDialog
          organizationId={organizationId}
          member={details.member}
          canViewAuthStatus={isOwner}
          workspace={workspace}
          returnFocusTo={details.opener}
          onClose={() => setDetails(null)}
        />
      ) : null}
    </Card>
  );
}
