import { useEffect, useState } from "react";
import { Link, useLocation } from "@tanstack/react-router";
import {
  type InviteKind,
  type PendingInvite,
  peekPendingInvite,
  stashInviteTokenFromURL,
  takePendingInvite,
} from "@/common/lib/invite-token";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { InviteRouteSkeleton } from "@/common/components/route-skeletons";
import { useInviteRedemption } from "@/features/team/hooks/use-invite-redemption";
import { useOrganizationInviteRedemption } from "@/features/organizations/hooks/use-organization-invite-redemption";
import { useSignOut } from "@/common/hooks/use-sign-out";
import { InvitationFrame } from "./invitation-frame";
import { takeInviteReturn } from "./invite-return";
import { dismissInvite } from "./invite-dismissal";
import {
  type InviteDialogInvite,
  InviteDialogAccount,
  InviteDialogActions,
  InviteDialogAvatar,
  InviteDialogBodyText,
  InviteDialogError,
  InviteDialogTitleText,
  InviteExpiredContent,
  InviteJoinedActions,
  InviteJoinedText,
} from "./invite-dialog-content";

type InviteFallbackPageProps = {
  authenticated: boolean;
  email?: string;
  continueTo: (destination: string) => void;
};

/** Browser-owned handoff and review; tokens never enter auth return URLs. A
 * link carries a workspace invite (`#invite=`) or an organization invite
 * (`#org-invite=`, w7/083); both are reviewed here in Render's invite dialog
 * and joined only by an explicit Join from the invited email (w10/m1104). */
export function InviteFallbackPage({
  authenticated,
  email,
  continueTo,
}: InviteFallbackPageProps) {
  const { t } = useTranslations();
  const { href } = useLocation();
  const [capture, setCapture] = useState<{
    href: string;
    invite: PendingInvite | null;
    unavailable: boolean;
  } | null>(null);
  useEffect(() => {
    const result = stashInviteTokenFromURL({ scrubAll: true });
    // eslint-disable-next-line react-hooks/set-state-in-effect -- Capture and scrub the bearer on the client before rendering any action.
    setCapture({
      href,
      invite: peekPendingInvite(),
      unavailable: result === "unavailable",
    });
  }, [href]);

  function leave() {
    takePendingInvite();
    continueTo(takeInviteReturn());
  }
  if (!capture || capture.href !== href)
    return <InviteRouteSkeleton authenticated={authenticated} />;
  const invite = capture.invite;
  if (!invite)
    return (
      <InvitationFrame>
        <h1 className="text-2xl font-semibold">{t("invites.title")}</h1>
        <p role="alert" className="text-sm text-muted-foreground">
          {t(
            capture.unavailable
              ? "invites.storageUnavailable"
              : "invites.invalid",
          )}
        </p>
        <Button className="mt-auto" onClick={leave}>
          {t("invites.continue")}
        </Button>
      </InvitationFrame>
    );
  const organization = invite.kind === "organization";
  if (!authenticated)
    return (
      <InvitationFrame>
        <div className="space-y-2">
          <h1 className="text-2xl font-semibold">
            {t(organization ? "invites.orgTitle" : "invites.title")}
          </h1>
          <p className="text-sm text-muted-foreground">
            {t(
              organization ? "invites.orgAuthenticate" : "invites.authenticate",
            )}
          </p>
        </div>
        <div className="mt-auto flex flex-col gap-3">
          <Button asChild>
            <Link
              to="/auth/sign-up"
              search={{
                next: "/invite",
                flow: undefined,
                login_challenge: undefined,
              }}
            >
              {t("invites.signUp")}
            </Link>
          </Button>
          <Button variant="outline" asChild>
            <Link
              to="/auth/login"
              search={{
                next: "/invite",
                flow: undefined,
                login_challenge: undefined,
                aal: undefined,
              }}
            >
              {t("invites.signIn")}
            </Link>
          </Button>
          <Button variant="ghost" onClick={leave}>
            {t("invites.notNow")}
          </Button>
        </div>
      </InvitationFrame>
    );
  return organization ? (
    <OrganizationInviteReview
      key={`organization:${invite.token}`}
      token={invite.token}
      email={email}
      leave={leave}
      opened={(organizationId) => {
        takeInviteReturn();
        continueTo(`/org/${organizationId}/workspaces`);
      }}
    />
  ) : (
    <WorkspaceInviteReview
      key={`workspace:${invite.token}`}
      token={invite.token}
      email={email}
      leave={leave}
      opened={() => {
        takeInviteReturn();
        continueTo("/");
      }}
    />
  );
}

function WorkspaceInviteReview({
  token,
  email,
  leave,
  opened,
}: {
  token: string;
  email?: string;
  leave: () => void;
  opened: () => void;
}) {
  const state = useInviteRedemption(token, opened);
  const details = state.details;
  return (
    <InviteDecision
      kind="workspace"
      state={state}
      invite={
        details?.workspaceId
          ? {
              kind: "workspace",
              id: details.inviteId ?? "",
              targetId: details.workspaceId,
              name: details.workspaceName ?? "",
              inviterEmail: details.inviterEmail,
            }
          : null
      }
      email={email}
      leave={leave}
    />
  );
}

function OrganizationInviteReview({
  token,
  email,
  leave,
  opened,
}: {
  token: string;
  email?: string;
  leave: () => void;
  opened: (organizationId: string) => void;
}) {
  const state = useOrganizationInviteRedemption(token, opened);
  const details = state.details;
  return (
    <InviteDecision
      kind="organization"
      state={state}
      invite={
        details
          ? {
              kind: "organization",
              id: details.inviteId,
              targetId: details.organizationId,
              name: details.organizationName,
              inviterEmail: details.inviterEmail,
            }
          : null
      }
      email={email}
      leave={leave}
    />
  );
}

/** Render's invite dialog for the emailed link (w10/m1104), on the invitation
 * page: who invited the signed-in person to what, their account with Switch
 * accounts, Dismiss invite and Join; then the joined dialog, or the expired
 * one. Joining is the only way in, and only for the invited email. */
function InviteDecision({
  kind,
  state,
  invite,
  email,
  leave,
}: {
  kind: InviteKind;
  state: {
    loading: boolean;
    expired: boolean;
    errorKey: string | null;
    retryable: boolean;
    busy: boolean;
    joined: boolean;
    accept: () => Promise<void>;
    open: () => Promise<void>;
    retry: () => void;
  };
  invite: InviteDialogInvite | null;
  email?: string;
  leave: () => void;
}) {
  const { t } = useTranslations();
  const { signOut, signingOut } = useSignOut("/invite");
  if (state.loading) return <InviteRouteSkeleton />;
  if (state.expired)
    return (
      <InvitationFrame>
        <InviteExpiredContent
          heading={(text) => <h1 className="text-2xl font-semibold">{text}</h1>}
          onClose={leave}
        />
      </InvitationFrame>
    );
  if (!invite)
    return (
      <InvitationFrame>
        <div className="space-y-3">
          <p className="text-sm text-muted-foreground">
            {t(kind === "organization" ? "invites.orgTitle" : "invites.title")}
          </p>
          <h1 className="break-words text-2xl font-semibold">
            {t("invites.unavailableTitle")}
          </h1>
        </div>
        {state.errorKey && (
          <p role="alert" className="text-sm text-destructive">
            {t(state.errorKey as Parameters<typeof t>[0])}
          </p>
        )}
        <div className="mt-auto flex flex-col gap-3">
          {state.retryable && (
            <Button onClick={state.retry}>{t("invites.retry")}</Button>
          )}
          <Button variant="ghost" onClick={leave}>
            {t("invites.notNow")}
          </Button>
        </div>
      </InvitationFrame>
    );
  if (state.joined)
    return (
      <InvitationFrame>
        <h1 className="break-words text-2xl font-semibold">
          <InviteJoinedText name={invite.name} />
        </h1>
        <InviteDialogError kind={kind} error={state.errorKey} />
        <div className="mt-auto flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
          <InviteJoinedActions
            kind={kind}
            busy={state.busy}
            onClose={leave}
            onGo={() => void state.open()}
          />
        </div>
      </InvitationFrame>
    );
  return (
    <InvitationFrame>
      <div className="space-y-3">
        <InviteDialogAvatar invite={invite} />
        <h1 className="break-words text-xl font-normal">
          <InviteDialogTitleText invite={invite} />
        </h1>
        <p className="break-words text-sm text-muted-foreground">
          <InviteDialogBodyText invite={invite} />
        </p>
      </div>
      <InviteDialogAccount
        email={email}
        disabled={state.busy || signingOut}
        onSwitchAccounts={signOut}
      />
      <InviteDialogError kind={kind} error={state.errorKey} />
      <div className="mt-auto flex flex-col-reverse gap-3 sm:flex-row sm:justify-end">
        <InviteDialogActions
          kind={kind}
          busy={state.busy}
          onDismiss={() => {
            if (invite.id) dismissInvite(kind, invite.id);
            leave();
          }}
          onJoin={() => void state.accept()}
        />
      </div>
    </InvitationFrame>
  );
}
