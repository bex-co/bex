import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type UpdateDatabaseDiskSizeMutationVariables = Exact<{
  id: string;
  diskSizeGB: number;
}>;

export type UpdateDatabaseDiskSizeMutation = { updateDatabaseDiskSize: { __typename: 'Database', id: string | null, status: string | null, diskSizeGB: number | null } | null };

export const UpdateDatabaseDiskSizeDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"UpdateDatabaseDiskSize"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"diskSizeGB"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"Int"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"updateDatabaseDiskSize"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}},{"kind":"Argument","name":{"kind":"Name","value":"diskSizeGB"},"value":{"kind":"Variable","name":{"kind":"Name","value":"diskSizeGB"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"status"}},{"kind":"Field","name":{"kind":"Name","value":"diskSizeGB"}}]}}]}}]} as unknown as DocumentNode<UpdateDatabaseDiskSizeMutation, UpdateDatabaseDiskSizeMutationVariables>;