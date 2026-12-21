import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type KeyValueMaxmemoryPolicyQueryVariables = Exact<{
  id: string;
}>;

export type KeyValueMaxmemoryPolicyQuery = { keyValue: { __typename: 'KeyValue', id: string | null, maxmemoryPolicy: string | null } | null };

export const KeyValueMaxmemoryPolicyDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"KeyValueMaxmemoryPolicy"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"keyValue"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"maxmemoryPolicy"}}]}}]}}]} as unknown as DocumentNode<KeyValueMaxmemoryPolicyQuery, KeyValueMaxmemoryPolicyQueryVariables>;