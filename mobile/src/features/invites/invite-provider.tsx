import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import { useApolloClient } from "@apollo/client/react";
import { addEventListener, clearInitialURL, getLinkingURL } from "expo-linking";
import { authManager, useAuth } from "@/features/auth/auth-provider";
import type { AuthState } from "@/features/auth/types";
import { refreshMountedWorkspaces } from "@/features/workspaces/workspace-provider";
import {
  InviteFlowController,
  type InviteFlowState,
} from "./invite-controller";
import { ApolloInviteClient } from "./graphql-client";
import { createExpoInviteStore } from "./expo-invite-storage";
import { isInviteLink, verifiedInvite } from "./invite-link-bootstrap";

type InviteContextValue = {
  state: InviteFlowState;
  /** The last link was not a genuine invite, whatever else is waiting. */
  badLink: boolean;
  dismissBadLink: () => void;
  /** Asks who invites to what; the answer is in `state`. */
  readPreview: () => Promise<void>;
  accept: () => Promise<void>;
};

const InviteContext = createContext<InviteContextValue | null>(null);

const subjectOf = (auth: AuthState) =>
  auth.status === "signedIn" ? auth.session.subject : null;

export function InviteProvider({ children }: { children: ReactNode }) {
  const apollo = useApolloClient();
  const { state: auth } = useAuth();
  const [state, setState] = useState<InviteFlowState>({ status: "loading" });
  const controllerRef = useRef<InviteFlowController | null>(null);
  if (!controllerRef.current) {
    controllerRef.current = new InviteFlowController(
      createExpoInviteStore(),
      new ApolloInviteClient(apollo),
      refreshMountedWorkspaces,
      setState,
    );
  }
  const controller = controllerRef.current;
  const subject = subjectOf(auth);
  // Who was signed in when it was opened: null for nobody.
  const [badLink, setBadLink] = useState<{ subject: string | null } | null>(
    null,
  );

  useEffect(() => {
    void controller.bootstrap(subject);
  }, [controller, subject]);

  // Here and not on the invite screen, which is not open yet when a link comes
  // to the running app.
  useEffect(() => {
    const open = (url: string | null) => {
      if (!isInviteLink(url)) return;
      // First: iOS keeps the address it has over every later https link.
      clearInitialURL();
      const opener = subjectOf(authManager.getState());
      const invite = verifiedInvite(url);
      setBadLink(invite ? null : { subject: opener });
      // A bad link is never captured: another invite may be waiting.
      if (invite)
        void controller.capture(invite, opener).catch(() => undefined);
    };
    const subscription = addEventListener("url", ({ url }) => open(url));
    open(getLinkingURL());
    return () => subscription.remove();
  }, [controller]);

  useEffect(
    () =>
      authManager.registerSessionClearHook(() => {
        // Like an invite, a link opened while no one was signed in stays.
        setBadLink((bad) => (bad?.subject ? null : bad));
        // A sign-in callback stays for its own screen, which checks the address
        // it came at (ADR012 §8b).
        if (!getLinkingURL()?.includes("oauth2redirect")) clearInitialURL();
        return controller.endSession().catch(() => undefined);
      }),
    [controller],
  );

  const dismissBadLink = useCallback(() => setBadLink(null), []);
  const readPreview = useCallback(async () => {
    if (subject) await controller.readPreview(subject);
  }, [controller, subject]);
  const accept = useCallback(async () => {
    if (subject) await controller.accept(subject);
  }, [controller, subject]);
  const value = useMemo(
    () => ({
      state,
      badLink: badLink !== null,
      dismissBadLink,
      readPreview,
      accept,
    }),
    [accept, badLink, dismissBadLink, readPreview, state],
  );
  return (
    <InviteContext.Provider value={value}>{children}</InviteContext.Provider>
  );
}

export function useInvite(): InviteContextValue {
  const value = useContext(InviteContext);
  if (!value) throw new Error("useInvite must be used inside InviteProvider");
  return value;
}
