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
import { useAnnounced } from "@/common/hooks/use-announced";
import { useTranslations } from "@/common/hooks/use-translations";
import { withinTimeLimit } from "@/common/time-limit";
import { fontSizes, fontWeights, space, useTheme } from "@/common/theme";
import {
  refreshMountedWorkspaces,
  useWorkspace,
} from "@/features/workspaces/workspace-provider";
import { MobileReceivedInvitesDocument } from "@/generated-graphql";
import {
  ApolloInviteClient,
  receivedInvites,
  type ReceivedInvite,
} from "./graphql-client";
import {
  ACCEPT_LIMIT_MS,
  classifyInviteAcceptanceError,
  invitationText,
  inviteFailureKey,
  membershipName,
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
  const client = useMemo(() => new ApolloInviteClient(apollo), [apollo]);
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
  const [joined, setJoined] = useState<AcceptedMembership[]>([]);
  const invites = receivedInvites(data);
  const joinedText = (membership: AcceptedMembership) =>
    t("invite.acceptedBody", { name: membershipName(membership) });
  useAnnounced([...joined.map(joinedText), failure && t(failure.key)]);

  const join = async (invite: ReceivedInvite) => {
    if (joiningRef.current) return;
    joiningRef.current = true;
    setJoining(invite.id);
    setFailure(null);
    try {
      const membership = await withinTimeLimit(
        (signal) => client.acceptReceived(invite, signal),
        { limitMs: ACCEPT_LIMIT_MS },
      );
      setJoined((before) => [
        ...before.filter(({ id }) => id !== membership.id),
        membership,
      ]);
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
  if (!invites.length && !joined.length && !orphanFailure) return null;

  const openable = ({ kind, id }: AcceptedMembership) =>
    kind === "workspace" &&
    id !== selected?.id &&
    workspaces.some((workspace) => workspace.id === id);

  return (
    <DashboardCard title={t("invite.received.title")}>
      <View style={styles.list}>
        {joined.map((membership) => (
          <View key={membership.id} style={styles.row}>
            <Text style={[styles.name, { color: theme.foreground }]}>
              {joinedText(membership)}
            </Text>
            {openable(membership) ? (
              <Button
                type="outline"
                onPress={() =>
                  void switchWorkspace(membership.id).catch(() => undefined)
                }
                accessibilityLabel={`${t("invite.received.open")}: ${membershipName(membership)}`}
              >
                {t("invite.received.open")}
              </Button>
            ) : null}
          </View>
        ))}
        {invites.map((invite) => (
          <View key={invite.id} style={styles.row}>
            <Text style={[styles.name, { color: theme.foreground }]}>
              {invitationText(t, invite)}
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
