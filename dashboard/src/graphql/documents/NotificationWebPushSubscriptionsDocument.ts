import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type NotificationWebPushSubscriptionsQueryVariables = Exact<{ [key: string]: never; }>;

export type NotificationWebPushSubscriptionsQuery = { notificationWebPushSubscriptions: Array<{ __typename: 'NotificationWebPushSubscription', browserId: string | null } | null> | null };

export const NotificationWebPushSubscriptionsDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"NotificationWebPushSubscriptions"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"notificationWebPushSubscriptions"},"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"browserId"}}]}}]}}]} as unknown as DocumentNode<NotificationWebPushSubscriptionsQuery, NotificationWebPushSubscriptionsQueryVariables>;