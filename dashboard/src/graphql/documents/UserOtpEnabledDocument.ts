import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type UserOtpEnabledQueryVariables = Exact<{ [key: string]: never; }>;

export type UserOtpEnabledQuery = { user: { __typename: 'User', id: string, otpEnabled: boolean } | null };

export const UserOtpEnabledDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"UserOtpEnabled"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"user"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"id"}},{"kind":"Field","name":{"kind":"Name","value":"otpEnabled"}}]}}]}}]} as unknown as DocumentNode<UserOtpEnabledQuery, UserOtpEnabledQueryVariables>;