import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type SetPipelineSpendLimitMutationVariables = Exact<{
  workspaceId: string;
  spendLimitUsd?: string | null | undefined;
}>;

export type SetPipelineSpendLimitMutation = { setPipelineSpendLimit: { __typename: 'PipelineSettings', workspaceId: string, spendLimitUsd: string | null } | null };

export const SetPipelineSpendLimitDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"SetPipelineSpendLimit"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"workspaceId"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"spendLimitUsd"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"setPipelineSpendLimit"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"workspaceId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"workspaceId"}}},{"kind":"Argument","name":{"kind":"Name","value":"spendLimitUsd"},"value":{"kind":"Variable","name":{"kind":"Name","value":"spendLimitUsd"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"workspaceId"}},{"kind":"Field","name":{"kind":"Name","value":"spendLimitUsd"}}]}}]}}]} as unknown as DocumentNode<SetPipelineSpendLimitMutation, SetPipelineSpendLimitMutationVariables>;