import { useQuery } from "@apollo/client/react";
import { useParams } from "@tanstack/react-router";
import {
  EnvVarKeysDocument,
  SecretFileNamesDocument,
} from "@/graphql/definitions";
import {
  useCachedSecretFilesAccess,
  useCachedServiceType,
} from "@/features/services/hooks/use-cached-service-type";
import {
  envVarKeyCount,
  envVarKeysFirstPage,
  secretFileNameCount,
  secretFileNamesFirstPage,
} from "@/features/services/lib/env-frame-helpers";
import type { SecretFilesAccess } from "@/features/services/lib/service-type";

/**
 * What a resource's Environment frame knows before its page does: how many
 * variables and secret files its cards list, each `undefined` while not known,
 * and for a service its type and which Secret Files card it has.
 */
export interface CachedEnvironmentFrame {
  env?: number;
  files?: number;
  serviceType?: string;
  secretFilesAccess?: SecretFilesAccess;
}

/**
 * The service's or build source's Environment as Apollo's cache holds it, for
 * the route's frame (w1/211): each list counted once the page's own read of it
 * is cached (an earlier visit this session), and a service's type and Secret
 * Files kind once a read names them. Until then the frame draws the
 * representative counts. The frame never fetches, as each list read is an
 * audited read of sensitive names; the cache-only watch draws it again if a
 * read lands.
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
  const serviceId = param === "serviceId" ? (id ?? "") : "";
  const type = useCachedServiceType(serviceId);
  const access = useCachedSecretFilesAccess(serviceId);
  return {
    env: env.data ? envVarKeyCount(env.data.envVars) : undefined,
    files: files.data ? secretFileNameCount(files.data.secretFiles) : undefined,
    serviceType: type ?? undefined,
    secretFilesAccess: access ?? undefined,
  };
}
