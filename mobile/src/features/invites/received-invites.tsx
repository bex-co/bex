import { useMemo, useRef, useState } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import { StyleSheet, View } from "react-native";
import { Text } from "@/components/text";
import { Button } from "@/components/button";
import { DashboardCard } from "@/components/dashboard-card";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { useTranslations } from "@/common/hooks/use-translations";
import { withinTimeLimit } from "@/common/time-limit";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  refreshMountedWorkspaces,
  useWorkspace,
} from "@/features/workspaces/workspace-provider";
import { MobileReceivedInvitesDocument } from "@/generated-graphql";
import {
  ApolloInviteAcceptanceClient,
  receivedInvites,
  type ReceivedInvite,
} from "./graphql-client";
import {
  ACCEPT_LIMIT_MS,
  classifyInviteAcceptanceError,
  inviteFailureKey,
  type AcceptedMembership,
} from "./invite-controller";

const INVITES_POLL_MS = 60_000;

/**
 * Invites waiting for the signed-in person's own email. Signing in joins
 * nothing by itself, so each one is accepted here, or from its emailed link.
 */
export function ReceivedInvites() {
  const { t } = useTranslations();
  const theme = useTheme().colorTheme;
  const apollo = useApolloClient();
  const client = useMemo(
    () => new ApolloInviteAcceptanceClient(apollo),
    [apollo],
  );
  const { workspaces, selected, switchWorkspace } = useWorkspace();
  const query = useQuery(MobileReceivedInvitesDocument, {
    fetchPolicy: "no-cache",
    pollInterval: useForegroundPollInterval(INVITES_POLL_MS),
  });
  const { data, refetch } = query;
  useScreenRecovery({
    query,
    everyMs: INVITES_POLL_MS,
    attempt: async () => void (await refetch()),
  });
  const joiningRef = useRef(false);
  const [joining, setJoining] = useState<string | null>(null);
  const [failure, setFailure] = useState<{ id: string; key: string } | null>(
    null,
  );
  const [joined, setJoined] = useState<AcceptedMembership | null>(null);
  const invites = receivedInvites(data);

  const join = async (invite: ReceivedInvite) => {
    if (joiningRef.current) return;
    joiningRef.current = true;
    setJoining(invite.id);
    setFailure(null);
    try {
      setJoined(
        await withinTimeLimit(
          (signal) => client.acceptReceived(invite, signal),
          { limitMs: ACCEPT_LIMIT_MS },
        ),
      );
    } catch (error) {
      setFailure({
        id: invite.id,
        key: inviteFailureKey(classifyInviteAcceptanceError(error)),
      });
    } finally {
      // An ambiguous outcome is settled by what the server now reports.
      await Promise.allSettled([refetch(), refreshMountedWorkspaces()]);
      joiningRef.current = false;
      setJoining(null);
    }
  };

  // A refusal can also remove the invite, so its reason must not go with it.
  const orphanFailure =
    failure && !invites.some((invite) => invite.id === failure.id)
      ? failure
      : null;
  if (!invites.length && !joined && !orphanFailure) return null;

  const openable =
    joined?.kind === "workspace" &&
    joined.id !== selected?.id &&
    workspaces.some((workspace) => workspace.id === joined.id);

  return (
    <DashboardCard title={t("invite.received.title")}>
      <View style={styles.list}>
        {joined ? (
          <View accessibilityLiveRegion="polite" style={styles.row}>
            <Text style={[styles.name, { color: theme.foreground }]}>
              {t("invite.acceptedBody", { name: joined.name || joined.id })}
            </Text>
            {openable ? (
              <Button
                type="outline"
                onPress={() =>
                  void switchWorkspace(joined.id).catch(() => undefined)
                }
              >
                {t("invite.received.open")}
              </Button>
            ) : null}
          </View>
        ) : null}
        {invites.map((invite) => (
          <View key={invite.id} style={styles.row}>
            <Text style={[styles.name, { color: theme.foreground }]}>
              {invite.inviter
                ? t("invite.received.from", {
                    inviter: invite.inviter,
                    name: invite.name,
                  })
                : t("invite.received.to", { name: invite.name })}
            </Text>
            {failure?.id === invite.id ? (
              <Text accessibilityRole="alert" style={{ color: theme.error }}>
                {t(failure.key)}
              </Text>
            ) : null}
            <Button
              onPress={() => void join(invite)}
              disabled={joining !== null}
              loading={joining === invite.id}
              accessibilityLabel={`${t("invite.accept")}: ${invite.name}`}
            >
              {t("invite.accept")}
            </Button>
          </View>
        ))}
        {orphanFailure ? (
          <Text accessibilityRole="alert" style={{ color: theme.error }}>
            {t(orphanFailure.key)}
          </Text>
        ) : null}
      </View>
    </DashboardCard>
  );
}

const styles = StyleSheet.create({
  list: { gap: space.lg },
  row: { gap: space.md },
  name: {
    fontSize: fontSizes.md,
    fontWeight: fontWeights.medium,
    lineHeight: 22,
  },
});
