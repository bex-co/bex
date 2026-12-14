import type { ReactNode } from "react";
import { TriangleAlert } from "lucide-react";
import { Trans } from "react-i18next";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { useTranslations } from "@/common/hooks/use-translations";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { MEMBER_ROLES_DOCS_URL } from "@/features/team/lib/role-change";
import type { MemberView, Role } from "@/features/team/types";

/*
 * Render's two role dialogs on the Team page (its WorkspaceSettings bundle,
 * read 2026-12-14 for w10/m1106), opened as roleChangeStep decides; the
 * last-Admin one also answers Leave workspace (w10/m1107).
 */

const BOLD = { b: <strong className="font-semibold text-foreground" /> };

/** The role in Render's dialog links to the members docs; Trans passes the
 *  translated role as children. The invite dialog's role help links the same
 *  way (w10/m1107). */
export function RoleDocsLink({ children }: { children?: ReactNode }) {
  return (
    <a
      href={MEMBER_ROLES_DOCS_URL}
      target="_blank"
      rel="noreferrer"
      className="font-semibold text-foreground underline underline-offset-2"
    >
      {children}
    </a>
  );
}
const ROLE_LINK = { a: <RoleDocsLink /> };

export interface RoleChangeDialogProps {
  open: boolean;
  /** The member and the role chosen for them; kept while the dialog closes. */
  change: { member: MemberView; role: Role } | null;
  onConfirm: () => void;
  onOpenChange: (open: boolean) => void;
}

/**
 * "Update your role to <role>" or "Update this member’s role to admin":
 * Close or Update. Opens only for your own row or a promotion to Admin
 * (roleChangeStep), so the body is the promotion's, or your own step down's
 * with Render's bold "You will not be able to undo this action."
 */
export function RoleChangeDialog({
  open,
  change,
  onConfirm,
  onOpenChange,
}: RoleChangeDialogProps) {
  const { t } = useTranslations();
  if (!change) return null;
  const { member, role } = change;
  const self = member.isSelf;
  const identity = member.email || member.userId;
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent closeButtonLabel={t("common.close")}>
        <DialogHeader>
          <DialogTitle className="pe-6 leading-snug">
            <Trans
              i18nKey={
                self ? "team.roleChangeTitleSelf" : "team.roleChangeTitleMember"
              }
              values={{ role: t(`team.roleLower.${role}`) }}
              components={BOLD}
            />
          </DialogTitle>
        </DialogHeader>
        <DialogDescription asChild>
          <div className="space-y-3 text-sm">
            {role === "ADMIN" ? (
              <>
                <div className="flex items-center gap-2 rounded-md border p-3">
                  <UserAvatar
                    email={member.email}
                    imageURL={member.avatarURL}
                    size="small"
                  />
                  <span className="min-w-0 break-words text-foreground">
                    {identity}
                  </span>
                </div>
                <p>
                  <Trans
                    i18nKey={
                      self
                        ? "team.roleChangeToAdminSelf"
                        : "team.roleChangeToAdminMember"
                    }
                    components={ROLE_LINK}
                  />
                </p>
              </>
            ) : (
              <>
                <p>
                  <Trans
                    i18nKey="team.roleChangeDemoteSelf"
                    values={{ role: t(`team.roleWithArticle.${role}`) }}
                    components={ROLE_LINK}
                  />
                </p>
                <p className="font-semibold text-foreground">
                  {t("team.roleChangeNoUndo")}
                </p>
              </>
            )}
          </div>
        </DialogDescription>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            {t("common.close")}
          </Button>
          <Button
            onClick={() => {
              onOpenChange(false);
              onConfirm();
            }}
          >
            {t("team.roleChangeConfirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/**
 * The workspace's only Admin chose a role below Admin, or Leave workspace:
 * Render's "Workspaces must have at least one admin" with its one Close,
 * changing nothing. Its sentence names what was refused, as Render's
 * `actionType` does (`update-role`, `leave-team`).
 */
export function LastAdminDialog({
  open,
  action,
  onOpenChange,
}: {
  open: boolean;
  action: "update-role" | "leave";
  onOpenChange: (open: boolean) => void;
}) {
  const { t } = useTranslations();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent showCloseButton={false} className="sm:max-w-sm">
        <DialogHeader className="items-center text-center sm:text-center">
          <TriangleAlert className="size-6 text-destructive" aria-hidden />
          <DialogTitle className="text-balance leading-snug">
            {t("team.lastAdminTitle")}
          </DialogTitle>
          <DialogDescription className="text-balance">
            <Trans
              i18nKey={
                action === "leave"
                  ? "team.lastAdminLeaveBody"
                  : "team.lastAdminRoleBody"
              }
              components={BOLD}
            />
          </DialogDescription>
        </DialogHeader>
        <DialogFooter className="sm:justify-center">
          <Button onClick={() => onOpenChange(false)}>
            {t("common.close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
