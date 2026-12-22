import { useState, type ReactNode } from "react";
import { Loader2 } from "lucide-react";
import { TextValuesTrans } from "@/i18n/text-values-trans";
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
import {
  UserAvatar,
  WorkspaceAvatar,
} from "@/features/avatars/components/avatar";
import { InviteErrorAlert } from "@/features/team/components/invite-error-alert";
import { REMOVAL_ACTION_KEYS } from "@/features/team/lib/team-rows";
import type { InviteView, MemberView } from "@/features/team/types";
import type { WorkspaceView } from "@/features/workspaces/types";

/** What a Team row's menu asked to end: an invite, your own membership, or
 *  another member's. */
export type TeamRemoval =
  | { kind: "cancel-invite"; invite: InviteView }
  | { kind: "leave"; member: MemberView }
  | { kind: "remove"; member: MemberView };

const BOLD = { b: <strong className="font-semibold text-foreground" /> };

const TITLE_KEYS = {
  "cancel-invite": "team.cancelInviteTitle",
  leave: "team.leaveTitle",
  remove: "team.removeTitle",
} as const;

export interface TeamRemovalDialogProps {
  open: boolean;
  /** The removal asked for; kept while the dialog closes. */
  removal: TeamRemoval | null;
  workspace: Pick<WorkspaceView, "id" | "name" | "avatarURL"> | null;
  onOpenChange: (open: boolean) => void;
  /** Ends it: null once done, which closes the dialog, else the reason it
   *  failed, which the dialog shows and stays open. */
  onConfirm: (removal: TeamRemoval) => Promise<string | null>;
}

/**
 * Render's one dialog for what a Team row's menu ends (its WorkspaceSettings
 * bundle, read 2026-12-14 for w10/m1107): "Cancel invite?", "Leave
 * workspace?" or "Remove team member?", with Close and the critical action. A
 * refusal stays in the dialog under "An error occurred.", as Render's does.
 */
export function TeamRemovalDialog({
  open,
  removal,
  workspace,
  onOpenChange,
  onConfirm,
}: TeamRemovalDialogProps) {
  const { t } = useTranslations();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // A new removal starts without the last one's error.
  const [shown, setShown] = useState(removal);
  if (shown !== removal) {
    setShown(removal);
    setError(null);
  }
  if (!removal) return null;

  async function confirm() {
    if (!removal || busy) return;
    setBusy(true);
    setError(null);
    const failure = await onConfirm(removal);
    setBusy(false);
    if (failure) setError(failure);
    else onOpenChange(false);
  }

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (busy) return;
        onOpenChange(next);
      }}
    >
      <DialogContent closeButtonLabel={t("common.close")}>
        <DialogHeader>
          <DialogTitle className="pe-6">
            {t(TITLE_KEYS[removal.kind])}
          </DialogTitle>
        </DialogHeader>
        <DialogDescription asChild>
          <div className="space-y-4 text-sm">
            <RemovalBody removal={removal} workspace={workspace} />
          </div>
        </DialogDescription>
        {error ? (
          <InviteErrorAlert
            title={t("team.inviteErrorTitle")}
            lines={[error]}
          />
        ) : null}
        <DialogFooter>
          <Button
            variant="outline"
            disabled={busy}
            onClick={() => onOpenChange(false)}
          >
            {t("common.close")}
          </Button>
          <Button
            variant="destructive"
            disabled={busy}
            onClick={() => void confirm()}
          >
            {busy ? <Loader2 className="animate-spin" /> : null}
            {t(REMOVAL_ACTION_KEYS[removal.kind])}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function RemovalBody({
  removal,
  workspace,
}: {
  removal: TeamRemoval;
  workspace: TeamRemovalDialogProps["workspace"];
}) {
  const { t } = useTranslations();
  switch (removal.kind) {
    case "cancel-invite":
      return (
        <p>
          <TextValuesTrans
            i18nKey="team.cancelInviteBody"
            values={{ email: removal.invite.email }}
            components={BOLD}
          />
        </p>
      );
    case "leave":
      return (
        <>
          {workspace ? (
            <Who
              avatar={
                <WorkspaceAvatar
                  id={workspace.id}
                  name={workspace.name}
                  imageURL={workspace.avatarURL}
                  size="small"
                />
              }
              name={workspace.name}
            />
          ) : null}
          <p>{t("team.leaveBody")}</p>
        </>
      );
    case "remove": {
      const { member } = removal;
      const identity = member.email || member.userId;
      return (
        <>
          <Who
            avatar={
              <UserAvatar
                email={member.email}
                imageURL={member.avatarURL}
                size="small"
              />
            }
            name={identity}
            detail={t(`team.role.${member.role}`)}
          />
          <p>{t("team.removeBody")}</p>
          <p>
            <TextValuesTrans
              i18nKey="team.removeKeysBody"
              values={{ identity }}
              components={BOLD}
            />
          </p>
        </>
      );
    }
  }
}

/** Render's bordered line naming who or what the dialog is about. */
function Who({
  avatar,
  name,
  detail,
}: {
  avatar: ReactNode;
  name: string;
  detail?: string;
}) {
  return (
    <div className="flex items-center gap-2 rounded-md border p-3">
      <span className="flex shrink-0">{avatar}</span>
      <span className="min-w-0 flex-1 break-words text-foreground">{name}</span>
      {detail ? <span className="shrink-0">{detail}</span> : null}
    </div>
  );
}
