import { useMemo, useRef, useState } from "react";
import { AlertTriangle, Users } from "lucide-react";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
} from "@/common/components/ui/card";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  BillingPaywallFooter,
  PaywallCardContent,
} from "@/common/components/billing-paywall";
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
import { PaginationBar } from "@/common/components/pagination-bar";
import { controlAfter, useFocusNext } from "@/common/hooks/use-focus-next";
import { usePagination } from "@/common/hooks/use-pagination";
import { useTranslations } from "@/common/hooks/use-translations";
import { TOUCH_TARGET_HEIGHT } from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import {
  nextSortState,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import { usePaymentMethodRemoved } from "@/features/usage/hooks/use-payment-method-removed";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { UpgradePlanLink } from "@/features/workspaces/components/upgrade-plan-link";
import { proFeaturesPlan } from "@/features/workspaces/types";
import { useTeam } from "@/features/team/hooks/use-team";
import { useChangeRole } from "@/features/team/hooks/use-change-role";
import { useRemoveMember } from "@/features/team/hooks/use-remove-member";
import { useResendInvite } from "@/features/team/hooks/use-resend-invite";
import { useLeaveWorkspace } from "@/features/team/hooks/use-leave-workspace";
import { TeamRowView } from "@/features/team/components/team-row";
import {
  MemberSearchField,
  MemberSearchNoMatches,
} from "@/features/team/components/member-controls";
import {
  LastAdminDialog,
  RoleChangeDialog,
} from "@/features/team/components/role-change-dialog";
import {
  TeamRemovalDialog,
  type TeamRemoval,
} from "@/features/team/components/team-removal-dialog";
import { isLastAdmin, roleChangeStep } from "@/features/team/lib/role-change";
import {
  DEFAULT_TEAM_SORT,
  TEAM_PAGE_SIZES,
  invitableSearch,
  rowKey,
  searchTeamRows,
  sortTeamRows,
  teamRows,
  type TeamRow,
  type TeamRowAction,
  type TeamSortKey,
} from "@/features/team/lib/team-rows";
import type { MemberView, Role } from "@/features/team/types";
import { InviteMemberDialog } from "@/features/team/components/invite-member-dialog";
import { TeamMembersSkeleton } from "@/features/team/components/team-panel-skeleton";

const PAGING = { sizes: TEAM_PAGE_SIZES };

/**
 * Settings → Team (w4/m12): the workspace's members and pending invites in
 * Render's one table (w10/m1107): searched by email, sorted by Member email or
 * Role, paged past ten rows, each row with Render's menu (Leave workspace on
 * your own, Remove team member, Resend and Cancel invite) and its dialogs. The
 * docs/ADR012-auth.md role matrix is enforced server-side; this surface
 * reflects it: a non-admin sees the members read-only (the invite, role and
 * remove controls hide when the admin-only invites query is forbidden) and
 * keeps Leave workspace on their own row.
 *
 * The workspace managed here is the *switcher's* selection (WorkspaceProvider,
 * w6/m14), the same fix the audit log got (use-audit-log.ts): it used to come
 * from `useCurrentWorkspace()`, which always returned the account's first
 * workspace, so after a switch this page kept managing the wrong members.
 *
 * A role chosen in a row's select goes through Render's steps
 * (roleChangeStep, w10/m1106): the only Admin gets the last-Admin dialog,
 * another member's change below Admin applies at once, and your own row or a
 * promotion to Admin asks first. The role selects and the invite dialog offer
 * only the roles the plan allows (`assignableRoles`, w10/m1107).
 *
 * A Hobby workspace's section is Render's upgrade wall (w10/081): the members
 * are drawn dimmed and inert, Invite is gone, and {@link TeamHobbyWall} offers
 * the Pro plan along the card's bottom edge.
 */
export function TeamPanel() {
  const { t } = useTranslations();
  const { currentWorkspaceId: workspaceId, currentWorkspace } = useWorkspace();
  const {
    members,
    invites,
    seats,
    assignableRoles,
    loading,
    error,
    canManage,
    refetch,
  } = useTeam(workspaceId, { primed: true });
  const { changeRole, changing } = useChangeRole(
    workspaceId ?? "",
    currentWorkspace?.name,
  );
  const { removeMember, revokeInvite, removing } = useRemoveMember(
    workspaceId ?? "",
    currentWorkspace?.name,
  );
  const { resendInvite, resending } = useResendInvite(workspaceId ?? "");
  const { leave, busy: leaving } = useLeaveWorkspace(workspaceId ?? "");

  const [search, setSearch] = useState("");
  const box = useRef<HTMLInputElement>(null);
  const [sort, setSort] = useState<SortState<TeamSortKey>>(DEFAULT_TEAM_SORT);
  // The change or removal awaiting Render's dialog. Kept after the dialog
  // closes so its text stays put while it animates out.
  const [roleChange, setRoleChange] = useState<{
    member: MemberView;
    role: Role;
  } | null>(null);
  const [roleChangeOpen, setRoleChangeOpen] = useState(false);
  const [lastAdmin, setLastAdmin] = useState<{
    open: boolean;
    action: "update-role" | "leave";
  }>({ open: false, action: "update-role" });
  const [removal, setRemoval] = useState<TeamRemoval | null>(null);
  const [removalOpen, setRemovalOpen] = useState(false);
  const [inviteOpen, setInviteOpen] = useState(false);
  const [inviteEmails, setInviteEmails] = useState<string[] | undefined>();

  const focusRoleList = useFocusNext();
  const focusSuccessor = useFocusNext();

  const roleLabel = (role: Role) => t(`team.role.${role}`);
  // Only an Admin reads the invites, so a member's table lists members.
  const rows = useMemo(
    () => teamRows(members, canManage ? invites : []),
    [members, invites, canManage],
  );
  const shown = sortTeamRows(searchTeamRows(rows, search), sort, roleLabel);
  const { pageRows, resetPageIndex, bar } = usePagination(shown, PAGING);
  const admins = members.filter((m) => m.role === "ADMIN").length;
  const soleMember = members.length === 1;
  // Render's `owner.tier === TIER1`, whatever the caller's role.
  const hobbyWall =
    currentWorkspace != null && !proFeaturesPlan(currentWorkspace.plan);
  const canInvite = canManage && !hobbyWall;
  const searchedEmail = canInvite ? invitableSearch(search) : null;

  const initialLoading = loading && members.length === 0;

  // A new search or sort starts again on the first page, as Render's does.
  function searchFor(value: string) {
    setSearch(value);
    resetPageIndex();
  }
  function sortBy(key: TeamSortKey) {
    setSort((current) => nextSortState(current, key));
    resetPageIndex();
  }
  const sortDirection = (key: TeamSortKey) =>
    sort.key === key ? sort.direction : null;

  function openInvite(emails?: string[]) {
    setInviteEmails(emails);
    setInviteOpen(true);
  }

  /** A member's role list is off while the change is saved, and has the focus
   *  once it is on again (w3-routine/368). The refetch can then take the row to
   *  another page, when the table is sorted by role: the focus goes on to the
   *  row that came in its place. */
  function keepFocusOnRole(member: MemberView) {
    const id = rowKey({ kind: "member", member });
    const list = document.getElementById(id);
    if (!list) return;
    const after = controlAfter(list);
    focusRoleList(() => document.getElementById(id));
    focusSuccessor(() =>
      list.isConnected ? null : (document.getElementById(id) ?? after()),
    );
  }

  async function applyRoleChange(member: MemberView, role: Role) {
    if (await changeRole(member, role)) await refetch();
  }
  function handleChangeRole(member: MemberView, role: Role) {
    if (role === member.role) return;
    switch (roleChangeStep(member, role, admins)) {
      case "last-admin":
        setLastAdmin({ open: true, action: "update-role" });
        return;
      case "apply":
        // A dialog gives the focus back itself.
        keepFocusOnRole(member);
        void applyRoleChange(member, role);
        return;
      case "confirm":
        setRoleChange({ member, role });
        setRoleChangeOpen(true);
    }
  }

  function handleAction(row: TeamRow, action: TeamRowAction) {
    if (row.kind === "invite") {
      if (action === "resend") {
        // No refetch: the resend mutation returns the whole WorkspaceInvite
        // keyed by id, so the refreshed expiry merges into its row.
        void resendInvite(row.invite.id);
        return;
      }
      setRemoval({ kind: "cancel-invite", invite: row.invite });
    } else if (isLastAdmin(row.member, admins)) {
      // Render's `isLastAdmin`: the only Admin cannot leave (or be removed).
      setLastAdmin({ open: true, action: "leave" });
      return;
    } else {
      setRemoval({
        kind: action === "leave" ? "leave" : "remove",
        member: row.member,
      });
    }
    setRemovalOpen(true);
  }

  async function confirmRemoval(asked: TeamRemoval): Promise<string | null> {
    switch (asked.kind) {
      case "leave":
        return leave();
      case "remove": {
        const failure = await removeMember(asked.member);
        if (!failure) await refetch();
        return failure;
      }
      case "cancel-invite": {
        const failure = await revokeInvite(asked.invite);
        if (!failure) await refetch();
        return failure;
      }
    }
  }

  function rowBusy(row: TeamRow): boolean {
    if (row.kind === "invite") {
      return removing === row.invite.id || resending === row.invite.id;
    }
    return (
      changing === row.member.userId ||
      removing === row.member.userId ||
      (row.member.isSelf && leaving)
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex min-h-5 items-center gap-2">
          {t("team.title")}
          {seats ? (
            <span className="text-sm font-normal text-muted-foreground tabular-nums">
              {seats.limit > 0
                ? t("team.seatUsage", {
                    used: seats.used,
                    limit: seats.limit,
                  })
                : t("team.seatCount", { count: seats.used })}
            </span>
          ) : null}
        </CardTitle>
        <CardDescription>{t("team.description")}</CardDescription>
        {canInvite && workspaceId ? (
          <CardAction>
            <InviteMemberDialog
              workspaceId={workspaceId}
              // The seats left gate Send before the server's cap refuses it.
              seats={seats}
              roles={assignableRoles}
              open={inviteOpen}
              onOpenChange={(next) => {
                setInviteOpen(next);
                if (!next) setInviteEmails(undefined);
              }}
              initialEmails={inviteEmails}
              onInvited={() => void refetch()}
            />
          </CardAction>
        ) : null}
      </CardHeader>
      <PaywallCardContent gated={hobbyWall} className="space-y-6">
        {error && members.length > 0 ? <RefreshErrorNotice /> : null}
        {error && members.length === 0 ? (
          <PanelCenteredState
            icon={<AlertTriangle />}
            title={t("team.errorTitle")}
            body={t("team.errorBody")}
          />
        ) : initialLoading ? (
          <TeamMembersSkeleton canManage={canManage} />
        ) : (
          <>
            <MemberSearchField ref={box} value={search} onChange={searchFor} />

            {rows.length === 0 ? (
              <PanelCenteredState
                icon={<Users />}
                title={t("team.emptyTitle")}
                body={t("team.emptyBody")}
              />
            ) : shown.length === 0 ? (
              // Render's empty search: Invite <email> when the search is an
              // address, else Reset search.
              <MemberSearchNoMatches
                actionLabel={
                  searchedEmail
                    ? t("team.inviteSearched", { email: searchedEmail })
                    : t("team.resetSearch")
                }
                onAction={() => {
                  if (searchedEmail) {
                    openInvite([searchedEmail]);
                  } else {
                    searchFor("");
                    box.current?.focus();
                  }
                }}
              />
            ) : (
              <div className="space-y-4">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <SortableTableHead
                        label={t("team.colMember")}
                        sortDirection={sortDirection("email")}
                        onSort={() => sortBy("email")}
                      />
                      <SortableTableHead
                        label={t("team.colRole")}
                        sortDirection={sortDirection("role")}
                        onSort={() => sortBy("role")}
                      />
                      <TableActionsHead />
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {pageRows.map((row) => (
                      <TeamRowView
                        key={rowKey(row)}
                        row={row}
                        canManage={canManage}
                        assignableRoles={assignableRoles}
                        soleMember={soleMember}
                        requireTwoFactor={currentWorkspace?.requireTwoFactor}
                        busy={rowBusy(row)}
                        onChangeRole={(role) => {
                          if (row.kind === "member") {
                            handleChangeRole(row.member, role);
                          }
                        }}
                        onAction={(action) => handleAction(row, action)}
                      />
                    ))}
                  </TableBody>
                </Table>
                {bar ? <PaginationBar {...bar} /> : null}
              </div>
            )}
          </>
        )}
        <RoleChangeDialog
          open={roleChangeOpen}
          change={roleChange}
          onOpenChange={setRoleChangeOpen}
          onConfirm={() => {
            if (roleChange)
              void applyRoleChange(roleChange.member, roleChange.role);
          }}
        />
        <LastAdminDialog
          open={lastAdmin.open}
          action={lastAdmin.action}
          onOpenChange={(open) => setLastAdmin((last) => ({ ...last, open }))}
        />
        <TeamRemovalDialog
          open={removalOpen}
          removal={removal}
          workspace={currentWorkspace ?? null}
          onOpenChange={setRemovalOpen}
          onConfirm={confirmRemoval}
        />
      </PaywallCardContent>
      {hobbyWall ? <TeamHobbyWall /> : null}
    </Card>
  );
}

/**
 * Render's Hobby Team Members footer (WorkspaceSettings' `renderEnd` when the
 * tier is `TIER1`, read 2026-12-22): the Pro plan badge, "Collaborate with
 * unlimited team members by upgrading to the Pro plan." (the Pro plan's
 * `teamUsers`, unlimited on bex as on Render: `store.LimitsFor`), and Upgrade
 * to the plan page on Pro. Render's link returns to `#team-members`; bex's
 * section is `#team`.
 */
function TeamHobbyWall() {
  const { t } = useTranslations();
  const pro = t("workspaces.planProName");
  const disabled = usePaymentMethodRemoved();
  return (
    <BillingPaywallFooter
      disabled={disabled}
      badge={<Badge variant="paid">{pro}</Badge>}
      message={t("team.hobbyWall", { plan: pro })}
      action={
        <Button
          asChild
          size="sm"
          className={cn("shrink-0", TOUCH_TARGET_HEIGHT)}
        >
          <UpgradePlanLink plan="pro" hash="team">
            {t("workspaces.paywallUpgrade")}
          </UpgradePlanLink>
        </Button>
      }
    />
  );
}
