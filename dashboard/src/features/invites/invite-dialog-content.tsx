import { TextValuesTrans } from "@/i18n/text-values-trans";
import { LoaderCircle, TriangleAlert } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { EmailText } from "@/common/components/email-address";
import { useTranslations } from "@/common/hooks/use-translations";
import type { InviteKind } from "@/common/lib/invite-token";
import {
  UserAvatar,
  WorkspaceAvatar,
} from "@/features/avatars/components/avatar";

/** What Render's invite dialog shows of an invite (w10/m1104): the workspace
 * or organization, and who sent it, by name when they have one (w10/m1115). */
export type InviteDialogInvite = {
  kind: InviteKind;
  id: string;
  /** The workspace's or organization's id. */
  targetId: string;
  name: string;
  inviterEmail?: string | null;
  inviterName?: string | null;
  avatarUrl?: string | null;
};

/** Why Join failed: Render's two sentences, its email mismatch and its
 * catch-all, or one of bex's own explanatory keys. */
export type InviteJoinError = "email-mismatch" | "failed" | string;

const BOLD = { b: <strong className="break-words" /> };

/** How Render names the inviter (w10/m1115): the title reads their name, or
 * their email when they have none; the body reads "<name> (<email>)", or
 * either alone. */
function inviterNamed(invite: InviteDialogInvite) {
  const name = invite.inviterName || "";
  const email = invite.inviterEmail || "";
  return {
    title: name || email,
    body: name && email ? `${name} (${email})` : name || email,
  };
}

/** Render's dialog title: "<inviter> invited you to <workspace>", or for an
 * organization "You've been invited to join <organization>". */
function InviteDialogTitleText({ invite }: { invite: InviteDialogInvite }) {
  if (invite.kind === "organization")
    return (
      <TextValuesTrans
        i18nKey="invites.orgInvitedYou"
        values={{ organization: invite.name }}
        components={BOLD}
      />
    );
  const inviter = inviterNamed(invite).title;
  return inviter ? (
    <TextValuesTrans
      i18nKey="invites.invitedYouTo"
      values={{ inviter, workspace: invite.name }}
      components={BOLD}
    />
  ) : (
    <TextValuesTrans
      i18nKey="invites.invitedYou"
      values={{ workspace: invite.name }}
      components={BOLD}
    />
  );
}

/** The workspace's avatar above Render's workspace title; organizations show
 * none, as on Render. */
function InviteDialogAvatar({ invite }: { invite: InviteDialogInvite }) {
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
function InviteDialogBodyText({ invite }: { invite: InviteDialogInvite }) {
  if (invite.kind === "organization")
    return (
      <TextValuesTrans
        i18nKey="invites.orgJoinWith"
        values={{ organization: invite.name }}
        components={BOLD}
      />
    );
  const inviter = inviterNamed(invite).body;
  return inviter ? (
    <TextValuesTrans
      i18nKey="invites.joinWith"
      values={{ workspace: invite.name, inviter }}
      components={BOLD}
    />
  ) : (
    <TextValuesTrans
      i18nKey="invites.joinWithTeam"
      values={{ workspace: invite.name }}
      components={BOLD}
    />
  );
}

/** The signed-in account, and Render's way out when it is the wrong one. */
function InviteDialogAccount({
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
          <EmailText className="min-w-0 break-words">{email}</EmailText>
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
function InviteDialogError({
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
function InviteDialogActions({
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
function InviteJoinedText({ name }: { name: string }) {
  return (
    <TextValuesTrans
      i18nKey="invites.joinedTitle"
      values={{ name }}
      components={BOLD}
    />
  );
}

/** The joined dialog's actions: Close, and Go to workspace (or organization). */
function InviteJoinedActions({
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

/** Which of Render's dialogs is open: the invite, the joined dialog after
 * Join, the expired one, or a preview that could not be read (offered again). */
export type InviteModalView = "invite" | "joined" | "expired" | "unavailable";

/**
 * The one shell for Render's invite dialogs (w10/m1104, w10/m1115), from an
 * emailed link or the pending invites: the invite with Switch accounts,
 * Dismiss invite and Join; the joined dialog with Close and Go to workspace
 * (organization); the expired dialog; and, for a link whose preview failed to
 * load, a retry. Closing the invite (its ✕, Escape) is Dismiss invite, as on
 * Render; closing any other view is its Close.
 */
export function InviteModal({
  view,
  invite,
  email,
  busy,
  signingOut = false,
  error,
  onSwitchAccounts,
  onDismiss,
  onJoin,
  onClose,
  onGo,
  onRetry,
}: {
  view: InviteModalView;
  invite: InviteDialogInvite | null;
  email?: string | null;
  busy: boolean;
  signingOut?: boolean;
  error: InviteJoinError | null;
  onSwitchAccounts: () => void;
  onDismiss: () => void;
  onJoin: () => void;
  onClose: () => void;
  onGo: () => void;
  onRetry?: () => void;
}) {
  const { t } = useTranslations();
  const shown =
    (view === "invite" || view === "joined") && !invite ? null : view;
  if (!shown) return null;
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (open) return;
        if (shown === "invite") onDismiss();
        else onClose();
      }}
    >
      <DialogContent data-testid="invite-dialog">
        {shown === "invite" && invite ? (
          <>
            <DialogHeader className="space-y-3">
              <InviteDialogAvatar invite={invite} />
              <DialogTitle className="text-base font-normal">
                <InviteDialogTitleText invite={invite} />
              </DialogTitle>
              <DialogDescription>
                <InviteDialogBodyText invite={invite} />
              </DialogDescription>
            </DialogHeader>
            <InviteDialogAccount
              email={email}
              disabled={busy || signingOut}
              onSwitchAccounts={onSwitchAccounts}
            />
            <InviteDialogError kind={invite.kind} error={error} />
            <DialogFooter>
              <InviteDialogActions
                kind={invite.kind}
                busy={busy}
                onDismiss={onDismiss}
                onJoin={onJoin}
              />
            </DialogFooter>
          </>
        ) : shown === "joined" && invite ? (
          <>
            <DialogHeader>
              <DialogTitle className="text-xl font-semibold">
                <InviteJoinedText name={invite.name} />
              </DialogTitle>
              <DialogDescription className="sr-only">
                {invite.name}
              </DialogDescription>
            </DialogHeader>
            <InviteDialogError kind={invite.kind} error={error} />
            <DialogFooter>
              <InviteJoinedActions
                kind={invite.kind}
                busy={busy}
                onClose={onClose}
                onGo={onGo}
              />
            </DialogFooter>
          </>
        ) : shown === "expired" ? (
          <div className="flex flex-col items-center gap-6 text-center text-balance">
            <TriangleAlert
              className="size-6 text-destructive"
              aria-hidden="true"
            />
            <DialogHeader className="items-center sm:text-center">
              <DialogTitle className="px-0 text-xl font-semibold">
                {t("invites.noLongerValid")}
              </DialogTitle>
              <DialogDescription>
                {t("invites.noLongerValidBody")}
              </DialogDescription>
            </DialogHeader>
            <Button onClick={onClose}>{t("common.close")}</Button>
          </div>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle className="text-xl font-semibold">
                {t("invites.unavailableTitle")}
              </DialogTitle>
              <DialogDescription role="alert">
                {t("invites.retryError")}
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={onClose}>
                {t("common.close")}
              </Button>
              {onRetry && (
                <Button onClick={onRetry}>{t("invites.retry")}</Button>
              )}
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}
