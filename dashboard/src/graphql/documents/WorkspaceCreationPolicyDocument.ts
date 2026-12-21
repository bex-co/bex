import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type WorkspaceCreationPolicyQueryVariables = Exact<{
  plan: string;
}>;

export type WorkspaceCreationPolicyQuery = { workspaceCreationPolicy: { __typename: 'WorkspaceCreationPolicy', mode: string | null, paymentRequired: boolean | null, providerAvailable: boolean | null } | null };

export const WorkspaceCreationPolicyDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"WorkspaceCreationPolicy"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"plan"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"workspaceCreationPolicy"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"plan"},"value":{"kind":"Variable","name":{"kind":"Name","value":"plan"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"mode"}},{"kind":"Field","name":{"kind":"Name","value":"paymentRequired"}},{"kind":"Field","name":{"kind":"Name","value":"providerAvailable"}}]}}]}}]} as unknown as DocumentNode<WorkspaceCreationPolicyQuery, WorkspaceCreationPolicyQueryVariables>;