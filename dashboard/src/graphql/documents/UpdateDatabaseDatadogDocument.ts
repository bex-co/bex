import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type UpdateDatabaseDatadogMutationVariables = Exact<{
  id: string;
  datadogAPIKey?: string | null | undefined;
  datadogSite?: string | null | undefined;
}>;

export type UpdateDatabaseDatadogMutation = { updateDatabaseDatadogAPIKey: { __typename: 'Database', id: string | null, hasDatadogAPIKey: boolean | null } | null };

export const UpdateDatabaseDatadogDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"mutation","name":{"kind":"Name","value":"UpdateDatabaseDatadog"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"id"}},"type":{"kind":"NonNullType","type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"datadogAPIKey"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}},{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"datadogSite"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"updateDatabaseDatadogAPIKey"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"id"},"value":{"kind":"Variable","name":{"kind":"Name","value":"id"}}},{"kind":"Argument","name":{"kind":"Name","value":"datadogAPIKey"},"value":{"kind":"Variable","name":{"kind":"Name","value":"datadogAPIKey"}}},{"kind":"Argument","name":{"kind":"Name","value":"datadogSite"},"value":{"kind":"Variable","name":{"kind":"Name","value":"datadogSite"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"hasDatadogAPIKey"}}]}}]}}]} as unknown as DocumentNode<UpdateDatabaseDatadogMutation, UpdateDatabaseDatadogMutationVariables>;