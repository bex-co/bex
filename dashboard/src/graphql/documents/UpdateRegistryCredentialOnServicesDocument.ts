import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type UpdateRegistryCredentialOnServicesMutationVariables = Exact<{
  existingRegistryCredentialId: string;
  newRegistryCredentialId: string;
}>;

export type UpdateRegistryCredentialOnServicesMutation = { updateRegistryCredentialOnServices: boolean | null };

export const UpdateRegistryCredentialOnServicesDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"UpdateRegistryCredentialOnServices"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"existingRegistryCredentialId"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"newRegistryCredentialId"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"updateRegistryCredentialOnServices"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"existingRegistryCredentialId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"existingRegistryCredentialId"}}},{"kind":"Argument","name":{"kind":"Name","value":"newRegistryCredentialId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"newRegistryCredentialId"}}}]}]}}]} as unknown as DocumentNode<UpdateRegistryCredentialOnServicesMutation, UpdateRegistryCredentialOnServicesMutationVariables>;