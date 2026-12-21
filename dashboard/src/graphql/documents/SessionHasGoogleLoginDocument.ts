import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type SessionHasGoogleLoginQueryVariables = Exact<{ [key: string]: never; }>;

export type SessionHasGoogleLoginQuery = { session: { __typename: 'Session', hasGoogleLogin: boolean } };

export const SessionHasGoogleLoginDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"SessionHasGoogleLogin"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"session"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"hasGoogleLogin"}}]}}]}}]} as unknown as DocumentNode<SessionHasGoogleLoginQuery, SessionHasGoogleLoginQueryVariables>;