import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type PurgeServiceCacheMutationVariables = Exact<{
  id: string;
  confirm?: string | null | undefined;
}>;

export type PurgeServiceCacheMutation = { purgeServiceCache: { __typename: 'Service', id: string | null, plan: string | null, runningPlan: string | null, cacheProfile: string | null, savedCacheProfile: string | null } | null };

export const PurgeServiceCacheDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"PurgeServiceCache"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"confirm"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"purgeServiceCache"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}},{"kind":"Argument","name":{"kind":"Name","value":"confirm"},"value":{"kind":"Variable","name":{"kind":"Name","value":"confirm"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"plan"}},{"kind":"Field","name":{"kind":"Name","value":"runningPlan"}},{"kind":"Field","name":{"kind":"Name","value":"cacheProfile"}},{"kind":"Field","name":{"kind":"Name","value":"savedCacheProfile"}}]}}]}}]} as unknown as DocumentNode<PurgeServiceCacheMutation, PurgeServiceCacheMutationVariables>;