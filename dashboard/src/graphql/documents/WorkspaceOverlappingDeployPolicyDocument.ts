import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type WorkspaceOverlappingDeployPolicyQueryVariables = Exact<{
  id: string;
}>;

export type WorkspaceOverlappingDeployPolicyQuery = { workspace: { __typename: 'Workspace', id: string | null, overlappingDeployPolicy: string } | null };

export const WorkspaceOverlappingDeployPolicyDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"WorkspaceOverlappingDeployPolicy"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"workspace"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"overlappingDeployPolicy"}}]}}]}}]} as unknown as DocumentNode<WorkspaceOverlappingDeployPolicyQuery, WorkspaceOverlappingDeployPolicyQueryVariables>;