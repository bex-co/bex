import { useState, type ReactNode } from "react";
import { Loader2 } from "lucide-react";
import { TextValuesTrans } from "@/i18n/text-values-trans";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { SudoCommandField } from "@/common/components/sudo-command-field";
import { useTranslations } from "@/common/hooks/use-translations";
import { sudoCommandMatchesAnyCase } from "@/common/lib/sudo-command";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { MemberWorkspaces } from "@/features/organizations/components/organization-member-details-dialog";
import type { OrganizationMember } from "@/features/organizations/hooks/use-organization-members";
import type { OrganizationWorkspace } from "@/features/organizations/types";

/*
 * The org Members page's confirmations, as Render's `Members-*` dashboard
 * chunk draws them (read 2026-12-14 for w10/m1108): "Promote this member?",
 * "Remove this member?" behind `sudo remove <email>`, and "Cancel invite?".
 * Demote from owner asks nothing, as on Render.
 */

const BOLD = { b: <strong className="font-semibold text-foreground" /> };

/** The member a dialog names: their avatar and their name in bold. Trans
 *  passes the name as children. */
function MemberName({
  member,
  children,
}: {
  member: OrganizationMember;
  children?: ReactNode;
}) {
  return (
    <span className="inline-flex items-center gap-2 align-middle">
      <UserAvatar
        email={member.email}
        imageURL={member.avatarDownload?.url}
        size="small"
      />
      <strong className="font-semibold break-all text-foreground">
        {children}
      </strong>
    </span>
  );
}

interface ActionDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Makes the change: null once done, which closes the dialog, else the
   *  refusal, which the dialog shows as it stays open. */
  onConfirm: () => Promise<string | null>;
}

/**
 * Render's confirmation: Cancel, and the action, pending while it runs. A
 * refusal stays in the dialog under its content, as Render's does.
 */
function ActionDialog({
  open,
  onOpenChange,
  onConfirm,
  title,
  description,
  confirmLabel,
  destructive = true,
  confirmDisabled = false,
  children,
}: ActionDialogProps & {
  title: string;
  description: ReactNode;
  confirmLabel: string;
  destructive?: boolean;
  confirmDisabled?: boolean;
  children?: ReactNode;
}) {
  const { t } = useTranslations();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function setOpen(next: boolean) {
    if (pending) return;
    if (!next) setError(null);
    onOpenChange(next);
  }

  async function confirm() {
    setPending(true);
    setError(null);
    const failure = await onConfirm();
    setPending(false);
    if (failure === null) onOpenChange(false);
    else setError(failure);
  }

  return (
    <ConfirmDialog
      open={open}
      onOpenChange={setOpen}
      title={title}
      description={description}
      cancelLabel={t("organizations.cancel")}
      confirmLabel={
        <>
          {pending ? <Loader2 className="animate-spin" /> : null}
          {confirmLabel}
        </>
      }
      destructive={destructive}
      pending={pending}
      confirmDisabled={confirmDisabled}
      closeOnConfirm={false}
      onConfirm={() => void confirm()}
      contentClassName="max-h-[90dvh] overflow-y-auto"
    >
      {children}
      {error ? (
        <p role="alert" className="text-sm text-destructive">
          {error}
        </p>
      ) : null}
    </ConfirmDialog>
  );
}

/** "Promote this member?": an Owner sees sensitive organization information. */
export function PromoteMemberDialog({
  member,
  ...dialog
}: ActionDialogProps & { member: OrganizationMember }) {
  const { t } = useTranslations();
  const identity = member.email || member.userId;
  return (
    <ActionDialog
      {...dialog}
      title={t("organizations.promoteTitle")}
      description={
        <TextValuesTrans
          i18nKey="organizations.promoteDescription"
          values={{ identity }}
          components={{ who: <MemberName member={member} /> }}
        />
      }
      confirmLabel={t("organizations.promoteConfirm")}
      destructive={false}
    >
      <p className="text-sm text-muted-foreground">
        <TextValuesTrans
          i18nKey="organizations.promoteBody"
          values={{ identity }}
          components={BOLD}
        />
      </p>
    </ActionDialog>
  );
}

/**
 * "Remove this member?": the org workspaces they leave with it, and Remove
 * member only once `sudo remove <email>` is typed. Render's first steps for a
 * domain-captured member (claiming their personal workspaces, their identity
 * provider) need domain capture, which bex has not.
 */
export function RemoveMemberDialog({
  member,
  workspace,
  onOpenChange,
  ...dialog
}: ActionDialogProps & {
  member: OrganizationMember;
  workspace: (id: string) => OrganizationWorkspace | undefined;
}) {
  const { t } = useTranslations();
  const [typed, setTyped] = useState("");
  const identity = member.email || member.userId;
  const phrase = `sudo remove ${identity}`;
  return (
    <ActionDialog
      {...dialog}
      onOpenChange={(next) => {
        if (!next) setTyped("");
        onOpenChange(next);
      }}
      title={t("organizations.removeTitle")}
      description={
        <TextValuesTrans
          i18nKey="organizations.removeDescription"
          values={{ identity }}
          components={{ who: <MemberName member={member} /> }}
        />
      }
      confirmLabel={t("organizations.removeMemberItem")}
      confirmDisabled={!sudoCommandMatchesAnyCase(typed, phrase)}
    >
      <div className="space-y-2 text-sm">
        <p>
          <TextValuesTrans
            i18nKey="organizations.removeBody"
            values={{ identity }}
            components={BOLD}
          />
        </p>
        <MemberWorkspaces member={member} workspace={workspace} />
      </div>
      <SudoCommandField
        id={`organization-remove-${member.userId}`}
        promptKey="organizations.sudoPrompt"
        phrase={phrase}
        value={typed}
        onValueChange={setTyped}
        hideLabel
      />
    </ActionDialog>
  );
}

/** "Cancel invite?": the invitee can no longer join. */
export function CancelInviteDialog({
  email,
  ...dialog
}: ActionDialogProps & { email: string }) {
  const { t } = useTranslations();
  return (
    <ActionDialog
      {...dialog}
      title={t("organizations.cancelInviteTitle")}
      description={
        <TextValuesTrans
          i18nKey="organizations.cancelInviteBody"
          values={{ email }}
          components={BOLD}
        />
      }
      confirmLabel={t("organizations.cancelInvite")}
    />
  );
}
