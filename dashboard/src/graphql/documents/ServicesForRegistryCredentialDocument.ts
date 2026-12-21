import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type ServicesForRegistryCredentialQueryVariables = Exact<{
  registryCredentialId: string;
}>;

export type ServicesForRegistryCredentialQuery = { servicesForRegistryCredential: Array<{ __typename: 'RegistryCredentialService', id: string | null, name: string | null, userFacingTypeSlug: string | null } | null> | null };

export const ServicesForRegistryCredentialDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"ServicesForRegistryCredential"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"registryCredentialId"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"servicesForRegistryCredential"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"registryCredentialId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"registryCredentialId"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"name"}},{"kind":"Field","name":{"kind":"Name","value":"userFacingTypeSlug"}}]}}]}}]} as unknown as DocumentNode<ServicesForRegistryCredentialQuery, ServicesForRegistryCredentialQueryVariables>;