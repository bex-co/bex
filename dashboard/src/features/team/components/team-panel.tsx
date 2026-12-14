import { useMemo, useState } from "react";
import { AlertTriangle, Loader2, Search, Users } from "lucide-react";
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
  TableHead,
} from "@/common/components/ui/table";
import { Button } from "@/common/components/ui/button";
import { Input } from "@/common/components/ui/input";
import {
  PanelCenteredState,
  TableActionsHead,
} from "@/common/components/panel-states";
import { useTranslations } from "@/common/hooks/use-translations";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import { useTeam } from "@/features/team/hooks/use-team";
import { useChangeRole } from "@/features/team/hooks/use-change-role";
import { useRemoveMember } from "@/features/team/hooks/use-remove-member";
import { useResendInvite } from "@/features/team/hooks/use-resend-invite";
import { MemberRow } from "@/features/team/components/member-row";
import {
  LastAdminDialog,
  RoleChangeDialog,
} from "@/features/team/components/role-change-dialog";
import { roleChangeStep } from "@/features/team/lib/role-change";
import type { MemberView, Role } from "@/features/team/types";
import { InviteMemberDialog } from "@/features/team/components/invite-member-dialog";
import { PendingInvitesTable } from "@/features/team/components/member-controls";
import { TeamMembersSkeleton } from "@/features/team/components/team-panel-skeleton";

/**
 * Settings → Team (w4/m12): the workspace's members and their roles, plus (for
 * an admin) invite / role-change / remove and the pending-invite list. The
 * docs/ADR012-auth.md role matrix is enforced server-side; this surface reflects it —
 * a non-admin sees a read-only list (the invite/role/remove controls hide when
 * the admin-only invites query is forbidden).
 *
 * The workspace managed here is the *switcher's* selection (WorkspaceProvider,
 * w6/m14) — the same fix the audit log got (use-audit-log.ts). It used to come
 * from `useCurrentWorkspace()`, which ran its own `workspaces` query and always
 * returned `workspaces[0]` (the account's original auto-provisioned workspace),
 * so after a switch this page kept managing the wrong workspace's members.
 *
 * A role chosen in a row's select goes through Render's steps
 * (roleChangeStep, w10/m1106): the only Admin gets the last-Admin dialog,
 * another member's change below Admin applies at once, and your own row or a
 * promotion to Admin asks first.
 */
export function TeamPanel() {
  const { t } = useTranslations();
  const { currentWorkspaceId: workspaceId, currentWorkspace } = useWorkspace();
  const { members, invites, seats, loading, error, canManage, refetch } =
    useTeam(workspaceId);
  const { changeRole, changing } = useChangeRole(
    workspaceId ?? "",
    currentWorkspace?.name,
  );
  const { removeMember, revokeInvite, removing } = useRemoveMember(
    workspaceId ?? "",
  );
  const { resendInvite, resending } = useResendInvite(workspaceId ?? "");
  const [search, setSearch] = useState("");
  // The change awaiting Render's dialog. Kept after the dialog closes so its
  // text stays put while it animates out.
  const [roleChange, setRoleChange] = useState<{
    member: MemberView;
    role: Role;
  } | null>(null);
  const [roleChangeOpen, setRoleChangeOpen] = useState(false);
  const [lastAdminOpen, setLastAdminOpen] = useState(false);
  const normalizedSearch = search.trim().toLocaleLowerCase();
  const filteredMembers = useMemo(
    () =>
      normalizedSearch
        ? members.filter((member) =>
            [member.email, member.userId].some((identity) =>
              identity.toLocaleLowerCase().includes(normalizedSearch),
            ),
          )
        : members,
    [members, normalizedSearch],
  );

  const initialLoading = loading && members.length === 0;

  async function applyRoleChange(member: MemberView, role: Role) {
    if (await changeRole(member, role)) await refetch();
  }
  function handleChangeRole(member: MemberView, role: Role) {
    if (role === member.role) return;
    const admins = members.filter((m) => m.role === "ADMIN").length;
    switch (roleChangeStep(member, role, admins)) {
      case "last-admin":
        setLastAdminOpen(true);
        return;
      case "apply":
        void applyRoleChange(member, role);
        return;
      case "confirm":
        setRoleChange({ member, role });
        setRoleChangeOpen(true);
    }
  }
  async function handleRemove(userId: string) {
    if (await removeMember(userId)) await refetch();
  }
  async function handleRevoke(inviteId: string) {
    if (await revokeInvite(inviteId)) await refetch();
  }
  // No refetch: the resend mutation returns the whole WorkspaceInvite keyed by
  // id, so the refreshed expiry merges into the row the list already renders.
  const handleResend = resendInvite;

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
        {canManage && workspaceId ? (
          <CardAction>
            <InviteMemberDialog
              workspaceId={workspaceId}
              // The seats left gate Send before the server's cap refuses it.
              seats={seats}
              onInvited={() => void refetch()}
            />
          </CardAction>
        ) : null}
      </CardHeader>
      <CardContent className="space-y-6">
        {error ? (
          <PanelCenteredState
            icon={<AlertTriangle />}
            title={t("team.errorTitle")}
            body={t("team.errorBody")}
          />
        ) : initialLoading ? (
          <TeamMembersSkeleton canManage={canManage} />
        ) : (
          <>
            <div className="relative max-w-sm">
              <Search className="pointer-events-none absolute left-2.5 top-1/2 size-4 -translate-y-1/2 text-muted-foreground" />
              <Input
                type="search"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                aria-label={t("team.searchLabel")}
                placeholder={t("team.searchPlaceholder")}
                className="pl-8"
              />
            </div>

            {members.length === 0 ? (
              <PanelCenteredState
                icon={<Users />}
                title={t("team.emptyTitle")}
                body={t("team.emptyBody")}
              />
            ) : filteredMembers.length === 0 ? (
              <div className="py-6 text-center" role="status">
                <p className="font-medium">{t("team.noMatchesTitle")}</p>
                <p className="mt-1 text-sm text-muted-foreground">
                  {t("team.noMatchesBody")}
                </p>
              </div>
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("team.colMember")}</TableHead>
                    <TableHead>{t("team.colRole")}</TableHead>
                    <TableActionsHead />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {filteredMembers.map((member) => (
                    <MemberRow
                      key={member.userId}
                      member={member}
                      canManage={canManage}
                      requireTwoFactor={currentWorkspace?.requireTwoFactor}
                      changing={changing === member.userId}
                      removing={removing === member.userId}
                      onChangeRole={(role) => handleChangeRole(member, role)}
                      onRemove={(userId) => void handleRemove(userId)}
                    />
                  ))}
                </TableBody>
              </Table>
            )}

            {canManage && invites.length > 0 ? (
              <PendingInvitesTable
                title={t("team.pendingTitle")}
                columns={[t("team.colEmail"), t("team.colRole")]}
                invites={invites}
                roleLabel={(invite) => t(`team.role.${invite.role}`)}
                actions={(invite) => (
                  <>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={resending === invite.id}
                      onClick={() => void handleResend(invite.id)}
                    >
                      {resending === invite.id ? (
                        <Loader2 className="animate-spin" />
                      ) : null}
                      {t("team.resendInvite")}
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={removing === invite.id}
                      onClick={() => void handleRevoke(invite.id)}
                    >
                      {removing === invite.id ? (
                        <Loader2 className="animate-spin" />
                      ) : null}
                      {t("team.revokeInvite")}
                    </Button>
                  </>
                )}
              />
            ) : null}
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
        <LastAdminDialog open={lastAdminOpen} onOpenChange={setLastAdminOpen} />
      </CardContent>
    </Card>
  );
}
