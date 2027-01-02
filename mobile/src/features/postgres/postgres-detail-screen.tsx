import { useRef } from "react";
import { useMutation, useQuery } from "@apollo/client/react";
import { hasAuthoritativeCurrentEvidence } from "@/common/apollo/authoritative-evidence";
import { useLastAnswer } from "@/common/apollo/use-last-answer";
import {
  defineSafeAction,
  mobileLifecycleResult,
  type MobileActionOption,
  type MobileActionRunResult,
} from "@/components/safe-action";
import { usePullRefresh } from "@/common/hooks/use-pull-refresh";
import {
  useForegroundPollInterval,
  useScreenRecovery,
} from "@/common/hooks/use-recovery";
import { useTranslations } from "@/common/hooks/use-translations";
import { dataCenterName } from "@/common/data-center";
import { shownName } from "@/common/shown-name";
import {
  MobilePostgresLifecycleDocument,
  MobilePostgresPlansDocument,
  MobileRestartPostgresDocument,
  MobileResumePostgresDocument,
  MobileSuspendPostgresDocument,
} from "@/generated-graphql";
import { DatastoreDetailLayout } from "@/features/resources/datastore-detail-layout";
import { usePlanName } from "@/features/resources/use-plan-name";
import {
  MissingResourceBoundary,
  useWorkspaceItem,
  type OnMissing,
} from "@/features/resources/missing-resource";
import {
  executableSnapshot,
  useDatabaseActions,
} from "@/features/capabilities/api/use-resource-actions";
import {
  blockedReasonKey,
  presentAction,
  resourceDecision,
  shownDecision,
} from "@/features/capabilities/resource-actions";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import {
  PostgresLifecycleController,
  type PostgresLifecycleAction,
  type PostgresLifecycleDecision,
  type PostgresLifecycleResource,
} from "./lifecycle";
import {
  PostgresInsightsCard,
  type PostgresInsightsCardHandle,
} from "./postgres-insights-card";

const restartDatabase = defineSafeAction("restart-database", "database");
const suspendDatabase = defineSafeAction("suspend-database", "database");
const resumeDatabase = defineSafeAction("resume-database", "database");

export function PostgresDetailScreen({ databaseId }: { databaseId: string }) {
  return (
    <MissingResourceBoundary
      id={databaseId}
      titleKey="datastores.notFoundTitle"
      bodyKey="datastores.notFoundBody"
    >
      {(onMissing) => (
        <PostgresDetail databaseId={databaseId} onMissing={onMissing} />
      )}
    </MissingResourceBoundary>
  );
}

function PostgresDetail({
  databaseId,
  onMissing,
}: {
  databaseId: string;
  onMissing: OnMissing;
}) {
  const { t } = useTranslations();
  const { selected } = useWorkspace();
  const workspaceId = selected?.id ?? null;
  const query = useQuery(MobilePostgresLifecycleDocument, {
    variables: { id: databaseId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: useForegroundPollInterval(),
  });
  const { error } = useLastAnswer(query);
  const {
    owned,
    shown: database,
    header,
  } = useWorkspaceItem({
    typename: "Database",
    id: databaseId,
    item: query.data?.database,
    error: query.error,
    onMissing,
  });
  // Authoritative lifecycle eligibility (databaseActions): the server's
  // protected-environment and billing preconditions replace the local
  // status/suspended presentation predicates.
  const actionsState = useDatabaseActions(
    owned ? databaseId : null,
    database?.status,
    database?.suspended,
  );
  const actionsSnapshot =
    actionsState.status === "ready" ? actionsState.snapshot : null;
  const executable = executableSnapshot(actionsState);
  const [suspend] = useMutation(MobileSuspendPostgresDocument);
  const [resume] = useMutation(MobileResumePostgresDocument);
  const [restart] = useMutation(MobileRestartPostgresDocument);
  const mutationsRef = useRef({ suspend, resume, restart });
  mutationsRef.current = { suspend, resume, restart };
  const queryRef = useRef(query);
  queryRef.current = query;
  const insightsRef = useRef<PostgresInsightsCardHandle>(null);
  const controllerRef = useRef<PostgresLifecycleController | null>(null);
  if (!controllerRef.current) {
    controllerRef.current = new PostgresLifecycleController({
      mutate: {
        suspend: async (id, confirmation) => {
          await mutationsRef.current.suspend({
            variables: { id, confirm: confirmation },
          });
        },
        resume: async (id) => {
          await mutationsRef.current.resume({ variables: { id } });
        },
        restart: async (id) => {
          await mutationsRef.current.restart({ variables: { id } });
        },
      },
      refresh: async (id) => {
        const result = await queryRef.current.refetch();
        const resource = result.data?.database;
        return resource?.id === id ? postgresResource(resource) : null;
      },
    });
  }

  const resource = database?.id ? postgresResource(database) : null;
  // Confirm-time reads: the run closures below execute when the user confirms,
  // not when the option rendered, so they re-read the CURRENT projection
  // snapshot. A flipped outcome or precondition fails in the controller
  // instead of silently reusing the earlier confirmation.
  const resourceRef = useRef(resource);
  resourceRef.current = resource;
  const actionsSnapshotRef = useRef(executable);
  actionsSnapshotRef.current = executable;
  const workspaceIdRef = useRef(workspaceId);
  workspaceIdRef.current = workspaceId;
  function gateFor(
    action: PostgresLifecycleAction,
  ): PostgresLifecycleDecision | null {
    const snapshot = actionsSnapshotRef.current;
    const current = resourceRef.current;
    if (!snapshot || !current) return null;
    const decision = resourceDecision(
      snapshot,
      workspaceIdRef.current,
      current.id,
      action,
    );
    return decision
      ? { outcome: decision.outcome, precondition: decision.precondition }
      : null;
  }
  const hasCurrentEvidence = hasAuthoritativeCurrentEvidence({
    networkStatus: query.networkStatus,
    error: query.error,
    hasData: Boolean(resource),
  });
  const checking = !hasCurrentEvidence || !executable;
  // Fail closed: without the projection for this exact database, no option
  // can claim server eligibility. Denied actions are absent; permitted-but-
  // blocked actions stay visible with their reason. The protected-environment
  // precondition stays an enabled option — the safe-action dialog presents
  // the server phrase as the explicit second confirmation step.
  const postgresDefinitions = {
    restart: restartDatabase,
    suspend: suspendDatabase,
    resume: resumeDatabase,
  } as const;
  const options: MobileActionOption[] =
    resource && actionsSnapshot && !error
      ? (Object.keys(postgresDefinitions) as PostgresLifecycleAction[]).flatMap(
          (action) => {
            const decision = shownDecision(
              actionsSnapshot,
              workspaceId,
              resource.id,
              action,
            );
            const presentation = presentAction(decision);
            if (presentation.kind === "hidden") return [];
            const blocked =
              presentation.kind === "blocked"
                ? t(blockedReasonKey(presentation.precondition, action))
                : undefined;
            return [
              {
                key: action,
                definition: postgresDefinitions[action],
                target: {
                  kind: "database" as const,
                  id: resource.id,
                  label: resource.name,
                },
                label: t(`safeActions.actions.${action}Database`),
                disabledReason: blocked,
                checking,
                run: async (serverConfirmation, _retryIdentity, accepted) => {
                  const current = resourceRef.current ?? resource;
                  const outcome = await runPostgresAction(
                    controllerRef.current!,
                    action,
                    current,
                    serverConfirmation,
                    gateFor(action),
                    accepted,
                  );
                  void actionsState.refresh().catch(() => undefined);
                  return outcome;
                },
              },
            ];
          },
        )
      : [];

  const refreshPage = () =>
    Promise.all([
      query.refetch(),
      insightsRef.current?.refresh() ?? Promise.resolve(),
      actionsState.refresh(),
    ]);
  const pull = usePullRefresh(refreshPage);
  useScreenRecovery({
    query,
    attempt: async () => void (await refreshPage()),
  });
  const plan = usePlanName(MobilePostgresPlansDocument, database?.plan, {
    skip: !owned,
  });
  const status = resource
    ? resource.suspended === "suspended"
      ? "suspended"
      : resource.status
    : t("resources.unknownStatus");
  return (
    <DatastoreDetailLayout
      key={databaseId}
      title={
        shownName(header?.name, header && databaseId) ||
        t("datastores.postgres")
      }
      subtitle={
        header?.version
          ? `PostgreSQL ${header.version}`
          : t("datastores.postgres")
      }
      status={status}
      details={[
        { label: t("datastores.plan"), value: plan },
        {
          label: t("dataCenter.label"),
          value: dataCenterName(t, database?.dataCenter),
        },
        { label: t("datastores.id"), value: database?.id, mono: true },
      ]}
      loading={query.loading && !error && !database}
      error={Boolean(error)}
      refreshing={pull.refreshing}
      onRefresh={pull.onRefresh}
      options={options}
      actionsUnavailable={actionsState.status === "unavailable"}
    >
      {database?.id ? (
        <PostgresInsightsCard
          ref={insightsRef}
          databaseId={database.id}
          status={database.status}
          suspended={database.suspended}
        />
      ) : null}
    </DatastoreDetailLayout>
  );
}

function postgresResource(resource: {
  id?: string | null;
  name?: string | null;
  status?: string | null;
  suspended?: string | null;
  updatedAt?: string | null;
}): PostgresLifecycleResource {
  return {
    id: resource.id ?? "",
    name: shownName(resource.name, resource.id) || "Postgres",
    status: resource.status || "unknown",
    suspended: resource.suspended ?? null,
    updatedAt: resource.updatedAt,
  };
}

async function runPostgresAction(
  controller: PostgresLifecycleController,
  action: PostgresLifecycleAction,
  resource: PostgresLifecycleResource,
  serverConfirmation: string | undefined,
  decision: PostgresLifecycleDecision | null,
  onAccepted?: () => void,
): Promise<MobileActionRunResult> {
  const result = await controller.run({
    action,
    resource,
    confirmed: true,
    serverConfirmation,
    decision,
    onAccepted,
  });
  return mobileLifecycleResult(result);
}
