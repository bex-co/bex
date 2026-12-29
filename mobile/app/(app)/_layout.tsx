import { useRef } from "react";
import { Stack } from "expo-router";
import { useTheme } from "@/common/theme";
import { AuthStateScreen, OpeningScreen } from "@/features/auth/auth-screen";
import { useAuth } from "@/features/auth/auth-provider";
import { openSession } from "@/features/auth/types";
import { SignInRedirect } from "@/features/auth/sign-in-redirect";
import { useRetainedRepoFrequency } from "@/features/agent-sessions/composer/use-retained-repo-frequency";
import {
  useWorkspace,
  WorkspaceProvider,
} from "@/features/workspaces/workspace-provider";
import { AppDrawerProvider } from "@/components/app-drawer";
import {
  CapabilitiesProvider,
  useCapabilities,
} from "@/features/capabilities/capabilities-provider";
import { ReceivedInvites } from "@/features/invites/received-invites";
import { NotificationsProvider } from "@/features/notifications/notifications-provider";
import { ChooseWorkspaceScreen } from "@/features/workspaces/choose-workspace-screen";

// Deep links to a detail still get a tab screen to return to.
export const unstable_settings = { initialRouteName: "(tabs)" };

// Every item has one page. A link to an item that is open goes back to its
// page, and any other link opens on top: the page behind it keeps the action it
// is sending, and links in a row leave no pile to go back through. Only a link
// may do that: see `openPage`.
const ITEM_PAGES = [
  "databases/[databaseId]",
  "key-values/[keyValueId]",
  "services/[serviceId]",
  "services/[serviceId]/logs",
  "sessions/[sessionId]",
];

function WorkspaceStack() {
  const theme = useTheme().colorTheme;
  const { status, selected, offline, switching, retry } = useWorkspace();
  const { signOut } = useAuth();
  const { generation, opening } = useCapabilities();
  useRetainedRepoFrequency();
  const switched = useRef(false);
  // Once a workspace's screens are up, a lost connection must not take them,
  // and the link that opened them, away.
  const shown = useRef<string | null>(null);
  // There is no drawer behind these screens, so each offers sign-out. After a
  // failed or empty load it is also the only way to mint a fresh token when the
  // current session lacks capability scope (w11 auth contract).
  const signOutAction = () => void signOut().catch(() => undefined);
  if (switching) switched.current = true;
  if (
    status === "loading" ||
    switching ||
    (opening && shown.current !== selected?.id)
  ) {
    shown.current = null;
    if (!switched.current) return <OpeningScreen />;
    return (
      <AuthStateScreen
        titleKey="workspace.switchingTitle"
        bodyKey="workspace.switchingBody"
        busy
      />
    );
  }
  switched.current = false;
  if (status === "error") {
    return (
      <AuthStateScreen
        titleKey={offline ? "workspace.offlineTitle" : "workspace.errorTitle"}
        bodyKey={offline ? "workspace.offlineBody" : "workspace.errorBody"}
        actionKey="auth.retry"
        onAction={() => void retry().catch(() => undefined)}
        secondaryActionKey="auth.signOut"
        onSecondaryAction={signOutAction}
      />
    );
  }
  if (status === "empty") {
    return (
      <AuthStateScreen
        titleKey="workspace.emptyTitle"
        bodyKey="workspace.emptyBody"
        actionKey="auth.retry"
        onAction={() => void retry().catch(() => undefined)}
        secondaryActionKey="auth.signOut"
        onSecondaryAction={signOutAction}
      >
        <ReceivedInvites />
      </AuthStateScreen>
    );
  }
  if (status === "choose") {
    return <ChooseWorkspaceScreen onSignOut={signOutAction} />;
  }
  shown.current = selected?.id ?? null;
  return (
    <Stack
      key={generation}
      initialRouteName="(tabs)"
      screenOptions={{
        headerShown: false,
        contentStyle: { backgroundColor: theme.background },
      }}
    >
      <Stack.Screen name="(tabs)" />
      {ITEM_PAGES.map((name) => (
        <Stack.Screen key={name} name={name} dangerouslySingular />
      ))}
    </Stack>
  );
}

export default function AppLayout() {
  const { state } = useAuth();
  if (state.status === "loading") {
    return <OpeningScreen />;
  }
  // Closed until its refresh is answered, a session keeps its pages, which
  // SessionCover covers. Refused, logged out or replaced, it loses them here.
  const session = openSession(state);
  if (!session) return <SignInRedirect />;
  return (
    <WorkspaceProvider key={session.sessionId}>
      <CapabilitiesProvider>
        <NotificationsProvider>
          <AppDrawerProvider>
            <WorkspaceStack />
          </AppDrawerProvider>
        </NotificationsProvider>
      </CapabilitiesProvider>
    </WorkspaceProvider>
  );
}
