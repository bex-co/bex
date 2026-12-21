import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type ManagedOidcRecommendedProvidersQueryVariables = Exact<{ [key: string]: never; }>;

export type ManagedOidcRecommendedProvidersQuery = { managedOidcRecommendedProviders: Array<string> };

export const ManagedOidcRecommendedProvidersDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"ManagedOidcRecommendedProviders"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"managedOidcRecommendedProviders"}}]}}]} as unknown as DocumentNode<ManagedOidcRecommendedProvidersQuery, ManagedOidcRecommendedProvidersQueryVariables>;