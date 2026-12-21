import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type SetKeyValueMaxmemoryPolicyMutationVariables = Exact<{
  id: string;
  maxmemoryPolicy: string;
}>;

export type SetKeyValueMaxmemoryPolicyMutation = { setKeyValueMaxmemoryPolicy: { __typename: 'KeyValue', id: string | null, maxmemoryPolicy: string | null } | null };

export const SetKeyValueMaxmemoryPolicyDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"SetKeyValueMaxmemoryPolicy"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"maxmemoryPolicy"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"setKeyValueMaxmemoryPolicy"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}},{"kind":"Argument","name":{"kind":"Name","value":"maxmemoryPolicy"},"value":{"kind":"Variable","name":{"kind":"Name","value":"maxmemoryPolicy"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"maxmemoryPolicy"}}]}}]}}]} as unknown as DocumentNode<SetKeyValueMaxmemoryPolicyMutation, SetKeyValueMaxmemoryPolicyMutationVariables>;