import { useEffect, useState } from "react";
import { ActivityIndicator, StyleSheet } from "react-native";
import { Button } from "@/components/button";
import { MessageScreen, MessageText } from "@/components/message-screen";
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import type { Translate } from "@/common/vocabulary";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { useAuth } from "@/features/auth/auth-provider";
import { authFailureCode } from "@/features/auth/errors";
import { backToStatus } from "@/features/navigation/open-page";
import { useTappedAlert } from "@/features/notifications/use-tapped-alert";
import { selectWorkspace } from "@/features/workspaces/workspace-provider";
import { useInvite } from "./invite-provider";
import {
  invitationText,
  inviteFailureKey,
  membershipName,
  type InviteFlowState,
} from "./invite-controller";

type InviteContent = {
  title: string;
  body: string;
  action?: string;
  /** Leaves an invitation that `action` would answer; it stays on the device. */
  leave?: string;
};

export function InviteScreen() {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const { state: auth, signIn } = useAuth();
  const invite = useInvite();
  const { badLink, dismissBadLink, readPreview } = invite;
  const [signingIn, setSigningIn] = useState(false);
  const [opening, setOpening] = useState(false);
  const [signInFailure, setSignInFailure] = useState<string | null>(null);
  // The person may have joined already, and only this screen says so.
  useTappedAlert(
    invite.state.status === "accepting" || invite.state.status === "retryable",
  );

  // What this screen says about a bad link ends with it.
  useEffect(() => dismissBadLink, [dismissBadLink]);

  const reading =
    !badLink &&
    auth.status === "signedIn" &&
    invite.state.status === "ready" &&
    invite.state.preview === undefined;
  // `invite.state` too: a newer link can take the place of one being read.
  useEffect(() => {
    if (reading) void readPreview();
  }, [reading, readPreview, invite.state]);

  // An invite of its own: the bad link neither shows it nor ends it.
  const waiting =
    badLink &&
    (invite.state.status === "ready" ||
      invite.state.status === "retryable" ||
      invite.state.status === "accepting" ||
      invite.state.status === "accepted");
  // Not after a failed refresh: the app does not list the workspace yet.
  const joinedWorkspace =
    invite.state.status === "accepted" &&
    invite.state.membership.kind === "workspace" &&
    !invite.state.refreshFailed
      ? invite.state.membership.id
      : null;
  const sessionId = auth.status === "signedIn" ? auth.session.sessionId : null;
  const goToWorkspace =
    sessionId && joinedWorkspace
      ? () => {
          setOpening(true);
          void selectWorkspace(sessionId, joinedWorkspace)
            .catch(() => undefined)
            .finally(backToStatus);
        }
      : null;
  const content: InviteContent = waiting
    ? {
        title: t("invite.failedTitle"),
        body: t("invite.failures.invalid"),
        action: t("invite.showWaiting"),
      }
    : inviteContent(
        badLink && invite.state.status !== "loading"
          ? { status: "terminal", failure: "invalid" }
          : invite.state,
        auth.status,
        signInFailure,
        goToWorkspace !== null,
        t,
      );
  const joinedNote =
    !waiting &&
    invite.state.status === "accepted" &&
    invite.state.refreshFailed &&
    !invite.state.alreadyMember
      ? t("invite.refreshFailed")
      : null;
  // What came of Accept or of the sign-in, or that the link is not good.
  const answered =
    waiting ||
    signInFailure !== null ||
    !["loading", "ready", "accepting"].includes(invite.state.status);
  useAnnounced([answered && content.body, joinedNote]);
  const busy =
    !waiting &&
    (invite.state.status === "loading" ||
      invite.state.status === "accepting" ||
      auth.status === "loading" ||
      signingIn ||
      opening);
  const action = waiting
    ? dismissBadLink
    : invite.state.status === "ready" && auth.status === "signedIn"
      ? () => void invite.accept()
      : invite.state.status === "retryable" && auth.status === "signedIn"
        ? () => void invite.accept()
        : invite.state.status === "accepted" ||
            invite.state.status === "terminal" ||
            invite.state.status === "empty"
          ? (goToWorkspace ?? backToStatus)
          : (invite.state.status === "ready" ||
                invite.state.status === "retryable") &&
              auth.status !== "loading"
            ? () => {
                setSigningIn(true);
                setSignInFailure(null);
                signIn()
                  .catch((error) => {
                    const code = authFailureCode(error);
                    if (code !== "cancelled")
                      setSignInFailure(
                        code === "storage"
                          ? "auth.signInUnsaved"
                          : "invite.signInError",
                      );
                  })
                  .finally(() => setSigningIn(false));
              }
            : undefined;

  return (
    <MessageScreen>
      {busy ? <ActivityIndicator color={theme.primary} size="large" /> : null}
      <MessageText
        accessibilityRole="header"
        style={[styles.title, { color: theme.foreground }]}
      >
        {content.title}
      </MessageText>
      <MessageText style={[styles.body, { color: theme.mutedForeground }]}>
        {content.body}
      </MessageText>
      {joinedNote ? (
        <MessageText
          accessibilityRole="alert"
          style={[styles.note, { color: theme.warning }]}
        >
          {joinedNote}
        </MessageText>
      ) : null}
      {content.action && action ? (
        <Button
          style={styles.action}
          onPress={action}
          disabled={busy || reading}
          loading={busy || reading}
          accessibilityLabel={content.action}
        >
          {content.action}
        </Button>
      ) : null}
      {content.leave ? (
        <Button
          type="outline"
          style={styles.action}
          onPress={backToStatus}
          disabled={busy}
          accessibilityLabel={content.leave}
        >
          {content.leave}
        </Button>
      ) : null}
    </MessageScreen>
  );
}

function inviteContent(
  state: InviteFlowState,
  authStatus: "loading" | "signedOut" | "expired" | "signedIn",
  signInFailure: string | null,
  opensWorkspace: boolean,
  t: Translate,
): InviteContent {
  if (state.status === "loading" || authStatus === "loading") {
    return {
      title: t("invite.title"),
      body: t("invite.loading"),
    };
  }
  const kind =
    state.status === "accepted"
      ? state.membership.kind
      : "kind" in state
        ? state.kind
        : null;
  const title = t(
    kind === "organization" ? "invite.organizationTitle" : "invite.title",
  );
  // The way out of this screen, and the only way on without an invitation.
  const leave = t(
    authStatus === "signedIn" ? "common.backToStatus" : "auth.signInAction",
  );
  if (state.status === "accepted") {
    return {
      title: state.alreadyMember ? title : t("invite.acceptedTitle"),
      body: t(
        state.alreadyMember ? "invite.alreadyMember" : "invite.acceptedBody",
        { name: membershipName(state.membership) },
      ),
      action: t(
        opensWorkspace ? "invite.received.open" : "invite.openWorkspace",
      ),
    };
  }
  if (state.status === "terminal") {
    return {
      title: t("invite.failedTitle"),
      body: t(inviteFailureKey(state.failure)),
      action: leave,
    };
  }
  if (state.status === "empty") {
    return {
      title: t("invite.failedTitle"),
      body: t("invite.empty"),
      action: leave,
    };
  }
  if (authStatus !== "signedIn") {
    return {
      title,
      body: t(signInFailure ?? "invite.signInBody"),
      action: t("invite.signIn"),
      // Not `leave`: beside "Sign in to review" it reads as one more sign-in.
      leave: t("invite.notNow"),
    };
  }
  if (state.status === "accepting") {
    return { title, body: t("invite.accepting") };
  }
  if (state.status === "retryable") {
    return {
      title: t("invite.retryTitle"),
      body: t(inviteFailureKey(state.failure)),
      action: t("invite.retry"),
      leave,
    };
  }
  const { preview } = state;
  return {
    title,
    // Without its names an invitation can still be accepted.
    body: preview
      ? invitationText(t, {
          inviter: preview.inviter,
          name: membershipName(preview.membership),
        })
      : t(preview === undefined ? "invite.reading" : "invite.readyBody"),
    action: t("invite.accept"),
    leave,
  };
}

const styles = StyleSheet.create({
  title: {
    fontSize: fontSizes.xxl,
    fontWeight: fontWeights.medium,
    textAlign: "center",
  },
  body: { fontSize: fontSizes.md, lineHeight: 24, textAlign: "center" },
  note: { fontSize: fontSizes.sm, lineHeight: 20, textAlign: "center" },
  action: { alignSelf: "stretch", marginTop: space.sm },
});
