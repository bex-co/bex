import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type DatabaseParameterSpecQueryVariables = Exact<{
  id: string;
}>;

export type DatabaseParameterSpecQuery = { databaseParameterSpec: Array<{ __typename: 'DatabaseParameterSpec', name: string | null, value: string | null, observationStatus: string, observedSetting: string | null, observedUnit: string | null } | null> | null };

export const DatabaseParameterSpecDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"DatabaseParameterSpec"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"databaseParameterSpec"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"name"}},{"kind":"Field","name":{"kind":"Name","value":"value"}},{"kind":"Field","name":{"kind":"Name","value":"observationStatus"}},{"kind":"Field","name":{"kind":"Name","value":"observedSetting"}},{"kind":"Field","name":{"kind":"Name","value":"observedUnit"}}]}}]}}]} as unknown as DocumentNode<DatabaseParameterSpecQuery, DatabaseParameterSpecQueryVariables>;