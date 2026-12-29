import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { clearInitialURL, useLinkingURL } from "expo-linking";
import { useFocusEffect, useLocalSearchParams, useRouter } from "expo-router";
import { AuthStateScreen } from "@/features/auth/auth-screen";
import { useAuth } from "@/features/auth/auth-provider";
import { mobileConfig } from "@/features/auth/config";
import { signInFailureKey } from "@/features/auth/errors";

const CALLBACK_KEYS = [
  "code",
  "state",
  "error",
  "error_description",
  "error_uri",
] as const;

function first(value: string | string[] | undefined): string | undefined {
  return Array.isArray(value) ? value[0] : value;
}

export default function OAuthRedirect() {
  const params =
    useLocalSearchParams<
      Partial<Record<(typeof CALLBACK_KEYS)[number], string | string[]>>
    >();
  const router = useRouter();
  const { state, completeSignIn } = useAuth();
  const linkingURL = useLinkingURL();
  const handled = useRef<string | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  /** Back to the screen that asked, which may be an invitation. */
  const leave = useCallback(
    (start: "/(app)" | "/sign-in") => {
      if (router.canGoBack()) router.back();
      // The callback itself started the app.
      else router.replace(start);
    },
    [router],
  );
  // The address that arrived, which the transport checks: the router also opens
  // this route for the app's other schemes. Without one from the platform, the
  // parameters stand on the configured address.
  const redirectUrl = useMemo(() => {
    if (linkingURL) return linkingURL;
    const query = new URLSearchParams();
    for (const key of CALLBACK_KEYS) {
      const value = first(params[key]);
      if (value !== undefined) query.set(key, value);
    }
    const encoded = query.toString();
    return `${mobileConfig.oauthRedirectUri}${encoded ? `?${encoded}` : ""}`;
  }, [linkingURL, params]);

  useEffect(() => {
    // On a cold callback, AuthProvider first checks SecureStore for an existing
    // session. Wait for that read so it cannot overwrite the new session after
    // the authorization-code exchange finishes.
    if (state.status === "loading" || state.status === "signedIn") return;
    if (handled.current === redirectUrl) return;
    handled.current = redirectUrl;
    setFailure(null);
    completeSignIn(redirectUrl).catch((error) => {
      // A refused address must not hide the callback that came after it.
      if (handled.current !== redirectUrl) return;
      const reason = signInFailureKey(error);
      if (reason) setFailure(reason);
      else leave("/sign-in");
    });
  }, [completeSignIn, leave, redirectUrl, state.status]);
  // Once this screen is left, its answer moves nobody, and the platform forgets
  // the address. Not earlier: another reader without an address would take the
  // configured one, and the transport's check would prove nothing.
  useEffect(
    () => () => {
      handled.current = null;
      clearInitialURL();
    },
    [],
  );

  const signedIn = state.status === "signedIn";
  // Only in front: a link that opened over this page is not what to close.
  useFocusEffect(
    useCallback(() => {
      if (signedIn) leave("/(app)");
    }, [leave, signedIn]),
  );

  if (failure && !signedIn) {
    return (
      <AuthStateScreen
        titleKey="auth.signInTitle"
        bodyKey={failure}
        actionKey="auth.retry"
        onAction={() => leave("/sign-in")}
      />
    );
  }
  return (
    <AuthStateScreen
      titleKey="auth.callbackTitle"
      bodyKey="auth.callbackBody"
      busy
    />
  );
}
