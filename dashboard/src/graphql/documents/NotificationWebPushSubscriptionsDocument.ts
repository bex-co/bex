import type { TypedDocumentNode as DocumentNode } from "@graphql-typed-document-node/core";
type Exact<T extends { [key: string]: unknown }> = { [K in keyof T]: T[K] };

export type NotificationWebPushSubscriptionsQueryVariables = Exact<{
  ownerId?: string | null | undefined;
}>;

export type NotificationWebPushSubscriptionsQuery = { notificationWebPushSubscriptions: Array<{ __typename: 'NotificationWebPushSubscription', browserId: string | null } | null> | null };

export const NotificationWebPushSubscriptionsDocument = {"kind":"Document","definitions":[{"kind":"OperationDefinition","operation":"query","name":{"kind":"Name","value":"NotificationWebPushSubscriptions"},"variableDefinitions":[{"kind":"VariableDefinition","variable":{"kind":"Variable","name":{"kind":"Name","value":"ownerId"}},"type":{"kind":"NamedType","name":{"kind":"Name","value":"String"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"notificationWebPushSubscriptions"},"arguments":[{"kind":"Argument","name":{"kind":"Name","value":"ownerId"},"value":{"kind":"Variable","name":{"kind":"Name","value":"ownerId"}}}],"selectionSet":{"kind":"SelectionSet","selections":[{"kind":"Field","name":{"kind":"Name","value":"browserId"}}]}}]}}]} as unknown as DocumentNode<NotificationWebPushSubscriptionsQuery, NotificationWebPushSubscriptionsQueryVariables>;