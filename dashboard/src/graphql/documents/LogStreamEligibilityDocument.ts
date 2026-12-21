import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type LogStreamEligibilityQueryVariables = Exact<{
  ownerId?: string | null | undefined;
}>;

export type LogStreamEligibilityQuery = { ownerLogStreamEligability: { __typename: 'LogStreamEligibility', ownerId: string | null, plan: string | null, canDrop: boolean, canRedirect: boolean } | null };

export const LogStreamEligibilityDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"LogStreamEligibility"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"ownerId"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"ownerLogStreamEligability"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"ownerId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"ownerId"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"ownerId"}},{"kind":"Field","name":{"kind":"Name","value":"plan"}},{"kind":"Field","name":{"kind":"Name","value":"canDrop"}},{"kind":"Field","name":{"kind":"Name","value":"canRedirect"}}]}}]}}]} as unknown as DocumentNode<LogStreamEligibilityQuery, LogStreamEligibilityQueryVariables>;