import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type ExternalUrlKeyValuesQueryVariables = Exact<{
  ownerId?: string | null | undefined;
}>;

export type ExternalUrlKeyValuesQuery = { keyValues: Array<{ __typename: 'KeyValue', id: string | null, ownerId: string | null, externalUrlHost: string | null, internalAuth: boolean | null, internalAuthOptional: boolean | null } | null> | null };

export const ExternalUrlKeyValuesDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"ExternalUrlKeyValues"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"ownerId"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"keyValues"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"ownerId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"ownerId"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"ownerId"}},{"kind":"Field","name":{"kind":"Name","value":"externalUrlHost"}},{"kind":"Field","name":{"kind":"Name","value":"internalAuth"}},{"kind":"Field","name":{"kind":"Name","value":"internalAuthOptional"}}]}}]}}]} as unknown as DocumentNode<ExternalUrlKeyValuesQuery, ExternalUrlKeyValuesQueryVariables>;