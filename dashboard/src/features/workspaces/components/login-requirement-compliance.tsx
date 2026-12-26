import { useState } from "react";
import { Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import type { WorkspaceLoginRequirement } from "@/common/apollo/auth-error-link";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  useSendTwoFactorReminders,
  useWorkspaceNonCompliantMembers,
} from "@/features/workspaces/hooks/use-workspace-non-compliant-members";
import { LOGIN_REQUIREMENT_SETTINGS } from "@/features/workspaces/lib/login-requirements";
import type { LoginRequirementMemberView } from "@/features/workspaces/types";
import { LoginRequirementMember } from "@/features/workspaces/components/login-requirement-member";
import { LoginRequirementNotice } from "@/features/workspaces/components/login-requirement-notice";
import { WarningNoticeDialog } from "@/features/workspaces/components/warning-notice-dialog";

/**
 * Under a login requirement the workspace enforces, what Render's Workspace
 * Settings shows its admins (w1/m647,
 * docs/render-artifacts/workspace-2fa-reminders.md): how many members do not
 * meet it, with "View members", or that all of them do. The members dialog
 * lists them, and for 2FA sends Render's email reminders, at most once per
 * workspace per UTC day; Google login has the list only, as on Render.
 *
 * The list is bex-api's, by the enforcement gate's own check. A read that
 * fails shows nothing, as Render's section does, never "All members".
 * `pending` holds the notice's box while the caller's role is still being
 * checked: an admin's card will draw it.
 */
export function LoginRequirementCompliance({
  requirement,
  workspaceId,
  pending = false,
}: {
  requirement: WorkspaceLoginRequirement;
  workspaceId: string;
  pending?: boolean;
}) {
  const state = useWorkspaceNonCompliantMembers(
    workspaceId,
    requirement,
    !pending,
  );
  if (pending || state.status === "loading") {
    return <LoginRequirementNotice requirement={requirement} pending />;
  }
  if (state.status === "error") return null;
  return (
    <NonCompliantNotice
      requirement={requirement}
      workspaceId={workspaceId}
      members={state.members}
    />
  );
}

function NonCompliantNotice({
  requirement,
  workspaceId,
  members,
}: {
  requirement: WorkspaceLoginRequirement;
  workspaceId: string;
  members: readonly LoginRequirementMemberView[];
}) {
  const [listOpen, setListOpen] = useState(false);
  const [limitOpen, setLimitOpen] = useState(false);
  return (
    <>
      <LoginRequirementNotice
        requirement={requirement}
        count={members.length}
        onViewMembers={() => setListOpen(true)}
      />
      {members.length > 0 ? (
        <NonCompliantMembersDialog
          requirement={requirement}
          workspaceId={workspaceId}
          members={members}
          open={listOpen}
          onOpenChange={setListOpen}
          onLimit={() => setLimitOpen(true)}
        />
      ) : null}
      <ReminderLimitDialog open={limitOpen} onOpenChange={setLimitOpen} />
    </>
  );
}

/**
 * Render's member dialog: the members who do not meet the requirement, each
 * as Render's row draws them, the avatar and the email (w1/217), and for 2FA
 * its reminder callout. A batch sent closes it with Render's toast; a
 * batch already sent today closes it for the limit dialog; any other failure
 * stays here with Render's apology.
 */
function NonCompliantMembersDialog({
  requirement,
  workspaceId,
  members,
  open,
  onOpenChange,
  onLimit,
}: {
  requirement: WorkspaceLoginRequirement;
  workspaceId: string;
  members: readonly LoginRequirementMemberView[];
  open: boolean;
  onOpenChange: (next: boolean) => void;
  onLimit: () => void;
}) {
  const { t } = useTranslations();
  const setting = LOGIN_REQUIREMENT_SETTINGS[requirement];
  const { send, sending } = useSendTwoFactorReminders(workspaceId);
  const [errorKey, setErrorKey] = useState<
    "workspaces.twoFactorRemindError" | "common.outcomeUnknown" | null
  >(null);
  const count = members.length;
  const title = t(setting.nonCompliantTitleKey);

  const change = (next: boolean) => {
    if (!next) setErrorKey(null);
    onOpenChange(next);
  };
  const remind = async () => {
    setErrorKey(null);
    const outcome = await send();
    if (outcome === "error" || outcome === "unknown") {
      setErrorKey(
        outcome === "error"
          ? "workspaces.twoFactorRemindError"
          : "common.outcomeUnknown",
      );
      return;
    }
    change(false);
    if (outcome === "limit") onLimit();
    else toast.success(t("workspaces.twoFactorRemindSentToast"));
  };

  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>
            {t("workspaces.loginMembersDescription", { count })}
          </DialogDescription>
        </DialogHeader>
        <ul
          aria-label={title}
          className="max-h-[12.5rem] min-w-0 divide-y overflow-y-auto rounded-md border text-sm"
        >
          {members.map((member) => (
            <li key={member.userId} className="px-3 py-2">
              <LoginRequirementMember member={member} />
            </li>
          ))}
        </ul>
        {requirement === "twoFactor" ? (
          <section
            aria-label={t("workspaces.twoFactorRemindTitle", { count })}
            className="bg-muted/40 min-w-0 space-y-2 rounded-lg border px-4 py-3 text-sm"
          >
            <p className="font-medium">
              {t("workspaces.twoFactorRemindTitle", { count })}
            </p>
            <p className="text-muted-foreground">
              {t("workspaces.twoFactorRemindBody", { count })}
            </p>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={sending}
              onClick={() => void remind()}
            >
              {sending ? <Loader2 className="animate-spin" /> : null}
              {t("workspaces.twoFactorRemindAction", { count })}
            </Button>
          </section>
        ) : null}
        {errorKey ? (
          <p role="alert" className="text-destructive text-sm">
            {t(errorKey)}
          </p>
        ) : null}
        <DialogFooter>
          <Button type="button" onClick={() => change(false)}>
            {t("common.close")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

/** Render's "Remind limit has been reached!": today's batch already went. */
function ReminderLimitDialog({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (next: boolean) => void;
}) {
  const { t } = useTranslations();
  return (
    <WarningNoticeDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("workspaces.twoFactorRemindLimitTitle")}
      description={t("workspaces.twoFactorRemindLimitBody")}
      footer={
        <Button type="button" onClick={() => onOpenChange(false)}>
          {t("common.close")}
        </Button>
      }
    />
  );
}
