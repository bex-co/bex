import { useApolloClient } from "@apollo/client/react";
import { EnvironmentsDocument } from "@/graphql/definitions";
import {
  mapEnvironments,
  type EnvironmentView,
} from "@/features/environments/hooks/use-environments";
import { inEnvironment } from "@/features/environments/lib/link-id";

export interface CachedEnvironment {
  environment: EnvironmentView;
  /** The project has no other: its Delete card then refuses, as Render's. */
  onlyEnvironment: boolean;
}

/**
 * An environment as the project's list already in Apollo's cache has it,
 * without issuing a request. The project page read that list before its
 * section's ••• menu could open the settings page, whose loading frame draws
 * the cards' data-dependent parts from it (w1/m683). Null while no read has
 * listed the environment.
 */
export function useCachedEnvironment(
  projectId: string,
  environmentId: string,
): CachedEnvironment | null {
  const client = useApolloClient();
  const environments = mapEnvironments(
    client.cache.readQuery({
      query: EnvironmentsDocument,
      variables: { projectId },
    })?.environments,
  );
  const environment = environments.find((candidate) =>
    inEnvironment(environmentId, candidate.id),
  );
  return environment
    ? { environment, onlyEnvironment: environments.length === 1 }
    : null;
}
