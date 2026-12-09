import { useApolloClient, useMutation, useQuery } from "@apollo/client/react";
import {
  CreateRegistryCredentialDocument,
  ServicesForRegistryCredentialDocument,
  UpdateRegistryCredentialOnServicesDocument,
  ValidateRegistryCredentialUpdateDocument,
} from "@/graphql/definitions";
import type { RegistryCredentialInput } from "@/graphql/schema-types";

export function useRegistryCredentialReplacement(id: string) {
  const client = useApolloClient();
  const [create] = useMutation(CreateRegistryCredentialDocument);
  const [move] = useMutation(UpdateRegistryCredentialOnServicesDocument);
  const { data, loading, error, refetch } = useQuery(
    ServicesForRegistryCredentialDocument,
    { variables: { registryCredentialId: id }, fetchPolicy: "network-only" },
  );

  return {
    services: data?.servicesForRegistryCredential ?? [],
    loading,
    error,
    refetch,
    async validate(replacement: string | RegistryCredentialInput) {
      const { data } = await client.query({
        query: ValidateRegistryCredentialUpdateDocument,
        variables:
          typeof replacement === "string"
            ? { id, replaceWithExistingId: replacement }
            : { id, replaceWithNew: replacement },
        fetchPolicy: "no-cache",
      });
      return data?.validateRegistryCredentialUpdate;
    },
    async createReplacement(replacement: RegistryCredentialInput) {
      const { data } = await create({
        variables: {
          ownerId: replacement.ownerId,
          registry: replacement.registryType,
          host: replacement.host,
          name: replacement.name,
          username: replacement.username,
          authToken: replacement.authToken,
        },
      });
      return data?.createRegistryCredential?.id;
    },
    async moveBindings(replacementID: string) {
      const { data } = await move({
        variables: {
          existingRegistryCredentialId: id,
          newRegistryCredentialId: replacementID,
        },
      });
      return data?.updateRegistryCredentialOnServices === true;
    },
  };
}
