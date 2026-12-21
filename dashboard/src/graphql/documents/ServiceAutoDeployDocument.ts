import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type ServiceAutoDeployQueryVariables = Exact<{
  id: string;
}>;

export type ServiceAutoDeployQuery = { server: { __typename: 'Service', id: string | null, autoDeploy: boolean | null, autoDeployTrigger: string | null, autoDeployDisabledReason: string | null } | null };

export const ServiceAutoDeployDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"ServiceAutoDeploy"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"server"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"autoDeploy"}},{"kind":"Field","name":{"kind":"Name","value":"autoDeployTrigger"}},{"kind":"Field","name":{"kind":"Name","value":"autoDeployDisabledReason"}}]}}]}}]} as unknown as DocumentNode<ServiceAutoDeployQuery, ServiceAutoDeployQueryVariables>;