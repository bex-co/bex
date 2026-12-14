import type { ReactNode } from "react";
import { Trans } from "react-i18next";
import { LoaderCircle, TriangleAlert } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { useTranslations } from "@/common/hooks/use-translations";
import type { InviteKind } from "@/common/lib/invite-token";
import {
  UserAvatar,
  WorkspaceAvatar,
} from "@/features/avatars/components/avatar";

/** What Render's invite dialog shows of an invite (w10/m1104): the workspace
 * or organization, and who sent it. */
export type InviteDialogInvite = {
  kind: InviteKind;
  id: string;
  /** The workspace's or organization's id. */
  targetId: string;
  name: string;
  inviterEmail?: string | null;
  avatarUrl?: string | null;
};

/** Why Join failed: Render's two sentences, its email mismatch and its
 * catch-all, or one of bex's own explanatory keys. */
export type InviteJoinError = "email-mismatch" | "failed" | string;

const BOLD = { b: <strong className="break-words" /> };

/** Render's dialog title: "<inviter> invited you to <workspace>", or for an
 * organization "You've been invited to join <organization>". */
export function InviteDialogTitleText({
  invite,
}: {
  invite: InviteDialogInvite;
}) {
  if (invite.kind === "organization")
    return (
      <Trans
        i18nKey="invites.orgInvitedYou"
        values={{ organization: invite.name }}
        components={BOLD}
      />
    );
  return invite.inviterEmail ? (
    <Trans
      i18nKey="invites.invitedYouTo"
      values={{ inviter: invite.inviterEmail, workspace: invite.name }}
      components={BOLD}
    />
  ) : (
    <Trans
      i18nKey="invites.invitedYou"
      values={{ workspace: invite.name }}
      components={BOLD}
    />
  );
}

/** The workspace's avatar above Render's workspace title; organizations show
 * none, as on Render. */
export function InviteDialogAvatar({ invite }: { invite: InviteDialogInvite }) {
  if (invite.kind === "organization") return null;
  return (
    <WorkspaceAvatar
      id={invite.targetId}
      name={invite.name}
      imageURL={invite.avatarUrl}
    />
  );
}

/** Render's sentence under the title. */
export function InviteDialogBodyText({
  invite,
}: {
  invite: InviteDialogInvite;
}) {
  if (invite.kind === "organization")
    return (
      <Trans
        i18nKey="invites.orgJoinWith"
        values={{ organization: invite.name }}
        components={BOLD}
      />
    );
  return invite.inviterEmail ? (
    <Trans
      i18nKey="invites.joinWith"
      values={{ workspace: invite.name, inviter: invite.inviterEmail }}
      components={BOLD}
    />
  ) : (
    <Trans
      i18nKey="invites.joinWithTeam"
      values={{ workspace: invite.name }}
      components={BOLD}
    />
  );
}

/** The signed-in account, and Render's way out when it is the wrong one. */
export function InviteDialogAccount({
  email,
  disabled,
  onSwitchAccounts,
}: {
  email?: string | null;
  disabled?: boolean;
  onSwitchAccounts: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="divide-y rounded-md border text-sm">
      {email && (
        <div className="flex items-center gap-3 p-3">
          <UserAvatar email={email} />
          <span className="min-w-0 break-words">{email}</span>
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2 p-3">
        <span className="text-muted-foreground">
          {t("invites.differentAccount")}
        </span>
        <Button
          variant="link"
          className="h-auto p-0"
          disabled={disabled}
          onClick={onSwitchAccounts}
        >
          {t("invites.switchAccounts")}
        </Button>
      </div>
    </div>
  );
}

/** Join's failure, in Render's words. */
export function InviteDialogError({
  kind,
  error,
}: {
  kind: InviteKind;
  error: InviteJoinError | null;
}) {
  const { t } = useTranslations();
  if (!error) return null;
  const key =
    error === "email-mismatch"
      ? "invites.emailMismatch"
      : error === "failed"
        ? kind === "organization"
          ? "invites.orgJoinFailed"
          : "invites.joinFailed"
        : error;
  return (
    <p role="alert" className="text-sm text-destructive">
      {t(key as Parameters<typeof t>[0])}
    </p>
  );
}

/** Render's two actions: Dismiss invite, and Join workspace (or organization). */
export function InviteDialogActions({
  kind,
  busy,
  onDismiss,
  onJoin,
}: {
  kind: InviteKind;
  busy: boolean;
  onDismiss: () => void;
  onJoin: () => void;
}) {
  const { t } = useTranslations();
  return (
    <>
      <Button variant="outline" disabled={busy} onClick={onDismiss}>
        {t("invites.dismiss")}
      </Button>
      <Button disabled={busy} onClick={onJoin}>
        {busy && (
          <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
        )}
        {t(kind === "organization" ? "invites.orgJoin" : "invites.join")}
      </Button>
    </>
  );
}

/** Render's joined dialog: "You’re officially part of <name>!" */
export function InviteJoinedText({ name }: { name: string }) {
  return (
    <Trans i18nKey="invites.joinedTitle" values={{ name }} components={BOLD} />
  );
}

/** The joined dialog's actions: Close, and Go to workspace (or organization). */
export function InviteJoinedActions({
  kind,
  busy,
  onClose,
  onGo,
}: {
  kind: InviteKind;
  busy: boolean;
  onClose: () => void;
  onGo: () => void;
}) {
  const { t } = useTranslations();
  return (
    <>
      <Button variant="outline" disabled={busy} onClick={onClose}>
        {t("common.close")}
      </Button>
      <Button disabled={busy} onClick={onGo}>
        {busy && (
          <LoaderCircle className="size-4 animate-spin" aria-hidden="true" />
        )}
        {t(
          kind === "organization"
            ? "invites.goToOrganization"
            : "invites.goToWorkspace",
        )}
      </Button>
    </>
  );
}

/** Render's expired dialog: the warning, its two sentences and Close. */
export function InviteExpiredContent({
  heading,
  onClose,
}: {
  heading: (children: ReactNode) => ReactNode;
  onClose: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className="flex flex-col items-center gap-6 text-center text-balance">
      <TriangleAlert className="size-6 text-destructive" aria-hidden="true" />
      {heading(t("invites.noLongerValid"))}
      <p className="text-sm text-muted-foreground">
        {t("invites.noLongerValidBody")}
      </p>
      <Button onClick={onClose}>{t("common.close")}</Button>
    </div>
  );
}
