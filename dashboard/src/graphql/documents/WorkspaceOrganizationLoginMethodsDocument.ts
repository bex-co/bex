import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type WorkspaceOrganizationLoginMethodsQueryVariables = Exact<{
  id: string;
}>;

export type WorkspaceOrganizationLoginMethodsQuery = { workspace: { __typename: 'Workspace', id: string | null, organization: { __typename: 'WorkspaceOrganization', id: string, allowedLoginMethods: Array<string> } | null } | null };

export const WorkspaceOrganizationLoginMethodsDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"WorkspaceOrganizationLoginMethods"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"workspace"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"organization"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"allowedLoginMethods"}}]}}]}}]}}]} as unknown as DocumentNode<WorkspaceOrganizationLoginMethodsQuery, WorkspaceOrganizationLoginMethodsQueryVariables>;