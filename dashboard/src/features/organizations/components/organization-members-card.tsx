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
import { Badge } from "@/common/components/ui/badge";
import { useTranslations } from "@/common/hooks/use-translations";
import { nextSortState } from "@/features/projects/lib/resource-sort";
import { UserAvatar } from "@/features/avatars/components/avatar";
import {
  MemberIdentity,
  MemberSearchField,
  MemberSearchNoMatches,
} from "@/features/team/components/member-controls";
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
  OrganizationMembersTableHeader,
  OrganizationMembersTabs,
  type OrganizationMembersTab,
} from "@/features/organizations/components/organization-members-frame";
import { OrganizationMembersTableFrame } from "@/features/organizations/components/organization-route-skeletons";
import {
  DEFAULT_MEMBER_SORT,
  memberIdentity,
  searchMembers,
  sortMembers,
} from "@/features/organizations/lib/member-sort";
import {
  organizationRoleBadgeKey,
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

/**
 * A Members tab row, as Render's: the email (the link to the member's
 * details) with a muted "(you)" on your own row and an Owner or Guest badge,
 * then how many of the org's workspaces the member is in.
 */
function MemberRow({
  member,
  busy,
  controls,
  onViewDetails,
}: {
  member: OrganizationMember;
  busy: boolean;
  /** An Owner's controls, on anyone's row but their own. */
  controls: MemberRowControls | null;
  onViewDetails: (opener: HTMLElement | null) => void;
}) {
  const { t } = useTranslations();
  const role = toOrganizationRole(member.role);
  const badge = organizationRoleBadgeKey(role);

  return (
    <TableRow className={MEMBER_ROW_CLASS}>
      <TableCell className="w-full max-w-0">
        <MemberIdentity
          identity={memberIdentity(member)}
          isSelf={member.isSelf}
          selfMarker="suffix"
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
        >
          {badge ? (
            <Badge variant="secondary" className="shrink-0">
              {t(badge)}
            </Badge>
          ) : null}
        </MemberIdentity>
      </TableCell>
      <TableCell className="whitespace-nowrap text-sm tabular-nums">
        {member.workspaces.length}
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
  const identity = memberIdentity(member);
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
 * Pending invites tabs. The Members tab is Render's table (w10/075): searched
 * on the email, sorted by Member email or Workspaces, an Owner and a Guest
 * badged beside the email. An Owner invites, changes anyone else's org role
 * from the row menu, removes people from the org, and cancels pending
 * invites, each listed with its expiry. A Guest is refused the list. Each
 * row's menu, and its email (w1/160), open the member's details (w1/m657):
 * their workspaces and, for an Owner, their login methods and 2FA.
 */
export function OrganizationMembersCard({
  organizationId,
  organizationName,
  role,
  allowedLoginMethods,
  workspaceName,
  workspace,
  viewerWorkspaces,
}: {
  organizationId: string;
  /** The org's name, which the invite dialog's title names. */
  organizationName: string;
  role: OrganizationRole | null;
  /** The org's allowed login methods ("pwd", "google"; [] allows any). */
  allowedLoginMethods: readonly string[];
  workspaceName: (id: string) => string | undefined;
  workspace: (id: string) => OrganizationWorkspace | undefined;
  /** How many of the org's workspaces the caller is in, which their own
   *  row's frame shows while the list loads. */
  viewerWorkspaces: number;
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
  const [search, setSearch] = useState("");
  const searchField = useRef<HTMLInputElement>(null);
  const [sort, setSort] = useState(DEFAULT_MEMBER_SORT);
  const { members, invites, loading, forbidden, failed } =
    useOrganizationMembers(organizationId, isOwner);
  const shown = sortMembers(searchMembers(members, search), sort);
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
    const identity = memberIdentity(member);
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
          <OrganizationMembersTableFrame
            role={role}
            workspaces={viewerWorkspaces}
          />
        ) : (
          <OrganizationMembersTabs
            value={tab}
            onValueChange={setTab}
            invitesDisabled={invites.length === 0}
          >
            <TabsContent value="members" className="space-y-6">
              <MemberSearchField
                ref={searchField}
                value={search}
                onChange={setSearch}
              />
              {shown.length > 0 ? (
                <Table>
                  <OrganizationMembersTableHeader
                    sort={sort}
                    onSort={(key) =>
                      setSort((current) => nextSortState(current, key))
                    }
                  />
                  <TableBody>
                    {shown.map((member) => (
                      <MemberRow
                        key={member.userId}
                        member={member}
                        busy={busy === member.userId}
                        controls={controlsFor(member)}
                        onViewDetails={(opener) =>
                          setDetails({ member, opener })
                        }
                      />
                    ))}
                  </TableBody>
                </Table>
              ) : members.length > 0 ? (
                // Render's Reset search clears the field and returns to it.
                <MemberSearchNoMatches
                  actionLabel={t("team.resetSearch")}
                  onAction={() => {
                    setSearch("");
                    searchField.current?.focus();
                  }}
                />
              ) : null}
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
