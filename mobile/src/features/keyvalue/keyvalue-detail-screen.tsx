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
  MobileKeyValueLifecycleDocument,
  MobileKeyValuePlansDocument,
  MobileResumeKeyValueDocument,
  MobileSuspendKeyValueDocument,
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
  useKeyValueActions,
} from "@/features/capabilities/api/use-resource-actions";
import {
  blockedReasonKey,
  presentAction,
  resourceDecision,
  shownDecision,
} from "@/features/capabilities/resource-actions";
import { useWorkspace } from "@/features/workspaces/workspace-provider";
import {
  KeyValueLifecycleController,
  type KeyValueLifecycleAction,
  type KeyValueLifecycleDecision,
  type KeyValueLifecycleResource,
} from "./lifecycle";
import {
  KeyValueInsightsCard,
  type KeyValueInsightsCardHandle,
} from "./keyvalue-insights-card";

const suspendKeyValue = defineSafeAction("suspend-key-value", "key-value");
const resumeKeyValue = defineSafeAction("resume-key-value", "key-value");

export function KeyValueDetailScreen({ keyValueId }: { keyValueId: string }) {
  return (
    <MissingResourceBoundary
      id={keyValueId}
      titleKey="datastores.notFoundTitle"
      bodyKey="datastores.notFoundBody"
    >
      {(onMissing) => (
        <KeyValueDetail keyValueId={keyValueId} onMissing={onMissing} />
      )}
    </MissingResourceBoundary>
  );
}

function KeyValueDetail({
  keyValueId,
  onMissing,
}: {
  keyValueId: string;
  onMissing: OnMissing;
}) {
  const { t } = useTranslations();
  const { selected } = useWorkspace();
  const workspaceId = selected?.id ?? null;
  const query = useQuery(MobileKeyValueLifecycleDocument, {
    variables: { id: keyValueId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
    notifyOnNetworkStatusChange: true,
    pollInterval: useForegroundPollInterval(),
  });
  const { error } = useLastAnswer(query);
  const {
    owned,
    shown: keyValue,
    header,
  } = useWorkspaceItem({
    typename: "KeyValue",
    id: keyValueId,
    item: query.data?.keyValue,
    error: query.error,
    onMissing,
  });
  // Authoritative lifecycle eligibility (keyValueActions) — same shared
  // semantics as Postgres: server preconditions replace the local
  // status/suspended presentation predicates.
  const actionsState = useKeyValueActions(
    owned ? keyValueId : null,
    keyValue?.status,
    keyValue?.suspended,
  );
  const actionsSnapshot =
    actionsState.status === "ready" ? actionsState.snapshot : null;
  const executable = executableSnapshot(actionsState);
  const [suspend] = useMutation(MobileSuspendKeyValueDocument);
  const [resume] = useMutation(MobileResumeKeyValueDocument);
  const mutationsRef = useRef({ suspend, resume });
  mutationsRef.current = { suspend, resume };
  const queryRef = useRef(query);
  queryRef.current = query;
  const insightsRef = useRef<KeyValueInsightsCardHandle>(null);
  const controllerRef = useRef<KeyValueLifecycleController | null>(null);
  if (!controllerRef.current) {
    controllerRef.current = new KeyValueLifecycleController({
      mutate: {
        suspend: async (id, confirmation) => {
          await mutationsRef.current.suspend({
            variables: { id, confirm: confirmation },
          });
        },
        resume: async (id) => {
          await mutationsRef.current.resume({ variables: { id } });
        },
      },
      refresh: async (id) => {
        const result = await queryRef.current.refetch();
        const resource = result.data?.keyValue;
        return resource?.id === id ? keyValueResource(resource) : null;
      },
    });
  }

  const resource = keyValue?.id ? keyValueResource(keyValue) : null;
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
    action: KeyValueLifecycleAction,
  ): KeyValueLifecycleDecision | null {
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
  // Fail closed: without the projection for this exact store, no option can
  // claim server eligibility. Key Value has no restart verb — the projection
  // never invents one, and neither does this screen.
  const keyValueDefinitions = {
    suspend: suspendKeyValue,
    resume: resumeKeyValue,
  } as const;
  const options: MobileActionOption[] =
    resource && actionsSnapshot && !error
      ? (Object.keys(keyValueDefinitions) as KeyValueLifecycleAction[]).flatMap(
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
                definition: keyValueDefinitions[action],
                target: {
                  kind: "key-value" as const,
                  id: resource.id,
                  label: resource.name,
                },
                label: t(`safeActions.actions.${action}KeyValue`),
                disabledReason: blocked,
                checking,
                run: async (serverConfirmation, _retryIdentity, accepted) => {
                  const current = resourceRef.current ?? resource;
                  const outcome = await runKeyValueAction(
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

  const refreshPage = (returning = false) =>
    Promise.all([
      query.refetch(),
      insightsRef.current?.refresh(returning) ?? Promise.resolve(),
      actionsState.refresh(),
    ]);
  const pull = usePullRefresh(() => refreshPage());
  useScreenRecovery({
    query,
    attempt: async ({ reason }) => void (await refreshPage(reason === "focus")),
  });
  const plan = usePlanName(MobileKeyValuePlansDocument, keyValue?.plan, {
    skip: !owned,
  });
  const status = resource
    ? resource.suspended === "suspended"
      ? "suspended"
      : resource.status
    : t("resources.unknownStatus");
  return (
    <DatastoreDetailLayout
      key={keyValueId}
      title={
        shownName(header?.name, header && keyValueId) ||
        t("datastores.keyValue")
      }
      subtitle={
        header?.version ? `Valkey ${header.version}` : t("datastores.keyValue")
      }
      status={status}
      details={[
        { label: t("datastores.plan"), value: plan },
        {
          label: t("dataCenter.label"),
          value: dataCenterName(t, keyValue?.dataCenter),
        },
        { label: t("datastores.id"), value: keyValue?.id, mono: true },
      ]}
      loading={query.loading && !error && !keyValue}
      error={Boolean(error)}
      refreshing={pull.refreshing}
      onRefresh={pull.onRefresh}
      options={options}
      actionsUnavailable={actionsState.status === "unavailable"}
    >
      {keyValue?.id ? (
        <KeyValueInsightsCard
          ref={insightsRef}
          resourceId={keyValue.id}
          status={keyValue.status}
          suspended={keyValue.suspended}
          inMemory={keyValue.inMemory}
        />
      ) : null}
    </DatastoreDetailLayout>
  );
}

function keyValueResource(resource: {
  id?: string | null;
  name?: string | null;
  status?: string | null;
  suspended?: string | null;
  updatedAt?: string | null;
}): KeyValueLifecycleResource {
  return {
    id: resource.id ?? "",
    name: shownName(resource.name, resource.id) || "Key Value",
    status: resource.status || "unknown",
    suspended: resource.suspended ?? null,
    updatedAt: resource.updatedAt,
  };
}

async function runKeyValueAction(
  controller: KeyValueLifecycleController,
  action: KeyValueLifecycleAction,
  resource: KeyValueLifecycleResource,
  serverConfirmation: string | undefined,
  decision: KeyValueLifecycleDecision | null,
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
