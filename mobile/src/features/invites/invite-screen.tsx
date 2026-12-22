import { useEffect, useRef, useState } from "react";
import { useLinkingURL } from "expo-linking";
import { useLocalSearchParams, useNavigation, useRouter } from "expo-router";
import {
  ActivityIndicator,
  StyleSheet,
  Text,
  View,
  useWindowDimensions,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Button } from "@/components/button";
import { useTranslations } from "@/common/hooks/use-translations";
import type { Translate } from "@/common/vocabulary";
import {
  fontSizes,
  fontWeights,
  gutter,
  space,
  useTheme,
} from "@/common/theme";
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
  const { width } = useWindowDimensions();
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

  const content = inviteContent(invite.state, auth.status, signInFailed, t);
  const busy =
    invite.state.status === "loading" ||
    invite.state.status === "accepting" ||
    auth.status === "loading" ||
    signingIn;
  const action =
    invite.state.status === "ready" && auth.status === "signedIn"
      ? () => void invite.accept()
      : invite.state.status === "retryable" && auth.status === "signedIn"
        ? () => void invite.accept()
        : (invite.state.status === "accepted" ||
              invite.state.status === "terminal" ||
              invite.state.status === "empty") &&
            auth.status === "signedIn"
          ? () => router.replace("/(app)")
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
    <SafeAreaView style={[styles.safe, { backgroundColor: theme.background }]}>
      <View
        accessibilityRole="summary"
        style={[
          styles.content,
          { width: Math.min(Math.max(0, width - gutter * 2), 560) },
        ]}
      >
        {busy ? <ActivityIndicator color={theme.primary} size="large" /> : null}
        <Text style={[styles.title, { color: theme.foreground }]}>
          {content.title}
        </Text>
        <Text style={[styles.body, { color: theme.mutedForeground }]}>
          {content.body}
        </Text>
        {invite.state.status === "accepted" && invite.state.refreshFailed ? (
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
      </View>
    </SafeAreaView>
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
      action: authStatus === "signedIn" ? t("common.backToStatus") : undefined,
    };
  }
  if (state.status === "empty") {
    return {
      title: t("invite.failedTitle"),
      body: t("invite.empty"),
      action: authStatus === "signedIn" ? t("common.backToStatus") : undefined,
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
  safe: { flex: 1 },
  content: {
    flex: 1,
    alignSelf: "center",
    justifyContent: "center",
    gap: space.md,
  },
  title: {
    fontSize: fontSizes.xxl,
    fontWeight: fontWeights.medium,
    textAlign: "center",
  },
  body: { fontSize: fontSizes.md, lineHeight: 24, textAlign: "center" },
  note: { fontSize: fontSizes.sm, lineHeight: 20, textAlign: "center" },
  action: { alignSelf: "stretch", marginTop: space.sm },
});
