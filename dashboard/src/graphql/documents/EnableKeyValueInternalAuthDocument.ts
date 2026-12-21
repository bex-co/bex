import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type EnableKeyValueInternalAuthMutationVariables = Exact<{
  id: string;
}>;

export type EnableKeyValueInternalAuthMutation = { enableKeyValueInternalAuth: { __typename: 'KeyValue', id: string | null, internalAuth: boolean | null } | null };

export const EnableKeyValueInternalAuthDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"EnableKeyValueInternalAuth"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"enableKeyValueInternalAuth"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"internalAuth"}}]}}]}}]} as unknown as DocumentNode<EnableKeyValueInternalAuthMutation, EnableKeyValueInternalAuthMutationVariables>;