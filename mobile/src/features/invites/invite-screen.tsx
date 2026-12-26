import { useEffect, useState } from "react";
import { useRouter } from "expo-router";
import { ActivityIndicator, StyleSheet } from "react-native";
import { Button } from "@/components/button";
import { MessageScreen, MessageText } from "@/components/message-screen";
import { useTranslations } from "@/common/hooks/use-translations";
import type { Translate } from "@/common/vocabulary";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { useAuth } from "@/features/auth/auth-provider";
import { authFailureCode } from "@/features/auth/errors";
import { useInvite } from "./invite-provider";
import { inviteFailureKey, type InviteFlowState } from "./invite-controller";

export function InviteScreen() {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const router = useRouter();
  const { state: auth, signIn } = useAuth();
  const invite = useInvite();
  const { badLink, dismissBadLink } = invite;
  const [signingIn, setSigningIn] = useState(false);
  const [signInFailed, setSignInFailed] = useState(false);

  // What this screen says about a bad link ends with it.
  useEffect(() => dismissBadLink, [dismissBadLink]);

  // An invite of its own: the bad link neither shows it nor ends it.
  const waiting =
    badLink &&
    (invite.state.status === "ready" ||
      invite.state.status === "retryable" ||
      invite.state.status === "accepting" ||
      invite.state.status === "accepted");
  const content = waiting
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
        signInFailed,
        t,
      );
  const busy =
    !waiting &&
    (invite.state.status === "loading" ||
      invite.state.status === "accepting" ||
      auth.status === "loading" ||
      signingIn);
  const action = waiting
    ? dismissBadLink
    : invite.state.status === "ready" && auth.status === "signedIn"
      ? () => void invite.accept()
      : invite.state.status === "retryable" && auth.status === "signedIn"
        ? () => void invite.accept()
        : invite.state.status === "accepted" ||
            invite.state.status === "terminal" ||
            invite.state.status === "empty"
          ? () =>
              router.replace(auth.status === "signedIn" ? "/(app)" : "/sign-in")
          : (invite.state.status === "ready" ||
                invite.state.status === "retryable") &&
              auth.status !== "loading"
            ? () => {
                setSigningIn(true);
                setSignInFailed(false);
                signIn()
                  .catch((error) =>
                    setSignInFailed(authFailureCode(error) !== "cancelled"),
                  )
                  .finally(() => setSigningIn(false));
              }
            : undefined;

  return (
    <MessageScreen>
      {busy ? <ActivityIndicator color={theme.primary} size="large" /> : null}
      <MessageText style={[styles.title, { color: theme.foreground }]}>
        {content.title}
      </MessageText>
      <MessageText style={[styles.body, { color: theme.mutedForeground }]}>
        {content.body}
      </MessageText>
      {!waiting &&
      invite.state.status === "accepted" &&
      invite.state.refreshFailed ? (
        <MessageText
          accessibilityRole="alert"
          style={[styles.note, { color: theme.warning }]}
        >
          {t("invite.refreshFailed")}
        </MessageText>
      ) : null}
      {content.action && action ? (
        <Button
          style={styles.action}
          onPress={action}
          disabled={busy}
          loading={busy}
          accessibilityLabel={content.action}
        >
          {content.action}
        </Button>
      ) : null}
    </MessageScreen>
  );
}

function inviteContent(
  state: InviteFlowState,
  authStatus: "loading" | "signedOut" | "expired" | "signedIn",
  signInFailed: boolean,
  t: Translate,
): { title: string; body: string; action?: string } {
  if (state.status === "loading" || authStatus === "loading") {
    return {
      title: t("invite.title"),
      body: t("invite.loading"),
    };
  }
  const title = t(
    "kind" in state && state.kind === "organization"
      ? "invite.organizationTitle"
      : "invite.title",
  );
  // No invitation is left to act on, so the way on is out of this screen.
  const leave = t(
    authStatus === "signedIn" ? "common.backToStatus" : "auth.signInAction",
  );
  if (state.status === "accepted") {
    return {
      title: t("invite.acceptedTitle"),
      body: t("invite.acceptedBody", {
        name: state.membership.name || state.membership.id,
      }),
      action: t("invite.openWorkspace"),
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
      body: t(signInFailed ? "invite.signInError" : "invite.signInBody"),
      action: t("invite.signIn"),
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
    };
  }
  return {
    title,
    body: t("invite.readyBody"),
    action: t("invite.accept"),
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
