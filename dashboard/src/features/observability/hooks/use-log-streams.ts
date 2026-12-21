import { useMemo } from "react";
import { useQuery } from "@apollo/client/react";
import {
  LogStreamEligibilityDocument,
  LogStreamSettingsDocument,
} from "@/graphql/definitions";
import { useWorkspace } from "@/features/workspaces/context/hooks";
import {
  workspaceReadPolicy,
  type PrimedOption,
} from "@/common/lib/fetch-policy";
import type {
  LogStreamDefaultView,
  LogStreamEligibilityView,
  LogStreamOverrideView,
} from "@/features/observability/types";

export interface UseLogStreamsResult {
  defaultStream: LogStreamDefaultView;
  overrides: LogStreamOverrideView[];
  eligibility: LogStreamEligibilityView;
  loading: boolean;
  error: Error | undefined;
}

/**
 * The workspace's log stream settings and what its plan lets a service
 * override, from bex-api's `logStreamSettings` and `ownerLogStreamEligability`
 * (w6/m1002). Neither carries a token; `hasToken` only says one is stored.
 * Until eligibility answers, nothing is offered (fail closed). `primed` on the
 * Observability page, whose loader reads both; a service's or a datastore's
 * settings read them afresh.
 */
export function useLogStreams({
  primed = false,
}: PrimedOption = {}): UseLogStreamsResult {
  const { currentWorkspaceId } = useWorkspace();
  const skip = currentWorkspaceId == null;
  const variables = { ownerId: currentWorkspaceId };
  const settings = useQuery(LogStreamSettingsDocument, {
    variables,
    skip,
    ...workspaceReadPolicy(primed),
    errorPolicy: "all",
  });
  const eligibility = useQuery(LogStreamEligibilityDocument, {
    variables,
    skip,
    ...workspaceReadPolicy(primed),
    errorPolicy: "all",
  });

  const raw = settings.data?.logStreamSettings;
  const plan = eligibility.data?.ownerLogStreamEligability;
  return useMemo(
    () => ({
      defaultStream: {
        endpoint: raw?.endpoint ?? "",
        preview: raw?.preview || "send",
        hasToken: raw?.hasToken ?? false,
      },
      overrides: (raw?.overrides ?? []).map((o) => ({
        resourceId: o.resourceId ?? "",
        setting: o.setting === "drop" ? "drop" : "send",
        endpoint: o.endpoint ?? "",
        hasToken: o.hasToken,
        resource: o.resource,
      })),
      eligibility: {
        canDrop: plan?.canDrop ?? false,
        canRedirect: plan?.canRedirect ?? false,
      },
      loading: skip || settings.loading || eligibility.loading,
      error: settings.error ?? eligibility.error,
    }),
    [
      raw,
      plan,
      skip,
      settings.loading,
      eligibility.loading,
      settings.error,
      eligibility.error,
    ],
  );
}
