import { useEffect, useRef, useState } from "react";
import { useLinkingURL } from "expo-linking";
import { useLocalSearchParams, useNavigation, useRouter } from "expo-router";
import { ActivityIndicator, StyleSheet, Text } from "react-native";
import { Button } from "@/components/button";
import { MessageScreen } from "@/components/message-screen";
import { useTranslations } from "@/common/hooks/use-translations";
import type { Translate } from "@/common/vocabulary";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import { useAuth } from "@/features/auth/auth-provider";
import { authFailureCode } from "@/features/auth/errors";
import { useInvite } from "./invite-provider";
import { inviteFailureKey, type InviteFlowState } from "./invite-controller";
import {
  bootstrapInviteLink,
  hasInviteLinkingParameter,
  hasInviteRouteParameter,
  verifiedInvite,
  type InviteRouteParameters,
} from "./invite-link-bootstrap";

type InviteNavigation = {
  setParams: (parameters: InviteRouteParameters & { "#"?: string }) => void;
};

export function InviteScreen() {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const router = useRouter();
  const navigation = useNavigation<InviteNavigation>();
  const params = useLocalSearchParams<InviteRouteParameters>();
  const { invite: workspaceParam, "org-invite": organizationParam } = params;
  const linkingURL = useLinkingURL();
  const { state: auth, signIn } = useAuth();
  const invite = useInvite();
  const captured = useRef<string | undefined>(undefined);
  const [signingIn, setSigningIn] = useState(false);
  const [signInFailed, setSignInFailed] = useState(false);
  // The last link was not a genuine invite, whatever else is waiting.
  const [badLink, setBadLink] = useState(false);

  useEffect(() => {
    const parameters: InviteRouteParameters = {
      invite: workspaceParam,
      "org-invite": organizationParam,
    };
    if (
      !hasInviteRouteParameter(parameters) &&
      !hasInviteLinkingParameter(linkingURL)
    ) {
      captured.current = undefined;
      return;
    }
    // The OS URL outlives the scrub below, so one delivered link is captured
    // once, whatever the route parameters become.
    const captureKey = linkingURL ?? JSON.stringify(parameters);
    if (captured.current === captureKey) return;
    captured.current = captureKey;
    const verified = verifiedInvite(linkingURL, parameters);
    setBadLink(verified === null);
    void bootstrapInviteLink(
      verified,
      // In place: a replace mounts a new screen, which would capture the same
      // link again without end. The screen's own navigation, because a link
      // that starts the app arrives before the root router accepts calls.
      () =>
        navigation.setParams({
          invite: undefined,
          "org-invite": undefined,
          "#": undefined,
        }),
      invite.capture,
    ).catch(() => undefined);
  }, [
    invite.capture,
    linkingURL,
    navigation,
    organizationParam,
    workspaceParam,
  ]);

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
    ? () => setBadLink(false)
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
      <Text style={[styles.title, { color: theme.foreground }]}>
        {content.title}
      </Text>
      <Text style={[styles.body, { color: theme.mutedForeground }]}>
        {content.body}
      </Text>
      {!waiting &&
      invite.state.status === "accepted" &&
      invite.state.refreshFailed ? (
        <Text
          accessibilityRole="alert"
          style={[styles.note, { color: theme.warning }]}
        >
          {t("invite.refreshFailed")}
        </Text>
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
