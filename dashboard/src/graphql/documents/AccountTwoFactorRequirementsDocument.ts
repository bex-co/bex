import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type AccountTwoFactorRequirementsQueryVariables = Exact<{ [key: string]: never; }>;

export type AccountTwoFactorRequirementsQuery = { accountTwoFactorRequirements: { __typename: 'AccountTwoFactorRequirements', enrolled: boolean, requiredBy: Array<string> } };

export const AccountTwoFactorRequirementsDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"AccountTwoFactorRequirements"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"accountTwoFactorRequirements"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"enrolled"}},{"kind":"Field","name":{"kind":"Name","value":"requiredBy"}}]}}]}}]} as unknown as DocumentNode<AccountTwoFactorRequirementsQuery, AccountTwoFactorRequirementsQueryVariables>;