import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type SetWorkspaceRequireGoogleLoginMutationVariables = Exact<{
  workspaceId: string;
  enabled: boolean;
}>;

export type SetWorkspaceRequireGoogleLoginMutation = { setWorkspaceRequireGoogleLogin: { __typename: 'Workspace', id: string | null, requireGoogleLogin: boolean | null } | null };

export const SetWorkspaceRequireGoogleLoginDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"SetWorkspaceRequireGoogleLogin"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"workspaceId"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"enabled"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"Boolean"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"setWorkspaceRequireGoogleLogin"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"workspaceId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"workspaceId"}}},{"kind":"Argument","name":{"kind":"Name","value":"enabled"},"value":{"kind":"Variable","name":{"kind":"Name","value":"enabled"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"requireGoogleLogin"}}]}}]}}]} as unknown as DocumentNode<SetWorkspaceRequireGoogleLoginMutation, SetWorkspaceRequireGoogleLoginMutationVariables>;