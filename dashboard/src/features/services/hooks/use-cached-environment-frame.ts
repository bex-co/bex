import { useQuery } from "@apollo/client/react";
import { useParams } from "@tanstack/react-router";
import {
  EnvVarKeysDocument,
  SecretFileNamesDocument,
} from "@/graphql/definitions";
import { useCachedSecretFilesAccess } from "@/features/services/hooks/use-cached-service-type";
import {
  envVarKeyCount,
  envVarKeysFirstPage,
} from "@/features/services/hooks/use-env-vars";
import {
  secretFileNameCount,
  secretFileNamesFirstPage,
} from "@/features/services/hooks/use-secret-files";
import type { SecretFilesAccess } from "@/features/services/lib/service-type";

/**
 * What a resource's Environment frame knows before its page does: how many
 * variables and secret files its cards list, each `undefined` while not known,
 * and for a service which Secret Files card it has.
 */
export interface CachedEnvironmentFrame {
  env?: number;
  files?: number;
  secretFilesAccess?: SecretFilesAccess;
}

/**
 * The service's or build source's Environment as Apollo's cache holds it, for
 * the route's frame (w1/211): each list counted once the page's own read of it
 * is cached (an earlier visit this session), and a service's Secret Files kind
 * once its own read is. Until then the frame draws the representative counts.
 * The frame never fetches, as each list read is an audited read of sensitive
 * names; the cache-only watch draws it again if a read lands.
 */
export function useCachedEnvironmentFrame(
  param: "serviceId" | "buildSourceId",
): CachedEnvironmentFrame {
  const id = (
    useParams({ strict: false }) as Record<string, string | undefined>
  )[param];
  const env = useQuery(EnvVarKeysDocument, {
    variables: envVarKeysFirstPage(id ?? ""),
    skip: !id,
    fetchPolicy: "cache-only",
  });
  const files = useQuery(SecretFileNamesDocument, {
    variables: secretFileNamesFirstPage(id ?? ""),
    skip: !id,
    fetchPolicy: "cache-only",
  });
  const access = useCachedSecretFilesAccess(
    param === "serviceId" ? (id ?? "") : "",
  );
  return {
    env: env.data ? envVarKeyCount(env.data.envVars) : undefined,
    files: files.data ? secretFileNameCount(files.data.secretFiles) : undefined,
    secretFilesAccess: access ?? undefined,
  };
}
